import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowDown,
  Cast,
  Check,
  ChevronDown,
  ChevronUp,
  Clock,
  Cloud,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  Fingerprint,
  Globe,
  KeyRound,
  Link2,
  Loader2,
  Monitor,
  Plug,
  Power,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  ShieldOff,
  Sparkles,
  Terminal,
  Wifi,
  WifiOff,
} from 'lucide-react';
import { agentBridge, isMobileRuntime } from '../api/bridge';
import {
  localizeAppName,
  MANAGED_CLOUD_URL,
  openExternalUrl,
  SELF_HOST_SKILL_URL,
  type TranslateKey,
  useLang,
} from '../i18n';
import type { AgentConfig, AgentStats, AppService, ServiceStatus, ToastKind } from '../types/agent';
import { copyToClipboard } from '../utils/format';
import { resolveAppAllowed } from './AppsConsentView';

interface SimpleNodeViewProps {
  config: AgentConfig;
  stats: AgentStats;
  serviceStatus: ServiceStatus;
  busyAction: string | null;
  onStartAgent: () => Promise<void>;
  onStopAgent: () => Promise<void>;
  onSaveConfig: (nextCfg: AgentConfig, reconnect: boolean) => Promise<boolean>;
  onImportQuickJoin: (raw: string) => Promise<AgentConfig | null>;
  onToggleAppPolicy: (appID: string, allowed: boolean) => Promise<void>;
  onRegenerateDeviceCode: () => Promise<void>;
  onRotatePasscode: () => Promise<void>;
  onSetPasscodePolicy: (policy: string) => Promise<void>;
  onDisconnectAllRemote: () => Promise<void>;
  onNotify: (kind: ToastKind, title: string, detail?: string) => void;
}

const PASSCODE_POLICY_KEYS: ReadonlyArray<{ value: string; labelKey: TranslateKey }> = [
  { value: 'after_session', labelKey: 'node.policy.after_session' },
  { value: '15m', labelKey: 'node.policy.15m' },
  { value: '1h', labelKey: 'node.policy.1h' },
  { value: '6h', labelKey: 'node.policy.6h' },
  { value: '24h', labelKey: 'node.policy.24h' },
];

function formatDeviceCode(raw?: string): string {
  const digits = (raw || '').replace(/[^0-9A-Za-z]/g, '').toUpperCase();
  if (digits.length === 9) {
    return `${digits.slice(0, 3)} ${digits.slice(3, 6)} ${digits.slice(6, 9)}`;
  }
  return digits || '--- --- ---';
}

function appIcon(app: AppService) {
  if (app.id === 'builtin-remote-desktop') return <Monitor className="w-4 h-4" />;
  if (app.id === 'builtin-remote-shell') return <Terminal className="w-4 h-4" />;
  if (app.id === 'exit-proxy' || app.id === 'builtin-browser') return <Globe className="w-4 h-4" />;
  return <Plug className="w-4 h-4" />;
}

function parseRelayUri(raw: string): { relay?: string; token?: string; pin?: string } | null {
  const trimmed = raw.trim();
  if (!trimmed.toLowerCase().startsWith('relaymesh://')) return null;
  try {
    const u = new URL(trimmed);
    const relay = u.searchParams.get('relay') || u.searchParams.get('addr') || undefined;
    const token = u.searchParams.get('token') || undefined;
    const pin =
      u.searchParams.get('pin') ||
      u.searchParams.get('pinSha256') ||
      u.searchParams.get('sha256') ||
      undefined;
    if (!relay && !token && !pin) return null;
    return { relay, token, pin };
  } catch {
    return null;
  }
}

export const SimpleNodeView: React.FC<SimpleNodeViewProps> = ({
  config,
  stats,
  serviceStatus,
  busyAction,
  onStartAgent,
  onStopAgent,
  onSaveConfig,
  onImportQuickJoin,
  onToggleAppPolicy,
  onRegenerateDeviceCode,
  onRotatePasscode,
  onSetPasscodePolicy,
  onDisconnectAllRemote,
  onNotify,
}) => {
  const { lang, t } = useLang();

  const hasRelay = Boolean(config.relayAddr.trim());
  const isRunning = Boolean(
    serviceStatus.running ||
      serviceStatus.standaloneRunning ||
      stats.connected ||
      stats.state === 'connected' ||
      stats.state === 'connecting' ||
      stats.state === 'reconnecting',
  );
  const isConnected = Boolean(stats.connected || stats.state === 'connected');
  const mobileMode = isMobileRuntime();

  const userToggledEditRef = useRef(false);
  const setupCardRef = useRef<HTMLDivElement | null>(null);
  const quickLinkInputRef = useRef<HTMLInputElement | null>(null);

  const [editOpen, setEditOpen] = useState<boolean>(!hasRelay);
  const [quickLink, setQuickLink] = useState('');
  const [relayAddr, setRelayAddr] = useState(config.relayAddr || '');
  const [authToken, setAuthToken] = useState(config.authToken || '');
  const [pinnedSha256, setPinnedSha256] = useState(config.pinnedSha256 || '');
  const [showToken, setShowToken] = useState(false);
  const [showPasscode, setShowPasscode] = useState(true);
  const [copiedKey, setCopiedKey] = useState('');
  const [confirmResetCode, setConfirmResetCode] = useState(false);
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    if (!userToggledEditRef.current) {
      setEditOpen(!hasRelay);
    }
    if (config.relayAddr && !relayAddr) {
      setRelayAddr(config.relayAddr);
    }
    if (config.authToken && !authToken) {
      setAuthToken(config.authToken);
    }
    if (config.pinnedSha256 && !pinnedSha256) {
      setPinnedSha256(config.pinnedSha256);
    }
  }, [hasRelay, config.relayAddr, config.authToken, config.pinnedSha256, relayAddr, authToken, pinnedSha256]);

  const visibleApps = useMemo(
    () => (stats.appCatalog ?? []).filter((a) => a.enabled),
    [stats.appCatalog],
  );

  const isBusy = busyAction !== null;
  const deviceCode = stats.deviceCode || config.deviceCode || '';
  const livePasscode = stats.remotePasscode || '';
  const activePolicy = stats.remotePasscodePolicy || config.remotePasscodePolicy || '1h';
  const activeRemoteCount = Number(stats.activeRemoteSessions ?? 0);

  const formatCountdown = (expiresAtMs?: number): string => {
    if (!expiresAtMs || expiresAtMs <= 0) return t('node.pass.autoPending');
    const remSec = Math.max(0, Math.floor((expiresAtMs - nowMs) / 1000));
    if (remSec <= 0) return t('node.pass.rotatingSoon');
    const hrs = Math.floor(remSec / 3600);
    const mins = Math.floor((remSec % 3600) / 60);
    const secs = remSec % 60;
    if (hrs > 0) {
      return t('node.pass.countdownHours', { h: hrs, m: String(mins).padStart(2, '0') });
    }
    return t('node.pass.countdownMins', {
      m: String(mins).padStart(2, '0'),
      s: String(secs).padStart(2, '0'),
    });
  };

  const handleCopy = async (key: string, text: string, label: string) => {
    if (!text) return;
    if (await copyToClipboard(text)) {
      setCopiedKey(key);
      onNotify('success', t('common.copied', { label }));
      window.setTimeout(() => setCopiedKey(''), 1600);
    }
  };

  const handleFocusSetupCard = () => {
    userToggledEditRef.current = true;
    setEditOpen(true);
    window.setTimeout(() => {
      setupCardRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' });
      quickLinkInputRef.current?.focus();
    }, 60);
  };

  const handleTogglePower = async () => {
    if (isRunning) {
      await onStopAgent();
    } else {
      if (!config.relayAddr.trim()) {
        setEditOpen(true);
        onNotify('warning', t('node.setup.toastNeedConfig'));
        return;
      }
      await onStartAgent();
    }
  };

  // Auto-populate manual fields immediately whenever a relaymesh:// link is pasted
  const handleQuickLinkChange = (val: string) => {
    setQuickLink(val);
    const parsed = parseRelayUri(val);
    if (parsed) {
      if (parsed.relay) setRelayAddr(parsed.relay);
      if (parsed.token) setAuthToken(parsed.token);
      if (parsed.pin) setPinnedSha256(parsed.pin);
    }
  };

  const handleRelayAddrChange = (val: string) => {
    const parsed = parseRelayUri(val);
    if (parsed) {
      if (parsed.relay) setRelayAddr(parsed.relay);
      if (parsed.token) setAuthToken(parsed.token);
      if (parsed.pin) setPinnedSha256(parsed.pin);
      onNotify('success', t('node.setup.toastParsedLink'));
      return;
    }
    setRelayAddr(val);
  };

  const handleQuickImportAndConnect = async (e: React.FormEvent) => {
    e.preventDefault();
    const raw = quickLink.trim();
    if (!raw) return;
    const imported = await onImportQuickJoin(raw);
    if (imported) {
      setQuickLink('');
      setRelayAddr(imported.relayAddr || '');
      setAuthToken(imported.authToken || '');
      setPinnedSha256(imported.pinnedSha256 || '');
      setEditOpen(false);
      await onStartAgent();
    }
  };

  const handleSimpleManualSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!relayAddr.trim()) {
      onNotify('warning', t('node.setup.toastNeedAddr'));
      return;
    }
    if (!authToken.trim()) {
      onNotify('warning', t('node.setup.toastNeedToken'));
      return;
    }
    const ok = await onSaveConfig(
      {
        ...config,
        relayAddr: relayAddr.trim(),
        authToken: authToken.trim(),
        pinnedSha256: pinnedSha256.trim().toLowerCase(),
      },
      true,
    );
    if (ok) {
      setEditOpen(false);
    }
  };

  const handleToggleScreenShare = async () => {
    try {
      const next = !Boolean(serviceStatus.screenCaptureActive);
      await agentBridge.toggleMobileScreenCapture(next);
      onNotify('info', next ? t('node.perm.mobileShareReqToast') : t('node.perm.mobileShareStopToast'));
    } catch (err) {
      onNotify(
        'error',
        t('node.perm.mobileShareFailToast'),
        err instanceof Error ? err.message : String(err),
      );
    }
  };

  return (
    <div className="flex-1 overflow-y-auto px-4 sm:px-6 py-4 sm:py-6">
      <div className="max-w-xl mx-auto space-y-4 pb-8">
        {/* Live Remote-Control Active Alert Banner + Emergency Safe Kill Switch */}
        {activeRemoteCount > 0 && (
          <div className="rounded-2xl bg-rose-500/15 border border-rose-500/40 px-4 py-3 flex items-center justify-between gap-3 shadow-panel">
            <div className="flex items-center gap-2.5 min-w-0">
              <ShieldAlert className="w-5 h-5 text-rose-400 animate-pulse shrink-0" />
              <div className="min-w-0">
                <div className="text-[13px] font-bold text-rose-300">
                  {t(activeRemoteCount === 1 ? 'node.kill.active' : 'node.kill.activePlural', {
                    count: activeRemoteCount,
                  })}
                </div>
                <div className="text-[11px] text-rose-200/80">{t('node.kill.sub')}</div>
              </div>
            </div>
            <button
              type="button"
              disabled={isBusy}
              onClick={() => void onDisconnectAllRemote()}
              className="h-9 px-3.5 rounded-xl bg-rose-500 hover:bg-rose-400 text-white text-[12px] font-semibold inline-flex items-center gap-1.5 whitespace-nowrap shrink-0 disabled:opacity-50"
            >
              <ShieldOff className="w-3.5 h-3.5 shrink-0" />
              {t('node.kill.btn')}
            </button>
          </div>
        )}

        {/* Screen-1 Zero-Confusion Onboarding Card (shown when unconfigured & disconnected) */}
        {!hasRelay && !isRunning && (
          <div className="rounded-3xl bg-surface border border-line p-5 shadow-panel space-y-4">
            <div className="space-y-1">
              <span className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full bg-sky-500/12 border border-sky-500/25 text-sky-600 dark:text-sky-400 text-[11px] font-semibold">
                <Sparkles className="w-3 h-3 shrink-0" />
                {t('onboard.badge')}
              </span>
              <h2 className="text-[17px] font-bold text-ink">{t('onboard.title')}</h2>
              <p className="text-[12.5px] text-ink-secondary">{t('onboard.subtitle')}</p>
            </div>

            <div className="space-y-2.5">
              {/* Path 1: Connect via relaymesh:// link or credentials */}
              <button
                type="button"
                onClick={handleFocusSetupCard}
                className="w-full text-left rounded-2xl bg-canvas/80 hover:bg-elevated/90 border border-sky-500/35 hover:border-sky-500/60 p-3.5 flex items-center justify-between gap-3 transition-all"
              >
                <div className="flex items-start gap-3 min-w-0">
                  <div className="w-9 h-9 rounded-xl bg-sky-500/15 border border-sky-500/30 text-sky-500 flex items-center justify-center shrink-0 mt-0.5">
                    <Link2 className="w-4 h-4" />
                  </div>
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold text-ink">
                      {t('onboard.path1.title')}
                    </div>
                    <div className="text-[12px] text-ink-secondary mt-0.5">
                      {t('onboard.path1.desc')}
                    </div>
                  </div>
                </div>
                <span className="inline-flex items-center gap-1 text-[12px] font-semibold text-sky-600 dark:text-sky-400 whitespace-nowrap shrink-0">
                  {t('onboard.path1.cta')}
                  <ArrowDown className="w-3.5 h-3.5" />
                </span>
              </button>

              {/* Path 2: 10-Sec Zero-VPS Managed Cloud */}
              <button
                type="button"
                onClick={() => openExternalUrl(MANAGED_CLOUD_URL)}
                className="w-full text-left rounded-2xl bg-canvas/80 hover:bg-elevated/90 border border-indigo-500/30 hover:border-indigo-500/55 p-3.5 flex items-center justify-between gap-3 transition-all"
              >
                <div className="flex items-start gap-3 min-w-0">
                  <div className="w-9 h-9 rounded-xl bg-indigo-500/15 border border-indigo-500/30 text-indigo-500 dark:text-indigo-400 flex items-center justify-center shrink-0 mt-0.5">
                    <Cloud className="w-4 h-4" />
                  </div>
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold text-ink">
                      {t('onboard.path2.title')}
                    </div>
                    <div className="text-[12px] text-ink-secondary mt-0.5">
                      {t('onboard.path2.desc')}
                    </div>
                  </div>
                </div>
                <span className="inline-flex items-center gap-1 text-[12px] font-semibold text-indigo-600 dark:text-indigo-400 whitespace-nowrap shrink-0">
                  {t('onboard.path2.cta')}
                  <ExternalLink className="w-3.5 h-3.5" />
                </span>
              </button>

              {/* Path 3: 60-Sec Self-Host or AI Auto-Deploy Skill */}
              <button
                type="button"
                onClick={() => openExternalUrl(SELF_HOST_SKILL_URL)}
                className="w-full text-left rounded-2xl bg-canvas/80 hover:bg-elevated/90 border border-emerald-500/30 hover:border-emerald-500/55 p-3.5 flex items-center justify-between gap-3 transition-all"
              >
                <div className="flex items-start gap-3 min-w-0">
                  <div className="w-9 h-9 rounded-xl bg-emerald-500/15 border border-emerald-500/30 text-emerald-500 dark:text-emerald-400 flex items-center justify-center shrink-0 mt-0.5">
                    <Terminal className="w-4 h-4" />
                  </div>
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold text-ink">
                      {t('onboard.path3.title')}
                    </div>
                    <div className="text-[12px] text-ink-secondary mt-0.5">
                      {t('onboard.path3.desc')}
                    </div>
                  </div>
                </div>
                <span className="inline-flex items-center gap-1 text-[12px] font-semibold text-emerald-600 dark:text-emerald-400 whitespace-nowrap shrink-0">
                  {t('onboard.path3.cta')}
                  <ExternalLink className="w-3.5 h-3.5" />
                </span>
              </button>
            </div>
          </div>
        )}

        {/* 1. Primary Connection Hero Card */}
        <div className="rounded-3xl bg-surface border border-line p-5 sm:p-6 shadow-panel space-y-4">
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-3.5 min-w-0">
              <div
                className={`w-12 h-12 rounded-2xl flex items-center justify-center shrink-0 border ${
                  isConnected
                    ? 'bg-emerald-500/15 border-emerald-500/30 text-emerald-500 dark:text-emerald-400'
                    : isRunning
                      ? 'bg-sky-500/15 border-sky-500/30 text-sky-400'
                      : 'bg-elevated border-line text-ink-muted'
                }`}
              >
                {isConnected ? <Wifi className="w-6 h-6" /> : <WifiOff className="w-6 h-6" />}
              </div>
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="text-[16px] font-bold text-ink truncate">
                    {isConnected
                      ? t('node.hero.online')
                      : isRunning
                        ? t('node.hero.connecting')
                        : t('node.hero.offline')}
                  </span>
                </div>
                <div className="text-[12.5px] text-ink-secondary truncate mt-0.5">
                  {stats.nodeName || config.nodeName || t('node.hero.defaultName')}
                  {isConnected && stats.exitIp ? ` · ${stats.exitIp}` : ''}
                  {isConnected && stats.rttMs > 0 ? ` · ${stats.rttMs}ms` : ''}
                </div>
              </div>
            </div>

            {isConnected && (
              <span className="hidden sm:inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-emerald-500/12 border border-emerald-500/25 text-emerald-600 dark:text-emerald-400 text-[11px] font-medium whitespace-nowrap shrink-0">
                <ShieldCheck className="w-3.5 h-3.5 shrink-0" />
                {t('node.hero.daemonBadge')}
              </span>
            )}
          </div>

          <button
            type="button"
            disabled={isBusy}
            onClick={() => void handleTogglePower()}
            className={`w-full h-11 rounded-2xl text-[14px] font-semibold inline-flex items-center justify-center gap-2 whitespace-nowrap transition-all disabled:opacity-50 ${
              isRunning
                ? 'bg-rose-500/15 hover:bg-rose-500/25 text-rose-500 dark:text-rose-300 border border-rose-500/30'
                : 'bg-sky-500 hover:bg-sky-400 text-slate-950 shadow-sm'
            }`}
          >
            {busyAction === 'start' || busyAction === 'stop' ? (
              <Loader2 className="w-4 h-4 animate-spin shrink-0" />
            ) : (
              <Power className="w-4 h-4 shrink-0" />
            )}
            {isRunning ? t('node.hero.disconnectBtn') : t('node.hero.connectBtn')}
          </button>

          {isRunning && (
            <div className="text-[11.5px] text-ink-muted text-center">
              {t('node.hero.daemonHint')}
            </div>
          )}
        </div>

        {/* 2. Permanent Exclusive Device Code + Mandatory Rotating Connection Passcode Card */}
        <div className="rounded-2xl bg-surface border border-line p-4 sm:p-5 shadow-panel space-y-4">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2 min-w-0">
              <KeyRound className="w-4 h-4 text-sky-500 shrink-0" />
              <span className="text-[14px] font-semibold text-ink truncate">
                {t('node.identity.title')}
              </span>
            </div>
            <span className="text-[11px] text-emerald-600 dark:text-emerald-400 font-medium whitespace-nowrap shrink-0">
              {t('node.identity.badge')}
            </span>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            {/* Permanent Exclusive Device Code (Manually Resettable) */}
            <div className="rounded-xl bg-canvas/80 border border-line p-3.5 space-y-2">
              <div className="flex items-center justify-between text-[11.5px] text-ink-muted">
                <span>{t('node.code.label')}</span>
                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    disabled={!deviceCode}
                    onClick={() =>
                      void handleCopy('deviceCode', formatDeviceCode(deviceCode), t('node.code.copyLabel'))
                    }
                    className="p-1 rounded-md hover:bg-elevated text-ink-secondary hover:text-ink"
                    title={t('node.code.copyTip')}
                  >
                    {copiedKey === 'deviceCode' ? (
                      <Check className="w-3.5 h-3.5 text-emerald-500" />
                    ) : (
                      <Copy className="w-3.5 h-3.5" />
                    )}
                  </button>
                  {confirmResetCode ? (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={async () => {
                        setConfirmResetCode(false);
                        await onRegenerateDeviceCode();
                      }}
                      className="px-1.5 py-0.5 rounded bg-amber-500/20 text-amber-500 text-[10.5px] font-semibold whitespace-nowrap"
                    >
                      {t('node.code.confirmReset')}
                    </button>
                  ) : (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => {
                        setConfirmResetCode(true);
                        window.setTimeout(() => setConfirmResetCode(false), 3500);
                      }}
                      className="p-1 rounded-md hover:bg-elevated text-ink-secondary hover:text-ink"
                      title={t('node.code.resetTip')}
                    >
                      <RefreshCw
                        className={`w-3.5 h-3.5 ${busyAction === 'resetCode' ? 'animate-spin' : ''}`}
                      />
                    </button>
                  )}
                </div>
              </div>
              <div className="font-mono text-[20px] font-bold tracking-[0.1em] text-ink select-all">
                {formatDeviceCode(deviceCode)}
              </div>
              <div className="text-[11px] text-ink-muted">{t('node.code.hint')}</div>
            </div>

            {/* Random Ephemeral Connection Passcode (Mandatory Rotation Policy) */}
            <div className="rounded-xl bg-canvas/80 border border-line p-3.5 space-y-2">
              <div className="flex items-center justify-between text-[11.5px] text-ink-muted">
                <span>{t('node.pass.label')}</span>
                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => setShowPasscode((v) => !v)}
                    className="p-1 rounded-md hover:bg-elevated text-ink-secondary hover:text-ink"
                    title={showPasscode ? t('node.pass.hideTip') : t('node.pass.showTip')}
                  >
                    {showPasscode ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
                  </button>
                  <button
                    type="button"
                    disabled={!livePasscode}
                    onClick={() => void handleCopy('passcode', livePasscode, t('node.pass.copyLabel'))}
                    className="p-1 rounded-md hover:bg-elevated text-ink-secondary hover:text-ink"
                    title={t('node.pass.copyTip')}
                  >
                    {copiedKey === 'passcode' ? (
                      <Check className="w-3.5 h-3.5 text-emerald-500" />
                    ) : (
                      <Copy className="w-3.5 h-3.5" />
                    )}
                  </button>
                  <button
                    type="button"
                    disabled={isBusy || !isRunning}
                    onClick={() => void onRotatePasscode()}
                    className="p-1 rounded-md hover:bg-elevated text-sky-500 disabled:opacity-40"
                    title={t('node.pass.rotateTip')}
                  >
                    <RefreshCw
                      className={`w-3.5 h-3.5 ${busyAction === 'rotatePass' ? 'animate-spin' : ''}`}
                    />
                  </button>
                </div>
              </div>
              <div className="font-mono text-[20px] font-bold tracking-[0.14em] text-sky-500 dark:text-sky-400 select-all">
                {livePasscode ? (showPasscode ? livePasscode : '••••••••') : t('node.pass.notRunning')}
              </div>
              <div className="text-[11px] text-ink-muted flex items-center gap-1">
                <Clock className="w-3 h-3 shrink-0" />
                <span>
                  {livePasscode ? formatCountdown(stats.passcodeExpiresAt) : t('node.pass.waitOnline')}
                </span>
              </div>
            </div>
          </div>

          {/* Mandatory Passcode Rotation Policy Selector */}
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 pt-1 border-t border-line">
            <span className="text-[12px] text-ink-secondary">{t('node.policy.label')}</span>
            <select
              value={activePolicy}
              disabled={isBusy}
              onChange={(e) => void onSetPasscodePolicy(e.target.value)}
              className="h-9 px-3 rounded-xl bg-canvas border border-line text-[12px] font-medium text-ink focus:outline-none focus:border-sky-500/60"
            >
              {PASSCODE_POLICY_KEYS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {t(opt.labelKey)}
                </option>
              ))}
            </select>
          </div>
        </div>

        {/* 3. Ultra-Simple Quick Setup Card (including TLS Certificate SHA-256 Fingerprint!) */}
        <div ref={setupCardRef} className="rounded-2xl bg-surface border border-line overflow-hidden">
          <button
            type="button"
            onClick={() => {
              userToggledEditRef.current = true;
              setRelayAddr(config.relayAddr || '');
              setAuthToken(config.authToken || '');
              setPinnedSha256(config.pinnedSha256 || '');
              setEditOpen((v) => !v);
            }}
            className="w-full px-4 py-3.5 flex items-center justify-between gap-2 text-left hover:bg-elevated/40 transition-colors"
          >
            <div className="flex items-center gap-2.5 min-w-0">
              <Link2 className="w-4 h-4 text-sky-500 shrink-0" />
              <div className="min-w-0">
                <div className="text-[13.5px] font-semibold text-ink">{t('node.setup.title')}</div>
                <div className="text-[11.5px] text-ink-muted truncate">
                  {config.relayAddr
                    ? t('node.setup.currentRelay', { addr: config.relayAddr })
                    : t('node.setup.emptyHint')}
                </div>
              </div>
            </div>
            {editOpen ? (
              <ChevronUp className="w-4 h-4 text-ink-muted shrink-0" />
            ) : (
              <ChevronDown className="w-4 h-4 text-ink-muted shrink-0" />
            )}
          </button>

          {editOpen && (
            <div className="px-4 pb-4 pt-2 border-t border-line space-y-4">
              <form onSubmit={handleQuickImportAndConnect} className="space-y-2">
                <label className="text-[12px] font-medium text-ink-secondary">
                  {t('node.setup.method1Label')}
                </label>
                <div className="flex gap-2">
                  <input
                    ref={quickLinkInputRef}
                    type="text"
                    value={quickLink}
                    onChange={(e) => handleQuickLinkChange(e.target.value)}
                    placeholder={t('node.setup.linkPlaceholder')}
                    className="flex-1 h-10 px-3 rounded-xl bg-canvas border border-line text-[12.5px] font-mono text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
                  />
                  <button
                    type="submit"
                    disabled={!quickLink.trim() || isBusy}
                    className="h-10 px-4 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 text-[12.5px] font-semibold whitespace-nowrap shrink-0 disabled:opacity-45"
                  >
                    {t('node.setup.importBtn')}
                  </button>
                </div>
              </form>

              <div className="relative flex items-center">
                <div className="flex-1 border-t border-line" />
                <span className="px-2.5 text-[11px] text-ink-muted">{t('node.setup.orManual')}</span>
                <div className="flex-1 border-t border-line" />
              </div>

              <form onSubmit={handleSimpleManualSave} className="space-y-3">
                <div className="space-y-1">
                  <label className="text-[11.5px] font-medium text-ink-secondary">
                    {t('node.setup.addrLabel')}
                  </label>
                  <input
                    type="text"
                    value={relayAddr}
                    onChange={(e) => handleRelayAddrChange(e.target.value)}
                    placeholder={t('node.setup.addrPlaceholder')}
                    className="w-full h-10 px-3 rounded-xl bg-canvas border border-line text-[13px] font-mono text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
                  />
                </div>

                <div className="space-y-1">
                  <label className="text-[11.5px] font-medium text-ink-secondary">
                    {t('node.setup.tokenLabel')}
                  </label>
                  <div className="relative">
                    <input
                      type={showToken ? 'text' : 'password'}
                      value={authToken}
                      onChange={(e) => setAuthToken(e.target.value)}
                      placeholder={t('node.setup.tokenPlaceholder')}
                      className="w-full h-10 pl-3 pr-10 rounded-xl bg-canvas border border-line text-[13px] font-mono text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
                    />
                    <button
                      type="button"
                      onClick={() => setShowToken((v) => !v)}
                      className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-ink-muted hover:text-ink"
                    >
                      {showToken ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                    </button>
                  </div>
                </div>

                {/* TLS Certificate SHA-256 Fingerprint Pinning directly in Simple Mode */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between gap-2 flex-wrap">
                    <label className="text-[11.5px] font-medium text-ink-secondary inline-flex items-center gap-1.5">
                      <Fingerprint className="w-3.5 h-3.5 text-sky-500 shrink-0" />
                      {t('node.setup.pinLabel')}
                    </label>
                    <span className="px-1.5 py-0.5 rounded bg-sky-500/12 text-sky-600 dark:text-sky-400 text-[10px] font-medium whitespace-nowrap">
                      {t('node.setup.pinBadge')}
                    </span>
                  </div>
                  <input
                    type="text"
                    value={pinnedSha256}
                    onChange={(e) => setPinnedSha256(e.target.value)}
                    placeholder={t('node.setup.pinPlaceholder')}
                    className="w-full h-10 px-3 rounded-xl bg-canvas border border-line text-[12px] font-mono text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
                  />
                </div>

                <button
                  type="submit"
                  disabled={isBusy}
                  className="w-full h-10 rounded-xl bg-elevated hover:bg-subtle border border-line text-[13px] font-semibold text-ink whitespace-nowrap transition-colors disabled:opacity-45"
                >
                  {t('node.setup.saveConnect')}
                </button>
              </form>
            </div>
          )}
        </div>

        {/* 4. Zero-Trust Application Authorization Switches (Revoking Immediately Severs Live Sessions!) */}
        <div className="rounded-2xl bg-surface border border-line p-4 space-y-3">
          <div>
            <div className="text-[14px] font-semibold text-ink">{t('node.perm.title')}</div>
            <div className="text-[11.5px] text-ink-muted mt-0.5">{t('node.perm.subtitle')}</div>
          </div>

          <div className="space-y-2.5">
            {visibleApps.map((app) => {
              const allowed = resolveAppAllowed(app, config.appPolicies, stats.appPolicies);
              const highRisk = app.riskLevel === 'high';
              const toggling = busyAction === `policy:${app.id}`;
              const displayName = localizeAppName(app, lang);

              return (
                <div
                  key={app.id}
                  className="rounded-xl bg-canvas/70 border border-line p-3.5 space-y-2.5"
                >
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <div
                        className={`w-9 h-9 rounded-xl flex items-center justify-center shrink-0 border ${
                          allowed
                            ? highRisk
                              ? 'bg-amber-500/15 border-amber-500/30 text-amber-500'
                              : 'bg-emerald-500/12 border-emerald-500/25 text-emerald-500'
                            : 'bg-elevated border-line text-ink-muted'
                        }`}
                      >
                        {appIcon(app)}
                      </div>
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <span className="text-[13.5px] font-semibold text-ink">{displayName}</span>
                          {highRisk && (
                            <span className="px-1.5 py-0.5 rounded text-[10px] font-medium bg-rose-500/12 text-rose-500 dark:text-rose-400 whitespace-nowrap">
                              {t('node.perm.highRiskBadge')}
                            </span>
                          )}
                        </div>
                        <div className="text-[11.5px] text-ink-muted truncate mt-0.5">
                          {allowed
                            ? app.id === 'builtin-remote-desktop'
                              ? t('node.perm.allowedDesktop')
                              : t('node.perm.allowedOther')
                            : t('node.perm.denied')}
                        </div>
                      </div>
                    </div>

                    <button
                      type="button"
                      disabled={toggling}
                      onClick={() => void onToggleAppPolicy(app.id, !allowed)}
                      aria-label={t('node.perm.toggleAria', { name: displayName })}
                      className={`w-12 h-7 rounded-full p-0.5 transition-colors shrink-0 disabled:opacity-50 ${
                        allowed ? (highRisk ? 'bg-amber-500' : 'bg-emerald-500') : 'bg-subtle'
                      }`}
                    >
                      <span
                        className={`block w-6 h-6 rounded-full bg-white shadow transition-transform ${
                          allowed ? 'translate-x-5' : 'translate-x-0'
                        }`}
                      />
                    </button>
                  </div>

                  {mobileMode && app.id === 'builtin-remote-desktop' && allowed && (
                    <button
                      type="button"
                      onClick={() => void handleToggleScreenShare()}
                      className={`w-full h-9 rounded-lg text-[12px] font-medium inline-flex items-center justify-center gap-1.5 whitespace-nowrap border transition-colors ${
                        serviceStatus.screenCaptureActive
                          ? 'bg-emerald-500/15 border-emerald-500/30 text-emerald-500'
                          : 'bg-amber-500/12 border-amber-500/30 text-amber-500'
                      }`}
                    >
                      <Cast className="w-3.5 h-3.5 shrink-0" />
                      {serviceStatus.screenCaptureActive
                        ? t('node.perm.mobileShareActive')
                        : t('node.perm.mobileShareEnable')}
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
};
