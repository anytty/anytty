package selfrelay

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/udprelay"
)

func TestServerRequiresSecretUnlessInsecureDev(t *testing.T) {
	for _, badSecret := range []string{"", "   ", "\t\n "} {
		if _, err := Start(ServerConfig{
			ListenAddr:       "127.0.0.1:0",
			SignalListenAddr: "127.0.0.1:0",
			Secret:           badSecret,
		}); err == nil {
			t.Fatalf("expected Start to refuse secret %q when AllowInsecureDev is false", badSecret)
		}
	}

	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		AllowInsecureDev: true,
	})
	if err != nil {
		t.Fatalf("Start with AllowInsecureDev: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()
}

func TestSelfRelayAuthRejectsUnauthorizedWith401(t *testing.T) {
	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		PublicIP:         "127.0.0.1",
		Secret:           "super-secret-token-123",
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()

	ctx := context.Background()

	// Missing secret -> 401.
	noAuthClient, err := NewClient(ClientConfig{SignalURL: srv.SignalURL()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = noAuthClient.ListDevices(ctx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing secret error = %v, want HTTP 401", err)
	}

	// Wrong secret -> 401 on register, list, create session, and poll.
	badClient, err := NewClient(ClientConfig{
		SignalURL: srv.SignalURL(),
		Secret:    "wrong-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := badClient.RegisterDevice(ctx, RegisterDeviceRequest{DeviceID: "dev-1"}); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("RegisterDevice wrong secret = %v, want HTTP 401", err)
	}
	if _, err := badClient.ListDevices(ctx); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("ListDevices wrong secret = %v, want HTTP 401", err)
	}
	if _, err := badClient.CreateSession(ctx, CreateSessionRequest{DeviceID: "dev-1"}); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("CreateSession wrong secret = %v, want HTTP 401", err)
	}
	if _, err := badClient.PollSessions(ctx, "dev-1", 0); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("PollSessions wrong secret = %v, want HTTP 401", err)
	}
}

func TestSelfRelaySTUNBindingResponder(t *testing.T) {
	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		PublicIP:         "127.0.0.1",
		Secret:           "stun-secret",
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()

	udpAddr, err := net.ResolveUDPAddr("udp", srv.UDPAddr())
	if err != nil {
		t.Fatal(err)
	}
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	req, txID, err := netpath.BuildSTUNBindingRequest()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pc.WriteTo(req, udpAddr); err != nil {
		t.Fatal(err)
	}
	_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatalf("STUN read: %v", err)
	}
	respTxID, mapped, ok := netpath.ParseSTUNBindingSuccess(buf[:n])
	if !ok || respTxID != txID {
		t.Fatalf("invalid STUN response: ok=%v txID match=%v", ok, respTxID == txID)
	}
	wantPort := uint16(pc.LocalAddr().(*net.UDPAddr).Port)
	if !mapped.Addr().IsLoopback() || mapped.Port() != wantPort {
		t.Fatalf("STUN mapped = %v, want 127.0.0.1:%d", mapped, wantPort)
	}
}

func TestSelfRelayEndToEndQUICHandshakeBidirectionalStreamAndUnrestricted(t *testing.T) {
	const secret = "e2e-self-hosted-relay-secret"
	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		PublicIP:         "127.0.0.1",
		Secret:           secret,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	daemonClient, err := NewClient(ClientConfig{SignalURL: srv.SignalURL(), Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	userClient, err := NewClient(ClientConfig{SignalURL: srv.SignalURL(), Secret: secret})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Daemon registers on the single self-hosted relay.
	regInfo, err := daemonClient.RegisterDevice(ctx, RegisterDeviceRequest{
		DeviceID:   "daemon-home-1",
		Name:       "Home Workstation",
		Candidates: []string{"192.168.1.50:41102"},
	})
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	if regInfo.DeviceID != "daemon-home-1" || regInfo.Name != "Home Workstation" {
		t.Fatalf("unexpected registered device: %+v", regInfo)
	}

	// 2. Client lists online devices.
	listed, err := userClient.ListDevices(ctx)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(listed.Devices) != 1 || listed.Devices[0].DeviceID != "daemon-home-1" {
		t.Fatalf("ListDevices = %+v, want [daemon-home-1]", listed.Devices)
	}
	if listed.RelayEndpoint != srv.RelayEndpoint() {
		t.Fatalf("RelayEndpoint = %q, want %q", listed.RelayEndpoint, srv.RelayEndpoint())
	}

	// 3. Daemon starts long-polling BEFORE client creates the session so we
	// verify real long-poll wakeup delivery.
	polledCh := make(chan []PendingSession, 1)
	pollErrCh := make(chan error, 1)
	go func() {
		sessions, pollErr := daemonClient.PollSessions(ctx, "daemon-home-1", 5*time.Second)
		if pollErr != nil {
			pollErrCh <- pollErr
			return
		}
		polledCh <- sessions
	}()

	// Brief pause so the long-poll request is parked waiting on notifyCh.
	time.Sleep(50 * time.Millisecond)

	// 4. Client opens a relay session targeting daemon-home-1.
	created, err := userClient.CreateSession(ctx, CreateSessionRequest{
		DeviceID: "daemon-home-1",
		ClientID: "laptop-client-1",
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if created.SessionID == "" || created.ClientToken == "" || created.RelayEndpoint != srv.RelayEndpoint() {
		t.Fatalf("unexpected CreateSessionResponse: %+v", created)
	}

	// 5. Daemon receives the pending session immediately from long-poll.
	var pending PendingSession
	select {
	case err := <-pollErrCh:
		t.Fatalf("PollSessions: %v", err)
	case sessions := <-polledCh:
		if len(sessions) != 1 {
			t.Fatalf("PollSessions returned %d sessions, want 1", len(sessions))
		}
		pending = sessions[0]
	case <-ctx.Done():
		t.Fatal("timed out waiting for daemon PollSessions")
	}
	if pending.SessionID != created.SessionID || pending.DaemonToken == created.ClientToken {
		t.Fatalf("invalid pending session: %+v vs created %+v", pending, created)
	}

	// 6. Full QUIC handshake over udprelay using DialPacketConn <-> selfrelay <-> ListenSinglePacketConn.
	cert, err := quictransport.GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}

	relayAddr, err := net.ResolveUDPAddr("udp", created.RelayEndpoint)
	if err != nil {
		t.Fatal(err)
	}
	cTok, err := DecodeTokenHex(created.ClientToken)
	if err != nil {
		t.Fatal(err)
	}
	dTok, err := DecodeTokenHex(pending.DaemonToken)
	if err != nil {
		t.Fatal(err)
	}

	daemonRaw, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	clientRaw, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		_ = daemonRaw.Close()
		t.Fatal(err)
	}
	daemonRelayConn := udprelay.NewConn(daemonRaw, relayAddr, dTok, dTok, udprelay.ConnConfig{})
	clientRelayConn := udprelay.NewConn(clientRaw, relayAddr, cTok, cTok, udprelay.ConnConfig{})

	daemonSessCh := make(chan *quictransport.Session, 1)
	daemonErrCh := make(chan error, 1)
	go func() {
		qs, listenErr := quictransport.ListenSinglePacketConn(ctx, daemonRelayConn, cert, quictransport.PacketConnListenConfig{
			CloseConnOnClose: true,
		})
		if listenErr != nil {
			daemonErrCh <- listenErr
			return
		}
		daemonSessCh <- qs
	}()

	clientSess, err := quictransport.DialPacketConn(ctx, clientRelayConn, clientRelayConn.PeerAddr(), quictransport.PacketConnDialConfig{
		CloseConnOnClose: true,
	})
	if err != nil {
		_ = clientRelayConn.Close()
		t.Fatalf("DialPacketConn: %v", err)
	}
	defer clientSess.Close()

	var daemonSess *quictransport.Session
	select {
	case err := <-daemonErrCh:
		t.Fatalf("ListenSinglePacketConn: %v", err)
	case daemonSess = <-daemonSessCh:
	case <-ctx.Done():
		t.Fatal("timed out waiting for daemon QUIC accept")
	}
	defer daemonSess.Close()

	// Verify ZERO restrictions on self-hosted relay sessions!
	for _, pair := range []struct {
		name string
		sess *quictransport.Session
	}{
		{name: "daemon", sess: daemonSess},
		{name: "client", sess: clientSess},
	} {
		var policy transport.RelayPolicyHint = pair.sess
		if policy.RelayRestricted() {
			t.Fatalf("%s session RelayRestricted() = true, want false", pair.name)
		}
		if !policy.AllowDesktop() || !policy.AllowFileTransfer() {
			t.Fatalf("%s session features = (desktop=%v, file=%v), want (true, true)", pair.name, policy.AllowDesktop(), policy.AllowFileTransfer())
		}
		if pair.sess.InitialBitrateCapBPS() != 0 || pair.sess.MaxBitrateCapBPS() != 0 {
			t.Fatalf("%s session bitrate caps = (%d, %d), want (0, 0)", pair.name, pair.sess.InitialBitrateCapBPS(), pair.sess.MaxBitrateCapBPS())
		}
	}

	// Verify bidirectional QUIC MessageStream traffic flows cleanly through selfrelay.
	streamDone := make(chan error, 1)
	go func() {
		serverStream, acceptErr := daemonSess.AcceptStream(ctx)
		if acceptErr != nil {
			streamDone <- acceptErr
			return
		}
		defer serverStream.Close()
		msg, recvErr := serverStream.Recv(ctx)
		if recvErr != nil {
			streamDone <- recvErr
			return
		}
		if !bytes.Equal(msg, []byte("ping-over-selfrelay")) {
			streamDone <- errors.New("unexpected client payload: " + string(msg))
			return
		}
		streamDone <- serverStream.Send(ctx, []byte("pong-over-selfrelay"))
	}()

	clientStream, err := clientSess.OpenStream(ctx, transport.StreamSpec{StreamID: "ctrl", ResourceKind: "control"})
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	defer clientStream.Close()
	if err := clientStream.Send(ctx, []byte("ping-over-selfrelay")); err != nil {
		t.Fatalf("client Send: %v", err)
	}
	reply, err := clientStream.Recv(ctx)
	if err != nil {
		t.Fatalf("client Recv: %v", err)
	}
	if string(reply) != "pong-over-selfrelay" {
		t.Fatalf("reply = %q, want pong-over-selfrelay", string(reply))
	}
	if err := <-streamDone; err != nil {
		t.Fatalf("daemon stream error: %v", err)
	}
}

func TestSelfRelayOptionalTLS(t *testing.T) {
	cert, err := quictransport.GenerateSelfSignedCert()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0o600); err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}

	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		PublicIP:         "127.0.0.1",
		Secret:           "tls-secret",
		TLSCertFile:      certFile,
		TLSKeyFile:       keyFile,
	})
	if err != nil {
		t.Fatalf("Start TLS: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()

	if !srv.TLSEnabled() {
		t.Fatal("expected TLSEnabled() == true")
	}

	c, err := NewClient(ClientConfig{
		SignalURL: srv.SignalURL(),
		Secret:    "tls-secret",
		HTTPClient: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RegisterDevice(context.Background(), RegisterDeviceRequest{DeviceID: "tls-dev"}); err != nil {
		t.Fatalf("TLS RegisterDevice: %v", err)
	}
}

func TestSelfRelaySTUNRateLimited(t *testing.T) {
	frozen := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		PublicIP:         "127.0.0.1",
		Secret:           "stun-rate-secret",
		Now:              func() time.Time { return frozen },
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()

	udpAddr, err := net.ResolveUDPAddr("udp", srv.UDPAddr())
	if err != nil {
		t.Fatal(err)
	}
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()

	// Flood 50 STUN Binding Requests with a frozen clock; per-IP burst is 20 so
	// at most 20 replies may be emitted and excess requests are dropped.
	const totalRequests = 50
	for i := 0; i < totalRequests; i++ {
		req, _, err := netpath.BuildSTUNBindingRequest()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pc.WriteTo(req, udpAddr); err != nil {
			t.Fatal(err)
		}
	}

	buf := make([]byte, 512)
	received := 0
	for {
		_ = pc.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			break
		}
		if _, _, ok := netpath.ParseSTUNBindingSuccess(buf[:n]); ok {
			received++
		}
	}
	if received == 0 {
		t.Fatal("expected initial STUN burst to succeed, got 0 responses")
	}
	if received > int(stunPerIPBurst) {
		t.Fatalf("STUN flood received %d responses, want <= %d", received, int(stunPerIPBurst))
	}
}

func TestSelfRelayBoundsDevicesAndEvictsPendingRelaySessions(t *testing.T) {
	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		PublicIP:         "127.0.0.1",
		Secret:           "bounds-secret",
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()

	client, err := NewClient(ClientConfig{SignalURL: srv.SignalURL(), Secret: "bounds-secret"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	// Pre-populate maxRegisteredDevices-1 entries directly so the test runs fast.
	now := time.Now().UTC()
	srv.mu.Lock()
	for i := 0; i < maxRegisteredDevices-1; i++ {
		id := fmt.Sprintf("pre-dev-%04d", i)
		srv.devices[id] = &registeredDevice{
			info:   DeviceInfo{DeviceID: id, RegisteredAt: now, ExpiresAt: now.Add(time.Minute)},
			notify: make(chan struct{}),
		}
	}
	srv.mu.Unlock()

	// Final slot succeeds.
	if _, err := client.RegisterDevice(ctx, RegisterDeviceRequest{DeviceID: "last-slot-dev"}); err != nil {
		t.Fatalf("last allowed device failed: %v", err)
	}
	// Refreshing an existing device still succeeds at capacity.
	if _, err := client.RegisterDevice(ctx, RegisterDeviceRequest{DeviceID: "last-slot-dev", Name: "updated"}); err != nil {
		t.Fatalf("refreshing existing device at capacity failed: %v", err)
	}
	// New device beyond maxRegisteredDevices returns HTTP 429.
	_, err = client.RegisterDevice(ctx, RegisterDeviceRequest{DeviceID: "overflow-dev"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("overflow RegisterDevice error = %v, want HTTP 429", err)
	}

	// Overflow pending queue on last-slot-dev: evicted sessions must also be
	// removed from udprelay.Server so SessionCount stays bounded.
	for i := 0; i < maxPendingSessions+10; i++ {
		if _, err := client.CreateSession(ctx, CreateSessionRequest{DeviceID: "last-slot-dev"}); err != nil {
			t.Fatalf("CreateSession %d: %v", i, err)
		}
	}
	if got := srv.SessionCount(); got != maxPendingSessions {
		t.Fatalf("SessionCount after pending eviction = %d, want %d", got, maxPendingSessions)
	}
}

func TestSelfRelayExpiredDeviceWakesParkedPoller(t *testing.T) {
	var clockMu sync.Mutex
	current := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return current
	}

	srv, err := Start(ServerConfig{
		ListenAddr:       "127.0.0.1:0",
		SignalListenAddr: "127.0.0.1:0",
		PublicIP:         "127.0.0.1",
		Secret:           "expiry-secret",
		DeviceTTL:        10 * time.Second,
		Now:              nowFn,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = srv.Close(context.Background()) }()

	client, err := NewClient(ClientConfig{SignalURL: srv.SignalURL(), Secret: "expiry-secret"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := client.RegisterDevice(ctx, RegisterDeviceRequest{DeviceID: "expiring-dev"}); err != nil {
		t.Fatal(err)
	}

	pollErrCh := make(chan error, 1)
	go func() {
		_, pollErr := client.PollSessions(ctx, "expiring-dev", 10*time.Second)
		pollErrCh <- pollErr
	}()

	time.Sleep(50 * time.Millisecond)

	// Advance clock past TTL and trigger reap; parked poller must wake
	// immediately with HTTP 404 rather than blocking for 10s.
	clockMu.Lock()
	current = current.Add(30 * time.Second)
	clockMu.Unlock()
	srv.reapExpired(nowFn())

	select {
	case err := <-pollErrCh:
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
			t.Fatalf("woken poller error = %v, want HTTP 404", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("parked poller did not wake when expired device was deleted")
	}
}
