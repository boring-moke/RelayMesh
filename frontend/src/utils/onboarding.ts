export type AgentPlatformId =
  | 'windows-amd64'
  | 'windows-arm64'
  | 'linux-amd64'
  | 'linux-arm64'
  | 'linux-armv7'
  | 'darwin-arm64'
  | 'darwin-amd64'
  | 'docker';

export interface AgentPlatformMeta {
  id: AgentPlatformId;
  family: 'windows' | 'linux' | 'macos' | 'docker';
  label: string;
  shortLabel: string;
  binaryName: string;
  shell: string;
}

export const AGENT_PLATFORMS: AgentPlatformMeta[] = [
  {
    id: 'linux-amd64',
    family: 'linux',
    label: 'Linux amd64 (x86_64)',
    shortLabel: 'Linux amd64',
    binaryName: 'relaymesh-node-service-linux-amd64',
    shell: 'bash',
  },
  {
    id: 'linux-arm64',
    family: 'linux',
    label: 'Linux ARM64 (aarch64)',
    shortLabel: 'Linux ARM64',
    binaryName: 'relaymesh-node-service-linux-arm64',
    shell: 'bash',
  },
  {
    id: 'linux-armv7',
    family: 'linux',
    label: 'Linux ARMv7 (树莓派 / 路由器)',
    shortLabel: 'Linux ARMv7',
    binaryName: 'relaymesh-node-service-linux-armv7',
    shell: 'bash',
  },
  {
    id: 'windows-amd64',
    family: 'windows',
    label: 'Windows amd64 (x64)',
    shortLabel: 'Windows x64',
    binaryName: 'relaymesh-node-service-windows-amd64.exe',
    shell: 'PowerShell',
  },
  {
    id: 'windows-arm64',
    family: 'windows',
    label: 'Windows ARM64',
    shortLabel: 'Windows ARM64',
    binaryName: 'relaymesh-node-service-windows-arm64.exe',
    shell: 'PowerShell',
  },
  {
    id: 'darwin-arm64',
    family: 'macos',
    label: 'macOS Apple Silicon (M1–M4)',
    shortLabel: 'macOS ARM64',
    binaryName: 'relaymesh-node-service-darwin-arm64',
    shell: 'zsh',
  },
  {
    id: 'darwin-amd64',
    family: 'macos',
    label: 'macOS Intel (x86_64)',
    shortLabel: 'macOS Intel',
    binaryName: 'relaymesh-node-service-darwin-amd64',
    shell: 'zsh',
  },
  {
    id: 'docker',
    family: 'docker',
    label: 'Docker 容器 (Host Network)',
    shortLabel: 'Docker',
    binaryName: 'relaymesh-node:2.0.0',
    shell: 'docker',
  },
];

export interface AgentCommandOptions {
  platform: AgentPlatformId;
  relayAddr: string;
  token: string;
  includeRealToken?: boolean;
  certFingerprint?: string;
  insecureSkipVerify?: boolean;
  nodeName?: string;
  region?: string;
  tags?: string;
  version?: string;
}

function shellQuotePosix(v: string): string {
  if (/^[a-zA-Z0-9._:/@-]+$/.test(v)) return v;
  return `'${v.replace(/'/g, `'\\''`)}'`;
}

function shellQuotePs(v: string): string {
  if (/^[a-zA-Z0-9._:/@-]+$/.test(v)) return v;
  return `'${v.replace(/'/g, "''")}'`;
}

export function buildAgentDeployCommand(opts: AgentCommandOptions): string {
  const relay = opts.relayAddr.trim() || 'relay.example.com:33000';
  const pin = (opts.certFingerprint || '').trim();
  const isWindows = opts.platform.startsWith('windows-');
  const isDocker = opts.platform === 'docker';
  const ver = opts.version?.trim() || '2.0.0';

  const tokenArg = opts.includeRealToken && opts.token.trim()
    ? opts.token.trim()
    : isWindows
      ? '$env:RELAYMESH_TOKEN'
      : '"$RELAYMESH_TOKEN"';

  const q = isWindows ? shellQuotePs : shellQuotePosix;

  const args: string[] = [`--relay ${q(relay)}`];

  if (opts.includeRealToken && opts.token.trim()) {
    args.push(`--token ${q(opts.token.trim())}`);
  } else {
    args.push(`--token ${tokenArg}`);
  }

  if (pin) {
    args.push(`--pin-sha256 ${q(pin)}`);
  } else if (opts.insecureSkipVerify) {
    args.push('--insecure');
  }

  if (opts.nodeName?.trim()) {
    args.push(`--name ${q(opts.nodeName.trim())}`);
  }
  if (opts.region?.trim()) {
    args.push(`--region ${q(opts.region.trim())}`);
  }
  if (opts.tags?.trim()) {
    args.push(`--tags ${q(opts.tags.trim())}`);
  }

  if (isDocker) {
    const dockerToken =
      opts.includeRealToken && opts.token.trim()
        ? q(opts.token.trim())
        : '"$RELAYMESH_TOKEN"';
    const dockerArgs = args
      .filter((a) => !a.startsWith('--token '))
      .join(' \\\n  ');
    return `docker run -d --name relaymesh-node --restart unless-stopped --network host \\
  -e RELAYMESH_TOKEN=${dockerToken} \\
  relaymesh-node:${ver} \\
  ${dockerArgs}`;
  }

  const meta = AGENT_PLATFORMS.find((p) => p.id === opts.platform);
  const bin = meta?.binaryName || 'relaymesh-node-service';

  if (isWindows) {
    return `.\\${bin} ${args.join(' ')}`;
  }

  return `chmod +x ./${bin} && ./${bin} ${args.join(' ')}`;
}
