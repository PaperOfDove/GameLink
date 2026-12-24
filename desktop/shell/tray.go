package shell

// 托盘菜单固定文案与动态菜单状态。
const (
	TrayLabelShow       = "显示主窗口"
	TrayLabelExit       = "退出 Game Link"
	TrayLabelEnableAll  = "开启所有隧道"
	TrayLabelDisableAll = "关闭所有隧道"

	TrayIDNone       = "none"
	TrayIDEnableAll  = "tray-enable-all"
	TrayIDDisableAll = "tray-disable-all"
)

// TunnelRef 标识一条隧道（网络 ID + service ID）。
type TunnelRef struct {
	NetworkID string `json:"networkId"`
	ServiceID string `json:"serviceId"`
	Name      string `json:"name"`
}

// TrayTunnel 是构建托盘菜单状态所需的最小隧道信息（由 Bootstrap 快照映射而来）。
type TrayTunnel struct {
	NetworkID string
	ServiceID string
	Name      string
	// Own 表示该隧道是否由当前身份创建（房主会话：owner_type=host；成员会话：owner_id=自己的 member_id）。
	Own bool
	// GuestRetained 表示访客保留（或自己当前为访客），这类隧道不可启停、只可删除。
	GuestRetained bool
	Enabled       bool
	Locked        bool
	QuotaDisabled bool
}

// TrayMenuState 是右键菜单的动态部分：
//   - 文案“开启所有隧道 / 关闭所有隧道”；
//   - ToggleEnabled=false 时置灰（没有可切换的自有隧道，或全被锁/配额禁用）；
//   - Targets 是本次菜单动作应操作的隧道（绝不包含访客保留隧道）。
type TrayMenuState struct {
	ShowWindowLabel string `json:"showWindowLabel"`
	ToggleLabel     string `json:"toggleLabel"`
	ExitLabel       string `json:"exitLabel"`
	ToggleEnabled   bool   `json:"toggleEnabled"`
	ID              string `json:"id"`
	WillDisable     bool   `json:"willDisable"`
	// EnabledCount 是“已启用且可停用”的自有非保留隧道数。
	EnabledCount int `json:"enabledCount"`
	// EligibleCount 是“当前停用且有资格被开启”的自有非保留隧道数（无锁、非配额禁用）。
	EligibleCount int `json:"eligibleCount"`
	// Targets 是点击菜单项后应发送 TUNNEL_SET_ENABLED 的隧道集合。
	Targets []TunnelRef `json:"targets"`
}

// EmptyTrayMenu 返回尚无网络/隧道时的初始菜单状态（动态项置灰）。
func EmptyTrayMenu() TrayMenuState {
	return TrayMenuState{
		ShowWindowLabel: TrayLabelShow,
		ToggleLabel:     TrayLabelEnableAll,
		ExitLabel:       TrayLabelExit,
		ToggleEnabled:   false,
		ID:              TrayIDNone,
		Targets:         []TunnelRef{},
	}
}

// BuildTrayMenu 按协议 §5.9.13 计算托盘批量开关菜单状态：
//
//  1. 只统计“自己创建且非访客保留”的隧道（跨所有网络，他人隧道永不参与）。
//  2. 任一此类隧道 enabled==true → 显示“关闭所有隧道”：
//     目标 = 所有 enabled==true 的自有非保留隧道（被锁定的也允许停用）。
//  3. 否则显示“开启所有隧道”：
//     目标 = 有资格启用的自有非保留隧道（无锁、非配额禁用；访客保留已排除）。
//     若没有任何有资格的目标（全部被锁/配额禁用）→ 菜单项置灰。
//  4. 没有任何自有非保留隧道 → 菜单项置灰（无自建能力/只有访客保留隧道）。
func BuildTrayMenu(tunnels []TrayTunnel) TrayMenuState {
	state := EmptyTrayMenu()
	toggleable := make([]TrayTunnel, 0, len(tunnels))
	for _, t := range tunnels {
		if t.Own && !t.GuestRetained {
			toggleable = append(toggleable, t)
		}
	}
	if len(toggleable) == 0 {
		return state
	}

	enabledTargets := make([]TunnelRef, 0, len(toggleable))
	eligibleTargets := make([]TunnelRef, 0, len(toggleable))
	for _, t := range toggleable {
		ref := TunnelRef{NetworkID: t.NetworkID, ServiceID: t.ServiceID, Name: t.Name}
		if t.Enabled {
			enabledTargets = append(enabledTargets, ref)
			state.EnabledCount++
		} else if !t.Locked && !t.QuotaDisabled {
			eligibleTargets = append(eligibleTargets, ref)
			state.EligibleCount++
		}
	}

	if len(enabledTargets) > 0 {
		state.WillDisable = true
		state.ToggleLabel = TrayLabelDisableAll
		state.ID = TrayIDDisableAll
		state.ToggleEnabled = true
		state.Targets = enabledTargets
		return state
	}
	state.WillDisable = false
	state.ToggleLabel = TrayLabelEnableAll
	if len(eligibleTargets) > 0 {
		state.ID = TrayIDEnableAll
		state.ToggleEnabled = true
		state.Targets = eligibleTargets
		return state
	}
	// 全部自有非保留隧道都被锁定或配额禁用：无法开启任何一条 → 置灰。
	state.ID = TrayIDNone
	state.ToggleEnabled = false
	state.Targets = []TunnelRef{}
	return state
}
