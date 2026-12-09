package udprelay

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

var (
	// ErrServerClosed is returned when registering a session on a closed Server.
	ErrServerClosed = errors.New("udprelay: server closed")
)

// ServerConfig configures optional behavior on Server.
type ServerConfig struct {
	// Now optionally overrides time.Now for expiry and policing checks.
	Now func() time.Time
	// CloseConnOnClose closes the underlying PacketConn when Close() is called.
	// Leave false when sharing a PacketConn with another demuxer (e.g. Edge).
	CloseConnOnClose bool
	// MaxSessions optionally caps the number of concurrent registered relay
	// sessions. Values <= 0 mean unlimited.
	MaxSessions int
}

// SessionConfig registers one bidirectional relay session between a client and
// a daemon, each authenticated by a distinct 128-bit peer token.
type SessionConfig struct {
	SessionID   string
	ClientToken [TokenSize]byte
	DaemonToken [TokenSize]byte
	ExpiresAt   time.Time
	// AllowPacket is an optional zero-queue Policing Drop predicate evaluated
	// before forwarding a non-empty datagram. If it returns false, the server
	// drops the packet immediately and NEVER sleeps or queues.
	AllowPacket func(bytes uint64, now time.Time) bool
	// OnBytes is an optional metering callback invoked after a datagram is
	// forwarded. ingress is the received datagram byte count; egress is the
	// transmitted datagram byte count.
	OnBytes func(ingress, egress uint64)
}

type peerEndpoint struct {
	ap   netip.AddrPort
	addr *net.UDPAddr
}

type relaySession struct {
	id          string
	clientToken [TokenSize]byte
	daemonToken [TokenSize]byte
	expiresAt   time.Time
	allowPacket func(bytes uint64, now time.Time) bool
	onBytes     func(ingress, egress uint64)

	clientAddr atomic.Pointer[peerEndpoint]
	daemonAddr atomic.Pointer[peerEndpoint]
}

type tokenBinding struct {
	session  *relaySession
	isClient bool
}

// Server forwards fixed-header UDP relay datagrams between registered
// (ClientToken <-> DaemonToken) pairs over a single UDP PacketConn.
//
// It can run standalone via Serve() or be invoked directly from a shared UDP
// demultiplexer (such as Edge's 41102/udp ftDemuxPacketConn) via HandlePacket.
type Server struct {
	pc          net.PacketConn
	now         func() time.Time
	closeConn   bool
	maxSessions int

	mu        sync.RWMutex
	bySession map[string]*relaySession
	byToken   map[[TokenSize]byte]tokenBinding

	closed    atomic.Bool
	serving   atomic.Bool
	serveDone chan struct{}
	closeOnce sync.Once
}

// NewServer constructs a UDP relay server bound to pc for outbound forwarding.
func NewServer(pc net.PacketConn, opts ...ServerConfig) *Server {
	var cfg ServerConfig
	if len(opts) > 0 {
		cfg = opts[0]
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Server{
		pc:          pc,
		now:         nowFn,
		closeConn:   cfg.CloseConnOnClose,
		maxSessions: cfg.MaxSessions,
		bySession:   make(map[string]*relaySession),
		byToken:     make(map[[TokenSize]byte]tokenBinding),
	}
}

// RegisterSession adds one active relay session to the forwarding table.
func (s *Server) RegisterSession(cfg SessionConfig) error {
	if s == nil {
		return ErrServerClosed
	}
	if s.closed.Load() {
		return ErrServerClosed
	}
	if cfg.SessionID == "" {
		return errors.New("udprelay: session ID is required")
	}
	if cfg.ClientToken == zeroToken || cfg.DaemonToken == zeroToken {
		return errors.New("udprelay: non-zero client and daemon tokens are required")
	}
	if cfg.ClientToken == cfg.DaemonToken {
		return errors.New("udprelay: client and daemon tokens must be distinct")
	}
	if cfg.ExpiresAt.IsZero() {
		return errors.New("udprelay: session expiry is required")
	}

	sess := &relaySession{
		id:          cfg.SessionID,
		clientToken: cfg.ClientToken,
		daemonToken: cfg.DaemonToken,
		expiresAt:   cfg.ExpiresAt.UTC(),
		allowPacket: cfg.AllowPacket,
		onBytes:     cfg.OnBytes,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() {
		return ErrServerClosed
	}
	if s.maxSessions > 0 && len(s.bySession) >= s.maxSessions {
		return errors.New("udprelay: max sessions limit reached")
	}
	if _, exists := s.bySession[cfg.SessionID]; exists {
		return fmt.Errorf("udprelay: session %q already registered", cfg.SessionID)
	}
	if _, exists := s.byToken[cfg.ClientToken]; exists {
		return errors.New("udprelay: client token already registered")
	}
	if _, exists := s.byToken[cfg.DaemonToken]; exists {
		return errors.New("udprelay: daemon token already registered")
	}
	s.bySession[cfg.SessionID] = sess
	s.byToken[cfg.ClientToken] = tokenBinding{session: sess, isClient: true}
	s.byToken[cfg.DaemonToken] = tokenBinding{session: sess, isClient: false}
	return nil
}

// RemoveSession removes a session and both of its tokens immediately.
func (s *Server) RemoveSession(sessionID string) {
	if s == nil || sessionID == "" {
		return
	}
	s.mu.Lock()
	sess, exists := s.bySession[sessionID]
	if exists {
		delete(s.bySession, sessionID)
		delete(s.byToken, sess.clientToken)
		delete(s.byToken, sess.daemonToken)
	}
	s.mu.Unlock()
}

// SessionCount returns the number of currently registered sessions.
func (s *Server) SessionCount() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	n := len(s.bySession)
	s.mu.RUnlock()
	return n
}

// ReapExpired removes all sessions whose ExpiresAt is not after now, returning
// the number of reaped sessions.
func (s *Server) ReapExpired(now time.Time) int {
	if s == nil {
		return 0
	}
	if now.IsZero() {
		now = s.now()
	}
	now = now.UTC()
	s.mu.Lock()
	reaped := 0
	for id, sess := range s.bySession {
		if !sess.expiresAt.After(now) {
			delete(s.bySession, id)
			delete(s.byToken, sess.clientToken)
			delete(s.byToken, sess.daemonToken)
			reaped++
		}
	}
	s.mu.Unlock()
	return reaped
}

// HandlePacket processes one incoming UDP datagram from a shared or standalone
// socket. Unknown, malformed, expired, or rate-policed packets are silently
// dropped with zero replies (zero amplification, zero blocking).
func (s *Server) HandlePacket(payload []byte, from *net.UDPAddr) {
	if s == nil || s.pc == nil || s.closed.Load() || !IsRelayPacket(payload) {
		return
	}
	fromAP, ok := addrPortFromUDPAddr(from)
	if !ok {
		return
	}

	var token [TokenSize]byte
	copy(token[:], payload[4:HeaderSize])

	s.mu.RLock()
	binding, exists := s.byToken[token]
	s.mu.RUnlock()
	if !exists {
		return
	}

	sess := binding.session
	now := s.now().UTC()
	if !sess.expiresAt.After(now) {
		return
	}

	// Dynamically learn or refresh sender's NATed UDP endpoint (supports 5G
	// CGNAT IP/port rebinding mid-session with zero mutex contention).
	var dst *peerEndpoint
	var dstToken [TokenSize]byte
	if binding.isClient {
		if cur := sess.clientAddr.Load(); cur == nil || cur.ap != fromAP {
			sess.clientAddr.Store(&peerEndpoint{
				ap:   fromAP,
				addr: udpAddrFromAddrPort(fromAP),
			})
		}
		dst = sess.daemonAddr.Load()
		dstToken = sess.daemonToken
	} else {
		if cur := sess.daemonAddr.Load(); cur == nil || cur.ap != fromAP {
			sess.daemonAddr.Store(&peerEndpoint{
				ap:   fromAP,
				addr: udpAddrFromAddrPort(fromAP),
			})
		}
		dst = sess.clientAddr.Load()
		dstToken = sess.clientToken
	}

	// 20-byte header-only packet: registration / keepalive only.
	if len(payload) == HeaderSize || dst == nil {
		return
	}

	pktBytes := uint64(len(payload))
	if sess.allowPacket != nil && !sess.allowPacket(pktBytes, now) {
		// Zero-queue Policing Drop: discard excess immediately without sleeping.
		return
	}

	bp := getPacketBuf(len(payload))
	out := (*bp)[:len(payload)]
	EncodeHeader(out, dstToken)
	copy(out[HeaderSize:], payload[HeaderSize:])
	n, err := s.pc.WriteTo(out, dst.addr)
	putPacketBuf(bp)

	if err == nil && n > 0 && sess.onBytes != nil {
		sess.onBytes(pktBytes, uint64(n))
	}
}

// Serve runs a standalone UDP read loop over s.pc until Close() is called or
// s.pc returns a fatal read error. Do not call Serve when another owner (such
// as Edge's ftDemuxPacketConn) is reading from s.pc and invoking HandlePacket.
func (s *Server) Serve() error {
	if s == nil || s.pc == nil {
		return ErrServerClosed
	}
	if s.closed.Load() {
		return ErrServerClosed
	}
	if !s.serving.CompareAndSwap(false, true) {
		return errors.New("udprelay: server already serving")
	}

	done := make(chan struct{})
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		s.serving.Store(false)
		return ErrServerClosed
	}
	s.serveDone = done
	s.mu.Unlock()
	defer func() {
		s.serving.Store(false)
		close(done)
	}()

	buf := make([]byte, maxPoolBufSize)
	for {
		if s.closed.Load() {
			return nil
		}
		n, from, err := s.pc.ReadFrom(buf)
		if err != nil {
			if s.closed.Load() || errors.Is(err, net.ErrClosed) {
				return nil
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			return err
		}
		if n < HeaderSize {
			continue
		}
		udpFrom, ok := from.(*net.UDPAddr)
		if !ok {
			if ap, valid := addrPortFromNetAddr(from); valid {
				udpFrom = udpAddrFromAddrPort(ap)
			} else {
				continue
			}
		}
		s.HandlePacket(buf[:n], udpFrom)
	}
}

// Close marks the server closed, clears all sessions, and stops Serve() if
// running. The underlying PacketConn is closed only if CloseConnOnClose was set.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	var closeErr error
	s.closeOnce.Do(func() {
		s.closed.Store(true)

		s.mu.Lock()
		clear(s.bySession)
		clear(s.byToken)
		serveDone := s.serveDone
		s.mu.Unlock()

		if s.pc != nil {
			if s.closeConn {
				closeErr = s.pc.Close()
			} else if serveDone != nil {
				_ = s.pc.SetReadDeadline(time.Now())
			}
		}
		if serveDone != nil {
			<-serveDone
		}
	})
	return closeErr
}
