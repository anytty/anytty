package enginehost

import (
	"encoding/binary"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/tphakala/go-opus/opus"
)

const (
	desktopAudioJitterTargetPackets = 2
	desktopAudioJitterMaxPackets    = 6
	desktopAudioPacketCapacity      = 12
	desktopAudioStartupGrace        = 120 * time.Millisecond
	desktopAudioGapResyncFrames     = 4
)

// desktopOpusReceiver decodes Opus MediaTrackAudio frames arriving over QUIC
// datagrams or MediaSession streams with a bounded 40-120 ms sequence-ordered
// jitter buffer and Opus PLC concealment on packet loss.
type desktopOpusReceiver struct {
	decoder *opus.Decoder
	onPCM   func([]byte)
	done    <-chan struct{}

	mu                sync.Mutex
	packets           map[uint64][]byte
	started           bool
	nextSeq           uint64
	highestSeq        uint64
	haveHighest       bool
	syntheticSeq      uint64
	firstPacketAt     time.Time
	lastPlayout       time.Time
	consecutiveMisses int

	trackReceived   atomic.Bool
	packetsReceived atomic.Uint64
	packetsLost     atomic.Uint64
	packetsLate     atomic.Uint64
	packetsDropped  atomic.Uint64
	framesDecoded   atomic.Uint64
	plcFrames       atomic.Uint64
	decodeErrors    atomic.Uint64
	bytesReceived   atomic.Uint64
	jitterDepth     atomic.Int64
	bitrateBps      atomic.Uint64

	bitrateMu          sync.Mutex
	bitrateWindowStart time.Time
	bitrateWindowBytes uint64

	lastErrorMu sync.Mutex
	lastError   string
}

func newDesktopOpusReceiver(onPCM func([]byte), done <-chan struct{}) (*desktopOpusReceiver, error) {
	decoder, err := opus.NewDecoder(desktop.AudioSampleRate, desktop.AudioChannels)
	if err != nil {
		return nil, fmt.Errorf("desktop: create opus decoder: %w", err)
	}
	rx := &desktopOpusReceiver{
		decoder: decoder,
		onPCM:   onPCM,
		done:    done,
		packets: make(map[uint64][]byte, desktopAudioPacketCapacity),
	}
	go rx.runPlayout()
	return rx, nil
}

// Push enqueues one received Opus packet for ordered 20 ms playout.
func (r *desktopOpusReceiver) Push(seq uint64, payload []byte) {
	if r == nil || len(payload) == 0 {
		return
	}
	select {
	case <-r.done:
		return
	default:
	}

	now := time.Now()
	r.trackReceived.Store(true)
	r.packetsReceived.Add(1)
	r.bytesReceived.Add(uint64(len(payload)))
	r.updateBitrate(len(payload), now)

	r.mu.Lock()
	defer r.mu.Unlock()

	if seq == 0 {
		r.syntheticSeq++
		seq = r.syntheticSeq
	}

	if !r.haveHighest {
		r.haveHighest = true
		r.highestSeq = seq
		r.firstPacketAt = now
	} else if seq > r.highestSeq {
		r.highestSeq = seq
	}

	if r.started {
		if seq < r.nextSeq {
			// If sequence wrapped/restarted far behind (e.g. QUIC media upgrade
			// or new capture), resync cleanly instead of dropping forever.
			if r.nextSeq-seq > desktopAudioPacketCapacity {
				clear(r.packets)
				r.started = false
				r.haveHighest = true
				r.highestSeq = seq
				r.firstPacketAt = now
			} else {
				r.packetsLate.Add(1)
				return
			}
		} else if seq-r.nextSeq > desktopAudioPacketCapacity {
			// Large forward jump: resync playout cursor to the fresh sequence.
			clear(r.packets)
			r.started = false
			r.highestSeq = seq
			r.firstPacketAt = now
		}
	}

	if _, dup := r.packets[seq]; dup {
		return
	}
	r.packets[seq] = append([]byte(nil), payload...)

	if !r.started && len(r.packets) >= desktopAudioJitterTargetPackets {
		r.startPlayoutLocked(now)
	}
	r.jitterDepth.Store(int64(len(r.packets)))
}

func (r *desktopOpusReceiver) startPlayoutLocked(now time.Time) {
	var earliest uint64
	first := true
	for seq := range r.packets {
		if first || seq < earliest {
			earliest = seq
			first = false
		}
	}
	if first {
		return
	}
	r.started = true
	r.nextSeq = earliest
	r.lastPlayout = now.Add(-desktop.AudioFrameDuration)
	r.consecutiveMisses = 0
}

func (r *desktopOpusReceiver) runPlayout() {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	pcmInt16 := make([]int16, desktop.AudioFrameSamples*desktop.AudioChannels)
	for {
		select {
		case <-r.done:
			return
		case now := <-ticker.C:
			r.tick(now, pcmInt16)
		}
	}
}

func (r *desktopOpusReceiver) tick(now time.Time, pcmInt16 []int16) {
	var payload []byte
	var conceal bool

	r.mu.Lock()
	if !r.started {
		if len(r.packets) > 0 && !r.firstPacketAt.IsZero() && now.Sub(r.firstPacketAt) >= desktopAudioStartupGrace {
			r.startPlayoutLocked(now)
		} else {
			r.mu.Unlock()
			return
		}
	}
	if now.Sub(r.lastPlayout) < desktop.AudioFrameDuration {
		r.mu.Unlock()
		return
	}
	r.lastPlayout = r.lastPlayout.Add(desktop.AudioFrameDuration)
	if now.Sub(r.lastPlayout) > 2*desktop.AudioFrameDuration {
		r.lastPlayout = now
	}

	// Hard latency bound: skip forward to the 40 ms target cushion if a Wi-Fi
	// burst queued more than 120 ms of packets.
	if len(r.packets) > desktopAudioJitterMaxPackets && r.highestSeq >= desktopAudioJitterTargetPackets-1 {
		target := r.highestSeq - (desktopAudioJitterTargetPackets - 1)
		skipped := 0
		for seq := range r.packets {
			if seq < target {
				delete(r.packets, seq)
				skipped++
			}
		}
		if skipped > 0 {
			r.packetsDropped.Add(uint64(skipped))
			r.nextSeq = target
			r.consecutiveMisses = 0
		}
	}

	if pkt, ok := r.packets[r.nextSeq]; ok {
		delete(r.packets, r.nextSeq)
		r.nextSeq++
		r.consecutiveMisses = 0
		payload = pkt
	} else {
		future, hasFuture := r.nextFutureLocked()
		if !hasFuture {
			r.started = false
			r.firstPacketAt = time.Time{}
			r.jitterDepth.Store(0)
			r.mu.Unlock()
			return
		}
		if future-r.nextSeq > desktopAudioGapResyncFrames {
			r.nextSeq = future
			r.consecutiveMisses = 0
			r.mu.Unlock()
			return
		}
		r.nextSeq++
		r.consecutiveMisses++
		r.packetsLost.Add(1)
		r.plcFrames.Add(1)
		conceal = true
	}
	r.jitterDepth.Store(int64(len(r.packets)))
	r.mu.Unlock()

	if conceal {
		payload = nil
	}
	pcmBytes, ok := r.decodeFrame(payload, pcmInt16)
	if !ok {
		return
	}
	if r.onPCM != nil {
		select {
		case <-r.done:
			return
		default:
			r.onPCM(pcmBytes)
		}
	}
}

func (r *desktopOpusReceiver) nextFutureLocked() (uint64, bool) {
	var earliest uint64
	found := false
	for seq := range r.packets {
		if seq <= r.nextSeq {
			continue
		}
		if !found || seq < earliest {
			earliest = seq
			found = true
		}
	}
	return earliest, found
}

func (r *desktopOpusReceiver) decodeFrame(payload []byte, pcmInt16 []int16) ([]byte, bool) {
	samples, err := r.decoder.Decode(payload, pcmInt16)
	if err != nil {
		r.decodeErrors.Add(1)
		r.setError(fmt.Errorf("opus decode: %w", err))
		if r.decodeErrors.Load()%20 == 1 {
			log.Printf("anytty desktop opus decode failed: %v", err)
		}
		return nil, false
	}
	if samples <= 0 {
		r.decodeErrors.Add(1)
		return nil, false
	}
	count := samples * desktop.AudioChannels
	if count > len(pcmInt16) {
		count = len(pcmInt16)
	}
	out := make([]byte, count*2)
	for i := 0; i < count; i++ {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(pcmInt16[i]))
	}
	r.framesDecoded.Add(1)
	return out, true
}

func (r *desktopOpusReceiver) updateBitrate(packetBytes int, now time.Time) {
	r.bitrateMu.Lock()
	defer r.bitrateMu.Unlock()
	if r.bitrateWindowStart.IsZero() {
		r.bitrateWindowStart = now
	}
	r.bitrateWindowBytes += uint64(packetBytes)
	elapsed := now.Sub(r.bitrateWindowStart)
	if elapsed >= time.Second {
		bps := uint64(float64(r.bitrateWindowBytes*8) / elapsed.Seconds())
		r.bitrateBps.Store(bps)
		r.bitrateWindowStart = now
		r.bitrateWindowBytes = 0
	}
}

func (r *desktopOpusReceiver) setError(err error) {
	if err == nil {
		return
	}
	r.lastErrorMu.Lock()
	r.lastError = err.Error()
	r.lastErrorMu.Unlock()
}

func (r *desktopOpusReceiver) FillMetrics(metrics *desktop.ClientMetrics) {
	if r == nil || metrics == nil {
		return
	}
	depth := int(r.jitterDepth.Load())
	metrics.AudioTrackReceived = r.trackReceived.Load()
	metrics.AudioPackets = r.packetsReceived.Load()
	metrics.AudioPacketsLost = r.packetsLost.Load()
	metrics.AudioPacketsLate = r.packetsLate.Load()
	metrics.AudioPacketsDropped = r.packetsDropped.Load()
	metrics.AudioFramesDecoded = r.framesDecoded.Load()
	metrics.AudioPLCFrames = r.plcFrames.Load()
	metrics.AudioDecodeErrors = r.decodeErrors.Load()
	metrics.AudioJitterDepth = depth
	metrics.AudioJitterMs = depth * int(desktop.AudioFrameDuration.Milliseconds())
	metrics.AudioBytes = r.bytesReceived.Load()
	metrics.AudioBitrateKbps = int(r.bitrateBps.Load() / 1000)
	r.lastErrorMu.Lock()
	metrics.AudioError = r.lastError
	r.lastErrorMu.Unlock()
}
