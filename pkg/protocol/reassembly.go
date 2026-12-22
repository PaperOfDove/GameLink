package protocol

import (
	"fmt"
	"sync"
	"time"
)

// DefaultReassemblyMaxInFlight 是重组器同时跟踪的未完成消息数默认上限。
const DefaultReassemblyMaxInFlight = 64

// DefaultReassemblyTimeout 是未完成消息的默认存活时间；超时后丢弃不完整分片。
const DefaultReassemblyTimeout = 5 * time.Second

// ReassemblerOptions 配置 Reassembler；零值字段使用默认值。
type ReassemblerOptions struct {
	MaxInFlight int           // 同时未完成消息上限，默认 64；达到上限时淘汰最旧条目
	Timeout     time.Duration // 未完成消息超时，默认 5s
}

type reassemblyKey struct {
	networkID NetworkID
	serviceID ServiceID
	flowID    uint32
	msgID     uint32
}

type reassemblyEntry struct {
	fragCount uint16
	frags     [][]byte // 按 frag_index 索引；nil 表示尚未收到
	received  int
	createdAt time.Time
}

// Reassembler 按 (network_id, service_id, flow_id, msg_id) 重组 UDP 分片。
// 它是 UDP 中继客户端（成员与房主）共用的有界、线程安全辅助组件；
// 服务端不重组，仅逐数据报校验并转发。丢失任一分片的未完成消息最终会超时丢弃。
type Reassembler struct {
	mu          sync.Mutex
	maxInFlight int
	timeout     time.Duration
	entries     map[reassemblyKey]*reassemblyEntry
}

// NewReassembler 创建重组器；opts 为零值时使用默认值。
func NewReassembler(opts ReassemblerOptions) *Reassembler {
	maxInFlight := opts.MaxInFlight
	if maxInFlight <= 0 {
		maxInFlight = DefaultReassemblyMaxInFlight
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultReassemblyTimeout
	}
	return &Reassembler{
		maxInFlight: maxInFlight,
		timeout:     timeout,
		entries:     make(map[reassemblyKey]*reassemblyEntry),
	}
}

// Add 接收一个完整中继数据报（40 字节头 + 分片）。
//   - 未完成：返回 (nil, false, nil)；
//   - 恰好集齐全部分片：返回完整载荷（零长度消息为非 nil 空切片）、complete=true；
//   - 数据报非法、同一消息分片数不一致：返回包装 ErrInvalidDatagram 的错误；
//   - 重复分片被忽略；超过 MaxInFlight 时淘汰最旧未完成消息；超时未完成消息被清理。
//
// now 用于超时判断（调用方传 time.Now()；测试可注入时钟）。
func (r *Reassembler) Add(pkt []byte, now time.Time) (payload []byte, complete bool, err error) {
	h, chunk, err := DecodeDatagram(pkt)
	if err != nil {
		return nil, false, err
	}
	key := reassemblyKey{
		networkID: h.NetworkID,
		serviceID: h.ServiceID,
		flowID:    h.FlowID,
		msgID:     h.MsgID,
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	r.gcLocked(now)

	e, ok := r.entries[key]
	if ok {
		if e.fragCount != h.FragCount {
			delete(r.entries, key)
			return nil, false, fmt.Errorf("%w: inconsistent frag_count for message (had %d, got %d)", ErrInvalidDatagram, e.fragCount, h.FragCount)
		}
	} else {
		r.evictLocked()
		e = &reassemblyEntry{
			fragCount: h.FragCount,
			frags:     make([][]byte, int(h.FragCount)),
			createdAt: now,
		}
		r.entries[key] = e
	}
	if e.frags[h.FragIndex] != nil {
		return nil, false, nil // 重复分片
	}
	cp := make([]byte, len(chunk))
	copy(cp, chunk)
	e.frags[h.FragIndex] = cp
	e.received++
	if e.received < int(e.fragCount) {
		return nil, false, nil
	}
	total := 0
	for _, f := range e.frags {
		total += len(f)
	}
	out := make([]byte, 0, total)
	for _, f := range e.frags {
		out = append(out, f...)
	}
	delete(r.entries, key)
	return out, true, nil
}

// InFlight 返回当前未完成消息条目数。
func (r *Reassembler) InFlight() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

func (r *Reassembler) gcLocked(now time.Time) {
	for k, e := range r.entries {
		if now.Sub(e.createdAt) > r.timeout {
			delete(r.entries, k)
		}
	}
}

func (r *Reassembler) evictLocked() {
	if len(r.entries) < r.maxInFlight {
		return
	}
	var oldestKey reassemblyKey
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
