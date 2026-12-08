package nattest

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"
)

const defaultRecvQueueLimit = 1024

type publicEndpoint interface {
	deliverInbound(src, dst netip.AddrPort, payload []byte)
	closeEndpoint()
}

// World is an isolated, in-process virtual network topology containing public
// hosts (such as STUN servers or relays) and virtual NAT routers. All packet
// delivery happens purely in memory with zero external network I/O.
type World struct {
	mu        sync.RWMutex
	endpoints map[netip.Addr]publicEndpoint
	closed    bool
}

// NewWorld constructs an empty virtual network world.
func NewWorld() *World {
	return &World{
		endpoints: make(map[netip.Addr]publicEndpoint),
	}
}

// AddPublicHost registers a public host with no NAT translation at ip and
// returns its Node for binding UDP sockets.
func (w *World) AddPublicHost(ip netip.Addr) (*Node, error) {
	ip = ip.Unmap()
	if !ip.IsValid() {
		return nil, errors.New("nattest: invalid public host IP")
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, net.ErrClosed
	}
	if _, exists := w.endpoints[ip]; exists {
		return nil, fmt.Errorf("nattest: public IP %s already registered", ip)
	}

	node := newNode(w, nil, ip)
	w.endpoints[ip] = &publicHost{node: node}
	return node, nil
}

// getOrAddPublicHost returns an existing public host Node for ip or creates a
// new one if ip is not yet registered. It returns an error if ip belongs to a
// NAT router.
func (w *World) getOrAddPublicHost(ip netip.Addr) (*Node, error) {
	ip = ip.Unmap()
	if !ip.IsValid() {
		return nil, errors.New("nattest: invalid public host IP")
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, net.ErrClosed
	}
	if ep, exists := w.endpoints[ip]; exists {
		host, ok := ep.(*publicHost)
		if !ok {
			return nil, fmt.Errorf("nattest: public IP %s is registered as a NAT, not a public host", ip)
		}
		return host.node, nil
	}

	node := newNode(w, nil, ip)
	w.endpoints[ip] = &publicHost{node: node}
	return node, nil
}

// AddNAT registers a virtual NAT router at cfg.PublicIP.
func (w *World) AddNAT(cfg NATConfig) (*NAT, error) {
	cfg.PublicIP = cfg.PublicIP.Unmap()
	if !cfg.PublicIP.IsValid() {
		return nil, errors.New("nattest: invalid NAT public IP")
	}
	if cfg.PortBlockMin > 0 && cfg.PortBlockMax > 0 && cfg.PortBlockMin > cfg.PortBlockMax {
		return nil, fmt.Errorf("nattest: invalid port block [%d, %d]", cfg.PortBlockMin, cfg.PortBlockMax)
	}
	if cfg.LowPortInject < 0 {
		return nil, fmt.Errorf("nattest: invalid LowPortInject %d", cfg.LowPortInject)
	}
	if cfg.Latency < 0 {
		return nil, fmt.Errorf("nattest: invalid negative Latency %v", cfg.Latency)
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, net.ErrClosed
	}
	if _, exists := w.endpoints[cfg.PublicIP]; exists {
		return nil, fmt.Errorf("nattest: public IP %s already registered", cfg.PublicIP)
	}

	n := newNAT(w, cfg)
	w.endpoints[cfg.PublicIP] = n
	return n, nil
}

// Close shuts down all public hosts, NAT routers, sockets, and pending delayed
// deliveries in the world.
func (w *World) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	eps := make([]publicEndpoint, 0, len(w.endpoints))
	for _, ep := range w.endpoints {
		eps = append(eps, ep)
	}
	w.endpoints = make(map[netip.Addr]publicEndpoint)
	w.mu.Unlock()

	for _, ep := range eps {
		ep.closeEndpoint()
	}
	return nil
}

func (w *World) route(src, dst netip.AddrPort, payload []byte) {
	w.mu.RLock()
	if w.closed {
		w.mu.RUnlock()
		return
	}
	ep := w.endpoints[dst.Addr().Unmap()]
	w.mu.RUnlock()

	if ep == nil {
		return
	}
	ep.deliverInbound(src, dst, payload)
}

func (w *World) rebindNAT(n *NAT, newPublicIP netip.Addr) error {
	newPublicIP = newPublicIP.Unmap()
	if !newPublicIP.IsValid() {
		return errors.New("nattest: invalid rebind public IP")
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return net.ErrClosed
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return net.ErrClosed
	}

	oldIP := n.publicIP
	if newPublicIP != oldIP {
		if _, exists := w.endpoints[newPublicIP]; exists {
			return fmt.Errorf("nattest: public IP %s already registered", newPublicIP)
		}
		delete(w.endpoints, oldIP)
		w.endpoints[newPublicIP] = n
		n.publicIP = newPublicIP
	}
	n.resetMappingsLocked()
	return nil
}

func (w *World) removeNAT(n *NAT) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}

	n.mu.Lock()
	ip := n.publicIP
	n.mu.Unlock()

	if cur, ok := w.endpoints[ip]; ok && cur == n {
		delete(w.endpoints, ip)
	}
}

type publicHost struct {
	node *Node
}

func (h *publicHost) deliverInbound(src, dst netip.AddrPort, payload []byte) {
	h.node.deliverLocal(src, dst.Port(), payload)
}

func (h *publicHost) closeEndpoint() {
	_ = h.node.Close()
}

// Node represents a virtual host stack (either directly on the public network
// or behind a virtual NAT router). It owns UDP sockets created via ListenUDP.
type Node struct {
	world *World
	nat   *NAT
	ip    netip.Addr

	mu       sync.Mutex
	conns    map[uint16]*PacketConn
	nextPort uint16
	closed   bool
}

func newNode(world *World, nat *NAT, ip netip.Addr) *Node {
	return &Node{
		world:    world,
		nat:      nat,
		ip:       ip.Unmap(),
		conns:    make(map[uint16]*PacketConn),
		nextPort: 49152,
	}
}

// IP returns the node's local IP address (public IP for a public host, private
// LAN IP for a host behind a NAT).
func (n *Node) IP() netip.Addr {
	return n.ip
}

// NAT returns the NAT router this node sits behind, or nil for a public host.
func (n *Node) NAT() *NAT {
	return n.nat
}

// ListenUDP creates a virtual UDP PacketConn bound to (n.IP(), port). If port
// is 0, an ephemeral port in [49152, 65535] is assigned.
func (n *Node) ListenUDP(port uint16) (*PacketConn, error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.closed {
		return nil, net.ErrClosed
	}

	if port == 0 {
		var allocated uint16
		const (
			ephemeralMin = 49152
			ephemeralMax = 65535
			span         = ephemeralMax - ephemeralMin + 1
		)
		for i := 0; i < span; i++ {
			candidate := n.nextPort
			if n.nextPort == ephemeralMax {
				n.nextPort = ephemeralMin
			} else {
				n.nextPort++
			}
			if _, used := n.conns[candidate]; !used {
				allocated = candidate
				break
			}
		}
		if allocated == 0 {
			return nil, errors.New("nattest: no ephemeral ports available")
		}
		port = allocated
	} else {
		if _, used := n.conns[port]; used {
			return nil, fmt.Errorf("nattest: address %s already in use", netip.AddrPortFrom(n.ip, port))
		}
	}

	c := &PacketConn{
		node:         n,
		local:        netip.AddrPortFrom(n.ip, port),
		readNotifyCh: make(chan struct{}, 1),
		deadlineCh:   make(chan struct{}),
		closeCh:      make(chan struct{}),
	}
	n.conns[port] = c
	return c, nil
}

// Close closes all sockets bound on this node.
func (n *Node) Close() error {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return nil
	}
	n.closed = true
	conns := make([]*PacketConn, 0, len(n.conns))
	for _, c := range n.conns {
		conns = append(conns, c)
	}
	n.conns = make(map[uint16]*PacketConn)
	n.mu.Unlock()

	for _, c := range conns {
		c.closeLocal()
	}
	return nil
}

func (n *Node) removeConn(port uint16, c *PacketConn) {
	n.mu.Lock()
	if cur, ok := n.conns[port]; ok && cur == c {
		delete(n.conns, port)
	}
	n.mu.Unlock()
}

func (n *Node) send(localPort uint16, dst netip.AddrPort, payload []byte) {
	src := netip.AddrPortFrom(n.ip, localPort)
	if n.nat != nil {
		n.nat.sendOutbound(src, dst, payload)
		return
	}
	n.world.route(src, dst, payload)
}

func (n *Node) deliverLocal(src netip.AddrPort, dstPort uint16, payload []byte) {
	n.mu.Lock()
	c := n.conns[dstPort]
	n.mu.Unlock()
	if c == nil {
		return
	}
	c.enqueue(src, payload)
}

type queuedPacket struct {
	src     netip.AddrPort
	payload []byte
}

// PacketConn is an in-process virtual UDP socket implementing net.PacketConn.
type PacketConn struct {
	node  *Node
	local netip.AddrPort

	mu            sync.Mutex
	queue         []queuedPacket
	readNotifyCh  chan struct{}
	deadlineCh    chan struct{}
	closeCh       chan struct{}
	readDeadline  time.Time
	writeDeadline time.Time
	closed        bool
}

var _ net.PacketConn = (*PacketConn)(nil)

// LocalAddr returns the socket's local *net.UDPAddr.
func (c *PacketConn) LocalAddr() net.Addr {
	return udpAddrFromAddrPort(c.local)
}

// LocalAddrPort returns the socket's local netip.AddrPort.
func (c *PacketConn) LocalAddrPort() netip.AddrPort {
	return c.local
}

// ReadFrom reads the next queued datagram into p, respecting read deadlines and
// Close().
func (c *PacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return 0, nil, &net.OpError{
				Op:   "read",
				Net:  "udp",
				Addr: c.LocalAddr(),
				Err:  net.ErrClosed,
			}
		}
		if !c.readDeadline.IsZero() && !c.readDeadline.After(time.Now()) {
			c.mu.Unlock()
			return 0, nil, &net.OpError{
				Op:   "read",
				Net:  "udp",
				Addr: c.LocalAddr(),
				Err:  os.ErrDeadlineExceeded,
			}
		}
		if len(c.queue) > 0 {
			pkt := c.queue[0]
			c.queue[0] = queuedPacket{}
			c.queue = c.queue[1:]
			if len(c.queue) == 0 {
				c.queue = nil
			} else {
				select {
				case c.readNotifyCh <- struct{}{}:
				default:
				}
			}
			c.mu.Unlock()
			n := copy(p, pkt.payload)
			return n, udpAddrFromAddrPort(pkt.src), nil
		}

		deadline := c.readDeadline
		deadlineCh := c.deadlineCh
		closeCh := c.closeCh
		notifyCh := c.readNotifyCh
		c.mu.Unlock()

		var timer *time.Timer
		var timerCh <-chan time.Time
		if !deadline.IsZero() {
			wait := time.Until(deadline)
			if wait <= 0 {
				return 0, nil, &net.OpError{
					Op:   "read",
					Net:  "udp",
					Addr: c.LocalAddr(),
					Err:  os.ErrDeadlineExceeded,
				}
			}
			timer = time.NewTimer(wait)
			timerCh = timer.C
		}

		select {
		case <-notifyCh:
			if timer != nil {
				timer.Stop()
			}
		case <-deadlineCh:
			if timer != nil {
				timer.Stop()
			}
		case <-closeCh:
			if timer != nil {
				timer.Stop()
			}
			return 0, nil, &net.OpError{
				Op:   "read",
				Net:  "udp",
				Addr: c.LocalAddr(),
				Err:  net.ErrClosed,
			}
		case <-timerCh:
			return 0, nil, &net.OpError{
				Op:   "read",
				Net:  "udp",
				Addr: c.LocalAddr(),
				Err:  os.ErrDeadlineExceeded,
			}
		}
	}
}

// WriteTo sends a datagram to addr through the virtual network.
func (c *PacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	if addr == nil {
		return 0, &net.OpError{
			Op:   "write",
			Net:  "udp",
			Addr: c.LocalAddr(),
			Err:  errors.New("missing destination address"),
		}
	}

	c.mu.Lock()
	closed := c.closed
	wd := c.writeDeadline
	c.mu.Unlock()

	if closed {
		return 0, &net.OpError{
			Op:   "write",
			Net:  "udp",
			Addr: c.LocalAddr(),
			Err:  net.ErrClosed,
		}
	}
	if !wd.IsZero() && !wd.After(time.Now()) {
		return 0, &net.OpError{
			Op:   "write",
			Net:  "udp",
			Addr: c.LocalAddr(),
			Err:  os.ErrDeadlineExceeded,
		}
	}

	dst, err := addrPortFromNetAddr(addr)
	if err != nil {
		return 0, &net.OpError{
			Op:   "write",
			Net:  "udp",
			Addr: c.LocalAddr(),
			Err:  err,
		}
	}

	payload := append([]byte(nil), p...)
	c.node.send(c.local.Port(), dst, payload)
	return len(p), nil
}

// Close closes the socket and unblocks any pending ReadFrom calls.
func (c *PacketConn) Close() error {
	if c.closeLocal() {
		c.node.removeConn(c.local.Port(), c)
	}
	return nil
}

func (c *PacketConn) closeLocal() bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	c.closed = true
	c.queue = nil
	close(c.closeCh)
	c.mu.Unlock()
	return true
}

// SetDeadline sets both the read and write deadlines.
func (c *PacketConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDeadline = t
	c.writeDeadline = t
	close(c.deadlineCh)
	c.deadlineCh = make(chan struct{})
	c.mu.Unlock()
	return nil
}

// SetReadDeadline sets the deadline for future and in-progress ReadFrom calls.
func (c *PacketConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDeadline = t
	close(c.deadlineCh)
	c.deadlineCh = make(chan struct{})
	c.mu.Unlock()
	return nil
}

// SetWriteDeadline sets the deadline for future WriteTo calls.
func (c *PacketConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.writeDeadline = t
	c.mu.Unlock()
	return nil
}

func (c *PacketConn) enqueue(src netip.AddrPort, payload []byte) {
	c.mu.Lock()
	if c.closed || len(c.queue) >= defaultRecvQueueLimit {
		c.mu.Unlock()
		return
	}
	c.queue = append(c.queue, queuedPacket{
		src:     src,
		payload: append([]byte(nil), payload...),
	})
	select {
	case c.readNotifyCh <- struct{}{}:
	default:
	}
	c.mu.Unlock()
}

func udpAddrFromAddrPort(ap netip.AddrPort) *net.UDPAddr {
	return &net.UDPAddr{
		IP:   net.IP(ap.Addr().Unmap().AsSlice()),
		Port: int(ap.Port()),
	}
}

func addrPortFromNetAddr(addr net.Addr) (netip.AddrPort, error) {
	switch a := addr.(type) {
	case *net.UDPAddr:
		if a == nil || a.Port <= 0 || a.Port > 65535 {
			return netip.AddrPort{}, fmt.Errorf("invalid UDP address %v", addr)
		}
		ip, ok := netip.AddrFromSlice(a.IP)
		if !ok {
			return netip.AddrPort{}, fmt.Errorf("invalid UDP IP %v", a.IP)
		}
		return netip.AddrPortFrom(ip.Unmap(), uint16(a.Port)), nil
	default:
		ap, err := netip.ParseAddrPort(addr.String())
		if err != nil {
			return netip.AddrPort{}, err
		}
		if ap.Port() == 0 {
			return netip.AddrPort{}, fmt.Errorf("invalid UDP port 0 in %s", addr.String())
		}
		return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()), nil
	}
}
