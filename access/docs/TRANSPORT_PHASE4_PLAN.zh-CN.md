# Transport Refactor — Phase 4 精炼计划：全端切 Session 与终局单轨清理

状态：Proposed for Agy review  
版本：0.1  
日期：2026-12-08  
基线：`feature/transport-architecture`，Phase 3 commit `58e42fa8`  
上游设计：`access/docs/TRANSPORT_ARCHITECTURE.zh-CN.md` v1.0

> 本文件只描述 Phase 4 计划。Phase 4 经 Agy 复审通过后按 4A -> 4B -> 4C 派子 Agent；每步全量跑绿后先复审，再做下一步。
> 不混入 `worktrees/windows-v3` 的 PyroWave/Android/Flutter 未提交 WIP；Phase 4 只迁移当前干净 main 的 H.264/H.265 与现有产品路径。

---

## 1. 目标与不可破坏项

### 1.1 目标

1. 每个真正的传输路径都暴露同一个 `transport.Session`：本地 Unix、WebRTC（Direct/Cloud/SSH 转发）、TCP、WebSocket、SSH。
2. 所有 access 生产入口统一走 `Server.ServeSession`；所有客户端统一走 Session 上的 control/resource 流与可用的 `MediaSession`。
3. Route Selector 继续使用现有 `access/engine/endpoint` + `access/engine/runtime` 的 planner/owner，不新建第二套选路；补齐 Session 能力和 Local-First 降级。
4. 全端跑绿后执行用户拍板的终局清理：删除 `ServeTransport`、`legacyCarrier`、旧 raw 单连接分支、desktop legacy SDP 分支、ATMF v1、`StartDesktopMediaStream` 等过渡胶水。
5. 保持公开/私有边界：`anytty-cloud` 依赖的公开包和 `proto/cloud/v1` 不破坏；Phase 4 完成后私有仓四门总验收仍全绿。

### 1.2 必须保持

- Phase A–D 行为：2×2 auth、`view_only`、`CloseWithReason`、assist、`AccountOpen`、D4 revoke/quota、D3 TUI list。
- `dependency_guard_test.go`、`TestPublicRemote`、`TestDesktopImportGuard`、ABI guard 继续绿。
- `CloseWrite`/`Reset` 语义：control 不受资源流错误影响；慢流隔离；browser HTTP/CONNECT 半关闭。
- Desktop 只有 WebRTC 路径可携带 `MediaSession`；TCP/SSH/WebSocket 明确 `UnreliableMedia=false`。

### 1.3 明确不做

- 不实现 QUIC/WebTransport（Phase 5 可选）。
- 不在 Phase 4 改 Cloud/Edge 协议或 `proto/cloud/v1`。
- 不把 Flutter/Android 的 PyroWave WIP 拉进来；Flutter 只做必要的公开 binding 适配。
- 不保留旧 raw 客户端长期双栈；4A/4B 只保证开发期可逐端切换，4C 直接删除旧路径。

---

## 2. 当前基线映射

| 路径 | 当前入口 | Phase 4 目标 |
|---|---|---|
| 本地 Unix | `access/server.Serve` -> raw `unix.Listener` -> `ServeTransport` | `unix.SessionListener` -> `ServeSession` |
| 本地 Web | `access/localweb` -> `memory.NewPair` -> `ServeTransport` | `memory.NewSessionPair` -> `ServeSession` |
| Direct WebRTC | `access/engine/adapter/direct` -> raw `datachannel.Transport` -> `internalprotocol.Client` | `webrtc.Session` -> control/resource streams + `MediaSession` |
| Cloud WebRTC | `access/engine/adapter/cloud` -> raw datachannel | 同上 |
| SSH route | `access/engine/adapter/ssh` 目前转发 WebRTC signaling | 保留 WebRTC 媒体；新增 SSH/TCP Session adapter 作为可靠 fallback |
| WebSocket bridge | `access/engine/binding/loopback` binding protocol | bridge 的 Go 侧接 Session；浏览器 JS 协议不重写 |
| 客户端协议 | `internal/protocol.Client` 直接读 raw `transport.Transport` | 新增 Session carrier；CLI/TUI/enginehost 全切 |

---

## 3. Phase 4A：WebSocket/TCP/SSH 一等公民 Adapter + Route Selector

### 3.1 TCP Session adapter

新增 `shared/transport/tcp/`：

- `listener.go`：`net.Listener` -> `transport.SessionListener`，`AcceptSession` 包一层 streammux。
- `session.go`：`net.Conn` -> `transport.Session`。
- `binding.go`：TLS 连接使用 `ChannelBindingTLSExporter`（`tls.ConnectionState.ExportKeyingMaterial`）；非 TLS 测试连接必须显式注入测试 binding，生产禁止空/零 binding。
- 能力：`ReliableStreams=true`、`HalfClose=true`、`UnreliableMedia=false`、`WebTransport=false`、`MaxMediaFrameBytes=0`。
- `OpenMedia/AcceptMedia` 返回 `transport.ErrMediaUnsupported`。
- Frame 上限由 `wire.MaxEncodedFrameSize - streammux.HeaderSize` 约束；发送/接收边界与 unix 一致。

### 3.2 SSH Session adapter

新增 `shared/transport/ssh/`（只放 SSH channel 原语，不 import `access/*`）：

- `session.go`：在已建立的 SSH client 上打开一个 `direct-tcpip` 或 `session` channel，当作可靠有序字节流，包 streammux。
- `listener.go`：SSH server 侧接受一个专用 channel，返回 `SessionListener`。
- `binding.go`：`ChannelBindingSSHHostKey`，hash 来自已验证的 SSH host key；必须与 remoteauth 的 SSH binding 转换对齐。
- `CloseWrite` 映射 `ssh.Channel.CloseWrite`；`Reset` 关闭 channel，不伪装 EOF。
- 能力与 TCP 相同；`UnreliableMedia=false`，不允许 desktop `MediaSession`。

### 3.3 WebSocket adapter

新增 `shared/transport/websocket/`：

- `session.go`：一条 WebSocket binary message = 一个 streammux frame；client/server 两端都实现 `transport.Session`。
- `listener.go`：HTTP upgrade 后接受 Session；沿用现有 `access/localweb` 的 origin/token/host 校验，不新建无鉴权监听。
- TLS 连接使用 `ChannelBindingTLSExporter`；本地 loopback bridge 的浏览器 token 仍由 `access/localweb`/`loopback` 负责，不把 token 伪装成密码学 binding。
- 能力：可靠流、半关闭、无 media；不支持 WebTransport 时明确 `WebTransport=false`。

### 3.4 Unix Session listener

- `shared/transport/unix/listener.go` 增加 `NewSessionListener` / `AcceptSession`，复用现有 socket 权限与路径别名。
- `unix.Session` 保持当前 `ChannelBindingLocalUnix` 派生逻辑。

### 3.5 Route Selector / Local-First 降级

现有 `access/engine/endpoint/planner.go`、`policy.go`、`reachability.go` 和 `access/engine/runtime` 已经是唯一选路 owner；本阶段只扩展，不复制：

1. `clientruntime.ReadyPeerSession` 增加只读 `Session() transport.Session` 或 `SessionCarrier` 证据；Adapter 完成 auth/Hello 后发布。
2. `AttemptRequest`/`RoutePlanEnvironment` 增加 `SessionCapabilities` 投影（只含能力，不含 transport 实例）。
3. 选择顺序保持 Local-First：
   - LocalUnix 可用 -> 优先；
   - Local 不可达 -> Direct（WebRTC/ICE-TCP）-> SSH/TCP；
   - 只有已启用 Cloud 且本地/Direct/SSH 都不可用时才 Cloud；
   - 用户 `RouteOverride` 仍禁止静默 fallback。
4. fallback 只发生在建连/认证前；一旦进入授权/协议阶段失败，关闭当前 attempt，由 planner 的新 generation 重试，不在同一 Session 内偷换 transport。
5. desktop 媒体要求 `Capabilities.UnreliableMedia=true`；TCP/SSH/WebSocket 明确不能承载 desktop `MediaSession`，selector 对 desktop intent 跳过这些 route，而不是降级成可靠流视频。
6. 增加 hysteresis/cooldown：避免 Local/Direct 抖动导致 route 震荡；沿用现有 planner 的 generation fence。

### 3.6 4A 测试

- `shared/transport/contracttest` 全覆盖 memory/unix/tcp/websocket/ssh/datachannel；WebRTC 保留真实 Pion loopback。
- TCP/SSH/WebSocket：无 media、half-close、reset、慢流、binding 失败、TLS exporter/SSH host key 校验。
- Route Selector：LocalFirst 顺序、Direct fallback、SSH fallback、Cloud gating、override 不 fallback、desktop 跳过无 media route、generation 不串线。
- 验收：
  ```bash
  go test ./shared/transport/... ./access/engine/endpoint/... ./access/engine/runtime/...
  go test -race -count=1 -p 1 ./shared/transport/... ./access/engine/endpoint ./access/engine/runtime
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  go test ./access/remote -run 'TestPublicRemote'
  ```

---

## 4. Phase 4B：全端切 `ServeSession` + Session + MediaSession

### 4.1 服务端入口

- `access/server/server.go`：
  - `Serve` 改为 `unix.NewSessionListener` -> `AcceptSession` -> `ServeSession`。
  - `ServeTransport` 仅保留到 4C 删除；4B 内不再新增调用方。
- `access/server/session_mode.go`：
  - 增加 `ServeSessionWithControl(ctx, session, control)`（或 option），供已完成 remoteauth 的远端路径复用同一条 control stream，避免二次 `AcceptStream`。
  - 保持 fail-closed：远端 binding 无 `RemoteSessionInfo` 继续 `HostDenied`。

### 4.2 远端授权与 control 流

`shared/remoteauth` 当前 handshake 以 `transport.Transport` 为输入；4B 增加流式 carrier：

- 新增 `shared/remoteauth/stream_carrier.go`：`HandshakeStream`（`Send([]byte)`/`Recv()`）适配 control `MessageStream` 的完整 payload。
- `access/remote/session.go`：
  - 新增 `ServeSession(ctx, session, binding) error`：先 `AcceptStream` 拿 control，完成 handshake，再把同一 control + session 交给 `ServeSessionWithControl`。
  - `ServeDataChannel`/`ServeBoundTransport` 在 4B 期间只作为测试兼容入口，4C 删除。
- `access/remote` 的 PairingAcceptor 同样使用 Stream handshake；pairing 成功后关闭 control/session，不进入 core。

### 4.3 WebRTC 服务端

- `access/transport/webrtc/answerer.go`：
  - 新增可选 `SessionHandler`：在 reliable protocol DataChannel 与 media DataChannel 都 ready 后，构造 `webrtc.Session` 并调用 `ServeSession`。
  - 保留 `DataChannelSessionHandler` 到 4C；通过配置选择新 handler，避免同一个连接同时启动 raw 与 Session reader。
  - media ready 等待有 bound；未 ready 时 desktop intent fail，不把可靠流当视频。
- `access/transport/webrtc/direct_server.go` 的 accept 入口同步切换。

### 4.4 客户端协议层

`internal/protocol.Client` 当前以 raw `transport.Transport` 为核心；4B 新增单轨 Session client：

- 新增 `internal/protocol/session_client.go`：
  - 在 control `MessageStream` 上承载完整 wire 帧；
  - `Hello`、request/response、event、`TypeSessionClose` 与现有行为一致；
  - resource stream 通过 `Session.OpenStream(StreamSpec{OpaqueToken:...})` 打开，`CloseWrite`/`Reset` 映射现有 resource 语义；
  - 保留现有 `Client` 的公开方法签名，CLI/TUI/enginehost 不感知 transport。
- 4B 期间保留 raw `Client` 构造器到 4C；新增构造器只接受 `transport.Session`。
- `access/engine/adapter/protocol` 的 `ApplicationClient` 增加 Session-backed constructor；`ReadyPeerSession` 暴露同一 Session 和可选 MediaSession。

### 4.5 具体端切换

| 端 | 精确文件 | 切换 |
|---|---|---|
| 本地 access server | `access/server/server.go` | `ServeSession` |
| 本地 Web core | `access/localweb/host.go` | `memory.NewSessionPair`，`Core.ServeSession` |
| 本地 route | `access/engine/adapter/local/dial.go` | `unix.NewSession`，去掉 raw `internalprotocol.NewClient` |
| Direct | `access/engine/adapter/direct/{dial.go,session.go}` | `datachannel` -> `webrtc.Session`，control + MediaSession |
| Cloud | `access/engine/adapter/cloud/{dial.go,session.go}` | 同上；保持 Cloud 依赖包不变 |
| SSH route | `access/engine/adapter/ssh/dial.go` | WebRTC 路径继续；可靠 fallback 用 `shared/transport/ssh.Session` |
| CLI | `clients/cli/...` | Session-backed protocol client |
| TUI | `clients/tui/endpoint/*`、`clients/tui/runtime/*` | Session-backed client/attachment |
| enginehost | `access/engine/binding/enginehost/{host.go,desktop.go}`、`access/engine/binding/engine.go` | Session/MediaSession；删除 `StartDesktopMediaStream` 调用 |
| local web bridge | `access/localweb/{server.go,host.go}` | bridge 内部用 Session；浏览器 JS 协议保持不变 |
| Flutter | `clients/flutter/lib/src/native/anytty_client_engine.dart`、`clients/flutter/lib/src/features/desktop/data/endpoint_desktop_signaling.dart` | 仅当 Go binding 公开 API 变化时改；不改 UI/PyroWave/Android WIP |

- Desktop Session：client 通过 `Session.OpenMedia` 获取 MediaSession；server 已通过 `AcceptMedia` 接线。Offer/Answer 字段仅 raw 路径使用，4C 删除。
- TCP/SSH/WebSocket route：只允许 terminal/files/browser/control；desktop 在 selector 层拒绝或回退到 WebRTC。

### 4.6 4B 测试

- `access/server`：本地 Unix Session e2e、remoteauth over control、pairing、revoke、view-only、assist、AccountOpen。
- `access/remote`：Direct/Cloud/SSH 的 auth + Hello + terminal/files/browser + desktop media（仅 WebRTC）。
- `access/localweb`：WebSocket bridge 端到端、Session core、origin/token/半关闭。
- CLI/TUI/enginehost：连接、attach、resource stream、disconnect、reconnect、ABI。
- Flutter：只跑现有 native binding tests；不引入 WIP。
- 验收：
  ```bash
  ANYTTY_ALLOW_NESTED=1 TMPDIR=/tmp/a go test -count=1 -p 1 ./...
  go test -race -count=1 -p 1 ./access/server ./access/remote ./access/localweb ./access/engine/binding/... ./clients/tui/...
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  go test ./access/remote -run 'TestPublicRemote'
  ```

---

## 5. Phase 4C：终局清理（单轨）

在 4A/4B 全绿、所有仓内端已切 Session 后执行；不为未发布旧客户端保留兼容。

### 5.1 删除清单

- `access/server`：
  - `Server.ServeTransport`、`newSession` raw 构造、`session.run`、`legacyCarrier`、`session.conn` raw 字段、`mediaChannel()`。
  - `session_compat_test.go` 的 raw 兼容用例改为 Session 等价用例。
- `access/remote`：`ServeDataChannel`/`ServeBoundTransport` 的 raw 入口（保留远程 auth 的 Stream 实现）。
- `access/transport/webrtc`：`DataChannelSessionHandler` raw 接口、desktop legacy SDP 分支（`SetAnswerSDP` 仅保留 adapter 内部 peer 必需部分）。
- `access/desktop`：任何 raw/legacy 字段；Phase 3 已零 Pion，确保不回流。
- `access/engine/adapter/*`：raw `internalprotocol.Client` 构造与 `StartDesktopMediaStream`。
- `internal/protocol`：raw `transport.Transport` 字段/构造器；只保留 Session-backed client。
- `shared/transport/datachannel`：ATMF v1 解码、v1 control 解码、`encodeMediaFrame` v1；只保留 v2。
- 删除 `access/docs` 中已完成阶段的过渡说明，保留最终架构文档。
- `access/localweb` 的 raw `memory.NewPair` 分支。

### 5.2 保留

- `access/transport/{securetransport,ticket,protocol,client}`、`access/cloud`、`proto/cloud/v1` 的公开契约不变。
- WebRTC/Pion 仍在 `access/transport/webrtc`（SDP/ICE/DTLS 是 adapter 必需，不删除）。
- `shared/transport/contract.go` 的 legacy `Transport` 接口可保留给外部/测试，但 access 生产路径不再使用；是否删除由 Agy 最终决定，默认不破坏公开 API。
- `access/engine/port` 不 import `shared/transport`。

### 5.3 清理验收

- `go test ./...` 全绿，不能靠 build tag/跳过清理目标。
- `-race` 覆盖 server/remote/localweb/enginehost/transport。
- dependency guard、TestPublicRemote、import guard、ABI guard 全绿。
- `anytty-cloud` 四门：
  ```bash
  go test ./...
  npm test --workspace @anytty/cloud-web
  npm run build
  make doctor
  ```
- 公开包反向依赖检查：`anytty` 不 import `anytty-cloud`；`access/transport/{securetransport,ticket,protocol,client}`、`access/cloud`、`proto/cloud/v1` 不变。

---

## 6. 子 Agent 拆单

### 4A：Adapter + Route Selector

- 全盘交底：§3、`shared/transport/contract.go`、`unix`/`datachannel`/`streammux`、`access/engine/endpoint`、`access/engine/runtime`。
- 先 TCP/WebSocket/SSH adapter + unix listener；再接 planner capability/fallback。
- 验收：contract suite 全 adapter、selector 单测、-race。

### 4B1：Server + remoteauth + WebRTC

- 全盘交底：§4.1–4.3、§4.5 服务端、`access/server`、`access/remote`、`access/transport/webrtc`、`shared/remoteauth`。
- 先 `ServeSessionWithControl` + Stream handshake，再切 Unix/localweb/WebRTC。
- 验收：server/remote/webrtc e2e、Phase A–D、-race。

### 4B2：Client/engine/CLI/TUI

- 全盘交底：§4.4–4.5 客户端、`internal/protocol`、`access/engine/adapter/*`、`access/engine/binding/enginehost`、CLI/TUI、Flutter 精确文件。
- 先 Session protocol client，再逐 route 切换；最后 localweb bridge。
- 验收：全仓 + CLI/TUI e2e + enginehost ABI + 现有 Flutter native tests。

### 4C：终局清理

- 全盘交底：§5、当前 worktree 状态、公开包边界。
- 只删除已无调用方的 legacy；每删一组跑全仓。
- 验收：全仓、cloud 四门、dependency/guard/ABI/import、`TestPublicRemote`。

---

## 7. 验收矩阵

| 场景 | 验收 |
|---|---|
| Unix | Session listener + control/resource + desktop 不支持 media |
| TCP/TLS | Session contract、TLS exporter binding、half-close/reset、无 media |
| SSH | host-key binding、channel half-close、无 media、fallback |
| WebSocket | binary Session、TLS binding、origin/token、browser bridge |
| Direct/Cloud | WebRTC Session + MediaSession、auth over control、revoke/quota |
| Route Selector | Local-first、Direct/SSH/Cloud fallback、override 不 fallback、desktop 跳过无 media |
| Clients | CLI/TUI/enginehost/localweb 全 Session；Flutter 必要适配 |
| 清理 | 无 ServeTransport/legacyCarrier/raw desktop/ATMF v1 调用 |
| 边界 | anytty-cloud 四门全绿；公开包零破坏 |

---

## 8. 待 Agy 决策

1. TCP/SSH/WebSocket 是否统一放 `shared/transport/{tcp,ssh,websocket}`，还是 SSH 放 `access/transport/ssh`（本计划推荐 `shared/transport`，保持 adapter 纯传输）。
2. WebSocket 浏览器侧是否维持现有 binding protocol（推荐），只把 Go 侧 bridge 改 Session；不重写浏览器 JS。
3. `transport.Transport` legacy 接口是否在 4C 删除（本计划推荐保留公开接口，只删除 access 生产调用；避免破坏外部/cloud 依赖）。
4. TCP/SSH 是否完全不承载 desktop media（本计划推荐是；需要低帧率桌面时另立 Phase 5 fallback 设计）。
5. 4C 是否允许一次性删除 raw `internalprotocol.Client` 构造器，还是保留一个测试专用构造器（推荐保留测试专用，生产只暴露 Session）。

---

## 9. Agy 复审裁决与 4A/4B 实施备注

- Q1 批准：TCP/SSH/WebSocket 统一在 `shared/transport/{tcp,ssh,websocket}`，零 access/Cloud 依赖，复用现有 go.mod。
- Q2 批准：浏览器 JS 维持 binding protocol，仅 Go bridge 切 Session。
- Q3 批准：4C 保留 `shared/transport.Transport` raw-frame 原语，清除 access 生产路径的 `ServeTransport`/raw 调用。
- Q4 批准：TCP/SSH/WS 不承载 desktop media，Route Selector 按 `UnreliableMedia` 要求跳过。
- Q5 收紧：4C 直接删除 `internal/protocol.Client` 的 raw `transport.Transport` 字段与所有 raw 构造器（包括测试专用）；测试改用 `memory.NewSessionPair`。
- anytty-cloud 唯一已知耦合：`anytty-cloud/cloud/integration/accountp2p/fixtures_test.go` 的 `recordingTransportCore.ServeTransport`；4C 后由私有仓测试 fixture 切到 `ServeSession`/`ServeSessionWithControl`，公开仓不得 import anytty-cloud。
- 4A 能力投影只用中性 booleans/ints/strings；`access/engine/runtime` 仍只有 `pairing.go` 允许 import `shared/transport`，dependency guard 不放宽。
- 4A/4B1/4B2 已完成并全绿；当前等待 Agy 复审后再执行 4C。

---

## 10. Phase 4C 实施备注（已终审通过）

- `access/server` 已删除 `ServeTransport`、raw `newSession`/`session.run`/`legacyCarrier`/`session.conn`/`mediaChannel()`；只剩 `ServeSession` + `ServeSessionWithControl` + mux control/resource 流。
- `access/remote` 只剩单一 `SessionCore` + `ServeSession`；raw `ServeDataChannel`/`ServeBoundTransport`/`TransportServer` 已删除；Local pairing 也走 `unix.NewSessionListener`。
- `access/transport/webrtc` 已删除 raw `DataChannelSessionHandler`/`Answerer.Handler`/`serveRawDataChannel`；Pion/SDP/ICE 仅保留 adapter 建链。
- `internal/protocol` 已删除 raw `transport.Transport` 字段、`NewClient`、raw read loop；测试全部 `memory.NewSessionPair` + `NewSessionClient`。
- `shared/transport/datachannel` 只保留 ATMF v2；v1 编解码/control 已删除。
- `access/engine/binding/enginehost` 已删除 `StartDesktopMediaStream`/`LegacyDesktopMediaChannel`；desktop 只走 `MediaSession`。
- `access/localweb` 无 raw memory pair 分支；`access/engine/port` 仍不 import `shared/transport`；公开仓无 anytty-cloud import。
- 保留 `shared/transport.Transport` raw-frame 原语与 `access/transport/{securetransport,ticket,protocol,client}` / `access/cloud` / `proto/cloud/v1` 契约。
- 私有仓唯一待同步点为 `anytty-cloud/cloud/integration/accountp2p/`：
  - `fixtures_test.go`：`recordingTransportCore.ServeTransport` 改为 `ServeSession`/`ServeSessionWithControl`。
  - `e2e_test.go:226/430`：`SessionHandler`/`SessionCore` 接线；`:714 openCapabilityConnection` 改为 Session control stream。
  - `doc.go`：同步说明单轨 Session 约定。
  仅改这 3 个测试/文档文件，不碰生产服务；等公开仓提交且用户确认合入 main 后再同步并跑私有四门。
