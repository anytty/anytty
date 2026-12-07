package cli

import (
	"net"
	"strings"
	"time"

	"github.com/anytty/anytty/access/direct"
)

// directListenerProbeTimeout bounds the TCP connect used to prove that a
// recorded Direct listener still exists. A stale pool record must never be
// signed into a pairing claim as a reachable LAN route.
const directListenerProbeTimeout = 200 * time.Millisecond

// directListenerReachable is a variable so tests can replace the network probe.
var directListenerReachable = probeDirectListener

func probeDirectListener(listen string) bool {
	host, port, err := net.SplitHostPort(strings.TrimSpace(listen))
	if err != nil || strings.TrimSpace(port) == "" {
		return false
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), directListenerProbeTimeout)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}

// resolvePoolDirectListen returns the Direct listener recorded for the running
// pool and whether a listener actually accepted a TCP connection. The old
// runningPoolDirectListen helper trusted the record alone; that is how a stale
// 192.168.123.185:41120 route could be signed while nothing was listening.
func resolvePoolDirectListen(socketPath string) (listen string, active bool) {
	if record, err := direct.ReadListenerRecord(direct.RecordPath(socketPath)); err == nil {
		listen = strings.TrimSpace(record.Listen)
		if listen == "" {
			return "", false
		}
		return listen, directListenerReachable(listen)
	}
	record, err := readPoolRuntimeRecord(poolRecordPath(socketPath))
	if err != nil || !poolRecordProcessMatches(record) {
		return "", false
	}
	listen = strings.TrimSpace(record.DirectListen)
	if listen == "" {
		return "", false
	}
	return listen, directListenerReachable(listen)
}

// runningPoolDirectListen preserves the historical helper for callers that only
// need the address. Pair creation must use resolvePoolDirectListen so it can
// reject a recorded-but-dead listener instead of signing it.
func runningPoolDirectListen(socketPath string) string {
	listen, active := resolvePoolDirectListen(socketPath)
	if !active {
		return ""
	}
	return listen
}
