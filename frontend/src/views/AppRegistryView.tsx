import React, { useMemo, useState } from 'react';
import {
  Activity,
  Boxes,
  CheckCircle2,
  Code2,
  Compass,
  Copy,
  Edit3,
  Globe,
  Play,
  Plus,
  ShieldCheck,
  Terminal,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api/bridge';
import { ServerCatalogPanel } from '../components/ServerCatalogPanel';
import { useRelay } from '../store/RelayContext';
import type { AppAdapterMode, AppTemplate, DetectedBrowser } from '../types/relaymesh';
import { copyToClipboard, displayNodeName } from '../utils/format';

const PLACEHOLDERS = [
  { token: '{{PORT}}', desc: '通道专属本地端口' },
  { token: '{{SOCKS_URL}}', desc: 'socks5h://127.0.0.1:端口' },
  { token: '{{HTTP_PROXY_URL}}', desc: 'http://127.0.0.1:端口' },
  { token: '{{PROXY_URL}}', desc: '默认代理 URL' },
  { token: '{{UNIFIED_PROXY_URL}}', desc: '统一鉴权代理 URI' },
  { token: '{{PROFILE_DIR}}', desc: '通道独立隔离数据目录' },
  { token: '{{NODE_ID}}', desc: '远端节点 ID' },
  { token: '{{NODE_NAME}}', desc: '远端节点名称/别名' },
  { token: '{{EXIT_IP}}', desc: '远端出口 IP' },
  { token: '{{START_URL}}', desc: '启动初始网址' },
];

const ADAPTER_MODES: Array<{
  id: AppAdapterMode;
  title: string;
  desc: string;
}> = [
  { id: 'browser', title: '隔离浏览器', desc: '自动独立 Profile、禁 WebRTC 泄露、注入节点角标' },
  { id: 'arg', title: '命令行参数注入', desc: '通过 --proxy 等 CLI 参数传递专属通道代理' },
  { id: 'env', title: '环境变量注入', desc: '自动注入 HTTP_PROXY / ALL_PROXY 等标准环境变量' },
  { id: 'unified', title: '统一代理鉴权', desc: '通过统一端口鉴权 URI 路由，适合大规模自动化集群' },
];

function createEmptyApp(): AppTemplate {
  return {
    id: '',
    name: '',
    category: 'custom',
    icon: 'terminal',
    description: '',
    executable: '',
    argsTemplate: ['--proxy={{SOCKS_URL}}'],
    envTemplate: {
      HTTP_PROXY: '{{HTTP_PROXY_URL}}',
      HTTPS_PROXY: '{{HTTP_PROXY_URL}}',
      ALL_PROXY: '{{SOCKS_URL}}',
    },
    adapterMode: 'env',
    isolatedProfile: false,
    builtin: false,
    browserOptions: {
      disableWebRTC: true,
      injectBadge: true,
      startUrl: 'https://ip.sb',
      customUserAgent: '',
    },
  };
}

export const AppRegistryView: React.FC = () => {
  const { apps, catalogState, nodes, detectedBrowsers, refreshApps, launchApp, toast } = useRelay();

  const [sectionTab, setSectionTab] = useState<'server_catalog' | 'local_launcher'>('server_catalog');
  const [categoryFilter, setCategoryFilter] = useState<string>('all');
  const [editorOpen, setEditorOpen] = useState(false);
  const [draft, setDraft] = useState<AppTemplate>(createEmptyApp());
  const [argsText, setArgsText] = useState('');
  const [envPairs, setEnvPairs] = useState<Array<{ key: string; value: string }>>([]);
  const [saving, setSaving] = useState(false);

  // Test launch modal state
  const [testApp, setTestApp] = useState<AppTemplate | null>(null);
  const [testNodeId, setTestNodeId] = useState('');
  const [testStartUrl, setTestStartUrl] = useState('');

  const onlineNodes = useMemo(() => nodes.filter((n) => n.status !== 'offline'), [nodes]);

  const filteredApps = useMemo(() => {
    if (categoryFilter === 'all') return apps;
    return apps.filter((a) => a.category === categoryFilter);
  }, [apps, categoryFilter]);

  const openEditor = (tpl?: AppTemplate) => {
    const base = tpl
      ? {
          ...tpl,
          browserOptions: tpl.browserOptions
            ? { ...tpl.browserOptions }
            : { disableWebRTC: true, injectBadge: true, startUrl: 'https://ip.sb' },
        }
      : createEmptyApp();
    setDraft(base);
    setArgsText((base.argsTemplate || []).join('\n'));
    setEnvPairs(Object.entries(base.envTemplate || {}).map(([key, value]) => ({ key, value })));
    setEditorOpen(true);
  };

  const importBrowserAsApp = (b: DetectedBrowser) => {
    openEditor({
      id: '',
      name: `${b.name} 隔离通道窗口`,
      category: 'browser',
      icon: 'globe',
      description: `基于本机检测到的 ${b.name}${b.version ? ` (${b.version})` : ''} 启动全隔离通道窗口。`,
      executable: b.path,
      argsTemplate: [],
      envTemplate: {},
      adapterMode: 'browser',
      isolatedProfile: true,
      builtin: false,
      browserOptions: {
        browserId: b.id,
        disableWebRTC: true,
        injectBadge: true,
        startUrl: 'https://ip.sb',
      },
    });
  };

  const handleSaveApp = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!draft.name.trim()) {
      toast('warning', '请填写应用名称');
      return;
    }
    setSaving(true);
    try {
      const envObj: Record<string, string> = {};
      envPairs.forEach((p) => {
        if (p.key.trim()) envObj[p.key.trim()] = p.value;
      });
      const payload: AppTemplate = {
        ...draft,
        name: draft.name.trim(),
        argsTemplate: argsText
          .split('\n')
          .map((s) => s.trim())
          .filter(Boolean),
        envTemplate: envObj,
        browserOptions:
          draft.adapterMode === 'browser'
            ? draft.browserOptions || { disableWebRTC: true, injectBadge: true }
            : undefined,
      };
      const saved = await api.saveApp(payload);
      await refreshApps();
      setEditorOpen(false);
      toast('success', '应用模板已保存', saved.name);
    } catch (err) {
      toast('error', '保存应用失败', err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleDeleteApp = async (app: AppTemplate) => {
    if (app.builtin) return;
    try {
      await api.deleteApp(app.id);
      await refreshApps();
      toast('info', '已删除自定义应用', app.name);
    } catch (err) {
      toast('error', '删除失败', err instanceof Error ? err.message : String(err));
    }
  };

  const openTestLaunch = (app: AppTemplate) => {
    setTestApp(app);
    setTestNodeId(onlineNodes[0]?.id ?? '');
    setTestStartUrl(app.browserOptions?.startUrl || 'https://ip.sb');
  };

  const renderAppIcon = (icon?: string) => {
    if (icon === 'globe') return <Globe className="w-4 h-4 text-sky-400" />;
    if (icon === 'compass') return <Compass className="w-4 h-4 text-cyan-400" />;
    if (icon === 'activity') return <Activity className="w-4 h-4 text-amber-400" />;
    if (icon === 'code') return <Code2 className="w-4 h-4 text-violet-400" />;
    return <Terminal className="w-4 h-4 text-emerald-400" />;
  };

  return (
    <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
      {/* Header */}
      <div className="px-6 py-4 border-b border-line bg-sidebar/50 shrink-0 flex items-center justify-between gap-4 flex-wrap">
        <div>
          <h2 className="text-[16px] font-semibold text-ink flex items-center gap-2">
            <Boxes className="w-4 h-4 text-emerald-400" />
            多应用与服务端应用服务插件中心 (App Services & Plugins)
          </h2>
          <p className="text-[12px] text-ink-muted mt-0.5">
            管理注册到中继服务端的应用服务列表（官方内置远程桌面/命令行 + 无限插件扩展）及本地第三方代理客户端启动器。
          </p>
        </div>

        <div className="flex items-center gap-2.5 flex-wrap">
          <div className="inline-flex items-center p-0.5 rounded-xl bg-elevated border border-line gap-0.5">
            <button
              type="button"
              onClick={() => setSectionTab('server_catalog')}
              className={`h-8 px-3 rounded-lg text-[12px] font-medium whitespace-nowrap transition-colors ${
                sectionTab === 'server_catalog'
                  ? 'bg-surface text-ink border border-line shadow-sm'
                  : 'text-ink-secondary hover:text-ink border border-transparent'
              }`}
            >
              服务端应用与插件 ({catalogState.apps.length})
            </button>
            <button
              type="button"
              onClick={() => setSectionTab('local_launcher')}
              className={`h-8 px-3 rounded-lg text-[12px] font-medium whitespace-nowrap transition-colors ${
                sectionTab === 'local_launcher'
                  ? 'bg-surface text-ink border border-line shadow-sm'
                  : 'text-ink-secondary hover:text-ink border border-transparent'
              }`}
            >
              本地代理启动器 ({apps.length})
            </button>
          </div>

          {sectionTab === 'local_launcher' && (
            <button
              onClick={() => openEditor()}
              className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] transition-colors whitespace-nowrap"
            >
              <Plus className="w-3.5 h-3.5" />
              添加本地应用
            </button>
          )}
        </div>
      </div>

      {/* Scrollable Body */}
      <div className="flex-1 overflow-y-auto p-6 space-y-5">
        {sectionTab === 'server_catalog' ? (
          <ServerCatalogPanel />
        ) : (
        <>
        {/* Auto-detected Browsers Banner */}
        {detectedBrowsers.length > 0 && (
          <section className="rounded-xl bg-surface border border-line p-4">
            <div className="flex items-center justify-between gap-2 mb-3 flex-wrap">
              <div className="flex items-center gap-2">
                <CheckCircle2 className="w-4 h-4 text-emerald-400" />
                <h3 className="text-[12px] font-semibold text-ink">
                  本机已自动发现 {detectedBrowsers.length} 个可用浏览器引擎
                </h3>
              </div>
              <span className="text-[11px] text-ink-muted">点击即可快速派生为定制隔离浏览器模板</span>
            </div>
            <div className="grid grid-cols-1 md:grid-cols-3 gap-2.5">
              {detectedBrowsers.map((b) => (
                <div
                  key={`${b.id}-${b.path}`}
                  className="p-2.5 rounded-lg bg-canvas/70 border border-line flex items-center justify-between gap-2"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="text-[12px] font-medium text-ink truncate">{b.name}</span>
                      {b.packaged && (
                        <span className="px-1.5 py-0.5 rounded bg-sky-500/15 text-sky-600 dark:text-sky-400 text-[10px]">
                          内置
                        </span>
                      )}
                    </div>
                    <div
                      className="text-[10px] font-mono text-ink-muted truncate mt-0.5"
                      title={b.path}
                    >
                      {b.version ? `v${b.version} · ` : ''}
                      {b.path}
                    </div>
                  </div>
                  <button
                    onClick={() => importBrowserAsApp(b)}
                    className="px-2 py-1 rounded-md bg-elevated hover:bg-subtle border border-line text-[11px] text-ink shrink-0"
                  >
                    导入
                  </button>
                </div>
              ))}
            </div>
          </section>
        )}

        {/* Category Filter Tabs */}
        <div className="flex items-center gap-1.5 flex-wrap">
          {[
            { id: 'all', label: '全部应用' },
            { id: 'browser', label: '隔离浏览器' },
            { id: 'cli', label: 'CLI / 终端' },
            { id: 'script', label: '自动化脚本' },
            { id: 'desktop', label: '桌面客户端' },
            { id: 'custom', label: '自定义' },
          ].map((c) => (
            <button
              key={c.id}
              onClick={() => setCategoryFilter(c.id)}
              className={`px-3 py-1 rounded-full text-[12px] border transition-colors ${
                categoryFilter === c.id
                  ? 'bg-sky-500/15 border-sky-500/30 text-sky-600 dark:text-sky-400 font-medium'
                  : 'bg-surface border-line text-ink-secondary hover:text-ink'
              }`}
            >
              {c.label}
            </button>
          ))}
        </div>

        {/* App Cards Grid or Empty State */}
        {filteredApps.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-line p-10 text-center flex flex-col items-center justify-center">
            <div className="w-11 h-11 rounded-2xl bg-surface border border-line flex items-center justify-center mb-3">
              <Boxes className="w-5 h-5 text-ink-muted" />
            </div>
            <p className="text-[14px] font-medium text-ink">当前分类下暂无应用模板</p>
            <p className="text-[12px] text-ink-muted mt-1">
              点击右上角「添加新应用」注册浏览器、CLI 工具或自动化脚本模板。
            </p>
          </div>
        ) : (
          <div className="grid grid-cols-1 lg:grid-cols-2 2xl:grid-cols-3 gap-4">
            {filteredApps.map((app) => (
              <div
                key={app.id}
                className="rounded-xl bg-surface border border-line hover:border-line-strong p-4 flex flex-col justify-between gap-3.5 shadow-panel transition-colors"
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2.5 min-w-0">
                      <div className="w-9 h-9 rounded-lg bg-elevated border border-line flex items-center justify-center shrink-0">
                        {renderAppIcon(app.icon)}
                      </div>
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5">
                          <h4 className="text-[13px] font-semibold text-ink truncate">{app.name}</h4>
                          {app.builtin && (
                            <span className="px-1.5 py-0.5 rounded bg-sky-500/15 text-sky-600 dark:text-sky-400 border border-sky-500/20 text-[10px] shrink-0">
                              内置
                            </span>
                          )}
                        </div>
                        <div className="text-[11px] font-mono text-ink-muted truncate">{app.id}</div>
                      </div>
                    </div>

                    <span className="px-2 py-0.5 rounded-md bg-elevated border border-line text-[10px] font-mono text-ink-secondary shrink-0">
                      {app.adapterMode}
                    </span>
                  </div>

                  <p className="mt-2.5 text-[12px] text-ink-secondary leading-relaxed">
                    {app.description || '未填写描述'}
                  </p>

                  {/* Anti-leak & Isolation Pills */}
                  <div className="mt-3 flex items-center gap-1.5 flex-wrap">
                    {app.isolatedProfile && (
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20 text-[10px]">
                        <ShieldCheck className="w-3 h-3" />
                        独立 Profile 隔离
                      </span>
                    )}
                    {app.browserOptions?.disableWebRTC && (
                      <span className="px-2 py-0.5 rounded-md bg-sky-500/10 text-sky-600 dark:text-sky-400 border border-sky-500/20 text-[10px]">
                        禁 WebRTC 泄露
                      </span>
                    )}
                    {app.browserOptions?.injectBadge && (
                      <span className="px-2 py-0.5 rounded-md bg-violet-500/10 text-violet-600 dark:text-violet-300 border border-violet-500/20 text-[10px]">
                        节点状态角标
                      </span>
                    )}
                  </div>

                  {app.executable && (
                    <div
                      className="mt-2.5 px-2.5 py-1.5 rounded-lg bg-canvas/80 border border-line font-mono text-[10px] text-ink-muted truncate"
                      title={app.executable}
                    >
                      $ {app.executable} {(app.argsTemplate || []).join(' ')}
                    </div>
                  )}
                </div>

                <div className="flex items-center justify-between gap-2 pt-2 border-t border-line">
                  <button
                    onClick={() => openTestLaunch(app)}
                    disabled={onlineNodes.length === 0}
                    className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-sky-500/15 hover:bg-sky-500/25 text-sky-600 dark:text-sky-400 border border-sky-500/25 text-[12px] font-medium disabled:opacity-40 transition-colors"
                  >
                    <Play className="w-3.5 h-3.5" />
                    选择通道启动
                  </button>

                  <div className="flex items-center gap-1">
                    <button
                      onClick={() => openEditor(app)}
                      title="编辑应用配置"
                      className="p-1.5 rounded-lg bg-elevated hover:bg-subtle border border-line text-ink-secondary hover:text-ink transition-colors"
                    >
                      <Edit3 className="w-3.5 h-3.5" />
                    </button>
                    {!app.builtin && (
                      <button
                        onClick={() => void handleDeleteApp(app)}
                        title="删除应用"
                        className="p-1.5 rounded-lg text-rose-500 dark:text-rose-400 hover:bg-rose-500/15 border border-transparent hover:border-rose-500/25 transition-colors"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
        </>
        )}
      </div>

      {/* Add / Edit Application Modal */}
      {editorOpen && (
        <div className="fixed inset-0 z-[75] flex items-center justify-center p-4">
          <div
            onClick={() => setEditorOpen(false)}
            className="absolute inset-0 bg-black/60 glass-surface"
          />
          <form
            onSubmit={handleSaveApp}
            className="relative w-full max-w-2xl max-h-[88vh] rounded-2xl bg-surface border border-line-strong shadow-drawer flex flex-col overflow-hidden animate-modal-in"
          >
            <div className="px-5 py-4 border-b border-line bg-sidebar/90 flex items-center justify-between shrink-0">
              <h3 className="text-[15px] font-semibold text-ink">
                {draft.id ? `编辑应用模板 · ${draft.name}` : '注册新应用模板 (Add Application)'}
              </h3>
              <button
                type="button"
                onClick={() => setEditorOpen(false)}
                className="text-ink-muted hover:text-ink"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            <div className="flex-1 overflow-y-auto p-5 space-y-4">
              {/* Adapter Mode Cards */}
              <div>
                <label className="block text-[11px] font-medium text-ink-muted mb-1.5">
                  代理注入适配模式 (Adapter Mode)
                </label>
                <div className="grid grid-cols-2 gap-2">
                  {ADAPTER_MODES.map((m) => (
                    <button
                      type="button"
                      key={m.id}
                      onClick={() =>
                        setDraft((prev) => ({
                          ...prev,
                          adapterMode: m.id,
                          category: m.id === 'browser' ? 'browser' : prev.category,
                          isolatedProfile: m.id === 'browser' ? true : prev.isolatedProfile,
                        }))
                      }
                      className={`text-left p-2.5 rounded-xl border transition-colors ${
                        draft.adapterMode === m.id
                          ? 'bg-sky-500/15 border-sky-500/40'
                          : 'bg-canvas/60 border-line hover:border-line-strong'
                      }`}
                    >
                      <div className="text-[12px] font-semibold text-ink">{m.title}</div>
                      <div className="text-[10px] text-ink-muted mt-0.5">{m.desc}</div>
                    </button>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-[11px] text-ink-muted mb-1">应用名称 *</label>
                  <input
                    required
                    value={draft.name}
                    onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                    placeholder="例如：独立运营浏览器 / Python 采集器"
                    className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-sky-400"
                  />
                </div>
                <div>
                  <label className="block text-[11px] text-ink-muted mb-1">应用分类</label>
                  <select
                    value={draft.category}
                    onChange={(e) => setDraft({ ...draft, category: e.target.value })}
                    className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-sky-400"
                  >
                    <option value="browser">隔离浏览器 (browser)</option>
                    <option value="cli">CLI / 终端 (cli)</option>
                    <option value="script">自动化脚本 (script)</option>
                    <option value="desktop">桌面客户端 (desktop)</option>
                    <option value="custom">自定义 (custom)</option>
                  </select>
                </div>
              </div>

              <div>
                <label className="block text-[11px] text-ink-muted mb-1">应用说明</label>
                <input
                  value={draft.description}
                  onChange={(e) => setDraft({ ...draft, description: e.target.value })}
                  placeholder="简要描述此应用用途与隔离特性..."
                  className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-sky-400"
                />
              </div>

              <div>
                <label className="block text-[11px] text-ink-muted mb-1">
                  可执行文件路径 (Executable)
                  {draft.adapterMode === 'browser' ? ' — 留空则自动探测系统浏览器' : ' *'}
                </label>
                <input
                  required={draft.adapterMode !== 'browser'}
                  value={draft.executable}
                  onChange={(e) => setDraft({ ...draft, executable: e.target.value })}
                  placeholder="例如：python / node / C:\Program Files\...\app.exe"
                  className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-sky-400"
                />
              </div>

              {/* Template Variables Cheat-Sheet */}
              <div className="p-3 rounded-xl bg-canvas/70 border border-line space-y-2">
                <div className="text-[11px] font-medium text-ink flex items-center justify-between">
                  <span>模板占位符速查表 (点击复制)</span>
                  <span className="text-[10px] text-ink-muted">启动时自动替换为目标通道参数</span>
                </div>
                <div className="flex items-center gap-1.5 flex-wrap">
                  {PLACEHOLDERS.map((p) => (
                    <button
                      type="button"
                      key={p.token}
                      title={p.desc}
                      onClick={async () => {
                        await copyToClipboard(p.token);
                        toast('info', `已复制占位符 ${p.token}`, p.desc);
                      }}
                      className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-surface hover:bg-elevated border border-line font-mono text-[10px] text-sky-600 dark:text-sky-400 transition-colors"
                    >
                      {p.token}
                      <Copy className="w-2.5 h-2.5 opacity-60" />
                    </button>
                  ))}
                </div>
              </div>

              {/* Args Template */}
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">
                  启动参数模板 (Args Template — 每行一个参数)
                </label>
                <textarea
                  rows={3}
                  value={argsText}
                  onChange={(e) => setArgsText(e.target.value)}
                  placeholder={'--proxy={{SOCKS_URL}}\n--node={{NODE_ID}}'}
                  className="w-full px-3 py-2 rounded-lg bg-canvas border border-line font-mono text-[11px] text-ink outline-none focus:border-sky-400"
                />
              </div>

              {/* Env Template */}
              <div>
                <div className="flex items-center justify-between mb-1.5">
                  <label className="text-[11px] text-ink-muted">环境变量注入 (Env Template)</label>
                  <button
                    type="button"
                    onClick={() => setEnvPairs((p) => [...p, { key: '', value: '' }])}
                    className="text-[11px] text-sky-600 dark:text-sky-400 hover:underline"
                  >
                    + 添加变量
                  </button>
                </div>
                <div className="space-y-1.5">
                  {envPairs.map((pair, idx) => (
                    <div key={idx} className="flex items-center gap-2">
                      <input
                        value={pair.key}
                        onChange={(e) =>
                          setEnvPairs((prev) =>
                            prev.map((item, i) =>
                              i === idx ? { ...item, key: e.target.value } : item,
                            ),
                          )
                        }
                        placeholder="变量名 如 ALL_PROXY"
                        className="w-44 px-2.5 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[11px] text-ink outline-none focus:border-sky-400"
                      />
                      <input
                        value={pair.value}
                        onChange={(e) =>
                          setEnvPairs((prev) =>
                            prev.map((item, i) =>
                              i === idx ? { ...item, value: e.target.value } : item,
                            ),
                          )
                        }
                        placeholder="值 如 {{SOCKS_URL}}"
                        className="flex-1 px-2.5 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[11px] text-ink outline-none focus:border-sky-400"
                      />
                      <button
                        type="button"
                        onClick={() => setEnvPairs((prev) => prev.filter((_, i) => i !== idx))}
                        className="p-1 text-ink-muted hover:text-rose-400"
                      >
                        <X className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              </div>

              {/* Browser Anti-Leak Options */}
              {draft.adapterMode === 'browser' && (
                <div className="p-3.5 rounded-xl bg-sky-500/5 border border-sky-500/20 space-y-3">
                  <div className="text-[12px] font-semibold text-sky-600 dark:text-sky-400 flex items-center gap-1.5">
                    <ShieldCheck className="w-4 h-4" />
                    浏览器防泄露与多开隔离策略
                  </div>
                  <div className="flex items-center gap-5 flex-wrap text-[12px] text-ink">
                    <label className="inline-flex items-center gap-2 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={draft.isolatedProfile}
                        onChange={(e) => setDraft({ ...draft, isolatedProfile: e.target.checked })}
                        className="rounded accent-sky-500"
                      />
                      每通道独立 User-Data-Dir
                    </label>
                    <label className="inline-flex items-center gap-2 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={Boolean(draft.browserOptions?.disableWebRTC)}
                        onChange={(e) =>
                          setDraft({
                            ...draft,
                            browserOptions: {
                              ...(draft.browserOptions || { injectBadge: true, disableWebRTC: true }),
                              disableWebRTC: e.target.checked,
                            },
                          })
                        }
                        className="rounded accent-sky-500"
                      />
                      禁用非代理 WebRTC UDP
                    </label>
                    <label className="inline-flex items-center gap-2 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={Boolean(draft.browserOptions?.injectBadge)}
                        onChange={(e) =>
                          setDraft({
                            ...draft,
                            browserOptions: {
                              ...(draft.browserOptions || { injectBadge: true, disableWebRTC: true }),
                              injectBadge: e.target.checked,
                            },
                          })
                        }
                        className="rounded accent-sky-500"
                      />
                      注入通道身份角标扩展
                    </label>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">默认打开首页 URL</label>
                      <input
                        value={draft.browserOptions?.startUrl || ''}
                        onChange={(e) =>
                          setDraft({
                            ...draft,
                            browserOptions: {
                              ...(draft.browserOptions || { injectBadge: true, disableWebRTC: true }),
                              startUrl: e.target.value,
                            },
                          })
                        }
                        placeholder="https://ip.sb"
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[11px] text-ink outline-none focus:border-sky-400"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-ink-muted mb-1">
                        自定义 User-Agent (可选)
                      </label>
                      <input
                        value={draft.browserOptions?.customUserAgent || ''}
                        onChange={(e) =>
                          setDraft({
                            ...draft,
                            browserOptions: {
                              ...(draft.browserOptions || { injectBadge: true, disableWebRTC: true }),
                              customUserAgent: e.target.value,
                            },
                          })
                        }
                        placeholder="留空使用浏览器原生 UA"
                        className="w-full px-3 py-1.5 rounded-lg bg-canvas border border-line font-mono text-[11px] text-ink outline-none focus:border-sky-400"
                      />
                    </div>
                  </div>
                </div>
              )}
            </div>

            <div className="px-5 py-3.5 border-t border-line bg-sidebar/90 flex items-center justify-end gap-2 shrink-0">
              <button
                type="button"
                onClick={() => setEditorOpen(false)}
                className="px-3.5 py-1.5 rounded-lg bg-elevated text-ink-secondary hover:text-ink text-[12px]"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={saving}
                className="px-4 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px]"
              >
                保存应用模板
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Quick Launch Modal */}
      {testApp && (
        <div className="fixed inset-0 z-[75] flex items-center justify-center p-4">
          <div
            onClick={() => setTestApp(null)}
            className="absolute inset-0 bg-black/55 glass-surface"
          />
          <div className="relative w-full max-w-md rounded-2xl bg-surface border border-line-strong shadow-drawer p-5 space-y-4 animate-modal-in">
            <div className="flex items-center justify-between">
              <h3 className="text-[14px] font-semibold text-ink">选择通道启动：{testApp.name}</h3>
              <button onClick={() => setTestApp(null)} className="text-ink-muted hover:text-ink">
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="space-y-3">
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">选择目标远端通道</label>
                <select
                  value={testNodeId}
                  onChange={(e) => setTestNodeId(e.target.value)}
                  className="w-full px-3 py-2 rounded-lg bg-canvas border border-line text-[12px] text-ink outline-none focus:border-sky-400"
                >
                  {onlineNodes.slice(0, 200).map((n) => (
                    <option key={n.id} value={n.id}>
                      {displayNodeName(n)} · {n.exitIp || n.id} ({n.city || n.country || n.os})
                    </option>
                  ))}
                </select>
              </div>
              {testApp.adapterMode === 'browser' && (
                <div>
                  <label className="block text-[11px] text-ink-muted mb-1">初始网址</label>
                  <input
                    value={testStartUrl}
                    onChange={(e) => setTestStartUrl(e.target.value)}
                    placeholder="https://ip.sb"
                    className="w-full px-3 py-2 rounded-lg bg-canvas border border-line font-mono text-[12px] text-ink outline-none focus:border-sky-400"
                  />
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                onClick={() => setTestApp(null)}
                className="px-3 py-1.5 rounded-lg bg-elevated text-ink-secondary text-[12px]"
              >
                取消
              </button>
              <button
                onClick={async () => {
                  if (!testNodeId) return;
                  const target = testApp;
                  setTestApp(null);
                  await launchApp(target.id, testNodeId, testStartUrl);
                }}
                disabled={!testNodeId}
                className="inline-flex items-center gap-1.5 px-4 py-1.5 rounded-lg bg-sky-500 hover:bg-sky-400 text-slate-950 font-semibold text-[12px] disabled:opacity-40"
              >
                <Play className="w-3.5 h-3.5" />
                立即启动
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
