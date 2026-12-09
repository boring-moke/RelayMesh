# Contributing to RelayMesh

Thank you for your interest in contributing to **RelayMesh**! We welcome bug reports, security audits, documentation improvements, platform adapters, extension modules, and pull requests from the community.

---

## 1. Prerequisites

| Tool | Minimum Version | Notes |
| :--- | :--- | :--- |
| **Go** | `1.24+` (matches `go.mod` toolchain) | Core Relay, Node Service, Local Daemon, and Wails backends |
| **Node.js** | `20+` (`22` recommended, matches CI) | Frontend builds for Master Console and Node UI |
| **pnpm** | `9+` | Package manager for `frontend/` and `apps/node-ui/frontend/` |
| **Wails CLI** | `v2.10.1+` | Required only when building desktop GUIs (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`) |
| **Docker** | `24+` (optional) | Required for containerized Relay / Node builds under `deploy/docker/` |
| **gomobile / Android SDK / Xcode** | Optional | Required only when building `mobile/master-*` or `mobile/node-*` packages |

---

## 2. Repository Architecture & Suite Separation

RelayMesh strictly separates its deliverables into **two independent suites** that are never merged into a single package:

- **Suite A — Master & Relay**
  - Root Wails Desktop App (`main.go`, `app.go`, `frontend/`)
  - Relay Server (`cmd/relay-server`, `internal/relay`)
  - Headless Local Daemon (`cmd/local-daemon`, `internal/localcore`)
  - Master Mobile (`mobile/mastercore`, `mobile/master-android`, `mobile/master-ios`)
- **Suite B — RelayMesh Node (UI & Service Decoupled)**
  - Independent Headless Background Service (`cmd/node-service`, `internal/agent`, `internal/service`)
  - Independent Desktop UI (`apps/node-ui`, zero in-process tunnel — closing UI never disconnects the service)
  - Node Mobile (`mobile/nodecore`, `mobile/node-android`, `mobile/node-ios`)
- **Shared Core & SDKs**
  - `pkg/protocol`, `pkg/crypto`, `pkg/netguard`, `pkg/appcatalog`, `pkg/buildinfo`
  - `sdk/` (OpenAPI 3.1 spec, zero-dependency TypeScript & Python SDKs)

---

## 3. Local Development Setup

```bash
# 1. Clone into a clean workspace directory
git clone https://github.com/relaymesh/relaymesh.git ~/projects/relaymesh
cd ~/projects/relaymesh

# 2. Install frontend dependencies for both Master Console and Node UI
pnpm --dir frontend install
pnpm --dir apps/node-ui/frontend install

# 3. Build frontend assets (required before running go vet / wails build)
pnpm --dir frontend run build
pnpm --dir apps/node-ui/frontend run build
```

### Running a Local End-to-End Test Stack

Use loopback addresses and ephemeral local tokens for all development testing:

```bash
# Terminal 1: Start a local single-port TLS 1.3 Relay Server
go run ./cmd/relay-server \
  --tunnel-addr 127.0.0.1:33000 \
  --token dev-local-cluster-token \
  --data-dir ./tmp/relay-data \
  --cert-cn localhost

# Terminal 2: Start a local RelayMesh Node Service (copy certSha256 from Relay logs)
go run ./cmd/node-service \
  --relay 127.0.0.1:33000 \
  --token dev-local-cluster-token \
  --pin-sha256 <CERT_SHA256_FROM_RELAY_LOG> \
  --name Workstation-01

# Terminal 3: Start Master Console (Wails dev mode) or headless local-daemon
wails dev
# or headless:
go run ./cmd/local-daemon \
  --relay 127.0.0.1:33000 \
  --token dev-local-cluster-token \
  --pin-sha256 <CERT_SHA256_FROM_RELAY_LOG>
```

---

## 4. Running Tests & Verification Checks

Run the exact same checks executed in `.github/workflows/ci.yml` before opening a Pull Request:

```bash
# 1. Static analysis (ensure frontend/dist and apps/node-ui/frontend/dist exist)
go vet ./...

# 2. Unit & integration tests with the Go race detector
go test -race -count=1 -timeout 90s ./pkg/... ./internal/... ./mobile/... ./sdk/...

# 3. Frontend TypeScript type-check and production Vite builds
pnpm --dir frontend run build
pnpm --dir apps/node-ui/frontend run build

# 4. Headless cross-compile sanity check (CGO_ENABLED=0)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /tmp/node-service ./cmd/node-service
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /tmp/relay-server ./cmd/relay-server
```

---

## 5. Dual-Suite Release Builds (Windows PowerShell)

Master and Node packages are always built and released separately:

```powershell
# Suite A: Master Desktop + Relay Server + Local Daemon -> dist/master/ & release/master/
.\scripts\build-master.ps1 -Version 2.0.0 -AllPlatforms

# Suite B: Node Desktop UI + Independent Node Service -> dist/node/ & release/node/
.\scripts\build-node.ps1 -Version 2.0.0 -AllPlatforms
```

In GitHub Actions:
- Tag `master-v*` triggers `.github/workflows/release-master.yml`
- Tag `node-v*` triggers `.github/workflows/release-node.yml`

---

## 6. Coding Standards & Architectural Invariants

1. **Zero-Electron & Pure-Go Discipline**: Server, daemon, and node-service binaries MUST build cleanly with `CGO_ENABLED=0` across all 18 target OS/CPU architectures. Do not introduce CGo dependencies into core networking, audio, clipboard, or remote-control packages.
2. **Strict UI/Service Decoupling**: `apps/node-ui` must never run an in-process reverse tunnel; all tunnels and remote-control handlers belong in `cmd/node-service` / `internal/agent`.
3. **Zero-Trust Defaults**: Remote desktop and remote terminal capabilities must remain **default-deny**. Permanent / non-expiring remote passcodes are forbidden. Plaintext secrets must never traverse the wire.
4. **Kill Switch & Zero DNS Leak**: Local proxy code must never fall back to direct local connections when a node is offline or Kill Switch is active, and must preserve remote hostname resolution (`SOCKS5h ATYP=0x03` / HTTP `CONNECT`).
5. **Formatting & Commits**:
   - Format Go code with `gofmt -s -w .`
   - Keep TypeScript strictly typed (`tsc` with zero errors)
   - Use clear, conventional commit messages (e.g., `feat(agent): ...`, `fix(relay): ...`, `docs: ...`, `security(crypto): ...`)

---

## 7. Security Hygiene — Zero Sensitive Data Policy

> [!CAUTION]
> **NEVER commit private infrastructure details, credentials, or personal data to this repository.**

Before committing any code, test fixture, workflow, configuration template, documentation, or screenshot, verify that your diff contains **NONE** of the following:
- Real private server domains, internal hostnames, or cloud public IP addresses
- Real cluster authentication tokens, Bearer API keys, HMAC secrets, or TLS private keys (`*.key`, `relay.key`)
- Personal usernames, real local workstation paths, or unredacted screenshots showing private nodes/IPs

**Always use RFC 2606 / RFC 5737 safe documentation placeholders**:
- Domains: `relay.example.com:33000`, `node.example.org`
- Public IP examples: `203.0.113.10`, `198.51.100.25`, `192.0.2.42`
- Node names & paths: `Workstation-01`, `Cloud-Node-01`, `Laptop-Studio`, `~/projects/relaymesh`
- Credentials: `<CLUSTER_TOKEN>`, `<CERT_SHA256>`, `<API_KEY>`

---

## 8. Pull Request Checklist

- [ ] `go vet ./...` passes cleanly
- [ ] `go test -race -count=1 ./pkg/... ./internal/... ./mobile/... ./sdk/...` passes with zero race warnings
- [ ] Both `frontend` and `apps/node-ui/frontend` pass `pnpm run build`
- [ ] New protocol or security behaviors include unit/integration tests
- [ ] Documentation (`README.md`, `docs/`, `sdk/openapi.yaml`) updated when public APIs, CLI flags, or architecture change
- [ ] Diff audited for zero leaked domains, real IPs, tokens, or personal paths
- [ ] Security-sensitive findings are **not** filed as public issues or PRs — follow [SECURITY.md](SECURITY.md)
