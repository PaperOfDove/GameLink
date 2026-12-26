package vlanhelper

import (
	"context"
	"fmt"
	"strings"

	"github.com/game-link/game-link/pkg/protocol"
)

// Firewall policy for the virtual adapter.
//
// The helper creates a small, fixed, deterministic rule set. Every rule is
// scoped to (a) the dedicated adapter alias "GameLink VLAN" and (b) the room's
// RFC1918 virtual subnet as RemoteAddress, on the Private profile only. There
// is no rule for Any/Public profiles and no rule without both scopes. Rules
// are named with the prefix "GameLink-VLAN-" so teardown and orphan cleanup can
// remove exactly what this extension owns and nothing else.
//
// The network location itself is switched to Private before any rule is
// created. Every failure is returned to the caller (mapped to FIREWALL_ERROR)
// and triggers rollback; nothing is silently treated as configured.

const (
	firewallRulePrefix      = "GameLink-VLAN-"
	firewallRuleGroup       = "Game Link VLAN"
	powershellExecutable    = "powershell.exe"
	firewallCleanupWildcard = "GameLink-VLAN-*"
)

// FirewallRule describes one managed inbound rule.
type FirewallRule struct {
	Name        string
	DisplayName string
	Protocol    string // TCP or UDP
	LocalPort   string // "Any" or a single port
	RemotePort  string
}

// ManagedFirewallRules returns the deterministic rule set for an enabled room.
// With discovery enabled it adds the LAN discovery ports mDNS (UDP 5353) and
// SSDP (UDP 1900) on top of the general scoped TCP and UDP inbound rules.
func ManagedFirewallRules(discovery bool) []FirewallRule {
	rules := []FirewallRule{
		{Name: firewallRulePrefix + "TCP-In", DisplayName: "Game Link VLAN - Inbound TCP (room subnet)", Protocol: "TCP", LocalPort: "Any", RemotePort: "Any"},
		{Name: firewallRulePrefix + "UDP-In", DisplayName: "Game Link VLAN - Inbound UDP (room subnet)", Protocol: "UDP", LocalPort: "Any", RemotePort: "Any"},
	}
	if discovery {
		rules = append(rules,
			FirewallRule{Name: firewallRulePrefix + "mDNS-In", DisplayName: "Game Link VLAN - mDNS discovery (UDP 5353)", Protocol: "UDP", LocalPort: "5353", RemotePort: "Any"},
			FirewallRule{Name: firewallRulePrefix + "SSDP-In", DisplayName: "Game Link VLAN - SSDP discovery (UDP 1900)", Protocol: "UDP", LocalPort: "1900", RemotePort: "Any"},
		)
	}
	return rules
}

// psQuote renders s as a PowerShell single-quoted literal.
func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func powershellCommand(description, script string) Command {
	return Command{
		Name:        powershellExecutable,
		Description: description,
		Args: []string{
			"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
			"-Command", script,
		},
	}
}

func (f *PowerShellFirewall) setPrivateScript(alias string) string {
	return "$ErrorActionPreference = 'Stop'; " +
		"for ($i = 0; $i -lt 6; $i++) { try { " +
		"Set-NetConnectionProfile -InterfaceAlias " + psQuote(alias) + " -NetworkCategory Private -ErrorAction Stop; " +
		"exit 0 } catch { if ($i -eq 5) { throw }; Start-Sleep -Milliseconds 500 } }"
}

func (f *PowerShellFirewall) deleteScript() string {
	return "$ErrorActionPreference = 'Stop'; " +
		"Get-NetFirewallRule -ErrorAction SilentlyContinue | Where-Object { $_.Name -like " + psQuote(firewallCleanupWildcard) + " } | " +
		"Remove-NetFirewallRule -ErrorAction Stop; exit 0"
}

func newRuleScript(alias, subnet string, rule FirewallRule) string {
	return "$ErrorActionPreference = 'Stop'; " +
		"New-NetFirewallRule -Name " + psQuote(rule.Name) +
		" -DisplayName " + psQuote(rule.DisplayName) +
		" -Group " + psQuote(firewallRuleGroup) +
		" -Direction Inbound -Action Allow -Enabled True -Profile Private" +
		" -Protocol " + rule.Protocol +
		" -LocalPort " + psQuote(rule.LocalPort) +
		" -RemotePort " + psQuote(rule.RemotePort) +
		" -RemoteAddress " + psQuote(subnet) +
		" -InterfaceAlias " + psQuote(alias) +
		" -ErrorAction Stop | Out-Null; exit 0"
}

// PowerShellFirewall applies firewall rules by invoking Windows PowerShell
// NetSecurity cmdlets through a CommandExecutor. Tests substitute a fake
// executor and assert the generated command lines and rollback sequence.
type PowerShellFirewall struct {
	Exec CommandExecutor
}

// NewPowerShellFirewall constructs a firewall manager.
func NewPowerShellFirewall(exec CommandExecutor) *PowerShellFirewall {
	return &PowerShellFirewall{Exec: exec}
}

func sanitizeCommandOutput(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " | ")
	s = strings.ReplaceAll(s, "\n", " | ")
	s = strings.ReplaceAll(s, "\r", " | ")
	s = strings.TrimSpace(s)
	const max = 700
	if len(s) > max {
		s = s[:max] + "...(truncated)"
	}
	return s
}

func (f *PowerShellFirewall) run(ctx context.Context, cmd Command) error {
	if f == nil || f.Exec == nil {
		return fmt.Errorf("firewall: command executor is not configured")
	}
	res, err := f.Exec.Run(ctx, cmd)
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

func (f *PowerShellFirewall) deleteManaged(ctx context.Context, description string) error {
	return f.run(ctx, powershellCommand(description, f.deleteScript()))
}

// Enable sets the adapter's network location to Private and creates the scoped
// inbound rules. Any partially created rule set is removed again on failure;
// the returned error is descriptive for IPC diagnostics.
func (f *PowerShellFirewall) Enable(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig, discovery bool) (int, error) {
	if err := cfg.Validate(); err != nil {
		return 0, fmt.Errorf("firewall: invalid lease config: %w", err)
	}
	// Remove stale rules from a previous room/session before applying new ones
	// so repeated enable/update_lease calls never duplicate or leak rules.
	if err := f.deleteManaged(ctx, "firewall remove stale rules"); err != nil {
		return 0, err
	}
	if err := f.run(ctx, powershellCommand("firewall set private network location", f.setPrivateScript(alias))); err != nil {
		return 0, err
	}
	rules := ManagedFirewallRules(discovery)
	for _, rule := range rules {
		cmd := powershellCommand("firewall add rule "+rule.Name, newRuleScript(alias, cfg.Subnet, rule))
		if err := f.run(ctx, cmd); err != nil {
			// Roll back rules created so far; keep the original error as cause.
			_ = f.deleteManaged(context.Background(), "firewall rollback rules")
			return 0, err
		}
	}
	return len(rules), nil
}

// Disable removes every rule owned by this extension. It is idempotent.
func (f *PowerShellFirewall) Disable(ctx context.Context, alias string) error {
	_ = alias
	return f.deleteManaged(ctx, "firewall remove rules")
}

// CleanupOrphans removes stale extension firewall rules at service startup or
// uninstall, regardless of which room created them.
func (f *PowerShellFirewall) CleanupOrphans(ctx context.Context, alias string) error {
	return f.Disable(ctx, alias)
}
