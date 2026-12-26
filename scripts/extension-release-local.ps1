#requires -Version 5.1
<#
.SYNOPSIS
  本地模拟官方扩展发布流水线（不创建 GitHub Release、不推送、不改动官方 extensions/manifest.json）。

.DESCRIPTION
  等价于 .github/workflows/extension-release.yml 的 build + sign + verify 三步的本地演练：
    1) 运行 pkg/extmanifest 与 cmd/gamelink-extsign 测试；
    2) 调用 extensions/virtual-lan/scripts/build-package.ps1 构建扩展 zip（-SkipBuild 可跳过并复用已有 zip）；
    3) 用本机被忽略的签名私钥文件（默认 .tools/keys/ext-vlan-signing-key.b64）把已签名清单副本重签到
       -ManifestOut（默认 dist/extensions/manifest.signed.json），官方 extensions/manifest.json 不变；
    4) 用内嵌官方公钥（或 -PublicKeyHex 指定的测试公钥）验证清单签名与 zip 的大小/SHA-256/结构/extension.json。
  私钥只经 -key-file 传给签名工具，脚本与工具都不打印私钥/种子内容。
  act/GitHub 实际运行不在此脚本范围内；Release 创建/上传与 manifest 提交由 captain 在发布阶段执行并核验。

.EXAMPLE
  pwsh -NoProfile -File scripts/extension-release-local.ps1
  pwsh -NoProfile -File scripts/extension-release-local.ps1 -SkipBuild -KeyFile .tools/keys/ext-vlan-signing-key.b64
#>
[CmdletBinding()]
param(
    [string]$Version = '1.0.0',
    [string]$ReleaseTag = '',
    [string]$MinClientVersion = '0.2.5',
    [string]$MinServerVersion = '0.2.5',
    [string]$KeyFile = '',
    [string]$PublicKeyHex = '',
    [string]$OutDir = '',
    [string]$ManifestOut = '',
    [switch]$SkipBuild
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not $ReleaseTag) { $ReleaseTag = "ext-vlan-v$Version" }
if (-not $KeyFile) { $KeyFile = Join-Path $root '.tools\keys\ext-vlan-signing-key.b64' }
if (-not $OutDir) { $OutDir = Join-Path $root 'dist\extensions' }
if (-not $ManifestOut) { $ManifestOut = Join-Path $OutDir 'manifest.signed.json' }
$assetName = "gamelink-ext-virtual-lan-$Version.zip"
$assetPath = Join-Path $OutDir $assetName

$semver = '^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$'
if ($Version -notmatch $semver) { throw "invalid -Version (expected MAJOR.MINOR.PATCH): $Version" }
if ($MinClientVersion -notmatch $semver) { throw 'invalid -MinClientVersion (expected MAJOR.MINOR.PATCH)' }
if ($MinServerVersion -notmatch $semver) { throw 'invalid -MinServerVersion (expected MAJOR.MINOR.PATCH)' }
if ($ReleaseTag -ne "ext-vlan-v$Version") { throw "release tag must equal ext-vlan-v<version> (got: $ReleaseTag)" }
if (-not (Test-Path -LiteralPath $KeyFile)) { throw "signing key file not found: $KeyFile (its content is never printed)" }
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$go = Join-Path $PSScriptRoot 'go.ps1'

Write-Host '[local-sim] 1/4 tests: pkg/extmanifest + cmd/gamelink-extsign'
& pwsh -NoProfile -File $go test -count=1 ./pkg/extmanifest/... ./cmd/gamelink-extsign/...
if ($LASTEXITCODE -ne 0) { throw "go test failed (exit $LASTEXITCODE)" }

if ($SkipBuild) {
    if (-not (Test-Path -LiteralPath $assetPath)) { throw "-SkipBuild given but asset is missing: $assetPath" }
    Write-Host "[local-sim] 2/4 build skipped; reusing $assetPath"
} else {
    Write-Host '[local-sim] 2/4 build extension package (ext-dev build-package.ps1)'
    $pkgScript = Join-Path $root 'extensions\virtual-lan\scripts\build-package.ps1'
    if (-not (Test-Path -LiteralPath $pkgScript)) { throw "packaging script not found: $pkgScript" }
    & pwsh -NoProfile -File $pkgScript -Version $Version -OutFile $assetPath
    if ($LASTEXITCODE -ne 0) { throw "build-package.ps1 failed (exit $LASTEXITCODE)" }
    if (-not (Test-Path -LiteralPath $assetPath)) { throw "extension package was not produced: $assetPath" }
}

Write-Host '[local-sim] 3/4 sign manifest copy (official extensions/manifest.json untouched)'
$signArgs = @(
    'run', './cmd/gamelink-extsign', 'sign',
    '-in', 'extensions/manifest.json', '-out', $ManifestOut, '-create',
    '-asset', $assetPath, '-id', 'virtual-lan', '-version', $Version,
    '-release-tag', $ReleaseTag, '-asset-name', $assetName,
    '-min-client-version', $MinClientVersion, '-min-server-version', $MinServerVersion,
    '-platforms', 'windows', '-key-file', $KeyFile, '-json'
)
$signOut = & pwsh -NoProfile -File $go @signArgs
if ($LASTEXITCODE -ne 0) { throw "manifest sign failed (exit $LASTEXITCODE)" }
$signOut | Write-Host

Write-Host '[local-sim] 4/4 verify signed manifest + package (embedded official public key unless -PublicKeyHex given)'
$verifyArgs = @('run', './cmd/gamelink-extsign', 'verify', '-in', $ManifestOut, '-asset', $assetPath, '-id', 'virtual-lan', '-json')
if ($PublicKeyHex) { $verifyArgs += @('-pubkey-hex', $PublicKeyHex) }
$verifyOut = & pwsh -NoProfile -File $go @verifyArgs
if ($LASTEXITCODE -ne 0) { throw "manifest/package verify failed (exit $LASTEXITCODE)" }
$verifyOut | Write-Host

Write-Host "[local-sim] OK: asset=$assetPath"
Write-Host "[local-sim] OK: signed manifest copy=$ManifestOut (official manifest untouched; no Release/push)"
