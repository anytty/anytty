package contracttest

import (
	"bytes"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

func testMediaCompleteFrame(t *testing.T, factory Factory) {
	t.Helper()
	clientMedia, serverMedia := openMediaPair(t, factory)

	ctx, cancel := opContext(t)
	defer cancel()

	keyframeData := append([]byte{0x00, 0x00, 0x00, 0x01, 0x67}, bytes.Repeat([]byte{0x11}, 256*1024)...)
	pframeData := append([]byte{0x00, 0x00, 0x00, 0x01, 0x41}, bytes.Repeat([]byte{0x22}, 64*1024)...)
	frames := []transport.MediaFrame{
		{
			Track:      transport.MediaTrackVideo,
			FrameID:    41,
			Codec:      "h264",
			IsKeyframe: true,
			Flags:      0x01,
			Timestamp:  time.Unix(1_700_000_000, 123_456_789).UTC(),
			Data:       keyframeData,
		},
		{
			Track:      transport.MediaTrackVideo,
			FrameID:    42,
			Codec:      "h264",
			IsKeyframe: false,
			Flags:      0,
			Timestamp:  time.Unix(1_700_000_000, 140_000_000).UTC(),
			Data:       pframeData,
		},
	}
	for _, want := range frames {
		if err := clientMedia.SendFrame(ctx, want); err != nil {
			t.Fatalf("contracttest: SendFrame(%d): %v", want.FrameID, err)
		}
		got, err := serverMedia.RecvFrame(ctx)
		if err != nil {
			t.Fatalf("contracttest: RecvFrame(%d): %v", want.FrameID, err)
		}
		assertMediaFrameEqual(t, got, want)
	}
}

func testMediaFeedback(t *testing.T, factory Factory) {
	t.Helper()
	clientMedia, serverMedia := openMediaPair(t, factory)

	probe, ok := clientMedia.(MediaFeedbackProbe)
	if !ok {
		t.Skip("contracttest: media session does not implement MediaFeedbackProbe")
	}

	backpressure := make(chan bool, callbackBuffer)
	clientMedia.OnBackpressure(func(congested bool) {
		backpressure <- congested
	})
	targets := make(chan int64, callbackBuffer)
	clientMedia.OnTargetBitrate(func(bps int64) {
		targets <- bps
	})

	probe.EmitBackpressure(true)
	if got := receiveCallback(t, backpressure); !got {
		t.Fatal("contracttest: backpressure callback = false, want true")
	}
	probe.EmitBackpressure(false)
	if got := receiveCallback(t, backpressure); got {
		t.Fatal("contracttest: backpressure callback = true, want false")
	}

	probe.EmitTargetBitrate(750_000)
	if got := receiveCallback(t, targets); got != 750_000 {
		t.Fatalf("contracttest: target bitrate callback = %d, want 750000", got)
	}

	clientMedia.SetBitrate(1_500_000)
	if got := clientMedia.Stats().TargetBitrateBPS; got != 1_500_000 {
		t.Errorf("contracttest: TargetBitrateBPS after SetBitrate = %d, want 1500000", got)
	}

	before := probe.KeyframeRequestCount()
	serverMedia.RequestKeyframe()
	if !eventually(t, opTimeout, func() bool {
		return probe.KeyframeRequestCount() > before
	}) {
		t.Fatal("contracttest: RequestKeyframe was not observed by the peer")
	}
}

func testMediaStats(t *testing.T, factory Factory) {
	t.Helper()
	clientMedia, serverMedia := openMediaPair(t, factory)

	ctx, cancel := opContext(t)
	defer cancel()

	frames := []transport.MediaFrame{
		{
			Track:      transport.MediaTrackVideo,
			FrameID:    7,
			Codec:      "h264",
			IsKeyframe: true,
			Timestamp:  time.Unix(1_700_000_100, 0).UTC(),
			Data:       bytes.Repeat([]byte{0x33}, 4096),
		},
		{
			Track:      transport.MediaTrackVideo,
			FrameID:    8,
			Codec:      "h264",
			IsKeyframe: false,
			Timestamp:  time.Unix(1_700_000_100, 16_000_000).UTC(),
			Data:       bytes.Repeat([]byte{0x44}, 2048),
		},
	}
	for _, frame := range frames {
		if err := clientMedia.SendFrame(ctx, frame); err != nil {
			t.Fatalf("contracttest: SendFrame(%d): %v", frame.FrameID, err)
		}
		if _, err := serverMedia.RecvFrame(ctx); err != nil {
			t.Fatalf("contracttest: RecvFrame(%d): %v", frame.FrameID, err)
		}
	}

	sent := clientMedia.Stats()
	if sent.FramesSent < 2 {
		t.Errorf("contracttest: FramesSent = %d, want >= 2", sent.FramesSent)
	}
	if sent.KeyframesSent < 1 {
		t.Errorf("contracttest: KeyframesSent = %d, want >= 1", sent.KeyframesSent)
	}
	if sent.LastFrameID != 8 {
		t.Errorf("contracttest: LastFrameID = %d, want 8", sent.LastFrameID)
	}

	received := serverMedia.Stats()
	if received.KeyframesRecv < 1 {
		t.Errorf("contracttest: KeyframesRecv = %d, want >= 1", received.KeyframesRecv)
	}

	clientMedia.SetBitrate(2_500_000)
	if got := clientMedia.Stats().TargetBitrateBPS; got != 2_500_000 {
		t.Errorf("contracttest: TargetBitrateBPS = %d, want 2500000", got)
	}

	if !eventually(t, opTimeout, func() bool {
		return clientMedia.Stats().QueueBytes == 0 && serverMedia.Stats().QueueBytes == 0
	}) {
		t.Error("contracttest: media queues did not drain to zero")
	}
}

func openMediaPair(t *testing.T, factory Factory) (transport.MediaSession, transport.MediaSession) {
	t.Helper()
	client, server := newPair(t, factory)
	requireMedia(t, client, server)

	ctx, cancel := opContext(t)
	defer cancel()

	spec := transport.MediaSpec{
		Track:         transport.MediaTrackVideo,
		Codec:         "h264",
		MaxFrameBytes: 1 << 20,
		BitrateBPS:    2_000_000,
	}
	clientMedia, err := client.OpenMedia(ctx, spec)
	if err != nil {
		t.Fatalf("contracttest: OpenMedia: %v", err)
	}
	serverMedia, err := server.AcceptMedia(ctx)
	if err != nil {
		t.Fatalf("contracttest: AcceptMedia: %v", err)
	}
	if clientMedia == nil || serverMedia == nil {
		t.Fatal("contracttest: media pair contains a nil session")
	}
	return clientMedia, serverMedia
}

func receiveCallback[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(opTimeout):
		t.Fatal("contracttest: callback was not invoked")
	}
	var zero T
	return zero
}
