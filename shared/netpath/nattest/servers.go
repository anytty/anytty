package nattest

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/stun/v3"
)

// STUNServer is a lightweight in-process RFC 5389 STUN Binding server bound on
// a World public host.
type STUNServer struct {
	conn     *PacketConn
	requests atomic.Int64
	wg       sync.WaitGroup
	once     sync.Once
}

// StartSTUNServer starts an in-process RFC 5389 STUN Binding server on (ip, port)
// in world. Multiple servers may share the same public host IP on different ports.
func StartSTUNServer(world *World, ip netip.Addr, port uint16) (*STUNServer, error) {
	if world == nil {
		return nil, errors.New("nattest: nil world")
	}
	host, err := world.getOrAddPublicHost(ip)
	if err != nil {
		return nil, err
	}
	conn, err := host.ListenUDP(port)
	if err != nil {
		return nil, err
	}

	s := &STUNServer{conn: conn}
	s.wg.Add(1)
	go s.serve()
	return s, nil
}

func (s *STUNServer) serve() {
	defer s.wg.Done()
	buf := make([]byte, 2048)
	for {
		n, src, err := s.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		req := &stun.Message{Raw: append([]byte(nil), buf[:n]...)}
		if err := req.Decode(); err != nil {
			continue
		}
		if req.Type != stun.BindingRequest {
			continue
		}

		srcUDP, ok := src.(*net.UDPAddr)
		if !ok {
			continue
		}

		s.requests.Add(1)
		resp, err := stun.Build(
			stun.NewTransactionIDSetter(req.TransactionID),
			stun.BindingSuccess,
			&stun.XORMappedAddress{
				IP:   srcUDP.IP,
				Port: srcUDP.Port,
			},
		)
		if err != nil {
			continue
		}
		_, _ = s.conn.WriteTo(resp.Raw, srcUDP)
	}
}

// Addr returns the STUN server's listening *net.UDPAddr.
func (s *STUNServer) Addr() *net.UDPAddr {
	return s.conn.LocalAddr().(*net.UDPAddr)
}

// AddrPort returns the STUN server's listening netip.AddrPort.
func (s *STUNServer) AddrPort() netip.AddrPort {
	return s.conn.LocalAddrPort()
}

// Requests returns the total number of valid STUN Binding Requests received.
func (s *STUNServer) Requests() int64 {
	return s.requests.Load()
}

// Close stops the STUN server and waits for its goroutine to exit.
func (s *STUNServer) Close() error {
	s.once.Do(func() {
		_ = s.conn.Close()
		s.wg.Wait()
	})
	return nil
}

// QuerySTUN sends a single RFC 5389 STUN Binding Request over conn to
// serverAddr and returns the server-reported XOR-MAPPED-ADDRESS.
func QuerySTUN(conn net.PacketConn, serverAddr net.Addr, timeout time.Duration) (netip.AddrPort, error) {
	req, err := stun.Build(stun.TransactionID, stun.BindingRequest)
	if err != nil {
		return netip.AddrPort{}, err
	}
	if _, err := conn.WriteTo(req.Raw, serverAddr); err != nil {
		return netip.AddrPort{}, err
	}

	deadline := time.Now().Add(timeout)
	if err := conn.SetReadDeadline(deadline); err != nil {
		return netip.AddrPort{}, err
	}
	defer func() { _ = conn.SetReadDeadline(time.Time{}) }()

	buf := make([]byte, 2048)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			return netip.AddrPort{}, err
		}
		resp := &stun.Message{Raw: append([]byte(nil), buf[:n]...)}
		if err := resp.Decode(); err != nil {
			continue
		}
		if resp.TransactionID != req.TransactionID || resp.Type != stun.BindingSuccess {
			continue
		}
		var xorAddr stun.XORMappedAddress
		if err := xorAddr.GetFrom(resp); err != nil {
			return netip.AddrPort{}, err
		}
		ip, ok := netip.AddrFromSlice(xorAddr.IP)
		if !ok {
			return netip.AddrPort{}, fmt.Errorf("nattest: invalid STUN mapped IP %v", xorAddr.IP)
		}
		return netip.AddrPortFrom(ip.Unmap(), uint16(xorAddr.Port)), nil
	}
}

// DualPortFTServer is an in-process dual-port NAT filtering test responder.
// When a padded "/FT..." probe arrives on port1, it replies with "/F1..." from
// port1 and "/F2..." from port2 while enforcing zero amplification
// (len(F1) + len(F2) <= len(request)).
type DualPortFTServer struct {
	conn1    *PacketConn
	conn2    *PacketConn
	requests atomic.Int64
	wg       sync.WaitGroup
	once     sync.Once
}

// StartDualPortFTServer starts a dual-port /FT -> /F1 (port1) + /F2 (port2)
// responder on public host ip in world.
func StartDualPortFTServer(world *World, ip netip.Addr, port1, port2 uint16) (*DualPortFTServer, error) {
	if world == nil {
		return nil, errors.New("nattest: nil world")
	}
	if port1 != 0 && port2 != 0 && port1 == port2 {
		return nil, fmt.Errorf("nattest: dual-port FT server requires distinct ports (got %d)", port1)
	}
	host, err := world.getOrAddPublicHost(ip)
	if err != nil {
		return nil, err
	}
	conn1, err := host.ListenUDP(port1)
	if err != nil {
		return nil, err
	}
	conn2, err := host.ListenUDP(port2)
	if err != nil {
		_ = conn1.Close()
		return nil, err
	}

	s := &DualPortFTServer{
		conn1: conn1,
		conn2: conn2,
	}
	s.wg.Add(1)
	go s.serve()
	return s, nil
}

func (s *DualPortFTServer) serve() {
	defer s.wg.Done()
	buf := make([]byte, 2048)
	for {
		n, src, err := s.conn1.ReadFrom(buf)
		if err != nil {
			return
		}
		pkt := buf[:n]
		// Zero amplification: two replies ("/F1" + "/F2") require at least 6 bytes.
		if len(pkt) < 6 || !bytes.HasPrefix(pkt, []byte("/FT")) {
			continue
		}

		maxEcho := (len(pkt) - 6) / 2
		echo := pkt[3:]
		if len(echo) > maxEcho {
			echo = echo[:maxEcho]
		}

		f1 := make([]byte, 3+len(echo))
		copy(f1[:3], "/F1")
		copy(f1[3:], echo)

		f2 := make([]byte, 3+len(echo))
		copy(f2[:3], "/F2")
		copy(f2[3:], echo)

		s.requests.Add(1)
		_, _ = s.conn1.WriteTo(f1, src)
		_, _ = s.conn2.WriteTo(f2, src)
	}
}

// Port1Addr returns the primary port (*net.UDPAddr) that receives /FT and sends /F1.
func (s *DualPortFTServer) Port1Addr() *net.UDPAddr {
	return s.conn1.LocalAddr().(*net.UDPAddr)
}

// Port2Addr returns the secondary port (*net.UDPAddr) that sends /F2.
func (s *DualPortFTServer) Port2Addr() *net.UDPAddr {
	return s.conn2.LocalAddr().(*net.UDPAddr)
}

// Port1AddrPort returns the primary port netip.AddrPort.
func (s *DualPortFTServer) Port1AddrPort() netip.AddrPort {
	return s.conn1.LocalAddrPort()
}

// Port2AddrPort returns the secondary port netip.AddrPort.
func (s *DualPortFTServer) Port2AddrPort() netip.AddrPort {
	return s.conn2.LocalAddrPort()
}

// Requests returns the total number of valid /FT probes answered.
func (s *DualPortFTServer) Requests() int64 {
	return s.requests.Load()
}

// Close stops the server, closes both sockets, and waits for its goroutine to exit.
func (s *DualPortFTServer) Close() error {
	s.once.Do(func() {
		_ = s.conn1.Close()
		_ = s.conn2.Close()
		s.wg.Wait()
	})
	return nil
}
