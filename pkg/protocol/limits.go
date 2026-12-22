package protocol

import "fmt"

// 协议硬上限：任何服务端配置都不得超过这些值，客户端也以这些值作为绝对边界。
const (
	HardMaxRooms               = 64
	HardMaxServicesPerRoom     = 128
	HardMaxMembersPerRoom      = 256
	HardMaxRelayStreamsPerConn = 1024
	HardMaxRelayStreamsPerHost = 4096
	HardMaxUDPFlowsPerConn     = 1024
	HardMaxUDPRoutesPerHost    = 8192
	HardMaxUDPFlowIdleSeconds  = 600
	HardMinUDPFlowIdleSeconds  = 5
	HardMinDatagramSize        = 576 // 必须容纳 40 字节头 + 至少 536 字节分片
	HardMaxControlPayload      = MaxControlPayload
	HardMaxDatagramSize        = MaxRelayDatagramSize
)

// Limits 是服务端在 SERVER_HELLO 中通告、并在服务端配置中持久化的资源上限。
// 服务端必须在 Normalize 后按该值执行限制；客户端必须遵守通告值。
type Limits struct {
	// MaxRooms 是服务端同时存在的房间总数上限。
	MaxRooms int `json:"max_rooms"`
	// MaxServicesPerRoom 是每个房间的服务数量上限。
	MaxServicesPerRoom int `json:"max_services_per_room"`
	// MaxMembersPerRoom 是每个房间的成员记录数量上限（含离线成员）。
	MaxMembersPerRoom int `json:"max_members_per_room"`
	// MaxRelayStreamsPerConn 是单个成员连接允许的并发 TCP 中继流上限。
	// 控制流占用 1 条双向流额度，不计入该值。
	MaxRelayStreamsPerConn int `json:"max_relay_streams_per_conn"`
	// MaxRelayStreamsPerHost 是单个房主连接跨所有房间允许的并发 TCP 中继流上限。
	MaxRelayStreamsPerHost int `json:"max_relay_streams_per_host"`
	// MaxUDPFlowsPerConn 是单个成员连接允许的并发 UDP 流（flow_id）上限。
	MaxUDPFlowsPerConn int `json:"max_udp_flows_per_conn"`
	// MaxUDPRoutesPerHost 是单个房主连接跨所有房间允许的并发 UDP 路由上限。
	MaxUDPRoutesPerHost int `json:"max_udp_routes_per_host"`
	// MaxControlPayload 是控制帧载荷（不含 8 字节帧头）的最大字节数。
	MaxControlPayload int `json:"max_control_payload"`
	// MaxDatagramSize 是中继数据报（含 40 字节头与分片数据）的最大字节数。
	MaxDatagramSize int `json:"max_datagram_size"`
	// UDPFlowIdleSeconds 是 UDP 流/路由的空闲回收时间（双向均无数据报）。
	UDPFlowIdleSeconds int `json:"udp_flow_idle_seconds"`
}

// DefaultLimits 返回默认资源上限。
func DefaultLimits() Limits {
	return Limits{
		MaxRooms:               16,
		MaxServicesPerRoom:     32,
		MaxMembersPerRoom:      32,
		MaxRelayStreamsPerConn: 128,
		MaxRelayStreamsPerHost: 1024,
		MaxUDPFlowsPerConn:     64,
		MaxUDPRoutesPerHost:    2048,
		MaxControlPayload:      MaxControlPayload,
		MaxDatagramSize:        MaxRelayDatagramSize,
		UDPFlowIdleSeconds:     60,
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
		{"max_rooms", &out.MaxRooms, d.MaxRooms, 1, HardMaxRooms},
		{"max_services_per_room", &out.MaxServicesPerRoom, d.MaxServicesPerRoom, 1, HardMaxServicesPerRoom},
		{"max_members_per_room", &out.MaxMembersPerRoom, d.MaxMembersPerRoom, 1, HardMaxMembersPerRoom},
		{"max_relay_streams_per_conn", &out.MaxRelayStreamsPerConn, d.MaxRelayStreamsPerConn, 1, HardMaxRelayStreamsPerConn},
		{"max_relay_streams_per_host", &out.MaxRelayStreamsPerHost, d.MaxRelayStreamsPerHost, 1, HardMaxRelayStreamsPerHost},
		{"max_udp_flows_per_conn", &out.MaxUDPFlowsPerConn, d.MaxUDPFlowsPerConn, 1, HardMaxUDPFlowsPerConn},
		{"max_udp_routes_per_host", &out.MaxUDPRoutesPerHost, d.MaxUDPRoutesPerHost, 1, HardMaxUDPRoutesPerHost},
		{"max_control_payload", &out.MaxControlPayload, d.MaxControlPayload, 1024, HardMaxControlPayload},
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
		{"max_rooms", l.MaxRooms, 1, HardMaxRooms},
		{"max_services_per_room", l.MaxServicesPerRoom, 1, HardMaxServicesPerRoom},
		{"max_members_per_room", l.MaxMembersPerRoom, 1, HardMaxMembersPerRoom},
		{"max_relay_streams_per_conn", l.MaxRelayStreamsPerConn, 1, HardMaxRelayStreamsPerConn},
		{"max_relay_streams_per_host", l.MaxRelayStreamsPerHost, 1, HardMaxRelayStreamsPerHost},
		{"max_udp_flows_per_conn", l.MaxUDPFlowsPerConn, 1, HardMaxUDPFlowsPerConn},
		{"max_udp_routes_per_host", l.MaxUDPRoutesPerHost, 1, HardMaxUDPRoutesPerHost},
		{"max_control_payload", l.MaxControlPayload, 1024, HardMaxControlPayload},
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
