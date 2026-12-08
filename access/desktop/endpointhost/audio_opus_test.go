package endpointhost

import (
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

func makeTestStereoPCM(freqHz float64, frameIndex int) []byte {
	pcm := make([]byte, desktop.AudioFrameBytes)
	for i := 0; i < desktop.AudioFrameSamples; i++ {
		sampleIdx := float64(frameIndex*desktop.AudioFrameSamples + i)
		v := int16(math.Sin(2*math.Pi*freqHz*sampleIdx/desktop.AudioSampleRate) * 12000)
		binary.LittleEndian.PutUint16(pcm[i*4:], uint16(v))
		binary.LittleEndian.PutUint16(pcm[i*4+2:], uint16(v))
	}
	return pcm
}

func TestSinkAudioEncoderProducesOpusMediaFrames(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sink := newFakeMediaSink()
	defer sink.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	enc, err := newSinkAudioEncoder(ctx, sink, logger)
	if err != nil {
		t.Fatalf("newSinkAudioEncoder: %v", err)
	}
	defer enc.Close()

	for i := 0; i < 4; i++ {
		if err := enc.PushPCM(makeTestStereoPCM(440, i)); err != nil {
			t.Fatalf("PushPCM(%d): %v", i, err)
		}
	}

	for i := 1; i <= 4; i++ {
		select {
		case frame := <-sink.frames:
			if frame.Track != sharedtransport.MediaTrackAudio {
				t.Fatalf("frame %d track = %v, want MediaTrackAudio", i, frame.Track)
			}
			if frame.Codec != "opus" {
				t.Fatalf("frame %d codec = %q, want opus", i, frame.Codec)
			}
			if frame.FrameID != uint64(i) {
				t.Fatalf("frame %d FrameID = %d, want %d", i, frame.FrameID, i)
			}
			if len(frame.Data) == 0 || len(frame.Data) > 800 {
				t.Fatalf("frame %d Opus size = %d bytes, want compact 20ms packet", i, len(frame.Data))
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for encoded Opus frame %d", i)
		}
	}

	stats := enc.Stats()
	if !stats.Enabled || !stats.Capturing || stats.FramesCaptured != 4 || stats.FramesSent != 4 || stats.EncodeErrors != 0 {
		t.Fatalf("unexpected audio stats = %+v", stats)
	}
}
