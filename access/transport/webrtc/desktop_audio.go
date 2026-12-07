package webrtc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	pion "github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"github.com/tphakala/go-opus/opus"
)

// Desktop system audio is transported as one Opus packet per 20 ms RTP
// timestamp. 48 kHz stereo signed 16-bit PCM is the only rate the capture
// helper emits. The neutral PCM contract and diagnostics live in the desktop
// package; this adapter owns the Opus encoder and Pion track.
//
// Opus encoder choice: github.com/tphakala/go-opus. It is a pure-Go,
// cgo-free, bit-exact port of libopus' fixed-point CELT encoder (BSD-3).
// Keeping it in Go means the endpoint binary has no runtime libopus
// dependency and cannot silently fall back to a system codec of a different
// version. It is CELT-only by design, which is appropriate for desktop media
// audio; speech-optimised SILK/hybrid modes are not needed for this track.
const (
	// AudioTrackLabel identifies the desktop system-audio track.
	AudioTrackLabel = "desktop-audio"

	audioQueueDepth    = 6
	audioTargetBitrate = 96_000
	audioMaxPacketSize = 4000
)

// desktopOpusAudioCapability is the exact capability registered on the desktop
// track.
func desktopOpusAudioCapability() pion.RTPCodecCapability {
	return pion.RTPCodecCapability{
		MimeType:  pion.MimeTypeOpus,
		ClockRate: desktop.AudioSampleRate,
		Channels:  desktop.AudioChannels,
	}
}

// desktopAudioPipeline converts fixed 20 ms PCM frames to Opus on its own
// goroutine and writes them to the Pion track. PushPCM only queues, so a
// blocked network writer can never stall the capture helper or the video
// reader.
type desktopAudioPipeline struct {
	encoder *opus.Encoder
	write   func(media.Sample) error
	logger  *slog.Logger

	samples chan []byte
	done    chan struct{}

	closeOnce sync.Once
	disabled  atomic.Bool
	capturing atomic.Bool

	framesCaptured atomic.Uint64
	framesSent     atomic.Uint64
	framesDropped  atomic.Uint64
	encodeErrors   atomic.Uint64
	writeErrors    atomic.Uint64
	bytesSent      atomic.Uint64
	firstCaptureAt atomic.Int64

	lastErrorMu sync.Mutex
	lastError   string
}

func newDesktopAudioPipeline(
	write func(media.Sample) error,
	logger *slog.Logger,
) (*desktopAudioPipeline, error) {
	if write == nil {
		return nil, errors.New("desktop: audio track writer is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	encoder, err := opus.NewEncoder(opus.EncoderConfig{
		SampleRate: desktop.AudioSampleRate,
		Channels:   desktop.AudioChannels,
		Bitrate:    audioTargetBitrate,
		// CBR keeps the 20 ms packet train predictable for the sender pacer
		// and for the receiver's 40-120 ms audio jitter window.
		CBR:        true,
		Complexity: 5,
	})
	if err != nil {
		return nil, fmt.Errorf("desktop: create opus encoder: %w", err)
	}
	pipeline := &desktopAudioPipeline{
		encoder: encoder,
		write:   write,
		logger:  logger,
		samples: make(chan []byte, audioQueueDepth),
		done:    make(chan struct{}),
	}
	logger.Info(
		"desktop audio encoder ready",
		"encoder", "tphakala/go-opus (pure Go CELT)",
		"sample_rate", desktop.AudioSampleRate,
		"channels", desktop.AudioChannels,
		"frame_ms", desktop.AudioFrameDuration.Milliseconds(),
		"bitrate_kbps", audioTargetBitrate/1000,
	)
	go pipeline.run()
	return pipeline, nil
}

// PushPCM queues one 20 ms stereo s16 frame without blocking. If the encoder
// or network is behind, the oldest queued frame is discarded so latency stays
// bounded; the drop is counted and logged with the periodic stats.
func (pipeline *desktopAudioPipeline) PushPCM(pcm []byte) error {
	if pipeline == nil {
		return errors.New("desktop: audio pipeline is not configured")
	}
	if len(pcm) != desktop.AudioFrameBytes {
		return desktop.ErrAudioFrameSize
	}
	if pipeline.disabled.Load() {
		return nil
	}
	now := time.Now().UnixNano()
	pipeline.firstCaptureAt.CompareAndSwap(0, now)
	pipeline.capturing.Store(true)
	pipeline.framesCaptured.Add(1)

	frame := append([]byte(nil), pcm...)
	select {
	case pipeline.samples <- frame:
		return nil
	default:
	}
	// Drop exactly one stale frame, then keep the newest. Never build a
	// backlog: delayed system audio is worse than a 20 ms gap.
	select {
	case <-pipeline.samples:
		pipeline.framesDropped.Add(1)
	default:
	}
	select {
	case pipeline.samples <- frame:
	default:
		pipeline.framesDropped.Add(1)
	}
	return nil
}

func (pipeline *desktopAudioPipeline) run() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-pipeline.done:
			return
		case frame := <-pipeline.samples:
			pipeline.encodeAndWrite(frame)
		case <-ticker.C:
			pipeline.logStats()
		}
	}
}

func (pipeline *desktopAudioPipeline) encodeAndWrite(frame []byte) {
	if pipeline.disabled.Load() {
		return
	}
	pcm := make([]int16, desktop.AudioFrameSamples*desktop.AudioChannels)
	for index := range pcm {
		pcm[index] = int16(binary.LittleEndian.Uint16(frame[index*2:]))
	}
	packet := make([]byte, audioMaxPacketSize)
	encoded, err := pipeline.encoder.Encode(pcm, packet)
	if err != nil {
		pipeline.encodeErrors.Add(1)
		pipeline.setError(fmt.Errorf("opus encode: %w", err))
		pipeline.logger.Warn("desktop audio encode failed", "error", err)
		return
	}
	if encoded <= 0 {
		pipeline.encodeErrors.Add(1)
		pipeline.setError(errors.New("opus encoder returned an empty packet"))
		return
	}
	if err := pipeline.write(media.Sample{
		Data:     packet[:encoded],
		Duration: desktop.AudioFrameDuration,
	}); err != nil {
		pipeline.writeErrors.Add(1)
		pipeline.setError(fmt.Errorf("audio track write: %w", err))
		// A client that did not negotiate audio has no bound sender. Writing
		// every 20 ms would spam the log and waste encoder CPU, so disable the
		// track for this session after the first explicit failure.
		pipeline.disabled.Store(true)
		pipeline.logger.Warn(
			"desktop audio track write failed; audio disabled for this session "+
				"(the client may not accept the Opus track)",
			"error", err,
		)
		return
	}
	pipeline.framesSent.Add(1)
	pipeline.bytesSent.Add(uint64(encoded))
}

func (pipeline *desktopAudioPipeline) logStats() {
	if pipeline == nil || !pipeline.capturing.Load() {
		return
	}
	stats := pipeline.Stats()
	pipeline.logger.Info(
		"desktop audio stats",
		"capture_active", stats.Capturing,
		"frames_captured", stats.FramesCaptured,
		"frames_sent", stats.FramesSent,
		"frames_dropped", stats.FramesDropped,
		"encode_errors", stats.EncodeErrors,
		"write_errors", stats.WriteErrors,
		"bitrate_kbps", stats.BitrateKbps,
		"last_error", stats.LastError,
	)
}

func (pipeline *desktopAudioPipeline) setError(err error) {
	if err == nil {
		return
	}
	pipeline.lastErrorMu.Lock()
	pipeline.lastError = err.Error()
	pipeline.lastErrorMu.Unlock()
}

// Stats returns a non-blocking diagnostic snapshot.
func (pipeline *desktopAudioPipeline) Stats() desktop.HostAudioStats {
	if pipeline == nil {
		return desktop.HostAudioStats{}
	}
	stats := desktop.HostAudioStats{
		Enabled:        !pipeline.disabled.Load(),
		Capturing:      pipeline.capturing.Load(),
		FramesCaptured: pipeline.framesCaptured.Load(),
		FramesSent:     pipeline.framesSent.Load(),
		FramesDropped:  pipeline.framesDropped.Load(),
		EncodeErrors:   pipeline.encodeErrors.Load(),
		WriteErrors:    pipeline.writeErrors.Load(),
		BytesSent:      pipeline.bytesSent.Load(),
	}
	first := pipeline.firstCaptureAt.Load()
	if first > 0 {
		elapsed := time.Since(time.Unix(0, first))
		if elapsed >= time.Second {
			stats.BitrateKbps = int(float64(stats.BytesSent) * 8 / elapsed.Seconds() / 1000)
		}
	}
	pipeline.lastErrorMu.Lock()
	stats.LastError = pipeline.lastError
	pipeline.lastErrorMu.Unlock()
	return stats
}

func (pipeline *desktopAudioPipeline) Close() {
	if pipeline == nil {
		return
	}
	pipeline.closeOnce.Do(func() {
		close(pipeline.done)
	})
}
