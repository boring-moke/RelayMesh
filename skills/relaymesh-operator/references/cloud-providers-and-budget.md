# 云服务器选型、协助开服与成本预算指南（RelayMesh 中继站）

> **面向执行本 Skill 的 AI Agent 必读铁律**：
> 1. **零编译原则**：中继站只需部署官方预编译的 `relaymesh-relay-server`（单端口 `TCP 33000` 全程 TLS 1.3，纯 Go 极低资源占用，下载前必校验 `SHA256SUMS.txt`），**绝不**要求用户安装 Go/Node.js 或从源码编译。
> 2. **先算账、后开服（Anti-Bill-Shock）**：在购买或通过 CLI 创建任何付费云资源前，**必须**使用 `templates/budget-estimate.md` 输出可视化预算确认卡，获得用户明确回复「同意预算，继续」后再执行。
> 3. **实时价格核对**：本文档中所有价格均为**参考区间（Indicative Reference Range）**，促销活动、机房差价与汇率随时变化。Agent **必须在云厂商实时结算页或 CLI 实时询价输出中与用户核对最终应付金额**。
> 4. **合规与人工接管（HITL）**：绝不尝试绕过 CAPTCHA、短信/邮箱 OTP、实名认证（KYC）或未经用户确认的自动扣款；遇到上述节点必须优雅交接给用户操作，完成后无缝恢复。
>
> 💡 **Don't want to rent or maintain a VPS at all? / 不想自己租借或维护云服务器？**  
> Compare DIY VPS vs Managed RelayMesh Cloud（零运维官方托管中继与创始早鸟权益）：[https://boring-moke.github.io/RelayMesh/#pricing](https://boring-moke.github.io/RelayMesh/#pricing)

---

## 一、决策树：国内云 vs 海外云，如何给小白选？

### 1.1 一分钟选型决策树

```text
开始选型：用户的【主控端 + 主要被控节点】主要在哪里？
│
├─▶ 主要在中国大陆，且看重【远程桌面/音频极速流畅】或【只能用支付宝/微信】
│   ├─ 能接受 2 分钟手机扫码实名认证（KYC）？
│   │   ├─ 是 ──▶ ✅ 优选【中国大陆主流云 · 轻量应用服务器】（阿里云 / 腾讯云 / 华为云 / 火山引擎）
│   │   │          特点：直连延迟 15–35 ms、支付宝/微信直付、无需 ICP 备案！
│   │   └─ 否 ──▶ ↪ 选【支持支付宝的海外云】（Vultr 东京/新加坡 / RackNerd 美西年付）
│
└─▶ 有【跨境/海外节点】需求，或用户本人身处海外，或追求【大流量/按小时付费/零元免费】
    ├─ 想 0 元白嫖且手里有实体国际双币信用卡？
    │   └─ 是 ──▶ ✅ 【Oracle Cloud Always Free】（ARM 最高 4C24G 或 AMD 1C1G + 10 TB/月）
    ├─ 追求全球极致性价比 + 超大流量（20 TB/月）？
    │   └─ 是 ──▶ ✅ 【Hetzner Cloud】（CX22 / CAX11，约 €3.79–4.59/月）
    ├─ 主要连亚太（东京/新加坡/首尔）且想要大厂固定流量包？
    │   └─ 是 ──▶ ✅ 【AWS Lightsail】（$5–$7/月含 IPv4）或【Vultr / DigitalOcean / Linode】
    └─ 预算极低（年付 ¥80–130 左右）、只想买好直接丢 SSH 给 Agent 接管？
        └─ 是 ──▶ ✅ 【RackNerd 年付特价 VPS】（约 $11–$18/年，支持支付宝）
```

### 1.2 国内云 vs 海外云核心差异对照

| 评估维度 | 中国大陆主流云（阿里/腾讯/华为/火山） | 海外主流云（Hetzner/Lightsail/Vultr/DO/Oracle/Linode/RackNerd） |
| :--- | :--- | :--- |
| **大陆内网/国内互连延迟** | **15–35 ms**（桌面操作、中文打字与 24 kHz 音频极度丝滑） | 亚太机房 60–150 ms；欧美机房 150–260 ms（跨国互联反而更快） |
| **是否需要 ICP 备案？** | **完全不需要！** RelayMesh 走非 80/443 的独立单端口 `TCP 33000`，可直接用公网 IP（如 `203.0.113.10:33000`）启动 | **不需要** |
| **实名认证（KYC）** | 需要（支付宝/微信扫脸，通常 1–3 分钟完成） | 多数免国内实名（Hetzner / Oracle 新号可能抽查护照/身份证及实卡风控） |
| **支付方式** | 支付宝 / 微信支付 / 银联（小白零门槛） | Visa / Mastercard / PayPal（**Vultr、RackNerd 支持支付宝**） |
| **典型入门价（参考）** | 新人年付约 ¥38–99/年；常规月付约 ¥34–55/月 | 免费（Oracle）或 $1–$6/月（约 ¥7–45/月） |
| **典型月流量包** | 400 GB – 1 TB（多按双向或出站计费，视产品说明） | **1 TB – 20 TB**（普遍仅计出站，大流量性价比极高） |
| **计费灵活度** | 主打包年包月（新人秒杀多为年付） | 普遍支持**按小时计费、随时删除停费**（RackNerd 除外，为年付） |

### 1.3 黄金选型红线（Anti-Bill-Shock Guardrails）

在向用户推荐任何机型前，Agent **必须逐条核验以下 4 条红线**：

1. **红线一：必选「固定月流量包 / 固定带宽封顶」套餐，严禁放任小白使用无上限按量流量！**
   - ✅ **安全套餐**：国内选**轻量应用服务器**（SAS / Lighthouse / Flexus L）；海外选 **Hetzner / AWS Lightsail / Vultr / DigitalOcean / Linode / Oracle Always Free**（自带明确月流量配额，部分厂商超额限速或极低单价）。
   - ❌ **天价账单重灾区**：普通标准 ECS / EC2 若误选 `按使用流量计费`（国内常见 **¥0.80/GB**，AWS EC2 常见 **$0.09/GB**）且不封顶带宽，远程桌面开满 50 小时就可能突然扣费 ¥80–¥400+！若只能使用普通 ECS，**必须**选择「固定带宽包月」（如 3–5 Mbps 封顶）或严格设置带宽上限 + 费用熔断告警。
2. **红线二：就近选区（Region Proximity），拒绝绕地球半圈！**
   - 选区原则：选择**距离主控端与主力被控节点网络延迟最低的机房**。
   - 国内推荐：华东（上海/杭州/南京）、华南（广州/深圳）、华北（北京/乌兰察布）。
   - 海外推荐：国内/东亚用户优先东京、首尔、新加坡、美西（洛杉矶/硅谷/希尔斯伯勒）；欧洲用户优先法兰克福、纽伦堡、芬兰赫尔辛基。
3. **红线三：系统镜像与 CPU 架构严格匹配官方预编译二进制！**
   - 系统镜像：统一首选 **Ubuntu 24.04 LTS** 或 **Debian 12**（纯净系统，原生 `systemd`，无臃肿预装面板）。
   - 架构匹配：`x86_64`（amd64）对应 `relaymesh-relay-server-<VER>-linux-amd64.tar.gz`；ARM（如 Hetzner CAX11、Oracle Ampere A1）对应 `relaymesh-relay-server-<VER>-linux-arm64.tar.gz`。
4. **红线四：实时核价 + 提前戳破「首年特惠续费刺客」！**
   - 国内云 ¥38–99/年新人特惠次年原价续费往往涨至 ¥300–600/年。下单后**必须提醒用户立即关闭自动续费**，并在到期前决定是否换机（RelayMesh 中继迁移仅需 3 分钟）。

---

## 二、国内 4 大主流云厂商实操手册

> **共同前提**：拿到公网 IP（示例：`203.0.113.10`）与 SSH 权限后，除在**云端防火墙 / 安全组**放行 `TCP 33000` 外，部署脚本也会同步确保实例内部防火墙放行 `33000/tcp`。RelayMesh 中继站默认启动参数：
> `--tunnel-addr :33000 --control-addr :33000 --data-dir /var/lib/relaymesh-relay --cert-cn <HOST_OR_IP> --token <TOKEN> --max-nodes 1200`

### 2.1 阿里云（Alibaba Cloud）

- **最省钱推荐机型与参考价**：
  - **首选：轻量应用服务器（Simple Application Server, SAS）** — 2核2G、40–50 GB SSD、峰值带宽 200 Mbps（或 3–5 Mbps 固定带宽）+ **500 GB – 1 TB 流量包**；新人活动常见 **¥38–¥99/年**，常规包月约 **¥34–¥50/月**。
  - **次选：ECS 经济型 e 实例** — 2核2G 固定 3 Mbps 带宽（不限流量），常见新老同享活动约 **¥99/年**（注意必须选「固定带宽」，绝不选按量流量）。
- **推荐机房**：华东 1（杭州 `cn-hangzhou`）、华东 2（上海 `cn-shanghai`）、华南 1（深圳 `cn-shenzhen`）、华北 2（北京 `cn-beijing`）。
- **注册 / KYC / 支付 HITL 步骤**：
  1. Agent 打开阿里云官方轻量活动页或控制台（`https://www.aliyun.com`），引导用户选定地域、套餐与 **Ubuntu 24.04** 镜像；
  2. **移交用户**：使用支付宝扫码一键登录并完成实名认证 → 在结算页核对实时价格与「固定流量/固定带宽」计费项 → 支付宝/微信完成付款；
  3. 用户返回控制台重置 `root` 密码或绑定 SSH 密钥后，将公网 IP 告知 Agent。
- **Web 控制台放行 TCP `33000` 最快路径**：
  - **轻量应用服务器**：登录「轻量应用服务器控制台」→ 点开目标实例 → 左侧菜单 **「安全」→「防火墙」** → 点击 **「添加规则」** → 应用类型选 `自定义`、协议 `TCP`、端口 `33000`、来源 `0.0.0.0/0`、备注 `RelayMesh` → 点击确定。
  - **ECS 实例**：进入「ECS 控制台」→「网络与安全」→「安全组」→ 找到实例绑定安全组点击「配置规则」→「入方向」→「手动添加」→ 策略 `允许`、协议 `自定义 TCP`、端口范围 `33000/33000`、授权对象 `0.0.0.0/0` → 保存。
- **CLI 自动化命令（若用户已有 AccessKey）**（工具：`aliyun` CLI）：
  ```bash
  # 前置：aliyun configure（填入最小权限 RAM 用户的 AccessKey 与 Region，如 cn-hangzhou）

  # 方式 A：轻量应用服务器（SWAS）放行 TCP 33000
  aliyun swas-open CreateFirewallRule \
    --RegionId cn-hangzhou \
    --InstanceId "<INSTANCE_ID>" \
    --RuleProtocol TCP \
    --Port 33000 \
    --Remark "RelayMesh-TLS"

  # 方式 B：ECS 安全组放行 TCP 33000
  aliyun ecs AuthorizeSecurityGroup \
    --RegionId cn-hangzhou \
    --SecurityGroupId "<SECURITY_GROUP_ID>" \
    --IpProtocol tcp \
    --PortRange 33000/33000 \
    --SourceCidrIp 0.0.0.0/0 \
    --Description "RelayMesh-TLS"
  ```

### 2.2 腾讯云（Tencent Cloud）

- **最省钱推荐机型与参考价**：
  - **首选：轻量应用服务器（Lighthouse）** — 2核2G、40–50 GB SSD、3M–4M 带宽 + **500 GB – 1 TB 月流量包**；新人秒杀常见 **¥38–¥99/年**，常规约 **¥40–¥55/月**。
- **推荐机房**：上海 `ap-shanghai`、广州 `ap-guangzhou`、北京 `ap-beijing`、南京 `ap-nanjing`。
- **注册 / KYC / 支付 HITL 步骤**：
  1. Agent 引导打开腾讯云官网（`https://cloud.tencent.com`）轻量应用服务器选购页，系统镜像选 **Ubuntu 24.04 LTS**；
  2. **移交用户**：微信扫码注册/登录 → 微信刷脸完成实名认证 → 核对结算页实时金额并微信/支付宝付款；
  3. 付款后在实例详情页重置 `root` 密码或绑定 SSH 密钥，把公网 IP 交给 Agent。
- **Web 控制台放行 TCP `33000` 最快路径**：
  - 打开「轻量应用服务器控制台」→ 点击实例名称进入详情页 → 顶部页签选 **「防火墙」** → 点击 **「添加规则」** → 应用类型 `自定义`、来源 `0.0.0.0/0`、协议 `TCP`、端口 `33000`、策略 `允许`、备注 `RelayMesh-TLS` → 点击确定。
- **CLI 自动化命令（若用户已有 SecretId/SecretKey）**（工具：`tccli`）：
  ```bash
  # 前置：tccli configure（建议填子账号 CAM 最小权限密钥）

  # 1. 查询轻量实例 ID 与公网 IP
  tccli lighthouse DescribeInstances --region ap-shanghai

  # 2. 放行轻量防火墙 TCP 33000
  tccli lighthouse CreateFirewallRules \
    --region ap-shanghai \
    --InstanceId "<INSTANCE_ID>" \
    --FirewallRules '[{"Protocol":"TCP","Port":"33000","CidrBlock":"0.0.0.0/0","Action":"ACCEPT","FirewallRuleDescription":"RelayMesh-TLS"}]'
  ```

### 2.3 华为云（Huawei Cloud）

- **最省钱推荐机型与参考价**：
  - **首选：Flexus 应用服务器 L 实例（原耀云服务器 L）** — 2核2G、40 GB 系统盘、2M–3M 峰值带宽 + **400 GB – 1 TB 流量包**；新人促销常见 **¥38–¥99/年**，常规约 **¥45–¥60/月**。
- **推荐机房**：华东-上海一 `cn-east-3`、华北-北京四 `cn-north-4`、华南-广州 `cn-south-1`。
- **注册 / KYC / 支付 HITL 步骤**：
  1. Agent 引导进入华为云 Flexus L 选购页（`https://www.huaweicloud.com`），选择「系统镜像」而非应用镜像，选 **Ubuntu 24.04**；
  2. **移交用户**：手机号/华为账号注册 → 扫码完成实名认证 → 核对实时结算价并支付；
  3. 获取公网 IP 与登录凭证后交还 Agent。
- **Web 控制台放行 TCP `33000` 最快路径**：
  - 进入「Flexus 应用服务器 L 实例控制台」→ 点击实例卡片 → 左侧或顶部进入 **「防火墙 / 安全组」** → **「入方向规则」** → **「添加规则」** → 优先级 `1`、策略 `允许`、协议端口选 `TCP` 填 `33000`、源地址 `0.0.0.0/0`、描述 `RelayMesh-TLS` → 确定。
- **CLI 自动化命令（若用户已有 AK/SK）**（工具：华为云 `hcloud` CLI；*注意与 Hetzner CLI 同名，如本机同时安装请用绝对路径区分*）：
  ```bash
  # 前置：hcloud configure init（配置华为云 AK/SK 与区域如 cn-east-3）

  # 为关联安全组添加入方向放行 TCP 33000 规则
  hcloud VPC CreateSecurityGroupRule \
    --cli-region="cn-east-3" \
    --security_group_rule.security_group_id="<SECURITY_GROUP_ID>" \
    --security_group_rule.direction="ingress" \
    --security_group_rule.ethertype="IPv4" \
    --security_group_rule.protocol="tcp" \
    --security_group_rule.port_range_min=33000 \
    --security_group_rule.port_range_max=33000 \
    --security_group_rule.remote_ip_prefix="0.0.0.0/0" \
    --security_group_rule.description="RelayMesh-TLS"
  ```

### 2.4 火山引擎（Volcengine）

- **最省钱推荐机型与参考价**：
  - **首选：轻量应用服务器 / ECS 经济型实例（固定流量包或固定带宽包月）** — 2核2G、40 GB 云盘、3M 固定带宽或 500 GB–1 TB 流量包；新人活动常见 **¥40–¥110/年**，常规约 **¥40–¥65/月**。
- **推荐机房**：华北 2（北京 `cn-beijing`）、华东 2（上海 `cn-shanghai`）、华南 1（广州 `cn-guangzhou`）。
- **注册 / KYC / 支付 HITL 步骤**：
  1. Agent 引导打开火山引擎官网（`https://www.volcengine.com`），选择「轻量应用服务器」或勾选「包年包月 + 固定带宽」的入门 ECS，镜像选 **Ubuntu 24.04**；
  2. **移交用户**：手机号/抖音相关账号登录 → 实名认证 → 确认实时价格并支付；
  3. 完成后向 Agent 提供公网 IP 与 SSH 登录信息。
- **Web 控制台放行 TCP `33000` 最快路径**：
  - 进入「火山引擎控制台」→「轻量应用服务器」或「云服务器 ECS」→ 点击实例 → **「安全组」** → **「配置规则」** → **「入方向」** → **「添加规则」** → 策略 `允许`、协议类型 `TCP`、端口范围 `33000`、源地址 `0.0.0.0/0`、描述 `RelayMesh-TLS` → 确定。
- **CLI 自动化命令（若用户已有 Access Key）**（工具：`volc` CLI）：
  ```bash
  # 前置：volc configure（配置 Access Key ID / Secret Access Key 与 Region）

  # 安全组入方向放行 TCP 33000
  volc vpc AuthorizeSecurityGroupIngress \
    --Region cn-beijing \
    --SecurityGroupId "<SECURITY_GROUP_ID>" \
    --Protocol tcp \
    --PortStart 33000 \
    --PortEnd 33000 \
    --CidrIp 0.0.0.0/0 \
    --Policy accept \
    --Description "RelayMesh-TLS"
  ```

---

## 三、海外 6 大主流云厂商实操手册

> **SSH 密钥统一准备（Agent 可先在用户本机自动执行）**：
> ```bash
> ssh-keygen -t ed25519 -f ~/.ssh/relaymesh_ed25519 -C "relaymesh-ops" -N ""
> ```
> 下方所有海外 CLI 命令均默认复用 `~/.ssh/relaymesh_ed25519.pub` 公钥注入，免密安全登录！

### 3.1 Hetzner Cloud（性价比王者 · 20 TB 超大流量强推）

- **最省钱推荐机型与参考价**：
  - **CAX11（ARM64 架构）**：2 vCPU、4 GB RAM、40 GB SSD、**20 TB 月出站流量**，约 **€3.79/月**（德国纽伦堡 `nbg1` / 法尔肯施泰因 `fsn1` / 芬兰赫尔辛基 `hel1`；部署时选 `linux-arm64` 预编译包）。
  - **CX22（x86_64 架构）**：2 vCPU、4 GB RAM、40 GB SSD、**20 TB 月出站流量**，约 **€4.35–€4.59/月**（德/芬兰；美西 `hil` / 美东 `ash` / 新加坡 `sin` 对应入门机型约 €4.5–€6/月，**注：美区/新加坡流量包通常较小，约 0.5–1 TB，下单前必核对**）。
- **注册 / 支付 / CAPTCHA HITL 步骤**：
  1. 打开 `https://console.hetzner.cloud`；
  2. **移交用户**：邮箱注册 + 过 CAPTCHA + 绑定信用卡或 PayPal（新账号较易触发身份证/护照人工 KYC，需用户本人完成；若遇人工审核耗时较长，可立即切换至 AWS Lightsail / Vultr）；
  3. 账号开通后，用户在项目里进 **Security → API Tokens → Generate API Token（选 Read & Write）** 并交给 Agent。
- **CLI 一键建机 + SSH 密钥 + 防火墙放行 TCP `33000`**（工具：Hetzner `hcloud` CLI）：
  ```bash
  export HCLOUD_TOKEN="<YOUR_HCLOUD_TOKEN>"

  # 1. 上传 SSH 公钥
  hcloud ssh-key create --name relaymesh-key \
    --public-key-from-file ~/.ssh/relaymesh_ed25519.pub

  # 2. 创建防火墙（仅放行 SSH 22 与 RelayMesh 单端口 33000）
  hcloud firewall create --name relaymesh-fw
  hcloud firewall add-rule relaymesh-fw \
    --direction in --protocol tcp --port 22 \
    --source-ips 0.0.0.0/0 --source-ips ::/0 --description "SSH"
  hcloud firewall add-rule relaymesh-fw \
    --direction in --protocol tcp --port 33000 \
    --source-ips 0.0.0.0/0 --source-ips ::/0 --description "RelayMesh-TLS"

  # 3. 一键创建服务器（x86 用 cx22，ARM 用 cax11；机房可选 nbg1/fsn1/hel1/ash/hil/sin）
  hcloud server create \
    --name relaymesh-relay-01 \
    --type cx22 \
    --image ubuntu-24.04 \
    --location nbg1 \
    --ssh-key relaymesh-key \
    --firewall relaymesh-fw

  # 4. 读取公网 IPv4（例如返回 198.51.100.25）
  hcloud server ip relaymesh-relay-01
  ```

### 3.2 AWS Lightsail（大厂固定流量包 · 东京/新加坡防超额首选）

- **最省钱推荐机型与参考价**：
  - **IPv6-only 套餐**：约 **$3.50/月**（512 MB RAM + 1 TB 流量）—— ⚠️ **仅纯 IPv6 环境可用，普通小白严禁误选！**
  - **含公网 IPv4 双栈套餐（小白必选）**：
    - `nano`（512 MB RAM, 2 vCPU, 20 GB SSD, **1 TB 流量**）：约 **$5/月**；
    - `micro`（1 GB RAM, 2 vCPU, 40 GB SSD, **2 TB 流量**）：约 **$7/月**（更从容，推荐）；
    - *提示*：AWS 新账号 Lightsail 常含前 3 个月免费试用额度，以结算页实时标注为准。
- **推荐机房**：东京 `ap-northeast-1`、新加坡 `ap-southeast-1`、首尔 `ap-northeast-2`、俄勒冈 `us-west-2`、法兰克福 `eu-central-1`。
- **注册 / 支付 / CAPTCHA HITL 步骤**：
  1. 打开 `https://lightsail.aws.amazon.com`；
  2. **移交用户**：注册 AWS 账号（需国际信用卡 + 手机号短信/语音验证 + CAPTCHA）；
  3. 强烈建议立即在 **Billing → Budgets** 设置一个 **$10 月度预算告警**；
  4. 用户通过控制台直接点选创建，或提供最小权限 IAM Access Key 给 Agent 执行 CLI。
- **CLI 一键建机 + 放行 TCP `33000`**（工具：AWS CLI v2 `aws`）：
  ```bash
  REGION="ap-northeast-1"  # 可换 ap-southeast-1 / us-west-2 等

  # 0. 先实时查核当前区域最新 Linux Bundle ID 与月价（防代际编号变化）
  aws lightsail get-bundles --region "$REGION" \
    --query 'bundles[?isActive && supportedPlatforms[0]==`LINUX_UNIX` && ramSizeInGb<=`2`].[bundleId,price,ramSizeInGb,transferPerMonthInGb]' \
    --output table

  # 1. 导入 SSH 公钥（注意：--public-key-base64 参数直接传公钥原文字符串）
  aws lightsail import-key-pair \
    --region "$REGION" \
    --key-pair-name relaymesh-key \
    --public-key-base64 "$(cat ~/.ssh/relaymesh_ed25519.pub)"

  # 2. 创建实例（示例 micro_3_0 为 1GB/$7 含 IPv4；如选 512MB/$5 换 nano_3_0）
  aws lightsail create-instances \
    --region "$REGION" \
    --instance-names relaymesh-relay-01 \
    --availability-zone "${REGION}a" \
    --blueprint-id ubuntu_24_04 \
    --bundle-id micro_3_0 \
    --key-pair-name relaymesh-key

  # 3. 放行 TCP 33000 端口（Lightsail 默认已放行 TCP 22）
  aws lightsail open-instance-public-ports \
    --region "$REGION" \
    --instance-name relaymesh-relay-01 \
    --port-info fromPort=33000,toPort=33000,protocol=tcp

  # 4. 等待 30 秒实例就绪后获取公网 IP
  aws lightsail get-instance \
    --region "$REGION" \
    --instance-name relaymesh-relay-01 \
    --query 'instance.publicIpAddress' --output text
  ```

### 3.3 Vultr（全球 32 机房 · 支持支付宝）

- **最省钱推荐机型与参考价**：
  - **Cloud Compute - Regular Performance (`vc2-1c-1gb`)**：1 vCPU、1 GB RAM、25 GB SSD、**1 TB 流量**，约 **$5/月**；
  - **High Frequency (`vhf-1c-1gb`)**：1 vCPU、1 GB RAM、32 GB NVMe、**1–2 TB 流量**，约 **$6/月**。
- **推荐机房**：东京 `nrt`、新加坡 `sgp`、首尔 `icn`、洛杉矶 `lax`、法兰克福 `fra`。
- **注册 / 支付 / CAPTCHA HITL 步骤**：
  1. 打开 `https://www.vultr.com`；
  2. **移交用户**：邮箱注册 + CAPTCHA + 绑定信用卡 / PayPal 或 **直接用支付宝预充值**（建议首充最低门槛如 $5–$10 测试）；
  3. 在 **Account → API** 开启 API Key（并把执行机 IP 加入 Access Control 白名单），将 Key 交给 Agent。
- **CLI 一键建机 + 防火墙放行 TCP `33000`**（工具：`vultr-cli` + `jq`）：
  ```bash
  export VULTR_API_KEY="<YOUR_VULTR_API_KEY>"

  # 1. 上传 SSH 公钥
  SSH_KEY_ID=$(vultr-cli ssh-key create \
    --name "relaymesh-key" \
    --key "$(cat ~/.ssh/relaymesh_ed25519.pub)" \
    -o json | jq -r '.ssh_key.id')

  # 2. 创建防火墙组并放行 TCP 22 & 33000
  FW_ID=$(vultr-cli firewall group create --description "relaymesh-fw" -o json | jq -r '.firewall_group.id')
  vultr-cli firewall rule create "$FW_ID" --ip-type v4 --protocol tcp --port 22 --subnet 0.0.0.0 --size 0
  vultr-cli firewall rule create "$FW_ID" --ip-type v4 --protocol tcp --port 33000 --subnet 0.0.0.0 --size 0

  # 3. 动态查询 Ubuntu 24.04 x64 镜像 ID
  OS_ID=$(vultr-cli os list -o json | jq -r '.os[] | select(.name | test("Ubuntu 24.04 LTS x64")) | .id' | head -n1)

  # 4. 创建实例（region 可选 nrt/sgp/icn/lax/fra）
  vultr-cli instance create \
    --region nrt \
    --plan vc2-1c-1gb \
    --os "$OS_ID" \
    --ssh-keys "$SSH_KEY_ID" \
    --firewall-group "$FW_ID" \
    --label "relaymesh-relay-01" \
    --host "relaymesh-relay-01"

  # 5. 查看分配的公网 IP（待状态变为 active）
  vultr-cli instance list
  ```

### 3.4 DigitalOcean（极简稳定 · 新手口碑之选）

- **最省钱推荐机型与参考价**：
  - **Basic Droplet (`s-1vcpu-512mb-10gb`)**：1 vCPU、512 MB RAM、10 GB SSD、**500 GB 流量**，约 **$4/月**（部分机房可选）；
  - **Basic Droplet (`s-1vcpu-1gb`)（推荐）**：1 vCPU、1 GB RAM、25 GB SSD、**1 TB 流量**，约 **$6/月**（全机房稳定可选）。
- **推荐机房**：新加坡 `sgp1`、旧金山 `sfo3`、纽约 `nyc3`、法兰克福 `fra1`。
- **注册 / 支付 / CAPTCHA HITL 步骤**：
  1. 打开 `https://cloud.digitalocean.com`；
  2. **移交用户**：注册并绑定信用卡或 PayPal（可能有小额验证预授权后原路退还）；
  3. 在 **API → Tokens** 生成 Personal Access Token（Scoped 或 Full，用完即删），交给 Agent。
- **CLI 一键建机 + 防火墙放行 TCP `33000`**（工具：`doctl`）：
  ```bash
  export DIGITALOCEAN_ACCESS_TOKEN="<YOUR_DO_TOKEN>"

  # 1. 导入 SSH 公钥
  KEY_ID=$(doctl compute ssh-key import relaymesh-key \
    --public-key-file ~/.ssh/relaymesh_ed25519.pub \
    --format ID --no-header)

  # 2. 创建 Droplet 并打标签 relaymesh
  doctl compute droplet create relaymesh-relay-01 \
    --region sgp1 \
    --size s-1vcpu-1gb \
    --image ubuntu-24-04-x64 \
    --ssh-keys "$KEY_ID" \
    --tag-names relaymesh \
    --wait

  # 3. 创建云防火墙并自动绑定所有 relaymesh 标签节点
  doctl compute firewall create \
    --name relaymesh-fw \
    --tag-names relaymesh \
    --inbound-rules "protocol:tcp,ports:22,address:0.0.0.0/0,address:::/0 protocol:tcp,ports:33000,address:0.0.0.0/0,address:::/0" \
    --outbound-rules "protocol:tcp,ports:all,address:0.0.0.0/0,address:::/0 protocol:udp,ports:all,address:0.0.0.0/0,address:::/0 protocol:icmp,address:0.0.0.0/0,address:::/0"

  # 4. 读取公网 IPv4
  doctl compute droplet list --tag-name relaymesh --format Name,PublicIPv4
  ```

### 3.5 Oracle Cloud Always Free（零元永久免费 · 10 TB/月）

- **最省钱推荐机型与参考价**：
  - **VM.Standard.A1.Flex（ARM Ampere A1）**：永久免费总配额高达 **4 OCPU + 24 GB RAM**（推荐先开 1–2 OCPU + 6 GB RAM 更容易抢到库存；**务必下载 `linux-arm64` 二进制**）；
  - **VM.Standard.E2.1.Micro（AMD x86_64）**：1/8 OCPU + 1 GB RAM，永久免费 2 台（几乎随时有货，跑个人中继绰绰有余！）；
  - **免费公网出站流量**：**10 TB / 月**，费用：**$0 / 月**（前提：仅选择带 `Always Free Eligible` 标记的规格且总块存储 ≤ 200 GB）。
- **注册 / 实卡验证 HITL 步骤**：
  1. 打开 `https://www.oracle.com/cloud/free/`；
  2. **移交用户**：填写与实体国际信用卡完全一致的姓名与账单地址、完成邮箱与手机验证（⚠️ **勿使用虚拟卡/预付卡**，注册时建议用真实常用网络避免风控拒单）；
  3. **慎选主区域（Home Region）**：注册选定后**不可修改**，免费实例只能建在主区域（推荐东京、大阪、首尔、新加坡、圣何塞、凤凰城或法兰克福）。
- **⚠️ Oracle Cloud 两大生死坑（Agent 必须显式处理！）**：
  1. **坑一：双重防火墙（90% 小白连不上的根本原因）**
     - **第一层（云端 VCN Security List）**：控制台 → **Networking → Virtual Cloud Networks** → 点进默认 VCN → **Security Lists → Default Security List** → **Add Ingress Rules**：Source CIDR `0.0.0.0/0`、IP Protocol `TCP`、Destination Port Range `33000` → 保存。
     - **第二层（实例内部预置 `iptables` 拦截）**：Oracle 官方镜像默认内置了一条 `REJECT all` 规则，即便云端放行了依然连不上！SSH 登录后**必须**执行：
       ```bash
       # 放行 TCP 33000 并永久持久化（切勿直接 flush 全部规则以免影响内部挂载）
       sudo iptables -I INPUT 6 -m state --state NEW -p tcp --dport 33000 -j ACCEPT
       sudo apt-get update && sudo apt-get install -y iptables-persistent
       sudo netfilter-persistent save
       ```
  2. **坑二：空闲实例回收机制（Idle Instance Reclamation）**
     - 未升级的免费账号如果实例连续 7 天 CPU / 网络 /（A1 内存）利用率均低于 20%，Oracle 可能自动停机回收实例。
     - **最稳防回收策略**：在控制台将账户升级为 **Pay-As-You-Go（按量付费账户）** —— 只要资源严格控制在 Always Free 额度内**依旧 $0 计费**，且官方免除空闲回收 + A1 ARM 更易开出！同时务必在 **Billing → Budgets** 设立 **$1 月度预警**，并做好 `/var/lib/relaymesh-relay` 证书与令牌备份。
- **创建路径说明**：由于 Oracle 需核对 `Always Free Eligible` 徽标以防误扣费，推荐用户在控制台图形向导中上传 `~/.ssh/relaymesh_ed25519.pub` 创建实例后，把公网 IP 交给 Agent 自动处理第二层 `iptables` 与中继部署；若已配置 `oci` CLI，亦可用 `oci compute instance launch` + `oci network security-list update` 自动化管理。

### 3.6 Linode (Akamai) & RackNerd（按小时老牌大厂 + 年付地板价补充）

#### A. Linode (Akamai Connected Cloud)
- **最省钱推荐机型与参考价**：**Nanode 1GB (`g6-nanode-1`)** — 1 vCPU、1 GB RAM、25 GB SSD、**1 TB 流量**，约 **$5/月**。推荐机房：东京 `jp-tyo-3`、大阪 `jp-osa`、新加坡 `ap-south`、洛杉矶 `us-lax`、法兰克福 `eu-central`。
- **HITL 步骤**：打开 `https://cloud.linode.com` 由用户注册绑卡 → 在 **API Tokens** 生成 Personal Access Token 交给 Agent。
- **CLI 一键建机 + 防火墙放行 TCP `33000`**（工具：`linode-cli` + `jq`）：
  ```bash
  # 前置：linode-cli configure

  # 1. 创建 Nanode 1GB 实例并注入公钥（请替换强随机临时 root 密码）
  INSTANCE_ID=$(linode-cli linodes create \
    --type g6-nanode-1 \
    --region ap-south \
    --image linode/ubuntu24.04 \
    --label relaymesh-relay-01 \
    --authorized_keys "$(cat ~/.ssh/relaymesh_ed25519.pub)" \
    --root_pass "<STRONG_RANDOM_PASSWORD>" \
    --json | jq -r '.[0].id')

  # 2. 创建云防火墙并仅放行 TCP 22 & 33000，绑定到实例
  linode-cli firewalls create \
    --label relaymesh-fw \
    --rules.inbound_policy DROP \
    --rules.outbound_policy ACCEPT \
    --rules.inbound '[{"protocol":"TCP","ports":"22","addresses":{"ipv4":["0.0.0.0/0"],"ipv6":["::/0"]},"action":"ACCEPT"},{"protocol":"TCP","ports":"33000","addresses":{"ipv4":["0.0.0.0/0"],"ipv6":["::/0"]},"action":"ACCEPT"}]' \
    --devices.linodes "$INSTANCE_ID"

  # 3. 读取公网 IPv4
  linode-cli linodes view "$INSTANCE_ID" --format 'id,label,ipv4'
  ```

#### B. RackNerd（超低预算年付特价 VPS · 支持支付宝）
- **最省钱推荐机型与参考价**：常年/黑五促销 KVM VPS — 1 vCPU、1 GB RAM、20 GB SSD、**1.5–3 TB 月流量**，常见约 **$10.98–$18/年**（折合不到 **¥7–¥12/月**！）。机房多为美国（国内直连优先洛杉矶 DC02/DC03、圣何塞、西雅图）与欧洲阿姆斯特丹。
- **协作流程（无官方 CLI，手动购买 + Agent 极速接管）**：
  1. Agent 协助用户打开 RackNerd 官网特价页，选定机房与 **Ubuntu 24.04 / Debian 12** 系统；
  2. **移交用户**：使用 **支付宝 / PayPal / 信用卡** 完成年付结算（免复杂 KYC）；
  3. 用户收到开通邮件后，把 **公网 IP（如 `192.0.2.42`）与 root 初始密码** 交给 Agent；
  4. Agent 立即登录服务器：写入 `~/.ssh/relaymesh_ed25519.pub`、禁用密码登录、**用 `ufw` 锁死端口（RackNerd 默认无云防火墙，务必仅放行 `22` 与 `33000`）**，随即一键部署 RelayMesh 中继站！

---

### 3.7 国内外 10 大云厂商横向速查总表

| 云厂商 | 区域属性 | 推荐最省套餐 | 参考价（以实时页为准） | 月流量包 | 支付方式 | 需实名 KYC | 防火墙放行要点 |
| :--- | :---: | :--- | :--- | :--- | :--- | :---: | :--- |
| **阿里云** | 国内 | 轻量 2C2G | 新人 ¥38–99/年 · 常规 ¥34–50/月 | 500 GB–1 TB | 支付宝/微信 | 是 | 轻量「防火墙」TCP `33000` |
| **腾讯云** | 国内 | Lighthouse 2C2G | 新人 ¥38–99/年 · 常规 ¥40–55/月 | 500 GB–1 TB | 微信/支付宝 | 是 | Lighthouse「防火墙」TCP `33000` |
| **华为云** | 国内 | Flexus L 2C2G | 新人 ¥38–99/年 · 常规 ¥45–60/月 | 400 GB–1 TB | 支付宝/微信 | 是 | 安全组入方向 TCP `33000` |
| **火山引擎** | 国内 | 轻量/经济型 2C2G | 新人 ¥40–110/年 · 常规 ¥40–65/月 | 500 GB–1 TB | 支付宝/微信 | 是 | 安全组入方向 TCP `33000` |
| **Hetzner** | 海外 | CAX11(ARM) / CX22 | €3.79–€4.59/月 | **20 TB**（欧区） | 信用卡/PayPal | 抽查 | `hcloud firewall` 22 + 33000 |
| **AWS Lightsail** | 海外 | nano/micro (含IPv4) | $5–$7/月 | 1–2 TB | 国际信用卡 | 手机验 | `open-instance-public-ports` 33000 |
| **Vultr** | 海外 | `vc2-1c-1gb` | $5–$6/月 | 1–2 TB | **支付宝**/卡/PP | 否 | `vultr-cli firewall` 22 + 33000 |
| **DigitalOcean** | 海外 | Basic 1C1G | $4–$6/月 | 500 GB–1 TB | 信用卡/PayPal | 否 | `doctl firewall` 22 + 33000 |
| **Oracle Free** | 海外 | A1 ARM / E2 Micro | **$0/月（永久免费）** | **10 TB** | 实体国际卡 | 严风控 | **VCN + 本机 `iptables` 双放行！** |
| **Linode / RackNerd** | 海外 | Nanode / 年付特价 | $5/月 或 $11–18/年 | 1–3 TB | 卡 / **支付宝**(RN) | 否 | Linode 云防火墙 / RN 本机 `ufw` |

---

## 四、全自动账号注册与防卡死 HITL 协作协议

为了让不懂运维的小白全程顺畅、不卡死、不被误扣费，Agent 必须严格遵守以下 **5 阶段人机协作边界表**：

| 阶段 | Agent 全自动执行（尽量替用户省心） | 必须交接给用户（HITL 合规红线） | 交接防卡死验收标志 |
| :--- | :--- | :--- | :--- |
| **1. 选型与算账** | 询问设备数与月使用时长 → 选出最优厂商与机房 → 填写 `templates/budget-estimate.md` 展示明账 | 审阅费用、流量余量与续费提示，明确授权 | 用户回复：**「同意预算，继续」** |
| **2. 账号与认证** | 打开官方注册链接，逐项提示选区、避坑项（如绝不选按量公网流量、不选 IPv6-only） | 填邮箱/手机号、**过 CAPTCHA**、填短信/邮箱 OTP、**扫码实名 KYC** | 用户回复：「已注册/已实名」 |
| **3. 绑定与付款** | 核对最终结算页规格、流量包配额与**实时应付金额**，给出明确确认清单 | 绑定银行卡或支付宝/微信扫码确认付款 | 用户回复：「已付款」 |
| **4. 凭证交接** | 提前在本地生成 `relaymesh_ed25519` 密钥对，并给出最小权限 API Token 或 SSH 密钥粘贴指引 | 在云端粘贴公钥 / 创建临时 API Token，或贴出新开机器公网 IP 与初始密码 | Agent 验证 `ssh` 或 CLI `whoami` 成功 |
| **5. 建机与交付** | 自动建机、配置云防火墙与本机防火墙仅放行 `22` & `33000`、校验并部署预编译中继、输出 `certSha256` 与 `relaymesh://connect?...` | 部署验收通过后，按提示**吊销临时云 API Token**、确认已关闭非必要自动续费 | 中继在线且安全无残留权限 |

### 防卡死交接三原则
1. **每次移交只给 1–2 个清晰动作**：例如「请您在浏览器完成微信扫码实名并点击立即支付（核对页面显示 ¥38/年 固定流量包），付完后在这里回复 **已付款** 即可，后面全部交给我。」
2. **遇审核或无货立刻给 Plan B，绝不死等刷接口**：如 Hetzner 触发 24h 人工审核或 Oracle ARM 提示 `Out of host capacity`，立刻征求用户意见切到备选机房（如 Oracle 先开 AMD E2.1.Micro）或备选厂商（Vultr / Lightsail），绝不循环脚本高频重试导致封号！
3. **用后即焚临时云凭证**：若用户提供了云厂商 API Token 或初始 root 密码，Agent 在完成开服与 SSH 公钥固化后，**必须明确提醒用户立即在控制台删除该临时 API Token**，做到最小权限、零风险残留。

---

## 五、服务器资源与流量消耗预算模型（给小白算明白账）

RelayMesh 中继服务器采用纯 Go 高并发架构，单端口 `TCP 33000` 复用控制与数据隧道，CPU 与内存极省（单核即可稳扛 1,000+ 节点，`--max-nodes 1200`）。**成本的核心决定因素是「网络带宽与月流量包」，而非大 CPU/大内存！**

### 5.1 硬件规格与节点规模对照表

| 使用规模与典型场景 | 推荐硬件规格 | 推荐公网带宽 | 预估月流量消耗 | 典型适配套餐 |
| :--- | :--- | :--- | :--- | :--- |
| **1–10 台个人设备**<br/>日常办公远控 + 偶尔隔离浏览器代理 | **1C1G 或 2C2G** | 国内 ≥ 3–5 Mbps<br/>海外共享 1 Gbps | **50 – 300 GB / 月** | 国内轻量 2C2G / Oracle Free / RackNerd / Lightsail $5 / Vultr $5 / Hetzner CAX11 |
| **10–100 台团队 / 多设备**<br/>多人并行远控 + 多地区代理测试 | **2C2G – 2C4G** | 国内 ≥ 10–30 Mbps<br/>海外共享 1 Gbps | **300 GB – 2 TB / 月** | Hetzner CX22 (20 TB) / Lightsail $7–$12 / 国内高流量轻量包 |
| **100–1,000 台大规模网格**<br/>企业/工作室级运维集群（单核轻松撑千节点） | **2C4G – 4C8G** | 独立大带宽口 | **2 TB – 20 TB / 月** | Hetzner CX32 / CPX31（单台即含 20 TB，可双机热备）或国内高配集群 |

### 5.2 分场景单位时间流量消耗速查表

| 业务动作 | 单位消耗估算（原始有效流量） | 说明与体感备注 |
| :--- | :--- | :--- |
| **节点心跳待机** | **< 5 MB / 天 / 节点**（约 0.15 GB / 月） | 几乎为零！挂 10 台设备在线一整月仅约 1.5 GB |
| **远程命令行终端（Shell）** | **< 10 MB / 小时** | 纯文本交互，极省流量 |
| **高清远程桌面 + 实时音频**<br/>（5 FPS 办公画面 + 24 kHz 音频同步） | **~0.5 – 1.5 GB / 小时** | 写文档/改代码偏 0.5 GB/h；高频滚屏、看设计稿或播视频偏 1.5 GB/h |
| **独立隔离浏览器 / 代理上网** | **~0.2 – 0.8 GB / 小时** | 图文检索偏 0.2 GB/h；含高清图片/视频流偏 0.8 GB/h |

> **⚠️ 极其重要的「双向中转」算账公式（防止低估流量！）**：
> 中继服务器同时接收被控端发来的画面/数据（入站）并转发给主控端（出站）：
> - **海外主流云（Hetzner / Lightsail / Vultr / DO / Oracle / Linode）**：普遍仅统计 **出站（Outbound）** 流量，中继转发约计 **1×**；考虑重传与波峰，安全余量系数取 **`1.5`**。
> - **国内部分轻量应用服务器流量包**：按 **入站 + 出站双向总和** 计费，中继转发约计 **2×**；安全余量系数必须取 **`2.0`**！
>
> ```text
> 预估月总流量 (GB) = (节点数 × 0.15 + 月远控小时数 × 1.0 + 月代理小时数 × 0.5 + 月终端小时数 × 0.01) × 安全余量系数
> ```
>
> **小白手算示范**：小明有 **3 台电脑**，每月远程桌面 **30 小时** + 代理浏览 **20 小时** + 终端 **10 小时**：
> - 原始有效流量 = `3×0.15 + 30×1.0 + 20×0.5 + 10×0.01` = **40.55 GB / 月**；
> - 按海外出站计费（×1.5）≈ **61 GB/月**；按国内双向流量包计费（×2.0）≈ **81 GB/月**；
> - 结论：哪怕最便宜的 **500 GB 月流量包**，也只用了不到 **17%**，完全高枕无忧！

### 5.3 三档典型月度预算套餐一览

| 预算档位 | 适用人群 | 国内云参考方案 | 海外云参考方案 |
| :--- | :--- | :--- | :--- |
| **个人极省档** | 1–10 台个人电脑/手机日常救场 | 阿里/腾讯/华为新人轻量 2C2G<br/>**约 ¥3–¥8/月**（¥38–99/年），常规续费期约 **¥34–¥45/月** | **Oracle Always Free：$0/月**（10 TB）<br/>RackNerd 年付：约 **$1–$1.5/月**<br/>Hetzner CAX11：**€3.79/月**（20 TB）<br/>Lightsail/Vultr/DO：**$5–$6/月** |
| **团队主力档** | 10–100 台多设备协同与代理 | 国内轻量 2C4G / 4C4G 大流量包<br/>**约 ¥40–¥80/月**（1–2 TB） | **Hetzner CX22：约 €4.5/月**（2C4G + **20 TB**）<br/>AWS Lightsail $7–$12/月（2–3 TB） |
| **千节点集群档** | 100–1,000 台规模化节点网格 | 多机房固定大带宽或企业集群<br/>**约 ¥150–¥500/月**（视峰值带宽） | **Hetzner CX32 / CPX31（4C8G + 20 TB）**<br/>单台约 **€7.5–€15/月**，双机热备不到 €30/月 |

### 5.4 省钱与防超支 4 条铁律（开服后必交代给用户）

1. **铁律一：永远锁死「固定流量包 / 固定带宽封顶」**：拒绝裸奔按量计费公网流量，彻底消灭“忘关远程桌面一夜醒来欠费几百块”的风险。
2. **铁律二：第一时间开启账单/流量告警**：国内云开启「流量包余量 80% 短信提醒」与「账户余额预警」；海外云（AWS / Oracle / DigitalOcean）顺手建一条 **$1 或 $10 月度预算邮件告警**。
3. **铁律三：买完立刻关闭非必要「自动续费」**：特别是国内首年特惠机（¥38–99/年），下单成功就去费用中心关闭自动续费并在手机日历设好到期前 15 天提醒，防止次年按原价自动扣款。
4. **铁律四：就近选区 + 不用即关远控开关**：低延迟机房不仅鼠标和声音跟手，还能大幅减少网络重传带来的隐形流量损耗；平时不操控时顺手关掉节点端远程桌面授权，既省流量又让安全度拉满。

---

## 六、开源支持与官方云厂商优惠入口（Support OSS / Official Partner Credit Links）

> **透明与客观声明（Editorial Independence Guarantee）**：
> - 上述所有云厂商排序与推荐 **100% 基于客观价格、固定流量包余量、机房延迟与新手易用性**。
> - **Oracle Cloud Always Free（$0/月 · 10 TB）** 与 **Hetzner Cloud（€3.79+/月 · 20 TB）** 保持完全独立客观推荐，不参与任何商业推广返佣，只要符合你的网络与账单条件，依然是最具性价比的选择。
> - 下方为各主流厂商的官方直达入口（维护者如配置了官方云推广/新客代金券链接，用户通过入口注册通常可获得官方新客抵扣额度，同时支持 RelayMesh 开源项目的持续维护，且**绝不增加用户任何额外费用**）：

<!-- MAINTAINER_NOTE: Replace official base URLs below with your personal verified cloud referral/credit URLs if desired. Never alter pricing objectivity or promote pay-as-you-go bandwidth traps. -->

| 云厂商 / Cloud Provider | 官方直达 / Partner Credit Link | 备注 / Notes |
| :--- | :--- | :--- |
| **阿里云 (Alibaba Cloud)** | [https://www.aliyun.com/product/swas](https://www.aliyun.com/product/swas) <!-- AFFILIATE_SLOT: ALIYUN --> | 国内轻量应用服务器（优先固定流量包） |
| **腾讯云 (Tencent Cloud)** | [https://cloud.tencent.com/product/lighthouse](https://cloud.tencent.com/product/lighthouse) <!-- AFFILIATE_SLOT: TENCENT_CLOUD --> | 国内轻量应用服务器 Lighthouse（微信/支付宝直付） |
| **DigitalOcean** | [https://www.digitalocean.com/](https://www.digitalocean.com/) <!-- AFFILIATE_SLOT: DIGITALOCEAN --> | 新手友好 Basic Droplet（常见新客试用抵扣额度） |
| **Vultr** | [https://www.vultr.com/](https://www.vultr.com/) <!-- AFFILIATE_SLOT: VULTR --> | 全球 32 机房、支持支付宝（常见新客试用金） |
| **RackNerd** | [https://www.racknerd.com/](https://www.racknerd.com/) <!-- AFFILIATE_SLOT: RACKNERD --> | 超低年付特价 KVM VPS、支持支付宝 |
| **Hetzner Cloud** *(Unbiased · Non-Affiliate)* | [https://www.hetzner.com/cloud](https://www.hetzner.com/cloud) | 客观推荐：欧洲 20 TB/月性价比标杆 |
| **Oracle Cloud Always Free** *(Unbiased · Non-Affiliate)* | [https://www.oracle.com/cloud/free/](https://www.oracle.com/cloud/free/) | 客观推荐：$0/月永久免费层（10 TB/月，实卡审核） |

> ☁️ **不想自己买 VPS、管防火墙或做续费维护？**  
> Don't want to rent or maintain a VPS at all? Compare **DIY Self-Hosted VPS** vs **Managed RelayMesh Cloud**（官方托管零运维方案与早鸟席位）：**[https://boring-moke.github.io/RelayMesh/#pricing](https://boring-moke.github.io/RelayMesh/#pricing)**
