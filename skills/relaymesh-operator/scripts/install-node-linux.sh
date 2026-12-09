#!/usr/bin/env bash
# ==============================================================================
# RelayMesh Operator Helper: install-node-linux.sh
# 用途：在任意 Linux (amd64/arm64/armv7/armv6/386/riscv64) 服务器一键安装官方预编译
#       relaymesh-node-service 并注册为原生 systemd 后台服务（零编译、幂等）
# 特性：
#   - 仅下载官方 Node Release (node-v*) 预编译包或使用本地文件，绝不源码编译
#   - 下载后强制校验 SHA256SUMS.txt
#   - 支持 --quick-join "relaymesh://connect?..." 或显式 --relay / --token / --pin-sha256
#   - 零信任安全默认策略：仅开启 exit-proxy 与 builtin-browser，远程终端/桌面默认关闭
#   - 调用 relaymesh-node-service --install-service 注册 systemd 并通过 --status 验收
# ==============================================================================
set -euo pipefail

REPO="${RELAYMESH_REPO:-boring-moke/RelayMesh}"
VERSION="${RELAYMESH_VERSION:-2.0.0}"
LOCAL_ARCHIVE="${RELAYMESH_LOCAL_ARCHIVE:-}"
LOCAL_BIN="${RELAYMESH_LOCAL_BIN:-}"
DOWNLOAD_BASE_URL="${RELAYMESH_DOWNLOAD_BASE_URL:-}"
EXPECTED_SHA256="${RELAYMESH_SHA256:-}"

QUICK_JOIN=""
RELAY_ADDR="${RELAYMESH_RELAY:-}"
AUTH_TOKEN="${RELAYMESH_TOKEN:-}"
PIN_SHA256="${RELAYMESH_PIN_SHA256:-}"
NODE_NAME="${RELAYMESH_NODE_NAME:-}"
REGION="${RELAYMESH_REGION:-}"
TAGS_RAW="${RELAYMESH_TAGS:-}"
PASSCODE_POLICY="1h"
CONFIG_PATH=""
ALLOW_PRIVATE="false"
ENABLE_REMOTE_SHELL="false"
ENABLE_REMOTE_DESKTOP="false"
NO_SERVICE=0

usage() {
  cat <<'EOF'
用法 / Usage:
  install-node-linux.sh [安装包来源] [连接参数] [安全与运行选项]

安装包来源（默认自动从官方仓库 boring-moke/RelayMesh 下载，严禁源码编译）:
  --repo <OWNER/REPO>       GitHub 仓库（默认: boring-moke/RelayMesh），从 node-v<VER> 下载官方预编译包并校验 SHA256
  --version <VER>           官方 Node 版本号（默认: 2.0.0，自动兼容 v2.0.0 / node-v2.0.0）
  --local-archive <PATH>    使用本地 RelayMesh-Node-Service-<VER>-linux-<arch>.tar.gz
  --local-bin <PATH>        使用本地 relaymesh-node-service 预编译二进制
  --sha256 <HEX>            （可选）校验 --local-archive / --local-bin 的预期 SHA-256
  --download-base-url <URL> （可选）自定义下载镜像前缀

连接参数（--quick-join 或 --relay + --token + --pin-sha256 二选一）:
  --quick-join <URI>        一键接入链接，如 "relaymesh://connect?relay=relay.example.com:33000&token=...&pin=..."
  --relay <HOST:PORT>       Relay 地址（如 relay.example.com:33000 或 203.0.113.10:33000）
  --token <TOKEN>           集群鉴权 Token
  --pin-sha256 <64-HEX>     Relay TLS 1.3 证书 SHA-256 指纹（生产强烈建议必填）

节点属性与零信任策略:
  --name <NAME>             节点显示名称（默认取主机名）
  --region <REGION>         节点区域标签（如 Tokyo / Frankfurt / Home）
  --tags <T1,T2>            逗号分隔标签（如 linux,cloud）
  --passcode-policy <POL>   远程动态密钥强制轮换策略: after_session|15m|1h|6h|24h（默认: 1h）
  --config <PATH>           node-config.json 路径（root 默认 /etc/relaymesh-node/node-config.json，普通用户默认 ~/.config/RelayMeshNode/node-config.json）
  --allow-private           允许转发内网/私网目标（默认关闭 Anti-SSRF 保护开启）
  --enable-remote-shell     显式授权开启内置远程终端（默认关闭）
  --enable-remote-desktop   显式授权开启内置远程桌面（默认关闭）
  --no-service              仅安装二进制与配置，不注册 systemd 服务
  -h, --help                显示此帮助信息

示例（默认自动使用 boring-moke/RelayMesh，可省略 --repo）:
  sudo bash install-node-linux.sh \
    --version 2.0.0 \
    --quick-join "relaymesh://connect?relay=relay.example.com:33000&token=rm_xxx&pin=<64-hex>" \
    --name "Tokyo-Node-01" --region "Tokyo"

示例（显式覆盖 --repo）:
  sudo bash install-node-linux.sh \
    --repo boring-moke/RelayMesh --version 2.0.0 \
    --quick-join "relaymesh://connect?relay=relay.example.com:33000&token=rm_xxx&pin=<64-hex>" \
    --name "Tokyo-Node-01" --region "Tokyo"
EOF
}

log_info() { printf '[INFO] %s\n' "$*"; }
log_ok()   { printf '[PASS] %s\n' "$*"; }
log_warn() { printf '[WARN] %s\n' "$*" >&2; }
log_err()  { printf '[FAIL] %s\n' "$*" >&2; }

while [ "$#" -gt 0 ]; do
  case "$1" in
    --repo)                  REPO="${2:-}"; shift 2 ;;
    --version)               VERSION="${2:-}"; shift 2 ;;
    --local-archive)         LOCAL_ARCHIVE="${2:-}"; shift 2 ;;
    --local-bin)             LOCAL_BIN="${2:-}"; shift 2 ;;
    --download-base-url)     DOWNLOAD_BASE_URL="${2:-}"; shift 2 ;;
    --sha256)                EXPECTED_SHA256="${2:-}"; shift 2 ;;
    --quick-join)            QUICK_JOIN="${2:-}"; shift 2 ;;
    --relay)                 RELAY_ADDR="${2:-}"; shift 2 ;;
    --token)                 AUTH_TOKEN="${2:-}"; shift 2 ;;
    --pin-sha256|--pin)      PIN_SHA256="${2:-}"; shift 2 ;;
    --name)                  NODE_NAME="${2:-}"; shift 2 ;;
    --region)                REGION="${2:-}"; shift 2 ;;
    --tags)                  TAGS_RAW="${2:-}"; shift 2 ;;
    --passcode-policy)       PASSCODE_POLICY="${2:-}"; shift 2 ;;
    --config)                CONFIG_PATH="${2:-}"; shift 2 ;;
    --allow-private)         ALLOW_PRIVATE="true"; shift ;;
    --enable-remote-shell)   ENABLE_REMOTE_SHELL="true"; shift ;;
    --enable-remote-desktop) ENABLE_REMOTE_DESKTOP="true"; shift ;;
    --no-service)            NO_SERVICE=1; shift ;;
    -h|--help)               usage; exit 0 ;;
    *)
      log_err "未知参数: $1"
      usage
      exit 1 ;;
  esac
done

VERSION="${VERSION#node-v}"
VERSION="${VERSION#v}"

# 解析 relaymesh://connect?relay=...&token=...&pin=...
urldecode() {
  local s="${1//+/ }"
  printf '%b' "${s//%/\\x}"
}

if [ -n "$QUICK_JOIN" ]; then
  if ! printf '%s' "$QUICK_JOIN" | grep -qi '^relaymesh://[^?]*?'; then
    log_err "无效的 --quick-join URI（应为 relaymesh://connect?relay=...&token=...&pin=...）"
    exit 1
  fi
  query="${QUICK_JOIN#*\?}"
  IFS='&' read -r -a pairs <<< "$query"
  for pair in "${pairs[@]}"; do
    key="${pair%%=*}"
    val="${pair#*=}"
    val="$(urldecode "$val")"
    case "$key" in
      relay)             [ -z "$RELAY_ADDR" ] && RELAY_ADDR="$val" ;;
      token)             [ -z "$AUTH_TOKEN" ] && AUTH_TOKEN="$val" ;;
      pin|pinSha256)     [ -z "$PIN_SHA256" ] && PIN_SHA256="$val" ;;
      name)              [ -z "$NODE_NAME" ]  && NODE_NAME="$val" ;;
      region)            [ -z "$REGION" ]     && REGION="$val" ;;
      tags)              [ -z "$TAGS_RAW" ]   && TAGS_RAW="$val" ;;
    esac
  done
fi

# 规范化参数
PIN_SHA256="$(printf '%s' "$PIN_SHA256" | tr '[:upper:]' '[:lower:]' | sed 's/^sha256://; s/[: ]//g')"
case "$PASSCODE_POLICY" in
  after_session|15m|1h|6h|24h) ;;
  *)
    log_err "无效的 --passcode-policy: ${PASSCODE_POLICY}（可选值: after_session|15m|1h|6h|24h）"
    exit 1 ;;
esac

if [ -z "$LOCAL_BIN" ] && [ -z "$LOCAL_ARCHIVE" ] && [ -z "$REPO" ] && [ -z "$DOWNLOAD_BASE_URL" ]; then
  log_err "必须指定安装包来源：--repo boring-moke/RelayMesh、--local-archive <PATH> 或 --local-bin <PATH>。"
  usage
  exit 1
fi
if [ -z "$RELAY_ADDR" ] || [ -z "$AUTH_TOKEN" ]; then
  log_err "必须提供 Relay 地址与 Token（通过 --quick-join 或 --relay + --token）。"
  usage
  exit 1
fi
if [ -n "$PIN_SHA256" ] && ! printf '%s' "$PIN_SHA256" | grep -Eq '^[0-9a-f]{64}$'; then
  log_err "无效的 --pin-sha256 指纹（应为 64 位十六进制 SHA-256）：$PIN_SHA256"
  exit 1
fi
if [ -z "$PIN_SHA256" ]; then
  log_warn "未提供 --pin-sha256：仅当 Relay 使用公信 CA 证书时连接才会成功；自签证书请务必提供 --pin-sha256。"
fi

detect_arch() {
  local raw
  raw="$(uname -m)"
  case "$raw" in
    x86_64|amd64)   printf 'amd64' ;;
    aarch64|arm64)  printf 'arm64' ;;
    armv7l|armv7*)  printf 'armv7' ;;
    armv6l|armv6*)  printf 'armv6' ;;
    i386|i686)      printf '386' ;;
    riscv64)        printf 'riscv64' ;;
    *)
      log_err "不支持的 Linux CPU 架构: $raw（官方支持 amd64/arm64/armv7/armv6/386/riscv64）"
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
    log_err "未找到 curl 或 wget，请先安装其中之一，或改用 --local-archive 本地离线安装。"
    exit 1
  fi
}

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

ARCH="$(detect_arch)"
IS_ROOT=0
if [ "$(id -u)" -eq 0 ]; then
  IS_ROOT=1
fi

if [ "$IS_ROOT" -eq 1 ]; then
  INSTALL_BIN="/usr/local/bin/relaymesh-node-service"
  [ -z "$CONFIG_PATH" ] && CONFIG_PATH="/etc/relaymesh-node/node-config.json"
else
  INSTALL_BIN="${HOME}/.local/bin/relaymesh-node-service"
  [ -z "$CONFIG_PATH" ] && CONFIG_PATH="${XDG_CONFIG_HOME:-${HOME}/.config}/RelayMeshNode/node-config.json"
fi

[ -z "$NODE_NAME" ] && NODE_NAME="$(hostname 2>/dev/null || printf 'relaymesh-linux-node')"
[ -z "$REGION" ] && REGION="Default"

log_info "检测到架构: linux-${ARCH}（运行模式: $([ "$IS_ROOT" -eq 1 ] && printf 'root 系统级' || printf '普通用户级')）"

# 1. NTP 时钟同步（root 下自动启用，避免 HMAC 401）
if [ "$IS_ROOT" -eq 1 ] && command -v timedatectl >/dev/null 2>&1; then
  timedatectl set-ntp true >/dev/null 2>&1 || true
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
  STAGED_BIN="$(find "$TMP_DIR" -type f -name 'relaymesh-node-service' | head -n 1 || true)"
else
  ASSET_NAME="RelayMesh-Node-Service-${VERSION}-linux-${ARCH}.tar.gz"
  BASE_URL="$DOWNLOAD_BASE_URL"
  if [ -z "$BASE_URL" ]; then
    BASE_URL="https://github.com/${REPO}/releases/download/node-v${VERSION}"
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
  STAGED_BIN="$(find "$TMP_DIR" -type f -name 'relaymesh-node-service' | head -n 1 || true)"
fi

if [ -z "$STAGED_BIN" ] || [ ! -f "$STAGED_BIN" ]; then
  log_err "未能在安装包中找到预编译二进制 relaymesh-node-service！"
  exit 1
fi

# 3. 停止旧服务并安装二进制
if [ -x "$INSTALL_BIN" ]; then
  "$INSTALL_BIN" --stop-service --config "$CONFIG_PATH" >/dev/null 2>&1 || true
fi
mkdir -p "$(dirname "$INSTALL_BIN")"
install -m 755 "$STAGED_BIN" "$INSTALL_BIN"
BIN_VERSION="$("$INSTALL_BIN" --version 2>/dev/null || printf 'unknown')"
log_ok "已安装预编译二进制: ${INSTALL_BIN} (${BIN_VERSION})"

# 4. 幂等生成 node-config.json（若旧配置存在，保留 nodeId 与 deviceCode 确保设备身份不变）
EXISTING_NODE_ID=""
EXISTING_DEVICE_CODE=""
if [ -f "$CONFIG_PATH" ]; then
  EXISTING_NODE_ID="$(grep -Eo '"nodeId"[[:space:]]*:[[:space:]]*"[^"]*"' "$CONFIG_PATH" | head -n 1 | sed 's/.*"nodeId"[[:space:]]*:[[:space:]]*"//; s/"$//' || true)"
  EXISTING_DEVICE_CODE="$(grep -Eo '"deviceCode"[[:space:]]*:[[:space:]]*"[^"]*"' "$CONFIG_PATH" | head -n 1 | sed 's/.*"deviceCode"[[:space:]]*:[[:space:]]*"//; s/"$//' || true)"
fi
if [ -z "$EXISTING_NODE_ID" ]; then
  EXISTING_NODE_ID="node-$(od -An -tx1 -N4 /dev/urandom | tr -d ' \n')"
fi
if [ -z "$EXISTING_DEVICE_CODE" ]; then
  first_digit="$(( ($(od -An -tu1 -N1 /dev/urandom | tr -d ' \n') % 9) + 1 ))"
  raw_digits="$(od -An -tu4 -N12 /dev/urandom | tr -dc '0-9')"
  EXISTING_DEVICE_CODE="${first_digit}${raw_digits:0:8}"
fi

# 构造 tags JSON 数组
TAGS_JSON="\"linux\", \"${ARCH}\""
if [ -n "$TAGS_RAW" ]; then
  TAGS_JSON=""
  IFS=',' read -r -a tag_arr <<< "$TAGS_RAW"
  for t in "${tag_arr[@]}"; do
    t="$(printf '%s' "$t" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//')"
    [ -z "$t" ] && continue
    t_esc="$(json_escape "$t")"
    if [ -z "$TAGS_JSON" ]; then
      TAGS_JSON="\"${t_esc}\""
    else
      TAGS_JSON="${TAGS_JSON}, \"${t_esc}\""
    fi
  done
  [ -z "$TAGS_JSON" ] && TAGS_JSON="\"linux\", \"${ARCH}\""
fi

mkdir -p "$(dirname "$CONFIG_PATH")"
CFG_TMP="${TMP_DIR}/node-config.json"
cat > "$CFG_TMP" <<EOF
{
  "relayAddr": "$(json_escape "$RELAY_ADDR")",
  "authToken": "$(json_escape "$AUTH_TOKEN")",
  "nodeId": "$(json_escape "$EXISTING_NODE_ID")",
  "nodeName": "$(json_escape "$NODE_NAME")",
  "deviceCode": "$(json_escape "$EXISTING_DEVICE_CODE")",
  "remotePasscodePolicy": "$(json_escape "$PASSCODE_POLICY")",
  "region": "$(json_escape "$REGION")",
  "tags": [${TAGS_JSON}],
  "pinnedSha256": "$(json_escape "$PIN_SHA256")",
  "insecureSkipVerify": false,
  "allowPrivate": ${ALLOW_PRIVATE},
  "bandwidthLimitKbps": 0,
  "maxConcurrentStreams": 0,
  "autoConnectOnLaunch": true,
  "appPolicies": {
    "exit-proxy": true,
    "builtin-browser": true,
    "builtin-remote-desktop": ${ENABLE_REMOTE_DESKTOP},
    "builtin-remote-shell": ${ENABLE_REMOTE_SHELL}
  }
}
EOF
install -m 600 "$CFG_TMP" "$CONFIG_PATH"
log_ok "已写入零信任节点配置: ${CONFIG_PATH} (chmod 600)"

# 5. 注册并启动后台服务
RUN_MODE="not-started"
if [ "$NO_SERVICE" -eq 1 ]; then
  log_info "已指定 --no-service，跳过后台服务注册。"
  RUN_MODE="configured-only"
elif command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ] && { [ "$IS_ROOT" -eq 1 ] || systemctl --user show-environment >/dev/null 2>&1; }; then
  log_info "正在通过 relaymesh-node-service --install-service 注册并启动 systemd 后台服务..."
  "$INSTALL_BIN" --install-service --config "$CONFIG_PATH"
  RUN_MODE="systemd"
else
  log_warn "未检测到可用的 systemd 会话（常见于容器/Alpine/无 D-Bus 的普通用户 SSH），自动切换为独立后台守护模式 (--background)..."
  nohup "$INSTALL_BIN" --background --config "$CONFIG_PATH" >/dev/null 2>&1 &
  sleep 2
  RUN_MODE="background-daemon"
fi

# 6. 读取最终配置（--install-service 会补全并持久化 nodeId / deviceCode）与服务状态
FINAL_NODE_ID="$(grep -Eo '"nodeId"[[:space:]]*:[[:space:]]*"[^"]*"' "$CONFIG_PATH" | head -n 1 | sed 's/.*"nodeId"[[:space:]]*:[[:space:]]*"//; s/"$//' || true)"
FINAL_DEVICE_CODE="$(grep -Eo '"deviceCode"[[:space:]]*:[[:space:]]*"[^"]*"' "$CONFIG_PATH" | head -n 1 | sed 's/.*"deviceCode"[[:space:]]*:[[:space:]]*"//; s/"$//' || true)"

log_info "正在检查节点后台服务运行状态 (--status)..."
STATUS_JSON="$("$INSTALL_BIN" --status --config "$CONFIG_PATH" 2>/dev/null || true)"
printf '%s\n' "$STATUS_JSON"

if [ "$NO_SERVICE" -eq 0 ]; then
  if printf '%s' "$STATUS_JSON" | grep -Eq '"(running|standaloneRunning)"[[:space:]]*:[[:space:]]*true'; then
    log_ok "RelayMesh Linux 节点服务已成功上线运行！"
  else
    log_err "节点服务未能进入运行状态，请检查日志：$(dirname "$CONFIG_PATH")/service.log"
    exit 1
  fi
fi

printf '\n=== RELAYMESH NODE SUMMARY ===\n'
printf 'NODE_NAME=%s\n' "$NODE_NAME"
printf 'NODE_ID=%s\n' "$FINAL_NODE_ID"
printf 'DEVICE_CODE=%s\n' "$FINAL_DEVICE_CODE"
printf 'RELAY_ADDR=%s\n' "$RELAY_ADDR"
printf 'PIN_SHA256=%s\n' "$PIN_SHA256"
printf 'PASSCODE_POLICY=%s\n' "$PASSCODE_POLICY"
printf 'CONFIG_PATH=%s\n' "$CONFIG_PATH"
printf 'BINARY_PATH=%s\n' "$INSTALL_BIN"
printf 'RUN_MODE=%s\n' "$RUN_MODE"
printf '==============================\n'
