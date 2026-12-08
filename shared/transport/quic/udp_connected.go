package quic

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/anytty/anytty/shared/netpath"
)

// connectedPacketConn wraps a 4-tuple connected *net.UDPConn as a
// net.PacketConn so quic-go uses fast O(1) connected UDP I/O (Read/Write)
// instead of unconnected sendto/recvfrom wildcard PCB lookups. On macOS XNU,
// unconnected wildcard UDP sockets degrade catastrophically when the kernel
// accumulates stale UDP PCBs, whereas 4-tuple connected sockets stay O(1).
type connectedPacketConn struct {
	conn   *net.UDPConn
	remote *net.UDPAddr
}

func newConnectedPacketConn(conn *net.UDPConn, remote *net.UDPAddr) *connectedPacketConn {
	return &connectedPacketConn{conn: conn, remote: remote}
}

func (c *connectedPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	n, err := c.conn.Read(p)
	return n, c.remote, err
}

func (c *connectedPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	return c.conn.Write(p)
}

func (c *connectedPacketConn) Close() error                       { return c.conn.Close() }
func (c *connectedPacketConn) LocalAddr() net.Addr                { return c.conn.LocalAddr() }
func (c *connectedPacketConn) SetDeadline(t time.Time) error      { return c.conn.SetDeadline(t) }
func (c *connectedPacketConn) SetReadDeadline(t time.Time) error  { return c.conn.SetReadDeadline(t) }
func (c *connectedPacketConn) SetWriteDeadline(t time.Time) error { return c.conn.SetWriteDeadline(t) }
func (c *connectedPacketConn) SetReadBuffer(bytes int) error      { return c.conn.SetReadBuffer(bytes) }
func (c *connectedPacketConn) SetWriteBuffer(bytes int) error     { return c.conn.SetWriteBuffer(bytes) }

// autoConnectPacketConn is a single-peer UDP server PacketConn that starts as
// an unconnected listener bound with SO_REUSEADDR/SO_REUSEPORT so any peer can
// initiate a QUIC handshake to its ephemeral port. On the very first received
// packet it promotes to a 4-tuple connected *net.UDPConn bound to the exact
// same local port, bypassing macOS XNU's slow wildcard PCB table for all
// subsequent media traffic. If authentication rejects that peer, Demote()
// reverts to listening on the same port for the legitimate peer.
type autoConnectPacketConn struct {
	mu        sync.RWMutex
	conn      *net.UDPConn
	connected bool
	closed    bool
	remote    *net.UDPAddr
	network   string
	bindIP    net.IP
	localPort int
}

func listenAutoConnectUDP(address string) (*autoConnectPacketConn, error) {
	udpAddr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, err
	}
	network := "udp4"
	if udpAddr.IP != nil && udpAddr.IP.To4() == nil {
		network = "udp6"
	}
	lc := net.ListenConfig{Control: reusePortControl}
	pc, err := lc.ListenPacket(context.Background(), network, address)
	if err != nil {
		return nil, err
	}
	uc, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return nil, errors.New("transport/quic: expected *net.UDPConn")
	}
	netpath.TuneUDPBuffers(uc)
	netpath.DisableUDPConnReset(uc)
	la := uc.LocalAddr().(*net.UDPAddr)
	var bindIP net.IP
	if la.IP != nil && !la.IP.IsUnspecified() {
		bindIP = append(net.IP(nil), la.IP...)
	}
	return &autoConnectPacketConn{
		conn:      uc,
		network:   network,
		bindIP:    bindIP,
		localPort: la.Port,
	}, nil
}

func (a *autoConnectPacketConn) promote(raddr *net.UDPAddr) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.connected || a.conn == nil || raddr == nil {
		return
	}
	localIP := a.bindIP
	if localIP == nil && raddr.IP != nil && raddr.IP.IsLoopback() {
		if a.network == "udp6" {
			localIP = net.IPv6loopback
		} else {
			localIP = net.IPv4(127, 0, 0, 1)
		}
	}
	d := net.Dialer{
		LocalAddr: &net.UDPAddr{IP: localIP, Port: a.localPort},
		Control:   reusePortControl,
	}
	c, err := d.Dial(a.network, raddr.String())
	if err != nil {
		return
	}
	uc, ok := c.(*net.UDPConn)
	if !ok {
		_ = c.Close()
		return
	}
	netpath.TuneUDPBuffers(uc)
	old := a.conn
	a.conn = uc
	a.remote = raddr
	a.connected = true
	_ = old.Close()
}

// Demote reverts a promoted connected socket back to an unconnected listener on
// the exact same local port (for example, if an unauthorized peer probed the
// port first and failed token authentication).
func (a *autoConnectPacketConn) Demote() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || !a.connected {
		return
	}
	bindAddr := (&net.UDPAddr{IP: a.bindIP, Port: a.localPort}).String()
	lc := net.ListenConfig{Control: reusePortControl}
	pc, err := lc.ListenPacket(context.Background(), a.network, bindAddr)
	if err != nil {
		return
	}
	uc, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return
	}
	netpath.TuneUDPBuffers(uc)
	netpath.DisableUDPConnReset(uc)
	old := a.conn
	a.conn = uc
	a.remote = nil
	a.connected = false
	_ = old.Close()
}

func (a *autoConnectPacketConn) IsConnected() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.connected
}

func (a *autoConnectPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		a.mu.RLock()
		conn := a.conn
		connected := a.connected
		remote := a.remote
		closed := a.closed
		a.mu.RUnlock()
		if closed || conn == nil {
			return 0, nil, net.ErrClosed
		}
		if connected {
			n, err := conn.Read(p)
			if err != nil && errors.Is(err, net.ErrClosed) {
				// Demote() may have swapped the socket out from under a blocked Read.
				a.mu.RLock()
				stillOpen := !a.closed
				a.mu.RUnlock()
				if stillOpen {
					continue
				}
			}
			return n, remote, err
		}
		n, raddr, err := conn.ReadFromUDP(p)
		if err == nil && raddr != nil {
			a.promote(raddr)
			return n, raddr, nil
		}
		if err != nil && errors.Is(err, net.ErrClosed) {
			a.mu.RLock()
			stillOpen := !a.closed
			a.mu.RUnlock()
			if stillOpen {
				continue
			}
		}
		return n, raddr, err
	}
}

func (a *autoConnectPacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	for attempt := 0; attempt < 2; attempt++ {
		a.mu.RLock()
		conn := a.conn
		connected := a.connected
		closed := a.closed
		a.mu.RUnlock()
		if closed || conn == nil {
			return 0, net.ErrClosed
		}
		var (
			n   int
			err error
		)
		if connected {
			n, err = conn.Write(p)
		} else {
			n, err = conn.WriteTo(p, addr)
		}
		if err != nil && errors.Is(err, net.ErrClosed) {
			a.mu.RLock()
			stillOpen := !a.closed
			a.mu.RUnlock()
			if stillOpen {
				continue
			}
		}
		return n, err
	}
	return 0, net.ErrClosed
}

func (a *autoConnectPacketConn) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	conn := a.conn
	a.mu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}

func (a *autoConnectPacketConn) LocalAddr() net.Addr {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn.LocalAddr()
}

func (a *autoConnectPacketConn) SetDeadline(t time.Time) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn.SetDeadline(t)
}

func (a *autoConnectPacketConn) SetReadDeadline(t time.Time) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn.SetReadDeadline(t)
}

func (a *autoConnectPacketConn) SetWriteDeadline(t time.Time) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn.SetWriteDeadline(t)
}

func (a *autoConnectPacketConn) SetReadBuffer(bytes int) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn.SetReadBuffer(bytes)
}

func (a *autoConnectPacketConn) SetWriteBuffer(bytes int) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.conn.SetWriteBuffer(bytes)
}
