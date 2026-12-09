import React from 'react';
import { AlertTriangle, CheckCircle2, Info, X, XCircle } from 'lucide-react';
import type { ToastItem } from '../types/agent';

interface ToastContainerProps {
  toasts: ToastItem[];
  onDismiss: (id: string) => void;
}

export const ToastContainer: React.FC<ToastContainerProps> = ({ toasts, onDismiss }) => {
  if (toasts.length === 0) return null;

  return (
    <div
      className="fixed bottom-4 right-4 z-[90] flex flex-col gap-2 w-[340px] max-w-[calc(100vw-2rem)] pointer-events-none"
      role="status"
      aria-live="polite"
    >
      {toasts.map((t) => {
        const icon =
          t.kind === 'success' ? (
            <CheckCircle2 className="w-4 h-4 text-emerald-500 dark:text-emerald-400 shrink-0 mt-0.5" />
          ) : t.kind === 'error' ? (
            <XCircle className="w-4 h-4 text-rose-500 dark:text-rose-400 shrink-0 mt-0.5" />
          ) : t.kind === 'warning' ? (
            <AlertTriangle className="w-4 h-4 text-amber-500 dark:text-amber-400 shrink-0 mt-0.5" />
          ) : (
            <Info className="w-4 h-4 text-sky-500 dark:text-sky-400 shrink-0 mt-0.5" />
          );

        const accentBorder =
          t.kind === 'success'
            ? 'border-emerald-500/25'
            : t.kind === 'error'
              ? 'border-rose-500/30'
              : t.kind === 'warning'
                ? 'border-amber-500/30'
                : 'border-sky-500/25';

        return (
          <div
            key={t.id}
            className={`pointer-events-auto animate-modal-in flex items-start gap-2.5 px-3.5 py-2.5 rounded-xl bg-surface/95 glass-surface border ${accentBorder} shadow-panel`}
          >
            {icon}
            <div className="min-w-0 flex-1">
              <div className="text-[13px] font-medium text-ink leading-snug">{t.title}</div>
              {t.detail && (
                <div className="text-[11px] text-ink-secondary mt-0.5 break-all leading-relaxed">
                  {t.detail}
                </div>
              )}
            </div>
            <button
              type="button"
              onClick={() => onDismiss(t.id)}
              className="text-ink-muted hover:text-ink p-0.5 rounded transition-colors"
              aria-label="关闭通知"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        );
      })}
    </div>
  );
};
