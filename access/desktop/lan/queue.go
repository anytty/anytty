package lan

import (
	"context"
	"sync"
)

// frameQueue is the bounded hand-off between the UDP read loop and the desktop
// capture consumer. It evicts the oldest complete frame when either the frame
// or byte budget is exceeded, so a slow consumer cannot grow latency without
// bound. PyroWave frames are intra-only; evicting a complete frame only loses
// one picture and the next frame is still decodable.
type frameQueue struct {
	mu        sync.Mutex
	frames    [][]byte
	head      int
	size      int
	bytes     int
	maxFrames int
	maxBytes  int
	closed    bool
	signal    chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func newFrameQueue(maxFrames, maxBytes int) *frameQueue {
	if maxFrames < 1 {
		maxFrames = 1
	}
	return &frameQueue{
		frames:    make([][]byte, maxFrames),
		maxFrames: maxFrames,
		maxBytes:  maxBytes,
		signal:    make(chan struct{}, 1),
		done:      make(chan struct{}),
	}
}

// push enqueues one complete frame. It returns how many previously queued
// frames were evicted and whether the new frame was accepted.
func (queue *frameQueue) push(frame []byte) (evicted int, accepted bool) {
	queue.mu.Lock()
	if queue.closed {
		queue.mu.Unlock()
		return 0, false
	}
	if len(frame) > queue.maxBytes {
		queue.mu.Unlock()
		return 0, false
	}
	for queue.size > 0 && (queue.size+1 > queue.maxFrames || queue.bytes+len(frame) > queue.maxBytes) {
		old := queue.frames[queue.head]
		queue.frames[queue.head] = nil
		queue.head = (queue.head + 1) % len(queue.frames)
		queue.size--
		queue.bytes -= len(old)
		evicted++
	}
	index := (queue.head + queue.size) % len(queue.frames)
	queue.frames[index] = frame
	queue.size++
	queue.bytes += len(frame)
	queue.mu.Unlock()
	select {
	case queue.signal <- struct{}{}:
	default:
	}
	return evicted, true
}

func (queue *frameQueue) pop() []byte {
	queue.mu.Lock()
	defer queue.mu.Unlock()
	if queue.size == 0 {
		return nil
	}
	frame := queue.frames[queue.head]
	queue.frames[queue.head] = nil
	queue.head = (queue.head + 1) % len(queue.frames)
	queue.size--
	queue.bytes -= len(frame)
	return frame
}

// receive blocks until a frame is available, the context ends, or the queue is
// closed. Frames are transferred to the caller.
func (queue *frameQueue) receive(ctx context.Context) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if frame := queue.pop(); frame != nil {
			return frame, nil
		}
		queue.mu.Lock()
		closed := queue.closed
		queue.mu.Unlock()
		if closed {
			return nil, ErrClosed
		}
		select {
		case <-queue.signal:
		case <-queue.done:
			return nil, ErrClosed
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (queue *frameQueue) close() {
	if queue == nil {
		return
	}
	queue.closeOnce.Do(func() {
		queue.mu.Lock()
		queue.closed = true
		for index := range queue.frames {
			queue.frames[index] = nil
		}
		queue.size = 0
		queue.bytes = 0
		queue.mu.Unlock()
		close(queue.done)
	})
}

// depth returns the number of queued frames and bytes. It is used by tests and
// Stats snapshots.
func (queue *frameQueue) depth() (frames, bytes int) {
	queue.mu.Lock()
	defer queue.mu.Unlock()
	return queue.size, queue.bytes
}
