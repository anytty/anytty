package direct

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

// PairingConnector 通过 Direct QUIC（优先）或 TCP/TLS+streammux（兜底）建立一次性 PairingExchange 会话。
// 它不执行 capability auth 或 Hello；PairingService 成功或失败后会精确关闭当前 transport Session。
type PairingConnector struct {
	RouteKind       endpoint.RouteKind
	Locators        []string
	NetworkDialer   ContextDialer
	RouteControl    func(networkHandle uint64) func(network, address string, raw syscall.RawConn) error
	Now             func() time.Time
	Phase           func(clientruntime.EndpointPhase)
	DisableQUIC     bool
	QUICDialTimeout time.Duration
	TCPDialTimeout  time.Duration
}

// Redeem 使用当前 Direct attempt 的 Endpoint pin 与 TLS exporter channel binding 兑换 PairingTicket。
func (connector *PairingConnector) Redeem(ctx context.Context, request clientruntime.AttemptRequest, pairing remoteauth.ClientPairingRequest) (remoteauth.PairingExchangeResult, error) {
	if err := clientruntime.ValidatePairingAttempt(request, pairing); err != nil {
		return remoteauth.PairingExchangeResult{}, err
	}
	if connector == nil {
		return remoteauth.PairingExchangeResult{}, fmt.Errorf("direct pairing connector is required")
	}
	route := request.Route()
	expectedKind := connector.RouteKind
	if expectedKind == "" {
		expectedKind = endpoint.RouteDirectWebRTCTCP
	}
	if route.Kind != expectedKind {
		return remoteauth.PairingExchangeResult{}, fmt.Errorf("route %q kind %q does not match pairing connector kind %q", route.ID, route.Kind, expectedKind)
	}
	if _, err := remoteauth.ParsePairingClaimOfferForExchange(pairing.PairingClaimOffer); err != nil {
		return remoteauth.PairingExchangeResult{}, err
	}
	addrs := directCandidateAddresses(route, connector.Locators)
	if len(addrs) == 0 {
		return remoteauth.PairingExchangeResult{}, reportDirectFailure(request.Stamp().Generation, directFailurePairingSetup, fmt.Errorf("direct pairing route has no reachable addresses"))
	}

	startedAt := time.Now()
	lastAt := startedAt
	reportTiming := func(stage string) {
		now := time.Now()
		log.Printf("anytty direct pairing generation=%d stage=%s stage_ms=%d total_ms=%d", request.Stamp().Generation, stage, now.Sub(lastAt).Milliseconds(), now.Sub(startedAt).Milliseconds())
		lastAt = now
	}

	control := routeControlFunc(connector.RouteControl, route.NetworkHandle)

	if connector.Phase != nil {
		connector.Phase(clientruntime.EndpointPhaseConnecting)
	}
	var transportSess transport.Session
	if !connector.DisableQUIC && connector.NetworkDialer == nil && route.Kind == endpoint.RouteDirectWebRTCTCP && supportsDirectQUIC() {
		timeout := connector.QUICDialTimeout
		if timeout <= 0 {
			timeout = defaultDirectQUICDialTimeout
		}
		dialCtx, cancelDial := context.WithTimeout(ctx, timeout)
		sess, _, qErr := dialFirstDirectQUIC(dialCtx, addrs, control)
		cancelDial()
		if qErr == nil {
			transportSess = sess
			reportTiming("quic_connected")
		} else if ctx.Err() != nil {
			return remoteauth.PairingExchangeResult{}, reportDirectFailure(request.Stamp().Generation, directFailurePairingSetup, ctx.Err())
		}
	}
	if transportSess == nil {
		tcpDialer := connector.NetworkDialer
		if tcpDialer == nil && control != nil {
			tcpDialer = &net.Dialer{Control: control}
		}
		sess, _, err := dialFirstDirectTCP(ctx, addrs, tcpDialer, connector.TCPDialTimeout)
		if err != nil {
			return remoteauth.PairingExchangeResult{}, reportDirectFailure(request.Stamp().Generation, directFailurePairingSetup, err)
		}
		transportSess = sess
		reportTiming("tcp_connected")
	}

	opened, err := newOpenedDirectPairingSession(ctx, transportSess)
	if err != nil {
		_ = transportSess.Close()
		return remoteauth.PairingExchangeResult{}, reportDirectFailure(request.Stamp().Generation, directFailurePairingSetup, err)
	}
	if connector.Phase != nil {
		connector.Phase(clientruntime.EndpointPhaseAuthorizing)
	}
	result, err := (clientruntime.PairingService{Now: connector.Now}).Redeem(ctx, request, opened, pairing)
	if err != nil {
		return remoteauth.PairingExchangeResult{}, reportDirectFailure(request.Stamp().Generation, directFailurePairingHandshake, err)
	}
	reportTiming("pairing_authenticated")
	return result, nil
}

type openedDirectPairingSession struct {
	session     transport.Session
	control     transport.MessageStream
	handshake   *remoteauth.MessageStreamTransport
	peerBinding transport.ChannelBinding
	closeOnce   sync.Once
	closeErr    error
}

func newOpenedDirectPairingSession(ctx context.Context, session transport.Session) (*openedDirectPairingSession, error) {
	if session == nil {
		return nil, errors.New("direct pairing transport session is required")
	}
	control, err := session.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		return nil, fmt.Errorf("open direct pairing control stream: %w", err)
	}
	peerBinding, err := session.PeerBinding()
	if err != nil {
		return nil, fmt.Errorf("read direct pairing channel binding: %w", err)
	}
	carrier, err := remoteauth.NewMessageStreamTransport(control, session.Done())
	if err != nil {
		return nil, fmt.Errorf("prepare direct pairing carrier: %w", err)
	}
	return &openedDirectPairingSession{
		session:     session,
		control:     control,
		handshake:   carrier,
		peerBinding: peerBinding,
	}, nil
}

func (peer *openedDirectPairingSession) Transport() transport.Transport {
	if peer == nil {
		return nil
	}
	return peer.handshake
}

func (peer *openedDirectPairingSession) RemoteCertificateFingerprint() (string, error) {
	return "", errors.New("direct pairing uses TLS exporter channel binding")
}

func (peer *openedDirectPairingSession) PeerBinding() (remoteauth.ChannelBinding, error) {
	if peer == nil {
		return remoteauth.ChannelBinding{}, errors.New("direct pairing session is unavailable")
	}
	return remoteauth.ChannelBindingFromTransport(peer.peerBinding)
}

func (peer *openedDirectPairingSession) Close() error {
	if peer == nil {
		return nil
	}
	peer.closeOnce.Do(func() {
		if peer.session != nil {
			peer.closeErr = peer.session.Close()
		}
	})
	return peer.closeErr
}

var _ clientruntime.PairingPeerSession = (*openedDirectPairingSession)(nil)
var _ clientruntime.PairingPeerBinding = (*openedDirectPairingSession)(nil)
