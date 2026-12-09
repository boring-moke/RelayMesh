<div align="right">

🌐 Language: [English](README.md) · **简体中文** | [🚀 官网与托管云早鸟](https://boring-moke.github.io/RelayMesh/)

</div>

<div align="center">

# RelayMesh

### 6MB 纯 Go 单端口 `:33000` 免备案多设备控制与隔离浏览器网 · 主机主权 0.1s 紧急切断 · AI Agent 原生控制面

一款轻量、开源、零 Electron 臃肿的 **跨平台零信任远程运维、NAT 内网穿透中继与多设备研发联调平台**。  
支持 **Windows、macOS、Linux（18 种 CPU 架构）** 以及 **iPhone / iPad、Android**，用你自己的设备随时搭建私密、可控的多端远程协作与测试网络。

[![License: MIT](https://img.shields.io/badge/开源协议-MIT-blue.svg)](LICENSE)
[![纯 Go 零 Electron](https://img.shields.io/badge/核心体积-6MB%20纯%20Go%20零%20Electron-0EA5E9)](docs/ARCHITECTURE.md)
[![单端口 TLS 1.3](https://img.shields.io/badge/单端口免备案-TLS%201.3%20%3A33000-10B981)](docs/ARCHITECTURE.md)
[![AI 原生控制面](https://img.shields.io/badge/AI%20原生-MCP%20Server%20%2B%203分钟自动部署技能-8B5CF6)](skills/relaymesh-operator/README_ZH.md)

[☁️ 官方托管云早鸟（零买机）](https://boring-moke.github.io/RelayMesh/#pricing) · [🎬 观看 4 支宣传片](#-1-分钟看懂-relaymesh4-支高清宣传片展播) · [🤖 AI 3 分钟代装（推荐）](#-零基础首选让-ai-助手帮你-3-分钟一条龙装好) · [📱 真实界面一览](#-全端真实界面长什么样) · [🚀 60 秒自建部署](#-自己动手也很简单3-步直装官方现成包) · [📖 图文手册](#-完整图文宣传手册三种格式随手看) · [❓ 常见问题](#-新手最关心的-7-个常见问题)

</div>

> ☁️ **不想自己买服务器、配防火墙或管续费？**  
> 试试官方零运维托管中继 **[RelayMesh Cloud / 创始早鸟卡](https://boring-moke.github.io/RelayMesh/#pricing)**——10 秒获取专属加密接入链接，省去自购云主机与日常运维成本。

---

## ⚡ 为什么选择 RelayMesh？（三大不可替代的核心优势）

| 核心优势 | 你直接获得的工程与体验红利 |
| :--- | :--- |
| **1. 6MB 纯 Go 单端口 `:33000` 免备案多设备控制与隔离浏览器网** | 告别数百 MB 的 Electron 臃肿软件：单文件无头服务仅 ~6–8 MB、原生 Wails v2 桌面端轻快不卡顿；覆盖 **18 种 OS/CPU 架构**（x64/ARM64/ARMv7/RISC-V/MIPS/BSD）；云端只需放行 **1 个加密端口（`TCP 33000` 全 TLS 1.3）**，国内轻量云主机**无需 ICP 备案**即可用公网 IP 直连上线；内置统一 + 专属本地端口与**零 DNS 泄漏隔离浏览器**，多地区研发联调与多账号隔离环境互不串号。 |
| **2. 主机主权：默认拒绝 · 8 位动态轮换密钥 · 0.1s 紧急切断** | 彻底终结“远控软件被悄悄连入”的偷窥焦虑：远程桌面与终端出厂**默认完全拒绝**、**彻底取消永久静态密码**，采用 9 位专属设备码 + 8 位定时/用后即毁动态密钥（端到端 HMAC-SHA256 校验，绝不明文经过中继）；被控端界面与后台解耦（关窗不断链），一旦有人连入顶部即亮起**脉冲红条警示**，点一下 **「紧急切断」0.1 秒清屏锁死**。同时具备原生中文 IME 直输、双向剪贴板与 24kHz 系统音频同步。 |
| **3. AI Agent 原生控制面（`relaymesh-mcp` + `relaymesh-operator` 3 分钟自动买云部署）** | 为 AI 工程化时代原生设计：主控端暴露本地 `127.0.0.1:19800` OpenAPI 3.1 REST 接口、WebSocket 实时事件总线、零依赖 TypeScript / Python SDK 与原生 **MCP Server（[`sdk/mcp`](sdk/mcp/README.md)）**，让 AI 智能体安全调度设备与隔离环境；配套开源运维技能包 **[`skills/relaymesh-operator`](skills/relaymesh-operator/README_ZH.md)**，让 Claude Code / Antigravity / Cursor / Codex 在 **3 分钟内帮你比价买云、算预算、配免密 SSH、直装官方预编译包并跑通 7 项安全验收**。 |

---

## 🎬 1 分钟看懂 RelayMesh（4 支高清宣传片展播）

不想看长文字？先点开下面任意一支高清短片，1 分钟看懂 RelayMesh 如何帮你手机救场、流畅远控并把安全主动权牢牢握在自己手里（点击任意封面或下方按钮即可观看 / 下载 1080p MP4）：

| 🌟 主推 · 趣味短剧（A 版 · 真人实拍融合 Motion） | 🎨 同款短剧（B 版 · 纯代码骨骼动画剧场） |
| :---: | :---: |
| [![观看 A 版实拍融合趣味短剧](docs/images/cover-drama-a.jpg)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_A%E7%89%88_%E5%8D%B3%E6%A2%A6%E5%AE%9E%E6%8B%8D%E8%9E%8D%E5%90%88Motion.mp4) | [![观看 B 版纯代码骨骼动画短剧](docs/images/cover-drama-b.jpg)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_B%E7%89%88_%E7%BA%AF%E4%BB%A3%E7%A0%81%E9%AA%A8%E9%AA%BC%E8%A7%92%E8%89%B2%E5%8A%A8%E7%94%BB.mp4) |
| **《周五晚刚下火锅，甲方说 5 分钟不改完就解约？！》**（75 秒）<br/>[▶ 观看 / 下载 A 版实拍短剧 (MP4)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_A%E7%89%88_%E5%8D%B3%E6%A2%A6%E5%AE%9E%E6%8B%8D%E8%9E%8D%E5%90%88Motion.mp4) | **同款爆笑剧情 · 纯代码手绘骨骼动画版**（75 秒）<br/>[▶ 观看 / 下载 B 版动画短剧 (MP4)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_B%E7%89%88_%E7%BA%AF%E4%BB%A3%E7%A0%81%E9%AA%A8%E9%AA%BC%E8%A7%92%E8%89%B2%E5%8A%A8%E7%94%BB.mp4) |

| ✨ RelayMesh v2.0.0 全功能产品亮点宣传片 | 🎞️ 职场反转小剧场（纯界面动效精简版） |
| :---: | :---: |
| [![观看 v2.0.0 产品宣传片](docs/images/cover-promo-v2.jpg)](docs/RelayMesh_v2.0.0_%E4%BA%A7%E5%93%81%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) | [![观看全功能动效趣味短剧](docs/images/cover-drama-motion.jpg)](docs/RelayMesh_%E5%85%A8%E5%8A%9F%E8%83%BD%E8%B6%A3%E5%91%B3%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) |
| **60 秒快节奏总览全平台核心能力与安全升级**（60 秒）<br/>[▶ 观看 / 下载产品宣传片 (MP4)](docs/RelayMesh_v2.0.0_%E4%BA%A7%E5%93%81%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) | **聚焦真实产品界面演示：隔离浏览器、终端、桌面与秒断**（75 秒）<br/>[▶ 观看 / 下载界面动效短剧 (MP4)](docs/RelayMesh_%E5%85%A8%E5%8A%9F%E8%83%BD%E8%B6%A3%E5%91%B3%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) |

<details>
<summary><b>▶ 展开直接内嵌播放（适合支持 HTML5 视频预览的本地阅读器 / 浏览器）</b></summary>

#### 1. 趣味短剧 A 版（即梦实拍融合 Motion · 75s）
<video src="docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_A%E7%89%88_%E5%8D%B3%E6%A2%A6%E5%AE%9E%E6%8B%8D%E8%9E%8D%E5%90%88Motion.mp4" poster="docs/images/cover-drama-a.jpg" controls preload="metadata" width="100%"></video>

#### 2. 趣味短剧 B 版（纯代码骨骼动画剧场 · 75s）
<video src="docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_B%E7%89%88_%E7%BA%AF%E4%BB%A3%E7%A0%81%E9%AA%A8%E9%AA%BC%E8%A7%92%E8%89%B2%E5%8A%A8%E7%94%BB.mp4" poster="docs/images/cover-drama-b.jpg" controls preload="metadata" width="100%"></video>

#### 3. RelayMesh v2.0.0 产品亮点宣传片（60s）
<video src="docs/RelayMesh_v2.0.0_%E4%BA%A7%E5%93%81%E5%AE%A3%E4%BC%A0%E7%89%87.mp4" poster="docs/images/cover-promo-v2.jpg" controls preload="metadata" width="100%"></video>

#### 4. 全功能趣味短剧（界面动效精简版 · 75s）
<video src="docs/RelayMesh_%E5%85%A8%E5%8A%9F%E8%83%BD%E8%B6%A3%E5%91%B3%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87.mp4" poster="docs/images/cover-drama-motion.jpg" controls preload="metadata" width="100%"></video>

</details>

---

## 🤖 零基础首选：让 AI 助手帮你 3 分钟一条龙装好

**没买过云服务器？不会敲命令行？怕一不小心买错按量计费被扣天价流量费？**

我们打造了开箱即用的 **官方跨平台 AI 运维技能包**（[`skills/relaymesh-operator/`](skills/relaymesh-operator/README_ZH.md)），直接装进 **Antigravity、Claude Code、Codex CLI、Cursor、Windsurf、OpenClaw** 等任意主流 AI 智能体即可接管部署。

**全程直接使用 [`boring-moke/RelayMesh`](https://github.com/boring-moke/RelayMesh/releases) 官方预编译正式包（完全不用编译代码！）**，AI 助手会按 6 阶段严格交付：

| 阶段 | AI 助手自动帮你做什么？ | 为什么新手最放心？ |
| :---: | :--- | :--- |
| **1. 挑最便宜云主机** | 横评 **10 大国内外主流云厂商**：<br/>• **国内**：阿里云轻量、腾讯云 Lighthouse、华为云 Flexus L、火山引擎<br/>• **海外**：Hetzner、AWS Lightsail、Vultr、DigitalOcean、Oracle 免费层、Linode / RackNerd | 强锁**固定月流量包**，杜绝按量后付费账单刺客；仅用单加密端口（`TCP 33000`），**国内云主机无需 ICP 备案** |
| **2. 先算透明预算** | 按你的电脑/手机台数和使用频率，自动生成 **《月租 + 流量消耗预算确认表》** | **花掉第 1 分钱前必须等你点头回复确认**，绝不擅自扣款或乱开高配机器 |
| **3. 安全辅助开服** | 一步步带你选好系统镜像与规格；遇到账号登录、实名认证（KYC）、验证码或支付结算页时自动暂停交给你亲自操作 | 严格遵守隐私与安全边界，绝不碰你的密码、验证码与支付权限；你点完立即无缝接管 |
| **4. 免密登录与防火墙** | 自动生成独立 Ed25519 密钥并写入 `~/.ssh/config`（别名 `relaymesh-relay`），同步指导/放行单端口 `TCP 33000` | 配置完免密自动登录，以后重启、升级、查状态再也不用一遍遍输服务器密码 |
| **5. 全端现成包直装** | 一键装好云端中继站，并把你的 **Windows / macOS / Linux 电脑和 iPhone / Android 手机** 全部用官方预编译包安装并设好开机自启 | 强校验官方 `SHA256SUMS.txt`；**自动避开 Windows 远程桌面黑屏坑（Session 0）、macOS 权限坑、国内下载慢等 16 大新手坑** |
| **6. 7 项验收与交接** | 自动核验加密证书指纹、多端在线、远程桌面中文输入与声音、重启自启，并陪你亲测 **0.1 秒一键紧急切断** | 7 项全部变绿才算完工，最后给你一张**仅存本机的《安全交接卡》**（严禁上传 Git） |

### 1 分钟装进你的 AI 助手（复制即装）

下载或克隆本仓库后（或仅稀疏拉取技能目录：`git clone --depth 1 --filter=blob:none --sparse https://github.com/boring-moke/RelayMesh.git && cd RelayMesh && git sparse-checkout set skills/relaymesh-operator`），把 `skills/relaymesh-operator` 复制到对应技能目录即可生效（详见 [技能包完整安装说明](skills/relaymesh-operator/README_ZH.md)）：

<details open>
<summary><b>Windows (PowerShell) 一键复制安装</b></summary>

```powershell
# Antigravity（全局生效，推荐）
New-Item -ItemType Directory -Force "$HOME\.gemini\config\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.gemini\config\skills\relaymesh-operator"

# Claude Code（全局生效）
New-Item -ItemType Directory -Force "$HOME\.claude\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.claude\skills\relaymesh-operator"

# Codex CLI（全局生效）
New-Item -ItemType Directory -Force "$HOME\.codex\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.codex\skills\relaymesh-operator"

# Cursor / Windsurf / OpenClaw（当前工作区生效）
New-Item -ItemType Directory -Force ".agents\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" ".agents\skills\relaymesh-operator"
```

</details>

<details>
<summary><b>macOS / Linux (Bash / Zsh) 一键复制安装</b></summary>

```bash
# Antigravity（全局生效，推荐）
mkdir -p ~/.gemini/config/skills && cp -R skills/relaymesh-operator ~/.gemini/config/skills/relaymesh-operator

# Claude Code（全局生效）
mkdir -p ~/.claude/skills && cp -R skills/relaymesh-operator ~/.claude/skills/relaymesh-operator

# Codex CLI（全局生效）
mkdir -p ~/.codex/skills && cp -R skills/relaymesh-operator ~/.codex/skills/relaymesh-operator

# Cursor / Windsurf / OpenClaw（当前工作区生效）
mkdir -p .agents/skills && cp -R skills/relaymesh-operator .agents/skills/relaymesh-operator
```

</details>

### 装好后，直接把下面任意一句话发给你的 AI 助手：

- **场景 A（国内零基础，从零买最便宜服务器到全端跑通）**：
  > 「帮我挑一个最便宜的国内云服务器，先做好每月花费和流量预算表给我确认，再帮我配好免密登录，把 RelayMesh 中继和我的 Windows 办公机、iPhone 全部用官方现成安装包装好跑通！」
- **场景 B（海外低成本多端组网）**：
  > 「我想买一台最便宜的海外云主机部署 RelayMesh 中继，先给我对比预算防超支，确认后再帮我开通、配好免密 SSH，然后用官方预编译包把我的 Mac 笔记本（总控）和公司的 Linux 服务器 + Windows 台式机（被控）全部装好并做好远程桌面和自启验收！」
- **场景 C（手里已经有公网服务器，直接让 AI 接管装完）**：
  > 「我有一台 Ubuntu 云服务器（公网 IP `203.0.113.10`），帮我配好免密 SSH 登录和 33000 端口，用官方预编译包部署 RelayMesh v2.0.0 中继，把我的电脑和手机全部接入，并完成 7 项安全验收（含一键紧急断开测试）。」

<details>
<summary><b>📦 展开查看技能包内置的全部实战手册、7 份一键脚本与交付模板</b></summary>

| 分类 | 文件路径 | 核心内容 |
| :--- | :--- | :--- |
| **总控规范** | [`skills/relaymesh-operator/SKILL.md`](skills/relaymesh-operator/SKILL.md) | 6 阶段端到端交付状态机与 5 大防坑红线 |
| **云选型与预算** | [`references/cloud-providers-and-budget.md`](skills/relaymesh-operator/references/cloud-providers-and-budget.md) | 国内外 10 大主流云厂商最省钱套餐对比、防账单爆炸铁律与流量测算 |
| **全端安装手册** | [`references/client-deployment-playbook.md`](skills/relaymesh-operator/references/client-deployment-playbook.md) | 中继、Windows（防 Session 0 黑屏）、macOS、Linux、Android、iOS 预编译直装全攻略 |
| **排障与 7 项验收** | [`references/troubleshooting-and-acceptance.md`](skills/relaymesh-operator/references/troubleshooting-and-acceptance.md) | 16 大新手踩坑排错矩阵 + 7 项端到端安全实测门禁 |
| **免密 SSH 脚本** | [`setup-ssh-autologin.sh`](skills/relaymesh-operator/scripts/setup-ssh-autologin.sh) / [`setup-ssh-autologin.ps1`](skills/relaymesh-operator/scripts/setup-ssh-autologin.ps1) | 一键生成 Ed25519 密钥、写入 `~/.ssh/config` 并实测无交互登录 |
| **中继一键部署** | [`deploy-relay-remote.sh`](skills/relaymesh-operator/scripts/deploy-relay-remote.sh) | 远程预编译安装 `relaymesh-relay-server`、校哈希、开防火墙并提取指纹（默认 `boring-moke/RelayMesh`） |
| **节点一键安装** | [`install-node-linux.sh`](skills/relaymesh-operator/scripts/install-node-linux.sh) / [`install-node-windows.ps1`](skills/relaymesh-operator/scripts/install-node-windows.ps1) | 自动识架构下载预编译包、防黑屏用户态后台自启与零信任默认配置（默认 `boring-moke/RelayMesh`） |
| **验收探针脚本** | [`verify-deployment.sh`](skills/relaymesh-operator/scripts/verify-deployment.sh) / [`verify-deployment.ps1`](skills/relaymesh-operator/scripts/verify-deployment.ps1) | 自动探测 TLS 1.3 `:33000`、证书指纹钉扎、SSH 状态与出口连通性 |
| **预算与交接模板** | [`budget-estimate.md`](skills/relaymesh-operator/templates/budget-estimate.md) / [`handoff-card.md`](skills/relaymesh-operator/templates/handoff-card.md) | 消费前透明预算签核单 + 完工后本地安全交接卡片 |

</details>

---

## 💡 它能帮你解决哪些日常运维与开发痛点？

### 1. 出门在外突发急事，手机 / 笔记本随时安全救急
下班吃着火锅、出差在高铁上，突然要改公司电脑里的方案、导文件或重启内网测试服务？  
打开 RelayMesh 输入 **9 位专属设备码 + 8 位动态密钥**，几秒即可通过加密 NAT 穿透连回办公机——**高清流畅画面、本机中文输入法直输不乱码、剪贴板双向自动同步，连远端电脑里的视频和提示音都能实时传回耳机！**

### 2. 告别“偷窥焦虑”，主机最高控制权永远留在自己手里
传统远控记住一次固定密码即可随时静默连入，令人极度不安。RelayMesh 贯彻 **主机主权（Host Sovereignty）** 原则：
- **默认完全拒绝远控**：新装节点默认关闭远程桌面和命令行开关，只有电脑主人手动打开才允许接入。
- **彻底告别永久静态密码**：8 位动态连接密钥按你选的策略（每次用完即毁 / 15 分钟 / 1 小时 / 6 小时 / 24 小时）自动轮换，也可随时一键刷新；连错 5 次自动换密并锁定 60 秒。
- **正在被控一目了然，0.1 秒「紧急切断」**：只要有人接入操作，被控端顶部立刻亮起醒目脉冲红条。想立即收回权限？点击 **「紧急切断」**（或拨关授权开关），对方屏幕 **0.1 秒立刻清屏锁死，绝不留任何残留画面**。

### 3. 一台主控统筹多台主机，独立隔离浏览器互不串号
如果你同时运维多台不同机房的测试机、办公室电脑与个人笔记本，主控端一屏平铺管理全部在线状态。除了远程桌面和内置远程终端，还可以一键借用指定远端节点的网络打开 **零 DNS 泄漏独立隔离浏览器**，用来做跨区域研发联调、多环境 QA 验证或排查不同机房访问异常，Cookie 与会话彻底隔离、互不干扰。

### 4. 6MB 轻快不卡顿，关掉窗口后台照常稳连
告别动辄几百 MB 吃内存的 Electron 远控软件。RelayMesh 后台核心仅约 6–8 MB，点开即用；节点端实行 **UI 窗口与后台守护进程彻底解耦**——**平时随手把软件窗口叉掉，后台依然稳稳在线，不挡桌面、不打扰日常办公与研发工作**。

---

## 📱 全端真实界面长什么样？

| 打开主控端：所有在线电脑一目了然 | 点击远程控制：输入设备码与动态密钥验证 |
| :---: | :---: |
| ![总控端极简主视图](docs/images/01-master-simple-desktop.png) | ![双因子远控鉴权](docs/images/02-master-device-code-auth.png) |
| 默认极简模式，没有复杂参数，点一下按钮就能连接 | 9 位专属设备码 + 8 位动态密钥双重核验，用完作废 |

| 连上远程桌面：中文直输 · 剪贴板 · 声音同步 | 想随时叫停？点一下红色「紧急切断」立刻锁死 |
| :---: | :---: |
| ![内置高清远程桌面](docs/images/03-master-remote-desktop.png) | ![秒级安全切断](docs/images/04-master-remote-revoked.png) |
| 像坐在这台电脑前一样自然打字、粘贴并听见远端声音 | 被控端关闭授权后，主控端画面瞬间清空并安全断开 |

| 被控电脑端：设备码、动态密钥与授权开关一屏掌控 | 正在被控时：顶部红色醒目提示 + 一键紧急切断 |
| :---: | :---: |
| ![节点端极简视图](docs/images/07-node-simple-desktop.png) | ![一键紧急切断](docs/images/08-node-active-emergency-kill.png) |
| 哪项功能想开就开、不想用就关，关掉窗口后台照常在线 | 随时掌握当前连接状态，发现异常一键秒断 |

| iPhone / iPad 手机总控端（出门口袋救场） | Android 手机被控节点端（支持后台保活） |
| :---: | :---: |
| <img src="docs/images/06-master-mobile-ios.png" width="280" alt="iOS 手机总控端" /> | <img src="docs/images/10-node-mobile-android.png" width="280" alt="Android 手机节点端" /> |

> 想看实时流量曲线、多端口分配、日志排查或系统服务托管？随时点击右上角 **「专家模式」** 即可一键切换（预览：[总控端专家视图](docs/images/05-master-expert-dashboard.png) · [节点端后台服务视图](docs/images/09-node-expert-service.png)）。

---

## 🚀 自己动手也很简单：3 步直装官方现成包

> ☁️ **懒得买 VPS 和自己维护？** 也可以直接选择官方零运维托管云 **[RelayMesh Cloud / 创始早鸟卡](https://boring-moke.github.io/RelayMesh/#pricing)**，10 秒拿连接串即刻上线。

如果你偏好 100% 自主托管，也**完全不需要装开发环境、不需要编译代码**，直接到 [`boring-moke/RelayMesh` Releases](https://github.com/boring-moke/RelayMesh/releases) 下载对应系统的官方预编译安装包即可。

先花 10 秒认清 **3 个角色** 和 **该下载哪个安装包**：

| 你想在哪台设备用？ | 对应角色 | 去 [Releases](https://github.com/boring-moke/RelayMesh/releases) 下载哪个现成包？ |
| :--- | :--- | :--- |
| **云服务器（中转站）** | 中继站（Relay） | `relaymesh-relay-server-<版本>-linux-<架构>.tar.gz`（在 `master-v2.0.0` 发布页） |
| **你随身用来控制别人的电脑** | 主控端（Master 桌面） | `RelayMesh-Master-Desktop-<版本>-<系统>.zip`（在 `master-v2.0.0` 发布页） |
| **你随身用来控制别人的手机** | 主控端（Master 手机） | `RelayMesh-Master-Mobile-<版本>-android-universal.apk` / `.ipa` |
| **办公室 / 家里要被控制的电脑** | 节点端（Node 桌面套装） | `RelayMesh-Node-Desktop-Bundle-<版本>-<系统>.zip`（在 `node-v2.0.0` 发布页，含界面+后台） |
| **没有桌面的 Linux 云服务器 / 树莓派** | 节点端（Node 后台服务） | `RelayMesh-Node-Service-<版本>-linux-<架构>.tar.gz`（在 `node-v2.0.0` 发布页） |
| **需要接入的 Android / iOS 手机** | 节点端（Node 手机） | `RelayMesh-Node-Mobile-<版本>-android-universal.apk` / `.ipa` |

---

### 第 1 步：在全新云服务器上 10 秒启动专属中继站（零克隆直装）

确保云服务器防火墙放行了 **`TCP 33000`** 端口（只开这 1 个端口即可，国内轻量云无需 ICP 备案），在全新 Linux VPS 上直接复制执行下面 1 行命令——自动从 `boring-moke/RelayMesh` 下载官方预编译包、校验 `SHA256SUMS.txt`、生成高强度密钥、注册开机自启并打印证书指纹：

```bash
curl -fsSL https://raw.githubusercontent.com/boring-moke/RelayMesh/main/skills/relaymesh-operator/scripts/deploy-relay-remote.sh | sudo bash -s -- --cert-cn <你的公网IP或域名>
```

记下屏幕最后打印的 **一键连接串**（`relaymesh://connect?relay=...&token=...&pin=...`），后面给所有电脑和手机直接粘贴就能连！

<details>
<summary><b>备选方案：如果你习惯用 Docker Compose 启动中继</b></summary>

```bash
cp .env.example .env
# 打开 .env 填入你自己设置的连接密钥（RELAYMESH_TOKEN）与公网地址（RELAYMESH_CERT_CN）
docker compose --env-file .env -f deploy/docker/docker-compose.relay.yml up -d
# 查看启动日志，复制屏幕打印出的证书指纹（certSha256）
docker logs relaymesh-relay | grep certSha256
```

</details>

### 第 2 步：在要被控制的电脑 / 服务器 / 手机打开「节点端」

- **Windows / macOS 电脑**：解压 **节点端桌面套装** 后双击运行 **`RelayMesh-Node-UI`**（Windows 也可直接运行 [`install-node-windows.ps1`](skills/relaymesh-operator/scripts/install-node-windows.ps1) 自动从官方仓库安装并避开黑屏）。
- **连接并授权**：粘贴第 1 步的 **一键连接串**，看到显示 **「节点已在线」** 后：
  1. 记下屏幕上的 **9 位专属设备码** 和 **8 位动态连接密钥**；
  2. 按需要把下方的 **「内置远程桌面控制」** 或 **「内置远程命令行控制」** 开关拨到开启；
  3. 平时直接关掉窗口，后台会自动稳稳保持在线。
- **Linux 无桌面服务器**：运行 [`install-node-linux.sh`](skills/relaymesh-operator/scripts/install-node-linux.sh) 粘贴同一条一键连接串即可自动校验安装并注册开机自启。

### 第 3 步：在你的随身电脑或手机打开「主控端」开始远控

1. 打开 **主控端（`RelayMesh` 桌面版或手机 App）**，粘贴第 1 步的 **一键连接串**（或直接扫码导入）。
2. 所有在线设备会立刻平铺显示——点击目标电脑的 **「远程桌面」** 或顶部 **「设备码远程」**。
3. 输入第 2 步记下的 **9 位设备码 + 8 位动态密钥**，验证通过立刻开始高清操控！

---

## 📖 完整图文宣传手册（三种格式随手看）

仓库里准备了三种格式的完整说明书，适合自己慢慢看、打印或直接微信/飞书发给团队同事：

| 格式 | 适合场景 | 打开方式 |
| :--- | :--- | :--- |
| 📖 **Markdown 图文使用手册** | 在 GitHub 页面直接在线阅读 | [点击阅读 `docs/USER_MANUAL.md`](docs/USER_MANUAL.md) |
| 📄 **离线宣传手册（PDF）** | 打印、归档、发微信/飞书给同事传阅 | [点击打开 `docs/RelayMesh_图文使用手册.pdf`](docs/RelayMesh_%E5%9B%BE%E6%96%87%E4%BD%BF%E7%94%A8%E6%89%8B%E5%86%8C.pdf) |
| 🌐 **离线网页手册（HTML）** | 双击用浏览器离线看，支持深色/浅色一键切换 | [点击打开 `docs/RelayMesh_图文使用手册.html`](docs/RelayMesh_%E5%9B%BE%E6%96%87%E4%BD%BF%E7%94%A8%E6%89%8B%E5%86%8C.html) |

---

## ❓ 新手最关心的 7 个常见问题

**Q1：买一台云服务器做中继大概多少钱？会不会流量超标被扣大钱？**  
个人和家庭使用非常便宜：国内大厂（阿里云/腾讯云/华为云/火山引擎）入门固定流量包轻量主机通常每月几十元（新人首年常在 ¥38–¥99/年），海外如 Hetzner / AWS Lightsail / Vultr 约 3–5 美元/月，Oracle 甚至有永久免费层。只要选 **「固定流量包」套餐**（不要选纯按量后付费），绝不会出现天价账单；使用官方 [AI 运维技能包](skills/relaymesh-operator/README_ZH.md) 时，AI 会在你买机前先算好预算表给你确认。不想自己买机维护也可直接用 [RelayMesh Cloud 官方托管云](https://boring-moke.github.io/RelayMesh/#pricing)。

**Q2：我完全不懂服务器和命令，怎么让 AI 帮我把整套系统全部装好？**  
只需把本仓库里的 [`skills/relaymesh-operator/`](skills/relaymesh-operator/README_ZH.md) 复制到你的 AI 助手（Antigravity / Claude Code / Codex / Cursor 等），然后用大白话告诉它你的电脑和手机型号就行。遇到注册、实名或支付时它会交给你亲自点，其余选型、算预算、配免密 SSH、装中继和全端软件全部由它一步步自动完成。

**Q3：把被控电脑上的 RelayMesh Node 窗口叉掉了，是不是就会掉线？**  
不会。节点端的界面窗口和后台服务完全分离，关掉窗口后后台会自动保持在线，不占任务栏也不影响正常办公。

**Q4：Windows 被控电脑远程桌面怎么避免出现黑屏？**  
Windows 系统的后台服务运行在隔离的 Session 0 会话里，无法截取桌面画面。所以需要**远程桌面**的 Windows 电脑请直接运行桌面套装（或使用内置 [`install-node-windows.ps1`](skills/relaymesh-operator/scripts/install-node-windows.ps1) 脚本，会自动以当前桌面用户会话在后台守护运行），彻底杜绝黑屏。

**Q5：临时让同事远程帮我修电脑，事后他还能悄悄连进来吗？**  
完全不能。你有三重锁：① 把动态密钥策略设为 **每次断开后立即刷新**，他一断开密码立刻作废；② 随时点刷新换新密码，甚至直接换掉 9 位设备码；③ 用完把「允许远程桌面」开关关掉即可彻底拒绝一切连接。

**Q6：被控电脑上能看出来现在正被人远程操作吗？**  
能。只要有人连入，节点端顶部立刻亮起醒目的 **红色警示横幅**，点一下右侧 **「紧急切断」** 按钮，0.1 秒立刻切断连接并清空对方屏幕。

**Q7：手机上操作电脑屏幕会不会字太小、点不准？**  
手机总控端专门设计了两种手势模式：既能 **手指直接点按屏幕**，也能一键切到 **精准触控板模式**（像笔记本触摸板一样滑指针、点右键、双指滚动缩放），躺在床上或坐高铁都能顺手操作。

---

## 🛠️ 面向开发者与二次开发

如果你是开发者，想从源码编译、用 OpenAPI / SDK / MCP 做自动化集成，或者基于本项目的完整设计继续二次开发，请展开查看全部工程资料：

<details>
<summary><b>点击展开：架构文档、MCP 服务、AI 接口手册、SDK、原始提示词与一键打包命令</b></summary>

### 开发者与工程文档导航
| 文档 / 模块 | 说明 |
| :--- | :--- |
| [**官方 AI 一键代装技能包 (`relaymesh-operator`)**](skills/relaymesh-operator/README_ZH.md) | 可装入 Antigravity / Claude Code / Codex / Cursor 等 Agent 的完整运维交付技能与 7 份跨平台脚本 |
| [**原生 MCP Server (`sdk/mcp`)**](sdk/mcp/README.md) | 让 Claude / Cursor / AI Agent 直接安全编排节点列表、隔离浏览器、通道探测与紧急断链的 MCP 工具服务 |
| [**插件扩展与 TS / Python SDK**](sdk/README.md) | 本地控制面 OpenAPI 3.1 规范（[`sdk/openapi.yaml`](sdk/openapi.yaml)）、WebSocket 事件总线与零依赖客户端 SDK |
| [**系统架构与工程规范**](docs/ARCHITECTURE.md) | 双套件边界、单端口 TLS 1.3 + Yamux 复用协议设计与全目录源码说明 |
| [**AI Agent 机器操作手册**](docs/AI_AGENT_MANUAL.md) | 本地控制 API 契约、CLI 参数与自动化接入指南（另见 [`llms.txt`](llms.txt)） |
| [**项目制作过程原始提示词记录**](docs/DEVELOPMENT_PROMPTS.md) | 完整保留从 0 到 v2.0.0 的全部原始迭代提示词（已全面脱敏），可直接喂给 AI 助手继续迭代开发 |
| [**贡献指南**](CONTRIBUTING.md) · [**安全策略**](SECURITY.md) | 环境准备、单元测试门禁、脱敏检查清单与漏洞上报机制 |

### 本地核心测试与双套件一键构建
```bash
# 运行核心 Go 单元测试（需 Go 1.24+）
go vet ./...
go test -count=1 ./pkg/... ./internal/... ./mobile/... ./sdk/...
```

```powershell
# 构建套件 A（总控桌面端 + 中继服务端 + 本地无头代理 + 移动端前端）
.\scripts\build-master.ps1 -Version 2.0.0 -AllPlatforms

# 构建套件 B（节点桌面 UI + 多架构节点后台服务 + 移动端前端）
.\scripts\build-node.ps1 -Version 2.0.0 -AllPlatforms
```

</details>

---

## 🤝 社区、反馈与支持

- 💬 **功能讨论与经验交流**：[GitHub Discussions](https://github.com/boring-moke/RelayMesh/discussions)
- 🐛 **Bug 反馈与需求建议**：[GitHub Issues](https://github.com/boring-moke/RelayMesh/issues)
- ☁️ **免运维官方托管云 / 创始早鸟支持**：[RelayMesh Cloud & Early Bird](https://boring-moke.github.io/RelayMesh/#pricing)

---

## 📄 开源协议

本项目基于 [MIT License](LICENSE) 开源，欢迎个人与团队自由使用、反馈建议与参与共建。
