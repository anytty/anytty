package server

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

const sessionModeTimeout = 3 * time.Second

type testBindingSession struct {
	transport.Session
	binding    transport.ChannelBinding
	bindingErr error
}

func (session *testBindingSession) PeerBinding() (transport.ChannelBinding, error) {
	return session.binding, session.bindingErr
}

func newSessionModeServer() *Server {
	return &Server{cfg: Config{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
}

func sessionModeContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), sessionModeTimeout)
}

func startServeSession(t *testing.T, server *Server, ctx context.Context, session transport.Session) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		done <- server.ServeSession(ctx, session)
	}()
	return done
}

func waitServeSession(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(sessionModeTimeout):
		t.Fatal("ServeSession did not return")
		return nil
	}
}

func openControlStream(t *testing.T, ctx context.Context, client transport.Session) transport.MessageStream {
	t.Helper()
	control, err := client.OpenStream(ctx, transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: controlStreamResourceKind,
	})
	if err != nil {
		t.Fatalf("open control stream: %v", err)
	}
	return control
}

func sendControlFrame(t *testing.T, ctx context.Context, control transport.MessageStream, channel uint16, typ uint8, payload []byte) {
	t.Helper()
	frame, err := wire.EncodeFrame(channel, typ, payload)
	if err != nil {
		t.Fatalf("encode control frame: %v", err)
	}
	if err := control.Send(ctx, frame); err != nil {
		t.Fatalf("send control frame type %d: %v", typ, err)
	}
}

func recvControlFrame(t *testing.T, ctx context.Context, control transport.MessageStream) (uint16, uint8, []byte) {
	t.Helper()
	frame, err := control.Recv(ctx)
	if err != nil {
		t.Fatalf("recv control frame: %v", err)
	}
	channel, typ, payload, err := wire.DecodeFrame(frame)
	if err != nil {
		t.Fatalf("decode control frame: %v", err)
	}
	return channel, typ, payload
}

func helloOverControl(t *testing.T, ctx context.Context, control transport.MessageStream) {
	t.Helper()
	payload, err := internalprotocol.EncodeHelloPayload(internalprotocol.Hello{Version: wire.Version, Server: ModuleName})
	if err != nil {
		t.Fatalf("encode hello: %v", err)
	}
	sendControlFrame(t, ctx, control, 0, wire.TypeHello, payload)

	channel, typ, responsePayload := recvControlFrame(t, ctx, control)
	if channel != 0 || typ != wire.TypeHello {
		t.Fatalf("hello response channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeHello)
	}
	if _, err := internalprotocol.DecodeHelloPayload(responsePayload); err != nil {
		t.Fatalf("decode hello response: %v", err)
	}
}

func TestServeSessionLocalUnixBindingWithoutRemoteInfo(t *testing.T) {
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := startServeSession(t, newSessionModeServer(), ctx, serverSession)

	control := openControlStream(t, ctx, client)
	helloOverControl(t, ctx, control)

	cancel()
	if err := waitServeSession(t, done); !errors.Is(err, context.Canceled) && err != nil {
		t.Fatalf("ServeSession = %v, want context.Canceled or nil", err)
	}
}

func TestServeSessionRemoteBindingWithoutRemoteInfoIsDenied(t *testing.T) {
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	wrapped := &testBindingSession{
		Session: serverSession,
		binding: transport.ChannelBinding{
			Kind: transport.ChannelBindingTLSExporter,
			Hash: sha256.Sum256([]byte("remote-without-auth")),
		},
	}
	err = newSessionModeServer().ServeSession(context.Background(), wrapped)
	if !errors.Is(err, errSessionAuthenticationRequired) {
		t.Fatalf("ServeSession = %v, want errSessionAuthenticationRequired", err)
	}
	if reason := serverSession.CloseReason(); reason != transport.CloseReasonHostDenied {
		t.Fatalf("session close reason = %s, want host_denied", reason)
	}
	select {
	case <-client.Done():
	case <-time.After(sessionModeTimeout):
		t.Fatal("peer did not observe the host-denied session close")
	}
}

func TestServeSessionRemoteBindingWithRemoteInfoIsAccepted(t *testing.T) {
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	wrapped := &testBindingSession{
		Session: serverSession,
		binding: transport.ChannelBinding{
			Kind: transport.ChannelBindingDTLSCertSHA256,
			Hash: sha256.Sum256([]byte("remote-with-auth")),
		},
	}
	ctx, cancel := context.WithCancel(sessions.WithRemoteSessionInfo(context.Background(), sessions.RemoteSessionInfo{
		SessionID:   "remote-session-1",
		PrincipalID: "subject-1",
		ClientLabel: "session-mode-test",
	}))
	done := startServeSession(t, newSessionModeServer(), ctx, wrapped)

	control := openControlStream(t, ctx, client)
	helloOverControl(t, ctx, control)

	cancel()
	if err := waitServeSession(t, done); !errors.Is(err, context.Canceled) && err != nil {
		t.Fatalf("ServeSession = %v, want context.Canceled or nil", err)
	}
}

func TestServeSessionEmptyControlResourceKindAccepted(t *testing.T) {
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := startServeSession(t, newSessionModeServer(), ctx, serverSession)

	// Empty ResourceKind is accepted for test/compat clients; the production
	// recommendation is still "control".
	control, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "control-without-kind"})
	if err != nil {
		t.Fatalf("open control stream: %v", err)
	}
	helloOverControl(t, ctx, control)

	cancel()
	if err := waitServeSession(t, done); !errors.Is(err, context.Canceled) && err != nil {
		t.Fatalf("ServeSession = %v, want context.Canceled or nil", err)
	}
}

func TestServeSessionControlRequestDispatches(t *testing.T) {
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startServeSession(t, newSessionModeServer(), ctx, serverSession)

	control := openControlStream(t, ctx, client)
	helloOverControl(t, ctx, control)

	// A valid api.execute request must round-trip over the control stream. The
	// auth family is unsupported in this minimal server, so the typed error
	// still proves the request was decoded, routed and answered as TypeResponse.
	commandPayload, err := internalprotocol.EncodeApplicationCommand(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_ClientAccessIdentity{
			ClientAccessIdentity: &apipb.ClientAccessIdentityCommand{},
		},
	})
	if err != nil {
		t.Fatalf("encode command: %v", err)
	}
	requestPayload, err := internalprotocol.EncodeRequestPayload(internalprotocol.Request{
		ID:     1,
		Method: "api.execute",
		Params: commandPayload,
	})
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	sendControlFrame(t, ctx, control, 0, wire.TypeRequest, requestPayload)
	channel, typ, responsePayload := recvControlFrame(t, ctx, control)
	if channel != 0 || typ != wire.TypeResponse {
		t.Fatalf("request response channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeResponse)
	}
	if _, err := internalprotocol.DecodeResponsePayload(responsePayload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	cancel()
	if err := waitServeSession(t, done); !errors.Is(err, context.Canceled) && err != nil {
		t.Fatalf("ServeSession = %v, want context.Canceled or nil", err)
	}
}

func TestServeSessionUnboundResourceStreamResetKeepsControlUsable(t *testing.T) {
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := startServeSession(t, newSessionModeServer(), ctx, serverSession)

	control := openControlStream(t, ctx, client)
	helloOverControl(t, ctx, control)

	resource, err := client.OpenStream(ctx, transport.StreamSpec{
		StreamID:     "unbound-resource",
		ResourceKind: "terminal_attachment",
	})
	if err != nil {
		t.Fatalf("open resource stream: %v", err)
	}
	resourceCtx, resourceCancel := context.WithTimeout(ctx, sessionModeTimeout)
	defer resourceCancel()
	if _, err := resource.Recv(resourceCtx); !errors.Is(err, transport.ErrStreamReset) {
		t.Fatalf("resource Recv = %v, want ErrStreamReset", err)
	}

	// The reset is stream-scoped: the control channel must still answer.
	payload, err := internalprotocol.EncodeHelloPayload(internalprotocol.Hello{Version: wire.Version, Server: ModuleName})
	if err != nil {
		t.Fatalf("encode second hello: %v", err)
	}
	sendControlFrame(t, ctx, control, 0, wire.TypeHello, payload)
	channel, typ, _ := recvControlFrame(t, ctx, control)
	if channel != 0 || typ != wire.TypeError {
		t.Fatalf("control after resource reset channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeError)
	}

	cancel()
	if err := waitServeSession(t, done); !errors.Is(err, context.Canceled) && err != nil {
		t.Fatalf("ServeSession = %v, want context.Canceled or nil", err)
	}
}

func TestServeSessionControlSessionClose(t *testing.T) {
	client, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer client.Close()

	ctx, cancel := sessionModeContext(t)
	defer cancel()
	done := startServeSession(t, newSessionModeServer(), ctx, serverSession)

	control := openControlStream(t, ctx, client)
	helloOverControl(t, ctx, control)

	payload, err := internalprotocol.EncodeSessionClosePayloadWithReason(remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_NORMAL)
	if err != nil {
		t.Fatalf("encode session close: %v", err)
	}
	sendControlFrame(t, ctx, control, 0, wire.TypeSessionClose, payload)
	if err := waitServeSession(t, done); err != nil {
		t.Fatalf("ServeSession after TypeSessionClose = %v", err)
	}
}
