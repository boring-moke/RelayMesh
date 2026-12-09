import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  ClipboardCheck,
  ClipboardPaste,
  ExternalLink,
  Hand,
  Keyboard,
  Maximize2,
  Minimize2,
  Monitor,
  MousePointer2,
  RefreshCw,
  Send,
  ShieldOff,
  Volume2,
  VolumeX,
  X,
} from 'lucide-react';
import { isWailsRuntime } from '../api/bridge';
import { useLang } from '../i18n';
import { useRelay } from '../store/RelayContext';
import type { RemoteDesktopMsg } from '../types/relaymesh';
import { copyToClipboard } from '../utils/format';

type TouchControlMode = 'direct' | 'trackpad';

export const RemoteDesktopModal: React.FC = () => {
  const { activeRemoteDesktop, closeRemoteDesktop, openAppTunnel, toast } = useRelay();
  const { t } = useLang();
  const tRef = useRef(t);
  tRef.current = t;

  const wsRef = useRef<WebSocket | null>(null);
  const imgRef = useRef<HTMLImageElement | null>(null);
  const stageRef = useRef<HTMLDivElement | null>(null);
  const imeInputRef = useRef<HTMLInputElement | null>(null);
  const lastMoveRef = useRef<number>(0);

  // Web Audio API real-time PCM player refs
  const audioCtxRef = useRef<AudioContext | null>(null);
  const audioGainRef = useRef<GainNode | null>(null);
  const audioNextTimeRef = useRef<number>(0);

  // IME composition tracking ref
  const isComposingRef = useRef<boolean>(false);

  // Mobile touch gesture state
  const touchStartRef = useRef<{
    x: number;
    y: number;
    time: number;
    moved: boolean;
    twoFinger: boolean;
    lastY: number;
  } | null>(null);
  const lastTapTimeRef = useRef<number>(0);
  const longPressTimerRef = useRef<number | null>(null);
  const longPressedRef = useRef<boolean>(false);

  const [status, setStatus] = useState<'connecting' | 'connected' | 'revoked' | 'closed' | 'error'>(
    'connecting',
  );
  const [frameSrc, setFrameSrc] = useState<string>('');
  const [resolution, setResolution] = useState<{ w: number; h: number }>({ w: 0, h: 0 });
  const [infoBanner, setInfoBanner] = useState<string>('');
  const [errorText, setErrorText] = useState<string>('');
  const [revokedReason, setRevokedReason] = useState<string>('');
  const [quality, setQuality] = useState<number>(62);
  const [fps, setFps] = useState<number>(12);
  const [fullscreen, setFullscreen] = useState<boolean>(false);
  const [textInput, setTextInput] = useState<string>('');
  const [touchMode, setTouchMode] = useState<TouchControlMode>('direct');
  const [cursorNorm, setCursorNorm] = useState<{ x: number; y: number }>({ x: 0.5, y: 0.5 });
  const [clipboardSync, setClipboardSync] = useState<boolean>(true);
  const [clipBadge, setClipBadge] = useState<string>('');
  const [audioEnabled, setAudioEnabled] = useState<boolean>(false);
  const [audioVolume, setAudioVolume] = useState<number>(0.85);
  const [showHotkeys, setShowHotkeys] = useState<boolean>(() =>
    typeof window !== 'undefined' ? window.innerWidth < 768 : false,
  );

  const isDesktopWails = isWailsRuntime();

  const stopAudioEngine = useCallback(() => {
    audioNextTimeRef.current = 0;
    if (audioCtxRef.current) {
      try {
        void audioCtxRef.current.close();
      } catch {
        // ignore close errors
      }
      audioCtxRef.current = null;
      audioGainRef.current = null;
    }
  }, []);

  const ensureAudioEngine = useCallback(() => {
    if (audioCtxRef.current) {
      if (audioCtxRef.current.state === 'suspended') {
        void audioCtxRef.current.resume().catch(() => {});
      }
      return audioCtxRef.current;
    }
    const Ctor =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctor) return null;
    const ctx = new Ctor({ sampleRate: 24000 });
    const gain = ctx.createGain();
    gain.gain.value = audioVolume;
    gain.connect(ctx.destination);
    audioCtxRef.current = ctx;
    audioGainRef.current = gain;
    audioNextTimeRef.current = ctx.currentTime + 0.04;
    if (ctx.state === 'suspended') {
      void ctx.resume().catch(() => {});
    }
    return ctx;
  }, [audioVolume]);

  const playPCMChunk = useCallback((b64: string, sampleRate = 24000, channels = 1) => {
    const ctx = audioCtxRef.current;
    const gain = audioGainRef.current;
    if (!ctx || !gain) return;
    if (ctx.state === 'suspended') {
      void ctx.resume().catch(() => {});
    }
    try {
      const binStr = atob(b64);
      const byteLen = binStr.length;
      const sampleCount = Math.floor(byteLen / 2);
      if (sampleCount <= 0) return;
      const chCount = Math.max(1, channels);
      const frames = Math.floor(sampleCount / chCount);
      if (frames <= 0) return;

      const bytes = new Uint8Array(byteLen);
      for (let i = 0; i < byteLen; i++) bytes[i] = binStr.charCodeAt(i);
      const dv = new DataView(bytes.buffer);

      const audioBuf = ctx.createBuffer(chCount, frames, sampleRate || 24000);
      for (let c = 0; c < chCount; c++) {
        const chData = audioBuf.getChannelData(c);
        for (let f = 0; f < frames; f++) {
          const s16 = dv.getInt16((f * chCount + c) * 2, true);
          chData[f] = s16 / 32768.0;
        }
      }

      const src = ctx.createBufferSource();
      src.buffer = audioBuf;
      src.connect(gain);

      const now = ctx.currentTime;
      // Clamp jitter buffer between 20ms and 240ms to keep voice/video tightly synced
      if (audioNextTimeRef.current < now + 0.015 || audioNextTimeRef.current > now + 0.28) {
        audioNextTimeRef.current = now + 0.04;
      }
      src.start(audioNextTimeRef.current);
      audioNextTimeRef.current += audioBuf.duration;
    } catch {
      // Drop malformed PCM packet safely
    }
  }, []);

  useEffect(() => {
    if (audioGainRef.current) {
      audioGainRef.current.gain.value = audioVolume;
    }
  }, [audioVolume]);

  const sendMsg = useCallback((msg: RemoteDesktopMsg) => {
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(msg));
    }
  }, []);

  useEffect(() => {
    if (!activeRemoteDesktop) return;
    setStatus('connecting');
    setFrameSrc('');
    setInfoBanner('');
    setErrorText('');
    setRevokedReason('');
    setClipBadge('');
    setAudioEnabled(false);
    setClipboardSync(true);
    setFps(12);
    setResolution({ w: 0, h: 0 });
    stopAudioEngine();

    const ws = new WebSocket(activeRemoteDesktop.wsUrl);
    wsRef.current = ws;

    ws.onopen = () => {
      setStatus('connected');
      const mobileScreen = typeof window !== 'undefined' && window.innerWidth < 768;
      ws.send(
        JSON.stringify({
          type: 'config',
          quality: mobileScreen ? 52 : 62,
          fps: 12,
          maxWidth: mobileScreen ? 960 : 1280,
          clipboardSync: true,
        }),
      );
    };

    ws.onmessage = (ev) => {
      try {
        const msg = JSON.parse(String(ev.data)) as RemoteDesktopMsg;
        if (msg.type === 'revoked') {
          const reason = msg.message || msg.reason || tRef.current('rd.revokedDefault');
          setFrameSrc('');
          stopAudioEngine();
          setAudioEnabled(false);
          setStatus('revoked');
          setRevokedReason(reason);
          setErrorText(reason);
          toast('warning', tRef.current('rd.revokedToast'), reason);
          try {
            ws.close();
          } catch {
            // ignore
          }
          return;
        }
        if (msg.type === 'frame' && msg.data) {
          setFrameSrc(`data:image/jpeg;base64,${msg.data}`);
          if (msg.width && msg.height) setResolution({ w: msg.width, h: msg.height });
          setErrorText('');
        } else if (msg.type === 'audio_pcm' && msg.data) {
          playPCMChunk(msg.data, msg.sampleRate || 24000, msg.channels || 1);
        } else if (msg.type === 'audio_config') {
          if (msg.audioEnabled === false) {
            setAudioEnabled(false);
            stopAudioEngine();
          }
          if (msg.message) {
            toast('info', tRef.current('rd.audio.noticeToast'), msg.message);
          }
        } else if (msg.type === 'clipboard_sync' && msg.text) {
          void copyToClipboard(msg.text).then((ok) => {
            if (ok) {
              setClipBadge(tRef.current('rd.clip.syncedRemote'));
              window.setTimeout(() => setClipBadge(''), 2200);
            }
          });
        } else if (msg.type === 'info') {
          if (msg.width && msg.height) setResolution({ w: msg.width, h: msg.height });
          if (msg.message) setInfoBanner(msg.message);
        } else if (msg.type === 'error' && msg.message) {
          setErrorText(msg.message);
        }
      } catch {
        // Ignore malformed frames
      }
    };

    ws.onerror = () => {
      setStatus((prev) => (prev === 'revoked' ? 'revoked' : 'error'));
      setErrorText((prev) => prev || tRef.current('rd.connLost'));
    };

    ws.onclose = () => {
      stopAudioEngine();
      setAudioEnabled(false);
      setStatus((prev) => (prev === 'revoked' || prev === 'error' ? prev : 'closed'));
    };

    return () => {
      if (longPressTimerRef.current !== null) {
        window.clearTimeout(longPressTimerRef.current);
      }
      stopAudioEngine();
      ws.close();
      wsRef.current = null;
    };
  }, [activeRemoteDesktop, playPCMChunk, stopAudioEngine, toast]);

  if (!activeRemoteDesktop) return null;

  const clientPointToNorm = (clientX: number, clientY: number): { x: number; y: number } | null => {
    const img = imgRef.current;
    if (!img) return null;
    const rect = img.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return null;
    const x = Math.min(1, Math.max(0, (clientX - rect.left) / rect.width));
    const y = Math.min(1, Math.max(0, (clientY - rect.top) / rect.height));
    return { x, y };
  };

  const buttonName = (b: number): 'left' | 'middle' | 'right' => {
    if (b === 2) return 'right';
    if (b === 1) return 'middle';
    return 'left';
  };

  // Desktop Mouse Handlers
  const handleMouseMove = (e: React.MouseEvent) => {
    const now = Date.now();
    if (now - lastMoveRef.current < 40) return;
    lastMoveRef.current = now;
    const coords = clientPointToNorm(e.clientX, e.clientY);
    if (coords) {
      setCursorNorm(coords);
      sendMsg({ type: 'mouse_move', x: coords.x, y: coords.y });
    }
  };

  const handleMouseDown = (e: React.MouseEvent) => {
    e.preventDefault();
    stageRef.current?.focus();
    const coords = clientPointToNorm(e.clientX, e.clientY);
    if (coords) {
      setCursorNorm(coords);
      sendMsg({ type: 'mouse_down', x: coords.x, y: coords.y, button: buttonName(e.button) });
    }
  };

  const handleMouseUp = (e: React.MouseEvent) => {
    e.preventDefault();
    const coords = clientPointToNorm(e.clientX, e.clientY);
    if (coords) sendMsg({ type: 'mouse_up', x: coords.x, y: coords.y, button: buttonName(e.button) });
  };

  const handleDoubleClick = (e: React.MouseEvent) => {
    e.preventDefault();
    const coords = clientPointToNorm(e.clientX, e.clientY);
    if (coords) sendMsg({ type: 'mouse_dblclick', x: coords.x, y: coords.y, button: 'left' });
  };

  const handleWheel = (e: React.WheelEvent) => {
    const coords = clientPointToNorm(e.clientX, e.clientY);
    if (coords) sendMsg({ type: 'mouse_wheel', x: coords.x, y: coords.y, deltaY: Math.round(e.deltaY) });
  };

  // Mobile Touch Gesture Handlers (iPhone & Android controlling any remote PC / device)
  const clearLongPress = () => {
    if (longPressTimerRef.current !== null) {
      window.clearTimeout(longPressTimerRef.current);
      longPressTimerRef.current = null;
    }
  };

  const handleTouchStart = (e: React.TouchEvent) => {
    clearLongPress();
    longPressedRef.current = false;

    if (e.touches.length === 2) {
      const avgY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
      touchStartRef.current = { x: 0, y: avgY, time: Date.now(), moved: false, twoFinger: true, lastY: avgY };
      return;
    }
    if (e.touches.length !== 1) return;
    const t0 = e.touches[0];
    touchStartRef.current = {
      x: t0.clientX,
      y: t0.clientY,
      time: Date.now(),
      moved: false,
      twoFinger: false,
      lastY: t0.clientY,
    };

    const targetCoords = touchMode === 'direct' ? clientPointToNorm(t0.clientX, t0.clientY) : cursorNorm;
    if (targetCoords) {
      setCursorNorm(targetCoords);
      sendMsg({ type: 'mouse_move', x: targetCoords.x, y: targetCoords.y });
      longPressTimerRef.current = window.setTimeout(() => {
        longPressedRef.current = true;
        sendMsg({ type: 'mouse_down', x: targetCoords.x, y: targetCoords.y, button: 'right' });
        sendMsg({ type: 'mouse_up', x: targetCoords.x, y: targetCoords.y, button: 'right' });
      }, 450);
    }
  };

  const handleTouchMove = (e: React.TouchEvent) => {
    const st = touchStartRef.current;
    if (!st) return;

    if (e.touches.length === 2 && st.twoFinger) {
      const avgY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
      const dy = st.lastY - avgY;
      if (Math.abs(dy) >= 6) {
        st.lastY = avgY;
        st.moved = true;
        sendMsg({ type: 'mouse_wheel', x: cursorNorm.x, y: cursorNorm.y, deltaY: Math.round(dy * 5) });
      }
      return;
    }

    if (e.touches.length !== 1 || st.twoFinger) return;
    const t0 = e.touches[0];
    const dx = t0.clientX - st.x;
    const dy = t0.clientY - st.y;
    if (Math.hypot(dx, dy) > 8) {
      st.moved = true;
      clearLongPress();
    }

    const now = Date.now();
    if (now - lastMoveRef.current < 35) return;
    lastMoveRef.current = now;

    if (touchMode === 'trackpad') {
      const img = imgRef.current;
      const rect = img?.getBoundingClientRect();
      const scaleW = rect && rect.width > 0 ? rect.width : 360;
      const scaleH = rect && rect.height > 0 ? rect.height : 240;
      const nextX = Math.min(1, Math.max(0, cursorNorm.x + (dx / scaleW) * 1.25));
      const nextY = Math.min(1, Math.max(0, cursorNorm.y + (dy / scaleH) * 1.25));
      st.x = t0.clientX;
      st.y = t0.clientY;
      setCursorNorm({ x: nextX, y: nextY });
      sendMsg({ type: 'mouse_move', x: nextX, y: nextY });
    } else {
      const coords = clientPointToNorm(t0.clientX, t0.clientY);
      if (coords) {
        setCursorNorm(coords);
        sendMsg({ type: 'mouse_move', x: coords.x, y: coords.y });
      }
    }
  };

  const handleTouchEnd = () => {
    clearLongPress();
    const st = touchStartRef.current;
    touchStartRef.current = null;
    if (!st || st.twoFinger || st.moved || longPressedRef.current) return;

    const pt = cursorNorm;
    const now = Date.now();
    if (now - lastTapTimeRef.current < 300) {
      lastTapTimeRef.current = 0;
      sendMsg({ type: 'mouse_dblclick', x: pt.x, y: pt.y, button: 'left' });
    } else {
      lastTapTimeRef.current = now;
      sendMsg({ type: 'mouse_down', x: pt.x, y: pt.y, button: 'left' });
      sendMsg({ type: 'mouse_up', x: pt.x, y: pt.y, button: 'left' });
    }
  };

  // Sync local clipboard and paste into remote on Ctrl+V
  const pushLocalClipboardToRemote = async (autoPaste = true) => {
    try {
      if (!navigator.clipboard?.readText) {
        toast('info', t('rd.clip.useInputHint'));
        imeInputRef.current?.focus();
        return;
      }
      const txt = await navigator.clipboard.readText();
      if (!txt) {
        toast('info', t('rd.clip.empty'));
        return;
      }
      sendMsg({ type: 'clipboard_set', text: txt, autoPaste });
      setClipBadge(autoPaste ? t('rd.clip.pastedRemote') : t('rd.clip.pushedRemote'));
      window.setTimeout(() => setClipBadge(''), 2000);
    } catch {
      toast('info', t('rd.clip.permHint'));
      imeInputRef.current?.focus();
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Control' || e.key === 'Shift' || e.key === 'Alt' || e.key === 'Process') return;
    // Intercept Ctrl+V when shared clipboard is enabled so local text transfers cleanly to remote!
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'v' && clipboardSync) {
      e.preventDefault();
      void pushLocalClipboardToRemote(true);
      return;
    }
    e.preventDefault();
    sendMsg({
      type: 'key_tap',
      key: e.key,
      ctrl: e.ctrlKey,
      alt: e.altKey,
      shift: e.shiftKey,
      meta: e.metaKey,
    });
  };

  // IME-aware real-time text & composition sharing
  const handleSendText = (e: React.FormEvent) => {
    e.preventDefault();
    if (!textInput) return;
    sendMsg({ type: 'ime_commit', text: textInput });
    setTextInput('');
  };

  const handleIMECompositionStart = () => {
    isComposingRef.current = true;
  };

  const handleIMECompositionEnd = (e: React.CompositionEvent<HTMLInputElement>) => {
    isComposingRef.current = false;
    const committed = e.data;
    if (committed) {
      sendMsg({ type: 'ime_commit', text: committed });
      window.setTimeout(() => setTextInput(''), 0);
    }
  };

  const handleInputPaste = (e: React.ClipboardEvent<HTMLInputElement>) => {
    const pasted = e.clipboardData.getData('text');
    if (pasted && clipboardSync) {
      e.preventDefault();
      sendMsg({ type: 'clipboard_set', text: pasted, autoPaste: true });
      setClipBadge(t('rd.clip.sharedAndPasted'));
      window.setTimeout(() => setClipBadge(''), 2000);
      setTextInput('');
    }
  };

  const toggleClipboardSync = () => {
    const next = !clipboardSync;
    setClipboardSync(next);
    sendMsg({ type: 'config', quality, fps, clipboardSync: next });
    toast('info', next ? t('rd.clip.onToast') : t('rd.clip.offToast'));
  };

  const toggleAudioSync = () => {
    const next = !audioEnabled;
    if (next) {
      const ctx = ensureAudioEngine();
      if (!ctx) {
        toast('error', t('rd.audio.unsupported'));
        return;
      }
      setAudioEnabled(true);
      sendMsg({ type: 'audio_config', audioEnabled: true });
      toast('success', t('rd.audio.enabledToast'));
    } else {
      setAudioEnabled(false);
      sendMsg({ type: 'audio_config', audioEnabled: false });
      stopAudioEngine();
    }
  };

  const applyQuality = (q: number) => {
    setQuality(q);
    sendMsg({ type: 'config', quality: q, fps, clipboardSync });
  };

  const applyFPS = (f: number) => {
    setFps(f);
    sendMsg({ type: 'config', quality, fps: f, clipboardSync });
  };

  const triggerRightClick = () => {
    sendMsg({ type: 'mouse_down', x: cursorNorm.x, y: cursorNorm.y, button: 'right' });
    sendMsg({ type: 'mouse_up', x: cursorNorm.x, y: cursorNorm.y, button: 'right' });
  };

  const handleFallbackRDP = async () => {
    await openAppTunnel(activeRemoteDesktop.nodeId, 'builtin-remote-desktop', 3389, true);
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/85 backdrop-blur-sm flex items-center justify-center sm:p-3">
      <div
        className={`flex flex-col bg-[#0b0f18] sm:border border-line-strong sm:rounded-2xl shadow-2xl overflow-hidden transition-all pt-safe pb-safe ${
          fullscreen ? 'w-full h-full' : 'w-full h-full sm:w-[95vw] sm:max-w-[1300px] sm:h-[90vh]'
        }`}
      >
        {/* Top Control Toolbar */}
        <div className="min-h-12 px-3 sm:px-4 py-1.5 bg-[#101624] border-b border-line flex items-center justify-between gap-2 shrink-0">
          <div className="flex items-center gap-2 min-w-0">
            <Monitor className="w-4 h-4 text-sky-400 shrink-0" />
            <span className="text-[13px] font-semibold text-white truncate">
              {activeRemoteDesktop.nodeName}
            </span>
            <span
              className={`px-2 py-0.5 rounded-full text-[10.5px] font-mono border whitespace-nowrap ${
                status === 'connected'
                  ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
                  : status === 'connecting'
                    ? 'bg-sky-500/15 text-sky-300 border-sky-500/30'
                    : 'bg-rose-500/15 text-rose-300 border-rose-500/30'
              }`}
            >
              {status === 'connected'
                ? resolution.w > 0
                  ? `${resolution.w}×${resolution.h}`
                  : t('rd.status.connected')
                : status === 'connecting'
                  ? t('rd.status.connecting')
                  : status === 'revoked'
                    ? t('rd.status.revoked')
                    : t('rd.status.disconnected')}
            </span>
            {clipBadge && (
              <span className="hidden md:inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-sky-500/15 border border-sky-500/30 text-sky-300 text-[10.5px] whitespace-nowrap">
                <ClipboardCheck className="w-3 h-3" />
                {clipBadge}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            {/* Synchronized Real-Time System Audio Toggle */}
            <button
              type="button"
              disabled={status !== 'connected'}
              onClick={toggleAudioSync}
              className={`h-8 px-2.5 rounded-lg border text-[11px] font-medium inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-40 ${
                audioEnabled
                  ? 'bg-emerald-500/20 border-emerald-400/40 text-emerald-200'
                  : 'bg-[#182034] border-line text-slate-200'
              }`}
              title={audioEnabled ? t('rd.audio.onTip') : t('rd.audio.offTip')}
            >
              {audioEnabled ? <Volume2 className="w-3.5 h-3.5" /> : <VolumeX className="w-3.5 h-3.5" />}
              <span className="hidden sm:inline">{audioEnabled ? t('rd.audio.on') : t('rd.audio.off')}</span>
            </button>

            {audioEnabled && (
              <input
                type="range"
                min={0}
                max={1}
                step={0.05}
                value={audioVolume}
                onChange={(e) => setAudioVolume(Number(e.target.value))}
                className="hidden lg:block w-16 accent-emerald-400"
                title={t('rd.audio.volumeTip')}
              />
            )}

            {/* Shared Clipboard Toggle + Instant Paste */}
            <button
              type="button"
              disabled={status !== 'connected'}
              onClick={toggleClipboardSync}
              className={`h-8 px-2 rounded-lg border text-[11px] font-medium inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-40 ${
                clipboardSync
                  ? 'bg-sky-500/20 border-sky-400/40 text-sky-200'
                  : 'bg-[#182034] border-line text-slate-400'
              }`}
              title={t('rd.clip.toggleTip')}
            >
              <ClipboardCheck className="w-3.5 h-3.5" />
              <span className="hidden lg:inline">{t('rd.clip.label')}</span>
            </button>

            <button
              type="button"
              disabled={status !== 'connected'}
              onClick={() => void pushLocalClipboardToRemote(true)}
              className="h-8 px-2 rounded-lg bg-[#182034] hover:bg-[#222d47] border border-line text-[11px] text-slate-200 inline-flex items-center gap-1 whitespace-nowrap disabled:opacity-40"
              title={t('rd.clip.pasteTip')}
            >
              <ClipboardPaste className="w-3.5 h-3.5 text-sky-400" />
              <span className="hidden xl:inline">{t('rd.clip.paste')}</span>
            </button>

            {/* Touch Mode Toggle (Direct Tap vs Precision Trackpad) */}
            <button
              type="button"
              onClick={() => setTouchMode((m) => (m === 'direct' ? 'trackpad' : 'direct'))}
              className={`h-8 px-2 rounded-lg border text-[11px] font-medium inline-flex items-center gap-1 whitespace-nowrap ${
                touchMode === 'trackpad'
                  ? 'bg-indigo-500/25 border-indigo-400/40 text-indigo-200'
                  : 'bg-[#182034] border-line text-slate-200'
              }`}
              title={t('rd.touch.toggleTip')}
            >
              {touchMode === 'trackpad' ? (
                <MousePointer2 className="w-3.5 h-3.5" />
              ) : (
                <Hand className="w-3.5 h-3.5" />
              )}
              <span className="hidden xl:inline">
                {touchMode === 'trackpad' ? t('rd.touch.trackpad') : t('rd.touch.direct')}
              </span>
            </button>

            <button
              type="button"
              onClick={() => setShowHotkeys((v) => !v)}
              className={`h-8 px-2 rounded-lg border text-[11px] inline-flex items-center gap-1 ${
                showHotkeys
                  ? 'bg-sky-500/20 border-sky-400/40 text-sky-200'
                  : 'bg-[#182034] border-line text-slate-200'
              }`}
              title={t('rd.hotkeysTip')}
            >
              <Keyboard className="w-3.5 h-3.5" />
            </button>

            <select
              value={quality}
              onChange={(e) => applyQuality(Number(e.target.value))}
              className="hidden sm:block h-8 px-2 rounded-lg bg-[#182034] border border-line text-[11px] text-slate-200 focus:outline-none"
              title={t('rd.qualityTip')}
            >
              <option value={45}>{t('rd.quality.low')}</option>
              <option value={62}>{t('rd.quality.standard')}</option>
              <option value={80}>{t('rd.quality.hd')}</option>
            </select>

            <select
              value={fps}
              onChange={(e) => applyFPS(Number(e.target.value))}
              className="hidden md:block h-8 px-2 rounded-lg bg-[#182034] border border-line text-[11px] text-slate-200 focus:outline-none"
              title={t('rd.fpsTip')}
            >
              <option value={12}>{t('rd.fps.auto')}</option>
              <option value={8}>{t('rd.fps.balanced')}</option>
              <option value={5}>{t('rd.fps.saver')}</option>
              <option value={2}>{t('rd.fps.low')}</option>
            </select>

            <button
              type="button"
              disabled={status !== 'connected'}
              onClick={() => sendMsg({ type: 'refresh' })}
              className="h-8 w-8 rounded-lg bg-[#182034] hover:bg-[#222d47] border border-line text-slate-200 inline-flex items-center justify-center disabled:opacity-40"
              title={t('rd.refreshTip')}
            >
              <RefreshCw className="w-3.5 h-3.5" />
            </button>

            {isDesktopWails && (
              <button
                type="button"
                onClick={() => void handleFallbackRDP()}
                className="hidden xl:inline-flex h-8 px-2.5 rounded-lg bg-sky-500/15 hover:bg-sky-500/25 border border-sky-500/30 text-[11px] text-sky-300 items-center gap-1 whitespace-nowrap"
              >
                <ExternalLink className="w-3 h-3" />
                {t('rd.rdpBtn')}
              </button>
            )}

            <button
              type="button"
              onClick={() => setFullscreen((v) => !v)}
              className="hidden sm:flex h-8 w-8 rounded-lg bg-[#182034] hover:bg-[#222d47] border border-line text-slate-300 items-center justify-center"
              title={t('rd.fullscreenTip')}
            >
              {fullscreen ? <Minimize2 className="w-3.5 h-3.5" /> : <Maximize2 className="w-3.5 h-3.5" />}
            </button>

            <button
              type="button"
              onClick={closeRemoteDesktop}
              className="h-8 w-8 rounded-lg bg-rose-500/20 hover:bg-rose-500/35 border border-rose-500/35 text-rose-200 flex items-center justify-center"
              title={t('rd.disconnectTip')}
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* Info / Error Banner */}
        {(infoBanner || errorText) && status !== 'revoked' && (
          <div className="px-3 sm:px-4 py-2 bg-amber-500/12 border-b border-amber-500/30 flex items-center justify-between gap-2 text-[11.5px] text-amber-200 shrink-0">
            <div className="flex items-center gap-2 min-w-0">
              <AlertTriangle className="w-4 h-4 text-amber-400 shrink-0" />
              <span className="line-clamp-2">{errorText || infoBanner}</span>
            </div>
            {isDesktopWails && (
              <button
                type="button"
                onClick={() => void handleFallbackRDP()}
                className="px-2.5 py-1 rounded-md bg-amber-500/20 border border-amber-400/40 text-amber-100 text-[11px] font-medium whitespace-nowrap shrink-0"
              >
                {t('rd.rdpBtn')}
              </button>
            )}
          </div>
        )}

        {/* Interactive Screen Stage (or Safe Lock Screen when Revoked) */}
        <div
          ref={stageRef}
          tabIndex={0}
          onKeyDown={handleKeyDown}
          onContextMenu={(e) => e.preventDefault()}
          onTouchStart={handleTouchStart}
          onTouchMove={handleTouchMove}
          onTouchEnd={handleTouchEnd}
          className="flex-1 min-h-0 bg-black flex items-center justify-center overflow-hidden relative outline-none cursor-crosshair touch-none select-none"
        >
          {status === 'revoked' ? (
            <div className="max-w-md mx-auto p-6 rounded-2xl bg-[#131927] border border-rose-500/35 text-center space-y-3 shadow-2xl">
              <div className="w-12 h-12 rounded-2xl bg-rose-500/15 border border-rose-500/30 mx-auto flex items-center justify-center text-rose-400">
                <ShieldOff className="w-6 h-6" />
              </div>
              <div className="text-[15px] font-semibold text-white">{t('rd.revokedTitle')}</div>
              <p className="text-[12.5px] text-slate-300 leading-relaxed">{revokedReason}</p>
              <button
                type="button"
                onClick={closeRemoteDesktop}
                className="h-9 px-5 rounded-xl bg-rose-500 hover:bg-rose-400 text-white text-[13px] font-semibold whitespace-nowrap"
              >
                {t('rd.revokedClose')}
              </button>
            </div>
          ) : frameSrc ? (
            <div className="relative max-w-full max-h-full flex items-center justify-center">
              <img
                ref={imgRef}
                src={frameSrc}
                alt="Remote Desktop Screen"
                draggable={false}
                onMouseMove={handleMouseMove}
                onMouseDown={handleMouseDown}
                onMouseUp={handleMouseUp}
                onDoubleClick={handleDoubleClick}
                onWheel={handleWheel}
                className="max-w-full max-h-full object-contain select-none"
              />
              {touchMode === 'trackpad' && (
                <div
                  style={{ left: `${cursorNorm.x * 100}%`, top: `${cursorNorm.y * 100}%` }}
                  className="pointer-events-none absolute w-4 h-4 -ml-2 -mt-2 rounded-full border-2 border-sky-400 bg-sky-400/30 shadow-[0_0_8px_rgba(56,189,248,0.9)]"
                />
              )}
            </div>
          ) : (
            <div className="text-center space-y-2 text-slate-400 text-[13px] px-6">
              <Monitor className="w-10 h-10 mx-auto text-slate-600 animate-pulse" />
              <div>{t('rd.connectingTitle')}</div>
              <div className="text-[11.5px] text-slate-500">{t('rd.connectingSub')}</div>
            </div>
          )}
        </div>

        {/* Mobile / Touch Quick Hotkey Strip */}
        {showHotkeys && status === 'connected' && (
          <div className="px-3 py-1.5 bg-[#0e1422] border-t border-line flex items-center gap-1.5 overflow-x-auto shrink-0">
            <button
              type="button"
              onClick={triggerRightClick}
              className="h-7 px-2.5 rounded-lg bg-[#1a243a] text-slate-200 text-[11px] font-medium whitespace-nowrap"
            >
              {t('rd.key.rightClick')}
            </button>
            <button
              type="button"
              onClick={() => sendMsg({ type: 'key_tap', key: 'Escape' })}
              className="h-7 px-2.5 rounded-lg bg-[#1a243a] text-slate-200 text-[11px] font-mono whitespace-nowrap"
            >
              Esc
            </button>
            <button
              type="button"
              onClick={() => sendMsg({ type: 'key_tap', key: 'Tab' })}
              className="h-7 px-2.5 rounded-lg bg-[#1a243a] text-slate-200 text-[11px] font-mono whitespace-nowrap"
            >
              Tab
            </button>
            <button
              type="button"
              onClick={() => sendMsg({ type: 'key_tap', key: 'Meta' })}
              className="h-7 px-2.5 rounded-lg bg-[#1a243a] text-slate-200 text-[11px] font-mono whitespace-nowrap"
            >
              Win
            </button>
            <button
              type="button"
              onClick={() => sendMsg({ type: 'key_tap', key: 'c', ctrl: true })}
              className="h-7 px-2.5 rounded-lg bg-[#1a243a] text-slate-200 text-[11px] font-mono whitespace-nowrap"
            >
              Ctrl+C
            </button>
            <button
              type="button"
              onClick={() => void pushLocalClipboardToRemote(true)}
              className="h-7 px-2.5 rounded-lg bg-sky-500/20 text-sky-200 text-[11px] font-mono whitespace-nowrap"
            >
              {t('rd.key.sharedPaste')}
            </button>
            <button
              type="button"
              onClick={() => sendMsg({ type: 'key_tap', key: 'Tab', alt: true })}
              className="h-7 px-2.5 rounded-lg bg-[#1a243a] text-slate-200 text-[11px] font-mono whitespace-nowrap"
            >
              Alt+Tab
            </button>
            <button
              type="button"
              onClick={() => sendMsg({ type: 'key_tap', key: 'Backspace' })}
              className="h-7 px-2.5 rounded-lg bg-[#1a243a] text-slate-200 text-[11px] font-mono whitespace-nowrap"
            >
              {t('rd.key.backspace')}
            </button>
            <button
              type="button"
              onClick={() => sendMsg({ type: 'key_tap', key: 'Enter' })}
              className="h-7 px-2.5 rounded-lg bg-sky-500/25 text-sky-200 text-[11px] font-mono whitespace-nowrap"
            >
              {t('rd.key.enter')}
            </button>
          </div>
        )}

        {/* Bottom Remote IME & Clipboard Sync Bar */}
        <form
          onSubmit={handleSendText}
          className="h-12 px-3 sm:px-4 bg-[#101624] border-t border-line flex items-center gap-2 shrink-0"
        >
          <span className="hidden sm:inline px-2 py-0.5 rounded bg-sky-500/12 border border-sky-500/25 text-[10.5px] font-medium text-sky-300 whitespace-nowrap">
            {t('rd.imeBadge')}
          </span>
          <input
            ref={imeInputRef}
            type="text"
            disabled={status !== 'connected'}
            value={textInput}
            onChange={(e) => setTextInput(e.target.value)}
            onCompositionStart={handleIMECompositionStart}
            onCompositionEnd={handleIMECompositionEnd}
            onPaste={handleInputPaste}
            placeholder={t('rd.imePlaceholder')}
            className="flex-1 h-8 px-3 rounded-lg bg-[#0b0f18] border border-line text-[13px] text-slate-100 placeholder:text-slate-500 focus:outline-none focus:border-sky-500/60 disabled:opacity-50"
          />
          <button
            type="submit"
            disabled={!textInput || status !== 'connected'}
            className="h-8 px-3.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 text-[12px] font-semibold inline-flex items-center gap-1 disabled:opacity-40 whitespace-nowrap"
          >
            <Send className="w-3.5 h-3.5" />
            {t('rd.imeSend')}
          </button>
        </form>
      </div>
    </div>
  );
};
