package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

// 本文件定义 gamelink/2 的可选 VLAN（虚拟局域网）扩展契约的共享类型、常量与校验辅助。
// VLAN 是可选能力（CapabilityVLAN）：旧服务端不识别 HELLO.capabilities / CAPABILITY_QUERY，
// 新客户端可据此判定“旧服务端不支持”；旧客户端忽略未知事件并永不发送 VLAN 请求。
// 数据面（VLANDatagram、IPv4 校验/转发分类、IPC）见 vlan_datagram.go / vlan_ipv4.go / vlan_ipc.go。

const (
	// CapabilityVLAN 是 VLAN 扩展能力名（HELLO / CAPABILITY_QUERY 的能力列表元素）。
	CapabilityVLAN = "vlan"
	// VLANCapabilityVersion 是 VLANCapability JSON 结构的契约版本（当前仅 1）。
	VLANCapabilityVersion = 1

	// 租约分配模式（VLANJoinRequest.Mode / VLANLeaseRequest.Mode / VLANLease.Mode）。
	VLANModeAuto   = "auto"   // 从房间自动池分配（服务端选最低可用地址）
	VLANModeStatic = "static" // 使用 requested_ip（必须位于房间允许的静态范围）

	// 房间 IPv4 子网约束：仅 RFC1918 私网、/16../29（仅 IPv4；无 IPv6 / 无出口网关 / 无 DHCP）。
	VLANMinPrefixLen = 16
	VLANMaxPrefixLen = 29

	// 资源硬上限（与默认能力值；服务端必须在 VLANCapability 中通告不超过硬上限的实际值）。
	HardMaxVLANRoomsPerNetwork         = 4  // 每网络房间数硬上限（默认亦为 4）
	HardMaxVLANLeasesPerRoom           = 64 // 每房间租约数硬上限（含离线保留租约；默认亦为 64）
	HardMaxVLANPacketsPerSecondPerConn = 10000
	HardMaxVLANPacketsPerSecondPerRoom = 50000
	HardMaxVLANBytesPerSecondPerConn   = 16 << 20 // 16 MiB/s
	HardMaxVLANBytesPerSecondPerRoom   = 64 << 20 // 64 MiB/s

	// 默认速率上限（DefaultVLANCapability；令牌桶 burst 建议等于每秒速率）。
	DefaultVLANPacketsPerSecondPerConn = 1000
	DefaultVLANPacketsPerSecondPerRoom = 5000
	DefaultVLANBytesPerSecondPerConn   = 4 << 20  // 4 MiB/s
	DefaultVLANBytesPerSecondPerRoom   = 32 << 20 // 32 MiB/s

	// 虚拟网卡 MTU 与 IPv4 包边界。
	VLANMinMTU            = 576
	VLANDefaultMTU        = 1400 // 默认虚拟适配器 MTU（也即默认 VLANCapability.MTU）
	VLANMaxMTU            = 1400
	MinVLANIPv4PacketSize = 20 // IPv4 最小头
	MaxVLANIPv4PacketSize = 1500
	MaxVLANFragmentCount  = 4
)

// ErrInvalidVLANRoom 表示房间配置/快照校验失败；细分原因见 ErrVLANInvalidSubnet / ErrVLANInvalidRange。
var (
	ErrInvalidVLANRoom   = errors.New("protocol: invalid VLAN room")
	ErrVLANInvalidSubnet = fmt.Errorf("%w: invalid subnet", ErrInvalidVLANRoom)
	ErrVLANInvalidRange  = fmt.Errorf("%w: invalid address range", ErrInvalidVLANRoom)
	ErrInvalidVLANLease  = errors.New("protocol: invalid VLAN lease")
	ErrInvalidVLANState  = errors.New("protocol: invalid VLAN state")
)

// VLANRoomID 是 64 位房间标识，由服务端在 VLAN_ROOM_CREATE 时随机分配（网络内唯一）。
// JSON 文本形式为 16 位小写十六进制字符串。
type VLANRoomID [8]byte

// NewVLANRoomID 生成随机房间标识（服务端使用）。
func NewVLANRoomID() (VLANRoomID, error) {
	var id VLANRoomID
	err := randFill(id[:])
	return id, err
}

// ParseVLANRoomID 解析 16 位十六进制房间标识（接受大写，输出规范化为小写）。
func ParseVLANRoomID(s string) (VLANRoomID, error) {
	var id VLANRoomID
	err := decodeHexExact("room_id", s, id[:])
	return id, err
}

func (id VLANRoomID) String() string               { return encodeHex(id[:]) }
func (id VLANRoomID) IsZero() bool                 { return id == VLANRoomID{} }
func (id VLANRoomID) MarshalText() ([]byte, error) { return []byte(id.String()), nil }
func (id *VLANRoomID) UnmarshalText(text []byte) error {
	return decodeHexExact("room_id", string(text), id[:])
}

// VLANCapability 是服务端通告的 VLAN 扩展能力与资源上限（HELLO 的 ServerHelloData.VLAN 与
// CAPABILITY_QUERY 响应共用）。只有能力列表包含 CapabilityVLAN 时该字段才应出现。
type VLANCapability struct {
	Version                 int `json:"version"`               // 必须为 1
	MaxRoomsPerNetwork      int `json:"max_rooms_per_network"` // 1..HardMaxVLANRoomsPerNetwork
	MaxLeasesPerRoom        int `json:"max_leases_per_room"`   // 1..HardMaxVLANLeasesPerRoom
	MTU                     int `json:"mtu"`                   // 虚拟适配器 MTU：576..1400
	MaxPacketSize           int `json:"max_packet_size"`       // 单个 IPv4 包上限：576..1500
	MaxDatagramSize         int `json:"max_datagram_size"`     // 单个 QUIC DATAGRAM 应用载荷上限（含 40 字节 VLAN 头）：576..1200
	MaxFragments            int `json:"max_fragments"`         // 单包最大分片数：1..4
	PacketsPerSecondPerConn int `json:"packets_per_second_per_conn"`
	PacketsPerSecondPerRoom int `json:"packets_per_second_per_room"`
	BytesPerSecondPerConn   int `json:"bytes_per_second_per_conn"`
	BytesPerSecondPerRoom   int `json:"bytes_per_second_per_room"`
}

// DefaultVLANCapability 返回 v0.2.5 默认 VLAN 能力/限额。
func DefaultVLANCapability() VLANCapability {
	return VLANCapability{
		Version:                 VLANCapabilityVersion,
		MaxRoomsPerNetwork:      HardMaxVLANRoomsPerNetwork,
		MaxLeasesPerRoom:        HardMaxVLANLeasesPerRoom,
		MTU:                     VLANDefaultMTU,
		MaxPacketSize:           MaxVLANIPv4PacketSize,
		MaxDatagramSize:         MaxVLANDatagramSize,
		MaxFragments:            MaxVLANFragmentCount,
		PacketsPerSecondPerConn: DefaultVLANPacketsPerSecondPerConn,
		PacketsPerSecondPerRoom: DefaultVLANPacketsPerSecondPerRoom,
		BytesPerSecondPerConn:   DefaultVLANBytesPerSecondPerConn,
		BytesPerSecondPerRoom:   DefaultVLANBytesPerSecondPerRoom,
	}
}

// Validate 严格校验能力字段（零值不视为默认值）。失败返回包装 ErrInvalidVLANRoom 之外的普通错误；
// 调用方可用错误文本记录，不涉及敏感信息。
func (c VLANCapability) Validate() error {
	if c.Version != VLANCapabilityVersion {
		return fmt.Errorf("protocol: vlan capability version %d unsupported (want %d)", c.Version, VLANCapabilityVersion)
	}
	type rng struct {
		name     string
		val      int
		min, max int
	}
	checks := []rng{
		{"max_rooms_per_network", c.MaxRoomsPerNetwork, 1, HardMaxVLANRoomsPerNetwork},
		{"max_leases_per_room", c.MaxLeasesPerRoom, 1, HardMaxVLANLeasesPerRoom},
		{"mtu", c.MTU, VLANMinMTU, VLANMaxMTU},
		{"max_packet_size", c.MaxPacketSize, VLANMinMTU, MaxVLANIPv4PacketSize},
		{"max_datagram_size", c.MaxDatagramSize, HardMinDatagramSize, MaxVLANDatagramSize},
		{"max_fragments", c.MaxFragments, 1, MaxVLANFragmentCount},
		{"packets_per_second_per_conn", c.PacketsPerSecondPerConn, 1, HardMaxVLANPacketsPerSecondPerConn},
		{"packets_per_second_per_room", c.PacketsPerSecondPerRoom, 1, HardMaxVLANPacketsPerSecondPerRoom},
		{"bytes_per_second_per_conn", c.BytesPerSecondPerConn, 1, HardMaxVLANBytesPerSecondPerConn},
		{"bytes_per_second_per_room", c.BytesPerSecondPerRoom, 1, HardMaxVLANBytesPerSecondPerRoom},
	}
	for _, ch := range checks {
		if ch.val < ch.min || ch.val > ch.max {
			return fmt.Errorf("protocol: vlan capability %s=%d out of range [%d, %d]", ch.name, ch.val, ch.min, ch.max)
		}
	}
	if c.MTU > c.MaxPacketSize {
		return fmt.Errorf("protocol: vlan capability mtu=%d exceeds max_packet_size=%d", c.MTU, c.MaxPacketSize)
	}
	if (c.MaxDatagramSize-VLANHeaderSize)*c.MaxFragments < c.MaxPacketSize {
		return fmt.Errorf("protocol: vlan capability max_datagram_size=%d x max_fragments=%d cannot carry max_packet_size=%d", c.MaxDatagramSize, c.MaxFragments, c.MaxPacketSize)
	}
	return nil
}

// DefaultCapabilities 返回 v0.2.5 新服务端/客户端在 HELLO 中通告的能力列表。
func DefaultCapabilities() []string { return []string{CapabilityVLAN} }

// HasCapability 报告能力列表是否包含 name（精确匹配，区分大小写）。
func HasCapability(caps []string, name string) bool {
	for _, c := range caps {
		if c == name {
			return true
		}
	}
	return false
}

// VLAN 参与/管理权限辅助（server 强制、client 预检、qa 对照共用）。

// CanManageVLANRooms 报告角色是否可创建/修改/删除 VLAN 房间：仅房主与管理员。
func CanManageVLANRooms(role Role) bool { return role == RoleHost || role == RoleAdmin }

// CanJoinVLAN 报告角色是否可加入房间/申请或变更租约：房主、管理员、玩家可；访客（RoleGuest）拒绝（FORBIDDEN）。
func CanJoinVLAN(role Role) bool {
	return role == RoleHost || role == RoleAdmin || role == RolePlayer
}

// CanLeaveVLAN 报告角色是否可调用 VLAN_LEAVE：任意已绑定角色（含访客）；离开总是幂等，
// 无租约时为成功 no-op。访客不会持有租约（无法加入）。
func CanLeaveVLAN(role Role) bool { return role.Valid() }

// VLANRoomConfig 是房间可编辑字段（创建/更新请求共用；VLANRoom 含系统字段）。
type VLANRoomConfig struct {
	Name        string
	Subnet      string // 规范 IPv4 CIDR（网络地址），如 "10.42.0.0/24"
	PoolStart   string // 自动池起始地址（含），规范点分十进制
	PoolEnd     string // 自动池结束地址（含）
	StaticStart string // 可选静态范围起始地址（含）；与 StaticEnd 必须同时为空或同时非空
	StaticEnd   string // 可选静态范围结束地址（含）
}

// VLANRoom 是房间的完整快照：服务端分配的 room_id、所属网络、可编辑字段与时间戳。
// rooms 列表按 (created_at ASC, room_id ASC) 排序；room 名称在同网络内唯一；同网络房间子网两两不重叠。
type VLANRoom struct {
	RoomID      VLANRoomID `json:"room_id"`
	NetworkID   NetworkID  `json:"network_id"`
	Name        string     `json:"name"`
	Subnet      string     `json:"subnet"`                 // 规范 IPv4 CIDR（网络地址），如 "10.42.0.0/24"
	PoolStart   string     `json:"pool_start"`             // 自动池起始（含）
	PoolEnd     string     `json:"pool_end"`               // 自动池结束（含）
	StaticStart string     `json:"static_start,omitempty"` // 可选静态范围起始（含）
	StaticEnd   string     `json:"static_end,omitempty"`   // 可选静态范围结束（含）
	CreatedAt   int64      `json:"created_at"`
	UpdatedAt   int64      `json:"updated_at"`
}

// VLANLease 是参与者在房间内的 IPv4 租约快照（也是持久化记录）。
//   - owner_type="host"：owner_id 全零（房主是服务器全局唯一主体，可同时绑定多个网络，但全局仍只能加入一个房间）；
//   - owner_type="member"：owner_id 为成员 ID（须存在于该网络且当前角色为管理员/玩家，访客不得持有租约）。
//
// 租约无时间过期（不设 TTL、不续期）；成员断线后保留（离线不转发），重连恢复同一租约；服务端重启后恢复。
// 释放/清理仅由：主动 LEAVE、被踢出、降级为访客、房间删除、网络删除、房间配置更新导致该 IP 不再合法、服务端状态清理。
type VLANLease struct {
	NetworkID  NetworkID  `json:"network_id"`
	RoomID     VLANRoomID `json:"room_id"`
	OwnerType  string     `json:"owner_type"` // "host" | "member"
	OwnerID    MemberID   `json:"owner_id"`   // 成员 ID；房主租约为全零
	IP         string     `json:"ip"`         // 规范 IPv4（点分十进制）
	Mode       string     `json:"mode"`       // "auto" | "static"
	AssignedAt int64      `json:"assigned_at"`
	UpdatedAt  int64      `json:"updated_at"`
}

// VLANRoomPlan 是房间配置解析后的地址规划（netip 值），供服务端分配/校验、客户端与 helper 复用。
// 静态范围缺省时 StaticStart/StaticEnd 为零值且 HasStaticRange=false：此时静态 IP 允许整个可用主机范围
// 内、自动池之外的地址；若自动池覆盖整个可用主机范围，则无可分配静态地址（静态请求返回 VLAN_IP_NOT_ALLOWED）。
type VLANRoomPlan struct {
	Subnet         netip.Prefix
	NetworkAddr    netip.Addr
	BroadcastAddr  netip.Addr
	FirstHost      netip.Addr
	LastHost       netip.Addr
	PoolStart      netip.Addr
	PoolEnd        netip.Addr
	StaticStart    netip.Addr
	StaticEnd      netip.Addr
	HasStaticRange bool
}

func ipv4PrefixBounds(p netip.Prefix) (network, broadcast netip.Addr) {
	a := p.Masked().Addr().As4()
	v := binary.BigEndian.Uint32(a[:])
	hostMask := uint32(0)
	if p.Bits() < 32 {
		hostMask = (uint32(1) << (32 - p.Bits())) - 1
	}
	var nb, bb [4]byte
	binary.BigEndian.PutUint32(nb[:], v)
	binary.BigEndian.PutUint32(bb[:], v|hostMask)
	return netip.AddrFrom4(nb), netip.AddrFrom4(bb)
}

func ipv4ToUint32(a netip.Addr) uint32 {
	b := a.As4()
	return binary.BigEndian.Uint32(b[:])
}

func isVLANPrivateIPv4(a netip.Addr) bool {
	if !a.Is4() {
		return false
	}
	for _, block := range []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
	} {
		if block.Contains(a) {
			return true
		}
	}
	return false
}

// parseCanonicalVLANIPv4 解析规范点分十进制 IPv4（拒绝 IPv6、IPv4-mapped、zone、前导零与空白）。
func parseCanonicalVLANIPv4(s string) (netip.Addr, bool) {
	if s == "" || strings.TrimSpace(s) != s {
		return netip.Addr{}, false
	}
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is4() || a.Zone() != "" || a.String() != s {
		return netip.Addr{}, false
	}
	return a, true
}

// ParseVLANIPv4 是 parseCanonicalVLANIPv4 的导出形式：解析规范点分十进制 IPv4
// （如 "10.42.0.150"；拒绝 IPv6、IPv4-mapped、zone、前导零、空白与 CIDR 后缀）。
// 服务端校验 requested_ip / 客户端校验 helper 配置时共用，避免各自解析规则漂移。
func ParseVLANIPv4(s string) (netip.Addr, bool) { return parseCanonicalVLANIPv4(s) }

func addrInInclusive(a, lo, hi netip.Addr) bool {
	return a.Compare(lo) >= 0 && a.Compare(hi) <= 0
}

// ParseVLANRoomPlan 校验房间配置并返回地址规划：
//   - 名称：ValidName；
//   - subnet：规范 IPv4 CIDR，前缀长度 /16../29，完全位于 RFC1918 私网块（10/8、172.16/12、192.168/16）；
//   - pool_start..pool_end：规范 IPv4、均在 [网络地址+1, 广播地址-1] 内且 start<=end；
//   - static_start/static_end：同时为空或同时非空；非空时均在可用主机范围内、start<=end，且与自动池不重叠。
//
// 子网非法（格式/前缀长度/非私网/主机位非零）包装 ErrVLANInvalidSubnet；范围非法包装 ErrVLANInvalidRange；
// 名称非法包装 ErrInvalidVLANRoom（三者均满足 errors.Is(err, ErrInvalidVLANRoom)）。
func ParseVLANRoomPlan(cfg VLANRoomConfig) (VLANRoomPlan, error) {
	var plan VLANRoomPlan
	if !ValidName(cfg.Name) {
		return plan, fmt.Errorf("%w: invalid room name", ErrInvalidVLANRoom)
	}
	if cfg.Subnet == "" || strings.TrimSpace(cfg.Subnet) != cfg.Subnet {
		return plan, fmt.Errorf("%w: empty or padded subnet", ErrVLANInvalidSubnet)
	}
	prefix, err := netip.ParsePrefix(cfg.Subnet)
	if err != nil || !prefix.Addr().Is4() || prefix.Addr().Zone() != "" {
		return plan, fmt.Errorf("%w: must be an IPv4 CIDR", ErrVLANInvalidSubnet)
	}
	if prefix.Masked() != prefix || prefix.String() != cfg.Subnet {
		return plan, fmt.Errorf("%w: subnet must be in canonical network form (host bits zero)", ErrVLANInvalidSubnet)
	}
	if prefix.Bits() < VLANMinPrefixLen || prefix.Bits() > VLANMaxPrefixLen {
		return plan, fmt.Errorf("%w: prefix length /%d out of range /%d../%d", ErrVLANInvalidSubnet, prefix.Bits(), VLANMinPrefixLen, VLANMaxPrefixLen)
	}
	networkAddr, broadcastAddr := ipv4PrefixBounds(prefix)
	if !isVLANPrivateIPv4(networkAddr) || !isVLANPrivateIPv4(broadcastAddr) {
		return plan, fmt.Errorf("%w: subnet must be inside RFC1918 private ranges (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16)", ErrVLANInvalidSubnet)
	}
	firstHost := networkAddr.Next()
	lastHost := broadcastAddr.Prev()

	poolStart, ok := parseCanonicalVLANIPv4(cfg.PoolStart)
	if !ok {
		return plan, fmt.Errorf("%w: pool_start must be a canonical IPv4 address", ErrVLANInvalidRange)
	}
	poolEnd, ok := parseCanonicalVLANIPv4(cfg.PoolEnd)
	if !ok {
		return plan, fmt.Errorf("%w: pool_end must be a canonical IPv4 address", ErrVLANInvalidRange)
	}
	if !addrInInclusive(poolStart, firstHost, lastHost) || !addrInInclusive(poolEnd, firstHost, lastHost) {
		return plan, fmt.Errorf("%w: auto pool must lie within usable hosts %s..%s (network/broadcast addresses are reserved)", ErrVLANInvalidRange, firstHost, lastHost)
	}
	if poolStart.Compare(poolEnd) > 0 {
		return plan, fmt.Errorf("%w: pool_start must not be greater than pool_end", ErrVLANInvalidRange)
	}

	hasStaticStart, hasStaticEnd := cfg.StaticStart != "", cfg.StaticEnd != ""
	if hasStaticStart != hasStaticEnd {
		return plan, fmt.Errorf("%w: static_start and static_end must both be empty or both be set", ErrVLANInvalidRange)
	}
	plan = VLANRoomPlan{
		Subnet:        prefix,
		NetworkAddr:   networkAddr,
		BroadcastAddr: broadcastAddr,
		FirstHost:     firstHost,
		LastHost:      lastHost,
		PoolStart:     poolStart,
		PoolEnd:       poolEnd,
	}
	if hasStaticStart {
		staticStart, ok1 := parseCanonicalVLANIPv4(cfg.StaticStart)
		staticEnd, ok2 := parseCanonicalVLANIPv4(cfg.StaticEnd)
		if !ok1 || !ok2 {
			return VLANRoomPlan{}, fmt.Errorf("%w: static range addresses must be canonical IPv4 addresses", ErrVLANInvalidRange)
		}
		if !addrInInclusive(staticStart, firstHost, lastHost) || !addrInInclusive(staticEnd, firstHost, lastHost) {
			return VLANRoomPlan{}, fmt.Errorf("%w: static range must lie within usable hosts %s..%s", ErrVLANInvalidRange, firstHost, lastHost)
		}
		if staticStart.Compare(staticEnd) > 0 {
			return VLANRoomPlan{}, fmt.Errorf("%w: static_start must not be greater than static_end", ErrVLANInvalidRange)
		}
		if ipv4RangesOverlap(poolStart, poolEnd, staticStart, staticEnd) {
			return VLANRoomPlan{}, fmt.Errorf("%w: static range must not overlap the auto pool", ErrVLANInvalidRange)
		}
		plan.StaticStart, plan.StaticEnd, plan.HasStaticRange = staticStart, staticEnd, true
	}
	return plan, nil
}

// ValidateVLANRoomConfig 校验房间可编辑字段（见 ParseVLANRoomPlan）。
func ValidateVLANRoomConfig(cfg VLANRoomConfig) error {
	_, err := ParseVLANRoomPlan(cfg)
	return err
}

func ipv4RangesOverlap(aStart, aEnd, bStart, bEnd netip.Addr) bool {
	return aStart.Compare(bEnd) <= 0 && bStart.Compare(aEnd) <= 0
}

// Config 返回房间的可编辑字段。
func (r VLANRoom) Config() VLANRoomConfig {
	return VLANRoomConfig{
		Name:        r.Name,
		Subnet:      r.Subnet,
		PoolStart:   r.PoolStart,
		PoolEnd:     r.PoolEnd,
		StaticStart: r.StaticStart,
		StaticEnd:   r.StaticEnd,
	}
}

// Plan 解析房间的地址规划（房间非法时返回错误）。
func (r VLANRoom) Plan() (VLANRoomPlan, error) { return ParseVLANRoomPlan(r.Config()) }

// Validate 校验完整房间快照：ID/网络非零、可编辑字段合法、created_at>0、updated_at>=created_at。
func (r VLANRoom) Validate() error {
	if r.RoomID.IsZero() {
		return fmt.Errorf("%w: room_id is zero", ErrInvalidVLANRoom)
	}
	if r.NetworkID.IsZero() {
		return fmt.Errorf("%w: network_id is zero", ErrInvalidVLANRoom)
	}
	if _, err := ParseVLANRoomPlan(r.Config()); err != nil {
		return err
	}
	if r.CreatedAt <= 0 || r.UpdatedAt < r.CreatedAt {
		return fmt.Errorf("%w: invalid created_at/updated_at", ErrInvalidVLANRoom)
	}
	return nil
}

// PoolContains 报告 ip 是否落在自动池闭区间内。
func (p VLANRoomPlan) PoolContains(ip netip.Addr) bool {
	if !ip.Is4() {
		return false
	}
	return addrInInclusive(ip, p.PoolStart, p.PoolEnd)
}

// StaticAllowed 报告 ip 是否允许作为静态租约地址：
//   - 配置了静态范围时：[StaticStart, StaticEnd] 闭区间内；
//   - 未配置静态范围时：可用主机范围 [FirstHost, LastHost] 内且不在自动池内。
func (p VLANRoomPlan) StaticAllowed(ip netip.Addr) bool {
	if !ip.Is4() {
		return false
	}
	if p.HasStaticRange {
		return addrInInclusive(ip, p.StaticStart, p.StaticEnd)
	}
	return addrInInclusive(ip, p.FirstHost, p.LastHost) && !p.PoolContains(ip)
}

// LeaseIPAllowed 报告 ip 是否在 mode 下可分配给租约（auto → 自动池；static → StaticAllowed）。
func (p VLANRoomPlan) LeaseIPAllowed(mode string, ip netip.Addr) bool {
	switch mode {
	case VLANModeAuto:
		return p.PoolContains(ip)
	case VLANModeStatic:
		return p.StaticAllowed(ip)
	default:
		return false
	}
}

// ValidVLANMode 报告 mode 是否为 "auto" 或 "static"。
func ValidVLANMode(mode string) bool { return mode == VLANModeAuto || mode == VLANModeStatic }

// ValidateVLANLease 校验租约的基本字段（不检查其与房间规划/角色的匹配；见 MatchesRoom 与 ServerState 校验）。
func ValidateVLANLease(l VLANLease) error {
	if l.NetworkID.IsZero() {
		return fmt.Errorf("%w: network_id is zero", ErrInvalidVLANLease)
	}
	if l.RoomID.IsZero() {
		return fmt.Errorf("%w: room_id is zero", ErrInvalidVLANLease)
	}
	switch l.OwnerType {
	case OwnerTypeHost:
		if !l.OwnerID.IsZero() {
			return fmt.Errorf("%w: host lease must have zero owner_id", ErrInvalidVLANLease)
		}
	case OwnerTypeMember:
		if l.OwnerID.IsZero() {
			return fmt.Errorf("%w: member lease has zero owner_id", ErrInvalidVLANLease)
		}
	default:
		return fmt.Errorf("%w: owner_type must be %q or %q", ErrInvalidVLANLease, OwnerTypeHost, OwnerTypeMember)
	}
	if _, ok := parseCanonicalVLANIPv4(l.IP); !ok {
		return fmt.Errorf("%w: ip must be a canonical IPv4 address", ErrInvalidVLANLease)
	}
	if !ValidVLANMode(l.Mode) {
		return fmt.Errorf("%w: mode must be %q or %q", ErrInvalidVLANLease, VLANModeAuto, VLANModeStatic)
	}
	if l.AssignedAt <= 0 || l.UpdatedAt < l.AssignedAt {
		return fmt.Errorf("%w: invalid assigned_at/updated_at", ErrInvalidVLANLease)
	}
	return nil
}

// MatchesRoom 校验租约属于该房间且其 IP 在房间规划下对租约模式合法。
func (l VLANLease) MatchesRoom(room VLANRoom) error {
	if err := ValidateVLANLease(l); err != nil {
		return err
	}
	if err := room.Validate(); err != nil {
		return err
	}
	if l.NetworkID != room.NetworkID {
		return fmt.Errorf("%w: lease network_id does not match room", ErrInvalidVLANLease)
	}
	if l.RoomID != room.RoomID {
		return fmt.Errorf("%w: lease room_id does not match room", ErrInvalidVLANLease)
	}
	plan, err := room.Plan()
	if err != nil {
		return err
	}
	ip, ok := parseCanonicalVLANIPv4(l.IP)
	if !ok || !plan.LeaseIPAllowed(l.Mode, ip) {
		return fmt.Errorf("%w: ip %s is not allocatable for mode %q in room %s", ErrInvalidVLANLease, l.IP, l.Mode, room.RoomID)
	}
	return nil
}

// VLANLeaseOwnerKey 是参与者身份键（房主 owner_id 全零；成员为 member_id）。
// 同一服务端内该键在全部网络的全部房间中至多出现一次（全局单房间约束）。
func (l VLANLease) participantKey() string {
	return l.OwnerType + ":" + l.OwnerID.String()
}

// VLANState 是单个网络的房间与租约全量快照：VLAN_ROOM_LIST 与全部 VLAN 变更请求的成功 data，
// 以及 EVENT_VLAN_STATE（类型别名）的事件载荷。rooms/leases 始终为数组（空为 []，不为 null）。
// 仅包含房间配置与租约（不含联网状态/成员在线/设备信息）；租约含离线保留项。
type VLANState struct {
	NetworkID NetworkID   `json:"network_id"`
	Rooms     []VLANRoom  `json:"rooms"`
	Leases    []VLANLease `json:"leases"`
}

// Validate 校验单网络 VLAN 快照的不变量：
//   - network_id 非零；房间数 ≤ HardMaxVLANRoomsPerNetwork；每个房间合法、归属本网络、room_id/名称唯一、子网两两不重叠；
//   - 每房间租约数 ≤ HardMaxVLANLeasesPerRoom；租约合法且属于本网络现有房间、IP 符合该房间规划与模式；
//   - 同一房间内 IP 唯一、参与者唯一；同一参与者在本网络内至多一个租约（单房间）。
func (s VLANState) Validate() error {
	if s.NetworkID.IsZero() {
		return fmt.Errorf("%w: network_id is zero", ErrInvalidVLANState)
	}
	if len(s.Rooms) > HardMaxVLANRoomsPerNetwork {
		return fmt.Errorf("%w: too many rooms: %d > %d", ErrInvalidVLANState, len(s.Rooms), HardMaxVLANRoomsPerNetwork)
	}
	roomsByID := make(map[VLANRoomID]VLANRoom, len(s.Rooms))
	plans := make(map[VLANRoomID]VLANRoomPlan, len(s.Rooms))
	names := make(map[string]struct{}, len(s.Rooms))
	for i := range s.Rooms {
		r := s.Rooms[i]
		if err := r.Validate(); err != nil {
			return fmt.Errorf("%w: rooms[%d]: %v", ErrInvalidVLANState, i, err)
		}
		if r.NetworkID != s.NetworkID {
			return fmt.Errorf("%w: rooms[%d] network_id does not match state", ErrInvalidVLANState, i)
		}
		if _, dup := roomsByID[r.RoomID]; dup {
			return fmt.Errorf("%w: duplicate room_id %s", ErrInvalidVLANState, r.RoomID)
		}
		if _, dup := names[r.Name]; dup {
			return fmt.Errorf("%w: duplicate room name", ErrInvalidVLANState)
		}
		plan, err := r.Plan()
		if err != nil {
			return fmt.Errorf("%w: rooms[%d]: %v", ErrInvalidVLANState, i, err)
		}
		for otherID, other := range plans {
			if plan.Subnet.Overlaps(other.Subnet) {
				return fmt.Errorf("%w: room %s subnet overlaps room %s", ErrInvalidVLANState, r.RoomID, otherID)
			}
		}
		roomsByID[r.RoomID] = r
		plans[r.RoomID] = plan
		names[r.Name] = struct{}{}
	}
	leaseCounts := make(map[VLANRoomID]int)
	seenIP := make(map[VLANRoomID]map[string]struct{})
	seenOwnerInRoom := make(map[string]VLANRoomID)
	seenParticipant := make(map[string]VLANRoomID)
	for i := range s.Leases {
		l := s.Leases[i]
		if err := ValidateVLANLease(l); err != nil {
			return fmt.Errorf("%w: leases[%d]: %v", ErrInvalidVLANState, i, err)
		}
		if l.NetworkID != s.NetworkID {
			return fmt.Errorf("%w: leases[%d] network_id does not match state", ErrInvalidVLANState, i)
		}
		room, ok := roomsByID[l.RoomID]
		if !ok {
			return fmt.Errorf("%w: lease references unknown room %s", ErrInvalidVLANState, l.RoomID)
		}
		if err := l.MatchesRoom(room); err != nil {
			return fmt.Errorf("%w: leases[%d]: %v", ErrInvalidVLANState, i, err)
		}
		leaseCounts[l.RoomID]++
		if leaseCounts[l.RoomID] > HardMaxVLANLeasesPerRoom {
			return fmt.Errorf("%w: room %s has too many leases (> %d)", ErrInvalidVLANState, l.RoomID, HardMaxVLANLeasesPerRoom)
		}
		if seenIP[l.RoomID] == nil {
			seenIP[l.RoomID] = make(map[string]struct{})
		}
		if _, dup := seenIP[l.RoomID][l.IP]; dup {
			return fmt.Errorf("%w: duplicate IP %s in room %s", ErrInvalidVLANState, l.IP, l.RoomID)
		}
		seenIP[l.RoomID][l.IP] = struct{}{}
		ownerInRoomKey := l.RoomID.String() + "/" + l.participantKey()
		if _, dup := seenOwnerInRoom[ownerInRoomKey]; dup {
			return fmt.Errorf("%w: participant holds more than one lease in room %s", ErrInvalidVLANState, l.RoomID)
		}
		seenOwnerInRoom[ownerInRoomKey] = l.RoomID
		key := l.participantKey()
		if prev, dup := seenParticipant[key]; dup {
			return fmt.Errorf("%w: participant holds leases in both room %s and room %s (only one room is allowed)", ErrInvalidVLANState, prev, l.RoomID)
		}
		seenParticipant[key] = l.RoomID
	}
	return nil
}

// SortVLANRooms 按 (created_at ASC, room_id ASC) 排序房间（快照/持久化确定性顺序）。
func SortVLANRooms(rooms []VLANRoom) {
	sort.SliceStable(rooms, func(i, j int) bool {
		if rooms[i].CreatedAt != rooms[j].CreatedAt {
			return rooms[i].CreatedAt < rooms[j].CreatedAt
		}
		return rooms[i].RoomID.String() < rooms[j].RoomID.String()
	})
}

// SortVLANLeases 按 (room_id ASC, IPv4 数值 ASC) 排序租约。
func SortVLANLeases(leases []VLANLease) {
	sort.SliceStable(leases, func(i, j int) bool {
		ri, rj := leases[i].RoomID.String(), leases[j].RoomID.String()
		if ri != rj {
			return ri < rj
		}
		return vlanLeaseIPLess(leases[i].IP, leases[j].IP)
	})
}

func vlanLeaseIPLess(a, b string) bool {
	ai, aok := parseCanonicalVLANIPv4(a)
	bi, bok := parseCanonicalVLANIPv4(b)
	switch {
	case aok && bok:
		return ipv4ToUint32(ai) < ipv4ToUint32(bi)
	case aok != bok:
		return aok
	default:
		return a < b
	}
}
