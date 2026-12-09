import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';

export type Lang = 'en' | 'zh';

export const LANG_STORAGE_KEY = 'relaymesh_lang';

export const MANAGED_CLOUD_URL = 'https://boring-moke.github.io/RelayMesh/#pricing';
export const SELF_HOST_SKILL_URL =
  'https://github.com/boring-moke/RelayMesh/tree/main/skills/relaymesh-operator';

const en = {
  // Common / Header
  'lang.toggleTooltip': 'Switch language (EN / 中文)',
  'theme.toLight': 'Switch to Light Mode',
  'theme.toDark': 'Switch to Dark Mode',
  'mode.expert': 'Expert',
  'mode.expertTooltip': 'Switch to Expert Mode for advanced settings, OS service & live logs',
  'mode.simple': 'Simple',
  'mode.simpleTooltip': 'Return to Simple Mode',
  'mode.nodeExpertBadge': 'Node Expert',

  // Expert Nav Tabs & Footer
  'nav.aria': 'Expert Navigation',
  'nav.overview': 'Overview',
  'nav.overview.short': 'Home',
  'nav.apps': 'Permissions',
  'nav.apps.short': 'Access',
  'nav.config': 'Config',
  'nav.config.short': 'Config',
  'nav.service': 'Service',
  'nav.service.short': 'Daemon',
  'nav.logs': 'Live Logs',
  'nav.logs.short': 'Logs',
  'footer.mode': 'RelayMesh Node v{version} · Expert Mode',
  'footer.osService': 'OS Service Running · {name}',
  'footer.standalone': 'Standalone Daemon Running · PID {pid}',
  'footer.ready': 'Ready · Ctrl+1~5 to switch tabs',

  // Action Toasts (App.tsx)
  'toast.readLogsFail': 'Failed to read background service logs',
  'toast.connecting': 'Establishing encrypted connection',
  'toast.connectFail': 'Connection failed',
  'toast.disconnected': 'Disconnected from relay',
  'toast.disconnectFail': 'Disconnect failed',
  'toast.reconnecting': 'Reconnecting to relay',
  'toast.reconnectFail': 'Reconnect failed',
  'toast.savedAndConnected': 'Config saved & connected',
  'toast.saved': 'Configuration saved',
  'toast.saveFail': 'Failed to save configuration',
  'toast.imported': 'Connection profile imported',
  'toast.importFail': 'Import failed',
  'toast.serviceRefreshed': 'Background service status refreshed',
  'toast.refreshFail': 'Refresh failed',
  'toast.serviceInstalledRunning': 'OS service registered & started',
  'toast.serviceInstalled': 'OS service registered',
  'toast.serviceInstallFail': 'Failed to register OS service',
  'toast.serviceUninstalled': 'OS service uninstalled',
  'toast.uninstallFail': 'Uninstall failed',
  'toast.serviceStarted': 'Background service started',
  'toast.startFail': 'Start failed',
  'toast.serviceStopped': 'Background service stopped',
  'toast.stopFail': 'Stop failed',
  'toast.autoStartOn': 'Auto-start on login enabled',
  'toast.autoStartOff': 'Auto-start on login disabled',
  'toast.updateFail': 'Update failed',
  'toast.standaloneStarted': 'Standalone background daemon started',
  'toast.standaloneStopped': 'Standalone background daemon stopped',
  'toast.policyAllowed': 'Feature access granted',
  'toast.policyRevoked': 'Access revoked & active sessions severed',
  'toast.policyLive': '{appId} · Applied immediately',
  'toast.policyFail': 'Failed to update permission',
  'toast.codeRegenerated': 'Device code regenerated',
  'toast.codeFail': 'Failed to regenerate device code',
  'toast.passcodeRotated': 'Dynamic passcode rotated',
  'toast.passcodeFail': 'Failed to rotate passcode',
  'toast.policyUpdated': 'Passcode rotation policy updated',
  'toast.policyUpdateFail': 'Failed to update rotation policy',
  'toast.allRemoteKilled': 'All active remote control sessions safely severed',
  'toast.killRemoteFail': 'Failed to sever remote sessions',

  // SimpleNodeView — Emergency Kill Switch Banner
  'node.kill.active': 'Remote control active ({count} encrypted session)',
  'node.kill.activePlural': 'Remote control active ({count} encrypted sessions)',
  'node.kill.sub': 'Revoke a toggle below or click Emergency Cut to immediately sever all sessions',
  'node.kill.btn': 'Emergency Cut',

  // SimpleNodeView — Screen-1 Zero-Confusion Onboarding Card
  'onboard.badge': 'Quick Start · 3 Ways to Pair This Device',
  'onboard.title': 'Connect This Node to RelayMesh',
  'onboard.subtitle': 'Choose how you want to connect this device to a zero-trust encrypted relay.',
  'onboard.path1.title': 'Connect via relaymesh:// Link or Credentials',
  'onboard.path1.desc': 'Paste an invite link from RelayMesh Master or enter your relay details below.',
  'onboard.path1.cta': 'Setup Below',
  'onboard.path2.title': '10-Sec Zero-VPS Managed Cloud',
  'onboard.path2.desc': 'Early Access & Free Trial. Zero server maintenance with strict TLS 1.3.',
  'onboard.path2.cta': 'Get Early Access',
  'onboard.path3.title': '60-Sec Self-Host or AI Auto-Deploy Skill',
  'onboard.path3.desc': 'Deploy your own relay in 60s or let your AI agent run the official deploy skill.',
  'onboard.path3.cta': 'View Deploy Skill',

  // SimpleNodeView — Connection Hero Card
  'node.hero.online': 'Node Online · Ready',
  'node.hero.connecting': 'Connecting Securely...',
  'node.hero.offline': 'Not Connected',
  'node.hero.defaultName': 'Local Node',
  'node.hero.daemonBadge': 'Background Guard Active',
  'node.hero.disconnectBtn': 'Disconnect Node',
  'node.hero.connectBtn': 'Connect Online',
  'node.hero.daemonHint': 'Independent background daemon is running — closing this window will not disconnect.',

  // SimpleNodeView — 9-Digit Device Code & 8-Char Dynamic Passcode
  'node.identity.title': 'Device Code & Dynamic Passcode',
  'node.identity.badge': 'E2E Encrypted Auth',
  'node.code.label': 'Device Code (Permanent)',
  'node.code.copyLabel': 'device code',
  'node.code.copyTip': 'Copy device code',
  'node.code.confirmReset': 'Confirm Reset',
  'node.code.resetTip': 'Manually generate a new permanent device code',
  'node.code.hint': 'Permanently bound to this device; reset anytime from the top-right icon.',
  'node.pass.label': 'Dynamic Passcode (8-Char)',
  'node.pass.copyLabel': 'dynamic passcode',
  'node.pass.hideTip': 'Hide passcode',
  'node.pass.showTip': 'Show passcode',
  'node.pass.copyTip': 'Copy dynamic passcode',
  'node.pass.rotateTip': 'Rotate dynamic passcode now',
  'node.pass.notRunning': 'Service Offline',
  'node.pass.waitOnline': 'Auto-generated once online',
  'node.pass.autoPending': 'Auto-generated on connect',
  'node.pass.rotatingSoon': 'Rotating shortly...',
  'node.pass.countdownHours': 'Rotates in {h}h {m}m',
  'node.pass.countdownMins': 'Rotates in {m}:{s}',
  'node.policy.label': 'Mandatory Rotation Policy (No Static Passwords)',
  'node.policy.after_session': 'Rotate immediately after each session',
  'node.policy.15m': 'Rotate every 15 minutes',
  'node.policy.1h': 'Rotate every 1 hour (Recommended)',
  'node.policy.6h': 'Rotate every 6 hours',
  'node.policy.24h': 'Rotate every 24 hours',

  // SimpleNodeView — Quick Setup & Manual Connect (with pinnedSha256)
  'node.setup.title': 'Relay Connection Setup',
  'node.setup.currentRelay': 'Current relay: {addr}',
  'node.setup.emptyHint': 'Paste a relaymesh://connect?... link or enter credentials manually',
  'node.setup.method1Label': 'Option 1: Paste relaymesh:// Invite Link (Fastest)',
  'node.setup.linkPlaceholder': 'Paste relaymesh://connect?... link',
  'node.setup.importBtn': 'Import & Connect',
  'node.setup.orManual': 'or enter credentials manually',
  'node.setup.addrLabel': 'Relay Server Address',
  'node.setup.addrPlaceholder': 'e.g. relay.example.com:33000',
  'node.setup.tokenLabel': 'Cluster Access Token',
  'node.setup.tokenPlaceholder': 'Cluster access token (zero anonymous login)',
  'node.setup.pinLabel': 'TLS Certificate SHA-256 Fingerprint',
  'node.setup.pinBadge': 'Recommended for self-signed relays',
  'node.setup.pinPlaceholder': '64-char hex SHA-256 fingerprint (auto-filled from link)',
  'node.setup.saveConnect': 'Save & Connect',
  'node.setup.toastNeedConfig': 'Please paste an invite link or enter relay credentials first',
  'node.setup.toastNeedAddr': 'Please enter the relay server address',
  'node.setup.toastNeedToken': 'Access token is required (anonymous login disabled)',
  'node.setup.toastParsedLink': 'Parsed relaymesh:// link into form fields',

  // SimpleNodeView — Default-Deny Local Feature Permissions
  'node.perm.title': 'Local Remote Permissions (Default-Deny)',
  'node.perm.subtitle':
    'All remote connections require the Device Code & Dynamic Passcode above. Toggling off immediately severs live sessions.',
  'node.perm.highRiskBadge': 'Dual-Key Protected',
  'node.perm.allowedDesktop': 'Allowed · Live screen, IME, clipboard & audio sync',
  'node.perm.allowedOther': 'Allowed · Requires device code & dynamic passcode',
  'node.perm.denied': 'Denied (default-deny · toggling off severs active sessions)',
  'node.perm.toggleAria': 'Toggle {name}',
  'node.perm.mobileShareActive': 'Screen Sharing Active (Tap to Stop)',
  'node.perm.mobileShareEnable': 'Enable Device Screen Sharing Permission',
  'node.perm.mobileShareReqToast': 'Requested OS screen sharing permission',
  'node.perm.mobileShareStopToast': 'Stopped screen sharing',
  'node.perm.mobileShareFailToast': 'Failed to toggle screen sharing',
  'common.copied': 'Copied {label}',
} as const;

type NodeDictKey = keyof typeof en;

const zh: Record<NodeDictKey, string> = {
  // Common / Header
  'lang.toggleTooltip': '切换语言 (EN / 中文)',
  'theme.toLight': '切换浅色主题',
  'theme.toDark': '切换深色主题',
  'mode.expert': '专家模式',
  'mode.expertTooltip': '切换至专家模式查看高级配置、系统服务注册与实时日志',
  'mode.simple': '返回极简',
  'mode.simpleTooltip': '返回极简模式',
  'mode.nodeExpertBadge': 'Node 专家',

  // Expert Nav Tabs & Footer
  'nav.aria': '专家导航',
  'nav.overview': '运行总览',
  'nav.overview.short': '总览',
  'nav.apps': '应用授权',
  'nav.apps.short': '授权',
  'nav.config': '专业配置',
  'nav.config.short': '配置',
  'nav.service': '后台服务',
  'nav.service.short': '服务',
  'nav.logs': '实时日志',
  'nav.logs.short': '日志',
  'footer.mode': 'RelayMesh Node v{version} · 专家模式',
  'footer.osService': '系统服务运行中 · {name}',
  'footer.standalone': '独立后台运行中 · PID {pid}',
  'footer.ready': '就绪 · Ctrl+1~5 切换',

  // Action Toasts (App.tsx)
  'toast.readLogsFail': '读取后台服务日志失败',
  'toast.connecting': '正在建立加密连接',
  'toast.connectFail': '连接失败',
  'toast.disconnected': '已断开连接',
  'toast.disconnectFail': '断开失败',
  'toast.reconnecting': '已重新发起连接',
  'toast.reconnectFail': '重新连接失败',
  'toast.savedAndConnected': '已保存配置并连接',
  'toast.saved': '配置已保存',
  'toast.saveFail': '保存配置失败',
  'toast.imported': '已导入连接配置',
  'toast.importFail': '导入失败',
  'toast.serviceRefreshed': '后台状态已刷新',
  'toast.refreshFail': '刷新失败',
  'toast.serviceInstalledRunning': '系统服务已注册并启动',
  'toast.serviceInstalled': '系统服务已注册',
  'toast.serviceInstallFail': '注册系统服务失败',
  'toast.serviceUninstalled': '已卸载系统服务',
  'toast.uninstallFail': '卸载失败',
  'toast.serviceStarted': '后台服务已启动',
  'toast.startFail': '启动失败',
  'toast.serviceStopped': '后台服务已停止',
  'toast.stopFail': '停止失败',
  'toast.autoStartOn': '已开启登录自启',
  'toast.autoStartOff': '已关闭登录自启',
  'toast.updateFail': '更新失败',
  'toast.standaloneStarted': '独立后台服务已启动',
  'toast.standaloneStopped': '独立后台服务已停止',
  'toast.policyAllowed': '已授权接入',
  'toast.policyRevoked': '已撤回授权并安全切断活跃连接',
  'toast.policyLive': '{appId} · 实时生效',
  'toast.policyFail': '更新授权失败',
  'toast.codeRegenerated': '专属设备码已手动更新',
  'toast.codeFail': '更新设备码失败',
  'toast.passcodeRotated': '动态连接密钥已强制刷新',
  'toast.passcodeFail': '刷新密钥失败',
  'toast.policyUpdated': '密钥强制刷新策略已生效',
  'toast.policyUpdateFail': '更新刷新策略失败',
  'toast.allRemoteKilled': '已安全切断所有活跃远程控制会话',
  'toast.killRemoteFail': '切断会话失败',

  // SimpleNodeView — Emergency Kill Switch Banner
  'node.kill.active': '当前正被远程控制（{count} 路加密会话）',
  'node.kill.activePlural': '当前正被远程控制（{count} 路加密会话）',
  'node.kill.sub': '关闭下方授权或点击右侧按钮可立即安全切断链路',
  'node.kill.btn': '紧急切断',

  // SimpleNodeView — Screen-1 Zero-Confusion Onboarding Card
  'onboard.badge': '快速上手 · 3 种配对方式',
  'onboard.title': '将本机接入 RelayMesh',
  'onboard.subtitle': '选择接入方式，将当前设备安全挂载至零信任加密中继网络。',
  'onboard.path1.title': '通过 relaymesh:// 链接或中继凭证接入',
  'onboard.path1.desc': '直接粘贴总控端生成的加密加入链接，或在下方填写中继地址、密钥与证书指纹。',
  'onboard.path1.cta': '立即填写配置',
  'onboard.path2.title': '10 秒零 VPS 托管云中继（抢先体验 / 免费试用）',
  'onboard.path2.desc': '免部署服务器，开箱即享全球 TLS 1.3 加密中继与快速配对。',
  'onboard.path2.cta': '获取免费试用',
  'onboard.path3.title': '60 秒自建部署 / AI 自动部署 Skill',
  'onboard.path3.desc': '在自有 VPS 60 秒自托管中继，或让 AI Agent 自动运行官方部署 Skill。',
  'onboard.path3.cta': '查看部署指南',

  // SimpleNodeView — Connection Hero Card
  'node.hero.online': '节点已在线 · 安全待命',
  'node.hero.connecting': '正在安全接入...',
  'node.hero.offline': '未连接',
  'node.hero.defaultName': '本机节点',
  'node.hero.daemonBadge': '后台守护中',
  'node.hero.disconnectBtn': '断开节点连接',
  'node.hero.connectBtn': '一键上线接入',
  'node.hero.daemonHint': '独立后台服务运行中，关闭当前窗口不会断开连接',

  // SimpleNodeView — 9-Digit Device Code & 8-Char Dynamic Passcode
  'node.identity.title': '本机远程识别码与动态密钥',
  'node.identity.badge': '端到端加密校验',
  'node.code.label': '专属设备码（永久）',
  'node.code.copyLabel': '专属设备码',
  'node.code.copyTip': '复制设备码',
  'node.code.confirmReset': '确认更换',
  'node.code.resetTip': '手动更换新的专属设备码',
  'node.code.hint': '永久绑定本机，可随时点击右上角手动更新',
  'node.pass.label': '动态连接密钥（8 位）',
  'node.pass.copyLabel': '动态连接密钥',
  'node.pass.hideTip': '隐藏密钥',
  'node.pass.showTip': '显示密钥',
  'node.pass.copyTip': '复制动态连接密钥',
  'node.pass.rotateTip': '立即刷新动态密钥',
  'node.pass.notRunning': '未启动服务',
  'node.pass.waitOnline': '上线后自动随机生成',
  'node.pass.autoPending': '连接后自动生成',
  'node.pass.rotatingSoon': '即将自动刷新',
  'node.pass.countdownHours': '{h}h {m}m 后强制刷新',
  'node.pass.countdownMins': '{m}:{s} 后强制刷新',
  'node.policy.label': '密钥强制刷新策略（禁止永久密码）',
  'node.policy.after_session': '每次断开连接后立即刷新',
  'node.policy.15m': '每 15 分钟强制刷新',
  'node.policy.1h': '每 1 小时强制刷新（推荐）',
  'node.policy.6h': '每 6 小时强制刷新',
  'node.policy.24h': '每 24 小时强制刷新',

  // SimpleNodeView — Quick Setup & Manual Connect (with pinnedSha256)
  'node.setup.title': '快捷连接配置',
  'node.setup.currentRelay': '当前中继：{addr}',
  'node.setup.emptyHint': '粘贴主控端加入链接即可自动完成配置，或手动填写',
  'node.setup.method1Label': '方式一：粘贴主控端「加入链接」（最简单）',
  'node.setup.linkPlaceholder': '粘贴 relaymesh://connect?... 链接',
  'node.setup.importBtn': '导入并连接',
  'node.setup.orManual': '或手动填写连接信息',
  'node.setup.addrLabel': '中继服务器地址',
  'node.setup.addrPlaceholder': '例如 relay.example.com:33000',
  'node.setup.tokenLabel': '集群访问密钥',
  'node.setup.tokenPlaceholder': '输入集群访问密钥（禁止匿名登录）',
  'node.setup.pinLabel': 'TLS 证书 SHA-256 指纹',
  'node.setup.pinBadge': '自签名中继推荐/必填',
  'node.setup.pinPlaceholder': '64 位十六进制 SHA-256 指纹（粘贴链接时自动填充）',
  'node.setup.saveConnect': '保存并连接',
  'node.setup.toastNeedConfig': '请先粘贴加入链接或填写中继服务器',
  'node.setup.toastNeedAddr': '请填写中继服务器地址',
  'node.setup.toastNeedToken': '请填写访问密钥（禁止匿名登录）',
  'node.setup.toastParsedLink': '已自动解析 relaymesh:// 连接信息',

  // SimpleNodeView — Default-Deny Local Feature Permissions
  'node.perm.title': '本机远程功能授权（默认拒绝）',
  'node.perm.subtitle':
    '连接时必须核对上方设备码与动态密钥；关闭开关将立即安全切断当前活跃远程连接',
  'node.perm.highRiskBadge': '密钥双重校验',
  'node.perm.allowedDesktop': '已允许 · 支持输入法、剪贴板与声音同步',
  'node.perm.allowedOther': '已允许总控端凭密钥接入',
  'node.perm.denied': '已拒绝（默认关闭 · 撤回授权将立即断开活跃连接）',
  'node.perm.toggleAria': '切换 {name}',
  'node.perm.mobileShareActive': '手机屏幕共享推流中（点击停止）',
  'node.perm.mobileShareEnable': '开启本机屏幕共享授权',
  'node.perm.mobileShareReqToast': '已请求系统屏幕共享权限',
  'node.perm.mobileShareStopToast': '已停止屏幕共享',
  'node.perm.mobileShareFailToast': '切换屏幕共享失败',
  'common.copied': '已复制{label}',
};

const DICTS: Record<Lang, Record<NodeDictKey, string>> = { en, zh };

export type TranslateKey = NodeDictKey;

export function detectInitialLang(): Lang {
  try {
    const saved = localStorage.getItem(LANG_STORAGE_KEY);
    if (saved === 'en' || saved === 'zh') return saved;
  } catch {
    // ignore storage errors
  }
  if (typeof navigator !== 'undefined' && navigator.language) {
    return navigator.language.toLowerCase().startsWith('zh') ? 'zh' : 'en';
  }
  return 'en';
}

let activeLangSnapshot: Lang = detectInitialLang();

export function getCurrentLang(): Lang {
  return activeLangSnapshot;
}

export function translate(
  lang: Lang,
  key: TranslateKey,
  vars?: Record<string, string | number>,
): string {
  let text = DICTS[lang]?.[key] ?? DICTS.en[key] ?? key;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      text = text.replaceAll(`{${k}}`, String(v));
    }
  }
  return text;
}

const BUILTIN_APP_NAMES: Record<string, { en: string; zh: string }> = {
  'exit-proxy': { en: 'Exit Proxy', zh: '网络代理出口' },
  'builtin-browser': { en: 'Isolated Browser Channel', zh: '隔离浏览器通道' },
  'builtin-remote-desktop': { en: 'Remote Desktop', zh: '内置远程桌面控制' },
  'builtin-remote-shell': { en: 'Remote Shell', zh: '内置远程命令行控制' },
};

export function localizeAppName(app: { id: string; name: string }, lang: Lang): string {
  const builtin = BUILTIN_APP_NAMES[app.id];
  return builtin ? builtin[lang] : app.name;
}

export function openExternalUrl(url: string): void {
  const rt = (window as unknown as { runtime?: { BrowserOpenURL?: (u: string) => void } }).runtime;
  if (rt && typeof rt.BrowserOpenURL === 'function') {
    rt.BrowserOpenURL(url);
    return;
  }
  window.open(url, '_blank', 'noopener,noreferrer');
}

export interface LangContextValue {
  lang: Lang;
  setLang: (next: Lang) => void;
  toggleLang: () => void;
  t: (key: TranslateKey, vars?: Record<string, string | number>) => string;
}

const defaultCtxValue: LangContextValue = {
  lang: activeLangSnapshot,
  setLang: () => {},
  toggleLang: () => {},
  t: (key, vars) => translate(activeLangSnapshot, key, vars),
};

const LangContext = createContext<LangContextValue>(defaultCtxValue);

export const LangProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [lang, setLangState] = useState<Lang>(detectInitialLang);

  const setLang = useCallback((next: Lang) => {
    activeLangSnapshot = next;
    setLangState(next);
    try {
      localStorage.setItem(LANG_STORAGE_KEY, next);
    } catch {
      // ignore storage errors
    }
  }, []);

  const toggleLang = useCallback(() => {
    setLangState((prev) => {
      const next: Lang = prev === 'en' ? 'zh' : 'en';
      activeLangSnapshot = next;
      try {
        localStorage.setItem(LANG_STORAGE_KEY, next);
      } catch {
        // ignore storage errors
      }
      return next;
    });
  }, []);

  useEffect(() => {
    activeLangSnapshot = lang;
    if (typeof document !== 'undefined') {
      document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
    }
  }, [lang]);

  const t = useCallback(
    (key: TranslateKey, vars?: Record<string, string | number>) => translate(lang, key, vars),
    [lang],
  );

  const value = useMemo<LangContextValue>(
    () => ({ lang, setLang, toggleLang, t }),
    [lang, setLang, toggleLang, t],
  );

  return React.createElement(LangContext.Provider, { value }, children);
};

export function useLang(): LangContextValue {
  return useContext(LangContext);
}
