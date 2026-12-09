<#
.SYNOPSIS
    RelayMesh Operator Helper: setup-ssh-autologin.ps1
    在 Windows 10/11 上一键配置到 Relay Linux VPS 的 SSH 免密登录（零第三方依赖）。

.DESCRIPTION
    1. 幂等生成 ~/.ssh/id_ed25519_relaymesh（若已存在则直接复用）
    2. 幂等写入/更新 ~/.ssh/config 的 Host 别名区块（ServerAliveInterval 30 / IdentitiesOnly yes）
    3. 自动推送公钥至远端 ~/.ssh/authorized_keys（或输出 1 行手动授权命令供云厂商 Web VNC 粘贴）
    4. 使用 ssh -o BatchMode=yes 验证免密连通性

.EXAMPLE
    .\setup-ssh-autologin.ps1 -HostName 203.0.113.10 -User root -Port 22 -Alias relaymesh-vps
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true, HelpMessage = "远端服务器公网 IP 或域名（例如 203.0.113.10 或 relay.example.com）")]
    [ValidateNotNullOrEmpty()]
    [string]$HostName,

    [Parameter(Mandatory = $false)]
    [string]$User = "root",

    [Parameter(Mandatory = $false)]
    [ValidateRange(1, 65535)]
    [int]$Port = 22,

    [Parameter(Mandatory = $false)]
    [ValidatePattern('^[A-Za-z0-9._-]+$')]
    [string]$Alias = "relaymesh-vps",

    [Parameter(Mandatory = $false)]
    [string]$KeyPath = "",

    [Parameter(Mandatory = $false)]
    [switch]$NoCopy
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Write-Info([string]$Msg) { Write-Host "[INFO] $Msg" -ForegroundColor Cyan }
function Write-Pass([string]$Msg) { Write-Host "[PASS] $Msg" -ForegroundColor Green }
function Write-Warn([string]$Msg) { Write-Host "[WARN] $Msg" -ForegroundColor Yellow }
function Write-Fail([string]$Msg) { Write-Host "[FAIL] $Msg" -ForegroundColor Red }

# 0. 检查系统内置 OpenSSH Client
foreach ($tool in @("ssh.exe", "ssh-keygen.exe")) {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
        Write-Fail "未找到系统命令 $tool。请在 Windows 设置 -> 应用 -> 可选功能 中启用 OpenSSH 客户端。"
        exit 1
    }
}

$sshDir = Join-Path $HOME ".ssh"
$sshConfig = Join-Path $sshDir "config"
if ([string]::IsNullOrWhiteSpace($KeyPath)) {
    $KeyPath = Join-Path $sshDir "id_ed25519_relaymesh"
}
$pubKeyPath = "$KeyPath.pub"

if (-not (Test-Path -LiteralPath $sshDir)) {
    New-Item -ItemType Directory -Path $sshDir -Force | Out-Null
}

# 1. 幂等生成 Ed25519 密钥
if ((Test-Path -LiteralPath $KeyPath) -and (Test-Path -LiteralPath $pubKeyPath)) {
    Write-Info "已检测到现有 RelayMesh SSH 密钥，直接复用: $KeyPath"
} else {
    $keyParent = Split-Path -Path $KeyPath -Parent
    if (-not [string]::IsNullOrWhiteSpace($keyParent) -and -not (Test-Path -LiteralPath $keyParent)) {
        New-Item -ItemType Directory -Path $keyParent -Force | Out-Null
    }
    Write-Info "正在生成新的 Ed25519 SSH 密钥: $KeyPath"
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = (Get-Command ssh-keygen.exe).Source
    $psi.Arguments = "-t ed25519 -N `"`" -C `"relaymesh-operator-$Alias`" -f `"$KeyPath`""
    $psi.UseShellExecute = $false
    $proc = [System.Diagnostics.Process]::Start($psi)
    $proc.WaitForExit()
    if ($proc.ExitCode -ne 0) {
        Write-Fail "ssh-keygen 生成密钥失败（退出码 $($proc.ExitCode)）。"
        exit 1
    }
}

# 收紧私钥 ACL（仅当前用户与 SYSTEM 可访问，使用 /inheritance:r 兼容中英文 Windows，防止 OpenSSH 报 UNPROTECTED PRIVATE KEY FILE）
try {
    $currentUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
    & icacls.exe "$KeyPath" /inheritance:r /grant:r "${currentUser}:(F)" 2>$null | Out-Null
} catch {
    Write-Warn "调整私钥权限时跳过非关键错误: $($_.Exception.Message)"
}

$pubKeyContent = (Get-Content -LiteralPath $pubKeyPath -Raw).Trim()
if ([string]::IsNullOrWhiteSpace($pubKeyContent)) {
    Write-Fail "公钥文件为空: $pubKeyPath"
    exit 1
}

# 2. 幂等更新 ~/.ssh/config（OpenSSH on Windows 推荐在 IdentityFile 使用正斜杠或双引号）
$markerStart = "# >>> relaymesh-operator:$Alias >>>"
$markerEnd   = "# <<< relaymesh-operator:$Alias <<<"
$keyPathForConfig = $KeyPath.Replace('\', '/')

$existingLines = @()
if (Test-Path -LiteralPath $sshConfig) {
    $rawLines = Get-Content -LiteralPath $sshConfig
    $skip = $false
    foreach ($line in $rawLines) {
        if ($line -eq $markerStart) { $skip = $true; continue }
        if ($line -eq $markerEnd)   { $skip = $false; continue }
        if (-not $skip) { $existingLines += $line }
    }
}

# 清理尾部多余空行
while ($existingLines.Count -gt 0 -and [string]::IsNullOrWhiteSpace($existingLines[$existingLines.Count - 1])) {
    if ($existingLines.Count -eq 1) {
        $existingLines = @()
    } else {
        $existingLines = $existingLines[0..($existingLines.Count - 2)]
    }
}

$blockLines = @(
    $markerStart
    "Host $Alias"
    "    HostName $HostName"
    "    User $User"
    "    Port $Port"
    "    IdentityFile `"$keyPathForConfig`""
    "    IdentitiesOnly yes"
    "    ServerAliveInterval 30"
    "    ServerAliveCountMax 3"
    "    ConnectTimeout 10"
    "    StrictHostKeyChecking accept-new"
    $markerEnd
)

$finalLines = @()
if ($existingLines.Count -gt 0) {
    $finalLines += $existingLines
    $finalLines += ""
}
$finalLines += $blockLines

$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText($sshConfig, ($finalLines -join "`n") + "`n", $utf8NoBom)
Write-Pass "已幂等更新 SSH 配置: $sshConfig (Host $Alias -> ${User}@${HostName}:${Port})"

# 构造远端 Linux 服务器 1 行幂等授权命令
$escapedPub = $pubKeyContent.Replace("'", "'\''")
$remoteOneLiner = "mkdir -p ~/.ssh && chmod 700 ~/.ssh && touch ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && { grep -qxF '$escapedPub' ~/.ssh/authorized_keys || printf '%s\n' '$escapedPub' >> ~/.ssh/authorized_keys; }"

function Test-SshBatchLogin {
    try {
        $out = & ssh.exe -o BatchMode=yes -o ConnectTimeout=8 "$Alias" "echo RELAYMESH_SSH_OK" 2>$null
        if ($LASTEXITCODE -eq 0 -and ($out -join "`n") -match "RELAYMESH_SSH_OK") {
            return $true
        }
    } catch {
        return $false
    }
    return $false
}

# 3. 若已免密连通则直接通过
if (Test-SshBatchLogin) {
    Write-Pass "SSH 免密登录已生效，无需重复推送公钥！"
    Write-Host ""
    Write-Host "=== RELAYMESH SSH SUMMARY ==="
    Write-Host "SSH_ALIAS=$Alias"
    Write-Host "SSH_TARGET=${User}@${HostName}:${Port}"
    Write-Host "KEY_PATH=$KeyPath"
    Write-Host "STATUS=READY"
    exit 0
}

# 4. 推送公钥到远端 VPS
if ($NoCopy) {
    Write-Info "已指定 -NoCopy，跳过自动推送公钥。"
} else {
    Write-Info "即将把公钥推送到 ${User}@${HostName}:${Port}（首次需要输入一次服务器登录密码）..."
    try {
        & ssh.exe -p "$Port" -o StrictHostKeyChecking=accept-new "${User}@${HostName}" "$remoteOneLiner"
        if ($LASTEXITCODE -ne 0) {
            Write-Warn "自动推送公钥返回非零退出码 ($LASTEXITCODE)，将输出手动授权命令。"
        }
    } catch {
        Write-Warn "自动推送公钥失败: $($_.Exception.Message)"
    }
}

# 5. 最终 BatchMode 校验
if (Test-SshBatchLogin) {
    Write-Pass "验证成功：ssh -o BatchMode=yes $Alias `"echo RELAYMESH_SSH_OK`" 返回正常！"
    Write-Host ""
    Write-Host "=== RELAYMESH SSH SUMMARY ==="
    Write-Host "SSH_ALIAS=$Alias"
    Write-Host "SSH_TARGET=${User}@${HostName}:${Port}"
    Write-Host "KEY_PATH=$KeyPath"
    Write-Host "STATUS=READY"
    exit 0
} else {
    Write-Warn "尚未完成远端公钥授权。请在云厂商 Web VNC 控制台或远端 VPS 终端执行以下 1 行命令："
    Write-Host ""
    Write-Host $remoteOneLiner -ForegroundColor White
    Write-Host ""
    Write-Info "执行完成后，再运行以下命令确认免密生效："
    Write-Host "  ssh -o BatchMode=yes $Alias `"echo RELAYMESH_SSH_OK`""
    exit 2
}
