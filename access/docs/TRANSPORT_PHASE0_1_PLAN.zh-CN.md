# Transport Refactor — Phase 0 + Phase 1 实施与子 Agent 拆单计划

状态：Proposed for Agy review  
版本：0.2  
日期：2026-12-07  
基线：`/Users/lozzow/Documents/workdir/anytty/worktrees/transport-refactor`  
分支：`feature/transport-architecture`  
起点：`0d6c7f7f`（干净 main）  
上游设计：`access/docs/TRANSPORT_ARCHITECTURE.zh-CN.md` v1.0

> 本文件只描述 Phase 0/1 的计划，不包含实现代码。Phase 0/1 完成并分别经 Agy 复审通过后，才进入 Phase 2。
>
> 本计划遵守以下红线：
> - 不新建与 `shared/transport`、`access/engine/port`、`access/engine/runtime` 平行的第二套抽象。
> - 不回退 Phase A–D：2×2 鉴权、view_only、CloseWithReason、9 位协助码、AccountOpen、D4 subject 撤权、D3 TUI 统一列表。
> - 公开仓不 import `anytty-cloud`；不破坏 `access/transport/{securetransport,ticket,protocol,client}`、`access/cloud`、`proto/cloud/v1`。
> - `dependency_guard_test.go` 与 `TestPublicRemote` 必须持续全绿。
> - 每个 Phase 完成后先报 Agy 复审，通过后才进入下一 Phase。

---

## 0. 当前代码盘点结论

### 0.1 已有可复用的真值

| 位置 | 现状 | 复用方式 |
|---|---|---|
| `shared/transport.Transport` | `Send/Recv/Close/Done` 的可靠 frame API | 保留为 legacy；新 `Session` 不嵌入，旧 raw 路径与新 Session 路径互斥 |
| `shared/transport.Listener` | `Accept(ctx) (Transport, error)` | 保留为 legacy；新增 `SessionListener`，旧 listener 继续可用 |
| `shared/transport.MediaChannel` | 单条 best-effort media channel | 保留；新 `MediaSession` 在其上包装完整帧语义 |
| `shared/transport/datachannel.Transport` | 单可靠 DataChannel、优先级、背压、有界接收队列 | 保留；新增 `datachannel.Session` + stream mux |
| `access/transport/webrtc.Answerer` | Pion answerer，创建 `protocol` + `media` DataChannel | 新增 `webrtc.Session` 包装现有 `datachannel.Transport` |
| `access/engine/port.WebRTCPeer` | Pion primitive（offer/answer/ICE/DTLS） | Phase 1 不把 `shared/transport` 引入 port，避免破坏 dependency guard |
| `access/sessions.CloseReason` | auth_revoked / auth_expired / ephemeral_ended / host_denied | 收敛为 `shared/transport.CloseReason` 的 alias，服务端映射不变 |
| `shared/remoteauth.ChannelBinding` | proto-backed DTLS/TLS/SSH/Unix binding | 保持 wire/auth 真值；新增 neutral binding 转换，不复制授权模型 |
| `access/server/session.go` | 单连接 + `uint16 channel` + stream registry | Phase 1 不改行为；Phase 2 才迁移为 `AcceptStream/AcceptMedia` |

### 0.2 关键依赖方向

- `shared/remoteauth` 已 import `shared/transport`，因此 `shared/transport` 不能反向 import `shared/remoteauth`。
- `access/engine/dependency_guard_test.go` 明确禁止 `access/engine/port` import `shared/transport`、`shared/remoteauth`、`access/engine/runtime`、adapters。
- `access/engine/runtime` 的常规代码也不能 import adapters / Pion。
- 所以 Phase 1 的 contract 放在 `shared/transport`；Pion adapter 放在 `access/transport/webrtc` 与 `access/engine/adapter/webrtc/pion`；`port` 继续只做 Pion primitive。
- `anytty-cloud` 依赖的公开包路径在 Phase 1 不改名、不移动。

### 0.3 不在 Phase 0/1 做的

- 不改 `access/server` 的资源路由行为，不要求客户端切换协议。
- 不改 `access/desktop` 的 Pion/SDP 依赖（Phase 3）。
- 不改 Flutter/Web/native SDP 处理（Phase 3/4）。
- 不引入 QUIC（Phase 5）。
- 不引入 PyroWave 未提交 WIP；Phase 0 基线只覆盖干净 main 的 H.264/H.265 + WebRTC + memory/unix。
- 不删除 legacy `Transport`/`Listener`/`MediaChannel`；它们继续作为兼容层。
- 同一连接只能走 legacy raw `Transport` 或新 `Session` 其中一种，绝不同时运行两套读循环。

---

## 1. Phase 0：基线固化 + transport-neutral 契约测试套件

### 1.1 目标

1. 在干净 worktree 固化当前 H.264/H.265、WebRTC、datachannel 行为；memory/unix 仅保留既有基线测试。
2. 建立同一套 contract test 的 reference fake 自测，Phase 1 再把 memory/unix/datachannel/WebRTC 正式 adapter 接入同一套用例。
3. 先写测试，不改变用户可见行为；Phase 0 合并后 `go test ./...` 与现有测试全部保持绿。
4. 把 `TRANSPORT_ARCHITECTURE.zh-CN.md` 纳入仓库，作为后续 Phase 的权威设计。

### 1.2 Phase 0 交付

- `access/docs/TRANSPORT_ARCHITECTURE.zh-CN.md`（从 windows-v3 复制的未提交文档）
- `access/docs/TRANSPORT_PHASE0_1_PLAN.zh-CN.md`（本计划，Agy 批准后提交）
- `shared/transport/contract.go`：Phase 1 的纯净接口定义先在这里落盘（不接生产路径、不嵌入 `Transport`），让 Phase 0 contract suite 可以针对同一组签名编写。
- `shared/transport/contracttest/` 新包：
  - `doc.go`：说明 contract suite 只依赖 `shared/transport`，不依赖 Pion/Cloud/CLI/wire。
  - `suite.go`：`Run(t *testing.T, factory Factory)`；`Factory` 创建一对已连接的 client/server `Session`。
  - `cases_stream.go`：stream/lifecycle/half-close/reset/opaque payload 用例。
  - `cases_media.go`：完整帧/keyframe/backpressure/stats 用例。
  - `cases_binding.go`：ChannelBinding/CloseReason 用例。
  - `suite_test.go`：用包内 reference fake 先自测 suite 本身。
- `access/transport/webrtc/baseline_test.go`（复用现有 Pion loopback/fake peer factory，固化现有 WebRTC protocol + media DataChannel 行为；不构造新 Session）
- `access/desktop/media_contract_test.go`（合成 Annex-B H.264/H.265 keyframe/P-frame 的完整帧边界测试；不引入 PyroWave）

> Phase 0 明确**不**给 memory/unix/datachannel/webrtc 写临时假 Session 包装；这些正式 adapter 与 contracttest 接入全部留到 Phase 1，避免一次性包装代码。

### 1.3 Phase 0 contract 覆盖矩阵

| 用例 | 断言 | reference-fake (P0) | datachannel baseline (P0) | webrtc baseline (P0) | memory/unix (P1) |
|---|---|---|---|---|---|
| Session dial/listen/accept | 双方 `Capabilities`、`PeerBinding` 非零、`CloseReason` 生命周期 | ✓ | — | — | Phase 1 |
| Close normal / unspecified | `CloseWithReason(Normal)` 后 `CloseReason()==Normal`；初始为 `Unspecified` | ✓ | — | — | Phase 1 |
| Close terminal reason | auth_revoked/auth_expired/ephemeral_ended/host_denied 透传，`Terminal()==true` | ✓ | — | — | Phase 1 |
| OpenStream/Send/Recv | 双向、顺序、多 stream 不串流、payload 完全 opaque | ✓ | — | — | Phase 1 |
| Large frame | `<= MaxFrameBytes` 可过；超限显式错误 | ✓ | — | — | Phase 1 |
| CloseWrite | 对端 Recv 先排空已发送帧，再 EOF；可继续反向发送 | ✓ | — | — | Phase 1 |
| Reset | 对端收到稳定 reset 错误，不能伪装 EOF | ✓ | — | — | Phase 1 |
| Context cancel | Send/Recv/Accept 及时返回 `context.Canceled` | ✓ | — | — | Phase 1 |
| Peer close | 未读帧不丢；关闭后 Send 返回 EOF/稳定错误 | ✓ | — | — | Phase 1 |
| Opaque token | `StreamSpec.OpaqueToken`/`Spec()` 原样透传；不测 server 绑定 | ✓ | — | — | Phase 1 |
| Media complete frame | 分片后重组为完整 frame；不完整帧丢弃 | ✓ | baseline | baseline | Phase 1 |
| Media keyframe/backpressure | `RequestKeyframe`/`OnBackpressure` 回调；Stats 有值 | ✓ | baseline | baseline | Phase 1 |
| H.264/H.265 frame | Annex-B keyframe/P-frame 的 `IsKeyframe` 与边界 | ✓ | baseline | baseline | Phase 1 |
| Legacy compatibility | 旧 raw `Transport` 路径与 legacy `Listener` 不变；Session 路径互斥 | ✓ | ✓ | ✓ | Phase 1 |

> Phase 0 的 contract suite 只由 reference fake 驱动；datachannel/WebRTC 只做现有行为基线，不构造新 Session。memory/unix/datachannel/WebRTC 的完整 contract 接入在 Phase 1。`—` 表示 Phase 0 不跑该组；`baseline` 表示只固化现有行为，不声称满足新 Session 契约。

### 1.4 Phase 0 子 Agent 拆单

#### Phase 0A：contract suite 自测（reference fake）

- 全盘交底：本计划的 §0/§1、`shared/transport/transport.go`、dependency guard。
- 只新增 `shared/transport/contract.go` 与 `shared/transport/contracttest/`，用包内 reference fake 自测；不写 memory/unix/datachannel/webrtc 的临时 Session 包装。
- 验收：
  ```bash
  go test ./shared/transport/contracttest ./shared/transport
  go test ./shared/transport/...
  ```

#### Phase 0B：datachannel + WebRTC + H.264/H.265 baseline

- 全盘交底：§1.3 基线列、`shared/transport/datachannel`、`access/transport/webrtc/answerer.go`、`access/desktop/pattern.go`、现有 Pion test fake。
- 不引入 PyroWave；只测 H.264/H.265 与完整帧边界；不构造新 Session，只固化现有 raw Transport/MediaChannel 行为。
- WebRTC baseline 至少一个真实 Pion loopback；其余可用现有 fake peer factory。
- 验收：
  ```bash
  go test ./shared/transport/datachannel ./access/transport/webrtc ./access/desktop
  go test ./shared/transport/...
  ```

#### Phase 0 lead 收口

- 检查 contract suite 不 import Pion/Cloud/CLI。
- 跑完整基线：
  ```bash
  go test ./shared/transport/... ./access/transport/webrtc/... ./access/engine/... \
    ./access/server/... ./access/desktop/... ./access/remote/... ./shared/remoteauth/...
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  go test ./access/remote -run 'TestPublicRemote'
  ```
- 提交 Phase 0，报 Agy 复审；批准后才进入 Phase 1。

---

## 2. Phase 1：Contract 收敛 + 兼容 adapter

### 2.1 精确 Go 接口签名（放在 `shared/transport/contract.go`）

```go
package transport

import (
    "context"
    "time"
)

// CloseReason is the stable reason carried by Session.CloseWithReason and
// access TypeSessionClose. It is intentionally transport-neutral.
type CloseReason uint8

const (
    // CloseReasonUnspecified is the zero value while the Session is open or
    // when a peer vanished without a reason. It is not a terminal reason.
    CloseReasonUnspecified CloseReason = iota
    CloseReasonNormal
    CloseReasonAuthRevoked
    CloseReasonAuthExpired
    CloseReasonEphemeralEnded
    CloseReasonHostDenied
)

func (reason CloseReason) String() string
func (reason CloseReason) Terminal() bool

// ChannelBinding is the adapter's proof of the actual secure channel.
// It is converted to shared/remoteauth.ChannelBinding at the auth boundary;
// no SDP/ICE/Cloud type may construct it.
type ChannelBinding struct {
    Kind ChannelBindingKind
    Hash [32]byte
}

type ChannelBindingKind string

const (
    ChannelBindingDTLSCertSHA256 ChannelBindingKind = "dtls-cert-sha256"
    ChannelBindingTLSExporter    ChannelBindingKind = "tls-exporter"
    ChannelBindingSSHHostKey     ChannelBindingKind = "ssh-host-key"
    ChannelBindingLocalUnix      ChannelBindingKind = "local-unix"
)

func (binding ChannelBinding) Validate() error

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

    // Diagnostic only; must not drive business branches.
    TransportKind string
}

type StreamSpec struct {
    StreamID     string
    ResourceKind string
    OpaqueToken  []byte
    Priority     int
    Metadata     map[string]string
}

type MediaSpec struct {
    Track        MediaTrack
    Codec        string
    MaxFrameBytes int
    BitrateBPS   int64
}

type DialSpec struct {
    Network   string
    Address   string
    Transport string
    Metadata  map[string]string
}

type ListenSpec struct {
    Network   string
    Address   string
    Transport string
    Metadata  map[string]string
}

type Adapter interface {
    Dial(ctx context.Context, spec DialSpec) (Session, error)
    Listen(ctx context.Context, spec ListenSpec) (SessionListener, error)
}

// SessionListener is new; the existing Listener stays for legacy Transport.
type SessionListener interface {
    AcceptSession(ctx context.Context) (Session, error)
    Addr() string
    Close() error
}

type Session interface {
    // Session is intentionally NOT a Transport. The legacy raw Transport and
    // the new Session are mutually exclusive on one connection; embedding
    // Transport would create a second competing Recv() reader and would force
    // fake Send/Recv methods onto QUIC in Phase 5.

    Capabilities() Capabilities

    OpenStream(ctx context.Context, spec StreamSpec) (MessageStream, error)
    AcceptStream(ctx context.Context) (MessageStream, error)

    OpenMedia(ctx context.Context, spec MediaSpec) (MediaSession, error)
    AcceptMedia(ctx context.Context) (MediaSession, error)

    PeerBinding() (ChannelBinding, error)
    Stats() Stats

    // CloseWithReason terminates the whole session, all streams and media.
    CloseWithReason(reason CloseReason) error

    // Close is equivalent to CloseWithReason(CloseReasonNormal), satisfying
    // io.Closer for lifecycle owners. It must be idempotent.
    Close() error

    // CloseReason returns Unspecified while open and the terminal reason after
    // Done() fires. It never invents a reason for an ungraceful peer vanish.
    CloseReason() CloseReason

    // Done closes after the session is fully terminated.
    Done() <-chan struct{}
}

// ReasonedCloser lets legacy transports opt into reason-aware close without
// changing the Transport interface.
type ReasonedCloser interface {
    CloseWithReason(reason CloseReason) error
}

type MessageStream interface {
    // Spec returns the immutable StreamSpec supplied by the opener. AcceptStream
    // obtains it from the streammux Open frame, including OpaqueToken and
    // ResourceKind.
    Spec() StreamSpec

    // Send/Recv transport 100% opaque application messages. No wire header,
    // uint16 channel, SDP, ICE, DataChannel or QUIC type is visible here.
    Send(ctx context.Context, frame []byte) error
    Recv(ctx context.Context) ([]byte, error)

    // Half-close the logical stream; the peer drains already-sent frames then
    // observes EOF. Must not close other streams or the Session.
    CloseWrite() error

    // Reset aborts this logical stream with a stable error; must not look like
    // a normal EOF.
    Reset(error) error

    Close() error
}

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
    Data       []byte // complete PYW1 or complete Annex-B access unit
}

type MediaSession interface {
    SendFrame(ctx context.Context, frame MediaFrame) error
    RecvFrame(ctx context.Context) (MediaFrame, error)

    RequestKeyframe()
    SetBitrate(bps int64)
    OnTargetBitrate(func(bps int64))
    OnBackpressure(func(congested bool))

    Stats() MediaStats
    Close() error
}

type Stats struct {
    Route      string
    Transport  string
    RTT        time.Duration
    Loss       float64
    BitrateBPS int64
    FPS        float64
    EncodeMS   float64
    DecodeMS   float64
    QueueBytes uint64
    Reason     string // last fallback/close diagnostic
}

type MediaStats struct {
    FramesSent      uint64
    FramesDropped   uint64
    KeyframesSent   uint64
    KeyframesRecv   uint64
    QueueBytes      uint64
    TargetBitrateBPS int64
    LastFrameID     uint64
}

// Stable errors are defined in contract.go so adapters can use errors.Is:
// ErrSessionClosed, ErrStreamClosed, ErrStreamReset, ErrFrameTooLarge.
```

### 2.2 CloseWithReason 与 `sessions.CloseReason` 的无缝衔接

- `shared/transport.CloseReason` 成为唯一枚举真值。
- `access/sessions/control.go`：
  ```go
  type CloseReason = transport.CloseReason

  const (
      CloseReasonUnspecified    = transport.CloseReasonUnspecified
      CloseReasonNormal         = transport.CloseReasonNormal
      CloseReasonAuthRevoked    = transport.CloseReasonAuthRevoked
      CloseReasonAuthExpired    = transport.CloseReasonAuthExpired
      CloseReasonEphemeralEnded = transport.CloseReasonEphemeralEnded
      CloseReasonHostDenied     = transport.CloseReasonHostDenied
  )
  ```
  `String()`/`Terminal()` 从 `access/sessions` 移到 `shared/transport`；因为 alias，现有调用 `sessions.CloseReasonAuthRevoked.String()`、`.Terminal()` 仍编译。
- `Session` 没有 raw `Send()`/`Recv()`；保留 `Close() error`（等价 `CloseWithReason(CloseReasonNormal)`，满足 io.Closer）。`CloseWithReason` 是带 reason 的终态入口。每个 adapter 用一个 `closeOnce` 保证终态只执行一次；`CloseReason()` 在 `Done` 前返回 `Unspecified`，关闭后返回实际原因。
- 旧 `access/server` 在 Phase 1 继续接收 legacy raw `Transport`；新 `Session` 路径未来由 Phase 2 的 `AcceptStream/AcceptMedia` 使用。两条路径**互斥**：同一连接不允许既跑 raw `Transport.Recv` 又跑 streammux 后台读循环。
- 兼容查询如果需要，只在 `access/server` 本地定义显式 `legacyTransportProvider` 只读断言；该接口不进入 `shared/transport` 公共契约，也不允许 Session 实现 raw `Send/Recv`。
- `access/sessions.TransportControl.CloseWithReason` 先检查 `transport.ReasonedCloser`；旧 transport 没有该能力时退回 `Close()`。
- `access/server/session.CloseWithReason` 保留现有 proto reason 映射；只把类型换成 alias，行为不变。
- Phase 1 增加 reason 透传 contract 测试，证明五类 reason 与旧 `remoteauthpb.SessionCloseReason` 映射不回归；对端 `CloseReason()` 可读取同一值。

### 2.3 PeerBinding 与 CapabilityOpen / AccountOpen 的无缝衔接

- `shared/transport.ChannelBinding` 是 adapter 对实际通道的 proof；不 import proto、不依赖 SDP/ICE。
- 保持 `shared/remoteauth.ChannelBinding` 为 auth wire 真值（proto enum + `[32]byte`）。
- 在 `shared/remoteauth` 新增转换文件：
  ```go
  func ChannelBindingFromTransport(binding transport.ChannelBinding) (ChannelBinding, error)
  func (binding ChannelBinding) TransportBinding() transport.ChannelBinding
  ```
  - `dtls-cert-sha256` -> `CHANNEL_BINDING_KIND_DTLS`
  - `tls-exporter` -> `CHANNEL_BINDING_KIND_DIRECT_TLS` 或 QUIC exporter（Phase 5 再细分；Phase 1 只允许 direct TLS）
  - `ssh-host-key` -> `CHANNEL_BINDING_KIND_SSH_HOST_KEY`
  - `local-unix` -> `CHANNEL_BINDING_KIND_LOCAL_UNIX`
  - 未知 kind/全零 hash 显式报错。
- `ClientHandshakeRequest.ChannelBinding` 与 `ClientAccountRequest.ChannelBinding` 不改类型；调用方在 adapter 上执行：
  ```go
  binding, err := session.PeerBinding()
  authBinding, err := remoteauth.ChannelBindingFromTransport(binding)
  ```
  然后照旧走 `ClientHandshake`/`ClientAccountHandshake`。
- 服务端 `ServerHandshake.Accept` 同样接收转换后的 `remoteauth.ChannelBinding`；`PeerBinding` 不能替代 DeviceHello/AccountOpen 的签名校验。
- Phase 1 只增加转换与测试，不改变 CapabilityOpen/AccountOpen 的 proto 或握手顺序。

### 2.4 WebRTC adapter：单 DataChannel + uint16 channel mux

- **不创建动态 DataChannel**：继续使用 `access/transport/webrtc.Answerer` 创建的 `protocol`（可靠有序）与可选 `media`（unordered）两条 DataChannel。
- 新增 `access/transport/webrtc/session.go`：
  ```go
  type Session struct {
      reliable *datachannel.Transport
      media    transport.MediaChannel
      binding  transport.ChannelBinding
      mux      *streammux.Mux
      // closeOnce, stats, capabilities...
  }

  func NewSession(reliable *datachannel.Transport, media transport.MediaChannel, binding transport.ChannelBinding) (*Session, error)
  ```
- `streammux` 放在 `shared/transport/streammux/`（transport-internal，不依赖 Pion/Cloud/wire/proto）：
  - 自带极简 5 字节 mux 头：`[kind:1B][streamID:4B]`；kind 为 `Open=1`、`Data=2`、`CloseWrite=3`、`Reset=4`、`SessionClose=5`。
  - `OpenStream` 从 `1..math.MaxUint32` 分配 streamID；发送 `Open`，payload 为自包含的 `StreamSpec` 长度前缀编码（version/resourceKind/streamID/opaqueToken/priority/metadata）。
  - `AcceptStream` 从同一条 raw transport 读到 `Open` 后建立 stream，并把解出的 `StreamSpec` 作为 `MessageStream.Spec()`；后续只按 streamID 分发 `Data`。
  - `MessageStream.Send` 的 `frame []byte` 是 100% opaque 载荷；mux 只加 5 字节头，不把 wire/proto/uint16 channel 泄漏给调用方或 contracttest。
  - `CloseWrite` 发送 `CloseWrite`；`Reset` 发送 `Reset`（1 字节稳定 reset code，error 文本仅本地）；`SessionClose` 携带 1 字节 `CloseReason`。
  - `MessageStream.Spec()` 是只读快照，返回 opener 的 `ResourceKind`/`OpaqueToken`/`Priority`/`Metadata`；`AcceptStream` 侧从 Open 帧恢复。
  - `Session.CloseWithReason` 发送 `SessionClose`，关闭所有 stream/media，`Done` 后 `CloseReason()` 返回该 reason。
  - `MediaSession` 直接包装 `media` channel：`SendFrame` 编码固定媒体头（track/frameID/flags/codec/timestamp/length）+ Data；`RecvFrame` 只交付完整帧；不完整帧丢弃。Phase 1 的旧 `access/server` 仍走 raw media 路径，不强制迁移。
- `access/transport/webrtc/answerer.go` 只新增一个构造入口（例如 `NewSessionFromAnswerer` 或在 answerer callback 里可选返回 `*Session`），保持现有 `ServeDataChannel(transport.Transport)` 兼容；Phase 2 再让 server 用 `Session.AcceptStream/AcceptMedia`。
- `access/engine/port/webrtc.go` 在 Phase 1 **不新增 shared/transport import**；`RemoteCertificateFingerprint()` 由 `webrtc.Session` 转成 `ChannelBindingDTLSCertSHA256`。这是为了不破坏 `dependency_guard_test.go`。
- `access/engine/binding/engine.go` 继续使用 `port.WebRTCMessageChannel`；Phase 1 不迁移 native binding，Phase 3 再处理。

### 2.5 memory / unix / datachannel adapter

- `shared/transport/memory/session.go`：
  - `Session` 包装现有 `memory.NewPair`；`OpenStream/AcceptStream` 使用 `streammux`，不嵌入 `Transport`，不暴露 raw Send/Recv。
  - `PeerBinding` 使用固定的 test-only `ChannelBindingLocalUnix` 派生 hash（不用于生产认证）。
- `shared/transport/unix/session.go`：
  - `Session` 包装现有 `unixtransport.Transport`；`PeerBinding` 从 socket path 生成 `ChannelBindingLocalUnix`。
  - `CloseWrite` 对底层 `net.UnixConn` 尽力 half-close；若不支持，发送 stream 级 FIN，不关闭整个 Session。
- `shared/transport/datachannel/session.go`：
  - `Session` 包装现有 `datachannel.Transport` + `MediaChannel`；`PeerBinding` 由调用方注入（DTLS fingerprint 来自 PeerConnection 实际状态）。
  - 可以提供一个显式 `LegacyTransport() *Transport` 只读断言，但仅用于“尚未切到 Session”的旧路径；一旦 Session 启动 streammux 读循环，禁止再次读取 raw transport。同一连接互斥。
- `shared/transport/contracttest` 对四个 adapter 跑同一套用例；media 组只在 `Capabilities.UnreliableMedia=true` 时运行。

### 2.6 Phase 1 精确文件清单

新增（Phase 0 已落盘的 `shared/transport/contract.go` 在 Phase 1 继续完善/接线，不重复创建）：
- `shared/transport/contract_test.go`（接口自测/fake）
- `shared/transport/streammux/frame.go`（5 字节 mux 头 + Open/Data/CloseWrite/Reset/SessionClose 编解码）
- `shared/transport/streammux/mux.go`
- `shared/transport/streammux/mux_test.go`
- `shared/transport/contracttest/{doc.go,suite.go,cases_stream.go,cases_media.go,cases_binding.go,suite_test.go}`（Phase 0 起）
- `shared/transport/memory/session.go`、`session_test.go`
- `shared/transport/unix/session.go`、`session_test.go`
- `shared/transport/datachannel/session.go`、`session_test.go`
- `access/transport/webrtc/session.go`、`session_test.go`
- `shared/remoteauth/channel_binding_transport.go`、`channel_binding_transport_test.go`
- `access/server/session_compat_test.go`
- `access/sessions/control_reason_test.go`

修改：
- `shared/transport/transport.go`（仅加注释/兼容说明；不改现有接口）
- `access/sessions/control.go`（CloseReason alias；方法迁移）
- `access/sessions/registry.go`（ReasonedCloser 兼容）
- `access/server/session.go`（CloseWithReason 类型 alias；行为不变）
- `access/server/server.go`（不改结构；Phase 2 才接 Session）
- `access/transport/webrtc/answerer.go`（新增可选 Session 构造入口，不改现有 handler 路径）
- `access/server/session_compat_test.go`（证明 legacy raw Transport 与新 Session 路径互斥，不混用读循环）
- `access/docs/TRANSPORT_ARCHITECTURE.zh-CN.md`（Phase 0 提交）
- `access/docs/TRANSPORT_PHASE0_1_PLAN.zh-CN.md`（本计划，批准后提交）

明确不改：
- `access/engine/port/webrtc.go`（Phase 1 不加 shared/transport import）
- `access/engine/adapter/webrtc/pion/peer.go`（只由 `access/transport/webrtc/session.go` 调用，不改变 Pion primitive）
- `access/engine/runtime/*`（Phase 1 不引入 adapter）
- `access/desktop/*`（Phase 3 才去 Pion 化）
- 任何 `anytty-cloud` 文件

### 2.7 Phase 1 子 Agent 拆单

#### Phase 1A：contract + streammux + memory/unix

- 全盘交底：§2.1/§2.2/§2.5、dependency guard、Phase 0 contract suite。
- 实现接口、CloseReason alias、`streammux`、memory/unix `Session`，跑 contract suite。
- 验收：
  ```bash
  go test ./shared/transport/... ./access/sessions/...
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  ```

#### Phase 1B：datachannel + WebRTC + media

- 全盘交底：§2.3/§2.4/§2.5、`datachannel.Transport`、`access/transport/webrtc/answerer.go`、Phase 0 media contract。
- 实现 datachannel/WebRTC `Session`、PeerBinding、MediaSession、单 DataChannel + uint16 mux。
- 验收：
  ```bash
  go test ./shared/transport/datachannel ./access/transport/webrtc ./access/desktop
  go test -race ./shared/transport/datachannel ./access/transport/webrtc
  ```

#### Phase 1C：auth/server/session 兼容收口

- 全盘交底：§2.2/§2.3、`shared/remoteauth`、`access/server/session.go`、`access/sessions/control.go`、Phase 0/1 tests。
- 实现 ChannelBinding 转换、sessions alias、ReasonedCloser、server 兼容测试；不改变 A–D 行为。
- 验收：
  ```bash
  go test ./shared/remoteauth ./access/sessions ./access/server ./access/remote
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  go test ./access/remote -run 'TestPublicRemote'
  ```

#### Phase 1 lead 收口

- 全量：
  ```bash
  go test ./shared/transport/... ./shared/remoteauth/... ./access/sessions/... \
    ./access/server/... ./access/transport/webrtc/... ./access/desktop/... \
    ./access/remote/... ./access/engine/...
  go test -race ./shared/transport/... ./shared/transport/streammux/... \
    ./shared/transport/datachannel/... ./access/transport/webrtc/...
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  go test ./access/remote -run 'TestPublicRemote'
  ```
- 提交 Phase 1，报 Agy 复审；通过后才进入 Phase 2。

---

## 3. 防回归与兼容策略

1. **旧接口不作为死代码删除**：`transport.Transport`、`transport.Listener`、`MediaChannel`、`port.WebRTCPeer`、`datachannel.Transport` 在 Phase 1 全部保留。
2. **Session 不嵌入 Transport**：新 Session 只有 `CloseWithReason`/`Done`/`CloseReason`，没有 raw `Send/Recv/Close`；同一连接只能选 legacy raw Transport 或 Session 之一，绝不并行两个读循环。
3. **CloseReason 单一真值**：`sessions.CloseReason` 是 alias；`String`/`Terminal` 只在 `shared/transport` 实现；server 的 proto 映射仍保留。
4. **ChannelBinding 不复制授权**：`remoteauth.ChannelBinding` 仍是 wire/auth 真值；transport binding 只做实际通道证明，转换函数显式失败。
5. **WebRTC 不新增 DataChannel**：复用 `protocol` + `media`；`uint16 channel` 只存在于 WebRTC/datachannel mux。
6. **媒体兼容**：Phase 1 只新增 `MediaSession`；旧 `MediaChannel` raw 路径继续工作。完整帧/目标延迟/队列策略在 Phase 3 才切换。
7. **不破坏 dependency guard**：`port` 不 import `shared/transport`；`runtime` 不 import adapters；contracttest 不 import Pion/Cloud/CLI。
8. **私有仓边界**：Phase 1 不改公开包路径；完成后 private `go test ./...` 仍需可编译（本次已无 overlay）。

---

## 4. Agy 已裁决（v0.2）

以下为 Agy 已裁决并写入 v0.2 的结论，不再作为开放问题：

1. `Session` **不嵌入** `Transport`；legacy raw Transport 与新 Session 路径互斥，避免双读者；QUIC 不需要假的 `Send/Recv`。
2. `MessageStream` 载荷 **100% opaque**；`streammux` 自带 5 字节 `[kind][streamID]` 头，支持 Open/Data/CloseWrite/Reset/SessionClose，不 import `proto/access/wire`，不修改 wire proto。
3. `streammux` 放 `shared/transport/streammux`，零业务/Pion/Cloud/wire 依赖。
4. `PeerBinding` 用 neutral `transport.ChannelBinding` + `shared/remoteauth` 转换，拒绝空 kind/全零 hash。
5. Phase 1 WebRTC media 只做新 `MediaSession` + 旧 raw 兼容，不迁移 `access/server` media 路径（Phase 3 迁移）。
6. `access/engine/port` Phase 1 保持 Pion primitive、不 import `shared/transport`，守住 dependency guard。
7. `TRANSPORT_ARCHITECTURE.zh-CN.md` 与 v0.2 计划随 Phase 0 一起提交。
8. `MessageStream.Spec()` 与 `Session.CloseReason()` 已补入接口；`CloseReasonUnspecified` 为零值。

---

## 5. 执行顺序与门槛

```text
Agy 批准本计划
  -> Phase 0A (contract.go + contracttest reference fake)
  -> Phase 0B (datachannel/WebRTC/H264/H265 baseline)
  -> Phase 0 lead 收口 / 提交 / Agy 复审
  -> Phase 1A (contract + streammux + memory/unix)
  -> Phase 1B (datachannel + WebRTC + media)
  -> Phase 1C (auth/server/session compatibility)
  -> Phase 1 lead 收口 / 提交 / Agy 复审
  -> Phase 2 (server AcceptStream/AcceptMedia + opaqueToken first-frame)
```

任何 Phase 未获 Agy 复审通过，不进入下一 Phase；任何子 Agent 不得修改本计划 §2.6 之外的目录，不得触碰 windows-v3 的 237 项 WIP。

---

## 6. Phase 1 implementation notes (for final review)

Phase 1 implementation keeps the approved contract but documents these concrete choices:

- `streammux` partitions the 32-bit stream ID space by the top bit: dialer/offerer uses `IDSpaceLow` (`0x00000001..0x7fffffff`), answerer/server uses `IDSpaceHigh` (`0x80000000..0xffffffff`). This avoids both peers allocating ID 1 for concurrent server-initiated opens. Wrong-space Open is a protocol error. Phase 2 must preserve the role choice.
- The Phase 1 WebRTC media message uses a 34-byte fixed header (`ATMF` magic, version, type, track, keyframe flag, app flags, frame ID, timestamp, codec length, payload length) and one complete frame per media message. Fragmentation/reassembly and target-delay queue policy remain Phase 3 work.
- `shared/transport` adds `ErrMediaUnsupported` for reliable-only adapters; `datachannel` adds `ErrMalformedMediaFrame` and `ErrMediaQueueFull`.
- `access/transport/webrtc` adds `ChannelBindingFromDTLSFingerprint` for mapping the actual DTLS fingerprint to the neutral binding; `shared/remoteauth` remains the auth/wire conversion owner.
- Phase 1 still serves only the legacy raw `Transport` in `access/server`; `Session.AcceptStream/AcceptMedia` wiring is Phase 2.
