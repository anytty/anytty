package cloud

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/access/engine/endpoint"
	"github.com/anytty/anytty/access/engine/port"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/connecttrace"
	"github.com/anytty/anytty/shared/transport/memory"
)

func TestCloudPeerRaceWaitsForAuthenticationAndClosesLatePeer(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	directConnected := make(chan struct{})
	winnerConn, winnerRemote := memory.NewPair()
	defer winnerRemote.Close()
	lateConn, lateRemote := memory.NewPair()
	defer lateRemote.Close()
	winner := &openedCloudPeer{connection: winnerConn}
	defer winner.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := hedgeCloudPeerAttempts(
		ctx,
		attempts,
		relayHedgeConfig{postAnswerWait: 30 * time.Millisecond, maxDelay: 100 * time.Millisecond},
		func(ctx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.icePolicy == port.ICETransportAll {
				// This transport connected first, but has not completed authentication.
				events.ReportOfferGathered(true)
				events.ReportAnswerApplied()
				close(directConnected)
				<-ctx.Done()
				return &openedCloudPeer{connection: lateConn}, nil
			}
			<-directConnected
			return winner, nil
		},
	)
	if err != nil || got != winner {
		t.Fatalf("authenticated winner = %p, err=%v", got, err)
	}
	closed := make(chan error, 1)
	go func() { _, err := lateRemote.Recv(); closed <- err }()
	select {
	case err := <-closed:
		if err == nil {
			t.Fatal("late transport was not closed")
		}
	case <-ctx.Done():
		t.Fatal("losing authentication attempt was not canceled and released")
	}
}

func TestCloudPeerRaceRetainsEveryAuthenticationFailure(t *testing.T) {
	attempts := []cloudPeerAttempt{
		{preference: cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY, icePolicy: port.ICETransportAll},
		{preference: cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY, icePolicy: port.ICETransportRelayOnly, relayTransport: endpoint.RelayTransportTCP},
	}
	directErr, tcpErr := errors.New("Direct certificate mismatch"), errors.New("TCP capability rejected")
	opened, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		defaultRelayHedgeConfig(),
		func(_ context.Context, attempt cloudPeerAttempt, _ *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				return nil, directErr
			}
			return nil, tcpErr
		},
	)
	if opened != nil || !errors.Is(err, directErr) || !errors.Is(err, tcpErr) {
		t.Fatalf("authentication failures lost: opened=%v err=%v", opened, err)
	}
}

func TestSDPHasSrflxCandidate(t *testing.T) {
	tests := []struct {
		name string
		sdp  string
		want bool
	}{
		{name: "empty", sdp: "", want: false},
		{name: "host only", sdp: "v=0\r\na=candidate:1 1 udp 2122260223 192.168.1.10 50000 typ host\r\n", want: false},
		{name: "relay only", sdp: "v=0\na=candidate:2 1 udp 16777215 1.2.3.4 50001 typ relay raddr 0.0.0.0 rport 0\n", want: false},
		{name: "srflx present", sdp: "v=0\r\na=candidate:1 1 udp 2122260223 192.168.1.10 50000 typ host\r\na=candidate:2 1 udp 1686052607 203.0.113.5 54321 typ srflx raddr 192.168.1.10 rport 50000\r\n", want: true},
		{name: "srflx at end of line", sdp: "a=candidate:2 1 udp 1686052607 203.0.113.5 54321 typ srflx", want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sdpHasSrflxCandidate(tc.sdp); got != tc.want {
				t.Fatalf("sdpHasSrflxCandidate() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestCloudPeerHedgeFastDirectNeverLaunchesRelay(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	directWinner := &openedCloudPeer{}
	var relayCalls atomic.Int32

	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{postAnswerWait: 60 * time.Millisecond, maxDelay: 250 * time.Millisecond},
		func(_ context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportOfferGathered(true)
				events.ReportAnswerApplied()
				time.Sleep(15 * time.Millisecond)
				events.ReportICEConnected()
				return directWinner, nil
			}
			relayCalls.Add(1)
			return &openedCloudPeer{}, nil
		},
	)
	if err != nil || got != directWinner {
		t.Fatalf("got=%p err=%v, want directWinner", got, err)
	}
	if relayCalls.Load() != 0 {
		t.Fatalf("relay calls = %d, want 0 when fast direct succeeds", relayCalls.Load())
	}
}

func TestCloudPeerHedgeTriggerNoSrflxLaunchesRelayImmediately(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelaySmart, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	relayWinner := &openedCloudPeer{}
	relayStarted := make(chan time.Time, 1)

	startedAt := time.Now()
	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{postAnswerWait: 2 * time.Second, maxDelay: 5 * time.Second},
		func(ctx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportOfferGathered(false)
				<-ctx.Done()
				return nil, ctx.Err()
			}
			relayStarted <- time.Now()
			return relayWinner, nil
		},
	)
	if err != nil || got != relayWinner {
		t.Fatalf("got=%p err=%v, want relayWinner", got, err)
	}
	delay := (<-relayStarted).Sub(startedAt)
	if delay > 200*time.Millisecond {
		t.Fatalf("relay started after %v on 0-srflx offer, want immediate trigger", delay)
	}
}

func TestCloudPeerHedgeTriggerDirectFailureLaunchesRelayImmediately(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	relayWinner := &openedCloudPeer{}
	relayStarted := make(chan time.Time, 1)

	startedAt := time.Now()
	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{postAnswerWait: 2 * time.Second, maxDelay: 5 * time.Second},
		func(_ context.Context, attempt cloudPeerAttempt, _ *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				return nil, errors.New("signaling failed")
			}
			relayStarted <- time.Now()
			return relayWinner, nil
		},
	)
	if err != nil || got != relayWinner {
		t.Fatalf("got=%p err=%v, want relayWinner", got, err)
	}
	delay := (<-relayStarted).Sub(startedAt)
	if delay > 200*time.Millisecond {
		t.Fatalf("relay started after %v on direct failure, want immediate trigger", delay)
	}
}

func TestCloudPeerHedgeTriggerPostAnswerTimeoutWithoutICEConnected(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	relayWinner := &openedCloudPeer{}
	answerAppliedAt := make(chan time.Time, 1)
	relayStartedAt := make(chan time.Time, 1)

	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{postAnswerWait: 50 * time.Millisecond, maxDelay: 2 * time.Second},
		func(ctx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportOfferGathered(true)
				answerAppliedAt <- time.Now()
				events.ReportAnswerApplied()
				<-ctx.Done()
				return nil, ctx.Err()
			}
			relayStartedAt <- time.Now()
			return relayWinner, nil
		},
	)
	if err != nil || got != relayWinner {
		t.Fatalf("got=%p err=%v, want relayWinner", got, err)
	}
	sinceAnswer := (<-relayStartedAt).Sub(<-answerAppliedAt)
	if sinceAnswer < 40*time.Millisecond || sinceAnswer > 500*time.Millisecond {
		t.Fatalf("relay started %v after ApplyAnswer, want ~50ms (well before 2s maxDelay)", sinceAnswer)
	}
}

func TestCloudPeerHedgeICEConnectedSuppressesPostAnswerTrigger(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	directWinner := &openedCloudPeer{}
	var relayCalls atomic.Int32

	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{postAnswerWait: 40 * time.Millisecond, maxDelay: 500 * time.Millisecond},
		func(_ context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportOfferGathered(true)
				events.ReportAnswerApplied()
				time.Sleep(10 * time.Millisecond)
				events.ReportICEConnected()
				// Verification finishes after postAnswerWait (40ms) but before maxDelay (500ms).
				time.Sleep(80 * time.Millisecond)
				return directWinner, nil
			}
			relayCalls.Add(1)
			return &openedCloudPeer{}, nil
		},
	)
	if err != nil || got != directWinner {
		t.Fatalf("got=%p err=%v, want directWinner", got, err)
	}
	if relayCalls.Load() != 0 {
		t.Fatalf("relay calls = %d, want 0 after ICEConnected cancelled postAnswerWait", relayCalls.Load())
	}
}

func TestCloudPeerHedgeICEConnectedExtendsHandshakeBudget(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	directWinner := &openedCloudPeer{}
	var relayCalls atomic.Int32

	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{
			postAnswerWait: 30 * time.Millisecond,
			maxDelay:       60 * time.Millisecond,
			postICEWait:    300 * time.Millisecond,
		},
		func(_ context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportOfferGathered(true)
				events.ReportAnswerApplied()
				time.Sleep(15 * time.Millisecond)
				events.ReportICEConnected()
				// High-RTT DTLS/remoteauth finishes past both postAnswerWait (30ms) and original maxDelay (60ms),
				// but within postICEWait (300ms): Relay must not be launched spuriously.
				time.Sleep(100 * time.Millisecond)
				return directWinner, nil
			}
			relayCalls.Add(1)
			return &openedCloudPeer{}, nil
		},
	)
	if err != nil || got != directWinner {
		t.Fatalf("got=%p err=%v, want directWinner", got, err)
	}
	if relayCalls.Load() != 0 {
		t.Fatalf("relay calls = %d, want 0 while direct completes within post-ICE handshake budget", relayCalls.Load())
	}
}

func TestCloudPeerHedgeStalledHandshakeAfterICEConnectedStillTriggersRelay(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	relayWinner := &openedCloudPeer{}
	iceConnectedAt := make(chan time.Time, 1)
	relayStartedAt := make(chan time.Time, 1)

	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{
			postAnswerWait: 2 * time.Second,
			maxDelay:       2 * time.Second,
			postICEWait:    50 * time.Millisecond,
		},
		func(ctx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				events.ReportOfferGathered(true)
				events.ReportAnswerApplied()
				iceConnectedAt <- time.Now()
				events.ReportICEConnected()
				// Simulate DTLS/remoteauth stalling indefinitely after ICEConnected.
				<-ctx.Done()
				return nil, ctx.Err()
			}
			relayStartedAt <- time.Now()
			return relayWinner, nil
		},
	)
	if err != nil || got != relayWinner {
		t.Fatalf("got=%p err=%v, want relayWinner", got, err)
	}
	sinceICE := (<-relayStartedAt).Sub(<-iceConnectedAt)
	if sinceICE < 40*time.Millisecond || sinceICE > 500*time.Millisecond {
		t.Fatalf("relay started %v after ICEConnected, want ~50ms postICEWait", sinceICE)
	}
}

func TestCloudPeerHedgeTriggerMaxDelayCeiling(t *testing.T) {
	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}
	relayWinner := &openedCloudPeer{}
	relayStartedAt := make(chan time.Time, 1)

	startedAt := time.Now()
	got, err := hedgeCloudPeerAttempts(
		context.Background(),
		attempts,
		relayHedgeConfig{postAnswerWait: 2 * time.Second, maxDelay: 60 * time.Millisecond},
		func(ctx context.Context, attempt cloudPeerAttempt, _ *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				// Simulate hung signaling (no offer gathered, no answer applied).
				<-ctx.Done()
				return nil, ctx.Err()
			}
			relayStartedAt <- time.Now()
			return relayWinner, nil
		},
	)
	if err != nil || got != relayWinner {
		t.Fatalf("got=%p err=%v, want relayWinner", got, err)
	}
	elapsed := (<-relayStartedAt).Sub(startedAt)
	if elapsed < 50*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("relay started after %v, want ~60ms maxDelay ceiling", elapsed)
	}
}

func TestCloudPeerAttemptsDefaultToDirectAndTCPRelay(t *testing.T) {
	for _, mode := range []endpoint.RelayMode{"", endpoint.RelayAuto, endpoint.RelaySmart} {
		for _, preference := range []endpoint.RelayTransport{"", endpoint.RelayTransportAuto} {
			attempts, err := planCloudPeerAttempts(mode, preference)
			if err != nil {
				t.Fatalf("planCloudPeerAttempts(%q): %v", mode, err)
			}
			if len(attempts) != 2 {
				t.Fatalf("planCloudPeerAttempts(%q) returned %d attempts", mode, len(attempts))
			}
			if attempts[0].preference != cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY || attempts[0].icePolicy != port.ICETransportAll {
				t.Fatalf("direct attempt for %q = %#v", mode, attempts[0])
			}
			if attempts[1].relayTransport != endpoint.RelayTransportTCP || attempts[1].icePolicy != port.ICETransportRelayOnly {
				t.Fatalf("relay attempts for %q = %#v", mode, attempts[1:])
			}
		}
	}
}

func TestCloudPeerAttemptsPreserveExplicitPolicies(t *testing.T) {
	direct, err := planCloudPeerAttempts(endpoint.RelayDirect, endpoint.RelayTransportTCP)
	if err != nil || len(direct) != 1 || direct[0].preference != cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY || direct[0].icePolicy != port.ICETransportAll {
		t.Fatalf("direct attempts=%#v err=%v", direct, err)
	}
	relay, err := planCloudPeerAttempts(endpoint.RelayOnly, endpoint.RelayTransportTCP)
	if err != nil || len(relay) != 1 || relay[0].preference != cloudv1.RelayPreference_RELAY_PREFERENCE_RELAY_ONLY || relay[0].icePolicy != port.ICETransportRelayOnly || relay[0].relayTransport != endpoint.RelayTransportTCP {
		t.Fatalf("relay attempts=%#v err=%v", relay, err)
	}
	for _, preference := range []endpoint.RelayTransport{"", endpoint.RelayTransportAuto} {
		relay, err = planCloudPeerAttempts(endpoint.RelayOnly, preference)
		if err != nil || len(relay) != 1 || relay[0].relayTransport != endpoint.RelayTransportTCP {
			t.Fatalf("automatic relay attempts=%#v err=%v", relay, err)
		}
	}
	for _, mode := range []endpoint.RelayMode{endpoint.RelayAuto, endpoint.RelaySmart, endpoint.RelayOnly} {
		attempts, err := planCloudPeerAttempts(mode, endpoint.RelayTransportUDP)
		if err != nil {
			t.Fatal(err)
		}
		wantCount := 2
		if mode == endpoint.RelayOnly {
			wantCount = 1
		}
		if len(attempts) != wantCount || attempts[len(attempts)-1].relayTransport != endpoint.RelayTransportUDP {
			t.Fatalf("explicit UDP mode=%q attempts=%#v", mode, attempts)
		}
	}
	if _, err := planCloudPeerAttempts("invalid", endpoint.RelayTransportAuto); err == nil {
		t.Fatal("invalid relay mode was accepted")
	}
	if _, err := planCloudPeerAttempts(endpoint.RelayOnly, "invalid"); err == nil {
		t.Fatal("invalid relay transport was accepted")
	}
}

func TestReleaseCloudSessionOnlyReleasesConfirmedLiveSession(t *testing.T) {
	tests := []struct {
		name      string
		confirmed bool
		closed    bool
		want      []string
	}{
		{name: "confirmed", confirmed: true, want: []string{"release"}},
		{name: "unconfirmed", want: nil},
		{name: "signaling already closed", confirmed: true, closed: true, want: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			order := make([]string, 0, 1)
			signaling := &closeTrackingCloudSignaling{confirmed: test.confirmed, done: make(chan struct{}), order: &order}
			if test.closed {
				close(signaling.done)
			}
			if err := releaseCloudSession(signaling); err != nil {
				t.Fatal(err)
			}
			if len(order) != len(test.want) || (len(test.want) == 1 && order[0] != test.want[0]) {
				t.Fatalf("release actions = %#v, want %#v", order, test.want)
			}
		})
	}
}

type closeTrackingCloudSignaling struct {
	confirmed bool
	done      chan struct{}
	order     *[]string
}

func (signaling *closeTrackingCloudSignaling) Done() <-chan struct{} {
	return signaling.done
}
func (signaling *closeTrackingCloudSignaling) PathConfirmed() bool { return signaling.confirmed }
func (signaling *closeTrackingCloudSignaling) ReleaseAndWait(context.Context) error {
	*signaling.order = append(*signaling.order, "release")
	return nil
}

type telemetrySnapshotPeer struct {
	port.WebRTCPeer
	snapshot port.WebRTCPeerSnapshot
}

func (p *telemetrySnapshotPeer) Snapshot(time.Time) (port.WebRTCPeerSnapshot, bool) {
	return p.snapshot, true
}

func (p *telemetrySnapshotPeer) Close() error { return nil }

func TestCloudPeerConnectTraceEventsDirectAndRelayHedge(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	attempts, err := planCloudPeerAttempts(endpoint.RelayAuto, endpoint.RelayTransportTCP)
	if err != nil {
		t.Fatal(err)
	}

	// Case 1: Fast direct win emits direct_offer_ready + cloud_path_selected (direct, relay_launched=false, no PII).
	ctxDirect, _ := connecttrace.Start(context.Background(), "cloud_route")
	buf.Reset()
	directPeer := &openedCloudPeer{
		path: endpoint.PathDirect,
		peer: &telemetrySnapshotPeer{
			snapshot: port.WebRTCPeerSnapshot{
				Path:                endpoint.PathDirect,
				LocalCandidateType:  "srflx",
				RemoteCandidateType: "host",
				LocalAddress:        "203.0.113.44",
				RemoteAddress:       "192.168.1.99",
			},
		},
	}
	got, err := hedgeCloudPeerAttempts(
		ctxDirect,
		attempts,
		relayHedgeConfig{postAnswerWait: 100 * time.Millisecond, maxDelay: 500 * time.Millisecond},
		func(callCtx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				emitDirectOfferReady(callCtx, true, 35*time.Millisecond)
				events.ReportOfferGathered(true)
				events.ReportAnswerApplied()
				events.ReportICEConnected()
				return directPeer, nil
			}
			t.Error("relay attempt should not launch on fast direct win")
			return nil, errors.New("unexpected relay")
		},
	)
	if err != nil || got != directPeer {
		t.Fatalf("direct win got=%p err=%v", got, err)
	}
	directLogs := buf.String()
	for _, want := range []string{
		"trace_id=" + connecttrace.ID(ctxDirect),
		"event=direct_offer_ready",
		"has_srflx=true",
		"gather_ms=35",
		"event=cloud_path_selected",
		"route_kind=direct",
		"selected_local_type=srflx",
		"selected_remote_type=host",
		"relay_launched=false",
		"direct_vs_relay_delta_ms=0",
	} {
		if !strings.Contains(directLogs, want) {
			t.Fatalf("direct connecttrace log missing %q:\n%s", want, directLogs)
		}
	}
	for _, forbidden := range []string{"203.0.113.44", "192.168.1.99"} {
		if strings.Contains(directLogs, forbidden) {
			t.Fatalf("connecttrace log leaked IP %q:\n%s", forbidden, directLogs)
		}
	}

	// Case 2: 0-srflx offer triggers relay_hedge_triggered and Relay wins with cloud_path_selected.
	ctxRelay, _ := connecttrace.Start(context.Background(), "cloud_route")
	buf.Reset()
	relayPeer := &openedCloudPeer{
		path: endpoint.PathSingleRelay,
		peer: &telemetrySnapshotPeer{
			snapshot: port.WebRTCPeerSnapshot{
				Path:                endpoint.PathSingleRelay,
				LocalCandidateType:  "relay",
				RemoteCandidateType: "srflx",
				LocalAddress:        "198.51.100.77",
			},
		},
	}
	got, err = hedgeCloudPeerAttempts(
		ctxRelay,
		attempts,
		relayHedgeConfig{postAnswerWait: time.Second, maxDelay: 2 * time.Second},
		func(callCtx context.Context, attempt cloudPeerAttempt, events *directAttemptEvents) (*openedCloudPeer, error) {
			if attempt.preference == cloudv1.RelayPreference_RELAY_PREFERENCE_DIRECT_ONLY {
				emitDirectOfferReady(callCtx, false, 12*time.Millisecond)
				events.ReportOfferGathered(false)
				<-callCtx.Done()
				return nil, callCtx.Err()
			}
			time.Sleep(15 * time.Millisecond)
			return relayPeer, nil
		},
	)
	if err != nil || got != relayPeer {
		t.Fatalf("relay win got=%p err=%v", got, err)
	}
	relayLogs := buf.String()
	for _, want := range []string{
		"trace_id=" + connecttrace.ID(ctxRelay),
		"event=direct_offer_ready",
		"has_srflx=false",
		"gather_ms=12",
		"event=relay_hedge_triggered",
		"reason=no_srflx",
		"elapsed_ms=",
		"event=cloud_path_selected",
		"route_kind=relay",
		"selected_local_type=relay",
		"selected_remote_type=srflx",
		"setup_ms=",
		"relay_launched=true",
		"direct_vs_relay_delta_ms=",
	} {
		if !strings.Contains(relayLogs, want) {
			t.Fatalf("relay connecttrace log missing %q:\n%s", want, relayLogs)
		}
	}
	if strings.Contains(relayLogs, "198.51.100.77") {
		t.Fatalf("connecttrace log leaked relay IP:\n%s", relayLogs)
	}
}
