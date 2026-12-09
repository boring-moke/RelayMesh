<div align="right">

🌐 Language: [English](README.md) · **简体中文** | [⬅️ 返回主仓库](../../README_ZH.md) | [☁️ 托管云早鸟](https://boring-moke.github.io/RelayMesh/#pricing)

</div>

# RelayMesh Operator Skill (`relaymesh-operator`)

> 让任意 AI Agent（**Antigravity / Claude Code / Codex CLI / Cursor / Windsurf / OpenClaw**）化身你的专属运维工程师，**全程零源码编译**，使用官方预编译正式包（默认直连 [`boring-moke/RelayMesh`](https://github.com/boring-moke/RelayMesh/releases)），手把手带你完成：**最便宜云服务器选型与透明预算 -> 账号辅助注册与免密 SSH -> 中继服务端一键上线 -> 全平台 Master/Node/手机端安装自启 -> 7 项端到端安全验收**。

> 💡 **不想自己买服务器或折腾运维？** 直接对比自建 VPS 与官方托管云方案：[RelayMesh Managed Cloud / 创始早鸟卡](https://boring-moke.github.io/RelayMesh/#pricing)。

---

## 核心亮点

- **零编译、纯官方预编译直装**：无需安装 Go、Node.js、pnpm 或编译工具链，内置脚本默认指向 `boring-moke/RelayMesh`（支持 `--repo` / `-Repo` 覆盖），全程强制校验官方 `SHA256SUMS.txt`。
- **先看预算、后花一分钱**：在开通任何云主机前，横评国内外 10 大云厂商并自动产出《月费 + 流量消耗预算表》，锁定固定流量包、警示按量带宽账单爆炸风险，经你明确确认才继续。
- **合规人工接管（HITL）**：绝不碰验证码、实名认证（KYC）或自动扣款，遇到登录/认证/支付页面优雅暂停交给你亲自完成，随后无缝接管全自动部署。
- **单端口全加密 + 主机主权零信任**：云端仅需开放 **1 个端口（`TCP 33000` 全 TLS 1.3，国内云主机无需 ICP 备案）**，全端开启证书指纹钉扎、防 Windows Session 0 远程桌面黑屏、8 位动态轮换密钥与 0.1 秒紧急一键断开验收。

---

## 1 分钟快速安装（按你使用的 AI 工具复制即装）

> **前提**：你已将 RelayMesh 仓库克隆或下载到本地目录（下文以当前目录位于仓库根目录、包含 `skills/relaymesh-operator` 为例）。  
> 如果你想直接从 GitHub 只拉取本技能目录，可先运行：
> ```bash
> git clone --depth 1 --filter=blob:none --sparse https://github.com/boring-moke/RelayMesh.git relaymesh-skill-tmp
> cd relaymesh-skill-tmp && git sparse-checkout set skills/relaymesh-operator
> ```

### 1. Antigravity

- **全局安装（推荐，所有工作区自动生效）**：`~/.gemini/config/skills/relaymesh-operator/`
- **仅当前项目生效**：`.agents/skills/relaymesh-operator/`

**macOS / Linux (Bash / Zsh)**：
```bash
# 全局安装（推荐）
mkdir -p ~/.gemini/config/skills
cp -R skills/relaymesh-operator ~/.gemini/config/skills/relaymesh-operator

# 或：仅安装到当前工作区
mkdir -p .agents/skills
cp -R skills/relaymesh-operator .agents/skills/relaymesh-operator
```

**Windows (PowerShell)**：
```powershell
# 全局安装（推荐）
New-Item -ItemType Directory -Force "$HOME\.gemini\config\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.gemini\config\skills\relaymesh-operator"

# 或：仅安装到当前工作区
New-Item -ItemType Directory -Force ".agents\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" ".agents\skills\relaymesh-operator"
```

---

### 2. Claude Code

- **全局安装（所有项目生效）**：`~/.claude/skills/relaymesh-operator/`
- **仅当前项目生效**：`.claude/skills/relaymesh-operator/`

**macOS / Linux (Bash / Zsh)**：
```bash
# 全局安装
mkdir -p ~/.claude/skills
cp -R skills/relaymesh-operator ~/.claude/skills/relaymesh-operator

# 或：仅安装到当前项目
mkdir -p .claude/skills
cp -R skills/relaymesh-operator .claude/skills/relaymesh-operator
```

**Windows (PowerShell)**：
```powershell
# 全局安装
New-Item -ItemType Directory -Force "$HOME\.claude\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.claude\skills\relaymesh-operator"

# 或：仅安装到当前项目
New-Item -ItemType Directory -Force ".claude\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" ".claude\skills\relaymesh-operator"
```

---

### 3. Codex CLI

- **全局安装**：`~/.codex/skills/relaymesh-operator/`

**macOS / Linux (Bash / Zsh)**：
```bash
mkdir -p ~/.codex/skills
cp -R skills/relaymesh-operator ~/.codex/skills/relaymesh-operator
```

**Windows (PowerShell)**：
```powershell
New-Item -ItemType Directory -Force "$HOME\.codex\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.codex\skills\relaymesh-operator"
```

---

### 4. Cursor / Windsurf / 通用 Agent Skills（OpenClaw 等）

- **项目工作区标准路径**：`.agents/skills/relaymesh-operator/`

**macOS / Linux (Bash / Zsh)**：
```bash
mkdir -p .agents/skills
cp -R skills/relaymesh-operator .agents/skills/relaymesh-operator
```

**Windows (PowerShell)**：
```powershell
New-Item -ItemType Directory -Force ".agents\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" ".agents\skills\relaymesh-operator"
```

> **安装验证**：确认目标目录下存在 `SKILL.md`（例如 `~/.gemini/config/skills/relaymesh-operator/SKILL.md`），重启或新建一次对话即可自动激活本 Skill。

---

## 装完立刻上手：3 条零基础示例提示词（直接复制发送）

### 场景 A：国内零基础从买最便宜云主机到全端跑通
> 帮我挑一个最便宜的国内云服务器，做好预算和免密登录，把 RelayMesh 中继和我的 Windows 办公机、iPhone 全部装好跑通！

### 场景 B：海外多端低成本部署（Mac 总控 + Linux 服务器 + Windows 台式机）
> 我想买一台最便宜的海外云主机部署 RelayMesh 中继，先给我做月费和流量预算对比，确认后再帮我开通、配好免密 SSH，然后用官方预编译包把我的 macOS 笔记本（总控端）和公司的 Linux 服务器 + Windows 台式机（被控节点）全部装好并做好远程桌面和自启验收！

### 场景 C：已有公网 VPS，直接一键部署中继 + 接入设备 + 7 项验收
> 我已经有一台 Ubuntu 云服务器，公网 IP 是 `203.0.113.10`（root 密码登录），请帮我配好免密 SSH 登录、确认 33000 端口放行，用官方预编译正式包部署 RelayMesh v2.0.0 中继，再帮我把 Windows 电脑和安卓手机接入跑通，并完成 7 项安全验收（含一键紧急断开测试）。

---

## 技能包结构一览

| 路径 | 角色说明 |
| :--- | :--- |
| [`SKILL.md`](SKILL.md) | 6 阶段端到端交付状态机与 5 大硬性红线（Agent 核心指令） |
| [`README.md`](README.md) · [`README_ZH.md`](README_ZH.md) | 跨 Agent 1 分钟安装与新手提示词（中英双语） |
| [`references/cloud-providers-and-budget.md`](references/cloud-providers-and-budget.md) | 国内外 10 大最低价固定流量包云厂商选型、防账单爆炸与流量测算 |
| [`references/client-deployment-playbook.md`](references/client-deployment-playbook.md) | Windows / macOS / Linux / Android / iOS 官方预编译包直装手册 |
| [`references/troubleshooting-and-acceptance.md`](references/troubleshooting-and-acceptance.md) | 16 大新手踩坑排错矩阵 + 7 项端到端安全实测验收门禁 |
| [`scripts/setup-ssh-autologin.sh`](scripts/setup-ssh-autologin.sh) / [`setup-ssh-autologin.ps1`](scripts/setup-ssh-autologin.ps1) | 幂等生成 Ed25519 密钥与 `~/.ssh/config` 免密登录 |
| [`scripts/deploy-relay-remote.sh`](scripts/deploy-relay-remote.sh) | 一键远端部署 `relaymesh-relay-server` + `systemd` + 防火墙 + TLS 指纹提取（默认 `boring-moke/RelayMesh`） |
| [`scripts/install-node-linux.sh`](scripts/install-node-linux.sh) / [`install-node-windows.ps1`](scripts/install-node-windows.ps1) | 自动识别架构校验下载 Node 包、零黑屏用户态后台自启与零信任默认配置（默认 `boring-moke/RelayMesh`） |
| [`scripts/verify-deployment.sh`](scripts/verify-deployment.sh) / [`verify-deployment.ps1`](scripts/verify-deployment.ps1) | 自动化端到端验收探针（TCP/TLS 1.3 指纹/SSH/SOCKS5h） |
| [`templates/budget-estimate.md`](templates/budget-estimate.md) / [`handoff-card.md`](templates/handoff-card.md) | 透明月费与流量预算签字单 + 最终本地安全交接卡 |

---

## 安全提醒

- **绝不把凭据写入 Git**：`RELAYMESH_TOKEN`、`certSha256`、9 位设备码、SSH 私钥以及填好的 `handoff-card.md` 仅保存在你本机安全目录或密码管理器中。
- **官方预编译包版本对应**：中继服务端与总控端来自 [`master-v<VER>`](https://github.com/boring-moke/RelayMesh/releases) Release；被控/接入节点端来自 [`node-v<VER>`](https://github.com/boring-moke/RelayMesh/releases) Release；安装前务必核对 `SHA256SUMS.txt`。
