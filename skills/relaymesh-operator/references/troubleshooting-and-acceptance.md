# RelayMesh v2.0.0 新手实战排错手册、端到端验收门禁与安全红线

> **适用对象**：执行 RelayMesh v2.0.0 端到端部署与运维的 AI Agent（Claude Code / Codex / Cursor / Antigravity / Windsurf / OpenClaw）。  
> **核心准则**：**零源码编译**（全流程仅使用官方预编译 Release 二进制 `master-v*` / `node-v*` 并校验 `SHA256SUMS.txt`）· **先诊断再修复** · **7 项门禁全绿才可宣布交付完成**。

---

## Agent 自愈排错原则（Self-Healing Protocol）

1. **先查表定位，再只读诊断，最后最小化修复**：遇到任何报错，先按下方索引表命中对应条目，优先执行只读命令确认根因，避免盲目重启或重装。
2. **绝不引导源码编译**：遇到缺失文件、架构不匹配或运行失败时，只重新核对并下载对应 OS/Arch 的官方预编译 Release 包，**绝不**让新手安装 Go、Node.js、pnpm 或 Wails。
3. **尊重人工接管边界**：涉及云厂商控制台登录、实名 KYC、CAPTCHA 人机验证、短信/邮箱 OTP 或付费下单时，立即暂停并给出清晰操作指引，待用户完成后无缝继续。
4. **严守零信任边界**：远控权限开关默认关闭、节点端撤销授权触发 `revoked` 断链帧后，绝不尝试绕过或静默重连。

---

## 快速故障定位索引（16 大高频踩坑）

| 编号 | 典型现象 / 报错关键词 | 所属环节 |
| :--- | :--- | :--- |
| [#01](#01-连接中继超时io-timeout--connection-refused) | `i/o timeout` / `connection refused` / 中继死活连不上 | 网络与防火墙 |
| [#02](#02-浏览器访问-httpip33000healthz-没反应或乱码) | 浏览器打开 `http://<ip>:33000/healthz` 无响应、乱码或 `Empty reply` | 中继单端口 TLS |
| [#03](#03-握手报-401-unauthorized--timestamp-out-of-range--invalid-proof) | `401 Unauthorized` / `timestamp outside allowed window` / `proof mismatch` | 时钟同步与鉴权 |
| [#04](#04-tls-证书指纹不匹配tls-certificate-fingerprint-mismatch) | `tls certificate fingerprint mismatch` / `pin mismatch` | TLS 证书固定 |
| [#05](#05-windows-远程桌面连上了但画面全黑session-0-隔离坑) | Windows 远程桌面已连接但画面纯黑 / 无法抓屏 | Windows 会话隔离 |
| [#06](#06-主控端看到节点在线但远程桌面远程终端按钮是灰色的) | 节点在线但远控按钮灰显 / `StatusErrAppDenied (8)` | 零信任默认拒绝 |
| [#07](#07-输入设备码或动态密钥连不上--提示安全锁定-60-秒) | 认证失败 / 提示「已安全锁定 60 秒」 | 防爆破锁定机制 |
| [#08](#08-动态密钥明明刚复制怎么就失效了) | 刚复制的 8 位动态密钥提示无效或已过期 | 动态密钥轮换策略 |
| [#09](#09-macos-双击提示已损坏无法打开或无法验证开发者) | macOS 提示“已损坏，无法打开”或“无法验证开发者” | macOS Gatekeeper |
| [#10](#10-macos-连上桌面只能看画面不能点鼠标--黑屏) | macOS 远控只能看不能点鼠标 / 黑屏或仅见壁纸 | macOS 隐私权限 |
| [#11](#11-windows-smartscreen-弹窗拦截--杀毒软件误报) | “Windows 已保护你的电脑” / Defender 隔离程序 | Windows 安全拦截 |
| [#12](#12-隔离浏览器点启动没反应--找不到浏览器) | 点击隔离浏览器无反应 / `no supported browser executable detected` | 浏览器路径探测 |
| [#13](#13-代理连上了但查-ip-还是本机-ipdns-泄漏或未走-socks5h) | 代理已开启但外网 IP 仍是本机 IP / `HTTP 503` / `0x04` | 代理协议与 Kill Switch |
| [#14](#14-远程桌面没有声音--中文打字异常) | 远控无声音 / 远端窗口打不出中文或乱码 | 音频与 IME 输入法 |
| [#15](#15-android-节点锁屏几分钟后掉线) | Android 手机息屏或切后台几分钟后离线 | 移动端后台保活 |
| [#16](#16-国内云服务器下载-github-release-极慢或超时) | VPS `curl` 下载 GitHub Release 超时 / `Connection reset` | 跨境二进制分发 |

---

## 第一部分：16 大新手实战踩坑排错矩阵

### #01 连接中继超时（`i/o timeout` / `connection refused`）

- **典型报错 / 现象**：
  - 节点或主控端日志出现 `dial tcp 203.0.113.10:33000: i/o timeout`、`context deadline exceeded` 或 `connect: connection refused`。
  - Master 顶部状态一直停留在「连接中」或「中继离线」。
- **根因**：
  - `i/o timeout` 90% 是**双层防火墙之一未放行 `33000/TCP`**：① 云厂商控制台安全组 / 轻量应用服务器防火墙；② VPS 操作系统本地防火墙（UFW / firewalld / iptables）。
  - `connection refused` 通常是 `relaymesh-relay-server` 进程未启动、崩溃重启中，或误绑定到了 `127.0.0.1:33000` 而非 `:33000`。
- **诊断命令**：
  ```powershell
  # 本机（Windows PowerShell）测试公网 33000/TCP 连通性
  Test-NetConnection -ComputerName 203.0.113.10 -Port 33000
  ```
  ```bash
  # 本机（macOS / Linux）测试公网 33000/TCP 连通性
  nc -vz -w 5 203.0.113.10 33000

  # 登录中继 VPS 排查进程监听与本地防火墙
  ssh relaymesh-relay '
    sudo systemctl status relaymesh-relay --no-pager -l | head -n 20
    sudo ss -tlnp | grep 33000 || echo "NOT_LISTENING"
    sudo ufw status 2>/dev/null || true
    sudo firewall-cmd --list-ports 2>/dev/null || true
    sudo iptables -S INPUT | grep -E "33000|DROP|REJECT" || true
  '
  ```
- **一键修复方案**：
  1. **VPS 本地防火墙放行 `33000/TCP`**（按系统二选一）：
     ```bash
     # Ubuntu / Debian (UFW)
     ssh relaymesh-relay "sudo ufw allow 33000/tcp && sudo ufw status"

     # CentOS / Rocky / Alma / RHEL (firewalld)
     ssh relaymesh-relay "sudo firewall-cmd --permanent --add-port=33000/tcp && sudo firewall-cmd --reload && sudo firewall-cmd --list-ports"

     # 纯 iptables（无 UFW/firewalld 时）
     ssh relaymesh-relay "sudo iptables -I INPUT -p tcp --dport 33000 -j ACCEPT"
     ```
  2. **若进程未监听**：确认 systemd 单元文件中为 `--tunnel-addr :33000 --control-addr :33000`，然后 `ssh relaymesh-relay "sudo systemctl restart relaymesh-relay"`。
  3. **若本机测仍 `timeout`（VPS 本地已放行且已监听）**：必为**云厂商安全组 / 轻量防火墙**拦截！立即引导用户在云厂商网页控制台 → 防火墙/安全组 → 新增入站规则：**协议 `TCP`、端口 `33000`、来源 `0.0.0.0/0`**，保存后复测连通性。

---

### #02 浏览器访问 `http://<ip>:33000/healthz` 没反应或乱码

- **典型报错 / 现象**：
  - 浏览器或 `curl` 访问 `http://203.0.113.10:33000/healthz` 出现 `Empty reply from server`、`ERR_EMPTY_RESPONSE`、连接被直接关闭或返回二进制乱码。
- **根因**：
  - RelayMesh v2.0.0 采用**单端口全 TLS 1.3 多路复用**（控制面 HTTPS/WSS 与数据面 Yamux 共用 `:33000`，默认 `allowPlainHTTP=false` 彻底禁用明文 HTTP）。明文 HTTP 请求撞上 TLS 1.3 握手层会直接失败。
- **诊断命令**：
  ```bash
  # 用 TLS 1.3 + HTTPS 探测健康检查接口（自签证书验证连通时加 -k）
  curl -sk --tlsv1.3 https://203.0.113.10:33000/healthz
  # 正常应返回：{"status":"ok"}
  ```
- **一键修复方案**：
  1. 任何健康检查与控制面请求**必须使用 `https://`**（而非 `http://`）。
  2. 若需要验证真实 TLS 证书身份而非仅 `-k` 探活，用 `openssl` 现场提取远端证书 SHA-256 指纹并与中继日志 `certSha256` 比对：
     ```bash
     openssl s_client -connect 203.0.113.10:33000 -tls1_3 </dev/null 2>/dev/null \
       | openssl x509 -noout -fingerprint -sha256 \
       | sed 's/^.*=//;s/://g' | tr 'A-F' 'a-f'
     ```
  3. **严禁**为了省事在中继启动参数添加 `--allow-plain-http`。

---

### #03 握手报 `401 Unauthorized` / `timestamp out of range` / `invalid proof`

- **典型报错 / 现象**：
  - 控制面返回 `401 Unauthorized`，或隧道/节点日志报：`handshake timestamp outside allowed window`、`timestamp out of range`、`handshake authentication proof mismatch`、`invalid proof`。
  - 连续失败 20 次（5 分钟内）后触发中继 per-IP `AuthGuard`，出现 60 秒临时拒绝。
- **根因**：
  - RelayMesh 使用 **HMAC-SHA256 挑战-时间戳-Nonce 抗重放认证**（绝不明文传输集群密钥），默认严格时钟偏差窗口为 **±120 秒（±2 分钟，防重放窗口 5 分钟）**。VPS 或用户本机系统时间不准即被拒。
  - 次因：两端 `--token` 不一致（多出空格/换行或大小写错位）。
- **诊断命令**：
  ```bash
  # 同时比对本机（macOS/Linux）与中继 VPS 的 UTC Unix 时间戳（差值应 < 10 秒）
  echo "Local UTC: $(date -u +%s)"
  ssh relaymesh-relay 'echo "Relay UTC: $(date -u +%s)"; timedatectl status | grep -E "System clock|NTP"'
  ```
  ```powershell
  # Windows 本机查看 UTC Unix 时间戳
  [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
  ```
- **一键修复方案**：
  1. **中继 VPS 开启 NTP 自动校时**：
     ```bash
     ssh relaymesh-relay "sudo timedatectl set-ntp true && (sudo chronyc makestep 2>/dev/null || sudo systemctl restart systemd-timesyncd 2>/dev/null || true) && timedatectl status"
     ```
  2. **用户本机强制同步时间**：
     - **Windows（管理员 PowerShell）**：
       ```powershell
       Start-Service w32time -ErrorAction SilentlyContinue
       w32tm /resync /force
       ```
     - **macOS**：
       ```bash
       sudo sntp -sS time.apple.com
       ```
     - **Linux**：
       ```bash
       sudo timedatectl set-ntp true
       ```
  3. **核对 Token 一致性**：检查 VPS `/etc/relaymesh-relay/relay.env`（或 systemd 配置）中的 `RELAYMESH_TOKEN` / `--token` 与节点/主控端是否完全一致（无前后空格）；如刚触发 60 秒 IP 冷却，修正后等待 60 秒再连即可。

---

### #04 TLS 证书指纹不匹配（`tls certificate fingerprint mismatch`）

- **典型报错 / 现象**：
  - 节点或主控端日志报：`tls certificate fingerprint mismatch (got xxxx...)` 或 `tls certificate pin mismatch`。
- **根因**：
  - ① 中继 VPS 重装/删除了 `/var/lib/relaymesh-relay/relay.crt` 导致生成了新证书，但客户端仍填着旧指纹；
  - ② 启动中继时漏传 `--data-dir /var/lib/relaymesh-relay`，每次重启都生成临时内存证书导致指纹漂移；
  - ③ 手动复制指纹时引入了非 hex 字符、截断（不足 64 位）或粘贴错位。
- **诊断命令**：
  ```bash
  # 1. 检查中继日志打印的权威 certSha256 与持久化证书文件
  ssh relaymesh-relay '
    sudo journalctl -u relaymesh-relay -n 100 --no-pager | grep -o "certSha256=[0-9a-fA-F]*" | tail -n 1
    ls -la /var/lib/relaymesh-relay/relay.crt /var/lib/relaymesh-relay/relay.key
    openssl x509 -in /var/lib/relaymesh-relay/relay.crt -noout -fingerprint -sha256 | sed "s/^.*=//;s/://g" | tr "A-F" "a-f"
  '
  ```
- **一键修复方案**：
  1. 确认中继 systemd 启动参数**明确包含 `--data-dir /var/lib/relaymesh-relay`**（确保证书持久落盘，后续重启指纹永不变）。
  2. 提取干净的 **64 位小写纯十六进制**（无 `sha256:` 前缀、无冒号、无空格、无换行）：
     ```bash
     PIN=$(ssh relaymesh-relay "openssl x509 -in /var/lib/relaymesh-relay/relay.crt -noout -fingerprint -sha256" | sed 's/^.*=//;s/[:[:space:]]//g' | tr 'A-F' 'a-f')
     echo "CLEAN_PIN=$PIN (len=${#PIN})"   # len 必须严格等于 64
     ```
  3. 更新节点端 `--pin-sha256 "$PIN"`（或 `node-config.json` 中的 `"pinnedSha256"`）与 Master 端中继配置，并重新分发 `relaymesh://connect?relay=<HOST>:33000&token=<TOKEN>&pin=<PIN>`。

---

### #05 Windows 远程桌面连上了但画面全黑（Session 0 隔离坑！）

- **典型报错 / 现象**：
  - Master 成功通过设备码 + 动态密钥连入 Windows 节点的远程桌面，会话状态显示「已连接」，但画布**全黑**、无画面刷新或抓屏失败。
- **根因**：
  - 用户将 `relaymesh-node-service.exe` 注册成了 **Windows SCM 系统服务（`RelayMeshNodeService`）**。Windows 自 Vista 起实行 **Session 0 隔离**：SCM 系统服务运行在非交互的 Session 0，操作系统内核禁止其直接访问当前用户登录的图形桌面（Session 1+），因此无法抓屏或注入键鼠。
  - **架构选型铁律**：Windows SCM 系统服务仅适合纯代理/命令行服务器；**需要远程桌面抓屏的 Windows 电脑必须运行在「免管理员独立后台进程模式（当前用户桌面会话）」**！
- **诊断命令**：
  ```powershell
  # 查看节点后台运行模式（若 mode 为 os-service 即踩中 Session 0 坑）
  .\relaymesh-node-service.exe --status
  sc.exe query RelayMeshNodeService
  ```
- **一键修复方案**：
  ```powershell
  # 1. 停止并卸载 Windows SCM 系统服务（需管理员权限窗口执行一次）
  .\relaymesh-node-service.exe --stop-service
  .\relaymesh-node-service.exe --uninstall-service

  # 2. 在当前普通用户桌面会话下，改为「免管理员独立后台进程模式」启动（立刻出画面！）
  .\relaymesh-node-service.exe --background
  .\relaymesh-node-service.exe --status   # 确认 "mode": "standalone" 且 "standaloneRunning": true
  ```
  - 也可直接在图形界面 `RelayMesh-Node-UI.exe` 中：切到「专家模式 → 后台服务」卸载系统服务，再回到极简模式点击 **「一键上线接入」**，并在专家模式打开 **「随当前用户登录自动启动」**——此后关掉 UI 窗口依然持续在线且远程桌面秒出高清画面！

---

### #06 主控端看到节点在线，但「远程桌面」/「远程终端」按钮是灰色的

- **典型报错 / 现象**：
  - 节点卡片显示在线且延迟正常，但「远程桌面」「远程终端」按钮置灰不可点；或通过 API/直连报错 `application connection denied by exit node policy`（协议错误码 `StatusErrAppDenied = 8`）。
- **根因**：
  - **RelayMesh 零信任默认拒绝机制（Default-Deny）**：高危远控能力 `builtin-remote-desktop` 与 `builtin-remote-shell` 出厂默认关闭，必须由被控端用户主动授权开启。
- **诊断命令**：
  ```powershell
  # Windows 查看节点持久化策略（优先 ProgramData，其次 APPDATA）
  Get-Content "$env:ProgramData\RelayMeshNode\node-config.json" -ErrorAction SilentlyContinue
  Get-Content "$env:APPDATA\RelayMeshNode\node-config.json" -ErrorAction SilentlyContinue
  ```
  ```bash
  # macOS / Linux 查看节点持久化策略
  cat "$HOME/Library/Application Support/RelayMeshNode/node-config.json" 2>/dev/null || \
  cat "$HOME/.config/RelayMeshNode/node-config.json" 2>/dev/null
  ```
- **一键修复方案**：
  - **桌面节点（推荐）**：请用户在被控机打开 `RelayMesh-Node-UI`，手动拨开 **「内置远程桌面控制」** 和/或 **「内置远程命令行控制」** 开关，策略会在 **1 秒内热同步**至 Master，灰色按钮立刻点亮！
  - **无头 Linux/macOS 服务器（仅在用户明确授权后操作）**：编辑对应 `node-config.json`，在 `"appPolicies"` 中显式开启所需项（保存后 `relaymesh-node-service` 自动热重载，无需重启）：
    ```json
    "appPolicies": {
      "exit-proxy": true,
      "builtin-browser": true,
      "builtin-remote-desktop": false,
      "builtin-remote-shell": true
    }
    ```

---

### #07 输入设备码或动态密钥连不上 / 提示「安全锁定 60 秒」

- **典型报错 / 现象**：
  - 认证弹窗提示：`设备码不匹配`、`动态密钥校验失败`，或提示：`连接码尝试次数过多，已安全锁定，请 XX 秒后使用新密钥重试` / `连接密钥已自动刷新并锁定 60 秒`。
- **根因**：
  - 零信任防暴力破解保护生效：**连续 5 次认证失败**会自动强制轮换全新的 8 位动态密钥，并将该节点远控认证锁定 **60 秒**。
- **诊断命令**：
  ```powershell
  # 查看节点后台日志定位具体拒绝原因
  Get-Content "$env:ProgramData\RelayMeshNode\service.log" -Tail 30 -ErrorAction SilentlyContinue
  ```
  ```bash
  # Linux / macOS 查看节点后台日志
  tail -n 30 ~/.config/RelayMeshNode/service.log 2>/dev/null || \
  tail -n 30 ~/Library/Application\ Support/RelayMeshNode/service.log 2>/dev/null
  ```
- **一键修复方案**：
  1. **立即停止重试并等待满 60 秒**（冷却期间任何请求都会被直接拒绝）。
  2. 冷却结束后，到节点端 `RelayMesh-Node-UI` 读取**自动刷新后的最新 8 位动态密钥**（切勿再用刚才旧的密钥！），并核对 **9 位专属设备码**无误后重新发起连接。

---

### #08 动态密钥明明刚复制怎么就失效了

- **典型报错 / 现象**：
  - 刚从节点端复制下来的 8 位动态密钥，过一会儿或断开重连时立刻提示校验失败。
- **根因**：
  - RelayMesh **强制启用动态密钥轮换策略（严禁永久静态密码）**：
    - 若节点端策略设为 `after_session`（每次断开连接后立即刷新），只要上一次会话一断开，原密钥立刻作废；
    - 或复制时恰好临近 `15m` / `1h` / `6h` / `24h` 倒计时归零，自动换新；
    - 或节点后台进程被重启（动态密钥仅存于内存、绝不落盘明文，重启即重新生成）。
- **诊断命令**：
  - 查看节点 `RelayMesh-Node-UI` 动态密钥卡片下方的**刷新策略下拉框**与**实时倒计时**，或查看 `node-config.json` 中的 `"remotePasscodePolicy"` 字段。
- **一键修复方案**：
  1. 直接在节点端点击动态密钥右侧的「复制」获取当前最新 8 位密钥即可连接。
  2. 若用户需要短时间内多次反复连接本人常用电脑，可将节点端强制刷新策略设为 **`每 1 小时强制刷新（1h，推荐）`** 或 **`每 6 小时强制刷新（6h）`**（命令行对应 `--passcode-policy 1h`）。向用户解释：**不存在永久密码是刻意设计的安全底线**。

---

### #09 macOS 双击提示“已损坏，无法打开”或“无法验证开发者”

- **典型报错 / 现象**：
  - macOS 双击 `RelayMesh.app` / `RelayMesh-Node-UI.app` 或运行命令行二进制时弹窗提示：`“RelayMesh”已损坏，无法打开。你应该将它移到废纸篓` 或 `无法打开“relaymesh-node-service”，因为 Apple 无法检查其是否包含恶意软件`。
- **根因**：
  - 从 GitHub / 浏览器下载的归档包会被 macOS Gatekeeper 自动打上 `com.apple.quarantine` 隔离扩展属性。
- **诊断命令**：
  ```bash
  xattr -l /Applications/RelayMesh.app 2>/dev/null || xattr -l ./relaymesh-node-service
  # 输出中若出现 com.apple.quarantine 即为 Gatekeeper 拦截
  ```
- **一键修复方案**：
  ```bash
  # 1. 先核对官方 SHA256SUMS.txt 确认文件完整且未经篡改！
  shasum -a 256 -c SHA256SUMS.txt --ignore-missing

  # 2. 清除隔离属性并确保具备可执行权限
  xattr -dr com.apple.quarantine /Applications/RelayMesh.app
  # 若为节点端二进制或包目录：
  xattr -dr com.apple.quarantine ./RelayMesh-Node-Desktop-Bundle-* ./relaymesh-node-service 2>/dev/null || true
  chmod +x ./relaymesh-node-service 2>/dev/null || true
  ```
  - 若系统弹窗仍要求二次确认，引导用户打开 **系统设置 → 隐私与安全性**，滑到底部点击 **「仍要打开」** 即可。

---

### #10 macOS 连上桌面只能看画面不能点鼠标 / 黑屏

- **典型报错 / 现象**：
  - Master 连入 macOS 节点远程桌面后，画面漆黑/只看到桌面壁纸看不到应用窗口，或者能看到完整画面但鼠标点击、键盘输入完全没反应。
- **根因**：
  - macOS TCC（Transparency, Consent, and Control）隐私护栏拦截：
    - 缺 **「屏幕录制（Screen Recording）」** 权限 → 黑屏或仅见壁纸；
    - 缺 **「辅助功能（Accessibility）」** 权限 → 只能看画面，无法控制鼠标键盘。
- **诊断命令**：
  - 确认节点服务是以当前桌面用户会话启动（而非脱离 GUI 会话的纯 root 守护进程），并在 macOS 系统设置中检查授权状态。
- **一键修复方案**（人工操作 30 秒完成）：
  1. 打开 macOS **系统设置 → 隐私与安全性 → 屏幕录制**，点 `+` 添加并勾选 `RelayMesh-Node-UI` / `relaymesh-node-service`（如从终端启动，也勾选对应终端应用）。
  2. 打开 **系统设置 → 隐私与安全性 → 辅助功能**，同样勾选上述程序。
  3. **必须完全退出并重新启动**节点进程（macOS 隐私授权仅在进程重启后生效），重新连接即可正常看画面并操作键鼠。

---

### #11 Windows SmartScreen 弹窗拦截 / 杀毒软件误报

- **典型报错 / 现象**：
  - 双击 `RelayMesh.exe` 或 `RelayMesh-Node-UI.exe` 弹出蓝色 **“Windows 已保护你的电脑”** 窗口；或 `relaymesh-node-service.exe` 解压后瞬间消失/提示“操作无法成功完成，因为文件包含病毒或潜在的垃圾软件”。
- **根因**：
  - 从互联网下载的可执行文件带有 `Zone.Identifier`（Mark-of-the-Web）标记触发 SmartScreen；且纯 Go 编译的反向隧道与远控程序常被杀软启发式规则误判。
- **诊断命令**：
  ```powershell
  # 1. 检查下载隔离标记
  Get-Item .\RelayMesh.exe -Stream * -ErrorAction SilentlyContinue

  # 2. 严格核对官方 SHA256SUMS.txt 确认 100% 为官方原版、绝非恶意文件！
  Get-FileHash -Algorithm SHA256 .\RelayMesh-Master-Desktop-*.zip
  Select-String -Path .\SHA256SUMS.txt -Pattern "RelayMesh-Master-Desktop"
  ```
- **一键修复方案**：
  1. **首要前提**：必须先比对官方 `SHA256SUMS.txt` 哈希值完全一致！不一致立刻删除重下，绝不放行。
  2. 验真通过后，批量解除 Windows 下载标记：
     ```powershell
     Get-ChildItem -Path C:\RelayMesh -Recurse | Unblock-File
     ```
  3. 若 SmartScreen 仍弹出，引导用户点 **「更多信息 → 仍要运行」**。
  4. 若 Windows Defender / 第三方杀软持续误杀，**仅将 RelayMesh 专用工作目录**（如 `C:\RelayMesh`）加入杀软白名单/排除项（绝不关闭整个杀软或放行整个 `Downloads` 文件夹）。

---

### #12 隔离浏览器点启动没反应 / 找不到浏览器

- **典型报错 / 现象**：
  - 在 Master 点击节点的「隔离浏览器」按钮无窗口弹出，或日志/API 返回 `no supported browser executable detected` / `no browser detected` / `browser executable not found`。
- **根因**：
  - 本机未安装 Chrome / Edge / Brave / Chromium，或浏览器安装在非默认自定义路径/绿色便携目录，导致自动扫描未命中。
- **诊断命令**：
  ```powershell
  # Windows 检测常见浏览器路径
  @(
    "$env:ProgramFiles\Google\Chrome\Application\chrome.exe",
    "${env:ProgramFiles(x86)}\Google\Chrome\Application\chrome.exe",
    "$env:LOCALAPPDATA\Google\Chrome\Application\chrome.exe",
    "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe",
    "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe"
  ) | Where-Object { Test-Path $_ }
  ```
  ```bash
  # macOS / Linux 检测常见浏览器
  which google-chrome chromium chromium-browser microsoft-edge brave-browser 2>/dev/null || \
  ls -d "/Applications/Google Chrome.app" "/Applications/Microsoft Edge.app" "/Applications/Brave Browser.app" 2>/dev/null
  ```
- **一键修复方案**：
  1. 若本机确实没有 Chromium 内核浏览器，引导用户安装 Chrome / Edge / Brave。
  2. 若已安装在自定义路径：
     - **图形界面**：打开 Master → 点击右上角 **「专家模式」→「多应用中心 / 浏览器设置」**，编辑 `builtin-browser` 模板，填入实际浏览器完整路径并保存。
     - **API 方式**：通过 `POST http://127.0.0.1:19800/api/v1/apps`（携带 `Authorization: Bearer <API_KEY>`）写入自定义 `executable` 完整路径。

---

### #13 代理连上了但查 IP 还是本机 IP（DNS 泄漏或未走 `socks5h`）

- **典型报错 / 现象**：
  - 节点在线、代理端口已打开，但用 `curl` 或外部应用访问 `ipinfo.io` / `httpbin.org/ip` 返回的仍是本机 IP，或访问海外站点提示 DNS 解析失败；或收到 `HTTP 503` / SOCKS5 `0x04 Host Unreachable`。
- **根因**：
  - ① 客户端用了 `socks5://`（本机先解析 DNS，造成 DNS 泄漏或解析污染）而非 **`socks5h://`**（域名原样发给远端节点解析）；
  - ② 目标节点离线、被开启了单节点/全局 **Kill Switch**（RelayMesh 强制返回 `503`/`0x04` 绝不直连兜底，而部分外部软件配置错误时会静默回退本地直连）；
  - ③ 误选了 `simulated: true` 压测模拟节点，或连错统一代理端口 `1080`（需 `<nodeId>:<token>` 认证）与专属免认证端口 `20001..29999`。
- **诊断命令**：
  ```bash
  # 1. 查询 Master 本地 API 确认所选节点为真实在线且未开 Kill Switch
  API_KEY=$(cat ~/.config/RelayMesh/api_key.txt 2>/dev/null || cat ~/Library/Application\ Support/RelayMesh/api_key.txt 2>/dev/null)
  curl -sf -H "Authorization: Bearer $API_KEY" http://127.0.0.1:19800/api/v1/nodes | grep -E '"id"|"status"|"simulated"|"killSwitch"|"localPort"|"exitIp"'

  # 2. 用 socks5h:// 强制远端解析测试专属本地端口（示例 20001）
  curl -sS --max-time 15 --proxy socks5h://127.0.0.1:20001 https://httpbin.org/ip
  ```
- **一键修复方案**：
  1. 所有命令行/脚本代理协议头一律改用 **`socks5h://`** 或 **`http://`**（HTTP CONNECT 自动携带域名远端解析），禁用 `socks5://`。
  2. 浏览器场景强烈建议直接使用 Master 内置 **「隔离浏览器」**（自动注入防 DNS/WebRTC 泄漏启动参数并绑定独立 Profile）。
  3. 若收到 `HTTP 503` / `0x04`：先检查 Master 顶部是否误开了 **全局 Kill Switch** 或单节点 Kill Switch，确认节点 `status == "online" && simulated == false` 后再测。

---

### #14 远程桌面没有声音 / 中文打字异常

- **典型报错 / 现象**：
  - 远程桌面画面流畅，但听不到远端电脑的声音；或在远端电脑里直接敲中文输入法打不出汉字、出现乱码/英文。
- **根因**：
  - **无声音**：① 远程桌面顶部工具栏「声音」按钮默认关闭以节省带宽；② 浏览器/WebView 的 Web Audio API 自动播放策略要求必须由用户主动点击激活；③ Windows 被控端无默认音频输出设备（无声卡云桌面/VPS 触发 WASAPI `GetDefaultAudioEndpoint` 失败），或 Linux 节点未运行 PulseAudio/PipeWire。
  - **中文打字异常**：直接发送物理按键事件受远端系统输入法状态与焦点影响，未走 RelayMesh 内置的 Unicode 直投通道。
- **诊断与一键修复方案**：
  - **恢复声音**：
    1. 在 Master 远程桌面顶部工具栏，**鼠标点击「声音」按钮使其变为绿色「声音开」**，并检查右侧音量滑块未拉到 `0`、本机未静音。
    2. 在 Windows 被控端检查系统托盘喇叭，确认已存在且启用了默认音频输出设备（无声卡云服务器如确需声音，可安装虚拟音频设备如 VB-Cable）；Linux 桌面节点运行 `pactl info` 确认 PulseAudio/PipeWire 正常。
  - **解决中文打字**：
    1. 优先使用远程桌面底部内置的 **「输入法共享」输入框**，直接用本机中文输入法打字后按回车或点击「发送」（底层通过 `ime_commit` 经 Win32 `SendInput(KEYEVENTF_UNICODE)` 无损直投，超 48 字自动无缝切剪贴板粘贴，无需折腾远端输入法）。
    2. 大段文本也可直接在本机 `Ctrl+C` 复制，点击顶部工具栏 **「远程粘贴」** 一键同步并粘贴到远端光标处。

---

### #15 Android 节点锁屏几分钟后掉线

- **典型报错 / 现象**：
  - Android 手机安装 `RelayMesh-Node-Mobile-<VER>-android-universal.apk` 并上线正常，但锁屏或切到后台 3~10 分钟后，Master 上该节点变离线；亮屏重新打开 App 后才恢复。
- **根因**：
  - Android 原生 Doze 休眠机制与国产定制 ROM（HyperOS/MIUI、ColorOS、OriginOS、HarmonyOS/EMUI、OneUI）激进省电策略，在息屏后冻结网络或强杀前台守护服务 `NodeTunnelService`。
- **诊断方法**：
  - 检查手机状态栏下拉通知栏是否持续显示 **RelayMesh Node 前台常驻保活通知**；检查手机电池设置中该应用是否处于“智能省电/受限”。
- **一键修复方案**（引导用户按顺序完成 3 步手机设置）：
  1. **关闭电池优化**：系统设置 → 应用管理 → `RelayMesh Node` → 电池/省电策略 → 选 **「无限制」**（并开启 **「允许后台运行 / 允许自启动」**）。
  2. **开启常驻通知**：应用通知权限中允许显示通知（保证 `NodeTunnelService` 前台服务优先级不被系统降级回收）。
  3. **多任务卡片加锁**：调出系统最近任务列表，长按或下拉 `RelayMesh Node` 卡片点击 **🔒 锁定**，防止一键清理内存时被杀掉。

---

### #16 国内云服务器下载 GitHub Release 极慢或超时

- **典型报错 / 现象**：
  - 在国内云 VPS 上直接 `curl -LO https://github.com/boring-moke/RelayMesh/releases/download/...` 速度只有几 KB/s、卡住不动，或报错 `TLS handshake timeout` / `Connection reset by peer`。
- **根因**：
  - 国内云服务器直连 GitHub Releases 对象存储跨境链路拥塞或丢包。
- **诊断命令**：
  ```bash
  ssh relaymesh-relay "curl -I -m 8 -w 'time_total=%{time_total}s http_code=%{http_code}\n' -o /dev/null -s https://github.com || echo GITHUB_SLOW_OR_UNREACHABLE"
  ```
- **一键修复方案（按推荐优先级，严禁从来源不明的第三方镜像站直接下载可执行文件！）**：
  1. **方案 A（最稳妥、通用）：本机代下载 + SHA256 验真 + `scp` 上传到中继 VPS**
     ```bash
     # 1) 在用户本机下载官方对应架构压缩包与 SHA256SUMS.txt 到临时目录 ./relay-pkg/
     # 2) 本机严格校验 SHA256
     #    Windows PowerShell: Get-FileHash -Algorithm SHA256 .\relaymesh-relay-server-*.tar.gz
     #    macOS/Linux:        shasum -a 256 -c SHA256SUMS.txt --ignore-missing

     # 3) 通过已配好的免密 SSH 直接推送到中继 VPS
     scp ./relay-pkg/relaymesh-relay-server-*.tar.gz ./relay-pkg/SHA256SUMS.txt relaymesh-relay:/tmp/

     # 4) 在 VPS 上二次校验 SHA256 后解压安装（或直接传给 deploy-relay-remote.sh --local-archive）
     ssh relaymesh-relay "cd /tmp && sha256sum -c SHA256SUMS.txt --ignore-missing"
     ```
  2. **方案 B：使用本机或 VPS 已认证的 `gh` CLI 拉取**
     ```bash
     gh release download master-v2.0.0 -R boring-moke/RelayMesh \
       -p "relaymesh-relay-server-*-linux-amd64.tar.gz" -p "SHA256SUMS.txt" -D ./relay-pkg
     ```
  3. **方案 C：复用用户本地离线包目录**
     - 主动询问用户本机是否已提前下载好预编译包目录；如已存在，直接校验 `SHA256SUMS.txt` 后用 `scp` 推送部署。

---

## 第二部分：7 项端到端验收门禁（Definition of Done）

> **强制规则**：以下 **7 项门禁（Gate 1 ~ Gate 7）** 为最终交付硬标准。凡属用户本次场景需要的门禁**必须全部实测为 PASS**，AI Agent 才可向用户正式宣布部署完成；任意一项 FAIL，必须回溯第一部分修复后重新验证！

### Gate 1 — 中继在线与单端口 TLS 1.3 达标
- **验证动作**：
  ```bash
  # 1) 外部 TCP 33000 连通 + TLS 1.3 健康检查
  curl -sk --tlsv1.3 --max-time 8 https://203.0.113.10:33000/healthz
  # 2) 提取外部实测 TLS 证书 SHA-256 指纹
  EXT_PIN=$(openssl s_client -connect 203.0.113.10:33000 -tls1_3 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256 | sed 's/^.*=//;s/://g' | tr 'A-F' 'a-f')
  # 3) 对比 VPS 日志 certSha256 + systemd 持久化自启状态
  ssh relaymesh-relay "sudo systemctl is-enabled relaymesh-relay && sudo systemctl is-active relaymesh-relay && sudo journalctl -u relaymesh-relay -n 100 --no-pager | grep -o 'certSha256=[0-9a-fA-F]*' | tail -n 1"
  echo "EXT_PIN=$EXT_PIN"
  ```
- **PASS 判据**：
  - `/healthz` 返回 `{"status":"ok"}`；
  - `EXT_PIN`（64 位小写 hex）与日志 `certSha256=` **逐字符完全一致**；
  - `systemctl is-enabled` 返回 `enabled` 且 `is-active` 返回 `active`。
- **失败跳转**：[#01](#01-连接中继超时io-timeout--connection-refused) / [#02](#02-浏览器访问-httpip33000healthz-没反应或乱码) / [#04](#04-tls-证书指纹不匹配tls-certificate-fingerprint-mismatch)

### Gate 2 — SSH 免密自动登录就绪
- **验证动作**：
  ```bash
  ssh -o BatchMode=yes -o ConnectTimeout=8 relaymesh-relay "echo ok"
  ```
- **PASS 判据**：全程**零密码弹窗、零交互输入**，直接输出 `ok` 且退出码为 `0`；本地 `~/.ssh/config` 已配置 `Host relaymesh-relay` 且私钥权限收紧（Linux/macOS `600`，Windows 仅当前用户可读）。
- **失败跳转**：核查 `~/.ssh/config` 路径与私钥权限，且确保 VPS `~/.ssh/authorized_keys` 权限为 `600`、`~/.ssh` 为 `700`。

### Gate 3 — 节点成功上线与架构无误
- **验证动作**：
  - 查看 Master 桌面端设备列表，或查询本地控制 API `GET http://127.0.0.1:19800/api/v1/nodes`；
  - 并在节点端查看 `service.log` 或 `relaymesh-node-service --status`。
- **PASS 判据**：
  - 至少 1 台真实目标节点（`simulated: false`）在线出现在 Master 列表，显示准确 `os`/`arch` 与正常 RTT 延迟；
  - 节点以 **`tlsMode=pinned`**（已绑定 `--pin-sha256` 证书指纹，**非 `insecure`**）连接中继。
- **失败跳转**：[#03](#03-握手报-401-unauthorized--timestamp-out-of-range--invalid-proof) / [#04](#04-tls-证书指纹不匹配tls-certificate-fingerprint-mismatch) / [#09](#09-macos-双击提示已损坏无法打开或无法验证开发者) / [#11](#11-windows-smartscreen-弹窗拦截--杀毒软件误报)

### Gate 4 — 代理通道零泄漏实测通过（按需：代理 / 隔离浏览器场景必测）
- **验证动作**：
  - 在 Master 端点击该节点的「测试通道」（或调用 `POST /api/v1/nodes/{id}/test`，`{"targetUrl":"https://httpbin.org/ip"}`）；
  - 或在分配专属端口（如 `20001`）后执行对比测试：
    ```bash
    # 本机直连出口 IP
    curl -sS --max-time 10 https://httpbin.org/ip
    # 经 RelayMesh 节点代理（必须 socks5h://）出口 IP
    curl -sS --max-time 15 --proxy socks5h://127.0.0.1:20001 https://httpbin.org/ip
    ```
  - 如使用隔离浏览器，在隔离浏览器中访问 `https://ipinfo.io/json` 核对出口 IP。
- **PASS 判据**：代理返回 `HTTP 200`，展示的公网 IP 为**远端节点出口 IP**（且与用户本机公网 IP 不同，同机自测场景除外），无 DNS 泄漏。
- **失败跳转**：[#12](#12-隔离浏览器点启动没反应--找不到浏览器) / [#13](#13-代理连上了但查-ip-还是本机-ipdns-泄漏或未走-socks5h)

### Gate 5 — 零信任双因子远控实测通过（按需：远程桌面 / 远程终端场景必测）
- **验证动作**：
  1. 在节点端 `RelayMesh-Node-UI` 打开「内置远程桌面控制」或「内置远程命令行控制」开关；
  2. 在 Master 端输入节点 **9 位专属设备码** + **8 位动态连接密钥**建立加密会话；
  3. 实测验证：画面清晰非黑屏、鼠标点击拖动正常、底部「输入法共享」可输入中文、双向剪贴板可粘贴、点亮顶部「声音」可听到远端声音（或远程终端命令回显正常）。
- **PASS 判据**：双因子鉴权一次通过，交互流畅完整无黑屏、无失控。
- **失败跳转**：[#05](#05-windows-远程桌面连上了但画面全黑session-0-隔离坑) / [#06](#06-主控端看到节点在线但远程桌面远程终端按钮是灰色的) / [#07](#07-输入设备码或动态密钥连不上--提示安全锁定-60-秒) / [#08](#08-动态密钥明明刚复制怎么就失效了) / [#10](#10-macos-连上桌面只能看画面不能点鼠标--黑屏) / [#14](#14-远程桌面没有声音--中文打字异常)

### Gate 6 — 0.1 秒「紧急切断」演练通过（远控场景必测，建立用户 100% 安全掌控感）
- **验证动作**：
  1. 保持一条远程桌面或远程终端会话处于活跃状态；
  2. 请用户在被控端 `RelayMesh-Node-UI` 顶部脉冲红色警戒栏点击 **「紧急切断」**（或关闭对应授权开关）。
- **PASS 判据**：
  - Master 端在 **0.1 秒级**收到加密 `revoked` 帧，**瞬间清空画布、停止声音并锁死窗口**；
  - 若节点策略为 `after_session`，节点端 8 位动态密钥同时自动换新，旧密钥即刻彻底失效。
- **失败跳转**：核查是否误连旧版节点或未通过 RelayMesh 内置远控通道。

### Gate 7 — 安全交接卡交付与零泄露确认
- **验证动作**：
  1. 使用 `./templates/handoff-card.md` 填妥所有真实运维参数与设备清单，交付给用户保存至本机私密目录或密码管理器；
  2. 执行零泄露收尾核查：
     ```bash
     # 若工作目录位于任意 Git 仓库内，确认未误写入真实敏感文件或凭据
     git status --short 2>/dev/null || true
     ```
- **PASS 判据**：
  - 用户已收到完整、无未替换占位符的交接卡；
  - 没有任何真实集群 Token、SSH 私钥、`relay.key`、真实公网 IP 或真实证书指纹被写入任何 Git 仓库、公开目录或提交历史。

### 门禁验收汇总表（Agent 最终汇报格式）

| 门禁 | 验收项 | 状态（PASS / N/A） | 实测摘要 |
| :--- | :--- | :---: | :--- |
| **Gate 1** | 中继在线 · 单端口 TLS 1.3 · `systemd` 自启 | `[ ]` | `/healthz` OK，指纹一致，`enabled + active` |
| **Gate 2** | SSH 免密自动登录 (`relaymesh-relay`) | `[ ]` | `BatchMode=yes` 返回 `ok` |
| **Gate 3** | 节点上线 · `tlsMode=pinned` · 架构无误 | `[ ]` | 已上线 X 台真实节点，RTT XX ms |
| **Gate 4** | 代理通道零泄漏 (`socks5h` / 隔离浏览器) | `[ ]` | 实测出口 IP 为远端节点公网 IP |
| **Gate 5** | 零信任双因子远控实测（画面/键鼠/IME/音频） | `[ ]` | 9 位设备码 + 8 位动态密钥验证通过 |
| **Gate 6** | 0.1 秒「紧急切断」实战演练 | `[ ]` | 节点撤权后主控端瞬间清屏锁死 |
| **Gate 7** | 安全交接卡交付 & 零泄露自检 | `[ ]` | 已交付私密保存，代码仓零敏感残留 |

---

## 第三部分：安全红线清单（Agent Execution Safety Rules）

以下 **6 条红线为绝对禁令**，AI Agent 在任何情况下均不得违背：

1. **严禁真实凭据与资产进入代码仓库（Zero Secret Leak）**
   - 严禁把生成的真实集群 `--token`、Master `api_key.txt`、SSH 私钥、`relay.key`、真实服务器公网 IP、真实 `certSha256` 或填好的交接卡写入任何代码仓库、公开文档、Issue 或提交到 Git。
   - 模板、示例、日志截图或文档中一律只使用 RFC 2606 / 5737 保留占位地址（`relay.example.com:33000`、`203.0.113.10`、`198.51.100.25`、`192.0.2.42`）。
2. **严禁在生产环境使用 `--insecure` 或 `--allow-plain-http`**
   - 中继端必须保持单端口全 TLS 1.3，严禁启用 `--allow-plain-http` 或 `RELAYMESH_ALLOW_PLAIN_HTTP=true`。
   - 节点端与主控端在生产环境必须绑定 `--pin-sha256`（自签证书指纹锁定）或有效 CA 签发域名证书，严禁使用 `--insecure` / `insecureSkipVerify: true` 跳过证书校验。
3. **严禁默认开启 `allowPrivate: true`（防 SSRF 护栏）**
   - `relaymesh-node-service` 默认启用 Anti-SSRF 拦截所有私网、环回与云元数据地址（如 `127.0.0.0/8`、`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`169.254.169.254` 等）。
   - 除非用户明确提出合法内网访问需求并充分知晓风险，否则严禁传递 `--allow-private` 或写入 `"allowPrivate": true`。
4. **严禁在验证免密 SSH 成功前关闭服务器密码登录（防锁死 VPS！）**
   - 修改 `/etc/ssh/sshd_config` 设置 `PasswordAuthentication no` 之前，必须满足 3 个前提：① 保持当前已登录的 root/sudo 会话不断开；② 新开独立终端实测 `ssh -o BatchMode=yes relaymesh-relay "echo ok"` 返回 `ok`；③ 执行 `sudo sshd -t` 检查配置语法零报错后，再平滑 `systemctl reload sshd`（或 `ssh`）。
5. **严禁绕过人机校验、KYC 实名、未确认扣费或节点撤权**
   - 绝不尝试自动破解或绕过 CAPTCHA、滑块、短信/邮箱 OTP、实名认证；
   - 任何付费云主机、公网 IP 或流量包开通前，必须先列出清晰月度/流量预算并获用户明确确认；
   - 节点端撤销权限或触发「紧急切断」后，严禁自动重试或绕过零信任开关。
6. **严禁跳过官方预编译包 SHA-256 完整性校验**
   - 所有从 GitHub Releases 下载的 `master-v*` / `node-v*` 压缩包或安装包，安装前**必须**对照同版本官方 `SHA256SUMS.txt` 完成哈希比对；哈希不匹配一律立即丢弃。
