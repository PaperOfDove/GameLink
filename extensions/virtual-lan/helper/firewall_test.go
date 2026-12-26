package vlanhelper

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/protocol"
)

func TestManagedFirewallRulesAreSubnetAndAdapterScoped(t *testing.T) {
	full := ManagedFirewallRules(true)
	if len(full) != 4 {
		t.Fatalf("discovery rules = %d, want 4 (TCP, UDP, mDNS, SSDP)", len(full))
	}
	byName := map[string]FirewallRule{}
	for _, r := range full {
		byName[r.Name] = r
		if !strings.HasPrefix(r.Name, firewallRulePrefix) {
			t.Errorf("rule %q lacks managed prefix", r.Name)
		}
	}
	if r := byName["GameLink-VLAN-TCP-In"]; r.Protocol != "TCP" || r.LocalPort != "Any" {
		t.Errorf("TCP rule = %+v", r)
	}
	if r := byName["GameLink-VLAN-UDP-In"]; r.Protocol != "UDP" || r.LocalPort != "Any" {
		t.Errorf("UDP rule = %+v", r)
	}
	if r := byName["GameLink-VLAN-mDNS-In"]; r.Protocol != "UDP" || r.LocalPort != "5353" {
		t.Errorf("mDNS rule = %+v", r)
	}
	if r := byName["GameLink-VLAN-SSDP-In"]; r.Protocol != "UDP" || r.LocalPort != "1900" {
		t.Errorf("SSDP rule = %+v", r)
	}
	basic := ManagedFirewallRules(false)
	if len(basic) != 2 {
		t.Fatalf("non-discovery rules = %d, want 2 (TCP, UDP)", len(basic))
	}
	for _, r := range basic {
		if r.LocalPort != "Any" || (r.Protocol != "TCP" && r.Protocol != "UDP") {
			t.Errorf("unexpected basic rule %+v", r)
		}
	}
	// Deterministic ordering across calls.
	for i := range full {
		if full[i] != ManagedFirewallRules(true)[i] {
			t.Fatalf("rule order is not deterministic at %d", i)
		}
	}
}

func TestFirewallEnableCommandGeneration(t *testing.T) {
	exec := &fakeExec{}
	fw := NewPowerShellFirewall(exec)
	cfg := defaultLeaseConfig()
	n, err := fw.Enable(context.Background(), protocol.VLANAdapterName, cfg, true)
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if n != 4 {
		t.Fatalf("rule count = %d, want 4", n)
	}
	cmds := exec.snapshot()
	if len(cmds) != 6 {
		t.Fatalf("commands = %d, want 6 (stale cleanup, private profile, 4 rules); got %v", len(cmds), cmds)
	}
	scripts := make([]string, len(cmds))
	for i, c := range cmds {
		if c.Name != "powershell.exe" {
			t.Errorf("command %d uses %q, want powershell.exe", i, c.Name)
		}
		args := strings.Join(c.Args, " ")
		for _, want := range []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy Bypass", "-Command"} {
			if !strings.Contains(args, want) {
				t.Errorf("command %d args missing %q: %v", i, want, c.Args)
			}
		}
		scripts[i] = c.Args[len(c.Args)-1]
	}
	// 1) stale rule cleanup by our own prefix only.
	if !strings.Contains(scripts[0], "Get-NetFirewallRule") || !strings.Contains(scripts[0], "$_.Name -like 'GameLink-VLAN-*'") ||
		!strings.Contains(scripts[0], "Remove-NetFirewallRule -ErrorAction Stop") {
		t.Errorf("stale cleanup script not scoped to managed prefix: %s", scripts[0])
	}
	// 2) private network location for the dedicated adapter.
	if !strings.Contains(scripts[1], "Set-NetConnectionProfile -InterfaceAlias 'GameLink VLAN' -NetworkCategory Private") {
		t.Errorf("private profile script = %s", scripts[1])
	}
	// 3) each new rule is subnet- and adapter-scoped on Private profile.
	rules := ManagedFirewallRules(true)
	for i, rule := range rules {
		s := scripts[2+i]
		for _, want := range []string{
			"New-NetFirewallRule",
			"-Name '" + rule.Name + "'",
			"-DisplayName '" + rule.DisplayName + "'",
			"-Group 'Game Link VLAN'",
			"-Direction Inbound",
			"-Action Allow",
			"-Enabled True",
			"-Profile Private",
			"-Protocol " + rule.Protocol,
			"-LocalPort '" + rule.LocalPort + "'",
			"-RemotePort 'Any'",
			"-RemoteAddress '10.42.0.0/24'",
			"-InterfaceAlias 'GameLink VLAN'",
			"-ErrorAction Stop",
		} {
			if !strings.Contains(s, want) {
				t.Errorf("rule %s script missing %q: %s", rule.Name, want, s)
			}
		}
		for _, banned := range []string{"-Profile Any", "-Profile Public", "-Profile Domain", "RemoteAddress 'Any'", "InterfaceAlias 'Any'"} {
			if strings.Contains(s, banned) {
				t.Errorf("rule %s script contains forbidden unscoped setting %q: %s", rule.Name, banned, s)
			}
		}
	}
}

func TestFirewallEnableNonDiscoveryAndDisableCleanup(t *testing.T) {
	exec := &fakeExec{}
	fw := NewPowerShellFirewall(exec)
	cfg := defaultLeaseConfig()
	cfg.Subnet, cfg.IP, cfg.PrefixLen = "192.168.77.0/29", "192.168.77.3", 29
	n, err := fw.Enable(context.Background(), protocol.VLANAdapterName, cfg, false)
	if err != nil || n != 2 {
		t.Fatalf("Enable discovery=false: n=%d err=%v", n, err)
	}
	cmds := exec.snapshot()
	if len(cmds) != 4 {
		t.Fatalf("commands = %d, want 4 (stale cleanup, private profile, TCP, UDP)", len(cmds))
	}
	all := ""
	for i, c := range cmds {
		all += lastCommandLine(c) + "\n"
		if i >= 2 && !strings.Contains(c.Args[len(c.Args)-1], "-RemoteAddress '192.168.77.0/29'") {
			t.Errorf("rule command %d not scoped to updated room subnet: %s", i, c.Args[len(c.Args)-1])
		}
	}
	if strings.Contains(all, "5353") || strings.Contains(all, "1900") || strings.Contains(all, "mDNS") || strings.Contains(all, "SSDP") {
		t.Errorf("discovery disabled but discovery rules generated: %s", all)
	}

	before := exec.count()
	if err := fw.Disable(context.Background(), protocol.VLANAdapterName); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if exec.count() != before+1 {
		t.Fatalf("Disable did not issue exactly one cleanup command")
	}
	last := exec.snapshot()[exec.count()-1]
	if !strings.Contains(last.Args[len(last.Args)-1], "GameLink-VLAN-*") {
		t.Errorf("Disable script not prefix scoped: %v", last.Args)
	}
	// CleanupOrphans has the same prefix-scoped effect and is idempotent.
	if err := fw.CleanupOrphans(context.Background(), protocol.VLANAdapterName); err != nil {
		t.Fatalf("CleanupOrphans: %v", err)
	}
	if err := fw.Disable(context.Background(), protocol.VLANAdapterName); err != nil {
		t.Fatalf("second Disable: %v", err)
	}
}

func TestFirewallEnableRollsBackOnRuleFailure(t *testing.T) {
	failIndex := 4 // mDNS rule (after stale cleanup, profile, TCP, UDP)
	exec := &fakeExec{handler: func(i int, c Command) (CommandResult, error) {
		if i == failIndex {
			return CommandResult{ExitCode: 1, Stderr: "New-NetFirewallRule : Access is denied. (0x80070005)"}, nil
		}
		return CommandResult{}, nil
	}}
	fw := NewPowerShellFirewall(exec)
	n, err := fw.Enable(context.Background(), protocol.VLANAdapterName, defaultLeaseConfig(), true)
	if err == nil {
		t.Fatal("Enable should fail when a rule fails")
	}
	if n != 0 {
		t.Fatalf("rule count on failure = %d, want 0", n)
	}
	if !strings.Contains(err.Error(), "firewall add rule GameLink-VLAN-mDNS-In") || !strings.Contains(err.Error(), "Access is denied") {
		t.Errorf("error lacks rule/exit diagnostics: %v", err)
	}
	cmds := exec.snapshot()
	if len(cmds) != failIndex+1+1 {
		t.Fatalf("commands = %d, want %d including rollback delete", len(cmds), failIndex+2)
	}
	rollback := cmds[len(cmds)-1]
	script := rollback.Args[len(rollback.Args)-1]
	if !strings.Contains(rollback.Description, "rollback") || !strings.Contains(script, "Remove-NetFirewallRule -ErrorAction Stop") {
		t.Errorf("missing/incorrect rollback command: %+v", rollback)
	}
}

func TestFirewallEnableFailsWhenPrivateProfileFails(t *testing.T) {
	exec := &fakeExec{handler: func(i int, c Command) (CommandResult, error) {
		if i == 1 {
			return CommandResult{ExitCode: 1, Stderr: "Set-NetConnectionProfile : No MSFT_NetConnectionProfile objects found"}, nil
		}
		return CommandResult{}, nil
	}}
	fw := NewPowerShellFirewall(exec)
	if _, err := fw.Enable(context.Background(), protocol.VLANAdapterName, defaultLeaseConfig(), true); err == nil {
		t.Fatal("Enable should fail when the network location cannot be set to Private")
	}
	if exec.count() != 2 {
		t.Fatalf("commands = %d, want 2 (cleanup + failed profile); no rule may be created", exec.count())
	}
	if !strings.Contains(exec.snapshot()[1].Description, "private network location") {
		t.Errorf("second command description = %q", exec.snapshot()[1].Description)
	}
}

func TestFirewallCommandErrorsAndInvalidConfig(t *testing.T) {
	exec := &fakeExec{}
	fw := NewPowerShellFirewall(exec)
	bad := defaultLeaseConfig()
	bad.IP = "10.43.0.1"
	if _, err := fw.Enable(context.Background(), protocol.VLANAdapterName, bad, true); err == nil {
		t.Fatal("invalid config should be rejected before any command")
	}
	if exec.count() != 0 {
		t.Fatalf("invalid config ran %d commands", exec.count())
	}
	// Process launch failure is reported.
	exec2 := &fakeExec{handler: func(i int, c Command) (CommandResult, error) {
		return CommandResult{}, errors.New("exec: powershell.exe: executable file not found")
	}}
	fw2 := NewPowerShellFirewall(exec2)
	if err := fw2.Disable(context.Background(), protocol.VLANAdapterName); err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Fatalf("launch failure error = %v", err)
	}
	// Non-zero exit with only stdout diagnostics.
	exec3 := &fakeExec{handler: func(i int, c Command) (CommandResult, error) {
		return CommandResult{ExitCode: 5, Stdout: "Access denied"}, nil
	}}
	if err := NewPowerShellFirewall(exec3).CleanupOrphans(context.Background(), protocol.VLANAdapterName); err == nil || !strings.Contains(err.Error(), "Access denied") {
		t.Fatalf("stdout diagnostics not surfaced: %v", err)
	}
	// Nil executor fails closed rather than pretending success.
	if _, err := (&PowerShellFirewall{}).Enable(context.Background(), protocol.VLANAdapterName, defaultLeaseConfig(), false); err == nil {
		t.Fatal("nil executor should fail")
	}
}
