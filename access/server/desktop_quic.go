package server

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	sharedtransport "github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
)

const (
	desktopQUICTokenTTL     = 30 * time.Second
	desktopQUICAuthTimeout  = 3 * time.Second
	desktopQUICAuthStreamID = "desktop-media-auth"
	desktopQUICAuthReplyOK  = "ok"
	desktopQUICOfferMsgType = "quicMediaOffer"
)

type desktopQUICOffer struct {
	Type       string   `json:"type"`
	Addrs      []string `json:"addrs"`
	CertSHA256 string   `json:"certSha256"`
	Token      string   `json:"token"`
}

type desktopQUICSlot struct {
	token     [32]byte
	resource  *desktopResource
	listener  *quictransport.Listener
	expiresAt time.Time
	timer     *time.Timer
	closeOnce sync.Once
}

func (s *desktopQUICSlot) closeListener() {
	s.closeOnce.Do(func() {
		if s.timer != nil {
			s.timer.Stop()
		}
		if s.listener != nil {
			_ = s.listener.Close()
		}
	})
}

// desktopQUICHub manages per-session ephemeral connected-UDP QUIC listeners for
// low-latency desktop media upgrades. Giving each desktop session its own
// auto-connecting UDP listener lets macOS XNU promote the socket to a 4-tuple
// connected PCB on packet #1 (O(1) kernel lookup instead of walking wildcard
// PCBs), delivering multi-gigabit throughput and sub-millisecond host RTT.
type desktopQUICHub struct {
	cert   tls.Certificate
	logger *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	tokens    map[[32]byte]*desktopQUICSlot
	listeners map[*quictransport.Listener]struct{}
	closed    bool
}

func startDesktopQUICHub(logger *slog.Logger) (*desktopQUICHub, error) {
	if logger == nil {
		logger = slog.Default()
	}
	cert, err := quictransport.GenerateSelfSignedCert()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	hub := &desktopQUICHub{
		cert:      cert,
		logger:    logger,
		ctx:       ctx,
		cancel:    cancel,
		tokens:    make(map[[32]byte]*desktopQUICSlot),
		listeners: make(map[*quictransport.Listener]struct{}),
	}
	logger.Info("desktop QUIC media hub ready (per-session connected UDP)")
	return hub, nil
}

func (hub *desktopQUICHub) Register(resource *desktopResource) ([]byte, [32]byte, bool) {
	if hub == nil || resource == nil {
		return nil, [32]byte{}, false
	}
	listener, err := quictransport.ListenSingleConnectedWithCert("0.0.0.0:0", hub.cert, nil)
	if err != nil {
		hub.logger.Warn("desktop QUIC session listener failed", "error", err)
		return nil, [32]byte{}, false
	}
	addrs := localQUICCandidateAddrs(listener.UDPPort())
	if len(addrs) == 0 {
		_ = listener.Close()
		return nil, [32]byte{}, false
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		_ = listener.Close()
		return nil, [32]byte{}, false
	}

	now := time.Now()
	slot := &desktopQUICSlot{
		token:     token,
		resource:  resource,
		listener:  listener,
		expiresAt: now.Add(desktopQUICTokenTTL),
	}

	hub.mu.Lock()
	if hub.closed {
		hub.mu.Unlock()
		_ = listener.Close()
		return nil, [32]byte{}, false
	}
	for k, existing := range hub.tokens {
		if now.After(existing.expiresAt) {
			delete(hub.tokens, k)
			delete(hub.listeners, existing.listener)
			go existing.closeListener()
		}
	}
	hub.tokens[token] = slot
	hub.listeners[listener] = struct{}{}
	slot.timer = time.AfterFunc(desktopQUICTokenTTL, func() {
		hub.expireToken(token)
	})
	hub.mu.Unlock()

	payload, err := json.Marshal(desktopQUICOffer{
		Type:       desktopQUICOfferMsgType,
		Addrs:      addrs,
		CertSHA256: listener.CertFingerprintHex(),
		Token:      base64.RawStdEncoding.EncodeToString(token[:]),
	})
	if err != nil {
		hub.Unregister(token)
		return nil, [32]byte{}, false
	}
	go hub.acceptSlot(slot)
	return payload, token, true
}

func (hub *desktopQUICHub) expireToken(token [32]byte) {
	hub.mu.Lock()
	slot, ok := hub.tokens[token]
	if ok {
		delete(hub.tokens, token)
		delete(hub.listeners, slot.listener)
	}
	hub.mu.Unlock()
	if ok && slot != nil {
		slot.closeListener()
	}
}

func (hub *desktopQUICHub) Unregister(token [32]byte) {
	if hub == nil {
		return
	}
	hub.expireToken(token)
}

func (hub *desktopQUICHub) consumeToken(raw []byte) *desktopResource {
	if len(raw) != 32 {
		return nil
	}
	var token [32]byte
	copy(token[:], raw)
	now := time.Now()
	hub.mu.Lock()
	slot, ok := hub.tokens[token]
	if ok {
		delete(hub.tokens, token)
	}
	hub.mu.Unlock()
	if !ok || slot == nil || now.After(slot.expiresAt) {
		return nil
	}
	if slot.timer != nil {
		slot.timer.Stop()
	}
	return slot.resource
}

func (hub *desktopQUICHub) releaseListener(listener *quictransport.Listener) {
	if hub == nil || listener == nil {
		return
	}
	hub.mu.Lock()
	delete(hub.listeners, listener)
	hub.mu.Unlock()
	_ = listener.Close()
}

func (hub *desktopQUICHub) Close() error {
	if hub == nil {
		return nil
	}
	hub.mu.Lock()
	hub.closed = true
	toClose := make([]*quictransport.Listener, 0, len(hub.listeners))
	for l := range hub.listeners {
		toClose = append(toClose, l)
	}
	for _, slot := range hub.tokens {
		if slot.timer != nil {
			slot.timer.Stop()
		}
	}
	clear(hub.tokens)
	clear(hub.listeners)
	hub.mu.Unlock()
	hub.cancel()
	for _, l := range toClose {
		_ = l.Close()
	}
	return nil
}

func (hub *desktopQUICHub) acceptSlot(slot *desktopQUICSlot) {
	for {
		sess, err := slot.listener.AcceptSession(hub.ctx)
		if err != nil {
			hub.releaseListener(slot.listener)
			return
		}
		if hub.handleSlotSession(slot, sess) {
			// Upgraded! Keep listener alive only until this QUIC session ends
			// (the underlying connected UDP socket is shared with the session).
			go func() {
				select {
				case <-sess.Done():
				case <-hub.ctx.Done():
				}
				hub.releaseListener(slot.listener)
			}()
			return
		}
		// Unauthorized probe was rejected; demote the UDP socket back to
		// unconnected listening on the same port so the legitimate client can
		// connect next.
		slot.listener.DemoteToListening()
	}
}

func (hub *desktopQUICHub) handleSlotSession(slot *desktopQUICSlot, sess sharedtransport.Session) bool {
	authCtx, cancel := context.WithTimeout(hub.ctx, desktopQUICAuthTimeout)
	defer cancel()

	authStream, err := sess.AcceptStream(authCtx)
	if err != nil {
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return false
	}
	if authStream.Spec().StreamID != desktopQUICAuthStreamID {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return false
	}
	tokenBytes, err := authStream.Recv(authCtx)
	if err != nil {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return false
	}
	// Ensure the presented token matches THIS slot (prevents cross-slot probing).
	if len(tokenBytes) != 32 {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return false
	}
	var presented [32]byte
	copy(presented[:], tokenBytes)
	if presented != slot.token {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return false
	}
	resource := hub.consumeToken(tokenBytes)
	if resource == nil {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return false
	}
	if err := authStream.Send(authCtx, []byte(desktopQUICAuthReplyOK)); err != nil {
		_ = sess.CloseWithReason(sharedtransport.CloseReasonNormal)
		return false
	}
	_ = authStream.CloseWrite()

	media, err := sess.AcceptMedia(authCtx)
	if err != nil {
		_ = sess.CloseWithReason(sharedtransport.CloseReasonNormal)
		return false
	}
	if !resource.upgradeMedia(sess, media) {
		_ = media.Close()
		_ = sess.CloseWithReason(sharedtransport.CloseReasonNormal)
		return false
	}
	hub.logger.Info(
		"desktop media upgraded to QUIC",
		"channel", resource.channel,
		"port", slot.listener.UDPPort(),
		"connected_udp", slot.listener.IsConnectedUDP(),
	)
	return true
}

// localQUICCandidateAddrs enumerates reachable local IP addresses for direct
// LAN QUIC media upgrades. Loopback, link-local (169.254/16), and proxy/TUN
// CGNAT-benchmark ranges (198.18.0.0/15 used by Clash/Surge TUN) are excluded.
func localQUICCandidateAddrs(port int) []string {
	if port <= 0 {
		return nil
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type candidate struct {
		addr     string
		priority int
	}
	seen := make(map[string]struct{})
	var candidates []candidate
	portStr := strconv.Itoa(port)

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, raw := range addrs {
			ipNet, ok := raw.(*net.IPNet)
			if !ok || ipNet == nil || ipNet.IP == nil {
				continue
			}
			ip := ipNet.IP
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				// Skip RFC 2544 benchmark range 198.18.0.0/15 commonly owned by fake-IP TUN proxies.
				if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
					continue
				}
				hostPort := net.JoinHostPort(ip4.String(), portStr)
				if _, dup := seen[hostPort]; dup {
					continue
				}
				seen[hostPort] = struct{}{}
				prio := 2
				if ip4.IsPrivate() {
					prio = 1
				}
				candidates = append(candidates, candidate{addr: hostPort, priority: prio})
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority < candidates[j].priority
		}
		return candidates[i].addr < candidates[j].addr
	})
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.addr)
	}
	return out
}
