package quic

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/transport"
	"github.com/anytty/anytty/shared/transport/contracttest"
)

type quicFactory struct{}

func (quicFactory) NewPair(ctx context.Context) (transport.Session, transport.Session, func(), error) {
	cert, err := GenerateSelfSignedCert()
	if err != nil {
		return nil, nil, nil, err
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, nil, nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	serverTLS := &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{ALPN},
		MinVersion:   tls.VersionTLS13,
	}
	clientTLS := &tls.Config{
		RootCAs:    pool,
		ServerName: "localhost",
		NextProtos: []string{ALPN},
		MinVersion: tls.VersionTLS13,
	}

	listener, err := Listen("127.0.0.1:0", serverTLS, nil)
	if err != nil {
		return nil, nil, nil, err
	}

	type acceptRes struct {
		sess transport.Session
		err  error
	}
	acceptCh := make(chan acceptRes, 1)
	go func() {
		sess, acceptErr := listener.AcceptSession(ctx)
		acceptCh <- acceptRes{sess: sess, err: acceptErr}
	}()

	clientSess, err := DialContext(ctx, listener.Addr(), clientTLS, nil)
	if err != nil {
		_ = listener.Close()
		return nil, nil, nil, err
	}
	accepted := <-acceptCh
	if accepted.err != nil {
		_ = clientSess.Close()
		_ = listener.Close()
		return nil, nil, nil, accepted.err
	}
	// Keep the contract boundary test fast under -race on macOS loopback while
	// still testing multi-hundred-KiB framed writes and oversize rejection.
	clientSess.SetMaxFrameBytes(256 * 1024)
	if serverSess, ok := accepted.sess.(*Session); ok {
		serverSess.SetMaxFrameBytes(256 * 1024)
	}

	cleanup := func() {
		_ = clientSess.Close()
		_ = accepted.sess.Close()
		_ = listener.Close()
	}
	return clientSess, accepted.sess, cleanup, nil
}

func TestQUICContractSuite(t *testing.T) {
	contracttest.Run(t, quicFactory{})
}

func TestQUICPinnedDialAndControlIsolationUnderMediaBurst(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	listener, err := ListenEphemeral("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("ListenEphemeral: %v", err)
	}
	defer func() { _ = listener.Close() }()

	acceptCh := make(chan transport.Session, 1)
	go func() {
		s, err := listener.AcceptSession(ctx)
		if err == nil {
			acceptCh <- s
		}
	}()

	client, err := DialPinnedContext(ctx, listener.Addr(), listener.CertFingerprintHex(), nil)
	if err != nil {
		t.Fatalf("DialPinnedContext: %v", err)
	}
	defer func() { _ = client.Close() }()
	server := <-acceptCh
	defer func() { _ = server.Close() }()

	// Open a control stream + a media session concurrently.
	ctrlClient, err := client.OpenStream(ctx, transport.StreamSpec{StreamID: "ctrl", ResourceKind: "control"})
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	ctrlServer, err := server.AcceptStream(ctx)
	if err != nil {
		t.Fatalf("AcceptStream: %v", err)
	}

	mediaClient, err := client.OpenMedia(ctx, transport.MediaSpec{Track: transport.MediaTrackVideo, Codec: "h265"})
	if err != nil {
		t.Fatalf("OpenMedia: %v", err)
	}
	mediaServer, err := server.AcceptMedia(ctx)
	if err != nil {
		t.Fatalf("AcceptMedia: %v", err)
	}

	// Send a bounded burst of H.265 frames while measuring control RTT.
	sentCountCh := make(chan int, 1)
	go func() {
		payload := bytes.Repeat([]byte{0x5a}, 32*1024)
		sent := 0
		for i := uint64(1); i <= 4; i++ {
			if err := mediaServer.SendFrame(ctx, transport.MediaFrame{
				Track:      transport.MediaTrackVideo,
				FrameID:    i,
				Codec:      "h265",
				IsKeyframe: i == 1,
				Timestamp:  time.Now(),
				Data:       payload,
			}); err == nil {
				sent++
			}
		}
		sentCountCh <- sent
	}()

	start := time.Now()
	if err := ctrlClient.Send(ctx, []byte("ping")); err != nil {
		t.Fatalf("ctrl Send: %v", err)
	}
	got, err := ctrlServer.Recv(ctx)
	if err != nil || string(got) != "ping" {
		t.Fatalf("ctrl Recv: %q err=%v", got, err)
	}
	if err := ctrlServer.Send(ctx, []byte("pong")); err != nil {
		t.Fatalf("ctrl reply Send: %v", err)
	}
	reply, err := ctrlClient.Recv(ctx)
	if err != nil || string(reply) != "pong" {
		t.Fatalf("ctrl reply Recv: %q err=%v", reply, err)
	}
	rtt := time.Since(start)
	if rtt > 500*time.Millisecond {
		t.Fatalf("control RTT under media burst = %v, want < 500ms", rtt)
	}

	sentCount := <-sentCountCh
	if sentCount == 0 {
		t.Fatal("expected at least one media frame to be sent")
	}
	// Receive at least the keyframe (async P-frames may fast-forward drop under
	// tight 150ms deadlines on slow loopback) and verify QueueBytes drains to 0.
	frame, err := mediaClient.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("media RecvFrame: %v", err)
	}
	if len(frame.Data) != 32*1024 {
		t.Fatalf("media frame size = %d, want 32768", len(frame.Data))
	}
	// Drain any remaining delivered frames asynchronously so acks complete.
	drainDone := make(chan struct{})
	go func() {
		defer close(drainDone)
		drainCtx, drainCancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer drainCancel()
		for {
			if _, err := mediaClient.RecvFrame(drainCtx); err != nil {
				return
			}
		}
	}()
	<-drainDone
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if mediaServer.Stats().QueueBytes == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if q := mediaServer.Stats().QueueBytes; q != 0 {
		t.Fatalf("mediaServer QueueBytes after ack = %d, want 0", q)
	}
}

func TestQUICVideoIntraGOPOrderingAndStaleGOPDrop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	listener, err := ListenEphemeral("127.0.0.1:0", nil)
	if err != nil {
		t.Fatalf("ListenEphemeral: %v", err)
	}
	defer func() { _ = listener.Close() }()

	acceptCh := make(chan transport.Session, 1)
	go func() {
		if s, err := listener.AcceptSession(ctx); err == nil {
			acceptCh <- s
		}
	}()

	client, err := DialPinnedContext(ctx, listener.Addr(), listener.CertFingerprintHex(), nil)
	if err != nil {
		t.Fatalf("DialPinnedContext: %v", err)
	}
	defer func() { _ = client.Close() }()
	server := <-acceptCh
	defer func() { _ = server.Close() }()

	mediaClient, err := client.OpenMedia(ctx, transport.MediaSpec{Track: transport.MediaTrackVideo, Codec: "h265"})
	if err != nil {
		t.Fatalf("OpenMedia: %v", err)
	}
	mediaServer, err := server.AcceptMedia(ctx)
	if err != nil {
		t.Fatalf("AcceptMedia: %v", err)
	}

	// Send an IDR followed by alternating large (128 KiB) and tiny (512 B)
	// P-frames within the same GOP. With one ordered uni-stream per GOP,
	// FrameIDs MUST arrive in exact strictly-increasing order (no tiny P-frame
	// overtaking a preceding large P-frame).
	sizes := []int{96 * 1024, 128 * 1024, 512, 128 * 1024, 512, 64 * 1024, 256, 32 * 1024}
	for i, sz := range sizes {
		id := uint64(i + 1)
		if err := mediaServer.SendFrame(ctx, transport.MediaFrame{
			Track:      transport.MediaTrackVideo,
			FrameID:    id,
			Codec:      "h265",
			IsKeyframe: i == 0,
			Timestamp:  time.Now(),
			Data:       bytes.Repeat([]byte{byte(id)}, sz),
		}); err != nil {
			t.Fatalf("SendFrame(%d): %v", id, err)
		}
	}

	for i, sz := range sizes {
		wantID := uint64(i + 1)
		got, err := mediaClient.RecvFrame(ctx)
		if err != nil {
			t.Fatalf("RecvFrame(%d): %v", wantID, err)
		}
		if got.FrameID != wantID {
			t.Fatalf("intra-GOP order violation: got FrameID=%d, want %d", got.FrameID, wantID)
		}
		if len(got.Data) != sz {
			t.Fatalf("frame %d size = %d, want %d", wantID, len(got.Data), sz)
		}
	}

	// Start a second GOP with keyframe FrameID=100; verify receiver delivers it
	// cleanly and drops any synthetic stale P-frame with FrameID < 100.
	if err := mediaServer.SendFrame(ctx, transport.MediaFrame{
		Track:      transport.MediaTrackVideo,
		FrameID:    100,
		Codec:      "h265",
		IsKeyframe: true,
		Timestamp:  time.Now(),
		Data:       bytes.Repeat([]byte{0xee}, 4096),
	}); err != nil {
		t.Fatalf("SendFrame(100): %v", err)
	}
	gotIDR, err := mediaClient.RecvFrame(ctx)
	if err != nil {
		t.Fatalf("RecvFrame(100): %v", err)
	}
	if gotIDR.FrameID != 100 || !gotIDR.IsKeyframe {
		t.Fatalf("got frame id=%d keyframe=%v, want id=100 keyframe=true", gotIDR.FrameID, gotIDR.IsKeyframe)
	}
	if qm, ok := mediaClient.(*MediaSession); ok {
		qm.deliverFrame(transport.MediaFrame{
			Track:      transport.MediaTrackVideo,
			FrameID:    99,
			Codec:      "h265",
			IsKeyframe: false,
			Data:       []byte{0x01, 0x02},
		})
		if err := mediaServer.SendFrame(ctx, transport.MediaFrame{
			Track:      transport.MediaTrackVideo,
			FrameID:    101,
			Codec:      "h265",
			IsKeyframe: false,
			Timestamp:  time.Now(),
			Data:       []byte{0xaa, 0xbb},
		}); err != nil {
			t.Fatalf("SendFrame(101): %v", err)
		}
		next, err := mediaClient.RecvFrame(ctx)
		if err != nil {
			t.Fatalf("RecvFrame(101): %v", err)
		}
		if next.FrameID != 101 {
			t.Fatalf("stale P-frame leaked through: got FrameID=%d, want 101", next.FrameID)
		}
	}
}
