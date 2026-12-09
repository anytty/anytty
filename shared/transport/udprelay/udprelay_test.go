package udprelay_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/netpath/nattest"
	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/udprelay"
)

func TestIsRelayPacketNonCollision(t *testing.T) {
	t.Parallel()

	tok, err := udprelay.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	valid := make([]byte, udprelay.HeaderSize)
	udprelay.EncodeHeader(valid, tok)
	if !udprelay.IsRelayPacket(valid) {
		t.Fatal("valid 20-byte relay packet rejected")
	}
	if (valid[0] & 0xC0) != 0x00 {
		t.Fatalf("first byte 0x%02x must have top two bits 00 to avoid QUIC collision", valid[0])
	}

	// Short packet (< 20 bytes)
	if udprelay.IsRelayPacket(valid[:19]) {
		t.Fatal("19-byte packet should not match IsRelayPacket")
	}

	// QUIC long header (0xC0..0xFF) and short header (0x40..0x7F)
	quicLong := make([]byte, 64)
	quicLong[0] = 0xC3
	if udprelay.IsRelayPacket(quicLong) {
		t.Fatal("QUIC long header collided with IsRelayPacket")
	}
	quicShort := make([]byte, 64)
	quicShort[0] = 0x41
	if udprelay.IsRelayPacket(quicShort) {
		t.Fatal("QUIC short header collided with IsRelayPacket")
	}

	// STUN Binding Request (0x00 0x01 ... magic cookie 0x2112A442 at [4..7])
	stunPkt := make([]byte, 20)
	stunPkt[0], stunPkt[1] = 0x00, 0x01
	stunPkt[4], stunPkt[5], stunPkt[6], stunPkt[7] = 0x21, 0x12, 0xA4, 0x42
	if udprelay.IsRelayPacket(stunPkt) {
		t.Fatal("STUN Binding Request collided with IsRelayPacket")
	}

	// "/FT " NAT filtering probe
	ftPkt := make([]byte, 64)
	copy(ftPkt, "/FT 0123456789abcdef")
	if udprelay.IsRelayPacket(ftPkt) {
		t.Fatal("/FT probe collided with IsRelayPacket")
	}
}

func TestQUICOverUDPRelayBetweenTwoSymmetricNATs(t *testing.T) {
	t.Parallel()

	world := nattest.NewWorld()
	defer world.Close()

	// Public relay host on port 41102.
	relayHost, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.10"))
	if err != nil {
		t.Fatal(err)
	}
	relayPC, err := relayHost.ListenUDP(41102)
	if err != nil {
		t.Fatal(err)
	}
	defer relayPC.Close()

	srv := udprelay.NewServer(relayPC)
	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- srv.Serve() }()
	defer func() {
		_ = srv.Close()
		if err := <-serveErrCh; err != nil {
			t.Errorf("relay Serve error: %v", err)
		}
	}()

	// Two strict Symmetric NATs (MappingAPDM + FilterAPDF).
	clientNAT, err := world.AddNAT(nattest.NATConfig{
		PublicIP:  netip.MustParseAddr("203.0.113.10"),
		Mapping:   nattest.MappingAPDM,
		Filtering: nattest.FilterAPDF,
	})
	if err != nil {
		t.Fatal(err)
	}
	daemonNAT, err := world.AddNAT(nattest.NATConfig{
		PublicIP:  netip.MustParseAddr("203.0.113.20"),
		Mapping:   nattest.MappingAPDM,
		Filtering: nattest.FilterAPDF,
	})
	if err != nil {
		t.Fatal(err)
	}

	clientNode, err := clientNAT.NewNode()
	if err != nil {
		t.Fatal(err)
	}
	daemonNode, err := daemonNAT.NewNode()
	if err != nil {
		t.Fatal(err)
	}

	clientRawPC, err := clientNode.ListenUDP(0)
	if err != nil {
		t.Fatal(err)
	}
	daemonRawPC, err := daemonNode.ListenUDP(0)
	if err != nil {
		t.Fatal(err)
	}

	clientTok, err := udprelay.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	daemonTok, err := udprelay.NewToken()
	if err != nil {
		t.Fatal(err)
	}

	var meteredIngress, meteredEgress atomic.Uint64
	if err := srv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "sym-sym-session",
		ClientToken: clientTok,
		DaemonToken: daemonTok,
		ExpiresAt:   time.Now().Add(time.Minute),
		OnBytes: func(ingress, egress uint64) {
			meteredIngress.Add(ingress)
			meteredEgress.Add(egress)
		},
	}); err != nil {
		t.Fatal(err)
	}
	if srv.SessionCount() != 1 {
		t.Fatalf("SessionCount = %d, want 1", srv.SessionCount())
	}

	relayAddr := relayPC.LocalAddr().(*net.UDPAddr)
	daemonRelayConn := udprelay.NewConn(daemonRawPC, relayAddr, daemonTok, daemonTok, udprelay.ConnConfig{
		KeepAliveInterval: 2 * time.Second,
	})
	clientRelayConn := udprelay.NewConn(clientRawPC, relayAddr, clientTok, clientTok, udprelay.ConnConfig{
		KeepAliveInterval: 2 * time.Second,
	})

	cert, err := quic.GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	type listenRes struct {
		sess *quic.Session
		err  error
	}
	listenCh := make(chan listenRes, 1)
	go func() {
		s, lerr := quic.ListenSinglePacketConn(ctx, daemonRelayConn, cert, quic.PacketConnListenConfig{
			KeepAlivePeriod:      2 * time.Second,
			CloseConnOnClose:     true,
			InitialBitrateCapBPS: 5_000_000,
			MaxBitrateCapBPS:     20_000_000,
		})
		listenCh <- listenRes{sess: s, err: lerr}
	}()

	clientSess, err := quic.DialPacketConn(ctx, clientRelayConn, clientRelayConn.PeerAddr(), quic.PacketConnDialConfig{
		KeepAlivePeriod:      2 * time.Second,
		CloseConnOnClose:     true,
		InitialBitrateCapBPS: 5_000_000,
		MaxBitrateCapBPS:     20_000_000,
	})
	if err != nil {
		t.Fatalf("DialPacketConn over symmetric NAT relay failed: %v", err)
	}
	defer clientSess.Close()

	lres := <-listenCh
	if lres.err != nil {
		t.Fatalf("ListenSinglePacketConn over symmetric NAT relay failed: %v", lres.err)
	}
	daemonSess := lres.sess
	defer daemonSess.Close()

	// 1. Matching TLSExporterBinding.
	cb, err := clientSess.PeerBinding()
	if err != nil {
		t.Fatal(err)
	}
	sb, err := daemonSess.PeerBinding()
	if err != nil {
		t.Fatal(err)
	}
	if cb.Kind != transport.ChannelBindingTLSExporter || cb != sb {
		t.Fatalf("TLS exporter binding mismatch: client=%+v daemon=%+v", cb, sb)
	}

	// Verify BitrateCapHint is propagated on Session.
	if clientSess.InitialBitrateCapBPS() != 5_000_000 || clientSess.MaxBitrateCapBPS() != 20_000_000 {
		t.Fatalf("unexpected client bitrate caps: init=%d max=%d", clientSess.InitialBitrateCapBPS(), clientSess.MaxBitrateCapBPS())
	}

	// 2. Bidirectional reliable MessageStream.
	cStream, err := clientSess.OpenStream(ctx, transport.StreamSpec{StreamID: "ctrl", ResourceKind: "control"})
	if err != nil {
		t.Fatal(err)
	}
	dStream, err := daemonSess.AcceptStream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := cStream.Send(ctx, []byte("ping-sym-to-sym")); err != nil {
		t.Fatal(err)
	}
	got, err := dStream.Recv(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ping-sym-to-sym" {
		t.Fatalf("daemon recv = %q, want ping-sym-to-sym", got)
	}
	if err := dStream.Send(ctx, []byte("pong-sym-to-sym")); err != nil {
		t.Fatal(err)
	}
	got, err = cStream.Recv(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "pong-sym-to-sym" {
		t.Fatalf("client recv = %q, want pong-sym-to-sym", got)
	}

	// 3. QUIC datagram (small audio MediaFrame).
	if !clientSess.Capabilities().Datagrams || !daemonSess.Capabilities().Datagrams {
		t.Fatal("expected QUIC datagrams enabled on both peers")
	}
	cMedia, err := clientSess.OpenMedia(ctx, transport.MediaSpec{Track: transport.MediaTrackAudio, Codec: "opus"})
	if err != nil {
		t.Fatal(err)
	}
	defer cMedia.Close()
	dMedia, err := daemonSess.AcceptMedia(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer dMedia.Close()

	audioPayload := []byte("opus-20ms-frame-over-udprelay-datagram")
	if err := cMedia.SendFrame(ctx, transport.MediaFrame{
		Track:   transport.MediaTrackAudio,
		FrameID: 1,
		Codec:   "opus",
		Data:    audioPayload,
	}); err != nil {
		t.Fatal(err)
	}
	recvFrame, err := dMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(recvFrame.Data, audioPayload) {
		t.Fatalf("audio datagram payload = %q, want %q", recvFrame.Data, audioPayload)
	}

	// Verify byte metering recorded forwarded traffic.
	if meteredIngress.Load() == 0 || meteredEgress.Load() == 0 {
		t.Fatalf("expected non-zero metered bytes: ingress=%d egress=%d", meteredIngress.Load(), meteredEgress.Load())
	}
}

func TestQUICOverUDPRelaySurvivesLive5GNATRebind(t *testing.T) {
	t.Parallel()

	world := nattest.NewWorld()
	defer world.Close()

	relayHost, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.11"))
	if err != nil {
		t.Fatal(err)
	}
	relayPC, err := relayHost.ListenUDP(41102)
	if err != nil {
		t.Fatal(err)
	}
	defer relayPC.Close()

	srv := udprelay.NewServer(relayPC)
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = srv.Serve()
	}()
	defer func() {
		_ = srv.Close()
		<-serveDone
	}()

	clientNAT, err := world.AddNAT(nattest.NATConfig{
		PublicIP:  netip.MustParseAddr("203.0.113.50"),
		Mapping:   nattest.MappingAPDM,
		Filtering: nattest.FilterAPDF,
	})
	if err != nil {
		t.Fatal(err)
	}
	daemonNAT, err := world.AddNAT(nattest.NATConfig{
		PublicIP:  netip.MustParseAddr("203.0.113.60"),
		Mapping:   nattest.MappingAPDM,
		Filtering: nattest.FilterAPDF,
	})
	if err != nil {
		t.Fatal(err)
	}

	clientNode, err := clientNAT.NewNode()
	if err != nil {
		t.Fatal(err)
	}
	daemonNode, err := daemonNAT.NewNode()
	if err != nil {
		t.Fatal(err)
	}
	clientRawPC, err := clientNode.ListenUDP(0)
	if err != nil {
		t.Fatal(err)
	}
	daemonRawPC, err := daemonNode.ListenUDP(0)
	if err != nil {
		t.Fatal(err)
	}

	clientTok, _ := udprelay.NewToken()
	daemonTok, _ := udprelay.NewToken()
	if err := srv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "rebind-session",
		ClientToken: clientTok,
		DaemonToken: daemonTok,
		ExpiresAt:   time.Now().Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	relayAddr := relayPC.LocalAddr().(*net.UDPAddr)
	daemonConn := udprelay.NewConn(daemonRawPC, relayAddr, daemonTok, daemonTok, udprelay.ConnConfig{
		KeepAliveInterval: 500 * time.Millisecond,
	})
	clientConn := udprelay.NewConn(clientRawPC, relayAddr, clientTok, clientTok, udprelay.ConnConfig{
		KeepAliveInterval: 500 * time.Millisecond,
	})

	cert, err := quic.GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	listenCh := make(chan *quic.Session, 1)
	go func() {
		s, lerr := quic.ListenSinglePacketConn(ctx, daemonConn, cert, quic.PacketConnListenConfig{
			KeepAlivePeriod:  1 * time.Second,
			CloseConnOnClose: true,
		})
		if lerr != nil {
			t.Errorf("ListenSinglePacketConn: %v", lerr)
			listenCh <- nil
			return
		}
		listenCh <- s
	}()

	clientSess, err := quic.DialPacketConn(ctx, clientConn, clientConn.PeerAddr(), quic.PacketConnDialConfig{
		KeepAlivePeriod:  1 * time.Second,
		CloseConnOnClose: true,
	})
	if err != nil {
		t.Fatalf("DialPacketConn: %v", err)
	}
	defer clientSess.Close()

	daemonSess := <-listenCh
	if daemonSess == nil {
		t.Fatal("daemon session failed to accept")
	}
	defer daemonSess.Close()

	cStream, err := clientSess.OpenStream(ctx, transport.StreamSpec{StreamID: "rebind-test"})
	if err != nil {
		t.Fatal(err)
	}
	dStream, err := daemonSess.AcceptStream(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Exchange message BEFORE 5G NAT rebind.
	if err := cStream.Send(ctx, []byte("before-rebind")); err != nil {
		t.Fatal(err)
	}
	if got, err := dStream.Recv(ctx); err != nil || string(got) != "before-rebind" {
		t.Fatalf("before rebind recv=%q err=%v", got, err)
	}

	// Simulate live 5G CGNAT IP + port rebind mid-session!
	if err := clientNAT.Rebind(netip.MustParseAddr("198.18.0.99")); err != nil {
		t.Fatalf("clientNAT.Rebind: %v", err)
	}

	// Send fresh traffic after rebind; relay must re-learn client's new public
	// IP/port immediately and deliver bidirectional responses with zero drop.
	if err := cStream.Send(ctx, []byte("after-rebind-client")); err != nil {
		t.Fatalf("send after rebind: %v", err)
	}
	if got, err := dStream.Recv(ctx); err != nil || string(got) != "after-rebind-client" {
		t.Fatalf("daemon recv after rebind=%q err=%v", got, err)
	}
	if err := dStream.Send(ctx, []byte("after-rebind-daemon")); err != nil {
		t.Fatalf("daemon send after rebind: %v", err)
	}
	if got, err := cStream.Recv(ctx); err != nil || string(got) != "after-rebind-daemon" {
		t.Fatalf("client recv after rebind=%q err=%v", got, err)
	}
}

func TestServerPolicingDropIsZeroQueueAndLowLatency(t *testing.T) {
	t.Parallel()

	world := nattest.NewWorld()
	defer world.Close()

	relayHost, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.20"))
	clientHost, _ := world.AddPublicHost(netip.MustParseAddr("203.0.113.21"))
	daemonHost, _ := world.AddPublicHost(netip.MustParseAddr("203.0.113.22"))

	relayPC, _ := relayHost.ListenUDP(41102)
	defer relayPC.Close()
	clientPC, _ := clientHost.ListenUDP(50001)
	defer clientPC.Close()
	daemonPC, _ := daemonHost.ListenUDP(50002)
	defer daemonPC.Close()

	// 20 Mbps token-bucket policer (2_500_000 bytes/sec, 32 KiB burst).
	const (
		rateBytesPerSec = 2_500_000.0
		burstBytes      = 32 * 1024.0
	)
	var mu sync.Mutex
	tokens := burstBytes
	lastTime := time.Now()
	var dropped atomic.Uint64
	var allowed atomic.Uint64

	policer := func(n uint64, now time.Time) bool {
		mu.Lock()
		defer mu.Unlock()
		if dt := now.Sub(lastTime).Seconds(); dt > 0 {
			tokens += dt * rateBytesPerSec
			if tokens > burstBytes {
				tokens = burstBytes
			}
			lastTime = now
		}
		if tokens < float64(n) {
			dropped.Add(1)
			return false
		}
		tokens -= float64(n)
		allowed.Add(1)
		return true
	}

	var meteredIn, meteredOut atomic.Uint64
	srv := udprelay.NewServer(relayPC)
	defer srv.Close()

	clientTok, _ := udprelay.NewToken()
	daemonTok, _ := udprelay.NewToken()
	if err := srv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "policed-session",
		ClientToken: clientTok,
		DaemonToken: daemonTok,
		ExpiresAt:   time.Now().Add(time.Minute),
		AllowPacket: policer,
		OnBytes: func(in, out uint64) {
			meteredIn.Add(in)
			meteredOut.Add(out)
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Register daemon endpoint via 20-byte header-only keepalive.
	var reg [udprelay.HeaderSize]byte
	udprelay.EncodeHeader(reg[:], daemonTok)
	srv.HandlePacket(reg[:], daemonPC.LocalAddr().(*net.UDPAddr))

	// Blast 200 packets x 1220 bytes (~244 KiB) instantaneously (~8x burst):
	// excess must be dropped immediately without sleeping (total time << 5ms).
	pkt := make([]byte, udprelay.HeaderSize+1200)
	udprelay.EncodeHeader(pkt, clientTok)
	clientAddr := clientPC.LocalAddr().(*net.UDPAddr)

	started := time.Now()
	const totalPkts = 200
	for i := 0; i < totalPkts; i++ {
		srv.HandlePacket(pkt, clientAddr)
	}
	elapsed := time.Since(started)

	if elapsed > 20*time.Millisecond {
		t.Fatalf("policing HandlePacket loop took %v (expected <5ms non-blocking drop, no sleep)", elapsed)
	}
	perPkt := elapsed / totalPkts
	if perPkt > 5*time.Millisecond {
		t.Fatalf("per-packet relay overhead = %v, want <5ms", perPkt)
	}
	if dropped.Load() == 0 {
		t.Fatalf("expected excess packets to be dropped by 20 Mbps policer, allowed=%d dropped=%d", allowed.Load(), dropped.Load())
	}
	if allowed.Load() == 0 || allowed.Load() >= totalPkts {
		t.Fatalf("unexpected allowed count %d (total=%d)", allowed.Load(), totalPkts)
	}
	wantBytes := allowed.Load() * uint64(len(pkt))
	if meteredIn.Load() != wantBytes || meteredOut.Load() != wantBytes {
		t.Fatalf("metered bytes = (%d, %d), want (%d, %d)", meteredIn.Load(), meteredOut.Load(), wantBytes, wantBytes)
	}

	// Verify daemon received exactly `allowed` packets with its own daemonTok.
	buf := make([]byte, 2048)
	received := 0
	for {
		_ = daemonPC.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
		n, _, err := daemonPC.ReadFrom(buf)
		if err != nil {
			break
		}
		if n != len(pkt) || !udprelay.IsRelayPacket(buf[:n]) {
			t.Fatalf("unexpected forwarded packet len=%d", n)
		}
		if !bytes.Equal(buf[4:udprelay.HeaderSize], daemonTok[:]) {
			t.Fatalf("forwarded packet token mismatch")
		}
		received++
	}
	if uint64(received) != allowed.Load() {
		t.Fatalf("daemon received %d packets, want %d", received, allowed.Load())
	}
}

func TestServerSecurityUnknownExpiredAndMismatchedTokens(t *testing.T) {
	t.Parallel()

	world := nattest.NewWorld()
	defer world.Close()

	relayHost, _ := world.AddPublicHost(netip.MustParseAddr("198.51.100.30"))
	peerHost, _ := world.AddPublicHost(netip.MustParseAddr("203.0.113.31"))
	spoofHost, _ := world.AddPublicHost(netip.MustParseAddr("203.0.113.99"))

	relayPC, _ := relayHost.ListenUDP(41102)
	defer relayPC.Close()
	peerPC, _ := peerHost.ListenUDP(51001)
	defer peerPC.Close()
	spoofPC, _ := spoofHost.ListenUDP(51002)
	defer spoofPC.Close()

	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	clock := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}

	srv := udprelay.NewServer(relayPC, udprelay.ServerConfig{Now: clock})
	defer srv.Close()

	tokA, _ := udprelay.NewToken()
	tokB, _ := udprelay.NewToken()
	tokUnknown, _ := udprelay.NewToken()

	// Validation errors.
	if err := srv.RegisterSession(udprelay.SessionConfig{SessionID: "", ClientToken: tokA, DaemonToken: tokB, ExpiresAt: now.Add(time.Minute)}); err == nil {
		t.Fatal("expected error for empty SessionID")
	}
	if err := srv.RegisterSession(udprelay.SessionConfig{SessionID: "bad", ClientToken: tokA, DaemonToken: tokA, ExpiresAt: now.Add(time.Minute)}); err == nil {
		t.Fatal("expected error for identical client/daemon tokens")
	}
	if err := srv.RegisterSession(udprelay.SessionConfig{SessionID: "bad", ClientToken: [16]byte{}, DaemonToken: tokB, ExpiresAt: now.Add(time.Minute)}); err == nil {
		t.Fatal("expected error for zero token")
	}
	if err := srv.RegisterSession(udprelay.SessionConfig{SessionID: "bad", ClientToken: tokA, DaemonToken: tokB}); err == nil {
		t.Fatal("expected error for zero ExpiresAt")
	}

	// Register valid session expiring in 10s.
	if err := srv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "sec-1",
		ClientToken: tokA,
		DaemonToken: tokB,
		ExpiresAt:   now.Add(10 * time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	if err := srv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "sec-1",
		ClientToken: tokUnknown,
		DaemonToken: tokB,
		ExpiresAt:   now.Add(10 * time.Second),
	}); err == nil {
		t.Fatal("expected error for duplicate SessionID")
	}

	// Unknown token -> silent drop, ZERO replies (zero amplification).
	unknownPkt := make([]byte, udprelay.HeaderSize+16)
	udprelay.EncodeHeader(unknownPkt, tokUnknown)
	srv.HandlePacket(unknownPkt, peerPC.LocalAddr().(*net.UDPAddr))

	buf := make([]byte, 256)
	_ = peerPC.SetReadDeadline(time.Now().Add(40 * time.Millisecond))
	if n, _, err := peerPC.ReadFrom(buf); err == nil {
		t.Fatalf("unknown token unexpectedly received %d-byte reply", n)
	}

	// Register both endpoints and advance clock past expiry -> packets dropped!
	var regA, regB [udprelay.HeaderSize]byte
	udprelay.EncodeHeader(regA[:], tokA)
	udprelay.EncodeHeader(regB[:], tokB)
	srv.HandlePacket(regA[:], peerPC.LocalAddr().(*net.UDPAddr))
	srv.HandlePacket(regB[:], spoofPC.LocalAddr().(*net.UDPAddr))

	clockMu.Lock()
	now = now.Add(11 * time.Second)
	clockMu.Unlock()

	expiredPkt := make([]byte, udprelay.HeaderSize+8)
	udprelay.EncodeHeader(expiredPkt, tokA)
	copy(expiredPkt[udprelay.HeaderSize:], "expired!")
	srv.HandlePacket(expiredPkt, peerPC.LocalAddr().(*net.UDPAddr))

	_ = spoofPC.SetReadDeadline(time.Now().Add(40 * time.Millisecond))
	if n, _, err := spoofPC.ReadFrom(buf); err == nil {
		t.Fatalf("expired session unexpectedly forwarded %d bytes", n)
	}

	if reaped := srv.ReapExpired(clock()); reaped != 1 {
		t.Fatalf("ReapExpired = %d, want 1", reaped)
	}
	if srv.SessionCount() != 0 {
		t.Fatalf("SessionCount after reap = %d, want 0", srv.SessionCount())
	}

	// Conn rejects mismatched expectedRecvToken and packets from non-relay source.
	connRawPC, _ := peerHost.ListenUDP(51009)
	relayAddr := relayPC.LocalAddr().(*net.UDPAddr)
	c := udprelay.NewConn(connRawPC, relayAddr, tokA, tokA, udprelay.ConnConfig{
		DisableKeepAlive:    true,
		SkipInitialRegister: true,
	})
	defer c.Close()

	// 1. Spoofed source IP/port with valid token -> ignored.
	spoofPkt := make([]byte, udprelay.HeaderSize+5)
	udprelay.EncodeHeader(spoofPkt, tokA)
	copy(spoofPkt[udprelay.HeaderSize:], "spoof")
	_, _ = spoofPC.WriteTo(spoofPkt, connRawPC.LocalAddr())

	// 2. Relay source with WRONG expectedRecvToken -> ignored.
	wrongTokPkt := make([]byte, udprelay.HeaderSize+5)
	udprelay.EncodeHeader(wrongTokPkt, tokB)
	copy(wrongTokPkt[udprelay.HeaderSize:], "wrong")
	_, _ = relayPC.WriteTo(wrongTokPkt, connRawPC.LocalAddr())

	// 3. Relay source with 20-byte empty keepalive -> ignored.
	_, _ = relayPC.WriteTo(regA[:], connRawPC.LocalAddr())

	// 4. Relay source with RIGHT token and payload -> delivered!
	goodPkt := make([]byte, udprelay.HeaderSize+4)
	udprelay.EncodeHeader(goodPkt, tokA)
	copy(goodPkt[udprelay.HeaderSize:], "good")
	_, _ = relayPC.WriteTo(goodPkt, connRawPC.LocalAddr())

	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	readBuf := make([]byte, 64)
	n, from, err := c.ReadFrom(readBuf)
	if err != nil {
		t.Fatalf("Conn.ReadFrom: %v", err)
	}
	if string(readBuf[:n]) != "good" {
		t.Fatalf("Conn.ReadFrom payload = %q, want good", readBuf[:n])
	}
	if from.String() != c.PeerAddr().String() {
		t.Fatalf("Conn.ReadFrom addr = %v, want %v", from, c.PeerAddr())
	}

	// Verify MaxSessions cap is enforced.
	cappedSrv := udprelay.NewServer(relayPC, udprelay.ServerConfig{Now: clock, MaxSessions: 1})
	defer cappedSrv.Close()
	if err := cappedSrv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "cap-1",
		ClientToken: tokA,
		DaemonToken: tokB,
		ExpiresAt:   clock().Add(time.Minute),
	}); err != nil {
		t.Fatalf("first session under MaxSessions=1 failed: %v", err)
	}
	tokC, _ := udprelay.NewToken()
	tokD, _ := udprelay.NewToken()
	if err := cappedSrv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "cap-2",
		ClientToken: tokC,
		DaemonToken: tokD,
		ExpiresAt:   clock().Add(time.Minute),
	}); err == nil {
		t.Fatal("expected error when exceeding MaxSessions=1")
	}

	// Verify Close() with KeepUnderlyingOpen returns net.ErrClosed from ReadFrom.
	keepPC, _ := peerHost.ListenUDP(51010)
	defer keepPC.Close()
	keepConn := udprelay.NewConn(keepPC, relayAddr, tokA, tokA, udprelay.ConnConfig{
		DisableKeepAlive:    true,
		SkipInitialRegister: true,
		KeepUnderlyingOpen:  true,
	})
	readErrCh := make(chan error, 1)
	go func() {
		_, _, err := keepConn.ReadFrom(make([]byte, 64))
		readErrCh <- err
	}()
	time.Sleep(15 * time.Millisecond)
	_ = keepConn.Close()
	if err := <-readErrCh; err != net.ErrClosed {
		t.Fatalf("ReadFrom after Close(KeepUnderlyingOpen=true) err = %v, want net.ErrClosed", err)
	}
}

func TestConnectedUDPConnFastPathAndTransientICMP(t *testing.T) {
	t.Parallel()

	relayPC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen relay UDP: %v", err)
	}
	relayAddr := relayPC.LocalAddr().(*net.UDPAddr)

	srv := udprelay.NewServer(relayPC, udprelay.ServerConfig{CloseConnOnClose: true})
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = srv.Serve()
	}()
	defer func() {
		_ = srv.Close()
		<-serveDone
	}()

	tokC, err := udprelay.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	tokD, err := udprelay.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.RegisterSession(udprelay.SessionConfig{
		SessionID:   "connected-udp-fastpath",
		ClientToken: tokC,
		DaemonToken: tokD,
		ExpiresAt:   time.Now().Add(time.Minute),
	}); err != nil {
		t.Fatalf("RegisterSession: %v", err)
	}

	// Open real 4-tuple connected *net.UDPConn sockets on both client and daemon.
	clientUDP, err := net.DialUDP("udp4", nil, relayAddr)
	if err != nil {
		t.Fatalf("DialUDP client: %v", err)
	}
	daemonUDP, err := net.DialUDP("udp4", nil, relayAddr)
	if err != nil {
		_ = clientUDP.Close()
		t.Fatalf("DialUDP daemon: %v", err)
	}

	clientConn := udprelay.NewConn(clientUDP, relayAddr, tokC, tokC, udprelay.ConnConfig{
		KeepAliveInterval: 50 * time.Millisecond,
	})
	defer clientConn.Close()
	daemonConn := udprelay.NewConn(daemonUDP, relayAddr, tokD, tokD, udprelay.ConnConfig{
		KeepAliveInterval: 50 * time.Millisecond,
	})
	defer daemonConn.Close()

	// Exercise full QUIC handshake + stream over connected UDPConn udprelay.Conn.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cert, err := quic.GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}
	serverDone := make(chan error, 1)
	go func() {
		sess, err := quic.ListenSinglePacketConn(ctx, daemonConn, cert, quic.PacketConnListenConfig{
			CloseConnOnClose: true,
		})
		if err != nil {
			serverDone <- err
			return
		}
		defer sess.Close()
		stream, err := sess.AcceptStream(ctx)
		if err != nil {
			serverDone <- err
			return
		}
		msg, err := stream.Recv(ctx)
		if err != nil {
			serverDone <- err
			return
		}
		if err := stream.Send(ctx, append([]byte("echo:"), msg...)); err != nil {
			serverDone <- err
			return
		}
		_ = stream.CloseWrite()
		<-sess.Done()
		serverDone <- nil
	}()

	clientSess, err := quic.DialPacketConn(ctx, clientConn, clientConn.PeerAddr(), quic.PacketConnDialConfig{
		CloseConnOnClose: true,
	})
	if err != nil {
		t.Fatalf("DialPacketConn over connected UDPConn: %v", err)
	}
	stream, err := clientSess.OpenStream(ctx, transport.StreamSpec{StreamID: "s1", ResourceKind: "control"})
	if err != nil {
		_ = clientSess.Close()
		t.Fatalf("OpenStream: %v", err)
	}
	if err := stream.Send(ctx, []byte("fastpath")); err != nil {
		_ = clientSess.Close()
		t.Fatalf("Send: %v", err)
	}
	got, err := stream.Recv(ctx)
	if err != nil {
		_ = clientSess.Close()
		t.Fatalf("Recv: %v", err)
	}
	if string(got) != "echo:fastpath" {
		_ = clientSess.Close()
		t.Fatalf("got %q, want echo:fastpath", got)
	}
	_ = clientSess.Close()
	if err := <-serverDone; err != nil {
		t.Fatalf("server error: %v", err)
	}

	// Verify transient ICMP ECONNREFUSED on a connected *net.UDPConn pointing
	// at a closed loopback port does not abort ReadFrom; it keeps waiting until
	// deadline instead of returning ECONNREFUSED immediately.
	probePC, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := probePC.LocalAddr().(*net.UDPAddr)
	_ = probePC.Close()

	icmpUDP, err := net.DialUDP("udp4", nil, closedAddr)
	if err != nil {
		t.Fatalf("DialUDP closed port: %v", err)
	}
	icmpConn := udprelay.NewConn(icmpUDP, closedAddr, tokC, tokC, udprelay.ConnConfig{
		DisableKeepAlive:    true,
		SkipInitialRegister: true,
	})
	defer icmpConn.Close()

	_, _ = icmpConn.WriteTo([]byte("trigger-icmp"), icmpConn.PeerAddr())
	_ = icmpConn.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	_, _, readErr := icmpConn.ReadFrom(make([]byte, 64))
	var netErr net.Error
	if !errors.As(readErr, &netErr) || !netErr.Timeout() {
		t.Fatalf("expected deadline timeout (transient ICMP ignored), got %v", readErr)
	}
}
