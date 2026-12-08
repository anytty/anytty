package udppunch

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/shared/netpath"
)

const (
	// DefaultProbeInterval is the interval between /PP probe bursts.
	DefaultProbeInterval = 20 * time.Millisecond

	// DefaultLANWaitWindow is the maximum time the controlling side waits for a
	// pending LAN candidate after receiving a WAN /PA response.
	DefaultLANWaitWindow = 35 * time.Millisecond

	// DefaultIPv6Bonus is the maximum tie-breaker RTT advantage given to WAN
	// IPv6 over WAN IPv4 when comparing lower-RTT WAN paths.
	DefaultIPv6Bonus = 10 * time.Millisecond

	// MaxLearnedPeers caps peer-reflexive (prflx) addresses learned from valid
	// inbound /PP packets per punch session.
	MaxLearnedPeers = 8

	// DefaultLearnedExpiry is how long an unacked learned[] entry stays active.
	DefaultLearnedExpiry = 500 * time.Millisecond

	nominateBurstCount   = 3
	nominateBurstSpacing = 10 * time.Millisecond
	readBufferSize       = 2048
	maxTrackedProbes     = 512
	ipv6WaitMargin       = 5 * time.Millisecond
)

// Socket describes one local UDP socket participating in hole-punching.
type Socket struct {
	Conn   net.PacketConn
	IsIPv6 bool
}

// Candidate describes one remote peer UDP candidate address.
type Candidate struct {
	Addr   *net.UDPAddr
	IsLAN  bool
	IsIPv6 bool
}

// Config configures one UDP hole-punching session.
type Config struct {
	// Controlling selects the nominating (client) role when true and the
	// non-controlling (daemon) role when false.
	Controlling bool

	// Sockets is one or more local UDP sockets (e.g. IPv4 + optional IPv6).
	Sockets []Socket

	// Candidates is the remote peer's candidate list.
	Candidates []Candidate

	// SendToken is stamped on every outbound /PP, /PA, and /PN packet.
	SendToken Token

	// RecvToken is validated in constant time on every inbound /PP, /PA, and /PN
	// packet. Packets with any other token are silently dropped.
	RecvToken Token

	// ProbeInterval sets the interval between /PP bursts (default 20ms).
	ProbeInterval time.Duration

	// LANWaitWindow sets how long a controlling peer holds a WAN /PA while any
	// LAN candidate is still pending (default 35ms).
	LANWaitWindow time.Duration

	// IPv6Bonus sets the tie-breaker RTT bonus given to WAN IPv6 over WAN IPv4
	// (default 10ms; capped at 10ms when unset).
	IPv6Bonus time.Duration

	// AllowPrivateLearned permits RFC1918 / ULA addresses to be added to
	// learned[] when inbound /PP arrives from an unlisted private address.
	AllowPrivateLearned bool

	// CloseUnusedConns closes all non-winning sockets in Sockets before
	// returning a successful Result.
	CloseUnusedConns bool

	// Accepted optionally notifies the non-controlling (daemon) side that an
	// external concurrent QUIC listener already accepted the peer on addr.
	Accepted <-chan *net.UDPAddr
}

// Result is the nominated socket and remote address produced by Punch.
type Result struct {
	Conn       net.PacketConn
	RemoteAddr *net.UDPAddr
	RTT        time.Duration
	IsLAN      bool
	IsIPv6     bool
}

type pathKey struct {
	sockIdx int
	addr    netip.AddrPort
}

type remoteTarget struct {
	addr   *net.UDPAddr
	ap     netip.AddrPort
	isLAN  bool
	isIPv6 bool
}

type learnedPeer struct {
	sockIdx int
	addr    *net.UDPAddr
	ap      netip.AddrPort
	isLAN   bool
	isIPv6  bool
	addedAt time.Time
	acked   bool
}

type sentProbe struct {
	probeID uint64
	sentAt  time.Time
	sockIdx int
	ap      netip.AddrPort
	isLAN   bool
	isIPv6  bool
}

type ackedPath struct {
	sockIdx int
	addr    *net.UDPAddr
	ap      netip.AddrPort
	rtt     time.Duration
	isLAN   bool
	isIPv6  bool
}

type inboundEvent struct {
	sockIdx  int
	fromAddr *net.UDPAddr
	fromAP   netip.AddrPort
	pkt      Packet
	recvAt   time.Time
}

// Punch runs the bidirectional UDP hole-punching state machine until a path is
// nominated or ctx expires.
//
// On success, all internal reader goroutines have exited and the winning
// Result.Conn has its read deadline cleared, ready for immediate handoff to
// quic.DialPacketConn or quic.ListenSinglePacketConn.
func Punch(ctx context.Context, cfg Config) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(cfg.Sockets) == 0 {
		return Result{}, errors.New("udppunch: at least one local socket is required")
	}
	for i, s := range cfg.Sockets {
		if s.Conn == nil {
			return Result{}, errors.New("udppunch: socket has nil PacketConn")
		}
		_ = i
	}
	if cfg.SendToken.IsZero() || cfg.RecvToken.IsZero() {
		return Result{}, errors.New("udppunch: non-zero SendToken and RecvToken are required")
	}

	probeInterval := cfg.ProbeInterval
	if probeInterval <= 0 {
		probeInterval = DefaultProbeInterval
	}
	lanWaitWindow := cfg.LANWaitWindow
	if lanWaitWindow <= 0 {
		lanWaitWindow = DefaultLANWaitWindow
	}
	ipv6Bonus := cfg.IPv6Bonus
	if ipv6Bonus <= 0 {
		ipv6Bonus = DefaultIPv6Bonus
	}

	sockets := make([]Socket, len(cfg.Sockets))
	var hasIPv4Sock, hasIPv6Sock bool
	for i, s := range cfg.Sockets {
		isV6 := s.IsIPv6
		if !isV6 && s.Conn.LocalAddr() != nil {
			if udpAddr, ok := s.Conn.LocalAddr().(*net.UDPAddr); ok && !udpAddr.IP.IsUnspecified() && isIPv6UDPAddr(udpAddr) {
				isV6 = true
			}
		}
		sockets[i] = Socket{Conn: s.Conn, IsIPv6: isV6}
		if isV6 {
			hasIPv6Sock = true
		} else {
			hasIPv4Sock = true
		}
	}

	// Deduplicate remote candidates and index them for fast lookup.
	candidates := make([]remoteTarget, 0, len(cfg.Candidates))
	candByAP := make(map[netip.AddrPort]remoteTarget, len(cfg.Candidates))
	var hasProbeableLAN, hasProbeableWANv6 bool
	for _, c := range cfg.Candidates {
		ap, normAddr, ok := normalizeUDPAddr(c.Addr)
		if !ok {
			continue
		}
		isV6 := c.IsIPv6 || ap.Addr().Is6()
		if prev, exists := candByAP[ap]; exists {
			if c.IsLAN && !prev.isLAN {
				prev.isLAN = true
				candByAP[ap] = prev
				for idx := range candidates {
					if candidates[idx].ap == ap {
						candidates[idx].isLAN = true
						break
					}
				}
			}
			continue
		}
		t := remoteTarget{
			addr:   normAddr,
			ap:     ap,
			isLAN:  c.IsLAN,
			isIPv6: isV6,
		}
		candidates = append(candidates, t)
		candByAP[ap] = t
		if (isV6 && hasIPv6Sock) || (!isV6 && hasIPv4Sock) {
			if t.isLAN {
				hasProbeableLAN = true
			} else if t.isIPv6 {
				hasProbeableWANv6 = true
			}
		}
	}

	// Start one reader goroutine per local socket.
	eventsCh := make(chan inboundEvent, 64)
	stopCh := make(chan struct{})
	var stopped atomic.Bool
	var readerWG sync.WaitGroup

	for idx, sock := range sockets {
		readerWG.Add(1)
		go func(sockIdx int, pc net.PacketConn) {
			defer readerWG.Done()
			buf := make([]byte, readBufferSize)
			for {
				if stopped.Load() {
					return
				}
				n, from, err := pc.ReadFrom(buf)
				if err != nil {
					if stopped.Load() || errors.Is(err, net.ErrClosed) {
						return
					}
					if isTransientReadError(err) {
						continue
					}
					var netErr net.Error
					if errors.Is(err, os.ErrDeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
						if stopped.Load() {
							return
						}
						continue
					}
					return
				}
				if n != PacketSize {
					// Silently ignore non-control packets (including 1200B QUIC
					// Initials or spoofed payloads). Daemon never aborts punch
					// on unauthenticated packets.
					continue
				}
				pkt, ok := DecodePacket(buf[:n])
				if !ok || !pkt.Token.Equal(cfg.RecvToken) {
					continue
				}
				fromAP, fromAddr, ok := normalizeNetAddr(from)
				if !ok {
					continue
				}
				ev := inboundEvent{
					sockIdx:  sockIdx,
					fromAddr: fromAddr,
					fromAP:   fromAP,
					pkt:      pkt,
					recvAt:   time.Now(),
				}
				select {
				case eventsCh <- ev:
				case <-stopCh:
					return
				}
			}
		}(idx, sock.Conn)
	}

	var stopReadersOnce sync.Once
	stopReaders := func() {
		stopReadersOnce.Do(func() {
			stopped.Store(true)
			close(stopCh)
			past := time.Unix(1, 0)
			for _, s := range sockets {
				_ = s.Conn.SetReadDeadline(past)
			}
			readerWG.Wait()
		})
	}
	clearAllDeadlines := func() {
		for _, s := range sockets {
			_ = s.Conn.SetReadDeadline(time.Time{})
		}
	}
	finishWinner := func(winSockIdx int, remote *net.UDPAddr, rtt time.Duration, isLAN, isIPv6 bool) Result {
		stopReaders()
		_ = sockets[winSockIdx].Conn.SetReadDeadline(time.Time{})
		if cfg.CloseUnusedConns {
			for i, s := range sockets {
				if i != winSockIdx {
					_ = s.Conn.Close()
				}
			}
		} else {
			clearAllDeadlines()
		}
		return Result{
			Conn:       sockets[winSockIdx].Conn,
			RemoteAddr: cloneUDPAddr(remote),
			RTT:        rtt,
			IsLAN:      isLAN,
			IsIPv6:     isIPv6,
		}
	}

	// Probe ID generator with random base.
	var probeSeq uint64
	var seedBuf [8]byte
	if _, err := rand.Read(seedBuf[:]); err == nil {
		probeSeq = binary.BigEndian.Uint64(seedBuf[:])
	}
	if probeSeq == 0 {
		probeSeq = 1
	}

	sentProbes := make(map[uint64]sentProbe, 64)
	probeOrder := make([]uint64, 0, maxTrackedProbes)

	sendProbe := func(sockIdx int, to *net.UDPAddr, ap netip.AddrPort, isLAN, isIPv6 bool, now time.Time) {
		probeSeq++
		if probeSeq == 0 {
			probeSeq = 1
		}
		pid := probeSeq
		raw, err := EncodePacket(Packet{
			Kind:    PacketProbe,
			Version: ProtocolVersion,
			Token:   cfg.SendToken,
			ProbeID: pid,
		})
		if err != nil {
			return
		}
		sentProbes[pid] = sentProbe{
			probeID: pid,
			sentAt:  now,
			sockIdx: sockIdx,
			ap:      ap,
			isLAN:   isLAN,
			isIPv6:  isIPv6,
		}
		probeOrder = append(probeOrder, pid)
		if len(probeOrder) > maxTrackedProbes {
			evict := probeOrder[0]
			probeOrder = probeOrder[1:]
			delete(sentProbes, evict)
		}
		_, _ = sockets[sockIdx].Conn.WriteTo(raw[:], to)
	}

	sendAck := func(sockIdx int, to *net.UDPAddr, probeID uint64) {
		raw, err := EncodePacket(Packet{
			Kind:    PacketAck,
			Version: ProtocolVersion,
			Token:   cfg.SendToken,
			ProbeID: probeID,
		})
		if err != nil {
			return
		}
		_, _ = sockets[sockIdx].Conn.WriteTo(raw[:], to)
	}

	sendNominate := func(sockIdx int, to *net.UDPAddr) {
		raw, err := EncodePacket(Packet{
			Kind:    PacketNominate,
			Version: ProtocolVersion,
			Token:   cfg.SendToken,
			ProbeID: 0,
		})
		if err != nil {
			return
		}
		_, _ = sockets[sockIdx].Conn.WriteTo(raw[:], to)
	}

	learned := make([]learnedPeer, 0, MaxLearnedPeers)
	pruneLearned := func(now time.Time) {
		if len(learned) == 0 {
			return
		}
		kept := learned[:0]
		for _, entry := range learned {
			if !entry.acked && now.Sub(entry.addedAt) > DefaultLearnedExpiry {
				continue
			}
			kept = append(kept, entry)
		}
		learned = kept
	}

	findLearnedIdx := func(sockIdx int, ap netip.AddrPort) int {
		for i := range learned {
			if learned[i].sockIdx == sockIdx && learned[i].ap == ap {
				return i
			}
		}
		return -1
	}

	sendBurst := func(now time.Time) {
		pruneLearned(now)
		for sockIdx, sock := range sockets {
			for _, cand := range candidates {
				if sock.IsIPv6 != cand.isIPv6 {
					continue
				}
				sendProbe(sockIdx, cand.addr, cand.ap, cand.isLAN, cand.isIPv6, now)
			}
		}
		for _, entry := range learned {
			sendProbe(entry.sockIdx, entry.addr, entry.ap, entry.isLAN, entry.isIPv6, now)
		}
	}

	acked := make(map[pathKey]ackedPath)
	var nomTimer *time.Timer
	var nomTimerCh <-chan time.Time
	stopNomTimer := func() {
		if nomTimer != nil {
			nomTimer.Stop()
			nomTimer = nil
			nomTimerCh = nil
		}
	}
	defer stopNomTimer()

	scheduleNomTimer := func(d time.Duration) {
		if nomTimer != nil {
			return
		}
		if d <= 0 {
			d = time.Nanosecond
		}
		nomTimer = time.NewTimer(d)
		nomTimerCh = nomTimer.C
	}

	hasUnansweredWANv6 := func() bool {
		if !hasProbeableWANv6 {
			return false
		}
		for _, c := range candidates {
			if c.isLAN || !c.isIPv6 {
				continue
			}
			var got bool
			for k := range acked {
				if k.addr == c.ap {
					got = true
					break
				}
			}
			if !got {
				return true
			}
		}
		return false
	}

	selectBestAcked := func() (ackedPath, bool) {
		var (
			best    ackedPath
			hasBest bool
		)
		scoreOf := func(p ackedPath) time.Duration {
			s := p.rtt
			if p.isIPv6 {
				s -= ipv6Bonus
				if s < 0 {
					s = 0
				}
			}
			return s
		}
		for _, p := range acked {
			if !hasBest {
				best = p
				hasBest = true
				continue
			}
			if p.isLAN != best.isLAN {
				if p.isLAN {
					best = p
				}
				continue
			}
			ps := scoreOf(p)
			bs := scoreOf(best)
			if ps < bs || (ps == bs && p.isIPv6 && !best.isIPv6) || (ps == bs && p.isIPv6 == best.isIPv6 && p.rtt < best.rtt) {
				best = p
			}
		}
		return best, hasBest
	}

	nominateWinner := func(win ackedPath) (Result, error) {
		stopNomTimer()
		for i := 0; i < nominateBurstCount; i++ {
			sendNominate(win.sockIdx, win.addr)
			if i == nominateBurstCount-1 {
				break
			}
			spacer := time.NewTimer(nominateBurstSpacing)
			doneSpacing := false
			for !doneSpacing {
				select {
				case <-ctx.Done():
					spacer.Stop()
					stopReaders()
					clearAllDeadlines()
					return Result{}, ctx.Err()
				case ev := <-eventsCh:
					if ev.pkt.Kind == PacketProbe {
						sendAck(ev.sockIdx, ev.fromAddr, ev.pkt.ProbeID)
					}
				case <-spacer.C:
					doneSpacing = true
				}
			}
		}
		return finishWinner(win.sockIdx, win.addr, win.rtt, win.isLAN, win.isIPv6), nil
	}

	// Send initial /PP burst at t=0.
	sendBurst(time.Now())

	ticker := time.NewTicker(probeInterval)
	defer ticker.Stop()

	var acceptedCh <-chan *net.UDPAddr
	if !cfg.Controlling {
		acceptedCh = cfg.Accepted
	}

	for {
		select {
		case <-ctx.Done():
			stopReaders()
			clearAllDeadlines()
			return Result{}, ctx.Err()

		case <-ticker.C:
			sendBurst(time.Now())

		case <-nomTimerCh:
			stopNomTimer()
			if win, ok := selectBestAcked(); ok {
				return nominateWinner(win)
			}

		case accAddr, ok := <-acceptedCh:
			if !ok {
				acceptedCh = nil
				continue
			}
			if accAddr == nil {
				continue
			}
			ap, normAddr, valid := normalizeUDPAddr(accAddr)
			if !valid {
				continue
			}
			isV6 := ap.Addr().Is6()
			sockIdx := -1
			isLAN := false
			var rtt time.Duration
			var foundAcked bool
			for k, p := range acked {
				if k.addr != ap {
					continue
				}
				if !foundAcked || p.rtt < rtt {
					foundAcked = true
					sockIdx = k.sockIdx
					isLAN = p.isLAN
					rtt = p.rtt
				}
			}
			if sockIdx < 0 {
				for _, entry := range learned {
					if entry.ap == ap {
						sockIdx = entry.sockIdx
						isLAN = entry.isLAN
						break
					}
				}
			}
			if sockIdx < 0 {
				sockIdx = findMatchingSocket(sockets, isV6)
			}
			if cand, exists := candByAP[ap]; exists && cand.isLAN {
				isLAN = true
			}
			return finishWinner(sockIdx, normAddr, rtt, isLAN, sockets[sockIdx].IsIPv6), nil

		case ev := <-eventsCh:
			switch ev.pkt.Kind {
			case PacketProbe:
				// Immediately send Triggered /PA echoing probeID.
				sendAck(ev.sockIdx, ev.fromAddr, ev.pkt.ProbeID)

				// Learn peer-reflexive (prflx) sender if not already known.
				if _, known := candByAP[ev.fromAP]; !known {
					if findLearnedIdx(ev.sockIdx, ev.fromAP) < 0 {
						pruneLearned(ev.recvAt)
						if len(learned) < MaxLearnedPeers && isAcceptableLearnedAddr(ev.fromAP.Addr(), cfg.AllowPrivateLearned) {
							entry := learnedPeer{
								sockIdx: ev.sockIdx,
								addr:    ev.fromAddr,
								ap:      ev.fromAP,
								isLAN:   isPrivateAddr(ev.fromAP.Addr()),
								isIPv6:  sockets[ev.sockIdx].IsIPv6,
								addedAt: ev.recvAt,
								acked:   false,
							}
							learned = append(learned, entry)
							// Immediately trigger a check back to the newly learned address.
							sendProbe(entry.sockIdx, entry.addr, entry.ap, entry.isLAN, entry.isIPv6, ev.recvAt)
						}
					}
				}

			case PacketAck:
				sent, ok := sentProbes[ev.pkt.ProbeID]
				if !ok || ev.sockIdx != sent.sockIdx {
					// Unknown probeID or cross-socket mismatch: reject spoofed/replayed /PA.
					continue
				}
				rtt := ev.recvAt.Sub(sent.sentAt)
				if rtt < 0 {
					rtt = 0
				}

				if idx := findLearnedIdx(ev.sockIdx, ev.fromAP); idx >= 0 {
					learned[idx].acked = true
				}

				isLAN := false
				if ev.fromAP == sent.ap {
					isLAN = sent.isLAN
				} else if cand, known := candByAP[ev.fromAP]; known {
					isLAN = cand.isLAN
				} else {
					isLAN = isPrivateAddr(ev.fromAP.Addr())
				}
				isIPv6 := sockets[ev.sockIdx].IsIPv6

				pk := pathKey{sockIdx: ev.sockIdx, addr: ev.fromAP}
				if existing, exists := acked[pk]; !exists || rtt < existing.rtt {
					acked[pk] = ackedPath{
						sockIdx: ev.sockIdx,
						addr:    ev.fromAddr,
						ap:      ev.fromAP,
						rtt:     rtt,
						isLAN:   isLAN,
						isIPv6:  isIPv6,
					}
				}

				if !cfg.Controlling {
					continue
				}

				// Controlling side nomination rules:
				// 1. LAN candidate responds -> nominate immediately (0ms)!
				if isLAN {
					return nominateWinner(acked[pk])
				}

				// 2. WAN candidate responds while LAN candidate is still pending ->
				// hold LANWaitWindow (default 35ms) to prefer LAN if it answers.
				if hasProbeableLAN {
					scheduleNomTimer(lanWaitWindow)
					continue
				}

				// 3. No LAN candidates pending: if WAN IPv4 responded while a WAN
				// IPv6 candidate is still unanswered, wait briefly (IPv6Bonus + margin)
				// so a lower-effective-RTT IPv6 path can win; otherwise nominate now!
				if !isIPv6 && hasUnansweredWANv6() {
					scheduleNomTimer(ipv6Bonus + ipv6WaitMargin)
					continue
				}

				// Either IPv6 won/responded or all opposite-family WAN candidates
				// have answered -> pick best WAN immediately!
				if win, ok := selectBestAcked(); ok {
					return nominateWinner(win)
				}

			case PacketNominate:
				if cfg.Controlling {
					continue
				}
				isLAN := false
				if cand, known := candByAP[ev.fromAP]; known {
					isLAN = cand.isLAN
				} else if idx := findLearnedIdx(ev.sockIdx, ev.fromAP); idx >= 0 {
					isLAN = learned[idx].isLAN
				}
				var rtt time.Duration
				if p, exists := acked[pathKey{sockIdx: ev.sockIdx, addr: ev.fromAP}]; exists {
					rtt = p.rtt
				}
				return finishWinner(ev.sockIdx, ev.fromAddr, rtt, isLAN, sockets[ev.sockIdx].IsIPv6), nil
			}
		}
	}
}

func isAcceptableLearnedAddr(addr netip.Addr, allowPrivate bool) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || netpath.IsFakeIP(addr) {
		return false
	}
	if !allowPrivate && isPrivateAddr(addr) {
		return false
	}
	return true
}

func isPrivateAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if addr.IsPrivate() {
		return true
	}
	// RFC 6598 Shared Address Space (100.64.0.0/10) is carrier-grade private.
	if addr.Is4() {
		b := addr.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return true
		}
	}
	return false
}

func isIPv6UDPAddr(addr *net.UDPAddr) bool {
	if addr == nil || addr.IP == nil {
		return false
	}
	return addr.IP.To4() == nil && len(addr.IP) == net.IPv6len
}

func normalizeUDPAddr(addr *net.UDPAddr) (netip.AddrPort, *net.UDPAddr, bool) {
	if addr == nil || addr.Port <= 0 || addr.Port > 65535 {
		return netip.AddrPort{}, nil, false
	}
	ip, ok := netip.AddrFromSlice(addr.IP)
	if !ok {
		return netip.AddrPort{}, nil, false
	}
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() {
		return netip.AddrPort{}, nil, false
	}
	ap := netip.AddrPortFrom(ip, uint16(addr.Port))
	return ap, &net.UDPAddr{
		IP:   net.IP(ip.AsSlice()),
		Port: addr.Port,
		Zone: addr.Zone,
	}, true
}

func normalizeNetAddr(addr net.Addr) (netip.AddrPort, *net.UDPAddr, bool) {
	if addr == nil {
		return netip.AddrPort{}, nil, false
	}
	if udpAddr, ok := addr.(*net.UDPAddr); ok {
		return normalizeUDPAddr(udpAddr)
	}
	ap, err := netip.ParseAddrPort(addr.String())
	if err != nil || ap.Port() == 0 {
		return netip.AddrPort{}, nil, false
	}
	ip := ap.Addr().Unmap()
	ap = netip.AddrPortFrom(ip, ap.Port())
	return ap, &net.UDPAddr{
		IP:   net.IP(ip.AsSlice()),
		Port: int(ap.Port()),
	}, true
}

func cloneUDPAddr(addr *net.UDPAddr) *net.UDPAddr {
	if addr == nil {
		return nil
	}
	ipCopy := make(net.IP, len(addr.IP))
	copy(ipCopy, addr.IP)
	return &net.UDPAddr{
		IP:   ipCopy,
		Port: addr.Port,
		Zone: addr.Zone,
	}
}

func findMatchingSocket(sockets []Socket, isIPv6 bool) int {
	for i, s := range sockets {
		if s.IsIPv6 == isIPv6 {
			return i
		}
	}
	return 0
}
