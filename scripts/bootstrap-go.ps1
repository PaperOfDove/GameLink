#requires -Version 5.1
<#
.SYNOPSIS
  下载并校验固定版本的 Go 工具链到 .tools/go（已被 .gitignore 忽略）。

.DESCRIPTION
  版本与官方 SHA-256 来自 https://go.dev/dl/?mode=json。
  工具链、模块缓存与构建缓存都留在工作区内，不写入用户目录。
 升级工具链时同时修改本脚本、go.mod 的 go 指令与本地技术归档 docs-internal/docs/development.md。

.EXAMPLE
  pwsh -NoProfile -File scripts/bootstrap-go.ps1
  pwsh -NoProfile -File scripts/bootstrap-go.ps1 -Force
#>
[CmdletBinding()]
param(
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$GoVersion = 'go1.27.5'
$GoPlatform = 'windows-amd64'
$GoArchive = "$GoVersion.$GoPlatform.zip"
$GoSHA256 = 'd32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847'
$GoURL = "https://go.dev/dl/$GoArchive"

$root = Split-Path -Parent $PSScriptRoot
$toolsDir = Join-Path $root '.tools'
$goRoot = Join-Path $toolsDir 'go'
$goExe = Join-Path $goRoot 'bin\go.exe'
$expectedVersion = "go version $GoVersion windows/amd64"

if ((Test-Path $goExe) -and -not $Force) {
    $current = (& $goExe version 2>$null | Out-String).Trim()
    if ($current -eq $expectedVersion) {
        Write-Host "[ok] Go $GoVersion 已就绪: $goExe"
        exit 0
    }
    Write-Host "[info] 现有工具链为 '$current'，需要 $GoVersion，重新安装。"
}

$downloadsDir = Join-Path $toolsDir 'downloads'
$archive = Join-Path $downloadsDir $GoArchive
New-Item -ItemType Directory -Force -Path $downloadsDir | Out-Null
New-Item -ItemType Directory -Force -Path $toolsDir | Out-Null

function Get-Sha256([string]$Path) {
    return (Get-FileHash -Algorithm SHA256 -Path $Path).Hash.ToLowerInvariant()
}

$needDownload = $true
if (Test-Path $archive) {
    if ((Get-Sha256 $archive) -eq $GoSHA256) {
        $needDownload = $false
    } else {
        Remove-Item -Force $archive
    }
}

if ($needDownload) {
    Write-Host "[info] 下载 $GoURL"
    $curl = Get-Command 'curl.exe' -ErrorAction SilentlyContinue
    if ($curl) {
        & $curl.Source -fsSL --retry 3 --connect-timeout 20 -o $archive $GoURL
        if ($LASTEXITCODE -ne 0) { throw "下载失败 (curl exit $LASTEXITCODE): $GoURL" }
    } else {
        Invoke-WebRequest -Uri $GoURL -OutFile $archive -UseBasicParsing
    }
}

$actual = Get-Sha256 $archive
if ($actual -ne $GoSHA256) {
    Remove-Item -Force $archive -ErrorAction SilentlyContinue
    throw "SHA-256 校验失败: 期望 $GoSHA256, 实际 $actual"
}
Write-Host "[ok] SHA-256 校验通过: $GoArchive"

$stage = Join-Path $toolsDir 'stage'
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

$tar = Get-Command 'tar.exe' -ErrorAction SilentlyContinue
if ($tar) {
    & $tar.Source -xf $archive -C $stage
    if ($LASTEXITCODE -ne 0) { throw "解压失败 (tar exit $LASTEXITCODE)" }
} else {
    Expand-Archive -Path $archive -DestinationPath $stage -Force
}

$extracted = Join-Path $stage 'go'
if (-not (Test-Path (Join-Path $extracted 'bin\go.exe'))) {
    throw "压缩包结构异常: 未找到 go/bin/go.exe"
}
if (Test-Path $goRoot) { Remove-Item -Recurse -Force $goRoot }
Move-Item -Path $extracted -Destination $goRoot
Remove-Item -Recurse -Force $stage

$versionLine = (& $goExe version | Out-String).Trim()
if ($versionLine -ne $expectedVersion) {
    throw "安装后版本不符: $versionLine"
}
Write-Host "[ok] 已安装 Go 到 .tools/go ($versionLine)。后续用 scripts/go.ps1 调用。"
