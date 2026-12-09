package cloud

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	cloudprotocol "github.com/anytty/anytty/access/transport/protocol"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/netpath"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/udppunch"
	"github.com/anytty/anytty/shared/transport/udprelay"
)

const (
	daemonPunchSTUNTimeout         = 900 * time.Millisecond
	daemonPunchLoopbackSTUNTimeout = 250 * time.Millisecond
	daemonPunchTimeout             = 15 * time.Second
	daemonPunchQUICAcceptTimeout   = 10 * time.Second
	daemonPunchCertLifetime        = 6 * 24 * time.Hour
	maxDaemonPunchCandidates       = 32
	defaultRelayInitialBitrateCap  = int64(5_000_000)
)

func (runtime *Runtime) punchQUICCert() (tls.Certificate, error) {
	now := runtime.now()
	runtime.punchCertMu.Lock()
	defer runtime.punchCertMu.Unlock()
	if len(runtime.punchCert.Certificate) > 0 && now.Before(runtime.punchCertExpiresAt) {
		return runtime.punchCert, nil
	}
	cert, err := quictransport.GenerateSelfSignedCert()
	if err != nil {
		return tls.Certificate{}, err
	}
	runtime.punchCert = cert
	runtime.punchCertExpiresAt = now.Add(daemonPunchCertLifetime)
	return cert, nil
}

func (runtime *Runtime) answerPunchOffer(
	ctx context.Context,
	offer *cloudv1.AgentOffer,
	peers *sync.WaitGroup,
	reject func(code, message string) *cloudv1.AgentEvent,
) *cloudv1.AgentEvent {
	if runtime.config.DisableQUICPunch {
		return reject("PUNCH_UNSUPPORTED", "pool does not support QUIC punch transport")
	}
	punch := offer.GetPunchOffer()
	if punch == nil || punch.GetTransport() != cloudprotocol.CloudTransportQUICPunchV1 {
		return reject("PUNCH_INVALID", "unsupported Cloud punch transport")
	}
	c2dToken, d2cToken, err := parsePunchTokens(punch.GetClientToDaemonToken(), punch.GetDaemonToClientToken())
	if err != nil {
		return reject("PUNCH_INVALID", err.Error())
	}
	remoteCandidates, hasPrivateCandidate, hasLoopbackCandidate, err := parseRemotePunchCandidates(punch.GetCandidates())
	if err != nil {
		return reject("PUNCH_INVALID", err.Error())
	}
	cert, err := runtime.punchQUICCert()
	if err != nil {
		return reject("ANSWER_FAILED", "pool could not prepare QUIC certificate")
	}
	sessionCtx, session, admissionErr := runtime.beginCloudSession(ctx, offer.GetSessionId(), peers)
	if admissionErr != nil {
		return reject("DAEMON_UNAVAILABLE", admissionErr.Error())
	}

	onPeerClosed := runtime.config.OnPeerClosed
	onSessionStart := runtime.config.OnSessionStart
	onSessionError := runtime.config.OnSessionError
	sessionHandler := runtime.config.SessionHandler
	var peerClosed sync.Once
	finish := func() {
		runtime.finishCloudSession(offer.GetSessionId(), session, peers)
		if onPeerClosed != nil {
			onPeerClosed()
		}
	}

	locator := runtime.currentEdgeLocator()
	edgeNet := runtime.currentEdgeNetwork()
	allowLoopback := hasLoopbackCandidate || edgeLocatorIsLoopback(locator)
	gathered, gatherErr := gatherDaemonPunchSockets(sessionCtx, offer, locator, edgeNet, allowLoopback)
	if gatherErr != nil || len(gathered.sockets) == 0 || len(gathered.wireCandidates) == 0 {
		for _, sock := range gathered.sockets {
			if sock.Conn != nil {
				_ = sock.Conn.Close()
			}
		}
		peerClosed.Do(finish)
		return reject("ANSWER_FAILED", "pool could not gather UDP punch candidates")
	}

	if runtime.config.Logger != nil {
		localV4Count, localV6Count := countWireCandidateFamilies(gathered.wireCandidates)
		remoteV4Count, remoteV6Count := countPunchCandidateFamilies(remoteCandidates)
		runtime.config.Logger.Info("AnyTTY Cloud QUIC punch started",
			"daemon_id", runtime.currentRecord().DaemonID,
			"local_v4", localV4Count,
			"local_v6", localV6Count,
			"remote_v4", remoteV4Count,
			"remote_v6", remoteV6Count,
			"has_global_v6", gathered.natHint != nil && gathered.natHint.GetHasGlobalIpv6(),
		)
	}

	// Start non-controlling UDP hole-punching concurrently BEFORE returning
	// AgentAnswer so Daemon and Client punch simultaneously as soon as Edge
	// delivers EdgeAnswer.
	go func() {
		defer peerClosed.Do(finish)

		punchCtx, cancelPunch := context.WithTimeout(sessionCtx, daemonPunchTimeout)
		punchRes, punchErr := udppunch.Punch(punchCtx, udppunch.Config{
			Controlling:         false,
			Sockets:             gathered.sockets,
			Candidates:          remoteCandidates,
			SendToken:           d2cToken,
			RecvToken:           c2dToken,
			AllowPrivateLearned: hasPrivateCandidate,
			CloseUnusedConns:    true,
		})
		cancelPunch()
		if punchErr != nil {
			if runtime.config.Logger != nil {
				runtime.config.Logger.Info("AnyTTY Cloud QUIC punch failed",
					"daemon_id", runtime.currentRecord().DaemonID,
					"error", punchErr,
				)
			}
			for _, sock := range gathered.sockets {
				if sock.Conn != nil {
					_ = sock.Conn.Close()
				}
			}
			if onSessionError != nil && sessionCtx.Err() == nil {
				onSessionError(punchErr)
			}
			return
		}
		if runtime.config.Logger != nil {
			runtime.config.Logger.Info("AnyTTY Cloud QUIC punch succeeded",
				"daemon_id", runtime.currentRecord().DaemonID,
				"is_ipv6", punchRes.IsIPv6,
				"is_lan", punchRes.IsLAN,
				"rtt_ms", punchRes.RTT.Milliseconds(),
			)
		}

		onNonQUIC := func(payload []byte, from net.Addr, reply func([]byte, net.Addr) error) {
			pkt, ok := udppunch.DecodePacket(payload)
			if !ok || !pkt.Token.Equal(c2dToken) {
				return
			}
			if pkt.Kind == udppunch.PacketProbe {
				if ack, encErr := udppunch.EncodePacket(udppunch.Packet{
					Kind:    udppunch.PacketAck,
					Version: udppunch.ProtocolVersion,
					Token:   d2cToken,
					ProbeID: pkt.ProbeID,
				}); encErr == nil {
					_ = reply(ack[:], from)
				}
			}
		}

		acceptCtx, cancelAccept := context.WithTimeout(sessionCtx, daemonPunchQUICAcceptTimeout)
		quicSession, listenErr := quictransport.ListenSinglePacketConn(acceptCtx, punchRes.Conn, cert, quictransport.PacketConnListenConfig{
			CloseConnOnClose: true,
			OnNonQUICPacket:  onNonQUIC,
		})
		cancelAccept()
		if listenErr != nil {
			if onSessionError != nil && sessionCtx.Err() == nil {
				onSessionError(listenErr)
			}
			return
		}

		if onSessionStart != nil {
			onSessionStart()
		}

		serveDone := make(chan struct{})
		watchDone := make(chan struct{})
		go func() {
			defer close(watchDone)
			select {
			case <-sessionCtx.Done():
				_ = quicSession.Close()
			case <-serveDone:
			}
		}()

		serveErr := sessionHandler.ServeSession(sessionCtx, quicSession)
		close(serveDone)
		_ = quicSession.Close()
		<-watchDone
		if serveErr != nil && onSessionError != nil && sessionCtx.Err() == nil {
			onSessionError(serveErr)
		}
	}()

	return &cloudv1.AgentEvent{
		Payload: &cloudv1.AgentEvent_Answer{
			Answer: &cloudv1.AgentAnswer{
				CorrelationId: offer.GetCorrelationId(),
				SessionId:     offer.GetSessionId(),
				PunchAnswer: &cloudv1.CloudPunchAnswer{
					Transport:  cloudprotocol.CloudTransportQUICPunchV1,
					Candidates: gathered.wireCandidates,
					NatProfile: gathered.natHint,
				},
			},
		},
	}
}

func (runtime *Runtime) answerQUICRelayOffer(
	ctx context.Context,
	offer *cloudv1.AgentOffer,
	peers *sync.WaitGroup,
	reject func(code, message string) *cloudv1.AgentEvent,
) *cloudv1.AgentEvent {
	relayCfg := offer.GetQuicRelay()
	if relayCfg == nil {
		return reject("RELAY_INVALID", "Edge supplied empty QUIC relay config")
	}
	relayAP, err := parseLiteralRelayEndpoint(relayCfg.GetEndpoint())
	if err != nil {
		return reject("RELAY_INVALID", err.Error())
	}
	daemonToken, err := parseRelayToken(relayCfg.GetDaemonToken())
	if err != nil {
		return reject("RELAY_INVALID", err.Error())
	}
	cert, err := runtime.punchQUICCert()
	if err != nil {
		return reject("ANSWER_FAILED", "pool could not prepare QUIC certificate")
	}
	sessionCtx, session, admissionErr := runtime.beginCloudSession(ctx, offer.GetSessionId(), peers)
	if admissionErr != nil {
		return reject("DAEMON_UNAVAILABLE", admissionErr.Error())
	}

	onPeerClosed := runtime.config.OnPeerClosed
	onSessionStart := runtime.config.OnSessionStart
	onSessionError := runtime.config.OnSessionError
	sessionHandler := runtime.config.SessionHandler
	var peerClosed sync.Once
	finish := func() {
		runtime.finishCloudSession(offer.GetSessionId(), session, peers)
		if onPeerClosed != nil {
			onPeerClosed()
		}
	}

	network := "udp4"
	if relayAP.Addr().Is6() {
		network = "udp6"
	}
	allowLoopback := relayAP.Addr().IsLoopback() || edgeLocatorIsLoopback(runtime.currentEdgeLocator())
	var dialer net.Dialer
	if !allowLoopback {
		if boundPath := selectPhysicalBindPathForFamily(netpath.Paths(), relayAP.Addr().Is6()); boundPath != nil && boundPath.Bind != nil {
			dialer.Control = boundPath.Control
		}
	}
	rawConn, err := dialer.DialContext(sessionCtx, network, relayAP.String())
	if err != nil && dialer.Control != nil {
		rawConn, err = (&net.Dialer{}).DialContext(sessionCtx, network, relayAP.String())
	}
	if err != nil {
		peerClosed.Do(finish)
		return reject("ANSWER_FAILED", "pool could not open UDP socket for QUIC relay")
	}
	pc, ok := rawConn.(net.PacketConn)
	if !ok {
		_ = rawConn.Close()
		peerClosed.Do(finish)
		return reject("ANSWER_FAILED", "pool UDP relay socket is not a PacketConn")
	}
	if uc, ok := pc.(*net.UDPConn); ok {
		netpath.TuneUDPBuffers(uc)
		netpath.DisableUDPConnReset(uc)
	}

	relayAddr := net.UDPAddrFromAddrPort(relayAP)
	// udprelay.NewConn immediately sends 20B registration keepalives so Edge
	// learns Daemon's NAT address while AgentAnswer is in flight.
	relayConn := udprelay.NewConn(pc, relayAddr, daemonToken, daemonToken, udprelay.ConnConfig{})

	maxRateBPS := int64(relayCfg.GetMaxRateBps())
	if maxRateBPS < 0 {
		maxRateBPS = 0
	}
	initialCap := defaultRelayInitialBitrateCap
	if maxRateBPS > 0 && maxRateBPS < initialCap {
		initialCap = maxRateBPS
	}

	go func() {
		defer peerClosed.Do(finish)

		acceptCtx, cancelAccept := context.WithTimeout(sessionCtx, daemonPunchQUICAcceptTimeout)
		quicSession, listenErr := quictransport.ListenSinglePacketConn(acceptCtx, relayConn, cert, quictransport.PacketConnListenConfig{
			CloseConnOnClose:     true,
			InitialBitrateCapBPS: initialCap,
			MaxBitrateCapBPS:     maxRateBPS,
			RelayRestricted:      true,
			AllowDesktop:         relayCfg.GetAllowDesktop(),
			AllowFileTransfer:    relayCfg.GetAllowFileTransfer(),
		})
		cancelAccept()
		if listenErr != nil {
			if onSessionError != nil && sessionCtx.Err() == nil {
				onSessionError(listenErr)
			}
			return
		}

		if onSessionStart != nil {
			onSessionStart()
		}

		serveDone := make(chan struct{})
		watchDone := make(chan struct{})
		go func() {
			defer close(watchDone)
			select {
			case <-sessionCtx.Done():
				_ = quicSession.Close()
			case <-serveDone:
			}
		}()

		serveErr := sessionHandler.ServeSession(sessionCtx, quicSession)
		close(serveDone)
		_ = quicSession.Close()
		<-watchDone
		if serveErr != nil && onSessionError != nil && sessionCtx.Err() == nil {
			onSessionError(serveErr)
		}
	}()

	return &cloudv1.AgentEvent{
		Payload: &cloudv1.AgentEvent_Answer{
			Answer: &cloudv1.AgentAnswer{
				CorrelationId: offer.GetCorrelationId(),
				SessionId:     offer.GetSessionId(),
				PunchAnswer: &cloudv1.CloudPunchAnswer{
					Transport: cloudprotocol.CloudTransportQUICRelayV1,
				},
			},
		},
	}
}

func parseLiteralRelayEndpoint(raw string) (netip.AddrPort, error) {
	ap, err := netip.ParseAddrPort(strings.TrimSpace(raw))
	if err != nil || !ap.IsValid() || ap.Port() == 0 {
		return netip.AddrPort{}, errors.New("QUIC relay endpoint must be a literal IP:port")
	}
	addr := ap.Addr().Unmap()
	if !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" || netpath.IsFakeIP(addr) {
		return netip.AddrPort{}, errors.New("QUIC relay endpoint IP is invalid")
	}
	return netip.AddrPortFrom(addr, ap.Port()), nil
}

func parseRelayToken(raw []byte) ([udprelay.TokenSize]byte, error) {
	var tok [udprelay.TokenSize]byte
	if len(raw) != udprelay.TokenSize {
		return tok, errors.New("QUIC relay token must be 16 bytes")
	}
	copy(tok[:], raw)
	var zero [udprelay.TokenSize]byte
	if tok == zero {
		return tok, errors.New("QUIC relay token must be non-zero")
	}
	return tok, nil
}

func parsePunchTokens(c2dRaw, d2cRaw []byte) (c2d, d2c udppunch.Token, err error) {
	if len(c2dRaw) != udppunch.TokenSize || len(d2cRaw) != udppunch.TokenSize {
		return udppunch.Token{}, udppunch.Token{}, errors.New("punch directional tokens must be 16 bytes")
	}
	copy(c2d[:], c2dRaw)
	copy(d2c[:], d2cRaw)
	if c2d.IsZero() || d2c.IsZero() {
		return udppunch.Token{}, udppunch.Token{}, errors.New("punch directional tokens must be non-zero")
	}
	if bytes.Equal(c2d[:], d2c[:]) {
		return udppunch.Token{}, udppunch.Token{}, errors.New("punch directional tokens must be distinct")
	}
	return c2d, d2c, nil
}

func parseRemotePunchCandidates(wire []*cloudv1.CloudPunchCandidate) (candidates []udppunch.Candidate, hasPrivate, hasLoopback bool, err error) {
	if len(wire) > maxDaemonPunchCandidates {
		return nil, false, false, errors.New("punch candidate list exceeds limit")
	}
	candidates = make([]udppunch.Candidate, 0, len(wire))
	for _, c := range wire {
		if c == nil {
			return nil, false, false, errors.New("punch candidate is nil")
		}
		addr, parseErr := netip.ParseAddr(strings.TrimSpace(c.GetIp()))
		if parseErr != nil || !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" || netpath.IsFakeIP(addr) {
			return nil, false, false, errors.New("punch candidate IP is invalid")
		}
		if c.GetPort() == 0 || c.GetPort() > 65535 {
			return nil, false, false, errors.New("punch candidate port is invalid")
		}
		addr = addr.Unmap()
		if addr.IsLoopback() {
			hasLoopback = true
			hasPrivate = true
		} else if isPrivateOrLANAddr(addr) || c.GetIsLan() {
			hasPrivate = true
		}
		ap := netip.AddrPortFrom(addr, uint16(c.GetPort()))
		candidates = append(candidates, udppunch.Candidate{
			Addr:   net.UDPAddrFromAddrPort(ap),
			IsLAN:  c.GetIsLan() || addr.IsLoopback() || isPrivateOrLANAddr(addr),
			IsIPv6: addr.Is6(),
		})
	}
	return candidates, hasPrivate, hasLoopback, nil
}

type gatheredDaemonPunch struct {
	sockets        []udppunch.Socket
	wireCandidates []*cloudv1.CloudPunchCandidate
	natHint        *cloudv1.CloudNATProfileHint
}

func gatherDaemonPunchSockets(
	ctx context.Context,
	offer *cloudv1.AgentOffer,
	locator *cloudv1.EdgeLocator,
	edgeNet activeEdgeNetwork,
	allowLoopback bool,
) (gatheredDaemonPunch, error) {
	paths := netpath.Paths()
	boundV4Path := selectPhysicalBindPathForFamily(paths, false)
	boundV6Path := selectPhysicalBindPathForFamily(paths, true)
	localV4s, localV6s, hasGlobalV6 := collectLocalPunchIPs(paths)
	v4STUN, v6STUN := collectLiteralSTUNAddrs(offer, locator, edgeNet)

	openUDP := func(network string) (net.PacketConn, bool, error) {
		var lc net.ListenConfig
		// Do not pin sockets to a physical interface when loopback candidates
		// are allowed (local tests), because IP_BOUND_IF / SO_BINDTODEVICE
		// prevents sending/receiving loopback traffic on macOS and Linux.
		targetPath := boundV4Path
		if network == "udp6" {
			targetPath = boundV6Path
		}
		if !allowLoopback && targetPath != nil && targetPath.Bind != nil {
			lc.Control = targetPath.Control
		}
		bound := lc.Control != nil
		pc, err := lc.ListenPacket(ctx, network, ":0")
		if err != nil && lc.Control != nil {
			bound = false
			pc, err = (&net.ListenConfig{}).ListenPacket(ctx, network, ":0")
		}
		if err != nil {
			return nil, false, err
		}
		if uc, ok := pc.(*net.UDPConn); ok {
			netpath.TuneUDPBuffers(uc)
			netpath.DisableUDPConnReset(uc)
		}
		return pc, bound, nil
	}

	var (
		sockets    []udppunch.Socket
		candidates []*cloudv1.CloudPunchCandidate
		seen       = make(map[netip.AddrPort]struct{})
	)
	closeOpened := func() {
		for _, s := range sockets {
			if s.Conn != nil {
				_ = s.Conn.Close()
			}
		}
	}
	addCandidate := func(ap netip.AddrPort, isLAN bool, kind string) {
		if len(candidates) >= maxDaemonPunchCandidates || !ap.IsValid() || ap.Port() == 0 {
			return
		}
		addr := ap.Addr().Unmap()
		if addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" || netpath.IsFakeIP(addr) {
			return
		}
		if addr.IsLoopback() && !allowLoopback {
			return
		}
		norm := netip.AddrPortFrom(addr, ap.Port())
		if _, dup := seen[norm]; dup {
			return
		}
		seen[norm] = struct{}{}
		candidates = append(candidates, &cloudv1.CloudPunchCandidate{
			Ip:     addr.String(),
			Port:   uint32(norm.Port()),
			IsLan:  isLAN,
			IsIpv6: addr.Is6(),
			Kind:   kind,
		})
	}

	// 1. IPv4 socket (+ STUN reflexive discovery with <1024 3x reopen retry).
	var (
		v4Conn   net.PacketConn
		v4Mapped netip.AddrPort
	)
	if len(v4STUN) > 0 {
		stunTimeout := daemonPunchSTUNTimeout
		if allUDPAddrsLoopback(v4STUN) {
			stunTimeout = daemonPunchLoopbackSTUNTimeout
		}
		stunCtx, cancelSTUN := context.WithTimeout(ctx, stunTimeout)
		res, stunErr := udppunch.GatherSTUNSocket(stunCtx, func() (net.PacketConn, error) {
			pc, _, err := openUDP("udp4")
			return pc, err
		}, v4STUN, udppunch.DefaultMaxLowPortRetries)
		cancelSTUN()
		if stunErr == nil && res.Conn != nil {
			v4Conn = res.Conn
			v4Mapped = res.MappedAddr
		}
	}
	if v4Conn == nil {
		if err := ctx.Err(); err != nil {
			closeOpened()
			return gatheredDaemonPunch{}, err
		}
		if pc, _, err := openUDP("udp4"); err == nil {
			v4Conn = pc
		}
	}
	if v4Conn != nil {
		sockets = append(sockets, udppunch.Socket{Conn: v4Conn, IsIPv6: false})
		if port := packetConnLocalPort(v4Conn); port > 0 {
			for _, ip := range localV4s {
				addCandidate(netip.AddrPortFrom(ip, port), isPrivateOrLANAddr(ip), "host")
			}
			if allowLoopback {
				addCandidate(netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port), true, "host")
			}
		}
		if v4Mapped.IsValid() && v4Mapped.Port() > 0 {
			addCandidate(v4Mapped, false, "srflx")
		}
	}

	// 2. Optional IPv6 socket when global IPv6 or IPv6 loopback is present.
	if len(localV6s) > 0 || len(v6STUN) > 0 || allowLoopback {
		var (
			v6Conn   net.PacketConn
			v6Mapped netip.AddrPort
			v6Bound  bool
		)
		if len(v6STUN) > 0 {
			stunTimeout := daemonPunchSTUNTimeout
			if allUDPAddrsLoopback(v6STUN) {
				stunTimeout = daemonPunchLoopbackSTUNTimeout
			}
			stunCtx, cancelSTUN := context.WithTimeout(ctx, stunTimeout)
			res, stunErr := udppunch.GatherSTUNSocket(stunCtx, func() (net.PacketConn, error) {
				pc, bound, err := openUDP("udp6")
				if err == nil {
					v6Bound = bound
				}
				return pc, err
			}, v6STUN, udppunch.DefaultMaxLowPortRetries)
			cancelSTUN()
			if stunErr == nil && res.Conn != nil {
				v6Conn = res.Conn
				v6Mapped = res.MappedAddr
			}
		}
		if v6Conn == nil && (len(localV6s) > 0 || allowLoopback) {
			if err := ctx.Err(); err != nil {
				closeOpened()
				return gatheredDaemonPunch{}, err
			}
			if pc, bound, err := openUDP("udp6"); err == nil {
				v6Conn = pc
				v6Bound = bound
			}
		}
		if v6Conn != nil {
			sockets = append(sockets, udppunch.Socket{Conn: v6Conn, IsIPv6: true})
			if port := packetConnLocalPort(v6Conn); port > 0 {
				v6Hosts := localV6s
				if v6Bound && boundV6Path != nil {
					if _, boundV6s, _ := collectLocalPunchIPs([]netpath.Path{*boundV6Path}); len(boundV6s) > 0 {
						v6Hosts = boundV6s
					}
				}
				for _, ip := range v6Hosts {
					addCandidate(netip.AddrPortFrom(ip, port), isPrivateOrLANAddr(ip), "host")
				}
				if allowLoopback {
					addCandidate(netip.AddrPortFrom(netip.IPv6Loopback(), port), true, "host")
				}
			}
			if v6Mapped.IsValid() && v6Mapped.Port() > 0 {
				addCandidate(v6Mapped, false, "srflx")
			}
		}
	}

	if len(sockets) == 0 {
		return gatheredDaemonPunch{}, errors.New("no UDP socket available for punch")
	}

	var natHint *cloudv1.CloudNATProfileHint
	if hasGlobalV6 {
		natHint = &cloudv1.CloudNATProfileHint{
			NatClass:      "unknown",
			HasGlobalIpv6: true,
		}
	}
	return gatheredDaemonPunch{
		sockets:        sockets,
		wireCandidates: candidates,
		natHint:        natHint,
	}, nil
}

func selectPhysicalBindPath(paths []netpath.Path) *netpath.Path {
	return selectPhysicalBindPathForFamily(paths, false)
}

func selectPhysicalBindPathForFamily(paths []netpath.Path, wantV6 bool) *netpath.Path {
	var fallback *netpath.Path
	var anyV6 *netpath.Path
	for i := range paths {
		p := paths[i]
		if p.ID == "default" || p.Virtual || p.Bind == nil {
			continue
		}
		v4s, v6s, hasGlobalV6 := collectLocalPunchIPs([]netpath.Path{p})
		if wantV6 {
			if hasGlobalV6 {
				copyPath := p
				return &copyPath
			}
			if len(v6s) > 0 && anyV6 == nil {
				copyPath := p
				anyV6 = &copyPath
			}
			continue
		}
		if len(v4s) > 0 {
			copyPath := p
			return &copyPath
		}
		if fallback == nil {
			copyPath := p
			fallback = &copyPath
		}
	}
	if wantV6 {
		return anyV6
	}
	return fallback
}

func countWireCandidateFamilies(candidates []*cloudv1.CloudPunchCandidate) (v4, v6 int) {
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if c.GetIsIpv6() {
			v6++
		} else {
			v4++
		}
	}
	return v4, v6
}

func countPunchCandidateFamilies(candidates []udppunch.Candidate) (v4, v6 int) {
	for _, c := range candidates {
		if c.IsIPv6 {
			v6++
		} else {
			v4++
		}
	}
	return v4, v6
}

func collectLocalPunchIPs(paths []netpath.Path) (v4 []netip.Addr, v6 []netip.Addr, hasGlobalV6 bool) {
	seen := make(map[netip.Addr]struct{})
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
			if !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || netpath.IsFakeIP(addr) {
				continue
			}
			if _, dup := seen[addr]; dup {
				continue
			}
			seen[addr] = struct{}{}
			if addr.Is4() {
				v4 = append(v4, addr)
			} else if addr.Is6() {
				v6 = append(v6, addr)
				if addr.IsGlobalUnicast() && !addr.IsPrivate() {
					hasGlobalV6 = true
				}
			}
		}
	}
	return v4, v6, hasGlobalV6
}

func collectLiteralSTUNAddrs(offer *cloudv1.AgentOffer, locator *cloudv1.EdgeLocator, edgeNet activeEdgeNetwork) (v4, v6 []*net.UDPAddr) {
	seen := make(map[netip.AddrPort]struct{})
	addAddrPort := func(addr netip.Addr, port uint16) {
		if !addr.IsValid() || port == 0 {
			return
		}
		addr = addr.Unmap()
		if addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" || netpath.IsFakeIP(addr) {
			return
		}
		ap := netip.AddrPortFrom(addr, port)
		if _, dup := seen[ap]; dup {
			return
		}
		seen[ap] = struct{}{}
		udpAddr := net.UDPAddrFromAddrPort(ap)
		if addr.Is6() {
			v6 = append(v6, udpAddr)
		} else {
			v4 = append(v4, udpAddr)
		}
	}
	addHostPort := func(hostPort string) {
		host, portStr, err := net.SplitHostPort(strings.TrimSpace(hostPort))
		if err != nil {
			return
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(host))
		if err != nil {
			return
		}
		portNum, err := strconv.Atoi(strings.TrimSpace(portStr))
		if err != nil || portNum <= 0 || portNum > 65535 {
			return
		}
		addAddrPort(addr, uint16(portNum))
	}

	var defaultPort uint16
	if locator != nil {
		if _, portStr, err := net.SplitHostPort(strings.TrimSpace(locator.GetPublicEndpoint())); err == nil {
			if portNum, pErr := strconv.Atoi(strings.TrimSpace(portStr)); pErr == nil && portNum > 0 && portNum <= 65535 {
				defaultPort = uint16(portNum)
			}
		}
	}
	if defaultPort == 0 && edgeNet.peerSTUNAddr.IsValid() {
		defaultPort = edgeNet.peerSTUNAddr.Port()
	}

	// 1. Prefer literal-IP NAT probe endpoints from AgentReady (bypasses Fake-IP DNS).
	for _, ep := range edgeNet.natProbeEndpoints {
		if ep == nil || ep.GetPrimaryPort() == 0 || ep.GetPrimaryPort() > 65535 {
			continue
		}
		if addr, err := netip.ParseAddr(strings.TrimSpace(ep.GetIp())); err == nil {
			addAddrPort(addr, uint16(ep.GetPrimaryPort()))
		}
	}
	// 2. Literal Edge public IPs from AgentReady paired with Edge port.
	if defaultPort > 0 {
		for _, rawIP := range edgeNet.edgePublicIPs {
			if addr, err := netip.ParseAddr(strings.TrimSpace(rawIP)); err == nil {
				addAddrPort(addr, defaultPort)
			}
		}
	}
	// 3. Fallback to connected gRPC peer IP (works against hostname Edges and older Edges).
	if edgeNet.peerSTUNAddr.IsValid() {
		addAddrPort(edgeNet.peerSTUNAddr.Addr(), edgeNet.peerSTUNAddr.Port())
	}
	// 4. Literal STUN/TURN-UDP IPs from offer.Relay.
	if relay := offer.GetRelay(); relay != nil {
		for _, raw := range relay.GetUrls() {
			parsed, err := url.Parse(strings.TrimSpace(raw))
			if err != nil {
				continue
			}
			scheme := strings.ToLower(parsed.Scheme)
			if scheme != "stun" && scheme != "turn" {
				continue
			}
			if scheme == "turn" {
				t := strings.ToLower(strings.TrimSpace(parsed.Query().Get("transport")))
				if t != "" && t != "udp" {
					continue
				}
			}
			hostPort := parsed.Host
			if hostPort == "" {
				hostPort = parsed.Opaque
			}
			if idx := strings.IndexByte(hostPort, '?'); idx >= 0 {
				hostPort = hostPort[:idx]
			}
			addHostPort(hostPort)
		}
	}
	// 5. Literal IP in EdgeLocator.PublicEndpoint if configured.
	if locator != nil {
		addHostPort(locator.GetPublicEndpoint())
	}
	return v4, v6
}

func edgeLocatorIsLoopback(locator *cloudv1.EdgeLocator) bool {
	if locator == nil {
		return false
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(locator.GetPublicEndpoint()))
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

func allUDPAddrsLoopback(addrs []*net.UDPAddr) bool {
	if len(addrs) == 0 {
		return false
	}
	for _, a := range addrs {
		if a == nil || a.IP == nil || !a.IP.IsLoopback() {
			return false
		}
	}
	return true
}

func packetConnLocalPort(pc net.PacketConn) uint16 {
	if pc == nil || pc.LocalAddr() == nil {
		return 0
	}
	if udpAddr, ok := pc.LocalAddr().(*net.UDPAddr); ok && udpAddr != nil && udpAddr.Port > 0 && udpAddr.Port <= 65535 {
		return uint16(udpAddr.Port)
	}
	if ap, err := netip.ParseAddrPort(pc.LocalAddr().String()); err == nil {
		return ap.Port()
	}
	return 0
}

func isPrivateOrLANAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() {
		return true
	}
	if addr.Is4() {
		b := addr.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return true
		}
	}
	return false
}
