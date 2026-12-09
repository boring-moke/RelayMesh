import type {
  AppInstance,
  AppTemplate,
  AppTunnelInfo,
  BuildInfo,
  CatalogAppService,
  CatalogState,
  ChannelConfigUpdate,
  ChannelTestResult,
  ClusterStats,
  DetectedBrowser,
  ExtensionAPIInfo,
  ExtensionEvent,
  ExtensionManifest,
  NodeInfo,
  RelayConnectionConfig,
  RemoteSessionInfo,
  RuntimeMode,
  StreamLogEntry,
} from '../types/relaymesh';

// Exact Wails v2 PascalCase Go bindings on window.go.main.App
interface WailsAppBindings {
  GetBuildInfo(): Promise<BuildInfo>;
  GetClusterStats(): Promise<ClusterStats>;
  GetRelayConfig(): Promise<RelayConnectionConfig>;
  ConnectRelay(cfg: RelayConnectionConfig): Promise<void>;
  DisconnectRelay(): Promise<void>;
  SetGlobalKillSwitch(enabled: boolean): Promise<void>;
  ListNodes(): Promise<NodeInfo[]>;
  GetNode(nodeId: string): Promise<NodeInfo>;
  UpdateChannelConfig(update: ChannelConfigUpdate): Promise<NodeInfo>;
  AllocateNodePort(nodeId: string, preferredPort: number): Promise<number>;
  ReleaseNodePort(nodeId: string): Promise<void>;
  ProbeNodeLatency(nodeId: string): Promise<number>;
  ProbeAllNodes(): Promise<number>;
  TestChannelHTTP(nodeId: string, targetUrl: string): Promise<ChannelTestResult>;
  GetNodeStreamLogs(nodeId: string, limit: number): Promise<StreamLogEntry[]>;
  GetAllStreamLogs(limit: number): Promise<StreamLogEntry[]>;
  DisconnectNode(nodeId: string): Promise<void>;
  ListApps(): Promise<AppTemplate[]>;
  SaveApp(app: AppTemplate): Promise<AppTemplate>;
  DeleteApp(appId: string): Promise<void>;
  LaunchAppOnNode(
    appId: string,
    nodeId: string,
    extraArgs: string[],
    startUrl: string,
  ): Promise<AppInstance>;
  ListInstances(): Promise<AppInstance[]>;
  StopInstance(instanceId: string): Promise<void>;
  StopAllInstancesOnNode(nodeId: string): Promise<void>;
  FocusInstanceWindow(instanceId: string): Promise<void>;
  TileInstanceWindows(): Promise<void>;
  DetectBrowsers(): Promise<DetectedBrowser[]>;
  GetExtensionAPIInfo(): Promise<ExtensionAPIInfo>;
  RotateExtensionAPIKey(): Promise<string>;
  ListExtensions(): Promise<ExtensionManifest[]>;
  RegisterExtension(manifest: ExtensionManifest): Promise<ExtensionManifest>;
  ToggleExtension(extId: string, enabled: boolean): Promise<void>;
  DeleteExtension(extId: string): Promise<void>;
  TriggerNodeExtensionAction(
    extId: string,
    actionId: string,
    nodeId: string,
  ): Promise<Record<string, unknown>>;
  ListRecentEvents(limit: number): Promise<ExtensionEvent[]>;
  GetCatalogState(): Promise<CatalogState>;
  UpsertCatalogApp(app: CatalogAppService): Promise<CatalogState>;
  ImportCatalogPluginJSON(rawJSON: string): Promise<CatalogState>;
  SetCatalogAppEnabled(id: string, enabled: boolean): Promise<CatalogState>;
  DeleteCatalogApp(id: string): Promise<CatalogState>;
  ReloadCatalogPlugins(): Promise<CatalogState>;
  SyncCatalogToRelay(): Promise<CatalogState>;
  OpenAppTunnel(nodeId: string, appId: string, overridePort: number): Promise<AppTunnelInfo>;
  CloseAppTunnel(tunnelId: string): Promise<void>;
  ListAppTunnels(): Promise<AppTunnelInfo[]>;
  LaunchAppTunnelClient(tunnelId: string): Promise<void>;
  FindNodeByDeviceCode(code: string): Promise<NodeInfo>;
  OpenRemoteDesktopSession(target: string, deviceCode: string, passcode: string): Promise<RemoteSessionInfo>;
  OpenRemoteShellSession(target: string, deviceCode: string, passcode: string): Promise<RemoteSessionInfo>;
  CloseRemoteSession(sessionId: string): Promise<void>;
  ListRemoteSessions(): Promise<RemoteSessionInfo[]>;
}

interface WailsRuntime {
  EventsOn(eventName: string, callback: (...data: unknown[]) => void): () => void;
  EventsOff(eventName: string, ...additionalEventNames: string[]): void;
  WindowMinimise?: () => void;
  WindowToggleMaximise?: () => void;
  Quit?: () => void;
}

interface MobileBridgeConfig {
  baseUrl: string;
  token: string;
  platform: 'ios' | 'android' | string;
  role?: string;
}

declare global {
  interface Window {
    go?: { main?: { App?: WailsAppBindings } };
    runtime?: WailsRuntime;
    __RELAYMESH_MOBILE_BRIDGE__?: MobileBridgeConfig;
  }
}

export type WailsEventName =
  | 'nodes:snapshot'
  | 'nodes:metrics_batch'
  | 'nodes:upsert'
  | 'nodes:remove'
  | 'cluster:stats'
  | 'instances:changed'
  | 'extensions:event'
  | 'streams:log'
  | 'catalog:updated'
  | 'apptunnels:changed';

const getWailsApp = (): WailsAppBindings | undefined =>
  typeof window !== 'undefined' ? window.go?.main?.App : undefined;

const getWailsRuntime = (): WailsRuntime | undefined =>
  typeof window !== 'undefined' ? window.runtime : undefined;

const getMobileBridge = (): MobileBridgeConfig | undefined =>
  typeof window !== 'undefined' && window.__RELAYMESH_MOBILE_BRIDGE__?.baseUrl && window.__RELAYMESH_MOBILE_BRIDGE__?.token
    ? window.__RELAYMESH_MOBILE_BRIDGE__
    : undefined;

export const isWailsRuntime = (): boolean => Boolean(getWailsApp());
export const isMobileRuntime = (): boolean => Boolean(getMobileBridge());
export const getMobilePlatform = (): 'desktop' | 'ios' | 'android' => {
  const mb = getMobileBridge();
  if (mb?.platform === 'ios') return 'ios';
  if (mb?.platform === 'android') return 'android';
  if (typeof navigator !== 'undefined') {
    const ua = navigator.userAgent.toLowerCase();
    if (/iphone|ipad|ipod/.test(ua)) return 'ios';
    if (/android/.test(ua)) return 'android';
  }
  return 'desktop';
};

// Defensive normalizers so Go nil slices/maps never crash UI components
export function normalizeNode(raw: Partial<NodeInfo>): NodeInfo {
  return {
    id: raw.id ?? '',
    name: raw.name ?? raw.id ?? 'unknown-node',
    deviceCode: raw.deviceCode ?? '',
    alias: raw.alias ?? '',
    group: raw.group ?? '默认分组',
    tags: Array.isArray(raw.tags) ? raw.tags : [],
    status: raw.status ?? 'offline',
    exitIp: raw.exitIp ?? '',
    country: raw.country ?? '',
    city: raw.city ?? '',
    isp: raw.isp ?? '',
    os: raw.os ?? 'linux',
    arch: raw.arch ?? 'amd64',
    agentVersion: raw.agentVersion ?? '',
    hostname: raw.hostname ?? '',
    relayId: raw.relayId ?? '',
    rttMs: Number(raw.rttMs ?? 0),
    txBytes: Number(raw.txBytes ?? 0),
    rxBytes: Number(raw.rxBytes ?? 0),
    txBps: Number(raw.txBps ?? 0),
    rxBps: Number(raw.rxBps ?? 0),
    activeStreams: Number(raw.activeStreams ?? 0),
    totalStreams: Number(raw.totalStreams ?? 0),
    connectedAt: Number(raw.connectedAt ?? 0),
    lastHeartbeat: Number(raw.lastHeartbeat ?? 0),
    localPort: Number(raw.localPort ?? 0),
    killSwitch: Boolean(raw.killSwitch),
    bandwidthLimitKbps: Number(raw.bandwidthLimitKbps ?? 0),
    notes: raw.notes ?? '',
    boundInstances: Number(raw.boundInstances ?? 0),
    allowedApps: Array.isArray(raw.allowedApps) ? raw.allowedApps.map(String) : [],
    appPolicies:
      raw.appPolicies && typeof raw.appPolicies === 'object' ? { ...raw.appPolicies } : undefined,
    historyRx: Array.isArray(raw.historyRx) ? raw.historyRx : [],
    historyTx: Array.isArray(raw.historyTx) ? raw.historyTx : [],
  };
}

export function normalizeStats(raw?: Partial<ClusterStats> | null): ClusterStats {
  const connected = Boolean(raw?.relayConnected);
  return {
    totalNodes: Number(raw?.totalNodes ?? 0),
    onlineNodes: Number(raw?.onlineNodes ?? 0),
    offlineNodes: Number(raw?.offlineNodes ?? 0),
    totalActiveStreams: Number(raw?.totalActiveStreams ?? 0),
    totalTxBps: Number(raw?.totalTxBps ?? 0),
    totalRxBps: Number(raw?.totalRxBps ?? 0),
    totalTxBytes: Number(raw?.totalTxBytes ?? 0),
    totalRxBytes: Number(raw?.totalRxBytes ?? 0),
    avgRttMs: Number(raw?.avgRttMs ?? 0),
    relayConnected: connected,
    connectionState: raw?.connectionState || (connected ? 'connected' : 'disconnected'),
    lastError: raw?.lastError ?? '',
    relayAddr: raw?.relayAddr ?? '',
    relayControlAddr: raw?.relayControlAddr ?? '',
    relayId: raw?.relayId ?? '',
    certFingerprint: raw?.certFingerprint ?? '',
    tlsMode: raw?.tlsMode ?? '',
    unifiedProxyPort: Number(raw?.unifiedProxyPort ?? 1080),
    extensionApiPort: Number(raw?.extensionApiPort ?? 19800),
    globalKillSwitch: Boolean(raw?.globalKillSwitch),
    runningApps: Number(raw?.runningApps ?? 0),
    uptimeSec: Number(raw?.uptimeSec ?? 0),
    version: raw?.version ?? '',
  };
}

const normalizeApp = (raw: Partial<AppTemplate>): AppTemplate => ({
  id: raw.id ?? '',
  name: raw.name ?? '未命名应用',
  category: raw.category ?? 'custom',
  icon: raw.icon ?? 'terminal',
  description: raw.description ?? '',
  executable: raw.executable ?? '',
  argsTemplate: Array.isArray(raw.argsTemplate) ? raw.argsTemplate : [],
  envTemplate: raw.envTemplate && typeof raw.envTemplate === 'object' ? raw.envTemplate : {},
  adapterMode: raw.adapterMode ?? 'env',
  isolatedProfile: Boolean(raw.isolatedProfile),
  builtin: Boolean(raw.builtin),
  browserOptions: raw.browserOptions
    ? {
        browserId: raw.browserOptions.browserId ?? '',
        disableWebRTC: Boolean(raw.browserOptions.disableWebRTC),
        injectBadge: raw.browserOptions.injectBadge !== false,
        customUserAgent: raw.browserOptions.customUserAgent ?? '',
        timezone: raw.browserOptions.timezone ?? '',
        language: raw.browserOptions.language ?? '',
        startUrl: raw.browserOptions.startUrl ?? '',
      }
    : undefined,
});

const normalizeInstance = (raw: Partial<AppInstance> & { id?: string }): AppInstance => ({
  instanceId: raw.instanceId ?? raw.id ?? '',
  appId: raw.appId ?? '',
  appName: raw.appName ?? 'Application',
  category: raw.category ?? 'custom',
  nodeId: raw.nodeId ?? '',
  nodeName: raw.nodeName ?? raw.nodeId ?? '',
  exitIp: raw.exitIp ?? '',
  localPort: Number(raw.localPort ?? 0),
  proxyUrl: raw.proxyUrl ?? (raw.localPort ? `socks5h://127.0.0.1:${raw.localPort}` : ''),
  httpProxyUrl: raw.httpProxyUrl ?? (raw.localPort ? `http://127.0.0.1:${raw.localPort}` : ''),
  pid: Number(raw.pid ?? 0),
  status: raw.status ?? 'running',
  startedAt: Number(raw.startedAt ?? 0),
  stoppedAt: raw.stoppedAt,
  profileDir: raw.profileDir ?? '',
  windowTitle: raw.windowTitle ?? '',
  error: raw.error ?? '',
});

const normalizeExtension = (
  raw: Partial<ExtensionManifest> & { entryUrl?: string },
): ExtensionManifest => ({
  id: raw.id ?? '',
  name: raw.name ?? '未命名模块',
  version: raw.version ?? '1.0.0',
  author: raw.author ?? '',
  description: raw.description ?? '',
  icon: raw.icon ?? 'blocks',
  enabled: raw.enabled !== undefined ? Boolean(raw.enabled) : true,
  builtin: Boolean(raw.builtin),
  homepage: raw.homepage ?? '',
  baseUrl: raw.baseUrl ?? '',
  webhookUrl: raw.webhookUrl ?? '',
  webhookSecret: raw.webhookSecret ?? '',
  panel: raw.panel?.url
    ? { title: raw.panel.title || raw.name || '扩展面板', icon: raw.panel.icon, url: raw.panel.url }
    : raw.entryUrl
      ? { title: raw.name || '扩展面板', icon: raw.icon, url: raw.entryUrl }
      : undefined,
  permissions: Array.isArray(raw.permissions) ? raw.permissions : [],
  events: Array.isArray(raw.events) ? raw.events : [],
  nodeActions: Array.isArray(raw.nodeActions) ? raw.nodeActions : [],
  settings: raw.settings,
  sourcePath: raw.sourcePath,
  updatedAt: raw.updatedAt,
});

const normalizeTestResult = (raw: Record<string, unknown>, targetUrl: string): ChannelTestResult => {
  const statusCode = Number(raw.statusCode ?? raw.status ?? 0);
  const ok = raw.ok !== undefined ? Boolean(raw.ok) : statusCode >= 200 && statusCode < 400 && !raw.error;
  return {
    ok,
    statusCode,
    latencyMs: Number(raw.latencyMs ?? raw.durationMs ?? raw.rttMs ?? 0),
    exitIp: typeof raw.exitIp === 'string' ? raw.exitIp : undefined,
    bodyPreview: String(raw.bodyPreview ?? raw.body ?? ''),
    proxyUsed: typeof raw.proxyUsed === 'string' ? raw.proxyUsed : undefined,
    error: typeof raw.error === 'string' && raw.error ? raw.error : undefined,
    targetUrl: typeof raw.targetUrl === 'string' ? raw.targetUrl : targetUrl,
  };
};

// Optional Local REST API v1 client (127.0.0.1:19800 when running local-daemon outside Wails)
interface RestEndpoint {
  baseUrl: string;
  apiKey: string;
}

function readRestEndpoint(): RestEndpoint | null {
  if (typeof window === 'undefined') return null;
  try {
    const params = new URLSearchParams(window.location.search);
    const apiKey = (params.get('apiKey') || window.localStorage.getItem('relaymesh-api-key') || '').trim();
    if (!apiKey) return null;
    const base =
      params.get('apiBase') ||
      window.localStorage.getItem('relaymesh-api-base') ||
      'http://127.0.0.1:19800/api/v1';
    return { baseUrl: base.replace(/\/$/, ''), apiKey };
  } catch {
    return null;
  }
}

const DEFAULT_BUILD_INFO: BuildInfo = {
  version: '2.0.0',
  commit: '',
  buildDate: '',
  goVersion: '',
  os: '',
  arch: '',
};

const DEFAULT_RELAY_CONFIG: RelayConnectionConfig = {
  tunnelAddr: '',
  controlAddr: '',
  token: '',
  pinnedSha256: '',
  insecureSkipVerify: false,
};

const NO_BACKEND_ERROR = '当前未连接到 RelayMesh 桌面运行时或本地控制面 API';

class RelayMeshBridge {
  private restCfg = readRestEndpoint();
  private mobileWS: WebSocket | null = null;
  private mobileWSReconnect: number | null = null;
  private mobileListeners = new Map<WailsEventName, Set<(payload: unknown) => void>>();

  getRuntimeMode(): RuntimeMode {
    if (isWailsRuntime()) return 'wails';
    if (isMobileRuntime()) return 'mobile';
    if (this.restCfg) return 'rest';
    return 'standalone';
  }

  private async mobileFetch<T>(method: string, path: string, body?: unknown): Promise<T> {
    const mb = getMobileBridge();
    if (!mb) throw new Error(NO_BACKEND_ERROR);
    const res = await fetch(`${mb.baseUrl.replace(/\/$/, '')}/api/mobile${path}`, {
      method,
      headers: {
        'X-RelayMesh-Mobile-Token': mb.token,
        'Content-Type': 'application/json',
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) {
      let msg = `Mobile API ${method} ${path} failed (${res.status})`;
      try {
        const errObj = (await res.json()) as { error?: string };
        if (errObj?.error) msg = errObj.error;
      } catch {
        const text = await res.text().catch(() => '');
        if (text) msg = text;
      }
      throw new Error(msg);
    }
    if (res.status === 204) return undefined as unknown as T;
    return (await res.json()) as T;
  }

  private ensureMobileWS() {
    const mb = getMobileBridge();
    if (!mb) return;
    if (this.mobileWS && (this.mobileWS.readyState === WebSocket.OPEN || this.mobileWS.readyState === WebSocket.CONNECTING)) {
      return;
    }
    const wsBase = mb.baseUrl.replace(/\/$/, '').replace(/^http/, 'ws');
    const ws = new WebSocket(`${wsBase}/ws/events?token=${encodeURIComponent(mb.token)}`);
    this.mobileWS = ws;
    ws.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(String(ev.data)) as { event?: WailsEventName; data?: unknown };
        if (!parsed.event) return;
        const set = this.mobileListeners.get(parsed.event);
        if (set) {
          set.forEach((cb) => cb(parsed.data));
        }
      } catch {
        // ignore malformed frames
      }
    };
    ws.onclose = () => {
      if (this.mobileWS === ws) this.mobileWS = null;
      if (this.mobileListeners.size > 0 && this.mobileWSReconnect === null) {
        this.mobileWSReconnect = window.setTimeout(() => {
          this.mobileWSReconnect = null;
          this.ensureMobileWS();
        }, 1200);
      }
    };
  }

  private async rest<T>(method: string, path: string, body?: unknown): Promise<T> {
    if (!this.restCfg) throw new Error(NO_BACKEND_ERROR);
    const res = await fetch(`${this.restCfg.baseUrl}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${this.restCfg.apiKey}`,
        'Content-Type': 'application/json',
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) {
      const detail = await res.text().catch(() => '');
      throw new Error(detail || `REST ${method} ${path} failed (${res.status})`);
    }
    if (res.status === 204) return undefined as unknown as T;
    return (await res.json()) as T;
  }

  private wailsOnly<T>(call: (app: WailsAppBindings) => Promise<T>, mobileFn?: () => Promise<T>): Promise<T> {
    const app = getWailsApp();
    if (app) return call(app);
    if (getMobileBridge() && mobileFn) return mobileFn();
    return Promise.reject(new Error(NO_BACKEND_ERROR));
  }

  private async query<T>(
    wailsFn: (app: WailsAppBindings) => Promise<T>,
    restFn: (() => Promise<T>) | null,
    empty: T,
    mobileFn?: () => Promise<T>,
  ): Promise<T> {
    const app = getWailsApp();
    if (app) return wailsFn(app);
    if (getMobileBridge() && mobileFn) return mobileFn();
    if (this.restCfg && restFn) return restFn();
    return empty;
  }

  private async mutate<T>(
    wailsFn: (app: WailsAppBindings) => Promise<T>,
    restFn?: () => Promise<T>,
    mobileFn?: () => Promise<T>,
  ): Promise<T> {
    const app = getWailsApp();
    if (app) return wailsFn(app);
    if (getMobileBridge() && mobileFn) return mobileFn();
    if (this.restCfg && restFn) return restFn();
    throw new Error(NO_BACKEND_ERROR);
  }

  windowMinimise() {
    getWailsRuntime()?.WindowMinimise?.();
  }
  windowToggleMaximise() {
    getWailsRuntime()?.WindowToggleMaximise?.();
  }
  windowQuit() {
    getWailsRuntime()?.Quit?.();
  }

  subscribe(event: WailsEventName, handler: (payload: unknown) => void): () => void {
    const rt = getWailsRuntime();
    if (rt && typeof rt.EventsOn === 'function') {
      const off = rt.EventsOn(event, (...args: unknown[]) => {
        handler(args.length <= 1 ? args[0] : args);
      });
      return () => {
        if (typeof off === 'function') off();
        else rt.EventsOff?.(event);
      };
    }
    let set = this.mobileListeners.get(event);
    if (!set) {
      set = new Set();
      this.mobileListeners.set(event, set);
    }
    set.add(handler);
    if (getMobileBridge()) {
      this.ensureMobileWS();
    } else if (typeof window !== 'undefined') {
      const onReady = () => this.ensureMobileWS();
      window.addEventListener('relaymesh:bridge-ready', onReady, { once: true });
    }
    return () => {
      const s = this.mobileListeners.get(event);
      if (s) {
        s.delete(handler);
        if (s.size === 0) this.mobileListeners.delete(event);
      }
    };
  }

  async getBuildInfo(): Promise<BuildInfo> {
    const info = await this.query(
      (a) => a.GetBuildInfo(),
      null,
      DEFAULT_BUILD_INFO,
      () => this.mobileFetch<BuildInfo>('GET', '/build-info'),
    );
    return { ...DEFAULT_BUILD_INFO, ...info };
  }

  async getClusterStats(): Promise<ClusterStats> {
    const raw = await this.query(
      (a) => a.GetClusterStats(),
      () => this.rest<ClusterStats>('GET', '/stats'),
      normalizeStats(),
      () => this.mobileFetch<ClusterStats>('GET', '/stats'),
    );
    return normalizeStats(raw);
  }

  async getRelayConfig(): Promise<RelayConnectionConfig> {
    const cfg = await this.query(
      (a) => a.GetRelayConfig(),
      null,
      DEFAULT_RELAY_CONFIG,
      () => this.mobileFetch<RelayConnectionConfig>('GET', '/relay'),
    );
    return { ...DEFAULT_RELAY_CONFIG, ...cfg };
  }

  connectRelay = (cfg: RelayConnectionConfig) =>
    this.wailsOnly(
      (a) => a.ConnectRelay(cfg),
      async () => {
        await this.mobileFetch('POST', '/relay/connect', cfg);
      },
    );
  disconnectRelay = () =>
    this.wailsOnly(
      (a) => a.DisconnectRelay(),
      async () => {
        await this.mobileFetch('POST', '/relay/disconnect');
      },
    );
  setGlobalKillSwitch = (enabled: boolean) =>
    this.wailsOnly(
      (a) => a.SetGlobalKillSwitch(enabled),
      async () => {
        await this.mobileFetch('POST', '/kill-switch', { enabled });
      },
    );
  probeAllNodes = () =>
    this.wailsOnly(
      (a) => a.ProbeAllNodes(),
      async () => {
        const res = await this.mobileFetch<{ probed: number }>('POST', '/nodes/probe-all');
        return Number(res?.probed ?? 0);
      },
    );
  disconnectNode = (nodeId: string) =>
    this.wailsOnly(
      (a) => a.DisconnectNode(nodeId),
      async () => {
        await this.mobileFetch('POST', `/nodes/${encodeURIComponent(nodeId)}/disconnect`);
      },
    );
  stopAllInstancesOnNode = (nodeId: string) => this.wailsOnly((a) => a.StopAllInstancesOnNode(nodeId));
  focusInstanceWindow = (instanceId: string) => this.wailsOnly((a) => a.FocusInstanceWindow(instanceId));
  tileInstanceWindows = () => this.wailsOnly((a) => a.TileInstanceWindows());
  rotateExtensionAPIKey = () => this.wailsOnly((a) => a.RotateExtensionAPIKey());

  async listNodes(): Promise<NodeInfo[]> {
    const list = await this.query(
      (a) => a.ListNodes(),
      () => this.rest<NodeInfo[]>('GET', '/nodes'),
      [],
      () => this.mobileFetch<NodeInfo[]>('GET', '/nodes'),
    );
    return Array.isArray(list) ? list.map(normalizeNode) : [];
  }

  async getNode(nodeId: string): Promise<NodeInfo> {
    return normalizeNode(
      await this.mutate(
        (a) => a.GetNode(nodeId),
        () => this.rest<NodeInfo>('GET', `/nodes/${encodeURIComponent(nodeId)}`),
        () => this.mobileFetch<NodeInfo>('GET', `/nodes/${encodeURIComponent(nodeId)}`),
      ),
    );
  }

  async updateChannelConfig(update: ChannelConfigUpdate): Promise<NodeInfo> {
    return normalizeNode(
      await this.mutate(
        (a) => a.UpdateChannelConfig(update),
        () => this.rest<NodeInfo>('PATCH', `/nodes/${encodeURIComponent(update.nodeId)}`, update),
        () => this.mobileFetch<NodeInfo>('POST', `/nodes/${encodeURIComponent(update.nodeId)}/config`, update),
      ),
    );
  }

  allocateNodePort(nodeId: string, preferredPort = 0): Promise<number> {
    return this.mutate(
      (a) => a.AllocateNodePort(nodeId, preferredPort),
      async () => {
        const res = await this.rest<{ localPort: number }>(
          'POST',
          `/nodes/${encodeURIComponent(nodeId)}/port`,
          { preferredPort },
        );
        return Number(res.localPort ?? 0);
      },
      async () => {
        const res = await this.mobileFetch<{ port: number }>(
          'POST',
          `/nodes/${encodeURIComponent(nodeId)}/port`,
          { preferredPort },
        );
        return Number(res.port ?? 0);
      },
    );
  }

  releaseNodePort(nodeId: string): Promise<void> {
    return this.mutate(
      (a) => a.ReleaseNodePort(nodeId),
      () => this.rest<void>('DELETE', `/nodes/${encodeURIComponent(nodeId)}/port`),
      async () => {
        await this.mobileFetch('DELETE', `/nodes/${encodeURIComponent(nodeId)}/port`);
      },
    );
  }

  probeNodeLatency(nodeId: string): Promise<number> {
    return this.mutate(
      (a) => a.ProbeNodeLatency(nodeId),
      async () => {
        const res = await this.rest<{ rttMs: number }>(
          'POST',
          `/nodes/${encodeURIComponent(nodeId)}/probe`,
        );
        return Number(res.rttMs ?? 0);
      },
      async () => {
        const res = await this.mobileFetch<{ rttMs: number }>(
          'POST',
          `/nodes/${encodeURIComponent(nodeId)}/probe`,
        );
        return Number(res.rttMs ?? 0);
      },
    );
  }

  async testChannelHTTP(nodeId: string, targetUrl: string): Promise<ChannelTestResult> {
    const res = await this.mutate(
      (a) => a.TestChannelHTTP(nodeId, targetUrl),
      () =>
        this.rest<ChannelTestResult>('POST', `/nodes/${encodeURIComponent(nodeId)}/test`, {
          targetUrl,
        }),
      () =>
        this.mobileFetch<ChannelTestResult>('POST', `/nodes/${encodeURIComponent(nodeId)}/test`, {
          targetUrl,
        }),
    );
    return normalizeTestResult((res ?? {}) as unknown as Record<string, unknown>, targetUrl);
  }

  async getNodeStreamLogs(nodeId: string, limit = 80): Promise<StreamLogEntry[]> {
    const list = await this.query(
      (a) => a.GetNodeStreamLogs(nodeId, limit),
      () => this.rest<StreamLogEntry[]>('GET', `/nodes/${encodeURIComponent(nodeId)}/logs?limit=${limit}`),
      [],
      () => this.mobileFetch<StreamLogEntry[]>('GET', `/nodes/${encodeURIComponent(nodeId)}/logs?limit=${limit}`),
    );
    return Array.isArray(list) ? list : [];
  }

  async getAllStreamLogs(limit = 150): Promise<StreamLogEntry[]> {
    const list = await this.query(
      (a) => a.GetAllStreamLogs(limit),
      () => this.rest<StreamLogEntry[]>('GET', `/logs?limit=${limit}`),
      [],
      () => this.mobileFetch<StreamLogEntry[]>('GET', `/logs?limit=${limit}`),
    );
    return Array.isArray(list) ? list : [];
  }

  async listApps(): Promise<AppTemplate[]> {
    const list = await this.query(
      (a) => a.ListApps(),
      () => this.rest<AppTemplate[]>('GET', '/apps'),
      [],
    );
    return Array.isArray(list) ? list.map(normalizeApp) : [];
  }

  async saveApp(tpl: AppTemplate): Promise<AppTemplate> {
    return normalizeApp(
      await this.mutate(
        (a) => a.SaveApp(tpl),
        () => this.rest<AppTemplate>('POST', '/apps', tpl),
      ),
    );
  }

  deleteApp(appId: string): Promise<void> {
    return this.mutate(
      (a) => a.DeleteApp(appId),
      () => this.rest<void>('DELETE', `/apps/${encodeURIComponent(appId)}`),
    );
  }

  async launchAppOnNode(
    appId: string,
    nodeId: string,
    extraArgs: string[] = [],
    startUrl = '',
  ): Promise<AppInstance> {
    return normalizeInstance(
      await this.mutate(
        (a) => a.LaunchAppOnNode(appId, nodeId, extraArgs, startUrl),
        () =>
          this.rest<AppInstance>('POST', '/instances/launch', {
            appId,
            nodeId,
            extraArgs,
            startUrl,
          }),
      ),
    );
  }

  async listInstances(): Promise<AppInstance[]> {
    const list = await this.query(
      (a) => a.ListInstances(),
      () => this.rest<AppInstance[]>('GET', '/instances'),
      [],
    );
    return Array.isArray(list) ? list.map(normalizeInstance) : [];
  }

  stopInstance(instanceId: string): Promise<void> {
    return this.mutate(
      (a) => a.StopInstance(instanceId),
      () => this.rest<void>('DELETE', `/instances/${encodeURIComponent(instanceId)}`),
    );
  }

  async detectBrowsers(): Promise<DetectedBrowser[]> {
    const list = await this.query((a) => a.DetectBrowsers(), null, []);
    return Array.isArray(list) ? list : [];
  }

  getExtensionAPIInfo(): Promise<ExtensionAPIInfo> {
    const fallback: ExtensionAPIInfo = this.restCfg
      ? {
          enabled: true,
          baseUrl: this.restCfg.baseUrl,
          port: 19800,
          wsUrl: `${this.restCfg.baseUrl.replace(/^http/, 'ws')}/events/ws`,
          apiKey: this.restCfg.apiKey,
          apiVersion: 'v1',
        }
      : {
          enabled: false,
          baseUrl: 'http://127.0.0.1:19800/api/v1',
          port: 19800,
          wsUrl: 'ws://127.0.0.1:19800/api/v1/events/ws',
          apiKey: '',
          apiVersion: 'v1',
        };
    return this.query((a) => a.GetExtensionAPIInfo(), null, fallback);
  }

  async listExtensions(): Promise<ExtensionManifest[]> {
    const list = await this.query(
      (a) => a.ListExtensions(),
      () => this.rest<ExtensionManifest[]>('GET', '/extensions'),
      [],
    );
    return Array.isArray(list) ? list.map(normalizeExtension) : [];
  }

  async registerExtension(manifest: ExtensionManifest): Promise<ExtensionManifest> {
    return normalizeExtension(
      await this.mutate(
        (a) => a.RegisterExtension(manifest),
        () => this.rest<ExtensionManifest>('POST', '/extensions', manifest),
      ),
    );
  }

  toggleExtension(extId: string, enabled: boolean): Promise<void> {
    return this.mutate(
      (a) => a.ToggleExtension(extId, enabled),
      async () => {
        await this.rest('PATCH', `/extensions/${encodeURIComponent(extId)}`, { enabled });
      },
    );
  }

  deleteExtension(extId: string): Promise<void> {
    return this.mutate(
      (a) => a.DeleteExtension(extId),
      () => this.rest<void>('DELETE', `/extensions/${encodeURIComponent(extId)}`),
    );
  }

  triggerNodeExtensionAction(
    extId: string,
    actionId: string,
    nodeId: string,
  ): Promise<Record<string, unknown>> {
    return this.mutate(
      (a) => a.TriggerNodeExtensionAction(extId, actionId, nodeId),
      () =>
        this.rest<Record<string, unknown>>(
          'POST',
          `/extensions/${encodeURIComponent(extId)}/actions/${encodeURIComponent(actionId)}`,
          { nodeId },
        ),
    );
  }

  async listRecentEvents(limit = 100): Promise<ExtensionEvent[]> {
    const list = await this.query(
      (a) => a.ListRecentEvents(limit),
      () => this.rest<ExtensionEvent[]>('GET', `/events/recent?limit=${limit}`),
      [],
    );
    return Array.isArray(list) ? list : [];
  }

  async getCatalogState(): Promise<CatalogState> {
    const fallback: CatalogState = {
      version: 1,
      updatedAt: 0,
      pluginsDir: '',
      relaySynced: false,
      lastSyncedAt: 0,
      apps: [],
    };
    const res = await this.query(
      (a) => a.GetCatalogState(),
      null,
      fallback,
      () => this.mobileFetch<CatalogState>('GET', '/catalog'),
    );
    return {
      ...fallback,
      ...res,
      apps: Array.isArray(res?.apps) ? res.apps : [],
    };
  }

  upsertCatalogApp(app: CatalogAppService): Promise<CatalogState> {
    return this.mutate(
      (a) => a.UpsertCatalogApp(app),
      undefined,
      () => this.mobileFetch<CatalogState>('POST', '/catalog/apps', app),
    );
  }

  importCatalogPluginJSON(rawJSON: string): Promise<CatalogState> {
    return this.mutate(
      (a) => a.ImportCatalogPluginJSON(rawJSON),
      undefined,
      () => this.mobileFetch<CatalogState>('POST', '/catalog/import', { rawJson: rawJSON }),
    );
  }

  setCatalogAppEnabled(id: string, enabled: boolean): Promise<CatalogState> {
    return this.mutate(
      (a) => a.SetCatalogAppEnabled(id, enabled),
      undefined,
      () =>
        this.mobileFetch<CatalogState>(
          'POST',
          `/catalog/apps/${encodeURIComponent(id)}/enabled`,
          { enabled },
        ),
    );
  }

  deleteCatalogApp(id: string): Promise<CatalogState> {
    return this.mutate(
      (a) => a.DeleteCatalogApp(id),
      undefined,
      () => this.mobileFetch<CatalogState>('DELETE', `/catalog/apps/${encodeURIComponent(id)}`),
    );
  }

  reloadCatalogPlugins(): Promise<CatalogState> {
    return this.mutate(
      (a) => a.ReloadCatalogPlugins(),
      undefined,
      () => this.mobileFetch<CatalogState>('POST', '/catalog/reload'),
    );
  }

  syncCatalogToRelay(): Promise<CatalogState> {
    return this.mutate(
      (a) => a.SyncCatalogToRelay(),
      undefined,
      () => this.mobileFetch<CatalogState>('POST', '/catalog/sync'),
    );
  }

  openAppTunnel(nodeId: string, appId: string, overridePort = 0): Promise<AppTunnelInfo> {
    return this.mutate(
      (a) => a.OpenAppTunnel(nodeId, appId, overridePort),
      undefined,
      () =>
        this.mobileFetch<AppTunnelInfo>('POST', '/app-tunnels', {
          nodeId,
          appId,
          overridePort,
        }),
    );
  }

  closeAppTunnel(tunnelId: string): Promise<void> {
    return this.mutate(
      (a) => a.CloseAppTunnel(tunnelId),
      undefined,
      async () => {
        await this.mobileFetch('DELETE', `/app-tunnels/${encodeURIComponent(tunnelId)}`);
      },
    );
  }

  async listAppTunnels(): Promise<AppTunnelInfo[]> {
    const list = await this.query(
      (a) => a.ListAppTunnels(),
      null,
      [],
      () => this.mobileFetch<AppTunnelInfo[]>('GET', '/app-tunnels'),
    );
    return Array.isArray(list) ? list : [];
  }

  launchAppTunnelClient(tunnelId: string): Promise<void> {
    return this.mutate((a) => a.LaunchAppTunnelClient(tunnelId));
  }

  findNodeByDeviceCode(code: string): Promise<NodeInfo> {
    return this.mutate(
      (a) => a.FindNodeByDeviceCode(code),
      undefined,
      () => this.mobileFetch<NodeInfo>('GET', `/nodes/resolve-code?code=${encodeURIComponent(code)}`),
    ).then(normalizeNode);
  }

  openRemoteDesktopSession(target: string, deviceCode: string, passcode: string): Promise<RemoteSessionInfo> {
    return this.mutate(
      (a) => a.OpenRemoteDesktopSession(target, deviceCode, passcode),
      undefined,
      () =>
        this.mobileFetch<RemoteSessionInfo>('POST', '/remote/desktop', {
          nodeId: target,
          deviceCode,
          passcode,
        }),
    );
  }

  openRemoteShellSession(target: string, deviceCode: string, passcode: string): Promise<RemoteSessionInfo> {
    return this.mutate(
      (a) => a.OpenRemoteShellSession(target, deviceCode, passcode),
      undefined,
      () =>
        this.mobileFetch<RemoteSessionInfo>('POST', '/remote/shell', {
          nodeId: target,
          deviceCode,
          passcode,
        }),
    );
  }

  closeRemoteSession(sessionId: string): Promise<void> {
    return this.mutate(
      (a) => a.CloseRemoteSession(sessionId),
      undefined,
      async () => {
        await this.mobileFetch('DELETE', `/remote/sessions/${encodeURIComponent(sessionId)}`);
      },
    );
  }
}

export const api = new RelayMeshBridge();
