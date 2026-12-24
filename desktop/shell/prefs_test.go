package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopPrefsDefaultAndRoundTrip(t *testing.T) {
	dir := t.TempDir()

	// 文件缺失 → 默认“每次询问”。
	if got := LoadDesktopPrefs(dir); got.Version != DesktopPrefsVersion || got.CloseBehavior != CloseAsk {
		t.Fatalf("missing file defaults = %+v", got)
	}
	// 空目录（未初始化）也不 panic、不创建文件。
	empty := ""
	if got := LoadDesktopPrefs(empty); got.CloseBehavior != CloseAsk {
		t.Fatalf("empty dir defaults = %+v", got)
	}
	if err := SaveDesktopPrefs(empty, DefaultDesktopPrefs()); err == nil {
		t.Fatal("SaveDesktopPrefs with empty data dir must fail")
	}

	for _, behavior := range []CloseBehavior{CloseAsk, CloseTray, CloseQuit} {
		if err := SaveDesktopPrefs(dir, DesktopPrefs{Version: DesktopPrefsVersion, CloseBehavior: behavior}); err != nil {
			t.Fatalf("SaveDesktopPrefs(%q): %v", behavior, err)
		}
		got := LoadDesktopPrefs(dir)
		if got.CloseBehavior != behavior || got.Version != DesktopPrefsVersion {
			t.Fatalf("round trip %q = %+v", behavior, got)
		}
	}
	// 目录内不应残留临时文件。
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != DesktopPrefsFileName {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("data dir entries = %v, want only %s", names, DesktopPrefsFileName)
	}
	// 文件内容只包含版本与关闭偏好（AutoConnect 未设置时省略；不含密钥/路径等敏感信息）。
	raw, err := os.ReadFile(filepath.Join(dir, DesktopPrefsFileName))
	if err != nil {
		t.Fatal(err)
	}
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatalf("desktop.json not valid JSON: %v", err)
	}
	if len(generic) != 2 || generic["closeBehavior"] == nil || generic["version"] == nil {
		t.Fatalf("desktop.json unexpected fields: %v", generic)
	}
	if strings.Contains(strings.ToLower(string(raw)), "key") || strings.Contains(strings.ToLower(string(raw)), "secret") ||
		strings.Contains(strings.ToLower(string(raw)), "token") {
		t.Fatalf("desktop.json must not contain sensitive fields: %s", raw)
	}
}

func TestDesktopPrefsAutoConnect(t *testing.T) {
	dir := t.TempDir()
	// 缺省（旧版/首次启动）默认自动连接。
	if got := LoadDesktopPrefs(dir); !got.AutoConnectEnabled() {
		t.Fatalf("default AutoConnectEnabled() = false, want true")
	}
	no := false
	if err := SaveDesktopPrefs(dir, DesktopPrefs{CloseBehavior: CloseTray, AutoConnect: &no}); err != nil {
		t.Fatalf("save autoConnect=false: %v", err)
	}
	got := LoadDesktopPrefs(dir)
	if got.AutoConnectEnabled() || got.CloseBehavior != CloseTray {
		t.Fatalf("round trip autoConnect=false: %+v", got)
	}
	// 保存关闭偏好但未显式带 AutoConnect 时会写回 nil；App 层始终带当前值，
	// 此处只验证 JSON 字段与显式 false 可往返。
	raw, _ := os.ReadFile(filepath.Join(dir, DesktopPrefsFileName))
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	if len(generic) != 3 || generic["autoConnect"] != false {
		t.Fatalf("desktop.json with autoConnect=false = %v", generic)
	}
	yes := true
	if err := SaveDesktopPrefs(dir, DesktopPrefs{CloseBehavior: CloseAsk, AutoConnect: &yes}); err != nil {
		t.Fatalf("save autoConnect=true: %v", err)
	}
	if got := LoadDesktopPrefs(dir); !got.AutoConnectEnabled() || got.CloseBehavior != CloseAsk {
		t.Fatalf("round trip autoConnect=true: %+v", got)
	}
	// 旧版 v1 文件（无 autoConnect 字段）→ 默认 true。
	if err := os.WriteFile(filepath.Join(dir, DesktopPrefsFileName), []byte(`{"version":1,"closeBehavior":"quit"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy := LoadDesktopPrefs(dir)
	if legacy.CloseBehavior != CloseQuit || !legacy.AutoConnectEnabled() {
		t.Fatalf("legacy without autoConnect = %+v", legacy)
	}
}

func TestDesktopPrefsLegacyCorruptAndInvalidValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, DesktopPrefsFileName)

	// 旧版 v1 desktop.json（仅有 deviceName/autoConnect 等旧字段，无 closeBehavior）：兼容读取，关闭偏好默认 ask。
	legacy := `{"version":1,"deviceName":"OLD-PC","autoConnect":true,"inviteTtl":{"a":"7d"},"inviteVersion":{"a":3}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	got := LoadDesktopPrefs(dir)
	if got.Version != DesktopPrefsVersion || got.CloseBehavior != CloseAsk {
		t.Fatalf("legacy v1 prefs = %+v, want default ask", got)
	}
	// 读取旧文件不应改写它。
	after, _ := os.ReadFile(path)
	if string(after) != legacy {
		t.Fatal("LoadDesktopPrefs must not overwrite the file")
	}

	// 损坏 JSON / 版本不符 / 非法取值 → 默认。
	cases := map[string]CloseBehavior{
		`{not json`:                                     CloseAsk,
		`[]`:                                            CloseAsk,
		`{"version":2,"closeBehavior":"tray"}`:          CloseAsk,
		`{"closeBehavior":"tray"}`:                      CloseAsk, // 缺 version 视为旧/非法 → 默认
		`{"version":1,"closeBehavior":"bogus"}`:         CloseAsk,
		`{"version":1,"closeBehavior":"tray"}`:          CloseTray,
		`{"version":1,"closeBehavior":"quit"}`:          CloseQuit,
		`{"version":1,"closeBehavior":"ask"}`:           CloseAsk,
		`{"version":1,"closeBehavior":"tray","x":1234}`: CloseTray, // 未知字段忽略
	}
	for content, want := range cases {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := LoadDesktopPrefs(dir); got.CloseBehavior != want {
			t.Fatalf("content=%s: CloseBehavior=%q want %q", content, got.CloseBehavior, want)
		}
	}

	// Normalize：写入前未知版本/偏好都会被归一。
	n := DesktopPrefs{Version: 99, CloseBehavior: "unknown"}.Normalize()
	if n.Version != DesktopPrefsVersion || n.CloseBehavior != CloseAsk {
		t.Fatalf("Normalize() = %+v", n)
	}
	// SaveDesktopPrefs 自动归一未知值后落盘为 ask。
	if err := SaveDesktopPrefs(dir, DesktopPrefs{CloseBehavior: "nonsense"}); err != nil {
		t.Fatal(err)
	}
	if got := LoadDesktopPrefs(dir); got.CloseBehavior != CloseAsk {
		t.Fatalf("saved invalid behavior normalized to %q, want ask", got.CloseBehavior)
	}
}
