export function formatBps(bps: number): string {
  if (!Number.isFinite(bps) || bps <= 0) return '0 B/s';
  const units = ['B/s', 'KB/s', 'MB/s', 'GB/s'];
  let v = bps;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${units[i]}`;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let v = bytes;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${units[i]}`;
}

export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '0s';
  const s = Math.floor(seconds);
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  const rem = s % 60;
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${rem}s`;
  return `${rem}s`;
}

export function formatTimestamp(ts: number): string {
  if (!ts) return '--';
  const ms = ts < 1e12 ? ts * 1000 : ts;
  const d = new Date(ms);
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const ss = String(d.getSeconds()).padStart(2, '0');
  return `${hh}:${mm}:${ss}`;
}

export function formatRelativeUptime(startedAt: number): string {
  if (!startedAt) return '--';
  const ms = startedAt < 1e12 ? startedAt * 1000 : startedAt;
  const diffSec = Math.max(0, Math.floor((Date.now() - ms) / 1000));
  return formatDuration(diffSec);
}

export function getRttTone(rttMs: number, status: string): {
  text: string;
  bg: string;
  dot: string;
} {
  if (status === 'offline') {
    return {
      text: 'text-rose-600 dark:text-rose-400',
      bg: 'bg-rose-500/10 border-rose-500/20',
      dot: 'bg-rose-500',
    };
  }
  if (rttMs <= 0) {
    return {
      text: 'text-ink-muted',
      bg: 'bg-elevated border-line',
      dot: 'bg-ink-muted',
    };
  }
  if (rttMs < 75) {
    return {
      text: 'text-emerald-600 dark:text-emerald-400',
      bg: 'bg-emerald-500/10 border-emerald-500/20',
      dot: 'bg-emerald-500',
    };
  }
  if (rttMs < 180) {
    return {
      text: 'text-amber-600 dark:text-amber-400',
      bg: 'bg-amber-500/10 border-amber-500/20',
      dot: 'bg-amber-500',
    };
  }
  return {
    text: 'text-rose-600 dark:text-rose-400',
    bg: 'bg-rose-500/10 border-rose-500/20',
    dot: 'bg-rose-500',
  };
}

const COUNTRY_BADGES: Record<string, string> = {
  JP: 'JP',
  SG: 'SG',
  US: 'US',
  DE: 'DE',
  GB: 'GB',
  HK: 'HK',
  KR: 'KR',
  AU: 'AU',
  BR: 'BR',
  NL: 'NL',
  CA: 'CA',
  FR: 'FR',
  TW: 'TW',
  CN: 'CN',
};

export function getCountryCode(country: string): string {
  if (!country) return 'GL';
  const upper = country.trim().toUpperCase();
  if (COUNTRY_BADGES[upper]) return COUNTRY_BADGES[upper];
  if (upper.includes('JAPAN') || country.includes('日本')) return 'JP';
  if (upper.includes('SINGAPORE') || country.includes('新加坡')) return 'SG';
  if (upper.includes('UNITED STATES') || upper.includes('USA') || country.includes('美国')) return 'US';
  if (upper.includes('GERMANY') || country.includes('德国')) return 'DE';
  if (upper.includes('UNITED KINGDOM') || upper.includes('UK') || country.includes('英国')) return 'GB';
  if (upper.includes('HONG KONG') || country.includes('香港')) return 'HK';
  if (upper.includes('KOREA') || country.includes('韩国')) return 'KR';
  if (upper.includes('AUSTRALIA') || country.includes('澳大利亚')) return 'AU';
  if (upper.includes('BRAZIL') || country.includes('巴西')) return 'BR';
  if (upper.includes('CHINA') || country.includes('中国')) return 'CN';
  return upper.slice(0, 2) || 'GL';
}

export async function copyToClipboard(text: string): Promise<boolean> {
  try {
    const w = window as unknown as {
      RelayMeshNative?: { copyText?: (t: string) => void };
      webkit?: { messageHandlers?: { copyText?: { postMessage: (t: string) => void } } };
    };
    if (w.RelayMeshNative?.copyText) {
      w.RelayMeshNative.copyText(text);
      return true;
    }
    if (w.webkit?.messageHandlers?.copyText) {
      w.webkit.messageHandlers.copyText.postMessage(text);
      return true;
    }
  } catch {
    // Fall through to browser clipboard API
  }
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fallback below
  }
  try {
    const textarea = document.createElement('textarea');
    textarea.value = text;
    textarea.style.position = 'fixed';
    textarea.style.opacity = '0';
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(textarea);
    return ok;
  } catch {
    return false;
  }
}

export function displayNodeName(node: { alias?: string; name?: string; id: string }): string {
  return node.alias?.trim() || node.name?.trim() || node.id;
}
