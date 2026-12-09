import React, { useMemo, useState } from 'react';
import {
  Activity,
  Blocks,
  Code2,
  Copy,
  Eye,
  EyeOff,
  ExternalLink,
  KeyRound,
  Plus,
  Puzzle,
  Radio,
  RefreshCw,
  Trash2,
  Webhook,
  X,
} from 'lucide-react';
import { api } from '../api/bridge';
import { useRelay } from '../store/RelayContext';
import type { ExtensionManifest } from '../types/relaymesh';
import { copyToClipboard, formatTimestamp } from '../utils/format';

type SdkLang = 'typescript' | 'python' | 'curl';

const SAMPLE_MANIFEST_JSON = JSON.stringify(
  {
    id: 'ext-custom-workflow',
    name: '自定义业务工作台模块',
    version: '1.0.0',
    author: 'Engineering Team',
    description: '接入 RelayMesh 通道池并挂载侧边栏工作台与每节点快捷动作',
    enabled: true,
    panel: {
      title: '业务工作台',
      url: 'http://127.0.0.1:3000/panel',
    },
    webhookUrl: 'http://127.0.0.1:3000/hooks/relaymesh',
    events: ['node.online', 'node.offline', 'app.launched'],
    permissions: ['nodes:read', 'channels:manage', 'apps:launch'],
    nodeActions: [
      {
        id: 'sync-node-state',
        label: '同步通道状态',
        kind: 'webhook',
        endpoint: 'http://127.0.0.1:3000/api/sync',
        method: 'POST',
      },
    ],
  },
  null,
  2,
);

export const ExtensionsHubView: React.FC = () => {
  const {
    extensions,
    apiInfo,
    events,
    setActiveView,
    refreshExtensions,
    refreshAPIInfo,
    toast,
  } = useRelay();

  const [showKey, setShowKey] = useState(false);
  const [rotatingKey, setRotatingKey] = useState(false);
  const [sdkLang, setSdkLang] = useState<SdkLang>('typescript');
  const [eventFilter, setEventFilter] = useState('ALL');
  const [expandedEventId, setExpandedEventId] = useState<string | null>(null);

  // Register Module Modal
  const [modalOpen, setModalOpen] = useState(false);
  const [modalTab, setModalTab] = useState<'form' | 'json'>('form');
  const [name, setName] = useState('');
  const [extId, setExtId] = useState('');
  const [version, setVersion] = useState('1.0.0');
  const [author, setAuthor] = useState('');
  const [description, setDescription] = useState('');
  const [panelTitle, setPanelTitle] = useState('');
  const [panelUrl, setPanelUrl] = useState('');
  const [webhookUrl, setWebhookUrl] = useState('');
  const [actionLabel, setActionLabel] = useState('');
  const [actionEndpoint, setActionEndpoint] = useState('');
  const [rawJson, setRawJson] = useState(SAMPLE_MANIFEST_JSON);

  const baseUrl = apiInfo?.baseUrl || 'http://127.0.0.1:19800/api/v1';
  const apiBase = baseUrl.endsWith('/api/v1') ? baseUrl : `${baseUrl.replace(/\/$/, '')}/api/v1`;
  const wsUrl = apiInfo?.wsUrl || 'ws://127.0.0.1:19800/api/v1/events/ws';
  const realKey = apiInfo?.apiKey || '';
  const snippetKey = realKey || '<RELAYMESH_API_KEY>';

  const eventTypes = useMemo(() => {
    const set = new Set<string>();
    events.forEach((e) => set.add(e.type));
    return Array.from(set);
  }, [events]);

  const filteredEvents = useMemo(() => {
    if (eventFilter === 'ALL') return events;
    return events.filter((e) => e.type === eventFilter);
  }, [events, eventFilter]);

  const sdkSnippet = useMemo(() => {
    if (sdkLang === 'typescript') {
      return `import { RelayMeshClient } from './sdk/typescript/relaymesh-sdk';

const client = new RelayMeshClient({
  baseUrl: '${baseUrl}',
  apiKey: '${snippetKey}',
});

// 1. 查询在线远端通道并绑定专属本地端口
const nodes = await client.listNodes();
const target = nodes.find((n) => n.status === 'online');
const port = await client.allocatePort(target.id);
console.log('专属代理入口:', port.socksProxyUrl);

// 2. 启动绑定该通道的隔离浏览器或业务脚本
const inst = await client.launchInstance({
  appId: 'builtin-browser',
  nodeId: target.id,
  startUrl: 'https://ip.sb',
});

// 3. 实时订阅 WebSocket 集群事件流
client.subscribeEvents((evt) => {
  console.log('[Event]', evt.type, evt.nodeId, evt.data);
});`;
    }
    if (sdkLang === 'python') {
      return `from sdk.python.relaymesh_sdk import RelayMeshClient

client = RelayMeshClient(
    base_url="${baseUrl}",
    api_key="${snippetKey}",
)

# 1. 获取在线节点并分配独立 SOCKS5h 端口
nodes = client.list_nodes()
node = next(n for n in nodes if n["status"] == "online")
port_info = client.allocate_port(node["id"])
print("专属 SOCKS5h:", port_info["socksProxyUrl"])

# 2. 通过该远端通道发起实时出口连通性测试
test = client.test_channel(node["id"], "https://api.ip.sb/ip")
print("出口实测:", test)

# 3. 启动任意已注册应用绑定此通道
client.launch_instance(app_id="builtin-browser", node_id=node["id"])`;
    }
    return `# 查询全部远端通道状态
curl -H "Authorization: Bearer ${snippetKey}" \\
  "${apiBase}/nodes"

# 为指定通道分配独立本地代理端口
curl -X POST -H "Authorization: Bearer ${snippetKey}" \\
  -H "Content-Type: application/json" \\
  -d '{}' \\
  "${apiBase}/nodes/<NODE_ID>/port"

# 启动绑定指定远端通道的隔离应用实例
curl -X POST -H "Authorization: Bearer ${snippetKey}" \\
  -H "Content-Type: application/json" \\
  -d '{"appId":"builtin-browser","nodeId":"<NODE_ID>"}' \\
  "${apiBase}/instances/launch"`;
  }, [sdkLang, baseUrl, apiBase, snippetKey]);

  const handleCopy = async (text: string, label: string) => {
    if (!text) return;
    const ok = await copyToClipboard(text);
    if (ok) toast('success', `已复制 ${label}`);
  };

  const handleRotateKey = async () => {
    setRotatingKey(true);
    try {
      await api.rotateExtensionAPIKey();
      await refreshAPIInfo();
      toast('success', '已轮换本地扩展 API Key', '请同步更新外部服务调用凭据');
    } catch (err) {
      toast('error', '轮换密钥失败', err instanceof Error ? err.message : String(err));
    } finally {
      setRotatingKey(false);
    }
  };

  const handleToggleExt = async (ext: ExtensionManifest) => {
    try {
      await api.toggleExtension(ext.id, !ext.enabled);
      await refreshExtensions();
      toast('info', `${!ext.enabled ? '已启用' : '已停用'}模块「${ext.name}」`);
    } catch (err) {
      toast('error', '切换模块状态失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleDeleteExt = async (ext: ExtensionManifest) => {
    try {
      await api.deleteExtension(ext.id);
      await refreshExtensions();
      toast('info', `已卸载扩展模块「${ext.name}」`);
    } catch (err) {
      toast('error', '卸载模块失败', err instanceof Error ? err.message : String(err));
    }
  };

  const handleRegisterSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      let manifest: ExtensionManifest;
      if (modalTab === 'json') {
        manifest = JSON.parse(rawJson) as ExtensionManifest;
      } else {
        if (!name.trim()) {
          toast('warning', '请填写模块名称');
          return;
        }
        manifest = {
          id: extId.trim() || `ext-${Date.now()}`,
          name: name.trim(),
          version: version.trim() || '1.0.0',
          author: author.trim() || 'Custom Developer',
          description: description.trim() || '通过 RelayMesh 扩展平台接入的功能模块',
          enabled: true,
          webhookUrl: webhookUrl.trim() || undefined,
          panel: panelUrl.trim()
            ? { title: panelTitle.trim() || name.trim(), url: panelUrl.trim() }
            : undefined,
          permissions: ['nodes:read', 'channels:manage', 'events:subscribe'],
          events: ['node.online', 'node.offline', 'app.launched'],
          nodeActions: actionLabel.trim()
            ? [
                {
                  id: `act-${Date.now()}`,
                  label: actionLabel.trim(),
                  kind: 'webhook',
                  endpoint: actionEndpoint.trim() || webhookUrl.trim(),
                  method: 'POST',
                },
              ]
            : [],
        };
      }
      const saved = await api.registerExtension(manifest);
      await refreshExtensions();
      setModalOpen(false);
      toast(
        'success',
        `已注册并挂载模块「${saved.name}」`,
        saved.panel?.url ? '已自动添加至左侧导航栏「已接入功能模块」' : undefined,
      );
    } catch (err) {
      toast(
        'error',
        '注册模块失败 (请检查 Manifest 格式)',
        err instanceof Error ? err.message : String(err),
      );
    }
  };

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {/* Header */}
      <div className="px-6 py-4 border-b border-line bg-sidebar/50 shrink-0 flex items-center justify-between gap-4 flex-wrap">
        <div>
          <h2 className="text-[16px] font-semibold text-ink flex items-center gap-2">
            <Puzzle className="w-4 h-4 text-violet-400" />
            功能扩展与二次开发接入平台 (Extensions &amp; SDK Hub)
          </h2>
          <p className="text-[12px] text-ink-muted mt-0.5">
            预留稳定本地 REST API v1、WebSocket 事件总线、侧边栏动态 UI 插槽与每通道自定义动作，随时接入新业务功能。
          </p>
        </div>

        <button
          onClick={() => setModalOpen(true)}
          className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-violet-500 hover:bg-violet-400 text-white font-medium text-[12px] transition-colors"
        >
          <Plus className="w-3.5 h-3.5" />
          注册新功能模块
        </button>
      </div>

      {/* Scrollable Hub Body */}
      <div className="flex-1 overflow-y-auto p-6 space-y-5">
        {/* 1. Local Control API v1 & Key Manager */}
        <section className="rounded-xl bg-surface border border-line p-4 shadow-panel space-y-3">
          <div className="flex items-center justify-between flex-wrap gap-2">
            <div className="flex items-center gap-2">
              <KeyRound className="w-4 h-4 text-sky-400" />
              <h3 className="text-[13px] font-semibold text-ink">
                本地扩展控制面 API ({apiInfo?.apiVersion || 'v1'})
              </h3>
              <span
                className={`px-2 py-0.5 rounded-full text-[10px] font-medium border ${
                  apiInfo?.enabled
                    ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25'
                    : 'bg-rose-500/15 text-rose-600 dark:text-rose-400 border-rose-500/25'
                }`}
              >
                {apiInfo?.enabled ? '127.0.0.1 监听运行中' : '未启用'}
              </span>
            </div>

            <button
              onClick={handleRotateKey}
              disabled={rotatingKey || !apiInfo?.enabled}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-elevated hover:bg-subtle border border-line text-[11px] text-ink-secondary hover:text-ink disabled:opacity-40 transition-colors"
            >
              <RefreshCw className={`w-3 h-3 ${rotatingKey ? 'animate-spin' : ''}`} />
              轮换 API Key
            </button>
          </div>

          <div className="grid grid-cols-1 lg:grid-cols-3 gap-3">
            {/* REST Endpoint */}
            <div className="p-3 rounded-lg bg-canvas/70 border border-line">
              <div className="text-[10px] text-ink-muted uppercase tracking-wider">HTTP REST Base URL</div>
              <div className="mt-1 flex items-center justify-between gap-2">
                <code className="text-[12px] font-mono text-sky-600 dark:text-sky-400 truncate">
                  {apiBase}
                </code>
                <button
                  onClick={() => handleCopy(apiBase, 'REST Base URL')}
                  className="p-1 text-ink-muted hover:text-ink shrink-0"
                >
                  <Copy className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            {/* WebSocket Event Bus */}
            <div className="p-3 rounded-lg bg-canvas/70 border border-line">
              <div className="text-[10px] text-ink-muted uppercase tracking-wider">WebSocket 事件总线</div>
              <div className="mt-1 flex items-center justify-between gap-2">
                <code className="text-[12px] font-mono text-emerald-600 dark:text-emerald-400 truncate">
                  {wsUrl}
                </code>
                <button
                  onClick={() => handleCopy(wsUrl, 'WebSocket URL')}
                  className="p-1 text-ink-muted hover:text-ink shrink-0"
                >
                  <Copy className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>

            {/* API Key */}
            <div className="p-3 rounded-lg bg-canvas/70 border border-line">
              <div className="text-[10px] text-ink-muted uppercase tracking-wider">
                Bearer API Key 鉴权密钥
              </div>
              <div className="mt-1 flex items-center justify-between gap-1.5">
                <code className="text-[12px] font-mono text-amber-600 dark:text-amber-400 truncate">
                  {realKey
                    ? showKey
                      ? realKey
                      : `${realKey.slice(0, 10)}••••••••••••••••`
                    : '未连接本地 API 服务'}
                </code>
                {realKey && (
                  <div className="flex items-center gap-0.5 shrink-0">
                    <button
                      onClick={() => setShowKey((s) => !s)}
                      className="p-1 text-ink-muted hover:text-ink"
                      title={showKey ? '隐藏密钥' : '明文显示'}
                    >
                      {showKey ? <EyeOff className="w-3.5 h-3.5" /> : <Eye className="w-3.5 h-3.5" />}
                    </button>
                    <button
                      onClick={() => handleCopy(realKey, 'API Key')}
                      className="p-1 text-ink-muted hover:text-ink"
                      title="复制密钥"
                    >
                      <Copy className="w-3.5 h-3.5" />
                    </button>
                  </div>
                )}
              </div>
            </div>
          </div>
        </section>

        {/* 2. Installed Feature Modules */}
        <section className="space-y-3">
          <div className="flex items-center justify-between gap-2 flex-wrap">
            <h3 className="text-[13px] font-semibold text-ink flex items-center gap-2">
              <Blocks className="w-4 h-4 text-violet-400" />
              已安装功能模块 ({extensions.length})
            </h3>
            <span className="text-[11px] text-ink-muted">
              带有 UI Panel 的启用模块将自动挂载至左侧边栏「已接入功能模块」
            </span>
          </div>

          {extensions.length === 0 ? (
            <div className="rounded-xl border border-dashed border-line bg-surface/50 p-8 text-center flex flex-col items-center justify-center">
              <div className="w-11 h-11 rounded-2xl bg-surface border border-line flex items-center justify-center mb-3">
                <Puzzle className="w-5 h-5 text-violet-400" />
              </div>
              <p className="text-[13.5px] font-medium text-ink">尚未注册任何外部功能模块</p>
              <p className="text-[12px] text-ink-muted mt-1 max-w-md">
                支持导入标准 JSON Manifest 挂载自定义侧边栏 Web 面板、Webhook 事件订阅与每通道快捷动作。
              </p>
              <button
                onClick={() => setModalOpen(true)}
                className="mt-4 inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-violet-500/15 hover:bg-violet-500/25 text-violet-600 dark:text-violet-300 border border-violet-500/30 text-[12px] font-medium transition-colors"
              >
                <Plus className="w-3.5 h-3.5" />
                注册首个扩展模块
              </button>
            </div>
          ) : (
            <div className="grid grid-cols-1 lg:grid-cols-2 xl:grid-cols-3 gap-4">
              {extensions.map((ext) => (
                <div
                  key={ext.id}
                  className={`rounded-xl bg-surface border p-4 flex flex-col justify-between gap-3 transition-colors ${
                    ext.enabled ? 'border-line hover:border-line-strong' : 'border-line opacity-70'
                  }`}
                >
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <h4 className="text-[13px] font-semibold text-ink truncate">{ext.name}</h4>
                          <span className="text-[10px] font-mono text-ink-muted">v{ext.version}</span>
                        </div>
                        <div className="text-[11px] text-ink-muted mt-0.5">
                          {ext.author || 'RelayMesh'} · <span className="font-mono">{ext.id}</span>
                        </div>
                      </div>

                      {/* Enable Toggle */}
                      <button
                        onClick={() => void handleToggleExt(ext)}
                        className={`w-10 h-5 rounded-full p-0.5 transition-colors shrink-0 ${
                          ext.enabled ? 'bg-emerald-500' : 'bg-subtle'
                        }`}
                        title={ext.enabled ? '点击停用模块' : '点击启用模块'}
                      >
                        <div
                          className={`w-4 h-4 rounded-full bg-white transition-transform ${
                            ext.enabled ? 'translate-x-5' : 'translate-x-0'
                          }`}
                        />
                      </button>
                    </div>

                    <p className="mt-2 text-[12px] text-ink-secondary leading-relaxed">
                      {ext.description}
                    </p>

                    {/* Capabilities Chips */}
                    <div className="mt-3 flex items-center gap-1.5 flex-wrap">
                      {ext.panel?.url && (
                        <span className="px-2 py-0.5 rounded-md bg-violet-500/15 text-violet-600 dark:text-violet-300 border border-violet-500/25 text-[10px]">
                          侧边栏工作台插槽
                        </span>
                      )}
                      {(ext.nodeActions?.length ?? 0) > 0 && (
                        <span className="px-2 py-0.5 rounded-md bg-sky-500/15 text-sky-600 dark:text-sky-400 border border-sky-500/25 text-[10px]">
                          {ext.nodeActions!.length} 个通道快捷动作
                        </span>
                      )}
                      {ext.webhookUrl && (
                        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-amber-500/15 text-amber-600 dark:text-amber-400 border border-amber-500/25 text-[10px]">
                          <Webhook className="w-2.5 h-2.5" />
                          Webhook
                        </span>
                      )}
                    </div>
                  </div>

                  <div className="flex items-center justify-between gap-2 pt-2 border-t border-line">
                    {ext.panel?.url && ext.enabled ? (
                      <button
                        onClick={() => setActiveView(`ext:${ext.id}`)}
                        className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-violet-500/15 hover:bg-violet-500/25 text-violet-600 dark:text-violet-300 border border-violet-500/30 text-[11px] font-medium"
                      >
                        <ExternalLink className="w-3 h-3" />
                        打开嵌入模块视图
                      </button>
                    ) : (
                      <span className="text-[11px] text-ink-muted">
                        {ext.enabled ? '已就绪' : '已停用'}
                      </span>
                    )}

                    {!ext.builtin && (
                      <button
                        onClick={() => void handleDeleteExt(ext)}
                        className="p-1.5 rounded-lg text-rose-500 dark:text-rose-400 hover:bg-rose-500/10"
                        title="卸载模块"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        {/* 3. Two-Column Bottom: Live WebSocket Event Bus + SDK Quickstart */}
        <div className="grid grid-cols-1 xl:grid-cols-2 gap-5">
          {/* Live Event Bus Inspector */}
          <section className="rounded-xl bg-surface border border-line p-4 flex flex-col min-h-[340px]">
            <div className="flex items-center justify-between gap-2 mb-3">
              <div className="flex items-center gap-2">
                <Radio className="w-4 h-4 text-emerald-400 animate-pulse" />
                <h3 className="text-[13px] font-semibold text-ink">
                  实时事件总线监视器 (WebSocket Event Bus)
                </h3>
              </div>

              <select
                value={eventFilter}
                onChange={(e) => setEventFilter(e.target.value)}
                className="px-2 py-1 rounded-md bg-canvas border border-line text-[11px] font-mono text-ink outline-none"
              >
                <option value="ALL">全部事件 ({events.length})</option>
                {eventTypes.map((t) => (
                  <option key={t} value={t}>
                    {t}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex-1 overflow-y-auto max-h-[320px] space-y-1.5 pr-1">
              {filteredEvents.length === 0 ? (
                <div className="py-12 text-center text-[12px] text-ink-muted">
                  等待实时事件触发...
                </div>
              ) : (
                filteredEvents.map((evt) => {
                  const isOpen = expandedEventId === evt.id;
                  const summary =
                    typeof evt.data?.summary === 'string'
                      ? evt.data.summary
                      : evt.nodeId
                        ? `节点 ${evt.nodeId}`
                        : evt.source || '';
                  return (
                    <div
                      key={evt.id}
                      onClick={() => setExpandedEventId(isOpen ? null : evt.id)}
                      className="p-2.5 rounded-lg bg-canvas/70 hover:bg-elevated/70 border border-line cursor-pointer transition-colors"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="px-1.5 py-0.5 rounded bg-sky-500/15 text-sky-600 dark:text-sky-400 border border-sky-500/20 font-mono text-[10px] shrink-0">
                            {evt.type}
                          </span>
                          <span className="text-[12px] text-ink truncate">{summary}</span>
                        </div>
                        <span className="text-[10px] font-mono text-ink-muted shrink-0">
                          {formatTimestamp(evt.timestamp)}
                        </span>
                      </div>
                      {isOpen && evt.data && (
                        <pre className="mt-2 p-2 rounded bg-surface border border-line text-[10px] font-mono text-ink-secondary overflow-x-auto select-text">
                          {JSON.stringify(evt.data, null, 2)}
                        </pre>
                      )}
                    </div>
                  );
                })
              )}
            </div>
          </section>

          {/* SDK Quickstart Snippets */}
          <section className="rounded-xl bg-surface border border-line p-4 flex flex-col min-h-[340px]">
            <div className="flex items-center justify-between gap-2 mb-3">
              <div className="flex items-center gap-2">
                <Code2 className="w-4 h-4 text-sky-400" />
                <h3 className="text-[13px] font-semibold text-ink">SDK 快速接入代码</h3>
              </div>

              <div className="flex items-center gap-1.5">
                <div className="flex bg-canvas p-0.5 rounded-lg border border-line text-[11px]">
                  {(['typescript', 'python', 'curl'] as SdkLang[]).map((lang) => (
                    <button
                      key={lang}
                      onClick={() => setSdkLang(lang)}
                      className={`px-2.5 py-0.5 rounded-md font-mono transition-colors ${
                        sdkLang === lang
                          ? 'bg-sky-500/20 text-sky-600 dark:text-sky-400 font-medium'
                          : 'text-ink-muted hover:text-ink'
                      }`}
                    >
                      {lang === 'typescript' ? 'TS' : lang === 'python' ? 'Python' : 'cURL'}
                    </button>
                  ))}
                </div>

                <button
                  onClick={() => handleCopy(sdkSnippet, `${sdkLang} 示例代码`)}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-elevated hover:bg-subtle border border-line text-[11px] text-ink"
                >
                  <Copy className="w-3 h-3" />
                  复制
                </button>
              </div>
            </div>

            <pre className="flex-1 p-3.5 rounded-xl bg-canvas border border-line font-mono text-[11px] leading-relaxed text-ink-secondary overflow-auto max-h-[320px] select-text">
              {sdkSnippet}
            </pre>
          </section>
        </div>
      </div>

      {/* Register Extension Modal */}
      {modalOpen && (
        <div className="fixed inset-0 z-[75] flex items-center justify-center p-4">
          <div
            onClick={() => setModalOpen(false)}
            className="absolute inset-0 bg-black/60 glass-surface"
          />
          <form
            onSubmit={handleRegisterSubmit}
            className="relative w-full max-w-xl max-h-[88vh] rounded-2xl bg-surface border border-line-strong shadow-drawer flex flex-col overflow-hidden animate-modal-in"
          >
            <div className="px-5 py-4 border-b border-line bg-sidebar/90 flex items-center justify-between">
              <h3 className="text-[15px] font-semibold text-ink">注册新功能扩展模块 (Manifest)</h3>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                className="text-ink-muted hover:text-ink"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {/* Form vs Raw JSON Tabs */}
            <div className="px-5 pt-3 flex items-center gap-2 border-b border-line">
              <button
                type="button"
                onClick={() => setModalTab('form')}
                className={`pb-2.5 px-2 text-[12px] font-medium border-b-2 transition-colors ${
                  modalTab === 'form'
                    ? 'border-violet-400 text-violet-600 dark:text-violet-300'
                    : 'border-transparent text-ink-muted hover:text-ink'
                }`}
              >
                可视化配置
              </button>
              <button
                type="button"
                onClick={() => setModalTab('json')}
                className={`pb-2.5 px-2 text-[12px] font-medium border-b-2 transition-colors ${
                  modalTab === 'json'
                    ? 'border-violet-400 text-violet-600 dark:text-violet-300'
                    : 'border-transparent text-ink-muted hover:text-ink'
                }`}
              >
                导入 JSON Manifest
              </button>
            </div>

            <div className="flex-1 overflow-y-auto p-5 space-y-3">
              {modalTab === 'json' ? (
                <div className="space-y-2">
                  <div className="text-[11px] text-ink-muted">
                    粘贴符合 RelayMesh ExtensionManifest v1 规范的 JSON 声明：
                  </div>
                  <textarea
                    rows={14}
                    value={rawJson}
                    onChange={(e) => setRawJson(e.target.value)}
                    className="w-full p-3 rounded-xl bg-canvas border border-line font-mono text-[11px] text-ink outline-none focus:border-violet-400"
                  />
                </div>
              ) : (
                <>
                  <div className="grid grid-cols-2 gap-3">
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">模块名称 *</label>
                      <input
                        required
                        value={name}
                        onChange={(e) => setName(e.target.value)}
                        placeholder="例如：海外账号风控巡检面板"
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-violet-400"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">模块 ID (可选)</label>
                      <input
                        value={extId}
                        onChange={(e) => setExtId(e.target.value)}
                        placeholder="ext-risk-panel"
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-violet-400"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-2 gap-3">
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">版本号</label>
                      <input
                        value={version}
                        onChange={(e) => setVersion(e.target.value)}
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-violet-400"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">作者 / 团队</label>
                      <input
                        value={author}
                        onChange={(e) => setAuthor(e.target.value)}
                        placeholder="Engineering Team"
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-violet-400"
                      />
                    </div>
                  </div>

                  <div>
                    <label className="block text-[11px] text-ink-muted mb-1">功能说明</label>
                    <input
                      value={description}
                      onChange={(e) => setDescription(e.target.value)}
                      placeholder="描述该模块向 RelayMesh 扩展的能力..."
                      className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-violet-400"
                    />
                  </div>

                  <div className="p-3 rounded-xl bg-canvas/70 border border-line space-y-2.5">
                    <div className="text-[11px] font-medium text-violet-600 dark:text-violet-300 flex items-center gap-1.5">
                      <Activity className="w-3.5 h-3.5" />
                      可选：挂载至侧边栏动态 UI 面板插槽 (UI Panel Slot)
                    </div>
                    <div className="grid grid-cols-2 gap-2.5">
                      <input
                        value={panelTitle}
                        onChange={(e) => setPanelTitle(e.target.value)}
                        placeholder="侧边栏显示标题"
                        className="px-2.5 py-1.5 rounded-lg bg-surface border border-line text-[12px] text-ink outline-none focus:border-violet-400"
                      />
                      <input
                        value={panelUrl}
                        onChange={(e) => setPanelUrl(e.target.value)}
                        placeholder="嵌入 URL (如 http://127.0.0.1:3000)"
                        className="px-2.5 py-1.5 rounded-lg bg-surface border border-line font-mono text-[11px] text-ink outline-none focus:border-violet-400"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-2 gap-3">
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">
                        节点快捷动作名称 (可选)
                      </label>
                      <input
                        value={actionLabel}
                        onChange={(e) => setActionLabel(e.target.value)}
                        placeholder="例如：一键同步账号状态"
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-violet-400"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">
                        Webhook / 动作回调 URL
                      </label>
                      <input
                        value={actionEndpoint || webhookUrl}
                        onChange={(e) => {
                          setActionEndpoint(e.target.value);
                          setWebhookUrl(e.target.value);
                        }}
                        placeholder="http://127.0.0.1:8080/hook"
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[11px] text-ink outline-none focus:border-violet-400"
                      />
                    </div>
                  </div>
                </>
              )}
            </div>

            <div className="px-5 py-3.5 border-t border-line bg-sidebar/90 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                className="px-3.5 py-1.5 rounded-lg bg-elevated text-ink-secondary text-[12px]"
              >
                取消
              </button>
              <button
                type="submit"
                className="px-4 py-1.5 rounded-lg bg-violet-500 hover:bg-violet-400 text-white font-medium text-[12px]"
              >
                注册并挂载
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
};
