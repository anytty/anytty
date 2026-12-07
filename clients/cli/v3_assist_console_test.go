package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
)

type assistConsoleFake struct {
	pending        []*apipb.AssistConsentRequestView
	active         []*apipb.ActiveRemoteSession
	decisions      []*apipb.AssistConsentDecideCommand
	viewOnlyCalls  []*apipb.ActiveSessionSetViewOnlyCommand
	kicks          []*apipb.ActiveSessionKickCommand
	cancelledCodes []string
}

func (fake *assistConsoleFake) AssistConsentList(context.Context, *apipb.AssistConsentListCommand) (*apipb.AssistConsentListResult, error) {
	return &apipb.AssistConsentListResult{Requests: append([]*apipb.AssistConsentRequestView(nil), fake.pending...)}, nil
}

func (fake *assistConsoleFake) AssistConsentDecide(_ context.Context, command *apipb.AssistConsentDecideCommand) (*apipb.AssistConsentDecideResult, error) {
	fake.decisions = append(fake.decisions, command)
	if command.GetAllow() {
		kept := fake.pending[:0]
		for _, request := range fake.pending {
			if request.GetRequestId() != command.GetRequestId() {
				kept = append(kept, request)
			}
		}
		fake.pending = kept
	}
	return &apipb.AssistConsentDecideResult{Accepted: command.GetAllow()}, nil
}

func (fake *assistConsoleFake) ActiveSessionList(context.Context, *apipb.ActiveSessionListCommand) (*apipb.ActiveSessionListResult, error) {
	return &apipb.ActiveSessionListResult{Sessions: append([]*apipb.ActiveRemoteSession(nil), fake.active...)}, nil
}

func (fake *assistConsoleFake) ActiveSessionSetViewOnly(_ context.Context, command *apipb.ActiveSessionSetViewOnlyCommand) (*apipb.ActiveSessionSetViewOnlyResult, error) {
	fake.viewOnlyCalls = append(fake.viewOnlyCalls, command)
	for _, active := range fake.active {
		if active.GetSessionId() == command.GetSessionId() && command.GetViewOnly() {
			active.EffectiveLevel = remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY
		}
	}
	return &apipb.ActiveSessionSetViewOnlyResult{Session: &apipb.ActiveRemoteSession{SessionId: command.GetSessionId()}}, nil
}

func (fake *assistConsoleFake) ActiveSessionKick(_ context.Context, command *apipb.ActiveSessionKickCommand) (*apipb.ActiveSessionKickResult, error) {
	fake.kicks = append(fake.kicks, command)
	kept := fake.active[:0]
	for _, active := range fake.active {
		if active.GetSessionId() != command.GetSessionId() {
			kept = append(kept, active)
		}
	}
	fake.active = kept
	return &apipb.ActiveSessionKickResult{Revoked: true}, nil
}

func (fake *assistConsoleFake) AssistCodeCancel(_ context.Context, command *apipb.AssistCodeCancelCommand) (*apipb.AssistCodeCancelResult, error) {
	fake.cancelledCodes = append(fake.cancelledCodes, command.GetAssistCode())
	return &apipb.AssistCodeCancelResult{}, nil
}

func TestAssistConsoleApprovesPausesAndRevokesFromTerminal(t *testing.T) {
	fake := &assistConsoleFake{
		pending: []*apipb.AssistConsentRequestView{{RequestId: "request-1", ClientLabel: "phone", AssistCode: "123-456-789", RequestedLevel: remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL, ExpiresAtUnixNano: time.Now().Add(time.Minute).UnixNano()}},
		active:  []*apipb.ActiveRemoteSession{{SessionId: "session-1", ClientLabel: "phone", EffectiveLevel: remoteauthpb.AccessLevel_ACCESS_LEVEL_FULL}},
	}
	var output bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	code := &apipb.AssistCodeCreateResult{AssistCode: "123-456-789", ExpiresAtUnixNano: time.Now().Add(time.Minute).UnixNano()}
	err := runAssistConsole(ctx, fake, code, assistConsoleOptions{
		Input: strings.NewReader("v\np\nk\nq\n"), Output: &output, PollInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.decisions) != 1 || fake.decisions[0].GetGrantedLevel() != remoteauthpb.AccessLevel_ACCESS_LEVEL_VIEW_ONLY {
		t.Fatalf("consent decisions = %+v", fake.decisions)
	}
	if len(fake.viewOnlyCalls) != 1 || !fake.viewOnlyCalls[0].GetViewOnly() {
		t.Fatalf("view-only calls = %+v", fake.viewOnlyCalls)
	}
	if len(fake.kicks) != 1 || !fake.kicks[0].GetRevokeGrant() {
		t.Fatalf("kick calls = %+v", fake.kicks)
	}
	if len(fake.cancelledCodes) != 1 || fake.cancelledCodes[0] != "123-456-789" {
		t.Fatalf("cancelled codes = %+v", fake.cancelledCodes)
	}
	for _, text := range []string{"REMOTE ASSIST REQUEST", "Paused control", "Disconnected and revoked", "Assist code cancelled"} {
		if !strings.Contains(output.String(), text) {
			t.Fatalf("console output %q does not contain %q", output.String(), text)
		}
	}
}
