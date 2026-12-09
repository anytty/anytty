// Package quic implements the transport.Session, transport.MessageStream,
// transport.MediaSession, and transport.SessionListener contracts over QUIC
// (github.com/quic-go/quic-go).
//
// Reliable control/terminal/file/input streams map 1:1 to native bidirectional
// QUIC streams with independent flow control and RFC 9218 stream priority.
// Desktop video uses one ordered unidirectional QUIC stream per GOP (keyframe +
// dependent P-frames) with fast-forward cancellation on congestion, while small
// audio/cursor frames use QUIC datagrams so video bursts never head-of-line
// block control or input.
package quic

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/transport"
	quicgo "github.com/quic-go/quic-go"
)

const (
	sessionProtocol = 1
	transportKind   = "quic"

	// ALPN used for AnyTTY QUIC transport sessions.
	ALPN = "anytty-quic-v1"

	// Application error code base for mapping transport.CloseReason to QUIC
	// CONNECTION_CLOSE application error codes.
	appCloseCodeBase quicgo.ApplicationErrorCode = 0x100

	// Stream error codes for per-stream reset and media deadline cancellation.
	streamErrReset        quicgo.StreamErrorCode = 0x01
	streamErrMediaExpired quicgo.StreamErrorCode = 0x02

	// 1-byte stream kind prefix on bidirectional QUIC streams.
	streamKindMessage byte = 0x01
	streamKindMedia   byte = 0x02

	// Maximum frame size for reliable MessageStreams and desktop MediaFrames.
	maxStreamFrameBytes = wire.MaxEncodedFrameSize
	maxMediaFrameBytes  = wire.MaxEncodedFrameSize
	maxSpecBytes        = 64 * 1024
)

// DefaultQUICConfig returns a low-latency, high-throughput QUIC configuration
// tuned for interactive remote desktop and terminal sessions.
func DefaultQUICConfig() *quicgo.Config {
	return &quicgo.Config{
		HandshakeIdleTimeout:           5 * time.Second,
		MaxIdleTimeout:                 10 * time.Second,
		KeepAlivePeriod:                3 * time.Second,
		InitialStreamReceiveWindow:     2 << 20,
		MaxStreamReceiveWindow:         8 << 20,
		InitialConnectionReceiveWindow: 4 << 20,
		MaxConnectionReceiveWindow:     16 << 20,
		MaxIncomingStreams:             256,
		MaxIncomingUniStreams:          1024,
		EnableDatagrams:                true,
	}
}

// Session adapts one established QUIC connection to transport.Session.
type Session struct {
	conn                 *quicgo.Conn
	binding              transport.ChannelBinding
	maxFrame             atomic.Int64
	maxMedia             int
	datagrams            bool
	initialBitrateCapBPS int64
	maxBitrateCapBPS     int64
	relayRestricted      bool
	allowDesktop         bool
	allowFileTransfer    bool

	incomingStreams chan *Stream
	incomingMedia   chan *MediaSession

	mediaMu sync.RWMutex
	media   *MediaSession

	closeMu      sync.Mutex
	closeReason  transport.CloseReason
	onClose      func()
	streamSent   atomic.Bool
	closed       atomic.Bool
	done         chan struct{}
	doneOnce     sync.Once
}

var (
	_ transport.Session         = (*Session)(nil)
	_ transport.BitrateCapHint  = (*Session)(nil)
	_ transport.RelayPolicyHint = (*Session)(nil)
)

// NewClientSession wraps an established client QUIC connection and derives a
// verified TLS 1.3 exporter channel binding.
func NewClientSession(conn *quicgo.Conn) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/quic: nil connection")
	}
	binding, err := transport.VerifiedTLSExporterBinding(conn.ConnectionState().TLS)
	if err != nil {
		_ = conn.CloseWithError(appCloseCodeBase+quicgo.ApplicationErrorCode(transport.CloseReasonNormal), "invalid binding")
		return nil, fmt.Errorf("transport/quic: derive verified TLS exporter binding: %w", err)
	}
	return newSession(conn, binding, 0, 0), nil
}

// NewServerSession wraps an accepted server QUIC connection and derives a TLS
// 1.3 exporter channel binding.
func NewServerSession(conn *quicgo.Conn) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/quic: nil connection")
	}
	binding, err := transport.TLSExporterBinding(conn.ConnectionState().TLS)
	if err != nil {
		_ = conn.CloseWithError(appCloseCodeBase+quicgo.ApplicationErrorCode(transport.CloseReasonNormal), "invalid binding")
		return nil, fmt.Errorf("transport/quic: derive TLS exporter binding: %w", err)
	}
	return newSession(conn, binding, 0, 0), nil
}

// NewSessionWithBinding wraps an established QUIC connection using an explicit
// validated ChannelBinding (for pinned self-signed cert setups where the caller
// already verified the peer certificate SHA-256).
func NewSessionWithBinding(conn *quicgo.Conn, binding transport.ChannelBinding) (*Session, error) {
	return newSessionWithBindingAndCaps(conn, binding, 0, 0)
}

func newSessionWithBindingAndCaps(conn *quicgo.Conn, binding transport.ChannelBinding, initialBitrateCapBPS, maxBitrateCapBPS int64) (*Session, error) {
	if conn == nil {
		return nil, errors.New("transport/quic: nil connection")
	}
	if err := binding.Validate(); err != nil {
		_ = conn.CloseWithError(appCloseCodeBase+quicgo.ApplicationErrorCode(transport.CloseReasonNormal), "invalid binding")
		return nil, fmt.Errorf("transport/quic: invalid peer binding: %w", err)
	}
	return newSession(conn, binding, initialBitrateCapBPS, maxBitrateCapBPS), nil
}

func newSession(conn *quicgo.Conn, binding transport.ChannelBinding, initialBitrateCapBPS, maxBitrateCapBPS int64) *Session {
	if initialBitrateCapBPS < 0 {
		initialBitrateCapBPS = 0
	}
	if maxBitrateCapBPS < 0 {
		maxBitrateCapBPS = 0
	}
	if maxBitrateCapBPS > 0 && initialBitrateCapBPS > maxBitrateCapBPS {
		initialBitrateCapBPS = maxBitrateCapBPS
	}
	state := conn.ConnectionState()
	s := &Session{
		conn:                 conn,
		binding:              binding,
		maxMedia:             maxMediaFrameBytes,
		datagrams:            state.SupportsDatagrams.Local && state.SupportsDatagrams.Remote,
		initialBitrateCapBPS: initialBitrateCapBPS,
		maxBitrateCapBPS:     maxBitrateCapBPS,
		incomingStreams:      make(chan *Stream, 64),
		incomingMedia:        make(chan *MediaSession, 4),
		done:                 make(chan struct{}),
	}
	s.maxFrame.Store(maxStreamFrameBytes)
	go s.watchConn()
	go s.acceptBiLoop()
	go s.acceptUniLoop()
	if s.datagrams {
		go s.acceptDatagramLoop()
	}
	return s
}

// SetMaxFrameBytes overrides the stream MaxFrameBytes boundary advertised in
// Capabilities() and enforced by Stream.Send/Recv. Intended for tests or custom
// profiles; values <= 0 are ignored.
func (s *Session) SetMaxFrameBytes(limit int) {
	if s == nil || limit <= 0 {
		return
	}
	s.maxFrame.Store(int64(limit))
}

func (s *Session) maxFrameBytes() int {
	return int(s.maxFrame.Load())
}

// InitialBitrateCapBPS returns the transport-suggested initial bitrate cap in
// bits per second (0 means no cap).
func (s *Session) InitialBitrateCapBPS() int64 {
	if s == nil {
		return 0
	}
	return s.initialBitrateCapBPS
}

// MaxBitrateCapBPS returns the transport-suggested maximum bitrate cap in bits
// per second (0 means no cap).
func (s *Session) MaxBitrateCapBPS() int64 {
	if s == nil {
		return 0
	}
	return s.maxBitrateCapBPS
}

// RelayRestricted reports whether this session traverses a policy-gated
// official relay. Default is false (LAN, P2P, and self-hosted relays are
// always unrestricted).
func (s *Session) RelayRestricted() bool {
	if s == nil {
		return false
	}
	return s.relayRestricted
}

// AllowDesktop reports whether remote desktop is permitted on this session.
// Unrestricted sessions always allow desktop.
func (s *Session) AllowDesktop() bool {
	if s == nil || !s.relayRestricted {
		return true
	}
	return s.allowDesktop
}

// AllowFileTransfer reports whether file transfer and mutations are permitted
// on this session. Unrestricted sessions always allow file transfer.
func (s *Session) AllowFileTransfer() bool {
	if s == nil || !s.relayRestricted {
		return true
	}
	return s.allowFileTransfer
}

func (s *Session) Capabilities() transport.Capabilities {
	maxBitrate := int64(500_000_000)
	if s.maxBitrateCapBPS > 0 && s.maxBitrateCapBPS < maxBitrate {
		maxBitrate = s.maxBitrateCapBPS
	}
	return transport.Capabilities{
		ProtocolVersion:    sessionProtocol,
		ReliableStreams:    true,
		UnreliableMedia:    true,
		Datagrams:          s.datagrams,
		HalfClose:          true,
		Relay:              false,
		WebTransport:       false,
		MaxFrameBytes:      s.maxFrameBytes(),
		MaxMediaFrameBytes: s.maxMedia,
		MaxBitrateBPS:      maxBitrate,
		TransportKind:      transportKind,
	}
}

// ConnectionStats exposes live QUIC path RTT, CWND, and packet/byte counters
// for diagnostics and ConnectionSnapshot projection.
func (s *Session) ConnectionStats() quicgo.ConnectionStats {
	if s == nil || s.conn == nil {
		return quicgo.ConnectionStats{}
	}
	return s.conn.ConnectionStats()
}

// LocalAddr returns the local UDP address of the QUIC connection.
func (s *Session) LocalAddr() net.Addr {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.LocalAddr()
}

// RemoteAddr returns the remote UDP address of the QUIC connection.
func (s *Session) RemoteAddr() net.Addr {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.RemoteAddr()
}

func (s *Session) OpenStream(ctx context.Context, spec transport.StreamSpec) (transport.MessageStream, error) {
	if s == nil {
		return nil, transport.ErrSessionClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.closed.Load() {
		return nil, transport.ErrSessionClosed
	}
	qs, err := s.conn.OpenStreamSync(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, s.mapConnError(err)
	}
	// Control / interactive streams get high RFC 9218 priority (urgency 0).
	qs.SetPriority(0, false)
	snapshot := cloneStreamSpec(spec)
	if err := writeStreamOpenHeader(qs, snapshot); err != nil {
		qs.CancelWrite(streamErrReset)
		qs.CancelRead(streamErrReset)
		return nil, s.mapConnError(err)
	}
	return newStream(s, qs, snapshot), nil
}

func (s *Session) AcceptStream(ctx context.Context) (transport.MessageStream, error) {
	if s == nil {
		return nil, transport.ErrSessionClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case stream := <-s.incomingStreams:
		return stream, nil
	case <-s.done:
		select {
		case stream := <-s.incomingStreams:
			return stream, nil
		default:
			return nil, transport.ErrSessionClosed
		}
	}
}

func (s *Session) OpenMedia(ctx context.Context, spec transport.MediaSpec) (transport.MediaSession, error) {
	if s == nil {
		return nil, transport.ErrSessionClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.closed.Load() {
		return nil, transport.ErrSessionClosed
	}
	qs, err := s.conn.OpenStreamSync(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, s.mapConnError(err)
	}
	// Media control (keyframe requests, target bitrate) gets top priority.
	qs.SetPriority(0, false)
	if err := writeMediaOpenHeader(qs, spec); err != nil {
		qs.CancelWrite(streamErrReset)
		qs.CancelRead(streamErrReset)
		return nil, s.mapConnError(err)
	}
	media := newMediaSession(s, qs, spec)
	s.setActiveMedia(media)
	return media, nil
}

func (s *Session) AcceptMedia(ctx context.Context) (transport.MediaSession, error) {
	if s == nil {
		return nil, transport.ErrSessionClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case media := <-s.incomingMedia:
		return media, nil
	case <-s.done:
		select {
		case media := <-s.incomingMedia:
			return media, nil
		default:
			return nil, transport.ErrSessionClosed
		}
	}
}

func (s *Session) PeerBinding() (transport.ChannelBinding, error) {
	if s == nil {
		return transport.ChannelBinding{}, errors.New("transport/quic: nil session")
	}
	return s.binding, nil
}

func (s *Session) Stats() transport.Stats {
	if s == nil || s.conn == nil {
		return transport.Stats{}
	}
	cs := s.conn.ConnectionStats()
	rtt := cs.SmoothedRTT
	if rtt == 0 {
		rtt = cs.LatestRTT
	}
	var loss float64
	if cs.PacketsSent > 0 {
		loss = float64(cs.PacketsLost) / float64(cs.PacketsSent)
	}
	var queueBytes uint64
	if media := s.activeMedia(); media != nil {
		queueBytes = media.Stats().QueueBytes
	}
	return transport.Stats{
		Route:      transportKind,
		Transport:  transportKind,
		RTT:        rtt,
		Loss:       loss,
		QueueBytes: queueBytes,
	}
}

func (s *Session) CloseWithReason(reason transport.CloseReason) error {
	if s == nil {
		return nil
	}
	if reason == transport.CloseReasonUnspecified {
		reason = transport.CloseReasonNormal
	}
	if !s.recordCloseReason(reason) {
		return nil
	}
	s.closed.Store(true)
	// For graceful normal closes, allow recently written MessageStream frames
	// a brief window to flush onto the wire before CONNECTION_CLOSE aborts
	// in-flight stream packets.
	if reason == transport.CloseReasonNormal && s.streamSent.Load() {
		time.Sleep(25 * time.Millisecond)
	}
	if media := s.activeMedia(); media != nil {
		_ = media.Close()
	}
	code := appCloseCodeBase + quicgo.ApplicationErrorCode(reason)
	_ = s.conn.CloseWithError(code, reason.String())
	s.signalDone()
	return nil
}

func (s *Session) Close() error {
	return s.CloseWithReason(transport.CloseReasonNormal)
}

func (s *Session) CloseReason() transport.CloseReason {
	if s == nil {
		return transport.CloseReasonUnspecified
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	return s.closeReason
}

func (s *Session) Done() <-chan struct{} {
	if s == nil {
		done := make(chan struct{})
		close(done)
		return done
	}
	return s.done
}

func (s *Session) recordCloseReason(reason transport.CloseReason) bool {
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.closeReason != transport.CloseReasonUnspecified {
		return false
	}
	s.closeReason = reason
	return true
}

func (s *Session) setOnClose(fn func()) {
	s.closeMu.Lock()
	alreadyDone := s.closed.Load()
	if !alreadyDone {
		s.onClose = fn
	}
	s.closeMu.Unlock()
	if alreadyDone && fn != nil {
		fn()
	}
}

func (s *Session) signalDone() {
	s.doneOnce.Do(func() {
		close(s.done)
		s.closeMu.Lock()
		fn := s.onClose
		s.onClose = nil
		s.closeMu.Unlock()
		if fn != nil {
			go fn()
		}
	})
}

func (s *Session) setActiveMedia(media *MediaSession) {
	s.mediaMu.Lock()
	old := s.media
	s.media = media
	s.mediaMu.Unlock()
	if old != nil && old != media {
		_ = old.Close()
	}
}

func (s *Session) clearActiveMedia(media *MediaSession) {
	s.mediaMu.Lock()
	if s.media == media {
		s.media = nil
	}
	s.mediaMu.Unlock()
}

func (s *Session) activeMedia() *MediaSession {
	s.mediaMu.RLock()
	defer s.mediaMu.RUnlock()
	return s.media
}

func (s *Session) watchConn() {
	<-s.conn.Context().Done()
	cause := context.Cause(s.conn.Context())
	if reason, ok := closeReasonFromError(cause); ok {
		s.recordCloseReason(reason)
	}
	s.closed.Store(true)
	if media := s.activeMedia(); media != nil {
		_ = media.Close()
	}
	s.signalDone()
}

func (s *Session) acceptBiLoop() {
	ctx := s.conn.Context()
	for {
		qs, err := s.conn.AcceptStream(ctx)
		if err != nil {
			return
		}
		go s.dispatchAcceptedStream(qs)
	}
}

func (s *Session) dispatchAcceptedStream(qs *quicgo.Stream) {
	var kind [1]byte
	if _, err := io.ReadFull(qs, kind[:]); err != nil {
		qs.CancelRead(streamErrReset)
		qs.CancelWrite(streamErrReset)
		return
	}
	switch kind[0] {
	case streamKindMessage:
		spec, err := readStreamOpenHeader(qs)
		if err != nil {
			qs.CancelRead(streamErrReset)
			qs.CancelWrite(streamErrReset)
			return
		}
		qs.SetPriority(0, false)
		stream := newStream(s, qs, spec)
		select {
		case s.incomingStreams <- stream:
		case <-s.done:
			_ = stream.Close()
		}
	case streamKindMedia:
		spec, err := readMediaOpenHeader(qs)
		if err != nil {
			qs.CancelRead(streamErrReset)
			qs.CancelWrite(streamErrReset)
			return
		}
		qs.SetPriority(0, false)
		media := newMediaSession(s, qs, spec)
		s.setActiveMedia(media)
		select {
		case s.incomingMedia <- media:
		case <-s.done:
			_ = media.Close()
		}
	default:
		qs.CancelRead(streamErrReset)
		qs.CancelWrite(streamErrReset)
	}
}

func (s *Session) acceptUniLoop() {
	ctx := s.conn.Context()
	for {
		rs, err := s.conn.AcceptUniStream(ctx)
		if err != nil {
			return
		}
		go s.handleMediaUniStream(rs)
	}
}

func (s *Session) handleMediaUniStream(rs *quicgo.ReceiveStream) {
	for {
		length, err := readUint32(rs)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				rs.CancelRead(streamErrMediaExpired)
			}
			return
		}
		if int(length) > s.maxMedia+mediaFrameHeaderFixed+256 {
			rs.CancelRead(streamErrMediaExpired)
			if media := s.activeMedia(); media != nil {
				media.recordDrop(transport.ErrFrameTooLarge)
			}
			return
		}
		raw := make([]byte, length)
		if _, err := io.ReadFull(rs, raw); err != nil {
			rs.CancelRead(streamErrMediaExpired)
			if media := s.activeMedia(); media != nil {
				media.recordDrop(err)
			}
			return
		}
		frame, err := decodeMediaFrameBytes(raw, s.maxMedia)
		if err != nil {
			rs.CancelRead(streamErrMediaExpired)
			if media := s.activeMedia(); media != nil {
				media.recordDrop(err)
			}
			return
		}
		if media := s.activeMedia(); media != nil {
			media.deliverFrame(frame)
		}
	}
}

func (s *Session) acceptDatagramLoop() {
	ctx := s.conn.Context()
	for {
		raw, err := s.conn.ReceiveDatagram(ctx)
		if err != nil {
			return
		}
		frame, err := decodeMediaFrameBytes(raw, s.maxMedia)
		if err != nil {
			if media := s.activeMedia(); media != nil {
				media.recordDrop(err)
			}
			continue
		}
		if media := s.activeMedia(); media != nil {
			media.deliverFrame(frame)
		}
	}
}

func (s *Session) mapConnError(err error) error {
	if err == nil {
		return nil
	}
	if s.closed.Load() {
		return transport.ErrSessionClosed
	}
	var appErr *quicgo.ApplicationError
	if errors.As(err, &appErr) {
		return transport.ErrSessionClosed
	}
	var idleErr *quicgo.IdleTimeoutError
	if errors.As(err, &idleErr) {
		return transport.ErrSessionClosed
	}
	return err
}

func closeReasonFromError(err error) (transport.CloseReason, bool) {
	var appErr *quicgo.ApplicationError
	if !errors.As(err, &appErr) {
		return transport.CloseReasonUnspecified, false
	}
	if appErr.ErrorCode < appCloseCodeBase {
		return transport.CloseReasonUnspecified, false
	}
	raw := appErr.ErrorCode - appCloseCodeBase
	reason := transport.CloseReason(raw)
	switch reason {
	case transport.CloseReasonNormal,
		transport.CloseReasonAuthRevoked,
		transport.CloseReasonAuthExpired,
		transport.CloseReasonEphemeralEnded,
		transport.CloseReasonHostDenied:
		return reason, true
	default:
		return transport.CloseReasonUnspecified, false
	}
}

// RemoteCertSHA256 returns the SHA-256 fingerprint of the peer's leaf TLS
// certificate, if presented.
func (s *Session) RemoteCertSHA256() ([32]byte, bool) {
	if s == nil || s.conn == nil {
		return [32]byte{}, false
	}
	return leafCertSHA256(s.conn.ConnectionState().TLS)
}

func leafCertSHA256(state tls.ConnectionState) ([32]byte, bool) {
	if len(state.PeerCertificates) == 0 {
		return [32]byte{}, false
	}
	return sha256Sum(state.PeerCertificates[0].Raw), true
}

func readUint32(r io.Reader) (uint32, error) {
	var buf [4]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(buf[:]), nil
}
