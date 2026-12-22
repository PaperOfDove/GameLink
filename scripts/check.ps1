#requires -Version 5.1
<#
.SYNOPSIS
  本地质量门：gofmt 检查、go vet、go test、go build（仅根模块）。

.EXAMPLE
  pwsh -NoProfile -File scripts/check.ps1
#>
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$go = Join-Path $PSScriptRoot 'go.ps1'
$gofmt = Join-Path $root '.tools\go\bin\gofmt.exe'
if (-not (Test-Path $gofmt)) { Write-Error '未找到 gofmt，请先运行 scripts/bootstrap-go.ps1'; exit 1 }

# gofmt 只检查根模块内的包目录（.tools、desktop 等不计入）。
$dirs = & $go list -f '{{.Dir}}' ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$bad = @($dirs | ForEach-Object { & $gofmt -l $_ } | Where-Object { $_ })
if ($bad.Count -gt 0) {
    Write-Host '[fail] 以下文件不符合 gofmt:'
    $bad | ForEach-Object { Write-Host "  $_" }
    exit 1
}
Write-Host '[ok] gofmt'

& $go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host '[ok] go vet'

& $go test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host '[ok] go test'

& $go build ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host '[ok] go build'
