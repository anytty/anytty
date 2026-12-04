package webrtc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/connecttrace"
	"github.com/anytty/anytty/shared/perftrace"
	"github.com/anytty/anytty/shared/transport"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/datachannel"
	pion "github.com/pion/webrtc/v4"
)

const (
	protocolChannelLabel = "protocol"
	mediaChannelLabel    = "media"
)

const (
	directGatherTimeout = 3 * time.Second
	cloudGatherTimeout  = 5 * time.Second
)

// ICECandidate 是 remote WebRTC primitive 的中性信令字段。
// 它不包含 Cloud 票据、Presence、Route 策略或 terminal 授权。
type ICECandidate struct {
	Candidate        string
	SDPMid           string
	SDPMLineIndex    uint32
	UsernameFragment string
}

// ICEServer 是创建 PeerConnection 所需的中性 ICE server 配置。
// credential 的来源与租约校验属于调用方，本包只把已经验证的值交给 Pion。
type ICEServer struct {
	URLs       []string
	Username   string
	Credential string
}

// SignalingOffer 是 Answerer 接受的单次 WebRTC offer。
// SessionID 只用于请求与响应关联，不代表 Cloud 或 pool session 真值。
type SignalingOffer struct {
	SessionID  string
	SDP        string
	Candidates []ICECandidate
}

// SignalingAnswer 是 Answerer 完成 gathering 后返回的 SDP 与 ICE candidate。
type SignalingAnswer struct {
	SessionID  string
	SDP        string
	Candidates []ICECandidate
	lifecycle  *peerLifecycle
}

// peerLifecycle owns one Pion peer and its single authorized protocol handler.
// Finalization always runs outside Pion callbacks and the handler goroutine.
type peerLifecycle struct {
	traceID          string
	peer             *pion.PeerConnection
	cancel           context.CancelFunc
	onPeerClosed     func()
	closePeerForTest func(*pion.PeerConnection) error

	mu              sync.Mutex
	handlerClaimed  bool
	handlerSealed   bool
	handlerFinished bool
	handlerDone     chan struct{}
	closing         chan struct{}
	watcherDone     chan struct{}
	done            chan struct{}
	closeOnce       sync.Once
}

func newPeerLifecycle(ctx context.Context, peer *pion.PeerConnection, cancel context.CancelFunc, onPeerClosed func(), closePeerForTest func(*pion.PeerConnection) error) *peerLifecycle {
	lifecycle := &peerLifecycle{
		traceID: connecttrace.ID(ctx),
		peer:    peer, cancel: cancel, onPeerClosed: onPeerClosed, closePeerForTest: closePeerForTest,
		handlerDone: make(chan struct{}), closing: make(chan struct{}), watcherDone: make(chan struct{}), done: make(chan struct{}),
	}
	go func() {
		defer close(lifecycle.watcherDone)
		select {
		case <-ctx.Done():
			lifecycle.requestClose()
		case <-lifecycle.closing:
		}
	}()
	return lifecycle
}

func (lifecycle *peerLifecycle) claimHandler() bool {
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if lifecycle.handlerSealed || lifecycle.handlerClaimed {
		return false
	}
	lifecycle.handlerClaimed = true
	return true
}

func (lifecycle *peerLifecycle) finishHandler() {
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if !lifecycle.handlerClaimed || lifecycle.handlerFinished {
		return
	}
	lifecycle.handlerFinished = true
	close(lifecycle.handlerDone)
}

func (lifecycle *peerLifecycle) requestClose() {
	if lifecycle == nil {
		return
	}
	lifecycle.closeOnce.Do(func() {
		lifecycle.mu.Lock()
		lifecycle.handlerSealed = true
		if !lifecycle.handlerClaimed {
			lifecycle.handlerFinished = true
			close(lifecycle.handlerDone)
		}
		lifecycle.mu.Unlock()
		close(lifecycle.closing)
		lifecycle.cancel()
		go lifecycle.finalize()
	})
}

func (lifecycle *peerLifecycle) closeAndWait() {
	if lifecycle == nil {
		return
	}
	lifecycle.requestClose()
	<-lifecycle.done
}

func (lifecycle *peerLifecycle) finalize() {
	_, trace := connecttrace.Start(connecttrace.Attach(context.Background(), lifecycle.traceID), "pool_peer_close")
	var closeErr error
	trace.Mark("peer_close_started")
	func() {
		defer func() {
			if recover() != nil {
				closeErr = errors.New("peer close panicked")
			}
		}()
		if lifecycle.closePeerForTest != nil {
			closeErr = lifecycle.closePeerForTest(lifecycle.peer)
		} else if lifecycle.peer != nil {
			closeErr = lifecycle.peer.GracefulClose()
		}
	}()
	trace.Mark("peer_close_returned")
	trace.Mark("handler_wait_started")
	<-lifecycle.handlerDone
	trace.Mark("handler_finished")
	trace.Mark("watcher_wait_started")
	<-lifecycle.watcherDone
	trace.Mark("watcher_finished")
	trace.Mark("callback_started")
	func() {
		defer func() {
			if recover() != nil {
				closeErr = errors.Join(closeErr, errors.New("peer close callback panicked"))
			}
		}()
		if lifecycle.onPeerClosed != nil {
			lifecycle.onPeerClosed()
		}
	}()
	trace.Mark("callback_finished")
	trace.End(closeErr)
	close(lifecycle.done)
}

// DataChannelSessionHandler 是 pool 侧 DTLS DataChannel 的端到端授权 owner。
// 实现必须先在 DataChannel 内完成 DeviceIdentity proof 与 CapabilityGrant 校验，再把受限 scope 交给 core-v2。
type DataChannelSessionHandler interface {
	// ServeDataChannel 接收尚未授权的可靠有序 DataChannel；实现完成握手前不得调用 core-v2。
	// peerDTLSFingerprint 必须由 WebRTC adapter 从当前本端 DTLSTransport 读取，不能来自 SDP。
	ServeDataChannel(context.Context, transport.Transport, string) error
}

// Answerer 把一个公开 WebRTC offer 协商成 pool answer。
// PeerConnection 只负责 ICE/DTLS/SCTP，不接收 grant、terminal payload 或 Cloud runtime 类型。
type Answerer struct {
	Handler DataChannelSessionHandler
	// RequireRelay prevents host/srflx candidates from bypassing a stream Relay path.
	RequireRelay bool
	// PeerConnections 只允许注入 Pion primitive 创建策略；nil 保持当前生产默认配置。
	PeerConnections PeerConnectionFactory
	// PionLogger owns embedded Pion diagnostics when PeerConnections is nil.
	PionLogger *slog.Logger
	// CloseOnDisconnected 用于 Direct/SSH ICE-TCP 的短连接 owner：对端关闭后立即释放共享 TCPMux ufrag。
	CloseOnDisconnected bool
	// OnPeerClosed 在 Pion peer 真正关闭后调用一次，供 listener 释放有界 admission token。
	OnPeerClosed func()
	// OnSessionStart 在可靠有序 DataChannel 打开并即将进入 pool 端到端授权入口时调用。
	// 它只用于连接级可观测性，不能修改授权、session generation 或 PeerConnection lifecycle。
	OnSessionStart func()
	// OnSessionError 接收 DataChannel 端到端认证或 application handler 的失败。
	OnSessionError   func(error)
	closePeerForTest func(*pion.PeerConnection) error
}

// Answer 创建 WebRTC answer，并把唯一可靠有序的 anytty DataChannel 交给端到端授权 handler。
func (answerer Answerer) Answer(ctx context.Context, offer *SignalingOffer, iceServers []ICEServer) (result *SignalingAnswer, resultErr error) {
	ctx, trace := connecttrace.Start(ctx, "pool_answer")
	defer func() { trace.End(resultErr) }()
	if offer != nil && answerer.PionLogger != nil {
		answerer.PionLogger.Info("anytty connect correlation", "trace_id", connecttrace.ID(ctx), "session_id", offer.SessionID)
	}
	if answerer.Handler == nil {
		return nil, fmt.Errorf("remote pool authorized data channel handler is not configured")
	}
	if offer == nil || strings.TrimSpace(offer.SDP) == "" {
		return nil, fmt.Errorf("remote pool signaling offer is empty")
	}
	configuration := pion.Configuration{ICEServers: make([]pion.ICEServer, 0, len(iceServers))}
	if answerer.RequireRelay {
		configuration.ICETransportPolicy = pion.ICETransportPolicyRelay
	}
	for _, server := range iceServers {
		if len(server.URLs) == 0 {
			continue
		}
		configuration.ICEServers = append(configuration.ICEServers, pion.ICEServer{
			URLs: append([]string(nil), server.URLs...), Username: server.Username, Credential: server.Credential,
		})
	}
	peerFactory := answerer.PeerConnections
	if peerFactory == nil {
		peerFactory = func(configuration pion.Configuration) (*pion.PeerConnection, error) {
			return NewAnswererPeerConnection(configuration, answerer.PionLogger)
		}
	}
	peer, err := peerFactory(configuration)
	trace.Mark("peer_created")
	if err != nil {
		return nil, fmt.Errorf("create remote pool peer connection: %w", err)
	}
	sessionCtx, cancel := context.WithCancel(ctx)
	if perftrace.Current() != nil && answerer.PionLogger != nil {
		go tracePeerPerformance(sessionCtx, peer, answerer.PionLogger, offer.SessionID)
	}
	lifecycle := newPeerLifecycle(ctx, peer, cancel, answerer.OnPeerClosed, answerer.closePeerForTest)
	var candidateMu sync.Mutex
	candidates := make([]ICECandidate, 0, 4)
	gathering := NewICEGatheringWaiter(answerer.RequireRelay, len(iceServers) == 0, ICEGatheringPreferredGrace(len(iceServers) > 0))
	peer.OnICECandidate(func(candidate *pion.ICECandidate) {
		if candidate == nil {
			return
		}
		gathering.Observe(candidate)
		json := candidate.ToJSON()
		wire := ICECandidate{Candidate: json.Candidate}
		if json.SDPMid != nil {
			wire.SDPMid = *json.SDPMid
		}
		if json.SDPMLineIndex != nil {
			wire.SDPMLineIndex = uint32(*json.SDPMLineIndex)
		}
		if json.UsernameFragment != nil {
			wire.UsernameFragment = *json.UsernameFragment
		}
		candidateMu.Lock()
		candidates = append(candidates, wire)
		candidateMu.Unlock()
	})
	peer.OnConnectionStateChange(func(state pion.PeerConnectionState) {
		if answerer.PionLogger != nil {
			answerer.PionLogger.Info("AnyTTY Cloud pool WebRTC state", "session_id", offer.SessionID, "component", "peer", "value", state.String())
			logPoolSelectedCandidatePair(answerer.PionLogger, peer, offer.SessionID, "peer_"+state.String())
		}
		if state == pion.PeerConnectionStateClosed {
			lifecycle.requestClose()
			return
		}
		if state == pion.PeerConnectionStateFailed || answerer.CloseOnDisconnected && state == pion.PeerConnectionStateDisconnected {
			lifecycle.requestClose()
		}
	})
	peer.OnICEConnectionStateChange(func(state pion.ICEConnectionState) {
		if answerer.PionLogger != nil {
			answerer.PionLogger.Info("AnyTTY Cloud pool WebRTC state", "session_id", offer.SessionID, "component", "ice", "value", state.String())
			// ICE graceful shutdown waits for this synchronous callback while
			// holding the gatherer lock. Read pair stats in the async peer callback.
		}
	})
	var mediaMu sync.Mutex
	var mediaChannel sharedtransport.MediaChannel
	var protocolTransport *datachannel.Transport
	peer.OnDataChannel(func(channel *pion.DataChannel) {
		if channel.Label() == mediaChannelLabel {
			adapter := NewChannel(channel)
			channel.OnOpen(func() {
				mediaMu.Lock()
				mediaChannel = adapter
				if protocolTransport != nil {
					protocolTransport.SetMediaChannel(adapter)
				}
				mediaMu.Unlock()
			})
			return
		}
		if channel.Label() != protocolChannelLabel || !channel.Ordered() || channel.MaxPacketLifeTime() != nil || channel.MaxRetransmits() != nil {
			channel.OnOpen(func() { _ = channel.Close() })
			return
		}
		protocolTransport = datachannel.New(NewChannel(channel))
		mediaMu.Lock()
		if mediaChannel != nil {
			protocolTransport.SetMediaChannel(mediaChannel)
		}
		mediaMu.Unlock()
		channel.OnOpen(func() {
			if !lifecycle.claimHandler() {
				_ = protocolTransport.Close()
				return
			}
			go func() {
				defer lifecycle.requestClose()
				defer lifecycle.finishHandler()
				defer func() {
					_ = recover()
				}()
				if answerer.OnSessionStart != nil {
					answerer.OnSessionStart()
				}
				dtlsFingerprint, fingerprintErr := LocalCertificateFingerprint(peer)
				if fingerprintErr == nil {
					fingerprintErr = answerer.Handler.ServeDataChannel(sessionCtx, protocolTransport, dtlsFingerprint)
				} else {
					_ = protocolTransport.Close()
				}
				if fingerprintErr != nil && sessionCtx.Err() == nil && answerer.OnSessionError != nil {
					answerer.OnSessionError(fingerprintErr)
				}
			}()
		})
	})
	if err := peer.SetRemoteDescription(pion.SessionDescription{Type: pion.SDPTypeOffer, SDP: offer.SDP}); err != nil {
		lifecycle.closeAndWait()
		return nil, fmt.Errorf("set remote pool offer: %w", err)
	}
	for _, candidate := range offer.Candidates {
		if err := peer.AddICECandidate(toPionCandidate(candidate)); err != nil {
			lifecycle.closeAndWait()
			return nil, fmt.Errorf("add remote pool ICE candidate: %w", err)
		}
	}
	localAnswer, err := peer.CreateAnswer(nil)
	if err != nil {
		lifecycle.closeAndWait()
		return nil, fmt.Errorf("create remote pool answer: %w", err)
	}
	gatherComplete := pion.GatheringCompletePromise(peer)
	trace.Mark("offer_applied_answer_created")
	if err := peer.SetLocalDescription(localAnswer); err != nil {
		lifecycle.closeAndWait()
		return nil, fmt.Errorf("set remote pool answer: %w", err)
	}
	timeout := directGatherTimeout
	if len(iceServers) > 0 {
		timeout = cloudGatherTimeout
	}
	if err := gathering.Wait(ctx, gatherComplete, timeout); err != nil {
		lifecycle.closeAndWait()
		return nil, err
	}
	description := peer.LocalDescription()
	trace.Mark("ice_gathered")
	if description == nil || strings.TrimSpace(description.SDP) == "" {
		lifecycle.closeAndWait()
		return nil, fmt.Errorf("remote pool answer has no local description")
	}
	candidateMu.Lock()
	wireCandidates := append([]ICECandidate(nil), candidates...)
	candidateMu.Unlock()
	return &SignalingAnswer{SessionID: offer.SessionID, SDP: description.SDP, Candidates: wireCandidates, lifecycle: lifecycle}, nil
}

func logPoolSelectedCandidatePair(logger *slog.Logger, peer *pion.PeerConnection, sessionID, event string) {
	if logger == nil || peer == nil || peer.SCTP() == nil || peer.SCTP().Transport() == nil || peer.SCTP().Transport().ICETransport() == nil {
		return
	}
	pair, ok := peer.SCTP().Transport().ICETransport().GetSelectedCandidatePairStats()
	if !ok {
		logger.Info("AnyTTY Cloud pool WebRTC selected pair", "session_id", sessionID, "event", event, "selected", false)
		return
	}
	report := peer.GetStats()
	local, localOK := report[pair.LocalCandidateID].(pion.ICECandidateStats)
	remote, remoteOK := report[pair.RemoteCandidateID].(pion.ICECandidateStats)
	if !localOK || !remoteOK {
		logger.Info("AnyTTY Cloud pool WebRTC selected pair", "session_id", sessionID, "event", event, "selected", true, "candidates", "unavailable")
		return
	}
	logger.Info("AnyTTY Cloud pool WebRTC selected pair", "session_id", sessionID, "event", event, "selected", true, "pair_id", pair.ID, "rtt_ms", pair.CurrentRoundTripTime*1000, "local_type", local.CandidateType.String(), "local_address", local.IP, "local_port", local.Port, "local_protocol", local.Protocol, "local_relay_protocol", local.RelayProtocol, "remote_type", remote.CandidateType.String(), "remote_address", remote.IP, "remote_port", remote.Port, "remote_protocol", remote.Protocol, "bytes_sent", pair.BytesSent, "bytes_received", pair.BytesReceived)
}

func toPionCandidate(candidate ICECandidate) pion.ICECandidateInit {
	lineIndex := uint16(candidate.SDPMLineIndex)
	result := pion.ICECandidateInit{Candidate: candidate.Candidate, SDPMLineIndex: &lineIndex}
	if candidate.SDPMid != "" {
		mid := candidate.SDPMid
		result.SDPMid = &mid
	}
	if candidate.UsernameFragment != "" {
		fragment := candidate.UsernameFragment
		result.UsernameFragment = &fragment
	}
	return result
}
