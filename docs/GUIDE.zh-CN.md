# AnyTTY 完整使用与开发指南

> 本文覆盖当前版本 AnyTTY 的全部核心用法、网络接入方式、远程桌面、Web 端，以及本地构建、测试、提交与发版流程。所有命令与参数均以当前源码实测为准。

---

## 一、核心概念与产物一览

AnyTTY 采用**终端池 + 接入网关 + 多端客户端**分层架构（详见 [ARCHITECTURE.zh-CN.md](ARCHITECTURE.zh-CN.md)）：

- **`pool`（终端池）**：常驻在当前用户下的本地 PTY 托管进程。所有终端进程、滚动历史与屏幕状态都归 `pool` 持有，客户端断开或重启不会杀死终端。
- **`access`（接入网关）**：本机对外暴露的**唯一安全入口**，负责权限校验、配对/协助码、文件传输、桌面串流以及本地 Web 服务，并将终端请求转发给 `pool`。重启 `access` 不会影响正在运行的终端。
- **客户端**：CLI、TUI（`tui2` + `tui2-shell`）、Local Web 浏览器端、Flutter 移动/桌面 App。

### 发布与构建产物清单

| 产物 | 源码位置 | 作用 |
|---|---|---|
| `anytty` | `cmd/anytty` | 主二进制：集成了 CLI、`pool`、`access` 网关、Local Web 内嵌服务，直接运行即进入 TUI |
| `tui2` | `clients/tui/cmd/tui2` | TUI 宿主框架 / 合成器（接管终端输入、多端点连接、PTY 渲染），由 `anytty` 自动拉起 |
| `tui2-shell` | `clients/tui/examples/v3shell` | 默认 TUI 布局程序（Workspace / Tab / 分屏 / 浮窗 / Zoom / 弹窗与快捷键），由 `tui2` 自动拉起 |
| `anytty-access` | `access/cmd/anytty-access` | 独立网关二进制（与 `anytty access run` 同源，适合独立部署或脚本托管） |
| `anytty-screen-capture` | `cmd/anytty-screen-capture` | macOS ScreenCaptureKit 桌面视频 + 系统音频采集助手（`make desktop-helper` 生成到 `.artifacts/anytty-screen-capture`） |
| `anytty-screen-capture-windows` | `cmd/anytty-screen-capture-windows` | Windows 桌面采集助手 |
| `anytty-desktop-host` | `cmd/anytty-desktop-host` | 远程桌面独立开发调试宿主（`make desktop-host`） |
| Local Web 资源包 | `clients/web` → `access/localweb/web-dist.tar.gz` | 编译后以可复现压缩包内嵌到 `anytty` 二进制中的本机浏览器前端 |
| `@anytty/ui` | `clients/ui` | 共享 React + xterm UI 组件库（被 `clients/web` 与云端控制台复用） |
| Flutter App | `clients/flutter` | Android / iOS / 桌面客户端（通过 `access/engine` 原生 CGo/FFI 库直连设备） |

> 常规用户安装（`install.sh` / `install.ps1` / Homebrew / npm）默认会同时安装 **`anytty`、`tui2`、`tui2-shell`** 三个同级二进制文件及默认配置 `tui-v3.yaml`。

---

## 二、本机日常使用（CLI + TUI + 终端池）

### 1. 一键启动 TUI
直接运行：

```bash
anytty
```

首次运行会自动在后台拉起当前用户的 `pool` 和 `access`，然后启动 `tui2` + `tui2-shell` 进入看板界面。

### 2. 终端池与接入服务管理

```bash
# 查看/启停终端池
anytty pool status
anytty pool start
anytty pool stop
anytty pool restart
anytty pool doctor    # 检查 socket、状态目录与权限
anytty pool logs

# 查看/启停接入网关（不影响已运行的终端）
anytty access status
anytty access start
anytty access stop
anytty access restart
anytty access identity  # 查看本机 DeviceIdentity 指纹
```

### 3. 命令行直接操作终端与文件

```bash
# 终端生命周期（可加 --endpoint <id> 指定远端设备）
anytty new --name build -- bash
anytty ls
anytty attach <terminal-id>
anytty terminal send <terminal-id> "ls -la\n"
anytty terminal capture <terminal-id>
anytty kill <terminal-id>
anytty rm <terminal-id>

# 远端/本机文件操作
anytty file list /tmp --endpoint <id>
anytty file upload ./local.tar.gz /tmp/local.tar.gz --endpoint <id>
anytty file download /tmp/out.log ./out.log --endpoint <id>
```

### 4. TUI 核心快捷键速查

进入 `anytty` 后，底栏始终展示当前模式可用的快捷键（也支持鼠标直接点击）：

| 一级入口 | 模式 | 常用二级操作 |
|---|---|---|
| `Ctrl-P` | **PANE（窗格）** | `Ctrl-D` 竖分屏、`Ctrl-E` 横分屏、`z` 无边框全屏 Zoom、`h/l` 切焦点、`d` 分离、`r` 重连、`x` 关闭、`q` 杀进程并关闭 |
| `Ctrl-R` | **SIZE（尺寸与对齐）** | `h/l/k/j` 调分屏、`s` 锁定尺寸、`Space` 切布局、`=` 均分、`r` 重置、`m` 居中、`A/S/W/D` 平移 |
| `Ctrl-T` | **TAB（标签页）** | `c` 新建、`n/p` 切换、`1-9` 跳转、`r` **重命名当前 Tab**、`x` 关闭 |
| `Ctrl-W` | **WORKSPACE（工作区）** | `c` 新建、`n/p` 切换、`r` 重命名、`x` 删除、`t` 打开 Workbench 树（树内 `Ctrl-R` 重命名、`Ctrl-N` 新建） |
| `Ctrl-O` | **FLOAT（浮窗）** | `n` 新建、`o` 浮窗总览、`1-9` 呼出、`f` 选终端、`z` 隐藏、`x` 关闭 |
| `Ctrl-F` | **PICKER（终端选择器）** | `←/→` 切端点、`Shift+←/→` 按状态过滤、`^O` 端点列表、`^T` 标签过滤、`Enter` 附着、`Tab` 分屏附着、`^E` 重命名、`^K` 杀进程、`^X` 移除 |
| `Ctrl-Shift-C` | **COPY（复制与历史回滚）** | `PgUp/PgDn` 翻历史、`Space` 选区、`y` 复制、`/` 搜索、`g` 到最旧、`Esc` 退出搜索或退出复制模式 |
| `Ctrl-Shift-H` / `V` | **剪贴板** | 打开剪贴板历史分栏视图 / 直接粘贴系统剪贴板 |
| `Ctrl-G` | **SYSTEM（系统）** | `p` 终端池、`e` 端点连接管理、`w` Workbench 树、`o` 命令面板、`h/f` 显隐顶/底栏、`g` 日志、`?` 帮助、`q` 退出 |

> 提示：连续双击前缀键（如快速按两次 `Ctrl-P`）会把该控制键直接透传给当前终端里的应用（如 vim / bash）。

---

## 三、局域网直连（Direct LAN）怎么用

局域网直连默认优先建立 **Direct QUIC**（单连接复用控制流、终端流、文件流与桌面音视频流），当网络限制 UDP 时自动降级到 **Direct WebRTC-TCP**，无需任何第三方服务器。

### 第 1 步：在被控机（服务端）开启局域网监听

确保终端池已启动，然后用 `anytty access run`（或独立二进制 `anytty-access`）绑定局域网监听地址：

```bash
anytty pool start

# 监听所有网卡的 41120 端口（通配地址同时开启已配对设备的局域网发现）
anytty access run --route 0.0.0.0:41120
```

> 如需后台常驻并记录默认直连地址，也可先用 `anytty pool start --route 0.0.0.0:41120`，再配合 `systemd` / `launchd` 运行 `anytty access run --route 0.0.0.0:41120` 或 `anytty-access --route 0.0.0.0:41120`。

### 第 2 步：签发一次性配对凭证（服务端）

```bash
# 生成可直接复制到另一台电脑执行的配对命令
anytty pair create \
  --route direct \
  --direct-address 192.168.1.50:41120 \
  --label office-mac \
  --command

# 或者生成二维码图片给手机 Flutter App 扫码配对
anytty pair create \
  --route direct \
  --direct-address 192.168.1.50:41120 \
  --label office-mac \
  --qr-file /tmp/anytty-pair.png
```

常用可选安全参数：
- `--ephemeral`：一次性临时授权，断开或重启即销毁；
- `--grant-ttl 24h`：限制授权有效期；
- `--access-label laptop`：给本次授权命名，方便后续 `anytty access list` / `revoke` 审计。

### 第 3 步：在控制机（客户端）导入并连接

- **电脑端**：直接执行上一步输出的一键导入命令（底层为 `anytty pair import <claim-file>`），自动完成密钥交换、设备指纹绑定并写入 `~/.config/anytty/endpoints.yaml`。
- **手机端**：用 Flutter App 扫描 `--qr-file` 生成的二维码。
- **验证与使用**：

```bash
anytty endpoint list
anytty endpoint test office-mac
anytty ls --endpoint office-mac
anytty   # 进入 TUI 后按 Ctrl-F 用 ←/→ 切换到 office-mac
```

> 如果已有凭据、只需手动补充或修改直连路由，可使用：
> ```bash
> anytty endpoint add direct office-mac --direct-address 192.168.1.50:41120 --label "Office Mac"
> ```

---

## 四、SSH 怎么用

SSH 路由复用你本机的 OpenSSH 配置与密钥（支持 `~/.ssh/config` 别名和 `ProxyJump` 跳板机），通过 SSH 隧道把远端回环端口转发回本机，**远端机器不需要开放除 22 以外的任何端口**。

### 方式 A：通过配对生成 SSH 路由（推荐）

在远端机器上运行：

```bash
anytty pool start
anytty access run --route 127.0.0.1:41120
anytty pair create --route ssh --ssh-host my-server.example.com --command
```

把生成的导入命令复制到本机执行即可完成指纹固定与端点注册。

### 方式 B：直接手动添加 SSH 端点

```bash
anytty endpoint add ssh prod-box \
  --host 10.0.0.12 \
  --user ubuntu \
  --port 22 \
  --label "Prod Box"

# 如需经过跳板机：
anytty endpoint add ssh internal-box \
  --host 172.16.0.8 \
  --user ops \
  --proxy-jump bastion.example.com
```

测试与连接：

```bash
anytty endpoint test prod-box
anytty ls --endpoint prod-box
anytty   # TUI 中 Ctrl-F 切换到 prod-box
```

> 远端回环端口默认为 `--remote-signaling-address 127.0.0.1:41120` 与 `--remote-ice-tcp-address 127.0.0.1:41121`，如有自定义可同步传入。

---

## 五、Web 端怎么用

AnyTTY 有两类 Web 入口，职责完全分离：

### 1. Local Web（本机内嵌浏览器终端）
开源二进制 `anytty` 内置了完整的 React + xterm 网页端（仅绑定 IPv4 回环地址，默认不对局域网暴露）：

```bash
# 启动并自动打开默认浏览器（随机回环端口）
anytty web

# 指定固定端口、不自动弹浏览器，并启用交互式密码保护
anytty web --listen 127.0.0.1:8765 --password --no-open

# 查看当前状态 / 停止服务
anytty web status
anytty web stop
```

打开后即可在浏览器里访问本机终端池中的所有终端、新建/分屏终端以及浏览/上传下载文件。

> 安全提示：Local Web 设计为回环地址服务；若需从其他机器通过浏览器访问，建议用 SSH 端口转发（`ssh -L 8765:127.0.0.1:8765 user@host`）或受信任的 HTTPS 反向代理配合 `--password`。

### 2. Cloud Web（可选托管控制台）
托管账号登录、设备审批、设备列表与额度管理由云端控制台提供（通过 `anytty cloud login` 在浏览器确认授权）。

---

## 六、跨网打洞 / 中继（Cloud）与临时协助码（Assist）

当你不在同一局域网、又没有直连公网 IP 或 SSH 入口时，有两种跨网方式：

### 1. 长期跨网连接（Cloud P2P 打洞 + Relay 自动兜底）

**被控设备（无头服务器/家里电脑）注册设备身份**：
```bash
# 在云端控制台生成注册码 CODE 后，在被控机执行：
anytty cloud enroll <CODE>

# 查看在线状态、暂停或恢复托管接入
anytty cloud status
anytty cloud disable
anytty cloud enable
```

**控制端（个人电脑 CLI/TUI，可选登录）**：
```bash
# 通过浏览器 Device Code 确认登录（终端不碰密码）
anytty cloud login

# 查看账号下已注册的设备与中继额度
anytty cloud devices
anytty cloud usage

# 如需手工调整某台设备的打洞/中继策略：
anytty endpoint add cloud home-mac \
  --target-device-id <DEVICE_ID> \
  --relay auto        # 可选：auto（优先P2P打洞，失败走中继）| direct | relay_only | smart_route
```

> 退出账号 `anytty cloud logout` 不会影响本地、局域网 Direct、SSH 或已配对设备的使用。

### 2. 临时远程协助（9 位协助码，免配对）

适合临时帮人排查问题或临时共享屏幕/终端：

```bash
# 被协助方：生成 9 位临时协助码并打开实时审批控制台（默认 5 分钟有效，最长 10 分钟）
anytty assist host
# 仅允许观看桌面（禁止键鼠输入）：
anytty assist host --view-only --ttl 10m
# 脚本/非交互模式只打印协助码：
anytty assist host --print-only

# 协助方：输入 9 位码发起加入（需要被协助方在控制台点击/输入同意）
anytty assist join 123456789

# 非交互式审批命令（被协助方）：
anytty assist pending
anytty assist approve <request-id>
anytty assist deny <request-id>
```

### 3. 在线会话与权限治理（随时踢人 / 切只读 / 吊销）

```bash
anytty access sessions                    # 查看当前所有活跃远端连接
anytty access view-only <session-id>      # 临时暂停某会话的输入（只读）
anytty access kick <session-id>           # 立刻断开某会话
anytty access list                        # 列出全部已授权客户端
anytty access revoke <grant-id>           # 永久吊销某客户端授权
```

---

## 七、远程桌面（视频 + 48kHz Opus 系统音频）怎么用

远程桌面复用与终端相同的统一传输层（Direct QUIC 优先、自动降级 WebRTC-TCP，支持自适应码率与硬件编码 H.265/H.264）。

### 第 1 步：构建平台桌面采集助手

- **macOS（ScreenCaptureKit）**：
  ```bash
  make desktop-helper
  # 产物位置：.artifacts/anytty-screen-capture
  ```
  首次采集屏幕/系统音频/注入键鼠时，需在 macOS「系统设置 → 隐私与安全性」授予**屏幕录制**与**辅助功能**权限。
- **Windows**：构建 `cmd/anytty-screen-capture-windows`（CI 已自动校验）。

### 第 2 步：在 `access` 网关中启用桌面能力

```bash
anytty pool start
anytty access run \
  --route 0.0.0.0:41120 \
  --desktop-source screen \
  --desktop-codec auto \
  --desktop-fps 30 \
  --desktop-bitrate 8000 \
  --desktop-screen-helper .artifacts/anytty-screen-capture
```

常用桌面参数：
- `--desktop-source`：`screen`（原生采集助手）、`ffmpeg-screen` 或 `test`（测试画面，无需屏幕权限）；
- `--desktop-codec`：`auto`（优先 H.265，自动回退 H.264）、`h265`、`h264`；
- `--desktop-inject=false` 或 `--desktop-view-only`：强制所有桌面会话仅观看、禁止键鼠控制。

### 第 3 步：客户端连接远程桌面
完成配对（局域网 Direct / 跨网）后，在 **Flutter App** 中打开对应设备即可直接进入远程桌面（支持键鼠控制、48kHz 系统音频播放与实时码率/延迟 HUD）。

### 独立开发调试入口（无须配对，仅本机/内网调试用）

```bash
# 编译采集助手并启动带 Token 保护的 HTTP 信令调试宿主（默认 0.0.0.0:8787）
make desktop-host DESKTOP_SOURCE=screen DESKTOP_TOKEN=devtoken
```

---

## 八、开发、构建、测试、提交与发版流程

### 1. 环境要求
- **Go 1.26.7**（CLI / TUI / `pool` / `access` / 桌面宿主）
- **Node.js 24**（`clients/ui`、`clients/web` 与仓库检查脚本）
- **Flutter 3.47.2 / Dart 3.13.2 / Zig 0.16.0**（仅移动/桌面 App 构建需要）

### 2. 常用 `Makefile` 命令

```bash
# 1) 编译主二进制到 .artifacts/bin/anytty
make build

# 2) 同时编译本地开发用的三件套（anytty + tui2 + tui2-shell）
go build -trimpath -o ~/.local/bin/anytty ./cmd/anytty
go build -trimpath -o ~/.local/bin/tui2 ./clients/tui/cmd/tui2
go build -trimpath -o ~/.local/bin/tui2-shell ./clients/tui/examples/v3shell

# 3) 修改 clients/ui 或 clients/web 后，刷新内嵌 Local Web 资源包
make local-web-bundle

# 4) 跑全量测试与检查
make test            # 安装脚本测试 + 全仓 Go 测试
make test-clients    # @anytty/ui & @anytty/web 单测、typecheck、build + localwebbundle 校验
make public-check    # 开源边界、私密词、所有本地 Markdown 链接校验
make test-release    # 构建当前平台发布包并做冒烟验收

# 5) Android APK 构建与边界校验
make test-android

# 6) 静态死代码检查（推荐提交前跑一次）
staticcheck -checks=U1000 ./...
```

### 3. 提交与分仓规范
- **公开仓库（`anytty/`）**与**托管服务私有仓库**严格单向依赖：私有仓依赖公开仓，公开仓**禁止**引入私有包或泄露私有服务部署细节（`make public-check` 会强制校验）。
- 提交前建议核对清单：
  1. Go 改动：`go test ./...` 与 `staticcheck -checks=U1000 ./...`；
  2. TUI 改动：`go test -count=1 -race ./clients/tui/examples/v3shell/...` 及 `./access/conformance/...`；
  3. 前端改动：`make test-clients`；若改动影响 Local Web，先运行 `make local-web-bundle` 更新 [web-dist.tar.gz](../access/localweb/web-dist.tar.gz)；
  4. 文档改动：`make public-check` 确保无断链。
- 推荐按 Conventional Commits 风格提交（如 `feat(tui): ...`、`fix(access): ...`、`chore: ...`）。

### 4. 版本同步与构建发布产物

```bash
# 1) 修改根目录 VERSION 文件，然后同步版本号到各子包清单
make sync-version

# 2) 构建六平台压缩包（darwin/linux/windows × amd64/arm64）
#    每个压缩包含：anytty、tui2、tui2-shell、tui-v3.yaml、LICENSE、NOTICE、THIRD_PARTY_NOTICES.txt
make release

# 只构建当前平台用于快速验证：
ANYTTY_RELEASE_TARGETS="darwin/arm64" make release
```

完整发版验收步骤另见 [RELEASE_CHECKLIST.md](../RELEASE_CHECKLIST.md)。
