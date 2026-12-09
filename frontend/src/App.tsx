import React, { useMemo } from 'react';
import {
  AppWindow,
  Blocks,
  Boxes,
  Command,
  Globe,
  Moon,
  Network,
  Puzzle,
  Radio,
  Search,
  Server,
  ShieldAlert,
  Sliders,
  Sparkles,
  Sun,
} from 'lucide-react';
import { ChannelDrawer } from './components/ChannelDrawer';
import { CommandPalette } from './components/CommandPalette';
import { RemoteAuthModal } from './components/RemoteAuthModal';
import { RemoteDesktopModal } from './components/RemoteDesktopModal';
import { RemoteShellModal } from './components/RemoteShellModal';
import { ToastContainer } from './components/ToastContainer';
import { LangProvider, useLang } from './i18n';
import { RelayProvider, useRelay } from './store/RelayContext';
import type { NavViewId } from './types/relaymesh';
import { formatBps } from './utils/format';
import { AppRegistryView } from './views/AppRegistryView';
import { ChannelsView } from './views/ChannelsView';
import { ExtensionPanelView } from './views/ExtensionPanelView';
import { ExtensionsHubView } from './views/ExtensionsHubView';
import { SimpleMasterView } from './views/SimpleMasterView';
import { TopologyView } from './views/TopologyView';
import { WindowsView } from './views/WindowsView';

const LangToggleButton: React.FC = () => {
  const { lang, toggleLang, t } = useLang();
  return (
    <button
      type="button"
      onClick={toggleLang}
      title={t('lang.toggleTooltip')}
      aria-label={t('lang.toggleTooltip')}
      className="h-8 px-2.5 rounded-xl bg-elevated hover:bg-subtle border border-line text-[11.5px] font-medium inline-flex items-center gap-1 whitespace-nowrap shrink-0 transition-colors"
    >
      <Globe className="w-3.5 h-3.5 text-sky-500 shrink-0" />
      <span className={lang === 'en' ? 'text-ink font-semibold' : 'text-ink-muted'}>EN</span>
      <span className="text-line-strong">/</span>
      <span className={lang === 'zh' ? 'text-ink font-semibold' : 'text-ink-muted'}>中文</span>
    </button>
  );
};

const MasterShell: React.FC = () => {
  const {
    runtimeMode,
    mobilePlatform,
    uiMode,
    toggleUIMode,
    theme,
    toggleTheme,
    activeView,
    setActiveView,
    setCommandPaletteOpen,
    buildInfo,
    stats,
    apps,
    instances,
    extensions,
  } = useRelay();
  const { t } = useLang();

  const displayVersion = (buildInfo.version || stats.version || '2.0.0').replace(/^v/, '');
  const runtimeLabel =
    runtimeMode === 'mobile'
      ? `v${displayVersion} · ${mobilePlatform === 'ios' ? 'iPhone / iPad' : 'Android'}`
      : runtimeMode === 'wails'
        ? `v${displayVersion} · Desktop`
        : `v${displayVersion}`;

  const panelExtensions = useMemo(
    () => extensions.filter((e) => e.enabled && Boolean(e.panel?.url)),
    [extensions],
  );

  const activeExtension = useMemo(() => {
    if (!activeView.startsWith('ext:')) return null;
    const extId = activeView.slice(4);
    return extensions.find((e) => e.id === extId) ?? null;
  }, [activeView, extensions]);

  const runningWindows = instances.filter((i) => i.status === 'running').length;
  const enabledExtensionsCount = extensions.filter((e) => e.enabled).length;

  const navItems: Array<{
    id: NavViewId;
    label: string;
    shortLabel: string;
    icon: React.ReactNode;
    badge?: string | number;
    badgeTone?: string;
  }> = [
    {
      id: 'channels',
      label: t('nav.channels'),
      shortLabel: t('nav.channels.short'),
      icon: <Server className="w-4 h-4" />,
      badge: `${stats.onlineNodes}/${stats.totalNodes}`,
      badgeTone:
        'text-emerald-600 dark:text-emerald-400 bg-emerald-500/10 border-emerald-500/20',
    },
    {
      id: 'apps',
      label: t('nav.apps'),
      shortLabel: t('nav.apps.short'),
      icon: <Boxes className="w-4 h-4" />,
      badge: apps.length > 0 ? apps.length : undefined,
    },
    {
      id: 'windows',
      label: t('nav.windows'),
      shortLabel: t('nav.windows.short'),
      icon: <AppWindow className="w-4 h-4" />,
      badge: runningWindows > 0 ? runningWindows : undefined,
      badgeTone: 'text-indigo-600 dark:text-indigo-400 bg-indigo-500/10 border-indigo-500/20',
    },
    {
      id: 'extensions',
      label: t('nav.extensions'),
      shortLabel: t('nav.extensions.short'),
      icon: <Puzzle className="w-4 h-4" />,
      badge: enabledExtensionsCount > 0 ? enabledExtensionsCount : undefined,
      badgeTone: 'text-violet-600 dark:text-violet-300 bg-violet-500/15 border-violet-500/25',
    },
    {
      id: 'topology',
      label: t('nav.topology'),
      shortLabel: t('nav.topology.short'),
      icon: <Network className="w-4 h-4" />,
    },
  ];

  const viewTitle = useMemo(() => {
    if (activeExtension) return activeExtension.panel?.title || activeExtension.name;
    switch (activeView) {
      case 'channels':
        return t('nav.channels');
      case 'windows':
        return t('nav.windows');
      case 'apps':
        return t('nav.apps');
      case 'extensions':
        return t('nav.extensions');
      case 'topology':
        return t('nav.topology');
      default:
        return 'RelayMesh';
    }
  }, [activeView, activeExtension, t]);

  const connDotClass =
    stats.connectionState === 'connected' || stats.relayConnected
      ? 'bg-emerald-400'
      : stats.connectionState === 'reconnecting'
        ? 'bg-amber-400 animate-pulse'
        : stats.connectionState === 'connecting'
          ? 'bg-sky-400 animate-pulse'
          : 'bg-rose-500';

  // =========================================================================
  // DEFAULT: ULTRA-SIMPLE PRODUCTION MODE (Desktop + iPhone + Android)
  // =========================================================================
  if (uiMode === 'simple') {
    return (
      <div className="h-dvh w-screen flex flex-col bg-canvas text-ink overflow-hidden select-none pt-safe">
        <header className="h-[52px] px-4 sm:px-6 border-b border-line bg-sidebar/85 glass-surface flex items-center justify-between gap-3 shrink-0">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-sky-400 via-cyan-500 to-indigo-500 flex items-center justify-center shadow-glow shrink-0">
              <Radio className="w-4 h-4 text-slate-950 stroke-[2.5]" />
            </div>
            <div className="min-w-0">
              <div className="text-[14px] font-bold tracking-tight text-ink leading-none">
                RelayMesh
              </div>
              <div className="text-[10.5px] font-mono text-ink-muted mt-0.5 leading-none truncate">
                {runtimeLabel}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <LangToggleButton />

            <button
              type="button"
              onClick={toggleUIMode}
              className="h-8 px-3 rounded-xl bg-elevated hover:bg-subtle border border-line text-[12px] font-medium text-ink-secondary hover:text-ink inline-flex items-center gap-1.5 whitespace-nowrap transition-colors"
              title={t('mode.expertTooltip')}
            >
              <Sliders className="w-3.5 h-3.5 text-sky-500 shrink-0" />
              {t('mode.expert')}
            </button>

            <button
              type="button"
              onClick={toggleTheme}
              title={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
              className="h-8 w-8 rounded-xl bg-elevated hover:bg-subtle border border-line text-ink-secondary hover:text-ink flex items-center justify-center shrink-0 transition-colors"
            >
              {theme === 'dark' ? (
                <Sun className="w-3.5 h-3.5 text-amber-400" />
              ) : (
                <Moon className="w-3.5 h-3.5 text-sky-500" />
              )}
            </button>
          </div>
        </header>

        <SimpleMasterView />

        <RemoteAuthModal />
        <RemoteDesktopModal />
        <RemoteShellModal />
        <ToastContainer />
      </div>
    );
  }

  // =========================================================================
  // EXPERT MODE: FULL ENGINEERING CONSOLE (Desktop Sidebar + Mobile Bottom Nav)
  // =========================================================================
  return (
    <div className="h-dvh w-screen flex bg-canvas text-ink overflow-hidden select-none pt-safe">
      {/* Desktop Left Navigation Sidebar */}
      <aside className="hidden lg:flex w-[232px] shrink-0 bg-sidebar border-r border-line flex-col justify-between">
        <div className="flex flex-col min-h-0 flex-1">
          <div className="h-[48px] px-4 border-b border-line flex items-center justify-between">
            <div className="flex items-center gap-2.5 min-w-0">
              <div className="w-7 h-7 rounded-lg bg-gradient-to-br from-sky-400 via-cyan-500 to-indigo-500 flex items-center justify-center shadow-glow shrink-0">
                <Radio className="w-4 h-4 text-slate-950 stroke-[2.5]" />
              </div>
              <div className="min-w-0">
                <div className="text-[13px] font-bold tracking-tight text-ink leading-none">
                  RelayMesh
                </div>
                <div className="text-[10px] font-mono text-ink-muted mt-0.5 leading-none truncate">
                  {runtimeLabel} · {t('mode.expertBadge')}
                </div>
              </div>
            </div>
          </div>

          <div className="p-2.5 space-y-0.5 overflow-y-auto flex-1">
            <div className="px-2.5 pt-1 pb-1.5 text-[10px] font-semibold text-ink-muted uppercase tracking-wider">
              {t('nav.console')}
            </div>

            {navItems.map((item) => {
              const active = activeView === item.id;
              return (
                <button
                  key={item.id}
                  onClick={() => setActiveView(item.id)}
                  className={`w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-[12.5px] font-medium transition-colors ${
                    active
                      ? 'bg-sky-500/15 text-sky-600 dark:text-sky-400'
                      : 'text-ink-secondary hover:text-ink hover:bg-elevated/80'
                  }`}
                >
                  <span className="flex items-center gap-2.5 min-w-0">
                    <span className={active ? 'text-sky-500 dark:text-sky-400' : 'text-ink-muted'}>
                      {item.icon}
                    </span>
                    <span className="truncate">{item.label}</span>
                  </span>
                  {item.badge !== undefined && (
                    <span
                      className={`px-1.5 py-0.5 rounded-md border text-[10px] font-mono tabular-nums shrink-0 ${
                        item.badgeTone || 'text-ink-muted bg-elevated border-line'
                      }`}
                    >
                      {item.badge}
                    </span>
                  )}
                </button>
              );
            })}

            {panelExtensions.length > 0 && (
              <div className="pt-4">
                <div className="px-2.5 pb-1.5 text-[10px] font-semibold text-ink-muted uppercase tracking-wider flex items-center justify-between">
                  <span>{t('nav.installedModules')}</span>
                  <span className="font-mono text-[9px] text-violet-500 dark:text-violet-400">
                    {panelExtensions.length}
                  </span>
                </div>
                <div className="space-y-0.5">
                  {panelExtensions.map((ext) => {
                    const viewId: NavViewId = `ext:${ext.id}`;
                    const active = activeView === viewId;
                    return (
                      <button
                        key={ext.id}
                        onClick={() => setActiveView(viewId)}
                        className={`w-full flex items-center gap-2.5 px-2.5 py-2 rounded-lg text-[12px] font-medium transition-colors ${
                          active
                            ? 'bg-violet-500/15 text-violet-600 dark:text-violet-300'
                            : 'text-ink-secondary hover:text-ink hover:bg-elevated/80'
                        }`}
                      >
                        <Blocks className="w-4 h-4 shrink-0 text-violet-400" />
                        <span className="truncate">{ext.panel?.title || ext.name}</span>
                      </button>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
        </div>

        <div className="p-3 border-t border-line space-y-2.5 bg-sidebar/80">
          <div className="p-2.5 rounded-xl bg-surface border border-line space-y-1.5 text-[11px] font-mono">
            <div className="flex items-center justify-between gap-2">
              <span className="text-ink-muted font-sans inline-flex items-center gap-1.5">
                <span className={`w-1.5 h-1.5 rounded-full ${connDotClass}`} />
                {t('nav.relayStatus')}
              </span>
              <span className="text-ink truncate max-w-[116px]">
                {stats.relayConnected ? stats.relayAddr || t('nav.connected') : t('nav.disconnected')}
              </span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-ink-muted font-sans">{t('nav.unifiedGateway')}</span>
              <span className="text-sky-600 dark:text-sky-400">
                127.0.0.1:{stats.unifiedProxyPort || 1080}
              </span>
            </div>
          </div>

          <div className="flex items-center gap-1.5">
            <button
              onClick={() => setCommandPaletteOpen(true)}
              className="flex-1 inline-flex items-center justify-between px-2.5 py-1.5 rounded-lg bg-surface hover:bg-elevated border border-line text-[11px] text-ink-secondary hover:text-ink transition-colors"
            >
              <span className="inline-flex items-center gap-1.5 truncate">
                <Command className="w-3 h-3 shrink-0" />
                <span className="truncate">{t('nav.commandPalette')}</span>
              </span>
              <kbd className="font-mono text-[10px] text-ink-muted shrink-0">Ctrl+K</kbd>
            </button>

            <button
              onClick={toggleTheme}
              title={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
              className="p-1.5 rounded-lg bg-surface hover:bg-elevated border border-line text-ink-secondary hover:text-ink transition-colors"
            >
              {theme === 'dark' ? (
                <Sun className="w-3.5 h-3.5 text-amber-400" />
              ) : (
                <Moon className="w-3.5 h-3.5 text-sky-500" />
              )}
            </button>
          </div>
        </div>
      </aside>

      {/* Main Expert Workspace */}
      <div className="flex-1 flex flex-col min-w-0 min-h-0 overflow-hidden">
        <header className="h-[48px] px-4 sm:px-5 border-b border-line bg-sidebar/75 flex items-center justify-between gap-3 shrink-0">
          <div className="flex items-center gap-2.5 min-w-0">
            <h1 className="text-[13px] font-semibold text-ink truncate">{viewTitle}</h1>
            {stats.globalKillSwitch && (
              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-rose-500/20 border border-rose-500/40 text-rose-600 dark:text-rose-300 text-[10px] font-medium whitespace-nowrap">
                <ShieldAlert className="w-3 h-3 shrink-0" />
                {t('nav.killSwitch')}
              </span>
            )}
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <button
              onClick={() => setCommandPaletteOpen(true)}
              className="hidden md:flex items-center gap-2 w-56 px-3 py-1.5 rounded-lg bg-canvas/90 hover:bg-surface border border-line text-[11.5px] text-ink-muted hover:text-ink transition-colors"
            >
              <Search className="w-3.5 h-3.5 shrink-0" />
              <span className="flex-1 text-left truncate">{t('nav.quickJump')}</span>
              <kbd className="px-1.5 py-0.5 rounded bg-elevated border border-line font-mono text-[10px] shrink-0">
                Ctrl K
              </kbd>
            </button>

            <div className="hidden xl:flex items-center gap-2 px-2.5 py-1 rounded-lg bg-surface border border-line font-mono text-[11px] tabular-nums">
              <span className="text-sky-600 dark:text-sky-400">↓ {formatBps(stats.totalRxBps)}</span>
              <span className="text-line-strong">|</span>
              <span className="text-emerald-600 dark:text-emerald-400">↑ {formatBps(stats.totalTxBps)}</span>
            </div>

            <LangToggleButton />

            <button
              type="button"
              onClick={toggleUIMode}
              className="h-8 px-3 rounded-xl bg-sky-500/15 hover:bg-sky-500/25 border border-sky-500/30 text-[12px] font-medium text-sky-600 dark:text-sky-300 inline-flex items-center gap-1.5 whitespace-nowrap"
              title={t('mode.simpleTooltip')}
            >
              <Sparkles className="w-3.5 h-3.5 shrink-0" />
              {t('mode.simple')}
            </button>

            <button
              type="button"
              onClick={toggleTheme}
              title={theme === 'dark' ? t('theme.toLight') : t('theme.toDark')}
              className="lg:hidden h-8 w-8 rounded-xl bg-elevated border border-line text-ink-secondary flex items-center justify-center shrink-0"
            >
              {theme === 'dark' ? <Sun className="w-3.5 h-3.5 text-amber-400" /> : <Moon className="w-3.5 h-3.5 text-sky-500" />}
            </button>
          </div>
        </header>

        <main className="flex-1 flex flex-col min-h-0 overflow-hidden relative">
          {activeView === 'channels' && <ChannelsView />}
          {activeView === 'windows' && <WindowsView />}
          {activeView === 'apps' && <AppRegistryView />}
          {activeView === 'extensions' && <ExtensionsHubView />}
          {activeView === 'topology' && <TopologyView />}
          {activeExtension && <ExtensionPanelView extension={activeExtension} />}
        </main>

        {/* Mobile Bottom Navigation Bar in Expert Mode */}
        <nav className="lg:hidden shrink-0 bg-sidebar/95 glass-surface border-t border-line px-2 pt-1.5 pb-safe">
          <div className="grid grid-cols-5 gap-1 pb-1">
            {navItems.map((item) => {
              const active = activeView === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setActiveView(item.id)}
                  className={`py-1.5 rounded-xl flex flex-col items-center justify-center gap-0.5 text-[10.5px] font-medium transition-colors ${
                    active ? 'bg-sky-500/15 text-sky-500 dark:text-sky-400' : 'text-ink-muted'
                  }`}
                >
                  {item.icon}
                  <span className="truncate max-w-full">{item.shortLabel}</span>
                </button>
              );
            })}
          </div>
        </nav>
      </div>

      <ChannelDrawer />
      <RemoteAuthModal />
      <RemoteDesktopModal />
      <RemoteShellModal />
      <CommandPalette />
      <ToastContainer />
    </div>
  );
};

export const App: React.FC = () => {
  return (
    <LangProvider>
      <RelayProvider>
        <MasterShell />
      </RelayProvider>
    </LangProvider>
  );
};

export default App;
