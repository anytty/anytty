package quic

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
)

func TestDialAndListenSinglePacketConnOverNattest(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	serverHost, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.10"))
	if err != nil {
		t.Fatalf("AddPublicHost server: %v", err)
	}
	clientHost, err := world.AddPublicHost(netip.MustParseAddr("203.0.113.20"))
	if err != nil {
		t.Fatalf("AddPublicHost client: %v", err)
	}
	probeHost, err := world.AddPublicHost(netip.MustParseAddr("192.0.2.30"))
	if err != nil {
		t.Fatalf("AddPublicHost probe: %v", err)
	}

	serverPC, err := serverHost.ListenUDP(44001)
	if err != nil {
		t.Fatalf("server ListenUDP: %v", err)
	}
	clientPC, err := clientHost.ListenUDP(44002)
	if err != nil {
		t.Fatalf("client ListenUDP: %v", err)
	}
	probePC, err := probeHost.ListenUDP(44003)
	if err != nil {
		t.Fatalf("probe ListenUDP: %v", err)
	}
	defer probePC.Close()

	cert, err := GenerateSelfSignedCert()
	if err != nil {
		t.Fatalf("GenerateSelfSignedCert: %v", err)
	}

	serverNonQUICGot := make(chan []byte, 4)
	clientNonQUICGot := make(chan []byte, 4)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	type listenRes struct {
		sess *Session
		err  error
	}
	listenCh := make(chan listenRes, 1)
	go func() {
		sess, lerr := ListenSinglePacketConn(ctx, serverPC, cert, PacketConnListenConfig{
			KeepAlivePeriod:  2 * time.Second,
			CloseConnOnClose: true,
			OnNonQUICPacket: func(payload []byte, from net.Addr, reply func([]byte, net.Addr) error) {
				serverNonQUICGot <- append([]byte(nil), payload...)
				if bytes.HasPrefix(payload, []byte("/PP")) {
					resp := append([]byte("/PA"), payload[3:]...)
					_ = reply(resp, from)
				}
			},
		})
		listenCh <- listenRes{sess: sess, err: lerr}
	}()

	// Send an early non-QUIC '/' packet to the server before/during handshake
	// to verify OnNonQUICPacket starts before tr.Listen and replies via tr.WriteTo.
	earlyProbe := []byte("/PP-early-probe-0123456789")
	if _, err := probePC.WriteTo(earlyProbe, serverPC.LocalAddr()); err != nil {
		t.Fatalf("probe WriteTo server: %v", err)
	}

	clientSess, err := DialPacketConn(ctx, clientPC, serverPC.LocalAddr().(*net.UDPAddr), PacketConnDialConfig{
		KeepAlivePeriod:  2 * time.Second,
		CloseConnOnClose: true,
		OnNonQUICPacket: func(payload []byte, from net.Addr, reply func([]byte, net.Addr) error) {
			clientNonQUICGot <- append([]byte(nil), payload...)
			if bytes.HasPrefix(payload, []byte("/PP")) {
				resp := append([]byte("/PA"), payload[3:]...)
				_ = reply(resp, from)
			}
		},
	})
	if err != nil {
		t.Fatalf("DialPacketConn: %v", err)
	}
	defer clientSess.Close()

	lres := <-listenCh
	if lres.err != nil {
		t.Fatalf("ListenSinglePacketConn: %v", lres.err)
	}
	serverSess := lres.sess
	defer serverSess.Close()

	// 1. Verify matching TLS exporter channel bindings (ChannelBindingTLSExporter).
	cb, err := clientSess.PeerBinding()
	if err != nil {
		t.Fatalf("client PeerBinding: %v", err)
	}
	sb, err := serverSess.PeerBinding()
	if err != nil {
		t.Fatalf("server PeerBinding: %v", err)
	}
	if cb.Kind != transport.ChannelBindingTLSExporter || sb.Kind != transport.ChannelBindingTLSExporter {
		t.Fatalf("unexpected binding kinds: client=%v server=%v", cb.Kind, sb.Kind)
	}
	if cb.Hash != sb.Hash || cb.Hash == ([32]byte{}) {
		t.Fatalf("channel binding mismatch or zero: client=%x server=%x", cb.Hash, sb.Hash)
	}

	// 2. Verify bidirectional reliable MessageStream traffic.
	cStream, err := clientSess.OpenStream(ctx, transport.StreamSpec{StreamID: "ctrl-1", ResourceKind: "control"})
	if err != nil {
		t.Fatalf("client OpenStream: %v", err)
	}
	sStream, err := serverSess.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("server AcceptStream: %v", err)
	}
	if err := cStream.Send(ctx, []byte("hello-over-punched-quic")); err != nil {
		t.Fatalf("client stream Send: %v", err)
	}
	gotMsg, err := sStream.Recv(ctx)
	if err != nil {
		t.Fatalf("server stream Recv: %v", err)
	}
	if string(gotMsg) != "hello-over-punched-quic" {
		t.Fatalf("server stream Recv = %q, want hello-over-punched-quic", gotMsg)
	}
	if err := sStream.Send(ctx, []byte("ack-from-daemon")); err != nil {
		t.Fatalf("server stream Send: %v", err)
	}
	gotReply, err := cStream.Recv(ctx)
	if err != nil {
		t.Fatalf("client stream Recv: %v", err)
	}
	if string(gotReply) != "ack-from-daemon" {
		t.Fatalf("client stream Recv = %q, want ack-from-daemon", gotReply)
	}

	// 3. Verify QUIC datagrams (small audio MediaFrames travel via QUIC DATAGRAM).
	if !clientSess.Capabilities().Datagrams || !serverSess.Capabilities().Datagrams {
		t.Fatalf("expected datagrams enabled on both sides")
	}
	cMedia, err := clientSess.OpenMedia(ctx, transport.MediaSpec{Track: transport.MediaTrackAudio, Codec: "opus"})
	if err != nil {
		t.Fatalf("client OpenMedia: %v", err)
	}
	sMedia, err := serverSess.AcceptMedia(ctx)
	if err != nil {
		t.Fatalf("server AcceptMedia: %v", err)
	}
	audioPayload := []byte("opus-datagram-frame-payload")
	if err := cMedia.SendFrame(ctx, transport.MediaFrame{
		Track:   transport.MediaTrackAudio,
		Codec:   "opus",
		FrameID: 42,
		Data:    audioPayload,
	}); err != nil {
		t.Fatalf("SendFrame audio: %v", err)
	}
	gotFrame, err := sMedia.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame audio: %v", err)
	}
	if gotFrame.Track != transport.MediaTrackAudio || gotFrame.FrameID != 42 || !bytes.Equal(gotFrame.Data, audioPayload) {
		t.Fatalf("unexpected audio datagram frame: %+v", gotFrame)
	}

	// 4. Verify OnNonQUICPacket delivers '/' control packets and replies via
	// tr.WriteTo while QUIC is actively running (on BOTH server and client).
	liveProbeServer := []byte("/PP-live-server-9999")
	if _, err := probePC.WriteTo(liveProbeServer, serverPC.LocalAddr()); err != nil {
		t.Fatalf("probe WriteTo live server: %v", err)
	}
	if err := probePC.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	var gotServerReply bool
	buf := make([]byte, 2048)
	for i := 0; i < 4 && !gotServerReply; i++ {
		n, from, err := probePC.ReadFrom(buf)
		if err != nil {
			t.Fatalf("probe ReadFrom server reply: %v", err)
		}
		if from.String() == serverPC.LocalAddr().String() && string(buf[:n]) == "/PA-live-server-9999" {
			gotServerReply = true
		}
	}
	if !gotServerReply {
		t.Fatalf("did not receive /PA reply from server tr.WriteTo")
	}

	liveProbeClient := []byte("/PP-live-client-7777")
	if _, err := probePC.WriteTo(liveProbeClient, clientPC.LocalAddr()); err != nil {
		t.Fatalf("probe WriteTo live client: %v", err)
	}
	if err := probePC.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	n, from, err := probePC.ReadFrom(buf)
	if err != nil {
		t.Fatalf("probe ReadFrom client reply: %v", err)
	}
	if from.String() != clientPC.LocalAddr().String() || string(buf[:n]) != "/PA-live-client-7777" {
		t.Fatalf("client non-QUIC reply = %q from %v, want /PA-live-client-7777", string(buf[:n]), from)
	}

	select {
	case p := <-clientNonQUICGot:
		if string(p) != string(liveProbeClient) {
			t.Fatalf("client OnNonQUICPacket = %q, want %q", p, liveProbeClient)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for client OnNonQUICPacket callback")
	}

	// 5. Verify CloseConnOnClose closes underlying PacketConns cleanly.
	_ = clientSess.Close()
	_ = serverSess.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, cErr := clientPC.WriteTo([]byte("x"), serverPC.LocalAddr())
		_, sErr := serverPC.WriteTo([]byte("x"), clientPC.LocalAddr())
		if errors.Is(cErr, net.ErrClosed) && errors.Is(sErr, net.ErrClosed) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := clientPC.WriteTo([]byte("x"), serverPC.LocalAddr()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected clientPC closed when CloseConnOnClose=true, got err=%v", err)
	}
	if _, err := serverPC.WriteTo([]byte("x"), clientPC.LocalAddr()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected serverPC closed when CloseConnOnClose=true, got err=%v", err)
	}
}

func TestDialAndListenSinglePacketConnPreservesRealUDPConnAndRespectsCloseConnFlag(t *testing.T) {
	// Verify real *net.UDPConn works directly (preserving OOBCapablePacketConn)
	// and CloseConnOnClose=false leaves sockets open after session shutdown.
	serverUDP, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP server: %v", err)
	}
	defer serverUDP.Close()

	clientUDP, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP client: %v", err)
	}
	defer clientUDP.Close()

	cert, err := GenerateSelfSignedCert()
	if err != nil {
		t.Fatalf("GenerateSelfSignedCert: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	var serverSess *Session
	var listenErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		serverSess, listenErr = ListenSinglePacketConn(ctx, serverUDP, cert, PacketConnListenConfig{
			CloseConnOnClose: false,
		})
	}()

	clientSess, err := DialPacketConn(ctx, clientUDP, serverUDP.LocalAddr().(*net.UDPAddr), PacketConnDialConfig{
		CloseConnOnClose: false,
	})
	if err != nil {
		t.Fatalf("DialPacketConn: %v", err)
	}
	wg.Wait()
	if listenErr != nil {
		t.Fatalf("ListenSinglePacketConn: %v", listenErr)
	}

	cb, err := clientSess.PeerBinding()
	if err != nil {
		t.Fatalf("client PeerBinding: %v", err)
	}
	sb, err := serverSess.PeerBinding()
	if err != nil {
		t.Fatalf("server PeerBinding: %v", err)
	}
	if cb != sb {
		t.Fatalf("bindings mismatch: %+v != %+v", cb, sb)
	}

	_ = clientSess.Close()
	_ = serverSess.Close()
	<-clientSess.Done()
	<-serverSess.Done()

	// Give async onClose a moment to complete tr.Close(), then confirm UDP
	// sockets remain usable because CloseConnOnClose=false (draining any
	// trailing QUIC CONNECTION_CLOSE datagram left in the OS recv buffer).
	time.Sleep(50 * time.Millisecond)
	if _, err := clientUDP.WriteTo([]byte("/ping"), serverUDP.LocalAddr()); err != nil {
		t.Fatalf("expected clientUDP open when CloseConnOnClose=false: %v", err)
	}
	_ = serverUDP.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 2048)
	var gotPing bool
	for i := 0; i < 8; i++ {
		n, _, err := serverUDP.ReadFrom(buf)
		if err != nil {
			t.Fatalf("expected serverUDP open and readable when CloseConnOnClose=false: %v", err)
		}
		if string(buf[:n]) == "/ping" {
			gotPing = true
			break
		}
	}
	if !gotPing {
		t.Fatal("did not receive /ping on serverUDP after CloseConnOnClose=false")
	}
}

func TestDialAndListenSinglePacketConnNoGoroutineLeakOnCloseAndCancel(t *testing.T) {
	// Warm up runtime and record baseline goroutines.
	world := nattest.NewWorld()
	defer world.Close()

	h1, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.51"))
	if err != nil {
		t.Fatal(err)
	}
	h2, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.52"))
	if err != nil {
		t.Fatal(err)
	}
	cert, err := GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}

	runOnce := func() {
		pc1, err := h1.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}
		pc2, err := h2.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		doneCh := make(chan *Session, 1)
		go func() {
			s, err := ListenSinglePacketConn(ctx, pc1, cert, PacketConnListenConfig{
				CloseConnOnClose: true,
				OnNonQUICPacket:  func([]byte, net.Addr, func([]byte, net.Addr) error) {},
			})
			if err == nil {
				doneCh <- s
			}
		}()

		cs, err := DialPacketConn(ctx, pc2, pc1.LocalAddr().(*net.UDPAddr), PacketConnDialConfig{
			CloseConnOnClose: true,
			OnNonQUICPacket:  func([]byte, net.Addr, func([]byte, net.Addr) error) {},
		})
		if err != nil {
			t.Fatalf("DialPacketConn: %v", err)
		}
		ss := <-doneCh
		_ = cs.Close()
		_ = ss.Close()
		<-cs.Done()
		<-ss.Done()
	}

	// Warm-up run so package-level/quic-go pool goroutines are stabilized.
	runOnce()
	time.Sleep(100 * time.Millisecond)
	runtime.GC()
	baseline := runtime.NumGoroutine()

	for i := 0; i < 4; i++ {
		runOnce()
	}

	// Also verify canceled dial/listen clean up without leaking goroutines.
	for i := 0; i < 3; i++ {
		pc, err := h1.ListenUDP(0)
		if err != nil {
			t.Fatal(err)
		}
		cctx, ccancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		_, _ = ListenSinglePacketConn(cctx, pc, cert, PacketConnListenConfig{
			CloseConnOnClose: true,
			OnNonQUICPacket:  func([]byte, net.Addr, func([]byte, net.Addr) error) {},
		})
		ccancel()
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		if runtime.NumGoroutine() <= baseline+2 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("goroutine leak detected: baseline=%d current=%d", baseline, runtime.NumGoroutine())
}

func TestPacketConnRelayPolicyHint(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	h1, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.61"))
	if err != nil {
		t.Fatal(err)
	}
	h2, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.62"))
	if err != nil {
		t.Fatal(err)
	}
	cert, err := GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name           string
		listenCfg      PacketConnListenConfig
		wantRestricted bool
		wantDesktop    bool
		wantFile       bool
	}{
		{
			name:           "default_unrestricted",
			listenCfg:      PacketConnListenConfig{CloseConnOnClose: true},
			wantRestricted: false,
			wantDesktop:    true,
			wantFile:       true,
		},
		{
			name: "free_official_relay",
			listenCfg: PacketConnListenConfig{
				CloseConnOnClose:  true,
				RelayRestricted:   true,
				AllowDesktop:      false,
				AllowFileTransfer: false,
			},
			wantRestricted: true,
			wantDesktop:    false,
			wantFile:       false,
		},
		{
			name: "pro_official_relay",
			listenCfg: PacketConnListenConfig{
				CloseConnOnClose:  true,
				RelayRestricted:   true,
				AllowDesktop:      true,
				AllowFileTransfer: true,
			},
			wantRestricted: true,
			wantDesktop:    true,
			wantFile:       true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pc1, err := h1.ListenUDP(0)
			if err != nil {
				t.Fatal(err)
			}
			pc2, err := h2.ListenUDP(0)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			serverCh := make(chan *Session, 1)
			go func() {
				s, err := ListenSinglePacketConn(ctx, pc1, cert, tc.listenCfg)
				if err == nil {
					serverCh <- s
				}
			}()

			cs, err := DialPacketConn(ctx, pc2, pc1.LocalAddr().(*net.UDPAddr), PacketConnDialConfig{CloseConnOnClose: true})
			if err != nil {
				t.Fatalf("DialPacketConn: %v", err)
			}
			defer cs.Close()
			ss := <-serverCh
			defer ss.Close()

			var hint transport.RelayPolicyHint = ss
			if hint.RelayRestricted() != tc.wantRestricted || hint.AllowDesktop() != tc.wantDesktop || hint.AllowFileTransfer() != tc.wantFile {
				t.Fatalf("got (restricted=%v, desktop=%v, file=%v), want (%v, %v, %v)",
					hint.RelayRestricted(), hint.AllowDesktop(), hint.AllowFileTransfer(),
					tc.wantRestricted, tc.wantDesktop, tc.wantFile)
			}
			if cs.RelayRestricted() || !cs.AllowDesktop() || !cs.AllowFileTransfer() {
				t.Fatalf("client default policy should be unrestricted, got (%v, %v, %v)",
					cs.RelayRestricted(), cs.AllowDesktop(), cs.AllowFileTransfer())
			}
		})
	}
}

func TestDialAndListenSinglePacketConnOverIPv6(t *testing.T) {
	serverUDP, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback, Port: 0})
	if err != nil {
		t.Skipf("IPv6 loopback unavailable in test environment: %v", err)
	}
	defer serverUDP.Close()

	clientUDP, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback, Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP client udp6: %v", err)
	}
	defer clientUDP.Close()

	cert, err := GenerateSelfSignedCert()
	if err != nil {
		t.Fatalf("GenerateSelfSignedCert: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	var serverSess *Session
	var listenErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		serverSess, listenErr = ListenSinglePacketConn(ctx, serverUDP, cert, PacketConnListenConfig{
			CloseConnOnClose: true,
		})
	}()

	clientSess, err := DialPacketConn(ctx, clientUDP, serverUDP.LocalAddr().(*net.UDPAddr), PacketConnDialConfig{
		CloseConnOnClose: true,
	})
	if err != nil {
		t.Fatalf("DialPacketConn over IPv6: %v", err)
	}
	defer clientSess.Close()
	wg.Wait()
	if listenErr != nil {
		t.Fatalf("ListenSinglePacketConn over IPv6: %v", listenErr)
	}
	defer serverSess.Close()

	cb, err := clientSess.PeerBinding()
	if err != nil {
		t.Fatalf("client PeerBinding: %v", err)
	}
	sb, err := serverSess.PeerBinding()
	if err != nil {
		t.Fatalf("server PeerBinding: %v", err)
	}
	if cb != sb {
		t.Fatalf("IPv6 TLS exporter bindings mismatch: %+v != %+v", cb, sb)
	}
}
