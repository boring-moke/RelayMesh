# RelayMesh v2.0.0 全平台预编译二进制部署与启动实战手册

> **核心铁律（零编译交付）**：本手册面向 AI Agent 与非技术新手用户，**100% 仅使用官方预编译发行包（GitHub Release `master-v<VER>` 与 `node-v<VER>`）**。
> - **严禁**引导用户安装 Go、Node.js、pnpm、Wails、XcodeGen 或 Android NDK，**严禁**执行 `go build` / `wails build` 等源码编译操作。
> - **强制**核对每份下载文件的 `SHA256SUMS.txt` 完整性校验值，校验不通过绝不执行。
> - **合规与人工接管**：涉及系统授权弹窗（Windows UAC/SmartScreen、macOS 屏幕录制/辅助功能、Android 未知来源/录屏授权、iOS Apple ID 签名与证书信任）时，必须清晰引导用户本人操作，绝不尝试绕过系统安全机制。

---

## 目录

1. [第一步：严格区分两套官方发行包（绝不装反！）](#1-第一步严格区分两套官方发行包绝不装反)
2. [中继服务端部署（Relay Server — 首选静态二进制 + systemd，Docker 备选）](#2-中继服务端部署relay-server--首选静态二进制--systemd-docker-备选)
3. [Windows 桌面端部署（Master + Node — 含 Session 0 避坑指南）](#3-windows-桌面端部署master--node--含-session-0-避坑指南)
4. [macOS 桌面端部署（Master + Node）](#4-macos-桌面端部署master--node)
5. [Linux 服务器与桌面端部署（Master + Node）](#5-linux-服务器与桌面端部署master--node)
6. [iPhone / iPad（iOS）与 Android 移动端部署（Master + Node）](#6-iphone--ipadios与-android-移动端部署master--node)
7. [多端联动快捷操作指南（3 分钟带小白真正用起来）](#7-多端联动快捷操作指南3-分钟带小白真正用起来)
8. [全链路验收清单（Agent 交付自检表）](#8-全链路验收清单agent-交付自检表)

---

## 1. 第一步：严格区分两套官方发行包（绝不装反！）

RelayMesh v2.0.0 在官方 GitHub Releases 中严格拆分为 **两套完全独立的发行包**：
- **Suite A（`master-v<VER>`，例如 `master-v2.0.0`）**：包含 **云端中继服务端（Relay）** 与 **总控端（Master）**。
- **Suite B（`node-v<VER>`，例如 `node-v2.0.0`）**：包含 **被控/接入节点端（RelayMesh Node）**，且桌面端实行 UI 与后台服务双程序彻底分离。

> [!CAUTION]
> **新手最常犯的错误就是把主控端和节点端装反！**
> 牢记一句话：**“你用来操作别人电脑的设备装 `Master`；放在家里/公司/机房等待被连的设备装 `Node`；云端公网 VPS 装 `relay-server`。”**

### 1.1 角色与官方发行包精确对照表

| 设备角色 | 对应 Release Tag | 目标平台 | 官方发行包文件名（以 `<VER>=2.0.0` 为例） | 解压后核心可执行文件 |
| :--- | :--- | :--- | :--- | :--- |
| **云端中继服务器（Relay）** | `master-v<VER>` | Linux / macOS / FreeBSD / Windows（10 架构） | `relaymesh-relay-server-<VER>-<os>-<arch>.tar.gz`（Windows 为 `.zip`） | `relaymesh-relay-server`（Windows 为 `.exe`） |
| **主控端（Master）**<br/>你用来控别人电脑的设备 | `master-v<VER>` | Windows 桌面 | `RelayMesh-Master-Desktop-<VER>-windows-amd64.zip`<br/>`RelayMesh-Master-Desktop-<VER>-windows-arm64.zip` | `RelayMesh.exe` |
| **主控端（Master）** | `master-v<VER>` | macOS（M1–M4 / Intel 通用） | `RelayMesh-Master-Desktop-<VER>-darwin-universal.zip` | `RelayMesh.app` |
| **主控端（Master）** | `master-v<VER>` | Linux 桌面 | `RelayMesh-Master-Desktop-<VER>-linux-amd64.tar.gz`<br/>`RelayMesh-Master-Desktop-<VER>-linux-arm64.tar.gz` | `RelayMesh` |
| **主控端（无头本地代理机）** | `master-v<VER>` | 10 架构（跳板机 / 自动化宿主） | `relaymesh-local-daemon-<VER>-<os>-<arch>.tar.gz`（Windows 为 `.zip`） | `relaymesh-local-daemon`（Windows 为 `.exe`） |
| **主控端（手机/平板）** | `master-v<VER>` | Android 手机 / 平板 | `RelayMesh-Master-Mobile-<VER>-android-universal.apk` | Android 安装包 |
| **主控端（手机/平板）** | `master-v<VER>` | iPhone / iPad | `RelayMesh-Master-Mobile-<VER>-ios-arm64.ipa` | iOS 安装包 |
| **节点端（Node — 桌面首选双程序套装）**<br/>等待被控制的日常电脑 | `node-v<VER>` | Windows / macOS / Linux 桌面 | `RelayMesh-Node-Desktop-Bundle-<VER>-windows-amd64.zip`<br/>`RelayMesh-Node-Desktop-Bundle-<VER>-windows-arm64.zip`<br/>`RelayMesh-Node-Desktop-Bundle-<VER>-darwin-universal.zip`<br/>`RelayMesh-Node-Desktop-Bundle-<VER>-linux-amd64.tar.gz`<br/>`RelayMesh-Node-Desktop-Bundle-<VER>-linux-arm64.tar.gz` | **同时包含两个独立程序**：<br/>`RelayMesh-Node-UI`（纯界面）<br/>+ `relaymesh-node-service`（独立后台） |
| **节点端（Node — 无头服务版）**<br/>云服务器 / NAS / 树莓派 / 路由器 | `node-v<VER>` | 19 架构（含 `linux-amd64/arm64/armv7/armv6/386/riscv64/mips*`、`darwin-*`、`freebsd-*`、`openbsd-amd64`、`windows-*`、`android-arm64`） | `RelayMesh-Node-Service-<VER>-<os>-<arch>.tar.gz`（Windows 为 `.zip`） | `relaymesh-node-service`（Windows 为 `.exe`） |
| **节点端（Node — Android）** | `node-v<VER>` | Android 被控手机 | `RelayMesh-Node-Mobile-<VER>-android-universal.apk`<br/>（命令行可选：`RelayMesh-Node-Service-<VER>-android-arm64.tar.gz`） | Android 安装包（含前台守护服务） |
| **节点端（Node — iOS）** | `node-v<VER>` | iPhone / iPad 被控端 | `RelayMesh-Node-Mobile-<VER>-ios-arm64.ipa` | iOS 安装包 |

> [!TIP]
> 桌面端被控电脑 **一律优先下载 `RelayMesh-Node-Desktop-Bundle-*`**，不要单独只下 `RelayMesh-Node-UI-*`——因为 `RelayMesh-Node-UI` 是纯控制界面，必须与同目录的 `relaymesh-node-service` 协同工作。

---

### 1.2 自动检测本机操作系统与 CPU 架构

Agent 在下载任何发行包之前，**必须先自动探测目标机器的 OS 与架构**，绝不靠猜：

#### Linux / macOS / BSD 探测脚本
```bash
OS_RAW="$(uname -s)"
ARCH_RAW="$(uname -m)"

case "$OS_RAW" in
  Linux)   OS="linux" ;;
  Darwin)  OS="darwin" ;;
  FreeBSD) OS="freebsd" ;;
  OpenBSD) OS="openbsd" ;;
  *) echo "Unsupported OS: $OS_RAW" >&2; exit 1 ;;
esac

case "$ARCH_RAW" in
  x86_64|amd64)  ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  armv7l|armv7*) ARCH="armv7" ;;
  armv6l)        ARCH="armv6" ;;
  i386|i686)     ARCH="386" ;;
  riscv64)       ARCH="riscv64" ;;
  mips64le)      ARCH="mips64le" ;;
  mips64)        ARCH="mips64" ;;
  mipsle)        ARCH="mipsle" ;;
  mips)          ARCH="mips" ;;
  *) echo "Unsupported ARCH: $ARCH_RAW" >&2; exit 1 ;;
esac

echo "DETECTED_LABEL=${OS}-${ARCH}"
```
- **macOS 桌面端特例**：无论 `uname -m` 输出 `arm64` 还是 `x86_64`，桌面应用（`RelayMesh-Master-Desktop` 与 `RelayMesh-Node-Desktop-Bundle`）统一选用 `darwin-universal.zip`；无头二进制（`relaymesh-relay-server`、`relaymesh-local-daemon`、`RelayMesh-Node-Service`）按 `darwin-arm64` 或 `darwin-amd64` 匹配。

#### Windows PowerShell 探测命令
```powershell
$arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLower()
switch ($arch) {
    "x64"   { $label = "windows-amd64" }
    "arm64" { $label = "windows-arm64" }
    "x86"   { $label = "windows-386" }
    default { throw "Unsupported Windows architecture: $arch" }
}
Write-Host "DETECTED_LABEL=$label"
```

---

### 1.3 下载通道与国内网络回退策略（含强制 `SHA256SUMS.txt` 校验）

设定变量：
- `REPO="boring-moke/RelayMesh"`（官方 RelayMesh Release 仓库；如需使用私有镜像/Fork，可在脚本中传入 `--repo <OWNER/REPO>` 覆盖）
- `VER="2.0.0"`（或最新正式版本号）
- `TAG="master-v${VER}"` 或 `TAG="node-v${VER}"`

#### 三级下载回退策略（按顺序尝试，国内网络也能稳步交付）
1. **方式 A：官方 GitHub Release 直连（首选）**
   ```bash
   BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
   curl -fL --retry 3 --connect-timeout 15 -o "${ASSET}" "${BASE_URL}/${ASSET}"
   curl -fL --retry 3 --connect-timeout 15 -o "SHA256SUMS.txt" "${BASE_URL}/SHA256SUMS.txt"
   ```
2. **方式 B：GitHub CLI（已登录 `gh` 且自带代理环境时）**
   ```bash
   gh release download "${TAG}" --repo "${REPO}" -p "${ASSET}" -p "SHA256SUMS.txt" --clobber
   ```
3. **方式 C：国内网络超时 / 离线交付回退**
   - 若用户本机已有代理或浏览器可访问 GitHub，但目标云 VPS（例如国内大陆机房）拉取 GitHub 超时：**先在本地电脑下载好压缩包与 `SHA256SUMS.txt`，再用 `scp` 推送至目标 VPS**！
   - 若用户直接提供了本地已下载的官方发行目录（例如从公司内网镜像或 U 盘拷来的 `release/master/`、`release/node/`）：**直接使用该目录，但同样必须执行下方的 `SHA256SUMS.txt` 完整性校验！**
   - 若用户明确指定了自己信任的 GitHub 加速域名，仅在用户确认的前提下拼接加速前缀，并且 **下载后必须用官方 `SHA256SUMS.txt` 核验哈希一致**，防止任何中间人篡改。

#### 强制完整性校验（下载后、解压前必做！）

- **Linux：**
  ```bash
  grep "  ${ASSET}\$" SHA256SUMS.txt | sha256sum -c -
  ```
- **macOS：**
  ```bash
  grep "  ${ASSET}\$" SHA256SUMS.txt | shasum -a 256 -c -
  ```
- **Windows PowerShell：**
  ```powershell
  $asset = "RelayMesh-Node-Desktop-Bundle-2.0.0-windows-amd64.zip"
  $expected = (Select-String -Path .\SHA256SUMS.txt -Pattern "\s+$([regex]::Escape($asset))$").Line.Split(" ", [System.StringSplitOptions]::RemoveEmptyEntries)[0].ToLower()
  $actual = (Get-FileHash -Path ".\$asset" -Algorithm SHA256).Hash.ToLower()
  if (-not $expected -or $actual -ne $expected) {
      throw "SHA256 校验失败！预期: $expected 实际: $actual — 已中止安装，严禁执行！"
  }
  Write-Host "SHA256 校验通过: $actual" -ForegroundColor Green
  ```

---

## 2. 中继服务端部署（Relay Server — 首选静态二进制 + systemd，Docker 备选）

### 2.1 为什么新手部署 Relay 首选「单文件静态二进制 + `systemd`」？

- **零依赖摩擦**：`relaymesh-relay-server` 是 `CGO_ENABLED=0` 纯静态单文件二进制（约 10MB），无需安装 Docker Engine、无需配置容器网络。
- **彻底避开国内 Docker Hub 拉取超时**：很多入门 VPS 在国内拉镜像会直接卡死，静态二进制 3 秒解压即跑。
- **极致省内存**：在 512MB / 1GB 入门轻量云 VPS 上，不跑 Docker 守护进程可直接省下 **~250–350MB 内存**，轻松承载数百并发节点。
- **10 秒即起**：写入 `systemd` 单元后自动生成持久化 TLS 1.3 证书、自动开机拉起、故障 3 秒自愈。

### 2.2 方式一（推荐）：调用技能内置一键部署脚本（`deploy-relay-remote.sh`）

将脚本推送到已配置免密登录的 Relay VPS（`relaymesh-relay`）上直接执行，自动完成架构识别、下载校验、NTP 同步、`0600` 凭据固化、`systemd` 托管、防火墙放行与 `certSha256` 提取：

```bash
# 查看全部参数说明
bash ./scripts/deploy-relay-remote.sh --help

# 场景 A：VPS 可直连 GitHub Releases — 通过 SSH 流式一键执行（--repo 默认 boring-moke/RelayMesh，可省略或显式指定）
ssh relaymesh-relay 'sudo bash -s -- \
  --repo boring-moke/RelayMesh \
  --version 2.0.0 \
  --cert-cn relay.example.com \
  --port 33000 \
  --max-nodes 1200' < ./scripts/deploy-relay-remote.sh

# 场景 B：国内 VPS 直连 GitHub 超时 — 先本机下好官方包 scp 上去再离线部署
scp relaymesh-relay-server-2.0.0-linux-amd64.tar.gz relaymesh-relay:/tmp/
ssh relaymesh-relay 'sudo bash -s -- \
  --local-archive /tmp/relaymesh-relay-server-2.0.0-linux-amd64.tar.gz \
  --sha256 <EXPECTED_ARCHIVE_SHA256> \
  --cert-cn 203.0.113.10 \
  --port 33000 \
  --max-nodes 1200' < ./scripts/deploy-relay-remote.sh
```

> [!IMPORTANT]
> 请记录脚本最终输出的 **三要素**（并脱敏保存给用户，切勿泄露到公开日志）：
> 1. **中继地址**：`relay.example.com:33000`（或 `203.0.113.10:33000`）
> 2. **集群令牌（Cluster Token）**：`<CLUSTER_TOKEN>`（高熵 48 位十六进制随机串）
> 3. **证书 SHA-256 指纹（`certSha256`）**：`<CERT_SHA256>`（64 位小写十六进制，用于全端零信任证书锁定）

---

### 2.3 方式二：标准手工静态二进制 + `systemd` 部署流程（完整可回退 SOP）

在目标 Linux VPS 上（`root` 或 `sudo`）按以下 6 步执行：

#### 步骤 1：同步系统时钟（防 HMAC-SHA256 鉴权因时钟漂移被拒）
```bash
sudo timedatectl set-ntp true || true
timedatectl status | grep -E "System clock synchronized|NTP service"
```

#### 步骤 2：下载、校验并安装静态二进制
```bash
VER="2.0.0"
REPO="boring-moke/RelayMesh"
ARCH="$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/;s/armv7l/armv7/')"
ASSET="relaymesh-relay-server-${VER}-linux-${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/download/master-v${VER}"

mkdir -p /tmp/relaymesh-install && cd /tmp/relaymesh-install
curl -fL --retry 3 -o "${ASSET}" "${URL}/${ASSET}"
curl -fL --retry 3 -o SHA256SUMS.txt "${URL}/SHA256SUMS.txt"
grep "  ${ASSET}\$" SHA256SUMS.txt | sha256sum -c -

tar -xzf "${ASSET}"
sudo mkdir -p /opt/relaymesh-relay /var/lib/relaymesh-relay /etc/relaymesh-relay
sudo install -m 0755 "relaymesh-relay-server-${VER}-linux-${ARCH}/relaymesh-relay-server" /opt/relaymesh-relay/relaymesh-relay-server
/opt/relaymesh-relay/relaymesh-relay-server --version
```

#### 步骤 3：生成高熵集群令牌并写入 `0600` 权限环境文件
```bash
TOKEN="$(openssl rand -hex 24)"
CERT_CN="relay.example.com"   # 若暂无域名，直接填公网 IP 如 203.0.113.10

sudo tee /etc/relaymesh-relay/relay.env >/dev/null <<EOF
RELAYMESH_TOKEN=${TOKEN}
RELAYMESH_CERT_CN=${CERT_CN}
EOF
sudo chmod 600 /etc/relaymesh-relay/relay.env
echo "请妥善保管集群令牌（仅此处显示一次）: ${TOKEN}"
```

#### 步骤 4：写入 `systemd` 服务单元并启动（单端口全 TLS 1.3 复用）
```bash
sudo tee /etc/systemd/system/relaymesh-relay.service >/dev/null <<'EOF'
[Unit]
Description=RelayMesh Cloud Relay Server (Single-Port TLS 1.3)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/relaymesh-relay/relay.env
ExecStart=/opt/relaymesh-relay/relaymesh-relay-server \
  --tunnel-addr :33000 \
  --control-addr :33000 \
  --data-dir /var/lib/relaymesh-relay \
  --cert-cn ${RELAYMESH_CERT_CN} \
  --token ${RELAYMESH_TOKEN} \
  --max-nodes 1200
Restart=always
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now relaymesh-relay
sudo systemctl status relaymesh-relay --no-pager
```

> [!NOTE]
> `relaymesh-relay-server` 原生支持环境变量 `RELAYMESH_TOKEN`；若您希望避免令牌出现在进程命令行参数中，可将 `ExecStart` 中的 `--token ${RELAYMESH_TOKEN}` 省略，程序会自动从 `EnvironmentFile` 的 `RELAYMESH_TOKEN` 读取，功能与 `--token <TOKEN>` 完全一致。

#### 步骤 5：放行单端口防火墙（仅需 `TCP 33000`）
```bash
# Ubuntu / Debian (UFW)
if command -v ufw >/dev/null 2>&1; then
  sudo ufw allow 33000/tcp comment "RelayMesh TLS 1.3 Single Port"
fi

# CentOS / Rocky / Alma / RHEL (firewalld)
if command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld; then
  sudo firewall-cmd --permanent --add-port=33000/tcp
  sudo firewall-cmd --reload
fi
```
> [!IMPORTANT]
> **切勿遗漏云厂商安全组 / 轻量防火墙！** 请确认阿里云 / 腾讯云 / AWS / Vultr / Hetzner 控制台已放行入方向 **`TCP 33000`**（无需开放其他任何端口）。

#### 步骤 6：读取并核验 `certSha256` 证书指纹
```bash
sudo journalctl -u relaymesh-relay -n 30 --no-pager | grep -E "relaymesh relay-server started|certSha256"
# 外部连通性与 TLS 1.3 握手快速验证（在任意机器执行）：
openssl s_client -connect relay.example.com:33000 -tls1_3 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256
```
日志中会输出类似：`certSha256=<64位小写十六进制>`，去除冒号转小写后与 `openssl` 输出完全一致。此指纹将作为所有 Master 与 Node 的 `--pin-sha256` / `pinnedSha256` 锁定凭证！

---

### 2.4 方式三（可选备选）：Docker Compose 部署（仅当用户明确偏好容器化时）

仅当目标服务器已安装 Docker 且用户要求容器化运维时使用，直接拉取官方多架构镜像（`linux/amd64` / `linux/arm64`），**绝不本地 `docker build`**：

```bash
mkdir -p /opt/relaymesh-relay-docker && cd /opt/relaymesh-relay-docker

cat <<EOF > .env
RELAYMESH_TOKEN=$(openssl rand -hex 24)
RELAYMESH_CERT_CN=relay.example.com
RELAYMESH_PORT=33000
RELAYMESH_MAX_NODES=1200
EOF
chmod 600 .env

cat <<'EOF' > docker-compose.yml
services:
  relaymesh-relay:
    image: ghcr.io/boring-moke/relaymesh-relay:latest
    container_name: relaymesh-relay
    restart: unless-stopped
    ports:
      - "${RELAYMESH_PORT:-33000}:33000"
    volumes:
      - /var/lib/relaymesh-relay:/data
    env_file:
      - .env
    command:
      - "--tunnel-addr=:33000"
      - "--control-addr=:33000"
      - "--data-dir=/data"
      - "--cert-cn=${RELAYMESH_CERT_CN}"
      - "--max-nodes=${RELAYMESH_MAX_NODES:-1200}"
EOF

docker compose up -d
docker logs relaymesh-relay | grep certSha256
```

---

## 3. Windows 桌面端部署（Master + Node — 含 Session 0 避坑指南）

### 3.1 下载、校验与解压（双端区分）

> 若工作区配有 `./scripts/install-node-windows.ps1`，Windows 节点端可先执行 `Get-Help .\scripts\install-node-windows.ps1` 查看参数一键部署；下面同时提供完整的标准预编译直装步骤。

- **总控电脑（Master）**：下载 `master-v<VER>` 中的 `RelayMesh-Master-Desktop-<VER>-windows-amd64.zip`（ARM64 笔记本用 `windows-arm64.zip`），解压至 `C:\RelayMesh\Master\`，得到 `RelayMesh.exe`。
- **被控电脑（Node）**：下载 `node-v<VER>` 中的 **`RelayMesh-Node-Desktop-Bundle-<VER>-windows-amd64.zip`**，解压至 `C:\RelayMesh\Node\`。
  - **关键检查**：解压目录下 **必须同时存在** `RelayMesh-Node-UI.exe` 和 `relaymesh-node-service.exe` 两个文件，切勿拆开！

### 3.2 解除 SmartScreen 拦截与 WebView2 运行时检查

1. **一键解除下载标记（Mark of the Web）**，显著减少 Windows Defender SmartScreen 拦截弹窗：
   ```powershell
   Unblock-File -Path "C:\RelayMesh\Master\RelayMesh.exe" -ErrorAction SilentlyContinue
   Unblock-File -Path "C:\RelayMesh\Node\RelayMesh-Node-UI.exe", "C:\RelayMesh\Node\relaymesh-node-service.exe" -ErrorAction SilentlyContinue
   ```
   - 若双击时 Windows 仍弹出蓝色 **「Windows 已保护你的电脑」** 提示框，请明确引导用户点击左下方 **「更多信息（More info）」→「仍要运行（Run anyway）」**（已通过 `SHA256SUMS.txt` 校验官方包）。
2. **检查 WebView2 Runtime**（Windows 11 与新版 Windows 10 均已系统内置，极老 Win10 才需补装）：
   ```powershell
   $wv2 = @(
     "HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
     "HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
     "HKCU:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
   ) | Where-Object { Test-Path $_ }
   if ($wv2) { Write-Host "WebView2 已就绪" -ForegroundColor Green }
   else { Write-Warning "缺少 WebView2 Runtime，请从微软官方下载 Evergreen 引导程序安装：https://developer.microsoft.com/microsoft-edge/webview2/" }
   ```

---

### 3.3 🔥 极其关键的 Windows 节点远控避坑：Session 0 隔离！

> [!CAUTION]
> **Windows 远程桌面黑屏 / 无声音的头号元凶就是把需要远控的办公电脑注册成了 Windows SCM 系统服务！**
> Windows 系统服务（SCM）运行在内核隔离的 **Session 0**，操作系统从底层禁止 Session 0 进程直接截取当前登录用户的桌面画面与 WASAPI 系统音频。

**Agent 必须严格按使用场景替用户选对后台模式：**

| 使用场景 | 正确运行模式 | 启动方式 / 命令 | 优点与限制 |
| :--- | :--- | :--- | :--- |
| **日常办公/家用 Windows 电脑**<br/>需要 **远程桌面控制 / 系统声音 / 剪贴板 / 中文输入法共享** | **模式 B：独立后台进程模式（强烈推荐！）**<br/>运行在当前登录用户桌面会话，**免管理员权限** | 1. 打开 `RelayMesh-Node-UI.exe` 直接点击「一键上线接入」<br/>2. 或命令行：`.\relaymesh-node-service.exe --background --config "C:\ProgramData\RelayMeshNode\node-config.json"`<br/>3. 在 Node UI 专家模式开启「登录自启」（写入 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`） | ✅ 完整支持实时抓屏、WASAPI 24kHz 音频、键鼠与剪贴板<br/>✅ 关闭 UI 窗口后后台不断链<br/>✅ 无需 UAC 管理员弹窗 |
| **无头 Windows 服务器**<br/>仅需 **网络代理出口 / 内置远程命令行**，不需要看桌面画面 | **模式 A：Windows SCM 系统服务**<br/>服务名 `RelayMeshNodeService` | `.\relaymesh-node-service.exe --relay relay.example.com:33000 --token <CLUSTER_TOKEN> --pin-sha256 <CERT_SHA256> --name WinServer-01 --passcode-policy 1h --install-service` | ✅ 机器重启后无需登录桌面即可自动上线<br/>❌ Session 0 隔离，**不支持远程桌面抓屏** |

- **如果之前误装成了 SCM 系统服务导致远控黑屏，一键切回模式 B：**
  ```powershell
  .\relaymesh-node-service.exe --status
  .\relaymesh-node-service.exe --uninstall-service
  # 随后重新打开 RelayMesh-Node-UI.exe 点击「一键上线接入」即可恢复桌面画面！
  ```

---

### 3.4 预置配置文件（零手打上线！）

Agent 替用户写好 JSON 配置文件后，用户双击打开程序即可**零配置直接上线**，彻底避免复制粘贴出错！

#### 预置 Master 总控端配置（`%APPDATA%\RelayMesh\relay.json`）
```powershell
$masterDir = Join-Path $env:APPDATA "RelayMesh"
New-Item -ItemType Directory -Force -Path $masterDir | Out-Null
$masterCfg = @{
    tunnelAddr         = "relay.example.com:33000"
    controlAddr        = "relay.example.com:33000"
    token              = "<CLUSTER_TOKEN>"
    pinnedSha256       = "<CERT_SHA256>"
    insecureSkipVerify = $false
} | ConvertTo-Json -Depth 4
[System.IO.File]::WriteAllText((Join-Path $masterDir "relay.json"), $masterCfg, (New-Object System.Text.UTF8Encoding($false)))
```

#### 预置 Node 节点端配置（`C:\ProgramData\RelayMeshNode\node-config.json`）
> 说明：`relaymesh-node-service` 与 `RelayMesh-Node-UI` 在 Windows 上优先读取 `%ProgramData%\RelayMeshNode\node-config.json`（若不可写则回退至 `%APPDATA%\RelayMeshNode\node-config.json`）。以下默认严格贯彻 **零信任基线**：代理/隔离浏览器允许，远程桌面与远程命令行 **默认关闭（`false`）**，动态密钥策略设为 `1h`！

```powershell
$nodeDir = Join-Path $env:ProgramData "RelayMeshNode"
New-Item -ItemType Directory -Force -Path $nodeDir | Out-Null
$nodeCfgPath = Join-Path $nodeDir "node-config.json"

$nodeCfg = @{
    relayAddr            = "relay.example.com:33000"
    authToken            = "<CLUSTER_TOKEN>"
    pinnedSha256         = "<CERT_SHA256>"
    nodeName             = "$env:COMPUTERNAME"
    remotePasscodePolicy = "1h"
    region               = "办公桌面"
    tags                 = @("windows", "desktop")
    allowPrivate         = $false
    insecureSkipVerify   = $false
    autoConnectOnLaunch  = $true
    appPolicies          = @{
        "exit-proxy"             = $true
        "builtin-browser"        = $true
        "builtin-remote-desktop" = $false
        "builtin-remote-shell"   = $false
    }
} | ConvertTo-Json -Depth 4
[System.IO.File]::WriteAllText($nodeCfgPath, $nodeCfg, (New-Object System.Text.UTF8Encoding($false)))

# 收紧文件权限，避免同机其他非管理员用户读取 authToken
icacls $nodeCfgPath /inheritance:r /grant:r "${env:USERNAME}:(F)" "SYSTEM:(F)" "Administrators:(F)" | Out-Null
```

#### 引导用户完成首次启动与读码
1. 启动 `C:\RelayMesh\Node\RelayMesh-Node-UI.exe`，点击 **「一键上线接入」**（若状态栏已自动显示绿色 **「节点已在线 · 安全待命」** 则已就绪）。
2. 如需远程控制此电脑，由用户本人在界面中拨开 **「内置远程桌面控制」** 和/或 **「内置远程命令行控制」** 开关（写入 `node-config.json` 后后台服务 **350ms 内热重载**，无需断链重启）。
3. 从界面中央读取并记录：
   - **9 位专属设备码**（例如 `482 917 365`，永久绑定本机、可随时重置）
   - **8 位动态连接密钥**（实时倒计时自动轮换，绝不落盘明文）
4. 可放心直接关闭 `RelayMesh-Node-UI.exe` 窗口——独立后台 `relaymesh-node-service.exe` 仍持续在线守护隧道！

---

## 4. macOS 桌面端部署（Master + Node）

### 4.1 架构说明与一键解除 Gatekeeper 拦截

官方 macOS 桌面发行包均为 **Universal 通用二进制**（`darwin-universal.zip`），原生同时支持 **Apple Silicon（M1 / M2 / M3 / M4）** 与 **Intel Mac**，无需 Rosetta 2 转译。

由于开源社区发行包未经 Apple 公证，首次打开会提示 **“已损坏，无法打开”** 或 **“无法验证开发者”**。在完成 `SHA256SUMS.txt` 校验后，使用以下命令一键移除隔离属性（Quarantine）：

#### Master 总控端安装
```bash
unzip -q RelayMesh-Master-Desktop-2.0.0-darwin-universal.zip -d /Applications/
xattr -dr com.apple.quarantine /Applications/RelayMesh.app
```

#### Node 节点端双程序套装安装
```bash
unzip -q RelayMesh-Node-Desktop-Bundle-2.0.0-darwin-universal.zip -d ~/Applications/
NODE_DIR="$HOME/Applications/RelayMesh-Node-Desktop-Bundle-2.0.0-darwin-universal"

# 同时解除 .app 与独立后台二进制的隔离属性并赋予可执行权限
xattr -dr com.apple.quarantine "${NODE_DIR}/RelayMesh-Node-UI.app" "${NODE_DIR}/relaymesh-node-service"
chmod +x "${NODE_DIR}/relaymesh-node-service" \
         "${NODE_DIR}/RelayMesh-Node-UI.app/Contents/MacOS/relaymesh-node-service"
```

### 4.2 预置配置文件（`chmod 600` 保护密钥）

- **Master 配置路径**：`~/Library/Application Support/RelayMesh/relay.json`
  ```bash
  mkdir -p "$HOME/Library/Application Support/RelayMesh"
  cat <<'EOF' > "$HOME/Library/Application Support/RelayMesh/relay.json"
  {
    "tunnelAddr": "relay.example.com:33000",
    "controlAddr": "relay.example.com:33000",
    "token": "<CLUSTER_TOKEN>",
    "pinnedSha256": "<CERT_SHA256>",
    "insecureSkipVerify": false
  }
  EOF
  chmod 600 "$HOME/Library/Application Support/RelayMesh/relay.json"
  ```
- **Node 配置路径**：`~/Library/Application Support/RelayMeshNode/node-config.json`
  ```bash
  mkdir -p "$HOME/Library/Application Support/RelayMeshNode"
  cat <<'EOF' > "$HOME/Library/Application Support/RelayMeshNode/node-config.json"
  {
    "relayAddr": "relay.example.com:33000",
    "authToken": "<CLUSTER_TOKEN>",
    "pinnedSha256": "<CERT_SHA256>",
    "nodeName": "MacBook-Office",
    "remotePasscodePolicy": "1h",
    "region": "macOS 桌面",
    "tags": ["darwin", "desktop"],
    "allowPrivate": false,
    "insecureSkipVerify": false,
    "autoConnectOnLaunch": true,
    "appPolicies": {
      "exit-proxy": true,
      "builtin-browser": true,
      "builtin-remote-desktop": false,
      "builtin-remote-shell": false
    }
  }
  EOF
  chmod 600 "$HOME/Library/Application Support/RelayMeshNode/node-config.json"
  ```

### 4.3 macOS 隐私权限授权（Node 端远控必需 — 必须由用户手动勾选！）

> [!WARNING]
> macOS TCC 安全框架严格要求用户本人在系统图形界面授权，Agent 严禁尝试绕过。未授权时，远控画面仅显示空壁纸或无法点击鼠标键盘。

引导用户在被控 Mac 上完成 2 项勾选（可先执行 `open "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture"` 快速跳转）：
1. **系统设置 → 隐私与安全性 → 屏幕录制与系统录音（Screen & System Audio Recording）**：点击 `+` 添加并勾选 `relaymesh-node-service`（位于 `${NODE_DIR}/relaymesh-node-service` 或 `RelayMesh-Node-UI.app/Contents/MacOS/relaymesh-node-service`）。
2. **系统设置 → 隐私与安全性 → 辅助功能（Accessibility）**：点击 `+` 添加并勾选 `relaymesh-node-service`，允许远程鼠标点击与键盘输入。
3. **授权后务必重启一次后台服务**，否则新授予的 TCC 权限不会对已运行的旧进程生效！

### 4.4 macOS 后台守护：`LaunchAgent` vs `LaunchDaemon`

| 守护方式 | plist 路径 | 注册命令 | 适用场景 |
| :--- | :--- | :--- | :--- |
| **LaunchAgent（推荐桌面远控）** | `~/Library/LaunchAgents/com.relaymesh.node.plist` | `"${NODE_DIR}/relaymesh-node-service" --install-service`（不加 `sudo`，程序内置默认生成用户级 LaunchAgent！） | 运行在当前登录用户的 Aqua 桌面会话，**完整支持远程桌面抓屏与键鼠控制**，登录即自启 |
| **LaunchDaemon（仅无头服务器）** | `/Library/LaunchDaemons/com.relaymesh.node.plist` | 需 root 手工部署 | 适合纯代理出口/远程命令行的机房 Mac mini；**无法访问图形桌面抓屏** |

快速检查 LaunchAgent 状态：
```bash
"${NODE_DIR}/relaymesh-node-service" --status
launchctl list com.relaymesh.node
```

---

## 5. Linux 服务器与桌面端部署（Master + Node）

### 5.1 无头 Linux 服务器 / 树莓派 / ARM / NAS / 路由器（Node 节点端）

#### 方式一（推荐）：调用技能内置一键安装脚本（`install-node-linux.sh`）
```bash
chmod +x ./scripts/install-node-linux.sh
./scripts/install-node-linux.sh --help

# 方式 A：使用 --relay / --token / --pin-sha256 显式安装（--repo 默认 boring-moke/RelayMesh，自动识别 amd64/arm64/armv7 并校验 SHA256）
sudo bash ./scripts/install-node-linux.sh \
  --repo boring-moke/RelayMesh \
  --version 2.0.0 \
  --relay relay.example.com:33000 \
  --token "<CLUSTER_TOKEN>" \
  --pin-sha256 "<CERT_SHA256>" \
  --name "prod-linux-01" \
  --passcode-policy 1h

# 方式 B：直接粘贴 --quick-join 一键接入链接（离线包可替换 --repo 为 --local-archive /tmp/RelayMesh-Node-Service-2.0.0-linux-amd64.tar.gz）
sudo bash ./scripts/install-node-linux.sh \
  --repo boring-moke/RelayMesh \
  --version 2.0.0 \
  --quick-join "relaymesh://connect?relay=relay.example.com:33000&token=<CLUSTER_TOKEN>&pin=<CERT_SHA256>" \
  --name "prod-linux-01" \
  --passcode-policy 1h
```

#### 方式二：完整手工预编译二进制安装（兼容所有 `systemd` 发行版）
```bash
VER="2.0.0"
REPO="boring-moke/RelayMesh"
ARCH="$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/;s/armv7l/armv7/;s/armv6l/armv6/')"
ASSET="RelayMesh-Node-Service-${VER}-linux-${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/download/node-v${VER}"

mkdir -p /tmp/relaymesh-node-install && cd /tmp/relaymesh-node-install
curl -fL --retry 3 -o "${ASSET}" "${URL}/${ASSET}"
curl -fL --retry 3 -o SHA256SUMS.txt "${URL}/SHA256SUMS.txt"
grep "  ${ASSET}\$" SHA256SUMS.txt | sha256sum -c -

tar -xzf "${ASSET}"
sudo install -m 0755 "RelayMesh-Node-Service-${VER}-linux-${ARCH}/relaymesh-node-service" /usr/local/bin/relaymesh-node-service

# 创建 0600 权限配置文件（若服务器需要远程终端，可经用户确认后将 builtin-remote-shell 设为 true）
sudo mkdir -p /etc/relaymesh-node
sudo tee /etc/relaymesh-node/node-config.json >/dev/null <<'EOF'
{
  "relayAddr": "relay.example.com:33000",
  "authToken": "<CLUSTER_TOKEN>",
  "pinnedSha256": "<CERT_SHA256>",
  "nodeName": "linux-server-01",
  "remotePasscodePolicy": "1h",
  "region": "云端服务器",
  "tags": ["linux", "headless"],
  "allowPrivate": false,
  "insecureSkipVerify": false,
  "autoConnectOnLaunch": true,
  "appPolicies": {
    "exit-proxy": true,
    "builtin-browser": true,
    "builtin-remote-desktop": false,
    "builtin-remote-shell": false
  }
}
EOF
sudo chmod 600 /etc/relaymesh-node/node-config.json

# 使用程序内置 --install-service 一键注册并启动 systemd 系统服务（unit 名：relaymesh-node-service）
sudo /usr/local/bin/relaymesh-node-service \
  --config /etc/relaymesh-node/node-config.json \
  --relay relay.example.com:33000 \
  --token "<CLUSTER_TOKEN>" \
  --pin-sha256 "<CERT_SHA256>" \
  --name "linux-server-01" \
  --passcode-policy 1h \
  --install-service
```

#### 验证上线状态、确认 `tlsMode=pinned` 并读出 9 位设备码
```bash
sudo systemctl status relaymesh-node-service --no-pager
sudo /usr/local/bin/relaymesh-node-service --config /etc/relaymesh-node/node-config.json --status

# 检查日志，确认 tlsMode=pinned 且读出 9 位专属 deviceCode
sudo journalctl -u relaymesh-node-service -n 50 --no-pager | grep -E "starting relaymesh node-service|deviceCode|tlsMode|online|connected"
# 或直接查看服务日志与持久化配置中的设备码
sudo tail -n 30 /etc/relaymesh-node/service.log
sudo grep -E '"deviceCode"|"nodeId"' /etc/relaymesh-node/node-config.json
```

> [!TIP]
> **Alpine Linux / OpenWrt / 无 `systemd` 路由器与 NAS**：下载对应架构包（如 `linux-mipsle`、`linux-arm64`、`linux-riscv64`）并校验 `SHA256SUMS.txt` 后，直接以独立后台模式启动并加入 `/etc/rc.local` 或 OpenRC 服务：
> ```bash
> /usr/local/bin/relaymesh-node-service --background --config /etc/relaymesh-node/node-config.json
> ```

---

### 5.2 Linux 桌面端 GUI（Master 与 Node）

官方 Linux 桌面发行包（`RelayMesh-Master-Desktop-<VER>-linux-*.tar.gz` 与 `RelayMesh-Node-Desktop-Bundle-<VER>-linux-*.tar.gz`）基于 Wails v2 + WebKit2GTK 4.1 构建。若启动时提示缺少 `libwebkit2gtk-4.1.so.0`，只需补装运行时动态库（**无需编译工具**）：

- **Ubuntu 22.04 / 24.04 & Debian 12+**：
  ```bash
  sudo apt-get update && sudo apt-get install -y libwebkit2gtk-4.1-0 libgtk-3-0 xclip
  ```
- **Fedora / Rocky / RHEL 9+**：
  ```bash
  sudo dnf install -y webkit2gtk4.1 gtk3 xclip
  ```
- **桌面远控关键提示**：Linux 桌面被控端请**不要使用 `sudo` 注册系统级服务**，而是以**当前桌面用户身份**执行 `./relaymesh-node-service --install-service`（自动注册为 `systemctl --user` 用户级服务，保留 `DISPLAY` / `WAYLAND_DISPLAY` / PulseAudio 会话上下文，从而支持桌面抓屏、剪贴板与系统音频）。Wayland 桌面建议同时安装 `wl-clipboard`。

### 5.3 Linux 无头总控代理守护机（可选：`relaymesh-local-daemon`）

若需在 Linux 服务器或自动化宿主上提供本地 SOCKS5h/HTTP 代理池（无需图形界面）：
```bash
./relaymesh-local-daemon \
  --relay relay.example.com:33000 \
  --token "<CLUSTER_TOKEN>" \
  --pin-sha256 "<CERT_SHA256>" \
  --proxy-port 1080 \
  --port-start 20001 \
  --port-end 29999
```

---

## 6. iPhone / iPad（iOS）与 Android 移动端部署（Master + Node）

### 6.1 一键快速导入链接与本地安全二维码（零手打！）

部署完 Relay 后，Agent 应立即为移动端生成标准化 `relaymesh://` 快速加入链接，让手机彻底免去手抄 64 位证书指纹与 48 位令牌的痛苦：

```text
relaymesh://connect?relay=relay.example.com:33000&token=<CLUSTER_TOKEN>&pin=<CERT_SHA256>
```
可选附加节点参数：`&name=MyPhone&region=移动节点`（注意对中文做 URL 编码）。

#### 在本地终端安全生成扫码二维码（绝不上传到任何第三方在线二维码网站！）
```bash
URI="relaymesh://connect?relay=relay.example.com:33000&token=<CLUSTER_TOKEN>&pin=<CERT_SHA256>"

# 方式 A：本机已装 qrencode（Linux/macOS）
qrencode -t ANSIUTF8 "${URI}"

# 方式 B：或直接把 URI 通过端到端加密通道（如微信文件传输助手/本地备忘录）发到手机后复制导入
```
> [!CAUTION]
> **严禁**把包含真实 `token` 的 `relaymesh://` 链接粘贴到任何在线二维码生成网站！二维码仅允许离线本机生成。

---

### 6.2 Android 端实操（Master 总控端 & Node 被控端）

1. **选对官方 APK（绝不装反！）**：
   - 手机控电脑（主控端）→ 下载 `master-v<VER>` 中的 **`RelayMesh-Master-Mobile-<VER>-android-universal.apk`**
   - 手机被接入（节点端）→ 下载 `node-v<VER>` 中的 **`RelayMesh-Node-Mobile-<VER>-android-universal.apk`**（极客 Termux/命令行场景可选 `RelayMesh-Node-Service-<VER>-android-arm64.tar.gz`）
2. **下载校验与安装**：
   - 在电脑校验 `SHA256SUMS.txt` 通过后传到手机（USB / 局域网传输 / 聊天文件）。
   - 手机点击 APK 安装，如系统拦截，按提示开启 **「允许安装来自此来源的未知应用」**。
3. **一键导入连接**：
   - 直接在手机浏览器或备忘录点击 `relaymesh://connect?...` 链接（AndroidManifest 已注册 `relaymesh://` 深链），或在 App 内粘贴该链接一键填充中继地址、集群令牌与证书指纹。
4. **🔥 Android Node 被控端 3 项必做权限与保活设置（缺一不可）**：
   - **关闭电池优化 / 后台限制**：打开 `设置 → 应用管理 → RelayMesh Node → 电池 / 耗电管理`，设为 **「无限制 / 允许完全后台行为」**（小米/华为/OPPO/vivo 等国产系统需同步打开「允许自启动」并在最近任务中下拉锁定卡片）。
   - **允许常驻通知权限**：授予通知权限，确保 `NodeTunnelService` 前台守护通知栏常驻，防止锁屏后隧道被系统查杀。
   - **屏幕共享 `MediaProjection` 录屏弹窗**：当需要手机屏幕共享给 Master 时，**必须由用户在手机屏幕上亲自点击允许系统弹出的“开始录制或投射”授权对话框**（系统安全机制，每次重新开启录屏时确认）。

---

### 6.3 iPhone / iPad（iOS / iPadOS）实操（Master & Node）

1. **选对官方 IPA**：
   - 手机/iPad 控电脑（主控端）→ `master-v<VER>` 中的 **`RelayMesh-Master-Mobile-<VER>-ios-arm64.ipa`**
   - 手机/iPad 接入网格（节点端）→ `node-v<VER>` 中的 **`RelayMesh-Node-Mobile-<VER>-ios-arm64.ipa`**
2. **官方 `.ipa` 安装方式说明**（GitHub Actions 发布的开源 `.ipa` 为未签名通用包，需按自身条件任选其一安装）：
   - **方式 A（推荐个人新手 · 免费）：AltStore / SideStore / Sideloadly**
     1. 在 Windows 或 macOS 电脑上安装官方工具（Sideloadly / AltStore），用数据线连接 iPhone/iPad。
     2. 拖入已通过 `SHA256SUMS.txt` 校验的 `.ipa` 文件，由用户本人输入自己的 Apple ID 完成免费个人签名并安装（免费账号每 7 天需续签一次，AltStore/SideStore 支持同 Wi-Fi 自动续签）。
     3. 首次打开前，在 iPhone 上进入 **`设置 → 通用 → VPN 与设备管理`**，点击自己的开发者证书并选择 **「信任」**。
   - **方式 B（企业/团队用户）**：使用组织自有 Apple Developer 证书通过 **TestFlight**、企业内部签名或 MDM 平台直接分发安装（免 7 天续签）。
   - **方式 C（已有 Mac 开发者）**：通过 Xcode `Window → Devices and Simulators` 签名安装。
   - **人工接管红线**：Apple ID 账号密码、双重认证（2FA）验证码以及设备端「信任开发者」操作 **一律由用户本人操作**，Agent 绝不索要或代填 Apple ID 凭据！
3. **手机/iPad 总控端流畅操控电脑技巧**：
   - 连接电脑远程桌面后，点击顶部模式切换按钮即可在两种手势间秒切：
     - **直触模式**：手指点哪、远端鼠标就点哪，适合 iPad 横屏或点击大图标。
     - **精准触控板模式（手机强烈推荐！）**：全屏变身笔记本触控板——**单指滑动**精准移动光标、**单指轻点**左键、**双指上下滑动**滚轮、**长按**呼出右键菜单，小屏幕也能轻松精准点中电脑上的细小关闭按钮！
   - 搭配底部快捷组合键栏（`Ctrl+C` / `Ctrl+V` / `Alt+Tab` / `Win` / `Esc`）与内置输入法直输栏，手机远程运维与办公体验丝滑。

---

## 7. 多端联动快捷操作指南（3 分钟带小白真正用起来）

当 Relay、至少 1 台 Master 和至少 1 台 Node 全部上线后，Agent 按以下 4 步带用户走完首次实战体验：

### 实战 1：设备码 + 动态密钥发起首次加密远程桌面 / 远程终端
1. **被控端（Node）准备**：打开 `RelayMesh-Node-UI`，确认状态为 **「节点已在线 · 安全待命」**，拨开 **「内置远程桌面控制」**（或 **「内置远程命令行控制」**），记下界面中央的 **9 位专属设备码**（如 `482 917 365`）和 **8 位动态连接密钥**。
2. **主控端（Master）连接**：打开 `RelayMesh`，确认顶部显示 **「中继已连接 · TLS 1.3 加密」**；在设备卡片点击已亮起的 **「远程桌面」**（或点击顶部紫色 **「设备码远程」** 输入 9 位设备码）。
3. **零明文端到端验证**：在安全弹窗中填入 8 位动态密钥，点击 **「验证并连接桌面」**。动态密钥只在端侧通过 HMAC-SHA256 挑战-响应完成校验，**绝不以明文经过中继服务器**（连续输错 5 次会自动轮换密钥并锁定 60 秒）。

### 实战 2：亲手体验三大无缝生产力特性
在打开的远程桌面窗口中逐一验证：
1. **中文输入法共享（IME 直输）**：点击底部 **「输入法共享」** 输入框，直接用本机习惯的中文输入法打字（例如输入“你好 RelayMesh 测试”）后按回车发送——远端电脑光标处会直接精准上屏完整中文，**无需来回切换远端系统输入法**！
2. **双向共享剪贴板**：确认顶部 **「剪贴板」** 处于开启状态；先在本机复制一段文本点击 **「远程粘贴」** 粘贴到远端记事本，再在远端复制一段文本，回到本机直接 `Ctrl+V` / `Cmd+V` 验证双向同步！
3. **24kHz 实时系统声音同步**：点击顶部 **「声音」** 按钮切换为绿色 **「声音开」**，拖动右侧音量滑块，在远端播放一段音频或视频即可低延迟实时听到远端系统声音（Windows 节点原生 WASAPI Loopback，Linux 自动适配 PulseAudio/PipeWire）。

### 实战 3：一键启动绑定指定远端节点的隔离浏览器
1. 在 Master 设备列表中，找到任意在线且开启了「隔离浏览器通道」的节点，点击卡片上的 **「隔离浏览器」**。
2. Master 会自动为该节点分配独立本地代理端口（`127.0.0.1:20001..29999`）并拉起独立 `UserDataDir` 环境与防 WebRTC/DNS 泄漏参数的浏览器窗口。
3. 在弹出的隔离浏览器中访问出口 IP 检测页，确认显示的公网出口 IP 与该远端节点一致，且本地主浏览器 Cookie/历史完全隔离。
4. （专家模式进阶）需要批量脚本或工具接入时，点击右上角 **「专家模式」** 可直接查看统一代理入口 `socks5h://<nodeId>:<token>@127.0.0.1:1080`（强制 `socks5h://` 防止本地 DNS 泄漏）或单节点专属无鉴权端口。

### 实战 4：安全演练 — 亲眼验证「紧急切断」0.1 秒清屏锁死！
> **强烈建议带每一位新手做一次这个 10 秒演练，建立对零信任安全的绝对信心：**

1. 保持 Master 远程桌面画面正在流畅显示。
2. 走到（或切换到）被控电脑的 `RelayMesh-Node-UI`，观察顶部已经自动亮起的 **脉冲红色警戒栏**（实时显示当前活跃加密远控会话数）。
3. 点击红色警戒栏右侧的 **「紧急切断」** 按钮（或直接拨关下方「内置远程桌面控制」开关）。
4. **瞬间见证效果**：Node 端立刻向加密隧道发送 `revoked` 控制帧、终止推流与音频/剪贴板协程并强制关闭 Yamux 流；Master 端在 **0.1 秒级瞬间清空屏幕画布、停止声音并进入安全锁定提示屏**，不会残留任何隐私画面！

---

## 8. 全链路验收清单（Agent 交付自检表）

在向用户宣告部署完成前，Agent 必须逐项核验并输出一份**不含任何明文私钥或敏感凭据泄漏的清晰交付报告**：

| 验收维度 | 检查标准 | 判定方式 |
| :--- | :--- | :--- |
| **1. 发行包纯正性** | 全程零编译，所有端均来自官方 `master-v<VER>` / `node-v<VER>` Release 且通过 `SHA256SUMS.txt` 校验 | 核对校验输出全部为 `OK` / 通过 |
| **2. 角色未装反** | 公网 VPS 跑 `relaymesh-relay-server`；主控端跑 `Master`；被控端跑 `Node` | 进程名与安装包清单一致 |
| **3. 单端口全 TLS 1.3** | 云防火墙 + 主机防火墙仅开放 `TCP 33000`，`openssl s_client -tls1_3` 握手成功 | 日志含 `singlePortTLS=true` 与 `certSha256=` |
| **4. 零信任证书锁定** | 所有 Master 与 Node 均配置 `pinnedSha256`，`insecureSkipVerify=false` | 节点日志确认 `tlsMode=pinned` |
| **5. Windows 避坑检查** | 需要远控桌面的 Windows 节点运行在 **模式 B（用户桌面会话独立后台）**，而非 Session 0 SCM 服务 | `relaymesh-node-service --status` 显示 `mode: "standalone"` |
| **6. macOS / Android 权限** | macOS 已授权屏幕录制+辅助功能并重启服务；Android Node 已关电池优化并允许前台通知 | 远控实测画面流畅、键鼠响应正常 |
| **7. 零信任默认拒绝与紧急切断** | 高危远控默认关闭、强制动态密钥刷新策略生效、演示「紧急切断」秒级清屏锁死通过 | 实测通过 |
| **8. 配置文件安全权限** | `relay.env` / `relay.json` / `node-config.json` 均为 `0600`（Linux/macOS）或仅限本用户+SYSTEM（Windows） | `stat` / `icacls` 核验通过 |
