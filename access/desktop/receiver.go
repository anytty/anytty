package desktop

import (
	"sync"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/pion/webrtc/v4/pkg/media/samplebuilder"

	transportwebrtc "github.com/anytty/anytty/access/transport/webrtc"
)

// videoReceiverConfig contains the tunable recovery policy and callbacks for
// one desktop video track. The receiver is deliberately independent of Pion's
// TrackRemote so the same depacketize/NACK/FEC/flush path can be driven by a
// deterministic packet-loss harness.
type videoReceiverConfig struct {
	mimeType   string
	clockRate  uint32
	maxPackets uint16

	// FlushAfter bounds how long an incomplete sample may wedge the
	// samplebuilder. It must stay below the accepted end-to-end latency budget.
	FlushAfter time.Duration
	// KeyframeFlushAfter gives a large IDR enough time to drain through the
	// pacer before the receiver flushes it. Flushing an incomplete keyframe
	// cannot display anything anyway; it only creates another IDR request.
	KeyframeFlushAfter time.Duration
	// NACKRetryAfter re-sends a NACK for a still-missing short burst.
	NACKRetryAfter   time.Duration
	MaxNACKRetries   int
	KeyframeCooldown time.Duration
	SourceGapAfter   time.Duration
	TickInterval     time.Duration

	Now func() time.Time

	OnSample          func(media.Sample)
	OnNACK            func(start, count uint16)
	OnKeyframeRequest func()
	OnGap             func(missing int)
	OnFECPacket       func()
	OnFECRecovered    func()
	OnNACKRecovered   func()
	OnFlush           func(stalled time.Duration, buffered int)
}

type receivedFECGroup struct {
	base    uint16
	lengths []uint16
	parity  []byte
}

// videoReceiver is the production depacketizer/recovery path. Push is called
// for each RTP packet; Tick is called from a timer even when no packets arrive,
// which is essential for source gaps: the previous implementation only checked
// the stall timer when another packet happened to arrive.
type videoReceiver struct {
	mu  sync.Mutex
	cfg videoReceiverConfig

	depacketizer rtp.Depacketizer
	builder      *samplebuilder.SampleBuilder

	lastSequence    uint16
	haveSequence    bool
	missingSeqs     map[uint16]struct{}
	recentRaw       map[uint16][]byte
	recentOrder     []uint16
	fecGroups       map[uint16]receivedFECGroup
	fecOrder        []uint16
	lastKeyframe    time.Time
	lastSample      time.Time
	lastNACK        time.Time
	nackRetries     int
	nackStart       uint16
	nackCount       uint16
	keyframeGap     bool
	lastWasKeyframe bool
	packetsWaiting  int

	hasSample                bool
	startupKeyframeRequested bool
	currentTimestamp         uint32
	currentFrameKeyframe     bool
}

func newVideoReceiver(cfg videoReceiverConfig) *videoReceiver {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.FlushAfter <= 0 {
		cfg.FlushAfter = 100 * time.Millisecond
	}
	if cfg.KeyframeFlushAfter <= 0 {
		cfg.KeyframeFlushAfter = 600 * time.Millisecond
	}
	if cfg.NACKRetryAfter <= 0 {
		cfg.NACKRetryAfter = 60 * time.Millisecond
	}
	if cfg.MaxNACKRetries <= 0 {
		cfg.MaxNACKRetries = 2
	}
	if cfg.KeyframeCooldown <= 0 {
		cfg.KeyframeCooldown = 500 * time.Millisecond
	}
	if cfg.SourceGapAfter <= 0 {
		cfg.SourceGapAfter = 100 * time.Millisecond
	}
	if cfg.TickInterval <= 0 {
		cfg.TickInterval = 10 * time.Millisecond
	}
	if cfg.clockRate == 0 {
		cfg.clockRate = 90000
	}
	if cfg.maxPackets == 0 {
		cfg.maxPackets = 1024
		if NormalizeVideoCodec(cfg.mimeType) == VideoCodecH265 {
			cfg.maxPackets = 4096
		}
	}
	var depacketizer rtp.Depacketizer
	if NormalizeVideoCodec(cfg.mimeType) == VideoCodecH265 {
		depacketizer = &codecs.H265Depacketizer{}
	} else {
		depacketizer = &codecs.H264Packet{}
	}
	receiver := &videoReceiver{
		cfg:          cfg,
		depacketizer: depacketizer,
		builder: samplebuilder.New(
			cfg.maxPackets,
			depacketizer,
			cfg.clockRate,
		),
		missingSeqs: make(map[uint16]struct{}),
		recentRaw:   make(map[uint16][]byte),
		fecGroups:   make(map[uint16]receivedFECGroup),
		lastSample:  cfg.Now(),
	}
	return receiver
}

func (r *videoReceiver) now() time.Time { return r.cfg.Now() }

// Push processes one RTP packet and emits any completed samples. Repair
// packets are consumed before gap detection because they use their own
// sequence space.
func (r *videoReceiver) Push(packet *rtp.Packet) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()

	if base, lengths, parity, repair := transportwebrtc.ParseFECPayload(packet.Payload); repair {
		if r.cfg.OnFECPacket != nil {
			r.cfg.OnFECPacket()
		}
		group := receivedFECGroup{
			base:    base,
			lengths: append([]uint16(nil), lengths...),
			parity:  append([]byte(nil), parity...),
		}
		r.fecGroups[base] = group
		r.fecOrder = append(r.fecOrder, base)
		for len(r.fecOrder) > 256 {
			oldest := r.fecOrder[0]
			r.fecOrder = r.fecOrder[1:]
			delete(r.fecGroups, oldest)
		}
		if raw, ok := transportwebrtc.RecoverFECPacket(base, lengths, parity, r.recentRaw); ok {
			r.pushRecovered(raw, true)
		}
		return
	}
	if originalSequence, repairPayload, repair := transportwebrtc.ParseNACKRepairPayload(packet.Payload); repair {
		if _, alreadyPresent := r.recentRaw[originalSequence]; !alreadyPresent {
			repaired := &rtp.Packet{
				Header:  packet.Header,
				Payload: append([]byte(nil), repairPayload...),
			}
			repaired.Header.SequenceNumber = originalSequence
			if raw, err := repaired.Marshal(); err == nil {
				r.pushRecovered(raw, false)
			}
		}
		return
	}
	if raw, err := (&rtp.Packet{Header: packet.Header, Payload: packet.Payload}).Marshal(); err == nil {
		r.cacheRaw(packet.SequenceNumber, raw)
	}
	r.handleMedia(packet, now)
}

func (r *videoReceiver) handleMedia(packet *rtp.Packet, now time.Time) {
	currentKeyframe := isKeyframePayload(packet.Payload, r.cfg.mimeType)
	if packet.Timestamp != r.currentTimestamp {
		r.currentTimestamp = packet.Timestamp
		r.currentFrameKeyframe = currentKeyframe
	} else if currentKeyframe {
		r.currentFrameKeyframe = true
	}
	delta := int16(packet.SequenceNumber - r.lastSequence)
	if r.haveSequence && delta > 0 {
		if missing := int(delta - 1); missing > 0 {
			if r.cfg.OnGap != nil {
				r.cfg.OnGap(missing)
			}
			for offset := 1; offset <= missing && offset <= 1024; offset++ {
				r.missingSeqs[r.lastSequence+uint16(offset)] = struct{}{}
			}
			if len(r.missingSeqs) > 4096 {
				clear(r.missingSeqs)
			}
			for offset := 1; offset <= missing && offset <= 256; offset++ {
				r.tryFECRecover(r.lastSequence + uint16(offset))
			}
			r.keyframeGap = r.lastWasKeyframe || currentKeyframe
			if missing <= 64 {
				r.sendNACK(r.lastSequence+1, uint16(missing), now)
			} else {
				r.requestKeyframe(now)
			}
		}
		if _, repaired := r.missingSeqs[packet.SequenceNumber]; repaired {
			delete(r.missingSeqs, packet.SequenceNumber)
		}
		r.lastSequence = packet.SequenceNumber
	} else if r.haveSequence && delta == 0 {
		// A duplicate media packet is harmless for samplebuilder.
	} else if r.haveSequence && delta < 0 {
		if _, repaired := r.missingSeqs[packet.SequenceNumber]; repaired {
			delete(r.missingSeqs, packet.SequenceNumber)
		}
	}
	if !r.haveSequence {
		r.lastSequence = packet.SequenceNumber
		r.haveSequence = true
	}
	r.lastWasKeyframe = currentKeyframe
	r.builder.Push(packet)
	r.packetsWaiting++
	r.popSamples(now)
}

func (r *videoReceiver) pushRecovered(raw []byte, fec bool) {
	var recovered rtp.Packet
	if err := recovered.Unmarshal(raw); err != nil {
		return
	}
	sequence := recovered.SequenceNumber
	r.cacheRaw(sequence, append([]byte(nil), raw...))
	delete(r.missingSeqs, sequence)
	r.builder.Push(&recovered)
	r.packetsWaiting++
	if fec {
		if r.cfg.OnFECRecovered != nil {
			r.cfg.OnFECRecovered()
		}
	} else {
		if r.cfg.OnNACKRecovered != nil {
			r.cfg.OnNACKRecovered()
		}
	}
	r.popSamples(r.now())
}

func (r *videoReceiver) tryFECRecover(sequence uint16) bool {
	for _, group := range r.fecGroups {
		if sequence < group.base || sequence >= group.base+uint16(len(group.lengths)) {
			continue
		}
		if raw, ok := transportwebrtc.RecoverFECPacket(
			group.base, group.lengths, group.parity, r.recentRaw,
		); ok {
			r.pushRecovered(raw, true)
			return true
		}
	}
	return false
}

func (r *videoReceiver) cacheRaw(sequence uint16, raw []byte) {
	if _, exists := r.recentRaw[sequence]; !exists {
		r.recentOrder = append(r.recentOrder, sequence)
	}
	r.recentRaw[sequence] = raw
	for len(r.recentOrder) > 2048 {
		oldest := r.recentOrder[0]
		r.recentOrder = r.recentOrder[1:]
		delete(r.recentRaw, oldest)
	}
}

func (r *videoReceiver) popSamples(now time.Time) {
	for {
		sample := r.builder.Pop()
		if sample == nil {
			return
		}
		r.lastSample = now
		r.packetsWaiting = 0
		r.nackRetries = 0
		r.nackCount = 0
		r.keyframeGap = false
		r.hasSample = true
		r.currentFrameKeyframe = false
		clear(r.missingSeqs)
		if r.cfg.OnSample != nil {
			r.cfg.OnSample(*sample)
		}
	}
}

func (r *videoReceiver) sendNACK(start, count uint16, now time.Time) {
	if count == 0 || count > 64 {
		return
	}
	r.lastNACK = now
	r.nackStart = start
	r.nackCount = count
	if r.cfg.OnNACK != nil {
		r.cfg.OnNACK(start, count)
	}
}

func (r *videoReceiver) requestKeyframe(now time.Time) {
	if now.Sub(r.lastKeyframe) < r.cfg.KeyframeCooldown {
		return
	}
	r.lastKeyframe = now
	if r.cfg.OnKeyframeRequest != nil {
		r.cfg.OnKeyframeRequest()
	}
}

// Tick is the source-gap and recovery timer. It must run even while the RTP
// reader is blocked, otherwise an 80-125 ms source gap can silently age the
// last-sample timer until the next packet arrives.
func (r *videoReceiver) Tick(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.packetsWaiting == 0 {
		// A source gap after a sample has already rendered is not a decoder
		// reference loss: the last frame is still valid. Requesting an IDR here
		// made an idle/static screen ask for a huge keyframe every second.
		// Only initial startup gets one bounded request so the first frame does
		// not wait for a natural scene cut.
		if !r.hasSample && !r.startupKeyframeRequested &&
			now.Sub(r.lastSample) >= r.cfg.SourceGapAfter {
			r.startupKeyframeRequested = true
			r.requestKeyframe(now)
		}
		return
	}
	stalled := now.Sub(r.lastSample)
	flushAfter := r.cfg.FlushAfter
	if r.currentFrameKeyframe {
		flushAfter = r.cfg.KeyframeFlushAfter
	}
	if stalled >= flushAfter {
		buffered := r.packetsWaiting
		r.builder.Flush()
		r.popSamples(now)
		r.packetsWaiting = 0
		r.nackRetries = 0
		r.nackCount = 0
		r.keyframeGap = false
		if r.cfg.OnFlush != nil {
			r.cfg.OnFlush(stalled, buffered)
		}
		r.requestKeyframe(now)
		return
	}
	if r.keyframeGap && now.Sub(r.lastNACK) >= r.cfg.NACKRetryAfter {
		r.requestKeyframe(now)
	}
	if r.nackCount > 0 && r.nackRetries < r.cfg.MaxNACKRetries &&
		now.Sub(r.lastNACK) >= r.cfg.NACKRetryAfter {
		remaining := uint16(0)
		for offset := uint16(0); offset < r.nackCount; offset++ {
			if _, missing := r.missingSeqs[r.nackStart+offset]; missing {
				remaining++
			}
		}
		if remaining > 0 {
			r.nackRetries++
			r.lastNACK = now
			if r.cfg.OnNACK != nil {
				r.cfg.OnNACK(r.nackStart, r.nackCount)
			}
		}
	}
}

func isKeyframePayload(payload []byte, mimeType string) bool {
	if len(payload) == 0 {
		return false
	}
	if NormalizeVideoCodec(mimeType) == VideoCodecH265 {
		nalType := (payload[0] >> 1) & 0x3f
		if nalType == 49 && len(payload) > 2 {
			nalType = payload[2] & 0x3f
		}
		return nalType >= 16 && nalType <= 21
	}
	nalType := payload[0] & 0x1f
	if nalType == 28 && len(payload) > 1 {
		nalType = payload[1] & 0x1f
	}
	return nalType == 5
}

// RunTicker invokes Tick until done closes. The caller owns sample delivery via
// OnSample.
func (r *videoReceiver) RunTicker(done <-chan struct{}) {
	ticker := time.NewTicker(r.cfg.TickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case now := <-ticker.C:
			r.Tick(now)
		}
	}
}
