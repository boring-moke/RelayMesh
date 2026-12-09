param(
    [string]$Version = "2.0.0",
    [switch]$SkipFrontend,
    [switch]$AllPlatforms
)

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $PSScriptRoot
$DistDir = Join-Path $Root "dist\master"
$ReleaseDir = Join-Path $Root "release\master"
$StageDir = Join-Path $ReleaseDir "_stage"

$Commit = "local"
try {
    $gitHash = git -C $Root rev-parse --short=8 HEAD 2>$null
    if ($LASTEXITCODE -eq 0 -and $gitHash) { $Commit = $gitHash.Trim() }
} catch {}
$BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$LdFlags = "-s -w -X github.com/relaymesh/relaymesh/pkg/buildinfo.Version=$Version -X github.com/relaymesh/relaymesh/pkg/buildinfo.Commit=$Commit -X github.com/relaymesh/relaymesh/pkg/buildinfo.BuildDate=$BuildDate"

New-Item -ItemType Directory -Force -Path $DistDir, $ReleaseDir | Out-Null
Remove-Item -Recurse -Force $StageDir -ErrorAction SilentlyContinue
Get-ChildItem $ReleaseDir -File -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue

function Build-MasterArchive {
    param(
        [string]$PkgCmd,
        [string]$BinBase,
        [string]$ArchivePrefix,
        [string]$GoOS,
        [string]$GoArch,
        [string]$GoArm,
        [string]$Label,
        [string]$Ext,
        [string]$ArchiveType
    )

    $pkgName = "$ArchivePrefix-$Version-$Label"
    $pkgDir = Join-Path $StageDir $pkgName
    New-Item -ItemType Directory -Force -Path $pkgDir | Out-Null

    $binPath = Join-Path $pkgDir "$BinBase$Ext"
    $env:CGO_ENABLED = "0"
    $env:GOOS = $GoOS
    $env:GOARCH = $GoArch
    if ($GoArm) { $env:GOARM = $GoArm } else { Remove-Item Env:GOARM -ErrorAction SilentlyContinue }

    Push-Location $Root
    try {
        & go build -trimpath -ldflags "$LdFlags" -o $binPath $PkgCmd
        if ($LASTEXITCODE -ne 0) { throw "go build failed for $PkgCmd ($Label)" }
    } finally {
        Pop-Location
        Remove-Item Env:GOOS, Env:GOARCH, Env:GOARM, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    }

    Copy-Item (Join-Path $Root "README.md") (Join-Path $pkgDir "README.md")

    if ($ArchiveType -eq "zip") {
        $archivePath = Join-Path $ReleaseDir "$pkgName.zip"
        Compress-Archive -Path $pkgDir -DestinationPath $archivePath -Force
    } else {
        $archivePath = Join-Path $ReleaseDir "$pkgName.tar.gz"
        & tar -czf $archivePath -C $StageDir $pkgName
        if ($LASTEXITCODE -ne 0) { throw "tar failed for $pkgName" }
    }

    if ($Label -in @("windows-amd64", "linux-amd64", "linux-arm64")) {
        Copy-Item -Force $binPath (Join-Path $DistDir "$BinBase-$Label$Ext")
    }
}

Write-Host "=== [Master 1/4] Master Console Frontend Production Build ===" -ForegroundColor Cyan
if (-not $SkipFrontend) {
    Push-Location (Join-Path $Root "frontend")
    try {
        pnpm run build
        if ($LASTEXITCODE -ne 0) { throw "Master frontend build failed" }
    } finally {
        Pop-Location
    }
}

Write-Host "=== [Master 2/4] Cross-Compiling Official Relay Server & Local Daemon (10 OS/CPU Targets) ===" -ForegroundColor Cyan
$serverTargets = @(
    @{ goos="linux";   goarch="amd64"; goarm="";  label="linux-amd64";   ext="";     arc="targz" },
    @{ goos="linux";   goarch="arm64"; goarm="";  label="linux-arm64";   ext="";     arc="targz" },
    @{ goos="windows"; goarch="amd64"; goarm="";  label="windows-amd64"; ext=".exe"; arc="zip"   },
    @{ goos="darwin";  goarch="arm64"; goarm="";  label="darwin-arm64";  ext="";     arc="targz" }
)
if ($AllPlatforms) {
    $serverTargets += @(
        @{ goos="linux";   goarch="arm";   goarm="7"; label="linux-armv7";   ext="";     arc="targz" },
        @{ goos="linux";   goarch="386";   goarm="";  label="linux-386";     ext="";     arc="targz" },
        @{ goos="windows"; goarch="arm64"; goarm="";  label="windows-arm64"; ext=".exe"; arc="zip"   },
        @{ goos="darwin";  goarch="amd64"; goarm="";  label="darwin-amd64";  ext="";     arc="targz" },
        @{ goos="freebsd"; goarch="amd64"; goarm="";  label="freebsd-amd64"; ext="";     arc="targz" },
        @{ goos="freebsd"; goarch="arm64"; goarm="";  label="freebsd-arm64"; ext="";     arc="targz" }
    )
}
foreach ($t in $serverTargets) {
    Write-Host "  -> relay-server $($t.label)"
    Build-MasterArchive -PkgCmd "./cmd/relay-server" -BinBase "relaymesh-relay-server" -ArchivePrefix "relaymesh-relay-server" -GoOS $t.goos -GoArch $t.goarch -GoArm $t.goarm -Label $t.label -Ext $t.ext -ArchiveType $t.arc
}

$daemonTargets = @(
    @{ goos="windows"; goarch="amd64"; goarm="";  label="windows-amd64"; ext=".exe"; arc="zip"   },
    @{ goos="windows"; goarch="arm64"; goarm="";  label="windows-arm64"; ext=".exe"; arc="zip"   },
    @{ goos="linux";   goarch="amd64"; goarm="";  label="linux-amd64";   ext="";     arc="targz" },
    @{ goos="linux";   goarch="arm64"; goarm="";  label="linux-arm64";   ext="";     arc="targz" },
    @{ goos="darwin";  goarch="arm64"; goarm="";  label="darwin-arm64";  ext="";     arc="targz" }
)
if ($AllPlatforms) {
    $daemonTargets += @(
        @{ goos="linux";   goarch="arm";   goarm="7"; label="linux-armv7";   ext="";     arc="targz" },
        @{ goos="linux";   goarch="386";   goarm="";  label="linux-386";     ext="";     arc="targz" },
        @{ goos="darwin";  goarch="amd64"; goarm="";  label="darwin-amd64";  ext="";     arc="targz" },
        @{ goos="freebsd"; goarch="amd64"; goarm="";  label="freebsd-amd64"; ext="";     arc="targz" },
        @{ goos="freebsd"; goarch="arm64"; goarm="";  label="freebsd-arm64"; ext="";     arc="targz" }
    )
}
foreach ($t in $daemonTargets) {
    Write-Host "  -> local-daemon $($t.label)"
    Build-MasterArchive -PkgCmd "./cmd/local-daemon" -BinBase "relaymesh-local-daemon" -ArchivePrefix "relaymesh-local-daemon" -GoOS $t.goos -GoArch $t.goarch -GoArm $t.goarm -Label $t.label -Ext $t.ext -ArchiveType $t.arc
}

Write-Host "=== [Master 3/4] Building Official Native Master Desktop Console (Zero Electron) ===" -ForegroundColor Cyan
Push-Location $Root
try {
    wails build -clean -s -skipbindings -platform windows/amd64 -ldflags "$LdFlags" -o RelayMesh.exe
    if ($LASTEXITCODE -ne 0) { throw "wails build RelayMesh.exe (amd64) failed" }
    $deskName = "RelayMesh-Master-Desktop-$Version-windows-amd64"
    $deskDir = Join-Path $StageDir $deskName
    New-Item -ItemType Directory -Force -Path $deskDir | Out-Null
    Copy-Item (Join-Path $Root "build\bin\RelayMesh.exe") (Join-Path $deskDir "RelayMesh.exe")
    try {
        Copy-Item -Force (Join-Path $Root "build\bin\RelayMesh.exe") (Join-Path $DistDir "RelayMesh.exe")
    } catch {
        Write-Warning "dist\master\RelayMesh.exe is currently in use; updated build\bin\RelayMesh.exe and release archive."
    }
    Copy-Item (Join-Path $Root "README.md") (Join-Path $deskDir "README.md")
    Compress-Archive -Path $deskDir -DestinationPath (Join-Path $ReleaseDir "$deskName.zip") -Force

    if ($AllPlatforms) {
        wails build -clean -s -skipbindings -platform windows/arm64 -ldflags "$LdFlags" -o RelayMesh-arm64.exe
        if ($LASTEXITCODE -ne 0) { throw "wails build RelayMesh.exe (arm64) failed" }
        $armName = "RelayMesh-Master-Desktop-$Version-windows-arm64"
        $armDir = Join-Path $StageDir $armName
        New-Item -ItemType Directory -Force -Path $armDir | Out-Null
        Copy-Item (Join-Path $Root "build\bin\RelayMesh-arm64.exe") (Join-Path $armDir "RelayMesh.exe")
        Copy-Item (Join-Path $Root "README.md") (Join-Path $armDir "README.md")
        Compress-Archive -Path $armDir -DestinationPath (Join-Path $ReleaseDir "$armName.zip") -Force
        wails build -clean -s -skipbindings -platform windows/amd64 -ldflags "$LdFlags" -o RelayMesh.exe
    }
} finally {
    Pop-Location
}

Write-Host "=== [Master 3.5/4] Syncing Built Frontend Assets to Master Mobile Projects (Android & iOS) ===" -ForegroundColor Cyan
$masterWebDist = Join-Path $Root "frontend\dist"
if (Test-Path $masterWebDist) {
    foreach ($mobileWebTarget in @(
        (Join-Path $Root "mobile\master-android\app\src\main\assets\web"),
        (Join-Path $Root "mobile\master-ios\WebAssets")
    )) {
        Remove-Item -Recurse -Force $mobileWebTarget -ErrorAction SilentlyContinue
        New-Item -ItemType Directory -Force -Path $mobileWebTarget | Out-Null
        Copy-Item -Recurse -Force "$masterWebDist\*" $mobileWebTarget
    }
}

Remove-Item -Recurse -Force $StageDir -ErrorAction SilentlyContinue

Write-Host "=== [Master 4/4] Generating Master SHA256SUMS.txt ===" -ForegroundColor Green
$sumLines = @()
Get-ChildItem $ReleaseDir -File | Sort-Object Name | ForEach-Object {
    $hash = (Get-FileHash -Path $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    $sumLines += "$hash  $($_.Name)"
}
[System.IO.File]::WriteAllLines((Join-Path $ReleaseDir "SHA256SUMS.txt"), $sumLines, (New-Object System.Text.UTF8Encoding $false))

Get-ChildItem $ReleaseDir -File | Format-Table Name, @{Label="Size (MB)"; Expression={[math]::Round($_.Length / 1MB, 2)}}
