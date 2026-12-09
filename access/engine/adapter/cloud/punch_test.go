//go:build !js && !wasm

package cloud

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudprotocol "github.com/anytty/anytty/access/transport/protocol"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/connecttrace"
	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/udppunch"
	"github.com/anytty/anytty/shared/transport/udprelay"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestShouldUseCloudQUICPunchCapabilityMatrix(t *testing.T) {
	both := &cloudv1.ClientReady{
		EdgeCapabilities:   []string{cloudprotocol.CloudTransportQUICPunchV1, cloudprotocol.CloudTransportQUICRelayV1},
		DaemonCapabilities: []string{cloudprotocol.CloudTransportQUICPunchV1, cloudprotocol.CloudTransportQUICRelayV1},
	}
	legacyDaemon := &cloudv1.ClientReady{
		EdgeCapabilities:   []string{cloudprotocol.CloudTransportQUICPunchV1, cloudprotocol.CloudTransportQUICRelayV1},
		DaemonCapabilities: nil,
	}
	legacyEdge := &cloudv1.ClientReady{
		EdgeCapabilities:   nil,
		DaemonCapabilities: []string{cloudprotocol.CloudTransportQUICPunchV1},
	}

	if !shouldUseCloudQUICPunch(both, cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY) {
		t.Fatal("expected quic-punch-v1 when both Edge and Daemon advertise it for DIRECT_ONLY")
	}
	if !shouldUseCloudQUICPunch(both, cloudv1.RelayPreference_RELAY_PREFERENCE_AUTO) {
		t.Fatal("expected quic-punch-v1 when both Edge and Daemon advertise it for AUTO")
	}
	if shouldUseCloudQUICPunch(both, cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY) {
		t.Fatal("RELAY_ONLY must never use QUIC punch")
	}
	if shouldUseCloudQUICPunch(legacyDaemon, cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY) {
		t.Fatal("legacy Daemon without daemon_capabilities must not use QUIC punch")
	}
	if shouldUseCloudQUICPunch(legacyEdge, cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY) {
		t.Fatal("legacy Edge without edge_capabilities must not use QUIC punch")
	}
}

func TestCloudPeerHedgeNATPredictionPredNoTriggersRelayImmediately(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelaySmart, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	relayWinner := &openedCloudPeer{transportMode: cloudprotocol.CloudTransportQUICRelayV1, path: endpoint.PathSingleRelay}
	relayStarted := make(chan time.Time, 1)

	startedAt := time.Now()
	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{
			postAnswerWait:        2 * time.Second,
			maxDelay:              5 * time.Second,
			predYesPostAnswerWait: 3 * time.Second,
			predYesMaxDelay:       6 * time.Second,
		},
		func(ctx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportNATPrediction(natPredictionNo)
				events.ReportAnswerApplied()
				<-ctx.Done()
				return nil, ctx.Err()
			}
			relayStarted <- time.Now()
			return relayWinner, nil
		},
	)
	if err != nil || got != relayWinner {
		t.Fatalf("got=%p err=%v, want relayWinner", got, err)
	}
	delay := (<-relayStarted).Sub(startedAt)
	if delay > 150*time.Millisecond {
		t.Fatalf("PredNo triggered relay after %v, want immediate (0ms)", delay)
	}
}

func TestCloudPeerHedgeNATPredictionPredYesWidensDirectWindow(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelaySmart, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	directWinner := &openedCloudPeer{
		transportMode: cloudprotocol.CloudTransportQUICPunchV1,
		path:          endpoint.PathDirect,
	}
	var relayCalls atomic.Int32

	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{
			postAnswerWait:        40 * time.Millisecond,
			maxDelay:              70 * time.Millisecond,
			predYesPostAnswerWait: 250 * time.Millisecond,
			predYesMaxDelay:       400 * time.Millisecond,
		},
		func(_ context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportNATPrediction(natPredictionYes)
				events.ReportAnswerApplied()
				// Sleep past standard 40ms/70ms thresholds, but within PredYes 250ms/400ms window.
				time.Sleep(110 * time.Millisecond)
				events.ReportICEConnected()
				return directWinner, nil
			}
			relayCalls.Add(1)
			return &openedCloudPeer{}, nil
		},
	)
	if err != nil || got != directWinner {
		t.Fatalf("got=%p err=%v, want directWinner", got, err)
	}
	if relayCalls.Load() != 0 {
		t.Fatalf("PredYes launched relay %d times, want 0 within widened window", relayCalls.Load())
	}
}

func TestCloudPathSelectedTraceIncludesTransportMode(t *testing.T) {
	var buf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(origOut)

	ctx, trace := connecttrace.Start(context.Background(), "cloud_route")
	defer trace.End(nil)

	opened := &openedCloudPeer{
		transportMode:      cloudprotocol.CloudTransportQUICPunchV1,
		path:               endpoint.PathDirect,
		selectedLocalType:  "srflx",
		selectedRemoteType: "srflx",
	}
	emitCloudPathSelected(ctx, opened, cloudPeerAttempt{
		preference: cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY,
	}, time.Now(), false, time.Time{}, true)

	if !strings.Contains(buf.String(), "transport_mode=quic-punch-v1") {
		t.Fatalf("connecttrace cloud_path_selected missing transport_mode=quic-punch-v1:\n%s", buf.String())
	}
}

func TestOpenedCloudPeerBindingAndBootstrapAccountPeerOverQUICBinding(t *testing.T) {
	original := openAccountCloudPeer
	t.Cleanup(func() { openAccountCloudPeer = original })

	now := time.Now().UTC()
	daemonIdentity, err := remoteauth.NewIdentity("quic-bootstrap-daemon", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x29}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), daemonIdentity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	controllerPublic, controllerPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("quic-bootstrap-endpoint", nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := remoteauth.NewPrivateClientAccessSigner(clientIdentity)
	if err != nil {
		t.Fatal(err)
	}
	attestation := &cloudv1.AccountDeviceAttestation{
		AccountId:       "quic-account",
		DaemonId:        "quic-daemon-id",
		ClientPublicKey: clientIdentity.PublicKey,
		IssuedAt:        timestamppb.New(now),
		ExpiresAt:       timestamppb.New(now.Add(5 * time.Minute)),
	}
	if err := remoteauth.SignAccountDeviceAttestation(controllerPrivate, "controller-account-key", attestation); err != nil {
		t.Fatal(err)
	}

	var exporterMaterial [32]byte
	for i := range exporterMaterial {
		exporterMaterial[i] = 0xAB
	}
	quicTransportBinding := transport.ChannelBinding{
		Kind: transport.ChannelBindingTLSExporter,
		Hash: exporterMaterial,
	}
	authBinding, err := remoteauth.ChannelBindingFromTransport(quicTransportBinding)
	if err != nil {
		t.Fatal(err)
	}
	if authBinding.Kind != remoteauthpb.ChannelBindingKind_CHANNEL_BINDING_KIND_DIRECT_TLS {
		t.Fatalf("mapped binding kind = %v, want DIRECT_TLS", authBinding.Kind)
	}

	// Verify PairingPeerBinding on openedCloudPeer resolves TLSExporterBinding
	// cleanly even with peer == nil (Cloud QUIC).
	peerCheck := &openedCloudPeer{peerBinding: quicTransportBinding}
	gotPairingBinding, err := peerCheck.PeerBinding()
	if err != nil {
		t.Fatalf("openedCloudPeer.PeerBinding() failed: %v", err)
	}
	if gotPairingBinding.Kind != authBinding.Kind || gotPairingBinding.Hash != authBinding.Hash {
		t.Fatalf("PeerBinding mismatch: got %+v want %+v", gotPairingBinding, authBinding)
	}

	verifier := bootstrapAccountVerifier{
		publicKey: controllerPublic,
		accountID: "quic-account",
		daemonID:  "quic-daemon-id",
		now:       now,
	}

	openAccountCloudPeer = func(ctx context.Context, _ clientruntime.AttemptRequest, _ *cloudclient.Client, _ *cloudclient.RouteResolution, _ remoteauth.ClientAccessIdentity, _ cloudclient.Signer, _ cloudv1.ClientProduct, _ func(clientruntime.EndpointPhase), verify func(context.Context, *openedCloudPeer) error) (*openedCloudPeer, error) {
		clientSession, serverSession, err := memory.NewSessionPair()
		if err != nil {
			return nil, err
		}
		clientControl, err := clientSession.OpenStream(ctx, internalprotocol.ControlStreamSpec())
		if err != nil {
			_ = clientSession.Close()
			_ = serverSession.Close()
			return nil, err
		}
		serverDone := make(chan error, 1)
		go func() {
			control, acceptErr := serverSession.AcceptStream(ctx)
			if acceptErr != nil {
				serverDone <- acceptErr
				return
			}
			carrier, carrierErr := remoteauth.NewMessageStreamTransport(control, serverSession.Done())
			if carrierErr != nil {
				serverDone <- carrierErr
				return
			}
			_, acceptErr = (remoteauth.ServerHandshake{Identity: daemonIdentity, AccessStore: store, Account: verifier}).Accept(ctx, carrier, authBinding)
			serverDone <- acceptErr
		}()
		// Simulate a Cloud QUIC openedCloudPeer (peer == nil, mediaSession == nil, peerBinding set).
		opened := &openedCloudPeer{
			session:       clientSession,
			control:       clientControl,
			peerBinding:   quicTransportBinding,
			transportMode: cloudprotocol.CloudTransportQUICPunchV1,
			path:          endpoint.PathDirect,
		}
		if err := verify(ctx, opened); err != nil {
			_ = opened.Close()
			<-serverDone
			return nil, err
		}
		if err := <-serverDone; err != nil {
			_ = opened.Close()
			return nil, err
		}
		return opened, nil
	}

	request := AccountBootstrapRequest{
		EndpointID:     "quic-bootstrap-endpoint",
		DaemonIdentity: endpoint.DaemonIdentity{DeviceID: daemonIdentity.DeviceID, DeviceFingerprint: daemonIdentity.Fingerprint},
		Route: endpoint.AccessRoute{
			ID: "cloud", Kind: endpoint.RouteCloudQUIC, Enabled: true, Source: endpoint.SourceCloud, PolicySource: endpoint.SourceCloud,
			TargetDeviceID: daemonIdentity.DeviceID, RelayMode: endpoint.RelayAuto,
		},
		Locator:            &cloudv1.EdgeLocator{EdgeId: "edge-quic", PublicEndpoint: "edge.example:41102", ServerName: "edge.example", CaCertificatePem: []byte("ca")},
		Attestation:        attestation,
		AttestationProduct: cloudv1.ClientProduct_CLIENT_PRODUCT_CLI,
		Identity:           clientIdentity,
		Signer:             signer,
		ClientLabel:        "CLI",
	}
	result, err := BootstrapAccountPeer(context.Background(), &cloudclient.Client{}, request)
	if err != nil {
		t.Fatalf("BootstrapAccountPeer over QUIC binding failed: %v", err)
	}
	if result.Grant == "" || result.Policy.Origin != remoteauth.GrantOriginAccountAttested {
		t.Fatalf("unexpected AccountOpen result: %+v", result)
	}
}

type fakePunchSignalSession struct {
	answer    *cloudv1.EdgeAnswer
	done      chan struct{}
	closeOnce sync.Once
	closed    atomic.Bool
	err       error
}

func newFakePunchSignalSession(answer *cloudv1.EdgeAnswer) *fakePunchSignalSession {
	return &fakePunchSignalSession{
		answer: answer,
		done:   make(chan struct{}),
	}
}

func (f *fakePunchSignalSession) Done() <-chan struct{}                       { return f.done }
func (f *fakePunchSignalSession) Err() error                                  { return f.err }
func (f *fakePunchSignalSession) PathConfirmed() bool                         { return false }
func (f *fakePunchSignalSession) ReleaseAndWait(context.Context) error        { return nil }
func (f *fakePunchSignalSession) Answer() *cloudv1.EdgeAnswer                 { return f.answer }
func (f *fakePunchSignalSession) ConfirmPath(context.Context, cloudv1.SelectedCloudPath) error {
	return nil
}
func (f *fakePunchSignalSession) Close() error {
	f.closed.Store(true)
	f.closeOnce.Do(func() { close(f.done) })
	return nil
}

func TestCompleteClientPunchSessionDoesNotMaskPunchErrorAsSignalingEnded(t *testing.T) {
	c2d, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	d2c, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}

	// Open an unreachable peer port so punch fails via context deadline while
	// signaling is still alive.
	clientPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		_ = clientPC.Close()
		t.Fatal(err)
	}
	deadPort := deadPC.LocalAddr().(*net.UDPAddr).Port
	_ = deadPC.Close()

	sig := newFakePunchSignalSession(&cloudv1.EdgeAnswer{
		SessionId: "s-mask-check",
		PunchAnswer: &cloudv1.CloudPunchAnswer{
			Transport: cloudprotocol.CloudTransportQUICPunchV1,
			Candidates: []*cloudv1.CloudPunchCandidate{{
				Ip: "127.0.0.1", Port: uint32(deadPort), IsLan: true, Kind: "host",
			}},
		},
	})
	state := &clientPunchOfferState{
		sockets:  []udppunch.Socket{{Conn: clientPC}},
		c2dToken: c2d,
		d2cToken: d2c,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	_, punchErr := completeClientPunchSessionWithSignaling(ctx, state, sig, nil, newDirectAttemptEvents())
	if punchErr == nil {
		t.Fatal("expected punch failure, got nil")
	}
	if errors.Is(punchErr, errCloudSignalingEndedDuringPeerSetup) {
		t.Fatalf("real punchErr was masked as errCloudSignalingEndedDuringPeerSetup: %v", punchErr)
	}
	if !errors.Is(punchErr, context.DeadlineExceeded) {
		t.Fatalf("got error %v, want wrapped context.DeadlineExceeded", punchErr)
	}
	if !sig.closed.Load() {
		t.Fatal("signalSession was not closed on punch failure")
	}

	// Complementary case: signaling truly ended with a terminal error before punch failed.
	terminalErr := errors.New("edge admin disconnect")
	endedSig := newFakePunchSignalSession(sig.answer)
	endedSig.err = terminalErr
	_ = endedSig.Close()
	clientPC2, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	state2 := &clientPunchOfferState{
		sockets:  []udppunch.Socket{{Conn: clientPC2}},
		c2dToken: c2d,
		d2cToken: d2c,
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel2()
	_, err2 := completeClientPunchSessionWithSignaling(ctx2, state2, endedSig, nil, newDirectAttemptEvents())
	if !errors.Is(err2, terminalErr) {
		t.Fatalf("expected signaling terminal error %v, got %v", terminalErr, err2)
	}
}

func TestCompleteClientPunchSessionReportsICEConnectedBeforeQUICDial(t *testing.T) {
	c2d, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	d2c, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}

	clientPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	daemonPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		_ = clientPC.Close()
		t.Fatal(err)
	}
	defer daemonPC.Close()

	clientPort := clientPC.LocalAddr().(*net.UDPAddr).Port
	daemonPort := daemonPC.LocalAddr().(*net.UDPAddr).Port

	// Run non-controlling punch on daemonPC, but intentionally do NOT listen for QUIC afterwards.
	daemonCtx, cancelDaemon := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelDaemon()
	daemonDone := make(chan struct{})
	go func() {
		defer close(daemonDone)
		_, _ = udppunch.Punch(daemonCtx, udppunch.Config{
			Controlling: false,
			Sockets:     []udppunch.Socket{{Conn: daemonPC}},
			Candidates: []udppunch.Candidate{{
				Addr:  &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: clientPort},
				IsLAN: true,
			}},
			SendToken:           d2c,
			RecvToken:           c2d,
			AllowPrivateLearned: true,
		})
	}()

	sig := newFakePunchSignalSession(&cloudv1.EdgeAnswer{
		SessionId: "s-ice-before-quic",
		PunchAnswer: &cloudv1.CloudPunchAnswer{
			Transport: cloudprotocol.CloudTransportQUICPunchV1,
			Candidates: []*cloudv1.CloudPunchCandidate{{
				Ip: "127.0.0.1", Port: uint32(daemonPort), IsLan: true, Kind: "host",
			}},
		},
	})
	state := &clientPunchOfferState{
		sockets:  []udppunch.Socket{{Conn: clientPC}},
		c2dToken: c2d,
		d2cToken: d2c,
	}
	events := newDirectAttemptEvents()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	doneCh := make(chan error, 1)
	go func() {
		_, callErr := completeClientPunchSessionWithSignaling(ctx, state, sig, nil, events)
		doneCh <- callErr
	}()

	// events.iceConnected MUST fire immediately after punch succeeds, while
	// QUIC DialPacketConn is still running (before ctx expires at 500ms)!
	select {
	case <-events.iceConnected:
	case callErr := <-doneCh:
		t.Fatalf("completeClientPunchSession returned (%v) before reporting ICEConnected", callErr)
	case <-time.After(350 * time.Millisecond):
		t.Fatal("events.ReportICEConnected() did not fire immediately after udppunch.Punch succeeded")
	}

	// Cancel dial now and verify clean shutdown without masking dial error.
	cancel()
	dialErr := <-doneCh
	if dialErr == nil || errors.Is(dialErr, errCloudSignalingEndedDuringPeerSetup) {
		t.Fatalf("unexpected dial error: %v", dialErr)
	}
	<-daemonDone
}

func TestClientQUICRelaySessionOverUDPRelay(t *testing.T) {
	relayPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	relayEndpoint := relayPC.LocalAddr().String()
	relaySrv := udprelay.NewServer(relayPC, udprelay.ServerConfig{CloseConnOnClose: true})
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = relaySrv.Serve()
	}()
	t.Cleanup(func() {
		_ = relaySrv.Close()
		<-srvDone
	})

	clientTok, err := udprelay.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	daemonTok, err := udprelay.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := relaySrv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "client-relay-test",
		ClientToken: clientTok,
		DaemonToken: daemonTok,
		ExpiresAt:   time.Now().Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	// Start daemon-side QUIC listener over udprelay.Conn.
	cert, err := quictransport.GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}
	relayAddr, err := net.ResolveUDPAddr("udp4", relayEndpoint)
	if err != nil {
		t.Fatal(err)
	}
	daemonUDP, err := net.DialUDP("udp4", nil, relayAddr)
	if err != nil {
		t.Fatal(err)
	}
	daemonRelayConn := udprelay.NewConn(daemonUDP, relayAddr, daemonTok, daemonTok, udprelay.ConnConfig{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	daemonSessCh := make(chan *quictransport.Session, 1)
	daemonErrCh := make(chan error, 1)
	go func() {
		sess, listenErr := quictransport.ListenSinglePacketConn(ctx, daemonRelayConn, cert, quictransport.PacketConnListenConfig{
			CloseConnOnClose:     true,
			InitialBitrateCapBPS: 5_000_000,
			MaxBitrateCapBPS:     20_000_000,
		})
		if listenErr != nil {
			daemonErrCh <- listenErr
			return
		}
		daemonSessCh <- sess
	}()

	// Client prepares and completes quic-relay-v1 session.
	ready := &cloudv1.ClientReady{
		QuicRelay: &cloudv1.CloudQUICRelayConfig{
			Endpoint:    relayEndpoint,
			ClientToken: append([]byte(nil), clientTok[:]...),
			DaemonToken: append([]byte(nil), daemonTok[:]...),
			MaxRateBps:  20_000_000,
		},
	}
	state, offer, err := prepareClientRelayOffer(ctx, nil, ready)
	if err != nil {
		t.Fatalf("prepareClientRelayOffer: %v", err)
	}
	if offer.GetTransport() != cloudprotocol.CloudTransportQUICRelayV1 || !bytes.Equal(offer.GetClientToDaemonToken(), clientTok[:]) {
		t.Fatalf("unexpected relay offer: %+v", offer)
	}
	sig := newFakePunchSignalSession(&cloudv1.EdgeAnswer{
		SessionId:   "client-relay-test",
		PunchAnswer: &cloudv1.CloudPunchAnswer{Transport: cloudprotocol.CloudTransportQUICRelayV1},
	})
	opened, err := completeClientRelaySessionWithSignaling(ctx, state, sig, nil)
	if err != nil {
		t.Fatalf("completeClientRelaySession: %v", err)
	}
	defer opened.Close()

	if opened.ObservedPath() != endpoint.PathSingleRelay || opened.transportMode != cloudprotocol.CloudTransportQUICRelayV1 {
		t.Fatalf("opened path=%q mode=%q", opened.ObservedPath(), opened.transportMode)
	}
	capHint, ok := opened.session.(transport.BitrateCapHint)
	if !ok || capHint.InitialBitrateCapBPS() != 5_000_000 || capHint.MaxBitrateCapBPS() != 20_000_000 {
		t.Fatalf("BitrateCapHint ok=%v init=%d max=%d", ok, capHint.InitialBitrateCapBPS(), capHint.MaxBitrateCapBPS())
	}

	select {
	case daemonSess := <-daemonSessCh:
		defer daemonSess.Close()
		clientBind, err := opened.PeerBinding()
		if err != nil {
			t.Fatal(err)
		}
		daemonTransportBind, err := daemonSess.PeerBinding()
		if err != nil {
			t.Fatal(err)
		}
		daemonBind, err := remoteauth.ChannelBindingFromTransport(daemonTransportBind)
		if err != nil {
			t.Fatal(err)
		}
		if clientBind.Kind != daemonBind.Kind || clientBind.Hash != daemonBind.Hash {
			t.Fatalf("TLS exporter bindings mismatch: client=%+v daemon=%+v", clientBind, daemonBind)
		}
	case err := <-daemonErrCh:
		t.Fatalf("daemon ListenSinglePacketConn: %v", err)
	case <-ctx.Done():
		t.Fatal("timed out waiting for daemon QUIC relay session")
	}
}

func TestSelectClientBindPathForFamily(t *testing.T) {
	noopBind := func(uintptr, string) error { return nil }
	mustCIDR := func(s string) net.IPNet {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		return *n
	}
	// Mirrors an Android dual-SIM phone where an IPv6-only IMS APN appeared
	// before the active dual-stack 5G interface.
	paths := []netpath.Path{
		{ID: "default", Name: "system default"},
		{ID: "android:100", Name: "rmnet_data3", Bind: noopBind, Addresses: []net.IPNet{mustCIDR("fe80::1/64")}},
		{ID: "android:200", Name: "rmnet_data4", Bind: noopBind, Addresses: []net.IPNet{mustCIDR("10.113.38.52/32"), mustCIDR("240e:476:983:74cb::1/64")}},
	}
	v4 := selectClientBindPathForFamily(paths, false)
	if v4 == nil || v4.Name != "rmnet_data4" {
		t.Fatalf("v4 bind path = %+v, want rmnet_data4", v4)
	}
	v6 := selectClientBindPathForFamily(paths, true)
	if v6 == nil || v6.Name != "rmnet_data4" {
		t.Fatalf("v6 bind path = %+v, want rmnet_data4", v6)
	}
}
