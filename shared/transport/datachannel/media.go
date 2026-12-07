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

// The media wire format is intentionally self-contained so every media-channel
// message carries exactly one complete frame (Phase 1). No frame is ever split
// across messages; a short or length-mismatched message is dropped instead of
// being presented to the decoder as a partial frame.
//
// Frame message layout (all integers big-endian):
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
	mediaMagic   = "ATMF"
	mediaVersion = 1

	mediaMessageFrame         uint8 = 1
	mediaMessageKeyframe      uint8 = 2
	mediaMessageTargetBitrate uint8 = 3
)

// mediaHeaderSize is the fixed part of every media-channel message.
const mediaHeaderSize = 4 + 1 + 1 + 1 + 1 + 4 + 8 + 8 + 2 + 4

const (
	// mediaMaxMessageBytes is the largest single media DataChannel message. It
	// matches the raw datachannel transport's wire frame ceiling.
	mediaMaxMessageBytes = maxLogicalFrameSize

	mediaQueueItems       = 64
	mediaQueueBytesMin    = 8 << 20
	mediaBackpressureHigh = 512 << 10
)

// Stable errors for dropped/invalid media messages. RecvFrame never returns a
// malformed message as a frame; the concrete MediaSession exposes the most
// recent drop through LastDropError and counts it in MediaStats.FramesDropped.
var (
	ErrMalformedMediaFrame = errors.New("transport/datachannel: malformed media frame")
	ErrMediaQueueFull      = errors.New("transport/datachannel: media queue full")
)

type mediaEnvelope struct {
	kind       uint8
	frame      transport.MediaFrame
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

func encodeMediaFrame(frame transport.MediaFrame, maxMessageBytes int) ([]byte, error) {
	if !validMediaTrack(frame.Track) {
		return nil, fmt.Errorf("%w: invalid track %d", ErrMalformedMediaFrame, frame.Track)
	}
	if len(frame.Codec) > math.MaxUint16 {
		return nil, fmt.Errorf("%w: codec length %d", ErrMalformedMediaFrame, len(frame.Codec))
	}
	total := mediaHeaderSize + len(frame.Codec) + len(frame.Data)
	if maxMessageBytes > 0 && total > maxMessageBytes {
		return nil, transport.ErrFrameTooLarge
	}

	message := make([]byte, mediaHeaderSize, total)
	copy(message[0:4], mediaMagic)
	message[4] = mediaVersion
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

func encodeMediaControl(kind uint8, payload []byte) []byte {
	message := make([]byte, mediaHeaderSize, mediaHeaderSize+len(payload))
	copy(message[0:4], mediaMagic)
	message[4] = mediaVersion
	message[5] = kind
	binary.BigEndian.PutUint32(message[30:34], uint32(len(payload)))
	return append(message, payload...)
}

func encodeMediaKeyframeRequest() []byte {
	return encodeMediaControl(mediaMessageKeyframe, nil)
}

func encodeMediaTargetBitrate(bps int64) []byte {
	payload := make([]byte, 8)
	binary.BigEndian.PutUint64(payload, uint64(bps))
	return encodeMediaControl(mediaMessageTargetBitrate, payload)
}

func decodeMediaMessage(message []byte, maxFrameBytes int) (mediaEnvelope, error) {
	if len(message) < mediaHeaderSize {
		return mediaEnvelope{}, fmt.Errorf("%w: short message %d < %d", ErrMalformedMediaFrame, len(message), mediaHeaderSize)
	}
	if string(message[0:4]) != mediaMagic {
		return mediaEnvelope{}, fmt.Errorf("%w: bad magic %x", ErrMalformedMediaFrame, message[0:4])
	}
	if message[4] != mediaVersion {
		return mediaEnvelope{}, fmt.Errorf("%w: unsupported version %d", ErrMalformedMediaFrame, message[4])
	}
	kind := message[5]
	codecLength := int(binary.BigEndian.Uint16(message[28:30]))
	payloadLength64 := uint64(binary.BigEndian.Uint32(message[30:34]))
	remaining := len(message) - mediaHeaderSize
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
		copy(data, message[mediaHeaderSize+codecLength:])
		var timestamp time.Time
		if nanos := int64(binary.BigEndian.Uint64(message[20:28])); nanos != 0 {
			timestamp = time.Unix(0, nanos).UTC()
		}
		return mediaEnvelope{
			kind: kind,
			frame: transport.MediaFrame{
				Track:      track,
				FrameID:    binary.BigEndian.Uint64(message[12:20]),
				Codec:      string(message[mediaHeaderSize : mediaHeaderSize+codecLength]),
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
			bitrateBPS: int64(binary.BigEndian.Uint64(message[mediaHeaderSize:])),
		}, nil
	default:
		return mediaEnvelope{}, fmt.Errorf("%w: unknown message type %d", ErrMalformedMediaFrame, kind)
	}
}

// MediaSession implements transport.MediaSession over one unordered
// transport.MediaChannel. Every received message is decoded as one complete
// frame; malformed or length-mismatched messages are dropped and never surface
// as partial frames.
//
// Feedback:
//   - RequestKeyframe and SetBitrate send explicit control messages on the same
//     media channel, so the peer observes them deterministically.
//   - OnBackpressure is driven by the channel BufferedAmount on send, and can
//     also be injected through EmitBackpressure for transports/tests that do
//     not expose a deterministic congestion signal yet.
//   - OnTargetBitrate is invoked for received target-bitrate feedback and can
//     be injected through EmitTargetBitrate.
//
// The concrete type implements the optional contracttest.MediaFeedbackProbe, so
// the full media feedback contract runs for datachannel sessions.
type MediaSession struct {
	channel         transport.MediaChannel
	maxFrameBytes   int
	maxMessageBytes int
	queueItems      int
	queueBytes      int

	notify           chan struct{}
	done             chan struct{}
	terminateOnce    sync.Once
	channelCloseOnce sync.Once
	closeErr         error

	mu               sync.Mutex
	queue            []transport.MediaFrame
	queuedBytes      int
	closed           bool
	stats            transport.MediaStats
	targetBitrateBPS int64
	backpressured    bool
	onBackpressure   func(bool)
	onTargetBitrate  func(int64)
	lastDropErr      error

	keyframeRequests atomic.Uint64
}

var _ transport.MediaSession = (*MediaSession)(nil)

func newMediaSession(channel transport.MediaChannel, maxMessageBytes int) *MediaSession {
	if maxMessageBytes <= 0 {
		maxMessageBytes = mediaMaxMessageBytes
	}
	maxFrameBytes := maxMessageBytes - mediaHeaderSize
	if maxFrameBytes < 0 {
		maxFrameBytes = 0
	}
	queueBytes := max(mediaQueueBytesMin, maxMessageBytes)
	session := &MediaSession{
		channel:         channel,
		maxFrameBytes:   maxFrameBytes,
		maxMessageBytes: maxMessageBytes,
		queueItems:      mediaQueueItems,
		queueBytes:      queueBytes,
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
	case mediaMessageKeyframe:
		m.keyframeRequests.Add(1)
	case mediaMessageTargetBitrate:
		m.applyTargetBitrate(envelope.bitrateBPS)
	}
}

func (m *MediaSession) recordDrop(err error) {
	m.mu.Lock()
	m.stats.FramesDropped++
	m.lastDropErr = err
	m.mu.Unlock()
}

func (m *MediaSession) enqueue(frame transport.MediaFrame) {
	size := len(frame.Data)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	for len(m.queue) >= m.queueItems || (m.queuedBytes+size > m.queueBytes && len(m.queue) > 0) {
		dropped := m.queue[0]
		m.queue[0] = transport.MediaFrame{}
		m.queue = m.queue[1:]
		m.queuedBytes -= len(dropped.Data)
		m.stats.FramesDropped++
		m.lastDropErr = ErrMediaQueueFull
	}
	m.queue = append(m.queue, frame)
	m.queuedBytes += size
	m.mu.Unlock()
	signalMedia(m.notify)
}

// SendFrame sends one complete frame in one media-channel message. Data is
// copied into the wire message; callers may reuse their buffer after return.
func (m *MediaSession) SendFrame(ctx context.Context, frame transport.MediaFrame) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	message, err := encodeMediaFrame(frame, m.maxMessageBytes)
	if err != nil {
		return err
	}
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return transport.ErrStreamClosed
	}
	if err := m.channel.Send(message); err != nil {
		return err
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

// RecvFrame returns only complete frames. Missing/incomplete data is dropped,
// counted, and skipped; it is never returned as a truncated frame.
func (m *MediaSession) RecvFrame(ctx context.Context) (transport.MediaFrame, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return transport.MediaFrame{}, err
		}
		m.mu.Lock()
		if len(m.queue) > 0 {
			frame := m.queue[0]
			m.queue[0] = transport.MediaFrame{}
			m.queue = m.queue[1:]
			m.queuedBytes -= len(frame.Data)
			if frame.IsKeyframe {
				m.stats.KeyframesRecv++
			}
			m.stats.LastFrameID = frame.FrameID
			m.mu.Unlock()
			return frame, nil
		}
		closed := m.closed
		m.mu.Unlock()
		if closed {
			return transport.MediaFrame{}, transport.ErrStreamClosed
		}
		select {
		case <-m.notify:
		case <-m.done:
		case <-ctx.Done():
			return transport.MediaFrame{}, ctx.Err()
		}
	}
}

// RequestKeyframe asks the peer to emit a keyframe. The request is a control
// message on the same media channel; it is best-effort and never blocks on a
// local lock held by the caller.
func (m *MediaSession) RequestKeyframe() {
	if m == nil {
		return
	}
	m.sendControl(encodeMediaKeyframeRequest())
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
	m.sendControl(encodeMediaTargetBitrate(bps))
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
// wraps ErrMalformedMediaFrame or ErrMediaQueueFull; callers use errors.Is.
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
		m.queue = nil
		m.queuedBytes = 0
		m.mu.Unlock()
		close(m.done)
	})
}

func signalMedia(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
