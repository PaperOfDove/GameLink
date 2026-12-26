package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
)

// 本文件是 VLAN 覆盖层数据面的 IPv4（L3 TUN）包校验与房间内转发分类辅助。
// 覆盖层只承载 IPv4（version=4）；IPv6、非 IPv4、畸形或超过 MaxVLANIPv4PacketSize 的包一律丢弃。
// 服务端/客户端/helper 共用同一分类规则，避免三处实现漂移。

// ErrInvalidIPv4Packet 表示 IPv4 包格式/长度/校验和非法。
var ErrInvalidIPv4Packet = errors.New("protocol: invalid IPv4 packet")

// IPv4PacketInfo 是 IPv4 包头的解析结果（不含选项内容）。
type IPv4PacketInfo struct {
	IHL            int        // 首部长度（字节，20..60）
	TotalLength    int        // 总长度（字节，等于实际包长）
	TTL            uint8      // 生存时间
	Protocol       uint8      // 上层协议号（不限制：UDP/TCP/ICMP/IGMP 等均透传）
	Src            netip.Addr // 源地址
	Dst            netip.Addr // 目的地址
	MoreFragments  bool       // IP 层分片：MF 标志
	FragmentOffset int        // IP 层分片偏移（8 字节单位）
}

// IPv4HeaderChecksum 计算 IPv4 首部校验和：header 至少 20 字节、长度为 4 的倍数且 [10:12] 校验和字段
// 须先置零；返回应写入 [10:12] 的值（网络字节序）。覆盖层转发不改写 TTL/首部，因此校验和原样透传。
func IPv4HeaderChecksum(header []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(header); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(header[i : i+2]))
	}
	for sum > 0xffff {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

func ipv4HeaderChecksumValid(header []byte) bool {
	var sum uint32
	for i := 0; i+1 < len(header); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(header[i : i+2]))
	}
	for sum > 0xffff {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return sum == 0xffff
}

// ParseIPv4Packet 严格校验一个完整 IPv4 包（L3 TUN 载荷）并返回包头信息：
//   - 长度 20..MaxVLANIPv4PacketSize（1500）；
//   - version=4、IHL 20..60 且为 4 的倍数、IHL <= 总长度；
//   - 总长度字段等于实际包长（不允许截断或尾随字节）；
//   - 首部校验和正确；
//   - 拒绝保留标志位（bit 15）置位的包；IP 层分片（MF/offset）允许，按不透明 IPv4 包透传。
//
// 所有失败均包装 ErrInvalidIPv4Packet。
func ParseIPv4Packet(pkt []byte) (IPv4PacketInfo, error) {
	var info IPv4PacketInfo
	if len(pkt) < MinVLANIPv4PacketSize || len(pkt) > MaxVLANIPv4PacketSize {
		return info, fmt.Errorf("%w: packet length %d out of range [%d, %d]", ErrInvalidIPv4Packet, len(pkt), MinVLANIPv4PacketSize, MaxVLANIPv4PacketSize)
	}
	if pkt[0]>>4 != 4 {
		return info, fmt.Errorf("%w: version %d is not IPv4", ErrInvalidIPv4Packet, pkt[0]>>4)
	}
	ihl := int(pkt[0]&0x0f) * 4
	if ihl < MinVLANIPv4PacketSize || ihl > len(pkt) || ihl > 60 {
		return info, fmt.Errorf("%w: invalid IHL %d", ErrInvalidIPv4Packet, ihl)
	}
	totalLength := int(binary.BigEndian.Uint16(pkt[2:4]))
	if totalLength < ihl {
		return info, fmt.Errorf("%w: total length %d shorter than header %d", ErrInvalidIPv4Packet, totalLength, ihl)
	}
	if totalLength != len(pkt) {
		return info, fmt.Errorf("%w: total length field %d does not match packet length %d", ErrInvalidIPv4Packet, totalLength, len(pkt))
	}
	if !ipv4HeaderChecksumValid(pkt[:ihl]) {
		return info, fmt.Errorf("%w: bad header checksum", ErrInvalidIPv4Packet)
	}
	flagsFrag := binary.BigEndian.Uint16(pkt[6:8])
	if flagsFrag&0x8000 != 0 {
		return info, fmt.Errorf("%w: reserved flag bit is set", ErrInvalidIPv4Packet)
	}
	var srcBytes, dstBytes [4]byte
	copy(srcBytes[:], pkt[12:16])
	copy(dstBytes[:], pkt[16:20])
	info = IPv4PacketInfo{
		IHL:            ihl,
		TotalLength:    totalLength,
		TTL:            pkt[8],
		Protocol:       pkt[9],
		Src:            netip.AddrFrom4(srcBytes),
		Dst:            netip.AddrFrom4(dstBytes),
		MoreFragments:  flagsFrag&0x2000 != 0,
		FragmentOffset: int(flagsFrag & 0x1fff),
	}
	return info, nil
}

// VLANDestinationKind 是 IPv4 目的地址在房间内的转发类别。
type VLANDestinationKind uint8

const (
	// VLANDestInvalid：不可路由（子网外单播、网络地址、0.0.0.0、保留范围等）→ 丢弃（无出口网关）。
	VLANDestInvalid VLANDestinationKind = iota
	// VLANDestUnicast：子网内单播 → 仅转发给该 IP 当前租约持有者（须在线、非发送者）。
	VLANDestUnicast
	// VLANDestSubnetBroadcast：本房间子网定向广播（网络广播地址）→ 扇出给房间内其他在线成员。
	VLANDestSubnetBroadcast
	// VLANDestLimitedBroadcast：受限广播 255.255.255.255 → 扇出给房间内其他在线成员。
	VLANDestLimitedBroadcast
	// VLANDestMulticast：IPv4 组播 224.0.0.0/4 → 扇出给房间内其他在线成员（不大网外泄）。
	VLANDestMulticast
)

// String 返回转发类别的可读名称。
func (k VLANDestinationKind) String() string {
	switch k {
	case VLANDestInvalid:
		return "invalid"
	case VLANDestUnicast:
		return "unicast"
	case VLANDestSubnetBroadcast:
		return "subnet_broadcast"
	case VLANDestLimitedBroadcast:
		return "limited_broadcast"
	case VLANDestMulticast:
		return "multicast"
	default:
		return fmt.Sprintf("destination_kind(%d)", uint8(k))
	}
}

// ClassifyDestination 按房间规划对 IPv4 目的地址分类：
//   - 255.255.255.255 → 受限广播；
//   - 224.0.0.0/4 → 组播（含 224.0.0.251 mDNS、239.255.255.250 SSDP 等）；
//   - 房间子网广播地址 → 子网广播；
//   - 房间网络地址、子网外地址、0.0.0.0、240/4 等 → 无效（丢弃；绝不作为出口网关转发）。
func (p VLANRoomPlan) ClassifyDestination(dst netip.Addr) VLANDestinationKind {
	if !dst.Is4() {
		return VLANDestInvalid
	}
	b := dst.As4()
	if b == [4]byte{255, 255, 255, 255} {
		return VLANDestLimitedBroadcast
	}
	if b[0] >= 224 && b[0] <= 239 {
		return VLANDestMulticast
	}
	if dst == p.BroadcastAddr {
		return VLANDestSubnetBroadcast
	}
	if dst == p.NetworkAddr || !p.Subnet.Contains(dst) {
		return VLANDestInvalid
	}
	return VLANDestUnicast
}

// ClassifyPacket 解析并校验 IPv4 包后返回目的转发类别（等价于 ParseIPv4Packet + ClassifyDestination）。
func (p VLANRoomPlan) ClassifyPacket(pkt []byte) (IPv4PacketInfo, VLANDestinationKind, error) {
	info, err := ParseIPv4Packet(pkt)
	if err != nil {
		return IPv4PacketInfo{}, VLANDestInvalid, err
	}
	return info, p.ClassifyDestination(info.Dst), nil
}
