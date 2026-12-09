import React, { useEffect, useMemo, useState } from 'react';
import {
  Check,
  Copy,
  Eye,
  EyeOff,
  Fingerprint,
  Info,
  KeyRound,
  Loader2,
  RefreshCw,
  RotateCcw,
  Save,
  Server,
  Shield,
  ShieldAlert,
  Sparkles,
  Tag,
} from 'lucide-react';
import { ToggleSwitch } from '../components/ToggleSwitch';
import type { AgentConfig, AgentStats, ServiceStatus } from '../types/agent';
import { copyToClipboard, formatShortFingerprint } from '../utils/format';

interface ConfigViewProps {
  config: AgentConfig;
  stats: AgentStats;
  serviceStatus: ServiceStatus;
  busyAction: string | null;
  onSaveConfig: (cfg: AgentConfig, reconnect: boolean) => Promise<boolean>;
  onImportQuickJoin: (raw: string) => Promise<AgentConfig | null>;
  onDirtyChange: (dirty: boolean) => void;
  onNotify: (kind: 'success' | 'error' | 'warning' | 'info', title: string, detail?: string) => void;
}

function parseTagsText(raw: string): string[] {
  return raw
    .split(/[,，\n]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function configsEqual(a: AgentConfig, b: AgentConfig): boolean {
  return (
    a.relayAddr === b.relayAddr &&
    a.authToken === b.authToken &&
    a.nodeId === b.nodeId &&
    a.nodeName === b.nodeName &&
    a.region === b.region &&
    a.pinnedSha256 === b.pinnedSha256 &&
    a.insecureSkipVerify === b.insecureSkipVerify &&
    a.allowPrivate === b.allowPrivate &&
    a.bandwidthLimitKbps === b.bandwidthLimitKbps &&
    a.maxConcurrentStreams === b.maxConcurrentStreams &&
    a.autoConnectOnLaunch === b.autoConnectOnLaunch &&
    a.tags.join(',') === b.tags.join(',')
  );
}

export const ConfigView: React.FC<ConfigViewProps> = ({
  config,
  stats,
  serviceStatus,
  busyAction,
  onSaveConfig,
  onImportQuickJoin,
  onDirtyChange,
  onNotify,
}) => {
  const [form, setForm] = useState<AgentConfig>(config);
  const [tagsText, setTagsText] = useState<string>(config.tags.join(', '));
  const [quickJoinText, setQuickJoinText] = useState<string>('');
  const [showToken, setShowToken] = useState<boolean>(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  useEffect(() => {
    setForm(config);
    setTagsText(config.tags.join(', '));
  }, [config]);

  const normalizedDraft = useMemo<AgentConfig>(
    () => ({
      ...form,
      tags: parseTagsText(tagsText),
    }),
    [form, tagsText],
  );

  const isDirty = useMemo(() => !configsEqual(normalizedDraft, config), [normalizedDraft, config]);

  useEffect(() => {
    onDirtyChange(isDirty);
  }, [isDirty, onDirtyChange]);

  const anyBusy = Boolean(busyAction);

  const handleCopy = async (key: string, val: string, label: string) => {
    if (!val) return;
    const ok = await copyToClipboard(val);
    if (ok) {
      setCopiedKey(key);
      onNotify('success', `已复制${label}`);
      window.setTimeout(() => setCopiedKey((prev) => (prev === key ? null : prev)), 1500);
    }
  };

  const handleQuickImport = async () => {
    const trimmed = quickJoinText.trim();
    if (!trimmed) {
      onNotify('warning', '请先粘贴导入内容', '支持 relaymesh:// URI、JSON 配置或主控端部署命令');
      return;
    }
    const imported = await onImportQuickJoin(trimmed);
    if (imported) {
      setForm(imported);
      setTagsText(imported.tags.join(', '));
      setQuickJoinText('');
    }
  };

  const handleReset = () => {
    setForm(config);
    setTagsText(config.tags.join(', '));
    onNotify('info', '已还原未保存的更改');
  };

  const handleSubmit = async (reconnect: boolean) => {
    if (!normalizedDraft.relayAddr.trim()) {
      onNotify('warning', '请填写中继服务器地址', '例如 relay.example.com:33000');
      return;
    }
    await onSaveConfig(normalizedDraft, reconnect);
  };

  const bandwidthMbpsHint = useMemo(() => {
    if (!form.bandwidthLimitKbps || form.bandwidthLimitKbps <= 0) return '不限速';
    const mbPerSec = (form.bandwidthLimitKbps / 8 / 1024).toFixed(2);
    return `约 ${mbPerSec} MB/s`;
  }, [form.bandwidthLimitKbps]);

  const parsedTags = useMemo(() => parseTagsText(tagsText), [tagsText]);
  const liveFingerprint = stats.certFingerprint?.trim() || '';

  return (
    <div className="space-y-4 pb-6">
      {/* 1-Click Quick-Join Importer Card */}
      <section className="rounded-2xl bg-surface border border-sky-500/25 shadow-panel p-4">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-2.5">
          <div className="flex items-center gap-2">
            <div className="w-7 h-7 rounded-lg bg-sky-500/15 border border-sky-500/25 flex items-center justify-center text-sky-500 dark:text-sky-400">
              <Sparkles className="w-4 h-4" />
            </div>
            <div>
              <h2 className="text-[13.5px] font-semibold text-ink">一键智能导入（Quick-Join）</h2>
              <p className="text-[11px] text-ink-muted">
                粘贴 <code className="font-mono text-sky-600 dark:text-sky-300">relaymesh://...</code>{' '}
                链接、JSON 配置，或从主控端复制的 CLI 启动命令，自动解析并填充下方所有字段
              </p>
            </div>
          </div>
        </div>

        <div className="flex flex-col sm:flex-row gap-2.5">
          <textarea
            rows={2}
            value={quickJoinText}
            onChange={(e) => setQuickJoinText(e.target.value)}
            placeholder={`例如：./relaymesh-node-service --relay relay.example.com:33000 --token ... --pin-sha256 ... \n或 relaymesh://connect?relay=relay.example.com:33000&token=...&pin=...`}
            className="flex-1 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 py-2 text-[12px] font-mono text-ink placeholder:text-ink-muted/70 resize-none transition-colors"
          />
          <div className="flex sm:flex-col gap-2 shrink-0">
            <button
              type="button"
              disabled={anyBusy || !quickJoinText.trim()}
              onClick={() => void handleQuickImport()}
              className="flex-1 sm:flex-none inline-flex items-center justify-center gap-1.5 h-9 px-4 rounded-xl text-[12.5px] font-semibold bg-sky-500 hover:bg-sky-400 text-slate-950 transition-colors disabled:opacity-45"
            >
              {busyAction === 'import' ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
              ) : (
                <Sparkles className="w-3.5 h-3.5" />
              )}
              智能解析导入
            </button>
            {quickJoinText && (
              <button
                type="button"
                onClick={() => setQuickJoinText('')}
                className="h-7 px-3 rounded-lg text-[11.5px] text-ink-secondary hover:text-ink bg-elevated hover:bg-subtle border border-line transition-colors"
              >
                清空输入
              </button>
            )}
          </div>
        </div>
      </section>

      {/* Main Configuration Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Card 1: Relay & TLS Security */}
        <section className="rounded-2xl bg-surface border border-line shadow-panel p-4 space-y-3.5">
          <div className="flex items-center gap-2 pb-2 border-b border-line">
            <Server className="w-4 h-4 text-sky-500 dark:text-sky-400" />
            <h3 className="text-[13px] font-semibold text-ink">中继连接与 TLS 1.3 安全</h3>
          </div>

          {/* Relay Address */}
          <div>
            <label className="block text-[12px] font-medium text-ink mb-1">
              中继服务器地址 (Relay Address) <span className="text-rose-500">*</span>
            </label>
            <input
              type="text"
              value={form.relayAddr}
              onChange={(e) => setForm((prev) => ({ ...prev, relayAddr: e.target.value }))}
              placeholder="relay.example.com:33000"
              className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12.5px] font-mono text-ink placeholder:text-ink-muted/70 transition-colors"
            />
            <p className="text-[11px] text-ink-muted mt-1">
              填写中继节点的公网域名或 IP 与端口（无需 http/https 前缀）
            </p>
          </div>

          {/* Auth Token */}
          <div>
            <div className="flex items-center justify-between mb-1">
              <label className="text-[12px] font-medium text-ink inline-flex items-center gap-1">
                <KeyRound className="w-3.5 h-3.5 text-ink-muted" />
                鉴权密钥 (Auth Token)
              </label>
              {form.authToken && (
                <button
                  type="button"
                  onClick={() => handleCopy('token', form.authToken, '鉴权密钥')}
                  className="inline-flex items-center gap-1 text-[11px] text-ink-muted hover:text-ink transition-colors"
                >
                  {copiedKey === 'token' ? (
                    <Check className="w-3 h-3 text-emerald-500" />
                  ) : (
                    <Copy className="w-3 h-3" />
                  )}
                  复制
                </button>
              )}
            </div>
            <div className="relative">
              <input
                type={showToken ? 'text' : 'password'}
                value={form.authToken}
                onChange={(e) => setForm((prev) => ({ ...prev, authToken: e.target.value }))}
                placeholder="输入 HMAC-SHA256 接入令牌"
                autoComplete="off"
                className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 pl-3 pr-9 text-[12.5px] font-mono text-ink placeholder:text-ink-muted/70 transition-colors"
              />
              <button
                type="button"
                onClick={() => setShowToken((s) => !s)}
                className="absolute right-2 top-1/2 -translate-y-1/2 p-1 text-ink-muted hover:text-ink transition-colors"
                aria-label={showToken ? '隐藏密钥' : '显示密钥'}
              >
                {showToken ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
          </div>

          {/* TLS SHA-256 Pinning */}
          <div>
            <div className="flex items-center justify-between gap-2 mb-1">
              <label className="text-[12px] font-medium text-ink inline-flex items-center gap-1">
                <Fingerprint className="w-3.5 h-3.5 text-emerald-500 dark:text-emerald-400" />
                TLS SHA-256 证书指纹锁定
              </label>
              {liveFingerprint && (
                <button
                  type="button"
                  onClick={() =>
                    setForm((prev) => ({
                      ...prev,
                      pinnedSha256: liveFingerprint,
                      insecureSkipVerify: false,
                    }))
                  }
                  className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium text-emerald-700 dark:text-emerald-300 bg-emerald-500/12 hover:bg-emerald-500/20 border border-emerald-500/25 transition-colors"
                  title={`填入当前连接指纹：${liveFingerprint}`}
                >
                  <Fingerprint className="w-3 h-3" />
                  填入当前连接指纹
                </button>
              )}
            </div>
            <input
              type="text"
              value={form.pinnedSha256}
              onChange={(e) => setForm((prev) => ({ ...prev, pinnedSha256: e.target.value }))}
              placeholder="可选：64 位十六进制 SHA-256（推荐用于自签证书防中间人攻击）"
              className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12px] font-mono text-ink placeholder:text-ink-muted/70 transition-colors"
            />
            {liveFingerprint && form.pinnedSha256 !== liveFingerprint && (
              <p className="text-[11px] font-mono text-ink-muted mt-1 truncate">
                当前实时指纹：{formatShortFingerprint(liveFingerprint)}
              </p>
            )}
          </div>

          {/* Insecure Skip Verify Toggle */}
          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2.5 flex items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="text-[12px] font-medium text-ink flex items-center gap-1.5">
                跳过 TLS 证书校验（仅测试自签证书）
              </div>
              <p className="text-[11px] text-ink-muted mt-0.5">
                {form.pinnedSha256.trim()
                  ? '已填写 SHA-256 指纹锁定时将优先执行严格指纹校验'
                  : '生产环境强烈建议配置 SHA-256 证书指纹锁定或使用可信 CA 证书'}
              </p>
            </div>
            <ToggleSwitch
              checked={form.insecureSkipVerify}
              onChange={(checked) => setForm((prev) => ({ ...prev, insecureSkipVerify: checked }))}
              tone="amber"
              ariaLabel="跳过 TLS 证书校验"
            />
          </div>
        </section>

        {/* Card 2: Node Identity, Limits & Security Guard */}
        <section className="rounded-2xl bg-surface border border-line shadow-panel p-4 space-y-3.5">
          <div className="flex items-center gap-2 pb-2 border-b border-line">
            <Tag className="w-4 h-4 text-indigo-500 dark:text-indigo-400" />
            <h3 className="text-[13px] font-semibold text-ink">节点身份、限流与安全防护</h3>
          </div>

          {/* Node Name & Region */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-[12px] font-medium text-ink mb-1">节点名称 (Node Name)</label>
              <input
                type="text"
                value={form.nodeName}
                onChange={(e) => setForm((prev) => ({ ...prev, nodeName: e.target.value }))}
                placeholder="例如：东京住宅主机-01"
                className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12.5px] text-ink placeholder:text-ink-muted/70 transition-colors"
              />
            </div>

            <div>
              <label className="block text-[12px] font-medium text-ink mb-1">区域 / 分组 (Region)</label>
              <input
                type="text"
                value={form.region}
                onChange={(e) => setForm((prev) => ({ ...prev, region: e.target.value }))}
                placeholder="例如：日本 / 东京"
                className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12.5px] text-ink placeholder:text-ink-muted/70 transition-colors"
              />
            </div>
          </div>

          {/* Node ID */}
          <div>
            <div className="flex items-center justify-between mb-1">
              <label className="text-[12px] font-medium text-ink">节点唯一 ID (Node ID)</label>
              {form.nodeId && (
                <button
                  type="button"
                  onClick={() => handleCopy('formNodeId', form.nodeId, '节点 ID')}
                  className="inline-flex items-center gap-1 text-[11px] text-ink-muted hover:text-ink transition-colors"
                >
                  {copiedKey === 'formNodeId' ? (
                    <Check className="w-3 h-3 text-emerald-500" />
                  ) : (
                    <Copy className="w-3 h-3" />
                  )}
                  复制
                </button>
              )}
            </div>
            <input
              type="text"
              value={form.nodeId}
              onChange={(e) => setForm((prev) => ({ ...prev, nodeId: e.target.value }))}
              placeholder="留空保存后自动生成稳定节点 ID"
              className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12px] font-mono text-ink placeholder:text-ink-muted/70 transition-colors"
            />
          </div>

          {/* Tags */}
          <div>
            <label className="block text-[12px] font-medium text-ink mb-1">
              节点标签 (Tags，逗号分隔)
            </label>
            <input
              type="text"
              value={tagsText}
              onChange={(e) => setTagsText(e.target.value)}
              placeholder="windows, residential, studio"
              className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12px] font-mono text-ink placeholder:text-ink-muted/70 transition-colors"
            />
            {parsedTags.length > 0 && (
              <div className="flex flex-wrap gap-1.5 mt-1.5">
                {parsedTags.map((tag, idx) => (
                  <span
                    key={`${tag}-${idx}`}
                    className="px-2 py-0.5 rounded-md text-[10.5px] font-mono text-sky-700 dark:text-sky-300 bg-sky-500/10 border border-sky-500/20"
                  >
                    #{tag}
                  </span>
                ))}
              </div>
            )}
          </div>

          {/* Bandwidth & Max Streams */}
          <div className="grid grid-cols-2 gap-3">
            <div>
              <div className="flex items-center justify-between mb-1">
                <label className="text-[12px] font-medium text-ink">带宽上限 (Kbps)</label>
                <span className="text-[10.5px] font-mono text-ink-muted">{bandwidthMbpsHint}</span>
              </div>
              <input
                type="number"
                min={0}
                step={1024}
                value={form.bandwidthLimitKbps}
                onChange={(e) =>
                  setForm((prev) => ({
                    ...prev,
                    bandwidthLimitKbps: Math.max(0, Number.parseInt(e.target.value || '0', 10) || 0),
                  }))
                }
                className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12.5px] font-mono tabular-nums text-ink transition-colors"
              />
            </div>

            <div>
              <div className="flex items-center justify-between mb-1">
                <label className="text-[12px] font-medium text-ink">最大并发流</label>
                <span className="text-[10.5px] text-ink-muted">0 = 不限</span>
              </div>
              <input
                type="number"
                min={0}
                step={10}
                value={form.maxConcurrentStreams}
                onChange={(e) =>
                  setForm((prev) => ({
                    ...prev,
                    maxConcurrentStreams: Math.max(0, Number.parseInt(e.target.value || '0', 10) || 0),
                  }))
                }
                className="w-full h-9 rounded-xl bg-elevated/70 border border-line focus:border-sky-500/60 focus:outline-none focus:ring-2 focus:ring-sky-500/20 px-3 text-[12.5px] font-mono tabular-nums text-ink transition-colors"
              />
            </div>
          </div>

          {/* Anti-SSRF Private Network Protection */}
          <div
            className={`rounded-xl border px-3 py-2.5 flex items-center justify-between gap-3 transition-colors ${
              !form.allowPrivate
                ? 'bg-emerald-500/[0.06] border-emerald-500/25'
                : 'bg-amber-500/[0.07] border-amber-500/30'
            }`}
          >
            <div className="min-w-0">
              <div className="text-[12px] font-semibold text-ink flex items-center gap-1.5">
                {!form.allowPrivate ? (
                  <Shield className="w-3.5 h-3.5 text-emerald-500 dark:text-emerald-400 shrink-0" />
                ) : (
                  <ShieldAlert className="w-3.5 h-3.5 text-amber-500 dark:text-amber-400 shrink-0" />
                )}
                <span>防私网保护 (Anti-SSRF)</span>
                <span
                  title="默认拦截指向本机回环 (127.0.0.0/8)、内网 RFC1918 (10/172.16/192.168) 及云元数据 (169.254.169.254) 的转发请求，防止本机内网资产暴露"
                  className="text-ink-muted hover:text-ink cursor-help"
                >
                  <Info className="w-3.5 h-3.5" />
                </span>
              </div>
              <p className="text-[11px] text-ink-muted mt-0.5">
                {!form.allowPrivate
                  ? '已开启（默认推荐）：拒绝经由本节点访问局域网、本机回环与云元数据地址'
                  : '已关闭：允许转发流量访问本机所在内网段，请仅在受控内网穿透场景下启用'}
              </p>
            </div>
            <ToggleSwitch
              checked={!form.allowPrivate}
              onChange={(protectPrivate) =>
                setForm((prev) => ({ ...prev, allowPrivate: !protectPrivate }))
              }
              tone="emerald"
              ariaLabel="防私网保护 Anti-SSRF 开关"
            />
          </div>

          {/* Auto-Connect on Launch */}
          <div className="rounded-xl bg-elevated/60 border border-line px-3 py-2.5 flex items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="text-[12px] font-medium text-ink">启动桌面端时自动连接</div>
              <p className="text-[11px] text-ink-muted mt-0.5">
                打开本应用时自动建立节点隧道（若后台系统服务已在运行，将自动避免重复连接）
              </p>
            </div>
            <ToggleSwitch
              checked={form.autoConnectOnLaunch}
              onChange={(checked) => setForm((prev) => ({ ...prev, autoConnectOnLaunch: checked }))}
              tone="sky"
              ariaLabel="启动桌面端时自动连接"
            />
          </div>
        </section>
      </div>

      {/* Bottom Save Bar */}
      <section className="rounded-xl bg-surface border border-line shadow-panel px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="text-[12px] text-ink-secondary flex items-center gap-2">
          {isDirty ? (
            <>
              <span className="w-2 h-2 rounded-full bg-amber-400" />
              <span>存在未保存的配置更改</span>
            </>
          ) : (
            <>
              <span className="w-2 h-2 rounded-full bg-emerald-400" />
              <span>配置已同步落盘（与后台系统服务共享同一配置文件）</span>
            </>
          )}
        </div>

        <div className="flex items-center gap-2">
          {isDirty && (
            <button
              type="button"
              disabled={anyBusy}
              onClick={handleReset}
              className="inline-flex items-center gap-1.5 h-9 px-3 rounded-xl text-[12.5px] font-medium text-ink-secondary hover:text-ink bg-elevated hover:bg-subtle border border-line transition-colors disabled:opacity-50"
            >
              <RotateCcw className="w-3.5 h-3.5" />
              还原更改
            </button>
          )}
          <button
            type="button"
            disabled={anyBusy}
            onClick={() => void handleSubmit(false)}
            className="inline-flex items-center gap-1.5 h-9 px-4 rounded-xl text-[12.5px] font-medium text-ink bg-elevated hover:bg-subtle border border-line-strong transition-colors disabled:opacity-50"
          >
            {busyAction === 'save' ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Save className="w-3.5 h-3.5" />
            )}
            保存配置
          </button>
          <button
            type="button"
            disabled={anyBusy}
            onClick={() => void handleSubmit(true)}
            className="inline-flex items-center gap-1.5 h-9 px-4 rounded-xl text-[12.5px] font-semibold bg-sky-500 hover:bg-sky-400 text-slate-950 transition-colors disabled:opacity-50"
          >
            {busyAction === 'saveReconnect' ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <RefreshCw className="w-3.5 h-3.5" />
            )}
            {serviceStatus.running ? '保存并重启后台服务' : '保存并重连'}
          </button>
        </div>
      </section>
    </div>
  );
};
