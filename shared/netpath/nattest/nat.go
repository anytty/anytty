package nattest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"
)

// MappingBehavior defines how a virtual NAT router maps internal (IP, port)
// endpoints to external ports per RFC 4787 §4.1.
type MappingBehavior int

const (
	// MappingEIM (Endpoint-Independent Mapping): reuses the same external port
	// for all destinations from a given internal (IP, port).
	MappingEIM MappingBehavior = iota
	// MappingADM (Address-Dependent Mapping): reuses the same external port for
	// the same destination IP across different destination ports, but allocates
	// a different external port for a different destination IP.
	MappingADM
	// MappingAPDM (Address- and Port-Dependent Mapping / Symmetric NAT):
	// allocates a distinct external port for each (destination IP, destination port).
	MappingAPDM
)

func (m MappingBehavior) String() string {
	switch m {
	case MappingEIM:
		return "EIM"
	case MappingADM:
		return "ADM"
	case MappingAPDM:
		return "APDM"
	default:
		return fmt.Sprintf("MappingBehavior(%d)", int(m))
	}
}

// FilteringBehavior defines how a virtual NAT router filters inbound packets
// arriving at an active external mapping per RFC 4787 §5.
type FilteringBehavior int

const (
	// FilterOpen allows inbound packets from any remote endpoint to any active
	// mapping without restriction.
	FilterOpen FilteringBehavior = iota
	// FilterEIF (Endpoint-Independent Filtering): allows inbound packets from
	// any external (IP, port) to an active mapping.
	FilterEIF
	// FilterADF (Address-Dependent Filtering): allows inbound packets to a
	// mapping only from an external IP to which the internal endpoint has
	// previously sent a packet via that mapping (any port on that IP).
	FilterADF
	// FilterAPDF (Address- and Port-Dependent Filtering): allows inbound packets
	// to a mapping only from an external (IP, port) to which the internal
	// endpoint has previously sent a packet via that mapping.
	FilterAPDF
	// FilterBlockAllUDP drops all UDP traffic traversing the NAT (both outbound
	// and inbound), simulating a UDP-blocking firewall.
	FilterBlockAllUDP
)

func (f FilteringBehavior) String() string {
	switch f {
	case FilterOpen:
		return "Open"
	case FilterEIF:
		return "EIF"
	case FilterADF:
		return "ADF"
	case FilterAPDF:
		return "APDF"
	case FilterBlockAllUDP:
		return "BlockAllUDP"
	default:
		return fmt.Sprintf("FilteringBehavior(%d)", int(f))
	}
}

// Direction indicates whether a packet is traversing a NAT outbound or inbound.
type Direction int

const (
	DirectionOutbound Direction = iota
	DirectionInbound
)

func (d Direction) String() string {
	switch d {
	case DirectionOutbound:
		return "outbound"
	case DirectionInbound:
		return "inbound"
	default:
		return fmt.Sprintf("Direction(%d)", int(d))
	}
}

// Packet describes an in-flight datagram observed on the WAN side of a NAT.
type Packet struct {
	Direction Direction
	Src       netip.AddrPort
	Dst       netip.AddrPort
	Payload   []byte
}

// NATConfig configures a virtual NAT router in a World.
type NATConfig struct {
	// PublicIP is the NAT router's public IPv4 or IPv6 address.
	PublicIP netip.Addr
	// Mapping selects EIM, ADM, or APDM (Symmetric) port mapping behavior.
	Mapping MappingBehavior
	// Filtering selects Open, EIF, ADF, APDF, or BlockAllUDP filtering behavior.
	Filtering FilteringBehavior
	// LowPortInject causes the first N newly created NAT mappings to allocate
	// ports < 1024 (e.g., 80, 443, 500). For mapped ports < 1024, inbound
	// packets are dropped except RFC 5389 STUN Binding Success responses from
	// a previously contacted peer, simulating China Telecom 5G CGNAT low-port
	// blackholes where STUN can still discover the bad mapped port.
	LowPortInject int
	// PortBlockMin and PortBlockMax optionally constrain normal external port
	// allocation to an inclusive range (e.g., RFC 7422 CGNAT port blocks).
	// When both are 0, defaults to [40000, 65000].
	PortBlockMin uint16
	PortBlockMax uint16
	// Latency adds a deterministic one-way delay per direction traversing this NAT.
	Latency time.Duration
	// DropEveryN deterministically drops every Nth packet (1-indexed) traversing
	// the NAT router when > 0.
	DropEveryN int
	// DropPredicate is an optional deterministic hook evaluated for each packet
	// traversing the NAT. Returning true drops the packet.
	DropPredicate func(pkt Packet) bool
	// Hairpin enables RFC 4787 §6 NAT hairpinning for packets sent from behind
	// the NAT to the NAT's own PublicIP.
	Hairpin bool
}

var lowPortPool = []uint16{80, 443, 500, 123, 53, 161, 514, 631, 749, 993}

type mappingKey struct {
	internal netip.AddrPort
	dstIP    netip.Addr
	dstPort  uint16
}

type natMapping struct {
	key          mappingKey
	internal     netip.AddrPort
	extPort      uint16
	allowedIPs   map[netip.Addr]struct{}
	allowedPeers map[netip.AddrPort]struct{}
}

// NAT represents a virtual NAT router registered in a World.
type NAT struct {
	world *World
	cfg   NATConfig

	mu               sync.Mutex
	publicIP         netip.Addr
	nodes            map[netip.Addr]*Node
	nextPrivateHost  uint32
	mappings         map[mappingKey]*natMapping
	byExtPort        map[uint16]*natMapping
	portMin          uint16
	portMax          uint16
	nextPort         uint16
	lowPortAllocated int
	pktSeq           int
	closed           bool

	delay delayQueue
}

func newNAT(world *World, cfg NATConfig) *NAT {
	portMin, portMax := cfg.PortBlockMin, cfg.PortBlockMax
	switch {
	case portMin == 0 && portMax == 0:
		portMin, portMax = 40000, 65000
	case portMin > 0 && portMax == 0:
		portMax = 65535
	case portMin == 0 && portMax > 0:
		if portMax < 1024 {
			portMin = 1
		} else {
			portMin = 1024
		}
	}

	return &NAT{
		world:           world,
		cfg:             cfg,
		publicIP:        cfg.PublicIP.Unmap(),
		nodes:           make(map[netip.Addr]*Node),
		nextPrivateHost: 2,
		mappings:        make(map[mappingKey]*natMapping),
		byExtPort:       make(map[uint16]*natMapping),
		portMin:         portMin,
		portMax:         portMax,
		nextPort:        portMin,
	}
}

// PublicIP returns the NAT router's current public IP address.
func (n *NAT) PublicIP() netip.Addr {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.publicIP
}

// Config returns a copy of the NAT router's configuration with its current PublicIP.
func (n *NAT) Config() NATConfig {
	n.mu.Lock()
	defer n.mu.Unlock()
	cfg := n.cfg
	cfg.PublicIP = n.publicIP
	return cfg
}

// MappingCount returns the number of currently active NAT mappings.
func (n *NAT) MappingCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.byExtPort)
}

// AddNode attaches a virtual host with privateIP behind this NAT router.
func (n *NAT) AddNode(privateIP netip.Addr) (*Node, error) {
	privateIP = privateIP.Unmap()
	if !privateIP.IsValid() {
		return nil, errors.New("nattest: invalid private IP")
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return nil, net.ErrClosed
	}
	if privateIP.Is4() != n.publicIP.Is4() {
		return nil, fmt.Errorf("nattest: private IP %s address family does not match NAT public IP %s", privateIP, n.publicIP)
	}
	if _, exists := n.nodes[privateIP]; exists {
		return nil, fmt.Errorf("nattest: private IP %s already exists behind NAT %s", privateIP, n.publicIP)
	}

	node := newNode(n.world, n, privateIP)
	n.nodes[privateIP] = node
	return node, nil
}

// NewNode attaches a virtual host behind this NAT router with an automatically
// assigned private IP (10.0.x.y for IPv4 or fd00::x for IPv6).
func (n *NAT) NewNode() (*Node, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return nil, net.ErrClosed
	}

	for {
		host := n.nextPrivateHost
		n.nextPrivateHost++

		var ip netip.Addr
		if n.publicIP.Is4() {
			if host > 0x00fffffe {
				return nil, errors.New("nattest: exhausted private IPv4 pool")
			}
			var b [4]byte
			b[0] = 10
			b[1] = byte((host >> 16) & 0xff)
			b[2] = byte((host >> 8) & 0xff)
			b[3] = byte(host & 0xff)
			ip = netip.AddrFrom4(b)
		} else {
			var b [16]byte
			b[0] = 0xfd
			binary.BigEndian.PutUint32(b[12:], host)
			ip = netip.AddrFrom16(b)
		}

		if _, exists := n.nodes[ip]; exists {
			continue
		}
		node := newNode(n.world, n, ip)
		n.nodes[ip] = node
		return node, nil
	}
}

// Rebind changes the NAT router's public IP address in the World and flushes
// all existing NAT port mappings, simulating live 5G CGNAT IP/port rebinding.
func (n *NAT) Rebind(newPublicIP netip.Addr) error {
	return n.world.rebindNAT(n, newPublicIP)
}

// ResetMappings flushes all active NAT port mappings without changing PublicIP.
func (n *NAT) ResetMappings() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.resetMappingsLocked()
}

func (n *NAT) resetMappingsLocked() {
	n.mappings = make(map[mappingKey]*natMapping)
	n.byExtPort = make(map[uint16]*natMapping)
}

// Close shuts down the NAT router, unregisters it from its World, closes all
// nodes behind it, and cancels any pending delayed packets.
func (n *NAT) Close() error {
	n.world.removeNAT(n)
	n.closeEndpoint()
	return nil
}

func (n *NAT) closeEndpoint() {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.closed = true
	nodes := make([]*Node, 0, len(n.nodes))
	for _, node := range n.nodes {
		nodes = append(nodes, node)
	}
	n.nodes = make(map[netip.Addr]*Node)
	n.resetMappingsLocked()
	n.mu.Unlock()

	n.delay.close()
	for _, node := range nodes {
		_ = node.Close()
	}
}

func (n *NAT) makeMappingKey(internal, dst netip.AddrPort) mappingKey {
	switch n.cfg.Mapping {
	case MappingEIM:
		return mappingKey{internal: internal}
	case MappingADM:
		return mappingKey{internal: internal, dstIP: dst.Addr().Unmap()}
	case MappingAPDM:
		return mappingKey{internal: internal, dstIP: dst.Addr().Unmap(), dstPort: dst.Port()}
	default:
		return mappingKey{internal: internal}
	}
}

func (n *NAT) allocateExternalPortLocked() (uint16, bool) {
	if n.lowPortAllocated < n.cfg.LowPortInject {
		// Try curated realistic low ports first (80, 443, 500, ...).
		if n.lowPortAllocated < len(lowPortPool) {
			candidate := lowPortPool[n.lowPortAllocated]
			if _, used := n.byExtPort[candidate]; !used {
				n.lowPortAllocated++
				return candidate, true
			}
		}
		for _, candidate := range lowPortPool {
			if _, used := n.byExtPort[candidate]; !used {
				n.lowPortAllocated++
				return candidate, true
			}
		}
		for p := uint16(1); p < 1024; p++ {
			if _, used := n.byExtPort[p]; !used {
				n.lowPortAllocated++
				return p, true
			}
		}
	}

	span := int(n.portMax) - int(n.portMin) + 1
	for i := 0; i < span; i++ {
		candidate := n.nextPort
		if n.nextPort == n.portMax {
			n.nextPort = n.portMin
		} else {
			n.nextPort++
		}
		if _, used := n.byExtPort[candidate]; !used {
			return candidate, true
		}
	}
	return 0, false
}

func (n *NAT) sendOutbound(internal, dst netip.AddrPort, payload []byte) {
	dst = netip.AddrPortFrom(dst.Addr().Unmap(), dst.Port())

	n.mu.Lock()
	if n.closed || n.cfg.Filtering == FilterBlockAllUDP {
		n.mu.Unlock()
		return
	}

	key := n.makeMappingKey(internal, dst)
	m := n.mappings[key]
	if m == nil {
		extPort, ok := n.allocateExternalPortLocked()
		if !ok {
			n.mu.Unlock()
			return
		}
		m = &natMapping{
			key:          key,
			internal:     internal,
			extPort:      extPort,
			allowedIPs:   make(map[netip.Addr]struct{}),
			allowedPeers: make(map[netip.AddrPort]struct{}),
		}
		n.mappings[key] = m
		n.byExtPort[extPort] = m
	}
	m.allowedIPs[dst.Addr()] = struct{}{}
	m.allowedPeers[dst] = struct{}{}

	mappedSrc := netip.AddrPortFrom(n.publicIP, m.extPort)
	n.pktSeq++
	dropByN := n.cfg.DropEveryN > 0 && n.pktSeq%n.cfg.DropEveryN == 0
	dropPred := n.cfg.DropPredicate
	latency := n.cfg.Latency
	hairpin := n.cfg.Hairpin
	publicIP := n.publicIP
	n.mu.Unlock()

	if dropByN {
		return
	}
	if dropPred != nil && dropPred(Packet{
		Direction: DirectionOutbound,
		Src:       mappedSrc,
		Dst:       dst,
		Payload:   payload,
	}) {
		return
	}

	if dst.Addr() == publicIP {
		if !hairpin {
			return
		}
		n.schedule(latency, func() {
			n.deliverInbound(mappedSrc, dst, payload)
		})
		return
	}

	n.schedule(latency, func() {
		n.world.route(mappedSrc, dst, payload)
	})
}

func (n *NAT) deliverInbound(src, dst netip.AddrPort, payload []byte) {
	src = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
	dst = netip.AddrPortFrom(dst.Addr().Unmap(), dst.Port())

	n.mu.Lock()
	if n.closed || n.cfg.Filtering == FilterBlockAllUDP {
		n.mu.Unlock()
		return
	}

	m := n.byExtPort[dst.Port()]
	if m == nil {
		n.mu.Unlock()
		return
	}

	allowed := false
	switch n.cfg.Filtering {
	case FilterOpen, FilterEIF:
		allowed = true
	case FilterADF:
		_, allowed = m.allowedIPs[src.Addr()]
	case FilterAPDF:
		_, allowed = m.allowedPeers[src]
	}
	if !allowed {
		n.mu.Unlock()
		return
	}

	// Simulate China Telecom 5G CGNAT RFC 7422 low-port (< 1024) inbound
	// blackhole: allow only RFC 5389 STUN Binding Success responses from a
	// previously contacted peer so STUN can report the bad mapped port, while
	// dropping all other inbound packets (raw UDP, /F1-/F2, STUN requests, etc.).
	if n.cfg.LowPortInject > 0 && dst.Port() < 1024 {
		_, contacted := m.allowedPeers[src]
		if !contacted || !isSTUNBindingSuccess(payload) {
			n.mu.Unlock()
			return
		}
	}

	n.pktSeq++
	dropByN := n.cfg.DropEveryN > 0 && n.pktSeq%n.cfg.DropEveryN == 0
	dropPred := n.cfg.DropPredicate
	node := n.nodes[m.internal.Addr()]
	internalPort := m.internal.Port()
	latency := n.cfg.Latency
	n.mu.Unlock()

	if dropByN || node == nil {
		return
	}
	if dropPred != nil && dropPred(Packet{
		Direction: DirectionInbound,
		Src:       src,
		Dst:       dst,
		Payload:   payload,
	}) {
		return
	}

	n.schedule(latency, func() {
		node.deliverLocal(src, internalPort, payload)
	})
}

func (n *NAT) schedule(delay time.Duration, fn func()) {
	if delay <= 0 {
		fn()
		return
	}
	n.delay.enqueue(time.Now().Add(delay), fn)
}

func isSTUNBindingSuccess(payload []byte) bool {
	if len(payload) < 20 {
		return false
	}
	if binary.BigEndian.Uint16(payload[0:2]) != 0x0101 {
		return false
	}
	if binary.BigEndian.Uint32(payload[4:8]) != 0x2112A442 {
		return false
	}
	msgLen := int(binary.BigEndian.Uint16(payload[2:4]))
	return 20+msgLen == len(payload)
}

type delayedItem struct {
	deliverAt time.Time
	fn        func()
}

// delayQueue executes delayed callbacks in strict FIFO order without leaking
// idle goroutines. A single worker goroutine runs only while items are queued.
type delayQueue struct {
	mu      sync.Mutex
	items   []delayedItem
	running bool
	closed  bool
	stopCh  chan struct{}
	wg      sync.WaitGroup
}

func (q *delayQueue) enqueue(deliverAt time.Time, fn func()) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.items = append(q.items, delayedItem{deliverAt: deliverAt, fn: fn})
	if !q.running {
		q.running = true
		if q.stopCh == nil {
			q.stopCh = make(chan struct{})
		}
		stopCh := q.stopCh
		q.wg.Add(1)
		go q.run(stopCh)
	}
	q.mu.Unlock()
}

func (q *delayQueue) run(stopCh <-chan struct{}) {
	defer q.wg.Done()
	for {
		q.mu.Lock()
		if q.closed || len(q.items) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		item := q.items[0]
		q.items[0] = delayedItem{}
		q.items = q.items[1:]
		if len(q.items) == 0 {
			q.items = nil
		}
		q.mu.Unlock()

		wait := time.Until(item.deliverAt)
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-stopCh:
				timer.Stop()
				q.mu.Lock()
				q.running = false
				q.mu.Unlock()
				return
			}
		} else {
			select {
			case <-stopCh:
				q.mu.Lock()
				q.running = false
				q.mu.Unlock()
				return
			default:
			}
		}

		item.fn()
	}
}

func (q *delayQueue) close() {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.closed = true
	q.items = nil
	if q.stopCh != nil {
		close(q.stopCh)
	}
	q.mu.Unlock()
	q.wg.Wait()
}
