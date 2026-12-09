import React, { useEffect, useState } from 'react';
import {
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  Fingerprint,
  Link2,
  Loader2,
  ShieldCheck,
  X,
} from 'lucide-react';
import { api } from '../api/bridge';
import { useLang } from '../i18n';
import { useRelay } from '../store/RelayContext';

interface RelayConnectModalProps {
  open: boolean;
  onClose: () => void;
}

export const RelayConnectModal: React.FC<RelayConnectModalProps> = ({ open, onClose }) => {
  const { relayConfig, stats, uiMode, refreshAll, refreshRelayConfig, toast } = useRelay();
  const { t } = useLang();

  const [tunnelAddr, setTunnelAddr] = useState('');
  const [token, setToken] = useState('');
  const [showToken, setShowToken] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [singlePort, setSinglePort] = useState(true);
  const [controlAddr, setControlAddr] = useState('');
  const [pinnedSha256, setPinnedSha256] = useState('');
  const [connecting, setConnecting] = useState(false);

  useEffect(() => {
    if (!open) return;
    const savedTunnel = relayConfig.tunnelAddr || stats.relayAddr || '';
    const savedControl = relayConfig.controlAddr || '';
    const useSingle = !savedControl || savedControl === savedTunnel;

    setTunnelAddr(savedTunnel);
    setSinglePort(useSingle);
    setControlAddr(useSingle ? '' : savedControl);
    setToken(relayConfig.token || '');
    setPinnedSha256(relayConfig.pinnedSha256 || '');
    setShowAdvanced(uiMode === 'expert' && !useSingle);
    setShowToken(false);
  }, [open, relayConfig, stats.relayAddr, uiMode]);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  // Allow pasting a relaymesh://connect?... or relaymesh://join?... link directly into the address field for instant fill!
  const handleAddrChange = (val: string) => {
    const trimmed = val.trim();
    if (trimmed.toLowerCase().startsWith('relaymesh://')) {
      try {
        const u = new URL(trimmed);
        const r = u.searchParams.get('relay') || u.searchParams.get('addr') || '';
        const tk = u.searchParams.get('token') || '';
        const p =
          u.searchParams.get('pin') ||
          u.searchParams.get('pinSha256') ||
          u.searchParams.get('sha256') ||
          '';
        if (r) setTunnelAddr(r);
        if (tk) setToken(tk);
        if (p) setPinnedSha256(p);
        toast('success', t('connect.toast.parsed'));
        return;
      } catch {
        // fallback to plain input
      }
    }
    setTunnelAddr(val);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleanTunnel = tunnelAddr.trim();
    const cleanToken = token.trim();
    if (!cleanTunnel) {
      toast('warning', t('connect.toast.missingAddr'));
      return;
    }
    if (!cleanToken) {
      toast('warning', t('connect.toast.missingToken'));
      return;
    }
    setConnecting(true);
    try {
      await api.connectRelay({
        tunnelAddr: cleanTunnel,
        controlAddr: singlePort ? '' : controlAddr.trim(),
        token: cleanToken,
        pinnedSha256: pinnedSha256.trim().toLowerCase() || undefined,
        insecureSkipVerify: false,
      });
      await refreshRelayConfig();
      onClose();
      toast('success', t('connect.toast.success'), cleanTunnel);
      window.setTimeout(() => void refreshAll(), 500);
    } catch (err) {
      toast('error', t('connect.toast.fail'), err instanceof Error ? err.message : String(err));
    } finally {
      setConnecting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-[75] flex items-center justify-center p-4">
      <div onClick={onClose} className="absolute inset-0 bg-black/60 glass-surface" />
      <form
        onSubmit={handleSubmit}
        className="relative w-full max-w-[480px] rounded-2xl bg-surface border border-line-strong shadow-drawer overflow-hidden animate-modal-in"
      >
        <div className="px-5 py-4 border-b border-line flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-lg bg-sky-500/15 border border-sky-500/25 flex items-center justify-center text-sky-400">
              <Link2 className="w-4 h-4" />
            </div>
            <div>
              <h3 className="text-[14.5px] font-semibold text-ink">{t('connect.title')}</h3>
              <p className="text-[11px] text-ink-muted">{t('connect.subtitle')}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t('common.close')}
            className="p-1.5 rounded-lg hover:bg-elevated text-ink-muted hover:text-ink"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="p-5 space-y-4 max-h-[75vh] overflow-y-auto">
          <div className="space-y-1.5">
            <label className="text-[12px] font-medium text-ink-secondary">
              {t('connect.addrLabel')}
            </label>
            <input
              type="text"
              value={tunnelAddr}
              onChange={(e) => handleAddrChange(e.target.value)}
              placeholder={t('connect.addrPlaceholder')}
              className="w-full h-10 px-3 rounded-xl bg-canvas border border-line text-[13px] font-mono text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
            />
          </div>

          <div className="space-y-1.5">
            <label className="text-[12px] font-medium text-ink-secondary">
              {t('connect.tokenLabel')}
            </label>
            <div className="relative">
              <input
                type={showToken ? 'text' : 'password'}
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={t('connect.tokenPlaceholder')}
                className="w-full h-10 pl-3 pr-10 rounded-xl bg-canvas border border-line text-[13px] font-mono text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
              />
              <button
                type="button"
                onClick={() => setShowToken((v) => !v)}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-ink-muted hover:text-ink"
              >
                {showToken ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
          </div>

          {/* Always-visible TLS Certificate SHA-256 Fingerprint Pinning */}
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2 flex-wrap">
              <label className="text-[12px] font-medium text-ink-secondary inline-flex items-center gap-1.5">
                <Fingerprint className="w-3.5 h-3.5 text-sky-500 shrink-0" />
                {t('connect.pinLabel')}
              </label>
              <span className="px-1.5 py-0.5 rounded bg-sky-500/12 text-sky-600 dark:text-sky-400 text-[10px] font-medium whitespace-nowrap">
                {t('connect.pinBadge')}
              </span>
            </div>
            <input
              type="text"
              value={pinnedSha256}
              onChange={(e) => setPinnedSha256(e.target.value)}
              placeholder={t('connect.pinPlaceholder')}
              className="w-full h-10 px-3 rounded-xl bg-canvas border border-line text-[12px] font-mono text-ink placeholder:text-ink-muted focus:outline-none focus:border-sky-500/60"
            />
            <p className="text-[11px] text-ink-muted">{t('connect.pinHint')}</p>
          </div>

          {/* Collapsible Advanced Split-Port Routing */}
          <div className="rounded-xl border border-line bg-canvas/50 overflow-hidden">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="w-full px-3.5 py-2.5 flex items-center justify-between text-[12px] font-medium text-ink-secondary hover:text-ink"
            >
              <span>{t('connect.advancedToggle')}</span>
              {showAdvanced ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
            </button>

            {showAdvanced && (
              <div className="px-3.5 pb-3.5 pt-2 space-y-3 border-t border-line">
                <label className="flex items-center gap-2 text-[12px] text-ink-secondary cursor-pointer">
                  <input
                    type="checkbox"
                    checked={singlePort}
                    onChange={(e) => setSinglePort(e.target.checked)}
                    className="rounded border-line"
                  />
                  {t('connect.singlePort')}
                </label>

                {!singlePort && (
                  <div className="space-y-1">
                    <label className="text-[11.5px] text-ink-secondary">
                      {t('connect.controlAddrLabel')}
                    </label>
                    <input
                      type="text"
                      value={controlAddr}
                      onChange={(e) => setControlAddr(e.target.value)}
                      placeholder={t('connect.controlAddrPlaceholder')}
                      className="w-full h-9 px-3 rounded-lg bg-surface border border-line text-[12px] font-mono text-ink focus:outline-none focus:border-sky-500/60"
                    />
                  </div>
                )}
              </div>
            )}
          </div>

          <div className="flex items-center gap-2 text-[11.5px] text-emerald-600 dark:text-emerald-400">
            <ShieldCheck className="w-4 h-4 shrink-0" />
            <span>{t('connect.securityNote')}</span>
          </div>
        </div>

        <div className="px-5 py-3.5 bg-sidebar/80 border-t border-line flex items-center justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            className="h-9 px-4 rounded-xl bg-elevated hover:bg-subtle border border-line text-[13px] text-ink-secondary whitespace-nowrap"
          >
            {t('common.cancel')}
          </button>
          <button
            type="submit"
            disabled={connecting}
            className="h-9 px-5 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 text-[13px] font-semibold inline-flex items-center gap-1.5 whitespace-nowrap disabled:opacity-50"
          >
            {connecting && <Loader2 className="w-3.5 h-3.5 animate-spin shrink-0" />}
            {t('connect.submit')}
          </button>
        </div>
      </form>
    </div>
  );
};
