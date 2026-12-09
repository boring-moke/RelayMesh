import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { api, getMobilePlatform, normalizeNode, normalizeStats } from '../api/bridge';
import { getCurrentLang } from '../i18n';
import type {
  AppInstance,
  AppTemplate,
  AppTunnelInfo,
  BuildInfo,
  CatalogAppService,
  CatalogState,
  ClusterStats,
  DetectedBrowser,
  ExtensionAPIInfo,
  ExtensionEvent,
  ExtensionManifest,
  MobilePlatform,
  NavViewId,
  NodeInfo,
  NodeMetricsDelta,
  RelayConnectionConfig,
  RemoteSessionInfo,
  RuntimeMode,
  StreamLogEntry,
  ToastMessage,
  UIMode,
} from '../types/relaymesh';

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

const DEFAULT_STATS: ClusterStats = normalizeStats();

const DEFAULT_CATALOG_STATE: CatalogState = {
  version: 1,
  updatedAt: 0,
  pluginsDir: '',
  relaySynced: false,
  lastSyncedAt: 0,
  apps: [],
};

export function checkNodeAppAllowed(node: NodeInfo, app: CatalogAppService): boolean {
  if (!app.enabled) return false;
  if (node.appPolicies && Object.prototype.hasOwnProperty.call(node.appPolicies, app.id)) {
    return Boolean(node.appPolicies[app.id]);
  }
  if (Array.isArray(node.allowedApps) && node.allowedApps.length > 0) {
    return node.allowedApps.includes(app.id);
  }
  return Boolean(app.defaultAllowed);
}

export interface RemoteAuthPromptState {
  kind: 'remote-desktop' | 'remote-shell';
  nodeId?: string;
  nodeName?: string;
  deviceCode?: string;
}

interface RelayContextValue {
  runtimeMode: RuntimeMode;
  mobilePlatform: MobilePlatform;
  uiMode: UIMode;
  setUIMode: (mode: UIMode) => void;
  toggleUIMode: () => void;
  loading: boolean;
  theme: 'dark' | 'light';
  toggleTheme: () => void;
  activeView: NavViewId;
  setActiveView: (v: NavViewId) => void;
  selectedNodeId: string | null;
  setSelectedNodeId: (id: string | null) => void;
  commandPaletteOpen: boolean;
  setCommandPaletteOpen: (open: boolean) => void;

  buildInfo: BuildInfo;
  relayConfig: RelayConnectionConfig;
  nodes: NodeInfo[];
  getNodeById: (id: string) => NodeInfo | undefined;
  stats: ClusterStats;
  apps: AppTemplate[];
  instances: AppInstance[];
  extensions: ExtensionManifest[];
  apiInfo: ExtensionAPIInfo | null;
  events: ExtensionEvent[];
  streamLogs: StreamLogEntry[];
  detectedBrowsers: DetectedBrowser[];
  catalogState: CatalogState;
  appTunnels: AppTunnelInfo[];
  activeRemoteDesktop: RemoteSessionInfo | null;
  activeRemoteShell: RemoteSessionInfo | null;
  remoteAuthPrompt: RemoteAuthPromptState | null;
  toasts: ToastMessage[];

  toast: (kind: ToastMessage['kind'], title: string, detail?: string) => void;
  dismissToast: (id: string) => void;
  refreshAll: () => Promise<void>;
  refreshRelayConfig: () => Promise<void>;
  refreshApps: () => Promise<void>;
  refreshCatalog: () => Promise<void>;
  refreshInstances: () => Promise<void>;
  refreshExtensions: () => Promise<void>;
  refreshAPIInfo: () => Promise<void>;
  upsertNodeLocal: (node: NodeInfo) => void;
  launchDefaultBrowser: (nodeId: string, startUrl?: string) => Promise<void>;
  launchApp: (appId: string, nodeId: string, startUrl?: string) => Promise<void>;
  openRemoteDesktop: (nodeId?: string) => void;
  closeRemoteDesktop: () => void;
  openRemoteShell: (nodeId?: string) => void;
  closeRemoteShell: () => void;
  closeRemoteAuthPrompt: () => void;
  authenticateRemoteSession: (
    kind: 'remote-desktop' | 'remote-shell',
    target: string,
    deviceCode: string,
    passcode: string,
  ) => Promise<void>;
  openAppTunnel: (nodeId: string, appId: string, overridePort?: number, autoLaunch?: boolean) => Promise<AppTunnelInfo | null>;
  closeAppTunnel: (tunnelId: string) => Promise<void>;
  launchAppTunnelClient: (tunnelId: string) => Promise<void>;
}

const RelayContext = createContext<RelayContextValue | null>(null);

export const RelayProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [runtimeMode, setRuntimeMode] = useState<RuntimeMode>(() => api.getRuntimeMode());
  const [mobilePlatform, setMobilePlatform] = useState<MobilePlatform>(() => getMobilePlatform());
  const [uiMode, setUIModeState] = useState<UIMode>(() => {
    try {
      const saved = localStorage.getItem('relaymesh-ui-mode');
      return saved === 'expert' ? 'expert' : 'simple';
    } catch {
      return 'simple';
    }
  });
  const setUIMode = useCallback((mode: UIMode) => {
    setUIModeState(mode);
    try {
      localStorage.setItem('relaymesh-ui-mode', mode);
    } catch {
      // ignore storage errors
    }
  }, []);
  const toggleUIMode = useCallback(() => {
    setUIModeState((prev) => {
      const next: UIMode = prev === 'expert' ? 'simple' : 'expert';
      try {
        localStorage.setItem('relaymesh-ui-mode', next);
      } catch {
        // ignore storage errors
      }
      return next;
    });
  }, []);
  const [loading, setLoading] = useState(true);
  const [theme, setTheme] = useState<'dark' | 'light'>(() => {
    try {
      const saved = localStorage.getItem('relaymesh-theme');
      return saved === 'light' ? 'light' : 'dark';
    } catch {
      return 'dark';
    }
  });
  const [activeView, setActiveView] = useState<NavViewId>('channels');
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null);
  const [commandPaletteOpen, setCommandPaletteOpen] = useState(false);

  // High-performance 1,000+ node store: canonical Map + 200ms rAF throttled snapshot
  const nodeMapRef = useRef<Map<string, NodeInfo>>(new Map());
  const pendingDeltasRef = useRef<Map<string, NodeMetricsDelta>>(new Map());
  const flushTimerRef = useRef<number | null>(null);
  const resyncInFlightRef = useRef(false);
  const [nodes, setNodes] = useState<NodeInfo[]>([]);

  const [buildInfo, setBuildInfo] = useState<BuildInfo>(DEFAULT_BUILD_INFO);
  const [relayConfig, setRelayConfig] = useState<RelayConnectionConfig>(DEFAULT_RELAY_CONFIG);
  const [stats, setStats] = useState<ClusterStats>(DEFAULT_STATS);
  const [apps, setApps] = useState<AppTemplate[]>([]);
  const [instances, setInstances] = useState<AppInstance[]>([]);
  const [extensions, setExtensions] = useState<ExtensionManifest[]>([]);
  const [apiInfo, setApiInfo] = useState<ExtensionAPIInfo | null>(null);
  const [events, setEvents] = useState<ExtensionEvent[]>([]);
  const [streamLogs, setStreamLogs] = useState<StreamLogEntry[]>([]);
  const [detectedBrowsers, setDetectedBrowsers] = useState<DetectedBrowser[]>([]);
  const [catalogState, setCatalogState] = useState<CatalogState>(DEFAULT_CATALOG_STATE);
  const [appTunnels, setAppTunnels] = useState<AppTunnelInfo[]>([]);
  const [activeRemoteDesktop, setActiveRemoteDesktop] = useState<RemoteSessionInfo | null>(null);
  const [activeRemoteShell, setActiveRemoteShell] = useState<RemoteSessionInfo | null>(null);
  const [remoteAuthPrompt, setRemoteAuthPrompt] = useState<RemoteAuthPromptState | null>(null);
  const [toasts, setToasts] = useState<ToastMessage[]>([]);

  const toast = useCallback(
    (kind: ToastMessage['kind'], title: string, detail?: string) => {
      const id = `toast-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      setToasts((prev) => [...prev.slice(-4), { id, kind, title, detail }]);
      window.setTimeout(() => {
        setToasts((prev) => prev.filter((t) => t.id !== id));
      }, 3800);
    },
    [],
  );

  const dismissToast = useCallback((id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  // Theme sync
  useEffect(() => {
    const root = document.documentElement;
    if (theme === 'dark') root.classList.add('dark');
    else root.classList.remove('dark');
    try {
      localStorage.setItem('relaymesh-theme', theme);
    } catch {
      // ignore storage errors
    }
  }, [theme]);

  const toggleTheme = useCallback(() => {
    setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));
  }, []);

  // Global Ctrl+K shortcut
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCommandPaletteOpen((v) => !v);
      } else if (e.key === 'Escape' && commandPaletteOpen) {
        setCommandPaletteOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [commandPaletteOpen]);

  const commitNodesNow = useCallback(() => {
    setNodes(Array.from(nodeMapRef.current.values()));
  }, []);

  const resyncNodes = useCallback(() => {
    if (resyncInFlightRef.current) return;
    resyncInFlightRef.current = true;
    void api
      .listNodes()
      .then((fresh) => {
        const nextMap = new Map<string, NodeInfo>();
        fresh.forEach((n) => {
          const old = nodeMapRef.current.get(n.id);
          if (old && (!n.historyRx || n.historyRx.length === 0) && old.historyRx?.length) {
            n.historyRx = old.historyRx;
            n.historyTx = old.historyTx;
          }
          nextMap.set(n.id, n);
        });
        nodeMapRef.current = nextMap;
        setNodes(Array.from(nextMap.values()));
      })
      .catch(() => {
        // ignore transient resync errors
      })
      .finally(() => {
        resyncInFlightRef.current = false;
      });
  }, []);

  const scheduleFlush = useCallback(() => {
    if (flushTimerRef.current !== null) return;
    flushTimerRef.current = window.setTimeout(() => {
      flushTimerRef.current = null;
      const pending = pendingDeltasRef.current;
      if (pending.size === 0) return;

      const map = nodeMapRef.current;
      let changed = false;
      let missingAny = false;

      pending.forEach((delta, id) => {
        const existing = map.get(id);
        if (!existing) {
          missingAny = true;
          return;
        }
        const nextHistoryRx = existing.historyRx ? [...existing.historyRx, delta.rxBps] : [delta.rxBps];
        const nextHistoryTx = existing.historyTx ? [...existing.historyTx, delta.txBps] : [delta.txBps];
        if (nextHistoryRx.length > 24) nextHistoryRx.shift();
        if (nextHistoryTx.length > 24) nextHistoryTx.shift();

        map.set(id, {
          ...existing,
          status: delta.status || existing.status,
          exitIp: delta.exitIp || existing.exitIp,
          rttMs: delta.rttMs,
          txBytes: delta.txBytes,
          rxBytes: delta.rxBytes,
          txBps: delta.txBps,
          rxBps: delta.rxBps,
          activeStreams: delta.activeStreams,
          totalStreams: delta.totalStreams,
          lastHeartbeat: delta.lastHeartbeat,
          historyRx: nextHistoryRx,
          historyTx: nextHistoryTx,
        });
        changed = true;
      });
      pending.clear();

      if (changed) {
        requestAnimationFrame(() => {
          setNodes(Array.from(nodeMapRef.current.values()));
        });
      }
      if (missingAny) {
        resyncNodes();
      }
    }, 200);
  }, [resyncNodes]);

  const upsertNodeLocal = useCallback(
    (node: NodeInfo) => {
      const normalized = normalizeNode(node);
      const prev = nodeMapRef.current.get(normalized.id);
      if (prev && (!normalized.historyRx || normalized.historyRx.length === 0) && prev.historyRx?.length) {
        normalized.historyRx = prev.historyRx;
        normalized.historyTx = prev.historyTx;
      }
      nodeMapRef.current.set(normalized.id, normalized);
      commitNodesNow();
    },
    [commitNodesNow],
  );

  const getNodeById = useCallback((id: string) => nodeMapRef.current.get(id), []);

  const refreshRelayConfig = useCallback(async () => {
    const cfg = await api.getRelayConfig();
    setRelayConfig(cfg);
  }, []);

  const refreshApps = useCallback(async () => {
    const list = await api.listApps();
    setApps(list);
  }, []);

  const refreshCatalog = useCallback(async () => {
    const [cat, tuns] = await Promise.all([
      api.getCatalogState().catch(() => DEFAULT_CATALOG_STATE),
      api.listAppTunnels().catch(() => [] as AppTunnelInfo[]),
    ]);
    setCatalogState(cat);
    setAppTunnels(tuns);
  }, []);

  const refreshInstances = useCallback(async () => {
    const list = await api.listInstances();
    setInstances(list);
  }, []);

  const refreshExtensions = useCallback(async () => {
    const list = await api.listExtensions();
    setExtensions(list);
  }, []);

  const refreshAPIInfo = useCallback(async () => {
    const info = await api.getExtensionAPIInfo();
    setApiInfo(info);
  }, []);

  const refreshAll = useCallback(async () => {
    try {
      const [
        info,
        savedRelay,
        nodeList,
        clusterStats,
        appList,
        instList,
        extList,
        extApi,
        recentEvts,
        recentStreams,
        browsers,
        catState,
        tunnelsList,
      ] = await Promise.all([
        api.getBuildInfo().catch(() => DEFAULT_BUILD_INFO),
        api.getRelayConfig().catch(() => DEFAULT_RELAY_CONFIG),
        api.listNodes(),
        api.getClusterStats(),
        api.listApps(),
        api.listInstances(),
        api.listExtensions(),
        api.getExtensionAPIInfo(),
        api.listRecentEvents(100),
        api.getAllStreamLogs(120),
        api.detectBrowsers().catch(() => [] as DetectedBrowser[]),
        api.getCatalogState().catch(() => DEFAULT_CATALOG_STATE),
        api.listAppTunnels().catch(() => [] as AppTunnelInfo[]),
      ]);

      const nextMap = new Map<string, NodeInfo>();
      nodeList.forEach((n) => {
        const prev = nodeMapRef.current.get(n.id);
        if (prev && (!n.historyRx || n.historyRx.length === 0) && prev.historyRx?.length) {
          n.historyRx = prev.historyRx;
          n.historyTx = prev.historyTx;
        }
        nextMap.set(n.id, n);
      });
      nodeMapRef.current = nextMap;

      setBuildInfo(info);
      setRelayConfig(savedRelay);
      setNodes(Array.from(nextMap.values()));
      setStats(clusterStats);
      setApps(appList);
      setInstances(instList);
      setExtensions(extList);
      setApiInfo(extApi);
      setEvents(recentEvts);
      setStreamLogs(recentStreams);
      setDetectedBrowsers(browsers);
      setCatalogState(catState);
      setAppTunnels(tunnelsList);
    } catch (err) {
      toast('error', '初始化状态拉取失败', err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, [toast]);

  // Initial hydration + Wails/Mobile Event Bus subscriptions
  useEffect(() => {
    const onBridgeReady = () => {
      setRuntimeMode(api.getRuntimeMode());
      setMobilePlatform(getMobilePlatform());
      void refreshAll();
    };
    window.addEventListener('relaymesh:bridge-ready', onBridgeReady);
    void refreshAll();

    const unsubs = [
      api.subscribe('nodes:snapshot', (payload) => {
        if (!Array.isArray(payload)) return;
        const map = new Map<string, NodeInfo>();
        for (const item of payload) {
          const n = normalizeNode(item as Partial<NodeInfo>);
          const old = nodeMapRef.current.get(n.id);
          if (old && (!n.historyRx || n.historyRx.length === 0) && old.historyRx?.length) {
            n.historyRx = old.historyRx;
            n.historyTx = old.historyTx;
          }
          map.set(n.id, n);
        }
        nodeMapRef.current = map;
        pendingDeltasRef.current.clear();
        commitNodesNow();
      }),

      api.subscribe('nodes:metrics_batch', (payload) => {
        if (!Array.isArray(payload)) return;
        const pending = pendingDeltasRef.current;
        for (const raw of payload) {
          const d = raw as NodeMetricsDelta;
          if (d && d.id) {
            pending.set(d.id, d);
          }
        }
        scheduleFlush();
      }),

      api.subscribe('nodes:upsert', (payload) => {
        if (!payload || typeof payload !== 'object') return;
        upsertNodeLocal(payload as NodeInfo);
      }),

      api.subscribe('nodes:remove', (payload) => {
        const id =
          typeof payload === 'string'
            ? payload
            : (payload as { id?: string; nodeId?: string } | null)?.id ??
              (payload as { nodeId?: string } | null)?.nodeId;
        if (!id) return;
        nodeMapRef.current.delete(id);
        commitNodesNow();
        setSelectedNodeId((cur) => (cur === id ? null : cur));
      }),

      api.subscribe('cluster:stats', (payload) => {
        if (payload && typeof payload === 'object') {
          const nextStats = normalizeStats(payload as Partial<ClusterStats>);
          setStats(nextStats);
          if (nextStats.totalNodes !== nodeMapRef.current.size) {
            resyncNodes();
          }
        }
      }),

      api.subscribe('instances:changed', (payload) => {
        if (Array.isArray(payload)) {
          setInstances(payload as AppInstance[]);
        } else {
          void refreshInstances();
        }
      }),

      api.subscribe('extensions:event', (payload) => {
        if (payload && typeof payload === 'object') {
          setEvents((prev) => [payload as ExtensionEvent, ...prev.slice(0, 149)]);
        }
      }),

      api.subscribe('streams:log', (payload) => {
        if (payload && typeof payload === 'object') {
          setStreamLogs((prev) => [payload as StreamLogEntry, ...prev.slice(0, 199)]);
        }
      }),

      api.subscribe('catalog:updated', (payload) => {
        if (payload && typeof payload === 'object') {
          const st = payload as CatalogState;
          setCatalogState({ ...DEFAULT_CATALOG_STATE, ...st, apps: Array.isArray(st.apps) ? st.apps : [] });
        }
      }),

      api.subscribe('apptunnels:changed', (payload) => {
        if (Array.isArray(payload)) {
          setAppTunnels(payload as AppTunnelInfo[]);
        }
      }),
    ];

    return () => {
      window.removeEventListener('relaymesh:bridge-ready', onBridgeReady);
      unsubs.forEach((u) => u());
      if (flushTimerRef.current !== null) {
        window.clearTimeout(flushTimerRef.current);
      }
    };
  }, [commitNodesNow, refreshAll, refreshInstances, resyncNodes, scheduleFlush, upsertNodeLocal]);

  const launchApp = useCallback(
    async (appId: string, nodeId: string, startUrl = '') => {
      const zh = getCurrentLang() === 'zh';
      try {
        const inst = await api.launchAppOnNode(appId, nodeId, [], startUrl);
        await refreshInstances();
        toast(
          'success',
          zh ? `已启动 ${inst.appName}` : `Launched ${inst.appName}`,
          zh
            ? `绑定通道 ${inst.nodeName || nodeId} · 端口 :${inst.localPort || 'unified'}`
            : `Node ${inst.nodeName || nodeId} · Port :${inst.localPort || 'unified'}`,
        );
      } catch (err) {
        toast('error', zh ? '应用启动失败' : 'Failed to launch app', err instanceof Error ? err.message : String(err));
      }
    },
    [refreshInstances, toast],
  );

  const launchDefaultBrowser = useCallback(
    async (nodeId: string, startUrl = '') => {
      const browserApp =
        apps.find((a) => a.id === 'builtin-browser') ||
        apps.find((a) => a.adapterMode === 'browser') ||
        apps[0];
      if (!browserApp) {
        toast('warning', getCurrentLang() === 'zh' ? '未找到可用的浏览器应用模板' : 'No browser app template found');
        return;
      }
      await launchApp(
        browserApp.id,
        nodeId,
        startUrl || browserApp.browserOptions?.startUrl || 'https://ip.sb',
      );
    },
    [apps, launchApp, toast],
  );

  const openRemoteDesktop = useCallback((nodeId?: string) => {
    const node = nodeId ? nodeMapRef.current.get(nodeId) : undefined;
    setRemoteAuthPrompt({
      kind: 'remote-desktop',
      nodeId: node?.id || nodeId || '',
      nodeName: node ? node.alias || node.name : '',
      deviceCode: node?.deviceCode || '',
    });
  }, []);

  const closeRemoteDesktop = useCallback(() => {
    setActiveRemoteDesktop((prev) => {
      if (prev) void api.closeRemoteSession(prev.id).catch(() => {});
      return null;
    });
  }, []);

  const openRemoteShell = useCallback((nodeId?: string) => {
    const node = nodeId ? nodeMapRef.current.get(nodeId) : undefined;
    setRemoteAuthPrompt({
      kind: 'remote-shell',
      nodeId: node?.id || nodeId || '',
      nodeName: node ? node.alias || node.name : '',
      deviceCode: node?.deviceCode || '',
    });
  }, []);

  const closeRemoteShell = useCallback(() => {
    setActiveRemoteShell((prev) => {
      if (prev) void api.closeRemoteSession(prev.id).catch(() => {});
      return null;
    });
  }, []);

  const closeRemoteAuthPrompt = useCallback(() => {
    setRemoteAuthPrompt(null);
  }, []);

  const authenticateRemoteSession = useCallback(
    async (
      kind: 'remote-desktop' | 'remote-shell',
      target: string,
      deviceCode: string,
      passcode: string,
    ) => {
      const zh = getCurrentLang() === 'zh';
      if (kind === 'remote-shell') {
        const sess = await api.openRemoteShellSession(target, deviceCode, passcode);
        setRemoteAuthPrompt(null);
        setActiveRemoteShell(sess);
        toast(
          'success',
          zh ? '动态密钥验证通过 · 已连接远程终端' : 'Passcode verified · Remote Shell connected',
          sess.nodeName,
        );
        return;
      }
      const sess = await api.openRemoteDesktopSession(target, deviceCode, passcode);
      setRemoteAuthPrompt(null);
      setActiveRemoteDesktop(sess);
      toast(
        'success',
        zh ? '动态密钥验证通过 · 已连接远程桌面' : 'Passcode verified · Remote Desktop connected',
        sess.nodeName,
      );
    },
    [toast],
  );

  const openAppTunnel = useCallback(
    async (nodeId: string, appId: string, overridePort = 0, autoLaunch = false): Promise<AppTunnelInfo | null> => {
      const zh = getCurrentLang() === 'zh';
      try {
        const info = await api.openAppTunnel(nodeId, appId, overridePort);
        setAppTunnels((prev) => [info, ...prev.filter((t) => t.id !== info.id)]);
        toast(
          'success',
          zh ? `已建立应用隧道: ${info.appName}` : `App tunnel open: ${info.appName}`,
          zh ? `本地地址 ${info.localAddr}` : `Local address ${info.localAddr}`,
        );
        if (autoLaunch) {
          void api.launchAppTunnelClient(info.id).catch(() => {});
        }
        return info;
      } catch (err) {
        toast('error', zh ? '建立应用连接隧道失败' : 'Failed to open app tunnel', err instanceof Error ? err.message : String(err));
        return null;
      }
    },
    [toast],
  );

  const closeAppTunnel = useCallback(
    async (tunnelId: string) => {
      const zh = getCurrentLang() === 'zh';
      try {
        await api.closeAppTunnel(tunnelId);
        setAppTunnels((prev) => prev.filter((t) => t.id !== tunnelId));
        toast('info', zh ? '已关闭应用转发隧道' : 'App tunnel closed');
      } catch (err) {
        toast('error', zh ? '关闭隧道失败' : 'Failed to close tunnel', err instanceof Error ? err.message : String(err));
      }
    },
    [toast],
  );

  const launchAppTunnelClient = useCallback(
    async (tunnelId: string) => {
      const zh = getCurrentLang() === 'zh';
      try {
        await api.launchAppTunnelClient(tunnelId);
        toast('success', zh ? '已呼起本地应用客户端' : 'Launched local app client');
      } catch (err) {
        toast('info', zh ? '本地隧道连接提示' : 'Local tunnel notice', err instanceof Error ? err.message : String(err));
      }
    },
    [toast],
  );

  const value = useMemo<RelayContextValue>(
    () => ({
      runtimeMode,
      mobilePlatform,
      uiMode,
      setUIMode,
      toggleUIMode,
      loading,
      theme,
      toggleTheme,
      activeView,
      setActiveView,
      selectedNodeId,
      setSelectedNodeId,
      commandPaletteOpen,
      setCommandPaletteOpen,
      buildInfo,
      relayConfig,
      nodes,
      getNodeById,
      stats,
      apps,
      instances,
      extensions,
      apiInfo,
      events,
      streamLogs,
      detectedBrowsers,
      catalogState,
      appTunnels,
      activeRemoteDesktop,
      activeRemoteShell,
      remoteAuthPrompt,
      toasts,
      toast,
      dismissToast,
      refreshAll,
      refreshRelayConfig,
      refreshApps,
      refreshCatalog,
      refreshInstances,
      refreshExtensions,
      refreshAPIInfo,
      upsertNodeLocal,
      launchDefaultBrowser,
      launchApp,
      openRemoteDesktop,
      closeRemoteDesktop,
      openRemoteShell,
      closeRemoteShell,
      closeRemoteAuthPrompt,
      authenticateRemoteSession,
      openAppTunnel,
      closeAppTunnel,
      launchAppTunnelClient,
    }),
    [
      runtimeMode,
      mobilePlatform,
      uiMode,
      setUIMode,
      toggleUIMode,
      loading,
      theme,
      toggleTheme,
      activeView,
      selectedNodeId,
      commandPaletteOpen,
      buildInfo,
      relayConfig,
      nodes,
      getNodeById,
      stats,
      apps,
      instances,
      extensions,
      apiInfo,
      events,
      streamLogs,
      detectedBrowsers,
      catalogState,
      appTunnels,
      activeRemoteDesktop,
      activeRemoteShell,
      remoteAuthPrompt,
      toasts,
      toast,
      dismissToast,
      refreshAll,
      refreshRelayConfig,
      refreshApps,
      refreshCatalog,
      refreshInstances,
      refreshExtensions,
      refreshAPIInfo,
      upsertNodeLocal,
      launchDefaultBrowser,
      launchApp,
      openRemoteDesktop,
      closeRemoteDesktop,
      openRemoteShell,
      closeRemoteShell,
      closeRemoteAuthPrompt,
      authenticateRemoteSession,
      openAppTunnel,
      closeAppTunnel,
      launchAppTunnelClient,
    ],
  );

  return <RelayContext.Provider value={value}>{children}</RelayContext.Provider>;
};

export function useRelay(): RelayContextValue {
  const ctx = useContext(RelayContext);
  if (!ctx) {
    throw new Error('useRelay must be used within RelayProvider');
  }
  return ctx;
}
