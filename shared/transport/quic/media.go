package quic

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/shared/transport"
	quicgo "github.com/quic-go/quic-go"
)

const (
	mediaCtrlKeyframe      byte = 0x01
	mediaCtrlTargetBitrate byte = 0x02
	mediaCtrlAck           byte = 0x03
	mediaCtrlClockSyncReq  byte = 0x04
	mediaCtrlClockSyncResp byte = 0x05
	mediaCtrlDesktopInput  byte = 0x06

	mediaFrameHeaderFixed = 1 + 1 + 2 + 8 + 4 + 8 + 4 // track + flags + codecLen + frameID + frameFlags + tsNano + dataLen
	mediaFlagKeyframe     = 0x01

	// Small single-packet frames (e.g. Opus 20 ms audio frames ~80-300 B) travel
	// over QUIC DATAGRAM when enabled for zero stream-open overhead.
	mediaMaxDatagramFrameBytes = 1050

	// Per-frame write deadlines act as a stall safety net for QUIC media: if a
	// video frame cannot finish transmitting inside its budget, CancelWrite
	// abandons the stalled GOP immediately so newer keyframes and control
	// streams never experience multi-second head-of-line lag.
	mediaPFrameWriteDeadline   = 1000 * time.Millisecond
	mediaKeyframeWriteDeadline = 1500 * time.Millisecond
	mediaAudioWriteDeadline    = 150 * time.Millisecond
	mediaInFlightTTL           = 2 * time.Second

	// Bounded non-blocking send queue keeps SendFrame decoupled from QUIC I/O
	// so the host screen-capture stdout pipe can never back up and inflate
	// VideoToolbox/QSV encode latency. Sized for ~400ms at 60fps so brief
	// Wi-Fi jitter never drops a lone mid-GOP P-frame before congestion control
	// adapts bitrate cleanly.
	mediaSendQueueCapacity = 24
	// Bounded receive queue drops stale frames on consumer lag instead of
	// accumulating multi-second latency.
	mediaRecvQueueCapacity = 12
	// Cancel the previous GOP stream on a new keyframe when more than this many
	// bytes remain unacked in flight; otherwise finish closing it cleanly.
	mediaKeyframeCancelThreshold = 512 * 1024
)

type outboundMediaItem struct {
	frame   transport.MediaFrame
	encoded []byte
}

type inFlightFrame struct {
	bytes  int64
	sentAt time.Time
}

// MediaSession implements transport.MediaSession over QUIC.
//
// Video frames travel on one ordered QUIC unidirectional stream per GOP
// (keyframe + dependent P-frames), eliminating intra-GOP reordering while
// cancelling congested stale GOPs on every fresh keyframe or write timeout for
// instant fast-forward. Small non-video frames (e.g. Opus audio) use QUIC
// datagrams. Control messages (keyframe requests, target bitrate updates, and
// frame ACKs) travel on a dedicated bidirectional QUIC control stream.
type MediaSession struct {
	session *Session
	ctrl    *quicgo.Stream
	spec    transport.MediaSpec

	ctrlWriteMu sync.Mutex
	deliverMu   sync.Mutex

	mu                sync.Mutex
	closed            bool
	stats             transport.MediaStats
	onTargetBitrate   func(int64)
	onBackpressure    func(bool)
	onKeyframeRequest func()
	onClockSync       func(t0, t1, t2 int64)
	onInput           func([]byte)

	keyframeRequests      atomic.Uint64
	latestKeyframeFrameID atomic.Uint64
	inFlightMu            sync.Mutex
	inFlight              map[uint64]inFlightFrame
	inFlightBytes         int64
	pendingSendBytes      atomic.Int64
	recvQueuedBytes       atomic.Int64
	sentVideoBytes        atomic.Int64
	ackedVideoBytes       atomic.Int64
	rateCtrlMu            sync.Mutex
	rateCtrl              *quicRateController

	videoStream            *quicgo.SendStream
	dropVideoUntilKeyframe bool
	sendCh                 chan outboundMediaItem
	recvCh                 chan transport.MediaFrame
	done                   chan struct{}
	once                   sync.Once
}

var _ transport.MediaSession = (*MediaSession)(nil)

func newMediaSession(session *Session, ctrl *quicgo.Stream, spec transport.MediaSpec) *MediaSession {
	initialBPS := spec.BitrateBPS
	if session != nil {
		if session.initialBitrateCapBPS > 0 && (initialBPS <= 0 || initialBPS > session.initialBitrateCapBPS) {
			initialBPS = session.initialBitrateCapBPS
		}
		if session.maxBitrateCapBPS > 0 && initialBPS > session.maxBitrateCapBPS {
			initialBPS = session.maxBitrateCapBPS
		}
	}
	rateCtrl := newQUICRateController(initialBPS)
	if session != nil && session.maxBitrateCapBPS > 0 {
		rateCtrl.SetMaxBitrate(session.maxBitrateCapBPS)
	}
	m := &MediaSession{
		session:  session,
		ctrl:     ctrl,
		spec:     spec,
		inFlight: make(map[uint64]inFlightFrame, 32),
		rateCtrl: rateCtrl,
		sendCh:   make(chan outboundMediaItem, mediaSendQueueCapacity),
		recvCh:   make(chan transport.MediaFrame, mediaRecvQueueCapacity),
		done:     make(chan struct{}),
	}
	m.stats.TargetBitrateBPS = initialBPS
	go m.sendLoop()
	go m.controlReadLoop()
	go m.rateControlLoop()
	return m
}

func (m *MediaSession) SendFrame(ctx context.Context, frame transport.MediaFrame) error {
	if m == nil {
		return transport.ErrStreamClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.isClosed() {
		return transport.ErrStreamClosed
	}
	if m.session.closed.Load() || m.session.conn.Context().Err() != nil {
		_ = m.Close()
		return transport.ErrSessionClosed
	}
	if len(frame.Data) > m.session.maxMedia {
		return fmt.Errorf("%w: media frame %d > %d", transport.ErrFrameTooLarge, len(frame.Data), m.session.maxMedia)
	}

	encoded, err := encodeMediaFrameBytes(frame)
	if err != nil {
		return err
	}

	// Fast path: small non-keyframe non-video packets (e.g. Opus audio) over
	// QUIC DATAGRAM directly without opening a stream or touching sendCh.
	if m.session.datagrams && !frame.IsKeyframe && frame.Track != transport.MediaTrackVideo && len(encoded) <= mediaMaxDatagramFrameBytes {
		if err := m.session.conn.SendDatagram(encoded); err == nil {
			m.recordSent(frame)
			return nil
		}
	}

	item := outboundMediaItem{frame: frame, encoded: encoded}
	size := int64(len(encoded))

	// Non-blocking enqueue: never stall the capture stdout reader on QUIC I/O.
	select {
	case <-m.done:
		return transport.ErrStreamClosed
	case m.sendCh <- item:
		m.pendingSendBytes.Add(size)
		return nil
	default:
	}

	// Send queue is saturated. For keyframes, evict stale queued non-keyframe
	// items so the fresh IDR goes out immediately; for P-frames/audio, drop
	// fast-forward instead of accumulating latency.
	if frame.IsKeyframe {
		for {
			select {
			case dropped := <-m.sendCh:
				m.pendingSendBytes.Add(-int64(len(dropped.encoded)))
				m.recordDrop(nil)
			default:
				goto enqueueKeyframe
			}
		}
	enqueueKeyframe:
		select {
		case <-m.done:
			return transport.ErrStreamClosed
		case m.sendCh <- item:
			m.pendingSendBytes.Add(size)
			return nil
		default:
			m.recordDrop(nil)
			return nil
		}
	}

	m.recordDrop(nil)
	return nil
}

func (m *MediaSession) sendLoop() {
	defer func() {
		if m.videoStream != nil {
			m.videoStream.CancelWrite(streamErrMediaExpired)
			m.videoStream = nil
		}
	}()
	for {
		select {
		case <-m.done:
			return
		case item := <-m.sendCh:
			m.pendingSendBytes.Add(-int64(len(item.encoded)))
			if err := m.writeOutboundItem(item.frame, item.encoded); errors.Is(err, transport.ErrSessionClosed) {
				_ = m.Close()
				return
			}
		}
	}
}

// writeOutboundItem sends video frames on one ordered QUIC uni-stream per GOP
// (cancelling the previous GOP stream on every new keyframe or write timeout
// for instant fast-forward with zero intra-GOP reordering). Non-video frames
// that did not fit in a QUIC datagram use a single-frame uni-stream.
func (m *MediaSession) writeOutboundItem(frame transport.MediaFrame, encoded []byte) error {
	if m.isClosed() {
		return transport.ErrStreamClosed
	}
	if m.session.closed.Load() || m.session.conn.Context().Err() != nil {
		_ = m.Close()
		return transport.ErrSessionClosed
	}

	framed := make([]byte, 4+len(encoded))
	binary.BigEndian.PutUint32(framed[:4], uint32(len(encoded)))
	copy(framed[4:], encoded)

	if frame.Track != transport.MediaTrackVideo {
		openCtx, cancel := context.WithTimeout(m.session.conn.Context(), mediaAudioWriteDeadline)
		us, err := m.session.conn.OpenUniStreamSync(openCtx)
		cancel()
		if err != nil {
			m.recordDrop(err)
			return m.session.mapConnError(err)
		}
		us.SetPriority(1, false)
		_ = us.SetWriteDeadline(time.Now().Add(mediaAudioWriteDeadline))
		if _, err := us.Write(framed); err != nil {
			us.CancelWrite(streamErrMediaExpired)
			m.recordDrop(err)
			return m.session.mapConnError(err)
		}
		if err := us.Close(); err != nil {
			m.recordDrop(err)
			return m.session.mapConnError(err)
		}
		m.recordSent(frame)
		return nil
	}

	// If the previous GOP was broken by a write timeout/reset, drop orphaned
	// P-frames until a fresh keyframe starts a clean GOP (never open a new
	// stream for an undecodable P-frame).
	if !frame.IsKeyframe && m.dropVideoUntilKeyframe {
		m.recordDrop(nil)
		return nil
	}
	if frame.IsKeyframe {
		m.dropVideoUntilKeyframe = false
	}

	// Start a fresh ordered QUIC uni-stream for each video GOP (keyframe).
	// If the previous GOP still has unacked frames in flight, CancelWrite
	// abandons it immediately so the fresh IDR fast-forwards with zero stall.
	if frame.IsKeyframe && m.videoStream != nil {
		if m.currentInFlightBytes() > mediaKeyframeCancelThreshold {
			m.videoStream.CancelWrite(streamErrMediaExpired)
			m.clearInFlight()
		} else {
			_ = m.videoStream.Close()
		}
		m.videoStream = nil
	}

	deadline := mediaPFrameWriteDeadline
	if frame.IsKeyframe {
		deadline = mediaKeyframeWriteDeadline
	}

	if m.videoStream == nil {
		openCtx, cancel := context.WithTimeout(m.session.conn.Context(), deadline)
		us, err := m.session.conn.OpenUniStreamSync(openCtx)
		cancel()
		if err != nil {
			m.dropVideoUntilKeyframe = true
			m.notifyLocalKeyframeRequest()
			m.recordDrop(err)
			return m.session.mapConnError(err)
		}
		us.SetPriority(2, false)
		m.videoStream = us
	}

	_ = m.videoStream.SetWriteDeadline(time.Now().Add(deadline))

	size := int64(len(encoded))
	tracked := frame.FrameID > 0
	if tracked {
		m.trackInFlight(frame.FrameID, size)
	}
	if _, err := m.videoStream.Write(framed); err != nil {
		m.videoStream.CancelWrite(streamErrMediaExpired)
		m.videoStream = nil
		m.dropVideoUntilKeyframe = true
		if tracked {
			m.clearInFlight()
		}
		m.notifyLocalKeyframeRequest()
		m.recordDrop(err)
		return m.session.mapConnError(err)
	}
	m.sentVideoBytes.Add(size)
	m.recordSent(frame)
	return nil
}

func (m *MediaSession) notifyLocalKeyframeRequest() {
	m.mu.Lock()
	cb := m.onKeyframeRequest
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (m *MediaSession) RecvFrame(ctx context.Context) (transport.MediaFrame, error) {
	if m == nil {
		return transport.MediaFrame{}, transport.ErrStreamClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return transport.MediaFrame{}, err
	}
	select {
	case <-ctx.Done():
		return transport.MediaFrame{}, ctx.Err()
	case frame := <-m.recvCh:
		m.recvQueuedBytes.Add(-int64(len(frame.Data)))
		return frame, nil
	case <-m.done:
		select {
		case frame := <-m.recvCh:
			m.recvQueuedBytes.Add(-int64(len(frame.Data)))
			return frame, nil
		default:
			return transport.MediaFrame{}, transport.ErrStreamClosed
		}
	}
}

func (m *MediaSession) RequestKeyframe() {
	if m == nil || m.isClosed() {
		return
	}
	_ = m.writeControl(mediaCtrlKeyframe, nil)
}

func (m *MediaSession) SetBitrate(bps int64) {
	if m == nil || bps < 0 {
		return
	}
	m.mu.Lock()
	m.stats.TargetBitrateBPS = bps
	m.mu.Unlock()
	if m.isClosed() {
		return
	}
	var payload [8]byte
	binary.BigEndian.PutUint64(payload[:], uint64(bps))
	_ = m.writeControl(mediaCtrlTargetBitrate, payload[:])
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
// keyframe over the media control stream.
func (m *MediaSession) OnKeyframeRequest(callback func()) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.onKeyframeRequest = callback
	m.mu.Unlock()
}

// OnClockSync registers a callback invoked when a QUIC media clockSync reply
// arrives from the peer with host timestamps (t0, t1, t2 in microseconds).
func (m *MediaSession) OnClockSync(callback func(t0, t1, t2 int64)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.onClockSync = callback
	m.mu.Unlock()
}

// SendClockSync sends a lightweight 8-byte NTP-style clock probe directly over
// the high-priority QUIC media control stream so HUD RTT and capture-to-local
// clock offset measure the actual QUIC transport path.
func (m *MediaSession) SendClockSync(t0 int64) error {
	if m == nil || m.isClosed() {
		return transport.ErrStreamClosed
	}
	var payload [8]byte
	binary.BigEndian.PutUint64(payload[:], uint64(t0))
	return m.writeControl(mediaCtrlClockSyncReq, payload[:])
}

// OnInput registers a callback invoked when low-latency desktop input payloads
// (pointer, trackpad, wheel, keyboard, IME text) arrive on the high-priority
// QUIC media control stream.
func (m *MediaSession) OnInput(callback func([]byte)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.onInput = callback
	m.mu.Unlock()
}

// SendInput sends one desktop input payload directly over the high-priority
// QUIC media control stream so interactive mouse/keyboard/IME input never
// traverses a fallback control path while QUIC media is active.
func (m *MediaSession) SendInput(payload []byte) error {
	if m == nil || m.isClosed() {
		return transport.ErrStreamClosed
	}
	if len(payload) == 0 {
		return nil
	}
	if len(payload) > 0xffff {
		return fmt.Errorf("%w: media control input %d > 65535", transport.ErrFrameTooLarge, len(payload))
	}
	return m.writeControl(mediaCtrlDesktopInput, payload)
}

// EmitBackpressure satisfies contracttest.MediaFeedbackProbe.
func (m *MediaSession) EmitBackpressure(congested bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	cb := m.onBackpressure
	m.mu.Unlock()
	if cb != nil {
		cb(congested)
	}
}

// EmitTargetBitrate satisfies contracttest.MediaFeedbackProbe.
func (m *MediaSession) EmitTargetBitrate(bps int64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.stats.TargetBitrateBPS = bps
	cb := m.onTargetBitrate
	m.mu.Unlock()
	if cb != nil {
		cb(bps)
	}
}

// KeyframeRequestCount satisfies contracttest.MediaFeedbackProbe.
func (m *MediaSession) KeyframeRequestCount() uint64 {
	if m == nil {
		return 0
	}
	return m.keyframeRequests.Load()
}

func (m *MediaSession) Stats() transport.MediaStats {
	if m == nil {
		return transport.MediaStats{}
	}
	m.mu.Lock()
	stats := m.stats
	m.mu.Unlock()
	inFlight := m.currentInFlightBytes()
	queued := inFlight + m.pendingSendBytes.Load() + m.recvQueuedBytes.Load()
	if queued < 0 {
		queued = 0
	}
	stats.QueueBytes = uint64(queued)
	return stats
}

func (m *MediaSession) trackInFlight(frameID uint64, size int64) {
	now := time.Now()
	m.inFlightMu.Lock()
	for id, entry := range m.inFlight {
		if now.Sub(entry.sentAt) > mediaInFlightTTL {
			m.inFlightBytes -= entry.bytes
			delete(m.inFlight, id)
		}
	}
	if prev, exists := m.inFlight[frameID]; exists {
		m.inFlightBytes -= prev.bytes
	}
	m.inFlight[frameID] = inFlightFrame{bytes: size, sentAt: now}
	m.inFlightBytes += size
	if m.inFlightBytes < 0 {
		m.inFlightBytes = 0
	}
	m.inFlightMu.Unlock()
}

// HasAutoBitrateControl reports that QUIC MediaSession runs its own closed-loop
// RTT-gradient and delivery-rate bitrate controller.
func (m *MediaSession) HasAutoBitrateControl() bool {
	return m != nil
}

// SeedTargetBitrate updates the local rate controller's starting target bitrate
// without emitting a control frame to the remote peer.
func (m *MediaSession) SeedTargetBitrate(bps int64) {
	if m == nil || bps <= 0 {
		return
	}
	effective := bps
	m.rateCtrlMu.Lock()
	if m.rateCtrl != nil {
		m.rateCtrl.SetInitialTarget(bps)
		effective = m.rateCtrl.targetBPS
	}
	m.rateCtrlMu.Unlock()
	m.mu.Lock()
	m.stats.TargetBitrateBPS = effective
	m.mu.Unlock()
}

func (m *MediaSession) rateControlLoop() {
	ticker := time.NewTicker(rateControlInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.done:
			return
		case now := <-ticker.C:
			if m.session == nil || m.session.conn == nil || m.isClosed() {
				return
			}
			sent := m.sentVideoBytes.Swap(0)
			acked := m.ackedVideoBytes.Swap(0)
			inFlight := m.currentInFlightBytes() + m.pendingSendBytes.Load()
			connStats := m.session.conn.ConnectionStats()

			m.rateCtrlMu.Lock()
			nextBPS, changed := m.rateCtrl.Step(quicRateSample{
				Now:            now,
				SentVideoBytes: sent,
				AckedBytes:     acked,
				InFlightBytes:  inFlight,
				MinRTT:         connStats.MinRTT,
				SmoothedRTT:    connStats.SmoothedRTT,
				LatestRTT:      connStats.LatestRTT,
				PacketsSent:    connStats.PacketsSent,
				PacketsLost:    connStats.PacketsLost,
			})
			m.rateCtrlMu.Unlock()
			if changed && nextBPS > 0 {
				m.EmitTargetBitrate(nextBPS)
			}
		}
	}
}

func (m *MediaSession) ackInFlight(frameID uint64) {
	var ackedBytes int64
	m.inFlightMu.Lock()
	if entry, exists := m.inFlight[frameID]; exists {
		ackedBytes = entry.bytes
		m.inFlightBytes -= entry.bytes
		delete(m.inFlight, frameID)
		if m.inFlightBytes < 0 {
			m.inFlightBytes = 0
		}
	}
	m.inFlightMu.Unlock()
	if ackedBytes > 0 {
		m.ackedVideoBytes.Add(ackedBytes)
	}
}

func (m *MediaSession) clearInFlight() {
	m.inFlightMu.Lock()
	clear(m.inFlight)
	m.inFlightBytes = 0
	m.inFlightMu.Unlock()
}

func (m *MediaSession) currentInFlightBytes() int64 {
	now := time.Now()
	m.inFlightMu.Lock()
	for id, entry := range m.inFlight {
		if now.Sub(entry.sentAt) > mediaInFlightTTL {
			m.inFlightBytes -= entry.bytes
			delete(m.inFlight, id)
		}
	}
	if m.inFlightBytes < 0 {
		m.inFlightBytes = 0
	}
	total := m.inFlightBytes
	m.inFlightMu.Unlock()
	return total
}

func (m *MediaSession) Close() error {
	if m == nil {
		return nil
	}
	m.once.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		if m.ctrl != nil {
			_ = m.ctrl.Close()
			m.ctrl.CancelRead(0)
		}
		m.session.clearActiveMedia(m)
		close(m.done)
	})
	return nil
}

func (m *MediaSession) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func (m *MediaSession) recordSent(frame transport.MediaFrame) {
	m.mu.Lock()
	m.stats.FramesSent++
	if frame.IsKeyframe {
		m.stats.KeyframesSent++
	}
	if frame.FrameID > m.stats.LastFrameID {
		m.stats.LastFrameID = frame.FrameID
	}
	m.mu.Unlock()
}

func (m *MediaSession) recordDrop(_ error) {
	m.mu.Lock()
	m.stats.FramesDropped++
	m.mu.Unlock()
}

func (m *MediaSession) deliverFrame(frame transport.MediaFrame) {
	if m.isClosed() {
		return
	}
	// Serialize the latestKeyframeFrameID check with the non-blocking recvCh
	// enqueue so a stale P-frame from an older GOP stream can never slip into
	// recvCh after a newer keyframe has already been enqueued.
	m.deliverMu.Lock()
	if frame.Track == transport.MediaTrackVideo && frame.FrameID > 0 {
		if frame.IsKeyframe {
			if frame.FrameID > m.latestKeyframeFrameID.Load() {
				m.latestKeyframeFrameID.Store(frame.FrameID)
			}
		} else if frame.FrameID < m.latestKeyframeFrameID.Load() {
			m.deliverMu.Unlock()
			// Stale P-frame from a previous GOP arriving after a newer IDR;
			// drop silently so the decoder stays locked on the newer GOP.
			m.recordDrop(nil)
			return
		}
	}

	dataSize := int64(len(frame.Data))
	enqueued := false
	select {
	case m.recvCh <- frame:
		m.recvQueuedBytes.Add(dataSize)
		enqueued = true
	default:
	}
	if !enqueued {
		// Queue full: evict oldest frame so the decoder always fast-forwards to
		// the freshest media instead of lagging behind.
		select {
		case dropped := <-m.recvCh:
			m.recvQueuedBytes.Add(-int64(len(dropped.Data)))
			m.recordDrop(nil)
		default:
		}
		select {
		case m.recvCh <- frame:
			m.recvQueuedBytes.Add(dataSize)
		default:
			m.recordDrop(nil)
		}
	}
	m.deliverMu.Unlock()

	m.mu.Lock()
	if frame.IsKeyframe {
		m.stats.KeyframesRecv++
	}
	if frame.FrameID > m.stats.LastFrameID {
		m.stats.LastFrameID = frame.FrameID
	}
	m.mu.Unlock()

	if frame.Track == transport.MediaTrackVideo && frame.FrameID > 0 {
		var ack [8]byte
		binary.BigEndian.PutUint64(ack[:], frame.FrameID)
		_ = m.writeControl(mediaCtrlAck, ack[:])
	}
}

func (m *MediaSession) writeControl(kind byte, payload []byte) error {
	m.ctrlWriteMu.Lock()
	defer m.ctrlWriteMu.Unlock()
	if m.isClosed() || m.ctrl == nil {
		return transport.ErrStreamClosed
	}
	pkt := make([]byte, 3+len(payload))
	pkt[0] = kind
	binary.BigEndian.PutUint16(pkt[1:3], uint16(len(payload)))
	copy(pkt[3:], payload)
	_, err := m.ctrl.Write(pkt)
	return err
}

func (m *MediaSession) controlReadLoop() {
	defer func() { _ = m.Close() }()
	var hdr [3]byte
	for {
		if _, err := io.ReadFull(m.ctrl, hdr[:]); err != nil {
			return
		}
		kind := hdr[0]
		length := int(binary.BigEndian.Uint16(hdr[1:3]))
		var payload []byte
		if length > 0 {
			payload = make([]byte, length)
			if _, err := io.ReadFull(m.ctrl, payload); err != nil {
				return
			}
		}
		switch kind {
		case mediaCtrlKeyframe:
			m.keyframeRequests.Add(1)
			m.mu.Lock()
			cb := m.onKeyframeRequest
			m.mu.Unlock()
			if cb != nil {
				cb()
			}
		case mediaCtrlTargetBitrate:
			if len(payload) == 8 {
				bps := int64(binary.BigEndian.Uint64(payload))
				m.EmitTargetBitrate(bps)
			}
		case mediaCtrlAck:
			if len(payload) == 8 {
				m.ackInFlight(binary.BigEndian.Uint64(payload))
			}
		case mediaCtrlClockSyncReq:
			if len(payload) == 8 {
				t1 := time.Now().UnixMicro()
				var resp [24]byte
				copy(resp[0:8], payload[0:8])
				binary.BigEndian.PutUint64(resp[8:16], uint64(t1))
				binary.BigEndian.PutUint64(resp[16:24], uint64(time.Now().UnixMicro()))
				_ = m.writeControl(mediaCtrlClockSyncResp, resp[:])
			}
		case mediaCtrlClockSyncResp:
			if len(payload) == 24 {
				t0 := int64(binary.BigEndian.Uint64(payload[0:8]))
				t1 := int64(binary.BigEndian.Uint64(payload[8:16]))
				t2 := int64(binary.BigEndian.Uint64(payload[16:24]))
				m.mu.Lock()
				cb := m.onClockSync
				m.mu.Unlock()
				if cb != nil {
					cb(t0, t1, t2)
				}
			}
		case mediaCtrlDesktopInput:
			if len(payload) > 0 {
				m.mu.Lock()
				cb := m.onInput
				m.mu.Unlock()
				if cb != nil {
					cb(payload)
				}
			}
		}
	}
}

func writeMediaOpenHeader(w io.Writer, spec transport.MediaSpec) error {
	var body bytes.Buffer
	body.WriteByte(byte(spec.Track))
	writeLenString(&body, spec.Codec)
	var nums [12]byte
	binary.BigEndian.PutUint32(nums[0:4], uint32(spec.MaxFrameBytes))
	binary.BigEndian.PutUint64(nums[4:12], uint64(spec.BitrateBPS))
	body.Write(nums[:])
	pkt := make([]byte, 1+4+body.Len())
	pkt[0] = streamKindMedia
	binary.BigEndian.PutUint32(pkt[1:5], uint32(body.Len()))
	copy(pkt[5:], body.Bytes())
	_, err := w.Write(pkt)
	return err
}

func readMediaOpenHeader(r io.Reader) (transport.MediaSpec, error) {
	length, err := readUint32(r)
	if err != nil {
		return transport.MediaSpec{}, err
	}
	if length > maxSpecBytes {
		return transport.MediaSpec{}, fmt.Errorf("%w: media spec %d > %d", transport.ErrFrameTooLarge, length, maxSpecBytes)
	}
	raw := make([]byte, length)
	if _, err := io.ReadFull(r, raw); err != nil {
		return transport.MediaSpec{}, err
	}
	rd := bytes.NewReader(raw)
	trackByte, err := rd.ReadByte()
	if err != nil {
		return transport.MediaSpec{}, err
	}
	codec, err := readLenString(rd)
	if err != nil {
		return transport.MediaSpec{}, err
	}
	var nums [12]byte
	if _, err := io.ReadFull(rd, nums[:]); err != nil {
		return transport.MediaSpec{}, err
	}
	return transport.MediaSpec{
		Track:         transport.MediaTrack(trackByte),
		Codec:         codec,
		MaxFrameBytes: int(binary.BigEndian.Uint32(nums[0:4])),
		BitrateBPS:    int64(binary.BigEndian.Uint64(nums[4:12])),
	}, nil
}

func encodeMediaFrameBytes(frame transport.MediaFrame) ([]byte, error) {
	if len(frame.Codec) > 0xffff {
		return nil, errors.New("transport/quic: codec name too long")
	}
	total := mediaFrameHeaderFixed + len(frame.Codec) + len(frame.Data)
	out := make([]byte, total)
	out[0] = byte(frame.Track)
	if frame.IsKeyframe {
		out[1] = mediaFlagKeyframe
	}
	binary.BigEndian.PutUint16(out[2:4], uint16(len(frame.Codec)))
	pos := 4
	copy(out[pos:pos+len(frame.Codec)], frame.Codec)
	pos += len(frame.Codec)
	binary.BigEndian.PutUint64(out[pos:pos+8], frame.FrameID)
	pos += 8
	binary.BigEndian.PutUint32(out[pos:pos+4], frame.Flags)
	pos += 4
	var tsNano int64
	if !frame.Timestamp.IsZero() {
		tsNano = frame.Timestamp.UnixNano()
	}
	binary.BigEndian.PutUint64(out[pos:pos+8], uint64(tsNano))
	pos += 8
	binary.BigEndian.PutUint32(out[pos:pos+4], uint32(len(frame.Data)))
	pos += 4
	copy(out[pos:], frame.Data)
	return out, nil
}

func readMediaFrame(r io.Reader, maxBytes int) (transport.MediaFrame, error) {
	var prefix [4]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return transport.MediaFrame{}, err
	}
	track := transport.MediaTrack(prefix[0])
	isKeyframe := (prefix[1] & mediaFlagKeyframe) != 0
	codecLen := int(binary.BigEndian.Uint16(prefix[2:4]))
	var codec string
	if codecLen > 0 {
		codecBuf := make([]byte, codecLen)
		if _, err := io.ReadFull(r, codecBuf); err != nil {
			return transport.MediaFrame{}, err
		}
		codec = string(codecBuf)
	}
	var tail [24]byte
	if _, err := io.ReadFull(r, tail[:]); err != nil {
		return transport.MediaFrame{}, err
	}
	frameID := binary.BigEndian.Uint64(tail[0:8])
	flags := binary.BigEndian.Uint32(tail[8:12])
	tsNano := int64(binary.BigEndian.Uint64(tail[12:20]))
	dataLen := int(binary.BigEndian.Uint32(tail[20:24]))
	if dataLen < 0 || dataLen > maxBytes {
		return transport.MediaFrame{}, fmt.Errorf("%w: media frame %d > %d", transport.ErrFrameTooLarge, dataLen, maxBytes)
	}
	data := make([]byte, dataLen)
	if dataLen > 0 {
		if _, err := io.ReadFull(r, data); err != nil {
			return transport.MediaFrame{}, err
		}
	}
	var ts time.Time
	if tsNano != 0 {
		ts = time.Unix(0, tsNano).UTC()
	}
	return transport.MediaFrame{
		Track:      track,
		FrameID:    frameID,
		Codec:      codec,
		IsKeyframe: isKeyframe,
		Flags:      flags,
		Timestamp:  ts,
		Data:       data,
	}, nil
}

func decodeMediaFrameBytes(raw []byte, maxBytes int) (transport.MediaFrame, error) {
	return readMediaFrame(bytes.NewReader(raw), maxBytes)
}
