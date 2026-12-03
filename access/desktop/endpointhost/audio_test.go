package endpointhost

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
)

func framedAudioTestPayload(frames uint32, pcm []byte) []byte {
	payload := make([]byte, audioFrameHeaderLen+len(pcm))
	copy(payload[:4], audioFrameMagic)
	binary.BigEndian.PutUint32(payload[4:8], frames)
	copy(payload[audioFrameHeaderLen:], pcm)
	return payload
}

func TestDecodeAudioFrame(t *testing.T) {
	pcm := make([]byte, desktop.AudioFrameBytes)
	for index := range pcm {
		pcm[index] = byte(index)
	}
	decoded, err := DecodeAudioFrame(framedAudioTestPayload(desktop.AudioFrameSamples, pcm))
	if err != nil {
		t.Fatalf("DecodeAudioFrame: %v", err)
	}
	if !bytes.Equal(decoded, pcm) {
		t.Fatal("decoded PCM differs from the source frame")
	}
	if _, err := DecodeAudioFrame(framedAudioTestPayload(desktop.AudioFrameSamples, pcm[:len(pcm)-2])); err == nil {
		t.Fatal("partial PCM frame was accepted")
	}
	if _, err := DecodeAudioFrame(framedAudioTestPayload(desktop.AudioFrameSamples-1, pcm)); err == nil {
		t.Fatal("wrong sample count was accepted")
	}
	badMagic := framedAudioTestPayload(desktop.AudioFrameSamples, pcm)
	copy(badMagic[:4], "NOPE")
	if _, err := DecodeAudioFrame(badMagic); err == nil {
		t.Fatal("invalid audio magic was accepted")
	}
}

func TestNativeScreenCaptureCommandAudioFlag(t *testing.T) {
	withAudio := NativeScreenCaptureCommandWithAudio("helper", 1280, 720, 30, 8000, "h264", true)
	joined := strings.Join(withAudio.Args, " ")
	for _, want := range []string{"-audio", "-framed", "-codec h264"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("audio command args %q do not contain %q", joined, want)
		}
	}
	videoOnly := NativeScreenCaptureCommand("helper", 1280, 720, 30, 8000, "h264")
	if strings.Contains(strings.Join(videoOnly.Args, " "), "-audio") {
		t.Fatal("video-only capture command unexpectedly enables audio")
	}
}

func TestStreamAudioQueuesEveryFrame(t *testing.T) {
	session, err := desktop.NewSession(desktop.SessionOptions{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("desktop.NewSession: %v", err)
	}
	defer func() { _ = session.Close() }()

	var stream bytes.Buffer
	const frameCount = 4
	for index := 0; index < frameCount; index++ {
		payload := framedAudioTestPayload(desktop.AudioFrameSamples, make([]byte, desktop.AudioFrameBytes))
		var length [4]byte
		binary.BigEndian.PutUint32(length[:], uint32(len(payload)))
		stream.Write(length[:])
		stream.Write(payload)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := StreamAudio(ctx, bytes.NewReader(stream.Bytes()), session); err != nil {
		t.Fatalf("StreamAudio: %v", err)
	}
	stats := session.AudioStats()
	if stats.FramesCaptured != frameCount {
		t.Fatalf("captured frames = %d, want %d", stats.FramesCaptured, frameCount)
	}
}
