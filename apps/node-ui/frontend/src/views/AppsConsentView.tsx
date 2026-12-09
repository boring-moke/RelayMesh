import React, { useMemo, useState } from 'react';
import {
  Compass,
  Cpu,
  Database,
  FolderOpen,
  Globe,
  Monitor,
  Plug,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Terminal,
} from 'lucide-react';
import { ToggleSwitch } from '../components/ToggleSwitch';
import type { AgentConfig, AgentStats, AppService, ServiceStatus } from '../types/agent';

interface AppsConsentViewProps {
  config: AgentConfig;
  stats: AgentStats;
  serviceStatus: ServiceStatus;
  busyAction: string | null;
  onToggleAppPolicy: (appID: string, allowed: boolean) => Promise<void>;
}

type FilterKind = 'all' | 'builtin' | 'plugin';

function renderAppIcon(icon: string) {
  switch ((icon || '').toLowerCase()) {
    case 'globe':
      return <Globe className="w-4 h-4" />;
    case 'compass':
      return <Compass className="w-4 h-4" />;
    case 'monitor':
      return <Monitor className="w-4 h-4" />;
    case 'terminal':
      return <Terminal className="w-4 h-4" />;
    case 'database':
      return <Database className="w-4 h-4" />;
    case 'folder':
      return <FolderOpen className="w-4 h-4" />;
    case 'cpu':
      return <Cpu className="w-4 h-4" />;
    case 'server':
      return <Server className="w-4 h-4" />;
    default:
      return <Plug className="w-4 h-4" />;
  }
}

function getRiskBadge(risk: string) {
  switch ((risk || '').toLowerCase()) {
    case 'high':
      return {
        label: '高风险 · 默认关闭',
        cls: 'text-rose-700 dark:text-rose-300 bg-rose-500/12 border-rose-500/25',
      };
    case 'medium':
      return {
        label: '中风险',
        cls: 'text-amber-700 dark:text-amber-300 bg-amber-500/12 border-amber-500/25',
      };
    default:
      return {
        label: '低风险',
        cls: 'text-emerald-700 dark:text-emerald-300 bg-emerald-500/12 border-emerald-500/25',
      };
  }
}

function getAccessModeText(app: AppService): string {
  const ports =
    app.allowedPorts && app.allowedPorts.length > 0
      ? app.allowedPorts.join(' / ')
      : app.targetPort
        ? String(app.targetPort)
        : '';
  switch (app.accessMode) {
    case 'egress_proxy':
      return '公网出口代理（受 Anti-SSRF 保护）';
    case 'builtin_remote_desktop':
      return `内置实时桌面抓屏与键鼠控制${ports ? ` + 本机端口 ${ports}` : ''}`;
    case 'builtin_remote_shell':
      return `内置交互式远程命令行${ports ? ` + 本机端口 ${ports}` : ''}`;
    case 'loopback_tunnel':
      return `仅限本机回环 127.0.0.1:${ports || app.targetPort || '--'}`;
    case 'lan_tunnel':
      return `指定目标 ${app.targetHost || '127.0.0.1'}:${ports || app.targetPort || '--'}`;
    default:
      return app.accessMode || '应用隧道';
  }
}

export function resolveAppAllowed(
  app: AppService,
  configPolicies?: Record<string, boolean>,
  statsPolicies?: Record<string, boolean>,
): boolean {
  if (!app.enabled) return false;
  if (configPolicies && Object.prototype.hasOwnProperty.call(configPolicies, app.id)) {
    return Boolean(configPolicies[app.id]);
  }
  if (statsPolicies && Object.prototype.hasOwnProperty.call(statsPolicies, app.id)) {
    return Boolean(statsPolicies[app.id]);
  }
  return Boolean(app.defaultAllowed);
}

export const AppsConsentView: React.FC<AppsConsentViewProps> = ({
  config,
  stats,
  serviceStatus,
  busyAction,
  onToggleAppPolicy,
}) => {
  const [filter, setFilter] = useState<FilterKind>('all');

  const catalog = stats.appCatalog ?? [];
  const filteredApps = useMemo(() => {
    if (filter === 'builtin') return catalog.filter((a) => a.source === 'builtin');
    if (filter === 'plugin') return catalog.filter((a) => a.source !== 'builtin');
    return catalog;
  }, [catalog, filter]);

  const builtinCount = useMemo(
    () => catalog.filter((a) => a.source === 'builtin').length,
    [catalog],
  );
  const pluginCount = catalog.length - builtinCount;
  const allowedCount = useMemo(
    () =>
      catalog.filter((a) => resolveAppAllowed(a, config.appPolicies, stats.appPolicies)).length,
    [catalog, config.appPolicies, stats.appPolicies],
  );

  return (
    <div className="space-y-4 pb-6">
      {/* Header Explanation & Catalog Sync Summary */}
      <section className="rounded-2xl bg-surface border border-line shadow-panel p-4 space-y-3">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-start gap-3 min-w-0">
            <div className="w-10 h-10 rounded-xl bg-sky-500/12 border border-sky-500/25 text-sky-500 dark:text-sky-400 flex items-center justify-center shrink-0">
              <ShieldCheck className="w-5 h-5" />
            </div>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-[15px] font-semibold text-ink">应用服务连接授权中心</h2>
                <span className="px-2 py-0.5 rounded-full text-[11px] font-mono bg-elevated border border-line text-ink-secondary">
                  服务端列表 v{stats.catalogVersion || 1}
                </span>
                <span className="px-2 py-0.5 rounded-full text-[11px] font-medium bg-emerald-500/12 text-emerald-700 dark:text-emerald-300 border border-emerald-500/25">
                  本机已授权 {allowedCount} / {catalog.length} 项
                </span>
              </div>
              <p className="text-[12px] text-ink-secondary mt-1 leading-relaxed">
                以下应用服务列表由总控端注册并经中继实时下发（含官方内置与插件扩展）。本机拥有最终授权决定权：高风险的「内置远程桌面控制」与「内置远程命令行控制」为两个独立应用，默认均关闭；开关即时热生效，无需断线重连。
              </p>
            </div>
          </div>
        </div>

        {/* Filter Bar */}
        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <div className="inline-flex items-center p-0.5 rounded-xl bg-elevated border border-line gap-0.5">
            {(
              [
                { id: 'all', label: `全部应用 (${catalog.length})` },
                { id: 'builtin', label: `官方内置 (${builtinCount})` },
                { id: 'plugin', label: `总控扩展插件 (${pluginCount})` },
              ] as Array<{ id: FilterKind; label: string }>
            ).map((item) => (
              <button
                key={item.id}
                type="button"
                onClick={() => setFilter(item.id)}
                className={`h-7 px-3 rounded-lg text-[12px] font-medium transition-colors whitespace-nowrap ${
                  filter === item.id
                    ? 'bg-surface text-ink border border-line shadow-sm'
                    : 'text-ink-secondary hover:text-ink border border-transparent'
                }`}
              >
                {item.label}
              </button>
            ))}
          </div>

          <div className="text-[11.5px] text-ink-muted font-mono">
            {serviceStatus.running || serviceStatus.standaloneRunning
              ? '独立后台服务运行中 · 切换开关 1 秒内热生效'
              : '修改将保存至配置，下次启动后台服务自动生效'}
          </div>
        </div>
      </section>

      {/* Application Cards */}
      {filteredApps.length === 0 ? (
        <div className="rounded-2xl bg-surface border border-line p-8 text-center text-[13px] text-ink-muted">
          当前分类下暂无应用服务。总控端在「多应用中心」新增或导入插件并同步至中继服务端后，将自动实时推送到此列表。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3">
          {filteredApps.map((app) => {
            const allowed = resolveAppAllowed(app, config.appPolicies, stats.appPolicies);
            const risk = getRiskBadge(app.riskLevel);
            const isToggling = busyAction === `policy:${app.id}`;
            const isRemoteDesktop = app.id === 'builtin-remote-desktop';

            return (
              <div
                key={app.id}
                className={`rounded-2xl bg-surface border shadow-panel p-4 transition-colors ${
                  !app.enabled
                    ? 'border-line opacity-65'
                    : allowed
                      ? 'border-emerald-500/30'
                      : 'border-line'
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-4">
                  <div className="flex items-start gap-3 min-w-0 flex-1">
                    <div
                      className={`w-10 h-10 rounded-xl flex items-center justify-center shrink-0 border ${
                        allowed
                          ? 'bg-emerald-500/12 border-emerald-500/25 text-emerald-500 dark:text-emerald-400'
                          : 'bg-elevated border-line text-ink-muted'
                      }`}
                    >
                      {renderAppIcon(app.icon)}
                    </div>

                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-[14px] font-semibold text-ink">{app.name}</h3>
                        <span className="font-mono text-[10.5px] px-1.5 py-0.5 rounded bg-elevated border border-line text-ink-muted">
                          {app.id}
                        </span>
                        <span
                          className={`px-2 py-0.5 rounded-full text-[10.5px] font-medium border ${
                            app.source === 'builtin'
                              ? 'text-sky-700 dark:text-sky-300 bg-sky-500/10 border-sky-500/25'
                              : 'text-indigo-700 dark:text-indigo-300 bg-indigo-500/10 border-indigo-500/25'
                          }`}
                        >
                          {app.source === 'builtin' ? '官方内置' : '总控插件'}
                        </span>
                        <span
                          className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10.5px] font-medium border ${risk.cls}`}
                        >
                          {app.riskLevel === 'high' ? (
                            <ShieldAlert className="w-3 h-3" />
                          ) : (
                            <Shield className="w-3 h-3" />
                          )}
                          {risk.label}
                        </span>
                        {!app.enabled && (
                          <span className="px-2 py-0.5 rounded-full text-[10.5px] font-medium bg-slate-500/15 text-ink-muted border border-line">
                            总控端已禁用
                          </span>
                        )}
                      </div>

                      <p className="text-[12px] text-ink-secondary mt-1.5 leading-relaxed">
                        {app.description || '由总控端注册的应用服务插件。'}
                      </p>

                      <div className="mt-2 flex flex-wrap items-center gap-2 text-[11px] font-mono text-ink-muted">
                        <span className="px-2 py-0.5 rounded-md bg-elevated/80 border border-line">
                          通道能力：{getAccessModeText(app)}
                        </span>
                        {app.protocolHint && (
                          <span className="px-2 py-0.5 rounded-md bg-elevated/80 border border-line">
                            协议：{app.protocolHint}
                          </span>
                        )}
                      </div>

                      {isRemoteDesktop && (
                        <div className="mt-2.5 rounded-lg bg-amber-500/[0.08] border border-amber-500/25 px-3 py-1.5 text-[11.5px] text-amber-800 dark:text-amber-200">
                          提示：在 Windows 上使用「免管理员独立后台进程」或「用户登录自启」模式可支持免配置实时桌面抓屏与键鼠控制；系统服务 (Session 0) 模式请配合系统 RDP (3389) 直连使用。
                        </div>
                      )}
                    </div>
                  </div>

                  {/* Consent Toggle */}
                  <div className="flex items-center gap-3 shrink-0 pt-1">
                    <span
                      className={`text-[12px] font-semibold whitespace-nowrap ${
                        !app.enabled
                          ? 'text-ink-muted'
                          : allowed
                            ? 'text-emerald-600 dark:text-emerald-400'
                            : 'text-ink-muted'
                      }`}
                    >
                      {isToggling
                        ? '同步中...'
                        : !app.enabled
                          ? '已禁用'
                          : allowed
                            ? '允许连接'
                            : '已拒绝'}
                    </span>
                    <ToggleSwitch
                      checked={allowed}
                      disabled={!app.enabled || Boolean(busyAction)}
                      onChange={(next) => void onToggleAppPolicy(app.id, next)}
                      tone={app.riskLevel === 'high' ? 'amber' : 'emerald'}
                      ariaLabel={`允许 ${app.name} 连接开关`}
                    />
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
