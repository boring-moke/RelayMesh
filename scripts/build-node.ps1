param(
    [string]$Version = "2.0.0",
    [switch]$SkipFrontend,
    [switch]$AllPlatforms
)

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$NodeUIRoot = Join-Path $Root "apps\node-ui"
$DistDir = Join-Path $Root "dist\node"
$DistServiceBins = Join-Path $DistDir "service-bins"
$ReleaseDir = Join-Path $Root "release\node"
$StageDir = Join-Path $ReleaseDir "_stage"

$Commit = "local"
try {
    $gitHash = git -C $Root rev-parse --short=8 HEAD 2>$null
    if ($LASTEXITCODE -eq 0 -and $gitHash) { $Commit = $gitHash.Trim() }
} catch {}
$BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$LdFlags = "-s -w -X github.com/relaymesh/relaymesh/pkg/buildinfo.Version=$Version -X github.com/relaymesh/relaymesh/pkg/buildinfo.Commit=$Commit -X github.com/relaymesh/relaymesh/pkg/buildinfo.BuildDate=$BuildDate"

New-Item -ItemType Directory -Force -Path $DistDir, $DistServiceBins, $ReleaseDir | Out-Null
Remove-Item -Recurse -Force $StageDir -ErrorAction SilentlyContinue
Get-ChildItem $ReleaseDir -File -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue

function Build-NodeServiceArchive {
    param(
        [string]$GoOS,
        [string]$GoArch,
        [string]$GoArm,
        [string]$GoMips,
        [string]$Label,
        [string]$Ext,
        [string]$ArchiveType
    )

    $pkgName = "RelayMesh-Node-Service-$Version-$Label"
    $pkgDir = Join-Path $StageDir $pkgName
    New-Item -ItemType Directory -Force -Path $pkgDir | Out-Null

    $binName = "relaymesh-node-service$Ext"
    $binPath = Join-Path $pkgDir $binName
    $env:CGO_ENABLED = "0"
    $env:GOOS = $GoOS
    $env:GOARCH = $GoArch
    if ($GoArm)  { $env:GOARM = $GoArm } else { Remove-Item Env:GOARM -ErrorAction SilentlyContinue }
    if ($GoMips) { $env:GOMIPS = $GoMips } else { Remove-Item Env:GOMIPS -ErrorAction SilentlyContinue }

    Push-Location $Root
    try {
        & go build -trimpath -ldflags "$LdFlags" -o $binPath ./cmd/node-service
        if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/node-service failed ($Label)" }
    } finally {
        Pop-Location
        Remove-Item Env:GOOS, Env:GOARCH, Env:GOARM, Env:GOMIPS, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    }

    Copy-Item (Join-Path $Root "README.md") (Join-Path $pkgDir "README.md")

    if ($ArchiveType -eq "zip") {
        Compress-Archive -Path $pkgDir -DestinationPath (Join-Path $ReleaseDir "$pkgName.zip") -Force
    } else {
        & tar -czf (Join-Path $ReleaseDir "$pkgName.tar.gz") -C $StageDir $pkgName
        if ($LASTEXITCODE -ne 0) { throw "tar failed for $pkgName" }
    }

    if ($Label -eq "windows-amd64") {
        try {
            Copy-Item -Force $binPath (Join-Path $DistDir "relaymesh-node-service.exe")
        } catch {
            Write-Warning "dist\node\relaymesh-node-service.exe is in use; release archive still updated."
        }
        Copy-Item -Force $binPath (Join-Path $DistServiceBins "relaymesh-node-service-windows-amd64.exe")
    } elseif ($Label -in @("windows-arm64", "linux-amd64", "linux-arm64", "darwin-arm64")) {
        Copy-Item -Force $binPath (Join-Path $DistServiceBins "relaymesh-node-service-$Label$Ext")
    }
    return $binPath
}

Write-Host "=== [Node 1/4] Decoupled Node UI Frontend Production Build ===" -ForegroundColor Cyan
if (-not $SkipFrontend) {
    Push-Location (Join-Path $NodeUIRoot "frontend")
    try {
        pnpm run build
        if ($LASTEXITCODE -ne 0) { throw "Node UI frontend build failed" }
    } finally {
        Pop-Location
    }
}

Write-Host "=== [Node 2/4] Cross-Compiling Independent Node Background Service (18 OS/CPU Targets) ===" -ForegroundColor Cyan
$serviceTargets = @(
    @{ goos="windows"; goarch="amd64"; goarm="";  gomips="";          label="windows-amd64"; ext=".exe"; arc="zip"   },
    @{ goos="windows"; goarch="arm64"; goarm="";  gomips="";          label="windows-arm64"; ext=".exe"; arc="zip"   },
    @{ goos="linux";   goarch="amd64"; goarm="";  gomips="";          label="linux-amd64";   ext="";     arc="targz" },
    @{ goos="linux";   goarch="arm64"; goarm="";  gomips="";          label="linux-arm64";   ext="";     arc="targz" },
    @{ goos="linux";   goarch="arm";   goarm="7"; gomips="";          label="linux-armv7";   ext="";     arc="targz" },
    @{ goos="darwin";  goarch="amd64"; goarm="";  gomips="";          label="darwin-amd64";  ext="";     arc="targz" },
    @{ goos="darwin";  goarch="arm64"; goarm="";  gomips="";          label="darwin-arm64";  ext="";     arc="targz" }
)
if ($AllPlatforms) {
    $serviceTargets += @(
        @{ goos="windows"; goarch="386";      goarm="";  gomips="";          label="windows-386";    ext=".exe"; arc="zip"   },
        @{ goos="linux";   goarch="arm";      goarm="6"; gomips="";          label="linux-armv6";    ext="";     arc="targz" },
        @{ goos="linux";   goarch="386";      goarm="";  gomips="";          label="linux-386";      ext="";     arc="targz" },
        @{ goos="linux";   goarch="riscv64";  goarm="";  gomips="";          label="linux-riscv64";  ext="";     arc="targz" },
        @{ goos="linux";   goarch="mips64le"; goarm="";  gomips="";          label="linux-mips64le"; ext="";     arc="targz" },
        @{ goos="linux";   goarch="mips64";   goarm="";  gomips="";          label="linux-mips64";   ext="";     arc="targz" },
        @{ goos="linux";   goarch="mipsle";   goarm="";  gomips="softfloat"; label="linux-mipsle";   ext="";     arc="targz" },
        @{ goos="linux";   goarch="mips";     goarm="";  gomips="softfloat"; label="linux-mips";     ext="";     arc="targz" },
        @{ goos="freebsd"; goarch="amd64";    goarm="";  gomips="";          label="freebsd-amd64";  ext="";     arc="targz" },
        @{ goos="freebsd"; goarch="arm64";    goarm="";  gomips="";          label="freebsd-arm64";  ext="";     arc="targz" },
        @{ goos="openbsd"; goarch="amd64";    goarm="";  gomips="";          label="openbsd-amd64";  ext="";     arc="targz" }
    )
}

$svcBinPaths = @{}
foreach ($t in $serviceTargets) {
    Write-Host "  -> node-service $($t.label)"
    $svcBinPaths[$t.label] = Build-NodeServiceArchive -GoOS $t.goos -GoArch $t.goarch -GoArm $t.goarm -GoMips $t.gomips -Label $t.label -Ext $t.ext -ArchiveType $t.arc
}

Write-Host "=== [Node 3/4] Building Independent Node Desktop UI (Zero In-Process Tunnel) ===" -ForegroundColor Cyan
Push-Location $NodeUIRoot
try {
    wails build -clean -s -skipbindings -platform windows/amd64 -ldflags "$LdFlags" -o RelayMesh-Node-UI.exe
    if ($LASTEXITCODE -ne 0) { throw "wails build RelayMesh-Node-UI.exe (amd64) failed" }

    try {
        Copy-Item -Force (Join-Path $NodeUIRoot "build\bin\RelayMesh-Node-UI.exe") (Join-Path $DistDir "RelayMesh-Node-UI.exe")
    } catch {
        Write-Warning "dist\node\RelayMesh-Node-UI.exe is in use; updated release archives."
    }

    $uiOnlyName = "RelayMesh-Node-UI-$Version-windows-amd64"
    $uiOnlyDir = Join-Path $StageDir $uiOnlyName
    New-Item -ItemType Directory -Force -Path $uiOnlyDir | Out-Null
    Copy-Item (Join-Path $NodeUIRoot "build\bin\RelayMesh-Node-UI.exe") (Join-Path $uiOnlyDir "RelayMesh-Node-UI.exe")
    Copy-Item (Join-Path $Root "README.md") (Join-Path $uiOnlyDir "README.md")
    Compress-Archive -Path $uiOnlyDir -DestinationPath (Join-Path $ReleaseDir "$uiOnlyName.zip") -Force

    $bundleName = "RelayMesh-Node-Desktop-Bundle-$Version-windows-amd64"
    $bundleDir = Join-Path $StageDir $bundleName
    New-Item -ItemType Directory -Force -Path $bundleDir | Out-Null
    Copy-Item (Join-Path $NodeUIRoot "build\bin\RelayMesh-Node-UI.exe") (Join-Path $bundleDir "RelayMesh-Node-UI.exe")
    Copy-Item $svcBinPaths["windows-amd64"] (Join-Path $bundleDir "relaymesh-node-service.exe")
    Copy-Item (Join-Path $Root "README.md") (Join-Path $bundleDir "README.md")
    Compress-Archive -Path $bundleDir -DestinationPath (Join-Path $ReleaseDir "$bundleName.zip") -Force

    if ($AllPlatforms) {
        wails build -clean -s -skipbindings -platform windows/arm64 -ldflags "$LdFlags" -o RelayMesh-Node-UI-arm64.exe
        if ($LASTEXITCODE -ne 0) { throw "wails build RelayMesh-Node-UI.exe (arm64) failed" }

        $uiArmName = "RelayMesh-Node-UI-$Version-windows-arm64"
        $uiArmDir = Join-Path $StageDir $uiArmName
        New-Item -ItemType Directory -Force -Path $uiArmDir | Out-Null
        Copy-Item (Join-Path $NodeUIRoot "build\bin\RelayMesh-Node-UI-arm64.exe") (Join-Path $uiArmDir "RelayMesh-Node-UI.exe")
        Copy-Item (Join-Path $Root "README.md") (Join-Path $uiArmDir "README.md")
        Compress-Archive -Path $uiArmDir -DestinationPath (Join-Path $ReleaseDir "$uiArmName.zip") -Force

        $bundleArmName = "RelayMesh-Node-Desktop-Bundle-$Version-windows-arm64"
        $bundleArmDir = Join-Path $StageDir $bundleArmName
        New-Item -ItemType Directory -Force -Path $bundleArmDir | Out-Null
        Copy-Item (Join-Path $NodeUIRoot "build\bin\RelayMesh-Node-UI-arm64.exe") (Join-Path $bundleArmDir "RelayMesh-Node-UI.exe")
        Copy-Item $svcBinPaths["windows-arm64"] (Join-Path $bundleArmDir "relaymesh-node-service.exe")
        Copy-Item (Join-Path $Root "README.md") (Join-Path $bundleArmDir "README.md")
        Compress-Archive -Path $bundleArmDir -DestinationPath (Join-Path $ReleaseDir "$bundleArmName.zip") -Force

        # Keep host amd64 binary in apps\node-ui\build\bin\RelayMesh-Node-UI.exe
        wails build -clean -s -skipbindings -platform windows/amd64 -ldflags "$LdFlags" -o RelayMesh-Node-UI.exe
    }
} finally {
    Pop-Location
}

Write-Host "=== [Node 3.5/4] Syncing Built Frontend Assets to Node Mobile Projects (Android & iOS) ===" -ForegroundColor Cyan
$nodeWebDist = Join-Path $NodeUIRoot "frontend\dist"
if (Test-Path $nodeWebDist) {
    foreach ($mobileWebTarget in @(
        (Join-Path $Root "mobile\node-android\app\src\main\assets\web"),
        (Join-Path $Root "mobile\node-ios\WebAssets")
    )) {
        Remove-Item -Recurse -Force $mobileWebTarget -ErrorAction SilentlyContinue
        New-Item -ItemType Directory -Force -Path $mobileWebTarget | Out-Null
        Copy-Item -Recurse -Force "$nodeWebDist\*" $mobileWebTarget
    }
}

Remove-Item -Recurse -Force $StageDir -ErrorAction SilentlyContinue

Write-Host "=== [Node 4/4] Generating Node SHA256SUMS.txt ===" -ForegroundColor Green
$sumLines = @()
Get-ChildItem $ReleaseDir -File | Sort-Object Name | ForEach-Object {
    $hash = (Get-FileHash -Path $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    $sumLines += "$hash  $($_.Name)"
}
[System.IO.File]::WriteAllLines((Join-Path $ReleaseDir "SHA256SUMS.txt"), $sumLines, (New-Object System.Text.UTF8Encoding $false))

Get-ChildItem $ReleaseDir -File | Format-Table Name, @{Label="Size (MB)"; Expression={[math]::Round($_.Length / 1MB, 2)}}
