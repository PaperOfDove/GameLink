package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// UDP 中继数据报：每个 QUIC DATAGRAM 帧的应用层载荷包含 40 字节固定头 + 一个分片数据块。
//
// 线上布局（网络字节序）：
//
//	偏移  大小  字段
//	0     1     version     = 0x02
//	1     1     kind        = 0x01（UDP 分片）
//	2     1     flags       保留，必须为 0
//	3     1     reserved    保留，必须为 0
//	4     4     flow_id     uint32；非零；逐跳由服务端重写的流标识
//	8     4     msg_id      uint32；同一 flow 内每条新 UDP 消息递增（回绕自然处理）
//	12    2     frag_index  uint16；0 起
//	14    2     frag_count  uint16；≥1，且 frag_index < frag_count
//	16    8     service_id  原始 8 字节
//	24    16    network_id  原始 16 字节
//	40    N     chunk       分片数据（N ≤ max_datagram_size - 40，且 ≤ 1160）
//
// gamelink/2 沿用 40 字节布局，仅 version 升至 0x02；语义推广到多所有者中继：
// 任一已绑定会话（房主/管理员/玩家/访客）都既可作为请求者、也可作为隧道所有者。
//
// flow_id 语义（逐跳）：
//   - 请求者 → 服务端：请求者为每个本地流（(network_id, service_id, 本地游戏源地址)）分配唯一非零 flow_id；
//   - 服务端 → 隧道所有者：服务端把 flow_id 改写为自己分配的、在该所有者连接内唯一的 route_id；
//   - 所有者 → 服务端：原样回显 route_id；
//   - 服务端 → 请求者：按 route_id 查表，把 flow_id 改写回请求者原始值。
//
// 同一连接可同时是请求者与所有者：服务端按数据报的 (network_id, service_id) 隧道所有者是否为发送连接
// 来区分方向（所有者回复路径 vs 请求路径）；请求者不得请求自己拥有的隧道。
//
// msg_id 由发送端按 flow 递增，使不同消息的分片在丢失/乱序时仍可正确重组。
const (
	DatagramVersion uint8 = 2
	DatagramKindUDP uint8 = 1
	// DatagramKindVLAN 是 VLAN 覆盖层数据报（复用 QUIC DATAGRAM，见 vlan_datagram.go）。
	// 同一连接上以第 1 字节（kind）区分：1=UDP 中继，2=VLAN 覆盖层；旧服务端/旧客户端会把 kind=2 当非法数据报丢弃。
	DatagramKindVLAN uint8 = 2

	// DatagramHeaderSize 是中继数据报固定头长度。
	DatagramHeaderSize = 40
	// MaxRelayDatagramSize 是单个 QUIC DATAGRAM 应用载荷的协议硬上限（含头）。
	MaxRelayDatagramSize = 1200
	// MaxUDPChunkSize 是单分片最大数据字节数（1200 - 40 = 1160）。
	MaxUDPChunkSize = MaxRelayDatagramSize - DatagramHeaderSize
	// MaxUDPPayloadSize 是单个 UDP 载荷最大字节数（IPv4 UDP 实际上限）。
	MaxUDPPayloadSize = 65507
)

// PeekDatagramKind 返回 QUIC DATAGRAM 应用层载荷的第 1 字节（kind）；载荷不足 2 字节返回 0。
// 服务端/客户端据此在同一连接上分用 UDP 中继（DatagramKindUDP=1）与 VLAN 覆盖层（DatagramKindVLAN=2）。
func PeekDatagramKind(pkt []byte) uint8 {
	if len(pkt) < 2 {
		return 0
	}
	return pkt[1]
}

// ErrInvalidDatagram 表示中继数据报头或分片非法。
var ErrInvalidDatagram = errors.New("protocol: invalid relay datagram")

// DatagramHeader 是中继数据报的固定头。
type DatagramHeader struct {
	Version   uint8
	Kind      uint8
	Flags     uint8
	FlowID    uint32
	MsgID     uint32
	FragIndex uint16
	FragCount uint16
	ServiceID ServiceID
	NetworkID NetworkID
}

// ValidateHeader 校验头部字段（不检查分片长度）：
// 版本/种类正确、flags 为 0、flow_id 非零、frag_count ≥ 1、frag_index < frag_count、
// service_id 与 network_id 非零。
func (h DatagramHeader) ValidateHeader() error {
	if h.Version != DatagramVersion {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalidDatagram, h.Version)
	}
	if h.Kind != DatagramKindUDP {
		return fmt.Errorf("%w: unsupported kind %d", ErrInvalidDatagram, h.Kind)
	}
	if h.Flags != 0 {
		return fmt.Errorf("%w: flags must be zero", ErrInvalidDatagram)
	}
	if h.FlowID == 0 {
		return fmt.Errorf("%w: flow_id must be non-zero", ErrInvalidDatagram)
	}
	if h.FragCount == 0 || h.FragIndex >= h.FragCount {
		return fmt.Errorf("%w: invalid fragment index/count %d/%d", ErrInvalidDatagram, h.FragIndex, h.FragCount)
	}
	if h.ServiceID.IsZero() {
		return fmt.Errorf("%w: service_id is zero", ErrInvalidDatagram)
	}
	if h.NetworkID.IsZero() {
		return fmt.Errorf("%w: network_id is zero", ErrInvalidDatagram)
	}
	return nil
}

func (h DatagramHeader) validateChunk(chunkLen int) error {
	if err := h.ValidateHeader(); err != nil {
		return err
	}
	if chunkLen > MaxUDPChunkSize {
		return fmt.Errorf("%w: chunk %d exceeds %d", ErrInvalidDatagram, chunkLen, MaxUDPChunkSize)
	}
	if h.FragCount > 1 && chunkLen == 0 {
		return fmt.Errorf("%w: empty fragment in multi-fragment message", ErrInvalidDatagram)
	}
	return nil
}

// EncodeDatagram 按头部与分片数据编码单个中继数据报（总长 ≤ MaxRelayDatagramSize）。
func EncodeDatagram(h DatagramHeader, chunk []byte) ([]byte, error) {
	if err := h.validateChunk(len(chunk)); err != nil {
		return nil, err
	}
	out := make([]byte, DatagramHeaderSize+len(chunk))
	out[0] = h.Version
	out[1] = h.Kind
	out[2] = h.Flags
	out[3] = 0
	binary.BigEndian.PutUint32(out[4:8], h.FlowID)
	binary.BigEndian.PutUint32(out[8:12], h.MsgID)
	binary.BigEndian.PutUint16(out[12:14], h.FragIndex)
	binary.BigEndian.PutUint16(out[14:16], h.FragCount)
	copy(out[16:24], h.ServiceID[:])
	copy(out[24:40], h.NetworkID[:])
	copy(out[40:], chunk)
	return out, nil
}

// DecodeDatagram 解析并校验一个中继数据报，返回头部与分片数据切片（直接引用 pkt，不复制）。
func DecodeDatagram(pkt []byte) (DatagramHeader, []byte, error) {
	var h DatagramHeader
	if len(pkt) < DatagramHeaderSize {
		return h, nil, fmt.Errorf("%w: packet %d bytes shorter than header %d", ErrInvalidDatagram, len(pkt), DatagramHeaderSize)
	}
	if pkt[3] != 0 {
		return h, nil, fmt.Errorf("%w: reserved byte must be zero", ErrInvalidDatagram)
	}
	h.Version = pkt[0]
	h.Kind = pkt[1]
	h.Flags = pkt[2]
	h.FlowID = binary.BigEndian.Uint32(pkt[4:8])
	h.MsgID = binary.BigEndian.Uint32(pkt[8:12])
	h.FragIndex = binary.BigEndian.Uint16(pkt[12:14])
	h.FragCount = binary.BigEndian.Uint16(pkt[14:16])
	copy(h.ServiceID[:], pkt[16:24])
	copy(h.NetworkID[:], pkt[24:40])
	chunk := pkt[DatagramHeaderSize:]
	if err := h.validateChunk(len(chunk)); err != nil {
		return DatagramHeader{}, nil, err
	}
	return h, chunk, nil
}

// FragmentUDP 把一条完整 UDP 载荷切分为若干中继数据报。
//   - h 的 Version/Kind/Flags 会被规范化，FragIndex/FragCount 会被覆盖；
//   - maxDatagramSize 为 40..1200（通常取服务端通告的 limits.max_datagram_size）；
//   - 载荷上限 65507 字节；零长度载荷产生 1 个仅含头部的数据报（完整消息）；
//   - 分片数超过 uint16 上限（在本协议范围不可能）时报错。
func FragmentUDP(h DatagramHeader, payload []byte, maxDatagramSize int) ([][]byte, error) {
	if maxDatagramSize <= DatagramHeaderSize || maxDatagramSize > MaxRelayDatagramSize {
		return nil, fmt.Errorf("%w: max datagram size %d out of range (%d..%d)", ErrInvalidDatagram, maxDatagramSize, DatagramHeaderSize+1, MaxRelayDatagramSize)
	}
	if len(payload) > MaxUDPPayloadSize {
		return nil, fmt.Errorf("%w: UDP payload %d exceeds %d", ErrInvalidDatagram, len(payload), MaxUDPPayloadSize)
	}
	h.Version = DatagramVersion
	h.Kind = DatagramKindUDP
	h.Flags = 0
	chunkSize := maxDatagramSize - DatagramHeaderSize
	if len(payload) == 0 {
		h.FragIndex = 0
		h.FragCount = 1
		pkt, err := EncodeDatagram(h, []byte{})
		if err != nil {
			return nil, err
		}
		return [][]byte{pkt}, nil
	}
	count := (len(payload) + chunkSize - 1) / chunkSize
	if count > math.MaxUint16 {
		return nil, fmt.Errorf("%w: payload requires %d fragments", ErrInvalidDatagram, count)
	}
	out := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		start := i * chunkSize
		end := start + chunkSize
		if end > len(payload) {
			end = len(payload)
		}
		h.FragIndex = uint16(i)
		h.FragCount = uint16(count)
		pkt, err := EncodeDatagram(h, payload[start:end])
		if err != nil {
			return nil, err
		}
		out = append(out, pkt)
	}
	return out, nil
}
