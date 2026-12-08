package ice

import (
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/pion/stun/v3"
)

func startFakeSrflxSTUNServer(t *testing.T, mappedPorts []int) (*net.UDPAddr, func() []int) {
	t.Helper()
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })

	var (
		mu          sync.Mutex
		sourcePorts []int
	)
	go func() {
		buf := make([]byte, 2048)
		for {
			n, src, err := server.ReadFromUDP(buf)
			if err != nil {
				return
			}
			req := &stun.Message{Raw: append([]byte(nil), buf[:n]...)}
			if req.Decode() != nil {
				continue
			}
			mu.Lock()
			idx := len(sourcePorts)
			sourcePorts = append(sourcePorts, src.Port)
			port := 45000
			if idx < len(mappedPorts) {
				port = mappedPorts[idx]
			} else if len(mappedPorts) > 0 {
				port = mappedPorts[len(mappedPorts)-1]
			}
			mu.Unlock()

			resp, err := stun.Build(
				stun.NewTransactionIDSetter(req.TransactionID),
				stun.BindingSuccess,
				&stun.XORMappedAddress{IP: net.ParseIP("203.0.113.10"), Port: port},
			)
			if err == nil {
				_, _ = server.WriteToUDP(resp.Raw, src)
			}
		}
	}()

	return server.LocalAddr().(*net.UDPAddr), func() []int {
		mu.Lock()
		defer mu.Unlock()
		return append([]int(nil), sourcePorts...)
	}
}

func gatherSrflxWithFakeSTUN(t *testing.T, stunAddr *net.UDPAddr) []Candidate {
	t.Helper()
	uri, err := stun.ParseURI(fmt.Sprintf("stun:%s", stunAddr.String()))
	if err != nil {
		t.Fatal(err)
	}
	agent, err := NewAgentWithOptions(
		WithUrls([]*stun.URI{uri}),
		WithNetworkTypes([]NetworkType{NetworkTypeUDP4}),
		WithCandidateTypes([]CandidateType{CandidateTypeServerReflexive}),
		WithSTUNGatherTimeout(time.Second),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = agent.Close() }()

	var (
		mu         sync.Mutex
		candidates []Candidate
	)
	done := make(chan struct{})
	if err := agent.OnCandidate(func(c Candidate) {
		if c == nil {
			close(done)
			return
		}
		mu.Lock()
		candidates = append(candidates, c)
		mu.Unlock()
	}); err != nil {
		t.Fatal(err)
	}
	if err := agent.GatherCandidates(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("srflx gathering timed out")
	}
	mu.Lock()
	defer mu.Unlock()
	return append([]Candidate(nil), candidates...)
}

func TestGatherSrflxRetriesLowMappedPortsWithFreshSocket(t *testing.T) {
	addr, getSourcePorts := startFakeSrflxSTUNServer(t, []int{80, 500, 45678})
	candidates := gatherSrflxWithFakeSTUN(t, addr)

	sourcePorts := getSourcePorts()
	if len(sourcePorts) != 3 {
		t.Fatalf("STUN attempts = %d (%v), want 3", len(sourcePorts), sourcePorts)
	}
	unique := map[int]bool{}
	for _, p := range sourcePorts {
		unique[p] = true
	}
	if len(unique) < 2 {
		t.Fatalf("expected fresh UDP sockets across retries, got source ports %v", sourcePorts)
	}

	if len(candidates) != 1 {
		t.Fatalf("gathered srflx candidates = %d, want 1", len(candidates))
	}
	if candidates[0].Port() != 45678 {
		t.Fatalf("srflx port = %d, want 45678", candidates[0].Port())
	}
}

func TestGatherSrflxDiscardsAfterThreeLowMappedPorts(t *testing.T) {
	addr, getSourcePorts := startFakeSrflxSTUNServer(t, []int{53, 80, 443})
	candidates := gatherSrflxWithFakeSTUN(t, addr)

	sourcePorts := getSourcePorts()
	if len(sourcePorts) != 3 {
		t.Fatalf("STUN attempts = %d (%v), want 3", len(sourcePorts), sourcePorts)
	}
	if len(candidates) != 0 {
		t.Fatalf("gathered srflx candidates = %d, want 0", len(candidates))
	}
}
