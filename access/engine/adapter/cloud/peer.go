package cloud

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudprotocol "github.com/anytty/anytty/access/transport/protocol"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/connecttrace"
	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
)

type cloudPeerAttempt struct {
	preference     cloudv1.RelayPreference
	relayTransport endpoint.RelayTransport
}

type cloudSignalLifecycle interface {
	Done() <-chan struct{}
	Err() error
}

const (
	defaultRelayHedgePostAnswerWait = 600 * time.Millisecond
	defaultRelayHedgeMaxDelay       = 1200 * time.Millisecond
	defaultRelayHedgePostICEWait    = 1500 * time.Millisecond
	predYesRelayHedgePostAnswerWait = 900 * time.Millisecond
	predYesRelayHedgeMaxDelay       = 1500 * time.Millisecond
)

type natPredictionHint string

const (
	natPredictionNone  natPredictionHint = ""
	natPredictionYes   natPredictionHint = "yes"
	natPredictionMaybe natPredictionHint = "maybe"
	natPredictionNo    natPredictionHint = "no"
)

type relayHedgeConfig struct {
	postAnswerWait        time.Duration
	maxDelay              time.Duration
	postICEWait           time.Duration
	predYesPostAnswerWait time.Duration
	predYesMaxDelay       time.Duration
}

func defaultRelayHedgeConfig() relayHedgeConfig {
	return relayHedgeConfig{
		postAnswerWait:        defaultRelayHedgePostAnswerWait,
		maxDelay:              defaultRelayHedgeMaxDelay,
		postICEWait:           defaultRelayHedgePostICEWait,
		predYesPostAnswerWait: predYesRelayHedgePostAnswerWait,
		predYesMaxDelay:       predYesRelayHedgeMaxDelay,
	}
}

// directAttemptEvents relays milestone signals from the primary DIRECT_ONLY
// attempt to the event-driven Relay hedge coordinator. All methods are safe to
// call on a nil receiver and idempotent across repeated calls.
type directAttemptEvents struct {
	noSrflx       chan struct{}
	answerApplied chan struct{}
	iceConnected  chan struct{}
	natPrediction chan natPredictionHint
	noSrflxOnce   sync.Once
	answerOnce    sync.Once
	iceConnOnce   sync.Once
	natPredOnce   sync.Once
}

func newDirectAttemptEvents() *directAttemptEvents {
	return &directAttemptEvents{
		noSrflx:       make(chan struct{}),
		answerApplied: make(chan struct{}),
		iceConnected:  make(chan struct{}),
		natPrediction: make(chan natPredictionHint, 1),
	}
}

func (events *directAttemptEvents) ReportOfferGathered(hasSrflx bool) {
	if events == nil || hasSrflx {
		return
	}
	events.noSrflxOnce.Do(func() { close(events.noSrflx) })
}

func (events *directAttemptEvents) ReportAnswerApplied() {
	if events == nil {
		return
	}
	events.answerOnce.Do(func() { close(events.answerApplied) })
}

func (events *directAttemptEvents) ReportICEConnected() {
	if events == nil {
		return
	}
	events.iceConnOnce.Do(func() { close(events.iceConnected) })
}

func (events *directAttemptEvents) ReportNATPrediction(pred natPredictionHint) {
	if events == nil || pred == natPredictionNone {
		return
	}
	events.natPredOnce.Do(func() {
		select {
		case events.natPrediction <- pred:
		default:
		}
	})
}

var errCloudSignalingEndedDuringPeerSetup = errors.New("Cloud signaling ended during peer setup")

type openedCloudPeer struct {
	signaling          *cloudclient.SignalSession
	connection         transport.Transport
	session            transport.Session
	control            transport.MessageStream
	handshake          *remoteauth.MessageStreamTransport
	peerBinding        transport.ChannelBinding
	transportMode      string
	protocolClient     *internalprotocol.Client
	path               endpoint.Path
	selectedLocalType  string
	selectedRemoteType string
	closeOnce          sync.Once
	closeErr           error
}

func openResolvedCloudPeer(
	ctx context.Context,
	request clientruntime.AttemptRequest,
	cloud *cloudclient.Client,
	resolved *cloudclient.RouteResolution,
	identity remoteauth.ClientAccessIdentity,
	signer cloudclient.Signer,
	product cloudv1.ClientProduct,
	report func(clientruntime.EndpointPhase),
	verify func(context.Context, *openedCloudPeer) error,
) (*openedCloudPeer, error) {
	if ctx == nil {
		return nil, errors.New("Cloud peer attempt context is required")
	}
	attempts, err := planCloudPeerAttempts(request.Route().RelayMode, request.Route().RelayTransport)
	if err != nil {
		return nil, err
	}
	open := func(ctx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
		opened, err := openResolvedCloudPeerAttempt(ctx, request, cloud, resolved, identity, signer, product, report, attempt, events)
		if err != nil {
			return nil, err
		}
		if verify != nil {
			if err := verify(ctx, opened); err != nil {
				_ = opened.Close()
				return nil, err
			}
		}
		return opened, nil
	}
	if len(attempts) == 1 {
		startedAt := time.Now()
		opened, openErr := open(ctx, attempts[0], nil)
		if openErr != nil {
			return nil, openErr
		}
		relayLaunched := attempts[0].preference == cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY
		directLaunched := attempts[0].preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY
		var relayLaunchedAt time.Time
		if relayLaunched {
			relayLaunchedAt = startedAt
		}
		emitCloudPathSelected(ctx, opened, attempts[0], startedAt, relayLaunched, relayLaunchedAt, directLaunched)
		return opened, nil
	}
	return hedgeCloudPeerAttempts(ctx, attempts, defaultRelayHedgeConfig(), open)
}

func relayTransportOptions(value endpoint.RelayTransport) ([]endpoint.RelayTransport, error) {
	switch value {
	case "", endpoint.RelayTransportAuto:
		return []endpoint.RelayTransport{endpoint.RelayTransportUDP}, nil
	case endpoint.RelayTransportUDP, endpoint.RelayTransportTCP:
		return []endpoint.RelayTransport{value}, nil
	default:
		return nil, fmt.Errorf("unsupported Cloud relay transport %q", value)
	}
}

func planCloudPeerAttempts(mode endpoint.RelayMode, relayTransport endpoint.RelayTransport) ([]cloudPeerAttempt, error) {
	transportOptions, err := relayTransportOptions(relayTransport)
	if err != nil {
		return nil, err
	}
	switch mode {
	case "", endpoint.RelayAuto, endpoint.RelaySmart:
		attempts := []cloudPeerAttempt{{
			preference: cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY,
		}}
		for _, value := range transportOptions {
			attempts = append(attempts, cloudPeerAttempt{
				preference:     cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY,
				relayTransport: value,
			})
		}
		return attempts, nil
	case endpoint.RelayDirect:
		return []cloudPeerAttempt{{
			preference: cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY,
		}}, nil
	case endpoint.RelayOnly:
		attempts := make([]cloudPeerAttempt, 0, len(transportOptions))
		for _, value := range transportOptions {
			attempts = append(attempts, cloudPeerAttempt{
				preference:     cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY,
				relayTransport: value,
			})
		}
		return attempts, nil
	default:
		return nil, fmt.Errorf("unsupported Cloud relay mode %q", mode)
	}
}

func relayTransportProto(value endpoint.RelayTransport) cloudv1.RelayTransport {
	switch value {
	case endpoint.RelayTransportUDP:
		return cloudv1.RelayTransport_RELAY_TRANSPORT_UDP
	case endpoint.RelayTransportTCP:
		return cloudv1.RelayTransport_RELAY_TRANSPORT_TCP
	default:
		return cloudv1.RelayTransport_RELAY_TRANSPORT_UNSPECIFIED
	}
}

func (attempt cloudPeerAttempt) label() string {
	if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
		return "Direct"
	}
	return "Relay-QUIC"
}

type cloudPeerAttemptResult struct {
	index  int
	opened *openedCloudPeer
	err    error
}

func hedgeCloudPeerAttempts(
	ctx context.Context,
	attempts []cloudPeerAttempt,
	cfg relayHedgeConfig,
	open func(context.Context, cloudPeerAttempt, *directAttemptEvents) (*openedCloudPeer, error),
) (*openedCloudPeer, error) {
	if len(attempts) == 0 {
		return nil, errors.New("Cloud peer attempts are required")
	}
	if ctx == nil {
		return nil, errors.New("Cloud peer attempt context is required")
	}
	if cfg.postAnswerWait <= 0 {
		cfg.postAnswerWait = defaultRelayHedgePostAnswerWait
	}
	if cfg.maxDelay <= 0 {
		cfg.maxDelay = defaultRelayHedgeMaxDelay
	}
	if cfg.postICEWait <= 0 {
		cfg.postICEWait = defaultRelayHedgePostICEWait
	}
	if cfg.predYesPostAnswerWait <= 0 {
		cfg.predYesPostAnswerWait = predYesRelayHedgePostAnswerWait
	}
	if cfg.predYesMaxDelay <= 0 {
		cfg.predYesMaxDelay = predYesRelayHedgeMaxDelay
	}
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan cloudPeerAttemptResult, len(attempts))
	orderedErrors := make([]error, len(attempts))

	active := 0
	launch := func(index int, attemptEvents *directAttemptEvents) {
		active++
		attempt := attempts[index]
		go func() {
			opened, err := open(raceCtx, attempt, attemptEvents)
			results <- cloudPeerAttemptResult{index: index, opened: opened, err: err}
		}()
	}

	useEventHedge := len(attempts) > 1 && attempts[0].preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY
	startedAt := time.Now()
	var (
		events          *directAttemptEvents
		relaysStarted   bool
		relayLaunchedAt time.Time
		directLaunched  bool
		maxTimer        *time.Timer
		maxDelayC       <-chan time.Time
		postAnswerTimer *time.Timer
		postAnswerC     <-chan time.Time
		answerAppliedAt time.Time
		noSrflxC        <-chan struct{}
		answerAppliedC  <-chan struct{}
		iceConnectedC   <-chan struct{}
		natPredictionC  <-chan natPredictionHint
		iceConnected    bool
	)

	stopHedgeTriggers := func() {
		noSrflxC = nil
		answerAppliedC = nil
		iceConnectedC = nil
		natPredictionC = nil
		maxDelayC = nil
		postAnswerC = nil
		if maxTimer != nil {
			maxTimer.Stop()
			maxTimer = nil
		}
		if postAnswerTimer != nil {
			postAnswerTimer.Stop()
			postAnswerTimer = nil
		}
	}
	defer stopHedgeTriggers()

	startRelays := func(reason string) {
		if relaysStarted {
			return
		}
		relaysStarted = true
		stopHedgeTriggers()
		if ctx.Err() != nil {
			return
		}
		relayLaunchedAt = time.Now()
		elapsedMs := relayLaunchedAt.Sub(startedAt).Milliseconds()
		if elapsedMs < 0 {
			elapsedMs = 0
		}
		connecttrace.Event(ctx, "cloud_peer", "relay_hedge_triggered",
			"reason", reason,
			"elapsed_ms", elapsedMs,
		)
		log.Printf("anytty cloud relay_hedge trigger=%s", reason)
		for index := 1; index < len(attempts); index++ {
			launch(index, nil)
		}
	}

	applyNATPrediction := func(pred natPredictionHint) {
		natPredictionC = nil
		if relaysStarted || iceConnected {
			return
		}
		switch pred {
		case natPredictionNo:
			startRelays("nat_pred_no")
		case natPredictionYes:
			cfg.postAnswerWait = cfg.predYesPostAnswerWait
			cfg.maxDelay = cfg.predYesMaxDelay
			if maxTimer != nil {
				maxTimer.Stop()
				remaining := time.Until(startedAt.Add(cfg.maxDelay))
				if remaining <= 0 {
					startRelays("max_delay")
					return
				}
				maxTimer = time.NewTimer(remaining)
				maxDelayC = maxTimer.C
			}
			if postAnswerTimer != nil && !answerAppliedAt.IsZero() {
				postAnswerTimer.Stop()
				remaining := time.Until(answerAppliedAt.Add(cfg.postAnswerWait))
				if remaining <= 0 {
					startRelays("post_answer_timeout")
					return
				}
				postAnswerTimer = time.NewTimer(remaining)
				postAnswerC = postAnswerTimer.C
			}
		case natPredictionMaybe:
			// Standard 600ms post-answer / 1200ms ceiling already active.
		}
	}

	if useEventHedge {
		directLaunched = true
		events = newDirectAttemptEvents()
		noSrflxC = events.noSrflx
		answerAppliedC = events.answerApplied
		iceConnectedC = events.iceConnected
		natPredictionC = events.natPrediction
		maxTimer = time.NewTimer(cfg.maxDelay)
		maxDelayC = maxTimer.C
		launch(0, events)
	} else {
		relaysStarted = true
		relayLaunchedAt = startedAt
		for index := range attempts {
			if attempts[index].preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				directLaunched = true
			}
			launch(index, nil)
		}
	}

	for active > 0 {
		select {
		case result := <-results:
			active--
			if result.err == nil && result.opened != nil {
				stopHedgeTriggers()
				cancel()
				if active > 0 {
					go func(count int) {
						for ; count > 0; count-- {
							late := <-results
							if late.opened != nil {
								_ = late.opened.Close()
							}
						}
					}(active)
				}
				if ctx.Err() != nil {
					_ = result.opened.Close()
					return nil, ctx.Err()
				}
				emitCloudPathSelected(ctx, result.opened, attempts[result.index], startedAt, relaysStarted, relayLaunchedAt, directLaunched)
				return result.opened, nil
			}
			if result.opened != nil {
				_ = result.opened.Close()
			}
			if result.err == nil {
				result.err = errors.New("Cloud peer attempt returned no peer")
			}
			orderedErrors[result.index] = fmt.Errorf("Cloud %s attempt: %w", attempts[result.index].label(), result.err)
			if result.index == 0 && !relaysStarted {
				startRelays("direct_failed")
			}

		case <-noSrflxC:
			startRelays("no_srflx")

		case pred := <-natPredictionC:
			applyNATPrediction(pred)

		case <-answerAppliedC:
			answerAppliedC = nil
			answerAppliedAt = time.Now()
			if natPredictionC != nil {
				select {
				case pred := <-natPredictionC:
					applyNATPrediction(pred)
				default:
				}
			}
			if !iceConnected && !relaysStarted {
				postAnswerTimer = time.NewTimer(cfg.postAnswerWait)
				postAnswerC = postAnswerTimer.C
			}

		case <-iceConnectedC:
			iceConnectedC = nil
			iceConnected = true
			if postAnswerTimer != nil {
				postAnswerTimer.Stop()
				postAnswerTimer = nil
				postAnswerC = nil
			}
			if !relaysStarted {
				if maxTimer != nil {
					maxTimer.Stop()
				}
				maxTimer = time.NewTimer(cfg.postICEWait)
				maxDelayC = maxTimer.C
			}

		case <-postAnswerC:
			startRelays("post_answer_timeout")

		case <-maxDelayC:
			startRelays("max_delay")
		}
	}

	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return nil, errors.Join(orderedErrors...)
}

func openResolvedCloudPeerAttempt(
	ctx context.Context,
	request clientruntime.AttemptRequest,
	cloud *cloudclient.Client,
	resolved *cloudclient.RouteResolution,
	identity remoteauth.ClientAccessIdentity,
	signer cloudclient.Signer,
	product cloudv1.ClientProduct,
	report func(clientruntime.EndpointPhase),
	attempt cloudPeerAttempt,
	events *directAttemptEvents,
) (*openedCloudPeer, error) {
	startedAt := time.Now()
	lastAt := startedAt
	reportTiming := func(stage string) {
		now := time.Now()
		log.Printf("anytty cloud connect generation=%d stage=%s stage_ms=%d total_ms=%d", request.Stamp().Generation, stage, now.Sub(lastAt).Milliseconds(), now.Sub(startedAt).Milliseconds())
		lastAt = now
	}
	var (
		punchState *clientPunchOfferState
		relayState *clientRelayOfferState
	)
	closeState := func() {
		if punchState != nil {
			punchState.closeAll()
		}
		if relayState != nil {
			relayState.closeAll()
		}
	}
	if report != nil {
		report(clientruntime.EndpointPhaseConnecting)
	}
	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseSignaling, clientruntime.EndpointStageSignaling)
	signalSession, err := cloud.ExchangeOffer(ctx, resolved, identity, signer, product, uint64(request.Stamp().Generation), attempt.preference, relayTransportProto(attempt.relayTransport), func(ctx context.Context, ready *cloudv1.ClientReady) (cloudclient.ExchangeOfferPayload, error) {
		if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY {
			state, relayOffer, relayErr := prepareClientRelayOffer(ctx, resolved, ready)
			if relayErr != nil {
				return cloudclient.ExchangeOfferPayload{}, relayErr
			}
			relayState = state
			return cloudclient.ExchangeOfferPayload{PunchOffer: relayOffer}, nil
		}
		if !shouldUseCloudQUICPunch(ready, attempt.preference) {
			return cloudclient.ExchangeOfferPayload{}, errors.New("Cloud QUIC punch is not supported by Edge or daemon")
		}
		clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageICEGathering)
		gatherStartedAt := time.Now()
		state, punchOffer, punchErr := prepareClientPunchOffer(ctx, resolved, ready)
		if punchErr != nil {
			return cloudclient.ExchangeOfferPayload{}, punchErr
		}
		punchState = state
		emitDirectOfferReady(ctx, state.hasSrflx, time.Since(gatherStartedAt))
		events.ReportOfferGathered(state.hasSrflx || state.allowLoopback)
		return cloudclient.ExchangeOfferPayload{PunchOffer: punchOffer}, nil
	})
	if err != nil {
		closeState()
		return nil, err
	}
	reportTiming("signaling_answer_ready")
	peerContext, stopPeerContext := cloudPeerSetupContext(ctx, signalSession)
	defer stopPeerContext()
	if signalErr, ended := cloudSignalTerminalError(signalSession); ended {
		closeState()
		_ = signalSession.Close()
		return nil, signalErr
	}
	if relayState != nil {
		opened, relayErr := completeClientRelaySession(peerContext, relayState, signalSession)
		if relayErr != nil {
			return nil, relayErr
		}
		reportTiming("quic_relay_ready")
		return opened, nil
	}
	if punchState != nil {
		opened, punchErr := completeClientPunchSession(peerContext, punchState, signalSession, events)
		if punchErr != nil {
			return nil, punchErr
		}
		reportTiming("quic_punch_ready")
		return opened, nil
	}
	_ = signalSession.Close()
	return nil, errors.New("Cloud QUIC session state was not initialized")
}

func (opened *openedCloudPeer) handshakeTransport() (*remoteauth.MessageStreamTransport, error) {
	if opened == nil || opened.session == nil || opened.control == nil {
		return nil, errors.New("Cloud transport session is not prepared")
	}
	if opened.handshake == nil {
		carrier, err := remoteauth.NewMessageStreamTransport(opened.control, opened.session.Done())
		if err != nil {
			return nil, err
		}
		opened.handshake = carrier
	}
	return opened.handshake, nil
}

func cloudPeerSetupContext(parent context.Context, signaling cloudSignalLifecycle) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	if signaling == nil {
		return ctx, cancel
	}
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-signaling.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		cancel()
		<-watchDone
	}
}

func cloudSignalTerminalError(signaling cloudSignalLifecycle) (error, bool) {
	if signaling == nil {
		return nil, false
	}
	select {
	case <-signaling.Done():
		if err := signaling.Err(); err != nil {
			return err, true
		}
		return errCloudSignalingEndedDuringPeerSetup, true
	default:
		return nil, false
	}
}

// Transport returns the handshake carrier for pairing/account bootstrap.
func (opened *openedCloudPeer) Transport() transport.Transport {
	if opened == nil {
		return nil
	}
	if opened.handshake == nil && opened.session != nil && opened.control != nil {
		if carrier, err := opened.handshakeTransport(); err == nil {
			return carrier
		}
	}
	if opened.handshake != nil {
		return opened.handshake
	}
	return opened.connection
}

func (opened *openedCloudPeer) RemoteCertificateFingerprint() (string, error) {
	return "", errors.New("Cloud QUIC uses TLS exporter channel binding")
}

// PeerBinding implements clientruntime.PairingPeerBinding so PairingService.Redeem
// binds Cloud QUIC sessions via ChannelBindingFromTransport without burning
// single-use claims on losing race arms.
func (opened *openedCloudPeer) PeerBinding() (remoteauth.ChannelBinding, error) {
	if opened == nil {
		return remoteauth.ChannelBinding{}, errors.New("Cloud peer is unavailable")
	}
	return remoteauth.ChannelBindingFromTransport(opened.peerBinding)
}

func (opened *openedCloudPeer) TransportBinding() transport.ChannelBinding {
	if opened == nil {
		return transport.ChannelBinding{}
	}
	return opened.peerBinding
}

func shouldUseCloudQUICPunch(ready *cloudv1.ClientReady, preference cloudv1.RelayPreference) bool {
	if !supportsQUICPunch() || ready == nil || preference == cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY {
		return false
	}
	return containsCapability(ready.GetEdgeCapabilities(), cloudprotocol.CloudTransportQUICPunchV1) &&
		containsCapability(ready.GetDaemonCapabilities(), cloudprotocol.CloudTransportQUICPunchV1)
}

func containsCapability(caps []string, target string) bool {
	for _, c := range caps {
		if strings.EqualFold(strings.TrimSpace(c), target) {
			return true
		}
	}
	return false
}

func cloudTransportMode(opened *openedCloudPeer) string {
	if opened != nil && strings.TrimSpace(opened.transportMode) != "" {
		return strings.TrimSpace(opened.transportMode)
	}
	return cloudprotocol.CloudTransportQUICPunchV1
}

func (opened *openedCloudPeer) ObservedPath() endpoint.Path {
	if opened == nil {
		return ""
	}
	return opened.path
}

func (opened *openedCloudPeer) selectedCandidateTypes() (string, string) {
	if opened == nil {
		return "unknown", "unknown"
	}
	return normalizeCandidateType(opened.selectedLocalType), normalizeCandidateType(opened.selectedRemoteType)
}

func normalizeCandidateType(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return "unknown"
	}
	return trimmed
}

func cloudRouteKind(opened *openedCloudPeer, attempt cloudPeerAttempt) string {
	if opened != nil {
		switch opened.ObservedPath() {
		case endpoint.PathDirect:
			return "direct"
		case endpoint.PathSingleRelay:
			return "relay"
		}
	}
	if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY {
		return "relay"
	}
	return "direct"
}

func emitDirectOfferReady(ctx context.Context, hasSrflx bool, gatherDuration time.Duration) {
	gatherMs := gatherDuration.Milliseconds()
	if gatherMs < 0 {
		gatherMs = 0
	}
	connecttrace.Event(ctx, "cloud_peer", "direct_offer_ready",
		"has_srflx", hasSrflx,
		"gather_ms", gatherMs,
	)
}

// emitCloudPathSelected emits a non-PII connecttrace summary for the winning
// Cloud peer. direct_vs_relay_delta_ms is 0 when only one path ran; when both
// Direct and a Relay hedge ran concurrently, its magnitude is elapsed ms from
// relayLaunchedAt to winner readiness, signed negative when Direct beat Relay
// and positive when Relay won.
func emitCloudPathSelected(
	ctx context.Context,
	opened *openedCloudPeer,
	attempt cloudPeerAttempt,
	startedAt time.Time,
	relayLaunched bool,
	relayLaunchedAt time.Time,
	directLaunched bool,
) {
	routeKind := cloudRouteKind(opened, attempt)
	localType, remoteType := opened.selectedCandidateTypes()
	now := time.Now()
	setupMs := now.Sub(startedAt).Milliseconds()
	if setupMs < 0 {
		setupMs = 0
	}
	var deltaMs int64
	if directLaunched && relayLaunched && !relayLaunchedAt.IsZero() {
		raceDelta := now.Sub(relayLaunchedAt).Milliseconds()
		if raceDelta < 0 {
			raceDelta = 0
		}
		if routeKind == "direct" {
			deltaMs = -raceDelta
		} else {
			deltaMs = raceDelta
		}
	}
	connecttrace.Event(ctx, "cloud_peer", "cloud_path_selected",
		"route_kind", routeKind,
		"transport_mode", cloudTransportMode(opened),
		"selected_local_type", localType,
		"selected_remote_type", remoteType,
		"setup_ms", setupMs,
		"relay_launched", relayLaunched,
		"direct_vs_relay_delta_ms", deltaMs,
	)
}

func (opened *openedCloudPeer) Release() (*cloudclient.SignalSession, transport.Session) {
	if opened == nil {
		return nil, nil
	}
	signaling, session := opened.signaling, opened.session
	opened.signaling, opened.connection = nil, nil
	opened.session = nil
	opened.control, opened.handshake = nil, nil
	opened.protocolClient = nil
	return signaling, session
}

func (opened *openedCloudPeer) Close() error {
	if opened == nil {
		return nil
	}
	opened.closeOnce.Do(func() {
		opened.closeErr = errors.Join(opened.closeErr, releaseCloudSession(opened.signaling))
		if opened.protocolClient != nil {
			opened.closeErr = errors.Join(opened.closeErr, opened.protocolClient.Close())
		}
		if opened.session != nil {
			opened.closeErr = errors.Join(opened.closeErr, opened.session.Close())
		}
		if opened.connection != nil {
			opened.closeErr = errors.Join(opened.closeErr, opened.connection.Close())
		}
		if opened.signaling != nil {
			opened.closeErr = errors.Join(opened.closeErr, opened.signaling.Close())
		}
	})
	return opened.closeErr
}

var _ clientruntime.PairingPeerSession = (*openedCloudPeer)(nil)
var _ clientruntime.PairingPeerBinding = (*openedCloudPeer)(nil)
