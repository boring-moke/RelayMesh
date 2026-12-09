#!/usr/bin/env node
/**
 * RelayMesh v2.0.0 — Zero-Dependency MCP Server (stdio JSON-RPC 2.0)
 *
 * Exposes verified RelayMesh Local Control API v1 capabilities to AI Agents and
 * MCP clients (Claude Desktop, Claude Code, Cursor, Windsurf, Antigravity)
 * using only built-in Node.js 18+ APIs (zero npm dependencies).
 *
 * Environment variables:
 *   RELAYMESH_API_BASE        Local Control API origin (default: http://127.0.0.1:19800)
 *   RELAYMESH_API_TOKEN       Bearer API token (falls back to RELAYMESH_API_KEY or <MasterDataDir>/api_key.txt)
 *   RELAYMESH_DATA_DIR        Optional override for Master data directory containing api_key.txt
 *   RELAYMESH_API_TIMEOUT_MS  HTTP request timeout in ms (default: 15000)
 *   RELAYMESH_MCP_DEBUG       Set to "1" to log diagnostic messages to stderr (NEVER stdout)
 */

import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import process from 'node:process';
import { fileURLToPath } from 'node:url';

export const SERVER_NAME = 'relaymesh-mcp';
export const SERVER_VERSION = '2.0.0';
export const DEFAULT_API_BASE = 'http://127.0.0.1:19800';
export const DEFAULT_TIMEOUT_MS = 15_000;
export const SUPPORTED_PROTOCOL_VERSIONS = ['2025-03-26', '2024-11-05'];

const MAX_BUFFER_BYTES = 16 * 1024 * 1024; // 16 MiB defensive cap

const JSONRPC_ERRORS = Object.freeze({
  PARSE_ERROR: -32700,
  INVALID_REQUEST: -32600,
  METHOD_NOT_FOUND: -32601,
  INVALID_PARAMS: -32602,
  INTERNAL_ERROR: -32603,
});

// ============================================================================
// Tool Definitions (100% backed by internal/extensions/api_server.go routes)
// ============================================================================

export const TOOL_DEFINITIONS = [
  {
    name: 'relaymesh_health',
    description:
      'Check RelayMesh Master Local Core health, Relay TLS 1.3 connection state, cluster counters, unified proxy port, global Kill Switch status, and protocol/build version.',
    inputSchema: {
      type: 'object',
      properties: {},
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: true,
      destructiveHint: false,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
  {
    name: 'relaymesh_list_nodes',
    description:
      'List RelayMesh fleet exit nodes with ID, name/alias, region (country/city/ISP), exit IP, tunnel RTT latency, dedicated local proxy port, node-side Zero-Trust capabilities (allowedApps/appPolicies), killSwitch state, and simulated flag.',
    inputSchema: {
      type: 'object',
      properties: {
        status: {
          type: 'string',
          enum: ['online', 'offline', 'degraded'],
          description: 'Optional node availability filter.',
        },
        group: {
          type: 'string',
          description: 'Optional exact group name filter (case-insensitive).',
        },
        tag: {
          type: 'string',
          description: 'Optional tag filter (case-insensitive).',
        },
        q: {
          type: 'string',
          description:
            'Optional case-insensitive substring search across id, name, alias, exitIp, country, city, and isp.',
        },
        realOnly: {
          type: 'boolean',
          description:
            'When true, exclude virtual/simulated nodes (simulated === true) and return only real exit nodes.',
        },
      },
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: true,
      destructiveHint: false,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
  {
    name: 'relaymesh_get_proxy_endpoint',
    description:
      'Return ready-to-use zero-DNS-leak socks5h:// and http:// proxy URLs (dedicated per-node local port or unified auth-routing port) for a specific nodeId, suitable for Playwright, curl, Python, or AI agents.',
    inputSchema: {
      type: 'object',
      required: ['nodeId'],
      properties: {
        nodeId: {
          type: 'string',
          minLength: 1,
          description: 'Target RelayMesh exit node ID.',
        },
        mode: {
          type: 'string',
          enum: ['dedicated', 'unified'],
          default: 'dedicated',
          description:
            '"dedicated" (default) allocates or reuses an auth-free local port on 127.0.0.1:20001..29999 via POST /api/v1/nodes/{id}/port. "unified" returns auth-routing URLs on the shared unified proxy port (default 1080) without allocating a dedicated port.',
        },
        preferredPort: {
          type: 'integer',
          minimum: 1,
          maximum: 65535,
          description: 'Optional preferred local loopback port when mode is "dedicated".',
        },
      },
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: false,
      destructiveHint: false,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
  {
    name: 'relaymesh_launch_isolated_browser',
    description:
      'Launch an isolated anti-leak browser instance (dedicated user profile, WebRTC leak blocking, remote-DNS proxy binding, node status badge) bound to a specific remote nodeId via POST /api/v1/instances/launch.',
    inputSchema: {
      type: 'object',
      required: ['nodeId'],
      properties: {
        nodeId: {
          type: 'string',
          minLength: 1,
          description: 'Target RelayMesh exit node ID to bind the browser channel to.',
        },
        appId: {
          type: 'string',
          default: 'builtin-browser',
          description:
            'Browser app template ID to launch (defaults to "builtin-browser"; e.g. "builtin-edge-browser" or a custom browser template from relaymesh_list_apps).',
        },
        startUrl: {
          type: 'string',
          description: 'Optional initial URL to open in the isolated browser (e.g. "https://ipinfo.io/json").',
        },
        extraArgs: {
          type: 'array',
          items: { type: 'string' },
          description: 'Optional extra CLI arguments passed to the browser template.',
        },
      },
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: false,
      destructiveHint: false,
      idempotentHint: false,
      openWorldHint: false,
    },
  },
  {
    name: 'relaymesh_toggle_kill_switch',
    description:
      'Inspect or toggle the fail-closed Kill Switch to immediately block proxied egress and sever active streams. Omit "enabled" to inspect current global and per-node Kill Switch state; pass "enabled": true|false to enforce or release fail-closed blocking across the fleet (or a single nodeId).',
    inputSchema: {
      type: 'object',
      properties: {
        enabled: {
          type: 'boolean',
          description:
            'Set true to engage fail-closed Kill Switch (blocks traffic & severs active streams), false to release. Omit to inspect state without modifying anything.',
        },
        nodeId: {
          type: 'string',
          description:
            'Optional node ID to inspect or toggle. When omitted with "enabled" provided, applies fail-closed Kill Switch across all fleet nodes via PATCH /api/v1/nodes/{id}.',
        },
      },
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: false,
      destructiveHint: true,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
  {
    name: 'relaymesh_list_apps',
    description:
      'List built-in and custom launchable app templates (/api/v1/apps), server-synced remote application services catalog (/api/v1/catalog/apps), and registered extensions (/api/v1/extensions).',
    inputSchema: {
      type: 'object',
      properties: {
        category: {
          type: 'string',
          description:
            'Optional category filter (e.g. "browser", "cli", "script", "desktop", "custom", "network", "remote-access").',
        },
        includeCatalog: {
          type: 'boolean',
          default: true,
          description: 'Include server-synced remote AppService catalog entries (default: true).',
        },
        includeExtensions: {
          type: 'boolean',
          default: true,
          description: 'Include registered declarative extension manifests (default: true).',
        },
      },
      additionalProperties: false,
    },
    annotations: {
      readOnlyHint: true,
      destructiveHint: false,
      idempotentHint: true,
      openWorldHint: false,
    },
  },
];

// ============================================================================
// Configuration, Token Discovery & URL Normalization Helpers
// ============================================================================

export function normalizeApiBase(rawBase) {
  const value = String(rawBase || DEFAULT_API_BASE).trim();
  if (!value) {
    return DEFAULT_API_BASE;
  }
  return value.replace(/\/+$/, '').replace(/\/api\/v1$/i, '');
}

export function resolveDefaultDataDir(env = process.env, platform = process.platform, homedir = os.homedir()) {
  const explicit = (env.RELAYMESH_DATA_DIR || '').trim();
  if (explicit) {
    return explicit;
  }
  if (platform === 'win32') {
    const appData = (env.APPDATA || '').trim();
    if (appData) {
      return path.join(appData, 'RelayMesh');
    }
    return path.join(homedir, 'AppData', 'Roaming', 'RelayMesh');
  }
  if (platform === 'darwin') {
    return path.join(homedir, 'Library', 'Application Support', 'RelayMesh');
  }
  const xdg = (env.XDG_CONFIG_HOME || '').trim() || path.join(homedir, '.config');
  return path.join(xdg, 'RelayMesh');
}

export function readApiKeyFile(dataDir) {
  try {
    const keyPath = path.join(dataDir, 'api_key.txt');
    const raw = fs.readFileSync(keyPath, 'utf8').trim();
    return raw;
  } catch {
    return '';
  }
}

export function toSocks5hUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== 'string') {
    return '';
  }
  const trimmed = rawUrl.trim();
  if (!trimmed) {
    return '';
  }
  if (/^socks5h:\/\//i.test(trimmed)) {
    return trimmed;
  }
  if (/^(socks5|http|https):\/\//i.test(trimmed)) {
    return trimmed.replace(/^(socks5|http|https):\/\//i, 'socks5h://');
  }
  return `socks5h://${trimmed}`;
}

export function toHttpProxyUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== 'string') {
    return '';
  }
  const trimmed = rawUrl.trim();
  if (!trimmed) {
    return '';
  }
  if (/^http:\/\//i.test(trimmed)) {
    return trimmed;
  }
  if (/^(socks5h?|https):\/\//i.test(trimmed)) {
    return trimmed.replace(/^(socks5h?|https):\/\//i, 'http://');
  }
  return `http://${trimmed}`;
}

function debugLog(...args) {
  if (process.env.RELAYMESH_MCP_DEBUG === '1') {
    process.stderr.write(`[relaymesh-mcp] ${args.join(' ')}\n`);
  }
}

// ============================================================================
// RelayMesh Local Control API v1 HTTP Client
// ============================================================================

export class RelayMeshApiError extends Error {
  constructor(message, { status = 0, code = 'API_ERROR', body = null } = {}) {
    super(message);
    this.name = 'RelayMeshApiError';
    this.status = status;
    this.code = code;
    this.body = body;
  }
}

export class RelayMeshApiClient {
  constructor(options = {}) {
    const env = options.env || process.env;
    this.apiBase = normalizeApiBase(options.apiBase ?? env.RELAYMESH_API_BASE ?? DEFAULT_API_BASE);
    this.dataDir = options.dataDir ?? resolveDefaultDataDir(env);
    this.disableAutoKey =
      options.disableAutoKey ?? (env.RELAYMESH_DISABLE_AUTO_KEY === '1' || env.RELAYMESH_DISABLE_AUTO_KEY === 'true');
    const timeoutVal = Number(options.timeoutMs ?? env.RELAYMESH_API_TIMEOUT_MS ?? DEFAULT_TIMEOUT_MS);
    this.timeoutMs = Number.isFinite(timeoutVal) && timeoutVal > 0 ? timeoutVal : DEFAULT_TIMEOUT_MS;
    this.fetchImpl = options.fetchImpl || globalThis.fetch.bind(globalThis);

    const envToken = (options.apiToken ?? env.RELAYMESH_API_TOKEN ?? env.RELAYMESH_API_KEY ?? '').trim();
    if (envToken) {
      this.token = envToken;
      this.tokenSource = 'env';
    } else if (!this.disableAutoKey) {
      this.token = readApiKeyFile(this.dataDir);
      this.tokenSource = this.token ? 'file' : 'none';
    } else {
      this.token = '';
      this.tokenSource = 'none';
    }
  }

  _refreshTokenFromDisk() {
    if (this.tokenSource === 'env' || this.disableAutoKey) {
      return false;
    }
    const fresh = readApiKeyFile(this.dataDir);
    if (fresh && fresh !== this.token) {
      this.token = fresh;
      this.tokenSource = 'file';
      return true;
    }
    return false;
  }

  async request(method, apiPath, { query, body, auth = true, _retriedAuth = false } = {}) {
    let url = `${this.apiBase}${apiPath}`;
    if (query && typeof query === 'object') {
      const qs = new URLSearchParams();
      for (const [k, v] of Object.entries(query)) {
        if (v !== undefined && v !== null && String(v).trim() !== '') {
          qs.set(k, String(v).trim());
        }
      }
      const encoded = qs.toString();
      if (encoded) {
        url += `?${encoded}`;
      }
    }

    const headers = {
      Accept: 'application/json',
    };
    if (auth && this.token) {
      headers.Authorization = `Bearer ${this.token}`;
    }
    let bodyPayload;
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
      bodyPayload = JSON.stringify(body);
    }

    let resp;
    try {
      resp = await this.fetchImpl(url, {
        method,
        headers,
        body: bodyPayload,
        signal: AbortSignal.timeout(this.timeoutMs),
      });
    } catch (err) {
      const causeCode = err?.cause?.code || err?.code || '';
      const reason = causeCode || (err?.name === 'TimeoutError' ? 'TIMEOUT' : err?.message || 'connection failed');
      throw new RelayMeshApiError(
        `RelayMesh Local Control API is unreachable at ${this.apiBase} (${reason}). ` +
          'Start the RelayMesh Master Desktop app ("RelayMesh") or headless daemon ("relaymesh-local-daemon"), ' +
          'or set RELAYMESH_API_BASE if the API bound to an alternate localhost port.',
        { status: 0, code: 'DAEMON_OFFLINE' },
      );
    }

    const text = await resp.text();
    let parsed = null;
    if (text) {
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = text;
      }
    }

    if (resp.status === 401 && auth && !_retriedAuth && this._refreshTokenFromDisk()) {
      return this.request(method, apiPath, { query, body, auth, _retriedAuth: true });
    }

    if (!resp.ok) {
      const backendErr =
        parsed && typeof parsed === 'object' && 'error' in parsed
          ? String(parsed.error)
          : resp.statusText || text || `HTTP ${resp.status}`;

      if (resp.status === 401) {
        throw new RelayMeshApiError(
          `RelayMesh API authentication failed (HTTP 401: ${backendErr}). ` +
            'Set RELAYMESH_API_TOKEN to the local API key from <MasterDataDir>/api_key.txt ' +
            '(or copy it from RelayMesh Master Desktop -> Extensions / API).',
          { status: 401, code: 'UNAUTHORIZED', body: parsed },
        );
      }

      throw new RelayMeshApiError(`RelayMesh API error (HTTP ${resp.status}): ${backendErr}`, {
        status: resp.status,
        code: 'HTTP_ERROR',
        body: parsed,
      });
    }

    return parsed;
  }
}

// ============================================================================
// Tool Handlers
// ============================================================================

function requireNonEmptyString(value, fieldName) {
  if (typeof value !== 'string' || !value.trim()) {
    throw new Error(`Invalid parameter "${fieldName}": must be a non-empty string.`);
  }
  const trimmed = value.trim();
  if (/[\r\n\0]/.test(trimmed)) {
    throw new Error(`Invalid parameter "${fieldName}": must not contain control characters.`);
  }
  return trimmed;
}

function summarizeNode(n) {
  const country = n.country || '';
  const city = n.city || '';
  const region = [country, city].filter(Boolean).join(' / ') || 'unknown';
  return {
    id: n.id,
    name: n.name || n.id,
    alias: n.alias || '',
    group: n.group || '',
    tags: Array.isArray(n.tags) ? n.tags : [],
    status: n.status || 'unknown',
    region,
    country,
    city,
    isp: n.isp || '',
    exitIp: n.exitIp || '',
    rttMs: typeof n.rttMs === 'number' ? n.rttMs : 0,
    localPort: typeof n.localPort === 'number' ? n.localPort : 0,
    killSwitch: Boolean(n.killSwitch),
    simulated: Boolean(n.simulated),
    os: n.os || '',
    arch: n.arch || '',
    agentVersion: n.agentVersion || '',
    hostname: n.hostname || '',
    activeStreams: typeof n.activeStreams === 'number' ? n.activeStreams : 0,
    boundInstances: typeof n.boundInstances === 'number' ? n.boundInstances : 0,
    bandwidthLimitKbps: typeof n.bandwidthLimitKbps === 'number' ? n.bandwidthLimitKbps : 0,
    capabilities: {
      allowedApps: Array.isArray(n.allowedApps) ? n.allowedApps : [],
      appPolicies: n.appPolicies && typeof n.appPolicies === 'object' ? n.appPolicies : {},
    },
  };
}

async function runWithConcurrency(items, concurrency, fn) {
  const results = new Array(items.length);
  let cursor = 0;

  async function worker() {
    while (true) {
      const idx = cursor++;
      if (idx >= items.length) {
        return;
      }
      results[idx] = await fn(items[idx], idx);
    }
  }

  const workerCount = Math.min(Math.max(1, concurrency), items.length);
  await Promise.all(Array.from({ length: workerCount }, () => worker()));
  return results;
}

export function createToolHandlers(apiClient) {
  return {
    async relaymesh_health() {
      const health = await apiClient.request('GET', '/api/v1/health', { auth: false });
      let stats = null;
      let statsWarning = null;

      try {
        stats = await apiClient.request('GET', '/api/v1/stats', { auth: true });
      } catch (err) {
        if (err instanceof RelayMeshApiError && err.status === 401) {
          statsWarning =
            'Health endpoint succeeded, but /api/v1/stats requires a Bearer token. Set RELAYMESH_API_TOKEN to inspect Relay TLS state and fleet counts.';
        } else {
          throw err;
        }
      }

      const result = {
        ok: health?.status === 'ok',
        apiBase: apiClient.apiBase,
        health: {
          status: health?.status || 'unknown',
          apiVersion: health?.apiVersion || 'v1',
          protocolVersion: health?.protocolVersion || '',
          uptimeSec: health?.uptimeSec ?? 0,
          timestamp: health?.timestamp ?? 0,
        },
      };

      if (stats) {
        result.relay = {
          connected: Boolean(stats.relayConnected),
          connectionState: stats.connectionState || (stats.relayConnected ? 'connected' : 'disconnected'),
          tlsMode: stats.tlsMode || '',
          relayAddr: stats.relayAddr || '',
          relayControlAddr: stats.relayControlAddr || '',
          relayId: stats.relayId || '',
          certFingerprint: stats.certFingerprint || '',
          lastError: stats.lastError || '',
        };
        result.cluster = {
          version: stats.version || health?.protocolVersion || '',
          totalNodes: stats.totalNodes ?? 0,
          onlineNodes: stats.onlineNodes ?? 0,
          offlineNodes: stats.offlineNodes ?? 0,
          totalActiveStreams: stats.totalActiveStreams ?? 0,
          avgRttMs: stats.avgRttMs ?? 0,
          unifiedProxyPort: stats.unifiedProxyPort ?? 0,
          extensionApiPort: stats.extensionApiPort ?? 0,
          globalKillSwitch: Boolean(stats.globalKillSwitch),
          runningApps: stats.runningApps ?? 0,
          uptimeSec: stats.uptimeSec ?? health?.uptimeSec ?? 0,
        };
      } else if (statsWarning) {
        result.statsWarning = statsWarning;
      }

      return result;
    },

    async relaymesh_list_nodes(args = {}) {
      const query = {};
      if (args.status !== undefined) {
        const st = String(args.status).trim().toLowerCase();
        if (!['online', 'offline', 'degraded'].includes(st)) {
          throw new Error('Invalid parameter "status": expected "online", "offline", or "degraded".');
        }
        query.status = st;
      }
      if (args.group !== undefined) query.group = String(args.group).trim();
      if (args.tag !== undefined) query.tag = String(args.tag).trim();
      if (args.q !== undefined) query.q = String(args.q).trim();

      const resp = await apiClient.request('GET', '/api/v1/nodes', { query });
      const rawNodes = Array.isArray(resp?.nodes) ? resp.nodes : [];
      const realOnly = Boolean(args.realOnly);

      const filtered = realOnly ? rawNodes.filter((n) => !n.simulated) : rawNodes;
      const nodes = filtered.map(summarizeNode);
      const onlineCount = nodes.filter((n) => n.status === 'online').length;
      const blockedCount = nodes.filter((n) => n.killSwitch).length;

      return {
        total: nodes.length,
        onlineCount,
        blockedCount,
        realOnly,
        nodes,
      };
    },

    async relaymesh_get_proxy_endpoint(args = {}) {
      const nodeId = requireNonEmptyString(args.nodeId, 'nodeId');
      const mode = args.mode === undefined ? 'dedicated' : String(args.mode).trim().toLowerCase();
      if (mode !== 'dedicated' && mode !== 'unified') {
        throw new Error('Invalid parameter "mode": expected "dedicated" or "unified".');
      }

      let preferredPort;
      if (args.preferredPort !== undefined) {
        const p = Number(args.preferredPort);
        if (!Number.isInteger(p) || p < 1 || p > 65535) {
          throw new Error('Invalid parameter "preferredPort": expected integer between 1 and 65535.');
        }
        preferredPort = p;
      }

      const encodedId = encodeURIComponent(nodeId);
      const [node, stats] = await Promise.all([
        apiClient.request('GET', `/api/v1/nodes/${encodedId}`),
        apiClient.request('GET', '/api/v1/stats').catch(() => null),
      ]);

      const warnings = [];
      if (stats?.globalKillSwitch) {
        warnings.push(
          'Global Kill Switch is ACTIVE: all proxy traffic will be rejected fail-closed (SOCKS5 0x04 / HTTP 503). Do NOT fall back to direct requests.',
        );
      }
      if (node?.killSwitch) {
        warnings.push(
          `Per-node Kill Switch is ACTIVE on "${nodeId}": proxy traffic will be rejected fail-closed until disabled.`,
        );
      }
      if (node?.status && node.status !== 'online') {
        warnings.push(
          `Node "${nodeId}" is currently "${node.status}" (not online). Proxy requests will fail closed until the node reconnects.`,
        );
      }

      if (mode === 'unified') {
        const unifiedPort = stats?.unifiedProxyPort > 0 ? stats.unifiedProxyPort : 1080;
        const socks5hUrl = `socks5h://${encodedId}:x@127.0.0.1:${unifiedPort}`;
        const httpProxyUrl = `http://${encodedId}:x@127.0.0.1:${unifiedPort}`;
        const existingDedicatedPort = typeof node?.localPort === 'number' && node.localPort > 0 ? node.localPort : 0;

        return {
          nodeId,
          mode: 'unified',
          zeroDnsLeak: true,
          unifiedProxyPort: unifiedPort,
          socks5hUrl,
          httpProxyUrl,
          existingDedicatedPort,
          ...(existingDedicatedPort > 0
            ? {
                dedicatedSocks5hUrl: `socks5h://127.0.0.1:${existingDedicatedPort}`,
                dedicatedHttpProxyUrl: `http://127.0.0.1:${existingDedicatedPort}`,
              }
            : {}),
          authNote:
            'Uses placeholder password "x" (works when RelayMesh unified proxy gateway has no auth password configured). If your gateway enforces an auth token, replace "x" with that token or call with mode="dedicated".',
          node: {
            name: node?.name || nodeId,
            status: node?.status || 'unknown',
            exitIp: node?.exitIp || '',
            region: [node?.country, node?.city].filter(Boolean).join(' / ') || 'unknown',
            rttMs: node?.rttMs ?? 0,
            killSwitch: Boolean(node?.killSwitch),
            simulated: Boolean(node?.simulated),
          },
          globalKillSwitch: Boolean(stats?.globalKillSwitch),
          warnings,
          usage: {
            curl: `curl -sS --proxy "${socks5hUrl}" https://ipinfo.io/json`,
            playwrightProxyServer: httpProxyUrl,
            env: {
              ALL_PROXY: socks5hUrl,
              HTTP_PROXY: httpProxyUrl,
              HTTPS_PROXY: httpProxyUrl,
            },
          },
        };
      }

      // Dedicated per-node local port allocation (idempotent if already bound)
      const allocBody = preferredPort ? { preferredPort } : {};
      const alloc = await apiClient.request('POST', `/api/v1/nodes/${encodedId}/port`, { body: allocBody });
      const localPort = Number(alloc?.localPort || node?.localPort || 0);
      const socks5hUrl = toSocks5hUrl(alloc?.socksProxyUrl || alloc?.proxyUrl || (localPort ? `socks5h://127.0.0.1:${localPort}` : ''));
      const httpProxyUrl = toHttpProxyUrl(alloc?.httpProxyUrl || (localPort ? `http://127.0.0.1:${localPort}` : ''));
      const unifiedSocks5hUrl = alloc?.unifiedProxyUrl ? toSocks5hUrl(alloc.unifiedProxyUrl) : '';
      const unifiedHttpProxyUrl = alloc?.unifiedProxyUrl ? toHttpProxyUrl(alloc.unifiedProxyUrl) : '';

      return {
        nodeId: alloc?.nodeId || nodeId,
        mode: 'dedicated',
        zeroDnsLeak: true,
        localPort,
        socks5hUrl,
        httpProxyUrl,
        ...(unifiedSocks5hUrl ? { unifiedSocks5hUrl } : {}),
        ...(unifiedHttpProxyUrl ? { unifiedHttpProxyUrl } : {}),
        node: {
          name: node?.name || nodeId,
          status: node?.status || 'unknown',
          exitIp: node?.exitIp || '',
          region: [node?.country, node?.city].filter(Boolean).join(' / ') || 'unknown',
          rttMs: node?.rttMs ?? 0,
          killSwitch: Boolean(node?.killSwitch),
          simulated: Boolean(node?.simulated),
        },
        globalKillSwitch: Boolean(stats?.globalKillSwitch),
        warnings,
        usage: {
          curl: `curl -sS --proxy "${socks5hUrl}" https://ipinfo.io/json`,
          playwrightProxyServer: socks5hUrl,
          env: {
            ALL_PROXY: socks5hUrl,
            HTTP_PROXY: httpProxyUrl,
            HTTPS_PROXY: httpProxyUrl,
          },
        },
      };
    },

    async relaymesh_launch_isolated_browser(args = {}) {
      const nodeId = requireNonEmptyString(args.nodeId, 'nodeId');
      const appId = args.appId === undefined ? 'builtin-browser' : requireNonEmptyString(args.appId, 'appId');

      const payload = { appId, nodeId };

      if (args.startUrl !== undefined) {
        const startUrl = requireNonEmptyString(args.startUrl, 'startUrl');
        if (!/^(https?:\/\/|about:)/i.test(startUrl)) {
          throw new Error('Invalid parameter "startUrl": must start with http://, https://, or about:.');
        }
        payload.startUrl = startUrl;
      }

      if (args.extraArgs !== undefined) {
        if (!Array.isArray(args.extraArgs) || !args.extraArgs.every((v) => typeof v === 'string')) {
          throw new Error('Invalid parameter "extraArgs": must be an array of strings.');
        }
        payload.extraArgs = args.extraArgs;
      }

      const inst = await apiClient.request('POST', '/api/v1/instances/launch', { body: payload });
      const localPort = typeof inst?.localPort === 'number' ? inst.localPort : 0;

      return {
        launched: true,
        instanceId: inst?.instanceId || '',
        appId: inst?.appId || appId,
        appName: inst?.appName || '',
        category: inst?.category || 'browser',
        nodeId: inst?.nodeId || nodeId,
        nodeName: inst?.nodeName || '',
        exitIp: inst?.exitIp || '',
        localPort,
        proxyUrl: inst?.proxyUrl || '',
        socks5hUrl: toSocks5hUrl(inst?.proxyUrl || (localPort ? `socks5h://127.0.0.1:${localPort}` : '')),
        httpProxyUrl: inst?.httpProxyUrl || (localPort ? `http://127.0.0.1:${localPort}` : ''),
        pid: inst?.pid ?? 0,
        status: inst?.status || 'running',
        profileDir: inst?.profileDir || '',
        windowTitle: inst?.windowTitle || '',
        startedAt: inst?.startedAt ?? 0,
      };
    },

    async relaymesh_toggle_kill_switch(args = {}) {
      if (args.enabled !== undefined && typeof args.enabled !== 'boolean') {
        throw new Error('Invalid parameter "enabled": must be a boolean (true or false) when provided.');
      }

      const hasNodeId = args.nodeId !== undefined && String(args.nodeId).trim() !== '';
      const nodeId = hasNodeId ? requireNonEmptyString(args.nodeId, 'nodeId') : '';

      // Mode 1: Inspect (no state mutation)
      if (args.enabled === undefined) {
        const stats = await apiClient.request('GET', '/api/v1/stats');

        if (nodeId) {
          const node = await apiClient.request('GET', `/api/v1/nodes/${encodeURIComponent(nodeId)}`);
          return {
            action: 'inspect',
            scope: 'node',
            globalKillSwitch: Boolean(stats?.globalKillSwitch),
            node: {
              id: node?.id || nodeId,
              name: node?.name || nodeId,
              status: node?.status || 'unknown',
              killSwitch: Boolean(node?.killSwitch),
              effectiveBlocked: Boolean(stats?.globalKillSwitch) || Boolean(node?.killSwitch) || node?.status !== 'online',
            },
          };
        }

        const resp = await apiClient.request('GET', '/api/v1/nodes');
        const nodes = Array.isArray(resp?.nodes) ? resp.nodes : [];
        const nodeStates = nodes.map((n) => ({
          id: n.id,
          name: n.name || n.id,
          status: n.status || 'unknown',
          killSwitch: Boolean(n.killSwitch),
        }));
        const blockedNodesCount = nodeStates.filter((n) => n.killSwitch).length;

        return {
          action: 'inspect',
          scope: 'fleet',
          globalKillSwitch: Boolean(stats?.globalKillSwitch),
          fleetAllBlocked: Boolean(stats?.globalKillSwitch) || (nodeStates.length > 0 && blockedNodesCount === nodeStates.length),
          totalNodes: nodeStates.length,
          blockedNodesCount,
          nodes: nodeStates,
        };
      }

      // Mode 2: Trigger / Release (explicit boolean)
      const enabled = args.enabled;

      if (nodeId) {
        const [updated, stats] = await Promise.all([
          apiClient.request('PATCH', `/api/v1/nodes/${encodeURIComponent(nodeId)}`, {
            body: { killSwitch: enabled },
          }),
          apiClient.request('GET', '/api/v1/stats').catch(() => null),
        ]);

        return {
          ok: true,
          action: enabled ? 'enabled' : 'disabled',
          scope: 'node',
          enabled,
          globalKillSwitch: Boolean(stats?.globalKillSwitch),
          node: {
            id: updated?.id || nodeId,
            name: updated?.name || nodeId,
            status: updated?.status || 'unknown',
            killSwitch: Boolean(updated?.killSwitch),
          },
          note: enabled
            ? `Fail-closed Kill Switch ENABLED on node "${nodeId}": new proxy connections are rejected and active streams were severed.`
            : `Per-node Kill Switch DISABLED on node "${nodeId}".`,
        };
      }

      // Fleet-wide enforcement using verified real Local Control API v1 routes:
      // GET /api/v1/stats + GET /api/v1/nodes + PATCH /api/v1/nodes/{id}
      const [stats, listResp] = await Promise.all([
        apiClient.request('GET', '/api/v1/stats'),
        apiClient.request('GET', '/api/v1/nodes'),
      ]);
      const nodes = Array.isArray(listResp?.nodes) ? listResp.nodes : [];

      const outcomes = await runWithConcurrency(nodes, 10, async (n) => {
        try {
          const updated = await apiClient.request('PATCH', `/api/v1/nodes/${encodeURIComponent(n.id)}`, {
            body: { killSwitch: enabled },
          });
          return {
            ok: true,
            id: updated?.id || n.id,
            name: updated?.name || n.name || n.id,
            killSwitch: Boolean(updated?.killSwitch),
          };
        } catch (err) {
          return {
            ok: false,
            id: n.id,
            name: n.name || n.id,
            error: err instanceof Error ? err.message : String(err),
          };
        }
      });

      const updatedNodes = outcomes.filter((o) => o.ok).map(({ id, name, killSwitch }) => ({ id, name, killSwitch }));
      const failedNodes = outcomes.filter((o) => !o.ok).map(({ id, name, error }) => ({ id, name, error }));

      return {
        ok: failedNodes.length === 0,
        action: enabled ? 'enabled' : 'disabled',
        scope: 'fleet',
        enabled,
        globalKillSwitch: Boolean(stats?.globalKillSwitch),
        totalNodes: nodes.length,
        updatedCount: updatedNodes.length,
        updatedNodes,
        failedNodes,
        note:
          `Applied fail-closed Kill Switch (${enabled ? 'ON' : 'OFF'}) to ${updatedNodes.length}/${nodes.length} fleet channels via PATCH /api/v1/nodes/{id}` +
          (enabled ? ' (active streams severed immediately). ' : '. ') +
          `Desktop-level globalKillSwitch flag is currently ${Boolean(stats?.globalKillSwitch)} (controlled in the Master Desktop UI).`,
      };
    },

    async relaymesh_list_apps(args = {}) {
      const categoryFilter = args.category ? String(args.category).trim().toLowerCase() : '';
      const includeCatalog = args.includeCatalog !== false;
      const includeExtensions = args.includeExtensions !== false;

      const appsResp = await apiClient.request('GET', '/api/v1/apps');
      const rawTemplates = Array.isArray(appsResp?.apps) ? appsResp.apps : [];

      const [catalogResp, extensionsResp] = await Promise.all([
        includeCatalog ? apiClient.request('GET', '/api/v1/catalog/apps').catch(() => null) : Promise.resolve(null),
        includeExtensions ? apiClient.request('GET', '/api/v1/extensions').catch(() => null) : Promise.resolve(null),
      ]);

      const filterByCategory = (items) =>
        categoryFilter ? items.filter((item) => String(item?.category || '').toLowerCase() === categoryFilter) : items;

      const appTemplates = filterByCategory(rawTemplates).map((a) => ({
        id: a.id || '',
        name: a.name || '',
        category: a.category || '',
        description: a.description || '',
        adapterMode: a.adapterMode || '',
        isolatedProfile: Boolean(a.isolatedProfile),
        builtin: Boolean(a.builtin),
        executable: a.executable || '',
      }));

      const result = {
        appTemplatesTotal: appTemplates.length,
        appTemplates,
      };

      if (includeCatalog) {
        const rawCatalog = Array.isArray(catalogResp?.apps) ? catalogResp.apps : [];
        const catalogServices = filterByCategory(rawCatalog).map((s) => ({
          id: s.id || '',
          name: s.name || '',
          category: s.category || '',
          version: s.version || '',
          source: s.source || '',
          enabled: Boolean(s.enabled),
          defaultAllowed: Boolean(s.defaultAllowed),
          riskLevel: s.riskLevel || '',
          accessMode: s.accessMode || '',
          protocolHint: s.protocolHint || '',
          description: s.description || '',
        }));
        result.catalogServicesTotal = catalogServices.length;
        result.catalogServices = catalogServices;
      }

      if (includeExtensions) {
        const rawExt = Array.isArray(extensionsResp?.extensions) ? extensionsResp.extensions : [];
        const extensions = rawExt.map((e) => ({
          id: e.id || '',
          name: e.name || '',
          version: e.version || '',
          enabled: Boolean(e.enabled),
          description: e.description || '',
          events: Array.isArray(e.events) ? e.events : [],
          nodeActions: Array.isArray(e.nodeActions)
            ? e.nodeActions.map((act) => ({ id: act.id, label: act.label, kind: act.kind }))
            : [],
        }));
        result.extensionsTotal = extensions.length;
        result.extensions = extensions;
      }

      return result;
    },
  };
}

// ============================================================================
// Stdio Framing Parser (NDJSON + Content-Length compatibility)
// ============================================================================

export class StdioMessageParser {
  constructor(onMessage, onError) {
    this.onMessage = onMessage;
    this.onError = onError;
    this.buffer = Buffer.alloc(0);
  }

  push(chunk) {
    const incoming = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk, 'utf8');
    if (incoming.length === 0) {
      return;
    }
    this.buffer = this.buffer.length === 0 ? incoming : Buffer.concat([this.buffer, incoming]);

    if (this.buffer.length > MAX_BUFFER_BYTES) {
      this.buffer = Buffer.alloc(0);
      this.onError(new Error('Incoming message exceeded 16 MiB safety limit'), 'ndjson');
      return;
    }

    this._drain(false);
  }

  end() {
    this._drain(true);
  }

  _drain(eof) {
    while (this.buffer.length > 0) {
      // Trim leading CR/LF bytes between frames
      let offset = 0;
      while (offset < this.buffer.length && (this.buffer[offset] === 0x0d || this.buffer[offset] === 0x0a)) {
        offset++;
      }
      if (offset > 0) {
        this.buffer = this.buffer.subarray(offset);
      }
      if (this.buffer.length === 0) {
        return;
      }

      // Check for Content-Length / Content-Type framed header (LSP / legacy MCP stdio style)
      const headPreview = this.buffer.subarray(0, Math.min(this.buffer.length, 32)).toString('ascii').toLowerCase();
      if (headPreview.startsWith('content-length:') || headPreview.startsWith('content-type:')) {
        let sepIdx = this.buffer.indexOf('\r\n\r\n');
        let sepLen = 4;
        if (sepIdx === -1) {
          sepIdx = this.buffer.indexOf('\n\n');
          sepLen = 2;
        }
        if (sepIdx === -1) {
          if (eof) {
            this.buffer = Buffer.alloc(0);
            this.onError(new Error('Incomplete Content-Length header at EOF'), 'content-length');
          }
          return;
        }

        const headerText = this.buffer.subarray(0, sepIdx).toString('ascii');
        const match = /content-length\s*:\s*(\d+)/i.exec(headerText);
        if (!match) {
          this.buffer = this.buffer.subarray(sepIdx + sepLen);
          this.onError(new Error('Malformed Content-Length header'), 'content-length');
          continue;
        }

        const contentLength = Number.parseInt(match[1], 10);
        if (!Number.isFinite(contentLength) || contentLength < 0 || contentLength > MAX_BUFFER_BYTES) {
          this.buffer = this.buffer.subarray(sepIdx + sepLen);
          this.onError(new Error('Invalid Content-Length value'), 'content-length');
          continue;
        }

        const bodyStart = sepIdx + sepLen;
        const bodyEnd = bodyStart + contentLength;
        if (this.buffer.length < bodyEnd) {
          if (eof) {
            this.buffer = Buffer.alloc(0);
            this.onError(new Error('Truncated Content-Length message body at EOF'), 'content-length');
          }
          return;
        }

        const raw = this.buffer.subarray(bodyStart, bodyEnd).toString('utf8');
        this.buffer = this.buffer.subarray(bodyEnd);
        this.onMessage(raw, 'content-length');
        continue;
      }

      // Wait if buffer could be a partial "content-length:" header prefix with no newline yet
      const nlIdx = this.buffer.indexOf(0x0a);
      if (nlIdx === -1) {
        if (!eof) {
          return;
        }
        const raw = this.buffer.toString('utf8').trim();
        this.buffer = Buffer.alloc(0);
        if (raw) {
          this.onMessage(raw, 'ndjson');
        }
        return;
      }

      const lineBuf = this.buffer.subarray(0, nlIdx);
      this.buffer = this.buffer.subarray(nlIdx + 1);
      const raw = lineBuf.toString('utf8').replace(/\r$/, '').trim();
      if (raw) {
        this.onMessage(raw, 'ndjson');
      }
    }
  }
}

// ============================================================================
// JSON-RPC 2.0 / MCP Request Dispatcher
// ============================================================================

export class RelayMeshMcpServer {
  constructor({ apiClient, input = process.stdin, output = process.stdout, onClose = null } = {}) {
    this.apiClient = apiClient || new RelayMeshApiClient();
    this.handlers = createToolHandlers(this.apiClient);
    this.input = input;
    this.output = output;
    this.onClose = onClose;
    this.initialized = false;
    this.inFlight = new Set();
  }

  writeFrame(message, framing = 'ndjson') {
    const json = JSON.stringify(message);
    if (framing === 'content-length') {
      const byteLength = Buffer.byteLength(json, 'utf8');
      this.output.write(`Content-Length: ${byteLength}\r\n\r\n${json}`);
      return;
    }
    this.output.write(`${json}\n`);
  }

  _makeResult(id, result) {
    return { jsonrpc: '2.0', id, result };
  }

  _makeError(id, code, message, data) {
    const error = { code, message };
    if (data !== undefined) {
      error.data = data;
    }
    return { jsonrpc: '2.0', id: id === undefined ? null : id, error };
  }

  async handleMessageObject(msg) {
    if (!msg || typeof msg !== 'object' || Array.isArray(msg)) {
      return this._makeError(null, JSONRPC_ERRORS.INVALID_REQUEST, 'Invalid Request: expected a JSON-RPC object');
    }

    const hasId = Object.prototype.hasOwnProperty.call(msg, 'id') && msg.id !== undefined;
    const id = hasId ? msg.id : undefined;

    if (msg.jsonrpc !== '2.0' || typeof msg.method !== 'string' || !msg.method) {
      if (!hasId) {
        return null;
      }
      return this._makeError(id, JSONRPC_ERRORS.INVALID_REQUEST, 'Invalid Request: missing jsonrpc="2.0" or method');
    }

    const method = msg.method;
    const params = msg.params;

    // Notifications (no id) MUST NOT produce a JSON-RPC response
    if (!hasId) {
      if (method === 'notifications/initialized') {
        this.initialized = true;
        debugLog('client initialized');
      } else {
        debugLog(`ignored notification: ${method}`);
      }
      return null;
    }

    try {
      switch (method) {
        case 'initialize': {
          const requestedVersion = typeof params?.protocolVersion === 'string' ? params.protocolVersion : '';
          const protocolVersion = SUPPORTED_PROTOCOL_VERSIONS.includes(requestedVersion)
            ? requestedVersion
            : SUPPORTED_PROTOCOL_VERSIONS[0];

          return this._makeResult(id, {
            protocolVersion,
            capabilities: {
              tools: { listChanged: false },
            },
            serverInfo: {
              name: SERVER_NAME,
              version: SERVER_VERSION,
            },
            instructions:
              'RelayMesh v2.0.0 Local Control MCP Server. Inspect cluster health, list exit nodes, obtain zero-DNS-leak socks5h:///http:// proxy endpoints, launch isolated anti-leak browsers, toggle fail-closed Kill Switch, and list registered apps/services.',
          });
        }

        case 'ping':
          return this._makeResult(id, {});

        case 'tools/list':
          return this._makeResult(id, { tools: TOOL_DEFINITIONS });

        case 'tools/call': {
          if (!params || typeof params !== 'object' || typeof params.name !== 'string' || !params.name.trim()) {
            return this._makeError(id, JSONRPC_ERRORS.INVALID_PARAMS, 'Invalid params: "name" (string) is required');
          }
          const toolName = params.name.trim();
          const handler = this.handlers[toolName];
          if (!handler) {
            return this._makeError(id, JSONRPC_ERRORS.INVALID_PARAMS, `Unknown tool: ${toolName}`);
          }
          if (params.arguments !== undefined && (typeof params.arguments !== 'object' || params.arguments === null || Array.isArray(params.arguments))) {
            return this._makeError(id, JSONRPC_ERRORS.INVALID_PARAMS, 'Invalid params: "arguments" must be an object');
          }

          try {
            const payload = await handler(params.arguments || {});
            return this._makeResult(id, {
              content: [{ type: 'text', text: JSON.stringify(payload, null, 2) }],
              isError: false,
            });
          } catch (err) {
            const message = err instanceof Error ? err.message : String(err);
            return this._makeResult(id, {
              content: [{ type: 'text', text: message }],
              isError: true,
            });
          }
        }

        default:
          return this._makeError(id, JSONRPC_ERRORS.METHOD_NOT_FOUND, `Method not found: ${method}`);
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      debugLog(`internal error handling ${method}: ${message}`);
      return this._makeError(id, JSONRPC_ERRORS.INTERNAL_ERROR, `Internal error: ${message}`);
    }
  }

  async _dispatchRaw(raw, framing) {
    let parsed;
    try {
      parsed = JSON.parse(raw);
    } catch {
      this.writeFrame(this._makeError(null, JSONRPC_ERRORS.PARSE_ERROR, 'Parse error: invalid JSON'), framing);
      return;
    }

    if (Array.isArray(parsed)) {
      if (parsed.length === 0) {
        this.writeFrame(this._makeError(null, JSONRPC_ERRORS.INVALID_REQUEST, 'Invalid Request: empty batch'), framing);
        return;
      }
      const responses = (await Promise.all(parsed.map((item) => this.handleMessageObject(item)))).filter(Boolean);
      if (responses.length > 0) {
        this.writeFrame(responses, framing);
      }
      return;
    }

    const response = await this.handleMessageObject(parsed);
    if (response) {
      this.writeFrame(response, framing);
    }
  }

  start() {
    const parser = new StdioMessageParser(
      (raw, framing) => {
        const task = this._dispatchRaw(raw, framing)
          .catch((err) => {
            debugLog(`unhandled dispatch error: ${err instanceof Error ? err.message : String(err)}`);
          })
          .finally(() => {
            this.inFlight.delete(task);
          });
        this.inFlight.add(task);
      },
      (err, framing) => {
        this.writeFrame(this._makeError(null, JSONRPC_ERRORS.PARSE_ERROR, `Parse error: ${err.message}`), framing);
      },
    );

    this.input.on('data', (chunk) => parser.push(chunk));
    this.input.on('end', () => {
      parser.end();
      Promise.allSettled([...this.inFlight]).then(() => {
        debugLog('stdin closed, exiting cleanly');
        if (typeof this.onClose === 'function') {
          this.onClose();
        }
      });
    });
    this.input.on('error', (err) => {
      debugLog(`stdin error: ${err.message}`);
    });
    this.input.resume();
  }
}

// Auto-start when executed directly via `node sdk/mcp/relaymesh-mcp.mjs`
const isMain =
  process.argv[1] &&
  path.resolve(process.argv[1]) === path.resolve(fileURLToPath(import.meta.url));

if (isMain) {
  const server = new RelayMeshMcpServer({
    onClose: () => process.exit(0),
  });
  server.start();

  const shutdown = () => {
    process.exit(0);
  };
  process.on('SIGINT', shutdown);
  process.on('SIGTERM', shutdown);
}
