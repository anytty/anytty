package webrtc

import (
	"context"
	"fmt"
	"sync"
	"time"

	pion "github.com/pion/webrtc/v4"
)

const (
	ICEGatheringDirectGrace      = 25 * time.Millisecond
	ICEGatheringCloudGrace       = 500 * time.Millisecond
	ICEGatheringSrflxWaitCap     = 900 * time.Millisecond
	ICEGatheringClientSrflxGrace = 80 * time.Millisecond
	ICEGatheringDaemonSrflxGrace = 50 * time.Millisecond
)

// ICEGatheringPolicy configures bounded non-trickle ICE gathering.
type ICEGatheringPolicy struct {
	RequireRelay   bool
	HasSTUN        bool
	AllowEmpty     bool
	PreferredGrace time.Duration
	SrflxWaitCap   time.Duration
}

// ICEGatheringPreferredGrace keeps the longer Cloud window only when the attempt has managed
// ICE servers and may still gather a TURN candidate. Direct-only attempts have no later class
// of candidate to wait for after host/srflx becomes available.
func ICEGatheringPreferredGrace(hasManagedICEServer bool) time.Duration {
	if hasManagedICEServer {
		return ICEGatheringCloudGrace
	}
	return ICEGatheringDirectGrace
}

// ICEGatheringWaiter bounds non-trickle gathering. Callers choose whether the
// preferred candidate is relay, srflx (when STUN is configured for direct P2P),
// or host/srflx (LAN direct without STUN).
type ICEGatheringWaiter struct {
	requireRelay   bool
	hasSTUN        bool
	allowEmpty     bool
	preferredGrace time.Duration
	srflxWaitCap   time.Duration
	anyReady       chan struct{}
	preferred      chan struct{}
	srflxReady     chan struct{}
	anyOnce        sync.Once
	preferredOnce  sync.Once
	srflxOnce      sync.Once
}

func NewICEGatheringWaiter(requireRelay, allowEmpty bool, preferredGrace time.Duration) *ICEGatheringWaiter {
	return NewICEGatheringWaiterWithPolicy(ICEGatheringPolicy{
		RequireRelay:   requireRelay,
		AllowEmpty:     allowEmpty,
		PreferredGrace: preferredGrace,
	})
}

func NewICEGatheringWaiterWithPolicy(policy ICEGatheringPolicy) *ICEGatheringWaiter {
	srflxWaitCap := policy.SrflxWaitCap
	if !policy.RequireRelay && policy.HasSTUN && srflxWaitCap <= 0 {
		srflxWaitCap = ICEGatheringSrflxWaitCap
	}
	return &ICEGatheringWaiter{
		requireRelay:   policy.RequireRelay,
		hasSTUN:        policy.HasSTUN,
		allowEmpty:     policy.AllowEmpty,
		preferredGrace: policy.PreferredGrace,
		srflxWaitCap:   srflxWaitCap,
		anyReady:       make(chan struct{}),
		preferred:      make(chan struct{}),
		srflxReady:     make(chan struct{}),
	}
}

func (waiter *ICEGatheringWaiter) Observe(candidate *pion.ICECandidate) {
	if waiter == nil || candidate == nil {
		return
	}
	waiter.anyOnce.Do(func() { close(waiter.anyReady) })
	if candidate.Typ == pion.ICECandidateTypeSrflx {
		waiter.srflxOnce.Do(func() { close(waiter.srflxReady) })
	}
	var preferred bool
	switch {
	case waiter.requireRelay:
		preferred = candidate.Typ == pion.ICECandidateTypeRelay
	case waiter.hasSTUN:
		preferred = candidate.Typ == pion.ICECandidateTypeSrflx
	default:
		preferred = candidate.Typ == pion.ICECandidateTypeHost || candidate.Typ == pion.ICECandidateTypeSrflx
	}
	if preferred {
		waiter.preferredOnce.Do(func() { close(waiter.preferred) })
	}
}

// HasSrflx reports whether at least one server-reflexive candidate was observed.
func (waiter *ICEGatheringWaiter) HasSrflx() bool {
	if waiter == nil {
		return false
	}
	select {
	case <-waiter.srflxReady:
		return true
	default:
		return false
	}
}

func (waiter *ICEGatheringWaiter) Wait(ctx context.Context, complete <-chan struct{}, hardTimeout time.Duration) error {
	if waiter == nil {
		return fmt.Errorf("ICE gathering waiter is not configured")
	}
	if hardTimeout <= 0 {
		return fmt.Errorf("ICE gathering timeout must be positive")
	}
	if waiter.preferredGrace <= 0 {
		return fmt.Errorf("ICE gathering grace must be positive")
	}
	hard := time.NewTimer(hardTimeout)
	defer hard.Stop()

	var srflxCapC <-chan time.Time
	if !waiter.requireRelay && waiter.hasSTUN && waiter.srflxWaitCap > 0 {
		srflxCap := time.NewTimer(waiter.srflxWaitCap)
		defer srflxCap.Stop()
		srflxCapC = srflxCap.C
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-complete:
		return waiter.requireCandidate()
	case <-waiter.preferred:
		grace := time.NewTimer(waiter.preferredGrace)
		defer grace.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-complete:
			return waiter.requireCandidate()
		case <-grace.C:
			return nil
		case <-hard.C:
			return waiter.requireCandidate()
		}
	case <-srflxCapC:
		if waiter.hasCandidate() || waiter.allowEmpty {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-complete:
			return waiter.requireCandidate()
		case <-waiter.anyReady:
			return nil
		case <-hard.C:
			return waiter.requireCandidate()
		}
	case <-hard.C:
		return waiter.requireCandidate()
	}
}

func (waiter *ICEGatheringWaiter) hasCandidate() bool {
	select {
	case <-waiter.anyReady:
		return true
	default:
		return false
	}
}

func (waiter *ICEGatheringWaiter) requireCandidate() error {
	if waiter.allowEmpty || waiter.hasCandidate() {
		return nil
	}
	return fmt.Errorf("ICE gathering produced no local candidates")
}
