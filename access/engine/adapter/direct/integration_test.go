package direct_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	accesscontract "github.com/anytty/anytty/access/contract"
	accessdirect "github.com/anytty/anytty/access/direct"
	"github.com/anytty/anytty/access/engine/adapter/direct"
	"github.com/anytty/anytty/access/engine/adapter/e2etest"
	peeradapter "github.com/anytty/anytty/access/engine/adapter/peer"
	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	"github.com/anytty/anytty/access/files"
	poolprovider "github.com/anytty/anytty/access/provider/pool"
	terminalprovider "github.com/anytty/anytty/access/provider/terminal"
	remote "github.com/anytty/anytty/access/remote"
	accessserver "github.com/anytty/anytty/access/server"
	core "github.com/anytty/anytty/pool/core"
	providercore "github.com/anytty/anytty/pool/provider"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

func TestDirectCompletesQUICAuthHelloAndProtoAPI(t *testing.T) {
	fixture := newDirectFixture(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ready, err := fixture.dialer().Connect(ctx, fixture.attempt(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Close()
	result, err := ready.(clientruntime.ApplicationReadyPeerSession).ExecuteApplication(ctx, &apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_TerminalList{TerminalList: &apipb.TerminalListCommand{}},
	})
	if err != nil || result.GetTerminalList() == nil {
		t.Fatalf("Direct Proto API result=%#v err=%v", result, err)
	}
	if ready.Readiness().Identity.DeviceFingerprint != fixture.identity.Fingerprint || !ready.Readiness().AuthorizationVerified {
		t.Fatalf("Direct readiness=%+v", ready.Readiness())
	}
	directSession, ok := ready.(*direct.Session)
	if !ok || directSession.TransportSession() == nil {
		t.Fatalf("Direct ready session type = %T", ready)
	}
	if caps := directSession.TransportSession().Capabilities(); !caps.ReliableStreams || !caps.UnreliableMedia || caps.TransportKind != "quic" {
		t.Fatalf("Direct transport Session capabilities = %+v", caps)
	}
	if !ready.Readiness().SessionCapabilities.UnreliableMedia {
		t.Fatalf("Direct desktop media evidence = %+v", ready.Readiness().SessionCapabilities)
	}
}

func TestDirectFullSessionTerminalAndFileRoundTrip(t *testing.T) {
	fixture := newDirectFixture(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ready, err := fixture.dialer().Connect(ctx, fixture.attempt(t, 7))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ready.Close() }()
	session, ok := ready.(*direct.Session)
	if !ok {
		t.Fatalf("Direct ready session type = %T", ready)
	}

	created, err := session.TerminalCreate(ctx, &apipb.TerminalCreateCommand{Terminal: &apipb.TerminalCreateSpec{
		TerminalId: "direct-e2e", Name: "direct-e2e", Command: []string{"/bin/sh"}, Size: &apipb.TerminalSize{Cols: 80, Rows: 24},
	}})
	if err != nil {
		t.Fatalf("Direct terminal create: %v", err)
	}
	ref := created.GetTerminal().GetRef()
	if ref.GetTerminalId() != "direct-e2e" {
		t.Fatalf("Direct terminal create ref = %#v", ref)
	}
	list, err := session.TerminalList(ctx, &apipb.TerminalListCommand{})
	if err != nil {
		t.Fatalf("Direct terminal list: %v", err)
	}
	found := false
	for _, terminal := range list.GetTerminals() {
		if terminal.GetRef().GetTerminalId() == "direct-e2e" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Direct terminal list = %#v", list.GetTerminals())
	}

	attached, err := session.TerminalAttach(ctx, &apipb.TerminalAttachCommand{
		Terminal: ref, Mode: apipb.AttachmentMode_ATTACHMENT_MODE_COLLABORATOR,
		ResizePolicy: apipb.ResizePolicy_RESIZE_POLICY_OWNER, SurfaceId: "direct-e2e", ViewId: "e2e",
	})
	if err != nil {
		t.Fatalf("Direct terminal attach: %v", err)
	}
	attachment := attached.GetAttachment()
	if attachment.GetResource().GetKind() != apipb.ResourceKind_RESOURCE_KIND_TERMINAL_ATTACHMENT {
		t.Fatalf("Direct attachment resource = %#v", attachment.GetResource())
	}
	stream, err := session.OpenResourceStream(attachment.GetResource())
	if err != nil {
		t.Fatalf("Direct open attachment stream: %v", err)
	}
	defer func() { _ = stream.Close() }()
	if err := session.TerminalInput(ctx, &apipb.TerminalInputCommand{
		Attachment: attachment.GetResource(), Data: []byte("echo DIRECT-E2E-$(echo FULL)\r"),
	}); err != nil {
		t.Fatalf("Direct terminal input: %v", err)
	}
	if output := waitForDirectPTYOutput(t, ctx, stream, "DIRECT-E2E-FULL"); output == "" {
		t.Fatal("Direct PTY output did not reach the client")
	}

	content := make([]byte, 1<<20+12345)
	for index := range content {
		content[index] = byte(index * 31)
	}
	remotePath := filepath.Join(t.TempDir(), "direct-session.bin")
	e2etest.UploadFile(t, ctx, session, remotePath, content)
	if stored, err := os.ReadFile(remotePath); err != nil || !bytes.Equal(stored, content) {
		t.Fatalf("Direct uploaded file mismatch: bytes=%d err=%v", len(stored), err)
	}
	e2etest.DownloadFile(t, ctx, session, remotePath, content)

	if err := session.TerminalDetach(ctx, &apipb.TerminalDetachCommand{Attachment: attachment.GetResource()}); err != nil {
		t.Fatalf("Direct terminal detach: %v", err)
	}
	if err := session.TerminalKill(ctx, &apipb.TerminalKillCommand{Terminal: ref}); err != nil {
		t.Fatalf("Direct terminal kill: %v", err)
	}
	if err := session.TerminalRemove(ctx, &apipb.TerminalRemoveCommand{Terminal: ref}); err != nil {
		t.Fatalf("Direct terminal remove: %v", err)
	}
}

func TestDirectRedeemsShortClaimOverQUICAndTCPFallback(t *testing.T) {
	for _, tc := range []struct {
		name        string
		disableQUIC bool
	}{
		{name: "QUIC", disableQUIC: false},
		{name: "TCPTLSFallback", disableQUIC: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newDirectFixture(t, tc.disableQUIC)
			issued, err := fixture.store.IssuePairingClaim(remoteauth.PairingIssueOptions{
				Policy: remoteauth.DefaultPersistentPolicy(), TicketTTL: 10 * time.Minute, GrantLifetime: time.Hour, Now: fixture.now,
				Routes: []*remoteauthpb.EndpointRouteConfigV1{{SchemaVersion: 1, RouteId: "direct", Enabled: true, Route: &remoteauthpb.EndpointRouteConfigV1_DirectWebrtcTcp{DirectWebrtcTcp: &remoteauthpb.DirectWebRTCTCPRouteConfig{SignalingAddresses: []string{fixture.signalingAddress}, IceTcpAddresses: []string{fixture.iceAddress}}}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			clientIdentity, err := remoteauth.GenerateClientAccessIdentity("direct", rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			signer, err := remoteauth.NewPrivateClientAccessSigner(clientIdentity)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			result, err := (&direct.PairingConnector{
				Now:             func() time.Time { return fixture.now },
				QUICDialTimeout: 300 * time.Millisecond,
			}).Redeem(ctx, fixture.attempt(t, 201), remoteauth.ClientPairingRequest{
				ExpectedDeviceID: fixture.identity.DeviceID, ExpectedDeviceFingerprint: fixture.identity.Fingerprint,
				PairingClaimOffer: issued.OfferPayload, Identity: clientIdentity, Signer: signer, ClientLabel: "direct-claim-e2e",
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.TicketID != issued.Claims.TicketID || !bytes.Equal(result.Bundle, issued.BundlePayload) {
				t.Fatalf("Direct claim result=%#v", result)
			}
		})
	}
}

func TestDirectTCPMappingChangesLocatorsWithoutChangingIdentity(t *testing.T) {
	fixture := newDirectFixture(t, true)
	proxy := newTCPMappingProxy(t, fixture.signalingAddress)
	dialer := fixture.dialer()
	dialer.DisableQUIC = true
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ready, err := dialer.Connect(ctx, fixture.attemptWithLocators(t, 2, proxy.address(), proxy.address()))
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Close()
	if ready.Readiness().Identity.DeviceFingerprint != fixture.identity.Fingerprint || !ready.Readiness().IdentityVerified {
		t.Fatalf("mapped Direct readiness=%+v", ready.Readiness())
	}
	ds := ready.(*direct.Session)
	snap, ok := ds.ConnectionSnapshot(time.Now())
	if !ok || snap.RemoteProtocol != "tcp" {
		t.Fatalf("mapped snapshot=%+v ok=%v", snap, ok)
	}
}

func TestDirectFailsClosedForUnreachableAddresses(t *testing.T) {
	fixture := newDirectFixture(t, true)
	unreachable := closedTCPAddress(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	dialer := fixture.dialer()
	dialer.DisableQUIC = true
	if _, err := dialer.Connect(ctx, fixture.attemptWithLocators(t, 3, unreachable, unreachable)); err == nil {
		t.Fatal("unreachable address unexpectedly connected")
	} else {
		var runtimeErr *clientruntime.Error
		if !errors.As(err, &runtimeErr) || runtimeErr.Code != clientruntime.ErrorUnavailable || !runtimeErr.Retryable || !runtimeErr.Attempted {
			t.Fatalf("unreachable error = %#v, want attempted retryable unavailable", err)
		}
	}
}

func TestDirectTCPProbeDoesNotBlockSubsequentClients(t *testing.T) {
	fixture := newDirectFixture(t, true)
	// Simulate directprobe: raw TCP connect + immediate close without TLS ClientHello.
	probeConn, err := net.DialTimeout("tcp", fixture.signalingAddress, time.Second)
	if err != nil {
		t.Fatalf("TCP probe dial failed: %v", err)
	}
	_ = probeConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dialer := fixture.dialer()
	dialer.DisableQUIC = true
	ready, err := dialer.Connect(ctx, fixture.attempt(t, 11))
	if err != nil {
		t.Fatalf("Direct connect after TCP probe failed: %v", err)
	}
	_ = ready.Close()
}

func TestDirectHundredConnectionsAndListenerCleanup(t *testing.T) {
	fixture := newDirectFixture(t, false)
	dialer := fixture.dialer()
	for index := 0; index < 100; index++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		ready, err := dialer.Connect(ctx, fixture.attempt(t, clientruntime.SessionGeneration(index+1)))
		if err != nil {
			cancel()
			t.Fatalf("Direct connection %d: %v", index, err)
		}
		if err := ready.Close(); err != nil {
			cancel()
			t.Fatalf("close Direct connection %d: %v", index, err)
		}
		cancel()
		deadline := time.Now().Add(5 * time.Second)
		for fixture.closedSessions.Load() < int32(index+1) && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if fixture.closedSessions.Load() < int32(index+1) {
			t.Fatalf("daemon session %d did not observe protocol close", index)
		}
	}
	fixture.stop()
	for _, address := range []string{fixture.signalingAddress, fixture.iceAddress} {
		connection, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
		if err == nil {
			_ = connection.Close()
			t.Fatalf("listener %s remained reachable after Direct server shutdown", address)
		}
	}
}

func TestNilDirectDialerFailsWithoutPanic(t *testing.T) {
	fixture := newDirectFixture(t, false)
	var dialer *direct.Dialer
	if _, err := dialer.Connect(context.Background(), fixture.attempt(t, 102)); err == nil {
		t.Fatal("nil Direct dialer unexpectedly connected")
	}
}

type directFixture struct {
	identity         remoteauth.Identity
	credential       remoteauth.ClientAccessCredential
	store            *remoteauth.AccessStore
	now              time.Time
	signalingAddress string
	iceAddress       string
	server           *accessdirect.Server
	cancel           context.CancelFunc
	stopOnce         sync.Once
	closedSessions   *atomic.Int32
}

func newDirectFixture(t *testing.T, disableQUIC bool) *directFixture {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := remoteauth.NewIdentity("device-direct", privateKey)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("direct", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), identity, remoteauth.AccessStoreOptions{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	bundle, _, err := store.IssuePairingBundle(remoteauth.PairingIssueOptions{
		Policy: remoteauth.DefaultPersistentPolicy(), TicketTTL: time.Hour, GrantLifetime: time.Hour, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := remoteauth.EncodePairingBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	exchanged, err := store.RedeemPairingBundle(payload, clientIdentity.PublicKey, "direct-e2e", now)
	if err != nil {
		t.Fatal(err)
	}
	accessCore, stopAccessCore := startAccessCoreForRemoteTest(t, directCoreAccessService{store: store})
	t.Cleanup(stopAccessCore)
	acceptor := remote.SessionAcceptor{
		SessionCore: accessCore,
		Identity:    identity, AccessStore: store, Now: func() time.Time { return now },
	}
	closedSessions := &atomic.Int32{}
	ctx, cancel := context.WithCancel(context.Background())
	srv, err := accessdirect.Start(ctx, accessdirect.Options{
		Identity:        identity,
		SessionHandler:  countingHandler{inner: acceptor, closed: closedSessions},
		SignalingListen: "127.0.0.1:0",
		ICETCPListen:    "127.0.0.1:0",
		DisableQUIC:     disableQUIC,
		Now:             func() time.Time { return now },
	})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	sigAddr, iceAddr := srv.Addresses()
	fixture := &directFixture{
		identity: identity,
		credential: remoteauth.ClientAccessCredential{
			Version: 3, EndpointID: "direct", Identity: clientIdentity, CapabilityGrant: exchanged.Grant, UpdatedAt: now,
		},
		store: store, now: now, signalingAddress: sigAddr, iceAddress: iceAddr,
		server: srv, cancel: cancel, closedSessions: closedSessions,
	}
	t.Cleanup(func() { fixture.stop() })
	return fixture
}

func (fixture *directFixture) dialer() *direct.Dialer {
	return &direct.Dialer{
		Authorization: peeradapter.CapabilityAuthorizer{
			Credentials: directCredentialSource{credential: fixture.credential},
			Now:         func() time.Time { return fixture.now },
		},
		Now: func() time.Time { return fixture.now },
	}
}

func (fixture *directFixture) attempt(t *testing.T, generation clientruntime.SessionGeneration) clientruntime.AttemptRequest {
	return fixture.attemptWithLocators(t, generation, fixture.signalingAddress, fixture.iceAddress)
}

func (fixture *directFixture) target() endpoint.Endpoint {
	return endpoint.Endpoint{
		ID: "direct", DaemonIdentity: endpoint.DaemonIdentity{DeviceID: fixture.identity.DeviceID, DeviceFingerprint: fixture.identity.Fingerprint},
		Routes: map[endpoint.RouteID]endpoint.AccessRoute{"lan": {
			ID: "lan", Kind: endpoint.RouteDirectWebRTCTCP, Enabled: true, Source: endpoint.SourceManual, PolicySource: endpoint.SourceUser,
			CredentialRef: "credential:direct", SignalingAddresses: []string{fixture.signalingAddress}, ICETCPAddresses: []string{fixture.iceAddress},
		}},
	}
}

func (fixture *directFixture) attemptWithLocators(t *testing.T, generation clientruntime.SessionGeneration, signalingAddress, iceAddress string) clientruntime.AttemptRequest {
	t.Helper()
	target := fixture.target()
	route := target.Routes["lan"]
	route.SignalingAddresses = []string{signalingAddress}
	route.ICETCPAddresses = []string{iceAddress}
	target.Routes["lan"] = route
	attempt, err := clientruntime.NewAttemptRequest(target, "lan", generation, clientruntime.ConnectIntentInteractive)
	if err != nil {
		t.Fatal(err)
	}
	return attempt
}

type tcpMappingProxy struct {
	listener net.Listener
	target   string
}

func newTCPMappingProxy(t *testing.T, target string) *tcpMappingProxy {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxy := &tcpMappingProxy{listener: listener, target: target}
	go proxy.serve()
	t.Cleanup(func() { _ = listener.Close() })
	return proxy
}

func (proxy *tcpMappingProxy) address() string { return proxy.listener.Addr().String() }

func (proxy *tcpMappingProxy) serve() {
	for {
		incoming, err := proxy.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer incoming.Close()
			outgoing, err := net.Dial("tcp", proxy.target)
			if err != nil {
				return
			}
			defer outgoing.Close()
			done := make(chan struct{}, 2)
			go func() { _, _ = io.Copy(outgoing, incoming); done <- struct{}{} }()
			go func() { _, _ = io.Copy(incoming, outgoing); done <- struct{}{} }()
			<-done
		}()
	}
}

func closedTCPAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	return address
}

func (fixture *directFixture) stop() {
	fixture.stopOnce.Do(func() {
		fixture.cancel()
		fixture.server.Close()
	})
}

type directCredentialSource struct {
	credential remoteauth.ClientAccessCredential
}

type directCoreAccessService struct {
	store *remoteauth.AccessStore
}

func (directCoreAccessService) Identity(context.Context, []byte) (accesscontract.ClientAccessIdentity, error) {
	return accesscontract.ClientAccessIdentity{}, nil
}

func (directCoreAccessService) CreateTicket(context.Context, accesscontract.ClientAccessTicketRequest) (accesscontract.ClientAccessTicket, error) {
	return accesscontract.ClientAccessTicket{}, nil
}

func (directCoreAccessService) List(context.Context) ([]accesscontract.ClientAccessRecord, error) {
	return nil, nil
}

func (service directCoreAccessService) GrantActive(_ context.Context, grantID string, expiresAt, now time.Time) bool {
	return service.store.GrantActive(grantID, expiresAt, now)
}

func (directCoreAccessService) Revoke(context.Context, string) (accesscontract.ClientAccessRecord, error) {
	return accesscontract.ClientAccessRecord{}, errors.New("unused")
}

type countingHandler struct {
	inner  remote.SessionAcceptor
	closed *atomic.Int32
}

func (handler countingHandler) ServeSession(ctx context.Context, session transport.Session) error {
	err := handler.inner.ServeSession(ctx, session)
	handler.closed.Add(1)
	return err
}

func (source directCredentialSource) ResolveClientCredential(context.Context, string, string) (remoteauth.ClientAccessCredential, error) {
	return source.credential, nil
}

func waitForDirectPTYOutput(t *testing.T, ctx context.Context, stream clientruntime.ResourceStream, needle string) string {
	t.Helper()
	output := &strings.Builder{}
	for {
		typ, payload, err := stream.Receive(ctx)
		if err != nil {
			t.Fatalf("receive Direct attachment frame: %v; output=%q", err, output.String())
		}
		switch typ {
		case wire.TypePTYOutput:
			output.Write(payload)
			if strings.Contains(output.String(), needle) {
				return output.String()
			}
		case wire.TypeError:
			t.Fatalf("Direct attachment stream error: %s", string(payload))
		case wire.TypeClosed, wire.TypeSyncLost:
			t.Fatalf("Direct attachment stream closed before %q; output=%q", needle, output.String())
		}
	}
}

func startAccessCoreForRemoteTest(t *testing.T, accessService accesscontract.ClientAccessService) (*accessserver.Server, func()) {
	t.Helper()
	providerSocket := filepath.Join(t.TempDir(), "core-provider.sock")
	coreServer := core.NewServer(
		core.WithSocketPath(providerSocket),
	)
	ctx, cancel := context.WithCancel(context.Background())
	providerServer, err := providercore.New(coreServer, providercore.Config{Socket: providerSocket})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- providerServer.ListenAndServe(ctx) }()
	t.Cleanup(func() { _ = providerServer.Shutdown(context.Background()) })
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(providerSocket); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	accessCore, err := accessserver.New(accessserver.Config{
		Socket: filepath.Join(t.TempDir(), "access.sock"),
		Auth:   &accessserver.AuthServices{Access: accessService},
		Files:  files.Config{TransferDir: filepath.Join(t.TempDir(), "transfers")},
		Provider: func(dialCtx context.Context) (terminalprovider.Provider, error) {
			return poolprovider.DialTerminal(dialCtx, providerSocket)
		},
	})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	return accessCore, func() {
		_ = accessCore.Close()
		cancel()
		_ = coreServer.Shutdown(context.Background())
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}
