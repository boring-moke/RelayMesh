import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  AppWindow,
  ArrowDown,
  ArrowUp,
  Check,
  Copy,
  Globe,
  Monitor,
  Plug,
  ShieldAlert,
  SlidersHorizontal,
  Terminal,
} from 'lucide-react';
import { useLang } from '../i18n';
import type { NodeInfo } from '../types/relaymesh';
import {
  copyToClipboard,
  displayNodeName,
  formatBps,
  getCountryCode,
  getRttTone,
} from '../utils/format';
import { Sparkline } from './Sparkline';

export type NodeViewMode = 'table' | 'grid';

interface VirtualNodeListProps {
  nodes: NodeInfo[];
  viewMode: NodeViewMode;
  selectedNodeId: string | null;
  onSelectNode: (nodeId: string) => void;
  onLaunchBrowser: (nodeId: string) => void;
  onOpenRemoteDesktop?: (nodeId: string) => void;
  onOpenRemoteShell?: (nodeId: string) => void;
  onAllocatePort: (nodeId: string) => void;
  onCopied: (label: string) => void;
  onResetFilters?: () => void;
}

const TABLE_ROW_HEIGHT = 54;
const GRID_ROW_HEIGHT = 204;
const OVERSCAN = 6;

interface NodeRowProps {
  node: NodeInfo;
  selected: boolean;
  onSelect: (id: string) => void;
  onLaunchBrowser: (id: string) => void;
  onOpenRemoteDesktop?: (id: string) => void;
  onOpenRemoteShell?: (id: string) => void;
  onAllocatePort: (id: string) => void;
  onCopy: (text: string, label: string) => void;
}

function isQuickAppAllowed(node: NodeInfo, appId: string): boolean {
  if (node.appPolicies && Object.prototype.hasOwnProperty.call(node.appPolicies, appId)) {
    return Boolean(node.appPolicies[appId]);
  }
  return Array.isArray(node.allowedApps) && node.allowedApps.includes(appId);
}

function formatPlatformLabel(node: NodeInfo): string {
  const os = (node.os || 'linux').toLowerCase();
  const arch = (node.arch || 'amd64').toLowerCase();
  return `${os}/${arch}`;
}

function formatAgentTitle(node: NodeInfo): string {
  const platform = formatPlatformLabel(node);
  const ver = node.agentVersion ? ` · Agent v${node.agentVersion.replace(/^v/, '')}` : '';
  const host = node.hostname ? ` · ${node.hostname}` : '';
  return `${platform}${ver}${host}`;
}

const NodeTableRow: React.FC<NodeRowProps> = React.memo(
  ({ node, selected, onSelect, onLaunchBrowser, onOpenRemoteDesktop, onOpenRemoteShell, onAllocatePort, onCopy }) => {
    const { lang } = useLang();
    const isEn = lang === 'en';
    const canRemoteDesk = node.status !== 'offline' && isQuickAppAllowed(node, 'builtin-remote-desktop');
    const canRemoteShell = node.status !== 'offline' && isQuickAppAllowed(node, 'builtin-remote-shell');
    const [copiedKey, setCopiedKey] = useState(false);
    const rttTone = getRttTone(node.rttMs, node.status);
    const statusDotClass =
      node.status === 'online'
        ? 'bg-emerald-400 glow-online'
        : node.status === 'degraded'
          ? 'bg-amber-400 glow-degraded'
          : 'bg-rose-500 glow-offline';

    const handleCopyPort = (e: React.MouseEvent) => {
      e.stopPropagation();
      const text = `socks5h://127.0.0.1:${node.localPort}`;
      onCopy(text, isEn ? `Port ${node.localPort}` : `端口 ${node.localPort}`);
      setCopiedKey(true);
      window.setTimeout(() => setCopiedKey(false), 1200);
    };

    return (
      <div
        onClick={() => onSelect(node.id)}
        className={`group flex items-center h-[54px] px-4 border-b border-line cursor-pointer transition-colors select-none ${
          selected
            ? 'bg-sky-500/10 border-l-2 border-l-sky-400'
            : 'hover:bg-elevated/70 border-l-2 border-l-transparent'
        }`}
      >
        {/* Status + Name + OS/Arch Platform Pill */}
        <div className="w-[26%] min-w-[205px] pr-3 flex items-center gap-3 overflow-hidden">
          <span className={`w-2 h-2 rounded-full shrink-0 ${statusDotClass}`} />
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-1.5">
              <span className="text-[13px] font-medium text-ink truncate">
                {displayNodeName(node)}
              </span>
              <span
                title={formatAgentTitle(node)}
                className="px-1.5 py-0.5 rounded font-mono text-[10px] bg-elevated text-ink-secondary border border-line shrink-0"
              >
                {formatPlatformLabel(node)}
              </span>
              {node.killSwitch && (
                <span
                  title={isEn ? 'Kill Switch Active' : 'Kill Switch 已熔断'}
                  className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded text-[10px] font-medium bg-rose-500/15 text-rose-500 dark:text-rose-400 border border-rose-500/25 shrink-0"
                >
                  <ShieldAlert className="w-2.5 h-2.5" />
                  {isEn ? 'Cut' : '熔断'}
                </span>
              )}
            </div>
            <div className="text-[11px] text-ink-muted font-mono truncate">
              {node.id} · {node.group || (isEn ? 'Default' : '默认分组')}
              {node.agentVersion ? ` · v${node.agentVersion.replace(/^v/, '')}` : ''}
            </div>
          </div>
        </div>

        {/* Exit IP + Geo */}
        <div className="w-[20%] min-w-[160px] pr-3 overflow-hidden">
          <div className="flex items-center gap-1.5">
            <span className="inline-flex items-center justify-center w-6 h-4 rounded bg-elevated border border-line text-[10px] font-mono font-semibold text-ink-secondary shrink-0">
              {getCountryCode(node.country)}
            </span>
            <span className="text-[12px] font-mono text-ink truncate">
              {node.exitIp || (isEn ? 'Probing...' : '探测中...')}
            </span>
          </div>
          <div className="text-[11px] text-ink-muted truncate mt-0.5">
            {node.city || node.country || (isEn ? 'Unknown Region' : '未知区域')}
            {node.isp ? ` · ${node.isp}` : ''}
          </div>
        </div>

        {/* Dedicated Local Port */}
        <div className="w-[12%] min-w-[108px] pr-2">
          {node.localPort > 0 ? (
            <button
              onClick={handleCopyPort}
              title={isEn ? 'Copy socks5h://127.0.0.1:port' : '点击复制 socks5h://127.0.0.1:端口'}
              className="inline-flex items-center gap-1.5 px-2 py-1 rounded-md bg-elevated hover:bg-subtle border border-line text-[12px] font-mono text-sky-600 dark:text-sky-400 transition-colors"
            >
              <span>:{node.localPort}</span>
              {copiedKey ? (
                <Check className="w-3 h-3 text-emerald-400" />
              ) : (
                <Copy className="w-3 h-3 opacity-60 group-hover:opacity-100" />
              )}
            </button>
          ) : (
            <button
              onClick={(e) => {
                e.stopPropagation();
                onAllocatePort(node.id);
              }}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] text-ink-muted hover:text-ink hover:bg-elevated border border-dashed border-line-strong whitespace-nowrap transition-colors"
            >
              <Plug className="w-3 h-3" />
              {isEn ? 'Bind Port' : '分配端口'}
            </button>
          )}
        </div>

        {/* RTT */}
        <div className="w-[8%] min-w-[74px] pr-2">
          <span
            className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full border text-[11px] font-mono tabular-nums whitespace-nowrap ${rttTone.bg} ${rttTone.text}`}
          >
            {node.status === 'offline' ? (isEn ? 'Offline' : '离线') : node.rttMs > 0 ? `${node.rttMs} ms` : '--'}
          </span>
        </div>

        {/* Live Rx/Tx */}
        <div className="w-[13%] min-w-[106px] pr-2 font-mono text-[11px] tabular-nums">
          <div className="flex items-center gap-1 text-sky-600 dark:text-sky-400">
            <ArrowDown className="w-3 h-3 shrink-0" />
            <span>{formatBps(node.rxBps)}</span>
          </div>
          <div className="flex items-center gap-1 text-emerald-600 dark:text-emerald-400/90 mt-0.5">
            <ArrowUp className="w-3 h-3 shrink-0" />
            <span>{formatBps(node.txBps)}</span>
          </div>
        </div>

        {/* Active Streams & Bound Windows */}
        <div className="w-[8%] min-w-[68px] pr-2 flex items-center gap-2 text-[11px] font-mono tabular-nums text-ink-secondary">
          <span className="inline-flex items-center gap-1" title={isEn ? 'Active Streams' : '活跃转发流'}>
            <Activity className="w-3 h-3 text-ink-muted" />
            {node.activeStreams}
          </span>
          {node.boundInstances > 0 && (
            <span
              title={isEn ? `${node.boundInstances} active window(s)` : `${node.boundInstances} 个运行中窗口`}
              className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-500 dark:text-indigo-400 border border-indigo-500/25"
            >
              <AppWindow className="w-3 h-3" />
              {node.boundInstances}
            </span>
          )}
        </div>

        {/* Quick Actions */}
        <div className="flex-1 min-w-[180px] flex items-center justify-end gap-1 shrink-0">
          <button
            onClick={(e) => {
              e.stopPropagation();
              onLaunchBrowser(node.id);
            }}
            disabled={node.status === 'offline'}
            title={isEn ? 'Launch isolated browser via this exit node' : '一键启动独立隔离浏览器'}
            className="inline-flex items-center gap-1 px-2 py-1 rounded-lg bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/25 text-[11px] font-medium whitespace-nowrap shrink-0 disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            <Globe className="w-3 h-3 shrink-0" />
            <span className="hidden xl:inline">{isEn ? 'Browser' : '浏览器'}</span>
          </button>
          {onOpenRemoteDesktop && (
            <button
              onClick={(e) => {
                e.stopPropagation();
                onOpenRemoteDesktop(node.id);
              }}
              disabled={!canRemoteDesk}
              title={
                canRemoteDesk
                  ? isEn
                    ? 'Open encrypted remote desktop with dynamic passcode'
                    : '输入动态密钥打开加密远程桌面控制'
                  : isEn
                    ? 'Remote desktop not enabled on remote node'
                    : '远端节点未授权远程桌面控制'
              }
              className="inline-flex items-center gap-1 px-2 py-1 rounded-lg bg-indigo-500/15 hover:bg-indigo-500/25 text-indigo-600 dark:text-indigo-300 border border-indigo-500/25 text-[11px] font-medium whitespace-nowrap shrink-0 disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
            >
              <Monitor className="w-3 h-3 shrink-0" />
              <span className="hidden 2xl:inline">{isEn ? 'Desktop' : '桌面'}</span>
            </button>
          )}
          {onOpenRemoteShell && (
            <button
              onClick={(e) => {
                e.stopPropagation();
                onOpenRemoteShell(node.id);
              }}
              disabled={!canRemoteShell}
              title={
                canRemoteShell
                  ? isEn
                    ? 'Open encrypted remote shell with dynamic passcode'
                    : '输入动态密钥打开加密远程命令行控制'
                  : isEn
                    ? 'Remote shell not enabled on remote node'
                    : '远端节点未授权远程命令行控制'
              }
              className="inline-flex items-center gap-1 px-2 py-1 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 text-emerald-700 dark:text-emerald-300 border border-emerald-500/25 text-[11px] font-medium whitespace-nowrap shrink-0 disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
            >
              <Terminal className="w-3 h-3 shrink-0" />
              <span className="hidden 2xl:inline">{isEn ? 'Shell' : '终端'}</span>
            </button>
          )}
          <button
            onClick={(e) => {
              e.stopPropagation();
              onSelect(node.id);
            }}
            title={isEn ? 'Open node inspector panel' : '打开独立通道管理面板'}
            className="inline-flex items-center gap-1 px-2 py-1 rounded-lg bg-elevated hover:bg-subtle text-ink-secondary hover:text-ink border border-line text-[11px] whitespace-nowrap shrink-0 transition-colors"
          >
            <SlidersHorizontal className="w-3 h-3 shrink-0" />
          </button>
        </div>
      </div>
    );
  },
);
NodeTableRow.displayName = 'NodeTableRow';

const NodeGridCard: React.FC<NodeRowProps> = React.memo(
  ({ node, selected, onSelect, onLaunchBrowser, onAllocatePort, onCopy }) => {
    const rttTone = getRttTone(node.rttMs, node.status);
    const statusDotClass =
      node.status === 'online'
        ? 'bg-emerald-400 glow-online'
        : node.status === 'degraded'
          ? 'bg-amber-400 glow-degraded'
          : 'bg-rose-500 glow-offline';

    return (
      <div
        onClick={() => onSelect(node.id)}
        className={`h-[188px] rounded-xl p-3.5 bg-surface border cursor-pointer transition-all flex flex-col justify-between select-none ${
          selected
            ? 'border-sky-400/70 ring-1 ring-sky-400/30 shadow-glow'
            : 'border-line hover:border-line-strong hover:bg-elevated/40'
        }`}
      >
        {/* Top Row */}
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-1.5">
              <span className={`w-2 h-2 rounded-full shrink-0 ${statusDotClass}`} />
              <span className="text-[13px] font-semibold text-ink truncate">
                {displayNodeName(node)}
              </span>
              <span
                title={formatAgentTitle(node)}
                className="px-1.5 py-0.5 rounded font-mono text-[10px] bg-elevated text-ink-secondary border border-line shrink-0"
              >
                {formatPlatformLabel(node)}
              </span>
              {node.killSwitch && (
                <span className="px-1.5 py-0.5 rounded text-[10px] bg-rose-500/15 text-rose-500 dark:text-rose-400 border border-rose-500/25 shrink-0">
                  熔断
                </span>
              )}
            </div>
            <div className="flex items-center gap-1.5 mt-1 text-[11px] text-ink-secondary">
              <span className="px-1.5 py-0.5 rounded bg-elevated border border-line font-mono text-[10px] shrink-0">
                {getCountryCode(node.country)}
              </span>
              <span className="font-mono text-ink truncate">{node.exitIp || '探测中...'}</span>
              <span className="text-ink-muted truncate">
                · {node.city || node.country || '未知'}
              </span>
            </div>
          </div>

          <span
            className={`px-2 py-0.5 rounded-full border text-[11px] font-mono tabular-nums shrink-0 ${rttTone.bg} ${rttTone.text}`}
          >
            {node.status === 'offline' ? '离线' : node.rttMs > 0 ? `${node.rttMs}ms` : '--'}
          </span>
        </div>

        {/* Live Sparkline */}
        <div className="my-1.5 px-1.5 py-1 rounded-lg bg-canvas/70 border border-line/70">
          <Sparkline rxData={node.historyRx} txData={node.historyTx} height={36} />
          <div className="flex items-center justify-between mt-1 text-[10px] font-mono tabular-nums">
            <span className="text-sky-600 dark:text-sky-400">↓ {formatBps(node.rxBps)}</span>
            <span className="text-emerald-600 dark:text-emerald-400">↑ {formatBps(node.txBps)}</span>
            <span className="text-ink-muted">流 {node.activeStreams}</span>
          </div>
        </div>

        {/* Footer Controls */}
        <div className="flex items-center justify-between gap-2 pt-0.5">
          {node.localPort > 0 ? (
            <button
              onClick={(e) => {
                e.stopPropagation();
                onCopy(`socks5h://127.0.0.1:${node.localPort}`, `端口 ${node.localPort}`);
              }}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-md bg-elevated hover:bg-subtle border border-line text-[11px] font-mono text-sky-600 dark:text-sky-400 transition-colors"
            >
              :{node.localPort}
              <Copy className="w-2.5 h-2.5 opacity-70" />
            </button>
          ) : (
            <button
              onClick={(e) => {
                e.stopPropagation();
                onAllocatePort(node.id);
              }}
              className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] text-ink-muted hover:text-ink border border-dashed border-line-strong whitespace-nowrap transition-colors"
            >
              <Plug className="w-3 h-3" />
              绑定端口
            </button>
          )}

          <div className="flex items-center gap-1.5 shrink-0">
            {node.boundInstances > 0 && (
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-500 dark:text-indigo-400 text-[10px] font-mono">
                <AppWindow className="w-3 h-3" />
                {node.boundInstances}
              </span>
            )}
            <button
              onClick={(e) => {
                e.stopPropagation();
                onLaunchBrowser(node.id);
              }}
              disabled={node.status === 'offline'}
              className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/25 text-[11px] font-medium whitespace-nowrap shrink-0 disabled:opacity-40 transition-colors"
            >
              <Globe className="w-3 h-3" />
              浏览器
            </button>
          </div>
        </div>
      </div>
    );
  },
);
NodeGridCard.displayName = 'NodeGridCard';

export const VirtualNodeList: React.FC<VirtualNodeListProps> = ({
  nodes,
  viewMode,
  selectedNodeId,
  onSelectNode,
  onLaunchBrowser,
  onOpenRemoteDesktop,
  onOpenRemoteShell,
  onAllocatePort,
  onCopied,
  onResetFilters,
}) => {
  const { lang } = useLang();
  const isEn = lang === 'en';
  const containerRef = useRef<HTMLDivElement | null>(null);
  const rafRef = useRef<number | null>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewport, setViewport] = useState({ width: 1100, height: 600 });

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const updateSize = () => {
      setViewport({ width: el.clientWidth, height: el.clientHeight });
    };
    updateSize();
    const ro = new ResizeObserver(updateSize);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const handleScroll = useCallback((e: React.UIEvent<HTMLDivElement>) => {
    const nextTop = e.currentTarget.scrollTop;
    if (rafRef.current !== null) return;
    rafRef.current = requestAnimationFrame(() => {
      rafRef.current = null;
      setScrollTop(nextTop);
    });
  }, []);

  useEffect(() => {
    return () => {
      if (rafRef.current !== null) cancelAnimationFrame(rafRef.current);
    };
  }, []);

  const handleCopy = useCallback(
    async (text: string, label: string) => {
      const ok = await copyToClipboard(text);
      if (ok) onCopied(label);
    },
    [onCopied],
  );

  const columns = useMemo(() => {
    if (viewMode === 'table') return 1;
    if (viewport.width >= 1120) return 3;
    if (viewport.width >= 720) return 2;
    return 1;
  }, [viewMode, viewport.width]);

  const rowHeight = viewMode === 'table' ? TABLE_ROW_HEIGHT : GRID_ROW_HEIGHT;
  const totalRows = Math.ceil(nodes.length / columns);
  const totalHeight = totalRows * rowHeight;

  const startRow = Math.max(0, Math.floor(scrollTop / rowHeight) - OVERSCAN);
  const visibleRowCount = Math.ceil(viewport.height / rowHeight) + OVERSCAN * 2;
  const endRow = Math.min(totalRows, startRow + visibleRowCount);

  if (nodes.length === 0) {
    return (
      <div className="flex-1 flex flex-col items-center justify-center text-center p-12 text-ink-muted">
        <div className="w-12 h-12 rounded-2xl bg-elevated border border-line flex items-center justify-center mb-3">
          <Globe className="w-5 h-5 text-ink-secondary" />
        </div>
        <p className="text-[14px] font-medium text-ink">
          {isEn ? 'No remote nodes match your filters' : '没有符合当前筛选条件的远端通道'}
        </p>
        <p className="text-[12px] mt-1">
          {isEn
            ? 'Adjust search terms, status filter, or group selection.'
            : '请调整搜索关键词、状态筛选或分组标签。'}
        </p>
        {onResetFilters && (
          <button
            onClick={onResetFilters}
            className="mt-4 px-3.5 py-1.5 rounded-lg bg-surface hover:bg-elevated border border-line text-[12px] text-ink transition-colors"
          >
            {isEn ? 'Reset Filters' : '重置全部筛选条件'}
          </button>
        )}
      </div>
    );
  }

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {viewMode === 'table' && (
        <div className="flex items-center h-9 px-4 bg-sidebar/90 border-b border-line text-[11px] font-medium text-ink-muted uppercase tracking-wider shrink-0 select-none">
          <div className="w-[26%] min-w-[205px] pr-3">{isEn ? 'Node / Platform' : '远端通道 / 平台'}</div>
          <div className="w-[20%] min-w-[160px] pr-3">{isEn ? 'Exit IP / Region / ISP' : '出口 IP / 区域 / ISP'}</div>
          <div className="w-[12%] min-w-[108px] pr-2">{isEn ? 'Local Port' : '专属本地端口'}</div>
          <div className="w-[8%] min-w-[74px] pr-2">{isEn ? 'RTT' : 'RTT 延迟'}</div>
          <div className="w-[13%] min-w-[106px] pr-2">{isEn ? 'Throughput (Rx / Tx)' : '实时吞吐 (Rx / Tx)'}</div>
          <div className="w-[8%] min-w-[68px] pr-2">{isEn ? 'Streams' : '流 / 窗口'}</div>
          <div className="flex-1 min-w-[180px] text-right">{isEn ? 'Quick Actions' : '快捷操作'}</div>
        </div>
      )}

      <div
        ref={containerRef}
        onScroll={handleScroll}
        className="flex-1 overflow-y-auto overflow-x-hidden relative will-change-scroll"
      >
        <div style={{ height: totalHeight, position: 'relative', width: '100%' }}>
          {Array.from({ length: Math.max(0, endRow - startRow) }, (_, offset) => {
            const rowIndex = startRow + offset;
            const top = rowIndex * rowHeight;

            if (viewMode === 'table') {
              const node = nodes[rowIndex];
              if (!node) return null;
              return (
                <div
                  key={node.id}
                  style={{
                    position: 'absolute',
                    top,
                    left: 0,
                    right: 0,
                    height: TABLE_ROW_HEIGHT,
                  }}
                >
                  <NodeTableRow
                    node={node}
                    selected={selectedNodeId === node.id}
                    onSelect={onSelectNode}
                    onLaunchBrowser={onLaunchBrowser}
                    onOpenRemoteDesktop={onOpenRemoteDesktop}
                    onOpenRemoteShell={onOpenRemoteShell}
                    onAllocatePort={onAllocatePort}
                    onCopy={handleCopy}
                  />
                </div>
              );
            }

            const sliceStart = rowIndex * columns;
            const rowNodes = nodes.slice(sliceStart, sliceStart + columns);
            return (
              <div
                key={`grid-row-${rowIndex}`}
                style={{
                  position: 'absolute',
                  top,
                  left: 0,
                  right: 0,
                  height: GRID_ROW_HEIGHT,
                }}
                className="px-4 py-2 grid gap-3"
              >
                <div
                  className="grid gap-3 w-full"
                  style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}
                >
                  {rowNodes.map((node) => (
                    <NodeGridCard
                      key={node.id}
                      node={node}
                      selected={selectedNodeId === node.id}
                      onSelect={onSelectNode}
                      onLaunchBrowser={onLaunchBrowser}
                      onAllocatePort={onAllocatePort}
                      onCopy={handleCopy}
                    />
                  ))}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
};
