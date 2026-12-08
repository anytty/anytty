package endpointhost

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	"github.com/tphakala/go-opus/opus"
)

const (
	sinkAudioQueueDepth    = 6
	sinkAudioTargetBitrate = 96_000
	sinkAudioMaxPacketSize = 1024
)

// sinkAudioEncoder encodes 20 ms 48 kHz stereo signed-16 PCM frames to Opus on
// a dedicated goroutine and forwards them through a neutral desktop.MediaSink
// as MediaTrackAudio frames. Over QUIC (~240 bytes per 20 ms), frames travel
// directly as QUIC datagrams with zero head-of-line blocking against video.
type sinkAudioEncoder struct {
	ctx     context.Context
	sink    desktop.MediaSink
	encoder *opus.Encoder
	logger  *slog.Logger

	samples chan []byte
	done    chan struct{}

	closeOnce sync.Once
	capturing atomic.Bool

	seq            atomic.Uint64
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

func newSinkAudioEncoder(ctx context.Context, sink desktop.MediaSink, logger *slog.Logger) (*sinkAudioEncoder, error) {
	if sink == nil {
		return nil, errors.New("desktop: media sink is required for audio")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if logger == nil {
		logger = slog.Default()
	}
	encoder, err := opus.NewEncoder(opus.EncoderConfig{
		SampleRate: desktop.AudioSampleRate,
		Channels:   desktop.AudioChannels,
		Bitrate:    sinkAudioTargetBitrate,
		CBR:        true,
		Complexity: 5,
	})
	if err != nil {
		return nil, fmt.Errorf("desktop: create opus encoder: %w", err)
	}
	pipeline := &sinkAudioEncoder{
		ctx:     ctx,
		sink:    sink,
		encoder: encoder,
		logger:  logger,
		samples: make(chan []byte, sinkAudioQueueDepth),
		done:    make(chan struct{}),
	}
	logger.Info(
		"desktop media-sink opus encoder ready",
		"sample_rate", desktop.AudioSampleRate,
		"channels", desktop.AudioChannels,
		"frame_ms", desktop.AudioFrameDuration.Milliseconds(),
		"bitrate_kbps", sinkAudioTargetBitrate/1000,
	)
	go pipeline.run()
	return pipeline, nil
}

// PushPCM queues one 20 ms 48 kHz stereo S16LE PCM frame without blocking.
// Stale frames are dropped ahead of the encoder so audio never accumulates lag.
func (pipeline *sinkAudioEncoder) PushPCM(pcm []byte) error {
	if pipeline == nil {
		return errors.New("desktop: audio encoder is not configured")
	}
	if len(pcm) != desktop.AudioFrameBytes {
		return desktop.ErrAudioFrameSize
	}
	select {
	case <-pipeline.done:
		return nil
	default:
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

func (pipeline *sinkAudioEncoder) run() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	pcmBuf := make([]int16, desktop.AudioFrameSamples*desktop.AudioChannels)
	packetBuf := make([]byte, sinkAudioMaxPacketSize)
	for {
		select {
		case <-pipeline.done:
			return
		case <-pipeline.ctx.Done():
			return
		case frame := <-pipeline.samples:
			pipeline.encodeAndSend(frame, pcmBuf, packetBuf)
		case <-ticker.C:
			if pipeline.capturing.Load() {
				stats := pipeline.Stats()
				pipeline.logger.Info(
					"desktop audio stats",
					"frames_captured", stats.FramesCaptured,
					"frames_sent", stats.FramesSent,
					"frames_dropped", stats.FramesDropped,
					"encode_errors", stats.EncodeErrors,
					"write_errors", stats.WriteErrors,
					"bitrate_kbps", stats.BitrateKbps,
				)
			}
		}
	}
}

func (pipeline *sinkAudioEncoder) encodeAndSend(frame []byte, pcmBuf []int16, packetBuf []byte) {
	for i := range pcmBuf {
		pcmBuf[i] = int16(binary.LittleEndian.Uint16(frame[i*2:]))
	}
	encoded, err := pipeline.encoder.Encode(pcmBuf, packetBuf)
	if err != nil {
		pipeline.encodeErrors.Add(1)
		pipeline.setError(fmt.Errorf("opus encode: %w", err))
		return
	}
	if encoded <= 0 {
		pipeline.encodeErrors.Add(1)
		pipeline.setError(errors.New("opus encoder returned an empty packet"))
		return
	}
	payload := append([]byte(nil), packetBuf[:encoded]...)
	seq := pipeline.seq.Add(1)
	if err := pipeline.sink.SendFrame(pipeline.ctx, sharedtransport.MediaFrame{
		Track:     sharedtransport.MediaTrackAudio,
		FrameID:   seq,
		Codec:     "opus",
		Timestamp: time.Now(),
		Data:      payload,
	}); err != nil {
		pipeline.writeErrors.Add(1)
		pipeline.setError(fmt.Errorf("audio media send: %w", err))
		return
	}
	pipeline.framesSent.Add(1)
	pipeline.bytesSent.Add(uint64(encoded))
}

func (pipeline *sinkAudioEncoder) setError(err error) {
	if err == nil {
		return
	}
	pipeline.lastErrorMu.Lock()
	pipeline.lastError = err.Error()
	pipeline.lastErrorMu.Unlock()
}

func (pipeline *sinkAudioEncoder) Stats() desktop.HostAudioStats {
	if pipeline == nil {
		return desktop.HostAudioStats{}
	}
	stats := desktop.HostAudioStats{
		Enabled:        true,
		Capturing:      pipeline.capturing.Load(),
		FramesCaptured: pipeline.framesCaptured.Load(),
		FramesSent:     pipeline.framesSent.Load(),
		FramesDropped:  pipeline.framesDropped.Load(),
		EncodeErrors:   pipeline.encodeErrors.Load(),
		WriteErrors:    pipeline.writeErrors.Load(),
		BytesSent:      pipeline.bytesSent.Load(),
	}
	if first := pipeline.firstCaptureAt.Load(); first > 0 {
		if elapsed := time.Since(time.Unix(0, first)); elapsed >= time.Second {
			stats.BitrateKbps = int(float64(stats.BytesSent) * 8 / elapsed.Seconds() / 1000)
		}
	}
	pipeline.lastErrorMu.Lock()
	stats.LastError = pipeline.lastError
	pipeline.lastErrorMu.Unlock()
	return stats
}

func (pipeline *sinkAudioEncoder) Close() {
	if pipeline == nil {
		return
	}
	pipeline.closeOnce.Do(func() {
		close(pipeline.done)
	})
}
