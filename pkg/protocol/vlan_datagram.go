package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
)

// VLAN 覆盖层数据报：与 UDP 中继一样承载在 QUIC DATAGRAM 帧的应用层载荷中（同一连接复用，
// 按第 1 字节 kind 区分：1=UDP 中继 DatagramKindUDP，2=VLAN 覆盖层 DatagramKindVLAN）。
//
// 线上布局（网络字节序）：
//
//	偏移  大小  字段
//	0     1     version     = 0x02（VLANDatagramVersion）
//	1     1     kind        = 0x02（VLANDatagramKind / DatagramKindVLAN）
//	2     1     flags       保留，必须为 0
//	3     1     reserved    保留，必须为 0
//	4     4     msg_id      uint32；发送端按 (房间, 发送者) 每发送一个 IPv4 包递增（回绕自然处理），同一包的全部分片相同
//	8     2     frag_index  uint16；0 起
//	10    2     frag_count  uint16；1..MaxVLANFragmentCount(4)，frag_index < frag_count
//	12    4     src_ip      [4]byte；发送成员的租约 IPv4（与内层 IPv4 源地址一致；服务端强制校验）
//	16    8     room_id     [8]byte；发送成员所在房间
//	24    16    network_id  [16]byte；房间所属网络（房主连接可绑定多网络，故必须携带）
//	40    N     chunk       分片数据：一个完整 IPv4 包按顺序切分后的本片字节；每片非空，N ≤ MaxVLANChunkSize(1160)
//
// 语义：
//   - 一个完整 IPv4 包（长度 20..MaxVLANIPv4PacketSize=1500）在 VLAN 层切为 1..4 个数据报；
//     单个 QUIC DATAGRAM 应用载荷 ≤ min(1200, 通告的 max_datagram_size)，默认 1200。
//   - 客户端 → 服务端：客户端按自己的租约把 Wintun 读到的完整 IPv4 包分片发送；
//     服务端按 (network_id, room_id, src_ip, msg_id) 有界重组、校验源/目的后，按转发规则为每个目标成员
//     重新分片发送（保留 msg_id/src_ip/room_id/network_id，改写 frag_index/frag_count/chunk）。
//   - 服务端 → 客户端：只发送给当前在线且持有该房间租约的成员；接收端按同一键重组为完整 IPv4 包。
//   - 重组器有界（默认 64 个未完成包、5 秒超时、最旧淘汰）；任一分片丢失则该包不完整并被丢弃（不重传）。
//   - 仅 IPv4；无 IPv6、无出口网关/默认路由、无 DHCP 协议。
const (
	VLANDatagramVersion uint8 = 2
	VLANDatagramKind    uint8 = DatagramKindVLAN

	// VLANHeaderSize 是 VLAN 数据报固定头长度（40 字节，与 UDP 中继数据报头长度一致）。
	VLANHeaderSize = 40
	// MaxVLANDatagramSize 是单个 VLAN QUIC DATAGRAM 应用载荷的协议硬上限（含 40 字节头）。
	MaxVLANDatagramSize = MaxRelayDatagramSize // 1200
	// MaxVLANChunkSize 是单分片最大数据字节数（1200 - 40 = 1160）。
	MaxVLANChunkSize = MaxVLANDatagramSize - VLANHeaderSize

	// DefaultVLANReassemblyMaxInFlight 是重组器同时跟踪的未完成 IPv4 包数默认上限。
	DefaultVLANReassemblyMaxInFlight = 64
	// DefaultVLANReassemblyTimeout 是未完成 IPv4 包的默认存活时间。
	DefaultVLANReassemblyTimeout = 5 * time.Second
)

// ErrInvalidVLANDatagram 表示 VLAN 数据报头/分片或重组结果非法。
var ErrInvalidVLANDatagram = errors.New("protocol: invalid VLAN datagram")

// VLANHeader 是 VLAN 数据报的固定头。
type VLANHeader struct {
	Version   uint8
	Kind      uint8
	Flags     uint8
	MsgID     uint32
	FragIndex uint16
	FragCount uint16
	SrcIP     [4]byte
	RoomID    VLANRoomID
	NetworkID NetworkID
}

// validVLANHeaderSrcIP 拒绝不可能作为租约源地址的值（0.0.0.0/8、回环、224/4 及以上）。
// 真实租约必须位于房间 RFC1918 私网子网内，由服务端进一步与租约精确比对。
func validVLANHeaderSrcIP(ip [4]byte) bool {
	if ip == [4]byte{255, 255, 255, 255} {
		return false
	}
	if ip[0] == 0 || ip[0] == 127 || ip[0] >= 224 {
		return false
	}
	return true
}

// ValidateHeader 校验头部字段（不检查分片数据）：
// 版本/种类正确、flags 为 0、src_ip 合法、msg 分片计数 1..MaxVLANFragmentCount 且 frag_index < frag_count、
// room_id 与 network_id 非零。
func (h VLANHeader) ValidateHeader() error {
	if h.Version != VLANDatagramVersion {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalidVLANDatagram, h.Version)
	}
	if h.Kind != VLANDatagramKind {
		return fmt.Errorf("%w: unsupported kind %d", ErrInvalidVLANDatagram, h.Kind)
	}
	if h.Flags != 0 {
		return fmt.Errorf("%w: flags must be zero", ErrInvalidVLANDatagram)
	}
	if !validVLANHeaderSrcIP(h.SrcIP) {
		return fmt.Errorf("%w: invalid src_ip %v", ErrInvalidVLANDatagram, h.SrcIP)
	}
	if h.FragCount == 0 || h.FragCount > MaxVLANFragmentCount || h.FragIndex >= h.FragCount {
		return fmt.Errorf("%w: invalid fragment index/count %d/%d", ErrInvalidVLANDatagram, h.FragIndex, h.FragCount)
	}
	if h.RoomID.IsZero() {
		return fmt.Errorf("%w: room_id is zero", ErrInvalidVLANDatagram)
	}
	if h.NetworkID.IsZero() {
		return fmt.Errorf("%w: network_id is zero", ErrInvalidVLANDatagram)
	}
	return nil
}

func (h VLANHeader) validateChunk(chunkLen int) error {
	if err := h.ValidateHeader(); err != nil {
		return err
	}
	if chunkLen <= 0 {
		return fmt.Errorf("%w: empty fragment", ErrInvalidVLANDatagram)
	}
	if chunkLen > MaxVLANChunkSize {
		return fmt.Errorf("%w: chunk %d exceeds %d", ErrInvalidVLANDatagram, chunkLen, MaxVLANChunkSize)
	}
	return nil
}

// EncodeVLANDatagram 按头部与分片数据编码单个 VLAN 数据报（总长 ≤ MaxVLANDatagramSize）。
func EncodeVLANDatagram(h VLANHeader, chunk []byte) ([]byte, error) {
	if err := h.validateChunk(len(chunk)); err != nil {
		return nil, err
	}
	out := make([]byte, VLANHeaderSize+len(chunk))
	out[0] = h.Version
	out[1] = h.Kind
	out[2] = h.Flags
	out[3] = 0
	binary.BigEndian.PutUint32(out[4:8], h.MsgID)
	binary.BigEndian.PutUint16(out[8:10], h.FragIndex)
	binary.BigEndian.PutUint16(out[10:12], h.FragCount)
	copy(out[12:16], h.SrcIP[:])
	copy(out[16:24], h.RoomID[:])
	copy(out[24:40], h.NetworkID[:])
	copy(out[40:], chunk)
	return out, nil
}

// DecodeVLANDatagram 解析并校验一个 VLAN 数据报，返回头部与分片数据切片（直接引用 pkt，不复制）。
func DecodeVLANDatagram(pkt []byte) (VLANHeader, []byte, error) {
	var h VLANHeader
	if len(pkt) < VLANHeaderSize {
		return h, nil, fmt.Errorf("%w: packet %d bytes shorter than header %d", ErrInvalidVLANDatagram, len(pkt), VLANHeaderSize)
	}
	if len(pkt) > MaxVLANDatagramSize {
		return h, nil, fmt.Errorf("%w: packet %d exceeds %d", ErrInvalidVLANDatagram, len(pkt), MaxVLANDatagramSize)
	}
	if pkt[3] != 0 {
		return h, nil, fmt.Errorf("%w: reserved byte must be zero", ErrInvalidVLANDatagram)
	}
	h.Version = pkt[0]
	h.Kind = pkt[1]
	h.Flags = pkt[2]
	h.MsgID = binary.BigEndian.Uint32(pkt[4:8])
	h.FragIndex = binary.BigEndian.Uint16(pkt[8:10])
	h.FragCount = binary.BigEndian.Uint16(pkt[10:12])
	copy(h.SrcIP[:], pkt[12:16])
	copy(h.RoomID[:], pkt[16:24])
	copy(h.NetworkID[:], pkt[24:40])
	chunk := pkt[VLANHeaderSize:]
	if err := h.validateChunk(len(chunk)); err != nil {
		return VLANHeader{}, nil, err
	}
	return h, chunk, nil
}

// FragmentVLAN 把一个完整 IPv4 包切分为若干 VLAN 数据报：
//   - h 的 Version/Kind/Flags 会被规范化，FragIndex/FragCount 会被覆盖；
//   - h.SrcIP 必须是内层 IPv4 源地址（防止外层源与内层源不一致）；
//   - ipPacket 必须是合法 IPv4 包（ParseIPv4Packet）且长度 ≤ MaxVLANIPv4PacketSize；
//   - maxDatagramSize 为 41..1200（通常取 min(1200, 服务端通告的 max_datagram_size)）；
//   - 分片数超过 MaxVLANFragmentCount(4) 时报错（合法 maxDatagramSize ≥ 576 且包 ≤1500 时最多 3 片）。
func FragmentVLAN(h VLANHeader, ipPacket []byte, maxDatagramSize int) ([][]byte, error) {
	if maxDatagramSize <= VLANHeaderSize || maxDatagramSize > MaxVLANDatagramSize {
		return nil, fmt.Errorf("%w: max datagram size %d out of range (%d..%d)", ErrInvalidVLANDatagram, maxDatagramSize, VLANHeaderSize+1, MaxVLANDatagramSize)
	}
	info, err := ParseIPv4Packet(ipPacket)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidVLANDatagram, err)
	}
	if info.Src.As4() != h.SrcIP {
		return nil, fmt.Errorf("%w: header src_ip %v does not match IPv4 source %s", ErrInvalidVLANDatagram, h.SrcIP, info.Src)
	}
	h.Version = VLANDatagramVersion
	h.Kind = VLANDatagramKind
	h.Flags = 0
	chunkSize := maxDatagramSize - VLANHeaderSize
	count := (len(ipPacket) + chunkSize - 1) / chunkSize
	if count > MaxVLANFragmentCount {
		return nil, fmt.Errorf("%w: packet of %d bytes requires %d fragments (max %d at max_datagram_size %d)", ErrInvalidVLANDatagram, len(ipPacket), count, MaxVLANFragmentCount, maxDatagramSize)
	}
	out := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		start := i * chunkSize
		end := start + chunkSize
		if end > len(ipPacket) {
			end = len(ipPacket)
		}
		h.FragIndex = uint16(i)
		h.FragCount = uint16(count)
		pkt, err := EncodeVLANDatagram(h, ipPacket[start:end])
		if err != nil {
			return nil, err
		}
		if len(pkt) > maxDatagramSize {
			return nil, fmt.Errorf("%w: encoded datagram %d exceeds requested max %d", ErrInvalidVLANDatagram, len(pkt), maxDatagramSize)
		}
		out = append(out, pkt)
	}
	return out, nil
}

// VLANReassemblerOptions 配置 VLANReassembler；零值字段使用默认值。
type VLANReassemblerOptions struct {
	MaxInFlight int           // 同时未完成的 IPv4 包上限，默认 64；达到上限时淘汰最旧条目
	Timeout     time.Duration // 未完成包超时，默认 5s
}

type vlanReassemblyKey struct {
	networkID NetworkID
	roomID    VLANRoomID
	srcIP     [4]byte
	msgID     uint32
}

type vlanReassemblyEntry struct {
	fragCount uint16
	frags     [][]byte
	received  int
	total     int
	createdAt time.Time
}

// VLANReassembler 按 (network_id, room_id, src_ip, msg_id) 有界重组 VLAN 数据报分片为完整 IPv4 包。
// 它是服务端与客户端共用的线程安全辅助组件：
//   - 完整包长度必须为 MinVLANIPv4PacketSize(20)..MaxVLANIPv4PacketSize(1500)，否则报错并丢弃该条目；
//   - 同一 msg_id 的分片数不一致、累计长度超限 → 报错并删除该条目；
//   - 重复分片被忽略；超过 MaxInFlight 时淘汰最旧未完成条目；超时未完成条目被清理；
//   - 不校验 IPv4 内容/源地址（调用方对返回的完整包调用 ParseIPv4Packet 并与头部 src_ip 比对）。
type VLANReassembler struct {
	mu          sync.Mutex
	maxInFlight int
	timeout     time.Duration
	entries     map[vlanReassemblyKey]*vlanReassemblyEntry
}

// NewVLANReassembler 创建 VLAN 重组器；opts 为零值时使用默认值。
func NewVLANReassembler(opts VLANReassemblerOptions) *VLANReassembler {
	maxInFlight := opts.MaxInFlight
	if maxInFlight <= 0 {
		maxInFlight = DefaultVLANReassemblyMaxInFlight
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultVLANReassemblyTimeout
	}
	return &VLANReassembler{
		maxInFlight: maxInFlight,
		timeout:     timeout,
		entries:     make(map[vlanReassemblyKey]*vlanReassemblyEntry),
	}
}

// Add 接收一个完整 VLAN 数据报（40 字节头 + 分片）。
//   - 未完成：返回 (nil, false, nil)；
//   - 恰好集齐全部分片且完整包长度合法：返回完整 IPv4 包（新分配切片）、complete=true；
//   - 数据报非法、分片数不一致、累计超限、完整包过短：返回包装 ErrInvalidVLANDatagram 的错误；
//   - 重复分片被忽略；超过 MaxInFlight 时淘汰最旧未完成条目；超时未完成条目被清理。
//
// now 用于超时判断（调用方传 time.Now()；测试可注入时钟）。
func (r *VLANReassembler) Add(pkt []byte, now time.Time) (packet []byte, complete bool, err error) {
	h, chunk, err := DecodeVLANDatagram(pkt)
	if err != nil {
		return nil, false, err
	}
	key := vlanReassemblyKey{
		networkID: h.NetworkID,
		roomID:    h.RoomID,
		srcIP:     h.SrcIP,
		msgID:     h.MsgID,
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	r.gcLocked(now)

	e, ok := r.entries[key]
	if ok {
		if e.fragCount != h.FragCount {
			delete(r.entries, key)
			return nil, false, fmt.Errorf("%w: inconsistent frag_count for message (had %d, got %d)", ErrInvalidVLANDatagram, e.fragCount, h.FragCount)
		}
	} else {
		r.evictLocked()
		e = &vlanReassemblyEntry{
			fragCount: h.FragCount,
			frags:     make([][]byte, int(h.FragCount)),
			createdAt: now,
		}
		r.entries[key] = e
	}
	if e.frags[h.FragIndex] != nil {
		return nil, false, nil // 重复分片
	}
	if e.total+len(chunk) > MaxVLANIPv4PacketSize {
		delete(r.entries, key)
		return nil, false, fmt.Errorf("%w: reassembled packet would exceed %d bytes", ErrInvalidVLANDatagram, MaxVLANIPv4PacketSize)
	}
	cp := make([]byte, len(chunk))
	copy(cp, chunk)
	e.frags[h.FragIndex] = cp
	e.received++
	e.total += len(chunk)
	if e.received < int(e.fragCount) {
		return nil, false, nil
	}
	delete(r.entries, key)
	if e.total < MinVLANIPv4PacketSize {
		return nil, false, fmt.Errorf("%w: reassembled packet %d bytes shorter than IPv4 header", ErrInvalidVLANDatagram, e.total)
	}
	out := make([]byte, 0, e.total)
	for _, f := range e.frags {
		out = append(out, f...)
	}
	return out, true, nil
}

// InFlight 返回当前未完成 IPv4 包条目数。
func (r *VLANReassembler) InFlight() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

func (r *VLANReassembler) gcLocked(now time.Time) {
	for k, e := range r.entries {
		if now.Sub(e.createdAt) > r.timeout {
			delete(r.entries, k)
		}
	}
}

func (r *VLANReassembler) evictLocked() {
	if len(r.entries) < r.maxInFlight {
		return
	}
	var oldestKey vlanReassemblyKey
	var oldestTime time.Time
	first := true
	for k, e := range r.entries {
		if first || e.createdAt.Before(oldestTime) {
			oldestKey = k
			oldestTime = e.createdAt
			first = false
		}
	}
	if !first {
		delete(r.entries, oldestKey)
	}
}
