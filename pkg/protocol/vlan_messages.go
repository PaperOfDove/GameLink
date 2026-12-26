package protocol

// 本文件定义可选扩展能力查询与 VLAN 房间/租约控制消息（gamelink/2，v0.2.5 新增；不升协议版本）。
// 所有 VLAN 变更类请求（ROOM_CREATE/UPDATE/DELETE、JOIN、LEAVE、LEASE_REQUEST）成功时 data 均为
// 变更后的 VLANState 全量快照；VLAN_ROOM_LIST 成功 data 亦为 VLANState；EVENT_VLAN_STATE 载荷与
// VLANState 字段完全相同（服务端向通告 "vlan" 能力的已绑定在线会话广播全量快照）。
// 所有坐标/地址字符串均为规范形式（IPv4 CIDR 网络地址；IPv4 点分十进制）；时间戳为 Unix 秒。

// CapabilityQueryRequest（0x20）查询服务端扩展能力；已认证即可发送（不要求已绑定网络）。
// 旧服务端对 0x20 返回 UNSUPPORTED_MESSAGE 并保持连接；新客户端应回退到 HELLO 通告结果。
type CapabilityQueryRequest struct {
	RequestHeader
}

// CapabilityData 是 CAPABILITY_QUERY 成功响应的 data（也是 HELLO 中能力字段的完整形式）。
type CapabilityData struct {
	Capabilities []string        `json:"capabilities"` // 非 nil 数组；v0.2.5 支持 VLAN 时为 ["vlan"]，否则 []
	VLAN         *VLANCapability `json:"vlan,omitempty"`
}

// VLANRoomListRequest（0x21）拉取当前网络的房间与租约全量快照。
// 调用者：该网络任意已绑定会话（房主/管理员/玩家/访客均可只读查看）。
type VLANRoomListRequest struct {
	RequestHeader
	NetworkID NetworkID `json:"network_id"`
}

// VLANRoomCreateRequest（0x22）创建房间：房主/管理员；room_id 由服务端随机分配（NewVLANRoomID）。
// 字段校验见 ParseVLANRoomPlan；新房间初始无租约；成功 data 为 VLANState。
type VLANRoomCreateRequest struct {
	RequestHeader
	NetworkID   NetworkID `json:"network_id"`
	Name        string    `json:"name"`
	Subnet      string    `json:"subnet"`                 // 规范 IPv4 CIDR（网络地址），如 "10.42.0.0/24"
	PoolStart   string    `json:"pool_start"`             // 自动池起始（含），规范 IPv4
	PoolEnd     string    `json:"pool_end"`               // 自动池结束（含）
	StaticStart string    `json:"static_start,omitempty"` // 可选静态范围起始（含）；与 static_end 同时为空或同时非空
	StaticEnd   string    `json:"static_end,omitempty"`   // 可选静态范围结束（含）
}

// VLANRoomUpdateRequest（0x23）全量替换房间可编辑字段（room_id/时间戳不可改）：房主/管理员。
// 新配置按 ParseVLANRoomPlan 校验（名称/子网冲突按“除本房间外”判定）；随后校正既有租约：
// 若既有租约的 IP 在新配置下不再合法（auto 不在新自动池 / static 不在新静态允许范围），该租约被移除
// （相关在线参与者视为已离开房间，客户端须据此停用覆盖层并向 helper 下发停用）。其余合法租约保留。
// 成功 data 为校正后的 VLANState；广播 EVENT_VLAN_STATE。
type VLANRoomUpdateRequest struct {
	RequestHeader
	NetworkID   NetworkID  `json:"network_id"`
	RoomID      VLANRoomID `json:"room_id"`
	Name        string     `json:"name"`
	Subnet      string     `json:"subnet"`
	PoolStart   string     `json:"pool_start"`
	PoolEnd     string     `json:"pool_end"`
	StaticStart string     `json:"static_start,omitempty"`
	StaticEnd   string     `json:"static_end,omitempty"`
}

// VLANRoomDeleteRequest（0x24）删除房间及其全部租约：房主/管理员；不存在 → VLAN_ROOM_NOT_FOUND。
// 在线参与者的租约随删除失效（客户端须停用覆盖层）；成功 data 为删除后的 VLANState。
type VLANRoomDeleteRequest struct {
	RequestHeader
	NetworkID NetworkID  `json:"network_id"`
	RoomID    VLANRoomID `json:"room_id"`
}

// VLANJoinRequest（0x25）加入房间并获取租约：房主/管理员/玩家可；访客 → FORBIDDEN。
//   - mode="auto"：requested_ip 必须为空；从自动池分配最低可用 IPv4（排除本房间全部现存租约，含离线保留）；
//     已在本房间持有 auto 租约时幂等返回原租约（不重新分配）；已在本房间持有 static 租约时返回 VLAN_ALREADY_JOINED。
//   - mode="static"：requested_ip 必填且为规范 IPv4；须在房间允许的静态范围内且未被他人租用；
//     IP 冲突 → VLAN_IP_CONFLICT；范围不允许 → VLAN_IP_NOT_ALLOWED；已在本房间持有相同 IP 的 static 租约幂等成功；
//     已在本房间持有不同租约 → VLAN_ALREADY_JOINED（改用 VLAN_LEASE_REQUEST 变更）。
//   - 已在其他房间（本网络或其他网络的任何房间）持有租约 → VLAN_ALREADY_JOINED（必须先 VLAN_LEAVE）。
//   - 房间不存在 → VLAN_ROOM_NOT_FOUND；达到房间租约上限 → VLAN_LEASE_LIMIT；自动池耗尽 → VLAN_POOL_EXHAUSTED。
//
// 成功 data 为 VLANState；租约在响应前已原子持久化；广播 EVENT_VLAN_STATE。
type VLANJoinRequest struct {
	RequestHeader
	NetworkID   NetworkID  `json:"network_id"`
	RoomID      VLANRoomID `json:"room_id"`
	Mode        string     `json:"mode"`                   // "auto" | "static"
	RequestedIP string     `json:"requested_ip,omitempty"` // 仅 static 使用
}

// VLANLeaveRequest（0x26）离开房间并释放自己的租约：任意已绑定角色（含访客）均可调用，且幂等：
// 调用者在该 room_id 持有租约则删除之（连带丢弃其未完成重组状态），否则成功 no-op（即使房间已删除）。
// 成功 data 为 VLANState；若实际释放了租约则广播 EVENT_VLAN_STATE。
type VLANLeaveRequest struct {
	RequestHeader
	NetworkID NetworkID  `json:"network_id"`
	RoomID    VLANRoomID `json:"room_id"`
}

// VLANLeaseRequest（0x27）在不离开房间的前提下变更自己的租约（切换 auto/static 或更换静态 IP）。
// 仅当调用者当前在该房间持有租约且角色非访客时可调用；否则 VLAN_NOT_JOINED / FORBIDDEN。
//   - 目标 mode="auto"：若当前为 auto 则原租约不变（幂等）；否则分配自动池中最低的空闲 IPv4（排除其他租约；
//     自己的旧地址随本次变更释放）。自动池耗尽 → VLAN_POOL_EXHAUSTED。
//   - 目标 mode="static"：requested_ip 必填；在当前为相同 IP 的 static 租约时幂等；否则校验静态范围（VLAN_IP_NOT_ALLOWED）
//     与占用（VLAN_IP_CONFLICT），原子替换旧租约。
//
// 租约 assigned_at 保持首次加入时间，updated_at 刷新为变更时间；成功 data 为 VLANState；广播 EVENT_VLAN_STATE。
type VLANLeaseRequest struct {
	RequestHeader
	NetworkID   NetworkID  `json:"network_id"`
	RoomID      VLANRoomID `json:"room_id"`
	Mode        string     `json:"mode"`
	RequestedIP string     `json:"requested_ip,omitempty"`
}

// VLANStateEvent（0x48）是网络 VLAN 房间/租约变更事件，载荷与 VLANState 相同（类型别名）。
// 触发：房间创建/更新/删除、租约加入/离开/变更、租约因角色变更（降为访客）/踢出/网络删除/房间配置校正而清理。
// 仅发给该网络已绑定且在线、并在 HELLO.capabilities 中通告 "vlan" 的会话（含触发者）；按控制流到达顺序
// 整体替换本地 VLAN 快照（无 revision；与 VLAN_ROOM_LIST 响应按到达顺序以最后到达的快照为准）。
type VLANStateEvent = VLANState

// Config 返回创建请求的房间可编辑字段。
func (r VLANRoomCreateRequest) Config() VLANRoomConfig {
	return VLANRoomConfig{
		Name:        r.Name,
		Subnet:      r.Subnet,
		PoolStart:   r.PoolStart,
		PoolEnd:     r.PoolEnd,
		StaticStart: r.StaticStart,
		StaticEnd:   r.StaticEnd,
	}
}

// Config 返回更新请求的房间可编辑字段。
func (r VLANRoomUpdateRequest) Config() VLANRoomConfig {
	return VLANRoomConfig{
		Name:        r.Name,
		Subnet:      r.Subnet,
		PoolStart:   r.PoolStart,
		PoolEnd:     r.PoolEnd,
		StaticStart: r.StaticStart,
		StaticEnd:   r.StaticEnd,
	}
}
