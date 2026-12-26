package extmanifest

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

type testZipEntry struct {
	name  string
	data  []byte
	mode  os.FileMode // 0 表示使用默认普通文件权限
	flags uint16
}

func buildTestZip(t *testing.T, entries []testZipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		fh := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode == 0 {
			fh.SetMode(0o644)
		} else {
			fh.SetMode(e.mode)
		}
		if e.flags != 0 {
			fh.Flags = e.flags
			fh.Method = zip.Store
		}
		w, err := zw.CreateHeader(fh)
		if err != nil {
			t.Fatalf("zip CreateHeader(%q): %v", e.name, err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatalf("zip Write(%q): %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip Close: %v", err)
	}
	return buf.Bytes()
}

func validPackageMetadata() PackageMetadata {
	return PackageMetadata{
		Schema:           PackageMetadataSchema,
		ID:               ExtensionIDVirtualLAN,
		Version:          ExtensionVersionVirtualLAN,
		Name:             "虚拟局域网",
		Description:      "通过 Game Link 组起 IPv4 虚拟局域网",
		Platforms:        []string{PlatformWindows},
		MinClientVersion: "0.2.5",
		MinServerVersion: "0.2.5",
		HelperExecutable: VLANHelperExecutable,
		ServiceName:      VLANServiceName,
		WintunDLL:        VLANWintunDLL,
	}
}

func validVLANPackageEntries(t *testing.T, meta PackageMetadata) []testZipEntry {
	t.Helper()
	metaRaw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	return []testZipEntry{
		{name: "extension.json", data: metaRaw},
		{name: VLANHelperExecutable, data: []byte("synthetic helper exe bytes")},
		{name: VLANWintunDLL, data: []byte("synthetic wintun dll bytes")},
		{name: "LICENSE", data: []byte("synthetic license")},
		{name: "THIRD_PARTY_NOTICES.txt", data: []byte("synthetic third-party notices")},
	}
}

func extensionForPackageBytes(data []byte) Extension {
	e := testExtension()
	sum := sha256.Sum256(data)
	e.Size = int64(len(data))
	e.SHA256 = hex.EncodeToString(sum[:])
	return e
}

func TestVerifyVLANPackageValid(t *testing.T) {
	meta := validPackageMetadata()
	zipData := buildTestZip(t, validVLANPackageEntries(t, meta))
	entry := extensionForPackageBytes(zipData)
	got, err := VerifyVLANPackage(zipData, entry)
	if err != nil {
		t.Fatalf("VerifyVLANPackage(valid): %v", err)
	}
	if !reflect.DeepEqual(*got, meta) {
		t.Fatalf("metadata mismatch:\n got %+v\nwant %+v", *got, meta)
	}
	// 可选文件也接受。
	entries := validVLANPackageEntries(t, meta)
	entries = append(entries, testZipEntry{name: "wintun.sys", data: []byte("synthetic driver")}, testZipEntry{name: "README.txt", data: []byte("readme")})
	zipWithOptional := buildTestZip(t, entries)
	if _, err := VerifyVLANPackage(zipWithOptional, extensionForPackageBytes(zipWithOptional)); err != nil {
		t.Fatalf("optional allowlisted files rejected: %v", err)
	}
	// 允许列表/副本。
	wantReq := []string{"extension.json", "gamelink-vlan-helper.exe", "wintun.dll", "LICENSE", "THIRD_PARTY_NOTICES.txt"}
	if !reflect.DeepEqual(VLANRequiredFiles(), wantReq) {
		t.Fatalf("VLANRequiredFiles = %v", VLANRequiredFiles())
	}
	if !reflect.DeepEqual(VLANOptionalFiles(), []string{"wintun.sys", "README.txt"}) {
		t.Fatalf("VLANOptionalFiles = %v", VLANOptionalFiles())
	}
	for _, n := range append(wantReq, "wintun.sys", "README.txt") {
		if !IsAllowedVLANPackageFile(n) {
			t.Errorf("IsAllowedVLANPackageFile(%q) = false", n)
		}
	}
	for _, n := range []string{"", "evil.exe", "README.md", "WINTUN.DLL", "sub/wintun.dll", `sub\wintun.dll`, "../wintun.dll", "gamelink-vlan-helper.exe/"} {
		if IsAllowedVLANPackageFile(n) {
			t.Errorf("IsAllowedVLANPackageFile(%q) = true, want false", n)
		}
	}
	reqCopy := VLANRequiredFiles()
	reqCopy[0] = "mutated"
	if VLANRequiredFiles()[0] != "extension.json" {
		t.Fatal("VLANRequiredFiles must return a defensive copy")
	}
}

func TestPackageMetadataValidateAndParse(t *testing.T) {
	base := validPackageMetadata()
	if err := base.Validate(); err != nil {
		t.Fatalf("valid metadata rejected: %v", err)
	}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"schema":1`, `"id":"virtual-lan"`, `"version":"1.0.0"`, `"helper_executable":"gamelink-vlan-helper.exe"`,
		`"service_name":"GameLinkVlanHelper"`, `"wintun_dll":"wintun.dll"`, `"min_client_version":"0.2.5"`, `"min_server_version":"0.2.5"`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("extension.json missing %s: %s", key, raw)
		}
	}
	parsed, err := ParsePackageMetadata(raw)
	if err != nil || !reflect.DeepEqual(*parsed, base) {
		t.Fatalf("ParsePackageMetadata: %+v %v", parsed, err)
	}
	// 严格解析：未知字段、尾随数据、超大、空、坏 JSON 均拒绝。
	for name, data := range map[string][]byte{
		"empty":         nil,
		"bad_json":      []byte(`{"schema":`),
		"unknown_field": []byte(strings.TrimSuffix(string(raw), "}") + `,"unsigned_extra":true}`),
		"trailing_data": append(append([]byte(nil), raw...), []byte(" {}")...),
		"too_large":     []byte(strings.Repeat(" ", MaxPackageMetadataBytes+1)),
	} {
		if _, err := ParsePackageMetadata(data); !errors.Is(err, ErrInvalidPackageMetadata) {
			t.Errorf("%s: err = %v, want ErrInvalidPackageMetadata", name, err)
		}
	}

	clone := func() PackageMetadata {
		m := base
		m.Platforms = append([]string(nil), base.Platforms...)
		return m
	}
	cases := map[string]func(m *PackageMetadata){
		"schema_zero":        func(m *PackageMetadata) { m.Schema = 0 },
		"schema_two":         func(m *PackageMetadata) { m.Schema = 2 },
		"id_bad":             func(m *PackageMetadata) { m.ID = "Virtual_LAN" },
		"version_bad":        func(m *PackageMetadata) { m.Version = "1.0" },
		"name_empty":         func(m *PackageMetadata) { m.Name = "" },
		"name_control":       func(m *PackageMetadata) { m.Name = "a\nb" },
		"description_empty":  func(m *PackageMetadata) { m.Description = "" },
		"description_padded": func(m *PackageMetadata) { m.Description = "x " },
		"platforms_nil":      func(m *PackageMetadata) { m.Platforms = nil },
		"platforms_linux":    func(m *PackageMetadata) { m.Platforms = []string{"linux"} },
		"platforms_dup":      func(m *PackageMetadata) { m.Platforms = []string{"windows", "windows"} },
		"min_client_bad":     func(m *PackageMetadata) { m.MinClientVersion = "0.2" },
		"min_server_bad":     func(m *PackageMetadata) { m.MinServerVersion = "v0.2.5" },
		"helper_empty":       func(m *PackageMetadata) { m.HelperExecutable = "" },
		"helper_no_ext":      func(m *PackageMetadata) { m.HelperExecutable = "helper" },
		"helper_upper_ext":   func(m *PackageMetadata) { m.HelperExecutable = "helper.EXE" },
		"helper_just_ext":    func(m *PackageMetadata) { m.HelperExecutable = ".exe" },
		"helper_slash":       func(m *PackageMetadata) { m.HelperExecutable = "sub/helper.exe" },
		"helper_backslash":   func(m *PackageMetadata) { m.HelperExecutable = `sub\helper.exe` },
		"helper_dotdot":      func(m *PackageMetadata) { m.HelperExecutable = "a..b.exe" },
		"helper_too_long":    func(m *PackageMetadata) { m.HelperExecutable = strings.Repeat("a", 61) + ".exe" },
		"service_empty":      func(m *PackageMetadata) { m.ServiceName = "" },
		"service_digit":      func(m *PackageMetadata) { m.ServiceName = "1Service" },
		"service_space":      func(m *PackageMetadata) { m.ServiceName = "bad service" },
		"service_slash":      func(m *PackageMetadata) { m.ServiceName = "bad/service" },
		"service_too_long":   func(m *PackageMetadata) { m.ServiceName = "S" + strings.Repeat("a", 64) },
		"wintun_empty":       func(m *PackageMetadata) { m.WintunDLL = "" },
		"wintun_other":       func(m *PackageMetadata) { m.WintunDLL = "other.dll" },
		"wintun_uppercase":   func(m *PackageMetadata) { m.WintunDLL = "WINTUN.DLL" },
	}
	for name, mod := range cases {
		m := clone()
		mod(&m)
		if err := m.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		} else if !errors.Is(err, ErrInvalidPackageMetadata) {
			t.Errorf("%s: err = %v, want ErrInvalidPackageMetadata", name, err)
		}
		if name == "schema_zero" || name == "schema_two" {
			if err := m.Validate(); !errors.Is(err, ErrUnsupportedSchema) {
				t.Errorf("%s: err must also match ErrUnsupportedSchema: %v", name, err)
			}
		}
	}
	// 非 virtual-lan 的合法通用 helper 名称可通过通用 Validate（随后由 MatchesExtension 按 id 约束）。
	generic := clone()
	generic.HelperExecutable, generic.ServiceName = "other-helper.exe", "OtherHelper"
	if err := generic.Validate(); err != nil {
		t.Errorf("generic valid executable/service names should pass Validate: %v", err)
	}
}

func TestPackageMetadataMatchesExtension(t *testing.T) {
	entry := testExtension()
	meta := validPackageMetadata()
	if err := meta.MatchesExtension(entry); err != nil {
		t.Fatalf("matching metadata rejected: %v", err)
	}
	// 名称/简介文案不要求逐字一致（以清单为准）。
	renamed := meta
	renamed.Name, renamed.Description = "虚拟局域网（测试）", "不同简介"
	if err := renamed.MatchesExtension(entry); err != nil {
		t.Errorf("name/description difference should be allowed: %v", err)
	}
	mismatch := map[string]func(m *PackageMetadata){
		"id":           func(m *PackageMetadata) { m.ID = "other-ext" },
		"version":      func(m *PackageMetadata) { m.Version = "1.0.1" },
		"min_client":   func(m *PackageMetadata) { m.MinClientVersion = "0.2.6" },
		"min_server":   func(m *PackageMetadata) { m.MinServerVersion = "0.2.6" },
		"helper":       func(m *PackageMetadata) { m.HelperExecutable = "other-helper.exe" },
		"service_name": func(m *PackageMetadata) { m.ServiceName = "OtherVlanService" },
	}
	for name, mod := range mismatch {
		m := meta
		mod(&m)
		err := m.MatchesExtension(entry)
		if !errors.Is(err, ErrPackageMismatch) {
			t.Errorf("%s: err = %v, want ErrPackageMismatch", name, err)
		}
	}
	// 非法元数据/非法清单条目在匹配时也被拒绝。
	badMeta := meta
	badMeta.WintunDLL = "evil.dll"
	if err := badMeta.MatchesExtension(entry); !errors.Is(err, ErrInvalidPackageMetadata) {
		t.Errorf("bad wintun_dll err = %v, want ErrInvalidPackageMetadata", err)
	}
	badEntry := entry
	badEntry.DownloadURL = "https://evil.example/x.zip"
	if err := meta.MatchesExtension(badEntry); !errors.Is(err, ErrPackageMismatch) {
		t.Errorf("bad manifest entry err = %v, want ErrPackageMismatch", err)
	}
}

func TestVerifyVLANPackageRejections(t *testing.T) {
	meta := validPackageMetadata()
	metaRaw, _ := json.Marshal(meta)
	validZip := buildTestZip(t, validVLANPackageEntries(t, meta))

	expect := func(name string, zipData []byte, mutate func(e *Extension), want error) {
		t.Helper()
		e := extensionForPackageBytes(zipData)
		if mutate != nil {
			mutate(&e)
		}
		if _, err := VerifyVLANPackage(zipData, e); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want errors.Is(%v)", name, err, want)
		}
	}

	// 1) 清单大小/哈希不符。
	expect("size_mismatch", validZip, func(e *Extension) { e.Size++ }, ErrPackageSizeMismatch)
	expect("hash_mismatch", validZip, func(e *Extension) { e.SHA256 = strings.Repeat("cd", 32) }, ErrPackageHashMismatch)

	// 2) 必选文件缺失。
	baseEntries := validVLANPackageEntries(t, meta)
	for i, req := range VLANRequiredFiles() {
		var without []testZipEntry
		for _, en := range baseEntries {
			if en.name != req {
				without = append(without, en)
			}
		}
		if len(without) != len(baseEntries)-1 {
			t.Fatalf("required file %d (%s) missing from test fixture", i, req)
		}
		expect("missing_"+req, buildTestZip(t, without), nil, ErrInvalidPackage)
	}

	// 3) 不允许的条目/路径/重复/大小写变体/目录/符号链接/加密。
	addEntry := func(en testZipEntry) []testZipEntry {
		return append(append([]testZipEntry(nil), baseEntries...), en)
	}
	badEntries := map[string][]testZipEntry{
		"extra_exe":        addEntry(testZipEntry{name: "evil.exe", data: []byte("x")}),
		"extra_readme_md":  addEntry(testZipEntry{name: "README.md", data: []byte("x")}),
		"subdirectory":     addEntry(testZipEntry{name: "sub/wintun.dll", data: []byte("x")}),
		"traversal_dotdot": addEntry(testZipEntry{name: "../wintun.dll", data: []byte("x")}),
		"traversal_mid":    addEntry(testZipEntry{name: "sub/../../evil.exe", data: []byte("x")}),
		"absolute_path":    addEntry(testZipEntry{name: "/wintun.dll", data: []byte("x")}),
		"backslash":        addEntry(testZipEntry{name: `sub\wintun.dll`, data: []byte("x")}),
		"duplicate_entry":  addEntry(testZipEntry{name: "wintun.dll", data: []byte("dup")}),
		"case_variant":     addEntry(testZipEntry{name: "WINTUN.DLL", data: []byte("x")}),
		"directory_entry":  addEntry(testZipEntry{name: "extra/", data: nil, mode: os.ModeDir | 0o755}),
		"symlink_entry":    addEntry(testZipEntry{name: "README.txt", data: []byte("C:\\Windows\\System32\\cmd.exe"), mode: os.ModeSymlink | 0o777}),
		"encrypted_entry":  addEntry(testZipEntry{name: "README.txt", data: []byte("x"), flags: 0x1}),
	}
	for name, entries := range badEntries {
		expect(name, buildTestZip(t, entries), nil, ErrInvalidPackage)
	}

	// 4) 元数据与已签名清单不一致 / extension.json 非法。
	metaCases := map[string]struct {
		mod  func(m *PackageMetadata)
		want error
	}{
		"meta_version":    {func(m *PackageMetadata) { m.Version = "1.0.1" }, ErrPackageMismatch},
		"meta_id":         {func(m *PackageMetadata) { m.ID = "other-ext" }, ErrPackageMismatch},
		"meta_min_client": {func(m *PackageMetadata) { m.MinClientVersion = "0.2.6" }, ErrPackageMismatch},
		"meta_min_server": {func(m *PackageMetadata) { m.MinServerVersion = "0.2.6" }, ErrPackageMismatch},
		"meta_helper":     {func(m *PackageMetadata) { m.HelperExecutable = "other-helper.exe" }, ErrPackageMismatch},
		"meta_service":    {func(m *PackageMetadata) { m.ServiceName = "OtherService" }, ErrPackageMismatch},
		"meta_bad_schema": {func(m *PackageMetadata) { m.Schema = 2 }, ErrInvalidPackageMetadata},
		"meta_bad_wintun": {func(m *PackageMetadata) { m.WintunDLL = "other.dll" }, ErrInvalidPackageMetadata},
		"meta_unknown":    {func(m *PackageMetadata) { m.Name = "" }, ErrInvalidPackageMetadata},
	}
	for name, tc := range metaCases {
		m := meta
		m.Platforms = append([]string(nil), meta.Platforms...)
		tc.mod(&m)
		mRaw, _ := json.Marshal(m)
		entries := validVLANPackageEntries(t, meta)
		entries[0] = testZipEntry{name: "extension.json", data: mRaw}
		expect(name, buildTestZip(t, entries), nil, tc.want)
	}
	for name, rawMeta := range map[string][]byte{
		"meta_invalid_json":  []byte(`{"schema":`),
		"meta_unknown_field": []byte(strings.TrimSuffix(string(metaRaw), "}") + `,"extra":1}`),
		"meta_array":         []byte(`[]`),
	} {
		entries := validVLANPackageEntries(t, meta)
		entries[0] = testZipEntry{name: "extension.json", data: rawMeta}
		expect(name, buildTestZip(t, entries), nil, ErrInvalidPackageMetadata)
	}
	// 5) entry 版本/ID 不被该验证器支持 → ErrPackageMismatch（仍由签名哈希先通过）。
	for name, mut := range map[string]func(e *Extension){
		"entry_version_1_0_1": func(e *Extension) {
			e.Version = "1.0.1"
			e.AssetName = "gamelink-ext-virtual-lan-1.0.1.zip"
			e.DownloadURL = DownloadURLFor(e.ReleaseTag, e.AssetName)
		},
		"entry_id_other": func(e *Extension) { e.ID = "other-ext" },
	} {
		expect(name, validZip, mut, ErrPackageMismatch)
	}
	// 6) 非 zip 数据（大小/哈希匹配清单）。
	garbage := []byte("this is not a zip archive at all")
	expect("not_a_zip", garbage, nil, ErrInvalidPackage)
	// 7) 空 zip。
	emptyZip := buildTestZip(t, nil)
	expect("empty_zip", emptyZip, nil, ErrInvalidPackage)
}
