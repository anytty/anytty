// Package direct 实现不依赖 AnyTTY Cloud 的 Direct QUIC（优先）+ TCP/TLS+streammux（兜底）connector。
// Endpoint/Route 选择与 generation 属于 client/runtime；本包只执行当前 Direct attempt 的传输建连、TLS exporter channel-bound remoteauth、Hello 和资源清理。
package direct

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"

	peeradapter "github.com/anytty/anytty/access/engine/adapter/peer"
	protocoladapter "github.com/anytty/anytty/access/engine/adapter/protocol"
	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/connecttrace"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/streammux"
	tcptransport "github.com/anytty/anytty/shared/transport/tcp"
)

const (
	defaultClientName     = "anytty-go-direct"
	defaultTCPDialTimeout = 8 * time.Second
)

// ContextDialer 是 Direct/SSH TCP/TLS 路径对单条 TCP connection 的最小拨号要求。
// SSH 实现通过 direct-tcpip 返回 net.Conn；默认实现使用标准 net.Dialer。
type ContextDialer interface {
	DialContext(context.Context, string, string) (net.Conn, error)
}

// Dialer 是 direct Route 的 Go-owned connector。
// 成功结果已经完成 QUIC（或 TCP/TLS 兜底）建连、TLS exporter channel-bound capability auth、
// protocol Hello 与 ReadyPeerSession 装配。
type Dialer struct {
	Authorization peeradapter.Authorizer
	RouteKind     endpoint.RouteKind
	Locators      []string
	NetworkDialer ContextDialer
	// RouteControl optionally returns a net.Dialer.Control hook for a non-zero
	// AccessRoute.NetworkHandle (e.g. Android android_setsocknetwork binding).
	RouteControl func(networkHandle uint64) func(network, address string, raw syscall.RawConn) error
	Now          func() time.Time
	ClientName    string
	Phase         func(clientruntime.EndpointPhase)
	// DisableQUIC forces Direct TCP/TLS fallback even when a QUIC listener is reachable.
	DisableQUIC bool
	// QUICDialTimeout bounds the initial QUIC dial before automatic fallback to TCP/TLS.
	QUICDialTimeout time.Duration
	// TCPDialTimeout bounds the TCP/TLS fallback dial across candidate addresses.
	TCPDialTimeout time.Duration
}

// Connect 只尝试 request 指定的 Direct Route；任何失败都会关闭底层 transport Session 和 protocol client。
func (dialer *Dialer) Connect(ctx context.Context, request clientruntime.AttemptRequest) (result clientruntime.ReadyPeerSession, resultErr error) {
	ctx, trace := connecttrace.Start(ctx, "direct_route")
	defer func() { trace.End(resultErr) }()
	if dialer == nil {
		return nil, fmt.Errorf("direct connector is required")
	}
	if err := request.Validate(); err != nil {
		return nil, err
	}
	route := request.Route()
	expectedKind := dialer.RouteKind
	if expectedKind == "" {
		expectedKind = endpoint.RouteDirectWebRTCTCP
	}
	if route.Kind != expectedKind {
		return nil, fmt.Errorf("route %q kind %q does not match direct connector kind %q", route.ID, route.Kind, expectedKind)
	}
	if dialer.Authorization == nil {
		return nil, fmt.Errorf("direct connector authorization is required")
	}
	startedAt := time.Now()
	lastAt := startedAt
	stage := func(name string) {
		now := time.Now()
		log.Printf("anytty direct connect generation=%d stage=%s stage_ms=%d total_ms=%d", request.Stamp().Generation, name, now.Sub(lastAt).Milliseconds(), now.Sub(startedAt).Milliseconds())
		trace.Mark(name)
		lastAt = now
	}
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseAuthorizing, clientruntime.EndpointStageAuthorizationPreparing)
	prepared, err := dialer.Authorization.Prepare(ctx, request)
	if err != nil {
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureAuthorization, fmt.Errorf("prepare direct endpoint authorization: %w", err))
	}
	if prepared == nil {
		return nil, fmt.Errorf("direct endpoint authorizer returned no transaction")
	}
	cbAuth, ok := prepared.(peeradapter.PreparedChannelBindingAuthorization)
	if !ok {
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureAuthorization, fmt.Errorf("direct endpoint authorizer does not support channel-binding authentication"))
	}
	stage("authorization_prepared")

	addrs := directCandidateAddresses(route, dialer.Locators)
	if len(addrs) == 0 {
		return nil, reportDirectFailure(request.Stamp().Generation, directFailurePeerSetup, fmt.Errorf("direct route has no reachable addresses"))
	}

	control := routeControlFunc(dialer.RouteControl, route.NetworkHandle)

	// Direct QUIC is the default first transport; if the host has no QUIC
	// listener or UDP is blocked, transparently fall back to Direct TCP/TLS.
	// Auth or protocol errors on a reached QUIC host fail closed immediately.
	if dialer.canTryQUIC(route) {
		if quicSess, winnerAddr, qErr := dialer.dialDirectQUIC(ctx, addrs, control); qErr == nil {
			stage("quic_connected")
			sess, err := dialer.finishSession(ctx, request, cbAuth, quicSess, winnerAddr, "quic", stage)
			if err != nil {
				return nil, err
			}
			return sess, nil
		} else if ctx.Err() != nil {
			return nil, reportDirectFailure(request.Stamp().Generation, directFailurePeerSetup, ctx.Err())
		} else {
			log.Printf("anytty direct QUIC unavailable generation=%d addrs=%v err=%v; falling back to TCP/TLS", request.Stamp().Generation, addrs, qErr)
		}
	}

	dialer.reportPhase(clientruntime.EndpointPhaseConnecting)
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStagePeerOpening)
	tcpDialer := dialer.NetworkDialer
	if tcpDialer == nil && control != nil {
		tcpDialer = &net.Dialer{Control: control}
	}
	tcpSess, winnerAddr, err := dialFirstDirectTCP(ctx, addrs, tcpDialer, dialer.TCPDialTimeout)
	if err != nil {
		return nil, reportDirectFailure(request.Stamp().Generation, directFailurePeerSetup, err)
	}
	stage("tcp_connected")
	return dialer.finishSession(ctx, request, cbAuth, tcpSess, winnerAddr, "tcp-tls", stage)
}

func (dialer *Dialer) canTryQUIC(route endpoint.AccessRoute) bool {
	return dialer != nil && !dialer.DisableQUIC && dialer.NetworkDialer == nil && route.Kind == endpoint.RouteDirectWebRTCTCP && supportsDirectQUIC()
}

func routeControlFunc(
	fn func(networkHandle uint64) func(network, address string, raw syscall.RawConn) error,
	networkHandle uint64,
) func(network, address string, raw syscall.RawConn) error {
	if fn == nil || networkHandle == 0 {
		return nil
	}
	return fn(networkHandle)
}

func (dialer *Dialer) dialDirectQUIC(
	ctx context.Context,
	addrs []string,
	control func(network, address string, raw syscall.RawConn) error,
) (transport.Session, string, error) {
	timeout := dialer.QUICDialTimeout
	if timeout <= 0 {
		timeout = defaultDirectQUICDialTimeout
	}
	dialCtx, cancelDial := context.WithTimeout(ctx, timeout)
	defer cancelDial()

	dialer.reportPhase(clientruntime.EndpointPhaseConnecting)
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStagePeerOpening)
	return dialFirstDirectQUIC(dialCtx, addrs, control)
}

func (dialer *Dialer) finishSession(
	ctx context.Context,
	request clientruntime.AttemptRequest,
	cbAuth peeradapter.PreparedChannelBindingAuthorization,
	transportSess transport.Session,
	winnerAddr string,
	transportName string,
	stage func(string),
) (*Session, error) {
	closeAttempt := func() { _ = transportSess.Close() }

	control, err := transportSess.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailurePeerSetup, fmt.Errorf("open direct %s control stream: %w", transportName, err))
	}
	peerBinding, err := transportSess.PeerBinding()
	if err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureDataChannelAuth, fmt.Errorf("read direct %s channel binding: %w", transportName, err))
	}
	binding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureDataChannelAuth, fmt.Errorf("map direct %s channel binding: %w", transportName, err))
	}
	handshakeTransport, err := remoteauth.NewMessageStreamTransport(control, transportSess.Done())
	if err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureDataChannelAuth, fmt.Errorf("prepare direct %s auth carrier: %w", transportName, err))
	}

	dialer.reportPhase(clientruntime.EndpointPhaseAuthorizing)
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseAuthorizing, clientruntime.EndpointStageTransportAuthorizing)
	if _, err := cbAuth.AuthenticateWithBinding(ctx, handshakeTransport, binding); err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureDataChannelAuth, fmt.Errorf("authenticate direct %s session: %w", transportName, err))
	}
	stage(transportName + "_authorization")

	// Do NOT open a MediaSession eagerly here: QUIC OpenMedia creates a fresh
	// per-desktop bidirectional media control stream matched 1:1 with the
	// server's AcceptMedia in acceptDesktopMedia, which resolveDesktopMediaSession
	// invokes via Session.TransportSession().OpenMedia() each time desktop opens.
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageProtocolOpening)
	protocolClient, err := internalprotocol.NewSessionClient(transportSess, control)
	if err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureProtocolHello, err)
	}
	clientName := strings.TrimSpace(dialer.ClientName)
	if clientName == "" {
		clientName = defaultClientName
	}
	if err := protocolClient.Hello(ctx, internalprotocol.Hello{
		Version:      wire.Version,
		Client:       clientName,
		Capabilities: []string{internalprotocol.ScreenCompressionCapability, internalprotocol.ScreenZstdCapability},
	}); err != nil {
		_ = protocolClient.Close()
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureProtocolHello, fmt.Errorf("direct %s protocol Hello: %w", transportName, err))
	}
	stage(transportName + "_protocol_ready")

	application, err := protocoladapter.NewApplicationClientWithObservedPath(protocolClient, request.Stamp(), string(endpoint.PathDirect))
	if err != nil {
		_ = protocolClient.Close()
		closeAttempt()
		return nil, err
	}
	if err := application.MarkReady(clientruntime.ReadyPeerSessionEvidence{
		Identity:              request.DaemonIdentity(),
		IdentityVerified:      true,
		AuthorizationVerified: true,
		ProtocolVersion:       wire.Version,
		SessionCapabilities:   protocoladapter.SessionCapabilities(transportSess),
	}); err != nil {
		_ = application.Close()
		closeAttempt()
		return nil, err
	}

	log.Printf("anytty direct connect succeeded generation=%d transport=%s addr=%s", request.Stamp().Generation, transportName, winnerAddr)
	session := newSession(application, transportSess)
	dialer.reportPhase(clientruntime.EndpointPhaseReady)
	return session, nil
}

func (dialer *Dialer) reportPhase(phase clientruntime.EndpointPhase) {
	if dialer != nil && dialer.Phase != nil {
		dialer.Phase(phase)
	}
}

func directCandidateAddresses(route endpoint.AccessRoute, overrideLocators []string) []string {
	var raw []string
	if len(overrideLocators) > 0 {
		raw = overrideLocators
	} else {
		raw = append(raw, route.SignalingAddresses...)
		raw = append(raw, route.ICETCPAddresses...)
		if strings.TrimSpace(route.RemoteSignalingAddress) != "" {
			raw = append(raw, route.RemoteSignalingAddress)
		}
		if strings.TrimSpace(route.RemoteICETCPAddress) != "" {
			raw = append(raw, route.RemoteICETCPAddress)
		}
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, addr := range raw {
		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		if _, dup := seen[addr]; dup {
			continue
		}
		seen[addr] = struct{}{}
		out = append(out, addr)
	}
	return out
}

func dialFirstDirectTCP(ctx context.Context, addrs []string, netDialer ContextDialer, timeout time.Duration) (*tcptransport.Session, string, error) {
	if len(addrs) == 0 {
		return nil, "", errors.New("direct TCP addresses are empty")
	}
	if netDialer == nil {
		netDialer = &net.Dialer{}
	}
	if timeout <= 0 {
		timeout = defaultTCPDialTimeout
	}
	dialCtx, cancelTimeout := context.WithTimeout(ctx, timeout)
	defer cancelTimeout()
	raceCtx, cancelRace := context.WithCancel(dialCtx)
	defer cancelRace()

	type dialResult struct {
		sess *tcptransport.Session
		addr string
		err  error
	}
	results := make(chan dialResult, len(addrs))
	var wg sync.WaitGroup
	for _, addr := range addrs {
		addr := addr
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := netDialer.DialContext(raceCtx, "tcp", addr)
			if err != nil {
				results <- dialResult{addr: addr, err: err}
				return
			}
			if conn == nil {
				results <- dialResult{addr: addr, err: errors.New("dialer returned no connection")}
				return
			}
			sess, err := tcptransport.DialEphemeralTLSConn(raceCtx, conn, streammux.IDSpaceLow)
			results <- dialResult{sess: sess, addr: addr, err: err}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	var dialErrors []error
	for res := range results {
		if res.err == nil && res.sess != nil {
			cancelRace()
			go func() {
				for late := range results {
					if late.sess != nil {
						_ = late.sess.Close()
					}
				}
			}()
			return res.sess, res.addr, nil
		}
		if res.err != nil {
			dialErrors = append(dialErrors, fmt.Errorf("%s: %w", res.addr, res.err))
		}
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	cause := errors.Join(dialErrors...)
	if dialCtx.Err() != nil {
		cause = errors.Join(cause, dialCtx.Err())
		return nil, "", &clientruntime.Error{
			Code: clientruntime.ErrorUnavailable, Message: fmt.Sprintf("direct TCP/TLS timed out: %v", cause),
			Cause: cause, Attempted: true, Retryable: true,
		}
	}
	return nil, "", &clientruntime.Error{
		Code: clientruntime.ErrorUnavailable, Message: fmt.Sprintf("direct TCP/TLS is unavailable: %v", cause),
		Cause: cause, Attempted: true, Retryable: true,
	}
}

// Session 把 authenticated protocol client 与底层 QUIC 或 TCP/TLS Session 绑定为 exact-close ReadyPeerSession。
// ApplicationClient 拥有 Proto command/event/resource；本类型只补齐 transport Session 生命周期，不能创建新 generation。
type Session struct {
	*protocoladapter.ApplicationClient
	transport transport.Session
	closeOnce sync.Once
	closeErr  error
}

func newSession(application *protocoladapter.ApplicationClient, transportSession transport.Session) *Session {
	session := &Session{ApplicationClient: application, transport: transportSession}
	go func() {
		<-application.Done()
		_ = session.Close()
	}()
	return session
}

// TransportSession exposes the authenticated transport.Session for the optional
// desktop MediaSession wiring. It is read-only evidence; callers must not open
// raw readers or another control stream on it.
func (session *Session) TransportSession() transport.Session {
	if session == nil {
		return nil
	}
	return session.transport
}

// MediaSession returns nil on Direct QUIC/TCP sessions; desktop media sessions
// are opened on demand via TransportSession().OpenMedia().
func (session *Session) MediaSession() transport.MediaSession {
	return nil
}

// ExecuteApplication 通过当前 generation 的 ApplicationSession 写入 correlation stamp 后执行 generated Proto command。
func (session *Session) ExecuteApplication(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	return session.ApplicationSession.Forward(ctx, command, false)
}

// ExecuteApplicationTerminal 为 resource-producing command 保留有界 terminal response，并使用同一 generation fence。
func (session *Session) ExecuteApplicationTerminal(ctx context.Context, command *apipb.CommandEnvelope) (*apipb.ResultEnvelope, error) {
	return session.ApplicationSession.Forward(ctx, command, true)
}

// ConnectionSnapshot 投影 Direct ReadySession 的 QUIC 或 TCP/TLS 连接观测信息。
func (session *Session) ConnectionSnapshot(at time.Time) (clientruntime.ConnectionSnapshot, bool) {
	if session == nil || session.ApplicationClient == nil {
		return clientruntime.ConnectionSnapshot{}, false
	}
	result := clientruntime.ConnectionSnapshot{
		RouteID:      session.Stamp().RouteID,
		RouteKind:    endpoint.RouteDirectWebRTCTCP,
		ObservedPath: session.ObservedPath(),
		SampledAt:    at.UTC(),
		Connected:    true,
	}
	if !fillQUICConnectionSnapshot(&result, session.transport) {
		fillTCPConnectionSnapshot(&result, session.transport)
	}
	return result, true
}

func fillTCPConnectionSnapshot(dst *clientruntime.ConnectionSnapshot, ts transport.Session) {
	tcpSess, ok := ts.(*tcptransport.Session)
	if !ok || tcpSess == nil || dst == nil {
		return
	}
	dst.LocalProtocol = "tcp"
	dst.RemoteProtocol = "tcp"
	dst.LocalCandidateType = "host"
	dst.RemoteCandidateType = "host"
	if la, ok := tcpSess.LocalAddr().(*net.TCPAddr); ok && la != nil {
		dst.LocalAddress = la.IP.String()
		dst.LocalPort = uint16(la.Port)
	}
	if ra, ok := tcpSess.RemoteAddr().(*net.TCPAddr); ok && ra != nil {
		dst.RemoteAddress = ra.IP.String()
		dst.RemotePort = uint16(ra.Port)
	}
}

// Close 幂等关闭 protocol 与底层 QUIC/TCP Session。
func (session *Session) Close() error {
	if session == nil {
		return nil
	}
	session.closeOnce.Do(func() {
		if session.ApplicationClient != nil {
			session.closeErr = session.ApplicationClient.Close()
		}
		if session.transport != nil {
			if err := session.transport.Close(); session.closeErr == nil {
				session.closeErr = err
			}
		}
	})
	return session.closeErr
}

var _ clientruntime.PeerConnector = (*Dialer)(nil)
var _ clientruntime.ApplicationReadyPeerSession = (*Session)(nil)
