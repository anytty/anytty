# Transport Refactor — Phase 2 精炼计划：Server Session/AcceptStream 与资源流绑定

状态：Proposed for Agy review  
版本：0.1  
日期：2026-12-07  
基线：`feature/transport-architecture`，Phase 1 commit `4fa9636a`  
上游设计：`access/docs/TRANSPORT_ARCHITECTURE.zh-CN.md` v1.0

> 本文件只描述 Phase 2 计划，不包含实现。Phase 2 必须在 Agy 复审通过后开始；完成后先报 Agy 复审，再提交。
> Phase 2 不删除 legacy raw `Transport` 路径，不改变 Phase A–D 行为，不引入 Pion/SDP/QUIC 业务泄漏。

---

## 0. Phase 2 目标

把 `access/server` 从“单条 raw `Transport` + uint16 channel registry”迁移为“可同时服务 legacy raw `Transport` 与新 `transport.Session`”，并完成：

1. `ServeSession/AcceptStream/AcceptMedia` 双轨兼容。
2. 控制流（Hello / api.execute / SessionClose）与资源流（terminal/files/browser/desktop）分离。
3. `StreamSpec.OpaqueToken` 绑定资源；非法/过期/重复 token 立即 Reset，不泄漏资源。
4. `CloseWrite/Reset` 为 browser proxy 等资源提供半关闭/异常中止。
5. `SetViewOnly/CloseWithReason` 在多个 stream 下的联动回收。
6. 慢消费流不能饿死 control stream；背压隔离策略。

Phase 2 **不**：
- 不把 `access/server` 内部 `uint16 channel` 概念暴露给 `MessageStream` 调用方；wire 帧仍可作为 Session stream 的 opaque payload，但由 server 内部编解码。
- 不改 desktop Pion/SDP 依赖（Phase 3）。
- 不引入 QUIC/WebSocket adapter（Phase 4/5）。
- 不改 proto/access 或 anytty-cloud。

---

## 1. 双轨兼容

### 1.1 两条入口，互斥使用

```go
// 保持现有路径完全不变
func (server *Server) ServeTransport(ctx context.Context, conn transport.Transport) error

// 新入口；只接受 Session，绝不把 Session 当 raw Transport
func (server *Server) ServeSession(ctx context.Context, session transport.Session) error
```

- `ServeTransport` 继续使用现有 `session.run` 单帧循环，现有 CLI/TUI/Web/Android 行为不变。
- `ServeSession` 使用新的 `serverSession` 状态机；不读取 `session` 的 raw Send/Recv（Session 本来也没有）。
- 同一连接只能走其中一条；不得同时启动 raw 和 streammux 两个读者。
- `Serve`（本地 unix listener）继续走 `ServeTransport`；Session listener/Adapters 的客户端接入在后续 Phase 4/客户端迁移中启用，不在 Phase 2 强制切换。

### 1.2 内部抽象

在 `access/server/session.go` 增加一个内部 `sessionCarrier`，不进入公共契约：

```go
type sessionCarrier interface {
    SendFrame(channel uint16, typ uint8, payload []byte) error
    Close() error
}

type legacyCarrier struct { conn transport.Transport }
type muxCarrier struct {
    control transport.MessageStream
    bindings map[uint16]*streamBinding
}
```

- `legacyCarrier.SendFrame` = 现有 `wire.EncodeFrame` + `conn.Send`。
- `muxCarrier.SendFrame`：
  - `channel == 0`：把 wire frame 写到 control stream；
  - `channel != 0`：查 binding，把 wire frame 写到该 binding 的 `MessageStream`。
- `session` 保留 `conn` 作为 legacy 字段；Session 模式新增 `session transport.Session`、`control transport.MessageStream`。
- 现有 `sendFrame` 改为委托 carrier；所有业务代码不改语义。

### 1.3 兼容验收

- 现有 `ServeTransport` e2e / terminal / files / proxy / desktop / assist / session 测试全部不改、全绿。
- 新增 `ServeSession` 的 memory/unix/datachannel 测试；至少一个真实 WebRTC Session 流测试可选，Phase 3/4 再做端到端。
- `ServeSession` 在未认证 context 下 fail closed（与 `ServeTransport` 一致，只接受已 remoteauth 的 context）。
- **安全红线（Agy 裁决）**：`ServeSession` 必须读取 `session.PeerBinding()`；仅当 `Kind == ChannelBindingLocalUnix` 时允许没有 `RemoteSessionInfo` 的本机 owner。远端 binding（DTLS/TLS-exporter/SSH）缺少 `RemoteSessionInfo` 时必须立即 `CloseWithReason(CloseReasonHostDenied)` 并返回鉴权错误；补单测，绝不把未认证远端 Session 当本机 owner。

---

## 2. 控制流与资源流

### 2.1 控制流

- `ServeSession` 第一件事：`control, err := session.AcceptStream(ctx)`；要求 `control.Spec().ResourceKind == "control"`（未指定时也接受为兼容测试，但记录诊断）。
- control stream 承载现有 wire 帧：
  - `TypeHello`、`TypeRequest`、`TypeRequestCancel`、`TypeSessionClose`；
  - `TypeResponse`/`TypeError` 等响应也走 control stream（channel 0）。
- control stream 的 `MessageStream.Recv` 返回的 opaque payload 是完整 `wire` frame；server 用 `wire.DecodeFrame` 解码并只接受 channel 0。
- control stream 的 `Send` 写完整 wire frame；控制帧优先级最高。
- `MessageStream` 的 `CloseWrite` 等价于 control EOF；`Reset` 视为协议错误并关闭整个 serverSession。
- 控制流断开或 Session `Done` 时，serverSession 触发统一 cleanup。

### 2.2 资源流

- `ServeSession` 启动 `acceptResourceStreams` goroutine，循环 `session.AcceptStream(ctx)`。
- 每个资源 stream 的 `StreamSpec` 必须带：
  - `ResourceKind`（terminal_attachment / file_transfer / browser_proxy / desktop_session 等）；
  - `OpaqueToken`（控制流 open 返回的 `ResourceHandle.OpaqueToken`）；
  - `Priority`/`Metadata` 可选。
- 绑定流程：
  1. token 非空，长度/内容与当前 `session.tokens` 中的 binding 精确匹配；
  2. `ResourceKind` 与 binding.kind 匹配；
  3. binding 未被 retire、未被另一个 stream 绑定（单次绑定）；
  4. 标记 `binding.stream = stream`，启动该 stream 的 reader goroutine。
- 绑定失败（未知/过期/重复/kind 不符）：
  - `stream.Reset(transport.ErrStreamReset)`；
  - 只记诊断，不关闭整个 serverSession；控制流保持可用。
- 资源 stream 的 `Recv` payload 仍是完整 `wire` frame；server 解码后：
  - 校验 `wire` channel 与 binding.clientChannel 一致（若不一致，Reset 该 stream）；
  - 调用现有 `handleStreamFrame` 的“按 binding”版本（不查 `channels` map）。
- 资源 stream `Recv` EOF（`CloseWrite`）：先把已排队帧交给资源，再调用资源的可选 `CloseWrite`；不支持半关闭的资源走 `Close`。
- 资源 stream `ErrStreamReset`：调用资源的 `Reset`/`Close`，立即 retire binding；不能当作正常结束。
- 资源 stream `Close`/session end：按现有 `retireBinding` 回收 provider attachment、file transfer、browser proxy、desktop resource。

### 2.3 token 生命周期

- 控制流 `api.execute` 的 open 结果继续生成 32 字节 access token；前 2 字节仍内嵌 clientChannel，保持旧客户端/wire 兼容。
- Session 模式下 token 只允许绑定一次；`retireBinding` 删除 token 与 stream 映射。
- 资源 open 后 client 在短窗口内不打开 stream：token 由现有 session cleanup 回收；不引入新的持久 token。
- 非法/过期 token：`Reset`，不返回资源内容；不关闭 control。

---

## 3. CloseWrite/Reset、view-only、CloseWithReason

### 3.1 Browser proxy 半关闭

- 在 `access/proxy` 增加可选接口，不破坏现有 `Handle`：
  ```go
  type HalfCloser interface { CloseWrite() error }
  type Resetter interface { Reset(error) error }
  ```
- `proxyHandle` 实现：
  - `CloseWrite()`：对 `*net.TCPConn` 调用 `CloseWrite`；非 TCP 连接退回 `Close`；不立即关闭接收方向，允许目标返回响应。
  - `Reset(error)`：关闭目标连接、上传队列、接收窗口，不伪装正常 EOF。
- Session server reader：
  - `CloseWrite` -> `localResource.(proxy.HalfCloser).CloseWrite()`（存在时）；
  - `Reset` -> `localResource.(proxy.Resetter).Reset(err)`（存在时），否则 `Close()`。
- WebSocket 资源的 close frame 属于 Web bridge（Phase 4）；Phase 2 仅保证 TCP HTTP/CONNECT 半关闭，WS 不支持时显式 full close 并在测试中标注。
- 现有 raw `TypeBrowserClosed`/`TypeClosed` 行为完全保留。

### 3.2 SetViewOnly

- `session.SetViewOnly` 继续遍历 bindings：
  - desktop resource：调用 `SetViewOnly`，保留流；
  - 非 desktop：Session 模式下 `MessageStream.Close()`（或 `CloseWrite`，若资源支持），随后 `retireBinding`；
  - legacy 模式：保持现有 `retireBinding` 行为。
- `SetViewOnly` 必须幂等；多流并发时先快照 binding 列表，逐个处理，不在 `streamsMu` 内调用 stream/资源阻塞方法。

### 3.3 CloseWithReason

- `session.CloseWithReason`：
  1. 记录 reason（first wins）；
  2. 通过 control stream 发送 `wire.TypeSessionClose`（带 proto reason）；
  3. 关闭 control `MessageStream`；
  4. 遍历所有资源 binding，`retireBinding`（Session 模式关闭 `MessageStream`；资源 `Close`）；
  5. 调用 session `CloseWithReason`（若 serverSession 持有 transport.Session），last；
  6. 等待 reader/acceptor goroutine 退出（bounded wait）。
- `Session.Close()`/`CloseReason()` 由 adapter 负责；serverSession 不再发明 reason。
- Phase A–D 的 `sessions.Registry.CloseGrantWithReason` 仍通过 `SessionControl.CloseWithReason` 驱动，行为不变。

---

## 4. 慢消费流背压隔离

当前 `streammux` 是单 reader + 每 stream 有界队列；若 reader 在某个满队列上阻塞，会饿死 control。Phase 2 增加：

1. `StreamSpec.Priority` 已有字段；新增 `streammux.Config`：
   - `ControlPriority int`（默认最高）；
   - `DataQueueFrames/DataQueueBytes`；
   - `OverflowPolicy`：`ResetStream`（可靠资源）或 `Drop`（可丢资源，Phase 2 只用于 media）。
2. reader 分发 Data 帧时**不阻塞**：
   - control 队列有预留容量；control 满 -> 关闭整个 session（协议级故障）；
   - 资源队列满 -> 只对该 stream 发送 `Reset`（`ErrStreamReset`/`ErrStreamOverflow`）并 retire；记录诊断；不阻塞其他 stream。
   - **并发红线（Agy 裁决）**：`runReader` 触发 overflow Reset 时，必须先在本地标记/摘除该流，再以非阻塞方式投递 `frameKindReset`；绝不能在 reader 内同步等待已满的 `sendCh`，否则反向锁死 reader。默认 `StreamQueueItems/Bytes` 不得误杀 Phase 1 contracttest；control 流按 `Priority >= ControlPriority` 或 `ResourceKind == "control"` 识别。
3. 资源 reader goroutine 独立消费自己的队列，慢消费者只影响该 stream。
4. 为需要“绝不丢”的 file/terminal 提供有界队列 + reset；客户端可重新打开/续传（files 已有 resume）。
5. 新增 contracttest：
   - 一个慢资源流塞满队列时，control 流仍能完成 `api.execute`/Hello；
   - 慢流被 reset 后，其他 stream 继续可读写；
   - `-race` 干净。

> 备选：给 control stream 单独高优先级 lane + 非阻塞资源 mailbox；不改变 `MessageStream` 公共接口。Phase 2 先实现这一层，Phase 3 再细化媒体目标延迟队列。

---

## 5. 精确文件清单

新增：
- `access/docs/TRANSPORT_PHASE2_PLAN.zh-CN.md`（本文件）
- `access/server/session_mode.go`（ServeSession、serverSession、acceptResourceStreams、binding）
- `access/server/session_mode_test.go`（memory/unix/datachannel fake Session；control/resource/token 测试）
- `access/server/session_slow_stream_test.go`（慢流隔离；可并入 session_mode_test）
- `access/server/session_close_reason_test.go`（多流 view-only/CloseWithReason 联动）
- `shared/transport/streammux/qos.go`（如果 QoS 独立；也可并入 mux.go）
- `shared/transport/streammux/qos_test.go`
- `access/proxy/halfclose.go`（可选接口与 `proxyHandle` 实现）
- `access/proxy/halfclose_test.go`

修改：
- `access/server/server.go`（新增 `ServeSession`；`Serve` 仍走 raw）
- `access/server/session.go`（carrier 抽象、sendFrame、binding.stream、按 binding 的 frame 处理、SetViewOnly/CloseWithReason）
- `access/server/terminal.go`（open token 不变；Session 模式绑定；CloseWrite/Reset 适配）
- `access/server/files.go`（token 单次绑定；file stream 的 CloseWrite/Reset；不改变 file credit）
- `access/server/proxy.go`（proxy stream 绑定；HalfCloser/Resetter）
- `access/server/desktop.go`（token/stream 绑定；view-only 保留；Phase 3 才去 Pion）
- `access/server/router.go`（资源 open 路径不变；仅在需要时把 carrier 传入）
- `shared/transport/streammux/mux.go`（非阻塞分发、control 预留、overflow 策略）
- `shared/transport/streammux/frame.go`（仅当需要 `ErrStreamOverflow`/诊断 kind；不改 5 字节头）
- `shared/transport/contracttest`（慢流隔离/控制优先用例）
- `access/transport/webrtc/session.go`（若需要 role/space 说明；不改变 Answerer）
- `access/docs/TRANSPORT_PHASE0_1_PLAN.zh-CN.md`（Phase 2 notes 可选）

明确不改：
- `access/desktop/*` Pion/SDP（Phase 3）
- `clients/*` 旧客户端
- proto/cloud/v1、anytty-cloud
- `access/engine/port/webrtc.go`（仍不 import shared/transport）

---

## 6. 子 Agent 拆单

### Phase 2A：streammux QoS + ServeSession/control 双轨骨架

- 全盘交底：§1/§2.1/§4、`shared/transport/streammux`、`access/server/session.go`、现有 `ServeTransport`。
- 实现 `ServeSession`、control stream、carrier 抽象、非阻塞分发/control 预留/overflow；不改 legacy 行为。
- 验收：
  ```bash
  go test ./shared/transport/streammux/... ./access/server
  go test -race ./shared/transport/streammux ./access/server
  ```

### Phase 2B：资源流 token 绑定 + terminal/files/browser

- 全盘交底：§2.2/§2.3/§3.1、`access/server/{terminal,files,proxy}.go`、`access/files`、`access/proxy`。
- 实现 resource accept/binding/reset、CloseWrite/Reset proxy、token 单次绑定。
- 验收：
  ```bash
  go test ./access/server ./access/proxy ./access/files
  go test -race ./access/server ./access/proxy
  ```

### Phase 2C：view-only/CloseWithReason 多流 + 慢流隔离 + e2e

- 全盘交底：§3.2/§3.3/§4、`access/sessions`、`access/server`、Phase A–D 回归。
- 实现/验证多流联动、慢消费隔离、legacy/Session 双轨 e2e、所有安全回归。
- 验收：
  ```bash
  go test -race -count=1 -p 1 ./access/server ./access/sessions ./access/proxy ./shared/transport/streammux
  ANYTTY_ALLOW_NESTED=1 TMPDIR=/tmp/a go test -count=1 -p 1 ./...
  go test ./access/engine -run 'TestClientPackagesRespectDependencyDirection'
  go test ./access/remote -run 'TestPublicRemote'
  ```

---

## 7. Phase 2 验收矩阵

| 场景 | 验收 |
|---|---|
| 旧 raw `ServeTransport` | 现有 terminal/files/browser/desktop/assist/session e2e 全绿 |
| 新 `ServeSession` control | Hello/api.execute/SessionClose；control 不阻塞 |
| token 绑定 | 正确 token 成功；未知/过期/重复/kind 错 -> Reset；control 存活 |
| terminal | attach/bootstrap/input/output/close；CloseWrite/Reset |
| files | download/upload/cancel/resume；credit 语义不变 |
| browser | HTTP/CONNECT 半关闭；Reset 中止；窗口/上传队列不变 |
| desktop | open/answer/control/close；view-only 保留；Pion 依赖仍由 Phase 3 移除 |
| view-only | 非 desktop stream 回收；desktop 继续 view-only |
| CloseWithReason | control+所有资源关闭；reason 透传；A–D 撤权/协助行为不变 |
| 慢流 | control 仍可用；慢流单独 reset；`-race` 干净 |
| 依赖 | dependency guard、TestPublicRemote、anytty-cloud 依赖包不变 |

---

## 8. 风险与边界

1. `access/server/session.go` 体量大，必须用 carrier/binding 小步重构，禁止一次性重写。
2. wire 帧仍是 Session stream 的 opaque payload；业务层仍不感知 Session/wire 细节。不要引入第二套资源协议。
3. `CloseWrite` 只对支持半关闭的资源（TCP browser proxy）启用；WS/其他资源明确 full close。
4. 慢流 overflow 对可靠资源意味着 reset/重试；文件已有 resume，terminal 需客户端重连；不得静默丢数据。
5. Phase 2 不切换生产 `Serve` 到 Session；Session 路径由测试/后续客户端切换控制，确保旧客户端零回归。
6. Phase 2 完成后仍保持 `anytty-cloud`、Phase A–D 全部行为；最终 `go test ./...`、`-race`、dependency guard、TestPublicRemote 全绿后才可提请 commit。

---

## 9. 待 Agy 决策

1. `ServeSession` 的 control stream 是否用完整 wire frame 作为 opaque payload（本计划推荐是，复用现有协议、零 proto 变更）。
2. 资源 stream 的 token 绑定采用 `StreamSpec.OpaqueToken`（推荐）还是首帧 payload（二选一；推荐 Open spec，避免首帧歧义）。
3. streammux 慢流策略采用“资源队列满即只 Reset 该流，control 预留容量”（推荐），还是阻塞 reader（不推荐）。
4. browser proxy 半关闭只承诺 TCP `CloseWrite`，WS 在 Phase 4 处理（推荐）。
5. Phase 2 是否允许修改 `shared/transport/streammux` 的 QoS 分发（必须，解决控制饿死）。

---

## 10. Phase 2 implementation notes (for final review)

- `ServeSession` performs the peer-binding/RemoteSessionInfo fail-closed check before `AcceptStream`; remote Session without remoteauth context is closed with `HostDenied`.
- `streammux` adds `PriorityControl`/`ControlResourceKind`, reserved control queue capacity, non-blocking resource overflow reset, and `ErrStreamOverflow`. The Reset frame is enqueued non-blockingly so the reader cannot deadlock on a full `sendCh`.
- `session_mode.go` adds the dual-track carrier, control Hello/api.execute/SessionClose, token binding via `StreamSpec.OpaqueToken`, per-resource readers, one-stream-per-token, and unbound/invalid streams only Reset themselves.
- `access/proxy` adds optional `HalfCloser`/`Resetter`; TCP browser proxy supports `CloseWrite`; non-TCP falls back to Close (WS close frame remains Phase 4).
- `SetViewOnly` snapshots bindings outside locks, preserves/updates desktop resources, retires non-desktop streams, and blocks late Session resource streams while view-only. `CloseWithReason` sends control close, releases all resource streams/resources, closes control/Session last, and bounds reader/acceptor shutdown.
- Slow resource isolation is covered end-to-end: saturating a resource stream resets only that stream; control Hello/api.execute and sibling resources remain usable.
- Legacy `ServeTransport` remains the production `Serve` path; no client/production switch happens in Phase 2.

