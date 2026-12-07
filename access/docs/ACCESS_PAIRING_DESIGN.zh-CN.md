# AnyTTY 身份、配对与远程协助架构设计

状态：Implementation Blueprint（供执行模型直接落盘实现）  
版本：1.3（定稿：Local-First 无登录门禁；Phase A–C 已完成；Phase D Go 引擎/CLI/TUI/Cloud 进行中，详细工作包见 `PHASE_D_WORKFLOW.zh-CN.md`；桌面端 UI 暂缓，Flutter 默认不做登录）  
日期：2026-12-07  
前置依赖与配套文档：`access/docs/TRANSPORT_ARCHITECTURE.zh-CN.md`、`access/docs/PHASE_D_WORKFLOW.zh-CN.md`

> 本文档定义 AnyTTY 面向 TUI/CLI、未来桌面客户端、Flutter App 与内网服务器的**统一身份授权、配对、远程协助与即时撤权**完整工程设计，包含目录结构、精确的删/改/增文件清单、Protobuf 契约、Go 抽象接口、状态机与分阶段验收标准。
>
> 仓库边界约束（严格遵守根 `AGENTS.md`）：
> - `anytty/` 为公开仓库，不得 import `anytty-cloud/`；公共 `.proto` 契约与客户端/Daemon 代码放 `anytty/`。
> - `anytty-cloud/` 为私有仓库，依赖 `anytty/`；Controller/Edge/Web 服务端实现放 `anytty-cloud/`。

---

## 0. 核心设计原则（一句话版）

1. **Local-First（本地优先、无启动登录门禁）**：
   - 所有客户端（TUI/CLI、未来桌面端、Flutter 手机 App）**默认免登录即可完整使用**（本地池、局域网 Direct、SSH、二维码/`MXP2` 配对、9 位临时协助码），不依赖外网云服务。
   - **明确区分 `enroll` 与 `login`**：
     - **`enroll`（设备接入云端）**：把被控端接入 AnyTTY Cloud 网络与中继配额体系；无界面生产服务器**只做 `anytty cloud enroll`**，绝不在服务器上登录个人主账号。
     - **`login`（控制端可选登录，Phase D 进行中，仅限共享 Go 引擎 + CLI/TUI + Cloud）**：仅作为“开启 AnyTTY Cloud（公网穿透、高速中继配额、同账号设备免扫码直连）”的可选能力，下沉在共享 Go 引擎（`access/account`），先以 `anytty cloud login`（Device Code 流程）服务 TUI/CLI，未来桌面端直接复用同一套 Go 层；**桌面端 UI 当前暂缓，Flutter 手机 App 默认不做登录**（未来最多仅在设置页作为可选开关，绝不设启动门禁）。
2. **权限模型极简化（2×2，拒绝虚假精细隔离）**：
   - 在单机用户态下，终端权限 ⇔ 桌面控制权限 ⇔ 文件读写权限（能敲 shell 就能控桌面，能控桌面就能开终端）。因此**不再维护细粒度文件/终端/事件权限位**。
   - 真正有安全意义的边界只有两维：
     - **访问级别 `AccessLevel`**：`full`（终端/桌面/文件/浏览器统一放行） vs `view_only`（仅观看桌面，禁键鼠/终端/文件/浏览器）。
     - **授权模式 `GrantMode`**：`persistent`（长期配对，落盘保存，直到撤销/过期） vs `ephemeral`（一次性远程协助，绑定单次会话，**断线/超时/重启即自动作废**）。
3. **当前落盘双入口 + 未来可选账号入口，全部收敛到同一底座**：
   - **入口 A（长期设备配对，当前）**：保留现有二维码 / `MXP2` 短码 / SSH，适合自己的电脑、服务器与内网环境，免登录云服务。
   - **入口 B（一次性临时远程协助，当前）**：9 位短协助码（有 Cloud 时走 Edge 临时映射，纯内网走 mDNS + PIN）+ 被控端弹窗确认 + 常驻悬浮控制条（暂停控制 / 一键断开撤权）+ 本地逃生热键 + 断线即废。
   - **入口 C（可选同账号免扫码直连，Phase D 进行中）**：在个人控制端通过 `anytty cloud login` 拉取名下已 `enroll` 设备列表，首连由 Edge 无状态验签 `AccountDeviceAttestation` 放行信令，通道内经 `AccountOpen` 由 Daemon 签发本地持久 `CapabilityGrant` + `CloudRouteGrant` 落盘，后续完全等价于本地配对（见 §8 与 `PHASE_D_WORKFLOW.zh-CN.md`）。
4. **传输层零感知**：
   - 所有入口全部通过 `remoteauth` 握手收敛为同一张 Daemon 签发的 client-bound `CapabilityGrant`，绑定到传输层提供的 `ChannelBinding`（DTLS / TLS 1.3 exporter / SSH host key）。
   - 传输层只需提供 `PeerBinding()` 与 `CloseWithReason(code)`，无需感知协助码、二维码或账号。

### 0.1 四端产品定位矩阵

| 终端形态 | 不登录（Local-First，默认即可用） | 可选 Cloud 账号能力（Phase D，按需开启） |
|---|---|---|
| **TUI / CLI（个人电脑）** | 本地池、SSH、LAN、`pair`、`assist` | `anytty cloud login`（Device Code 流程），TUI 统一列表自动展示名下设备免扫码直连 |
| **桌面客户端（Mac/Win/Linux）** | 无登录墙，直接用本地/内网/协助码 | 复用同一套 Go 账号层：界面一键登录（自动注册本机 + 展示中继配额 + 同账号免扫码直连） |
| **Flutter 手机 App** | 无登录墙，扫码 + 9 位协助码直接用 | **当前不做登录**（未来最多仅在设置页作为可选开关） |
| **无界面服务器（被控端）** | 离线 `anytty pair` 或 SSH | 只用 `anytty cloud enroll`（单机设备凭证，**绝不保存主账号 token**） |

---

## 1. 领域模型与不变量

### 1.1 2×2 授权模型

| 维度 | 取值 | 语义与执行规则 |
|---|---|---|
| `AccessLevel` | `full` | 允许全部业务资源：Terminal、Desktop（画面+键鼠+音频）、Files、Browser Proxy。 |
| `AccessLevel` | `view_only` | **只允许** `DesktopSessionOpen`（服务端强制 `ViewOnly=true`）与桌面媒体/时钟控制；**拒绝** `TypeDesktopInput`、全部 Terminal 命令、全部 File/Storage 命令、Browser Proxy、ClientAccess 管理命令。 |
| `GrantMode` | `persistent` | 持久化到 `AccessStore`，可多次建连，直到 `Revoke` 或到达 `ExpiresAt`。 |
| `GrantMode` | `ephemeral` | **仅存内存（不落盘持久化为可复用凭据）**，只允许建立 **1 条**活动会话；**会话一旦关闭、空闲超时或 Daemon 重启，立即标记撤销并销毁**，永不可二次重连。 |

### 1.2 安全与生命周期不变量（执行模型必须写单测覆盖）

1. **Daemon 主权不变**：任何远程会话最终都必须持有目标 Daemon 私钥签名的 `CapabilityGrant`（Ed25519），Cloud/Edge 不能伪造。
2. **Channel Binding 必验**：`DeviceHello` 与客户端 proof 必须绑定当前实际传输层的 `ChannelBinding`（`DTLS` / `TLS_EXPORTER` / `DIRECT_TLS`），拒绝跨通道重放。
3. **运行期动态降权**：宿主可对任意在线会话执行 `SetViewOnly(true)`，立刻阻断 `TypeDesktopInput`、释放按住的键鼠（`releaseHeldInput()`）并拦截后续非 `view_only` 命令，无需重建传输连接。
4. **撤权即刻踢线 + 阻断重连**：
   - 宿主触发 `Revoke(grantID)` 或 `KickSession(sessionID)` 时，必须原子持久化撤销（对 `persistent`）并关闭整条 `Session`（联动关闭全部 `MessageStream`、`MediaSession`、停止屏幕采集并释放键鼠），发送明确关闭原因 `SESSION_CLOSE_REASON_AUTH_REVOKED`。
   - 客户端收到 `AUTH_REVOKED` / `AUTH_EPHEMERAL_ENDED` / `AUTH_HOST_DENIED` 后，**严禁自动重连**；若为 `ephemeral` 会话，立即清除本地临时凭据与状态。
5. **本机管理隔离**：`ClientAccessRevoke` / `ClientAccessList` / `AssistConsentDecide` 等管理命令默认仅限本机 owner（local Unix socket）或显式带 `ManageAccess=true` 的持久管理员 grant；远程协助 `ephemeral` grant 永不可获得 `ManageAccess`。
6. **Cloud 配额只降级 Cloud 路由**：Controller 返回的 `quota_limited`、`subscription_inactive`、`degraded` 等权益/配额错误，只表示当前 Cloud 中继或 P2P 路由暂不可用，**不得**被解释为 Daemon 离线、本地池故障或整个 endpoint 不可用。本地池、LAN Direct、SSH、二维码/`MXP2` 配对与 9 位协助码必须继续独立工作；不得因 Cloud 状态查询失败自动停止本地栈、替换显式 `--socket`，或弹出阻塞式登录/升级页面。

---

## 2. 目录结构规划与全量文件变更清单

### 2.1 目标目录树

```text
anytty/                                     # 公开仓库
├── proto/
│   ├── access/
│   │   ├── remoteauthpb/remote_auth.proto  # [修改] 收敛 2×2 授权模型 + AssistOpen/AssistPending + CloseReason
│   │   ├── apipb/access_remote.proto       # [修改] 删 RemotePairStart；增 ActiveSession & Assist 管理 RPC
│   │   └── bindingpb/client_binding.proto  # [修改] 删 EndpointShare；增 AssistJoin/HostOverlay 命令（无登录命令）
│   └── cloud/v1/
│       └── assist.proto                    # [新增] 9 位临时协助码登记/解析/取消
├── shared/
│   └── remoteauth/
│       ├── grant.go                        # [修改] AccessLevel + GrantMode + GrantOrigin 替代 8 个细粒度 scope 字段
│       ├── pairing.go                      # [修改] 简化 PairingTicketClaims & PairingIssueOptions
│       ├── pairing_claim.go                # [修改] 保留离线 QR/MXP2，适配简化后 AccessLevel/GrantMode
│       ├── assist_code.go                  # [新增] 9 位协助短码规范化/生成/内存登记与过期清理
│       ├── handshake.go                    # [修改] 支持 CapabilityOpen / PairingOpen / AssistOpen 三种模式
│       ├── handshake_wire.go               # [修改] 新信封编解码（含 AssistPending / SessionCloseReason）
│       ├── access_store.go                 # [修改] 持久化 schema 升级 + ephemeral 内存表
│       └── store.go                        # [修改] 客户端本地 CredentialStore 适配新 Claims（不保存 ephemeral）
├── access/
│   ├── contract/
│   │   ├── access.go                       # [修改] 精简 ClientAccessScope -> AccessPolicy；增 ActiveSession & Assist 服务接口
│   │   └── remote.go                       # [修改] 删除废弃的 RemotePairStartRequest/Result/PairStart
│   ├── sessions/
│   │   ├── session_info.go                 # [修改] 携带 AccessLevel、GrantMode、ClientLabel、SessionID
│   │   ├── control.go                      # [新增] SessionControl 接口（CloseWithReason / SetViewOnly / Snapshot）
│   │   ├── registry.go                     # [修改] 演进为活动会话真值表（ListActive / SetViewOnly / Kick / ephemeral 自动撤权 / 订阅）
│   │   └── registry_test.go                # [修改] 覆盖即时踢线、动态降权、ephemeral 断线自动撤权
│   ├── assist/                             # [新增包] 远程协助编排与被控端同意状态机
│   │   ├── doc.go                          # [新增] 包边界说明
│   │   ├── broker.go                       # [新增] AssistBroker（创建/取消短码、等待被控端弹窗同意、签发 ephemeral grant）
│   │   ├── broker_test.go                  # [新增] 同意/仅观看/拒绝/超时/防重放单测
│   │   └── consent.go                      # [新增] ConsentRequest / ConsentDecision / ConsentPrompter 抽象
│   ├── remote/
│   │   └── session.go                      # [修改] 接入 AssistBroker；传递完整 RemoteSessionInfo（含 AccessLevel/GrantMode）
│   ├── runtime/
│   │   ├── access.go                       # [修改] 适配新 AccessPolicy；Revoke 带 AUTH_REVOKED 踢线；挂载 ActiveSessionService & AssistService
│   │   └── cloud.go                        # [修改] 删除废弃 PairStart stub；接入 AssistCode 上报到 Edge
│   ├── server/
│   │   ├── server.go                       # [修改] 接入 SessionControl、注册到 sessions.Registry、ephemeral 退出回调
│   │   ├── session.go                      # [修改] 增加 liveViewOnly 原子位、enforceAccessLevel()、发送带原因的 TypeSessionClose
│   │   ├── auth.go                         # [修改] 删 RemotePairStart；增 ActiveSession* 与 Assist* RPC 处理
│   │   ├── desktop.go                      # [修改] 联动 session.IsViewOnly() 强制锁死只读，动态降权立即调用 SetViewOnly(true)
│   │   └── router.go                       # [修改] 路由新 RPC，删 RemotePairStart，按 AccessLevel 统一拦截
│   ├── engine/
│   │   ├── adapter/
│   │   │   ├── peer/authorization.go       # [修改] Authenticate 接收通用 ChannelBinding（不再硬编码 DTLS 字符串）
│   │   │   └── assist/                     # [新增包] 协助方输入 9 位短码发起远程协助
│   │   │       ├── doc.go                  # [新增]
│   │   │       ├── resolver.go             # [新增] 解析 Cloud 短码或 LAN mDNS+PIN
│   │   │       ├── dialer.go               # [新增] AssistOpen 握手（等待被控端同意、禁止落盘、收到 AUTH_REVOKED 禁重连）
│   │   │       └── dialer_test.go          # [新增]
│   │   ├── binding/
│   │   │   ├── operations.go               # [修改] 删 EndpointShare 命令；增 Assist/ActiveSession/Consent 命令
│   │   │   └── enginehost/
│   │   │       ├── host.go                 # [修改] 删 pendingShares/ShareReceive；挂 Assist/HostOverlay
│   │   │       └── registry.go             # [修改] 删 ReceiveEndpointShare/CommitEndpointShare
│   │   └── runtime/
│   │       ├── pairing.go                  # [修改] 改为通用 ChannelBinding（支持 DTLS/TLS/QUIC），供 QR/Assist 复用
│   │       └── session_owner.go            # [修改] 识别 AUTH_REVOKED / EPHEMERAL_ENDED / HOST_DENIED 终态错误，阻止自动重连
│   └── docs/
│       ├── ACCESS_PAIRING_DESIGN.zh-CN.md  # [本文]
│       └── TRANSPORT_ARCHITECTURE.zh-CN.md # [修改] 补 CloseWithReason + 引用本文
├── api_mapping/
│   └── access_remote.go                    # [修改] 删 RemotePairStart 映射；改 AccessPolicy 映射；增 ActiveSession/Assist 映射
└── clients/
    ├── cli/
    │   ├── v3_access_command.go            # [修改] 精简 scope 展示；增 `anytty access sessions` / `kick` / `view-only`
    │   ├── v3_pair_command.go              # [修改] 适配 2×2 简化参数（--view-only / --ephemeral）
    │   ├── v3_assist_command.go            # [新增] `anytty assist host`（生成 9 位码 + 终端确认）与 `anytty assist join <CODE>`
    │   └── endpoint_command.go             # [修改] 移除 `newEndpointShareCommand` 注册
    └── flutter/lib/src/features/
        └── assist/                         # [新增] 协助码生成/输入、被控端同意弹窗、常驻悬浮控制条（暂停控制/一键断开+热键）；无登录页

anytty-cloud/                               # 私有仓库（不写入 anytty/）
└── cloud/
    └── edge/
        ├── assist_registry.go              # [新增] 内存有界 9 位协助码表（TTL 5-10min、限频、单次消费、防暴力枚举）
        └── assist_registry_test.go         # [新增]
```

### 2.2 精确删除清单（必须删除的废弃文件与废弃代码）

#### A. 直接删除整个文件（共 6 个文件 + 1 个空目录）

| 文件路径（相对 `anytty/`） | 删除原因 | 替代机制 | 必须同步清理的引用点 |
|---|---|---|---|
| `access/engine/adapter/share/session.go` | 旧的一次性 TLS config-only endpoint 分享，只传路由不传授权，且需手动开 41130 端口，体验割裂 | 离线 `MXP2` / 二维码 + 9 位协助码 | `access/engine/binding/enginehost/host.go`、`clients/cli/endpoint_share_command.go` |
| `access/engine/adapter/share/session_test.go` | 同上，对应单测 | 同上 | 随 `access/engine/adapter/share/` 目录一并删除 |
| `access/engine/endpoint/share.go` | `ClientEndpointShareBundleV1` 仅服务上述旧 share 路径 | `PairingBundle` / 协助码 | `access/engine/binding/enginehost/registry.go` |
| `access/engine/endpoint/share_test.go` | 同上，对应单测 | 同上 | 无其他引用 |
| `clients/cli/endpoint_share_command.go` | `anytty endpoint share / receive` 旧子命令 | `anytty assist` + `anytty pair` | `clients/cli/endpoint_command.go`（删 `newEndpointShareCommand(runtime)`） |
| `clients/cli/endpoint_share_command_test.go` | 同上，对应单测 | 同上 | 无其他引用 |

#### B. 精确删除文件内的废弃符号/字段（文件本身保留）

| 文件路径 | 删除内容 | 原因 |
|---|---|---|
| `proto/access/apipb/access_remote.proto` | `RemotePairStartCommand`、`RemotePairStartResult`（在 oneof/message 中改 `reserved`） | `access/runtime/cloud.go:268` 已永久返回 `ErrRemoteServiceUnavailable` |
| `proto/access/bindingpb/client_binding.proto` | `EndpointShareReceiveRequest/Result`、`EndpointShareCommitRequest/Result`、`EndpointSharePreview`、`EndpointShareRouteDiff`（标 `reserved`） | 随 `adapter/share` 整体下线 |
| `proto/access/remoteauthpb/remote_auth.proto` | `ClientEndpointShareBundleV1`、`ShareSessionOffer`；以及 `ClientAccessScope` 中 `terminal_id`、`machine_events_only`、`file_read_metadata`、`file_read_content`、`file_write_content`、`file_mutate`（升级为 `AccessPolicy`，旧字段号标 `reserved`） | 收敛为 2×2 极简模型，项目未发布直接升级 |
| `access/contract/remote.go` | `RemotePairStartRequest`、`RemotePairStartResult`、`RemoteService.PairStart` | 死代码清理 |
| `access/runtime/cloud.go` | `(*CloudControl).PairStart` 死 stub | 死代码清理 |
| `access/server/auth.go` & `access/server/router.go` | `CommandEnvelope_RemotePairStart` case | 死代码清理 |
| `api_mapping/access_remote.go` | `RemotePairStartRequestFromProto`、`RemotePairStartToProto`、细粒度文件 scope 映射函数 | 死代码清理，替换为 `AccessPolicy` 映射 |
| `access/engine/binding/operations.go` | `EndpointShareHost`、`startEndpointShareReceive`、`startEndpointShareCommit`、`runEndpointShare*` | 随 `adapter/share` 下线 |
| `access/engine/binding/enginehost/host.go` & `registry.go` & `registry_test.go` | `ShareReceive`、`pendingShares`、`ReceiveEndpointShare`、`CommitEndpointShare`、对应测试 | 随 `adapter/share` 下线 |
| `shared/remoteauth/grant.go` & `pairing.go` | `Scope` 中 6 个细粒度字段与 `pairingScopeFile*` / `pairingScopeMachineEvent` / `pairingScopeTerminal` 常量 | 替换为 `AccessLevel` + `GrantMode` |

> **不要误删**：`shared/remoteauth/store.go` 是桌面客户端的 `CredentialStore`（本地 0600 凭据库），**保留并演进**，不要删除。

---

## 3. Protobuf 契约设计

### 3.1 `proto/access/remoteauthpb/remote_auth.proto` 增量与简化

```protobuf
// 访问级别：仅保留真正有安全边界差异的两档。
enum AccessLevel {
  ACCESS_LEVEL_UNSPECIFIED = 0;
  // 完全访问：terminal / desktop / files / browser 统一放行（等同 OS 用户态控制权）。
  ACCESS_LEVEL_FULL = 1;
  // 仅观看：只允许桌面只读观看，禁键鼠输入、禁终端、禁文件、禁 browser proxy。
  ACCESS_LEVEL_VIEW_ONLY = 2;
}

// 授权生命周期模式。
enum GrantMode {
  GRANT_MODE_UNSPECIFIED = 0;
  // 持久配对：落盘保存，直到手动撤销或到期。
  GRANT_MODE_PERSISTENT = 1;
  // 一次性远程协助：仅内存有效、绑定单次会话，断线/超时/重启即自动作废。
  GRANT_MODE_EPHEMERAL = 2;
}

// 授权来源（审计与 UI 展示用，不改变运行时校验规则）。
enum GrantOrigin {
  GRANT_ORIGIN_UNSPECIFIED = 0;
  GRANT_ORIGIN_QR_CLAIM = 1;
  GRANT_ORIGIN_ASSIST_CODE = 2;
}

// 扩展通道绑定类型（对齐 TRANSPORT_ARCHITECTURE.zh-CN.md §7.8）。
enum ChannelBindingKind {
  CHANNEL_BINDING_KIND_UNSPECIFIED = 0;
  CHANNEL_BINDING_KIND_DIRECT_TLS = 1;
  CHANNEL_BINDING_KIND_DTLS = 2;
  CHANNEL_BINDING_KIND_LOCAL_UNIX = 3;
  CHANNEL_BINDING_KIND_QUIC_TLS_EXPORTER = 4;
  CHANNEL_BINDING_KIND_SSH_HOST_KEY = 5;
}

// 扩展客户端握手分支，防止跨状态机重放。
enum AuthOpenKind {
  AUTH_OPEN_KIND_UNSPECIFIED = 0;
  AUTH_OPEN_KIND_CAPABILITY = 1;
  AUTH_OPEN_KIND_PAIRING = 2;
  AUTH_OPEN_KIND_ASSIST = 3;
}

// 扩展错误码。
// 在原 AuthErrorCode 追加：
//   AUTH_ERROR_CODE_ASSIST_CODE_INVALID = 14;
//   AUTH_ERROR_CODE_ASSIST_HOST_DENIED = 15;
//   AUTH_ERROR_CODE_ASSIST_CONSENT_TIMEOUT = 16;

// 会话关闭原因码（随 TypeSessionClose 或 Session.CloseWithReason 发送）。
enum SessionCloseReason {
  SESSION_CLOSE_REASON_UNSPECIFIED = 0;
  SESSION_CLOSE_REASON_NORMAL = 1;
  SESSION_CLOSE_REASON_AUTH_REVOKED = 2;     // 宿主主动撤权/踢线 -> 客户端禁止自动重连
  SESSION_CLOSE_REASON_AUTH_EXPIRED = 3;     // Grant 到期 -> 客户端禁止自动重连
  SESSION_CLOSE_REASON_EPHEMERAL_ENDED = 4;  // 一次性协助结束 -> 客户端禁止重连并清空临时态
  SESSION_CLOSE_REASON_HOST_DENIED = 5;      // 宿主拒绝连接 -> 客户端禁止重连
}

// 极简授权策略（替代旧 8 字段 ClientAccessScope）。
message AccessPolicy {
  AccessLevel level = 1;
  GrantMode mode = 2;
  GrantOrigin origin = 3;
  // 仅允许本地 owner 显式授予持久管理员设备；ephemeral 模式严禁为 true。
  bool manage_access = 4;
}

// 入口 B：协助方凭 9 位协助码发起一次性远程协助。
message AssistOpen {
  string assist_code = 1;           // 规范化 9 位码（如 "842917304"）
  bytes client_public_key = 2;
  string client_label = 3;          // 展示在被控端弹窗里的协助者名称
  AccessLevel requested_level = 4;  // FULL 或 VIEW_ONLY；被控端可降级为 VIEW_ONLY
  bytes client_nonce = 5;
  bytes proof = 6;
  uint32 client_product = 7;
}

// 服务端在等待被控端点击弹窗确认时先回此帧，避免客户端误判握手超时。
message AssistPending {
  string request_id = 1;
  int64 wait_deadline_unix_nano = 2;
}

// AuthEnvelope.payload oneof 追加：
//   AssistOpen assist_open = 10;
//   AssistPending assist_pending = 11;
// 注：AssistOpen 被控端同意后，服务端直接回复 CapabilityAccepted（携带 ephemeral grant_id 与最终 AccessLevel），
//     同一条通道直接切换进入业务会话，无需二次重连！
```

### 3.2 `proto/access/apipb/access_remote.proto` 增量（宿主管理与悬浮条 RPC）

```protobuf
// 活动远程会话投影（供 CLI `anytty access sessions` 与桌面端常驻悬浮控制条展示）。
message ActiveRemoteSession {
  string session_id = 1;
  string grant_id = 2;
  string client_label = 3;
  string access_label = 4;
  anytty.remote.auth.v1.AccessLevel effective_level = 5; // 反映运行期是否被暂停为 VIEW_ONLY
  anytty.remote.auth.v1.GrantMode grant_mode = 6;
  anytty.remote.auth.v1.GrantOrigin origin = 7;
  int64 connected_at_unix_nano = 8;
  int64 expires_at_unix_nano = 9;
  bool desktop_active = 10;
}

message ActiveSessionListCommand {}
message ActiveSessionListResult { repeated ActiveRemoteSession sessions = 1; }

// 运行期一键“暂停控制 / 恢复控制”（不踢线）。
message ActiveSessionSetViewOnlyCommand {
  string session_id = 1;
  bool view_only = 2;
}
message ActiveSessionSetViewOnlyResult { ActiveRemoteSession session = 1; }

// 运行期一键“断开并撤权”（对 persistent 若 revoke_grant=true 同时持久化撤销；对 ephemeral 必然作废）。
message ActiveSessionKickCommand {
  string session_id = 1;
  bool revoke_grant = 2;
}
message ActiveSessionKickResult { bool revoked = 1; }

// 宿主生成 9 位远程协助短码。
message AssistCodeCreateCommand {
  int64 ttl_seconds = 1;                                 // 默认 300s，上限 600s
  anytty.remote.auth.v1.AccessLevel max_level = 2;       // 默认 FULL，可限制只允许 VIEW_ONLY
}
message AssistCodeCreateResult {
  string assist_code = 1;                                // 如 "842-917-304"
  int64 expires_at_unix_nano = 2;
  string lan_pin = 3;                                    // 无 Cloud 时纯局域网 mDNS 兜底短码
}

message AssistCodeCancelCommand { string assist_code = 1; }
message AssistCodeCancelResult {}

// 被控端弹窗待审批列表与审批决定。
message AssistConsentRequestView {
  string request_id = 1;
  string assist_code = 2;
  string client_label = 3;
  string subject_key_fingerprint = 4;
  anytty.remote.auth.v1.AccessLevel requested_level = 5;
  int64 expires_at_unix_nano = 6;
}
message AssistConsentListCommand {}
message AssistConsentListResult { repeated AssistConsentRequestView requests = 1; }

message AssistConsentDecideCommand {
  string request_id = 1;
  bool allow = 2;
  // allow=true 时生效：宿主可批准 FULL 或降级批准 VIEW_ONLY。
  anytty.remote.auth.v1.AccessLevel granted_level = 3;
}
message AssistConsentDecideResult { bool accepted = 1; }
```

### 3.3 `proto/cloud/v1/assist.proto`（新增，公开契约，实现在 `anytty-cloud`）

```protobuf
syntax = "proto3";
package anytty.cloud.v1;

import "cloud/v1/common.proto";
import "google/protobuf/timestamp.proto";

option go_package = "github.com/anytty/anytty/proto/cloud/v1;cloudv1";

// Daemon 向当前连接的 Edge 登记短期协助码映射（仅存 Edge 有界内存）。
message RegisterAssistCodeRequest {
  string assist_code = 1;
  string device_id = 2;
  bytes device_public_key = 3;
  google.protobuf.Timestamp expires_at = 4;
}
message RegisterAssistCodeResponse { EdgeLocator edge_locator = 1; }

message CancelAssistCodeRequest { string assist_code = 1; }
message CancelAssistCodeResponse {}

// 协助方输入 9 位码，经限频接口换取目标 Daemon 公开定位信息（无需登录账号，且不含任何权限）。
message ResolveAssistCodeRequest { string assist_code = 1; }
message ResolveAssistCodeResponse {
  string device_id = 1;
  bytes device_public_key = 2;
  string device_fingerprint = 3;
  EdgeLocator edge_locator = 4;
  google.protobuf.Timestamp expires_at = 5;
}

service AssistDirectoryService {
  rpc RegisterAssistCode(RegisterAssistCodeRequest) returns (RegisterAssistCodeResponse);
  rpc CancelAssistCode(CancelAssistCodeRequest) returns (CancelAssistCodeResponse);
  rpc ResolveAssistCode(ResolveAssistCodeRequest) returns (ResolveAssistCodeResponse);
}
```

---

## 4. 核心 Go 抽象接口与数据结构（可直接按签名实现）

### 4.1 `shared/remoteauth` 核心模型与接口

```go
package remoteauth

type AccessLevel string

const (
	AccessLevelFull     AccessLevel = "full"
	AccessLevelViewOnly AccessLevel = "view_only"
)

type GrantMode string

const (
	GrantModePersistent GrantMode = "persistent"
	GrantModeEphemeral  GrantMode = "ephemeral"
)

type GrantOrigin string

const (
	GrantOriginQRClaim    GrantOrigin = "qr_claim"
	GrantOriginAssistCode GrantOrigin = "assist_code"
)

// AccessPolicy 替代原 8 字段 Scope。
type AccessPolicy struct {
	Level        AccessLevel `json:"level"`
	Mode         GrantMode   `json:"mode"`
	Origin       GrantOrigin `json:"origin"`
	ManageAccess bool        `json:"manage_access,omitempty"`
}

func DefaultPersistentPolicy() AccessPolicy {
	return AccessPolicy{Level: AccessLevelFull, Mode: GrantModePersistent, Origin: GrantOriginQRClaim}
}

func (p AccessPolicy) Validate() error { /* ephemeral 不允许 ManageAccess=true；level/mode 必填 */ }

// Claims 更新：将原 Scope 字段替换为 Policy（Version 升级为 3）。
type Claims struct {
	Version                 uint32       `json:"version"`
	GrantID                 string       `json:"grant_id"`
	IssuerDeviceID          string       `json:"issuer_device_id"`
	IssuerDeviceFingerprint string       `json:"issuer_device_fingerprint"`
	SubjectKeyFingerprint   string       `json:"subject_key_fingerprint"`
	Policy                  AccessPolicy `json:"policy"`
	IssuedAt                time.Time    `json:"issued_at"`
	NotBefore               time.Time    `json:"not_before"`
	ExpiresAt               time.Time    `json:"expires_at"`
	RevocationID            string       `json:"revocation_id"`
	Nonce                   string       `json:"nonce"`
}

// AssistAuthorizer 由 access/assist.Broker 实现并注入 ServerHandshake。
type AssistAuthorizer interface {
	// Authorize 校验协助码有效 -> 推送 AssistPending -> 阻塞等待被控端点击弹窗同意或超时/取消。
	// 返回最终批准的 AccessLevel（可由 FULL 降级为 VIEW_ONLY）。
	Authorize(ctx context.Context, req AssistAuthorizeRequest, onPending func(requestID string, deadline time.Time) error) (AccessLevel, error)
}

type AssistAuthorizeRequest struct {
	AssistCode            string
	ClientLabel           string
	ClientPublicKey       ed25519.PublicKey
	SubjectKeyFingerprint string
	RequestedLevel        AccessLevel
}
```

### 4.2 `access/sessions` 活动会话与实时控制接口

```go
package sessions

type CloseReason uint8

const (
	CloseReasonNormal CloseReason = iota + 1
	CloseReasonAuthRevoked
	CloseReasonAuthExpired
	CloseReasonEphemeralEnded
	CloseReasonHostDenied
)

// RemoteSessionInfo 升级：携带极简策略与显示标签，供 access/server 强制执行。
type RemoteSessionInfo struct {
	SessionID   string
	GrantID     string
	PrincipalID string
	ClientLabel string
	AccessLabel string
	Level       remoteauth.AccessLevel
	Mode        remoteauth.GrantMode
	Origin      remoteauth.GrantOrigin
	Manage      bool
	ExpiresAt   time.Time
}

// SessionControl 是单条在线远程会话的控制句柄。
// 兼容当前单 Transport 和未来 TRANSPORT_ARCHITECTURE.zh-CN.md 的多流 Session。
type SessionControl interface {
	Info() RemoteSessionInfo
	EffectiveLevel() remoteauth.AccessLevel
	SetViewOnly(viewOnly bool) error
	CloseWithReason(reason CloseReason) error
}

// ActiveSessionEvent 用于通知桌面端常驻悬浮控制条（实时出现/更新/消失）。
type ActiveSessionEvent struct {
	Kind    string            // "connected" / "updated" / "disconnected"
	Session ActiveSessionView
}

// Registry 演进后的核心方法（取代旧 Track(grantID, transport.Transport, expiresAt)）：
//   Track(ctrl SessionControl, onEphemeralEnd func(grantID string)) (release func())
//   ListActive() []ActiveSessionView
//   SetViewOnly(sessionID string, viewOnly bool) (ActiveSessionView, error)
//   KickSession(sessionID string, reason CloseReason) (grantID string, ok bool)
//   CloseGrantWithReason(grantID string, reason CloseReason) int
//   Subscribe() (<-chan ActiveSessionEvent, func())
```

### 4.3 `access/assist` 远程协助编排接口

```go
package assist

type CreateCodeOptions struct {
	TTL      time.Duration
	MaxLevel remoteauth.AccessLevel
}

type IssuedAssistCode struct {
	Code      string    // 展示格式 "842-917-304"
	RawCode   string    // 规范化 "842917304"
	LANPin    string    // 纯内网兜底 6 位码
	MaxLevel  remoteauth.AccessLevel
	ExpiresAt time.Time
}

type PendingConsent struct {
	RequestID             string
	AssistCode            string
	ClientLabel           string
	SubjectKeyFingerprint string
	RequestedLevel        remoteauth.AccessLevel
	ExpiresAt             time.Time
}

// CloudAssistRegistrar 是可选的 Cloud Edge 协助码注册钩子；纯内网未登 Cloud 时为 nil。
type CloudAssistRegistrar interface {
	RegisterAssistCode(ctx context.Context, code string, expiresAt time.Time) error
	CancelAssistCode(ctx context.Context, code string) error
}

// Broker 实现 remoteauth.AssistAuthorizer 与 access/contract.AssistService。
type Broker interface {
	remoteauth.AssistAuthorizer
	CreateCode(ctx context.Context, opts CreateCodeOptions) (IssuedAssistCode, error)
	CancelCode(ctx context.Context, code string) error
	ListPending() []PendingConsent
	Decide(ctx context.Context, requestID string, allow bool, grantedLevel remoteauth.AccessLevel) error
	// SubscribePending 供桌面端弹出“有人请求远程协助”系统/应用弹窗。
	SubscribePending() (<-chan PendingConsent, func())
}
```

### 4.4 `access/contract/access.go` 演进后的服务接口

```go
package contract

// ClientAccessService 保留并精简为 AccessPolicy（移除 8 个细粒度 scope 字段）。
// 新增两个独立接口，挂在 access/server.AuthServices 上：

type ActiveSessionService interface {
	ListActive(ctx context.Context) ([]ActiveSessionRecord, error)
	SetViewOnly(ctx context.Context, sessionID string, viewOnly bool) (ActiveSessionRecord, error)
	// Kick 断开会话；若 revokeGrant=true 或会话本身是 ephemeral，同时持久化/内存撤销该 grant。
	Kick(ctx context.Context, sessionID string, revokeGrant bool) (revoked bool, err error)
}

type AssistService interface {
	CreateCode(ctx context.Context, ttl time.Duration, maxLevel remoteauth.AccessLevel) (AssistCodeRecord, error)
	CancelCode(ctx context.Context, code string) error
	ListPendingConsent(ctx context.Context) ([]PendingConsentRecord, error)
	DecideConsent(ctx context.Context, requestID string, allow bool, grantedLevel remoteauth.AccessLevel) error
}
```

### 4.5 `access/engine/adapter/assist` 客户端接口

```go
package assist

type ResolvedAssistTarget struct {
	DeviceID          string
	DevicePublicKey   ed25519.PublicKey
	DeviceFingerprint string
	Route             endpoint.AccessRoute
	ExpiresAt         time.Time
}

type CodeResolver interface {
	Resolve(ctx context.Context, code string) (ResolvedAssistTarget, error)
}

// AssistConnectOptions 控制协助方发起一次性会话（无需账号登录）。
type AssistConnectOptions struct {
	Code           string
	ClientLabel    string
	RequestedLevel remoteauth.AccessLevel
	// OnWaitingConsent 在收到 AssistPending 时回调 UI 显示“等待对方同意...”。
	OnWaitingConsent func(requestID string, deadline time.Time)
}

// AssistDialer 建立传输 -> 执行 AssistOpen 握手 -> 等待被控端同意 -> 直接返回 ReadyPeerSession。
// 严禁把临时会话写入 EndpointRegistry 或 CredentialStore；断线或收到 AUTH_REVOKED 不得自动重连。
type AssistDialer interface {
	Join(ctx context.Context, opts AssistConnectOptions) (clientruntime.ApplicationReadyPeerSession, error)
}
```

---

## 5. 关键运行时流程与撤权闭环

### 5.1 远程协助 + 撤权完整状态机

```text
[被控端 Host]                                         [协助方 Client（无登录）]
1. 点击“开启远程协助” / `anytty assist host`
   -> Broker 生成 9 位短码 (TTL 5min)
   -> (若 Daemon 已 enroll Cloud) Edge 登记短码映射
   -> (纯内网) mDNS 广播 + 6 位 PIN
                                                      2. 输入 9 位短码
                                                         -> ResolveAssistCode (Cloud 或 LAN)
                                                         -> 建链 (WebRTC/QUIC/Direct) 取 PeerBinding
                                                         -> 发送 AssistOpen{code, label, requested_level, proof}
3. ServerHandshake 验证短码 + ChannelBinding + proof
   -> 回复 AssistPending{request_id, deadline}   ---> 4. UI 展示“等待对方同意...”
   -> Broker 推送 PendingConsent 给宿主弹窗
5. 宿主弹窗点击：
   - [拒绝]       -> 回 CapabilityRejected(HOST_DENIED) + 关连 -> Client 提示已拒绝，不重连
   - [仅观看]     -> 签发 ephemeral + view_only Grant（仅内存）
   - [允许控制]   -> 签发 ephemeral + full Grant（仅内存）
   -> 回复 CapabilityAccepted，同连接直接进入业务 Session
   -> sessions.Registry.Track(ctrl, onEphemeralEnd)
   -> 桌面端顶部弹出【常驻悬浮控制条】

【会话活跃期 —— 三种撤权/降权触发】
- 触发 A：点悬浮条 [暂停控制]
  -> ActiveSessionSetViewOnly(sid, true)
  -> session.liveViewOnly = true + desktopResource.SetViewOnly(true) + releaseHeldInput()
  -> 画面继续，键鼠/终端/文件操作立即拦截返回 PERMISSION_DENIED

- 触发 B：点悬浮条 [断开并撤权] 或按下本地逃生热键 (Ctrl+Alt+Esc)
  -> ActiveSessionKick(sid, revoke=true)
  -> 发送 TypeSessionClose{reason=AUTH_REVOKED} + 关闭整条 Session（关全部流 + 停采集 + 释放键鼠）
  -> ephemeral Grant 立即从内存销毁
  -> Client 收到 AUTH_REVOKED -> 停止重连 + 清空临时态

- 触发 C：任意一方网络断线 / 关闭窗口 / Daemon 重启
  -> Session 退出触发 defer release() -> onEphemeralEnd(grantID) 立即作废 ephemeral Grant
  -> 协助方永远无法复用旧凭据重连
```

### 5.2 `access/server` 极简权限拦截点（仅 1 个函数）

在 `access/server/session.go` 新增统一检查：

```go
func (s *session) requireFullAccess() *routeError {
	if !s.isViewOnly() {
		return nil
	}
	return &routeError{apiError: &apipb.ApiError{
		Code:    apipb.ApiErrorCode_API_ERROR_CODE_PERMISSION_DENIED,
		Message: "session is currently in view-only mode",
	}}
}
```

- `session.isViewOnly()`：`s.info.Level == remoteauth.AccessLevelViewOnly || s.liveViewOnly.Load()`。
- **放行清单（`view_only` 允许）**：`TypeHello`、`TypeSessionClose`、`DesktopSessionOpen`（自动强制 `open.ViewOnly = true`）、`DesktopSessionClose`、`TypeDesktopReady`、`TypeDesktopControl`（仅允许 `clockSync`）。
- **拦截清单（`view_only` 一律调 `requireFullAccess()` 拒绝）**：`TypeDesktopInput`（除 `clockSync`）、`DesktopSessionControl(view_only=false)`、全部 Terminal / File / Storage / BrowserProxy / Auth 管理命令。

---

## 6. 与 `TRANSPORT_ARCHITECTURE.zh-CN.md` 的对接点

1. `TRANSPORT_ARCHITECTURE.zh-CN.md` §7.3 `Session` 新增 `CloseWithReason(reason CloseReason) error`；底层在发送 `TypeSessionClose(reason)` 后立即关闭全部 `MessageStream` 与 `MediaSession`（WebRTC 关 protocol+media DataChannel；QUIC 调 `conn.CloseWithError(appErrCode, reason)`，天然自带应用层关闭码）。
2. `access/engine/adapter/peer/authorization.go` 与 `access/engine/runtime/pairing.go` 去掉对 `DTLS` 字符串指纹的硬编码，统一消费 `Session.PeerBinding() (ChannelBinding, error)`。
3. 传输层重构（Phase 1–5）与本设计（Phase A–C）**互不阻塞**：
   - Phase A/B 直接在当前 `transport.Transport` 上即可落地（`SessionControl` 同时适配旧 `Transport` 和新 `Session`）；
   - 等传输层升级为多流 `Session` 时，只需让新 `Session` 实现 `SessionControl` 即可无缝承接全部撤权与降权语义。

---

## 7. 给执行模型的分阶段实施清单与验收门禁

### Phase A：清理死代码 + 2×2 极简模型收敛（零行为回归，独立 PR）
- **删除**：执行 §2.2 表 A（删除 `adapter/share`、`endpoint/share.go`、`endpoint_share_command.go` 共 6 个文件）和表 B（清理 `RemotePairStart*` 与 6 个细粒度 file/terminal/events scope 字段）。
- **修改**：更新 `remote_auth.proto`、`access_remote.proto`、`client_binding.proto` 并重新生成 pb；更新 `shared/remoteauth/{grant,pairing,pairing_claim,access_store,store}.go`、`access/contract/{access,remote}.go`、`access/runtime/{access,cloud}.go`、`api_mapping/access_remote.go`、`clients/cli/{v3_access_command,v3_pair_command,endpoint_command}.go`。
- **验收**：
  - `go test ./...` 全绿；
  - `go test ./access/engine/... ./access/remote/...` 依赖门禁测试全绿；
  - 现有 QR / `MXP2` 配对、连接、撤销 e2e 全通过。

### Phase B：活动会话控制 + `view_only` 强制执行 + `ephemeral` 即时撤权闭环（独立 PR）
- **新增/修改**：
  - `access/sessions/{control,registry,session_info}.go`（实现 `SessionControl`、`ListActive`、`SetViewOnly`、`KickSession`、`CloseReason`、ephemeral 断线自动撤权）；
  - `access/server/{server,session,desktop,auth,router}.go`（落地 `requireFullAccess()`、`liveViewOnly` 动态切换 + `releaseHeldInput()`、发送带 `SessionCloseReason` 的 `TypeSessionClose`）；
  - `access/engine/runtime/session_owner.go`（收到 `AUTH_REVOKED` / `EPHEMERAL_ENDED` / `HOST_DENIED` 禁止自动重连）；
  - `clients/cli/v3_access_command.go`（新增 `anytty access sessions` / `kick` / `view-only`）。
- **验收**：
  - 单测覆盖：`view_only` 拦截终端/文件/键鼠输入；运行期切 `view_only` 立即释放按住的按键；`ephemeral` 会话断开后二次重连被 `ErrGrantRevoked` 拒绝；`Kick` 后客户端 `SessionOwner` 不触发自动重连。

### Phase C：远程协助短码 + 被控端弹窗/悬浮条/逃生热键（独立 PR）
- **公开仓 `anytty/`**：
  - 新增 `proto/cloud/v1/assist.proto`、`access/assist/{doc,broker,consent}.go`、`access/engine/adapter/assist/{doc,resolver,dialer}.go`、`clients/cli/v3_assist_command.go`；
  - `shared/remoteauth/{assist_code,handshake,handshake_wire}.go` 与 `access/remote/session.go` 接入 `AssistOpen` / `AssistPending`；
  - Flutter / 桌面端 UI：协助码生成/输入页、被控端同意弹窗、常驻顶部悬浮条（`[暂停控制]` + `[断开并撤权]`）与本地逃生热键（`Ctrl+Alt+Esc`），**不加任何登录页**。
- **私有仓 `anytty-cloud/`**：
  - 新增 `cloud/edge/assist_registry.go`（有界内存 + TTL + 按 IP 限频防枚举 + 单次消费）。
- **验收**：
  - 端到端集成测试：9 位码发起 → 被控端收到 `AssistPending` → 批准 `VIEW_ONLY` → 键鼠被拒 → 断线后再次持旧凭据连接失败；
  - 在 `anytty-cloud` 跑通限频/防暴力枚举单测与 `go test ./...`、`npm test --workspace @anytty/cloud-web`、`npm run build`、`make doctor`。

---

## 8. Phase D（可选 Cloud 账号登录与同账号免扫码直连 — 进行中）

> **执行边界**：Phase A / B / C 已完成且不得回退；Phase D 仅推进共享 Go 引擎（`access/account`）+ CLI/TUI + `anytty-cloud` Controller/Edge（详细工作包、进度与 DoD 以 `access/docs/PHASE_D_WORKFLOW.zh-CN.md` 为准）。**桌面端 UI 明确暂缓，Flutter 手机 App 不做登录墙**。在 Phase D 全部收官前，**不并行启动 `TRANSPORT_ARCHITECTURE.zh-CN.md` 传输层大重构**。

1. **共享 Go 引擎 + `anytty cloud login`（Device Code 流程）**：
   - TUI/CLI 与未来桌面客户端共享 `access/account` / `access/engine`；参考 `gh auth login` / `tailscale up`，由 `anytty cloud login`（终端输出链接与确认码，在任意浏览器完成审批）保存可撤销会话，不采集或存储主账号密码；未来桌面端上线时直接复用同一套 Go 层。
2. **同账号免扫码直连（关键协议约束，避免二次连接返工）**：
   - 登录账号后，控制端拉取名下已 `enroll` 的设备并**合并进同一张设备列表**（不拆两个独立页面）。
   - **Edge 无状态放行（WP-D2d）**：首连自己名下的 Daemon 时，控制端持 Controller 签发的短期（≤5 分钟）`AccountDeviceAttestation` 请求 Edge `ClientGateway`；**严禁将用户账号 JWT 传给 Edge 或 Daemon**，Edge 仅使用已知 Controller 公钥本地无状态验签，确认目标 `daemon_id` 在线且属于同一 `account_id` 即放行本次信令建连。
   - **Daemon 首连必须一并返回 `CloudRouteGrant` + `CloudEdgeLocator`（WP-D2c/D2d）**：通道内完成 `AccountOpen` 握手后，Daemon 除签发持久 `CapabilityGrant`（`origin=account_attested`）外，**必须同步返回 Daemon 签名的 `CloudRouteGrant`、`CloudEdgeLocator` 及可用 Direct/LAN 路由投影**，由客户端原子写入本地 `CredentialStore`。
   - **签发一次后即回归本地零信任**：二次连接（无论走 Cloud 还是离线/LAN Direct）直接走标准 `CapabilityOpen` + `CloudRouteGrant`，不再反复申请 attestation；账号侧移除客户端设备时经 Edge 推送 `RevokeSubjectKey` 给在线 Daemon（离线 Daemon 上线补拉），全端实时踢线。
3. **严格边界**：
   - 所有客户端保持 **Local-First 无登录墙**，不登录也能 100% 使用本地/内网/协助码能力；
   - **Flutter 手机 App 默认不做登录**（未来如有需求仅作为设置页可选开关）；
   - 无界面服务器只做 `anytty cloud enroll`（单机设备证书），严禁在服务器上保存个人主账号 token。
4. **Cloud 降级语义（D2d/D4 必须覆盖）**：
   - `cloud status` 的 `quota_limited` / `subscription_inactive` / `degraded` 是**路由级状态**，不是设备级离线状态；同账号设备解析、TUI 列表和自动配对必须继续保留 LAN Direct、SSH 与本机入口。
   - Cloud 路由被配额拒绝时，控制端可以提示“Cloud 暂不可用”，但必须允许用户继续选择/直连 LAN 或 SSH；不得因此触发登录墙、停止本地 pool、重新生成 socket 或清除已保存的本地 Grant。
   - 验收测试至少覆盖：Cloud 返回 `quota_limited` 时，本地池仍为 running、LAN Direct/SSH 仍可连接、已保存的持久 Grant 仍可离线使用。
