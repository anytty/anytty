package localweb

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	protocoladapter "github.com/anytty/anytty/access/engine/adapter/protocol"
	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/bindingpb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/memory"
)

const localEndpointID = "local"

type Core interface {
	ServeSession(context.Context, transport.Session) error
}

type bindingHost struct {
	core       Core
	generation atomic.Uint64
}

type readySession struct {
	*protocoladapter.ApplicationClient
}

func (session *readySession) ExecuteApplication(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	return session.ApplicationSession.Execute(ctx, command)
}

func (session *readySession) ExecuteApplicationTerminal(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	return session.ApplicationSession.ExecuteTerminal(ctx, command)
}

func (host *bindingHost) OpenSession(ctx context.Context, request *bindingpb.OpenSessionRequest) (clientruntime.ApplicationReadyPeerSession, error) {
	if host == nil || host.core == nil {
		return nil, fmt.Errorf("local web core is unavailable")
	}
	if request == nil || strings.TrimSpace(request.GetEndpointId()) != localEndpointID {
		return nil, fmt.Errorf("local web endpoint must be %q", localEndpointID)
	}
	clientSession, serverSession, err := memory.NewSessionPair()
	if err != nil {
		return nil, fmt.Errorf("local web session: %w", err)
	}
	serveCtx, cancelServe := context.WithCancel(context.Background())
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = host.core.ServeSession(serveCtx, serverSession)
	}()

	control, err := clientSession.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		_ = clientSession.Close()
		cancelServe()
		<-serveDone
		return nil, fmt.Errorf("local web session control: %w", err)
	}
	client, err := internalprotocol.NewSessionClient(clientSession, control)
	if err != nil {
		_ = clientSession.Close()
		cancelServe()
		<-serveDone
		return nil, fmt.Errorf("local web session client: %w", err)
	}
	closeFailed := func() {
		_ = client.Close()
		cancelServe()
		<-serveDone
	}
	if err := client.Hello(ctx, internalprotocol.Hello{Version: wire.Version, Client: "anytty-local-web"}); err != nil {
		closeFailed()
		return nil, fmt.Errorf("local web protocol hello: %w", err)
	}
	generation := host.generation.Add(1)
	stamp := clientruntime.EndpointSessionStamp{
		EndpointID: endpoint.EndpointID(localEndpointID),
		RouteID:    endpoint.RouteID("local-web"),
		Generation: clientruntime.SessionGeneration(generation),
	}
	ready, err := protocoladapter.NewApplicationClientWithObservedPath(client, stamp, "local_web")
	if err != nil {
		closeFailed()
		return nil, err
	}
	identity, err := protocoladapter.VerifyDaemonIdentity(ctx, ready.ApplicationSession, endpoint.DaemonIdentity{})
	if err != nil {
		closeFailed()
		return nil, fmt.Errorf("verify local pool identity: %w", err)
	}
	if err := ready.MarkReady(clientruntime.ReadyPeerSessionEvidence{
		Identity: identity, IdentityVerified: true, AuthorizationVerified: true, ProtocolVersion: wire.Version,
		SessionCapabilities: protocoladapter.SessionCapabilities(clientSession),
	}); err != nil {
		closeFailed()
		return nil, err
	}
	go func() {
		<-ready.Done()
		cancelServe()
	}()
	return &readySession{ApplicationClient: ready}, nil
}

var _ clientruntime.ApplicationReadyPeerSession = (*readySession)(nil)
var _ clientruntime.TerminalResponseApplicationExecutor = (*readySession)(nil)
