package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sourceMetadata(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "extension.json"))
	if err != nil {
		t.Fatalf("read source extension.json: %v", err)
	}
	return raw
}

func makeStaging(t *testing.T, withOptional bool, mtime time.Time) (string, map[string][]byte) {
	t.Helper()
	dir := t.TempDir()
	files := map[string][]byte{
		"extension.json":           sourceMetadata(t),
		"gamelink-vlan-helper.exe": bytes.Repeat([]byte("MZ-helper-"), 200),
		"wintun.dll":               bytes.Repeat([]byte("MZ-wintun-"), 150),
		"LICENSE":                  []byte("MIT License\n\nCopyright (c) 2026 Game Link contributors\n"),
		"THIRD_PARTY_NOTICES.txt":  []byte("Wintun license text + BSD notice\n"),
	}
	if withOptional {
		files["README.txt"] = []byte("readme\r\n")
		files["wintun.sys"] = bytes.Repeat([]byte("sys-"), 50)
	}
	// Create in reverse sorted order with different mtimes to prove the archive
	// bytes do not depend on filesystem ordering or timestamps.
	names := []string{"wintun.sys", "README.txt", "THIRD_PARTY_NOTICES.txt", "LICENSE", "wintun.dll", "gamelink-vlan-helper.exe", "extension.json"}
	for i, name := range names {
		content, ok := files[name]
		if !ok {
			continue
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
		ts := mtime.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	return dir, files
}

func TestPackProducesDeterministicContractArchive(t *testing.T) {
	staging1, files1 := makeStaging(t, true, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	out1 := filepath.Join(t.TempDir(), "out1.zip")
	res1, err := Pack(staging1, out1)
	if err != nil {
		t.Fatalf("Pack #1: %v", err)
	}
	data1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data1)
	if res1.SHA256 != hex.EncodeToString(sum[:]) || res1.Size != int64(len(data1)) {
		t.Fatalf("reported size/hash mismatch: %+v vs %d %x", res1, len(data1), sum)
	}
	if res1.Path != out1 {
		t.Errorf("result path = %q, want %q", res1.Path, out1)
	}
	if len(res1.SHA256) != 64 || strings.ToLower(res1.SHA256) != res1.SHA256 {
		t.Errorf("sha256 not 64 lowercase hex: %q", res1.SHA256)
	}

	// Archive layout: allowlisted root regular files only, fixed order, fixed timestamp/mode/method.
	zr, err := zip.NewReader(bytes.NewReader(data1), int64(len(data1)))
	if err != nil {
		t.Fatalf("open produced zip: %v", err)
	}
	wantOrder := []string{"extension.json", "gamelink-vlan-helper.exe", "wintun.dll", "LICENSE", "THIRD_PARTY_NOTICES.txt", "wintun.sys", "README.txt"}
	if len(zr.File) != len(wantOrder) {
		t.Fatalf("zip entries = %d, want %d", len(zr.File), len(wantOrder))
	}
	for i, f := range zr.File {
		if f.Name != wantOrder[i] {
			t.Errorf("entry[%d] = %q, want %q", i, f.Name, wantOrder[i])
		}
		if strings.ContainsAny(f.Name, `/\`) || f.FileInfo().IsDir() || !f.Mode().IsRegular() {
			t.Errorf("entry %q is not an allowed root regular file", f.Name)
		}
		if f.Method != zip.Deflate {
			t.Errorf("entry %q method = %d, want Deflate", f.Name, f.Method)
		}
		if f.Modified.UTC().Format("2006-01-02 15:04:05") != "1980-01-01 00:00:00" {
			t.Errorf("entry %q modified = %v, want fixed 1980-01-01", f.Name, f.Modified)
		}
		// Extra may contain the Go archive/zip extended-timestamp field derived
		// from the fixed Modified time; it must be identical across rebuilds
		// (asserted below by comparing the complete archive bytes).
		if f.ModifiedDate != 0x0021 || f.ModifiedTime != 0 || f.Comment != "" {
			t.Errorf("entry %q has non-deterministic metadata: date=%#x time=%#x comment=%q", f.Name, f.ModifiedDate, f.ModifiedTime, f.Comment)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open zip entry %q: %v", f.Name, err)
		}
		var buf bytes.Buffer
		_, err = buf.ReadFrom(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read zip entry %q: %v", f.Name, err)
		}
		if !bytes.Equal(buf.Bytes(), files1[f.Name]) {
			t.Errorf("entry %q content differs from staging", f.Name)
		}
	}
	if !bytes.Equal(data1[:4], []byte("PK\x03\x04")) {
		t.Errorf("not a zip file")
	}

	// Rebuild from a fresh directory with different mtimes: bytes must be identical.
	staging2, _ := makeStaging(t, true, time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC))
	out2 := filepath.Join(t.TempDir(), "nested", "dir", "out2.zip")
	res2, err := Pack(staging2, out2)
	if err != nil {
		t.Fatalf("Pack #2: %v", err)
	}
	data2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data1, data2) || res1.SHA256 != res2.SHA256 || res1.Size != res2.Size {
		t.Fatalf("archive is not deterministic: sha1=%s sha2=%s sizes=%d/%d", res1.SHA256, res2.SHA256, res1.Size, res2.Size)
	}
	// Rebuild over an existing output path succeeds.
	res3, err := Pack(staging1, out1)
	if err != nil || res3.SHA256 != res1.SHA256 {
		t.Fatalf("rebuild over existing output: %+v %v", res3, err)
	}
}

func TestPackOmitsAbsentOptionalFiles(t *testing.T) {
	staging, _ := makeStaging(t, false, time.Now())
	out := filepath.Join(t.TempDir(), "minimal.zip")
	res, err := Pack(staging, out)
	if err != nil {
		t.Fatalf("Pack: %v", err)
	}
	want := []string{"extension.json", "gamelink-vlan-helper.exe", "wintun.dll", "LICENSE", "THIRD_PARTY_NOTICES.txt"}
	if strings.Join(res.Files, ",") != strings.Join(want, ",") {
		t.Errorf("files = %v, want %v", res.Files, want)
	}
}

func TestPackRejectsInvalidStagingWithoutTouchingOutput(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(t *testing.T, dir string)
		want   string
	}{
		{"missing_required", func(t *testing.T, dir string) {
			_ = os.Remove(filepath.Join(dir, "wintun.dll"))
		}, "missing required file"},
		{"unknown_file", func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, "extra.dll"), []byte("x"), 0o644)
		}, "disallowed entry"},
		{"unknown_file_in_place_of_optional", func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, "wintun.sys"), []byte("ok"), 0o644)
			_ = os.WriteFile(filepath.Join(dir, "other.txt"), []byte("x"), 0o644)
		}, "disallowed entry"},
		{"subdirectory", func(t *testing.T, dir string) {
			if err := os.Mkdir(filepath.Join(dir, "bin"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "disallowed entry"},
		{"invalid_metadata_json", func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, "extension.json"), []byte(`{"schema":1,`), 0o644)
		}, "extension.json"},
		{"unsupported_version", func(t *testing.T, dir string) {
			raw, _ := os.ReadFile(filepath.Join(dir, "extension.json"))
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			m["version"] = "1.0.1"
			out, _ := json.Marshal(m)
			_ = os.WriteFile(filepath.Join(dir, "extension.json"), out, 0o644)
		}, "only supports virtual-lan 1.0.0"},
		{"wrong_min_client_version", func(t *testing.T, dir string) {
			raw, _ := os.ReadFile(filepath.Join(dir, "extension.json"))
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			m["min_client_version"] = "0.2.4"
			out, _ := json.Marshal(m)
			_ = os.WriteFile(filepath.Join(dir, "extension.json"), out, 0o644)
		}, "min_client_version/min_server_version"},
		{"wrong_platform", func(t *testing.T, dir string) {
			raw, _ := os.ReadFile(filepath.Join(dir, "extension.json"))
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			m["platforms"] = []string{"linux"}
			out, _ := json.Marshal(m)
			_ = os.WriteFile(filepath.Join(dir, "extension.json"), out, 0o644)
		}, "platform"},
		{"wrong_service_name", func(t *testing.T, dir string) {
			raw, _ := os.ReadFile(filepath.Join(dir, "extension.json"))
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			m["service_name"] = "OtherService"
			out, _ := json.Marshal(m)
			_ = os.WriteFile(filepath.Join(dir, "extension.json"), out, 0o644)
		}, "helper/service/wintun names"},
		{"unknown_metadata_field", func(t *testing.T, dir string) {
			raw, _ := os.ReadFile(filepath.Join(dir, "extension.json"))
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			m["script"] = "powershell -enc ..."
			out, _ := json.Marshal(m)
			_ = os.WriteFile(filepath.Join(dir, "extension.json"), out, 0o644)
		}, "extension.json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			staging, _ := makeStaging(t, true, time.Now())
			tc.mutate(t, staging)
			outDir := t.TempDir()
			out := filepath.Join(outDir, "keep.zip")
			sentinel := []byte("PREVIOUS-VALID-ARCHIVE-SENTINEL")
			if err := os.WriteFile(out, sentinel, 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Pack(staging, out)
			if err == nil {
				t.Fatalf("Pack accepted invalid staging")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want substring %q", err, tc.want)
			}
			got, rerr := os.ReadFile(out)
			if rerr != nil {
				t.Fatal(rerr)
			}
			if !bytes.Equal(got, sentinel) {
				t.Errorf("failed Pack modified existing output file")
			}
			entries, _ := os.ReadDir(outDir)
			for _, e := range entries {
				if e.Name() != "keep.zip" {
					t.Errorf("failed Pack left temp file %q in output dir", e.Name())
				}
			}
		})
	}
}

func TestPackRunCLIOutput(t *testing.T) {
	staging, _ := makeStaging(t, false, time.Now())
	out := filepath.Join(t.TempDir(), "cli.zip")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-Dir", staging, "-Out", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit=%d stderr=%s", code, stderr.String())
	}
	text := stdout.String()
	for _, prefix := range []string{"package=", "size=", "sha256=", "files="} {
		if !strings.Contains(text, prefix) {
			t.Errorf("stdout missing %q: %s", prefix, text)
		}
	}
	if !strings.Contains(text, "files=LICENSE,THIRD_PARTY_NOTICES.txt,extension.json,gamelink-vlan-helper.exe,wintun.dll") {
		t.Errorf("files listing unexpected: %s", text)
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("output missing: %v", err)
	}
	// Missing flags -> usage error code 2.
	stderr.Reset()
	if code := run([]string{"-Dir", staging}, &stdout, &stderr); code != 2 {
		t.Errorf("missing -Out exit=%d, want 2", code)
	}
	// Bad staging -> exit 1 and no output.
	bad := t.TempDir()
	badOut := filepath.Join(t.TempDir(), "bad.zip")
	stderr.Reset()
	if code := run([]string{"-Dir", bad, "-Out", badOut}, &stdout, &stderr); code != 1 {
		t.Errorf("empty staging exit=%d, want 1", code)
	}
	if _, err := os.Stat(badOut); !os.IsNotExist(err) {
		t.Errorf("bad staging produced output")
	}
}
