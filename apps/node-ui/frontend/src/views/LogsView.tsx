import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  ClipboardCopy,
  RefreshCw,
  Search,
  Server,
  Terminal,
} from 'lucide-react';
import type { AgentConfig, AgentStats, BuildInfo, LogEntry, ServiceStatus } from '../types/agent';
import { buildDiagnosticsBundle, copyToClipboard, formatTimestamp } from '../utils/format';

interface LogsViewProps {
  buildInfo: BuildInfo;
  config: AgentConfig;
  stats: AgentStats;
  serviceStatus: ServiceStatus;
  logs: LogEntry[];
  serviceLogs: string;
  loadingServiceLogs: boolean;
  onRefreshServiceLogs: (lines?: number) => Promise<void>;
  onNotify: (kind: 'success' | 'error' | 'warning' | 'info', title: string, detail?: string) => void;
}

type LogSource = 'live' | 'service';
type LogLevelFilter = 'all' | 'info' | 'warn' | 'error';

export const LogsView: React.FC<LogsViewProps> = ({
  buildInfo,
  config,
  stats,
  serviceStatus,
  logs,
  serviceLogs,
  loadingServiceLogs,
  onRefreshServiceLogs,
  onNotify,
}) => {
  const [source, setSource] = useState<LogSource>(serviceStatus.running ? 'service' : 'live');
  const [levelFilter, setLevelFilter] = useState<LogLevelFilter>('all');
  const [query, setQuery] = useState<string>('');
  const [autoScroll, setAutoScroll] = useState<boolean>(true);
  const [copiedDiag, setCopiedDiag] = useState<boolean>(false);

  const liveEndRef = useRef<HTMLDivElement | null>(null);
  const svcPreRef = useRef<HTMLPreElement | null>(null);

  useEffect(() => {
    if (source === 'service') {
      void onRefreshServiceLogs(200);
    }
  }, [source, onRefreshServiceLogs]);

  const counts = useMemo(() => {
    let info = 0;
    let warn = 0;
    let error = 0;
    for (const item of logs) {
      const lv = (item.level || 'info').toLowerCase();
      if (lv === 'error') error++;
      else if (lv === 'warn' || lv === 'warning') warn++;
      else info++;
    }
    return { all: logs.length, info, warn, error };
  }, [logs]);

  const filteredLogs = useMemo(() => {
    const q = query.trim().toLowerCase();
    return logs.filter((item) => {
      const lv = (item.level || 'info').toLowerCase();
      if (levelFilter === 'info' && lv !== 'info') return false;
      if (levelFilter === 'warn' && lv !== 'warn' && lv !== 'warning') return false;
      if (levelFilter === 'error' && lv !== 'error') return false;
      if (q && !item.message.toLowerCase().includes(q) && !lv.includes(q)) return false;
      return true;
    });
  }, [logs, levelFilter, query]);

  const filteredServiceLogLines = useMemo(() => {
    if (!serviceLogs.trim()) return '';
    const q = query.trim().toLowerCase();
    if (!q) return serviceLogs;
    return serviceLogs
      .split(/\r?\n/)
      .filter((line) => line.toLowerCase().includes(q))
      .join('\n');
  }, [serviceLogs, query]);

  useEffect(() => {
    if (!autoScroll) return;
    if (source === 'live' && liveEndRef.current) {
      liveEndRef.current.scrollIntoView({ behavior: 'auto', block: 'end' });
    } else if (source === 'service' && svcPreRef.current) {
      svcPreRef.current.scrollTop = svcPreRef.current.scrollHeight;
    }
  }, [filteredLogs.length, serviceLogs, autoScroll, source]);

  const handleCopyDiagnostics = async () => {
    const bundle = buildDiagnosticsBundle({
      buildInfo,
      stats,
      config,
      serviceStatus,
      logs,
      serviceLogs,
    });
    const ok = await copyToClipboard(bundle);
    if (ok) {
      setCopiedDiag(true);
      onNotify(
        'success',
        '已复制诊断信息（密钥已自动脱敏）',
        '包含版本、隧道状态、后台服务状态及最近日志',
      );
      window.setTimeout(() => setCopiedDiag(false), 1800);
    } else {
      onNotify('error', '复制诊断信息失败', '无法访问系统剪贴板');
    }
  };

  const levelTabs: Array<{ id: LogLevelFilter; label: string; count: number; tone: string }> = [
    { id: 'all', label: '全部', count: counts.all, tone: 'text-ink' },
    { id: 'info', label: 'Info', count: counts.info, tone: 'text-sky-600 dark:text-sky-400' },
    { id: 'warn', label: 'Warn', count: counts.warn, tone: 'text-amber-600 dark:text-amber-400' },
    { id: 'error', label: 'Error', count: counts.error, tone: 'text-rose-600 dark:text-rose-400' },
  ];

  return (
    <div className="flex flex-col h-full min-h-[440px] gap-3 pb-2">
      {/* Toolbar */}
      <div className="rounded-xl bg-surface border border-line shadow-panel px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2.5 shrink-0">
        {/* Source Switcher */}
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex p-0.5 rounded-lg bg-elevated border border-line">
            <button
              type="button"
              onClick={() => setSource('live')}
              className={`inline-flex items-center gap-1.5 h-7 px-2.5 rounded-md text-[12px] font-medium transition-colors ${
                source === 'live'
                  ? 'bg-surface text-ink shadow-sm border border-line'
                  : 'text-ink-secondary hover:text-ink border border-transparent'
              }`}
            >
              <Terminal className="w-3.5 h-3.5" />
              前景实时日志
            </button>
            <button
              type="button"
              onClick={() => setSource('service')}
              className={`inline-flex items-center gap-1.5 h-7 px-2.5 rounded-md text-[12px] font-medium transition-colors ${
                source === 'service'
                  ? 'bg-surface text-ink shadow-sm border border-line'
                  : 'text-ink-secondary hover:text-ink border border-transparent'
              }`}
            >
              <Server className="w-3.5 h-3.5" />
              后台服务日志
            </button>
          </div>

          {/* Level Filter Pills (Live mode only) */}
          {source === 'live' && (
            <div className="inline-flex items-center gap-1">
              {levelTabs.map((tab) => {
                const active = levelFilter === tab.id;
                return (
                  <button
                    key={tab.id}
                    type="button"
                    onClick={() => setLevelFilter(tab.id)}
                    className={`inline-flex items-center gap-1 h-7 px-2.5 rounded-lg text-[11.5px] font-medium border transition-colors ${
                      active
                        ? 'bg-accent-soft border-sky-500/35 text-ink'
                        : 'bg-elevated/60 border-line text-ink-secondary hover:text-ink'
                    }`}
                  >
                    <span className={active ? tab.tone : ''}>{tab.label}</span>
                    <span className="font-mono text-[10.5px] text-ink-muted tabular-nums">
                      {tab.count}
                    </span>
                  </button>
                );
              })}
            </div>
          )}
        </div>

        {/* Right Controls: Search + Refresh + Copy Diagnostics */}
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="w-3.5 h-3.5 text-ink-muted absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="筛选关键词..."
              className="h-8 w-[160px] sm:w-[190px] rounded-lg bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none pl-8 pr-2.5 text-[12px] text-ink placeholder:text-ink-muted/70"
            />
          </div>

          <button
            type="button"
            onClick={() => setAutoScroll((v) => !v)}
            className={`h-8 px-2.5 rounded-lg text-[11.5px] font-medium border transition-colors ${
              autoScroll
                ? 'bg-sky-500/12 border-sky-500/30 text-sky-700 dark:text-sky-300'
                : 'bg-elevated border-line text-ink-secondary hover:text-ink'
            }`}
            title="自动滚动至最新日志"
          >
            自动滚动
          </button>

          {source === 'service' && (
            <button
              type="button"
              disabled={loadingServiceLogs}
              onClick={() => void onRefreshServiceLogs(200)}
              className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg text-[12px] font-medium bg-elevated hover:bg-subtle text-ink border border-line transition-colors disabled:opacity-50"
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loadingServiceLogs ? 'animate-spin' : ''}`} />
              刷新
            </button>
          )}

          <button
            type="button"
            onClick={() => void handleCopyDiagnostics()}
            className="inline-flex items-center gap-1.5 h-8 px-3 rounded-lg text-[12px] font-semibold bg-sky-500/12 hover:bg-sky-500/20 text-sky-700 dark:text-sky-300 border border-sky-500/30 transition-colors"
          >
            {copiedDiag ? (
              <Check className="w-3.5 h-3.5 text-emerald-500" />
            ) : (
              <ClipboardCopy className="w-3.5 h-3.5" />
            )}
            复制诊断信息
          </button>
        </div>
      </div>

      {/* Log Stream Output Box */}
      <div className="flex-1 min-h-0 rounded-2xl bg-[#0a0d14] border border-line shadow-panel overflow-hidden flex flex-col">
        <div className="px-4 py-2 border-b border-white/[0.06] flex items-center justify-between text-[11px] font-mono text-slate-400 shrink-0">
          <span>
            {source === 'live'
              ? `LIVE STREAM · 显示 ${filteredLogs.length} / ${logs.length} 条记录`
              : `SERVICE LOG · ${serviceStatus.logPath || 'service.log'}`}
          </span>
          <span className="text-slate-500">
            {source === 'live' ? '1Hz 实时推送' : '最近 200 行'}
          </span>
        </div>

        {source === 'live' ? (
          <div className="flex-1 overflow-y-auto px-3.5 py-2.5 font-mono text-[11.5px] leading-relaxed select-text">
            {filteredLogs.length === 0 ? (
              <div className="h-full min-h-[240px] flex flex-col items-center justify-center text-slate-500 gap-1.5 text-center px-6">
                <Terminal className="w-6 h-6 opacity-50" />
                <div className="text-[12.5px] text-slate-400">
                  {logs.length === 0
                    ? serviceStatus.running
                      ? '当前由后台系统服务托管运行，请切换至上方「后台服务日志」查看输出'
                      : '暂无前景连接日志，启动节点服务后将实时输出连接与转发事件'
                    : '没有匹配当前筛选条件的日志记录'}
                </div>
              </div>
            ) : (
              <div className="space-y-1">
                {filteredLogs.map((entry, idx) => {
                  const lv = (entry.level || 'info').toLowerCase();
                  const badgeClass =
                    lv === 'error'
                      ? 'text-rose-300 bg-rose-500/15 border-rose-500/30'
                      : lv === 'warn' || lv === 'warning'
                        ? 'text-amber-300 bg-amber-500/15 border-amber-500/30'
                        : 'text-sky-300 bg-sky-500/12 border-sky-500/25';

                  return (
                    <div
                      key={`${entry.timestamp}-${idx}`}
                      className="flex items-start gap-2.5 px-2 py-1 rounded hover:bg-white/[0.03] transition-colors"
                    >
                      <span className="text-slate-500 shrink-0 tabular-nums">
                        {formatTimestamp(entry.timestamp)}
                      </span>
                      <span
                        className={`inline-flex justify-center w-[46px] shrink-0 px-1.5 py-0 rounded text-[10px] font-semibold uppercase border ${badgeClass}`}
                      >
                        {lv === 'warning' ? 'WARN' : lv.toUpperCase()}
                      </span>
                      <span className="text-slate-200 break-all flex-1">{entry.message}</span>
                    </div>
                  );
                })}
                <div ref={liveEndRef} />
              </div>
            )}
          </div>
        ) : (
          <pre
            ref={svcPreRef}
            className="flex-1 overflow-auto px-4 py-3 font-mono text-[11.5px] leading-relaxed text-slate-200 whitespace-pre-wrap break-all select-text"
          >
            {filteredServiceLogLines
              ? filteredServiceLogLines
              : serviceLogs.trim()
                ? '没有匹配当前关键词的后台服务日志行。'
                : '暂无后台服务日志文件。注册并启动系统后台服务后，所有无头运行记录将自动展示在此处。'}
          </pre>
        )}
      </div>
    </div>
  );
};
