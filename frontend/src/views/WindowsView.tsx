import React, { useMemo, useState } from 'react';
import {
  AppWindow,
  Copy,
  Focus,
  Globe,
  LayoutGrid,
  Play,
  Plus,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Square,
  Terminal,
  X,
} from 'lucide-react';
import { api } from '../api/bridge';
import { useRelay } from '../store/RelayContext';
import { copyToClipboard, displayNodeName, formatRelativeUptime } from '../utils/format';

export const WindowsView: React.FC = () => {
  const {
    instances,
    nodes,
    apps,
    setSelectedNodeId,
    refreshInstances,
    launchApp,
    toast,
  } = useRelay();

  const [search, setSearch] = useState('');
  const [launchModalOpen, setLaunchModalOpen] = useState(false);
  const [selectedAppId, setSelectedAppId] = useState('');
  const [selectedTargetNodeId, setSelectedTargetNodeId] = useState('');
  const [startUrl, setStartUrl] = useState('https://ip.sb');
  const [launching, setLaunching] = useState(false);

  const onlineNodes = useMemo(
    () => nodes.filter((n) => n.status !== 'offline'),
    [nodes],
  );

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return instances.filter((inst) => {
      if (!q) return true;
      return `${inst.appName} ${inst.nodeName} ${inst.nodeId} ${inst.exitIp} ${inst.localPort} ${inst.pid} ${inst.windowTitle ?? ''}`
        .toLowerCase()
        .includes(q);
    });
  }, [instances, search]);

  const runningCount = instances.filter((i) => i.status === 'running').length;

  const openLaunchModal = () => {
    setSelectedAppId(apps[0]?.id ?? '');
    setSelectedTargetNodeId(onlineNodes[0]?.id ?? '');
    setStartUrl(apps[0]?.browserOptions?.startUrl || 'https://ip.sb');
    setLaunchModalOpen(true);
  };

  const handleLaunchSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedAppId || !selectedTargetNodeId) return;
    setLaunching(true);
    try {
      await launchApp(selectedAppId, selectedTargetNodeId, startUrl.trim());
      setLaunchModalOpen(false);
    } finally {
      setLaunching(false);
    }
  };

  const handleTileAll = async () => {
    try {
      await api.tileInstanceWindows();
      toast('success', '已自动平铺排列全部隔离窗口');
    } catch (err) {
      toast('error', '平铺窗口失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleFocus = async (instanceId: string, name: string) => {
    try {
      await api.focusInstanceWindow(instanceId);
      toast('info', '已置顶聚焦窗口', name);
    } catch (err) {
      toast('error', '置顶聚焦失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleStop = async (instanceId: string, name: string) => {
    try {
      await api.stopInstance(instanceId);
      await refreshInstances();
      toast('info', '已终止并关闭窗口实例', name);
    } catch (err) {
      toast('error', '关闭实例失败', err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {/* Header Bar */}
      <div className="px-6 py-4 border-b border-line bg-sidebar/50 shrink-0 flex items-center justify-between gap-4 flex-wrap">
        <div>
          <h2 className="text-[16px] font-semibold text-ink flex items-center gap-2">
            <AppWindow className="w-4 h-4 text-indigo-400" />
            多窗口与隔离应用实例管理器
            <span className="px-2 py-0.5 rounded-full bg-indigo-500/15 border border-indigo-500/25 text-indigo-600 dark:text-indigo-400 text-[11px] font-mono">
              {runningCount} 运行中
            </span>
          </h2>
          <p className="text-[12px] text-ink-muted mt-0.5">
            每个应用窗口绑定独立远端通道与隔离目录，支持一键多窗平铺、置顶聚焦与进程回收。
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={() => void refreshInstances()}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-surface hover:bg-elevated border border-line text-[12px] text-ink-secondary hover:text-ink transition-colors"
          >
            <RefreshCw className="w-3.5 h-3.5" />
            刷新状态
          </button>
          <button
            onClick={handleTileAll}
            disabled={runningCount === 0}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-indigo-500/15 hover:bg-indigo-500/25 text-indigo-600 dark:text-indigo-300 border border-indigo-500/30 text-[12px] font-medium disabled:opacity-40 transition-colors"
          >
            <LayoutGrid className="w-3.5 h-3.5" />
            一键平铺窗口
          </button>
          <button
            onClick={openLaunchModal}
            disabled={onlineNodes.length === 0 || apps.length === 0}
            className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] disabled:opacity-40 transition-colors"
          >
            <Plus className="w-3.5 h-3.5" />
            启动新隔离窗口
          </button>
        </div>
      </div>

      {/* Filter Bar */}
      <div className="px-6 py-3 border-b border-line bg-canvas/70 shrink-0 flex items-center gap-3">
        <div className="relative flex-1 max-w-md">
          <Search className="w-3.5 h-3.5 text-ink-muted absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="筛选应用名、绑定的通道、出口 IP、端口号或 PID..."
            className="w-full pl-8 pr-3 py-1.5 rounded-lg bg-surface border border-line text-[12px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400"
          />
        </div>
        <div className="text-[11px] font-mono text-ink-muted ml-auto">
          共 {filtered.length} 个实例
        </div>
      </div>

      {/* Instance Cards Grid */}
      <div className="flex-1 overflow-y-auto p-6">
        {filtered.length === 0 ? (
          <div className="h-full min-h-[280px] rounded-2xl border border-dashed border-line flex flex-col items-center justify-center text-center p-10">
            <div className="w-12 h-12 rounded-2xl bg-surface border border-line flex items-center justify-center mb-3">
              <AppWindow className="w-5 h-5 text-ink-muted" />
            </div>
            <p className="text-[14px] font-medium text-ink">当前没有运行中的隔离应用窗口</p>
            <p className="text-[12px] text-ink-muted mt-1 max-w-md">
              {onlineNodes.length === 0
                ? '请先在通道总控台连接中继并接入至少一个在线远端节点，即可启动绑定隔离窗口。'
                : '点击右上角「启动新隔离窗口」或在通道总控台中点击任意远端节点的「浏览器」按钮，即可启动全隔离多窗口。'}
            </p>
            {onlineNodes.length > 0 && apps.length > 0 && (
              <button
                onClick={openLaunchModal}
                className="mt-4 inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px]"
              >
                <Play className="w-3.5 h-3.5" />
                立即启动一个隔离窗口
              </button>
            )}
          </div>
        ) : (
          <div className="grid grid-cols-1 lg:grid-cols-2 2xl:grid-cols-3 gap-4">
            {filtered.map((inst) => {
              const isBrowser = inst.category === 'browser';
              return (
                <div
                  key={inst.instanceId}
                  className="rounded-xl bg-surface border border-line hover:border-line-strong p-4 flex flex-col justify-between gap-3.5 shadow-panel transition-colors"
                >
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex items-center gap-2.5 min-w-0">
                        <div
                          className={`w-9 h-9 rounded-lg flex items-center justify-center border shrink-0 ${
                            isBrowser
                              ? 'bg-sky-500/15 border-sky-500/25 text-sky-500 dark:text-sky-400'
                              : 'bg-emerald-500/15 border-emerald-500/25 text-emerald-500 dark:text-emerald-400'
                          }`}
                        >
                          {isBrowser ? (
                            <Globe className="w-4 h-4" />
                          ) : (
                            <Terminal className="w-4 h-4" />
                          )}
                        </div>
                        <div className="min-w-0">
                          <div className="text-[13px] font-semibold text-ink truncate">
                            {inst.appName}
                          </div>
                          <div className="text-[11px] text-ink-muted truncate">
                            {inst.windowTitle || inst.instanceId}
                          </div>
                        </div>
                      </div>

                      <span
                        className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-medium border shrink-0 ${
                          inst.status === 'running'
                            ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25'
                            : 'bg-rose-500/15 text-rose-600 dark:text-rose-400 border-rose-500/25'
                        }`}
                      >
                        <span
                          className={`w-1.5 h-1.5 rounded-full ${
                            inst.status === 'running' ? 'bg-emerald-400 animate-pulse' : 'bg-rose-500'
                          }`}
                        />
                        {inst.status === 'running' ? '运行中' : inst.status}
                      </span>
                    </div>

                    {/* Binding Metadata */}
                    <div className="mt-3 p-2.5 rounded-lg bg-canvas/70 border border-line space-y-1.5 text-[11px]">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-ink-muted">绑定远端通道</span>
                        <button
                          onClick={() => setSelectedNodeId(inst.nodeId)}
                          className="font-medium text-sky-600 dark:text-sky-400 hover:underline truncate max-w-[200px]"
                        >
                          {inst.nodeName || inst.nodeId}
                        </button>
                      </div>
                      <div className="flex items-center justify-between gap-2 font-mono">
                        <span className="text-ink-muted font-sans">出口 IP / PID</span>
                        <span className="text-ink">
                          {inst.exitIp || '--'} · PID {inst.pid}
                        </span>
                      </div>
                      <div className="flex items-center justify-between gap-2 font-mono">
                        <span className="text-ink-muted font-sans">专属代理入口</span>
                        <button
                          onClick={async () => {
                            const ok = await copyToClipboard(inst.proxyUrl);
                            if (ok) toast('success', '已复制代理地址', inst.proxyUrl);
                          }}
                          className="inline-flex items-center gap-1 text-sky-600 dark:text-sky-400 hover:underline"
                        >
                          {inst.proxyUrl || `:${inst.localPort}`}
                          <Copy className="w-3 h-3 opacity-70" />
                        </button>
                      </div>
                      {inst.profileDir && (
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-ink-muted shrink-0">隔离目录</span>
                          <span
                            className="font-mono text-[10px] text-ink-secondary truncate"
                            title={inst.profileDir}
                          >
                            {inst.profileDir}
                          </span>
                        </div>
                      )}
                    </div>
                  </div>

                  {/* Card Footer Actions */}
                  <div className="flex items-center justify-between gap-2 pt-1 border-t border-line">
                    <span className="text-[11px] font-mono text-ink-muted">
                      运行 {formatRelativeUptime(inst.startedAt)}
                    </span>
                    <div className="flex items-center gap-1.5">
                      <button
                        onClick={() => setSelectedNodeId(inst.nodeId)}
                        title="管理对应远端通道"
                        className="p-1.5 rounded-lg bg-elevated hover:bg-subtle border border-line text-ink-secondary hover:text-ink transition-colors"
                      >
                        <SlidersHorizontal className="w-3.5 h-3.5" />
                      </button>
                      <button
                        onClick={() => void handleFocus(inst.instanceId, inst.appName)}
                        className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-elevated hover:bg-subtle border border-line text-[11px] font-medium text-ink transition-colors"
                      >
                        <Focus className="w-3 h-3 text-sky-400" />
                        置顶聚焦
                      </button>
                      <button
                        onClick={() => void handleStop(inst.instanceId, inst.appName)}
                        className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-rose-500/10 hover:bg-rose-500/20 border border-rose-500/25 text-[11px] font-medium text-rose-600 dark:text-rose-400 transition-colors"
                      >
                        <Square className="w-3 h-3" />
                        关闭
                      </button>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* Quick Launch Modal */}
      {launchModalOpen && (
        <div className="fixed inset-0 z-[70] flex items-center justify-center p-4">
          <div
            onClick={() => setLaunchModalOpen(false)}
            className="absolute inset-0 bg-black/55 glass-surface"
          />
          <form
            onSubmit={handleLaunchSubmit}
            className="relative w-full max-w-md rounded-2xl bg-surface border border-line-strong shadow-drawer p-5 space-y-4 animate-modal-in"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-[15px] font-semibold text-ink">启动新的通道绑定隔离窗口</h3>
              <button
                type="button"
                onClick={() => setLaunchModalOpen(false)}
                className="text-ink-muted hover:text-ink"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="space-y-3">
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">选择应用模板</label>
                <select
                  value={selectedAppId}
                  onChange={(e) => {
                    const id = e.target.value;
                    setSelectedAppId(id);
                    const found = apps.find((a) => a.id === id);
                    if (found?.browserOptions?.startUrl) {
                      setStartUrl(found.browserOptions.startUrl);
                    }
                  }}
                  className="w-full px-3 py-2 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-sky-400"
                >
                  {apps.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name} ({a.adapterMode})
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label className="block text-[11px] text-ink-muted mb-1">绑定远端节点通道</label>
                <select
                  value={selectedTargetNodeId}
                  onChange={(e) => setSelectedTargetNodeId(e.target.value)}
                  className="w-full px-3 py-2 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-sky-400"
                >
                  {onlineNodes.slice(0, 200).map((n) => (
                    <option key={n.id} value={n.id}>
                      {displayNodeName(n)} — {n.exitIp || n.id} ({n.city || n.country || n.os})
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label className="block text-[11px] text-ink-muted mb-1">
                  启动目标 URL (仅浏览器类应用生效，可选)
                </label>
                <input
                  value={startUrl}
                  onChange={(e) => setStartUrl(e.target.value)}
                  placeholder="https://ip.sb"
                  className="w-full px-3 py-2 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-sky-400"
                />
              </div>
            </div>

            <div className="flex items-center justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setLaunchModalOpen(false)}
                className="px-3.5 py-1.5 rounded-lg bg-elevated text-ink-secondary hover:text-ink text-[12px]"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={launching || !selectedAppId || !selectedTargetNodeId}
                className="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] disabled:opacity-50"
              >
                <Play className="w-3.5 h-3.5" />
                立即启动
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
};
