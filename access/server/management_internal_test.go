package server

import (
	"context"
	"log/slog"
	"testing"

	accesscontract "github.com/anytty/anytty/access/contract"
	"github.com/anytty/anytty/access/sessions"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

type managementRemoteFake struct {
	called string
}

func (fake *managementRemoteFake) Status(context.Context) (accesscontract.RemoteStatus, error) {
	fake.called = "status"
	return accesscontract.RemoteStatus{State: "idle"}, nil
}

func (fake *managementRemoteFake) LocalEnable(context.Context, accesscontract.RemoteLocalEnableRequest) (accesscontract.RemoteLocalStatus, error) {
	fake.called = "local_enable"
	return accesscontract.RemoteLocalStatus{Enabled: true}, nil
}

func (fake *managementRemoteFake) LocalStatus(context.Context) (accesscontract.RemoteLocalStatus, error) {
	fake.called = "local_status"
	return accesscontract.RemoteLocalStatus{}, nil
}

func (fake *managementRemoteFake) LocalDisable(context.Context) (accesscontract.RemoteLocalStatus, error) {
	fake.called = "local_disable"
	return accesscontract.RemoteLocalStatus{}, nil
}

func (fake *managementRemoteFake) CloudStatus(context.Context) (accesscontract.RemoteCloudStatus, error) {
	fake.called = "cloud_status"
	return accesscontract.RemoteCloudStatus{}, nil
}

func (fake *managementRemoteFake) CloudEnable(context.Context) (accesscontract.RemoteCloudStatus, error) {
	fake.called = "cloud_enable"
	return accesscontract.RemoteCloudStatus{Enabled: true}, nil
}

func (fake *managementRemoteFake) CloudDisable(context.Context) (accesscontract.RemoteCloudStatus, error) {
	fake.called = "cloud_disable"
	return accesscontract.RemoteCloudStatus{}, nil
}

func (fake *managementRemoteFake) CloudEdges(context.Context) (accesscontract.RemoteCloudEdgeSelection, error) {
	fake.called = "cloud_edges"
	return accesscontract.RemoteCloudEdgeSelection{}, nil
}

func (fake *managementRemoteFake) CloudPreferEdge(context.Context, string, uint64) (accesscontract.RemoteCloudEdgeSelection, error) {
	fake.called = "cloud_prefer_edge"
	return accesscontract.RemoteCloudEdgeSelection{}, nil
}

func (fake *managementRemoteFake) CloudReselectEdge(context.Context) (accesscontract.RemoteCloudEdgeSelection, error) {
	fake.called = "cloud_reselect_edge"
	return accesscontract.RemoteCloudEdgeSelection{}, nil
}

func managementTestContext() *apipb.RequestContext {
	return &apipb.RequestContext{
		ApiVersion: &apipb.ApiVersion{Major: 1},
		RequestId:  "req-management-1",
		Session:    &apipb.EndpointSessionStamp{EndpointId: "ep-1", RouteId: "route-1", Generation: 1},
	}
}

func managementCommands() []struct {
	name    string
	command *apipb.CommandEnvelope
	called  string
} {
	return []struct {
		name    string
		command *apipb.CommandEnvelope
		called  string
	}{
		{"remote status", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteStatus{RemoteStatus: &apipb.RemoteStatusCommand{}}}, "status"},
		{"local status", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteLocalStatus{RemoteLocalStatus: &apipb.RemoteLocalStatusCommand{}}}, "local_status"},
		{"local enable", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteLocalEnable{RemoteLocalEnable: &apipb.RemoteLocalEnableCommand{LocalWebAddress: "127.0.0.1:0"}}}, "local_enable"},
		{"local disable", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteLocalDisable{RemoteLocalDisable: &apipb.RemoteLocalDisableCommand{}}}, "local_disable"},
		{"cloud status", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteCloudStatus{RemoteCloudStatus: &apipb.RemoteCloudStatusCommand{}}}, "cloud_status"},
		{"cloud enable", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteCloudEnable{RemoteCloudEnable: &apipb.RemoteCloudEnableCommand{}}}, "cloud_enable"},
		{"cloud disable", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteCloudDisable{RemoteCloudDisable: &apipb.RemoteCloudDisableCommand{}}}, "cloud_disable"},
		{"cloud edges", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteCloudEdges{RemoteCloudEdges: &apipb.RemoteCloudEdgesCommand{}}}, "cloud_edges"},
		{"cloud prefer edge", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteCloudPreferEdge{RemoteCloudPreferEdge: &apipb.RemoteCloudPreferEdgeCommand{EdgeId: "edge-1", ExpectedPreferenceRevision: 1}}}, "cloud_prefer_edge"},
		{"cloud reselect edge", &apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_RemoteCloudReselectEdge{RemoteCloudReselectEdge: &apipb.RemoteCloudReselectEdgeCommand{}}}, "cloud_reselect_edge"},
	}
}

func runManagementCommand(t *testing.T, session *session, client transport.MessageStream, command *apipb.CommandEnvelope) *apipb.ResultEnvelope {
	t.Helper()
	params, err := internalprotocol.EncodeApplicationCommand(command)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.handleRequest(context.Background(), internalprotocol.Request{ID: 1, Method: "api.execute", Params: params}); err != nil {
		t.Fatalf("handle request: %v", err)
	}
	frame, err := client.Recv(context.Background())
	if err != nil {
		t.Fatalf("receive response: %v", err)
	}
	channel, typ, payload, err := wire.DecodeFrame(frame)
	if err != nil || channel != 0 || typ != wire.TypeResponse {
		t.Fatalf("response frame channel=%d type=%d err=%v", channel, typ, err)
	}
	response, err := internalprotocol.DecodeResponsePayload(payload)
	if err != nil {
		t.Fatal(err)
	}
	result, err := internalprotocol.DecodeApplicationResult(response.Result)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func newManagementTestSession(t *testing.T, info sessions.RemoteSessionInfo) (*session, transport.MessageStream, *managementRemoteFake) {
	t.Helper()
	ctx := context.Background()
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	t.Cleanup(func() { _ = serverSession.Close() })
	clientControl, err := clientSession.OpenStream(ctx, transport.StreamSpec{
		StreamID:     "control",
		ResourceKind: controlStreamResourceKind,
	})
	if err != nil {
		t.Fatalf("open client control: %v", err)
	}
	serverControl, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("accept server control: %v", err)
	}
	fake := &managementRemoteFake{}
	server := &Server{cfg: Config{Logger: slog.Default(), Auth: &AuthServices{Remote: fake}}}
	access, err := newAccessSession(server, serverSession, serverControl)
	if err != nil {
		t.Fatalf("newSession: %v", err)
	}
	access.info = info
	return access, clientControl, fake
}

func TestManagementGateRejectsHostControlWithoutManageAccess(t *testing.T) {
	for _, test := range managementCommands() {
		t.Run(test.name, func(t *testing.T) {
			session, client, fake := newManagementTestSession(t, sessions.RemoteSessionInfo{
				SessionID: "session-no-manage", GrantID: "grant-no-manage",
				Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Manage: false,
			})
			test.command.Context = managementTestContext()
			result := runManagementCommand(t, session, client, test.command)
			if result.GetError().GetCode() != apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN {
				t.Fatalf("manage=false %s error = %+v", test.name, result.GetError())
			}
			if fake.called != "" {
				t.Fatalf("manage=false %s reached auth service as %q", test.name, fake.called)
			}
		})
	}
}

func TestManagementGateForwardsHostControlWithManageAccess(t *testing.T) {
	for _, test := range managementCommands() {
		t.Run(test.name, func(t *testing.T) {
			session, client, fake := newManagementTestSession(t, sessions.RemoteSessionInfo{
				SessionID: "session-manage", GrantID: "grant-manage",
				Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModePersistent, Manage: true,
			})
			test.command.Context = managementTestContext()
			result := runManagementCommand(t, session, client, test.command)
			if result.GetError() != nil {
				t.Fatalf("manage=true %s error = %+v", test.name, result.GetError())
			}
			if fake.called != test.called {
				t.Fatalf("manage=true %s called %q, want %q", test.name, fake.called, test.called)
			}
		})
	}
}

func TestEphemeralAssistantCannotDisableHostListeners(t *testing.T) {
	for _, test := range managementCommands() {
		if test.called != "local_disable" && test.called != "cloud_disable" {
			continue
		}
		t.Run(test.name, func(t *testing.T) {
			session, client, fake := newManagementTestSession(t, sessions.RemoteSessionInfo{
				SessionID: "session-assist", GrantID: "grant-assist",
				Level: remoteauth.AccessLevelFull, Mode: remoteauth.GrantModeEphemeral,
				Origin: remoteauth.GrantOriginAssistCode, Manage: false,
			})
			test.command.Context = managementTestContext()
			result := runManagementCommand(t, session, client, test.command)
			if result.GetError().GetCode() != apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN {
				t.Fatalf("ephemeral %s error = %+v", test.name, result.GetError())
			}
			if fake.called != "" {
				t.Fatalf("ephemeral %s reached auth service as %q", test.name, fake.called)
			}
		})
	}
}

func TestAuthUnavailableOnlyWhenAllServicesMissing(t *testing.T) {
	ctx := context.Background()
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		t.Fatalf("NewSessionPair: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	t.Cleanup(func() { _ = serverSession.Close() })
	clientControl, err := clientSession.OpenStream(ctx, transport.StreamSpec{StreamID: "control", ResourceKind: controlStreamResourceKind})
	if err != nil {
		t.Fatalf("open client control: %v", err)
	}
	serverControl, err := serverSession.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("accept server control: %v", err)
	}
	server := &Server{cfg: Config{Logger: slog.Default(), Auth: &AuthServices{Active: managementActiveFake{}}}}
	access, err := newAccessSession(server, serverSession, serverControl)
	if err != nil {
		t.Fatalf("newSession: %v", err)
	}
	access.info = sessions.RemoteSessionInfo{SessionID: "local", Level: remoteauth.AccessLevelFull}
	command := &apipb.CommandEnvelope{Context: managementTestContext(), Command: &apipb.CommandEnvelope_ActiveSessionList{ActiveSessionList: &apipb.ActiveSessionListCommand{}}}
	result := runManagementCommand(t, access, clientControl, command)
	if result.GetError() != nil {
		t.Fatalf("active-only auth services were treated as unavailable: %+v", result.GetError())
	}
	if result.GetActiveSessionList() == nil {
		t.Fatal("active session list result missing")
	}
}

type managementActiveFake struct{}

func (managementActiveFake) ListActive(context.Context) ([]accesscontract.ActiveSessionRecord, error) {
	return nil, nil
}

func (managementActiveFake) SetViewOnly(context.Context, string, bool) (accesscontract.ActiveSessionRecord, error) {
	return accesscontract.ActiveSessionRecord{}, nil
}

func (managementActiveFake) Kick(context.Context, string, bool) (bool, error) { return false, nil }
