package server

import (
	"context"
	"sync"
	"time"
)

// tokenBucket 是一个并发安全的令牌桶限速器。
//
//   - rate 为每秒补充的令牌数；burst 为桶容量（初始满桶）。
//   - 令牌桶始终使用真实时钟（time.Now）补充，保证阻塞等待不会被测试时钟影响。
//   - allow/allowN 非阻塞判定；waitN 在令牌不足时等待（用于 TCP 中继字节限速的背压）。
type tokenBucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newTokenBucket(ratePerSecond, burst float64) *tokenBucket {
	if ratePerSecond <= 0 {
		ratePerSecond = 1
	}
	if burst < 1 {
		burst = 1
	}
	return &tokenBucket{rate: ratePerSecond, burst: burst, tokens: burst, last: time.Now()}
}

func (b *tokenBucket) refillLocked(now time.Time) {
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens += elapsed * b.rate
		if b.tokens > b.burst {
			b.tokens = b.burst
		}
		b.last = now
	}
}

// allow 尝试消费 1 个令牌，不阻塞。
func (b *tokenBucket) allow() bool { return b.allowN(1) }

// allowN 尝试消费 n 个令牌，不阻塞；令牌不足时不消费并返回 false。
func (b *tokenBucket) allowN(n float64) bool {
	if n <= 0 {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refillLocked(time.Now())
	if b.tokens >= n {
		b.tokens -= n
		return true
	}
	return false
}

// burstTokens 返回桶容量（至少 1）的整数形式，供分块大小使用。
func (b *tokenBucket) burstTokens() int {
	n := int(b.burst)
	if n < 1 {
		return 1
	}
	return n
}

// retryAfterMS 估算还需等待多少毫秒才能再获得 1 个令牌。
func (b *tokenBucket) retryAfterMS() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refillLocked(time.Now())
	if b.tokens >= 1 {
		return 0
	}
	ms := int((1 - b.tokens) / b.rate * 1000)
	if ms < 1 {
		ms = 1
	}
	return ms
}

// waitN 消费 n 个令牌；令牌不足时阻塞等待，直到凑够或 ctx 结束。
// 调用方应保证 n <= burst（TCP 泵按桶容量选择缓冲区大小）。
func (b *tokenBucket) waitN(ctx context.Context, n float64) error {
	if n <= 0 {
		return nil
	}
	for {
		b.mu.Lock()
		now := time.Now()
		b.refillLocked(now)
		if b.tokens >= n {
			b.tokens -= n
			b.mu.Unlock()
			return nil
		}
		deficit := n - b.tokens
		wait := time.Duration(deficit / b.rate * float64(time.Second))
		b.mu.Unlock()
		if wait < time.Millisecond {
			wait = time.Millisecond
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

// windowLimiter 是滑动时间窗口计数器（用于“每分钟 N 次”类限速）。
// 不持有锁：调用方必须持有 Server.mu。时间来自调用方传入的真实时钟。
type windowLimiter struct {
	limit   int
	window  time.Duration
	entries []time.Time
}

func newWindowLimiter(limit int, window time.Duration) *windowLimiter {
	if limit < 1 {
		limit = 1
	}
	return &windowLimiter{limit: limit, window: window}
}

func (w *windowLimiter) prune(now time.Time) {
	cutoff := now.Add(-w.window)
	i := 0
	for i < len(w.entries) && !w.entries[i].After(cutoff) {
		i++
	}
	if i > 0 {
		w.entries = append(w.entries[:0], w.entries[i:]...)
	}
}

// count 返回窗口内已记录的事件数。
func (w *windowLimiter) count(now time.Time) int {
	w.prune(now)
	return len(w.entries)
}

// allow 在窗口未满时记录一次事件并返回 true；已满返回 false。
func (w *windowLimiter) allow(now time.Time) bool {
	w.prune(now)
	if len(w.entries) >= w.limit {
		return false
	}
	w.entries = append(w.entries, now)
	return true
}

// add 记录一次事件（已达到上限时不再追加，避免内存无限增长）。
func (w *windowLimiter) add(now time.Time) {
	w.prune(now)
	if len(w.entries) >= w.limit {
		return
	}
	w.entries = append(w.entries, now)
}

// retryAfter 返回窗口内最早记录过期还需等待的时间；窗口未满返回 0。
func (w *windowLimiter) retryAfter(now time.Time) time.Duration {
	w.prune(now)
	if len(w.entries) < w.limit {
		return 0
	}
	d := w.entries[0].Add(w.window).Sub(now)
	if d < 0 {
		d = 0
	}
	return d
}

// ipState 是单个源 IP 的限流与连接计数状态；由 Server.mu 保护。
type ipState struct {
	active    int
	attempts  *tokenBucket
	joins     *windowLimiter
	authFails *windowLimiter
	lastSeen  time.Time
}

func (s *Server) ipStateLocked(ip string) *ipState {
	st, ok := s.ips[ip]
	if ok {
		return st
	}
	rate := float64(s.rates.ConnectionAttemptsPerSecondPerIP)
	st = &ipState{
		attempts:  newTokenBucket(rate, rate),
		joins:     newWindowLimiter(s.rates.JoinAttemptsPerMinutePerIP, time.Minute),
		authFails: newWindowLimiter(s.rates.AuthFailuresPerMinutePerIP, time.Minute),
		lastSeen:  time.Now(),
	}
	s.ips[ip] = st
	return st
}

// pruneIPsLocked 清理空闲的 IP 状态（无活动连接、窗口为空且空闲较久）。
func (s *Server) pruneIPsLocked(now time.Time) {
	for ip, st := range s.ips {
		if st.active > 0 {
			continue
		}
		if now.Sub(st.lastSeen) < 10*time.Minute {
			continue
		}
		if st.joins.count(now) > 0 || st.authFails.count(now) > 0 {
			continue
		}
		delete(s.ips, ip)
	}
}
