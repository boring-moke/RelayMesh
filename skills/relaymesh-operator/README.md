<div align="right">

🌐 **English** · [简体中文](README_ZH.md) | [⬅️ Back to RelayMesh](../../README.md) | [☁️ Managed Cloud](https://boring-moke.github.io/RelayMesh/#pricing)

</div>

# RelayMesh Operator Skill (`relaymesh-operator`)

> Turn **Claude Code, Antigravity, Codex CLI, Cursor, Windsurf, or OpenClaw** into your personal zero-compile SRE. Using **official prebuilt binaries only** (defaulting directly to [`boring-moke/RelayMesh`](https://github.com/boring-moke/RelayMesh/releases)), your AI agent handles everything end-to-end in ~3 minutes:
> **Cheapest Fixed-Bandwidth VPS Selection & Budget Sign-Off → Assisted Cloud Signup & Passwordless Ed25519 SSH → Single-Port TLS 1.3 Relay Deployment → Cross-Platform Master/Node/Mobile Onboarding → 7-Gate Security Acceptance.**

> 💡 **Don't want to rent or maintain a VPS at all?** Compare DIY VPS vs Managed RelayMesh Cloud (zero VPS setup, founding early-bird pricing): **[https://boring-moke.github.io/RelayMesh/#pricing](https://boring-moke.github.io/RelayMesh/#pricing)**.

---

## Why Use This Skill?

- **Zero Source Compilation**: No Go, Node.js, pnpm, Xcode, or Android SDK needed. Helper scripts default to `boring-moke/RelayMesh` (overridable via `--repo` / `-Repo`) and strictly verify `SHA256SUMS.txt` before executing any downloaded binary.
- **Anti-Bill-Shock Budget Gate**: Compares **10 global & domestic cloud providers** (Hetzner, Oracle Always Free, AWS Lightsail, Vultr, DigitalOcean, Linode, RackNerd, Aliyun, Tencent Cloud, Huawei Cloud, Volcengine), locks onto **fixed monthly transfer bundles**, and requires your explicit budget sign-off before spending a cent.
- **Human-in-the-Loop (HITL) Privacy Boundary**: Never touches CAPTCHAs, KYC/ID verification, SMS/email OTPs, or payment forms. Pauses cleanly for you to click through auth/checkout, then resumes full automation seamlessly.
- **Single-Port TLS 1.3 + Host-Sovereign Zero-Trust**: Opens only **1 port (`TCP 33000`)**, enforces SHA-256 certificate pinning (no `--insecure`), prevents the Windows Session 0 remote desktop black-screen trap, enforces rotating 8-character HMAC passcodes, and live-tests the **0.1s Emergency Kill Switch** before declaring done.

---

## 1-Minute Installation

> **Fetch just this skill folder directly from GitHub (sparse checkout):**
> ```bash
> git clone --depth 1 --filter=blob:none --sparse https://github.com/boring-moke/RelayMesh.git relaymesh-skill-tmp
> cd relaymesh-skill-tmp && git sparse-checkout set skills/relaymesh-operator
> ```
> Then copy `skills/relaymesh-operator` into your AI agent's skill directory:

### 1. Claude Code

**macOS / Linux (Bash / Zsh)**:
```bash
# Global (all projects)
mkdir -p ~/.claude/skills && cp -R skills/relaymesh-operator ~/.claude/skills/relaymesh-operator

# Or project-local only
mkdir -p .claude/skills && cp -R skills/relaymesh-operator .claude/skills/relaymesh-operator
```

**Windows (PowerShell)**:
```powershell
# Global (all projects)
New-Item -ItemType Directory -Force "$HOME\.claude\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.claude\skills\relaymesh-operator"

# Or project-local only
New-Item -ItemType Directory -Force ".claude\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" ".claude\skills\relaymesh-operator"
```

### 2. Antigravity

**macOS / Linux (Bash / Zsh)**:
```bash
mkdir -p ~/.gemini/config/skills && cp -R skills/relaymesh-operator ~/.gemini/config/skills/relaymesh-operator
```

**Windows (PowerShell)**:
```powershell
New-Item -ItemType Directory -Force "$HOME\.gemini\config\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.gemini\config\skills\relaymesh-operator"
```

### 3. Codex CLI

**macOS / Linux (Bash / Zsh)**:
```bash
mkdir -p ~/.codex/skills && cp -R skills/relaymesh-operator ~/.codex/skills/relaymesh-operator
```

**Windows (PowerShell)**:
```powershell
New-Item -ItemType Directory -Force "$HOME\.codex\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" "$HOME\.codex\skills\relaymesh-operator"
```

### 4. Cursor / Windsurf / Universal Agent Skills (OpenClaw, etc.)

**macOS / Linux (Bash / Zsh)**:
```bash
mkdir -p .agents/skills && cp -R skills/relaymesh-operator .agents/skills/relaymesh-operator
```

**Windows (PowerShell)**:
```powershell
New-Item -ItemType Directory -Force ".agents\skills" | Out-Null
Copy-Item -Recurse -Force "skills\relaymesh-operator" ".agents\skills\relaymesh-operator"
```

> **Verify**: Confirm `SKILL.md` exists inside the target folder (e.g., `~/.claude/skills/relaymesh-operator/SKILL.md`), then start a new chat session.

---

## 3 Ready-to-Paste Starter Prompts

### Scenario A — Pick the Cheapest Global VPS & Onboard Multi-OS Fleet
> Pick the cheapest fixed-bandwidth VPS (Hetzner, AWS Lightsail, Vultr, or Oracle Always Free) for a RelayMesh v2.0.0 relay, generate a monthly cost & traffic budget card for my approval first, set up passwordless Ed25519 SSH, deploy the prebuilt relay binary on TCP 33000, onboard my macOS laptop (Master) plus my Windows desktop and Linux server (Nodes), and run all 7 security acceptance gates.

### Scenario B — Already Have a Linux VPS (Instant Takeover)
> I already have an Ubuntu 24.04 VPS at `203.0.113.10` (`root` login). Configure passwordless SSH (`relaymesh-relay`), verify TCP `33000` is open, deploy the official prebuilt RelayMesh v2.0.0 relay from `boring-moke/RelayMesh`, onboard my Windows PC and Android phone without triggering Windows Session 0 black screen, and verify the 0.1s Emergency Kill Switch.

### Scenario C — Lowest-Cost Domestic China VPS (No ICP Filing Needed)
> Compare the cheapest fixed-traffic Lighthouse / SWAS plans in Mainland China, give me an anti-bill-shock budget table first, guide me through KYC/checkout, configure passwordless SSH, and install prebuilt RelayMesh v2.0.0 across my Windows workstation and iPhone.

---

## Skill Package Architecture

| File / Path | Purpose |
| :--- | :--- |
| [`SKILL.md`](SKILL.md) | 6-phase turnkey delivery state machine & 5 hard engineering guardrails |
| [`README.md`](README.md) · [`README_ZH.md`](README_ZH.md) | Cross-agent 1-minute install guide & starter prompts (EN / ZH) |
| [`references/cloud-providers-and-budget.md`](references/cloud-providers-and-budget.md) | 10-provider fixed-bandwidth comparison, CLI snippets, traffic calculator & anti-bill-shock guardrails |
| [`references/client-deployment-playbook.md`](references/client-deployment-playbook.md) | Prebuilt zero-compile setup for Relay, Windows (Session 0 guard), macOS, Linux, Android & iOS |
| [`references/troubleshooting-and-acceptance.md`](references/troubleshooting-and-acceptance.md) | 16-issue root-cause troubleshooting matrix & 7-gate security Definition of Done |
| [`scripts/setup-ssh-autologin.sh`](scripts/setup-ssh-autologin.sh) / [`setup-ssh-autologin.ps1`](scripts/setup-ssh-autologin.ps1) | Idempotent Ed25519 keygen, `~/.ssh/config` setup & `BatchMode=yes` verification |
| [`scripts/deploy-relay-remote.sh`](scripts/deploy-relay-remote.sh) | Turnkey single-port TLS 1.3 relay install + `SHA256SUMS.txt` check + `systemd` + firewall (defaults to `boring-moke/RelayMesh`) |
| [`scripts/install-node-linux.sh`](scripts/install-node-linux.sh) / [`install-node-windows.ps1`](scripts/install-node-windows.ps1) | Auto-arch prebuilt Node onboarding with zero-trust defaults & desktop-session autostart (defaults to `boring-moke/RelayMesh`) |
| [`scripts/verify-deployment.sh`](scripts/verify-deployment.sh) / [`verify-deployment.ps1`](scripts/verify-deployment.ps1) | Automated TCP `:33000`, TLS 1.3 cert-pinning, SSH `BatchMode`, and `socks5h://` egress IP verification |
| [`templates/budget-estimate.md`](templates/budget-estimate.md) / [`handoff-card.md`](templates/handoff-card.md) | Pre-spend transparent budget sign-off card & local-only post-deploy security handoff card |

---

## Security Hygiene

- **Never commit secrets to Git**: Keep `RELAYMESH_TOKEN`, `certSha256`, 9-digit Device Codes, SSH private keys, and filled `handoff-card.md` strictly in your local password manager or private folder.
- **Match official release suites**: Relay Server & Master binaries ship under [`master-v<VER>`](https://github.com/boring-moke/RelayMesh/releases); Node UI & Node Service binaries ship under [`node-v<VER>`](https://github.com/boring-moke/RelayMesh/releases). Always verify `SHA256SUMS.txt` before execution.
