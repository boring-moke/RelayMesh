#!/usr/bin/env bash
# ==============================================================================
# RelayMesh Operator Helper: deploy-relay-remote.sh
# 用途：在 Relay Linux VPS 上一键部署官方预编译 relaymesh-relay-server（零编译、幂等）
# 特性：
#   - 仅下载官方预编译 Release（master-v*）或使用本地已上传的压缩包/二进制，绝不源码编译
#   - 下载后强制校验 SHA256SUMS.txt，不匹配立即中止
#   - 自动同步 NTP 时钟，防止 HMAC-SHA256 鉴权因时钟偏移报 401
#   - 凭据写入 /etc/relaymesh-relay/relay.env (chmod 600)，systemd 命令行零明文 Token
#   - 单端口全 TLS 1.3 复用（默认 :33000），自动放行 ufw / firewalld
#   - 自动提取 certSha256 指纹并输出机器可解析的汇总区块与 relaymesh:// 快速接入链接
# ==============================================================================
set -euo pipefail

REPO="${RELAYMESH_REPO:-boring-moke/RelayMesh}"
VERSION="${RELAYMESH_VERSION:-2.0.0}"
LOCAL_BIN="${RELAYMESH_LOCAL_BIN:-}"
LOCAL_ARCHIVE="${RELAYMESH_LOCAL_ARCHIVE:-}"
DOWNLOAD_BASE_URL="${RELAYMESH_DOWNLOAD_BASE_URL:-}"
EXPECTED_SHA256="${RELAYMESH_SHA256:-}"
PORT="${RELAYMESH_PORT:-33000}"
CERT_CN="${RELAYMESH_CERT_CN:-}"
TOKEN="${RELAYMESH_TOKEN:-}"
ROTATE_TOKEN=0
MAX_NODES="${RELAYMESH_MAX_NODES:-1200}"
DATA_DIR="${RELAYMESH_DATA_DIR:-/var/lib/relaymesh-relay}"

INSTALL_BIN="/usr/local/bin/relaymesh-relay-server"
ENV_DIR="/etc/relaymesh-relay"
ENV_FILE="${ENV_DIR}/relay.env"
SERVICE_NAME="relaymesh-relay"
UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"

usage() {
  cat <<'EOF'
用法 / Usage:
  deploy-relay-remote.sh [选项]

安装包来源（默认自动从官方仓库 boring-moke/RelayMesh 下载，严禁源码编译）:
  --repo <OWNER/REPO>       GitHub 仓库（默认: boring-moke/RelayMesh），从 master-v<VER> 下载官方预编译包并校验 SHA256
  --version <VER>           官方版本号（默认: 2.0.0，自动兼容 v2.0.0 / master-v2.0.0）
  --local-archive <PATH>    使用已上传到本地的 relaymesh-relay-server-<VER>-linux-<arch>.tar.gz
  --local-bin <PATH>        使用已上传到本地的 relaymesh-relay-server 预编译二进制
  --sha256 <HEX>            （可选）校验 --local-archive 或 --local-bin 的预期 SHA-256
  --download-base-url <URL> （可选）自定义下载镜像前缀（默认 https://github.com/<REPO>/releases/download/master-v<VER>）

运行参数:
  --port <PORT>             单端口全 TLS 1.3 监听端口（默认: 33000）
  --cert-cn <HOST_OR_IP>    自签 TLS 证书 CN/SAN（默认自动探测本机公网 IP，推荐填域名如 relay.example.com）
  --token <TOKEN>           集群鉴权 Token（省略时：重跑复用已有配置，首次自动生成 rm_<48hex>）
  --rotate-token            强制重新生成新的集群 Token（注意：已有节点需同步更新）
  --max-nodes <N>           最大并发接入节点数（默认: 1200）
  --data-dir <DIR>          证书与状态持久化目录（默认: /var/lib/relaymesh-relay）
  -h, --help                显示此帮助信息

示例（全新 VPS 零克隆一键在线部署，自动使用官方仓库 boring-moke/RelayMesh）:
  curl -fsSL https://raw.githubusercontent.com/boring-moke/RelayMesh/main/skills/relaymesh-operator/scripts/deploy-relay-remote.sh | sudo bash -s -- --cert-cn relay.example.com

示例（指定自定义仓库或版本部署）:
  sudo bash deploy-relay-remote.sh --repo boring-moke/RelayMesh --version 2.0.0 --cert-cn relay.example.com

示例（国内慢网络先 scp 压缩包再本地部署）:
  sudo bash deploy-relay-remote.sh --local-archive /tmp/relaymesh-relay-server-2.0.0-linux-amd64.tar.gz --cert-cn 203.0.113.10
EOF
}

log_info() { printf '[INFO] %s\n' "$*"; }
log_ok()   { printf '[PASS] %s\n' "$*"; }
log_warn() { printf '[WARN] %s\n' "$*" >&2; }
log_err()  { printf '[FAIL] %s\n' "$*" >&2; }

while [ "$#" -gt 0 ]; do
  case "$1" in
    --repo)              REPO="${2:-}"; shift 2 ;;
    --version)           VERSION="${2:-}"; shift 2 ;;
    --local-bin)         LOCAL_BIN="${2:-}"; shift 2 ;;
    --local-archive)     LOCAL_ARCHIVE="${2:-}"; shift 2 ;;
    --download-base-url) DOWNLOAD_BASE_URL="${2:-}"; shift 2 ;;
    --sha256)            EXPECTED_SHA256="${2:-}"; shift 2 ;;
    --port)              PORT="${2:-}"; shift 2 ;;
    --cert-cn)           CERT_CN="${2:-}"; shift 2 ;;
    --token)             TOKEN="${2:-}"; shift 2 ;;
    --rotate-token)      ROTATE_TOKEN=1; shift ;;
    --max-nodes)         MAX_NODES="${2:-}"; shift 2 ;;
    --data-dir)          DATA_DIR="${2:-}"; shift 2 ;;
    -h|--help)           usage; exit 0 ;;
    *)
      log_err "未知参数: $1"
      usage
      exit 1 ;;
  esac
done

# 规范化版本号（去除 master-v / v 前缀）
VERSION="${VERSION#master-v}"
VERSION="${VERSION#v}"

# 权限检查
SUDO=""
if [ "$(id -u)" -ne 0 ]; then
  if command -v sudo >/dev/null 2>&1; then
    SUDO="sudo"
  else
    log_err "部署 Relay 系统服务需要 root 权限（未找到 sudo）。请使用 root 运行。"
    exit 1
  fi
fi

# 参数校验
if ! printf '%s' "$PORT" | grep -Eq '^[0-9]+$' || [ "$PORT" -lt 1 ] || [ "$PORT" -gt 65535 ]; then
  log_err "无效的监听端口: $PORT"
  exit 1
fi
if ! printf '%s' "$MAX_NODES" | grep -Eq '^[0-9]+$'; then
  log_err "无效的 --max-nodes 数值: $MAX_NODES"
  exit 1
fi

if [ -z "$LOCAL_BIN" ] && [ -z "$LOCAL_ARCHIVE" ] && [ -z "$REPO" ] && [ -z "$DOWNLOAD_BASE_URL" ]; then
  log_err "必须指定安装包来源：--repo boring-moke/RelayMesh、--local-archive <PATH> 或 --local-bin <PATH>。"
  usage
  exit 1
fi

# 架构探测（严格匹配 .github/workflows/release-master.yml）
detect_arch() {
  local raw
  raw="$(uname -m)"
  case "$raw" in
    x86_64|amd64)   printf 'amd64' ;;
    aarch64|arm64)  printf 'arm64' ;;
    armv7l|armv7*)  printf 'armv7' ;;
    i386|i686)      printf '386' ;;
    *)
      log_err "不支持的 Linux CPU 架构: $raw（官方支持 amd64/arm64/armv7/386）"
      exit 1 ;;
  esac
}

calc_sha256() {
  local file="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$file" | awk '{print tolower($1)}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$file" | awk '{print tolower($1)}'
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$file" | awk '{print tolower($NF)}'
  else
    log_err "未找到 sha256sum / shasum / openssl，无法完成 SHA-256 完整性校验！"
    exit 1
  fi
}

download_file() {
  local url="$1"
  local dest="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 --retry-delay 2 --connect-timeout 15 --max-time 300 -o "$dest" "$url"
  elif command -v wget >/dev/null 2>&1; then
    wget -q --tries=3 --timeout=30 -O "$dest" "$url"
  else
    log_err "未找到 curl 或 wget，请先安装其中之一，或改用 --local-archive 本地离线部署。"
    exit 1
  fi
}

generate_token() {
  local hex=""
  if command -v openssl >/dev/null 2>&1; then
    hex="$(openssl rand -hex 24)"
  else
    hex="$(od -An -tx1 -N24 /dev/urandom | tr -d ' \n')"
  fi
  printf 'rm_%s' "$hex"
}

detect_public_ip() {
  local ip=""
  local ep
  for ep in "https://api.ipify.org" "https://ifconfig.me/ip" "https://icanhazip.com"; do
    if command -v curl >/dev/null 2>&1; then
      ip="$(curl -fsS --connect-timeout 4 --max-time 6 "$ep" 2>/dev/null | tr -d '[:space:]' || true)"
    elif command -v wget >/dev/null 2>&1; then
      ip="$(wget -qO- --timeout=5 "$ep" 2>/dev/null | tr -d '[:space:]' || true)"
    fi
    if [ -n "$ip" ] && printf '%s' "$ip" | grep -Eq '^[0-9a-fA-F.:]+$'; then
      printf '%s' "$ip"
      return 0
    fi
  done
  # 兜底：取默认出口网卡 IP
  if command -v hostname >/dev/null 2>&1; then
    hostname -I 2>/dev/null | awk '{print $1}' || true
  fi
}

ARCH="$(detect_arch)"
log_info "检测到系统架构: linux-${ARCH}"

# 1. 同步 NTP 时钟（避免 HMAC-SHA256 鉴权因时钟偏移报 401）
if command -v timedatectl >/dev/null 2>&1; then
  log_info "正在启用 NTP 时钟同步（防止 HMAC-SHA256 鉴权时钟偏移）..."
  $SUDO timedatectl set-ntp true >/dev/null 2>&1 || log_warn "timedatectl set-ntp true 未生效（可能处于容器环境），请确保主机时钟准确。"
else
  log_warn "未检测到 timedatectl，请确认服务器系统时间与标准 UTC 时间误差在 1 分钟以内。"
fi

# 2. 获取并严格校验官方预编译二进制
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
STAGED_BIN=""

if [ -n "$LOCAL_BIN" ]; then
  if [ ! -f "$LOCAL_BIN" ]; then
    log_err "找不到 --local-bin 文件: $LOCAL_BIN"
    exit 1
  fi
  if [ -n "$EXPECTED_SHA256" ]; then
    actual="$(calc_sha256 "$LOCAL_BIN")"
    expected="$(printf '%s' "$EXPECTED_SHA256" | tr '[:upper:]' '[:lower:]')"
    if [ "$actual" != "$expected" ]; then
      log_err "SHA-256 校验失败！预期=${expected} 实际=${actual}"
      exit 1
    fi
    log_ok "本地二进制 SHA-256 校验通过: $actual"
  fi
  STAGED_BIN="$LOCAL_BIN"
elif [ -n "$LOCAL_ARCHIVE" ]; then
  if [ ! -f "$LOCAL_ARCHIVE" ]; then
    log_err "找不到 --local-archive 文件: $LOCAL_ARCHIVE"
    exit 1
  fi
  if [ -n "$EXPECTED_SHA256" ]; then
    actual="$(calc_sha256 "$LOCAL_ARCHIVE")"
    expected="$(printf '%s' "$EXPECTED_SHA256" | tr '[:upper:]' '[:lower:]')"
    if [ "$actual" != "$expected" ]; then
      log_err "本地压缩包 SHA-256 校验失败！预期=${expected} 实际=${actual}"
      exit 1
    fi
    log_ok "本地压缩包 SHA-256 校验通过: $actual"
  fi
  log_info "正在解压本地官方压缩包: $LOCAL_ARCHIVE"
  tar -xzf "$LOCAL_ARCHIVE" -C "$TMP_DIR"
  STAGED_BIN="$(find "$TMP_DIR" -type f -name 'relaymesh-relay-server' | head -n 1 || true)"
else
  ASSET_NAME="relaymesh-relay-server-${VERSION}-linux-${ARCH}.tar.gz"
  BASE_URL="$DOWNLOAD_BASE_URL"
  if [ -z "$BASE_URL" ]; then
    BASE_URL="https://github.com/${REPO}/releases/download/master-v${VERSION}"
  fi
  BASE_URL="${BASE_URL%/}"
  ARCHIVE_URL="${BASE_URL}/${ASSET_NAME}"
  SUMS_URL="${BASE_URL}/SHA256SUMS.txt"

  log_info "正在下载官方预编译包: ${ARCHIVE_URL}"
  download_file "$ARCHIVE_URL" "${TMP_DIR}/${ASSET_NAME}"
  log_info "正在下载官方校验清单: ${SUMS_URL}"
  download_file "$SUMS_URL" "${TMP_DIR}/SHA256SUMS.txt"

  expected="$(awk -v f="$ASSET_NAME" '{ name=$2; sub(/\r$/, "", name); sub(/^\*/, "", name); sub(/^\.\//, "", name); if (name == f) { print tolower($1); exit } }' "${TMP_DIR}/SHA256SUMS.txt")"

  if [ -z "$expected" ]; then
    log_err "SHA256SUMS.txt 中未找到 ${ASSET_NAME} 的校验记录，已中止安装！"
    exit 1
  fi
  actual="$(calc_sha256 "${TMP_DIR}/${ASSET_NAME}")"
  if [ "$actual" != "$expected" ]; then
    log_err "SHA-256 完整性校验失败（文件可能损坏或被篡改）！"
    log_err "  预期: ${expected}"
    log_err "  实际: ${actual}"
    exit 1
  fi
  log_ok "SHA-256 校验通过 (${ASSET_NAME}): ${actual}"

  tar -xzf "${TMP_DIR}/${ASSET_NAME}" -C "$TMP_DIR"
  STAGED_BIN="$(find "$TMP_DIR" -type f -name 'relaymesh-relay-server' | head -n 1 || true)"
fi

if [ -z "$STAGED_BIN" ] || [ ! -f "$STAGED_BIN" ]; then
  log_err "未能在安装包中找到预编译二进制 relaymesh-relay-server！"
  exit 1
fi

# 3. 安装二进制（停服替换确保无 Text file busy 错误）
if command -v systemctl >/dev/null 2>&1 && $SUDO systemctl is-active --quiet "$SERVICE_NAME" 2>/dev/null; then
  log_info "检测到正在运行的旧版本 ${SERVICE_NAME}，先平滑停止以便更新二进制..."
  $SUDO systemctl stop "$SERVICE_NAME"
fi

$SUDO install -d -m 755 /usr/local/bin
$SUDO install -m 755 "$STAGED_BIN" "$INSTALL_BIN"
BIN_VERSION="$("$INSTALL_BIN" --version 2>/dev/null || printf 'unknown')"
log_ok "已安装预编译二进制: ${INSTALL_BIN} (${BIN_VERSION})"

# 4. 确定 CERT_CN 与 TOKEN（幂等保留既有 Token，除非显式传入或 --rotate-token）
if [ -z "$CERT_CN" ]; then
  if $SUDO test -f "$ENV_FILE"; then
    EXISTING_CN="$($SUDO grep -E '^RELAYMESH_CERT_CN=' "$ENV_FILE" 2>/dev/null | head -n 1 | cut -d= -f2- || true)"
    CERT_CN="$EXISTING_CN"
  fi
fi
if [ -z "$CERT_CN" ]; then
  log_info "未指定 --cert-cn，正在自动探测本机公网 IP..."
  CERT_CN="$(detect_public_ip)"
fi
if [ -z "$CERT_CN" ]; then
  log_err "无法自动探测本机公网 IP，请显式传入 --cert-cn <公网IP或域名>（例如 --cert-cn 203.0.113.10）。"
  exit 1
fi

if [ -z "$TOKEN" ] && [ "$ROTATE_TOKEN" -eq 0 ] && $SUDO test -f "$ENV_FILE"; then
  EXISTING_TOKEN="$($SUDO grep -E '^RELAYMESH_TOKEN=' "$ENV_FILE" 2>/dev/null | head -n 1 | cut -d= -f2- || true)"
  if [ -n "$EXISTING_TOKEN" ]; then
    TOKEN="$EXISTING_TOKEN"
    log_info "幂等复用现有集群 Token（来自 ${ENV_FILE}）。如需强制轮换请传 --rotate-token。"
  fi
fi
if [ -z "$TOKEN" ]; then
  TOKEN="$(generate_token)"
  log_info "已生成全新高强度集群鉴权 Token。"
fi

# 5. 写入加密权限受控的 /etc/relaymesh-relay/relay.env (chmod 600) 与数据目录
$SUDO install -d -m 700 "$ENV_DIR"
$SUDO install -d -m 700 "$DATA_DIR"

ENV_TMP="${TMP_DIR}/relay.env"
cat > "$ENV_TMP" <<EOF
RELAYMESH_TUNNEL_ADDR=:${PORT}
RELAYMESH_CONTROL_ADDR=:${PORT}
RELAYMESH_DATA_DIR=${DATA_DIR}
RELAYMESH_CERT_CN=${CERT_CN}
RELAYMESH_TOKEN=${TOKEN}
EOF

$SUDO install -m 600 "$ENV_TMP" "$ENV_FILE"
log_ok "已写入受保护环境配置文件: ${ENV_FILE} (chmod 600)"

# 6. 写入并启用加固版 systemd 单元
if ! command -v systemctl >/dev/null 2>&1; then
  log_err "当前系统未检测到 systemd (systemctl)，请检查是否为标准 Linux VPS。"
  exit 1
fi

UNIT_TMP="${TMP_DIR}/${SERVICE_NAME}.service"
cat > "$UNIT_TMP" <<EOF
[Unit]
Description=RelayMesh Cloud Relay Server (Single-Port TLS 1.3 + HMAC-SHA256)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=${ENV_FILE}
ExecStart=${INSTALL_BIN} --max-nodes ${MAX_NODES}
Restart=always
RestartSec=3
LimitNOFILE=65536
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
EOF

$SUDO install -m 644 "$UNIT_TMP" "$UNIT_FILE"
$SUDO systemctl daemon-reload
$SUDO systemctl enable "$SERVICE_NAME" >/dev/null 2>&1
log_ok "已注册并启用 systemd 服务: ${UNIT_FILE}"

# 7. 自动放行本机防火墙（ufw / firewalld）
FW_CONFIGURED=0
if command -v ufw >/dev/null 2>&1 && $SUDO ufw status 2>/dev/null | grep -qi "Status: active"; then
  log_info "检测到 UFW 防火墙已开启，正在放行 ${PORT}/tcp..."
  $SUDO ufw allow "${PORT}/tcp" comment "RelayMesh Relay TLS 1.3" >/dev/null
  log_ok "UFW 已放行 ${PORT}/tcp"
  FW_CONFIGURED=1
fi
if command -v firewall-cmd >/dev/null 2>&1 && $SUDO firewall-cmd --state >/dev/null 2>&1; then
  log_info "检测到 firewalld 防火墙运行中，正在永久放行 ${PORT}/tcp..."
  $SUDO firewall-cmd --permanent --add-port="${PORT}/tcp" >/dev/null
  $SUDO firewall-cmd --reload >/dev/null
  log_ok "firewalld 已永久放行 ${PORT}/tcp"
  FW_CONFIGURED=1
fi
if [ "$FW_CONFIGURED" -eq 0 ]; then
  log_info "未检测到已激活的 ufw/firewalld，无需修改本机软件防火墙。"
fi
log_warn "重要提醒：请同时在云厂商控制台【安全组 / 防火墙】中放行入站 TCP ${PORT} 端口！"

# 8. 启动服务并等待 certSha256 指纹就绪（最长 10 秒）
START_TS="$(date '+%Y-%m-%d %H:%M:%S')"
log_info "正在启动 ${SERVICE_NAME}..."
$SUDO systemctl restart "$SERVICE_NAME"

CERT_SHA256=""
for _ in 1 2 3 4 5 6 7 8 9 10; do
  if ! $SUDO systemctl is-active --quiet "$SERVICE_NAME"; then
    sleep 1
    continue
  fi
  if command -v journalctl >/dev/null 2>&1; then
    CERT_SHA256="$($SUDO journalctl -u "$SERVICE_NAME" --since "$START_TS" --no-pager 2>/dev/null \
      | grep -Eo 'certSha256=[0-9a-fA-F]{64}' | tail -n 1 | cut -d= -f2 | tr '[:upper:]' '[:lower:]' || true)"
  fi
  if [ -n "$CERT_SHA256" ]; then
    break
  fi
  sleep 1
done

# 兜底：若 journalctl 尚未落盘，直接从持久化证书提取标准 SHA-256 指纹
if [ -z "$CERT_SHA256" ] && command -v openssl >/dev/null 2>&1 && $SUDO test -f "${DATA_DIR}/relay.crt"; then
  CERT_SHA256="$($SUDO openssl x509 -in "${DATA_DIR}/relay.crt" -noout -fingerprint -sha256 2>/dev/null \
    | sed 's/^.*=//' | tr -d ':' | tr '[:upper:]' '[:lower:]' || true)"
fi

if ! $SUDO systemctl is-active --quiet "$SERVICE_NAME"; then
  log_err "${SERVICE_NAME} 启动失败！最近日志如下："
  $SUDO journalctl -u "$SERVICE_NAME" -n 30 --no-pager >&2 || true
  exit 1
fi

if [ -z "$CERT_SHA256" ]; then
  log_err "服务已启动但未能提取 certSha256 指纹，请检查 journalctl -u ${SERVICE_NAME}。"
  exit 1
fi

# 格式化地址（兼容 IPv6 字面量）
if printf '%s' "$CERT_CN" | grep -q ':' && ! printf '%s' "$CERT_CN" | grep -q '^\['; then
  RELAY_ADDR="[${CERT_CN}]:${PORT}"
else
  RELAY_ADDR="${CERT_CN}:${PORT}"
fi
QUICK_JOIN_URI="relaymesh://connect?relay=${RELAY_ADDR}&token=${TOKEN}&pin=${CERT_SHA256}"

log_ok "RelayMesh Relay 服务端部署并启动成功！"
printf '\n=== RELAYMESH RELAY SUMMARY ===\n'
printf 'RELAY_ADDR=%s\n' "$RELAY_ADDR"
printf 'RELAY_TOKEN=%s\n' "$TOKEN"
printf 'CERT_SHA256=%s\n' "$CERT_SHA256"
printf 'QUICK_JOIN_URI=%s\n' "$QUICK_JOIN_URI"
printf 'SERVICE_STATUS=active\n'
printf 'ENV_FILE=%s\n' "$ENV_FILE"
printf 'DATA_DIR=%s\n' "$DATA_DIR"
printf '===============================\n'
