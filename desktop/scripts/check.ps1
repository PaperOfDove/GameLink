#requires -Version 5.1
<#
.SYNOPSIS
  Game Link 桌面端本地质量门：前端类型检查 / 单元测试 / 构建 + Go gofmt / vet / test。

.DESCRIPTION
  仅覆盖 desktop/（独立 Go module + Vite 前端），不修改根模块。
  运行前需已执行过 `npm ci`（或先运行一次 build.ps1 / 在 desktop/frontend 下 npm install）。

.EXAMPLE
  pwsh -NoProfile -File desktop/scripts/check.ps1
#>
$ErrorActionPreference = 'Stop'
$desktop = Split-Path -Parent $PSScriptRoot
$repo = Split-Path -Parent $desktop
$tools = Join-Path $repo '.tools'
$goRoot = Join-Path $tools 'go'
$goExe = Join-Path $goRoot 'bin\go.exe'
$gofmtExe = Join-Path $goRoot 'bin\gofmt.exe'
$frontend = Join-Path $desktop 'frontend'

if (-not (Test-Path $goExe)) {
    Write-Error '未找到 .tools/go。请先在仓库根运行: pwsh -NoProfile -File scripts/bootstrap-go.ps1'
    exit 1
}
if (-not (Test-Path (Join-Path $frontend 'node_modules'))) {
    Write-Error '未找到 desktop/frontend/node_modules。请先在 desktop/frontend 运行 npm ci。'
    exit 1
}

$env:GOROOT = $goRoot
$env:GOTOOLCHAIN = 'local'
$env:GOPATH = Join-Path $tools 'gopath'
$env:GOCACHE = Join-Path $tools 'gocache'
$env:GOTMPDIR = Join-Path $tools 'tmp'
if (-not (Test-Path $env:GOTMPDIR)) { New-Item -ItemType Directory -Force -Path $env:GOTMPDIR | Out-Null }
$env:GOTELEMETRY = 'off'
if (-not $env:GOSUMDB) { $env:GOSUMDB = 'sum.golang.google.cn' }
if (-not $env:GOPROXY) { $env:GOPROXY = 'https://goproxy.cn,direct' }
$env:Path = "$goRoot\bin;$tools\bin;$env:Path"

Push-Location $frontend
try {
    Write-Host '[1/5] 前端类型检查（tsc --noEmit）...'
    & npm run typecheck
    if ($LASTEXITCODE -ne 0) { Write-Error '类型检查失败。'; exit 1 }

    Write-Host '[2/5] 前端单元测试（vitest run）...'
    & npm test
    if ($LASTEXITCODE -ne 0) { Write-Error '前端测试失败。'; exit 1 }

    Write-Host '[3/5] 前端生产构建（vite build → dist）...'
    & npm run build
    if ($LASTEXITCODE -ne 0) { Write-Error '前端构建失败。'; exit 1 }
} finally {
    Pop-Location
}

Push-Location $desktop
try {
    Write-Host '[4/5] Go gofmt / vet / test ...'
    $bad = @(& $gofmtExe -l . | Where-Object { $_ })
    if ($bad.Count -gt 0) {
        Write-Host '[fail] 以下 Go 文件未通过 gofmt：'
        $bad | ForEach-Object { Write-Host "  $_" }
        exit 1
    }
    & $goExe vet ./...
    if ($LASTEXITCODE -ne 0) { Write-Error 'go vet 失败。'; exit 1 }
    & $goExe test ./...
    if ($LASTEXITCODE -ne 0) { Write-Error 'Go 测试失败。'; exit 1 }
} finally {
    Pop-Location
}

Write-Host '[5/5] [ok] 桌面端质量门全部通过。'
exit 0
