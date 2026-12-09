export type NodeStatus = 'online' | 'offline' | 'degraded';

export type ConnectionState =
  | 'disconnected'
  | 'connecting'
  | 'connected'
  | 'reconnecting';

export type TLSMode = 'pinned' | 'system-ca' | 'insecure';

export interface BuildInfo {
  version: string;
  commit: string;
  buildDate: string;
  goVersion: string;
  os: string;
  arch: string;
}

export interface RelayConnectionConfig {
  tunnelAddr: string;
  controlAddr: string;
  token: string;
  pinnedSha256?: string;
  insecureSkipVerify?: boolean;
}

export interface NodeInfo {
  id: string;
  name: string;
  deviceCode?: string;
  alias: string;
  group: string;
  tags: string[];
  status: NodeStatus | string;
  exitIp: string;
  country: string;
  city: string;
  isp: string;
  os: string;
  arch: string;
  agentVersion?: string;
  hostname: string;
  relayId: string;
  rttMs: number;
  txBytes: number;
  rxBytes: number;
  txBps: number;
  rxBps: number;
  activeStreams: number;
  totalStreams: number;
  connectedAt: number;
  lastHeartbeat: number;
  localPort: number;
  killSwitch: boolean;
  bandwidthLimitKbps: number;
  notes: string;
  boundInstances: number;
  allowedApps?: string[];
  appPolicies?: Record<string, boolean>;
  historyRx?: number[];
  historyTx?: number[];
}

export interface NodeMetricsDelta {
  id: string;
  status?: string;
  exitIp?: string;
  rttMs: number;
  txBytes: number;
  rxBytes: number;
  txBps: number;
  rxBps: number;
  activeStreams: number;
  totalStreams: number;
  lastHeartbeat: number;
}

export interface ClusterStats {
  totalNodes: number;
  onlineNodes: number;
  offlineNodes: number;
  totalActiveStreams: number;
  totalTxBps: number;
  totalRxBps: number;
  totalTxBytes: number;
  totalRxBytes: number;
  avgRttMs: number;
  relayConnected: boolean;
  connectionState: ConnectionState | string;
  lastError?: string;
  relayAddr: string;
  relayControlAddr: string;
  relayId: string;
  certFingerprint?: string;
  tlsMode?: TLSMode | string;
  unifiedProxyPort: number;
  extensionApiPort: number;
  globalKillSwitch: boolean;
  runningApps: number;
  uptimeSec: number;
  version?: string;
}

export interface StreamLogEntry {
  streamId: number;
  nodeId: string;
  targetHost: string;
  targetPort: number;
  protocol: string; // "SOCKS5h", "HTTP-CONNECT", "HTTP"
  status: string; // "active", "closed", "blocked", "error"
  dialMs: number;
  txBytes: number;
  rxBytes: number;
  startedAt: number;
  durationMs: number;
  error?: string;
}

export interface ChannelConfigUpdate {
  nodeId: string;
  alias?: string;
  group?: string;
  tags?: string[];
  notes?: string;
  killSwitch?: boolean;
  bandwidthLimitKbps?: number;
  localPort?: number;
}

export interface ChannelTestResult {
  ok: boolean;
  statusCode: number;
  latencyMs: number;
  exitIp?: string;
  bodyPreview: string;
  proxyUsed?: string;
  error?: string;
  targetUrl?: string;
}

export type AppCategory = 'browser' | 'cli' | 'script' | 'desktop' | 'custom';
export type AppAdapterMode = 'browser' | 'arg' | 'env' | 'unified';

export interface BrowserOptions {
  browserId?: string;
  disableWebRTC: boolean;
  injectBadge: boolean;
  customUserAgent?: string;
  timezone?: string;
  language?: string;
  startUrl?: string;
}

export interface AppTemplate {
  id: string;
  name: string;
  category: AppCategory | string;
  icon: string;
  description: string;
  executable: string;
  argsTemplate: string[];
  envTemplate: Record<string, string>;
  adapterMode: AppAdapterMode | string;
  isolatedProfile: boolean;
  builtin: boolean;
  browserOptions?: BrowserOptions;
}

export interface AppInstance {
  instanceId: string;
  appId: string;
  appName: string;
  category: string;
  nodeId: string;
  nodeName: string;
  exitIp: string;
  localPort: number;
  proxyUrl: string;
  httpProxyUrl: string;
  pid: number;
  status: string; // "running" | "stopped" | "error"
  startedAt: number;
  stoppedAt?: number;
  profileDir?: string;
  windowTitle?: string;
  error?: string;
}

export interface DetectedBrowser {
  id: string;
  name: string;
  path: string;
  kind: string; // "chromium" | "chrome" | "edge" | "brave" | "firefox"
  version?: string;
  packaged?: boolean;
}

export interface ExtensionAPIInfo {
  enabled: boolean;
  baseUrl: string;
  port: number;
  wsUrl: string;
  openApiUrl?: string;
  apiKey: string;
  apiVersion: string;
  protocolVersion?: string;
}

export interface ExtensionNodeAction {
  id: string;
  label: string;
  icon?: string;
  description?: string;
  kind: 'webhook' | 'command' | 'url' | string;
  endpoint?: string;
  method?: string;
  command?: string;
  args?: string[];
  headers?: Record<string, string>;
  confirm?: boolean;
}

export interface ExtensionUIPanel {
  title: string;
  icon?: string;
  url: string;
}

export interface ExtensionManifest {
  id: string;
  name: string;
  version: string;
  author?: string;
  description: string;
  icon?: string;
  enabled: boolean;
  builtin?: boolean;
  homepage?: string;
  baseUrl?: string;
  webhookUrl?: string;
  webhookSecret?: string;
  panel?: ExtensionUIPanel;
  permissions?: string[];
  events?: string[];
  nodeActions?: ExtensionNodeAction[];
  settings?: Record<string, unknown>;
  sourcePath?: string;
  updatedAt?: number;
}

export interface ExtensionEvent {
  id: string;
  type: string;
  timestamp: number;
  nodeId?: string;
  source?: string;
  data?: Record<string, unknown>;
}

export type NavViewId =
  | 'channels'
  | 'windows'
  | 'apps'
  | 'extensions'
  | 'topology'
  | `ext:${string}`;

export type RuntimeMode = 'wails' | 'mobile' | 'rest' | 'standalone';

export type UIMode = 'simple' | 'expert';

export type MobilePlatform = 'desktop' | 'ios' | 'android';

export interface ToastMessage {
  id: string;
  kind: 'success' | 'error' | 'info' | 'warning';
  title: string;
  detail?: string;
}

export type CatalogAccessMode =
  | 'egress_proxy'
  | 'builtin_remote_desktop'
  | 'builtin_remote_shell'
  | 'loopback_tunnel'
  | 'lan_tunnel';

export interface CatalogAppService {
  id: string;
  name: string;
  description: string;
  category: string;
  icon: string;
  version: string;
  source: 'builtin' | 'plugin' | string;
  pluginId?: string;
  enabled: boolean;
  defaultAllowed: boolean;
  riskLevel: 'low' | 'medium' | 'high' | string;
  accessMode: CatalogAccessMode | string;
  targetHost?: string;
  targetPort?: number;
  allowedPorts?: number[];
  protocolHint?: string;
  clientCommand?: string;
  clientArgs?: string[];
  updatedAt: number;
}

export interface CatalogState {
  version: number;
  updatedAt: number;
  pluginsDir: string;
  relaySynced: boolean;
  lastSyncedAt: number;
  lastSyncErr?: string;
  apps: CatalogAppService[];
}

export interface AppTunnelInfo {
  id: string;
  nodeId: string;
  nodeName: string;
  appId: string;
  appName: string;
  localAddr: string;
  localPort: number;
  targetPort: number;
  protocolHint: string;
  activeConns: number;
  totalConns: number;
  createdAt: number;
}

export interface RemoteSessionInfo {
  id: string;
  nodeId: string;
  nodeName: string;
  deviceCode?: string;
  appId: string;
  appName: string;
  kind: 'remote-desktop' | 'remote-shell' | string;
  wsUrl: string;
  createdAt: number;
}

export interface RemoteDesktopMsg {
  type: string;
  nonce?: string;
  deviceCode?: string;
  authProof?: string;
  expiresAt?: number;
  reason?: string;
  width?: number;
  height?: number;
  format?: string;
  data?: string;
  x?: number;
  y?: number;
  button?: string;
  deltaY?: number;
  key?: string;
  text?: string;
  ctrl?: boolean;
  alt?: boolean;
  shift?: boolean;
  meta?: boolean;
  clipboardSync?: boolean;
  autoPaste?: boolean;
  audioEnabled?: boolean;
  sampleRate?: number;
  channels?: number;
  quality?: number;
  fps?: number;
  maxWidth?: number;
  session0?: boolean;
  os?: string;
  message?: string;
  ts?: number;
}

export interface RemoteShellMsg {
  type: string;
  reason?: string;
  shell?: string;
  os?: string;
  hostname?: string;
  cwd?: string;
  stream?: 'stdout' | 'stderr' | string;
  data?: string;
  code?: number;
  message?: string;
}
