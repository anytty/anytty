package webrtc

import (
	"context"
	"testing"
	"time"

	pion "github.com/pion/webrtc/v4"
)

func TestICEGatheringWaiterStopsAfterPreferredCandidate(t *testing.T) {
	waiter := NewICEGatheringWaiter(true, false, ICEGatheringCloudGrace)
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeHost})
	done := make(chan error, 1)
	go func() { done <- waiter.Wait(context.Background(), make(chan struct{}), 2*time.Second) }()

	select {
	case err := <-done:
		t.Fatalf("host candidate prematurely ended relay gathering: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeRelay})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(ICEGatheringCloudGrace + time.Second):
		t.Fatal("relay candidate did not end bounded gathering")
	}
}

func TestICEGatheringWaiterReturnsImmediatelyForDirectCandidate(t *testing.T) {
	waiter := NewICEGatheringWaiter(false, false, ICEGatheringDirectGrace)
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeHost})
	started := time.Now()
	if err := waiter.Wait(context.Background(), make(chan struct{}), time.Second); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("direct candidate waited %v before signaling", elapsed)
	}
}

func TestICEGatheringWaiterHardTimeoutKeepsDirectCandidate(t *testing.T) {
	waiter := NewICEGatheringWaiter(true, false, ICEGatheringCloudGrace)
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeHost})
	if err := waiter.Wait(context.Background(), make(chan struct{}), time.Millisecond); err != nil {
		t.Fatalf("hard timeout discarded usable direct candidate: %v", err)
	}
}

func TestICEGatheringWaiterRejectsEmptyGathering(t *testing.T) {
	waiter := NewICEGatheringWaiter(false, false, ICEGatheringDirectGrace)
	complete := make(chan struct{})
	close(complete)
	if err := waiter.Wait(context.Background(), complete, time.Second); err == nil {
		t.Fatal("empty ICE gathering was accepted")
	}
}

func TestICEGatheringWaiterAllowsEmptyDirectTCPGathering(t *testing.T) {
	waiter := NewICEGatheringWaiter(false, true, ICEGatheringDirectGrace)
	complete := make(chan struct{})
	close(complete)
	if err := waiter.Wait(context.Background(), complete, time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestICEGatheringPreferredGraceOnlyWaitsForManagedICECandidates(t *testing.T) {
	if got := ICEGatheringPreferredGrace(false); got != ICEGatheringDirectGrace {
		t.Fatalf("direct-only grace = %s, want %s", got, ICEGatheringDirectGrace)
	}
	if got := ICEGatheringPreferredGrace(true); got != ICEGatheringCloudGrace {
		t.Fatalf("managed ICE grace = %s, want %s", got, ICEGatheringCloudGrace)
	}
}

func TestICEGatheringWaiterWaitsForSrflxThenAppliesShortGrace(t *testing.T) {
	waiter := NewICEGatheringWaiterWithPolicy(ICEGatheringPolicy{
		RequireRelay:   false,
		HasSTUN:        true,
		PreferredGrace: 30 * time.Millisecond,
		SrflxWaitCap:   500 * time.Millisecond,
	})
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeHost})

	done := make(chan error, 1)
	go func() { done <- waiter.Wait(context.Background(), make(chan struct{}), 5*time.Second) }()

	// Host candidate alone must not end gathering while waiting for srflx.
	select {
	case err := <-done:
		t.Fatalf("host candidate prematurely ended STUN gathering: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	if waiter.HasSrflx() {
		t.Fatal("HasSrflx() = true before srflx arrived")
	}

	srflxAt := time.Now()
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeSrflx})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Wait() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("srflx candidate did not end bounded gathering after short grace")
	}
	if elapsed := time.Since(srflxAt); elapsed > 250*time.Millisecond {
		t.Fatalf("post-srflx grace took %v, expected ~30ms", elapsed)
	}
	if !waiter.HasSrflx() {
		t.Fatal("HasSrflx() = false after observing srflx")
	}
}

func TestICEGatheringWaiterSrflxCapFallsBackGracefullyToHost(t *testing.T) {
	waiter := NewICEGatheringWaiterWithPolicy(ICEGatheringPolicy{
		RequireRelay:   false,
		HasSTUN:        true,
		PreferredGrace: ICEGatheringClientSrflxGrace,
		SrflxWaitCap:   50 * time.Millisecond,
	})
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeHost})

	started := time.Now()
	err := waiter.Wait(context.Background(), make(chan struct{}), 5*time.Second)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("srflxWaitCap expiry with host candidate returned error: %v", err)
	}
	if elapsed < 40*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("srflxWaitCap elapsed = %v, want ~50ms (not 5s hardTimeout)", elapsed)
	}
	if waiter.HasSrflx() {
		t.Fatal("HasSrflx() = true when no srflx arrived")
	}
}

func TestICEGatheringWaiterCompleteEndsEarlyWithoutSrflx(t *testing.T) {
	waiter := NewICEGatheringWaiterWithPolicy(ICEGatheringPolicy{
		RequireRelay:   false,
		HasSTUN:        true,
		PreferredGrace: ICEGatheringClientSrflxGrace,
		SrflxWaitCap:   ICEGatheringSrflxWaitCap,
	})
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeHost})
	complete := make(chan struct{})
	close(complete)

	started := time.Now()
	if err := waiter.Wait(context.Background(), complete, 5*time.Second); err != nil {
		t.Fatalf("Wait() error = %v", err)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("complete with host waited %v instead of returning immediately", elapsed)
	}
}

func TestICEGatheringWaiterRelayIgnoresSrflxWaitCap(t *testing.T) {
	waiter := NewICEGatheringWaiterWithPolicy(ICEGatheringPolicy{
		RequireRelay:   true,
		HasSTUN:        true,
		PreferredGrace: 20 * time.Millisecond,
		SrflxWaitCap:   30 * time.Millisecond,
	})
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeHost})
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeSrflx})

	done := make(chan error, 1)
	go func() { done <- waiter.Wait(context.Background(), make(chan struct{}), 2*time.Second) }()

	// Must keep waiting past SrflxWaitCap (30ms) for a relay candidate.
	select {
	case err := <-done:
		t.Fatalf("relay waiter returned before relay candidate arrived: %v", err)
	case <-time.After(80 * time.Millisecond):
	}
	waiter.Observe(&pion.ICECandidate{Typ: pion.ICECandidateTypeRelay})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Wait() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("relay candidate did not end gathering")
	}
}

func TestAnswererGatheringPolicy(t *testing.T) {
	lan := answererGatheringPolicy(false, nil)
	if lan.RequireRelay || lan.HasSTUN || !lan.AllowEmpty || lan.PreferredGrace != ICEGatheringDirectGrace {
		t.Fatalf("LAN policy = %+v", lan)
	}
	directSTUN := answererGatheringPolicy(false, []ICEServer{{URLs: []string{"stun:edge.example:41102"}}})
	if directSTUN.RequireRelay || !directSTUN.HasSTUN || directSTUN.AllowEmpty || directSTUN.PreferredGrace != ICEGatheringDaemonSrflxGrace || directSTUN.SrflxWaitCap != ICEGatheringSrflxWaitCap {
		t.Fatalf("Direct STUN policy = %+v", directSTUN)
	}
	relay := answererGatheringPolicy(true, []ICEServer{{URLs: []string{"stun:edge.example:41102", "turn:edge.example:41102?transport=tcp"}}})
	if !relay.RequireRelay || relay.HasSTUN || relay.AllowEmpty || relay.PreferredGrace != ICEGatheringCloudGrace {
		t.Fatalf("Relay policy = %+v", relay)
	}
}
