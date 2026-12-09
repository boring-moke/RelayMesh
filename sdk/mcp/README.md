# RelayMesh Zero-Dependency MCP Server (`relaymesh-mcp`)

> **English & 中文双语说明** · Official Repository: [`boring-moke/RelayMesh`](https://github.com/boring-moke/RelayMesh)  
> **Transport**: MCP stdio JSON-RPC 2.0 (`2024-11-05` & `2025-03-26`, newline-delimited JSON + `Content-Length` compatible)  
> **Runtime**: Node.js 18+ ESM · **Zero dependencies (`npm install` NOT required)**

A lightweight, single-file Model Context Protocol (MCP) server that bridges AI Agents and coding assistants directly to the **RelayMesh v2.0.0 Local Control API (`v1`)** on `127.0.0.1:19800`.

轻量级单文件零依赖 MCP 服务器，无需 `npm install`，通过标准 stdio JSON-RPC 2.0 协议让 AI Agent 与主流编码助手直接安全调用本机 **RelayMesh v2.0.0 Local Control API (`v1`)**。

---

## Quick Start / 快速开始

1. Start **RelayMesh Master Desktop** (`RelayMesh`) or the headless daemon (`relaymesh-local-daemon`) so the Local Control API is listening on `http://127.0.0.1:19800`.
2. Run directly with Node.js 18+ (no packages to install):

```bash
node sdk/mcp/relaymesh-mcp.mjs
```

By default, `relaymesh-mcp.mjs` automatically reads the local Bearer key from `<MasterDataDir>/api_key.txt` (and transparently re-reads it once if you rotate the key). You can also set `RELAYMESH_API_TOKEN` explicitly.

默认会自动读取 `<MasterDataDir>/api_key.txt` 中的本机 Bearer 密钥（密钥轮换后触发 401 时会自动重读并重试一次），也支持通过环境变量 `RELAYMESH_API_TOKEN` 显式指定。

---

## Exposed MCP Tools / 内置工具清单

All tools map 1-to-1 to verified endpoints in `internal/extensions/api_server.go`:

| Tool / 工具名 | Purpose / 功能说明 | Verified Local Control API Endpoints | Key Arguments |
| :--- | :--- | :--- | :--- |
| `relaymesh_health` | Check Master Local Core health, Relay TLS 1.3 connection state, cluster counters, unified proxy port, and version / 检查本地核心健康状态、中继 TLS 1.3 连接与版本 | `GET /api/v1/health`, `GET /api/v1/stats` | *(none)* |
| `relaymesh_list_nodes` | List fleet exit nodes with ID, name, region, exit IP, latency (`rttMs`), dedicated port, Zero-Trust capabilities (`allowedApps`/`appPolicies`), `killSwitch`, and `simulated` flag / 查询节点列表与能力状态 | `GET /api/v1/nodes` | `status?`, `group?`, `tag?`, `q?`, `realOnly?` |
| `relaymesh_get_proxy_endpoint` | Return ready-to-use zero-DNS-leak `socks5h://` and `http://` proxy URLs (dedicated port or unified auth-routing port) for Playwright/curl/agents / 获取零 DNS 泄漏的专属或统一代理地址 | `GET /api/v1/nodes/{id}`, `GET /api/v1/stats`, `POST /api/v1/nodes/{id}/port` | `nodeId` *(required)*, `mode?` (`"dedicated"` \| `"unified"`), `preferredPort?` |
| `relaymesh_launch_isolated_browser` | Launch an isolated anti-leak browser window (separate profile, WebRTC protection, remote DNS, node badge) bound to `nodeId` / 启动绑定至指定节点的防泄漏隔离浏览器 | `POST /api/v1/instances/launch` | `nodeId` *(required)*, `appId?` (default `"builtin-browser"`), `startUrl?`, `extraArgs?` |
| `relaymesh_toggle_kill_switch` | Inspect or toggle the fail-closed Kill Switch (omit `enabled` to inspect; pass `enabled: true\|false` to block/release fleet-wide or per-node and sever active streams) / 查看或触发 Fail-Closed 熔断开关 | `GET /api/v1/stats`, `GET /api/v1/nodes`, `GET /api/v1/nodes/{id}`, `PATCH /api/v1/nodes/{id}` | `enabled?` (`boolean`), `nodeId?` |
| `relaymesh_list_apps` | List built-in & custom launchable app templates, server-synced remote App Catalog services, and installed extensions / 列出内置与自定义应用模板、远程应用目录与扩展插件 | `GET /api/v1/apps`, `GET /api/v1/catalog/apps`, `GET /api/v1/extensions` | `category?`, `includeCatalog?`, `includeExtensions?` |

---

## Configuration / 环境变量配置

| Environment Variable | Default | Description / 说明 |
| :--- | :--- | :--- |
| `RELAYMESH_API_BASE` | `http://127.0.0.1:19800` | Local Control API base URL (accepts with or without `/api/v1` suffix) / 本地控制 API 地址 |
| `RELAYMESH_API_TOKEN` | *(auto from `api_key.txt`)* | Optional Bearer API token (`rmk_...`; also recognizes `RELAYMESH_API_KEY`) / 本地 Bearer 密钥 |
| `RELAYMESH_DATA_DIR` | OS config dir (`%APPDATA%\RelayMesh`, `~/.config/RelayMesh`, `~/Library/Application Support/RelayMesh`) | Override directory containing `api_key.txt` / 自定义数据目录 |
| `RELAYMESH_API_TIMEOUT_MS` | `15000` | Per-request HTTP timeout in milliseconds / 单次请求超时（毫秒） |
| `RELAYMESH_MCP_DEBUG` | `0` | Set to `1` for diagnostic logs on `stderr` only (never touches `stdout`) / 设为 `1` 时仅向 `stderr` 输出调试日志 |

---

## Client Setup Snippets / 主流 MCP 客户端接入配置

Replace `/path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs` with your local absolute path (e.g. `C:/RelayMesh/sdk/mcp/relaymesh-mcp.mjs` on Windows). Omit `RELAYMESH_API_TOKEN` if you prefer automatic `<MasterDataDir>/api_key.txt` discovery.

将下方 `/path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs` 替换为你的本地绝对路径；若希望自动读取本机 `api_key.txt`，可省略 `RELAYMESH_API_TOKEN`。

### 1. Claude Desktop

Edit `claude_desktop_config.json` (`%APPDATA%\Claude\claude_desktop_config.json` on Windows, `~/Library/Application Support/Claude/claude_desktop_config.json` on macOS):

```json
{
  "mcpServers": {
    "relaymesh": {
      "command": "node",
      "args": ["/path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs"],
      "env": {
        "RELAYMESH_API_BASE": "http://127.0.0.1:19800",
        "RELAYMESH_API_TOKEN": "rmk_replace_with_your_local_api_key"
      }
    }
  }
}
```

### 2. Claude Code

Add via CLI (recommended):

```bash
claude mcp add relaymesh -- node /path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs
```

Or drop into project `.mcp.json`:

```json
{
  "mcpServers": {
    "relaymesh": {
      "command": "node",
      "args": ["/path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs"],
      "env": {
        "RELAYMESH_API_BASE": "http://127.0.0.1:19800"
      }
    }
  }
}
```

### 3. Cursor

Edit `.cursor/mcp.json` (project) or `~/.cursor/mcp.json` (global):

```json
{
  "mcpServers": {
    "relaymesh": {
      "command": "node",
      "args": ["/path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs"],
      "env": {
        "RELAYMESH_API_BASE": "http://127.0.0.1:19800",
        "RELAYMESH_API_TOKEN": "rmk_replace_with_your_local_api_key"
      }
    }
  }
}
```

### 4. Windsurf

Edit `~/.codeium/windsurf/mcp_config.json`:

```json
{
  "mcpServers": {
    "relaymesh": {
      "command": "node",
      "args": ["/path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs"],
      "env": {
        "RELAYMESH_API_BASE": "http://127.0.0.1:19800",
        "RELAYMESH_API_TOKEN": "rmk_replace_with_your_local_api_key"
      }
    }
  }
}
```

### 5. Antigravity

Add to your Antigravity `mcp_config.json`:

```json
{
  "mcpServers": {
    "relaymesh": {
      "command": "node",
      "args": ["/path/to/RelayMesh/sdk/mcp/relaymesh-mcp.mjs"],
      "env": {
        "RELAYMESH_API_BASE": "http://127.0.0.1:19800",
        "RELAYMESH_API_TOKEN": "rmk_replace_with_your_local_api_key"
      }
    }
  }
}
```

---

## Security & Zero-Trust Guarantees / 安全与零信任说明

- **Localhost-Only Control Loopback / 仅限本机回环控制**：Defaults strictly to `http://127.0.0.1:19800`. The RelayMesh Local Control API enforces strict loopback CORS origin validation and constant-time Bearer token verification.
- **Zero Plaintext Credential Logging / 零明文密钥日志**：`RELAYMESH_API_TOKEN` is never printed to `stdout`, `stderr`, or tool error payloads. `stdout` is strictly reserved for JSON-RPC 2.0 protocol frames.
- **Zero DNS Leak & Fail-Closed Routing / 零 DNS 泄漏与熔断保护**：`relaymesh_get_proxy_endpoint` normalizes SOCKS5 endpoints to `socks5h://` (remote DNS resolution via RFC 1928 `ATYP=0x03`) and surfaces explicit warnings when a node is offline or blocked by the Kill Switch—agents must never fall back to direct local egress.
- **Node-Side Zero-Trust Boundaries / 严格遵循节点侧零信任边界**：The MCP server cannot bypass remote node defenses: Anti-SSRF private-network blocking (`StatusErrPrivateBlocked`), default-deny Remote Desktop / Remote Shell policies (`StatusErrAppDenied`), rotating dynamic passcodes, and instant Node-side revocation remain enforced end-to-end by `relaymesh-node-service`.

---

## Automated Tests / 自动化测试

Run the built-in zero-dependency test suite (`node:test` + local mock RelayMesh `/api/v1/*` server + child-process stdio E2E):

```bash
node --test sdk/mcp/relaymesh-mcp.test.mjs
```
