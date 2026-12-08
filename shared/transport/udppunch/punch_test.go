package udppunch

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/netpath/nattest"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/quic"
)

func TestProtocolEncodeDecode(t *testing.T) {
	tok, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	if tok.IsZero() {
		t.Fatal("generated token is zero")
	}

	for _, kind := range []PacketKind{PacketProbe, PacketAck, PacketNominate} {
		raw, err := EncodePacket(Packet{
			Kind:    kind,
			Version: ProtocolVersion,
			Token:   tok,
			ProbeID: 0x0102030405060708,
		})
		if err != nil {
			t.Fatalf("EncodePacket(%v): %v", kind, err)
		}
		if len(raw) != PacketSize {
			t.Fatalf("len = %d, want %d", len(raw), PacketSize)
		}
		// Must satisfy quic-go non-QUIC demux mask (b[0] & 0xC0) == 0x00.
		if raw[0] != '/' || (raw[0]&0xC0) != 0 {
			t.Fatalf("first byte = 0x%02x, want '/' with (b[0]&0xC0)==0", raw[0])
		}
		for i := 28; i < PacketSize; i++ {
			if raw[i] != 0 {
				t.Fatalf("padding byte %d = 0x%02x, want 0", i, raw[i])
			}
		}

		dec, ok := DecodePacket(raw[:])
		if !ok {
			t.Fatalf("DecodePacket(%v) returned false", kind)
		}
		if dec.Kind != kind || dec.Version != ProtocolVersion || !dec.Token.Equal(tok) || dec.ProbeID != 0x0102030405060708 {
			t.Fatalf("decoded mismatch: got %+v", dec)
		}

		// Corrupt padding -> must reject.
		badPad := raw
		badPad[47] = 1
		if _, ok := DecodePacket(badPad[:]); ok {
			t.Fatalf("expected non-zero padding to be rejected")
		}
		// Wrong length -> must reject.
		if _, ok := DecodePacket(raw[:47]); ok {
			t.Fatalf("expected short packet to be rejected")
		}
	}
}

func TestPunchNATMatrixAndQUICHandoff(t *testing.T) {
	type endpointSpec struct {
		name      string
		public    bool
		mapping   nattest.MappingBehavior
		filtering nattest.FilteringBehavior
		publicIP  string
	}

	cases := []struct {
		name   string
		client endpointSpec
		daemon endpointSpec
	}{
		{
			name:   "open<->cone",
			client: endpointSpec{name: "open", public: true, publicIP: "198.51.100.10"},
			daemon: endpointSpec{name: "cone", mapping: nattest.MappingEIM, filtering: nattest.FilterADF, publicIP: "203.0.113.10"},
		},
		{
			name:   "cone<->cone",
			client: endpointSpec{name: "cone", mapping: nattest.MappingEIM, filtering: nattest.FilterADF, publicIP: "198.51.100.20"},
			daemon: endpointSpec{name: "cone", mapping: nattest.MappingEIM, filtering: nattest.FilterADF, publicIP: "203.0.113.20"},
		},
		{
			name:   "cone<->port",
			client: endpointSpec{name: "cone", mapping: nattest.MappingEIM, filtering: nattest.FilterADF, publicIP: "198.51.100.30"},
			daemon: endpointSpec{name: "port", mapping: nattest.MappingEIM, filtering: nattest.FilterAPDF, publicIP: "203.0.113.30"},
		},
		{
			name:   "port<->port",
			client: endpointSpec{name: "port", mapping: nattest.MappingEIM, filtering: nattest.FilterAPDF, publicIP: "198.51.100.40"},
			daemon: endpointSpec{name: "port", mapping: nattest.MappingEIM, filtering: nattest.FilterAPDF, publicIP: "203.0.113.40"},
		},
		{
			name:   "cone<->sym",
			client: endpointSpec{name: "cone", mapping: nattest.MappingEIM, filtering: nattest.FilterADF, publicIP: "198.51.100.50"},
			daemon: endpointSpec{name: "sym", mapping: nattest.MappingAPDM, filtering: nattest.FilterAPDF, publicIP: "203.0.113.50"},
		},
		{
			name:   "sym<->cone",
			client: endpointSpec{name: "sym", mapping: nattest.MappingAPDM, filtering: nattest.FilterAPDF, publicIP: "198.51.100.60"},
			daemon: endpointSpec{name: "cone", mapping: nattest.MappingEIM, filtering: nattest.FilterADF, publicIP: "203.0.113.60"},
		},
	}

	cert, err := quic.GenerateSelfSignedCert()
	if err != nil {
		t.Fatalf("GenerateSelfSignedCert: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := nattest.NewWorld()
			defer world.Close()

			stunSrv, err := nattest.StartSTUNServer(world, netip.MustParseAddr("192.0.2.1"), 3478)
			if err != nil {
				t.Fatalf("StartSTUNServer: %v", err)
			}
			defer stunSrv.Close()

			makeNode := func(spec endpointSpec) *nattest.Node {
				ip := netip.MustParseAddr(spec.publicIP)
				if spec.public {
					n, err := world.AddPublicHost(ip)
					if err != nil {
						t.Fatalf("AddPublicHost %s: %v", spec.name, err)
					}
					return n
				}
				router, err := world.AddNAT(nattest.NATConfig{
					PublicIP:  ip,
					Mapping:   spec.mapping,
					Filtering: spec.filtering,
					Latency:   2 * time.Millisecond,
				})
				if err != nil {
					t.Fatalf("AddNAT %s: %v", spec.name, err)
				}
				n, err := router.NewNode()
				if err != nil {
					t.Fatalf("NewNode %s: %v", spec.name, err)
				}
				return n
			}

			clientNode := makeNode(tc.client)
			daemonNode := makeNode(tc.daemon)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			clientSTUN, err := GatherSTUNSocket(ctx, func() (net.PacketConn, error) {
				return clientNode.ListenUDP(0)
			}, []*net.UDPAddr{stunSrv.Addr()}, 3)
			if err != nil {
				t.Fatalf("client GatherSTUNSocket: %v", err)
			}
			defer clientSTUN.Conn.Close()

			daemonSTUN, err := GatherSTUNSocket(ctx, func() (net.PacketConn, error) {
				return daemonNode.ListenUDP(0)
			}, []*net.UDPAddr{stunSrv.Addr()}, 3)
			if err != nil {
				t.Fatalf("daemon GatherSTUNSocket: %v", err)
			}
			defer daemonSTUN.Conn.Close()

			c2d, err := GenerateToken()
			if err != nil {
				t.Fatal(err)
			}
			d2c, err := GenerateToken()
			if err != nil {
				t.Fatal(err)
			}

			clientCand := Candidate{Addr: net.UDPAddrFromAddrPort(daemonSTUN.MappedAddr)}
			daemonCand := Candidate{Addr: net.UDPAddrFromAddrPort(clientSTUN.MappedAddr)}

			var (
				clientRes Result
				daemonRes Result
				clientErr error
				daemonErr error
				wg        sync.WaitGroup
			)
			wg.Add(2)
			go func() {
				defer wg.Done()
				clientRes, clientErr = Punch(ctx, Config{
					Controlling: true,
					Sockets:     []Socket{{Conn: clientSTUN.Conn}},
					Candidates:  []Candidate{clientCand},
					SendToken:   c2d,
					RecvToken:   d2c,
				})
			}()
			go func() {
				defer wg.Done()
				daemonRes, daemonErr = Punch(ctx, Config{
					Controlling: false,
					Sockets:     []Socket{{Conn: daemonSTUN.Conn}},
					Candidates:  []Candidate{daemonCand},
					SendToken:   d2c,
					RecvToken:   c2d,
				})
			}()
			wg.Wait()

			if clientErr != nil {
				t.Fatalf("client Punch failed: %v", clientErr)
			}
			if daemonErr != nil {
				t.Fatalf("daemon Punch failed: %v", daemonErr)
			}
			if clientRes.Conn != clientSTUN.Conn || daemonRes.Conn != daemonSTUN.Conn {
				t.Fatalf("expected Punch to return the exact punched PacketConns")
			}

			// Immediately hand the EXACT SAME punched PacketConns to QUIC!
			type sessRes struct {
				sess *quic.Session
				err  error
			}
			daemonSessCh := make(chan sessRes, 1)
			go func() {
				s, err := quic.ListenSinglePacketConn(ctx, daemonRes.Conn, cert, quic.PacketConnListenConfig{
					CloseConnOnClose: false,
				})
				daemonSessCh <- sessRes{sess: s, err: err}
			}()

			clientSess, err := quic.DialPacketConn(ctx, clientRes.Conn, clientRes.RemoteAddr, quic.PacketConnDialConfig{
				CloseConnOnClose: false,
			})
			if err != nil {
				t.Fatalf("quic.DialPacketConn after punch: %v", err)
			}
			defer clientSess.Close()

			dres := <-daemonSessCh
			if dres.err != nil {
				t.Fatalf("quic.ListenSinglePacketConn after punch: %v", dres.err)
			}
			daemonSess := dres.sess
			defer daemonSess.Close()

			cb, err := clientSess.PeerBinding()
			if err != nil {
				t.Fatalf("client PeerBinding: %v", err)
			}
			sb, err := daemonSess.PeerBinding()
			if err != nil {
				t.Fatalf("daemon PeerBinding: %v", err)
			}
			if cb.Kind != transport.ChannelBindingTLSExporter || cb != sb {
				t.Fatalf("PeerBinding mismatch: client=%+v daemon=%+v", cb, sb)
			}

			// Verify data flows end-to-end over the punched QUIC session.
			cs, err := clientSess.OpenStream(ctx, transport.StreamSpec{StreamID: "s1", ResourceKind: "control"})
			if err != nil {
				t.Fatalf("OpenStream: %v", err)
			}
			ds, err := daemonSess.AcceptStream(ctx)
			if err != nil {
				t.Fatalf("AcceptStream: %v", err)
			}
			if err := cs.Send(ctx, []byte("ping-"+tc.name)); err != nil {
				t.Fatalf("Send: %v", err)
			}
			got, err := ds.Recv(ctx)
			if err != nil {
				t.Fatalf("Recv: %v", err)
			}
			if string(got) != "ping-"+tc.name {
				t.Fatalf("got %q, want %q", got, "ping-"+tc.name)
			}
		})
	}
}

func TestPunchSymToSymTimesOutCleanlyWithoutGoroutineLeaks(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	stunSrv, err := nattest.StartSTUNServer(world, netip.MustParseAddr("192.0.2.2"), 3478)
	if err != nil {
		t.Fatal(err)
	}
	defer stunSrv.Close()

	natA, err := world.AddNAT(nattest.NATConfig{
		PublicIP:  netip.MustParseAddr("198.51.100.71"),
		Mapping:   nattest.MappingAPDM,
		Filtering: nattest.FilterAPDF,
	})
	if err != nil {
		t.Fatal(err)
	}
	natB, err := world.AddNAT(nattest.NATConfig{
		PublicIP:  netip.MustParseAddr("203.0.113.72"),
		Mapping:   nattest.MappingAPDM,
		Filtering: nattest.FilterAPDF,
	})
	if err != nil {
		t.Fatal(err)
	}
	nodeA, err := natA.NewNode()
	if err != nil {
		t.Fatal(err)
	}
	nodeB, err := natB.NewNode()
	if err != nil {
		t.Fatal(err)
	}

	c2d, _ := GenerateToken()
	d2c, _ := GenerateToken()

	runtime.GC()
	baseline := runtime.NumGoroutine()

	for round := 0; round < 2; round++ {
		gatherCtx, gatherCancel := context.WithTimeout(context.Background(), time.Second)
		sa, err := GatherSTUNSocket(gatherCtx, func() (net.PacketConn, error) { return nodeA.ListenUDP(0) }, []*net.UDPAddr{stunSrv.Addr()}, 3)
		if err != nil {
			gatherCancel()
			t.Fatal(err)
		}
		sb, err := GatherSTUNSocket(gatherCtx, func() (net.PacketConn, error) { return nodeB.ListenUDP(0) }, []*net.UDPAddr{stunSrv.Addr()}, 3)
		gatherCancel()
		if err != nil {
			sa.Conn.Close()
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
		var wg sync.WaitGroup
		var errA, errB error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errA = Punch(ctx, Config{
				Controlling: true,
				Sockets:     []Socket{{Conn: sa.Conn}},
				Candidates:  []Candidate{{Addr: net.UDPAddrFromAddrPort(sb.MappedAddr)}},
				SendToken:   c2d,
				RecvToken:   d2c,
			})
		}()
		go func() {
			defer wg.Done()
			_, errB = Punch(ctx, Config{
				Controlling: false,
				Sockets:     []Socket{{Conn: sb.Conn}},
				Candidates:  []Candidate{{Addr: net.UDPAddrFromAddrPort(sa.MappedAddr)}},
				SendToken:   d2c,
				RecvToken:   c2d,
			})
		}()
		wg.Wait()
		cancel()
		_ = sa.Conn.Close()
		_ = sb.Conn.Close()

		if !errors.Is(errA, context.DeadlineExceeded) || !errors.Is(errB, context.DeadlineExceeded) {
			t.Fatalf("sym<->sym expected DeadlineExceeded, got errA=%v errB=%v", errA, errB)
		}
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		if runtime.NumGoroutine() <= baseline+1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("goroutine leak after sym<->sym timeouts: baseline=%d current=%d", baseline, runtime.NumGoroutine())
}

func TestGatherSTUNSocketRetriesCGNATLowPorts(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	stunSrv, err := nattest.StartSTUNServer(world, netip.MustParseAddr("192.0.2.10"), 3478)
	if err != nil {
		t.Fatal(err)
	}
	defer stunSrv.Close()

	// Inject 2 low ports (<1024); the 3rd socket should get a healthy >=1024 port.
	cgnat, err := world.AddNAT(nattest.NATConfig{
		PublicIP:      netip.MustParseAddr("198.51.100.88"),
		Mapping:       nattest.MappingEIM,
		Filtering:     nattest.FilterADF,
		LowPortInject: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	node, err := cgnat.NewNode()
	if err != nil {
		t.Fatal(err)
	}

	var opened []net.PacketConn
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	res, err := GatherSTUNSocket(ctx, func() (net.PacketConn, error) {
		pc, err := node.ListenUDP(0)
		if err == nil {
			opened = append(opened, pc)
		}
		return pc, err
	}, []*net.UDPAddr{stunSrv.Addr()}, 3)
	if err != nil {
		t.Fatalf("GatherSTUNSocket: %v", err)
	}
	defer res.Conn.Close()

	if res.Attempts != 3 {
		t.Fatalf("Attempts = %d, want 3 (2 low-port retries + 1 success)", res.Attempts)
	}
	if res.MappedAddr.Port() < 1024 {
		t.Fatalf("MappedAddr port = %d, want >= 1024", res.MappedAddr.Port())
	}
	// Earlier low-port sockets must have been closed.
	for i := 0; i < len(opened)-1; i++ {
		if _, werr := opened[i].WriteTo([]byte("x"), stunSrv.Addr()); !errors.Is(werr, net.ErrClosed) {
			t.Fatalf("expected rejected low-port socket %d to be closed, got %v", i, werr)
		}
	}

	// Exhausting maxLowPortRetries must return ErrLowMappedPort.
	cgnatExhaust, err := world.AddNAT(nattest.NATConfig{
		PublicIP:      netip.MustParseAddr("198.51.100.89"),
		Mapping:       nattest.MappingEIM,
		Filtering:     nattest.FilterADF,
		LowPortInject: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	nodeExhaust, err := cgnatExhaust.NewNode()
	if err != nil {
		t.Fatal(err)
	}
	_, err = GatherSTUNSocket(ctx, func() (net.PacketConn, error) {
		return nodeExhaust.ListenUDP(0)
	}, []*net.UDPAddr{stunSrv.Addr()}, 3)
	if !errors.Is(err, ErrLowMappedPort) {
		t.Fatalf("expected ErrLowMappedPort when all retries < 1024, got %v", err)
	}
}

func TestPunchSecurityRejectsWrongTokensFakeQUICAndCapsLearned(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	daemonHost, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.100"))
	if err != nil {
		t.Fatal(err)
	}
	attackerHost, err := world.AddPublicHost(netip.MustParseAddr("203.0.113.200"))
	if err != nil {
		t.Fatal(err)
	}
	legitClientHost, err := world.AddPublicHost(netip.MustParseAddr("203.0.113.101"))
	if err != nil {
		t.Fatal(err)
	}

	daemonPC, err := daemonHost.ListenUDP(45000)
	if err != nil {
		t.Fatal(err)
	}
	defer daemonPC.Close()
	attackerPC, err := attackerHost.ListenUDP(45001)
	if err != nil {
		t.Fatal(err)
	}
	defer attackerPC.Close()
	legitPC, err := legitClientHost.ListenUDP(45002)
	if err != nil {
		t.Fatal(err)
	}
	defer legitPC.Close()

	c2d, _ := GenerateToken()
	d2c, _ := GenerateToken()
	wrongTok, _ := GenerateToken()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	daemonDone := make(chan Result, 1)
	daemonErrCh := make(chan error, 1)
	go func() {
		res, err := Punch(ctx, Config{
			Controlling: false,
			Sockets:     []Socket{{Conn: daemonPC}},
			Candidates:  nil,
			SendToken:   d2c,
			RecvToken:   c2d,
		})
		if err != nil {
			daemonErrCh <- err
			return
		}
		daemonDone <- res
	}()

	time.Sleep(15 * time.Millisecond)

	// 1. Send spoofed wrong-token /PP, /PA, /PN and self-reflected d2c token /PN.
	for _, tok := range []Token{wrongTok, d2c} {
		for _, kind := range []PacketKind{PacketProbe, PacketAck, PacketNominate} {
			raw, _ := EncodePacket(Packet{Kind: kind, Version: ProtocolVersion, Token: tok, ProbeID: 1})
			_, _ = attackerPC.WriteTo(raw[:], daemonPC.LocalAddr())
		}
	}

	// 2. Send a fake 1200-byte 0x80 packet (old vulnerable QUIC Initial heuristic).
	fakeQUIC := make([]byte, 1200)
	fakeQUIC[0] = 0xC0 // long header with 0x80 set
	_, _ = attackerPC.WriteTo(fakeQUIC, daemonPC.LocalAddr())

	// Ensure attacker got ZERO replies and daemon did NOT abort!
	_ = attackerPC.SetReadDeadline(time.Now().Add(60 * time.Millisecond))
	buf := make([]byte, 2048)
	if n, _, rerr := attackerPC.ReadFrom(buf); rerr == nil && n > 0 {
		t.Fatalf("attacker received unexpected reply (%d bytes): %x", n, buf[:n])
	}
	select {
	case res := <-daemonDone:
		t.Fatalf("daemon aborted prematurely on spoofed packets: %+v", res)
	case err := <-daemonErrCh:
		t.Fatalf("daemon errored prematurely: %v", err)
	default:
	}

	// 3. Now flood daemon with 12 distinct public peers sending VALID /PP to
	// verify learned[] is strictly capped at MaxLearnedPeers (8) AND rejects
	// loopback/multicast/private addrs.
	if isAcceptableLearnedAddr(netip.MustParseAddr("127.0.0.1"), true) {
		t.Fatal("loopback must be rejected from learned[]")
	}
	if isAcceptableLearnedAddr(netip.MustParseAddr("224.0.0.1"), true) {
		t.Fatal("multicast must be rejected from learned[]")
	}
	if isAcceptableLearnedAddr(netip.MustParseAddr("0.0.0.0"), true) {
		t.Fatal("unspecified must be rejected from learned[]")
	}
	if isAcceptableLearnedAddr(netip.MustParseAddr("255.255.255.255"), true) {
		t.Fatal("broadcast 255.255.255.255 must be rejected from learned[]")
	}
	if isAcceptableLearnedAddr(netip.MustParseAddr("198.18.0.1"), true) {
		t.Fatal("Fake-IP 198.18.0.0/15 must be rejected from learned[]")
	}
	if isAcceptableLearnedAddr(netip.MustParseAddr("10.0.0.5"), false) {
		t.Fatal("RFC1918 must be rejected when AllowPrivateLearned=false")
	}
	if !isAcceptableLearnedAddr(netip.MustParseAddr("10.0.0.5"), true) {
		t.Fatal("RFC1918 should be accepted when AllowPrivateLearned=true")
	}

	extraPeers := make([]*nattest.PacketConn, 0, 12)
	for i := 0; i < 12; i++ {
		h, err := world.AddPublicHost(netip.AddrFrom4([4]byte{198, 51, 100, byte(110 + i)}))
		if err != nil {
			t.Fatal(err)
		}
		pc, err := h.ListenUDP(uint16(46000 + i))
		if err != nil {
			t.Fatal(err)
		}
		defer pc.Close()
		extraPeers = append(extraPeers, pc)

		probe, _ := EncodePacket(Packet{Kind: PacketProbe, Version: ProtocolVersion, Token: c2d, ProbeID: uint64(100 + i)})
		_, _ = pc.WriteTo(probe[:], daemonPC.LocalAddr())
	}

	// Wait for one burst interval and count how many of the 12 peers receive a
	// proactive /PP probe from daemon (meaning they were inserted into learned[]).
	time.Sleep(60 * time.Millisecond)
	learnedProbeCount := 0
	for _, pc := range extraPeers {
		gotPP := false
		_ = pc.SetReadDeadline(time.Now().Add(5 * time.Millisecond))
		for {
			n, _, err := pc.ReadFrom(buf)
			if err != nil {
				break
			}
			if pkt, ok := DecodePacket(buf[:n]); ok && pkt.Kind == PacketProbe {
				gotPP = true
			}
		}
		if gotPP {
			learnedProbeCount++
		}
	}
	if learnedProbeCount > MaxLearnedPeers {
		t.Fatalf("learned[] exceeded cap: %d peers probed, want <= %d", learnedProbeCount, MaxLearnedPeers)
	}
	if learnedProbeCount != MaxLearnedPeers {
		t.Fatalf("expected exactly %d learned peers probed, got %d", MaxLearnedPeers, learnedProbeCount)
	}

	// 4. Finally, legitimate client sends valid /PN -> daemon accepts legit client!
	nom, _ := EncodePacket(Packet{Kind: PacketNominate, Version: ProtocolVersion, Token: c2d})
	_, _ = legitPC.WriteTo(nom[:], daemonPC.LocalAddr())

	select {
	case res := <-daemonDone:
		if res.RemoteAddr.String() != legitPC.LocalAddr().String() {
			t.Fatalf("daemon nominated %v, want %v", res.RemoteAddr, legitPC.LocalAddr())
		}
	case err := <-daemonErrCh:
		t.Fatalf("daemon failed: %v", err)
	case <-time.After(time.Second):
		t.Fatal("daemon did not exit on valid /PN")
	}
}

func TestPunchNominationLANImmediateAndWANIPv4VsIPv6LowerRTT(t *testing.T) {
	t.Run("LAN immediate 0ms nomination", func(t *testing.T) {
		world := nattest.NewWorld()
		defer world.Close()

		// Fast LAN pair (0ms latency) vs slow WAN pair (40ms latency).
		clientHost, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.1"))
		daemonLANHost, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.2"))
		wanNAT, _ := world.AddNAT(nattest.NATConfig{
			PublicIP:  netip.MustParseAddr("203.0.113.2"),
			Mapping:   nattest.MappingEIM,
			Filtering: nattest.FilterOpen,
			Latency:   40 * time.Millisecond,
		})
		daemonWANNode, _ := wanNAT.NewNode()

		clientPC, _ := clientHost.ListenUDP(47001)
		defer clientPC.Close()
		daemonLANPC, _ := daemonLANHost.ListenUDP(47002)
		defer daemonLANPC.Close()
		daemonWANPC, _ := daemonWANNode.ListenUDP(47003)
		defer daemonWANPC.Close()

		c2d, _ := GenerateToken()
		d2c, _ := GenerateToken()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		var clientRes, daemonRes Result
		var clientErr, daemonErr error

		start := time.Now()
		wg.Add(2)
		go func() {
			defer wg.Done()
			clientRes, clientErr = Punch(ctx, Config{
				Controlling:   true,
				LANWaitWindow: 150 * time.Millisecond,
				Sockets:       []Socket{{Conn: clientPC}},
				Candidates: []Candidate{
					{Addr: daemonLANPC.LocalAddr().(*net.UDPAddr), IsLAN: true},
					{Addr: &net.UDPAddr{IP: net.ParseIP("203.0.113.2"), Port: 40000}, IsLAN: false},
				},
				SendToken: c2d,
				RecvToken: d2c,
			})
		}()
		go func() {
			defer wg.Done()
			daemonRes, daemonErr = Punch(ctx, Config{
				Controlling: false,
				Sockets:     []Socket{{Conn: daemonLANPC}, {Conn: daemonWANPC}},
				Candidates:  []Candidate{{Addr: clientPC.LocalAddr().(*net.UDPAddr)}},
				SendToken:   d2c,
				RecvToken:   c2d,
			})
		}()
		wg.Wait()
		elapsed := time.Since(start)

		if clientErr != nil || daemonErr != nil {
			t.Fatalf("punch failed: client=%v daemon=%v", clientErr, daemonErr)
		}
		if !clientRes.IsLAN || clientRes.RemoteAddr.String() != daemonLANPC.LocalAddr().String() {
			t.Fatalf("expected LAN winner, got %+v", clientRes)
		}
		if daemonRes.Conn != daemonLANPC {
			t.Fatalf("expected daemon LAN socket to win")
		}
		// Should NOT wait LANWaitWindow (150ms) when LAN answers immediately.
		if elapsed > 100*time.Millisecond {
			t.Fatalf("LAN immediate nomination took too long: %v", elapsed)
		}
	})

	t.Run("WAN waits LANWaitWindow and prefers slower LAN if it answers", func(t *testing.T) {
		world := nattest.NewWorld()
		defer world.Close()

		clientHost, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.3"))
		daemonWANHost, _ := world.AddPublicHost(netip.MustParseAddr("203.0.113.3"))
		lanNAT, _ := world.AddNAT(nattest.NATConfig{
			PublicIP:  netip.MustParseAddr("198.51.100.4"),
			Mapping:   nattest.MappingEIM,
			Filtering: nattest.FilterOpen,
			Latency:   8 * time.Millisecond, // RTT ~16ms, arrives after 0ms WAN but within 50ms LANWaitWindow
		})
		daemonLANNode, _ := lanNAT.NewNode()

		clientPC, _ := clientHost.ListenUDP(47011)
		defer clientPC.Close()
		daemonWANPC, _ := daemonWANHost.ListenUDP(47012)
		defer daemonWANPC.Close()
		daemonLANPC, _ := daemonLANNode.ListenUDP(47013)
		defer daemonLANPC.Close()

		// Prime lanNAT mapping so we know its mapped port.
		stunSrv, _ := nattest.StartSTUNServer(world, netip.MustParseAddr("192.0.2.15"), 3478)
		defer stunSrv.Close()
		lanMapped, err := nattest.QuerySTUN(daemonLANPC, stunSrv.Addr(), time.Second)
		if err != nil {
			t.Fatal(err)
		}

		c2d, _ := GenerateToken()
		d2c, _ := GenerateToken()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		var clientRes Result
		var clientErr, daemonErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			clientRes, clientErr = Punch(ctx, Config{
				Controlling:   true,
				LANWaitWindow: 60 * time.Millisecond,
				Sockets:       []Socket{{Conn: clientPC}},
				Candidates: []Candidate{
					{Addr: daemonWANPC.LocalAddr().(*net.UDPAddr), IsLAN: false},
					{Addr: net.UDPAddrFromAddrPort(lanMapped), IsLAN: true},
				},
				SendToken: c2d,
				RecvToken: d2c,
			})
		}()
		go func() {
			defer wg.Done()
			_, daemonErr = Punch(ctx, Config{
				Controlling: false,
				Sockets:     []Socket{{Conn: daemonWANPC}, {Conn: daemonLANPC}},
				Candidates:  []Candidate{{Addr: clientPC.LocalAddr().(*net.UDPAddr)}},
				SendToken:   d2c,
				RecvToken:   c2d,
			})
		}()
		wg.Wait()

		if clientErr != nil || daemonErr != nil {
			t.Fatalf("punch failed: client=%v daemon=%v", clientErr, daemonErr)
		}
		if !clientRes.IsLAN {
			t.Fatalf("expected LAN candidate to beat earlier WAN within LANWaitWindow, got %+v", clientRes)
		}
	})

	t.Run("WAN IPv4 vs IPv6 picks lower-RTT path with <=10ms IPv6 bonus", func(t *testing.T) {
		runDualStack := func(v4OneWay, v6OneWay time.Duration) Result {
			world := nattest.NewWorld()
			defer world.Close()

			stun4, _ := nattest.StartSTUNServer(world, netip.MustParseAddr("192.0.2.21"), 3478)
			defer stun4.Close()
			stun6, _ := nattest.StartSTUNServer(world, netip.MustParseAddr("2001:db8:2::21"), 3478)
			defer stun6.Close()

			c4Host, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.31"))
			c6Host, _ := world.AddPublicHost(netip.MustParseAddr("2001:db8:1::31"))

			d4NAT, _ := world.AddNAT(nattest.NATConfig{
				PublicIP:  netip.MustParseAddr("203.0.113.31"),
				Mapping:   nattest.MappingEIM,
				Filtering: nattest.FilterOpen,
				Latency:   v4OneWay,
			})
			d6NAT, _ := world.AddNAT(nattest.NATConfig{
				PublicIP:  netip.MustParseAddr("2001:db8:3::31"),
				Mapping:   nattest.MappingEIM,
				Filtering: nattest.FilterOpen,
				Latency:   v6OneWay,
			})
			d4Node, _ := d4NAT.NewNode()
			d6Node, _ := d6NAT.NewNode()

			c4PC, _ := c4Host.ListenUDP(48001)
			defer c4PC.Close()
			c6PC, _ := c6Host.ListenUDP(48002)
			defer c6PC.Close()
			d4PC, _ := d4Node.ListenUDP(48003)
			defer d4PC.Close()
			d6PC, _ := d6Node.ListenUDP(48004)
			defer d6PC.Close()

			d4Mapped, err := nattest.QuerySTUN(d4PC, stun4.Addr(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			d6Mapped, err := nattest.QuerySTUN(d6PC, stun6.Addr(), time.Second)
			if err != nil {
				t.Fatal(err)
			}

			c2d, _ := GenerateToken()
			d2c, _ := GenerateToken()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			var wg sync.WaitGroup
			var clientRes Result
			var clientErr, daemonErr error
			wg.Add(2)
			go func() {
				defer wg.Done()
				clientRes, clientErr = Punch(ctx, Config{
					Controlling: true,
					Sockets: []Socket{
						{Conn: c4PC, IsIPv6: false},
						{Conn: c6PC, IsIPv6: true},
					},
					Candidates: []Candidate{
						{Addr: net.UDPAddrFromAddrPort(d4Mapped), IsIPv6: false},
						{Addr: net.UDPAddrFromAddrPort(d6Mapped), IsIPv6: true},
					},
					SendToken: c2d,
					RecvToken: d2c,
				})
			}()
			go func() {
				defer wg.Done()
				_, daemonErr = Punch(ctx, Config{
					Controlling: false,
					Sockets: []Socket{
						{Conn: d4PC, IsIPv6: false},
						{Conn: d6PC, IsIPv6: true},
					},
					Candidates: []Candidate{
						{Addr: c4PC.LocalAddr().(*net.UDPAddr), IsIPv6: false},
						{Addr: c6PC.LocalAddr().(*net.UDPAddr), IsIPv6: true},
					},
					SendToken: d2c,
					RecvToken: c2d,
				})
			}()
			wg.Wait()
			if clientErr != nil || daemonErr != nil {
				t.Fatalf("dual-stack punch failed: client=%v daemon=%v", clientErr, daemonErr)
			}
			return clientRes
		}

		// Case 1: IPv4 is much faster (RTT 4ms) than IPv6 (RTT 60ms) -> IPv4 MUST win!
		resFastV4 := runDualStack(2*time.Millisecond, 30*time.Millisecond)
		if resFastV4.IsIPv6 {
			t.Fatalf("expected faster IPv4 (RTT 4ms) to beat slower IPv6 (RTT 60ms), got %+v", resFastV4)
		}

		// Case 2: IPv6 is faster (RTT 4ms) than IPv4 (RTT 60ms) -> IPv6 MUST win!
		resFastV6 := runDualStack(30*time.Millisecond, 2*time.Millisecond)
		if !resFastV6.IsIPv6 {
			t.Fatalf("expected faster IPv6 (RTT 4ms) to beat slower IPv4 (RTT 60ms), got %+v", resFastV6)
		}
	})
}

func TestPunchDaemonAcceptedChannelExitsCleanly(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	h, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.199"))
	if err != nil {
		t.Fatal(err)
	}
	pc, err := h.ListenUDP(49000)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	c2d, _ := GenerateToken()
	d2c, _ := GenerateToken()
	accepted := make(chan *net.UDPAddr, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	peerAddr := &net.UDPAddr{IP: net.ParseIP("203.0.113.199"), Port: 51234}
	go func() {
		time.Sleep(25 * time.Millisecond)
		accepted <- peerAddr
	}()

	res, err := Punch(ctx, Config{
		Controlling: false,
		Sockets:     []Socket{{Conn: pc}},
		SendToken:   d2c,
		RecvToken:   c2d,
		Accepted:    accepted,
	})
	if err != nil {
		t.Fatalf("Punch with Accepted channel: %v", err)
	}
	if !bytes.Equal(res.RemoteAddr.IP.To4(), peerAddr.IP.To4()) || res.RemoteAddr.Port != peerAddr.Port {
		t.Fatalf("RemoteAddr = %v, want %v", res.RemoteAddr, peerAddr)
	}
}

type wildcardLocalAddrPacketConn struct {
	net.PacketConn
	localAddr *net.UDPAddr
}

func (w *wildcardLocalAddrPacketConn) LocalAddr() net.Addr { return w.localAddr }

func TestPunchDualStackWildcardSocketProbesIPv4Candidates(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	clientHost, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.210"))
	if err != nil {
		t.Fatal(err)
	}
	daemonHost, err := world.AddPublicHost(netip.MustParseAddr("203.0.113.210"))
	if err != nil {
		t.Fatal(err)
	}
	clientRawPC, err := clientHost.ListenUDP(49101)
	if err != nil {
		t.Fatal(err)
	}
	defer clientRawPC.Close()
	daemonPC, err := daemonHost.ListenUDP(49102)
	if err != nil {
		t.Fatal(err)
	}
	defer daemonPC.Close()

	// Simulate an OS dual-stack wildcard socket whose LocalAddr() is [::]:port
	// (e.g. net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv6unspecified})).
	dualStackClientPC := &wildcardLocalAddrPacketConn{
		PacketConn: clientRawPC,
		localAddr:  &net.UDPAddr{IP: net.IPv6unspecified, Port: 49101},
	}

	c2d, _ := GenerateToken()
	d2c, _ := GenerateToken()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	var clientRes Result
	var clientErr, daemonErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		clientRes, clientErr = Punch(ctx, Config{
			Controlling: true,
			Sockets:     []Socket{{Conn: dualStackClientPC, IsIPv6: false}},
			Candidates:  []Candidate{{Addr: daemonPC.LocalAddr().(*net.UDPAddr), IsIPv6: false}},
			SendToken:   c2d,
			RecvToken:   d2c,
		})
	}()
	go func() {
		defer wg.Done()
		_, daemonErr = Punch(ctx, Config{
			Controlling: false,
			Sockets:     []Socket{{Conn: daemonPC}},
			Candidates:  []Candidate{{Addr: clientRawPC.LocalAddr().(*net.UDPAddr)}},
			SendToken:   d2c,
			RecvToken:   c2d,
		})
	}()
	wg.Wait()

	if clientErr != nil || daemonErr != nil {
		t.Fatalf("dual-stack [::]:port socket failed to punch IPv4 candidate: client=%v daemon=%v", clientErr, daemonErr)
	}
	if clientRes.Conn != dualStackClientPC || clientRes.IsIPv6 {
		t.Fatalf("unexpected client result: %+v", clientRes)
	}
}

func TestPunchDaemonAcceptedPicksAckedSocketOnMultiSocket(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	daemonHost1, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.221"))
	daemonHost2, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.222"))
	clientHost, _ := world.AddPublicHost(netip.MustParseAddr("203.0.113.221"))

	daemonPC1, _ := daemonHost1.ListenUDP(49201)
	defer daemonPC1.Close()
	daemonPC2, _ := daemonHost2.ListenUDP(49202)
	defer daemonPC2.Close()
	clientPC, _ := clientHost.ListenUDP(49203)
	defer clientPC.Close()

	c2d, _ := GenerateToken()
	d2c, _ := GenerateToken()
	accepted := make(chan *net.UDPAddr, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Client only replies /PA to daemonPC2 (socket index 1), never daemonPC1 (socket index 0).
	go func() {
		buf := make([]byte, 2048)
		_ = clientPC.SetReadDeadline(time.Now().Add(time.Second))
		for {
			n, from, err := clientPC.ReadFrom(buf)
			if err != nil {
				return
			}
			pkt, ok := DecodePacket(buf[:n])
			if !ok || pkt.Kind != PacketProbe || !pkt.Token.Equal(d2c) {
				continue
			}
			if from.String() == daemonPC2.LocalAddr().String() {
				ack, _ := EncodePacket(Packet{Kind: PacketAck, Version: ProtocolVersion, Token: c2d, ProbeID: pkt.ProbeID})
				_, _ = clientPC.WriteTo(ack[:], from)
				time.Sleep(25 * time.Millisecond)
				accepted <- clientPC.LocalAddr().(*net.UDPAddr)
				return
			}
		}
	}()

	res, err := Punch(ctx, Config{
		Controlling: false,
		Sockets:     []Socket{{Conn: daemonPC1}, {Conn: daemonPC2}},
		Candidates:  []Candidate{{Addr: clientPC.LocalAddr().(*net.UDPAddr), IsLAN: true}},
		SendToken:   d2c,
		RecvToken:   c2d,
		Accepted:    accepted,
	})
	if err != nil {
		t.Fatalf("Punch failed: %v", err)
	}
	if res.Conn != daemonPC2 || !res.IsLAN {
		t.Fatalf("expected Accepted to resolve acked daemonPC2 with IsLAN=true, got conn==pc2:%v isLAN:%v", res.Conn == daemonPC2, res.IsLAN)
	}
}
