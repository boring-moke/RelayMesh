# RelayMesh v2.0.0 专属部署安全交接卡

> **⚠️ 最高机密 · 仅限本人本地私密保存！**  
> 本卡片包含您的云端中继站地址、集群连接密钥与一键导入链接。**切勿截图发群、切勿转发给陌生人、切勿保存到任何 Git 代码仓库或上传至公开网盘！**  
> 建议保存至：本机密码管理器（如 1Password / Bitwarden / KeePass / Apple 密码）或仅本人可见的本地加密笔记。

---

## 交付概览

| 项目 | 内容 |
| :--- | :--- |
| **交付日期** | `{{YYYY-MM-DD}}` |
| **部署版本** | `RelayMesh v{{2.0.0}}`（官方预编译正式版 · `SHA256SUMS.txt` 校验通过） |
| **安全传输模式** | 单端口全 **TLS 1.3 + SHA-256 证书指纹锁定（`pinned`）+ HMAC-SHA256 抗重放** |
| **7 项验收门禁** | `Gate 1~7 全部通过（PASS）`（按需项：`{{已全部实测 / 说明}}`） |

---

## 一、云端中继站信息（Relay Server）

| 参数项 | 配置值（交付时由 Agent 填入真实值） | 说明 |
| :--- | :--- | :--- |
| **SSH 主机别名** | `{{relaymesh-relay}}` | 本机免密登录简称（已写入 `~/.ssh/config`） |
| **云厂商与机房地域** | `{{示例：某某云 · 新加坡 / 东京 / 华东}}` | 便于续费与排查控制台防火墙 |
| **中继公网地址与端口** | `{{relay.example.com:33000}}`（或 `{{203.0.113.10:33000}}`） | 单端口 `33000/TCP`，控制面与数据面全加密复用 |
| **集群连接密钥（Token）** | `{{<CLUSTER_TOKEN_请勿外泄>}}` | 节点与主控端入网凭据，绝不经公网明文发送 |
| **TLS 证书指纹（SHA-256）** | `{{<64位小写十六进制 certSha256>}}` | 锁定您的专属中继证书，杜绝中间人劫持 |
| **服务器数据目录** | `/var/lib/relaymesh-relay` | 持久保存 `relay.crt` / `relay.key`，重启指纹不变 |
| **每月预算与流量摘要** | `{{示例：月费 ¥24/月（或 $5/月）· 峰值 30Mbps · 含 1TB/月流量 · 到期日 YYYY-MM-DD}}` | 提醒提前关注续费与流量告警 |

---

## 二、一键导入链接（最省事的新设备接入方式）

> **怎么用**：在新的 **RelayMesh Master（总控端）** 或 **RelayMesh Node（节点端）** 界面，找到「快捷连接 / 一键导入」，**直接复制粘贴下面这一整行链接**，即可自动填好中继地址、集群密钥与 TLS 证书指纹，无需逐字手敲！

```text
relaymesh://connect?relay={{relay.example.com:33000}}&token={{<CLUSTER_TOKEN>}}&pin={{<64位小写SHA256>}}
```

### 日后新增无头节点（Linux / macOS / Windows 命令行快捷模板）

下载对应系统架构的官方 `RelayMesh-Node-Service` 预编译包并校验 `SHA256SUMS.txt` 后，运行：

```bash
./relaymesh-node-service \
  --relay {{relay.example.com:33000}} \
  --token "{{<CLUSTER_TOKEN>}}" \
  --pin-sha256 "{{<64位小写SHA256>}}" \
  --name "{{新设备名称}}" \
  --passcode-policy 1h \
  --background
```
> 注：Linux 纯服务器如需开机自启，可将 `--background` 改为 `--install-service`；**Windows 需远程桌面的电脑请保持 `--background`（免管理员独立后台进程模式），切勿注册为 Windows SCM 系统服务以免黑屏！**

---

## 三、SSH 免密快捷运维命令（直接复制到终端即可）

| 运维场景 | 一键执行命令 |
| :--- | :--- |
| **1. 测试免密登录** | `ssh -o BatchMode=yes {{relaymesh-relay}} "echo ok"` |
| **2. 查看中继运行状态** | `ssh {{relaymesh-relay}} "sudo systemctl status relaymesh-relay --no-pager"` |
| **3. 查看最近 50 条日志（含指纹）** | `ssh {{relaymesh-relay}} "sudo journalctl -u relaymesh-relay -n 50 --no-pager"` |
| **4. 实时滚动查看中继日志** | `ssh {{relaymesh-relay}} "sudo journalctl -u relaymesh-relay -f"`（按 `Ctrl+C` 退出） |
| **5. 平滑重启中继服务** | `ssh {{relaymesh-relay}} "sudo systemctl restart relaymesh-relay"` |
| **6. 外部健康检查（TLS 1.3）** | `curl -sk --tlsv1.3 https://{{relay.example.com:33000}}/healthz` |

### 平滑升级中继版本（保留证书与指纹，所有节点无感重连）

> 未来官方发布新版本 `master-v<NEW_VER>` 时，只需替换单个二进制文件，**不要删除 `/var/lib/relaymesh-relay/`**，所有已上线节点会在几秒内自动重连且证书指纹保持不变：

```bash
# 1. 在本机下载新版 relaymesh-relay-server-<NEW_VER>-linux-<arch>.tar.gz 与 SHA256SUMS.txt，校验哈希后上传
scp ./relaymesh-relay-server-<NEW_VER>-linux-<arch>.tar.gz ./SHA256SUMS.txt {{relaymesh-relay}}:/tmp/

# 2. 登录 VPS 二次验真、备份旧版、原地替换并重启
ssh {{relaymesh-relay}} '
  set -e
  cd /tmp
  sha256sum -c SHA256SUMS.txt --ignore-missing
  tar -xzf relaymesh-relay-server-<NEW_VER>-linux-<arch>.tar.gz
  sudo cp /usr/local/bin/relaymesh-relay-server /usr/local/bin/relaymesh-relay-server.bak
  sudo install -m 0755 relaymesh-relay-server /usr/local/bin/relaymesh-relay-server
  sudo systemctl restart relaymesh-relay
  sudo systemctl is-active relaymesh-relay
  /usr/local/bin/relaymesh-relay-server --version
'
```

---

## 四、已上线设备清单表

> **说明**：9 位专属设备码永久绑定该节点（可随时在节点端手动重置）；**8 位动态连接密钥不会记录在本卡片中**——它只存在于被控端内存中并按策略自动刷新，每次远控时请从节点端实时读取。

| 设备名 | 角色 | 平台 / 架构 | 9 位专属设备码 | 动态密钥刷新策略 | 当前已开启权限 | 运行模式 / 备注 |
| :--- | :--- | :--- | :---: | :---: | :--- | :--- |
| `{{示例：My-Laptop}}` | Master 总控端 | `{{Windows amd64 / macOS arm64}}` | `—` | `—` | 主控管理 | `RelayMesh` 桌面端 |
| `{{示例：Office-PC-01}}` | Node 节点端 | `{{Windows amd64}}` | `{{482 917 365}}` | `{{1h（每小时刷新）}}` | `{{代理出口 / 远程桌面}}` | `免管理员独立后台（关窗口不断链）` |
| `{{示例：Home-Server}}` | Node 节点端 | `{{Linux arm64}}` | `{{739 204 816}}` | `{{after_session（一次一密）}}` | `{{代理出口 / 远程终端}}` | `systemd 开机自启` |

---

## 五、日常使用 3 条黄金提醒（新手必读）

1. **🟢 关窗口不会断网、不会断远控（双程序彻底分离）**
   - 节点端打开的 `RelayMesh-Node-UI` 只是「控制面板」，真正维持加密隧道的是独立无界面的 `relaymesh-node-service` 后台程序。
   - 日常直接点右上角 **`×`** 关掉节点端窗口后，电脑依然稳稳在线、代理和远控都不会中断！若真的想让该电脑暂时下线，请在界面里点「断开连接」或停止后台服务。

2. **🔴 0.1 秒「紧急切断」在哪里（随时把控制权握在手里）**
   - 只要有任何总控端正在操控你的电脑，被控机 `RelayMesh-Node-UI` 界面最顶部会立刻亮起醒目的 **脉冲红色警戒栏**。
   - 只要觉得不对劲或用完了，直接点击警戒栏右侧红色 **「紧急切断」** 按钮（或随手关闭下方「内置远程桌面控制 / 远程命令行控制」开关），**0.1 秒内立即加密踢下线并瞬间清屏锁死**！平时不需要远控时，建议顺手关闭这两个授权开关。

3. **🔒 绝对保密，切勿把本卡片发给他人或传到 GitHub**
   - 本卡片里的 **集群连接密钥** 与 **一键导入链接** 等同于您的私人中继大门钥匙。
   - **千万不要**把本卡片截图发微信群、发给他人，也不要放进任何代码目录或上传到 GitHub / 公开网盘！
   - 万一怀疑密钥泄露：立即通过 SSH 更新 `/etc/relaymesh-relay/relay.env` 中的 `RELAYMESH_TOKEN`（或重新运行部署脚本加 `--rotate-token`）并重启 `relaymesh-relay`，同时在节点端点击设备码右上角刷新按钮重置 9 位设备码，旧凭证立刻全部作废。

---

<!--
[AI Agent 交付前自检 — 交付给用户前可删除本注释块]
- [ ] 已将所有 `{{...}}` 占位符替换为本次实际部署结果，无遗漏占位符
- [ ] 一键导入链接中的 relay、token、pin 已与 Gate 1 实测结果 100% 一致
- [ ] 未将已填充真实值的本卡片保存在任何 Git 仓库目录内
- [ ] 确认卡片中不含任何 8 位明文动态密钥或 SSH 私钥正文
-->
