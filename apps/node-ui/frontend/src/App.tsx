import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  Blocks,
  Globe,
  Moon,
  Radio,
  ShieldCheck,
  Sliders,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Terminal,
} from 'lucide-react';
import {
  agentBridge,
  EMPTY_BUILD_INFO,
  EMPTY_CONFIG,
  EMPTY_SERVICE_STATUS,
  EMPTY_STATS,
  getNodePlatform,
  isMobileRuntime,
  isWailsRuntime,
} from './api/bridge';
import { ToastContainer } from './components/ToastContainer';
import { LangProvider, useLang } from './i18n';
import type {
  AgentConfig,
  AgentStats,
  BuildInfo,
  LogEntry,
  NodeUIMode,
  ServiceStatus,
  TabId,
  ThemeMode,
  ToastItem,
  ToastKind,
} from './types/agent';
import { extractErrorMessage, formatBps } from './utils/format';
import { AppsConsentView, resolveAppAllowed } from './views/AppsConsentView';
import { ConfigView } from './views/ConfigView';
import { LogsView } from './views/LogsView';
import { OverviewView } from './views/OverviewView';
import { ServiceView } from './views/ServiceView';
import { SimpleNodeView } from './views/SimpleNodeView';

function getInitialTheme(): ThemeMode {
  try {
    return localStorage.getItem('relaymesh-agent-theme') === 'light' ? 'light' : 'dark';
  } catch {
    return 'dark';
  }
}

function getInitialMode(): NodeUIMode {
  try {
    return localStorage.getItem('relaymesh-node-ui-mode') === 'expert' ? 'expert' : 'simple';
  } catch {
    return 'simple';
  }
}

const LangToggleButton: React.FC = () => {
  const { lang, toggleLang, t } = useLang();
  return (
    <button
      type="button"
      onClick={toggleLang}
      title={t('lang.toggleTooltip')}
      aria-label={t('lang.toggleTooltip')}
      className="h-8 px-2.5 rounded-xl bg-elevated hover:bg-subtle border border-line text-[11.5px] font-medium inline-flex items-center gap-1 whitespace-nowrap shrink-0 transition-colors"
    >
      <Globe className="w-3.5 h-3.5 text-sky-500 shrink-0" />
      <span className={lang === 'en' ? 'text-ink font-semibold' : 'text-ink-muted'}>EN</span>
      <span className="text-line-strong">/</span>
      <span className={lang === 'zh' ? 'text-ink font-semibold' : 'text-ink-muted'}>中文</span>
    </button>
  );
};

const NodeShell: React.FC = () => {
  const { t } = useLang();

  const [theme, setTheme] = useState<ThemeMode>(getInitialTheme);
  const [uiMode, setUIModeState] = useState<NodeUIMode>(getInitialMode);
  const [activeTab, setActiveTab] = useState<TabId>('overview');

  const [buildInfo, setBuildInfo] = useState<BuildInfo>(EMPTY_BUILD_INFO);
  const [config, setConfig] = useState<AgentConfig>(EMPTY_CONFIG);
  const [stats, setStats] = useState<AgentStats>(EMPTY_STATS);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [serviceStatus, setServiceStatus] = useState<ServiceStatus>(EMPTY_SERVICE_STATUS);

  const [serviceLogs, setServiceLogs] = useState<string>('');
  const [loadingServiceLogs, setLoadingServiceLogs] = useState<boolean>(false);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [configDirty, setConfigDirty] = useState<boolean>(false);
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  const wailsNative = isWailsRuntime();
  const mobileNative = isMobileRuntime();
  const nodePlatform = getNodePlatform();

  const toggleUIMode = useCallback(() => {
    setUIModeState((prev) => {
      const next: NodeUIMode = prev === 'expert' ? 'simple' : 'expert';
      try {
        localStorage.setItem('relaymesh-node-ui-mode', next);
      } catch {
        // ignore
      }
      return next;
    });
  }, []);

  const notify = useCallback((kind: ToastKind, title: string, detail?: string) => {
    const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    setToasts((prev) => [...prev.slice(-3), { id, kind, title, detail }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((item) => item.id !== id));
    }, 3800);
  }, []);

  const dismissToast = useCallback((id: string) => {
    setToasts((prev) => prev.filter((item) => item.id !== id));
  }, []);

  useEffect(() => {
    const root = document.documentElement;
    if (theme === 'dark') root.classList.add('dark');
    else root.classList.remove('dark');
    try {
      localStorage.setItem('relaymesh-agent-theme', theme);
    } catch {
      // ignore
    }
  }, [theme]);

  const toggleTheme = useCallback(() => {
    setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (uiMode !== 'expert') return;
      if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey) return;
      if (e.key === '1') { e.preventDefault(); setActiveTab('overview'); }
      else if (e.key === '2') { e.preventDefault(); setActiveTab('apps'); }
      else if (e.key === '3') { e.preventDefault(); setActiveTab('config'); }
      else if (e.key === '4') { e.preventDefault(); setActiveTab('service'); }
      else if (e.key === '5') { e.preventDefault(); setActiveTab('logs'); }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [uiMode]);

  useEffect(() => {
    let active = true;

    const hydrate = async () => {
      const results = await Promise.allSettled([
        agentBridge.getBuildInfo(),
        agentBridge.getConfig(),
        agentBridge.getStats(),
        agentBridge.getLogs(150),
        agentBridge.getServiceStatus(),
      ]);
      if (!active) return;
      if (results[0].status === 'fulfilled') setBuildInfo(results[0].value);
      if (results[1].status === 'fulfilled') setConfig(results[1].value);
      if (results[2].status === 'fulfilled') setStats(results[2].value);
      if (results[3].status === 'fulfilled') setLogs(results[3].value);
      if (results[4].status === 'fulfilled') setServiceStatus(results[4].value);
    };

    const onBridgeReady = () => void hydrate();
    window.addEventListener('relaymesh:bridge-ready', onBridgeReady);
    void hydrate();

    const unsub = agentBridge.subscribeEvents({
      onStats: (nextStats) => { if (active) setStats(nextStats); },
      onLogs: (nextLogs) => { if (active) setLogs(nextLogs); },
      onServiceStatus: (nextStatus) => { if (active) setServiceStatus(nextStatus); },
    });

    return () => {
      active = false;
      window.removeEventListener('relaymesh:bridge-ready', onBridgeReady);
      unsub();
    };
  }, []);

  const refreshServiceLogs = useCallback(
    async (lines = 120) => {
      setLoadingServiceLogs(true);
      try {
        setServiceLogs(await agentBridge.readServiceLogs(lines));
      } catch (err) {
        notify('error', t('toast.readLogsFail'), extractErrorMessage(err));
      } finally {
        setLoadingServiceLogs(false);
      }
    },
    [notify, t],
  );

  const handleStartAgent = useCallback(async () => {
    setBusyAction('start');
    try {
      await agentBridge.startAgent();
      const [nextStats, nextCfg, nextSvc] = await Promise.all([
        agentBridge.getStats(),
        agentBridge.getConfig(),
        agentBridge.getServiceStatus(),
      ]);
      setStats(nextStats);
      setConfig(nextCfg);
      setServiceStatus(nextSvc);
      notify('success', t('toast.connecting'), nextCfg.relayAddr || undefined);
    } catch (err) {
      notify('error', t('toast.connectFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleStopAgent = useCallback(async () => {
    setBusyAction('stop');
    try {
      await agentBridge.stopAgent();
      const [nextStats, nextSvc] = await Promise.all([
        agentBridge.getStats(),
        agentBridge.getServiceStatus(),
      ]);
      setStats(nextStats);
      setServiceStatus(nextSvc);
      notify('info', t('toast.disconnected'));
    } catch (err) {
      notify('error', t('toast.disconnectFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleRestartAgent = useCallback(async () => {
    setBusyAction('restart');
    try {
      await agentBridge.restartAgent();
      const [nextStats, nextSvc] = await Promise.all([
        agentBridge.getStats(),
        agentBridge.getServiceStatus(),
      ]);
      setStats(nextStats);
      setServiceStatus(nextSvc);
      notify('success', t('toast.reconnecting'));
    } catch (err) {
      notify('error', t('toast.reconnectFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleSaveConfig = useCallback(
    async (nextCfg: AgentConfig, reconnect: boolean): Promise<boolean> => {
      setBusyAction(reconnect ? 'saveReconnect' : 'save');
      try {
        const saved = await agentBridge.saveConfig(nextCfg);
        setConfig(saved);
        setConfigDirty(false);
        if (reconnect) {
          await agentBridge.restartAgent();
          const [nextStats, nextSvc] = await Promise.all([
            agentBridge.getStats(),
            agentBridge.getServiceStatus(),
          ]);
          setStats(nextStats);
          setServiceStatus(nextSvc);
          notify('success', t('toast.savedAndConnected'), saved.relayAddr);
        } else {
          notify('success', t('toast.saved'), saved.relayAddr || undefined);
        }
        return true;
      } catch (err) {
        notify('error', t('toast.saveFail'), extractErrorMessage(err));
        return false;
      } finally {
        setBusyAction(null);
      }
    },
    [notify, t],
  );

  const handleImportQuickJoin = useCallback(
    async (raw: string): Promise<AgentConfig | null> => {
      setBusyAction('import');
      try {
        const imported = await agentBridge.importQuickJoin(raw);
        setConfig(imported);
        setConfigDirty(false);
        notify('success', t('toast.imported'), imported.relayAddr || undefined);
        return imported;
      } catch (err) {
        notify('error', t('toast.importFail'), extractErrorMessage(err));
        return null;
      } finally {
        setBusyAction(null);
      }
    },
    [notify, t],
  );

  const handleRefreshServiceStatus = useCallback(async () => {
    setBusyAction('refreshService');
    try {
      setServiceStatus(await agentBridge.getServiceStatus());
      notify('info', t('toast.serviceRefreshed'));
    } catch (err) {
      notify('error', t('toast.refreshFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleInstallService = useCallback(async () => {
    setBusyAction('installService');
    try {
      const next = await agentBridge.installService();
      setServiceStatus(next);
      setStats(await agentBridge.getStats());
      notify(
        'success',
        next.running ? t('toast.serviceInstalledRunning') : t('toast.serviceInstalled'),
        next.serviceName,
      );
    } catch (err) {
      notify('error', t('toast.serviceInstallFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleUninstallService = useCallback(async () => {
    setBusyAction('uninstallService');
    try {
      const next = await agentBridge.uninstallService();
      setServiceStatus(next);
      notify('info', t('toast.serviceUninstalled'), next.serviceName);
    } catch (err) {
      notify('error', t('toast.uninstallFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleStartService = useCallback(async () => {
    setBusyAction('startService');
    try {
      const next = await agentBridge.startService();
      setServiceStatus(next);
      setStats(await agentBridge.getStats());
      notify('success', t('toast.serviceStarted'), next.serviceName);
    } catch (err) {
      notify('error', t('toast.startFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleStopService = useCallback(async () => {
    setBusyAction('stopService');
    try {
      const next = await agentBridge.stopService();
      setServiceStatus(next);
      notify('info', t('toast.serviceStopped'), next.serviceName);
    } catch (err) {
      notify('error', t('toast.stopFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleToggleUserAutoStart = useCallback(
    async (enabled: boolean) => {
      setBusyAction('userAutoStart');
      try {
        setServiceStatus(await agentBridge.setUserAutoStart(enabled));
        notify('success', enabled ? t('toast.autoStartOn') : t('toast.autoStartOff'));
      } catch (err) {
        notify('error', t('toast.updateFail'), extractErrorMessage(err));
      } finally {
        setBusyAction(null);
      }
    },
    [notify, t],
  );

  const handleStartStandalone = useCallback(async () => {
    setBusyAction('startStandalone');
    try {
      const next = await agentBridge.startStandaloneService();
      setServiceStatus(next);
      setStats(await agentBridge.getStats());
      notify('success', t('toast.standaloneStarted'));
    } catch (err) {
      notify('error', t('toast.startFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleStopStandalone = useCallback(async () => {
    setBusyAction('stopStandalone');
    try {
      const next = await agentBridge.stopStandaloneService();
      setServiceStatus(next);
      setStats(await agentBridge.getStats());
      notify('info', t('toast.standaloneStopped'));
    } catch (err) {
      notify('error', t('toast.stopFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleToggleAppPolicy = useCallback(
    async (appID: string, allowed: boolean) => {
      setBusyAction(`policy:${appID}`);
      try {
        const saved = await agentBridge.setAppPolicy(appID, allowed);
        setConfig(saved);
        setStats(await agentBridge.getStats());
        notify(
          allowed ? 'success' : 'warning',
          allowed ? t('toast.policyAllowed') : t('toast.policyRevoked'),
          t('toast.policyLive', { appId: appID }),
        );
      } catch (err) {
        notify('error', t('toast.policyFail'), extractErrorMessage(err));
      } finally {
        setBusyAction(null);
      }
    },
    [notify, t],
  );

  const handleRegenerateDeviceCode = useCallback(async () => {
    setBusyAction('resetCode');
    try {
      const saved = await agentBridge.regenerateDeviceCode();
      setConfig(saved);
      setStats(await agentBridge.getStats());
      notify('success', t('toast.codeRegenerated'), saved.deviceCode);
    } catch (err) {
      notify('error', t('toast.codeFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleRotatePasscode = useCallback(async () => {
    setBusyAction('rotatePass');
    try {
      await agentBridge.rotateRemotePasscode();
      setStats(await agentBridge.getStats());
      notify('success', t('toast.passcodeRotated'));
    } catch (err) {
      notify('error', t('toast.passcodeFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const handleSetPasscodePolicy = useCallback(
    async (policy: string) => {
      setBusyAction('passPolicy');
      try {
        const saved = await agentBridge.setRemotePasscodePolicy(policy);
        setConfig(saved);
        setStats(await agentBridge.getStats());
        notify('success', t('toast.policyUpdated'));
      } catch (err) {
        notify('error', t('toast.policyUpdateFail'), extractErrorMessage(err));
      } finally {
        setBusyAction(null);
      }
    },
    [notify, t],
  );

  const handleDisconnectAllRemote = useCallback(async () => {
    setBusyAction('killRemote');
    try {
      await agentBridge.disconnectAllRemoteSessions();
      setStats(await agentBridge.getStats());
      notify('warning', t('toast.allRemoteKilled'));
    } catch (err) {
      notify('error', t('toast.killRemoteFail'), extractErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  }, [notify, t]);

  const allowedAppCount = useMemo(
    () =>
      (stats.appCatalog ?? []).filter((a) =>
        resolveAppAllowed(a, config.appPolicies, stats.appPolicies),
      ).length,
    [stats.appCatalog, config.appPolicies, stats.appPolicies],
  );

  const errorLogCount = useMemo(
    () => logs.filter((item) => (item.level || '').toLowerCase() === 'error').length,
    [logs],
  );

  const displayVersion = (buildInfo.version || stats.version || '2.0.0').replace(/^v/, '');
  const runtimeBadge = mobileNative
    ? nodePlatform === 'ios'
      ? 'iPhone / iPad'
      : 'Android'
    : wailsNative
      ? 'Desktop'
      : 'Node';

  const tabs: Array<{
    id: TabId;
    label: string;
    shortLabel: string;
    icon: React.ReactNode;
    indicator?: React.ReactNode;
  }> = [
    {
      id: 'overview',
      label: t('nav.overview'),
      shortLabel: t('nav.overview.short'),
      icon: <Activity className="w-3.5 h-3.5" />,
    },
    {
      id: 'apps',
      label: t('nav.apps'),
      shortLabel: t('nav.apps.short'),
      icon: <Blocks className="w-3.5 h-3.5" />,
      indicator: (
        <span className="px-1.5 py-0 rounded-full text-[10px] font-mono font-semibold bg-emerald-500/15 text-emerald-600 dark:text-emerald-300 border border-emerald-500/25">
          {allowedAppCount}
        </span>
      ),
    },
    {
      id: 'config',
      label: t('nav.config'),
      shortLabel: t('nav.config.short'),
      icon: <SlidersHorizontal className="w-3.5 h-3.5" />,
      indicator:
        configDirty || !config.relayAddr.trim() ? (
          <span className="w-1.5 h-1.5 rounded-full bg-amber-400" />
        ) : undefined,
    },
    {
      id: 'service',
      label: t('nav.service'),
      shortLabel: t('nav.service.short'),
      icon: <ShieldCheck className="w-3.5 h-3.5" />,
      indicator:
        serviceStatus.running || serviceStatus.standaloneRunning ? (
          <span className="w-1.5 h-1.5 rounded-full bg-emerald-400" />
        ) : undefined,
    },
    {
      id: 'logs',
      label: t('nav.logs'),
      shortLabel: t('nav.logs.short'),
      icon: <Terminal className="w-3.5 h-3.5" />,
      indicator:
        errorLogCount > 0 ? (
          <span className="px-1.5 py-0 rounded-full text-[10px] font-mono font-semibold bg-rose-500/15 text-rose-500 border border-rose-500/25">
            {errorLogCount > 99 ? '99+' : errorLogCount}
          </span>
        ) : undefined,
    },
  ];

  // =========================================================================
  // DEFAULT: ULTRA-SIMPLE PRODUCTION MODE (Desktop + iPhone + Android)
  // =========================================================================
  if (uiMode === 'simple') {
    return (
      <div className="h-dvh w-screen flex flex-col bg-canvas text-ink overflow-hidden select-none pt-safe pb-safe">
        <header className="h-[52px] shrink-0 bg-sidebar/90 glass-surface border-b border-line px-4 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-sky-400 via-cyan-500 to-indigo-500 flex items-center justify-center shadow-glow shrink-0">
              <Radio className="w-4 h-4 text-slate-950 stroke-[2.5]" />
            </div>
            <div className="min-w-0">
              <div className="flex items-center gap-1.5 leading-none">
                <span className="text-[14px] font-bold tracking-tight text-ink truncate">
                  RelayMesh Node
                </span>
              </div>
              <div className="text-[10.5px] font-mono text-ink-muted mt-0.5 leading-none truncate">
                v{displayVersion} · {runtimeBadge}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <LangToggleButton />

            <button
              type="button"
              onClick={toggleUIMode}
              className="h-8 px-3 rounded-xl bg-elevated hover:bg-subtle border border-line text-[12px] font-medium text-ink-secondary hover:text-ink inline-flex items-center gap-1.5 whitespace-nowrap transition-colors"
              title={t('mode.expertTooltip')}
            >
              <Sliders className="w-3.5 h-3.5 text-sky-500 shrink-0" />
              {t('mode.expert')}
            </button>

            <button
              type="button"
              onClick={toggleTheme}
              className="w-8 h-8 rounded-xl bg-elevated hover:bg-subtle border border-line flex items-center justify-center text-ink-secondary hover:text-ink shrink-0 transition-colors"
              title={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
            >
              {theme === 'dark' ? (
                <Sun className="w-3.5 h-3.5 text-amber-400" />
              ) : (
                <Moon className="w-3.5 h-3.5 text-sky-500" />
              )}
            </button>
          </div>
        </header>

        <SimpleNodeView
          config={config}
          stats={stats}
          serviceStatus={serviceStatus}
          busyAction={busyAction}
          onStartAgent={handleStartAgent}
          onStopAgent={handleStopAgent}
          onSaveConfig={handleSaveConfig}
          onImportQuickJoin={handleImportQuickJoin}
          onToggleAppPolicy={handleToggleAppPolicy}
          onRegenerateDeviceCode={handleRegenerateDeviceCode}
          onRotatePasscode={handleRotatePasscode}
          onSetPasscodePolicy={handleSetPasscodePolicy}
          onDisconnectAllRemote={handleDisconnectAllRemote}
          onNotify={notify}
        />

        <ToastContainer toasts={toasts} onDismiss={dismissToast} />
      </div>
    );
  }

  // =========================================================================
  // EXPERT MODE: FULL 5-TAB ENGINEERING CONSOLE (Desktop + Mobile Bottom Nav)
  // =========================================================================
  return (
    <div className="h-dvh w-screen flex flex-col bg-canvas text-ink overflow-hidden select-none pt-safe">
      <header className="h-[52px] shrink-0 bg-sidebar/95 glass-surface border-b border-line px-4 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 min-w-0 shrink-0">
          <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-sky-400 via-cyan-500 to-indigo-500 flex items-center justify-center shadow-glow shrink-0">
            <Radio className="w-4 h-4 text-slate-950 stroke-[2.5]" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-1.5 leading-none">
              <span className="text-[13.5px] font-bold tracking-tight text-ink">RelayMesh</span>
              <span className="px-1.5 py-0.5 rounded text-[10px] font-semibold bg-elevated text-ink-secondary border border-line whitespace-nowrap">
                {t('mode.nodeExpertBadge')}
              </span>
            </div>
            <div className="text-[10px] font-mono text-ink-muted mt-0.5 leading-none">
              v{displayVersion} · {runtimeBadge}
            </div>
          </div>
        </div>

        {/* Desktop Segmented Navigation Tabs */}
        <nav
          role="tablist"
          aria-label={t('nav.aria')}
          className="hidden md:inline-flex items-center p-1 rounded-xl bg-elevated/80 border border-line gap-0.5"
        >
          {tabs.map((tab) => {
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setActiveTab(tab.id)}
                className={`inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-[12px] font-medium transition-all whitespace-nowrap shrink-0 ${
                  active
                    ? 'bg-surface text-ink shadow-sm border border-line'
                    : 'text-ink-secondary hover:text-ink border border-transparent'
                }`}
              >
                <span className={active ? 'text-sky-500 dark:text-sky-400' : 'text-ink-muted'}>
                  {tab.icon}
                </span>
                <span>{tab.label}</span>
                {tab.indicator}
              </button>
            );
          })}
        </nav>

        <div className="flex items-center gap-2 shrink-0">
          <LangToggleButton />

          <button
            type="button"
            onClick={toggleUIMode}
            title={t('mode.simpleTooltip')}
            className="h-8 px-3 rounded-xl bg-sky-500/15 hover:bg-sky-500/25 border border-sky-500/30 text-[12px] font-medium text-sky-600 dark:text-sky-300 inline-flex items-center gap-1.5 whitespace-nowrap"
          >
            <Sparkles className="w-3.5 h-3.5 shrink-0" />
            {t('mode.simple')}
          </button>

          <button
            type="button"
            onClick={toggleTheme}
            title={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
            className="w-8 h-8 rounded-xl bg-elevated/70 hover:bg-subtle border border-line flex items-center justify-center text-ink-secondary hover:text-ink shrink-0 transition-colors"
          >
            {theme === 'dark' ? (
              <Sun className="w-3.5 h-3.5 text-amber-400" />
            ) : (
              <Moon className="w-3.5 h-3.5 text-sky-500" />
            )}
          </button>
        </div>
      </header>

      <main
        className={`flex-1 min-h-0 px-4 sm:px-5 pt-4 ${
          activeTab === 'logs' ? 'overflow-hidden flex flex-col' : 'overflow-y-auto'
        }`}
      >
        <div
          className={`mx-auto w-full max-w-[1000px] ${
            activeTab === 'logs' ? 'flex-1 min-h-0 flex flex-col' : ''
          }`}
        >
          {activeTab === 'overview' && (
            <OverviewView
              buildInfo={buildInfo}
              config={config}
              stats={stats}
              serviceStatus={serviceStatus}
              busyAction={busyAction}
              onStartAgent={handleStartAgent}
              onStopAgent={handleStopAgent}
              onRestartAgent={handleRestartAgent}
              onStartService={handleStartService}
              onStopService={handleStopService}
              onNavigate={setActiveTab}
              onNotify={notify}
            />
          )}

          {activeTab === 'apps' && (
            <AppsConsentView
              config={config}
              stats={stats}
              serviceStatus={serviceStatus}
              busyAction={busyAction}
              onToggleAppPolicy={handleToggleAppPolicy}
            />
          )}

          {activeTab === 'config' && (
            <ConfigView
              config={config}
              stats={stats}
              serviceStatus={serviceStatus}
              busyAction={busyAction}
              onSaveConfig={handleSaveConfig}
              onImportQuickJoin={handleImportQuickJoin}
              onDirtyChange={setConfigDirty}
              onNotify={notify}
            />
          )}

          {activeTab === 'service' && (
            <ServiceView
              config={config}
              serviceStatus={serviceStatus}
              serviceLogs={serviceLogs}
              loadingServiceLogs={loadingServiceLogs}
              busyAction={busyAction}
              onRefreshStatus={handleRefreshServiceStatus}
              onInstallService={handleInstallService}
              onUninstallService={handleUninstallService}
              onStartService={handleStartService}
              onStopService={handleStopService}
              onStartStandalone={handleStartStandalone}
              onStopStandalone={handleStopStandalone}
              onToggleUserAutoStart={handleToggleUserAutoStart}
              onRefreshServiceLogs={refreshServiceLogs}
              onNavigate={setActiveTab}
              onNotify={notify}
            />
          )}

          {activeTab === 'logs' && (
            <LogsView
              buildInfo={buildInfo}
              config={config}
              stats={stats}
              serviceStatus={serviceStatus}
              logs={logs}
              serviceLogs={serviceLogs}
              loadingServiceLogs={loadingServiceLogs}
              onRefreshServiceLogs={refreshServiceLogs}
              onNotify={notify}
            />
          )}
        </div>
      </main>

      {/* Desktop Expert Status Footer */}
      <footer className="hidden md:flex h-[28px] shrink-0 bg-sidebar border-t border-line px-4 items-center justify-between text-[11px] font-mono text-ink-muted">
        <span>{t('footer.mode', { version: displayVersion })}</span>
        <span className="tabular-nums">
          {serviceStatus.running
            ? t('footer.osService', { name: serviceStatus.serviceName })
            : serviceStatus.standaloneRunning
              ? t('footer.standalone', { pid: serviceStatus.standalonePid })
              : stats.connected
                ? `↓ ${formatBps(stats.rxBps)} · ↑ ${formatBps(stats.txBps)} · RTT ${stats.rttMs} ms`
                : t('footer.ready')}
        </span>
      </footer>

      {/* Mobile Bottom Navigation Bar in Expert Mode */}
      <nav className="md:hidden shrink-0 bg-sidebar/95 glass-surface border-t border-line px-2 pt-1.5 pb-safe">
        <div className="grid grid-cols-5 gap-1 pb-1">
          {tabs.map((tab) => {
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setActiveTab(tab.id)}
                className={`py-1.5 rounded-xl flex flex-col items-center justify-center gap-0.5 text-[10.5px] font-medium transition-colors ${
                  active ? 'bg-sky-500/15 text-sky-500 dark:text-sky-400' : 'text-ink-muted'
                }`}
              >
                {tab.icon}
                <span className="truncate max-w-full">{tab.shortLabel}</span>
              </button>
            );
          })}
        </div>
      </nav>

      <ToastContainer toasts={toasts} onDismiss={dismissToast} />
    </div>
  );
};

export const App: React.FC = () => (
  <LangProvider>
    <NodeShell />
  </LangProvider>
);

export default App;
