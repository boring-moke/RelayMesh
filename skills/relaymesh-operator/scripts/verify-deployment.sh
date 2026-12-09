#!/usr/bin/env bash
# ==============================================================================
# RelayMesh Operator Helper: verify-deployment.sh
# 用途：端到端核验 RelayMesh 部署健康度（macOS / Linux / Git Bash）
# 核验项：
#   [1] TCP 端口连通性（默认 :33000）
#   [2] 实时 TLS 1.3 握手 + 叶证书 SHA-256 指纹强一致比对（Pin Match）
#   [3] （可选）SSH BatchMode 免密登录核验（--ssh-alias）
#   [4] （可选）本地 SOCKS5h 代理真实出口公网 IP 核验（--socks-proxy，强制远端 DNS 解析）
# ==============================================================================
set -euo pipefail

RELAY_ADDR=""
EXPECTED_PIN=""
SSH_ALIAS=""
SOCKS_PROXY=""
EXPECT_IP=""
TIMEOUT=8

PASS_COUNT=0
FAIL_COUNT=0
SKIP_COUNT=0

usage() {
  cat <<'EOF'
用法 / Usage:
  verify-deployment.sh --relay <HOST[:PORT]> [选项]

必填参数:
  --relay <HOST[:PORT]>     Relay 地址（如 relay.example.com:33000 或 203.0.113.10:33000，省略端口默认 33000）

可选参数:
  --pin-sha256 <64-HEX>     预期 Relay TLS 证书 SHA-256 指纹（用于强一致 Pinning 校验）
  --ssh-alias <ALIAS>       可选：验证 ~/.ssh/config 免密登录别名（如 relaymesh-vps）
  --socks-proxy <ADDR>      可选：验证本地 SOCKS5h 代理出口 IP（如 127.0.0.1:10808 或 socks5h://127.0.0.1:10808）
  --expect-ip <IP>          可选：与 --socks-proxy 联用，断言出口 IP 等于预期节点公网 IP
  --timeout <SEC>           单次网络检测超时秒数（默认: 8）
  -h, --help                显示此帮助信息

示例:
  ./verify-deployment.sh \
    --relay relay.example.com:33000 \
    --pin-sha256 "<64-hex>" \
    --ssh-alias relaymesh-vps \
    --socks-proxy 127.0.0.1:10808
EOF
}

record_pass() {
  PASS_COUNT=$((PASS_COUNT + 1))
  printf '[PASS] %-24s | %s\n' "$1" "$2"
}
record_fail() {
  FAIL_COUNT=$((FAIL_COUNT + 1))
  printf '[FAIL] %-24s | %s\n' "$1" "$2" >&2
}
record_skip() {
  SKIP_COUNT=$((SKIP_COUNT + 1))
  printf '[SKIP] %-24s | %s\n' "$1" "$2"
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --relay)            RELAY_ADDR="${2:-}"; shift 2 ;;
    --pin-sha256|--pin) EXPECTED_PIN="${2:-}"; shift 2 ;;
    --ssh-alias)        SSH_ALIAS="${2:-}"; shift 2 ;;
    --socks-proxy)      SOCKS_PROXY="${2:-}"; shift 2 ;;
    --expect-ip)        EXPECT_IP="${2:-}"; shift 2 ;;
    --timeout)          TIMEOUT="${2:-8}"; shift 2 ;;
    -h|--help)          usage; exit 0 ;;
    *)
      printf '[FAIL] 未知参数: %s\n' "$1" >&2
      usage
      exit 1 ;;
  esac
done

if [ -z "$RELAY_ADDR" ]; then
  printf '[FAIL] 缺少必填参数 --relay（例如 --relay relay.example.com:33000）\n' >&2
  usage
  exit 1
fi

# 剥离协议前缀
RELAY_ADDR="${RELAY_ADDR#https://}"
RELAY_ADDR="${RELAY_ADDR#http://}"
RELAY_ADDR="${RELAY_ADDR#wss://}"
RELAY_ADDR="${RELAY_ADDR#ws://}"
RELAY_ADDR="${RELAY_ADDR%/}"

# 解析 host 与 port（兼容 IPv6 [2001:db8::1]:33000 与 host:port）
RELAY_HOST=""
RELAY_PORT="33000"
if printf '%s' "$RELAY_ADDR" | grep -q '^\['; then
  RELAY_HOST="$(printf '%s' "$RELAY_ADDR" | sed 's/^\[//; s/\].*$//')"
  if printf '%s' "$RELAY_ADDR" | grep -q '\]:[0-9]\+$'; then
    RELAY_PORT="$(printf '%s' "$RELAY_ADDR" | sed 's/^.*\]:\([0-9]\+\)$/\1/')"
  fi
elif printf '%s' "$RELAY_ADDR" | grep -q ':[0-9]\+$'; then
  RELAY_HOST="${RELAY_ADDR%:*}"
  RELAY_PORT="${RELAY_ADDR##*:}"
else
  RELAY_HOST="$RELAY_ADDR"
fi

EXPECTED_PIN="$(printf '%s' "$EXPECTED_PIN" | tr '[:upper:]' '[:lower:]' | sed 's/^sha256://; s/[: ]//g')"
if [ -n "$EXPECTED_PIN" ] && ! printf '%s' "$EXPECTED_PIN" | grep -Eq '^[0-9a-f]{64}$'; then
  printf '[FAIL] --pin-sha256 格式错误（需要 64 位十六进制 SHA-256）：%s\n' "$EXPECTED_PIN" >&2
  exit 1
fi

run_with_timeout() {
  local secs="$1"
  shift
  if command -v timeout >/dev/null 2>&1; then
    timeout "$secs" "$@"
  elif command -v gtimeout >/dev/null 2>&1; then
    gtimeout "$secs" "$@"
  else
    "$@"
  fi
}

printf '==============================================================\n'
printf ' RelayMesh 端到端部署核验清单 (Target: %s:%s)\n' "$RELAY_HOST" "$RELAY_PORT"
printf '==============================================================\n'

# ------------------------------------------------------------------------------
# Check 1: TCP 端口可达性
# ------------------------------------------------------------------------------
tcp_ok=0
if command -v nc >/dev/null 2>&1; then
  if nc -z -w "$TIMEOUT" "$RELAY_HOST" "$RELAY_PORT" >/dev/null 2>&1; then
    tcp_ok=1
  fi
elif command -v curl >/dev/null 2>&1; then
  # curl 只要完成 TCP 连接即认为端口可达（TLS 握手错误码 35/51/60 等依然代表 TCP 已通，7/28 代表不可达/超时）
  rc=0
  curl -ksS --connect-timeout "$TIMEOUT" --max-time "$TIMEOUT" "https://${RELAY_HOST}:${RELAY_PORT}/" >/dev/null 2>&1 || rc=$?
  if [ "$rc" -ne 7 ] && [ "$rc" -ne 28 ] && [ "$rc" -ne 6 ]; then
    tcp_ok=1
  fi
else
  if run_with_timeout "$TIMEOUT" bash -c "exec 3<>/dev/tcp/${RELAY_HOST}/${RELAY_PORT}" >/dev/null 2>&1; then
    tcp_ok=1
  fi
fi

if [ "$tcp_ok" -eq 1 ]; then
  record_pass "1. TCP Reachability" "${RELAY_HOST}:${RELAY_PORT} 端口连通"
else
  record_fail "1. TCP Reachability" "${RELAY_HOST}:${RELAY_PORT} 无法连接（请检查 Relay 服务状态、本机防火墙及云安全组入站 TCP ${RELAY_PORT}）"
fi

# ------------------------------------------------------------------------------
# Check 2: 实时 TLS 1.3 握手 + 叶证书 SHA-256 指纹核验
# ------------------------------------------------------------------------------
LIVE_PIN=""
if [ "$tcp_ok" -eq 0 ]; then
  record_fail "2. TLS 1.3 & Cert Pin" "TCP 不通，跳过 TLS 握手"
elif ! command -v openssl >/dev/null 2>&1; then
  record_fail "2. TLS 1.3 & Cert Pin" "未找到 openssl 命令，无法执行实时 TLS 1.3 证书指纹校验"
else
  TMP_TLS="$(mktemp)"
  trap 'rm -f "${TMP_TLS:-}"' EXIT

  # 如果目标不是 IP 字面量则传递 SNI；对 IP 也允许 openssl 正常握手
  connect_target="${RELAY_HOST}:${RELAY_PORT}"
  if printf '%s' "$RELAY_HOST" | grep -q ':'; then
    connect_target="[${RELAY_HOST}]:${RELAY_PORT}"
  fi

  if run_with_timeout "$TIMEOUT" openssl s_client -connect "$connect_target" -servername "$RELAY_HOST" -tls1_3 </dev/null >"$TMP_TLS" 2>&1; then
    tls_proto="$(grep -Eo 'Protocol[[:space:]]*:[[:space:]]*TLSv[0-9.]+' "$TMP_TLS" | head -n 1 | awk -F: '{gsub(/[[:space:]]/, "", $2); print $2}' || true)"
    LIVE_PIN="$(openssl x509 -in "$TMP_TLS" -noout -fingerprint -sha256 2>/dev/null | sed 's/^.*=//' | tr -d ':' | tr '[:upper:]' '[:lower:]' || true)"

    if [ -z "$LIVE_PIN" ]; then
      record_fail "2. TLS 1.3 & Cert Pin" "TLS 1.3 握手后未能提取叶证书 SHA-256 指纹"
    elif [ -n "$EXPECTED_PIN" ]; then
      if [ "$LIVE_PIN" = "$EXPECTED_PIN" ]; then
        record_pass "2. TLS 1.3 & Cert Pin" "协议=${tls_proto:-TLSv1.3} 指纹完全匹配 (${LIVE_PIN})"
      else
        record_fail "2. TLS 1.3 & Cert Pin" "指纹不匹配！预期=${EXPECTED_PIN} 实际=${LIVE_PIN}（谨防中间人攻击或未同步新证书）"
      fi
    else
      record_pass "2. TLS 1.3 & Cert Pin" "协议=${tls_proto:-TLSv1.3} 实时指纹=${LIVE_PIN}（未传 --pin-sha256，仅校验 TLS 1.3）"
    fi
  else
    record_fail "2. TLS 1.3 & Cert Pin" "TLS 1.3 握手失败（请确认对端是 RelayMesh v2.0.0 单端口 TLS 1.3 服务）"
  fi
fi

# ------------------------------------------------------------------------------
# Check 3: （可选）SSH BatchMode 免密连通性
# ------------------------------------------------------------------------------
if [ -z "$SSH_ALIAS" ]; then
  record_skip "3. SSH BatchMode" "未传 --ssh-alias，已跳过"
elif ! command -v ssh >/dev/null 2>&1; then
  record_fail "3. SSH BatchMode" "未找到 ssh 客户端命令"
else
  ssh_out=""
  if ssh_out="$(ssh -o BatchMode=yes -o ConnectTimeout="$TIMEOUT" "$SSH_ALIAS" "echo RELAYMESH_SSH_OK" 2>/dev/null)" && printf '%s' "$ssh_out" | grep -q "RELAYMESH_SSH_OK"; then
    svc_state="$(ssh -o BatchMode=yes -o ConnectTimeout="$TIMEOUT" "$SSH_ALIAS" "systemctl is-active relaymesh-relay 2>/dev/null || echo unknown" 2>/dev/null | tr -d '[:space:]' || printf 'unknown')"
    record_pass "3. SSH BatchMode" "别名 ${SSH_ALIAS} 免密登录正常（远端 relaymesh-relay=${svc_state}）"
  else
    record_fail "3. SSH BatchMode" "别名 ${SSH_ALIAS} 免密登录失败，请先运行 setup-ssh-autologin.sh"
  fi
fi

# ------------------------------------------------------------------------------
# Check 4: （可选）SOCKS5h 代理出口公网 IP 核验
# ------------------------------------------------------------------------------
if [ -z "$SOCKS_PROXY" ]; then
  record_skip "4. SOCKS5h Egress IP" "未传 --socks-proxy，已跳过"
elif ! command -v curl >/dev/null 2>&1; then
  record_fail "4. SOCKS5h Egress IP" "未找到 curl 命令，无法验证 SOCKS5h 出口 IP"
else
  PROXY_HOSTPORT="${SOCKS_PROXY#socks5h://}"
  PROXY_HOSTPORT="${PROXY_HOSTPORT#socks5://}"
  EGRESS_IP=""
  for ep in "https://api.ipify.org" "https://ifconfig.me/ip" "https://icanhazip.com"; do
    EGRESS_IP="$(curl -fsS --connect-timeout "$TIMEOUT" --max-time "$((TIMEOUT + 4))" --socks5-hostname "$PROXY_HOSTPORT" "$ep" 2>/dev/null | tr -d '[:space:]' || true)"
    if [ -n "$EGRESS_IP" ] && printf '%s' "$EGRESS_IP" | grep -Eq '^[0-9a-fA-F.:]+$'; then
      break
    fi
    EGRESS_IP=""
  done

  if [ -z "$EGRESS_IP" ]; then
    record_fail "4. SOCKS5h Egress IP" "通过 socks5h://${PROXY_HOSTPORT} 获取出口 IP 失败（请确认总控端已连接且已绑定在线出口节点）"
  elif [ -n "$EXPECT_IP" ] && [ "$EGRESS_IP" != "$EXPECT_IP" ]; then
    record_fail "4. SOCKS5h Egress IP" "出口 IP 不符合预期！预期=${EXPECT_IP} 实际=${EGRESS_IP}"
  else
    record_pass "4. SOCKS5h Egress IP" "socks5h://${PROXY_HOSTPORT} 真实出口 IP=${EGRESS_IP}"
  fi
fi

# ------------------------------------------------------------------------------
# 汇总输出
# ------------------------------------------------------------------------------
printf '==============================================================\n'
printf ' 汇总: PASS=%d | FAIL=%d | SKIP=%d\n' "$PASS_COUNT" "$FAIL_COUNT" "$SKIP_COUNT"
if [ -n "$LIVE_PIN" ]; then
  printf ' LIVE_CERT_SHA256=%s\n' "$LIVE_PIN"
fi
printf '==============================================================\n'

if [ "$FAIL_COUNT" -gt 0 ]; then
  exit 1
fi
exit 0
