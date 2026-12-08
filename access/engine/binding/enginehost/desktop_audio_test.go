package enginehost

import (
	"context"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	sharedtransport "github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/tphakala/go-opus/opus"
)

func TestDesktopOpusAudioOverQUICDatagramEndToEndWithPLC(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	listener, err := quictransport.ListenEphemeral("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("ListenEphemeral: %v", err)
	}
	defer func() { _ = listener.Close() }()

	serverSessionCh := make(chan sharedtransport.Session, 1)
	go func() {
		sess, err := listener.AcceptSession(ctx)
		if err == nil {
			serverSessionCh <- sess
		}
	}()

	clientSess, err := quictransport.DialPinnedContext(ctx, listener.Addr(), listener.CertFingerprintHex(), nil)
	if err != nil {
		t.Fatalf("DialPinnedContext: %v", err)
	}
	defer func() { _ = clientSess.Close() }()

	var serverSess sharedtransport.Session
	select {
	case serverSess = <-serverSessionCh:
		defer func() { _ = serverSess.Close() }()
	case <-ctx.Done():
		t.Fatal("timed out waiting for server QUIC session")
	}

	serverMediaCh := make(chan sharedtransport.MediaSession, 1)
	go func() {
		media, err := serverSess.AcceptMedia(ctx)
		if err == nil {
			serverMediaCh <- media
		}
	}()

	clientMedia, err := clientSess.OpenMedia(ctx, sharedtransport.MediaSpec{Codec: "opus"})
	if err != nil {
		t.Fatalf("OpenMedia: %v", err)
	}
	defer func() { _ = clientMedia.Close() }()

	var serverMedia sharedtransport.MediaSession
	select {
	case serverMedia = <-serverMediaCh:
		defer func() { _ = serverMedia.Close() }()
	case <-ctx.Done():
		t.Fatal("timed out waiting for server QUIC media")
	}

	host := &Host{}
	defer func() { _ = host.CloseDesktop() }()
	control := newDesktopTestStream()
	if err := host.StartDesktopMediaSession(ctx, clientMedia, control); err != nil {
		t.Fatalf("StartDesktopMediaSession: %v", err)
	}

	enc, err := opus.NewEncoder(opus.EncoderConfig{
		SampleRate: desktop.AudioSampleRate,
		Channels:   desktop.AudioChannels,
		Bitrate:    96_000,
		CBR:        true,
		Complexity: 5,
	})
	if err != nil {
		t.Fatalf("NewEncoder: %v", err)
	}

	// Send 10 Opus frames over QUIC datagrams, skipping FrameID 5 to verify PLC
	// concealment and delivering FrameID 7 before FrameID 6 to verify reordering.
	encodeFrame := func(idx int) []byte {
		pcm := make([]int16, desktop.AudioFrameSamples*desktop.AudioChannels)
		for i := 0; i < desktop.AudioFrameSamples; i++ {
			sampleIdx := float64(idx*desktop.AudioFrameSamples + i)
			v := int16(math.Sin(2*math.Pi*440*sampleIdx/desktop.AudioSampleRate) * 14000)
			pcm[i*2] = v
			pcm[i*2+1] = v
		}
		buf := make([]byte, 1024)
		n, err := enc.Encode(pcm, buf)
		if err != nil {
			t.Fatalf("Encode(%d): %v", idx, err)
		}
		return append([]byte(nil), buf[:n]...)
	}

	packets := make([][]byte, 10)
	for i := range packets {
		packets[i] = encodeFrame(i)
	}
	order := []int{1, 2, 3, 4, 7, 6, 8, 9, 10}
	for _, seq := range order {
		if err := serverMedia.SendFrame(ctx, sharedtransport.MediaFrame{
			Track:     sharedtransport.MediaTrackAudio,
			FrameID:   uint64(seq),
			Codec:     "opus",
			Timestamp: time.Now(),
			Data:      packets[seq-1],
		}); err != nil {
			t.Fatalf("SendFrame(seq=%d): %v", seq, err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	nonZero := false
	received := 0
	for received < 8 {
		readCtx, readCancel := context.WithTimeout(ctx, 2*time.Second)
		pcm, err := host.NextDesktopAudio(readCtx)
		readCancel()
		if err != nil {
			t.Fatalf("NextDesktopAudio(%d): %v", received, err)
		}
		if len(pcm) != desktop.AudioFrameBytes {
			t.Fatalf("decoded PCM len = %d, want %d", len(pcm), desktop.AudioFrameBytes)
		}
		for i := 0; i+1 < len(pcm); i += 2 {
			if int16(binary.LittleEndian.Uint16(pcm[i:])) != 0 {
				nonZero = true
				break
			}
		}
		received++
	}
	if !nonZero {
		t.Fatal("decoded PCM frames were all silent zeros")
	}

	metrics := host.DesktopMetrics()
	if !metrics.AudioTrackReceived {
		t.Fatal("DesktopMetrics.AudioTrackReceived = false, want true")
	}
	if metrics.AudioFramesDecoded < 8 {
		t.Fatalf("AudioFramesDecoded = %d, want >= 8", metrics.AudioFramesDecoded)
	}
	if metrics.AudioPLCFrames < 1 {
		t.Fatalf("AudioPLCFrames = %d, want >= 1 for skipped FrameID 5", metrics.AudioPLCFrames)
	}
	if metrics.AudioDecodeErrors != 0 {
		t.Fatalf("AudioDecodeErrors = %d, want 0", metrics.AudioDecodeErrors)
	}
}
