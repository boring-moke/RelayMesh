# RelayMesh v2.0 Architecture & Engineering Guide

## 1. System Overview

**RelayMesh** is a **zero-Electron, pure-Go + Wails v2 native desktop, mobile (iOS/Android), and 18-architecture headless node platform** for encrypted zero-trust remote control, distributed multi-exit reverse proxying, and extensible application service orchestration across **100 to 1,000+ remote nodes behind NAT**.

### Strict Dual-Suite Separation (Never Merged)

To maintain clean privilege boundaries and minimal attack surfaces, RelayMesh is engineered and released as **two completely independent suites**:

| Suite | Release Workflow & Script | Deliverables |
| :--- | :--- | :--- |
| **Suite A: Master & Relay** | `.github/workflows/release-master.yml` (`master-v*`)<br/>`scripts/build-master.ps1` → `dist/master/`, `release/master/` | • Native Master Desktop Console (`RelayMesh.exe` / `.app` / Linux, Wails v2)<br/>• Master Mobile (`mobile/mastercore`, `mobile/master-android`, `mobile/master-ios`)<br/>• Single-Port TLS 1.3 Relay Server (`relaymesh-relay-server`, 10 OS/CPU targets)<br/>• Headless Local Proxy Daemon (`relaymesh-local-daemon`, 10 OS/CPU targets) |
| **Suite B: RelayMesh Node** | `.github/workflows/release-node.yml` (`node-v*`)<br/>`scripts/build-node.ps1` → `dist/node/`, `release/node/` | • Independent Headless Background Service (`relaymesh-node-service`, pure Go `CGO_ENABLED=0`, 18 OS/CPU targets)<br/>• Independent Desktop Control Panel (`RelayMesh-Node-UI`, `apps/node-ui`, zero in-process tunnel — closing UI never disconnects the service)<br/>• Node Mobile (`mobile/nodecore`, `mobile/node-android`, `mobile/node-ios`) |

```mermaid
flowchart LR
    subgraph MasterSuite["Suite A: Master Console (Desktop / iOS / Android / Headless Daemon)"]
        MUI["Master UI (Simple / Expert Mode)<br/>Wails v2 / SwiftUI / Android"]
        MLC["LocalCore Engine<br/>Dual Proxy + App Tunnel + Kill Switch"]
        EXT["Local Control API v1 (127.0.0.1:19800)<br/>WS Event Bus + Extensions + SDKs"]
    end

    subgraph CloudRelay["Suite A: Relay Server (Single-Port TLS 1.3 :33000)"]
        MUX["PortMux (HTTPS/WSS + Yamux)<br/>AuthGuard + ReplayGuard"]
        REG["32-Shard Node Registry<br/>Zero-Copy Stream Splice"]
    end

    subgraph NodeSuite["Suite B: RelayMesh Node (UI & Service Decoupled)"]
        NUI["RelayMesh-Node-UI (apps/node-ui)<br/>Device Code / Dynamic Passcode / Emergency Kill"]
        NSVC["relaymesh-node-service (cmd/node-service)<br/>OS Service (SCM/launchd/systemd) or User Daemon"]
        RCTL["Remote Control & Egress Engine<br/>Desktop/IME/Clipboard/Audio + Shell + Anti-SSRF"]
    end

    MUI --> MLC
    EXT <--> MLC
    MLC <-->|"Single-Port TLS 1.3 + HMAC-SHA256 + Yamux"| MUX
    MUX --- REG
    REG <-->|"Outbound TLS 1.3 + SHA-256 Pinning"| NSVC
    NUI -.->|"Hot-reloads node-config.json & reads state"| NSVC
    NSVC --- RCTL
```

---

## 2. Core Subsystems

| Subsystem | Package / Binary | Responsibility |
| :--- | :--- | :--- |
| **Shared Wire Protocol (`v2.0.0`)** | `pkg/protocol` | Binary stream framing (`WireVersion = 2`, `RMSH` handshake), Control WS schema, 6 multiplexed stream kinds (`TCP`, `UDP`, `Ping`, `MetaUpdate`, `CatalogSync`, `AppTunnel`), status codes (`StatusErrPrivateBlocked`, `StatusErrAppDenied`, etc.) |
| **Cryptography & Anti-Replay** | `pkg/crypto` | Mandatory TLS 1.3 (`MinVersion: tls.VersionTLS13`), persistent ECDSA P-256 relay identity (`relay.crt` / `relay.key`), constant-time SHA-256 certificate pinning, zero-plaintext HMAC-SHA256 handshakes (`RMSH-v2` / `RMSH-HTTP-v2`) with ±120s timestamp window and bounded `ReplayGuard` |
| **App Catalog & Remote Access Auth** | `pkg/appcatalog` | Built-in & custom application service catalog, 9-digit Device Code generation/normalization, cryptographically random 8-char Dynamic Passcode generator with mandatory rotation policies (`after_session`, `15m`, `1h`, `6h`, `24h`), end-to-end HMAC-SHA256 challenge-response (`RMSH-RC-AUTH-v1`), remote desktop/shell wire frames |
| **Anti-SSRF & Rate Limiting** | `pkg/netguard` | Remote DNS resolution + private/reserved CIDR blocking (`ResolveAndValidate` preventing DNS rebinding TOCTOU), per-channel token bucket bandwidth limiter |
| **Relay Server** | `internal/relay`, `cmd/relay-server` | Single-port TLS 1.3 multiplexer (`portmux.go`), per-IP brute-force `AuthGuard`, 32-shard FNV-1a 1,000+ node registry, Yamux data-plane zero-copy stream splicing, WebSocket delta-push control plane |
| **Independent Node Service** | `internal/agent`, `internal/service`, `cmd/node-service` | Pure-Go (`CGO_ENABLED=0`) headless daemon covering 18 OS/CPU targets; outbound NAT-traversing reverse tunnel; OS service integration (Windows SCM, macOS `launchd`, Linux `systemd`) + unprivileged user background mode; remote desktop capture, Unicode IME injection, bidirectional clipboard, zero-CGo WASAPI/PulseAudio loopback audio, remote shell, and instant encrypted `revoked` session teardown |
| **Decoupled Node Desktop UI** | `apps/node-ui` | Lightweight Wails v2 control panel (`RelayMesh-Node-UI`) with Simple/Expert modes, Device Code & rotating Dynamic Passcode card, authorization toggles, active-session red alert bar, and Emergency Disconnect; holds zero in-process tunnels so closing the window never drops connections |
| **Local Core Engine & Daemon** | `internal/localcore`, `cmd/local-daemon` | Dual-mode Local Proxy Gateway (Dedicated per-node ports `20001..29999` + Unified Auth-Routing port `1080`), SOCKS5h + HTTP CONNECT zero-DNS-leak proxy, fail-closed Global & Per-Node Kill Switch, authenticated `AppTunnel` client (Remote Desktop / Remote Shell / RDP / SSH / Plugins) |
| **Browser Isolation Component** | `internal/browser` | Hardened isolated Chromium/Edge launcher (`--user-data-dir`, `--host-resolver-rules` zero-DNS-leak, WebRTC disable prefs, dynamic MV3 channel badge extension, pure-Go Win32 window focus & tiling) |
| **Multi-App Runtime** | `internal/appruntime` | Dynamic App Registry (Browser, CLI, Python, Desktop EXE) with proxy injection modes (`browser`, `arg`, `env`, `unified`) and instance lifecycle tracking |
| **Extension & SDK Platform** | `internal/extensions`, `sdk/` | Loopback-only Local REST API v1 (`127.0.0.1:19800`, Bearer API key), WebSocket Event Bus, Declarative Module Manifests (`extensions/*.json`), Async Webhooks, OpenAPI 3.1 schema, zero-dependency TypeScript & Python SDKs |
| **Master Desktop & Mobile Shells** | `main.go`, `app.go`, `frontend/`, `mobile/` | Wails v2 native Master Console (`RelayMesh`) with Simple/Expert modes + native Android (`master-android`, `node-android`) and iOS (`master-ios`, `node-ios`) apps backed by `gomobile` cores (`mobile/mastercore`, `mobile/nodecore`) |

---

## 3. Protocol Flows

### 3.1 Single-Port Reverse Tunnel Registration (NAT Traversal)

1. Each remote machine runs `relaymesh-node-service` (either standalone, as an OS service, or supervised by `RelayMesh-Node-UI`):
   ```bash
   relaymesh-node-service \
     --relay relay.example.com:33000 \
     --token <CLUSTER_TOKEN> \
     --pin-sha256 <CERT_SHA256> \
     --name Workstation-01
   ```
2. The Node dials outbound over **TLS 1.3** to `:33000`, validates the Relay certificate against `--pin-sha256` (or system CA), and completes an anti-replay **HMAC-SHA256** `RMSH` handshake (the cluster token never travels in plaintext).
3. `portmux` on the Relay identifies the tunnel preface versus HTTPS/WSS control traffic on the same port `:33000` and promotes the connection into a `yamux.Server` session on the Node so the Relay can open multiplexed logical streams inward across NAT.
4. In-band control streams keep node metadata (`StreamKindMetaUpdate` for live exit IP, Device Code, and authorization toggles) and Master app catalogs (`StreamKindCatalogSync`) synchronized in real time.

### 3.2 Zero-Trust Remote Control (Desktop / Terminal / App Tunnels)

1. Remote Desktop and Remote Terminal are **default-deny** on every Node. Until the local operator enables the authorization switch, `StreamKindAppTunnel` requests are rejected with `StatusErrAppDenied`.
2. When authorized, Master initiates an `AppTunnel` stream to the target Node (by node ID or 9-digit Device Code).
3. Inside the encrypted Yamux stream, the Node sends a fresh cryptographic `nonce` (`auth_challenge`). Master computes `HMAC-SHA256("RMSH-RC-AUTH-v1|" + deviceCode + "|" + nonce)` keyed by the Node's rotating 8-character **Dynamic Passcode** and returns `auth_response`. The dynamic passcode never leaves the endpoints in plaintext.
4. After constant-time verification (`auth_ok`), the stream carries real-time JPEG frames, mouse/keyboard/IME Unicode events, bidirectional clipboard updates, and 24 kHz mono PCM loopback audio (or PTY shell streams).
5. If the Node user disables the authorization toggle or clicks **Emergency Disconnect**, `activeSessionRegistry.RevokeApp` immediately transmits an encrypted `revoked` frame, cancels contexts, closes Yamux streams, terminates child processes/audio/clipboard workers, and triggers instant screen wipe on Master.

### 3.3 Local Proxy Binding & Zero-Leak Egress

1. Local browsers or client tools connect to either a **Dedicated Local Port** (`socks5h://127.0.0.1:20001` / `http://127.0.0.1:20001`) or the **Unified Auth-Routing Port** (`socks5h://<nodeId>:<token>@127.0.0.1:1080`).
2. `LocalCore` extracts the raw target hostname (`SOCKS5h ATYP=0x03` or `HTTP CONNECT host:port`) **without local DNS resolution**, enforces Global & Per-Node **Kill Switch** (fail-closed, zero direct fallback), and opens a `StreamKindTCP` Yamux stream to the Relay.
3. The Relay validates the target `NodeID` in its 32-shard registry, opens a stream on the Node's reverse Yamux session, and zero-copy splices bytes bidirectionally with pooled 32 KB buffers.
4. The Node executes `netguard.ResolveAndValidate` (remote DNS + Anti-SSRF private CIDR block + pinned resolved IP dial against DNS rebinding), dials the public destination, and streams traffic back through the tunnel.

---

## 4. Extending RelayMesh with Future Features

RelayMesh exposes **four stable, decoupled integration interfaces** so external workflows (RPA automation, profile vaults, monitoring dashboards, AI agent orchestrators) never need to modify core tunnel code:

1. **Local Control REST API v1**: `http://127.0.0.1:19800/api/v1/*` (Bearer API key from `<DataDir>/api_key.txt`, OpenAPI 3.1 at `/api/v1/openapi.yaml`).
2. **Real-Time WebSocket Event Bus**: `ws://127.0.0.1:19800/api/v1/events/ws` (`node.online`, `node.offline`, `app.launched`, `app.stopped`, `channel.port_allocated`, `action.triggered`).
3. **Declarative Module Manifests**: Place JSON manifests in `<DataDir>/extensions/` (or register via API/UI) to mount **Sidebar UI Panels**, **Per-Node Context Actions**, and **Signed Event Webhooks**.
4. **Official Zero-Dependency SDKs**: See [sdk/README.md](../sdk/README.md), [sdk/typescript/relaymesh-sdk.ts](../sdk/typescript/relaymesh-sdk.ts), and [sdk/python/relaymesh_sdk.py](../sdk/python/relaymesh_sdk.py).
