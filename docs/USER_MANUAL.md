# RelayMesh v2.0.0 全平台图文使用手册

> **零 Electron · 100% 纯 Go 原生引擎 · 极简默认 + 专家模式 · 专属设备码 & 动态密钥零明文端到端校验 · 撤销授权秒级加密断链 · 远程输入法 / 双向剪贴板 / 实时系统音频同步**

---

## 目录

1. [产品全景与核心架构](#1-产品全景与核心架构)
2. [零信任远程控制安全机制](#2-零信任远程控制安全机制)
3. [快速上手：3 分钟完成首次安全远程控制](#3-快速上手3-分钟完成首次安全远程控制)
4. [Master 总控端操作详解](#4-master-总控端操作详解)
5. [RelayMesh Node 节点端操作详解](#5-relaymesh-node-节点端操作详解)
6. [远程桌面高级体验：输入法、剪贴板与音频同步](#6-远程桌面高级体验输入法剪贴板与音频同步)
7. [移动端适配（iPhone / iPad & Android）](#7-移动端适配iphone--ipad--android)
8. [专家模式与独立后台服务部署](#8-专家模式与独立后台服务部署)
9. [全平台正式发行包与安装清单（44 包）](#9-全平台正式发行包与安装清单44-包)
10. [常见问题与安全排障](#10-常见问题与安全排障)

---

## 1. 产品全景与核心架构

**RelayMesh v2.0.0** 是一套面向多设备远程桌面控制、远程命令行运维、安全代理通道与多应用调度的全平台分布式网络平台。系统在工程与分发层面严格拆分为 **两大完全独立的客户端套件**，并在桌面节点端实行 **UI 与后台服务双程序彻底分离**：

| 套件角色 | 核心职责 | 桌面端程序 | 移动端工程 | 发行目录 |
| :--- | :--- | :--- | :--- | :--- |
| **RelayMesh Master（总控端）** | 发现并管理所有在线节点、发起远程桌面/终端控制、调度隔离浏览器与多应用插件 | `RelayMesh.exe` + `relaymesh-local-daemon` + `relaymesh-relay-server` | `mobile/master-ios` · `mobile/master-android` | `release/master/`（22 包） |
| **RelayMesh Node（节点端）** | 部署在被控电脑/服务器/手机上，生成专属设备码与动态密钥、管控零信任授权开关、守护反向加密隧道 | `RelayMesh-Node-UI.exe`（纯界面） + `relaymesh-node-service.exe`（独立后台） | `mobile/node-ios` · `mobile/node-android` | `release/node/`（22 包） |

```mermaid
flowchart LR
    subgraph MasterSuite["Master 总控端（桌面 / iOS / Android）"]
        MUI["Master 控制界面<br/>极简模式 / 专家模式"]
        MLC["LocalCore 本地引擎<br/>HMAC-SHA256 握手 + Web Audio"]
    end

    subgraph CloudRelay["RelayMesh Relay 中继服务端"]
        RLY["单端口 TLS 1.3 多路复用<br/>仅转发密文，不存储明文动态密钥"]
    end

    subgraph NodeSuite["RelayMesh Node 节点端（双程序分离）"]
        NUI["RelayMesh-Node-UI<br/>设备码 / 动态密钥 / 紧急切断"]
        NSVC["relaymesh-node-service<br/>独立后台守护进程（关闭窗口不断链）"]
        NM["远控引擎<br/>抓屏 · IME · 剪贴板 · WASAPI 音频"]
    end

    MUI --> MLC
    MLC <-->|"TLS 1.3 + Yamux 反向隧道"| RLY
    RLY <-->|"TLS 1.3 + 证书指纹锁定"| NSVC
    NUI -.->|"热重载 node-config.json"| NSVC
    NSVC --- NM
```

> [!IMPORTANT]
> **全局更名与平滑迁移说明**：自 v2.0.0 起，原 `Exit` 端全面更名为 **`RelayMesh Node`（节点端）**。首次启动新版 `RelayMesh-Node-UI.exe` 或 `relaymesh-node-service.exe` 时，程序会自动检测并无损迁移旧版 `RelayMeshAgent\agent-config.json` 至 `RelayMeshNode\node-config.json`，无需重新配置中继地址与令牌。

---

## 2. 零信任远程控制安全机制

RelayMesh v2.0.0 在控制链路与身份认证层面执行最严格的零信任安全模型：

1. **所有高危远控默认关闭**：`内置远程桌面控制` 与 `内置远程命令行控制` 出厂默认为 **拒绝连接**，必须由节点端用户主动拨开授权开关。
2. **双因子连接凭证（专属永久设备码 + 动态随机密钥）**：
   - **专属设备码（9 位，`XXX XXX XXX`）**：永久绑定本机，持久化保存在 `node-config.json` 并实时同步到总控端；节点端可随时点击刷新按钮手动重置，旧设备码即刻失效。
   - **动态连接密钥（8 位防混淆随机字符）**：仅在节点端内存中以密码学随机数生成，**强制启用刷新策略**（支持 `每次会话结束后立即刷新`、`15 分钟`、`1 小时（推荐）`、`6 小时`、`24 小时`，**彻底禁止永久密码**）。
3. **密钥零明文端到端校验**：动态密钥绝不上传中继服务器、绝不落盘明文，连接时直接在加密 Yamux 流内部通过 HMAC-SHA256 挑战-响应完成校验；连续 5 次输入错误将自动强制轮换新密钥并锁定 60 秒。
4. **权限撤销 / 紧急切断秒级安全断链**：在远程控制进行过程中，节点端只要关闭授权开关或点击顶部红色「紧急切断」按钮，服务端会立刻下发加密 `revoked` 控制帧、取消会话上下文、强行关闭 Yamux 流并终止子进程/音频/剪贴板协程，总控端瞬间清空画面并进入锁定界面。

```mermaid
sequenceDiagram
    participant M as Master 总控端
    participant R as Relay 中继服务端
    participant N as RelayMesh Node 节点端

    M->>R: 1. 请求建立远程桌面流（按 9 位设备码定位节点）
    R->>N: 2. 通过 TLS 1.3 + Yamux 转发流握手（校验授权开关）
    N-->>M: 3. 下发 auth_challenge（随机 Nonce）
    Note over M,N: 动态密钥仅在端侧计算 HMAC-SHA256，绝不经过中继明文传输
    M->>N: 4. 提交 auth_response（设备码 + HMAC Proof）
    N-->>M: 5. 校验通过 auth_ok，开始传输高清画面 / IME / 剪贴板 / 音频
    Note over N: 用户关闭授权开关 或 点击「紧急切断」
    N-->>M: 6. 立即推送加密 revoked 控制帧并关闭流
    M->>M: 7. 瞬间清屏、停止音频回放并锁定窗口
    Note over N: 若策略为 after_session，自动生成全新 8 位随机密钥
```

---

## 3. 快速上手：3 分钟完成首次安全远程控制

### 第一步：在被控设备启动 RelayMesh Node 节点端

1. 双击运行 `dist/node/RelayMesh-Node-UI.exe`（与同目录独立后台程序 `relaymesh-node-service.exe` 配合工作）。
2. 在「快捷连接配置」中输入或粘贴中继地址与集群令牌（或导入 `relaymesh://` 快速加入链接），点击 **「一键上线接入」**。
3. 待状态显示 **「节点已在线 · 安全待命」** 后，界面中间即显示本机的 **9 位专属设备码** 与 **8 位动态连接密钥**（附实时强制刷新倒计时）。
4. 按需拨开 **「内置远程桌面控制」** 或 **「内置远程命令行控制」** 授权开关。

![RelayMesh Node 节点端极简模式完整界面](./images/07-node-simple-desktop.png)

### 第二步：在控制端打开 RelayMesh Master 发起连接

1. 双击运行 `dist/master/RelayMesh.exe`，确认顶部状态栏显示 **「中继已连接 · TLS 1.3 加密」**。
2. 两种方式任选其一：
   - **卡片直连**：在设备列表中找到目标节点（如 `Workstation-01 · 码 482 917 365`），点击亮起的 **「远程桌面」** 或 **「远程终端」** 按钮。
   - **设备码直连**：点击顶部紫色 **「设备码远程」** 按钮，直接输入任意在线节点的 9 位专属设备码。

![Master 总控端极简模式主界面](./images/01-master-simple-desktop.png)

### 第三步：核对双因子凭证并建立加密会话

在弹出的安全连接窗口中确认 9 位设备码，填入远端节点界面显示的 8 位动态连接密钥，点击 **「验证并连接桌面」**（或切换至「远程终端」）。

![Master 设备码与动态密钥双因子安全认证弹窗](./images/02-master-device-code-auth.png)

---

## 4. Master 总控端操作详解

### 4.1 极简默认模式（日常高频操作一屏直达）

- **顶部状态与快捷栏**：实时展示当前中继地址、TLS 1.3 加密状态与在线设备数，右侧提供 **「设备码远程」**、**「切换中继」**、**「+ 接入节点」** 三个核心动作。
- **双标签视图**：默认展示 **「设备列表」**（卡片式呈现系统类型、9 位专属设备码、实时 RTT 延迟、远程桌面/终端/隔离浏览器入口）；切换 **「应用服务」** 可查看中继同步的全部官方与自定义插件应用。
- **零信任状态提示**：若远端节点尚未开启远程桌面或终端授权，对应按钮保持灰显并明确提示 *“在远端 RelayMesh Node 打开授权开关后，此处远程控制即亮起”*。

### 4.2 远端撤权即时断链保护

当远端节点在控制中途撤销权限或点击「紧急切断」时，总控端远程窗口会在毫秒级时间内收到加密 `revoked` 信号，**立即清空屏幕画布、停止音频回放并显示安全断链提示**，避免任何残留画面泄露。

![Master 远端撤权即时安全断链保护屏](./images/04-master-remote-revoked.png)

---

## 5. RelayMesh Node 节点端操作详解

### 5.1 专属设备码与动态连接密钥卡片

- **专属设备码（永久）**：支持一键复制与右上角手动重置（带二次确认，防止误触），重置后无需重启服务，秒级同步至中继与总控端。
- **动态连接密钥**：支持隐藏/明文切换、一键复制、手动立即刷新，并实时显示距离下次强制刷新的剩余倒计时。
- **强制刷新策略下拉框（禁止永久密码）**：
  - `每次断开连接后立即刷新`（最高安全级别，一次一密）
  - `每 15 分钟强制刷新`
  - `每 1 小时强制刷新（推荐）`
  - `每 6 小时强制刷新`
  - `每 24 小时强制刷新`

### 5.2 活跃远控实时告警与「紧急切断」

只要有任何总控端正在操控本机，RelayMesh Node 界面最顶部会自动弹出醒目的脉冲红色警戒栏，实时提示当前加密远程会话数量。点击右侧 **「紧急切断」**（或直接关闭下方对应授权开关）即可瞬间安全断链并按策略轮换密钥。

![RelayMesh Node 正在被远控实时安全告警与紧急切断](./images/08-node-active-emergency-kill.png)

---

## 6. 远程桌面高级体验：输入法、剪贴板与音频同步

建立远程桌面会话后，顶部与底部内置一体化生产力工具栏，无需任何额外驱动或插件配置：

![Master 内置远程桌面实控界面（含中文输入法共享、双向剪贴板与实时音频同步）](./images/03-master-remote-desktop.png)

| 核心能力 | 交互位置与使用方式 | 底层纯 Go 实现原理 |
| :--- | :--- | :--- |
| **中文输入法共享（IME 直输）** | 在底部 **「输入法共享」** 输入框直接用本机中文输入法打字并回车或点击「发送」，无需切换远端系统输入法 | 前端监听 `compositionend` 提交完整 Unicode 文本经 `ime_commit` 帧发送；Windows 节点通过 Win32 `SendInput(KEYEVENTF_UNICODE)` 逐字直投（超过 48 字符自动无缝回退剪贴板粘贴） |
| **双向共享剪贴板** | 顶部 **「剪贴板」** 默认开启；本机复制后点 **「远程粘贴」** 可一键同步并触发远端 `Ctrl+V`；远端复制的文本也会自动同步回本机剪贴板 | 纯 Go Win32 `OpenClipboard` / `GetClipboardData(CF_UNICODETEXT)`（macOS/Linux 自动适配 `pbcopy`/`xclip`/`wl-copy`），配合 650ms 变化监听与回声抑制机制 |
| **实时系统音频同步** | 点击顶部 **「声音」** 按钮即切换为绿色 **「声音开」**，右侧展开实时音量滑块，可随时静音或微调音量 | Windows 节点采用纯 Go 零 CGo **WASAPI Loopback** 实时采集 24kHz 单声道 16-bit PCM（Linux 适配 PulseAudio/PipeWire），总控端通过 Web Audio API 低延迟抖动缓冲回放 |
| **画质 / 帧率 / 直连 RDP** | 顶部支持切换画质（省流/标准/高清）、帧率（2~15 FPS）、直触/触控板模式及一键呼起原生系统 RDP 隧道 | 动态下发 `config` 帧热调节 JPEG 压缩率与目标帧率，适应弱网移动网络与高速局域网 |

---

## 7. 移动端适配（iPhone / iPad & Android）

Master 总控端与 RelayMesh Node 节点端均提供 **完全独立的原生移动端工程**，支持手机/平板直接远控电脑、查看设备码与管理授权：

| 移动端对比 | Master 移动端（远程控制其他接入端） | RelayMesh Node 移动端（让手机接入网格） |
| :--- | :--- | :--- |
| **Android 工程** | `mobile/master-android`（`com.relaymesh.master`） | `mobile/node-android`（`com.relaymesh.node` + `NodeTunnelService` 前台守护） |
| **iOS / iPadOS 工程** | `mobile/master-ios`（SwiftUI + `WKWebView`） | `mobile/node-ios`（SwiftUI + `RelayMeshNodeCore.xcframework`） |
| **Go 核心库** | `mobile/mastercore`（内置本地代理与 WS 远控转发） | `mobile/nodecore`（内置设备码/动态密钥与屏幕推流接口） |
| **触控远程桌面** | 支持 **直触点击** 与 **虚拟触控板** 双模式、双指滚动、长按右键与快捷组合键栏 | 支持屏幕共享推流与随时一键切断远控 |

### 移动端实机响应式界面对比

| Master 总控端（iPhone 竖屏适配） | RelayMesh Node 节点端（Android 竖屏适配） |
| :---: | :---: |
| ![Master 移动端 iPhone 竖屏界面](./images/06-master-mobile-ios.png) | ![RelayMesh Node 移动端 Android 竖屏界面](./images/10-node-mobile-android.png) |

---

## 8. 专家模式与独立后台服务部署

日常用户使用默认「极简模式」即可完成 95% 的操作；需要复杂网络拓扑、独立本地端口映射、服务注册或实时日志排障时，点击右上角 **「专家模式」** 即可一键展开（随时可点击「返回极简」切回）。

### 8.1 Master 专家模式（通道总控台）

提供集群总下行/上行吞吐曲线、全节点延迟测速、全局 Kill Switch、单节点专属 SOCKS5/HTTP 本地端口绑定（如 `:20004`）、多应用插件中心、功能扩展 API 与中继拓扑诊断。

![Master 专家模式通道总控台](./images/05-master-expert-dashboard.png)

### 8.2 RelayMesh Node 专家模式（双程序分离与后台服务）

Node 桌面端严格采用 **展示与隧道彻底解耦** 的双进程设计：关闭 `RelayMesh-Node-UI.exe` 不会中断任何网络连接或远程会话，所有隧道均由无界面纯 Go 后台程序 `relaymesh-node-service.exe` 独立承载。

- **模式 A（系统后台服务 · Windows SCM / macOS launchd / Linux systemd）**：开机无感自启，适合服务器与纯代理/SSH 节点。
- **模式 B（免管理员独立后台进程 · 推荐桌面远控）**：运行在当前用户桌面会话，无需管理员权限，关闭 UI 后持续在线，且完整支持 Windows 实时桌面抓屏与键鼠控制。

![RelayMesh Node 专家模式后台服务与双程序分离架构](./images/09-node-expert-service.png)

---

## 9. 全平台正式发行包与安装清单（44 包）

所有发行包均为 `CGO_ENABLED=0` 零依赖最终正式版（零测试/调试入口），Master 与 Node 严格分目录构建并分别附带 `SHA256SUMS.txt` 完整性校验清单：

### Master 总控端套件（`release/master/` — 22 个正式包）

| 组件 | 覆盖平台与架构 | 构建脚本 / CI 流水线 |
| :--- | :--- | :--- |
| **Master 原生桌面端** (`RelayMesh-Master-Desktop`) | Windows `amd64` / `arm64`（约 4.5~4.9 MB，零 Electron） | `scripts/build-master.ps1` |
| **云端中继服务端** (`relaymesh-relay-server`) | 10 架构：Linux (`amd64`/`arm64`/`armv7`/`386`)、Windows (`amd64`/`arm64`)、macOS (`amd64`/`arm64`)、FreeBSD (`amd64`/`arm64`) | `.github/workflows/release-master.yml`（Tag `master-v*`） |
| **本地守护引擎** (`relaymesh-local-daemon`) | 10 架构（同上） | 同上 |

### RelayMesh Node 节点端套件（`release/node/` — 22 个正式包）

| 组件 | 覆盖平台与架构 | 构建脚本 / CI 流水线 |
| :--- | :--- | :--- |
| **Node 桌面完整包** (`RelayMesh-Node-Desktop-Bundle`) | Windows `amd64` / `arm64`（内含独立 `RelayMesh-Node-UI.exe` + `relaymesh-node-service.exe`） | `scripts/build-node.ps1` |
| **Node 独立控制面板** (`RelayMesh-Node-UI`) | Windows `amd64` / `arm64`（约 3.9~4.3 MB） | `.github/workflows/release-node.yml`（Tag `node-v*`） |
| **Node 独立后台服务** (`RelayMesh-Node-Service`) | 18 架构：Windows (`amd64`/`arm64`/`386`)、Linux (`amd64`/`arm64`/`armv7`/`armv6`/`386`/`riscv64`/`mips*`)、macOS (`amd64`/`arm64`)、FreeBSD (`amd64`/`arm64`)、OpenBSD (`amd64`) | 同上 |

---

## 10. 常见问题与安全排障

1. **为什么总控端看到设备在线，但「远程桌面」按钮是灰色的？**
   - 这是零信任默认拒绝机制。请在被控电脑的 `RelayMesh-Node-UI` 中开启 **「内置远程桌面控制」** 开关，策略会在 1 秒内实时热同步至总控端，按钮随即亮起。
2. **输入动态密钥提示错误或提示“已安全锁定 60 秒”？**
   - 动态密钥会按您设定的强制刷新策略自动轮换，或连续 5 次输错触发防暴力破解自动换密与 60 秒冷却。请在被控端 `RelayMesh-Node-UI` 查看最新生成的 8 位密钥（或点击密钥右上角刷新按钮手动换新）后重试。
3. **Windows 上开启了远程桌面，但看不到实时桌面画面？**
   - Windows 系统服务模式（Session 0）受操作系统安全隔离限制无法直接截取用户桌面。建议在 Node 专家模式的「后台服务」页使用 **模式 B（免管理员独立后台进程）** 或直接通过极简模式 **「一键上线接入」** 启动。
4. **如何安全停用一台已泄露设备码的节点？**
   - 直接在节点端点击专属设备码右上角的刷新按钮，确认后立即生成全新 9 位设备码；同时点击动态密钥刷新按钮或「紧急切断」，所有旧连接码立即彻底作废。
