package server_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/access/assist"
	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/access/desktop"
	clientendpoint "github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	terminalprovider "github.com/anytty/anytty/access/provider/terminal"
	"github.com/anytty/anytty/access/remote"
	accessruntime "github.com/anytty/anytty/access/runtime"
	accessserver "github.com/anytty/anytty/access/server"
	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

type assistDesktopService struct {
	mu      sync.Mutex
	opened  []desktop.OpenRequest
	inputs  [][]byte
	session *assistDesktopSession
}

func (service *assistDesktopService) Open(_ context.Context, request desktop.OpenRequest, _ desktop.MediaSink) (desktop.EndpointSession, desktop.OpenResult, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.opened = append(service.opened, request)
	session := &assistDesktopSession{service: service, done: make(chan struct{})}
	service.session = session
	return session, desktop.OpenResult{
		Width: 1280, Height: 832, ViewOnly: request.ViewOnly, Displays: []desktop.DisplayInfo{{ID: 1, Primary: true}},
	}, nil
}

func (service *assistDesktopService) inputCount() int {
	service.mu.Lock()
	defer service.mu.Unlock()
	return len(service.inputs)
}

type assistDesktopSession struct {
	service *assistDesktopService
	done    chan struct{}
	once    sync.Once
}

func (session *assistDesktopSession) Start(context.Context) error { return nil }

func (session *assistDesktopSession) SetViewOnly(bool) error { return nil }

func (session *assistDesktopSession) HandleInput(payload []byte) {
	session.service.mu.Lock()
	session.service.inputs = append(session.service.inputs, append([]byte(nil), payload...))
	session.service.mu.Unlock()
}

func (session *assistDesktopSession) Done() <-chan struct{} { return session.done }

func (session *assistDesktopSession) Close() error {
	session.once.Do(func() { close(session.done) })
	return nil
}

func newAssistE2EServer(t *testing.T, store *remoteauth.AccessStore, registry *sessions.Registry, service desktop.EndpointService) *accessserver.Server {
	t.Helper()
	server, err := accessserver.New(accessserver.Config{
		Socket:  filepath.Join(t.TempDir(), "unused.sock"),
		Tracker: registry,
		EphemeralEnd: func(grantID string) {
			_ = store.RevokeEphemeralGrant(grantID)
		},
		Desktop: service,
		Provider: func(context.Context) (terminalprovider.Provider, error) {
			return nil, errors.New("terminal provider is not used by assist e2e")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server
}

func assistTestBinding(t *testing.T) remoteauth.ChannelBinding {
	t.Helper()
	binding, err := remoteauth.DTLSChannelBinding("sha-256:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33:33")
	if err != nil {
		t.Fatal(err)
	}
	return binding
}

type assistBoundSession struct {
	transport.Session
	binding transport.ChannelBinding
}

func (session *assistBoundSession) PeerBinding() (transport.ChannelBinding, error) {
	return session.binding, nil
}

// TestAssistApprovalViewOnlyDisconnectRevokesEphemeralGrant covers the Phase C
// acceptance path: a code becomes a host consent request, the host approves
// view-only, input is rejected, and closing the session destroys the ephemeral
// grant so the same code/credential cannot be reused.
func TestAssistApprovalViewOnlyDisconnectRevokesEphemeralGrant(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	identity, err := remoteauth.NewIdentity("assist-e2e-host", ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x7a}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteauth.LoadAccessStore(t.TempDir(), identity, remoteauth.AccessStoreOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	broker := assist.NewBroker(assist.BrokerOptions{Random: bytes.NewReader(bytes.Repeat([]byte{0x7b}, 32*1024))})
	code, err := broker.CreateCode(ctx, assist.CreateCodeOptions{
		TTL: time.Minute, MaxLevel: remoteauth.AccessLevelViewOnly,
	})
	if err != nil {
		t.Fatal(err)
	}

	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	service := &assistDesktopService{}
	server := newAssistE2EServer(t, store, registry, service)
	clientIdentity, err := remoteauth.GenerateClientAccessIdentity("assist-e2e-client", bytes.NewReader(bytes.Repeat([]byte{0x7c}, 512)))
	if err != nil {
		t.Fatal(err)
	}
	signer, err := remoteauth.NewPrivateClientAccessSigner(clientIdentity)
	if err != nil {
		t.Fatal(err)
	}
	binding := assistTestBinding(t)

	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- (remote.SessionAcceptor{
			SessionCore: server, Identity: identity, AccessStore: store, Assist: broker,
		}).ServeSession(ctx, &assistBoundSession{Session: serverSession, binding: binding.TransportBinding()})
	}()
	control, err := clientSession.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		t.Fatalf("open assist control stream: %v", err)
	}
	carrier, err := remoteauth.NewMessageStreamTransport(control, clientSession.Done())
	if err != nil {
		t.Fatalf("assist handshake carrier: %v", err)
	}

	pendingSeen := make(chan assist.PendingConsent, 1)
	result, err := (remoteauth.ClientAssistHandshake{}).Join(ctx, carrier, remoteauth.ClientAssistRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		AssistCode: code.Code, ClientLabel: "assist phone", RequestedLevel: remoteauth.AccessLevelFull,
		Identity: clientIdentity, Signer: signer, ChannelBinding: binding,
		OnWaitingConsent: func(requestID string, _ time.Time) {
			pending := broker.ListPending()
			if len(pending) != 1 || pending[0].RequestID != requestID {
				t.Errorf("pending consent = %+v, want request %s", pending, requestID)
			}
			if len(pending) == 1 {
				pendingSeen <- pending[0]
			}
			if err := broker.Decide(ctx, requestID, true, remoteauth.AccessLevelViewOnly); err != nil {
				t.Errorf("decide assist consent: %v", err)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.GrantID == "" || result.Policy.Mode != remoteauth.GrantModeEphemeral || result.Policy.Level != remoteauth.AccessLevelViewOnly {
		t.Fatalf("assist result = %#v", result)
	}
	select {
	case pending := <-pendingSeen:
		if pending.AssistCode != code.Code || pending.RequestedLevel != remoteauth.AccessLevelViewOnly {
			t.Fatalf("pending consent = %#v", pending)
		}
	case <-ctx.Done():
		t.Fatal("host never saw the pending assistance consent")
	}

	client, err := internalprotocol.NewSessionClient(clientSession, control)
	if err != nil {
		t.Fatalf("NewSessionClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Hello(ctx, internalprotocol.Hello{Version: wire.Version, Client: "assist-e2e-client"}); err != nil {
		t.Fatal(err)
	}
	application, err := clientruntime.NewApplicationSession(clientruntime.EndpointSessionStamp{
		EndpointID: clientendpoint.EndpointID("local"),
		RouteID:    clientendpoint.RouteID("assist-e2e"),
		Generation: 1,
	}, client)
	if err != nil {
		t.Fatal(err)
	}

	opened, err := application.DesktopSessionOpen(ctx, &apipb.DesktopSessionOpenCommand{})
	if err != nil {
		t.Fatalf("desktop open: %v", err)
	}
	if !opened.GetViewOnly() {
		t.Fatal("view-only assistance grant was not enforced on desktop open")
	}
	service.mu.Lock()
	openRequests := append([]desktop.OpenRequest(nil), service.opened...)
	service.mu.Unlock()
	if len(openRequests) != 1 || !openRequests[0].ViewOnly {
		t.Fatalf("desktop endpoint open requests = %+v", openRequests)
	}

	token := opened.GetResource().GetOpaqueToken()
	if len(token) < 2 {
		t.Fatal("desktop resource token is missing its channel")
	}
	channel := binary.BigEndian.Uint16(token[:2])
	_, stopFrames := client.Stream(channel)
	defer stopFrames()
	if err := client.SendDesktopFrame(channel, wire.TypeDesktopInput, []byte(`{"type":"key","keyCode":4,"down":true,"text":"a"}`)); err != nil {
		t.Fatalf("send view-only desktop input: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := service.inputCount(); got != 0 {
		t.Fatalf("view-only session forwarded %d desktop input frames", got)
	}

	if err := application.DesktopSessionControl(ctx, &apipb.DesktopSessionControlCommand{
		Resource: opened.GetResource(), ViewOnly: false,
	}); err == nil {
		t.Fatal("view-only session could request control mode")
	}
	if _, err := application.TerminalCreate(ctx, &apipb.TerminalCreateCommand{Terminal: &apipb.TerminalCreateSpec{
		TerminalId: "assist-denied", Command: []string{"/bin/cat"}, Size: &apipb.TerminalSize{Cols: 20, Rows: 5},
	}}); err == nil {
		t.Fatal("view-only session could create a terminal")
	}

	active := registry.ListActive()
	if len(active) != 1 || active[0].Mode != remoteauth.GrantModeEphemeral || active[0].Level != remoteauth.AccessLevelViewOnly {
		t.Fatalf("active sessions = %+v", active)
	}

	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-serverDone:
	case <-ctx.Done():
		t.Fatal("assist session did not stop after client disconnect")
	}
	if active := registry.ListActive(); len(active) != 0 {
		t.Fatalf("active sessions after disconnect = %+v", active)
	}
	if store.RevokeEphemeralGrant(result.GrantID) {
		t.Fatal("ephemeral grant survived session disconnect")
	}

	// The same 9-digit code must be consumed, even with a fresh client identity.
	retryClient, retryServer, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair retry: %v", err)
	}
	defer retryClient.Close()
	go func() {
		_ = (remote.SessionAcceptor{
			SessionCore: server, Identity: identity, AccessStore: store, Assist: broker,
		}).ServeSession(ctx, &assistBoundSession{Session: retryServer, binding: binding.TransportBinding()})
	}()
	retryControl, err := retryClient.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		t.Fatalf("open retry control stream: %v", err)
	}
	retryCarrier, err := remoteauth.NewMessageStreamTransport(retryControl, retryClient.Done())
	if err != nil {
		t.Fatalf("retry handshake carrier: %v", err)
	}
	_, retryErr := (remoteauth.ClientAssistHandshake{}).Join(ctx, retryCarrier, remoteauth.ClientAssistRequest{
		ExpectedDeviceID: identity.DeviceID, ExpectedDeviceFingerprint: identity.Fingerprint,
		AssistCode: code.Code, ClientLabel: "assist retry", RequestedLevel: remoteauth.AccessLevelViewOnly,
		Identity: clientIdentity, Signer: signer, ChannelBinding: binding,
	})
	if remoteauth.HandshakeCodeOf(retryErr) != remoteauthpb.AuthErrorCode_AUTH_ERROR_CODE_ASSIST_CODE_INVALID {
		t.Fatalf("reused assist code error = %v, want ASSIST_CODE_INVALID", retryErr)
	}
}

type assistTestRemote struct {
	accesscontract.RemoteService
}

// TestLocalOwnerCanDriveAssistHostControls covers the local-web management
// path used by the host consent dialog and floating control bar. A local
// session has no remote grant, so it is the owner and may create codes and
// inspect active sessions without any account login.
func TestLocalOwnerCanDriveAssistHostControls(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	registry := sessions.NewRegistry()
	t.Cleanup(registry.CloseAll)
	broker := assist.NewBroker(assist.BrokerOptions{Random: bytes.NewReader(bytes.Repeat([]byte{0x6d}, 16*1024))})
	server, err := accessserver.New(accessserver.Config{
		Socket:  filepath.Join(t.TempDir(), "local-assist.sock"),
		Tracker: registry,
		Auth: &accessserver.AuthServices{
			Remote: assistTestRemote{},
			Active: accessruntime.ActiveSessions{Registry: registry},
			Assist: accessruntime.AssistService{Broker: broker},
		},
		Provider: func(context.Context) (terminalprovider.Provider, error) {
			return nil, errors.New("terminal provider is not used by local assist controls")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })

	client, serverSession := newMemorySessionAccessClient(t, ctx, "local-web-assist")
	t.Cleanup(func() { _ = client.Close() })
	done := make(chan error, 1)
	go func() { done <- server.ServeSession(ctx, serverSession) }()
	if err := client.Hello(ctx, internalprotocol.Hello{Version: wire.Version, Client: "local-web-assist"}); err != nil {
		t.Fatal(err)
	}
	application, err := clientruntime.NewApplicationSession(clientruntime.EndpointSessionStamp{
		EndpointID: clientendpoint.EndpointID("local"), RouteID: clientendpoint.RouteID("local-web"), Generation: 1,
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	code, err := application.AssistCodeCreate(ctx, &apipb.AssistCodeCreateCommand{
		TtlSeconds: 60, MaxLevel: remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY,
	})
	if err != nil {
		t.Fatalf("local owner assist code create: %v", err)
	}
	if code.GetAssistCode() == "" || code.GetLanPin() == "" {
		t.Fatalf("assist code result = %+v", code)
	}
	pending, err := application.AssistConsentList(ctx, &apipb.AssistConsentListCommand{})
	if err != nil || len(pending.GetRequests()) != 0 {
		t.Fatalf("assist consent list = %+v, %v", pending, err)
	}
	active, err := application.ActiveSessionList(ctx, &apipb.ActiveSessionListCommand{})
	if err != nil || len(active.GetSessions()) != 0 {
		t.Fatalf("active session list = %+v, %v", active, err)
	}
	_ = client.Close()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("local assist control session did not stop")
	}
}
