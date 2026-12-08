// Package netpath owns network-scoped sockets, not application sessions.
package netpath

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"syscall"
)

// Path is an ephemeral OS network snapshot. Bind must never change process routing.
type Path struct {
	ID        string
	Name      string
	Addresses []net.IPNet
	DNS       []string
	Bind      func(uintptr, string) error
	Virtual   bool
}

var (
	fakeIPPrefix = netip.MustParsePrefix("198.18.0.0/15")

	virtualInterfacePrefixes = []string{
		"utun",
		"tun",
		"tap",
		"wg",
		"br-",
		"veth",
		"docker",
		"awdl",
		"llw",
	}

	virtualInterfaceSubstrings = []string{
		"tailscale",
		"mihomo",
		"singbox",
		"sing-box",
		"clash",
		"wintun",
	}
)

// IsFakeIP reports whether addr lies inside RFC 2544's 198.18.0.0/15 range,
// commonly used by Clash/Mihomo/sing-box TUN Fake-IP DNS pools.
func IsFakeIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	return addr.Is4() && fakeIPPrefix.Contains(addr)
}

func isFakeNetIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	return IsFakeIP(addr)
}

// IsVirtualInterfaceName reports whether an OS network interface name matches
// known tunnel, VPN, proxy TUN, container bridge, or Apple peer-to-peer
// virtual interfaces that should be deprioritized for P2P candidate gathering.
func IsVirtualInterfaceName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	for _, prefix := range virtualInterfacePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	for _, sub := range virtualInterfaceSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return isMetaVirtualInterfaceName(lower)
}

func isMetaVirtualInterfaceName(lower string) bool {
	if lower == "meta" {
		return true
	}
	for _, token := range strings.FieldsFunc(lower, func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	}) {
		if token == "meta" {
			return true
		}
		if strings.HasPrefix(token, "meta") && len(token) > len("meta") && isASCIIAllDigits(token[len("meta"):]) {
			return true
		}
	}
	return false
}

func isASCIIAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

var provider = struct {
	sync.RWMutex
	get func() []Path
}{get: systemPaths}

// SetProvider installs the platform's network snapshot source at startup.
func SetProvider(get func() []Path) {
	provider.Lock()
	defer provider.Unlock()
	provider.get = get
}

func Paths() []Path {
	provider.RLock()
	get := provider.get
	provider.RUnlock()
	if get == nil {
		return nil
	}
	return get()
}

func (path Path) Control(network, _ string, raw syscall.RawConn) error {
	if path.Bind == nil {
		return nil
	}
	var bindErr error
	if err := raw.Control(func(fd uintptr) { bindErr = path.Bind(fd, network) }); err != nil {
		return err
	}
	return bindErr
}

func (path Path) Dialer() *net.Dialer {
	dialer := &net.Dialer{Control: path.Control}
	if path.ID == "default" {
		return dialer
	}
	// Force DNS sockets through the same network as the eventual connection.
	dialer.Resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		dnsDialer := &net.Dialer{Control: path.Control}
		if len(path.DNS) == 0 {
			return dnsDialer.DialContext(ctx, network, address)
		}
		var last error
		for _, server := range path.DNS {
			conn, err := dnsDialer.DialContext(ctx, network, net.JoinHostPort(server, "53"))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		return nil, last
	}}
	return dialer
}

func (path Path) Key() string {
	var values []string
	for _, address := range path.Addresses {
		values = append(values, address.String())
	}
	return fmt.Sprintf("%s/%s/%s", path.ID, strings.Join(values, ","), strings.Join(path.DNS, ","))
}

func systemPaths() []Path {
	interfaces, _ := net.Interfaces()
	raw := make([]Path, 0, len(interfaces))
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		path := Path{
			ID:      fmt.Sprintf("interface:%d", iface.Index),
			Name:    iface.Name,
			Virtual: IsVirtualInterfaceName(iface.Name),
		}
		addresses, _ := iface.Addrs()
		for _, address := range addresses {
			ip, prefix, err := net.ParseCIDR(address.String())
			if err != nil || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLoopback() || isFakeNetIP(ip) {
				continue
			}
			prefix.IP = ip
			path.Addresses = append(path.Addresses, *prefix)
		}
		if len(path.Addresses) == 0 {
			continue
		}
		bind := interfaceBinder(iface)
		if bind == nil {
			continue
		}
		path.Bind = bind
		raw = append(raw, path)
	}
	return selectSystemPaths(raw)
}

func selectSystemPaths(candidates []Path) []Path {
	paths := []Path{{ID: "default", Name: "system default"}}
	physical := make([]Path, 0, len(candidates))
	virtual := make([]Path, 0, len(candidates))
	for _, candidate := range candidates {
		filteredAddrs := make([]net.IPNet, 0, len(candidate.Addresses))
		for _, addr := range candidate.Addresses {
			if addr.IP == nil || addr.IP.IsUnspecified() || addr.IP.IsMulticast() || addr.IP.IsLoopback() || isFakeNetIP(addr.IP) {
				continue
			}
			filteredAddrs = append(filteredAddrs, addr)
		}
		if len(filteredAddrs) == 0 {
			continue
		}
		candidate.Addresses = filteredAddrs
		if candidate.Virtual || IsVirtualInterfaceName(candidate.Name) {
			candidate.Virtual = true
			virtual = append(virtual, candidate)
		} else {
			physical = append(physical, candidate)
		}
	}
	if len(physical) > 0 {
		return append(paths, physical...)
	}
	return append(paths, virtual...)
}
