package direct

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	remotev2webrtc "github.com/anytty/anytty/access/transport/webrtc"
	"github.com/anytty/anytty/shared/remoteauth"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
)

// Options 描述一次 Direct listener 启动。
// Identity 与 SessionHandler 必填；地址为空时回退 ConfiguredAddresses()。
type Options struct {
	Identity        remoteauth.Identity
	SessionHandler  remotev2webrtc.SessionHandler
	RequireMedia    bool
	SignalingListen string
	ICETCPListen    string
	// DisableQUIC disables the companion Direct QUIC UDP listener on the same
	// port (intended only for WebRTC-only fallback tests).
	DisableQUIC bool
	// RecordPath 非空时，Start 会发布 owner-only listener 记录供 CLI pairing 默认地址读取。
	RecordPath string
	Logger     *slog.Logger
	Now        func() time.Time
}

// Server 是 access 进程中 Direct QUIC（默认优先）与 Direct WebRTC signaling/ICE-TCP（兜底）
// 的生命周期 owner。两者使用同一端口号的不同协议（UDP 承载 QUIC，TCP 承载 WebRTC 信令/ICE-TCP），
// 互不干扰，客户端默认优先走 QUIC，UDP 受限时自动回退 WebRTC-TCP。
type Server struct {
	server            *remotev2webrtc.DirectServer
	signalingListener net.Listener
	iceListener       net.Listener
	quicListener      *quictransport.Listener
	quicCancel        context.CancelFunc
	quicWG            sync.WaitGroup
	closeDiscovery    func()
	signaling         string
	ice               string
	quicAddr          string
	recordPath        string
	done              chan struct{}
	closed            atomic.Bool
}

// Start 绑定 Direct listener（UDP QUIC + TCP WebRTC 兜底）并启动 serve。调用方必须 Close 释放。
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
	rootListener, err := net.Listen("tcp", signalingAddress)
	if err != nil {
		return nil, fmt.Errorf("listen Direct signaling %q: %w", signalingAddress, err)
	}
	signalingListener := rootListener
	var iceListener net.Listener
	if signalingAddress == iceAddress {
		signalingListener, iceListener, err = remotev2webrtc.SplitDirectListener(rootListener)
		if err != nil {
			_ = rootListener.Close()
			return nil, fmt.Errorf("split Direct signaling and ICE-TCP listener: %w", err)
		}
	} else {
		iceListener, err = net.Listen("tcp", iceAddress)
		if err != nil {
			_ = signalingListener.Close()
			return nil, fmt.Errorf("listen Direct ICE-TCP %q: %w", iceAddress, err)
		}
	}
	server, err := remotev2webrtc.NewDirectServer(
		options.Identity, options.SessionHandler, signalingListener, iceListener, options.Now,
		remotev2webrtc.WithPionLogger(options.Logger),
		remotev2webrtc.WithRequireMedia(options.RequireMedia),
	)
	if err != nil {
		_ = signalingListener.Close()
		_ = iceListener.Close()
		return nil, err
	}
	actualSignaling := signalingListener.Addr().String()
	actualICE := iceListener.Addr().String()

	// Bind companion Direct QUIC UDP listener on the exact same port number as
	// TCP signaling so saved Direct routes and mDNS discoveries connect over
	// QUIC first by default without requiring extra route config.
	var (
		quicListener *quictransport.Listener
		quicAddr     string
	)
	if !options.DisableQUIC {
		udpBindAddr := directQUICBindAddress(signalingAddress, actualSignaling)
		if ql, qErr := quictransport.ListenEphemeral(udpBindAddr, nil); qErr != nil {
			if options.Logger != nil {
				options.Logger.Warn("Direct QUIC listener unavailable (WebRTC fallback active)", "addr", udpBindAddr, "error", qErr)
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

	quicCtx, quicCancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s := &Server{
		server: server, signalingListener: signalingListener, iceListener: iceListener,
		quicListener: quicListener, quicCancel: quicCancel,
		closeDiscovery: closeDiscovery, signaling: actualSignaling, ice: actualICE,
		quicAddr: quicAddr, recordPath: recordPath, done: done,
	}

	if quicListener != nil {
		s.quicWG.Add(1)
		go func() {
			defer s.quicWG.Done()
			s.serveQUIC(quicCtx, options.SessionHandler, options.Logger)
		}()
	}

	go func() {
		defer close(done)
		if serveErr := server.Serve(ctx); serveErr != nil && ctx.Err() == nil && options.Logger != nil {
			options.Logger.Error("Direct WebRTC server stopped", "error", serveErr)
		}
	}()
	if options.Logger != nil {
		options.Logger.Info("Direct server listening", "quic", quicAddr, "signaling", actualSignaling, "ice_tcp", actualICE)
	}
	return s, nil
}

func (server *Server) serveQUIC(ctx context.Context, handler remotev2webrtc.SessionHandler, logger *slog.Logger) {
	for {
		sess, err := server.quicListener.AcceptSession(ctx)
		if err != nil {
			return
		}
		server.quicWG.Add(1)
		go func() {
			defer server.quicWG.Done()
			stopWatch := context.AfterFunc(ctx, func() { _ = sess.Close() })
			defer stopWatch()
			defer func() { _ = sess.Close() }()
			if serveErr := handler.ServeSession(ctx, sess); serveErr != nil && ctx.Err() == nil && logger != nil {
				logger.Debug("Direct QUIC session ended", "error", serveErr)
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

// Addresses 返回实际绑定的 signaling/ICE-TCP 地址。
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

// Close 关闭 discovery、QUIC/WebRTC listener 与所有已建立会话，并等待退出。
func (server *Server) Close() {
	if server == nil {
		return
	}
	server.closed.Store(true)
	server.closeDiscovery()
	if server.quicCancel != nil {
		server.quicCancel()
	}
	if server.quicListener != nil {
		_ = server.quicListener.Close()
	}
	_ = server.server.Close()
	<-server.done
	server.quicWG.Wait()
	if server.recordPath != "" {
		_ = RemoveListenerRecord(server.recordPath)
	}
	clearRuntimeAddresses(server.signaling, server.ice)
}
