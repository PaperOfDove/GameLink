package client

import (
	"context"
	"errors"

	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是客户端核心面向桌面后端/CLI 的 VLAN（虚拟局域网）扩展稳定 API（v0.2.5）：
//   - 能力查询（QueryCapabilities：CAPABILITY_QUERY，旧服务端回退 HELLO 并明确返回 VLANSupported=false）；
//   - 房间列表/详情（VLANStatus / VLANRoomDetail / RefreshVLAN）、创建/更新/删除（房主/管理员）；
//   - 加入/离开房间、自动/静态租约与变更（房主/管理员/玩家；访客拒绝；全局单房间由服务端强制）；
//   - 状态事件：EventVLAN（Event.VLAN / NetworkStatus.VLAN 为最新 VLANStatus 全量快照）。
//
// 所有业务方法返回 *Error（可用 ErrorCode(err) 取稳定错误码）；服务端 API 错误码原样保留（如 FORBIDDEN、
// VLAN_ROOM_NOT_FOUND、VLAN_ALREADY_JOINED、VLAN_POOL_EXHAUSTED、VLAN_IP_CONFLICT、VLAN_IP_NOT_ALLOWED 等），
// 旧服务端 / 未启用 VLAN 统一映射为 VLAN_UNSUPPORTED（非致命、可识别）；ctx 取消/超时映射为 CANCELED/TIMEOUT。

// VLANStatus 是单个网络上的 VLAN/扩展完整状态快照（由 Manager 运行态派生；只读）。
// Rooms/Leases/Capabilities 始终为非 nil 切片；快照无 revision，整体替换（以最后到达者为准）。
type VLANStatus struct {
	NetworkID string `json:"network_id"`
	// Connected：当前连接已认证且该网络已绑定（VLAN 操作/数据面的前提）。
	Connected bool `json:"connected"`
	// CapabilityKnown：已从 SERVER_HELLO 或 CAPABILITY_QUERY 获知服务端能力。
	CapabilityKnown bool `json:"capability_known"`
	// Supported：服务端通告并支持 VLAN（能力列表含 "vlan" 且 VLANCapability 有效）；旧服务端为 false。
	Supported bool `json:"supported"`
	// Capabilities：服务端通告的可选能力列表（旧服务端为空数组）。
	Capabilities []string `json:"capabilities"`
	// Capability：支持时非 nil，服务端通告的实际 VLAN 限额/MTU/分片大小。
	Capability *protocol.VLANCapability `json:"capability,omitempty"`
	// UnsupportedReason：CapabilityKnown 且 !Supported 时的可展示原因（需升级服务端等）。
	UnsupportedReason string `json:"unsupported_reason,omitempty"`
	// Synced：当前连接已完成 VLAN 全量快照同步（VLAN_ROOM_LIST 响应或有效 EVENT_VLAN_STATE 已应用）。
	Synced bool `json:"synced"`
	// StateKnown：已获得至少一份 VLAN 房间/租约快照（离线期间保留最近已知值展示）。
	StateKnown bool `json:"state_known"`
	// Active：数据面当前可收发（Connected && Supported && Synced && 持有有效租约 && 角色允许非访客）。
	// 断线/重连/租约消失/降为访客时为 false；桌面应据此停用 helper 或等待重同步。
	Active bool `json:"active"`
	// Rooms/Leases：该网络当前全量 VLAN 房间/租约（含离线保留租约；空为 []）。
	Rooms  []protocol.VLANRoom  `json:"rooms"`
	Leases []protocol.VLANLease `json:"leases"`
	// MyLease/MyRoom：当前参与者（房主 host/零；成员 member/自己 member_id）的租约与所属房间（无则 nil）。
	// 离线期间保留最近已知租约用于展示与重连对账；此时 Active=false，不得发送/接收。
	MyLease *protocol.VLANLease `json:"my_lease,omitempty"`
	MyRoom  *protocol.VLANRoom  `json:"my_room,omitempty"`
	// CanManageRooms：当前角色 + 已连接 + 服务端支持 VLAN 时可创建/更新/删除房间（房主/管理员）。
	CanManageRooms bool `json:"can_manage_rooms"`
	// CanJoin：当前角色 + 已连接 + 服务端支持 VLAN 时可加入房间/变更租约（房主/管理员/玩家；访客 false）。
	CanJoin bool `json:"can_join"`
	// UpdatedAt：最近一次 VLAN 状态变化时间（Unix 秒）。
	UpdatedAt int64 `json:"updated_at,omitempty"`
}

// FindRoom 在快照中按 room_id（接受大小写十六进制，规范化为小写）查找房间。
func (s VLANStatus) FindRoom(roomID string) (protocol.VLANRoom, bool) {
	id, err := protocol.ParseVLANRoomID(roomID)
	if err != nil || id.IsZero() {
		return protocol.VLANRoom{}, false
	}
	for _, r := range s.Rooms {
		if r.RoomID == id {
			return r, true
		}
	}
	return protocol.VLANRoom{}, false
}

// RoomLeases 返回属于 roomID 的全部租约（保持快照中的顺序；无则返回空切片）。
func (s VLANStatus) RoomLeases(roomID string) []protocol.VLANLease {
	id, err := protocol.ParseVLANRoomID(roomID)
	if err != nil || id.IsZero() {
		return []protocol.VLANLease{}
	}
	out := make([]protocol.VLANLease, 0)
	for _, l := range s.Leases {
		if l.RoomID == id {
			out = append(out, l)
		}
	}
	return out
}

// LeaseByIP 返回本网络快照中指定规范 IPv4 的租约（跨房间按 IP 查找；用于展示目的地址归属）。
func (s VLANStatus) LeaseByIP(ip string) (protocol.VLANLease, bool) {
	addr, ok := protocol.ParseVLANIPv4(ip)
	if !ok {
		return protocol.VLANLease{}, false
	}
	canon := addr.String()
	for _, l := range s.Leases {
		if l.IP == canon {
			return l, true
		}
	}
	return protocol.VLANLease{}, false
}

// ServerCapabilities 是 QueryCapabilities 的结果：服务端可选能力与 VLAN 限额。
type ServerCapabilities struct {
	Capabilities  []string                 `json:"capabilities"`   // 非 nil；服务端通告的能力列表
	VLANSupported bool                     `json:"vlan_supported"` // 是否支持 VLAN（能力列表含 "vlan" 且能力结构有效）
	VLAN          *protocol.VLANCapability `json:"vlan,omitempty"`
	// Source："query"（CAPABILITY_QUERY 成功）或 "hello"（旧服务端拒绝 CAPABILITY_QUERY 时回退 HELLO 通告结果）。
	Source string `json:"source"`
	// UnsupportedReason：!VLANSupported 时的可展示原因。
	UnsupportedReason string `json:"unsupported_reason,omitempty"`
}

// isVLANUnsupportedAPIError 报告错误是否表示“服务端不支持 VLAN/未知请求”（旧服务端或未启用 VLAN）。
func isVLANUnsupportedAPIError(err error) bool {
	var apiErr *protocol.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == protocol.CodeUnsupportedMessage || apiErr.Code == protocol.CodeVLANUnsupported
	}
	var ce *Error
	if errors.As(err, &ce) {
		return ce.Code == protocol.CodeUnsupportedMessage || ce.Code == protocol.CodeVLANUnsupported || ce.Code == ErrCodeVLANUnsupported
	}
	return false
}

// QueryCapabilities 查询指定网络所属服务端的扩展能力（已认证会话发送 CAPABILITY_QUERY，0x20）。
//   - 新服务端：返回 CapabilityData{capabilities, vlan}，并更新该网络的 VLAN 状态（变化则广播 EventVLAN）；
//   - 旧服务端（返回 UNSUPPORTED_MESSAGE）或 VLAN_UNSUPPORTED：**不是错误**，回退到 HELLO 通告结果并返回
//     VLANSupported=false、Source="hello"、UnsupportedReason 非空（连接保持、不崩溃）；
//   - 网络不存在/未连接/CLOSED、ctx 取消或超时按标准错误码返回；VLAN 能力结构非法 → PROTOCOL_ERROR。
func (m *Manager) QueryCapabilities(ctx context.Context, networkID string) (ServerCapabilities, error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return ServerCapabilities{}, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if m.isClosed() {
		return ServerCapabilities{}, m.closedErr()
	}
	s, ce := m.sessionForNetwork(nid)
	if ce != nil {
		return ServerCapabilities{}, ce
	}
	cc := s.currentConn()
	if cc == nil || cc.isClosed() {
		return ServerCapabilities{}, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	cctx, cancel := context.WithTimeout(ctx, m.opts.RequestTimeout)
	resp, qerr := cc.call(cctx, protocol.TypeCapabilityQuery, &protocol.CapabilityQueryRequest{})
	cancel()
	var data protocol.CapabilityData
	if qerr == nil {
		if derr := resp.DecodeData(&data); derr != nil {
			var apiErr *protocol.APIError
			if errors.As(derr, &apiErr) {
				qerr = apiErr
			} else {
				return ServerCapabilities{}, newError(ErrCodeProtocolError, "服务端能力响应格式非法："+shortDetail(derr.Error()), false)
			}
		}
	}
	if qerr != nil {
		if ctx.Err() != nil {
			return ServerCapabilities{}, vlanError(ctx.Err(), ctx)
		}
		if isVLANUnsupportedAPIError(qerr) {
			out := ServerCapabilities{Capabilities: []string{}, Source: "hello"}
			if hello := cc.serverCapabilities(); hello != nil {
				out.Capabilities = append(out.Capabilities, hello.capabilities...)
				if hello.vlanSupported && hello.vlan != nil {
					c := *hello.vlan
					out.VLAN = &c
					out.VLANSupported = true
					s.applyServerCapabilitiesCaps(nid, hello)
					return out, nil
				}
			}
			out.UnsupportedReason = apiErrorText(ErrCodeVLANUnsupported)
			s.markVLANUnsupported(nid)
			return out, nil
		}
		ce := vlanError(qerr, nil)
		if ce != nil && ce.Code == ErrCodeVLANUnsupported {
			s.markVLANUnsupported(nid)
		}
		return ServerCapabilities{}, ce
	}
	if s.currentConn() != cc {
		return ServerCapabilities{}, newError(ErrCodeConnectionLost, "查询扩展能力时连接已更换", false)
	}
	caps, perr := serverCapabilitiesFromQuery(data)
	if perr != nil {
		return ServerCapabilities{}, wrapError(ErrCodeProtocolError, "服务端返回的 VLAN 能力非法："+shortDetail(perr.Error()), false, perr)
	}
	s.applyServerCapabilitiesCaps(nid, caps)
	out := ServerCapabilities{Capabilities: append([]string{}, caps.capabilities...), VLANSupported: caps.vlanSupported, Source: "query"}
	if caps.vlanSupported && caps.vlan != nil {
		c := *caps.vlan
		out.VLAN = &c
	} else {
		out.UnsupportedReason = apiErrorText(ErrCodeVLANUnsupported)
	}
	return out, nil
}

// vlanTarget 解析 networkID 并确认存在已认证会话（已连接当前连接、服务端通告并支持 VLAN）。
// 返回的错误：INVALID_ARGUMENT / CLOSED / NETWORK_NOT_FOUND / NOT_CONNECTED / VLAN_UNSUPPORTED。
func (m *Manager) vlanTarget(networkID string) (protocol.NetworkID, *session, *controlConn, *Error) {
	nid, err := protocol.ParseNetworkID(networkID)
	if err != nil || nid.IsZero() {
		return protocol.NetworkID{}, nil, nil, newError(ErrCodeInvalidArgument, "network_id 格式不正确", true)
	}
	if m.isClosed() {
		return protocol.NetworkID{}, nil, nil, m.closedErr()
	}
	s, ce := m.sessionForNetwork(nid)
	if ce != nil {
		return protocol.NetworkID{}, nil, nil, ce
	}
	cc := s.currentConn()
	if cc == nil || cc.isClosed() {
		return protocol.NetworkID{}, nil, nil, newError(ErrCodeNotConnected, apiErrorText(ErrCodeNotConnected), true)
	}
	supported := false
	terminal := false
	m.mu.Lock()
	if rt := m.runtime[nid]; rt != nil {
		terminal = rt.terminal
		if rt.vlanCapKnown && rt.vlanSupported && rt.vlanCap != nil {
			supported = true
		}
	}
	m.mu.Unlock()
	if terminal {
		// 终态（被踢/网络删除/身份作废等）：不存在可用的已认证会话，明确以 NOT_CONNECTED 拒绝（不发送请求）。
		return protocol.NetworkID{}, nil, nil, newError(ErrCodeNotConnected, "网络处于终态，当前没有可用连接，无法执行 VLAN 操作", true)
	}
	if !supported {
		if caps := cc.serverCapabilities(); caps != nil && caps.vlanSupported && caps.vlan != nil {
			s.applyServerCapabilitiesCaps(nid, caps)
			supported = true
		}
	}
	if !supported {
		s.markVLANUnsupported(nid)
		return protocol.NetworkID{}, nil, nil, &Error{Code: ErrCodeVLANUnsupported, Message: apiErrorText(ErrCodeVLANUnsupported), Terminal: false}
	}
	return nid, s, cc, nil
}

// vlanActorRole 返回该网络当前本机协议角色（未连接/无身份时为 0）。
func (m *Manager) vlanActorRole(nid protocol.NetworkID) protocol.Role {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.networkIndexLocked(nid)
	if idx < 0 {
		return 0
	}
	return m.actorRoleLocked(&m.cfg.Networks[idx])
}

// precheckVLANManage 角色预检：仅房主/管理员可创建/更新/删除房间（服务端仍为最终权威）。
func (m *Manager) precheckVLANManage(nid protocol.NetworkID) *Error {
	if !protocol.CanManageVLANRooms(m.vlanActorRole(nid)) {
		return newError(protocol.CodeForbidden, "没有权限管理 VLAN 房间：仅房主或管理员可以创建、修改或删除房间（当前角色无权）", true)
	}
	return nil
}

// precheckVLANJoin 角色预检：房主/管理员/玩家可加入房间或变更租约；访客拒绝（FORBIDDEN）。
func (m *Manager) precheckVLANJoin(nid protocol.NetworkID) *Error {
	if !protocol.CanJoinVLAN(m.vlanActorRole(nid)) {
		return newError(protocol.CodeForbidden, "当前角色无权加入 VLAN 房间或申请租约（访客仅可查看房间列表）", true)
	}
	return nil
}

// doVLANRequest 发送 VLAN 变更/列表请求并等待成功响应。成功快照由读循环钩子按到达顺序应用并广播 EventVLAN；
// 本方法校验响应 data 为合法 VLANState、network_id 匹配且确实已应用，再返回给调用方。
func (m *Manager) doVLANRequest(ctx context.Context, s *session, cc *controlConn, nid protocol.NetworkID, reqType protocol.MessageType, req any) (protocol.VLANState, *Error) {
	var zero protocol.VLANState
	if ctx == nil {
		ctx = context.Background()
	}
	seqBefore := m.vlanApplySeqFor(nid)
	cctx, cancel := context.WithTimeout(ctx, m.opts.RequestTimeout)
	resp, err := cc.call(cctx, reqType, req)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return zero, vlanError(ctx.Err(), ctx)
		}
		ce := vlanError(err, nil)
		if ce != nil && ce.Code == ErrCodeVLANUnsupported {
			s.markVLANUnsupported(nid)
		}
		return zero, ce
	}
	var state protocol.VLANState
	if derr := resp.DecodeData(&state); derr != nil {
		var apiErr *protocol.APIError
		if errors.As(derr, &apiErr) {
			ce := vlanError(apiErr, nil)
			if ce != nil && ce.Code == ErrCodeVLANUnsupported {
				s.markVLANUnsupported(nid)
			}
			return zero, ce
		}
		return zero, newError(ErrCodeProtocolError, "服务端 VLAN 响应格式非法："+shortDetail(derr.Error()), false)
	}
	if state.NetworkID != nid {
		return zero, newError(ErrCodeProtocolError, "服务端 VLAN 快照的 network_id 与请求不一致", false)
	}
	if verr := state.Validate(); verr != nil {
		return zero, wrapError(ErrCodeProtocolError, "服务端返回的 VLAN 快照非法："+shortDetail(verr.Error()), false, verr)
	}
	if m.vlanApplySeqFor(nid) == seqBefore {
		if s.currentConn() != cc {
			return zero, newError(ErrCodeConnectionLost, "VLAN 请求完成时连接已更换", false)
		}
		return zero, newError(ErrCodeProtocolError, "服务端返回的 VLAN 快照未被应用", false)
	}
	return state, nil
}

// vlanStatusResult 返回操作后的最新 VLANStatus（应总是存在；网络被并发移除时返回 NETWORK_NOT_FOUND）。
func (m *Manager) vlanStatusResult(nid protocol.NetworkID) (VLANStatus, error) {
	vs, ok := m.VLANStatus(nid.String())
	if !ok {
		return VLANStatus{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	return vs, nil
}

// VLANRoomInput 是创建/更新 VLAN 房间的可编辑参数（字段与语义同 protocol.VLANRoomConfig）。
// 自动池/静态范围均为闭区间；static_start/static_end 必须同时为空或同时设置；子网须为 RFC1918 私网的规范 IPv4 CIDR（/16../29）。
type VLANRoomInput struct {
	Name        string `json:"name"`
	Subnet      string `json:"subnet"`
	PoolStart   string `json:"pool_start"`
	PoolEnd     string `json:"pool_end"`
	StaticStart string `json:"static_start,omitempty"`
	StaticEnd   string `json:"static_end,omitempty"`
}

func (in VLANRoomInput) toConfig() protocol.VLANRoomConfig {
	return protocol.VLANRoomConfig{
		Name:        in.Name,
		Subnet:      in.Subnet,
		PoolStart:   in.PoolStart,
		PoolEnd:     in.PoolEnd,
		StaticStart: in.StaticStart,
		StaticEnd:   in.StaticEnd,
	}
}

// Validate 本地预检房间参数（与 protocol.ParseVLANRoomPlan 同一套规则）；返回 *Error：
// 子网非法 → VLAN_INVALID_SUBNET；池/静态范围非法 → VLAN_INVALID_RANGE；名称非法等 → BAD_REQUEST。
func (in VLANRoomInput) Validate() error {
	if err := protocol.ValidateVLANRoomConfig(in.toConfig()); err != nil {
		return mapVLANRoomConfigError(err)
	}
	return nil
}

func mapVLANRoomConfigError(err error) *Error {
	switch {
	case errors.Is(err, protocol.ErrVLANInvalidSubnet):
		return wrapError(protocol.CodeVLANInvalidSubnet, apiErrorText(protocol.CodeVLANInvalidSubnet)+"（"+shortDetail(err.Error())+"）", true, err)
	case errors.Is(err, protocol.ErrVLANInvalidRange):
		return wrapError(protocol.CodeVLANInvalidRange, apiErrorText(protocol.CodeVLANInvalidRange)+"（"+shortDetail(err.Error())+"）", true, err)
	default:
		return wrapError(protocol.CodeBadRequest, "VLAN 房间参数不合法："+shortDetail(err.Error()), true, err)
	}
}

// VLANJoinOptions 是加入房间与变更租约共用的选项：
//   - Mode "auto"：从自动池分配（RequestedIP 必须为空）；
//   - Mode "static"：使用 RequestedIP（规范点分十进制 IPv4，须在房间允许的静态范围内且未被他人占用）。
type VLANJoinOptions struct {
	Mode        string `json:"mode"`
	RequestedIP string `json:"requested_ip,omitempty"`
}

// VLANLeaseOptions 与 VLANJoinOptions 相同（语义别名，便于文档/桌面代码表达“租约变更”）。
type VLANLeaseOptions = VLANJoinOptions

// validateVLANLeaseOptions 校验 mode/requested_ip 组合；返回规范化后的 requested_ip。
func validateVLANLeaseOptions(mode, requestedIP string) (string, *Error) {
	if !protocol.ValidVLANMode(mode) {
		return "", newError(ErrCodeInvalidArgument, "mode 只能是 \"auto\" 或 \"static\"", true)
	}
	if mode == protocol.VLANModeAuto {
		if requestedIP != "" {
			return "", newError(protocol.CodeBadRequest, "auto 模式不能指定 requested_ip（静态地址请使用 mode=\"static\"）", true)
		}
		return "", nil
	}
	addr, ok := protocol.ParseVLANIPv4(requestedIP)
	if !ok {
		return "", newError(protocol.CodeBadRequest, "static 模式需要合法的规范 IPv4 点分十进制 requested_ip（例如 10.42.0.150）", true)
	}
	return addr.String(), nil
}

// parseVLANRoomID 解析接口传入的 room_id（16 位十六进制）；非法/零 → INVALID_ARGUMENT。
func parseVLANRoomID(raw string) (protocol.VLANRoomID, *Error) {
	id, err := protocol.ParseVLANRoomID(raw)
	if err != nil || id.IsZero() {
		return protocol.VLANRoomID{}, newError(ErrCodeInvalidArgument, "room_id 格式不正确（应为 16 位十六进制房间标识）", true)
	}
	return id, nil
}

// VLANRoomDetail 是单个房间及其租约的只读详情（由 VLANStatus 缓存派生，不触网）。
type VLANRoomDetail struct {
	NetworkID string               `json:"network_id"`
	Room      protocol.VLANRoom    `json:"room"`
	Leases    []protocol.VLANLease `json:"leases"`
	MyLease   *protocol.VLANLease  `json:"my_lease,omitempty"`
	CanManage bool                 `json:"can_manage"`
	CanJoin   bool                 `json:"can_join"`
}

// VLANRooms 返回指定网络当前缓存的全量 VLAN 房间列表（只读；空为 []；网络不存在返回 NETWORK_NOT_FOUND）。
func (m *Manager) VLANRooms(networkID string) ([]protocol.VLANRoom, error) {
	vs, ok := m.VLANStatus(networkID)
	if !ok {
		return nil, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	out := make([]protocol.VLANRoom, len(vs.Rooms))
	copy(out, vs.Rooms)
	return out, nil
}

// VLANRoomDetail 返回指定网络内某个房间的详情（房间配置、当前租约列表、自己的租约、权限预检；只读缓存）。
// room_id 非法 → INVALID_ARGUMENT；网络不存在 → NETWORK_NOT_FOUND；房间不存在 → VLAN_ROOM_NOT_FOUND。
func (m *Manager) VLANRoomDetail(networkID, roomID string) (VLANRoomDetail, error) {
	rid, re := parseVLANRoomID(roomID)
	if re != nil {
		return VLANRoomDetail{}, re
	}
	vs, ok := m.VLANStatus(networkID)
	if !ok {
		return VLANRoomDetail{}, newError(ErrCodeNetworkNotFound, "网络不存在", true)
	}
	room, found := vs.FindRoom(rid.String())
	if !found {
		return VLANRoomDetail{}, newError(protocol.CodeVLANRoomNotFound, apiErrorText(protocol.CodeVLANRoomNotFound), true)
	}
	d := VLANRoomDetail{
		NetworkID: vs.NetworkID,
		Room:      room,
		Leases:    vs.RoomLeases(rid.String()),
		CanManage: vs.CanManageRooms,
		CanJoin:   vs.CanJoin,
	}
	if vs.MyLease != nil && vs.MyLease.RoomID == rid {
		l := *vs.MyLease
		d.MyLease = &l
	}
	return d, nil
}

// RefreshVLAN 主动发送 VLAN_ROOM_LIST 拉取当前网络最新的房间/租约全量快照（任意已绑定角色，含访客只读）。
// 成功返回应用后的 VLANStatus；旧服务端/未启用 VLAN → VLAN_UNSUPPORTED；未连接 → NOT_CONNECTED。
func (m *Manager) RefreshVLAN(ctx context.Context, networkID string) (VLANStatus, error) {
	nid, s, cc, ce := m.vlanTarget(networkID)
	if ce != nil {
		return VLANStatus{}, ce
	}
	if _, rerr := m.doVLANRequest(ctx, s, cc, nid, protocol.TypeVLANRoomList, &protocol.VLANRoomListRequest{NetworkID: nid}); rerr != nil {
		return VLANStatus{}, rerr
	}
	return m.vlanStatusResult(nid)
}

// CreateVLANRoom 创建 VLAN 房间（房主/管理员；玩家/访客 FORBIDDEN）。
// 服务端分配 room_id 与时间戳；新房间初始无租约。成功返回应用后的 VLANStatus（含新房间）。
func (m *Manager) CreateVLANRoom(ctx context.Context, networkID string, in VLANRoomInput) (VLANStatus, error) {
	if verr := in.Validate(); verr != nil {
		return VLANStatus{}, verr
	}
	nid, s, cc, ce := m.vlanTarget(networkID)
	if ce != nil {
		return VLANStatus{}, ce
	}
	if pe := m.precheckVLANManage(nid); pe != nil {
		return VLANStatus{}, pe
	}
	req := &protocol.VLANRoomCreateRequest{
		NetworkID:   nid,
		Name:        in.Name,
		Subnet:      in.Subnet,
		PoolStart:   in.PoolStart,
		PoolEnd:     in.PoolEnd,
		StaticStart: in.StaticStart,
		StaticEnd:   in.StaticEnd,
	}
	if _, rerr := m.doVLANRequest(ctx, s, cc, nid, protocol.TypeVLANRoomCreate, req); rerr != nil {
		return VLANStatus{}, rerr
	}
	return m.vlanStatusResult(nid)
}

// UpdateVLANRoom 全量替换房间可编辑字段（房主/管理员；房间不存在 → VLAN_ROOM_NOT_FOUND）。
// 服务端按新配置校正既有租约：不再合法的租约被移除（相关参与者视为离开房间，客户端 Active 变 false 并广播 EventVLAN）。
func (m *Manager) UpdateVLANRoom(ctx context.Context, networkID, roomID string, in VLANRoomInput) (VLANStatus, error) {
	rid, re := parseVLANRoomID(roomID)
	if re != nil {
		return VLANStatus{}, re
	}
	if verr := in.Validate(); verr != nil {
		return VLANStatus{}, verr
	}
	nid, s, cc, ce := m.vlanTarget(networkID)
	if ce != nil {
		return VLANStatus{}, ce
	}
	if pe := m.precheckVLANManage(nid); pe != nil {
		return VLANStatus{}, pe
	}
	req := &protocol.VLANRoomUpdateRequest{
		NetworkID:   nid,
		RoomID:      rid,
		Name:        in.Name,
		Subnet:      in.Subnet,
		PoolStart:   in.PoolStart,
		PoolEnd:     in.PoolEnd,
		StaticStart: in.StaticStart,
		StaticEnd:   in.StaticEnd,
	}
	if _, rerr := m.doVLANRequest(ctx, s, cc, nid, protocol.TypeVLANRoomUpdate, req); rerr != nil {
		return VLANStatus{}, rerr
	}
	return m.vlanStatusResult(nid)
}

// DeleteVLANRoom 删除房间及其全部租约（房主/管理员；房间不存在 → VLAN_ROOM_NOT_FOUND）。
func (m *Manager) DeleteVLANRoom(ctx context.Context, networkID, roomID string) (VLANStatus, error) {
	rid, re := parseVLANRoomID(roomID)
	if re != nil {
		return VLANStatus{}, re
	}
	nid, s, cc, ce := m.vlanTarget(networkID)
	if ce != nil {
		return VLANStatus{}, ce
	}
	if pe := m.precheckVLANManage(nid); pe != nil {
		return VLANStatus{}, pe
	}
	req := &protocol.VLANRoomDeleteRequest{NetworkID: nid, RoomID: rid}
	if _, rerr := m.doVLANRequest(ctx, s, cc, nid, protocol.TypeVLANRoomDelete, req); rerr != nil {
		return VLANStatus{}, rerr
	}
	return m.vlanStatusResult(nid)
}

// JoinVLAN 加入房间并申请租约（房主/管理员/玩家；访客 FORBIDDEN；同一身份跨全部网络全局只能持有一个租约）。
//   - opts.Mode="auto"：自动分配池内最小空闲 IPv4（已在同房间持有 auto 租约时服务端幂等返回原租约）；
//   - opts.Mode="static"：使用 opts.RequestedIP（规范 IPv4；不在允许范围 → VLAN_IP_NOT_ALLOWED；被占用 → VLAN_IP_CONFLICT）；
//   - 已在其他房间持有租约 → VLAN_ALREADY_JOINED（先 LeaveVLAN）；房间不存在 → VLAN_ROOM_NOT_FOUND；
//   - 池耗尽 → VLAN_POOL_EXHAUSTED；租约上限 → VLAN_LEASE_LIMIT。
//
// 成功返回应用后的 VLANStatus（此时 MyLease/MyRoom/Active/Synced 均已反映新租约）。
func (m *Manager) JoinVLAN(ctx context.Context, networkID, roomID string, opts VLANJoinOptions) (VLANStatus, error) {
	rid, re := parseVLANRoomID(roomID)
	if re != nil {
		return VLANStatus{}, re
	}
	reqIP, ve := validateVLANLeaseOptions(opts.Mode, opts.RequestedIP)
	if ve != nil {
		return VLANStatus{}, ve
	}
	nid, s, cc, ce := m.vlanTarget(networkID)
	if ce != nil {
		return VLANStatus{}, ce
	}
	if pe := m.precheckVLANJoin(nid); pe != nil {
		return VLANStatus{}, pe
	}
	req := &protocol.VLANJoinRequest{NetworkID: nid, RoomID: rid, Mode: opts.Mode, RequestedIP: reqIP}
	if _, rerr := m.doVLANRequest(ctx, s, cc, nid, protocol.TypeVLANJoin, req); rerr != nil {
		return VLANStatus{}, rerr
	}
	return m.vlanStatusResult(nid)
}

// JoinVLANAuto 是 JoinVLAN(mode="auto") 的便捷形式。
func (m *Manager) JoinVLANAuto(ctx context.Context, networkID, roomID string) (VLANStatus, error) {
	return m.JoinVLAN(ctx, networkID, roomID, VLANJoinOptions{Mode: protocol.VLANModeAuto})
}

// JoinVLANStatic 是 JoinVLAN(mode="static", requested_ip=ip) 的便捷形式。
func (m *Manager) JoinVLANStatic(ctx context.Context, networkID, roomID, ip string) (VLANStatus, error) {
	return m.JoinVLAN(ctx, networkID, roomID, VLANJoinOptions{Mode: protocol.VLANModeStatic, RequestedIP: ip})
}

// LeaveVLAN 离开房间并释放自己在 roomID 的租约（任意已绑定角色，含访客；幂等：无租约/房间已删除仍成功）。
// 成功返回应用后的 VLANStatus（MyLease/MyRoom 应为 nil，Active=false）。
func (m *Manager) LeaveVLAN(ctx context.Context, networkID, roomID string) (VLANStatus, error) {
	rid, re := parseVLANRoomID(roomID)
	if re != nil {
		return VLANStatus{}, re
	}
	nid, s, cc, ce := m.vlanTarget(networkID)
	if ce != nil {
		return VLANStatus{}, ce
	}
	req := &protocol.VLANLeaveRequest{NetworkID: nid, RoomID: rid}
	if _, rerr := m.doVLANRequest(ctx, s, cc, nid, protocol.TypeVLANLeave, req); rerr != nil {
		return VLANStatus{}, rerr
	}
	return m.vlanStatusResult(nid)
}

// RequestVLANLease 在不离开房间的前提下变更自己的租约（非访客且当前在该房间持有租约；否则服务端返回 FORBIDDEN /
// VLAN_NOT_JOINED）。opts.Mode="auto" 切回自动池（当前已 auto 则幂等）；opts.Mode="static" 使用 opts.RequestedIP
// （相同 IP 的 static 幂等；不允许 → VLAN_IP_NOT_ALLOWED；被他人占用 → VLAN_IP_CONFLICT）。assigned_at 保持不变。
func (m *Manager) RequestVLANLease(ctx context.Context, networkID, roomID string, opts VLANLeaseOptions) (VLANStatus, error) {
	rid, re := parseVLANRoomID(roomID)
	if re != nil {
		return VLANStatus{}, re
	}
	reqIP, ve := validateVLANLeaseOptions(opts.Mode, opts.RequestedIP)
	if ve != nil {
		return VLANStatus{}, ve
	}
	nid, s, cc, ce := m.vlanTarget(networkID)
	if ce != nil {
		return VLANStatus{}, ce
	}
	if pe := m.precheckVLANJoin(nid); pe != nil {
		return VLANStatus{}, pe
	}
	req := &protocol.VLANLeaseRequest{NetworkID: nid, RoomID: rid, Mode: opts.Mode, RequestedIP: reqIP}
	if _, rerr := m.doVLANRequest(ctx, s, cc, nid, protocol.TypeVLANLeaseRequest, req); rerr != nil {
		return VLANStatus{}, rerr
	}
	return m.vlanStatusResult(nid)
}

// RequestVLANLeaseAuto 是 RequestVLANLease(mode="auto") 的便捷形式。
func (m *Manager) RequestVLANLeaseAuto(ctx context.Context, networkID, roomID string) (VLANStatus, error) {
	return m.RequestVLANLease(ctx, networkID, roomID, VLANLeaseOptions{Mode: protocol.VLANModeAuto})
}

// RequestVLANLeaseStatic 是 RequestVLANLease(mode="static", requested_ip=ip) 的便捷形式。
func (m *Manager) RequestVLANLeaseStatic(ctx context.Context, networkID, roomID, ip string) (VLANStatus, error) {
	return m.RequestVLANLease(ctx, networkID, roomID, VLANLeaseOptions{Mode: protocol.VLANModeStatic, RequestedIP: ip})
}
