package netpath

import (
	"net"
	"net/netip"
	"testing"
)

func TestIsFakeIP(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"198.18.0.0", true},
		{"198.18.0.1", true},
		{"198.19.255.255", true},
		{"::ffff:198.18.1.2", true},
		{"198.17.255.255", false},
		{"198.20.0.1", false},
		{"192.168.1.1", false},
		{"10.0.0.1", false},
		{"100.64.0.1", false},
		{"2001:db8::1", false},
	}
	for _, tc := range tests {
		addr := netip.MustParseAddr(tc.addr)
		if got := IsFakeIP(addr); got != tc.want {
			t.Errorf("IsFakeIP(%s) = %t, want %t", tc.addr, got, tc.want)
		}
	}
	if IsFakeIP(netip.Addr{}) {
		t.Error("IsFakeIP(invalid) = true, want false")
	}
}

func TestIsVirtualInterfaceName(t *testing.T) {
	virtualNames := []string{
		"utun0", "utun4", "tun0", "tap0", "wg0", "tailscale0", "Tailscale",
		"docker0", "br-a1b2c3d4", "veth1234", "mihomo", "Mihomo-TUN",
		"singbox_tun", "sing-box", "sing-box TUN", "clash", "Clash Meta",
		"Meta", "meta0", "meta-tun", "meta_0", "Wintun Userspace Tunnel", "awdl0", "llw0",
	}
	for _, name := range virtualNames {
		if !IsVirtualInterfaceName(name) {
			t.Errorf("IsVirtualInterfaceName(%q) = false, want true", name)
		}
	}

	physicalNames := []string{
		"", "en0", "en1", "eth0", "wlan0", "ens192", "enp0s3",
		"Wi-Fi", "Ethernet", "rmnet_data0", "pdp_ip0",
		"metal0", "baremetal", "bare-metal0",
	}
	for _, name := range physicalNames {
		if IsVirtualInterfaceName(name) {
			t.Errorf("IsVirtualInterfaceName(%q) = true, want false", name)
		}
	}
}

func TestSelectSystemPathsFiltersFakeIPAndDeprioritizesVirtual(t *testing.T) {
	cidr := func(raw string) net.IPNet {
		ip, n, err := net.ParseCIDR(raw)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		return *n
	}

	t.Run("excludes virtual when physical exists and strips fake IPs", func(t *testing.T) {
		got := selectSystemPaths([]Path{
			{ID: "interface:1", Name: "en0", Addresses: []net.IPNet{cidr("192.168.1.10/24"), cidr("198.18.0.5/15")}},
			{ID: "interface:2", Name: "utun3", Addresses: []net.IPNet{cidr("10.0.0.2/24")}},
			{ID: "interface:3", Name: "Meta", Addresses: []net.IPNet{cidr("198.18.0.1/16")}},
			{ID: "interface:4", Name: "eth1", Addresses: []net.IPNet{cidr("198.19.1.1/16")}},
		})
		if len(got) != 2 {
			t.Fatalf("got %d paths (%+v), want 2 (default + en0)", len(got), got)
		}
		if got[0].ID != "default" || got[1].Name != "en0" || got[1].Virtual {
			t.Fatalf("unexpected paths = %+v", got)
		}
		if len(got[1].Addresses) != 1 || got[1].Addresses[0].IP.String() != "192.168.1.10" {
			t.Fatalf("en0 addresses = %+v, want only 192.168.1.10", got[1].Addresses)
		}
	})

	t.Run("keeps non-fake virtual paths as fallback when no physical interface exists", func(t *testing.T) {
		got := selectSystemPaths([]Path{
			{ID: "interface:2", Name: "utun3", Addresses: []net.IPNet{cidr("10.0.0.2/24")}},
			{ID: "interface:3", Name: "Meta", Addresses: []net.IPNet{cidr("198.18.0.1/16")}},
		})
		if len(got) != 2 {
			t.Fatalf("got %d paths (%+v), want 2 (default + utun3)", len(got), got)
		}
		if got[1].Name != "utun3" || !got[1].Virtual {
			t.Fatalf("fallback virtual path = %+v", got[1])
		}
	})
}

func TestTuneUDPBuffersAndDisableConnReset(t *testing.T) {
	// Nil safety
	TuneUDPBuffers(nil)
	DisableUDPConnReset(nil)

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	TuneUDPBuffers(conn)
	DisableUDPConnReset(conn)
}
