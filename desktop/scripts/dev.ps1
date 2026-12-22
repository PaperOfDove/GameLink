#requires -Version 5.1
<#
.SYNOPSIS
  以开发模式启动 Game Link 桌面程序（wails dev：前端热更新 + Go 后端实时编译）。

.DESCRIPTION
  需要先完成 .tools 工具链准备（scripts/bootstrap-go.ps1）并安装过 Wails CLI
  （运行一次 scripts/build.ps1 会自动安装到 .tools/bin/wails.exe）。
  wails dev 会启动 Vite 开发服务器并打开一个桌面窗口；窗口本身需要可用的桌面会话。

  只想在浏览器里预览界面而不启动桌面窗口时，请改用：
    cd desktop/frontend
    npm install
    npm run dev      # http://127.0.0.1:5173 （自动使用 TS Mock 适配器）
#>
$ErrorActionPreference = 'Stop'
$desktop = Split-Path -Parent $PSScriptRoot
$repo = Split-Path -Parent $desktop
$tools = Join-Path $repo '.tools'
$goRoot = Join-Path $tools 'go'
$goExe = Join-Path $goRoot 'bin\go.exe'
$wailsExe = Join-Path $tools 'bin\wails.exe'

if (-not (Test-Path $goExe)) {
    Write-Error '未找到 .tools/go。请先在仓库根运行: pwsh -NoProfile -File scripts/bootstrap-go.ps1'
    exit 1
}
if (-not (Test-Path $wailsExe)) {
    Write-Error '未找到 .tools/bin/wails.exe。请先运行: pwsh -NoProfile -File desktop/scripts/build.ps1'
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

Push-Location $desktop
try {
    & $wailsExe dev
    $code = $LASTEXITCODE
} finally {
    Pop-Location
}
exit $code
