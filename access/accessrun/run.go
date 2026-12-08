// Package accessrun 是 anytty-access / `anytty access run` 的可复用组合入口。
//
// 它拥有 access owner 的运行时装配：identity/AccessStore、control RPC、pairing、
// Cloud、relay、Direct 与 access protocol server（终端路由 + 文件 + 转发）。
// 二进制与 CLI 生命周期都调用同一 Run，避免两份组合真值。
package accessrun

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/anytty/anytty/access/assist"
	"github.com/anytty/anytty/access/desktop"
	"github.com/anytty/anytty/access/desktop/endpointhost"
	"github.com/anytty/anytty/access/direct"
	"github.com/anytty/anytty/access/files"
	"github.com/anytty/anytty/access/gateway"
	poolprovider "github.com/anytty/anytty/access/provider/pool"
	terminalprovider "github.com/anytty/anytty/access/provider/terminal"
	remote "github.com/anytty/anytty/access/remote"
	accessruntime "github.com/anytty/anytty/access/runtime"
	accessserver "github.com/anytty/anytty/access/server"
	"github.com/anytty/anytty/access/sessions"
	"github.com/anytty/anytty/proto/access/remoteauthpb"
	"github.com/anytty/anytty/shared/userdirs"
)

// DesktopOptions configures the endpoint-owned access desktop service.
// An empty Source keeps desktop signaling disabled (the default).
type DesktopOptions struct {
	Source       string
	Width        int
	Height       int
	FPS          int
	BitrateKbps  int
	ScreenHelper string
	// Codec is auto, h264 or h265. Empty/auto advertises H.265 first and
	// falls back to H.264 when the client does not support it.
	Codec    string
	Inject   bool
	ViewOnly bool
}

// Options 是一次 access 运行的全部输入。
type Options struct {
	// Socket 是 canonical 客户端 socket 基址（也是 pairing/control/direct 记录基址）。
	Socket string
	// AccessSocket 是 access protocol server 的绑定路径；空时取默认。
	AccessSocket string
	// ProviderSocket 是 pool terminal provider socket；空时取默认。
	ProviderSocket string
	// Listeners 是字节透明 relay 监听。
	Listeners []gateway.ListenerSpec
	// Allow 是 relay TCP peer allow 列表。
	Allow []string
	// PairToken 是可选 relay pairing token。
	PairToken []byte
	// PairTokenFrom 是 token 来源（诊断）。
	PairTokenFrom string
	// Route 是 Direct signaling/ICE-TCP 监听地址。
	Route string
	// LogFile 是 access 日志路径；空时用默认。
	LogFile string
	// FileRoots 是 access 文件服务允许的根目录；空表示任意绝对路径（legacy）。
	FileRoots []string
	// TransferDir 是断点续传记录目录；空时用默认。
	TransferDir string
	// Desktop configures the endpoint desktop resource; empty Source disables it.
	Desktop DesktopOptions
	// Logger 可选；nil 时按 LogFile 打开文件日志。
	Logger *slog.Logger
}

// DesktopCodecs turns the endpoint codec flag into the ordered capability list.
func DesktopCodecs(value string) ([]string, error) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "", "auto":
		// Windows Gen9 uses the older QSV/oneVPL runtime for HEVC; it is
		// available through the ffmpeg-h265 capture command with H.264 as the
		// fallback for clients without a hardware HEVC decoder.
		return []string{"h265", "h264"}, nil
	case "h264", "avc":
		return []string{"h264"}, nil
	case "h265", "hevc":
		return []string{"h265", "h264"}, nil
	case "pyrowave", "pyro":
		return []string{"pyrowave"}, nil
	default:
		return nil, fmt.Errorf("unknown desktop codec %q (want auto, h264, h265 or pyrowave)", value)
	}
}

// DefaultAccessSocket 返回 access protocol server 的默认绑定路径。
// Phase 3 flip 后 access 就是 canonical 客户端入口。
func DefaultAccessSocket(socket string) string {
	return strings.TrimSpace(socket)
}

// DefaultProviderSocket 返回 pool terminal provider socket 的默认路径。
func DefaultProviderSocket(socket string) string {
	return ProviderSocketPath(socket)
}

// ProviderSocketPath 返回 canonical 客户端 socket 对应的 pool provider socket 路径。
func ProviderSocketPath(socket string) string {
	return strings.TrimSpace(socket) + ".provider"
}

// AccessSocketPath 返回 access 客户端监听路径（Phase 3 后与 canonical 相同）。
func DefaultLogFile() string {
	return filepath.Join(userdirs.StateHome(), "anytty", "anytty-access.log")
}

// DirectConfigured 报告本次运行是否启用 Direct listener：显式 --route 或环境变量配置。
func (opts Options) DirectConfigured() bool {
	if strings.TrimSpace(opts.Route) != "" {
		return true
	}
	for _, key := range []string{"ANYTTY_DIRECT_LISTEN", "ANYTTY_DIRECT_SIGNALING_LISTEN", "ANYTTY_DIRECT_ICE_TCP_LISTEN"} {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return true
		}
	}
	return false
}

// Resolve 返回补全默认值后的选项。
func (opts Options) Resolve() Options {
	if strings.TrimSpace(opts.AccessSocket) == "" {
		opts.AccessSocket = DefaultAccessSocket(opts.Socket)
	}
	if strings.TrimSpace(opts.ProviderSocket) == "" {
		opts.ProviderSocket = DefaultProviderSocket(opts.Socket)
	}
	return opts
}

// assistBrokerOptions wires production assistance-code issuance to the current
// Cloud runtime. The registrar returns assist.ErrCloudUnavailable when Cloud is
// not enrolled/ready, so LAN-only assistance never depends on an account.
func assistBrokerOptions(cloudControl *accessruntime.CloudControl) assist.BrokerOptions {
	return assist.BrokerOptions{Cloud: accessruntime.CloudAssistRegistrar{Control: cloudControl}}
}

// Run 装配并运行 access，直到 ctx 取消或进程退出。
func Run(ctx context.Context, opts Options) error {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = opts.Resolve()
	if strings.TrimSpace(opts.Socket) == "" {
		return errors.New("access: --socket is required")
	}
	logger := opts.Logger
	closeLog := func() {}
	logPath := ""
	if logger == nil {
		var err error
		logger, closeLog, logPath, err = OpenLogger(opts.LogFile)
		if err != nil {
			return err
		}
	} else {
		logPath = strings.TrimSpace(opts.LogFile)
	}
	defer closeLog()

	accessRuntime, err := accessruntime.Load(opts.Socket)
	if err != nil {
		logger.Error("access identity/store load failed", "error", err)
		return fmt.Errorf("access identity/store load: %w", err)
	}
	defer func() { _ = accessRuntime.Close() }()

	sessionRegistry := sessions.NewRegistry()
	defer sessionRegistry.CloseAll()

	// Phase 4：鉴权/配对/Cloud 命令由 access/server 直答；不再有 pool→access
	// 的反向 control RPC，也没有 daemonpipe 字节管道。
	accessService := accessruntime.Service{
		DeviceIdentity: accessRuntime.Identity, Store: accessRuntime.Store,
		DefaultLabel: func() string {
			return accessruntime.DefaultPairingLabelFromEnrollment(accessruntime.EnrollmentRecordPath())
		},
		Sessions: sessionRegistry,
	}
	cloudControl := &accessruntime.CloudControl{}
	var desktopEndpoint desktop.EndpointService
	var desktopHost *endpointhost.Host
	if strings.TrimSpace(opts.Desktop.Source) != "" {
		codecs, codecErr := DesktopCodecs(opts.Desktop.Codec)
		if codecErr != nil {
			return fmt.Errorf("access desktop endpoint: %w", codecErr)
		}
		// The native macOS (Metal) and Windows (Vulkan) screen helpers support
		// PyroWave as an explicit manual opt-in. Keep Auto ordered H.265 -> H.264
		// and append PyroWave at the end so Auto clients never pick it unless
		// the user explicitly selects PyroWave. ffmpeg and test-pattern sources
		// do not implement PyroWave and must not advertise it.
		if (strings.TrimSpace(opts.Desktop.Codec) == "" ||
			strings.EqualFold(strings.TrimSpace(opts.Desktop.Codec), "auto")) &&
			(runtime.GOOS == "darwin" || runtime.GOOS == "windows") &&
			opts.Desktop.Source == "screen" &&
			strings.TrimSpace(opts.Desktop.ScreenHelper) != "" {
			hasPyroWave := false
			for _, codec := range codecs {
				if strings.EqualFold(codec, desktop.VideoCodecPyroWave) {
					hasPyroWave = true
					break
				}
			}
			if !hasPyroWave {
				codecs = append(codecs, desktop.VideoCodecPyroWave)
			}
		}
		desktopHost, err = endpointhost.New(endpointhost.Config{
			Source:       opts.Desktop.Source,
			Width:        opts.Desktop.Width,
			Height:       opts.Desktop.Height,
			FPS:          opts.Desktop.FPS,
			BitrateKbps:  opts.Desktop.BitrateKbps,
			ScreenHelper: opts.Desktop.ScreenHelper,
			Codecs:       codecs,
			Inject:       opts.Desktop.Inject,
			ViewOnly:     opts.Desktop.ViewOnly,
			Logger:       logger,
		})
		if err != nil {
			logger.Error("access desktop endpoint failed", "error", err)
			return fmt.Errorf("access desktop endpoint: %w", err)
		}
		desktopEndpoint = desktopHost
		defer func() { _ = desktopHost.Close() }()
		logger.Info("access desktop endpoint enabled",
			"source", opts.Desktop.Source,
			"width", opts.Desktop.Width,
			"height", opts.Desktop.Height,
			"fps", opts.Desktop.FPS,
			"bitrate_kbps", opts.Desktop.BitrateKbps,
			"codec", opts.Desktop.Codec,
			"inject", opts.Desktop.Inject,
			"view_only", opts.Desktop.ViewOnly)
	}
	activeSessions := accessruntime.ActiveSessions{Registry: sessionRegistry, Store: accessRuntime.Store}
	assistBroker := assist.NewBroker(assistBrokerOptions(cloudControl))
	cloudControl.ConfigureSessionAuth(assistBroker)
	cloudControl.ConfigureGrantRevoker(sessionGrantRevoker(sessionRegistry))
	// Read the enrollment record on every AccountOpen so `cloud enroll` and
	// key/account rotation take effect without restarting access. The verifier
	// fails closed until a usable record exists.
	accountPolicy := accessruntime.NewDynamicAccountAttestationPolicy(accessruntime.EnrollmentRecordPath())
	cloudControl.ConfigureAccountAuth(accountPolicy)
	accessServer, err := accessserver.New(accessserver.Config{
		Socket:       opts.AccessSocket,
		Tracker:      sessionRegistry,
		EphemeralEnd: func(grantID string) { _ = accessRuntime.Store.RevokeEphemeralGrant(grantID) },
		Logger:       logger,
		Files: files.Config{
			Resolver:    files.ResolverConfig{Roots: opts.FileRoots},
			TransferDir: opts.TransferDir,
		},
		Auth:    &accessserver.AuthServices{Access: accessService, Remote: cloudControl, Active: activeSessions, Assist: accessruntime.AssistService{Broker: assistBroker}},
		Desktop: desktopEndpoint,
		Provider: func(dialCtx context.Context) (terminalprovider.Provider, error) {
			return poolprovider.DialTerminal(dialCtx, opts.ProviderSocket)
		},
	})
	if err != nil {
		logger.Error("access protocol server failed", "error", err)
		return fmt.Errorf("access protocol server: %w", err)
	}
	defer func() { _ = accessServer.Close() }()
	go func() {
		if serveErr := accessServer.Serve(ctx); serveErr != nil && ctx.Err() == nil {
			logger.Error("access protocol server stopped", "error", serveErr)
		}
	}()
	cloudControl.ConfigureLocalWeb(accessServer)

	closePairing, err := accessRuntime.StartPairingListener(ctx, logger)
	if err != nil {
		logger.Error("access pairing listener failed", "error", err)
		return fmt.Errorf("access pairing listener: %w", err)
	}
	defer closePairing()

	closeCloud, err := accessruntime.StartCloud(ctx, accessServer, accessRuntime, logger, cloudControl)
	if err != nil {
		logger.Error("access Cloud runtime failed", "error", err)
		return fmt.Errorf("access Cloud runtime: %w", err)
	}
	defer closeCloud()

	var relay *gateway.Gateway
	if len(opts.Listeners) > 0 {
		relay, err = gateway.New(gateway.Config{
			Provider:  poolprovider.New(opts.AccessSocket),
			Listeners: opts.Listeners,
			Allow:     MustParseNetworks(opts.Allow, logger),
			PairToken: opts.PairToken,
			Logger:    logger,
		})
		if err != nil {
			logger.Error("access startup failed", "error", err)
			return fmt.Errorf("access relay startup: %w", err)
		}
	}
	var directServer *direct.Server
	if opts.DirectConfigured() {
		acceptor := remote.SessionAcceptor{
			SessionCore: accessServer,
			Identity:    accessRuntime.Identity, AccessStore: accessRuntime.Store, Assist: assistBroker, Account: accountPolicy,
			RequireMedia: desktopEndpoint != nil,
		}
		directServer, err = direct.Start(ctx, direct.Options{
			Identity:        accessRuntime.Identity,
			SessionHandler:  acceptor,
			RequireMedia:    desktopEndpoint != nil,
			SignalingListen: opts.Route,
			ICETCPListen:    opts.Route,
			RecordPath:      direct.RecordPath(opts.Socket),
			Logger:          logger,
		})
		if err != nil {
			logger.Error("access Direct startup failed", "error", err)
			return fmt.Errorf("access Direct startup: %w", err)
		}
		defer directServer.Close()
		signaling, ice := directServer.Addresses()
		logger.Info("access Direct enabled", "route", opts.Route, "signaling", signaling, "ice_tcp", ice)
		// AccountOpen 只在 Direct listener 真正可用后发布 Direct 路由；listener
		// 关闭后 LiveAddresses 返回空，投影不会重新广告已死地址。
		if projectorErr := accessRuntime.Store.ConfigureAccountRouteProjector(func() ([]*remoteauthpb.EndpointRouteConfigV1, error) {
			liveSignaling, liveICE := directServer.LiveAddresses()
			if liveSignaling == "" || liveICE == "" {
				return nil, nil
			}
			route, routeErr := direct.ListenerRoute(liveSignaling, liveICE)
			if routeErr != nil {
				logger.Warn("access Direct account route could not be projected", "error", routeErr)
				return nil, routeErr
			}
			return []*remoteauthpb.EndpointRouteConfigV1{route}, nil
		}); projectorErr != nil {
			logger.Warn("access Direct account route projector is unavailable", "error", projectorErr)
		}
	}
	logger.Info("access starting",
		"pool_socket", opts.ProviderSocket,
		"access_socket", opts.AccessSocket,
		"file_roots", len(opts.FileRoots),
		"listeners", len(opts.Listeners),
		"direct", opts.DirectConfigured(),
		"allow", len(opts.Allow),
		"pair_token", opts.PairTokenFrom,
		"log_file", logPath,
	)
	if relay != nil {
		if err := relay.Serve(ctx); err != nil {
			logger.Error("access stopped with error", "error", err)
			return err
		}
		return nil
	}
	<-ctx.Done()
	return nil
}

// sessionGrantRevoker closes daemon-local sessions after an account-subject
// revocation has already been persisted in AccessStore. It is deliberately
// limited to the returned grant IDs so QR/assist/manual grants survive.
func sessionGrantRevoker(registry *sessions.Registry) func([]string) {
	return func(grantIDs []string) {
		if registry == nil {
			return
		}
		for _, grantID := range grantIDs {
			registry.CloseGrantWithReason(grantID, sessions.CloseReasonAuthRevoked)
		}
	}
}

// OpenLogger 打开 owner-only access 日志文件；空路径用默认。
func OpenLogger(explicit string) (*slog.Logger, func(), string, error) {
	path := strings.TrimSpace(explicit)
	if path == "" {
		path = strings.TrimSpace(os.Getenv("ANYTTY_ACCESS_LOG_FILE"))
	}
	if path == "" {
		path = DefaultLogFile()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, path, fmt.Errorf("create log directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, path, fmt.Errorf("open log file %q: %w", path, err)
	}
	logger := slog.New(slog.NewTextHandler(file, &slog.HandlerOptions{Level: slog.LevelInfo})).With("pid", os.Getpid())
	return logger, func() { _ = file.Close() }, path, nil
}

// MustParseNetworks 解析已验证的 allow 列表；解析失败只记日志，不 panic。
func MustParseNetworks(values []string, logger *slog.Logger) []*net.IPNet {
	networks, err := gateway.ParseNetworks(values)
	if err != nil && logger != nil {
		logger.Error("access allow list parse failed", "error", err)
	}
	return networks
}

// ReadTokenFile 读取 owner-only pair token 文件。
func ReadTokenFile(path string) ([]byte, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read pair token file %q: %w", path, err)
	}
	token := []byte(strings.TrimSpace(string(payload)))
	if len(token) == 0 {
		return nil, fmt.Errorf("pair token file %q is empty", path)
	}
	return token, nil
}
