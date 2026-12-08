// Package natprofile implements multi-IP NAT preflight classification, padded
// /FT filtering probes, dual-endpoint P2P prediction, and 30-minute caching
// keyed by netpath.Path.Key().
//
// All network interface discovery and socket binding go strictly through
// shared/netpath (never /proc/net/route or net.Interfaces directly).
package natprofile

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/anytty/anytty/shared/netpath"
	"github.com/pion/stun/v3"
)

const (
	// DefaultProbeTimeout bounds each STUN or /FT probe phase.
	DefaultProbeTimeout = 1500 * time.Millisecond

	// FTRequestSize is the fixed zero-padded size of /FT filtering requests to
	// guarantee zero UDP reflection amplification (len(/F1) + len(/F2) <= 64B).
	FTRequestSize = 64

	ftNonceBytes            = 8
	probeReadBufferSize     = 2048
	probeRetransmitFraction = 3
)

// NATClass classifies the local host's NAT mapping and filtering behavior.
type NATClass string

const (
	ClassUnknown NATClass = "unknown"
	ClassOpen    NATClass = "open"
	ClassCone    NATClass = "cone"
	ClassPort    NATClass = "port"
	ClassSym     NATClass = "sym"
	ClassBlocked NATClass = "blocked"
)

func (c NATClass) String() string { return string(c) }

// Prediction estimates whether two endpoints can establish direct UDP P2P.
type Prediction string

const (
	PredYes   Prediction = "yes"
	PredMaybe Prediction = "maybe"
	PredNo    Prediction = "no"
)

func (p Prediction) String() string { return string(p) }

// Profile holds a cached or freshly probed NAT classification snapshot.
type Profile struct {
	Class         NATClass
	MappedAddr    netip.AddrPort
	HasGlobalIPv6 bool
	IPv6Verified  bool
	PathKey       string
	ProbedAt      time.Time
}

// ProbeEndpoint describes one public literal-IP Edge probe endpoint.
// AltPort == 0 indicates that the alternate-port /FT filter probe is not
// available on this endpoint.
type ProbeEndpoint struct {
	PrimaryIP   netip.Addr
	PrimaryPort uint16
	AltPort     uint16
}

// ProbeConfig configures a NAT preflight probe.
type ProbeConfig struct {
	// Endpoints are public literal-IP IPv4 probe endpoints. At least two
	// distinct PrimaryIP values are required to classify EIM vs ADM/APDM.
	Endpoints []ProbeEndpoint

	// IPv6Endpoints are optional public literal-IP IPv6 STUN endpoints used to
	// verify real end-to-end IPv6 UDP reachability (sets IPv6Verified).
	IPv6Endpoints []ProbeEndpoint

	// Path optionally pins the probe to a specific netpath.Path. When nil,
	// Probe queries netpath.Paths() to select the active path key, local IPs,
	// and socket binder.
	Path *netpath.Path

	// OpenUDP optionally overrides UDP socket creation (used by tests with
	// nattest virtual networks). network is "udp4" or "udp6".
	OpenUDP func(ctx context.Context, network string) (net.PacketConn, error)

	// Timeout bounds individual probe phases (default 1500ms).
	Timeout time.Duration

	// Now optionally overrides time.Now for deterministic tests.
	Now func() time.Time
}

// ActivePathKey derives a deterministic cache key from netpath.Paths() using
// netpath.Path.Key(). Non-default physical paths take precedence over virtual
// or fallback default entries.
func ActivePathKey(paths []netpath.Path) string {
	if len(paths) == 0 {
		return "default//"
	}
	var physical []string
	var nonDefault []string
	var fallback string
	for _, p := range paths {
		key := p.Key()
		if p.ID == "default" {
			if fallback == "" {
				fallback = key
			}
			continue
		}
		nonDefault = append(nonDefault, key)
		if !p.Virtual {
			physical = append(physical, key)
		}
	}
	if len(physical) > 0 {
		return strings.Join(physical, "|")
	}
	if len(nonDefault) > 0 {
		return strings.Join(nonDefault, "|")
	}
	if fallback != "" {
		return fallback
	}
	return paths[0].Key()
}

// Predict evaluates whether direct UDP hole-punching between local and remote
// is expected to succeed.
func Predict(local, remote Profile) Prediction {
	// Verified dual-stack IPv6 UDP reachability always allows direct P2P.
	if local.IPv6Verified && remote.IPv6Verified {
		return PredYes
	}
	if local.Class == ClassBlocked || remote.Class == ClassBlocked {
		return PredNo
	}
	if local.Class == ClassUnknown || remote.Class == ClassUnknown ||
		local.Class == "" || remote.Class == "" {
		return PredMaybe
	}

	ipv4Pred := predictIPv4(local.Class, remote.Class)
	if ipv4Pred == PredNo && local.HasGlobalIPv6 && remote.HasGlobalIPv6 {
		// Unverified dual IPv6 is downgraded to PredMaybe because residential
		// routers and campus networks frequently filter inbound IPv6 UDP.
		return PredMaybe
	}
	return ipv4Pred
}

func predictIPv4(a, b NATClass) Prediction {
	if a == ClassBlocked || b == ClassBlocked {
		return PredNo
	}
	if a == ClassUnknown || b == ClassUnknown {
		return PredMaybe
	}
	if a == ClassOpen || b == ClassOpen || a == ClassCone || b == ClassCone {
		return PredYes
	}
	if a == ClassPort && b == ClassPort {
		return PredYes
	}
	if (a == ClassPort && b == ClassSym) || (a == ClassSym && b == ClassPort) {
		return PredMaybe
	}
	if a == ClassSym && b == ClassSym {
		return PredNo
	}
	return PredMaybe
}

// Probe runs multi-IP STUN mapping classification, padded /FT filtering
// classification, and optional IPv6 STUN verification.
func Probe(ctx context.Context, cfg ProbeConfig) (Profile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultProbeTimeout
	}

	var (
		paths     []netpath.Path
		boundPath *netpath.Path
	)
	if cfg.Path != nil {
		p := *cfg.Path
		paths = []netpath.Path{p}
		boundPath = &p
	} else {
		paths = netpath.Paths()
		boundPath = selectBindPath(paths)
	}

	localPublicV4, hasGlobalV6 := inspectPathAddresses(paths)
	profile := Profile{
		Class:         ClassUnknown,
		HasGlobalIPv6: hasGlobalV6,
		PathKey:       ActivePathKey(paths),
		ProbedAt:      nowFn(),
	}

	openUDP := cfg.OpenUDP
	if openUDP == nil {
		openUDP = func(callCtx context.Context, network string) (net.PacketConn, error) {
			var lc net.ListenConfig
			if boundPath != nil && boundPath.Bind != nil {
				lc.Control = boundPath.Control
			}
			pc, err := lc.ListenPacket(callCtx, network, ":0")
			if err != nil {
				return nil, err
			}
			if uc, ok := pc.(*net.UDPConn); ok {
				netpath.TuneUDPBuffers(uc)
				netpath.DisableUDPConnReset(uc)
			}
			return pc, nil
		}
	}

	// 1. Optional IPv6 STUN verification (only sets IPv6Verified on real RTT success).
	if len(cfg.IPv6Endpoints) > 0 {
		if probeIPv6STUN(ctx, openUDP, cfg.IPv6Endpoints, timeout) {
			profile.HasGlobalIPv6 = true
			profile.IPv6Verified = true
		}
	}

	// 2. Mapping detection across >= 2 distinct public literal IPv4 endpoints
	// using a SINGLE local UDP socket (catches both ADM and APDM!).
	v4Distinct := distinctEndpoints(cfg.Endpoints, false)
	if len(v4Distinct) == 0 {
		profile.ProbedAt = nowFn()
		return profile, nil
	}

	mapConn, err := openUDP(ctx, "udp4")
	if err != nil {
		if ctx.Err() != nil {
			return profile, ctx.Err()
		}
		profile.Class = ClassBlocked
		profile.ProbedAt = nowFn()
		return profile, nil
	}
	socketLocalIP := localIPFromPacketConn(mapConn)
	responses := queryMultiIPSTUN(ctx, mapConn, v4Distinct, timeout)
	_ = mapConn.Close()

	if err := ctx.Err(); err != nil && len(responses) == 0 {
		return profile, err
	}

	if len(responses) == 0 {
		profile.Class = ClassBlocked
		profile.ProbedAt = nowFn()
		return profile, nil
	}

	// Pick deterministic first mapped address from endpoint order.
	var firstMapped netip.AddrPort
	for _, ep := range v4Distinct {
		if m, ok := responses[ep.PrimaryIP.Unmap()]; ok {
			firstMapped = m
			break
		}
	}
	profile.MappedAddr = firstMapped

	// Never classify EIM from fewer than 2 distinct public IPs (cannot rule out ADM!).
	if len(responses) < 2 {
		profile.Class = ClassUnknown
		profile.ProbedAt = nowFn()
		return profile, nil
	}

	for _, mapped := range responses {
		if mapped != firstMapped {
			profile.Class = ClassSym
			profile.ProbedAt = nowFn()
			return profile, nil
		}
	}

	// EIM confirmed across >= 2 distinct public IPs. Check ClassOpen (mapped IP
	// is a non-private public IP matching a local host/socket address).
	if isPublicUnicast(firstMapped.Addr()) &&
		(firstMapped.Addr() == socketLocalIP || localPublicV4[firstMapped.Addr()]) {
		profile.Class = ClassOpen
		profile.ProbedAt = nowFn()
		return profile, nil
	}

	// 3. Filtering detection using a dedicated fresh UDP socket and padded /FT.
	ftEndpoint, hasAlt := selectAltPortEndpoint(cfg.Endpoints, false)
	if !hasAlt {
		profile.Class = ClassUnknown
		profile.ProbedAt = nowFn()
		return profile, nil
	}

	ftConn, err := openUDP(ctx, "udp4")
	if err != nil {
		if ctx.Err() != nil {
			return profile, ctx.Err()
		}
		profile.Class = ClassUnknown
		profile.ProbedAt = nowFn()
		return profile, nil
	}
	gotF1, gotF2 := probeFilteringFT(ctx, ftConn, ftEndpoint, timeout)
	_ = ftConn.Close()

	switch {
	case gotF2:
		// Received /F2 from AltPort (with or without /F1) -> EIM+EIF or EIM+ADF.
		profile.Class = ClassCone
	case gotF1:
		// Received only /F1 from PrimaryPort -> EIM+APDF.
		profile.Class = ClassPort
	default:
		// STUN succeeded but neither /F1 nor /F2 arrived -> alt-port /FT probe
		// unavailable or unsupported; NEVER misclassify as ClassSym/ClassBlocked.
		profile.Class = ClassUnknown
	}
	profile.ProbedAt = nowFn()
	return profile, nil
}

func distinctEndpoints(endpoints []ProbeEndpoint, wantV6 bool) []ProbeEndpoint {
	seen := make(map[netip.Addr]struct{}, len(endpoints))
	out := make([]ProbeEndpoint, 0, len(endpoints))
	for _, ep := range endpoints {
		if !ep.PrimaryIP.IsValid() || ep.PrimaryPort == 0 {
			continue
		}
		ip := ep.PrimaryIP.Unmap()
		if ip.Is6() != wantV6 {
			continue
		}
		if _, dup := seen[ip]; dup {
			continue
		}
		seen[ip] = struct{}{}
		ep.PrimaryIP = ip
		out = append(out, ep)
	}
	return out
}

func selectAltPortEndpoint(endpoints []ProbeEndpoint, wantV6 bool) (ProbeEndpoint, bool) {
	for _, ep := range endpoints {
		if !ep.PrimaryIP.IsValid() || ep.PrimaryPort == 0 || ep.AltPort == 0 || ep.AltPort == ep.PrimaryPort {
			continue
		}
		ip := ep.PrimaryIP.Unmap()
		if ip.Is6() != wantV6 {
			continue
		}
		ep.PrimaryIP = ip
		return ep, true
	}
	return ProbeEndpoint{}, false
}

func queryMultiIPSTUN(
	ctx context.Context,
	pc net.PacketConn,
	endpoints []ProbeEndpoint,
	timeout time.Duration,
) map[netip.Addr]netip.AddrPort {
	type pendingReq struct {
		ep  ProbeEndpoint
		raw []byte
		dst *net.UDPAddr
	}
	byTxID := make(map[[stun.TransactionIDSize]byte]netip.Addr, len(endpoints))
	reqs := make([]pendingReq, 0, len(endpoints))
	for _, ep := range endpoints {
		msg, err := stun.Build(stun.TransactionID, stun.BindingRequest)
		if err != nil {
			continue
		}
		byTxID[msg.TransactionID] = ep.PrimaryIP
		reqs = append(reqs, pendingReq{
			ep:  ep,
			raw: msg.Raw,
			dst: net.UDPAddrFromAddrPort(netip.AddrPortFrom(ep.PrimaryIP, ep.PrimaryPort)),
		})
	}
	if len(reqs) == 0 {
		return nil
	}

	results := make(map[netip.Addr]netip.AddrPort, len(reqs))
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	watchDone := make(chan struct{})
	stopWatch := context.AfterFunc(ctx, func() {
		defer close(watchDone)
		_ = pc.SetReadDeadline(time.Unix(1, 0))
	})
	defer func() {
		if !stopWatch() {
			<-watchDone
		}
		_ = pc.SetReadDeadline(time.Time{})
	}()

	sendPending := func() int {
		sent := 0
		for _, r := range reqs {
			if _, done := results[r.ep.PrimaryIP]; done {
				continue
			}
			if _, err := pc.WriteTo(r.raw, r.dst); err == nil {
				sent++
			}
		}
		return sent
	}

	retransmitEvery := timeout / probeRetransmitFraction
	if retransmitEvery < 50*time.Millisecond {
		retransmitEvery = 50 * time.Millisecond
	}
	if sendPending() == 0 {
		// All sends failed immediately (e.g. ENETUNREACH on an IPv4-only host
		// probing IPv6 STUN); avoid stalling for the full timeout.
		return nil
	}
	nextRetransmit := time.Now().Add(retransmitEvery)

	buf := make([]byte, probeReadBufferSize)
	for len(results) < len(reqs) {
		if ctx.Err() != nil {
			break
		}
		now := time.Now()
		if !now.Before(deadline) {
			break
		}
		step := deadline
		if nextRetransmit.Before(step) {
			step = nextRetransmit
		}
		if err := pc.SetReadDeadline(step); err != nil {
			break
		}

		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			if isTransientReadError(err) {
				continue
			}
			var netErr net.Error
			if errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
				now = time.Now()
				if !now.Before(deadline) {
					break
				}
				if !now.Before(nextRetransmit) {
					sendPending()
					nextRetransmit = now.Add(retransmitEvery)
				}
				continue
			}
			break
		}

		ip, mapped, ok := decodeSTUNBindingResponse(buf[:n], byTxID)
		if !ok {
			continue
		}
		results[ip] = mapped
	}
	return results
}

func probeIPv6STUN(
	ctx context.Context,
	openUDP func(context.Context, string) (net.PacketConn, error),
	endpoints []ProbeEndpoint,
	timeout time.Duration,
) bool {
	v6Distinct := distinctEndpoints(endpoints, true)
	if len(v6Distinct) == 0 {
		return false
	}
	pc, err := openUDP(ctx, "udp6")
	if err != nil {
		return false
	}
	defer pc.Close()

	results := queryMultiIPSTUN(ctx, pc, v6Distinct, timeout)
	for _, mapped := range results {
		if mapped.IsValid() && mapped.Addr().Is6() {
			return true
		}
	}
	return false
}

// BuildFTRequest constructs a 64-byte zero-padded "/FT <hex-nonce>" probe
// request to guarantee zero UDP reflection amplification.
func BuildFTRequest(nonceHex []byte) [FTRequestSize]byte {
	var req [FTRequestSize]byte
	copy(req[0:4], "/FT ")
	copy(req[4:], nonceHex)
	return req
}

func probeFilteringFT(
	ctx context.Context,
	pc net.PacketConn,
	ep ProbeEndpoint,
	timeout time.Duration,
) (gotF1, gotF2 bool) {
	var nonceRaw [ftNonceBytes]byte
	if _, err := rand.Read(nonceRaw[:]); err != nil {
		return false, false
	}
	nonceHex := []byte(hex.EncodeToString(nonceRaw[:]))
	req := BuildFTRequest(nonceHex)

	primaryDst := net.UDPAddrFromAddrPort(netip.AddrPortFrom(ep.PrimaryIP, ep.PrimaryPort))
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	watchDone := make(chan struct{})
	stopWatch := context.AfterFunc(ctx, func() {
		defer close(watchDone)
		_ = pc.SetReadDeadline(time.Unix(1, 0))
	})
	defer func() {
		if !stopWatch() {
			<-watchDone
		}
		_ = pc.SetReadDeadline(time.Time{})
	}()

	retransmitEvery := timeout / probeRetransmitFraction
	if retransmitEvery < 50*time.Millisecond {
		retransmitEvery = 50 * time.Millisecond
	}

	sentAt := time.Now()
	if _, err := pc.WriteTo(req[:], primaryDst); err != nil {
		return false, false
	}
	nextRetransmit := sentAt.Add(retransmitEvery)

	buf := make([]byte, probeReadBufferSize)
	for !(gotF1 && gotF2) {
		if ctx.Err() != nil {
			break
		}
		now := time.Now()
		if !now.Before(deadline) {
			break
		}
		step := deadline
		if !gotF1 && nextRetransmit.Before(step) {
			step = nextRetransmit
		}
		if err := pc.SetReadDeadline(step); err != nil {
			break
		}

		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			if isTransientReadError(err) {
				continue
			}
			var netErr net.Error
			if errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
				now = time.Now()
				if !now.Before(deadline) {
					break
				}
				if !gotF1 && !now.Before(nextRetransmit) {
					sentAt = now
					_, _ = pc.WriteTo(req[:], primaryDst)
					nextRetransmit = now.Add(retransmitEvery)
				}
				continue
			}
			break
		}

		fromAP, ok := addrPortFromNetAddr(from)
		if !ok || fromAP.Addr() != ep.PrimaryIP {
			continue
		}
		pkt := buf[:n]
		if fromAP.Port() == ep.PrimaryPort && matchFTReply(pkt, "/F1", nonceHex) {
			if !gotF1 {
				gotF1 = true
				// Once /F1 arrives, /F2 was sent simultaneously by the server.
				// Bound the remaining wait for /F2 so APDF NATs classify quickly
				// while tolerating high RTT paths.
				f1RTT := time.Since(sentAt)
				grace := 2 * f1RTT
				if grace < 150*time.Millisecond {
					grace = 150 * time.Millisecond
				}
				f2Deadline := time.Now().Add(grace)
				if f2Deadline.Before(deadline) {
					deadline = f2Deadline
				}
			}
			continue
		}
		if fromAP.Port() == ep.AltPort && matchFTReply(pkt, "/F2", nonceHex) {
			gotF2 = true
		}
	}
	return gotF1, gotF2
}

func matchFTReply(pkt []byte, prefix string, nonceHex []byte) bool {
	if len(pkt) < len(prefix)+len(nonceHex) || !bytes.HasPrefix(pkt, []byte(prefix)) {
		return false
	}
	rest := bytes.TrimRight(pkt[len(prefix):], "\x00")
	rest = bytes.TrimLeft(rest, " ")
	return bytes.Equal(rest, nonceHex)
}

func decodeSTUNBindingResponse(
	raw []byte,
	byTxID map[[stun.TransactionIDSize]byte]netip.Addr,
) (netip.Addr, netip.AddrPort, bool) {
	if len(raw) < 20 {
		return netip.Addr{}, netip.AddrPort{}, false
	}
	msg := &stun.Message{Raw: append([]byte(nil), raw...)}
	if err := msg.Decode(); err != nil {
		return netip.Addr{}, netip.AddrPort{}, false
	}
	if msg.Type != stun.BindingSuccess {
		return netip.Addr{}, netip.AddrPort{}, false
	}
	epIP, ok := byTxID[msg.TransactionID]
	if !ok {
		return netip.Addr{}, netip.AddrPort{}, false
	}
	var xorAddr stun.XORMappedAddress
	if err := xorAddr.GetFrom(msg); err == nil {
		if ip, valid := netip.AddrFromSlice(xorAddr.IP); valid && xorAddr.Port > 0 && xorAddr.Port <= 65535 {
			return epIP, netip.AddrPortFrom(ip.Unmap(), uint16(xorAddr.Port)), true
		}
	}
	var mappedAddr stun.MappedAddress
	if err := mappedAddr.GetFrom(msg); err == nil {
		if ip, valid := netip.AddrFromSlice(mappedAddr.IP); valid && mappedAddr.Port > 0 && mappedAddr.Port <= 65535 {
			return epIP, netip.AddrPortFrom(ip.Unmap(), uint16(mappedAddr.Port)), true
		}
	}
	return netip.Addr{}, netip.AddrPort{}, false
}

func selectBindPath(paths []netpath.Path) *netpath.Path {
	for i := range paths {
		if paths[i].ID != "default" && !paths[i].Virtual && paths[i].Bind != nil {
			p := paths[i]
			return &p
		}
	}
	for i := range paths {
		if paths[i].ID == "default" {
			p := paths[i]
			return &p
		}
	}
	return nil
}

func inspectPathAddresses(paths []netpath.Path) (localPublicV4 map[netip.Addr]bool, hasGlobalV6 bool) {
	localPublicV4 = make(map[netip.Addr]bool)
	for _, p := range paths {
		if p.Virtual {
			continue
		}
		for _, ipNet := range p.Addresses {
			addr, ok := netip.AddrFromSlice(ipNet.IP)
			if !ok {
				continue
			}
			addr = addr.Unmap()
			if !isPublicUnicast(addr) {
				continue
			}
			if addr.Is4() {
				localPublicV4[addr] = true
			} else if addr.Is6() {
				hasGlobalV6 = true
			}
		}
	}
	return localPublicV4, hasGlobalV6
}

func isPublicUnicast(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || netpath.IsFakeIP(addr) {
		return false
	}
	// RFC 6598 Shared Address Space (100.64.0.0/10) is CGNAT private.
	if addr.Is4() {
		b := addr.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return false
		}
	}
	return true
}

func localIPFromPacketConn(pc net.PacketConn) netip.Addr {
	if pc == nil || pc.LocalAddr() == nil {
		return netip.Addr{}
	}
	ap, ok := addrPortFromNetAddr(pc.LocalAddr())
	if !ok {
		return netip.Addr{}
	}
	return ap.Addr()
}

func addrPortFromNetAddr(addr net.Addr) (netip.AddrPort, bool) {
	if addr == nil {
		return netip.AddrPort{}, false
	}
	if udpAddr, ok := addr.(*net.UDPAddr); ok {
		if udpAddr == nil || udpAddr.Port <= 0 || udpAddr.Port > 65535 {
			return netip.AddrPort{}, false
		}
		ip, valid := netip.AddrFromSlice(udpAddr.IP)
		if !valid {
			return netip.AddrPort{}, false
		}
		return netip.AddrPortFrom(ip.Unmap(), uint16(udpAddr.Port)), true
	}
	ap, err := netip.ParseAddrPort(addr.String())
	if err != nil || ap.Port() == 0 {
		return netip.AddrPort{}, false
	}
	return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()), true
}
