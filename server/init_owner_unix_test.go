//go:build unix

package server

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func ownerOfFile(t *testing.T, path string) (uid, gid int) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("no syscall.Stat_t for %s", path)
	}
	return int(st.Uid), int(st.Gid)
}

func modeOfFile(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Mode().Perm()
}

// swapOwnerHooks 临时替换 Unix 属主注入点（statOriginalOwner / chownReplacement），测试结束时还原。
func swapOwnerHooks(t *testing.T, statFn func(string) (int, int, bool, error), chownFn func(*os.File, int, int) error) {
	t.Helper()
	oldStat, oldChown := statOriginalOwner, chownReplacement
	if statFn != nil {
		statOriginalOwner = statFn
	}
	if chownFn != nil {
		chownReplacement = chownFn
	}
	t.Cleanup(func() {
		statOriginalOwner = oldStat
		chownReplacement = oldChown
	})
}

// dirTempOwner 返回在 dir 中新建文件的实际 uid/gid（用于模拟“临时文件已属于当前用户”的情形）。
func dirTempOwner(t *testing.T, dir string) (int, int) {
	t.Helper()
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		t.Fatalf("create probe: %v", err)
	}
	name := f.Name()
	uid, gid, err := fileOwnerFromFile(f)
	_ = f.Close()
	_ = os.Remove(name)
	if err != nil {
		t.Fatalf("probe owner: %v", err)
	}
	return uid, gid
}

// TestInitRotateAndForcePreserveOwnerOnUnix 用真实文件系统验证 Unix 覆盖写：
//   - 权限位保留（非 Windows 断言）；
//   - 若执行者有权 chown（如 root），属主/属组恢复为原文件（模拟 root:gamelink 配置、
//     gamelink:gamelink 私钥/证书在 --rotate-host-key 与 --force 后保持原属主）；
//   - 非特权执行者：原文件属主为本人时 chown 同值（或已相同）无损，rotate/--force 成功。
func TestInitRotateAndForcePreserveOwnerOnUnix(t *testing.T) {
	dir := t.TempDir()
	cfgPath, certPath, keyPath, statePath := initPaths(dir)
	opts := InitOptions{ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, StateFile: statePath}
	if _, err := Init(opts); err != nil {
		t.Fatalf("Init: %v", err)
	}

	uid, gid := ownerOfFile(t, cfgPath)
	simulated := false
	if os.Geteuid() == 0 {
		// root：把配置/证书/私钥改为“服务用户”属主（65532:65532，如同 root:gamelink 部署），
		// 验证覆盖写后属主保留。配置另收紧为 0640。
		for _, p := range []string{cfgPath, certPath, keyPath} {
			if err := os.Chown(p, 65532, 65532); err != nil {
				t.Fatalf("chown %s: %v", p, err)
			}
		}
		uid, gid = 65532, 65532
		simulated = true
	}
	if err := os.Chmod(cfgPath, 0o640); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	keyBefore, _ := os.ReadFile(keyPath)
	certBefore, _ := os.ReadFile(certPath)

	// --rotate-host-key：只更新配置；配置属主/属组/权限位保留，私钥/证书字节不变。
	if _, err := Init(InitOptions{ConfigPath: cfgPath, RotateHostKey: true}); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if u, g := ownerOfFile(t, cfgPath); u != uid || g != gid {
		t.Fatalf("rotate changed config owner to %d:%d (simulated=%v), want %d:%d", u, g, simulated, uid, gid)
	}
	if m := modeOfFile(t, cfgPath); m != 0o640 {
		t.Fatalf("rotate changed config mode to %o, want 0640", m)
	}
	if b, _ := os.ReadFile(keyPath); !bytes.Equal(b, keyBefore) {
		t.Fatal("rotate modified key file")
	}
	if b, _ := os.ReadFile(certPath); !bytes.Equal(b, certBefore) {
		t.Fatal("rotate modified cert file")
	}

	// --force：重新生成配置/证书/私钥；三者的属主/属组保留（模拟服务用户时），
	// 配置权限位保留 0640，私钥 0600、证书 0644。
	if _, err := Init(InitOptions{ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, StateFile: statePath, Force: true}); err != nil {
		t.Fatalf("force init: %v", err)
	}
	for _, p := range []string{cfgPath, certPath, keyPath} {
		if u, g := ownerOfFile(t, p); u != uid || g != gid {
			t.Fatalf("force init changed %s owner to %d:%d (simulated=%v), want %d:%d", p, u, g, simulated, uid, gid)
		}
	}
	if m := modeOfFile(t, cfgPath); m != 0o640 {
		t.Fatalf("force init changed config mode to %o, want 0640", m)
	}
	if m := modeOfFile(t, keyPath); m != 0o600 {
		t.Fatalf("force init key mode = %o, want 0600", m)
	}
	if m := modeOfFile(t, certPath); m != 0o644 {
		t.Fatalf("force init cert mode = %o, want 0644", m)
	}

	// 新建文件（state 由运行期首次创建）：属主为执行者，权限 0600；再次写入保留属主。
	if err := writeFileAtomic(statePath, []byte(`{"version":1,"rooms":[]}`), 0o600); err != nil {
		t.Fatalf("write state: %v", err)
	}
	// 新建文件的 uid 为执行者；gid 通常为执行者 egid，若目录带 setgid 位则继承目录属组，
	// 因此用同目录探测文件的实际 gid 作为期望值（兼容 setgid 临时目录）。
	_, wantStateGID := dirTempOwner(t, filepath.Dir(statePath))
	if u, g := ownerOfFile(t, statePath); u != os.Getuid() || g != wantStateGID {
		t.Fatalf("new state file owner = %d:%d, want %d:%d", u, g, os.Getuid(), wantStateGID)
	}
	if m := modeOfFile(t, statePath); m != 0o600 {
		t.Fatalf("state mode = %o, want 0600", m)
	}
	if err := writeFileAtomic(statePath, []byte(`{"version":1,"rooms":[],"updated":true}`), 0o600); err != nil {
		t.Fatalf("rewrite state: %v", err)
	}
	if u, g := ownerOfFile(t, statePath); u != os.Getuid() || g != wantStateGID {
		t.Fatalf("rewritten state owner = %d:%d, want %d:%d", u, g, os.Getuid(), wantStateGID)
	}
}

// TestPreserveOwnerInjectionPointsOnUnix 用注入点（不依赖 root 或特定 umask）确定性地验证：
// chown 在 chmod 之前且参数为原属主；同属主 chown 失败的无害回退；不同属主失败时中止覆盖；
// 新建文件不 chown；stat 失败报错。
func TestPreserveOwnerInjectionPointsOnUnix(t *testing.T) {
	t.Run("chown_before_chmod_with_original_owner", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "file.cfg")
		if err := os.WriteFile(path, []byte("OLD"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o640); err != nil {
			t.Fatal(err)
		}
		wantUID, wantGID := ownerOfFile(t, path)
		type call struct {
			uid, gid int
			mode     os.FileMode
		}
		var calls []call
		swapOwnerHooks(t, nil, func(f *os.File, uid, gid int) error {
			info, err := f.Stat()
			if err != nil {
				return err
			}
			calls = append(calls, call{uid: uid, gid: gid, mode: info.Mode().Perm()})
			return nil // 模拟 chown 成功（不真正改属主）
		})
		if err := writeFileAtomic(path, []byte("NEW"), 0o640); err != nil {
			t.Fatalf("writeFileAtomic: %v", err)
		}
		if len(calls) != 1 {
			t.Fatalf("chown called %d times, want 1", len(calls))
		}
		if calls[0].uid != wantUID || calls[0].gid != wantGID {
			t.Fatalf("chown args = %d:%d, want original owner %d:%d", calls[0].uid, calls[0].gid, wantUID, wantGID)
		}
		// CreateTemp 创建的临时文件为 0600；chown 时看到的是 0600 而不是最终 0640，
		// 证明 fchown 发生在 Chmod(perm) 之前（chown 清除 setuid 位的问题由随后的 Chmod 兜底）。
		if calls[0].mode != 0o600 {
			t.Fatalf("mode at chown time = %o, want 0600 (chown must run before final chmod)", calls[0].mode)
		}
		if m := modeOfFile(t, path); m != 0o640 {
			t.Fatalf("final mode = %o, want 0640", m)
		}
		if b, _ := os.ReadFile(path); string(b) != "NEW" {
			t.Fatalf("content = %q, want NEW", b)
		}
	})

	t.Run("chown_failure_same_owner_is_harmless", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "file.cfg")
		if err := os.WriteFile(path, []byte("OLD"), 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o640); err != nil {
			t.Fatal(err)
		}
		curUID, curGID := dirTempOwner(t, dir)
		swapOwnerHooks(t,
			func(string) (int, int, bool, error) { return curUID, curGID, true, nil },
			func(*os.File, int, int) error { return syscall.EPERM },
		)
		if err := writeFileAtomic(path, []byte("NEW"), 0o640); err != nil {
			t.Fatalf("same-owner chown failure should fall back safely: %v", err)
		}
		if b, _ := os.ReadFile(path); string(b) != "NEW" {
			t.Fatalf("content = %q", b)
		}
		if m := modeOfFile(t, path); m != 0o640 {
			t.Fatalf("mode = %o, want 0640", m)
		}
	})

	t.Run("chown_failure_other_owner_aborts_and_preserves_original", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "file.cfg")
		if err := os.WriteFile(path, []byte("ORIGINAL"), 0o640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o640); err != nil {
			t.Fatal(err)
		}
		curUID, curGID := dirTempOwner(t, dir)
		swapOwnerHooks(t,
			func(string) (int, int, bool, error) { return curUID + 4242, curGID + 4242, true, nil },
			func(*os.File, int, int) error { return syscall.EPERM },
		)
		err := writeFileAtomic(path, []byte("SHOULD-NOT-REPLACE"), 0o600)
		if err == nil {
			t.Fatal("writeFileAtomic should fail when ownership cannot be preserved")
		}
		if !strings.Contains(err.Error(), "cannot preserve owner") {
			t.Fatalf("error lacks clear guidance: %v", err)
		}
		if b, _ := os.ReadFile(path); string(b) != "ORIGINAL" {
			t.Fatalf("original file was modified: %q", b)
		}
		if m := modeOfFile(t, path); m != 0o640 {
			t.Fatalf("original mode changed: %o", m)
		}
		// 临时文件必须被清理，目录中只剩原文件。
		entries, _ := os.ReadDir(dir)
		if len(entries) != 1 || entries[0].Name() != "file.cfg" {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			t.Fatalf("temporary files left behind: %v", names)
		}
	})

	t.Run("new_file_is_not_chowned", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "new.cfg")
		chownCalled := false
		swapOwnerHooks(t, nil, func(*os.File, int, int) error {
			chownCalled = true
			return errors.New("must not be called for a new file")
		})
		if err := writeFileAtomic(path, []byte("NEW"), 0o640); err != nil {
			t.Fatalf("writeFileAtomic(new): %v", err)
		}
		if chownCalled {
			t.Fatal("chown called for a new file")
		}
		if m := modeOfFile(t, path); m != 0o640 {
			t.Fatalf("mode = %o, want 0640", m)
		}
	})

	t.Run("stat_error_aborts_without_replacing", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "file.cfg")
		if err := os.WriteFile(path, []byte("ORIGINAL"), 0o640); err != nil {
			t.Fatal(err)
		}
		statErr := errors.New("simulated stat failure")
		swapOwnerHooks(t, func(string) (int, int, bool, error) { return 0, 0, false, fmt.Errorf("stat: %w", statErr) }, nil)
		if err := writeFileAtomic(path, []byte("NEW"), 0o640); err == nil || !errors.Is(err, statErr) {
			t.Fatalf("want wrapped stat error, got %v", err)
		}
		if b, _ := os.ReadFile(path); string(b) != "ORIGINAL" {
			t.Fatalf("original modified after stat error: %q", b)
		}
	})
}

// TestInitRotateAndForceFailSafelyWhenOwnershipCannotBePreservedUnavailable 验证 CLI 入口
// （Init --rotate-host-key / --force）在属主无法保留时返回清晰错误且不改动原配置。
// 通过注入点模拟“原文件属主不是当前用户且 chown 失败”，无需 root 即可在任意 Unix 上运行。
func TestInitRotateAndForceFailSafelyWhenOwnershipCannotBePreserved(t *testing.T) {
	dir := t.TempDir()
	cfgPath, certPath, keyPath, statePath := initPaths(dir)
	opts := InitOptions{ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, StateFile: statePath}
	if _, err := Init(opts); err != nil {
		t.Fatalf("Init: %v", err)
	}
	cfgBefore, _ := os.ReadFile(cfgPath)
	curUID, curGID := dirTempOwner(t, dir)

	// 仅对配置文件模拟“属主为他人（非当前用户）”且 chown 被拒（EPERM）；其它路径走真实逻辑。
	cfgAbs := filepath.Clean(cfgPath)
	swapOwnerHooks(t,
		func(path string) (int, int, bool, error) {
			if filepath.Clean(path) == cfgAbs {
				return curUID + 1000, curGID + 1000, true, nil
			}
			return statFileOwnerFromPath(path)
		},
		func(f *os.File, uid, gid int) error { return syscall.EPERM },
	)

	// --rotate-host-key：返回含明确指引的错误；原配置逐字节不变。
	_, err := Init(InitOptions{ConfigPath: cfgPath, RotateHostKey: true})
	if err == nil {
		t.Fatal("rotate should fail when config ownership cannot be preserved")
	}
	if !strings.Contains(err.Error(), "cannot preserve owner") || !strings.Contains(err.Error(), "rotate-host-key") {
		t.Fatalf("rotate error not clear: %v", err)
	}
	if b, _ := os.ReadFile(cfgPath); !bytes.Equal(b, cfgBefore) {
		t.Fatal("rotate modified config despite ownership failure")
	}

	// --force：证书/私钥路径使用真实逻辑可正常轮换，但配置属主无法保留 → 返回错误且配置不变。
	_, err = Init(InitOptions{ConfigPath: cfgPath, CertFile: certPath, KeyFile: keyPath, StateFile: statePath, Force: true})
	if err == nil {
		t.Fatal("force init should fail when config ownership cannot be preserved")
	}
	if !strings.Contains(err.Error(), "cannot preserve owner") {
		t.Fatalf("force error not clear: %v", err)
	}
	if b, _ := os.ReadFile(cfgPath); !bytes.Equal(b, cfgBefore) {
		t.Fatal("force init modified config despite ownership failure")
	}
	// 错误信息中不得出现建房密钥明文（任何状态都不应输出密钥到错误）。
	if strings.Contains(err.Error(), "glhost_") {
		t.Fatalf("error leaks host key: %v", err)
	}
}
