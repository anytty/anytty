# Transport Refactor — Phase 3 精炼计划：Desktop Media 去 Pion/SDP、完整帧与目标延迟队列

状态：Proposed for Agy review  
版本：0.1  
日期：2026-12-07  
基线：`feature/transport-architecture`，Phase 2 commit `2993e0ef`  
上游设计：`access/docs/TRANSPORT_ARCHITECTURE.zh-CN.md` v1.0

> 本文件只描述 Phase 3 计划，不包含实现。Phase 3 经 Agy 复审通过后开始；完成后先复审、再提交。
> Phase 3 不混入 windows-v3 的 PyroWave/Flutter/Android 未提交 WIP；基线只使用干净 main 的 H.264/H.265 + WebRTC。

---

## 1. 目标

1. `access/desktop` 与 `access/server/desktop.go` 不再直接依赖 Pion/SDP；业务层只看到 capture/encode、`MediaFrame`、`MediaSession`。
2. 新增完整帧 `MediaFrame` 生产/消费链路：H.264/H.265 Annex-B access unit；ATMF v2 支持跨 MTU/单消息分片与重组。
3. 媒体队列从固定字节阈值改为“目标延迟 + 帧龄 + 关键帧恢复”，慢链路不产生多秒 bufferbloat。
4. `enginehost/desktop` 与 `access/engine/binding` 不再把 `port.WebRTCMessageChannel` 作为媒体接口；Pion 适配器下沉到 `access/transport/webrtc`。
5. 保持 Phase A–D、dependency guard、TestPublicRemote、anytty-cloud 依赖包零回归。

Phase 3 **不**：
- 不实现 QUIC/WebSocket/SSH 媒体（Phase 4/5）。
- 不改 Flutter/Android UI；客户端 SDP 迁移在 Phase 4 清理时统一处理。
- 不引入 PyroWave 未提交实现；ATMF/codec 设计预留 codec 字符串，但 Phase 3 只验收 H.264/H.265。
- 不删除 legacy raw `ServeTransport`（Phase 4 切完所有端后统一清理）。

---

## 2. Pion/SDP 泄漏清零清单

### 2.1 必须从 `access/desktop` 移出的 Pion/SDP 代码

| 文件 | 现状 | Phase 3 处理 |
|---|---|---|
| `access/desktop/session.go` | Pion PeerConnection、video/audio track、input DataChannel、SDP Offer/SetAnswer | 移到 `access/transport/webrtc/desktop_peer.go` 作为 WebRTC adapter；`access/desktop` 只保留 capture/encode 接口 |
| `access/desktop/client.go` | Pion client、RTP receiver、SDP | 移到 `access/transport/webrtc/desktop_client.go`；只暴露 `MediaSession`/`MediaFrame` |
| `access/desktop/receiver.go` | RTP/SDP receiver | 移到 WebRTC adapter；桌面核心改收完整 `MediaFrame` |
| `access/desktop/audio.go`、`audio_client.go` | Pion audio track/RTP | 移到 WebRTC adapter；桌面核心只处理 `MediaTrackAudio` 帧 |
| `access/desktop/codec.go` | Pion MIME (`VideoCodecMime`) | 改为纯 codec metadata（`CodecInfo{Name, Mime?}`，MIME 仅 adapter 使用） |
| `access/desktop/endpoint.go` | `EndpointOffer.SDP`、`EndpointSession.SetAnswer` | 删除 SDP/SetAnswer；新增 `MediaSink`/`MediaSource` 中性接口 |
| `access/desktop/endpointhost/host.go` | 同时 capture/encode + Pion peer/SDP | 拆成 capture/encode host + `MediaSink`；Pion 代码移到 `access/transport/webrtc` |
| `access/server/desktop.go` | `SetAnswer`、`offer.SDP`、`MediaChannel()` | 改走 `transport.MediaSession`；旧 SDP 字段只在 legacy raw 路径保留到 Phase 4 |
| `access/engine/binding/enginehost/desktop.go` | `port.WebRTCMessageChannel`、Pion media | 改为中性 `desktop.MediaSink`/`MediaSession`；Pion 适配器留在 transport/webrtc |
| `access/engine/binding/engine.go` | `port.WebRTCMessageChannel` 传入 desktop | 删除该媒体参数；由 transport adapter 提供 MediaSession |

### 2.2 保留但下沉的边界

- `access/engine/port/webrtc.go` 继续保留 Pion primitive，**不** import `shared/transport`；Phase 3 只把 `port.WebRTCMessageChannel` 从 desktop/enginehost 业务接口中移除。
- `access/transport/webrtc` 可继续 import Pion；它是唯一允许持有 SDP/ICE/DataChannel 的 adapter 层。
- `access/desktop/endpointhost` 的 capture/encode 可以继续使用 `media.Sample` 仅作为**内部临时类型**，但不得跨包暴露；对外只输出 `transport.MediaFrame` 兼容字段。

### 2.3 新增 import guard

- 新增 `access/desktop/import_guard_test.go`：禁止 `access/desktop`（非 `_test.go`）import `github.com/pion/webrtc`、`github.com/pion/rtp`、`pion/webrtc/pkg/media` 或 `access/transport/webrtc`。
- 保留 `access/engine/dependency_guard_test.go` 既有规则；`access/engine/port` 仍不得 import `shared/transport`。
- `access/server/desktop.go` 不得再出现 `SetAnswer`/`MediaChannel` 业务调用；允许 legacy raw adapter 在独立文件里保留到 Phase 4。

---

## 3. MediaSession 接线

### 3.1 中性接口（`access/desktop`）

```go
// Capture/encode side: one session per desktop resource.
type MediaSink interface {
    SendFrame(ctx context.Context, frame transport.MediaFrame) error
    RequestKeyframe()
    SetBitrate(bps int64)
    OnTargetBitrate(func(bps int64))
    OnBackpressure(func(congested bool))
    Done() <-chan struct{}
}

// Capture/encode request/result no longer contains SDP.
type OpenRequest struct {
    ViewOnly bool
    Width, Height, FPS, BitrateKbps int
    Codecs []string
    DisplayID uint32
}

type OpenResult struct {
    Width, Height int
    ViewOnly bool
    Codec string
    Displays []DisplayInfo
    SelectedDisplayID uint32
}

type Endpoint interface {
    Open(ctx context.Context, request OpenRequest, sink MediaSink) (*Session, OpenResult, error)
}
```

- `Session`（capture/encode）持有 `MediaSink`，只发 `transport.MediaFrame`；不持有 Pion/SDP。
- `access/server/desktop.go` 从 `transport.Session.OpenMedia/AcceptMedia` 取得 `MediaSession`，再包装成 `MediaSink` 交给 endpoint。
- 旧 raw `ServeTransport` 路径如需保留 SDP，放在 `access/server/desktop_legacy.go`，Phase 4 删除；新 Session 路径不经过 SDP。
- `DesktopSessionOpenResult.Offer` 在 Session 模式为空；`Answer` 命令只对 legacy raw 路径有效。客户端在 Phase 4 统一切到 MediaSession。

### 3.2 WebRTC adapter

- `access/transport/webrtc/desktop_peer.go`：
  - 保留 Pion PeerConnection、track、input DataChannel、Offer/SetAnswer。
  - 在 peer ready 后把 video/audio 输出映射为 `transport.MediaFrame`/`MediaSession`。
  - `MediaSession` 的 `SendFrame` 将完整帧写入 media channel；`RecvFrame` 接收完整帧。
- `access/transport/webrtc/desktop_client.go`：
  - 保留 client Pion/RTP receiver；`OnVideo` 改为 `MediaFrame` sink；不再把 `media.Sample` 暴露给 desktop。
- `access/server/desktop.go` 仅在 legacy raw 分支调用 `webrtc` SDP adapter；Session 分支调用 `MediaSession`。

### 3.3 enginehost/desktop

- `access/engine/binding/enginehost/desktop.go` 删除 `media port.WebRTCMessageChannel`、`pion`、`media.Sample` 直接依赖；改为：
  ```go
  type desktopMediaSink interface {
      SendFrame(context.Context, transport.MediaFrame) error
      RequestKeyframe()
      OnTargetBitrate(func(int64))
  }
  ```
- `access/engine/binding/engine.go` 不再从 session 取 `MediaChannel()`；`StartDesktopStream` 通过 `transport.Session.OpenMedia/AcceptMedia` 或注入的 `MediaSink` 连接。
- `access/engine/port` 不新增 `shared/transport` 依赖；WebRTC adapter 负责把 `port.WebRTCPeer`/媒体通道转成 `MediaSession`。

---

## 4. ATMF v2、分片与目标延迟队列

### 4.1 ATMF v2 头

Phase 1 的 34 字节 ATMF v1 支持“一帧一消息”。Phase 3 升级为 v2（保留 v1 解码用于 Phase 1 测试/旧 adapter）：

```text
magic "ATMF" | version=2 | type | track | keyframe | flags
frameID u64 | epoch u32 | timestamp i64
frameLen u32 | fragIndex u32 | fragOffset u32 | fragCount u16
codecLen u16 | payload...
```

- `fragOffset` 必填；不能只依赖 `fragIndex`（PMTU 变化）。
- `fragCount` u16，支持大 IDR；同一 `epoch` 内重组，切 epoch 丢弃旧帧。
- 不完整帧直接丢弃，不交给编码器/解码器。
- 对 H.264/H.265，`IsKeyframe` 由现有 Annex-B 检测或编码器元数据提供；PyroWave 预留但 Phase 3 不验收。

### 4.2 目标延迟/帧龄队列

- `MediaSession` 每帧带 `FrameID`/`Timestamp`；发送队列维护：
  - `targetLatency`（默认 100–150ms，可配置）；
  - `maxQueueFrames`/`maxQueueBytes`；
  - 帧龄 = now - timestamp；超龄 P 帧丢弃，关键帧优先保留；
  - 连续丢帧后请求 keyframe；
  - 慢链路降低编码 bitrate（`OnTargetBitrate`）而不是无限堆积。
- 统计：`FramesDropped`、`KeyframesSent/Recv`、`QueueBytes`、`TargetBitrateBPS`、`LastFrameID`。
- 现有 `access/server/desktop.go` 的固定 `mediaPFrameMaxBuffered`/`mediaKeyframeMaxBuffered` 改为 adapter 队列策略；Phase 3 仅在 Session 路径启用，legacy raw 保持原阈值到 Phase 4。
- 音频独立 `MediaTrackAudio`，不与视频共享丢弃策略；H.264/H.265 视频优先完整帧。

### 4.3 测试

- ATMF v2 编码/解码、分片/乱序/重复/缺片、epoch 切换、超限。
- 目标延迟队列：高延迟下丢弃 P 帧、保留 keyframe、请求 keyframe、bitrate 回调、queue drain。
- H.264/H.265 Annex-B 完整帧跨分片；不引入 PyroWave WIP。
- 真机/loopback 延迟基准只做可选记录，不作为 Phase 3 阻塞门槛（QUIC benchmark 在 Phase 5）。

---

## 5. 精确文件清单

新增：
- `access/docs/TRANSPORT_PHASE3_PLAN.zh-CN.md`（本文件）
- `access/desktop/media_sink.go`（中性 MediaSink/OpenRequest/OpenResult）
- `access/desktop/import_guard_test.go`
- `access/transport/webrtc/desktop_peer.go`
- `access/transport/webrtc/desktop_client.go`
- `access/transport/webrtc/desktop_media_test.go`
- `shared/transport/datachannel/media_v2.go`（ATMF v2 编解码/分片）
- `shared/transport/datachannel/media_queue.go`（目标延迟队列）
- `shared/transport/datachannel/media_v2_test.go`
- `access/server/desktop_session_test.go`
- `access/server/desktop_dependency_test.go`

修改：
- `access/desktop/{endpoint,session,client,receiver,audio,audio_client,codec}.go`
- `access/desktop/endpointhost/{host,host_test}.go`（capture/encode 去 Pion；测试改中性 sink）
- `access/desktop/{pattern,policy}.go`（codec metadata/帧边界；不引入 PyroWave）
- `access/server/desktop.go`（Session 用 MediaSession；legacy raw 分支隔离到 `desktop_legacy.go`）
- `access/engine/binding/enginehost/desktop.go`
- `access/engine/binding/engine.go`
- `shared/transport/datachannel/{media,session}.go`（ATMF v2/MediaSession 接线）
- `access/transport/webrtc/{answerer,session}.go`（仅在 adapter 侧保留 SDP/media）
- `access/engine/dependency_guard_test.go`（如新增 guard 规则）
- `access/docs/TRANSPORT_PHASE3_PLAN.zh-CN.md`（完成记录）

明确不改：
- `clients/flutter/*`、`clients/ui/*`（Phase 4 清理）
- `access/transport/securetransport/ticket/protocol/client`（anytty-cloud 依赖）
- `proto/cloud/v1`、`anytty-cloud`
- windows-v3 的 PyroWave/Android/Flutter WIP

---

## 6. 子 Agent 拆单

### Phase 3A：中性 desktop 接口 + capture/encode 去 Pion

- 全盘交底：§2/§3.1、`access/desktop`、`endpointhost`、`access/server/desktop.go`。
- 先建 `MediaSink`/`OpenRequest`/`OpenResult`，把 capture/encode 输出改为 `transport.MediaFrame`；Pion 代码暂留 adapter 文件但不再被 desktop 引用。
- 验收：
  ```bash
  go test ./access/desktop/... ./access/server
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  ```

### Phase 3B：WebRTC adapter + MediaSession + server 接线

- 全盘交底：§3.2/§3.3、`access/transport/webrtc`、`access/server/desktop.go`、`enginehost`。
- 把 Pion/SDP 移到 adapter；Session 模式通过 MediaSession；legacy raw 分支保留到 Phase 4。
- 验收：
  ```bash
  go test ./access/transport/webrtc/... ./access/server/... ./access/engine/binding/...
  go test -race ./access/transport/webrtc ./access/server ./access/engine/binding/...
  ```

### Phase 3C：ATMF v2/分片/目标延迟队列 + 全量回归

- 全盘交底：§4、`shared/transport/datachannel`、`access/server/desktop.go`、`access/desktop`。
- 实现 v2、分片重组、目标延迟队列、统计；H.264/H.265 测试。
- 验收：
  ```bash
  go test ./shared/transport/datachannel/... ./access/desktop/... ./access/server/...
  go test -race -count=1 -p 1 ./shared/transport/datachannel ./access/server ./access/desktop
  ANYTTY_ALLOW_NESTED=1 TMPDIR=/tmp/a go test -count=1 -p 1 ./...
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  go test ./access/remote -run 'TestPublicRemote'
  ```

---

## 7. 验收矩阵

| 场景 | 验收 |
|---|---|
| `access/desktop` import guard | 不 import Pion/rtp/media/webrtc adapter |
| capture/encode | H.264/H.265 完整帧；不暴露 `media.Sample`/SDP |
| WebRTC adapter | SDP/ICE/DataChannel 只在 `access/transport/webrtc` |
| Session desktop | `MediaSession` 完整帧、keyframe/backpressure/stats |
| legacy raw desktop | 现有 `access/server` desktop e2e 保持绿（直到 Phase 4 删除） |
| ATMF v2 | 分片/乱序/缺片/epoch；不完整帧丢弃 |
| 目标延迟队列 | 超龄 P 帧丢弃、keyframe 保留、bitrate 回调、无 bufferbloat |
| A–D | terminal/files/browser/assist/account/revoke/TUI 全部回归 |
| 依赖 | dependency guard、TestPublicRemote、anytty-cloud 依赖包不变 |

---

## 8. 与 Phase 4 的边界

- Phase 3 只让 desktop 媒体走 `MediaSession`；不切换所有客户端/生产 Serve，不删除 legacy raw。
- Phase 4 把 access/remote、localweb、CLI/TUI/Flutter 全切 Session，然后统一删除 `ServeTransport`、`legacyCarrier`、旧 raw desktop SDP 分支；Phase 3 不为旧客户端写长期兼容胶水。
- Phase 3 不引入 PyroWave WIP；PyroWave/媒体增强留独立后续工作。

---

## 9. 待 Agy 决策

1. ATMF v2 是否保留 v1 解码（本计划推荐保留到 Phase 4 清理；新 Session 只用 v2）。
2. Session 模式 `DesktopSessionOpenResult.Offer` 置空（推荐），legacy raw 分支暂时保留 SDP 字段。
3. 目标延迟默认值 100–150ms（推荐 120ms，可配置）及丢帧策略（P 帧先丢、keyframe 保留）。
4. `access/engine/binding/enginehost` 是否允许短暂保留 Pion 类型直到 Phase 3B 完成（推荐：仅中间过渡，最终 import guard 必须清零）。
5. `access/desktop/import_guard_test.go` 与现有 dependency guard 同时保留（推荐）。

---

## 10. Phase 3 implementation notes (for final review)

- `access/desktop` production tree (including `endpointhost`) now has zero `pion/*` and zero `access/transport/webrtc` imports; `TestDesktopImportGuard` recursively enforces this. WebRTC/SDP/RTP code moved to `access/transport/webrtc/desktop_*` adapters.
- Desktop capture/encode consumes `desktop.MediaSink` and emits complete `shared/transport.MediaFrame` values. `access/server/desktop.go` uses the Session `MediaSession` for video/audio/cursor and keeps the legacy raw media-channel path isolated until Phase 4.
- `access/server/session_mode.go` now accepts desktop resource tokens and attaches `transport.MediaSession` in a tracked goroutine; media failure retires only that desktop binding. Desktop resources remain legal in view-only mode, and runtime `SetViewOnly` updates capture without closing media.
- ATMF v2 uses a 48-byte header with epoch, frame length, fragment index/offset/count and repeated codec metadata. v1 decoding is retained; new Session sends v2 fragments. Reassembly is bounded to 8 in-flight frames / 8 MiB per track with out-of-window/epoch eviction, overlap/duplicate/offset validation, and incomplete frames always dropped.
- The target-latency queue defaults to 120 ms and is configurable through the concrete `MediaSession.SetTargetLatency`; age is measured from local enqueue time. Stale P/cursor frames are dropped first, keyframes are retained, audio is age-exempt, and repeated video drops trigger coalesced keyframe requests. Bitrate feedback stays on `SetBitrate`/`OnTargetBitrate`.
- `enginehost/desktop` no longer imports Pion or `media.Sample`; raw `StartDesktopMediaStream` remains a documented legacy path for Phase 4 removal. ABI guard and `cabi/androidlib` remain green.
