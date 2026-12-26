package extmanifest

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// 扩展包（zip）布局与 extension.json 元数据契约（v1 virtual-lan 1.0.0；正文见 docs/extensions.md）。
//
// 官方扩展包仅从 GitHub Releases 在线下载（URL 由已签名清单的 download_url 唯一确定），
// 下载后先由 Extension.VerifyPackage 校验大小与 SHA-256，再校验 zip 结构：
//   - 只允许 zip 根目录下的普通文件（无目录条目、无子目录、无反斜杠/绝对路径/../、无符号链接、无加密条目、无重复名）；
//   - 必含：extension.json、gamelink-vlan-helper.exe、wintun.dll、LICENSE、THIRD_PARTY_NOTICES.txt；
//   - 可选：wintun.sys、README.txt；其他任何条目拒绝；
//   - extension.json 的 id/version/最低版本/平台必须与已签名清单条目一致，helper/service/wintun 名称必须为官方固定值。
//
// helper 与 wintun.dll 的具体实现/驱动细节由扩展实现与人工验证覆盖；本包只定义结构/元数据契约。

const (
	// PackageMetadataSchema 是 extension.json schema（必须为 1）。
	PackageMetadataSchema = 1
	// PackageMetadataFilename 是扩展包内元数据文件名。
	PackageMetadataFilename = "extension.json"
	// MaxPackageMetadataBytes 是 extension.json 的最大字节数。
	MaxPackageMetadataBytes = 64 << 10
	// MaxVLANPackageFileBytes 是 zip 内单文件解压后的最大字节数（防 zip 炸弹资源滥用）。
	MaxVLANPackageFileBytes = 128 << 20
	// MaxVLANPackageUncompressedBytes 是 zip 全部条目解压后的总字节数上限。
	MaxVLANPackageUncompressedBytes = 256 << 20
	// MaxVLANPackageEntries 是 zip 条目数上限（5 必选 + 2 可选）。
	MaxVLANPackageEntries = 16
)

// VLANRequiredFiles 返回 v1 官方扩展包根目录必须存在的文件（返回副本）。
func VLANRequiredFiles() []string {
	return []string{PackageMetadataFilename, VLANHelperExecutable, VLANWintunDLL, "LICENSE", "THIRD_PARTY_NOTICES.txt"}
}

// VLANOptionalFiles 返回 v1 官方扩展包根目录允许出现的可选文件（返回副本）。
func VLANOptionalFiles() []string {
	return []string{"wintun.sys", "README.txt"}
}

// IsAllowedVLANPackageFile 报告 name 是否在 v1 官方扩展包文件允许列表内（精确匹配、根目录文件名）。
func IsAllowedVLANPackageFile(name string) bool {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return false
	}
	for _, n := range VLANRequiredFiles() {
		if name == n {
			return true
		}
	}
	for _, n := range VLANOptionalFiles() {
		if name == n {
			return true
		}
	}
	return false
}

// PackageMetadata 是扩展包内 extension.json 的结构（属于被清单 SHA-256 覆盖的包内容）。
type PackageMetadata struct {
	Schema           int      `json:"schema"`             // 必须为 1
	ID               string   `json:"id"`                 // 必须与清单条目 id 一致（virtual-lan）
	Version          string   `json:"version"`            // 必须与清单条目 version 一致（1.0.0）
	Name             string   `json:"name"`               // 用户可见名称
	Description      string   `json:"description"`        // 用户可见简介
	Platforms        []string `json:"platforms"`          // 非空唯一；仅 "windows"
	MinClientVersion string   `json:"min_client_version"` // 与清单条目一致
	MinServerVersion string   `json:"min_server_version"` // 与清单条目一致
	HelperExecutable string   `json:"helper_executable"`  // virtual-lan 必须为 "gamelink-vlan-helper.exe"
	ServiceName      string   `json:"service_name"`       // virtual-lan 必须为 "GameLinkVlanHelper"
	WintunDLL        string   `json:"wintun_dll"`         // 必须为 "wintun.dll"
}

func packageMetaErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPackageMetadata, fmt.Sprintf(format, args...))
}

func validPlatformList(platforms []string) error {
	if len(platforms) == 0 || len(platforms) > 4 {
		return packageMetaErr("platforms must list 1..4 platforms")
	}
	seen := make(map[string]struct{}, len(platforms))
	for _, p := range platforms {
		if p != PlatformWindows {
			return packageMetaErr("unsupported platform %q (only %q is supported)", p, PlatformWindows)
		}
		if _, dup := seen[p]; dup {
			return packageMetaErr("duplicate platform %q", p)
		}
		seen[p] = struct{}{}
	}
	return nil
}

func validExecutableName(s string) bool {
	if len(s) <= len(".exe") || len(s) > 64 {
		return false
	}
	if !validSafeToken(s, 64) || !strings.HasSuffix(s, ".exe") {
		return false
	}
	return true
}

func validServiceName(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	if !((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if isASCIIAlphaNum(c) || c == '_' || c == '-' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// Validate 校验 extension.json 元数据（所有错误包装 ErrInvalidPackageMetadata，schema 不匹配同时包装 ErrUnsupportedSchema）。
func (m *PackageMetadata) Validate() error {
	if m == nil {
		return packageMetaErr("nil metadata")
	}
	if m.Schema != PackageMetadataSchema {
		return fmt.Errorf("%w: %w: schema %d, want %d", ErrInvalidPackageMetadata, ErrUnsupportedSchema, m.Schema, PackageMetadataSchema)
	}
	if !validExtensionID(m.ID) {
		return packageMetaErr("invalid id %q", m.ID)
	}
	if _, err := ParseSemver(m.Version); err != nil {
		return packageMetaErr("invalid version: %v", err)
	}
	if !validDisplayText(m.Name, MaxExtensionNameBytes) {
		return packageMetaErr("invalid name")
	}
	if !validDisplayText(m.Description, MaxExtensionDescriptionBytes) {
		return packageMetaErr("invalid description")
	}
	if err := validPlatformList(m.Platforms); err != nil {
		return err
	}
	for _, pair := range []struct{ name, val string }{
		{"min_client_version", m.MinClientVersion},
		{"min_server_version", m.MinServerVersion},
	} {
		if _, err := ParseSemver(pair.val); err != nil {
			return packageMetaErr("invalid %s: %v", pair.name, err)
		}
	}
	if !validExecutableName(m.HelperExecutable) {
		return packageMetaErr("invalid helper_executable %q", m.HelperExecutable)
	}
	if !validServiceName(m.ServiceName) {
		return packageMetaErr("invalid service_name %q", m.ServiceName)
	}
	if m.WintunDLL != VLANWintunDLL {
		return packageMetaErr("wintun_dll must be %q", VLANWintunDLL)
	}
	return nil
}

// ParsePackageMetadata 严格解析扩展包内 extension.json（≤64 KiB；拒绝未知字段与尾随数据）并校验。
func ParsePackageMetadata(data []byte) (*PackageMetadata, error) {
	if len(data) == 0 || len(data) > MaxPackageMetadataBytes {
		return nil, packageMetaErr("extension.json size %d out of range [1, %d]", len(data), MaxPackageMetadataBytes)
	}
	var m PackageMetadata
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, packageMetaErr("parse: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, packageMetaErr("trailing data after JSON object")
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

func samePlatforms(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]struct{}, len(a))
	for _, p := range a {
		set[p] = struct{}{}
	}
	for _, p := range b {
		if _, ok := set[p]; !ok {
			return false
		}
	}
	return true
}

// MatchesExtension 校验扩展包元数据属于已签名清单条目：id/version/最低版本/平台必须一致；
// virtual-lan 还必须声明官方固定的 helper 可执行文件、服务名与 wintun.dll。
func (m *PackageMetadata) MatchesExtension(e Extension) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if err := e.Validate(); err != nil {
		return fmt.Errorf("%w: manifest entry invalid: %v", ErrPackageMismatch, err)
	}
	mismatch := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrPackageMismatch, fmt.Sprintf(format, args...))
	}
	if m.ID != e.ID {
		return mismatch("id %q != manifest %q", m.ID, e.ID)
	}
	if m.Version != e.Version {
		return mismatch("version %q != manifest %q", m.Version, e.Version)
	}
	if m.MinClientVersion != e.MinClientVersion {
		return mismatch("min_client_version %q != manifest %q", m.MinClientVersion, e.MinClientVersion)
	}
	if m.MinServerVersion != e.MinServerVersion {
		return mismatch("min_server_version %q != manifest %q", m.MinServerVersion, e.MinServerVersion)
	}
	if !samePlatforms(m.Platforms, e.Platforms) {
		return mismatch("platforms %v != manifest %v", m.Platforms, e.Platforms)
	}
	if e.ID == ExtensionIDVirtualLAN {
		if m.HelperExecutable != VLANHelperExecutable {
			return mismatch("helper_executable %q, want %q", m.HelperExecutable, VLANHelperExecutable)
		}
		if m.ServiceName != VLANServiceName {
			return mismatch("service_name %q, want %q", m.ServiceName, VLANServiceName)
		}
		if m.WintunDLL != VLANWintunDLL {
			return mismatch("wintun_dll %q, want %q", m.WintunDLL, VLANWintunDLL)
		}
	}
	return nil
}

// VerifyVLANPackage 校验官方 virtual-lan 扩展 zip：先按 signed entry 校验大小与 SHA-256（entry.VerifyPackage），
// 再校验 zip 布局（仅允许的根目录普通文件、无目录/符号链接/加密/重复/路径穿越、解压大小受限）、
// 必选文件完整性、extension.json 元数据与清单条目一致。成功返回解析后的包元数据。
//
// 安全边界：扩展签名信任根来自内嵌官方公钥；VerifyVLANPackage 不执行包内任何程序，也不写磁盘。
func VerifyVLANPackage(data []byte, entry Extension) (*PackageMetadata, error) {
	if err := entry.VerifyPackage(data); err != nil {
		return nil, err
	}
	if entry.ID != ExtensionIDVirtualLAN || entry.Version != ExtensionVersionVirtualLAN {
		return nil, fmt.Errorf("%w: package verifier only supports %s %s", ErrPackageMismatch, ExtensionIDVirtualLAN, ExtensionVersionVirtualLAN)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: open zip: %v", ErrInvalidPackage, err)
	}
	if len(zr.File) == 0 || len(zr.File) > MaxVLANPackageEntries {
		return nil, fmt.Errorf("%w: zip entry count %d out of range [1, %d]", ErrInvalidPackage, len(zr.File), MaxVLANPackageEntries)
	}
	seenLower := make(map[string]struct{}, len(zr.File))
	present := make(map[string]bool, len(zr.File))
	var metadataBytes []byte
	var totalUncompressed uint64
	for _, f := range zr.File {
		name := f.Name
		if name == "" || strings.ContainsAny(name, `/\`) || !IsAllowedVLANPackageFile(name) {
			return nil, fmt.Errorf("%w: disallowed zip entry %q (root-level allowlisted files only)", ErrInvalidPackage, name)
		}
		lower := strings.ToLower(name)
		if _, dup := seenLower[lower]; dup {
			return nil, fmt.Errorf("%w: duplicate zip entry %q", ErrInvalidPackage, name)
		}
		seenLower[lower] = struct{}{}
		mode := f.Mode()
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") || mode.IsDir() {
			return nil, fmt.Errorf("%w: directory entries are not allowed (%q)", ErrInvalidPackage, name)
		}
		if mode&os.ModeSymlink != 0 || (mode.Type() != 0 && !mode.IsRegular()) {
			return nil, fmt.Errorf("%w: non-regular zip entry %q", ErrInvalidPackage, name)
		}
		if f.Flags&0x1 != 0 {
			return nil, fmt.Errorf("%w: encrypted zip entry %q is not allowed", ErrInvalidPackage, name)
		}
		if f.UncompressedSize64 > MaxVLANPackageFileBytes {
			return nil, fmt.Errorf("%w: zip entry %q uncompressed size %d exceeds %d", ErrInvalidPackage, name, f.UncompressedSize64, MaxVLANPackageFileBytes)
		}
		if name == PackageMetadataFilename && f.UncompressedSize64 > MaxPackageMetadataBytes {
			return nil, fmt.Errorf("%w: extension.json size %d exceeds %d", ErrInvalidPackageMetadata, f.UncompressedSize64, MaxPackageMetadataBytes)
		}
		if f.UncompressedSize64 > ^uint64(0)-totalUncompressed {
			return nil, fmt.Errorf("%w: uncompressed size overflow", ErrInvalidPackage)
		}
		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > MaxVLANPackageUncompressedBytes {
			return nil, fmt.Errorf("%w: total uncompressed size %d exceeds %d", ErrInvalidPackage, totalUncompressed, MaxVLANPackageUncompressedBytes)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: open entry %q: %v", ErrInvalidPackage, name, err)
		}
		if name == PackageMetadataFilename {
			raw, rerr := io.ReadAll(io.LimitReader(rc, MaxPackageMetadataBytes+1))
			_ = rc.Close()
			if rerr != nil {
				return nil, fmt.Errorf("%w: read entry %q: %v", ErrInvalidPackage, name, rerr)
			}
			if len(raw) > MaxPackageMetadataBytes {
				return nil, fmt.Errorf("%w: extension.json too large", ErrInvalidPackageMetadata)
			}
			if uint64(len(raw)) != f.UncompressedSize64 {
				return nil, fmt.Errorf("%w: entry %q size mismatch (declared %d, read %d)", ErrInvalidPackage, name, f.UncompressedSize64, len(raw))
			}
			metadataBytes = raw
		} else {
			// 实际读取以验证 CRC/完整性并施加解压大小上限（丢弃内容，不占内存）。
			n, rerr := io.Copy(io.Discard, io.LimitReader(rc, int64(MaxVLANPackageFileBytes)+1))
			_ = rc.Close()
			if rerr != nil {
				return nil, fmt.Errorf("%w: read entry %q: %v", ErrInvalidPackage, name, rerr)
			}
			if n > int64(MaxVLANPackageFileBytes) || uint64(n) != f.UncompressedSize64 {
				return nil, fmt.Errorf("%w: entry %q size mismatch (declared %d, read %d)", ErrInvalidPackage, name, f.UncompressedSize64, n)
			}
		}
		present[name] = true
	}
	for _, req := range VLANRequiredFiles() {
		if !present[req] {
			return nil, fmt.Errorf("%w: required file %q is missing", ErrInvalidPackage, req)
		}
	}
	if metadataBytes == nil {
		return nil, fmt.Errorf("%w: extension.json is missing", ErrInvalidPackage)
	}
	meta, err := ParsePackageMetadata(metadataBytes)
	if err != nil {
		return nil, err
	}
	if err := meta.MatchesExtension(entry); err != nil {
		return nil, err
	}
	return meta, nil
}
