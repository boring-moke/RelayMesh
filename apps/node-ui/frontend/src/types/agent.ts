export interface BuildInfo {
  version: string;
  commit: string;
  buildDate: string;
  goVersion: string;
  os: string;
  arch: string;
}

export type AppSource = 'builtin' | 'plugin';
export type AppRiskLevel = 'low' | 'medium' | 'high';
export type AppAccessMode =
  | 'egress_proxy'
  | 'builtin_remote_desktop'
  | 'builtin_remote_shell'
  | 'loopback_tunnel'
  | 'lan_tunnel';

export interface AppService {
  id: string;
  name: string;
  description: string;
  category: string;
  icon: string;
  version: string;
  source: AppSource | string;
  pluginId?: string;
  enabled: boolean;
  defaultAllowed: boolean;
  riskLevel: AppRiskLevel | string;
  accessMode: AppAccessMode | string;
  targetHost?: string;
  targetPort?: number;
  allowedPorts?: number[];
  protocolHint?: string;
  clientCommand?: string;
  clientArgs?: string[];
  updatedAt: number;
}

export interface AgentConfig {
  relayAddr: string;
  authToken: string;
  nodeId: string;
  nodeName: string;
  deviceCode?: string;
  remotePasscodePolicy?: string;
  region: string;
  tags: string[];
  pinnedSha256: string;
  insecureSkipVerify: boolean;
  allowPrivate: boolean;
  bandwidthLimitKbps: number;
  maxConcurrentStreams: number;
  autoConnectOnLaunch: boolean;
  appPolicies?: Record<string, boolean>;
}

export interface AgentStats {
  state: 'stopped' | 'connecting' | 'connected' | 'reconnecting' | string;
  connected: boolean;
  nodeId: string;
  nodeName: string;
  deviceCode?: string;
  remotePasscode?: string;
  remotePasscodePolicy?: string;
  passcodeExpiresAt?: number;
  activeRemoteSessions?: number;
  clipboardSyncSupported?: boolean;
  audioSyncSupported?: boolean;
  region: string;
  relayAddr: string;
  relayId: string;
  certFingerprint: string;
  tlsMode: 'pinned' | 'system-ca' | 'insecure' | string;
  exitIp: string;
  os: string;
  arch: string;
  hostname: string;
  version: string;
  rttMs: number;
  txBytes: number;
  rxBytes: number;
  txBps: number;
  rxBps: number;
  activeStreams: number;
  totalStreams: number;
  blockedStreams: number;
  reconnects: number;
  connectedAt: number;
  uptimeSec: number;
  lastError?: string;
  historyRx?: number[];
  historyTx?: number[];
  catalogVersion?: number;
  appCatalog?: AppService[];
  appPolicies?: Record<string, boolean>;
  allowedApps?: string[];
}

export interface LogEntry {
  timestamp: number;
  level: 'info' | 'warn' | 'error' | string;
  message: string;
}

export interface ServiceStatus {
  supported: boolean;
  platform: 'windows-scm' | 'macos-launchd' | 'linux-systemd' | 'unsupported' | string;
  serviceName: string;
  installed: boolean;
  running: boolean;
  standaloneRunning: boolean;
  standalonePid: number;
  mode: 'os-service' | 'standalone' | 'stopped' | string;
  autoStart: boolean;
  userAutoStart: boolean;
  elevated: boolean;
  configPath: string;
  logPath: string;
  executablePath: string;
  serviceBinaryFound: boolean;
  uiBinaryPath: string;
  screenCaptureActive?: boolean;
  detail: string;
}

export type TabId = 'overview' | 'apps' | 'config' | 'service' | 'logs';
export type NodeUIMode = 'simple' | 'expert';
export type ThemeMode = 'dark' | 'light';
export type ToastKind = 'success' | 'error' | 'warning' | 'info';

export interface ToastItem {
  id: string;
  kind: ToastKind;
  title: string;
  detail?: string;
}

export interface WailsAgentAppAPI {
  GetBuildInfo(): Promise<BuildInfo>;
  GetConfig(): Promise<AgentConfig>;
  SaveConfig(cfg: AgentConfig): Promise<AgentConfig>;
  SetAppPolicy(appID: string, allowed: boolean): Promise<AgentConfig>;
  SetAllAppPolicies(policies: Record<string, boolean>): Promise<AgentConfig>;
  RegenerateDeviceCode(): Promise<AgentConfig>;
  RotateRemotePasscode(): Promise<AgentConfig>;
  SetRemotePasscodePolicy(policy: string): Promise<AgentConfig>;
  DisconnectAllRemoteSessions(): Promise<AgentConfig>;
  ImportQuickJoin(raw: string): Promise<AgentConfig>;
  StartAgent(): Promise<void>;
  StopAgent(): Promise<void>;
  RestartAgent(): Promise<void>;
  GetStats(): Promise<AgentStats>;
  GetLogs(limit: number): Promise<LogEntry[]>;
  GetServiceStatus(): Promise<ServiceStatus>;
  InstallService(): Promise<ServiceStatus>;
  UninstallService(): Promise<ServiceStatus>;
  StartService(): Promise<ServiceStatus>;
  StopService(): Promise<ServiceStatus>;
  StartStandaloneService(): Promise<ServiceStatus>;
  StopStandaloneService(): Promise<ServiceStatus>;
  SetUserAutoStart(enabled: boolean): Promise<ServiceStatus>;
  ReadServiceLogs(lines: number): Promise<string>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        AgentApp?: WailsAgentAppAPI;
      };
    };
    runtime?: {
      EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => () => void;
      EventsOff?: (eventName: string) => void;
    };
  }
}
