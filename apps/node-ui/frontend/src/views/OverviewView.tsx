import React, { useMemo, useState } from 'react';
import {
  Activity,
  AlertTriangle,
  ArrowDownLeft,
  ArrowRight,
  ArrowUpRight,
  Check,
  Clock,
  Copy,
  Gauge,
  Globe,
  Loader2,
  Play,
  RefreshCw,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Square,
  Terminal,
} from 'lucide-react';
import { Sparkline } from '../components/Sparkline';
import { resolveAppAllowed } from './AppsConsentView';
import type { AgentConfig, AgentStats, BuildInfo, ServiceStatus, TabId } from '../types/agent';
import {
  copyToClipboard,
  formatBps,
  formatBytes,
  formatDuration,
  formatShortFingerprint,
  getPlatformServiceMeta,
  getTlsBadgeMeta,
} from '../utils/format';

interface OverviewViewProps {
  buildInfo: BuildInfo;
  config: AgentConfig;
  stats: AgentStats;
  serviceStatus: ServiceStatus;
  busyAction: string | null;
  onStartAgent: () => Promise<void>;
  onStopAgent: () => Promise<void>;
  onRestartAgent: () => Promise<void>;
  onStartService: () => Promise<void>;
  onStopService: () => Promise<void>;
  onNavigate: (tab: TabId) => void;
  onNotify: (kind: 'success' | 'error' | 'warning' | 'info', title: string, detail?: string) => void;
}

export const OverviewView: React.FC<OverviewViewProps> = ({
  buildInfo,
  config,
  stats,
  serviceStatus,
  busyAction,
  onStartAgent,
  onStopAgent,
  onRestartAgent,
  onStartService,
  onStopService,
  onNavigate,
  onNotify,
}) => {
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const isServiceManaged = serviceStatus.running;
  const isStandaloneManaged = !isServiceManaged && serviceStatus.standaloneRunning;
  const isAnyBackendActive = isServiceManaged || isStandaloneManaged || stats.state !== 'stopped';
  const hasRelayAddr = Boolean((stats.relayAddr || config.relayAddr).trim());

  const handleCopy = async (key: string, value: string, label: string) => {
    if (!value) return;
    const ok = await copyToClipboard(value);
    if (ok) {
      setCopiedKey(key);
      onNotify('success', `已复制${label}`, value);
      window.setTimeout(() => {
        setCopiedKey((prev) => (prev === key ? null : prev));
      }, 1500);
    } else {
      onNotify('error', '复制失败', '无法访问系统剪贴板');
    }
  };

  const statusMeta = useMemo(() => {
    if (isServiceManaged) {
      return {
        label: '系统后台服务运行中',
        dotClass: 'bg-emerald-400 glow-online',
        ringClass: 'bg-emerald-400/40',
        badgeClass:
          'text-emerald-700 dark:text-emerald-300 bg-emerald-500/12 border-emerald-500/30',
        ambientClass: 'from-emerald-500/[0.08] via-transparent to-transparent',
        pulse: true,
      };
    }
    if (isStandaloneManaged && (stats.connected || stats.state === 'connected')) {
      return {
        label: `独立后台进程运行中 · PID ${serviceStatus.standalonePid}`,
        dotClass: 'bg-emerald-400 glow-online',
        ringClass: 'bg-emerald-400/40',
        badgeClass:
          'text-emerald-700 dark:text-emerald-300 bg-emerald-500/12 border-emerald-500/30',
        ambientClass: 'from-emerald-500/[0.08] via-transparent to-transparent',
        pulse: true,
      };
    }
    if (stats.connected || stats.state === 'connected') {
      return {
        label: '已上线',
        dotClass: 'bg-emerald-400 glow-online',
        ringClass: 'bg-emerald-400/40',
        badgeClass:
          'text-emerald-700 dark:text-emerald-300 bg-emerald-500/12 border-emerald-500/30',
        ambientClass: 'from-emerald-500/[0.08] via-transparent to-transparent',
        pulse: true,
      };
    }
    if (stats.state === 'connecting') {
      return {
        label: '连接中',
        dotClass: 'bg-sky-400 glow-connecting',
        ringClass: 'bg-sky-400/40',
        badgeClass: 'text-sky-700 dark:text-sky-300 bg-sky-500/12 border-sky-500/30',
        ambientClass: 'from-sky-500/[0.08] via-transparent to-transparent',
        pulse: true,
      };
    }
    if (stats.state === 'reconnecting') {
      return {
        label: '重连中',
        dotClass: 'bg-amber-400 glow-reconnecting',
        ringClass: 'bg-amber-400/40',
        badgeClass: 'text-amber-700 dark:text-amber-300 bg-amber-500/12 border-amber-500/30',
        ambientClass: 'from-amber-500/[0.08] via-transparent to-transparent',
        pulse: true,
      };
    }
    return {
      label: '已停止',
      dotClass: 'bg-slate-400 dark:bg-slate-500 glow-offline',
      ringClass: '',
      badgeClass: 'text-ink-secondary bg-elevated border-line-strong',
      ambientClass: 'from-slate-500/[0.04] via-transparent to-transparent',
      pulse: false,
    };
  }, [isServiceManaged, isStandaloneManaged, serviceStatus.standalonePid, stats.connected, stats.state]);

  const tlsMeta = getTlsBadgeMeta(stats.tlsMode || (config.pinnedSha256 ? 'pinned' : config.insecureSkipVerify ? 'insecure' : 'system-ca'));
  const svcMeta = getPlatformServiceMeta(serviceStatus.platform);

  const displayName = stats.nodeName || config.nodeName || stats.hostname || '未命名节点';
  const displayNodeId = stats.nodeId || config.nodeId || '等待生成';
  const displayRegion = stats.region || config.region;
  const displayRelayAddr = stats.relayAddr || config.relayAddr || '未配置中继地址';
  const displayVersion = (buildInfo.version || stats.version || '2.0.0').replace(/^v/, '');
  const displayPlatform = `${stats.os || buildInfo.os || 'desktop'}/${stats.arch || buildInfo.arch || 'amd64'}`;

  const peakBps = useMemo(() => {
    let maxVal = 0;
    for (const v of stats.historyRx ?? []) if (v > maxVal) maxVal = v;
    for (const v of stats.historyTx ?? []) if (v > maxVal) maxVal = v;
    return maxVal;
  }, [stats.historyRx, stats.historyTx]);

  const rttColorClass = useMemo(() => {
    if (!stats.connected || stats.rttMs <= 0) return 'text-ink-muted';
    if (stats.rttMs < 75) return 'text-emerald-600 dark:text-emerald-400';
    if (stats.rttMs < 180) return 'text-amber-600 dark:text-amber-400';
    return 'text-rose-600 dark:text-rose-400';
  }, [stats.connected, stats.rttMs]);

  const anyBusy = Boolean(busyAction);

  return (
    <div className="space-y-4 pb-4">
      {/* Hero Connection Status Card */}
      <section className="relative overflow-hidden rounded-2xl bg-surface border border-line shadow-panel p-5">
        <div
          className={`pointer-events-none absolute inset-0 bg-gradient-to-br ${statusMeta.ambientClass}`}
        />

        <div className="relative flex flex-col gap-4">
          {/* Top Row: Status + Actions */}
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div className="flex items-start gap-3.5 min-w-0">
              {/* Animated Status Dot & Ring */}
              <div className="relative mt-1.5 flex h-4 w-4 shrink-0 items-center justify-center">
                {statusMeta.pulse && (
                  <span
                    className={`absolute inline-flex h-4 w-4 rounded-full animate-ring-pulse ${statusMeta.ringClass}`}
                  />
                )}
                <span className={`relative inline-flex h-2.5 w-2.5 rounded-full ${statusMeta.dotClass}`} />
              </div>

              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span
                    className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-semibold border ${statusMeta.badgeClass}`}
                  >
                    {isServiceManaged && <ShieldCheck className="w-3.5 h-3.5" />}
                    {statusMeta.label}
                  </span>

                  <span
                    className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium border ${tlsMeta.toneClass}`}
                    title={
                      stats.certFingerprint || config.pinnedSha256
                        ? `SHA-256: ${stats.certFingerprint || config.pinnedSha256}`
                        : tlsMeta.label
                    }
                  >
                    <Shield className="w-3 h-3" />
                    {tlsMeta.label}
                  </span>

                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-mono text-ink-secondary bg-elevated border border-line">
                    {displayPlatform} · v{displayVersion}
                  </span>

                  {stats.connected && stats.uptimeSec > 0 && !isServiceManaged && (
                    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-mono tabular-nums text-ink-secondary bg-elevated border border-line">
                      <Clock className="w-3 h-3 text-emerald-500" />
                      {formatDuration(stats.uptimeSec)}
                    </span>
                  )}
                </div>

                {/* Node Name + Node ID */}
                <div className="mt-2 flex flex-wrap items-center gap-2">
                  <h1 className="text-[19px] font-semibold tracking-tight text-ink truncate">
                    {displayName}
                  </h1>
                  {displayRegion && (
                    <span className="px-2 py-0.5 rounded-md text-[11px] font-medium text-ink-secondary bg-elevated border border-line">
                      {displayRegion}
                    </span>
                  )}
                  <button
                    type="button"
                    onClick={() => handleCopy('nodeId', stats.nodeId || config.nodeId, '节点 ID')}
                    disabled={!stats.nodeId && !config.nodeId}
                    className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-mono text-ink-muted hover:text-ink bg-elevated/70 hover:bg-elevated border border-line transition-colors disabled:opacity-50"
                    title="点击复制节点 ID"
                  >
                    <span>{displayNodeId}</span>
                    {copiedKey === 'nodeId' ? (
                      <Check className="w-3 h-3 text-emerald-500" />
                    ) : (
                      <Copy className="w-3 h-3" />
                    )}
                  </button>
                </div>
              </div>
            </div>

            {/* Primary Connect / Stop / Reconnect Actions */}
            <div className="flex items-center gap-2 shrink-0">
              {isServiceManaged ? (
                <>
                  <button
                    type="button"
                    disabled={anyBusy}
                    onClick={() => void onRestartAgent()}
                    className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-xl text-[13px] font-medium bg-elevated hover:bg-subtle text-ink border border-line-strong transition-colors disabled:opacity-50"
                  >
                    {busyAction === 'restart' ? (
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    ) : (
                      <RefreshCw className="w-3.5 h-3.5" />
                    )}
                    重启服务
                  </button>
                  <button
                    type="button"
                    disabled={anyBusy}
                    onClick={() => void onStopService()}
                    className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-xl text-[13px] font-medium bg-rose-500/10 hover:bg-rose-500/18 text-rose-600 dark:text-rose-300 border border-rose-500/25 transition-colors disabled:opacity-50"
                  >
                    {busyAction === 'stopService' ? (
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    ) : (
                      <Square className="w-3.5 h-3.5 fill-current" />
                    )}
                    停止后台服务
                  </button>
                </>
              ) : !hasRelayAddr ? (
                <button
                  type="button"
                  onClick={() => onNavigate('config')}
                  className="inline-flex items-center gap-1.5 h-9 px-4 rounded-xl text-[13px] font-semibold bg-sky-500 hover:bg-sky-400 text-slate-950 shadow-glow transition-colors"
                >
                  <SlidersHorizontal className="w-3.5 h-3.5" />
                  立即配置连接
                </button>
              ) : isAnyBackendActive ? (
                <>
                  <button
                    type="button"
                    disabled={anyBusy}
                    onClick={() => void onRestartAgent()}
                    className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-xl text-[13px] font-medium bg-elevated hover:bg-subtle text-ink border border-line-strong transition-colors disabled:opacity-50"
                  >
                    {busyAction === 'restart' ? (
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    ) : (
                      <RefreshCw className="w-3.5 h-3.5" />
                    )}
                    重新连接
                  </button>
                  <button
                    type="button"
                    disabled={anyBusy}
                    onClick={() => void onStopAgent()}
                    className="inline-flex items-center gap-1.5 h-9 px-4 rounded-xl text-[13px] font-semibold bg-rose-500/12 hover:bg-rose-500/20 text-rose-600 dark:text-rose-300 border border-rose-500/30 transition-colors disabled:opacity-50"
                  >
                    {busyAction === 'stop' ? (
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                    ) : (
                      <Square className="w-3.5 h-3.5 fill-current" />
                    )}
                    断开停止
                  </button>
                </>
              ) : (
                <button
                  type="button"
                  disabled={anyBusy}
                  onClick={() => void onStartAgent()}
                  className="inline-flex items-center gap-1.5 h-9 px-4 rounded-xl text-[13px] font-semibold bg-emerald-500 hover:bg-emerald-400 text-slate-950 shadow-sm transition-colors disabled:opacity-50"
                >
                  {busyAction === 'start' ? (
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                  ) : (
                    <Play className="w-3.5 h-3.5 fill-current" />
                  )}
                  启动节点服务
                </button>
              )}
            </div>
          </div>

          {/* Metadata Strip inside Hero Card */}
          <div className="grid grid-cols-2 lg:grid-cols-4 gap-2.5 pt-1">
            {/* Public Exit IP */}
            <div className="rounded-xl bg-elevated/70 border border-line px-3 py-2.5">
              <div className="flex items-center justify-between text-[11px] text-ink-muted">
                <span className="inline-flex items-center gap-1">
                  <Globe className="w-3.5 h-3.5 text-sky-500 dark:text-sky-400" />
                  公网出口 IP
                </span>
                {stats.exitIp && (
                  <button
                    type="button"
                    onClick={() => handleCopy('exitIp', stats.exitIp, '公网出口 IP')}
                    className="text-ink-muted hover:text-ink transition-colors"
                    title="复制公网出口 IP"
                  >
                    {copiedKey === 'exitIp' ? (
                      <Check className="w-3.5 h-3.5 text-emerald-500" />
                    ) : (
                      <Copy className="w-3.5 h-3.5" />
                    )}
                  </button>
                )}
              </div>
              <div className="mt-1 font-mono text-[13px] font-semibold text-ink truncate tabular-nums">
                {stats.exitIp || (isServiceManaged ? '后台服务探测中' : '--')}
              </div>
            </div>

            {/* Relay Addr & ID */}
            <div className="rounded-xl bg-elevated/70 border border-line px-3 py-2.5">
              <div className="flex items-center justify-between text-[11px] text-ink-muted">
                <span className="inline-flex items-center gap-1">
                  <Server className="w-3.5 h-3.5 text-indigo-500 dark:text-indigo-400" />
                  中继服务器
                </span>
                {stats.relayId && (
                  <span
                    className="font-mono text-[10px] text-ink-secondary truncate max-w-[90px]"
                    title={`Relay ID: ${stats.relayId}`}
                  >
                    {stats.relayId}
                  </span>
                )}
              </div>
              <div
                className="mt-1 font-mono text-[13px] font-semibold text-ink truncate"
                title={displayRelayAddr}
              >
                {displayRelayAddr}
              </div>
            </div>

            {/* TLS Fingerprint */}
            <div className="rounded-xl bg-elevated/70 border border-line px-3 py-2.5">
              <div className="flex items-center justify-between text-[11px] text-ink-muted">
                <span className="inline-flex items-center gap-1">
                  <ShieldCheck className="w-3.5 h-3.5 text-emerald-500 dark:text-emerald-400" />
                  TLS 证书指纹
                </span>
                {(stats.certFingerprint || config.pinnedSha256) && (
                  <button
                    type="button"
                    onClick={() =>
                      handleCopy(
                        'certFp',
                        stats.certFingerprint || config.pinnedSha256,
                        'TLS SHA-256 指纹',
                      )
                    }
                    className="text-ink-muted hover:text-ink transition-colors"
                    title="复制完整 SHA-256 指纹"
                  >
                    {copiedKey === 'certFp' ? (
                      <Check className="w-3.5 h-3.5 text-emerald-500" />
                    ) : (
                      <Copy className="w-3.5 h-3.5" />
                    )}
                  </button>
                )}
              </div>
              <div
                className="mt-1 font-mono text-[12px] font-medium text-ink truncate"
                title={stats.certFingerprint || config.pinnedSha256 || '连接后自动采集'}
              >
                {formatShortFingerprint(stats.certFingerprint || config.pinnedSha256) || '等待握手获取'}
              </div>
            </div>

            {/* Guard & Runtime Mode */}
            <div className="rounded-xl bg-elevated/70 border border-line px-3 py-2.5">
              <div className="flex items-center justify-between text-[11px] text-ink-muted">
                <span className="inline-flex items-center gap-1">
                  <ShieldAlert className="w-3.5 h-3.5 text-amber-500 dark:text-amber-400" />
                  节点安全策略
                </span>
                <span className="text-[10px] font-mono text-ink-secondary">
                  {config.bandwidthLimitKbps > 0 ? `${config.bandwidthLimitKbps} Kbps` : '不限速'}
                </span>
              </div>
              <div className="mt-1 text-[12.5px] font-medium text-ink truncate">
                {!config.allowPrivate ? (
                  <span className="text-emerald-600 dark:text-emerald-400">Anti-SSRF 防私网开启</span>
                ) : (
                  <span className="text-amber-600 dark:text-amber-400">已放行私网地址转发</span>
                )}
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Error Alert Banner */}
      {stats.lastError && !isServiceManaged && (
        <div
          role="alert"
          className="rounded-xl bg-rose-500/[0.09] border border-rose-500/30 px-4 py-3 flex items-start justify-between gap-3"
        >
          <div className="flex items-start gap-2.5 min-w-0">
            <AlertTriangle className="w-4 h-4 text-rose-500 dark:text-rose-400 shrink-0 mt-0.5" />
            <div className="min-w-0">
              <div className="text-[12.5px] font-semibold text-rose-700 dark:text-rose-300">
                隧道连接异常
              </div>
              <div className="text-[12px] font-mono text-rose-700/90 dark:text-rose-200/90 mt-0.5 break-all">
                {stats.lastError}
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              onClick={() => onNavigate('config')}
              className="h-7 px-2.5 rounded-lg text-[11.5px] font-medium bg-surface hover:bg-elevated text-ink border border-line-strong transition-colors"
            >
              检查配置
            </button>
            <button
              type="button"
              disabled={anyBusy}
              onClick={() => void onRestartAgent()}
              className="h-7 px-2.5 rounded-lg text-[11.5px] font-medium bg-rose-500/15 hover:bg-rose-500/25 text-rose-700 dark:text-rose-200 border border-rose-500/30 transition-colors disabled:opacity-50"
            >
              重试
            </button>
          </div>
        </div>
      )}

      {/* 4 Telemetry KPI Cards */}
      <section className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        {/* KPI 1: Throughput */}
        <div className="rounded-xl bg-surface border border-line shadow-panel p-3.5">
          <div className="flex items-center justify-between text-[11.5px] text-ink-muted">
            <span>实时吞吐</span>
            <Activity className="w-3.5 h-3.5 text-sky-500 dark:text-sky-400" />
          </div>
          <div className="mt-2 space-y-1">
            <div className="flex items-baseline justify-between font-mono tabular-nums">
              <span className="inline-flex items-center gap-1 text-[11px] text-sky-600 dark:text-sky-400">
                <ArrowDownLeft className="w-3 h-3" /> Rx
              </span>
              <span className="text-[15px] font-semibold text-ink">{formatBps(stats.rxBps)}</span>
            </div>
            <div className="flex items-baseline justify-between font-mono tabular-nums">
              <span className="inline-flex items-center gap-1 text-[11px] text-emerald-600 dark:text-emerald-400">
                <ArrowUpRight className="w-3 h-3" /> Tx
              </span>
              <span className="text-[13px] font-medium text-ink-secondary">
                {formatBps(stats.txBps)}
              </span>
            </div>
          </div>
          <div className="mt-2 pt-2 border-t border-line flex items-center justify-between text-[10.5px] font-mono tabular-nums text-ink-muted">
            <span>累计 ↓ {formatBytes(stats.rxBytes)}</span>
            <span>↑ {formatBytes(stats.txBytes)}</span>
          </div>
        </div>

        {/* KPI 2: RTT Latency */}
        <div className="rounded-xl bg-surface border border-line shadow-panel p-3.5 flex flex-col justify-between">
          <div className="flex items-center justify-between text-[11.5px] text-ink-muted">
            <span>隧道延迟 RTT</span>
            <Gauge className="w-3.5 h-3.5 text-emerald-500 dark:text-emerald-400" />
          </div>
          <div className="mt-2 flex items-baseline gap-1.5 font-mono tabular-nums">
            <span className={`text-[24px] font-bold leading-none ${rttColorClass}`}>
              {stats.connected && stats.rttMs > 0 ? stats.rttMs : '--'}
            </span>
            <span className="text-[12px] text-ink-muted">ms</span>
          </div>
          <div className="mt-2 pt-2 border-t border-line text-[10.5px] text-ink-muted truncate">
            {stats.connected
              ? stats.rttMs < 75
                ? '链路延迟极佳 · TLS 1.3 直通'
                : stats.rttMs < 180
                  ? '链路延迟良好 · 运行稳定'
                  : '链路延迟偏高 · 建议检查网络'
              : isServiceManaged
                ? '后台服务托管运行中'
                : '连接建立后实时探测'}
          </div>
        </div>

        {/* KPI 3: Streams */}
        <div className="rounded-xl bg-surface border border-line shadow-panel p-3.5 flex flex-col justify-between">
          <div className="flex items-center justify-between text-[11.5px] text-ink-muted">
            <span>活跃转发流</span>
            <Server className="w-3.5 h-3.5 text-indigo-500 dark:text-indigo-400" />
          </div>
          <div className="mt-2 flex items-baseline gap-1.5 font-mono tabular-nums">
            <span className="text-[24px] font-bold leading-none text-ink">
              {stats.activeStreams}
            </span>
            <span className="text-[12px] text-ink-muted">
              {config.maxConcurrentStreams > 0 ? `/ ${config.maxConcurrentStreams} 并发` : '条并发流'}
            </span>
          </div>
          <div className="mt-2 pt-2 border-t border-line flex items-center justify-between text-[10.5px] font-mono tabular-nums text-ink-muted">
            <span>累计转发</span>
            <span className="text-ink-secondary">{stats.totalStreams.toLocaleString()} 条</span>
          </div>
        </div>

        {/* KPI 4: Security & Stability */}
        <div className="rounded-xl bg-surface border border-line shadow-panel p-3.5 flex flex-col justify-between">
          <div className="flex items-center justify-between text-[11.5px] text-ink-muted">
            <span>防私网拦截 / 重连</span>
            <Shield className="w-3.5 h-3.5 text-amber-500 dark:text-amber-400" />
          </div>
          <div className="mt-2 flex items-baseline gap-2 font-mono tabular-nums">
            <span className="text-[24px] font-bold leading-none text-ink">
              {stats.blockedStreams}
            </span>
            <span className="text-[11.5px] text-ink-muted">次私网拦截</span>
          </div>
          <div className="mt-2 pt-2 border-t border-line flex items-center justify-between text-[10.5px] font-mono tabular-nums text-ink-muted">
            <span>断线自动重连</span>
            <span className={stats.reconnects > 0 ? 'text-amber-500 dark:text-amber-400' : 'text-ink-secondary'}>
              {stats.reconnects} 次
            </span>
          </div>
        </div>
      </section>

      {/* Live Dual-Series SVG Sparkline Chart */}
      <section className="rounded-2xl bg-surface border border-line shadow-panel p-4">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
          <div>
            <h2 className="text-[13px] font-semibold text-ink">实时双向吞吐趋势</h2>
            <p className="text-[11px] text-ink-muted mt-0.5">
              基于 1Hz 实时采样展示最近节点隧道的 Rx 下行与 Tx 上行速率波动
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-3 text-[11.5px] font-mono tabular-nums">
            <span className="inline-flex items-center gap-1.5 text-sky-600 dark:text-sky-400">
              <span className="w-2 h-2 rounded-full bg-sky-400" />
              Rx {formatBps(stats.rxBps)}
            </span>
            <span className="inline-flex items-center gap-1.5 text-emerald-600 dark:text-emerald-400">
              <span className="w-2 h-2 rounded-full bg-emerald-400" />
              Tx {formatBps(stats.txBps)}
            </span>
            <span className="px-2 py-0.5 rounded-md bg-elevated border border-line text-[11px] text-ink-muted">
              峰值 {formatBps(peakBps)}
            </span>
          </div>
        </div>

        <div className="relative rounded-xl bg-elevated/45 border border-line px-3 pt-3 pb-2">
          <Sparkline
            rxData={stats.historyRx}
            txData={stats.historyTx}
            width={640}
            height={112}
            showGrid
          />
          {!stats.connected && (stats.historyRx?.length ?? 0) < 2 ? (
            <div className="absolute inset-0 flex items-center justify-center pointer-events-none">
              <div className="px-3 py-1.5 rounded-lg bg-surface/90 glass-surface border border-line text-[11.5px] text-ink-muted">
                启动独立后台服务并建立隧道后，实时双向吞吐曲线将自动渲染
              </div>
            </div>
          ) : null}
        </div>
      </section>

      {/* Authorized Application Services Strip */}
      <section className="rounded-xl bg-surface border border-line shadow-panel px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[12.5px] font-semibold text-ink">本机应用服务授权状态</span>
            <span className="text-[11px] font-mono text-ink-muted">
              服务端目录 v{stats.catalogVersion || 1}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {(stats.appCatalog ?? []).map((app) => {
              const allowed = resolveAppAllowed(app, config.appPolicies, stats.appPolicies);
              return (
                <span
                  key={app.id}
                  className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-medium border whitespace-nowrap ${
                    allowed
                      ? 'text-emerald-700 dark:text-emerald-300 bg-emerald-500/10 border-emerald-500/25'
                      : 'text-ink-muted bg-elevated border-line'
                  }`}
                >
                  <span
                    className={`w-1.5 h-1.5 rounded-full ${
                      allowed ? 'bg-emerald-400' : 'bg-slate-400 dark:bg-slate-500'
                    }`}
                  />
                  {app.name}
                </span>
              );
            })}
          </div>
        </div>
        <button
          type="button"
          onClick={() => onNavigate('apps')}
          className="inline-flex items-center gap-1 h-8 px-3 rounded-lg text-[12px] font-medium bg-elevated hover:bg-subtle text-ink border border-line-strong transition-colors whitespace-nowrap shrink-0"
        >
          管理应用授权
          <ArrowRight className="w-3.5 h-3.5" />
        </button>
      </section>

      {/* Quick Background Service Banner */}
      <section className="rounded-xl bg-surface border border-line shadow-panel px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3 min-w-0">
          <div
            className={`w-9 h-9 rounded-xl flex items-center justify-center shrink-0 border ${
              serviceStatus.running
                ? 'bg-emerald-500/12 border-emerald-500/25 text-emerald-500 dark:text-emerald-400'
                : serviceStatus.installed
                  ? 'bg-amber-500/10 border-amber-500/25 text-amber-500 dark:text-amber-400'
                  : 'bg-elevated border-line text-ink-muted'
            }`}
          >
            <ShieldCheck className="w-4 h-4" />
          </div>

          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[13px] font-semibold text-ink">{svcMeta.title}</span>
              <span
                className={`px-2 py-0.5 rounded-full text-[10.5px] font-medium border ${
                  serviceStatus.running
                    ? 'text-emerald-700 dark:text-emerald-300 bg-emerald-500/10 border-emerald-500/25'
                    : serviceStatus.installed
                      ? 'text-amber-700 dark:text-amber-300 bg-amber-500/10 border-amber-500/25'
                      : 'text-ink-muted bg-elevated border-line'
                }`}
              >
                {serviceStatus.running
                  ? '已注册并后台运行'
                  : serviceStatus.installed
                    ? '已注册 · 已停止'
                    : '未注册'}
              </span>
              {serviceStatus.userAutoStart && (
                <span className="px-2 py-0.5 rounded-full text-[10.5px] font-medium text-sky-700 dark:text-sky-300 bg-sky-500/10 border border-sky-500/25">
                  用户登录自启已开启
                </span>
              )}
            </div>
            <p className="text-[11.5px] text-ink-muted mt-0.5 truncate">
              {serviceStatus.running
                ? `服务 ${serviceStatus.serviceName} 正在后台托管隧道，关闭本桌面窗口不会中断节点服务。`
                : '注册为操作系统原生后台服务后，开机无感自启且关闭本窗口后保持 7×24 持续在线。'}
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          {serviceStatus.installed && !serviceStatus.running && (
            <button
              type="button"
              disabled={anyBusy}
              onClick={() => void onStartService()}
              className="inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-[12px] font-medium bg-emerald-500/12 hover:bg-emerald-500/20 text-emerald-700 dark:text-emerald-300 border border-emerald-500/25 transition-colors disabled:opacity-50"
            >
              {busyAction === 'startService' ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
              ) : (
                <Play className="w-3 h-3 fill-current" />
              )}
              启动服务
            </button>
          )}
          {serviceStatus.running && (
            <button
              type="button"
              onClick={() => onNavigate('logs')}
              className="inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-[12px] font-medium bg-elevated hover:bg-subtle text-ink border border-line transition-colors"
            >
              <Terminal className="w-3.5 h-3.5" />
              查看日志
            </button>
          )}
          <button
            type="button"
            onClick={() => onNavigate('service')}
            className="inline-flex items-center gap-1 h-8 px-3 rounded-lg text-[12px] font-medium bg-elevated hover:bg-subtle text-ink border border-line-strong transition-colors"
          >
            管理后台服务
            <ArrowRight className="w-3.5 h-3.5" />
          </button>
        </div>
      </section>
    </div>
  );
};
