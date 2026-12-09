package nattest

import (
	"bytes"
	"errors"
	"net"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/netpath"
)

func mustReadPacket(t *testing.T, conn *PacketConn, timeout time.Duration) ([]byte, netip.AddrPort) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	defer func() { _ = conn.SetReadDeadline(time.Time{}) }()

	buf := make([]byte, 2048)
	n, src, err := conn.ReadFrom(buf)
	if err != nil {
		t.Fatalf("ReadFrom: %v", err)
	}
	ap, err := addrPortFromNetAddr(src)
	if err != nil {
		t.Fatalf("parse src addr %v: %v", src, err)
	}
	return append([]byte(nil), buf[:n]...), ap
}

func assertNoPacket(t *testing.T, conn *PacketConn, wait time.Duration) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(wait)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	defer func() { _ = conn.SetReadDeadline(time.Time{}) }()

	buf := make([]byte, 2048)
	n, src, err := conn.ReadFrom(buf)
	if err == nil {
		t.Fatalf("expected packet drop/timeout, but received %d bytes (%q) from %v", n, string(buf[:n]), src)
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("expected timeout error, got %v", err)
	}
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected os.ErrDeadlineExceeded, got %v", err)
	}
}

func TestMappingBehaviors(t *testing.T) {
	t.Parallel()
	ip1 := netip.MustParseAddr("198.51.100.10")
	ip2 := netip.MustParseAddr("198.51.100.20")
	natPub := netip.MustParseAddr("203.0.113.1")

	probeMapping := func(t *testing.T, behavior MappingBehavior) (p1Port1, p1Port2, p2Port1 uint16) {
		t.Helper()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		host1, err := w.AddPublicHost(ip1)
		if err != nil {
			t.Fatal(err)
		}
		host2, err := w.AddPublicHost(ip2)
		if err != nil {
			t.Fatal(err)
		}
		s1a, err := host1.ListenUDP(41102)
		if err != nil {
			t.Fatal(err)
		}
		s1b, err := host1.ListenUDP(41103)
		if err != nil {
			t.Fatal(err)
		}
		s2a, err := host2.ListenUDP(41102)
		if err != nil {
			t.Fatal(err)
		}

		nat, err := w.AddNAT(NATConfig{
			PublicIP:     natPub,
			Mapping:      behavior,
			Filtering:    FilterEIF,
			PortBlockMin: 30000,
			PortBlockMax: 30100,
		})
		if err != nil {
			t.Fatal(err)
		}
		clientNode, err := nat.NewNode()
		if err != nil {
			t.Fatal(err)
		}
		client, err := clientNode.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		for _, dst := range []*PacketConn{s1a, s1b, s2a} {
			if _, err := client.WriteTo([]byte("ping"), dst.LocalAddr()); err != nil {
				t.Fatalf("WriteTo(%v): %v", dst.LocalAddr(), err)
			}
		}

		_, src1a := mustReadPacket(t, s1a, time.Second)
		_, src1b := mustReadPacket(t, s1b, time.Second)
		_, src2a := mustReadPacket(t, s2a, time.Second)

		for _, src := range []netip.AddrPort{src1a, src1b, src2a} {
			if src.Addr() != natPub {
				t.Fatalf("mapped IP = %s, want %s", src.Addr(), natPub)
			}
			if src.Port() < 30000 || src.Port() > 30100 {
				t.Fatalf("mapped port %d outside configured port block [30000, 30100]", src.Port())
			}
		}
		return src1a.Port(), src1b.Port(), src2a.Port()
	}

	t.Run("EIM", func(t *testing.T) {
		p1a, p1b, p2a := probeMapping(t, MappingEIM)
		if p1a != p1b || p1a != p2a {
			t.Fatalf("MappingEIM ports = (%d, %d, %d), want all equal", p1a, p1b, p2a)
		}
	})

	t.Run("ADM", func(t *testing.T) {
		p1a, p1b, p2a := probeMapping(t, MappingADM)
		if p1a != p1b {
			t.Fatalf("MappingADM returned different ports for same dst IP (IP1:41102 -> %d, IP1:41103 -> %d), want same port", p1a, p1b)
		}
		if p1a == p2a {
			t.Fatalf("MappingADM returned same port %d for different dst IP (IP1:41102 vs IP2:41102), want different port", p1a)
		}
	})

	t.Run("APDM", func(t *testing.T) {
		p1a, p1b, p2a := probeMapping(t, MappingAPDM)
		if p1a == p1b || p1a == p2a || p1b == p2a {
			t.Fatalf("MappingAPDM ports = (%d, %d, %d), want all distinct", p1a, p1b, p2a)
		}
	})
}

func TestFilteringBehaviors(t *testing.T) {
	t.Parallel()
	ip1 := netip.MustParseAddr("198.51.100.10")
	ip2 := netip.MustParseAddr("198.51.100.20")
	natPub := netip.MustParseAddr("203.0.113.2")

	cases := []struct {
		name           string
		filtering      FilteringBehavior
		wantSamePeer   bool
		wantSameIPDiff bool
		wantDiffIP     bool
	}{
		{name: "Open", filtering: FilterOpen, wantSamePeer: true, wantSameIPDiff: true, wantDiffIP: true},
		{name: "EIF", filtering: FilterEIF, wantSamePeer: true, wantSameIPDiff: true, wantDiffIP: true},
		{name: "ADF", filtering: FilterADF, wantSamePeer: true, wantSameIPDiff: true, wantDiffIP: false},
		{name: "APDF", filtering: FilterAPDF, wantSamePeer: true, wantSameIPDiff: false, wantDiffIP: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := NewWorld()
			defer func() { _ = w.Close() }()

			host1, err := w.AddPublicHost(ip1)
			if err != nil {
				t.Fatal(err)
			}
			host2, err := w.AddPublicHost(ip2)
			if err != nil {
				t.Fatal(err)
			}
			s1a, err := host1.ListenUDP(41102)
			if err != nil {
				t.Fatal(err)
			}
			s1b, err := host1.ListenUDP(41103)
			if err != nil {
				t.Fatal(err)
			}
			s2a, err := host2.ListenUDP(50000)
			if err != nil {
				t.Fatal(err)
			}

			nat, err := w.AddNAT(NATConfig{
				PublicIP:  natPub,
				Mapping:   MappingEIM,
				Filtering: tc.filtering,
			})
			if err != nil {
				t.Fatal(err)
			}
			node, err := nat.NewNode()
			if err != nil {
				t.Fatal(err)
			}
			client, err := node.ListenUDP(0)
			if err != nil {
				t.Fatal(err)
			}

			// Punch only to (IP1:41102).
			if _, err := client.WriteTo([]byte("punch"), s1a.LocalAddr()); err != nil {
				t.Fatal(err)
			}
			_, mapped := mustReadPacket(t, s1a, time.Second)
			mappedUDP := udpAddrFromAddrPort(mapped)

			checkInbound := func(sender *PacketConn, tag string, wantAllowed bool) {
				t.Helper()
				if _, err := sender.WriteTo([]byte(tag), mappedUDP); err != nil {
					t.Fatalf("WriteTo(%s): %v", tag, err)
				}
				if wantAllowed {
					got, src := mustReadPacket(t, client, time.Second)
					if string(got) != tag {
						t.Fatalf("got payload %q, want %q", string(got), tag)
					}
					if src != sender.LocalAddrPort() {
						t.Fatalf("got src %s, want %s", src, sender.LocalAddrPort())
					}
				} else {
					assertNoPacket(t, client, 10*time.Millisecond)
				}
			}

			checkInbound(s1a, "same-ip-same-port", tc.wantSamePeer)
			checkInbound(s1b, "same-ip-diff-port", tc.wantSameIPDiff)
			checkInbound(s2a, "diff-ip", tc.wantDiffIP)
		})
	}

	t.Run("BlockAllUDP", func(t *testing.T) {
		t.Parallel()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		host, err := w.AddPublicHost(ip1)
		if err != nil {
			t.Fatal(err)
		}
		server, err := host.ListenUDP(41102)
		if err != nil {
			t.Fatal(err)
		}

		nat, err := w.AddNAT(NATConfig{
			PublicIP:  natPub,
			Mapping:   MappingEIM,
			Filtering: FilterBlockAllUDP,
		})
		if err != nil {
			t.Fatal(err)
		}
		node, err := nat.NewNode()
		if err != nil {
			t.Fatal(err)
		}
		client, err := node.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := client.WriteTo([]byte("blocked-out"), server.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		assertNoPacket(t, server, 10*time.Millisecond)
		if nat.MappingCount() != 0 {
			t.Fatalf("MappingCount = %d, want 0 under FilterBlockAllUDP", nat.MappingCount())
		}
	})
}

func TestCGNATLowPortInjectAndRecovery(t *testing.T) {
	t.Parallel()
	w := NewWorld()
	defer func() { _ = w.Close() }()

	stunSrv, err := StartSTUNServer(w, netip.MustParseAddr("198.51.100.49"), 3478)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stunSrv.Close() }()

	peerHost, err := w.AddPublicHost(netip.MustParseAddr("198.51.100.50"))
	if err != nil {
		t.Fatal(err)
	}
	peer, err := peerHost.ListenUDP(41102)
	if err != nil {
		t.Fatal(err)
	}
	uncontactedPeer, err := peerHost.ListenUDP(41103)
	if err != nil {
		t.Fatal(err)
	}

	nat, err := w.AddNAT(NATConfig{
		PublicIP:      netip.MustParseAddr("203.0.113.50"),
		Mapping:       MappingEIM,
		Filtering:     FilterEIF,
		LowPortInject: 2,
		PortBlockMin:  45000,
		PortBlockMax:  45100,
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := nat.NewNode()
	if err != nil {
		t.Fatal(err)
	}

	stunReqRaw, reqTxID, err := netpath.BuildSTUNBindingRequest()
	if err != nil {
		t.Fatal(err)
	}
	unsolicitedSTUNRespRaw, err := netpath.BuildSTUNBindingSuccess(reqTxID, netip.AddrPort{})
	if err != nil {
		t.Fatal(err)
	}

	// First 2 fresh sockets receive < 1024 mapped ports: STUN Binding Success
	// reports the low port, while raw UDP, peer STUN Binding Requests (0x0001),
	// and unsolicited STUN Binding Success responses are all blackholed.
	for attempt := 1; attempt <= 2; attempt++ {
		sock, err := node.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		mapped, err := QuerySTUN(sock, stunSrv.Addr(), time.Second)
		if err != nil {
			t.Fatalf("attempt %d: QuerySTUN: %v", attempt, err)
		}
		if mapped.Addr() != nat.PublicIP() || mapped.Port() >= 1024 {
			t.Fatalf("attempt %d: STUN mapped = %s, want %s:<port < 1024>", attempt, mapped, nat.PublicIP())
		}

		// Contact peer so peer is in allowedPeers; peer sees the same low port.
		if _, err := sock.WriteTo([]byte("hello"), peer.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		_, seen := mustReadPacket(t, peer, time.Second)
		if seen != mapped {
			t.Fatalf("attempt %d: peer saw %s, want %s", attempt, seen, mapped)
		}

		// Raw UDP reply from contacted peer to < 1024 port is dropped.
		if _, err := peer.WriteTo([]byte("reply"), udpAddrFromAddrPort(mapped)); err != nil {
			t.Fatal(err)
		}
		assertNoPacket(t, sock, 10*time.Millisecond)

		// STUN Binding Request (0x0001, e.g. ICE connectivity check) from
		// contacted peer to < 1024 port is also dropped.
		if _, err := peer.WriteTo(stunReqRaw, udpAddrFromAddrPort(mapped)); err != nil {
			t.Fatal(err)
		}
		assertNoPacket(t, sock, 10*time.Millisecond)

		// Unsolicited STUN Binding Success (0x0101) from a non-contacted peer
		// is dropped even under FilterEIF.
		if _, err := uncontactedPeer.WriteTo(unsolicitedSTUNRespRaw, udpAddrFromAddrPort(mapped)); err != nil {
			t.Fatal(err)
		}
		assertNoPacket(t, sock, 10*time.Millisecond)

		_ = sock.Close()
	}

	// 3rd fresh socket allocates a normal port in [45000, 45100] and recovers cleanly.
	recoveredSock, err := node.ListenUDP(0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = recoveredSock.Close() }()

	mapped, err := QuerySTUN(recoveredSock, stunSrv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("attempt 3: QuerySTUN: %v", err)
	}
	if mapped.Addr() != nat.PublicIP() || mapped.Port() < 45000 || mapped.Port() > 45100 {
		t.Fatalf("recovered STUN mapped = %s, want %s:[45000,45100]", mapped, nat.PublicIP())
	}

	if _, err := recoveredSock.WriteTo([]byte("hello-again"), peer.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	_, seen := mustReadPacket(t, peer, time.Second)
	if seen != mapped {
		t.Fatalf("recovered peer saw %s, want %s", seen, mapped)
	}

	if _, err := peer.WriteTo([]byte("recovered"), udpAddrFromAddrPort(mapped)); err != nil {
		t.Fatal(err)
	}
	reply, src := mustReadPacket(t, recoveredSock, time.Second)
	if string(reply) != "recovered" || src != peer.LocalAddrPort() {
		t.Fatalf("recovered reply = (%q, %s), want (%q, %s)", string(reply), src, "recovered", peer.LocalAddrPort())
	}

	if _, err := peer.WriteTo(stunReqRaw, udpAddrFromAddrPort(mapped)); err != nil {
		t.Fatal(err)
	}
	gotSTUN, src := mustReadPacket(t, recoveredSock, time.Second)
	if !bytes.Equal(gotSTUN, stunReqRaw) || src != peer.LocalAddrPort() {
		t.Fatalf("recovered STUN check = (%d bytes, %s), want (%d bytes, %s)", len(gotSTUN), src, len(stunReqRaw), peer.LocalAddrPort())
	}
}

func TestLatencyDropPredicateAndRebind(t *testing.T) {
	t.Parallel()
	t.Run("DeterministicLatencyAndFIFO", func(t *testing.T) {
		t.Parallel()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		stunSrv, err := StartSTUNServer(w, netip.MustParseAddr("198.51.100.60"), 3478)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = stunSrv.Close() }()

		const oneWay = 50 * time.Millisecond
		nat, err := w.AddNAT(NATConfig{
			PublicIP:  netip.MustParseAddr("203.0.113.60"),
			Mapping:   MappingEIM,
			Filtering: FilterAPDF,
			Latency:   oneWay,
		})
		if err != nil {
			t.Fatal(err)
		}
		node, err := nat.NewNode()
		if err != nil {
			t.Fatal(err)
		}
		sock, err := node.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		echoHost, err := w.AddPublicHost(netip.MustParseAddr("198.51.100.61"))
		if err != nil {
			t.Fatal(err)
		}
		receiver, err := echoHost.ListenUDP(9000)
		if err != nil {
			t.Fatal(err)
		}

		// Enqueue 4 outbound datagrams to verify strict FIFO ordering through
		// the 50ms delay queue while also measuring full STUN RTT (~100ms).
		for _, msg := range []string{"m1", "m2", "m3", "m4"} {
			if _, err := sock.WriteTo([]byte(msg), receiver.LocalAddr()); err != nil {
				t.Fatal(err)
			}
		}

		start := time.Now()
		mapped, err := QuerySTUN(sock, stunSrv.Addr(), 2*time.Second)
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("QuerySTUN: %v", err)
		}
		if mapped.Addr() != nat.PublicIP() {
			t.Fatalf("mapped IP = %s, want %s", mapped.Addr(), nat.PublicIP())
		}
		// One-way outbound (50ms) + one-way inbound (50ms) = ~100ms RTT.
		if elapsed < 80*time.Millisecond {
			t.Fatalf("RTT = %v, want >= 80ms for 50ms one-way latency", elapsed)
		}

		for _, want := range []string{"m1", "m2", "m3", "m4"} {
			got, _ := mustReadPacket(t, receiver, time.Second)
			if string(got) != want {
				t.Fatalf("FIFO order broken: got %q, want %q", string(got), want)
			}
		}
	})

	t.Run("DropEveryNAndDropPredicate", func(t *testing.T) {
		t.Parallel()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		host, err := w.AddPublicHost(netip.MustParseAddr("198.51.100.70"))
		if err != nil {
			t.Fatal(err)
		}
		receiver, err := host.ListenUDP(9000)
		if err != nil {
			t.Fatal(err)
		}

		nat1, err := w.AddNAT(NATConfig{
			PublicIP:   netip.MustParseAddr("203.0.113.70"),
			Mapping:    MappingEIM,
			Filtering:  FilterEIF,
			DropEveryN: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		node1, err := nat1.NewNode()
		if err != nil {
			t.Fatal(err)
		}
		c1, err := node1.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		for _, msg := range []string{"p1", "p2", "p3", "p4"} {
			if _, err := c1.WriteTo([]byte(msg), receiver.LocalAddr()); err != nil {
				t.Fatal(err)
			}
		}
		got1, _ := mustReadPacket(t, receiver, time.Second)
		got3, _ := mustReadPacket(t, receiver, time.Second)
		if string(got1) != "p1" || string(got3) != "p3" {
			t.Fatalf("DropEveryN=2 delivered (%q, %q), want (p1, p3)", string(got1), string(got3))
		}
		assertNoPacket(t, receiver, 20*time.Millisecond)

		// Now test DropPredicate filtering specific payload.
		nat2, err := w.AddNAT(NATConfig{
			PublicIP:  netip.MustParseAddr("203.0.113.71"),
			Mapping:   MappingEIM,
			Filtering: FilterEIF,
			DropPredicate: func(pkt Packet) bool {
				return pkt.Direction == DirectionOutbound && bytes.Equal(pkt.Payload, []byte("drop-me"))
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		node2, err := nat2.NewNode()
		if err != nil {
			t.Fatal(err)
		}
		c2, err := node2.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}
		for _, msg := range []string{"keep-1", "drop-me", "keep-2"} {
			if _, err := c2.WriteTo([]byte(msg), receiver.LocalAddr()); err != nil {
				t.Fatal(err)
			}
		}
		k1, _ := mustReadPacket(t, receiver, time.Second)
		k2, _ := mustReadPacket(t, receiver, time.Second)
		if string(k1) != "keep-1" || string(k2) != "keep-2" {
			t.Fatalf("DropPredicate delivered (%q, %q), want (keep-1, keep-2)", string(k1), string(k2))
		}
		assertNoPacket(t, receiver, 20*time.Millisecond)
	})

	t.Run("LiveRebindAndResetMappings", func(t *testing.T) {
		t.Parallel()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		oldIP := netip.MustParseAddr("203.0.113.80")
		newIP := netip.MustParseAddr("203.0.113.81")

		stunSrv, err := StartSTUNServer(w, netip.MustParseAddr("198.51.100.80"), 3478)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = stunSrv.Close() }()

		peerHost, err := w.AddPublicHost(netip.MustParseAddr("198.51.100.81"))
		if err != nil {
			t.Fatal(err)
		}
		peer, err := peerHost.ListenUDP(9000)
		if err != nil {
			t.Fatal(err)
		}

		nat, err := w.AddNAT(NATConfig{
			PublicIP:  oldIP,
			Mapping:   MappingEIM,
			Filtering: FilterEIF,
		})
		if err != nil {
			t.Fatal(err)
		}
		node, err := nat.NewNode()
		if err != nil {
			t.Fatal(err)
		}
		sock, err := node.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		before, err := QuerySTUN(sock, stunSrv.Addr(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if before.Addr() != oldIP {
			t.Fatalf("before Rebind IP = %s, want %s", before.Addr(), oldIP)
		}

		// ResetMappings allocates a fresh port while keeping PublicIP.
		nat.ResetMappings()
		if nat.MappingCount() != 0 {
			t.Fatalf("MappingCount after ResetMappings = %d, want 0", nat.MappingCount())
		}
		afterReset, err := QuerySTUN(sock, stunSrv.Addr(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if afterReset.Addr() != oldIP || afterReset.Port() == before.Port() {
			t.Fatalf("after ResetMappings = %s, want same IP %s with new port != %d", afterReset, oldIP, before.Port())
		}

		// Rebind switches public IP and invalidates old mappings.
		if err := nat.Rebind(newIP); err != nil {
			t.Fatalf("Rebind: %v", err)
		}
		if nat.PublicIP() != newIP {
			t.Fatalf("PublicIP = %s, want %s", nat.PublicIP(), newIP)
		}
		// Packets sent to the old public IP:port are no longer routed.
		if _, err := peer.WriteTo([]byte("stale"), udpAddrFromAddrPort(afterReset)); err != nil {
			t.Fatal(err)
		}
		assertNoPacket(t, sock, 20*time.Millisecond)

		afterRebind, err := QuerySTUN(sock, stunSrv.Addr(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if afterRebind.Addr() != newIP {
			t.Fatalf("after Rebind IP = %s, want %s", afterRebind.Addr(), newIP)
		}
		if _, err := peer.WriteTo([]byte("fresh"), udpAddrFromAddrPort(afterRebind)); err != nil {
			t.Fatal(err)
		}
		got, _ := mustReadPacket(t, sock, time.Second)
		if string(got) != "fresh" {
			t.Fatalf("got %q after Rebind, want %q", string(got), "fresh")
		}
	})
}

func TestHairpinning(t *testing.T) {
	t.Parallel()
	for _, hairpin := range []bool{false, true} {
		name := "Disabled"
		if hairpin {
			name = "Enabled"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := NewWorld()
			defer func() { _ = w.Close() }()

			stunSrv, err := StartSTUNServer(w, netip.MustParseAddr("198.51.100.90"), 3478)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stunSrv.Close() }()

			nat, err := w.AddNAT(NATConfig{
				PublicIP:  netip.MustParseAddr("203.0.113.90"),
				Mapping:   MappingEIM,
				Filtering: FilterEIF,
				Hairpin:   hairpin,
			})
			if err != nil {
				t.Fatal(err)
			}
			nodeA, err := nat.NewNode()
			if err != nil {
				t.Fatal(err)
			}
			nodeB, err := nat.NewNode()
			if err != nil {
				t.Fatal(err)
			}
			sockA, err := nodeA.ListenUDP(0)
			if err != nil {
				t.Fatal(err)
			}
			sockB, err := nodeB.ListenUDP(0)
			if err != nil {
				t.Fatal(err)
			}

			mappedB, err := QuerySTUN(sockB, stunSrv.Addr(), time.Second)
			if err != nil {
				t.Fatal(err)
			}

			if _, err := sockA.WriteTo([]byte("hairpin-msg"), udpAddrFromAddrPort(mappedB)); err != nil {
				t.Fatal(err)
			}
			if hairpin {
				got, src := mustReadPacket(t, sockB, time.Second)
				if string(got) != "hairpin-msg" || src.Addr() != nat.PublicIP() {
					t.Fatalf("hairpin got (%q, %s), want (%q, %s:*)", string(got), src, "hairpin-msg", nat.PublicIP())
				}
			} else {
				assertNoPacket(t, sockB, 20*time.Millisecond)
			}
		})
	}
}

func TestSTUNServerBehindNATs(t *testing.T) {
	t.Parallel()
	ip1 := netip.MustParseAddr("198.51.100.101")
	ip2 := netip.MustParseAddr("198.51.100.102")

	for _, behavior := range []MappingBehavior{MappingEIM, MappingADM, MappingAPDM} {
		t.Run(behavior.String(), func(t *testing.T) {
			w := NewWorld()
			defer func() { _ = w.Close() }()

			s1a, err := StartSTUNServer(w, ip1, 41102)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s1a.Close() }()

			s1b, err := StartSTUNServer(w, ip1, 41103)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s1b.Close() }()

			s2a, err := StartSTUNServer(w, ip2, 41102)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = s2a.Close() }()

			natPub := netip.MustParseAddr("203.0.113.101")
			nat, err := w.AddNAT(NATConfig{
				PublicIP:  natPub,
				Mapping:   behavior,
				Filtering: FilterAPDF,
			})
			if err != nil {
				t.Fatal(err)
			}
			node, err := nat.NewNode()
			if err != nil {
				t.Fatal(err)
			}
			sock, err := node.ListenUDP(0)
			if err != nil {
				t.Fatal(err)
			}

			m1a, err := QuerySTUN(sock, s1a.Addr(), time.Second)
			if err != nil {
				t.Fatalf("QuerySTUN(s1a): %v", err)
			}
			m1b, err := QuerySTUN(sock, s1b.Addr(), time.Second)
			if err != nil {
				t.Fatalf("QuerySTUN(s1b): %v", err)
			}
			m2a, err := QuerySTUN(sock, s2a.Addr(), time.Second)
			if err != nil {
				t.Fatalf("QuerySTUN(s2a): %v", err)
			}

			if m1a.Addr() != natPub || m1b.Addr() != natPub || m2a.Addr() != natPub {
				t.Fatalf("unexpected mapped IPs: %s, %s, %s (want %s)", m1a, m1b, m2a, natPub)
			}

			switch behavior {
			case MappingEIM:
				if m1a.Port() != m1b.Port() || m1a.Port() != m2a.Port() {
					t.Fatalf("EIM STUN ports = (%d, %d, %d), want all equal", m1a.Port(), m1b.Port(), m2a.Port())
				}
			case MappingADM:
				if m1a.Port() != m1b.Port() {
					t.Fatalf("ADM STUN ports for same IP = (%d, %d), want equal", m1a.Port(), m1b.Port())
				}
				if m1a.Port() == m2a.Port() {
					t.Fatalf("ADM STUN ports for different IP = (%d, %d), want distinct", m1a.Port(), m2a.Port())
				}
			case MappingAPDM:
				if m1a.Port() == m1b.Port() || m1a.Port() == m2a.Port() || m1b.Port() == m2a.Port() {
					t.Fatalf("APDM STUN ports = (%d, %d, %d), want all distinct", m1a.Port(), m1b.Port(), m2a.Port())
				}
			}

			if s1a.Requests() != 1 || s1b.Requests() != 1 || s2a.Requests() != 1 {
				t.Fatalf("STUN request counts = (%d, %d, %d), want (1, 1, 1)", s1a.Requests(), s1b.Requests(), s2a.Requests())
			}
		})
	}

	t.Run("IPv6", func(t *testing.T) {
		w := NewWorld()
		defer func() { _ = w.Close() }()

		srv, err := StartSTUNServer(w, netip.MustParseAddr("2001:db8:1::10"), 3478)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = srv.Close() }()

		natPub := netip.MustParseAddr("2001:db8:2::1")
		nat, err := w.AddNAT(NATConfig{
			PublicIP:  natPub,
			Mapping:   MappingEIM,
			Filtering: FilterAPDF,
		})
		if err != nil {
			t.Fatal(err)
		}
		node, err := nat.NewNode()
		if err != nil {
			t.Fatal(err)
		}
		sock, err := node.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		mapped, err := QuerySTUN(sock, srv.Addr(), time.Second)
		if err != nil {
			t.Fatalf("IPv6 QuerySTUN: %v", err)
		}
		if mapped.Addr() != natPub || mapped.Port() == 0 {
			t.Fatalf("IPv6 mapped = %s, want %s:<nonzero>", mapped, natPub)
		}
	})
}

func TestDualPortFTServer(t *testing.T) {
	t.Parallel()
	ftIP := netip.MustParseAddr("198.51.100.120")

	cases := []struct {
		name      string
		filtering FilteringBehavior
		wantF2    bool
	}{
		{name: "EIF", filtering: FilterEIF, wantF2: true},
		{name: "ADF", filtering: FilterADF, wantF2: true},
		{name: "APDF", filtering: FilterAPDF, wantF2: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := NewWorld()
			defer func() { _ = w.Close() }()

			ft, err := StartDualPortFTServer(w, ftIP, 41102, 41103)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = ft.Close() }()

			nat, err := w.AddNAT(NATConfig{
				PublicIP:  netip.MustParseAddr("203.0.113.120"),
				Mapping:   MappingEIM,
				Filtering: tc.filtering,
			})
			if err != nil {
				t.Fatal(err)
			}
			node, err := nat.NewNode()
			if err != nil {
				t.Fatal(err)
			}
			sock, err := node.ListenUDP(0)
			if err != nil {
				t.Fatal(err)
			}

			// Unpadded 3-byte "/FT" must be ignored (zero amplification).
			if _, err := sock.WriteTo([]byte("/FT"), ft.Port1Addr()); err != nil {
				t.Fatal(err)
			}
			assertNoPacket(t, sock, 20*time.Millisecond)
			if ft.Requests() != 0 {
				t.Fatalf("unpadded /FT requests = %d, want 0", ft.Requests())
			}

			// Send a padded 64-byte "/FT" probe carrying a 12-byte nonce.
			nonce := []byte("nonce1234567")
			req := make([]byte, 64)
			copy(req[:3], "/FT")
			copy(req[3:3+len(nonce)], nonce)

			if _, err := sock.WriteTo(req, ft.Port1Addr()); err != nil {
				t.Fatal(err)
			}

			p1, src1 := mustReadPacket(t, sock, time.Second)
			if !bytes.HasPrefix(p1, []byte("/F1")) || !bytes.Equal(p1[3:3+len(nonce)], nonce) {
				t.Fatalf("unexpected F1 payload %q", string(p1))
			}
			if src1 != ft.Port1AddrPort() {
				t.Fatalf("F1 src = %s, want %s", src1, ft.Port1AddrPort())
			}

			if tc.wantF2 {
				p2, src2 := mustReadPacket(t, sock, time.Second)
				if !bytes.HasPrefix(p2, []byte("/F2")) || !bytes.Equal(p2[3:3+len(nonce)], nonce) {
					t.Fatalf("unexpected F2 payload %q", string(p2))
				}
				if src2 != ft.Port2AddrPort() {
					t.Fatalf("F2 src = %s, want %s", src2, ft.Port2AddrPort())
				}
				if len(p1)+len(p2) > len(req) {
					t.Fatalf("amplification violation: len(F1)+len(F2)=%d > len(req)=%d", len(p1)+len(p2), len(req))
				}
			} else {
				assertNoPacket(t, sock, 25*time.Millisecond)
			}
		})
	}
}

func TestConcurrentDeadlineCloseAndRebind(t *testing.T) {
	t.Parallel()
	w := NewWorld()
	defer func() { _ = w.Close() }()

	srv, err := StartSTUNServer(w, netip.MustParseAddr("198.51.100.150"), 3478)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srv.Close() }()

	nat, err := w.AddNAT(NATConfig{
		PublicIP:  netip.MustParseAddr("203.0.113.150"),
		Mapping:   MappingAPDM,
		Filtering: FilterAPDF,
		Latency:   2 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := nat.NewNode()
	if err != nil {
		t.Fatal(err)
	}

	// Verify SetReadDeadline wakes a blocked ReadFrom promptly.
	sock, err := node.ListenUDP(0)
	if err != nil {
		t.Fatal(err)
	}
	readDone := make(chan error, 1)
	go func() {
		buf := make([]byte, 64)
		_, _, err := sock.ReadFrom(buf)
		readDone <- err
	}()
	time.Sleep(5 * time.Millisecond)
	_ = sock.SetReadDeadline(time.Now())
	select {
	case err := <-readDone:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("ReadFrom woke with %v, want os.ErrDeadlineExceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("SetReadDeadline did not wake blocked ReadFrom")
	}

	// Exercise concurrent traffic + live Rebind under -race.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := node.ListenUDP(0)
			if err != nil {
				return
			}
			defer func() { _ = c.Close() }()
			for j := 0; j < 10; j++ {
				_, _ = QuerySTUN(c, srv.Addr(), 30*time.Millisecond)
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		ips := []netip.Addr{
			netip.MustParseAddr("203.0.113.151"),
			netip.MustParseAddr("203.0.113.152"),
			netip.MustParseAddr("203.0.113.150"),
		}
		for _, ip := range ips {
			time.Sleep(5 * time.Millisecond)
			_ = nat.Rebind(ip)
		}
	}()

	wg.Wait()
}

func TestPacketConnBufferedCloseDeadlineAndConcurrentReaders(t *testing.T) {
	t.Parallel()

	t.Run("CloseWithBufferedPacketsReturnsErrClosed", func(t *testing.T) {
		t.Parallel()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		host, err := w.AddPublicHost(netip.MustParseAddr("198.51.100.160"))
		if err != nil {
			t.Fatal(err)
		}
		sender, err := host.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}
		recv, err := host.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := sender.WriteTo([]byte("buffered"), recv.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		if err := recv.Close(); err != nil {
			t.Fatal(err)
		}

		buf := make([]byte, 64)
		_, _, err = recv.ReadFrom(buf)
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("ReadFrom after Close with buffered packet = %v, want net.ErrClosed", err)
		}
	})

	t.Run("PastDeadlineWithBufferedPacketsReturnsDeadlineExceeded", func(t *testing.T) {
		t.Parallel()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		host, err := w.AddPublicHost(netip.MustParseAddr("198.51.100.161"))
		if err != nil {
			t.Fatal(err)
		}
		sender, err := host.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}
		recv, err := host.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := sender.WriteTo([]byte("buffered"), recv.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		if err := recv.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
			t.Fatal(err)
		}

		buf := make([]byte, 64)
		_, _, err = recv.ReadFrom(buf)
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("ReadFrom with past deadline and buffered packet = %v, want os.ErrDeadlineExceeded", err)
		}

		// Clearing the deadline allows reading the buffered packet.
		if err := recv.SetReadDeadline(time.Time{}); err != nil {
			t.Fatal(err)
		}
		got, _ := mustReadPacket(t, recv, time.Second)
		if string(got) != "buffered" {
			t.Fatalf("got %q after clearing deadline, want %q", string(got), "buffered")
		}
	})

	t.Run("ConcurrentReadersBothDrainBufferedPackets", func(t *testing.T) {
		t.Parallel()
		w := NewWorld()
		defer func() { _ = w.Close() }()

		host, err := w.AddPublicHost(netip.MustParseAddr("198.51.100.162"))
		if err != nil {
			t.Fatal(err)
		}
		sender, err := host.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}
		recv, err := host.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}

		results := make(chan string, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := recv.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
					return
				}
				buf := make([]byte, 64)
				n, _, err := recv.ReadFrom(buf)
				if err == nil {
					results <- string(buf[:n])
				}
			}()
		}

		time.Sleep(5 * time.Millisecond)
		if _, err := sender.WriteTo([]byte("pkt-1"), recv.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		if _, err := sender.WriteTo([]byte("pkt-2"), recv.LocalAddr()); err != nil {
			t.Fatal(err)
		}

		wg.Wait()
		close(results)
		got := map[string]bool{}
		for msg := range results {
			got[msg] = true
		}
		if !got["pkt-1"] || !got["pkt-2"] {
			t.Fatalf("concurrent readers received %v, want both pkt-1 and pkt-2", got)
		}
	})
}

func TestNATCloseRemovesEndpointFromWorld(t *testing.T) {
	t.Parallel()
	w := NewWorld()
	defer func() { _ = w.Close() }()

	pubIP := netip.MustParseAddr("203.0.113.170")
	nat1, err := w.AddNAT(NATConfig{
		PublicIP:  pubIP,
		Mapping:   MappingEIM,
		Filtering: FilterEIF,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := nat1.Close(); err != nil {
		t.Fatal(err)
	}

	// Re-registering the same public IP must succeed now that nat1 was removed.
	nat2, err := w.AddNAT(NATConfig{
		PublicIP:  pubIP,
		Mapping:   MappingEIM,
		Filtering: FilterEIF,
	})
	if err != nil {
		t.Fatalf("AddNAT after previous NAT.Close(): %v", err)
	}
	if nat2.PublicIP() != pubIP {
		t.Fatalf("nat2.PublicIP() = %s, want %s", nat2.PublicIP(), pubIP)
	}
}
