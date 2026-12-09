import React from 'react';
import { AlertCircle, Lock, ShieldAlert, ShieldCheck } from 'lucide-react';
import { useLang } from '../i18n';
import type { ClusterStats } from '../types/relaymesh';

interface RelayStatusPillsProps {
  stats: ClusterStats;
  fallbackAddr?: string;
  onErrorClick?: () => void;
}

export const RelayStatusPills: React.FC<RelayStatusPillsProps> = ({
  stats,
  fallbackAddr,
  onErrorClick,
}) => {
  const { lang } = useLang();
  const isEn = lang === 'en';
  const connState = stats.connectionState || (stats.relayConnected ? 'connected' : 'disconnected');

  const connBadge =
    connState === 'connected'
      ? {
          label: isEn ? 'Connected' : '已连接',
          dot: 'bg-emerald-400 animate-pulse',
          cls: 'bg-emerald-500/12 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
        }
      : connState === 'reconnecting'
        ? {
            label: isEn ? 'Reconnecting' : '重连中',
            dot: 'bg-amber-400 animate-pulse',
            cls: 'bg-amber-500/12 text-amber-600 dark:text-amber-400 border-amber-500/25',
          }
        : connState === 'connecting'
          ? {
              label: isEn ? 'Connecting' : '连接中',
              dot: 'bg-sky-400 animate-pulse',
              cls: 'bg-sky-500/12 text-sky-600 dark:text-sky-400 border-sky-500/25',
            }
          : {
              label: isEn ? 'Disconnected' : '未连接',
              dot: 'bg-rose-500',
              cls: 'bg-rose-500/12 text-rose-600 dark:text-rose-400 border-rose-500/25',
            };

  const tlsMode = stats.tlsMode;
  const tlsBadge =
    tlsMode === 'pinned'
      ? {
          label: isEn ? 'TLS 1.3 Pin Verified' : 'TLS 1.3 指纹锁定',
          icon: <ShieldCheck className="w-3 h-3 shrink-0" />,
          cls: 'bg-emerald-500/12 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
          title: stats.certFingerprint
            ? isEn
              ? `Pinned SHA-256: ${stats.certFingerprint}`
              : `已锁定 SHA-256 指纹: ${stats.certFingerprint}`
            : isEn
              ? 'TLS 1.3 SHA-256 Certificate Pinning'
              : 'TLS 1.3 SHA-256 证书指纹锁定',
        }
      : tlsMode === 'system-ca'
        ? {
            label: isEn ? 'System CA' : '系统 CA',
            icon: <Lock className="w-3 h-3 shrink-0" />,
            cls: 'bg-sky-500/12 text-sky-600 dark:text-sky-400 border-sky-500/25',
            title: isEn
              ? 'Verified via OS trusted root CA (System CA)'
              : '使用操作系统受信任根证书 (System CA) 校验 TLS 1.3',
          }
        : tlsMode === 'insecure'
          ? {
              label: isEn ? 'Skip Verify' : '跳过校验',
              icon: <ShieldAlert className="w-3 h-3 shrink-0" />,
              cls: 'bg-amber-500/12 text-amber-600 dark:text-amber-400 border-amber-500/25',
              title: isEn
                ? 'TLS certificate verification skipped; configure a SHA-256 pin for production'
                : '当前已跳过 TLS 证书校验，建议在配置中填入 SHA-256 指纹锁定',
            }
          : null;

  const activeAddr = stats.relayAddr || fallbackAddr || '';

  return (
    <div className="flex items-center gap-2 flex-wrap">
      {/* Live Connection State Pill */}
      <span
        className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-[11px] font-medium whitespace-nowrap ${connBadge.cls}`}
      >
        <span className={`w-1.5 h-1.5 rounded-full shrink-0 ${connBadge.dot}`} />
        {connBadge.label}
      </span>

      {/* Active Relay Endpoint */}
      {activeAddr && (
        <span
          title={isEn ? `Relay tunnel address: ${activeAddr}` : `中继隧道地址: ${activeAddr}`}
          className="inline-flex items-center px-2.5 py-1 rounded-full bg-surface border border-line font-mono text-[11px] text-ink-secondary max-w-[240px] truncate"
        >
          {activeAddr}
        </span>
      )}

      {/* TLS Security Pill */}
      {tlsBadge && (
        <span
          title={tlsBadge.title}
          className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-full border text-[11px] font-medium whitespace-nowrap ${tlsBadge.cls}`}
        >
          {tlsBadge.icon}
          {tlsBadge.label}
        </span>
      )}

      {/* Last Connection Error Pill */}
      {stats.lastError && (
        <button
          type="button"
          onClick={onErrorClick}
          title={stats.lastError}
          className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full bg-rose-500/12 hover:bg-rose-500/20 border border-rose-500/30 text-rose-600 dark:text-rose-400 text-[11px] max-w-[260px] transition-colors"
        >
          <AlertCircle className="w-3 h-3 shrink-0" />
          <span className="truncate">{stats.lastError}</span>
        </button>
      )}
    </div>
  );
};
