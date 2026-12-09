/**
 * RelayMesh Local Control API v1 — Zero-Dependency TypeScript SDK
 * Works in Node.js 20+, Deno, Bun, and modern browsers / WebViews.
 */

export interface NodeInfo {
  id: string;
  name: string;
  alias: string;
  group: string;
  tags: string[];
  status: 'online' | 'offline' | 'degraded' | string;
  simulated: boolean;
  exitIp: string;
  country: string;
  city: string;
  isp: string;
  os: string;
  arch: string;
  hostname: string;
  relayId: string;
  rttMs: number;
  txBytes: number;
  rxBytes: number;
  txBps: number;
  rxBps: number;
  activeStreams: number;
  totalStreams: number;
  connectedAt: number;
  lastHeartbeat: number;
  localPort: number;
  killSwitch: boolean;
  bandwidthLimitKbps: number;
  notes: string;
  boundInstances: number;
  historyRx?: number[];
  historyTx?: number[];
}

export interface ClusterStats {
  totalNodes: number;
  onlineNodes: number;
  offlineNodes: number;
  simulatedNodes: number;
  totalActiveStreams: number;
  totalTxBps: number;
  totalRxBps: number;
  totalTxBytes: number;
  totalRxBytes: number;
  avgRttMs: number;
  relayConnected: boolean;
  relayAddr: string;
  relayControlAddr: string;
  relayId: string;
  unifiedProxyPort: number;
  extensionApiPort: number;
  globalKillSwitch: boolean;
  runningApps: number;
  uptimeSec: number;
}

export interface ChannelConfigUpdate {
  alias?: string;
  group?: string;
  tags?: string[];
  notes?: string;
  killSwitch?: boolean;
  bandwidthLimitKbps?: number;
  localPort?: number;
}

export interface PortAllocResult {
  nodeId: string;
  localPort: number;
  proxyUrl: string;
  socksProxyUrl: string;
  httpProxyUrl: string;
  unifiedProxyUrl?: string;
}

export interface ProbeResult {
  nodeId: string;
  reachable: boolean;
  rttMs: number;
  error?: string;
}

export interface ChannelTestResult {
  nodeId: string;
  ok: boolean;
  exitIp?: string;
  statusCode?: number;
  latencyMs: number;
  targetUrl?: string;
  error?: string;
}

export interface StreamLogEntry {
  streamId: number;
  nodeId: string;
  targetHost: string;
  targetPort: number;
  protocol: string;
  status: string;
  dialMs: number;
  txBytes: number;
  rxBytes: number;
  startedAt: number;
  durationMs: number;
  error?: string;
}

export interface BrowserOptions {
  browserId?: string;
  disableWebRTC: boolean;
  injectBadge: boolean;
  customUserAgent?: string;
  timezone?: string;
  language?: string;
  startUrl?: string;
}

export interface AppTemplate {
  id?: string;
  name: string;
  category?: 'browser' | 'cli' | 'script' | 'desktop' | 'custom' | string;
  icon?: string;
  description?: string;
  executable?: string;
  argsTemplate?: string[];
  envTemplate?: Record<string, string>;
  adapterMode?: 'browser' | 'arg' | 'env' | 'unified' | string;
  isolatedProfile?: boolean;
  builtin?: boolean;
  browserOptions?: BrowserOptions;
}

export interface AppInstance {
  instanceId: string;
  appId: string;
  appName: string;
  category: string;
  nodeId: string;
  nodeName: string;
  exitIp: string;
  localPort: number;
  proxyUrl: string;
  httpProxyUrl: string;
  pid: number;
  status: 'running' | 'stopped' | 'error' | string;
  startedAt: number;
  stoppedAt?: number;
  profileDir?: string;
  windowTitle?: string;
  error?: string;
}

export interface LaunchInstanceRequest {
  appId: string;
  nodeId: string;
  startUrl?: string;
  extraArgs?: string[];
}

export interface NodeAction {
  id: string;
  label: string;
  icon?: string;
  description?: string;
  kind: 'webhook' | 'command' | 'url';
  endpoint?: string;
  method?: string;
  command?: string;
  args?: string[];
  headers?: Record<string, string>;
  confirm?: boolean;
}

export interface UIPanel {
  title: string;
  icon?: string;
  url: string;
}

export interface ExtensionManifest {
  id: string;
  name: string;
  version?: string;
  author?: string;
  description?: string;
  icon?: string;
  enabled: boolean;
  builtin?: boolean;
  homepage?: string;
  baseUrl?: string;
  webhookUrl?: string;
  webhookSecret?: string;
  panel?: UIPanel;
  permissions?: string[];
  events?: string[];
  nodeActions?: NodeAction[];
  settings?: Record<string, unknown>;
  updatedAt?: number;
}

export interface ManifestPatch {
  name?: string;
  description?: string;
  enabled?: boolean;
  baseUrl?: string;
  webhookUrl?: string;
  webhookSecret?: string;
  events?: string[];
  settings?: Record<string, unknown>;
}

export interface ActionResult {
  ok: boolean;
  extensionId: string;
  actionId: string;
  statusCode?: number;
  output?: string;
  data?: Record<string, unknown>;
  durationMs: number;
  error?: string;
}

export interface ExtensionEvent {
  id: string;
  type: string;
  timestamp: number;
  nodeId?: string;
  source?: string;
  data?: Record<string, unknown>;
}

export interface HealthResponse {
  status: string;
  apiVersion: string;
  protocolVersion: string;
  timestamp: number;
  uptimeSec: number;
}

export interface RelayMeshClientOptions {
  baseUrl?: string;
  apiKey: string;
  fetchImpl?: typeof fetch;
}

export interface EventStreamOptions {
  replay?: number;
  types?: string[];
  autoReconnect?: boolean;
  reconnectDelayMs?: number;
  onError?: (err: Event | Error) => void;
  onOpen?: () => void;
  onClose?: () => void;
}

export interface EventSubscription {
  close: () => void;
}

export class RelayMeshError extends Error {
  public readonly status: number;
  public readonly body: unknown;

  constructor(status: number, message: string, body?: unknown) {
    super(`RelayMesh API error (${status}): ${message}`);
    this.name = 'RelayMeshError';
    this.status = status;
    this.body = body;
  }
}

export class RelayMeshClient {
  private readonly baseUrl: string;
  private readonly apiKey: string;
  private readonly fetchFn: typeof fetch;

  constructor(options: RelayMeshClientOptions) {
    this.baseUrl = (options.baseUrl ?? 'http://127.0.0.1:19800').replace(/\/+$/, '');
    this.apiKey = options.apiKey;
    this.fetchFn = options.fetchImpl ?? globalThis.fetch.bind(globalThis);
  }

  private async request<T>(method: string, path: string, body?: unknown, auth = true): Promise<T> {
    const headers: Record<string, string> = {};
    if (auth && this.apiKey) {
      headers['Authorization'] = `Bearer ${this.apiKey}`;
    }
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }

    const resp = await this.fetchFn(`${this.baseUrl}${path}`, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });

    const text = await resp.text();
    let parsed: unknown = undefined;
    if (text) {
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = text;
      }
    }

    if (!resp.ok) {
      const msg =
        typeof parsed === 'object' && parsed !== null && 'error' in parsed
          ? String((parsed as { error: unknown }).error)
          : resp.statusText || text;
      throw new RelayMeshError(resp.status, msg, parsed);
    }

    return parsed as T;
  }

  // --- System ---

  async health(): Promise<HealthResponse> {
    return this.request<HealthResponse>('GET', '/api/v1/health', undefined, false);
  }

  async getStats(): Promise<ClusterStats> {
    return this.request<ClusterStats>('GET', '/api/v1/stats');
  }

  async getLogs(limit = 100): Promise<StreamLogEntry[]> {
    const res = await this.request<{ logs: StreamLogEntry[] }>(
      'GET',
      `/api/v1/logs?limit=${encodeURIComponent(String(limit))}`,
    );
    return res.logs;
  }

  // --- Nodes & Channels ---

  async listNodes(filters?: {
    status?: string;
    group?: string;
    tag?: string;
    q?: string;
  }): Promise<NodeInfo[]> {
    const qs = new URLSearchParams();
    if (filters?.status) qs.set('status', filters.status);
    if (filters?.group) qs.set('group', filters.group);
    if (filters?.tag) qs.set('tag', filters.tag);
    if (filters?.q) qs.set('q', filters.q);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    const res = await this.request<{ nodes: NodeInfo[] }>('GET', `/api/v1/nodes${suffix}`);
    return res.nodes;
  }

  async getNode(nodeId: string): Promise<NodeInfo> {
    return this.request<NodeInfo>('GET', `/api/v1/nodes/${encodeURIComponent(nodeId)}`);
  }

  async updateNode(nodeId: string, update: ChannelConfigUpdate): Promise<NodeInfo> {
    return this.request<NodeInfo>('PATCH', `/api/v1/nodes/${encodeURIComponent(nodeId)}`, update);
  }

  async allocateNodePort(nodeId: string, preferredPort?: number): Promise<PortAllocResult> {
    return this.request<PortAllocResult>(
      'POST',
      `/api/v1/nodes/${encodeURIComponent(nodeId)}/port`,
      preferredPort ? { preferredPort } : {},
    );
  }

  async releaseNodePort(nodeId: string): Promise<{ ok: boolean; nodeId: string }> {
    return this.request<{ ok: boolean; nodeId: string }>(
      'DELETE',
      `/api/v1/nodes/${encodeURIComponent(nodeId)}/port`,
    );
  }

  async probeNode(nodeId: string): Promise<ProbeResult> {
    return this.request<ProbeResult>('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/probe`);
  }

  async testNodeChannel(nodeId: string, targetUrl?: string): Promise<ChannelTestResult> {
    return this.request<ChannelTestResult>(
      'POST',
      `/api/v1/nodes/${encodeURIComponent(nodeId)}/test`,
      targetUrl ? { targetUrl } : {},
    );
  }

  async getNodeLogs(nodeId: string, limit = 100): Promise<StreamLogEntry[]> {
    const res = await this.request<{ logs: StreamLogEntry[] }>(
      'GET',
      `/api/v1/nodes/${encodeURIComponent(nodeId)}/logs?limit=${encodeURIComponent(String(limit))}`,
    );
    return res.logs;
  }

  // --- App Registry & Instances ---

  async listApps(): Promise<AppTemplate[]> {
    const res = await this.request<{ apps: AppTemplate[] }>('GET', '/api/v1/apps');
    return res.apps;
  }

  async saveApp(app: AppTemplate): Promise<AppTemplate> {
    return this.request<AppTemplate>('POST', '/api/v1/apps', app);
  }

  async deleteApp(appId: string): Promise<{ ok: boolean; id: string }> {
    return this.request<{ ok: boolean; id: string }>(
      'DELETE',
      `/api/v1/apps/${encodeURIComponent(appId)}`,
    );
  }

  async listInstances(filters?: { nodeId?: string; status?: string }): Promise<AppInstance[]> {
    const qs = new URLSearchParams();
    if (filters?.nodeId) qs.set('nodeId', filters.nodeId);
    if (filters?.status) qs.set('status', filters.status);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    const res = await this.request<{ instances: AppInstance[] }>('GET', `/api/v1/instances${suffix}`);
    return res.instances;
  }

  async launchInstance(req: LaunchInstanceRequest): Promise<AppInstance> {
    return this.request<AppInstance>('POST', '/api/v1/instances/launch', req);
  }

  async stopInstance(instanceId: string): Promise<{ ok: boolean; instanceId: string }> {
    return this.request<{ ok: boolean; instanceId: string }>(
      'DELETE',
      `/api/v1/instances/${encodeURIComponent(instanceId)}`,
    );
  }

  // --- Extensions & Events ---

  async listExtensions(): Promise<ExtensionManifest[]> {
    const res = await this.request<{ extensions: ExtensionManifest[] }>('GET', '/api/v1/extensions');
    return res.extensions;
  }

  async registerExtension(manifest: ExtensionManifest): Promise<ExtensionManifest> {
    return this.request<ExtensionManifest>('POST', '/api/v1/extensions', manifest);
  }

  async updateExtension(extensionId: string, patch: ManifestPatch): Promise<ExtensionManifest> {
    return this.request<ExtensionManifest>(
      'PATCH',
      `/api/v1/extensions/${encodeURIComponent(extensionId)}`,
      patch,
    );
  }

  async deleteExtension(extensionId: string): Promise<{ ok: boolean; id: string }> {
    return this.request<{ ok: boolean; id: string }>(
      'DELETE',
      `/api/v1/extensions/${encodeURIComponent(extensionId)}`,
    );
  }

  async invokeAction(
    extensionId: string,
    actionId: string,
    nodeId?: string,
    params?: Record<string, unknown>,
  ): Promise<ActionResult> {
    return this.request<ActionResult>(
      'POST',
      `/api/v1/extensions/${encodeURIComponent(extensionId)}/actions/${encodeURIComponent(actionId)}`,
      { nodeId, params },
    );
  }

  async getRecentEvents(limit = 50, eventType?: string): Promise<ExtensionEvent[]> {
    const qs = new URLSearchParams({ limit: String(limit) });
    if (eventType) qs.set('type', eventType);
    const res = await this.request<{ events: ExtensionEvent[] }>(
      'GET',
      `/api/v1/events/recent?${qs.toString()}`,
    );
    return res.events;
  }

  /**
   * Subscribe to the real-time WebSocket event stream (/api/v1/events/ws).
   * Supports automatic reconnect when autoReconnect is enabled (default: true).
   */
  onEvent(handler: (event: ExtensionEvent) => void, options: EventStreamOptions = {}): EventSubscription {
    const wsBase = this.baseUrl.replace(/^http/i, 'ws');
    const qs = new URLSearchParams({ api_key: this.apiKey });
    if (options.replay && options.replay > 0) qs.set('replay', String(options.replay));
    if (options.types && options.types.length > 0) qs.set('types', options.types.join(','));
    const wsUrl = `${wsBase}/api/v1/events/ws?${qs.toString()}`;

    const autoReconnect = options.autoReconnect ?? true;
    const reconnectDelayMs = options.reconnectDelayMs ?? 2000;
    let closedByUser = false;
    let socket: WebSocket | null = null;
    let timer: ReturnType<typeof setTimeout> | null = null;

    const connect = () => {
      if (closedByUser) return;
      socket = new WebSocket(wsUrl);

      socket.onopen = () => {
        options.onOpen?.();
      };

      socket.onmessage = (msg) => {
        try {
          const evt = JSON.parse(String(msg.data)) as ExtensionEvent;
          handler(evt);
        } catch (err) {
          options.onError?.(err instanceof Error ? err : new Error(String(err)));
        }
      };

      socket.onerror = (ev) => {
        options.onError?.(ev);
      };

      socket.onclose = () => {
        options.onClose?.();
        if (!closedByUser && autoReconnect) {
          timer = setTimeout(connect, reconnectDelayMs);
        }
      };
    };

    connect();

    return {
      close: () => {
        closedByUser = true;
        if (timer !== null) {
          clearTimeout(timer);
          timer = null;
        }
        if (socket) {
          socket.close();
          socket = null;
        }
      },
    };
  }
}
