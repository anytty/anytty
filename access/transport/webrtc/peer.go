package webrtc

import (
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anytty/anytty/proto/access/wire"
	"github.com/anytty/anytty/shared/netpath"
	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	pion "github.com/pion/webrtc/v4"
)

// PeerConnectionFactory 创建单个 Pion PeerConnection。
// 默认生产路径使用 NewPeerConnection；测试或后续 direct transport 可以注入限定网络类型和 mux 的独立 Pion API，但 factory 不拥有 signaling、auth 或 session lifecycle。
type PeerConnectionFactory func(pion.Configuration) (*pion.PeerConnection, error)

// NewPeerConnection 按受信 ICE 配置创建公开 WebRTC primitive。
// 只有显式 loopback TURN URL 会启用 loopback candidate，用于本地开发云或自托管 harness；普通公网配置保持 Pion 默认网络边界。
func NewPeerConnection(configuration pion.Configuration) (*pion.PeerConnection, error) {
	return NewPeerConnectionWithLogger(configuration, nil)
}

// NewPeerConnectionWithLogger creates a public WebRTC primitive whose Pion
// diagnostics are owned by the supplied process logger instead of stderr.
func NewPeerConnectionWithLogger(configuration pion.Configuration, logger *slog.Logger) (*pion.PeerConnection, error) {
	return newPeerConnectionAPI(newTrustedSettingEngine(configuration, logger)).NewPeerConnection(configuration)
}

// NewDesktopPeerConnection creates the desktop host peer with sender-side GCC,
// TWCC header extensions and a bounded pacer. Receiver recovery (NACK/FEC) is
// unchanged; the NACK responder stays outermost so repairs are paced too.
func NewDesktopPeerConnection(configuration pion.Configuration, options DesktopPeerOptions) (*pion.PeerConnection, error) {
	sender, err := newSenderControl(options)
	if err != nil {
		return nil, err
	}
	api, err := newDesktopPeerConnectionAPI(newTrustedSettingEngine(configuration, options.Logger), sender)
	if err != nil {
		return nil, err
	}
	return api.NewPeerConnection(configuration)
}

// Acceptance minimum wait times for direct-capable (!RequireRelay) WebRTC peers.
// Keeping host at 0ms ensures LAN host pairs still beat hairpinned srflx, while
// trimming Pion's 500ms/1000ms defaults by 90% cuts WAN P2P nomination latency.
const (
	DirectHostAcceptanceMinWait  = time.Duration(0)
	DirectSrflxAcceptanceMinWait = 50 * time.Millisecond
	DirectPrflxAcceptanceMinWait = 100 * time.Millisecond
)

// ApplyDirectICEAcceptanceMinWait configures faster srflx/prflx nomination
// waits when the peer is not restricted to relay-only ICE transport.
func ApplyDirectICEAcceptanceMinWait(settingEngine *pion.SettingEngine, policy pion.ICETransportPolicy) {
	if settingEngine == nil || policy == pion.ICETransportPolicyRelay {
		return
	}
	settingEngine.SetHostAcceptanceMinWait(DirectHostAcceptanceMinWait)
	settingEngine.SetSrflxAcceptanceMinWait(DirectSrflxAcceptanceMinWait)
	settingEngine.SetPrflxAcceptanceMinWait(DirectPrflxAcceptanceMinWait)
}

func newTrustedSettingEngine(configuration pion.Configuration, logger *slog.Logger) pion.SettingEngine {
	settingEngine := pion.SettingEngine{}
	EnsureLoggerFactory(&settingEngine, logger)
	if containsLoopbackTURN(configuration.ICEServers) {
		settingEngine.SetIncludeLoopbackCandidate(true)
	} else if network, err := netpath.NewICENetwork(); err == nil {
		settingEngine.SetNet(network)
	}
	ApplyDirectICEAcceptanceMinWait(&settingEngine, configuration.ICETransportPolicy)
	applyICEOverrides(&settingEngine)
	return settingEngine
}

// applyICEOverrides supports a development-only TCP relay path. Some test
// machines can reach the phone in one direction only; the host advertises a
// reachable relay IP and the relay forwards TCP ICE to the real host.
var (
	iceTCPMuxMu   sync.Mutex
	iceTCPMuxPort int
	iceTCPMux     ice.TCPMux
)

func applyICEOverrides(settingEngine *pion.SettingEngine) {
	if udpValue := strings.TrimSpace(os.Getenv("ANYTTY_ICE_UDP_PORT")); udpValue != "" {
		port, err := strconv.Atoi(udpValue)
		if err != nil || port <= 0 || port > 65535 {
			log.Printf("anytty webrtc: ignoring invalid ANYTTY_ICE_UDP_PORT=%q", udpValue)
			return
		}
		settingEngine.SetNetworkTypes([]pion.NetworkType{pion.NetworkTypeUDP4})
		if err := settingEngine.SetEphemeralUDPPortRange(uint16(port), uint16(port)); err != nil {
			log.Printf("anytty webrtc: UDP relay port range failed: %v", err)
			return
		}
		if natIP := strings.TrimSpace(os.Getenv("ANYTTY_ICE_NAT_IP")); natIP != "" {
			settingEngine.SetNAT1To1IPs(
				[]string{natIP},
				pion.ICECandidateTypeHost,
			)
		}
		log.Printf("anytty webrtc: ICE UDP relay port=%d nat_ip=%q", port, os.Getenv("ANYTTY_ICE_NAT_IP"))
		return
	}

	portValue := strings.TrimSpace(os.Getenv("ANYTTY_ICE_TCP_PORT"))
	if portValue == "" {
		return
	}
	port, err := strconv.Atoi(portValue)
	if err != nil || port <= 0 || port > 65535 {
		log.Printf("anytty webrtc: ignoring invalid ANYTTY_ICE_TCP_PORT=%q", portValue)
		return
	}
	mux, err := sharedICETCPMux(port)
	if err != nil {
		log.Printf("anytty webrtc: ICE TCP relay listener failed: %v", err)
		return
	}
	settingEngine.SetNetworkTypes([]pion.NetworkType{pion.NetworkTypeTCP4})
	settingEngine.SetICETCPMux(mux)
	if natIP := strings.TrimSpace(os.Getenv("ANYTTY_ICE_NAT_IP")); natIP != "" {
		settingEngine.SetNAT1To1IPs(
			[]string{natIP},
			pion.ICECandidateTypeHost,
		)
	}
	log.Printf("anytty webrtc: ICE TCP relay port=%d nat_ip=%q", port, os.Getenv("ANYTTY_ICE_NAT_IP"))
}

func sharedICETCPMux(port int) (ice.TCPMux, error) {
	iceTCPMuxMu.Lock()
	defer iceTCPMuxMu.Unlock()
	if iceTCPMux != nil && iceTCPMuxPort == port {
		return iceTCPMux, nil
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf(":%d", port))
	if err != nil {
		return nil, err
	}
	iceTCPMux = pion.NewICETCPMux(nil, listener, 8)
	iceTCPMuxPort = port
	return iceTCPMux, nil
}

func newPeerConnectionAPI(settingEngine pion.SettingEngine) *pion.API {
	EnsureLoggerFactory(&settingEngine, nil)
	settingEngine.SetSCTPMaxMessageSize(wire.MaxEncodedFrameSize)
	// High-bitrate / high-latency desktop streams need an 8 MiB receive window
	// (a_rwnd) so BDP = 100 Mbps * 100-300 ms does not starve throughput, and
	// a 64 KiB MinCwnd so a single lost packet on a 200 ms link does not
	// collapse throughput below 1 Mbps.
	settingEngine.SetSCTPMaxReceiveBufferSize(8 << 20)
	settingEngine.SetSCTPMinCwnd(65536)
	settingEngine.SetSCTPRTOMax(2 * time.Second)
	// Keep ICE timeouts resilient to high-latency / mobile links while still
	// detecting vanished peers well inside reconnect budgets.
	settingEngine.SetICETimeouts(4*time.Second, 8*time.Second, time.Second)
	// A NACKed keyframe fragment can arrive hundreds of RTP packets behind the
	// current sequence number when the receiver is draining a large IDR. Keep
	// a generous replay window so a late repair is not discarded as a replay.
	settingEngine.SetSRTPReplayProtectionWindow(32768)

	mediaEngine := &pion.MediaEngine{}
	if err := mediaEngine.RegisterDefaultCodecs(); err != nil {
		log.Printf("anytty webrtc default codecs: %v", err)
	}
	registry := &interceptor.Registry{}
	if err := pion.RegisterDefaultInterceptorsWithOptions(mediaEngine, registry,
		// The desktop responder below owns NACK retransmission. Disable the
		// default binding so a repair is not sent twice.
		pion.WithNackResponderOptions(nack.ResponderStreamsFilter(
			func(*interceptor.StreamInfo) bool { return false },
		)),
		// Track enough packets to cover a large desktop IDR, and retry faster
		// than the 100 ms default so a dropped keyframe fragment is repaired
		// before the samplebuilder stalls.
		pion.WithNackGeneratorOptions(
			nack.GeneratorSize(4096),
			nack.GeneratorInterval(50*time.Millisecond),
			// The desktop reader sends NACKs from the exact gap it observes.
			// Leaving Pion's generator enabled would also react to the
			// sequence-remapped FEC/NACK repair packets and create spurious
			// NACKs for the repair sequence space.
			nack.GeneratorStreamsFilter(func(*interceptor.StreamInfo) bool { return false }),
		),
	); err != nil {
		log.Printf("anytty webrtc default interceptors: %v", err)
	}
	registry.Add(desktopNACKResponderFactory{})
	if size := fecGroupSize(); size > 0 {
		registry.Add(fecFactory{size: size})
	}
	return pion.NewAPI(
		pion.WithSettingEngine(settingEngine),
		pion.WithMediaEngine(mediaEngine),
		pion.WithInterceptorRegistry(registry),
	)
}

// newDesktopPeerConnectionAPI mirrors the shared trusted transport settings and
// adds the sender control chain only on the desktop host. Interceptor order is
// load-bearing:
//
//	cc -> twcc header extension -> default NACK/report/stats -> FEC ->
//	bounded pacing -> desktop NACK responder
//
// The outermost NACK responder sees every media packet first and its
// retransmissions flow back through pacing, TWCC numbering and GCC. The TWCC
// header extension is outside cc so GCC records the transport-wide sequence
// that was actually transmitted. The pacing interceptor is outside cc's video
// writer and uses a no-op internal GCC pacer, avoiding a second queue.
func newDesktopPeerConnectionAPI(settingEngine pion.SettingEngine, sender *senderControl) (*pion.API, error) {
	if sender == nil {
		return nil, fmt.Errorf("desktop sender control is required")
	}
	EnsureLoggerFactory(&settingEngine, nil)
	settingEngine.SetSCTPMaxMessageSize(wire.MaxEncodedFrameSize)
	settingEngine.SetSCTPMaxReceiveBufferSize(8 << 20)
	settingEngine.SetSCTPMinCwnd(65536)
	settingEngine.SetSCTPRTOMax(2 * time.Second)
	settingEngine.SetICETimeouts(4*time.Second, 8*time.Second, time.Second)
	settingEngine.SetSRTPReplayProtectionWindow(32768)

	mediaEngine := &pion.MediaEngine{}
	if err := mediaEngine.RegisterDefaultCodecs(); err != nil {
		return nil, fmt.Errorf("desktop media codecs: %w", err)
	}
	registry := &interceptor.Registry{}
	sender.addCongestionControl(registry)
	if err := pion.ConfigureTWCCHeaderExtensionSender(mediaEngine, registry); err != nil {
		return nil, fmt.Errorf("desktop TWCC header extension: %w", err)
	}
	if err := pion.RegisterDefaultInterceptorsWithOptions(mediaEngine, registry,
		pion.WithNackResponderOptions(nack.ResponderStreamsFilter(
			func(*interceptor.StreamInfo) bool { return false },
		)),
		pion.WithNackGeneratorOptions(
			nack.GeneratorSize(4096),
			nack.GeneratorInterval(50*time.Millisecond),
			nack.GeneratorStreamsFilter(func(*interceptor.StreamInfo) bool { return false }),
		),
	); err != nil {
		return nil, fmt.Errorf("desktop default interceptors: %w", err)
	}
	if size := fecGroupSize(); size > 0 {
		registry.Add(fecFactory{size: size})
	}
	if dump, err := newRTPDumpFactoryFromEnv(); err != nil {
		return nil, err
	} else if dump != nil {
		// Dump before pacing in the chain so we record the packets as the pacer
		// actually sends them, not the submission burst from the encoder.
		registry.Add(dump)
	}
	sender.addPacing(registry)
	// Keep the custom responder outermost so retransmissions also receive TWCC
	// sequence numbers and pass through the pacer.
	registry.Add(desktopNACKResponderFactory{})
	return pion.NewAPI(
		pion.WithSettingEngine(settingEngine),
		pion.WithMediaEngine(mediaEngine),
		pion.WithInterceptorRegistry(registry),
	), nil
}

// NewAnswererPeerConnection 是 daemon 侧（answering）的默认工厂。
//
// 相比客户端它额外放宽接收缓冲（多条 request/文件/屏幕共享同一 association），
// 并把 ICE 恢复窗口从默认 5s/25s 收紧到 4s/8s：对端已经消失时不要让用户盯着
// 一个半死连接。
func NewAnswererPeerConnection(configuration pion.Configuration, logger *slog.Logger) (*pion.PeerConnection, error) {
	settingEngine := pion.SettingEngine{}
	EnsureLoggerFactory(&settingEngine, logger)
	if containsLoopbackTURN(configuration.ICEServers) {
		settingEngine.SetIncludeLoopbackCandidate(true)
	} else if network, err := netpath.NewICENetwork(); err == nil {
		settingEngine.SetNet(network)
	}
	settingEngine.SetSCTPMaxReceiveBufferSize(8 << 20)
	settingEngine.SetICETimeouts(4*time.Second, 8*time.Second, time.Second)
	ApplyDirectICEAcceptanceMinWait(&settingEngine, configuration.ICETransportPolicy)
	return newPeerConnectionAPI(settingEngine).NewPeerConnection(configuration)
}

func containsLoopbackTURN(servers []pion.ICEServer) bool {
	for _, server := range servers {
		for _, rawURL := range server.URLs {
			parsed, err := url.Parse(strings.TrimSpace(rawURL))
			if err != nil || !strings.EqualFold(parsed.Scheme, "turn") && !strings.EqualFold(parsed.Scheme, "turns") {
				continue
			}
			authority := parsed.Host
			if authority == "" {
				authority = parsed.Opaque
			}
			authority, _, _ = strings.Cut(authority, "?")
			host, _, err := net.SplitHostPort(authority)
			if err == nil {
				if strings.EqualFold(host, "localhost") {
					return true
				}
				if address := net.ParseIP(host); address != nil && address.IsLoopback() {
					return true
				}
			}
		}
	}
	return false
}
