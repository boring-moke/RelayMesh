import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  Check,
  Copy,
  Download,
  FileCode2,
  FolderOpen,
  HardDrive,
  Loader2,
  Play,
  RefreshCw,
  Shield,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Square,
  Terminal,
  Trash2,
  UserCheck,
} from 'lucide-react';
import { ToggleSwitch } from '../components/ToggleSwitch';
import { useLang } from '../i18n';
import type { AgentConfig, ServiceStatus, TabId } from '../types/agent';
import { copyToClipboard, getPlatformServiceMeta } from '../utils/format';

interface ServiceViewProps {
  config: AgentConfig;
  serviceStatus: ServiceStatus;
  serviceLogs: string;
  loadingServiceLogs: boolean;
  busyAction: string | null;
  onRefreshStatus: () => Promise<void>;
  onInstallService: () => Promise<void>;
  onUninstallService: () => Promise<void>;
  onStartService: () => Promise<void>;
  onStopService: () => Promise<void>;
  onStartStandalone: () => Promise<void>;
  onStopStandalone: () => Promise<void>;
  onToggleUserAutoStart: (enabled: boolean) => Promise<void>;
  onRefreshServiceLogs: (lines?: number) => Promise<void>;
  onNavigate: (tab: TabId) => void;
  onNotify: (kind: 'success' | 'error' | 'warning' | 'info', title: string, detail?: string) => void;
}

export const ServiceView: React.FC<ServiceViewProps> = ({
  config,
  serviceStatus,
  serviceLogs,
  loadingServiceLogs,
  busyAction,
  onRefreshStatus,
  onInstallService,
  onUninstallService,
  onStartService,
  onStopService,
  onStartStandalone,
  onStopStandalone,
  onToggleUserAutoStart,
  onRefreshServiceLogs,
  onNavigate,
  onNotify,
}) => {
  const { lang } = useLang();
  const isEn = lang === 'en';
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const logBoxRef = useRef<HTMLPreElement | null>(null);
  const svcMeta = getPlatformServiceMeta(serviceStatus.platform, lang);
  const anyBusy = Boolean(busyAction);
  const hasRelayAddr = Boolean(config.relayAddr.trim());

  useEffect(() => {
    void onRefreshServiceLogs(120);
  }, [onRefreshServiceLogs]);

  useEffect(() => {
    if (logBoxRef.current) {
      logBoxRef.current.scrollTop = logBoxRef.current.scrollHeight;
    }
  }, [serviceLogs]);

  const handleCopy = async (key: string, value: string, label: string) => {
    if (!value) return;
    const ok = await copyToClipboard(value);
    if (ok) {
      setCopiedKey(key);
      onNotify('success', `已复制${label}`);
      window.setTimeout(() => setCopiedKey((prev) => (prev === key ? null : prev)), 1500);
    } else {
      onNotify('error', '复制失败', '无法访问系统剪贴板');
    }
  };

  const statusPill = serviceStatus.running
    ? {
        text: isEn ? 'Installed · Running' : '已安装 · 运行中',
        cls: 'text-emerald-700 dark:text-emerald-300 bg-emerald-500/12 border-emerald-500/30',
        dot: 'bg-emerald-400 glow-online',
      }
    : serviceStatus.installed
      ? {
          text: isEn ? 'Installed · Stopped' : '已安装 · 已停止',
          cls: 'text-amber-700 dark:text-amber-300 bg-amber-500/12 border-amber-500/30',
          dot: 'bg-amber-400',
        }
      : {
          text: isEn ? 'Not Installed' : '未安装',
          cls: 'text-ink-secondary bg-elevated border-line-strong',
          dot: 'bg-slate-400 dark:bg-slate-500',
        };

  return (
    <div className="space-y-4 pb-6">
      {/* Dual-Binary Separation Panel */}
      <section className="rounded-2xl bg-surface border border-line shadow-panel p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-[14px] font-semibold text-ink">
              {isEn
                ? 'Decoupled Dual-Binary Architecture (UI & Background Daemon)'
                : '双程序完全分离架构（UI 与后台服务独立运行）'}
            </h2>
            <p className="text-[11.5px] text-ink-secondary mt-0.5">
              {isEn
                ? 'This desktop UI only manages display & control and never embeds the tunnel. All network connections run inside the standalone headless daemon — closing this window keeps you online.'
                : '本桌面程序仅负责展示与控制，绝不内嵌隧道进程；所有网络连接与系统服务均由独立的无界面后台程序承载，关闭本窗口不会影响后台在线。'}
            </p>
          </div>
          <span
            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11px] font-semibold border whitespace-nowrap ${
              serviceStatus.serviceBinaryFound
                ? 'text-emerald-700 dark:text-emerald-300 bg-emerald-500/12 border-emerald-500/30'
                : 'text-rose-700 dark:text-rose-300 bg-rose-500/12 border-rose-500/30'
            }`}
          >
            <span
              className={`w-2 h-2 rounded-full ${
                serviceStatus.serviceBinaryFound ? 'bg-emerald-400' : 'bg-rose-400'
              }`}
            />
            {serviceStatus.serviceBinaryFound
              ? isEn
                ? 'Standalone Daemon Ready'
                : '独立后台程序已就绪'
              : isEn
                ? 'Daemon Binary Missing'
                : '未检测到独立后台程序'}
          </span>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span>{isEn ? 'Standalone Daemon (relaymesh-node-service)' : '独立后台服务程序 (relaymesh-node-service)'}</span>
              {serviceStatus.executablePath && (
                <button
                  type="button"
                  onClick={() => handleCopy('svcBin', serviceStatus.executablePath, isEn ? 'daemon path' : '后台服务程序路径')}
                  className="text-ink-muted hover:text-ink"
                >
                  {copiedKey === 'svcBin' ? <Check className="w-3.5 h-3.5 text-emerald-500" /> : <Copy className="w-3.5 h-3.5" />}
                </button>
              )}
            </div>
            <div className="mt-1 font-mono text-[11.5px] text-ink truncate" title={serviceStatus.executablePath || '--'}>
              {serviceStatus.executablePath || '--'}
            </div>
          </div>

          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span>{isEn ? 'Standalone Desktop UI (RelayMesh-Node-UI)' : '独立桌面展示端 (RelayMesh-Node-UI)'}</span>
              {serviceStatus.uiBinaryPath && (
                <button
                  type="button"
                  onClick={() => handleCopy('uiBin', serviceStatus.uiBinaryPath, isEn ? 'UI path' : '桌面 UI 路径')}
                  className="text-ink-muted hover:text-ink"
                >
                  {copiedKey === 'uiBin' ? <Check className="w-3.5 h-3.5 text-emerald-500" /> : <Copy className="w-3.5 h-3.5" />}
                </button>
              )}
            </div>
            <div className="mt-1 font-mono text-[11.5px] text-ink truncate" title={serviceStatus.uiBinaryPath || '--'}>
              {serviceStatus.uiBinaryPath || '--'}
            </div>
          </div>
        </div>

        {!serviceStatus.serviceBinaryFound && (
          <div className="rounded-xl bg-rose-500/[0.09] border border-rose-500/30 px-3.5 py-2.5 text-[12px] text-rose-700 dark:text-rose-200">
            未在同级目录或系统 PATH 中找到独立后台程序 <code className="font-mono">relaymesh-node-service</code>。请使用桌面双程序套件或将其放置于本程序同目录后点击刷新。
          </div>
        )}
      </section>

      {/* Missing Config Warning */}
      {!hasRelayAddr && (
        <div className="rounded-xl bg-amber-500/[0.08] border border-amber-500/30 px-4 py-3 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-start gap-2.5">
            <AlertCircle className="w-4 h-4 text-amber-500 dark:text-amber-400 shrink-0 mt-0.5" />
            <div className="text-[12px] text-ink">
              <span className="font-semibold">尚未保存中继服务器地址：</span>
              <span className="text-ink-secondary">
                注册或启动后台系统服务前，请先在「连接配置」中完成中继地址与密钥保存。
              </span>
            </div>
          </div>
          <button
            type="button"
            onClick={() => onNavigate('config')}
            className="inline-flex items-center gap-1.5 h-7 px-3 rounded-lg text-[11.5px] font-medium bg-amber-500/15 hover:bg-amber-500/25 text-amber-800 dark:text-amber-200 border border-amber-500/30 transition-colors"
          >
            <SlidersHorizontal className="w-3 h-3" />
            前往连接配置
          </button>
        </div>
      )}

      {/* Mode A: OS System Background Service */}
      <section className="rounded-2xl bg-surface border border-line shadow-panel p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-start gap-3 min-w-0">
            <div
              className={`w-10 h-10 rounded-xl flex items-center justify-center shrink-0 border ${
                serviceStatus.running
                  ? 'bg-emerald-500/12 border-emerald-500/25 text-emerald-500 dark:text-emerald-400'
                  : 'bg-sky-500/10 border-sky-500/25 text-sky-500 dark:text-sky-400'
              }`}
            >
              <ShieldCheck className="w-5 h-5" />
            </div>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="px-2 py-0.5 rounded-md text-[10.5px] font-semibold bg-sky-500/12 text-sky-700 dark:text-sky-300 border border-sky-500/25">
                  {isEn ? 'Mode A · Recommended' : '模式 A · 推荐'}
                </span>
                <h2 className="text-[15px] font-semibold text-ink">
                  {isEn ? `Register OS Background Service · ${svcMeta.title}` : `注册为系统后台服务 · ${svcMeta.title}`}
                </h2>
              </div>
              <p className="text-[12px] text-ink-secondary mt-1 leading-relaxed">
                {isEn ? `Silent boot auto-start — stays online after closing UI. ${svcMeta.description}` : `开机静默自启、关闭本界面后持续在线。${svcMeta.description}`}
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <span
              className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11.5px] font-semibold border ${statusPill.cls}`}
            >
              <span className={`w-2 h-2 rounded-full ${statusPill.dot}`} />
              {statusPill.text}
            </span>
          </div>
        </div>

        {/* Windows UAC Elevation Note */}
        {svcMeta.isWindows && (
          <div className="rounded-xl bg-elevated/70 border border-line px-3.5 py-2.5 flex items-start gap-2.5 text-[12px]">
            {serviceStatus.elevated ? (
              <Shield className="w-4 h-4 text-emerald-500 dark:text-emerald-400 shrink-0 mt-0.5" />
            ) : (
              <ShieldAlert className="w-4 h-4 text-amber-500 dark:text-amber-400 shrink-0 mt-0.5" />
            )}
            <div className="text-ink-secondary leading-relaxed">
              <span className="font-medium text-ink">
                {serviceStatus.elevated
                  ? isEn
                    ? 'Administrator Privileges Active: '
                    : '当前已具备管理员权限：'
                  : isEn
                    ? 'Windows Elevation Note: '
                    : 'Windows 权限说明：'}
              </span>
              {serviceStatus.elevated
                ? isEn
                  ? 'Ready to install, start, stop, or uninstall the Windows Service (SCM) directly.'
                  : '可直接完成 Windows 系统服务 (SCM) 的注册、启动、停止与卸载。'
                : isEn
                  ? 'If not running as Administrator, Windows UAC will prompt for approval when installing the OS service.'
                  : '点击安装时如非管理员将自动弹出 Windows UAC 授权确认，授权后立即完成后台服务配置。'}
            </div>
          </div>
        )}

        {/* Service Details Metadata Grid */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2.5">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span className="inline-flex items-center gap-1">
                <HardDrive className="w-3.5 h-3.5" />
                {isEn ? 'Service Name' : '服务名称 (Service Name)'}
              </span>
              <span className="font-mono text-[10.5px] text-ink-secondary">
                {serviceStatus.autoStart ? (isEn ? 'Boot Auto-Start' : '开机自启已启用') : isEn ? 'Manual Start' : '手动启动'}
              </span>
            </div>
            <div className="mt-1 font-mono text-[12.5px] font-semibold text-ink truncate">
              {serviceStatus.serviceName || 'RelayMeshNodeService'}
            </div>
          </div>

          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2.5">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span className="inline-flex items-center gap-1">
                <FileCode2 className="w-3.5 h-3.5" />
                {isEn ? 'Config Path' : '配置文件路径 (Config Path)'}
              </span>
              {serviceStatus.configPath && (
                <button
                  type="button"
                  onClick={() => handleCopy('cfgPath', serviceStatus.configPath, isEn ? 'config path' : '配置文件路径')}
                  className="text-ink-muted hover:text-ink transition-colors"
                  title={isEn ? 'Copy config path' : '复制配置文件路径'}
                >
                  {copiedKey === 'cfgPath' ? (
                    <Check className="w-3.5 h-3.5 text-emerald-500" />
                  ) : (
                    <Copy className="w-3.5 h-3.5" />
                  )}
                </button>
              )}
            </div>
            <div
              className="mt-1 font-mono text-[11.5px] text-ink truncate"
              title={serviceStatus.configPath || '--'}
            >
              {serviceStatus.configPath || '--'}
            </div>
          </div>

          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2.5">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span className="inline-flex items-center gap-1">
                <FolderOpen className="w-3.5 h-3.5" />
                {isEn ? 'Executable Path' : '可执行程序路径 (Executable)'}
              </span>
              {serviceStatus.executablePath && (
                <button
                  type="button"
                  onClick={() => handleCopy('exePath', serviceStatus.executablePath, isEn ? 'executable path' : '程序路径')}
                  className="text-ink-muted hover:text-ink transition-colors"
                  title={isEn ? 'Copy executable path' : '复制可执行程序路径'}
                >
                  {copiedKey === 'exePath' ? (
                    <Check className="w-3.5 h-3.5 text-emerald-500" />
                  ) : (
                    <Copy className="w-3.5 h-3.5" />
                  )}
                </button>
              )}
            </div>
            <div
              className="mt-1 font-mono text-[11.5px] text-ink truncate"
              title={serviceStatus.executablePath || '--'}
            >
              {serviceStatus.executablePath || '--'}
            </div>
          </div>

          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2.5">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span className="inline-flex items-center gap-1">
                <Terminal className="w-3.5 h-3.5" />
                {isEn ? 'Service Log Path' : '服务日志路径 (Log Path)'}
              </span>
              {serviceStatus.logPath && (
                <button
                  type="button"
                  onClick={() => handleCopy('logPath', serviceStatus.logPath, isEn ? 'log path' : '服务日志路径')}
                  className="text-ink-muted hover:text-ink transition-colors"
                  title={isEn ? 'Copy log path' : '复制日志路径'}
                >
                  {copiedKey === 'logPath' ? (
                    <Check className="w-3.5 h-3.5 text-emerald-500" />
                  ) : (
                    <Copy className="w-3.5 h-3.5" />
                  )}
                </button>
              )}
            </div>
            <div
              className="mt-1 font-mono text-[11.5px] text-ink truncate"
              title={serviceStatus.logPath || '--'}
            >
              {serviceStatus.logPath || '--'}
            </div>
          </div>
        </div>

        {serviceStatus.detail && (
          <div className="text-[11.5px] text-ink-muted font-mono bg-elevated/40 border border-line rounded-lg px-3 py-2 break-all">
            {isEn ? `Status: ${serviceStatus.detail}` : `状态详情：${serviceStatus.detail}`}
          </div>
        )}

        {/* Service Action Buttons */}
        <div className="flex flex-wrap items-center gap-2 pt-1">
          <button
            type="button"
            disabled={anyBusy || !serviceStatus.supported}
            onClick={() => void onInstallService()}
            className="inline-flex items-center gap-1.5 h-9 px-4 rounded-xl text-[12.5px] font-semibold bg-emerald-500 hover:bg-emerald-400 text-slate-950 transition-colors disabled:opacity-45"
          >
            {busyAction === 'installService' ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Download className="w-3.5 h-3.5" />
            )}
            {isEn ? 'Install & Start Service' : '一键注册并启动服务'}
          </button>

          <button
            type="button"
            disabled={anyBusy || !serviceStatus.supported || !serviceStatus.installed || serviceStatus.running}
            onClick={() => void onStartService()}
            className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-xl text-[12.5px] font-medium bg-elevated hover:bg-subtle text-ink border border-line-strong transition-colors disabled:opacity-45"
          >
            {busyAction === 'startService' ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Play className="w-3.5 h-3.5 fill-current" />
            )}
            {isEn ? 'Start' : '启动服务'}
          </button>

          <button
            type="button"
            disabled={anyBusy || !serviceStatus.supported || !serviceStatus.running}
            onClick={() => void onStopService()}
            className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-xl text-[12.5px] font-medium bg-amber-500/10 hover:bg-amber-500/18 text-amber-700 dark:text-amber-300 border border-amber-500/25 transition-colors disabled:opacity-45"
          >
            {busyAction === 'stopService' ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Square className="w-3.5 h-3.5 fill-current" />
            )}
            {isEn ? 'Stop' : '停止服务'}
          </button>

          <button
            type="button"
            disabled={anyBusy || !serviceStatus.supported || !serviceStatus.installed}
            onClick={() => void onUninstallService()}
            className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-xl text-[12.5px] font-medium bg-rose-500/10 hover:bg-rose-500/18 text-rose-600 dark:text-rose-300 border border-rose-500/25 transition-colors disabled:opacity-45"
          >
            {busyAction === 'uninstallService' ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Trash2 className="w-3.5 h-3.5" />
            )}
            {isEn ? 'Uninstall' : '卸载服务'}
          </button>

          <button
            type="button"
            disabled={anyBusy}
            onClick={() => void onRefreshStatus()}
            className="ml-auto inline-flex items-center gap-1.5 h-9 px-3 rounded-xl text-[12px] font-medium text-ink-secondary hover:text-ink bg-elevated hover:bg-subtle border border-line transition-colors disabled:opacity-45"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${busyAction === 'refreshService' ? 'animate-spin' : ''}`} />
            {isEn ? 'Refresh' : '刷新状态'}
          </button>
        </div>
      </section>

      {/* Mode B: Standalone Detached Background Daemon (No Admin, Supports Interactive Desktop Capture!) */}
      <section className="rounded-2xl bg-surface border border-line shadow-panel p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-start gap-3 min-w-0 flex-1">
          <div
            className={`w-9 h-9 rounded-xl flex items-center justify-center shrink-0 border ${
              serviceStatus.standaloneRunning
                ? 'bg-emerald-500/12 border-emerald-500/25 text-emerald-500 dark:text-emerald-400'
                : 'bg-sky-500/10 border-sky-500/25 text-sky-500 dark:text-sky-400'
            }`}
          >
            <Play className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="px-2 py-0.5 rounded-md text-[10.5px] font-semibold bg-sky-500/12 text-sky-700 dark:text-sky-300 border border-sky-500/25">
                {isEn ? 'Mode B · No Admin · Interactive Screen Capture' : '模式 B · 免管理员 · 支持内置远程桌面抓屏'}
              </span>
              <h3 className="text-[13.5px] font-semibold text-ink">
                {isEn ? 'Standalone Background Daemon' : '独立后台进程模式'}
              </h3>
              {serviceStatus.standaloneRunning && (
                <span className="px-2 py-0.5 rounded-full text-[10.5px] font-mono bg-emerald-500/12 text-emerald-700 dark:text-emerald-300 border border-emerald-500/25">
                  {isEn ? `Running · PID ${serviceStatus.standalonePid}` : `运行中 · PID ${serviceStatus.standalonePid}`}
                </span>
              )}
            </div>
            <p className="text-[12px] text-ink-secondary mt-1 leading-relaxed">
              {isEn ? (
                <>
                  Spawns a detached windowless <code className="font-mono">relaymesh-node-service --background</code> inside the current desktop session — stays online when UI closes and fully supports Windows interactive remote desktop capture.
                </>
              ) : (
                <>
                  在当前用户桌面会话中以无窗口独立进程拉起 <code className="font-mono">relaymesh-node-service --background</code>，关闭本 UI 窗口后仍持续在线，且完整支持 Windows 实时桌面抓屏与键鼠远程控制。
                </>
              )}
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          {serviceStatus.standaloneRunning ? (
            <button
              type="button"
              disabled={anyBusy}
              onClick={() => void onStopStandalone()}
              className="inline-flex items-center gap-1.5 h-9 px-3.5 rounded-xl text-[12.5px] font-medium bg-rose-500/10 hover:bg-rose-500/18 text-rose-600 dark:text-rose-300 border border-rose-500/25 transition-colors disabled:opacity-45 whitespace-nowrap"
            >
              {busyAction === 'stopStandalone' ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
              ) : (
                <Square className="w-3.5 h-3.5 fill-current" />
              )}
              {isEn ? 'Stop Daemon' : '停止独立后台进程'}
            </button>
          ) : (
            <button
              type="button"
              disabled={anyBusy || !serviceStatus.serviceBinaryFound || serviceStatus.running}
              onClick={() => void onStartStandalone()}
              className="inline-flex items-center gap-1.5 h-9 px-4 rounded-xl text-[12.5px] font-semibold bg-sky-500 hover:bg-sky-400 text-slate-950 transition-colors disabled:opacity-45 whitespace-nowrap"
            >
              {busyAction === 'startStandalone' ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
              ) : (
                <Play className="w-3.5 h-3.5 fill-current" />
              )}
              {isEn ? 'Start Daemon' : '启动独立后台进程'}
            </button>
          )}
        </div>
      </section>

      {/* Mode C: User Login Auto-Start */}
      <section className="rounded-2xl bg-surface border border-line shadow-panel p-4 flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-start gap-3 min-w-0 flex-1">
          <div className="w-9 h-9 rounded-xl bg-indigo-500/10 border border-indigo-500/25 text-indigo-500 dark:text-indigo-400 flex items-center justify-center shrink-0">
            <UserCheck className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="px-2 py-0.5 rounded-md text-[10.5px] font-semibold bg-elevated text-ink-secondary border border-line">
                模式 C · 免管理员权限
              </span>
              <h3 className="text-[13.5px] font-semibold text-ink">当前用户登录自启</h3>
            </div>
            <p className="text-[12px] text-ink-secondary mt-1 leading-relaxed">
              无需 UAC / 管理员权限：当前账户登录桌面时自动启动独立的 <code className="font-mono">relaymesh-node-service --background</code>，适合个人电脑且支持内置远程桌面控制。
            </p>
          </div>
        </div>

        <div className="flex items-center gap-3 shrink-0">
          <span
            className={`text-[12px] font-medium ${
              serviceStatus.userAutoStart ? 'text-emerald-600 dark:text-emerald-400' : 'text-ink-muted'
            }`}
          >
            {busyAction === 'userAutoStart'
              ? '正在更新...'
              : serviceStatus.userAutoStart
                ? '已开启'
                : '未开启'}
          </span>
          <ToggleSwitch
            checked={serviceStatus.userAutoStart}
            disabled={anyBusy || !serviceStatus.supported}
            onChange={(enabled) => void onToggleUserAutoStart(enabled)}
            tone="emerald"
            ariaLabel="当前用户登录自启开关"
          />
        </div>
      </section>

      {/* Built-in Background Service Log Viewer */}
      <section className="rounded-2xl bg-surface border border-line shadow-panel overflow-hidden">
        <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Terminal className="w-4 h-4 text-sky-500 dark:text-sky-400" />
            <div>
              <h3 className="text-[13px] font-semibold text-ink">后台服务运行日志 (最近 120 行)</h3>
              <p className="text-[11px] text-ink-muted">
                直接读取无头后台守护进程落盘日志，无需打开 PowerShell / Terminal 即可核验运行状态
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={!serviceLogs.trim()}
              onClick={() => handleCopy('svcLogs', serviceLogs, '后台服务日志')}
              className="inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-[12px] font-medium text-ink-secondary hover:text-ink bg-elevated hover:bg-subtle border border-line transition-colors disabled:opacity-45"
            >
              {copiedKey === 'svcLogs' ? (
                <Check className="w-3.5 h-3.5 text-emerald-500" />
              ) : (
                <Copy className="w-3.5 h-3.5" />
              )}
              复制日志
            </button>
            <button
              type="button"
              disabled={loadingServiceLogs}
              onClick={() => void onRefreshServiceLogs(120)}
              className="inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-[12px] font-medium text-ink bg-elevated hover:bg-subtle border border-line-strong transition-colors disabled:opacity-50"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loadingServiceLogs ? 'animate-spin' : ''}`} />
              刷新日志
            </button>
          </div>
        </div>

        <pre
          ref={logBoxRef}
          className="h-[210px] overflow-auto bg-[#0a0d14] text-slate-200 px-4 py-3 font-mono text-[11.5px] leading-relaxed whitespace-pre-wrap break-all select-text"
        >
          {serviceLogs.trim()
            ? serviceLogs
            : '暂无后台服务日志输出。当注册并启动系统后台服务后，守护进程的握手、重连与运行状态将自动记录于此。'}
        </pre>
      </section>
    </div>
  );
};
