// Package udprelay implements a fixed-header, zero-queue UDP relay protocol
// designed to carry end-to-end encrypted QUIC sessions through strict NATs
// (including Symmetric <-> Symmetric NATs) in Go user-space while remaining
// directly offloadable to eBPF XDP/TC in the future.
//
// Wire format (fixed 20-byte header, zero variable-length fields):
//
//	Bytes [0..3]  : Magic 0x00, 'A', 'R', '1'
//	                ((b[0] & 0xC0) == 0x00, so it never collides with QUIC
//	                0x40..0xFF, STUN Binding Requests, or "/FT " probes)
//	Bytes [4..19] : 16-byte peer-specific Token (distinct ClientToken and
//	                DaemonToken per session, non-zero)
//	Bytes [20..]  : Raw inner datagram (e.g. QUIC packet). A 20-byte header-only
//	                packet registers/refreshes the sender's NAT endpoint without
//	                forwarding an empty frame to the peer.
package udprelay

import (
	"crypto/rand"
	"net"
	"net/netip"
	"sync"
)

const (
	// HeaderSize is the fixed relay wire header size in bytes (4B magic + 16B token).
	HeaderSize = 20
	// TokenSize is the fixed peer token length in bytes (128 bits).
	TokenSize = 16

	defaultPoolBufSize = 2048
	maxPoolBufSize     = 65536
)

// Magic is the 4-byte fixed wire prefix identifying an AnyTTY UDP relay packet.
var Magic = [4]byte{0x00, 'A', 'R', '1'}

var zeroToken [TokenSize]byte

// IsRelayPacket reports whether b begins with the 20-byte UDP relay header.
func IsRelayPacket(b []byte) bool {
	return len(b) >= HeaderSize &&
		b[0] == Magic[0] &&
		b[1] == Magic[1] &&
		b[2] == Magic[2] &&
		b[3] == Magic[3]
}

// NewToken generates a cryptographically random non-zero 16-byte relay token.
func NewToken() ([TokenSize]byte, error) {
	var tok [TokenSize]byte
	for {
		if _, err := rand.Read(tok[:]); err != nil {
			return zeroToken, err
		}
		if tok != zeroToken {
			return tok, nil
		}
	}
}

// EncodeHeader writes the 20-byte fixed relay header into dst (which must have
// length >= HeaderSize).
func EncodeHeader(dst []byte, token [TokenSize]byte) {
	dst[0] = Magic[0]
	dst[1] = Magic[1]
	dst[2] = Magic[2]
	dst[3] = Magic[3]
	copy(dst[4:HeaderSize], token[:])
}

var packetBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, defaultPoolBufSize)
		return &buf
	},
}

func getPacketBuf(minSize int) *[]byte {
	bp := packetBufPool.Get().(*[]byte)
	if cap(*bp) < minSize {
		buf := make([]byte, minSize)
		return &buf
	}
	*bp = (*bp)[:minSize]
	return bp
}

func putPacketBuf(bp *[]byte) {
	if bp == nil || cap(*bp) > maxPoolBufSize {
		return
	}
	*bp = (*bp)[:cap(*bp)]
	packetBufPool.Put(bp)
}

func addrPortFromNetAddr(addr net.Addr) (netip.AddrPort, bool) {
	if addr == nil {
		return netip.AddrPort{}, false
	}
	if udpAddr, ok := addr.(*net.UDPAddr); ok && udpAddr != nil {
		return addrPortFromUDPAddr(udpAddr)
	}
	ap, err := netip.ParseAddrPort(addr.String())
	if err != nil || !ap.IsValid() || ap.Port() == 0 {
		return netip.AddrPort{}, false
	}
	ip := ap.Addr().Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.Zone() != "" {
		return netip.AddrPort{}, false
	}
	return netip.AddrPortFrom(ip, ap.Port()), true
}

func addrPortFromUDPAddr(udpAddr *net.UDPAddr) (netip.AddrPort, bool) {
	if udpAddr == nil || udpAddr.Port <= 0 || udpAddr.Port > 65535 || udpAddr.Zone != "" {
		return netip.AddrPort{}, false
	}
	ip, ok := netip.AddrFromSlice(udpAddr.IP)
	if !ok {
		return netip.AddrPort{}, false
	}
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.Zone() != "" {
		return netip.AddrPort{}, false
	}
	return netip.AddrPortFrom(ip, uint16(udpAddr.Port)), true
}

func udpAddrFromAddrPort(ap netip.AddrPort) *net.UDPAddr {
	return net.UDPAddrFromAddrPort(ap)
}

func cloneUDPAddr(addr *net.UDPAddr) *net.UDPAddr {
	if addr == nil {
		return nil
	}
	out := &net.UDPAddr{
		Port: addr.Port,
		Zone: addr.Zone,
	}
	if len(addr.IP) > 0 {
		out.IP = append(net.IP(nil), addr.IP...)
	}
	return out
}
