import { SITE_CONFIG, getRepoUrls, resolveCheckoutUrl } from "./config.js";

const URLS = getRepoUrls(SITE_CONFIG);

/* ============================================================================
   1. BILINGUAL DICTIONARY (EN / 中文)
   ============================================================================ */
const I18N = {
  en: {
    "meta.title": "RelayMesh v2.0 — Zero-Trust Remote Control & 0.1s Emergency Kill Switch",
    "meta.desc":
      "Pure-Go, zero-Electron remote desktop, terminal, and multi-exit encrypted proxy across Windows, macOS, Linux, iOS, and Android — with mandatory rotating passcodes and a 0.1s Emergency Kill Switch.",

    "nav.demo": "0.1s Kill Demo",
    "nav.features": "Security & AI",
    "nav.showcase": "Real UI",
    "nav.compare": "Compare",
    "nav.calculator": "Savings",
    "nav.pricing": "Pricing",
    "nav.earlyAccess": "Join Early-Bird Cloud",

    "hero.eyebrow": "RelayMesh v2.0.0 · MIT Open Source · Pure-Go Zero-Electron",
    "hero.titleStart": "Pocket Every Computer You Own.",
    "hero.titleHighlight": "Keep the 0.1s Kill Switch in Your Hand.",
    "hero.subtitle":
      "Encrypted remote desktop, shell, and isolated multi-exit proxy over a single TLS 1.3 port (:33000). Zero permanent passwords, zero Electron bloat, native across Windows, macOS, Linux, iOS & Android — self-host free forever or launch in 30 seconds on Managed Cloud.",
    "hero.downloadNode": "Node Client (18+ Archs & Bundles)",
    "hero.downloadRelay": "Relay Server (Linux amd64)",
    "hero.ctaFounder": "Claim Founder Pass ($59 / ¥299)",
    "hero.ctaDemo": "Try 0.1s Kill Switch ↓",
    "hero.allReleases": "All Releases & SHA256SUMS",
    "hero.aiSkillLink": "Zero-CLI AI Auto-Installer Skill",

    "trust.tls": "Single-Port TLS 1.3 (:33000)",
    "trust.kill": "0.1s Host Emergency Kill",
    "trust.passcode": "Mandatory Rotating Dynamic Passcode",
    "trust.mit": "100% MIT Open Source · Zero Telemetry",

    "demo.badgeLive": "LIVE INTERACTIVE SANDBOX",
    "demo.badgeKilled": "SESSION REVOKED · HOST PROTECTED",
    "demo.stopwatchLabel": "Kill Teardown Latency:",
    "demo.masterTitle": "Remote Controller (Master)",
    "demo.masterConnected": "STREAMING · E2E",
    "demo.masterRevoked": "REVOKED · WIPED",
    "demo.cursorTag": "Master Cursor",
    "demo.clipToast": "✓ Clipboard & Audio Synced",
    "demo.revokedTitle": "Remote Session Revoked — Zero Residual Frames",
    "demo.revokedDesc":
      "Host PC triggered Emergency Kill. Yamux streams terminated, GPU canvas wiped black, shell PID killed, and dynamic passcode auto-rotated.",
    "demo.chipZero": "0 Cached Frames",
    "demo.chipRotated": "Passcode Rotated",
    "demo.replayBtn": "↻ Replay Demo",
    "demo.hostTitle": "Host PC (RelayMesh Node)",
    "demo.hostOnline": "NODE ONLINE",
    "demo.hostBannerActive": "ACTIVE REMOTE SESSION",
    "demo.hostBannerSubActive": "Master (MacBook Pro) is currently viewing & controlling your desktop.",
    "demo.hostBannerKilled": "SESSION TERMINATED · HOST PROTECTED (0.098s)",
    "demo.hostBannerSubKilled": "Remote viewer wiped pitch-black with zero residual frames. Dynamic passcode rotated.",
    "demo.killBtn": "EMERGENCY KILL",
    "demo.deviceCodeLabel": "9-Digit Device Code",
    "demo.deviceCodeHint": "Resettable anytime",
    "demo.passcodeLabel": "8-Char Dynamic Passcode",
    "demo.passcodeHint": "Auto-rotates after session",
    "demo.passcodeRotated": "✓ Auto-rotated just now!",
    "demo.toggleDesktop": "Allow Built-in Remote Desktop",
    "demo.toggleShell": "Allow Remote Terminal Shell",
    "demo.footerHint":
      "👆 Click the crimson EMERGENCY KILL button (or flip the Remote Desktop toggle OFF) to feel the real 0.098s teardown & black-screen lock.",
    "demo.footerSpec": "Default-Deny · Zero Static Passwords · 5-Fail Lockout",

    "features.eyebrow": "Built for Sovereignty & Speed",
    "features.title": "Why Engineers & Prosumers Switch to RelayMesh",
    "features.desc":
      "Every annoyance in legacy remote desktop tools — static password anxiety, 300MB Electron memory hogs, ICP firewall headaches, and painful multi-node setup — eliminated at the protocol layer.",
    "features.c1Title": "0.1s Host Kill Switch & Default-Deny",
    "features.c1Desc":
      "Newly installed Nodes deny remote desktop & shell by default. Whenever a session is live, a blood-red banner appears — one click kills Yamux streams, shell PIDs, audio, and wipes the remote viewport pitch-black.",
    "features.c2Title": "Zero Static Passwords — Ever",
    "features.c2Desc":
      "End-to-end HMAC-SHA256 challenge auth pairs a permanent 9-digit Device Code with an 8-char Dynamic Passcode that auto-rotates (after session / 15m / 1h / 6h / 24h) and locks + rotates after 5 failed attempts.",
    "features.c3Title": "Single-Port TLS 1.3 (:33000) + Cert Pinning",
    "features.c3Desc":
      "HTTPS/WSS control plane and Yamux data streams multiplex over one encrypted port — zero plaintext HTTP, constant-time SHA-256 certificate pinning, and no ICP web filing required on Mainland China cloud VPSs.",
    "features.c4Title": "Pure-Go, Zero-Electron, 18+ Architectures",
    "features.c4Desc":
      "Tiny native Wails v2 desktop apps + 18-arch CGO-free headless daemon (Windows, macOS, Linux, ARM, RISC-V, MIPS, iOS, Android). UI and daemon are decoupled — close the window, stay online.",
    "features.c5Title":
      "Zero-CLI Deployment: Official AI Operator Skill (Antigravity / Claude Code / Cursor / Codex)",
    "features.c5Desc":
      "Never bought a VPS before? Drop skills/relaymesh-operator into your AI coding assistant. It compares 10 global & China cloud providers, shows a transparent budget sheet before spending $1, sets up passwordless SSH, installs official SHA256-verified binaries, avoids Windows Session 0 black-screen traps, and runs a 7-point security acceptance test.",

    "common.copy": "Copy",
    "common.copied": "Copied!",

    "showcase.eyebrow": "Real v2.0.0 Screenshots — Zero Mockups",
    "showcase.title": "Simple Mode by Default. Expert Power One Click Away.",
    "showcase.desc":
      "Inspect the actual native Desktop & Mobile interfaces across Master Console, Node Host, and Expert Multi-Exit Telemetry. Click any screenshot to zoom.",
    "showcase.tabMaster": "Master Console",
    "showcase.tabNode": "Node Host & Kill Switch",
    "showcase.tabMobile": "iOS & Android Mobile",
    "showcase.tabExpert": "Expert & Multi-Exit",
    "showcase.zoom": "Click to zoom",
    "showcase.videoTitle": "Watch 60s–75s Official Product & Story Demos (1080p MP4)",
    "showcase.videoAll": "Open Full Theater on GitHub →",

    "videos.v1Title": "RelayMesh v2.0.0 Feature Highlights",
    "videos.v1Desc": "60-second fast-paced overview of security & multi-platform control.",
    "videos.v2Title": "Emergency Hotpot Rescue (Live Action A)",
    "videos.v2Desc": "Client urgent revision at dinner — rescued from iPhone in 30 seconds.",
    "videos.v3Title": "Isolated Browser, Shell & Instant Kill",
    "videos.v3Desc": "Focused UI walkthrough of real desktop, terminal & 0.1s disconnect.",
    "videos.v4Title": "Animated Workplace Twist (Edition B)",
    "videos.v4Desc": "Pure-code skeletal animation edition of the 5-minute rescue story.",

    "compare.eyebrow": "Honest Architecture Comparison",
    "compare.title": "How RelayMesh Stacks Up Against Legacy Tools",
    "compare.desc":
      "Replace separate remote desktop subscriptions, reverse proxies, and VPN seat fees with one MIT-licensed binary.",
    "compare.colFeature": "Capability",
    "compare.r1": "Open Source License",
    "compare.r1Rm": "✓ MIT (Permissive)",
    "compare.proprietary": "Proprietary",
    "compare.partialOss": "Partial / BSL",
    "compare.r2": "0.1s Emergency Kill + Zero Residual Frames",
    "compare.r2Rm": "✓ Native 0.098s Wipe",
    "compare.no": "✕ No",
    "compare.r3": "Mandatory Rotating Passcode (No Static PW)",
    "compare.r3Rm": "✓ Enforced + 5-Fail Lock",
    "compare.staticAllowed": "Static PW allowed",
    "compare.r4": "Remote Desktop + Shell + Multi-Exit Proxy in 1 Port",
    "compare.r4Rm": "✓ All-in-One TLS :33000",
    "compare.desktopOnly": "Desktop only",
    "compare.networkOnly": "Network only (no GUI)",
    "compare.r5": "Binary Footprint & RAM",
    "compare.r5Rm": "✓ ~8MB Pure Go / Wails",
    "compare.r6": "Free Commercial Self-Hosting",
    "compare.r6Rm": "✓ Unlimited ($4 VPS)",
    "compare.paidPerSeat": "Paid per seat",
    "compare.rustdeskPro": "Pro features paid",
    "compare.nodeCap": "Free tier capped",
    "compare.r7": "AI Agent 1-Click Cloud Setup Skill",
    "compare.r7Rm": "✓ Official 6-Phase Skill",

    "calc.eyebrow": "Interactive Savings Calculator",
    "calc.title": "Calculate Your Real Monthly Cost & Annual Savings",
    "calc.desc":
      "Slide your fleet size, daily remote hours, and multi-exit proxy usage to compare legacy seat licenses against RelayMesh Managed Cloud and MIT Self-Hosting.",
    "calc.regionLabel": "Region & Currency",
    "calc.devicesLabel": "Connected Devices / Nodes",
    "calc.hoursLabel": "Daily Active Remote Hours",
    "calc.proxyLabel": "Multi-Exit Proxy Traffic / Month",
    "calc.estTrafficLabel": "Estimated Monthly Relay Bandwidth",
    "calc.savingsBadge": "Estimated Annual Savings vs Legacy Stack",
    "calc.ctaCloud": "Lock In Recommended Cloud Plan",
    "calc.ctaPricing": "View Full Pricing ↓",

    "pricing.eyebrow": "Transparent Dual-Currency Pricing",
    "pricing.title": "Free MIT Forever to Self-Host. Affordable Managed Cloud When You Want Zero Ops.",
    "pricing.desc":
      "Switch freely between Global USD and Mainland China CNY pricing — every Managed Cloud tier includes global + CN-friendly TLS 1.3 relays and instant cancellation.",
    "pricing.monthly": "Monthly",
    "pricing.annual": "Annual",
    "pricing.save28": "Save 28%",
    "pricing.forever": "/ forever",
    "pricing.perMo": "/ mo",
    "pricing.mitForever": "MIT License · Unlimited Devices",
    "pricing.popular": "★ Most Popular",

    "pricing.p1Name": "Community OSS",
    "pricing.p1Tag": "Full MIT source & binaries — self-host on any VPS forever.",
    "pricing.p1f1": "All Desktop, Mobile & 18-arch Node binaries",
    "pricing.p1f2": "0.1s Emergency Kill + Rotating Dynamic Passcodes",
    "pricing.p1f3": "Single-port TLS 1.3 Relay Server + Docker",
    "pricing.p1f4": "Official AI Operator Auto-Deploy Skill included",
    "pricing.p1Cta": "Download Free (MIT)",

    "pricing.p2Name": "Cloud Personal",
    "pricing.p2Tag": "Skip VPS setup — connect home, work & phone in 30 seconds.",
    "pricing.p2f1": "Up to 5 managed online devices",
    "pricing.p2f2": "100 GB / mo low-latency TLS 1.3 relay traffic",
    "pricing.p2f3": "Auto-pinned TLS certificates & 1-click QR join",
    "pricing.p2f4": "Zero VPS maintenance · Global & CN edge relays",
    "pricing.ctaPlan": "Get Early-Bird Access",

    "pricing.p3Name": "Pro",
    "pricing.p3Tag": "For power developers, freelancers & multi-region workflows.",
    "pricing.p3f1": "Up to 25 devices + unlimited mobile controllers",
    "pricing.p3f2": "500 GB / mo priority multi-region relay bandwidth",
    "pricing.p3f3": "Multi-exit isolated browser profiles & proxy routing",
    "pricing.p3f4": "30-day session audit trail & priority support",
    "pricing.ctaPro": "Reserve Pro Plan",

    "pricing.p4Name": "Team / Studio",
    "pricing.p4Tag": "Fleet management, RBAC & pooled traffic for teams.",
    "pricing.p4f1": "Up to 100 devices & 10 team operators",
    "pricing.p4f2": "2 TB / mo pooled priority relay bandwidth",
    "pricing.p4f3": "Role-based device groups & CSV/JSON audit export",
    "pricing.p4f4": "Dedicated relay region pinning + SLA channel",
    "pricing.ctaTeam": "Reserve Team Plan",

    "offers.founderBadge": "🔥 Limited 250-Seat Launch Special",
    "offers.founderTitle": "Founder Pass",
    "offers.founderDesc":
      "One-time payment: Lifetime Self-Host Pro toolkit + 2 full years of RelayMesh Managed Cloud Pro + Founder badge in GitHub & priority feature voting.",
    "offers.seatsLeft": "184 / 250 seats remaining",
    "offers.oneTime": "One-time · No renewal",
    "offers.founderCta": "Claim Founder Pass →",

    "offers.dfyBadge": "🛠️ 30-Min Concierge",
    "offers.dfyTitle": "Done-For-You Private Relay Setup",
    "offers.dfyDesc":
      "We deploy & harden your own VPS relay, configure TLS cert pinning, connect your desktop + mobile nodes, and verify the 7-point acceptance checklist live with you.",
    "offers.dfyCta": "Book 30-Min Setup",

    "offers.mspBadge": "🏢 Commercial & White-Label",
    "offers.mspTitle": "MSP / OEM Annual License",
    "offers.mspDesc":
      "Custom brand signing, private relay clusters, SSO/OIDC hooks, dedicated engineering Slack/WeChat channel, and commercial indemnity SLA.",
    "offers.mspCta": "Request Commercial Quote",

    "faq.eyebrow": "Common Questions",
    "faq.title": "Everything You Need to Know Before Launching",
    "faq.q1": "Is the self-hosted version really MIT open source with no hidden device cap?",
    "faq.a1":
      "Yes. RelayMesh v2.0.0 core (Master Console, Node UI, 18-architecture Node Service, Mobile apps, Relay Server, and AI Operator Skill) is released under the permissive MIT License. Self-host on a $4/mo VPS or domestic fixed-traffic server with unlimited devices forever.",
    "faq.q2": "Do I need an ICP website filing to run a Relay Server in Mainland China?",
    "faq.a2":
      "No. RelayMesh uses a single non-web TLS 1.3 multiplexed port (TCP 33000) directly over your server IP with SHA-256 certificate pinning — no HTTP port 80/443 or domain ICP filing is required. Choose a fixed monthly traffic bundle (e.g., Lighthouse / Alibaba / Huawei Flexus) so you never get surprise bandwidth bills.",
    "faq.q3": "How does the 0.1s Emergency Kill Switch guarantee zero residual frames?",
    "faq.a3":
      "When the Host PC clicks Emergency Kill (or toggles remote control off), the Node sends a priority encrypted revocation control frame over TLS 1.3, immediately tears down all active Yamux streams, terminates remote shell child processes and audio capture, rotates the dynamic passcode, and triggers an immediate black-canvas wipe on the Master viewer.",
    "faq.q4": "If I close the RelayMesh Node window on my office PC, will it disconnect?",
    "faq.a4":
      "Never. RelayMesh Node strictly separates the lightweight UI from the pure-Go background daemon. Closing the UI window keeps your node steadily online in the background without cluttering your taskbar. On Windows, our installer runs inside your active desktop session so you never hit Session 0 black screens.",
    "faq.q5": "How do Global (USD) and Mainland China (CNY) payments work for Cloud & Founder Pass?",
    "faq.a5":
      "Global users pay seamlessly in USD via Card / Creem / Paddle; Mainland China users pay in CNY via Alipay / WeChat / Afdian. Reserve your spot in 10 seconds with the Early-Bird modal to lock in Founder Pass pricing ($59 / ¥299) before the 250-seat cap fills.",

    "cta.title": "Take Back Control of Every Screen You Own.",
    "cta.desc":
      "Download the MIT-licensed binaries right now, deploy with your AI assistant in minutes, or lock in one of the 250 Founder Passes.",
    "cta.download": "Download RelayMesh v2.0.0",
    "cta.founder": "Reserve Founder Pass ($59 / ¥299)",

    "footer.tagline":
      "Zero-Electron, pure-Go encrypted remote control & multi-exit node platform. Built for speed, privacy, and absolute host sovereignty.",
    "footer.colProduct": "Product",
    "footer.colResources": "Resources",
    "footer.colCommunity": "Community",
    "footer.releases": "Official Releases & SHA256",
    "footer.manual": "Illustrated User Manual",
    "footer.aiSkill": "AI Operator Skill",
    "footer.security": "Security & Threat Model",
    "footer.discussions": "GitHub Discussions",
    "footer.discord": "Discord / Global Community",
    "footer.wechat": "WeChat / CN Community Guide",
    "footer.zeroCdn": "Zero third-party trackers · Zero external CDNs · Pure static edge delivery",

    "modal.title": "Reserve Your RelayMesh Plan",
    "modal.subtitle":
      "Lock in v2.0 Launch & Founder pricing today. We'll notify you immediately with your checkout link — zero spam.",
    "modal.emailLabel": "Work or Personal Email",
    "modal.planLabel": "Preferred Plan",
    "modal.optFounder": "🔥 Founder Pass — $59 / ¥299 (Lifetime Self-Host Pro + 2yr Cloud)",
    "modal.optPersonal": "Cloud Personal — $5.90/mo ($49/yr) | ¥19/mo (¥149/yr)",
    "modal.optPro": "★ Pro — $14.90/mo ($139/yr) | ¥49/mo (¥399/yr)",
    "modal.optTeam": "Team / Studio — $39/mo ($369/yr) | ¥149/mo (¥1,299/yr)",
    "modal.optDfy": "🛠️ Done-For-You 30-Min Private Relay Setup — $39 / ¥199",
    "modal.optMsp": "🏢 MSP / OEM Annual License — $499–$2,999/yr",
    "modal.regionLabel": "Region & Preferred Payment",
    "modal.regGlobal": "🌍 Global — USD (Card / Apple Pay / Creem / Paddle)",
    "modal.regCn": "🇨🇳 Mainland China — CNY (WeChat / Alipay / Afdian)",
    "modal.useCaseLabel": "Primary Use Case",
    "modal.uc1": "Personal Remote Work / Mobile Emergency Rescue",
    "modal.uc2": "Developer / Multi-Server / Homelab Fleet",
    "modal.uc3": "Multi-Exit Isolated Browser / Cross-Border Ops",
    "modal.uc4": "Studio / IT Team / MSP Client Support",
    "modal.submit": "Reserve Early-Bird Spot →",
    "modal.receiptTitle": "✓ Reservation Recorded!",
    "modal.proceedCheckout": "Proceed to Live Checkout →",
    "modal.confirmGithub": "Confirm Priority Spot on GitHub Discussions →",
    "modal.copyReceipt": "Copy Reservation Summary",
  },

  zh: {
    "meta.title": "RelayMesh v2.0 — 零信任远程控制与 0.1 秒紧急切断",
    "meta.desc":
      "纯 Go 零 Electron 跨平台远程桌面、终端与多出口加密代理，覆盖 Windows、macOS、Linux、iOS 与 Android，强制动态轮换密钥与 0.1 秒紧急切断。",

    "nav.demo": "0.1s 秒断体验",
    "nav.features": "安全与 AI 代装",
    "nav.showcase": "真实界面",
    "nav.compare": "竞品横评",
    "nav.calculator": "省钱计算器",
    "nav.pricing": "价格方案",
    "nav.earlyAccess": "抢占早鸟托管云",

    "hero.eyebrow": "RelayMesh v2.0.0 · MIT 开源 · 纯 Go 零 Electron 轻量化",
    "hero.titleStart": "把全世界的电脑装进口袋，",
    "hero.titleHighlight": "把 0.1 秒最高切断权握在自己手里。",
    "hero.subtitle":
      "单端口全 TLS 1.3 (:33000) 复用：高清远程桌面、远程终端与独立隔离多出口代理一步到位。彻底告别永久静态密码与百兆臃肿客户端，覆盖 Windows / macOS / Linux / iOS / Android —— MIT 永久免费自托管，或 30 秒免运维接入托管云。",
    "hero.downloadNode": "被控节点端 (18+ 架构与桌面套装)",
    "hero.downloadRelay": "云端中继服务端 (Linux amd64)",
    "hero.ctaFounder": "抢购 250 席创始通行证 (¥299 / $59)",
    "hero.ctaDemo": "现场试玩 0.1s 紧急切断 ↓",
    "hero.allReleases": "全部官方发行包与 SHA256 校验",
    "hero.aiSkillLink": "零命令行 · AI 助手一条龙代装技能包",

    "trust.tls": "单端口 TLS 1.3 (:33000) · 国内免备案",
    "trust.kill": "0.1 秒被控端一键紧急切断",
    "trust.passcode": "9 位设备码 + 强制轮换动态密钥",
    "trust.mit": "100% MIT 开源 · 零遥测零后门",

    "demo.badgeLive": "可交互实时沙盒 · 点右侧红色按钮试玩",
    "demo.badgeKilled": "远程会话已秒断 · 本机已安全锁定",
    "demo.stopwatchLabel": "本次切断耗时：",
    "demo.masterTitle": "远程主控端 (Master)",
    "demo.masterConnected": "实时操控中 · 端到端加密",
    "demo.masterRevoked": "已切断 · 画面清零",
    "demo.cursorTag": "主控指针",
    "demo.clipToast": "✓ 中文输入法 · 剪贴板 · 声音同步中",
    "demo.revokedTitle": "远程会话已安全切断 — 零残留画面",
    "demo.revokedDesc":
      "被控电脑已触发紧急切断：所有 Yamux 隧道流立即销毁、主控端画面瞬间黑屏清空、远端 Shell 进程强杀，且 8 位动态连接密钥已自动换新。",
    "demo.chipZero": "0 残留帧画面",
    "demo.chipRotated": "动态密钥已换新",
    "demo.replayBtn": "↻ 重新体验秒断",
    "demo.hostTitle": "被控电脑端 (RelayMesh Node)",
    "demo.hostOnline": "节点在线",
    "demo.hostBannerActive": "正在被远程操控",
    "demo.hostBannerSubActive": "主控端 (MacBook Pro) 正在实时查看并操作你的屏幕。",
    "demo.hostBannerKilled": "会话已安全终止 · 本机已锁定 (0.098s)",
    "demo.hostBannerSubKilled": "主控端画面已瞬间黑屏清零，动态密钥自动换新，未获重新授权前无法再次连入。",
    "demo.killBtn": "紧急切断 (EMERGENCY KILL)",
    "demo.deviceCodeLabel": "9 位专属设备码",
    "demo.deviceCodeHint": "随时可一键重置",
    "demo.passcodeLabel": "8 位动态连接密钥",
    "demo.passcodeHint": "每次断开自动换新",
    "demo.passcodeRotated": "✓ 刚刚已自动换新！",
    "demo.toggleDesktop": "允许内置远程桌面控制",
    "demo.toggleShell": "允许内置远程命令行终端",
    "demo.footerHint":
      "👆 点击右侧醒目的红色「紧急切断」按钮（或直接拨关远程桌面开关），亲眼感受 0.098s 黑屏锁死与密钥换新。",
    "demo.footerSpec": "默认拒绝远控 · 禁用永久静态密码 · 错 5 次自动锁定换密",

    "features.eyebrow": "为绝对掌控权与极致流畅而生",
    "features.title": "为什么工程师与重度多设备用户都在换用 RelayMesh",
    "features.desc":
      "把传统远控最让人窒息的痛点——静态密码偷窥焦虑、300MB Electron 内存黑洞、国内云主机备案折腾、复杂命令行部署——从协议层彻底清零。",
    "features.c1Title": "0.1 秒紧急切断 + 默认完全拒绝远控",
    "features.c1Desc":
      "新装节点默认关闭远控授权；一旦有人连入，顶部立刻亮起醒目血红警示条。点击「紧急切断」瞬间销毁隧道、强杀远端终端并让对方屏幕黑屏清零。",
    "features.c2Title": "彻底告别永久静态密码",
    "features.c2Desc":
      "端到端 HMAC-SHA256 挑战验证：9 位设备码 + 8 位动态连接密钥（支持每次断开 / 15 分钟 / 1 小时 / 6 小时 / 24 小时强制轮换），连错 5 次立即锁定并自动换密。",
    "features.c3Title": "单端口全 TLS 1.3 (:33000) + 证书指纹钉扎",
    "features.c3Desc":
      "HTTPS/WSS 控制面与 Yamux 数据面全走单一加密端口，默认禁用明文 HTTP，常数时间 SHA-256 证书指纹钉扎，国内轻量云服务器直接 IP 接入无需 ICP 备案。",
    "features.c4Title": "纯 Go 零 Electron，覆盖 18+ 系统与芯片架构",
    "features.c4Desc":
      "原生 Wails v2 桌面端仅几 MB 大小，配套 18 种架构纯 Go 后台服务（含 ARM / RISC-V / MIPS / iOS / Android）。界面与后台彻底分离，叉掉窗口照常稳稳在线。",
    "features.c5Title":
      "零命令行直装：官方 AI 运维技能包（支持 Antigravity / Claude Code / Cursor / Codex）",
    "features.c5Desc":
      "从没买过云服务器？把 skills/relaymesh-operator 放进你的 AI 助手：自动横评 10 大国内外云厂商并锁定固定流量包防账单刺客、花第 1 分钱前先给透明预算表、自动配免密 SSH 与 SHA256 官方现成包、绕开 Windows Session 0 黑屏坑并完成 7 项安全验收。",

    "common.copy": "复制命令",
    "common.copied": "已复制！",

    "showcase.eyebrow": "v2.0.0 全端真实界面 · 拒绝概念图",
    "showcase.title": "默认极简模式一屏搞定，专家视图一键切换",
    "showcase.desc":
      "浏览主控端、被控端、手机端与多出口专家监控面板的真实运行截图，点击任意图片可高清放大。",
    "showcase.tabMaster": "总控端桌面",
    "showcase.tabNode": "节点端与秒断",
    "showcase.tabMobile": "iOS 与 Android 手机",
    "showcase.tabExpert": "专家模式与多出口",
    "showcase.zoom": "点击放大",
    "showcase.videoTitle": "1 分钟看懂 RelayMesh：4 支 1080p 官方宣传片与短剧",
    "showcase.videoAll": "前往 GitHub 观看全部高清短片 →",

    "videos.v1Title": "RelayMesh v2.0.0 全功能亮点宣传片",
    "videos.v1Desc": "60 秒快节奏总览跨平台远控、动态密钥与秒断安全升级。",
    "videos.v2Title": "《下火锅遇甲方急改方案》(A 版实拍短剧)",
    "videos.v2Desc": "75 秒爆笑剧情：手机 30 秒连回公司电脑极限救场。",
    "videos.v3Title": "隔离浏览器、终端与 0.1s 秒断界面动效",
    "videos.v3Desc": "75 秒聚焦真实界面操作演示，一镜看完核心工作流。",
    "videos.v4Title": "职场反转小剧场 (B 版纯代码骨骼动画)",
    "videos.v4Desc": "同款 75 秒爆笑短剧的纯代码手绘骨骼动画剧场版。",

    "compare.eyebrow": "硬核架构横评",
    "compare.title": "RelayMesh vs 主流远程控制与组网方案",
    "compare.desc":
      "一套 MIT 开源程序，同时替代昂贵的商业远控席位费、独立代理服务器与多设备组网工具。",
    "compare.colFeature": "核心能力维度",
    "compare.r1": "开源协议与透明度",
    "compare.r1Rm": "✓ MIT（商用友好）",
    "compare.proprietary": "闭源商业",
    "compare.partialOss": "部分开源 / BSL",
    "compare.r2": "0.1 秒被控端紧急切断 + 零残留帧",
    "compare.r2Rm": "✓ 原生 0.098s 黑屏清零",
    "compare.no": "✕ 不支持",
    "compare.r3": "强制轮换动态密钥（禁用静态密码）",
    "compare.r3Rm": "✓ 强制轮换 + 5 次锁定",
    "compare.staticAllowed": "允许长期固定密码",
    "compare.r4": "单端口集成远控 + 终端 + 多出口隔离代理",
    "compare.r4Rm": "✓ 单端口 TLS :33000 全集成",
    "compare.desktopOnly": "仅远程桌面",
    "compare.networkOnly": "仅虚拟组网（无远控界面）",
    "compare.r5": "客户端体积与内存占用",
    "compare.r5Rm": "✓ ~8MB 纯 Go / Wails",
    "compare.r6": "低成本自由商用自托管",
    "compare.r6Rm": "✓ 无限设备（轻量云约 ¥24/月）",
    "compare.paidPerSeat": "按席位/通道高价收费",
    "compare.rustdeskPro": "控制台/高级功能收费",
    "compare.nodeCap": "免费版设备数受限",
    "compare.r7": "AI 智能体一键部署与预算防坑技能包",
    "compare.r7Rm": "✓ 官方 6 阶段自动化技能",

    "calc.eyebrow": "月度成本与省钱计算器",
    "calc.title": "算一算你每年能省下多少远控与组网费用",
    "calc.desc":
      "拖动你的设备数量、每日远控时长与多出口代理流量，实时对比商业按席位收费、RelayMesh 托管云与 MIT 自托管成本。",
    "calc.regionLabel": "计价地区与币种",
    "calc.devicesLabel": "接入设备 / 节点数量",
    "calc.hoursLabel": "每日活跃远控时长",
    "calc.proxyLabel": "每月多出口隔离代理流量",
    "calc.estTrafficLabel": "预估每月总中继流量",
    "calc.savingsBadge": "对比传统商业方案 · 预计每年立省",
    "calc.ctaCloud": "锁定推荐托管云早鸟名额",
    "calc.ctaPricing": "查看完整价格表 ↓",

    "pricing.eyebrow": "透明双币种定价（全球 USD / 国内 CNY）",
    "pricing.title": "MIT 开源版永久免费自托管，托管云 30 秒开箱免运维",
    "pricing.desc":
      "自由切换美元与人民币计价，年付最高直省 28% —— 所有托管云均提供高速 TLS 1.3 加密中继与随时取消保障。",
    "pricing.monthly": "按月付费",
    "pricing.annual": "按年付费",
    "pricing.save28": "最高省 28%",
    "pricing.forever": "/ 永久免费",
    "pricing.perMo": "/ 月",
    "pricing.mitForever": "MIT 开源协议 · 无限设备自托管",
    "pricing.popular": "★ 最受欢迎",

    "pricing.p1Name": "Community 开源版",
    "pricing.p1Tag": "完整 MIT 源码与全端预编译包，自有服务器永久免费部署。",
    "pricing.p1f1": "桌面端、移动端与 18+ 架构后台节点全量官方包",
    "pricing.p1f2": "0.1 秒紧急切断 + 9 位设备码与强制轮换动态密钥",
    "pricing.p1f3": "单端口 TLS 1.3 中继服务端 + Docker Compose 支持",
    "pricing.p1f4": "内置官方 AI 助手一条龙自动化部署技能包",
    "pricing.p1Cta": "免费下载开源版 (MIT)",

    "pricing.p2Name": "Cloud 个人托管云",
    "pricing.p2Tag": "免买服务器、免配防火墙，30 秒扫码连回办公室与家中电脑。",
    "pricing.p2f1": "最多 5 台常驻在线被控设备",
    "pricing.p2f2": "每月 100 GB 低延迟 TLS 1.3 高速中继流量",
    "pricing.p2f3": "自动证书指纹钉扎 + 手机扫码一键接入",
    "pricing.p2f4": "零服务器运维 · 覆盖国内与海外高速中继节点",
    "pricing.ctaPlan": "抢占早鸟名额",

    "pricing.p3Name": "Pro 专业版",
    "pricing.p3Tag": "为独立开发者、全栈工程师与多地区远程工作流打造。",
    "pricing.p3f1": "最多 25 台设备 + 不限主控端电脑与手机数量",
    "pricing.p3f2": "每月 500 GB 优先低延迟多区域中继带宽",
    "pricing.p3f3": "多出口独立隔离浏览器配置同步与智能代理路由",
    "pricing.p3f4": "30 天连接安全审计日志 + 优先技术响应支持",
    "pricing.ctaPro": "立即锁定 Pro 专业版",

    "pricing.p4Name": "Team / 工作室版",
    "pricing.p4Tag": "团队设备集群管理、权限分组与大流量共享池。",
    "pricing.p4f1": "最多 100 台设备 + 10 名团队协作操作员",
    "pricing.p4f2": "每月 2 TB 团队共享高速优先中继流量池",
    "pricing.p4f3": "基于角色的设备分组权限与 CSV/JSON 审计导出",
    "pricing.p4f4": "专属区域中继锁定 + SLA 专属技术对接群",
    "pricing.ctaTeam": "预约 Team 团队版",

    "offers.founderBadge": "🔥 首发限量 250 席 · 售完即止",
    "offers.founderTitle": "创始通行证 (Founder Pass)",
    "offers.founderDesc":
      "一次买断，告别续费：终身自托管 Pro 商业增强套件 + 赠送整整 2 年 RelayMesh 托管云 Pro + GitHub 创始徽章与新功能优先投票权。",
    "offers.seatsLeft": "仅剩 184 / 250 席",
    "offers.oneTime": "一次性买断 · 永不续费",
    "offers.founderCta": "抢占创始通行证 →",

    "offers.dfyBadge": "🛠️ 30 分钟省心陪跑",
    "offers.dfyTitle": "专属私有中继 30 分钟代部署服务",
    "offers.dfyDesc":
      "由核心工程师协助你在自有云主机部署加固中继、配置 TLS 证书钉扎、接通电脑与手机，并现场陪你完成全部 7 项安全实测验收。",
    "offers.dfyCta": "预约 30 分钟代部署",

    "offers.mspBadge": "🏢 商业授权与白标 OEM",
    "offers.mspTitle": "MSP / OEM 年度商业授权",
    "offers.mspDesc":
      "支持自定义品牌图标与代码签名、私有中继集群、SSO/OIDC 集成、专属微信/Slack 工程通道与商业 SLA 保障。",
    "offers.mspCta": "咨询企业/OEM 报价",

    "faq.eyebrow": "上线前最关心的 5 个问题",
    "faq.title": "常见问题解答",
    "faq.q1": "自托管版本真的是 MIT 开源、没有任何隐藏设备数限制吗？",
    "faq.a1":
      "是的。RelayMesh v2.0.0 全部核心组件（主控桌面/移动端、节点桌面/移动端、18 架构后台服务、单端口中继服务端与 AI 运维技能包）均采用宽松的 MIT 协议开源。你可以部署在任意月租几十元的固定流量云主机上，永久无限设备使用。",
    "faq.q2": "在国内云服务器上自建 RelayMesh 中继，需要做网站 ICP 备案吗？",
    "faq.a2":
      "不需要。RelayMesh 使用单一非 Web 端口（TCP 33000）直接基于服务器公网 IP 运行 TLS 1.3 加密复用与 SHA-256 证书指纹钉扎，不占用 80/443 端口也无需域名 ICP 备案。选购阿里云/腾讯云/华为云固定流量包轻量主机即可彻底杜绝账单刺客。",
    "faq.q3": "0.1 秒「紧急切断」如何确保主控端不留任何残留画面？",
    "faq.a3":
      "当你点击红色紧急切断按钮（或拨关远控开关），节点端会立刻发出高优先级加密撤销指令，同步强杀活跃的 Yamux 隧道流、远端 Shell 子进程与音频采集，并自动轮换动态密钥；主控端收到信号后立即将画布黑屏清零并弹出安全锁死界面。",
    "faq.q4": "平时把办公电脑上的 RelayMesh 节点窗口叉掉，会不会断线？",
    "faq.a4":
      "不会。节点端的轻量图形窗口与纯 Go 后台服务彻底分离，叉掉窗口后后台照常稳稳在线、不占任务栏。Windows 安装脚本会自动以当前桌面用户会话在后台守护运行，彻底避开 Windows Session 0 远程桌面黑屏坑。",
    "faq.q5": "国内人民币与海外美元如何支付托管云或创始通行证？",
    "faq.a5":
      "国内用户支持人民币（微信 / 支付宝 / 爱发电），海外用户支持美元（国际信用卡 / Apple Pay / Creem / Paddle）。点击任意方案即可在 10 秒内登记早鸟锁定名额，首发 250 席创始通行证（¥299 / $59）锁价不涨。",

    "cta.title": "把每一台屏幕的掌控权，稳稳拿回自己手里。",
    "cta.desc":
      "立刻免费下载 MIT 开源官方预编译包、用 AI 助手几分钟自动跑通，或抢先锁定限量 250 席创始通行证。",
    "cta.download": "免费下载 RelayMesh v2.0.0",
    "cta.founder": "抢占创始通行证 (¥299 / $59)",

    "footer.tagline":
      "纯 Go 零 Electron 加密远程控制与多出口节点平台。为极速体验、隐私边界与绝对主机掌控权而生。",
    "footer.colProduct": "产品导航",
    "footer.colResources": "开发与文档",
    "footer.colCommunity": "开源社区",
    "footer.releases": "官方发行包与 SHA256",
    "footer.manual": "图文使用手册",
    "footer.aiSkill": "AI 运维一键技能包",
    "footer.security": "安全架构与威胁模型",
    "footer.discussions": "GitHub Discussions 讨论区",
    "footer.discord": "Discord 全球社区",
    "footer.wechat": "中文交流群指引",
    "footer.zeroCdn": "零第三方统计追踪 · 零外部 CDN 依赖 · 国内外秒开",

    "modal.title": "锁定你的 RelayMesh 方案",
    "modal.subtitle":
      "立即登记 v2.0 首发早鸟与创始通行证锁价名额，开闸第一时间发送你的专属支付与开通链接，绝无垃圾邮件。",
    "modal.emailLabel": "常用邮箱（接收开通通知与凭证）",
    "modal.planLabel": "意向方案",
    "modal.optFounder": "🔥 创始通行证 — ¥299 / $59（终身自托管 Pro + 2 年托管云）",
    "modal.optPersonal": "Cloud 个人托管云 — ¥19/月（¥149/年）| $5.90/月（$49/年）",
    "modal.optPro": "★ Pro 专业版 — ¥49/月（¥399/年）| $14.90/月（$139/年）",
    "modal.optTeam": "Team / 工作室版 — ¥149/月（¥1,299/年）| $39/月（$369/年）",
    "modal.optDfy": "🛠️ 30 分钟私有中继代部署服务 — ¥199 / $39",
    "modal.optMsp": "🏢 MSP / OEM 年度商业授权 — ¥3,600–¥21,600/年",
    "modal.regionLabel": "所在地区与偏好支付方式",
    "modal.regGlobal": "🌍 海外地区 — 美元 USD（信用卡 / Apple Pay / Creem / Paddle）",
    "modal.regCn": "🇨🇳 中国大陆 — 人民币 CNY（微信支付 / 支付宝 / 爱发电）",
    "modal.useCaseLabel": "主要使用场景",
    "modal.uc1": "个人远程办公 / 出门手机救急",
    "modal.uc2": "开发者 / 多服务器 / 家庭实验室运维",
    "modal.uc3": "多出口独立隔离浏览器 / 跨境多环境测试",
    "modal.uc4": "工作室 / IT 团队 / MSP 商业技术支持",
    "modal.submit": "立即锁定早鸟名额 →",
    "modal.receiptTitle": "✓ 预约已登记成功！",
    "modal.proceedCheckout": "立即前往官方结账页 →",
    "modal.confirmGithub": "前往 GitHub 讨论区确认优先席位 →",
    "modal.copyReceipt": "复制预约凭证信息",
  },
};

/* ============================================================================
   2. REAL PRODUCT UI GALLERY METADATA (Every file verified in docs/images/)
   ============================================================================ */
const GALLERY_DATA = {
  master: [
    {
      file: "01-master-simple-desktop.png",
      mobile: false,
      enTitle: "Master Console — Clean Simple View",
      enDesc: "Every online computer & server tiled cleanly with instant one-click Remote Desktop, Terminal, or Isolated Browser.",
      zhTitle: "主控端极简主视图",
      zhDesc: "所有在线电脑与云服务器平铺呈现，无复杂参数干扰，一键发起远程桌面、终端或独立隔离浏览器。",
    },
    {
      file: "02-master-device-code-auth.png",
      mobile: false,
      enTitle: "Dual-Factor Device Code + Rotating Passcode",
      enDesc: "End-to-end HMAC-SHA256 verification using a 9-digit Device Code plus an auto-rotating 8-char Dynamic Passcode.",
      zhTitle: "双因子设备码 + 动态密钥核验",
      zhDesc: "输入 9 位专属设备码与 8 位动态密钥，端到端 HMAC-SHA256 验证通过即连，用完自动作废。",
    },
    {
      file: "03-master-remote-desktop.png",
      mobile: false,
      enTitle: "HD Remote Desktop · Native IME · Clipboard · Audio",
      enDesc: "Type natively with your local CJK/English IME, sync clipboard bidirectionally, and stream live remote system audio.",
      zhTitle: "高清远程桌面 · 中文直输 · 剪贴板与声音同步",
      zhDesc: "像坐在电脑前一样自然用本机输入法打字、双向复制粘贴，连远端配乐与视频声音都能实时同步到耳机。",
    },
    {
      file: "04-master-remote-revoked.png",
      mobile: false,
      enTitle: "Instant Revoked Black-Screen Lock",
      enDesc: "The exact screen the remote viewer sees 0.1s after the Host PC clicks Emergency Kill — zero cached residual frames.",
      zhTitle: "0.1 秒安全切断后的主控端黑屏锁死界面",
      zhDesc: "被控端点击「紧急切断」后主控端瞬间看到的真实画面：画布彻底清空、会话终止、拒绝再次偷窥。",
    },
  ],
  node: [
    {
      file: "07-node-simple-desktop.png",
      mobile: false,
      enTitle: "Node Host PC — Default-Deny Control Panel",
      enDesc: "9-digit Device Code, rotating passcode policy, and granular toggles for Desktop & Shell. Close the window; daemon stays online.",
      zhTitle: "被控电脑端极简面板（默认拒绝远控）",
      zhDesc: "一屏掌控 9 位设备码、动态密钥轮换策略与远控开关；窗口直接叉掉后后台依然稳稳在线。",
    },
    {
      file: "08-node-active-emergency-kill.png",
      mobile: false,
      enTitle: "Active Session Alert Banner + 0.1s Emergency Kill",
      enDesc: "Impossible-to-miss crimson top bar whenever someone is connected, with a single-click Emergency Kill button.",
      zhTitle: "正在被控红色警示横幅 + 一键紧急切断",
      zhDesc: "只要有远程操控接入，顶部立刻亮起高醒目红色警示栏，点击右侧「紧急切断」0.1 秒立刻收回权限。",
    },
  ],
  mobile: [
    {
      file: "06-master-mobile-ios.png",
      mobile: true,
      enTitle: "iPhone / iPad Master Controller",
      enDesc: "Direct touch or precision trackpad mode with quick modifier keys — fix urgent production tasks from anywhere.",
      zhTitle: "iPhone / iPad 手机总控端",
      zhDesc: "支持屏幕直接点按与精准笔记本触控板双模式，出差坐高铁或吃火锅也能 30 秒连回电脑救场。",
    },
    {
      file: "10-node-mobile-android.png",
      mobile: true,
      enTitle: "Android Mobile Node Client",
      enDesc: "Native Go NodeCore AAR with background keep-alive, device code auth, and independent permission switches.",
      zhTitle: "Android 手机被控节点端",
      zhDesc: "原生编译 Go NodeCore 内核，支持后台保活、专属设备码鉴权与独立权限开关。",
    },
  ],
  expert: [
    {
      file: "05-master-expert-dashboard.png",
      mobile: false,
      enTitle: "Master Expert Mode — Multi-Exit Telemetry & Routing",
      enDesc: "Live throughput graphs, per-node SOCKS5/HTTP port allocations, isolated browser launcher, and fail-closed Kill Switch.",
      zhTitle: "总控端专家模式：实时流量与多出口路由面板",
      zhDesc: "一键切换专家视图，掌控实时吞吐曲线、多端口代理映射、独立隔离浏览器与防漏网全局开关。",
    },
    {
      file: "09-node-expert-service.png",
      mobile: false,
      enTitle: "Node Expert View — Decoupled System Service Control",
      enDesc: "Inspect live TLS 1.3 certificate pinning, daemon IPC health, audit logs, and Windows SCM / launchd / systemd status.",
      zhTitle: "节点端专家视图：后台守护进程与审计排查",
      zhDesc: "查看 TLS 1.3 证书指纹钉扎状态、前后台 IPC 健康度、实时审计日志与系统服务自启状态。",
    },
  ],
};

/* ============================================================================
   3. GLOBAL STATE
   ============================================================================ */
function detectInitialLang() {
  try {
    const saved = localStorage.getItem("relaymesh_lang");
    if (saved === "en" || saved === "zh") return saved;
  } catch {
    // ignore storage errors in private contexts
  }
  const navLang = (navigator.language || "en").toLowerCase();
  return navLang.startsWith("zh") ? "zh" : "en";
}

function detectOS() {
  const ua = (navigator.userAgent || "").toLowerCase();
  const platform = ((navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || "").toLowerCase();

  if (/iphone|ipad|ipod/.test(ua) || (platform === "macintel" && navigator.maxTouchPoints > 1)) {
    return "ios";
  }
  if (/android/.test(ua)) return "android";
  if (/win/.test(platform) || /windows/.test(ua)) return "windows";
  if (/mac/.test(platform) || /macintosh/.test(ua)) return "macos";
  if (/linux|x11/.test(platform) || /linux/.test(ua)) return "linux";
  return "windows";
}

const initialLang = detectInitialLang();
const state = {
  lang: initialLang,
  currency: initialLang === "zh" ? "cny" : "usd",
  currencyUserOverridden: false,
  billing: "annual",
  galleryTab: "master",
  os: detectOS(),
  calc: {
    devices: 12,
    hours: 3,
    proxyGb: 40,
    recommendedPlan: "pro",
  },
  sandbox: {
    killed: false,
    passcode: "X9K4-M2P7",
    cursorIdx: 0,
    cmdIdx: 0,
    timers: [],
  },
  lastReceiptText: "",
};

function t(key) {
  return I18N[state.lang]?.[key] ?? I18N.en[key] ?? key;
}

/* ============================================================================
   4. TOAST & ASSET FALLBACK HELPERS
   ============================================================================ */
let toastTimer = null;
function showToast(msg) {
  const el = document.getElementById("toast");
  if (!el) return;
  el.textContent = msg;
  el.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove("show"), 2600);
}

/**
 * In GitHub Pages / Cloudflare Pages production builds, `_site/assets/*` exists
 * and loads immediately. For convenient local preview straight from the repo
 * (`site/index.html`), seamlessly fall back once to `../docs/images/*`.
 */
function attachAssetFallback(imgEl) {
  if (!imgEl || imgEl.dataset.fallbackBound) return;
  imgEl.dataset.fallbackBound = "1";
  imgEl.addEventListener("error", () => {
    if (imgEl.dataset.fallbackTried) return;
    const assetName = imgEl.dataset.asset;
    if (!assetName) return;
    imgEl.dataset.fallbackTried = "1";
    imgEl.src = `../docs/images/${assetName}`;
  });
}

/* ============================================================================
   5. WIRE REPO, VIDEO & OS AUTO-DETECT SMART DOWNLOAD LINKS
   ============================================================================ */
function wireStaticLinks() {
  const navGh = document.getElementById("navGithubLink");
  if (navGh) navGh.href = URLS.repo;

  const allRel = document.getElementById("allReleasesLink");
  if (allRel) allRel.href = URLS.releases;

  const aiLink = document.getElementById("aiSkillHeroLink");
  if (aiLink) aiLink.href = URLS.aiSkillDoc;

  const commBtn = document.getElementById("communityDownloadBtn");
  if (commBtn) commBtn.href = URLS.releases;

  document.querySelectorAll("[data-repo-link]").forEach((a) => {
    const key = a.getAttribute("data-repo-link");
    if (URLS[key]) a.href = URLS[key];
  });

  document.querySelectorAll("[data-video-key]").forEach((a) => {
    const key = a.getAttribute("data-video-key");
    if (URLS.videos[key]) a.href = URLS.videos[key];
  });

  const osMap = {
    windows: URLS.assets.windows.master,
    macos: URLS.assets.macos.master,
    linux: URLS.assets.linux.master,
    android: URLS.assets.android.master,
    ios: URLS.assets.ios.master,
    node: URLS.nodeReleasePage,
    relay: URLS.assets.relay.linuxAmd64,
  };
  document.querySelectorAll("[data-os-link]").forEach((a) => {
    const key = a.getAttribute("data-os-link");
    if (osMap[key]) a.href = osMap[key];
  });

  document.querySelectorAll("img[data-asset]").forEach(attachAssetFallback);
}

function updateSmartDownloadButton() {
  const os = state.os;
  const asset = URLS.assets[os] || URLS.assets.windows;
  const v = SITE_CONFIG.releaseVersion;

  const labels = {
    en: {
      windows: `Download for Windows (v${v})`,
      macos: `Download for macOS Universal (v${v})`,
      linux: `Download for Linux (v${v})`,
      android: `Download Android APK (v${v})`,
      ios: `Download iOS IPA (v${v})`,
    },
    zh: {
      windows: `下载 Windows 版 (v${v})`,
      macos: `下载 macOS 通用版 (v${v})`,
      linux: `下载 Linux 版 (v${v})`,
      android: `下载 Android APK (v${v})`,
      ios: `下载 iOS IPA (v${v})`,
    },
  };

  const btn = document.getElementById("smartDownloadBtn");
  const lbl = document.getElementById("smartDownloadLabel");
  const badge = document.getElementById("smartAssetBadge");
  const bottomBtn = document.getElementById("bottomDownloadBtn");

  if (btn) btn.href = asset.master;
  if (lbl) lbl.textContent = labels[state.lang][os] || labels.en.windows;
  if (badge) badge.textContent = asset.filename;
  if (bottomBtn) bottomBtn.href = asset.master;
}

/* ============================================================================
   6. LIVE INTERACTIVE 0.1s EMERGENCY KILL SWITCH SANDBOX
   ============================================================================ */
const CURSOR_WAYPOINTS = [
  { x: 0, y: 0 },
  { x: 118, y: 24 },
  { x: 64, y: 82 },
  { x: 165, y: 122 },
  { x: 42, y: 146 },
];

const SIM_COMMANDS = [
  "docker compose up -d --build",
  "relaymesh-node status --pin-verify",
  "git push origin release/v2.0.0",
  "systemctl status relaymesh-relay",
];

function randomPasscode() {
  const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  let out = "";
  for (let i = 0; i < 8; i++) {
    if (i === 4) out += "-";
    out += chars[Math.floor(Math.random() * chars.length)];
  }
  return out;
}

function nowTimeStr() {
  const d = new Date();
  return d.toTimeString().slice(0, 8);
}

function startSandboxLoop() {
  stopSandboxLoop();
  const cursorEl = document.getElementById("simCursor");
  const typedEl = document.getElementById("simTerminalTyped");
  const fpsEl = document.getElementById("sandboxFps");

  const moveTimer = setInterval(() => {
    if (state.sandbox.killed) return;
    state.sandbox.cursorIdx = (state.sandbox.cursorIdx + 1) % CURSOR_WAYPOINTS.length;
    const pt = CURSOR_WAYPOINTS[state.sandbox.cursorIdx];
    if (cursorEl) cursorEl.style.transform = `translate(${pt.x}px, ${pt.y}px)`;
    if (fpsEl) {
      const ms = 16 + Math.floor(Math.random() * 6);
      fpsEl.textContent = `60 FPS · ${ms}ms`;
    }
  }, 1350);

  const cmdTimer = setInterval(() => {
    if (state.sandbox.killed) return;
    state.sandbox.cmdIdx = (state.sandbox.cmdIdx + 1) % SIM_COMMANDS.length;
    if (typedEl) typedEl.textContent = SIM_COMMANDS[state.sandbox.cmdIdx];
  }, 3400);

  state.sandbox.timers.push(moveTimer, cmdTimer);
}

function stopSandboxLoop() {
  state.sandbox.timers.forEach((id) => clearInterval(id));
  state.sandbox.timers = [];
}

function renderSandboxCopy() {
  const killed = state.sandbox.killed;
  const badge = document.getElementById("sandboxBadgeText");
  const masterStatus = document.getElementById("masterPaneStatus");
  const bannerTitle = document.getElementById("hostBannerTitle");
  const bannerSub = document.getElementById("hostBannerSub");
  const killBtnText = document.getElementById("emergencyKillBtnText");
  const passHint = document.getElementById("simPasscodeHint");

  if (badge) badge.textContent = killed ? t("demo.badgeKilled") : t("demo.badgeLive");
  if (masterStatus) masterStatus.textContent = killed ? t("demo.masterRevoked") : t("demo.masterConnected");
  if (bannerTitle) bannerTitle.textContent = killed ? t("demo.hostBannerKilled") : t("demo.hostBannerActive");
  if (bannerSub) bannerSub.textContent = killed ? t("demo.hostBannerSubKilled") : t("demo.hostBannerSubActive");
  if (killBtnText) killBtnText.textContent = killed ? t("demo.replayBtn") : t("demo.killBtn");
  if (passHint) passHint.textContent = killed ? t("demo.passcodeRotated") : t("demo.passcodeHint");
}

function triggerEmergencyKill() {
  if (state.sandbox.killed) return;
  state.sandbox.killed = true;
  stopSandboxLoop();

  const shell = document.getElementById("killSandbox");
  const sw = document.getElementById("killStopwatch");
  const chip = document.getElementById("revokedTimeChip");
  const killBtn = document.getElementById("emergencyKillBtn");
  const passEl = document.getElementById("simPasscode");
  const passBox = document.getElementById("passcodeBox");
  const deskSw = document.getElementById("simDesktopSwitch");
  const shellSw = document.getElementById("simShellSwitch");
  const auditEl = document.getElementById("hostAuditLog");
  const fpsEl = document.getElementById("sandboxFps");

  if (shell) {
    shell.classList.add("kill-flash");
    setTimeout(() => shell.classList.remove("kill-flash"), 240);
  }

  // Live 98ms millisecond stopwatch racing smoothly to exact 0.098s
  const targetMs = 98;
  const startedAt = performance.now();
  function tickStopwatch(now) {
    const elapsed = Math.min(targetMs, Math.round(now - startedAt));
    const formatted = (elapsed / 1000).toFixed(3) + "s";
    if (sw) sw.textContent = formatted;
    if (chip) chip.textContent = formatted;
    if (elapsed < targetMs) {
      requestAnimationFrame(tickStopwatch);
    } else {
      if (sw) sw.textContent = "0.098s";
      if (chip) chip.textContent = "0.098s";
    }
  }
  requestAnimationFrame(tickStopwatch);

  // Instant pitch-black wipe + credential rotation
  if (shell) {
    shell.classList.add("is-killed");
    shell.dataset.state = "killed";
  }
  if (killBtn) killBtn.classList.add("replay-mode");
  if (deskSw) deskSw.setAttribute("aria-checked", "false");
  if (shellSw) shellSw.setAttribute("aria-checked", "false");
  if (fpsEl) fpsEl.textContent = "0 FPS · SEVERED";

  state.sandbox.passcode = randomPasscode();
  if (passEl) passEl.textContent = state.sandbox.passcode;
  if (passBox) passBox.classList.add("rotated");

  if (auditEl) {
    auditEl.textContent = `[${nowTimeStr()}] REVOKED in 0.098s · streams_killed=3 · residual_frames=0 · passcode=${state.sandbox.passcode}`;
  }

  renderSandboxCopy();
}

function replayKillDemo() {
  state.sandbox.killed = false;
  const shell = document.getElementById("killSandbox");
  const sw = document.getElementById("killStopwatch");
  const killBtn = document.getElementById("emergencyKillBtn");
  const passBox = document.getElementById("passcodeBox");
  const deskSw = document.getElementById("simDesktopSwitch");
  const shellSw = document.getElementById("simShellSwitch");
  const auditEl = document.getElementById("hostAuditLog");
  const fpsEl = document.getElementById("sandboxFps");

  if (shell) {
    shell.classList.remove("is-killed", "kill-flash");
    shell.dataset.state = "live";
  }
  if (killBtn) killBtn.classList.remove("replay-mode");
  if (passBox) passBox.classList.remove("rotated");
  if (deskSw) deskSw.setAttribute("aria-checked", "true");
  if (shellSw) shellSw.setAttribute("aria-checked", "true");
  if (sw) sw.textContent = "0.000s";
  if (fpsEl) fpsEl.textContent = "60 FPS · 18ms";
  if (auditEl) {
    auditEl.textContent = `[${nowTimeStr()}] session_reestablished · hmac_sha256=ok · stream=yamux#15`;
  }

  renderSandboxCopy();
  startSandboxLoop();
}

/* ============================================================================
   7. REAL UI GALLERY & LIGHTBOX
   ============================================================================ */
function renderGallery() {
  const grid = document.getElementById("showcaseGrid");
  if (!grid) return;
  const items = GALLERY_DATA[state.galleryTab] || GALLERY_DATA.master;
  const isZh = state.lang === "zh";

  grid.innerHTML = items
    .map((item) => {
      const title = isZh ? item.zhTitle : item.enTitle;
      const desc = isZh ? item.zhDesc : item.enDesc;
      const frameClass = item.mobile ? "shot-frame mobile-frame" : "shot-frame";
      const assetRel = isZh ? item.file : `en/${item.file}`;
      return `
        <article class="glass-card shot-card" tabindex="0" role="button" data-zoom-file="${assetRel}" data-zoom-caption="${title} — ${desc}">
          <div class="${frameClass}">
            <img src="./assets/${assetRel}" data-asset="${assetRel}" alt="${title}" loading="lazy" />
            <span class="shot-zoom-badge">${t("showcase.zoom")}</span>
          </div>
          <div class="shot-meta">
            <h4>${title}</h4>
            <p>${desc}</p>
          </div>
        </article>
      `;
    })
    .join("");

  grid.querySelectorAll("img[data-asset]").forEach(attachAssetFallback);
  grid.querySelectorAll(".shot-card").forEach((card) => {
    const open = () => openLightbox(card.dataset.zoomFile, card.dataset.zoomCaption);
    card.addEventListener("click", open);
    card.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        open();
      }
    });
  });

  document.querySelectorAll("[data-gallery-tab]").forEach((btn) => {
    const active = btn.getAttribute("data-gallery-tab") === state.galleryTab;
    btn.classList.toggle("active", active);
    btn.setAttribute("aria-selected", active ? "true" : "false");
  });
}

function openLightbox(assetFile, caption) {
  const modal = document.getElementById("lightboxModal");
  const img = document.getElementById("lightboxImg");
  const cap = document.getElementById("lightboxCaption");
  if (!modal || !img) return;
  delete img.dataset.fallbackTried;
  img.dataset.asset = assetFile;
  img.src = `./assets/${assetFile}`;
  img.alt = caption || "";
  attachAssetFallback(img);
  if (cap) cap.textContent = caption || "";
  modal.classList.add("open");
  modal.setAttribute("aria-hidden", "false");
}

function closeLightbox() {
  const modal = document.getElementById("lightboxModal");
  if (!modal) return;
  modal.classList.remove("open");
  modal.setAttribute("aria-hidden", "true");
}

/* ============================================================================
   8. INTERACTIVE MONTHLY COST & BANDWIDTH CALCULATOR
   ============================================================================ */
function formatMoney(amount, currency) {
  const sym = currency === "cny" ? "¥" : "$";
  if (amount === 0) return `${sym}0`;
  if (amount >= 100) return `${sym}${Math.round(amount).toLocaleString()}`;
  return `${sym}${amount.toFixed(amount % 1 === 0 ? 0 : 2)}`;
}

function updateSliderFill(inputEl) {
  if (!inputEl) return;
  const min = Number(inputEl.min);
  const max = Number(inputEl.max);
  const val = Number(inputEl.value);
  const pct = ((val - min) / (max - min)) * 100;
  inputEl.style.setProperty("--pct", `${pct}%`);
}

function renderCalculator() {
  const { devices, hours, proxyGb } = state.calc;
  const isCny = state.currency === "cny";
  const isZh = state.lang === "zh";

  // Realistic relay bandwidth estimation (adaptive H.264/WebP ~0.45 GB/hr + idle + proxy)
  const remoteGb = hours * 30 * 0.45 + devices * 0.15;
  const totalGb = Math.round(remoteGb + proxyGb);

  // Legacy commercial stack monthly cost (TeamViewer/AnyDesk + ZeroTier/proxy OR ToDesk/向日葵)
  let legacyMonthly;
  if (isCny) {
    if (devices <= 5) legacyMonthly = 68 + (proxyGb > 0 ? 35 : 0);
    else if (devices <= 25) legacyMonthly = 110 + devices * 14 + (proxyGb > 0 ? 48 : 0);
    else if (devices <= 100) legacyMonthly = 220 + devices * 12 + (proxyGb > 0 ? 80 : 0);
    else legacyMonthly = 480 + devices * 10 + (proxyGb > 0 ? 120 : 0);
  } else {
    if (devices <= 5) legacyMonthly = 29 + (proxyGb > 0 ? 12 : 0);
    else if (devices <= 25) legacyMonthly = 65 + devices * 4.1 + (proxyGb > 0 ? 18 : 0);
    else if (devices <= 100) legacyMonthly = 120 + devices * 3.6 + (proxyGb > 0 ? 30 : 0);
    else legacyMonthly = 240 + devices * 3.2 + (proxyGb > 0 ? 50 : 0);
  }

  // RelayMesh Managed Cloud optimal tier (annualized monthly equivalent)
  const plans = SITE_CONFIG.pricing.plans;
  let recPlan = "pro";
  let cloudMonthly;
  let cloudTierLabel;

  if (devices <= 5 && totalGb <= 120) {
    recPlan = "cloud_personal";
    cloudMonthly = (isCny ? plans.cloud_personal.cny.annualTotal : plans.cloud_personal.usd.annualTotal) / 12;
    cloudTierLabel = isZh ? "Cloud 个人版" : "Cloud Personal";
  } else if (devices <= 25 && totalGb <= 550) {
    recPlan = "pro";
    cloudMonthly = (isCny ? plans.pro.cny.annualTotal : plans.pro.usd.annualTotal) / 12;
    cloudTierLabel = isZh ? "Pro 专业版" : "Pro";
  } else if (devices <= 100 && totalGb <= 2200) {
    recPlan = "team";
    cloudMonthly = (isCny ? plans.team.cny.annualTotal : plans.team.usd.annualTotal) / 12;
    cloudTierLabel = isZh ? "Team 工作室版" : "Team / Studio";
  } else {
    recPlan = "team";
    const packs = Math.max(Math.ceil(devices / 100), Math.ceil(totalGb / 2000));
    cloudMonthly = ((isCny ? plans.team.cny.annualTotal : plans.team.usd.annualTotal) / 12) * packs;
    cloudTierLabel = isZh ? `Team 扩展 (${packs}x)` : `Team Scale (${packs}x)`;
  }
  state.calc.recommendedPlan = recPlan;

  // RelayMesh Self-Host (MIT $0 software + fixed-traffic VPS)
  let selfMonthly;
  if (isCny) {
    selfMonthly = totalGb <= 500 ? 24 : totalGb <= 1500 ? 45 : 89;
  } else {
    selfMonthly = totalGb <= 1000 ? 4 : totalGb <= 2500 ? 8 : 14;
  }

  const annualCloudSavings = Math.max(0, (legacyMonthly - cloudMonthly) * 12);
  const annualSelfSavings = Math.max(0, (legacyMonthly - selfMonthly) * 12);
  const pctCloud = Math.max(0, Math.round(((legacyMonthly - cloudMonthly) / legacyMonthly) * 100));
  const pctSelf = Math.max(0, Math.round(((legacyMonthly - selfMonthly) / legacyMonthly) * 100));

  const devEl = document.getElementById("calcDevicesVal");
  const hrsEl = document.getElementById("calcHoursVal");
  const prxEl = document.getElementById("calcProxyVal");
  const trfEl = document.getElementById("calcEstTraffic");
  if (devEl) devEl.textContent = isZh ? `${devices} 台` : `${devices}`;
  if (hrsEl) hrsEl.textContent = isZh ? `${hours.toFixed(1)} 小时/天` : `${hours.toFixed(1)} h/day`;
  if (prxEl) prxEl.textContent = `${proxyGb} GB`;
  if (trfEl) trfEl.textContent = isZh ? `${totalGb.toLocaleString()} GB / 月` : `${totalGb.toLocaleString()} GB / mo`;

  const savAmt = document.getElementById("calcAnnualSavings");
  const savSub = document.getElementById("calcSavingsSub");
  const moSuffix = isZh ? "/月" : "/mo";
  const yrSuffix = isZh ? " / 年" : " / yr";

  if (savAmt) savAmt.textContent = `${formatMoney(annualSelfSavings, state.currency)}${yrSuffix}`;
  if (savSub) {
    savSub.textContent = isZh
      ? `选择 RelayMesh 托管云可省 ${pctCloud}%（约 ${formatMoney(annualCloudSavings, state.currency)}/年）；MIT 自托管固定流量云主机可省 ${pctSelf}%！`
      : `Save ${pctCloud}% (${formatMoney(annualCloudSavings, state.currency)}/yr) on RelayMesh Managed Cloud — or ${pctSelf}% self-hosted on a fixed-traffic VPS.`;
  }

  const legName = document.getElementById("calcLegacyName");
  const legNote = document.getElementById("calcLegacyNote");
  const legCost = document.getElementById("calcLegacyCost");
  const cldName = document.getElementById("calcCloudName");
  const cldNote = document.getElementById("calcCloudNote");
  const cldCost = document.getElementById("calcCloudCost");
  const slfName = document.getElementById("calcSelfName");
  const slfNote = document.getElementById("calcSelfNote");
  const slfCost = document.getElementById("calcSelfCost");

  if (legName) legName.textContent = isCny
    ? (isZh ? "ToDesk / 向日葵商业版 + 独立代理" : "ToDesk / Sunlogin Business + Proxy")
    : (isZh ? "TeamViewer / AnyDesk + ZeroTier" : "TeamViewer / AnyDesk + ZeroTier");
  if (legNote) legNote.textContent = isZh ? "按席位/通道订阅 + 额外网络代理费" : "Per-seat license + concurrent channels + proxy";
  if (legCost) legCost.textContent = `${formatMoney(legacyMonthly, state.currency)}${moSuffix}`;

  if (cldName) cldName.textContent = isZh ? `RelayMesh 托管云（${cloudTierLabel}）` : `RelayMesh Managed Cloud (${cloudTierLabel})`;
  if (cldNote) cldNote.textContent = isZh ? "免运维 TLS 1.3 高速中继 · 按年付折算" : "Zero-ops managed TLS 1.3 relays · annual billing";
  if (cldCost) cldCost.textContent = `${formatMoney(cloudMonthly, state.currency)}${moSuffix}`;

  if (slfName) slfName.textContent = isZh ? "RelayMesh MIT 自托管 + 固定流量云主机" : "RelayMesh Self-Host (MIT + Fixed VPS)";
  if (slfNote) slfNote.textContent = isCny
    ? (isZh ? "¥0 MIT 开源软件 + 国内免备案固定流量包轻量云" : "¥0 MIT software + fixed-traffic CN cloud VPS")
    : (isZh ? "$0 MIT 开源软件 + 固定月流量 $4 起海外 VPS" : "$0 MIT software + fixed-traffic VPS (from $4/mo)");
  if (slfCost) slfCost.textContent = `${formatMoney(selfMonthly, state.currency)}${moSuffix}`;

  const maxCost = Math.max(legacyMonthly, cloudMonthly, selfMonthly, 1);
  const barLeg = document.getElementById("barLegacy");
  const barCld = document.getElementById("barCloud");
  const barSlf = document.getElementById("barSelf");
  if (barLeg) barLeg.style.width = `${Math.max(8, (legacyMonthly / maxCost) * 100)}%`;
  if (barCld) barCld.style.width = `${Math.max(6, (cloudMonthly / maxCost) * 100)}%`;
  if (barSlf) barSlf.style.width = `${Math.max(4, (selfMonthly / maxCost) * 100)}%`;

  const recBtn = document.getElementById("calcRecommendBtn");
  if (recBtn) recBtn.setAttribute("data-open-waitlist", recPlan);

  updateSliderFill(document.getElementById("calcDevices"));
  updateSliderFill(document.getElementById("calcHours"));
  updateSliderFill(document.getElementById("calcProxy"));
}

/* ============================================================================
   9. DUAL-CURRENCY PRICING RENDERER
   ============================================================================ */
function renderPricing() {
  const isCny = state.currency === "cny";
  const isAnnual = state.billing === "annual";
  const isZh = state.lang === "zh";
  const curKey = isCny ? "cny" : "usd";
  const sym = isCny ? "¥" : "$";

  // Sync all currency & billing toggle pills
  document.querySelectorAll("[data-currency-btn]").forEach((btn) => {
    btn.classList.toggle("active", btn.getAttribute("data-currency-btn") === state.currency);
  });
  document.querySelectorAll("[data-billing-btn]").forEach((btn) => {
    btn.classList.toggle("active", btn.getAttribute("data-billing-btn") === state.billing);
  });

  const { plans, specialOffers } = SITE_CONFIG.pricing;

  // Community OSS
  const commPriceEl = document.querySelector('[data-price-plan="community"]');
  if (commPriceEl) commPriceEl.textContent = `${sym}0`;

  // Paid Cloud Tiers
  ["cloud_personal", "pro", "team"].forEach((planId) => {
    const p = plans[planId][curKey];
    const priceEl = document.querySelector(`[data-price-plan="${planId}"]`);
    const billedEl = document.querySelector(`[data-billed-plan="${planId}"]`);

    if (isAnnual) {
      const perMonth = p.annualTotal / 12;
      const pctSave = Math.round(((p.monthly * 12 - p.annualTotal) / (p.monthly * 12)) * 100);
      const formattedMo = isCny
        ? `${sym}${perMonth.toFixed(1)}`
        : `${sym}${perMonth.toFixed(2)}`;
      if (priceEl) priceEl.textContent = formattedMo;
      if (billedEl) {
        billedEl.textContent = isZh
          ? `按年付 ${sym}${p.annualTotal.toLocaleString()}/年（立省 ${pctSave}%）`
          : `${sym}${p.annualTotal.toLocaleString()} billed annually (save ${pctSave}%)`;
      }
    } else {
      const formattedMo = !isCny && p.monthly % 1 !== 0
        ? `${sym}${p.monthly.toFixed(2)}`
        : `${sym}${p.monthly}`;
      if (priceEl) priceEl.textContent = formattedMo;
      if (billedEl) {
        billedEl.textContent = isZh
          ? `按月灵活订阅 · 年付仅 ${sym}${p.annualTotal.toLocaleString()}/年`
          : `Flexible monthly · or ${sym}${p.annualTotal.toLocaleString()}/yr annually`;
      }
    }
  });

  // Special Launch Strip Offers
  Object.keys(specialOffers).forEach((offerId) => {
    const el = document.querySelector(`[data-offer-price="${offerId}"]`);
    if (el) el.textContent = specialOffers[offerId][curKey];
  });
}

/* ============================================================================
   10. WAITLIST / EARLY-BIRD PRE-ORDER MODAL
   ============================================================================ */
function openWaitlistModal(planId = "pro") {
  const modal = document.getElementById("waitlistModal");
  const form = document.getElementById("waitlistForm");
  const receipt = document.getElementById("waitlistReceipt");
  const planSel = document.getElementById("wlPlan");
  const regionSel = document.getElementById("wlRegion");

  if (!modal) return;
  if (form) form.hidden = false;
  if (receipt) receipt.hidden = true;
  if (planSel && planId) planSel.value = planId;
  if (regionSel) regionSel.value = state.currency === "cny" ? "cn" : "global";

  modal.classList.add("open");
  modal.setAttribute("aria-hidden", "false");
  setTimeout(() => document.getElementById("wlEmail")?.focus(), 80);
}

function closeWaitlistModal() {
  const modal = document.getElementById("waitlistModal");
  if (!modal) return;
  modal.classList.remove("open");
  modal.setAttribute("aria-hidden", "true");
}

function generateReceiptCode() {
  const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  let suffix = "";
  for (let i = 0; i < 5; i++) suffix += chars[Math.floor(Math.random() * chars.length)];
  return `RM-2026-${suffix}`;
}

async function handleWaitlistSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const submitBtn = document.getElementById("wlSubmitBtn");
  const receiptEl = document.getElementById("waitlistReceipt");
  const receiptCodeEl = document.getElementById("receiptCode");
  const receiptSummaryEl = document.getElementById("receiptSummary");
  const checkoutBtn = document.getElementById("receiptCheckoutBtn");
  const discussionBtn = document.getElementById("receiptDiscussionBtn");

  const email = (form.email.value || "").trim();
  const plan = form.plan.value;
  const region = form.region.value;
  const useCase = form.useCase.value;
  const planLabel = form.plan.options[form.plan.selectedIndex]?.text || plan;
  const code = generateReceiptCode();

  if (submitBtn) submitBtn.disabled = true;

  const payload = {
    code,
    email,
    plan,
    billing: state.billing,
    region,
    useCase,
    lang: state.lang,
    timestamp: new Date().toISOString(),
  };

  // Persist locally so visitor never loses their reservation code
  try {
    const existing = JSON.parse(localStorage.getItem("relaymesh_waitlist") || "[]");
    existing.push(payload);
    localStorage.setItem("relaymesh_waitlist", JSON.stringify(existing.slice(-10)));
  } catch {
    // ignore private browsing quota errors
  }

  // Optional live webhook POST (Formspree / Tally / Cloudflare Worker)
  let remoteSubmitted = false;
  if (SITE_CONFIG.waitlistFormEndpoint && SITE_CONFIG.waitlistFormEndpoint.trim()) {
    try {
      const res = await fetch(SITE_CONFIG.waitlistFormEndpoint.trim(), {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify(payload),
      });
      remoteSubmitted = res.ok;
    } catch {
      remoteSubmitted = false;
    }
  }

  if (submitBtn) submitBtn.disabled = false;
  form.hidden = true;
  if (receiptEl) receiptEl.hidden = false;
  if (receiptCodeEl) receiptCodeEl.textContent = code;

  const isZh = state.lang === "zh";
  const summaryMsg = isZh
    ? `方案：${planLabel}（${region === "cn" ? "国内 CNY" : "全球 USD"}）· 邮箱：${email}。${
        remoteSubmitted
          ? "信息已成功同步至官方早鸟通道！"
          : "凭证已保存在本机，点击下方按钮可一键在 GitHub 讨论区确认优先席位或复制凭证。"
      }`
    : `Plan: ${planLabel} (${region === "cn" ? "CNY" : "USD"}) · Email: ${email}. ${
        remoteSubmitted
          ? "Submitted directly to our early-bird queue!"
          : "Saved locally — use the button below to confirm your priority slot on GitHub Discussions or copy your reservation receipt."
      }`;

  if (receiptSummaryEl) receiptSummaryEl.textContent = summaryMsg;
  state.lastReceiptText = `RelayMesh v${SITE_CONFIG.releaseVersion} Reservation | Code: ${code} | Plan: ${plan} | Region: ${region} | Use Case: ${useCase} | Email: ${email}`;

  // If live checkout URL is configured in config.js, show direct checkout button
  const checkoutUrl = resolveCheckoutUrl(plan, region);
  if (checkoutBtn) {
    if (checkoutUrl) {
      checkoutBtn.href = checkoutUrl;
      checkoutBtn.hidden = false;
    } else {
      checkoutBtn.hidden = true;
    }
  }

  if (discussionBtn) {
    const title = encodeURIComponent(`[Early-Bird] ${plan} Reservation (${code})`);
    const body = encodeURIComponent(
      `Hi RelayMesh team!\n\nI'd like to confirm my early-bird reservation:\n- Reservation Code: ${code}\n- Plan: ${planLabel}\n- Region: ${region === "cn" ? "Mainland China (CNY)" : "Global (USD)"}\n- Use Case: ${useCase}\n`
    );
    discussionBtn.href = `${URLS.discussions}/new?category=general&title=${title}&body=${body}`;
  }
}

/* ============================================================================
   11. LANGUAGE ENGINE
   ============================================================================ */
function applyLanguage(lang) {
  state.lang = lang === "zh" ? "zh" : "en";
  document.documentElement.lang = state.lang === "zh" ? "zh-CN" : "en";
  document.title = t("meta.title");

  const metaDesc = document.querySelector('meta[name="description"]');
  if (metaDesc) metaDesc.setAttribute("content", t("meta.desc"));

  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (key) el.textContent = t(key);
  });

  document.querySelectorAll("[data-lang-btn]").forEach((btn) => {
    btn.classList.toggle("active", btn.getAttribute("data-lang-btn") === state.lang);
  });

  if (!state.currencyUserOverridden) {
    state.currency = state.lang === "zh" ? "cny" : "usd";
  }

  updateSmartDownloadButton();
  renderSandboxCopy();
  renderGallery();
  renderCalculator();
  renderPricing();

  try {
    localStorage.setItem("relaymesh_lang", state.lang);
  } catch {
    // ignore
  }
}

/* ============================================================================
   12. EVENT BINDINGS & INITIALIZATION
   ============================================================================ */
function init() {
  wireStaticLinks();

  // Language switcher
  document.querySelectorAll("[data-lang-btn]").forEach((btn) => {
    btn.addEventListener("click", () => applyLanguage(btn.getAttribute("data-lang-btn")));
  });

  // Mobile nav drawer
  const menuBtn = document.getElementById("mobileMenuBtn");
  const drawer = document.getElementById("mobileDrawer");
  if (menuBtn && drawer) {
    menuBtn.addEventListener("click", () => {
      const open = drawer.classList.toggle("open");
      menuBtn.setAttribute("aria-expanded", String(open));
      drawer.setAttribute("aria-hidden", String(!open));
    });
    drawer.querySelectorAll("a, button").forEach((el) => {
      el.addEventListener("click", () => {
        drawer.classList.remove("open");
        menuBtn.setAttribute("aria-expanded", "false");
        drawer.setAttribute("aria-hidden", "true");
      });
    });
  }

  // OS Download dropdown menu
  const osToggle = document.getElementById("osMenuToggle");
  const osMenu = document.getElementById("osMenu");
  if (osToggle && osMenu) {
    osToggle.addEventListener("click", (e) => {
      e.stopPropagation();
      const open = osMenu.classList.toggle("open");
      osToggle.setAttribute("aria-expanded", String(open));
    });
    document.addEventListener("click", (e) => {
      if (!osMenu.contains(e.target) && e.target !== osToggle) {
        osMenu.classList.remove("open");
        osToggle.setAttribute("aria-expanded", "false");
      }
    });
  }

  // 0.1s Emergency Kill Switch sandbox controls
  const killBtn = document.getElementById("emergencyKillBtn");
  const masterReplay = document.getElementById("masterReplayBtn");
  const deskSwitch = document.getElementById("simDesktopSwitch");
  const shellSwitch = document.getElementById("simShellSwitch");

  if (killBtn) {
    killBtn.addEventListener("click", () => {
      if (state.sandbox.killed) replayKillDemo();
      else triggerEmergencyKill();
    });
  }
  if (masterReplay) {
    masterReplay.addEventListener("click", replayKillDemo);
  }
  if (deskSwitch) {
    deskSwitch.addEventListener("click", () => {
      const checked = deskSwitch.getAttribute("aria-checked") === "true";
      if (checked) triggerEmergencyKill();
      else replayKillDemo();
    });
  }
  if (shellSwitch) {
    shellSwitch.addEventListener("click", () => {
      const checked = shellSwitch.getAttribute("aria-checked") === "true";
      shellSwitch.setAttribute("aria-checked", String(!checked));
      if (checked && !state.sandbox.killed) {
        showToast(
          state.lang === "zh"
            ? "远端 Shell 授权已关闭 — PTY 子进程已终止"
            : "Remote Shell revoked — PTY process terminated"
        );
      }
    });
  }

  // Copy buttons
  document.querySelectorAll("[data-copy-target]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const target = document.getElementById(btn.getAttribute("data-copy-target"));
      if (!target) return;
      try {
        await navigator.clipboard.writeText(target.textContent.trim());
        showToast(t("common.copied"));
      } catch {
        showToast(target.textContent.trim());
      }
    });
  });

  // Gallery tabs
  document.querySelectorAll("[data-gallery-tab]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.galleryTab = btn.getAttribute("data-gallery-tab");
      renderGallery();
    });
  });

  // Calculator sliders
  const devSlider = document.getElementById("calcDevices");
  const hrsSlider = document.getElementById("calcHours");
  const prxSlider = document.getElementById("calcProxy");

  if (devSlider) {
    devSlider.addEventListener("input", () => {
      state.calc.devices = Number(devSlider.value);
      renderCalculator();
    });
  }
  if (hrsSlider) {
    hrsSlider.addEventListener("input", () => {
      state.calc.hours = Number(hrsSlider.value);
      renderCalculator();
    });
  }
  if (prxSlider) {
    prxSlider.addEventListener("input", () => {
      state.calc.proxyGb = Number(prxSlider.value);
      renderCalculator();
    });
  }

  // Currency toggles (synced across Calculator & Pricing)
  document.querySelectorAll("[data-currency-btn]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.currency = btn.getAttribute("data-currency-btn");
      state.currencyUserOverridden = true;
      renderCalculator();
      renderPricing();
    });
  });

  // Billing toggles (Monthly / Annual)
  document.querySelectorAll("[data-billing-btn]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.billing = btn.getAttribute("data-billing-btn");
      renderPricing();
    });
  });

  // Waitlist / Pre-order triggers
  document.querySelectorAll("[data-open-waitlist]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const planId = btn.getAttribute("data-open-waitlist") || "pro";
      openWaitlistModal(planId);
    });
  });

  document.getElementById("closeWaitlistModal")?.addEventListener("click", closeWaitlistModal);
  document.getElementById("waitlistModal")?.addEventListener("click", (e) => {
    if (e.target === e.currentTarget) closeWaitlistModal();
  });
  document.getElementById("waitlistForm")?.addEventListener("submit", handleWaitlistSubmit);
  document.getElementById("receiptCopyBtn")?.addEventListener("click", async () => {
    if (!state.lastReceiptText) return;
    try {
      await navigator.clipboard.writeText(state.lastReceiptText);
      showToast(t("common.copied"));
    } catch {
      showToast(state.lastReceiptText);
    }
  });

  // Lightbox modal close
  document.getElementById("closeLightboxModal")?.addEventListener("click", closeLightbox);
  document.getElementById("lightboxModal")?.addEventListener("click", (e) => {
    if (e.target === e.currentTarget) closeLightbox();
  });

  // Global Escape key closes modals & menus
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      closeWaitlistModal();
      closeLightbox();
      osMenu?.classList.remove("open");
    }
  });

  // Hydrate initial bilingual state & launch interactive sandbox animation
  applyLanguage(state.lang);
  startSandboxLoop();
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", init);
} else {
  init();
}
