# AnyTTY 系统架构总览

本文描述当前 AnyTTY 公开仓库的稳定架构与模块分工。安全信任边界见 [SECURITY_BOUNDARY.md](SECURITY_BOUNDARY.md)，TUI 宿主与布局程序线协议见 [clients/tui/docs/PROTOCOL.zh-CN.md](../clients/tui/docs/PROTOCOL.zh-CN.md)。

## 1. 核心分层

```text
+-----------------------------------------------------------------------+
|  客户端表面（Clients）                                                 |
|  - CLI (`clients/cli`)                                                |
|  - TUI 宿主框架 (`clients/tui/cmd/tui2`) + 布局程序 (`v3shell`)       |
|  - 移动/桌面 App (`clients/flutter`)                                  |
+-----------------------------------+-----------------------------------+
                                    | 统一客户端引擎 (`access/engine`)
                                    v
+-----------------------------------------------------------------------+
|  统一传输层 (`shared/transport`)                                      |
|  - `transport.Session` + `streammux`（控制流 / 业务流隔离与半关闭）   |
|  - `MediaSession` + ATMF v2（桌面视频帧 + 48kHz Opus 系统音频）       |
|  - Direct LAN QUIC 默认优先（自动降级 WebRTC-TCP）、Local Unix、      |
|    SSH、可选托管 Relay                                                |
|  - `shared/remoteauth` 通道绑定鉴权（TLS / DTLS / SSH / Local）       |
+-----------------------------------+-----------------------------------+
                                    |
                                    v
+-----------------------------------------------------------------------+
|  设备端网关与服务（Host）                                             |
|  - `access/`：单一入口网关、能力路由、文件/存储、浏览器代理、桌面串流 |
|  - `pool/`：持久化 PTY 终端池、历史回滚与实时屏幕交付                 |
|  - `cmd/anytty-screen-capture*`：平台桌面采集与硬编码辅助进程         |
+-----------------------------------------------------------------------+
```

## 2. 模块职责

### 2.1 `access/`（设备端接入网关与客户端引擎）
- **服务端 (`access/server`, `access/accessrun`, `access/direct`, `access/desktop`)**：作为设备唯一对外接入面，终结加密传输会话，通过 `remoteauth` 校验设备身份与权限（`full` / `view_only`），并将请求路由到终端池、文件系统、本地私有存储、浏览器代理或桌面串流宿主。
- **客户端引擎 (`access/engine`)**：由 CLI、TUI 与 Flutter（通过原生 CGo/FFI 绑定）共享，负责端点配置、多路由选择（Local-First / Direct QUIC → WebRTC-TCP / SSH / 可选 Relay）与会话重连。

### 2.2 `pool/`（持久化终端池）
- 持有真实的本地 PTY 进程、`vterm` 虚拟终端状态、有界输出缓冲与持久化历史记录。
- 负责终端多客户端并发观察、单一 Resize Owner 租约管理，以及增量/全量画面交付（详见 [TERMINAL_DELIVERY.md](TERMINAL_DELIVERY.md)）。

### 2.3 统一传输与媒体层（`shared/transport`）
- **单轨 `Session` 抽象**：Local Unix、Direct QUIC、WebRTC DataChannel、TCP、SSH、WebSocket 均向上提供同一套 `transport.Session` 接口，实现控制流与终端/文件/代理资源流的慢流隔离。
- **Direct QUIC 优先 + WebRTC 兜底**：局域网直连默认优先建立 Direct QUIC（单连接复用控制流、终端流、桌面视频流与低延迟音频数据报，内置 RTT/交付率闭环码率控制）；当 UDP 受限时自动降级到 Direct WebRTC-TCP。
- **桌面串流与音频**：桌面视频与 48kHz 立体声 Opus 系统音频统一走 `MediaSession` + ATMF v2 帧协议，与具体底层传输解耦。

### 2.4 `clients/tui/`（宿主框架与布局程序分离）
- **`tui2`（宿主框架 / 合成器，`clients/tui/cmd/tui2`）**：接管宿主终端原始键盘/鼠标/粘贴与 ANSI 差量输出，维护端点连接与真实 PTY 状态，将上层 UI 树与终端内容合成为最终画面。
- **`v3shell`（安装名 `tui2-shell`，`clients/tui/examples/v3shell`）**：基于 `clients/tui/sdk/app` 编写的默认布局程序，负责 Workspace / Tab / 分屏（card 与 split-line）/ 浮窗 / 无边框全屏 Zoom / 各类弹窗与快捷键交互，通过 [PROTOCOL.zh-CN.md](../clients/tui/docs/PROTOCOL.zh-CN.md) 与宿主通信。

### 2.5 `clients/flutter/` & `clients/ui/`
- **Flutter App**：通过 `access/engine` 原生库直连设备端，提供终端、文件浏览、远程浏览器与低延迟远程桌面（含系统音频播放与自适应码率 HUD）。
- **共享 UI (`clients/ui`)**：`@anytty/ui` 共享 React/xterm 组件库（供托管 Cloud Web 控制台复用）。

## 3. 公开仓库边界

- 本仓库（`anytty`）仅包含用户设备端开源代码（CLI、TUI、Flutter、Web、设备端网关、终端池与公开协议定义）。
- 可选官方托管中继服务的服务端实现位于独立私有仓库；本仓库源码不依赖任何私有服务端包，由 `scripts/check-public-repository.mjs` 在 CI 中强制校验。
