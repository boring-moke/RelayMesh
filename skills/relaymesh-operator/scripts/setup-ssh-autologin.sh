#!/usr/bin/env bash
# ==============================================================================
# RelayMesh Operator Helper: setup-ssh-autologin.sh
# 用途：在 macOS / Linux / Git Bash 上一键配置到 Relay VPS 的 SSH 免密登录
# 特性：零编译、幂等安全、自动生成 Ed25519 密钥、写入 ~/.ssh/config、验证 BatchMode
# 示例：
#   ./setup-ssh-autologin.sh --host 203.0.113.10 --user root --port 22 --alias relaymesh-vps
# ==============================================================================
set -euo pipefail

SSH_HOST=""
SSH_USER="root"
SSH_PORT="22"
SSH_ALIAS="relaymesh-vps"
KEY_PATH="${HOME}/.ssh/id_ed25519_relaymesh"
NO_COPY=0

usage() {
  cat <<'EOF'
用法 / Usage:
  setup-ssh-autologin.sh --host <IP_OR_DOMAIN> [选项]

必填参数:
  --host <HOST>        远端服务器公网 IP 或域名（例如 203.0.113.10 或 relay.example.com）

可选参数:
  --user <USER>        SSH 登录用户名（默认: root）
  --port <PORT>        SSH 端口（默认: 22）
  --alias <ALIAS>      写入 ~/.ssh/config 的主机别名（默认: relaymesh-vps）
  --key-path <PATH>    私钥保存路径（默认: ~/.ssh/id_ed25519_relaymesh）
  --no-copy            仅生成密钥与配置并打印远端 1 行授权命令，不交互推送公钥
  -h, --help           显示此帮助信息

示例:
  ./setup-ssh-autologin.sh --host 203.0.113.10 --user root --alias relaymesh-vps
EOF
}

log_info() { printf '[INFO] %s\n' "$*"; }
log_ok()   { printf '[PASS] %s\n' "$*"; }
log_warn() { printf '[WARN] %s\n' "$*" >&2; }
log_err()  { printf '[FAIL] %s\n' "$*" >&2; }

while [ "$#" -gt 0 ]; do
  case "$1" in
    --host)
      SSH_HOST="${2:-}"; shift 2 ;;
    --user)
      SSH_USER="${2:-}"; shift 2 ;;
    --port)
      SSH_PORT="${2:-}"; shift 2 ;;
    --alias)
      SSH_ALIAS="${2:-}"; shift 2 ;;
    --key-path)
      KEY_PATH="${2:-}"; shift 2 ;;
    --no-copy)
      NO_COPY=1; shift ;;
    -h|--help)
      usage; exit 0 ;;
    *)
      log_err "未知参数: $1"
      usage
      exit 1 ;;
  esac
done

if [ -z "$SSH_HOST" ]; then
  log_err "缺少必填参数 --host（例如 --host 203.0.113.10）"
  usage
  exit 1
fi

if ! printf '%s' "$SSH_PORT" | grep -Eq '^[0-9]+$' || [ "$SSH_PORT" -lt 1 ] || [ "$SSH_PORT" -gt 65535 ]; then
  log_err "无效的 SSH 端口: $SSH_PORT"
  exit 1
fi

if ! printf '%s' "$SSH_ALIAS" | grep -Eq '^[A-Za-z0-9._-]+$'; then
  log_err "无效的 SSH 别名（仅允许字母、数字、.、_、-）: $SSH_ALIAS"
  exit 1
fi

for cmd in ssh ssh-keygen; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    log_err "未找到系统命令: $cmd，请先安装 OpenSSH Client。"
    exit 1
  fi
done

SSH_DIR="${HOME}/.ssh"
SSH_CONFIG="${SSH_DIR}/config"
PUB_KEY_PATH="${KEY_PATH}.pub"

mkdir -p "$SSH_DIR"
chmod 700 "$SSH_DIR" 2>/dev/null || true

# 1. 幂等生成 Ed25519 密钥
if [ -f "$KEY_PATH" ] && [ -f "$PUB_KEY_PATH" ]; then
  log_info "已检测到现有 RelayMesh SSH 密钥，直接复用: $KEY_PATH"
else
  mkdir -p "$(dirname "$KEY_PATH")"
  log_info "正在生成新的 Ed25519 SSH 密钥: $KEY_PATH"
  ssh-keygen -t ed25519 -N "" -C "relaymesh-operator-${SSH_ALIAS}" -f "$KEY_PATH"
fi

chmod 600 "$KEY_PATH" 2>/dev/null || true
chmod 644 "$PUB_KEY_PATH" 2>/dev/null || true

PUB_KEY_CONTENT="$(tr -d '\r\n' < "$PUB_KEY_PATH")"
if [ -z "$PUB_KEY_CONTENT" ]; then
  log_err "公钥文件为空: $PUB_KEY_PATH"
  exit 1
fi

# 2. 幂等写入/更新 ~/.ssh/config
MARKER_START="# >>> relaymesh-operator:${SSH_ALIAS} >>>"
MARKER_END="# <<< relaymesh-operator:${SSH_ALIAS} <<<"

TMP_CFG="$(mktemp)"
trap 'rm -f "$TMP_CFG"' EXIT

if [ -f "$SSH_CONFIG" ]; then
  awk -v s="$MARKER_START" -v e="$MARKER_END" '
    $0 == s { skip = 1; next }
    $0 == e { skip = 0; next }
    !skip { print }
  ' "$SSH_CONFIG" > "$TMP_CFG"
else
  : > "$TMP_CFG"
fi

# 如果存在尾随内容且没有空行分隔，补一行空行
if [ -s "$TMP_CFG" ]; then
  printf '\n' >> "$TMP_CFG"
fi

cat >> "$TMP_CFG" <<EOF
${MARKER_START}
Host ${SSH_ALIAS}
    HostName ${SSH_HOST}
    User ${SSH_USER}
    Port ${SSH_PORT}
    IdentityFile ${KEY_PATH}
    IdentitiesOnly yes
    ServerAliveInterval 30
    ServerAliveCountMax 3
    ConnectTimeout 10
    StrictHostKeyChecking accept-new
${MARKER_END}
EOF

mv "$TMP_CFG" "$SSH_CONFIG"
chmod 600 "$SSH_CONFIG" 2>/dev/null || true
log_ok "已幂等更新 SSH 配置: ${SSH_CONFIG} (Host ${SSH_ALIAS} -> ${SSH_USER}@${SSH_HOST}:${SSH_PORT})"

# 构造远端手动授权 1 行命令（用于云厂商 Web VNC 控制台或非交互终端）
REMOTE_ONE_LINER="mkdir -p ~/.ssh && chmod 700 ~/.ssh && touch ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && { grep -qxF '${PUB_KEY_CONTENT}' ~/.ssh/authorized_keys || printf '%s\n' '${PUB_KEY_CONTENT}' >> ~/.ssh/authorized_keys; }"

# 3. 检查是否已经免密连通
check_batch_login() {
  local out=""
  if out="$(ssh -o BatchMode=yes -o ConnectTimeout=8 "$SSH_ALIAS" "echo RELAYMESH_SSH_OK" 2>/dev/null)"; then
    if printf '%s' "$out" | grep -q "RELAYMESH_SSH_OK"; then
      return 0
    fi
  fi
  return 1
}

if check_batch_login; then
  log_ok "SSH 免密登录已生效，无需重复推送公钥！"
  printf '\n=== RELAYMESH SSH SUMMARY ===\n'
  printf 'SSH_ALIAS=%s\n' "$SSH_ALIAS"
  printf 'SSH_TARGET=%s@%s:%s\n' "$SSH_USER" "$SSH_HOST" "$SSH_PORT"
  printf 'KEY_PATH=%s\n' "$KEY_PATH"
  printf 'STATUS=READY\n'
  exit 0
fi

# 4. 推送公钥到远端服务器
if [ "$NO_COPY" -eq 1 ]; then
  log_info "已启用 --no-copy，跳过自动推送公钥。"
else
  if [ -t 0 ]; then
    log_info "即将把公钥推送到 ${SSH_USER}@${SSH_HOST}:${SSH_PORT}（首次需要输入一次服务器登录密码）..."
    if command -v ssh-copy-id >/dev/null 2>&1; then
      if ! ssh-copy-id -i "$PUB_KEY_PATH" -p "$SSH_PORT" -o StrictHostKeyChecking=accept-new "${SSH_USER}@${SSH_HOST}"; then
        log_warn "ssh-copy-id 推送未完成，将输出手动授权命令。"
      fi
    else
      if ! ssh -p "$SSH_PORT" -o StrictHostKeyChecking=accept-new "${SSH_USER}@${SSH_HOST}" "$REMOTE_ONE_LINER"; then
        log_warn "通过 ssh 推送公钥未完成，将输出手动授权命令。"
      fi
    fi
  else
    log_warn "当前非交互式终端（无 TTY），跳过密码输入提示。"
  fi
fi

# 5. 最终验证 BatchMode 免密登录
if check_batch_login; then
  log_ok "验证成功：ssh -o BatchMode=yes ${SSH_ALIAS} \"echo RELAYMESH_SSH_OK\" 返回正常！"
  printf '\n=== RELAYMESH SSH SUMMARY ===\n'
  printf 'SSH_ALIAS=%s\n' "$SSH_ALIAS"
  printf 'SSH_TARGET=%s@%s:%s\n' "$SSH_USER" "$SSH_HOST" "$SSH_PORT"
  printf 'KEY_PATH=%s\n' "$KEY_PATH"
  printf 'STATUS=READY\n'
  exit 0
else
  log_warn "尚未完成远端公钥授权。请在云厂商 Web 控制台或远端 VPS 终端执行以下 1 行命令："
  printf '\n%s\n\n' "$REMOTE_ONE_LINER"
  log_info "执行完成后，再运行以下命令确认免密生效："
  printf '  ssh -o BatchMode=yes %s "echo RELAYMESH_SSH_OK"\n' "$SSH_ALIAS"
  exit 2
fi
