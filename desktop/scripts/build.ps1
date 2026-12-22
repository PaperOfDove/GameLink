#requires -Version 5.1
<#
.SYNOPSIS
  构建 Game Link（鸽链）Windows 桌面客户端单 exe（Wails v2 + 内嵌前端 + 真实客户端核心）。

.DESCRIPTION
  使用仓库根 .tools 下的隔离 Go 1.27.5 工具链与 Wails CLI v2.17.4：
    1. 前端：npm ci（可选跳过）+ npm run build（tsc --noEmit && vite build → frontend/dist）
    2. 桌面：wails build -platform windows/amd64（production，内嵌 frontend/dist；
       后端 live_backend.go 经 client.Manager 真实连接中继服务器，Windows DPAPI 保存密钥）
    3. 产物：desktop/build/bin/GameLink.exe，并复制到仓库根 dist/GameLink.exe

  首次使用前，如 .tools 不存在，请先在仓库根运行：
    pwsh -NoProfile -File scripts/bootstrap-go.ps1

  本脚本会在缺少 .tools/bin/wails.exe 时自动 `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4`。
  网络受限时可用环境变量覆盖：GOPROXY（默认 https://goproxy.cn,direct）。

.EXAMPLE
  pwsh -NoProfile -File desktop/scripts/build.ps1

.EXAMPLE
  pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall -SkipFrontend
#>
[CmdletBinding()]
param(
    [switch]$SkipFrontend,
    [switch]$SkipInstall,
    [switch]$NoDistCopy
)
$ErrorActionPreference = 'Stop'
$desktop = Split-Path -Parent $PSScriptRoot
$repo = Split-Path -Parent $desktop
$tools = Join-Path $repo '.tools'
$goRoot = Join-Path $tools 'go'
$goExe = Join-Path $goRoot 'bin\go.exe'
$wailsExe = Join-Path $tools 'bin\wails.exe'
$wailsVersion = 'v2.17.4'

if (-not (Test-Path $goExe)) {
    Write-Error '未找到 .tools/go。请先在仓库根运行: pwsh -NoProfile -File scripts/bootstrap-go.ps1'
    exit 1
}

# 与仓库根 scripts/go.ps1 相同的隔离工具链环境（不污染系统环境）。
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

# Wails CLI 固定在 .tools/bin（被 .gitignore 忽略，不进入仓库）。
if (-not (Test-Path $wailsExe)) {
    Write-Host "[info] 未找到 .tools/bin/wails.exe，安装 Wails CLI $wailsVersion ..."
    $env:GOBIN = Join-Path $tools 'bin'
    & $goExe install "github.com/wailsapp/wails/v2/cmd/wails@$wailsVersion"
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path $wailsExe)) {
        Write-Error 'Wails CLI 安装失败，请检查网络或 GOPROXY 后重试。'
        exit 1
    }
}

$nodeOk = $null -ne (Get-Command npm -ErrorAction SilentlyContinue)
Push-Location $desktop
try {
    $frontend = Join-Path $desktop 'frontend'
    $distIndex = Join-Path $frontend 'dist\index.html'

    if (-not $SkipFrontend) {
        if (-not $nodeOk) { Write-Error '未找到 npm（需要 Node.js 22+）。'; exit 1 }
        Push-Location $frontend
        try {
            $hasModules = Test-Path (Join-Path $frontend 'node_modules')
            if (-not $SkipInstall -or -not $hasModules) {
                Write-Host '[1/3] 安装前端依赖（npm ci）...'
                & npm ci
                if ($LASTEXITCODE -ne 0) { Write-Error 'npm ci 失败。'; exit 1 }
            } else {
                Write-Host '[1/3] 跳过 npm ci（-SkipInstall）。'
            }
            Write-Host '[2/3] 构建内嵌前端（tsc --noEmit && vite build）...'
            & npm run build
            if ($LASTEXITCODE -ne 0) { Write-Error '前端构建失败。'; exit 1 }
        } finally {
            Pop-Location
        }
    } else {
        if (-not (Test-Path $distIndex)) {
            Write-Error 'frontend/dist 不存在，无法使用 -SkipFrontend；请先运行 npm run build 或去掉该开关。'
            exit 1
        }
        Write-Host '[1-2/3] 跳过前端构建（-SkipFrontend），使用现有的 frontend/dist。'
    }

    Write-Host '[3/3] 编译 Wails 桌面程序（windows/amd64，production，内嵌 frontend/dist）...'
    & $wailsExe build -clean -platform windows/amd64 -o GameLink.exe -s -skipbindings -trimpath -v 1
    if ($LASTEXITCODE -ne 0) {
        Write-Error 'Wails 构建失败。'
        exit 1
    }

    $built = Join-Path $desktop 'build\bin\GameLink.exe'
    if (-not (Test-Path $built)) {
        Write-Error "构建产物不存在：$built"
        exit 1
    }

    $artifact = $built
    if (-not $NoDistCopy) {
        $distDir = Join-Path $repo 'dist'
        New-Item -ItemType Directory -Force -Path $distDir | Out-Null
        $distExe = Join-Path $distDir 'GameLink.exe'
        Copy-Item -Path $built -Destination $distExe -Force
        $artifact = $distExe
    }

    $sizeMB = [math]::Round((Get-Item $artifact).Length / 1MB, 2)
    $sha256 = (Get-FileHash -Path $artifact -Algorithm SHA256).Hash.ToLowerInvariant()
    Write-Host ''
    Write-Host "[ok] 构建完成：$artifact ($sizeMB MB)"
    Write-Host "[ok] SHA-256：$sha256"
    Write-Host '[i] 运行要求：Windows 10 2004 (19041) 及以上 / Windows 11，已安装 Microsoft Edge WebView2 Runtime；普通用户权限即可，无需管理员。'
    Write-Host '[i] 真实模式：默认数据目录 %APPDATA%\GameLink（可用环境变量 GAMELINK_DATA_DIR 覆盖，用于隔离测试/便携运行）；敏感凭据由 Windows DPAPI 加密保存在数据目录的 secrets.dat。'
} finally {
    Pop-Location
}
exit 0
