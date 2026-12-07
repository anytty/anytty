# AnyTTY 传输与协议架构设计

状态：Proposed for review  
版本：1.0  
日期：2026-12-06  
范围：access client/server、engine、transport、desktop media、Web bridge、SDK

> 本文是新的架构设计文档。  
> `access/docs/QUIC_TRANSPORT_REFACTOR_PLAN.md` 保留为迁移记录；与本文冲突时，以本文为准。

## 0. 一句话结论

> **用 Resource Protocol 描述业务，用 Session/MessageStream/MediaSession 描述传输，用 Route 描述怎么连，用 Adapter 描述 WebRTC/WebSocket/TCP/SSH/QUIC。**
>
> **当前可以只实现 WebRTC + WebSocket + TCP/SSH adapter，完整满足现有需求；QUIC 作为未来可插拔 adapter，不阻塞协议清理。**

## 1. 背景

当前实现能工作，但协议和传输边界混在一起：

- `access/engine/port/webrtc.go` 暴露 `WebRTCMessageChannel`、`WebRTCPeer`、ICE candidate。
- `access/engine/adapter/webrtc/pion/peer.go` 同时持有 Pion、SDP、ICE、DataChannel 和 media。
- `access/desktop/` 直接 import `pion/webrtc/v4` 和 `media.Sample`。
- `access/server/desktop.go` 通过 `SetAnswer` 和 `MediaChannel()` 识别 WebRTC。
- `access/engine/binding/engine.go` 把 `port.WebRTCMessageChannel` 传进 native engine。
- `clients/flutter` 的 native transport 直接处理 SDP/ICE。
- `access/server/session.go` 依赖单连接上的 `uint16 channel` 做资源路由。

这导致：

1. 换传输协议需要改业务代码。
2. Web、SSH、TCP 这些路径不是“一等公民”，而是补丁式 fallback。
3. 媒体帧边界、鉴权绑定、半关闭等语义散落在不同层。
4. 测试很难用同一套用例覆盖 WebRTC、QUIC、WebSocket 和 SSH。

## 2. 设计目标

### 2.1 功能目标

- 保留 terminal、input、files、browser proxy、desktop video/audio。
- 保留图片、PDF、HTML 等文件/预览能力。
- 保留 native Android、Flutter、Web、TUI/CLI、旧客户端。
- 保留 WebRTC、WebSocket、TCP/SSH fallback。
- 支持 Direct、Cloud P2P、Relay、SSH、Web 等路径。
- 建立可自动选择 Route/Adapter 的能力协商。
- 建立 transport-neutral HUD/统计。
- 满足鉴权、加密、replay protection、bounded queue。

### 2.2 架构目标

- 业务层不出现 SDP、ICE、DataChannel、QUIC stream 类型。
- 资源协议不依赖传输协议。
- 媒体只传完整帧，不依赖传输包边界。
- 一个逻辑资源一条逻辑流。
- 支持半关闭、取消和错误传播。
- 同一套 contract 能跑 WebRTC、WebSocket、TCP/SSH；QUIC 作为增量 adapter。
- 不新建平行抽象；演进现有 `shared/transport`、`access/engine/port`、`access/engine/runtime`。

### 2.3 性能目标

- 当前目标：720p/1080p 60fps。
- 长期目标：500Mbps LAN 上限。
- 媒体路径优先低延迟，不把 TCP 可靠重传当作默认视频路径。
- 当前 QUIC 性能未达 500Mbps，必须通过真机 benchmark gate 后再决定是否默认启用。

## 3. 非目标

- 不要求立刻删除 WebRTC。
- 不要求浏览器直接使用 raw QUIC。
- 不重写 terminal/files/browser 的业务语义。
- 不重写 PyroWave/H.264/H.265 编解码器。
- 不在这个公共仓库实现 `anytty-cloud` 的 Edge/Relay 代码。
- 不允许无认证 UDP。
- 不把桌面视频强行塞进可靠流。
- 不把图片/PDF/HTML 预览变成特殊传输协议。

## 4. 核心决策

| ID | 决策 |
|---|---|
| D1 | 业务协议、传输契约、路由、adapter 四层分离 |
| D2 | 资源协议按“一条逻辑资源一条逻辑流”设计 |
| D3 | WebRTC/QUIC/WebSocket/SSH 只作为 adapter/route，不进入业务层 |
| D4 | WebRTC 继续保留为 fallback，不在第一阶段删除 |
| D5 | 浏览器使用 WebSocket/HTTP bridge；WebTransport 仅可选增强 |
| D6 | SSH 是 route，不是 transport 协议；SSH 主要承载 TCP 资源 |
| D7 | 媒体使用完整帧契约；QUIC 可选 DATAGRAM 或 uni-stream-per-frame |
| D8 | 鉴权必须绑定到实际通道（DTLS 指纹、TLS exporter、SSH host key） |
| D9 | 默认一个 Session 一个 RoutePlan；不默认混用多套传输 |
| D10 | 当前只做 WebRTC/WebSocket/TCP 也能满足全部现有需求 |

## 5. 分层架构

```text
┌──────────────────────────────────────────────────────────────┐
│ 客户端                                                       │
│ Android native UI | Flutter | Web | TUI/CLI | SDK             │
│ UI、输入、HUD、文件管理、浏览器 View                          │
└──────────────────────────────────────────────────────────────┘
                            │
                            ▼
┌──────────────────────────────────────────────────────────────┐
│ Resource Protocol                                            │
│ Terminal | Input | Files | Browser | Desktop Media | Events   │
│ 只描述业务语义，不知道 WebRTC/QUIC/SDP/DataChannel             │
└──────────────────────────────────────────────────────────────┘
                            │
                            ▼
┌──────────────────────────────────────────────────────────────┐
│ Transport Contract                                           │
│ Session | MessageStream | MediaSession | Listener | Stats     │
│ 可靠流、半关闭、媒体帧、能力协商、鉴权绑定                     │
└──────────────────────────────────────────────────────────────┘
                            │
                            ▼
┌──────────────────────────────────────────────────────────────┐
│ Route / Session Orchestration                                │
│ Direct | Cloud | Relay | SSH | Web bridge                    │
│ 选路、重连、fallback、能力协商、网络探测                       │
└──────────────────────────────────────────────────────────────┘
                            │
                            ▼
┌──────────────────────────────────────────────────────────────┐
│ Transport Adapters                                           │
│ WebRTC | WebSocket/HTTP | TCP/SSH | (future) QUIC             │
└──────────────────────────────────────────────────────────────┘
                            │
                            ▼
┌──────────────────────────────────────────────────────────────┐
│ 基础网络                                                     │
│ UDP: QUIC / WebRTC                                           │
│ TCP: WebRTC ICE-TCP/TURN-TCP / SSH / WebSocket/TLS           │
└──────────────────────────────────────────────────────────────┘
```

### 5.1 协议栈不是严格单层

`WebRTC`、`QUIC`、`SSH` 不能被当成同一层的单一协议：

- **QUIC**：UDP + TLS 1.3 + streams/datagrams。
- **WebRTC**：以 UDP 为主，内部有 ICE/DTLS/SCTP/SRTP；TCP 只是 ICE-TCP/TURN-TCP fallback。
- **SSH**：TCP 上的安全通道/隧道，不原生承载 UDP。
- **WebSocket**：TCP + TLS + HTTP upgrade。
- **WebTransport**：HTTP/3/QUIC，浏览器可选。

但在 AnyTTY 架构里，它们都通过 **Adapter** 暴露同一套 `Session/Stream/MediaSession`。

## 6. 领域组件

### 6.1 Client

- Native UI：Android、Flutter、Windows/macOS。
- Web：本地 WebSocket bridge 或 HTTP。
- TUI/CLI。
- SDK。

Client 不创建 transport 类型；只调用 Engine Session API。

### 6.2 Engine

- 维护 session、stream、media。
- 调用 Route Selector。
- 维护 auth context、resource registry、stats。
- 把 Resource Protocol 帧交给对应 handler。

### 6.3 Access Server

- 接受 Session/Stream。
- 把 stream 首帧的 `opaque_token` 绑定到 resource handler。
- 不判断底层是 WebRTC 还是 QUIC。

### 6.4 Endpoint Host

- 屏幕/音频捕获。
- codec 选择。
- 输入注入。
- 媒体编码和发送。
- 不再直接持有 Pion peer。

### 6.5 Adapter

- WebRTC、WebSocket、TCP/SSH、QUIC。
- 只负责字节流/媒体帧/建链。
- 不解释 terminal/file/browser 业务。

## 7. 传输契约

### 7.1 能力

```go
type Capabilities struct {
    ProtocolVersion uint16

    ReliableStreams bool
    UnreliableMedia bool
    Datagrams       bool
    HalfClose       bool

    Relay           bool
    WebTransport    bool

    MaxFrameBytes      int
    MaxMediaFrameBytes int
    MaxBitrateBPS      int64

    // 仅用于诊断，不参与业务分支。
    TransportKind string
}
```

### 7.2 Adapter

```go
type Adapter interface {
    Dial(ctx context.Context, spec DialSpec) (Session, error)
    Listen(ctx context.Context, spec ListenSpec) (Listener, error)
}
```

### 7.3 Listener / Session

```go
type Listener interface {
    AcceptSession(ctx context.Context) (Session, error)
    Addr() string
    Close() error
}

type Session interface {
    Capabilities() Capabilities

    OpenStream(ctx context.Context, spec StreamSpec) (MessageStream, error)
    AcceptStream(ctx context.Context) (MessageStream, error)

    OpenMedia(ctx context.Context, spec MediaSpec) (MediaSession, error)
    AcceptMedia(ctx context.Context) (MediaSession, error)

    PeerBinding() (ChannelBinding, error)
    Stats() Stats
    Done() <-chan struct{}
    // 带关闭原因终止整条 Session（联动关闭全部 stream 与 MediaSession），供撤权/过期/协助结束阻断对端自动重连。
    CloseWithReason(reason CloseReason) error
    Close() error
}
```

### 7.4 MessageStream

```go
type MessageStream interface {
    Send(ctx context.Context, frame []byte) error
    Recv(ctx context.Context) ([]byte, error)

    // HTTP/CONNECT/WebSocket 需要半关闭。
    CloseWrite() error

    // 异常中止，不能伪装成正常 EOF。
    Reset(error) error

    Close() error
}
```

### 7.5 MediaSession

```go
type MediaSession interface {
    SendFrame(ctx context.Context, frame MediaFrame) error
    RecvFrame(ctx context.Context) (MediaFrame, error)

    RequestKeyframe()
    SetBitrate(bps int64)

    // 传输层反馈给编码器。
    OnTargetBitrate(func(bps int64))
    OnBackpressure(func(congested bool))

    Stats() MediaStats
    Close() error
}
```

### 7.6 MediaFrame

```go
type MediaTrack uint8

const (
    MediaTrackVideo MediaTrack = iota + 1
    MediaTrackAudio
    MediaTrackCursor
)

type MediaFrame struct {
    Track      MediaTrack
    FrameID    uint64
    Codec      string
    IsKeyframe bool
    Flags      uint32

    Timestamp  time.Time
    Data       []byte // 完整 PYW1 或完整 Annex-B access unit
}
```

约束：

- PyroWave：`Data` 必须是完整 `PYW1` 帧。
- H.264/H.265：`Data` 必须是完整 access unit。
- 传输层可以分片，但 MediaSession 对外只交付完整帧。
- 音频独立 `MediaTrackAudio`，不能混进视频 DataChannel。

### 7.7 RoutePlan

```go
type RouteKind string

const (
    RouteDirect RouteKind = "direct"
    RouteCloud  RouteKind = "cloud"
    RouteRelay  RouteKind = "relay"
    RouteSSH    RouteKind = "ssh"
    RouteWeb    RouteKind = "web"
)

type RoutePlan struct {
    Kind            RouteKind
    EndpointID      string
    Address         string
    RelayEndpoint   string
    NetworkHandle   uint64
    PreferredKinds  []string
    Deadline        time.Time
}
```

### 7.8 ChannelBinding

```go
type ChannelBinding struct {
    Kind     string // dtls-cert-sha256 / tls-exporter / ssh-host-key
    Value    string
    Verified bool
}
```

Auth 不能只验 `DeviceHello`。Device identity 必须绑定到实际通道。

## 8. Resource Protocol

### 8.1 绑定

每条逻辑流首帧：

```text
StreamOpen {
    version
    resourceKind
    opaqueToken
    capabilities
}
```

服务端收到后建立：

```text
opaqueToken -> resource handler
```

后续帧只在该流内处理。

### 8.2 通用帧

```text
[version u16][type u8][flags u16][length u32][payload]
```

规则：

- 必须长度前缀。
- 不得依赖 WebRTC message boundary 或 QUIC packet boundary。
- 单帧有上限，超限报错并关闭对应资源。
- 控制/输入优先级高于文件和浏览器批量数据。

### 8.3 资源类型

| 资源 | 语义 | 传输要求 |
|---|---|---|
| Terminal | PTY 输出、screen delta、输入、resize、history | 可靠、有序 |
| Input | pointer/keyboard/text | 可靠、有序、高优先级 |
| Files | 分片、ACK、credit、暂停恢复 | 可靠、有序 |
| Browser | HTTP/CONNECT/WebSocket、半关闭 | 可靠、有序、半关闭 |
| Image/PDF/HTML | 文件字节/预览 | 可靠、有序 |
| Desktop | 视频/音频媒体 | MediaSession |

### 8.4 Terminal

保留现有 `TypePTYOutput`、`TypeScreen`、`TypeInput`、`TypeResize`、`TypeHistory*` 语义。

建议：

- 一个 terminal 一条逻辑流。
- 输入走高优先级子流或同流高优先级帧。
- 关闭使用 `CloseWrite/Reset`，不丢 final output。

### 8.5 Files

- 一个传输任务一条逻辑流。
- 保留应用层 ACK/credit 和暂停恢复。
- QUIC/WebRTC 的 transport flow control 不能替代文件层 credit。
- 不允许把文件帧和 terminal 帧混在一条流。

### 8.6 Browser

- 一个 HTTP 请求/一个 CONNECT/一个 WebSocket 一条逻辑流。
- 保留半关闭：
  - 客户端 `CloseWrite`
  - 服务端 `CloseWrite`
  - 异常 `Reset`
- 保留 512 KiB window、4 MiB bounded queue、upload credit。
- 不终止 TLS。

### 8.7 图片、PDF、HTML

这些是文件/预览应用层：

- 图片大小、尺寸、预览安全检查保持现有逻辑。
- PDF/HTML 使用本地 viewer/WebView。
- 不新增专用 transport。
- 视频文件预览走文件/browser 流；桌面实时视频走 MediaSession，两者不要混。

## 9. 桌面媒体协议

### 9.1 编码与帧

- H.264/H.265：Annex-B access unit。
- PyroWave：完整 `PYW1`。
- 每个 MediaFrame 带 `FrameID`、`IsKeyframe`、`Codec`。
- PyroWave 每帧可作为恢复点。
- H.264/H.265 丢失后请求 keyframe。

### 9.2 媒体通道

WebRTC adapter：

- 一条可靠 DataChannel：资源流 mux。
- 一条 unordered/no-retransmit DataChannel：视频。
- 音频保留现有 RTP 路径，或后续统一 media track。

QUIC adapter：

- 一条 QUIC 连接。
- 可靠 streams：terminal/input/files/browser/events。
- 视频：DATAGRAM 分片或 uni-stream-per-frame。
- 音频：独立 datagram/track。

### 9.3 分片头

如果使用 DATAGRAM：

```text
[magic u32][version u8][track u16][epoch u32][frameID u64]
[fragIndex u32][fragOffset u32][fragCount u16]
[frameLen u32][flags u16][timestamp u64][payload]
```

规则：

- `fragOffset` 必填，不能只依赖 fragIndex，因为 PMTU 可能变化。
- `epoch` 防止重连/切编码器串帧。
- `fragCount` 至少 u16。
- 不完整帧直接丢弃。
- 视频不做 head-of-line 重传。
- 保留发送窗口和最大 in-flight 帧数。

### 9.4 DATAGRAM vs uni-stream-per-frame

必须 benchmark 后再定：

- DATAGRAM：共享 QUIC connection cwnd，无应用层重组，但需要自己处理 PMTU/顺序。
- uni-stream-per-frame：避免应用层重组，但 stream 调度和取消有成本；陈旧帧用 `CancelWrite`/`StopSending`。

当前只作为设计选项，不在文档阶段强行选定。

### 9.5 反馈

MediaSession 必须支持：

- `RequestKeyframe`
- `OnTargetBitrate`
- `OnBackpressure`
- `Stats`

服务端不能只靠固定 `BufferedAmount` 阈值丢弃整个 GOP。媒体队列应有：

- 目标延迟
- 帧龄
- 队列上限
- 关键帧恢复
- 低帧率/低码率/低分辨率 fallback

## 10. Route 与自动选择

### 10.1 输入

```text
client capabilities
server capabilities
network probe
resource requirements
policy
```

### 10.2 服务端能力

Endpoint 应能公布：

```text
transports  = [quic, webrtc, websocket, ssh]
relay       = true/false
udp         = true/false
codecs      = [pyrowave, h265, h264]
max_bitrate
media       = true/false
```

### 10.3 选择流程

```text
Client Hello + Server Hello
        │
        ▼
能力过滤（双方都支持）
        │
        ▼
网络探测（UDP/TCP/SSH/relay）
        │
        ▼
资源需求过滤（terminal/files/media）
        │
        ▼
Route Scoring（延迟、丢包、成本、安全）
        │
        ▼
RoutePlan + Adapter
        │
        ▼
Session
        │
        ▼
健康监控 -> 保持 / fallback / 升级
```

### 10.4 选择矩阵

| 场景 | 首选 | fallback |
|---|---|---|
| Native Direct LAN，UDP 正常 | QUIC | WebRTC UDP |
| Native Cloud P2P | QUIC | WebRTC TURN/UDP |
| UDP 被封锁 | WebRTC ICE-TCP / TURN-TCP | SSH/TCP |
| SSH-only | SSH/TCP | 控制/文件；媒体降级 |
| Web 本地 | WebSocket bridge | 无 |
| Web 远程 | HTTP/WebSocket | WebTransport 可选 |
| 旧客户端 | WebRTC | 无 |
| 仅 TCP 企业网络 | SSH/TCP | 低帧率 H.264/H.265 |
| 高码率 PyroWave | QUIC/WebRTC media | 降分辨率/码率 |

### 10.5 选择规则

1. 双方能力不匹配的路径直接排除。
2. 没有安全认证的路径直接排除。
3. UDP 可达且质量正常时优先 QUIC/WebRTC，不因为“TCP 可靠”就选 TCP。
4. TCP 只在 UDP 不可达、被封锁、SSH-only 或 relay 需要时使用。
5. media 需要高码率/低延迟时，不能把 SSH/TCP 选为正常视频路径。
6. Web 不选 raw QUIC。
7. 默认一个 Session 一个 RoutePlan；不要为 terminal/files/browser 随意混用多套连接。
8. fallback 必须有 hysteresis/cooldown，并记录 reason。

## 11. 安全模型

> 完整的身份、Local-First 配对体系（当前落盘长期二维码/`MXP2` + 9 位临时协助码；后续 Phase D 可选 `anytty cloud login` 供 TUI/CLI 与桌面端复用，Flutter App 默认不做登录）、2×2 极简授权（`full`/`view_only` × `persistent`/`ephemeral`）与即时撤权设计见 `access/docs/ACCESS_PAIRING_DESIGN.zh-CN.md`。

- 设备身份认证。
- Channel binding：
  - WebRTC：DTLS certificate SHA-256。
  - QUIC：TLS 1.3 exporter 或证书指纹。
  - SSH：host key。
  - WebSocket：HTTP/TLS session。
- 授权模型与传输解耦：所有配对入口全部收敛为 Daemon 签发的 client-bound `CapabilityGrant`；传输层不感知协助码、二维码或账号，只提供 `PeerBinding()` 与 `CloseWithReason(reason)`。
- 实时撤权与降权：撤权或 `ephemeral` 会话结束必须关闭整条 `Session`（联动停采集与释放键鼠）并透传 `AUTH_REVOKED` / `EPHEMERAL_ENDED` 阻止客户端自动重连。
- 资源授权：opaque token + session stamp + grant。
- Replay protection。
- Bounded queues。
- Relay 授权。
- 不允许未认证 UDP。
- transport 可替换，但身份绑定和授权模型不能替换。

## 12. 观测与 HUD

统一 `Stats`：

```go
type Stats struct {
    Route       string
    Transport   string
    RTT         time.Duration
    Loss        float64
    BitrateBPS  int64
    FPS         float64
    EncodeMS    float64
    DecodeMS    float64
    QueueBytes  uint64
}
```

要求：

- WebRTC candidate、QUIC connection ID 只作为可选诊断字段。
- HUD 不依赖 transport 私有类型。
- 用户能看到 route/transport/codec/FPS/bitrate/latency。
- fallback 需要记录 `reason`，方便排查。

## 13. 客户端映射

### 13.1 Native

```text
Flutter UI -> Engine Session -> Session/Stream/MediaSession -> Adapter
```

- UI 不创建 `RTCPeerConnection`。
- Android native decoder 只接收完整 MediaFrame。
- HUD 从 Stats 读取。

### 13.2 Web

```text
Browser -> WebSocket bridge -> Go binding -> Adapter
```

- 本地 Web 保持 `WebSocketBindingBackend`。
- 远程 Web 保持 HTTP/hub。
- 可选 WebTransport 必须单独 capability，不能默认要求。
- 浏览器 WebRTC 只在部署明确支持时启用。

### 13.3 SSH/TCP

```text
Resource Protocol -> MessageStream -> SSH/TCP adapter
```

- 终端/文件/浏览器优先可用。
- 桌面视频降级或控制-only。
- 不把 SSH 伪装成低延迟媒体路径。

### 13.4 SDK

- Go/Python/TS 共享 resource protocol 和 contract。
- SDK 不需要实现 SDP/ICE。
- TypeScript 目前是占位，不应先承诺完整 transport。

## 14. 服务端映射

- Access server：接受 Session/Stream，解析 Resource Protocol。
- Endpoint host：capture/encode/input，输出 MediaFrame。
- Cloud/Relay：Route adapter；私有仓库实现。
- SSH：Route adapter。
- Web：本地 WebSocket bridge 或远端 HTTP。

服务端不出现：

```text
SetAnswer("")
MediaChannel()
WebRTCMessageChannel
```

作为业务接口。

## 15. 当前代码映射

### 15.1 保留并演进

| 现有位置 | 处理 |
|---|---|
| `shared/transport` | 保留可靠流原语，向上收敛 contract |
| `access/engine/port` | 收敛 peer/adapter contract，移除业务可见的 WebRTC 类型 |
| `access/engine/runtime` | 负责 session/route 生命周期 |
| `access/transport/webrtc` | 保留为 WebRTC adapter 底层 |
| `shared/transport/datachannel` | 保留为 WebRTC 可靠流实现 |
| `access/engine/dependency_guard_test.go` | 保留依赖门禁 |

### 15.2 需要解耦的泄漏点

- `access/desktop/codec.go`：Pion MIME 依赖改为 codec metadata。
- `access/desktop/pattern.go`：`media.Sample` 改为 `MediaFrame`。
- `access/desktop/session.go`：SDP/Offer/Answer 留在 WebRTC adapter。
- `access/desktop/receiver.go`、`audio.go`：与 Pion 解耦。
- `access/desktop/endpointhost/host.go`：capture/encode 不直接依赖 Pion。
- `access/server/desktop.go`：去掉 `SetAnswer`/`MediaChannel()` 业务语义。
- `access/engine/binding/engine.go`：不再向 native 传 `WebRTCMessageChannel`。
- `access/engine/binding/enginehost/desktop.go`：`StartDesktop`/`StartDesktopMediaStream` 改为中性 media API。
- `clients/flutter/lib/src/features/desktop/data/native_desktop_transport.dart`：SDP 只存在于 adapter。
- `access/server/session.go`：`uint16 channel` 保留为 WebRTC mux 内部细节，不作为顶层资源概念。

### 15.3 不能做的新平行栈

不要新增一套与现有 `shared/transport` / `port` / `runtime` 并行的抽象。  
新 contract 应该：

- 从现有接口演进；
- 旧接口作为 adapter 内部实现；
- 通过兼容层逐步迁移。

## 16. 需求覆盖

| 需求 | 机制 | 状态 |
|---|---|---|
| Android 原生 UI | Client 层不变 | 保持 |
| PyroWave/H.265/H.264 | MediaSession + codec | 保持 |
| 60fps | WebRTC/QUIC media | 当前可验证 |
| 500Mbps 长期 | 可替换 media adapter | 未验证 |
| HUD | Stats contract | 需迁移字段 |
| Web 本地 | WebSocket bridge | 保持 |
| Web 远程 | HTTP/WebSocket | 保持 |
| SSH | Route/TCP adapter | 保持 |
| UDP 不稳定 | TURN/TCP/SSH fallback | 保持 |
| Terminal | MessageStream | 适配 |
| Files | MessageStream + credit | 适配 |
| Browser | 半关闭流 | 适配 |
| 图片/PDF/HTML | 文件/预览 | 不变 |
| Desktop video | MediaSession | 重构重点 |
| Desktop audio | MediaTrackAudio | 补全 |
| Cloud/Relay | Route adapter | 私有仓库 |
| 旧客户端 | WebRTC adapter | 保持 |
| JPP | 未定义 | 待确认 |

## 17. 迁移阶段

### Phase 0：基线

- 独立修复前置项：补齐 Mac `cmd/anytty-screen-capture/Capture.swift` PyroWave `-framed` 缺失的 `"ATF1"` 头与 `access/desktop/pattern.go` fail-fast 检查，避免把捕获端 framing bug 混入传输基线。
- 固化当前 WebRTC 行为。
- 固化 H.265/PyroWave 媒体测试。
- 建立 contract 测试框架。
- 不改变用户可见行为。

### Phase 1：Contract 收敛

- 在现有抽象上定义 `Session/MessageStream/MediaSession`。
- WebRTC adapter 包装现有 Pion 实现。
- terminal/files/browser 只改边界，不改业务语义。

### Phase 2：服务端与安全

- 增加 `Listener/AcceptSession/AcceptStream/AcceptMedia`。
- 增加 `opaqueToken` 首帧绑定。
- 增加 `CloseWrite/Reset`。
- 增加 ChannelBinding。
- 保持旧客户端兼容。

### Phase 3：桌面媒体

- 移除 `access/desktop` 的 Pion 依赖。
- 建立完整帧 MediaFrame。
- 补 audio、keyframe、bitrate、backpressure、stats。
- 修复媒体队列策略；使用目标延迟而不是单一固定阈值。

### Phase 4：Web/TCP/SSH Adapter

- 本地 Web 继续 WebSocket bridge。
- SSH/TCP 作为 Route。
- 媒体在 TCP/SSH 上降级。
- 验证 files/browser/terminal。

### Phase 5：可选 QUIC

- 真机 LAN benchmark：DATAGRAM vs uni-stream-per-frame。
- 一条 QUIC 连接承载控制流和媒体。
- 单 UDP socket / RFC 7983 demux（若与 ICE 共存）。
- 通过 gate 才设为 native 默认。

### Phase 6：Cloud/Relay/WebTransport

- Cloud Edge 和 Relay 在 `anytty-cloud` 实现。
- WebTransport 可选。
- 旧 WebRTC 客户端继续 fallback。

## 18. 测试策略

### Contract 测试

同一套测试跑多个 adapter：

- Session open/close。
- Stream send/recv、half-close、reset。
- Resource token 绑定。
- Files credit/ACK。
- Browser HTTP/CONNECT/WebSocket。
- Terminal ordering/history。
- Media complete frame、keyframe、drop。
- Stats 一致性。

### 网络测试

- Loopback、LAN、NAT、Cloud、Relay、SSH。
- 0/1/3/5% 丢包。
- 10/50/150ms RTT。
- MTU 变化、乱序、重复。
- Wi-Fi/蜂窝切换。
- 断线重连和 fallback。

### 设备矩阵

- Mac M2 host/client。
- Windows host/client。
- Xiaomi 15 Android。
- Web 本地 bridge。
- Web 远程。
- TUI/CLI。

### 媒体矩阵

- 720p30/60、1080p60。
- H.264/H.265/PyroWave。
- 静态桌面、滚动、视频、游戏。
- HUD latency/FPS/bitrate/Kbps。
- 音频同步和断帧恢复。

### 验收门槛

1. WebRTC 现有行为无回归。
2. 去掉 Pion 后 desktop 仍能编译和运行。
3. PyroWave 完整帧；H.265 启动稳定。
4. terminal/files/browser 全部通过。
5. Web 本地 bridge 不变。
6. SSH/TCP fallback 可用。
7. 鉴权绑定和 half-close 测试通过。
8. QUIC 只有通过 benchmark gate 才能默认启用。

## 19. 风险与开放问题

### 风险

- **QUIC 性能**：当前 datagram 约 80Mbps 上限，GSO 平台支持有限。
- **WebRTC 耦合**：desktop 核心依赖 Pion，解耦工作量最大。
- **Cloud 边界**：QUIC relay/edge 在私有仓库，公共仓库无法单独完成。
- **TCP fallback**：能连上但延迟差，不适合高帧率。
- **WebRTC ICE-TCP**：浏览器支持不一致，TURN/TCP 更可靠。
- **旧客户端**：需要版本协商和双栈。
- **PyroWave**：全帧内编码，高分辨率高帧率对带宽要求高。
- **媒体队列**：固定字节阈值容易在 IDR 后误丢 P 帧；应改为目标延迟/帧龄策略。
- **颜色/时钟**：Mac BT.709 与 Android BT.601 仍需校准。

### 开放问题

1. **JPP 是什么？** 仓库无字面量；需明确是 JNI/FFI、JPG/PNG/PDF 预览，还是其他模块。
2. 默认媒体路径是否继续使用 WebRTC RTP，还是统一到 DataChannel/MediaSession？
3. QUIC 是否和 ICE 共用单 UDP socket，还是独立端口？
4. Web 远程是否需要浏览器 WebRTC，还是继续 HTTP/WebSocket？
5. 旧客户端支持窗口多久？
6. Cloud P2P/Relay 的 QUIC 迁就是否单独排期？
7. 500Mbps 目标是 LAN 空闲环境还是实际 60fps 场景？
8. SSH 路径是否允许低帧率桌面，还是只允许 terminal/files/browser？

## 20. 审核清单

请重点挑战：

- [ ] 这套架构是否仍然让业务层依赖 transport 类型？
- [ ] `Session/Listener/MessageStream/MediaSession` 是否覆盖 terminal、input、files、browser、desktop、audio、events、HUD？
- [ ] 服务端的 `AcceptStream/AcceptMedia`、opaque token 首帧绑定是否完整？
- [ ] WebRTC adapter 能否在内部继续使用单 DataChannel + `uint16 channel` mux，而不要求动态 DataChannel？
- [ ] `CloseWrite/Reset` 是否满足 browser proxy 的 HTTP/CONNECT/WebSocket？
- [ ] ChannelBinding 是否覆盖 DTLS/TLS/SSH/Web？
- [ ] MediaFrame 是否明确完整 PYW1 / Annex-B，并支持 keyframe、audio、clock sync？
- [ ] 媒体队列是否应该用目标延迟/帧龄，而不是固定字节阈值？
- [ ] Route Selector 的输入、打分、fallback、hysteresis 是否足够？
- [ ] TCP/SSH 是否被错误地当成高帧率媒体路径？
- [ ] Web 是否保持 WebSocket/HTTP，不强制 raw QUIC？
- [ ] QUIC 是否保持可选 adapter，而不是阻塞当前清理？
- [ ] 当前 `access/desktop`、`access/server`、`access/engine/binding` 的泄漏点是否列全？
- [ ] 是否避免了与现有 `shared/transport` / `port` / `runtime` 平行的第二套抽象？
- [ ] JPP 是否已定义并归属？
- [ ] Cloud/Relay 的私有仓库边界是否明确？
- [ ] 旧客户端和 WebRTC fallback 是否有长期策略？
