package quic

import "time"

const (
	rateControlInterval        = 400 * time.Millisecond
	rateControlMinBPS    int64 = 2_000_000
	rateControlMaxBPS    int64 = 100_000_000
	rateControlIdleBPS   int64 = 1_500_000
	rateControlMinInFlight     = int64(384 << 10)
	rateControlCleanInFlight   = int64(192 << 10)

	rateControlModerateDelay      = 25 * time.Millisecond
	rateControlSevereDelay        = 55 * time.Millisecond
	rateControlCleanDelay         = 12 * time.Millisecond
	rateControlModerateLoss       = 0.03
	rateControlSevereLoss         = 0.06
	rateControlPolicingLoss       = 0.025
	rateControlMinLossPackets     = 50
	rateControlPolicingMinPackets = 80

	rateControlCongestionHold = 5 * time.Second
	rateControlProbeInterval  = 1600 * time.Millisecond
	rateControlDampedInterval = 3000 * time.Millisecond
	rateControlBaseRTTWindow  = 30 * time.Second
)

type quicRateSample struct {
	Now            time.Time
	SentVideoBytes int64
	AckedBytes     int64
	InFlightBytes  int64
	MinRTT         time.Duration
	SmoothedRTT    time.Duration
	LatestRTT      time.Duration
	PacketsSent    uint64
	PacketsLost    uint64
}

// quicRateController implements a delay-gradient and delivery-rate closed-loop
// video bitrate controller for QUIC MediaSession. It anchors congestion
// backoff to actual receiver-ACKed throughput and remembers a damped soft cap
// to prevent sawtooth bitrate/FPS oscillation and router bufferbloat.
type quicRateController struct {
	initialized bool
	lastTickAt  time.Time
	lastPktSent uint64
	lastPktLost uint64

	baseRTT      time.Duration
	baseRTTSetAt time.Time

	targetBPS          int64
	maxBPS             int64
	softCapBPS         int64
	ewmaAckedBPS       int64
	congestedTicks     int
	policingLossStreak int
	congestedHoldUntil time.Time
	lastAdjustAt       time.Time
	cleanSince         time.Time
}

func newQUICRateController(initialBPS int64) *quicRateController {
	c := &quicRateController{
		maxBPS: rateControlMaxBPS,
	}
	c.targetBPS = c.clamp(initialBPS)
	return c
}

func (c *quicRateController) clamp(bps int64) int64 {
	if bps <= 0 {
		return 0
	}
	maxBPS := rateControlMaxBPS
	if c != nil && c.maxBPS > 0 && c.maxBPS < maxBPS {
		maxBPS = c.maxBPS
	}
	if bps < rateControlMinBPS {
		return rateControlMinBPS
	}
	if bps > maxBPS {
		return maxBPS
	}
	return bps
}

// SetMaxBitrate configures an optional upper bound (e.g. 20 Mbps for a policed
// Cloud Relay path). Values <= 0 restore the default maximum.
func (c *quicRateController) SetMaxBitrate(bps int64) {
	if c == nil {
		return
	}
	if bps <= 0 || bps > rateControlMaxBPS {
		c.maxBPS = rateControlMaxBPS
		return
	}
	if bps < rateControlMinBPS {
		bps = rateControlMinBPS
	}
	c.maxBPS = bps
	if c.targetBPS > c.maxBPS {
		c.targetBPS = c.maxBPS
	}
	if c.softCapBPS > c.maxBPS {
		c.softCapBPS = c.maxBPS
	}
}

// SetInitialTarget seeds the controller's starting target bitrate if not yet
// actively adapting.
func (c *quicRateController) SetInitialTarget(bps int64) {
	if c == nil || bps <= 0 {
		return
	}
	c.targetBPS = c.clamp(bps)
}

// Step processes one measurement interval and returns (newTargetBPS, true) when
// the encoder should update its target bitrate.
func (c *quicRateController) Step(sample quicRateSample) (int64, bool) {
	if c == nil {
		return 0, false
	}
	now := sample.Now
	if now.IsZero() {
		now = time.Now()
	}
	if !c.initialized {
		c.initialized = true
		c.lastTickAt = now
		c.lastPktSent = sample.PacketsSent
		c.lastPktLost = sample.PacketsLost
		c.observeBaseRTT(now, sample)
		return 0, false
	}

	dt := now.Sub(c.lastTickAt)
	if dt < 100*time.Millisecond {
		return 0, false
	}
	c.lastTickAt = now

	var deltaSent, deltaLost uint64
	if sample.PacketsSent >= c.lastPktSent {
		deltaSent = sample.PacketsSent - c.lastPktSent
	}
	if sample.PacketsLost >= c.lastPktLost {
		deltaLost = sample.PacketsLost - c.lastPktLost
	}
	c.lastPktSent = sample.PacketsSent
	c.lastPktLost = sample.PacketsLost

	c.observeBaseRTT(now, sample)

	dtSec := dt.Seconds()
	sentBPS := int64(float64(sample.SentVideoBytes*8) / dtSec)
	ackedBPS := int64(float64(sample.AckedBytes*8) / dtSec)
	if ackedBPS >= rateControlMinBPS {
		if c.ewmaAckedBPS == 0 {
			c.ewmaAckedBPS = ackedBPS
		} else {
			c.ewmaAckedBPS = (c.ewmaAckedBPS*3 + ackedBPS) / 4
		}
	}

	// Idle/static desktop guard: never inflate or disturb target bitrate when
	// the encoder is only emitting low-rate heartbeat frames.
	if sentBPS < rateControlIdleBPS && sample.InFlightBytes < rateControlCleanInFlight {
		c.congestedTicks = 0
		c.policingLossStreak = 0
		c.cleanSince = time.Time{}
		return 0, false
	}

	if c.targetBPS <= 0 {
		seed := sentBPS
		if ackedBPS > seed {
			seed = ackedBPS
		}
		c.targetBPS = c.clamp(seed)
	}

	observedRTT := sample.SmoothedRTT
	if sample.LatestRTT > observedRTT {
		observedRTT = sample.LatestRTT
	}
	var queueDelay time.Duration
	if c.baseRTT > 0 && observedRTT > c.baseRTT {
		queueDelay = observedRTT - c.baseRTT
	}

	lossRate := 0.0
	if deltaSent >= rateControlMinLossPackets {
		lossRate = float64(deltaLost) / float64(deltaSent)
	}

	// Dynamic in-flight thresholds scale with current bitrate (~80ms congested,
	// ~35ms clean) so high-bitrate 2K60 BDP does not trigger false alarms while
	// real queue growth is caught early.
	congestedInFlight := max(rateControlMinInFlight, c.targetBPS/8*80/1000)
	cleanInFlight := max(rateControlCleanInFlight, c.targetBPS/8*35/1000)

	// Only attribute RTT inflation to self-induced bufferbloat when there is
	// actually data queued in flight (prevents single-frame Wi-Fi beacon jitter
	// on an idle desktop from falsely crushing encoder bitrate).
	delayWithQueue := queueDelay >= rateControlModerateDelay && sample.InFlightBytes >= 64<<10
	severeDelayWithQueue := queueDelay >= rateControlSevereDelay && sample.InFlightBytes >= 192<<10
	// Random single-packet Wi-Fi loss (including unreliable 96 kbps audio
	// datagrams) on a low-delay link is not congestion; require either queue
	// delay alongside moderate loss, sustained zero-queue token-bucket
	// policing loss (>=2.5% over >=80 packets for 2 consecutive ticks), or
	// severe loss.
	congestedLoss := lossRate >= rateControlModerateLoss && queueDelay >= 15*time.Millisecond
	severeLoss := lossRate >= rateControlSevereLoss && (queueDelay >= 15*time.Millisecond || deltaSent >= 80)
	if deltaSent >= rateControlPolicingMinPackets && lossRate >= rateControlPolicingLoss {
		c.policingLossStreak++
	} else {
		c.policingLossStreak = 0
	}
	policingLoss := c.policingLossStreak >= 2

	severe := severeDelayWithQueue ||
		severeLoss ||
		sample.InFlightBytes >= congestedInFlight*2
	moderate := severe ||
		delayWithQueue ||
		congestedLoss ||
		policingLoss ||
		sample.InFlightBytes >= congestedInFlight

	if moderate {
		c.cleanSince = time.Time{}
		c.congestedTicks++
		// Moderate delay requires 2 consecutive ticks (~800ms) to filter out
		// transient single-packet Wi-Fi jitter; severe congestion and
		// already-confirmed 2-tick policing loss act immediately.
		if !severe && !policingLoss && c.congestedTicks < 2 {
			return 0, false
		}
		c.congestedHoldUntil = now.Add(rateControlCongestionHold)

		// Anchor backoff to smoothed delivery rate when queue-limited, but
		// floor the anchor so a single GOP-cancel tick with cleared in-flight
		// ACKs can never collapse bitrate straight down to 2 Mbps.
		anchor := c.targetBPS
		deliveryBPS := ackedBPS
		if c.ewmaAckedBPS > deliveryBPS {
			deliveryBPS = c.ewmaAckedBPS
		}
		queueLimited := sentBPS >= c.targetBPS/2 || sample.InFlightBytes >= congestedInFlight
		if queueLimited && deliveryBPS >= rateControlMinBPS && deliveryBPS < anchor {
			anchor = deliveryBPS
		}
		minAnchor := c.targetBPS * 70 / 100
		if severe {
			minAnchor = c.targetBPS * 55 / 100
		}
		if anchor < minAnchor {
			anchor = minAnchor
		}

		var next int64
		if policingLoss && !severe && !delayWithQueue && !congestedLoss {
			// Zero-queue token-bucket policer drops excess packets without
			// inflating RTT. Anchor softCapBPS smoothly to 90% of delivered
			// throughput (ewmaAckedBPS) so encoder bitrate settles stably just
			// below the policed ceiling without sawtooth oscillation.
			policedDelivery := c.ewmaAckedBPS
			if policedDelivery < rateControlMinBPS {
				policedDelivery = ackedBPS
			}
			if policedDelivery < rateControlMinBPS {
				policedDelivery = anchor
			}
			learnedCap := c.clamp(policedDelivery * 90 / 100)
			if c.softCapBPS == 0 || learnedCap < c.softCapBPS {
				c.softCapBPS = learnedCap
			} else {
				c.softCapBPS = c.clamp((c.softCapBPS*3 + learnedCap) / 4)
			}
			next = c.clamp(policedDelivery * 88 / 100)
			if next > c.softCapBPS {
				next = c.softCapBPS
			}
			minPolicedNext := c.clamp(c.targetBPS * 55 / 100)
			if next < minPolicedNext {
				next = minPolicedNext
			}
		} else {
			// Remember the learned link soft-cap to prevent sawtooth probing
			// back into the exact same wall every few seconds.
			learnedCap := c.clamp(anchor * 92 / 100)
			if c.softCapBPS == 0 || learnedCap < c.softCapBPS {
				c.softCapBPS = learnedCap
			} else {
				c.softCapBPS = c.clamp((c.softCapBPS*3 + learnedCap) / 4)
			}

			if severe {
				next = c.clamp(anchor * 70 / 100)
			} else {
				next = c.clamp(anchor * 85 / 100)
			}
		}
		if next < c.targetBPS && (c.lastAdjustAt.IsZero() || now.Sub(c.lastAdjustAt) >= 800*time.Millisecond) {
			c.targetBPS = next
			c.lastAdjustAt = now
			return next, true
		}
		return 0, false
	}

	c.congestedTicks = 0

	// Clean link check: require low queue delay, low loss, low in-flight bytes,
	// holdoff expired, and the encoder actually saturating the current target.
	clean := queueDelay <= rateControlCleanDelay &&
		lossRate < 0.005 &&
		sample.InFlightBytes <= cleanInFlight
	if !clean {
		c.cleanSince = time.Time{}
		return 0, false
	}

	if c.cleanSince.IsZero() {
		c.cleanSince = now
	}
	if now.Before(c.congestedHoldUntil) {
		return 0, false
	}
	// Only probe higher when the encoder is actually producing >=70% of the
	// current target bitrate (prevents silent ramp-up on quiet/low-motion video).
	if sentBPS < c.targetBPS*70/100 {
		return 0, false
	}
	maxBPS := c.maxBPS
	if maxBPS <= 0 {
		maxBPS = rateControlMaxBPS
	}
	if c.targetBPS >= maxBPS {
		return 0, false
	}

	nearSoftCap := c.softCapBPS > 0 && c.targetBPS >= c.softCapBPS*90/100
	interval := rateControlProbeInterval
	if nearSoftCap {
		interval = rateControlDampedInterval
	}
	if !c.lastAdjustAt.IsZero() && now.Sub(c.lastAdjustAt) < interval {
		return 0, false
	}

	var next int64
	if nearSoftCap {
		// Hover gently near the learned link capacity; only expand the soft
		// cap after sustained clean delivery.
		if now.Sub(c.cleanSince) >= 12*time.Second {
			c.softCapBPS = c.clamp(c.softCapBPS * 105 / 100)
			c.cleanSince = now
		}
		next = c.clamp(c.targetBPS * 105 / 100)
		if c.softCapBPS > 0 && next > c.softCapBPS {
			next = c.softCapBPS
		}
	} else {
		next = c.clamp(c.targetBPS * 115 / 100)
		if c.softCapBPS > 0 && next > c.softCapBPS {
			next = c.softCapBPS
		}
	}
	if next <= c.targetBPS {
		return 0, false
	}
	c.targetBPS = next
	c.lastAdjustAt = now
	return next, true
}

func (c *quicRateController) observeBaseRTT(now time.Time, sample quicRateSample) {
	candidate := sample.MinRTT
	if candidate <= 0 || (sample.LatestRTT > 0 && sample.LatestRTT < candidate) {
		candidate = sample.LatestRTT
	}
	if candidate <= 0 {
		candidate = sample.SmoothedRTT
	}
	if candidate <= 0 {
		return
	}
	if candidate < 2*time.Millisecond {
		candidate = 2 * time.Millisecond
	}
	if c.baseRTT == 0 || candidate < c.baseRTT || now.Sub(c.baseRTTSetAt) >= rateControlBaseRTTWindow {
		c.baseRTT = candidate
		c.baseRTTSetAt = now
	}
}
