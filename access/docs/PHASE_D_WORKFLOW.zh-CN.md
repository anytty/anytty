# Phase D 剩余任务 Workflow（Local-First）

状态：已完成（Feature-Complete）  
版本：1.4  
日期：2026-12-07  
上游设计：`access/docs/ACCESS_PAIRING_DESIGN.zh-CN.md` v1.3 §8

> 执行约束：
> - 当前不做桌面客户端，不做 Flutter 登录墙。
> - Phase A/B/C 已有行为不得回退。
> - `anytty/` 不得 import `anytty-cloud/`；Controller/Edge/Web 改动只放私有仓。
> - 每个 WP 必须有测试；未通过验证不得标记完成。
> - 文案由 agy 统一维护，opencode 只做必要核对与逻辑修正。
> - **Cloud 配额/权益失败只降级 Cloud 路由，不得影响 Local-First 路径**：本地池、LAN Direct、SSH、`pair`、`assist` 必须继续可用；`quota_limited` 不是 Daemon/pool 故障，不得触发自动停栈、重开 pool 或把整个 endpoint 标记为离线。
> - **节奏与工作区纪律**：在 Phase D（D2c 补齐 → D2d → D4 → D3）全部收官前，不并行启动 `TRANSPORT_ARCHITECTURE.zh-CN.md` 传输层大重构；推进下一个大 WP 前建议先核对测试状态并做阶段性 checkpoint（勿把未验代码与新任务混在一堆）。
> - **子 Agent 派单硬要求**：每个 WP 使用子 Agent 推进时，**每次给子 Agent 下发任务必须全盘详尽交底**，不得只给简短指令，必须包含：① 完整项目背景、仓库路径与公开/私有仓边界；② 精确任务目标、涉及文件清单与既有接口/proto 契约；③ 逐条验收标准与必须执行的测试命令；④ 已知返工点与安全/产品红线（如 `CloudRouteGrant` 遗漏、账号 JWT 泄露到 Edge、`quota_limited` 误标离线、破坏 dependency guard 或 Local-First）。

## 0. 当前基线

| 项目 | 状态 | 备注 |
|---|---|---|
| A / B / C | 完成 | 双入口、2×2、撤权、协助码、终端/local Web 控制台 |
| D1 Device Code 登录 | 完成 | `anytty cloud login/account/logout` |
| D1 本地账号会话 | 完成 | owner-only JSON，Refresh Token 轮换 |
| D2a 账号设备背书 | 完成 | Controller 签发 `AccountDeviceAttestation`；客户端请求 |
| D2b Controller 公钥分发 | 完成 | enrollment/refresh 下发公钥并持久化 |
| D2c Daemon AccountOpen | 完成 | 校验背书并签发本地持久 Grant；返回 CloudRouteGrant/EdgeLocator/AccountRouteProjection |
| D2d 路由发现 / 自动配对 | 完成 | Edge 无状态 account admission、Controller Edge 投影、共享 pairing adapter、`cloud connect`、真实 Edge/AgentGateway/ClientGateway/Pion e2e 已落盘 |
| D2d 审核阻塞项 P0/P1/P2 | 完成 | broker/registry 锁外网络、管理门禁、动态 account policy、Cloud assist 注册、race/vet/DesktopActive 修复 |
| D3 TUI 统一设备列表 | 完成 | 统一设备目录/按需配对/非阻塞配额展示；复用 `access/account/pairing` |
| D4 Edge 撤权 + 配额展示 | 完成 | D4a subject ledger/在线推送/离线补拉/DELETED 清 account_attested grant；D4b 路由级降级投影、CLI/TUI 配额展示 |
| D5 桌面端 | 明确暂缓 | 仅保留共享 Go 层，不写桌面 UI |
| Flutter 登录 | 明确不做 | 最多未来设置页可选开关 |

## 1. 工作包与依赖

```text
WP-D2b  Controller 公钥进入 enrollment 信任材料
   ↓
WP-D2c  AccountOpen 握手 + Daemon 持久 Grant
   ↓
WP-D2d  路由发现 + 自动配对 + 统一列表
   ↓
WP-D4   Edge 推送撤权 / 配额闭环
   ↓
WP-D3   TUI 统一设备列表（可与 D4 并行）
```

## 2. WP-D2b：Controller 公钥分发

- [x] `proto/cloud/v1/enrollment.proto` 增加 attestation 公钥/KeyID
- [x] Controller enrollment 首次注册和 binding refresh 返回公钥
- [x] Controller 主进程注入账号签名公钥
- [x] `access/cloud.EnrollmentRecord` 持久化公钥/KeyID（兼容旧记录无公钥）
- [x] Daemon 重启后仍能离线验证账号背书
- [x] Go 单测：注册、refresh、record roundtrip、旧 record 兼容

验收：

```bash
go test ./access/cloud ./proto/cloud/v1
GOWORK=/tmp/anytty-cloud-work/go.work go test ./cloud/controller/enrollment ./cloud/controller/apihttp ./cmd/anytty-cloud-controller
```

## 3. WP-D2c：Daemon AccountOpen

- [x] `remote_auth.proto` 增加 `AccountOpen`、`AuthOpenKind_ACCOUNT`、`GrantOrigin_ACCOUNT_ATTESTED`
- [x] `shared/remoteauth` 增加 AccountOpen 客户端/服务端状态机
- [x] Daemon `AccountPolicy` 校验：
  - [x] Controller 签名与 KeyID
  - [x] `account_id == enrollment.account_id`
  - [x] `daemon_id == 本机 daemon_id`
  - [x] 客户端公钥与握手公钥一致
  - [x] 有效期 ≤5 分钟
- [x] 首次成功握手签发 `persistent` Grant，`origin=account_attested`
- [x] Grant 写入 `AccessStore`，后续连接走普通 CapabilityOpen
- [x] 拒绝过期、篡改、跨 Daemon、跨账号、重放
- [x] 客户端 AccountOpen 返回并验证 Grant
- [x] `AccountOpen` 成功响应一并返回 Daemon 签名的 `CloudRouteGrant` + `CloudEdgeLocator` + `AccountRouteProjection`（含可用 Direct/LAN 路由），避免客户端二次走 Cloud 时被迫反复申请 attestation
- [x] 客户端将 Grant + `CloudRouteGrant` + `CloudEdgeLocator` + `AccountRoute` 写入本地 `CredentialStore`（D2d 自动配对 adapter，两阶段可恢复）

验收：

```bash
go test ./shared/remoteauth ./access/remote ./access/runtime ./access/server
ANYTTY_ALLOW_NESTED=1 go test ./clients/cli
```

## 4. WP-D2d：路由发现与自动配对

- [x] **Edge `ClientGateway` 无状态同账号放行（破局方案）**：
  - [x] 严禁把用户账号 JWT 传给 Edge 或 Daemon
  - [x] 控制端凭 Controller 签发的 5 分钟短期 `AccountDeviceAttestation` 请求 Edge `ClientGateway`
  - [x] Edge 使用 ControllerLink 下发的 Controller 公钥本地无状态验签，核对目标 `daemon_id` 在线且归属同一 `account_id` 后放行本次首连信令
- [x] Controller 通过 `ManagedDaemon.edge_locator` 向同账号控制端提供目标 Daemon 的 Edge 路由投影；LAN/Direct 路由随 `AccountOpen` 返回
- [x] 控制端首连同账号设备：
  - [x] 请求 Controller attestation
  - [x] 建立 Cloud transport（Edge-only client，无需 Controller gRPC 配置）
  - [x] 执行 `AccountOpen` 并接收 `Grant` + `CloudRouteGrant` + `CloudEdgeLocator` + `AccountRouteProjection`
  - [x] 两阶段保存至本地 `CredentialStore` 与 `EndpointRegistry`（registry 锁内不再执行网络）
  - [x] 二次连接直接走标准 `CapabilityOpen`（离线/LAN 与 Cloud 均可复用，不再重复申请 attestation）
- [x] 仅同账号、active、未删除 Daemon 可被解析
- [x] 不把账号 token 发给 Daemon 或 Edge
- [x] Cloud 路由不可用（`quota_limited` / `subscription_inactive` / `degraded`）时，LAN/Direct/SSH 候选仍可发现、可连接；不得把整个 endpoint 或 TUI 列表项标记为离线
- [x] 已有显式 `--socket` 或运行中的本地 pool 不被自动启动逻辑替换；Cloud 查询失败不得重开本地栈
- [x] CLI `anytty cloud connect <daemon>` + 共享 `access/account/pairing` adapter；命令/依赖注入测试通过
- [x] 真实 Controller control service + Edge runtime + AgentGateway + ClientGateway + 真实 Pion DataChannel 的同账号首连/二次 CapabilityOpen e2e（`cloud/integration/accountp2p`；账号 HTTP 使用真实 TLS fixture，完整 PostgreSQL Controller API 边界已在测试注释标明）
- [x] TUI 复用同一 pairing 层（D3 接线）

验收：

```bash
go test ./access/engine/... ./access/cloud/... ./shared/remoteauth
go test ./clients/cli -run Cloud
```

### 4.1 D2d 审核阻塞项修复记录

- [x] `access/assist/broker.CreateCode` 不再持 `broker.mu` 调用 Cloud 注册；失败/被抢占时只回滚同一 entry
- [x] `access/account/pairing.Pair` 拆为“锁外网络/凭据写入 + registry 锁内最终装配”，并有并发 registry 回归测试
- [x] `RemoteLocal*` / `RemoteCloud*` 与状态查询纳入 `Manage=true` 门禁
- [x] `AccountOpen` 动态重读 enrollment（无需重启 access），并始终使用 Cloud `daemon_id`
- [x] Cloud assist 注册经已认证 AgentGateway 流关联；无 Edge 时保留 LAN 协助码，真实 Edge 拒绝才回滚
- [x] `TransportControl` view-only 原子化；`ActiveSessionView.DesktopActive` 接通真实桌面资源
- [x] `revoked` 有界/过期清理；`go vet` 锁值拷贝、`strings.TrimSpace`、AuthServices 判空修复
- [x] Edge AssistRegistry 跨 Daemon 隔离：未过期 code 不允许非同 owner 覆盖；Cancel 必须匹配 claims daemon ID
- [x] AccountAttestationPolicy 严格校验 Controller `KeyID`，动态 enrollment 轮换后旧 KeyID 不再可用
- [x] 私有 checkpoint 归档移出公开仓，仅保留在 `anytty-cloud/.artifacts/`
- [x] 新增 `cloud/integration/accountp2p` 真实链路 e2e：真实 Edge/AgentGateway/ClientGateway/Pion DataChannel + 真实 `access/cloud.Runtime`，首连 AccountOpen，二次标准 CapabilityOpen

核验命令（本轮已跑通）：

```bash
go vet ./proto/cloud/v1 ./shared/remoteauth ./access/sessions ./access/assist ./access/account/... ./access/cloud ./access/runtime ./access/accessrun ./access/server ./access/transport/client ./access/engine/...
go test -race ./shared/remoteauth ./access/sessions ./access/assist ./access/account/... ./access/cloud ./access/runtime ./access/accessrun ./access/server
TMPDIR=/tmp/a ANYTTY_ALLOW_NESTED=1 go test ./...
GOWORK=/tmp/anytty-cloud-work/go.work go test ./cloud/edge/agentgateway ./cloud/edge/runtime ./cloud/edge ./cloud/controller/... ./cmd/anytty-cloud-controller
GOWORK=/tmp/anytty-cloud-work/go.work go test -race ./cloud/integration/accountp2p
```

说明：私有 Edge/Controller 测试使用临时 `cloud/` 公开 overlay，测试后已移除；`accountp2p` e2e 的 EdgeControl/Edge/AgentGateway/ClientGateway/WebRTC 均为真实代码路径，账号 HTTP 使用真实 TLS fixture，完整 PostgreSQL Controller API 仍不在该测试范围内。

## 5. WP-D4：撤权与配额

- [x] Controller 账号设备移除/禁用时，向在线 Daemon 推送 subject key 撤销（`account_client_subjects` 台账 + `/api/account/subject-keys` + EdgeControl delta/sync）
- [x] Daemon 关闭对应活动会话并清理本地 Grant（仅 `origin=account_attested`；`AUTH_REVOKED`）
- [x] 离线 Daemon 上线后补拉撤销（`AgentHello.applied_account_revocation_seq` → Controller sync → AgentGateway command → 幂等重放）
- [x] CLI `cloud usage` / `cloud status` 配额与路由降级展示
- [x] TUI 配额展示（随 D3 统一设备列表接线）
- [x] `quota_limited` / `subscription_inactive` / `degraded` 仅标记 Cloud 路由不可用；本地/SSH/Direct 状态保持可用，不弹登录/升级阻塞，不停止 pool/access
- [x] `cloud status` 是观测面而非启动门禁；Cloud 降级时本地 TUI 路径不被阻断
- [x] 不撤销同账号其他设备/其他 subject；本机手动配对 Grant 保留；DELETED 仅清本 Daemon 的 account_attested Grant

验收：

```bash
go test ./access/runtime ./access/server ./access/remote
GOWORK=/tmp/anytty-cloud-work/go.work go test ./cloud/controller/... ./cloud/edge
GOWORK=/tmp/anytty-cloud-work/go.work go test ./cloud/integration/accountp2p
```

D4 已补充：

- `AccountSubjectRevocation` / sync 协议与 Controller `account_client_subjects` 台账
- D4a-1 公开 AccessStore subject/origin 撤销与 `EnrollmentRecord.AccountRevocationSeq`
- D4a-2 私有 Controller/Edge 在线推送、离线补拉、AgentGateway 下发与 e2e
- D4b `CloudRouteState` / `EndpointReachability` 正交投影、CLI 非阻塞配额展示、V1–V4 测试

补充验收（Windows/LAN 现场）：

```text
Cloud: quota_limited
Local pool: running
LAN Direct: connectable
SSH: connectable
```

以上同时成立时，只能显示 Cloud 配额提示，不能判定本机或对端离线。

## 6. WP-D3：TUI 统一设备列表

- [x] TUI 读取 `cloud devices` 投影（D3-1 `UnifiedDeviceList`）
- [x] 与本地/SSH endpoint 按 `DaemonIdentity` 合并为同一列表，保留全部本地路由
- [x] 不建立第二套账号状态（复用 `access/account` session 与 CLI-owned `endpoints.yaml`）
- [x] 未登录时不出现登录墙，零 Cloud 请求，只显示本地/SSH/已配对/协助入口
- [x] 首次连接未配对同账号设备自动走 D2d `access/account/pairing.Pair`；二次连接标准 CapabilityOpen
- [x] `quota_limited` / `subscription_inactive` / `degraded` 仅降级 Cloud 路由；本地/LAN/SSH 仍 Reachable
- [x] D3-2 host/UI 非阻塞配额提示、按需配对动作与状态投影已接线

验收：

```bash
go vet ./clients/tui/... ./proto/ui/...
ANYTTY_ALLOW_NESTED=1 go test -race ./clients/tui/endpoint/...
ANYTTY_ALLOW_NESTED=1 go test ./clients/tui/...
go test ./access/engine -run TestClientPackagesRespectDependencyDirection
```

D3 收尾记录：

- D3-1：`UnifiedDevice`/`UnifiedDeviceList`、身份合并、Cloud-only 待配对、非阻塞 Cloud catalog、`EnsureUnifiedDevicePaired`。
- D3-2：host 首帧本地加载、后台 Cloud refresh、`endpoint.pair` 单飞按需配对、Cloud 配额 footer/提示、未登录无登录墙。
- T1–T5 覆盖未登录零请求、同身份去重、首连 Pair 一次、quota/degraded 本地仍可达、dependency/race/full TUI。
- 新增面向用户文案已由 agy 完成统一润色（Local-First、未登录零打扰、与 D1/CLI 口吻一致）。

## 7. 完成定义（DoD）

一个 WP 只有在以下全部满足时可勾选完成：

1. 代码已落盘，公开/私有边界正确。
2. 新增/更新了针对性测试。
3. 相关包测试通过。
4. 文案与 v1.2 Local-First 定位一致。
5. 未引入 Flutter 启动登录门禁。
6. 未把桌面端标记为已交付。
7. Cloud 配额/权益降级已按“仅关闭 Cloud 路由”验证；本地池、LAN Direct、SSH、`pair`、`assist` 未被连带禁用。
