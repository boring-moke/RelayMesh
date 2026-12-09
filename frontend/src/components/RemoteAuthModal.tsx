import React, { useEffect, useState } from 'react';
import {
  AlertCircle,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  Monitor,
  ShieldCheck,
  Terminal,
  X,
} from 'lucide-react';
import { useLang } from '../i18n';
import { useRelay } from '../store/RelayContext';

function formatDeviceCodeDisplay(raw: string): string {
  const digits = raw.replace(/[^0-9A-Za-z]/g, '').toUpperCase().slice(0, 9);
  if (digits.length <= 3) return digits;
  if (digits.length <= 6) return `${digits.slice(0, 3)} ${digits.slice(3)}`;
  return `${digits.slice(0, 3)} ${digits.slice(3, 6)} ${digits.slice(6, 9)}`;
}

export const RemoteAuthModal: React.FC = () => {
  const { remoteAuthPrompt, closeRemoteAuthPrompt, authenticateRemoteSession } = useRelay();
  const { t } = useLang();

  const [kind, setKind] = useState<'remote-desktop' | 'remote-shell'>('remote-desktop');
  const [deviceCode, setDeviceCode] = useState('');
  const [passcode, setPasscode] = useState('');
  const [showPass, setShowPass] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [errMsg, setErrMsg] = useState('');

  useEffect(() => {
    if (!remoteAuthPrompt) return;
    setKind(remoteAuthPrompt.kind);
    setDeviceCode(formatDeviceCodeDisplay(remoteAuthPrompt.deviceCode || ''));
    setPasscode('');
    setErrMsg('');
    setSubmitting(false);
  }, [remoteAuthPrompt]);

  if (!remoteAuthPrompt) return null;

  const isDirectByCode = !remoteAuthPrompt.nodeId;
  const cleanCode = deviceCode.replace(/\s+/g, '').trim();
  const cleanPass = passcode.replace(/[\s-]+/g, '').trim().toUpperCase();

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (cleanCode.length < 6) {
      setErrMsg(t('auth.errCode'));
      return;
    }
    if (cleanPass.length < 6) {
      setErrMsg(t('auth.errPass'));
      return;
    }
    setErrMsg('');
    setSubmitting(true);
    try {
      const target = remoteAuthPrompt.nodeId || cleanCode;
      await authenticateRemoteSession(kind, target, cleanCode, cleanPass);
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-[80] flex items-center justify-center p-4">
      <div
        onClick={submitting ? undefined : closeRemoteAuthPrompt}
        className="absolute inset-0 bg-black/65 backdrop-blur-sm"
      />
      <div className="relative w-full max-w-md rounded-2xl bg-surface border border-line-strong shadow-drawer overflow-hidden animate-modal-in">
        {/* Header */}
        <div className="px-5 py-4 border-b border-line flex items-center justify-between">
          <div className="flex items-center gap-2.5 min-w-0">
            <div
              className={`w-9 h-9 rounded-xl flex items-center justify-center border shrink-0 ${
                kind === 'remote-desktop'
                  ? 'bg-indigo-500/15 border-indigo-500/30 text-indigo-400'
                  : 'bg-emerald-500/15 border-emerald-500/30 text-emerald-400'
              }`}
            >
              {kind === 'remote-desktop' ? (
                <Monitor className="w-4.5 h-4.5" />
              ) : (
                <Terminal className="w-4.5 h-4.5" />
              )}
            </div>
            <div className="min-w-0">
              <div className="text-[14.5px] font-semibold text-ink truncate">
                {remoteAuthPrompt.nodeName
                  ? t('auth.titleNode', { name: remoteAuthPrompt.nodeName })
                  : t('auth.titleCode')}
              </div>
              <div className="text-[11px] text-ink-muted flex items-center gap-1 mt-0.5">
                <ShieldCheck className="w-3 h-3 text-emerald-500 shrink-0" />
                <span className="truncate">{t('auth.subtitle')}</span>
              </div>
            </div>
          </div>
          <button
            type="button"
            disabled={submitting}
            onClick={closeRemoteAuthPrompt}
            aria-label={t('common.close')}
            className="p-1.5 rounded-lg hover:bg-elevated text-ink-muted hover:text-ink"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="p-5 space-y-4">
          {isDirectByCode && (
            <div className="grid grid-cols-2 gap-2 p-1 rounded-xl bg-canvas border border-line">
              <button
                type="button"
                onClick={() => setKind('remote-desktop')}
                className={`h-9 rounded-lg text-[12.5px] font-semibold inline-flex items-center justify-center gap-1.5 whitespace-nowrap transition-colors ${
                  kind === 'remote-desktop'
                    ? 'bg-indigo-500 text-white shadow-sm'
                    : 'text-ink-secondary hover:text-ink'
                }`}
              >
                <Monitor className="w-3.5 h-3.5 shrink-0" />
                {t('auth.desktop')}
              </button>
              <button
                type="button"
                onClick={() => setKind('remote-shell')}
                className={`h-9 rounded-lg text-[12.5px] font-semibold inline-flex items-center justify-center gap-1.5 whitespace-nowrap transition-colors ${
                  kind === 'remote-shell'
                    ? 'bg-emerald-500 text-slate-950 shadow-sm'
                    : 'text-ink-secondary hover:text-ink'
                }`}
              >
                <Terminal className="w-3.5 h-3.5 shrink-0" />
                {t('auth.shell')}
              </button>
            </div>
          )}

          {/* Exclusive Permanent Device Code */}
          <div>
            <label className="block text-[12px] font-medium text-ink-secondary mb-1.5">
              {t('auth.deviceCodeLabel')}
            </label>
            <input
              type="text"
              inputMode="numeric"
              value={deviceCode}
              onChange={(e) => setDeviceCode(formatDeviceCodeDisplay(e.target.value))}
              placeholder={t('auth.deviceCodePlaceholder')}
              autoFocus={isDirectByCode}
              className="w-full h-11 px-3.5 rounded-xl bg-canvas border border-line font-mono text-[16px] tracking-[0.16em] text-ink placeholder:text-ink-muted/60 placeholder:tracking-normal placeholder:text-[13px] focus:outline-none focus:border-sky-500/70"
            />
          </div>

          {/* Ephemeral Rotating Connection Passcode */}
          <div>
            <label className="block text-[12px] font-medium text-ink-secondary mb-1.5">
              {t('auth.passcodeLabel')}
            </label>
            <div className="relative">
              <KeyRound className="w-4 h-4 text-sky-500 absolute left-3.5 top-1/2 -translate-y-1/2" />
              <input
                type={showPass ? 'text' : 'password'}
                value={passcode}
                onChange={(e) => setPasscode(e.target.value.toUpperCase())}
                placeholder={t('auth.passcodePlaceholder')}
                autoFocus={!isDirectByCode}
                autoComplete="off"
                className="w-full h-11 pl-10 pr-10 rounded-xl bg-canvas border border-line font-mono text-[15px] tracking-[0.14em] text-ink placeholder:text-ink-muted/60 placeholder:tracking-normal placeholder:text-[13px] focus:outline-none focus:border-sky-500/70"
              />
              <button
                type="button"
                onClick={() => setShowPass((v) => !v)}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1.5 rounded-lg text-ink-muted hover:text-ink"
                aria-label={t('auth.passcodeToggleAria')}
              >
                {showPass ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
            <p className="text-[11px] text-ink-muted mt-1.5">{t('auth.lockoutHint')}</p>
          </div>

          {errMsg && (
            <div className="p-3 rounded-xl bg-rose-500/12 border border-rose-500/30 text-rose-500 dark:text-rose-300 text-[12px] flex items-start gap-2">
              <AlertCircle className="w-4 h-4 shrink-0 mt-0.5" />
              <span>{errMsg}</span>
            </div>
          )}

          <div className="flex items-center gap-2 pt-1">
            <button
              type="button"
              disabled={submitting}
              onClick={closeRemoteAuthPrompt}
              className="flex-1 h-11 rounded-xl bg-elevated hover:bg-subtle border border-line text-[13px] font-medium text-ink-secondary whitespace-nowrap"
            >
              {t('common.cancel')}
            </button>
            <button
              type="submit"
              disabled={submitting || cleanCode.length < 6 || cleanPass.length < 6}
              className={`flex-[1.5] h-11 rounded-xl text-[13.5px] font-semibold inline-flex items-center justify-center gap-2 whitespace-nowrap disabled:opacity-45 transition-colors ${
                kind === 'remote-desktop'
                  ? 'bg-indigo-500 hover:bg-indigo-400 text-white'
                  : 'bg-emerald-500 hover:bg-emerald-400 text-slate-950'
              }`}
            >
              {submitting ? (
                <>
                  <Loader2 className="w-4 h-4 animate-spin shrink-0" />
                  {t('auth.verifying')}
                </>
              ) : kind === 'remote-desktop' ? (
                t('auth.submitDesktop')
              ) : (
                t('auth.submitShell')
              )}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
};
