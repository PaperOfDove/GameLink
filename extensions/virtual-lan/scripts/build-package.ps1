#requires -Version 5.1
<#
.SYNOPSIS
  构建 virtual-lan 1.0.0 官方扩展候选 zip（确定性字节），不签名、不发布。

.PARAMETER Version
  扩展版本。v1 官方包仅支持 1.0.0（必须与 extension.json 一致）。

.PARAMETER OutFile
  输出 zip 路径。缺省：<repo>/dist/extensions/gamelink-ext-virtual-lan-<Version>.zip。

.PARAMETER WintunArchive
  可选：本地官方 wintun-0.14.1.zip 路径（默认从 .tools/downloads 缓存或
  https://www.wintun.net/builds/wintun-0.14.1.zip 获取；始终校验 SHA-256）。
  也可用环境变量 GAMELINK_WINTUN_ARCHIVE。

.PARAMETER SkipTests
  跳过扩展 Go 测试与 go vet（仅调试用；发布构建不要跳过）。

.PARAMETER SkipSignatureCheck
  跳过 wintun.dll 的 Authenticode 校验（SHA-256 仍强制校验；仅用于受控离线环境）。

.EXAMPLE
  pwsh -NoProfile -File extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip
#>
param(
    [string]$Version = '1.0.0',
    [string]$OutFile = '',
    [string]$WintunArchive = '',
    [switch]$SkipTests,
    [switch]$SkipSignatureCheck
)

$ErrorActionPreference = 'Stop'

try {
    $extDir = (Resolve-Path (Join-Path $PSScriptRoot '..')).ProviderPath
    $root = (Resolve-Path (Join-Path $extDir '..\..')).ProviderPath
    $goPkg = 'github.com/game-link/game-link/extensions/virtual-lan'

    # --- 固定第三方：Wintun 0.14.1 官方预编译二进制 ---
    $WintunVersion = '0.14.1'
    $WintunZipSha256 = '07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51'
    $WintunDllSha256 = 'e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce'
    $WintunLicenseSha256 = '183adac21e7d96c508c8fd34d394b7b6708bc81564ad1bad61ab66143a008cd2'

    if ($Version -notmatch '^[0-9]+\.[0-9]+\.[0-9]+$') {
        throw "Version must be strict MAJOR.MINOR.PATCH, got '$Version'"
    }
    $metaPath = Join-Path $extDir 'extension.json'
    $meta = Get-Content -Raw -Encoding UTF8 $metaPath | ConvertFrom-Json
    if ($meta.id -ne 'virtual-lan' -or $meta.version -ne $Version) {
        throw "extension.json id/version mismatch (id=$($meta.id), version=$($meta.version)); requested Version=$Version"
    }
    if ($Version -ne '1.0.0') {
        throw "v1 official package supports virtual-lan 1.0.0 only (requested $Version)"
    }

    # --- 输出路径 ---
    if ([string]::IsNullOrWhiteSpace($OutFile)) {
        $OutFile = Join-Path $root "dist/extensions/gamelink-ext-virtual-lan-$Version.zip"
    }
    if (-not [System.IO.Path]::IsPathRooted($OutFile)) {
        $OutFile = Join-Path (Get-Location).ProviderPath $OutFile
    }
    $OutFile = [System.IO.Path]::GetFullPath($OutFile)

    # --- Go 工具链：工作区 .tools/go 优先，否则 PATH 中的 go（CI） ---
    $localGo = Join-Path $root '.tools\go\bin\go.exe'
    if (Test-Path $localGo) {
        $script:goExe = $localGo
        $env:GOROOT = Join-Path $root '.tools\go'
        $env:GOTOOLCHAIN = 'local'
        $env:GOPATH = Join-Path $root '.tools\gopath'
        $env:GOCACHE = Join-Path $root '.tools\gocache'
        $env:GOTMPDIR = Join-Path $root '.tools\tmp'
        New-Item -ItemType Directory -Force -Path $env:GOTMPDIR | Out-Null
        $env:GOTELEMETRY = 'off'
        if (-not $env:GOSUMDB) { $env:GOSUMDB = 'sum.golang.google.cn' }
    } else {
        $goCmd = Get-Command go.exe -ErrorAction SilentlyContinue
        if (-not $goCmd) { $goCmd = Get-Command go -ErrorAction SilentlyContinue }
        if (-not $goCmd) { throw 'Go toolchain not found: install Go 1.27.5 (go.mod) or provide .tools/go' }
        $script:goExe = $goCmd.Source
        $env:GOTELEMETRY = 'off'
    }
    $script:repoRoot = $root
    function Invoke-Go {
        param([string[]]$GoArgs)
        & $script:goExe -C $script:repoRoot @GoArgs
        if ($LASTEXITCODE -ne 0) {
            throw "go $($GoArgs -join ' ') failed with exit code $LASTEXITCODE"
        }
    }

    Write-Host "[build-package] go=$($script:goExe) root=$root"
    if (-not $SkipTests) {
        Write-Host "[build-package] go vet + go test ./extensions/virtual-lan/..."
        Invoke-Go @('vet', './extensions/virtual-lan/...')
        Invoke-Go @('test', './extensions/virtual-lan/...', '-count=1')
    } else {
        Write-Host "[build-package] WARNING: tests/vet skipped (-SkipTests)"
    }

    # --- 暂存目录（.tools 已忽略，不进入仓库） ---
    $stagingRoot = Join-Path $root ".tools\tmp\ext-vlan-build"
    $staging = Join-Path $stagingRoot "$Version\staging"
    if (Test-Path $staging) { Remove-Item -Recurse -Force $staging }
    New-Item -ItemType Directory -Force -Path $staging | Out-Null

    # --- 构建 Windows amd64 helper（独立 exe，不编入 GameLink.exe） ---
    $helperOut = Join-Path $staging 'gamelink-vlan-helper.exe'
    $ldflags = "-s -w -buildid= -X $goPkg/helper.helperVersion=$Version"
    $oldGOOS = $env:GOOS; $oldGOARCH = $env:GOARCH; $oldCGO = $env:CGO_ENABLED
    try {
        $env:GOOS = 'windows'
        $env:GOARCH = 'amd64'
        $env:CGO_ENABLED = '0'
        Invoke-Go @('build', '-trimpath', '-buildvcs=false', '-ldflags', $ldflags, '-o', $helperOut, './extensions/virtual-lan/cmd/gamelink-vlan-helper')
    } finally {
        $env:GOOS = $oldGOOS; $env:GOARCH = $oldGOARCH; $env:CGO_ENABLED = $oldCGO
    }
    if (-not (Test-Path $helperOut) -or (Get-Item $helperOut).Length -le 0) {
        throw 'helper executable was not produced'
    }
    Write-Host "[build-package] helper built: $((Get-Item $helperOut).Length) bytes"

    # --- 获取并校验官方 Wintun ---
    $archive = ''
    if (-not [string]::IsNullOrWhiteSpace($WintunArchive)) {
        $archive = $WintunArchive
    } elseif (-not [string]::IsNullOrWhiteSpace($env:GAMELINK_WINTUN_ARCHIVE)) {
        $archive = $env:GAMELINK_WINTUN_ARCHIVE
    } else {
        $archive = Join-Path $root ".tools\downloads\wintun-$WintunVersion.zip"
        if (-not (Test-Path $archive)) {
            Write-Host "[build-package] downloading official wintun-$WintunVersion.zip"
            New-Item -ItemType Directory -Force -Path (Split-Path -Parent $archive) | Out-Null
            try {
                [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
            } catch { }
            $tmpDownload = "$archive.download"
            if (Test-Path $tmpDownload) { Remove-Item -Force $tmpDownload }
            Invoke-WebRequest -Uri "https://www.wintun.net/builds/wintun-$WintunVersion.zip" -OutFile $tmpDownload -UseBasicParsing
            Move-Item -Force $tmpDownload $archive
        }
    }
    if (-not (Test-Path $archive)) { throw "Wintun archive not found: $archive" }
    $archiveHash = (Get-FileHash -Algorithm SHA256 $archive).Hash.ToLowerInvariant()
    if ($archiveHash -ne $WintunZipSha256) {
        throw "Wintun archive SHA-256 mismatch: got $archiveHash, want $WintunZipSha256 ($archive)"
    }
    $wintunExtract = Join-Path $stagingRoot "$Version\wintun-extract"
    if (Test-Path $wintunExtract) { Remove-Item -Recurse -Force $wintunExtract }
    New-Item -ItemType Directory -Force -Path $wintunExtract | Out-Null
    Expand-Archive -Path $archive -DestinationPath $wintunExtract -Force
    $wintunDllSrc = Join-Path $wintunExtract "wintun\bin\amd64\wintun.dll"
    $wintunLicenseSrc = Join-Path $wintunExtract "wintun\LICENSE.txt"
    if (-not (Test-Path $wintunDllSrc)) { throw "wintun.dll (amd64) missing from archive $archive" }
    if (-not (Test-Path $wintunLicenseSrc)) { throw "LICENSE.txt missing from archive $archive" }
    $dllHash = (Get-FileHash -Algorithm SHA256 $wintunDllSrc).Hash.ToLowerInvariant()
    if ($dllHash -ne $WintunDllSha256) {
        throw "wintun.dll SHA-256 mismatch: got $dllHash, want $WintunDllSha256"
    }
    $licHash = (Get-FileHash -Algorithm SHA256 $wintunLicenseSrc).Hash.ToLowerInvariant()
    if ($licHash -ne $WintunLicenseSha256) {
        throw "Wintun LICENSE.txt SHA-256 mismatch: got $licHash, want $WintunLicenseSha256"
    }
    if (-not $SkipSignatureCheck) {
        $sig = Get-AuthenticodeSignature -FilePath $wintunDllSrc
        $subject = ''
        if ($sig.SignerCertificate) { $subject = $sig.SignerCertificate.Subject }
        if ($sig.Status -ne 'Valid' -or $subject -notmatch 'WireGuard LLC') {
            throw "wintun.dll Authenticode verification failed (status=$($sig.Status), subject=$subject). Pass -SkipSignatureCheck only in a controlled offline environment."
        }
        Write-Host "[build-package] wintun.dll Authenticode: Valid (WireGuard LLC)"
    } else {
        Write-Host "[build-package] WARNING: Authenticode check skipped (-SkipSignatureCheck); SHA-256 pins enforced"
    }
    Copy-Item -Force $wintunDllSrc (Join-Path $staging 'wintun.dll')

    # --- 包内其余文件 ---
    Copy-Item -Force $metaPath (Join-Path $staging 'extension.json')
    Copy-Item -Force (Join-Path $root 'LICENSE') (Join-Path $staging 'LICENSE')
    $notices = Join-Path $extDir 'third_party\THIRD_PARTY_NOTICES.txt'
    if (-not (Test-Path $notices)) { throw "missing third-party notices: $notices" }
    if (-not ((Get-Content -Raw -Encoding UTF8 $notices) -match 'Prebuilt Binaries License')) {
        throw 'third-party notices do not include the Wintun license text'
    }
    Copy-Item -Force $notices (Join-Path $staging 'THIRD_PARTY_NOTICES.txt')
    Copy-Item -Force (Join-Path $extDir 'packaging\README.txt') (Join-Path $staging 'README.txt')

    # --- 确定性 zip（根目录普通文件 only；固定顺序/时间戳/压缩级别/权限） ---
    Write-Host "[build-package] packing deterministic zip via vlan-pack -> $OutFile"
    Invoke-Go @('run', './extensions/virtual-lan/cmd/vlan-pack', '-Dir', $staging, '-Out', $OutFile)
    if (-not (Test-Path $OutFile)) { throw "expected output zip missing: $OutFile" }
    $finalHash = (Get-FileHash -Algorithm SHA256 $OutFile).Hash.ToLowerInvariant()
    $finalSize = (Get-Item $OutFile).Length
    Write-Host "[build-package] output=$OutFile"
    Write-Host "[build-package] size=$finalSize sha256=$finalHash"
    Write-Output "OUT_ZIP=$OutFile"
    Write-Output "OUT_SIZE=$finalSize"
    Write-Output "OUT_SHA256=$finalHash"
    exit 0
}
catch {
    [Console]::Error.WriteLine("build-package: $($_.Exception.Message)")
    exit 1
}
