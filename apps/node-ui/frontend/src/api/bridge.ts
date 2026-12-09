import type {
  AgentConfig,
  AgentStats,
  AppService,
  BuildInfo,
  LogEntry,
  ServiceStatus,
  WailsAgentAppAPI,
} from '../types/agent';

interface NodeMobileBridgeConfig {
  baseUrl: string;
  token: string;
  platform: 'ios' | 'android' | string;
  role?: string;
}

function getMobileBridge(): NodeMobileBridgeConfig | null {
  const mb = (window as unknown as { __RELAYMESH_MOBILE_BRIDGE__?: NodeMobileBridgeConfig })
    .__RELAYMESH_MOBILE_BRIDGE__;
  if (mb && mb.baseUrl && mb.token) return mb;
  return null;
}

export function isMobileRuntime(): boolean {
  return Boolean(getMobileBridge());
}

export function getNodePlatform(): 'desktop' | 'ios' | 'android' {
  const mb = getMobileBridge();
  if (mb?.platform === 'ios') return 'ios';
  if (mb?.platform === 'android') return 'android';
  if (typeof navigator !== 'undefined') {
    const ua = navigator.userAgent.toLowerCase();
    if (/iphone|ipad|ipod/.test(ua)) return 'ios';
    if (/android/.test(ua)) return 'android';
  }
  return 'desktop';
}

export const EMPTY_BUILD_INFO: BuildInfo = {
  version: '2.0.0',
  commit: '',
  buildDate: '',
  goVersion: '',
  os: '',
  arch: '',
};

export const EMPTY_CONFIG: AgentConfig = {
  relayAddr: '',
  authToken: '',
  nodeId: '',
  nodeName: '',
  deviceCode: '',
  remotePasscodePolicy: '1h',
  region: '',
  tags: [],
  pinnedSha256: '',
  insecureSkipVerify: false,
  allowPrivate: false,
  bandwidthLimitKbps: 0,
  maxConcurrentStreams: 0,
  autoConnectOnLaunch: true,
  appPolicies: undefined,
};

export const EMPTY_STATS: AgentStats = {
  state: 'stopped',
  connected: false,
  nodeId: '',
  nodeName: '',
  deviceCode: '',
  remotePasscode: '',
  remotePasscodePolicy: '1h',
  passcodeExpiresAt: 0,
  activeRemoteSessions: 0,
  clipboardSyncSupported: false,
  audioSyncSupported: false,
  region: '',
  relayAddr: '',
  relayId: '',
  certFingerprint: '',
  tlsMode: 'system-ca',
  exitIp: '',
  os: '',
  arch: '',
  hostname: '',
  version: '2.0.0',
  rttMs: 0,
  txBytes: 0,
  rxBytes: 0,
  txBps: 0,
  rxBps: 0,
  activeStreams: 0,
  totalStreams: 0,
  blockedStreams: 0,
  reconnects: 0,
  connectedAt: 0,
  uptimeSec: 0,
  lastError: '',
  historyRx: [],
  historyTx: [],
  catalogVersion: 0,
  appCatalog: [],
  appPolicies: {},
  allowedApps: [],
};

export const EMPTY_SERVICE_STATUS: ServiceStatus = {
  supported: false,
  platform: 'unsupported',
  serviceName: 'RelayMeshNodeService',
  installed: false,
  running: false,
  standaloneRunning: false,
  standalonePid: 0,
  mode: 'stopped',
  autoStart: false,
  userAutoStart: false,
  elevated: false,
  configPath: '',
  logPath: '',
  executablePath: '',
  serviceBinaryFound: false,
  uiBinaryPath: '',
  screenCaptureActive: false,
  detail: '',
};

function getApp(): WailsAgentAppAPI | null {
  return window.go?.main?.AgentApp ?? null;
}

export function isWailsRuntime(): boolean {
  return Boolean(getApp());
}

async function mobileFetch<T>(method: string, path: string, body?: unknown): Promise<T> {
  const mb = getMobileBridge();
  if (!mb) {
    throw new Error('未检测到运行环境，请通过 RelayMesh Node 客户端启动');
  }
  const res = await fetch(`${mb.baseUrl.replace(/\/$/, '')}/api/node${path}`, {
    method,
    headers: {
      'X-RelayMesh-Mobile-Token': mb.token,
      'Content-Type': 'application/json',
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) {
    let msg = `请求失败 (${res.status})`;
    try {
      const obj = (await res.json()) as { error?: string };
      if (obj?.error) msg = obj.error;
    } catch {
      // ignore
    }
    throw new Error(msg);
  }
  if (res.status === 204) return undefined as unknown as T;
  return (await res.json()) as T;
}

function normalizePoliciesMap(raw?: Record<string, boolean> | null): Record<string, boolean> | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const out: Record<string, boolean> = {};
  for (const [k, v] of Object.entries(raw)) {
    const id = k.trim().toLowerCase();
    if (id) out[id] = Boolean(v);
  }
  return out;
}

function normalizeAppCatalog(raw?: AppService[] | null): AppService[] {
  if (!Array.isArray(raw)) return [];
  return raw
    .filter((item): item is AppService => Boolean(item && typeof item === 'object' && item.id))
    .map((item) => ({
      ...item,
      id: String(item.id).trim().toLowerCase(),
      name: String(item.name || item.id),
      description: String(item.description || ''),
      category: String(item.category || 'custom'),
      icon: String(item.icon || 'plug'),
      version: String(item.version || '1.0.0'),
      source: item.source === 'builtin' ? 'builtin' : 'plugin',
      pluginId: item.pluginId ? String(item.pluginId) : undefined,
      enabled: Boolean(item.enabled),
      defaultAllowed: Boolean(item.defaultAllowed),
      riskLevel: item.riskLevel || 'low',
      accessMode: item.accessMode || 'egress_proxy',
      targetHost: item.targetHost ? String(item.targetHost) : undefined,
      targetPort: Number.isFinite(item.targetPort) ? Number(item.targetPort) : undefined,
      allowedPorts: Array.isArray(item.allowedPorts)
        ? item.allowedPorts.map((p) => Number(p)).filter((p) => Number.isFinite(p) && p > 0)
        : undefined,
      protocolHint: item.protocolHint ? String(item.protocolHint) : undefined,
      clientCommand: item.clientCommand ? String(item.clientCommand) : undefined,
      clientArgs: Array.isArray(item.clientArgs) ? item.clientArgs.map(String) : undefined,
      updatedAt: Number.isFinite(item.updatedAt) ? Number(item.updatedAt) : 0,
    }));
}

export function normalizeConfig(cfg?: Partial<AgentConfig> | null): AgentConfig {
  if (!cfg) return { ...EMPTY_CONFIG, tags: [] };
  return {
    relayAddr: cfg.relayAddr ?? '',
    authToken: cfg.authToken ?? '',
    nodeId: cfg.nodeId ?? '',
    nodeName: cfg.nodeName ?? '',
    deviceCode: cfg.deviceCode ?? '',
    remotePasscodePolicy: cfg.remotePasscodePolicy || '1h',
    region: cfg.region ?? '',
    tags: Array.isArray(cfg.tags) ? cfg.tags.filter(Boolean) : [],
    pinnedSha256: cfg.pinnedSha256 ?? '',
    insecureSkipVerify: Boolean(cfg.insecureSkipVerify),
    allowPrivate: Boolean(cfg.allowPrivate),
    bandwidthLimitKbps: Number.isFinite(cfg.bandwidthLimitKbps) ? Number(cfg.bandwidthLimitKbps) : 0,
    maxConcurrentStreams: Number.isFinite(cfg.maxConcurrentStreams)
      ? Number(cfg.maxConcurrentStreams)
      : 0,
    autoConnectOnLaunch: cfg.autoConnectOnLaunch !== undefined ? Boolean(cfg.autoConnectOnLaunch) : true,
    appPolicies: normalizePoliciesMap(cfg.appPolicies),
  };
}

export function normalizeStats(stats?: Partial<AgentStats> | null): AgentStats {
  if (!stats) return { ...EMPTY_STATS };
  return {
    ...EMPTY_STATS,
    ...stats,
    historyRx: Array.isArray(stats.historyRx) ? stats.historyRx : [],
    historyTx: Array.isArray(stats.historyTx) ? stats.historyTx : [],
    catalogVersion: Number.isFinite(stats.catalogVersion) ? Number(stats.catalogVersion) : 0,
    appCatalog: normalizeAppCatalog(stats.appCatalog),
    appPolicies: normalizePoliciesMap(stats.appPolicies) ?? {},
    allowedApps: Array.isArray(stats.allowedApps) ? stats.allowedApps.map(String) : [],
  };
}

export function normalizeServiceStatus(status?: Partial<ServiceStatus> | null): ServiceStatus {
  if (!status) return { ...EMPTY_SERVICE_STATUS };
  const running = Boolean(status.running);
  const standaloneRunning = Boolean(status.standaloneRunning);
  const mode =
    status.mode && status.mode.trim()
      ? status.mode
      : running
        ? 'os-service'
        : standaloneRunning
          ? 'standalone'
          : 'stopped';
  return {
    ...EMPTY_SERVICE_STATUS,
    ...status,
    running,
    standaloneRunning,
    standalonePid: Number.isFinite(status.standalonePid) ? Number(status.standalonePid) : 0,
    mode,
    serviceBinaryFound: Boolean(status.serviceBinaryFound),
    uiBinaryPath: status.uiBinaryPath ?? '',
    screenCaptureActive: Boolean(status.screenCaptureActive),
  };
}

export const agentBridge = {
  async getBuildInfo(): Promise<BuildInfo> {
    const app = getApp();
    if (app) return { ...EMPTY_BUILD_INFO, ...(await app.GetBuildInfo()) };
    if (getMobileBridge()) return { ...EMPTY_BUILD_INFO, ...(await mobileFetch<BuildInfo>('GET', '/build-info')) };
    return { ...EMPTY_BUILD_INFO };
  },

  async getConfig(): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.GetConfig());
    if (getMobileBridge()) return normalizeConfig(await mobileFetch<AgentConfig>('GET', '/config'));
    return { ...EMPTY_CONFIG, tags: [] };
  },

  async saveConfig(cfg: AgentConfig): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.SaveConfig(cfg));
    return normalizeConfig(await mobileFetch<AgentConfig>('POST', '/config', cfg));
  },

  async setAppPolicy(appID: string, allowed: boolean): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.SetAppPolicy(appID, allowed));
    return normalizeConfig(await mobileFetch<AgentConfig>('POST', '/policy', { appId: appID, allowed }));
  },

  async setAllAppPolicies(policies: Record<string, boolean>): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.SetAllAppPolicies(policies));
    return normalizeConfig(await mobileFetch<AgentConfig>('POST', '/policies', { policies }));
  },

  async regenerateDeviceCode(): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.RegenerateDeviceCode());
    return normalizeConfig(await mobileFetch<AgentConfig>('POST', '/device-code/reset'));
  },

  async rotateRemotePasscode(): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.RotateRemotePasscode());
    return normalizeConfig(await mobileFetch<AgentConfig>('POST', '/passcode/rotate'));
  },

  async setRemotePasscodePolicy(policy: string): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.SetRemotePasscodePolicy(policy));
    return normalizeConfig(await mobileFetch<AgentConfig>('POST', '/passcode/policy', { policy }));
  },

  async disconnectAllRemoteSessions(): Promise<void> {
    const app = getApp();
    if (app) {
      await app.DisconnectAllRemoteSessions();
      return;
    }
    await mobileFetch('POST', '/sessions/disconnect');
  },

  async importQuickJoin(raw: string): Promise<AgentConfig> {
    const app = getApp();
    if (app) return normalizeConfig(await app.ImportQuickJoin(raw));
    return normalizeConfig(await mobileFetch<AgentConfig>('POST', '/import', { raw }));
  },

  async startAgent(): Promise<void> {
    const app = getApp();
    if (app) return app.StartAgent();
    await mobileFetch('POST', '/start');
  },

  async stopAgent(): Promise<void> {
    const app = getApp();
    if (app) return app.StopAgent();
    await mobileFetch('POST', '/stop');
  },

  async restartAgent(): Promise<void> {
    const app = getApp();
    if (app) return app.RestartAgent();
    await mobileFetch('POST', '/restart');
  },

  async getStats(): Promise<AgentStats> {
    const app = getApp();
    if (app) return normalizeStats(await app.GetStats());
    if (getMobileBridge()) return normalizeStats(await mobileFetch<AgentStats>('GET', '/stats'));
    return { ...EMPTY_STATS };
  },

  async getLogs(limit = 150): Promise<LogEntry[]> {
    const app = getApp();
    if (app) {
      const logs = await app.GetLogs(limit);
      return Array.isArray(logs) ? logs : [];
    }
    if (getMobileBridge()) {
      const logs = await mobileFetch<LogEntry[]>('GET', `/logs?limit=${limit}`);
      return Array.isArray(logs) ? logs : [];
    }
    return [];
  },

  async getServiceStatus(): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.GetServiceStatus());
    if (getMobileBridge()) return normalizeServiceStatus(await mobileFetch<ServiceStatus>('GET', '/service'));
    return { ...EMPTY_SERVICE_STATUS };
  },

  async installService(): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.InstallService());
    return this.getServiceStatus();
  },

  async uninstallService(): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.UninstallService());
    return this.getServiceStatus();
  },

  async startService(): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.StartService());
    await this.startAgent();
    return this.getServiceStatus();
  },

  async stopService(): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.StopService());
    await this.stopAgent();
    return this.getServiceStatus();
  },

  async startStandaloneService(): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.StartStandaloneService());
    await this.startAgent();
    return this.getServiceStatus();
  },

  async stopStandaloneService(): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.StopStandaloneService());
    await this.stopAgent();
    return this.getServiceStatus();
  },

  async setUserAutoStart(enabled: boolean): Promise<ServiceStatus> {
    const app = getApp();
    if (app) return normalizeServiceStatus(await app.SetUserAutoStart(enabled));
    return this.getServiceStatus();
  },

  async readServiceLogs(lines = 120): Promise<string> {
    const app = getApp();
    if (!app) return '';
    const text = await app.ReadServiceLogs(lines);
    return typeof text === 'string' ? text : '';
  },

  async toggleMobileScreenCapture(enabled: boolean): Promise<boolean> {
    if (!getMobileBridge()) return false;
    const res = await mobileFetch<{ active: boolean }>('POST', '/screen-capture', { enabled });
    return Boolean(res?.active);
  },

  subscribeEvents(handlers: {
    onStats?: (stats: AgentStats) => void;
    onLogs?: (logs: LogEntry[]) => void;
    onServiceStatus?: (status: ServiceStatus) => void;
  }): () => void {
    const eventsOn = window.runtime?.EventsOn;
    if (eventsOn) {
      const unsubs: Array<() => void> = [];
      if (handlers.onStats) {
        const cb = handlers.onStats;
        const off = eventsOn('agent:stats', (payload) => {
          if (payload && typeof payload === 'object') cb(normalizeStats(payload as Partial<AgentStats>));
        });
        if (typeof off === 'function') unsubs.push(off);
      }
      if (handlers.onLogs) {
        const cb = handlers.onLogs;
        const off = eventsOn('agent:logs', (payload) => {
          if (Array.isArray(payload)) cb(payload as LogEntry[]);
        });
        if (typeof off === 'function') unsubs.push(off);
      }
      if (handlers.onServiceStatus) {
        const cb = handlers.onServiceStatus;
        const off = eventsOn('service:status', (payload) => {
          if (payload && typeof payload === 'object') cb(normalizeServiceStatus(payload as Partial<ServiceStatus>));
        });
        if (typeof off === 'function') unsubs.push(off);
      }
      return () => {
        for (const off of unsubs) {
          try { off(); } catch { /* ignore */ }
        }
      };
    }

    // Mobile Loopback WebSocket live push
    let closed = false;
    let ws: WebSocket | null = null;
    let timer: number | null = null;

    const connectWS = () => {
      if (closed) return;
      const mb = getMobileBridge();
      if (!mb) return;
      const wsBase = mb.baseUrl.replace(/\/$/, '').replace(/^http/, 'ws');
      ws = new WebSocket(`${wsBase}/ws/events?token=${encodeURIComponent(mb.token)}`);
      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(String(ev.data)) as { event?: string; data?: unknown };
          if (msg.event === 'agent:stats' && msg.data && handlers.onStats) {
            handlers.onStats(normalizeStats(msg.data as Partial<AgentStats>));
          } else if (msg.event === 'agent:logs' && Array.isArray(msg.data) && handlers.onLogs) {
            handlers.onLogs(msg.data as LogEntry[]);
          } else if (msg.event === 'service:status' && msg.data && handlers.onServiceStatus) {
            handlers.onServiceStatus(normalizeServiceStatus(msg.data as Partial<ServiceStatus>));
          }
        } catch {
          // ignore
        }
      };
      ws.onclose = () => {
        if (!closed) {
          timer = window.setTimeout(connectWS, 1500);
        }
      };
    };

    if (getMobileBridge()) {
      connectWS();
    } else {
      window.addEventListener('relaymesh:bridge-ready', connectWS, { once: true });
    }

    return () => {
      closed = true;
      window.removeEventListener('relaymesh:bridge-ready', connectWS);
      if (timer !== null) window.clearTimeout(timer);
      if (ws) ws.close();
    };
  },
};
