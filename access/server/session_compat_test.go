package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

// Phase 1 keeps access/server on the legacy raw transport.Transport path.
// transport.Session deliberately does not expose raw Send/Recv and starts its
// own streammux reader; a single connection must never run both readers. These
// tests document that exclusivity and never start a dual-reader race.
var (
	_ transport.Transport      = (*memory.Transport)(nil)
	_ transport.Session        = (*memory.Session)(nil)
	_ transport.ReasonedCloser = (*session)(nil)
)

func requireLegacyTransport(t *testing.T, value any) transport.Transport {
	t.Helper()
	connection, ok := value.(transport.Transport)
	if !ok {
		t.Fatalf("%T is not a legacy transport.Transport; access/server must stay on the raw path in Phase 1", value)
	}
	return connection
}

func requireNoRawTransport(t *testing.T, session transport.Session) {
	t.Helper()
	if legacy, ok := session.(transport.Transport); ok {
		t.Fatalf("transport.Session %T also implements legacy transport.Transport (%T); raw and Session paths must stay mutually exclusive", session, legacy)
	}
}

func TestLegacyRawTransportStillServesAccessProtocol(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{cfg: Config{Logger: logger}}
	client, serverConn := memory.NewPair()
	defer client.Close()

	session, err := newSession(server, requireLegacyTransport(t, serverConn))
	if err != nil {
		t.Fatalf("newSession: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- session.run(ctx) }()

	helloPayload, err := internalprotocol.EncodeHelloPayload(internalprotocol.Hello{Version: wire.Version, Server: ModuleName})
	if err != nil {
		t.Fatal(err)
	}
	helloFrame, err := wire.EncodeFrame(0, wire.TypeHello, helloPayload)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Send(helloFrame); err != nil {
		t.Fatalf("send legacy hello: %v", err)
	}
	raw, err := client.Recv()
	if err != nil {
		t.Fatalf("receive legacy hello response: %v", err)
	}
	channel, typ, payload, err := wire.DecodeFrame(raw)
	if err != nil {
		t.Fatalf("decode legacy hello response: %v", err)
	}
	if channel != 0 || typ != wire.TypeHello {
		t.Fatalf("legacy hello response channel=%d type=%d, want channel 0 type %d", channel, typ, wire.TypeHello)
	}
	if _, err := internalprotocol.DecodeHelloPayload(payload); err != nil {
		t.Fatalf("decode legacy hello payload: %v", err)
	}

	_ = client.Close()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("legacy session run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("legacy session did not stop after the raw transport closed")
	}
}

func TestSessionDoesNotImplementLegacyTransport(t *testing.T) {
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer clientSession.Close()
	defer serverSession.Close()
	requireNoRawTransport(t, clientSession)
	requireNoRawTransport(t, serverSession)
}

func TestLegacyAndSessionTransportPathsAreMutuallyExclusive(t *testing.T) {
	// access/server newSession/ServeTransport accept a legacy transport.Transport
	// only in Phase 1. A transport.Session owns the single streammux reader, so
	// this test never starts Session.AcceptStream on a connection already served
	// by the raw path; doing so would create two competing readers.
	client, serverConn := memory.NewPair()
	defer client.Close()
	requireLegacyTransport(t, serverConn)

	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	defer clientSession.Close()
	defer serverSession.Close()
	requireNoRawTransport(t, clientSession)
	requireNoRawTransport(t, serverSession)
}

func TestSessionCloseReasonProtoMapping(t *testing.T) {
	cases := []struct {
		reason sessions.CloseReason
		want   remoteauthpb.SessionCloseReason
	}{
		{sessions.CloseReasonUnspecified, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_NORMAL},
		{sessions.CloseReasonNormal, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_NORMAL},
		{sessions.CloseReasonAuthRevoked, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED},
		{sessions.CloseReasonAuthExpired, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_EXPIRED},
		{sessions.CloseReasonEphemeralEnded, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_EPHEMERAL_ENDED},
		{sessions.CloseReasonHostDenied, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_HOST_DENIED},
	}
	for _, testCase := range cases {
		if got := sessionCloseReasonProto(testCase.reason); got != testCase.want {
			t.Errorf("sessionCloseReasonProto(%s) = %s, want %s", testCase.reason, got, testCase.want)
		}
	}
}

func TestSessionCloseReasonWireMapping(t *testing.T) {
	cases := []struct {
		reason sessions.CloseReason
		want   remoteauthpb.SessionCloseReason
	}{
		{sessions.CloseReasonUnspecified, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_NORMAL},
		{sessions.CloseReasonNormal, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_NORMAL},
		{sessions.CloseReasonAuthRevoked, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_REVOKED},
		{sessions.CloseReasonAuthExpired, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_AUTH_EXPIRED},
		{sessions.CloseReasonEphemeralEnded, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_EPHEMERAL_ENDED},
		{sessions.CloseReasonHostDenied, remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_HOST_DENIED},
	}
	for _, testCase := range cases {
		t.Run(testCase.reason.String(), func(t *testing.T) {
			client, serverConn := memory.NewPair()
			defer client.Close()
			session := &session{conn: serverConn}
			reasonCh := make(chan remoteauthpb.SessionCloseReason, 1)
			go func() {
				frame, err := client.Recv()
				if err != nil {
					reasonCh <- remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_UNSPECIFIED
					return
				}
				_, typ, payload, err := wire.DecodeFrame(frame)
				if err != nil || typ != wire.TypeSessionClose {
					reasonCh <- remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_UNSPECIFIED
					return
				}
				reason, err := internalprotocol.DecodeSessionClosePayloadReason(payload)
				if err != nil {
					reasonCh <- remoteauthpb.SessionCloseReason_SESSION_CLOSE_REASON_UNSPECIFIED
					return
				}
				reasonCh <- reason
			}()
			if err := session.CloseWithReason(testCase.reason); err != nil {
				t.Fatalf("CloseWithReason: %v", err)
			}
			if got := <-reasonCh; got != testCase.want {
				t.Fatalf("wire close reason = %s, want %s", got, testCase.want)
			}
		})
	}
}
