package server

import (
	"context"
	"testing"

	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

func TestViewOnlyAllowsDesktopReadOnlyAndDeniesFullCommands(t *testing.T) {
	session := &session{info: sessions.RemoteSessionInfo{
		SessionID: "session-view", GrantID: "grant-view", PrincipalID: "subject",
		Level: remoteauth.AccessLevelViewOnly, Mode: remoteauth.GrantModePersistent,
	}}
	if routeErr := session.requireFullAccess(); routeErr == nil || routeErr.apiError.GetCode() != apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN {
		t.Fatalf("requireFullAccess = %v", routeErr)
	}
	open := &apipb.DesktopSessionOpenCommand{ViewOnly: false}
	command := &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_DesktopSessionOpen{DesktopSessionOpen: open}}
	if err := session.authorizeCommand(command); err != nil || !open.GetViewOnly() {
		t.Fatalf("desktop open was not forced view-only: %v", err)
	}
	if err := session.authorizeCommand(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_DesktopSessionControl{DesktopSessionControl: &apipb.DesktopSessionControlCommand{ViewOnly: false}}}); err == nil {
		t.Fatal("view-only client could request control mode")
	}
	if err := session.authorizeCommand(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_DesktopSessionControl{DesktopSessionControl: &apipb.DesktopSessionControlCommand{ViewOnly: true}}}); err != nil {
		t.Fatalf("view-only toggle to view-only failed: %v", err)
	}
	if err := session.authorizeCommand(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_TerminalCreate{TerminalCreate: &apipb.TerminalCreateCommand{}}}); err == nil {
		t.Fatal("view-only client could create a terminal")
	}
}

func TestCloseWithReasonSendsTypedSessionClose(t *testing.T) {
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
	result := make(chan string, 1)
	go func() {
		frame, err := clientControl.Recv(ctx)
		if err != nil {
			result <- ""
			return
		}
		_, typ, payload, err := wire.DecodeFrame(frame)
		if err != nil || typ != wire.TypeSessionClose {
			result <- ""
			return
		}
		reason, err := internalprotocol.DecodeSessionClosePayloadReason(payload)
		if err != nil {
			result <- ""
			return
		}
		result <- reason.String()
	}()
	_ = session.CloseWithReason(sessions.CloseReasonAuthRevoked)
	if got := <-result; got != "SESSION_CLOSE_REASON_AUTH_REVOKED" {
		t.Fatalf("session close reason = %q", got)
	}
}
