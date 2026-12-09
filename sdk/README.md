# RelayMesh Extension & SDK Platform

RelayMesh provides **five stable, versioned integration paths** so external tools, scripts, AI agents, dashboards, and future user modules can plug directly into remote node channels without modifying core Go code.

---

## 1. Local Control REST API (`v1`)

The desktop client exposes a localhost-only HTTP API at **`http://127.0.0.1:19800/api/v1`** (auto-falls back to the next free localhost port if `19800` is occupied).

- **Authentication**: Bearer token persisted in `<dataDir>/api_key.txt` (rotatable at any time):
  ```http
  Authorization: Bearer rmk_xxxxxxxxxxxxxxxx
  ```
- **Unauthenticated discovery**:
  - `GET /api/v1/health` — liveness & protocol version
  - `GET /api/v1/openapi.yaml` — embedded OpenAPI 3.1 specification (single source of truth: `sdk/openapi.yaml`)
- **Core resources**:
  - Nodes & Channels: `GET/PATCH /api/v1/nodes/{id}`, `POST/DELETE /api/v1/nodes/{id}/port`, `POST /api/v1/nodes/{id}/probe`, `POST /api/v1/nodes/{id}/test`
  - Traffic Logs & Stats: `GET /api/v1/stats`, `GET /api/v1/logs`, `GET /api/v1/nodes/{id}/logs`
  - App Registry & Instances: `GET/POST/DELETE /api/v1/apps`, `GET /api/v1/instances`, `POST /api/v1/instances/launch`, `DELETE /api/v1/instances/{id}`
  - Extensions & Actions: `GET/POST/PATCH/DELETE /api/v1/extensions`, `POST /api/v1/extensions/{id}/actions/{actionId}`

### Quick cURL example
```bash
API_KEY=$(cat ./data/api_key.txt)
curl -H "Authorization: Bearer $API_KEY" http://127.0.0.1:19800/api/v1/nodes
```

---

## 2. Real-Time WebSocket Event Bus & Outbound Webhooks

Subscribe to live lifecycle events (`node.online`, `node.offline`, `app.launched`, `app.stopped`, `channel.port_allocated`, `channel.port_released`, `action.triggered`):

- **WebSocket stream**:
  ```
  ws://127.0.0.1:19800/api/v1/events/ws?api_key=<API_KEY>&replay=20&types=node.online,app.launched
  ```
- **Recent history ring buffer** (last 200 events):
  ```
  GET /api/v1/events/recent?limit=50&type=node.online
  ```
- **Outbound Webhooks**: Any enabled extension manifest declaring `webhookUrl` + `events` receives asynchronous, non-blocking HTTP `POST` JSON events signed with optional HMAC-SHA256 (`X-RelayMesh-Signature: sha256=...`).

---

## 3. Declarative Extension Manifests

Drop a JSON manifest into `<dataDir>/extensions/<id>.json` or `./extensions/<id>.json` (or register dynamically via `POST /api/v1/extensions`). See [`sdk/examples/sample-extension.json`](examples/sample-extension.json) for a full template supporting:

- **Sidebar Web Panels** (`panel: { title, icon, url }`)
- **Per-Node Context Actions** (`nodeActions` with `kind: "webhook" | "command" | "url"`), automatically receiving `{ nodeId, nodeName, exitIp, socksProxyUrl, httpProxyUrl, unifiedProxyUrl, localPort, apiBaseUrl }`
- **Event Subscriptions** (`events: ["node.online", "app.launched", ...]`)

---

## 4. Multi-App Runtime Registry

Register any browser, CLI, script runner, or desktop application template (`POST /api/v1/apps`) using placeholder expansion:

| Placeholder | Resolved Value |
|---|---|
| `{{PROXY_URL}}` | Dedicated node proxy URL (`socks5://127.0.0.1:<port>`) |
| `{{SOCKS_URL}}` | Remote-DNS SOCKS5h URL (`socks5h://127.0.0.1:<port>`) |
| `{{HTTP_PROXY_URL}}` | Local HTTP CONNECT URL (`http://127.0.0.1:<port>`) |
| `{{UNIFIED_PROXY_URL}}` | Unified multi-node router URL (`http://<nodeId>:x@127.0.0.1:<port>`) |
| `{{PORT}}` | Allocated local numeric port |
| `{{NODE_ID}}` / `{{NODE_NAME}}` / `{{EXIT_IP}}` | Selected remote node metadata (ID, display name, egress IP) |
| `{{PROFILE_DIR}}` / `{{START_URL}}` | Isolated per-node profile directory & optional startup URL |

---

## 5. Zero-Dependency MCP Server (`sdk/mcp`)

Connect AI agents and IDE copilots (**Claude Desktop**, **Claude Code**, **Cursor**, **Windsurf**, **Antigravity**) directly to your local RelayMesh Master instance over stdio JSON-RPC 2.0—zero `npm install` required (Node.js 18+ ESM):

```bash
node sdk/mcp/relaymesh-mcp.mjs
```

Exposes verified real-API tools (`relaymesh_health`, `relaymesh_list_nodes`, `relaymesh_get_proxy_endpoint`, `relaymesh_launch_isolated_browser`, `relaymesh_toggle_kill_switch`, `relaymesh_list_apps`) over localhost-only loopback control. See [`sdk/mcp/README.md`](mcp/README.md) for copy-paste client configs, security guarantees, and test instructions.

---

## Zero-Dependency SDKs

### TypeScript (`sdk/typescript/relaymesh-sdk.ts`)
```ts
import { RelayMeshClient } from './typescript/relaymesh-sdk';

const client = new RelayMeshClient({ apiKey: process.env.RELAYMESH_API_KEY! });
const nodes = await client.listNodes({ status: 'online' });
const port = await client.allocateNodePort(nodes[0].id);
console.log('Dedicated SOCKS5:', port.socksProxyUrl);

const sub = client.onEvent((evt) => console.log('[event]', evt.type, evt.nodeId), {
  replay: 10,
});
```

### Python (`sdk/python/relaymesh_sdk.py`)
```python
from relaymesh_sdk import RelayMeshClient

client = RelayMeshClient.from_key_file("./data/api_key.txt")
nodes = client.list_nodes(status="online")

with client.channel_proxy(nodes[0]["id"]) as proxy:
    opener = proxy.urllib_opener()
    print(opener.open("https://ipinfo.io/json", timeout=15).read().decode())
```
