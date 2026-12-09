import React, { useEffect, useMemo, useState } from 'react';
import {
  Activity,
  Check,
  Copy,
  Eye,
  EyeOff,
  Fingerprint,
  Link2,
  Loader2,
  Network,
  PowerOff,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Terminal,
} from 'lucide-react';
import { api } from '../api/bridge';
import { RelayStatusPills } from '../components/RelayStatusPills';
import { useRelay } from '../store/RelayContext';
import { copyToClipboard, formatBps, formatBytes, formatTimestamp } from '../utils/format';
import { buildAgentDeployCommand, type AgentPlatformId } from '../utils/onboarding';

const DEPLOY_TABS: Array<{ id: AgentPlatformId; label: string }> = [
  { id: 'linux-amd64', label: 'Linux amd64' },
  { id: 'linux-arm64', label: 'Linux ARM64' },
  { id: 'linux-armv7', label: 'Linux ARMv7' },
  { id: 'windows-amd64', label: 'Windows' },
  { id: 'darwin-arm64', label: 'macOS' },
  { id: 'docker', label: 'Docker' },
];

export const TopologyView: React.FC = () => {
  const {
    nodes,
    stats,
    relayConfig,
    buildInfo,
    instances,
    streamLogs,
    setActiveView,
    setSelectedNodeId,
    refreshRelayConfig,
    refreshAll,
    toast,
  } = useRelay();

  // Production Relay & TLS Config form
  const [tunnelAddr, setTunnelAddr] = useState('');
  const [singlePort, setSinglePort] = useState(true);
  const [controlAddr, setControlAddr] = useState('');
  const [token, setToken] = useState('');
  const [showToken, setShowToken] = useState(false);
  const [pinnedSha256, setPinnedSha256] = useState('');
  const [insecureSkipVerify, setInsecureSkipVerify] = useState(false);
  const [connecting, setConnecting] = useState(false);

  // Multi-platform Node Deployment Generator state
  const [deployPlatform, setDeployPlatform] = useState<AgentPlatformId>('linux-amd64');
  const [agentName, setAgentName] = useState('');
  const [agentRegion, setAgentRegion] = useState('');
  const [agentTags, setAgentTags] = useState('');
  const [includeRealToken, setIncludeRealToken] = useState(false);
  const [copiedDeploy, setCopiedDeploy] = useState(false);
  const [copiedFp, setCopiedFp] = useState(false);

  // Global stream log filter
  const [logSearch, setLogSearch] = useState('');

  // Sync form from persisted relayConfig
  useEffect(() => {
    const savedTunnel = relayConfig.tunnelAddr || stats.relayAddr || '';
    const savedControl = relayConfig.controlAddr || '';
    const useSingle = !savedControl || savedControl === savedTunnel;

    setTunnelAddr(savedTunnel);
    setSinglePort(useSingle);
    setControlAddr(useSingle ? '' : savedControl);
    setToken(relayConfig.token || '');
    setPinnedSha256(relayConfig.pinnedSha256 || '');
    setInsecureSkipVerify(Boolean(relayConfig.insecureSkipVerify));
  }, [relayConfig, stats.relayAddr]);

  // Region summary buckets for SVG topology
  const regionBuckets = useMemo(() => {
    const map = new Map<
      string,
      { group: string; total: number; online: number; rxBps: number; sampleNodeId: string }
    >();
    for (const n of nodes) {
      const g = n.group || '默认分组';
      const cur = map.get(g) || { group: g, total: 0, online: 0, rxBps: 0, sampleNodeId: n.id };
      cur.total++;
      if (n.status !== 'offline') cur.online++;
      cur.rxBps += n.rxBps;
      map.set(g, cur);
    }
    return Array.from(map.values())
      .sort((a, b) => b.online - a.online)
      .slice(0, 4);
  }, [nodes]);

  const filteredLogs = useMemo(() => {
    const q = logSearch.trim().toLowerCase();
    if (!q) return streamLogs.slice(0, 100);
    return streamLogs
      .filter((s) =>
        `${s.nodeId} ${s.targetHost} ${s.protocol} ${s.status}`.toLowerCase().includes(q),
      )
      .slice(0, 100);
  }, [streamLogs, logSearch]);

  const activeRelayAddr =
    stats.relayAddr || tunnelAddr.trim() || relayConfig.tunnelAddr || 'relay.example.com:33000';
  const activeFingerprint =
    stats.certFingerprint || pinnedSha256.trim() || relayConfig.pinnedSha256 || '';

  const deployCommand = useMemo(
    () =>
      buildAgentDeployCommand({
        platform: deployPlatform,
        relayAddr: activeRelayAddr,
        token: token.trim() || relayConfig.token || '',
        includeRealToken,
        certFingerprint: activeFingerprint,
        insecureSkipVerify: !activeFingerprint && insecureSkipVerify,
        nodeName: agentName,
        region: agentRegion,
        tags: agentTags,
        version: buildInfo.version || stats.version || '2.0.0',
      }),
    [
      deployPlatform,
      activeRelayAddr,
      token,
      relayConfig.token,
      includeRealToken,
      activeFingerprint,
      insecureSkipVerify,
      agentName,
      agentRegion,
      agentTags,
      buildInfo.version,
      stats.version,
    ],
  );

  const handleConnectRelay = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleanTunnel = tunnelAddr.trim();
    if (!cleanTunnel) {
      toast('warning', '请填写中继服务器隧道地址');
      return;
    }
    setConnecting(true);
    try {
      await api.connectRelay({
        tunnelAddr: cleanTunnel,
        controlAddr: singlePort ? '' : controlAddr.trim(),
        token: token.trim(),
        pinnedSha256: pinnedSha256.trim().toLowerCase() || undefined,
        insecureSkipVerify: pinnedSha256.trim() ? false : insecureSkipVerify,
      });
      await refreshRelayConfig();
      toast('success', '已保存并连接中继服务器', cleanTunnel);
      window.setTimeout(() => {
        void refreshAll();
      }, 500);
    } catch (err) {
      toast('error', '连接中继服务器失败', err instanceof Error ? err.message : String(err));
    } finally {
      setConnecting(false);
    }
  };

  const handleDisconnect = async () => {
    try {
      await api.disconnectRelay();
      toast('info', '已断开当前中继集群');
    } catch (err) {
      toast('error', '断开失败', err instanceof Error ? err.message : String(err));
    }
  };

  const isRelayActive =
    stats.relayConnected ||
    stats.connectionState === 'connected' ||
    stats.connectionState === 'connecting' ||
    stats.connectionState === 'reconnecting';

  const flowActive = stats.relayConnected && !stats.globalKillSwitch;
  const strokeColor = stats.globalKillSwitch
    ? '#f43f5e'
    : stats.relayConnected
      ? '#38bdf8'
      : '#64748b';

  const tlsSummaryText =
    stats.tlsMode === 'pinned'
      ? 'TLS 1.3 PINNED'
      : stats.tlsMode === 'system-ca'
        ? 'TLS 1.3 SYSTEM-CA'
        : stats.tlsMode === 'insecure'
          ? 'TLS 1.3 UNPINNED'
          : stats.relayConnected
            ? 'TLS 1.3 + YAMUX'
            : 'DISCONNECTED';

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {/* Header */}
      <div className="px-6 py-4 border-b border-line bg-sidebar/50 shrink-0 flex items-center justify-between gap-4 flex-wrap">
        <div>
          <h2 className="text-[16px] font-semibold text-ink flex items-center gap-2">
            <Network className="w-4 h-4 text-amber-400" />
            中继拓扑监控与生产部署中心
          </h2>
          <p className="text-[12px] text-ink-muted mt-0.5">
            全链路 TLS 1.3 + Yamux 反向隧道复用 · 证书指纹锁定安全校验 · 全平台 RelayMesh Node 一键部署与全局流审计。
          </p>
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <RelayStatusPills stats={stats} fallbackAddr={relayConfig.tunnelAddr} />
          {isRelayActive && (
            <button
              onClick={handleDisconnect}
              className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-rose-500/10 hover:bg-rose-500/20 border border-rose-500/25 text-rose-600 dark:text-rose-400 text-[11px] font-medium transition-colors"
            >
              <PowerOff className="w-3 h-3" />
              断开中继
            </button>
          )}
        </div>
      </div>

      {/* Scrollable Content */}
      <div className="flex-1 overflow-y-auto p-6 space-y-5">
        {/* 1. Interactive 5-Tier SVG Mesh Architecture Topology */}
        <section className="rounded-2xl bg-surface border border-line p-5 shadow-panel overflow-x-auto">
          <div className="flex items-center justify-between mb-3">
            <div className="text-[12px] font-semibold text-ink flex items-center gap-2">
              <Activity className="w-4 h-4 text-sky-400" />
              实时数据平面拓扑视图
            </div>
            <div className="flex items-center gap-4 text-[11px] font-mono tabular-nums">
              <span className="text-sky-600 dark:text-sky-400">↓ {formatBps(stats.totalRxBps)}</span>
              <span className="text-emerald-600 dark:text-emerald-400">
                ↑ {formatBps(stats.totalTxBps)}
              </span>
              <span className="text-ink-muted">活跃流 {stats.totalActiveStreams}</span>
            </div>
          </div>

          <div className="min-w-[820px]">
            <svg viewBox="0 0 980 260" className="w-full h-[240px]">
              <defs>
                <linearGradient id="topo-node-bg" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="rgba(56,189,248,0.14)" />
                  <stop offset="100%" stopColor="rgba(56,189,248,0.03)" />
                </linearGradient>
                <linearGradient id="topo-relay-bg" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="rgba(16,185,129,0.18)" />
                  <stop offset="100%" stopColor="rgba(16,185,129,0.04)" />
                </linearGradient>
              </defs>

              {/* Connecting Animated Links */}
              <g fill="none" stroke={strokeColor} strokeWidth="2" strokeOpacity="0.55">
                <path
                  d="M 180 130 L 265 130"
                  strokeDasharray="6 6"
                  className={flowActive ? 'animate-flow-dash' : ''}
                />
                <path
                  d="M 425 130 L 505 130"
                  strokeDasharray="6 6"
                  className={flowActive ? 'animate-flow-dash' : ''}
                />
                {(regionBuckets.length > 0
                  ? regionBuckets
                  : [{ group: '等待节点', total: 0, online: 0, rxBps: 0, sampleNodeId: '' }]
                ).map((_, idx, arr) => {
                  const y =
                    arr.length === 1
                      ? 130
                      : 42 + (idx * 176) / Math.max(1, arr.length - 1);
                  return (
                    <React.Fragment key={idx}>
                      <path
                        d={`M 655 130 C 690 130, 690 ${y}, 725 ${y}`}
                        strokeDasharray="6 6"
                        className={flowActive ? 'animate-flow-dash' : ''}
                      />
                      <path
                        d={`M 875 ${y} C 900 ${y}, 900 130, 922 130`}
                        strokeDasharray="4 5"
                        strokeOpacity="0.4"
                        className={flowActive ? 'animate-flow-dash' : ''}
                      />
                    </React.Fragment>
                  );
                })}
              </g>

              {/* Tier 1: Local Multi-App Windows */}
              <g onClick={() => setActiveView('windows')} className="cursor-pointer">
                <rect
                  x="16"
                  y="74"
                  width="164"
                  height="112"
                  rx="14"
                  fill="url(#topo-node-bg)"
                  stroke="rgba(56,189,248,0.4)"
                  strokeWidth="1.2"
                />
                <text
                  x="98"
                  y="102"
                  textAnchor="middle"
                  fill="currentColor"
                  className="text-ink text-[12px] font-semibold"
                >
                  本地多应用客户端
                </text>
                <text
                  x="98"
                  y="124"
                  textAnchor="middle"
                  fill="#38bdf8"
                  className="font-mono text-[16px] font-bold"
                >
                  {instances.filter((i) => i.status === 'running').length} 活动窗口
                </text>
                <text x="98" y="148" textAnchor="middle" fill="#94a3b8" className="text-[10px]">
                  隔离浏览器 · CLI · 脚本
                </text>
                <text
                  x="98"
                  y="168"
                  textAnchor="middle"
                  fill="#64748b"
                  className="font-mono text-[10px]"
                >
                  防 WebRTC / 远程 DNS
                </text>
              </g>

              {/* Tier 2: Local Proxy Gateway */}
              <g>
                <rect
                  x="265"
                  y="74"
                  width="160"
                  height="112"
                  rx="14"
                  fill="url(#topo-node-bg)"
                  stroke={stats.globalKillSwitch ? '#f43f5e' : 'rgba(99,102,241,0.45)'}
                  strokeWidth="1.3"
                />
                <text
                  x="345"
                  y="102"
                  textAnchor="middle"
                  fill="currentColor"
                  className="text-ink text-[12px] font-semibold"
                >
                  本地代理网关
                </text>
                <text
                  x="345"
                  y="124"
                  textAnchor="middle"
                  fill="#818cf8"
                  className="font-mono text-[12px] font-semibold"
                >
                  :{stats.unifiedProxyPort || 1080} &amp; :20000+
                </text>
                <text x="345" y="147" textAnchor="middle" fill="#94a3b8" className="text-[10px]">
                  SOCKS5h / HTTP CONNECT
                </text>
                <text
                  x="345"
                  y="168"
                  textAnchor="middle"
                  fill={stats.globalKillSwitch ? '#f43f5e' : '#10b981'}
                  className="font-mono text-[10px]"
                >
                  {stats.globalKillSwitch ? 'KILL SWITCH 熔断拦截中' : 'NetGuard SSRF 过滤就绪'}
                </text>
              </g>

              {/* Tier 3: RelayMesh Server */}
              <g>
                <rect
                  x="505"
                  y="68"
                  width="150"
                  height="124"
                  rx="16"
                  fill="url(#topo-relay-bg)"
                  stroke={stats.relayConnected ? 'rgba(16,185,129,0.6)' : 'rgba(244,63,94,0.6)'}
                  strokeWidth="1.5"
                />
                <text
                  x="580"
                  y="96"
                  textAnchor="middle"
                  fill="currentColor"
                  className="text-ink text-[12px] font-semibold"
                >
                  RelayMesh 中继
                </text>
                <text
                  x="580"
                  y="118"
                  textAnchor="middle"
                  fill={stats.relayConnected ? '#10b981' : '#f43f5e'}
                  className="font-mono text-[10.5px] font-semibold"
                >
                  {tlsSummaryText}
                </text>
                <text
                  x="580"
                  y="140"
                  textAnchor="middle"
                  fill="#94a3b8"
                  className="font-mono text-[10px]"
                >
                  {stats.relayAddr || '--'}
                </text>
                <text
                  x="580"
                  y="162"
                  textAnchor="middle"
                  fill="#38bdf8"
                  className="font-mono text-[11px]"
                >
                  Avg RTT {stats.avgRttMs > 0 ? `${stats.avgRttMs} ms` : '--'}
                </text>
                <text
                  x="580"
                  y="180"
                  textAnchor="middle"
                  fill="#64748b"
                  className="font-mono text-[10px]"
                >
                  {stats.onlineNodes}/{stats.totalNodes} 节点在线
                </text>
              </g>

              {/* Tier 4: Remote Node Clusters by Region Group */}
              {(regionBuckets.length > 0
                ? regionBuckets
                : [{ group: '暂无在线节点', total: 0, online: 0, rxBps: 0, sampleNodeId: '' }]
              ).map((b, idx, arr) => {
                const cy =
                  arr.length === 1 ? 130 : 42 + (idx * 176) / Math.max(1, arr.length - 1);
                return (
                  <g
                    key={b.group}
                    onClick={() => {
                      if (b.sampleNodeId) setSelectedNodeId(b.sampleNodeId);
                    }}
                    className={b.sampleNodeId ? 'cursor-pointer' : ''}
                  >
                    <rect
                      x="725"
                      y={cy - 22}
                      width="150"
                      height="44"
                      rx="10"
                      fill="var(--bg-elevated)"
                      stroke="rgba(56,189,248,0.35)"
                      strokeWidth="1"
                    />
                    <text
                      x="738"
                      y={cy - 4}
                      fill="currentColor"
                      className="text-ink text-[11px] font-medium"
                    >
                      {b.group}
                    </text>
                    <text
                      x="864"
                      y={cy - 4}
                      textAnchor="end"
                      fill="#10b981"
                      className="font-mono text-[10px]"
                    >
                      {b.online}/{b.total}
                    </text>
                    <text x="738" y={cy + 13} fill="#38bdf8" className="font-mono text-[10px]">
                      ↓ {formatBps(b.rxBps)}
                    </text>
                  </g>
                );
              })}

              {/* Tier 5: Target Internet */}
              <g>
                <circle
                  cx="948"
                  cy="130"
                  r="24"
                  fill="rgba(56,189,248,0.12)"
                  stroke="rgba(56,189,248,0.5)"
                  strokeWidth="1.2"
                />
                <text
                  x="948"
                  y="128"
                  textAnchor="middle"
                  fill="#38bdf8"
                  className="text-[10px] font-semibold"
                >
                  目标
                </text>
                <text x="948" y="141" textAnchor="middle" fill="#94a3b8" className="text-[9px]">
                  Internet
                </text>
              </g>
            </svg>
          </div>

          {stats.globalKillSwitch && (
            <div className="mt-2 px-3 py-2 rounded-lg bg-rose-500/10 border border-rose-500/25 text-[11px] text-rose-600 dark:text-rose-300 flex items-center gap-2">
              <ShieldAlert className="w-4 h-4 text-rose-400 shrink-0" />
              当前全局 Kill Switch 熔断开关处于开启状态，本地网关已切断所有转发通道。
            </div>
          )}
        </section>

        {/* 2. Production Relay TLS Security Config + Multi-Platform Agent Deployment Generator */}
        <div className="grid grid-cols-1 xl:grid-cols-2 gap-5">
          {/* Left: Production Relay & TLS Security Configuration */}
          <form
            onSubmit={handleConnectRelay}
            className="rounded-xl bg-surface border border-line p-4 space-y-3.5 shadow-panel flex flex-col justify-between"
          >
            <div className="space-y-3">
              <div className="flex items-center justify-between gap-2 flex-wrap">
                <h3 className="text-[13px] font-semibold text-ink flex items-center gap-2">
                  <Link2 className="w-4 h-4 text-sky-400" />
                  生产中继与 TLS 1.3 安全配置
                </h3>
                <label className="inline-flex items-center gap-1.5 text-[11px] text-ink-secondary cursor-pointer select-none">
                  <input
                    type="checkbox"
                    checked={singlePort}
                    onChange={(e) => setSinglePort(e.target.checked)}
                    className="rounded accent-sky-500"
                  />
                  单端口复用 (PortMux)
                </label>
              </div>

              <div className={`grid gap-2.5 ${singlePort ? 'grid-cols-1 sm:grid-cols-2' : 'grid-cols-1 sm:grid-cols-3'}`}>
                <div>
                  <label className="block text-[10.5px] text-ink-muted mb-1">
                    中继隧道地址 (Tunnel Addr) *
                  </label>
                  <input
                    required
                    value={tunnelAddr}
                    onChange={(e) => setTunnelAddr(e.target.value)}
                    placeholder="relay.example.com:33000"
                    className="w-full px-2.5 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-sky-400"
                  />
                </div>

                {!singlePort && (
                  <div>
                    <label className="block text-[10.5px] text-ink-muted mb-1">
                      独立控制面地址 (Control Addr)
                    </label>
                    <input
                      value={controlAddr}
                      onChange={(e) => setControlAddr(e.target.value)}
                      placeholder="relay.example.com:33001"
                      className="w-full px-2.5 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-sky-400"
                    />
                  </div>
                )}

                <div>
                  <label className="block text-[10.5px] text-ink-muted mb-1">集群鉴权 Token</label>
                  <div className="relative">
                    <input
                      type={showToken ? 'text' : 'password'}
                      value={token}
                      onChange={(e) => setToken(e.target.value)}
                      placeholder="••••••••"
                      className="w-full pl-2.5 pr-8 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-sky-400"
                    />
                    <button
                      type="button"
                      onClick={() => setShowToken((v) => !v)}
                      className="absolute right-2 top-1/2 -translate-y-1/2 text-ink-muted hover:text-ink"
                    >
                      {showToken ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
                    </button>
                  </div>
                </div>
              </div>

              {/* SHA-256 Pinning Field */}
              <div>
                <label className="block text-[10.5px] text-ink-muted mb-1">
                  TLS SHA-256 证书指纹锁定 (Pinned SHA-256，可选)
                </label>
                <input
                  value={pinnedSha256}
                  onChange={(e) => {
                    const val = e.target.value;
                    setPinnedSha256(val);
                    if (val.trim()) setInsecureSkipVerify(false);
                  }}
                  placeholder="填入 64 位小写 hex SHA-256 指纹以开启 Pinning 锁定"
                  className="w-full px-2.5 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[11.5px] text-ink outline-none focus:border-emerald-400"
                />
              </div>

              {/* Live Relay Cert Fingerprint Box */}
              {stats.certFingerprint && (
                <div className="p-2.5 rounded-lg bg-emerald-500/8 border border-emerald-500/25 space-y-1.5">
                  <div className="flex items-center justify-between gap-2 flex-wrap">
                    <span className="text-[11px] font-medium text-emerald-600 dark:text-emerald-400 flex items-center gap-1.5">
                      <Fingerprint className="w-3.5 h-3.5" />
                      当前活跃中继 TLS 证书 SHA-256 指纹
                    </span>
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={async () => {
                          const ok = await copyToClipboard(stats.certFingerprint || '');
                          if (ok) {
                            setCopiedFp(true);
                            toast('success', '已复制中继 SHA-256 证书指纹');
                            window.setTimeout(() => setCopiedFp(false), 1500);
                          }
                        }}
                        className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-surface hover:bg-elevated border border-line text-[10.5px] text-ink transition-colors"
                      >
                        {copiedFp ? (
                          <Check className="w-3 h-3 text-emerald-400" />
                        ) : (
                          <Copy className="w-3 h-3" />
                        )}
                        复制
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setPinnedSha256(stats.certFingerprint || '');
                          setInsecureSkipVerify(false);
                          toast('info', '已填入 SHA-256 指纹锁定，点击「保存并连接」生效');
                        }}
                        className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-emerald-600 dark:text-emerald-400 text-[10.5px] font-medium transition-colors"
                      >
                        <ShieldCheck className="w-3 h-3" />
                        填入指纹锁定
                      </button>
                    </div>
                  </div>
                  <div className="font-mono text-[10.5px] text-ink-secondary break-all select-text">
                    {stats.certFingerprint}
                  </div>
                </div>
              )}

              <label className="inline-flex items-center gap-2 text-[11.5px] text-ink-secondary cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={insecureSkipVerify}
                  disabled={Boolean(pinnedSha256.trim())}
                  onChange={(e) => setInsecureSkipVerify(e.target.checked)}
                  className="rounded accent-amber-500 disabled:opacity-40"
                />
                <span>跳过 TLS 证书校验 (仅限首次获取自签名证书指纹或内网测试)</span>
              </label>
            </div>

            <div className="flex items-center justify-between gap-2 pt-2 border-t border-line">
              <span className="text-[11px] text-ink-muted truncate">
                {stats.lastError ? (
                  <span className="text-rose-500 dark:text-rose-400">{stats.lastError}</span>
                ) : (
                  '支持主流云服务器 / AWS / 独立 VPS，单核轻松支撑 1,000+ 节点并发。'
                )}
              </span>
              <button
                type="submit"
                disabled={connecting}
                className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] shrink-0 disabled:opacity-50 transition-colors"
              >
                {connecting ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <RefreshCw className="w-3.5 h-3.5" />
                )}
                保存并连接
              </button>
            </div>
          </form>

          {/* Right: Multi-Platform Node Deployment Generator */}
          <div className="rounded-xl bg-surface border border-line p-4 space-y-3 shadow-panel flex flex-col justify-between">
            <div className="space-y-3">
              <div className="flex items-center justify-between gap-2 flex-wrap">
                <h3 className="text-[13px] font-semibold text-ink flex items-center gap-2">
                  <Terminal className="w-4 h-4 text-emerald-400" />
                  多平台 RelayMesh Node 部署命令生成器
                </h3>
                {activeFingerprint && (
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/12 border border-emerald-500/25 text-emerald-600 dark:text-emerald-400 text-[10px] font-mono">
                    <ShieldCheck className="w-3 h-3" />
                    自动含 --pin-sha256
                  </span>
                )}
              </div>

              {/* Platform Tabs */}
              <div className="flex items-center gap-1 bg-canvas p-1 rounded-lg border border-line overflow-x-auto">
                {DEPLOY_TABS.map((tab) => (
                  <button
                    key={tab.id}
                    type="button"
                    onClick={() => setDeployPlatform(tab.id)}
                    className={`px-2.5 py-1 rounded-md text-[11px] font-mono whitespace-nowrap transition-colors ${
                      deployPlatform === tab.id
                        ? 'bg-surface text-sky-600 dark:text-sky-400 font-semibold border border-line shadow-sm'
                        : 'text-ink-muted hover:text-ink border border-transparent'
                    }`}
                  >
                    {tab.label}
                  </button>
                ))}
              </div>

              {/* Quick Customization Fields */}
              <div className="grid grid-cols-3 gap-2">
                <input
                  value={agentName}
                  onChange={(e) => setAgentName(e.target.value)}
                  placeholder="节点名 (--name)"
                  className="px-2.5 py-1.5 rounded-lg bg-canvas border border-line text-[11.5px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400"
                />
                <input
                  value={agentRegion}
                  onChange={(e) => setAgentRegion(e.target.value)}
                  placeholder="区域 (--region)"
                  className="px-2.5 py-1.5 rounded-lg bg-canvas border border-line text-[11.5px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400"
                />
                <input
                  value={agentTags}
                  onChange={(e) => setAgentTags(e.target.value)}
                  placeholder="标签 (--tags)"
                  className="px-2.5 py-1.5 rounded-lg bg-canvas border border-line text-[11.5px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400"
                />
              </div>

              {/* Generated Command Box */}
              <div className="rounded-lg bg-canvas border border-line overflow-hidden">
                <div className="px-3 py-1.5 border-b border-line bg-sidebar/70 flex items-center justify-between gap-2">
                  <span className="text-[10.5px] font-mono text-ink-muted truncate">
                    Relay: {activeRelayAddr}
                  </span>
                  <div className="flex items-center gap-2.5 shrink-0">
                    {(token.trim() || relayConfig.token) && (
                      <label className="inline-flex items-center gap-1 text-[10.5px] text-ink-secondary cursor-pointer select-none">
                        <input
                          type="checkbox"
                          checked={includeRealToken}
                          onChange={(e) => setIncludeRealToken(e.target.checked)}
                          className="rounded accent-sky-500"
                        />
                        明文 Token
                      </label>
                    )}
                    <button
                      type="button"
                      onClick={async () => {
                        const ok = await copyToClipboard(deployCommand);
                        if (ok) {
                          setCopiedDeploy(true);
                          toast('success', '已复制 RelayMesh Node 部署命令');
                          window.setTimeout(() => setCopiedDeploy(false), 1600);
                        }
                      }}
                      className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/25 text-[10.5px] font-medium transition-colors"
                    >
                      {copiedDeploy ? (
                        <Check className="w-3 h-3 text-emerald-400" />
                      ) : (
                        <Copy className="w-3 h-3" />
                      )}
                      {copiedDeploy ? '已复制' : '复制命令'}
                    </button>
                  </div>
                </div>
                <pre className="p-3 font-mono text-[11px] leading-relaxed text-ink overflow-x-auto whitespace-pre-wrap break-all select-text">
                  {deployCommand}
                </pre>
              </div>
            </div>

            <div className="pt-2 border-t border-line text-[11px] text-ink-muted">
              无需在远端设备配置防火墙入站规则；支持 systemd / NSSM 后台常驻与断线自动重连。
            </div>
          </div>
        </div>

        {/* 3. Global Real-Time Stream Audit Log Viewer */}
        <section className="rounded-xl bg-surface border border-line overflow-hidden shadow-panel">
          <div className="px-4 py-3 border-b border-line bg-sidebar/70 flex items-center justify-between gap-3 flex-wrap">
            <div className="flex items-center gap-2">
              <Terminal className="w-4 h-4 text-sky-400" />
              <h3 className="text-[13px] font-semibold text-ink">
                全局实时转发流审计日志 ({filteredLogs.length})
              </h3>
            </div>
            <input
              value={logSearch}
              onChange={(e) => setLogSearch(e.target.value)}
              placeholder="过滤节点 ID、目标域名、协议或状态..."
              className="w-64 px-3 py-1 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-sky-400"
            />
          </div>

          <div className="max-h-[300px] overflow-y-auto">
            <table className="w-full text-left border-collapse">
              <thead className="sticky top-0 bg-sidebar border-b border-line text-[10px] text-ink-muted uppercase">
                <tr>
                  <th className="py-2 px-4 font-medium">时间</th>
                  <th className="py-2 px-3 font-medium">节点通道</th>
                  <th className="py-2 px-3 font-medium">目标主机</th>
                  <th className="py-2 px-3 font-medium">协议</th>
                  <th className="py-2 px-3 font-medium">状态</th>
                  <th className="py-2 px-3 font-medium text-right">建连</th>
                  <th className="py-2 px-4 font-medium text-right">流量 (Rx / Tx)</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line font-mono text-[11px] tabular-nums">
                {filteredLogs.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-10 text-center font-sans text-ink-muted">
                      暂无全局转发流日志
                    </td>
                  </tr>
                ) : (
                  filteredLogs.map((s) => (
                    <tr
                      key={`${s.streamId}-${s.startedAt}`}
                      onClick={() => setSelectedNodeId(s.nodeId)}
                      className="hover:bg-elevated/60 cursor-pointer"
                    >
                      <td className="py-2 px-4 text-ink-muted">{formatTimestamp(s.startedAt)}</td>
                      <td className="py-2 px-3 text-sky-600 dark:text-sky-400">{s.nodeId}</td>
                      <td className="py-2 px-3 text-ink">
                        {s.targetHost}:{s.targetPort}
                      </td>
                      <td className="py-2 px-3 text-ink-secondary">{s.protocol}</td>
                      <td className="py-2 px-3">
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
                      <td className="py-2 px-3 text-right text-ink-secondary">{s.dialMs} ms</td>
                      <td className="py-2 px-4 text-right text-ink-secondary">
                        {formatBytes(s.rxBytes)} / {formatBytes(s.txBytes)}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </div>
  );
};
