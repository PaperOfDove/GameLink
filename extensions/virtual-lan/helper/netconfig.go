package vlanhelper

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/game-link/game-link/pkg/protocol"
)

// Adapter IPv4 configuration policy.
//
// The helper only ever configures a static IPv4 address/mask, the interface
// MTU and an explicit high interface metric on the dedicated Wintun adapter.
// It never installs a default gateway, DNS server, DHCP lease or IPv6 address.
// netsh is invoked with literal "gateway=none" and "source=static"; the IPv6
// binding is disabled through PowerShell before any address is applied.

const (
	netshExecutable = "netsh"
	// virtualAdapterMetric is deliberately far above physical adapters so the
	// virtual interface never competes for ordinary Internet routing. Only the
	// on-link virtual subnet route is expected to use it.
	virtualAdapterMetric = 4270
)

// PrefixMask converts an IPv4 prefix length (0..32) to dotted-decimal netmask.
func PrefixMask(prefixLen int) (string, error) {
	if prefixLen < 0 || prefixLen > 32 {
		return "", fmt.Errorf("invalid IPv4 prefix length %d", prefixLen)
	}
	var mask uint32
	if prefixLen > 0 {
		mask = ^uint32(0) << (32 - prefixLen)
	}
	return fmt.Sprintf("%d.%d.%d.%d", byte(mask>>24), byte(mask>>16), byte(mask>>8), byte(mask)), nil
}

func netshCommand(description string, args ...string) Command {
	return Command{Name: netshExecutable, Args: args, Description: description}
}

// IPv4ConfigureCommands returns the exact ordered command list used to apply
// the lease to alias. It is exported for tests/audits of the no-gateway,
// no-DHCP, no-DNS policy.
func IPv4ConfigureCommands(alias string, cfg protocol.IPCLeaseConfig) ([]Command, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	mask, err := PrefixMask(cfg.PrefixLen)
	if err != nil {
		return nil, err
	}
	disableIPv6 := "$ErrorActionPreference = 'Stop'; " +
		"$binding = Get-NetAdapterBinding -Name " + psQuote(alias) + " -ComponentID 'ms_tcpip6' -ErrorAction SilentlyContinue; " +
		"if ($binding) { Disable-NetAdapterBinding -Name " + psQuote(alias) + " -ComponentID 'ms_tcpip6' -ErrorAction Stop; " +
		"$binding = Get-NetAdapterBinding -Name " + psQuote(alias) + " -ComponentID 'ms_tcpip6' -ErrorAction Stop; " +
		"if ($binding.Enabled) { throw 'IPv6 binding is still enabled on the virtual adapter' } }; exit 0"
	return []Command{
		powershellCommand("adapter disable IPv6 binding", disableIPv6),
		netshCommand("adapter set static IPv4 address (no gateway)",
			"interface", "ipv4", "set", "address",
			"name="+alias, "source=static", "address="+cfg.IP, "mask="+mask, "gateway=none"),
		netshCommand("adapter set MTU",
			"interface", "ipv4", "set", "subinterface",
			"interface="+alias, "mtu="+strconv.Itoa(cfg.MTU), "store=active"),
		netshCommand("adapter set interface metric",
			"interface", "ipv4", "set", "interface",
			"interface="+alias, "metric="+strconv.Itoa(virtualAdapterMetric), "store=active"),
	}, nil
}

// IPv4ClearCommands returns the command used to remove the static address on
// disable/rollback. There is no switch back to DHCP: the address is deleted.
func IPv4ClearCommands(alias, ip string) []Command {
	if ip == "" {
		return nil
	}
	return []Command{
		netshCommand("adapter delete static IPv4 address",
			"interface", "ipv4", "delete", "address", "name="+alias, "address="+ip),
	}
}

// WindowsNetConfigurator implements AdapterConfigurator (and optional
// AdapterRemover/LinkChecker) using netsh and PowerShell via CommandExecutor.
type WindowsNetConfigurator struct {
	Exec CommandExecutor
}

// NewWindowsNetConfigurator constructs an adapter configurator.
func NewWindowsNetConfigurator(exec CommandExecutor) *WindowsNetConfigurator {
	return &WindowsNetConfigurator{Exec: exec}
}

// runCommand invokes a command and converts start/exit failures to errors.
func runCommand(ctx context.Context, exec CommandExecutor, cmd Command) error {
	if exec == nil {
		return fmt.Errorf("%s: command executor is not configured", cmd.Description)
	}
	res, err := exec.Run(ctx, cmd)
	if err != nil {
		return fmt.Errorf("%s: %v", cmd.Description, err)
	}
	if res.ExitCode != 0 {
		detail := sanitizeCommandOutput(res.Stderr)
		if detail == "" {
			detail = sanitizeCommandOutput(res.Stdout)
		}
		if detail == "" {
			detail = "no diagnostics"
		}
		return fmt.Errorf("%s failed (exit %d): %s", cmd.Description, res.ExitCode, detail)
	}
	return nil
}

// ApplyIPv4 disables the adapter IPv6 binding and applies static IPv4/mask,
// MTU and metric. It fails (returning the diagnostic) if any step fails so the
// engine can roll back instead of leaving a half-configured adapter.
func (n *WindowsNetConfigurator) ApplyIPv4(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig) ([]string, error) {
	cmds, err := IPv4ConfigureCommands(alias, cfg)
	if err != nil {
		return nil, err
	}
	for _, cmd := range cmds {
		if err := runCommand(ctx, n.Exec, cmd); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// ClearIPv4 deletes the static address that was previously applied.
func (n *WindowsNetConfigurator) ClearIPv4(ctx context.Context, alias, ip string) error {
	for _, cmd := range IPv4ClearCommands(alias, ip) {
		if err := runCommand(ctx, n.Exec, cmd); err != nil {
			return err
		}
	}
	return nil
}

// RemoveAdapter removes an orphaned "GameLink VLAN" adapter, if present.
func (n *WindowsNetConfigurator) RemoveAdapter(ctx context.Context, alias string) error {
	script := "$ErrorActionPreference = 'Stop'; " +
		"$adapter = Get-NetAdapter -Name " + psQuote(alias) + " -ErrorAction SilentlyContinue; " +
		"if ($adapter) { $adapter | Remove-NetAdapter -Confirm:$false -ErrorAction Stop }; exit 0"
	return runCommand(ctx, n.Exec, powershellCommand("adapter remove orphan", script))
}

// CheckLink verifies that the adapter exists, carries the leased IPv4 address
// and is still classified as a Private network. Used by the monitor loop after
// sleep/wake or network changes.
func (n *WindowsNetConfigurator) CheckLink(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	script := "$ErrorActionPreference = 'SilentlyContinue'; " +
		"$adapter = Get-NetAdapter -Name " + psQuote(alias) + " -ErrorAction SilentlyContinue; " +
		"if (-not $adapter) { exit 3 }; " +
		"$address = Get-NetIPAddress -InterfaceAlias " + psQuote(alias) + " -AddressFamily IPv4 | Where-Object { $_.IPAddress -eq " + psQuote(cfg.IP) + " }; " +
		"if (-not $address) { exit 4 }; " +
		"$profile = Get-NetConnectionProfile -InterfaceAlias " + psQuote(alias) + "; " +
		"if (-not $profile -or $profile.NetworkCategory -ne 'Private') { exit 5 }; exit 0"
	err := runCommand(ctx, n.Exec, powershellCommand("adapter health check", script))
	if err != nil {
		return fmt.Errorf("virtual adapter is unhealthy: %w", err)
	}
	return nil
}

// formatArgs is a small diagnostic helper used in tests to render commands.
func formatArgs(c Command) string {
	return c.Name + " " + strings.Join(c.Args, " ")
}
