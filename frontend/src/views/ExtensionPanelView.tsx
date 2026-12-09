import React, { useState } from 'react';
import { AlertCircle, Blocks, ExternalLink, RefreshCw } from 'lucide-react';
import type { ExtensionManifest } from '../types/relaymesh';

interface ExtensionPanelViewProps {
  extension: ExtensionManifest;
}

function isEmbeddableHttpUrl(url: string): boolean {
  try {
    const parsed = new URL(url);
    return parsed.protocol === 'http:' || parsed.protocol === 'https:';
  } catch {
    return false;
  }
}

export const ExtensionPanelView: React.FC<ExtensionPanelViewProps> = ({ extension }) => {
  const [iframeKey, setIframeKey] = useState(0);
  const panelUrl = extension.panel?.url || '';
  const validUrl = isEmbeddableHttpUrl(panelUrl);

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {/* Sandboxed Module Container Header */}
      <div className="px-6 py-3.5 border-b border-line bg-sidebar/70 shrink-0 flex items-center justify-between gap-3 flex-wrap">
        <div className="flex items-center gap-2.5 min-w-0">
          <div className="w-8 h-8 rounded-lg bg-violet-500/15 border border-violet-500/30 flex items-center justify-center text-violet-500 dark:text-violet-300 shrink-0">
            <Blocks className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h2 className="text-[14px] font-semibold text-ink truncate">
                {extension.panel?.title || extension.name}
              </h2>
              <span className="px-1.5 py-0.5 rounded bg-violet-500/15 text-violet-600 dark:text-violet-300 border border-violet-500/25 text-[10px] font-mono">
                v{extension.version}
              </span>
              <span className="px-1.5 py-0.5 rounded bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20 text-[10px]">
                Extension Panel Slot
              </span>
            </div>
            <div className="text-[11px] font-mono text-ink-muted truncate">{panelUrl || '--'}</div>
          </div>
        </div>

        {validUrl && (
          <div className="flex items-center gap-2">
            <button
              onClick={() => setIframeKey((k) => k + 1)}
              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-surface hover:bg-elevated border border-line text-[11px] text-ink transition-colors"
            >
              <RefreshCw className="w-3.5 h-3.5" />
              重载模块
            </button>
            <a
              href={panelUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-surface hover:bg-elevated border border-line text-[11px] text-ink transition-colors"
            >
              <ExternalLink className="w-3.5 h-3.5" />
              外部打开
            </a>
          </div>
        )}
      </div>

      {/* Sandboxed Panel Slot */}
      {validUrl ? (
        <div className="flex-1 bg-canvas relative">
          <iframe
            key={iframeKey}
            src={panelUrl}
            title={extension.name}
            sandbox="allow-scripts allow-forms allow-same-origin allow-popups"
            className="w-full h-full border-0"
          />
        </div>
      ) : (
        <div className="flex-1 flex flex-col items-center justify-center p-10 text-center text-ink-muted">
          <div className="w-12 h-12 rounded-2xl bg-surface border border-line flex items-center justify-center mb-3">
            <AlertCircle className="w-5 h-5 text-amber-400" />
          </div>
          <p className="text-[14px] font-medium text-ink">无效的扩展面板 URL</p>
          <p className="text-[12px] mt-1 max-w-md">
            嵌入面板仅支持有效的 <code className="font-mono">http://</code> 或{' '}
            <code className="font-mono">https://</code> 地址，当前配置为：
            <span className="font-mono text-ink-secondary"> {panelUrl || '(空)'}</span>
          </p>
        </div>
      )}
    </div>
  );
};
