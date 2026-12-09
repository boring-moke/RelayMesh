import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AppWindow,
  Boxes,
  Command,
  CornerDownLeft,
  Gauge,
  Globe,
  Layers,
  LayoutGrid,
  Moon,
  Network,
  Puzzle,
  RefreshCw,
  Search,
  Server,
  ShieldAlert,
  Sun,
} from 'lucide-react';
import { api } from '../api/bridge';
import { useRelay } from '../store/RelayContext';
import type { NavViewId, NodeInfo } from '../types/relaymesh';
import { displayNodeName } from '../utils/format';

interface CommandItem {
  id: string;
  section: 'nodes' | 'nav' | 'actions';
  title: string;
  subtitle?: string;
  badge?: string;
  icon: React.ReactNode;
  node?: NodeInfo;
  run: () => void;
}

export const CommandPalette: React.FC = () => {
  const {
    commandPaletteOpen,
    setCommandPaletteOpen,
    nodes,
    stats,
    theme,
    toggleTheme,
    setActiveView,
    setSelectedNodeId,
    launchDefaultBrowser,
    refreshAll,
    toast,
  } = useRelay();

  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (commandPaletteOpen) {
      setQuery('');
      setActiveIndex(0);
      requestAnimationFrame(() => inputRef.current?.focus());
    }
  }, [commandPaletteOpen]);

  const close = () => setCommandPaletteOpen(false);

  const items = useMemo<CommandItem[]>(() => {
    const q = query.trim().toLowerCase();
    const out: CommandItem[] = [];

    // 1. Matching Nodes (capped at 10 for 60fps instant response at 1,000+ nodes)
    const matchedNodes: NodeInfo[] = [];
    for (let i = 0; i < nodes.length; i++) {
      const n = nodes[i];
      if (!q) {
        if (matchedNodes.length < 6) matchedNodes.push(n);
        continue;
      }
      const hay = `${n.id} ${n.alias} ${n.name} ${n.exitIp} ${n.country} ${n.city} ${n.group} ${n.os}/${n.arch} ${n.localPort} ${n.tags.join(' ')}`.toLowerCase();
      if (hay.includes(q)) {
        matchedNodes.push(n);
        if (matchedNodes.length >= 10) break;
      }
    }

    for (const n of matchedNodes) {
      out.push({
        id: `node:${n.id}`,
        section: 'nodes',
        title: displayNodeName(n),
        subtitle: `${n.exitIp || '--'} · ${n.city || n.country || n.os + '/' + n.arch}${n.localPort ? ` · :${n.localPort}` : ''}`,
        badge: n.status === 'offline' ? '离线' : n.rttMs > 0 ? `${n.rttMs}ms` : '在线',
        icon: (
          <span
            className={`w-2 h-2 rounded-full ${
              n.status === 'online'
                ? 'bg-emerald-400'
                : n.status === 'degraded'
                  ? 'bg-amber-400'
                  : 'bg-rose-500'
            }`}
          />
        ),
        node: n,
        run: () => {
          setActiveView('channels');
          setSelectedNodeId(n.id);
          close();
        },
      });
    }

    // 2. Navigation Views
    const navEntries: Array<{ id: NavViewId; title: string; subtitle: string; icon: React.ReactNode }> = [
      {
        id: 'channels',
        title: '跳转：通道总控台 (Channels)',
        subtitle: '管理 1,000+ 远端节点通道与实时指标',
        icon: <Server className="w-4 h-4 text-sky-400" />,
      },
      {
        id: 'windows',
        title: '跳转：窗口与实例管理 (Windows)',
        subtitle: '集中平铺、置顶与关闭所有隔离应用窗口',
        icon: <AppWindow className="w-4 h-4 text-indigo-400" />,
      },
      {
        id: 'apps',
        title: '跳转：多应用中心 (App Registry)',
        subtitle: '注册浏览器、CLI、Python 与自定义代理应用',
        icon: <Boxes className="w-4 h-4 text-emerald-400" />,
      },
      {
        id: 'extensions',
        title: '跳转：功能扩展与接入平台 (Extensions Hub)',
        subtitle: 'Local API Key、动态插件槽位与 WebSocket 事件流',
        icon: <Puzzle className="w-4 h-4 text-violet-400" />,
      },
      {
        id: 'topology',
        title: '跳转：中继拓扑监控 (Topology)',
        subtitle: '生产中继 TLS 配置、跨平台 Agent 部署命令与全局流审计',
        icon: <Network className="w-4 h-4 text-amber-400" />,
      },
    ];

    for (const nav of navEntries) {
      if (!q || `${nav.title} ${nav.subtitle} ${nav.id}`.toLowerCase().includes(q)) {
        out.push({
          id: `nav:${nav.id}`,
          section: 'nav',
          title: nav.title,
          subtitle: nav.subtitle,
          icon: nav.icon,
          run: () => {
            setActiveView(nav.id);
            close();
          },
        });
      }
    }

    // 3. Global Production Power Actions
    const actions: CommandItem[] = [
      {
        id: 'act:probe-all',
        section: 'actions',
        title: '全节点实时延迟测速 (Probe All Nodes)',
        subtitle: '并发探测当前集群全部在线远端通道的端到端 RTT',
        icon: <Gauge className="w-4 h-4 text-emerald-400" />,
        run: async () => {
          close();
          try {
            const count = await api.probeAllNodes();
            toast('success', '全节点测速完成', `已完成 ${count} 个在线节点的延迟探测`);
          } catch (err) {
            toast('error', '全节点测速失败', err instanceof Error ? err.message : String(err));
          }
        },
      },
      {
        id: 'act:tile',
        section: 'actions',
        title: '一键平铺所有活动隔离窗口 (Tile Windows)',
        subtitle: '自动按网格排列全部绑定通道的浏览器与客户端窗口',
        icon: <LayoutGrid className="w-4 h-4 text-sky-400" />,
        run: async () => {
          close();
          try {
            await api.tileInstanceWindows();
            toast('success', '已发送平铺窗口指令');
          } catch (err) {
            toast('error', '平铺窗口失败', err instanceof Error ? err.message : String(err));
          }
        },
      },
      {
        id: 'act:killswitch',
        section: 'actions',
        title: stats.globalKillSwitch
          ? '解除全局紧急熔断 (Disable Global Kill Switch)'
          : '开启全局紧急熔断 (Enable Global Kill Switch)',
        subtitle: '立即阻断/恢复本机所有通道的出站转发流量',
        icon: <ShieldAlert className="w-4 h-4 text-rose-400" />,
        run: async () => {
          close();
          try {
            const next = !stats.globalKillSwitch;
            await api.setGlobalKillSwitch(next);
            toast(
              next ? 'warning' : 'success',
              next ? '已开启全局 Kill Switch' : '已解除全局 Kill Switch',
            );
          } catch (err) {
            toast('error', '切换熔断开关失败', err instanceof Error ? err.message : String(err));
          }
        },
      },
      {
        id: 'act:refresh',
        section: 'actions',
        title: '刷新集群状态与节点快照 (Refresh Cluster)',
        subtitle: '重新同步节点列表、中继配置、运行窗口与扩展状态',
        icon: <RefreshCw className="w-4 h-4 text-sky-400" />,
        run: async () => {
          close();
          await refreshAll();
          toast('info', '已刷新全部集群状态');
        },
      },
      {
        id: 'act:theme',
        section: 'actions',
        title: theme === 'dark' ? '切换为浅色主题 (Crisp Light)' : '切换为深色主题 (Obsidian Dark)',
        subtitle: '即时切换桌面端视觉主题',
        icon:
          theme === 'dark' ? (
            <Sun className="w-4 h-4 text-amber-400" />
          ) : (
            <Moon className="w-4 h-4 text-sky-400" />
          ),
        run: () => {
          toggleTheme();
          close();
        },
      },
    ];

    for (const a of actions) {
      if (!q || `${a.title} ${a.subtitle}`.toLowerCase().includes(q)) {
        out.push(a);
      }
    }

    return out;
  }, [
    query,
    nodes,
    stats.globalKillSwitch,
    theme,
    toggleTheme,
    setActiveView,
    setSelectedNodeId,
    refreshAll,
    toast,
  ]);

  useEffect(() => {
    setActiveIndex(0);
  }, [query]);

  if (!commandPaletteOpen) return null;

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIndex((i) => Math.min(items.length - 1, i + 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIndex((i) => Math.max(0, i - 1));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const target = items[activeIndex];
      if (!target) return;
      if (e.shiftKey && target.node) {
        close();
        void launchDefaultBrowser(target.node.id);
      } else {
        target.run();
      }
    } else if (e.key === 'Escape') {
      close();
    }
  };

  return (
    <div className="fixed inset-0 z-[80] flex items-start justify-center pt-[12vh] px-4">
      <div onClick={close} className="absolute inset-0 bg-black/55 glass-surface" />
      <div
        onKeyDown={handleKeyDown}
        className="relative w-full max-w-[620px] rounded-2xl bg-surface border border-line-strong shadow-drawer overflow-hidden animate-modal-in"
      >
        {/* Search Input */}
        <div className="flex items-center gap-3 px-4 py-3.5 border-b border-line">
          <Search className="w-4 h-4 text-sky-400 shrink-0" />
          <input
            ref={inputRef}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索 1,000+ 节点、出口 IP、端口、视图或执行快捷命令..."
            className="flex-1 bg-transparent text-[14px] text-ink placeholder:text-ink-muted outline-none"
          />
          <kbd className="px-1.5 py-0.5 rounded bg-elevated border border-line text-[10px] font-mono text-ink-muted">
            ESC
          </kbd>
        </div>

        {/* Results */}
        <div className="max-h-[420px] overflow-y-auto py-2">
          {items.length === 0 ? (
            <div className="py-10 text-center text-[13px] text-ink-muted">
              没有找到匹配「{query}」的通道或命令
            </div>
          ) : (
            items.map((item, idx) => {
              const active = idx === activeIndex;
              const prevSection = idx > 0 ? items[idx - 1].section : null;
              const showHeader = item.section !== prevSection;
              const sectionLabel =
                item.section === 'nodes'
                  ? '远端通道 (Enter 打开管理 · Shift+Enter 启动浏览器)'
                  : item.section === 'nav'
                    ? '工作区导航'
                    : '快捷操作';

              return (
                <React.Fragment key={item.id}>
                  {showHeader && (
                    <div className="px-4 pt-2 pb-1 text-[10px] font-semibold text-ink-muted uppercase tracking-wider flex items-center gap-1.5">
                      <Layers className="w-3 h-3" />
                      {sectionLabel}
                    </div>
                  )}
                  <div
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={() => item.run()}
                    className={`mx-2 px-3 py-2 rounded-lg cursor-pointer flex items-center gap-3 transition-colors ${
                      active ? 'bg-sky-500/15 text-ink' : 'text-ink-secondary hover:bg-elevated'
                    }`}
                  >
                    <div className="w-6 h-6 rounded-md bg-elevated border border-line flex items-center justify-center shrink-0">
                      {item.icon}
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="text-[13px] font-medium text-ink truncate">{item.title}</div>
                      {item.subtitle && (
                        <div className="text-[11px] text-ink-muted font-mono truncate">
                          {item.subtitle}
                        </div>
                      )}
                    </div>
                    {item.badge && (
                      <span className="px-2 py-0.5 rounded-full bg-elevated border border-line text-[10px] font-mono text-ink-secondary shrink-0">
                        {item.badge}
                      </span>
                    )}
                    {item.node && active && (
                      <button
                        onClick={(e) => {
                          e.stopPropagation();
                          close();
                          void launchDefaultBrowser(item.node!.id);
                        }}
                        className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-sky-500/20 text-sky-600 dark:text-sky-300 border border-sky-500/30 text-[10px] shrink-0"
                      >
                        <Globe className="w-3 h-3" />
                        浏览器
                      </button>
                    )}
                  </div>
                </React.Fragment>
              );
            })
          )}
        </div>

        {/* Footer Hints */}
        <div className="px-4 py-2 bg-sidebar/90 border-t border-line flex items-center justify-between text-[11px] text-ink-muted">
          <div className="flex items-center gap-3">
            <span className="inline-flex items-center gap-1">
              <CornerDownLeft className="w-3 h-3" /> 执行 / 管理
            </span>
            <span className="inline-flex items-center gap-1">
              <Command className="w-3 h-3" /> Shift+Enter 极速开浏览器
            </span>
          </div>
          <span className="font-mono">总节点 {nodes.length}</span>
        </div>
      </div>
    </div>
  );
};
