#requires -Version 5.1
<#
.SYNOPSIS
  虚拟局域网扩展人工验证：只读收集本机安装、服务、适配器、网络位置与防火墙规则证据。

.DESCRIPTION
  本脚本不安装/启动/停止服务，不修改适配器、注册表、防火墙或任何策略；只读取系统状态并
  可选写出报告文件。真实 Wintun/UAC/防火墙/休眠/双机发现按本地技术归档 docs-internal/extensions/virtual-lan/docs/MANUAL_VERIFICATION.md
  由测试人员手动操作并填写 NOT RUN/PASS/FAIL 记录。重复运行无副作用（仅覆盖 -OutFile）。

.PARAMETER OutFile
  可选：把报告同时写入该文本文件（UTF-8）。

.PARAMETER PackageZip
  可选：待验证的扩展候选 zip 路径；脚本只计算 SHA-256/字节数并列出 zip 条目，不解压、不执行。

.EXAMPLE
  pwsh -NoProfile -File extensions/virtual-lan/scripts/manual-verify.ps1 -PackageZip dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -OutFile .tools/tmp/manual-v050-report.txt
#>
param(
    [string]$OutFile = '',
    [string]$PackageZip = ''
)

$ErrorActionPreference = 'Continue'
$sb = New-Object System.Text.StringBuilder
function Add-Line {
    param([string]$Text = '')
    [void]$sb.AppendLine($Text)
}
function Add-Section {
    param([string]$Title, [scriptblock]$Body)
    Add-Line ''
    Add-Line ("==== " + $Title + " ====")
    try { & $Body } catch { Add-Line ("[collector error] " + $_.Exception.Message) }
}

Add-Line "Game Link virtual-lan manual verification evidence (READ-ONLY collector)"
Add-Line ("collected_at_local=" + (Get-Date).ToString('o'))
Add-Line ("computer=" + $env:COMPUTERNAME + " user=" + $env:USERNAME)

Add-Section 'operating system / architecture' {
    $os = Get-CimInstance Win32_OperatingSystem
    Add-Line ("caption=" + $os.Caption + " version=" + $os.Version + " build=" + $os.BuildNumber + " arch=" + $os.OSArchitecture)
    Add-Line ("is64bit_process=" + [Environment]::Is64BitProcess + " powershell=" + $PSVersionTable.PSVersion)
}

Add-Section 'process elevation' {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    $p = New-Object Security.Principal.WindowsPrincipal($id)
    Add-Line ("elevated_admin=" + $p.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator))
}

if ($PackageZip -ne '') {
    Add-Section 'candidate package zip (read-only)' {
        $full = [IO.Path]::GetFullPath($PackageZip)
        if (-not (Test-Path -LiteralPath $full -PathType Leaf)) { Add-Line ("missing=" + $full); return }
        $fi = Get-Item -LiteralPath $full
        Add-Line ("path=" + $full)
        Add-Line ("size=" + $fi.Length)
        Add-Line ("sha256=" + (Get-FileHash -Algorithm SHA256 -LiteralPath $full).Hash.ToLowerInvariant())
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $zip = [IO.Compression.ZipFile]::OpenRead($full)
        try {
            foreach ($e in $zip.Entries) {
                Add-Line ("entry=" + $e.FullName + " size=" + $e.Length + " compressed=" + $e.CompressedLength)
            }
        } finally { $zip.Dispose() }
    }
}

Add-Section 'HKLM registration values' {
    $k = 'HKLM:\SOFTWARE\GameLink\VlanHelper'
    if (-not (Test-Path -LiteralPath $k)) { Add-Line "registration=absent ($k)"; return }
    $v = Get-ItemProperty -LiteralPath $k
    Add-Line ("AllowedUserSid=" + $v.AllowedUserSid)
    Add-Line ("InstalledVersion=" + $v.InstalledVersion)
    Add-Line ("InstallDir=" + $v.InstallDir)
}

Add-Section 'Windows service GameLinkVlanHelper' {
    $svc = Get-Service -Name 'GameLinkVlanHelper' -ErrorAction SilentlyContinue
    if (-not $svc) { Add-Line 'service=absent'; return }
    Add-Line ("status=" + $svc.Status + " startType=" + $svc.StartType)
    $cim = Get-CimInstance Win32_Service -Filter "Name='GameLinkVlanHelper'"
    if ($cim) {
        Add-Line ("StartMode=" + $cim.StartMode + " StartName=" + $cim.StartName + " State=" + $cim.State + " ProcessId=" + $cim.ProcessId)
        Add-Line ("PathName=" + $cim.PathName)
    }
}

Add-Section 'installed helper directory' {
    $k = 'HKLM:\SOFTWARE\GameLink\VlanHelper'
    if (-not (Test-Path -LiteralPath $k)) { Add-Line 'installed_dir=unknown (no registration)'; return }
    $dir = (Get-ItemProperty -LiteralPath $k).InstallDir
    if (-not $dir -or -not (Test-Path -LiteralPath $dir -PathType Container)) { Add-Line ("installed_dir=absent: " + $dir); return }
    Add-Line ("installed_dir=" + $dir)
    Get-ChildItem -LiteralPath $dir -File | Sort-Object Name | ForEach-Object {
        Add-Line ("file=" + $_.Name + " size=" + $_.Length + " sha256=" + (Get-FileHash -Algorithm SHA256 -LiteralPath $_.FullName).Hash.ToLowerInvariant())
    }
    $statusExe = Join-Path $dir 'gamelink-vlan-helper.exe'
    if (Test-Path -LiteralPath $statusExe -PathType Leaf) {
        Add-Line '--- helper status (read-only) ---'
        try { & $statusExe status 2>&1 | ForEach-Object { Add-Line ("  " + $_) } } catch { Add-Line ("  status failed: " + $_.Exception.Message) }
    }
}

$adapter = Get-NetAdapter -Name 'GameLink VLAN' -ErrorAction SilentlyContinue
if (-not $adapter) {
    Add-Section 'virtual adapter GameLink VLAN' { Add-Line 'adapter=absent' }
} else {
    Add-Section 'virtual adapter GameLink VLAN' {
        $adapter | Select-Object Name, InterfaceDescription, ifIndex, Status, MacAddress, LinkSpeed | Format-List | Out-String | ForEach-Object { $_.TrimEnd() } | ForEach-Object { Add-Line $_ }
        Add-Line ("ifIndex=" + $adapter.ifIndex)
    }
    Add-Section 'IPv4 addresses on GameLink VLAN' {
        Get-NetIPAddress -InterfaceAlias 'GameLink VLAN' -AddressFamily IPv4 -ErrorAction SilentlyContinue |
            Select-Object IPAddress, PrefixLength, PrefixOrigin, SuffixOrigin, AddressState | Format-Table -AutoSize | Out-String -Width 220 | ForEach-Object { Add-Line $_.TrimEnd() }
        Get-NetIPAddress -InterfaceAlias 'GameLink VLAN' -AddressFamily IPv6 -ErrorAction SilentlyContinue |
            Select-Object IPAddress, PrefixLength, AddressState | Format-Table -AutoSize | Out-String -Width 200 | ForEach-Object { Add-Line $_.TrimEnd() }
    }
    Add-Section 'IPv4 interface MTU / metric / DHCP' {
        Get-NetIPInterface -InterfaceAlias 'GameLink VLAN' -AddressFamily IPv4 -ErrorAction SilentlyContinue |
            Select-Object InterfaceAlias, AddressFamily, NlMtu, InterfaceMetric, Dhcp, ConnectionState | Format-List | Out-String | ForEach-Object { Add-Line $_.TrimEnd() }
    }
    Add-Section 'adapter bindings (IPv6 must be disabled while enabled)' {
        Get-NetAdapterBinding -Name 'GameLink VLAN' -ErrorAction SilentlyContinue |
            Select-Object ComponentID, DisplayName, Enabled | Format-Table -AutoSize | Out-String -Width 200 | ForEach-Object { Add-Line $_.TrimEnd() }
    }
    Add-Section 'IPv4 routes on GameLink VLAN (must have no default route / gateway)' {
        $routes = Get-NetRoute -InterfaceIndex $adapter.ifIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue
        if (-not $routes) { Add-Line 'no IPv4 routes on adapter'; return }
        $routes | Select-Object DestinationPrefix, NextHop, RouteMetric, InterfaceMetric, PolicyStore | Format-Table -AutoSize | Out-String -Width 220 | ForEach-Object { Add-Line $_.TrimEnd() }
    }
    Add-Section 'DNS servers on GameLink VLAN (must be empty / none configured by helper)' {
        Get-DnsClientServerAddress -InterfaceAlias 'GameLink VLAN' -AddressFamily IPv4 -ErrorAction SilentlyContinue |
            Select-Object InterfaceAlias, ServerAddresses | Format-List | Out-String | ForEach-Object { Add-Line $_.TrimEnd() }
    }
    Add-Section 'network connection profile (must be Private while enabled)' {
        Get-NetConnectionProfile -InterfaceAlias 'GameLink VLAN' -ErrorAction SilentlyContinue |
            Select-Object Name, InterfaceAlias, NetworkCategory, IPv4Connectivity, IPv6Connectivity | Format-List | Out-String | ForEach-Object { Add-Line $_.TrimEnd() }
    }
}

Add-Section 'extension firewall rules GameLink-VLAN-*' {
    $rules = @(Get-NetFirewallRule -ErrorAction SilentlyContinue | Where-Object { $_.Name -like 'GameLink-VLAN-*' })
    Add-Line ("count=" + $rules.Count)
    foreach ($r in $rules) {
        Add-Line ("rule=" + $r.Name + " display=" + $r.DisplayName + " enabled=" + $r.Enabled + " direction=" + $r.Direction + " action=" + $r.Action + " profile=" + $r.Profile)
        try {
            $pf = Get-NetFirewallPortFilter -AssociatedNetFirewallRule $r -ErrorAction SilentlyContinue
            if ($pf) { Add-Line ("  portfilter protocol=" + $pf.Protocol + " localport=" + ($pf.LocalPort -join ',') + " remoteport=" + ($pf.RemotePort -join ',')) }
        } catch { Add-Line ("  portfilter error: " + $_.Exception.Message) }
        try {
            $af = Get-NetFirewallAddressFilter -AssociatedNetFirewallRule $r -ErrorAction SilentlyContinue
            if ($af) { Add-Line ("  addressfilter local=" + ($af.LocalAddress -join ',') + " remote=" + ($af.RemoteAddress -join ',')) }
        } catch { Add-Line ("  addressfilter error: " + $_.Exception.Message) }
        try {
            $ifFilter = Get-NetFirewallInterfaceFilter -AssociatedNetFirewallRule $r -ErrorAction SilentlyContinue
            if ($ifFilter) { Add-Line ("  interfacefilter=" + ($ifFilter.InterfaceAlias -join ',')) }
        } catch { Add-Line ("  interfacefilter error: " + $_.Exception.Message) }
        try {
            $af2 = Get-NetFirewallApplicationFilter -AssociatedNetFirewallRule $r -ErrorAction SilentlyContinue
            if ($af2) { Add-Line ("  applicationfilter program=" + $af2.Program) }
        } catch { Add-Line ("  applicationfilter error: " + $_.Exception.Message) }
    }
}

Add-Section 'named pipe existence (shell namespace; ACL checked separately in manual checklist)' {
    try {
        $pipes = @([IO.Directory]::GetFiles('\\.\pipe\') | Where-Object { $_ -like '*GameLinkVlanHelper*' })
        if ($pipes.Count -eq 0) { Add-Line 'pipe=not_listed_or_service_stopped' } else { $pipes | ForEach-Object { Add-Line ("pipe=" + $_) } }
    } catch { Add-Line ("pipe enumeration error: " + $_.Exception.Message) }
}

Add-Section 'recent helper event log entries (if source registered)' {
    try {
        Get-WinEvent -FilterHashtable @{ LogName = 'Application'; ProviderName = 'GameLinkVlanHelper' } -MaxEvents 15 -ErrorAction Stop |
            ForEach-Object { Add-Line ($_.TimeCreated.ToString('o') + " [" + $_.LevelDisplayName + "] " + ($_.Message -replace "`r?`n", ' | ')) }
    } catch { Add-Line ("no event log entries or source unavailable: " + $_.Exception.Message) }
}

$report = $sb.ToString()
Write-Output $report
if ($OutFile -ne '') {
    $full = [IO.Path]::GetFullPath($OutFile)
    $parent = Split-Path -Parent $full
    if ($parent -and -not (Test-Path -LiteralPath $parent)) { New-Item -ItemType Directory -Force -Path $parent | Out-Null }
    [IO.File]::WriteAllText($full, $report, [Text.UTF8Encoding]::new($false))
    Write-Host ("[manual-verify] report written: " + $full)
}
