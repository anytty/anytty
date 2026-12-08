package lan

import (
	"bytes"
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func testTransportConfig() Config {
	return Config{
		MTU:              600,
		MaxFrameSize:     1 << 20,
		MaxInFlightBytes: 2 << 20,
		MaxQueuedBytes:   2 << 20,
		HandshakeTimeout: 2 * time.Second,
	}
}

func startTestServer(t *testing.T, cfg Config) (*Server, SessionID, []byte) {
	t.Helper()
	server, err := Listen("127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	id, err := NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	token := bytes.Repeat([]byte{0x7A}, 32)
	if err := server.RegisterSession(id, token); err != nil {
		t.Fatal(err)
	}
	return server, id, token
}

func TestDialAcceptExchangeFrames(t *testing.T) {
	cfg := testTransportConfig()
	server, id, token := startTestServer(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Dial(ctx, server.Addr(), id, token, cfg)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer client.Close()
	serverConn, err := server.Accept(ctx)
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	defer serverConn.Close()

	frame := bytes.Repeat([]byte{0x91}, payloadCapacity(client.MTU())*2+17)
	if err := client.SendFrame(frame); err != nil {
		t.Fatalf("client SendFrame: %v", err)
	}
	received, err := serverConn.Receive(ctx)
	if err != nil {
		t.Fatalf("server Receive: %v", err)
	}
	if !bytes.Equal(received, frame) {
		t.Fatal("server received frame mismatch")
	}

	response := bytes.Repeat([]byte{0x2B}, payloadCapacity(serverConn.MTU())+3)
	if err := serverConn.SendFrame(response); err != nil {
		t.Fatalf("server SendFrame: %v", err)
	}
	received, err = client.Receive(ctx)
	if err != nil {
		t.Fatalf("client Receive: %v", err)
	}
	if !bytes.Equal(received, response) {
		t.Fatal("client received frame mismatch")
	}

	if client.Stats().FramesSent != 1 || serverConn.Stats().FramesReceived != 1 {
		t.Fatalf("client stats = %#v server stats = %#v", client.Stats(), serverConn.Stats())
	}
}

func TestDialNegotiatesLowerServerMTU(t *testing.T) {
	serverCfg := testTransportConfig()
	serverCfg.MTU = 700
	server, id, token := startTestServer(t, serverCfg)
	clientCfg := testTransportConfig()
	clientCfg.MTU = 1400
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Dial(ctx, server.Addr(), id, token, clientCfg)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer client.Close()
	serverConn, err := server.Accept(ctx)
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	defer serverConn.Close()
	if client.MTU() != 700 || serverConn.MTU() != 700 {
		t.Fatalf("negotiated MTU client=%d server=%d, want 700", client.MTU(), serverConn.MTU())
	}
}

func TestDialRejectsWrongTokenAndUnknownSession(t *testing.T) {
	cfg := testTransportConfig()
	server, id, token := startTestServer(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	wrong := append([]byte(nil), token...)
	wrong[0] ^= 0xFF
	if _, err := Dial(ctx, server.Addr(), id, wrong, cfg); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("wrong token error = %v, want ErrUnauthorized", err)
	}
	unknown, err := NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Dial(ctx, server.Addr(), unknown, token, cfg); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unknown session error = %v, want ErrUnauthorized", err)
	}
}

func TestDialRejectsPublicAddressWithoutSending(t *testing.T) {
	cfg := testTransportConfig()
	id, err := NewSessionID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Dial(context.Background(), "8.8.8.8:41120", id, bytes.Repeat([]byte{1}, 32), cfg); !errors.Is(err, ErrNotLAN) {
		t.Fatalf("public address error = %v, want ErrNotLAN", err)
	}
}

func TestSendFrameRejectsOversizeBeforeSending(t *testing.T) {
	cfg := testTransportConfig()
	cfg.MaxFrameSize = 1024
	server, id, token := startTestServer(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := Dial(ctx, server.Addr(), id, token, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	serverConn, err := server.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer serverConn.Close()
	if err := client.SendFrame(bytes.Repeat([]byte{1}, cfg.MaxFrameSize+1)); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("oversize frame error = %v, want ErrFrameTooLarge", err)
	}
}

func TestSessionReplacementClosesOldConn(t *testing.T) {
	cfg := testTransportConfig()
	server, id, token := startTestServer(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first, err := Dial(ctx, server.Addr(), id, token, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	firstServer, err := server.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Dial(ctx, server.Addr(), id, token, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	secondServer, err := server.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer secondServer.Close()

	select {
	case <-firstServer.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("replaced server conn was not closed")
	}
	if server.Stats().ActiveSessions != 1 {
		t.Fatalf("active sessions = %d, want 1", server.Stats().ActiveSessions)
	}
}

func TestUnregisterSessionClosesActiveConn(t *testing.T) {
	cfg := testTransportConfig()
	server, id, token := startTestServer(t, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := Dial(ctx, server.Addr(), id, token, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	serverConn, err := server.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	server.UnregisterSession(id)
	select {
	case <-serverConn.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("unregistered server conn was not closed")
	}
	if server.Stats().ActiveSessions != 0 {
		t.Fatalf("active sessions = %d, want 0", server.Stats().ActiveSessions)
	}
}

func TestIsLANIP(t *testing.T) {
	lan := []string{"127.0.0.1", "10.1.2.3", "172.16.4.5", "192.168.123.185", "169.254.3.4", "::1", "fd00::1", "fe80::1"}
	for _, value := range lan {
		if !IsLANIP(net.ParseIP(value)) {
			t.Errorf("IsLANIP(%q) = false", value)
		}
	}
	wan := []string{"8.8.8.8", "1.1.1.1", "2001:4860:4860::8888", "0.0.0.0", "::"}
	for _, value := range wan {
		if IsLANIP(net.ParseIP(value)) {
			t.Errorf("IsLANIP(%q) = true", value)
		}
	}
}

func TestSelectCapabilityGate(t *testing.T) {
	base := Capabilities{
		Codec: "pyrowave", ClientAdvertised: true, ServerListener: true, ClientOnLAN: true, ServerOnLAN: true,
	}
	if got := Select(base); got.Transport != TransportLAN {
		t.Fatalf("fully capable decision = %#v", got)
	}
	tests := []struct {
		name   string
		mutate func(*Capabilities)
	}{
		{name: "codec", mutate: func(c *Capabilities) { c.Codec = "h265" }},
		{name: "advert", mutate: func(c *Capabilities) { c.ClientAdvertised = false }},
		{name: "listener", mutate: func(c *Capabilities) { c.ServerListener = false }},
		{name: "client LAN", mutate: func(c *Capabilities) { c.ClientOnLAN = false }},
		{name: "server LAN", mutate: func(c *Capabilities) { c.ServerOnLAN = false }},
	}
	for _, test := range tests {
		capabilities := base
		test.mutate(&capabilities)
		decision := Select(capabilities)
		if decision.Transport != TransportAccessStream || decision.Reason == "" {
			t.Errorf("%s decision = %#v", test.name, decision)
		}
	}
}
