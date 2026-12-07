package datachannel

import (
	"sync"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

// Target-latency media queue.
//
// The queue is bounded by both frame count and bytes, but its primary policy is
// latency: a frame that has been waiting longer than targetLatency is no longer
// useful for live video. Stale P-frames are dropped first while keyframes are
// retained; audio is exempt from frame-age dropping so video pressure cannot
// starve it. Age is measured from local enqueue time, never from
// MediaFrame.Timestamp, because timestamps may be historical in tests and
// because queue dwell time is the latency the viewer actually observes.
const (
	mediaDefaultTargetLatency         = 120 * time.Millisecond
	mediaDefaultQueueFrames           = 64
	mediaDefaultQueueBytes            = 8 << 20
	mediaDefaultKeyframeCooldown      = 500 * time.Millisecond
	mediaDefaultDropStreakForKeyframe = 2
)

type mediaQueueEntry struct {
	frame      transport.MediaFrame
	enqueuedAt time.Time
}

// mediaFrameQueueBytes counts all per-frame payload memory the queue retains,
// including the codec token, so QueueBytes and the byte bound cannot hide a
// large allocation.
func mediaFrameQueueBytes(frame transport.MediaFrame) int {
	return len(frame.Data) + len(frame.Codec)
}

// mediaQueueDrop reports queue policy actions taken by one push/pop. The
// session turns these into MediaStats.FramesDropped / LastDropError updates and
// a coalesced keyframe request outside the queue lock.
type mediaQueueDrop struct {
	frames          int
	err             error
	requestKeyframe bool
}

type mediaQueue struct {
	mu        sync.Mutex
	entries   []mediaQueueEntry
	bytes     int
	maxBytes  int
	maxFrames int

	targetLatency time.Duration
	now           func() time.Time

	dropStreak            [4]int
	lastKeyframeRequestAt [4]time.Time
	keyframeCooldown      time.Duration
	dropStreakForKeyframe int
}

func newMediaQueue(maxMessageBytes int) *mediaQueue {
	maxBytes := mediaDefaultQueueBytes
	if maxMessageBytes > maxBytes {
		maxBytes = maxMessageBytes
	}
	return &mediaQueue{
		maxBytes:              maxBytes,
		maxFrames:             mediaDefaultQueueFrames,
		targetLatency:         mediaDefaultTargetLatency,
		now:                   time.Now,
		keyframeCooldown:      mediaDefaultKeyframeCooldown,
		dropStreakForKeyframe: mediaDefaultDropStreakForKeyframe,
	}
}

// setTargetLatency updates the frame-age budget. A non-positive value disables
// age-based dropping; the count/byte bounds still apply.
func (queue *mediaQueue) setTargetLatency(latency time.Duration) {
	if queue == nil {
		return
	}
	queue.mu.Lock()
	queue.targetLatency = latency
	queue.mu.Unlock()
}

func (queue *mediaQueue) queuedBytes() int {
	if queue == nil {
		return 0
	}
	queue.mu.Lock()
	defer queue.mu.Unlock()
	return queue.bytes
}

func (queue *mediaQueue) reset() {
	if queue == nil {
		return
	}
	queue.mu.Lock()
	for index := range queue.entries {
		queue.entries[index] = mediaQueueEntry{}
	}
	queue.entries = nil
	queue.bytes = 0
	queue.mu.Unlock()
}

// push enqueues one frame after pruning expired entries and, if necessary,
// dropping lower-value frames to stay within the queue bounds.
func (queue *mediaQueue) push(frame transport.MediaFrame) mediaQueueDrop {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	now := queue.now()
	drop := queue.pruneLocked(now)
	size := mediaFrameQueueBytes(frame)
	for len(queue.entries) > 0 && (len(queue.entries) >= queue.maxFrames || queue.bytes+size > queue.maxBytes) {
		index := queue.pickVictimLocked()
		if index < 0 {
			break
		}
		queue.dropAtLocked(index, &drop)
	}
	queue.entries = append(queue.entries, mediaQueueEntry{frame: frame, enqueuedAt: now})
	queue.bytes += size
	if frame.Track == transport.MediaTrackVideo && frame.IsKeyframe {
		queue.dropStreak[int(transport.MediaTrackVideo)] = 0
	}
	queue.maybeRequestKeyframeLocked(now, &drop)
	return drop
}

// pop removes the oldest deliverable frame. Stale non-keyframe video/cursor
// frames are discarded in place; audio and keyframes are retained.
func (queue *mediaQueue) pop() (transport.MediaFrame, bool, mediaQueueDrop) {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	now := queue.now()
	drop := mediaQueueDrop{}
	for len(queue.entries) > 0 {
		entry := queue.entries[0]
		queue.removeAtLocked(0)
		if queue.isStaleLocked(entry, now) {
			drop.frames++
			drop.err = ErrMediaFrameStale
			queue.noteDropLocked(entry.frame.Track)
			continue
		}
		queue.maybeRequestKeyframeLocked(now, &drop)
		return entry.frame, true, drop
	}
	queue.maybeRequestKeyframeLocked(now, &drop)
	return transport.MediaFrame{}, false, drop
}

func (queue *mediaQueue) isStaleLocked(entry mediaQueueEntry, now time.Time) bool {
	if queue.targetLatency <= 0 || entry.frame.IsKeyframe || entry.frame.Track == transport.MediaTrackAudio {
		return false
	}
	return now.Sub(entry.enqueuedAt) > queue.targetLatency
}

func (queue *mediaQueue) pruneLocked(now time.Time) mediaQueueDrop {
	drop := mediaQueueDrop{}
	if queue.targetLatency <= 0 {
		return drop
	}
	kept := queue.entries[:0]
	for _, entry := range queue.entries {
		if queue.isStaleLocked(entry, now) {
			queue.bytes -= mediaFrameQueueBytes(entry.frame)
			drop.frames++
			drop.err = ErrMediaFrameStale
			queue.noteDropLocked(entry.frame.Track)
			continue
		}
		kept = append(kept, entry)
	}
	for index := len(kept); index < len(queue.entries); index++ {
		queue.entries[index] = mediaQueueEntry{}
	}
	queue.entries = kept
	if queue.bytes < 0 {
		queue.bytes = 0
	}
	queue.maybeRequestKeyframeLocked(now, &drop)
	return drop
}

// pickVictimLocked chooses the least valuable queued frame. The oldest
// non-keyframe video/cursor frame goes first, then video/cursor keyframes;
// audio is only dropped when nothing else remains so a video burst cannot
// silence the audio track.
func (queue *mediaQueue) pickVictimLocked() int {
	for index := range queue.entries {
		entry := queue.entries[index]
		if !entry.frame.IsKeyframe && entry.frame.Track != transport.MediaTrackAudio {
			return index
		}
	}
	for index := range queue.entries {
		if queue.entries[index].frame.Track != transport.MediaTrackAudio {
			return index
		}
	}
	if len(queue.entries) > 0 {
		return 0
	}
	return -1
}

func (queue *mediaQueue) dropAtLocked(index int, drop *mediaQueueDrop) {
	entry := queue.entries[index]
	queue.removeAtLocked(index)
	drop.frames++
	drop.err = ErrMediaQueueFull
	queue.noteDropLocked(entry.frame.Track)
}

func (queue *mediaQueue) removeAtLocked(index int) {
	entry := queue.entries[index]
	queue.bytes -= mediaFrameQueueBytes(entry.frame)
	copy(queue.entries[index:], queue.entries[index+1:])
	last := len(queue.entries) - 1
	queue.entries[last] = mediaQueueEntry{}
	queue.entries = queue.entries[:last]
	if queue.bytes < 0 {
		queue.bytes = 0
	}
}

func (queue *mediaQueue) noteDropLocked(track transport.MediaTrack) {
	if track == 0 || int(track) >= len(queue.dropStreak) {
		return
	}
	queue.dropStreak[int(track)]++
}

// maybeRequestKeyframeLocked coalesces keyframe recovery: a request is emitted
// only after repeated drops and at most once per cooldown window. Audio has no
// keyframe concept and never triggers this path.
func (queue *mediaQueue) maybeRequestKeyframeLocked(now time.Time, drop *mediaQueueDrop) {
	if queue.dropStreakForKeyframe <= 0 || drop.requestKeyframe {
		return
	}
	index := int(transport.MediaTrackVideo)
	if queue.dropStreak[index] < queue.dropStreakForKeyframe {
		return
	}
	last := queue.lastKeyframeRequestAt[index]
	if !last.IsZero() && queue.keyframeCooldown > 0 && now.Sub(last) < queue.keyframeCooldown {
		return
	}
	queue.lastKeyframeRequestAt[index] = now
	queue.dropStreak[index] = 0
	drop.requestKeyframe = true
}
