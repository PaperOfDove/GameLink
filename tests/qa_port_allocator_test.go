package tests

// 测试夹具端口分配器（v0.2.4，LN-R023-01 / LN-R023-02）
//
// 背景：旧 freeTCPPort/freeUDPPort 每次在 127.0.0.1:0 上 bind 后立即 Close 并返回该端口。
// 临时端口分配器在高频 -count 下（Linux 上已由外部复测观测到 1/200）可能把刚刚释放的同一端口
// 再次分配给同一测试的后续调用。若这两次调用分别成为同一网络内两条同协议隧道的外部端口
// （例如 QA04 的 host-tun 与 player-tcp），服务端会（正确地）拒绝并返回 PORT_CONFLICT。
// 因此“bind-close 后再 bind 通常不同”不构成保证。
//
// 端口范围（LN-R023-02，低风险产品边界的测试侧规避）：v0.2.4 长压中发现，若外部端口取自 OS 临时
// 端口范围，所有者离线/重启（或服务端重启）释放回环监听后，同一主机上新建的 QUIC 客户端/服务端
// UDP socket 以 wildcard（0.0.0.0）自动绑定临时端口时可能选中这个刚释放的端口；随后请求者重新
// 绑定 127.77.x.y:<external_port> 会持续 address already in use（Linux 上 wildcard 与特定地址冲突），
// 直到占用它的 QUIC socket 关闭。真实用户把 external_port 选在临时端口范围内也可能遇到同类低概率
// 问题（见本地技术归档 docs-internal/tests/QA-REPORT-v0.2.4.md 的 LN-R023-02）。测试夹具因此不再从 127.0.0.1:0 取候选，而是在固定的
// 非临时端口范围 [qaPortRangeStart, qaPortRangeEnd] = [20000, 29999]（低于 Linux 默认临时范围
// 32768–60999、Windows/macOS 默认 49152–65535，且避开 443/8443 等常见服务端口）内，以随机起点
// 顺序探测；每个候选都真实 bind 127.0.0.1:<port> 验证当前空闲（因此已被 wildcard/本地 socket
// 占用的候选会被跳过），不保留占位套接字。reserveUDPAddr 也使用同一范围，避免服务端重启期间
// 监听端口被新 QUIC socket 抢占。
//
// 设计（按测试作用域隔离、不长期占位）：
//   - 作用域键为顶层测试名（t.Name() 去掉 "/" 起的子测试后缀）。同一顶层测试的父测试与全部
//     子测试共享同一个已用端口集合；TCP 与 UDP 共用同一个数值集合（比“各协议内唯一”更强）。
//   - 每次分配用真实内核探针在非临时夹具范围内取候选端口，显式 bind 127.0.0.1:<port> 成功后
//     立即 Close（不保留任何监听或占位套接字，因此不会妨碍真实 relay/客户端在 127.77.x.y 等
//     地址上绑定同名端口；被其它进程/wildcard socket 占用的候选会被探针自动跳过）。
//     候选若已被本作用域使用或命中调用方排除列表，则丢弃并重试；取得未用端口后立即登记并返回。
//     重试有上限 qaPortAllocMaxAttempts，耗尽时返回明确错误（free* 包装为 t.Fatalf），绝不静默返回重复端口。
//   - 每个参与分配的 *testing.T 只登记一次 t.Cleanup：清理时把该 t 从作用域引用中移除，
//     引用归零才删除作用域条目。父测试的清理在全部子测试结束后才执行，因此父测试与兄弟子测试
//     顺序执行期间集合保持完整；-count=N 的每次重复都是新的 *testing.T，测试结束后条目即释放。
//   - 探针通过字段注入：生产路径用真实内核非临时范围探针；回归测试用确定性的“立即复用恶劣内核”
//     证明唯一性不依赖操作系统偶然不复用，并验证排除列表、并发分配、子测试共享、清理释放、
//     wildcard 占用候选跳过与非临时范围约束。

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	qaPortTCP = "tcp"
	qaPortUDP = "udp"

	// qaPortRangeStart/qaPortRangeEnd 是真实夹具探针独占的候选端口范围（闭区间）：低于 Linux 默认
	// 临时端口范围起点 32768 与 Windows/macOS 默认起点 49152，避免与 OS 自动绑定的 wildcard
	// 临时端口（QUIC 客户端/服务端 UDP socket 等）互相抢占；20000–29999 也避开 443/8443 等常见服务端口。
	qaPortRangeStart = 20000
	qaPortRangeEnd   = 29999

	// qaPortAllocMaxAttempts 是单次端口分配能容忍的最大候选重试次数。正常夹具端口范围内已用
	// 集合只有个位数，实际重试 0~1 次；上限用于在探针持续返回已用端口（或端口池耗尽）时快速、
	// 明确地失败，而不是无限循环。
	qaPortAllocMaxAttempts = 1024
)

// qaPortScope 是一个顶层测试（含其子测试）的已用端口集合；users 由 qaPortAllocator.mu 保护，
// used 由本结构体的 mu 保护。
type qaPortScope struct {
	mu    sync.Mutex
	used  map[int]string
	users map[*testing.T]struct{}
}

// qaPortAllocator 按测试作用域分配互不重复的 TCP/UDP 端口。probe 返回一个刚 bind-close 的候选端口；
// 只有测试代码构造新实例时才替换 probe（默认是 qaNonEphemeralProbe）。
type qaPortAllocator struct {
	mu     sync.Mutex
	scopes map[string]*qaPortScope
	probe  func(protocol string) (int, error)
}

func newQAPortAllocator(probe func(protocol string) (int, error)) *qaPortAllocator {
	return &qaPortAllocator{scopes: make(map[string]*qaPortScope), probe: probe}
}

// qaTestPorts 是 tests 包全部夹具共用的进程级分配器；freeTCPPort/freeUDPPort/freeUDPPortNotIn/
// reserveUDPAddr 都经它分配。真实探针只在非临时夹具范围 [20000, 29999] 内取候选。
var qaTestPorts = newQAPortAllocator(newQANonEphemeralProbe(qaPortRangeStart, qaPortRangeEnd).probe)

// qaNonEphemeralProbe 是真实内核探针：在调用方给定的非临时闭区间 [start, end] 内，以随机起点
// 顺序轮转候选（原子计数器在全进程 TCP/UDP 间共享，避免同一时刻两个协议拿到同一候选）；每个候选
// 通过 qaProbeLoopbackBind 在 127.0.0.1:<port> 上真实 bind-close 验证当前空闲，已被其他进程或
// wildcard socket 占用的候选直接跳过。不保留任何套接字。
type qaNonEphemeralProbe struct {
	start int
	size  int
	next  atomic.Uint64
}

func newQANonEphemeralProbe(start, end int) *qaNonEphemeralProbe {
	if end < start || start < 1 || end > 65535 {
		panic(fmt.Sprintf("invalid non-ephemeral probe range [%d, %d]", start, end))
	}
	seed := uint64(time.Now().UnixNano()) ^ (uint64(os.Getpid()) << 32)
	p := &qaNonEphemeralProbe{start: start, size: end - start + 1}
	p.next.Store(seed)
	return p
}

func (p *qaNonEphemeralProbe) probe(protocol string) (int, error) {
	if protocol != qaPortTCP && protocol != qaPortUDP {
		return 0, fmt.Errorf("unsupported port protocol %q", protocol)
	}
	for i := 0; i < p.size; i++ {
		off := int((p.next.Add(1) - 1) % uint64(p.size))
		port := p.start + off
		if err := qaProbeLoopbackBind(protocol, port); err == nil {
			return port, nil
		}
	}
	return 0, fmt.Errorf("no free %s port in non-ephemeral fixture range [%d, %d]", protocol, p.start, p.start+p.size-1)
}

// qaProbeLoopbackBind 在 127.0.0.1:<port> 上按协议真实 bind 后立即关闭，验证该候选当前可用。
// 由于 bind 目标是特定地址 127.0.0.1，任何持有 0.0.0.0:<port> 或 127.0.0.1:<port> 的 socket 都会
// 让该探测失败并被跳过（Linux/Windows 均如此）；不保留占位，故之后 relay 在 127.77.x.y:<port>
// 上的绑定不受影响。
func qaProbeLoopbackBind(protocol string, port int) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	switch protocol {
	case qaPortTCP:
		ln, err := net.Listen("tcp4", addr)
		if err != nil {
			return err
		}
		if err := ln.Close(); err != nil {
			return fmt.Errorf("close tcp probe: %w", err)
		}
		return nil
	case qaPortUDP:
		pc, err := net.ListenPacket("udp4", addr)
		if err != nil {
			return err
		}
		if err := pc.Close(); err != nil {
			return fmt.Errorf("close udp probe: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("unsupported port protocol %q", protocol)
	}
}

// qaPortScopeKey 把测试名映射到顶层测试作用域：子测试名形如 "<顶层测试>/<子测试>"，取第一段；
// 顶层测试名本身不含 "/"，原样返回。
func qaPortScopeKey(testName string) string {
	if i := strings.IndexByte(testName, '/'); i >= 0 {
		return testName[:i]
	}
	return testName
}

// alloc 在测试 t 的作用域内分配一个当前未被使用且未被 exclude 排除的端口，返回前关闭探测套接字。
// exclude 中的合法端口同时登记为已占用，后续分配（不再传 exclude）也不会再返回它们。
func (a *qaPortAllocator) alloc(t *testing.T, protocol string, exclude []int, purpose string) (int, error) {
	if a == nil || a.probe == nil {
		return 0, fmt.Errorf("qa port allocator is not initialized")
	}
	if t == nil {
		return 0, fmt.Errorf("qa port allocator requires a *testing.T test scope")
	}
	key := qaPortScopeKey(t.Name())
	a.mu.Lock()
	scope := a.scopes[key]
	if scope == nil {
		scope = &qaPortScope{used: make(map[int]string), users: make(map[*testing.T]struct{})}
		a.scopes[key] = scope
	}
	if _, joined := scope.users[t]; !joined {
		scope.users[t] = struct{}{}
		t.Cleanup(func() { a.release(key, t) })
	}
	a.mu.Unlock()

	excluded := make(map[int]bool, len(exclude))
	for _, e := range exclude {
		excluded[e] = true
	}
	scope.mu.Lock()
	for _, e := range exclude {
		if e >= 1 && e <= 65535 {
			if _, taken := scope.used[e]; !taken {
				scope.used[e] = protocol + "/excluded-by-caller"
			}
		}
	}
	scope.mu.Unlock()

	usedCount := 0
	repeated := make([]int, 0, 8)
	for attempt := 1; attempt <= qaPortAllocMaxAttempts; attempt++ {
		port, err := a.probe(protocol)
		if err != nil {
			return 0, fmt.Errorf("probe free %s port (attempt %d): %w", protocol, attempt, err)
		}
		if port < 1 || port > 65535 {
			return 0, fmt.Errorf("probe returned out-of-range %s port %d", protocol, port)
		}
		scope.mu.Lock()
		_, taken := scope.used[port]
		if !taken && !excluded[port] {
			scope.used[port] = protocol + "/" + purpose
			scope.mu.Unlock()
			return port, nil
		}
		usedCount = len(scope.used)
		scope.mu.Unlock()
		if len(repeated) < 8 {
			repeated = append(repeated, port)
		}
	}
	return 0, fmt.Errorf("could not allocate an unused %s port for %q after %d attempts (%d ports already in this test scope; first repeatedly offered candidates: %v)",
		protocol, purpose, qaPortAllocMaxAttempts, usedCount, repeated)
}

// release 在某个 *testing.T 清理时移除其引用；最后一个引用离开后删除作用域条目。
func (a *qaPortAllocator) release(key string, t *testing.T) {
	a.mu.Lock()
	defer a.mu.Unlock()
	scope := a.scopes[key]
	if scope == nil {
		return
	}
	delete(scope.users, t)
	if len(scope.users) == 0 {
		delete(a.scopes, key)
	}
}

// liveScopeCount 返回当前存活的作用域条目数（仅供回归测试观察清理行为）。
func (a *qaPortAllocator) liveScopeCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.scopes)
}

// qaRecyclingKernel 是确定性的“立即复用”恶劣内核探针：每次新候选会连续返回两次
// （第二次即模拟内核把刚 Close 的端口原样再分配），并在有限的端口池内轮转。
// 旧式“bind-close 后直接采用”的写法在它面前必然重名；分配器必须跳过已用候选，池耗尽后明确失败。
type qaRecyclingKernel struct {
	mu     sync.Mutex
	pool   []int
	cursor int
	last   int
	calls  int
}

func newQARecyclingKernel(base, size int) *qaRecyclingKernel {
	pool := make([]int, 0, size)
	for i := 0; i < size; i++ {
		pool = append(pool, base+i)
	}
	return &qaRecyclingKernel{pool: pool}
}

func (k *qaRecyclingKernel) probe(protocol string) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls++
	if k.calls%2 == 0 && k.last != 0 {
		return k.last, nil // 刚释放的候选被立即复用
	}
	p := k.pool[k.cursor%len(k.pool)]
	k.cursor++
	k.last = p
	return p, nil
}

func (k *qaRecyclingKernel) callCount() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls
}

// qaAddrPort 解析并校验夹具地址 127.0.0.1:<port>，返回端口。
func qaAddrPort(t *testing.T, addr string) int {
	t.Helper()
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split fixture address %q: %v", addr, err)
	}
	if host != "127.0.0.1" {
		t.Fatalf("fixture address host = %q, want 127.0.0.1", host)
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p < 1 || p > 65535 {
		t.Fatalf("fixture address port = %q (err=%v)", portStr, err)
	}
	return p
}

// TestPortAllocatorRealSockets 用真实内核套接字在同一测试内连续分配大量 TCP 与 UDP 端口：
// 唯一性由分配器的已用集合保证，不依赖操作系统“通常不会立刻复用”的偶然性；这里同时断言
// 返回端口在返回后立即可被真实 TCP/UDP 套接字重新绑定，即分配器没有保留占位套接字。
func TestPortAllocatorRealSockets(t *testing.T) {
	const perProtocol = 512
	owner := make(map[int]string, 2*perProtocol+8)
	claim := func(p int, what string) {
		t.Helper()
		if p < qaPortRangeStart || p > qaPortRangeEnd {
			t.Fatalf("%s returned port %d outside the non-ephemeral fixture range [%d, %d]", what, p, qaPortRangeStart, qaPortRangeEnd)
		}
		if prev, dup := owner[p]; dup {
			t.Fatalf("%s returned port %d already allocated in this test by %s (per-test uniqueness violated)", what, p, prev)
		}
		owner[p] = what
	}
	rebindTCP := func(p int) {
		t.Helper()
		ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			t.Fatalf("TCP port %d returned by allocator is not bindable: %v", p, err)
		}
		if err := ln.Close(); err != nil {
			t.Fatalf("close verification TCP listener on %d: %v", p, err)
		}
	}
	rebindUDP := func(p int) {
		t.Helper()
		pc, err := net.ListenPacket("udp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			t.Fatalf("UDP port %d returned by allocator is not bindable: %v", p, err)
		}
		if err := pc.Close(); err != nil {
			t.Fatalf("close verification UDP socket on %d: %v", p, err)
		}
	}

	tcpPorts := make([]int, 0, perProtocol)
	for i := 0; i < perProtocol; i++ {
		p := freeTCPPort(t)
		claim(p, fmt.Sprintf("freeTCPPort#%d", i))
		tcpPorts = append(tcpPorts, p)
	}
	udpPorts := make([]int, 0, perProtocol)
	for i := 0; i < perProtocol; i++ {
		p := freeUDPPort(t)
		claim(p, fmt.Sprintf("freeUDPPort#%d", i))
		udpPorts = append(udpPorts, p)
	}
	// 连续复合表达式（LN-R023-01 的触发形态）与 freeUDPPortNotIn：全部必须互不重复。
	a, b, c := freeTCPPort(t), freeUDPPort(t), freeTCPPort(t)
	claim(a, "composite/freeTCPPort#1")
	claim(b, "composite/freeUDPPort#2")
	claim(c, "composite/freeTCPPort#3")
	d := freeUDPPortNotIn(t, a, b, c)
	claim(d, "freeUDPPortNotIn")
	if len(owner) != 2*perProtocol+4 {
		t.Fatalf("unique ports = %d, want %d", len(owner), 2*perProtocol+4)
	}
	// 不长期占位：每个返回端口此刻都能在 127.0.0.1 上按各自协议重新绑定，验证后立即释放。
	for _, p := range tcpPorts {
		rebindTCP(p)
	}
	for _, p := range udpPorts {
		rebindUDP(p)
	}
	for _, p := range []int{a, c} {
		rebindTCP(p)
	}
	for _, p := range []int{b, d} {
		rebindUDP(p)
	}
}

// TestPortAllocatorProbeSkipsBusyCandidates 验证真实探针的行为：
//   - 候选在 127.0.0.1:<port> 上已被占用时，探针必须跳过它（Linux/Windows 同地址绑定均互斥）；
//   - 在强制 wildcard 与特定地址互斥的内核（Linux，本机 WSL2 实测）上，0.0.0.0:<port> 被占用同样会被跳过；
//     Windows 实测允许 wildcard 与 127.0.0.1/127.77.54.1 特定地址同时绑定，因此在 Windows 上该子断言会
//     明确记录“本内核不强制 wildcard 互斥”并跳过，不伪装成已验证；
//   - 全部候选均被占用时明确报错，绝不把被占端口当成空闲返回。
//
// 这是 LN-R023-02 的测试侧规避：旧探针从 OS 临时范围取端口，Linux 上 QUIC 客户端/服务端 wildcard socket
// 自动绑定临时端口时可能抢占刚释放的外部端口，导致 127.77.x.y:<port> 回环监听持续 bind 失败。
func TestPortAllocatorProbeSkipsBusyCandidates(t *testing.T) {
	const blockSize = 4
	// findFreeBlock 在非临时夹具范围内寻找一段连续的空闲 TCP 候选块（真实 bind 后立即关闭）。
	findFreeBlock := func(host string) int {
		t.Helper()
		for cand := qaPortRangeStart; cand+blockSize-1 <= qaPortRangeEnd; cand += blockSize {
			free := true
			for p := cand; p < cand+blockSize; p++ {
				ln, err := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(p)))
				if err != nil {
					free = false
					break
				}
				_ = ln.Close()
			}
			if free {
				return cand
			}
		}
		return 0
	}

	// 第一部分（跨平台）：3/4 个候选被同地址 127.0.0.1 监听占用，探针只能返回剩余那个空闲候选；全部被占则报错。
	specificBase := findFreeBlock("127.0.0.1")
	if specificBase == 0 {
		t.Skip("no free 4-port block on 127.0.0.1 available in fixture range for busy-candidate probe test")
	}
	freePort := specificBase + 2
	var specificHolders []net.Listener
	t.Cleanup(func() {
		for _, h := range specificHolders {
			_ = h.Close()
		}
	})
	for p := specificBase; p < specificBase+blockSize; p++ {
		if p == freePort {
			continue
		}
		ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			t.Fatalf("hold TCP 127.0.0.1:%d: %v", p, err)
		}
		specificHolders = append(specificHolders, ln)
	}
	specificProbe := newQANonEphemeralProbe(specificBase, specificBase+blockSize-1)
	for i := 0; i < 12; i++ {
		p, err := specificProbe.probe(qaPortTCP)
		if err != nil {
			t.Fatalf("probe call #%d in block [%d,%d] with 3 busy candidates: %v", i, specificBase, specificBase+blockSize-1, err)
		}
		if p != freePort {
			t.Fatalf("probe call #%d returned %d, want the only free candidate %d (busy candidates must be skipped)", i, p, freePort)
		}
	}
	lastSpecific, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort)))
	if err != nil {
		t.Fatalf("hold last busy candidate 127.0.0.1:%d: %v", freePort, err)
	}
	specificHolders = append(specificHolders, lastSpecific)
	if p, err := specificProbe.probe(qaPortTCP); err == nil {
		t.Fatalf("probe returned busy port %d as free", p)
	}
	for _, h := range specificHolders {
		_ = h.Close()
	}
	specificHolders = nil

	// 第二部分（内核强制 wildcard 互斥时生效，如 Linux）：3/4 个候选被 0.0.0.0 占用，探针必须跳过并只返回空闲候选。
	wildBase := findFreeBlock("0.0.0.0")
	if wildBase == 0 {
		t.Log("no free 4-port wildcard block available in fixture range; wildcard-holder sub-assertion skipped")
		return
	}
	var wildHolders []net.Listener
	t.Cleanup(func() {
		for _, h := range wildHolders {
			_ = h.Close()
		}
	})
	wildFree := wildBase + 2
	for p := wildBase; p < wildBase+blockSize; p++ {
		if p == wildFree {
			continue
		}
		ln, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", strconv.Itoa(p)))
		if err != nil {
			t.Fatalf("hold wildcard TCP 0.0.0.0:%d: %v", p, err)
		}
		wildHolders = append(wildHolders, ln)
	}
	conflictCheck, conflictErr := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(wildBase)))
	if conflictErr == nil {
		_ = conflictCheck.Close()
		t.Logf("OS allows a specific 127.0.0.1 bind while wildcard 0.0.0.0:%d is held (observed on Windows); wildcard-vs-specific conflict is not enforced on this kernel, wildcard-holder sub-assertion skipped", wildBase)
		return
	}
	wildProbe := newQANonEphemeralProbe(wildBase, wildBase+blockSize-1)
	for i := 0; i < 12; i++ {
		p, err := wildProbe.probe(qaPortTCP)
		if err != nil {
			t.Fatalf("wildcard probe call #%d in block [%d,%d]: %v", i, wildBase, wildBase+blockSize-1, err)
		}
		if p != wildFree {
			t.Fatalf("wildcard probe call #%d returned %d, want the only free candidate %d (wildcard-held candidates must be skipped on this kernel)", i, p, wildFree)
		}
	}
	lastWild, err := net.Listen("tcp4", net.JoinHostPort("0.0.0.0", strconv.Itoa(wildFree)))
	if err != nil {
		t.Fatalf("hold last wildcard candidate 0.0.0.0:%d: %v", wildFree, err)
	}
	wildHolders = append(wildHolders, lastWild)
	if p, err := wildProbe.probe(qaPortTCP); err == nil {
		t.Fatalf("wildcard probe returned occupied port %d as free", p)
	}
}

// TestPortAllocatorSimulatedRecyclingKernel 用确定性的“立即复用”恶劣内核证明修复不依赖 OS 偶然性：
// 对照的旧策略会拿到重复端口；新分配器在端口池内全部唯一、池耗尽后明确失败并报告重试上限。
func TestPortAllocatorSimulatedRecyclingKernel(t *testing.T) {
	// 对照组：旧策略等价物——直接采用探针返回值。
	control := newQARecyclingKernel(43000, 8)
	naive := make([]int, 0, 8)
	for i := 0; i < 8; i++ {
		p, err := control.probe(qaPortTCP)
		if err != nil {
			t.Fatalf("control probe: %v", err)
		}
		naive = append(naive, p)
	}
	seenNaive := make(map[int]bool, len(naive))
	dups := 0
	for _, p := range naive {
		if seenNaive[p] {
			dups++
		}
		seenNaive[p] = true
	}
	if dups == 0 {
		t.Fatalf("control fixture failed to reproduce immediate port reuse: naive sequence %v", naive)
	}

	// 新分配器：同一测试内 TCP 与 UDP 共用数值集合；每个池内端口最多被分配一次。
	const poolSize = 64
	kernel := newQARecyclingKernel(43000, poolSize)
	alloc := newQAPortAllocator(kernel.probe)
	seen := make(map[int]bool, poolSize)
	for i := 0; i < poolSize; i++ {
		protocol := qaPortTCP
		if i%3 == 1 {
			protocol = qaPortUDP
		}
		p, err := alloc.alloc(t, protocol, nil, "simulated-reuse")
		if err != nil {
			t.Fatalf("alloc #%d (%s): %v", i, protocol, err)
		}
		if seen[p] {
			t.Fatalf("allocator returned duplicate port %d despite immediate-reuse kernel (allocation #%d)", p, i)
		}
		seen[p] = true
	}
	if len(seen) != poolSize {
		t.Fatalf("distinct allocated ports = %d, want %d", len(seen), poolSize)
	}
	if probes := kernel.callCount(); probes <= poolSize {
		t.Fatalf("successful allocations consumed only %d probes for %d ports; immediately reused candidates were not retried", probes, poolSize)
	}

	// 端口池耗尽：必须报错而不是返回重复端口；错误需说明重试上限。
	before := kernel.callCount()
	p, err := alloc.alloc(t, qaPortTCP, nil, "exhausted-pool")
	if err == nil {
		t.Fatalf("exhausted adversarial pool unexpectedly yielded port %d", p)
	}
	if p != 0 {
		t.Fatalf("failed allocation returned port %d, want 0", p)
	}
	if want := fmt.Sprintf("after %d attempts", qaPortAllocMaxAttempts); !strings.Contains(err.Error(), want) {
		t.Fatalf("exhaustion error does not report %q: %v", want, err)
	}
	if got := kernel.callCount() - before; got != qaPortAllocMaxAttempts {
		t.Fatalf("exhausted allocation made %d probes, want %d (retry bound)", got, qaPortAllocMaxAttempts)
	}

	// 探针错误/协议错误必须原样（带上下文）上抛，而不是吞掉后返回 0 端口。
	if p, err := qaTestPorts.probe("sctp"); err == nil || p != 0 {
		t.Fatalf("real probe accepted unsupported protocol: port=%d err=%v", p, err)
	}
	broken := newQAPortAllocator(func(string) (int, error) { return 0, fmt.Errorf("synthetic probe failure") })
	if _, err := broken.alloc(t, qaPortTCP, nil, "probe-error"); err == nil || !strings.Contains(err.Error(), "synthetic probe failure") {
		t.Fatalf("probe error was not propagated: %v", err)
	}
}

// TestPortAllocatorExclusionAndCleanup 用脚本化探针验证：freeUDPPortNotIn 的 used 排除项既不会被
// 本次分配选中，也会登记为已占用；作用域条目在其最后一个 *testing.T 清理后被删除（不跨 -count 累积）。
func TestPortAllocatorExclusionAndCleanup(t *testing.T) {
	// 脚本：42001、42002（排除项）、42003、42002（已登记的排除项再次出现）、42004。
	script := []int{42001, 42002, 42003, 42002, 42004}
	next := 0
	scripted := newQAPortAllocator(func(protocol string) (int, error) {
		if next >= len(script) {
			return 0, fmt.Errorf("scripted probe exhausted at call %d", next+1)
		}
		p := script[next]
		next++
		return p, nil
	})
	t.Run("exclusion_skips_and_remembers", func(st *testing.T) {
		p1, err := scripted.alloc(st, qaPortUDP, []int{42001, 42002}, "freeUDPPortNotIn")
		if err != nil || p1 != 42003 {
			st.Fatalf("excluded alloc = (%d, %v), want (42003, nil)", p1, err)
		}
		// 两次排除都发生在登记之前：排除项也必须被记住，后续探测再次给出 42002 时不能采用。
		p2, err := scripted.alloc(st, qaPortUDP, nil, "follow-up")
		if err != nil || p2 != 42004 {
			st.Fatalf("follow-up alloc = (%d, %v), want (42004, nil)", p2, err)
		}
		if next != 5 {
			st.Fatalf("scripted probe consumed %d candidates, want 5", next)
		}
		if n := scripted.liveScopeCount(); n != 1 {
			st.Fatalf("live scopes during subtest = %d, want 1", n)
		}
	})
	if n := scripted.liveScopeCount(); n != 0 {
		t.Fatalf("live scopes after subtest cleanup = %d, want 0 (scope entry leaked)", n)
	}

	// 最坏情况：内核每次都把同一端口再分配出来。第一次成功登记，第二次必须重试到上限后失败，
	// 且该作用域仅由这个子测试持有——子测试清理后条目必须消失。
	constant := newQAPortAllocator(func(protocol string) (int, error) { return 44001, nil })
	t.Run("constant_reuse_fails_closed_and_cleans_up", func(st *testing.T) {
		p1, err := constant.alloc(st, qaPortTCP, nil, "first")
		if err != nil || p1 != 44001 {
			st.Fatalf("first alloc = (%d, %v), want (44001, nil)", p1, err)
		}
		p2, err := constant.alloc(st, qaPortTCP, nil, "second")
		if err == nil {
			st.Fatalf("constant-reuse kernel yielded duplicate port %d", p2)
		}
		if p2 != 0 {
			st.Fatalf("failed allocation port = %d, want 0", p2)
		}
		if want := fmt.Sprintf("after %d attempts", qaPortAllocMaxAttempts); !strings.Contains(err.Error(), want) {
			st.Fatalf("error does not report %q: %v", want, err)
		}
		if n := constant.liveScopeCount(); n != 1 {
			st.Fatalf("live scopes during subtest = %d, want 1", n)
		}
	})
	if n := constant.liveScopeCount(); n != 0 {
		t.Fatalf("live scopes after subtest cleanup = %d, want 0 (scope entry leaked)", n)
	}
}

// TestPortAllocatorSubtestScopeShared 用确定性的立即复用探针验证父测试与子测试共享同一作用域：
// 子测试能看到父测试已分配的端口，子测试清理不会丢掉集合，兄弟子测试仍能看到父测试与前一子测试的端口。
func TestPortAllocatorSubtestScopeShared(t *testing.T) {
	kernel := newQARecyclingKernel(45000, 8)
	alloc := newQAPortAllocator(kernel.probe)
	seen := make(map[int]string, 8)
	use := func(st *testing.T, purpose string) int {
		st.Helper()
		p, err := alloc.alloc(st, qaPortTCP, nil, purpose)
		if err != nil {
			st.Fatalf("%s alloc: %v", purpose, err)
		}
		if prev, dup := seen[p]; dup {
			st.Fatalf("%s port %d duplicates %s allocation; allocations in one top-level test tree must be unique", purpose, p, prev)
		}
		seen[p] = purpose
		return p
	}
	parentPort := use(t, "parent")
	if n := alloc.liveScopeCount(); n != 1 {
		t.Fatalf("live scopes after parent allocation = %d, want 1", n)
	}
	t.Run("child_sees_parent_allocations", func(st *testing.T) {
		if p := use(st, "child"); p == parentPort {
			st.Fatalf("child reused parent port %d", p)
		}
	})
	// 子测试清理只移除子测试自己的引用；父测试仍存活，集合（含 child 的端口）必须保留。
	afterChild := use(t, "parent-after-child")
	if afterChild == parentPort {
		t.Fatalf("parent-after-child reused parent port %d", afterChild)
	}
	t.Run("sibling_sees_all_prior_allocations", func(st *testing.T) {
		use(st, "sibling")
	})
	if len(seen) != 4 {
		t.Fatalf("distinct ports across parent/children = %d, want 4 (%v)", len(seen), seen)
	}
	// 两个子测试都已清理，作用域只剩父测试一个引用。
	alloc.mu.Lock()
	scope := alloc.scopes[qaPortScopeKey(t.Name())]
	users, usedPorts := 0, 0
	if scope != nil {
		scope.mu.Lock()
		usedPorts = len(scope.used)
		scope.mu.Unlock()
		users = len(scope.users)
	}
	alloc.mu.Unlock()
	if users != 1 {
		t.Fatalf("scope users after child cleanups = %d, want 1 (parent only)", users)
	}
	if usedPorts != 4 {
		t.Fatalf("scope used ports = %d, want 4", usedPorts)
	}
}

// TestPortAllocatorConcurrent 验证同一测试内多个 goroutine 并发调用分配器时端口仍互不重复，
// 且并发探测不会遗留占位套接字（结束后每个端口都可立即重新绑定）。
func TestPortAllocatorConcurrent(t *testing.T) {
	const workers, perWorker = 32, 8
	type allocResult struct {
		port int
		err  error
	}
	results := make(chan allocResult, workers*perWorker)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				p, err := qaTestPorts.alloc(t, qaPortTCP, nil, fmt.Sprintf("concurrent-worker-%d", worker))
				results <- allocResult{port: p, err: err}
			}
		}(w)
	}
	wg.Wait()
	close(results)
	seen := make(map[int]string, workers*perWorker)
	for r := range results {
		if r.err != nil {
			t.Fatalf("concurrent alloc: %v", r.err)
		}
		if prev, dup := seen[r.port]; dup {
			t.Fatalf("port %d handed to concurrent allocators in one test (already held by %s)", r.port, prev)
		}
		seen[r.port] = "concurrent"
	}
	if len(seen) != workers*perWorker {
		t.Fatalf("concurrent unique ports = %d, want %d", len(seen), workers*perWorker)
	}
	for p := range seen {
		ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			t.Fatalf("concurrently allocated TCP port %d is not bindable after allocation: %v", p, err)
		}
		if err := ln.Close(); err != nil {
			t.Fatalf("close verification TCP listener on %d: %v", p, err)
		}
	}
}

// TestPortAllocatorReserveRelayListen 验证 reserveUDPAddr 同样经分配器按测试作用域登记并使用非临时夹具范围：
// 同测试内多次预留互不相同，真实服务端可用分配出的监听地址启动，登记后的端口不会再被 free* 返回。
func TestPortAllocatorReserveRelayListen(t *testing.T) {
	addr1 := reserveUDPAddr(t)
	addr2 := reserveUDPAddr(t)
	p1 := qaAddrPort(t, addr1)
	p2 := qaAddrPort(t, addr2)
	if p1 == p2 {
		t.Fatalf("reserveUDPAddr returned duplicate port %d within one test (%s, %s)", p1, addr1, addr2)
	}
	env := newQAEnv(t, nil)
	listenPort := qaAddrPort(t, env.cfg.Listen)
	if listenPort == p1 || listenPort == p2 {
		t.Fatalf("relay listen port %d reuses a port reserved in the same test (%d, %d)", listenPort, p1, p2)
	}
	udpExt := freeUDPPort(t)
	tcpExt := freeTCPPort(t)
	for _, p := range []int{udpExt, tcpExt} {
		if p == listenPort || p == p1 || p == p2 {
			t.Fatalf("free* returned %d which is already registered in this test (relay listen=%d reserved=%d,%d)", p, listenPort, p1, p2)
		}
	}
	for _, p := range []int{p1, p2, listenPort, udpExt, tcpExt} {
		if p < qaPortRangeStart || p > qaPortRangeEnd {
			t.Fatalf("fixture allocated port %d outside the non-ephemeral fixture range [%d, %d]", p, qaPortRangeStart, qaPortRangeEnd)
		}
	}
}
