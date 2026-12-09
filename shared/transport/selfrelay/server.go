package selfrelay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/shared/netpath"
	"github.com/anytty/anytty/shared/transport/udprelay"
)

const (
	maxUDPPacketSize     = 65536
	maxJSONBodyBytes     = 64 << 10
	reapInterval         = 30 * time.Second
	maxDeviceTTL         = 24 * time.Hour
	maxSessionTTL        = 7 * 24 * time.Hour
	maxPendingSessions   = 256
	maxRegisteredDevices = 1024
	maxRelaySessions     = 4096

	stunPerIPRatePerSec  = 10.0
	stunPerIPBurst       = 20.0
	stunGlobalRatePerSec = 1000.0
	stunGlobalBurst      = 1000.0
	stunMaxTrackedIPs    = 4096
	stunIdleEvictAfter   = 5 * time.Minute
)

type stunIPBucket struct {
	tokens float64
	last   time.Time
}

type stunRateLimiter struct {
	mu           sync.Mutex
	perIPRate    float64
	perIPBurst   float64
	globalRate   float64
	globalBurst  float64
	globalTokens float64
	globalLast   time.Time
	maxEntries   int
	entries      map[netip.Addr]*stunIPBucket
}

func newSTUNRateLimiter(now time.Time) *stunRateLimiter {
	return &stunRateLimiter{
		perIPRate:    stunPerIPRatePerSec,
		perIPBurst:   stunPerIPBurst,
		globalRate:   stunGlobalRatePerSec,
		globalBurst:  stunGlobalBurst,
		globalTokens: stunGlobalBurst,
		globalLast:   now,
		maxEntries:   stunMaxTrackedIPs,
		entries:      make(map[netip.Addr]*stunIPBucket),
	}
}

func (l *stunRateLimiter) allow(ip netip.Addr, now time.Time) bool {
	if l == nil || !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	l.mu.Lock()
	defer l.mu.Unlock()

	if elapsed := now.Sub(l.globalLast).Seconds(); elapsed > 0 {
		l.globalTokens += elapsed * l.globalRate
		if l.globalTokens > l.globalBurst {
			l.globalTokens = l.globalBurst
		}
		l.globalLast = now
	}
	if l.globalTokens < 1.0 {
		return false
	}

	entry, exists := l.entries[ip]
	if !exists {
		if len(l.entries) >= l.maxEntries {
			l.pruneLocked(now)
		}
		if len(l.entries) >= l.maxEntries {
			return false
		}
		entry = &stunIPBucket{
			tokens: l.perIPBurst,
			last:   now,
		}
		l.entries[ip] = entry
	} else if elapsed := now.Sub(entry.last).Seconds(); elapsed > 0 {
		entry.tokens += elapsed * l.perIPRate
		if entry.tokens > l.perIPBurst {
			entry.tokens = l.perIPBurst
		}
		entry.last = now
	}
	if entry.tokens < 1.0 {
		return false
	}
	entry.tokens -= 1.0
	l.globalTokens -= 1.0
	return true
}

func (l *stunRateLimiter) prune(now time.Time) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.pruneLocked(now)
	l.mu.Unlock()
}

func (l *stunRateLimiter) pruneLocked(now time.Time) {
	for ip, entry := range l.entries {
		if now.Sub(entry.last) >= stunIdleEvictAfter {
			delete(l.entries, ip)
		}
	}
}

// ServerConfig configures a standalone single-endpoint self-hosted Relay.
type ServerConfig struct {
	// ListenAddr is the UDP bind address for fixed-header QUIC relay forwarding
	// and RFC 5389 STUN Binding responses (default ":41102").
	ListenAddr string

	// SignalListenAddr is the TCP bind address for the authenticated HTTP/JSON
	// signaling and device discovery API (default ":41103").
	SignalListenAddr string

	// PublicIP is the literal IPv4/IPv6 address advertised to peers in
	// relay_endpoint. When empty, the bound UDP socket IP is used (or 127.0.0.1
	// when bound to an unspecified address such as 0.0.0.0 or ::).
	PublicIP string

	// Secret is the shared Bearer token required on all /v1/* signaling
	// endpoints. Start refuses to launch with an empty Secret unless
	// AllowInsecureDev is explicitly set to true.
	Secret string

	// AllowInsecureDev explicitly allows starting without a Secret for local
	// development only. Never enable on a public network.
	AllowInsecureDev bool

	// TLSCertFile and TLSKeyFile optionally enable HTTPS on SignalListenAddr.
	// Either both must be set or neither.
	TLSCertFile string
	TLSKeyFile  string

	// DeviceTTL is the default daemon registration TTL (default 60s).
	DeviceTTL time.Duration
	// SessionTTL is the default UDP relay session lifetime (default 12h).
	SessionTTL time.Duration
	// PollTimeout is the maximum long-poll duration for /v1/devices/{id}/poll
	// (default 25s).
	PollTimeout time.Duration

	// Now optionally overrides time.Now for deterministic tests.
	Now func() time.Time
	// Logger optionally receives structured lifecycle logs.
	Logger *slog.Logger
}

type registeredDevice struct {
	info    DeviceInfo
	pending []PendingSession
	notify  chan struct{}
}

// Server runs the open-source single-endpoint self-hosted Relay:
//   - UDP data plane: udprelay.Server (zero rate limits, zero concurrency
//     limits, zero feature restrictions) + stdlib RFC 5389 STUN Binding
//     responder on one UDP port.
//   - HTTP(S) signaling plane: Bearer-authenticated device registration,
//     listing, session token minting, and long-poll delivery.
type Server struct {
	udpConn          *net.UDPConn
	relay            *udprelay.Server
	stunLimiter      *stunRateLimiter
	signalListener   net.Listener
	httpServer       *http.Server
	relayEndpoint    string
	tlsEnabled       bool
	secretHash       [sha256.Size]byte
	hasSecret        bool
	allowInsecureDev bool
	deviceTTL        time.Duration
	sessionTTL       time.Duration
	pollTimeout      time.Duration
	now              func() time.Time
	logger           *slog.Logger

	mu      sync.Mutex
	devices map[string]*registeredDevice

	closedFlag atomic.Bool
	closedCh   chan struct{}
	udpDone    chan struct{}
	httpDone   chan struct{}
	reapDone   chan struct{}
	closeOnce  sync.Once
	closeErr   error
}

// Start binds the UDP data-plane socket and HTTP(S) signaling listener and
// starts serving immediately.
func Start(cfg ServerConfig) (*Server, error) {
	cfg.ListenAddr = strings.TrimSpace(cfg.ListenAddr)
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = DefaultListenAddr
	}
	cfg.SignalListenAddr = strings.TrimSpace(cfg.SignalListenAddr)
	if cfg.SignalListenAddr == "" {
		cfg.SignalListenAddr = DefaultSignalListenAddr
	}
	cfg.PublicIP = strings.TrimSpace(cfg.PublicIP)
	cfg.TLSCertFile = strings.TrimSpace(cfg.TLSCertFile)
	cfg.TLSKeyFile = strings.TrimSpace(cfg.TLSKeyFile)

	if strings.TrimSpace(cfg.Secret) == "" && !cfg.AllowInsecureDev {
		return nil, errors.New("selfrelay: --secret (or ANYTTY_RELAY_SECRET) is required; pass AllowInsecureDev only for local development")
	}
	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		return nil, errors.New("selfrelay: --tls-cert and --tls-key must be configured together")
	}

	var advertisedIP netip.Addr
	if cfg.PublicIP != "" {
		parsed, err := netip.ParseAddr(cfg.PublicIP)
		if err != nil || !parsed.IsValid() || parsed.IsUnspecified() || parsed.IsMulticast() || parsed.Zone() != "" {
			return nil, fmt.Errorf("selfrelay: --public-ip %q must be a valid literal IP address", cfg.PublicIP)
		}
		advertisedIP = parsed.Unmap()
	}

	var tlsConf *tls.Config
	if cfg.TLSCertFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			return nil, fmt.Errorf("selfrelay: load TLS keypair: %w", err)
		}
		tlsConf = &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{cert},
		}
	}

	deviceTTL := cfg.DeviceTTL
	if deviceTTL <= 0 {
		deviceTTL = DefaultDeviceTTL
	}
	sessionTTL := cfg.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = DefaultSessionTTL
	}
	pollTimeout := cfg.PollTimeout
	if pollTimeout <= 0 {
		pollTimeout = DefaultPollTimeout
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	udpAddr, err := net.ResolveUDPAddr("udp", cfg.ListenAddr)
	if err != nil {
		return nil, fmt.Errorf("selfrelay: resolve UDP listen address: %w", err)
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, fmt.Errorf("selfrelay: listen UDP %q: %w", cfg.ListenAddr, err)
	}
	netpath.TuneUDPBuffers(udpConn)
	netpath.DisableUDPConnReset(udpConn)

	boundUDP := udpConn.LocalAddr().(*net.UDPAddr)
	if !advertisedIP.IsValid() {
		if ip, ok := netip.AddrFromSlice(boundUDP.IP); ok {
			ip = ip.Unmap()
			if ip.IsValid() && !ip.IsUnspecified() {
				advertisedIP = ip
			}
		}
		if !advertisedIP.IsValid() {
			advertisedIP = netip.MustParseAddr("127.0.0.1")
		}
	}
	relayEndpoint := netip.AddrPortFrom(advertisedIP, uint16(boundUDP.Port)).String()

	rawListener, err := net.Listen("tcp", cfg.SignalListenAddr)
	if err != nil {
		_ = udpConn.Close()
		return nil, fmt.Errorf("selfrelay: listen signaling TCP %q: %w", cfg.SignalListenAddr, err)
	}
	signalListener := rawListener
	if tlsConf != nil {
		signalListener = tls.NewListener(rawListener, tlsConf)
	}

	s := &Server{
		udpConn:          udpConn,
		relay:            udprelay.NewServer(udpConn, udprelay.ServerConfig{Now: nowFn, MaxSessions: maxRelaySessions}),
		stunLimiter:      newSTUNRateLimiter(nowFn().UTC()),
		signalListener:   signalListener,
		relayEndpoint:    relayEndpoint,
		tlsEnabled:       tlsConf != nil,
		hasSecret:        strings.TrimSpace(cfg.Secret) != "",
		allowInsecureDev: cfg.AllowInsecureDev,
		deviceTTL:        deviceTTL,
		sessionTTL:       sessionTTL,
		pollTimeout:      pollTimeout,
		now:              nowFn,
		logger:           cfg.Logger,
		devices:          make(map[string]*registeredDevice),
		closedCh:         make(chan struct{}),
		udpDone:          make(chan struct{}),
		httpDone:         make(chan struct{}),
		reapDone:         make(chan struct{}),
	}
	if s.hasSecret {
		s.secretHash = sha256.Sum256([]byte(cfg.Secret))
	}

	s.httpServer = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go s.serveUDP()
	go s.serveHTTP()
	go s.reapLoop()

	if s.logger != nil {
		s.logger.Info("self-hosted relay started",
			"udp_addr", s.UDPAddr(),
			"signal_addr", s.SignalAddr(),
			"relay_endpoint", s.relayEndpoint,
			"tls", s.tlsEnabled,
		)
	}
	return s, nil
}

// UDPAddr returns the bound UDP data-plane listen address.
func (s *Server) UDPAddr() string {
	if s == nil || s.udpConn == nil || s.udpConn.LocalAddr() == nil {
		return ""
	}
	return s.udpConn.LocalAddr().String()
}

// SignalAddr returns the bound TCP signaling listen address.
func (s *Server) SignalAddr() string {
	if s == nil || s.signalListener == nil || s.signalListener.Addr() == nil {
		return ""
	}
	return s.signalListener.Addr().String()
}

// SignalURL returns the base http:// or https:// URL for this server's bound
// signaling listener.
func (s *Server) SignalURL() string {
	scheme := "http"
	if s != nil && s.tlsEnabled {
		scheme = "https"
	}
	return scheme + "://" + s.SignalAddr()
}

// RelayEndpoint returns the literal IP:port UDP relay endpoint advertised to
// clients and daemons.
func (s *Server) RelayEndpoint() string {
	if s == nil {
		return ""
	}
	return s.relayEndpoint
}

// TLSEnabled reports whether the signaling HTTP listener uses TLS.
func (s *Server) TLSEnabled() bool {
	return s != nil && s.tlsEnabled
}

// SessionCount returns the number of currently active UDP relay sessions.
func (s *Server) SessionCount() int {
	if s == nil || s.relay == nil {
		return 0
	}
	return s.relay.SessionCount()
}

// Close gracefully shuts down the HTTP signaling server, UDP relay loop, and
// background reaper.
func (s *Server) Close(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	s.closeOnce.Do(func() {
		s.closedFlag.Store(true)
		close(s.closedCh)

		var errs []error
		if s.httpServer != nil {
			if err := s.httpServer.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errs = append(errs, err)
				_ = s.httpServer.Close()
			}
		}
		if s.signalListener != nil {
			if err := s.signalListener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
		}
		if s.udpConn != nil {
			if err := s.udpConn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
		}
		if s.udpDone != nil {
			<-s.udpDone
		}
		if s.httpDone != nil {
			<-s.httpDone
		}
		if s.reapDone != nil {
			<-s.reapDone
		}
		if s.relay != nil {
			if err := s.relay.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		s.closeErr = errors.Join(errs...)
	})
	return s.closeErr
}

func (s *Server) serveHTTP() {
	defer close(s.httpDone)
	_ = s.httpServer.Serve(s.signalListener)
}

func (s *Server) serveUDP() {
	defer close(s.udpDone)
	buf := make([]byte, maxUDPPacketSize)
	for {
		n, raddr, err := s.udpConn.ReadFromUDP(buf)
		if err != nil {
			if s.closedFlag.Load() || errors.Is(err, net.ErrClosed) {
				return
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			continue
		}
		s.handleUDPPacket(buf[:n], raddr)
	}
}

func (s *Server) handleUDPPacket(pkt []byte, raddr *net.UDPAddr) {
	if len(pkt) == 0 || raddr == nil {
		return
	}
	// 1. Fixed-header 20B UDP Relay datagrams (0x00, 'A', 'R', '1').
	if udprelay.IsRelayPacket(pkt) {
		s.relay.HandlePacket(pkt, raddr)
		return
	}
	// 2. Rate-limited stdlib RFC 5389 STUN Binding Request responder.
	if txID, ok := netpath.ParseSTUNBindingRequest(pkt); ok {
		if ip, valid := netip.AddrFromSlice(raddr.IP); valid && raddr.Port > 0 && raddr.Port <= 65535 {
			ap := netip.AddrPortFrom(ip.Unmap(), uint16(raddr.Port))
			if s.stunLimiter != nil && !s.stunLimiter.allow(ap.Addr(), s.now().UTC()) {
				return
			}
			if resp, err := netpath.BuildSTUNBindingSuccess(txID, ap); err == nil {
				_, _ = s.udpConn.WriteToUDP(resp, raddr)
			}
		}
	}
}

func (s *Server) reapLoop() {
	defer close(s.reapDone)
	ticker := time.NewTicker(reapInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.closedCh:
			return
		case <-ticker.C:
			s.reapExpired(s.now().UTC())
		}
	}
}

func (s *Server) reapExpired(now time.Time) {
	if s.relay != nil {
		s.relay.ReapExpired(now)
	}
	if s.stunLimiter != nil {
		s.stunLimiter.prune(now)
	}
	s.mu.Lock()
	s.pruneExpiredDevicesLocked(now)
	s.mu.Unlock()
}

func (s *Server) deleteExpiredDeviceLocked(id string, dev *registeredDevice) {
	for _, p := range dev.pending {
		if s.relay != nil {
			s.relay.RemoveSession(p.SessionID)
		}
	}
	dev.pending = nil
	if dev.notify != nil {
		close(dev.notify)
		dev.notify = nil
	}
	delete(s.devices, id)
}

func (s *Server) pruneExpiredDevicesLocked(now time.Time) {
	for id, dev := range s.devices {
		if !dev.info.ExpiresAt.After(now) {
			s.deleteExpiredDeviceLocked(id, dev)
			continue
		}
		if len(dev.pending) > 0 {
			kept := dev.pending[:0]
			for _, p := range dev.pending {
				if p.ExpiresAt.After(now) {
					kept = append(kept, p)
				} else if s.relay != nil {
					s.relay.RemoveSession(p.SessionID)
				}
			}
			dev.pending = kept
		}
	}
}

// ServeHTTP dispatches /healthz and authenticated /v1/* signaling endpoints.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}

	if !strings.HasPrefix(r.URL.Path, "/v1/") {
		writeJSONError(w, http.StatusNotFound, "not found")
		return
	}
	if !s.authorize(r) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="anytty-selfrelay"`)
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	escapedPath := r.URL.EscapedPath()
	switch {
	case escapedPath == "/v1/devices/register":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.handleRegisterDevice(w, r)
	case escapedPath == "/v1/devices":
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.handleListDevices(w, r)
	case escapedPath == "/v1/sessions":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.handleCreateSession(w, r)
	case strings.HasPrefix(escapedPath, "/v1/devices/") && strings.HasSuffix(escapedPath, "/poll"):
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		rawID := strings.TrimPrefix(escapedPath, "/v1/devices/")
		rawID = strings.TrimSuffix(rawID, "/poll")
		if strings.Contains(rawID, "/") || strings.TrimSpace(rawID) == "" {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}
		deviceID, err := url.PathUnescape(rawID)
		if err != nil || strings.TrimSpace(deviceID) == "" || strings.Contains(deviceID, "/") {
			writeJSONError(w, http.StatusBadRequest, "invalid device_id")
			return
		}
		s.handlePollDevice(w, r, strings.TrimSpace(deviceID))
	default:
		writeJSONError(w, http.StatusNotFound, "not found")
	}
}

func (s *Server) authorize(r *http.Request) bool {
	if !s.hasSecret && s.allowInsecureDev {
		return true
	}
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || !strings.EqualFold(auth[:len(prefix)], prefix) {
		return false
	}
	provided := sha256.Sum256([]byte(auth[len(prefix):]))
	return subtle.ConstantTimeCompare(provided[:], s.secretHash[:]) == 1
}

func (s *Server) handleRegisterDevice(w http.ResponseWriter, r *http.Request) {
	var req RegisterDeviceRequest
	if err := decodeJSONBody(r.Body, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" || strings.Contains(deviceID, "/") {
		writeJSONError(w, http.StatusBadRequest, "valid device_id is required")
		return
	}
	ttl := s.deviceTTL
	if req.TTLSeconds > 0 {
		ttl = time.Duration(req.TTLSeconds) * time.Second
		if ttl > maxDeviceTTL {
			ttl = maxDeviceTTL
		}
	}
	now := s.now().UTC()
	info := DeviceInfo{
		DeviceID:     deviceID,
		Name:         strings.TrimSpace(req.Name),
		Candidates:   append([]string(nil), req.Candidates...),
		RegisteredAt: now,
		ExpiresAt:    now.Add(ttl),
	}

	s.mu.Lock()
	s.pruneExpiredDevicesLocked(now)
	dev, exists := s.devices[deviceID]
	if !exists {
		if len(s.devices) >= maxRegisteredDevices {
			s.mu.Unlock()
			writeJSONError(w, http.StatusTooManyRequests, "too many registered devices")
			return
		}
		dev = &registeredDevice{notify: make(chan struct{})}
		s.devices[deviceID] = dev
	}
	dev.info = info
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, RegisterDeviceResponse{Device: info})
}

func (s *Server) handleListDevices(w http.ResponseWriter, _ *http.Request) {
	now := s.now().UTC()
	s.mu.Lock()
	s.pruneExpiredDevicesLocked(now)
	devices := make([]DeviceInfo, 0, len(s.devices))
	for _, dev := range s.devices {
		cp := dev.info
		cp.Candidates = append([]string(nil), dev.info.Candidates...)
		devices = append(devices, cp)
	}
	s.mu.Unlock()

	sort.Slice(devices, func(i, j int) bool {
		return devices[i].DeviceID < devices[j].DeviceID
	})
	writeJSON(w, http.StatusOK, ListDevicesResponse{
		Devices:       devices,
		RelayEndpoint: s.relayEndpoint,
	})
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req CreateSessionRequest
	if err := decodeJSONBody(r.Body, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" {
		writeJSONError(w, http.StatusBadRequest, "device_id is required")
		return
	}
	ttl := s.sessionTTL
	if req.TTLSeconds > 0 {
		ttl = time.Duration(req.TTLSeconds) * time.Second
		if ttl > maxSessionTTL {
			ttl = maxSessionTTL
		}
	}

	sessionID, err := randomHexID(16)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to mint session id")
		return
	}
	clientToken, err := udprelay.NewToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to mint client token")
		return
	}
	var daemonToken [udprelay.TokenSize]byte
	for {
		daemonToken, err = udprelay.NewToken()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to mint daemon token")
			return
		}
		if daemonToken != clientToken {
			break
		}
	}

	now := s.now().UTC()
	expiresAt := now.Add(ttl)

	// Verify target device is online before registering the relay session.
	s.mu.Lock()
	dev, exists := s.devices[deviceID]
	if !exists || !dev.info.ExpiresAt.After(now) {
		if exists {
			s.deleteExpiredDeviceLocked(deviceID, dev)
		}
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "device is offline or not registered")
		return
	}
	sessionCfg := udprelay.SessionConfig{
		SessionID:   sessionID,
		ClientToken: clientToken,
		DaemonToken: daemonToken,
		ExpiresAt:   expiresAt,
	}
	// Register on udprelay.Server with AllowPacket: nil (ZERO rate limits!).
	if err := s.relay.RegisterSession(sessionCfg); err != nil {
		s.relay.ReapExpired(now)
		if retryErr := s.relay.RegisterSession(sessionCfg); retryErr != nil {
			s.mu.Unlock()
			writeJSONError(w, http.StatusServiceUnavailable, retryErr.Error())
			return
		}
	}
	pending := PendingSession{
		SessionID:     sessionID,
		DeviceID:      deviceID,
		ClientID:      strings.TrimSpace(req.ClientID),
		RelayEndpoint: s.relayEndpoint,
		DaemonToken:   EncodeTokenHex(daemonToken),
		ExpiresAt:     expiresAt,
	}
	if len(dev.pending) >= maxPendingSessions {
		evicted := dev.pending[0]
		s.relay.RemoveSession(evicted.SessionID)
		copy(dev.pending, dev.pending[1:])
		dev.pending[len(dev.pending)-1] = pending
	} else {
		dev.pending = append(dev.pending, pending)
	}
	close(dev.notify)
	dev.notify = make(chan struct{})
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, CreateSessionResponse{
		SessionID:     sessionID,
		DeviceID:      deviceID,
		RelayEndpoint: s.relayEndpoint,
		ClientToken:   EncodeTokenHex(clientToken),
		ExpiresAt:     expiresAt,
	})
}

func (s *Server) handlePollDevice(w http.ResponseWriter, r *http.Request, deviceID string) {
	timeout := s.pollTimeout
	if raw := strings.TrimSpace(r.URL.Query().Get("timeout_ms")); raw != "" {
		if ms, err := strconv.Atoi(raw); err == nil && ms >= 0 {
			parsed := time.Duration(ms) * time.Millisecond
			if parsed < timeout {
				timeout = parsed
			}
		}
	}

	var timer *time.Timer
	var timerCh <-chan time.Time
	if timeout > 0 {
		timer = time.NewTimer(timeout)
		defer timer.Stop()
		timerCh = timer.C
	}

	for {
		now := s.now().UTC()
		s.mu.Lock()
		dev, exists := s.devices[deviceID]
		if !exists || !dev.info.ExpiresAt.After(now) {
			if exists {
				s.deleteExpiredDeviceLocked(deviceID, dev)
			}
			s.mu.Unlock()
			writeJSONError(w, http.StatusNotFound, "device is not registered")
			return
		}
		if len(dev.pending) > 0 {
			var ready []PendingSession
			for _, p := range dev.pending {
				if p.ExpiresAt.After(now) {
					ready = append(ready, p)
				}
			}
			dev.pending = nil
			if len(ready) > 0 {
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, PollResponse{Sessions: ready})
				return
			}
		}
		if timeout == 0 {
			s.mu.Unlock()
			writeJSON(w, http.StatusOK, PollResponse{Sessions: []PendingSession{}})
			return
		}
		notifyCh := dev.notify
		s.mu.Unlock()

		select {
		case <-notifyCh:
			continue
		case <-timerCh:
			writeJSON(w, http.StatusOK, PollResponse{Sessions: []PendingSession{}})
			return
		case <-r.Context().Done():
			return
		case <-s.closedCh:
			writeJSONError(w, http.StatusServiceUnavailable, "relay server shutting down")
			return
		}
	}
}

func randomHexID(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func decodeJSONBody(body io.Reader, dst any) error {
	if body == nil {
		return errors.New("request body is required")
	}
	dec := json.NewDecoder(io.LimitReader(body, maxJSONBodyBytes))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
