import React, { useState } from 'react';
import {
  CheckCircle2,
  Compass,
  Copy,
  ExternalLink,
  FileJson,
  FolderOpen,
  Globe,
  Monitor,
  Plug,
  Plus,
  RefreshCw,
  Shield,
  ShieldAlert,
  Terminal,
  Trash2,
  UploadCloud,
  X,
} from 'lucide-react';
import { api } from '../api/bridge';
import { useRelay } from '../store/RelayContext';
import type { CatalogAppService } from '../types/relaymesh';
import { copyToClipboard } from '../utils/format';

const SAMPLE_PLUGIN_JSON = `{
  "id": "plugin-remote-ollama",
  "name": "远端本地大模型 API (Ollama)",
  "description": "通过加密反向隧道安全访问远端工作站的本地 Ollama HTTP 接口 (127.0.0.1:11434)",
  "category": "web",
  "icon": "plug",
  "version": "1.0.0",
  "enabled": true,
  "defaultAllowed": false,
  "riskLevel": "medium",
  "accessMode": "loopback_tunnel",
  "targetHost": "127.0.0.1",
  "targetPort": 11434,
  "allowedPorts": [11434],
  "protocolHint": "http"
}`;

function renderCatalogIcon(icon: string) {
  switch ((icon || '').toLowerCase()) {
    case 'globe':
      return <Globe className="w-4 h-4" />;
    case 'compass':
      return <Compass className="w-4 h-4" />;
    case 'monitor':
      return <Monitor className="w-4 h-4" />;
    case 'terminal':
      return <Terminal className="w-4 h-4" />;
    default:
      return <Plug className="w-4 h-4" />;
  }
}

export const ServerCatalogPanel: React.FC = () => {
  const {
    catalogState,
    appTunnels,
    stats,
    refreshCatalog,
    closeAppTunnel,
    launchAppTunnelClient,
    toast,
  } = useRelay();

  const [busy, setBusy] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [jsonInput, setJsonInput] = useState('');

  // Plugin creation form state
  const [pId, setPId] = useState('');
  const [pName, setPName] = useState('');
  const [pDesc, setPDesc] = useState('');
  const [pAccessMode, setPAccessMode] = useState('loopback_tunnel');
  const [pTargetHost, setPTargetHost] = useState('127.0.0.1');
  const [pTargetPort, setPTargetPort] = useState('8080');
  const [pProtocol, setPProtocol] = useState('http');
  const [pRisk, setPRisk] = useState('medium');

  const handleSync = async () => {
    setBusy('sync');
    try {
      await api.syncCatalogToRelay();
      await refreshCatalog();
      toast('success', '应用服务列表已同步至中继服务端', '所有在线远端节点将实时收到更新');
    } catch (err) {
      toast('error', '同步至中继服务端失败', err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const handleReload = async () => {
    setBusy('reload');
    try {
      await api.reloadCatalogPlugins();
      await refreshCatalog();
      toast('success', '已重新扫描插件目录并刷新列表');
    } catch (err) {
      toast('error', '重载插件目录失败', err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const handleToggleEnabled = async (app: CatalogAppService) => {
    setBusy(`toggle:${app.id}`);
    try {
      await api.setCatalogAppEnabled(app.id, !app.enabled);
      await refreshCatalog();
      toast('info', !app.enabled ? `已启用「${app.name}」` : `已禁用「${app.name}」`);
    } catch (err) {
      toast('error', '更新应用状态失败', err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const handleDelete = async (app: CatalogAppService) => {
    setBusy(`del:${app.id}`);
    try {
      await api.deleteCatalogApp(app.id);
      await refreshCatalog();
      toast('info', `已移除扩展插件「${app.name}」`);
    } catch (err) {
      toast('error', '删除插件失败', err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const handleCreatePlugin = async (e: React.FormEvent) => {
    e.preventDefault();
    const port = Number(pTargetPort) || 0;
    setBusy('create');
    try {
      await api.upsertCatalogApp({
        id: pId.trim().toLowerCase(),
        name: pName.trim(),
        description: pDesc.trim(),
        category: 'custom',
        icon: 'plug',
        version: '1.0.0',
        source: 'plugin',
        enabled: true,
        defaultAllowed: false,
        riskLevel: pRisk,
        accessMode: pAccessMode,
        targetHost: pTargetHost.trim() || '127.0.0.1',
        targetPort: port,
        allowedPorts: port > 0 ? [port] : [],
        protocolHint: pProtocol,
        updatedAt: Date.now(),
      });
      await refreshCatalog();
      setCreateOpen(false);
      setPId('');
      setPName('');
      setPDesc('');
      toast('success', '已注册应用服务插件并推送至中继服务端');
    } catch (err) {
      toast('error', '创建插件失败', err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const handleImportJSON = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy('import');
    try {
      await api.importCatalogPluginJSON(jsonInput);
      await refreshCatalog();
      setImportOpen(false);
      setJsonInput('');
      toast('success', '已成功导入 JSON 应用插件并同步至服务端');
    } catch (err) {
      toast('error', '导入插件 JSON 失败', err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="space-y-4">
      {/* Sync Header Card */}
      <div className="rounded-2xl bg-surface border border-line p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-1 min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-[14px] font-semibold text-ink">
              服务端应用服务列表与插件扩展（同步至所有接入节点）
            </h2>
            <span
              className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium border ${
                catalogState.relaySynced
                  ? 'bg-emerald-500/12 text-emerald-700 dark:text-emerald-300 border-emerald-500/25'
                  : 'bg-amber-500/12 text-amber-700 dark:text-amber-300 border-amber-500/25'
              }`}
            >
              <CheckCircle2 className="w-3 h-3" />
              {catalogState.relaySynced
                ? `已注册同步至中继 · v${catalogState.version}`
                : stats.relayConnected
                  ? '待同步至中继'
                  : '连接中继后自动注册同步'}
            </span>
          </div>
          <p className="text-[12px] text-ink-secondary">
            总控端维护官方内置应用（含独立的远程桌面控制、远程命令行控制）与自定义扩展插件，自动注册到中继服务端，远端 RelayMesh Node 客户端可独立选择是否授权连接。
          </p>
          {catalogState.pluginsDir && (
            <div className="flex items-center gap-2 text-[11px] font-mono text-ink-muted pt-0.5">
              <FolderOpen className="w-3.5 h-3.5 shrink-0" />
              <span className="truncate">插件目录：{catalogState.pluginsDir}</span>
              <button
                type="button"
                onClick={async () => {
                  if (await copyToClipboard(catalogState.pluginsDir)) {
                    toast('success', '已复制插件目录路径');
                  }
                }}
                className="text-sky-500 hover:text-sky-400 shrink-0"
              >
                <Copy className="w-3 h-3" />
              </button>
            </div>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <button
            type="button"
            disabled={busy !== null}
            onClick={() => setCreateOpen(true)}
            className="h-8 px-3 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 text-[12px] font-semibold inline-flex items-center gap-1.5 whitespace-nowrap"
          >
            <Plus className="w-3.5 h-3.5" />
            新增插件应用
          </button>
          <button
            type="button"
            disabled={busy !== null}
            onClick={() => setImportOpen(true)}
            className="h-8 px-3 rounded-lg bg-elevated hover:bg-subtle border border-line text-[12px] font-medium text-ink inline-flex items-center gap-1.5 whitespace-nowrap"
          >
            <FileJson className="w-3.5 h-3.5 text-indigo-400" />
            导入 JSON 插件
          </button>
          <button
            type="button"
            disabled={busy !== null}
            onClick={() => void handleReload()}
            className="h-8 px-3 rounded-lg bg-elevated hover:bg-subtle border border-line text-[12px] font-medium text-ink-secondary hover:text-ink inline-flex items-center gap-1.5 whitespace-nowrap"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${busy === 'reload' ? 'animate-spin' : ''}`} />
            重载目录
          </button>
          <button
            type="button"
            disabled={busy !== null || !stats.relayConnected}
            onClick={() => void handleSync()}
            className="h-8 px-3 rounded-lg bg-emerald-500/15 hover:bg-emerald-500/25 border border-emerald-500/30 text-emerald-700 dark:text-emerald-300 text-[12px] font-medium inline-flex items-center gap-1.5 whitespace-nowrap disabled:opacity-45"
          >
            <UploadCloud className="w-3.5 h-3.5" />
            同步至服务端
          </button>
        </div>
      </div>

      {/* Catalog Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
        {catalogState.apps.map((app) => (
          <div
            key={app.id}
            className={`rounded-2xl bg-surface border p-4 flex flex-col justify-between gap-3 ${
              app.enabled ? 'border-line' : 'border-line opacity-60'
            }`}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-start gap-3 min-w-0">
                <div className="w-9 h-9 rounded-xl bg-elevated border border-line flex items-center justify-center text-sky-500 dark:text-sky-400 shrink-0">
                  {renderCatalogIcon(app.icon)}
                </div>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-[13.5px] font-semibold text-ink">{app.name}</span>
                    <span
                      className={`px-1.5 py-0.5 rounded text-[10px] font-medium border ${
                        app.source === 'builtin'
                          ? 'bg-sky-500/12 text-sky-600 dark:text-sky-300 border-sky-500/25'
                          : 'bg-indigo-500/12 text-indigo-600 dark:text-indigo-300 border-indigo-500/25'
                      }`}
                    >
                      {app.source === 'builtin' ? '官方内置' : '扩展插件'}
                    </span>
                    <span
                      className={`inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded text-[10px] font-medium border ${
                        app.riskLevel === 'high'
                          ? 'bg-rose-500/12 text-rose-600 dark:text-rose-300 border-rose-500/25'
                          : app.riskLevel === 'medium'
                            ? 'bg-amber-500/12 text-amber-600 dark:text-amber-300 border-amber-500/25'
                            : 'bg-emerald-500/12 text-emerald-600 dark:text-emerald-300 border-emerald-500/25'
                      }`}
                    >
                      {app.riskLevel === 'high' ? (
                        <ShieldAlert className="w-2.5 h-2.5" />
                      ) : (
                        <Shield className="w-2.5 h-2.5" />
                      )}
                      {app.riskLevel === 'high' ? '需远端显式授权' : app.riskLevel === 'medium' ? '中风险' : '低风险'}
                    </span>
                  </div>
                  <div className="font-mono text-[10.5px] text-ink-muted mt-0.5">
                    ID: {app.id}
                    {app.targetPort ? ` · 端口 ${app.allowedPorts?.join('/') || app.targetPort}` : ''}
                    {app.protocolHint ? ` · ${app.protocolHint}` : ''}
                  </div>
                  <p className="text-[12px] text-ink-secondary mt-1.5 leading-relaxed">
                    {app.description}
                  </p>
                </div>
              </div>
            </div>

            <div className="flex items-center justify-between pt-2 border-t border-line">
              <span className="text-[11px] text-ink-muted">
                远端默认策略：{app.defaultAllowed ? '允许（节点可随时关闭）' : '默认拒绝（需节点主动开启）'}
              </span>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={busy !== null}
                  onClick={() => void handleToggleEnabled(app)}
                  className={`h-7 px-2.5 rounded-lg text-[11.5px] font-medium border transition-colors ${
                    app.enabled
                      ? 'bg-emerald-500/12 text-emerald-700 dark:text-emerald-300 border-emerald-500/25 hover:bg-emerald-500/20'
                      : 'bg-elevated text-ink-muted border-line hover:text-ink'
                  }`}
                >
                  {app.enabled ? '已注册启用' : '已全局停用'}
                </button>
                {app.source !== 'builtin' && (
                  <button
                    type="button"
                    disabled={busy !== null}
                    onClick={() => void handleDelete(app)}
                    className="h-7 px-2 rounded-lg text-rose-500 hover:bg-rose-500/12 border border-rose-500/25"
                    title="删除插件"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                )}
              </div>
            </div>
          </div>
        ))}
      </div>

      {/* Active App Tunnels */}
      {appTunnels.length > 0 && (
        <div className="rounded-2xl bg-surface border border-line p-4 space-y-2.5">
          <h3 className="text-[13px] font-semibold text-ink">当前活跃的应用转发隧道 ({appTunnels.length})</h3>
          <div className="space-y-2">
            {appTunnels.map((t) => (
              <div
                key={t.id}
                className="rounded-xl bg-elevated/60 border border-line px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-3 text-[12px]"
              >
                <div className="flex flex-wrap items-center gap-2 min-w-0">
                  <span className="font-semibold text-ink">{t.appName}</span>
                  <span className="text-ink-muted">→</span>
                  <span className="text-ink-secondary">{t.nodeName}</span>
                  <span className="font-mono px-2 py-0.5 rounded bg-surface border border-line text-sky-600 dark:text-sky-400">
                    {t.localAddr}
                  </span>
                  <span className="font-mono text-[11px] text-ink-muted">
                    活跃连接 {t.activeConns} · 累计 {t.totalConns}
                  </span>
                </div>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={async () => {
                      if (await copyToClipboard(t.localAddr)) toast('success', '已复制隧道本地地址', t.localAddr);
                    }}
                    className="h-7 px-2.5 rounded-lg bg-surface hover:bg-subtle border border-line text-[11.5px] text-ink inline-flex items-center gap-1"
                  >
                    <Copy className="w-3 h-3" />
                    复制地址
                  </button>
                  <button
                    type="button"
                    onClick={() => void launchAppTunnelClient(t.id)}
                    className="h-7 px-2.5 rounded-lg bg-sky-500/15 hover:bg-sky-500/25 border border-sky-500/30 text-[11.5px] text-sky-600 dark:text-sky-300 inline-flex items-center gap-1"
                  >
                    <ExternalLink className="w-3 h-3" />
                    启动客户端
                  </button>
                  <button
                    type="button"
                    onClick={() => void closeAppTunnel(t.id)}
                    className="h-7 px-2.5 rounded-lg bg-rose-500/12 hover:bg-rose-500/20 border border-rose-500/25 text-[11.5px] text-rose-600 dark:text-rose-300"
                  >
                    关闭
                  </button>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Create Plugin Modal */}
      {createOpen && (
        <div className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm flex items-center justify-center p-4">
          <form
            onSubmit={handleCreatePlugin}
            className="w-full max-w-[540px] rounded-2xl bg-surface border border-line-strong shadow-2xl p-5 space-y-3.5"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-[14.5px] font-semibold text-ink">新增服务端应用插件</h3>
              <button type="button" onClick={() => setCreateOpen(false)} className="text-ink-muted hover:text-ink">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[11.5px] text-ink-secondary">插件 ID *</label>
                <input
                  required
                  value={pId}
                  onChange={(e) => setPId(e.target.value)}
                  placeholder="plugin-web-admin"
                  className="mt-1 w-full h-9 px-3 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink"
                />
              </div>
              <div>
                <label className="text-[11.5px] text-ink-secondary">应用名称 *</label>
                <input
                  required
                  value={pName}
                  onChange={(e) => setPName(e.target.value)}
                  placeholder="远端 Web 管理后台"
                  className="mt-1 w-full h-9 px-3 rounded-lg bg-canvas border border-line text-[12px] text-ink"
                />
              </div>
            </div>
            <div>
              <label className="text-[11.5px] text-ink-secondary">功能说明（将展示给远端节点授权确认）</label>
              <input
                value={pDesc}
                onChange={(e) => setPDesc(e.target.value)}
                placeholder="通过加密隧道访问远端本机的 Web 控制台或 API 端口"
                className="mt-1 w-full h-9 px-3 rounded-lg bg-canvas border border-line text-[12px] text-ink"
              />
            </div>
            <div className="grid grid-cols-3 gap-3">
              <div>
                <label className="text-[11.5px] text-ink-secondary">访问模式</label>
                <select
                  value={pAccessMode}
                  onChange={(e) => setPAccessMode(e.target.value)}
                  className="mt-1 w-full h-9 px-2.5 rounded-lg bg-canvas border border-line text-[12px] text-ink"
                >
                  <option value="loopback_tunnel">仅限远端回环 (127.0.0.1)</option>
                  <option value="lan_tunnel">指定远端内网主机</option>
                  <option value="egress_proxy">出口代理</option>
                </select>
              </div>
              <div>
                <label className="text-[11.5px] text-ink-secondary">目标端口</label>
                <input
                  type="number"
                  value={pTargetPort}
                  onChange={(e) => setPTargetPort(e.target.value)}
                  className="mt-1 w-full h-9 px-3 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink"
                />
              </div>
              <div>
                <label className="text-[11.5px] text-ink-secondary">协议提示</label>
                <select
                  value={pProtocol}
                  onChange={(e) => setPProtocol(e.target.value)}
                  className="mt-1 w-full h-9 px-2.5 rounded-lg bg-canvas border border-line text-[12px] text-ink"
                >
                  <option value="http">HTTP Web</option>
                  <option value="tcp">通用 TCP</option>
                  <option value="rdp">RDP 桌面</option>
                  <option value="vnc">VNC 桌面</option>
                  <option value="ssh">SSH 终端</option>
                </select>
              </div>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[11.5px] text-ink-secondary">目标主机（LAN 模式生效）</label>
                <input
                  value={pTargetHost}
                  onChange={(e) => setPTargetHost(e.target.value)}
                  className="mt-1 w-full h-9 px-3 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink"
                />
              </div>
              <div>
                <label className="text-[11.5px] text-ink-secondary">风险等级</label>
                <select
                  value={pRisk}
                  onChange={(e) => setPRisk(e.target.value)}
                  className="mt-1 w-full h-9 px-2.5 rounded-lg bg-canvas border border-line text-[12px] text-ink"
                >
                  <option value="low">低风险</option>
                  <option value="medium">中风险</option>
                  <option value="high">高风险（远端默认拒绝）</option>
                </select>
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setCreateOpen(false)}
                className="h-9 px-4 rounded-xl bg-elevated text-ink-secondary text-[12.5px]"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={busy === 'create'}
                className="h-9 px-4 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12.5px]"
              >
                保存并同步至服务端
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Import JSON Plugin Modal */}
      {importOpen && (
        <div className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm flex items-center justify-center p-4">
          <form
            onSubmit={handleImportJSON}
            className="w-full max-w-[580px] rounded-2xl bg-surface border border-line-strong shadow-2xl p-5 space-y-3"
          >
            <div className="flex items-center justify-between">
              <h3 className="text-[14.5px] font-semibold text-ink">导入应用插件清单 (JSON)</h3>
              <button type="button" onClick={() => setImportOpen(false)} className="text-ink-muted hover:text-ink">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="flex items-center justify-between text-[11.5px] text-ink-secondary">
              <span>支持单个插件对象或 &#123;&quot;apps&quot;: [...]&#125; 插件包</span>
              <button
                type="button"
                onClick={() => setJsonInput(SAMPLE_PLUGIN_JSON)}
                className="text-sky-500 hover:text-sky-400 font-medium"
              >
                填入示例模板 (Ollama)
              </button>
            </div>
            <textarea
              required
              rows={11}
              value={jsonInput}
              onChange={(e) => setJsonInput(e.target.value)}
              placeholder={SAMPLE_PLUGIN_JSON}
              className="w-full p-3 rounded-xl bg-canvas border border-line font-mono text-[11.5px] text-ink"
            />
            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setImportOpen(false)}
                className="h-9 px-4 rounded-xl bg-elevated text-ink-secondary text-[12.5px]"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={busy === 'import'}
                className="h-9 px-4 rounded-xl bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12.5px]"
              >
                导入并同步至服务端
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
};
