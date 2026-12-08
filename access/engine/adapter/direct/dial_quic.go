//go:build !js && !wasm

package direct

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	peeradapter "github.com/anytty/anytty/access/engine/adapter/peer"
	protocoladapter "github.com/anytty/anytty/access/engine/adapter/protocol"
	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
)

const defaultDirectQUICDialTimeout = 750 * time.Millisecond

// tryConnectDirectQUIC attempts a full-path Direct QUIC connection (control,
// terminal, file, browser proxy, and desktop media all over one QUIC session)
// before falling back to Direct WebRTC-TCP.
//
// Return semantics:
//   - (session, nil, true): QUIC connected, authenticated, and completed Hello.
//   - (nil, err, true): QUIC dialed and reached the host, but remoteauth or
//     protocol Hello failed — caller MUST NOT fall back to WebRTC on auth errors.
//   - (nil, err, false): QUIC transport could not be reached (UDP blocked, old
//     host without QUIC listener, or ineligible) — caller falls back to WebRTC.
func (dialer *Dialer) tryConnectDirectQUIC(
	ctx context.Context,
	request clientruntime.AttemptRequest,
	prepared peeradapter.PreparedAuthorization,
	stage func(string),
) (clientruntime.ReadyPeerSession, error, bool) {
	if dialer == nil || dialer.DisableQUIC || dialer.TransformAnswer != nil || dialer.Signaling != nil {
		return nil, nil, false
	}
	route := request.Route()
	if route.Kind != endpoint.RouteDirectWebRTCTCP {
		return nil, nil, false
	}
	cbAuth, ok := prepared.(peeradapter.PreparedChannelBindingAuthorization)
	if !ok {
		return nil, nil, false
	}
	addrs := directQUICCandidateAddresses(route, dialer.Locators)
	if len(addrs) == 0 {
		return nil, nil, false
	}

	timeout := dialer.QUICDialTimeout
	if timeout <= 0 {
		timeout = defaultDirectQUICDialTimeout
	}
	dialCtx, cancelDial := context.WithTimeout(ctx, timeout)
	defer cancelDial()

	dialer.reportPhase(clientruntime.EndpointPhaseConnecting)
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStagePeerOpening)
	quicSess, winnerAddr, err := dialFirstDirectQUIC(dialCtx, addrs)
	if err != nil {
		log.Printf("anytty direct QUIC unavailable generation=%d addrs=%v err=%v; falling back to WebRTC-TCP", request.Stamp().Generation, addrs, err)
		return nil, err, false
	}
	stage("quic_connected")
	closeAttempt := func() { _ = quicSess.Close() }

	control, err := quicSess.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		closeAttempt()
		return nil, fmt.Errorf("open direct QUIC control stream: %w", err), false
	}
	peerBinding, err := quicSess.PeerBinding()
	if err != nil {
		closeAttempt()
		return nil, fmt.Errorf("read direct QUIC channel binding: %w", err), true
	}
	binding, err := remoteauth.ChannelBindingFromTransport(peerBinding)
	if err != nil {
		closeAttempt()
		return nil, fmt.Errorf("map direct QUIC channel binding: %w", err), true
	}
	handshakeTransport, err := remoteauth.NewMessageStreamTransport(control, quicSess.Done())
	if err != nil {
		closeAttempt()
		return nil, fmt.Errorf("prepare direct QUIC auth carrier: %w", err), true
	}

	dialer.reportPhase(clientruntime.EndpointPhaseAuthorizing)
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseAuthorizing, clientruntime.EndpointStageTransportAuthorizing)
	if _, err := cbAuth.AuthenticateWithBinding(ctx, handshakeTransport, binding); err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureDataChannelAuth, fmt.Errorf("authenticate direct QUIC session: %w", err)), true
	}
	stage("quic_authorization")

	// Do NOT open a MediaSession eagerly here: QUIC OpenMedia creates a fresh
	// per-desktop bidirectional media control stream matched 1:1 with the
	// server's AcceptMedia in acceptDesktopMedia, which resolveDesktopMediaSession
	// invokes via Session.TransportSession().OpenMedia() each time desktop opens.
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageProtocolOpening)
	protocolClient, err := internalprotocol.NewSessionClient(quicSess, control)
	if err != nil {
		closeAttempt()
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureProtocolHello, err), true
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
		return nil, reportDirectFailure(request.Stamp().Generation, directFailureProtocolHello, fmt.Errorf("direct QUIC protocol Hello: %w", err)), true
	}
	stage("quic_protocol_ready")

	application, err := protocoladapter.NewApplicationClientWithObservedPath(protocolClient, request.Stamp(), string(endpoint.PathDirect))
	if err != nil {
		_ = protocolClient.Close()
		closeAttempt()
		return nil, err, true
	}
	if err := application.MarkReady(clientruntime.ReadyPeerSessionEvidence{
		Identity:              request.DaemonIdentity(),
		IdentityVerified:      true,
		AuthorizationVerified: true,
		ProtocolVersion:       wire.Version,
		SessionCapabilities:   protocoladapter.SessionCapabilities(quicSess),
	}); err != nil {
		_ = application.Close()
		closeAttempt()
		return nil, err, true
	}

	log.Printf("anytty direct connect succeeded generation=%d transport=quic addr=%s", request.Stamp().Generation, winnerAddr)
	session := newSession(application, nil, quicSess, nil)
	dialer.reportPhase(clientruntime.EndpointPhaseReady)
	return session, nil, true
}

func directQUICCandidateAddresses(route endpoint.AccessRoute, overrideLocators []string) []string {
	raw := route.SignalingAddresses
	if len(raw) == 0 {
		raw = overrideLocators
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

func dialFirstDirectQUIC(ctx context.Context, addrs []string) (*quictransport.Session, string, error) {
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type dialResult struct {
		sess *quictransport.Session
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
			s, err := quictransport.DialEphemeralContext(raceCtx, addr, nil)
			select {
			case results <- dialResult{sess: s, addr: addr, err: err}:
			default:
				if s != nil {
					_ = s.Close()
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	var (
		winner     *quictransport.Session
		winnerAddr string
		lastErr    error
	)
	for res := range results {
		if res.err == nil && res.sess != nil {
			if winner == nil {
				winner = res.sess
				winnerAddr = res.addr
				cancel()
			} else {
				_ = res.sess.Close()
			}
		} else if res.err != nil {
			lastErr = res.err
		}
	}
	if winner != nil {
		return winner, winnerAddr, nil
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", errors.New("no reachable direct QUIC address")
}

func fillQUICConnectionSnapshot(dst *clientruntime.ConnectionSnapshot, ts transport.Session) {
	qs, ok := ts.(*quictransport.Session)
	if !ok || qs == nil || dst == nil {
		return
	}
	stats := qs.ConnectionStats()
	dst.LocalProtocol = "quic"
	dst.RemoteProtocol = "quic"
	dst.LocalCandidateType = "host"
	dst.RemoteCandidateType = "host"
	dst.RoundTrip = stats.SmoothedRTT
	dst.BytesSent = stats.BytesSent
	dst.BytesReceived = stats.BytesReceived
	dst.PacketsSent = stats.PacketsSent
	dst.LossEvents = stats.PacketsLost
	if la, ok := qs.LocalAddr().(*net.UDPAddr); ok && la != nil {
		dst.LocalAddress = la.IP.String()
		dst.LocalPort = uint16(la.Port)
	}
	if ra, ok := qs.RemoteAddr().(*net.UDPAddr); ok && ra != nil {
		dst.RemoteAddress = ra.IP.String()
		dst.RemotePort = uint16(ra.Port)
	}
}
