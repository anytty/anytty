package server

import (
	"context"
	"testing"
	"time"

	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

var (
	_ transport.Session        = (*memory.Session)(nil)
	_ transport.ReasonedCloser = (*session)(nil)
)

func requireNoRawTransport(t *testing.T, session transport.Session) {
	t.Helper()
	if legacy, ok := session.(transport.Transport); ok {
		t.Fatalf("transport.Session %T also implements legacy transport.Transport (%T); Session owns the single reader", session, legacy)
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
			ctx, cancel := context.WithTimeout(context.Background(), sessionModeTimeout)
			defer cancel()
			clientSession, serverSession, err := memory.NewSessionPair()
			if err != nil {
				t.Fatalf("NewSessionPair: %v", err)
			}
			defer clientSession.Close()
			defer serverSession.Close()
			clientControl, err := clientSession.OpenStream(ctx, transport.StreamSpec{StreamID: "control", ResourceKind: controlStreamResourceKind})
			if err != nil {
				t.Fatalf("open control: %v", err)
			}
			serverControl, err := serverSession.AcceptStream(ctx)
			if err != nil {
				t.Fatalf("accept control: %v", err)
			}
			session, err := newAccessSession(&Server{}, serverSession, serverControl)
			if err != nil {
				t.Fatalf("newSession: %v", err)
			}
			reasonCh := make(chan remoteauthpb.SessionCloseReason, 1)
			go func() {
				frame, err := clientControl.Recv(ctx)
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
			select {
			case got := <-reasonCh:
				if got != testCase.want {
					t.Fatalf("wire close reason = %s, want %s", got, testCase.want)
				}
			case <-time.After(sessionModeTimeout):
				t.Fatal("close reason frame was not received")
			}
		})
	}
}
