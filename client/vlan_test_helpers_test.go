package client

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// 本文件是 VLAN 客户端测试共用的纯测试辅助（IPv4 包构造、接收收集器）；不参与生产代码。

var testIPv4ID atomic.Uint32

// makeTestIPv4 构造一个带正确首部校验和的完整 IPv4/UDP 风格测试包（payload 原样作为内层负载）。
// 总长度超过 1500 时仍会构造，用于测试客户端/服务端超限拒绝（不要求校验通过）。
func makeTestIPv4(t testing.TB, src, dst string, payload []byte) []byte {
	t.Helper()
	sa, err := netip.ParseAddr(src)
	if err != nil || !sa.Is4() {
		t.Fatalf("makeTestIPv4: bad src %q", src)
	}
	da, err := netip.ParseAddr(dst)
	if err != nil || !da.Is4() {
		t.Fatalf("makeTestIPv4: bad dst %q", dst)
	}
	s4, d4 := sa.As4(), da.As4()
	pkt := make([]byte, 20+len(payload))
	pkt[0] = 0x45 // version 4, IHL 5
	pkt[1] = 0x00
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	binary.BigEndian.PutUint16(pkt[4:6], uint16(testIPv4ID.Add(1)))
	pkt[6] = 0x40 // DF
	pkt[7] = 0
	pkt[8] = 64 // TTL
	pkt[9] = 17 // UDP（作为不透明负载透传）
	copy(pkt[12:16], s4[:])
	copy(pkt[16:20], d4[:])
	binary.BigEndian.PutUint16(pkt[10:12], protocol.IPv4HeaderChecksum(pkt[:20]))
	copy(pkt[20:], payload)
	return pkt
}

// vlanCollector 把某个客户端的 VLAN 接收回调收集到有序切片中（回调由 dispatcher 串行调用，追加顺序=交付顺序）。
type vlanCollector struct {
	mu   sync.Mutex
	pkts []VLANPacket
}

func newVLANCollector(t *testing.T, m *Manager) *vlanCollector {
	t.Helper()
	c := &vlanCollector{}
	if err := m.SetVLANPacketHandler(func(p VLANPacket) {
		// 复制 Packet 以便调用方安全比较（dispatcher 本身不会复用底层切片，但避免测试持有可变引用）。
		cp := make([]byte, len(p.Packet))
		copy(cp, p.Packet)
		p.Packet = cp
		c.mu.Lock()
		c.pkts = append(c.pkts, p)
		c.mu.Unlock()
	}); err != nil {
		t.Fatalf("SetVLANPacketHandler: %v", err)
	}
	return c
}

func (c *vlanCollector) snapshot() []VLANPacket {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]VLANPacket, len(c.pkts))
	copy(out, c.pkts)
	return out
}

func (c *vlanCollector) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.pkts)
}

func (c *vlanCollector) findExact(pkt []byte) (VLANPacket, bool) {
	for _, p := range c.snapshot() {
		if bytes.Equal(p.Packet, pkt) {
			return p, true
		}
	}
	return VLANPacket{}, false
}

func (c *vlanCollector) hasExact(pkt []byte) bool {
	_, ok := c.findExact(pkt)
	return ok
}

func (c *vlanCollector) countExact(pkt []byte) int {
	n := 0
	for _, p := range c.snapshot() {
		if bytes.Equal(p.Packet, pkt) {
			n++
		}
	}
	return n
}

func (c *vlanCollector) waitExact(t *testing.T, timeout time.Duration, pkt []byte, what string) VLANPacket {
	t.Helper()
	var got VLANPacket
	waitFor(t, timeout, what, func() bool {
		p, ok := c.findExact(pkt)
		if ok {
			got = p
		}
		return ok
	})
	return got
}

func (c *vlanCollector) waitCount(t *testing.T, timeout time.Duration, n int, what string) {
	t.Helper()
	waitFor(t, timeout, what, func() bool { return c.count() >= n })
}

// assertNoExact 在给定观察窗口内断言没有收到指定完整 IPv4 包（用于服务端应丢弃/隔离的负向场景）。
func (c *vlanCollector) assertNoExact(t *testing.T, timeout time.Duration, pkt []byte, what string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if c.hasExact(pkt) {
			t.Fatalf("%s: packet unexpectedly delivered", what)
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}
