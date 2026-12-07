package datachannel

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

func queueTestFrame(frameID uint64, track transport.MediaTrack, keyframe bool, size int) transport.MediaFrame {
	return transport.MediaFrame{
		Track:      track,
		FrameID:    frameID,
		Codec:      "h264",
		IsKeyframe: keyframe,
		Data:       make([]byte, size),
	}
}

func TestMediaQueueStalePFrameDropRetainsKeyframe(t *testing.T) {
	queue := newMediaQueue(mediaMaxMessageBytes)
	now := time.Unix(1_000, 0)
	queue.now = func() time.Time { return now }
	queue.targetLatency = 20 * time.Millisecond

	pframe := queueTestFrame(1, transport.MediaTrackVideo, false, 10)
	keyframe := queueTestFrame(2, transport.MediaTrackVideo, true, 10)
	queue.push(pframe)
	queue.push(keyframe)

	now = now.Add(100 * time.Millisecond)
	next := queueTestFrame(3, transport.MediaTrackVideo, false, 10)
	drop := queue.push(next)
	if drop.frames != 1 || !errors.Is(drop.err, ErrMediaFrameStale) {
		t.Fatalf("enqueue prune drop = %+v", drop)
	}
	if got := queue.queuedBytes(); got != 28 {
		t.Fatalf("queued bytes = %d, want 28", got)
	}

	frame, ok, popDrop := queue.pop()
	if !ok || frame.FrameID != keyframe.FrameID {
		t.Fatalf("first pop = %d/%t, want retained keyframe %d", frame.FrameID, ok, keyframe.FrameID)
	}
	if popDrop.frames != 0 {
		t.Fatalf("keyframe pop drop = %+v", popDrop)
	}
	frame, ok, popDrop = queue.pop()
	if !ok || frame.FrameID != next.FrameID || popDrop.frames != 0 {
		t.Fatalf("second pop = %d/%t/%+v, want %d", frame.FrameID, ok, popDrop, next.FrameID)
	}
}

func TestMediaQueuePopDropsStalePFrame(t *testing.T) {
	queue := newMediaQueue(mediaMaxMessageBytes)
	now := time.Unix(2_000, 0)
	queue.now = func() time.Time { return now }
	queue.targetLatency = 10 * time.Millisecond

	stale := queueTestFrame(10, transport.MediaTrackVideo, false, 4)
	queue.push(stale)
	now = now.Add(50 * time.Millisecond)

	if _, ok, drop := queue.pop(); ok || drop.frames != 1 || !errors.Is(drop.err, ErrMediaFrameStale) {
		t.Fatalf("stale pop = ok:%t drop:%+v, want one stale drop", ok, drop)
	}

	fresh := queueTestFrame(11, transport.MediaTrackVideo, false, 4)
	queue.push(fresh)
	frame, ok, drop := queue.pop()
	if !ok || frame.FrameID != fresh.FrameID || drop.frames != 0 {
		t.Fatalf("fresh pop = %+v/%t/%+v", frame, ok, drop)
	}
}

func TestMediaQueueOverflowDropsOldestPFrame(t *testing.T) {
	queue := newMediaQueue(mediaMaxMessageBytes)
	queue.targetLatency = 0
	queue.maxFrames = 2

	first := queueTestFrame(20, transport.MediaTrackVideo, false, 4)
	keyframe := queueTestFrame(21, transport.MediaTrackVideo, true, 4)
	second := queueTestFrame(22, transport.MediaTrackVideo, false, 4)
	if drop := queue.push(first); drop.frames != 0 {
		t.Fatalf("first push = %+v", drop)
	}
	if drop := queue.push(keyframe); drop.frames != 0 {
		t.Fatalf("keyframe push = %+v", drop)
	}
	drop := queue.push(second)
	if drop.frames != 1 || !errors.Is(drop.err, ErrMediaQueueFull) {
		t.Fatalf("overflow drop = %+v", drop)
	}

	frame, ok, _ := queue.pop()
	if !ok || frame.FrameID != keyframe.FrameID {
		t.Fatalf("first pop = %d/%t, want keyframe %d", frame.FrameID, ok, keyframe.FrameID)
	}
	frame, ok, _ = queue.pop()
	if !ok || frame.FrameID != second.FrameID {
		t.Fatalf("second pop = %d/%t, want %d", frame.FrameID, ok, second.FrameID)
	}
}

func TestMediaQueueAudioIndependentFromVideoPressure(t *testing.T) {
	queue := newMediaQueue(mediaMaxMessageBytes)
	queue.targetLatency = 0
	queue.maxFrames = 2

	video := queueTestFrame(30, transport.MediaTrackVideo, false, 4)
	audio := queueTestFrame(31, transport.MediaTrackAudio, false, 4)
	video2 := queueTestFrame(32, transport.MediaTrackVideo, false, 4)
	queue.push(video)
	queue.push(audio)
	drop := queue.push(video2)
	if drop.frames != 1 || !errors.Is(drop.err, ErrMediaQueueFull) {
		t.Fatalf("video pressure drop = %+v", drop)
	}

	frame, ok, _ := queue.pop()
	if !ok || frame.Track != transport.MediaTrackAudio || frame.FrameID != audio.FrameID {
		t.Fatalf("first pop = %+v/%t, want retained audio frame %d", frame, ok, audio.FrameID)
	}
	frame, ok, _ = queue.pop()
	if !ok || frame.FrameID != video2.FrameID {
		t.Fatalf("second pop = %+v/%t, want video %d", frame, ok, video2.FrameID)
	}
}

func TestMediaQueueAudioNotDroppedByTargetLatency(t *testing.T) {
	queue := newMediaQueue(mediaMaxMessageBytes)
	now := time.Unix(3_000, 0)
	queue.now = func() time.Time { return now }
	queue.targetLatency = 10 * time.Millisecond

	audio := queueTestFrame(40, transport.MediaTrackAudio, false, 4)
	video := queueTestFrame(41, transport.MediaTrackVideo, false, 4)
	queue.push(audio)
	now = now.Add(time.Second)
	queue.push(video)

	frame, ok, drop := queue.pop()
	if !ok || frame.Track != transport.MediaTrackAudio {
		t.Fatalf("first pop = %+v/%t, want audio", frame, ok)
	}
	if drop.frames != 0 {
		t.Fatalf("audio pop drop = %+v", drop)
	}
	frame, ok, _ = queue.pop()
	if !ok || frame.FrameID != video.FrameID {
		t.Fatalf("second pop = %+v/%t, want video %d", frame, ok, video.FrameID)
	}
}

func TestMediaQueueKeyframeRequestCoalescing(t *testing.T) {
	queue := newMediaQueue(mediaMaxMessageBytes)
	now := time.Unix(4_000, 0)
	queue.now = func() time.Time { return now }
	queue.targetLatency = 0
	queue.maxFrames = 1
	queue.dropStreakForKeyframe = 2
	queue.keyframeCooldown = 100 * time.Millisecond

	// Replacing the single queued frame drops one frame per push. The first
	// drop only arms recovery; the second emits one request.
	if drop := queue.push(queueTestFrame(50, transport.MediaTrackVideo, false, 1)); drop.requestKeyframe {
		t.Fatal("first drop requested a keyframe")
	}
	if drop := queue.push(queueTestFrame(51, transport.MediaTrackVideo, false, 1)); drop.requestKeyframe {
		t.Fatal("second push requested before repeated drops")
	}
	drop := queue.push(queueTestFrame(52, transport.MediaTrackVideo, false, 1))
	if !drop.requestKeyframe {
		t.Fatal("repeated drops did not request a keyframe")
	}
	// Further drops inside the cooldown are coalesced.
	for frameID := uint64(53); frameID < 56; frameID++ {
		drop = queue.push(queueTestFrame(frameID, transport.MediaTrackVideo, false, 1))
		if drop.requestKeyframe {
			t.Fatalf("keyframe request repeated inside cooldown at frame %d", frameID)
		}
	}

	// After the cooldown, the still-armed drop streak requests immediately
	// instead of waiting for a new full burst, then coalesces again.
	now = now.Add(200 * time.Millisecond)
	drop = queue.push(queueTestFrame(56, transport.MediaTrackVideo, false, 1))
	if !drop.requestKeyframe {
		t.Fatal("keyframe request was not resumed after cooldown")
	}
	drop = queue.push(queueTestFrame(57, transport.MediaTrackVideo, false, 1))
	if drop.requestKeyframe {
		t.Fatal("keyframe request repeated inside the new cooldown")
	}
}

func TestMediaQueueAudioDropsDoNotRequestKeyframe(t *testing.T) {
	queue := newMediaQueue(mediaMaxMessageBytes)
	now := time.Unix(4_500, 0)
	queue.now = func() time.Time { return now }
	queue.targetLatency = 0
	queue.maxFrames = 1

	for frameID := uint64(45); frameID < 50; frameID++ {
		drop := queue.push(queueTestFrame(frameID, transport.MediaTrackAudio, false, 1))
		if drop.requestKeyframe {
			t.Fatalf("audio drop at frame %d requested a video keyframe", frameID)
		}
	}
	if len(queue.entries) != 1 || queue.entries[0].frame.Track != transport.MediaTrackAudio {
		t.Fatalf("audio queue state = %+v", queue.entries)
	}
}

func TestMediaSessionTargetLatencyDropsStaleVideoButKeepsAudio(t *testing.T) {
	clientMedia, serverMedia := newMediaSessionPair(t)
	now := time.Unix(5_000, 0)
	serverMedia.queue.now = func() time.Time { return now }
	serverMedia.SetTargetLatency(20 * time.Millisecond)

	ctx := context.Background()
	video := queueTestFrame(60, transport.MediaTrackVideo, false, 8)
	audio := queueTestFrame(61, transport.MediaTrackAudio, false, 8)
	if err := clientMedia.SendFrame(ctx, video); err != nil {
		t.Fatalf("send video: %v", err)
	}
	if err := clientMedia.SendFrame(ctx, audio); err != nil {
		t.Fatalf("send audio: %v", err)
	}
	now = now.Add(100 * time.Millisecond)
	next := queueTestFrame(62, transport.MediaTrackVideo, false, 8)
	if err := clientMedia.SendFrame(ctx, next); err != nil {
		t.Fatalf("send next video: %v", err)
	}

	stats := serverMedia.Stats()
	if stats.FramesDropped != 1 {
		t.Fatalf("server FramesDropped = %d, want 1", stats.FramesDropped)
	}
	if err := serverMedia.LastDropError(); !errors.Is(err, ErrMediaFrameStale) {
		t.Fatalf("LastDropError = %v, want ErrMediaFrameStale", err)
	}

	frame, err := serverMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame(audio): %v", err)
	}
	if frame.Track != transport.MediaTrackAudio || frame.FrameID != audio.FrameID {
		t.Fatalf("first frame = %+v, want audio %d", frame, audio.FrameID)
	}
	frame, err = serverMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame(video): %v", err)
	}
	if frame.FrameID != next.FrameID {
		t.Fatalf("second frame = %d, want %d", frame.FrameID, next.FrameID)
	}
}

func TestMediaSessionQueueOverflowAndKeyframeRequestCoalescing(t *testing.T) {
	clientMedia, serverMedia := newMediaSessionPair(t)
	now := time.Unix(6_000, 0)
	serverMedia.queue.now = func() time.Time { return now }
	serverMedia.SetTargetLatency(0)
	serverMedia.queue.maxFrames = 1

	ctx := context.Background()
	for frameID := uint64(70); frameID < 75; frameID++ {
		frame := queueTestFrame(frameID, transport.MediaTrackVideo, false, 8)
		if err := clientMedia.SendFrame(ctx, frame); err != nil {
			t.Fatalf("send frame %d: %v", frameID, err)
		}
	}
	stats := serverMedia.Stats()
	if stats.FramesDropped != 4 {
		t.Fatalf("FramesDropped = %d, want 4", stats.FramesDropped)
	}
	if err := serverMedia.LastDropError(); !errors.Is(err, ErrMediaQueueFull) {
		t.Fatalf("LastDropError = %v, want ErrMediaQueueFull", err)
	}
	if got := clientMedia.KeyframeRequestCount(); got != 1 {
		t.Fatalf("keyframe requests = %d, want one coalesced request", got)
	}
	if got := serverMedia.Stats().QueueBytes; got != 12 {
		t.Fatalf("QueueBytes = %d, want 12", got)
	}

	frame, err := serverMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame: %v", err)
	}
	if frame.FrameID != 74 {
		t.Fatalf("retained frame = %d, want 74", frame.FrameID)
	}
}

func TestMediaSessionStaleDropRequestsKeyframe(t *testing.T) {
	clientMedia, serverMedia := newMediaSessionPair(t)
	now := time.Unix(7_000, 0)
	serverMedia.queue.now = func() time.Time { return now }
	serverMedia.SetTargetLatency(10 * time.Millisecond)

	ctx := context.Background()
	if err := clientMedia.SendFrame(ctx, queueTestFrame(80, transport.MediaTrackVideo, false, 8)); err != nil {
		t.Fatalf("send first: %v", err)
	}
	now = now.Add(100 * time.Millisecond)
	if err := clientMedia.SendFrame(ctx, queueTestFrame(81, transport.MediaTrackVideo, false, 8)); err != nil {
		t.Fatalf("send second: %v", err)
	}
	if got := clientMedia.KeyframeRequestCount(); got != 0 {
		t.Fatalf("keyframe requests after one drop = %d", got)
	}
	now = now.Add(100 * time.Millisecond)
	if err := clientMedia.SendFrame(ctx, queueTestFrame(82, transport.MediaTrackVideo, false, 8)); err != nil {
		t.Fatalf("send third: %v", err)
	}
	if got := clientMedia.KeyframeRequestCount(); got != 1 {
		t.Fatalf("keyframe requests after repeated drops = %d, want 1", got)
	}
}

func newMediaSessionPair(t *testing.T) (*MediaSession, *MediaSession) {
	t.Helper()
	clientChannel, serverChannel := newFakeChannelPair()
	clientMedia := newMediaSession(clientChannel, mediaMaxMessageBytes)
	serverMedia := newMediaSession(serverChannel, mediaMaxMessageBytes)
	t.Cleanup(func() {
		_ = clientMedia.Close()
		_ = serverMedia.Close()
	})
	return clientMedia, serverMedia
}
