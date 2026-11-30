package runtime

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"

	wire "github.com/anytty/anytty/proto/ui"
	gproto "google.golang.org/protobuf/proto"
)

// outputClass controls the bounded host -> program queue. Control frames are
// never dropped behind a slow program: when the queue is full a control frame
// evicts the oldest coalescible (then reliable) frame instead. Reliable input
// frames and coalescible state/stream frames are discarded and counted when
// the queue stays full. Enqueue never blocks: it may run while the session
// lock is held (input routing, event delivery), so waiting for queue space
// would freeze the frame loop.
type outputClass uint8

const (
	outputControl outputClass = iota
	outputReliable
	outputCoalescible
)

type outboundFrame struct {
	typ      wire.Type
	bytes    []byte
	class    outputClass
	coalesce string
}

// OutboundDrops is a snapshot of host -> program frames discarded because a
// slow program kept the bounded queue full, split by payload kind. Counters
// are monotonic for the lifetime of the session.
type OutboundDrops struct {
	Key     uint64
	Paste   uint64
	Mouse   uint64
	Wheel   uint64
	Resize  uint64
	Control uint64
	Other   uint64
}

type outboundDropCounters struct {
	key     atomic.Uint64
	paste   atomic.Uint64
	mouse   atomic.Uint64
	wheel   atomic.Uint64
	resize  atomic.Uint64
	control atomic.Uint64
	other   atomic.Uint64
}

func (d *outboundDropCounters) note(key string) {
	switch key {
	case "input.key":
		d.key.Add(1)
	case "input.paste":
		d.paste.Add(1)
	case "input.mouse":
		d.mouse.Add(1)
	case "input.wheel":
		d.wheel.Add(1)
	case "input.resize":
		d.resize.Add(1)
	case "response", "stream:control":
		d.control.Add(1)
	default:
		d.other.Add(1)
	}
}

func (d *outboundDropCounters) snapshot() OutboundDrops {
	if d == nil {
		return OutboundDrops{}
	}
	return OutboundDrops{
		Key:     d.key.Load(),
		Paste:   d.paste.Load(),
		Mouse:   d.mouse.Load(),
		Wheel:   d.wheel.Load(),
		Resize:  d.resize.Load(),
		Control: d.control.Load(),
		Other:   d.other.Load(),
	}
}

type outboundWriter struct {
	w       io.Writer
	max     uint32
	limit   int
	mu      sync.Mutex
	cond    *sync.Cond
	queue   []outboundFrame
	closed  bool
	done    chan struct{}
	closeMu sync.Once
	dropped outboundDropCounters
}

func newOutboundWriter(w io.Writer, max uint32, limit int) *outboundWriter {
	if limit < 1 {
		limit = 1
	}
	o := &outboundWriter{w: w, max: max, limit: limit, done: make(chan struct{})}
	o.cond = sync.NewCond(&o.mu)
	go o.run()
	return o
}

// enqueue is the error-only form used by control paths. A dropped frame is
// not an error: it has already been counted.
func (o *outboundWriter) enqueue(t wire.Type, m gproto.Message, class outputClass, key string) error {
	_, err := o.enqueueWithDrop(t, m, class, key)
	return err
}

// enqueueWithDrop appends one frame without ever blocking. dropped reports
// that the bounded queue was full and the frame was discarded instead.
func (o *outboundWriter) enqueueWithDrop(t wire.Type, m gproto.Message, class outputClass, key string) (dropped bool, err error) {
	frame, err := wire.Marshal(t, m, o.max)
	if err != nil {
		return false, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return false, io.ErrClosedPipe
	}
	if len(o.queue) < o.limit {
		o.queue = append(o.queue, outboundFrame{typ: t, bytes: frame, class: class, coalesce: key})
		o.cond.Signal()
		return false, nil
	}
	switch class {
	case outputCoalescible:
		// A newer state snapshot replaces a queued frame of the same kind.
		for i := len(o.queue) - 1; i >= 0; i-- {
			if o.queue[i].class == outputCoalescible && o.queue[i].coalesce == key {
				o.queue[i].bytes = frame
				return false, nil
			}
		}
		// Preserve a newer state snapshot even when another coalescible kind
		// occupies the bounded queue: the replaced frame is stale state, not a
		// user-visible event.
		for i := range o.queue {
			if o.queue[i].class == outputCoalescible {
				o.dropped.note(o.queue[i].coalesce)
				o.queue[i] = outboundFrame{typ: t, bytes: frame, class: class, coalesce: key}
				return false, nil
			}
		}
		o.dropped.note(key)
		return true, nil
	case outputControl:
		// The queue is full of data the program has not read. A control frame
		// (HELLO, RESPONSE, control STREAM) can never block the caller and a
		// dropped RESPONSE would break the one-response-per-request contract,
		// so make room by dropping the oldest coalescible frame, else the
		// oldest reliable input frame.
		if i, ok := o.evictLocked(); ok {
			o.dropped.note(o.queue[i].coalesce)
			o.queue = append(o.queue[:i], o.queue[i+1:]...)
			o.queue = append(o.queue, outboundFrame{typ: t, bytes: frame, class: class, coalesce: key})
			o.cond.Signal()
			return false, nil
		}
		o.dropped.note(key)
		return true, nil
	default:
		o.dropped.note(key)
		return true, nil
	}
}

// evictLocked picks the frame a control frame may displace. Caller holds o.mu.
func (o *outboundWriter) evictLocked() (int, bool) {
	for i := range o.queue {
		if o.queue[i].class == outputCoalescible {
			return i, true
		}
	}
	for i := range o.queue {
		if o.queue[i].class == outputReliable {
			return i, true
		}
	}
	return 0, false
}

func (o *outboundWriter) run() {
	defer close(o.done)
	for {
		o.mu.Lock()
		for len(o.queue) == 0 && !o.closed {
			o.cond.Wait()
		}
		if len(o.queue) == 0 && o.closed {
			o.mu.Unlock()
			return
		}
		frame := o.queue[0]
		o.queue[0] = outboundFrame{}
		o.queue = o.queue[1:]
		o.cond.Signal()
		o.mu.Unlock()
		_, _ = writeFull(o.w, frame.bytes)
	}
}

func writeFull(w io.Writer, p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		n, err := w.Write(p)
		total += n
		p = p[n:]
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, errors.New("runtime: zero-length outbound write")
		}
	}
	return total, nil
}

func (o *outboundWriter) close() {
	o.closeMu.Do(func() {
		o.mu.Lock()
		o.closed = true
		o.queue = nil
		o.cond.Broadcast()
		o.mu.Unlock()
		<-o.done
	})
}
