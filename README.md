<div align="right">

🌐 **English** · [简体中文](README_ZH.md) | [🌐 Website & Pricing](https://boring-moke.github.io/RelayMesh/) | [📦 Prebuilt Releases](https://github.com/boring-moke/RelayMesh/releases) | [🤖 AI Auto-Deploy Skill](skills/relaymesh-operator/README.md)

</div>

<div align="center">

# RelayMesh

### Turn Your Own Devices into a Zero-Trust Fleet: Private Multi-Exit Proxies, Isolated Browsers, 0.1s-Kill-Switch Remote Ops & AI-Agent Control Plane — in One 6MB Pure-Go Binary over Single Port TLS 1.3 (`:33000`).

Zero Electron bloat. Zero static passwords. Zero vendor lock-in.  
Connect **Windows, macOS, Linux (18 OS/CPU architectures), iOS, and Android** behind any NAT through your own single-port TLS 1.3 relay—or use our zero-ops managed cloud.

[![License: MIT](https://img.shields.io/badge/License-MIT-2563EB.svg)](LICENSE)
[![Pure Go · Zero Electron](https://img.shields.io/badge/Pure%20Go-Zero%20Electron%20(~6MB)-0EA5E9.svg)](docs/ARCHITECTURE.md)
[![18 OS/CPU Targets](https://img.shields.io/badge/Headless%20Nodes-18%20OS%2FCPU%20Targets-14B8A6.svg)](https://github.com/boring-moke/RelayMesh/releases)
[![Single Port TLS 1.3 :33000](https://img.shields.io/badge/Single%20Port-TLS%201.3%20%3A33000-10B981.svg)](docs/ARCHITECTURE.md)
[![AI Operator Skill + MCP](https://img.shields.io/badge/AI%20Native-MCP%20Server%20%2B%20Operator%20Skill-8B5CF6.svg)](skills/relaymesh-operator/README.md)

[⚖️ Compare Alternatives](#-honest-comparison-how-relaymesh-stacks-up) · [🏗️ Core Architecture Pillars](#-core-pillars) · [📱 UI Gallery](#-visual-ui-gallery) · [🎬 Videos](#-product-videos--short-demos) · [🚀 3 Deployment Paths](#-deploy-in-minutes-3-paths) · [🛠️ Developers & SDK](#-developer--build-from-source)

</div>

---

## ⚖️ Honest Comparison: How RelayMesh Stacks Up

Remote desktop tools charge per-seat rent and leave static unattended passwords sitting on your machines. Mesh VPNs require kernel TUN drivers and still leave you bolting on separate proxy routers, browser isolators, and remote desktop apps. **RelayMesh combines single-port multi-exit proxying, browser isolation, host-sovereign ephemeral remote ops, and an AI-agent control plane into one MIT-licensed Pure-Go stack.**

| Capability | **RelayMesh v2.0 (MIT)** | **TeamViewer** | **AnyDesk** | **RustDesk Pro** | **Tailscale** | **ZeroTier** |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **License & Commercial Cost** | **MIT Open Source**<br/>Self-host free ($0–$5/mo VPS) or [Managed Cloud](https://boring-moke.github.io/RelayMesh/#pricing) | Proprietary<br/>€21–€212/mo | Proprietary<br/>$29–$112/mo | AGPL core / Pro proprietary<br/>$11.88–$23.88/mo (annual-only) | BSD client / closed control plane<br/>$8–$18/user/mo | BSL / proprietary controller<br/>$179/mo per 100 devices |
| **Runtime & Footprint** | **~6–8 MB Pure Go (`CGO_ENABLED=0`)** + native Wails v2 UI (Zero Electron) | Heavy proprietary desktop suite | Lightweight proprietary binary | Rust + Flutter (~30–60 MB) | Go daemon + kernel TUN/WireGuard | C++ daemon + virtual L2 NIC |
| **Firewall Footprint** | **1 port only (`TCP :33000`)**<br/>TLS 1.3 mux (HTTPS/WSS + Yamux) | Multiple SaaS relay ports | Multiple SaaS/custom ports | 5+ TCP/UDP ports (`21115–21119`) | UDP NAT punch + DERP `443` | UDP `9993` + moon relays |
| **Host-Sovereign Remote Ops** | **Default-deny · zero static passwords** · rotating 8-char HMAC passcode · red alert bar · **0.1s Emergency Kill Switch + screen wipe** | Unattended static password | Unattended static password | Unattended permanent password option | None built-in (BYO RDP/VNC/SSH) | None built-in (BYO RDP/VNC/SSH) |
| **Multi-Exit Proxy & Browser Isolation** | **Native**: unified `1080` + dedicated ports `20001–29999`, `socks5h://` zero-DNS-leak, Anti-SSRF, fail-closed Kill Switch & 1-click Isolated Browsers | None | None | None | Single active exit node per host (no per-profile port mux or browser isolator) | Manual routing tables only |
| **AI-Agent Control Plane** | **Native**: Local OpenAPI 3.1 (`127.0.0.1:19800`), WS Event Bus, TS/Python SDK, **MCP Server** (`sdk/mcp`) & **3-Min AI Operator Skill** | None | None | REST API (Pro paid tier) | Admin REST API | Central API |

> **Intellectual Honesty Note**: If you need kernel-level L3/L2 virtual LAN routing for arbitrary UDP protocols (e.g., Samba, Postgres peering, Kubernetes pod meshes), **Tailscale / ZeroTier** are purpose-built for that layer. If you want high-FPS gaming remote display with hardware H.265 codecs, **RustDesk / Sunshine** optimize for raw video bitrates. **RelayMesh** is purpose-built when you want **one 6MB zero-privilege single-port TLS 1.3 fabric** that turns 1 to 1,000+ of your own devices into **private multi-exit proxies, isolated browsers, zero-trust host-sovereign remote ops, and an AI-automatable fleet**.

---

## 🏗️ Core Pillars

### 1. 1,000+ Node Single-Port TLS 1.3 Multi-Exit Mesh & Zero-DNS-Leak Isolated Browsers
- **Single-Port Everything (`TCP :33000`)**: `portmux` multiplexes HTTPS/WSS control traffic and Yamux reverse data tunnels over one mandatory **TLS 1.3** port with constant-time SHA-256 certificate pinning and ±120s anti-replay HMAC-SHA256 handshakes. Backed by a 32-shard FNV-1a node registry and zero-copy 32KB pooled stream splicing (`--max-nodes 1200` on a single 1vCPU VPS).
- **18 Headless OS/CPU Architectures**: Pure Go (`CGO_ENABLED=0`) `relaymesh-node-service` runs natively on Windows (`amd64`/`arm64`/`386`), Linux (`amd64`/`arm64`/`armv7`/`armv6`/`386`/`riscv64`/`mips*`), macOS (`amd64`/`arm64`), FreeBSD (`amd64`/`arm64`), and OpenBSD (`amd64`) — plus native Wails v2 Desktop and iOS/Android mobile apps.
- **Zero-DNS-Leak Proxy Gateway + Fail-Closed Kill Switch**: Route any app through the **Unified Auth-Routing Port** (`socks5h://<nodeId>:<token>@127.0.0.1:1080`) or **Dedicated Per-Node Ports** (`127.0.0.1:20001–29999`) with remote-side DNS resolution (`ATYP=0x03`), Anti-SSRF private CIDR blocking (`ResolveAndValidate` against DNS rebinding), and a strict **fail-closed Global & Per-Node Kill Switch** (returns `503`/`0x04`, zero direct local fallback).
- **One-Click Isolated Browsers**: Launches hardened Chromium/Edge instances per remote node with isolated `--user-data-dir`, `--host-resolver-rules` zero-DNS-leak flags, WebRTC leak suppression, and a dynamic MV3 channel badge extension.

### 2. Host-Sovereign Zero-Trust Ephemeral Remote Ops
- **Decoupled UI & Background Daemon**: `RelayMesh-Node-UI` holds zero in-process tunnels; closing the desktop window never drops `relaymesh-node-service`. Strictly split into two independent release suites (`master-v*` and `node-v*`) to enforce minimal privilege boundaries.
- **Default-Deny · Zero Static Passwords**: Remote Desktop and Remote Shell ship **disabled by default** on every node. Even when enabled by the host operator, access requires a **9-digit Device Code** + a cryptographically random **8-character rotating Dynamic Passcode** (`after_session`, `15m`, `1h`, `6h`, or `24h`). Passcodes are verified end-to-end via HMAC-SHA256 challenge-response (never sent in plaintext over the relay) and auto-rotate + lock out for 60s after 5 failed attempts.
- **0.1s Emergency Kill Switch**: Whenever a remote session is active, the host displays a pulsing **red active-session alert banner**. Clicking **Emergency Disconnect** (or flipping off the authorization toggle) transmits an encrypted `revoked` frame, tears down streams, audio, and child processes immediately, and **wipes the Master canvas blank in ~0.1s**.
- **Built for Daily Engineering Ergonomics**: Direct Unicode IME injection (`SendInput` / native bridge — zero remote IME fighting), bidirectional clipboard sync, zero-CGo **24kHz loopback system audio** (WASAPI / PulseAudio), built-in PTY remote shell, and mobile direct-touch + precision trackpad gestures.

### 3. AI-Agent-Native Control Plane (`127.0.0.1:19800` + MCP + 3-Min Auto-Deploy Skill)
- **Local Control API & SDKs**: Every Master console / `relaymesh-local-daemon` exposes a loopback-only REST API v1 at `http://127.0.0.1:19800/api/v1` (Bearer token auth, embedded [OpenAPI 3.1](sdk/openapi.yaml)), a real-time WebSocket Event Bus, HMAC-signed outbound webhooks, declarative JSON extension manifests, and zero-dependency **TypeScript & Python SDKs** ([`sdk/README.md`](sdk/README.md)).
- **Native MCP Server (`sdk/mcp`)**: Connect Claude Desktop, Claude Code, Cursor, or custom LLM workflows directly to your RelayMesh fleet via Model Context Protocol ([`sdk/mcp/README.md`](sdk/mcp/README.md)) to list online nodes, allocate isolated proxy ports, launch isolated browsers, run egress probes, or enforce emergency Kill Switches programmatically.
- **Turnkey 3-Min AI Operator Skill (`skills/relaymesh-operator`)**: Drop [`skills/relaymesh-operator/`](skills/relaymesh-operator/README.md) into **Claude Code, Cursor, Antigravity, Codex CLI, Windsurf, or OpenClaw** to automate cloud provider comparison across 10 vendors, fixed-bandwidth anti-bill-shock budget sign-off, passwordless Ed25519 SSH setup, `SHA256SUMS.txt`-verified prebuilt deployment, Windows Session 0 black-screen prevention, and a 7-gate security acceptance audit.

---

## 📱 Visual UI Gallery

| Master Console (Simple Mode): Fleet Overview | Zero-Trust Dual-Factor Remote Auth |
| :---: | :---: |
| ![Master Simple Mode](docs/images/en/01-master-simple-desktop.png) | ![Device Code + Dynamic Passcode Auth](docs/images/en/02-master-device-code-auth.png) |
| Clean one-click overview of every online node, region, latency & authorized app | 9-digit Device Code + rotating 8-char HMAC Dynamic Passcode (zero static passwords) |

| Built-In Remote Desktop: Unicode IME · Clipboard · 24kHz Audio | 0.1s Emergency Revocation (Instant Canvas Wipe) |
| :---: | :---: |
| ![Built-in Remote Desktop](docs/images/en/03-master-remote-desktop.png) | ![Instant Revocation Lock Screen](docs/images/en/04-master-remote-revoked.png) |
| Smooth interactive control with direct Unicode input, clipboard sync & live audio | The moment the host clicks Emergency Disconnect, Master wipes the screen and locks out |

| Node Control Panel: Device Code, Rotating Passcode & Default-Deny Switches | Active Session Pulsing Red Alert + 0.1s Emergency Disconnect |
| :---: | :---: |
| ![Node Simple Mode](docs/images/en/07-node-simple-desktop.png) | ![Node Active Session Emergency Kill](docs/images/en/08-node-active-emergency-kill.png) |
| Granular per-capability toggles; closing the UI window leaves the background service online | Always-visible active session indicator with one-click 0.1s revocation |

| iOS / iPadOS Master App (Direct Touch + Precision Trackpad) | Android Node App (Persistent Foreground Tunnel) |
| :---: | :---: |
| <img src="docs/images/en/06-master-mobile-ios.png" width="280" alt="iOS Master Mobile App" /> | <img src="docs/images/en/10-node-mobile-android.png" width="280" alt="Android Node Mobile App" /> |

| Master Expert Mode: Live Traffic, Ports, API & Logs | Node Expert Mode: Decoupled OS Service & Security Policies |
| :---: | :---: |
| ![Master Expert Dashboard](docs/images/en/05-master-expert-dashboard.png) | ![Node Expert Service Panel](docs/images/en/09-node-expert-service.png) |
| Switch to **Expert Mode** anytime for unified/dedicated proxy ports, Kill Switch, live metrics & extensions | Manage standalone user-session daemon vs OS service, TLS pinning, Anti-SSRF & dynamic passcode rotation |

---

## 🎬 Product Videos & Short Demos

### 🌐 Official English Launch Trailer (60s · 1080p · English UI & Voiceover)

[![Watch RelayMesh v2.0.0 Official English Trailer](docs/images/en/cover-trailer-en.jpg)](docs/RelayMesh_v2.0.0_Official_Trailer_EN.mp4)

**[▶ Watch / Download Official English Trailer (60s · 1080p MP4)](docs/RelayMesh_v2.0.0_Official_Trailer_EN.mp4)** — 6MB Pure Go vs SaaS subscription taxes, 0.1s Emergency Kill Switch, 1,000+ Node Expert Console, Isolated Browsers, MCP & 3-Min AI Auto-Deploy.

### 🇨🇳 Chinese-Narrated Short Dramas & Feature Walkthroughs (1080p MP4)

Click any thumbnail to watch or download (all UI screenshots & videos are strictly privacy-redacted):

| 🌟 Live-Action + Motion Short Drama (Ver. A · 75s) | 🎨 Procedural Skeletal Animation Short (Ver. B · 75s) |
| :---: | :---: |
| [![Watch Short Drama Version A](docs/images/cover-drama-a.jpg)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_A%E7%89%88_%E5%8D%B3%E6%A2%A6%E5%AE%9E%E6%8B%8D%E8%9E%8D%E5%90%88Motion.mp4) | [![Watch Short Drama Version B](docs/images/cover-drama-b.jpg)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_B%E7%89%88_%E7%BA%AF%E4%BB%A3%E7%A0%81%E9%AA%A8%E9%AA%BC%E8%A7%92%E8%89%B2%E5%8A%A8%E7%94%BB.mp4) |
| **Emergency Mobile Rescue + 0.1s Kill Switch** (Live-Action Fusion)<br/>[▶ Watch / Download Ver. A (MP4)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_A%E7%89%88_%E5%8D%B3%E6%A2%A6%E5%AE%9E%E6%8B%8D%E8%9E%8D%E5%90%88Motion.mp4) | **Same Storyline in Pure Code-Driven 2D Rig Animation**<br/>[▶ Watch / Download Ver. B (MP4)](docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_B%E7%89%88_%E7%BA%AF%E4%BB%A3%E7%A0%81%E9%AA%A8%E9%AA%BC%E8%A7%92%E8%89%B2%E5%8A%A8%E7%94%BB.mp4) |

| ✨ RelayMesh v2.0.0 Feature Overview Trailer (60s) | 🎞️ UI-Focused Full Feature Motion Demo (75s) |
| :---: | :---: |
| [![Watch v2.0.0 Product Promo](docs/images/cover-promo-v2.jpg)](docs/RelayMesh_v2.0.0_%E4%BA%A7%E5%93%81%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) | [![Watch Full-Feature UI Motion Demo](docs/images/cover-drama-motion.jpg)](docs/RelayMesh_%E5%85%A8%E5%8A%9F%E8%83%BD%E8%B6%A3%E5%91%B3%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) |
| **60-Second Rapid Tour of Architecture, Security & Multi-Platform Clients**<br/>[▶ Watch / Download v2.0.0 Promo (MP4)](docs/RelayMesh_v2.0.0_%E4%BA%A7%E5%93%81%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) | **Real UI Walkthrough: Isolated Browser, Remote Shell, Desktop & Kill Switch**<br/>[▶ Watch / Download Motion Demo (MP4)](docs/RelayMesh_%E5%85%A8%E5%8A%9F%E8%83%BD%E8%B6%A3%E5%91%B3%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87.mp4) |

<details>
<summary><b>▶ Expand Inline HTML5 Video Players (for local Markdown readers / browsers)</b></summary>

#### 0. Official English Launch Trailer (60s · Pure English UI & Voiceover)
<video src="docs/RelayMesh_v2.0.0_Official_Trailer_EN.mp4" poster="docs/images/en/cover-trailer-en.jpg" controls preload="metadata" width="100%"></video>

#### 1. Short Drama Ver. A (Live-Action + Motion · 75s)
<video src="docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_A%E7%89%88_%E5%8D%B3%E6%A2%A6%E5%AE%9E%E6%8B%8D%E8%9E%8D%E5%90%88Motion.mp4" poster="docs/images/cover-drama-a.jpg" controls preload="metadata" width="100%"></video>

#### 2. Short Drama Ver. B (Skeletal Animation · 75s)
<video src="docs/RelayMesh_%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87_B%E7%89%88_%E7%BA%AF%E4%BB%A3%E7%A0%81%E9%AA%A8%E9%AA%BC%E8%A7%92%E8%89%B2%E5%8A%A8%E7%94%BB.mp4" poster="docs/images/cover-drama-b.jpg" controls preload="metadata" width="100%"></video>

#### 3. RelayMesh v2.0.0 Feature Overview (60s)
<video src="docs/RelayMesh_v2.0.0_%E4%BA%A7%E5%93%81%E5%AE%A3%E4%BC%A0%E7%89%87.mp4" poster="docs/images/cover-promo-v2.jpg" controls preload="metadata" width="100%"></video>

#### 4. UI-Focused Motion Demo (75s)
<video src="docs/RelayMesh_%E5%85%A8%E5%8A%9F%E8%83%BD%E8%B6%A3%E5%91%B3%E7%9F%AD%E5%89%A7%E5%AE%A3%E4%BC%A0%E7%89%87.mp4" poster="docs/images/cover-drama-motion.jpg" controls preload="metadata" width="100%"></video>

</details>

---

## 🚀 Deploy in Minutes: 3 Paths

Choose the path that matches your workflow—from **zero-VPS managed cloud** to **AI-automated provisioning** to **60-second pure self-hosting**.

### Path 1 (Zero VPS · 10 Seconds): RelayMesh Managed Cloud / Early Access
Don't want to rent a VPS, manage firewalls, or rotate server certificates?  
👉 **[Join RelayMesh Managed Cloud & Founding Early-Bird Pricing](https://boring-moke.github.io/RelayMesh/#pricing)** — receive an instant pinned TLS 1.3 `relaymesh://connect?...` URI and connect all your desktop and mobile devices in 10 seconds.

---

### Path 2 (Zero Coding · 3 Minutes): AI Agent Operator Skill
Drop [`skills/relaymesh-operator/`](skills/relaymesh-operator/README.md) into **Claude Code, Cursor, Antigravity, Codex CLI, Windsurf, or OpenClaw**. Your agent compares 10 fixed-bandwidth cloud providers, gets your budget sign-off first, sets up passwordless Ed25519 SSH, deploys `SHA256SUMS.txt`-verified prebuilt binaries, avoids Windows Session 0 black screens, and passes all 7 security acceptance gates.

```bash
# Fetch only the operator skill via sparse checkout and install for Claude Code (see skill README for Cursor/Antigravity/Codex)
git clone --depth 1 --filter=blob:none --sparse https://github.com/boring-moke/RelayMesh.git relaymesh-skill
cd relaymesh-skill && git sparse-checkout set skills/relaymesh-operator
mkdir -p ~/.claude/skills && cp -R skills/relaymesh-operator ~/.claude/skills/relaymesh-operator
```

Then prompt your agent:
> *"Pick the cheapest fixed-bandwidth VPS for RelayMesh v2.0.0, show me a monthly cost & traffic budget card first, configure passwordless SSH, deploy the prebuilt relay on TCP 33000, onboard my laptop and desktop nodes, and verify the 0.1s Emergency Kill Switch."*

👉 Full multi-agent install guide & scripts: **[`skills/relaymesh-operator/README.md`](skills/relaymesh-operator/README.md)**

---

### Path 3 (Self-Host · 60 Seconds): Single-Command Fresh VPS + Prebuilt Releases

#### Step 1 — Spin up the Single-Port TLS 1.3 Relay (Zero `git clone` Required)
Open inbound **`TCP 33000`** in your VPS firewall/security group and run on any fresh Linux server (`amd64` / `arm64` / `armv7` / `386`):

```bash
curl -fsSL https://raw.githubusercontent.com/boring-moke/RelayMesh/main/skills/relaymesh-operator/scripts/deploy-relay-remote.sh | sudo bash -s -- --cert-cn <PUBLIC_IP_OR_DOMAIN>
```

The script downloads the official `master-v2.0.0` binary from `boring-moke/RelayMesh`, verifies `SHA256SUMS.txt`, syncs NTP, generates a 256-bit `RELAYMESH_TOKEN` (`chmod 600`), enables `systemd`, opens UFW/firewalld `33000/tcp`, and prints your one-line **`relaymesh://connect?relay=...&token=...&pin=...`** onboarding URI.

<details>
<summary><b>Alternative: Deploy Relay via Docker Compose</b></summary>

```bash
cp .env.example .env
# Edit .env and set RELAYMESH_TOKEN (openssl rand -hex 24) and RELAYMESH_CERT_CN
docker compose --env-file .env -f deploy/docker/docker-compose.relay.yml up -d
# Read the pinned TLS 1.3 certificate fingerprint (certSha256)
docker logs relaymesh-relay | grep certSha256
```

</details>

#### Step 2 — Download Prebuilt Master & Node Binaries ([`master-v2.0.0`](https://github.com/boring-moke/RelayMesh/releases) & [`node-v2.0.0`](https://github.com/boring-moke/RelayMesh/releases))

RelayMesh ships as two strictly separated release suites—**zero compilation required**:

| Role | Release Tag | Official Prebuilt Archive (`v2.0.0`) | What's Inside |
| :--- | :---: | :--- | :--- |
| **Cloud Relay Server** | `master-v2.0.0` | `relaymesh-relay-server-2.0.0-<os>-<arch>.tar.gz` (`.zip` Win) | `relaymesh-relay-server` (10 OS/CPU targets) |
| **Master Desktop Console** | `master-v2.0.0` | `RelayMesh-Master-Desktop-2.0.0-<os>-<arch>.zip` (`.tar.gz` Linux) | `RelayMesh.exe` / `RelayMesh.app` / `RelayMesh` |
| **Master Headless Proxy Daemon** | `master-v2.0.0` | `relaymesh-local-daemon-2.0.0-<os>-<arch>.tar.gz` (`.zip` Win) | `relaymesh-local-daemon` (10 OS/CPU targets) |
| **Master Mobile App** | `master-v2.0.0` | `RelayMesh-Master-Mobile-2.0.0-android-universal.apk` / `ios-arm64.ipa` | Native Android / iOS Master Console |
| **Node Desktop Bundle** *(UI + Service)* | `node-v2.0.0` | `RelayMesh-Node-Desktop-Bundle-2.0.0-<os>-<arch>.zip` (`.tar.gz` Linux) | `RelayMesh-Node-UI` + `relaymesh-node-service` |
| **Node Headless Service** | `node-v2.0.0` | `RelayMesh-Node-Service-2.0.0-<os>-<arch>.tar.gz` (`.zip` Win) | `relaymesh-node-service` (18 OS/CPU targets) |
| **Node Mobile App** | `node-v2.0.0` | `RelayMesh-Node-Mobile-2.0.0-android-universal.apk` / `ios-arm64.ipa` | Native Android / iOS Node Client |

- **One-liner Linux headless node onboarding**:
  ```bash
  curl -fsSL https://raw.githubusercontent.com/boring-moke/RelayMesh/main/skills/relaymesh-operator/scripts/install-node-linux.sh | sudo bash -s -- --quick-join "relaymesh://connect?relay=relay.example.com:33000&token=<TOKEN>&pin=<SHA256>" --name "prod-linux-01"
  ```
- **Windows desktop node onboarding** (runs in desktop user session — prevents Session 0 remote desktop black screens):
  Run [`skills/relaymesh-operator/scripts/install-node-windows.ps1`](skills/relaymesh-operator/scripts/install-node-windows.ps1) with `-QuickJoin "relaymesh://connect?..." -EnableAutoStart`.

#### Step 3 — Paste URI & Verify Zero-Trust Access
1. Open **Master (`RelayMesh`)** on your laptop or phone and paste your `relaymesh://connect?...` URI.
2. On any **Node**, toggle **Built-in Remote Desktop** or **Built-in Remote Shell** on when needed, copy its **9-digit Device Code + 8-char Dynamic Passcode**, and connect.
3. Click **Emergency Disconnect** on the Node's red active-session banner to verify instant ~0.1s canvas wipe and stream teardown.

---

## 🤝 Community & Support

- 💬 **Architecture Q&A & Showcases**: [GitHub Discussions](https://github.com/boring-moke/RelayMesh/discussions)
- 🐛 **Bug Reports & Feature Requests**: [GitHub Issues](https://github.com/boring-moke/RelayMesh/issues)
- ☁️ **Managed Cloud, Early Bird & Sponsorship**: [https://boring-moke.github.io/RelayMesh/#pricing](https://boring-moke.github.io/RelayMesh/#pricing)
- 🔒 **Security Disclosures & Contributions**: See [`SECURITY.md`](SECURITY.md) and [`CONTRIBUTING.md`](CONTRIBUTING.md)

---

## 🛠️ Developer & Build from Source

### Engineering & Integration Docs

| Document / Module | Description |
| :--- | :--- |
| [**System Architecture (`docs/ARCHITECTURE.md`)**](docs/ARCHITECTURE.md) | Dual-suite boundary, single-port TLS 1.3 + Yamux protocol flows, 32-shard registry & subsystem map |
| [**AI Agent Operations Manual (`docs/AI_AGENT_MANUAL.md`)**](docs/AI_AGENT_MANUAL.md) | Machine-readable CLI flags, loopback API contract & automation workflows (also see [`llms.txt`](llms.txt)) |
| [**Extension Platform & TS/Python SDK (`sdk/README.md`)**](sdk/README.md) | Loopback REST API v1 (`127.0.0.1:19800`), [OpenAPI 3.1](sdk/openapi.yaml), WebSocket Event Bus, webhooks & zero-dep SDKs |
| [**Native MCP Server (`sdk/mcp/README.md`)**](sdk/mcp/README.md) | Model Context Protocol server exposing RelayMesh fleet control, proxy routing, isolated browsers & Kill Switch to AI agents |
| [**AI Operator Skill (`skills/relaymesh-operator/README.md`)**](skills/relaymesh-operator/README.md) | Cross-agent 6-phase cloud provisioning, SHA-256 prebuilt rollout & 7-gate security verification playbook |
| [**Full Development Prompts Log (`docs/DEVELOPMENT_PROMPTS.md`)**](docs/DEVELOPMENT_PROMPTS.md) | Complete sanitized prompt history from 0 to v2.0.0 for transparent engineering study and AI-assisted iteration |
| [**Illustrated User Manuals (CN)**](docs/USER_MANUAL.md) | Markdown ([`docs/USER_MANUAL.md`](docs/USER_MANUAL.md)) · Offline PDF ([`RelayMesh_图文使用手册.pdf`](docs/RelayMesh_%E5%9B%BE%E6%96%87%E4%BD%BF%E7%94%A8%E6%89%8B%E5%86%8C.pdf)) · Offline HTML ([`RelayMesh_图文使用手册.html`](docs/RelayMesh_%E5%9B%BE%E6%96%87%E4%BD%BF%E7%94%A8%E6%89%8B%E5%86%8C.html)) |

### Run Tests & Dual-Suite Local Builds (Go 1.24+)

```bash
# Run core Go static checks & unit test suites
go vet ./...
go test -count=1 ./pkg/... ./internal/... ./mobile/... ./sdk/...
```

```powershell
# Build Suite A (Master Desktop + Single-Port Relay Server + Local Headless Daemon + Mobile web assets)
.\scripts\build-master.ps1 -Version 2.0.0 -AllPlatforms

# Build Suite B (Decoupled Node Desktop UI + 18-Arch Headless Node Service + Mobile web assets)
.\scripts\build-node.ps1 -Version 2.0.0 -AllPlatforms
```

---

## 📄 License

Released under the [MIT License](LICENSE). Built for engineers, indie teams, and privacy-first operators who want full ownership of their devices and network paths.
