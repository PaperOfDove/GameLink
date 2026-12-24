package protocol

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestFixedHexJSONRoundTrip(t *testing.T) {
	netID, err := NewNetworkID()
	if err != nil {
		t.Fatal(err)
	}
	memberID, err := NewMemberID()
	if err != nil {
		t.Fatal(err)
	}
	svcID, err := NewServiceID()
	if err != nil {
		t.Fatal(err)
	}
	inviteKey, err := NewInviteKey()
	if err != nil {
		t.Fatal(err)
	}
	nonce, err := NewNonce()
	if err != nil {
		t.Fatal(err)
	}
	seed, err := GenerateDeviceSeed()
	if err != nil {
		t.Fatal(err)
	}
	inviteID, err := NewInviteID()
	if err != nil {
		t.Fatal(err)
	}
	fpHash := HashDeviceFingerprint("test-guid", "00112233-4455-6677-8899-aabbccddeeff")
	fp := FingerprintFromCertDER([]byte("test-certificate-der"))
	pub := seed.PublicKey()

	type bundle struct {
		NetworkID       NetworkID             `json:"network_id"`
		MemberID        MemberID              `json:"member_id"`
		InviteID        InviteID              `json:"invite_id"`
		ServiceID       ServiceID             `json:"service_id"`
		Fingerprint     Fingerprint           `json:"fingerprint"`
		FingerprintHash DeviceFingerprintHash `json:"fingerprint_hash"`
		InviteKey       InviteKey             `json:"invite_key"`
		KeyHash         InviteKeyHash         `json:"key_hash"`
		Nonce           Nonce                 `json:"nonce"`
		PublicKey       PublicKey             `json:"public_key"`
		Signature       Signature             `json:"signature"`
		Seed            DeviceSeed            `json:"seed"`
	}
	in := bundle{
		NetworkID:       netID,
		MemberID:        memberID,
		InviteID:        inviteID,
		ServiceID:       svcID,
		Fingerprint:     fp,
		FingerprintHash: fpHash,
		InviteKey:       inviteKey,
		KeyHash:         inviteKey.Hash(),
		Nonce:           nonce,
		PublicKey:       pub,
		Signature:       Signature{1, 2, 3},
		Seed:            seed,
	}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	// 全部定长字段应为小写十六进制字符串。
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	wantLens := map[string]int{
		"network_id":       32,
		"member_id":        32,
		"invite_id":        32,
		"service_id":       16,
		"fingerprint":      64,
		"fingerprint_hash": 64,
		"invite_key":       64,
		"key_hash":         64,
		"nonce":            64,
		"public_key":       64,
		"signature":        128,
		"seed":             64,
	}
	for k, wantLen := range wantLens {
		s, ok := generic[k].(string)
		if !ok {
			t.Fatalf("field %s is not a JSON string: %T", k, generic[k])
		}
		if len(s) != wantLen {
			t.Errorf("field %s length = %d, want %d", k, len(s), wantLen)
		}
		if s != strings.ToLower(s) {
			t.Errorf("field %s is not lowercase hex", k)
		}
	}
	if got := generic["signature"].(string); got != "010203"+strings.Repeat("00", 61) {
		t.Errorf("signature hex = %s", got)
	}

	var out bundle
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.NetworkID != in.NetworkID || out.MemberID != in.MemberID || out.InviteID != in.InviteID || out.ServiceID != in.ServiceID ||
		out.Fingerprint != in.Fingerprint || out.FingerprintHash != in.FingerprintHash || out.InviteKey != in.InviteKey || out.KeyHash != in.KeyHash ||
		out.Nonce != in.Nonce || out.PublicKey != in.PublicKey || out.Signature != in.Signature || out.Seed != in.Seed {
		t.Fatalf("JSON round trip mismatch")
	}
}

func TestFixedHexParsing(t *testing.T) {
	id := NetworkID{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	if got := id.String(); got != "00112233445566778899aabbccddeeff" {
		t.Fatalf("NetworkID.String() = %s", got)
	}
	// 大写输入可解析，输出规范化为小写。
	parsed, err := ParseNetworkID("00112233445566778899AABBCCDDEEFF")
	if err != nil || parsed != id {
		t.Fatalf("ParseNetworkID uppercase = %v, %v", parsed, err)
	}
	if parsed.String() != strings.ToLower(parsed.String()) {
		t.Fatalf("canonical form not lowercase")
	}
	// 长度错误、非十六进制字符。
	for _, bad := range []string{"", "0011", "00112233445566778899aabbccddeef", "00112233445566778899aabbccddeeff00", "zz112233445566778899aabbccddeeff"} {
		if _, err := ParseNetworkID(bad); !errors.Is(err, ErrInvalidID) {
			t.Errorf("ParseNetworkID(%q) error = %v, want ErrInvalidID", bad, err)
		}
	}
	var decoded NetworkID
	if err := json.Unmarshal([]byte(`"not-hex"`), &decoded); err == nil {
		t.Fatalf("expected JSON unmarshal error for invalid network id")
	}
	if !(NetworkID{}).IsZero() || id.IsZero() {
		t.Fatalf("IsZero wrong")
	}
	if !(MemberID{}).IsZero() || !(ServiceID{}).IsZero() || !(Fingerprint{}).IsZero() ||
		!(InviteID{}).IsZero() || !(DeviceFingerprintHash{}).IsZero() ||
		!(InviteKey{}).IsZero() || !(InviteKeyHash{}).IsZero() || !(Nonce{}).IsZero() ||
		!(PublicKey{}).IsZero() || !(Signature{}).IsZero() || !(DeviceSeed{}).IsZero() {
		t.Fatalf("zero value IsZero wrong")
	}
	if _, err := ParseServiceID("0011223344556677"); err != nil {
		t.Fatalf("ParseServiceID valid: %v", err)
	}
	if _, err := ParseFingerprint(strings.Repeat("ab", 32)); err != nil {
		t.Fatalf("ParseFingerprint valid: %v", err)
	}
	if _, err := ParseMemberID(strings.Repeat("cd", 16)); err != nil {
		t.Fatalf("ParseMemberID valid: %v", err)
	}
	if _, err := ParseInviteID(strings.Repeat("ab", 16)); err != nil {
		t.Fatalf("ParseInviteID valid: %v", err)
	}
	if _, err := ParseDeviceFingerprintHash(strings.Repeat("cd", 32)); err != nil {
		t.Fatalf("ParseDeviceFingerprintHash valid: %v", err)
	}
	if _, err := ParseInviteKey(strings.Repeat("ef", 32)); err != nil {
		t.Fatalf("ParseInviteKey valid: %v", err)
	}
	if _, err := ParseInviteKeyHash(strings.Repeat("01", 32)); err != nil {
		t.Fatalf("ParseInviteKeyHash valid: %v", err)
	}
	if _, err := ParseNonce(strings.Repeat("23", 32)); err != nil {
		t.Fatalf("ParseNonce valid: %v", err)
	}
	if _, err := ParsePublicKey(strings.Repeat("45", 32)); err != nil {
		t.Fatalf("ParsePublicKey valid: %v", err)
	}
	if _, err := ParseSignature(strings.Repeat("67", 64)); err != nil {
		t.Fatalf("ParseSignature valid: %v", err)
	}
	if _, err := ParseDeviceSeed(strings.Repeat("89", 32)); err != nil {
		t.Fatalf("ParseDeviceSeed valid: %v", err)
	}
}
