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
	// Backoff must anchor to 28 Mbps * 0.85 = ~23.8 Mbps (NOT 50 Mbps * 0.85 = 42.5 Mbps).
	if next < 20_000_000 || next > 26_000_000 {
		t.Fatalf("anchored congestion target = %d bps, want ~23.8 Mbps", next)
	}
	// Learned soft cap must stay near ~25.7 Mbps to prevent sawtooth.
	if ctrl.softCapBPS < 24_000_000 || ctrl.softCapBPS > 28_000_000 {
		t.Fatalf("learned softCapBPS = %d, want ~25.7 Mbps", ctrl.softCapBPS)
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
		SentVideoBytes: 12_000_000, // ~24 Mbps over 4s
		AckedBytes:     12_000_000,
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
