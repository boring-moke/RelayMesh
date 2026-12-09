import React, { useEffect, useMemo, useState } from 'react';
import {
  Check,
  Container,
  Copy,
  Laptop,
  Monitor,
  Server,
  ShieldCheck,
  Terminal,
  X,
} from 'lucide-react';
import { useRelay } from '../store/RelayContext';
import { copyToClipboard } from '../utils/format';
import {
  AGENT_PLATFORMS,
  buildAgentDeployCommand,
  type AgentPlatformId,
} from '../utils/onboarding';

interface AgentOnboardingModalProps {
  open: boolean;
  onClose: () => void;
}

type PlatformFamily = 'windows' | 'linux' | 'macos' | 'docker';

const FAMILY_TABS: Array<{ id: PlatformFamily; label: string; icon: React.ReactNode }> = [
  { id: 'windows', label: 'Windows', icon: <Monitor className="w-3.5 h-3.5" /> },
  { id: 'linux', label: 'Linux', icon: <Server className="w-3.5 h-3.5" /> },
  { id: 'macos', label: 'macOS', icon: <Laptop className="w-3.5 h-3.5" /> },
  { id: 'docker', label: 'Docker', icon: <Container className="w-3.5 h-3.5" /> },
];

export const AgentOnboardingModal: React.FC<AgentOnboardingModalProps> = ({ open, onClose }) => {
  const { stats, relayConfig, buildInfo, toast } = useRelay();

  const [family, setFamily] = useState<PlatformFamily>('linux');
  const [platform, setPlatform] = useState<AgentPlatformId>('linux-amd64');
  const [nodeName, setNodeName] = useState('');
  const [region, setRegion] = useState('');
  const [tags, setTags] = useState('');
  const [includeRealToken, setIncludeRealToken] = useState(false);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  const familyPlatforms = useMemo(
    () => AGENT_PLATFORMS.filter((p) => p.family === family),
    [family],
  );

  const selectFamily = (next: PlatformFamily) => {
    setFamily(next);
    const first = AGENT_PLATFORMS.find((p) => p.family === next);
    if (first) setPlatform(first.id);
  };

  const activeRelayAddr = stats.relayAddr || relayConfig.tunnelAddr || 'relay.example.com:33000';
  const activeFingerprint = stats.certFingerprint || relayConfig.pinnedSha256 || '';
  const hasToken = Boolean(relayConfig.token?.trim());

  const command = useMemo(
    () =>
      buildAgentDeployCommand({
        platform,
        relayAddr: activeRelayAddr,
        token: relayConfig.token || '',
        includeRealToken,
        certFingerprint: activeFingerprint,
        insecureSkipVerify: !activeFingerprint && Boolean(relayConfig.insecureSkipVerify),
        nodeName,
        region,
        tags,
        version: buildInfo.version || stats.version || '2.0.0',
      }),
    [
      platform,
      activeRelayAddr,
      relayConfig.token,
      relayConfig.insecureSkipVerify,
      includeRealToken,
      activeFingerprint,
      nodeName,
      region,
      tags,
      buildInfo.version,
      stats.version,
    ],
  );

  if (!open) return null;

  const handleCopy = async () => {
    const ok = await copyToClipboard(command);
    if (ok) {
      setCopied(true);
      toast('success', '已复制远端节点部署命令');
      window.setTimeout(() => setCopied(false), 1600);
    }
  };

  return (
    <div className="fixed inset-0 z-[75] flex items-center justify-center p-4">
      <div onClick={onClose} className="absolute inset-0 bg-black/55 glass-surface" />
      <div className="relative w-full max-w-[660px] rounded-2xl bg-surface border border-line-strong shadow-drawer overflow-hidden animate-modal-in">
        {/* Header */}
        <div className="px-5 py-4 border-b border-line bg-sidebar/90 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-lg bg-emerald-500/15 border border-emerald-500/25 flex items-center justify-center text-emerald-400">
              <Terminal className="w-4 h-4" />
            </div>
            <div>
              <h3 className="text-[14px] font-semibold text-ink">添加远端节点 (部署 RelayMesh Node)</h3>
              <p className="text-[11px] text-ink-muted">
                零公网端口入站 · 远端设备主动发起 TLS 1.3 反向隧道接入当前中继集群
              </p>
            </div>
          </div>
          <button
            onClick={onClose}
            className="p-1 rounded-lg text-ink-muted hover:text-ink hover:bg-elevated transition-colors"
            aria-label="关闭"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="p-5 space-y-4">
          {/* Active Relay Summary */}
          <div className="px-3.5 py-2.5 rounded-xl bg-canvas/75 border border-line flex items-center justify-between gap-3 flex-wrap text-[11.5px]">
            <div className="flex items-center gap-2 min-w-0">
              <span className="text-ink-muted">目标中继:</span>
              <code className="font-mono text-sky-500 dark:text-sky-400 font-medium truncate">
                {activeRelayAddr}
              </code>
            </div>
            {activeFingerprint ? (
              <span
                title={activeFingerprint}
                className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/15 border border-emerald-500/25 text-emerald-600 dark:text-emerald-400 text-[10.5px] font-mono"
              >
                <ShieldCheck className="w-3 h-3" />
                SHA-256 指纹已自动填充 ({activeFingerprint.slice(0, 12)}…)
              </span>
            ) : (
              <span className="text-[11px] text-ink-muted">
                未锁定证书指纹（将使用系统 CA 校验）
              </span>
            )}
          </div>

          {/* OS Family Tabs */}
          <div className="space-y-2">
            <div className="flex items-center gap-1.5 bg-canvas p-1 rounded-xl border border-line">
              {FAMILY_TABS.map((t) => (
                <button
                  key={t.id}
                  onClick={() => selectFamily(t.id)}
                  className={`flex-1 inline-flex items-center justify-center gap-1.5 py-1.5 px-3 rounded-lg text-[12px] font-medium transition-colors ${
                    family === t.id
                      ? 'bg-surface text-sky-500 dark:text-sky-400 shadow-sm border border-line'
                      : 'text-ink-secondary hover:text-ink border border-transparent'
                  }`}
                >
                  {t.icon}
                  {t.label}
                </button>
              ))}
            </div>

            {/* Architecture Sub-pills */}
            {familyPlatforms.length > 1 && (
              <div className="flex items-center gap-1.5 flex-wrap">
                <span className="text-[11px] text-ink-muted mr-1">CPU 架构:</span>
                {familyPlatforms.map((p) => (
                  <button
                    key={p.id}
                    onClick={() => setPlatform(p.id)}
                    className={`px-2.5 py-1 rounded-lg text-[11px] font-mono border transition-colors ${
                      platform === p.id
                        ? 'bg-sky-500/15 border-sky-500/35 text-sky-600 dark:text-sky-400 font-medium'
                        : 'bg-canvas border-line text-ink-secondary hover:text-ink'
                    }`}
                  >
                    {p.label}
                  </button>
                ))}
              </div>
            )}
          </div>

          {/* Optional Node Metadata Inputs */}
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
            <div>
              <label className="block text-[10.5px] text-ink-muted mb-1">节点显示名 (--name)</label>
              <input
                value={nodeName}
                onChange={(e) => setNodeName(e.target.value)}
                placeholder="如 Tokyo-Office-01"
                className="w-full px-2.5 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400"
              />
            </div>
            <div>
              <label className="block text-[10.5px] text-ink-muted mb-1">区域分组 (--region)</label>
              <input
                value={region}
                onChange={(e) => setRegion(e.target.value)}
                placeholder="如 ap-tokyo"
                className="w-full px-2.5 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400"
              />
            </div>
            <div>
              <label className="block text-[10.5px] text-ink-muted mb-1">标签 (--tags)</label>
              <input
                value={tags}
                onChange={(e) => setTags(e.target.value)}
                placeholder="如 residential,prod"
                className="w-full px-2.5 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink placeholder:text-ink-muted outline-none focus:border-sky-400"
              />
            </div>
          </div>

          {/* Command Preview */}
          <div className="rounded-xl bg-canvas border border-line overflow-hidden">
            <div className="px-3.5 py-2 border-b border-line bg-sidebar/70 flex items-center justify-between gap-2">
              <span className="text-[11px] font-mono text-ink-muted">
                一键启动命令 ({AGENT_PLATFORMS.find((p) => p.id === platform)?.shell})
              </span>
              <div className="flex items-center gap-3">
                {hasToken && (
                  <label className="inline-flex items-center gap-1.5 text-[11px] text-ink-secondary cursor-pointer select-none">
                    <input
                      type="checkbox"
                      checked={includeRealToken}
                      onChange={(e) => setIncludeRealToken(e.target.checked)}
                      className="rounded accent-sky-500"
                    />
                    明文嵌入 Token
                  </label>
                )}
                <button
                  onClick={handleCopy}
                  className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/30 text-[11px] font-medium transition-colors"
                >
                  {copied ? <Check className="w-3 h-3 text-emerald-400" /> : <Copy className="w-3 h-3" />}
                  {copied ? '已复制' : '复制命令'}
                </button>
              </div>
            </div>
            <pre className="p-3.5 font-mono text-[11.5px] leading-relaxed text-ink overflow-x-auto whitespace-pre-wrap break-all select-text">
              {command}
            </pre>
          </div>

          <p className="text-[11px] text-ink-muted leading-relaxed">
            启动后远端计算机将在 1 秒内自动出现在通道总控台中，支持断线指数退避重连与公网出口 IP 自动探测。
          </p>
        </div>

        {/* Footer */}
        <div className="px-5 py-3 border-t border-line bg-sidebar/90 flex items-center justify-end gap-2">
          <button
            onClick={onClose}
            className="px-3.5 py-1.5 rounded-lg bg-elevated hover:bg-subtle text-ink-secondary hover:text-ink text-[12px] transition-colors"
          >
            关闭
          </button>
          <button
            onClick={handleCopy}
            className="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] transition-colors"
          >
            {copied ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
            复制启动命令
          </button>
        </div>
      </div>
    </div>
  );
};
