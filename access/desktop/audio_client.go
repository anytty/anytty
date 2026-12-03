package desktop

import (
	"encoding/binary"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/tphakala/go-opus/opus"
)

// Client-side audio playout policy. This is deliberately a small, fixed
// real-time buffer, not the video jitter queue: system audio tolerates a 20 ms
// gap far better than 200-400 ms of added delay.
//
// Keep the startup cushion at two packets (40 ms), not three. The video path
// holds only 1-2 encoded frames plus a small presentation queue, so a 60 ms
// audio cushion consistently placed speech slightly behind the remote
// pointer/lip motion. Two packets still cover ordinary Wi-Fi reorder jitter,
// while PLC and the hard bound handle the rest without adding perceptible
// lip-sync error.
const (
	// audioJitterTargetPackets is the startup cushion: 2 * 20 ms = 40 ms.
	audioJitterTargetPackets = 2
	// audioJitterMaxPackets is a hard latency bound (6 * 20 ms = 120 ms).
	// Above this the playout cursor skips forward, trading a tiny gap for
	// bounded mouth-to-ear delay.
	audioJitterMaxPackets = 6
	// audioPacketCapacity is the reorder window. Anything older is discarded.
	audioPacketCapacity = 12
	// audioStartupGrace starts playout even if the sender never reaches the
	// target cushion (for example, a host that only emits occasional audio).
	audioStartupGrace = 180 * time.Millisecond
	// audioGapResyncFrames is the largest run of missing frames that is
	// concealed before jumping to the next received timestamp.
	audioGapResyncFrames = 4
)

// AudioSample is one decoded Opus frame. PCM is interleaved little-endian
// signed 16-bit at SampleRate/Channels. It is only valid during OnAudio.
type AudioSample struct {
	PCM        []byte
	SampleRate int
	Channels   int
}

type audioPacket struct {
	data      []byte
	timestamp uint32
}

// audioReceiver decodes Opus RTP with a bounded 40-120 ms jitter buffer. It
// is single-consumer: RTP pushes and the playout ticker both serialize through
// mu, and only the playout path touches the stateful Opus decoder.
type audioReceiver struct {
	decoder  *opus.Decoder
	onSample func(AudioSample)
	done     <-chan struct{}

	mu                sync.Mutex
	packets           map[uint32]audioPacket
	started           bool
	nextTimestamp     uint32
	highestTimestamp  uint32
	haveHighest       bool
	firstPacketAt     time.Time
	lastPlayout       time.Time
	lastActivity      time.Time
	consecutiveMisses int

	packetsReceived  atomic.Uint64
	packetsLost      atomic.Uint64
	packetsLate      atomic.Uint64
	packetsDropped   atomic.Uint64
	framesDecoded    atomic.Uint64
	plcFrames        atomic.Uint64
	decodeErrors     atomic.Uint64
	bytesReceived    atomic.Uint64
	jitterDepth      atomic.Int64
	bitrateBps       atomic.Uint64
	lastUnderrunLog  atomic.Int64
	playoutStartLogs atomic.Int64

	bitrateMu          sync.Mutex
	bitrateWindowStart time.Time
	bitrateWindowBytes uint64

	lastErrorMu sync.Mutex
	lastError   string
}

func newAudioReceiver(onSample func(AudioSample), done <-chan struct{}) (*audioReceiver, error) {
	decoder, err := opus.NewDecoder(AudioSampleRate, AudioChannels)
	if err != nil {
		return nil, fmt.Errorf("desktop: create opus decoder: %w", err)
	}
	return &audioReceiver{
		decoder:  decoder,
		onSample: onSample,
		done:     done,
		packets:  make(map[uint32]audioPacket, audioPacketCapacity),
	}, nil
}

// readAudio depacketizes Opus RTP and drives real-time playout. Opus packets
// are small enough that the host sends exactly one 20 ms frame per RTP packet;
// the receiver still handles reordering, duplicates, loss and timestamp wrap.
func (c *Client) readAudio(track *webrtc.TrackRemote) {
	if !strings.EqualFold(track.Codec().MimeType, webrtc.MimeTypeOpus) {
		message := fmt.Sprintf(
			"desktop audio codec %q is not Opus; audio playback is unavailable",
			track.Codec().MimeType,
		)
		log.Printf("anytty desktop client %s", message)
		return
	}
	receiver, err := newAudioReceiver(c.onAudio, c.done)
	if err != nil {
		log.Printf("anytty desktop client audio decoder failed: %v", err)
		return
	}
	c.audioReceiver.Store(receiver)
	go receiver.runPlayout()

	for {
		packet, _, err := track.ReadRTP()
		if err != nil {
			select {
			case <-c.done:
			default:
				log.Printf("anytty desktop client audio reader stopped: %v", err)
			}
			return
		}
		receiver.push(packet, time.Now())
	}
}

func (r *audioReceiver) push(packet *rtp.Packet, now time.Time) {
	if packet == nil || len(packet.Payload) == 0 {
		return
	}
	select {
	case <-r.done:
		return
	default:
	}

	r.packetsReceived.Add(1)
	r.bytesReceived.Add(uint64(len(packet.Payload)))
	r.updateBitrate(len(packet.Payload), now)

	timestamp := packet.Timestamp
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.haveHighest {
		r.haveHighest = true
		r.highestTimestamp = timestamp
		r.firstPacketAt = now
	} else if int32(timestamp-r.highestTimestamp) > 0 {
		r.highestTimestamp = timestamp
	}

	if r.started {
		difference := int32(timestamp - r.nextTimestamp)
		if difference < 0 {
			r.packetsLate.Add(1)
			return
		}
		// Reject timestamps beyond the reorder window; they are either a
		// second stream or a gross clock discontinuity.
		if difference > int32(audioPacketCapacity*AudioFrameSamples) {
			r.packetsDropped.Add(1)
			r.setError(fmt.Errorf(
				"audio RTP timestamp jumped by %d samples", difference,
			))
			return
		}
	}
	if _, ok := r.packets[timestamp]; ok {
		return
	}
	r.packets[timestamp] = audioPacket{
		data:      append([]byte(nil), packet.Payload...),
		timestamp: timestamp,
	}
	r.lastActivity = now
	if len(r.packets) > audioPacketCapacity {
		r.dropOldestLocked()
	}
	if !r.started {
		ready := len(r.packets) >= audioJitterTargetPackets
		if !ready && !r.firstPacketAt.IsZero() {
			ready = now.Sub(r.firstPacketAt) >= audioStartupGrace
		}
		if ready {
			r.startLocked(now)
		}
	}
	r.jitterDepth.Store(int64(len(r.packets)))
}

func (r *audioReceiver) startLocked(now time.Time) {
	if len(r.packets) == 0 {
		return
	}
	// Start with two buffered frames (40 ms) so a short network burst does not
	// immediately underrun, while staying close to the video playout latency.
	leadFrames := audioJitterTargetPackets - 1
	if len(r.packets) < audioJitterTargetPackets {
		leadFrames = len(r.packets) - 1
	}
	next := r.highestTimestamp - uint32(leadFrames*AudioFrameSamples)
	for timestamp := range r.packets {
		if int32(timestamp-next) < 0 {
			delete(r.packets, timestamp)
			r.packetsDropped.Add(1)
		}
	}
	r.started = true
	r.nextTimestamp = next
	r.lastPlayout = now
	r.consecutiveMisses = 0
	r.jitterDepth.Store(int64(len(r.packets)))
	if r.playoutStartLogs.Add(1) <= 3 {
		log.Printf(
			"anytty desktop client audio playout started target=%dms depth=%d",
			audioJitterTargetPackets*20,
			len(r.packets),
		)
	}
}

func (r *audioReceiver) runPlayout() {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-r.done:
			return
		case now := <-ticker.C:
			r.playDue(now)
		}
	}
}

// playDue is separated from the ticker so deterministic unit tests can drive
// playout with an explicit clock.
func (r *audioReceiver) playDue(now time.Time) {
	var payload []byte
	var conceal bool

	r.mu.Lock()
	if !r.started {
		r.mu.Unlock()
		return
	}
	if now.Sub(r.lastPlayout) < AudioFrameDuration {
		r.mu.Unlock()
		return
	}
	// Advance the clock by exactly one frame, not by the actual ticker delay.
	// Resetting to `now` on every 5 ms ticker wake-up made a 21-25 ms wake-up
	// permanently slower than the 20 ms RTP clock; the cushion then grew until
	// the hard bound trimmed ~100 ms every second. Catch-up keeps the average
	// rate locked to 50 packets/s. After a long scheduler pause, resync to now
	// instead of decoding a burst of stale frames.
	r.lastPlayout = r.lastPlayout.Add(AudioFrameDuration)
	if now.Sub(r.lastPlayout) > 2*AudioFrameDuration {
		r.lastPlayout = now
	}

	// Hard latency bound: if a burst pushed the cushion above 120 ms, skip
	// forward to the normal 40 ms target instead of playing stale audio.
	if len(r.packets) > audioJitterMaxPackets {
		next := r.highestTimestamp - uint32((audioJitterTargetPackets-1)*AudioFrameSamples)
		skipped := 0
		for timestamp := range r.packets {
			if int32(timestamp-next) < 0 {
				delete(r.packets, timestamp)
				skipped++
			}
		}
		if skipped > 0 {
			r.packetsDropped.Add(uint64(skipped))
			r.nextTimestamp = next
			r.consecutiveMisses = 0
			log.Printf(
				"anytty desktop client audio jitter trim skipped=%d depth=%d",
				skipped,
				len(r.packets),
			)
		}
	}

	if packet, ok := r.packets[r.nextTimestamp]; ok {
		delete(r.packets, r.nextTimestamp)
		r.nextTimestamp += AudioFrameSamples
		r.consecutiveMisses = 0
		payload = packet.data
	} else {
		// Nothing buffered at all means a real underrun: stop the playout
		// clock and wait for the sender to rebuild the cushion. Emitting
		// endless concealment noise into a silent host is worse than a gap.
		future, hasFuture := r.nextFutureLocked()
		if !hasFuture {
			r.started = false
			r.firstPacketAt = time.Time{}
			r.jitterDepth.Store(0)
			r.mu.Unlock()
			if now.UnixNano()-r.lastUnderrunLog.Load() >= int64(2*time.Second) {
				r.lastUnderrunLog.Store(now.UnixNano())
				log.Printf("anytty desktop client audio underrun; waiting for packets")
			}
			return
		}
		if int32(future-r.nextTimestamp) > int32(audioGapResyncFrames*AudioFrameSamples) {
			// The gap is too large to conceal; jump to the next real packet.
			r.nextTimestamp = future
			r.consecutiveMisses = 0
			r.mu.Unlock()
			return
		}
		r.nextTimestamp += AudioFrameSamples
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
	pcm, ok := r.decodeFrame(payload)
	if !ok {
		return
	}
	if r.onSample != nil {
		select {
		case <-r.done:
			return
		default:
			r.onSample(AudioSample{
				PCM:        pcm,
				SampleRate: AudioSampleRate,
				Channels:   AudioChannels,
			})
		}
	}
}

func (r *audioReceiver) nextFutureLocked() (uint32, bool) {
	var earliest uint32
	found := false
	for timestamp := range r.packets {
		if int32(timestamp-r.nextTimestamp) <= 0 {
			continue
		}
		if !found || int32(timestamp-earliest) < 0 {
			earliest = timestamp
			found = true
		}
	}
	return earliest, found
}

func (r *audioReceiver) decodeFrame(payload []byte) ([]byte, bool) {
	pcm := make([]int16, AudioFrameSamples*AudioChannels)
	samples, err := r.decoder.Decode(payload, pcm)
	if err != nil {
		r.decodeErrors.Add(1)
		r.setError(fmt.Errorf("opus decode: %w", err))
		if r.decodeErrors.Load()%20 == 1 {
			log.Printf("anytty desktop client opus decode failed: %v", err)
		}
		return nil, false
	}
	if samples <= 0 {
		r.decodeErrors.Add(1)
		return nil, false
	}
	if payload != nil {
		r.framesDecoded.Add(1)
	}
	out := make([]byte, samples*AudioChannels*2)
	for index := 0; index < samples*AudioChannels; index++ {
		binary.LittleEndian.PutUint16(out[index*2:], uint16(pcm[index]))
	}
	return out, true
}

func (r *audioReceiver) dropOldestLocked() {
	var oldest uint32
	found := false
	for timestamp := range r.packets {
		if !found || int32(timestamp-oldest) < 0 {
			oldest = timestamp
			found = true
		}
	}
	if found {
		delete(r.packets, oldest)
		r.packetsDropped.Add(1)
	}
}

func (r *audioReceiver) updateBitrate(bytes int, now time.Time) {
	r.bitrateMu.Lock()
	defer r.bitrateMu.Unlock()
	if r.bitrateWindowStart.IsZero() {
		r.bitrateWindowStart = now
	}
	r.bitrateWindowBytes += uint64(bytes)
	elapsed := now.Sub(r.bitrateWindowStart)
	if elapsed < time.Second {
		return
	}
	r.bitrateBps.Store(uint64(float64(r.bitrateWindowBytes) * 8 / elapsed.Seconds()))
	r.bitrateWindowBytes = 0
	r.bitrateWindowStart = now
}

func (r *audioReceiver) setError(err error) {
	if err == nil {
		return
	}
	r.lastErrorMu.Lock()
	r.lastError = err.Error()
	r.lastErrorMu.Unlock()
}

func (r *audioReceiver) applyMetrics(metrics *ClientMetrics) {
	if r == nil || metrics == nil {
		return
	}
	metrics.AudioPackets = r.packetsReceived.Load()
	metrics.AudioPacketsLost = r.packetsLost.Load()
	metrics.AudioPacketsLate = r.packetsLate.Load()
	metrics.AudioPacketsDropped = r.packetsDropped.Load()
	metrics.AudioFramesDecoded = r.framesDecoded.Load()
	metrics.AudioPLCFrames = r.plcFrames.Load()
	metrics.AudioDecodeErrors = r.decodeErrors.Load()
	metrics.AudioBytes = r.bytesReceived.Load()
	metrics.AudioBitrateKbps = int(r.bitrateBps.Load() / 1000)
	r.mu.Lock()
	depth := len(r.packets)
	r.mu.Unlock()
	metrics.AudioJitterDepth = depth
	metrics.AudioJitterMs = depth * int(AudioFrameDuration/time.Millisecond)
	r.lastErrorMu.Lock()
	metrics.AudioError = r.lastError
	r.lastErrorMu.Unlock()
}
