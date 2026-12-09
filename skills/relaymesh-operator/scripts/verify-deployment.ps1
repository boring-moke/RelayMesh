<#
.SYNOPSIS
    RelayMesh Operator Helper: verify-deployment.ps1
    在 Windows 10/11 上端到端核验 RelayMesh 部署健康度（零第三方依赖）。

.DESCRIPTION
    核验项：
    [1] TCP 端口连通性（纯 .NET TcpClient，默认 :33000）
    [2] 实时 TLS 1.3 握手 + 叶证书 SHA-256 指纹强一致比对（纯 .NET SslStream + X509Certificate2 + SHA256，无需 openssl）
    [3] （可选）SSH BatchMode 免密登录核验（-SshAlias，使用系统内置 ssh.exe）
    [4] （可选）SOCKS5h 代理真实出口公网 IP 核验（-SocksProxy，使用系统内置 curl.exe --socks5-hostname 强制远端 DNS 解析）

.EXAMPLE
    .\verify-deployment.ps1 `
      -Relay "relay.example.com:33000" `
      -PinSha256 "<64-hex>" `
      -SshAlias "relaymesh-vps" `
      -SocksProxy "127.0.0.1:10808"
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true, HelpMessage = "Relay 地址，如 relay.example.com:33000 或 203.0.113.10:33000")]
    [ValidateNotNullOrEmpty()]
    [string]$Relay,

    [Parameter(Mandatory = $false)]
    [string]$PinSha256 = "",

    [Parameter(Mandatory = $false)]
    [string]$SshAlias = "",

    [Parameter(Mandatory = $false)]
    [string]$SocksProxy = "",

    [Parameter(Mandatory = $false)]
    [string]$ExpectIp = "",

    [Parameter(Mandatory = $false)]
    [ValidateRange(2, 60)]
    [int]$TimeoutSec = 8
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$script:PassCount = 0
$script:FailCount = 0
$script:SkipCount = 0

function Add-Pass([string]$Check, [string]$Detail) {
    $script:PassCount++
    Write-Host ("[PASS] {0,-24} | {1}" -f $Check, $Detail) -ForegroundColor Green
}
function Add-Fail([string]$Check, [string]$Detail) {
    $script:FailCount++
    Write-Host ("[FAIL] {0,-24} | {1}" -f $Check, $Detail) -ForegroundColor Red
}
function Add-Skip([string]$Check, [string]$Detail) {
    $script:SkipCount++
    Write-Host ("[SKIP] {0,-24} | {1}" -f $Check, $Detail) -ForegroundColor Yellow
}

# 解析 Relay 地址（兼容 host、host:port、[ipv6]:port 以及协议前缀）
$cleanRelay = ($Relay.Trim() -replace '^(https?|wss?)://', '').TrimEnd('/')
$relayHost = $cleanRelay
$relayPort = 33000

if ($cleanRelay -match '^\[([^\]]+)\]:(\d+)$') {
    $relayHost = $Matches[1]
    $relayPort = [int]$Matches[2]
} elseif ($cleanRelay -match '^\[([^\]]+)\]$') {
    $relayHost = $Matches[1]
} elseif ($cleanRelay -match '^([^:]+):(\d+)$') {
    $relayHost = $Matches[1]
    $relayPort = [int]$Matches[2]
}

$expectedPin = ($PinSha256.Trim().ToLowerInvariant() -replace '^sha256:', '' -replace '[:\s]', '')
if (-not [string]::IsNullOrWhiteSpace($expectedPin) -and $expectedPin -notmatch '^[0-9a-f]{64}$') {
    Write-Host "[FAIL] -PinSha256 格式错误（需要 64 位十六进制 SHA-256）：$expectedPin" -ForegroundColor Red
    exit 1
}

Write-Host "=============================================================="
Write-Host (" RelayMesh 端到端部署核验清单 (Target: {0}:{1})" -f $relayHost, $relayPort)
Write-Host "=============================================================="

# ------------------------------------------------------------------------------
# Check 1: TCP 端口可达性
# ------------------------------------------------------------------------------
$tcpOk = $false
$tcpProbe = $null
try {
    $tcpProbe = New-Object System.Net.Sockets.TcpClient
    $ar = $tcpProbe.BeginConnect($relayHost, $relayPort, $null, $null)
    $connected = $ar.AsyncWaitHandle.WaitOne($TimeoutSec * 1000, $false)
    if ($connected -and $tcpProbe.Connected) {
        $tcpProbe.EndConnect($ar)
        $tcpOk = $true
        Add-Pass "1. TCP Reachability" "${relayHost}:${relayPort} 端口连通"
    } else {
        Add-Fail "1. TCP Reachability" "${relayHost}:${relayPort} 连接超时（请检查 Relay 服务、本机防火墙与云安全组入站 TCP ${relayPort}）"
    }
} catch {
    Add-Fail "1. TCP Reachability" "${relayHost}:${relayPort} 无法连接: $($_.Exception.Message)"
} finally {
    if ($tcpProbe) { $tcpProbe.Dispose() }
}

# ------------------------------------------------------------------------------
# Check 2: 实时 TLS 1.3 握手 + 叶证书 SHA-256 指纹核验（纯 .NET，零外部工具）
# ------------------------------------------------------------------------------
$livePin = ""
if (-not $tcpOk) {
    Add-Fail "2. TLS 1.3 & Cert Pin" "TCP 不通，跳过 TLS 握手"
} else {
    $tlsTcp = $null
    $sslStream = $null
    try {
        $tlsTcp = New-Object System.Net.Sockets.TcpClient
        $ar = $tlsTcp.BeginConnect($relayHost, $relayPort, $null, $null)
        if (-not $ar.AsyncWaitHandle.WaitOne($TimeoutSec * 1000, $false)) {
            throw "TCP 连接超时"
        }
        $tlsTcp.EndConnect($ar)
        $tlsTcp.ReceiveTimeout = $TimeoutSec * 1000
        $tlsTcp.SendTimeout    = $TimeoutSec * 1000

        # 允许捕获自签证书，随后严格比对 SHA-256 指纹
        $certCallback = [System.Net.Security.RemoteCertificateValidationCallback]{
            param($senderObj, $certificate, $chain, $sslPolicyErrors)
            return $true
        }
        $sslStream = New-Object System.Net.Security.SslStream($tlsTcp.GetStream(), $false, $certCallback)

        # 优先显式请求 TLS 1.3；若旧版 .NET Framework 未暴露枚举则由系统 Schannel 协商最高协议
        $reqProto = [System.Security.Authentication.SslProtocols]::None
        if ([Enum]::GetNames([System.Security.Authentication.SslProtocols]) -contains "Tls13") {
            $reqProto = [System.Security.Authentication.SslProtocols]::Tls13
        }

        try {
            $sslStream.AuthenticateAsClient($relayHost, $null, $reqProto, $false)
        } catch {
            if ($reqProto -ne [System.Security.Authentication.SslProtocols]::None) {
                # 回退系统默认协商，再校验实际协议版本
                $sslStream.Dispose()
                $tlsTcp.Dispose()
                $tlsTcp = New-Object System.Net.Sockets.TcpClient
                $tlsTcp.Connect($relayHost, $relayPort)
                $tlsTcp.ReceiveTimeout = $TimeoutSec * 1000
                $sslStream = New-Object System.Net.Security.SslStream($tlsTcp.GetStream(), $false, $certCallback)
                $sslStream.AuthenticateAsClient($relayHost, $null, [System.Security.Authentication.SslProtocols]::None, $false)
            } else {
                throw
            }
        }

        $negotiatedProto = $sslStream.SslProtocol.ToString()
        $remoteCert = $sslStream.RemoteCertificate
        if (-not $remoteCert) {
            Add-Fail "2. TLS 1.3 & Cert Pin" "握手成功但未收到服务端叶证书"
        } else {
            $x509 = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2($remoteCert)
            $sha256 = [System.Security.Cryptography.SHA256]::Create()
            try {
                $hashBytes = $sha256.ComputeHash($x509.RawData)
            } finally {
                $sha256.Dispose()
            }
            $livePin = ([System.BitConverter]::ToString($hashBytes) -replace '-', '').ToLowerInvariant()

            $isTls13 = ($negotiatedProto -match 'Tls13')
            if (-not $isTls13) {
                Add-Fail "2. TLS 1.3 & Cert Pin" "协商协议为 $negotiatedProto（RelayMesh v2.0.0 要求强制 TLS 1.3；Windows 10 旧版本请使用 PowerShell 7 或检查系统 TLS 1.3 支持）"
            } elseif (-not [string]::IsNullOrWhiteSpace($expectedPin)) {
                if ($livePin -eq $expectedPin) {
                    Add-Pass "2. TLS 1.3 & Cert Pin" "协议=$negotiatedProto 指纹完全匹配 ($livePin)"
                } else {
                    Add-Fail "2. TLS 1.3 & Cert Pin" "指纹不匹配！预期=$expectedPin 实际=$livePin（谨防中间人攻击或证书未同步）"
                }
            } else {
                Add-Pass "2. TLS 1.3 & Cert Pin" "协议=$negotiatedProto 实时指纹=$livePin（未传 -PinSha256，仅校验 TLS 1.3）"
            }
        }
    } catch {
        Add-Fail "2. TLS 1.3 & Cert Pin" "TLS 1.3 握手失败: $($_.Exception.Message)"
    } finally {
        if ($sslStream) { $sslStream.Dispose() }
        if ($tlsTcp)    { $tlsTcp.Dispose() }
    }
}

# ------------------------------------------------------------------------------
# Check 3: （可选）SSH BatchMode 免密连通性
# ------------------------------------------------------------------------------
if ([string]::IsNullOrWhiteSpace($SshAlias)) {
    Add-Skip "3. SSH BatchMode" "未传 -SshAlias，已跳过"
} elseif (-not (Get-Command "ssh.exe" -ErrorAction SilentlyContinue)) {
    Add-Fail "3. SSH BatchMode" "未找到系统内置 ssh.exe"
} else {
    try {
        $sshOut = (& ssh.exe -o BatchMode=yes -o ConnectTimeout=$TimeoutSec "$SshAlias" "echo RELAYMESH_SSH_OK" 2>$null) -join "`n"
        if ($LASTEXITCODE -eq 0 -and $sshOut -match "RELAYMESH_SSH_OK") {
            $svcState = (& ssh.exe -o BatchMode=yes -o ConnectTimeout=$TimeoutSec "$SshAlias" "systemctl is-active relaymesh-relay 2>/dev/null || echo unknown" 2>$null) -join ""
            $svcState = $svcState.Trim()
            if ([string]::IsNullOrWhiteSpace($svcState)) { $svcState = "unknown" }
            Add-Pass "3. SSH BatchMode" "别名 $SshAlias 免密登录正常（远端 relaymesh-relay=$svcState）"
        } else {
            Add-Fail "3. SSH BatchMode" "别名 $SshAlias 免密登录失败，请先运行 setup-ssh-autologin.ps1"
        }
    } catch {
        Add-Fail "3. SSH BatchMode" "SSH 检测异常: $($_.Exception.Message)"
    }
}

# ------------------------------------------------------------------------------
# Check 4: （可选）SOCKS5h 代理出口公网 IP 核验
# ------------------------------------------------------------------------------
if ([string]::IsNullOrWhiteSpace($SocksProxy)) {
    Add-Skip "4. SOCKS5h Egress IP" "未传 -SocksProxy，已跳过"
} elseif (-not (Get-Command "curl.exe" -ErrorAction SilentlyContinue)) {
    Add-Fail "4. SOCKS5h Egress IP" "未找到 Windows 内置 curl.exe，无法验证 SOCKS5h 代理出口"
} else {
    $proxyHostPort = $SocksProxy.Trim() -replace '^socks5h?://', ''
    $egressIp = ""
    foreach ($ep in @("https://api.ipify.org", "https://ifconfig.me/ip", "https://icanhazip.com")) {
        try {
            $res = (& curl.exe -fsS --connect-timeout $TimeoutSec --max-time ($TimeoutSec + 4) --socks5-hostname $proxyHostPort $ep 2>$null) -join ""
            $res = $res.Trim()
            if ($LASTEXITCODE -eq 0 -and $res -match '^[0-9a-fA-F.:]+$') {
                $egressIp = $res
                break
            }
        } catch {
            # 尝试下一个公共 IP 回显端点
        }
    }

    if ([string]::IsNullOrWhiteSpace($egressIp)) {
        Add-Fail "4. SOCKS5h Egress IP" "通过 socks5h://$proxyHostPort 获取出口 IP 失败（请确认总控端已连接且已绑定在线出口节点）"
    } elseif (-not [string]::IsNullOrWhiteSpace($ExpectIp) -and $egressIp -ne $ExpectIp.Trim()) {
        Add-Fail "4. SOCKS5h Egress IP" "出口 IP 不符合预期！预期=$($ExpectIp.Trim()) 实际=$egressIp"
    } else {
        Add-Pass "4. SOCKS5h Egress IP" "socks5h://$proxyHostPort 真实出口 IP=$egressIp"
    }
}

# ------------------------------------------------------------------------------
# 汇总输出
# ------------------------------------------------------------------------------
Write-Host "=============================================================="
Write-Host (" 汇总: PASS={0} | FAIL={1} | SKIP={2}" -f $script:PassCount, $script:FailCount, $script:SkipCount)
if (-not [string]::IsNullOrWhiteSpace($livePin)) {
    Write-Host " LIVE_CERT_SHA256=$livePin"
}
Write-Host "=============================================================="

if ($script:FailCount -gt 0) {
    exit 1
}
exit 0
