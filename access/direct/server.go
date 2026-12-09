package direct

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anytty/anytty/shared/remoteauth"
	"github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
	"github.com/anytty/anytty/shared/transport/streammux"
	tcptransport "github.com/anytty/anytty/shared/transport/tcp"
	quicgo "github.com/quic-go/quic-go"
)

const directTCPHandshakeTimeout = 10 * time.Second

// SessionHandler handles an authenticated-pending transport.Session accepted on
// either the Direct QUIC UDP listener or the Direct TCP/TLS listener.
type SessionHandler interface {
	ServeSession(context.Context, transport.Session) error
}

// Options 描述一次 Direct listener 启动。
// Identity 与 SessionHandler 必填；地址为空时回退 ConfiguredAddresses()。
type Options struct {
	Identity        remoteauth.Identity
	SessionHandler  SessionHandler
	SignalingListen string
	ICETCPListen    string
	// DisableQUIC disables the companion Direct QUIC UDP listener on the same
	// port (intended only for TCP/TLS fallback tests).
	DisableQUIC bool
	// RecordPath 非空时，Start 会发布 owner-only listener 记录供 CLI pairing 默认地址读取。
	RecordPath string
	Logger     *slog.Logger
	Now        func() time.Time
}

// Server 是 access 进程中 Direct QUIC（默认优先）与 Direct TCP/TLS+streammux（兜底及 SSH 隧道目标）
// 的生命周期 owner。两者使用同一端口号的不同协议（UDP 承载 QUIC，TCP 承载 TLS+streammux），
// 互不干扰，客户端默认优先走 QUIC，UDP 受限时自动回退 TCP/TLS。
type Server struct {
	tcpListeners   []net.Listener
	quicListener   *quictransport.Listener
	cancel         context.CancelFunc
	wg             sync.WaitGroup
	closeDiscovery func()
	signaling      string
	ice            string
	quicAddr       string
	recordPath     string
	closed         atomic.Bool
}

// Start 绑定 Direct listener（UDP QUIC + TCP/TLS 兜底）并启动 serve。调用方必须 Close 释放。
func Start(ctx context.Context, options Options) (*Server, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := options.Identity.Validate(); err != nil {
		return nil, fmt.Errorf("Direct server identity: %w", err)
	}
	if options.SessionHandler == nil {
		return nil, fmt.Errorf("Direct server session handler is required")
	}
	signalingAddress := strings.TrimSpace(options.SignalingListen)
	iceAddress := strings.TrimSpace(options.ICETCPListen)
	if signalingAddress == "" || iceAddress == "" {
		configuredSignaling, configuredICE := ConfiguredAddresses()
		if signalingAddress == "" {
			signalingAddress = configuredSignaling
		}
		if iceAddress == "" {
			iceAddress = configuredICE
		}
	}

	tcpCert, err := tcptransport.GenerateSelfSignedCert()
	if err != nil {
		return nil, fmt.Errorf("Direct TCP TLS certificate: %w", err)
	}
	tcpTLSConfig := &tls.Config{
		Certificates: []tls.Certificate{tcpCert},
		MinVersion:   tls.VersionTLS13,
	}

	rootListener, err := net.Listen("tcp", signalingAddress)
	if err != nil {
		return nil, fmt.Errorf("listen Direct TCP %q: %w", signalingAddress, err)
	}
	tcpListeners := []net.Listener{rootListener}
	actualSignaling := rootListener.Addr().String()
	actualICE := actualSignaling
	if signalingAddress != iceAddress {
		secondary, secErr := net.Listen("tcp", iceAddress)
		if secErr != nil {
			_ = rootListener.Close()
			return nil, fmt.Errorf("listen Direct secondary TCP %q: %w", iceAddress, secErr)
		}
		tcpListeners = append(tcpListeners, secondary)
		actualICE = secondary.Addr().String()
	}

	// Bind companion Direct QUIC UDP listener on the exact same port number as
	// TCP so saved Direct routes and mDNS discoveries connect over QUIC first
	// by default without requiring extra route config.
	var (
		quicListener *quictransport.Listener
		quicAddr     string
	)
	if !options.DisableQUIC {
		udpBindAddr := directQUICBindAddress(signalingAddress, actualSignaling)
		if ql, qErr := quictransport.ListenEphemeral(udpBindAddr, nil); qErr != nil {
			if options.Logger != nil {
				options.Logger.Warn("Direct QUIC listener unavailable (TCP/TLS fallback active)", "addr", udpBindAddr, "error", qErr)
			}
		} else {
			quicListener = ql
			quicAddr = ql.Addr()
		}
	}

	closeDiscovery := func() {}
	if signalingAddress == iceAddress {
		var discoveryErr error
		closeDiscovery, discoveryErr = startDirectDiscovery(ctx, options.Identity.DeviceID, options.Identity.Fingerprint, signalingAddress, actualSignaling)
		if closeDiscovery == nil {
			closeDiscovery = func() {}
		}
		if discoveryErr != nil && options.Logger != nil {
			options.Logger.Warn("Direct LAN discovery is unavailable", "error", discoveryErr)
		}
	}
	setRuntimeAddresses(actualSignaling, actualICE)
	recordPath := strings.TrimSpace(options.RecordPath)
	if recordPath != "" {
		if recordErr := WriteListenerRecord(recordPath, ListenerRecord{
			Listen: signalingAddress, Signaling: actualSignaling, ICETCP: actualICE, UpdatedAt: time.Now().UTC(),
		}); recordErr != nil && options.Logger != nil {
			options.Logger.Warn("Direct listener record could not be published", "error", recordErr)
		}
	}

	serveCtx, cancel := context.WithCancel(ctx)
	s := &Server{
		tcpListeners:   tcpListeners,
		quicListener:   quicListener,
		cancel:         cancel,
		closeDiscovery: closeDiscovery,
		signaling:      actualSignaling,
		ice:            actualICE,
		quicAddr:       quicAddr,
		recordPath:     recordPath,
	}

	if quicListener != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.serveQUIC(serveCtx, options.SessionHandler, options.Logger)
		}()
	}

	for _, ln := range tcpListeners {
		ln := ln
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.serveTCP(serveCtx, ln, tcpTLSConfig, options.SessionHandler, options.Logger)
		}()
	}

	if options.Logger != nil {
		options.Logger.Info("Direct server listening", "quic", quicAddr, "tcp", actualSignaling, "secondary_tcp", actualICE)
	}
	return s, nil
}

func (server *Server) serveQUIC(ctx context.Context, handler SessionHandler, logger *slog.Logger) {
	for {
		sess, err := server.quicListener.AcceptSession(ctx)
		if err != nil {
			if ctx.Err() != nil || server.closed.Load() ||
				errors.Is(err, net.ErrClosed) ||
				errors.Is(err, transport.ErrSessionClosed) ||
				errors.Is(err, quicgo.ErrServerClosed) {
				return
			}
			if logger != nil {
				logger.Warn("Direct QUIC accept error", "error", err)
			}
			continue
		}
		server.wg.Add(1)
		go func() {
			defer server.wg.Done()
			stopWatch := context.AfterFunc(ctx, func() { _ = sess.Close() })
			defer stopWatch()
			defer func() { _ = sess.Close() }()
			if serveErr := handler.ServeSession(ctx, sess); serveErr != nil && ctx.Err() == nil && logger != nil {
				logger.Debug("Direct QUIC session ended", "error", serveErr)
			}
		}()
	}
}

func (server *Server) serveTCP(ctx context.Context, ln net.Listener, tlsConfig *tls.Config, handler SessionHandler, logger *slog.Logger) {
	stopListener := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stopListener()
	for {
		rawConn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) || server.closed.Load() {
				return
			}
			continue
		}
		server.wg.Add(1)
		go func() {
			defer server.wg.Done()
			handshakeCtx, cancelHandshake := context.WithTimeout(ctx, directTCPHandshakeTimeout)
			sess, hsErr := tcptransport.AcceptTLSConn(handshakeCtx, rawConn, tlsConfig, streammux.IDSpaceHigh)
			cancelHandshake()
			if hsErr != nil {
				// Pure TCP reachability probes (e.g. directprobe) close without a TLS ClientHello.
				return
			}
			stopWatch := context.AfterFunc(ctx, func() { _ = sess.Close() })
			defer stopWatch()
			defer func() { _ = sess.Close() }()
			if serveErr := handler.ServeSession(ctx, sess); serveErr != nil && ctx.Err() == nil && logger != nil {
				logger.Debug("Direct TCP/TLS session ended", "error", serveErr)
			}
		}()
	}
}

func directQUICBindAddress(configuredAddress, actualTCPAddress string) string {
	_, port, err := net.SplitHostPort(actualTCPAddress)
	if err != nil || port == "" {
		return actualTCPAddress
	}
	cfgHost, _, cfgErr := net.SplitHostPort(configuredAddress)
	if cfgErr == nil && IsWildcardHost(cfgHost) {
		return net.JoinHostPort("", port)
	}
	actualHost, _, _ := net.SplitHostPort(actualTCPAddress)
	return net.JoinHostPort(actualHost, port)
}

// Addresses 返回实际绑定的 TCP 地址（兼容原有 signaling/ICE-TCP 双返回签名）。
func (server *Server) Addresses() (string, string) {
	if server == nil {
		return "", ""
	}
	return server.signaling, server.ice
}

// QUICAddress 返回实际绑定的 Direct QUIC UDP 地址（未启用时为空）。
func (server *Server) QUICAddress() string {
	if server == nil {
		return ""
	}
	return server.quicAddr
}

// LiveAddresses 只在 listener 仍然存活时返回地址。AccountOpen 路由投影必须使用
// 该结果，避免 shutdown 后把已停止监听的地址重新发布给客户端。
func (server *Server) LiveAddresses() (string, string) {
	if server == nil || server.closed.Load() {
		return "", ""
	}
	return server.signaling, server.ice
}

// Close 关闭 discovery、QUIC/TCP listener 与所有已建立会话，并等待退出。
func (server *Server) Close() {
	if server == nil {
		return
	}
	server.closed.Store(true)
	server.closeDiscovery()
	if server.cancel != nil {
		server.cancel()
	}
	if server.quicListener != nil {
		_ = server.quicListener.Close()
	}
	for _, ln := range server.tcpListeners {
		if ln != nil {
			_ = ln.Close()
		}
	}
	server.wg.Wait()
	if server.recordPath != "" {
		_ = RemoveListenerRecord(server.recordPath)
	}
	clearRuntimeAddresses(server.signaling, server.ice)
}
