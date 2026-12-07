package datachannel

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/shared/transport"
)

// The media wire format is intentionally self-contained. ATMF v1 (Phase 1)
// carried exactly one complete frame per media-channel message and is retained
// for decoding compatibility with older adapters. New sessions send ATMF v2
// fragments (media_v2.go), which support frames larger than one message while
// never surfacing a partial frame to the decoder.
//
// ATMF v1 frame message layout (all integers big-endian):
//
//	[0:4]   magic "ATMF"
//	[4]     version (1)
//	[5]     message type (1=frame, 2=keyframe request, 3=target bitrate)
//	[6]     track
//	[7]     keyframe (0/1)
//	[8:12]  application flags (uint32)
//	[12:20] frame id (uint64)
//	[20:28] timestamp UnixNano (int64; 0 means zero time)
//	[28:30] codec length (uint16)
//	[30:34] payload length (uint32)
//	[34:..] codec bytes followed by exactly payload-length frame bytes
//
// Keyframe-request messages carry no codec/payload. Target-bitrate messages
// carry one 8-byte int64 payload. Both are control messages on the same
// unordered media channel; they are never returned as MediaFrames.
const (
	mediaMagic = "ATMF"

	mediaMessageFrame         uint8 = 1
	mediaMessageKeyframe      uint8 = 2
	mediaMessageTargetBitrate uint8 = 3

	// mediaMessageFragment is an internal envelope kind for one decoded ATMF v2
	// frame fragment. It is never written to the wire.
	mediaMessageFragment uint8 = 4
)

const (
	// mediaMaxMessageBytes is the largest single media DataChannel message. It
	// matches the raw datachannel transport's wire frame ceiling.
	mediaMaxMessageBytes = maxLogicalFrameSize

	mediaBackpressureHigh = 512 << 10
)

// Stable errors for dropped/invalid media messages. RecvFrame never returns a
// malformed or incomplete message as a frame; the concrete MediaSession
// exposes the most recent drop through LastDropError and counts it in
// MediaStats.FramesDropped.
var (
	ErrMalformedMediaFrame  = errors.New("transport/datachannel: malformed media frame")
	ErrMediaQueueFull       = errors.New("transport/datachannel: media queue full")
	ErrMediaFrameStale      = errors.New("transport/datachannel: stale media frame")
	ErrMediaFrameIncomplete = errors.New("transport/datachannel: incomplete media frame")
)

type mediaEnvelope struct {
	kind       uint8
	frame      transport.MediaFrame
	fragment   mediaFragment
	bitrateBPS int64
}

func validMediaTrack(track transport.MediaTrack) bool {
	switch track {
	case transport.MediaTrackVideo, transport.MediaTrackAudio, transport.MediaTrackCursor:
		return true
	default:
		return false
	}
}

// encodeMediaFrameV1 produces a Phase 1 one-message frame. New sessions never
// send it, but tests and peers that still negotiate v1 keep a known-good
// encoder until the Phase 4 cleanup.
func encodeMediaFrameV1(frame transport.MediaFrame, maxMessageBytes int) ([]byte, error) {
	if !validMediaTrack(frame.Track) {
		return nil, fmt.Errorf("%w: invalid track %d", ErrMalformedMediaFrame, frame.Track)
	}
	if len(frame.Codec) > math.MaxUint16 {
		return nil, fmt.Errorf("%w: codec length %d", ErrMalformedMediaFrame, len(frame.Codec))
	}
	total := mediaV1HeaderSize + len(frame.Codec) + len(frame.Data)
	if maxMessageBytes > 0 && total > maxMessageBytes {
		return nil, transport.ErrFrameTooLarge
	}

	message := make([]byte, mediaV1HeaderSize, total)
	copy(message[0:4], mediaMagic)
	message[4] = mediaVersionV1
	message[5] = mediaMessageFrame
	message[6] = byte(frame.Track)
	if frame.IsKeyframe {
		message[7] = 1
	}
	binary.BigEndian.PutUint32(message[8:12], frame.Flags)
	binary.BigEndian.PutUint64(message[12:20], frame.FrameID)
	var timestampNanos int64
	if !frame.Timestamp.IsZero() {
		timestampNanos = frame.Timestamp.UnixNano()
	}
	binary.BigEndian.PutUint64(message[20:28], uint64(timestampNanos))
	binary.BigEndian.PutUint16(message[28:30], uint16(len(frame.Codec)))
	binary.BigEndian.PutUint32(message[30:34], uint32(len(frame.Data)))
	message = append(message, frame.Codec...)
	message = append(message, frame.Data...)
	return message, nil
}

// decodeMediaMessage accepts both ATMF v1 and ATMF v2. The v1 path returns a
// complete frame; the v2 path returns a fragment that only the reassembler may
// turn into a complete frame.
func decodeMediaMessage(message []byte, maxFrameBytes int) (mediaEnvelope, error) {
	if len(message) < 5 {
		return mediaEnvelope{}, fmt.Errorf("%w: short message %d", ErrMalformedMediaFrame, len(message))
	}
	if string(message[0:4]) != mediaMagic {
		return mediaEnvelope{}, fmt.Errorf("%w: bad magic %x", ErrMalformedMediaFrame, message[0:4])
	}
	switch message[4] {
	case mediaVersionV1:
		return decodeMediaV1(message, maxFrameBytes)
	case mediaVersionV2:
		return decodeMediaV2(message, maxFrameBytes)
	default:
		return mediaEnvelope{}, fmt.Errorf("%w: unsupported version %d", ErrMalformedMediaFrame, message[4])
	}
}

func decodeMediaV1(message []byte, maxFrameBytes int) (mediaEnvelope, error) {
	if len(message) < mediaV1HeaderSize {
		return mediaEnvelope{}, fmt.Errorf("%w: short message %d < %d", ErrMalformedMediaFrame, len(message), mediaV1HeaderSize)
	}
	kind := message[5]
	codecLength := int(binary.BigEndian.Uint16(message[28:30]))
	payloadLength64 := uint64(binary.BigEndian.Uint32(message[30:34]))
	remaining := len(message) - mediaV1HeaderSize
	if codecLength > remaining {
		return mediaEnvelope{}, fmt.Errorf("%w: codec length %d exceeds message", ErrMalformedMediaFrame, codecLength)
	}
	if payloadLength64 != uint64(remaining-codecLength) {
		return mediaEnvelope{}, fmt.Errorf(
			"%w: payload length %d does not match message length %d",
			ErrMalformedMediaFrame, payloadLength64, len(message),
		)
	}
	payloadLength := int(payloadLength64)

	switch kind {
	case mediaMessageFrame:
		if maxFrameBytes > 0 && payloadLength > maxFrameBytes {
			return mediaEnvelope{}, fmt.Errorf("%w: payload %d > %d", ErrMalformedMediaFrame, payloadLength, maxFrameBytes)
		}
		track := transport.MediaTrack(message[6])
		if !validMediaTrack(track) {
			return mediaEnvelope{}, fmt.Errorf("%w: invalid track %d", ErrMalformedMediaFrame, track)
		}
		if message[7] > 1 {
			return mediaEnvelope{}, fmt.Errorf("%w: invalid keyframe flag %d", ErrMalformedMediaFrame, message[7])
		}
		data := make([]byte, payloadLength)
		copy(data, message[mediaV1HeaderSize+codecLength:])
		timestamp := mediaTimestampFromNanos(int64(binary.BigEndian.Uint64(message[20:28])))
		return mediaEnvelope{
			kind: kind,
			frame: transport.MediaFrame{
				Track:      track,
				FrameID:    binary.BigEndian.Uint64(message[12:20]),
				Codec:      string(message[mediaV1HeaderSize : mediaV1HeaderSize+codecLength]),
				IsKeyframe: message[7] == 1,
				Flags:      binary.BigEndian.Uint32(message[8:12]),
				Timestamp:  timestamp,
				Data:       data,
			},
		}, nil
	case mediaMessageKeyframe:
		if codecLength != 0 || payloadLength != 0 {
			return mediaEnvelope{}, fmt.Errorf("%w: keyframe request carries payload", ErrMalformedMediaFrame)
		}
		return mediaEnvelope{kind: kind}, nil
	case mediaMessageTargetBitrate:
		if codecLength != 0 || payloadLength != 8 {
			return mediaEnvelope{}, fmt.Errorf("%w: invalid target bitrate payload length %d", ErrMalformedMediaFrame, payloadLength)
		}
		return mediaEnvelope{
			kind:       kind,
			bitrateBPS: int64(binary.BigEndian.Uint64(message[mediaV1HeaderSize:])),
		}, nil
	default:
		return mediaEnvelope{}, fmt.Errorf("%w: unknown message type %d", ErrMalformedMediaFrame, kind)
	}
}

// MediaSession implements transport.MediaSession over one unordered
// transport.MediaChannel. SendFrame emits ATMF v2 fragments; incoming v1
// frames and v2 fragments are reassembled into complete frames before they are
// queued. Malformed messages and incomplete frames are dropped and never
// surface as partial frames.
//
// Feedback:
//   - RequestKeyframe and SetBitrate send explicit control messages on the same
//     media channel, so the peer observes them deterministically.
//   - OnBackpressure is driven by the channel BufferedAmount on send, and can
//     also be injected through EmitBackpressure for transports/tests that do
//     not expose a deterministic congestion signal yet.
//   - OnTargetBitrate is invoked for received target-bitrate feedback and can
//     be injected through EmitTargetBitrate.
//   - OnKeyframeRequest optionally forwards peer keyframe recovery requests to
//     the local capture/encoder side.
//
// The concrete type implements the optional contracttest.MediaFeedbackProbe, so
// the full media feedback contract runs for datachannel sessions.
type MediaSession struct {
	channel         transport.MediaChannel
	maxFrameBytes   int
	maxMessageBytes int
	queue           *mediaQueue

	reassemblyMu sync.Mutex
	reassembler  mediaReassembler
	sendEpoch    uint32

	notify           chan struct{}
	done             chan struct{}
	terminateOnce    sync.Once
	channelCloseOnce sync.Once
	closeErr         error

	mu                sync.Mutex
	closed            bool
	stats             transport.MediaStats
	targetBitrateBPS  int64
	backpressured     bool
	onBackpressure    func(bool)
	onTargetBitrate   func(int64)
	onKeyframeRequest func()
	lastDropErr       error

	keyframeRequests atomic.Uint64
}

var _ transport.MediaSession = (*MediaSession)(nil)

func newMediaSession(channel transport.MediaChannel, maxMessageBytes int) *MediaSession {
	if maxMessageBytes <= 0 {
		maxMessageBytes = mediaMaxMessageBytes
	}
	session := &MediaSession{
		channel:         channel,
		maxFrameBytes:   mediaMaxFrameBytes,
		maxMessageBytes: maxMessageBytes,
		queue:           newMediaQueue(maxMessageBytes),
		notify:          make(chan struct{}, 1),
		done:            make(chan struct{}),
	}
	if channel == nil {
		session.closed = true
		close(session.done)
		return session
	}
	channel.SetMessageHandler(session.handleMessage)
	channel.SetCloseHandler(session.handleClose)
	return session
}

func (m *MediaSession) handleMessage(message []byte) {
	if m == nil {
		return
	}
	if len(message) > m.maxMessageBytes {
		m.recordDrop(fmt.Errorf("%w: message %d > %d", ErrMalformedMediaFrame, len(message), m.maxMessageBytes))
		return
	}
	envelope, err := decodeMediaMessage(message, m.maxFrameBytes)
	if err != nil {
		m.recordDrop(err)
		return
	}
	switch envelope.kind {
	case mediaMessageFrame:
		m.enqueue(envelope.frame)
	case mediaMessageFragment:
		m.acceptFragment(envelope.fragment)
	case mediaMessageKeyframe:
		m.keyframeRequests.Add(1)
		m.mu.Lock()
		callback := m.onKeyframeRequest
		m.mu.Unlock()
		if callback != nil {
			callback()
		}
	case mediaMessageTargetBitrate:
		m.applyTargetBitrate(envelope.bitrateBPS)
	}
}

func (m *MediaSession) acceptFragment(fragment mediaFragment) {
	m.reassemblyMu.Lock()
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		m.reassemblyMu.Unlock()
		return
	}
	result := m.reassembler.push(fragment, m.maxFrameBytes)
	m.reassemblyMu.Unlock()

	if result.droppedFrames > 0 || result.dropErr != nil {
		dropped := result.droppedFrames
		if dropped == 0 && result.dropErr != nil {
			dropped = 1
		}
		m.recordDrops(dropped, result.dropErr)
	}
	if result.complete {
		m.enqueue(result.frame)
	}
}

func (m *MediaSession) recordDrop(err error) {
	m.recordDrops(1, err)
}

func (m *MediaSession) recordDrops(count int, err error) {
	if count <= 0 && err == nil {
		return
	}
	if count < 0 {
		count = 0
	}
	m.mu.Lock()
	m.stats.FramesDropped += uint64(count)
	if err != nil {
		m.lastDropErr = err
	}
	m.mu.Unlock()
}

// enqueue adds one complete frame to the target-latency queue. Queue policy
// decisions that request a keyframe are executed after all locks are released.
func (m *MediaSession) enqueue(frame transport.MediaFrame) {
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return
	}
	drop := m.queue.push(frame)
	m.applyQueueDrop(drop)
	signalMedia(m.notify)
}

func (m *MediaSession) applyQueueDrop(drop mediaQueueDrop) {
	if drop.frames > 0 {
		m.recordDrops(drop.frames, drop.err)
	}
	if drop.requestKeyframe {
		m.RequestKeyframe()
	}
}

// SendFrame sends one complete frame as ATMF v2 fragments, each no larger than
// the negotiated media-channel message ceiling. Data is copied into the wire
// messages; callers may reuse their buffer after return. FramesSent and
// KeyframesSent are incremented exactly once after every fragment is accepted.
func (m *MediaSession) SendFrame(ctx context.Context, frame transport.MediaFrame) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	closed := m.closed
	epoch := m.sendEpoch
	m.mu.Unlock()
	if closed {
		return transport.ErrStreamClosed
	}
	messages, err := encodeMediaFrameV2Fragments(frame, m.maxMessageBytes, m.maxFrameBytes, epoch)
	if err != nil {
		return err
	}
	for _, message := range messages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := m.channel.Send(message); err != nil {
			return err
		}
	}

	m.mu.Lock()
	m.stats.FramesSent++
	if frame.IsKeyframe {
		m.stats.KeyframesSent++
	}
	m.stats.LastFrameID = frame.FrameID
	m.mu.Unlock()
	m.observeBackpressure()
	return nil
}

// RecvFrame returns only complete frames. Incomplete, malformed and
// target-latency-expired data is dropped, counted, and skipped; it is never
// returned as a truncated or stale frame.
func (m *MediaSession) RecvFrame(ctx context.Context) (transport.MediaFrame, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return transport.MediaFrame{}, err
		}
		m.mu.Lock()
		closed := m.closed
		m.mu.Unlock()
		if closed {
			return transport.MediaFrame{}, transport.ErrStreamClosed
		}

		frame, ok, drop := m.queue.pop()
		m.applyQueueDrop(drop)
		if ok {
			m.mu.Lock()
			if frame.IsKeyframe {
				m.stats.KeyframesRecv++
			}
			m.stats.LastFrameID = frame.FrameID
			m.mu.Unlock()
			return frame, nil
		}

		select {
		case <-m.notify:
		case <-m.done:
		case <-ctx.Done():
			return transport.MediaFrame{}, ctx.Err()
		}
	}
}

// SetTargetLatency configures the frame-age budget used by the receive queue.
// The default is 120ms; a non-positive value disables age-based dropping while
// the count/byte bounds remain enforced.
func (m *MediaSession) SetTargetLatency(latency time.Duration) {
	if m == nil || m.queue == nil {
		return
	}
	m.queue.setTargetLatency(latency)
}

// SetSendEpoch updates the epoch stamped on subsequent SendFrame fragments.
// Adapters call it when the encoder restarts and frame IDs may reset; the first
// fragment with the new epoch makes the peer drop incomplete frames from the
// old epoch. It has no effect on fragments already sent.
func (m *MediaSession) SetSendEpoch(epoch uint32) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.sendEpoch = epoch
	m.mu.Unlock()
}

// RequestKeyframe asks the peer to emit a keyframe. The request is a control
// message on the same media channel; it is best-effort and never blocks on a
// local lock held by the caller.
func (m *MediaSession) RequestKeyframe() {
	if m == nil {
		return
	}
	m.sendControl(encodeMediaControlV2(mediaMessageKeyframe, nil))
}

// SetBitrate records the local target bitrate and notifies the peer over the
// media channel. The peer's OnTargetBitrate callback observes the value.
func (m *MediaSession) SetBitrate(bps int64) {
	if m == nil {
		return
	}
	if bps < 0 {
		bps = 0
	}
	m.mu.Lock()
	m.targetBitrateBPS = bps
	m.mu.Unlock()
	payload := make([]byte, 8)
	binary.BigEndian.PutUint64(payload, uint64(bps))
	m.sendControl(encodeMediaControlV2(mediaMessageTargetBitrate, payload))
}

func (m *MediaSession) OnTargetBitrate(callback func(bps int64)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.onTargetBitrate = callback
	m.mu.Unlock()
}

func (m *MediaSession) OnBackpressure(callback func(congested bool)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.onBackpressure = callback
	m.mu.Unlock()
}

// OnKeyframeRequest registers a callback invoked when the peer requests a
// keyframe. It is optional: requests are still counted in
// KeyframeRequestCount. The callback runs on the media channel reader and must
// not block; production adapters forward it to the capture/encoder side.
func (m *MediaSession) OnKeyframeRequest(callback func()) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.onKeyframeRequest = callback
	m.mu.Unlock()
}

func (m *MediaSession) Stats() transport.MediaStats {
	if m == nil {
		return transport.MediaStats{}
	}
	m.mu.Lock()
	stats := m.stats
	stats.TargetBitrateBPS = m.targetBitrateBPS
	m.mu.Unlock()
	if m.channel != nil {
		stats.QueueBytes = m.channel.BufferedAmount()
	}
	if m.queue != nil {
		stats.QueueBytes += uint64(m.queue.queuedBytes())
	}
	return stats
}

func (m *MediaSession) Close() error {
	if m == nil {
		return nil
	}
	// Finish the local state transition before closing the underlying channel:
	// channel implementations may invoke the close handler synchronously, and
	// that handler must not re-enter the same sync.Once.
	m.terminate()
	m.channelCloseOnce.Do(func() {
		if m.channel != nil {
			m.closeErr = m.channel.Close()
		}
	})
	return m.closeErr
}

// LastDropError returns the most recent malformed/dropped media message. It
// wraps ErrMalformedMediaFrame, ErrMediaQueueFull, ErrMediaFrameStale or
// ErrMediaFrameIncomplete; callers use errors.Is.
func (m *MediaSession) LastDropError() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastDropErr
}

// KeyframeRequestCount reports how many keyframe requests this endpoint has
// received. It is the optional contracttest.MediaFeedbackProbe hook.
func (m *MediaSession) KeyframeRequestCount() uint64 {
	if m == nil {
		return 0
	}
	return m.keyframeRequests.Load()
}

// EmitBackpressure injects a deterministic congestion transition. WebRTC's
// media DataChannel exposes no peer congestion signal yet; Phase 3 can wire
// real feedback through this same callback path.
func (m *MediaSession) EmitBackpressure(congested bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.backpressured = congested
	callback := m.onBackpressure
	m.mu.Unlock()
	if callback != nil {
		callback(congested)
	}
}

// EmitTargetBitrate injects target-bitrate feedback as if it arrived from the
// peer. It is the optional contracttest.MediaFeedbackProbe hook.
func (m *MediaSession) EmitTargetBitrate(bps int64) {
	if m == nil {
		return
	}
	m.applyTargetBitrate(bps)
}

func (m *MediaSession) applyTargetBitrate(bps int64) {
	if bps < 0 {
		bps = 0
	}
	m.mu.Lock()
	m.targetBitrateBPS = bps
	callback := m.onTargetBitrate
	m.mu.Unlock()
	if callback != nil {
		callback(bps)
	}
}

func (m *MediaSession) sendControl(message []byte) {
	if m == nil || m.channel == nil {
		return
	}
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return
	}
	_ = m.channel.Send(message)
}

func (m *MediaSession) observeBackpressure() {
	if m == nil || m.channel == nil {
		return
	}
	congested := m.channel.BufferedAmount() > mediaBackpressureHigh
	m.mu.Lock()
	if congested == m.backpressured {
		m.mu.Unlock()
		return
	}
	m.backpressured = congested
	callback := m.onBackpressure
	m.mu.Unlock()
	if callback != nil {
		callback(congested)
	}
}

func (m *MediaSession) handleClose() {
	if m == nil {
		return
	}
	m.terminate()
}

func (m *MediaSession) terminate() {
	m.terminateOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		m.reassemblyMu.Lock()
		m.reassembler.reset()
		m.reassemblyMu.Unlock()
		m.queue.reset()
		close(m.done)
	})
}

func signalMedia(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
