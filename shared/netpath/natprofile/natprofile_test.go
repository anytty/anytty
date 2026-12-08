package natprofile

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/netpath/nattest"
)

func TestProbeNATMatrix(t *testing.T) {
	ip1 := netip.MustParseAddr("192.0.2.1")
	ip2 := netip.MustParseAddr("192.0.2.2")

	setupInfra := func(t *testing.T, withFT bool) (*nattest.World, []ProbeEndpoint, func()) {
		t.Helper()
		world := nattest.NewWorld()
		stun1, err := nattest.StartSTUNServer(world, ip1, 3478)
		if err != nil {
			t.Fatal(err)
		}
		stun2, err := nattest.StartSTUNServer(world, ip2, 3478)
		if err != nil {
			t.Fatal(err)
		}
		endpoints := []ProbeEndpoint{
			{PrimaryIP: ip1, PrimaryPort: 3478},
			{PrimaryIP: ip2, PrimaryPort: 3478},
		}
		var ftSrv *nattest.DualPortFTServer
		if withFT {
			ftSrv, err = nattest.StartDualPortFTServer(world, ip1, 41102, 41103)
			if err != nil {
				t.Fatal(err)
			}
			endpoints = append(endpoints, ProbeEndpoint{
				PrimaryIP:   ip1,
				PrimaryPort: 41102,
				AltPort:     41103,
			})
		}
		cleanup := func() {
			if ftSrv != nil {
				_ = ftSrv.Close()
			}
			_ = stun1.Close()
			_ = stun2.Close()
			_ = world.Close()
		}
		return world, endpoints, cleanup
	}

	t.Run("PublicHost -> ClassOpen", func(t *testing.T) {
		world, endpoints, cleanup := setupInfra(t, true)
		defer cleanup()

		host, err := world.AddPublicHost(netip.MustParseAddr("198.51.100.10"))
		if err != nil {
			t.Fatal(err)
		}
		prof, err := Probe(context.Background(), ProbeConfig{
			Endpoints: endpoints,
			Timeout:   400 * time.Millisecond,
			OpenUDP: func(_ context.Context, _ string) (net.PacketConn, error) {
				return host.ListenUDP(0)
			},
		})
		if err != nil {
			t.Fatalf("Probe: %v", err)
		}
		if prof.Class != ClassOpen {
			t.Fatalf("Class = %q, want %q", prof.Class, ClassOpen)
		}
		if prof.MappedAddr.Addr() != netip.MustParseAddr("198.51.100.10") {
			t.Fatalf("MappedAddr = %v", prof.MappedAddr)
		}
	})

	natCases := []struct {
		name      string
		mapping   nattest.MappingBehavior
		filtering nattest.FilteringBehavior
		want      NATClass
	}{
		{"EIM+EIF -> ClassCone", nattest.MappingEIM, nattest.FilterEIF, ClassCone},
		{"EIM+ADF -> ClassCone", nattest.MappingEIM, nattest.FilterADF, ClassCone},
		{"EIM+APDF -> ClassPort", nattest.MappingEIM, nattest.FilterAPDF, ClassPort},
		{"ADM+EIF -> ClassSym", nattest.MappingADM, nattest.FilterEIF, ClassSym},
		{"ADM+APDF -> ClassSym", nattest.MappingADM, nattest.FilterAPDF, ClassSym},
		{"APDM+APDF -> ClassSym", nattest.MappingAPDM, nattest.FilterAPDF, ClassSym},
		{"FilterBlockAllUDP -> ClassBlocked", nattest.MappingEIM, nattest.FilterBlockAllUDP, ClassBlocked},
	}

	for _, tc := range natCases {
		t.Run(tc.name, func(t *testing.T) {
			world, endpoints, cleanup := setupInfra(t, true)
			defer cleanup()

			router, err := world.AddNAT(nattest.NATConfig{
				PublicIP:  netip.MustParseAddr("203.0.113.50"),
				Mapping:   tc.mapping,
				Filtering: tc.filtering,
			})
			if err != nil {
				t.Fatal(err)
			}
			node, err := router.NewNode()
			if err != nil {
				t.Fatal(err)
			}

			prof, err := Probe(context.Background(), ProbeConfig{
				Endpoints: endpoints,
				Timeout:   300 * time.Millisecond,
				OpenUDP: func(_ context.Context, _ string) (net.PacketConn, error) {
					return node.ListenUDP(0)
				},
			})
			if err != nil {
				t.Fatalf("Probe: %v", err)
			}
			if prof.Class != tc.want {
				t.Fatalf("Class = %q, want %q (profile=%+v)", prof.Class, tc.want, prof)
			}
		})
	}

	t.Run("Single-IP-only STUN -> ClassUnknown (never EIM)", func(t *testing.T) {
		world := nattest.NewWorld()
		defer world.Close()

		stun1, err := nattest.StartSTUNServer(world, ip1, 3478)
		if err != nil {
			t.Fatal(err)
		}
		defer stun1.Close()

		// Even behind an ADM NAT, a single IP cannot detect ADM so Probe MUST
		// return ClassUnknown rather than falsely classifying EIM/Cone!
		router, err := world.AddNAT(nattest.NATConfig{
			PublicIP:  netip.MustParseAddr("203.0.113.61"),
			Mapping:   nattest.MappingADM,
			Filtering: nattest.FilterEIF,
		})
		if err != nil {
			t.Fatal(err)
		}
		node, err := router.NewNode()
		if err != nil {
			t.Fatal(err)
		}

		prof, err := Probe(context.Background(), ProbeConfig{
			Endpoints: []ProbeEndpoint{
				{PrimaryIP: ip1, PrimaryPort: 3478},
				{PrimaryIP: ip2, PrimaryPort: 3478}, // unreachable 2nd IP
			},
			Timeout: 200 * time.Millisecond,
			OpenUDP: func(_ context.Context, _ string) (net.PacketConn, error) {
				return node.ListenUDP(0)
			},
		})
		if err != nil {
			t.Fatalf("Probe: %v", err)
		}
		if prof.Class != ClassUnknown {
			t.Fatalf("Class = %q, want %q when only 1 STUN IP responded", prof.Class, ClassUnknown)
		}
		if !prof.MappedAddr.IsValid() {
			t.Fatalf("expected MappedAddr populated from the 1 responding STUN server")
		}
	})

	t.Run("Alt-port unavailable (AltPort==0) -> ClassUnknown", func(t *testing.T) {
		world, endpoints, cleanup := setupInfra(t, false)
		defer cleanup()

		router, err := world.AddNAT(nattest.NATConfig{
			PublicIP:  netip.MustParseAddr("203.0.113.62"),
			Mapping:   nattest.MappingEIM,
			Filtering: nattest.FilterEIF,
		})
		if err != nil {
			t.Fatal(err)
		}
		node, err := router.NewNode()
		if err != nil {
			t.Fatal(err)
		}

		prof, err := Probe(context.Background(), ProbeConfig{
			Endpoints: endpoints,
			Timeout:   250 * time.Millisecond,
			OpenUDP: func(_ context.Context, _ string) (net.PacketConn, error) {
				return node.ListenUDP(0)
			},
		})
		if err != nil {
			t.Fatalf("Probe: %v", err)
		}
		if prof.Class != ClassUnknown {
			t.Fatalf("Class = %q, want %q when AltPort==0", prof.Class, ClassUnknown)
		}
	})

	t.Run("FT endpoint silent while STUN works -> ClassUnknown (never ClassSym/ClassBlocked)", func(t *testing.T) {
		world, endpoints, cleanup := setupInfra(t, false)
		defer cleanup()

		// Advertise an alt-port /FT endpoint where nothing is listening for /FT.
		endpoints = append(endpoints, ProbeEndpoint{
			PrimaryIP:   ip1,
			PrimaryPort: 41102,
			AltPort:     41103,
		})

		router, err := world.AddNAT(nattest.NATConfig{
			PublicIP:  netip.MustParseAddr("203.0.113.63"),
			Mapping:   nattest.MappingEIM,
			Filtering: nattest.FilterADF,
		})
		if err != nil {
			t.Fatal(err)
		}
		node, err := router.NewNode()
		if err != nil {
			t.Fatal(err)
		}

		prof, err := Probe(context.Background(), ProbeConfig{
			Endpoints: endpoints,
			Timeout:   200 * time.Millisecond,
			OpenUDP: func(_ context.Context, _ string) (net.PacketConn, error) {
				return node.ListenUDP(0)
			},
		})
		if err != nil {
			t.Fatalf("Probe: %v", err)
		}
		if prof.Class != ClassUnknown {
			t.Fatalf("Class = %q, want %q when neither /F1 nor /F2 arrives", prof.Class, ClassUnknown)
		}
	})
}

func TestProbeIPv6VerifiedVsUnverified(t *testing.T) {
	world := nattest.NewWorld()
	defer world.Close()

	v4IP1 := netip.MustParseAddr("192.0.2.10")
	v4IP2 := netip.MustParseAddr("192.0.2.11")
	v6IP := netip.MustParseAddr("2001:db8:1::1")
	v6DeadIP := netip.MustParseAddr("2001:db8:1::99")

	s4a, _ := nattest.StartSTUNServer(world, v4IP1, 3478)
	defer s4a.Close()
	s4b, _ := nattest.StartSTUNServer(world, v4IP2, 3478)
	defer s4b.Close()
	s6, _ := nattest.StartSTUNServer(world, v6IP, 3478)
	defer s6.Close()

	v4NAT, _ := world.AddNAT(nattest.NATConfig{
		PublicIP:  netip.MustParseAddr("203.0.113.70"),
		Mapping:   nattest.MappingAPDM,
		Filtering: nattest.FilterAPDF,
	})
	v4Node, _ := v4NAT.NewNode()
	v6Host, _ := world.AddPublicHost(netip.MustParseAddr("2001:db8:2::70"))

	_, v6Net, _ := net.ParseCIDR("2001:db8:2::70/64")
	pathWithV6 := &netpath.Path{
		ID:        "interface:1",
		Name:      "en0",
		Addresses: []net.IPNet{*v6Net},
	}

	// Verified IPv6 STUN succeeds -> HasGlobalIPv6=true, IPv6Verified=true.
	verified, err := Probe(context.Background(), ProbeConfig{
		Path: pathWithV6,
		Endpoints: []ProbeEndpoint{
			{PrimaryIP: v4IP1, PrimaryPort: 3478},
			{PrimaryIP: v4IP2, PrimaryPort: 3478},
		},
		IPv6Endpoints: []ProbeEndpoint{
			{PrimaryIP: v6IP, PrimaryPort: 3478},
		},
		Timeout: 250 * time.Millisecond,
		OpenUDP: func(_ context.Context, network string) (net.PacketConn, error) {
			if network == "udp6" {
				return v6Host.ListenUDP(0)
			}
			return v4Node.ListenUDP(0)
		},
	})
	if err != nil {
		t.Fatalf("Probe verified IPv6: %v", err)
	}
	if verified.Class != ClassSym || !verified.HasGlobalIPv6 || !verified.IPv6Verified {
		t.Fatalf("verified profile = %+v, want ClassSym + HasGlobalIPv6 + IPv6Verified", verified)
	}

	// Unverified IPv6 (STUN fails/blocked while interface has global IPv6) ->
	// HasGlobalIPv6=true, IPv6Verified=false!
	unverified, err := Probe(context.Background(), ProbeConfig{
		Path: pathWithV6,
		Endpoints: []ProbeEndpoint{
			{PrimaryIP: v4IP1, PrimaryPort: 3478},
			{PrimaryIP: v4IP2, PrimaryPort: 3478},
		},
		IPv6Endpoints: []ProbeEndpoint{
			{PrimaryIP: v6DeadIP, PrimaryPort: 3478},
		},
		Timeout: 150 * time.Millisecond,
		OpenUDP: func(_ context.Context, network string) (net.PacketConn, error) {
			if network == "udp6" {
				return v6Host.ListenUDP(0)
			}
			return v4Node.ListenUDP(0)
		},
	})
	if err != nil {
		t.Fatalf("Probe unverified IPv6: %v", err)
	}
	if unverified.Class != ClassSym || !unverified.HasGlobalIPv6 || unverified.IPv6Verified {
		t.Fatalf("unverified profile = %+v, want ClassSym + HasGlobalIPv6=true + IPv6Verified=false", unverified)
	}
}

func TestCacheHitExpirySingleflightAndPathChangeInvalidation(t *testing.T) {
	var nowMu sync.Mutex
	curTime := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return curTime
	}
	advanceTime := func(d time.Duration) {
		nowMu.Lock()
		curTime = curTime.Add(d)
		nowMu.Unlock()
	}

	_, wifiNet, _ := net.ParseCIDR("192.168.1.10/24")
	_, cellNet, _ := net.ParseCIDR("10.88.0.5/24")

	var pathMu sync.Mutex
	currentPaths := []netpath.Path{
		{ID: "default", Name: "system default"},
		{ID: "interface:en0", Name: "en0", Addresses: []net.IPNet{*wifiNet}},
	}
	netpath.SetProvider(func() []netpath.Path {
		pathMu.Lock()
		defer pathMu.Unlock()
		return append([]netpath.Path(nil), currentPaths...)
	})
	t.Cleanup(func() {
		netpath.SetProvider(nil)
	})

	var calls atomic.Int32
	startedCh := make(chan struct{}, 1)
	releaseCh := make(chan struct{})

	cache := NewCache(
		WithTTL(30*time.Minute),
		WithNow(nowFn),
		WithProbeFunc(func(_ context.Context, cfg ProbeConfig) (Profile, error) {
			n := calls.Add(1)
			if n == 1 {
				startedCh <- struct{}{}
				<-releaseCh
			}
			return Profile{
				Class:    ClassCone,
				PathKey:  resolvePathKey(cfg),
				ProbedAt: nowFn(),
			}, nil
		}),
	)

	// 1. Singleflight deduplication: 6 concurrent callers trigger exactly 1 Probe.
	var wg sync.WaitGroup
	results := make([]Profile, 6)
	errs := make([]error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = cache.GetOrProbe(context.Background(), ProbeConfig{})
		}(i)
	}
	<-startedCh
	time.Sleep(15 * time.Millisecond)
	close(releaseCh)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("singleflight probe count = %d, want 1", calls.Load())
	}
	for i := range results {
		if errs[i] != nil || results[i].Class != ClassCone {
			t.Fatalf("caller %d got prof=%+v err=%v", i, results[i], errs[i])
		}
	}

	// 2. Cache hit within 30-min TTL.
	advanceTime(29 * time.Minute)
	p2, err := cache.GetOrProbe(context.Background(), ProbeConfig{})
	if err != nil || p2.Class != ClassCone {
		t.Fatalf("cache hit failed: prof=%+v err=%v", p2, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected cache hit within TTL, got %d probes", calls.Load())
	}

	// 3. TTL expiry at 30 minutes triggers fresh probe.
	advanceTime(2 * time.Minute)
	if _, ok := cache.Get(p2.PathKey); ok {
		t.Fatal("expected cache.Get to miss after 30-min TTL expiry")
	}
	_, err = cache.GetOrProbe(context.Background(), ProbeConfig{})
	if err != nil {
		t.Fatalf("post-expiry GetOrProbe: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2nd probe after TTL expiry, got %d", calls.Load())
	}

	// 4. Network path change (Wi-Fi -> 5G) changes netpath.Path.Key() and misses cache!
	pathMu.Lock()
	currentPaths = []netpath.Path{
		{ID: "default", Name: "system default"},
		{ID: "interface:pdp_ip0", Name: "pdp_ip0", Addresses: []net.IPNet{*cellNet}},
	}
	pathMu.Unlock()

	pCell, err := cache.GetOrProbe(context.Background(), ProbeConfig{})
	if err != nil {
		t.Fatalf("path-change GetOrProbe: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("expected 3rd probe after path change, got %d", calls.Load())
	}
	if pCell.PathKey == p2.PathKey {
		t.Fatalf("expected different PathKey after network change: both %q", pCell.PathKey)
	}
}

func TestCacheInflightInvalidationDoesNotRepopulateStaleEntry(t *testing.T) {
	_, wifiNet, _ := net.ParseCIDR("192.168.1.20/24")
	path := &netpath.Path{ID: "interface:en0", Name: "en0", Addresses: []net.IPNet{*wifiNet}}

	var calls atomic.Int32
	firstStarted := make(chan struct{}, 1)
	releaseFirst := make(chan struct{})

	cache := NewCache(
		WithTTL(30*time.Minute),
		WithProbeFunc(func(_ context.Context, cfg ProbeConfig) (Profile, error) {
			n := calls.Add(1)
			if n == 1 {
				firstStarted <- struct{}{}
				<-releaseFirst
				return Profile{Class: ClassSym, PathKey: resolvePathKey(cfg)}, nil
			}
			return Profile{Class: ClassCone, PathKey: resolvePathKey(cfg)}, nil
		}),
	)

	// Pre-canceled context on cache miss must NOT launch a probe.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := cache.GetOrProbe(canceledCtx, ProbeConfig{Path: path}); err == nil {
		t.Fatal("expected canceled context to fail without probing")
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 probes on pre-canceled ctx, got %d", calls.Load())
	}

	// Start probe #1, invalidate while it is in flight, then release probe #1.
	firstDone := make(chan Profile, 1)
	go func() {
		p, err := cache.GetOrProbe(context.Background(), ProbeConfig{Path: path})
		if err != nil {
			t.Errorf("first GetOrProbe: %v", err)
			return
		}
		firstDone <- p
	}()

	<-firstStarted
	cache.Invalidate()
	close(releaseFirst)

	firstProf := <-firstDone
	if firstProf.Class != ClassSym {
		t.Fatalf("first probe class = %q, want ClassSym", firstProf.Class)
	}

	// Cache must NOT contain the stale pre-invalidation ClassSym result!
	if cached, ok := cache.Get(path.Key()); ok {
		t.Fatalf("stale in-flight probe repopulated cache after Invalidate: %+v", cached)
	}

	// Next GetOrProbe must run probe #2 and cache the fresh ClassCone result.
	fresh, err := cache.GetOrProbe(context.Background(), ProbeConfig{Path: path})
	if err != nil {
		t.Fatalf("second GetOrProbe: %v", err)
	}
	if fresh.Class != ClassCone || calls.Load() != 2 {
		t.Fatalf("fresh=%+v calls=%d, want ClassCone and 2 calls", fresh, calls.Load())
	}
}

type failingWritePacketConn struct {
	net.PacketConn
	writeErr error
}

func (f *failingWritePacketConn) WriteTo([]byte, net.Addr) (int, error) { return 0, f.writeErr }
func (f *failingWritePacketConn) ReadFrom([]byte) (int, net.Addr, error) {
	return 0, nil, net.ErrClosed
}
func (f *failingWritePacketConn) Close() error                       { return nil }
func (f *failingWritePacketConn) LocalAddr() net.Addr                { return &net.UDPAddr{IP: net.IPv6unspecified, Port: 12345} }
func (f *failingWritePacketConn) SetDeadline(time.Time) error        { return nil }
func (f *failingWritePacketConn) SetReadDeadline(time.Time) error    { return nil }
func (f *failingWritePacketConn) SetWriteDeadline(time.Time) error   { return nil }

func TestProbeDoesNotStallWhenAllSTUNWritesFailImmediately(t *testing.T) {
	start := time.Now()
	prof, err := Probe(context.Background(), ProbeConfig{
		Endpoints: []ProbeEndpoint{
			{PrimaryIP: netip.MustParseAddr("192.0.2.1"), PrimaryPort: 3478},
			{PrimaryIP: netip.MustParseAddr("192.0.2.2"), PrimaryPort: 3478},
		},
		IPv6Endpoints: []ProbeEndpoint{
			{PrimaryIP: netip.MustParseAddr("2001:db8::1"), PrimaryPort: 3478},
		},
		Timeout: 2 * time.Second,
		OpenUDP: func(_ context.Context, _ string) (net.PacketConn, error) {
			return &failingWritePacketConn{writeErr: net.ErrClosed}, nil
		},
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if prof.Class != ClassBlocked || prof.IPv6Verified {
		t.Fatalf("prof = %+v, want ClassBlocked and IPv6Verified=false", prof)
	}
	if elapsed > 250*time.Millisecond {
		t.Fatalf("Probe stalled %v on immediate WriteTo failure, want fast return", elapsed)
	}
}

func TestPredictTruthTable(t *testing.T) {
	cases := []struct {
		name   string
		local  Profile
		remote Profile
		want   Prediction
	}{
		{"open<->open", Profile{Class: ClassOpen}, Profile{Class: ClassOpen}, PredYes},
		{"open<->cone", Profile{Class: ClassOpen}, Profile{Class: ClassCone}, PredYes},
		{"open<->port", Profile{Class: ClassOpen}, Profile{Class: ClassPort}, PredYes},
		{"open<->sym", Profile{Class: ClassOpen}, Profile{Class: ClassSym}, PredYes},
		{"cone<->cone", Profile{Class: ClassCone}, Profile{Class: ClassCone}, PredYes},
		{"cone<->port", Profile{Class: ClassCone}, Profile{Class: ClassPort}, PredYes},
		{"cone<->sym", Profile{Class: ClassCone}, Profile{Class: ClassSym}, PredYes},
		{"port<->port", Profile{Class: ClassPort}, Profile{Class: ClassPort}, PredYes},
		{"port<->sym", Profile{Class: ClassPort}, Profile{Class: ClassSym}, PredMaybe},
		{"sym<->port", Profile{Class: ClassSym}, Profile{Class: ClassPort}, PredMaybe},
		{"sym<->sym no IPv6", Profile{Class: ClassSym}, Profile{Class: ClassSym}, PredNo},
		{"sym<->sym one-sided IPv6", Profile{Class: ClassSym, HasGlobalIPv6: true}, Profile{Class: ClassSym}, PredNo},
		{"sym<->sym unverified dual IPv6 -> PredMaybe", Profile{Class: ClassSym, HasGlobalIPv6: true}, Profile{Class: ClassSym, HasGlobalIPv6: true}, PredMaybe},
		{"sym<->sym verified dual IPv6 -> PredYes", Profile{Class: ClassSym, HasGlobalIPv6: true, IPv6Verified: true}, Profile{Class: ClassSym, HasGlobalIPv6: true, IPv6Verified: true}, PredYes},
		{"sym<->sym mixed verified/unverified IPv6 -> PredMaybe", Profile{Class: ClassSym, HasGlobalIPv6: true, IPv6Verified: true}, Profile{Class: ClassSym, HasGlobalIPv6: true, IPv6Verified: false}, PredMaybe},
		{"blocked<->open -> PredNo", Profile{Class: ClassBlocked}, Profile{Class: ClassOpen}, PredNo},
		{"cone<->blocked -> PredNo", Profile{Class: ClassCone}, Profile{Class: ClassBlocked}, PredNo},
		{"blocked<->blocked -> PredNo", Profile{Class: ClassBlocked}, Profile{Class: ClassBlocked}, PredNo},
		{"blocked<->blocked unverified IPv6 -> PredNo", Profile{Class: ClassBlocked, HasGlobalIPv6: true}, Profile{Class: ClassBlocked, HasGlobalIPv6: true}, PredNo},
		{"blocked IPv4 + verified dual IPv6 -> PredYes", Profile{Class: ClassBlocked, HasGlobalIPv6: true, IPv6Verified: true}, Profile{Class: ClassBlocked, HasGlobalIPv6: true, IPv6Verified: true}, PredYes},
		{"unknown<->cone -> PredMaybe", Profile{Class: ClassUnknown}, Profile{Class: ClassCone}, PredMaybe},
		{"cone<->unknown -> PredMaybe", Profile{Class: ClassCone}, Profile{Class: ClassUnknown}, PredMaybe},
		{"unknown<->sym -> PredMaybe", Profile{Class: ClassUnknown}, Profile{Class: ClassSym}, PredMaybe},
		{"unknown<->blocked -> PredNo", Profile{Class: ClassUnknown}, Profile{Class: ClassBlocked}, PredNo},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Predict(tc.local, tc.remote); got != tc.want {
				t.Fatalf("Predict(%+v, %+v) = %q, want %q", tc.local, tc.remote, got, tc.want)
			}
		})
	}
}
