package protocol

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"time"
)

// 本文件是 Windows 虚拟局域网扩展 helper/service ↔ 桌面客户端核心的命名管道 IPC 共享契约：
// 管道名、帧格式、控制消息（HELLO / REQUEST / RESPONSE / EVENT）与 IPv4 数据帧的纯 Go 编解码/校验。
// 不含任何 Windows API 调用；扩展 helper 与桌面后端都导入本包，避免两侧各自实现导致漂移。
//
// 传输：Windows 字节模式命名管道 \\.\pipe\GameLinkVlanHelper（VLANIPCPipeName）；每帧 = 8 字节头 + 载荷。
// 服务端（helper，LocalSystem 服务 GameLinkVlanHelper）创建管道实例，DACL 仅允许
// NT AUTHORITY\SYSTEM、BUILTIN\Administrators 与安装时登记（install --user-sid）的交互用户 SID 完全控制；
// 其他用户拒绝访问。一次只服务一个活动控制会话；新连接完成 HELLO 时旧会话立即作废并清理其状态。
//
// 帧头（网络字节序）：
//
//	偏移 0  version  uint8  = 1
//	偏移 1  type     uint8  （IPCFrameType）
//	偏移 2  reserved uint16 = 0
//	偏移 4  length   uint32 载荷字节数（不含 8 字节头）
//	偏移 8  payload  [length]byte
//
// 握手：连接后 5 秒内客户端必须首先发送 IPCFrameHello（JSON IPCHello）；helper 以 IPCFrameHelloAck（JSON IPCHelloAck）
// 应答（携带当前 IPCStatus：新连接总是干净状态 disabled，旧会话的虚拟网卡/规则/转发已被清理）。
// 首帧不是 HELLO、版本不符、超时或 JSON 非法 → 关闭该管道连接。握手完成后：
//   - 客户端 → helper：IPCFrameRequest（JSON IPCRequest，id 非零）与 IPCFrameData（完整 IPv4 包）；
//   - helper → 客户端：IPCFrameResponse（JSON IPCResponse，回显 id）与 IPCFrameData，以及可选 IPCFrameEvent（JSON IPCEvent）。
//
// 重连/休眠恢复：管道断开（含桌面崩溃、helper 重启）时 helper 必须立即停用转发、清除适配器 IPv4 配置/路由/防火墙规则，
// 状态回到 disabled，等待下一次连接重新 HELLO + enable；桌面重连重发 enable（幂等全量配置）。系统休眠/唤醒后
// helper 自行恢复适配器/规则并以 EVENT(kind=state) 上报状态；桌面核心重新协商租约后以 update_lease 或 enable 下发最新租约。
//
// 数据帧（IPCFrameData）载荷 = 一个完整 IPv4 包（20..MaxVLANIPv4PacketSize=1500，经 ParseIPv4Packet 校验），
// 不含 IPC 头以外的任何字段、不含 VLAN 数据报头/分片（分片/重组在客户端核心 ↔ 服务端之间完成）：
//   - helper → 桌面（从 Wintun 读出）：源 IP 必须等于当前租约 IP，否则丢弃；非 IPv4/超限包丢弃。
//   - 桌面 → helper（写入 Wintun）：目标必须是当前租约 IP（单播）、房间子网广播、255.255.255.255 或 224.0.0.0/4 组播，
//     源 IP 必须位于房间子网且不等于本机租约 IP；否则丢弃。helper 仅把通过校验的包写入 Wintun，绝不配置默认网关/出口。
//   - 未启用（未 enable/已 disable/握手未完成）时收到的数据帧一律静默丢弃（不计为协议错误；不关闭连接）。
//   - 数据面不可靠：队列满或有界缓冲溢出时丢弃，不阻塞控制消息。

const (
	// VLANIPCPipeName 是 helper 服务监听的命名管道全名（本地机器）。
	VLANIPCPipeName = `\\.\pipe\GameLinkVlanHelper`
	// VLANServiceName 是 Windows 服务名（安装/卸载由 helper 的 install/uninstall 子命令管理）。
	VLANServiceName = "GameLinkVlanHelper"
	// VLANAdapterName 是虚拟适配器显示名（Wintun 适配器别名；helper 固定使用）。
	VLANAdapterName = "GameLink VLAN"
	// VLANHelperExecutable 是扩展包内 helper/服务可执行文件名。
	VLANHelperExecutable = "gamelink-vlan-helper.exe"

	// VLANIPCVersion 是 IPC 握手与帧头版本（当前仅 1）。
	VLANIPCVersion = 1
	// VLANIPCHeaderSize 是 IPC 帧头长度。
	VLANIPCHeaderSize = 8
	// VLANIPCMaxControlPayload 是控制/事件 JSON 帧载荷上限（64 KiB）。
	VLANIPCMaxControlPayload = 64 << 10
	// VLANIPCMaxDataPayload 是数据帧载荷上限（单个 IPv4 包 ≤1500 字节）。
	VLANIPCMaxDataPayload = MaxVLANIPv4PacketSize
	// VLANIPCHandshakeTimeout 是连接后完成 HELLO/HELLO_ACK 的时限。
	VLANIPCHandshakeTimeout = 5 * time.Second
	// VLANIPCMaxLogMessageBytes 是 EVENT 日志/错误 message 的最大字节数。
	VLANIPCMaxLogMessageBytes = 4096
)

// IPCFrameType 是 IPC 帧头第 1 字节的帧类型。
type IPCFrameType uint8

const (
	IPCFrameHello    IPCFrameType = 0x01 // C→S 握手请求（JSON IPCHello）
	IPCFrameHelloAck IPCFrameType = 0x02 // S→C 握手应答（JSON IPCHelloAck）
	IPCFrameRequest  IPCFrameType = 0x10 // C→S 控制请求（JSON IPCRequest）
	IPCFrameResponse IPCFrameType = 0x11 // S→C 控制响应（JSON IPCResponse；data 为 IPCStatus）
	IPCFrameEvent    IPCFrameType = 0x20 // S→C 异步事件（JSON IPCEvent：state / log / error）
	IPCFrameData     IPCFrameType = 0x30 // 双向：完整 IPv4 包（原始字节）
)

// String 返回帧类型的可读名称（未知类型输出十六进制）。
func (t IPCFrameType) String() string {
	switch t {
	case IPCFrameHello:
		return "IPC_HELLO"
	case IPCFrameHelloAck:
		return "IPC_HELLO_ACK"
	case IPCFrameRequest:
		return "IPC_REQUEST"
	case IPCFrameResponse:
		return "IPC_RESPONSE"
	case IPCFrameEvent:
		return "IPC_EVENT"
	case IPCFrameData:
		return "IPC_DATA"
	default:
		return fmt.Sprintf("IPC_FRAME_0x%02X", uint8(t))
	}
}

func validIPCFrameType(t IPCFrameType) bool {
	switch t {
	case IPCFrameHello, IPCFrameHelloAck, IPCFrameRequest, IPCFrameResponse, IPCFrameEvent, IPCFrameData:
		return true
	}
	return false
}

// IPC 控制操作（IPCRequest.Op）。
const (
	IPCOpEnable      = "enable"       // 启用/全量配置（config 必填，options 可选；幂等；已启用时等价于重新配置）
	IPCOpDisable     = "disable"      // 停用：停转发、清除虚拟网卡 IPv4 配置/路由/防火墙规则，保留服务（幂等）
	IPCOpUpdateLease = "update_lease" // 已启用时更新租约/配置（config 必填；未启用 → NOT_ENABLED）
	IPCOpConfigure   = "configure"    // 已启用时更新运行选项（options 必填；未启用 → NOT_ENABLED）
	IPCOpStatus      = "status"       // 查询状态（任意时刻可用）
	IPCOpPing        = "ping"         // 保活/探活（任意时刻可用；成功 data 仍为 IPCStatus）
)

// IPC 状态值（IPCStatus.State）。
const (
	IPCStateDisabled = "disabled" // 未启用（含连接前/停用后/管道断开自动清理后）
	IPCStateEnabled  = "enabled"  // 已启用：适配器 IPv4 配置与规则生效、数据帧转发中
	IPCStateError    = "error"    // 最近一次启用/更新失败且已回滚为不转发；LastError 说明原因；可重新 enable
)

// IPC 事件种类（IPCEvent.Kind）。
const (
	IPCEventKindState = "state" // 状态变化（如休眠恢复、适配器异常）；Status 必填
	IPCEventKindLog   = "log"   // 日志（level/code/message；不含载荷/密钥等敏感数据）
	IPCEventKindError = "error" // 错误通知（code/message；同时通常伴随 state 事件）
)

// IPC 日志级别（IPCEvent.Level，kind=log 时）。
const (
	IPCLogLevelDebug = "debug"
	IPCLogLevelInfo  = "info"
	IPCLogLevelWarn  = "warn"
	IPCLogLevelError = "error"
)

// IPC 错误码（IPCError.Code 与 IPCEvent.Code）。
const (
	IPCCodeBadRequest    = "BAD_REQUEST"    // IPC 消息/字段校验失败
	IPCCodeUnsupportedOp = "UNSUPPORTED_OP" // 未知 op（ValidIPCOp 为 false）
	IPCCodeNotEnabled    = "NOT_ENABLED"    // update_lease/configure 在未启用时调用
	IPCCodeInvalidConfig = "INVALID_CONFIG" // 租约配置非法（ID/IP/子网/MTU 不一致）
	IPCCodeAdapterError  = "ADAPTER_ERROR"  // Wintun 适配器创建/打开/配置失败
	IPCCodeFirewallError = "FIREWALL_ERROR" // 防火墙规则/网络位置应用失败
	IPCCodeInternal      = "INTERNAL"       // 其他内部错误
)

// Err* 是 IPC 编解码/校验错误哨兵（可用 errors.Is 判定）。
var (
	ErrInvalidIPCFrame   = errors.New("protocol: invalid VLAN IPC frame")
	ErrInvalidIPCRequest = errors.New("protocol: invalid VLAN IPC request")
	ErrInvalidIPCConfig  = errors.New("protocol: invalid VLAN IPC lease config")
	ErrInvalidIPCMessage = errors.New("protocol: invalid VLAN IPC message")
)

// IPCFrame 是一帧 IPC 的解析结果。
type IPCFrame struct {
	Type    IPCFrameType
	Payload []byte
}

// IPC 错误/状态/事件/握手/控制消息的 JSON 结构。

// IPCError 是 IPC 响应与错误事件中的结构化错误。
type IPCError struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

// Error 实现 error 接口。
func (e *IPCError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

// IPCHello 是连接后的首帧（客户端 → helper）。ClientVersion 为桌面应用版本（如 "0.2.5"）。
type IPCHello struct {
	Version       int    `json:"version"` // 必须为 VLANIPCVersion(1)
	ClientVersion string `json:"client_version"`
	ClientPID     uint32 `json:"client_pid,omitempty"`
}

// Validate 校验 IPCHello。
func (h IPCHello) Validate() error {
	if h.Version != VLANIPCVersion {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalidIPCMessage, h.Version)
	}
	if !validShortVersionText(h.ClientVersion) {
		return fmt.Errorf("%w: invalid client_version", ErrInvalidIPCMessage)
	}
	return nil
}

// IPCHelloAck 是 helper 的握手应答（服务端 → 客户端）。
type IPCHelloAck struct {
	Version       int       `json:"version"`        // 必须为 1
	HelperVersion string    `json:"helper_version"` // 扩展版本（如 "1.0.0"）
	ServiceName   string    `json:"service_name"`   // "GameLinkVlanHelper"
	Status        IPCStatus `json:"status"`         // 新连接总是 disabled 干净状态
}

// Validate 校验 IPCHelloAck。
func (a IPCHelloAck) Validate() error {
	if a.Version != VLANIPCVersion {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalidIPCMessage, a.Version)
	}
	if !validShortVersionText(a.HelperVersion) {
		return fmt.Errorf("%w: invalid helper_version", ErrInvalidIPCMessage)
	}
	if a.ServiceName != VLANServiceName {
		return fmt.Errorf("%w: unexpected service_name %q", ErrInvalidIPCMessage, a.ServiceName)
	}
	if err := a.Status.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidIPCMessage, err)
	}
	return nil
}

// IPCLeaseConfig 是 enable/update_lease 的租约与适配器配置（全部来自服务端权威 VLANState 的当前房间与自身租约）。
type IPCLeaseConfig struct {
	NetworkID NetworkID  `json:"network_id"` // 房间所属 network_id
	RoomID    VLANRoomID `json:"room_id"`    // 房间
	IP        string     `json:"ip"`         // 本机租约 IPv4（规范点分十进制）
	PrefixLen int        `json:"prefix_len"` // 子网前缀长度（16..29）
	Subnet    string     `json:"subnet"`     // 规范 IPv4 CIDR（如 "10.42.0.0/24"）
	MTU       int        `json:"mtu"`        // 虚拟适配器 MTU（576..1400；通常取 VLANCapability.MTU）
}

// Validate 严格校验租约配置：
// network_id/room_id 非零；subnet 为规范 IPv4 CIDR 且前缀长度 /16../29、位于 RFC1918 私网；prefix_len 与之一致；
// ip 为规范 IPv4，位于子网内且不是网络地址/广播地址；mtu 在 576..1400。
func (c IPCLeaseConfig) Validate() error {
	if c.NetworkID.IsZero() {
		return fmt.Errorf("%w: network_id is zero", ErrInvalidIPCConfig)
	}
	if c.RoomID.IsZero() {
		return fmt.Errorf("%w: room_id is zero", ErrInvalidIPCConfig)
	}
	if c.MTU < VLANMinMTU || c.MTU > VLANMaxMTU {
		return fmt.Errorf("%w: mtu %d out of range [%d, %d]", ErrInvalidIPCConfig, c.MTU, VLANMinMTU, VLANMaxMTU)
	}
	if c.PrefixLen < VLANMinPrefixLen || c.PrefixLen > VLANMaxPrefixLen {
		return fmt.Errorf("%w: prefix_len %d out of range [%d, %d]", ErrInvalidIPCConfig, c.PrefixLen, VLANMinPrefixLen, VLANMaxPrefixLen)
	}
	newPrefix, err := netip.ParsePrefix(c.Subnet)
	if err != nil || !newPrefix.Addr().Is4() || newPrefix.Bits() != c.PrefixLen || newPrefix.Masked() != newPrefix || newPrefix.String() != c.Subnet {
		return fmt.Errorf("%w: subnet must be a canonical IPv4 CIDR matching prefix_len", ErrInvalidIPCConfig)
	}
	networkAddr, broadcastAddr := ipv4PrefixBounds(newPrefix)
	if !isVLANPrivateIPv4(networkAddr) || !isVLANPrivateIPv4(broadcastAddr) {
		return fmt.Errorf("%w: subnet must be inside RFC1918 private ranges", ErrInvalidIPCConfig)
	}
	ip, ok := parseCanonicalVLANIPv4(c.IP)
	if !ok {
		return fmt.Errorf("%w: ip must be a canonical IPv4 address", ErrInvalidIPCConfig)
	}
	if !newPrefix.Contains(ip) || ip == networkAddr || ip == broadcastAddr {
		return fmt.Errorf("%w: ip must be a usable host address inside subnet", ErrInvalidIPCConfig)
	}
	return nil
}

// IPCOptions 是运行期可选配置；当前仅 discovery_firewall（是否添加仅作用于本房间子网/适配器的
// 局域网发现入站规则，默认 true）。nil 指针字段表示保持当前值。
type IPCOptions struct {
	DiscoveryFirewall *bool `json:"discovery_firewall,omitempty"`
}

// IPCRequest 是客户端 → helper 的控制请求（IPCFrameRequest 的 JSON 载荷）。
//   - enable：Config 必填，Options 可选；未启用时创建/打开适配器、配置 IP/掩码/MTU、设置网络位置与防火墙规则并开始转发；
//     已启用时以新配置重新应用（租约/房间变化）；成功返回最终 IPCStatus。
//   - disable：不得携带 Config/Options；幂等停用；成功返回 IPCStatus(disabled)。
//   - update_lease：已启用时原子更新 Config（Options 可选）；未启用 → NOT_ENABLED；成功返回 IPCStatus。
//   - configure：仅更新 Options（不得携带 Config）；未启用 → NOT_ENABLED；成功返回 IPCStatus。
//   - status / ping：不得携带 Config/Options；任意时刻成功返回 IPCStatus。
//   - 未知 Op：helper 应返回 UNSUPPORTED_OP（ValidIPCOp(op) 为 false）。
//
// ID 非零；helper 按到达顺序处理控制请求并回显同一 ID。enable/update_lease/configure 失败时必须回滚到
// 不转发状态（State=error 或 disabled，LastError 说明），不得留下半配置的适配器/规则。
type IPCRequest struct {
	ID      uint64          `json:"id"`
	Op      string          `json:"op"`
	Config  *IPCLeaseConfig `json:"config,omitempty"`
	Options *IPCOptions     `json:"options,omitempty"`
}

// ValidIPCOp 报告 op 是否为已定义控制操作。
func ValidIPCOp(op string) bool {
	switch op {
	case IPCOpEnable, IPCOpDisable, IPCOpUpdateLease, IPCOpConfigure, IPCOpStatus, IPCOpPing:
		return true
	}
	return false
}

// Validate 校验控制请求的结构与字段组合（未知 op 包装 ErrInvalidIPCRequest；helper 应先以 ValidIPCOp 判断
// 未知 op 并返回 UNSUPPORTED_OP）。
func (r IPCRequest) Validate() error {
	if r.ID == 0 {
		return fmt.Errorf("%w: id must be non-zero", ErrInvalidIPCRequest)
	}
	if !ValidIPCOp(r.Op) {
		return fmt.Errorf("%w: unsupported op %q", ErrInvalidIPCRequest, r.Op)
	}
	switch r.Op {
	case IPCOpEnable, IPCOpUpdateLease:
		if r.Config == nil {
			return fmt.Errorf("%w: op %q requires config", ErrInvalidIPCRequest, r.Op)
		}
		if err := r.Config.Validate(); err != nil {
			return err
		}
	case IPCOpConfigure:
		if r.Options == nil {
			return fmt.Errorf("%w: op %q requires options", ErrInvalidIPCRequest, r.Op)
		}
		if r.Config != nil {
			return fmt.Errorf("%w: op %q must not carry config", ErrInvalidIPCRequest, r.Op)
		}
	case IPCOpDisable, IPCOpStatus, IPCOpPing:
		if r.Config != nil || r.Options != nil {
			return fmt.Errorf("%w: op %q must not carry config/options", ErrInvalidIPCRequest, r.Op)
		}
	}
	return nil
}

// IPCResponse 是 helper → 客户端的控制响应（IPCFrameResponse 的 JSON 载荷）。
// 成功时 Data 为 IPCStatus（status/ping/enable/disable/update_lease/configure 全部如此）；失败时 Error 非 nil。
type IPCResponse struct {
	ID    uint64          `json:"id"`
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data,omitempty"`
	Error *IPCError       `json:"error,omitempty"`
}

// DecodeStatus 在成功响应时把 data 解码为 IPCStatus；失败响应返回 *IPCError（可 errors.As 取出）。
func (r *IPCResponse) DecodeStatus() (IPCStatus, error) {
	var st IPCStatus
	if r == nil {
		return st, fmt.Errorf("%w: nil response", ErrInvalidIPCMessage)
	}
	if !r.OK {
		if r.Error != nil {
			return st, r.Error
		}
		return st, &IPCError{Code: IPCCodeInternal, Message: "error response without details"}
	}
	if len(r.Data) == 0 || string(r.Data) == "null" {
		return st, fmt.Errorf("%w: successful response missing data", ErrInvalidIPCMessage)
	}
	if err := json.Unmarshal(r.Data, &st); err != nil {
		return st, fmt.Errorf("%w: response data: %v", ErrInvalidIPCMessage, err)
	}
	if err := st.Validate(); err != nil {
		return st, fmt.Errorf("%w: %v", ErrInvalidIPCMessage, err)
	}
	return st, nil
}

// IPCPacketStats 是 helper 自进程启动/会话内的累计包计数（用于 UI 诊断；不回传载荷）。
type IPCPacketStats struct {
	FromTunPackets uint64 `json:"from_tun_packets"` // Wintun → IPC 的 IPv4 包（已通过源校验）
	FromTunBytes   uint64 `json:"from_tun_bytes"`
	ToTunPackets   uint64 `json:"to_tun_packets"` // IPC → Wintun 的 IPv4 包（已通过目的校验）
	ToTunBytes     uint64 `json:"to_tun_bytes"`
	DroppedPackets uint64 `json:"dropped_packets"` // 校验失败/未启用/队列满丢弃
}

// IPCStatus 是控制响应 data 与状态事件携带的 helper 状态快照。
type IPCStatus struct {
	State             string         `json:"state"` // "disabled" | "enabled" | "error"
	Enabled           bool           `json:"enabled"`
	AdapterName       string         `json:"adapter_name,omitempty"`
	NetworkID         string         `json:"network_id,omitempty"`
	RoomID            string         `json:"room_id,omitempty"`
	IP                string         `json:"ip,omitempty"`
	PrefixLen         int            `json:"prefix_len,omitempty"`
	Subnet            string         `json:"subnet,omitempty"`
	MTU               int            `json:"mtu,omitempty"`
	DiscoveryFirewall bool           `json:"discovery_firewall"`
	FirewallRules     int            `json:"firewall_rules"`
	PacketStats       IPCPacketStats `json:"packet_stats"`
	LastError         *IPCError      `json:"last_error,omitempty"`
	UpdatedAt         int64          `json:"updated_at,omitempty"` // Unix 秒（服务端/helper 时钟）
}

// Validate 校验状态快照的自洽性（state 合法、enabled 与 state 一致、启用时租约配置合法）。
func (s IPCStatus) Validate() error {
	switch s.State {
	case IPCStateDisabled, IPCStateEnabled, IPCStateError:
	default:
		return fmt.Errorf("%w: invalid state %q", ErrInvalidIPCMessage, s.State)
	}
	if s.Enabled != (s.State == IPCStateEnabled) {
		return fmt.Errorf("%w: enabled=%v inconsistent with state %q", ErrInvalidIPCMessage, s.Enabled, s.State)
	}
	if s.FirewallRules < 0 {
		return fmt.Errorf("%w: negative firewall_rules", ErrInvalidIPCMessage)
	}
	if s.LastError != nil && s.LastError.Code == "" {
		return fmt.Errorf("%w: last_error missing code", ErrInvalidIPCMessage)
	}
	if s.State == IPCStateError && s.LastError == nil {
		return fmt.Errorf("%w: error state requires last_error", ErrInvalidIPCMessage)
	}
	if s.State == IPCStateEnabled {
		netID, err1 := ParseNetworkID(s.NetworkID)
		roomID, err2 := ParseVLANRoomID(s.RoomID)
		cfg := IPCLeaseConfig{NetworkID: netID, RoomID: roomID, IP: s.IP, PrefixLen: s.PrefixLen, Subnet: s.Subnet, MTU: s.MTU}
		if err1 != nil || err2 != nil || cfg.Validate() != nil {
			return fmt.Errorf("%w: enabled status has invalid lease config", ErrInvalidIPCMessage)
		}
	}
	return nil
}

// IPCEvent 是 helper → 客户端的异步事件（IPCFrameEvent 的 JSON 载荷）。
//   - kind="state"：Status 必填；状态迁移（含休眠恢复、适配器丢失等）。
//   - kind="log"：Level ∈ debug/info/warn/error；Code 可选短码；Message 为日志文本（≤4096 字节；不得含密钥/凭据/IPv4 载荷）。
//   - kind="error"：Code 为错误码（通常为 IPCCode*）；Message 说明（≤4096 字节）。
type IPCEvent struct {
	Kind    string     `json:"kind"`
	Status  *IPCStatus `json:"status,omitempty"`
	Level   string     `json:"level,omitempty"`
	Code    string     `json:"code,omitempty"`
	Message string     `json:"message,omitempty"`
}

// Validate 校验事件字段组合。
func (e IPCEvent) Validate() error {
	if len(e.Message) > VLANIPCMaxLogMessageBytes || len(e.Code) > 64 {
		return fmt.Errorf("%w: event message/code too long", ErrInvalidIPCMessage)
	}
	switch e.Kind {
	case IPCEventKindState:
		if e.Status == nil {
			return fmt.Errorf("%w: state event requires status", ErrInvalidIPCMessage)
		}
		if err := e.Status.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidIPCMessage, err)
		}
	case IPCEventKindLog:
		if e.Status != nil {
			return fmt.Errorf("%w: log event must not carry status", ErrInvalidIPCMessage)
		}
		switch e.Level {
		case IPCLogLevelDebug, IPCLogLevelInfo, IPCLogLevelWarn, IPCLogLevelError:
		default:
			return fmt.Errorf("%w: invalid log level %q", ErrInvalidIPCMessage, e.Level)
		}
	case IPCEventKindError:
		if e.Status != nil {
			return fmt.Errorf("%w: error event must not carry status", ErrInvalidIPCMessage)
		}
		if e.Code == "" || len(e.Code) > 64 {
			return fmt.Errorf("%w: error event requires code", ErrInvalidIPCMessage)
		}
	default:
		return fmt.Errorf("%w: invalid event kind %q", ErrInvalidIPCMessage, e.Kind)
	}
	return nil
}

func validShortVersionText(s string) bool {
	if len(s) == 0 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '.' || c == '-' || c == '+' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func validateIPCPayload(t IPCFrameType, payload []byte) error {
	if !validIPCFrameType(t) {
		return fmt.Errorf("%w: unknown frame type 0x%02X", ErrInvalidIPCFrame, uint8(t))
	}
	if t == IPCFrameData {
		if len(payload) > VLANIPCMaxDataPayload {
			return fmt.Errorf("%w: data frame %d exceeds %d", ErrInvalidIPCFrame, len(payload), VLANIPCMaxDataPayload)
		}
		if _, err := ParseIPv4Packet(payload); err != nil {
			return fmt.Errorf("%w: data frame is not a valid IPv4 packet: %v", ErrInvalidIPCFrame, err)
		}
		return nil
	}
	if len(payload) == 0 || len(payload) > VLANIPCMaxControlPayload {
		return fmt.Errorf("%w: control frame payload %d out of range [1, %d]", ErrInvalidIPCFrame, len(payload), VLANIPCMaxControlPayload)
	}
	if !json.Valid(payload) {
		return fmt.Errorf("%w: control frame payload is not valid JSON", ErrInvalidIPCFrame)
	}
	return nil
}

// EncodeIPCFrame 编码一个完整 IPC 帧（8 字节头 + 载荷），并校验类型与载荷边界。
func EncodeIPCFrame(t IPCFrameType, payload []byte) ([]byte, error) {
	if err := validateIPCPayload(t, payload); err != nil {
		return nil, err
	}
	out := make([]byte, VLANIPCHeaderSize+len(payload))
	out[0] = VLANIPCVersion
	out[1] = byte(t)
	out[2], out[3] = 0, 0
	binary.BigEndian.PutUint32(out[4:8], uint32(len(payload)))
	copy(out[VLANIPCHeaderSize:], payload)
	return out, nil
}

// DecodeIPCFrame 解析并校验一个完整 IPC 帧（长度必须恰好等于 8 + length，不允许多余或缺失字节）。
func DecodeIPCFrame(pkt []byte) (IPCFrame, error) {
	var f IPCFrame
	if len(pkt) < VLANIPCHeaderSize {
		return f, fmt.Errorf("%w: frame %d bytes shorter than header", ErrInvalidIPCFrame, len(pkt))
	}
	if pkt[0] != VLANIPCVersion {
		return f, fmt.Errorf("%w: unsupported version %d", ErrInvalidIPCFrame, pkt[0])
	}
	if pkt[2] != 0 || pkt[3] != 0 {
		return f, fmt.Errorf("%w: reserved bytes must be zero", ErrInvalidIPCFrame)
	}
	t := IPCFrameType(pkt[1])
	length := binary.BigEndian.Uint32(pkt[4:8])
	if uint64(length) != uint64(len(pkt)-VLANIPCHeaderSize) {
		return f, fmt.Errorf("%w: length field %d does not match payload %d", ErrInvalidIPCFrame, length, len(pkt)-VLANIPCHeaderSize)
	}
	payload := pkt[VLANIPCHeaderSize:]
	if err := validateIPCPayload(t, payload); err != nil {
		return IPCFrame{}, err
	}
	return IPCFrame{Type: t, Payload: payload}, nil
}

// ReadIPCFrame 从字节流（命名管道）读取一帧。超限长度在分配内存前即拒绝。
// 流干净结束返回 io.EOF；帧中途截断返回 io.ErrUnexpectedEOF。
func ReadIPCFrame(r io.Reader) (IPCFrame, error) {
	var hdr [VLANIPCHeaderSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return IPCFrame{}, err
	}
	if hdr[0] != VLANIPCVersion {
		return IPCFrame{}, fmt.Errorf("%w: unsupported version %d", ErrInvalidIPCFrame, hdr[0])
	}
	if hdr[2] != 0 || hdr[3] != 0 {
		return IPCFrame{}, fmt.Errorf("%w: reserved bytes must be zero", ErrInvalidIPCFrame)
	}
	t := IPCFrameType(hdr[1])
	if !validIPCFrameType(t) {
		return IPCFrame{}, fmt.Errorf("%w: unknown frame type 0x%02X", ErrInvalidIPCFrame, hdr[1])
	}
	length := binary.BigEndian.Uint32(hdr[4:8])
	maxLen := uint32(VLANIPCMaxControlPayload)
	if t == IPCFrameData {
		maxLen = VLANIPCMaxDataPayload
	}
	if length == 0 || length > maxLen {
		return IPCFrame{}, fmt.Errorf("%w: payload length %d out of range [1, %d]", ErrInvalidIPCFrame, length, maxLen)
	}
	payload := make([]byte, int(length))
	if _, err := io.ReadFull(r, payload); err != nil {
		if errors.Is(err, io.EOF) {
			return IPCFrame{}, io.ErrUnexpectedEOF
		}
		return IPCFrame{}, err
	}
	if err := validateIPCPayload(t, payload); err != nil {
		return IPCFrame{}, err
	}
	return IPCFrame{Type: t, Payload: payload}, nil
}

// WriteIPCFrame 将一帧完整写入 w（处理短写）。并发写同一管道时必须由调用方串行化。
func WriteIPCFrame(w io.Writer, t IPCFrameType, payload []byte) error {
	b, err := EncodeIPCFrame(t, payload)
	if err != nil {
		return err
	}
	for len(b) > 0 {
		n, err := w.Write(b)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

// ParseIPCHello 解析 IPCFrameHello 的 JSON 载荷并校验。
func ParseIPCHello(payload []byte) (*IPCHello, error) {
	var h IPCHello
	if err := json.Unmarshal(payload, &h); err != nil {
		return nil, fmt.Errorf("%w: hello JSON: %v", ErrInvalidIPCMessage, err)
	}
	if err := h.Validate(); err != nil {
		return nil, err
	}
	return &h, nil
}

// ParseIPCHelloAck 解析 IPCFrameHelloAck 的 JSON 载荷并校验。
func ParseIPCHelloAck(payload []byte) (*IPCHelloAck, error) {
	var a IPCHelloAck
	if err := json.Unmarshal(payload, &a); err != nil {
		return nil, fmt.Errorf("%w: hello ack JSON: %v", ErrInvalidIPCMessage, err)
	}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	return &a, nil
}

// ParseIPCRequest 解析 IPCFrameRequest 的 JSON 载荷并校验（不检查 op 是否受支持，见 ValidIPCOp）。
func ParseIPCRequest(payload []byte) (*IPCRequest, error) {
	var r IPCRequest
	if err := json.Unmarshal(payload, &r); err != nil {
		return nil, fmt.Errorf("%w: request JSON: %v", ErrInvalidIPCMessage, err)
	}
	return &r, nil
}

// ParseIPCResponse 解析 IPCFrameResponse 的 JSON 载荷并校验信封（!ok 时必须有 error）。
func ParseIPCResponse(payload []byte) (*IPCResponse, error) {
	var r IPCResponse
	if err := json.Unmarshal(payload, &r); err != nil {
		return nil, fmt.Errorf("%w: response JSON: %v", ErrInvalidIPCMessage, err)
	}
	if !r.OK && r.Error == nil {
		return nil, fmt.Errorf("%w: error response missing error object", ErrInvalidIPCMessage)
	}
	if r.OK && len(r.Data) == 0 {
		return nil, fmt.Errorf("%w: ok response missing data", ErrInvalidIPCMessage)
	}
	return &r, nil
}

// ParseIPCEvent 解析 IPCFrameEvent 的 JSON 载荷并校验。
func ParseIPCEvent(payload []byte) (*IPCEvent, error) {
	var e IPCEvent
	if err := json.Unmarshal(payload, &e); err != nil {
		return nil, fmt.Errorf("%w: event JSON: %v", ErrInvalidIPCMessage, err)
	}
	if err := e.Validate(); err != nil {
		return nil, err
	}
	return &e, nil
}

// IPCMarshal 是构造控制 JSON 载荷的便捷封装（json.Marshal；不添加换行）。
func IPCMarshal(v any) ([]byte, error) { return json.Marshal(v) }

// IPCDecodeJSON 把控制 JSON 载荷解析到 dst（用于 IPCHelloAck/IPCStatus 等简单结构）。
func IPCDecodeJSON(payload []byte, dst any) error {
	if err := json.Unmarshal(payload, dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidIPCMessage, err)
	}
	return nil
}
