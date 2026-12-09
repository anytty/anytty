//go:build !js && !wasm

package cloud

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	cloudclient "github.com/anytty/anytty/access/transport/client"
	cloudprotocol "github.com/anytty/anytty/access/transport/protocol"
	internalprotocol "github.com/anytty/anytty/internal/protocol"
	cloudv1 "github.com/anytty/anytty/proto/cloud/v1"
	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/netpath/natprofile"
	"github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/udppunch"
	"github.com/anytty/anytty/shared/transport/udprelay"
)

const (
	clientPunchPreflightBudget          = 250 * time.Millisecond
	clientPunchSTUNTimeout              = 900 * time.Millisecond
	clientPunchLoopbackSTUNTimeout      = 250 * time.Millisecond
	clientPunchTimeout                  = 12 * time.Second
	clientPunchQUICDialTimeout          = 10 * time.Second
	clientRelayQUICDialTimeout          = 10 * time.Second
	defaultClientRelayInitialBitrateCap = int64(5_000_000)
	maxClientPunchCandidates            = 32
)

var defaultNATProfileCache = natprofile.NewCache()

func supportsQUICPunch() bool { return true }

type clientPunchOfferState struct {
	sockets       []udppunch.Socket
	c2dToken      udppunch.Token
	d2cToken      udppunch.Token
	localProfile  natprofile.Profile
	hasSrflx      bool
	allowLoopback bool
}

func (state *clientPunchOfferState) closeAll() {
	if state == nil {
		return
	}
	for _, s := range state.sockets {
		if s.Conn != nil {
			_ = s.Conn.Close()
		}
	}
	state.sockets = nil
}

func prepareClientPunchOffer(
	ctx context.Context,
	resolved *cloudclient.RouteResolution,
	ready *cloudv1.ClientReady,
) (*clientPunchOfferState, *cloudv1.CloudPunchOffer, error) {
	paths := netpath.Paths()
	boundV4Path := selectClientBindPathForFamily(paths, false)
	boundV6Path := selectClientBindPathForFamily(paths, true)
	localV4s, localV6s, hasGlobalV6 := collectClientLocalIPs(paths)

	// 1. Check 30-min NAT profile cache or run bounded non-blocking preflight.
	localProfile := runBoundedNATPreflight(ctx, paths, ready.GetNatProbeEndpoints(), hasGlobalV6)

	// 2. Collect literal-IP STUN endpoints from ClientReady & Edge locator.
	edgeEndpoint := ""
	if resolved != nil {
		edgeEndpoint = resolved.EdgeEndpoint()
	}
	allowLoopback := endpointIsLoopback(edgeEndpoint) || anyStringIPIsLoopback(ready.GetEdgePublicIps())
	v4STUN, v6STUN := collectClientSTUNAddrs(edgeEndpoint, ready)

	openUDP := func(network string) (net.PacketConn, bool, error) {
		var lc net.ListenConfig
		// Avoid pinning to a physical interface when loopback is allowed (local
		// integration tests), since IP_BOUND_IF / SO_BINDTODEVICE blocks loopback.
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
		hasSrflx   bool
	)
	closeOpened := func() {
		for _, s := range sockets {
			if s.Conn != nil {
				_ = s.Conn.Close()
			}
		}
	}
	addCandidate := func(ap netip.AddrPort, isLAN bool, kind string) {
		if len(candidates) >= maxClientPunchCandidates || !ap.IsValid() || ap.Port() == 0 {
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

	// 3. Open IPv4 UDP socket with STUN <1024 3x socket-reopen retry.
	var (
		v4Conn   net.PacketConn
		v4Mapped netip.AddrPort
	)
	if len(v4STUN) > 0 {
		stunTimeout := clientPunchSTUNTimeout
		if allClientUDPAddrsLoopback(v4STUN) {
			stunTimeout = clientPunchLoopbackSTUNTimeout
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
			hasSrflx = true
		}
	}
	if v4Conn == nil {
		if err := ctx.Err(); err != nil {
			closeOpened()
			return nil, nil, err
		}
		if pc, _, err := openUDP("udp4"); err == nil {
			v4Conn = pc
		}
	}
	if v4Conn != nil {
		sockets = append(sockets, udppunch.Socket{Conn: v4Conn, IsIPv6: false})
		if port := clientPacketConnLocalPort(v4Conn); port > 0 {
			for _, ip := range localV4s {
				addCandidate(netip.AddrPortFrom(ip, port), isClientPrivateOrLAN(ip), "host")
			}
			if allowLoopback {
				addCandidate(netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port), true, "host")
			}
		}
		if v4Mapped.IsValid() && v4Mapped.Port() > 0 {
			addCandidate(v4Mapped, false, "srflx")
		}
	}

	// 4. Optional IPv6 UDP socket.
	if len(localV6s) > 0 || len(v6STUN) > 0 || allowLoopback {
		var (
			v6Conn   net.PacketConn
			v6Mapped netip.AddrPort
			v6Bound  bool
		)
		if len(v6STUN) > 0 {
			stunTimeout := clientPunchSTUNTimeout
			if allClientUDPAddrsLoopback(v6STUN) {
				stunTimeout = clientPunchLoopbackSTUNTimeout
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
				hasSrflx = true
			}
		}
		if v6Conn == nil && (len(localV6s) > 0 || allowLoopback) {
			if err := ctx.Err(); err != nil {
				closeOpened()
				return nil, nil, err
			}
			if pc, bound, err := openUDP("udp6"); err == nil {
				v6Conn = pc
				v6Bound = bound
			}
		}
		if v6Conn != nil {
			sockets = append(sockets, udppunch.Socket{Conn: v6Conn, IsIPv6: true})
			if port := clientPacketConnLocalPort(v6Conn); port > 0 {
				v6Hosts := localV6s
				if v6Bound && boundV6Path != nil {
					if _, boundV6s, _ := collectClientLocalIPs([]netpath.Path{*boundV6Path}); len(boundV6s) > 0 {
						v6Hosts = boundV6s
					}
				}
				for _, ip := range v6Hosts {
					addCandidate(netip.AddrPortFrom(ip, port), isClientPrivateOrLAN(ip), "host")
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
		return nil, nil, errors.New("Cloud QUIC punch could not open any UDP socket")
	}

	localV4Count, localV6Count := countClientWireCandidateFamilies(candidates)
	log.Printf("anytty cloud punch_gather local_v4=%d local_v6=%d has_global_v6=%t has_srflx=%t nat_class=%s",
		localV4Count, localV6Count, localProfile.HasGlobalIPv6, hasSrflx, localProfile.Class)

	c2dToken, err := udppunch.GenerateToken()
	if err != nil {
		closeOpened()
		return nil, nil, err
	}
	var d2cToken udppunch.Token
	for {
		d2cToken, err = udppunch.GenerateToken()
		if err != nil {
			closeOpened()
			return nil, nil, err
		}
		if !d2cToken.Equal(c2dToken) {
			break
		}
	}

	var natHint *cloudv1.CloudNATProfileHint
	if localProfile.Class != "" && localProfile.Class != natprofile.ClassUnknown || localProfile.HasGlobalIPv6 || localProfile.IPv6Verified {
		natClass := string(localProfile.Class)
		if natClass == "" {
			natClass = string(natprofile.ClassUnknown)
		}
		natHint = &cloudv1.CloudNATProfileHint{
			NatClass:      natClass,
			HasGlobalIpv6: localProfile.HasGlobalIPv6,
			Ipv6Verified:  localProfile.IPv6Verified,
		}
	}

	offer := &cloudv1.CloudPunchOffer{
		Transport:           cloudprotocol.CloudTransportQUICPunchV1,
		ClientToDaemonToken: append([]byte(nil), c2dToken[:]...),
		DaemonToClientToken: append([]byte(nil), d2cToken[:]...),
		Candidates:          candidates,
		NatProfile:          natHint,
	}
	state := &clientPunchOfferState{
		sockets:       sockets,
		c2dToken:      c2dToken,
		d2cToken:      d2cToken,
		localProfile:  localProfile,
		hasSrflx:      hasSrflx,
		allowLoopback: allowLoopback,
	}
	return state, offer, nil
}

type punchSignalSession interface {
	cloudSignalLifecycle
	cloudSessionSignaling
	Answer() *cloudv1.EdgeAnswer
	ConfirmPath(context.Context, cloudv1.SelectedCloudPath) error
	Close() error
}

func completeClientPunchSession(
	ctx context.Context,
	state *clientPunchOfferState,
	signalSession *cloudclient.SignalSession,
	events *directAttemptEvents,
) (*openedCloudPeer, error) {
	return completeClientPunchSessionWithSignaling(ctx, state, signalSession, signalSession, events)
}

func completeClientPunchSessionWithSignaling(
	ctx context.Context,
	state *clientPunchOfferState,
	signalSession punchSignalSession,
	rawSignaling *cloudclient.SignalSession,
	events *directAttemptEvents,
) (*openedCloudPeer, error) {
	if state == nil || signalSession == nil {
		return nil, errors.New("Cloud QUIC punch session state is incomplete")
	}
	answer := signalSession.Answer()
	punchAnswer := answer.GetPunchAnswer()
	if punchAnswer == nil || punchAnswer.GetTransport() != cloudprotocol.CloudTransportQUICPunchV1 {
		state.closeAll()
		_ = signalSession.Close()
		return nil, errors.New("Cloud QUIC punch answer is missing or unsupported")
	}

	// Evaluate dual-endpoint NAT prediction before starting post-answer hedge timer.
	answerProfile := natProfileFromHint(punchAnswer.GetNatProfile())
	pred := natprofile.Predict(state.localProfile, answerProfile)
	events.ReportNATPrediction(natPredictionFromProfile(pred))
	events.ReportAnswerApplied()

	remoteCandidates, kindByAP, hasPrivate := parseDaemonPunchCandidates(punchAnswer.GetCandidates())
	if len(remoteCandidates) == 0 {
		state.closeAll()
		_ = signalSession.Close()
		return nil, errors.New("Cloud QUIC punch answer contained no valid candidates")
	}

	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageCloudP2PAttempt)

	punchCtx, cancelPunch := context.WithTimeout(ctx, clientPunchTimeout)
	punchRes, punchErr := udppunch.Punch(punchCtx, udppunch.Config{
		Controlling:         true,
		Sockets:             state.sockets,
		Candidates:          remoteCandidates,
		SendToken:           state.c2dToken,
		RecvToken:           state.d2cToken,
		AllowPrivateLearned: hasPrivate,
		CloseUnusedConns:    true,
	})
	cancelPunch()
	if punchErr != nil {
		remoteV4Count, remoteV6Count := countClientPunchCandidateFamilies(remoteCandidates)
		log.Printf("anytty cloud punch_result ok=false nat_pred=%s remote_v4=%d remote_v6=%d error=%v",
			pred, remoteV4Count, remoteV6Count, punchErr)
		signalErr, ended := cloudSignalTerminalError(signalSession)
		state.closeAll()
		_ = signalSession.Close()
		if ended {
			return nil, signalErr
		}
		return nil, fmt.Errorf("Cloud QUIC UDP hole punch: %w", punchErr)
	}
	log.Printf("anytty cloud punch_result ok=true is_ipv6=%t is_lan=%t rtt_ms=%d nat_pred=%s",
		punchRes.IsIPv6, punchRes.IsLAN, punchRes.RTT.Milliseconds(), pred)
	// UDP hole-punching succeeded: notify the hedge coordinator immediately so
	// postAnswerTimer/maxTimer do not launch a spurious Relay allocation while
	// QUIC + TLS 1.3 completes.
	events.ReportICEConnected()
	// Ownership of punchRes.Conn now transfers to DialPacketConn; non-winning
	// sockets were already closed by udppunch.Punch.
	state.sockets = nil

	onNonQUIC := func(payload []byte, from net.Addr, reply func([]byte, net.Addr) error) {
		pkt, ok := udppunch.DecodePacket(payload)
		if !ok || !pkt.Token.Equal(state.d2cToken) {
			return
		}
		if pkt.Kind == udppunch.PacketProbe {
			if ack, err := udppunch.EncodePacket(udppunch.Packet{
				Kind:    udppunch.PacketAck,
				Version: udppunch.ProtocolVersion,
				Token:   state.c2dToken,
				ProbeID: pkt.ProbeID,
			}); err == nil {
				_ = reply(ack[:], from)
			}
		}
	}

	dialCtx, cancelDial := context.WithTimeout(ctx, clientPunchQUICDialTimeout)
	quicSess, dialErr := quictransport.DialPacketConn(dialCtx, punchRes.Conn, punchRes.RemoteAddr, quictransport.PacketConnDialConfig{
		CloseConnOnClose: true,
		OnNonQUICPacket:  onNonQUIC,
	})
	cancelDial()
	if dialErr != nil {
		signalErr, ended := cloudSignalTerminalError(signalSession)
		_ = signalSession.Close()
		if ended {
			return nil, signalErr
		}
		return nil, fmt.Errorf("dial Cloud QUIC over punched UDP: %w", dialErr)
	}

	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageCloudDirectSelected)

	if signalErr, ended := cloudSignalTerminalError(signalSession); ended {
		_ = quicSess.Close()
		_ = signalSession.Close()
		return nil, signalErr
	}
	if err := signalSession.ConfirmPath(ctx, cloudv1.SelectedCloudPath_SELECTED_CLOUD_PATH_DIRECT); err != nil {
		signalErr, ended := cloudSignalTerminalError(signalSession)
		_ = quicSess.Close()
		_ = signalSession.Close()
		if ended {
			return nil, signalErr
		}
		return nil, fmt.Errorf("confirm selected Cloud QUIC direct path: %w", err)
	}

	control, err := quicSess.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		_ = quicSess.Close()
		_ = releaseCloudSession(signalSession)
		_ = signalSession.Close()
		return nil, fmt.Errorf("open Cloud QUIC control stream: %w", err)
	}
	peerBinding, err := quicSess.PeerBinding()
	if err != nil {
		_ = quicSess.Close()
		_ = releaseCloudSession(signalSession)
		_ = signalSession.Close()
		return nil, fmt.Errorf("read Cloud QUIC channel binding: %w", err)
	}

	localType := "host"
	if !punchRes.IsLAN && state.hasSrflx {
		localType = "srflx"
	}
	remoteType := "prflx"
	if punchRes.RemoteAddr != nil {
		if ip, ok := netip.AddrFromSlice(punchRes.RemoteAddr.IP); ok {
			ap := netip.AddrPortFrom(ip.Unmap(), uint16(punchRes.RemoteAddr.Port))
			if kind, found := kindByAP[ap]; found && strings.TrimSpace(kind) != "" {
				remoteType = strings.ToLower(strings.TrimSpace(kind))
			} else if punchRes.IsLAN {
				remoteType = "host"
			}
		}
	}

	// Do NOT eagerly open a MediaSession on QUIC: QUIC OpenMedia creates a
	// per-desktop bidirectional media control stream matched 1:1 with the
	// server's AcceptMedia in acceptDesktopMedia (see adapter/direct/dial_quic.go).
	return &openedCloudPeer{
		signaling:          rawSignaling,
		session:            quicSess,
		control:            control,
		peerBinding:        peerBinding,
		transportMode:      cloudprotocol.CloudTransportQUICPunchV1,
		path:               endpoint.PathDirect,
		selectedLocalType:  localType,
		selectedRemoteType: remoteType,
	}, nil
}

func fillCloudQUICConnectionSnapshot(dst *clientruntime.ConnectionSnapshot, ts transport.Session) {
	qs, ok := ts.(*quictransport.Session)
	if !ok || qs == nil || dst == nil {
		return
	}
	stats := qs.ConnectionStats()
	dst.LocalProtocol = "quic"
	dst.RemoteProtocol = "quic"
	if dst.ObservedPath == string(endpoint.PathSingleRelay) {
		dst.LocalCandidateType = "relay"
		dst.RemoteCandidateType = "relay"
		dst.RelayTransport = "udp"
	} else {
		dst.LocalCandidateType = "srflx"
		dst.RemoteCandidateType = "srflx"
	}
	dst.RoundTrip = stats.SmoothedRTT
	dst.BytesSent = stats.BytesSent
	dst.BytesReceived = stats.BytesReceived
	dst.PacketsSent = stats.PacketsSent
	dst.LossEvents = stats.PacketsLost
	if la, ok := qs.LocalAddr().(*net.UDPAddr); ok && la != nil {
		dst.LocalAddress = la.IP.String()
		dst.LocalPort = uint16(la.Port)
	}
	if ra, ok := qs.RemoteAddr().(*net.UDPAddr); ok && ra != nil {
		dst.RemoteAddress = ra.IP.String()
		dst.RemotePort = uint16(ra.Port)
	}
}

type clientRelayOfferState struct {
	relayConn    *udprelay.Conn
	maxRateBPS   int64
	initialCapBP int64
}

func (state *clientRelayOfferState) closeAll() {
	if state == nil {
		return
	}
	if state.relayConn != nil {
		_ = state.relayConn.Close()
		state.relayConn = nil
	}
}

func prepareClientRelayOffer(
	ctx context.Context,
	resolved *cloudclient.RouteResolution,
	ready *cloudv1.ClientReady,
) (*clientRelayOfferState, *cloudv1.CloudPunchOffer, error) {
	relayCfg := ready.GetQuicRelay()
	if relayCfg == nil {
		return nil, nil, errors.New("Cloud QUIC relay attempt did not receive QuicRelay config")
	}
	relayAP, err := parseClientLiteralRelayEndpoint(relayCfg.GetEndpoint())
	if err != nil {
		return nil, nil, err
	}
	clientToken, err := parseClientRelayToken(relayCfg.GetClientToken())
	if err != nil {
		return nil, nil, err
	}

	network := "udp4"
	if relayAP.Addr().Is6() {
		network = "udp6"
	}
	edgeEndpoint := ""
	if resolved != nil {
		edgeEndpoint = resolved.EdgeEndpoint()
	}
	allowLoopback := relayAP.Addr().IsLoopback() || endpointIsLoopback(edgeEndpoint)
	var dialer net.Dialer
	if !allowLoopback {
		if boundPath := selectClientBindPathForFamily(netpath.Paths(), relayAP.Addr().Is6()); boundPath != nil && boundPath.Bind != nil {
			dialer.Control = boundPath.Control
		}
	}
	rawConn, err := dialer.DialContext(ctx, network, relayAP.String())
	if err != nil && dialer.Control != nil {
		rawConn, err = (&net.Dialer{}).DialContext(ctx, network, relayAP.String())
	}
	if err != nil {
		return nil, nil, fmt.Errorf("open UDP socket for Cloud QUIC relay: %w", err)
	}
	pc, ok := rawConn.(net.PacketConn)
	if !ok {
		_ = rawConn.Close()
		return nil, nil, errors.New("Cloud QUIC relay UDP socket is not a PacketConn")
	}
	if uc, ok := pc.(*net.UDPConn); ok {
		netpath.TuneUDPBuffers(uc)
		netpath.DisableUDPConnReset(uc)
	}

	relayAddr := net.UDPAddrFromAddrPort(relayAP)
	relayConn := udprelay.NewConn(pc, relayAddr, clientToken, clientToken, udprelay.ConnConfig{})

	maxRateBPS := int64(relayCfg.GetMaxRateBps())
	if maxRateBPS < 0 {
		maxRateBPS = 0
	}
	initialCap := defaultClientRelayInitialBitrateCap
	if maxRateBPS > 0 && maxRateBPS < initialCap {
		initialCap = maxRateBPS
	}

	offer := &cloudv1.CloudPunchOffer{
		Transport:           cloudprotocol.CloudTransportQUICRelayV1,
		ClientToDaemonToken: append([]byte(nil), clientToken[:]...),
		DaemonToClientToken: append([]byte(nil), relayCfg.GetDaemonToken()...),
	}
	return &clientRelayOfferState{
		relayConn:    relayConn,
		maxRateBPS:   maxRateBPS,
		initialCapBP: initialCap,
	}, offer, nil
}

func completeClientRelaySession(
	ctx context.Context,
	state *clientRelayOfferState,
	signalSession *cloudclient.SignalSession,
) (*openedCloudPeer, error) {
	return completeClientRelaySessionWithSignaling(ctx, state, signalSession, signalSession)
}

func completeClientRelaySessionWithSignaling(
	ctx context.Context,
	state *clientRelayOfferState,
	signalSession punchSignalSession,
	rawSignaling *cloudclient.SignalSession,
) (*openedCloudPeer, error) {
	if state == nil || state.relayConn == nil || signalSession == nil {
		return nil, errors.New("Cloud QUIC relay session state is incomplete")
	}
	answer := signalSession.Answer()
	punchAnswer := answer.GetPunchAnswer()
	if punchAnswer == nil || punchAnswer.GetTransport() != cloudprotocol.CloudTransportQUICRelayV1 {
		state.closeAll()
		_ = signalSession.Close()
		return nil, errors.New("Cloud QUIC relay answer is missing or unsupported")
	}

	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageCloudRelayAttempt)

	relayConn := state.relayConn
	state.relayConn = nil

	dialCtx, cancelDial := context.WithTimeout(ctx, clientRelayQUICDialTimeout)
	quicSess, dialErr := quictransport.DialPacketConn(dialCtx, relayConn, relayConn.PeerAddr(), quictransport.PacketConnDialConfig{
		CloseConnOnClose:     true,
		InitialBitrateCapBPS: state.initialCapBP,
		MaxBitrateCapBPS:     state.maxRateBPS,
	})
	cancelDial()
	if dialErr != nil {
		signalErr, ended := cloudSignalTerminalError(signalSession)
		_ = signalSession.Close()
		if ended {
			return nil, signalErr
		}
		return nil, fmt.Errorf("dial Cloud QUIC over UDP relay: %w", dialErr)
	}

	clientruntime.ReportEndpointProgress(ctx, clientruntime.EndpointPhaseConnecting, clientruntime.EndpointStageCloudRelaySelected)

	if signalErr, ended := cloudSignalTerminalError(signalSession); ended {
		_ = quicSess.Close()
		_ = signalSession.Close()
		return nil, signalErr
	}
	if err := signalSession.ConfirmPath(ctx, cloudv1.SelectedCloudPath_SELECTED_CLOUD_PATH_RELAY); err != nil {
		signalErr, ended := cloudSignalTerminalError(signalSession)
		_ = quicSess.Close()
		_ = signalSession.Close()
		if ended {
			return nil, signalErr
		}
		return nil, fmt.Errorf("confirm selected Cloud QUIC relay path: %w", err)
	}

	control, err := quicSess.OpenStream(ctx, internalprotocol.ControlStreamSpec())
	if err != nil {
		_ = quicSess.Close()
		_ = releaseCloudSession(signalSession)
		_ = signalSession.Close()
		return nil, fmt.Errorf("open Cloud QUIC relay control stream: %w", err)
	}
	peerBinding, err := quicSess.PeerBinding()
	if err != nil {
		_ = quicSess.Close()
		_ = releaseCloudSession(signalSession)
		_ = signalSession.Close()
		return nil, fmt.Errorf("read Cloud QUIC relay channel binding: %w", err)
	}

	return &openedCloudPeer{
		signaling:          rawSignaling,
		session:            quicSess,
		control:            control,
		peerBinding:        peerBinding,
		transportMode:      cloudprotocol.CloudTransportQUICRelayV1,
		path:               endpoint.PathSingleRelay,
		selectedLocalType:  "relay",
		selectedRemoteType: "relay",
	}, nil
}

func parseClientLiteralRelayEndpoint(raw string) (netip.AddrPort, error) {
	ap, err := netip.ParseAddrPort(strings.TrimSpace(raw))
	if err != nil || !ap.IsValid() || ap.Port() == 0 {
		return netip.AddrPort{}, errors.New("Cloud QUIC relay endpoint must be a literal IP:port")
	}
	addr := ap.Addr().Unmap()
	if !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" || netpath.IsFakeIP(addr) {
		return netip.AddrPort{}, errors.New("Cloud QUIC relay endpoint IP is invalid")
	}
	return netip.AddrPortFrom(addr, ap.Port()), nil
}

func parseClientRelayToken(raw []byte) ([udprelay.TokenSize]byte, error) {
	var tok [udprelay.TokenSize]byte
	if len(raw) != udprelay.TokenSize {
		return tok, errors.New("Cloud QUIC relay client token must be 16 bytes")
	}
	copy(tok[:], raw)
	var zero [udprelay.TokenSize]byte
	if tok == zero {
		return tok, errors.New("Cloud QUIC relay client token must be non-zero")
	}
	return tok, nil
}

func runBoundedNATPreflight(
	ctx context.Context,
	paths []netpath.Path,
	wireEndpoints []*cloudv1.CloudNATProbeEndpoint,
	hasGlobalV6 bool,
) natprofile.Profile {
	fallback := natprofile.Profile{
		Class:         natprofile.ClassUnknown,
		HasGlobalIPv6: hasGlobalV6,
		PathKey:       natprofile.ActivePathKey(paths),
	}
	if len(wireEndpoints) == 0 {
		return fallback
	}
	if cached, ok := defaultNATProfileCache.Get(fallback.PathKey); ok {
		return cached
	}

	var v4Endpoints, v6Endpoints []natprofile.ProbeEndpoint
	for _, ep := range wireEndpoints {
		if ep == nil || ep.GetPrimaryPort() == 0 || ep.GetPrimaryPort() > 65535 {
			continue
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(ep.GetIp()))
		if err != nil || !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" || netpath.IsFakeIP(addr) {
			continue
		}
		addr = addr.Unmap()
		var altPort uint16
		if ep.GetAltPort() > 0 && ep.GetAltPort() <= 65535 {
			altPort = uint16(ep.GetAltPort())
		}
		probeEP := natprofile.ProbeEndpoint{
			PrimaryIP:   addr,
			PrimaryPort: uint16(ep.GetPrimaryPort()),
			AltPort:     altPort,
		}
		if addr.Is6() {
			v6Endpoints = append(v6Endpoints, probeEP)
		} else {
			v4Endpoints = append(v4Endpoints, probeEP)
		}
	}
	if len(v4Endpoints) == 0 && len(v6Endpoints) == 0 {
		return fallback
	}

	// Cache.GetOrProbe runs the shared probe in a detached goroutine, so
	// bounding this caller to clientPunchPreflightBudget (250ms) guarantees
	// fast connections never stall while still warming the 30-minute cache.
	preflightCtx, cancel := context.WithTimeout(ctx, clientPunchPreflightBudget)
	defer cancel()
	prof, err := defaultNATProfileCache.GetOrProbe(preflightCtx, natprofile.ProbeConfig{
		Endpoints:     v4Endpoints,
		IPv6Endpoints: v6Endpoints,
	})
	if err != nil {
		return fallback
	}
	return prof
}

func natProfileFromHint(hint *cloudv1.CloudNATProfileHint) natprofile.Profile {
	if hint == nil {
		return natprofile.Profile{Class: natprofile.ClassUnknown}
	}
	class := natprofile.NATClass(strings.ToLower(strings.TrimSpace(hint.GetNatClass())))
	switch class {
	case natprofile.ClassOpen, natprofile.ClassCone, natprofile.ClassPort, natprofile.ClassSym, natprofile.ClassBlocked, natprofile.ClassUnknown:
	default:
		class = natprofile.ClassUnknown
	}
	return natprofile.Profile{
		Class:         class,
		HasGlobalIPv6: hint.GetHasGlobalIpv6(),
		IPv6Verified:  hint.GetIpv6Verified(),
	}
}

func natPredictionFromProfile(pred natprofile.Prediction) natPredictionHint {
	switch pred {
	case natprofile.PredYes:
		return natPredictionYes
	case natprofile.PredNo:
		return natPredictionNo
	default:
		return natPredictionMaybe
	}
}

func parseDaemonPunchCandidates(wire []*cloudv1.CloudPunchCandidate) ([]udppunch.Candidate, map[netip.AddrPort]string, bool) {
	candidates := make([]udppunch.Candidate, 0, len(wire))
	kindByAP := make(map[netip.AddrPort]string, len(wire))
	hasPrivate := false
	for _, c := range wire {
		if c == nil || c.GetPort() == 0 || c.GetPort() > 65535 {
			continue
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(c.GetIp()))
		if err != nil || !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.Zone() != "" || netpath.IsFakeIP(addr) {
			continue
		}
		addr = addr.Unmap()
		ap := netip.AddrPortFrom(addr, uint16(c.GetPort()))
		isLAN := c.GetIsLan() || addr.IsLoopback() || isClientPrivateOrLAN(addr)
		if isLAN {
			hasPrivate = true
		}
		kindByAP[ap] = c.GetKind()
		candidates = append(candidates, udppunch.Candidate{
			Addr:   net.UDPAddrFromAddrPort(ap),
			IsLAN:  isLAN,
			IsIPv6: addr.Is6(),
		})
	}
	return candidates, kindByAP, hasPrivate
}

func selectClientBindPath(paths []netpath.Path) *netpath.Path {
	return selectClientBindPathForFamily(paths, false)
}

func selectClientBindPathForFamily(paths []netpath.Path, wantV6 bool) *netpath.Path {
	var fallback *netpath.Path
	var anyV6 *netpath.Path
	for i := range paths {
		p := paths[i]
		if p.ID == "default" || p.Virtual || p.Bind == nil {
			continue
		}
		v4s, v6s, hasGlobalV6 := collectClientLocalIPs([]netpath.Path{p})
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

func countClientWireCandidateFamilies(candidates []*cloudv1.CloudPunchCandidate) (v4, v6 int) {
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

func countClientPunchCandidateFamilies(candidates []udppunch.Candidate) (v4, v6 int) {
	for _, c := range candidates {
		if c.IsIPv6 {
			v6++
		} else {
			v4++
		}
	}
	return v4, v6
}

func collectClientLocalIPs(paths []netpath.Path) (v4 []netip.Addr, v6 []netip.Addr, hasGlobalV6 bool) {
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

func collectClientSTUNAddrs(edgeEndpoint string, ready *cloudv1.ClientReady) (v4, v6 []*net.UDPAddr) {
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

	var defaultPort uint16
	if host, portStr, err := net.SplitHostPort(strings.TrimSpace(edgeEndpoint)); err == nil {
		if p, pErr := strconv.Atoi(strings.TrimSpace(portStr)); pErr == nil && p > 0 && p <= 65535 {
			defaultPort = uint16(p)
		}
		if addr, aErr := netip.ParseAddr(strings.TrimSpace(host)); aErr == nil && defaultPort > 0 {
			addAddrPort(addr, defaultPort)
		}
	}

	if ready != nil {
		// Prefer literal-IP NAT probe endpoints and Edge public IPs (bypasses Fake-IP DNS).
		for _, ep := range ready.GetNatProbeEndpoints() {
			if ep == nil || ep.GetPrimaryPort() == 0 || ep.GetPrimaryPort() > 65535 {
				continue
			}
			if addr, err := netip.ParseAddr(strings.TrimSpace(ep.GetIp())); err == nil {
				addAddrPort(addr, uint16(ep.GetPrimaryPort()))
			}
		}
		if defaultPort > 0 {
			for _, rawIP := range ready.GetEdgePublicIps() {
				if addr, err := netip.ParseAddr(strings.TrimSpace(rawIP)); err == nil {
					addAddrPort(addr, defaultPort)
				}
			}
		}
	}
	return v4, v6
}

func endpointIsLoopback(endpoint string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(endpoint))
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

func anyStringIPIsLoopback(ips []string) bool {
	for _, raw := range ips {
		if addr, err := netip.ParseAddr(strings.TrimSpace(raw)); err == nil && addr.IsLoopback() {
			return true
		}
	}
	return false
}

func allClientUDPAddrsLoopback(addrs []*net.UDPAddr) bool {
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

func clientPacketConnLocalPort(pc net.PacketConn) uint16 {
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

func isClientPrivateOrLAN(addr netip.Addr) bool {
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
