package contracttest

import (
	"context"
	"crypto/sha256"
	"io"
	"sync"
	"sync/atomic"

	"github.com/anytty/anytty/shared/transport"
)

// The reference fake is an in-memory Session pair. It is test-only: the
// production adapters arrive in Phase 1 and must satisfy the same contract.
const (
	referenceStreamQueue        = 64
	referenceMaxFrameBytes      = 4 << 20
	referenceMaxMediaFrameBytes = 8 << 20
	referenceMaxBitrateBPS      = 100_000_000
)

var referenceBinding = transport.ChannelBinding{
	Kind: transport.ChannelBindingLocalUnix,
	Hash: sha256.Sum256([]byte("anytty/transport/contracttest/reference")),
}

type referenceSession struct {
	peer *referenceSession
	caps transport.Capabilities

	mu             sync.Mutex
	closed         bool
	reason         transport.CloseReason
	pendingStreams []*referenceStream
	streams        map[*referenceStream]struct{}
	pendingMedia   []*referenceMedia
	media          map[*referenceMedia]struct{}

	streamNotify chan struct{}
	mediaNotify  chan struct{}
	done         chan struct{}
	closeOnce    sync.Once
}

func newReferencePair() (*referenceSession, *referenceSession) {
	client := newReferenceSession()
	server := newReferenceSession()
	client.peer = server
	server.peer = client
	return client, server
}

func newReferenceSession() *referenceSession {
	return &referenceSession{
		caps: transport.Capabilities{
			ProtocolVersion:    1,
			ReliableStreams:    true,
			UnreliableMedia:    true,
			HalfClose:          true,
			MaxFrameBytes:      referenceMaxFrameBytes,
			MaxMediaFrameBytes: referenceMaxMediaFrameBytes,
			MaxBitrateBPS:      referenceMaxBitrateBPS,
			TransportKind:      "contracttest-reference",
		},
		streams:      make(map[*referenceStream]struct{}),
		media:        make(map[*referenceMedia]struct{}),
		streamNotify: make(chan struct{}, 1),
		mediaNotify:  make(chan struct{}, 1),
		done:         make(chan struct{}),
	}
}

func (s *referenceSession) Capabilities() transport.Capabilities {
	return s.caps
}

func (s *referenceSession) OpenStream(ctx context.Context, spec transport.StreamSpec) (transport.MessageStream, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.isClosed() {
		return nil, transport.ErrSessionClosed
	}
	local, remote := newReferenceStreamPair(s, s.peer, spec)
	if !s.registerStream(local) {
		local.abort()
		return nil, transport.ErrSessionClosed
	}
	if !s.peer.enqueueStream(remote) {
		s.unregisterStream(local)
		local.abort()
		return nil, transport.ErrSessionClosed
	}
	if s.isClosed() {
		local.abort()
		return nil, transport.ErrSessionClosed
	}
	return local, nil
}

func (s *referenceSession) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		if len(s.pendingStreams) > 0 {
			stream := s.pendingStreams[0]
			s.pendingStreams[0] = nil
			s.pendingStreams = s.pendingStreams[1:]
			s.mu.Unlock()
			return stream, nil
		}
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return nil, transport.ErrSessionClosed
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.done:
		case <-s.streamNotify:
		}
	}
}

func (s *referenceSession) OpenMedia(ctx context.Context, spec transport.MediaSpec) (transport.MediaSession, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.isClosed() {
		return nil, transport.ErrSessionClosed
	}
	local, remote := newReferenceMediaPair(s, s.peer, spec)
	if !s.registerMedia(local) {
		local.abort()
		return nil, transport.ErrSessionClosed
	}
	if !s.peer.enqueueMedia(remote) {
		s.unregisterMedia(local)
		local.abort()
		return nil, transport.ErrSessionClosed
	}
	if s.isClosed() {
		local.abort()
		return nil, transport.ErrSessionClosed
	}
	return local, nil
}

func (s *referenceSession) AcceptMedia(ctx context.Context) (transport.MediaSession, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		if len(s.pendingMedia) > 0 {
			media := s.pendingMedia[0]
			s.pendingMedia[0] = nil
			s.pendingMedia = s.pendingMedia[1:]
			s.mu.Unlock()
			return media, nil
		}
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return nil, transport.ErrSessionClosed
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.done:
		case <-s.mediaNotify:
		}
	}
}

func (s *referenceSession) PeerBinding() (transport.ChannelBinding, error) {
	return referenceBinding, nil
}

func (s *referenceSession) Stats() transport.Stats {
	return transport.Stats{
		Route:     "memory",
		Transport: "contracttest-reference",
	}
}

func (s *referenceSession) CloseWithReason(reason transport.CloseReason) error {
	if s == nil {
		return nil
	}
	if s.close(reason) && s.peer != nil {
		s.peer.close(reason)
	}
	return nil
}

func (s *referenceSession) Close() error {
	return s.CloseWithReason(transport.CloseReasonNormal)
}

func (s *referenceSession) CloseReason() transport.CloseReason {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reason
}

func (s *referenceSession) Done() <-chan struct{} {
	return s.done
}

func (s *referenceSession) close(reason transport.CloseReason) bool {
	performed := false
	s.closeOnce.Do(func() {
		performed = true

		s.mu.Lock()
		s.closed = true
		s.reason = reason
		streams := make([]*referenceStream, 0, len(s.streams))
		for stream := range s.streams {
			streams = append(streams, stream)
		}
		s.streams = nil
		s.pendingStreams = nil
		media := make([]*referenceMedia, 0, len(s.media))
		for endpoint := range s.media {
			media = append(media, endpoint)
		}
		s.media = nil
		s.pendingMedia = nil
		s.mu.Unlock()

		close(s.done)
		for _, stream := range streams {
			stream.abort()
		}
		for _, endpoint := range media {
			endpoint.abort()
		}
	})
	return performed
}

func (s *referenceSession) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *referenceSession) registerStream(stream *referenceStream) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.streams[stream] = struct{}{}
	return true
}

func (s *referenceSession) unregisterStream(stream *referenceStream) {
	s.mu.Lock()
	delete(s.streams, stream)
	s.mu.Unlock()
}

func (s *referenceSession) enqueueStream(stream *referenceStream) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	s.streams[stream] = struct{}{}
	s.pendingStreams = append(s.pendingStreams, stream)
	s.mu.Unlock()
	signal(s.streamNotify)
	return true
}

func (s *referenceSession) registerMedia(endpoint *referenceMedia) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.media[endpoint] = struct{}{}
	return true
}

func (s *referenceSession) unregisterMedia(endpoint *referenceMedia) {
	s.mu.Lock()
	delete(s.media, endpoint)
	s.mu.Unlock()
}

func (s *referenceSession) enqueueMedia(endpoint *referenceMedia) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	s.media[endpoint] = struct{}{}
	s.pendingMedia = append(s.pendingMedia, endpoint)
	s.mu.Unlock()
	signal(s.mediaNotify)
	return true
}

type streamEventKind uint8

const (
	streamEventData streamEventKind = iota
	streamEventCloseWrite
)

type streamEvent struct {
	kind streamEventKind
	data []byte
}

type referenceStream struct {
	session  *referenceSession
	peer     *referenceStream
	spec     transport.StreamSpec
	incoming chan streamEvent
	done     chan struct{}
	doneOnce sync.Once

	sendMu sync.Mutex
	mu     sync.Mutex

	writeClosed bool
	reset       bool
	remoteReset bool
	eof         bool
	closed      bool
}

func newReferenceStreamPair(localSession, remoteSession *referenceSession, spec transport.StreamSpec) (*referenceStream, *referenceStream) {
	local := newReferenceStream(localSession, spec)
	remote := newReferenceStream(remoteSession, spec)
	local.peer = remote
	remote.peer = local
	return local, remote
}

func newReferenceStream(session *referenceSession, spec transport.StreamSpec) *referenceStream {
	return &referenceStream{
		session:  session,
		spec:     cloneStreamSpec(spec),
		incoming: make(chan streamEvent, referenceStreamQueue),
		done:     make(chan struct{}),
	}
}

func (s *referenceStream) Spec() transport.StreamSpec {
	return cloneStreamSpec(s.spec)
}

func (s *referenceStream) Send(ctx context.Context, frame []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if max := s.session.caps.MaxFrameBytes; max > 0 && len(frame) > max {
		return transport.ErrFrameTooLarge
	}

	s.sendMu.Lock()
	defer s.sendMu.Unlock()

	reset, closed := s.writeClosedState()
	if reset || closed {
		return s.terminalWriteErr()
	}
	data := append([]byte(nil), frame...)
	select {
	case s.peer.incoming <- streamEvent{kind: streamEventData, data: data}:
		return nil
	case <-s.done:
		return s.terminalWriteErr()
	case <-s.peer.done:
		return s.peer.terminalWriteErr()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *referenceStream) Recv(ctx context.Context) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for {
		if err := s.readTerminal(); err != nil {
			return nil, err
		}
		select {
		case event := <-s.incoming:
			return s.handleEvent(event)
		default:
		}
		select {
		case event := <-s.incoming:
			return s.handleEvent(event)
		case <-s.done:
			select {
			case event := <-s.incoming:
				return s.handleEvent(event)
			default:
				return nil, s.readErr()
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (s *referenceStream) CloseWrite() error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()

	s.mu.Lock()
	if s.writeClosed || s.closed || s.reset || s.remoteReset {
		s.mu.Unlock()
		return nil
	}
	s.writeClosed = true
	s.mu.Unlock()

	select {
	case s.peer.incoming <- streamEvent{kind: streamEventCloseWrite}:
		return nil
	case <-s.done:
		return nil
	case <-s.peer.done:
		return nil
	}
}

func (s *referenceStream) Reset(error) error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()

	s.mu.Lock()
	if s.reset || s.closed {
		s.mu.Unlock()
		return nil
	}
	s.reset = true
	s.writeClosed = true
	s.mu.Unlock()

	s.peer.markRemoteReset()
	s.closeDone()
	return nil
}

func (s *referenceStream) Close() error {
	_ = s.CloseWrite()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()
	s.closeDone()
	return nil
}

func (s *referenceStream) abort() {
	s.mu.Lock()
	s.writeClosed = true
	s.mu.Unlock()
	s.closeDone()
}

func (s *referenceStream) closeDone() {
	s.doneOnce.Do(func() {
		close(s.done)
	})
}

func (s *referenceStream) markRemoteReset() {
	s.mu.Lock()
	s.remoteReset = true
	s.writeClosed = true
	s.mu.Unlock()
	s.closeDone()
}

func (s *referenceStream) writeClosedState() (reset, closed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reset || s.remoteReset, s.closed || s.writeClosed
}

func (s *referenceStream) terminalWriteErr() error {
	reset, closed := s.writeClosedState()
	switch {
	case reset:
		return transport.ErrStreamReset
	case s.session.isClosed():
		return transport.ErrSessionClosed
	case closed:
		return transport.ErrStreamClosed
	default:
		return transport.ErrStreamClosed
	}
}

func (s *referenceStream) readTerminal() error {
	s.mu.Lock()
	reset := s.reset || s.remoteReset
	closed := s.closed
	eof := s.eof
	s.mu.Unlock()
	switch {
	case reset:
		return transport.ErrStreamReset
	case closed:
		return transport.ErrStreamClosed
	case eof:
		return io.EOF
	default:
		return nil
	}
}

func (s *referenceStream) readErr() error {
	s.mu.Lock()
	reset := s.reset || s.remoteReset
	closed := s.closed
	eof := s.eof
	s.mu.Unlock()
	switch {
	case reset:
		return transport.ErrStreamReset
	case eof:
		return io.EOF
	case s.session.isClosed():
		return transport.ErrSessionClosed
	case closed:
		return transport.ErrStreamClosed
	default:
		return transport.ErrStreamClosed
	}
}

func (s *referenceStream) handleEvent(event streamEvent) ([]byte, error) {
	switch event.kind {
	case streamEventData:
		return event.data, nil
	case streamEventCloseWrite:
		s.mu.Lock()
		s.eof = true
		s.mu.Unlock()
		return nil, io.EOF
	default:
		return nil, transport.ErrStreamClosed
	}
}

type mediaPipe struct {
	done chan struct{}
	once sync.Once
}

type mediaQueue struct {
	mu     sync.Mutex
	frames []transport.MediaFrame
	bytes  int64
	notify chan struct{}
}

func newMediaQueue() *mediaQueue {
	return &mediaQueue{notify: make(chan struct{}, 1)}
}

func (q *mediaQueue) push(frame transport.MediaFrame) {
	q.mu.Lock()
	q.frames = append(q.frames, frame)
	q.bytes += int64(len(frame.Data))
	q.mu.Unlock()
	signal(q.notify)
}

func (q *mediaQueue) pop() (transport.MediaFrame, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.frames) == 0 {
		return transport.MediaFrame{}, false
	}
	frame := q.frames[0]
	q.frames[0] = transport.MediaFrame{}
	q.frames = q.frames[1:]
	q.bytes -= int64(len(frame.Data))
	return frame, true
}

func (q *mediaQueue) queuedBytes() uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.bytes <= 0 {
		return 0
	}
	return uint64(q.bytes)
}

type referenceMedia struct {
	session       *referenceSession
	peer          *referenceMedia
	maxFrameBytes int
	in            *mediaQueue
	out           *mediaQueue
	pipe          *mediaPipe

	mu               sync.Mutex
	stats            transport.MediaStats
	targetBitrateBPS int64
	backpressure     func(bool)
	targetBitrate    func(int64)
	keyframeRequests atomic.Uint64
}

func newReferenceMediaPair(localSession, remoteSession *referenceSession, spec transport.MediaSpec) (*referenceMedia, *referenceMedia) {
	aToB := newMediaQueue()
	bToA := newMediaQueue()
	pipe := &mediaPipe{done: make(chan struct{})}
	local := &referenceMedia{
		session:       localSession,
		maxFrameBytes: mediaLimit(localSession, spec),
		in:            bToA,
		out:           aToB,
		pipe:          pipe,
	}
	remote := &referenceMedia{
		session:       remoteSession,
		maxFrameBytes: mediaLimit(remoteSession, spec),
		in:            aToB,
		out:           bToA,
		pipe:          pipe,
	}
	local.peer = remote
	remote.peer = local
	return local, remote
}

func mediaLimit(session *referenceSession, spec transport.MediaSpec) int {
	if spec.MaxFrameBytes > 0 {
		return spec.MaxFrameBytes
	}
	return session.caps.MaxMediaFrameBytes
}

func (m *referenceMedia) SendFrame(ctx context.Context, frame transport.MediaFrame) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-m.pipe.done:
		return transport.ErrStreamClosed
	default:
	}
	if m.maxFrameBytes > 0 && len(frame.Data) > m.maxFrameBytes {
		return transport.ErrFrameTooLarge
	}
	frame.Data = append([]byte(nil), frame.Data...)
	m.out.push(frame)

	m.mu.Lock()
	m.stats.FramesSent++
	if frame.IsKeyframe {
		m.stats.KeyframesSent++
	}
	m.stats.LastFrameID = frame.FrameID
	m.mu.Unlock()
	return nil
}

func (m *referenceMedia) RecvFrame(ctx context.Context) (transport.MediaFrame, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return transport.MediaFrame{}, err
		}
		if frame, ok := m.in.pop(); ok {
			m.mu.Lock()
			if frame.IsKeyframe {
				m.stats.KeyframesRecv++
			}
			m.stats.LastFrameID = frame.FrameID
			m.mu.Unlock()
			return frame, nil
		}
		select {
		case <-m.pipe.done:
			return transport.MediaFrame{}, transport.ErrStreamClosed
		case <-m.in.notify:
		case <-ctx.Done():
			return transport.MediaFrame{}, ctx.Err()
		}
	}
}

func (m *referenceMedia) RequestKeyframe() {
	if m.peer == nil {
		return
	}
	m.peer.keyframeRequests.Add(1)
}

func (m *referenceMedia) SetBitrate(bps int64) {
	m.mu.Lock()
	m.targetBitrateBPS = bps
	m.mu.Unlock()
}

func (m *referenceMedia) OnTargetBitrate(callback func(int64)) {
	m.mu.Lock()
	m.targetBitrate = callback
	m.mu.Unlock()
}

func (m *referenceMedia) OnBackpressure(callback func(bool)) {
	m.mu.Lock()
	m.backpressure = callback
	m.mu.Unlock()
}

func (m *referenceMedia) Stats() transport.MediaStats {
	m.mu.Lock()
	stats := m.stats
	stats.TargetBitrateBPS = m.targetBitrateBPS
	m.mu.Unlock()
	stats.QueueBytes = m.out.queuedBytes()
	return stats
}

func (m *referenceMedia) Close() error {
	m.abort()
	return nil
}

func (m *referenceMedia) abort() {
	m.pipe.once.Do(func() {
		close(m.pipe.done)
	})
}

// The probe methods below are the optional MediaFeedbackProbe implementation
// used by the suite's reference self-test.

func (m *referenceMedia) EmitBackpressure(congested bool) {
	m.mu.Lock()
	callback := m.backpressure
	m.mu.Unlock()
	if callback != nil {
		callback(congested)
	}
}

func (m *referenceMedia) EmitTargetBitrate(bps int64) {
	m.mu.Lock()
	callback := m.targetBitrate
	m.mu.Unlock()
	if callback != nil {
		callback(bps)
	}
}

func (m *referenceMedia) KeyframeRequestCount() uint64 {
	return m.keyframeRequests.Load()
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
