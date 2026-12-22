package protocol

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDefaultLimits(t *testing.T) {
	d := DefaultLimits()
	if err := d.Validate(); err != nil {
		t.Fatalf("DefaultLimits().Validate() = %v", err)
	}
	norm, err := d.Normalize()
	if err != nil || norm != d {
		t.Fatalf("Normalize(DefaultLimits()) = %+v, %v", norm, err)
	}
	if d.MaxControlPayload != MaxControlPayload {
		t.Errorf("default MaxControlPayload = %d, want %d", d.MaxControlPayload, MaxControlPayload)
	}
	if d.MaxDatagramSize != MaxRelayDatagramSize {
		t.Errorf("default MaxDatagramSize = %d, want %d", d.MaxDatagramSize, MaxRelayDatagramSize)
	}
}

func TestLimitsNormalize(t *testing.T) {
	// 零值完整填充默认值。
	norm, err := (Limits{}).Normalize()
	if err != nil {
		t.Fatalf("zero Normalize error: %v", err)
	}
	if norm != DefaultLimits() {
		t.Errorf("zero Normalize = %+v, want defaults", norm)
	}
	// 部分字段显式设置、其余补默认。
	partial := Limits{MaxRooms: 3, MaxMembersPerRoom: 5}
	norm, err = partial.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if norm.MaxRooms != 3 || norm.MaxMembersPerRoom != 5 || norm.MaxServicesPerRoom != DefaultLimits().MaxServicesPerRoom {
		t.Errorf("partial Normalize wrong: %+v", norm)
	}
	// 负值报错。
	neg := DefaultLimits()
	neg.MaxRooms = -1
	if _, err := neg.Normalize(); err == nil {
		t.Errorf("negative max_rooms should fail")
	}
	// 超过硬上限报错。
	for _, mutate := range []func(*Limits){
		func(l *Limits) { l.MaxRooms = HardMaxRooms + 1 },
		func(l *Limits) { l.MaxServicesPerRoom = HardMaxServicesPerRoom + 1 },
		func(l *Limits) { l.MaxMembersPerRoom = HardMaxMembersPerRoom + 1 },
		func(l *Limits) { l.MaxRelayStreamsPerConn = HardMaxRelayStreamsPerConn + 1 },
		func(l *Limits) { l.MaxRelayStreamsPerHost = HardMaxRelayStreamsPerHost + 1 },
		func(l *Limits) { l.MaxUDPFlowsPerConn = HardMaxUDPFlowsPerConn + 1 },
		func(l *Limits) { l.MaxUDPRoutesPerHost = HardMaxUDPRoutesPerHost + 1 },
		func(l *Limits) { l.MaxControlPayload = HardMaxControlPayload + 1 },
		func(l *Limits) { l.MaxControlPayload = 512 },
		func(l *Limits) { l.MaxDatagramSize = 1201 },
		func(l *Limits) { l.MaxDatagramSize = 500 },
		func(l *Limits) { l.UDPFlowIdleSeconds = 601 },
		func(l *Limits) { l.UDPFlowIdleSeconds = 4 },
	} {
		l := DefaultLimits()
		mutate(&l)
		if _, err := l.Normalize(); err == nil {
			t.Errorf("Normalize(%+v) should fail", l)
		}
		if err := l.Validate(); err == nil {
			t.Errorf("Validate(%+v) should fail", l)
		}
	}
}

func TestLimitsValidateRejectsZero(t *testing.T) {
	if err := (Limits{}).Validate(); err == nil {
		t.Fatalf("zero Limits.Validate() should fail (zero is not default)")
	}
	// 边界值合法。
	boundary := Limits{
		MaxRooms:               HardMaxRooms,
		MaxServicesPerRoom:     HardMaxServicesPerRoom,
		MaxMembersPerRoom:      HardMaxMembersPerRoom,
		MaxRelayStreamsPerConn: HardMaxRelayStreamsPerConn,
		MaxRelayStreamsPerHost: HardMaxRelayStreamsPerHost,
		MaxUDPFlowsPerConn:     HardMaxUDPFlowsPerConn,
		MaxUDPRoutesPerHost:    HardMaxUDPRoutesPerHost,
		MaxControlPayload:      HardMaxControlPayload,
		MaxDatagramSize:        HardMaxDatagramSize,
		UDPFlowIdleSeconds:     HardMaxUDPFlowIdleSeconds,
	}
	if err := boundary.Validate(); err != nil {
		t.Errorf("boundary limits rejected: %v", err)
	}
}

func TestLimitsJSON(t *testing.T) {
	raw, err := json.Marshal(DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"max_rooms", "max_services_per_room", "max_members_per_room", "max_relay_streams_per_conn",
		"max_relay_streams_per_host", "max_udp_flows_per_conn", "max_udp_routes_per_host",
		"max_control_payload", "max_datagram_size", "udp_flow_idle_seconds",
	} {
		if !strings.Contains(string(raw), `"`+key+`":`) {
			t.Errorf("Limits JSON missing %q: %s", key, raw)
		}
	}
	var back Limits
	if err := json.Unmarshal(raw, &back); err != nil || back != DefaultLimits() {
		t.Errorf("Limits JSON round trip failed: %+v %v", back, err)
	}
}
