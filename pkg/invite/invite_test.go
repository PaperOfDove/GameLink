package invite

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/zbase32"
)

// knownAnswer 是协议文档 §10.4 记录的合成已知答案向量；由 TestEncodeKnownAnswer 核对。
const knownAnswer = "GLI2-yekzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyen-ycnyk-bo8by-rowna-cbw8y-6rytn-ejtef-esnhc-b1go5-doqth-83ywn-o4fe7-rwsuk-xkfji-ki43m-pqi7y-rno1d-etnwc-t4ejf-frsun-pj38i-ywk1k-pkfki-1zmbc-iws4h-mixf6-yyyyy-ygs1q-1yd54-f9c13-y"

func testInvite() Invite {
	var fp protocol.Fingerprint
	for i := range fp {
		fp[i] = byte(i + 1)
	}
	netID := protocol.NetworkID{0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, 0xa7, 0xa8, 0xa9, 0xaa, 0xab, 0xac, 0xad, 0xae, 0xaf}
	var key protocol.InviteKey
	for i := range key {
		key[i] = byte(0x40 + i)
	}
	return Invite{
		ServerAddress:   "relay.example.com:443",
		CertFingerprint: fp,
		NetworkID:       netID,
		InviteKey:       key,
		ExpiresAt:       1800000000,
	}
}

func TestInviteV2Constants(t *testing.T) {
	if FormatVersion != 2 || CodePrefix != "GLI2" {
		t.Fatalf("FormatVersion=%d CodePrefix=%q, want 2/GLI2", FormatVersion, CodePrefix)
	}
	if checksumDomain != "gamelink/v2/invite-checksum" {
		t.Fatalf("checksum domain = %q", checksumDomain)
	}
	if TTLNever != 0 || TTL1Day != 24*time.Hour || TTL3Days != 72*time.Hour || TTL7Days != 168*time.Hour || TTLPlayer != 600*time.Second {
		t.Fatalf("TTL presets wrong")
	}
	// TTL 与 protocol 的角色预设一致。
	cases := []struct {
		role protocol.Role
		ttl  time.Duration
		ok   bool
	}{
		{protocol.RoleHost, TTLNever, true}, {protocol.RoleHost, TTL1Day, true}, {protocol.RoleHost, TTL3Days, true}, {protocol.RoleHost, TTL7Days, true}, {protocol.RoleHost, TTLPlayer, false},
		{protocol.RoleAdmin, TTLNever, true}, {protocol.RoleAdmin, TTL7Days, true}, {protocol.RoleAdmin, TTLPlayer, false},
		{protocol.RolePlayer, TTLPlayer, true}, {protocol.RolePlayer, TTLNever, false}, {protocol.RolePlayer, TTL1Day, false},
		{protocol.RoleGuest, TTLNever, false}, {protocol.RoleGuest, TTLPlayer, false},
	}
	for _, tc := range cases {
		if got := ValidTTLSeconds(tc.role, int64(tc.ttl/time.Second)); got != tc.ok {
			t.Errorf("ValidTTLSeconds(%s, %s) = %v, want %v", tc.role, tc.ttl, got, tc.ok)
		}
		if got := protocol.InviteTTLAllowed(tc.role, int64(tc.ttl/time.Second)); got != tc.ok {
			t.Errorf("protocol.InviteTTLAllowed(%s, %s) = %v, want %v", tc.role, tc.ttl, got, tc.ok)
		}
	}
}

func TestExpiryHelpers(t *testing.T) {
	now := time.Unix(1800000000, 0)
	if got := ExpiryFromTTL(now, TTLPlayer); got != 1800000600 {
		t.Errorf("ExpiryFromTTL(TTLPlayer) = %d", got)
	}
	if got := ExpiryFromTTL(now, TTLNever); got != 0 {
		t.Errorf("ExpiryFromTTL(TTLNever) = %d, want 0", got)
	}
	if got := ExpiryFromTTL(now, -time.Second); got != 0 {
		t.Errorf("ExpiryFromTTL(negative) = %d, want 0", got)
	}
	if got := ExpiryFromSeconds(now, 86400); got != 1800086400 {
		t.Errorf("ExpiryFromSeconds = %d", got)
	}
	if got := ExpiryFromSeconds(now, 0); got != 0 {
		t.Errorf("ExpiryFromSeconds(0) = %d, want 0", got)
	}
	inv := testInvite()
	if inv.IsExpired(time.Unix(1799999999, 0)) {
		t.Errorf("invite reported expired before expires_at")
	}
	if !inv.IsExpired(now) {
		t.Errorf("invite must be expired at now == expires_at")
	}
	if !inv.IsExpired(time.Unix(1800000001, 0)) {
		t.Errorf("invite must be expired after expires_at")
	}
	never := inv
	never.ExpiresAt = 0
	if never.IsExpired(time.Unix(4102444800, 0)) {
		t.Errorf("never-expiring invite reported expired")
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	inv := testInvite()
	code, err := Encode(inv)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !strings.HasPrefix(code, "GLI2-") {
		t.Fatalf("code prefix = %q", code[:min(8, len(code))])
	}
	if strings.HasPrefix(code, "GLI1") {
		t.Fatalf("v2 code must not start with GLI1")
	}
	// 分组格式：前缀后每 5 字符一组，'-' 分隔；最后一组可不足 5 字符。
	payloadPart := code[len(CodePrefix)+1:]
	groups := strings.Split(payloadPart, "-")
	for i, g := range groups {
		if len(g) == 0 || len(g) > groupSize {
			t.Errorf("group %d length %d invalid", i, len(g))
		}
		if i < len(groups)-1 && len(g) != groupSize {
			t.Errorf("non-final group %d length %d, want %d", i, len(g), groupSize)
		}
		for j := 0; j < len(g); j++ {
			if strings.IndexByte("ybndrfg8ejkmcpqxot1uwisza345h769", g[j]) < 0 {
				t.Errorf("group %d contains non-alphabet lowercase char %q", i, g[j])
			}
		}
	}
	dec, err := Decode(code)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if dec != inv {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", dec, inv)
	}
	// 复制粘贴容错：大小写、空白、换行与 '-' 分组。
	messy := "  \n" + strings.ToLower(code[:8]) + " \t" + strings.ToUpper(strings.ReplaceAll(code[8:], "-", " - ")) + "\n"
	dec2, err := Decode(messy)
	if err != nil || dec2 != inv {
		t.Fatalf("Decode(messy) = %+v, %v", dec2, err)
	}
	// 去掉所有 '-' 与空白亦可解码。
	dec3, err := Decode(strings.NewReplacer("-", "", " ", "", "\n", "").Replace(code))
	if err != nil || dec3 != inv {
		t.Fatalf("Decode(ungrouped) = %+v, %v", dec3, err)
	}
}

func TestEncodeKnownAnswer(t *testing.T) {
	inv := testInvite()
	code, err := Encode(inv)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("GLI2 known answer (%d chars): %s", len(code), code)
	if knownAnswer != "" && code != knownAnswer {
		t.Fatalf("known answer mismatch:\n got %s\nwant %s", code, knownAnswer)
	}
	dec, err := Decode(code)
	if err != nil || dec != inv {
		t.Fatalf("known answer decode: %v", err)
	}
}

func TestDecodeWireLayout(t *testing.T) {
	inv := testInvite()
	code, err := Encode(inv)
	if err != nil {
		t.Fatal(err)
	}
	norm := strings.ToLower(strings.NewReplacer("-", "", " ", "", "\n", "").Replace(code))
	raw, err := zbase32.Decode(norm[len(CodePrefix):])
	if err != nil {
		t.Fatal(err)
	}
	// 载荷长度：1 version + 1 addr_len + len(addr) + 32 fp + 16 net + 32 key + 8 exp + 5 checksum。
	if want := 2 + len(inv.ServerAddress) + 32 + 16 + 32 + 8 + 5; len(raw) != want {
		t.Fatalf("decoded binary length = %d, want %d", len(raw), want)
	}
	body := raw[:len(raw)-ChecksumSize]
	wantSum := raw[len(raw)-ChecksumSize:]
	if body[0] != 0x02 {
		t.Errorf("payload version byte = 0x%02X, want 0x02", body[0])
	}
	if int(body[1]) != len(inv.ServerAddress) {
		t.Errorf("addr_len byte = %d", body[1])
	}
	pos := 2
	if got := string(body[pos : pos+len(inv.ServerAddress)]); got != inv.ServerAddress {
		t.Errorf("address in payload = %q", got)
	}
	pos += len(inv.ServerAddress)
	if string(body[pos:pos+32]) != string(inv.CertFingerprint[:]) {
		t.Errorf("cert fingerprint bytes mismatch")
	}
	pos += 32
	if string(body[pos:pos+16]) != string(inv.NetworkID[:]) {
		t.Errorf("network id bytes mismatch")
	}
	pos += 16
	if string(body[pos:pos+32]) != string(inv.InviteKey[:]) {
		t.Errorf("invite key bytes mismatch")
	}
	pos += 32
	if got := binary.BigEndian.Uint64(body[pos : pos+8]); got != uint64(inv.ExpiresAt) {
		t.Errorf("expires_at in payload = %d, want %d", got, inv.ExpiresAt)
	}
	h := sha256.New()
	h.Write([]byte("gamelink/v2/invite-checksum"))
	h.Write(body)
	sum := h.Sum(nil)
	if string(wantSum) != string(sum[:ChecksumSize]) {
		t.Errorf("checksum is not v2 domain-separated truncated SHA-256")
	}
	// 同输入固定输出。
	code2, _ := Encode(inv)
	if code != code2 {
		t.Errorf("Encode not deterministic")
	}
}

func TestDecodeRejectsOldAndBadCodes(t *testing.T) {
	inv := testInvite()
	code, _ := Encode(inv)

	// GLI1（v0.1.x）前缀必须明确报不支持版本，不得被误解析。
	old := "GLI1-" + code[len("GLI2-"):]
	if _, err := Decode(old); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("GLI1 code error = %v, want ErrUnsupportedVersion", err)
	}
	if _, err := Decode("GLI3-abcdef"); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("GLI3 code error = %v, want ErrUnsupportedVersion", err)
	}
	if _, err := Decode("XYZ2-abcdef"); !errors.Is(err, ErrMalformed) {
		t.Errorf("missing prefix error = %v, want ErrMalformed", err)
	}
	if _, err := Decode(""); !errors.Is(err, ErrMalformed) {
		t.Errorf("empty code error = %v, want ErrMalformed", err)
	}
	if _, err := Decode("GLI2-例子"); !errors.Is(err, ErrMalformed) {
		t.Errorf("non-ASCII code error = %v, want ErrMalformed", err)
	}
	if _, err := Decode(code[:len(code)-1]); !errors.Is(err, ErrChecksum) && !errors.Is(err, ErrMalformed) {
		t.Errorf("truncated code error = %v, want ErrChecksum/ErrMalformed", err)
	}

	// 篡改明文（翻转一个字符）→ 校验和/解码错误。
	norm := strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(code))
	// 找一个可替换为另一合法字母表字符的位置（在分组载荷中段），保证仍是规范 zbase32。
	idx := len(CodePrefix) + 10
	alt := byte('y')
	if norm[idx] == 'y' {
		alt = 'b'
	}
	tampered := norm[:idx] + string(alt) + norm[idx+1:]
	if _, err := Decode(tampered); err == nil {
		t.Errorf("tampered code decoded successfully")
	}

	// 校验和正确但 payload version != 2 → ErrUnsupportedVersion。
	raw, _ := zbase32.Decode(norm[len(CodePrefix):])
	badVersion := append([]byte{}, raw...)
	badVersion[0] = 0x01
	reSummed := resealPayloadForTest(badVersion[:len(badVersion)-ChecksumSize])
	if _, err := Decode("GLI2-" + zbase32.Encode(reSummed)); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("payload version 1 error = %v, want ErrUnsupportedVersion", err)
	}
	// 校验和正确但载荷末尾有多余字节 → ErrMalformed。
	extra := resealPayloadForTest(append(append([]byte{}, raw[:len(raw)-ChecksumSize]...), 0x00))
	if _, err := Decode("GLI2-" + zbase32.Encode(extra)); !errors.Is(err, ErrMalformed) {
		t.Errorf("extra payload byte error = %v, want ErrMalformed", err)
	}
	// 非规范 z-base-32（尾组非零填充位/多余字符）→ ErrMalformed。
	enc := norm[len(CodePrefix):]
	if _, err := Decode("GLI2-" + enc + "y"); !errors.Is(err, ErrMalformed) {
		t.Errorf("extra zbase32 char error = %v, want ErrMalformed", err)
	}
	// 校验和正确但内嵌字段全零 → ErrMalformed。
	zeroBody := append([]byte{}, raw[:len(raw)-ChecksumSize]...)
	for i := len(zeroBody) - 8 - 32; i < len(zeroBody)-8; i++ {
		zeroBody[i] = 0
	}
	if _, err := Decode("GLI2-" + zbase32.Encode(resealPayloadForTest(zeroBody))); !errors.Is(err, ErrMalformed) {
		t.Errorf("zero invite key error = %v, want ErrMalformed", err)
	}
	// 校验和正确但地址非法 → ErrInvalidAddress。
	badAddrBody := append([]byte{}, raw[:len(raw)-ChecksumSize]...)
	badAddr := []byte("bad host:0")
	// 重新构造地址部分：version, len, addr, fp...（长度变化需要重排）。
	rest := raw[2+len(inv.ServerAddress) : len(raw)-ChecksumSize-8]
	// 保留 expires 字段。
	expBytes := raw[len(raw)-ChecksumSize-8 : len(raw)-ChecksumSize]
	badAddrBody = append([]byte{0x02, byte(len(badAddr))}, badAddr...)
	badAddrBody = append(badAddrBody, rest...)
	badAddrBody = append(badAddrBody, expBytes...)
	if _, err := Decode("GLI2-" + zbase32.Encode(resealPayloadForTest(badAddrBody))); !errors.Is(err, ErrInvalidAddress) {
		t.Errorf("bad address error = %v, want ErrInvalidAddress", err)
	}
}

func TestEncodeValidation(t *testing.T) {
	good := testInvite()
	mut := []func(*Invite){
		func(i *Invite) { i.ServerAddress = "" },
		func(i *Invite) { i.ServerAddress = "no-port" },
		func(i *Invite) { i.ServerAddress = "relay.example.com:0" },
		func(i *Invite) { i.ServerAddress = strings.Repeat("a", 256) + ".com:443" },
	}
	for _, m := range mut {
		inv := good
		m(&inv)
		// 地址错误归为 ErrInvalidAddress。
		if _, err := Encode(inv); !errors.Is(err, ErrInvalidAddress) {
			t.Errorf("bad address %q: error = %v, want ErrInvalidAddress", inv.ServerAddress, err)
		}
	}
	more := []func(*Invite){
		func(i *Invite) { i.CertFingerprint = protocol.Fingerprint{} },
		func(i *Invite) { i.NetworkID = protocol.NetworkID{} },
		func(i *Invite) { i.InviteKey = protocol.InviteKey{} },
		func(i *Invite) { i.ExpiresAt = -1 },
	}
	for i, m := range more {
		inv := good
		m(&inv)
		if _, err := Encode(inv); !errors.Is(err, ErrMalformed) {
			t.Errorf("malformed case %d: error = %v, want ErrMalformed", i, err)
		}
	}
	// never 有效期（0）可编码并解码。
	never := good
	never.ExpiresAt = 0
	code, err := Encode(never)
	if err != nil {
		t.Fatalf("Encode never-expiring invite: %v", err)
	}
	dec, err := Decode(code)
	if err != nil || dec.ExpiresAt != 0 {
		t.Fatalf("Decode never-expiring invite: %+v, %v", dec, err)
	}
	// IPv6 地址可编码。
	v6 := good
	v6.ServerAddress = "[2001:db8::1]:8443"
	if code, err := Encode(v6); err != nil {
		t.Fatalf("Encode ipv6 invite: %v", err)
	} else if dec, err := Decode(code); err != nil || dec.ServerAddress != v6.ServerAddress {
		t.Fatalf("Decode ipv6 invite: %+v, %v", dec, err)
	}
}

// resealPayloadForTest 为给定 payload 追加 v2 校验和，返回完整的二进制载荷。
func resealPayloadForTest(body []byte) []byte {
	h := sha256.New()
	h.Write([]byte("gamelink/v2/invite-checksum"))
	h.Write(body)
	sum := h.Sum(nil)
	out := append([]byte{}, body...)
	out = append(out, sum[:ChecksumSize]...)
	return out
}
