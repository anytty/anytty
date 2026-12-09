package udprelay

import (
	"crypto/subtle"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/shared/netpath"
)

const (
	// DefaultKeepAliveInterval is the default period for 20-byte relay
	// registration/keepalive packets.
	DefaultKeepAliveInterval = 10 * time.Second
)

// ConnConfig configures a client or daemon relay PacketConn wrapper.
type ConnConfig struct {
	// KeepAliveInterval overrides DefaultKeepAliveInterval (10s) when > 0.
	KeepAliveInterval time.Duration
	// DisableKeepAlive disables periodic background keepalives (useful in
	// deterministic unit tests). An initial registration packet is still sent
	// on startup unless SkipInitialRegister is also true.
	DisableKeepAlive bool
	// SkipInitialRegister skips the immediate startup 20-byte registration
	// packet when true (useful for tests exercising passive receive).
	SkipInitialRegister bool
	// KeepUnderlyingOpen leaves the wrapped net.PacketConn open on Close().
	// By default (false), Close() closes the wrapped net.PacketConn.
	KeepUnderlyingOpen bool
}

// Conn wraps a net.PacketConn to encapsulate/decapsulate the fixed 20-byte
// udprelay header while presenting a constant PeerAddr() to quic-go.
type Conn struct {
	pc                net.PacketConn
	connectedUDP      *net.UDPConn
	relayAddr         *net.UDPAddr
	relayAddrPort     netip.AddrPort
	peerAddr          *net.UDPAddr
	sendToken         [TokenSize]byte
	expectedRecvToken [TokenSize]byte
	keepUnderlying    bool

	closed        atomic.Bool
	closeOnce     sync.Once
	stopCh        chan struct{}
	keepAliveDone chan struct{}
}

var _ net.PacketConn = (*Conn)(nil)

// NewConn wraps pc to relay QUIC datagrams through relayAddr using sendToken
// for outbound packets and verifying expectedRecvToken on inbound packets.
func NewConn(
	pc net.PacketConn,
	relayAddr *net.UDPAddr,
	sendToken, expectedRecvToken [TokenSize]byte,
	cfg ConnConfig,
) *Conn {
	var connectedUDP *net.UDPConn
	if uc, ok := pc.(*net.UDPConn); ok && uc != nil {
		netpath.TuneUDPBuffers(uc)
		netpath.DisableUDPConnReset(uc)
		if uc.RemoteAddr() != nil {
			connectedUDP = uc
		}
	}

	ap, _ := addrPortFromUDPAddr(relayAddr)
	clonedRelay := cloneUDPAddr(relayAddr)
	if ap.IsValid() {
		clonedRelay = udpAddrFromAddrPort(ap)
	}

	c := &Conn{
		pc:                pc,
		connectedUDP:      connectedUDP,
		relayAddr:         clonedRelay,
		relayAddrPort:     ap,
		peerAddr:          cloneUDPAddr(clonedRelay),
		sendToken:         sendToken,
		expectedRecvToken: expectedRecvToken,
		keepUnderlying:    cfg.KeepUnderlyingOpen,
		stopCh:            make(chan struct{}),
		keepAliveDone:     make(chan struct{}),
	}

	if !cfg.SkipInitialRegister {
		c.sendKeepAlive()
	}

	if cfg.DisableKeepAlive {
		close(c.keepAliveDone)
	} else {
		interval := cfg.KeepAliveInterval
		if interval <= 0 {
			interval = DefaultKeepAliveInterval
		}
		go c.keepAliveLoop(interval)
	}

	return c
}

// PeerAddr returns a constant synthetic peer UDP address so quic-go observes a
// stable remote endpoint across NAT rebinding.
func (c *Conn) PeerAddr() *net.UDPAddr {
	if c == nil {
		return nil
	}
	return cloneUDPAddr(c.peerAddr)
}

func (c *Conn) sendKeepAlive() {
	if c == nil || c.pc == nil || c.relayAddr == nil || c.closed.Load() {
		return
	}
	var hdr [HeaderSize]byte
	EncodeHeader(hdr[:], c.sendToken)
	if c.connectedUDP != nil {
		_, _ = c.connectedUDP.Write(hdr[:])
		return
	}
	_, _ = c.pc.WriteTo(hdr[:], c.relayAddr)
}

func (c *Conn) keepAliveLoop(interval time.Duration) {
	defer close(c.keepAliveDone)

	// Short startup burst helps simultaneous client/daemon dial survive a
	// single dropped registration packet before QUIC Initial completes.
	for _, delay := range []time.Duration{50 * time.Millisecond, 150 * time.Millisecond} {
		timer := time.NewTimer(delay)
		select {
		case <-c.stopCh:
			timer.Stop()
			return
		case <-timer.C:
			c.sendKeepAlive()
		}
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.sendKeepAlive()
		}
	}
}

// ReadFrom reads the next valid inner datagram from the relay, silently
// skipping stray packets, wrong tokens, or 20-byte keepalives.
func (c *Conn) ReadFrom(p []byte) (int, net.Addr, error) {
	if c == nil || c.pc == nil || c.closed.Load() {
		return 0, nil, net.ErrClosed
	}

	need := HeaderSize + len(p)
	if need < defaultPoolBufSize {
		need = defaultPoolBufSize
	}
	bp := getPacketBuf(need)
	defer putPacketBuf(bp)
	buf := (*bp)[:need]

	for {
		if c.closed.Load() {
			return 0, nil, net.ErrClosed
		}
		var (
			n    int
			from net.Addr
			err  error
		)
		if c.connectedUDP != nil {
			n, err = c.connectedUDP.Read(buf)
		} else {
			n, from, err = c.pc.ReadFrom(buf)
		}
		if err != nil {
			if c.closed.Load() {
				return 0, nil, net.ErrClosed
			}
			if c.connectedUDP != nil && isTransientReadError(err) {
				continue
			}
			return 0, nil, err
		}
		if n <= HeaderSize || !IsRelayPacket(buf[:n]) {
			continue
		}
		if c.connectedUDP == nil && c.relayAddrPort.IsValid() {
			fromAP, ok := addrPortFromNetAddr(from)
			if !ok || fromAP != c.relayAddrPort {
				continue
			}
		}
		if subtle.ConstantTimeCompare(buf[4:HeaderSize], c.expectedRecvToken[:]) != 1 {
			continue
		}
		copied := copy(p, buf[HeaderSize:n])
		return copied, c.peerAddr, nil
	}
}

// WriteTo encapsulates p with the fixed 20-byte relay header and sends it to
// relayAddr.
func (c *Conn) WriteTo(p []byte, _ net.Addr) (int, error) {
	if c == nil || c.pc == nil || c.relayAddr == nil || c.closed.Load() {
		return 0, net.ErrClosed
	}

	total := HeaderSize + len(p)
	bp := getPacketBuf(total)
	out := (*bp)[:total]
	EncodeHeader(out, c.sendToken)
	copy(out[HeaderSize:], p)
	var (
		n   int
		err error
	)
	if c.connectedUDP != nil {
		n, err = c.connectedUDP.Write(out)
	} else {
		n, err = c.pc.WriteTo(out, c.relayAddr)
	}
	putPacketBuf(bp)
	if err != nil {
		return 0, err
	}
	if n <= HeaderSize {
		return 0, nil
	}
	return n - HeaderSize, nil
}

// LocalAddr returns the local network address of the underlying PacketConn.
func (c *Conn) LocalAddr() net.Addr {
	if c == nil || c.pc == nil {
		return nil
	}
	return c.pc.LocalAddr()
}

// SetDeadline sets the read and write deadlines on the underlying PacketConn.
func (c *Conn) SetDeadline(t time.Time) error {
	if c == nil || c.pc == nil {
		return net.ErrClosed
	}
	return c.pc.SetDeadline(t)
}

// SetReadDeadline sets the read deadline on the underlying PacketConn.
func (c *Conn) SetReadDeadline(t time.Time) error {
	if c == nil || c.pc == nil {
		return net.ErrClosed
	}
	return c.pc.SetReadDeadline(t)
}

// SetWriteDeadline sets the write deadline on the underlying PacketConn.
func (c *Conn) SetWriteDeadline(t time.Time) error {
	if c == nil || c.pc == nil {
		return net.ErrClosed
	}
	return c.pc.SetWriteDeadline(t)
}

// Close stops keepalives cleanly and closes the underlying PacketConn unless
// KeepUnderlyingOpen was configured.
func (c *Conn) Close() error {
	if c == nil {
		return nil
	}
	var closeErr error
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		close(c.stopCh)
		if c.pc != nil {
			if c.keepUnderlying {
				_ = c.pc.SetReadDeadline(time.Now())
			} else {
				closeErr = c.pc.Close()
			}
		}
		<-c.keepAliveDone
	})
	return closeErr
}
