package vlanhelper

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/game-link/game-link/pkg/protocol"
)

func TestPrefixMask(t *testing.T) {
	cases := map[int]string{
		16: "255.255.0.0",
		24: "255.255.255.0",
		25: "255.255.255.128",
		29: "255.255.255.248",
		32: "255.255.255.255",
		0:  "0.0.0.0",
	}
	for bits, want := range cases {
		got, err := PrefixMask(bits)
		if err != nil || got != want {
			t.Errorf("PrefixMask(%d) = %q, %v; want %q", bits, got, err, want)
		}
	}
	for _, bad := range []int{-1, 33, 64} {
		if _, err := PrefixMask(bad); err == nil {
			t.Errorf("PrefixMask(%d) should fail", bad)
		}
	}
}

func TestIPv4ConfigureCommandsNeverSetGatewayDNSOrDHCP(t *testing.T) {
	for _, cfg := range []protocol.IPCLeaseConfig{
		defaultLeaseConfig(),
		{NetworkID: uniqueTestNetworkID(), RoomID: uniqueTestRoomID(), IP: "192.168.1.6", PrefixLen: 29, Subnet: "192.168.1.0/29", MTU: 576},
		{NetworkID: uniqueTestNetworkID(), RoomID: uniqueTestRoomID(), IP: "172.16.0.1", PrefixLen: 16, Subnet: "172.16.0.0/16", MTU: 1280},
	} {
		cmds, err := IPv4ConfigureCommands(protocol.VLANAdapterName, cfg)
		if err != nil {
			t.Fatalf("configure commands: %v", err)
		}
		if len(cmds) != 4 {
			t.Fatalf("commands = %d, want 4 (IPv6 disable, static address, MTU, metric)", len(cmds))
		}
		joined := ""
		for _, c := range cmds {
			joined += lastCommandLine(c) + "\n"
		}
		lower := strings.ToLower(joined)
		for _, banned := range []string{"dhcp", "dns", "gwmetric", "route add", "add route", "0.0.0.0"} {
			if strings.Contains(lower, banned) {
				t.Errorf("config %+v command list contains forbidden %q:\n%s", cfg, banned, joined)
			}
		}
		// IPv6 binding is disabled before any address is applied.
		first := cmds[0]
		if first.Name != "powershell.exe" || !strings.Contains(first.Args[len(first.Args)-1], "Disable-NetAdapterBinding -Name 'GameLink VLAN' -ComponentID 'ms_tcpip6'") {
			t.Errorf("first command should disable IPv6 binding: %+v", first)
		}
		if !strings.Contains(first.Args[len(first.Args)-1], "if ($binding.Enabled) { throw") {
			t.Errorf("IPv6 disable script does not verify outcome: %s", first.Args[len(first.Args)-1])
		}
		addr := cmds[1]
		if addr.Name != "netsh" {
			t.Errorf("address command executable = %q", addr.Name)
		}
		mask, _ := PrefixMask(cfg.PrefixLen)
		wantArgs := []string{"interface", "ipv4", "set", "address", "name=GameLink VLAN", "source=static", "address=" + cfg.IP, "mask=" + mask, "gateway=none"}
		if strings.Join(addr.Args, "|") != strings.Join(wantArgs, "|") {
			t.Errorf("address args = %v, want %v", addr.Args, wantArgs)
		}
		mtu := cmds[2]
		if got := strings.Join(mtu.Args, " "); got != "interface ipv4 set subinterface interface=GameLink VLAN mtu="+itoa(cfg.MTU)+" store=active" {
			t.Errorf("MTU args = %s", got)
		}
		metric := cmds[3]
		if got := strings.Join(metric.Args, " "); got != "interface ipv4 set interface interface=GameLink VLAN metric=4270 store=active" {
			t.Errorf("metric args = %s", got)
		}
		// The only gateway token anywhere is the explicit gateway=none.
		if strings.Count(joined, "gateway") != 1 || !strings.Contains(joined, "gateway=none") {
			t.Errorf("unexpected gateway handling:\n%s", joined)
		}
	}
	// Clear deletes the static address; it never switches to DHCP.
	clears := IPv4ClearCommands(protocol.VLANAdapterName, "10.42.0.150")
	if len(clears) != 1 || strings.Join(clears[0].Args, " ") != "interface ipv4 delete address name=GameLink VLAN address=10.42.0.150" {
		t.Errorf("clear commands = %+v", clears)
	}
	if got := IPv4ClearCommands(protocol.VLANAdapterName, ""); len(got) != 0 {
		t.Errorf("empty IP should produce no clear command: %+v", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func TestNetConfiguratorApplyClearAndFailureStop(t *testing.T) {
	exec := &fakeExec{}
	nc := NewWindowsNetConfigurator(exec)
	cfg := defaultLeaseConfig()
	warnings, err := nc.ApplyIPv4(context.Background(), protocol.VLANAdapterName, cfg)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("ApplyIPv4: warnings=%v err=%v", warnings, err)
	}
	cmds := exec.snapshot()
	if len(cmds) != 4 {
		t.Fatalf("ApplyIPv4 ran %d commands, want 4", len(cmds))
	}
	if cmds[1].Name != "netsh" || cmds[2].Name != "netsh" || cmds[3].Name != "netsh" {
		t.Errorf("unexpected command executables: %q %q %q %q", cmds[0].Name, cmds[1].Name, cmds[2].Name, cmds[3].Name)
	}
	if err := nc.ClearIPv4(context.Background(), protocol.VLANAdapterName, cfg.IP); err != nil {
		t.Fatalf("ClearIPv4: %v", err)
	}
	last := exec.snapshot()[exec.count()-1]
	if last.Name != "netsh" || !strings.Contains(strings.Join(last.Args, " "), "delete address name=GameLink VLAN address="+cfg.IP) {
		t.Errorf("clear command = %+v", last)
	}
	// Failure at the MTU step stops immediately and returns diagnostics.
	exec2 := &fakeExec{handler: func(i int, c Command) (CommandResult, error) {
		if i == 2 {
			return CommandResult{ExitCode: 1, Stderr: "The parameter is incorrect."}, nil
		}
		return CommandResult{}, nil
	}}
	nc2 := NewWindowsNetConfigurator(exec2)
	if _, err := nc2.ApplyIPv4(context.Background(), protocol.VLANAdapterName, cfg); err == nil {
		t.Fatal("ApplyIPv4 should fail on MTU command error")
	} else if !strings.Contains(err.Error(), "adapter set MTU") || !strings.Contains(err.Error(), "The parameter is incorrect") {
		t.Errorf("error lacks diagnostics: %v", err)
	}
	if exec2.count() != 3 {
		t.Errorf("ApplyIPv4 should stop at failing command; ran %d", exec2.count())
	}
	// Invalid config runs nothing.
	exec3 := &fakeExec{}
	bad := cfg
	bad.MTU = 1500
	if _, err := NewWindowsNetConfigurator(exec3).ApplyIPv4(context.Background(), protocol.VLANAdapterName, bad); err == nil || exec3.count() != 0 {
		t.Fatalf("invalid config: err=%v commands=%d", err, exec3.count())
	}
}

func TestRemoveAdapterAndCheckLinkScripts(t *testing.T) {
	exec := &fakeExec{}
	nc := NewWindowsNetConfigurator(exec)
	if err := nc.RemoveAdapter(context.Background(), protocol.VLANAdapterName); err != nil {
		t.Fatalf("RemoveAdapter: %v", err)
	}
	rm := exec.snapshot()[0]
	rs := rm.Args[len(rm.Args)-1]
	for _, want := range []string{"Get-NetAdapter -Name 'GameLink VLAN'", "Remove-NetAdapter -Confirm:$false -ErrorAction Stop"} {
		if !strings.Contains(rs, want) {
			t.Errorf("RemoveAdapter script missing %q: %s", want, rs)
		}
	}
	if err := nc.CheckLink(context.Background(), protocol.VLANAdapterName, defaultLeaseConfig()); err != nil {
		t.Fatalf("CheckLink healthy: %v", err)
	}
	ck := exec.snapshot()[1]
	cs := ck.Args[len(ck.Args)-1]
	for _, want := range []string{"Get-NetAdapter -Name 'GameLink VLAN'", "Get-NetIPAddress", "$_.IPAddress -eq '10.42.0.150'", "$profile.NetworkCategory -ne 'Private'"} {
		if !strings.Contains(cs, want) {
			t.Errorf("CheckLink script missing %q: %s", want, cs)
		}
	}
	// Non-zero health exit is surfaced as an unhealthy adapter error.
	exec2 := &fakeExec{handler: func(i int, c Command) (CommandResult, error) {
		return CommandResult{ExitCode: 5}, nil
	}}
	if err := NewWindowsNetConfigurator(exec2).CheckLink(context.Background(), protocol.VLANAdapterName, defaultLeaseConfig()); err == nil || !strings.Contains(err.Error(), "unhealthy") {
		t.Fatalf("unhealthy CheckLink error = %v", err)
	}
	// Invalid config fails before running any command.
	exec3 := &fakeExec{}
	bad := defaultLeaseConfig()
	bad.Subnet = "8.8.8.0/24"
	if err := NewWindowsNetConfigurator(exec3).CheckLink(context.Background(), protocol.VLANAdapterName, bad); err == nil || exec3.count() != 0 {
		t.Fatalf("invalid CheckLink config: err=%v commands=%d", err, exec3.count())
	}
}

func TestCommandErrorWrapping(t *testing.T) {
	exec := &fakeExec{handler: func(i int, c Command) (CommandResult, error) {
		if i == 0 {
			return CommandResult{}, errors.New("spawn failed")
		}
		return CommandResult{ExitCode: 9, Stderr: "line1\r\nline2"}, nil
	}}
	err := runCommand(context.Background(), exec, Command{Name: "netsh", Description: "d1"})
	if err == nil || !strings.Contains(err.Error(), "spawn failed") {
		t.Fatalf("spawn error not wrapped: %v", err)
	}
	err = runCommand(context.Background(), exec, Command{Name: "netsh", Description: "d2"})
	if err == nil || !strings.Contains(err.Error(), "line1 | line2") || !strings.Contains(err.Error(), "exit 9") {
		t.Fatalf("stderr not sanitized/wrapped: %v", err)
	}
}
