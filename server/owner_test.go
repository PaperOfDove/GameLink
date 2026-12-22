package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// 本文件测试与平台无关的属主保留决策核心（owner.go / preserveOwnerCore），
// 在 Windows 与 Unix 上都会运行；Unix 真实文件系统集成测试见 init_owner_unix_test.go。

func TestPreserveOwnerCoreDecisions(t *testing.T) {
	dir := t.TempDir()
	tmpPath := filepath.Join(dir, "tmp")
	if err := os.WriteFile(tmpPath, []byte("tmp"), 0o600); err != nil {
		t.Fatal(err)
	}
	tmp, err := os.OpenFile(tmpPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer tmp.Close()
	errStat := errors.New("simulated stat failure")

	tests := []struct {
		name      string
		lookup    ownerLookup
		current   fileOwnerReader
		chown     ownerChanger
		wantErr   string // 空表示期望成功
		wantErrIs error
		wantChown bool
		wantUID   int
		wantGID   int
	}{
		{
			name:   "new_file_skips_chown",
			lookup: func(string) (int, int, bool, error) { return 0, 0, false, os.ErrNotExist },
			current: func(*os.File) (int, int, error) {
				t.Fatal("current owner must not be read for new file")
				return 0, 0, nil
			},
			chown: func(*os.File, int, int) error { t.Fatal("chown must not be called for new file"); return nil },
		},
		{
			name:    "non_regular_target_skips_chown",
			lookup:  func(string) (int, int, bool, error) { return 0, 0, false, nil },
			chown:   func(*os.File, int, int) error { t.Fatal("chown must not be called for non-regular target"); return nil },
			current: func(*os.File) (int, int, error) { t.Fatal("current owner must not be read"); return 0, 0, nil },
		},
		{
			name:      "lookup_error_is_wrapped",
			lookup:    func(string) (int, int, bool, error) { return 0, 0, false, fmt.Errorf("stat: %w", errStat) },
			wantErr:   "read original ownership",
			wantErrIs: errStat,
		},
		{
			name:      "chown_success_uses_original_owner",
			lookup:    func(string) (int, int, bool, error) { return 1234, 5678, true, nil },
			chown:     func(_ *os.File, uid, gid int) error { return nil },
			current:   func(*os.File) (int, int, error) { return os.Getuid(), os.Getegid(), nil },
			wantChown: true, wantUID: 1234, wantGID: 5678,
		},
		{
			name:      "chown_failure_same_owner_falls_back_ok",
			lookup:    func(string) (int, int, bool, error) { return 1234, 5678, true, nil },
			chown:     func(*os.File, int, int) error { return syscall.EPERM },
			current:   func(*os.File) (int, int, error) { return 1234, 5678, nil },
			wantChown: true, wantUID: 1234, wantGID: 5678,
		},
		{
			name:      "chown_failure_other_owner_aborts_with_guidance",
			lookup:    func(string) (int, int, bool, error) { return 1234, 5678, true, nil },
			chown:     func(*os.File, int, int) error { return syscall.EPERM },
			current:   func(*os.File) (int, int, error) { return 0, 0, nil },
			wantChown: true, wantUID: 1234, wantGID: 5678,
			wantErr: "cannot preserve owner 1234:5678",
		},
		{
			name:      "chown_failure_and_current_stat_error_aborts",
			lookup:    func(string) (int, int, bool, error) { return 1234, 5678, true, nil },
			chown:     func(*os.File, int, int) error { return syscall.EPERM },
			current:   func(*os.File) (int, int, error) { return 0, 0, errors.New("fstat failed") },
			wantChown: true, wantUID: 1234, wantGID: 5678,
			wantErr: "cannot preserve owner 1234:5678",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			chown := tc.chown
			if tc.wantChown {
				chown = func(f *os.File, uid, gid int) error {
					called = true
					if uid != tc.wantUID || gid != tc.wantGID {
						t.Fatalf("chown args = %d:%d, want %d:%d", uid, gid, tc.wantUID, tc.wantGID)
					}
					if tc.chown == nil {
						return nil
					}
					return tc.chown(f, uid, gid)
				}
			}
			current := tc.current
			if current == nil {
				current = func(*os.File) (int, int, error) { return 0, 0, nil }
			}
			err := preserveOwnerCore("target", tmp, tc.lookup, current, chown)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				if tc.wantErrIs != nil && !errors.Is(err, tc.wantErrIs) {
					t.Fatalf("error does not wrap %v: %v", tc.wantErrIs, err)
				}
			}
			if called != tc.wantChown {
				t.Fatalf("chown called = %v, want %v", called, tc.wantChown)
			}
		})
	}
}

// TestWriteFileAtomicOwnershipHookAndFailClosed 在任意平台（含 Windows）验证 writeFileAtomic：
//   - 属主保留入口在临时文件写入之后、最终 Chmod 之前被调用（调用时临时文件仍为 CreateTemp 的 0600，
//     而落盘后的最终权限为传入的 perm）；
//   - 属主保留失败时清理临时文件、返回错误，原文件内容与权限逐字节保持不变；
//   - 属主保留成功后原子替换，权限位为传入值。
func TestWriteFileAtomicOwnershipHookAndFailClosed(t *testing.T) {
	old := ownerPreserver
	t.Cleanup(func() { ownerPreserver = old })
	withMode := func(t *testing.T, path string, perm os.FileMode) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if info.Mode().Perm() != perm {
			t.Fatalf("mode of %s = %o, want %o", path, info.Mode().Perm(), perm)
		}
	}

	t.Run("hook_runs_before_final_chmod_and_replaces", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "cfg.json")
		// Unix：CreateTemp 为 0600，最终 Chmod 为 0640。
		// Windows：权限位只体现只读属性 —— CreateTemp 报告 0666，最终 Chmod(0444) 置只读位。
		hookWantPerm, finalPerm, originalPerm := os.FileMode(0o600), os.FileMode(0o640), os.FileMode(0o640)
		if isWindows() {
			hookWantPerm, finalPerm, originalPerm = 0o666, 0o444, 0o666
		}
		if err := os.WriteFile(path, []byte("OLD"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, originalPerm); err != nil {
			t.Fatal(err)
		}
		calls := 0
		ownerPreserver = func(p string, tmp *os.File) error {
			calls++
			if p != path {
				t.Fatalf("hook path = %q, want %q", p, path)
			}
			info, err := tmp.Stat()
			if err != nil {
				return err
			}
			// 此时尚未执行最终 Chmod：Unix 上为 CreateTemp 的 0600，Windows 上为可写（0666）。
			if info.Mode().Perm() != hookWantPerm {
				t.Fatalf("mode at ownership hook = %o, want %o (hook must run before final Chmod)", info.Mode().Perm(), hookWantPerm)
			}
			return nil
		}
		if err := writeFileAtomic(path, []byte("NEW"), finalPerm); err != nil {
			t.Fatalf("writeFileAtomic: %v", err)
		}
		if calls != 1 {
			t.Fatalf("ownership hook called %d times, want 1", calls)
		}
		if b, _ := os.ReadFile(path); string(b) != "NEW" {
			t.Fatalf("content = %q, want NEW", b)
		}
		withMode(t, path, finalPerm)
	})

	t.Run("hook_failure_aborts_and_keeps_original", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "cfg.json")
		originalPerm, newPerm := os.FileMode(0o640), os.FileMode(0o600)
		if isWindows() {
			// Windows 上只读位会使 rename 覆盖只读目标失败，这里原文件保持可写（0666），
			// 仅验证失败时内容与模式不变、临时文件被清理。
			originalPerm, newPerm = 0o666, 0o600
		}
		if err := os.WriteFile(path, []byte("ORIGINAL"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, originalPerm); err != nil {
			t.Fatal(err)
		}
		hookErr := errors.New("cannot preserve owner 65532:65532: simulated EPERM")
		ownerPreserver = func(string, *os.File) error { return hookErr }
		err := writeFileAtomic(path, []byte("SHOULD-NOT-REPLACE"), newPerm)
		if !errors.Is(err, hookErr) {
			t.Fatalf("writeFileAtomic error = %v, want hook error", err)
		}
		if b, _ := os.ReadFile(path); string(b) != "ORIGINAL" {
			t.Fatalf("original file modified: %q", b)
		}
		withMode(t, path, originalPerm)
		entries, _ := os.ReadDir(dir)
		if len(entries) != 1 || entries[0].Name() != "cfg.json" {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			t.Fatalf("temporary files left behind: %v", names)
		}
	})
}
