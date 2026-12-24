package shell

import "testing"

func refsOf(state TrayMenuState) []string {
	out := make([]string, 0, len(state.Targets))
	for _, ref := range state.Targets {
		out = append(out, ref.ServiceID)
	}
	return out
}

func TestTrayMenuEmptyAndOwnership(t *testing.T) {
	// 没有任何隧道 → 置灰。
	for _, input := range [][]TrayTunnel{nil, {}} {
		state := BuildTrayMenu(input)
		if state.ToggleEnabled || state.ID != TrayIDNone || state.ToggleLabel != TrayLabelEnableAll {
			t.Fatalf("empty input state = %+v", state)
		}
		if state.ShowWindowLabel != TrayLabelShow || state.ExitLabel != TrayLabelExit {
			t.Fatalf("fixed labels wrong: %+v", state)
		}
		if len(state.Targets) != 0 || state.WillDisable || state.EnabledCount != 0 || state.EligibleCount != 0 {
			t.Fatalf("empty input must have no targets/counts: %+v", state)
		}
	}

	// 只有他人隧道与访客保留隧道 → 置灰；绝不把他人/访客保留隧道放进 Targets。
	state := BuildTrayMenu([]TrayTunnel{
		{NetworkID: "net1", ServiceID: "other", Own: false, Enabled: true},
		{NetworkID: "net1", ServiceID: "retained", Own: true, GuestRetained: true, Enabled: false},
		{NetworkID: "net2", ServiceID: "retained-enabled", Own: true, GuestRetained: true, Enabled: true},
	})
	if state.ToggleEnabled || state.ID != TrayIDNone || len(state.Targets) != 0 {
		t.Fatalf("only-others/retained state = %+v", state)
	}
	if state.EnabledCount != 0 || state.EligibleCount != 0 {
		t.Fatalf("retained/other tunnels must not be counted: %+v", state)
	}
}

func TestTrayMenuDisableDirection(t *testing.T) {
	state := BuildTrayMenu([]TrayTunnel{
		{NetworkID: "n1", ServiceID: "own-on", Name: "A", Own: true, Enabled: true},
		{NetworkID: "n1", ServiceID: "own-on-locked", Name: "B", Own: true, Enabled: true, Locked: true},
		{NetworkID: "n1", ServiceID: "own-on-locked-quota", Name: "C", Own: true, Enabled: true, Locked: true, QuotaDisabled: true},
		{NetworkID: "n2", ServiceID: "own-off-eligible", Name: "D", Own: true, Enabled: false},
		{NetworkID: "n2", ServiceID: "own-off-locked", Name: "E", Own: true, Enabled: false, Locked: true},
		{NetworkID: "n2", ServiceID: "own-off-quota", Name: "F", Own: true, Enabled: false, QuotaDisabled: true},
		{NetworkID: "n2", ServiceID: "own-retained", Name: "G", Own: true, GuestRetained: true},
		{NetworkID: "n2", ServiceID: "other-on", Name: "H", Own: false, Enabled: true},
	})
	if !state.ToggleEnabled || !state.WillDisable || state.ToggleLabel != TrayLabelDisableAll || state.ID != TrayIDDisableAll {
		t.Fatalf("disable state header = %+v", state)
	}
	// 任一自有非保留隧道已启用 → 关闭方向：目标是全部 enabled==true 的自有非保留隧道（被锁定的也允许停用）。
	if got, want := refsOf(state), []string{"own-on", "own-on-locked", "own-on-locked-quota"}; !equalStrings(got, want) {
		t.Fatalf("disable targets = %v, want %v", got, want)
	}
	if state.EnabledCount != 3 {
		t.Fatalf("EnabledCount = %d, want 3", state.EnabledCount)
	}
	// 当前停用且有资格开启的只有 own-off-eligible。
	if state.EligibleCount != 1 {
		t.Fatalf("EligibleCount = %d, want 1", state.EligibleCount)
	}
}

func TestTrayMenuEnableDirectionSkipsBlocked(t *testing.T) {
	state := BuildTrayMenu([]TrayTunnel{
		{NetworkID: "n1", ServiceID: "host-off", Name: "A", Own: true, Enabled: false},
		{NetworkID: "n1", ServiceID: "other-host-owner", Name: "B", Own: false, Enabled: false},
		{NetworkID: "n2", ServiceID: "player-off-eligible", Name: "C", Own: true, Enabled: false},
		{NetworkID: "n2", ServiceID: "player-off-locked", Name: "D", Own: true, Enabled: false, Locked: true},
		{NetworkID: "n2", ServiceID: "player-off-quota", Name: "E", Own: true, Enabled: false, QuotaDisabled: true},
		{NetworkID: "n2", ServiceID: "player-off-locked-quota", Name: "F", Own: true, Enabled: false, Locked: true, QuotaDisabled: true},
		{NetworkID: "n3", ServiceID: "guest-retained", Name: "G", Own: true, Enabled: false, GuestRetained: true},
	})
	if !state.ToggleEnabled || state.WillDisable {
		t.Fatalf("enable state header = %+v", state)
	}
	if state.ToggleLabel != TrayLabelEnableAll || state.ID != TrayIDEnableAll {
		t.Fatalf("enable state labels = %+v", state)
	}
	// 只启用有资格的自有非保留隧道；被锁定/配额禁用/访客保留/他人的一律跳过。
	if got, want := refsOf(state), []string{"host-off", "player-off-eligible"}; !equalStrings(got, want) {
		t.Fatalf("enable targets = %v, want %v", got, want)
	}
	if state.EnabledCount != 0 || state.EligibleCount != 2 {
		t.Fatalf("counts = enabled %d eligible %d, want 0/2", state.EnabledCount, state.EligibleCount)
	}
	for _, ref := range state.Targets {
		switch ref.ServiceID {
		case "player-off-locked", "player-off-quota", "player-off-locked-quota", "guest-retained", "other-host-owner":
			t.Fatalf("blocked/non-owned tunnel %q must never be a target", ref.ServiceID)
		}
	}
}

func TestTrayMenuAllDisabledButBlockedIsDisabled(t *testing.T) {
	// 全部自有非保留隧道都已停用，但全部被锁/配额禁用：没有任何可开启的隧道 → 菜单项置灰。
	state := BuildTrayMenu([]TrayTunnel{
		{NetworkID: "n1", ServiceID: "locked", Name: "L", Own: true, Enabled: false, Locked: true},
		{NetworkID: "n1", ServiceID: "quota", Name: "Q", Own: true, Enabled: false, QuotaDisabled: true},
	})
	if state.ToggleEnabled || state.ID != TrayIDNone || state.WillDisable || state.ToggleLabel != TrayLabelEnableAll {
		t.Fatalf("all-blocked state = %+v", state)
	}
	if len(state.Targets) != 0 || state.EligibleCount != 0 || state.EnabledCount != 0 {
		t.Fatalf("all-blocked must have no targets: %+v", state)
	}
}

func TestTrayMenuMixedOwnerAndGuestIsolation(t *testing.T) {
	// 访客只有保留隧道：即使 enabled 字段异常为 true，也不计入也不可切换。
	state := BuildTrayMenu([]TrayTunnel{
		{NetworkID: "guest-net", ServiceID: "guest-retained", Name: "G", Own: true, Enabled: true, GuestRetained: true},
	})
	if state.ToggleEnabled || state.ID != TrayIDNone || state.EnabledCount != 0 {
		t.Fatalf("guest-only state = %+v", state)
	}
	// 多网络：房主网络一条已启用 + 成员网络一条有资格启用 → 任一已启用 → 关闭方向，仅包含那一条已启用的。
	state = BuildTrayMenu([]TrayTunnel{
		{NetworkID: "host-net", ServiceID: "host-on", Name: "H", Own: true, Enabled: true},
		{NetworkID: "member-net", ServiceID: "member-off", Name: "M", Own: true, Enabled: false},
		{NetworkID: "member-net", ServiceID: "other", Name: "O", Own: false, Enabled: true},
	})
	if !state.WillDisable || state.ID != TrayIDDisableAll {
		t.Fatalf("mixed state = %+v", state)
	}
	if got, want := refsOf(state), []string{"host-on"}; !equalStrings(got, want) {
		t.Fatalf("mixed targets = %v, want %v", got, want)
	}
	// Targets 顺序与输入一致，便于逐个执行并报告部分失败。
	state = BuildTrayMenu([]TrayTunnel{
		{NetworkID: "n1", ServiceID: "a", Name: "A", Own: true, Enabled: false},
		{NetworkID: "n2", ServiceID: "b", Name: "B", Own: true, Enabled: false},
		{NetworkID: "n1", ServiceID: "c", Name: "C", Own: true, Enabled: true},
	})
	if got, want := refsOf(state), []string{"c"}; !equalStrings(got, want) {
		t.Fatalf("order targets = %v, want %v", got, want)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
