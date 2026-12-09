import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { PassThrough } from 'node:stream';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  RelayMeshMcpServer,
  StdioMessageParser,
  normalizeApiBase,
  toHttpProxyUrl,
  toSocks5hUrl,
} from './relaymesh-mcp.mjs';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const MCP_SERVER_PATH = path.join(__dirname, 'relaymesh-mcp.mjs');

const TEST_TOKEN = 'rmk_test_token_0123456789abcdef';

/**
 * Create a local mock HTTP server faithfully implementing RelayMesh's real
 * /api/v1/* endpoints from internal/extensions/api_server.go.
 */
async function startMockRelayMeshServer(initialToken = TEST_TOKEN) {
  let activeToken = initialToken;
  const requests = [];

  const state = {
    stats: {
      totalNodes: 3,
      onlineNodes: 2,
      offlineNodes: 1,
      totalActiveStreams: 7,
      totalTxBps: 12000,
      totalRxBps: 84000,
      totalTxBytes: 1024000,
      totalRxBytes: 8192000,
      avgRttMs: 31,
      relayConnected: true,
      connectionState: 'connected',
      lastError: '',
      relayAddr: 'relay.example.com:33000',
      relayControlAddr: 'relay.example.com:33000',
      relayId: 'relay-example-01',
      certFingerprint: 'aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899',
      tlsMode: 'pinned',
      unifiedProxyPort: 18080,
      extensionApiPort: 19800,
      globalKillSwitch: false,
      runningApps: 1,
      uptimeSec: 3600,
      version: '2.0.0',
    },
    nodes: new Map([
      [
        'node-tokyo-01',
        {
          id: 'node-tokyo-01',
          name: 'Tokyo-01',
          alias: 'JP Primary',
          group: 'asia',
          tags: ['prod', 'fast'],
          status: 'online',
          simulated: false,
          exitIp: '203.0.113.10',
          country: 'JP',
          city: 'Tokyo',
          isp: 'ExampleNet JP',
          os: 'linux',
          arch: 'amd64',
          agentVersion: '2.0.0',
          hostname: 'tokyo-exit-01',
          relayId: 'relay-example-01',
          rttMs: 28,
          txBytes: 512000,
          rxBytes: 4096000,
          txBps: 6000,
          rxBps: 42000,
          activeStreams: 4,
          totalStreams: 120,
          connectedAt: 1733680000000,
          lastHeartbeat: 1733681480000,
          localPort: 21001,
          killSwitch: false,
          bandwidthLimitKbps: 0,
          notes: '',
          boundInstances: 1,
          allowedApps: ['exit-proxy', 'builtin-browser'],
          appPolicies: {
            'exit-proxy': true,
            'builtin-browser': true,
            'builtin-remote-desktop': false,
            'builtin-remote-shell': false,
          },
        },
      ],
      [
        'node-ny-01',
        {
          id: 'node-ny-01',
          name: 'NewYork-01',
          alias: 'US Backup',
          group: 'us',
          tags: ['staging'],
          status: 'offline',
          simulated: false,
          exitIp: '198.51.100.77',
          country: 'US',
          city: 'New York',
          isp: 'ExampleNet US',
          os: 'windows',
          arch: 'amd64',
          agentVersion: '2.0.0',
          hostname: 'ny-exit-01',
          relayId: 'relay-example-01',
          rttMs: 0,
          localPort: 0,
          killSwitch: false,
          bandwidthLimitKbps: 0,
          notes: '',
          boundInstances: 0,
          allowedApps: ['exit-proxy'],
          appPolicies: { 'exit-proxy': true },
        },
      ],
      [
        'node-sim-01',
        {
          id: 'node-sim-01',
          name: 'Simulated-Bench-01',
          alias: '',
          group: 'bench',
          tags: ['sim'],
          status: 'online',
          simulated: true,
          exitIp: '192.0.2.55',
          country: 'SG',
          city: 'Singapore',
          isp: 'Virtual',
          os: 'linux',
          arch: 'arm64',
          agentVersion: '2.0.0',
          hostname: 'sim-01',
          relayId: 'relay-example-01',
          rttMs: 5,
          localPort: 0,
          killSwitch: false,
          bandwidthLimitKbps: 0,
          notes: '',
          boundInstances: 0,
          allowedApps: ['exit-proxy'],
          appPolicies: { 'exit-proxy': true },
        },
      ],
    ]),
    apps: [
      {
        id: 'builtin-browser',
        name: 'Isolated Browser',
        category: 'browser',
        description: 'Anti-leak Chromium/Edge browser with isolated profile and remote DNS.',
        adapterMode: 'browser',
        isolatedProfile: true,
        builtin: true,
        executable: '',
      },
      {
        id: 'builtin-proxy-terminal',
        name: 'Proxy Terminal',
        category: 'cli',
        description: 'Pre-configured proxy shell with HTTP_PROXY/ALL_PROXY.',
        adapterMode: 'env',
        isolatedProfile: false,
        builtin: true,
        executable: 'bash',
      },
    ],
    catalogApps: [
      {
        id: 'exit-proxy',
        name: 'Egress Proxy',
        category: 'network',
        version: '2.0.0',
        source: 'builtin',
        enabled: true,
        defaultAllowed: true,
        riskLevel: 'low',
        accessMode: 'egress_proxy',
        protocolHint: 'socks5-http',
        description: 'Public egress SOCKS5h/HTTP proxy guarded by Anti-SSRF.',
      },
      {
        id: 'builtin-browser',
        name: 'Isolated Browser Channel',
        category: 'browser',
        version: '2.0.0',
        source: 'builtin',
        enabled: true,
        defaultAllowed: true,
        riskLevel: 'low',
        accessMode: 'egress_proxy',
        protocolHint: 'browser',
        description: 'Isolated anti-leak browser egress channel.',
      },
      {
        id: 'builtin-remote-desktop',
        name: 'Built-in Remote Desktop',
        category: 'remote-access',
        version: '2.0.0',
        source: 'builtin',
        enabled: true,
        defaultAllowed: false,
        riskLevel: 'high',
        accessMode: 'builtin_remote_desktop',
        protocolHint: 'remote-desktop',
        description: 'Zero-trust default-deny encrypted remote desktop.',
      },
    ],
    extensions: [
      {
        id: 'ext-audit',
        name: 'Audit Logger',
        version: '1.0.0',
        enabled: true,
        description: 'Records node events.',
        events: ['node.online', 'app.launched'],
        nodeActions: [{ id: 'ping-check', label: 'Ping Check', kind: 'webhook' }],
      },
    ],
  };

  function sendJson(res, status, payload) {
    const body = JSON.stringify(payload);
    res.writeHead(status, {
      'Content-Type': 'application/json; charset=utf-8',
      'Content-Length': Buffer.byteLength(body, 'utf8'),
    });
    res.end(body);
  }

  function readJsonBody(req) {
    return new Promise((resolve, reject) => {
      const chunks = [];
      req.on('data', (c) => chunks.push(c));
      req.on('end', () => {
        const raw = Buffer.concat(chunks).toString('utf8').trim();
        if (!raw) {
          resolve({});
          return;
        }
        try {
          resolve(JSON.parse(raw));
        } catch (err) {
          reject(err);
        }
      });
      req.on('error', reject);
    });
  }

  const server = http.createServer(async (req, res) => {
    const urlObj = new URL(req.url, 'http://127.0.0.1');
    const pathname = urlObj.pathname;
    requests.push({ method: req.method, path: pathname, query: Object.fromEntries(urlObj.searchParams.entries()) });

    // Public unauthenticated route (matching internal/extensions/api_server.go:491)
    if (req.method === 'GET' && pathname === '/api/v1/health') {
      return sendJson(res, 200, {
        status: 'ok',
        apiVersion: 'v1',
        protocolVersion: '2.0.0',
        timestamp: Date.now(),
        uptimeSec: state.stats.uptimeSec,
      });
    }

    // Auth check for all other /api/v1/* endpoints
    const authHeader = String(req.headers.authorization || '');
    const bearer = authHeader.toLowerCase().startsWith('bearer ') ? authHeader.slice(7).trim() : '';
    if (bearer !== activeToken) {
      return sendJson(res, 401, { error: 'unauthorized: valid Bearer API key required' });
    }

    if (req.method === 'GET' && pathname === '/api/v1/stats') {
      return sendJson(res, 200, state.stats);
    }

    if (req.method === 'GET' && pathname === '/api/v1/nodes') {
      const statusFilter = (urlObj.searchParams.get('status') || '').toLowerCase();
      const groupFilter = (urlObj.searchParams.get('group') || '').toLowerCase();
      const tagFilter = (urlObj.searchParams.get('tag') || '').toLowerCase();
      const qFilter = (urlObj.searchParams.get('q') || '').toLowerCase();

      const filtered = [...state.nodes.values()].filter((n) => {
        if (statusFilter && n.status.toLowerCase() !== statusFilter) return false;
        if (groupFilter && n.group.toLowerCase() !== groupFilter) return false;
        if (tagFilter && !n.tags.some((t) => t.toLowerCase() === tagFilter)) return false;
        if (qFilter) {
          const hay = [n.id, n.name, n.alias, n.exitIp, n.country, n.city, n.isp].join(' ').toLowerCase();
          if (!hay.includes(qFilter)) return false;
        }
        return true;
      });
      return sendJson(res, 200, { nodes: filtered, total: filtered.length });
    }

    const nodePortMatch = /^\/api\/v1\/nodes\/([^/]+)\/port$/.exec(pathname);
    if (nodePortMatch && req.method === 'POST') {
      const id = decodeURIComponent(nodePortMatch[1]);
      const node = state.nodes.get(id);
      if (!node) return sendJson(res, 404, { error: `node ${id} not found` });
      const body = await readJsonBody(req);
      const port = body.preferredPort > 0 ? body.preferredPort : node.localPort || 21088;
      node.localPort = port;
      // Intentionally return socks5:// like app.go:752 to verify MCP upgrades to socks5h://
      return sendJson(res, 200, {
        nodeId: id,
        localPort: port,
        proxyUrl: `socks5://127.0.0.1:${port}`,
        socksProxyUrl: `socks5://127.0.0.1:${port}`,
        httpProxyUrl: `http://127.0.0.1:${port}`,
        unifiedProxyUrl: `socks5://${id}:gatewaytok@127.0.0.1:${state.stats.unifiedProxyPort}`,
      });
    }

    const nodeMatch = /^\/api\/v1\/nodes\/([^/]+)$/.exec(pathname);
    if (nodeMatch) {
      const id = decodeURIComponent(nodeMatch[1]);
      const node = state.nodes.get(id);
      if (!node) return sendJson(res, 404, { error: 'node not found' });

      if (req.method === 'GET') {
        return sendJson(res, 200, node);
      }
      if (req.method === 'PATCH') {
        const body = await readJsonBody(req);
        if (typeof body.killSwitch === 'boolean') node.killSwitch = body.killSwitch;
        if (typeof body.alias === 'string') node.alias = body.alias;
        if (typeof body.group === 'string') node.group = body.group;
        return sendJson(res, 200, node);
      }
    }

    if (req.method === 'POST' && pathname === '/api/v1/instances/launch') {
      const body = await readJsonBody(req);
      if (!body.appId || !body.nodeId) {
        return sendJson(res, 400, { error: 'appId and nodeId are required' });
      }
      const node = state.nodes.get(body.nodeId);
      if (!node) return sendJson(res, 404, { error: `node ${body.nodeId} not found` });
      const port = node.localPort || 21099;
      return sendJson(res, 201, {
        instanceId: 'inst-browser-001',
        appId: body.appId,
        appName: 'Isolated Browser',
        category: 'browser',
        nodeId: node.id,
        nodeName: node.alias || node.name,
        exitIp: node.exitIp,
        localPort: port,
        proxyUrl: `socks5://127.0.0.1:${port}`,
        httpProxyUrl: `http://127.0.0.1:${port}`,
        pid: 4242,
        status: 'running',
        startedAt: 1733681500000,
        profileDir: `/tmp/relaymesh/profiles/${node.id}`,
        windowTitle: `RelayMesh | ${node.alias || node.name} (${node.exitIp})`,
        startUrlReceived: body.startUrl || '',
      });
    }

    if (req.method === 'GET' && pathname === '/api/v1/apps') {
      return sendJson(res, 200, { apps: state.apps, total: state.apps.length });
    }

    if (req.method === 'GET' && pathname === '/api/v1/catalog/apps') {
      return sendJson(res, 200, { apps: state.catalogApps });
    }

    if (req.method === 'GET' && pathname === '/api/v1/extensions') {
      return sendJson(res, 200, { extensions: state.extensions, total: state.extensions.length });
    }

    return sendJson(res, 404, { error: `unhandled route ${req.method} ${pathname}` });
  });

  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();

  return {
    baseUrl: `http://127.0.0.1:${port}`,
    state,
    requests,
    setToken(newToken) {
      activeToken = newToken;
    },
    async close() {
      await new Promise((resolve) => server.close(resolve));
    },
  };
}

/**
 * Spawn relaymesh-mcp.mjs over stdio with a clean JSON-RPC request/response harness.
 */
function spawnMcpClient(envOverrides = {}) {
  const child = spawn(process.execPath, [MCP_SERVER_PATH], {
    env: {
      ...process.env,
      RELAYMESH_DISABLE_AUTO_KEY: '1',
      ...envOverrides,
    },
    stdio: ['pipe', 'pipe', 'pipe'],
  });

  let stdoutBuf = '';
  let stderrText = '';
  const pending = new Map();
  const unsolicited = [];

  child.stderr.on('data', (chunk) => {
    stderrText += chunk.toString('utf8');
  });

  child.stdout.on('data', (chunk) => {
    stdoutBuf += chunk.toString('utf8');
    let nl;
    while ((nl = stdoutBuf.indexOf('\n')) !== -1) {
      const line = stdoutBuf.slice(0, nl).trim();
      stdoutBuf = stdoutBuf.slice(nl + 1);
      if (!line) continue;
      const msg = JSON.parse(line);
      if (Object.prototype.hasOwnProperty.call(msg, 'id') && pending.has(msg.id)) {
        const { resolve, timer } = pending.get(msg.id);
        clearTimeout(timer);
        pending.delete(msg.id);
        resolve(msg);
      } else {
        unsolicited.push(msg);
      }
    }
  });

  function request(msg, timeoutMs = 5000) {
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        pending.delete(msg.id);
        reject(new Error(`Timed out waiting for MCP response to id=${msg.id} (stderr: ${stderrText})`));
      }, timeoutMs);
      pending.set(msg.id, { resolve, timer });
      child.stdin.write(`${JSON.stringify(msg)}\n`);
    });
  }

  function notify(msg) {
    child.stdin.write(`${JSON.stringify(msg)}\n`);
  }

  async function close() {
    child.stdin.end();
    await new Promise((resolve) => {
      if (child.exitCode !== null) return resolve();
      child.once('exit', resolve);
      setTimeout(() => {
        if (child.exitCode === null) child.kill();
        resolve();
      }, 2000);
    });
  }

  return {
    child,
    request,
    notify,
    close,
    get stderr() {
      return stderrText;
    },
    get unsolicited() {
      return unsolicited;
    },
  };
}

async function getUnusedLocalPort() {
  const srv = net.createServer();
  await new Promise((resolve) => srv.listen(0, '127.0.0.1', resolve));
  const { port } = srv.address();
  await new Promise((resolve) => srv.close(resolve));
  return port;
}

test('MCP stdio lifecycle, tools/list, and all 6 tools against mock RelayMesh API', async () => {
  const mock = await startMockRelayMeshServer();
  const mcp = spawnMcpClient({
    RELAYMESH_API_BASE: mock.baseUrl,
    RELAYMESH_API_TOKEN: TEST_TOKEN,
  });

  try {
    // 1. initialize (MCP 2025-03-26)
    const initResp = await mcp.request({
      jsonrpc: '2.0',
      id: 0, // Also verifies falsy id === 0 handling per JSON-RPC 2.0
      method: 'initialize',
      params: {
        protocolVersion: '2025-03-26',
        capabilities: {},
        clientInfo: { name: 'test-suite', version: '1.0.0' },
      },
    });
    assert.equal(initResp.jsonrpc, '2.0');
    assert.equal(initResp.id, 0);
    assert.equal(initResp.result.protocolVersion, '2025-03-26');
    assert.equal(initResp.result.serverInfo.name, 'relaymesh-mcp');
    assert.equal(initResp.result.serverInfo.version, '2.0.0');
    assert.ok(initResp.result.capabilities.tools);

    // 2. notifications/initialized must NOT emit any response
    mcp.notify({ jsonrpc: '2.0', method: 'notifications/initialized' });

    // 3. ping
    const pingResp = await mcp.request({ jsonrpc: '2.0', id: 1, method: 'ping' });
    assert.deepEqual(pingResp.result, {});
    assert.equal(mcp.unsolicited.length, 0);

    // 4. tools/list
    const listResp = await mcp.request({ jsonrpc: '2.0', id: 2, method: 'tools/list' });
    const toolNames = listResp.result.tools.map((t) => t.name);
    assert.deepEqual(toolNames, [
      'relaymesh_health',
      'relaymesh_list_nodes',
      'relaymesh_get_proxy_endpoint',
      'relaymesh_launch_isolated_browser',
      'relaymesh_toggle_kill_switch',
      'relaymesh_list_apps',
    ]);

    // 5. Tool: relaymesh_health
    const healthResp = await mcp.request({
      jsonrpc: '2.0',
      id: 3,
      method: 'tools/call',
      params: { name: 'relaymesh_health', arguments: {} },
    });
    assert.equal(healthResp.result.isError, false);
    const healthData = JSON.parse(healthResp.result.content[0].text);
    assert.equal(healthData.ok, true);
    assert.equal(healthData.health.protocolVersion, '2.0.0');
    assert.equal(healthData.relay.connected, true);
    assert.equal(healthData.relay.tlsMode, 'pinned');
    assert.equal(healthData.cluster.unifiedProxyPort, 18080);
    assert.equal(healthData.cluster.globalKillSwitch, false);

    // 6. Tool: relaymesh_list_nodes (all + filtered + realOnly)
    const allNodesResp = await mcp.request({
      jsonrpc: '2.0',
      id: 4,
      method: 'tools/call',
      params: { name: 'relaymesh_list_nodes', arguments: {} },
    });
    assert.equal(allNodesResp.result.isError, false);
    const allNodesData = JSON.parse(allNodesResp.result.content[0].text);
    assert.equal(allNodesData.total, 3);
    assert.equal(allNodesData.onlineCount, 2);

    const realOnlineResp = await mcp.request({
      jsonrpc: '2.0',
      id: 5,
      method: 'tools/call',
      params: {
        name: 'relaymesh_list_nodes',
        arguments: { status: 'online', tag: 'prod', q: 'tokyo', realOnly: true },
      },
    });
    const realOnlineData = JSON.parse(realOnlineResp.result.content[0].text);
    assert.equal(realOnlineData.total, 1);
    assert.equal(realOnlineData.nodes[0].id, 'node-tokyo-01');
    assert.equal(realOnlineData.nodes[0].region, 'JP / Tokyo');
    assert.equal(realOnlineData.nodes[0].exitIp, '203.0.113.10');
    assert.equal(realOnlineData.nodes[0].rttMs, 28);
    assert.equal(realOnlineData.nodes[0].localPort, 21001);
    assert.equal(realOnlineData.nodes[0].simulated, false);
    assert.deepEqual(realOnlineData.nodes[0].capabilities.allowedApps, ['exit-proxy', 'builtin-browser']);

    // 7. Tool: relaymesh_get_proxy_endpoint (dedicated mode upgrades socks5:// -> socks5h://)
    const dedProxyResp = await mcp.request({
      jsonrpc: '2.0',
      id: 6,
      method: 'tools/call',
      params: {
        name: 'relaymesh_get_proxy_endpoint',
        arguments: { nodeId: 'node-tokyo-01', mode: 'dedicated', preferredPort: 21555 },
      },
    });
    assert.equal(dedProxyResp.result.isError, false);
    const dedProxyData = JSON.parse(dedProxyResp.result.content[0].text);
    assert.equal(dedProxyData.mode, 'dedicated');
    assert.equal(dedProxyData.zeroDnsLeak, true);
    assert.equal(dedProxyData.localPort, 21555);
    assert.equal(dedProxyData.socks5hUrl, 'socks5h://127.0.0.1:21555');
    assert.equal(dedProxyData.httpProxyUrl, 'http://127.0.0.1:21555');
    assert.equal(dedProxyData.unifiedSocks5hUrl, 'socks5h://node-tokyo-01:gatewaytok@127.0.0.1:18080');
    assert.equal(dedProxyData.unifiedHttpProxyUrl, 'http://node-tokyo-01:gatewaytok@127.0.0.1:18080');

    // 8. Tool: relaymesh_get_proxy_endpoint (unified mode does NOT allocate a dedicated port & warns on offline node)
    const portPostCountBefore = mock.requests.filter((r) => r.method === 'POST' && r.path.endsWith('/port')).length;
    const uniProxyResp = await mcp.request({
      jsonrpc: '2.0',
      id: 7,
      method: 'tools/call',
      params: {
        name: 'relaymesh_get_proxy_endpoint',
        arguments: { nodeId: 'node-ny-01', mode: 'unified' },
      },
    });
    const portPostCountAfter = mock.requests.filter((r) => r.method === 'POST' && r.path.endsWith('/port')).length;
    assert.equal(portPostCountAfter, portPostCountBefore);
    const uniProxyData = JSON.parse(uniProxyResp.result.content[0].text);
    assert.equal(uniProxyData.mode, 'unified');
    assert.equal(uniProxyData.socks5hUrl, 'socks5h://node-ny-01:x@127.0.0.1:18080');
    assert.equal(uniProxyData.httpProxyUrl, 'http://node-ny-01:x@127.0.0.1:18080');
    assert.ok(uniProxyData.warnings.some((w) => w.includes('offline')));

    // 9. Tool: relaymesh_launch_isolated_browser
    const browserResp = await mcp.request({
      jsonrpc: '2.0',
      id: 8,
      method: 'tools/call',
      params: {
        name: 'relaymesh_launch_isolated_browser',
        arguments: {
          nodeId: 'node-tokyo-01',
          startUrl: 'https://ipinfo.io/json',
          extraArgs: ['--window-size=1280,800'],
        },
      },
    });
    assert.equal(browserResp.result.isError, false);
    const browserData = JSON.parse(browserResp.result.content[0].text);
    assert.equal(browserData.launched, true);
    assert.equal(browserData.instanceId, 'inst-browser-001');
    assert.equal(browserData.appId, 'builtin-browser');
    assert.equal(browserData.nodeId, 'node-tokyo-01');
    assert.equal(browserData.pid, 4242);
    assert.equal(browserData.socks5hUrl, 'socks5h://127.0.0.1:21555');

    // Invalid startUrl scheme returns clean isError: true
    const badUrlResp = await mcp.request({
      jsonrpc: '2.0',
      id: 9,
      method: 'tools/call',
      params: {
        name: 'relaymesh_launch_isolated_browser',
        arguments: { nodeId: 'node-tokyo-01', startUrl: 'javascript:alert(1)' },
      },
    });
    assert.equal(badUrlResp.result.isError, true);
    assert.match(badUrlResp.result.content[0].text, /startUrl/);

    // 10. Tool: relaymesh_toggle_kill_switch (inspect -> single node -> fleet-wide ON -> fleet-wide OFF)
    const ksInspectResp = await mcp.request({
      jsonrpc: '2.0',
      id: 10,
      method: 'tools/call',
      params: { name: 'relaymesh_toggle_kill_switch', arguments: {} },
    });
    const ksInspect = JSON.parse(ksInspectResp.result.content[0].text);
    assert.equal(ksInspect.action, 'inspect');
    assert.equal(ksInspect.globalKillSwitch, false);
    assert.equal(ksInspect.blockedNodesCount, 0);

    const ksNodeOnResp = await mcp.request({
      jsonrpc: '2.0',
      id: 11,
      method: 'tools/call',
      params: { name: 'relaymesh_toggle_kill_switch', arguments: { nodeId: 'node-tokyo-01', enabled: true } },
    });
    const ksNodeOn = JSON.parse(ksNodeOnResp.result.content[0].text);
    assert.equal(ksNodeOn.ok, true);
    assert.equal(ksNodeOn.scope, 'node');
    assert.equal(ksNodeOn.node.killSwitch, true);
    assert.equal(mock.state.nodes.get('node-tokyo-01').killSwitch, true);

    const ksFleetOnResp = await mcp.request({
      jsonrpc: '2.0',
      id: 12,
      method: 'tools/call',
      params: { name: 'relaymesh_toggle_kill_switch', arguments: { enabled: true } },
    });
    const ksFleetOn = JSON.parse(ksFleetOnResp.result.content[0].text);
    assert.equal(ksFleetOn.ok, true);
    assert.equal(ksFleetOn.scope, 'fleet');
    assert.equal(ksFleetOn.updatedCount, 3);
    for (const node of mock.state.nodes.values()) {
      assert.equal(node.killSwitch, true);
    }

    const ksFleetOffResp = await mcp.request({
      jsonrpc: '2.0',
      id: 13,
      method: 'tools/call',
      params: { name: 'relaymesh_toggle_kill_switch', arguments: { enabled: false } },
    });
    const ksFleetOff = JSON.parse(ksFleetOffResp.result.content[0].text);
    assert.equal(ksFleetOff.ok, true);
    assert.equal(ksFleetOff.action, 'disabled');
    for (const node of mock.state.nodes.values()) {
      assert.equal(node.killSwitch, false);
    }

    // 11. Tool: relaymesh_list_apps (all + category filter)
    const appsResp = await mcp.request({
      jsonrpc: '2.0',
      id: 14,
      method: 'tools/call',
      params: { name: 'relaymesh_list_apps', arguments: {} },
    });
    assert.equal(appsResp.result.isError, false);
    const appsData = JSON.parse(appsResp.result.content[0].text);
    assert.equal(appsData.appTemplatesTotal, 2);
    assert.equal(appsData.catalogServicesTotal, 3);
    assert.equal(appsData.extensionsTotal, 1);

    const browserAppsResp = await mcp.request({
      jsonrpc: '2.0',
      id: 15,
      method: 'tools/call',
      params: { name: 'relaymesh_list_apps', arguments: { category: 'browser', includeExtensions: false } },
    });
    const browserAppsData = JSON.parse(browserAppsResp.result.content[0].text);
    assert.equal(browserAppsData.appTemplatesTotal, 1);
    assert.equal(browserAppsData.appTemplates[0].id, 'builtin-browser');
    assert.equal(browserAppsData.catalogServicesTotal, 1);
    assert.equal(browserAppsData.extensions, undefined);

    // 12. JSON-RPC protocol errors: unknown method & unknown tool
    const unknownMethod = await mcp.request({ jsonrpc: '2.0', id: 16, method: 'nonexistent/method' });
    assert.equal(unknownMethod.error.code, -32601);

    const unknownTool = await mcp.request({
      jsonrpc: '2.0',
      id: 17,
      method: 'tools/call',
      params: { name: 'relaymesh_does_not_exist', arguments: {} },
    });
    assert.equal(unknownTool.error.code, -32602);

    // Confirm stdout remained clean and stderr produced no unexpected noise
    assert.equal(mcp.stderr, '');
  } finally {
    await mcp.close();
    await mock.close();
  }
});

test('MCP handles offline RelayMesh daemon with clear actionable guidance', async () => {
  const closedPort = await getUnusedLocalPort();
  const mcp = spawnMcpClient({
    RELAYMESH_API_BASE: `http://127.0.0.1:${closedPort}`,
    RELAYMESH_API_TOKEN: TEST_TOKEN,
    RELAYMESH_API_TIMEOUT_MS: '2000',
  });

  try {
    const resp = await mcp.request({
      jsonrpc: '2.0',
      id: 1,
      method: 'tools/call',
      params: { name: 'relaymesh_health', arguments: {} },
    });
    assert.equal(resp.result.isError, true);
    const msg = resp.result.content[0].text;
    assert.match(msg, /unreachable/i);
    assert.match(msg, /RelayMesh/);
    assert.match(msg, /relaymesh-local-daemon/);
  } finally {
    await mcp.close();
  }
});

test('MCP auto-loads api_key.txt from RELAYMESH_DATA_DIR and retries transparently on key rotation', async () => {
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'relaymesh-mcp-test-'));
  const keyFile = path.join(tmpDir, 'api_key.txt');
  const keyV1 = 'rmk_initial_file_key_111111';
  const keyV2 = 'rmk_rotated_file_key_222222';
  fs.writeFileSync(keyFile, `${keyV1}\n`, 'utf8');

  const mock = await startMockRelayMeshServer(keyV1);
  const mcp = spawnMcpClient({
    RELAYMESH_API_BASE: mock.baseUrl,
    RELAYMESH_DATA_DIR: tmpDir,
    RELAYMESH_DISABLE_AUTO_KEY: '0',
    RELAYMESH_API_TOKEN: '',
    RELAYMESH_API_KEY: '',
  });

  try {
    // First call authenticates using api_key.txt v1
    const first = await mcp.request({
      jsonrpc: '2.0',
      id: 1,
      method: 'tools/call',
      params: { name: 'relaymesh_list_nodes', arguments: {} },
    });
    assert.equal(first.result.isError, false);
    assert.equal(JSON.parse(first.result.content[0].text).total, 3);

    // Rotate API key on server & disk; next request should hit 401, re-read api_key.txt, and succeed!
    mock.setToken(keyV2);
    fs.writeFileSync(keyFile, `${keyV2}\n`, 'utf8');

    const second = await mcp.request({
      jsonrpc: '2.0',
      id: 2,
      method: 'tools/call',
      params: { name: 'relaymesh_list_nodes', arguments: { status: 'online' } },
    });
    assert.equal(second.result.isError, false);
    assert.equal(JSON.parse(second.result.content[0].text).total, 2);
  } finally {
    await mcp.close();
    await mock.close();
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});

test('MCP supports Content-Length stdio framing and degrades health gracefully without auth token', async () => {
  const mock = await startMockRelayMeshServer();
  const child = spawn(process.execPath, [MCP_SERVER_PATH], {
    env: {
      ...process.env,
      RELAYMESH_API_BASE: mock.baseUrl,
      RELAYMESH_DISABLE_AUTO_KEY: '1',
      RELAYMESH_API_TOKEN: '',
      RELAYMESH_API_KEY: '',
    },
    stdio: ['pipe', 'pipe', 'pipe'],
  });

  function sendContentLength(obj) {
    const payload = JSON.stringify(obj);
    const len = Buffer.byteLength(payload, 'utf8');
    child.stdin.write(`Content-Length: ${len}\r\n\r\n${payload}`);
  }

  let rxBuf = Buffer.alloc(0);
  const frames = [];
  let waitResolve = null;

  child.stdout.on('data', (chunk) => {
    rxBuf = Buffer.concat([rxBuf, chunk]);
    while (true) {
      const sep = rxBuf.indexOf('\r\n\r\n');
      if (sep === -1) break;
      const hdr = rxBuf.subarray(0, sep).toString('ascii');
      const m = /Content-Length:\s*(\d+)/i.exec(hdr);
      assert.ok(m, `Expected Content-Length header, got: ${hdr}`);
      const len = Number.parseInt(m[1], 10);
      const total = sep + 4 + len;
      if (rxBuf.length < total) break;
      const body = rxBuf.subarray(sep + 4, total).toString('utf8');
      rxBuf = rxBuf.subarray(total);
      frames.push(JSON.parse(body));
      if (waitResolve) {
        const fn = waitResolve;
        waitResolve = null;
        fn();
      }
    }
  });

  async function nextFrame() {
    if (frames.length > 0) return frames.shift();
    await new Promise((resolve, reject) => {
      const t = setTimeout(() => reject(new Error('Timed out waiting for Content-Length frame')), 5000);
      waitResolve = () => {
        clearTimeout(t);
        resolve();
      };
    });
    return frames.shift();
  }

  try {
    sendContentLength({
      jsonrpc: '2.0',
      id: 1,
      method: 'initialize',
      params: { protocolVersion: '2024-11-05', capabilities: {}, clientInfo: { name: 'cl-test', version: '1.0' } },
    });
    const init = await nextFrame();
    assert.equal(init.result.protocolVersion, '2024-11-05');

    // relaymesh_health succeeds even without token (returns health + statsWarning)
    sendContentLength({
      jsonrpc: '2.0',
      id: 2,
      method: 'tools/call',
      params: { name: 'relaymesh_health', arguments: {} },
    });
    const health = await nextFrame();
    assert.equal(health.result.isError, false);
    const parsedHealth = JSON.parse(health.result.content[0].text);
    assert.equal(parsedHealth.ok, true);
    assert.match(parsedHealth.statsWarning, /RELAYMESH_API_TOKEN/);
  } finally {
    child.stdin.end();
    await new Promise((resolve) => child.once('exit', resolve));
    await mock.close();
  }
});

test('StdioMessageParser handles split multi-byte UTF-8 chunks, Content-Type headers, and malformed JSON recovery', async () => {
  const received = [];
  const errors = [];
  const parser = new StdioMessageParser(
    (raw, framing) => received.push({ raw, framing }),
    (err, framing) => errors.push({ err, framing }),
  );

  // Split a Content-Type + Content-Length frame containing multi-byte UTF-8 right across byte boundaries
  const payload = JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'ping', params: { label: '东京节点-测试' } });
  const byteLen = Buffer.byteLength(payload, 'utf8');
  const fullFrame = Buffer.from(
    `Content-Type: application/vscode-jsonrpc; charset=utf-8\r\nContent-Length: ${byteLen}\r\n\r\n${payload}`,
    'utf8',
  );
  parser.push(fullFrame.subarray(0, 12));
  parser.push(fullFrame.subarray(12, fullFrame.length - 7)); // splits inside multi-byte UTF-8
  parser.push(fullFrame.subarray(fullFrame.length - 7));

  // Follow with an NDJSON frame
  const ndjson = Buffer.from('{"jsonrpc":"2.0","id":2,"method":"ping"}\n', 'utf8');
  parser.push(ndjson.subarray(0, 15));
  parser.push(ndjson.subarray(15));
  parser.end();

  assert.equal(errors.length, 0);
  assert.equal(received.length, 2);
  assert.equal(received[0].framing, 'content-length');
  assert.equal(JSON.parse(received[0].raw).params.label, '东京节点-测试');
  assert.equal(received[1].framing, 'ndjson');
  assert.equal(JSON.parse(received[1].raw).id, 2);

  // Verify RelayMeshMcpServer recovers from malformed JSON and handles JSON-RPC batch cleanly
  const input = new PassThrough();
  const output = new PassThrough();
  const outLines = [];
  output.on('data', (chunk) => {
    for (const line of chunk.toString('utf8').split('\n')) {
      if (line.trim()) outLines.push(JSON.parse(line));
    }
  });

  const srv = new RelayMeshMcpServer({ input, output });
  srv.start();
  input.write('{bad json\n');
  input.write(
    JSON.stringify([
      { jsonrpc: '2.0', id: 10, method: 'ping' },
      { jsonrpc: '2.0', method: 'notifications/initialized' },
      { jsonrpc: '2.0', id: 11, method: 'tools/list' },
    ]) + '\n',
  );
  input.end();

  await new Promise((resolve) => setTimeout(resolve, 50));
  assert.equal(outLines.length, 2);
  assert.equal(outLines[0].error.code, -32700);
  assert.ok(Array.isArray(outLines[1]));
  assert.equal(outLines[1].length, 2);
  assert.equal(outLines[1][0].id, 10);
  assert.equal(outLines[1][1].id, 11);
});

test('URL normalization helpers and 401/404/validation errors never leak secrets', async () => {
  assert.equal(normalizeApiBase('http://127.0.0.1:19800/api/v1/'), 'http://127.0.0.1:19800');
  assert.equal(normalizeApiBase('http://127.0.0.1:19801/'), 'http://127.0.0.1:19801');
  assert.equal(toSocks5hUrl('socks5://127.0.0.1:21001'), 'socks5h://127.0.0.1:21001');
  assert.equal(toSocks5hUrl('socks5h://127.0.0.1:21001'), 'socks5h://127.0.0.1:21001');
  assert.equal(toHttpProxyUrl('socks5://node-a:x@127.0.0.1:1080'), 'http://node-a:x@127.0.0.1:1080');

  const secretWrongToken = 'rmk_super_secret_wrong_token_999';
  const mock = await startMockRelayMeshServer();
  const mcp = spawnMcpClient({
    RELAYMESH_API_BASE: `${mock.baseUrl}/api/v1`,
    RELAYMESH_API_TOKEN: secretWrongToken,
  });

  try {
    // 401 error must NOT echo secretWrongToken
    const unauth = await mcp.request({
      jsonrpc: '2.0',
      id: 1,
      method: 'tools/call',
      params: { name: 'relaymesh_list_nodes', arguments: {} },
    });
    assert.equal(unauth.result.isError, true);
    assert.match(unauth.result.content[0].text, /401/);
    assert.equal(unauth.result.content[0].text.includes(secretWrongToken), false);

    // Non-boolean enabled parameter fails validation cleanly
    const badKillSwitch = await mcp.request({
      jsonrpc: '2.0',
      id: 2,
      method: 'tools/call',
      params: { name: 'relaymesh_toggle_kill_switch', arguments: { enabled: 'yes' } },
    });
    assert.equal(badKillSwitch.result.isError, true);
    assert.match(badKillSwitch.result.content[0].text, /boolean/i);
  } finally {
    await mcp.close();
    await mock.close();
  }

  // 404 node not found with valid token
  const mock2 = await startMockRelayMeshServer();
  const mcp2 = spawnMcpClient({
    RELAYMESH_API_BASE: mock2.baseUrl,
    RELAYMESH_API_TOKEN: TEST_TOKEN,
  });
  try {
    const missingNode = await mcp2.request({
      jsonrpc: '2.0',
      id: 3,
      method: 'tools/call',
      params: { name: 'relaymesh_get_proxy_endpoint', arguments: { nodeId: 'node-nonexistent' } },
    });
    assert.equal(missingNode.result.isError, true);
    assert.match(missingNode.result.content[0].text, /404/);
  } finally {
    await mcp2.close();
    await mock2.close();
  }
});

