package vlanhelper

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// helperVersion is the extension version. Release builds override it with
// -ldflags "-X .../helper.helperVersion=<version>".
var helperVersion = "1.0.0"

// EngineOptions tunes runtime behaviour; zero values select defaults.
type EngineOptions struct {
	HelperVersion    string
	Alias            string
	HandshakeTimeout time.Duration
	DataQueueSize    int
	MonitorInterval  time.Duration
	Now              func() time.Time
	Logf             func(format string, args ...any)
}

func (o EngineOptions) normalized() EngineOptions {
	if o.HelperVersion == "" {
		o.HelperVersion = helperVersion
	}
	if o.Alias == "" {
		o.Alias = protocol.VLANAdapterName
	}
	if o.HandshakeTimeout <= 0 {
		o.HandshakeTimeout = protocol.VLANIPCHandshakeTimeout
	}
	if o.DataQueueSize <= 0 {
		o.DataQueueSize = 128
	}
	if o.MonitorInterval == 0 {
		o.MonitorInterval = 30 * time.Second
	}
	// A negative MonitorInterval disables periodic polling (resume signals are
	// still handled).
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

type engineCounters struct {
	fromTunPackets atomic.Uint64
	fromTunBytes   atomic.Uint64
	toTunPackets   atomic.Uint64
	toTunBytes     atomic.Uint64
	droppedPackets atomic.Uint64
}

func (c *engineCounters) snapshot() protocol.IPCPacketStats {
	return protocol.IPCPacketStats{
		FromTunPackets: c.fromTunPackets.Load(),
		FromTunBytes:   c.fromTunBytes.Load(),
		ToTunPackets:   c.toTunPackets.Load(),
		ToTunBytes:     c.toTunBytes.Load(),
		DroppedPackets: c.droppedPackets.Load(),
	}
}

// leaseRuntime is the validated, parsed form of an IPCLeaseConfig.
type leaseRuntime struct {
	cfg       protocol.IPCLeaseConfig
	ownIP     netip.Addr
	prefix    netip.Prefix
	network   netip.Addr
	broadcast netip.Addr
	plan      protocol.VLANRoomPlan
}

func ipv4Bounds(p netip.Prefix) (netip.Addr, netip.Addr) {
	a := p.Masked().Addr().As4()
	v := binary.BigEndian.Uint32(a[:])
	var hostMask uint32
	if p.Bits() < 32 {
		hostMask = (uint32(1) << (32 - p.Bits())) - 1
	}
	var nb, bb [4]byte
	binary.BigEndian.PutUint32(nb[:], v)
	binary.BigEndian.PutUint32(bb[:], v|hostMask)
	return netip.AddrFrom4(nb), netip.AddrFrom4(bb)
}

func newLeaseRuntime(cfg protocol.IPCLeaseConfig) (*leaseRuntime, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	prefix, err := netip.ParsePrefix(cfg.Subnet)
	if err != nil {
		return nil, fmt.Errorf("%w: subnet: %v", protocol.ErrInvalidIPCConfig, err)
	}
	ip, err := netip.ParseAddr(cfg.IP)
	if err != nil {
		return nil, fmt.Errorf("%w: ip: %v", protocol.ErrInvalidIPCConfig, err)
	}
	network, broadcast := ipv4Bounds(prefix)
	return &leaseRuntime{
		cfg:       cfg,
		ownIP:     ip,
		prefix:    prefix,
		network:   network,
		broadcast: broadcast,
		plan: protocol.VLANRoomPlan{
			Subnet:        prefix,
			NetworkAddr:   network,
			BroadcastAddr: broadcast,
		},
	}, nil
}

// acceptInboundPacket enforces the helper's IPC -> Wintun semantic checks:
// the destination must be this lease's unicast address, the room subnet
// broadcast, 255.255.255.255 or 224.0.0.0/4 multicast; the source must be a
// host inside the room subnet and must not be this host's own lease address.
// Everything else (other subnets, default route, network address, 240/4, ...)
// is dropped: there is no exit gateway.
func acceptInboundPacket(info protocol.IPv4PacketInfo, lr *leaseRuntime) bool {
	if lr == nil || !info.Src.Is4() || !info.Dst.Is4() {
		return false
	}
	if !lr.prefix.Contains(info.Src) || info.Src == lr.ownIP {
		return false
	}
	switch lr.plan.ClassifyDestination(info.Dst) {
	case protocol.VLANDestUnicast:
		return info.Dst == lr.ownIP
	case protocol.VLANDestSubnetBroadcast, protocol.VLANDestLimitedBroadcast, protocol.VLANDestMulticast:
		return true
	default:
		return false
	}
}

// acceptOutboundPacket enforces the Wintun -> IPC semantic check: the IPv4
// source address must equal the current lease address.
func acceptOutboundPacket(info protocol.IPv4PacketInfo, lr *leaseRuntime) bool {
	return lr != nil && info.Src == lr.ownIP
}

// boundMessage caps diagnostic text so IPC events/responses stay within the
// contract's 4096-byte message limit. IPv4 payload bytes are never included.
func boundMessage(s string) string {
	const maxMessageBytes = 2048
	s = strings.TrimSpace(s)
	if len(s) <= maxMessageBytes {
		return s
	}
	cut := maxMessageBytes
	for cut > 0 && (s[cut]&0xc0) == 0x80 {
		cut--
	}
	return s[:cut] + "...(truncated)"
}

func cloneIPCError(e *protocol.IPCError) *protocol.IPCError {
	if e == nil {
		return nil
	}
	cp := *e
	return &cp
}

// Engine is the serialized state machine behind the helper. It owns the
// single active IPC session and at most one enabled packet plane. Control
// operations take the write lock; the data path only takes the read lock for
// short, non-blocking queue operations.
type Engine struct {
	opts    EngineOptions
	backend Backend

	mu      sync.RWMutex
	state   string
	cfg     *leaseRuntime
	run     *packetPlane
	session *ipcSession
	// discoveryFW is true by default; it is retained across disable/enable and
	// reset to the default for every new IPC connection.
	discoveryFW   bool
	fwApplied     bool
	ipApplied     bool
	firewallRules int
	lastErr       *protocol.IPCError
	updatedAt     int64
	nextSessionID uint64

	counters engineCounters
	resumeCh chan string
	serveWG  sync.WaitGroup
}

// NewEngine builds an engine over the given backend.
func NewEngine(backend Backend, opts EngineOptions) *Engine {
	opts = opts.normalized()
	return &Engine{
		opts:        opts,
		backend:     backend,
		state:       protocol.IPCStateDisabled,
		discoveryFW: true,
		resumeCh:    make(chan string, 1),
	}
}

func (e *Engine) nowUnix() int64 { return e.opts.Now().Unix() }

func (e *Engine) logf(format string, args ...any) {
	if e.opts.Logf != nil {
		e.opts.Logf(format, args...)
	}
}

// Alias returns the dedicated adapter alias.
func (e *Engine) Alias() string { return e.opts.Alias }

// HelperVersion returns the helper version reported in HELLO_ACK.
func (e *Engine) HelperVersion() string { return e.opts.HelperVersion }

// packetPlane is one activation's forwarding context between the TUN device
// and the active IPC session.
type packetPlane struct {
	engine *Engine
	lease  *leaseRuntime
	tun    TUN
	done   chan struct{}

	stopped  atomic.Bool
	failOnce atomic.Bool
	writeCh  chan []byte
	wg       sync.WaitGroup
}

func (p *packetPlane) start() {
	p.wg.Add(2)
	go p.readLoop()
	go p.writeLoop()
}

func (p *packetPlane) readLoop() {
	defer p.wg.Done()
	for {
		pkt, err := p.tun.ReadPacket()
		if err != nil {
			if p.stopped.Load() || errors.Is(err, net.ErrClosed) {
				return
			}
			p.engine.logf("tun read error: %v", err)
			if p.failOnce.CompareAndSwap(false, true) {
				p.engine.NotifyResume("link_lost")
			}
			return
		}
		if p.stopped.Load() {
			continue
		}
		info, err := protocol.ParseIPv4Packet(pkt)
		if err != nil || !acceptOutboundPacket(info, p.lease) {
			p.engine.counters.droppedPackets.Add(1)
			continue
		}
		if !p.engine.enqueueFromTun(p, pkt) {
			p.engine.counters.droppedPackets.Add(1)
		}
	}
}

func (p *packetPlane) writeLoop() {
	defer p.wg.Done()
	for {
		select {
		case <-p.done:
			return
		case pkt := <-p.writeCh:
			if p.stopped.Load() {
				continue
			}
			if err := p.tun.WritePacket(pkt); err != nil {
				p.engine.counters.droppedPackets.Add(1)
				continue
			}
			p.engine.counters.toTunPackets.Add(1)
			p.engine.counters.toTunBytes.Add(uint64(len(pkt)))
		}
	}
}

// enqueueFromTun places a validated Wintun packet on the IPC session's
// bounded outbound queue. It never blocks; a full queue drops the packet.
func (e *Engine) enqueueFromTun(p *packetPlane, pkt []byte) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.state != protocol.IPCStateEnabled || e.run != p || p.stopped.Load() || e.session == nil {
		return false
	}
	if !e.session.trySendData(pkt) {
		return false
	}
	e.counters.fromTunPackets.Add(1)
	e.counters.fromTunBytes.Add(uint64(len(pkt)))
	return true
}

// handleClientData validates and queues a desktop -> helper IPv4 packet for the
// active plane. Codec-level validity is already guaranteed by ReadIPCFrame;
// semantic violations and disabled states drop silently while counting.
func (e *Engine) handleClientData(s *ipcSession, pkt []byte) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.state != protocol.IPCStateEnabled || e.session != s || e.run == nil || e.run.stopped.Load() {
		e.counters.droppedPackets.Add(1)
		return
	}
	info, err := protocol.ParseIPv4Packet(pkt)
	if err != nil || !acceptInboundPacket(info, e.run.lease) {
		e.counters.droppedPackets.Add(1)
		return
	}
	select {
	case e.run.writeCh <- pkt:
	default:
		e.counters.droppedPackets.Add(1)
	}
}

// statusLocked builds a contract-valid IPCStatus snapshot. Caller holds mu.
func (e *Engine) statusLocked() protocol.IPCStatus {
	st := protocol.IPCStatus{
		State:             e.state,
		Enabled:           e.state == protocol.IPCStateEnabled,
		DiscoveryFirewall: e.discoveryFW,
		FirewallRules:     e.firewallRules,
		PacketStats:       e.counters.snapshot(),
		UpdatedAt:         e.updatedAt,
	}
	if e.state == protocol.IPCStateError && e.lastErr != nil {
		st.LastError = cloneIPCError(e.lastErr)
	}
	if e.state == protocol.IPCStateEnabled && e.cfg != nil {
		cfg := e.cfg.cfg
		st.AdapterName = e.opts.Alias
		st.NetworkID = cfg.NetworkID.String()
		st.RoomID = cfg.RoomID.String()
		st.IP = cfg.IP
		st.PrefixLen = cfg.PrefixLen
		st.Subnet = cfg.Subnet
		st.MTU = cfg.MTU
	}
	return st
}

// Status returns a consistent status snapshot without touching the IPC pipe.
func (e *Engine) Status() protocol.IPCStatus {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.statusLocked()
}

// emitEventLocked sends an asynchronous event to the active session without
// blocking. Caller holds mu (session pointer is read directly).
func (e *Engine) emitEventLocked(ev protocol.IPCEvent) {
	if err := ev.Validate(); err != nil {
		return
	}
	s := e.session
	if s == nil || s.isClosed() {
		return
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	s.trySend(protocol.IPCFrameEvent, payload)
}

func (e *Engine) emitLogLocked(level, code, message string) {
	e.emitEventLocked(protocol.IPCEvent{
		Kind:    protocol.IPCEventKindLog,
		Level:   level,
		Code:    code,
		Message: boundMessage(message),
	})
}

// failActivateLocked transitions into the non-forwarding error state, emits
// error + state events and returns a copy of the stored IPC error.
func (e *Engine) failActivateLocked(code, message string) *protocol.IPCError {
	ipcErr := &protocol.IPCError{Code: code, Message: boundMessage(message)}
	e.state = protocol.IPCStateError
	e.cfg = nil
	e.run = nil
	e.lastErr = ipcErr
	e.firewallRules = 0
	e.updatedAt = e.nowUnix()
	e.emitEventLocked(protocol.IPCEvent{Kind: protocol.IPCEventKindError, Code: ipcErr.Code, Message: ipcErr.Message})
	st := e.statusLocked()
	e.emitEventLocked(protocol.IPCEvent{Kind: protocol.IPCEventKindState, Status: &st})
	return cloneIPCError(ipcErr)
}

// applyLocked opens a TUN device, applies IPv4/MTU/metric and the firewall
// policy, then starts forwarding. On any failure everything applied so far is
// rolled back and a non-empty (code, message) is returned; the caller decides
// the final error state. Caller holds mu.
func (e *Engine) applyLocked(ctx context.Context, lr *leaseRuntime) (string, string) {
	tun, err := e.backend.TUN.Open(e.opts.Alias)
	if err != nil {
		return protocol.IPCCodeAdapterError, "open virtual adapter: " + err.Error()
	}
	warnings, err := e.backend.Net.ApplyIPv4(ctx, e.opts.Alias, lr.cfg)
	for _, w := range warnings {
		e.logf("adapter warning: %s", w)
		e.emitLogLocked(protocol.IPCLogLevelWarn, "ADAPTER_WARNING", w)
	}
	if err != nil {
		_ = e.backend.Net.ClearIPv4(ctx, e.opts.Alias, lr.cfg.IP)
		_ = tun.Close()
		return protocol.IPCCodeAdapterError, "configure virtual adapter: " + err.Error()
	}
	rules, err := e.backend.Firewall.Enable(ctx, e.opts.Alias, lr.cfg, e.discoveryFW)
	if err != nil {
		_ = e.backend.Firewall.Disable(ctx, e.opts.Alias)
		_ = e.backend.Net.ClearIPv4(ctx, e.opts.Alias, lr.cfg.IP)
		_ = tun.Close()
		return protocol.IPCCodeFirewallError, "apply firewall policy: " + err.Error()
	}
	plane := &packetPlane{
		engine:  e,
		lease:   lr,
		tun:     tun,
		done:    make(chan struct{}),
		writeCh: make(chan []byte, e.opts.DataQueueSize),
	}
	e.run = plane
	e.cfg = lr
	e.firewallRules = rules
	e.fwApplied = true
	e.ipApplied = true
	e.lastErr = nil
	e.state = protocol.IPCStateEnabled
	e.updatedAt = e.nowUnix()
	plane.start()
	return "", ""
}

// teardownLocked stops forwarding and removes every external effect applied by
// applyLocked. The IPv4 address is cleared while the adapter still exists, then
// the TUN session is closed (which removes a Wintun-created adapter). Caller
// holds mu. The returned error (if any) describes cleanup failures; the state
// fields are reset regardless.
func (e *Engine) teardownLocked(ctx context.Context) *protocol.IPCError {
	plane := e.run
	e.run = nil
	e.state = protocol.IPCStateDisabled
	fwWas, ipWas := e.fwApplied, e.ipApplied
	cfg := e.cfg
	var parts []string
	code := ""
	if plane != nil {
		plane.stopped.Store(true)
		close(plane.done)
	}
	if fwWas && e.backend.Firewall != nil {
		if err := e.backend.Firewall.Disable(ctx, e.opts.Alias); err != nil {
			parts = append(parts, "firewall: "+err.Error())
			if code == "" {
				code = protocol.IPCCodeFirewallError
			}
		}
	}
	e.fwApplied = false
	e.firewallRules = 0
	if ipWas && cfg != nil && e.backend.Net != nil {
		if err := e.backend.Net.ClearIPv4(ctx, e.opts.Alias, cfg.cfg.IP); err != nil {
			parts = append(parts, "adapter: "+err.Error())
			if code == "" {
				code = protocol.IPCCodeAdapterError
			}
		}
	}
	e.ipApplied = false
	if plane != nil {
		if err := plane.tun.Close(); err != nil {
			parts = append(parts, "tun close: "+err.Error())
			if code == "" {
				code = protocol.IPCCodeInternal
			}
		}
		plane.wg.Wait()
	}
	e.cfg = nil
	if len(parts) > 0 {
		return &protocol.IPCError{Code: code, Message: boundMessage(strings.Join(parts, "; "))}
	}
	return nil
}

// Enable applies a full lease configuration (idempotent; re-applies when
// already enabled). On failure the engine ends in the error state with no
// forwarding and emits error + state events.
func (e *Engine) Enable(ctx context.Context, cfg protocol.IPCLeaseConfig, opts *protocol.IPCOptions) (protocol.IPCStatus, *protocol.IPCError) {
	lr, err := newLeaseRuntime(cfg)
	if err != nil {
		return protocol.IPCStatus{}, &protocol.IPCError{Code: protocol.IPCCodeInvalidConfig, Message: boundMessage(err.Error())}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	oldDiscovery := e.discoveryFW
	if opts != nil && opts.DiscoveryFirewall != nil {
		e.discoveryFW = *opts.DiscoveryFirewall
	}
	if prev := e.teardownLocked(ctx); prev != nil {
		e.logf("cleanup before enable: %s", prev.Message)
	}
	code, msg := e.applyLocked(ctx, lr)
	if code != "" {
		e.discoveryFW = oldDiscovery
		return e.statusLocked(), e.failActivateLocked(code, msg)
	}
	e.emitLogLocked(protocol.IPCLogLevelInfo, "ENABLED", fmt.Sprintf("virtual LAN enabled on %s (mtu=%d, firewall_rules=%d, discovery=%v)", e.opts.Alias, lr.cfg.MTU, e.firewallRules, e.discoveryFW))
	return e.statusLocked(), nil
}

// UpdateLease atomically replaces the lease configuration while enabled. When
// not enabled it returns NOT_ENABLED without side effects.
func (e *Engine) UpdateLease(ctx context.Context, cfg protocol.IPCLeaseConfig, opts *protocol.IPCOptions) (protocol.IPCStatus, *protocol.IPCError) {
	lr, err := newLeaseRuntime(cfg)
	if err != nil {
		return protocol.IPCStatus{}, &protocol.IPCError{Code: protocol.IPCCodeInvalidConfig, Message: boundMessage(err.Error())}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != protocol.IPCStateEnabled || e.cfg == nil {
		return e.statusLocked(), &protocol.IPCError{Code: protocol.IPCCodeNotEnabled, Message: "overlay is not enabled"}
	}
	oldDiscovery := e.discoveryFW
	if opts != nil && opts.DiscoveryFirewall != nil {
		e.discoveryFW = *opts.DiscoveryFirewall
	}
	if prev := e.teardownLocked(ctx); prev != nil {
		e.logf("cleanup before lease update: %s", prev.Message)
	}
	code, msg := e.applyLocked(ctx, lr)
	if code != "" {
		e.discoveryFW = oldDiscovery
		return e.statusLocked(), e.failActivateLocked(code, msg)
	}
	e.emitLogLocked(protocol.IPCLogLevelInfo, "LEASE_UPDATED", fmt.Sprintf("lease updated on %s (mtu=%d, firewall_rules=%d, discovery=%v)", e.opts.Alias, lr.cfg.MTU, e.firewallRules, e.discoveryFW))
	return e.statusLocked(), nil
}

// Configure updates run options for the enabled overlay. Changing the
// discovery firewall option rebuilds the scoped rule set; failure rolls back
// to no forwarding (error state).
func (e *Engine) Configure(ctx context.Context, opts *protocol.IPCOptions) (protocol.IPCStatus, *protocol.IPCError) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != protocol.IPCStateEnabled || e.cfg == nil {
		return e.statusLocked(), &protocol.IPCError{Code: protocol.IPCCodeNotEnabled, Message: "overlay is not enabled"}
	}
	if opts == nil || opts.DiscoveryFirewall == nil {
		return e.statusLocked(), nil
	}
	newDiscovery := *opts.DiscoveryFirewall
	if newDiscovery == e.discoveryFW {
		return e.statusLocked(), nil
	}
	lr := e.cfg
	oldDiscovery := e.discoveryFW
	e.discoveryFW = newDiscovery
	if prev := e.teardownLocked(ctx); prev != nil {
		e.logf("cleanup before configure: %s", prev.Message)
	}
	code, msg := e.applyLocked(ctx, lr)
	if code != "" {
		e.discoveryFW = oldDiscovery
		return e.statusLocked(), e.failActivateLocked(code, msg)
	}
	e.emitLogLocked(protocol.IPCLogLevelInfo, "OPTIONS_UPDATED", fmt.Sprintf("running options updated on %s (firewall_rules=%d, discovery=%v)", e.opts.Alias, e.firewallRules, e.discoveryFW))
	return e.statusLocked(), nil
}

// Disable stops forwarding and removes adapter configuration and firewall
// rules while keeping the service and run options. It is idempotent.
func (e *Engine) Disable(ctx context.Context) (protocol.IPCStatus, *protocol.IPCError) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if cleanupErr := e.teardownLocked(ctx); cleanupErr != nil {
		e.state = protocol.IPCStateError
		e.cfg = nil
		e.lastErr = cleanupErr
		e.firewallRules = 0
		e.updatedAt = e.nowUnix()
		e.emitEventLocked(protocol.IPCEvent{Kind: protocol.IPCEventKindError, Code: cleanupErr.Code, Message: cleanupErr.Message})
		st := e.statusLocked()
		e.emitEventLocked(protocol.IPCEvent{Kind: protocol.IPCEventKindState, Status: &st})
		return st, cloneIPCError(cleanupErr)
	}
	e.state = protocol.IPCStateDisabled
	e.cfg = nil
	e.lastErr = nil
	e.firewallRules = 0
	e.updatedAt = e.nowUnix()
	e.emitLogLocked(protocol.IPCLogLevelInfo, "DISABLED", "virtual LAN disabled; adapter configuration and firewall rules removed")
	return e.statusLocked(), nil
}

// NotifyResume requests an asynchronous recovery pass (coalesced). It is used
// by the Windows power-event handler and the TUN read-failure path.
func (e *Engine) NotifyResume(reason string) {
	if reason == "" {
		reason = "resume"
	}
	select {
	case e.resumeCh <- reason:
	default:
	}
}

// HandleResume restores the adapter, IPv4 configuration, firewall rules and
// forwarding for the current lease after sleep/wake or a network change. On
// success it emits a state event with the enabled status; on failure it enters
// the error state and emits error + state events. Disabled engines are a no-op.
// The desktop core renegotiates the lease afterwards via enable/update_lease.
func (e *Engine) HandleResume(ctx context.Context, reason string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != protocol.IPCStateEnabled || e.cfg == nil {
		return
	}
	lr := e.cfg
	e.logf("recovering overlay after %s", reason)
	if err := e.teardownLocked(ctx); err != nil {
		e.logf("cleanup while recovering: %s", err.Message)
	}
	code, msg := e.applyLocked(ctx, lr)
	if code != "" {
		e.failActivateLocked(code, "recover after "+reason+": "+msg)
		return
	}
	e.emitLogLocked(protocol.IPCLogLevelInfo, "RESUMED", "virtual LAN restored after "+reason)
	st := e.statusLocked()
	e.emitEventLocked(protocol.IPCEvent{Kind: protocol.IPCEventKindState, Status: &st})
}

// Monitor processes coalesced resume signals and periodically probes adapter
// health while enabled. It blocks until ctx is cancelled.
func (e *Engine) Monitor(ctx context.Context) {
	var tick <-chan time.Time
	if e.opts.MonitorInterval > 0 {
		ticker := time.NewTicker(e.opts.MonitorInterval)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case reason := <-e.resumeCh:
			e.HandleResume(ctx, reason)
		case <-tick:
			var checker LinkChecker
			if c, ok := e.backend.TUN.(LinkChecker); ok && c != nil {
				checker = c
			} else if c, ok := e.backend.Net.(LinkChecker); ok && c != nil {
				checker = c
			}
			if checker == nil {
				continue
			}
			e.mu.RLock()
			enabled := e.state == protocol.IPCStateEnabled && e.cfg != nil
			var lr *leaseRuntime
			if enabled {
				lr = e.cfg
			}
			e.mu.RUnlock()
			if !enabled || lr == nil {
				continue
			}
			if err := checker.CheckLink(ctx, e.opts.Alias, lr.cfg); err != nil {
				e.logf("link health check failed: %v", err)
				e.HandleResume(ctx, "link_lost")
			}
		}
	}
}

// CleanupOrphans removes firewall rules and the virtual adapter left behind
// by a crashed helper. It is safe at service startup and before uninstall.
func (e *Engine) CleanupOrphans(ctx context.Context) error {
	var parts []string
	if e.backend.Firewall != nil {
		if err := e.backend.Firewall.CleanupOrphans(ctx, e.opts.Alias); err != nil {
			parts = append(parts, "firewall: "+err.Error())
		}
	}
	if c, ok := e.backend.TUN.(TUNOrphanCleaner); ok && c != nil {
		if err := c.CleanupOrphans(ctx); err != nil {
			parts = append(parts, "tun: "+err.Error())
		}
	}
	if r, ok := e.backend.Net.(AdapterRemover); ok && r != nil {
		if err := r.RemoveAdapter(ctx, e.opts.Alias); err != nil {
			parts = append(parts, "adapter: "+err.Error())
		}
	}
	if len(parts) > 0 {
		msg := strings.Join(parts, "; ")
		e.logf("orphan cleanup reported errors: %s", msg)
		return errors.New(boundMessage(msg))
	}
	return nil
}
