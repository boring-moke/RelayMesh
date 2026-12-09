import React, { useMemo, useState } from 'react';
import {
  Activity,
  AppWindow,
  ArrowDown,
  ArrowUp,
  Check,
  Copy,
  Gauge,
  LayoutGrid,
  Link2,
  List,
  Loader2,
  Network,
  Plus,
  PowerOff,
  Search,
  Server,
  ShieldAlert,
  ShieldCheck,
  Terminal,
  X,
} from 'lucide-react';
import { api } from '../api/bridge';
import { AgentOnboardingModal } from '../components/AgentOnboardingModal';
import { RelayConnectModal } from '../components/RelayConnectModal';
import { RelayStatusPills } from '../components/RelayStatusPills';
import { VirtualNodeList, type NodeViewMode } from '../components/VirtualNodeList';
import { useLang } from '../i18n';
import { useRelay } from '../store/RelayContext';
import { copyToClipboard, displayNodeName, formatBps } from '../utils/format';
import { buildAgentDeployCommand } from '../utils/onboarding';

type StatusFilter = 'all' | 'online' | 'offline' | 'bound';
type SortKey = 'rtt' | 'throughput' | 'streams' | 'name' | 'port';

export const ChannelsView: React.FC = () => {
  const { lang } = useLang();
  const isEn = lang === 'en';
  const {
    nodes,
    stats,
    relayConfig,
    buildInfo,
    selectedNodeId,
    setSelectedNodeId,
    setActiveView,
    upsertNodeLocal,
    launchDefaultBrowser,
    openRemoteDesktop,
    openRemoteShell,
    refreshAll,
    toast,
  } = useRelay();

  const [search, setSearch] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [groupFilter, setGroupFilter] = useState<string>('ALL');
  const [sortBy, setSortBy] = useState<SortKey>('throughput');
  const [viewMode, setViewMode] = useState<NodeViewMode>('table');

  const [probingAll, setProbingAll] = useState(false);
  const [disconnecting, setDisconnecting] = useState(false);
  const [connectModalOpen, setConnectModalOpen] = useState(false);
  const [onboardingModalOpen, setOnboardingModalOpen] = useState(false);
  const [copiedQuickCmd, setCopiedQuickCmd] = useState(false);

  const isRelayActive =
    stats.relayConnected ||
    stats.connectionState === 'connected' ||
    stats.connectionState === 'connecting' ||
    stats.connectionState === 'reconnecting';

  // Dynamic group list with counts
  const groups = useMemo(() => {
    const counts = new Map<string, number>();
    for (const n of nodes) {
      const g = n.group || (isEn ? 'Default' : '默认分组');
      counts.set(g, (counts.get(g) ?? 0) + 1);
    }
    return Array.from(counts.entries()).sort((a, b) => b[1] - a[1]);
  }, [nodes, isEn]);

  // Filter + Sort pipeline (optimized for 1,000+ nodes)
  const filteredNodes = useMemo(() => {
    const q = search.trim().toLowerCase();
    const res = nodes.filter((n) => {
      if (statusFilter === 'online' && n.status === 'offline') return false;
      if (statusFilter === 'offline' && n.status !== 'offline') return false;
      if (statusFilter === 'bound' && n.localPort <= 0) return false;

      if (groupFilter !== 'ALL' && (n.group || '默认分组') !== groupFilter) return false;

      if (q) {
        const hay = `${n.id} ${n.name} ${n.alias} ${n.exitIp} ${n.country} ${n.city} ${n.isp} ${n.group} ${n.os}/${n.arch} ${n.hostname} ${n.localPort} ${n.tags.join(' ')}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });

    res.sort((a, b) => {
      if (sortBy === 'rtt') {
        const ra = a.status === 'offline' ? 999999 : a.rttMs || 999998;
        const rb = b.status === 'offline' ? 999999 : b.rttMs || 999998;
        return ra - rb;
      }
      if (sortBy === 'throughput') {
        return b.rxBps + b.txBps - (a.rxBps + a.txBps);
      }
      if (sortBy === 'streams') {
        return b.activeStreams - a.activeStreams;
      }
      if (sortBy === 'port') {
        const pa = a.localPort > 0 ? a.localPort : 999999;
        const pb = b.localPort > 0 ? b.localPort : 999999;
        return pa - pb;
      }
      return displayNodeName(a).localeCompare(displayNodeName(b), 'zh-CN');
    });

    return res;
  }, [nodes, search, statusFilter, groupFilter, sortBy]);

  const boundCount = useMemo(() => nodes.filter((n) => n.localPort > 0).length, [nodes]);

  const quickDeployCmd = useMemo(
    () =>
      buildAgentDeployCommand({
        platform: 'linux-amd64',
        relayAddr: stats.relayAddr || relayConfig.tunnelAddr || 'relay.example.com:33000',
        token: relayConfig.token || '',
        includeRealToken: false,
        certFingerprint: stats.certFingerprint || relayConfig.pinnedSha256 || '',
        insecureSkipVerify:
          !(stats.certFingerprint || relayConfig.pinnedSha256) &&
          Boolean(relayConfig.insecureSkipVerify),
        version: buildInfo.version || stats.version || '2.0.0',
      }),
    [
      stats.relayAddr,
      stats.certFingerprint,
      stats.version,
      relayConfig.tunnelAddr,
      relayConfig.token,
      relayConfig.pinnedSha256,
      relayConfig.insecureSkipVerify,
      buildInfo.version,
    ],
  );

  const handleDisconnectRelay = async () => {
    setDisconnecting(true);
    try {
      await api.disconnectRelay();
      toast('info', '已断开中继服务器连接');
    } catch (err) {
      toast('error', '断开中继失败', err instanceof Error ? err.message : String(err));
    } finally {
      setDisconnecting(false);
    }
  };

  const handleProbeAll = async () => {
    setProbingAll(true);
    try {
      const probed = await api.probeAllNodes();
      toast('success', '全节点延迟测速完成', `已并发探测 ${probed} 个在线节点`);
      void refreshAll();
    } catch (err) {
      toast('error', '全节点测速失败', err instanceof Error ? err.message : String(err));
    } finally {
      setProbingAll(false);
    }
  };

  const handleAllocatePort = async (nodeId: string) => {
    try {
      const port = await api.allocateNodePort(nodeId, 0);
      const target = nodes.find((n) => n.id === nodeId);
      if (target) upsertNodeLocal({ ...target, localPort: port });
      toast('success', '已绑定专属本地端口', `socks5h://127.0.0.1:${port}`);
    } catch (err) {
      toast('error', '端口分配失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleToggleGlobalKill = async () => {
    try {
      const next = !stats.globalKillSwitch;
      await api.setGlobalKillSwitch(next);
      toast(
        next ? 'warning' : 'success',
        next ? '全局 Kill Switch 已启用' : '全局 Kill Switch 已解除',
        next ? '全部出站代理流量已被阻断' : '通道代理转发已恢复正常',
      );
    } catch (err) {
      toast('error', '切换全局熔断失败', err instanceof Error ? err.message : String(err));
    }
  };

  const statusPills: Array<{ id: StatusFilter; label: string; count: number }> = [
    { id: 'all', label: isEn ? 'All' : '全部', count: nodes.length },
    { id: 'online', label: isEn ? 'Online' : '在线', count: stats.onlineNodes },
    { id: 'offline', label: isEn ? 'Offline' : '离线', count: stats.offlineNodes },
    { id: 'bound', label: isEn ? 'Bound Port' : '已绑定端口', count: boundCount },
  ];

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {/* Top KPI Ribbon + Calm Production Toolbar */}
      <div className="px-5 pt-4 pb-3 border-b border-line bg-sidebar/40 shrink-0 space-y-3">
        <div className="grid grid-cols-2 md:grid-cols-3 xl:grid-cols-6 gap-2.5">
          {/* Online / Total */}
          <div className="p-3 rounded-xl bg-surface border border-line">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span>{isEn ? 'Online / Total' : '在线 / 总通道'}</span>
              <Server className="w-3.5 h-3.5 text-emerald-400" />
            </div>
            <div className="mt-1.5 flex items-baseline gap-1.5 font-mono tabular-nums">
              <span className="text-[20px] font-semibold text-emerald-500 dark:text-emerald-400">
                {stats.onlineNodes}
              </span>
              <span className="text-[12px] text-ink-muted">/ {stats.totalNodes}</span>
            </div>
          </div>

          {/* Aggregate Rx */}
          <div className="p-3 rounded-xl bg-surface border border-line">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span>{isEn ? 'Cluster Rx' : '集群总下行 (Rx)'}</span>
              <ArrowDown className="w-3.5 h-3.5 text-sky-400" />
            </div>
            <div className="mt-1.5 text-[18px] font-mono font-semibold text-sky-600 dark:text-sky-400 tabular-nums">
              {formatBps(stats.totalRxBps)}
            </div>
          </div>

          {/* Aggregate Tx */}
          <div className="p-3 rounded-xl bg-surface border border-line">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span>{isEn ? 'Cluster Tx' : '集群总上行 (Tx)'}</span>
              <ArrowUp className="w-3.5 h-3.5 text-emerald-400" />
            </div>
            <div className="mt-1.5 text-[18px] font-mono font-semibold text-emerald-600 dark:text-emerald-400 tabular-nums">
              {formatBps(stats.totalTxBps)}
            </div>
          </div>

          {/* Active Streams */}
          <div className="p-3 rounded-xl bg-surface border border-line">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span>{isEn ? 'Active Streams' : '活跃并发流'}</span>
              <Activity className="w-3.5 h-3.5 text-indigo-400" />
            </div>
            <div className="mt-1.5 text-[20px] font-mono font-semibold text-ink tabular-nums">
              {stats.totalActiveStreams}
            </div>
          </div>

          {/* Avg RTT */}
          <div className="p-3 rounded-xl bg-surface border border-line">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span>{isEn ? 'Avg Tunnel RTT' : '平均隧道 RTT'}</span>
              <Gauge className="w-3.5 h-3.5 text-amber-400" />
            </div>
            <div className="mt-1.5 text-[20px] font-mono font-semibold text-ink tabular-nums">
              {stats.avgRttMs > 0 ? stats.avgRttMs : '--'}{' '}
              {stats.avgRttMs > 0 && (
                <span className="text-[12px] font-normal text-ink-muted">ms</span>
              )}
            </div>
          </div>

          {/* Running Windows + Global Kill Switch */}
          <div className="p-3 rounded-xl bg-surface border border-line flex flex-col justify-between">
            <div className="flex items-center justify-between text-[11px] text-ink-muted">
              <span className="inline-flex items-center gap-1">
                <AppWindow className="w-3.5 h-3.5 text-violet-400" />
                {isEn ? `Windows ${stats.runningApps}` : `窗口 ${stats.runningApps}`}
              </span>
              <button
                onClick={handleToggleGlobalKill}
                className={`px-1.5 py-0.5 rounded text-[10px] font-medium border transition-colors ${
                  stats.globalKillSwitch
                    ? 'bg-rose-500/20 text-rose-600 dark:text-rose-300 border-rose-500/40'
                    : 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/25 hover:bg-rose-500/15 hover:text-rose-500 hover:border-rose-500/30'
                }`}
              >
                {stats.globalKillSwitch ? (isEn ? 'Cut Active' : '已全局熔断') : isEn ? 'Allowing' : '正常放行'}
              </button>
            </div>
            <button
              onClick={handleToggleGlobalKill}
              className={`mt-1.5 w-full inline-flex items-center justify-center gap-1 py-1 rounded-lg text-[11px] font-medium border transition-colors ${
                stats.globalKillSwitch
                  ? 'bg-rose-500 text-white border-rose-400'
                  : 'bg-elevated hover:bg-subtle text-ink-secondary border-line'
              }`}
            >
              {stats.globalKillSwitch ? (
                <>
                  <ShieldAlert className="w-3.5 h-3.5" />
                  {isEn ? 'Release Kill Switch' : '解除 Kill Switch'}
                </>
              ) : (
                <>
                  <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" />
                  {isEn ? 'Global Kill Switch' : '全局 Kill Switch'}
                </>
              )}
            </button>
          </div>
        </div>

        {/* Mission-Control Relay & Cluster Action Toolbar */}
        <div className="flex items-center justify-between gap-2.5 flex-wrap">
          <RelayStatusPills
            stats={stats}
            fallbackAddr={relayConfig.tunnelAddr}
            onErrorClick={() => setConnectModalOpen(true)}
          />

          <div className="flex items-center gap-1.5 flex-wrap ml-auto">
            <button
              onClick={() => setConnectModalOpen(true)}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-surface hover:bg-elevated text-ink border border-line-strong text-[12px] font-medium transition-colors"
            >
              <Link2 className="w-3.5 h-3.5 text-sky-400" />
              {isEn ? 'Relay Config' : '连接 / 配置中继'}
            </button>

            {isRelayActive && (
              <button
                onClick={handleDisconnectRelay}
                disabled={disconnecting}
                className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-rose-500/10 hover:bg-rose-500/20 text-rose-600 dark:text-rose-400 border border-rose-500/25 text-[12px] font-medium disabled:opacity-50 transition-colors"
              >
                {disconnecting ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <PowerOff className="w-3.5 h-3.5" />
                )}
                {isEn ? 'Disconnect' : '断开中继'}
              </button>
            )}

            <button
              onClick={handleProbeAll}
              disabled={probingAll || stats.onlineNodes === 0}
              className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-surface hover:bg-elevated text-ink-secondary hover:text-ink border border-line text-[12px] font-medium disabled:opacity-40 transition-colors"
              title={isEn ? 'Probe RTT latency across all online nodes' : '并发测速当前所有在线远端节点'}
            >
              {probingAll ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin text-sky-400" />
              ) : (
                <Gauge className="w-3.5 h-3.5 text-amber-400" />
              )}
              {isEn ? 'Probe All' : '全节点测速'}
            </button>

            <button
              onClick={() => setOnboardingModalOpen(true)}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] transition-colors"
            >
              <Plus className="w-3.5 h-3.5" />
              {isEn ? 'Add Node' : '添加远端电脑'}
            </button>
          </div>
        </div>
      </div>

      {/* Filter, Group Tabs & Search Strip (visible whenever nodes exist) */}
      {nodes.length > 0 && (
        <div className="px-5 py-2.5 border-b border-line bg-canvas/80 shrink-0 space-y-2">
          <div className="flex items-center gap-2.5 flex-wrap">
            {/* Fuzzy Search */}
            <div className="relative flex-1 min-w-[240px] max-w-[420px]">
              <Search className="w-3.5 h-3.5 text-ink-muted absolute left-3 top-1/2 -translate-y-1/2" />
              <input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={
                  isEn
                    ? 'Search node ID / alias / exit IP / region / platform / port...'
                    : '搜索节点 ID / 别名 / 出口 IP / 国家城市 / 平台 / 端口 / 标签...'
                }
                className="w-full pl-8 pr-8 py-1.5 rounded-lg bg-surface border border-line text-[12px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400 transition-colors"
              />
              {search && (
                <button
                  onClick={() => setSearch('')}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-ink-muted hover:text-ink"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              )}
            </div>

            {/* Clean Production Status Filter Pills */}
            <div className="flex items-center gap-1 bg-surface p-0.5 rounded-lg border border-line overflow-x-auto">
              {statusPills.map((p) => (
                <button
                  key={p.id}
                  onClick={() => setStatusFilter(p.id)}
                  className={`px-2.5 py-1 rounded-md text-[11px] font-medium whitespace-nowrap transition-colors ${
                    statusFilter === p.id
                      ? 'bg-sky-500/15 text-sky-600 dark:text-sky-400'
                      : 'text-ink-secondary hover:text-ink'
                  }`}
                >
                  {p.label}
                  <span className="ml-1 font-mono text-[10px] opacity-75">{p.count}</span>
                </button>
              ))}
            </div>

            {/* Sort & View Switcher */}
            <div className="flex items-center gap-2 ml-auto">
              <select
                value={sortBy}
                onChange={(e) => setSortBy(e.target.value as SortKey)}
                className="px-2.5 py-1.5 rounded-lg bg-surface border border-line text-[11px] text-ink outline-none focus:border-sky-400"
              >
                <option value="throughput">{isEn ? 'Sort: Throughput ↓' : '按实时吞吐降序'}</option>
                <option value="rtt">{isEn ? 'Sort: Latency ↑' : '按 RTT 延迟升序'}</option>
                <option value="streams">{isEn ? 'Sort: Active Streams ↓' : '按活跃连接降序'}</option>
                <option value="port">{isEn ? 'Sort: Local Port' : '按专属端口排序'}</option>
                <option value="name">{isEn ? 'Sort: Name A-Z' : '按名称 A-Z'}</option>
              </select>

              <div className="flex items-center bg-surface p-0.5 rounded-lg border border-line">
                <button
                  onClick={() => setViewMode('table')}
                  title={isEn ? 'Compact table view' : '紧凑运维表格视图'}
                  className={`p-1.5 rounded-md transition-colors ${
                    viewMode === 'table'
                      ? 'bg-elevated text-sky-500 dark:text-sky-400'
                      : 'text-ink-muted hover:text-ink'
                  }`}
                >
                  <List className="w-3.5 h-3.5" />
                </button>
                <button
                  onClick={() => setViewMode('grid')}
                  title={isEn ? 'Card grid sparkline view' : '卡片网格波形视图'}
                  className={`p-1.5 rounded-md transition-colors ${
                    viewMode === 'grid'
                      ? 'bg-elevated text-sky-500 dark:text-sky-400'
                      : 'text-ink-muted hover:text-ink'
                  }`}
                >
                  <LayoutGrid className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
          </div>

          {/* Group Tabs */}
          {groups.length > 0 && (
            <div className="flex items-center gap-1.5 overflow-x-auto pb-0.5">
              <button
                onClick={() => setGroupFilter('ALL')}
                className={`px-2.5 py-0.5 rounded-full text-[11px] border whitespace-nowrap transition-colors ${
                  groupFilter === 'ALL'
                    ? 'bg-elevated border-line-strong text-ink font-medium'
                    : 'border-transparent text-ink-muted hover:text-ink'
                }`}
              >
                {isEn ? `All Groups (${nodes.length})` : `全部分组 (${nodes.length})`}
              </button>
              {groups.map(([grp, count]) => (
                <button
                  key={grp}
                  onClick={() => setGroupFilter(grp)}
                  className={`px-2.5 py-0.5 rounded-full text-[11px] border whitespace-nowrap transition-colors ${
                    groupFilter === grp
                      ? 'bg-sky-500/15 border-sky-500/30 text-sky-600 dark:text-sky-400 font-medium'
                      : 'border-transparent text-ink-muted hover:text-ink hover:bg-surface'
                  }`}
                >
                  {grp} <span className="font-mono text-[10px] opacity-75">{count}</span>
                </button>
              ))}
              <span className="ml-auto text-[11px] font-mono text-ink-muted shrink-0">
                {isEn ? `${filteredNodes.length} matching nodes` : `当前匹配 ${filteredNodes.length} 条通道`}
              </span>
            </div>
          )}
        </div>
      )}

      {/* Main Content: Production Empty States OR 60fps Virtualized 1,000+ Node List */}
      {nodes.length === 0 ? (
        <div className="flex-1 overflow-y-auto p-6 flex items-center justify-center">
          {!stats.relayConnected ? (
            /* Empty State A: Not Connected to Relay */
            <div className="w-full max-w-lg rounded-2xl bg-surface border border-line shadow-panel p-7 text-center space-y-5">
              <div className="w-12 h-12 mx-auto rounded-2xl bg-sky-500/12 border border-sky-500/25 flex items-center justify-center text-sky-500 dark:text-sky-400">
                <Link2 className="w-5 h-5" />
              </div>

              <div className="space-y-1.5">
                <h3 className="text-[16px] font-semibold text-ink">
                  {stats.connectionState === 'connecting' || stats.connectionState === 'reconnecting'
                    ? '正在建立 TLS 1.3 中继隧道连接...'
                    : '连接到您的 RelayMesh 生产中继服务器'}
                </h3>
                <p className="text-[12.5px] text-ink-secondary leading-relaxed">
                  填入中继服务器地址、集群 Token 与可选 SHA-256 证书指纹，即可实时调度全球 1,000+ 台远端节点设备。
                </p>
              </div>

              {stats.lastError && (
                <div className="px-3.5 py-2.5 rounded-xl bg-rose-500/10 border border-rose-500/25 text-left text-[11.5px] font-mono text-rose-600 dark:text-rose-300 break-all">
                  {stats.lastError}
                </div>
              )}

              <div className="flex items-center justify-center gap-2.5 pt-1 flex-wrap">
                <button
                  onClick={() => setConnectModalOpen(true)}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12.5px] transition-colors"
                >
                  <Link2 className="w-4 h-4" />
                  配置并连接中继服务器
                </button>
                <button
                  onClick={() => setActiveView('topology')}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-elevated hover:bg-subtle border border-line text-ink text-[12.5px] font-medium transition-colors"
                >
                  <Network className="w-4 h-4 text-ink-secondary" />
                  查看拓扑与部署向导
                </button>
              </div>
            </div>
          ) : (
            /* Empty State B: Connected to Relay, 0 Nodes Online Yet */
            <div className="w-full max-w-2xl rounded-2xl bg-surface border border-line shadow-panel p-7 space-y-5">
              <div className="flex items-start gap-4">
                <div className="w-11 h-11 rounded-2xl bg-emerald-500/12 border border-emerald-500/25 flex items-center justify-center text-emerald-500 dark:text-emerald-400 shrink-0">
                  <Terminal className="w-5 h-5" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <h3 className="text-[16px] font-semibold text-ink">部署您的首个远端代理节点</h3>
                    <span className="px-2 py-0.5 rounded-full bg-emerald-500/12 border border-emerald-500/25 text-emerald-600 dark:text-emerald-400 text-[10.5px] font-mono">
                      已连接 {stats.relayAddr}
                    </span>
                  </div>
                  <p className="text-[12.5px] text-ink-secondary mt-1 leading-relaxed">
                    当前中继控制面已就绪，尚无在线远端节点。在目标电脑上执行下方命令启动{' '}
                    <code className="font-mono text-ink">relaymesh-node-service</code>，设备将在 1 秒内自动上线。
                  </p>
                </div>
              </div>

              {/* 1-Click Quick Command Card */}
              <div className="rounded-xl bg-canvas border border-line overflow-hidden">
                <div className="px-3.5 py-2 border-b border-line bg-sidebar/70 flex items-center justify-between gap-2">
                  <span className="text-[11px] font-mono text-ink-muted">
                    快速部署命令 (Linux amd64 · 已自动填入中继地址
                    {stats.certFingerprint ? '与 TLS SHA-256 指纹' : ''})
                  </span>
                  <button
                    onClick={async () => {
                      const ok = await copyToClipboard(quickDeployCmd);
                      if (ok) {
                        setCopiedQuickCmd(true);
                        toast('success', '已复制远端部署命令');
                        window.setTimeout(() => setCopiedQuickCmd(false), 1600);
                      }
                    }}
                    className="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/25 text-[11px] font-medium transition-colors"
                  >
                    {copiedQuickCmd ? (
                      <Check className="w-3 h-3 text-emerald-400" />
                    ) : (
                      <Copy className="w-3 h-3" />
                    )}
                    {copiedQuickCmd ? '已复制' : '一键复制'}
                  </button>
                </div>
                <pre className="p-3.5 font-mono text-[11.5px] text-ink leading-relaxed overflow-x-auto whitespace-pre-wrap break-all select-text">
                  {quickDeployCmd}
                </pre>
              </div>

              <div className="flex items-center justify-between gap-3 flex-wrap pt-1">
                <span className="text-[11.5px] text-ink-muted">
                  需要 Windows、macOS、ARM64 或 Docker 部署命令？
                </span>
                <button
                  onClick={() => setOnboardingModalOpen(true)}
                  className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] transition-colors"
                >
                  <Plus className="w-3.5 h-3.5" />
                  展开全平台部署生成器
                </button>
              </div>
            </div>
          )}
        </div>
      ) : (
        <VirtualNodeList
          nodes={filteredNodes}
          viewMode={viewMode}
          selectedNodeId={selectedNodeId}
          onSelectNode={setSelectedNodeId}
          onLaunchBrowser={(id) => void launchDefaultBrowser(id)}
          onOpenRemoteDesktop={(id) => void openRemoteDesktop(id)}
          onOpenRemoteShell={(id) => void openRemoteShell(id)}
          onAllocatePort={(id) => void handleAllocatePort(id)}
          onCopied={(label) => toast('success', `已复制 ${label}`)}
          onResetFilters={() => {
            setSearch('');
            setStatusFilter('all');
            setGroupFilter('ALL');
          }}
        />
      )}

      {/* Production Modals */}
      <RelayConnectModal open={connectModalOpen} onClose={() => setConnectModalOpen(false)} />
      <AgentOnboardingModal
        open={onboardingModalOpen}
        onClose={() => setOnboardingModalOpen(false)}
      />
    </div>
  );
};
