package invite

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/zbase32"
)

// sampleInvite 返回仅用于测试的合成邀请数据（不是任何真实服务器信息）。
func sampleInvite() Invite {
	var inv Invite
	inv.ServerAddress = "relay.example.com:443"
	for i := 0; i < 32; i++ {
		inv.CertFingerprint[i] = byte(i + 1)
		inv.InviteKey[i] = byte(0x40 + i)
	}
	for i := 0; i < 16; i++ {
		inv.NetworkID[i] = byte(0xa0 + i)
	}
	inv.ExpiresAt = 1800000000
	return inv
}

// 已知答案向量：合成数据经 Encode 得到的规范邀请码。格式一旦变更必须升级版本。
const knownVector = "GLI1-yrkzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyen-ycnyk-bo8by-rowna-cbw8y-6rytn-ejtef-esnhc-b1go5-doqth-83ywn-o4fe7-rwsuk-xkfji-ki43m-pqi7y-rno1d-etnwc-t4ejf-frsun-pj38i-ywk1k-pkfki-1zmbc-iws4h-mixf6-yyyyy-ygs1q-1ydb4-agc44-c"

func TestKnownVector(t *testing.T) {
	code, err := Encode(sampleInvite())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("known vector: %s (len %d)", code, len(code))
	if code != knownVector {
		t.Fatalf("Encode(sampleInvite()) =\n%s\nwant\n%s", code, knownVector)
	}
	inv, err := Decode(knownVector)
	if err != nil {
		t.Fatalf("Decode(knownVector): %v", err)
	}
	if inv != sampleInvite() {
		t.Fatalf("decoded known vector mismatch: %+v", inv)
	}
}

func TestEncodeCanonicalFormat(t *testing.T) {
	code, err := Encode(sampleInvite())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(code, "GLI1-") {
		t.Fatalf("missing GLI1- prefix: %q", code)
	}
	if code != strings.ToUpper(code) && strings.ToLower(code[5:]) != code[5:] {
		t.Fatalf("body must be lowercase: %q", code)
	}
	groups := strings.Split(code[len("GLI1-"):], "-")
	if len(groups) < 10 {
		t.Fatalf("expected many groups, got %d", len(groups))
	}
	for i, g := range groups {
		if len(g) == 0 || len(g) > groupSize {
			t.Fatalf("group %d has invalid length %d", i, len(g))
		}
		if i < len(groups)-1 && len(g) != groupSize {
			t.Fatalf("non-final group %d has length %d, want %d", i, len(g), groupSize)
		}
		for _, r := range g {
			if !strings.ContainsRune(zbase32.Alphabet, r) {
				t.Fatalf("group %d contains non-alphabet character %q", i, r)
			}
		}
	}
	// 确定性。
	code2, _ := Encode(sampleInvite())
	if code != code2 {
		t.Fatalf("Encode is not deterministic")
	}
	// 长字符串：远大于 128 字符。
	if len(code) < 128 {
		t.Fatalf("invite code unexpectedly short: %d", len(code))
	}
}

func TestDecodeAcceptsMessyInput(t *testing.T) {
	inv := sampleInvite()
	code, err := Encode(inv)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.ToLower(code[len("GLI1-"):])
	noHyphens := "GLI1" + strings.ReplaceAll(body, "-", "")
	variants := []string{
		code,
		strings.ToLower(code),
		strings.ToUpper(code),
		"  " + code + "  \n",
		"GLI1-" + strings.ReplaceAll(body, "-", " ") + "\r\n",
		noHyphens,
		strings.ToLower(noHyphens),
		// 模拟聊天软件按固定宽度折行：在任意位置插入换行和空格。
		wrap(code, 37),
		wrap(code, 11),
		"\t" + strings.ReplaceAll(code, "-", "-\n") + "\n",
	}
	for i, v := range variants {
		got, err := Decode(v)
		if err != nil {
			t.Errorf("variant %d: Decode error: %v", i, err)
			continue
		}
		if got != inv {
			t.Errorf("variant %d: decoded invite mismatch", i)
		}
	}
}

func wrap(s string, width int) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && i%width == 0 {
			b.WriteString("\r\n ")
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestDecodeChecksumAndTruncation(t *testing.T) {
	code, _ := Encode(sampleInvite())
	norm := strings.ToLower(strings.ReplaceAll(code, "-", ""))
	body := norm[len("gli1"):]

	// 翻转载荷中部一个字符（保持在字母表内）→ 校验和不匹配。
	for _, pos := range []int{0, 10, len(body) / 2, len(body) - 12} {
		repl := byte('y')
		if body[pos] == 'y' {
			repl = 'b'
		}
		mutated := body[:pos] + string(repl) + body[pos+1:]
		_, err := Decode("GLI1" + mutated)
		if !errors.Is(err, ErrChecksum) {
			t.Errorf("mutating body[%d]: error = %v, want ErrChecksum", pos, err)
		}
	}

	// 截断若干字符：应被拒绝（校验和不匹配或结构非法）。
	for _, cut := range []int{1, 5, 11, 50, len(body) - 1} {
		_, err := Decode("GLI1" + body[:len(body)-cut])
		if err == nil {
			t.Errorf("truncating %d chars was accepted", cut)
			continue
		}
		if !errors.Is(err, ErrChecksum) && !errors.Is(err, ErrMalformed) {
			t.Errorf("truncating %d chars: unexpected error %v", cut, err)
		}
	}
	// 追加一个字符：应被拒绝。
	for _, extra := range []string{"y", "b", "3"} {
		if _, err := Decode("GLI1" + body + extra); err == nil {
			t.Errorf("appending %q was accepted", extra)
		}
	}
	// 大量随机单字符替换中，绝大多数应报错（允许极少数落在合法 padding 上但校验必失败）。
	accepted := 0
	for i := 0; i < len(body); i++ {
		repl := byte('y')
		if body[i] == 'y' {
			repl = 'b'
		}
		if _, err := Decode("GLI1" + body[:i] + string(repl) + body[i+1:]); err == nil {
			accepted++
		}
	}
	if accepted != 0 {
		t.Errorf("%d single-character mutations were accepted", accepted)
	}
}

func buildRaw(payload []byte) string {
	sum := checksum(payload)
	raw := append(append([]byte{}, payload...), sum[:]...)
	return "GLI1-" + zbase32.Encode(raw)
}

func TestDecodeRejectsBadPrefixAndGarbage(t *testing.T) {
	cases := []struct {
		in   string
		want error
	}{
		{"", ErrMalformed},
		{"   \n\t", ErrMalformed},
		{"hello world", ErrMalformed},
		{"GLI2-" + strings.Repeat("y", 100), ErrUnsupportedVersion},
		{"GLX1-" + strings.Repeat("y", 100), ErrMalformed},
		{"GLI1-" + strings.Repeat("0", 100), ErrMalformed}, // '0' 不在字母表
		{"GLI1-é" + strings.Repeat("y", 100), ErrMalformed},
		{"GLI1-yy", ErrMalformed}, // 解码过短
	}
	for _, tc := range cases {
		_, err := Decode(tc.in)
		if !errors.Is(err, tc.want) {
			t.Errorf("Decode(%q...) error = %v, want %v", truncate(tc.in, 16), err, tc.want)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func TestDecodeCraftedValidChecksum(t *testing.T) {
	inv := sampleInvite()
	goodPayload := func() []byte {
		code, err := Encode(inv)
		if err != nil {
			t.Fatal(err)
		}
		norm := strings.ReplaceAll(strings.ToLower(code[len("GLI1-"):]), "-", "")
		raw, err := zbase32.Decode(norm)
		if err != nil {
			t.Fatal(err)
		}
		return append([]byte{}, raw[:len(raw)-ChecksumSize]...)
	}()

	// 1) 结构完整、校验和正确，但版本字节为 2 → ErrUnsupportedVersion。
	future := append([]byte{}, goodPayload...)
	future[0] = 2
	if _, err := Decode(buildRaw(future)); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("crafted version 2: error = %v, want ErrUnsupportedVersion", err)
	}

	// 2) 地址长度合法但内容非法（含空格）→ ErrInvalidAddress。
	badAddr := []byte("bad address:443")
	payload := []byte{FormatVersion, byte(len(badAddr))}
	payload = append(payload, badAddr...)
	payload = append(payload, inv.CertFingerprint[:]...)
	payload = append(payload, inv.NetworkID[:]...)
	payload = append(payload, inv.InviteKey[:]...)
	payload = append(payload, make([]byte, 8)...)
	if _, err := Decode(buildRaw(payload)); !errors.Is(err, ErrInvalidAddress) {
		t.Errorf("crafted bad address: error = %v, want ErrInvalidAddress", err)
	}

	// 3) 字段长度不符（地址长度字段多 1）→ ErrMalformed（校验和正确）。
	lenMismatch := append([]byte{}, goodPayload...)
	lenMismatch[1]++
	if _, err := Decode(buildRaw(lenMismatch)); !errors.Is(err, ErrMalformed) {
		t.Errorf("crafted length mismatch: error = %v, want ErrMalformed", err)
	}

	// 4) 零邀请密钥（校验和正确）→ ErrMalformed。
	zeroKey := append([]byte{}, goodPayload...)
	keyStart := 2 + len(inv.ServerAddress) + 32 + 16
	for i := keyStart; i < keyStart+32; i++ {
		zeroKey[i] = 0
	}
	if _, err := Decode(buildRaw(zeroKey)); !errors.Is(err, ErrMalformed) {
		t.Errorf("crafted zero invite key: error = %v, want ErrMalformed", err)
	}

	// 5) 重新编码同长度但不同地址内容 → 解析出的地址应来自载荷。
	addr2 := "relay.example.org:443"
	if len(addr2) != len(inv.ServerAddress) {
		t.Fatalf("test addresses must have equal length")
	}
	other := append([]byte{}, goodPayload...)
	copy(other[2:2+len(addr2)], addr2)
	got, err := Decode(buildRaw(other))
	if err != nil {
		t.Fatalf("crafted valid invite with modified address: %v", err)
	}
	if got.ServerAddress != addr2 {
		t.Errorf("address = %q, want %q", got.ServerAddress, addr2)
	}
}

func TestEncodeRejectsInvalid(t *testing.T) {
	base := sampleInvite()
	cases := []struct {
		name string
		mut  func(*Invite)
		want error
	}{
		{"empty address", func(i *Invite) { i.ServerAddress = "" }, ErrInvalidAddress},
		{"bad address", func(i *Invite) { i.ServerAddress = "relay.example.com" }, ErrInvalidAddress},
		{"address with space", func(i *Invite) { i.ServerAddress = "relay example.com:443" }, ErrInvalidAddress},
		{"too long address", func(i *Invite) { i.ServerAddress = strings.Repeat("a", 260) + ":443" }, ErrInvalidAddress},
		{"zero fingerprint", func(i *Invite) { i.CertFingerprint = protocol.Fingerprint{} }, ErrMalformed},
		{"zero network id", func(i *Invite) { i.NetworkID = protocol.NetworkID{} }, ErrMalformed},
		{"zero invite key", func(i *Invite) { i.InviteKey = protocol.InviteKey{} }, ErrMalformed},
		{"negative expiry", func(i *Invite) { i.ExpiresAt = -1 }, ErrMalformed},
	}
	for _, tc := range cases {
		inv := base
		tc.mut(&inv)
		code, err := Encode(inv)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v (code=%q)", tc.name, err, tc.want, code)
		}
	}
}

func TestExpiry(t *testing.T) {
	now := time.Unix(1800000000, 0)
	inv := sampleInvite()
	inv.ExpiresAt = 0
	if inv.IsExpired(now) || inv.IsExpired(now.Add(100*365*24*time.Hour)) {
		t.Errorf("ExpiresAt=0 must never expire")
	}
	inv.ExpiresAt = now.Unix() + 10
	if inv.IsExpired(now) || inv.IsExpired(now.Add(9*time.Second)) {
		t.Errorf("invite reported expired before deadline")
	}
	if !inv.IsExpired(now.Add(10*time.Second)) || !inv.IsExpired(now.Add(11*time.Second)) {
		t.Errorf("invite not expired at/after deadline (boundary must be inclusive)")
	}
	inv.ExpiresAt = now.Unix() - 1
	if !inv.IsExpired(now) {
		t.Errorf("past deadline not expired")
	}

	if got := ExpiryFromTTL(now, TTLNever); got != 0 {
		t.Errorf("ExpiryFromTTL(TTLNever) = %d, want 0", got)
	}
	if got := ExpiryFromTTL(now, -time.Hour); got != 0 {
		t.Errorf("ExpiryFromTTL(negative) = %d, want 0", got)
	}
	if got := ExpiryFromTTL(now, TTL1Day); got != now.Add(24*time.Hour).Unix() {
		t.Errorf("TTL1Day = %d", got)
	}
	if got := ExpiryFromTTL(now, TTL3Days); got != now.Add(72*time.Hour).Unix() {
		t.Errorf("TTL3Days = %d", got)
	}
	if got := ExpiryFromTTL(now, TTL7Days); got != now.Add(168*time.Hour).Unix() {
		t.Errorf("TTL7Days = %d", got)
	}
	// 往返：由 TTL 得到的过期时间恰好在该时刻过期。
	exp := ExpiryFromTTL(now, TTL7Days)
	inv.ExpiresAt = exp
	if inv.IsExpired(now) || inv.IsExpired(now.Add(7*24*time.Hour-time.Second)) {
		t.Errorf("TTL7 invite expired early")
	}
	if !inv.IsExpired(now.Add(7 * 24 * time.Hour)) {
		t.Errorf("TTL7 invite not expired at deadline")
	}
}

func TestInviteKeyHashMatchesDocumentedFormula(t *testing.T) {
	inv := sampleInvite()
	sum := sha256.New()
	sum.Write([]byte("gamelink/v1/invite-key"))
	sum.Write(inv.InviteKey[:])
	var want protocol.InviteKeyHash
	copy(want[:], sum.Sum(nil))
	if inv.InviteKey.Hash() != want {
		t.Fatalf("InviteKey.Hash() does not match documented formula")
	}
}
