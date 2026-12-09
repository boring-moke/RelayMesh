import type {
  AgentConfig,
  AgentStats,
  AppService,
  BuildInfo,
  LogEntry,
  ServiceStatus,
} from '../types/agent';

export function formatBps(bps: number): string {
  if (!Number.isFinite(bps) || bps <= 0) return '0 B/s';
  const units = ['B/s', 'KB/s', 'MB/s', 'GB/s'];
  let v = bps;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${units[i]}`;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let v = bytes;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${units[i]}`;
}

export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0s';
  const s = Math.floor(seconds);
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  const rem = s % 60;
  if (d > 0) return `${d}d ${h}h ${m}m`;
  if (h > 0) return `${h}h ${m}m ${rem}s`;
  if (m > 0) return `${m}m ${rem}s`;
  return `${rem}s`;
}

export function formatTimestamp(ts: number): string {
  if (!ts) return '--:--:--';
  const ms = ts < 1e12 ? ts * 1000 : ts;
  const d = new Date(ms);
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const ss = String(d.getSeconds()).padStart(2, '0');
  return `${hh}:${mm}:${ss}`;
}

export function formatDateTime(ts: number): string {
  if (!ts) return '--';
  const ms = ts < 1e12 ? ts * 1000 : ts;
  const d = new Date(ms);
  const yyyy = d.getFullYear();
  const mon = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  return `${yyyy}-${mon}-${dd} ${formatTimestamp(ts)}`;
}

export function extractErrorMessage(err: unknown): string {
  if (typeof err === 'string') return err;
  if (err instanceof Error) return err.message;
  if (err && typeof err === 'object' && 'message' in err) {
    const msg = (err as { message?: unknown }).message;
    if (typeof msg === 'string') return msg;
  }
  return '操作执行失败，请检查配置或运行状态';
}

export async function copyToClipboard(text: string): Promise<boolean> {
  if (!text) return false;
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fallback below
  }
  try {
    const textarea = document.createElement('textarea');
    textarea.value = text;
    textarea.style.position = 'fixed';
    textarea.style.opacity = '0';
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(textarea);
    return ok;
  } catch {
    return false;
  }
}

export function formatShortFingerprint(fp: string): string {
  const clean = fp.trim();
  if (!clean) return '';
  if (clean.length <= 20) return clean;
  return `${clean.slice(0, 12)}…${clean.slice(-8)}`;
}

export function getEffectiveAppPolicies(
  configPolicies?: Record<string, boolean>,
  statsPolicies?: Record<string, boolean>,
): Record<string, boolean> {
  const hasConfig = configPolicies && Object.keys(configPolicies).length > 0;
  if (hasConfig) {
    return { ...(statsPolicies ?? {}), ...configPolicies };
  }
  return { ...(statsPolicies ?? {}), ...(configPolicies ?? {}) };
}

export function isAppAllowed(app: AppService, policies?: Record<string, boolean>): boolean {
  if (!app.enabled) return false;
  if (policies && Object.prototype.hasOwnProperty.call(policies, app.id)) {
    return Boolean(policies[app.id]);
  }
  return Boolean(app.defaultAllowed);
}

export function getRiskBadgeMeta(riskLevel: string): {
  label: string;
  toneClass: string;
  dotClass: string;
} {
  switch ((riskLevel || '').toLowerCase()) {
    case 'high':
      return {
        label: '高风险',
        toneClass: 'text-rose-700 dark:text-rose-300 bg-rose-500/12 border-rose-500/30',
        dotClass: 'bg-rose-500',
      };
    case 'medium':
      return {
        label: '中风险',
        toneClass: 'text-amber-700 dark:text-amber-300 bg-amber-500/12 border-amber-500/30',
        dotClass: 'bg-amber-500',
      };
    default:
      return {
        label: '低风险',
        toneClass: 'text-emerald-700 dark:text-emerald-300 bg-emerald-500/10 border-emerald-500/25',
        dotClass: 'bg-emerald-500',
      };
  }
}

export function getAccessModeMeta(app: AppService): {
  label: string;
  detail: string;
} {
  const ports =
    app.allowedPorts && app.allowedPorts.length > 0
      ? app.allowedPorts.join(', ')
      : app.targetPort && app.targetPort > 0
        ? String(app.targetPort)
        : '';

  switch (app.accessMode) {
    case 'egress_proxy':
      return {
        label: '公网出口代理',
        detail: '通过本机公网出口转发流量（受 Anti-SSRF 私网护栏保护）',
      };
    case 'builtin_remote_desktop':
      return {
        label: '内置远程桌面 + 本机隧道',
        detail: ports
          ? `免配置实时屏幕与键鼠流，可选直连本机 127.0.0.1 端口 ${ports}`
          : '免配置实时屏幕与键鼠远程控制流',
      };
    case 'builtin_remote_shell':
      return {
        label: '内置远程命令行 + 本机隧道',
        detail: ports
          ? `免配置远程终端执行，可选直连本机 127.0.0.1 端口 ${ports}`
          : '免配置交互式命令行控制流',
      };
    case 'loopback_tunnel':
      return {
        label: '仅本机回环隧道',
        detail: ports
          ? `仅允许访问 127.0.0.1 允许端口：${ports}`
          : '仅允许访问本机 127.0.0.1 回环服务',
      };
    case 'lan_tunnel':
      return {
        label: '预声明内网目标隧道',
        detail: `目标 ${app.targetHost || '127.0.0.1'}${ports ? ` · 允许端口 ${ports}` : ''}`,
      };
    default:
      return {
        label: app.accessMode || '自定义通道',
        detail: ports ? `允许端口：${ports}` : '按应用服务声明路由',
      };
  }
}

export function getTlsBadgeMeta(tlsMode: string): {
  label: string;
  shortLabel: string;
  toneClass: string;
  dotClass: string;
} {
  switch (tlsMode) {
    case 'pinned':
      return {
        label: 'TLS 1.3 指纹锁定',
        shortLabel: '指纹锁定',
        toneClass: 'text-emerald-600 dark:text-emerald-300 bg-emerald-500/10 border-emerald-500/25',
        dotClass: 'bg-emerald-500',
      };
    case 'insecure':
      return {
        label: 'TLS 1.3 自签名',
        shortLabel: '自签名',
        toneClass: 'text-amber-600 dark:text-amber-300 bg-amber-500/10 border-amber-500/25',
        dotClass: 'bg-amber-500',
      };
    default:
      return {
        label: 'TLS 1.3 系统 CA',
        shortLabel: '系统 CA',
        toneClass: 'text-sky-600 dark:text-sky-300 bg-sky-500/10 border-sky-500/25',
        dotClass: 'bg-sky-500',
      };
  }
}

export function getPlatformServiceMeta(platform: string, lang: 'en' | 'zh' = 'zh'): {
  title: string;
  shortTitle: string;
  description: string;
  elevationNote: string;
  isWindows: boolean;
} {
  const isEn = lang === 'en';
  switch (platform) {
    case 'windows-scm':
      return {
        title: isEn ? 'Windows System Service (SCM)' : 'Windows 系统服务 (SCM)',
        shortTitle: 'Windows SCM',
        description: isEn
          ? 'Register standalone relaymesh-node-service as a native Windows Service for silent boot auto-start even after closing UI or signing out.'
          : '注册独立 relaymesh-node-service 为 Windows 原生系统服务，开机无感自启，关闭桌面 UI 或注销用户后仍保持持续在线。',
        elevationNote: isEn
          ? 'A Windows UAC elevation prompt will appear automatically if you are not running as Administrator.'
          : '点击安装、启停或卸载系统服务时，若当前非管理员权限，将自动弹出 Windows UAC 授权确认窗口。',
        isWindows: true,
      };
    case 'macos-launchd':
      return {
        title: 'macOS LaunchAgent (launchd)',
        shortTitle: 'macOS launchd',
        description: isEn
          ? 'Register standalone relaymesh-node-service as a native macOS LaunchAgent daemon with silent auto-restart on login.'
          : '注册独立 relaymesh-node-service 为 macOS 原生 LaunchAgent 后台守护任务，登录系统后静默运行并在异常退出时自动拉起。',
        elevationNote: isEn
          ? 'Managed via user-level LaunchAgent without requiring root password.'
          : '当前平台通过用户级 LaunchAgent 管理后台服务，无需 root 密码即可完成注册与启停。',
        isWindows: false,
      };
    case 'linux-systemd':
      return {
        title: isEn ? 'Linux systemd Service' : 'Linux systemd 服务',
        shortTitle: 'Linux systemd',
        description: isEn
          ? 'Register standalone relaymesh-node-service as a systemd unit with boot persistence, auto-restart, and standard logs.'
          : '注册独立 relaymesh-node-service 为 systemd 后台守护单元，支持开机自启、自动重启与标准日志落盘。',
        elevationNote: isEn
          ? 'Uses systemd user unit when running non-root, prompting for authorization only if needed.'
          : '若系统以非 root 用户运行，将优先使用 systemd user 单元或在需要时提示授权。',
        isWindows: false,
      };
    default:
      return {
        title: isEn ? 'OS Background Service' : '系统后台服务',
        shortTitle: isEn ? 'Service' : '后台服务',
        description: isEn
          ? 'Register standalone relaymesh-node-service as a native OS background daemon on supported Windows / macOS / Linux platforms.'
          : '在受支持的 Windows / macOS / Linux 平台上支持将独立的 relaymesh-node-service 注册为原生操作系统后台守护进程。',
        elevationNote: isEn
          ? 'Direct OS service management is unavailable in this environment.'
          : '当前运行环境不支持直接操作系统服务管理器。',
        isWindows: false,
      };
  }
}

export function buildDiagnosticsBundle(params: {
  buildInfo: BuildInfo;
  stats: AgentStats;
  config: AgentConfig;
  serviceStatus: ServiceStatus;
  logs: LogEntry[];
  serviceLogs: string;
}): string {
  const { buildInfo, stats, config, serviceStatus, logs, serviceLogs } = params;
  const lines: string[] = [
    '=== RelayMesh Node UI & Service Diagnostics ===',
    `GeneratedAt: ${new Date().toISOString()}`,
    `Version: v${(buildInfo.version || stats.version || '2.0.0').replace(/^v/, '')} (commit=${buildInfo.commit || 'n/a'}, go=${buildInfo.goVersion || 'n/a'})`,
    `Platform: ${stats.os || buildInfo.os || 'unknown'}/${stats.arch || buildInfo.arch || 'unknown'} | Hostname: ${stats.hostname || 'unknown'}`,
    '',
    '--- Tunnel & Telemetry Status ---',
    `ServiceMode: ${serviceStatus.mode} | TunnelState: ${stats.state} | Connected: ${stats.connected}`,
    `NodeID: ${stats.nodeId || config.nodeId || '(auto)'}`,
    `NodeName: ${stats.nodeName || config.nodeName || ''}`,
    `Region: ${stats.region || config.region || ''}`,
    `RelayAddr: ${stats.relayAddr || config.relayAddr || '(unset)'}`,
    `RelayID: ${stats.relayId || '(none)'}`,
    `ExitIP: ${stats.exitIp || '(none)'}`,
    `TLSMode: ${stats.tlsMode} | CertFingerprint: ${stats.certFingerprint || config.pinnedSha256 || '(none)'}`,
    `AuthTokenConfigured: ${Boolean(config.authToken)}`,
    `AntiSSRF(ProtectPrivate): ${!config.allowPrivate}`,
    `BandwidthLimitKbps: ${config.bandwidthLimitKbps} | MaxConcurrentStreams: ${config.maxConcurrentStreams}`,
    `RTT: ${stats.rttMs} ms | ActiveStreams: ${stats.activeStreams} | TotalStreams: ${stats.totalStreams} | BlockedPrivate: ${stats.blockedStreams} | Reconnects: ${stats.reconnects}`,
    `Traffic: Rx=${formatBytes(stats.rxBytes)} (${formatBps(stats.rxBps)}), Tx=${formatBytes(stats.txBytes)} (${formatBps(stats.txBps)})`,
    `Uptime: ${formatDuration(stats.uptimeSec)}`,
    `AppCatalog: v${stats.catalogVersion ?? 0} (${(stats.appCatalog ?? []).length} apps) | AllowedApps: ${(stats.allowedApps ?? []).join(', ') || '(none)'}`,
    `LastError: ${stats.lastError || '(none)'}`,
    '',
    '--- Decoupled Background Service ---',
    `Platform: ${serviceStatus.platform} | Supported: ${serviceStatus.supported}`,
    `ServiceName: ${serviceStatus.serviceName}`,
    `Mode: ${serviceStatus.mode} | OSServiceInstalled: ${serviceStatus.installed} | OSServiceRunning: ${serviceStatus.running}`,
    `StandaloneRunning: ${serviceStatus.standaloneRunning} | StandalonePID: ${serviceStatus.standalonePid}`,
    `AutoStart: ${serviceStatus.autoStart} | UserAutoStart: ${serviceStatus.userAutoStart} | Elevated: ${serviceStatus.elevated}`,
    `ServiceBinaryFound: ${serviceStatus.serviceBinaryFound} | ServiceBinaryPath: ${serviceStatus.executablePath || '(none)'}`,
    `UIBinaryPath: ${serviceStatus.uiBinaryPath || '(none)'}`,
    `ConfigPath: ${serviceStatus.configPath || '(none)'}`,
    `LogPath: ${serviceStatus.logPath || '(none)'}`,
    `Detail: ${serviceStatus.detail || '(none)'}`,
    '',
    `--- Recent Telemetry Logs (${logs.length}) ---`,
  ];

  if (logs.length === 0) {
    lines.push('(no live runtime-state logs)');
  } else {
    for (const entry of logs.slice(-60)) {
      lines.push(`[${formatDateTime(entry.timestamp)}] [${entry.level.toUpperCase()}] ${entry.message}`);
    }
  }

  if (serviceLogs.trim()) {
    lines.push('', '--- Background Service Logs (Tail) ---', serviceLogs.trim());
  }

  return lines.join('\n');
}
