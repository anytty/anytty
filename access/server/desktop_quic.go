package server

import (
	"context"
	"crypto/rand"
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
	desktopQUICTokenTTL        = 30 * time.Second
	desktopQUICAuthTimeout     = 3 * time.Second
	desktopQUICAuthStreamID    = "desktop-media-auth"
	desktopQUICAuthReplyOK     = "ok"
	desktopQUICOfferMsgType    = "quicMediaOffer"
)

type desktopQUICOffer struct {
	Type       string   `json:"type"`
	Addrs      []string `json:"addrs"`
	CertSHA256 string   `json:"certSha256"`
	Token      string   `json:"token"`
}

type desktopQUICEntry struct {
	resource  *desktopResource
	expiresAt time.Time
}

// desktopQUICHub owns one ephemeral UDP QUIC listener per access server for
// low-latency desktop media upgrades. Clients receive a single-use 32-byte
// token and exact leaf certificate SHA-256 over the already-authenticated
// desktop control stream, dial directly over QUIC, and upgrade video/audio
// media off WebRTC SCTP without altering authentication or revocation rules.
type desktopQUICHub struct {
	listener *quictransport.Listener
	logger   *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	tokens map[[32]byte]desktopQUICEntry
	closed bool
}

func startDesktopQUICHub(logger *slog.Logger) (*desktopQUICHub, error) {
	if logger == nil {
		logger = slog.Default()
	}
	listener, err := quictransport.ListenEphemeral(":0", nil)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	hub := &desktopQUICHub{
		listener: listener,
		logger:   logger,
		ctx:      ctx,
		cancel:   cancel,
		tokens:   make(map[[32]byte]desktopQUICEntry),
	}
	logger.Info("desktop QUIC media hub listening", "addr", listener.Addr(), "port", listener.UDPPort())
	go hub.acceptLoop()
	return hub, nil
}

func (hub *desktopQUICHub) Register(resource *desktopResource) ([]byte, [32]byte, bool) {
	if hub == nil || resource == nil {
		return nil, [32]byte{}, false
	}
	addrs := localQUICCandidateAddrs(hub.listener.UDPPort())
	if len(addrs) == 0 {
		return nil, [32]byte{}, false
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, [32]byte{}, false
	}

	now := time.Now()
	hub.mu.Lock()
	if hub.closed {
		hub.mu.Unlock()
		return nil, [32]byte{}, false
	}
	for k, entry := range hub.tokens {
		if now.After(entry.expiresAt) {
			delete(hub.tokens, k)
		}
	}
	hub.tokens[token] = desktopQUICEntry{
		resource:  resource,
		expiresAt: now.Add(desktopQUICTokenTTL),
	}
	hub.mu.Unlock()

	payload, err := json.Marshal(desktopQUICOffer{
		Type:       desktopQUICOfferMsgType,
		Addrs:      addrs,
		CertSHA256: hub.listener.CertFingerprintHex(),
		Token:      base64.RawStdEncoding.EncodeToString(token[:]),
	})
	if err != nil {
		hub.Unregister(token)
		return nil, [32]byte{}, false
	}
	return payload, token, true
}

func (hub *desktopQUICHub) Unregister(token [32]byte) {
	if hub == nil {
		return
	}
	hub.mu.Lock()
	delete(hub.tokens, token)
	hub.mu.Unlock()
}

func (hub *desktopQUICHub) consumeToken(raw []byte) *desktopResource {
	if len(raw) != 32 {
		return nil
	}
	var token [32]byte
	copy(token[:], raw)
	now := time.Now()
	hub.mu.Lock()
	entry, ok := hub.tokens[token]
	if ok {
		delete(hub.tokens, token)
	}
	hub.mu.Unlock()
	if !ok || now.After(entry.expiresAt) {
		return nil
	}
	return entry.resource
}

func (hub *desktopQUICHub) Close() error {
	if hub == nil {
		return nil
	}
	hub.mu.Lock()
	hub.closed = true
	clear(hub.tokens)
	hub.mu.Unlock()
	hub.cancel()
	return hub.listener.Close()
}

func (hub *desktopQUICHub) acceptLoop() {
	for {
		sess, err := hub.listener.AcceptSession(hub.ctx)
		if err != nil {
			return
		}
		go hub.handleSession(sess)
	}
}

func (hub *desktopQUICHub) handleSession(sess sharedtransport.Session) {
	authCtx, cancel := context.WithTimeout(hub.ctx, desktopQUICAuthTimeout)
	defer cancel()

	authStream, err := sess.AcceptStream(authCtx)
	if err != nil {
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return
	}
	if authStream.Spec().StreamID != desktopQUICAuthStreamID {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return
	}
	tokenBytes, err := authStream.Recv(authCtx)
	if err != nil {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return
	}
	resource := hub.consumeToken(tokenBytes)
	if resource == nil {
		_ = authStream.Reset(nil)
		_ = sess.CloseWithReason(sharedtransport.CloseReasonHostDenied)
		return
	}
	if err := authStream.Send(authCtx, []byte(desktopQUICAuthReplyOK)); err != nil {
		_ = sess.CloseWithReason(sharedtransport.CloseReasonNormal)
		return
	}
	_ = authStream.CloseWrite()

	media, err := sess.AcceptMedia(authCtx)
	if err != nil {
		_ = sess.CloseWithReason(sharedtransport.CloseReasonNormal)
		return
	}
	if !resource.upgradeMedia(sess, media) {
		_ = media.Close()
		_ = sess.CloseWithReason(sharedtransport.CloseReasonNormal)
		return
	}
	hub.logger.Info("desktop media upgraded to QUIC", "channel", resource.channel)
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
