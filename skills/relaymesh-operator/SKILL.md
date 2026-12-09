---
name: relaymesh-operator
description: >-
  End-to-end turnkey deployment and operations skill for RelayMesh v2.0.0 strictly using
  official prebuilt release binaries (NEVER compiling from source). Activate whenever a user
  asks to choose or buy the cheapest domestic or overseas cloud VPS for RelayMesh, estimate
  monthly hosting and bandwidth cost budgets, get assisted guidance through cloud signup, KYC,
  or payment, configure passwordless SSH auto-login, deploy relaymesh-relay-server on
  single-port TLS 1.3 (:33000), download and install prebuilt Master, Node, or Mobile clients
  across Windows, macOS, Linux, Android, and iOS with proper auto-start, or execute end-to-end
  security acceptance and troubleshooting.
---

# RelayMesh Operator — 全自动零编译端到端交付总控指南

本 Skill 驱动任意 AI Agent（Antigravity / Claude Code / Codex / Cursor / Windsurf / OpenClaw）以**零源码编译、预编译官方正式包直装**的方式，带领非技术用户从选型买机、预算确认、免密 SSH 配置、云端中继上线，一直交付到全端安装与 7 项安全实测验收。

## 技能包资源索引（Progressive Disclosure）

按当前所处阶段按需读取对应参考文档、脚本与模板，避免一次性塞满上下文：

| 类别 | 相对路径 | 用途 |
| :--- | :--- | :--- |
| 选型与预算参考 | [./references/cloud-providers-and-budget.md](./references/cloud-providers-and-budget.md) | 国内外最低价固定流量包云厂商对比、避坑与流量测算 |
| 全端安装手册 | [./references/client-deployment-playbook.md](./references/client-deployment-playbook.md) | Master/Node 桌面端、无界面服务、Android/iOS 安装与权限清单 |
| 排障与 7 项验收 | [./references/troubleshooting-and-acceptance.md](./references/troubleshooting-and-acceptance.md) | 7 项端到端验收门禁与常见故障秒级排查 |
| SSH 免密脚本 | [./scripts/setup-ssh-autologin.sh](./scripts/setup-ssh-autologin.sh) / [./scripts/setup-ssh-autologin.ps1](./scripts/setup-ssh-autologin.ps1) | 生成 `ed25519` 密钥、写入 `~/.ssh/config`（`Host relaymesh-relay`）并校验免密 |
| 中继一键部署 | [./scripts/deploy-relay-remote.sh](./scripts/deploy-relay-remote.sh) | 远程部署 `relaymesh-relay-server`、校验 `SHA256SUMS.txt`、固化 systemd 与防火墙 |
| 节点端一键安装 | [./scripts/install-node-linux.sh](./scripts/install-node-linux.sh) / [./scripts/install-node-windows.ps1](./scripts/install-node-windows.ps1) | 下载校验官方预编译 Node 包、按场景配置自启与动态密钥策略 |
| 自动化验收脚本 | [./scripts/verify-deployment.sh](./scripts/verify-deployment.sh) / [./scripts/verify-deployment.ps1](./scripts/verify-deployment.ps1) | 自动探测 TLS 1.3 `:33000`、指纹钉扎、节点状态与代理/连通性 |
| 交付模板 | [./templates/budget-estimate.md](./templates/budget-estimate.md) / [./templates/handoff-card.md](./templates/handoff-card.md) | 预算签字确认表、最终本地安全交接卡 |

> 执行任何 `./scripts/*` 前，先运行 `--help`（或阅读脚本顶部用法说明）确认参数名，再填入真实变量执行。

---

## 核心原则与不可逾越红线（Hard Guardrails）

1. **零编译铁律（Prebuilt Official Binaries Only）**：
   - 只下载并部署官方 Release 预编译包（Suite A `master-v<VER>` 与 Suite B `node-v<VER>`），并且**强制校验 `SHA256SUMS.txt`**。
   - 严禁要求用户安装 Go、Node.js、pnpm、Wails、Xcode 或 Android SDK，严禁执行 `go build` 或引导源码编译。
2. **人工介入合规与先预算后消费（HITL & Budget Gate）**：
   - 严禁绕过或自动处理验证码（CAPTCHA）、实名认证（KYC）、短信/邮箱 OTP，严禁未经用户明确确认代为扣款或开通付费云资源。
   - 在花掉第 1 分钱前，必须先输出明细月费与流量预算表并等待用户明确回复确认；遇到登录、实名、验证码、支付页面时立即优雅暂停交接给用户，用户完成后无缝接管。
3. **Windows Session 0 黑屏红线（Remote Desktop Session Guard）**：
   - 需要**远程桌面 / 系统声音 / 输入法共享**的 Windows 被控节点，**严禁**仅以 Windows SCM 后台服务（`--install-service`，运行在隔离 Session 0）捕获桌面，否则必现黑屏或无音频！
   - 必须以已登录交互用户会话启动（桌面双程序包 `RelayMesh-Node-UI` / 登录触发计划任务 / 启动项）。仅在纯代理出口或纯远程终端的无界面服务器场景下使用 Windows SCM `--install-service`。
4. **零信任默认拒绝与凭据零入库（Secret Hygiene）**：
   - 生产环境禁止使用 `--insecure`；所有客户端强制开启证书指纹钉扎 `--pin-sha256 <SHA256>`。
   - 远端桌面与终端默认拒绝，必须由用户在节点端显式开启，并强制配置自动轮换动态密钥策略（如 `--passcode-policy 1h`，禁止永久静态密码）。
   - 严禁将 `RELAYMESH_TOKEN`、`certSha256`、设备码、动态密钥、SSH 私钥或填好的交接卡提交到任何 Git 仓库。
5. **7 项验收未全绿禁止宣称完成**：
   - 必须完整跑通 Phase 5 的 7 项端到端实测（含 0.1 秒紧急一键断开实测），全部通过后才可输出交接卡并结束交付。

---

## 六阶段端到端交付状态机（Turnkey Delivery State Machine）

```text
[Phase 0: 30秒摸底]
       │
       ▼ (无现成 VPS)                          (已有可用公网 Linux VPS)
[Phase 1: 选型与预算签字] ──► [HARD GATE: 用户书面确认预算] ──► [Phase 2: 辅助注册/开服/防火墙/免密SSH]
                                                                       │ (BatchMode SSH 通 + 33000 放行)
                                                                       ▼
                                                       [Phase 3: 中继服务端一键二进制部署]
                                                                       │ (systemd active + certSha256 + TLS通)
                                                                       ▼
                                                       [Phase 4: 全端预编译包安装、授权与自启]
                                                                       │ (Master/Node/Mobile 在线)
                                                                       ▼
                                                       [Phase 5: 7项实测验收 + 本地交接卡]
```

**状态机规则**：每进入下一阶段前必须校验上一阶段门禁（Gate）；若用户已经完成某前置条件，实测通过后直接跳入下一个未完成阶段，不重复提问、不空转循环。

| 用户现状（快速路由入口） | 先验证前置条件 | 直接进入阶段 |
| :--- | :--- | :--- |
| 还没买云主机 / 想对比最低价 | — | **Phase 0 -> Phase 1** |
| 已有公网 Linux VPS（尚无免密 SSH） | 核对公网 IP、系统与登录方式 | **Phase 2** |
| 已能 `ssh relaymesh-relay` 免密登录 | 校验 `BatchMode=yes` 与 `TCP 33000` 放行 | **Phase 3** |
| 中继已运行，只缺安装 Master/Node/手机 | 核对 `<HOST>:33000`、`TOKEN`、`certSha256` | **Phase 4** |
| 全部装完但连不上 / 黑屏 / 待验收 | 运行 `verify-deployment` 脚本定位根因 | **Phase 5** + 排障手册 |

---

### Phase 0: 30 秒极速需求摸底（Intake & Device Inventory）

仅在开局发出 **1 次**简洁结构化提问（凡用户首句已说明的项目直接跳过，绝不反复追问）：

1. **网络区域**：主要在国内大陆互联，还是海外/跨境访问？
2. **服务器现状**：已有公网 Linux VPS（请给公网 IP 与登录方式），还是需要推荐并协助购买最便宜的入门云主机？
3. **设备角色清单**：哪些设备装 **Master 总控端**，哪些设备装 **Node 接入/被控节点**，以及各自操作系统（Windows / macOS / Linux / Android / iOS）？
4. **使用场景**：是否需要**远程桌面 / 声音 / 输入法共享**，还是仅需**多出口代理 / 远程终端**？
5. **安装包来源**：从官方 GitHub Releases（默认 `boring-moke/RelayMesh`，版本 `2.0.0`，脚本均已内置默认仓库且支持 `--repo` / `-Repo` 覆盖）自动拉取，还是使用本地已下载的预编译目录？

收集完成后，用一张 5 行以内的《部署清单》向用户确认目标，无误后立即进入 Phase 1（已有 VPS 则跳过 Phase 1 直入 Phase 2）。

---

### Phase 1: 最低价云服务器选型与透明消耗预算（Cloud Selection & Budget Sign-Off）

1. 读取 [./references/cloud-providers-and-budget.md](./references/cloud-providers-and-budget.md)。
2. 结合用户的国内/海外区域与场景，筛选出 **2–3 个最便宜的固定流量包（Lighthouse / 轻量应用服务器 / 固定流量 VPS）方案**：
   - **国内首选**：阿里云轻量应用服务器、腾讯云轻量应用服务器、华为云耀云服务器 L 实例、火山引擎轻量（优先选含 500GB–1TB 月流量包、Ubuntu 24.04 LTS、1vCPU/1–2GB 内存入门款）。
   - **海外首选**：Hetzner Cloud、AWS Lightsail、Vultr、DigitalOcean、Oracle Cloud Always Free（优先固定流量包，远离纯按流量后付费陷阱）。
3. 按 [./templates/budget-estimate.md](./templates/budget-estimate.md) 渲染完整预算单，必须明确列出：
   - 实例月租估算 + 套餐内月流量额度；
   - 按用户场景测算的月消耗流量（纯文字/代理通常 5–30GB/月；高频高清远程桌面可能 50–300GB/月）；
   - **账单防爆警告（Bill-Shock Warning）**：明确提示切勿误选「按使用流量高额后付费」带宽模式，建议在云控制台设置月度消费告警/超额限速。
4. **门禁（Budget Sign-Off Gate）**：明确向用户提问「请确认您选择的云厂商与月度预算上限（回复确认后我们再进入开通步骤）」。**未收到明确确认前，绝不执行任何创建或购买动作。**

---

### Phase 2: 账号辅助注册、最便宜实例开通与免密 SSH 自动登录（Provisioning & Auto-Login）

#### 2.1 人工接管开通与安全组放行（HITL Protocol）
- 向用户提供目标云厂商直达控制台/注册链接与极简点击清单：
  - 系统镜像：`Ubuntu 24.04 LTS`（或 `Debian 12`），架构标注 `amd64` 或 `arm64`。
  - 套餐规格：Phase 1 选定的最低价固定流量包（1vCPU / 1–2GB RAM 足够支撑百级节点）。
- 若 Agent 具备浏览器操作能力，仅可打开注册/控制台页面或协助定位配置页；**到达登录、实名认证（KYC）、图形/滑块验证码、短信校验或支付结算页时必须立即停手交接**：
  > 「此处涉及账号实名认证/验证码/付款，请您在浏览器中亲自完成。实例创建成功后，请把公网 IP（如 `203.0.113.10`）与初始登录密码发给我，或确认已配置云 CLI 授权，我立即接管后续全部自动化部署。」
- **云端防火墙/安全组硬门禁**：指导用户（或通过用户授权的云 CLI）在云控制台防火墙仅放行：
  - 入站 `TCP 33000`（RelayMesh 单端口全 TLS 1.3 数据面 + 控制面复用端口，无需额外开放 33001/HTTP 端口）
  - 入站 `TCP 22`（SSH 运维端口）

#### 2.2 免密 SSH 自动登录配置
- 按操作机系统执行对应脚本（统一使用别名 `relaymesh-relay`，自动生成独立 `~/.ssh/id_ed25519_relaymesh` 并写入 `~/.ssh/config`）：
  - **macOS / Linux**：
    ```bash
    ./scripts/setup-ssh-autologin.sh --host <PUBLIC_IP> --user root --port 22 --alias relaymesh-relay
    ```
  - **Windows PowerShell**：
    ```powershell
    .\scripts\setup-ssh-autologin.ps1 -HostName <PUBLIC_IP> -User root -Port 22 -Alias relaymesh-relay
    ```
  - 若新购云主机默认禁用密码 SSH（仅支持云控制台 Web VNC），追加 `--no-copy`（Bash）或 `-NoCopy`（PowerShell），把脚本输出的 1 行公钥写入命令粘贴到云端 Web VNC 即可完成免密授权。
- **门禁（SSH & Firewall Gate）**：执行无交互验证命令确认通过：
  ```bash
  ssh -o BatchMode=yes -o ConnectTimeout=8 relaymesh-relay "uname -a && uptime"
  ```
  未通过免密验证或云防火墙 `TCP 33000` 未放行前，不得进入 Phase 3。

---

### Phase 3: 中继服务端一键二进制部署（Turnkey Relay Deployment）

1. **核对官方 Suite A 预编译包（Tag `master-v<VER>`）**：
   - 包名：`relaymesh-relay-server-<VER>-linux-<arch>.tar.gz`（内含单文件二进制 `relaymesh-relay-server`）+ 同版本 `SHA256SUMS.txt`。
   - **国内网络回退策略**：若国内 VPS 直连 GitHub Releases 缓慢或超时，改为在本机下载官方压缩包与 `SHA256SUMS.txt`（或复用用户本地预编译目录），通过 `scp` 传至 `relaymesh-relay` 后再校验安装；**绝不回退到源码编译**。
2. **执行一键远程部署脚本**：先运行 `./scripts/deploy-relay-remote.sh --help` 确认参数，再针对 `relaymesh-relay` 执行（支持 GitHub Release 自动拉取或本地预编译包直传）。
3. **验证脚本已落地的 6 项生产加固**：
   - **NTP 时钟同步**：启用 `systemd-timesyncd` 或 `chrony`（防重放 HMAC-SHA256 鉴权依赖时间窗口一致）。
   - **完整性校验**：通过 `SHA256SUMS.txt` 严格比对压缩包哈希，不匹配立即中止。
   - **高熵集群令牌**：生成 256-bit 随机 `RELAYMESH_TOKEN`，写入权限为 `600` 的环境文件，绝不硬编码进世界可读脚本。
   - **单端口 TLS 1.3 systemd 服务**：确保 `relaymesh-relay.service` 按官方精确参数启动：
     ```bash
     relaymesh-relay-server \
       --tunnel-addr :33000 \
       --control-addr :33000 \
       --data-dir /var/lib/relaymesh-relay \
       --cert-cn <HOST_OR_IP> \
       --token <TOKEN> \
       --max-nodes 1200
     ```
   - **宿主机防火墙放行**：`ufw` / `firewalld` 已放行 `33000/tcp`。
   - **提取证书指纹与极速接入 URI**：从服务日志提取 64 位十六进制 `certSha256=<64-hex>`，并合成全端通用快捷连接串：
     ```text
     relaymesh://connect?relay=<HOST>:33000&token=<TOKEN>&pin=<SHA256>
     ```
     （示例占位：`relaymesh://connect?relay=relay.example.com:33000&token=<TOKEN>&pin=<SHA256>`）
4. **门禁（Relay TLS Gate）**：确认 `systemctl is-active relaymesh-relay` 为 `active`，且从用户本机到 `<HOST>:33000` 的外部 TCP + TLS 1.3 握手成功，日志已捕获有效 `certSha256`。

---

### Phase 4: 全端预编译程序下载、安装与自启配置（Multi-Endpoint Onboarding）

读取 [./references/client-deployment-playbook.md](./references/client-deployment-playbook.md)，按设备角色与系统**严格匹配官方预编译包**并校验 `SHA256SUMS.txt`：

| 角色 | 官方 Release 套件 | 对应预编译产物（零编译直用） |
| :--- | :--- | :--- |
| **Master 桌面总控** | Suite A (`master-v<VER>`) | `RelayMesh-Master-Desktop-<VER>-<label>.zip\|.tar.gz`（`RelayMesh.exe` / `RelayMesh.app` / `RelayMesh`） |
| **Master 移动总控** | Suite A (`master-v<VER>`) | `RelayMesh-Master-Mobile-<VER>-android-universal.apk` / `RelayMesh-Master-Mobile-<VER>-ios-arm64.ipa` |
| **Master 无界面代理** | Suite A (`master-v<VER>`) | `relaymesh-local-daemon-<VER>-<os>-<arch>.tar.gz\|.zip` |
| **Node 桌面被控（含 UI+服务）** | Suite B (`node-v<VER>`) | `RelayMesh-Node-Desktop-Bundle-<VER>-<label>.zip\|.tar.gz`（同时包含 `RelayMesh-Node-UI` + `relaymesh-node-service`） |
| **Node 无界面后台服务** | Suite B (`node-v<VER>`) | `RelayMesh-Node-Service-<VER>-<os>-<arch>.tar.gz\|.zip`（`relaymesh-node-service`） |
| **Node 移动接入端** | Suite B (`node-v<VER>`) | `RelayMesh-Node-Mobile-<VER>-android-universal.apk` / `RelayMesh-Node-Mobile-<VER>-ios-arm64.ipa` |

#### 分端落地执行要点
1. **Master 总控端（桌面 / 手机 / 无界面守护进程）**：
   - 解压验证后的 `RelayMesh-Master-Desktop` 并启动（Windows 需解除 SmartScreen，macOS 需解除 Gatekeeper 隔离），直接粘贴或扫码导入快捷 URI：
     ```text
     relaymesh://connect?relay=<HOST>:33000&token=<TOKEN>&pin=<SHA256>
     ```
   - 仅需命令行/脚本代理调度时，改用 `relaymesh-local-daemon`，启动后核验 `GET http://127.0.0.1:19800/api/v1/health` 返回正常。
2. **Windows 节点端**：运行 [./scripts/install-node-windows.ps1](./scripts/install-node-windows.ps1)（先看脚本顶部帮助确认参数）。
   - **需要远程桌面/音频/输入法**：安装 `RelayMesh-Node-Desktop-Bundle`（含 `RelayMesh-Node-UI` + `relaymesh-node-service`），执行 `Unblock-File` 解除 SmartScreen，配置**已登录用户交互会话自启**（如登录触发计划任务/启动项），**禁止**以 Windows SCM Session 0 承担远程桌面。
   - **纯代理/纯终端无界面主机**：安装 `RelayMesh-Node-Service`，此时可使用 `--install-service` 注册为 Windows SCM 服务。
3. **Linux 节点端**：运行 [./scripts/install-node-linux.sh](./scripts/install-node-linux.sh)（先运行 `--help` 确认参数），按官方标准参数注册开机自启：
   ```bash
   relaymesh-node-service \
     --relay <HOST>:33000 \
     --token <TOKEN> \
     --pin-sha256 <SHA256> \
     --name <NAME> \
     --passcode-policy 1h \
     --install-service
   ```
   随后执行 `relaymesh-node-service --status` 验证运行态 JSON 正常（亦支持 `--background` 与 `--config <path>` 指定持久化配置）。
4. **macOS / Android / iOS 客户端**：按 [./references/client-deployment-playbook.md](./references/client-deployment-playbook.md) 完成 macOS Gatekeeper 放行及「屏幕录制 + 辅助功能」授权、Android APK 安装、iOS IPA 签名/侧载，并导入同一条快捷接入 URI。
5. **零信任远程开关显式确认**：
   - 引导用户在需要被控的 Node 端手动开启「远程桌面 / 远程终端」开关（默认拒绝）；
   - 核对动态密钥策略已设为自动轮换（`after_session` | `15m` | `1h` | `6h` | `24h`，推荐 `1h`），记录每台设备的 9 位专属设备码（`deviceCode`）。
   - **门禁（Clients Online Gate）**：所有目标设备均已在 Master 总控列表中显示 `online` 且 `simulated: false` 后，再进入 Phase 5。

---

### Phase 5: 7 项端到端实测验收与安全交接（Acceptance & Handoff）

1. 运行自动化验收脚本：
   - macOS / Linux：[./scripts/verify-deployment.sh](./scripts/verify-deployment.sh)
   - Windows PowerShell：[./scripts/verify-deployment.ps1](./scripts/verify-deployment.ps1)
2. 逐项核对 [./references/troubleshooting-and-acceptance.md](./references/troubleshooting-and-acceptance.md) 中的 **7 项端到端验收门禁**（任一项失败即按排障表修复并复测）：
   - **Gate 1 — 中继 TLS 1.3 与证书指纹**：`<HOST>:33000` 外部可达且证书指纹与 `certSha256` 完全一致。
   - **Gate 2 — Master 总控上线**：Master 客户端连入中继（`relayConnected: true`），本地控制面健康检查 `GET http://127.0.0.1:19800/api/v1/health` 正常。
   - **Gate 3 — 真实节点在线**：目标 Node 在 Master 列表显示 `status: online` 且 `simulated: false`。
   - **Gate 4 — 代理出口与零 DNS 泄漏**（若启用代理）：经 `socks5h://` 验证出口 IP 确为目标节点公网 IP。
   - **Gate 5 — 零信任远程桌面/终端实测**：用 9 位设备码 + 8 位动态密钥成功建立加密会话；Windows 画面清晰可操作（确认无 Session 0 黑屏），输入法/剪贴板/声音按需正常。
   - **Gate 6 — 重启自启与断线重连**：确认中继 `systemctl is-enabled` 及节点自启配置生效，服务状态健康。
   - **Gate 7 — 0.1 秒紧急一键断开（Emergency Kill Switch）**：在节点端点击紧急撤回/断开（或总控触发 Kill Switch），实测活跃远程桌面/代理流在 **0.1 秒级**立即切断，且绝无本地直连回退（No Local Direct Fallback）。
3. **安全交付本地交接卡**：
   - 依据 [./templates/handoff-card.md](./templates/handoff-card.md) 填写部署信息（中继地址、SSH 别名、`certSha256`、各节点名与 9 位设备码、常用启停与日志命令、预算复核提醒）。
   - **仅保存到用户本地安全目录或交由用户存入密码管理器**，明确提醒：**严禁提交到 Git、严禁粘贴到公开群聊**。

---

## 异常止损与排障原则（Failure Stop-Loss Protocol）

执行任何阶段如遇连续 2 次同类失败，立即停止盲目重试，先读取 [./references/troubleshooting-and-acceptance.md](./references/troubleshooting-and-acceptance.md) 对症修复：

| 高频阻断症状 | 第一嫌疑根因 | 立即止损动作 |
| :--- | :--- | :--- |
| 外部连 `:33000` 超时 | 云安全组/轻量防火墙未放行 `TCP 33000`（或宿主机 `ufw`/`firewalld` 拦截） | 同时核查云控制台防火墙 + 宿主机 `ss -tlnp \| grep 33000` |
| `SHA256SUMS.txt` 校验失败 | 下载包残缺、版本标签混用（`master-v*` 与 `node-v*` 错配） | 删除残包，核对对应套件与版本重下；严禁跳过校验 |
| 控制面鉴权/防重放报错 | 云主机与本机时钟漂移过大 | 强制同步 NTP（`timedatectl status`）后重启服务 |
| Windows 远程桌面黑屏/无声 | 错误使用 SCM Session 0（`--install-service`）承载桌面捕获 | 卸载 SCM 服务，切回交互用户会话运行 `RelayMesh-Node-Desktop-Bundle` |
| 远程桌面/终端返回权限拒绝 | 节点端默认拒绝开关未手动打开，或动态密钥已轮换/5 次输错触发 60 秒锁定 | 在节点端显式开启开关并读取最新 8 位动态密钥，严禁脚本暴力重试 |
| 手机/电脑提示证书不匹配 | `certSha256` 粘贴错误或中继重生成了自签证书 | 重新从 `journalctl -u relaymesh-relay` 提取最新 `certSha256` 并更新 URI，严禁加 `--insecure` |

