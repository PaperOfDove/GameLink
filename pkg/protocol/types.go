package protocol

import "fmt"

// MessageType 是帧头第 0 字节的消息类型。类型空间划分：
//
//	0x01-0x3F  客户端 → 服务端 请求
//	0x40-0x7F  服务端 → 客户端 事件（也用于极少数服务端通知）
//	0x81-0xBF  服务端 → 客户端 响应，响应类型 = 请求类型 | 0x80
//	0xC0-0xCF  仅用于中继流首个前导帧（STREAM_HELLO）
type MessageType uint8

// 请求类型（客户端 → 服务端，仅在控制流上发送）。
const (
	TypeHello         MessageType = 0x01 // C→S HELLO
	TypeHostAuth      MessageType = 0x02 // C→S HOST_AUTH（房主）
	TypeMemberJoin    MessageType = 0x03 // C→S MEMBER_JOIN（成员首次加入）
	TypeMemberResume  MessageType = 0x04 // C→S MEMBER_RESUME（成员恢复会话）
	TypeRoomOpen      MessageType = 0x05 // C→S ROOM_OPEN（房主）
	TypeRoomClose     MessageType = 0x06 // C→S ROOM_CLOSE（房主）
	TypeRoomGet       MessageType = 0x07 // C→S ROOM_GET（房主/成员）
	TypeServiceSet    MessageType = 0x08 // C→S SERVICE_SET（房主，upsert）
	TypeServiceDelete MessageType = 0x09 // C→S SERVICE_DELETE（房主）
	TypeInviteSet     MessageType = 0x0A // C→S INVITE_SET（房主，登记/更换邀请码哈希与有效期）
	TypeMemberKick    MessageType = 0x0B // C→S MEMBER_KICK（房主）
	TypePing          MessageType = 0x1F // C→S PING
)

// 事件类型（服务端 → 客户端，仅在控制流上发送，无请求 ID）。
const (
	TypeEventRoomState  MessageType = 0x41 // S→C 房间快照更新
	TypeEventKicked     MessageType = 0x42 // S→C 当前成员被踢出
	TypeEventGoingAway  MessageType = 0x44 // S→C 服务端即将停机/重启
	TypeEventRoomClosed MessageType = 0x45 // S→C 房间被房主关闭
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
	case TypeRoomOpen:
		return "ROOM_OPEN"
	case TypeRoomClose:
		return "ROOM_CLOSE"
	case TypeRoomGet:
		return "ROOM_GET"
	case TypeServiceSet:
		return "SERVICE_SET"
	case TypeServiceDelete:
		return "SERVICE_DELETE"
	case TypeInviteSet:
		return "INVITE_SET"
	case TypeMemberKick:
		return "MEMBER_KICK"
	case TypePing:
		return "PING"
	case TypeEventRoomState:
		return "EVENT_ROOM_STATE"
	case TypeEventKicked:
		return "EVENT_KICKED"
	case TypeEventGoingAway:
		return "EVENT_GOING_AWAY"
	case TypeEventRoomClosed:
		return "EVENT_ROOM_CLOSED"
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
