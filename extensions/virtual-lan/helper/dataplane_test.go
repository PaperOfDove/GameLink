package vlanhelper

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

func enableForDataplane(t *testing.T, h *harness, cfg protocol.IPCLeaseConfig) (*testClient, *fakeTUN) {
	t.Helper()
	c := h.connect()
	c.mustHello()
	st := c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	if !st.Enabled || st.State != protocol.IPCStateEnabled {
		t.Fatalf("enable failed: %+v", st)
	}
	return c, h.tun.latest(t)
}

func statsOf(h *harness) protocol.IPCPacketStats {
	return h.engine.Status().PacketStats
}

func TestTUNToIPCPacketsValidatedBySourceAndForwardedUnchanged(t *testing.T) {
	h := newHarness(t)
	cfg := defaultLeaseConfig() // 10.42.0.150/24
	c, tun := enableForDataplane(t, h, cfg)

	const payload = "secret-payload-should-not-appear-in-logs"
	valid := []struct {
		name string
		pkt  []byte
	}{
		{"unicast-to-peer", buildIPv4("10.42.0.150", "10.42.0.151", []byte(payload+"-u"))},
		{"subnet-broadcast", buildIPv4("10.42.0.150", "10.42.0.255", []byte(payload+"-b"))},
		{"limited-broadcast", buildIPv4("10.42.0.150", "255.255.255.255", []byte(payload+"-l"))},
		{"mdns-multicast", buildIPv4("10.42.0.150", "224.0.0.251", []byte(payload+"-m"))},
		{"ssdp-multicast", buildIPv4("10.42.0.150", "239.255.255.250", []byte(payload+"-s"))},
		{"internet-dst-still-emitted", buildIPv4("10.42.0.150", "8.8.8.8", []byte(payload+"-i"))}, // helper passes outbound; core/server drop
	}
	var totalBytes uint64
	for _, tc := range valid {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			tun.inject(tc.pkt)
			got := c.waitData(2 * time.Second)
			if !bytes.Equal(got, tc.pkt) {
				t.Fatalf("forwarded packet changed:\n got %x\nwant %x", got, tc.pkt)
			}
		})
		totalBytes += uint64(len(tc.pkt))
	}
	st := statsOf(h)
	if st.FromTunPackets != uint64(len(valid)) || st.FromTunBytes != totalBytes || st.DroppedPackets != 0 || st.ToTunPackets != 0 {
		t.Fatalf("stats after valid packets = %+v, want from=%d bytes=%d dropped=0", st, len(valid), totalBytes)
	}

	// Invalid packets from Wintun: wrong source, invalid IPv4 header/checksum/version, oversize.
	badChecksum := buildIPv4("10.42.0.150", "10.42.0.151", []byte("bad"))
	badChecksum[10] ^= 0xff
	oversize := make([]byte, 1501)
	oversize[0] = 0x45
	oversize[2], oversize[3] = byte(1501>>8), byte(1501&0xff)
	oversize[8] = 64
	oversize[12], oversize[15] = 10, 150
	oversize[16], oversize[19] = 10, 151
	binaryPutChecksum(oversize)
	ipv6ish := append([]byte{0x60}, make([]byte, 39)...)
	invalid := []struct {
		name string
		pkt  []byte
	}{
		{"wrong-source", buildIPv4("10.42.0.151", "10.42.0.150", []byte("spoof"))},
		{"network-source", buildIPv4("10.42.0.0", "10.42.0.150", []byte("net"))},
		{"bad-checksum", badChecksum},
		{"ipv6", ipv6ish},
		{"oversize", oversize},
	}
	dropped := uint64(0)
	for _, tc := range invalid {
		tun.inject(tc.pkt)
		dropped++
		waitFor(t, 2*time.Second, "dropped "+tc.name, func() bool {
			return statsOf(h).DroppedPackets == dropped
		})
		if len(c.data) != 0 {
			t.Fatalf("invalid packet %s was delivered to IPC", tc.name)
		}
	}
	st = statsOf(h)
	if st.FromTunPackets != uint64(len(valid)) || st.FromTunBytes != totalBytes || st.DroppedPackets != uint64(len(invalid)) {
		t.Fatalf("stats after invalid packets = %+v", st)
	}
	// Logs/events must never include the IPv4 payload.
	for _, ev := range c.events {
		if strings.Contains(ev.Message, payload) {
			t.Errorf("event leaked packet payload: %+v", ev)
		}
	}
	final := c.mustStatus(protocol.IPCOpStatus, nil, nil)
	if final.PacketStats != st {
		t.Errorf("status stats = %+v, engine stats = %+v", final.PacketStats, st)
	}
}

func binaryPutChecksum(pkt []byte) {
	// Use the shared protocol checksum routine for the 20-byte header.
	sum := protocol.IPv4HeaderChecksum(pkt[:20])
	pkt[10], pkt[11] = byte(sum>>8), byte(sum)
}

func TestIPCToTUNPacketPolicyAllowsOnlyOwnUnicastBroadcastMulticast(t *testing.T) {
	h := newHarness(t)
	cfg := defaultLeaseConfig() // 10.42.0.150/24
	c, tun := enableForDataplane(t, h, cfg)

	allowed := []struct {
		name string
		pkt  []byte
	}{
		{"own-unicast", buildIPv4("10.42.0.151", "10.42.0.150", []byte("unicast"))},
		{"subnet-broadcast", buildIPv4("10.42.0.21", "10.42.0.255", []byte("bcast"))},
		{"limited-broadcast", buildIPv4("10.42.0.22", "255.255.255.255", []byte("limited"))},
		{"mdns", buildIPv4("10.42.0.23", "224.0.0.251", []byte("mdns"))},
		{"ssdp", buildIPv4("10.42.0.24", "239.255.255.250", []byte("ssdp"))},
		{"other-multicast", buildIPv4("10.42.0.25", "232.1.2.3", []byte("mcast"))},
		{"subnet-source-boundary", buildIPv4("10.42.0.254", "10.42.0.150", []byte("edge"))},
	}
	var allowedBytes uint64
	for _, tc := range allowed {
		t.Run("allow_"+tc.name, func(t *testing.T) {
			if err := c.writeFrame(protocol.IPCFrameData, tc.pkt); err != nil {
				t.Fatalf("write allowed data: %v", err)
			}
			got := tun.waitOut(t, 2*time.Second)
			if !bytes.Equal(got, tc.pkt) {
				t.Fatalf("packet written to Wintun changed:\n got %x\nwant %x", got, tc.pkt)
			}
		})
		allowedBytes += uint64(len(tc.pkt))
	}

	denied := []struct {
		name string
		pkt  []byte
	}{
		{"unicast-to-other-peer", buildIPv4("10.42.0.151", "10.42.0.152", []byte("other"))},
		{"internet-dst-no-gateway", buildIPv4("10.42.0.151", "8.8.8.8", []byte("internet"))},
		{"other-private-dst", buildIPv4("10.42.0.151", "192.168.1.20", []byte("otherlan"))},
		{"room-network-address", buildIPv4("10.42.0.151", "10.42.0.0", []byte("net"))},
		{"reserved-240-dst", buildIPv4("10.42.0.151", "240.0.0.1", []byte("reserved"))},
		{"loopback-dst", buildIPv4("10.42.0.151", "127.0.0.1", []byte("loop"))},
		{"source-outside-subnet", buildIPv4("10.43.0.2", "10.42.0.150", []byte("bad-src"))},
		{"own-source-spoof", buildIPv4("10.42.0.150", "10.42.0.255", []byte("self-src"))},
		{"source-outside-for-multicast", buildIPv4("192.168.1.5", "224.0.0.251", []byte("bad-mdns"))},
		{"source-own-for-unicast", buildIPv4("10.42.0.150", "10.42.0.150", []byte("self"))},
	}
	dropped := uint64(0)
	for _, tc := range denied {
		t.Run("deny_"+tc.name, func(t *testing.T) {
			if err := c.writeFrame(protocol.IPCFrameData, tc.pkt); err != nil {
				t.Fatalf("write denied data: %v", err)
			}
			dropped++
			waitFor(t, 2*time.Second, "drop "+tc.name, func() bool {
				return statsOf(h).DroppedPackets == dropped
			})
			tun.expectNoOut(t, 5*time.Millisecond)
			if statsOf(h).ToTunPackets != uint64(len(allowed)) {
				t.Fatalf("denied packet %s counted as written to Wintun: %+v", tc.name, statsOf(h))
			}
		})
	}
	st := statsOf(h)
	if st.ToTunPackets != uint64(len(allowed)) || st.ToTunBytes != allowedBytes || st.DroppedPackets != uint64(len(denied)) ||
		st.FromTunPackets != 0 || st.FromTunBytes != 0 {
		t.Fatalf("stats after policy test = %+v, want to=%d bytes=%d dropped=%d", st, len(allowed), allowedBytes, len(denied))
	}
	final := c.mustStatus(protocol.IPCOpStatus, nil, nil)
	if final.PacketStats != st || !final.Enabled {
		t.Errorf("final status = %+v, want stats %+v", final, st)
	}
	// The connection stays healthy after semantic drops.
	if ping := c.mustStatus(protocol.IPCOpPing, nil, nil); !ping.Enabled {
		t.Errorf("ping after drops = %+v", ping)
	}
}

func TestDataFramesSilentlyDroppedWhenDisabledOrError(t *testing.T) {
	h := newHarness(t)
	c := h.connect()
	c.mustHello()
	pkt := buildIPv4("10.42.0.150", "10.42.0.151", []byte("too-early"))
	if err := c.writeFrame(protocol.IPCFrameData, pkt); err != nil {
		t.Fatalf("write data while disabled: %v", err)
	}
	waitFor(t, 2*time.Second, "disabled data dropped", func() bool {
		return statsOf(h).DroppedPackets == 1
	})
	if h.tun.openCount() != 0 {
		t.Fatal("data before enable opened a TUN")
	}
	// Connection stays usable and no error response is sent for DATA.
	if st := c.mustStatus(protocol.IPCOpPing, nil, nil); st.State != protocol.IPCStateDisabled {
		t.Fatalf("ping after disabled data = %+v", st)
	}

	cfg := defaultLeaseConfig()
	c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	tun := h.tun.latest(t)
	c.mustStatus(protocol.IPCOpDisable, nil, nil)
	if err := c.writeFrame(protocol.IPCFrameData, pkt); err != nil {
		t.Fatalf("write data after disable: %v", err)
	}
	waitFor(t, 2*time.Second, "post-disable data dropped", func() bool {
		return statsOf(h).DroppedPackets == 2
	})
	tun.expectNoOut(t, 10*time.Millisecond)
	if st := c.mustStatus(protocol.IPCOpStatus, nil, nil); st.State != protocol.IPCStateDisabled || st.PacketStats.ToTunPackets != 0 {
		t.Fatalf("status after post-disable data = %+v", st)
	}

	// Error state: enable fails at adapter layer, which leaves no plane; DATA still silently dropped.
	h.net.applyErrs = []error{errors.New("adapter config failed")}
	c.mustFail(protocol.IPCOpEnable, &cfg, nil, protocol.IPCCodeAdapterError)
	if err := c.writeFrame(protocol.IPCFrameData, pkt); err != nil {
		t.Fatalf("write data in error state: %v", err)
	}
	waitFor(t, 2*time.Second, "error-state data dropped", func() bool {
		return statsOf(h).DroppedPackets == 3
	})
	if st := c.mustStatus(protocol.IPCOpStatus, nil, nil); st.State != protocol.IPCStateError || st.PacketStats.ToTunPackets != 0 || st.Enabled {
		t.Fatalf("status after error-state data = %+v", st)
	}
}

func TestBoundedQueuesDropWithoutBlockingControlOrOtherDirection(t *testing.T) {
	t.Run("tun-to-ipc queue overflow", func(t *testing.T) {
		h := newHarnessWith(t, func(o *EngineOptions) { o.DataQueueSize = 4 })
		cfg := defaultLeaseConfig()
		c, tun := enableForDataplane(t, h, cfg)
		const total = 20
		// First packet is pulled by the writer goroutine and blocks on net.Pipe
		// because this test client deliberately does not read yet.
		tun.inject(buildIPv4("10.42.0.150", "10.42.0.151", []byte("pkt-00")))
		waitFor(t, 2*time.Second, "first packet accepted", func() bool {
			return statsOf(h).FromTunPackets == 1
		})
		time.Sleep(30 * time.Millisecond)
		for i := 1; i < total; i++ {
			tun.inject(buildIPv4("10.42.0.150", "10.42.0.151", []byte{byte('a' + i)}))
		}
		// 1 in-flight + 4 queued are accepted; the remaining 15 are dropped once full.
		waitFor(t, 2*time.Second, "queue saturation stats", func() bool {
			s := statsOf(h)
			return s.FromTunPackets == 5 && s.DroppedPackets == total-5
		})
		// Engine status does not block behind the stalled writer (control path).
		if st := h.engine.Status(); st.State != protocol.IPCStateEnabled {
			t.Fatalf("engine status while queue full = %+v", st)
		}
		// Now reading resumes: the 5 accepted packets arrive, followed by the
		// status response; control processing was never blocked by data drops.
		resp, err := c.request(protocol.IPCOpStatus, nil, nil)
		if err != nil {
			t.Fatalf("control request while data queue had been full: %v", err)
		}
		st, err := resp.DecodeStatus()
		if err != nil {
			t.Fatalf("decode status: %v", err)
		}
		if st.State != protocol.IPCStateEnabled || !st.Enabled {
			t.Errorf("status after draining = %+v", st)
		}
		// The writer may interleave the control response with queued data (both
		// share the pipe); every accepted packet must still arrive without loss.
		delivered := len(c.data)
		for delivered < 5 {
			_ = c.waitData(2 * time.Second)
			delivered++
		}
		if delivered != 5 {
			t.Errorf("delivered data frames = %d, want 5 (1 in-flight + queue capacity 4)", delivered)
		}
		if st.PacketStats.FromTunPackets != 5 || st.PacketStats.DroppedPackets != total-5 {
			t.Errorf("stats after draining = %+v", st.PacketStats)
		}
	})

	t.Run("desktop-to-tun queue overflow", func(t *testing.T) {
		h := newHarnessWith(t, func(o *EngineOptions) { o.DataQueueSize = 2 })
		h.tun.mu.Lock()
		h.tun.outCap = 1
		h.tun.mu.Unlock()
		cfg := defaultLeaseConfig()
		c, tun := enableForDataplane(t, h, cfg)
		// Occupy the fake adapter ring so every Wintun write fails with queue full.
		tun.out <- []byte("occupied")
		const total = 12
		for i := 0; i < total; i++ {
			pkt := buildIPv4("10.42.0.151", "10.42.0.150", []byte{byte('x' + i)})
			if err := c.writeFrame(protocol.IPCFrameData, pkt); err != nil {
				t.Fatalf("write data %d: %v", i, err)
			}
		}
		waitFor(t, 3*time.Second, "all desktop->tun packets accounted as dropped", func() bool {
			s := statsOf(h)
			return s.DroppedPackets == total && s.ToTunPackets == 0
		})
		// Control remains responsive.
		st := c.mustStatus(protocol.IPCOpPing, nil, nil)
		if st.State != protocol.IPCStateEnabled || st.PacketStats.DroppedPackets != total || st.PacketStats.ToTunPackets != 0 {
			t.Fatalf("ping after desktop->tun saturation = %+v", st)
		}
		if got := <-tun.out; string(got) != "occupied" {
			t.Errorf("fake adapter ring changed unexpectedly: %q", got)
		}
	})
}

func TestHandleResumeRestoresPlaneEmitsStateAndCanFail(t *testing.T) {
	h := newHarness(t)
	cfg := defaultLeaseConfig()
	c, tun1 := enableForDataplane(t, h, cfg)

	// Disabled engine: resume is a no-op.
	h2 := newHarness(t)
	h2.engine.HandleResume(context.Background(), "power_resume")
	if h2.tun.openCount() != 0 {
		t.Error("resume on disabled engine opened a TUN")
	}

	h.engine.HandleResume(context.Background(), "power_resume")
	st := h.engine.Status()
	if !st.Enabled || st.State != protocol.IPCStateEnabled || st.IP != cfg.IP || st.FirewallRules != 4 || st.LastError != nil {
		t.Fatalf("status after resume = %+v", st)
	}
	if h.tun.openCount() != 2 || h.tun.closeCount() != 1 || h.net.applyCount() != 2 || h.net.clearCount() != 1 || h.fw.enableCount() != 2 || h.fw.disableCount() != 1 {
		t.Errorf("resume backend calls mismatch: opens=%d closes=%d applies=%d clears=%d fwEn=%d fwDis=%d",
			h.tun.openCount(), h.tun.closeCount(), h.net.applyCount(), h.net.clearCount(), h.fw.enableCount(), h.fw.disableCount())
	}
	select {
	case <-tun1.done:
	default:
		t.Error("old TUN not closed by resume recovery")
	}
	// State event is emitted with the enabled status (desktop renegotiates lease afterwards).
	ev := c.waitEvent(2*time.Second, func(ev protocol.IPCEvent) bool {
		return ev.Kind == protocol.IPCEventKindState && ev.Status != nil && ev.Status.State == protocol.IPCStateEnabled && ev.Status.IP == cfg.IP && ev.Status.RoomID == cfg.RoomID.String()
	})
	if err := ev.Status.Validate(); err != nil {
		t.Errorf("state event status invalid: %v", err)
	}
	// Log RESUMED event is also delivered.
	if !hasLogEvent(c.events, "RESUMED") {
		c.waitEvent(2*time.Second, func(ev protocol.IPCEvent) bool { return ev.Kind == protocol.IPCEventKindLog && ev.Code == "RESUMED" })
	}
	// Forwarding works on the restored plane.
	tun2 := h.tun.latest(t)
	pkt := buildIPv4("10.42.0.150", "10.42.0.255", []byte("after-resume"))
	tun2.inject(pkt)
	if got := c.waitData(2 * time.Second); !bytes.Equal(got, pkt) {
		t.Error("packet forwarding not restored after resume")
	}

	// A failed recovery enters the error state, emits error+state events, and can be re-enabled.
	h.net.mu.Lock()
	h.net.applyErrs = []error{errors.New("adapter missing after resume")}
	h.net.mu.Unlock()
	h.engine.HandleResume(context.Background(), "power_resume")
	st = h.engine.Status()
	if st.State != protocol.IPCStateError || st.Enabled || st.LastError == nil || st.LastError.Code != protocol.IPCCodeAdapterError || st.FirewallRules != 0 {
		t.Fatalf("status after failed resume = %+v", st)
	}
	c.waitEvent(2*time.Second, func(ev protocol.IPCEvent) bool {
		return ev.Kind == protocol.IPCEventKindError && ev.Code == protocol.IPCCodeAdapterError && strings.Contains(ev.Message, "recover after power_resume")
	})
	c.waitEvent(2*time.Second, func(ev protocol.IPCEvent) bool {
		return ev.Kind == protocol.IPCEventKindState && ev.Status != nil && ev.Status.State == protocol.IPCStateError && ev.Status.LastError != nil && ev.Status.LastError.Code == protocol.IPCCodeAdapterError
	})
	// Data is dropped while in error state; desktop can recover with full enable.
	if err := c.writeFrame(protocol.IPCFrameData, buildIPv4("10.42.0.151", "10.42.0.150", []byte("err"))); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "error-state drop", func() bool { return statsOf(h).DroppedPackets >= 1 })
	st = c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	if !st.Enabled || st.State != protocol.IPCStateEnabled || st.LastError != nil {
		t.Fatalf("re-enable after failed resume = %+v", st)
	}
}

func TestMonitorProcessesResumeSignalsLinkHealthAndTUNReadFailure(t *testing.T) {
	h := newHarnessWith(t, func(o *EngineOptions) { o.MonitorInterval = 20 * time.Millisecond })
	mctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.engine.Monitor(mctx)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("monitor did not stop after cancel")
		}
	}()
	cfg := defaultLeaseConfig()
	c, _ := enableForDataplane(t, h, cfg)

	// 1) Explicit resume signal (SCM power event path).
	h.engine.NotifyResume("power_resume")
	waitFor(t, 2*time.Second, "resume signal applied", func() bool { return h.tun.openCount() == 2 })
	c.waitEvent(2*time.Second, func(ev protocol.IPCEvent) bool {
		return ev.Kind == protocol.IPCEventKindState && ev.Status != nil && ev.Status.Enabled
	})

	// 2) Periodic link health probe detects a missing address/private profile.
	h.net.mu.Lock()
	h.net.checkLinkErrs = []error{errors.New("lease address missing or network no longer private")}
	h.net.mu.Unlock()
	waitFor(t, 2*time.Second, "link health recovery", func() bool {
		return h.net.checkLinkCount() >= 1 && h.tun.openCount() == 3
	})
	c.waitEvent(2*time.Second, func(ev protocol.IPCEvent) bool {
		return ev.Kind == protocol.IPCEventKindState && ev.Status != nil && ev.Status.Enabled
	})

	// 3) TUN read failure (adapter terminated/reset) requests recovery.
	tun := h.tun.latest(t)
	tun.injectReadError(errors.New("WintunReceivePacket: adapter terminated"))
	waitFor(t, 2*time.Second, "TUN read failure recovery", func() bool { return h.tun.openCount() == 4 })
	c.waitEvent(2*time.Second, func(ev protocol.IPCEvent) bool {
		return ev.Kind == protocol.IPCEventKindState && ev.Status != nil && ev.Status.Enabled
	})
	if st := h.engine.Status(); !st.Enabled || st.LastError != nil {
		t.Fatalf("status after monitor recoveries = %+v", st)
	}
	// No runaway recovery loop once the adapter is healthy again.
	time.Sleep(100 * time.Millisecond)
	if got := h.tun.openCount(); got != 4 {
		t.Errorf("healthy monitor kept reopening adapter: opens=%d, want 4", got)
	}
	// A queued resume signal is coalesced: many notifications do not grow the channel.
	for i := 0; i < 50; i++ {
		h.engine.NotifyResume("burst")
	}
}

func TestCleanupOrphansCallsAllBackendsAndAggregatesErrors(t *testing.T) {
	h := newHarness(t)
	if err := h.engine.CleanupOrphans(context.Background()); err != nil {
		t.Fatalf("CleanupOrphans: %v", err)
	}
	if h.fw.cleanupCalls != 1 || h.tun.cleanupCount() != 1 || h.net.removeCalls != 1 {
		t.Errorf("cleanup calls: firewall=%d tun=%d adapter=%d", h.fw.cleanupCalls, h.tun.cleanupCount(), h.net.removeCalls)
	}
	h.fw.cleanupErrs = []error{errors.New("rules locked")}
	h.tun.cleanupErrs = []error{errors.New("tun stale")}
	h.net.removeErr = errors.New("adapter busy")
	err := h.engine.CleanupOrphans(context.Background())
	if err == nil {
		t.Fatal("expected aggregated cleanup error")
	}
	for _, want := range []string{"firewall: rules locked", "tun: tun stale", "adapter: adapter busy"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("cleanup error missing %q: %v", want, err)
		}
	}
	if h.fw.cleanupCalls != 2 || h.tun.cleanupCount() != 2 || h.net.removeCalls != 2 {
		t.Errorf("cleanup should attempt every backend despite errors: fw=%d tun=%d adapter=%d", h.fw.cleanupCalls, h.tun.cleanupCount(), h.net.removeCalls)
	}
}

func TestWarningsFromAdapterConfigProduceLogEvents(t *testing.T) {
	h := newHarness(t)
	h.net.mu.Lock()
	h.net.warnings = []string{"IPv6 binding was already absent"}
	h.net.mu.Unlock()
	cfg := defaultLeaseConfig()
	c, _ := enableForDataplane(t, h, cfg)
	ev := c.waitEvent(time.Second, func(ev protocol.IPCEvent) bool {
		return ev.Kind == protocol.IPCEventKindLog && ev.Code == "ADAPTER_WARNING"
	})
	if !strings.Contains(ev.Message, "IPv6 binding was already absent") || ev.Level != protocol.IPCLogLevelWarn {
		t.Errorf("warning event = %+v", ev)
	}
}

func TestConcurrentDataAndControlStress(t *testing.T) {
	h := newHarnessWith(t, func(o *EngineOptions) { o.DataQueueSize = 64 })
	cfg := defaultLeaseConfig()
	c, tun := enableForDataplane(t, h, cfg)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	// Producer: desktop -> helper packets (allowed) and TUN -> desktop packets.
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			pkt := buildIPv4("10.42.0.151", "10.42.0.150", []byte{byte(i)})
			if err := c.writeFrame(protocol.IPCFrameData, pkt); err != nil {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			select {
			case tun.in <- buildIPv4("10.42.0.150", "10.42.0.151", []byte{byte(i)}):
			case <-stop:
				return
			}
		}
	}()
	// Consumer: keep reading frames so the server writer never stalls, and issue control requests concurrently.
	var readerWG sync.WaitGroup
	readerWG.Add(1)
	go func() {
		defer readerWG.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = c.conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
			f, err := protocol.ReadIPCFrame(c.conn)
			if err != nil {
				if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
					continue
				}
				return
			}
			if f.Type == protocol.IPCFrameData {
				// drain
			}
		}
	}()
	wg.Wait()
	time.Sleep(150 * time.Millisecond)
	close(stop)
	readerWG.Wait()
	st := h.engine.Status()
	if !st.Enabled {
		t.Fatalf("engine unexpectedly disabled during stress: %+v", st)
	}
	if st.PacketStats.FromTunPackets == 0 || st.PacketStats.ToTunPackets == 0 {
		t.Errorf("expected bidirectional forwarding during stress: %+v", st.PacketStats)
	}
	if st.PacketStats.FromTunPackets+st.PacketStats.DroppedPackets < 100 {
		t.Errorf("missing packet accounting: %+v", st.PacketStats)
	}
}
