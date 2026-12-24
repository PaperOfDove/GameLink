package protocol

import "fmt"

// 协议硬上限：任何服务端配置都不得超过这些值，客户端也以这些值作为绝对边界。
const (
	HardMaxNetworks             = 64
	HardMaxTunnelsPerNetwork    = 128
	HardMaxMembersPerNetwork    = 256
	HardMaxRelayStreamsPerConn  = 1024
	HardMaxRelayStreamsPerOwner = 4096
	HardMaxUDPFlowsPerConn      = 1024
	HardMaxUDPRoutesPerOwner    = 8192
	HardMaxUDPFlowIdleSeconds   = 600
	HardMinUDPFlowIdleSeconds   = 5
	HardMinDatagramSize         = 576 // 必须容纳 40 字节头 + 至少 536 字节分片
	HardMaxControlPayload       = MaxControlPayload
	HardMaxDatagramSize         = MaxRelayDatagramSize
)

// Limits 是服务端在 SERVER_HELLO 中通告、并在服务端配置中持久化的资源上限。
// 服务端必须在 Normalize 后按该值执行限制；客户端必须遵守通告值。
//
// 多所有者中继下，任一连接（房主或成员）都既可作为请求者访问他人隧道，
// 也可能作为所有者接收服务端发起的中继流/数据报，因此区分 per-conn（请求侧）与 per-owner（所有侧）。
type Limits struct {
	// MaxNetworks 是服务端同时存在的持久化网络总数上限（含房主离线网络）。
	MaxNetworks int `json:"max_networks"`
	// MaxTunnelsPerNetwork 是每个网络允许声明的隧道总数上限（所有所有者合计，含禁用/配额禁用/访客保留）。
	MaxTunnelsPerNetwork int `json:"max_tunnels_per_network"`
	// MaxMembersPerNetwork 是每个网络的成员记录数量上限（管理员/玩家/访客，含离线成员；不含房主与封禁指纹）。
	MaxMembersPerNetwork int `json:"max_members_per_network"`
	// MaxRelayStreamsPerConn 是单个连接作为**请求者**允许的并发 TCP 中继流上限。
	// 控制流占用 1 条双向流额度，不计入该值；房主连接与成员连接同一规则。
	MaxRelayStreamsPerConn int `json:"max_relay_streams_per_conn"`
	// MaxRelayStreamsPerOwner 是单个连接作为**隧道所有者**跨全部自有隧道（及房主的多网络）允许的并发入站 TCP 中继流上限。
	MaxRelayStreamsPerOwner int `json:"max_relay_streams_per_owner"`
	// MaxUDPFlowsPerConn 是单个连接作为请求者允许的活动 UDP flow（flow_id）上限。
	MaxUDPFlowsPerConn int `json:"max_udp_flows_per_conn"`
	// MaxUDPRoutesPerOwner 是单个连接作为所有者跨全部自有隧道允许的活动 UDP 路由（route_id）上限。
	MaxUDPRoutesPerOwner int `json:"max_udp_routes_per_owner"`
	// MaxControlPayload 是控制帧载荷（不含 8 字节帧头）的最大字节数。
	MaxControlPayload int `json:"max_control_payload"`
	// MaxDatagramSize 是中继数据报（含 40 字节头与分片数据）的最大字节数。
	MaxDatagramSize int `json:"max_datagram_size"`
	// UDPFlowIdleSeconds 是 UDP 流（请求侧与所有侧路由）的空闲回收时间（双向均无数据报）。
	UDPFlowIdleSeconds int `json:"udp_flow_idle_seconds"`
}

// DefaultLimits 返回默认资源上限（沿用 v0.1 的数值：单网络隧道上限 32、成员上限 32、网络总数 16 等）。
func DefaultLimits() Limits {
	return Limits{
		MaxNetworks:             16,
		MaxTunnelsPerNetwork:    32,
		MaxMembersPerNetwork:    32,
		MaxRelayStreamsPerConn:  128,
		MaxRelayStreamsPerOwner: 1024,
		MaxUDPFlowsPerConn:      64,
		MaxUDPRoutesPerOwner:    2048,
		MaxControlPayload:       128 << 10, // 131072：覆盖默认上限内最坏 JSON 转义体积的网络快照/邀请列表
		MaxDatagramSize:         MaxRelayDatagramSize,
		UDPFlowIdleSeconds:      60,
	}
}

// Normalize 将零值字段填充为默认值，并校验结果在协议允许范围内。
// 负值或超硬上限的字段返回错误（不静默截断，避免错误配置被掩盖）。
func (l Limits) Normalize() (Limits, error) {
	d := DefaultLimits()
	out := l
	fields := []struct {
		name     string
		val      *int
		def      int
		min, max int
	}{
		{"max_networks", &out.MaxNetworks, d.MaxNetworks, 1, HardMaxNetworks},
		{"max_tunnels_per_network", &out.MaxTunnelsPerNetwork, d.MaxTunnelsPerNetwork, 1, HardMaxTunnelsPerNetwork},
		{"max_members_per_network", &out.MaxMembersPerNetwork, d.MaxMembersPerNetwork, 1, HardMaxMembersPerNetwork},
		{"max_relay_streams_per_conn", &out.MaxRelayStreamsPerConn, d.MaxRelayStreamsPerConn, 1, HardMaxRelayStreamsPerConn},
		{"max_relay_streams_per_owner", &out.MaxRelayStreamsPerOwner, d.MaxRelayStreamsPerOwner, 1, HardMaxRelayStreamsPerOwner},
		{"max_udp_flows_per_conn", &out.MaxUDPFlowsPerConn, d.MaxUDPFlowsPerConn, 1, HardMaxUDPFlowsPerConn},
		{"max_udp_routes_per_owner", &out.MaxUDPRoutesPerOwner, d.MaxUDPRoutesPerOwner, 1, HardMaxUDPRoutesPerOwner},
		{"max_control_payload", &out.MaxControlPayload, d.MaxControlPayload, 65536, HardMaxControlPayload},
		{"max_datagram_size", &out.MaxDatagramSize, d.MaxDatagramSize, HardMinDatagramSize, HardMaxDatagramSize},
		{"udp_flow_idle_seconds", &out.UDPFlowIdleSeconds, d.UDPFlowIdleSeconds, HardMinUDPFlowIdleSeconds, HardMaxUDPFlowIdleSeconds},
	}
	for _, f := range fields {
		if *f.val == 0 {
			*f.val = f.def
			continue
		}
		if *f.val < 0 {
			return Limits{}, fmt.Errorf("protocol: limits.%s must not be negative (got %d)", f.name, *f.val)
		}
	}
	if err := out.Validate(); err != nil {
		return Limits{}, err
	}
	return out, nil
}

// Validate 严格校验每个字段均在协议允许区间内（零值不视为默认值）。
func (l Limits) Validate() error {
	fields := []struct {
		name     string
		val      int
		min, max int
	}{
		{"max_networks", l.MaxNetworks, 1, HardMaxNetworks},
		{"max_tunnels_per_network", l.MaxTunnelsPerNetwork, 1, HardMaxTunnelsPerNetwork},
		{"max_members_per_network", l.MaxMembersPerNetwork, 1, HardMaxMembersPerNetwork},
		{"max_relay_streams_per_conn", l.MaxRelayStreamsPerConn, 1, HardMaxRelayStreamsPerConn},
		{"max_relay_streams_per_owner", l.MaxRelayStreamsPerOwner, 1, HardMaxRelayStreamsPerOwner},
		{"max_udp_flows_per_conn", l.MaxUDPFlowsPerConn, 1, HardMaxUDPFlowsPerConn},
		{"max_udp_routes_per_owner", l.MaxUDPRoutesPerOwner, 1, HardMaxUDPRoutesPerOwner},
		{"max_control_payload", l.MaxControlPayload, 65536, HardMaxControlPayload},
		{"max_datagram_size", l.MaxDatagramSize, HardMinDatagramSize, HardMaxDatagramSize},
		{"udp_flow_idle_seconds", l.UDPFlowIdleSeconds, HardMinUDPFlowIdleSeconds, HardMaxUDPFlowIdleSeconds},
	}
	for _, f := range fields {
		if f.val < f.min || f.val > f.max {
			return fmt.Errorf("protocol: limits.%s=%d out of range [%d, %d]", f.name, f.val, f.min, f.max)
		}
	}
	return nil
}
