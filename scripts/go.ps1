#requires -Version 5.1
<#
.SYNOPSIS
  使用工作区内的 Go 工具链与隔离缓存执行 go 命令。

.EXAMPLE
  pwsh -NoProfile -File scripts/go.ps1 version
  pwsh -NoProfile -File scripts/go.ps1 test ./...
  pwsh -NoProfile -File scripts/go.ps1 build ./...
#>
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$goRoot = Join-Path $root '.tools\go'
$goExe = Join-Path $goRoot 'bin\go.exe'
if (-not (Test-Path $goExe)) {
    Write-Error '未找到 .tools/go。请先运行: pwsh -NoProfile -File scripts/bootstrap-go.ps1'
    exit 1
}
$env:GOROOT = $goRoot
$env:GOTOOLCHAIN = 'local'
$env:GOPATH = Join-Path $root '.tools\gopath'
$env:GOCACHE = Join-Path $root '.tools\gocache'
$env:GOTMPDIR = Join-Path $root '.tools\tmp'
if (-not (Test-Path $env:GOTMPDIR)) { New-Item -ItemType Directory -Force -Path $env:GOTMPDIR | Out-Null }
$env:GOTELEMETRY = 'off'
# sum.golang.org 在部分网络不可达；默认改用官方镜像校验和数据库（可用环境变量覆盖）。
if (-not $env:GOSUMDB) { $env:GOSUMDB = 'sum.golang.google.cn' }
& $goExe @args
exit $LASTEXITCODE
