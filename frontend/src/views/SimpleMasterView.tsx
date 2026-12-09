import React, { useMemo, useState } from 'react';
import {
  ArrowRight,
  Check,
  Cloud,
  Copy,
  ExternalLink,
  Globe,
  KeyRound,
  Laptop,
  Link2,
  Monitor,
  Plug,
  Plus,
  QrCode,
  RefreshCw,
  Search,
  Server,
  ShieldCheck,
  Smartphone,
  Sliders,
  Sparkles,
  Terminal,
  Wifi,
  WifiOff,
  X,
} from 'lucide-react';
import { api, isWailsRuntime } from '../api/bridge';
import { RelayConnectModal } from '../components/RelayConnectModal';
import {
  localizeAppMeta,
  MANAGED_CLOUD_URL,
  openExternalUrl,
  SELF_HOST_SKILL_URL,
  useLang,
} from '../i18n';
import { checkNodeAppAllowed, useRelay } from '../store/RelayContext';
import type { CatalogAppService, NodeInfo } from '../types/relaymesh';
import { copyToClipboard } from '../utils/format';
import { buildQrSvgData } from '../utils/qrcode';

type SimpleTab = 'devices' | 'apps';

function renderOSIcon(osRaw?: string) {
  const os = (osRaw || '').toLowerCase();
  if (os === 'ios' || os === 'android') return <Smartphone className="w-4 h-4" />;
  if (os === 'darwin' || os === 'macos') return <Laptop className="w-4 h-4" />;
  if (os === 'linux') return <Server className="w-4 h-4" />;
  return <Monitor className="w-4 h-4" />;
}

function osDisplayName(osRaw?: string): string {
  const os = (osRaw || '').toLowerCase();
  if (os === 'windows') return 'Windows';
  if (os === 'darwin' || os === 'macos') return 'macOS';
  if (os === 'ios') return 'iPhone / iPad';
  if (os === 'android') return 'Android';
  if (os === 'linux') return 'Linux';
  return os || 'Device';
}

function formatDeviceCode(raw?: string): string {
  const digits = (raw || '').replace(/[^0-9A-Za-z]/g, '').toUpperCase();
  if (digits.length === 9) {
    return `${digits.slice(0, 3)} ${digits.slice(3, 6)} ${digits.slice(6, 9)}`;
  }
  return digits;
}

function nodeAllowed(node: NodeInfo, appId: string): boolean {
  if (node.appPolicies && Object.prototype.hasOwnProperty.call(node.appPolicies, appId)) {
    return Boolean(node.appPolicies[appId]);
  }
  return Array.isArray(node.allowedApps) && node.allowedApps.includes(appId);
}

export const SimpleMasterView: React.FC = () => {
  const {
    nodes,
    stats,
    relayConfig,
    catalogState,
    launchDefaultBrowser,
    openRemoteDesktop,
    openRemoteShell,
    openAppTunnel,
    refreshCatalog,
    setUIMode,
    toast,
  } = useRelay();
  const { lang, t } = useLang();

  const [tab, setTab] = useState<SimpleTab>('devices');
  const [search, setSearch] = useState('');
  const [connectOpen, setConnectOpen] = useState(false);
  const [inviteOpen, setInviteOpen] = useState(false);
  const [copiedId, setCopiedId] = useState<string>('');
  const [togglingAppId, setTogglingAppId] = useState<string>('');
  const [syncingCatalog, setSyncingCatalog] = useState(false);

  const wailsDesktop = isWailsRuntime();

  const sortedNodes = useMemo(() => {
    const q = search.trim().toLowerCase();
    return [...nodes]
      .filter((n) => {
        if (!q) return true;
        return (
          (n.alias || '').toLowerCase().includes(q) ||
          n.name.toLowerCase().includes(q) ||
          (n.deviceCode || '').toLowerCase().includes(q.replace(/\s+/g, '')) ||
          (n.exitIp || '').toLowerCase().includes(q) ||
          (n.os || '').toLowerCase().includes(q)
        );
      })
      .sort((a, b) => {
        const aOn = a.status === 'online' ? 0 : 1;
        const bOn = b.status === 'online' ? 0 : 1;
        if (aOn !== bOn) return aOn - bOn;
        return (a.alias || a.name).localeCompare(b.alias || b.name);
      });
  }, [nodes, search]);

  const customPluginApps = useMemo(
    () => catalogState.apps.filter((a) => a.enabled && a.source === 'plugin'),
    [catalogState.apps],
  );

  const joinUri = useMemo(() => {
    const relay = stats.relayAddr || relayConfig.tunnelAddr || '';
    if (!relay) return '';
    const params = new URLSearchParams();
    params.set('relay', relay);
    if (relayConfig.token) params.set('token', relayConfig.token);
    const pin = stats.certFingerprint || relayConfig.pinnedSha256 || '';
    if (pin) params.set('pin', pin);
    return `relaymesh://connect?${params.toString()}`;
  }, [stats.relayAddr, stats.certFingerprint, relayConfig]);

  const qrSvgData = useMemo(() => {
    if (!inviteOpen || !joinUri) return null;
    try {
      return buildQrSvgData(joinUri, { ecc: 'M', quietZone: 4 });
    } catch {
      return null;
    }
  }, [inviteOpen, joinUri]);

  const handleCopy = async (id: string, text: string, label: string) => {
    if (await copyToClipboard(text)) {
      setCopiedId(id);
      toast('success', t('common.copied', { label }));
      window.setTimeout(() => setCopiedId(''), 1600);
    }
  };

  const handleCopyProxy = async (node: NodeInfo) => {
    try {
      const port = node.localPort > 0 ? node.localPort : await api.allocateNodePort(node.id, 0);
      await handleCopy(`proxy-${node.id}`, `socks5h://127.0.0.1:${port}`, t('master.toast.proxyLabel'));
    } catch (err) {
      toast('error', t('master.toast.proxyAllocFail'), err instanceof Error ? err.message : String(err));
    }
  };

  const handleToggleCatalogApp = async (app: CatalogAppService) => {
    setTogglingAppId(app.id);
    const meta = localizeAppMeta(app, lang);
    try {
      await api.setCatalogAppEnabled(app.id, !app.enabled);
      await refreshCatalog();
      toast(
        'success',
        !app.enabled
          ? t('master.toast.appEnabled', { name: meta.name })
          : t('master.toast.appDisabled', { name: meta.name }),
      );
    } catch (err) {
      toast('error', t('master.toast.appToggleFail'), err instanceof Error ? err.message : String(err));
    } finally {
      setTogglingAppId('');
    }
  };

  const handleSyncCatalog = async () => {
    setSyncingCatalog(true);
    try {
      await api.syncCatalogToRelay();
      await refreshCatalog();
      toast('success', t('master.toast.catalogSynced'));
    } catch (err) {
      toast('error', t('master.toast.syncFail'), err instanceof Error ? err.message : String(err));
    } finally {
      setSyncingCatalog(false);
    }
  };

  const isConnected = stats.relayConnected || stats.connectionState === 'connected';

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden bg-canvas">
      {/* Main Scrollable Content */}
      <div className="flex-1 overflow-y-auto px-4 sm:px-6 lg:px-8 py-4 sm:py-6">
        <div className="max-w-5xl mx-auto space-y-5 pb-20 sm:pb-8">
          {/* Compact Hero Status & Primary Action Card */}
          <div className="rounded-2xl bg-surface border border-line p-4 sm:p-5 shadow-panel flex flex-col sm:flex-row sm:items-center justify-between gap-4">
            <div className="flex items-center gap-3.5 min-w-0">
              <div
                className={`w-11 h-11 rounded-2xl flex items-center justify-center shrink-0 border ${
                  isConnected
                    ? 'bg-emerald-500/12 border-emerald-500/25 text-emerald-500 dark:text-emerald-400'
                    : 'bg-elevated border-line text-ink-muted'
                }`}
              >
                {isConnected ? <Wifi className="w-5 h-5" /> : <WifiOff className="w-5 h-5" />}
              </div>
              <div className="min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="text-[15px] font-semibold text-ink">
                    {isConnected ? t('master.hero.connected') : t('master.hero.disconnected')}
                  </span>
                  {isConnected && (
                    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/12 text-emerald-600 dark:text-emerald-400 text-[11px] font-medium whitespace-nowrap">
                      <ShieldCheck className="w-3 h-3 shrink-0" />
                      {t('master.hero.tlsBadge')}
                    </span>
                  )}
                </div>
                <p className="text-[12px] text-ink-secondary truncate mt-0.5">
                  {isConnected
                    ? t('master.hero.connectedSub', {
                        addr: stats.relayAddr || relayConfig.tunnelAddr,
                        count: stats.onlineNodes,
                      })
                    : t('master.hero.disconnectedSub')}
                </p>
              </div>
            </div>

            <div className="flex items-center gap-2 shrink-0 flex-wrap">
              <button
                type="button"
                disabled={!isConnected}
                onClick={() => openRemoteDesktop()}
                className="flex-1 sm:flex-none h-10 px-4 rounded-xl bg-indigo-500 hover:bg-indigo-400 text-white text-[13px] font-semibold inline-flex items-center justify-center gap-1.5 whitespace-nowrap shrink-0 transition-colors disabled:opacity-45"
                title={t('master.action.remoteByCodeTip')}
              >
                <KeyRound className="w-4 h-4 shrink-0" />
                {t('master.action.remoteByCode')}
              </button>
              <button
                type="button"
                onClick={() => setConnectOpen(true)}
                className="flex-1 sm:flex-none h-10 px-4 rounded-xl bg-elevated hover:bg-subtle border border-line text-[13px] font-medium text-ink inline-flex items-center justify-center gap-1.5 whitespace-nowrap shrink-0 transition-colors"
              >
                <Link2 className="w-4 h-4 text-sky-500 shrink-0" />
                {isConnected ? t('master.action.switchRelay') : t('master.action.connectRelay')}
              </button>
              <button
                type="button"
                onClick={() => setInviteOpen(true)}
                className="flex-1 sm:flex-none h-10 px-4 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 text-[13px] font-semibold inline-flex items-center justify-center gap-1.5 whitespace-nowrap shrink-0 transition-colors"
              >
                <Plus className="w-4 h-4 stroke-[2.5] shrink-0" />
                {t('master.action.addNode')}
              </button>
            </div>
          </div>

          {/* Simple Segmented Switcher (Devices / Apps) + Optional Search */}
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div className="inline-flex p-1 rounded-xl bg-surface border border-line self-start">
              <button
                type="button"
                onClick={() => setTab('devices')}
                className={`px-4 py-1.5 rounded-lg text-[13px] font-medium whitespace-nowrap transition-colors ${
                  tab === 'devices'
                    ? 'bg-sky-500/15 text-sky-600 dark:text-sky-400'
                    : 'text-ink-secondary hover:text-ink'
                }`}
              >
                {t('master.tab.devices', { online: stats.onlineNodes, total: nodes.length })}
              </button>
              <button
                type="button"
                onClick={() => setTab('apps')}
                className={`px-4 py-1.5 rounded-lg text-[13px] font-medium whitespace-nowrap transition-colors ${
                  tab === 'apps'
                    ? 'bg-sky-500/15 text-sky-600 dark:text-sky-400'
                    : 'text-ink-secondary hover:text-ink'
                }`}
              >
                {t('master.tab.apps', { count: catalogState.apps.filter((a) => a.enabled).length })}
              </button>
            </div>

            {tab === 'devices' && nodes.length > 3 && (
              <div className="relative w-full sm:w-64">
                <Search className="w-4 h-4 text-ink-muted absolute left-3 top-1/2 -translate-y-1/2" />
                <input
                  type="text"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder={t('master.searchPlaceholder')}
                  className="w-full h-9 pl-9 pr-3 rounded-xl bg-surface border border-line text-[13px] text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
                />
              </div>
            )}

            {tab === 'apps' && (
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => void handleSyncCatalog()}
                  disabled={syncingCatalog || !isConnected}
                  className="h-9 px-3.5 rounded-xl bg-surface hover:bg-elevated border border-line text-[12.5px] font-medium text-ink inline-flex items-center gap-1.5 whitespace-nowrap disabled:opacity-45"
                >
                  <RefreshCw className={`w-3.5 h-3.5 shrink-0 ${syncingCatalog ? 'animate-spin' : ''}`} />
                  {t('master.syncCatalog')}
                </button>
                <button
                  type="button"
                  onClick={() => setUIMode('expert')}
                  className="h-9 px-3.5 rounded-xl bg-elevated hover:bg-subtle border border-line text-[12.5px] font-medium text-ink-secondary hover:text-ink inline-flex items-center gap-1.5 whitespace-nowrap"
                >
                  <Sliders className="w-3.5 h-3.5 shrink-0" />
                  {t('master.managePlugins')}
                </button>
              </div>
            )}
          </div>

          {/* TAB 1: Devices Grid / Screen-1 Onboarding */}
          {tab === 'devices' && (
            <>
              {sortedNodes.length === 0 ? (
                !isConnected ? (
                  /* Screen-1 Zero-Confusion Onboarding Card (3 Clear Paths) */
                  <div className="rounded-3xl bg-surface border border-line p-5 sm:p-7 shadow-panel space-y-5">
                    <div className="space-y-1.5">
                      <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-sky-500/12 border border-sky-500/25 text-sky-600 dark:text-sky-400 text-[11px] font-semibold">
                        <Sparkles className="w-3.5 h-3.5 shrink-0" />
                        {t('onboard.badge')}
                      </span>
                      <h2 className="text-[19px] sm:text-[21px] font-bold tracking-tight text-ink">
                        {t('onboard.title')}
                      </h2>
                      <p className="text-[13px] text-ink-secondary max-w-2xl">
                        {t('onboard.subtitle')}
                      </p>
                    </div>

                    <div className="grid grid-cols-1 md:grid-cols-3 gap-3.5">
                      {/* Path 1: Connect via relaymesh:// Link or Credentials */}
                      <button
                        type="button"
                        onClick={() => setConnectOpen(true)}
                        className="group text-left rounded-2xl bg-canvas/80 hover:bg-elevated/90 border border-sky-500/35 hover:border-sky-500/65 p-4 sm:p-5 flex flex-col justify-between gap-4 transition-all"
                      >
                        <div className="space-y-2.5">
                          <div className="w-10 h-10 rounded-xl bg-sky-500/15 border border-sky-500/30 text-sky-500 flex items-center justify-center">
                            <Link2 className="w-5 h-5" />
                          </div>
                          <div className="text-[14.5px] font-semibold text-ink leading-snug">
                            {t('onboard.path1.title')}
                          </div>
                          <p className="text-[12.5px] text-ink-secondary leading-relaxed">
                            {t('onboard.path1.desc')}
                          </p>
                        </div>
                        <div className="inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-sky-600 dark:text-sky-400 group-hover:translate-x-0.5 transition-transform">
                          <span>{t('onboard.path1.cta')}</span>
                          <ArrowRight className="w-3.5 h-3.5 shrink-0" />
                        </div>
                      </button>

                      {/* Path 2: 10-Sec Zero-VPS Managed Cloud */}
                      <button
                        type="button"
                        onClick={() => openExternalUrl(MANAGED_CLOUD_URL)}
                        className="group text-left rounded-2xl bg-canvas/80 hover:bg-elevated/90 border border-indigo-500/30 hover:border-indigo-500/60 p-4 sm:p-5 flex flex-col justify-between gap-4 transition-all"
                      >
                        <div className="space-y-2.5">
                          <div className="w-10 h-10 rounded-xl bg-indigo-500/15 border border-indigo-500/30 text-indigo-500 dark:text-indigo-400 flex items-center justify-center">
                            <Cloud className="w-5 h-5" />
                          </div>
                          <div className="text-[14.5px] font-semibold text-ink leading-snug">
                            {t('onboard.path2.title')}
                          </div>
                          <p className="text-[12.5px] text-ink-secondary leading-relaxed">
                            {t('onboard.path2.desc')}
                          </p>
                        </div>
                        <div className="inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-indigo-600 dark:text-indigo-400">
                          <span>{t('onboard.path2.cta')}</span>
                          <ExternalLink className="w-3.5 h-3.5 shrink-0" />
                        </div>
                      </button>

                      {/* Path 3: 60-Sec Self-Host or AI Auto-Deploy Skill */}
                      <button
                        type="button"
                        onClick={() => openExternalUrl(SELF_HOST_SKILL_URL)}
                        className="group text-left rounded-2xl bg-canvas/80 hover:bg-elevated/90 border border-emerald-500/30 hover:border-emerald-500/60 p-4 sm:p-5 flex flex-col justify-between gap-4 transition-all"
                      >
                        <div className="space-y-2.5">
                          <div className="w-10 h-10 rounded-xl bg-emerald-500/15 border border-emerald-500/30 text-emerald-500 dark:text-emerald-400 flex items-center justify-center">
                            <Terminal className="w-5 h-5" />
                          </div>
                          <div className="text-[14.5px] font-semibold text-ink leading-snug">
                            {t('onboard.path3.title')}
                          </div>
                          <p className="text-[12.5px] text-ink-secondary leading-relaxed">
                            {t('onboard.path3.desc')}
                          </p>
                        </div>
                        <div className="inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-emerald-600 dark:text-emerald-400">
                          <span>{t('onboard.path3.cta')}</span>
                          <ExternalLink className="w-3.5 h-3.5 shrink-0" />
                        </div>
                      </button>
                    </div>
                  </div>
                ) : (
                  <div className="rounded-2xl bg-surface border border-line p-10 text-center space-y-3">
                    <div className="w-12 h-12 rounded-2xl bg-elevated border border-line mx-auto flex items-center justify-center text-ink-muted">
                      <QrCode className="w-6 h-6 text-sky-500" />
                    </div>
                    <div className="text-[15px] font-semibold text-ink">
                      {t('master.empty.connectedTitle')}
                    </div>
                    <p className="text-[13px] text-ink-secondary max-w-md mx-auto">
                      {t('master.empty.connectedDesc')}
                    </p>
                    <div className="pt-2">
                      <button
                        type="button"
                        onClick={() => setInviteOpen(true)}
                        className="h-10 px-5 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 text-[13px] font-semibold inline-flex items-center gap-1.5 whitespace-nowrap"
                      >
                        <Plus className="w-4 h-4 shrink-0" />
                        {t('master.empty.getInvite')}
                      </button>
                    </div>
                  </div>
                )
              ) : (
                <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3.5">
                  {sortedNodes.map((node) => {
                    const online = node.status !== 'offline';
                    const canDesktop = online && nodeAllowed(node, 'builtin-remote-desktop');
                    const canShell = online && nodeAllowed(node, 'builtin-remote-shell');
                    const allowedPlugins = customPluginApps.filter((a) => checkNodeAppAllowed(node, a));

                    return (
                      <div
                        key={node.id}
                        className={`rounded-2xl bg-surface border p-4 flex flex-col justify-between gap-4 transition-all ${
                          online ? 'border-line hover:border-sky-500/40 shadow-panel' : 'border-line/70 opacity-65'
                        }`}
                      >
                        {/* Device Identity */}
                        <div className="flex items-start justify-between gap-3">
                          <div className="flex items-center gap-3 min-w-0">
                            <div
                              className={`w-10 h-10 rounded-xl flex items-center justify-center shrink-0 border ${
                                online
                                  ? 'bg-sky-500/12 border-sky-500/25 text-sky-500 dark:text-sky-400'
                                  : 'bg-elevated border-line text-ink-muted'
                              }`}
                            >
                              {renderOSIcon(node.os)}
                            </div>
                            <div className="min-w-0">
                              <div className="flex items-center gap-2">
                                <span
                                  className={`w-2 h-2 rounded-full shrink-0 ${
                                    online ? 'bg-emerald-400 glow-online' : 'bg-rose-500'
                                  }`}
                                />
                                <span className="text-[14.5px] font-semibold text-ink truncate">
                                  {node.alias || node.name}
                                </span>
                              </div>
                              <div className="text-[12px] text-ink-secondary mt-0.5 truncate">
                                {osDisplayName(node.os)}
                                {node.deviceCode
                                  ? ` · ${t('master.node.codePrefix')} ${formatDeviceCode(node.deviceCode)}`
                                  : ''}
                                {!node.deviceCode && node.exitIp ? ` · ${node.exitIp}` : ''}
                              </div>
                            </div>
                          </div>

                          <span
                            className={`px-2 py-0.5 rounded-full text-[11px] font-mono shrink-0 border whitespace-nowrap ${
                              online
                                ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20'
                                : 'bg-elevated text-ink-muted border-line'
                            }`}
                          >
                            {online
                              ? node.rttMs > 0
                                ? `${node.rttMs}ms`
                                : t('master.node.online')
                              : t('master.node.offline')}
                          </span>
                        </div>

                        {/* Direct Control Buttons (44px+ Mobile Friendly Touch Targets) */}
                        <div className="space-y-2">
                          <div className="grid grid-cols-2 gap-2">
                            <button
                              type="button"
                              disabled={!canDesktop}
                              onClick={() => openRemoteDesktop(node.id)}
                              className={`h-11 px-3 rounded-xl text-[12.5px] font-semibold inline-flex items-center justify-center gap-1.5 whitespace-nowrap transition-colors ${
                                canDesktop
                                  ? 'bg-indigo-500 hover:bg-indigo-400 text-white shadow-sm'
                                  : 'bg-elevated text-ink-muted border border-line cursor-not-allowed opacity-60'
                              }`}
                              title={
                                canDesktop
                                  ? t('master.node.remoteDesktopTip')
                                  : t('master.node.remoteDesktopDeniedTip')
                              }
                            >
                              <Monitor className="w-4 h-4 shrink-0" />
                              <span className="truncate">{t('master.node.remoteDesktop')}</span>
                            </button>

                            <button
                              type="button"
                              disabled={!canShell}
                              onClick={() => openRemoteShell(node.id)}
                              className={`h-11 px-3 rounded-xl text-[12.5px] font-semibold inline-flex items-center justify-center gap-1.5 whitespace-nowrap transition-colors ${
                                canShell
                                  ? 'bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-600 dark:text-emerald-300 border border-emerald-500/30'
                                  : 'bg-elevated text-ink-muted border border-line cursor-not-allowed opacity-60'
                              }`}
                              title={
                                canShell
                                  ? t('master.node.remoteShellTip')
                                  : t('master.node.remoteShellDeniedTip')
                              }
                            >
                              <Terminal className="w-4 h-4 shrink-0" />
                              <span className="truncate">{t('master.node.remoteShell')}</span>
                            </button>
                          </div>

                          <div className="flex items-center gap-2">
                            {wailsDesktop ? (
                              <button
                                type="button"
                                disabled={!online}
                                onClick={() => void launchDefaultBrowser(node.id)}
                                className="flex-1 h-9 px-3 rounded-xl bg-elevated hover:bg-subtle border border-line text-[12px] font-medium text-ink-secondary hover:text-ink inline-flex items-center justify-center gap-1.5 whitespace-nowrap disabled:opacity-45"
                              >
                                <Globe className="w-3.5 h-3.5 text-sky-500 shrink-0" />
                                {t('master.node.browser')}
                              </button>
                            ) : (
                              <button
                                type="button"
                                disabled={!online}
                                onClick={() => void handleCopyProxy(node)}
                                className="flex-1 h-9 px-3 rounded-xl bg-elevated hover:bg-subtle border border-line text-[12px] font-medium text-ink-secondary hover:text-ink inline-flex items-center justify-center gap-1.5 whitespace-nowrap disabled:opacity-45"
                              >
                                {copiedId === `proxy-${node.id}` ? (
                                  <Check className="w-3.5 h-3.5 text-emerald-500 shrink-0" />
                                ) : (
                                  <Copy className="w-3.5 h-3.5 text-sky-500 shrink-0" />
                                )}
                                {t('master.node.copyProxy')}
                              </button>
                            )}

                            {allowedPlugins.slice(0, 1).map((p) => (
                              <button
                                key={p.id}
                                type="button"
                                onClick={() => void openAppTunnel(node.id, p.id, 0, true)}
                                className="h-9 px-3 rounded-xl bg-violet-500/12 hover:bg-violet-500/20 border border-violet-500/25 text-[12px] font-medium text-violet-600 dark:text-violet-300 inline-flex items-center gap-1 truncate max-w-[140px]"
                              >
                                <Plug className="w-3.5 h-3.5 shrink-0" />
                                <span className="truncate">{p.name}</span>
                              </button>
                            ))}
                          </div>

                          {online && !canDesktop && !canShell && (
                            <div className="text-[11px] text-ink-muted text-center">
                              {t('master.node.consentHint')}
                            </div>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </>
          )}

          {/* TAB 2: Simple App Service Switch List */}
          {tab === 'apps' && (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {catalogState.apps.map((app) => {
                const meta = localizeAppMeta(app, lang);
                return (
                  <div
                    key={app.id}
                    className="rounded-2xl bg-surface border border-line p-4 flex items-center justify-between gap-3"
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className="text-[14px] font-semibold text-ink">{meta.name}</span>
                        <span
                          className={`px-1.5 py-0.5 rounded text-[10px] font-medium whitespace-nowrap ${
                            app.source === 'builtin'
                              ? 'bg-sky-500/12 text-sky-600 dark:text-sky-400'
                              : 'bg-violet-500/12 text-violet-600 dark:text-violet-300'
                          }`}
                        >
                          {app.source === 'builtin'
                            ? t('master.apps.builtin')
                            : t('master.apps.plugin')}
                        </span>
                      </div>
                      <p className="text-[12px] text-ink-secondary mt-1 line-clamp-2">
                        {meta.description}
                      </p>
                    </div>

                    <button
                      type="button"
                      disabled={togglingAppId === app.id}
                      onClick={() => void handleToggleCatalogApp(app)}
                      aria-label={t('master.apps.toggleAria', { name: meta.name })}
                      className={`w-12 h-7 rounded-full p-0.5 transition-colors shrink-0 ${
                        app.enabled ? 'bg-emerald-500' : 'bg-subtle'
                      }`}
                    >
                      <span
                        className={`block w-6 h-6 rounded-full bg-white shadow transition-transform ${
                          app.enabled ? 'translate-x-5' : 'translate-x-0'
                        }`}
                      />
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Mobile Bottom Tab Bar (Simple Mode) */}
      <nav className="sm:hidden shrink-0 bg-sidebar/95 glass-surface border-t border-line px-4 pt-2 pb-safe">
        <div className="grid grid-cols-2 gap-2 pb-1.5">
          <button
            type="button"
            onClick={() => setTab('devices')}
            className={`h-11 rounded-xl flex items-center justify-center gap-2 text-[13px] font-semibold whitespace-nowrap transition-colors ${
              tab === 'devices'
                ? 'bg-sky-500/15 text-sky-500 dark:text-sky-400'
                : 'text-ink-secondary'
            }`}
          >
            <Monitor className="w-4 h-4 shrink-0" />
            {t('master.tab.devicesMobile')}
          </button>
          <button
            type="button"
            onClick={() => setTab('apps')}
            className={`h-11 rounded-xl flex items-center justify-center gap-2 text-[13px] font-semibold whitespace-nowrap transition-colors ${
              tab === 'apps'
                ? 'bg-sky-500/15 text-sky-500 dark:text-sky-400'
                : 'text-ink-secondary'
            }`}
          >
            <Plug className="w-4 h-4 shrink-0" />
            {t('master.tab.appsMobile')}
          </button>
        </div>
      </nav>

      {/* Clean Quick Connect Modal */}
      <RelayConnectModal open={connectOpen} onClose={() => setConnectOpen(false)} />

      {/* Ultra-Simple Quick Join QR Code & Link Modal for Desktop + iPhone + Android Node */}
      {inviteOpen && (
        <div className="fixed inset-0 z-[75] flex items-center justify-center p-4">
          <div onClick={() => setInviteOpen(false)} className="absolute inset-0 bg-black/60 glass-surface" />
          <div className="relative w-full max-w-md rounded-2xl bg-surface border border-line-strong shadow-drawer overflow-hidden animate-modal-in">
            <div className="px-5 py-4 border-b border-line flex items-center justify-between">
              <div className="flex items-center gap-2 text-[15px] font-semibold text-ink">
                <QrCode className="w-4 h-4 text-sky-500 shrink-0" />
                <span>{t('invite.title')}</span>
              </div>
              <button
                type="button"
                onClick={() => setInviteOpen(false)}
                className="p-1.5 rounded-lg hover:bg-elevated text-ink-muted hover:text-ink"
                aria-label={t('common.close')}
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="p-5 space-y-4 max-h-[82vh] overflow-y-auto">
              {joinUri ? (
                <>
                  <p className="text-[12.5px] text-ink-secondary leading-relaxed">
                    {t('invite.desc')}
                  </p>

                  {qrSvgData && (
                    <div className="flex flex-col items-center gap-2 py-1">
                      <div className="p-3 rounded-2xl bg-white border border-line shadow-sm">
                        <svg
                          viewBox={`0 0 ${qrSvgData.viewBoxSize} ${qrSvgData.viewBoxSize}`}
                          className="w-48 h-48 block"
                          shapeRendering="crispEdges"
                          role="img"
                          aria-label={t('invite.qrCaption')}
                        >
                          <rect
                            width={qrSvgData.viewBoxSize}
                            height={qrSvgData.viewBoxSize}
                            fill="#ffffff"
                          />
                          <path d={qrSvgData.pathD} fill="#0f172a" />
                        </svg>
                      </div>
                      <span className="text-[11px] text-ink-muted">{t('invite.qrCaption')}</span>
                    </div>
                  )}

                  <div className="p-3 rounded-xl bg-canvas border border-line font-mono text-[11px] text-ink break-all max-h-24 overflow-y-auto select-all">
                    {joinUri}
                  </div>
                  <button
                    type="button"
                    onClick={() => void handleCopy('join-uri', joinUri, t('invite.copyLabel'))}
                    className="w-full h-11 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 text-[13.5px] font-semibold inline-flex items-center justify-center gap-2 whitespace-nowrap"
                  >
                    {copiedId === 'join-uri' ? (
                      <Check className="w-4 h-4 shrink-0" />
                    ) : (
                      <Copy className="w-4 h-4 shrink-0" />
                    )}
                    {copiedId === 'join-uri' ? t('invite.copiedBtn') : t('invite.copyBtn')}
                  </button>
                </>
              ) : (
                <div className="text-center py-4 space-y-3">
                  <p className="text-[13px] text-ink-secondary">{t('invite.notConnected')}</p>
                  <button
                    type="button"
                    onClick={() => {
                      setInviteOpen(false);
                      setConnectOpen(true);
                    }}
                    className="h-10 px-4 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 text-[13px] font-semibold whitespace-nowrap"
                  >
                    {t('invite.goConnect')}
                  </button>
                </div>
              )}
              <div className="pt-2 border-t border-line flex items-center justify-between gap-2 text-[12px] text-ink-muted">
                <span>{t('invite.cliHint')}</span>
                <button
                  type="button"
                  onClick={() => {
                    setInviteOpen(false);
                    setUIMode('expert');
                  }}
                  className="text-sky-500 hover:underline font-medium whitespace-nowrap"
                >
                  {t('invite.openExpert')}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
