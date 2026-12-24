package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDefaultLimits(t *testing.T) {
	d := DefaultLimits()
	if d.MaxNetworks != 16 || d.MaxTunnelsPerNetwork != 32 || d.MaxMembersPerNetwork != 32 {
		t.Fatalf("default network/tunnel/member limits changed: %+v", d)
	}
	if d.MaxRelayStreamsPerConn != 128 || d.MaxRelayStreamsPerOwner != 1024 {
		t.Fatalf("default relay stream limits wrong: %+v", d)
	}
	if d.MaxUDPFlowsPerConn != 64 || d.MaxUDPRoutesPerOwner != 2048 {
		t.Fatalf("default udp limits wrong: %+v", d)
	}
	if d.MaxControlPayload != 128<<10 || MaxControlPayload != 1<<20 {
		t.Fatalf("control payload limits wrong: default=%d hard=%d", d.MaxControlPayload, MaxControlPayload)
	}
	if d.MaxDatagramSize != MaxRelayDatagramSize || d.UDPFlowIdleSeconds != 60 {
		t.Fatalf("default frame/datagram limits wrong: %+v", d)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("DefaultLimits must validate: %v", err)
	}
	if PlayerTunnelQuota != 2 {
		t.Fatalf("PlayerTunnelQuota = %d, want 2", PlayerTunnelQuota)
	}
	// JSON 字段名是新协议的一部分（v2 使用 network/owner 命名）。
	raw, _ := json.Marshal(d)
	for _, key := range []string{
		"max_networks", "max_tunnels_per_network", "max_members_per_network",
		"max_relay_streams_per_conn", "max_relay_streams_per_owner",
		"max_udp_flows_per_conn", "max_udp_routes_per_owner",
		"max_control_payload", "max_datagram_size", "udp_flow_idle_seconds",
	} {
		if !strings.Contains(string(raw), `"`+key+`"`) {
			t.Errorf("Limits JSON missing field %q: %s", key, raw)
		}
	}
}

func TestLimitsNormalize(t *testing.T) {
	partial := Limits{MaxNetworks: 3, MaxMembersPerNetwork: 5, MaxTunnelsPerNetwork: 7}
	norm, err := partial.Normalize()
	if err != nil {
		t.Fatalf("Normalize partial: %v", err)
	}
	d := DefaultLimits()
	if norm.MaxNetworks != 3 || norm.MaxMembersPerNetwork != 5 || norm.MaxTunnelsPerNetwork != 7 {
		t.Fatalf("explicit fields overwritten: %+v", norm)
	}
	if norm.MaxRelayStreamsPerConn != d.MaxRelayStreamsPerConn ||
		norm.MaxRelayStreamsPerOwner != d.MaxRelayStreamsPerOwner ||
		norm.MaxUDPFlowsPerConn != d.MaxUDPFlowsPerConn ||
		norm.MaxUDPRoutesPerOwner != d.MaxUDPRoutesPerOwner ||
		norm.MaxControlPayload != d.MaxControlPayload ||
		norm.MaxDatagramSize != d.MaxDatagramSize ||
		norm.UDPFlowIdleSeconds != d.UDPFlowIdleSeconds {
		t.Fatalf("zero fields not defaulted: %+v", norm)
	}
	neg := Limits{MaxNetworks: -1}
	if _, err := neg.Normalize(); err == nil {
		t.Fatalf("negative MaxNetworks accepted")
	}
	zero := Limits{}
	if _, err := zero.Normalize(); err != nil {
		t.Fatalf("zero Limits should normalize to defaults: %v", err)
	}
}

func TestLimitsValidateHardBounds(t *testing.T) {
	mut := []func(*Limits){
		func(l *Limits) { l.MaxNetworks = 0 },
		func(l *Limits) { l.MaxNetworks = HardMaxNetworks + 1 },
		func(l *Limits) { l.MaxTunnelsPerNetwork = 0 },
		func(l *Limits) { l.MaxTunnelsPerNetwork = HardMaxTunnelsPerNetwork + 1 },
		func(l *Limits) { l.MaxMembersPerNetwork = 0 },
		func(l *Limits) { l.MaxMembersPerNetwork = HardMaxMembersPerNetwork + 1 },
		func(l *Limits) { l.MaxRelayStreamsPerConn = 0 },
		func(l *Limits) { l.MaxRelayStreamsPerConn = HardMaxRelayStreamsPerConn + 1 },
		func(l *Limits) { l.MaxRelayStreamsPerOwner = 0 },
		func(l *Limits) { l.MaxRelayStreamsPerOwner = HardMaxRelayStreamsPerOwner + 1 },
		func(l *Limits) { l.MaxUDPFlowsPerConn = 0 },
		func(l *Limits) { l.MaxUDPFlowsPerConn = HardMaxUDPFlowsPerConn + 1 },
		func(l *Limits) { l.MaxUDPRoutesPerOwner = 0 },
		func(l *Limits) { l.MaxUDPRoutesPerOwner = HardMaxUDPRoutesPerOwner + 1 },
		func(l *Limits) { l.MaxControlPayload = 65535 },
		func(l *Limits) { l.MaxControlPayload = HardMaxControlPayload + 1 },
		func(l *Limits) { l.MaxDatagramSize = HardMinDatagramSize - 1 },
		func(l *Limits) { l.MaxDatagramSize = HardMaxDatagramSize + 1 },
		func(l *Limits) { l.UDPFlowIdleSeconds = HardMinUDPFlowIdleSeconds - 1 },
		func(l *Limits) { l.UDPFlowIdleSeconds = HardMaxUDPFlowIdleSeconds + 1 },
	}
	for i, m := range mut {
		l := DefaultLimits()
		m(&l)
		if err := l.Validate(); err == nil {
			t.Errorf("case %d: out-of-range limits accepted: %+v", i, l)
		}
	}
}

func TestLimitsAtHardBoundsValidate(t *testing.T) {
	l := Limits{
		MaxNetworks:             HardMaxNetworks,
		MaxTunnelsPerNetwork:    HardMaxTunnelsPerNetwork,
		MaxMembersPerNetwork:    HardMaxMembersPerNetwork,
		MaxRelayStreamsPerConn:  HardMaxRelayStreamsPerConn,
		MaxRelayStreamsPerOwner: HardMaxRelayStreamsPerOwner,
		MaxUDPFlowsPerConn:      HardMaxUDPFlowsPerConn,
		MaxUDPRoutesPerOwner:    HardMaxUDPRoutesPerOwner,
		MaxControlPayload:       HardMaxControlPayload,
		MaxDatagramSize:         HardMaxDatagramSize,
		UDPFlowIdleSeconds:      HardMaxUDPFlowIdleSeconds,
	}
	if err := l.Validate(); err != nil {
		t.Fatalf("hard upper bounds must validate: %v", err)
	}
}
