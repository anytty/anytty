package lan

import (
	"net"
	"strings"
)

// CapabilityToken is advertised on the authenticated control channel by a
// client that understands this prototype. The token is a capability, not a
// secret; the per-session token is separate.
const CapabilityToken = "pyrowave-lan-udp-v1"

// TransportChoice is the result of the capability/route gate.
type TransportChoice string

const (
	// TransportAccessStream is the existing authenticated DataChannel media
	// path. It remains the default and the fallback for every non-LAN case.
	TransportAccessStream TransportChoice = "access-stream"
	// TransportLAN is the direct UDP media path implemented by this package.
	TransportLAN TransportChoice = "lan-udp"
)

// Capabilities describes the facts known before opening a LAN listener. The
// caller must fill these from authenticated signaling, not from unauthenticated
// discovery data.
type Capabilities struct {
	// Codec is the selected desktop codec, for example "pyrowave".
	Codec string
	// ClientAdvertised is true when the client sent CapabilityToken.
	ClientAdvertised bool
	// ServerListener is true when the endpoint has a running LAN media UDPServer.
	ServerListener bool
	// ClientOnLAN and ServerOnLAN are the private-address checks for the
	// authenticated peer path.
	ClientOnLAN bool
	ServerOnLAN bool
}

// Decision is the gate result. Reason is suitable for logs and diagnostics.
type Decision struct {
	Transport TransportChoice
	Reason    string
}

// Select decides whether a session may use direct LAN media. Any missing
// capability, non-PyroWave codec or non-LAN endpoint selects the existing
// access stream. Callers must also treat a failed Dial as a fallback, never as
// a session failure.
func Select(capabilities Capabilities) Decision {
	switch {
	case !strings.EqualFold(strings.TrimSpace(capabilities.Codec), "pyrowave"):
		return Decision{Transport: TransportAccessStream, Reason: "codec is not PyroWave"}
	case !capabilities.ClientAdvertised:
		return Decision{Transport: TransportAccessStream, Reason: "client did not advertise " + CapabilityToken}
	case !capabilities.ServerListener:
		return Decision{Transport: TransportAccessStream, Reason: "endpoint LAN media listener is not running"}
	case !capabilities.ClientOnLAN:
		return Decision{Transport: TransportAccessStream, Reason: "client is not on a private LAN"}
	case !capabilities.ServerOnLAN:
		return Decision{Transport: TransportAccessStream, Reason: "endpoint is not on a private LAN"}
	default:
		return Decision{Transport: TransportLAN, Reason: "PyroWave over direct LAN UDP"}
	}
}

// IsLANIP reports whether ip is loopback, RFC1918/RFC4193 private, or
// link-local unicast. Unspecified and public addresses are rejected.
func IsLANIP(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// IsLANAddr extracts and classifies the IP in a net.Addr.
func IsLANAddr(address net.Addr) bool {
	if address == nil {
		return false
	}
	switch value := address.(type) {
	case *net.UDPAddr:
		return IsLANIP(value.IP)
	case *net.TCPAddr:
		return IsLANIP(value.IP)
	case *net.IPAddr:
		return IsLANIP(value.IP)
	case *net.IPNet:
		return IsLANIP(value.IP)
	}
	host, _, err := net.SplitHostPort(address.String())
	if err != nil {
		host = address.String()
	}
	return IsLANIP(net.ParseIP(strings.TrimSpace(host)))
}
