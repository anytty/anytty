package quic

import (
	"testing"
	"time"
)

func TestQUICRateControllerDoesNotInflateWhenIdle(t *testing.T) {
	t.Parallel()
	ctrl := newQUICRateController(16_000_000)
	now := time.Unix(1000, 0)

	// Initialize baseline.
	if _, changed := ctrl.Step(quicRateSample{
		Now:         now,
		MinRTT:      10 * time.Millisecond,
		SmoothedRTT: 10 * time.Millisecond,
		LatestRTT:   10 * time.Millisecond,
	}); changed {
		t.Fatal("initial tick should not emit target bitrate")
	}

	// Simulate 30s of static desktop (heartbeat ~100 Kbps).
	for i := 1; i <= 30; i++ {
		now = now.Add(time.Second)
		if bps, changed := ctrl.Step(quicRateSample{
			Now:            now,
			SentVideoBytes: 12_500, // 100 Kbps
			AckedBytes:     12_500,
			InFlightBytes:  4_000,
			MinRTT:         10 * time.Millisecond,
			SmoothedRTT:    10 * time.Millisecond,
			LatestRTT:      10 * time.Millisecond,
			PacketsSent:    uint64(i * 5),
		}); changed {
			t.Fatalf("idle desktop unexpectedly adjusted bitrate to %d", bps)
		}
	}
}

func TestQUICRateControllerAnchorsCongestionAndDampsSawtooth(t *testing.T) {
	t.Parallel()
	ctrl := newQUICRateController(50_000_000)
	now := time.Unix(2000, 0)

	ctrl.Step(quicRateSample{
		Now:         now,
		MinRTT:      10 * time.Millisecond,
		SmoothedRTT: 10 * time.Millisecond,
		LatestRTT:   10 * time.Millisecond,
		PacketsSent: 100,
	})

	// Router bufferbloat spikes RTT to 45ms (+35ms queue delay) while actual
	// ACKed delivery throughput is 28 Mbps (1.4 MB in 400ms). Moderate delay
	// confirms on 2 consecutive ticks (~800ms) so single-packet Wi-Fi jitter
	// does not trigger false drops.
	now = now.Add(400 * time.Millisecond)
	if _, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 2_500_000, // 50 Mbps sent
		AckedBytes:     1_400_000, // 28 Mbps delivered
		InFlightBytes:  700_000,
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    45 * time.Millisecond,
		LatestRTT:      48 * time.Millisecond,
		PacketsSent:    200,
		PacketsLost:    1,
	}); changed {
		t.Fatal("first moderate congestion tick should wait for confirmation tick")
	}
	now = now.Add(400 * time.Millisecond)
	next, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 2_500_000, // 50 Mbps sent
		AckedBytes:     1_400_000, // 28 Mbps delivered
		InFlightBytes:  700_000,
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    45 * time.Millisecond,
		LatestRTT:      48 * time.Millisecond,
		PacketsSent:    300,
		PacketsLost:    1,
	})
	if !changed {
		t.Fatal("expected congestion backoff on sustained +35ms queue delay")
	}
	// Backoff must anchor to 28 Mbps (floored to >=70% of 50 Mbps = 35 Mbps
	// per step to avoid single-tick 2 Mbps collapses) * 0.85 = ~29.75 Mbps.
	if next < 23_000_000 || next > 32_000_000 {
		t.Fatalf("anchored congestion target = %d bps, want ~29.75 Mbps", next)
	}
	// Learned soft cap must stay below original 50 Mbps to prevent sawtooth.
	if ctrl.softCapBPS < 24_000_000 || ctrl.softCapBPS > 36_000_000 {
		t.Fatalf("learned softCapBPS = %d, want damped cap below 50 Mbps", ctrl.softCapBPS)
	}

	// Inside the 5s holdoff window, clean samples must NOT ramp back up.
	now = now.Add(2 * time.Second)
	if bps, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 5_500_000,
		AckedBytes:     5_500_000,
		InFlightBytes:  60_000,
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    12 * time.Millisecond,
		LatestRTT:      12 * time.Millisecond,
		PacketsSent:    400,
		PacketsLost:    1,
	}); changed {
		t.Fatalf("unexpected upward probe during congestion holdoff: %d", bps)
	}

	// After the 5s holdoff + damped interval, clean saturated traffic probes
	// gently up toward softCapBPS without overshooting wildly back to 50 Mbps.
	now = now.Add(4 * time.Second)
	probed, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 15_000_000, // ~30 Mbps over 4s
		AckedBytes:     15_000_000,
		InFlightBytes:  50_000,
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    11 * time.Millisecond,
		LatestRTT:      11 * time.Millisecond,
		PacketsSent:    900,
		PacketsLost:    1,
	})
	if !changed {
		t.Fatal("expected gentle upward probe after clean holdoff")
	}
	if probed <= next || probed > ctrl.softCapBPS {
		t.Fatalf("damped probe = %d, want (%d, %d]", probed, next, ctrl.softCapBPS)
	}
}

func TestQUICRateControllerIgnoresRandomAudioDatagramLossAndAvoidsCollapse(t *testing.T) {
	t.Parallel()
	ctrl := newQUICRateController(20_000_000)
	now := time.Unix(3000, 0)

	ctrl.Step(quicRateSample{
		Now:         now,
		MinRTT:      10 * time.Millisecond,
		SmoothedRTT: 10 * time.Millisecond,
		LatestRTT:   10 * time.Millisecond,
		PacketsSent: 100,
	})

	// 2 lost UDP packets (e.g. audio datagrams) over 55 packets on a clean 12ms
	// Wi-Fi link (queueDelay = 2ms) must NOT reduce video bitrate.
	now = now.Add(400 * time.Millisecond)
	if bps, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 800_000,
		AckedBytes:     800_000,
		InFlightBytes:  80_000,
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    12 * time.Millisecond,
		LatestRTT:      12 * time.Millisecond,
		PacketsSent:    155,
		PacketsLost:    2,
	}); changed {
		t.Fatalf("random low-delay packet loss unexpectedly cut bitrate to %d", bps)
	}

	// Even on a severe in-flight burst with 0 ACKed bytes (e.g. right after
	// clearInFlight on a keyframe cancel), bitrate must step down smoothly
	// instead of collapsing straight to 2 Mbps.
	now = now.Add(400 * time.Millisecond)
	next, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 1_000_000,
		AckedBytes:     0,
		InFlightBytes:  900_000,
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    70 * time.Millisecond,
		LatestRTT:      75 * time.Millisecond,
		PacketsSent:    250,
		PacketsLost:    3,
	})
	if !changed {
		t.Fatal("expected severe backoff")
	}
	if next < 7_000_000 {
		t.Fatalf("severe backoff collapsed to %d bps, want smooth step-down >= 7 Mbps", next)
	}
}

func TestQUICRateControllerConvergesUnderZeroQueuePolicer(t *testing.T) {
	t.Parallel()
	ctrl := newQUICRateController(24_000_000)
	now := time.Unix(4000, 0)

	// Initialize baseline RTT (10ms).
	ctrl.Step(quicRateSample{
		Now:         now,
		MinRTT:      10 * time.Millisecond,
		SmoothedRTT: 10 * time.Millisecond,
		LatestRTT:   10 * time.Millisecond,
		PacketsSent: 100,
	})

	// Simulate a 20 Mbps zero-queue token-bucket policer:
	// queueDelay stays tiny (2ms < 15ms), ackedBPS is 19.5 Mbps, and excess
	// packets suffer 3.5% loss (7 lost / 200 sent per 400ms tick).
	// Tick 1 must NOT react prematurely (filters single-tick glitch).
	pktSent := uint64(100)
	pktLost := uint64(0)
	now = now.Add(400 * time.Millisecond)
	pktSent += 200
	pktLost += 7
	if bps, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 1_200_000, // 24 Mbps sent over 400ms
		AckedBytes:     975_000,   // 19.5 Mbps delivered over 400ms
		InFlightBytes:  80_000,    // zero-queue policer keeps in-flight low
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    12 * time.Millisecond,
		LatestRTT:      12 * time.Millisecond, // queueDelay = 2ms
		PacketsSent:    pktSent,
		PacketsLost:    pktLost,
	}); changed {
		t.Fatalf("single tick of policing loss unexpectedly adjusted bitrate to %d", bps)
	}

	// Tick 2 (consecutive policing loss) triggers moderate backoff, anchors
	// softCapBPS to ~90% of ewmaAckedBPS (19.5 Mbps * 0.90 = 17.55 Mbps),
	// and drops target smoothly into ~17-18.5 Mbps.
	now = now.Add(400 * time.Millisecond)
	pktSent += 200
	pktLost += 7
	backedOff, changed := ctrl.Step(quicRateSample{
		Now:            now,
		SentVideoBytes: 1_200_000,
		AckedBytes:     975_000,
		InFlightBytes:  80_000,
		MinRTT:         10 * time.Millisecond,
		SmoothedRTT:    12 * time.Millisecond,
		LatestRTT:      12 * time.Millisecond,
		PacketsSent:    pktSent,
		PacketsLost:    pktLost,
	})
	if !changed {
		t.Fatal("expected moderate backoff on 2 consecutive ticks of 3.5% policing loss")
	}
	if backedOff < 17_000_000 || backedOff > 18_500_000 {
		t.Fatalf("policing backoff target = %d bps, want [17_000_000, 18_500_000]", backedOff)
	}
	if ctrl.softCapBPS < 17_000_000 || ctrl.softCapBPS > 18_000_000 {
		t.Fatalf("policing softCapBPS = %d bps, want ~17.55 Mbps", ctrl.softCapBPS)
	}

	// Simulate 20s of steady-state operation where encoder follows targetBPS
	// under the 20 Mbps policed ceiling: verify smooth convergence in
	// ~17-18.5 Mbps with zero sawtooth collapse.
	target := backedOff
	for i := 0; i < 50; i++ {
		now = now.Add(400 * time.Millisecond)
		sentBytes := target * 400 / 1000 / 8
		ackedBytes := sentBytes
		pktSent += 180
		var lostDelta uint64
		if target > 20_000_000 {
			ackedBytes = 975_000
			lostDelta = 7 // 3.8% policing drop above 20 Mbps
		}
		pktLost += lostDelta
		if next, upd := ctrl.Step(quicRateSample{
			Now:            now,
			SentVideoBytes: sentBytes,
			AckedBytes:     ackedBytes,
			InFlightBytes:  60_000,
			MinRTT:         10 * time.Millisecond,
			SmoothedRTT:    12 * time.Millisecond,
			LatestRTT:      12 * time.Millisecond,
			PacketsSent:    pktSent,
			PacketsLost:    pktLost,
		}); upd {
			target = next
		}
		if target < 16_500_000 || target > 19_000_000 {
			t.Fatalf("step %d: target = %d bps oscillated outside smooth policed band [16.5M, 19.0M]", i, target)
		}
	}
	if target < 17_000_000 || target > 18_500_000 {
		t.Fatalf("converged target = %d bps, want [17_000_000, 18_500_000]", target)
	}
}

func TestQUICRateControllerRespectsMaxBitrateCap(t *testing.T) {
	t.Parallel()
	ctrl := newQUICRateController(5_000_000)
	ctrl.SetMaxBitrate(20_000_000)
	now := time.Unix(5000, 0)

	ctrl.Step(quicRateSample{
		Now:         now,
		MinRTT:      10 * time.Millisecond,
		SmoothedRTT: 10 * time.Millisecond,
		LatestRTT:   10 * time.Millisecond,
		PacketsSent: 10,
	})

	target := int64(5_000_000)
	for i := 1; i <= 40; i++ {
		now = now.Add(2 * time.Second)
		bytes := target * 2 / 8
		if next, changed := ctrl.Step(quicRateSample{
			Now:            now,
			SentVideoBytes: bytes,
			AckedBytes:     bytes,
			InFlightBytes:  40_000,
			MinRTT:         10 * time.Millisecond,
			SmoothedRTT:    11 * time.Millisecond,
			LatestRTT:      11 * time.Millisecond,
			PacketsSent:    uint64(10 + i*200),
		}); changed {
			target = next
		}
		if target > 20_000_000 {
			t.Fatalf("step %d: target %d exceeded MaxBitrate cap 20_000_000", i, target)
		}
	}
	if target != 20_000_000 {
		t.Fatalf("expected clean ramp to converge at MaxBitrate 20_000_000, got %d", target)
	}
}
