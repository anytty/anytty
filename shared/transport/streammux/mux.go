// Package streammux multiplexes independent, bidirectional MessageStreams over
// one raw transport.Transport.
//
// The mux owns a single reader goroutine (the only caller of raw Recv) and a
// single writer goroutine (the only caller of raw Send). Callers operate on
// Stream handles; no mutex is ever held while blocking on the raw transport.
// Capabilities, PeerBinding and media are supplied by the owning adapter, not
// by the mux. Payloads are 100% opaque: streammux never imports wire/proto,
// Pion, Cloud or any business package.
package streammux

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

const (
	defaultStreamQueueItems  = 64
	defaultStreamQueueBytes  = 8 << 20
	defaultControlQueueItems = 16
	defaultControlQueueBytes = 2 << 20
	defaultSendQueue         = 16

	// PriorityControl is the minimum StreamSpec.Priority that marks a stream as
	// the reserved control stream. Control streams are never allowed to block
	// the reader and have extra queue capacity over ordinary resource streams.
	PriorityControl = 1000

	// ControlResourceKind is the recommended StreamSpec.ResourceKind for the
	// control stream. PriorityControl and this value are transport-neutral: no
	// business package name is referenced here.
	ControlResourceKind = "control"

	// controlTimeout bounds CloseWrite/Reset delivery. The raw transport itself
	// is still allowed to apply backpressure; this only prevents a control call
	// from hanging forever when the peer stops reading.
	controlTimeout = 2 * time.Second
	// closeTimeout bounds the best-effort SessionClose frame. Once it expires
	// the raw transport is closed so teardown still completes.
	closeTimeout = time.Second
)

// ErrStreamIDExhausted reports that the local half of the stream ID space has
// no free IDs left.
var ErrStreamIDExhausted = errors.New("transport/streammux: stream id exhausted")

// ErrStreamOverflow reports that a resource stream's inbound queue exceeded its
// configured bound and the stream was reset. It wraps transport.ErrStreamReset
// so callers observe an abort, never a normal EOF.
var ErrStreamOverflow = fmt.Errorf("%w: inbound queue overflow", transport.ErrStreamReset)

// OverflowPolicy selects what the reader does when an ordinary resource stream
// cannot accept another frame. Control streams always use OverflowResetStream
// semantics and terminate the session when their reserved queue is exhausted;
// the policy never applies to control.
type OverflowPolicy uint8

const (
	// OverflowResetStream retires only the slow resource stream and sends a
	// best-effort Reset to the peer. This is the default for reliable resources.
	OverflowResetStream OverflowPolicy = iota
	// OverflowDrop silently drops the new frame for droppable resources. The
	// session and sibling streams remain usable; EOF is still reset on overflow.
	OverflowDrop
)

// IDSpace partitions the 32-bit stream ID space so both endpoints may open
// streams concurrently without colliding. The two peers of one mux must use
// opposite spaces.
type IDSpace uint8

const (
	// IDSpaceLow allocates IDs in 0x00000001..0x7fffffff.
	IDSpaceLow IDSpace = iota
	// IDSpaceHigh allocates IDs in 0x80000000..0xffffffff.
	IDSpaceHigh
)

const (
	highIDFirst uint32 = 0x80000000
	lowIDFirst  uint32 = 0x00000001
	lowIDLast   uint32 = 0x7fffffff
	highIDLast  uint32 = 0xffffffff
)

// Config is supplied by the owning adapter. MaxFrameBytes is the maximum opaque
// Data payload; the adapter's transport.Capabilities.MaxFrameBytes must match.
type Config struct {
	MaxFrameBytes int

	// StreamQueueItems and StreamQueueBytes bound one ordinary resource
	// stream's inbound queue. A zero value selects the default.
	// StreamQueueBytes is raised to MaxFrameBytes when the default is used, and
	// rejected when explicitly configured below MaxFrameBytes.
	StreamQueueItems int
	StreamQueueBytes int

	// ControlPriority is the minimum StreamSpec.Priority that marks a stream as
	// control. A zero value selects PriorityControl. A control stream is also
	// recognized when StreamSpec.ResourceKind == ControlResourceKind.
	ControlPriority int

	// ControlQueueItems and ControlQueueBytes are reserved capacity added on top
	// of StreamQueueItems/StreamQueueBytes for a control stream. They let the
	// control stream absorb a short burst while a resource stream is slow, even
	// when an embedding adapter configured a very small resource queue.
	ControlQueueItems int
	ControlQueueBytes int

	// OverflowPolicy selects resource-stream behavior when its queue is full.
	// The zero value is OverflowResetStream. Control streams never block the
	// reader: exhausting their reserved capacity terminates the session.
	OverflowPolicy OverflowPolicy

	// SendQueue bounds the number of queued raw sends. Each Send call waits for
	// its own frame to reach the raw writer, so this is a concurrency bound, not
	// an unbounded buffering policy.
	SendQueue int

	// IDSpace must be opposite the peer's space.
	IDSpace IDSpace
}

// Mux is a transport-internal multiplexer. It is not a transport.Session: the
// owning adapter supplies Capabilities, PeerBinding, Stats and media behavior.
type Mux struct {
	raw transport.Transport
	cfg Config

	sendCh       chan *sendRequest
	acceptNotify chan struct{}
	done         chan struct{}

	mu      sync.Mutex
	streams map[uint32]*Stream
	pending []*Stream
	control *Stream
	nextID  uint32
	closed  bool
	closing bool
	reason  transport.CloseReason
	// reasonSet separates "no terminal reason yet" from CloseReasonUnspecified,
	// which is a legitimate observed value. A local CloseWithReason reserves its
	// reason before sending SessionClose so a concurrent peer teardown cannot
	// overwrite it with Unspecified.
	reasonSet bool
}

type sendRequest struct {
	frame  []byte
	result chan error
}

// New starts the reader and writer goroutines. The mux takes ownership of raw
// and closes it on termination.
func New(raw transport.Transport, cfg Config) (*Mux, error) {
	if raw == nil {
		return nil, errors.New("transport/streammux: nil raw transport")
	}
	if cfg.MaxFrameBytes <= 0 {
		return nil, fmt.Errorf("transport/streammux: MaxFrameBytes %d must be positive", cfg.MaxFrameBytes)
	}
	if cfg.StreamQueueItems <= 0 {
		cfg.StreamQueueItems = defaultStreamQueueItems
	}
	if cfg.StreamQueueBytes <= 0 {
		cfg.StreamQueueBytes = defaultStreamQueueBytes
		if cfg.StreamQueueBytes < cfg.MaxFrameBytes {
			cfg.StreamQueueBytes = cfg.MaxFrameBytes
		}
	}
	if cfg.StreamQueueBytes < cfg.MaxFrameBytes {
		return nil, fmt.Errorf("transport/streammux: StreamQueueBytes %d < MaxFrameBytes %d", cfg.StreamQueueBytes, cfg.MaxFrameBytes)
	}
	if cfg.ControlPriority == 0 {
		cfg.ControlPriority = PriorityControl
	}
	if cfg.ControlPriority < 0 {
		return nil, fmt.Errorf("transport/streammux: ControlPriority %d must not be negative", cfg.ControlPriority)
	}
	if cfg.ControlQueueItems <= 0 {
		cfg.ControlQueueItems = defaultControlQueueItems
	}
	if cfg.ControlQueueBytes <= 0 {
		cfg.ControlQueueBytes = defaultControlQueueBytes
	}
	if cfg.OverflowPolicy != OverflowResetStream && cfg.OverflowPolicy != OverflowDrop {
		return nil, fmt.Errorf("transport/streammux: invalid overflow policy %d", cfg.OverflowPolicy)
	}
	if cfg.SendQueue <= 0 {
		cfg.SendQueue = defaultSendQueue
	}
	if cfg.IDSpace != IDSpaceLow && cfg.IDSpace != IDSpaceHigh {
		return nil, fmt.Errorf("transport/streammux: invalid ID space %d", cfg.IDSpace)
	}

	nextID := lowIDFirst
	if cfg.IDSpace == IDSpaceHigh {
		nextID = highIDFirst
	}
	mux := &Mux{
		raw:          raw,
		cfg:          cfg,
		sendCh:       make(chan *sendRequest, cfg.SendQueue),
		acceptNotify: make(chan struct{}, 1),
		done:         make(chan struct{}),
		streams:      make(map[uint32]*Stream),
		nextID:       nextID,
	}
	go mux.runReader()
	go mux.runWriter()
	return mux, nil
}

// OpenStream allocates a local stream ID, sends the self-contained Open frame
// and returns the local endpoint. The caller's spec is cloned before it is
// encoded, so later mutation cannot affect either endpoint's Spec().
func (m *Mux) OpenStream(ctx context.Context, spec transport.StreamSpec) (transport.MessageStream, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	payload, err := encodeOpenPayload(spec)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if m.closed || m.closing {
		m.mu.Unlock()
		return nil, transport.ErrSessionClosed
	}
	id, ok := m.allocIDLocked()
	if !ok {
		m.mu.Unlock()
		return nil, ErrStreamIDExhausted
	}
	stream := newStream(m, id, spec)
	m.streams[id] = stream
	m.recordControlLocked(stream)
	m.mu.Unlock()

	if err := m.enqueue(ctx, encodeFrame(frameKindOpen, id, payload)); err != nil {
		m.removeStream(id)
		stream.failOpen(err)
		return nil, err
	}
	return stream, nil
}

// AcceptStream waits for a peer Open frame and returns the corresponding
// stream endpoint with the peer's recovered StreamSpec.
func (m *Mux) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m.mu.Lock()
		if m.closed || m.closing {
			m.mu.Unlock()
			return nil, transport.ErrSessionClosed
		}
		for len(m.pending) > 0 {
			stream := m.pending[0]
			m.pending[0] = nil
			m.pending = m.pending[1:]
			if stream.acceptable() {
				m.mu.Unlock()
				return stream, nil
			}
		}
		m.mu.Unlock()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.done:
		case <-m.acceptNotify:
		}
	}
}

// CloseWithReason sends one SessionClose frame and terminates the mux. The
// first terminal reason wins; repeated calls are no-ops.
func (m *Mux) CloseWithReason(reason transport.CloseReason) error {
	if !m.beginClose(reason) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	_ = m.enqueue(ctx, encodeSessionCloseFrame(reason))
	cancel()
	m.terminate(reason)
	return nil
}

// Close is equivalent to CloseWithReason(CloseReasonNormal).
func (m *Mux) Close() error {
	return m.CloseWithReason(transport.CloseReasonNormal)
}

// CloseReason returns Unspecified while the session is open and the terminal
// reason after Done fires.
func (m *Mux) CloseReason() transport.CloseReason {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.closed {
		return transport.CloseReasonUnspecified
	}
	return m.reason
}

// Done closes after the raw transport and every stream are terminated.
func (m *Mux) Done() <-chan struct{} {
	return m.done
}

func (m *Mux) beginClose(reason transport.CloseReason) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.closing {
		return false
	}
	m.closing = true
	if !m.reasonSet {
		m.reason = reason
		m.reasonSet = true
	}
	return true
}

// terminate is the single teardown path. The closed flag makes it idempotent
// and guarantees the first reserved or observed terminal reason wins.
func (m *Mux) terminate(reason transport.CloseReason) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.closing = true
	if !m.reasonSet {
		m.reason = reason
		m.reasonSet = true
	}
	streams := make([]*Stream, 0, len(m.streams))
	for _, stream := range m.streams {
		streams = append(streams, stream)
	}
	m.streams = nil
	m.pending = nil
	m.control = nil
	m.mu.Unlock()

	for _, stream := range streams {
		stream.terminateSession()
	}
	_ = m.raw.Close()
	close(m.done)
}

func (m *Mux) isBlocked() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed || m.closing
}

func (m *Mux) allocIDLocked() (uint32, bool) {
	if m.cfg.IDSpace == IDSpaceHigh {
		if m.nextID == 0 || m.nextID < highIDFirst {
			return 0, false
		}
		id := m.nextID
		if id == highIDLast {
			m.nextID = 0
		} else {
			m.nextID = id + 1
		}
		return id, true
	}
	if m.nextID == 0 || m.nextID > lowIDLast {
		return 0, false
	}
	id := m.nextID
	if id == lowIDLast {
		m.nextID = 0
	} else {
		m.nextID = id + 1
	}
	return id, true
}

func (m *Mux) peerIDAllowed(id uint32) bool {
	if id == 0 {
		return false
	}
	high := id >= highIDFirst
	return high == (m.cfg.IDSpace == IDSpaceLow)
}

// recordControlLocked records the first active control stream. Callers hold
// m.mu. Control identity is also stored on the Stream itself; the pointer here
// keeps the mux-level "which stream is control" fact available for diagnostics
// and future scheduling without a second spec parse.
func (m *Mux) recordControlLocked(stream *Stream) {
	if stream != nil && stream.control && m.control == nil {
		m.control = stream
	}
}

func (m *Mux) isControlSpec(spec transport.StreamSpec) bool {
	return spec.Priority >= m.cfg.ControlPriority || spec.ResourceKind == ControlResourceKind
}

func (m *Mux) removeStream(id uint32) {
	m.mu.Lock()
	if m.control != nil && m.control.id == id {
		m.control = nil
	}
	delete(m.streams, id)
	m.mu.Unlock()
}

func (m *Mux) sendData(ctx context.Context, id uint32, payload []byte) error {
	if m.isBlocked() {
		return transport.ErrSessionClosed
	}
	return m.enqueue(ctx, encodeDataFrame(id, payload))
}

func (m *Mux) sendControl(kind frameKind, id uint32, payload []byte) error {
	if m.isBlocked() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), controlTimeout)
	defer cancel()
	err := m.enqueue(ctx, encodeFrame(kind, id, payload))
	if errors.Is(err, transport.ErrSessionClosed) {
		return nil
	}
	return err
}

// enqueueResetNonBlocking is used only by the raw reader when it retires a
// resource stream. It must never wait for a send slot: the reader must stay
// responsive even when the raw writer or sendCh is congested. A dropped Reset
// is best-effort; the local stream has already been detached.
func (m *Mux) enqueueResetNonBlocking(id uint32, code resetCode) {
	if m.isBlocked() {
		return
	}
	select {
	case m.sendCh <- &sendRequest{frame: encodeResetFrame(id, code)}:
	default:
	}
}

// enqueue hands one frame to the serialized writer and waits until the raw
// transport accepted it (or the caller's context/session ended). No mutex is
// held while waiting.
func (m *Mux) enqueue(ctx context.Context, frame []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	request := &sendRequest{frame: frame, result: make(chan error, 1)}
	select {
	case m.sendCh <- request:
	case <-m.done:
		return transport.ErrSessionClosed
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-request.result:
		return err
	case <-m.done:
		return transport.ErrSessionClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// runWriter is the only caller of raw Send.
func (m *Mux) runWriter() {
	for {
		select {
		case <-m.done:
			return
		case request := <-m.sendCh:
			err := m.raw.Send(request.frame)
			if request.result != nil {
				request.result <- err
			}
			if err != nil {
				m.terminate(transport.CloseReasonUnspecified)
				return
			}
		}
	}
}

// runReader is the only caller of raw Recv.
func (m *Mux) runReader() {
	for {
		frame, err := m.raw.Recv()
		if err != nil {
			m.terminate(transport.CloseReasonUnspecified)
			return
		}
		stop, err := m.handleFrame(frame)
		if err != nil {
			m.terminate(transport.CloseReasonUnspecified)
			return
		}
		if stop {
			return
		}
	}
}

func (m *Mux) handleFrame(frame []byte) (bool, error) {
	header, payload, err := decodeFrame(frame)
	if err != nil {
		return false, err
	}
	switch header.kind {
	case frameKindOpen:
		if !m.peerIDAllowed(header.streamID) {
			return false, fmt.Errorf("%w: peer stream id %#x is outside its id space", errMalformedFrame, header.streamID)
		}
		spec, err := decodeOpenPayload(payload)
		if err != nil {
			return false, err
		}
		return false, m.handleOpen(header.streamID, spec)
	case frameKindData:
		if len(payload) > m.cfg.MaxFrameBytes {
			return false, fmt.Errorf("%w: data payload %d > %d", errMalformedFrame, len(payload), m.cfg.MaxFrameBytes)
		}
		if stream := m.lookupStream(header.streamID); stream != nil {
			switch stream.pushData(payload) {
			case pushFull:
				if stream.control {
					// Control exhaustion is a protocol-level fault: the reserved
					// capacity is deliberately finite so a peer cannot wedge the
					// reader or grow memory without bound.
					return false, fmt.Errorf("%w: control stream %#x queue overflow", errMalformedFrame, stream.id)
				}
				if m.cfg.OverflowPolicy == OverflowDrop {
					// Droppable resource: keep the session and siblings alive.
					break
				}
				stream.overflowReset()
			}
		}
		return false, nil
	case frameKindCloseWrite:
		if len(payload) != 0 {
			return false, fmt.Errorf("%w: close-write payload length %d", errMalformedFrame, len(payload))
		}
		if stream := m.lookupStream(header.streamID); stream != nil {
			if stream.pushEOF() == pushFull {
				if stream.control {
					return false, fmt.Errorf("%w: control stream %#x EOF queue overflow", errMalformedFrame, stream.id)
				}
				// EOF is not droppable even under OverflowDrop: the peer's
				// half-close must never be silently lost.
				stream.overflowReset()
			}
		}
		return false, nil
	case frameKindReset:
		code, err := decodeResetPayload(payload)
		if err != nil {
			return false, err
		}
		if stream := m.lookupStream(header.streamID); stream != nil {
			stream.peerReset(code)
		}
		return false, nil
	case frameKindSessionClose:
		reason, err := decodeSessionClosePayload(payload)
		if err != nil {
			return false, err
		}
		m.terminate(reason)
		return true, nil
	default:
		return false, fmt.Errorf("%w: unhandled kind %d", errMalformedFrame, header.kind)
	}
}

func (m *Mux) handleOpen(id uint32, spec transport.StreamSpec) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.closing {
		return nil
	}
	if _, exists := m.streams[id]; exists {
		return fmt.Errorf("%w: duplicate stream id %#x", errMalformedFrame, id)
	}
	stream := newStream(m, id, spec)
	m.streams[id] = stream
	m.recordControlLocked(stream)
	m.pending = append(m.pending, stream)
	signal(m.acceptNotify)
	return nil
}

func (m *Mux) lookupStream(id uint32) *Stream {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.streams[id]
}

// Stream is one bidirectional logical stream. It is created by Mux and exposed
// only through transport.MessageStream.
type Stream struct {
	mux      *Mux
	id       uint32
	spec     transport.StreamSpec
	control  bool
	maxItems int
	maxBytes int

	mu           sync.Mutex
	queue        []inboundItem
	queueBytes   int
	writeClosed  bool
	closed       bool
	remoteEOF    bool
	eofDelivered bool
	resetErr     error
	terminalErr  error

	notify   chan struct{}
	done     chan struct{}
	doneOnce sync.Once
}

type inboundItem struct {
	data []byte
	eof  bool
}

func newStream(mux *Mux, id uint32, spec transport.StreamSpec) *Stream {
	control := mux.isControlSpec(spec)
	maxItems := mux.cfg.StreamQueueItems
	maxBytes := mux.cfg.StreamQueueBytes
	if control {
		maxItems += mux.cfg.ControlQueueItems
		maxBytes += mux.cfg.ControlQueueBytes
	}
	return &Stream{
		mux:      mux,
		id:       id,
		spec:     cloneSpec(spec),
		control:  control,
		maxItems: maxItems,
		maxBytes: maxBytes,
		notify:   make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
}

// Spec returns a defensive copy of the opener's immutable StreamSpec.
func (s *Stream) Spec() transport.StreamSpec {
	return cloneSpec(s.spec)
}

// Send writes one opaque application message. The mux only prepends its 5-byte
// header; no payload byte is interpreted.
func (s *Stream) Send(ctx context.Context, frame []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(frame) > s.mux.cfg.MaxFrameBytes {
		return transport.ErrFrameTooLarge
	}

	s.mu.Lock()
	switch {
	case s.resetErr != nil:
		err := s.resetErr
		s.mu.Unlock()
		return err
	case s.terminalErr != nil:
		err := s.terminalErr
		s.mu.Unlock()
		return err
	case s.closed:
		s.mu.Unlock()
		return transport.ErrStreamClosed
	case s.writeClosed:
		s.mu.Unlock()
		return transport.ErrStreamClosed
	}
	s.mu.Unlock()

	return s.mux.sendData(ctx, s.id, frame)
}

// Recv returns the next complete opaque message. Queued data is always
// delivered before a session-close terminal error; CloseWrite is delivered as
// io.EOF; Reset is delivered as transport.ErrStreamReset.
func (s *Stream) Recv(ctx context.Context) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		s.mu.Lock()
		if s.resetErr != nil {
			err := s.resetErr
			s.mu.Unlock()
			return nil, err
		}
		if s.eofDelivered {
			s.mu.Unlock()
			return nil, io.EOF
		}
		if len(s.queue) > 0 {
			item := s.queue[0]
			s.queue[0] = inboundItem{}
			s.queue = s.queue[1:]
			if item.eof {
				s.eofDelivered = true
			} else {
				s.queueBytes -= len(item.data)
			}
			s.mu.Unlock()
			if item.eof {
				return nil, io.EOF
			}
			return item.data, nil
		}
		terminalErr := s.terminalErr
		closed := s.closed
		s.mu.Unlock()

		if terminalErr != nil {
			return nil, terminalErr
		}
		if closed {
			return nil, transport.ErrStreamClosed
		}

		select {
		case <-s.notify:
		case <-s.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// CloseWrite half-closes only the local direction. Already-sent frames keep
// their order, and the peer may continue sending on this stream.
func (s *Stream) CloseWrite() error {
	s.mu.Lock()
	if s.writeClosed || s.closed || s.resetErr != nil || s.terminalErr != nil {
		s.mu.Unlock()
		return nil
	}
	s.writeClosed = true
	s.mu.Unlock()
	return s.mux.sendControl(frameKindCloseWrite, s.id, nil)
}

// Reset aborts this stream. The peer observes transport.ErrStreamReset, never
// io.EOF; the session and sibling streams stay usable.
func (s *Stream) Reset(cause error) error {
	code := resetCodeForError(cause)
	resetErr := transport.ErrStreamReset
	if cause != nil {
		resetErr = fmt.Errorf("%w: %v", transport.ErrStreamReset, cause)
	}

	s.mu.Lock()
	if s.resetErr != nil || s.closed {
		s.mu.Unlock()
		return nil
	}
	s.resetErr = resetErr
	s.writeClosed = true
	s.queue = nil
	s.queueBytes = 0
	s.mu.Unlock()

	s.mux.removeStream(s.id)
	s.closeDone()
	return s.mux.sendControl(frameKindReset, s.id, []byte{byte(code)})
}

// Close gracefully half-closes the stream and releases local resources.
func (s *Stream) Close() error {
	_ = s.CloseWrite()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	s.mux.removeStream(s.id)
	s.closeDone()
	return nil
}

func (s *Stream) acceptable() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resetErr == nil && !s.closed && s.terminalErr == nil
}

func (s *Stream) pushBlockedLocked() bool {
	return s.closed || s.remoteEOF || s.eofDelivered || s.resetErr != nil || s.terminalErr != nil
}

type pushOutcome uint8

const (
	pushAccepted pushOutcome = iota
	pushClosed
	pushFull
)

// pushData never blocks the single raw reader. A resource stream that fills its
// queue is retired and reset by the caller; a control stream uses its reserved
// capacity and terminates the session if even that is exhausted. Closing or
// resetting the stream simply makes subsequent pushes no-ops.
func (s *Stream) pushData(payload []byte) pushOutcome {
	size := len(payload)
	s.mu.Lock()
	if s.pushBlockedLocked() {
		s.mu.Unlock()
		return pushClosed
	}
	if len(s.queue) < s.maxItems && s.queueBytes+size <= s.maxBytes {
		// The raw transport transfers ownership of frame bytes to the mux, so
		// the payload subslice can be queued without another copy.
		s.queue = append(s.queue, inboundItem{data: payload})
		s.queueBytes += size
		s.mu.Unlock()
		signal(s.notify)
		return pushAccepted
	}
	s.mu.Unlock()
	return pushFull
}

// pushEOF is likewise non-blocking. EOF is not droppable, so a full resource
// queue resets that stream while a full control queue is a session fault.
func (s *Stream) pushEOF() pushOutcome {
	s.mu.Lock()
	if s.pushBlockedLocked() {
		s.mu.Unlock()
		return pushClosed
	}
	if len(s.queue) < s.maxItems {
		s.queue = append(s.queue, inboundItem{eof: true})
		s.remoteEOF = true
		s.mu.Unlock()
		signal(s.notify)
		return pushAccepted
	}
	s.mu.Unlock()
	return pushFull
}

// overflowReset retires only this stream after its queue overflowed. It marks
// the local endpoint first, then queues a Reset frame with a non-blocking send
// so the reader can never deadlock on a full sendCh. If the send queue is full
// the Reset is dropped; the local stream is already detached and further peer
// data for it is ignored without involving the reader or sibling streams.
func (s *Stream) overflowReset() {
	s.mu.Lock()
	if s.resetErr != nil || s.closed || s.terminalErr != nil {
		s.mu.Unlock()
		return
	}
	s.resetErr = ErrStreamOverflow
	s.writeClosed = true
	s.queue = nil
	s.queueBytes = 0
	s.mu.Unlock()

	s.mux.removeStream(s.id)
	s.closeDone()
	s.mux.enqueueResetNonBlocking(s.id, resetCodeOverflow)
}

func (s *Stream) peerReset(code resetCode) {
	resetErr := fmt.Errorf("%w: peer reset code %d (%s)", transport.ErrStreamReset, code, code)
	s.mu.Lock()
	if s.resetErr == nil {
		s.resetErr = resetErr
	}
	s.writeClosed = true
	s.queue = nil
	s.queueBytes = 0
	s.mu.Unlock()

	s.mux.removeStream(s.id)
	s.closeDone()
}

func (s *Stream) terminateSession() {
	s.mu.Lock()
	if s.terminalErr == nil && s.resetErr == nil {
		s.terminalErr = transport.ErrSessionClosed
	}
	s.mu.Unlock()
	s.closeDone()
}

func (s *Stream) failOpen(err error) {
	s.mu.Lock()
	if s.terminalErr == nil {
		s.terminalErr = err
	}
	s.mu.Unlock()
	s.closeDone()
}

func (s *Stream) closeDone() {
	s.doneOnce.Do(func() {
		close(s.done)
	})
}

func cloneSpec(spec transport.StreamSpec) transport.StreamSpec {
	clone := spec
	clone.OpaqueToken = append([]byte(nil), spec.OpaqueToken...)
	if spec.Metadata != nil {
		clone.Metadata = make(map[string]string, len(spec.Metadata))
		for key, value := range spec.Metadata {
			clone.Metadata[key] = value
		}
	}
	return clone
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
