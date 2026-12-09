import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  AppWindow,
  ArrowDown,
  ArrowUp,
  Check,
  ChevronDown,
  Copy,
  ExternalLink,
  Focus,
  Gauge,
  Globe,
  Loader2,
  Maximize2,
  Minimize2,
  Monitor,
  Play,
  Plug,
  PowerOff,
  Puzzle,
  RefreshCw,
  Save,
  Send,
  ShieldAlert,
  ShieldCheck,
  Square,
  Tag,
  Terminal,
  Unplug,
  X,
} from 'lucide-react';
import { api } from '../api/bridge';
import { checkNodeAppAllowed, useRelay } from '../store/RelayContext';
import type { ChannelTestResult, StreamLogEntry } from '../types/relaymesh';
import {
  copyToClipboard,
  displayNodeName,
  formatBps,
  formatBytes,
  formatRelativeUptime,
  formatTimestamp,
  getCountryCode,
  getRttTone,
} from '../utils/format';
import { Sparkline } from './Sparkline';

const PRESET_TEST_URLS = [
  'https://api.ip.sb/ip',
  'https://api.ip.sb/geoip',
  'https://ipinfo.io/json',
];

export const ChannelDrawer: React.FC = () => {
  const {
    selectedNodeId,
    setSelectedNodeId,
    nodes,
    stats,
    apps,
    catalogState,
    instances,
    extensions,
    streamLogs,
    toast,
    upsertNodeLocal,
    launchDefaultBrowser,
    launchApp,
    openRemoteDesktop,
    openRemoteShell,
    openAppTunnel,
    refreshInstances,
  } = useRelay();

  const node = useMemo(
    () => (selectedNodeId ? nodes.find((n) => n.id === selectedNodeId) ?? null : null),
    [nodes, selectedNodeId],
  );

  const [expanded, setExpanded] = useState(false);
  const [appMenuOpen, setAppMenuOpen] = useState(false);
  const [browserStartUrl, setBrowserStartUrl] = useState('https://ip.sb');
  const appMenuRef = useRef<HTMLDivElement | null>(null);

  // Inline editable fields synced when switching nodes
  const [alias, setAlias] = useState('');
  const [group, setGroup] = useState('');
  const [tags, setTags] = useState<string[]>([]);
  const [newTag, setNewTag] = useState('');
  const [notes, setNotes] = useState('');
  const [bwLimit, setBwLimit] = useState(0);
  const [preferredPort, setPreferredPort] = useState('');
  const [savingMeta, setSavingMeta] = useState(false);

  // Diagnostics state
  const [probing, setProbing] = useState(false);
  const [testUrl, setTestUrl] = useState('https://api.ip.sb/ip');
  const [testingHttp, setTestingHttp] = useState(false);
  const [testResult, setTestResult] = useState<ChannelTestResult | null>(null);

  // Node stream logs
  const [nodeStreams, setNodeStreams] = useState<StreamLogEntry[]>([]);
  const [loadingStreams, setLoadingStreams] = useState(false);

  // Extension action execution state
  const [runningAction, setRunningAction] = useState<string | null>(null);
  const [actionOutput, setActionOutput] = useState<{
    label: string;
    data: Record<string, unknown>;
  } | null>(null);

  // Close app dropdown on outside click and support Escape key to close drawer
  useEffect(() => {
    const onDocClick = (e: MouseEvent) => {
      if (appMenuRef.current && !appMenuRef.current.contains(e.target as Node)) {
        setAppMenuOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && selectedNodeId) {
        setSelectedNodeId(null);
      }
    };
    document.addEventListener('mousedown', onDocClick);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onDocClick);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [selectedNodeId, setSelectedNodeId]);

  // Sync form state whenever selectedNodeId changes
  useEffect(() => {
    if (!node) return;
    setAlias(node.alias || '');
    setGroup(node.group || '默认分组');
    setTags(node.tags ? [...node.tags] : []);
    setNotes(node.notes || '');
    setBwLimit(node.bandwidthLimitKbps || 0);
    setPreferredPort('');
    setTestResult(null);
    setActionOutput(null);

    let active = true;
    setLoadingStreams(true);
    api
      .getNodeStreamLogs(node.id, 60)
      .then((logs) => {
        if (active) setNodeStreams(logs);
      })
      .catch(() => {
        if (active) setNodeStreams([]);
      })
      .finally(() => {
        if (active) setLoadingStreams(false);
      });

    return () => {
      active = false;
    };
    // Only reset editor inputs when switching to a different node ID
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedNodeId]);

  // Merge live incoming stream logs for this node
  const mergedStreams = useMemo(() => {
    if (!node) return [];
    const seen = new Set<number>();
    const combined: StreamLogEntry[] = [];
    for (const s of streamLogs) {
      if (s.nodeId === node.id && !seen.has(s.streamId)) {
        seen.add(s.streamId);
        combined.push(s);
      }
    }
    for (const s of nodeStreams) {
      if (!seen.has(s.streamId)) {
        seen.add(s.streamId);
        combined.push(s);
      }
    }
    return combined.slice(0, 60);
  }, [node, streamLogs, nodeStreams]);

  const boundInstances = useMemo(
    () => (node ? instances.filter((i) => i.nodeId === node.id && i.status === 'running') : []),
    [instances, node],
  );

  const extActions = useMemo(() => {
    const list: Array<{
      extId: string;
      extName: string;
      actionId: string;
      label: string;
      description?: string;
      kind?: string;
    }> = [];
    extensions
      .filter((ext) => ext.enabled && Array.isArray(ext.nodeActions))
      .forEach((ext) => {
        ext.nodeActions?.forEach((a) => {
          list.push({
            extId: ext.id,
            extName: ext.name,
            actionId: a.id,
            label: a.label,
            description: a.description,
            kind: a.kind,
          });
        });
      });
    return list;
  }, [extensions]);

  if (!node) return null;

  const rttTone = getRttTone(node.rttMs, node.status);
  const unifiedPort = stats.unifiedProxyPort || 1080;
  const unifiedUri = `socks5h://${node.id}:relaymesh@127.0.0.1:${unifiedPort}`;
  const socksUri = node.localPort > 0 ? `socks5h://127.0.0.1:${node.localPort}` : '';
  const httpUri = node.localPort > 0 ? `http://127.0.0.1:${node.localPort}` : '';
  const agentVerLabel = node.agentVersion ? `v${node.agentVersion.replace(/^v/, '')}` : '';

  const handleCopy = async (value: string, label: string) => {
    const ok = await copyToClipboard(value);
    if (ok) toast('success', `已复制 ${label}`, value);
  };

  const handleToggleKillSwitch = async () => {
    try {
      const next = !node.killSwitch;
      const updated = await api.updateChannelConfig({
        nodeId: node.id,
        killSwitch: next,
      });
      upsertNodeLocal(updated);
      toast(
        next ? 'warning' : 'success',
        next ? '已开启单通道 Kill Switch 熔断' : '已解除单通道熔断',
        displayNodeName(updated),
      );
    } catch (err) {
      toast('error', '切换熔断状态失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleSaveMeta = async () => {
    setSavingMeta(true);
    try {
      const updated = await api.updateChannelConfig({
        nodeId: node.id,
        alias: alias.trim(),
        group: group.trim() || '默认分组',
        tags,
        notes,
        bandwidthLimitKbps: Math.max(0, Number(bwLimit) || 0),
      });
      upsertNodeLocal(updated);
      toast('success', '通道配置已保存', displayNodeName(updated));
    } catch (err) {
      toast('error', '保存配置失败', err instanceof Error ? err.message : String(err));
    } finally {
      setSavingMeta(false);
    }
  };

  const handleAllocatePort = async () => {
    try {
      const pref = preferredPort.trim() ? parseInt(preferredPort.trim(), 10) : 0;
      const port = await api.allocateNodePort(node.id, Number.isFinite(pref) ? pref : 0);
      upsertNodeLocal({ ...node, localPort: port });
      setPreferredPort('');
      toast('success', '专属本地端口已绑定', `127.0.0.1:${port}`);
    } catch (err) {
      toast('error', '分配端口失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleReleasePort = async () => {
    try {
      await api.releaseNodePort(node.id);
      upsertNodeLocal({ ...node, localPort: 0 });
      toast('info', '已释放专属本地端口', displayNodeName(node));
    } catch (err) {
      toast('error', '释放端口失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleProbeRtt = async () => {
    setProbing(true);
    try {
      const rtt = await api.probeNodeLatency(node.id);
      upsertNodeLocal({ ...node, rttMs: rtt });
      toast('success', 'RTT 延迟探针完成', `${displayNodeName(node)} · ${rtt} ms`);
    } catch (err) {
      toast('error', '探针探测失败', err instanceof Error ? err.message : String(err));
    } finally {
      setProbing(false);
    }
  };

  const handleTestHttp = async () => {
    if (!testUrl.trim()) return;
    setTestingHttp(true);
    try {
      const res = await api.testChannelHTTP(node.id, testUrl.trim());
      setTestResult(res);
      if (res.ok) {
        toast('success', `HTTP 出口测试通过 (${res.statusCode})`, `耗时 ${res.latencyMs} ms`);
      } else {
        toast('warning', 'HTTP 出口测试异常', res.error || `HTTP ${res.statusCode}`);
      }
    } catch (err) {
      setTestResult({
        ok: false,
        statusCode: 0,
        latencyMs: 0,
        bodyPreview: '',
        error: err instanceof Error ? err.message : String(err),
        targetUrl: testUrl,
      });
    } finally {
      setTestingHttp(false);
    }
  };

  const handleDisconnect = async () => {
    try {
      await api.disconnectNode(node.id);
      toast('warning', '已断开远端节点隧道', displayNodeName(node));
    } catch (err) {
      toast('error', '断开失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleTriggerExtAction = async (extId: string, actionId: string, label: string) => {
    const key = `${extId}:${actionId}`;
    setRunningAction(key);
    try {
      const data = await api.triggerNodeExtensionAction(extId, actionId, node.id);
      setActionOutput({ label, data });
      toast('success', `扩展动作「${label}」执行完成`);
    } catch (err) {
      toast('error', '扩展动作执行失败', err instanceof Error ? err.message : String(err));
    } finally {
      setRunningAction(null);
    }
  };

  const addTag = () => {
    const clean = newTag.trim();
    if (!clean || tags.includes(clean)) return;
    setTags((prev) => [...prev, clean]);
    setNewTag('');
  };

  return (
    <div className="fixed inset-0 z-50 flex justify-end pointer-events-none">
      {/* Subtle backdrop */}
      <div
        onClick={() => setSelectedNodeId(null)}
        className="absolute inset-0 bg-black/45 glass-surface pointer-events-auto transition-opacity"
      />

      {/* Slide-over Dedicated Channel Console */}
      <aside
        className={`relative pointer-events-auto animate-drawer-in h-full bg-surface border-l border-line-strong shadow-drawer flex flex-col transition-[width] duration-200 ${
          expanded ? 'w-[960px] max-w-[94vw]' : 'w-[650px] max-w-[92vw]'
        }`}
      >
        {/* Header Bar */}
        <div className="px-5 py-4 border-b border-line bg-sidebar/90 shrink-0">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2 flex-wrap">
                <span
                  className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[11px] font-medium border ${
                    node.status === 'online'
                      ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25'
                      : node.status === 'degraded'
                        ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400 border-amber-500/25'
                        : 'bg-rose-500/15 text-rose-600 dark:text-rose-400 border-rose-500/25'
                  }`}
                >
                  <span
                    className={`w-1.5 h-1.5 rounded-full ${
                      node.status === 'online'
                        ? 'bg-emerald-400 animate-pulse'
                        : node.status === 'degraded'
                          ? 'bg-amber-400'
                          : 'bg-rose-500'
                    }`}
                  />
                  {node.status === 'online' ? '在线运行' : node.status === 'degraded' ? '波动降级' : '已离线'}
                </span>

                <span className="px-1.5 py-0.5 rounded text-[10.5px] font-mono bg-elevated border border-line text-ink-secondary">
                  {node.os}/{node.arch}
                </span>

                {agentVerLabel && (
                  <span className="px-1.5 py-0.5 rounded text-[10.5px] font-mono bg-sky-500/10 border border-sky-500/20 text-sky-600 dark:text-sky-400">
                    Agent {agentVerLabel}
                  </span>
                )}

                <span className="text-[11px] font-mono text-ink-muted">{node.id}</span>
              </div>

              {/* Inline editable alias */}
              <div className="mt-2 flex items-center gap-2">
                <input
                  value={alias}
                  onChange={(e) => setAlias(e.target.value)}
                  onBlur={() => {
                    if (alias.trim() !== (node.alias || '').trim()) {
                      void handleSaveMeta();
                    }
                  }}
                  placeholder={node.name}
                  className="text-[17px] font-semibold text-ink bg-transparent hover:bg-elevated/70 focus:bg-elevated px-1.5 -ml-1.5 py-0.5 rounded-md outline-none focus:ring-1 focus:ring-sky-400/60 w-full max-w-[380px] transition-colors"
                />
              </div>

              {/* Identity Metadata Row */}
              <div className="mt-1.5 flex items-center gap-2.5 flex-wrap text-[12px] text-ink-secondary">
                <button
                  onClick={() => node.exitIp && handleCopy(node.exitIp, '出口 IP')}
                  className="inline-flex items-center gap-1.5 font-mono text-ink hover:text-sky-500 dark:hover:text-sky-400 transition-colors"
                  title="点击复制出口 IP"
                >
                  <span className="px-1.5 py-0.5 rounded bg-elevated border border-line text-[10px] font-semibold">
                    {getCountryCode(node.country)}
                  </span>
                  {node.exitIp || '探测中...'}
                  {node.exitIp && <Copy className="w-3 h-3 opacity-60" />}
                </button>
                <span className="text-ink-muted">·</span>
                <span>
                  {node.city || node.country || '未知区域'}
                  {node.isp ? ` (${node.isp})` : ''}
                </span>
                <span className="text-ink-muted">·</span>
                <span className="font-mono text-[11px] text-ink-muted">
                  {node.hostname ? `${node.hostname} · ` : ''}在线 {formatRelativeUptime(node.connectedAt)}
                </span>
              </div>
            </div>

            {/* Drawer Window Controls */}
            <div className="flex items-center gap-1 shrink-0">
              <button
                onClick={() => setExpanded((e) => !e)}
                title={expanded ? '收起为侧栏模式' : '展开为宽屏管理窗口'}
                className="p-1.5 rounded-lg text-ink-secondary hover:text-ink hover:bg-elevated transition-colors"
              >
                {expanded ? <Minimize2 className="w-4 h-4" /> : <Maximize2 className="w-4 h-4" />}
              </button>
              <button
                onClick={() => setSelectedNodeId(null)}
                title="关闭管理面板 (ESC)"
                className="p-1.5 rounded-lg text-ink-secondary hover:text-ink hover:bg-elevated transition-colors"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
          </div>

          {/* Primary Action Strip with Custom Start URL */}
          <div className="mt-3.5 space-y-2">
            <div className="flex items-center gap-2 flex-wrap">
              <div className="flex items-center flex-1 min-w-[260px] rounded-lg border border-line-strong bg-canvas overflow-hidden focus-within:border-sky-400 transition-colors">
                <input
                  value={browserStartUrl}
                  onChange={(e) => setBrowserStartUrl(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && node.status !== 'offline') {
                      void launchDefaultBrowser(node.id, browserStartUrl.trim() || 'https://ip.sb');
                    }
                  }}
                  placeholder="https://ip.sb"
                  title="隔离浏览器默认打开 URL"
                  className="flex-1 min-w-[120px] px-2.5 py-1.5 bg-transparent font-mono text-[11.5px] text-ink placeholder:text-ink-muted outline-none"
                />
                <button
                  onClick={() =>
                    void launchDefaultBrowser(node.id, browserStartUrl.trim() || 'https://ip.sb')
                  }
                  disabled={node.status === 'offline'}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] whitespace-nowrap shrink-0 disabled:opacity-40 transition-colors"
                >
                  <Globe className="w-3.5 h-3.5" />
                  启动隔离浏览器
                </button>
              </div>

              {/* Launch Any Registered App Dropdown */}
              <div className="relative" ref={appMenuRef}>
                <button
                  onClick={() => setAppMenuOpen((o) => !o)}
                  disabled={node.status === 'offline'}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-elevated hover:bg-subtle text-ink border border-line-strong text-[12px] font-medium whitespace-nowrap disabled:opacity-40 transition-colors"
                >
                  <Play className="w-3.5 h-3.5 text-sky-400" />
                  其他应用
                  <ChevronDown className="w-3.5 h-3.5 opacity-70" />
                </button>

                {appMenuOpen && (
                  <div className="absolute right-0 mt-1.5 w-64 rounded-xl bg-surface border border-line-strong shadow-panel py-1.5 z-30 animate-modal-in">
                    <div className="px-3 py-1 text-[10px] font-medium text-ink-muted uppercase tracking-wider">
                      选择要绑定到当前通道的应用
                    </div>
                    {apps.length === 0 ? (
                      <div className="px-3 py-3 text-[11px] text-ink-muted">暂无已注册应用模板</div>
                    ) : (
                      apps.map((app) => (
                        <button
                          key={app.id}
                          onClick={() => {
                            setAppMenuOpen(false);
                            void launchApp(
                              app.id,
                              node.id,
                              app.adapterMode === 'browser'
                                ? browserStartUrl.trim() || app.browserOptions?.startUrl || 'https://ip.sb'
                                : '',
                            );
                          }}
                          className="w-full text-left px-3 py-2 hover:bg-elevated flex items-center gap-2.5 transition-colors"
                        >
                          <Terminal className="w-3.5 h-3.5 text-sky-400 shrink-0" />
                          <div className="min-w-0 flex-1">
                            <div className="text-[12px] font-medium text-ink truncate">{app.name}</div>
                            <div className="text-[10px] text-ink-muted truncate">
                              模式: {app.adapterMode}
                            </div>
                          </div>
                        </button>
                      ))
                    )}
                  </div>
                )}
              </div>
            </div>

            <div className="flex items-center gap-2 flex-wrap">
              {/* Kill Switch Toggle */}
              <button
                onClick={handleToggleKillSwitch}
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-[12px] font-medium transition-colors ${
                  node.killSwitch
                    ? 'bg-rose-500/20 text-rose-600 dark:text-rose-300 border-rose-500/40 hover:bg-rose-500/30'
                    : 'bg-elevated hover:bg-subtle text-ink-secondary border-line hover:text-ink'
                }`}
              >
                {node.killSwitch ? (
                  <ShieldAlert className="w-3.5 h-3.5 text-rose-400" />
                ) : (
                  <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" />
                )}
                {node.killSwitch ? 'Kill Switch 已熔断' : 'Kill Switch 防泄露'}
              </button>

              <button
                onClick={handleDisconnect}
                disabled={node.status === 'offline'}
                className="ml-auto inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg text-[12px] text-rose-500 dark:text-rose-400 hover:bg-rose-500/10 border border-transparent hover:border-rose-500/25 disabled:opacity-40 transition-colors"
                title="断开此远端节点连接"
              >
                <PowerOff className="w-3.5 h-3.5" />
                断开节点
              </button>
            </div>

            {/* Per-Node Remote Application Services & Consent Panel */}
            {catalogState.apps.filter((a) => a.enabled).length > 0 && (
              <div className="mt-3 rounded-xl bg-elevated/55 border border-line p-3 space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[11.5px] font-semibold text-ink">远端已授权应用服务连接</span>
                  <span className="text-[10.5px] font-mono text-ink-muted">由远端节点独立授权</span>
                </div>
                <div className="space-y-1.5">
                  {catalogState.apps
                    .filter((a) => a.enabled)
                    .map((svc) => {
                      const allowed = checkNodeAppAllowed(node, svc);
                      const disabled = node.status === 'offline' || !allowed;
                      return (
                        <div
                          key={svc.id}
                          className="rounded-lg bg-surface border border-line px-2.5 py-2 flex items-center justify-between gap-2"
                        >
                          <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                              <span
                                className={`w-1.5 h-1.5 rounded-full shrink-0 ${
                                  allowed ? 'bg-emerald-400' : 'bg-slate-400 dark:bg-slate-500'
                                }`}
                              />
                              <span className="text-[12px] font-medium text-ink truncate">{svc.name}</span>
                              <span
                                className={`px-1.5 py-0 rounded text-[10px] border whitespace-nowrap ${
                                  allowed
                                    ? 'bg-emerald-500/12 text-emerald-700 dark:text-emerald-300 border-emerald-500/25'
                                    : 'bg-elevated text-ink-muted border-line'
                                }`}
                              >
                                {allowed ? '已授权' : '未授权'}
                              </span>
                            </div>
                          </div>

                          <div className="flex items-center gap-1 shrink-0">
                            {svc.id === 'builtin-remote-desktop' ? (
                              <>
                                <button
                                  type="button"
                                  disabled={disabled}
                                  onClick={() => void openRemoteDesktop(node.id)}
                                  className="h-7 px-2.5 rounded-md bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-300 border border-sky-500/30 text-[11px] font-medium inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-35"
                                >
                                  <Monitor className="w-3 h-3" />
                                  内置桌面
                                </button>
                                <button
                                  type="button"
                                  disabled={disabled}
                                  onClick={() => void openAppTunnel(node.id, svc.id, 3389, true)}
                                  className="h-7 px-2 rounded-md bg-elevated hover:bg-subtle text-ink-secondary border border-line text-[11px] whitespace-nowrap disabled:opacity-35"
                                  title="建立系统 RDP (3389) 直连隧道"
                                >
                                  RDP
                                </button>
                              </>
                            ) : svc.id === 'builtin-remote-shell' ? (
                              <>
                                <button
                                  type="button"
                                  disabled={disabled}
                                  onClick={() => void openRemoteShell(node.id)}
                                  className="h-7 px-2.5 rounded-md bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-700 dark:text-emerald-300 border border-emerald-500/30 text-[11px] font-medium inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-35"
                                >
                                  <Terminal className="w-3 h-3" />
                                  内置终端
                                </button>
                                <button
                                  type="button"
                                  disabled={disabled}
                                  onClick={() => void openAppTunnel(node.id, svc.id, 22, false)}
                                  className="h-7 px-2 rounded-md bg-elevated hover:bg-subtle text-ink-secondary border border-line text-[11px] whitespace-nowrap disabled:opacity-35"
                                  title="建立 SSH (22) 端口隧道"
                                >
                                  SSH
                                </button>
                              </>
                            ) : svc.id === 'builtin-browser' ? (
                              <button
                                type="button"
                                disabled={disabled}
                                onClick={() => void launchDefaultBrowser(node.id, browserStartUrl)}
                                className="h-7 px-2.5 rounded-md bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-300 border border-sky-500/30 text-[11px] font-medium inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-35"
                              >
                                <Globe className="w-3 h-3" />
                                打开
                              </button>
                            ) : svc.accessMode === 'loopback_tunnel' || svc.accessMode === 'lan_tunnel' ? (
                              <button
                                type="button"
                                disabled={disabled}
                                onClick={() => void openAppTunnel(node.id, svc.id, svc.targetPort || 0, true)}
                                className="h-7 px-2.5 rounded-md bg-indigo-500/15 hover:bg-indigo-500/25 text-indigo-600 dark:text-indigo-300 border border-indigo-500/30 text-[11px] font-medium inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-35"
                              >
                                <Plug className="w-3 h-3" />
                                连接隧道
                              </button>
                            ) : (
                              <span className="text-[10.5px] font-mono text-ink-muted">
                                {allowed ? '代理就绪' : '已关闭'}
                              </span>
                            )}
                          </div>
                        </div>
                      );
                    })}
                </div>
              </div>
            )}
          </div>
        </div>

        {/* Scrollable Console Body */}
        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {node.killSwitch && (
            <div className="px-3.5 py-2.5 rounded-xl bg-rose-500/10 border border-rose-500/30 flex items-center justify-between gap-3">
              <div className="flex items-center gap-2 text-[12px] text-rose-600 dark:text-rose-300">
                <ShieldAlert className="w-4 h-4 text-rose-400 shrink-0" />
                <span>此通道已触发 Kill Switch 熔断，所有出站流均已被本地网关拒绝以防止真实 IP 泄露。</span>
              </div>
              <button
                onClick={handleToggleKillSwitch}
                className="px-2.5 py-1 rounded-lg bg-rose-500/20 hover:bg-rose-500/30 text-rose-700 dark:text-rose-200 text-[11px] font-medium shrink-0"
              >
                解除熔断
              </button>
            </div>
          )}

          {/* 1. Proxy Endpoints Card */}
          <section className="rounded-xl bg-canvas/60 border border-line p-4 space-y-3">
            <div className="flex items-center justify-between">
              <h3 className="text-[12px] font-semibold text-ink uppercase tracking-wider flex items-center gap-1.5">
                <Plug className="w-3.5 h-3.5 text-sky-400" />
                独立代理入口与鉴权 URI
              </h3>
              <span className="text-[11px] text-ink-muted">支持 SOCKS5h 远程 DNS 与 HTTP CONNECT</span>
            </div>

            {/* Dedicated Port */}
            <div className="p-3 rounded-lg bg-surface border border-line space-y-2.5">
              <div className="flex items-center justify-between gap-2 flex-wrap">
                <div>
                  <div className="text-[11px] text-ink-muted">专属本地固定端口 (Dedicated Port)</div>
                  <div className="mt-0.5 font-mono text-[14px] font-semibold text-ink">
                    {node.localPort > 0 ? (
                      <span className="text-sky-600 dark:text-sky-400">127.0.0.1:{node.localPort}</span>
                    ) : (
                      <span className="text-ink-muted text-[12px] font-normal">未绑定固定端口</span>
                    )}
                  </div>
                </div>

                {node.localPort > 0 ? (
                  <div className="flex items-center gap-1.5 flex-wrap">
                    <button
                      onClick={() => handleCopy(socksUri, 'SOCKS5h 地址')}
                      className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-elevated hover:bg-subtle border border-line text-[11px] font-mono text-ink"
                    >
                      <Copy className="w-3 h-3 text-sky-400" />
                      SOCKS5h
                    </button>
                    <button
                      onClick={() => handleCopy(httpUri, 'HTTP 代理地址')}
                      className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-elevated hover:bg-subtle border border-line text-[11px] font-mono text-ink"
                    >
                      <Copy className="w-3 h-3 text-emerald-400" />
                      HTTP
                    </button>
                    <button
                      onClick={handleReleasePort}
                      className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] text-rose-500 dark:text-rose-400 hover:bg-rose-500/10 border border-rose-500/20"
                    >
                      <Unplug className="w-3 h-3" />
                      释放
                    </button>
                  </div>
                ) : (
                  <div className="flex items-center gap-1.5">
                    <input
                      value={preferredPort}
                      onChange={(e) => setPreferredPort(e.target.value.replace(/\D/g, '').slice(0, 5))}
                      placeholder="自动分配 / 指定端口"
                      className="w-36 px-2.5 py-1 rounded-md bg-canvas border border-line text-[11px] font-mono text-ink outline-none focus:border-sky-400"
                    />
                    <button
                      onClick={handleAllocatePort}
                      className="inline-flex items-center gap-1 px-3 py-1 rounded-md bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/30 text-[11px] font-medium"
                    >
                      <Plug className="w-3 h-3" />
                      绑定端口
                    </button>
                  </div>
                )}
              </div>

              {/* Unified Auth Proxy URI */}
              <div className="pt-2.5 border-t border-line flex items-center justify-between gap-2">
                <div className="min-w-0 flex-1">
                  <div className="text-[11px] text-ink-muted">
                    统一端口鉴权 URI (适合 1,000+ 节点免端口占用调度)
                  </div>
                  <div className="mt-0.5 font-mono text-[11px] text-ink-secondary truncate">
                    {unifiedUri}
                  </div>
                </div>
                <button
                  onClick={() => handleCopy(unifiedUri, '统一代理 URI')}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-elevated hover:bg-subtle border border-line text-[11px] text-ink shrink-0"
                >
                  <Copy className="w-3 h-3" />
                  复制 URI
                </button>
              </div>
            </div>
          </section>

          {/* 2. Live Telemetry + Sparkline + Diagnostics */}
          <section className="rounded-xl bg-canvas/60 border border-line p-4 space-y-3.5">
            <div className="flex items-center justify-between gap-2">
              <h3 className="text-[12px] font-semibold text-ink uppercase tracking-wider flex items-center gap-1.5">
                <Activity className="w-3.5 h-3.5 text-emerald-400" />
                实时流量遥测与连通性诊断
              </h3>
              <button
                onClick={handleProbeRtt}
                disabled={probing || node.status === 'offline'}
                className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-elevated hover:bg-subtle border border-line text-[11px] font-medium text-ink disabled:opacity-40 transition-colors"
              >
                {probing ? (
                  <Loader2 className="w-3 h-3 animate-spin text-sky-400" />
                ) : (
                  <Gauge className="w-3 h-3 text-sky-400" />
                )}
                RTT 延迟探针
              </button>
            </div>

            {/* 4 Mini KPIs */}
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
              <div className="p-2.5 rounded-lg bg-surface border border-line">
                <div className="text-[10px] text-ink-muted">当前 RTT</div>
                <div className={`mt-1 text-[16px] font-mono font-semibold tabular-nums ${rttTone.text}`}>
                  {node.status === 'offline' || node.rttMs <= 0 ? '--' : `${node.rttMs} ms`}
                </div>
              </div>
              <div className="p-2.5 rounded-lg bg-surface border border-line">
                <div className="text-[10px] text-ink-muted flex items-center gap-1">
                  <ArrowDown className="w-3 h-3 text-sky-400" /> 下行速率
                </div>
                <div className="mt-1 text-[14px] font-mono font-semibold text-sky-600 dark:text-sky-400 tabular-nums">
                  {formatBps(node.rxBps)}
                </div>
                <div className="text-[10px] font-mono text-ink-muted">累计 {formatBytes(node.rxBytes)}</div>
              </div>
              <div className="p-2.5 rounded-lg bg-surface border border-line">
                <div className="text-[10px] text-ink-muted flex items-center gap-1">
                  <ArrowUp className="w-3 h-3 text-emerald-400" /> 上行速率
                </div>
                <div className="mt-1 text-[14px] font-mono font-semibold text-emerald-600 dark:text-emerald-400 tabular-nums">
                  {formatBps(node.txBps)}
                </div>
                <div className="text-[10px] font-mono text-ink-muted">累计 {formatBytes(node.txBytes)}</div>
              </div>
              <div className="p-2.5 rounded-lg bg-surface border border-line">
                <div className="text-[10px] text-ink-muted">活跃流 / 累计流</div>
                <div className="mt-1 text-[15px] font-mono font-semibold text-ink tabular-nums">
                  {node.activeStreams}{' '}
                  <span className="text-[11px] font-normal text-ink-muted">/ {node.totalStreams}</span>
                </div>
              </div>
            </div>

            {/* Live Sparkline Box */}
            <div className="p-3 rounded-lg bg-surface border border-line">
              <div className="flex items-center justify-between text-[10px] text-ink-muted mb-1.5">
                <span>实时吞吐波形 (Rx 蓝色 / Tx 绿色)</span>
                <span className="font-mono">1Hz 采样</span>
              </div>
              <Sparkline
                rxData={node.historyRx}
                txData={node.historyTx}
                height={76}
                showGrid
              />
            </div>

            {/* Live HTTP Egress Tester */}
            <div className="p-3 rounded-lg bg-surface border border-line space-y-2.5">
              <div className="flex items-center justify-between flex-wrap gap-2">
                <span className="text-[11px] font-medium text-ink">实时 HTTP 出口实测 (穿透远端节点)</span>
                <div className="flex items-center gap-1 flex-wrap">
                  {PRESET_TEST_URLS.map((u) => (
                    <button
                      key={u}
                      onClick={() => setTestUrl(u)}
                      className={`px-1.5 py-0.5 rounded text-[10px] font-mono border transition-colors ${
                        testUrl === u
                          ? 'bg-sky-500/15 border-sky-500/30 text-sky-600 dark:text-sky-400'
                          : 'bg-elevated border-line text-ink-muted hover:text-ink'
                      }`}
                    >
                      {u.replace('https://', '')}
                    </button>
                  ))}
                </div>
              </div>

              <div className="flex items-center gap-2">
                <input
                  value={testUrl}
                  onChange={(e) => setTestUrl(e.target.value)}
                  onKeyDown={(e) => e.key === 'Enter' && void handleTestHttp()}
                  placeholder="输入要通过此远端节点请求的 URL，例如 https://api.ip.sb/ip"
                  className="flex-1 px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] font-mono text-ink outline-none focus:border-sky-400"
                />
                <button
                  onClick={handleTestHttp}
                  disabled={testingHttp || node.status === 'offline'}
                  className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-600 dark:text-emerald-400 border border-emerald-500/30 text-[12px] font-medium disabled:opacity-50 shrink-0"
                >
                  {testingHttp ? (
                    <Loader2 className="w-3.5 h-3.5 animate-spin" />
                  ) : (
                    <Send className="w-3.5 h-3.5" />
                  )}
                  发起测试
                </button>
              </div>

              {testResult && (
                <div
                  className={`rounded-lg p-2.5 border text-[11px] font-mono ${
                    testResult.ok
                      ? 'bg-emerald-500/5 border-emerald-500/25'
                      : 'bg-rose-500/5 border-rose-500/25'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2 mb-1.5">
                    <span
                      className={
                        testResult.ok
                          ? 'text-emerald-600 dark:text-emerald-400 font-semibold'
                          : 'text-rose-600 dark:text-rose-400 font-semibold'
                      }
                    >
                      {testResult.ok
                        ? `HTTP ${testResult.statusCode} OK`
                        : testResult.error || `HTTP ${testResult.statusCode} FAILED`}
                    </span>
                    <span className="text-ink-secondary tabular-nums">
                      耗时 {testResult.latencyMs} ms
                      {testResult.exitIp ? ` · 出口 ${testResult.exitIp}` : ''}
                    </span>
                  </div>
                  {testResult.bodyPreview && (
                    <pre className="text-[11px] text-ink-secondary bg-canvas/80 p-2 rounded border border-line overflow-x-auto max-h-36 whitespace-pre-wrap break-all select-text">
                      {testResult.bodyPreview}
                    </pre>
                  )}
                </div>
              )}
            </div>
          </section>

          {/* 3. Active Bound Windows & Apps */}
          <section className="rounded-xl bg-canvas/60 border border-line p-4 space-y-2.5">
            <div className="flex items-center justify-between">
              <h3 className="text-[12px] font-semibold text-ink uppercase tracking-wider flex items-center gap-1.5">
                <AppWindow className="w-3.5 h-3.5 text-indigo-400" />
                当前通道绑定的活动窗口 ({boundInstances.length})
              </h3>
              {boundInstances.length > 0 && (
                <button
                  onClick={async () => {
                    await api.stopAllInstancesOnNode(node.id);
                    await refreshInstances();
                    toast('info', '已关闭此通道全部应用实例');
                  }}
                  className="text-[11px] text-rose-500 dark:text-rose-400 hover:underline"
                >
                  全部关闭
                </button>
              )}
            </div>

            {boundInstances.length === 0 ? (
              <div className="py-4 text-center text-[12px] text-ink-muted bg-surface/50 rounded-lg border border-dashed border-line">
                暂无运行中的隔离窗口，可点击顶部「启动隔离浏览器」或「其他应用」
              </div>
            ) : (
              <div className="space-y-2">
                {boundInstances.map((inst) => (
                  <div
                    key={inst.instanceId}
                    className="p-2.5 rounded-lg bg-surface border border-line flex items-center justify-between gap-3"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 shrink-0" />
                        <span className="text-[12px] font-medium text-ink truncate">
                          {inst.appName}
                        </span>
                        <span className="px-1.5 py-0.5 rounded bg-elevated border border-line text-[10px] font-mono text-ink-muted">
                          PID {inst.pid}
                        </span>
                      </div>
                      <div className="text-[11px] font-mono text-ink-muted truncate mt-0.5">
                        {inst.proxyUrl} · 已运行 {formatRelativeUptime(inst.startedAt)}
                      </div>
                    </div>

                    <div className="flex items-center gap-1.5 shrink-0">
                      <button
                        onClick={async () => {
                          await api.focusInstanceWindow(inst.instanceId);
                          toast('info', '已置顶聚焦窗口', inst.appName);
                        }}
                        className="inline-flex items-center gap-1 px-2 py-1 rounded-md bg-elevated hover:bg-subtle border border-line text-[11px] text-ink"
                      >
                        <Focus className="w-3 h-3 text-sky-400" />
                        置顶
                      </button>
                      <button
                        onClick={async () => {
                          await api.stopInstance(inst.instanceId);
                          await refreshInstances();
                          toast('info', '已关闭应用实例', inst.appName);
                        }}
                        className="inline-flex items-center gap-1 px-2 py-1 rounded-md bg-rose-500/10 hover:bg-rose-500/20 border border-rose-500/25 text-[11px] text-rose-500 dark:text-rose-400"
                      >
                        <Square className="w-3 h-3" />
                        关闭
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>

          {/* 4. Custom Extension Actions Strip */}
          {extActions.length > 0 && (
            <section className="rounded-xl bg-canvas/60 border border-line p-4 space-y-2.5">
              <h3 className="text-[12px] font-semibold text-ink uppercase tracking-wider flex items-center gap-1.5">
                <Puzzle className="w-3.5 h-3.5 text-violet-400" />
                扩展功能快捷动作
              </h3>
              <div className="flex items-center gap-2 flex-wrap">
                {extActions.map((act) => {
                  const k = `${act.extId}:${act.actionId}`;
                  const busy = runningAction === k;
                  return (
                    <button
                      key={k}
                      onClick={() => void handleTriggerExtAction(act.extId, act.actionId, act.label)}
                      disabled={busy}
                      title={`${act.extName}: ${act.description || act.label}`}
                      className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-[12px] font-medium transition-colors ${
                        act.kind === 'webhook'
                          ? 'bg-violet-500/15 hover:bg-violet-500/25 text-violet-600 dark:text-violet-300 border-violet-500/30'
                          : 'bg-surface hover:bg-elevated text-ink border-line'
                      }`}
                    >
                      {busy ? (
                        <Loader2 className="w-3.5 h-3.5 animate-spin" />
                      ) : (
                        <ExternalLink className="w-3.5 h-3.5" />
                      )}
                      {act.label}
                    </button>
                  );
                })}
              </div>

              {actionOutput && (
                <div className="rounded-lg bg-surface border border-violet-500/25 p-2.5">
                  <div className="flex items-center justify-between text-[11px] mb-1">
                    <span className="font-medium text-violet-600 dark:text-violet-300">
                      <Check className="w-3 h-3 inline mr-1" />
                      {actionOutput.label} 返回结果
                    </span>
                    <button
                      onClick={() => setActionOutput(null)}
                      className="text-ink-muted hover:text-ink text-[10px]"
                    >
                      清除
                    </button>
                  </div>
                  <pre className="text-[11px] font-mono text-ink-secondary bg-canvas/80 p-2 rounded border border-line overflow-x-auto max-h-36 select-text">
                    {JSON.stringify(actionOutput.data, null, 2)}
                  </pre>
                </div>
              )}
            </section>
          )}

          {/* 5. Channel Policy, Tags & Notes Editor */}
          <section className="rounded-xl bg-canvas/60 border border-line p-4 space-y-3">
            <div className="flex items-center justify-between">
              <h3 className="text-[12px] font-semibold text-ink uppercase tracking-wider flex items-center gap-1.5">
                <Tag className="w-3.5 h-3.5 text-amber-400" />
                通道限速、分组标签与备注
              </h3>
              <button
                onClick={handleSaveMeta}
                disabled={savingMeta}
                className="inline-flex items-center gap-1.5 px-3 py-1 rounded-lg bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/30 text-[11px] font-medium"
              >
                {savingMeta ? <Loader2 className="w-3 h-3 animate-spin" /> : <Save className="w-3 h-3" />}
                保存策略
              </button>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">通道分组</label>
                <input
                  value={group}
                  onChange={(e) => setGroup(e.target.value)}
                  className="w-full px-3 py-1.5 rounded-lg bg-surface border border-line text-[12px] text-ink outline-none focus:border-sky-400"
                />
              </div>
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">
                  带宽限速 (Kbps，0 为不限速)
                </label>
                <input
                  type="number"
                  min={0}
                  step={512}
                  value={bwLimit}
                  onChange={(e) => setBwLimit(Number(e.target.value))}
                  className="w-full px-3 py-1.5 rounded-lg bg-surface border border-line text-[12px] font-mono text-ink outline-none focus:border-sky-400"
                />
              </div>
            </div>

            <div>
              <label className="block text-[11px] text-ink-muted mb-1.5">标签 (Tags)</label>
              <div className="flex items-center gap-1.5 flex-wrap">
                {tags.map((t) => (
                  <span
                    key={t}
                    className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-elevated border border-line text-[11px] text-ink"
                  >
                    {t}
                    <button
                      onClick={() => setTags((prev) => prev.filter((item) => item !== t))}
                      className="text-ink-muted hover:text-rose-400"
                    >
                      <X className="w-3 h-3" />
                    </button>
                  </span>
                ))}
                <input
                  value={newTag}
                  onChange={(e) => setNewTag(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      addTag();
                    }
                  }}
                  placeholder="+ 输入标签回车"
                  className="px-2 py-0.5 rounded-md bg-surface border border-dashed border-line-strong text-[11px] text-ink outline-none focus:border-sky-400 w-32"
                />
              </div>
            </div>

            <div>
              <label className="block text-[11px] text-ink-muted mb-1">运维备注</label>
              <textarea
                rows={2}
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="记录此远端计算机的用途、绑定账号组或线路备注..."
                className="w-full px-3 py-1.5 rounded-lg bg-surface border border-line text-[12px] text-ink outline-none focus:border-sky-400 resize-none"
              />
            </div>
          </section>

          {/* 6. Real-time Stream Traffic Log for this Node */}
          <section className="rounded-xl bg-canvas/60 border border-line p-4 space-y-2.5">
            <div className="flex items-center justify-between">
              <h3 className="text-[12px] font-semibold text-ink uppercase tracking-wider flex items-center gap-1.5">
                <Terminal className="w-3.5 h-3.5 text-sky-400" />
                通道实时转发流日志 ({mergedStreams.length})
              </h3>
              <button
                onClick={async () => {
                  setLoadingStreams(true);
                  const list = await api.getNodeStreamLogs(node.id, 60).catch(() => []);
                  setNodeStreams(list);
                  setLoadingStreams(false);
                }}
                className="inline-flex items-center gap-1 text-[11px] text-ink-muted hover:text-ink"
              >
                <RefreshCw className={`w-3 h-3 ${loadingStreams ? 'animate-spin' : ''}`} />
                刷新
              </button>
            </div>

            <div className="rounded-lg border border-line bg-surface overflow-hidden">
              <div className="max-h-56 overflow-y-auto">
                <table className="w-full text-left border-collapse">
                  <thead className="sticky top-0 bg-sidebar border-b border-line text-[10px] text-ink-muted uppercase">
                    <tr>
                      <th className="py-2 px-2.5 font-medium">时间</th>
                      <th className="py-2 px-2.5 font-medium">目标主机</th>
                      <th className="py-2 px-2.5 font-medium">协议</th>
                      <th className="py-2 px-2.5 font-medium">状态</th>
                      <th className="py-2 px-2.5 font-medium text-right">流量 (Rx/Tx)</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line font-mono text-[11px] tabular-nums">
                    {mergedStreams.length === 0 ? (
                      <tr>
                        <td colSpan={5} className="py-6 text-center font-sans text-ink-muted">
                          暂无连接流记录
                        </td>
                      </tr>
                    ) : (
                      mergedStreams.map((s) => (
                        <tr key={s.streamId} className="hover:bg-elevated/50">
                          <td className="py-1.5 px-2.5 text-ink-muted">
                            {formatTimestamp(s.startedAt)}
                          </td>
                          <td
                            className="py-1.5 px-2.5 text-ink max-w-[190px] truncate"
                            title={`${s.targetHost}:${s.targetPort}`}
                          >
                            {s.targetHost}:{s.targetPort}
                          </td>
                          <td className="py-1.5 px-2.5 text-ink-secondary">{s.protocol}</td>
                          <td className="py-1.5 px-2.5">
                            <span
                              className={`px-1.5 py-0.5 rounded text-[10px] ${
                                s.status === 'active'
                                  ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400'
                                  : s.status === 'blocked' || s.status === 'error'
                                    ? 'bg-rose-500/15 text-rose-600 dark:text-rose-400'
                                    : 'bg-elevated text-ink-muted'
                              }`}
                            >
                              {s.status}
                            </span>
                          </td>
                          <td className="py-1.5 px-2.5 text-right text-ink-secondary">
                            {formatBytes(s.rxBytes)} / {formatBytes(s.txBytes)}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </section>
        </div>
      </aside>
    </div>
  );
};
