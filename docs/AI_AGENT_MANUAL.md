# RelayMesh AI Agent Operational Manual (Machine-Readable Specification)

> **Audience**: Autonomous AI Agents, LLM Copilots, MCP Tools, Orchestration Scripts, and Coding Assistants operating or integrating with **RelayMesh**.  
> **Protocol Version**: `2.0.0` | **Local Control API**: `v1` | **Architecture**: Zero-Electron Pure-Go + Wails v2 Native Desktop & Decoupled Node Service  
> **Human Illustrated Guide**: [USER_MANUAL.md](./USER_MANUAL.md) | **Architecture**: [ARCHITECTURE.md](./ARCHITECTURE.md) | **OpenAPI Schema**: [../sdk/openapi.yaml](../sdk/openapi.yaml)

---

## 1. System Identity & Core Invariants (MUST READ FIRST)

RelayMesh v2.0 is a distributed zero-trust remote control, multi-exit reverse-tunnel proxy, and multi-application orchestration platform managing **100 to 1,000+ remote nodes** behind NAT through a single-port **TLS 1.3 + Yamux** Relay Server (`:33000`).

RelayMesh ships as **two strictly separated suites**:
- **Master & Relay Suite**: Master Console (`RelayMesh`), Headless Local Daemon (`relaymesh-local-daemon`), Relay Server (`relaymesh-relay-server`), plus Master Mobile (`mobile/master-*`).
- **Node Suite**: Independent Headless Node Service (`relaymesh-node-service`) + Decoupled Node Desktop UI (`RelayMesh-Node-UI` under `apps/node-ui`), plus Node Mobile (`mobile/node-*`).

### Non-Negotiable Operational Invariants
1. **No Local Direct Fallback (Kill Switch Guarantee)**:
   - When `globalKillSwitch == true`, `node.killSwitch == true`, or `node.status != "online"`, the local proxy gateway MUST reject traffic (SOCKS5 `0x04` / HTTP `503`) and sever active streams. Never attempt to bypass this by falling back to direct local HTTP requests when a task requires remote egress.
2. **Zero DNS Leak Rule**:
   - Always route proxy traffic using **`socks5h://`** (remote hostname resolution, RFC 1928 `ATYP=0x03`) or **`http://` CONNECT with hostname**, NEVER `socks5://` with client-side DNS resolution.
3. **Dual Proxy Modes — Choose Correctly**:
   - **High-Concurrency / Scripted / >30 Channels**: ALWAYS prefer the **Unified Auth-Routing Proxy** (`127.0.0.1:<unifiedProxyPort>`, default `1080`) using credentials `<nodeId>:<token>` (`socks5h://<nodeId>:<token>@127.0.0.1:1080` or `http://<nodeId>:<token>@127.0.0.1:1080`). Do NOT allocate 1,000 dedicated ports unless explicitly required.
   - **Browser Windows / Auth-Free Desktop Apps**: Allocate a **Dedicated Local Port** via `POST /api/v1/nodes/{id}/port` (binds `127.0.0.1:20001..29999`, supports no-auth SOCKS5h + HTTP + HTTP CONNECT on the same port).
4. **Simulated vs Real Nodes**:
   - Inspect `node.simulated` (`boolean`). `simulated: true` nodes are local benchmark/UI virtual nodes; for real remote-computer egress tasks, ALWAYS filter `node.simulated === false && node.status === "online"`.
5. **Anti-SSRF Guard on Remote Nodes**:
   - `relaymesh-node-service` blocks private/LAN targets (`0.0.0.0/8`, `10.0.0.0/8`, `100.64.0.0/10`, `127.0.0.0/8`, `169.254.0.0/16`, `172.16.0.0/12`, `192.0.0.0/24`, `192.168.0.0/16`, `198.18.0.0/15`, `224.0.0.0/4`, `240.0.0.0/4`, `::/128`, `::1/128`, `fc00::/7`, `fe80::/10`, `ff00::/8`) by default (`StatusErrPrivateBlocked`). Do NOT assume remote LAN hosts are reachable unless the operator explicitly launched the node with `--allow-private`.
6. **Zero-Trust Remote Control (Default-Deny + Rotating Passcode)**:
   - Built-in Remote Desktop (`builtin-remote-desktop`) and Remote Terminal (`builtin-remote-shell`) are **default-deny** (`StatusErrAppDenied = 8`) until explicitly enabled on the Node.
   - Sessions authenticate end-to-end inside the encrypted Yamux stream via **HMAC-SHA256** using the Node's 9-digit **Device Code** and its mandatory auto-rotating 8-character **Dynamic Passcode** (`after_session` | `15m` | `1h` | `6h` | `24h`). Permanent static passcodes are forbidden, and 5 failed attempts trigger forced passcode rotation plus a 60-second lockout.
   - If the Node revokes authorization or triggers Emergency Disconnect, it sends an encrypted `revoked` frame and tears down the stream immediately. Never auto-retry a revoked session without explicit user confirmation.

---

## 2. Deterministic Bootstrap & Endpoint Discovery

Before calling any RelayMesh API, an AI Agent should discover runtime configuration deterministically:

| Parameter | Default / Discovery Path | Notes |
| :--- | :--- | :--- |
| **Master Data Directory** | `$RELAYMESH_DATA_DIR` else `%APPDATA%\RelayMesh` (Windows) / `~/.config/RelayMesh` (Linux) / `~/Library/Application Support/RelayMesh` (macOS) | Stores persistent Master state & API key |
| **Node Config Directory** | `%APPDATA%\RelayMeshNode` (Windows) / `~/.config/RelayMeshNode` (Linux) / `~/Library/Application Support/RelayMeshNode` (macOS) | Stores `node-config.json`, runtime state & service logs |
| **Bearer API Key** | Read & trim `<MasterDataDir>/api_key.txt` (prefix `rmk_...`) | Required in `Authorization: Bearer <API_KEY>` (or `?api_key=<API_KEY>` for WebSocket) |
| **Local Control REST API** | `http://127.0.0.1:19800/api/v1` (auto-fallback if busy) | Probe `GET /api/v1/health` (no auth required) |
| **OpenAPI 3.1 Spec** | `GET http://127.0.0.1:19800/api/v1/openapi.yaml` | Machine-readable schema, also at `sdk/openapi.yaml` |
| **Real-Time Event Bus (WS)** | `ws://127.0.0.1:19800/api/v1/events/ws?api_key=<KEY>` | Streams JSON `ExtensionEvent` frames |
| **Unified Proxy Gateway** | `127.0.0.1:<stats.unifiedProxyPort>` (default `1080`) | Retrieve exact bound port via `GET /api/v1/stats` |
| **Declarative Extensions Dir** | `<MasterDataDir>/extensions/*.json` and `./extensions/*.json` | Drop JSON manifests to mount UI panels, node actions, webhooks |

### Quick Readiness Check (Zero-Side-Effect)
```bash
# 1. Verify Master Console or local-daemon is running (no auth needed)
curl -sf http://127.0.0.1:19800/api/v1/health

# 2. Fetch cluster stats (auth required)
curl -sf -H "Authorization: Bearer $RELAYMESH_API_KEY" http://127.0.0.1:19800/api/v1/stats
```

---

## 3. Complete Local Control API v1 Contract

All authenticated endpoints require `Authorization: Bearer <API_KEY>` and return JSON (`Content-Type: application/json`).

### 3.1 Cluster & Nodes (Channels)

| Method & Path | Purpose | Request Body / Query | Key Response Fields |
| :--- | :--- | :--- | :--- |
| `GET /api/v1/health` | Health probe (no auth) | — | `{ status, apiVersion, protocolVersion, uptimeSec }` |
| `GET /api/v1/openapi.yaml` | OpenAPI 3.1 spec (no auth) | — | YAML document |
| `GET /api/v1/stats` | Global cluster telemetry | — | `{ totalNodes, onlineNodes, offlineNodes, simulatedNodes, unifiedProxyPort, extensionApiPort, globalKillSwitch, relayConnected, runningApps, totalRxBps, totalTxBps, avgRttMs }` |
| `GET /api/v1/nodes` | List all nodes (up to 1,000+) | Optional `?status=online&group=...&tag=...&realOnly=true` | `NodeInfo[]` |
| `GET /api/v1/nodes/{id}` | Get single node state | — | `NodeInfo` |
| `PATCH /api/v1/nodes/{id}` | Update local channel overrides | `{ alias?, group?, tags?, notes?, killSwitch?, bandwidthLimitKbps?, localPort? }` | Updated `NodeInfo` |
| `POST /api/v1/nodes/{id}/port` | Allocate dedicated local proxy port | `{ preferredPort?: number }` (0 = auto) | `{ nodeId, localPort, proxyUrl, socksProxyUrl, httpProxyUrl, unifiedProxyUrl }` |
| `DELETE /api/v1/nodes/{id}/port` | Release dedicated local port | — | `{ ok: true }` |
| `POST /api/v1/nodes/{id}/probe` | Measure live tunnel RTT | — | `{ nodeId, reachable, rttMs, error? }` |
| `POST /api/v1/nodes/{id}/test` | End-to-end HTTP test via remote exit | `{ targetUrl: "https://httpbin.org/ip" }` | `{ nodeId, ok, exitIp, statusCode, latencyMs, targetUrl, error? }` |
| `GET /api/v1/nodes/{id}/logs` | Per-node stream audit log | `?limit=50` | `StreamLogEntry[]` |
| `GET /api/v1/logs` | Global stream audit log | `?limit=100` | `StreamLogEntry[]` |

### 3.2 Multi-App Registry & Isolated Instances

| Method & Path | Purpose | Request Body | Key Response Fields |
| :--- | :--- | :--- | :--- |
| `GET /api/v1/apps` | List registered app templates | — | `AppTemplate[]` (built-ins: `builtin-browser`, `builtin-edge-browser`, `builtin-proxy-terminal`, `builtin-curl-check`, `builtin-python-runner`) |
| `POST /api/v1/apps` | Create or update custom app template | `AppTemplate` JSON (see Section 4.3) | Saved `AppTemplate` |
| `DELETE /api/v1/apps/{id}` | Delete user-created app template | — | `{ ok: true }` (cannot delete `builtin: true`) |
| `GET /api/v1/instances` | List running/stopped app instances | — | `AppInstance[]` |
| `POST /api/v1/instances/launch` | Launch app bound to specific node | `{ appId, nodeId, startUrl?, extraArgs? }` | `AppInstance` (`instanceId, pid, localPort, proxyUrl, httpProxyUrl, profileDir, status`) |
| `DELETE /api/v1/instances/{id}` | Terminate running app instance | — | `{ ok: true }` |

### 3.3 Extensions, Webhooks & Real-Time Event Bus

| Method & Path | Purpose | Request Body / Query | Key Response Fields |
| :--- | :--- | :--- | :--- |
| `GET /api/v1/extensions` | List installed extension manifests | — | `ExtensionManifest[]` |
| `POST /api/v1/extensions` | Register or update extension module | `ExtensionManifest` JSON (see Section 4.4) | Saved `ExtensionManifest` |
| `PATCH /api/v1/extensions/{id}` | Enable/disable or patch extension | `{ enabled?, webhookUrl?, events?, settings? }` | Updated `ExtensionManifest` |
| `DELETE /api/v1/extensions/{id}` | Remove extension manifest | — | `{ ok: true }` |
| `POST /api/v1/extensions/{id}/actions/{actionId}` | Invoke extension's per-node action | `{ nodeId, params? }` | `{ ok, statusCode, output, data, durationMs, error? }` |
| `GET /api/v1/events/recent` | Query recent event ring buffer | `?limit=50&type=node.online` | `ExtensionEvent[]` |
| `WS /api/v1/events/ws` | Real-time event subscription | `?api_key=<KEY>&types=node.online,node.offline` | Stream of `ExtensionEvent` JSON objects |

#### Standard Event Types
`node.online` · `node.offline` · `app.launched` · `app.stopped` · `channel.port_allocated` · `channel.port_released` · `action.triggered` · `extension.installed` · `extension.updated` · `extension.removed`

---

## 4. Canonical AI Agent Workflows (Executable SOPs)

### SOP 1: Select Fastest Real Exit Node in Target Region & Route HTTP Traffic (Python SDK)

Use [sdk/python/relaymesh_sdk.py](../sdk/python/relaymesh_sdk.py) (zero external dependencies):

```python
import urllib.request
from sdk.python.relaymesh_sdk import RelayMeshClient

client = RelayMeshClient.from_local_config()  # auto-reads <DataDir>/api_key.txt

# 1. Select best REAL online node in Tokyo (never accidentally pick simulated nodes)
nodes = [
    n for n in client.list_nodes()
    if n["status"] == "online" and not n["simulated"] and not n["killSwitch"]
    and "Tokyo" in (n.get("city", "") + n.get("group", "") + n.get("name", ""))
]
best = min(nodes, key=lambda n: n.get("rttMs", 9999))

# 2. Verify live egress before running workload
check = client.test_channel(best["id"], "https://httpbin.org/ip")
assert check["ok"], f"Channel unhealthy: {check}"

# 3. Context manager auto-allocates dedicated port (or reuses existing) and releases on exit
with client.channel_proxy(best["id"], auto_release=True) as proxy:
    opener = urllib.request.build_opener(
        urllib.request.ProxyHandler({"http": proxy["httpProxyUrl"], "https": proxy["httpProxyUrl"]})
    )
    body = opener.open("https://httpbin.org/ip", timeout=15).read().decode()
    print(f"Routed via {best['id']} ({best['exitIp']}): {body}")
```

### SOP 2: Open Isolated Anti-Leak Browser Windows Across Multiple Remote Nodes (TypeScript SDK)

Use [sdk/typescript/relaymesh-sdk.ts](../sdk/typescript/relaymesh-sdk.ts):

```ts
import { RelayMeshClient } from './sdk/typescript/relaymesh-sdk';

const client = new RelayMeshClient({
  baseUrl: 'http://127.0.0.1:19800/api/v1',
  apiKey: process.env.RELAYMESH_API_KEY!,
});

const realOnline = (await client.listNodes()).filter(
  (n) => n.status === 'online' && !n.simulated && !n.killSwitch,
);

// Launch isolated Chromium windows (auto-allocates ports, zero DNS/WebRTC leak, isolated UserDataDir)
for (const node of realOnline.slice(0, 3)) {
  const inst = await client.launchInstance({
    appId: 'builtin-browser',
    nodeId: node.id,
    startUrl: 'https://ipinfo.io/json',
  });
  console.log(`Launched PID=${inst.pid} on ${node.id} via ${inst.proxyUrl}`);
}
```

### SOP 3: Register a Custom Client Application Dynamically

Send `POST /api/v1/apps` with supported placeholders:
`{{PROXY_URL}}`, `{{SOCKS_URL}}`, `{{HTTP_PROXY_URL}}`, `{{PORT}}`, `{{UNIFIED_PROXY_URL}}`, `{{NODE_ID}}`, `{{NODE_NAME}}`, `{{EXIT_IP}}`, `{{PROFILE_DIR}}`, `{{START_URL}}`.

```json
{
  "id": "app-custom-playwright",
  "name": "Playwright Worker",
  "category": "script",
  "icon": "terminal",
  "description": "Runs isolated Playwright worker through assigned RelayMesh exit node",
  "executable": "python",
  "argsTemplate": ["worker.py", "--proxy", "{{SOCKS_URL}}", "--profile", "{{PROFILE_DIR}}", "--url", "{{START_URL}}"],
  "envTemplate": {
    "ALL_PROXY": "{{SOCKS_URL}}",
    "HTTP_PROXY": "{{HTTP_PROXY_URL}}",
    "HTTPS_PROXY": "{{HTTP_PROXY_URL}}",
    "RELAYMESH_NODE_ID": "{{NODE_ID}}"
  },
  "adapterMode": "arg",
  "isolatedProfile": true
}
```

### SOP 4: Plug a New Standalone Feature Module into RelayMesh (Zero Core Code Changes)

Register via `POST /api/v1/extensions` or write `<DataDir>/extensions/<id>.json`:

```json
{
  "id": "ext-my-new-feature",
  "name": "My Feature Module",
  "version": "1.0.0",
  "description": "Independent microservice plugged into RelayMesh sidebar, node actions, and event bus",
  "enabled": true,
  "baseUrl": "http://127.0.0.1:21000",
  "webhookUrl": "http://127.0.0.1:21000/hooks/relaymesh",
  "webhookSecret": "example-hmac-secret-replace-me",
  "panel": {
    "title": "My Feature",
    "icon": "sparkles",
    "url": "http://127.0.0.1:21000/ui"
  },
  "events": ["node.online", "node.offline", "app.launched"],
  "nodeActions": [
    {
      "id": "run-task",
      "label": "Run Feature Task",
      "kind": "webhook",
      "endpoint": "http://127.0.0.1:21000/api/run",
      "method": "POST"
    }
  ]
}
```
When invoked, RelayMesh sends `POST http://127.0.0.1:21000/api/run` with JSON context:
```json
{
  "nodeId": "node-cloud-01",
  "nodeName": "Cloud-Node-01",
  "exitIp": "203.0.113.10",
  "socksProxyUrl": "socks5h://127.0.0.1:20001",
  "httpProxyUrl": "http://127.0.0.1:20001",
  "unifiedProxyUrl": "http://node-cloud-01:x@127.0.0.1:1080",
  "localPort": 20001,
  "apiBaseUrl": "http://127.0.0.1:19800/api/v1"
}
```

---

## 5. CLI Reference (v2.0 Headless / Automation Operations)

| Binary | Package | Essential Flags | Purpose |
| :--- | :--- | :--- | :--- |
| `relaymesh-relay-server` | `./cmd/relay-server` | `--tunnel-addr :33000 [--control-addr :33000] --token <CLUSTER_TOKEN> --data-dir ./data --cert-cn relay.example.com [--max-nodes 1200] [--cert f --key f]` | Run single-port TLS 1.3 Relay Server (Control + Data Plane) |
| `relaymesh-node-service` | `./cmd/node-service` | `--relay relay.example.com:33000 --token <CLUSTER_TOKEN> [--pin-sha256 <CERT_SHA256>] [--config node-config.json] [--id ID] [--name Workstation-01] [--device-code 482917365] [--passcode-policy 1h] [--region R] [--tags a,b] [--bandwidth-kbps N] [--max-streams N] [--allow-private] [--install-service \| --uninstall-service \| --start-service \| --stop-service \| --background \| --status]` | Run independent headless RelayMesh Node background service (18 OS/CPU targets, penetrates NAT) |
| `relaymesh-local-daemon` | `./cmd/local-daemon` | `--relay relay.example.com:33000 [--control relay.example.com:33000] --token <CLUSTER_TOKEN> [--pin-sha256 <CERT_SHA256>] --proxy-port 1080 [--port-start 20001 --port-end 29999] [--data-dir ./data/local-daemon]` | Run headless local proxy gateway without desktop GUI |

### Verification & Race Test Suite
```bash
go vet ./...
go test -race -count=1 -timeout 90s ./pkg/... ./internal/... ./mobile/... ./sdk/...
```

---

## 6. Deterministic Error & Recovery Decision Matrix

| Failure Signal | Root Cause | Exact AI Recovery Action |
| :--- | :--- | :--- |
| `HTTP 401 Unauthorized` on `/api/v1/*` | Missing or rotated API key | Re-read `<MasterDataDir>/api_key.txt` and retry once |
| `Connection refused` on `127.0.0.1:19800` | Master Console / API server not running or bound to fallback port | Launch `dist/master/RelayMesh.exe` (or `relaymesh-local-daemon`); check if user configured an alternate port |
| Proxy returns `HTTP 503` or SOCKS5 `0x04 Host Unreachable` | Target node is `offline` or blocked by Kill Switch | Query `GET /api/v1/nodes`, pick another `status == "online" && !killSwitch` node. **NEVER fall back to direct non-proxied request** |
| Stream error `target private address blocked by exit guard` (`StatusErrPrivateBlocked = 3`) | Remote Anti-SSRF blocked RFC 1918 / loopback / reserved destination | Verify destination hostname resolves to a public IP; do not retry private targets unless the operator explicitly enabled `--allow-private` on that node |
| Stream error `application connection denied by exit node policy` (`StatusErrAppDenied = 8`) | Remote Desktop / Shell / App Tunnel toggle is OFF on the Node | Inform the operator to enable the corresponding capability switch in `RelayMesh-Node-UI` (or `node-config.json`); never attempt bypass |
| Remote control stream receives `revoked` frame | Node user revoked permission or clicked Emergency Disconnect | Immediately clear session state and notify the user; do not auto-reconnect without user re-authorization |
| `POST /api/v1/instances/launch` fails with `no browser detected` | Chromium/Chrome/Edge not at standard path | Call `GET /api/v1/apps`, configure explicit `executable` path on custom browser template via `POST /api/v1/apps` |
| `DELETE /api/v1/apps/{id}` returns `400/403` | Attempted deletion of `builtin: true` app | Built-in templates can be edited via `POST /api/v1/apps`, not deleted |

---

## 7. Key Source Files Map (For Coding Agents Extending the Codebase)

- **Wire Protocol & App Catalog**: `pkg/protocol/version.go`, `pkg/protocol/wire.go`, `pkg/protocol/control.go`, `pkg/appcatalog/catalog.go`, `pkg/appcatalog/access_code.go`, `pkg/appcatalog/remote_proto.go`
- **TLS 1.3 & Anti-Replay Auth**: `pkg/crypto/tls.go`, `pkg/crypto/auth.go`
- **Anti-SSRF & Rate Limiting**: `pkg/netguard/filter.go`, `pkg/netguard/ratelimit.go`
- **Relay Server (Suite A)**: `cmd/relay-server/main.go`, `internal/relay/server.go`, `internal/relay/portmux.go`, `internal/relay/authguard.go`, `internal/relay/controller.go`, `internal/relay/dataplane.go`
- **Independent Node Service (Suite B)**: `cmd/node-service/main.go`, `internal/agent/client.go`, `internal/agent/forwarder.go`, `internal/agent/remote_auth.go`, `internal/agent/remote_desktop_windows.go`, `internal/agent/remote_desktop_other.go`, `internal/agent/remote_shell.go`, `internal/agent/audio_windows.go`, `internal/agent/clipboard_windows.go`, `internal/service/manager.go`
- **Decoupled Node Desktop UI (Suite B)**: `apps/node-ui/main.go`, `apps/node-ui/app.go`, `apps/node-ui/frontend/`
- **Local Core Engine & Daemon (Suite A)**: `cmd/local-daemon/main.go`, `internal/localcore/engine.go`, `internal/localcore/proxy_gateway.go`, `internal/localcore/tunnel_client.go`, `internal/localcore/apptunnel.go`
- **Browser Anti-Leak & Window Control**: `internal/browser/antileak.go`, `internal/browser/badge_ext.go`, `internal/browser/launcher.go`, `internal/browser/window_mgr_windows.go`
- **Multi-App Registry & Launcher**: `internal/appruntime/templates.go`, `internal/appruntime/registry.go`, `internal/appruntime/launcher.go`
- **Extension REST/WS API & Webhooks**: `internal/extensions/api_server.go`, `internal/extensions/manifest.go`, `internal/extensions/webhook.go`, `internal/extensions/hook_bus.go`
- **Master Desktop & Mobile Shells**: `main.go`, `app.go`, `frontend/`, `mobile/mastercore/`, `mobile/master-android/`, `mobile/master-ios/`, `mobile/nodecore/`, `mobile/node-android/`, `mobile/node-ios/`
- **Dual-Suite Build & Release Automation**: `scripts/build-master.ps1`, `scripts/build-node.ps1`, `.github/workflows/ci.yml`, `.github/workflows/release-master.yml`, `.github/workflows/release-node.yml`
