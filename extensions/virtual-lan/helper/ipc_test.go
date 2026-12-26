package vlanhelper

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

func hasLogEvent(events []protocol.IPCEvent, code string) bool {
	for _, ev := range events {
		if ev.Kind == protocol.IPCEventKindLog && ev.Code == code {
			return true
		}
	}
	return false
}

func findEvent(events []protocol.IPCEvent, kind, code string, state string) bool {
	for _, ev := range events {
		if ev.Kind != kind {
			continue
		}
		if code != "" && ev.Code != code {
			continue
		}
		if state != "" && (ev.Status == nil || ev.Status.State != state) {
			continue
		}
		return true
	}
	return false
}

func TestIPCHandshakeAckAndRejections(t *testing.T) {
	h := newHarness(t)

	// Valid HELLO gets a contract-valid HELLO_ACK with a clean disabled status.
	c := h.connect()
	ack := c.mustHello()
	if ack.Version != protocol.VLANIPCVersion || ack.HelperVersion != "1.0.0" || ack.ServiceName != protocol.VLANServiceName {
		t.Fatalf("HELLO_ACK = %+v", ack)
	}
	if ack.Status.State != protocol.IPCStateDisabled || ack.Status.Enabled || ack.Status.FirewallRules != 0 || !ack.Status.DiscoveryFirewall {
		t.Fatalf("new session must start clean disabled with default discovery option: %+v", ack.Status)
	}
	if err := ack.Status.Validate(); err != nil {
		t.Fatalf("HELLO_ACK status invalid: %v", err)
	}
	if ack.Status.AdapterName != "" || ack.Status.IP != "" || ack.Status.RoomID != "" {
		t.Errorf("disabled status must not carry lease fields: %+v", ack.Status)
	}

	// status and ping are available while disabled.
	for _, op := range []string{protocol.IPCOpStatus, protocol.IPCOpPing} {
		st := c.mustStatus(op, nil, nil)
		if st.State != protocol.IPCStateDisabled || st.Enabled || st.FirewallRules != 0 {
			t.Errorf("%s status = %+v", op, st)
		}
	}

	// Unknown op -> UNSUPPORTED_OP (no state change); malformed request fields -> BAD_REQUEST/INVALID_CONFIG.
	c.mustFail("renew", nil, nil, protocol.IPCCodeUnsupportedOp)
	c.mustFail("ENABLE", nil, nil, protocol.IPCCodeUnsupportedOp)
	c.mustFail(protocol.IPCOpEnable, nil, nil, protocol.IPCCodeBadRequest)
	c.mustFail(protocol.IPCOpUpdateLease, nil, nil, protocol.IPCCodeBadRequest)
	c.mustFail(protocol.IPCOpConfigure, nil, nil, protocol.IPCCodeBadRequest)
	cfg := defaultLeaseConfig()
	c.mustFail(protocol.IPCOpDisable, &cfg, nil, protocol.IPCCodeBadRequest)
	c.mustFail(protocol.IPCOpStatus, nil, &protocol.IPCOptions{}, protocol.IPCCodeBadRequest)
	c.mustFail(protocol.IPCOpPing, &cfg, nil, protocol.IPCCodeBadRequest)
	badCfg := defaultLeaseConfig()
	badCfg.IP = "10.43.0.1"
	c.mustFail(protocol.IPCOpEnable, &badCfg, nil, protocol.IPCCodeInvalidConfig)
	badCfg = defaultLeaseConfig()
	badCfg.MTU = 1500
	c.mustFail(protocol.IPCOpEnable, &badCfg, nil, protocol.IPCCodeInvalidConfig)
	// None of the rejected requests may touch the backend.
	if h.tun.opens != 0 || h.net.applyCount() != 0 || h.fw.enableCount() != 0 {
		t.Errorf("rejected requests touched backend: opens=%d applies=%d fwEnables=%d", h.tun.opens, h.net.applyCount(), h.fw.enableCount())
	}

	// Zero request id -> BAD_REQUEST response; connection stays usable.
	if err := c.writeFrame(protocol.IPCFrameRequest, []byte(`{"id":0,"op":"status"}`)); err != nil {
		t.Fatalf("write zero-id request: %v", err)
	}
	raw, err := c.readFrame(time.Second)
	if err != nil || raw.Type != protocol.IPCFrameResponse {
		t.Fatalf("zero-id response: %v %v", raw.Type, err)
	}
	resp, err := protocol.ParseIPCResponse(raw.Payload)
	if err != nil || resp.ID != 0 || resp.OK || resp.Error == nil || resp.Error.Code != protocol.IPCCodeBadRequest {
		t.Fatalf("zero-id decoded response = %+v, %v", resp, err)
	}
	// Unknown op is classified before id validation: UNSUPPORTED_OP even with id 0.
	if err := c.writeFrame(protocol.IPCFrameRequest, []byte(`{"id":0,"op":"bogus"}`)); err != nil {
		t.Fatalf("write zero-id unknown-op request: %v", err)
	}
	raw, err = c.readFrame(time.Second)
	if err != nil || raw.Type != protocol.IPCFrameResponse {
		t.Fatalf("zero-id unknown-op response: %v %v", raw.Type, err)
	}
	resp, err = protocol.ParseIPCResponse(raw.Payload)
	if err != nil || resp.ID != 0 || resp.OK || resp.Error == nil || resp.Error.Code != protocol.IPCCodeUnsupportedOp {
		t.Fatalf("zero-id unknown-op response = %+v, %v", resp, err)
	}
	// Type-mismatched JSON (valid JSON, wrong field type) -> BAD_REQUEST id=0.
	if err := c.writeFrame(protocol.IPCFrameRequest, []byte(`{"id":9,"op":123}`)); err != nil {
		t.Fatalf("write mistyped request: %v", err)
	}
	raw, err = c.readFrame(time.Second)
	if err != nil || raw.Type != protocol.IPCFrameResponse {
		t.Fatalf("mistyped response: %v %v", raw.Type, err)
	}
	resp, _ = protocol.ParseIPCResponse(raw.Payload)
	if resp == nil || resp.OK || resp.Error == nil || resp.Error.Code != protocol.IPCCodeBadRequest {
		t.Fatalf("mistyped response = %+v", resp)
	}
	if st := c.mustStatus(protocol.IPCOpStatus, nil, nil); st.State != protocol.IPCStateDisabled {
		t.Fatalf("connection unusable after BAD_REQUEST: %+v", st)
	}

	// A second HELLO after handshake is a protocol violation: connection closes and state cleans.
	if err := c.sendJSON(protocol.IPCFrameHello, protocol.IPCHello{Version: 1, ClientVersion: "0.2.5"}); err != nil {
		t.Fatalf("send second hello: %v", err)
	}
	if _, err := c.readFrame(500 * time.Millisecond); err == nil {
		t.Fatal("expected connection close after second HELLO")
	}
}

func TestIPCHandshakeRejectsBadFirstFrames(t *testing.T) {
	h := newHarness(t)

	// First frame not HELLO -> closed.
	c := h.connect()
	if err := c.writeFrame(protocol.IPCFrameRequest, []byte(`{"id":1,"op":"status"}`)); err == nil {
		if _, err := c.readFrame(500 * time.Millisecond); err == nil {
			t.Error("expected close when first frame is not HELLO")
		}
	}
	// DATA as first frame -> closed, nothing forwarded.
	c2 := h.connect()
	if err := c2.writeFrame(protocol.IPCFrameData, buildIPv4("10.42.0.150", "10.42.0.151", []byte("x"))); err == nil {
		if _, err := c2.readFrame(500 * time.Millisecond); err == nil {
			t.Error("expected close when first frame is DATA")
		}
	}
	// Unsupported HELLO version.
	c3 := h.connect()
	if err := c3.sendJSON(protocol.IPCFrameHello, protocol.IPCHello{Version: 2, ClientVersion: "0.2.5"}); err == nil {
		if _, err := c3.readFrame(500 * time.Millisecond); err == nil {
			t.Error("expected close for unsupported HELLO version")
		}
	}
	// Invalid HELLO client_version.
	c4 := h.connect()
	if err := c4.sendJSON(protocol.IPCFrameHello, protocol.IPCHello{Version: 1, ClientVersion: "bad version!"}); err == nil {
		if _, err := c4.readFrame(500 * time.Millisecond); err == nil {
			t.Error("expected close for invalid HELLO client_version")
		}
	}
	// Raw frame with invalid JSON after valid header -> codec error closes pipe.
	c5 := h.connect()
	hdr := []byte{protocol.VLANIPCVersion, byte(protocol.IPCFrameHello), 0, 0, 0, 0, 0, 5}
	payload := []byte(`{"x":`)
	_, _ = c5.conn.Write(append(hdr, payload...))
	if _, err := c5.readFrame(500 * time.Millisecond); err == nil {
		t.Error("expected close for invalid JSON HELLO payload")
	}
	if h.tun.opens != 0 || h.engine.Status().State != protocol.IPCStateDisabled {
		t.Errorf("bad handshakes changed engine state: %+v", h.engine.Status())
	}
}

func TestIPCHandshakeTimeout(t *testing.T) {
	h := newHarnessWith(t, func(o *EngineOptions) { o.HandshakeTimeout = 60 * time.Millisecond })
	c := h.connect()
	start := time.Now()
	_, err := c.readFrame(time.Second)
	if err == nil {
		t.Fatal("silent client should be disconnected after handshake timeout")
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Errorf("handshake closed too early (%v)", elapsed)
	}
	// Server remains available for a well-behaved client.
	c2 := h.connect()
	if ack := c2.mustHello(); ack.Status.State != protocol.IPCStateDisabled {
		t.Fatalf("second client status = %+v", ack.Status)
	}
}

func TestIPCPendingHandshakeDoesNotDisturbActiveSession(t *testing.T) {
	h := newHarnessWith(t, func(o *EngineOptions) { o.HandshakeTimeout = 250 * time.Millisecond })
	c := h.connect()
	c.mustHello()
	cfg := defaultLeaseConfig()
	if st := c.mustStatus(protocol.IPCOpEnable, &cfg, nil); !st.Enabled {
		t.Fatalf("enable failed: %+v", st)
	}
	// Invalid new connection: must not evict the active session.
	bad := h.connect()
	_ = bad.sendJSON(protocol.IPCFrameHello, protocol.IPCHello{Version: 9, ClientVersion: "0.2.5"})
	if _, err := bad.readFrame(500 * time.Millisecond); err == nil {
		t.Fatal("invalid handshake should be closed")
	}
	// Silent new connection: timeout closes only that connection.
	silent := h.connect()
	if _, err := silent.readFrame(time.Second); err == nil {
		t.Fatal("silent pending connection should time out")
	}
	if st := c.mustStatus(protocol.IPCOpStatus, nil, nil); !st.Enabled || st.State != protocol.IPCStateEnabled {
		t.Fatalf("active session disturbed by pending connections: %+v", st)
	}
	if h.tun.closeCount() != 0 || h.fw.disableCount() != 0 {
		t.Errorf("active session backend was torn down by unrelated connections")
	}
}

func TestIPCEnableDisableUpdateConfigureLifecycle(t *testing.T) {
	h := newHarness(t)
	c := h.connect()
	c.mustHello()
	cfg := defaultLeaseConfig()

	// Enable (default discovery firewall true).
	st := c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	if st.State != protocol.IPCStateEnabled || !st.Enabled || st.AdapterName != protocol.VLANAdapterName ||
		st.NetworkID != cfg.NetworkID.String() || st.RoomID != cfg.RoomID.String() || st.IP != cfg.IP ||
		st.PrefixLen != 24 || st.Subnet != cfg.Subnet || st.MTU != 1400 ||
		!st.DiscoveryFirewall || st.FirewallRules != 4 || st.LastError != nil || st.UpdatedAt == 0 {
		t.Fatalf("enabled status = %+v", st)
	}
	if !hasLogEvent(c.events, "ENABLED") {
		t.Errorf("enable did not emit ENABLED log event; events=%+v", c.events)
	}
	if h.tun.openCount() != 1 || h.tun.lastAlias != protocol.VLANAdapterName || h.tun.lastAlias != h.engine.Alias() {
		t.Errorf("TUN open mismatch: count=%d alias=%q", h.tun.openCount(), h.tun.lastAlias)
	}
	if h.net.applyCount() != 1 || h.net.lastAlias != protocol.VLANAdapterName {
		t.Errorf("IPv4 apply mismatch: count=%d alias=%q", h.net.applyCount(), h.net.lastAlias)
	}
	if h.net.applies[0].cfg != cfg {
		t.Errorf("applied config = %+v, want %+v", h.net.applies[0].cfg, cfg)
	}
	if h.fw.enableCount() != 1 || h.fw.lastEnable().alias != protocol.VLANAdapterName || h.fw.lastEnable().cfg != cfg || !h.fw.lastEnable().discovery {
		t.Errorf("firewall enable calls = %+v", h.fw.enables)
	}
	tun1 := h.tun.latest(t)

	// Enable is idempotent: tears down and reapplies with full config.
	st = c.mustStatus(protocol.IPCOpEnable, &cfg, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(false)})
	if !st.Enabled || st.DiscoveryFirewall || st.FirewallRules != 2 {
		t.Fatalf("re-enable with discovery=false status = %+v", st)
	}
	if h.tun.openCount() != 2 || h.tun.closeCount() != 1 || h.fw.disableCount() != 1 || h.net.clearCount() != 1 || h.net.clearList()[0] != cfg.IP {
		t.Errorf("re-enable teardown mismatch: opens=%d closes=%d fwDisable=%d clears=%v", h.tun.openCount(), h.tun.closeCount(), h.fw.disableCount(), h.net.clears)
	}
	select {
	case <-tun1.done:
	default:
		t.Error("previous TUN was not closed on re-enable")
	}
	c.mustStatus(protocol.IPCOpStatus, nil, nil) // noop sanity
	if h.fw.lastEnable().discovery {
		t.Error("latest firewall enable should have discovery=false")
	}

	// update_lease replaces IP/MTU and rebuilds rules with current options.
	cfg2 := testLeaseConfig("10.42.0.160", 24, "10.42.0.0/24", 1280)
	st = c.mustStatus(protocol.IPCOpUpdateLease, &cfg2, nil)
	if !st.Enabled || st.IP != "10.42.0.160" || st.MTU != 1280 || st.FirewallRules != 2 || st.DiscoveryFirewall {
		t.Fatalf("update_lease status = %+v", st)
	}
	if len(h.net.applies) != 3 || h.net.applies[2].cfg != cfg2 || h.tun.openCount() != 3 || h.fw.lastEnable().cfg != cfg2 || h.fw.lastEnable().discovery {
		t.Errorf("update_lease backend calls mismatch: opens=%d applies=%+v fw=%+v", h.tun.openCount(), h.net.applies, h.fw.lastEnable())
	}

	// configure discovery=true rebuilds to 4 rules.
	st = c.mustStatus(protocol.IPCOpConfigure, nil, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(true)})
	if !st.Enabled || !st.DiscoveryFirewall || st.FirewallRules != 4 || st.IP != "10.42.0.160" {
		t.Fatalf("configure(true) status = %+v", st)
	}
	if h.fw.enableCount() != 4 || !h.fw.lastEnable().discovery {
		t.Errorf("configure did not reapply firewall: %+v", h.fw.enables)
	}
	// configure with nil field keeps current value and does not churn the backend.
	opensBefore := h.tun.openCount()
	st = c.mustStatus(protocol.IPCOpConfigure, nil, &protocol.IPCOptions{})
	if !st.Enabled || !st.DiscoveryFirewall || st.FirewallRules != 4 || h.tun.openCount() != opensBefore {
		t.Errorf("configure nil field should be a no-op: status=%+v opens=%d", st, h.tun.openCount())
	}
	// configure(false) -> 2 rules; repeating same value is a no-op.
	st = c.mustStatus(protocol.IPCOpConfigure, nil, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(false)})
	if st.DiscoveryFirewall || st.FirewallRules != 2 {
		t.Fatalf("configure(false) status = %+v", st)
	}
	opensBefore = h.tun.openCount()
	st = c.mustStatus(protocol.IPCOpConfigure, nil, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(false)})
	if st.DiscoveryFirewall || st.FirewallRules != 2 || h.tun.openCount() != opensBefore {
		t.Errorf("idempotent configure(false) should not reapply: opens=%d->%d", opensBefore, h.tun.openCount())
	}

	// disable tears down; keeps discovery option for a later enable.
	clearsBefore := h.net.clearCount()
	closesBefore := h.tun.closeCount()
	st = c.mustStatus(protocol.IPCOpDisable, nil, nil)
	if st.State != protocol.IPCStateDisabled || st.Enabled || st.FirewallRules != 0 || st.DiscoveryFirewall ||
		st.AdapterName != "" || st.IP != "" || st.RoomID != "" || st.LastError != nil {
		t.Fatalf("disable status = %+v", st)
	}
	if h.net.clearCount() != clearsBefore+1 || h.tun.closeCount() != closesBefore+1 || h.fw.disableCount() == 0 {
		t.Errorf("disable cleanup mismatch: clears=%d closes=%d fwDisables=%d", h.net.clearCount(), h.tun.closeCount(), h.fw.disableCount())
	}
	// second disable is idempotent and does not call backend again.
	fwDis := h.fw.disableCount()
	st = c.mustStatus(protocol.IPCOpDisable, nil, nil)
	if st.State != protocol.IPCStateDisabled || h.fw.disableCount() != fwDis || h.net.clearCount() != clearsBefore+1 {
		t.Errorf("repeated disable not idempotent: status=%+v", st)
	}
	// options retained across disable; enable without options keeps discovery=false.
	st = c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	if !st.Enabled || st.DiscoveryFirewall || st.FirewallRules != 2 {
		t.Errorf("enable after disable should keep discovery=false: %+v", st)
	}
	// A fresh connection always resets run options to default and cleans old state.
	c2 := h.connect()
	ack := c2.mustHello()
	if ack.Status.State != protocol.IPCStateDisabled || ack.Status.FirewallRules != 0 || !ack.Status.DiscoveryFirewall {
		t.Fatalf("new session ack not clean/default: %+v", ack.Status)
	}
	st = c2.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	if !st.Enabled || !st.DiscoveryFirewall || st.FirewallRules != 4 {
		t.Errorf("new session enable status = %+v", st)
	}
}

func TestIPCEnableAdapterFailuresRollBackAndEmitEvents(t *testing.T) {
	tests := []struct {
		name        string
		arrange     func(h *harness)
		wantCode    string
		wantMessage string
	}{
		{
			name: "tun open failure",
			arrange: func(h *harness) {
				h.tun.openErrs = []error{errors.New("load official wintun.dll: The specified module could not be found")}
			},
			wantCode:    protocol.IPCCodeAdapterError,
			wantMessage: "open virtual adapter",
		},
		{
			name:        "ipv4 config failure",
			arrange:     func(h *harness) { h.net.applyErrs = []error{errors.New("adapter set MTU failed")} },
			wantCode:    protocol.IPCCodeAdapterError,
			wantMessage: "configure virtual adapter",
		},
		{
			name:        "firewall failure",
			arrange:     func(h *harness) { h.fw.enableErrs = []error{errors.New("firewall add rule failed: Access is denied")} },
			wantCode:    protocol.IPCCodeFirewallError,
			wantMessage: "apply firewall policy",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			c := h.connect()
			c.mustHello()
			tc.arrange(h)
			cfg := defaultLeaseConfig()
			ipcErr := c.mustFail(protocol.IPCOpEnable, &cfg, nil, tc.wantCode)
			if !strings.Contains(ipcErr.Message, tc.wantMessage) {
				t.Errorf("error message %q missing context %q", ipcErr.Message, tc.wantMessage)
			}
			st := c.mustStatus(protocol.IPCOpStatus, nil, nil)
			if st.State != protocol.IPCStateError || st.Enabled || st.LastError == nil || st.LastError.Code != tc.wantCode || st.FirewallRules != 0 || st.AdapterName != "" {
				t.Fatalf("status after failure = %+v", st)
			}
			c.waitEvent(time.Second, func(ev protocol.IPCEvent) bool {
				return ev.Kind == protocol.IPCEventKindError && ev.Code == tc.wantCode && strings.Contains(ev.Message, tc.wantMessage)
			})
			c.waitEvent(time.Second, func(ev protocol.IPCEvent) bool {
				return ev.Kind == protocol.IPCEventKindState && ev.Status != nil && ev.Status.State == protocol.IPCStateError && ev.Status.LastError != nil && ev.Status.LastError.Code == tc.wantCode
			})
			// No forwarding plane remains after rollback.
			if h.engine.Status().Enabled {
				t.Error("engine is forwarding after failed enable")
			}
			if tc.wantCode == protocol.IPCCodeAdapterError {
				if h.fw.enableCount() != 0 {
					t.Errorf("firewall must not be applied after adapter failure")
				}
			}
			if tc.wantCode == protocol.IPCCodeFirewallError {
				if h.net.clearCount() == 0 || h.tun.closeCount() == 0 || h.fw.disableCount() == 0 {
					t.Errorf("firewall failure rollback incomplete: clears=%d closes=%d fwDisables=%d", h.net.clearCount(), h.tun.closeCount(), h.fw.disableCount())
				}
			}
			// Same session can recover with a clean enable.
			st = c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
			if !st.Enabled || st.State != protocol.IPCStateEnabled || st.FirewallRules != 4 || st.LastError != nil {
				t.Fatalf("recovery enable status = %+v", st)
			}
		})
	}
}

func TestIPCUpdateConfigureFailuresRollBackToErrorState(t *testing.T) {
	t.Run("update_lease failure", func(t *testing.T) {
		h := newHarness(t)
		c := h.connect()
		c.mustHello()
		cfg := defaultLeaseConfig()
		c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
		h.net.applyErrs = []error{errors.New("adapter configure failed")}
		cfg2 := testLeaseConfig("10.42.0.170", 24, "10.42.0.0/24", 1400)
		c.mustFail(protocol.IPCOpUpdateLease, &cfg2, nil, protocol.IPCCodeAdapterError)
		st := c.mustStatus(protocol.IPCOpStatus, nil, nil)
		if st.State != protocol.IPCStateError || st.Enabled || st.LastError == nil || st.LastError.Code != protocol.IPCCodeAdapterError || st.FirewallRules != 0 {
			t.Fatalf("status after failed update_lease = %+v", st)
		}
		if h.tun.closeCount() < 1 || h.fw.disableCount() < 1 || h.net.clearCount() < 1 {
			t.Errorf("failed update_lease did not tear down previous plane: closes=%d fwDisables=%d clears=%d", h.tun.closeCount(), h.fw.disableCount(), h.net.clearCount())
		}
		// status and ping still work in error state; disable from error -> disabled.
		c.mustStatus(protocol.IPCOpPing, nil, nil)
		st = c.mustStatus(protocol.IPCOpDisable, nil, nil)
		if st.State != protocol.IPCStateDisabled || st.LastError != nil {
			t.Fatalf("disable from error = %+v", st)
		}
	})

	t.Run("configure failure restores previous option", func(t *testing.T) {
		h := newHarness(t)
		c := h.connect()
		c.mustHello()
		cfg := defaultLeaseConfig()
		c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
		h.net.applyErrs = []error{errors.New("rebuild failed")}
		c.mustFail(protocol.IPCOpConfigure, nil, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(false)}, protocol.IPCCodeAdapterError)
		st := c.mustStatus(protocol.IPCOpStatus, nil, nil)
		if st.State != protocol.IPCStateError || st.Enabled || !st.DiscoveryFirewall || st.FirewallRules != 0 || st.LastError == nil {
			t.Fatalf("status after failed configure = %+v (discovery option should revert to previous true)", st)
		}
		// update_lease/configure while in error state -> NOT_ENABLED.
		c.mustFail(protocol.IPCOpUpdateLease, &cfg, nil, protocol.IPCCodeNotEnabled)
		c.mustFail(protocol.IPCOpConfigure, nil, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(true)}, protocol.IPCCodeNotEnabled)
		// Recover via enable; because previous option was restored to true, rules = 4.
		st = c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
		if !st.Enabled || !st.DiscoveryFirewall || st.FirewallRules != 4 {
			t.Errorf("recovery status = %+v", st)
		}
	})

	t.Run("cleanup failure on disable reports error state", func(t *testing.T) {
		h := newHarness(t)
		c := h.connect()
		c.mustHello()
		cfg := defaultLeaseConfig()
		c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
		h.fw.disableErrs = []error{errors.New("firewall rule removal denied")}
		ipcErr := c.mustFail(protocol.IPCOpDisable, nil, nil, protocol.IPCCodeFirewallError)
		if !strings.Contains(ipcErr.Message, "firewall rule removal denied") {
			t.Errorf("cleanup error message = %q", ipcErr.Message)
		}
		st := c.mustStatus(protocol.IPCOpStatus, nil, nil)
		if st.State != protocol.IPCStateError || st.Enabled || st.LastError == nil || st.LastError.Code != protocol.IPCCodeFirewallError || st.FirewallRules != 0 {
			t.Fatalf("status after failed disable cleanup = %+v", st)
		}
		// Forwarding is stopped even though cleanup failed.
		if h.tun.closeCount() < 1 || h.net.clearCount() < 1 {
			t.Errorf("forwarding cleanup skipped after firewall failure")
		}
		// Retrying disable succeeds once cleanup works.
		st = c.mustStatus(protocol.IPCOpDisable, nil, nil)
		if st.State != protocol.IPCStateDisabled || st.LastError != nil {
			t.Fatalf("disable retry = %+v", st)
		}
	})

	t.Run("not enabled operations are rejected without side effects", func(t *testing.T) {
		h := newHarness(t)
		c := h.connect()
		c.mustHello()
		cfg := defaultLeaseConfig()
		c.mustFail(protocol.IPCOpUpdateLease, &cfg, nil, protocol.IPCCodeNotEnabled)
		c.mustFail(protocol.IPCOpConfigure, nil, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(false)}, protocol.IPCCodeNotEnabled)
		if h.tun.opens != 0 || h.net.applyCount() != 0 || h.fw.enableCount() != 0 {
			t.Error("NOT_ENABLED request touched backend")
		}
	})
}

func TestIPCDisconnectCleansStateAndAllowsReconnect(t *testing.T) {
	h := newHarness(t)
	c := h.connect()
	c.mustHello()
	cfg := defaultLeaseConfig()
	tun1 := func() *fakeTUN {
		c.mustStatus(protocol.IPCOpEnable, &cfg, nil)
		return h.tun.latest(t)
	}()

	c.close()
	waitFor(t, 2*time.Second, "disconnect cleanup", func() bool {
		return h.engine.Status().State == protocol.IPCStateDisabled && h.tun.closeCount() == 1 && h.fw.disableCount() >= 1 && h.net.clearCount() >= 1
	})
	select {
	case <-tun1.done:
	default:
		t.Error("TUN not closed after IPC disconnect")
	}
	st := h.engine.Status()
	if st.Enabled || st.FirewallRules != 0 || st.LastError != nil || st.AdapterName != "" {
		t.Errorf("status after disconnect = %+v", st)
	}
	if st.PacketStats.FromTunPackets != 0 {
		t.Errorf("unexpected packets")
	}
	// Service keeps serving: reconnect, fresh HELLO gets disabled ack, and enable works again.
	c2 := h.connect()
	ack := c2.mustHello()
	if ack.Status.State != protocol.IPCStateDisabled || ack.Status.FirewallRules != 0 {
		t.Fatalf("reconnect ack = %+v", ack.Status)
	}
	st = c2.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	if !st.Enabled || st.IP != cfg.IP || h.tun.openCount() != 2 {
		t.Fatalf("re-enable after reconnect: status=%+v opens=%d", st, h.tun.openCount())
	}
}

func TestIPCNewSessionEvictsOldAndShutdownCleans(t *testing.T) {
	h := newHarness(t)
	c1 := h.connect()
	c1.mustHello()
	cfg := defaultLeaseConfig()
	c1.mustStatus(protocol.IPCOpEnable, &cfg, nil)
	tun1 := h.tun.latest(t)

	c2 := h.connect()
	ack := c2.mustHello()
	if ack.Status.State != protocol.IPCStateDisabled || ack.Status.Enabled || ack.Status.FirewallRules != 0 || !ack.Status.DiscoveryFirewall {
		t.Fatalf("new session ack = %+v", ack.Status)
	}
	waitFor(t, 2*time.Second, "old plane closed on new session", func() bool {
		return h.tun.closeCount() == 1 && h.fw.disableCount() >= 1 && h.net.clearCount() >= 1
	})
	select {
	case <-tun1.done:
	default:
		t.Error("old TUN still open after new session HELLO")
	}
	// Old connection was closed by the helper and cannot issue requests.
	if err := c1.writeFrame(protocol.IPCFrameRequest, []byte(`{"id":99,"op":"status"}`)); err == nil {
		_ = c1.conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		if f, rerr := protocol.ReadIPCFrame(c1.conn); rerr == nil && f.Type == protocol.IPCFrameResponse {
			t.Error("old session remained usable after being evicted")
		}
	}
	// New session starts disabled and can enable independently.
	st := c2.mustStatus(protocol.IPCOpEnable, &cfg, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(true)})
	if !st.Enabled || st.FirewallRules != 4 || st.IP != cfg.IP {
		t.Fatalf("new session enable = %+v", st)
	}
	// Shutdown (service stop) while enabled must clean up before Serve returns.
	closesBefore := h.tun.closeCount()
	fwDisBefore := h.fw.disableCount()
	h.close()
	if got := h.engine.Status(); got.State != protocol.IPCStateDisabled || got.Enabled || got.FirewallRules != 0 {
		t.Errorf("status after shutdown = %+v", got)
	}
	if h.tun.closeCount() != closesBefore+1 || h.fw.disableCount() != fwDisBefore+1 || h.net.clearCount() < 2 {
		t.Errorf("shutdown cleanup mismatch: closes=%d(was %d) fwDis=%d(was %d) clears=%d", h.tun.closeCount(), closesBefore, h.fw.disableCount(), fwDisBefore, h.net.clearCount())
	}
}

func TestIPCRawFrameWrongResponseDecodeError(t *testing.T) {
	// Guard the test client helper's assumptions: a disabled status is valid JSON.
	var st protocol.IPCStatus = IPCDisabledStatusForTest()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var back protocol.IPCStatus
	if err := json.Unmarshal(raw, &back); err != nil || back.State != protocol.IPCStateDisabled {
		t.Fatalf("roundtrip: %v %+v", err, back)
	}
}

func IPCDisabledStatusForTest() protocol.IPCStatus {
	return protocol.IPCStatus{State: protocol.IPCStateDisabled, Enabled: false, DiscoveryFirewall: true, PacketStats: protocol.IPCPacketStats{}}
}

var _ = context.Background
