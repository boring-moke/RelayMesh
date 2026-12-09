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
  'mode.expertTooltip': 'Switch to Expert Mode for advanced routing, diagnostics, ports & plugins',
  'mode.simple': 'Simple',
  'mode.simpleTooltip': 'Return to Simple Mode',
  'mode.expertBadge': 'Expert',
  'common.cancel': 'Cancel',
  'common.close': 'Close',
  'common.copied': 'Copied {label}',

  // Expert Sidebar & Nav
  'nav.console': 'Expert Console',
  'nav.channels': 'Control Console',
  'nav.channels.short': 'Nodes',
  'nav.apps': 'Apps & Plugins',
  'nav.apps.short': 'Apps',
  'nav.windows': 'Windows & Instances',
  'nav.windows.short': 'Windows',
  'nav.extensions': 'Extensions Hub',
  'nav.extensions.short': 'Plugins',
  'nav.topology': 'Relay Topology',
  'nav.topology.short': 'Topology',
  'nav.installedModules': 'Extension Panels',
  'nav.relayStatus': 'Relay',
  'nav.connected': 'Connected',
  'nav.disconnected': 'Disconnected',
  'nav.unifiedGateway': 'Unified Gateway',
  'nav.commandPalette': 'Command Palette',
  'nav.quickJump': 'Quick jump to node...',
  'nav.killSwitch': 'Global Kill Switch',

  // Simple Master View — Hero & Tabs
  'master.hero.connected': 'Relay Connected',
  'master.hero.disconnected': 'Relay Not Connected',
  'master.hero.tlsBadge': 'TLS 1.3 Encrypted',
  'master.hero.connectedSub': '{addr} · {count} online',
  'master.hero.disconnectedSub': 'Connect to your RelayMesh server to control remote devices securely',
  'master.action.remoteByCode': 'Remote by Code',
  'master.action.remoteByCodeTip': 'Connect directly with a 9-digit device code & dynamic passcode',
  'master.action.switchRelay': 'Switch Relay',
  'master.action.connectRelay': 'Connect Relay',
  'master.action.addNode': 'Add Node',
  'master.tab.devices': 'Devices ({online}/{total})',
  'master.tab.apps': 'App Services ({count})',
  'master.tab.devicesMobile': 'Devices',
  'master.tab.appsMobile': 'Apps',
  'master.searchPlaceholder': 'Search device name, code, or IP...',
  'master.syncCatalog': 'Sync to Devices',
  'master.managePlugins': 'Manage Plugins',
  'master.toast.proxyLabel': 'proxy address',
  'master.toast.proxyAllocFail': 'Failed to allocate proxy port',
  'master.toast.appEnabled': '{name} enabled',
  'master.toast.appDisabled': '{name} disabled',
  'master.toast.appToggleFail': 'Failed to update app status',
  'master.toast.catalogSynced': 'App catalog synced to all devices',
  'master.toast.syncFail': 'Sync failed',

  // Screen-1 Zero-Confusion Onboarding Card
  'onboard.badge': 'Quick Start · 3 Ways to Connect',
  'onboard.title': 'Get Started with RelayMesh',
  'onboard.subtitle': 'Choose how you want to connect your private zero-trust relay network.',
  'onboard.path1.title': 'Connect via relaymesh:// Link or Credentials',
  'onboard.path1.desc': 'Already have a relay server or invite link? Paste it to connect in one click.',
  'onboard.path1.cta': 'Connect Now',
  'onboard.path2.title': '10-Sec Zero-VPS Managed Cloud',
  'onboard.path2.desc': 'No server setup required. Early Access & Free Trial with TLS 1.3 out of the box.',
  'onboard.path2.cta': 'Get Early Access',
  'onboard.path3.title': '60-Sec Self-Host or AI Auto-Deploy Skill',
  'onboard.path3.desc': 'Deploy on your own VPS in 60 seconds with one command or let your AI agent run the skill.',
  'onboard.path3.cta': 'View Deploy Skill',

  // Connected Empty State & Device Cards
  'master.empty.connectedTitle': 'No remote devices paired yet',
  'master.empty.connectedDesc':
    'Open RelayMesh Node on any Windows, macOS, Linux, Android, or iPhone device and scan the QR code or paste the invite link.',
  'master.empty.getInvite': 'Show QR & Invite Link',
  'master.node.online': 'Online',
  'master.node.offline': 'Offline',
  'master.node.codePrefix': 'Code',
  'master.node.remoteDesktop': 'Remote Desktop',
  'master.node.remoteDesktopTip': 'Open encrypted remote desktop with dynamic passcode',
  'master.node.remoteDesktopDeniedTip': 'Enable Remote Desktop consent on the remote RelayMesh Node',
  'master.node.remoteShell': 'Remote Shell',
  'master.node.remoteShellTip': 'Open encrypted remote shell with dynamic passcode',
  'master.node.remoteShellDeniedTip': 'Enable Remote Shell consent on the remote RelayMesh Node',
  'master.node.browser': 'Isolated Browser',
  'master.node.copyProxy': 'Copy Proxy',
  'master.node.consentHint': 'Enable Remote Desktop or Shell on the remote RelayMesh Node to unlock controls',
  'master.apps.builtin': 'Built-in',
  'master.apps.plugin': 'Plugin',
  'master.apps.toggleAria': 'Toggle {name}',

  // Invite Modal & QR Code
  'invite.title': 'Add New Node (Desktop / Mobile)',
  'invite.desc':
    'Scan this QR code or copy the encrypted link (includes relay address, token & TLS pin) into RelayMesh Node on Windows, macOS, Linux, Android, or iPhone.',
  'invite.qrCaption': 'Scan with RelayMesh Node mobile or copy URI below',
  'invite.copyBtn': 'Copy Encrypted Invite Link',
  'invite.copiedBtn': 'Invite Link Copied',
  'invite.copyLabel': 'invite link',
  'invite.notConnected': 'Connect to a relay server first to generate a node invite link & QR code.',
  'invite.goConnect': 'Connect Relay',
  'invite.cliHint': 'Need headless CLI / Docker deploy commands?',
  'invite.openExpert': 'Open Expert Mode',

  // RelayConnectModal
  'connect.title': 'Connect Relay Server',
  'connect.subtitle': 'TLS 1.3 Encrypted · HMAC-SHA256 Anti-Replay Auth',
  'connect.addrLabel': 'Relay Address (or paste relaymesh:// link)',
  'connect.addrPlaceholder': 'e.g. relay.example.com:33000',
  'connect.tokenLabel': 'Cluster Access Token',
  'connect.tokenPlaceholder': 'Enter cluster control token (zero anonymous access)',
  'connect.pinLabel': 'TLS Certificate SHA-256 Fingerprint',
  'connect.pinBadge': 'Recommended for self-signed relays',
  'connect.pinPlaceholder': '64-char hex SHA-256 fingerprint (leave empty for public CA)',
  'connect.pinHint': 'Auto-filled when pasting a relaymesh://connect?... link.',
  'connect.advancedToggle': 'Advanced Port Routing (Split Control Port)',
  'connect.singlePort': 'Single-port TLS multiplexing (Data & Control share one port)',
  'connect.controlAddrLabel': 'Dedicated Control Plane Address',
  'connect.controlAddrPlaceholder': 'e.g. relay.example.com:33001',
  'connect.securityNote': 'Strict TLS 1.3 & anti-replay HMAC enforced; weak ciphers and anonymous auth disabled.',
  'connect.submit': 'Save & Connect',
  'connect.toast.parsed': 'Parsed relaymesh:// connection link',
  'connect.toast.missingAddr': 'Please enter the relay server address',
  'connect.toast.missingToken': 'Access token is required (zero anonymous access enforced)',
  'connect.toast.success': 'Connected to relay server',
  'connect.toast.fail': 'Failed to connect relay',

  // RemoteAuthModal
  'auth.titleNode': 'Secure Connect · {name}',
  'auth.titleCode': 'Remote Control by Device Code',
  'auth.subtitle': 'E2E HMAC-SHA256 challenge · Passcode never transmitted in plaintext',
  'auth.desktop': 'Remote Desktop',
  'auth.shell': 'Remote Shell',
  'auth.deviceCodeLabel': 'Permanent 9-Digit Device Code',
  'auth.deviceCodePlaceholder': 'e.g. 482 917 365',
  'auth.passcodeLabel': '8-Char Dynamic Passcode (shown on remote RelayMesh Node)',
  'auth.passcodePlaceholder': 'Enter 8-char dynamic passcode...',
  'auth.passcodeToggleAria': 'Show or hide passcode',
  'auth.lockoutHint': '5 consecutive wrong attempts force passcode rotation and a 60s lockout.',
  'auth.errCode': 'Please enter the complete 9-digit device code',
  'auth.errPass': 'Please enter the dynamic passcode shown on the remote node',
  'auth.verifying': 'Verifying passcode...',
  'auth.submitDesktop': 'Verify & Open Desktop',
  'auth.submitShell': 'Verify & Open Shell',

  // RemoteDesktopModal
  'rd.status.connected': 'Connected',
  'rd.status.connecting': 'Connecting...',
  'rd.status.revoked': 'Safely Revoked',
  'rd.status.disconnected': 'Disconnected',
  'rd.audio.on': 'Audio On',
  'rd.audio.off': 'Audio',
  'rd.audio.onTip': 'Mute remote system audio',
  'rd.audio.offTip': 'Enable real-time remote system audio sync',
  'rd.audio.volumeTip': 'Volume',
  'rd.audio.unsupported': 'Web Audio playback is not supported on this device',
  'rd.audio.enabledToast': 'Remote system audio sync enabled',
  'rd.audio.noticeToast': 'Audio Sync Notice',
  'rd.clip.label': 'Clipboard',
  'rd.clip.toggleTip': 'Toggle bidirectional clipboard sharing',
  'rd.clip.paste': 'Paste',
  'rd.clip.pasteTip': 'Paste local clipboard to remote cursor',
  'rd.clip.syncedRemote': 'Remote clipboard synced',
  'rd.clip.pastedRemote': 'Pasted to remote',
  'rd.clip.pushedRemote': 'Pushed to remote clipboard',
  'rd.clip.sharedAndPasted': 'Shared clipboard & pasted',
  'rd.clip.empty': 'Local clipboard is empty',
  'rd.clip.useInputHint': 'Paste text in the bottom bar to send',
  'rd.clip.permHint': 'Clipboard permission denied; press Ctrl+V in the bottom bar',
  'rd.clip.onToast': 'Bidirectional clipboard sync enabled',
  'rd.clip.offToast': 'Bidirectional clipboard sync paused',
  'rd.touch.trackpad': 'Trackpad',
  'rd.touch.direct': 'Direct',
  'rd.touch.toggleTip': 'Switch touch mode: Direct Tap / Precision Trackpad',
  'rd.hotkeysTip': 'Quick Hotkeys Bar',
  'rd.qualityTip': 'Video Quality',
  'rd.quality.low': 'Saver',
  'rd.quality.standard': 'Balanced',
  'rd.quality.hd': 'HD',
  'rd.fpsTip': 'Frame Rate',
  'rd.fps.auto': 'Auto (12 FPS)',
  'rd.fps.balanced': 'Balanced (8 FPS)',
  'rd.fps.saver': 'Saver (5 FPS)',
  'rd.fps.low': 'Low (2 FPS)',
  'rd.refreshTip': 'Refresh Frame',
  'rd.rdpBtn': 'System RDP',
  'rd.fullscreenTip': 'Toggle Fullscreen',
  'rd.disconnectTip': 'Disconnect',
  'rd.revokedTitle': 'Remote Session Safely Revoked',
  'rd.revokedDefault': 'Remote node revoked access consent; session safely terminated.',
  'rd.revokedToast': 'Remote Session Terminated',
  'rd.revokedClose': 'Close Remote Window',
  'rd.connLost': 'Connection to remote desktop session lost',
  'rd.connectingTitle': 'Establishing encrypted remote desktop stream...',
  'rd.connectingSub': 'Supports native IME sync, bidirectional clipboard, live system audio & touch gestures',
  'rd.key.rightClick': 'Right Click',
  'rd.key.sharedPaste': 'Paste',
  'rd.key.backspace': 'Bksp',
  'rd.key.enter': 'Enter',
  'rd.imeBadge': 'IME Sync',
  'rd.imePlaceholder': 'Type with local IME (auto-streams Unicode on commit, or press Enter)...',
  'rd.imeSend': 'Send',

  // RemoteShellModal
  'shell.title': 'Remote Shell · {name}',
  'shell.connecting': 'Establishing encrypted remote shell ({name})...\n',
  'shell.connected': '[Connected] {shell} @ {host} ({cwd})\n',
  'shell.revokedDefault': 'Remote node revoked shell consent; session safely terminated.',
  'shell.revokedLine': '\n[Safely Revoked] {reason}\n',
  'shell.revokedToast': 'Remote Shell Terminated',
  'shell.errorLine': '[Error] {msg}\n',
  'shell.exitLine': '\n[Shell exited, code = {code}]\n',
  'shell.copied': 'Terminal output copied',
  'shell.copyTip': 'Copy Output',
  'shell.clearTip': 'Clear Output',
  'shell.prevCmd': '↑ Prev',
  'shell.nextCmd': '↓ Next',
  'shell.placeholder': 'Enter command and press Enter...',
  'shell.disconnectedPlaceholder': 'Session disconnected',
  'shell.run': 'Run',
} as const;

type MasterDictKey = keyof typeof en;

const zh: Record<MasterDictKey, string> = {
  // Common / Header
  'lang.toggleTooltip': '切换语言 (EN / 中文)',
  'theme.toLight': '切换浅色模式',
  'theme.toDark': '切换深色模式',
  'mode.expert': '专家模式',
  'mode.expertTooltip': '切换至专家模式以使用高级网络、诊断、端口与插件配置',
  'mode.simple': '返回极简',
  'mode.simpleTooltip': '返回极简模式',
  'mode.expertBadge': '专家模式',
  'common.cancel': '取消',
  'common.close': '关闭',
  'common.copied': '已复制{label}',

  // Expert Sidebar & Nav
  'nav.console': '专家控制台',
  'nav.channels': '通道总控台',
  'nav.channels.short': '通道',
  'nav.apps': '多应用与插件',
  'nav.apps.short': '应用',
  'nav.windows': '窗口与实例',
  'nav.windows.short': '窗口',
  'nav.extensions': '功能扩展平台',
  'nav.extensions.short': '扩展',
  'nav.topology': '中继拓扑与诊断',
  'nav.topology.short': '拓扑',
  'nav.installedModules': '已接入功能模块',
  'nav.relayStatus': '中继状态',
  'nav.connected': '已连接',
  'nav.disconnected': '未连接',
  'nav.unifiedGateway': '统一网关',
  'nav.commandPalette': '命令面板',
  'nav.quickJump': '快速定位节点...',
  'nav.killSwitch': '全局熔断',

  // Simple Master View — Hero & Tabs
  'master.hero.connected': '中继已连接',
  'master.hero.disconnected': '未连接中继服务器',
  'master.hero.tlsBadge': 'TLS 1.3 加密',
  'master.hero.connectedSub': '{addr} · 在线设备 {count} 台',
  'master.hero.disconnectedSub': '输入中继服务器地址与访问密钥即可远程控制所有接入设备',
  'master.action.remoteByCode': '设备码远程',
  'master.action.remoteByCodeTip': '直接输入节点专属设备码与动态密钥发起加密远程控制',
  'master.action.switchRelay': '切换中继',
  'master.action.connectRelay': '连接中继',
  'master.action.addNode': '接入节点',
  'master.tab.devices': '设备列表 ({online}/{total})',
  'master.tab.apps': '应用服务 ({count})',
  'master.tab.devicesMobile': '我的设备',
  'master.tab.appsMobile': '应用服务',
  'master.searchPlaceholder': '搜索设备名称、设备码或 IP...',
  'master.syncCatalog': '同步到设备',
  'master.managePlugins': '管理插件',
  'master.toast.proxyLabel': '代理地址',
  'master.toast.proxyAllocFail': '分配代理端口失败',
  'master.toast.appEnabled': '{name} 已启用',
  'master.toast.appDisabled': '{name} 已停用',
  'master.toast.appToggleFail': '更新应用状态失败',
  'master.toast.catalogSynced': '已同步应用列表到全网设备',
  'master.toast.syncFail': '同步失败',

  // Screen-1 Zero-Confusion Onboarding Card
  'onboard.badge': '快速上手 · 3 种接入方式',
  'onboard.title': '开始使用 RelayMesh',
  'onboard.subtitle': '选择最适合你的零信任加密中继接入方式，最快 10 秒完成配对。',
  'onboard.path1.title': '使用 relaymesh:// 链接或中继凭证连接',
  'onboard.path1.desc': '已有中继服务器或邀请链接？直接粘贴一键连入，支持 TLS 指纹锁定。',
  'onboard.path1.cta': '立即连接中继',
  'onboard.path2.title': '10 秒零 VPS 托管云中继（抢先体验 / 免费试用）',
  'onboard.path2.desc': '免买服务器免运维，开箱即享全球 TLS 1.3 加密中继与快速配对。',
  'onboard.path2.cta': '获取免费试用',
  'onboard.path3.title': '60 秒自建部署 / AI 自动部署 Skill',
  'onboard.path3.desc': '在自有 VPS 一键自托管，或交给 AI Agent 自动执行官方部署 Skill。',
  'onboard.path3.cta': '查看部署指南',

  // Connected Empty State & Device Cards
  'master.empty.connectedTitle': '暂无已接入的远端设备',
  'master.empty.connectedDesc':
    '在电脑或手机（Windows / macOS / Linux / Android / iPhone）上打开 RelayMesh Node，扫码或粘贴加入链接即可秒连。',
  'master.empty.getInvite': '获取二维码与加入链接',
  'master.node.online': '在线',
  'master.node.offline': '离线',
  'master.node.codePrefix': '码',
  'master.node.remoteDesktop': '远程桌面',
  'master.node.remoteDesktopTip': '输入动态密钥打开加密远程桌面控制',
  'master.node.remoteDesktopDeniedTip': '需在远端 RelayMesh Node 开启远程桌面授权',
  'master.node.remoteShell': '远程终端',
  'master.node.remoteShellTip': '输入动态密钥打开加密远程终端',
  'master.node.remoteShellDeniedTip': '需在远端 RelayMesh Node 开启远程终端授权',
  'master.node.browser': '隔离浏览器',
  'master.node.copyProxy': '复制代理端口',
  'master.node.consentHint': '在远端 RelayMesh Node 打开授权开关后，此处远程控制即亮起',
  'master.apps.builtin': '内置',
  'master.apps.plugin': '插件',
  'master.apps.toggleAria': '切换 {name}',

  // Invite Modal & QR Code
  'invite.title': '接入新节点（电脑 / 手机）',
  'invite.desc':
    '使用手机扫码或复制下方加密加入链接（已含服务器地址、密钥与 TLS 指纹锁定），粘贴到远端 Windows / macOS / Linux / Android / iPhone 的 RelayMesh Node 中即可一键连接。',
  'invite.qrCaption': '使用 RelayMesh Node 扫码配对，或复制下方链接',
  'invite.copyBtn': '一键复制加入链接',
  'invite.copiedBtn': '已复制加密加入链接',
  'invite.copyLabel': '加密加入链接',
  'invite.notConnected': '请先连接中继服务器，再生成设备加入二维码与链接。',
  'invite.goConnect': '去连接中继',
  'invite.cliHint': '需要服务器 CLI / Docker 部署命令？',
  'invite.openExpert': '打开专家模式',

  // RelayConnectModal
  'connect.title': '连接中继服务器',
  'connect.subtitle': 'TLS 1.3 加密 · HMAC-SHA256 防重放鉴权',
  'connect.addrLabel': '服务器地址（可直接粘贴 relaymesh:// 链接）',
  'connect.addrPlaceholder': '例如 relay.example.com:33000',
  'connect.tokenLabel': '集群访问密钥',
  'connect.tokenPlaceholder': '输入控制密钥（禁止匿名访问）',
  'connect.pinLabel': 'TLS 证书 SHA-256 指纹锁定',
  'connect.pinBadge': '自签名中继推荐/必填',
  'connect.pinPlaceholder': '64 位十六进制 SHA-256 指纹（公网 CA 证书可留空）',
  'connect.pinHint': '粘贴 relaymesh://connect?... 链接时将自动填充此指纹。',
  'connect.advancedToggle': '高级端口设置（分离控制面端口）',
  'connect.singlePort': '单端口全 TLS 复用（数据面与控制面共用同一端口）',
  'connect.controlAddrLabel': '独立控制面地址',
  'connect.controlAddrPlaceholder': '例如 relay.example.com:33001',
  'connect.securityNote': '已启用严格 TLS 1.3 与防重放签名，禁止弱加密及匿名访问',
  'connect.submit': '保存并连接',
  'connect.toast.parsed': '已自动解析连接信息',
  'connect.toast.missingAddr': '请填写中继服务器地址',
  'connect.toast.missingToken': '控制端口已强制启用零匿名校验，请填写访问密钥',
  'connect.toast.success': '已连接中继服务器',
  'connect.toast.fail': '连接中继失败',

  // RemoteAuthModal
  'auth.titleNode': '安全连接 · {name}',
  'auth.titleCode': '通过设备码与动态密钥远程控制',
  'auth.subtitle': '端到端 HMAC-SHA256 挑战校验 · 密钥绝不经过中继明文传输',
  'auth.desktop': '远程桌面',
  'auth.shell': '远程终端',
  'auth.deviceCodeLabel': '节点专属设备码（9 位）',
  'auth.deviceCodePlaceholder': '例如 482 917 365',
  'auth.passcodeLabel': '动态连接密钥（查看远端 RelayMesh Node 界面）',
  'auth.passcodePlaceholder': '输入 8 位动态连接密钥...',
  'auth.passcodeToggleAria': '显示或隐藏密钥',
  'auth.lockoutHint': '连续输入错误 5 次将自动触发远端强制刷新密钥并锁定 60 秒。',
  'auth.errCode': '请输入完整的 9 位节点专属设备码',
  'auth.errPass': '请输入远端节点显示的动态连接密钥',
  'auth.verifying': '正在验证密钥...',
  'auth.submitDesktop': '验证并连接桌面',
  'auth.submitShell': '验证并连接终端',

  // RemoteDesktopModal
  'rd.status.connected': '已连接',
  'rd.status.connecting': '连接中...',
  'rd.status.revoked': '已安全切断',
  'rd.status.disconnected': '已断开',
  'rd.audio.on': '声音开',
  'rd.audio.off': '声音',
  'rd.audio.onTip': '关闭远端声音同步',
  'rd.audio.offTip': '开启远端系统声音实时同步',
  'rd.audio.volumeTip': '音量',
  'rd.audio.unsupported': '当前设备不支持 Web Audio 实时音频播放',
  'rd.audio.enabledToast': '已开启远端系统声音实时同步',
  'rd.audio.noticeToast': '音频同步提示',
  'rd.clip.label': '剪贴板',
  'rd.clip.toggleTip': '双向剪贴板共享开关',
  'rd.clip.paste': '远程粘贴',
  'rd.clip.pasteTip': '将本机剪贴板一键粘贴到远端光标处',
  'rd.clip.syncedRemote': '已同步远端剪贴板',
  'rd.clip.pastedRemote': '已粘贴到远端',
  'rd.clip.pushedRemote': '已推送到远端剪贴板',
  'rd.clip.sharedAndPasted': '已共享剪贴板并粘贴',
  'rd.clip.empty': '本机剪贴板为空',
  'rd.clip.useInputHint': '请在底部输入框粘贴文本发送',
  'rd.clip.permHint': '浏览器未授予剪贴板读取权限，请在底部框内直接 Ctrl+V',
  'rd.clip.onToast': '已开启双向剪贴板共享',
  'rd.clip.offToast': '已暂停双向剪贴板共享',
  'rd.touch.trackpad': '触控板',
  'rd.touch.direct': '直触',
  'rd.touch.toggleTip': '切换触控模式：直触点击 / 触控板光标',
  'rd.hotkeysTip': '快捷键栏',
  'rd.qualityTip': '画面质量',
  'rd.quality.low': '省流',
  'rd.quality.standard': '标准',
  'rd.quality.hd': '高清',
  'rd.fpsTip': '帧率',
  'rd.fps.auto': '流畅 (12 FPS)',
  'rd.fps.balanced': '均衡 (8 FPS)',
  'rd.fps.saver': '节能 (5 FPS)',
  'rd.fps.low': '极省流 (2 FPS)',
  'rd.refreshTip': '刷新画面',
  'rd.rdpBtn': '系统 RDP',
  'rd.fullscreenTip': '全屏切换',
  'rd.disconnectTip': '断开',
  'rd.revokedTitle': '远端连接已安全切断',
  'rd.revokedDefault': '远端节点已取消远程控制授权，链路已安全切断',
  'rd.revokedToast': '远程控制已安全切断',
  'rd.revokedClose': '关闭远程窗口',
  'rd.connLost': '与远端桌面会话连接中断',
  'rd.connectingTitle': '正在建立加密远程画面流...',
  'rd.connectingSub': '支持中文输入法无缝共享、双向剪贴板、系统声音实时同步与移动端触控板手势',
  'rd.key.rightClick': '右键',
  'rd.key.sharedPaste': '共享粘贴',
  'rd.key.backspace': '退格',
  'rd.key.enter': '回车',
  'rd.imeBadge': '输入法共享',
  'rd.imePlaceholder': '在此使用本机中文/英文输入法（选词后自动直传远端，或回车发送）...',
  'rd.imeSend': '发送',

  // RemoteShellModal
  'shell.title': '远程终端 · {name}',
  'shell.connecting': '正在建立加密远程终端 ({name})...\n',
  'shell.connected': '[已连接] {shell} @ {host} ({cwd})\n',
  'shell.revokedDefault': '远端节点已取消远程终端授权，会话已安全切断',
  'shell.revokedLine': '\n[安全切断] {reason}\n',
  'shell.revokedToast': '远程终端已安全切断',
  'shell.errorLine': '[错误] {msg}\n',
  'shell.exitLine': '\n[终端已退出，code = {code}]\n',
  'shell.copied': '已复制终端输出',
  'shell.copyTip': '复制输出',
  'shell.clearTip': '清空输出',
  'shell.prevCmd': '↑ 上一条',
  'shell.nextCmd': '↓ 下一条',
  'shell.placeholder': '输入命令回车执行...',
  'shell.disconnectedPlaceholder': '会话未连接',
  'shell.run': '执行',
};

const DICTS: Record<Lang, Record<MasterDictKey, string>> = { en, zh };

export type TranslateKey = MasterDictKey;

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

const BUILTIN_APP_COPY: Record<
  string,
  { en: { name: string; description: string }; zh: { name: string; description: string } }
> = {
  'exit-proxy': {
    en: {
      name: 'Exit Proxy',
      description: 'Outbound SOCKS5 / HTTP egress proxy with Anti-SSRF protection.',
    },
    zh: {
      name: '网络代理出口',
      description: '公网出口代理通道（内置 Anti-SSRF 私有网段防护）。',
    },
  },
  'builtin-browser': {
    en: {
      name: 'Isolated Browser Channel',
      description: 'Dedicated isolated browser profile routed strictly through this node.',
    },
    zh: {
      name: '隔离浏览器通道',
      description: '通过该节点独立出口路由的指纹隔离浏览器窗口。',
    },
  },
  'builtin-remote-desktop': {
    en: {
      name: 'Remote Desktop',
      description: 'Encrypted live screen, keyboard, mouse, IME, clipboard & system audio.',
    },
    zh: {
      name: '内置远程桌面控制',
      description: '加密实时桌面抓屏、键鼠、输入法、双向剪贴板与系统声音同步。',
    },
  },
  'builtin-remote-shell': {
    en: {
      name: 'Remote Shell',
      description: 'Interactive encrypted command shell stream (+ optional SSH tunnel).',
    },
    zh: {
      name: '内置远程命令行控制',
      description: '交互式加密远程命令行终端（可选本机 SSH 隧道转发）。',
    },
  },
};

export function localizeAppMeta(
  app: { id: string; name: string; description: string },
  lang: Lang,
): { name: string; description: string } {
  const builtin = BUILTIN_APP_COPY[app.id];
  if (builtin) return builtin[lang];
  return { name: app.name, description: app.description };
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
