package cli

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/anytty/anytty/access/direct"
)

func TestProbeDirectListenerWildcardUsesLoopback(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if !directListenerReachable(net.JoinHostPort("0.0.0.0", port)) {
		t.Fatal("wildcard listener probe failed")
	}
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddress := closed.Addr().String()
	_ = closed.Close()
	if directListenerReachable(closedAddress) {
		t.Fatal("closed listener probe succeeded")
	}
}

func TestResolvePoolDirectListenRejectsStaleRecord(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()

	socket := filepath.Join(t.TempDir(), "daemon.sock")
	if err := direct.WriteListenerRecord(direct.RecordPath(socket), direct.ListenerRecord{
		Listen: address, Signaling: address, ICETCP: address, UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	listen, active := resolvePoolDirectListen(socket)
	if listen != address || active {
		t.Fatalf("stale record = (%q, %t), want (%q, false)", listen, active, address)
	}
	if got := runningPoolDirectListen(socket); got != "" {
		t.Fatalf("runningPoolDirectListen = %q, want empty", got)
	}
}

func TestDirectPairingRouteRequiresActiveDefaultListener(t *testing.T) {
	if _, err := v3DirectPairingRoute(v3DirectPairingRouteOptions{DefaultListen: "0.0.0.0:45000"}); err == nil {
		t.Fatal("stale default listener was signed into a pairing route")
	}
	if _, err := v3PairingRoutes(v3PairRouteFlags{DefaultDirectListen: "0.0.0.0:45000"}); err == nil {
		t.Fatal("stale default listener passed the pair create route builder")
	}
	route, err := v3DirectPairingRoute(v3DirectPairingRouteOptions{
		DefaultListen:   "0.0.0.0:45000",
		DirectAddresses: []string{"frp.example.com:51020"},
	})
	if err != nil {
		t.Fatalf("explicit address should not depend on a local listener: %v", err)
	}
	if got := route.GetDirectWebrtcTcp().GetSignalingAddresses(); len(got) != 1 || got[0] != "frp.example.com:51020" {
		t.Fatalf("explicit route = %#v", got)
	}
}

func TestResolvePoolDirectListenIgnoresNonRunningRuntimeRecord(t *testing.T) {
	runtimeDir := t.TempDir()
	socket := filepath.Join(runtimeDir, "daemon.sock")
	// No pool record exists; a pair create on a stopped pool must not invent a
	// LAN address from the environment default.
	if listen, active := resolvePoolDirectListen(socket); listen != "" || active {
		t.Fatalf("missing record = (%q, %t)", listen, active)
	}
}
