import React, { useEffect, useRef, useState } from 'react';
import { Copy, ExternalLink, Send, Terminal, Trash2, X } from 'lucide-react';
import { isWailsRuntime } from '../api/bridge';
import { useLang } from '../i18n';
import { useRelay } from '../store/RelayContext';
import type { RemoteShellMsg } from '../types/relaymesh';
import { copyToClipboard } from '../utils/format';

interface ShellChunk {
  id: number;
  stream: 'stdout' | 'stderr' | 'sys';
  text: string;
}

export const RemoteShellModal: React.FC = () => {
  const { activeRemoteShell, closeRemoteShell, openAppTunnel, toast } = useRelay();
  const { t } = useLang();
  const tRef = useRef(t);
  tRef.current = t;

  const wsRef = useRef<WebSocket | null>(null);
  const outRef = useRef<HTMLDivElement | null>(null);
  const seqRef = useRef(1);

  const [status, setStatus] = useState<'connecting' | 'connected' | 'closed' | 'error'>('connecting');
  const [shellMeta, setShellMeta] = useState<string>('');
  const [chunks, setChunks] = useState<ShellChunk[]>([]);
  const [cmd, setCmd] = useState<string>('');
  const [history, setHistory] = useState<string[]>([]);
  const [histIdx, setHistIdx] = useState<number>(-1);

  const isDesktopWails = isWailsRuntime();

  useEffect(() => {
    if (!activeRemoteShell) return;
    setStatus('connecting');
    setShellMeta('');
    setChunks([
      {
        id: seqRef.current++,
        stream: 'sys',
        text: tRef.current('shell.connecting', { name: activeRemoteShell.nodeName }),
      },
    ]);

    const ws = new WebSocket(activeRemoteShell.wsUrl);
    wsRef.current = ws;

    ws.onopen = () => setStatus('connected');

    ws.onmessage = (ev) => {
      try {
        const msg = JSON.parse(String(ev.data)) as RemoteShellMsg;
        if (msg.type === 'revoked') {
          const reason = msg.message || msg.reason || tRef.current('shell.revokedDefault');
          setStatus('closed');
          setChunks((prev) => [
            ...prev,
            { id: seqRef.current++, stream: 'stderr', text: tRef.current('shell.revokedLine', { reason }) },
          ]);
          toast('warning', tRef.current('shell.revokedToast'), reason);
          try {
            ws.close();
          } catch {
            // ignore
          }
          return;
        }
        if (msg.type === 'ready') {
          setShellMeta(`${msg.shell || 'shell'} · ${msg.os || ''}`);
          setChunks((prev) => [
            ...prev,
            {
              id: seqRef.current++,
              stream: 'sys',
              text: tRef.current('shell.connected', {
                shell: msg.shell || 'shell',
                host: msg.hostname || '',
                cwd: msg.cwd || '',
              }),
            },
          ]);
        } else if (msg.type === 'output' && msg.data) {
          setChunks((prev) => [
            ...prev.slice(-400),
            {
              id: seqRef.current++,
              stream: msg.stream === 'stderr' ? 'stderr' : 'stdout',
              text: msg.data || '',
            },
          ]);
        } else if (msg.type === 'error' && msg.message) {
          setChunks((prev) => [
            ...prev,
            { id: seqRef.current++, stream: 'stderr', text: tRef.current('shell.errorLine', { msg: msg.message || '' }) },
          ]);
        } else if (msg.type === 'exit') {
          setStatus('closed');
          setChunks((prev) => [
            ...prev,
            { id: seqRef.current++, stream: 'sys', text: tRef.current('shell.exitLine', { code: msg.code ?? 0 }) },
          ]);
        }
      } catch {
        // Ignore parse error
      }
    };

    ws.onerror = () => setStatus('error');
    ws.onclose = () => setStatus((prev) => (prev === 'error' ? 'error' : 'closed'));

    return () => {
      ws.close();
      wsRef.current = null;
    };
  }, [activeRemoteShell, toast]);

  useEffect(() => {
    if (outRef.current) {
      outRef.current.scrollTop = outRef.current.scrollHeight;
    }
  }, [chunks]);

  if (!activeRemoteShell) return null;

  const sendRawLine = (line: string) => {
    const ws = wsRef.current;
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    setChunks((prev) => [...prev, { id: seqRef.current++, stream: 'sys', text: `$ ${line}\n` }]);
    ws.send(JSON.stringify({ type: 'input', data: `${line}\n` }));
    if (line.trim()) {
      setHistory((prev) => [line, ...prev.slice(0, 49)]);
    }
    setHistIdx(-1);
  };

  const sendCommand = (e: React.FormEvent) => {
    e.preventDefault();
    sendRawLine(cmd);
    setCmd('');
  };

  const recallHistory = (dir: 'up' | 'down') => {
    if (dir === 'up' && history.length > 0) {
      const next = Math.min(history.length - 1, histIdx + 1);
      setHistIdx(next);
      setCmd(history[next] ?? '');
    } else if (dir === 'down') {
      if (histIdx <= 0) {
        setHistIdx(-1);
        setCmd('');
      } else {
        const next = histIdx - 1;
        setHistIdx(next);
        setCmd(history[next] ?? '');
      }
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      recallHistory('up');
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      recallHistory('down');
    }
  };

  const handleCopyAll = async () => {
    const text = chunks.map((c) => c.text).join('');
    if (await copyToClipboard(text)) {
      toast('success', t('shell.copied'));
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/80 backdrop-blur-sm flex items-center justify-center sm:p-4">
      <div className="w-full h-full sm:w-[90vw] sm:max-w-[960px] sm:h-[78vh] flex flex-col bg-[#090d14] sm:border border-line-strong sm:rounded-2xl shadow-2xl overflow-hidden pt-safe pb-safe">
        {/* Header */}
        <div className="min-h-12 px-3 sm:px-4 py-1.5 bg-[#101624] border-b border-line flex items-center justify-between gap-2 shrink-0">
          <div className="flex items-center gap-2 min-w-0">
            <Terminal className="w-4 h-4 text-emerald-400 shrink-0" />
            <span className="text-[13px] font-semibold text-white truncate">
              {t('shell.title', { name: activeRemoteShell.nodeName })}
            </span>
            {shellMeta && (
              <span className="hidden sm:inline px-2 py-0.5 rounded-full text-[10.5px] font-mono bg-[#182034] text-slate-300 border border-line truncate">
                {shellMeta}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            {isDesktopWails && (
              <button
                type="button"
                onClick={() => void openAppTunnel(activeRemoteShell.nodeId, 'builtin-remote-shell', 22, false)}
                className="hidden sm:inline-flex h-8 px-2.5 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-[11px] text-emerald-300 items-center gap-1 whitespace-nowrap"
              >
                <ExternalLink className="w-3 h-3" />
                SSH (22)
              </button>
            )}
            <button
              type="button"
              onClick={() => void handleCopyAll()}
              title={t('shell.copyTip')}
              className="h-8 px-2.5 rounded-lg bg-[#182034] border border-line text-[11px] text-slate-200 inline-flex items-center gap-1"
            >
              <Copy className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={() => setChunks([])}
              title={t('shell.clearTip')}
              className="h-8 px-2.5 rounded-lg bg-[#182034] border border-line text-[11px] text-slate-200 inline-flex items-center gap-1"
            >
              <Trash2 className="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              onClick={closeRemoteShell}
              className="h-8 w-8 rounded-lg bg-rose-500/20 hover:bg-rose-500/35 border border-rose-500/35 text-rose-200 flex items-center justify-center"
              title={t('common.close')}
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Terminal Output */}
        <div
          ref={outRef}
          className="flex-1 min-h-0 overflow-auto p-3.5 sm:p-4 font-mono text-[12px] leading-relaxed whitespace-pre-wrap break-all select-text"
        >
          {chunks.map((c) => (
            <span
              key={c.id}
              className={
                c.stream === 'stderr'
                  ? 'text-rose-400'
                  : c.stream === 'sys'
                    ? 'text-sky-400'
                    : 'text-slate-100'
              }
            >
              {c.text}
            </span>
          ))}
        </div>

        {/* Mobile Quick Key Chips */}
        <div className="px-3 py-1.5 bg-[#0e1422] border-t border-line flex items-center gap-1.5 overflow-x-auto shrink-0">
          <button
            type="button"
            onClick={() => recallHistory('up')}
            className="h-7 px-2.5 rounded-lg bg-[#182034] text-slate-200 text-[11px] font-mono whitespace-nowrap"
          >
            {t('shell.prevCmd')}
          </button>
          <button
            type="button"
            onClick={() => recallHistory('down')}
            className="h-7 px-2.5 rounded-lg bg-[#182034] text-slate-200 text-[11px] font-mono whitespace-nowrap"
          >
            {t('shell.nextCmd')}
          </button>
          <button
            type="button"
            disabled={status !== 'connected'}
            onClick={() => sendRawLine('whoami')}
            className="h-7 px-2.5 rounded-lg bg-[#182034] text-slate-200 text-[11px] font-mono whitespace-nowrap disabled:opacity-40"
          >
            whoami
          </button>
          <button
            type="button"
            disabled={status !== 'connected'}
            onClick={() => sendRawLine('pwd')}
            className="h-7 px-2.5 rounded-lg bg-[#182034] text-slate-200 text-[11px] font-mono whitespace-nowrap disabled:opacity-40"
          >
            pwd
          </button>
          <button
            type="button"
            disabled={status !== 'connected'}
            onClick={() => sendRawLine('ls')}
            className="h-7 px-2.5 rounded-lg bg-[#182034] text-slate-200 text-[11px] font-mono whitespace-nowrap disabled:opacity-40"
          >
            ls
          </button>
        </div>

        {/* Command Input */}
        <form
          onSubmit={sendCommand}
          className="h-12 px-3 sm:px-4 bg-[#101624] border-t border-line flex items-center gap-2 shrink-0"
        >
          <span className="font-mono text-[13px] text-emerald-400 shrink-0">&gt;</span>
          <input
            type="text"
            autoFocus
            value={cmd}
            onChange={(e) => setCmd(e.target.value)}
            onKeyDown={handleKeyDown}
            disabled={status !== 'connected'}
            placeholder={status === 'connected' ? t('shell.placeholder') : t('shell.disconnectedPlaceholder')}
            className="flex-1 h-9 px-3 rounded-lg bg-[#090d14] border border-line font-mono text-[13px] text-slate-100 placeholder:text-slate-500 focus:outline-none focus:border-emerald-500/60"
          />
          <button
            type="submit"
            disabled={status !== 'connected'}
            className="h-9 px-3.5 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-slate-950 text-[12.5px] font-semibold inline-flex items-center gap-1 disabled:opacity-40 whitespace-nowrap"
          >
            <Send className="w-3.5 h-3.5" />
            {t('shell.run')}
          </button>
        </form>
      </div>
    </div>
  );
};
