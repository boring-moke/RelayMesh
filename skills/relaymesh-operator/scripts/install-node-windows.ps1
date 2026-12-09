<#
.SYNOPSIS
    RelayMesh Operator Helper: install-node-windows.ps1
    在 Windows 10/11 (amd64 / arm64) 上一键部署官方预编译 RelayMesh-Node-Desktop-Bundle（零编译、零黑屏、幂等）。

.DESCRIPTION
    1. 自动识别 CPU 架构（amd64 / arm64），从官方 GitHub Release (node-v*) 下载或使用本地
       RelayMesh-Node-Desktop-Bundle-<VER>-windows-<arch>.zip
    2. 在线下载时强制校验 SHA256SUMS.txt，校验不通过立即中止
    3. 解压后递归执行 Unblock-File（解除 Windows SmartScreen / Zone.Identifier 静默拦截）
    4. 写入零信任默认 node-config.json（优先 %ProgramData%\RelayMeshNode\node-config.json，无权限时回落到
       %LocalAppData%\RelayMeshNode\node-config.json），默认仅开启 exit-proxy 与 builtin-browser，
       远程桌面与远程终端默认关闭（可通过 -EnableRemoteDesktop / -EnableRemoteShell 显式授权）
    5. 在当前桌面用户会话（Desktop User Session，绝不使用 Session 0 SCM）启动独立后台进程
       relaymesh-node-service.exe --background，彻底避免 Windows 远程桌面黑屏问题
    6. 可选注册当前用户登录自启（HKCU:\...\Run\RelayMeshNodeService，与 Node UI 原生兼容）
    7. 自动启动桌面控制界面 RelayMesh-Node-UI.exe

.EXAMPLE
    # 默认从官方仓库 boring-moke/RelayMesh 拉取（可省略 -Repo，亦可显式覆盖）
    .\install-node-windows.ps1 `
      -Version "2.0.0" `
      -QuickJoin "relaymesh://connect?relay=relay.example.com:33000&token=rm_xxx&pin=<64-hex>" `
      -NodeName "Office-Win11-PC" -EnableAutoStart

.EXAMPLE
    .\install-node-windows.ps1 `
      -Repo "boring-moke/RelayMesh" -Version "2.0.0" `
      -QuickJoin "relaymesh://connect?relay=relay.example.com:33000&token=rm_xxx&pin=<64-hex>" `
      -NodeName "Office-Win11-PC" -EnableAutoStart

.EXAMPLE
    .\install-node-windows.ps1 `
      -LocalArchive ".\RelayMesh-Node-Desktop-Bundle-2.0.0-windows-amd64.zip" `
      -Relay "203.0.113.10:33000" -Token "rm_xxx" -PinSha256 "<64-hex>" `
      -EnableRemoteDesktop -EnableAutoStart
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $false)]
    [string]$Repo = "boring-moke/RelayMesh",

    [Parameter(Mandatory = $false)]
    [string]$Version = "2.0.0",

    [Parameter(Mandatory = $false)]
    [string]$LocalArchive = "",

    [Parameter(Mandatory = $false)]
    [string]$DownloadBaseUrl = "",

    [Parameter(Mandatory = $false)]
    [string]$ExpectedSha256 = "",

    [Parameter(Mandatory = $false)]
    [string]$QuickJoin = "",

    [Parameter(Mandatory = $false)]
    [string]$Relay = "",

    [Parameter(Mandatory = $false)]
    [string]$Token = "",

    [Parameter(Mandatory = $false)]
    [string]$PinSha256 = "",

    [Parameter(Mandatory = $false)]
    [string]$NodeName = "",

    [Parameter(Mandatory = $false)]
    [string]$Region = "Default",

    [Parameter(Mandatory = $false)]
    [string]$Tags = "",

    [Parameter(Mandatory = $false)]
    [ValidateSet("after_session", "15m", "1h", "6h", "24h")]
    [string]$PasscodePolicy = "1h",

    [Parameter(Mandatory = $false)]
    [string]$InstallDir = "",

    [Parameter(Mandatory = $false)]
    [string]$ConfigPath = "",

    [Parameter(Mandatory = $false)]
    [switch]$EnableRemoteDesktop,

    [Parameter(Mandatory = $false)]
    [switch]$EnableRemoteShell,

    [Parameter(Mandatory = $false)]
    [switch]$AllowPrivate,

    [Parameter(Mandatory = $false)]
    [switch]$EnableAutoStart,

    [Parameter(Mandatory = $false)]
    [switch]$NoLaunchUI
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

function Write-Info([string]$Msg) { Write-Host "[INFO] $Msg" -ForegroundColor Cyan }
function Write-Pass([string]$Msg) { Write-Host "[PASS] $Msg" -ForegroundColor Green }
function Write-Warn([string]$Msg) { Write-Host "[WARN] $Msg" -ForegroundColor Yellow }
function Write-Fail([string]$Msg) { Write-Host "[FAIL] $Msg" -ForegroundColor Red }

# 启用 TLS 1.2 / 1.3 以兼容 Windows PowerShell 5.1 访问 GitHub Releases
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    if ([Enum]::GetNames([Net.SecurityProtocolType]) -contains "Tls13") {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor ([Net.SecurityProtocolType]::Tls13)
    }
} catch {
    # 忽略旧框架枚举差异
}

# 规范化版本号（去除 node-v / v 前缀）
$Version = $Version -replace '^(node-)?v', ''

# 解析 -QuickJoin URI (relaymesh://connect?relay=...&token=...&pin=...)
if (-not [string]::IsNullOrWhiteSpace($QuickJoin)) {
    if ($QuickJoin -notmatch '^relaymesh://') {
        Write-Fail "无效的 -QuickJoin 链接（必须以 relaymesh://connect? 开头）。"
        exit 1
    }
    try {
        $uri = [System.Uri]$QuickJoin
        $queryStr = $uri.Query.TrimStart('?')
        foreach ($pair in ($queryStr -split '&')) {
            if ([string]::IsNullOrWhiteSpace($pair)) { continue }
            $idx = $pair.IndexOf('=')
            if ($idx -lt 1) { continue }
            $k = [System.Uri]::UnescapeDataString($pair.Substring(0, $idx))
            $v = [System.Uri]::UnescapeDataString($pair.Substring($idx + 1))
            switch ($k) {
                "relay"     { if ([string]::IsNullOrWhiteSpace($Relay))     { $Relay = $v } }
                "token"     { if ([string]::IsNullOrWhiteSpace($Token))     { $Token = $v } }
                "pin"       { if ([string]::IsNullOrWhiteSpace($PinSha256)) { $PinSha256 = $v } }
                "pinSha256" { if ([string]::IsNullOrWhiteSpace($PinSha256)) { $PinSha256 = $v } }
                "name"      { if ([string]::IsNullOrWhiteSpace($NodeName))  { $NodeName = $v } }
                "region"    { if ($Region -eq "Default" -and -not [string]::IsNullOrWhiteSpace($v)) { $Region = $v } }
                "tags"      { if ([string]::IsNullOrWhiteSpace($Tags))      { $Tags = $v } }
            }
        }
    } catch {
        Write-Fail "解析 -QuickJoin 失败: $($_.Exception.Message)"
        exit 1
    }
}

# 校验必填参数
if ([string]::IsNullOrWhiteSpace($LocalArchive) -and [string]::IsNullOrWhiteSpace($Repo) -and [string]::IsNullOrWhiteSpace($DownloadBaseUrl)) {
    Write-Fail "必须指定安装包来源：-Repo `"boring-moke/RelayMesh`" 或 -LocalArchive `"<ZIP路径>`"。"
    exit 1
}
if ([string]::IsNullOrWhiteSpace($Relay) -or [string]::IsNullOrWhiteSpace($Token)) {
    Write-Fail "必须提供 Relay 地址与 Token（通过 -QuickJoin 或 -Relay + -Token）。"
    exit 1
}

$PinSha256 = ($PinSha256.Trim().ToLowerInvariant() -replace '^sha256:', '' -replace '[:\s]', '')
if (-not [string]::IsNullOrWhiteSpace($PinSha256) -and $PinSha256 -notmatch '^[0-9a-f]{64}$') {
    Write-Fail "无效的 -PinSha256 指纹（应为 64 位十六进制 SHA-256）：$PinSha256"
    exit 1
}
if ([string]::IsNullOrWhiteSpace($PinSha256)) {
    Write-Warn "未提供 -PinSha256：仅当 Relay 使用公信 CA 证书时连接才会成功；自签证书请务必提供 -PinSha256。"
}

# 1. 自动检测 Windows CPU 架构（amd64 / arm64）
function Get-WindowsArch {
    try {
        $archEnum = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToUpperInvariant()
        if ($archEnum -eq "ARM64") { return "arm64" }
        if ($archEnum -eq "X64")   { return "amd64" }
    } catch {
        # PowerShell 5.1 兜底检查环境变量
    }
    $envArch = "$($env:PROCESSOR_ARCHITECTURE)$($env:PROCESSOR_ARCHITEW6432)".ToUpperInvariant()
    if ($envArch -match "ARM64") { return "arm64" }
    if ($envArch -match "AMD64") { return "amd64" }
    throw "不支持的 Windows 架构（仅官方支持 windows-amd64 / windows-arm64）: $envArch"
}

$arch = Get-WindowsArch
Write-Info "检测到系统架构: windows-$arch"

if ([string]::IsNullOrWhiteSpace($InstallDir)) {
    $InstallDir = Join-Path $env:LOCALAPPDATA "RelayMesh\Node"
}
if ([string]::IsNullOrWhiteSpace($NodeName)) {
    $NodeName = $env:COMPUTERNAME
    if ([string]::IsNullOrWhiteSpace($NodeName)) { $NodeName = "relaymesh-win-node" }
}

# 2. 获取并严格校验官方 RelayMesh-Node-Desktop-Bundle ZIP
$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("relaymesh-node-install-" + [Guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null

try {
    $zipPath = ""
    if (-not [string]::IsNullOrWhiteSpace($LocalArchive)) {
        if (-not (Test-Path -LiteralPath $LocalArchive)) {
            Write-Fail "找不到本地压缩包 -LocalArchive: $LocalArchive"
            exit 1
        }
        $zipPath = (Resolve-Path -LiteralPath $LocalArchive).Path
        if (-not [string]::IsNullOrWhiteSpace($ExpectedSha256)) {
            $actualHash = (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
            $expectHash = $ExpectedSha256.Trim().ToLowerInvariant()
            if ($actualHash -ne $expectHash) {
                Write-Fail "本地压缩包 SHA-256 校验失败！预期=$expectHash 实际=$actualHash"
                exit 1
            }
            Write-Pass "本地压缩包 SHA-256 校验通过: $actualHash"
        }
    } else {
        $assetName = "RelayMesh-Node-Desktop-Bundle-$Version-windows-$arch.zip"
        $baseUrl = if (-not [string]::IsNullOrWhiteSpace($DownloadBaseUrl)) {
            $DownloadBaseUrl.TrimEnd('/')
        } else {
            "https://github.com/$Repo/releases/download/node-v$Version"
        }
        $archiveUrl = "$baseUrl/$assetName"
        $sumsUrl    = "$baseUrl/SHA256SUMS.txt"

        $zipPath  = Join-Path $tmpDir $assetName
        $sumsPath = Join-Path $tmpDir "SHA256SUMS.txt"

        Write-Info "正在下载官方桌面双程序套件: $archiveUrl"
        Invoke-WebRequest -Uri $archiveUrl -OutFile $zipPath -UseBasicParsing

        Write-Info "正在下载官方校验清单: $sumsUrl"
        Invoke-WebRequest -Uri $sumsUrl -OutFile $sumsPath -UseBasicParsing

        $expectedHash = ""
        foreach ($line in (Get-Content -LiteralPath $sumsPath)) {
            if ($line -match '^\s*([0-9a-fA-F]{64})\s+\*?(\./)?(.+?)\s*$') {
                if ($Matches[3] -eq $assetName) {
                    $expectedHash = $Matches[1].ToLowerInvariant()
                    break
                }
            }
        }
        if ([string]::IsNullOrWhiteSpace($expectedHash)) {
            Write-Fail "SHA256SUMS.txt 中未找到 $assetName 的校验记录，已中止安装！"
            exit 1
        }
        $actualHash = (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actualHash -ne $expectedHash) {
            Write-Fail "SHA-256 完整性校验失败（文件可能损坏或被篡改）！"
            Write-Fail "  预期: $expectedHash"
            Write-Fail "  实际: $actualHash"
            exit 1
        }
        Write-Pass "SHA-256 校验通过 ($assetName): $actualHash"
    }

    # 3. 停止正在运行的旧进程，安全解压并解除 SmartScreen 标记
    foreach ($procName in @("relaymesh-node-service", "RelayMesh-Node-UI")) {
        $running = Get-Process -Name $procName -ErrorAction SilentlyContinue
        if ($running) {
            Write-Info "正在平滑停止运行中的旧进程: $procName ..."
            $running | Stop-Process -Force -ErrorAction SilentlyContinue
            Start-Sleep -Milliseconds 600
        }
    }

    # 检查是否存在 Session 0 的 Windows SCM 服务并提醒（避免远程桌面黑屏）
    $scmSvc = Get-Service -Name "RelayMeshNodeService" -ErrorAction SilentlyContinue
    if ($scmSvc -and $scmSvc.Status -eq "Running") {
        Write-Warn "检测到旧的 Windows 系统服务 RelayMeshNodeService 正在 Session 0 运行！"
        Write-Warn "Session 0 无法采集桌面画面（会导致远程桌面黑屏）。建议以管理员运行 `"$InstallDir\relaymesh-node-service.exe`" --uninstall-service 移除旧 SCM 服务。"
    }

    $extractDir = Join-Path $tmpDir "extracted"
    Write-Info "正在解压安装包..."
    Expand-Archive -LiteralPath $zipPath -DestinationPath $extractDir -Force

    $foundUi  = Get-ChildItem -Path $extractDir -Recurse -Filter "RelayMesh-Node-UI.exe" -File | Select-Object -First 1
    $foundSvc = Get-ChildItem -Path $extractDir -Recurse -Filter "relaymesh-node-service.exe" -File | Select-Object -First 1
    if (-not $foundUi -or -not $foundSvc) {
        Write-Fail "压缩包中缺少 RelayMesh-Node-UI.exe 或 relaymesh-node-service.exe，请确认使用的是官方 RelayMesh-Node-Desktop-Bundle 套件！"
        exit 1
    }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Copy-Item -LiteralPath $foundUi.FullName  -Destination (Join-Path $InstallDir "RelayMesh-Node-UI.exe") -Force
    Copy-Item -LiteralPath $foundSvc.FullName -Destination (Join-Path $InstallDir "relaymesh-node-service.exe") -Force
    $foundReadme = Get-ChildItem -Path $extractDir -Recurse -Filter "README.md" -File | Select-Object -First 1
    if ($foundReadme) {
        Copy-Item -LiteralPath $foundReadme.FullName -Destination (Join-Path $InstallDir "README.md") -Force
    }

    # 关键：解除 Windows 下载文件的 Zone.Identifier 标记，防止 SmartScreen 拦截后台服务
    Get-ChildItem -Path $InstallDir -Recurse -File | ForEach-Object {
        try { Unblock-File -LiteralPath $_.FullName -ErrorAction SilentlyContinue } catch {}
    }

    $uiExe  = Join-Path $InstallDir "RelayMesh-Node-UI.exe"
    $svcExe = Join-Path $InstallDir "relaymesh-node-service.exe"
    $binVer = (& $svcExe --version 2>$null) -join ""
    Write-Pass "已安装并解除拦截: $InstallDir ($binVer)"

    # 4. 确定配置文件路径（优先 %ProgramData%\RelayMeshNode\node-config.json，无写权限时回落到 %LocalAppData%\RelayMeshNode\node-config.json）
    if ([string]::IsNullOrWhiteSpace($ConfigPath)) {
        $progDataDir = Join-Path $env:ProgramData "RelayMeshNode"
        $canWriteProgData = $false
        try {
            New-Item -ItemType Directory -Path $progDataDir -Force | Out-Null
            $probe = Join-Path $progDataDir ".writecheck"
            [System.IO.File]::WriteAllText($probe, "ok")
            Remove-Item -LiteralPath $probe -Force -ErrorAction SilentlyContinue
            $canWriteProgData = $true
        } catch {
            $canWriteProgData = $false
        }

        if ($canWriteProgData) {
            $ConfigPath = Join-Path $progDataDir "node-config.json"
        } else {
            $localDataDir = Join-Path $env:LOCALAPPDATA "RelayMeshNode"
            New-Item -ItemType Directory -Path $localDataDir -Force | Out-Null
            $ConfigPath = Join-Path $localDataDir "node-config.json"
            Write-Info "无 %ProgramData% 写入权限（非管理员模式），自动使用用户目录配置: $ConfigPath"
        }
    } else {
        $cfgParent = Split-Path -Path $ConfigPath -Parent
        if (-not [string]::IsNullOrWhiteSpace($cfgParent)) {
            New-Item -ItemType Directory -Path $cfgParent -Force | Out-Null
        }
    }

    # 若已有配置则保留 nodeId 与 deviceCode（保证 9 位专属设备码重启/升级不变）
    $nodeId = ""
    $deviceCode = ""
    if (Test-Path -LiteralPath $ConfigPath) {
        try {
            $oldCfg = Get-Content -LiteralPath $ConfigPath -Raw | ConvertFrom-Json
            if ($oldCfg.PSObject.Properties["nodeId"] -and -not [string]::IsNullOrWhiteSpace($oldCfg.nodeId)) {
                $nodeId = [string]$oldCfg.nodeId
            }
            if ($oldCfg.PSObject.Properties["deviceCode"] -and -not [string]::IsNullOrWhiteSpace($oldCfg.deviceCode)) {
                $deviceCode = [string]$oldCfg.deviceCode
            }
        } catch {
            Write-Warn "读取旧配置失败，将重新生成新配置: $($_.Exception.Message)"
        }
    }
    if ([string]::IsNullOrWhiteSpace($nodeId)) {
        $nodeId = "node-" + [Guid]::NewGuid().ToString("N").Substring(0, 8)
    }
    if ([string]::IsNullOrWhiteSpace($deviceCode)) {
        $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
        $bytes = New-Object byte[] 9
        $rng.GetBytes($bytes)
        $digits = New-Object System.Text.StringBuilder
        [void]$digits.Append([char](49 + ($bytes[0] % 9)))  # 首位 1..9
        for ($i = 1; $i -lt 9; $i++) {
            [void]$digits.Append([char](48 + ($bytes[$i] % 10)))
        }
        $deviceCode = $digits.ToString()
        $rng.Dispose()
    }

    # 构建 tags 数组
    $tagList = @()
    if (-not [string]::IsNullOrWhiteSpace($Tags)) {
        foreach ($t in ($Tags -split ',')) {
            $trimmed = $t.Trim()
            if (-not [string]::IsNullOrWhiteSpace($trimmed)) { $tagList += $trimmed }
        }
    }
    if ($tagList.Count -eq 0) {
        $tagList = @("windows", $arch)
    }

    # 写入零信任默认 node-config.json（UTF-8 无 BOM）
    $configObj = [ordered]@{
        relayAddr            = $Relay.Trim()
        authToken            = $Token.Trim()
        nodeId               = $nodeId
        nodeName             = $NodeName.Trim()
        deviceCode           = $deviceCode
        remotePasscodePolicy = $PasscodePolicy
        region               = $Region.Trim()
        tags                 = $tagList
        pinnedSha256         = $PinSha256
        insecureSkipVerify   = $false
        allowPrivate         = [bool]$AllowPrivate
        bandwidthLimitKbps   = 0
        maxConcurrentStreams = 0
        autoConnectOnLaunch  = $true
        appPolicies          = [ordered]@{
            "exit-proxy"             = $true
            "builtin-browser"        = $true
            "builtin-remote-desktop" = [bool]$EnableRemoteDesktop
            "builtin-remote-shell"   = [bool]$EnableRemoteShell
        }
    }

    $jsonText = $configObj | ConvertTo-Json -Depth 5
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($ConfigPath, $jsonText + "`n", $utf8NoBom)
    Write-Pass "已写入零信任节点配置: $ConfigPath"
    Write-Info ("授权策略: exit-proxy=true, builtin-browser=true, builtin-remote-desktop={0}, builtin-remote-shell={1}, passcodePolicy={2}" -f `
        ([bool]$EnableRemoteDesktop).ToString().ToLowerInvariant(), `
        ([bool]$EnableRemoteShell).ToString().ToLowerInvariant(), `
        $PasscodePolicy)

    # 5. 可选注册当前用户桌面会话登录自启（HKCU:\...\Run\RelayMeshNodeService，零黑屏、免管理员 UAC）
    if ($EnableAutoStart) {
        $runRegPath = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
        $autoCmd = "`"$svcExe`" --background --config `"$ConfigPath`""
        New-Item -Path $runRegPath -Force | Out-Null
        Set-ItemProperty -Path $runRegPath -Name "RelayMeshNodeService" -Value $autoCmd
        Write-Pass "已配置用户桌面会话开机自启 (HKCU\...\Run\RelayMeshNodeService)"
    }

    # 6. 在当前桌面用户会话启动独立后台守护进程（严禁 Session 0 SCM，彻底杜绝远程桌面黑屏！）
    Write-Info "正在当前桌面用户会话启动后台守护进程: relaymesh-node-service.exe --background ..."
    $svcArgs = "--background --config `"$ConfigPath`""
    Start-Process -FilePath $svcExe -ArgumentList $svcArgs -WorkingDirectory $InstallDir -WindowStyle Hidden
    Start-Sleep -Seconds 2

    $statusRaw = (& $svcExe --status --config "$ConfigPath" 2>$null) -join "`n"
    Write-Host $statusRaw
    $svcAlive = $false
    try {
        $stObj = $statusRaw | ConvertFrom-Json
        if ($stObj.standaloneRunning -or $stObj.running) { $svcAlive = $true }
    } catch {
        $svcAlive = [bool](Get-Process -Name "relaymesh-node-service" -ErrorAction SilentlyContinue)
    }

    if (-not $svcAlive) {
        $logPath = Join-Path (Split-Path -Path $ConfigPath -Parent) "service.log"
        Write-Fail "后台守护进程未能正常存活！请检查日志: $logPath"
        exit 1
    }
    Write-Pass "relaymesh-node-service.exe 已在桌面用户会话独立运行！"

    # 7. 启动桌面控制面板 RelayMesh-Node-UI.exe
    if (-not $NoLaunchUI) {
        Write-Info "正在启动桌面管理界面 RelayMesh-Node-UI.exe ..."
        Start-Process -FilePath $uiExe -ArgumentList "--config `"$ConfigPath`"" -WorkingDirectory $InstallDir
        Write-Pass "RelayMesh-Node-UI.exe 已启动（关闭 UI 窗口不会中断后台隧道服务）。"
    }

    $fmtCode = if ($deviceCode.Length -eq 9) { "$($deviceCode.Substring(0,3)) $($deviceCode.Substring(3,3)) $($deviceCode.Substring(6,3))" } else { $deviceCode }
    Write-Host ""
    Write-Host "=== RELAYMESH WINDOWS NODE SUMMARY ==="
    Write-Host "NODE_NAME=$NodeName"
    Write-Host "NODE_ID=$nodeId"
    Write-Host "DEVICE_CODE=$fmtCode"
    Write-Host "RELAY_ADDR=$Relay"
    Write-Host "PIN_SHA256=$PinSha256"
    Write-Host "PASSCODE_POLICY=$PasscodePolicy"
    Write-Host "INSTALL_DIR=$InstallDir"
    Write-Host "CONFIG_PATH=$ConfigPath"
    Write-Host "SESSION_MODE=desktop-user-session"
    Write-Host "USER_AUTOSTART=$([bool]$EnableAutoStart)"
    Write-Host "======================================"
} finally {
    if (Test-Path -LiteralPath $tmpDir) {
        Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
