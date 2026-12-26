package protocol

import "fmt"

// MessageType 是帧头第 0 字节的消息类型。类型空间划分：
//
//	0x01-0x3F  客户端 → 服务端 请求
//	0x40-0x7F  服务端 → 客户端 事件（仅在控制流上）
//	0x81-0xBF  服务端 → 客户端 响应，响应类型 = 请求类型 | 0x80
//	0xC0-0xCF  仅用于中继流首个前导帧（STREAM_HELLO）
type MessageType uint8

// 请求类型（客户端 → 服务端，仅在控制流上发送）。
const (
	TypeHello        MessageType = 0x01 // C→S HELLO
	TypeHostAuth     MessageType = 0x02 // C→S HOST_AUTH（房主）
	TypeMemberJoin   MessageType = 0x03 // C→S MEMBER_JOIN（成员首次加入，始终成为访客）
	TypeMemberResume MessageType = 0x04 // C→S MEMBER_RESUME（成员凭设备签名 + 指纹恢复会话）

	TypeNetworkCreate MessageType = 0x05 // C→S NETWORK_CREATE（房主，新建持久化网络）
	TypeNetworkOpen   MessageType = 0x06 // C→S NETWORK_OPEN（房主，打开/接管已有持久化网络并同步宿主资料）
	TypeNetworkDelete MessageType = 0x07 // C→S NETWORK_DELETE（房主，显式永久删除网络）
	TypeNetworkGet    MessageType = 0x08 // C→S NETWORK_GET（房主/成员，拉取网络快照）

	TypeProfileUpdate MessageType = 0x09 // C→S PROFILE_UPDATE（更新自己/宿主资料：昵称、设备名）
	TypeMemberSetRole MessageType = 0x0A // C→S MEMBER_SET_ROLE（房主/管理员）
	TypeMemberKick    MessageType = 0x0B // C→S MEMBER_KICK（房主/管理员；永久拉黑指纹）

	TypeInviteCreate MessageType = 0x0C // C→S INVITE_CREATE（创建或替换自己的唯一 active 邀请码）
	TypeInviteRevoke MessageType = 0x0D // C→S INVITE_REVOKE（按权限撤销邀请记录）
	TypeInviteList   MessageType = 0x0E // C→S INVITE_LIST（按权限返回邀请记录元数据）

	TypeTunnelCreate     MessageType = 0x0F // C→S TUNNEL_CREATE（房主/管理员/玩家创建自建隧道）
	TypeTunnelUpdate     MessageType = 0x10 // C→S TUNNEL_UPDATE（所有者修改自有隧道参数）
	TypeTunnelSetEnabled MessageType = 0x11 // C→S TUNNEL_SET_ENABLED（所有者启停自有隧道）
	TypeTunnelDelete     MessageType = 0x12 // C→S TUNNEL_DELETE（所有者/房主/管理员按权限删除）
	TypeTunnelLock       MessageType = 0x13 // C→S TUNNEL_LOCK（房主/管理员禁用他人隧道）
	TypeTunnelUnlock     MessageType = 0x14 // C→S TUNNEL_UNLOCK（房主/管理员按锁级别解锁）

	TypePing MessageType = 0x1F // C→S PING

	// 可选扩展能力（v0.2.5 新增；不改 ProtocolVersion/ALPN，旧服务端对未知类型返回 UNSUPPORTED_MESSAGE）。
	TypeCapabilityQuery  MessageType = 0x20 // C→S CAPABILITY_QUERY（已认证；查询服务端扩展能力与 VLAN 限额）
	TypeVLANRoomList     MessageType = 0x21 // C→S VLAN_ROOM_LIST（任意已绑定会话；拉取房间与租约全量快照）
	TypeVLANRoomCreate   MessageType = 0x22 // C→S VLAN_ROOM_CREATE（房主/管理员）
	TypeVLANRoomUpdate   MessageType = 0x23 // C→S VLAN_ROOM_UPDATE（房主/管理员；全量替换可编辑字段并校正既有租约）
	TypeVLANRoomDelete   MessageType = 0x24 // C→S VLAN_ROOM_DELETE（房主/管理员；连带删除房间内全部租约）
	TypeVLANJoin         MessageType = 0x25 // C→S VLAN_JOIN（房主/管理员/玩家；自动或静态 IPv4 租约；访客 FORBIDDEN）
	TypeVLANLeave        MessageType = 0x26 // C→S VLAN_LEAVE（任意已绑定角色；幂等释放自己的租约）
	TypeVLANLeaseRequest MessageType = 0x27 // C→S VLAN_LEASE_REQUEST（已加入者切换 auto/static 或更换静态 IP）
)

// 事件类型（服务端 → 客户端，仅在控制流上发送，无请求 ID）。
const (
	TypeEventNetworkState   MessageType = 0x41 // S→C 网络快照（成员/角色/资料/隧道/锁/配额/在线状态）
	TypeEventKicked         MessageType = 0x42 // S→C 当前成员被踢出（随后 ConnErrKicked）
	TypeEventGoingAway      MessageType = 0x44 // S→C 服务端停机或会话被接管（随后 ConnErrGoingAway）
	TypeEventNetworkDeleted MessageType = 0x45 // S→C 网络被房主删除（随后 ConnErrNetworkDeleted）
	TypeEventHostPresence   MessageType = 0x46 // S→C 房主在线/离线状态变化
	TypeEventInviteState    MessageType = 0x47 // S→C 当前会话可见的邀请记录全量（按权限过滤）
	TypeEventVLANState      MessageType = 0x48 // S→C 网络 VLAN 房间/租约全量快照（仅发给 HELLO 通告 "vlan" 能力的已绑定会话）
)

// 中继流前导帧类型。
const (
	TypeStreamHello MessageType = 0xC0 // 每个中继流（TCP）的首个帧
)

// IsRequest 报告是否为客户端请求类型（0x01-0x3F）。
func (t MessageType) IsRequest() bool { return t >= 0x01 && t <= 0x3F }

// IsEvent 报告是否为服务端事件类型（0x40-0x7F）。
func (t MessageType) IsEvent() bool { return t >= 0x40 && t <= 0x7F }

// IsResponse 报告是否为服务端响应类型（0x81-0xBF）。
func (t MessageType) IsResponse() bool { return t >= 0x81 && t <= 0xBF }

// IsRelayFrame 报告是否为仅允许出现在中继流上的前导帧类型（0xC0-0xCF）。
func (t MessageType) IsRelayFrame() bool { return t >= 0xC0 && t <= 0xCF }

// ResponseType 返回请求类型对应的响应类型（t | 0x80）；非请求类型返回 0。
func (t MessageType) ResponseType() MessageType {
	if !t.IsRequest() {
		return 0
	}
	return MessageType(uint8(t) | 0x80)
}

// String 返回类型的可读名称（未知类型输出十六进制）。
func (t MessageType) String() string {
	switch t {
	case TypeHello:
		return "HELLO"
	case TypeHostAuth:
		return "HOST_AUTH"
	case TypeMemberJoin:
		return "MEMBER_JOIN"
	case TypeMemberResume:
		return "MEMBER_RESUME"
	case TypeNetworkCreate:
		return "NETWORK_CREATE"
	case TypeNetworkOpen:
		return "NETWORK_OPEN"
	case TypeNetworkDelete:
		return "NETWORK_DELETE"
	case TypeNetworkGet:
		return "NETWORK_GET"
	case TypeProfileUpdate:
		return "PROFILE_UPDATE"
	case TypeMemberSetRole:
		return "MEMBER_SET_ROLE"
	case TypeMemberKick:
		return "MEMBER_KICK"
	case TypeInviteCreate:
		return "INVITE_CREATE"
	case TypeInviteRevoke:
		return "INVITE_REVOKE"
	case TypeInviteList:
		return "INVITE_LIST"
	case TypeTunnelCreate:
		return "TUNNEL_CREATE"
	case TypeTunnelUpdate:
		return "TUNNEL_UPDATE"
	case TypeTunnelSetEnabled:
		return "TUNNEL_SET_ENABLED"
	case TypeTunnelDelete:
		return "TUNNEL_DELETE"
	case TypeTunnelLock:
		return "TUNNEL_LOCK"
	case TypeTunnelUnlock:
		return "TUNNEL_UNLOCK"
	case TypePing:
		return "PING"
	case TypeCapabilityQuery:
		return "CAPABILITY_QUERY"
	case TypeVLANRoomList:
		return "VLAN_ROOM_LIST"
	case TypeVLANRoomCreate:
		return "VLAN_ROOM_CREATE"
	case TypeVLANRoomUpdate:
		return "VLAN_ROOM_UPDATE"
	case TypeVLANRoomDelete:
		return "VLAN_ROOM_DELETE"
	case TypeVLANJoin:
		return "VLAN_JOIN"
	case TypeVLANLeave:
		return "VLAN_LEAVE"
	case TypeVLANLeaseRequest:
		return "VLAN_LEASE_REQUEST"
	case TypeEventNetworkState:
		return "EVENT_NETWORK_STATE"
	case TypeEventKicked:
		return "EVENT_KICKED"
	case TypeEventGoingAway:
		return "EVENT_GOING_AWAY"
	case TypeEventNetworkDeleted:
		return "EVENT_NETWORK_DELETED"
	case TypeEventHostPresence:
		return "EVENT_HOST_PRESENCE"
	case TypeEventInviteState:
		return "EVENT_INVITE_STATE"
	case TypeEventVLANState:
		return "EVENT_VLAN_STATE"
	case TypeStreamHello:
		return "STREAM_HELLO"
	}
	if t.IsResponse() {
		if req := MessageType(uint8(t) &^ 0x80); req.IsRequest() {
			return "RESPONSE_" + req.String()
		}
	}
	return fmt.Sprintf("0x%02X", uint8(t))
}
