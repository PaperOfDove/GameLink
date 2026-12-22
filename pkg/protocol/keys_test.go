package protocol

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestHostKeyFormat(t *testing.T) {
	key, err := GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(key, HostKeyPrefix) {
		t.Fatalf("host key missing prefix: %q", key)
	}
	if len(key) != len(HostKeyPrefix)+52 {
		t.Fatalf("host key length = %d, want %d (%q)", len(key), len(HostKeyPrefix)+52, key)
	}
	raw, err := ParseHostKey(key)
	if err != nil {
		t.Fatalf("ParseHostKey: %v", err)
	}
	if got := FormatHostKey(raw); got != key {
		t.Fatalf("FormatHostKey(ParseHostKey(key)) = %q, want %q", got, key)
	}
	// 大小写不敏感，忽略空白与 '-' 分组。
	messy := "  " + strings.ToUpper(key[:10]) + "-" + key[10:20] + " \n\t" + key[20:] + "  "
	raw2, err := ParseHostKey(messy)
	if err != nil || raw2 != raw {
		t.Fatalf("ParseHostKey(messy) = %v, %v", raw2, err)
	}
	// 两次生成应不同。
	key2, _ := GenerateHostKey()
	if key2 == key {
		t.Fatalf("two generated host keys are identical")
	}
}

func TestHostKeyInvalid(t *testing.T) {
	good, _ := GenerateHostKey()
	cases := []string{
		"",
		"glhost_",
		"wrongprefix" + good[len(HostKeyPrefix):],
		"glhost_" + strings.Repeat("y", 51),
		"glhost_" + strings.Repeat("y", 53),
		"glhost_" + strings.Repeat("0", 52), // '0' 不在字母表
		"glhost_" + strings.Repeat("y", 50) + "é",
		FormatHostKey([32]byte{}), // 全零密钥
	}
	for _, bad := range cases {
		if _, err := ParseHostKey(bad); !errors.Is(err, ErrInvalidHostKey) {
			t.Errorf("ParseHostKey(%q) error = %v, want ErrInvalidHostKey", bad, err)
		}
	}
}

func TestHostKeyDerivationAndAuth(t *testing.T) {
	key, _ := GenerateHostKey()
	raw, _ := ParseHostKey(key)
	priv, pub := DeriveHostKeyPair(raw)
	if len(priv) != ed25519.PrivateKeySize || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("unexpected key sizes")
	}
	if !bytes.Equal(pub, HostPublicKeyFromRaw(raw)) {
		t.Fatalf("HostPublicKeyFromRaw mismatch")
	}
	// 确定性：同一 raw 派生同一密钥。
	priv2, pub2 := DeriveHostKeyPair(raw)
	if !bytes.Equal(priv, priv2) || !bytes.Equal(pub, pub2) {
		t.Fatalf("derivation is not deterministic")
	}
	// 不同 raw 派生不同密钥。
	otherKey, _ := GenerateHostKey()
	otherRaw, _ := ParseHostKey(otherKey)
	_, otherPub := DeriveHostKeyPair(otherRaw)
	if bytes.Equal(pub, otherPub) {
		t.Fatalf("distinct host keys derived same public key")
	}
	// 域分离：派生种子 = SHA-256("gamelink/v1/host-key-derive" || raw)。
	h := sha256.New()
	h.Write([]byte("gamelink/v1/host-key-derive"))
	h.Write(raw[:])
	seed := h.Sum(nil)
	wantPriv := ed25519.NewKeyFromSeed(seed)
	if !bytes.Equal(priv, wantPriv) {
		t.Fatalf("host key derivation does not match documented formula")
	}

	nonce, _ := NewNonce()
	sig := SignHostAuth(priv, nonce)
	if sig.IsZero() {
		t.Fatalf("zero signature")
	}
	if !VerifyHostAuth(pub, nonce, sig) {
		t.Fatalf("VerifyHostAuth failed for valid signature")
	}
	nonce2 := nonce
	nonce2[0] ^= 0xff
	if VerifyHostAuth(pub, nonce2, sig) {
		t.Fatalf("signature verified for different nonce")
	}
	if VerifyHostAuth(otherPub, nonce, sig) {
		t.Fatalf("signature verified for different key")
	}
	badSig := sig
	badSig[10] ^= 0x01
	if VerifyHostAuth(pub, nonce, badSig) {
		t.Fatalf("tampered signature verified")
	}
	if VerifyHostAuth(ed25519.PublicKey("short"), nonce, sig) {
		t.Fatalf("short public key accepted")
	}
	// 长度非法的私钥应返回零签名且验证失败。
	if got := SignHostAuth(ed25519.PrivateKey("short"), nonce); !got.IsZero() {
		t.Fatalf("invalid private key should give zero signature")
	}

	// 签名输入布局：ASCII 域标签 || nonce。
	input := HostAuthSigningInput(nonce)
	wantInput := append([]byte("gamelink/v1/host-auth\n"), nonce[:]...)
	if !bytes.Equal(input, wantInput) {
		t.Fatalf("HostAuthSigningInput layout mismatch")
	}
	if !ed25519.Verify(pub, wantInput, sig[:]) {
		t.Fatalf("signature is not over documented signing input")
	}

	id := HostKeyID(pub)
	if len(id) != 16 {
		t.Fatalf("HostKeyID length = %d, want 16", len(id))
	}
	if _, err := hex.DecodeString(id); err != nil {
		t.Fatalf("HostKeyID not hex: %v", err)
	}
	hID := sha256.New()
	hID.Write([]byte("gamelink/v1/host-key-id"))
	hID.Write(pub)
	if want := hex.EncodeToString(hID.Sum(nil)[:8]); id != want {
		t.Fatalf("HostKeyID = %s, want %s", id, want)
	}
}

func TestDeviceIdentityAndResume(t *testing.T) {
	seed, err := GenerateDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	if seed.IsZero() {
		t.Fatalf("zero seed generated")
	}
	priv := seed.PrivateKey()
	pub := seed.PublicKey()
	if pub.IsZero() {
		t.Fatalf("zero public key")
	}
	if !bytes.Equal(pub.Ed25519(), priv.Public().(ed25519.PublicKey)) {
		t.Fatalf("device public key mismatch")
	}
	// 确定性。
	if seed.PublicKey() != pub {
		t.Fatalf("PublicKey not deterministic")
	}

	nonce, _ := NewNonce()
	netID, _ := NewNetworkID()
	memberID, _ := NewMemberID()
	sig := SignMemberResume(priv, nonce, netID, memberID)
	if !VerifyMemberResume(pub.Ed25519(), nonce, netID, memberID, sig) {
		t.Fatalf("valid resume signature rejected")
	}
	// 任一字段变化都导致失败（域分离绑定）。
	if VerifyMemberResume(pub.Ed25519(), nonce, netID, otherMemberID(t, memberID), sig) {
		t.Fatalf("signature verified for different member_id")
	}
	otherNet, _ := NewNetworkID()
	if VerifyMemberResume(pub.Ed25519(), nonce, otherNet, memberID, sig) {
		t.Fatalf("signature verified for different network_id")
	}
	if VerifyMemberResume(pub.Ed25519(), otherNonce(t, nonce), netID, memberID, sig) {
		t.Fatalf("signature verified for different nonce")
	}
	otherSeed, _ := GenerateDeviceSeed()
	if VerifyMemberResume(otherSeed.PublicKey().Ed25519(), nonce, netID, memberID, sig) {
		t.Fatalf("signature verified for different device key")
	}
	// 房主签名与成员恢复签名即使输入拼接相同也不能互相冒充：域标签不同。
	input := MemberResumeSigningInput(nonce, netID, memberID)
	want := append([]byte("gamelink/v1/member-resume\n"), nonce[:]...)
	want = append(want, netID[:]...)
	want = append(want, memberID[:]...)
	if !bytes.Equal(input, want) {
		t.Fatalf("MemberResumeSigningInput layout mismatch")
	}
	if !ed25519.Verify(pub.Ed25519(), want, sig[:]) {
		t.Fatalf("signature is not over documented signing input")
	}
	// 宿主签名对成员恢复校验必须失败（不同域/不同密钥）。
	hostKey, _ := GenerateHostKey()
	raw, _ := ParseHostKey(hostKey)
	hostPriv, hostPub := DeriveHostKeyPair(raw)
	hostSig := SignHostAuth(hostPriv, nonce)
	if VerifyMemberResume(hostPub, nonce, netID, memberID, hostSig) {
		t.Fatalf("host signature accepted as member resume signature")
	}
}

func otherMemberID(t *testing.T, id MemberID) MemberID {
	t.Helper()
	id[0] ^= 0xff
	return id
}

func otherNonce(t *testing.T, n Nonce) Nonce {
	t.Helper()
	n[31] ^= 0x01
	return n
}

func TestInviteKeyHash(t *testing.T) {
	key, err := NewInviteKey()
	if err != nil {
		t.Fatal(err)
	}
	if key.IsZero() {
		t.Fatalf("zero invite key generated")
	}
	h := key.Hash()
	// 文档公式：SHA-256("gamelink/v1/invite-key" || key32)。
	sum := sha256.New()
	sum.Write([]byte("gamelink/v1/invite-key"))
	sum.Write(key[:])
	var want InviteKeyHash
	copy(want[:], sum.Sum(nil))
	if h != want {
		t.Fatalf("InviteKey.Hash mismatch with documented formula")
	}
	if !h.Equal(want) {
		t.Fatalf("Equal returned false for identical hash")
	}
	other := want
	other[31] ^= 1
	if h.Equal(other) {
		t.Fatalf("Equal returned true for different hash")
	}
	if !(InviteKeyHash{}).Equal(InviteKeyHash{}) {
		t.Fatalf("zero hashes should compare equal")
	}
	// 与裸 SHA-256(key) 不同：域分离生效。
	bare := sha256.Sum256(key[:])
	if h == InviteKeyHash(bare) {
		t.Fatalf("invite key hash equals raw SHA-256(key); domain separation missing")
	}
}

func TestSigningInputDomainSeparation(t *testing.T) {
	nonce, _ := NewNonce()
	netID, _ := NewNetworkID()
	memberID, _ := NewMemberID()
	hostIn := HostAuthSigningInput(nonce)
	resumeIn := MemberResumeSigningInput(nonce, netID, memberID)
	if bytes.HasPrefix(resumeIn, hostIn) {
		t.Fatalf("resume signing input must not share host-auth prefix")
	}
	if !bytes.HasPrefix(resumeIn, []byte("gamelink/v1/member-resume\n")) {
		t.Fatalf("resume domain prefix wrong")
	}
}

func TestFingerprint(t *testing.T) {
	der := []byte("self-signed-certificate-der")
	fp := FingerprintFromCertDER(der)
	want := Fingerprint(sha256.Sum256(der))
	if fp != want {
		t.Fatalf("FingerprintFromCertDER mismatch")
	}
	parsed, err := ParseFingerprint(fp.String())
	if err != nil || parsed != fp {
		t.Fatalf("ParseFingerprint round trip failed: %v", err)
	}
}
