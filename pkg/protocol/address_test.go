package protocol

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func TestValidateServerAddress(t *testing.T) {
	valid := []string{
		"example.com:443",
		"relay.example.com:8443",
		"1.2.3.4:443",
		"[2001:db8::1]:443",
		"sub-domain.example.net:1",
		"a_b:65535",
		"xn--fiqs8s.example:443",
	}
	for _, a := range valid {
		if err := ValidateServerAddress(a); err != nil {
			t.Errorf("ValidateServerAddress(%q) = %v, want nil", a, err)
		}
	}
	invalid := []string{
		"",
		"example.com",
		"example.com:",
		"example.com:0",
		"example.com:65536",
		"example.com:abc",
		"example.com:+443",
		"example.com:443 ",
		" example.com:443",
		"exa mple.com:443",
		"example.com:443/path",
		"https://example.com:443",
		":443",
		"[2001:db8::1]",
		"[not-ipv6]:443",
		"例子.com:443",
		"example.com:443\n",
		strings.Repeat("a", 250) + ".com:443",
	}
	for _, a := range invalid {
		err := ValidateServerAddress(a)
		if err == nil {
			t.Errorf("ValidateServerAddress(%q) = nil, want error", a)
			continue
		}
		if !errors.Is(err, ErrInvalidServerAddress) {
			t.Errorf("ValidateServerAddress(%q) error = %v, want ErrInvalidServerAddress", a, err)
		}
	}
}

func TestNormalizeServerAddress(t *testing.T) {
	cases := []struct {
		raw         string
		defaultPort int
		want        string
	}{
		{"example.com", 0, "example.com:443"},
		{"  example.com  ", 0, "example.com:443"},
		{"example.com:8443", 0, "example.com:8443"},
		{"example.com:0443", 0, "example.com:443"},
		{"1.2.3.4", 0, "1.2.3.4:443"},
		{"1.2.3.4:5000", 0, "1.2.3.4:5000"},
		{"1.2.3.4", 9443, "1.2.3.4:9443"},
		{"::1", 0, "[::1]:443"},
		{"[::1]", 0, "[::1]:443"},
		{"[::1]:8443", 0, "[::1]:8443"},
		{"2001:db8::1", 443, "[2001:db8::1]:443"},
		{"relay.example.com:443", 9999, "relay.example.com:443"},
	}
	for _, tc := range cases {
		got, err := NormalizeServerAddress(tc.raw, tc.defaultPort)
		if err != nil {
			t.Errorf("NormalizeServerAddress(%q, %d) error: %v", tc.raw, tc.defaultPort, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeServerAddress(%q, %d) = %q, want %q", tc.raw, tc.defaultPort, got, tc.want)
		}
		if err := ValidateServerAddress(got); err != nil {
			t.Errorf("normalized address %q fails validation: %v", got, err)
		}
	}
	bad := []struct {
		raw string
		def int
	}{
		{"", 0},
		{"   ", 0},
		{"example.com:abc", 0},
		{"example.com:", 0},
		{"example.com:0", 0},
		{"example.com:70000", 0},
		{"host:1:2", 0},
		{"[::1]:bad", 0},
		{"bad host", 0},
		{"example.com", -1},
		{"example.com", 70000},
		{"a b:443", 0},
		{"[not-ipv6]", 0},
		{"fe80::1%eth0", 0}, // zone 形式的裸 IPv6 非规范输入，拒绝
	}
	for _, tc := range bad {
		if got, err := NormalizeServerAddress(tc.raw, tc.def); err == nil {
			t.Errorf("NormalizeServerAddress(%q, %d) = %q, want error", tc.raw, tc.def, got)
		} else if !errors.Is(err, ErrInvalidServerAddress) {
			t.Errorf("NormalizeServerAddress(%q, %d) error = %v, want ErrInvalidServerAddress", tc.raw, tc.def, err)
		}
	}
}

func TestMappingIPBoundaries(t *testing.T) {
	mapping := []string{"127.77.0.0", "127.77.0.1", "127.77.1.1", "127.77.255.254", "127.77.255.255"}
	for _, s := range mapping {
		if !IsMappingIPString(s) {
			t.Errorf("IsMappingIPString(%q) = false, want true", s)
		}
	}
	notMapping := []string{
		"127.0.0.1", "127.76.255.255", "127.78.0.0", "127.77.0.1:80", "",
		"::ffff:127.77.0.1", // IPv4 映射的 IPv6 地址不得被当作合法映射地址
		"::1", "10.0.0.1", "0.0.0.0", "localhost",
	}
	for _, s := range notMapping {
		if IsMappingIPString(s) {
			t.Errorf("IsMappingIPString(%q) = true, want false", s)
		}
	}
	ip := netip.MustParseAddr("127.77.12.34")
	if !IsMappingIP(ip) {
		t.Errorf("IsMappingIP(127.77.12.34) = false")
	}
	if IsMappingIP(netip.MustParseAddr("::ffff:127.77.12.34")) {
		t.Errorf("IsMappingIP(v4-mapped v6) = true")
	}

	if !IsLocalTargetIP(netip.MustParseAddr("127.0.0.1")) {
		t.Errorf("127.0.0.1 should be the local target IP")
	}
	for _, s := range []string{"127.0.0.2", "127.77.0.1", "0.0.0.0", "::1", "127.1.2.3", "192.168.1.1"} {
		if IsLocalTargetIP(netip.MustParseAddr(s)) {
			t.Errorf("IsLocalTargetIP(%q) = true, want false", s)
		}
	}
}

func TestValidName(t *testing.T) {
	valid := []string{"a", "Minecraft", "樱花联机", "inner spaces are ok", "名字 with spaces", strings.Repeat("a", MaxNameBytes), strings.Repeat("樱", MaxNameBytes/3)}
	for _, s := range valid {
		if !ValidName(s) {
			t.Errorf("ValidName(%q) = false, want true", s)
		}
	}
	invalid := []string{
		"", " leading", "trailing ", "\t", "a\nb", "a\x00b", "a\x7fb",
		strings.Repeat("a", MaxNameBytes+1), string([]byte{0xff, 0xfe}), "ok\u0085control",
	}
	for _, s := range invalid {
		if ValidName(s) {
			t.Errorf("ValidName(%q) = true, want false", s)
		}
	}
}

func TestTunnelValidateParams(t *testing.T) {
	base := Tunnel{ServiceID: testServiceID(), Name: "Minecraft", Protocol: ProtocolTCP, LocalPort: 25565, ExternalPort: 25566}
	if err := base.ValidateParams(); err != nil {
		t.Fatalf("valid tunnel rejected: %v", err)
	}
	udp := base
	udp.Protocol = ProtocolUDP
	if err := udp.ValidateParams(); err != nil {
		t.Fatalf("valid udp tunnel rejected: %v", err)
	}
	mut := []func(*Tunnel){
		func(s *Tunnel) { s.ServiceID = ServiceID{} },
		func(s *Tunnel) { s.Name = "" },
		func(s *Tunnel) { s.Name = " bad" },
		func(s *Tunnel) { s.Protocol = "TCP" },
		func(s *Tunnel) { s.Protocol = "icmp" },
		func(s *Tunnel) { s.LocalPort = 0 },
		func(s *Tunnel) { s.LocalPort = 65536 },
		func(s *Tunnel) { s.LocalPort = -1 },
		func(s *Tunnel) { s.ExternalPort = 0 },
		func(s *Tunnel) { s.ExternalPort = 65536 },
	}
	for i, m := range mut {
		s := base
		m(&s)
		if err := s.ValidateParams(); !errors.Is(err, ErrInvalidTunnel) {
			t.Errorf("case %d: error = %v, want ErrInvalidTunnel", i, err)
		}
	}
	if !ValidPort(1) || !ValidPort(65535) || ValidPort(0) || ValidPort(65536) {
		t.Errorf("ValidPort boundary wrong")
	}
}
