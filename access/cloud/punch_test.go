package cloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/remote"
	cloudprotocol "github.com/anytty/anytty/access/transport/protocol"
	"github.com/anytty/anytty/access/transport/ticket"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/udppunch"
	"github.com/anytty/anytty/shared/transport/udprelay"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type legacyRejectingAgentGateway struct {
	cloudv1.UnimplementedAgentGatewayServer
	mu               sync.Mutex
	seenTransports   [][]string
	alwaysRejectAuth bool
	readyReached     chan struct{}
	readyOnce        sync.Once
}

func (gateway *legacyRejectingAgentGateway) Connect(stream cloudv1.AgentGateway_ConnectServer) error {
	now := time.Now().UTC().Add(-time.Second)
	challenge := &cloudv1.EdgeChallenge{
		Nonce:      bytes.Repeat([]byte{0x61}, ticket.EdgeChallengeNonceSize),
		EdgeId:     "edge-runtime-test",
		EdgeBootId: "edge-runtime-boot",
		StreamId:   "edge-legacy-stream",
		IssuedAt:   timestamppb.New(now),
		ExpiresAt:  timestamppb.New(now.Add(ticket.EdgeChallengeLifetime)),
		Target:     cloudv1.EdgeChallengeTarget_EDGE_CHALLENGE_TARGET_AGENT_GATEWAY,
	}
	if err := stream.Send(&cloudv1.EdgeCommand{
		ProtocolVersion: cloudprotocol.AgentGatewayVersion,
		MessageId:       "challenge",
		SenderId:        challenge.GetEdgeId(),
		BootId:          challenge.GetEdgeBootId(),
		ConnectionId:    challenge.GetStreamId(),
		StreamSeq:       1,
		SentAt:          challenge.GetIssuedAt(),
		Payload:         &cloudv1.EdgeCommand_Challenge{Challenge: challenge},
	}); err != nil {
		return err
	}
	hello, err := stream.Recv()
	if err != nil {
		return err
	}
	transports := append([]string(nil), hello.GetHello().GetSupportedTransports()...)
	gateway.mu.Lock()
	gateway.seenTransports = append(gateway.seenTransports, transports)
	gateway.mu.Unlock()

	if gateway.alwaysRejectAuth {
		return status.Error(codes.Unauthenticated, "binding signature rejected")
	}
	// Simulate an already-deployed old Edge rejecting unknown field
	// AgentHello.supported_transports with codes.Unauthenticated.
	if len(transports) > 0 {
		return status.Error(codes.Unauthenticated, "AgentHello proof input is incomplete")
	}
	if err := stream.Send(&cloudv1.EdgeCommand{
		ProtocolVersion: cloudprotocol.AgentGatewayVersion,
		MessageId:       "ready",
		SenderId:        challenge.GetEdgeId(),
		BootId:          challenge.GetEdgeBootId(),
		ConnectionId:    hello.GetConnectionId(),
		StreamSeq:       2,
		SentAt:          timestamppb.Now(),
		Payload: &cloudv1.EdgeCommand_Ready{Ready: &cloudv1.AgentReady{
			Generation: 1,
			Heartbeat:  &cloudv1.HeartbeatPolicy{Interval: durationpb.New(time.Hour), Timeout: durationpb.New(2 * time.Hour)},
			DaemonState: &cloudv1.DaemonStateRecord{
				DaemonId: "daemon-runtime-test", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE, StateRevision: 1,
			},
		}},
	}); err != nil {
		return err
	}
	gateway.readyOnce.Do(func() {
		if gateway.readyReached != nil {
			close(gateway.readyReached)
		}
	})
	for {
		if _, err := stream.Recv(); err != nil {
			return err
		}
	}
}

func (gateway *legacyRejectingAgentGateway) snapshotSeenTransports() [][]string {
	gateway.mu.Lock()
	defer gateway.mu.Unlock()
	out := make([][]string, len(gateway.seenTransports))
	for i, s := range gateway.seenTransports {
		out[i] = append([]string(nil), s...)
	}
	return out
}

func TestDaemonAgentHelloLegacyEdgeFallback(t *testing.T) {
	runtime, _ := daemonRuntimeFixture(t, noopSessionHandler{})
	gateway := &legacyRejectingAgentGateway{readyReached: make(chan struct{})}
	locator := startDaemonTestAgentGateway(t, gateway)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runtime.connectEdge(ctx, runtime.currentRecord().DaemonID, &cloudv1.SignedEnvelope{KeyId: "test-binding"}, locator, 0)
	}()

	select {
	case <-gateway.readyReached:
	case err := <-done:
		t.Fatalf("connectEdge exited before legacy fallback reached AgentReady: %v", err)
	case <-ctx.Done():
		t.Fatal("timed out waiting for legacy Edge fallback to reach AgentReady")
	}

	seen := gateway.snapshotSeenTransports()
	if len(seen) != 2 {
		t.Fatalf("expected 2 AgentHello attempts (with caps, then legacy retry), got %d: %#v", len(seen), seen)
	}
	wantCaps := []string{cloudprotocol.CloudTransportQUICPunchV1, cloudprotocol.CloudTransportQUICRelayV1}
	if !reflect.DeepEqual(seen[0], wantCaps) {
		t.Fatalf("first AgentHello supported_transports = %v, want %v", seen[0], wantCaps)
	}
	if len(seen[1]) != 0 {
		t.Fatalf("fallback AgentHello supported_transports = %v, want empty", seen[1])
	}
	if !runtime.isLegacyEdge(locator) {
		t.Fatal("runtime did not remember legacy mode while connected to legacy Edge")
	}

	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("connectEdge shutdown error: %v", err)
	}
	if runtime.isLegacyEdge(locator) {
		t.Fatal("runtime did not clear legacy mode after disconnect")
	}
}

func TestDaemonAgentHelloRealUnauthenticatedDoesNotLoop(t *testing.T) {
	runtime, _ := daemonRuntimeFixture(t, noopSessionHandler{})
	gateway := &legacyRejectingAgentGateway{alwaysRejectAuth: true}
	locator := startDaemonTestAgentGateway(t, gateway)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := runtime.connectEdge(ctx, runtime.currentRecord().DaemonID, &cloudv1.SignedEnvelope{KeyId: "test-binding"}, locator, 0)
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("connectEdge error = %v (code=%s), want codes.Unauthenticated", err, status.Code(err))
	}
	seen := gateway.snapshotSeenTransports()
	if len(seen) != 2 {
		t.Fatalf("expected exactly 2 attempts (caps + single legacy retry), got %d", len(seen))
	}
}

type noopSessionHandler struct{}

func (noopSessionHandler) ServeSession(_ context.Context, session transport.Session) error {
	if session != nil {
		_ = session.Close()
	}
	return nil
}

type punchTestSessionCore struct {
	mu       sync.Mutex
	accepted int
	done     chan struct{}
}

func (c *punchTestSessionCore) ServeSession(_ context.Context, session transport.Session) error {
	<-session.Done()
	return nil
}

func (c *punchTestSessionCore) ServeSessionWithControl(ctx context.Context, session transport.Session, control transport.MessageStream) error {
	c.mu.Lock()
	c.accepted++
	c.mu.Unlock()
	if c.done != nil {
		select {
		case c.done <- struct{}{}:
		default:
		}
	}
	defer func() {
		_ = control.Close()
		_ = session.Close()
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-session.Done():
		return nil
	}
}

func TestDaemonAnswerPunchOfferEndToEndQUICAndRemoteAuth(t *testing.T) {
	core := &punchTestSessionCore{done: make(chan struct{}, 1)}
	var started, closed atomic.Int32

	runtime, _ := daemonRuntimeFixture(t, nil)
	store := runtime.config.AccessStore
	identity := runtime.config.Identity
	runtime.config.MaxCloudSessions = 2
	runtime.config.SessionHandler = remote.SessionAcceptor{
		SessionCore: core,
		Identity:    identity,
		AccessStore: store,
	}
	runtime.config.OnSessionStart = func() { started.Add(1) }
	runtime.config.OnPeerClosed = func() { closed.Add(1) }

	now := time.Now().UTC()
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("punch-daemon-test", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := remoteauth.NewPrivateClientAccessSigner(clientIdentity)
	if err != nil {
		t.Fatal(err)
	}
	bundle, _, err := store.IssuePairingBundle(remoteauth.PairingIssueOptions{
		Label: "punch-test", Policy: remoteauth.DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: time.Hour, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	encodedBundle, err := remoteauth.EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	exchanged, err := store.RedeemPairingBundle(encodedBundle, clientIdentity.PublicKey, "punch-test", now)
	if err != nil {
		t.Fatal(err)
	}
	credential := remoteauth.ClientAccessCredential{
		Version: 3, EndpointID: "punch-daemon-test", Identity: clientIdentity, CapabilityGrant: exchanged.Grant, UpdatedAt: now,
	}

	// Open controlling client UDP socket on loopback.
	clientPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clientPC.Close() })
	clientUDPAddr := clientPC.LocalAddr().(*net.UDPAddr)

	c2dToken, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	d2cToken, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}

	offer := &cloudv1.AgentOffer{
		CorrelationId:   "corr-punch-1",
		SessionId:       "sess-punch-1",
		AgentGeneration: 1,
		ClientPublicKey: append([]byte(nil), clientIdentity.PublicKey...),
		AccessMode:      cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_CAPABILITY,
		PunchOffer: &cloudv1.CloudPunchOffer{
			Transport:           cloudprotocol.CloudTransportQUICPunchV1,
			ClientToDaemonToken: append([]byte(nil), c2dToken[:]...),
			DaemonToClientToken: append([]byte(nil), d2cToken[:]...),
			Candidates: []*cloudv1.CloudPunchCandidate{{
				Ip:    "127.0.0.1",
				Port:  uint32(clientUDPAddr.Port),
				IsLan: true,
				Kind:  "host",
			}},
		},
	}

	gateway := &daemonTestAgentGateway{
		offer:  offer,
		answer: make(chan *cloudv1.AgentAnswer, 1),
	}
	locator := startDaemonTestAgentGateway(t, gateway)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runtime.connectEdge(ctx, runtime.currentRecord().DaemonID, &cloudv1.SignedEnvelope{KeyId: "test-binding"}, locator, 0)
	}()

	var answer *cloudv1.AgentAnswer
	select {
	case answer = <-gateway.answer:
	case <-ctx.Done():
		t.Fatal("timed out waiting for AgentAnswer with PunchAnswer")
	}
	if answer.GetPunchAnswer() == nil || answer.GetPunchAnswer().GetTransport() != cloudprotocol.CloudTransportQUICPunchV1 {
		t.Fatalf("unexpected punch answer: %+v", answer)
	}
	if len(answer.GetPunchAnswer().GetCandidates()) == 0 {
		t.Fatal("daemon returned zero punch candidates")
	}

	var daemonCandidates []udppunch.Candidate
	for _, c := range answer.GetPunchAnswer().GetCandidates() {
		ap := netip.AddrPortFrom(netip.MustParseAddr(c.GetIp()), uint16(c.GetPort()))
		daemonCandidates = append(daemonCandidates, udppunch.Candidate{
			Addr:   net.UDPAddrFromAddrPort(ap),
			IsLAN:  c.GetIsLan(),
			IsIPv6: c.GetIsIpv6(),
		})
	}

	punchRes, err := udppunch.Punch(ctx, udppunch.Config{
		Controlling:         true,
		Sockets:             []udppunch.Socket{{Conn: clientPC}},
		Candidates:          daemonCandidates,
		SendToken:           c2dToken,
		RecvToken:           d2cToken,
		AllowPrivateLearned: true,
		CloseUnusedConns:    true,
	})
	if err != nil {
		t.Fatalf("client udppunch.Punch failed: %v", err)
	}

	quicSess, err := quictransport.DialPacketConn(ctx, punchRes.Conn, punchRes.RemoteAddr, quictransport.PacketConnDialConfig{
		CloseConnOnClose: true,
	})
	if err != nil {
		t.Fatalf("quic.DialPacketConn failed: %v", err)
	}
	defer quicSess.Close()

	control, err := quicSess.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		t.Fatalf("open control stream: %v", err)
	}
	peerBinding, err := quicSess.PeerBinding()
	if err != nil {
		t.Fatalf("PeerBinding: %v", err)
	}
	authBinding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		t.Fatalf("ChannelBindingFromTransport: %v", err)
	}
	carrier, err := remoteauth.NewMessageStreamTransport(control, quicSess.Done())
	if err != nil {
		t.Fatal(err)
	}
	claims, err := (remoteauth.ClientHandshake{}).Authenticate(ctx, carrier, remoteauth.ClientHandshakeRequest{
		ExpectedDeviceID:          identity.DeviceID,
		ExpectedDeviceFingerprint: identity.Fingerprint,
		Credential:                credential,
		Signer:                    signer,
		ChannelBinding:            authBinding,
	})
	if err != nil {
		t.Fatalf("remoteauth over Cloud QUIC failed: %v", err)
	}
	if claims.IssuerDeviceID != identity.DeviceID || claims.SubjectKeyFingerprint != clientIdentity.Fingerprint {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	select {
	case <-core.done:
	case <-ctx.Done():
		t.Fatal("daemon SessionCore did not receive authenticated QUIC session")
	}

	_ = quicSess.Close()
	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("connectEdge shutdown: %v", err)
	}
	if started.Load() != 1 || closed.Load() != 1 {
		t.Fatalf("session lifecycle callbacks started=%d closed=%d, want 1/1", started.Load(), closed.Load())
	}
}

func TestDaemonAnswerPunchOfferValidationAndCapacity(t *testing.T) {
	runtime, clientPub := daemonRuntimeFixture(t, noopSessionHandler{})
	runtime.daemonState = &cloudv1.DaemonStateRecord{
		DaemonId: "daemon-runtime-test", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE, StateRevision: 1,
	}
	runtime.markAgentReady("conn-1")
	runtime.markLifecycleAcknowledged("conn-1", 1)

	var peers sync.WaitGroup
	goodTokA := bytes.Repeat([]byte{0x11}, udppunch.TokenSize)
	goodTokB := bytes.Repeat([]byte{0x22}, udppunch.TokenSize)

	tests := []struct {
		name     string
		punch    *cloudv1.CloudPunchOffer
		wantCode string
	}{
		{
			name:     "wrong transport",
			punch:    &cloudv1.CloudPunchOffer{Transport: "bogus", ClientToDaemonToken: goodTokA, DaemonToClientToken: goodTokB},
			wantCode: "PUNCH_INVALID",
		},
		{
			name:     "short token",
			punch:    &cloudv1.CloudPunchOffer{Transport: cloudprotocol.CloudTransportQUICPunchV1, ClientToDaemonToken: []byte{1, 2, 3}, DaemonToClientToken: goodTokB},
			wantCode: "PUNCH_INVALID",
		},
		{
			name:     "zero token",
			punch:    &cloudv1.CloudPunchOffer{Transport: cloudprotocol.CloudTransportQUICPunchV1, ClientToDaemonToken: make([]byte, 16), DaemonToClientToken: goodTokB},
			wantCode: "PUNCH_INVALID",
		},
		{
			name:     "identical tokens",
			punch:    &cloudv1.CloudPunchOffer{Transport: cloudprotocol.CloudTransportQUICPunchV1, ClientToDaemonToken: goodTokA, DaemonToClientToken: goodTokA},
			wantCode: "PUNCH_INVALID",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ev := runtime.answerOffer(context.Background(), &cloudv1.AgentOffer{
				CorrelationId:   "c1",
				SessionId:       "s-" + tc.name,
				ClientPublicKey: clientPub,
				AccessMode:      cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_CAPABILITY,
				PunchOffer:      tc.punch,
			}, &peers)
			if ev.GetRejected() == nil || ev.GetRejected().GetCode() != tc.wantCode {
				t.Fatalf("got event %+v, want rejection %q", ev, tc.wantCode)
			}
		})
	}

	// Capacity limit enforcement matches the cloud session limit.
	runtime.config.MaxCloudSessions = 1
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, occupied, err := runtime.beginCloudSession(ctx, "occupied", &peers)
	if err != nil {
		t.Fatal(err)
	}
	ev := runtime.answerOffer(ctx, &cloudv1.AgentOffer{
		CorrelationId:   "c-cap",
		SessionId:       "s-cap",
		ClientPublicKey: clientPub,
		AccessMode:      cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_CAPABILITY,
		PunchOffer: &cloudv1.CloudPunchOffer{
			Transport:           cloudprotocol.CloudTransportQUICPunchV1,
			ClientToDaemonToken: goodTokA,
			DaemonToClientToken: goodTokB,
		},
	}, &peers)
	runtime.finishCloudSession("occupied", occupied, &peers)
	if ev.GetRejected() == nil || ev.GetRejected().GetCode() != "DAEMON_UNAVAILABLE" {
		t.Fatalf("capacity exhaustion got %+v, want DAEMON_UNAVAILABLE", ev)
	}
}

func startLocalTestSTUNServer(t *testing.T, mappedIP net.IP, mappedPort int) *net.UDPAddr {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, readErr := pc.ReadFrom(buf)
			if readErr != nil {
				return
			}
			txID, ok := netpath.ParseSTUNBindingRequest(buf[:n])
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(mappedIP)
			if !ok {
				continue
			}
			resp, buildErr := netpath.BuildSTUNBindingSuccess(txID, netip.AddrPortFrom(ip.Unmap(), uint16(mappedPort)))
			if buildErr != nil {
				continue
			}
			_, _ = pc.WriteTo(resp, from)
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr)
}

func TestDaemonPunchHostnameEdgeGathersSrflxViaLiteralSTUN(t *testing.T) {
	stunAddr := startLocalTestSTUNServer(t, net.ParseIP("203.0.113.77"), 45678)

	// Hostname-based EdgeLocator (like production edge-cn1.anytty.dev:41102).
	hostnameLocator := &cloudv1.EdgeLocator{
		EdgeId:         "edge-prod-hostname",
		PublicEndpoint: "edge-prod.example.com:41102",
		ServerName:     "edge-prod.example.com",
	}
	locatorBytes, err := proto.Marshal(hostnameLocator)
	if err != nil {
		t.Fatal(err)
	}

	runtime, clientPub := daemonRuntimeFixture(t, noopSessionHandler{})
	runtime.record.EdgeLocator = locatorBytes
	runtime.daemonState = &cloudv1.DaemonStateRecord{
		DaemonId: "daemon-runtime-test", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE, StateRevision: 1,
	}
	runtime.markAgentReady("conn-hostname")
	runtime.markLifecycleAcknowledged("conn-hostname", 1)

	// (a) AgentReady delivers literal-IP NAT probe endpoint (bypasses Fake-IP DNS).
	runtime.setActiveEdgeNetwork(&cloudv1.AgentReady{
		EdgePublicIps: []string{stunAddr.IP.String()},
		NatProbeEndpoints: []*cloudv1.CloudNATProbeEndpoint{{
			Ip:          stunAddr.IP.String(),
			PrimaryPort: uint32(stunAddr.Port),
		}},
	}, nil, hostnameLocator)

	var peers sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ev := runtime.answerOffer(ctx, &cloudv1.AgentOffer{
		CorrelationId:   "corr-hostname-stun",
		SessionId:       "sess-hostname-stun",
		ClientPublicKey: clientPub,
		AccessMode:      cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_CAPABILITY,
		PunchOffer: &cloudv1.CloudPunchOffer{
			Transport:           cloudprotocol.CloudTransportQUICPunchV1,
			ClientToDaemonToken: bytes.Repeat([]byte{0x11}, udppunch.TokenSize),
			DaemonToClientToken: bytes.Repeat([]byte{0x22}, udppunch.TokenSize),
			Candidates: []*cloudv1.CloudPunchCandidate{{
				Ip: "127.0.0.1", Port: 41000, IsLan: true, Kind: "host",
			}},
		},
	}, &peers)
	defer func() {
		cancel()
		peers.Wait()
	}()

	punchAns := ev.GetAnswer().GetPunchAnswer()
	if punchAns == nil {
		t.Fatalf("expected PunchAnswer, got %+v", ev)
	}
	var foundSrflx bool
	for _, c := range punchAns.GetCandidates() {
		if c.GetKind() == "srflx" && c.GetIp() == "203.0.113.77" && c.GetPort() == 45678 {
			foundSrflx = true
			break
		}
	}
	if !foundSrflx {
		t.Fatalf("daemon behind hostname Edge did not gather srflx via AgentReady literal STUN; candidates=%+v", punchAns.GetCandidates())
	}

	// (b) Verify grpc.Peer fallback extracts real Edge IP paired with Edge port
	// and rejects Fake-IP (198.18.0.0/15) and unexpected loopback.
	realPeer := &peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP("198.51.100.20"), Port: 443}}
	gotPeerSTUN := extractEdgePeerSTUNAddr(realPeer, hostnameLocator)
	wantPeerSTUN := netip.MustParseAddrPort("198.51.100.20:41102")
	if gotPeerSTUN != wantPeerSTUN {
		t.Fatalf("extractEdgePeerSTUNAddr(real) = %v, want %v", gotPeerSTUN, wantPeerSTUN)
	}
	fakePeer := &peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP("198.18.0.42"), Port: 41102}}
	if got := extractEdgePeerSTUNAddr(fakePeer, hostnameLocator); got.IsValid() {
		t.Fatalf("extractEdgePeerSTUNAddr(fake-ip) = %v, want invalid", got)
	}
	loopbackPeer := &peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 41102}}
	if got := extractEdgePeerSTUNAddr(loopbackPeer, hostnameLocator); got.IsValid() {
		t.Fatalf("extractEdgePeerSTUNAddr(loopback with non-loopback locator) = %v, want invalid", got)
	}
	v4STUN, _ := collectLiteralSTUNAddrs(nil, hostnameLocator, activeEdgeNetwork{peerSTUNAddr: wantPeerSTUN})
	if len(v4STUN) != 1 || v4STUN[0].IP.String() != "198.51.100.20" || v4STUN[0].Port != 41102 {
		t.Fatalf("collectLiteralSTUNAddrs(grpc.Peer fallback) = %v, want [198.51.100.20:41102]", v4STUN)
	}
}

type capturePolicySessionHandler struct {
	got chan transport.RelayPolicyHint
}

func (h *capturePolicySessionHandler) ServeSession(_ context.Context, session transport.Session) error {
	if hint, ok := session.(transport.RelayPolicyHint); ok {
		select {
		case h.got <- hint:
		default:
		}
	}
	if session != nil {
		_ = session.Close()
	}
	return nil
}

func TestAnswerQUICRelayOfferPropagatesRelayPolicyHint(t *testing.T) {
	relayPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	relaySrv := udprelay.NewServer(relayPC, udprelay.ServerConfig{CloseConnOnClose: true})
	go func() { _ = relaySrv.Serve() }()
	t.Cleanup(func() { _ = relaySrv.Close() })
	relayAddr := relayPC.LocalAddr().(*net.UDPAddr)

	for _, tc := range []struct {
		name              string
		allowDesktop      bool
		allowFileTransfer bool
	}{
		{name: "free_official_relay", allowDesktop: false, allowFileTransfer: false},
		{name: "pro_official_relay", allowDesktop: true, allowFileTransfer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cTok, err := udprelay.NewToken()
			if err != nil {
				t.Fatal(err)
			}
			dTok, err := udprelay.NewToken()
			if err != nil {
				t.Fatal(err)
			}
			sessionID := "sess-relay-policy-" + tc.name
			if err := relaySrv.RegisterSession(udprelay.SessionConfig{
				SessionID:   sessionID,
				ClientToken: cTok,
				DaemonToken: dTok,
				ExpiresAt:   time.Now().Add(time.Minute),
			}); err != nil {
				t.Fatal(err)
			}
			defer relaySrv.RemoveSession(sessionID)

			handler := &capturePolicySessionHandler{got: make(chan transport.RelayPolicyHint, 1)}
			runtime, clientPub := daemonRuntimeFixture(t, handler)
			runtime.daemonState = &cloudv1.DaemonStateRecord{
				DaemonId: "daemon-runtime-test", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE, StateRevision: 1,
			}
			runtime.markAgentReady("conn-relay-policy")
			runtime.markLifecycleAcknowledged("conn-relay-policy", 1)

			var peers sync.WaitGroup
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			ev := runtime.answerOffer(ctx, &cloudv1.AgentOffer{
				CorrelationId:   "corr-" + tc.name,
				SessionId:       sessionID,
				ClientPublicKey: clientPub,
				AccessMode:      cloudv1.CloudClientAccessMode_CLOUD_CLIENT_ACCESS_MODE_CAPABILITY,
				QuicRelay: &cloudv1.CloudQUICRelayConfig{
					Endpoint:          relayAddr.String(),
					DaemonToken:       dTok[:],
					MaxRateBps:        20_000_000,
					AllowDesktop:      tc.allowDesktop,
					AllowFileTransfer: tc.allowFileTransfer,
				},
			}, &peers)
			defer func() {
				cancel()
				peers.Wait()
			}()

			if ev.GetAnswer().GetPunchAnswer().GetTransport() != cloudprotocol.CloudTransportQUICRelayV1 {
				t.Fatalf("unexpected answer: %+v", ev)
			}

			clientRaw, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			clientRelay := udprelay.NewConn(clientRaw, relayAddr, cTok, cTok, udprelay.ConnConfig{})
			clientSess, err := quictransport.DialPacketConn(ctx, clientRelay, clientRelay.PeerAddr(), quictransport.PacketConnDialConfig{
				CloseConnOnClose: true,
			})
			if err != nil {
				_ = clientRelay.Close()
				t.Fatalf("DialPacketConn via udprelay: %v", err)
			}
			defer clientSess.Close()

			select {
			case hint := <-handler.got:
				if !hint.RelayRestricted() {
					t.Fatal("expected RelayRestricted() == true for official QUIC relay session")
				}
				if hint.AllowDesktop() != tc.allowDesktop || hint.AllowFileTransfer() != tc.allowFileTransfer {
					t.Fatalf("policy = (desktop=%v, file=%v), want (%v, %v)",
						hint.AllowDesktop(), hint.AllowFileTransfer(), tc.allowDesktop, tc.allowFileTransfer)
				}
			case <-ctx.Done():
				t.Fatal("timed out waiting for daemon session handler")
			}
		})
	}
}

func TestSelectPhysicalBindPathForFamily(t *testing.T) {
	noopBind := func(uintptr, string) error { return nil }
	mustCIDR := func(s string) net.IPNet {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		return *n
	}
	paths := []netpath.Path{
		{ID: "default", Name: "system default"},
		{ID: "interface:1", Name: "utun0", Virtual: true, Bind: noopBind, Addresses: []net.IPNet{mustCIDR("240e:1234::1/64")}},
		{ID: "interface:2", Name: "anpi0", Bind: noopBind, Addresses: []net.IPNet{mustCIDR("fe80::1/64")}},
		{ID: "interface:3", Name: "en0", Bind: noopBind, Addresses: []net.IPNet{mustCIDR("192.168.0.114/24")}},
		{ID: "interface:4", Name: "en1", Bind: noopBind, Addresses: []net.IPNet{mustCIDR("240e:476:983::1/64")}},
	}
	v4 := selectPhysicalBindPathForFamily(paths, false)
	if v4 == nil || v4.Name != "en0" {
		t.Fatalf("v4 bind path = %+v, want en0 (skipping link-local-only anpi0 and virtual utun0)", v4)
	}
	v6 := selectPhysicalBindPathForFamily(paths, true)
	if v6 == nil || v6.Name != "en1" {
		t.Fatalf("v6 bind path = %+v, want en1 with global IPv6", v6)
	}
}

type stubPunchSessionHandler struct {
	serve func(context.Context, transport.Session) error
}

func (h stubPunchSessionHandler) ServeSession(ctx context.Context, sess transport.Session) error {
	return h.serve(ctx, sess)
}

func TestDaemonAnswerPunchOfferIPv6LoopbackEndToEnd(t *testing.T) {
	clientPC, err := net.ListenPacket("udp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable in test environment: %v", err)
	}
	defer clientPC.Close()

	c2d, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	d2c, err := udppunch.GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	clientPort := clientPC.LocalAddr().(*net.UDPAddr).Port

	gotSession := make(chan transport.Session, 1)
	runtime, _ := daemonRuntimeFixture(t, stubPunchSessionHandler{
		serve: func(ctx context.Context, sess transport.Session) error {
			gotSession <- sess
			<-ctx.Done()
			return ctx.Err()
		},
	})
	runtime.daemonState = &cloudv1.DaemonStateRecord{
		DaemonId: "daemon-runtime-test", State: cloudv1.DaemonState_DAEMON_STATE_ACTIVE, StateRevision: 1,
	}
	runtime.markAgentReady("conn-punch-v6")
	runtime.markLifecycleAcknowledged("conn-punch-v6", 1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var peers sync.WaitGroup
	defer func() {
		cancel()
		peers.Wait()
	}()

	offer := &cloudv1.AgentOffer{
		CorrelationId: "corr-v6",
		SessionId:     "sess-v6",
		PunchOffer: &cloudv1.CloudPunchOffer{
			Transport:           cloudprotocol.CloudTransportQUICPunchV1,
			ClientToDaemonToken: c2d[:],
			DaemonToClientToken: d2c[:],
			Candidates: []*cloudv1.CloudPunchCandidate{{
				Ip:     "::1",
				Port:   uint32(clientPort),
				IsLan:  true,
				IsIpv6: true,
				Kind:   "host",
			}},
		},
	}

	ev := runtime.answerPunchOffer(ctx, offer, &peers, func(code, msg string) *cloudv1.AgentEvent {
		t.Fatalf("unexpected reject: %s: %s", code, msg)
		return nil
	})
	punchAns := ev.GetAnswer().GetPunchAnswer()
	if punchAns == nil {
		t.Fatalf("missing punch answer: %+v", ev)
	}
	var remoteV6 []udppunch.Candidate
	for _, c := range punchAns.GetCandidates() {
		if c.GetIsIpv6() {
			remoteV6 = append(remoteV6, udppunch.Candidate{
				Addr:   &net.UDPAddr{IP: net.ParseIP(c.GetIp()), Port: int(c.GetPort())},
				IsLAN:  c.GetIsLan(),
				IsIPv6: true,
			})
		}
	}
	if len(remoteV6) == 0 {
		t.Fatalf("expected IPv6 loopback candidate in daemon answer, got %+v", punchAns.GetCandidates())
	}

	res, err := udppunch.Punch(ctx, udppunch.Config{
		Controlling:         true,
		Sockets:             []udppunch.Socket{{Conn: clientPC, IsIPv6: true}},
		Candidates:          remoteV6,
		SendToken:           c2d,
		RecvToken:           d2c,
		AllowPrivateLearned: true,
	})
	if err != nil {
		t.Fatalf("IPv6 udppunch.Punch failed: %v", err)
	}
	if !res.IsIPv6 {
		t.Fatalf("expected IPv6 winner, got %+v", res)
	}

	clientSess, err := quictransport.DialPacketConn(ctx, res.Conn, res.RemoteAddr, quictransport.PacketConnDialConfig{
		CloseConnOnClose: true,
	})
	if err != nil {
		t.Fatalf("DialPacketConn over punched IPv6 failed: %v", err)
	}
	defer clientSess.Close()

	select {
	case daemonSess := <-gotSession:
		defer daemonSess.Close()
		cb, err := clientSess.PeerBinding()
		if err != nil {
			t.Fatal(err)
		}
		sb, err := daemonSess.PeerBinding()
		if err != nil {
			t.Fatal(err)
		}
		if cb != sb {
			t.Fatalf("IPv6 punched QUIC exporter bindings mismatch: %+v != %+v", cb, sb)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for daemon IPv6 QUIC session")
	}
}
