package extmanifest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 官方扩展清单契约（v0.2.5，gamelink/2 客户端扩展框架；技术契约正文见 docs/extensions.md）。
//
// 官方清单位于仓库 main 分支 extensions/manifest.json：
//   https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json
//
// 清单文件是“信封”，包含规范载荷字符串与 Ed25519 签名（十六进制）：
//
//	{
//	  "schema": 1,
//	  "algorithm": "ed25519",
//	  "payload": "<规范 JSON 字符串：Manifest 的规范序列化>",
//	  "signature": "<128 位小写 hex：Ed25519.Sign(priv, domain || payload 字节)>"
//	}
//
// 签名域分离输入：ASCII("gamelink/ext-manifest/v1\n") || payload 字节（payload 字符串的 UTF-8 原始字节）。
// 签名只覆盖 payload 字节；schema/algorithm 是严格校验的信封常量，不属于受信任语义。
// 校验步骤（Verify）：信封大小/严格解析 → schema/algorithm → 十六进制签名 → Ed25519 验签 →
// payload 逐字节为规范 JSON（ErrNotCanonical）→ 严格解析为 Manifest 并校验字段与安全约束。
// 未知字段、重复键、非整数数值、非规范空白/键序一律拒绝。

const (
	// EnvelopeSchema 是清单信封 schema 常量（必须为 1）。
	EnvelopeSchema = 1
	// PayloadSchema 是清单载荷（Manifest）schema 常量（必须为 1）。
	PayloadSchema = 1
	// AlgorithmEd25519 是唯一允许的签名算法标识。
	AlgorithmEd25519 = "ed25519"
	// SignatureDomain 是签名输入的 ASCII 域分离前缀（含换行）。
	SignatureDomain = "gamelink/ext-manifest/v1\n"

	// 大小/数量硬上限（防止内存/解析滥用）。
	MaxEnvelopeBytes             = 1 << 20   // 1 MiB：清单信封文件
	MaxPayloadBytes              = 256 << 10 // 256 KiB：规范 payload 字节
	MaxExtensions                = 32
	MaxExtensionPackageSize      = 64 << 20 // 64 MiB：扩展 zip 包
	MaxExtensionIDLen            = 48
	MaxExtensionNameBytes        = 128
	MaxExtensionDescriptionBytes = 512
	MaxReleaseTagLen             = 64
	MaxAssetNameLen              = 96

	// 官方仓库与固定在线来源（仅 GitHub Releases 在线下载；不支持离线/第三方源/镜像）。
	OfficialRepo                = "PaperOfDove/GameLink"
	OfficialManifestURL         = "https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json"
	OfficialReleaseDownloadBase = "https://github.com/PaperOfDove/GameLink/releases/download/"

	// v0.2.5 官方扩展（virtual-lan 1.0.0）的固定标识。
	ExtensionIDVirtualLAN      = "virtual-lan"
	ExtensionVersionVirtualLAN = "1.0.0"
	VLANReleaseTag             = "ext-vlan-v1.0.0"
	VLANAssetName              = "gamelink-ext-virtual-lan-1.0.0.zip"
	VLANHelperExecutable       = "gamelink-vlan-helper.exe"
	VLANServiceName            = "GameLinkVlanHelper"
	VLANWintunDLL              = "wintun.dll"
	PlatformWindows            = "windows"
)

// Err* 是官方扩展清单/包校验的错误哨兵（均可 errors.Is 判定）。
var (
	ErrEnvelopeTooLarge       = errors.New("extmanifest: manifest envelope too large")
	ErrInvalidEnvelope        = errors.New("extmanifest: invalid manifest envelope")
	ErrUnsupportedSchema      = errors.New("extmanifest: unsupported schema version")
	ErrInvalidSignature       = errors.New("extmanifest: invalid manifest signature")
	ErrNoOfficialKey          = errors.New("extmanifest: official public key is not configured")
	ErrInvalidPublicKey       = errors.New("extmanifest: invalid Ed25519 public key")
	ErrInvalidSemver          = errors.New("extmanifest: invalid semantic version")
	ErrInvalidSigningKey      = errors.New("extmanifest: invalid signing key")
	ErrIncompatibleClient     = errors.New("extmanifest: extension requires a newer client")
	ErrIncompatibleServer     = errors.New("extmanifest: extension requires a newer server")
	ErrPackageSizeMismatch    = errors.New("extmanifest: package size does not match manifest")
	ErrPackageHashMismatch    = errors.New("extmanifest: package SHA-256 does not match manifest")
	ErrInvalidPackage         = errors.New("extmanifest: invalid extension package")
	ErrInvalidPackageMetadata = errors.New("extmanifest: invalid extension package metadata")
	ErrPackageMismatch        = errors.New("extmanifest: package metadata does not match signed manifest")
)

// Manifest 是官方清单 payload 的规范结构。JSON 字段名固定为 snake_case；规范 JSON 键按字典序输出。
type Manifest struct {
	Schema      int         `json:"schema"`       // 必须为 PayloadSchema(1)
	GeneratedAt int64       `json:"generated_at"` // 生成时间（Unix 秒，>0）
	Extensions  []Extension `json:"extensions"`   // 非 nil；≤ MaxExtensions；id 唯一
}

// Extension 是官方清单中的一个扩展条目（所有字段均被签名覆盖）。
type Extension struct {
	ID               string   `json:"id"`                 // 小写字母/数字/连字符；如 "virtual-lan"
	Name             string   `json:"name"`               // 用户可见名称（非空，≤128 字节，无控制字符）
	Description      string   `json:"description"`        // 用户可见简介（非空，≤512 字节，无控制字符）
	Version          string   `json:"version"`            // 扩展版本，语义化版本 MAJOR.MINOR.PATCH
	ReleaseTag       string   `json:"release_tag"`        // 独立 GitHub Release tag；virtual-lan 1.0.0 → "ext-vlan-v1.0.0"
	AssetName        string   `json:"asset_name"`         // Release 资产文件名，*.zip；v1 → "gamelink-ext-virtual-lan-1.0.0.zip"
	DownloadURL      string   `json:"download_url"`       // 必须恰为 OfficialReleaseDownloadBase + release_tag + "/" + asset_name
	Size             int64    `json:"size"`               // zip 字节数，1..MaxExtensionPackageSize(64 MiB)
	SHA256           string   `json:"sha256"`             // zip 的 SHA-256，64 位小写 hex
	MinClientVersion string   `json:"min_client_version"` // 最低桌面客户端应用版本（与 About/包版本一致，v0.2.5=0.2.5）
	MinServerVersion string   `json:"min_server_version"` // 最低服务端版本（v0.2.5=0.2.5）
	Platforms        []string `json:"platforms"`          // 非空、唯一；v0.2.5 仅允许 "windows"
}

// DownloadURLFor 返回官方独立 Release 资产的唯一合法下载 URL：
// https://github.com/PaperOfDove/GameLink/releases/download/<releaseTag>/<assetName>。
func DownloadURLFor(releaseTag, assetName string) string {
	return OfficialReleaseDownloadBase + releaseTag + "/" + assetName
}

func payloadErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPayload, fmt.Sprintf(format, args...))
}

func isASCIIAlphaNum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// validExtensionID：2..MaxExtensionIDLen；首字符小写字母；其余小写字母/数字/单个连字符；不以连字符结尾。
func validExtensionID(s string) bool {
	if len(s) < 2 || len(s) > MaxExtensionIDLen {
		return false
	}
	if s[0] < 'a' || s[0] > 'z' {
		return false
	}
	prevDash := false
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9'):
			prevDash = false
		case c == '-':
			if prevDash {
				return false
			}
			prevDash = true
		default:
			return false
		}
	}
	return !prevDash
}

// validSafeToken：1..maxLen 字节；首字符 ASCII 字母/数字；其余 ASCII 字母/数字/`.`/`_`/`-`；不含 ".."。
func validSafeToken(s string, maxLen int) bool {
	if len(s) == 0 || len(s) > maxLen {
		return false
	}
	if !isASCIIAlphaNum(s[0]) {
		return false
	}
	if strings.Contains(s, "..") {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if isASCIIAlphaNum(c) || c == '.' || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func validDisplayText(s string, maxBytes int) bool {
	if s == "" || len(s) > maxBytes || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Semver 是解析后的语义化版本（MAJOR.MINOR.PATCH，非负十进制整数，无前导零）。
type Semver struct {
	Major int
	Minor int
	Patch int
}

// ParseSemver 严格解析 "MAJOR.MINOR.PATCH"（如 "0.2.5"）；非法返回包装 ErrInvalidSemver 的错误。
func ParseSemver(s string) (Semver, error) {
	var v Semver
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, fmt.Errorf("%w: %q must be MAJOR.MINOR.PATCH", ErrInvalidSemver, s)
	}
	var vals [3]int
	for i, p := range parts {
		if p == "" || len(p) > 9 {
			return v, fmt.Errorf("%w: %q", ErrInvalidSemver, s)
		}
		if len(p) > 1 && p[0] == '0' {
			return v, fmt.Errorf("%w: %q has leading zero", ErrInvalidSemver, s)
		}
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return v, fmt.Errorf("%w: %q contains non-digit", ErrInvalidSemver, s)
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, fmt.Errorf("%w: %q", ErrInvalidSemver, s)
		}
		vals[i] = n
	}
	v = Semver{Major: vals[0], Minor: vals[1], Patch: vals[2]}
	return v, nil
}

// CompareSemver 比较 a 与 b（"MAJOR.MINOR.PATCH"）：a<b 返回 -1，相等 0，a>b 返回 1。
func CompareSemver(a, b string) (int, error) {
	va, err := ParseSemver(a)
	if err != nil {
		return 0, err
	}
	vb, err := ParseSemver(b)
	if err != nil {
		return 0, err
	}
	return compareParsedSemver(va, vb), nil
}

func compareParsedSemver(a, b Semver) int {
	if a.Major != b.Major {
		if a.Major < b.Major {
			return -1
		}
		return 1
	}
	if a.Minor != b.Minor {
		if a.Minor < b.Minor {
			return -1
		}
		return 1
	}
	if a.Patch != b.Patch {
		if a.Patch < b.Patch {
			return -1
		}
		return 1
	}
	return 0
}

// VersionAtLeast 报告 current 是否 ≥ minimum（二者均须为合法语义化版本）。
func VersionAtLeast(current, minimum string) (bool, error) {
	cmp, err := CompareSemver(current, minimum)
	if err != nil {
		return false, err
	}
	return cmp >= 0, nil
}

// Validate 校验扩展条目的全部字段与安全约束（所有错误包装 ErrInvalidPayload 或 ErrUnsupportedSchema）。
func (e Extension) Validate() error {
	if !validExtensionID(e.ID) {
		return payloadErr("invalid extension id %q", e.ID)
	}
	if !validDisplayText(e.Name, MaxExtensionNameBytes) {
		return payloadErr("extension %s: invalid name", e.ID)
	}
	if !validDisplayText(e.Description, MaxExtensionDescriptionBytes) {
		return payloadErr("extension %s: invalid description", e.ID)
	}
	if _, err := ParseSemver(e.Version); err != nil {
		return payloadErr("extension %s: invalid version: %v", e.ID, err)
	}
	if !validSafeToken(e.ReleaseTag, MaxReleaseTagLen) {
		return payloadErr("extension %s: invalid release_tag", e.ID)
	}
	if !validSafeToken(e.AssetName, MaxAssetNameLen) || !strings.HasSuffix(e.AssetName, ".zip") || len(e.AssetName) <= len(".zip") {
		return payloadErr("extension %s: asset_name must be a safe *.zip file name", e.ID)
	}
	if want := DownloadURLFor(e.ReleaseTag, e.AssetName); e.DownloadURL != want {
		return payloadErr("extension %s: download_url must be exactly %q", e.ID, want)
	}
	if e.Size <= 0 || e.Size > MaxExtensionPackageSize {
		return payloadErr("extension %s: size %d out of range [1, %d]", e.ID, e.Size, MaxExtensionPackageSize)
	}
	if len(e.SHA256) != 64 || strings.ToLower(e.SHA256) != e.SHA256 {
		return payloadErr("extension %s: sha256 must be 64 lowercase hex characters", e.ID)
	}
	if _, err := hex.DecodeString(e.SHA256); err != nil {
		return payloadErr("extension %s: sha256 is not valid hex", e.ID)
	}
	for _, pair := range []struct {
		name, val string
	}{
		{"min_client_version", e.MinClientVersion},
		{"min_server_version", e.MinServerVersion},
	} {
		if _, err := ParseSemver(pair.val); err != nil {
			return payloadErr("extension %s: invalid %s: %v", e.ID, pair.name, err)
		}
	}
	if len(e.Platforms) == 0 || len(e.Platforms) > 4 {
		return payloadErr("extension %s: platforms must list 1..4 platforms", e.ID)
	}
	seenPlatforms := make(map[string]struct{}, len(e.Platforms))
	for _, p := range e.Platforms {
		if p != PlatformWindows {
			return payloadErr("extension %s: unsupported platform %q (only %q is supported)", e.ID, p, PlatformWindows)
		}
		if _, dup := seenPlatforms[p]; dup {
			return payloadErr("extension %s: duplicate platform %q", e.ID, p)
		}
		seenPlatforms[p] = struct{}{}
	}
	return nil
}

// Validate 校验清单载荷：schema==1、generated_at>0、extensions 非 nil 且 ≤ MaxExtensions、扩展 id 唯一、每条合法。
func (m *Manifest) Validate() error {
	if m == nil {
		return payloadErr("nil manifest")
	}
	if m.Schema != PayloadSchema {
		return fmt.Errorf("%w: manifest schema %d, want %d", ErrUnsupportedSchema, m.Schema, PayloadSchema)
	}
	if m.GeneratedAt <= 0 {
		return payloadErr("generated_at must be positive")
	}
	if m.Extensions == nil {
		return payloadErr("extensions must be an array")
	}
	if len(m.Extensions) > MaxExtensions {
		return payloadErr("too many extensions: %d > %d", len(m.Extensions), MaxExtensions)
	}
	seen := make(map[string]struct{}, len(m.Extensions))
	for i := range m.Extensions {
		e := &m.Extensions[i]
		if err := e.Validate(); err != nil {
			return fmt.Errorf("extensions[%d]: %w", i, err)
		}
		if _, dup := seen[e.ID]; dup {
			return payloadErr("duplicate extension id %q", e.ID)
		}
		seen[e.ID] = struct{}{}
	}
	return nil
}

// Extension 在清单中按 id 查找扩展条目。
func (m *Manifest) Extension(id string) (Extension, bool) {
	if m == nil {
		return Extension{}, false
	}
	for i := range m.Extensions {
		if m.Extensions[i].ID == id {
			return m.Extensions[i], true
		}
	}
	return Extension{}, false
}

// SupportsPlatform 报告条目是否声明支持 goos（当前仅 "windows"）。
func (e Extension) SupportsPlatform(goos string) bool {
	for _, p := range e.Platforms {
		if p == goos {
			return true
		}
	}
	return false
}

// CompatibleWith 检查当前桌面客户端版本与服务端版本是否满足条目的最低版本要求：
// 不满足分别返回包装 ErrIncompatibleClient / ErrIncompatibleServer 的错误；版本号非法返回 ErrInvalidSemver。
func (e Extension) CompatibleWith(clientVersion, serverVersion string) error {
	minClient, err := ParseSemver(e.MinClientVersion)
	if err != nil {
		return err
	}
	minServer, err := ParseSemver(e.MinServerVersion)
	if err != nil {
		return err
	}
	curClient, err := ParseSemver(clientVersion)
	if err != nil {
		return fmt.Errorf("client version: %w", err)
	}
	curServer, err := ParseSemver(serverVersion)
	if err != nil {
		return fmt.Errorf("server version: %w", err)
	}
	if compareParsedSemver(curClient, minClient) < 0 {
		return fmt.Errorf("%w: have %s, need >= %s", ErrIncompatibleClient, clientVersion, e.MinClientVersion)
	}
	if compareParsedSemver(curServer, minServer) < 0 {
		return fmt.Errorf("%w: have %s, need >= %s", ErrIncompatibleServer, serverVersion, e.MinServerVersion)
	}
	return nil
}

// VerifyPackage 校验扩展下载包字节流与已签名清单条目一致：
// 先比较长度（ErrPackageSizeMismatch），再比较 SHA-256（ErrPackageHashMismatch）。不校验 zip 内部结构。
func (e Extension) VerifyPackage(data []byte) error {
	if int64(len(data)) != e.Size {
		return fmt.Errorf("%w: got %d bytes, manifest says %d", ErrPackageSizeMismatch, len(data), e.Size)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != e.SHA256 {
		return fmt.Errorf("%w: got %s, manifest says %s", ErrPackageHashMismatch, got, e.SHA256)
	}
	return nil
}

// Envelope 是官方清单文件的 JSON 信封（payload 为规范载荷字符串，signature 为签名 hex）。
type Envelope struct {
	Schema    int    `json:"schema"`
	Algorithm string `json:"algorithm"`
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

// VerifiedManifest 是通过 Ed25519 验签与全部规范/字段校验的清单。
type VerifiedManifest struct {
	Manifest  Manifest // 解析后的受信任载荷
	Payload   []byte   // 信封内 payload 的规范 JSON 原始字节（签名覆盖对象）
	Signature []byte   // 64 字节 Ed25519 签名
}

// Extension 在已验证清单中按 id 查找扩展条目。
func (v *VerifiedManifest) Extension(id string) (Extension, bool) {
	if v == nil {
		return Extension{}, false
	}
	return v.Manifest.Extension(id)
}

// SigningInput 返回签名输入：ASCII(SignatureDomain) || canonicalPayload。
func SigningInput(canonicalPayload []byte) []byte {
	out := make([]byte, 0, len(SignatureDomain)+len(canonicalPayload))
	out = append(out, SignatureDomain...)
	out = append(out, canonicalPayload...)
	return out
}

// CanonicalPayload 校验清单后返回其规范 JSON 字节（键排序、无空白、整数/字符串规范化；见 CanonicalizeJSON）。
func CanonicalPayload(m *Manifest) ([]byte, error) {
	if m == nil {
		return nil, payloadErr("nil manifest")
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, payloadErr("marshal manifest: %v", err)
	}
	canon, err := CanonicalizeJSON(raw)
	if err != nil {
		return nil, err
	}
	if len(canon) > MaxPayloadBytes {
		return nil, payloadErr("canonical payload %d exceeds %d bytes", len(canon), MaxPayloadBytes)
	}
	return canon, nil
}

// SignPayload 用官方 Ed25519 私钥签署**已是规范形式**的 payload 字节，返回 128 位小写 hex 签名。
// 非规范字节返回 ErrNotCanonical；私钥长度非法返回 ErrInvalidSigningKey。
func SignPayload(priv ed25519.PrivateKey, canonicalPayload []byte) (string, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("%w: private key must be %d bytes", ErrInvalidSigningKey, ed25519.PrivateKeySize)
	}
	if len(canonicalPayload) == 0 || len(canonicalPayload) > MaxPayloadBytes {
		return "", payloadErr("payload length out of range")
	}
	recanon, err := CanonicalizeJSON(canonicalPayload)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(recanon, canonicalPayload) {
		return "", ErrNotCanonical
	}
	sig := ed25519.Sign(priv, SigningInput(canonicalPayload))
	return hex.EncodeToString(sig), nil
}

// BuildSignedEnvelope 规范化并签署清单，返回带缩进换行的清单文件 JSON 字节（Envelope）。
func BuildSignedEnvelope(priv ed25519.PrivateKey, m *Manifest) ([]byte, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("%w: private key must be %d bytes", ErrInvalidSigningKey, ed25519.PrivateKeySize)
	}
	canon, err := CanonicalPayload(m)
	if err != nil {
		return nil, err
	}
	sigHex, err := SignPayload(priv, canon)
	if err != nil {
		return nil, err
	}
	env := Envelope{Schema: EnvelopeSchema, Algorithm: AlgorithmEd25519, Payload: string(canon), Signature: sigHex}
	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// ParseSigningSeedBase64 解析签名私钥文本（GitHub Actions secret 格式）：标准 base64（允许首尾空白/换行），
// 解码为 32 字节 Ed25519 种子（推荐）或 64 字节 Ed25519 私钥（seed||public）。其他长度返回 ErrInvalidSigningKey。
func ParseSigningSeedBase64(s string) (ed25519.PrivateKey, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty signing key", ErrInvalidSigningKey)
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(trimmed)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: invalid base64", ErrInvalidSigningKey)
	}
	switch len(raw) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	case ed25519.PrivateKeySize:
		priv := make(ed25519.PrivateKey, ed25519.PrivateKeySize)
		copy(priv, raw)
		// 64 字节私钥必须是合法的 seed||public 组合（拒绝任意 64 字节垃圾）。
		if !bytes.Equal(ed25519.NewKeyFromSeed(priv[:ed25519.SeedSize]), priv) {
			return nil, fmt.Errorf("%w: 64-byte private key does not match its seed/public half", ErrInvalidSigningKey)
		}
		return priv, nil
	default:
		return nil, fmt.Errorf("%w: decoded key is %d bytes, want %d-byte seed (or %d-byte private key)", ErrInvalidSigningKey, len(raw), ed25519.SeedSize, ed25519.PrivateKeySize)
	}
}

// ParsePublicKeyHex 解析 64 位十六进制 Ed25519 公钥（拒绝全零）；非法返回包装 ErrInvalidPublicKey 的错误。
func ParsePublicKeyHex(s string) (ed25519.PublicKey, error) {
	if len(s) != ed25519.PublicKeySize*2 {
		return nil, fmt.Errorf("%w: public key hex must be %d characters", ErrInvalidPublicKey, ed25519.PublicKeySize*2)
	}
	raw, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPublicKey, err)
	}
	allZero := true
	for _, b := range raw {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return nil, fmt.Errorf("%w: all-zero public key", ErrInvalidPublicKey)
	}
	return ed25519.PublicKey(raw), nil
}

func decodeSignatureHex(s string) ([]byte, error) {
	if len(s) != ed25519.SignatureSize*2 || strings.ToLower(s) != s {
		return nil, fmt.Errorf("%w: signature must be %d lowercase hex characters", ErrInvalidSignature, ed25519.SignatureSize*2)
	}
	sig, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	return sig, nil
}

// Verify 用给定 Ed25519 公钥验证并解析官方清单原文。校验顺序与错误哨兵见文件头注释。
func Verify(pub ed25519.PublicKey, raw []byte) (*VerifiedManifest, error) {
	if len(pub) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidPublicKey, len(pub))
	}
	if len(raw) == 0 || len(raw) > MaxEnvelopeBytes {
		return nil, fmt.Errorf("%w: envelope size %d out of range [1, %d]", ErrEnvelopeTooLarge, len(raw), MaxEnvelopeBytes)
	}
	var env Envelope
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&env); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidEnvelope, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: trailing data after envelope", ErrInvalidEnvelope)
	}
	if env.Schema != EnvelopeSchema {
		return nil, fmt.Errorf("%w: envelope schema %d, want %d", ErrUnsupportedSchema, env.Schema, EnvelopeSchema)
	}
	if env.Algorithm != AlgorithmEd25519 {
		return nil, fmt.Errorf("%w: unsupported algorithm %q", ErrInvalidEnvelope, env.Algorithm)
	}
	payloadBytes := []byte(env.Payload)
	if len(payloadBytes) == 0 || len(payloadBytes) > MaxPayloadBytes {
		return nil, fmt.Errorf("%w: payload length %d out of range [1, %d]", ErrInvalidEnvelope, len(payloadBytes), MaxPayloadBytes)
	}
	sig, err := decodeSignatureHex(env.Signature)
	if err != nil {
		return nil, err
	}
	if !ed25519.Verify(pub, SigningInput(payloadBytes), sig) {
		return nil, ErrInvalidSignature
	}
	canon, err := CanonicalizeJSON(payloadBytes)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(canon, payloadBytes) {
		return nil, fmt.Errorf("%w: signed payload bytes differ from canonical form", ErrNotCanonical)
	}
	var m Manifest
	pdec := json.NewDecoder(bytes.NewReader(payloadBytes))
	pdec.DisallowUnknownFields()
	if err := pdec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if _, err := pdec.Token(); err != io.EOF {
		return nil, payloadErr("trailing data after manifest payload")
	}
	if err := m.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPayload, err)
	}
	return &VerifiedManifest{
		Manifest:  m,
		Payload:   append([]byte(nil), payloadBytes...),
		Signature: append([]byte(nil), sig...),
	}, nil
}
