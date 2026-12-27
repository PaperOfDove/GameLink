package client

// 客户端测试夹具端口分配器（v0.2.6，LN-R025-01；移植 tests/qa_port_allocator_test.go 已验证的 qaTestPorts 方案）
//
// 背景：旧 freePort 在 127.0.0.1:0 上 bind 后立即 Close 返回 OS 临时端口，不做任何去重。
// 外部 v0.2.5 Linux 复测 A3.1 第 2 轮中，TestMultiOwnerTCPAndUDP 连续取端口时 OS 把刚释放的 40555
// 再次分配给同一测试的另一条隧道；服务端按 (协议, 外部端口) 唯一规则正确返回 PORT_CONFLICT。
// “bind-close 后再 bind 通常不同”不构成保证。
//
// 方案与 tests/ 的 qaTestPorts 一致（仅测试代码，不进入产品路径）：
//   - 作用域键为顶层测试名（t.Name() 去掉 "/" 起的子测试后缀）；同一顶层测试的父测试与全部子测试共享
//     同一个已用端口集合，TCP 与 UDP 共用同一个数值集合（比“各协议内唯一”更强）。
//   - 每个参与分配的 *testing.T 只登记一次 t.Cleanup，清理时移除该引用，引用归零才删除作用域条目；
//     -count=N 的每次重复都是新的 *testing.T，测试结束后条目释放（不跨重复累积）。未做 t.Parallel。
//   - 每次分配用真实内核探针在非临时夹具范围 [clientPortRangeStart, clientPortRangeEnd] = [20000, 29999]
//     内取候选（随机起点顺序轮转，低于 Linux 默认临时端口起点 32768 与 Windows/macOS 默认起点 49152，
//     避开 OS 自动绑定的 wildcard 临时端口与 443/8443 等常见服务端口）；候选通过真实 bind
//     127.0.0.1:<port> 成功后立即 Close（不保留占位套接字），已被其它 socket/wildcard 占用的候选由
//     探针自动跳过。候选已被本作用域使用或命中排除列表则丢弃重试；重试上限
//     clientPortAllocMaxAttempts=1024，耗尽时明确报错（freePort 包装为 t.Fatalf），绝不静默返回重复端口。
//   - 探针通过字段注入：生产夹具用真实内核非临时范围探针；回归测试用确定性的“立即复用恶劣内核”证明
//     唯一性不依赖操作系统偶然不复用，并验证排除列表、父子作用域、并发分配、清理释放、忙/wildcard 跳过、
//     范围边界与耗尽失败。
//
// 本地回显 startTCPEcho/startUDPEcho 的 127.0.0.1:0 动态端口保留：其监听套接字在服务存活期间持续占位，
// 不与夹具范围重叠，也不会在测试内被重复分配后立即释放。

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
	clientPortTCP = "tcp"
	clientPortUDP = "udp"

	// clientPortRangeStart/clientPortRangeEnd 是真实夹具探针独占的候选端口闭区间。
	clientPortRangeStart = 20000
	clientPortRangeEnd   = 29999

	// clientPortAllocMaxAttempts 是单次端口分配能容忍的最大候选重试次数；持续返回已用端口或端口池耗尽时
	// 在有限步内明确失败，而不是无限循环。
	clientPortAllocMaxAttempts = 1024
)

// clientPortScope 是一个顶层测试（含其子测试）的已用端口集合；users 由 clientPortAllocator.mu 保护，
// used 由本结构体的 mu 保护。
type clientPortScope struct {
	mu    sync.Mutex
	used  map[int]string
	users map[*testing.T]struct{}
}

// clientPortAllocator 按测试作用域分配互不重复的 TCP/UDP 端口。probe 返回一个刚 bind-close 的候选端口；
// 只有测试代码构造新实例时才替换 probe（默认是 clientNonEphemeralProbe）。
type clientPortAllocator struct {
	mu     sync.Mutex
	scopes map[string]*clientPortScope
	probe  func(protocol string) (int, error)
}

func newClientPortAllocator(probe func(protocol string) (int, error)) *clientPortAllocator {
	return &clientPortAllocator{scopes: make(map[string]*clientPortScope), probe: probe}
}

// clientTestPorts 是 client 包全部夹具共用的进程级分配器：freePort（全部调用点）与测试服务端监听端口
// （newTestServerWithOptions）都经它分配。真实探针只在非临时夹具范围 [20000, 29999] 内取候选。
var clientTestPorts = newClientPortAllocator(newClientNonEphemeralProbe(clientPortRangeStart, clientPortRangeEnd).probe)

// reserveClientTestListenPort 为进程内测试服务端预留监听端口（UDP）：经同一分配器在非临时夹具范围内
// 按当前测试作用域取得并登记，与 freePort 分配的隧道外部/本地端口互不重复；不保留占位套接字，
// 调用方（newTestServerWithOptions）须立即以该端口启动真实服务端，restart 沿用同一 cfg.Listen。
func reserveClientTestListenPort(t *testing.T) int {
	t.Helper()
	p, err := clientTestPorts.alloc(t, clientPortUDP, nil, "testServer listen")
	if err != nil {
		t.Fatalf("reserve test server listen port: %v", err)
	}
	return p
}

// clientNonEphemeralProbe 是真实内核探针：在给定非临时闭区间 [start, end] 内以随机起点顺序轮转候选
// （原子计数器在全进程 TCP/UDP 间共享），每个候选通过 clientProbeLoopbackBind 在 127.0.0.1:<port> 上
// 真实 bind-close 验证当前空闲，已被其它进程或 wildcard socket 占用的候选直接跳过；不保留任何套接字。
type clientNonEphemeralProbe struct {
	start int
	size  int
	next  atomic.Uint64
}

func newClientNonEphemeralProbe(start, end int) *clientNonEphemeralProbe {
	if end < start || start < 1 || end > 65535 {
		panic(fmt.Sprintf("invalid non-ephemeral client fixture probe range [%d, %d]", start, end))
	}
	seed := uint64(time.Now().UnixNano()) ^ (uint64(os.Getpid()) << 32)
	p := &clientNonEphemeralProbe{start: start, size: end - start + 1}
	p.next.Store(seed)
	return p
}

func (p *clientNonEphemeralProbe) probe(protocol string) (int, error) {
	if protocol != clientPortTCP && protocol != clientPortUDP {
		return 0, fmt.Errorf("unsupported port protocol %q", protocol)
	}
	for i := 0; i < p.size; i++ {
		off := int((p.next.Add(1) - 1) % uint64(p.size))
		port := p.start + off
		if err := clientProbeLoopbackBind(protocol, port); err == nil {
			return port, nil
		}
	}
	return 0, fmt.Errorf("no free %s port in non-ephemeral client fixture range [%d, %d]", protocol, p.start, p.start+p.size-1)
}

// clientProbeLoopbackBind 在 127.0.0.1:<port> 上按协议真实 bind 后立即关闭，验证该候选当前可用。
// 由于 bind 目标是特定地址 127.0.0.1，持有 0.0.0.0:<port> 或 127.0.0.1:<port> 的 socket 在强制
// wildcard 互斥的内核（Linux）上都会让探测失败并被跳过；不保留占位，故之后 relay 在
// 127.77.x.y:<port> 上的绑定不受影响。
func clientProbeLoopbackBind(protocol string, port int) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	switch protocol {
	case clientPortTCP:
		ln, err := net.Listen("tcp4", addr)
		if err != nil {
			return err
		}
		if err := ln.Close(); err != nil {
			return fmt.Errorf("close tcp probe: %w", err)
		}
		return nil
	case clientPortUDP:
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

// clientPortScopeKey 把测试名映射到顶层测试作用域：子测试名形如 "<顶层测试>/<子测试>"，取第一段。
func clientPortScopeKey(testName string) string {
	if i := strings.IndexByte(testName, '/'); i >= 0 {
		return testName[:i]
	}
	return testName
}

// alloc 在测试 t 的作用域内分配一个当前未被使用且未被 exclude 排除的端口，返回前关闭探测套接字。
// exclude 中的合法端口同时登记为已占用，后续分配（不再传 exclude）也不会再返回它们。
func (a *clientPortAllocator) alloc(t *testing.T, protocol string, exclude []int, purpose string) (int, error) {
	if a == nil || a.probe == nil {
		return 0, fmt.Errorf("client port allocator is not initialized")
	}
	if t == nil {
		return 0, fmt.Errorf("client port allocator requires a *testing.T test scope")
	}
	if protocol != clientPortTCP && protocol != clientPortUDP {
		return 0, fmt.Errorf("unsupported port protocol %q", protocol)
	}
	key := clientPortScopeKey(t.Name())
	a.mu.Lock()
	scope := a.scopes[key]
	if scope == nil {
		scope = &clientPortScope{used: make(map[int]string), users: make(map[*testing.T]struct{})}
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
	for attempt := 1; attempt <= clientPortAllocMaxAttempts; attempt++ {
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
		protocol, purpose, clientPortAllocMaxAttempts, usedCount, repeated)
}

// release 在某个 *testing.T 清理时移除其引用；最后一个引用离开后删除作用域条目。
func (a *clientPortAllocator) release(key string, t *testing.T) {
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
func (a *clientPortAllocator) liveScopeCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.scopes)
}

// scopeUsedCount 返回某顶层测试作用域当前登记的已用端口数（仅供回归测试观察共享/清理行为）。
func (a *clientPortAllocator) scopeUsedCount(key string) int {
	a.mu.Lock()
	scope := a.scopes[key]
	a.mu.Unlock()
	if scope == nil {
		return 0
	}
	scope.mu.Lock()
	defer scope.mu.Unlock()
	return len(scope.used)
}

// clientRecyclingKernel 是确定性的“立即复用”恶劣内核探针：每次新候选会连续返回两次
// （第二次即模拟内核把刚 Close 的端口原样再分配），并在有限端口池内轮转。
// 旧式“bind-close 后直接采用”的写法在它面前必然重名；分配器必须跳过已用候选，池耗尽后明确失败。
type clientRecyclingKernel struct {
	mu     sync.Mutex
	pool   []int
	cursor int
	last   int
	calls  int
}

func newClientRecyclingKernel(base, size int) *clientRecyclingKernel {
	pool := make([]int, 0, size)
	for i := 0; i < size; i++ {
		pool = append(pool, base+i)
	}
	return &clientRecyclingKernel{pool: pool}
}

func (k *clientRecyclingKernel) probe(protocol string) (int, error) {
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

func (k *clientRecyclingKernel) callCount() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls
}

// TestClientPortAllocatorRealSockets 用真实内核套接字在同一顶层测试内连续分配大量 TCP 与 UDP 端口
// （经全部调用点共用的 freePort）：全部必须位于非临时夹具范围、跨协议互不重复，且返回后立即可被真实
// TCP/UDP 套接字重新绑定（证明分配器没有保留占位套接字）。
func TestClientPortAllocatorRealSockets(t *testing.T) {
	const perProtocol = 512
	owner := make(map[int]string, 2*perProtocol+8)
	claim := func(p int, what string) {
		t.Helper()
		if p < clientPortRangeStart || p > clientPortRangeEnd {
			t.Fatalf("%s returned port %d outside the non-ephemeral client fixture range [%d, %d]", what, p, clientPortRangeStart, clientPortRangeEnd)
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
			t.Fatalf("TCP port %d returned by freePort is not bindable: %v", p, err)
		}
		if err := ln.Close(); err != nil {
			t.Fatalf("close verification TCP listener on %d: %v", p, err)
		}
	}
	rebindUDP := func(p int) {
		t.Helper()
		pc, err := net.ListenPacket("udp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			t.Fatalf("UDP port %d returned by freePort is not bindable: %v", p, err)
		}
		if err := pc.Close(); err != nil {
			t.Fatalf("close verification UDP socket on %d: %v", p, err)
		}
	}

	tcpPorts := make([]int, 0, perProtocol)
	for i := 0; i < perProtocol; i++ {
		p := freePort(t, "tcp")
		claim(p, fmt.Sprintf("freePort(tcp)#%d", i))
		tcpPorts = append(tcpPorts, p)
	}
	udpPorts := make([]int, 0, perProtocol)
	for i := 0; i < perProtocol; i++ {
		p := freePort(t, "udp")
		claim(p, fmt.Sprintf("freePort(udp)#%d", i))
		udpPorts = append(udpPorts, p)
	}
	// 连续复合表达式（LN-R025-01 的触发形态：同一 CreateTunnel 参数列表内多次 freePort）与 TCP/UDP 交叉：
	// 全部必须互不重复。
	a, b, c, d := freePort(t, "tcp"), freePort(t, "udp"), freePort(t, "tcp"), freePort(t, "udp")
	claim(a, "composite/tcp#1")
	claim(b, "composite/udp#2")
	claim(c, "composite/tcp#3")
	claim(d, "composite/udp#4")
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
	rebindTCP(a)
	rebindTCP(c)
	rebindUDP(b)
	rebindUDP(d)
}

// TestClientPortAllocatorProbeSkipsBusyCandidates 验证真实探针的行为：
//   - 候选在 127.0.0.1:<port> 上已被占用时，探针必须跳过它（Linux/Windows 同地址绑定均互斥）；
//   - 在强制 wildcard 与特定地址互斥的内核（Linux，本机 WSL2 实测）上，0.0.0.0:<port> 被占用同样会被跳过；
//     Windows 实测允许 wildcard 与 127.0.0.1 同时绑定，因此该子断言明确记录“本内核不强制 wildcard 互斥”并跳过；
//   - 全部候选均被占用时明确报错，绝不把被占端口当成空闲返回。
func TestClientPortAllocatorProbeSkipsBusyCandidates(t *testing.T) {
	const blockSize = 4
	findFreeBlock := func(host string) int {
		t.Helper()
		for cand := clientPortRangeStart; cand+blockSize-1 <= clientPortRangeEnd; cand += blockSize {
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
		t.Skip("no free 4-port block on 127.0.0.1 available in client fixture range for busy-candidate probe test")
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
	specificProbe := newClientNonEphemeralProbe(specificBase, specificBase+blockSize-1)
	for i := 0; i < 12; i++ {
		p, err := specificProbe.probe(clientPortTCP)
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
	if p, err := specificProbe.probe(clientPortTCP); err == nil {
		t.Fatalf("probe returned busy port %d as free", p)
	}
	for _, h := range specificHolders {
		_ = h.Close()
	}
	specificHolders = nil

	// 第二部分（内核强制 wildcard 互斥时生效，如 Linux）：3/4 个候选被 0.0.0.0 占用，探针必须跳过并只返回空闲候选。
	wildBase := findFreeBlock("0.0.0.0")
	if wildBase == 0 {
		t.Log("no free 4-port wildcard block available in client fixture range; wildcard-holder sub-assertion skipped")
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
	wildProbe := newClientNonEphemeralProbe(wildBase, wildBase+blockSize-1)
	for i := 0; i < 12; i++ {
		p, err := wildProbe.probe(clientPortTCP)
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
	if p, err := wildProbe.probe(clientPortTCP); err == nil {
		t.Fatalf("wildcard probe returned occupied port %d as free", p)
	}
}

// TestClientPortAllocatorSimulatedRecyclingKernel 用确定性的“立即复用”恶劣内核证明修复不依赖 OS 偶然性：
// 对照的旧策略会拿到重复端口；新分配器在端口池内 TCP/UDP 全部唯一、池耗尽后明确失败并报告重试上限。
func TestClientPortAllocatorSimulatedRecyclingKernel(t *testing.T) {
	// 对照组：旧策略等价物——直接采用探针返回值。
	control := newClientRecyclingKernel(43000, 8)
	naive := make([]int, 0, 8)
	for i := 0; i < 8; i++ {
		p, err := control.probe(clientPortTCP)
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
	kernel := newClientRecyclingKernel(43000, poolSize)
	alloc := newClientPortAllocator(kernel.probe)
	seen := make(map[int]bool, poolSize)
	for i := 0; i < poolSize; i++ {
		protocol := clientPortTCP
		if i%3 == 1 {
			protocol = clientPortUDP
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
	p, err := alloc.alloc(t, clientPortTCP, nil, "exhausted-pool")
	if err == nil {
		t.Fatalf("exhausted adversarial pool unexpectedly yielded port %d", p)
	}
	if p != 0 {
		t.Fatalf("failed allocation returned port %d, want 0", p)
	}
	if want := fmt.Sprintf("after %d attempts", clientPortAllocMaxAttempts); !strings.Contains(err.Error(), want) {
		t.Fatalf("exhaustion error does not report %q: %v", want, err)
	}
	if got := kernel.callCount() - before; got != clientPortAllocMaxAttempts {
		t.Fatalf("exhausted allocation made %d probes, want %d (retry bound)", got, clientPortAllocMaxAttempts)
	}

	// 探针错误/协议错误必须原样（带上下文）上抛，而不是吞掉后返回 0 端口。
	if p, err := clientTestPorts.probe("sctp"); err == nil || p != 0 {
		t.Fatalf("real probe accepted unsupported protocol: port=%d err=%v", p, err)
	}
	if _, err := alloc.alloc(t, "sctp", nil, "bad-protocol"); err == nil || !strings.Contains(err.Error(), "unsupported port protocol") {
		t.Fatalf("allocator accepted unsupported protocol: %v", err)
	}
	broken := newClientPortAllocator(func(string) (int, error) { return 0, fmt.Errorf("synthetic probe failure") })
	if _, err := broken.alloc(t, clientPortTCP, nil, "probe-error"); err == nil || !strings.Contains(err.Error(), "synthetic probe failure") {
		t.Fatalf("probe error was not propagated: %v", err)
	}
}

// TestClientPortAllocatorExclusionAndCleanup 用脚本化探针验证：排除项既不会被本次分配选中，也会登记为
// 已占用；作用域条目在其最后一个 *testing.T 清理后被删除（不跨 -count 累积）。
func TestClientPortAllocatorExclusionAndCleanup(t *testing.T) {
	// 脚本：42001、42002（排除项）、42003、42002（已登记的排除项再次出现）、42004。
	script := []int{42001, 42002, 42003, 42002, 42004}
	next := 0
	scripted := newClientPortAllocator(func(protocol string) (int, error) {
		if next >= len(script) {
			return 0, fmt.Errorf("scripted probe exhausted at call %d", next+1)
		}
		p := script[next]
		next++
		return p, nil
	})
	t.Run("exclusion_skips_and_remembers", func(st *testing.T) {
		p1, err := scripted.alloc(st, clientPortUDP, []int{42001, 42002}, "excluded")
		if err != nil || p1 != 42003 {
			st.Fatalf("excluded alloc = (%d, %v), want (42003, nil)", p1, err)
		}
		// 两次排除都发生在登记之前：排除项也必须被记住，后续探测再次给出 42002 时不能采用。
		p2, err := scripted.alloc(st, clientPortUDP, nil, "follow-up")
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
	constant := newClientPortAllocator(func(protocol string) (int, error) { return 44001, nil })
	t.Run("constant_reuse_fails_closed_and_cleans_up", func(st *testing.T) {
		p1, err := constant.alloc(st, clientPortTCP, nil, "first")
		if err != nil || p1 != 44001 {
			st.Fatalf("first alloc = (%d, %v), want (44001, nil)", p1, err)
		}
		p2, err := constant.alloc(st, clientPortTCP, nil, "second")
		if err == nil {
			st.Fatalf("constant-reuse kernel yielded duplicate port %d", p2)
		}
		if p2 != 0 {
			st.Fatalf("failed allocation port = %d, want 0", p2)
		}
		if want := fmt.Sprintf("after %d attempts", clientPortAllocMaxAttempts); !strings.Contains(err.Error(), want) {
			st.Fatalf("error does not report %q: %v", want, err)
		}
		if n := constant.liveScopeCount(); n != 1 {
			st.Fatalf("live scopes during subtest = %d, want 1", n)
		}
	})
	if n := constant.liveScopeCount(); n != 0 {
		t.Fatalf("live scopes after subtest cleanup = %d, want 0", n)
	}
}

// TestClientPortAllocatorSubtestScopeShared 用确定性的立即复用探针验证父测试与子测试共享同一作用域：
// 子测试能看到父测试已分配的端口，子测试清理不会丢掉集合，兄弟子测试仍能看到父测试与前一子测试的端口。
func TestClientPortAllocatorSubtestScopeShared(t *testing.T) {
	kernel := newClientRecyclingKernel(45000, 8)
	alloc := newClientPortAllocator(kernel.probe)
	seen := make(map[int]string, 8)
	use := func(st *testing.T, purpose string) int {
		st.Helper()
		p, err := alloc.alloc(st, clientPortTCP, nil, purpose)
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
	scope := alloc.scopes[clientPortScopeKey(t.Name())]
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

// TestClientPortAllocatorConcurrent 验证同一测试内多个 goroutine 并发调用分配器时端口仍互不重复，
// 且并发探测不会遗留占位套接字（结束后每个端口都可立即重新绑定）。
func TestClientPortAllocatorConcurrent(t *testing.T) {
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
				p, err := clientTestPorts.alloc(t, clientPortTCP, nil, fmt.Sprintf("concurrent-worker-%d", worker))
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
		if r.port < clientPortRangeStart || r.port > clientPortRangeEnd {
			t.Fatalf("concurrent alloc returned port %d outside non-ephemeral client fixture range [%d, %d]", r.port, clientPortRangeStart, clientPortRangeEnd)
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
			t.Fatalf("concurrently allocated TCP port %d is not bindable after allocation (placeholder socket held?): %v", p, err)
		}
		if err := ln.Close(); err != nil {
			t.Fatalf("close verification TCP listener on %d: %v", p, err)
		}
	}
}

// TestClientPortAllocatorRangeBoundaryAndScopeRelease 验证真实探针的范围边界与作用域清理：
//   - 默认探针连续返回值全部落在 [clientPortRangeStart, clientPortRangeEnd] 闭区间内（真实绑定的边界约束）；
//   - 单端口闭区间只可能返回该端口或明确报错；
//   - freePort（TCP/UDP）与测试服务端监听预留共用同一已用集合与范围；子测试清理后作用域条目归零，
//     同一测试后续重复（-count）不会累积占用。
func TestClientPortAllocatorRangeBoundaryAndScopeRelease(t *testing.T) {
	probe := newClientNonEphemeralProbe(clientPortRangeStart, clientPortRangeEnd)
	for i := 0; i < 64; i++ {
		p, err := probe.probe(clientPortTCP)
		if err != nil {
			t.Fatalf("range probe #%d: %v", i, err)
		}
		if p < clientPortRangeStart || p > clientPortRangeEnd {
			t.Fatalf("range probe #%d returned %d outside [%d, %d]", i, p, clientPortRangeStart, clientPortRangeEnd)
		}
	}
	single := newClientNonEphemeralProbe(clientPortRangeStart, clientPortRangeStart)
	p, err := single.probe(clientPortUDP)
	if err != nil {
		// 仅当该固定端口被其它进程占用时才会走到这里；探针必须明确报错而不是返回区间外端口。
		if strings.Contains(err.Error(), fmt.Sprintf("[%d, %d]", clientPortRangeStart, clientPortRangeStart)) || strings.Contains(err.Error(), "no free udp port") {
			t.Logf("single-port boundary probe at %d busy (expected explicit failure): %v", clientPortRangeStart, err)
		} else {
			t.Fatalf("unexpected single-port boundary error: %v", err)
		}
	} else if p != clientPortRangeStart {
		t.Fatalf("single-port boundary probe returned %d, want %d", p, clientPortRangeStart)
	}
	// 非法区间在构造时明确 panic（不会静默退化为系统临时端口）。
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("newClientNonEphemeralProbe accepted invalid range")
			}
		}()
		_ = newClientNonEphemeralProbe(clientPortRangeEnd, clientPortRangeStart)
	}()

	subName := "scope_released_after_subtest"
	t.Run(subName, func(st *testing.T) {
		a := freePort(st, "tcp")
		b := freePort(st, "udp")
		listen := reserveClientTestListenPort(st)
		if a == b || a == listen || b == listen {
			st.Fatalf("ports not unique within subtest: tcp=%d udp=%d listen=%d", a, b, listen)
		}
		for _, p := range []int{a, b, listen} {
			if p < clientPortRangeStart || p > clientPortRangeEnd {
				st.Fatalf("fixture port %d outside non-ephemeral range [%d, %d]", p, clientPortRangeStart, clientPortRangeEnd)
			}
		}
		if n := clientTestPorts.scopeUsedCount(clientPortScopeKey(st.Name())); n != 3 {
			st.Fatalf("scope used ports = %d, want 3 (tcp+udp+listen)", n)
		}
	})
	// 子测试的 t.Cleanup 已执行：作用域条目应已删除，未跨重复/后续测试泄漏。
	if n := clientTestPorts.liveScopeCount(); n != 0 {
		t.Fatalf("live client port scopes after subtest cleanup = %d, want 0", n)
	}
}
