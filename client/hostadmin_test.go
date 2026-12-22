package client

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRemoveHostServerAndChangeAddress 覆盖 t5 所需的服务器档案管理：
// RemoveHostServer（未被房主网络引用才可删除、清除建房密钥与待确认指纹、HOST_IN_USE/HOST_NOT_FOUND）；
// ChangeHostServerAddress（迁移地址/已固定指纹/备注名/建房密钥，清待确认指纹，HOST_IN_USE/HOST_EXISTS）。
func TestRemoveHostServerAndChangeAddress(t *testing.T) {
	env := newTestServer(t, false, nil)
	env2 := newTestServer(t, false, nil)
	dir := filepath.Join(t.TempDir(), "hostdata")
	m, err := NewManager(fastOptions(dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 参数与不存在错误
	if err := m.RemoveHostServer("bad host:xx"); ErrorCode(err) != ErrCodeInvalidArgument || !IsTerminal(err) {
		t.Fatalf("RemoveHostServer bad address: want INVALID_ARGUMENT, got %v", err)
	}
	if err := m.RemoveHostServer(env.addr); ErrorCode(err) != ErrCodeHostNotFound {
		t.Fatalf("RemoveHostServer unknown: want HOST_NOT_FOUND, got %v", err)
	}
	if _, err := m.ChangeHostServerAddress(env.addr, "relay2.example.com"); ErrorCode(err) != ErrCodeHostNotFound {
		t.Fatalf("ChangeHostServerAddress unknown old: want HOST_NOT_FOUND, got %v", err)
	}

	// 登记 → 探测（待确认）→ 未引用可直接删除：档案、建房密钥、待确认指纹全部清除。
	hi, err := m.AddHostServer(env.addr, env.hostKey)
	if err != nil {
		t.Fatalf("AddHostServer: %v", err)
	}
	if err := m.RenameHostServer(env.addr, "测试备注"); err != nil {
		t.Fatalf("RenameHostServer: %v", err)
	}
	if _, err := m.ProbeHostFingerprint(ctx, env.addr); err != nil {
		t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if _, ok := m.PendingHostFingerprint(env.addr); !ok {
		t.Fatal("pending fingerprint should exist after probe")
	}
	if err := m.RemoveHostServer("  " + env.addr + "  "); err != nil {
		t.Fatalf("RemoveHostServer unreferenced: %v", err)
	}
	if _, ok := m.HostInfo(env.addr); ok {
		t.Fatal("HostInfo still returns removed server")
	}
	if _, ok := m.PendingHostFingerprint(env.addr); ok {
		t.Fatal("pending fingerprint should be cleared by RemoveHostServer")
	}
	m.mu.Lock()
	_, hasKey := m.secrets.HostKeys[env.addr]
	hostCount := len(m.cfg.Hosts)
	m.mu.Unlock()
	if hasKey || hostCount != 0 {
		t.Fatalf("after remove: host key present=%v hosts=%d", hasKey, hostCount)
	}
	// 落盘也已清除：重开管理器看不到该服务器。
	func() {
		m2, err := NewManager(fastOptions(dir))
		if err != nil {
			t.Fatalf("reopen: %v", err)
		}
		defer m2.Close()
		if _, ok := m2.HostInfo(env.addr); ok {
			t.Fatal("removed server still present after reopen")
		}
		if len(m2.HostInfos()) != 0 {
			t.Fatalf("HostInfos after reopen: %+v", m2.HostInfos())
		}
	}()

	// 重新登记（备注名随之重新设置）→ 探测 → 确认 → 建房主网络（引用该服务器）。
	if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatal(err)
	}
	if err := m.RenameHostServer(env.addr, "测试备注"); err != nil {
		t.Fatal(err)
	}
	fp, err := m.ProbeHostFingerprint(ctx, env.addr)
	if err != nil || fp != env.fp {
		t.Fatalf("probe: fp=%s err=%v", fp, err)
	}
	if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
		t.Fatal(err)
	}
	np, err := m.CreateHostNetwork(env.addr, "被引用的网络")
	if err != nil {
		t.Fatal(err)
	}
	nid := np.NetworkID.String()

	// 被 RoleHost 网络引用时：删除与改地址都被拒绝（HOST_IN_USE，中文说明），且不产生副作用。
	err = m.RemoveHostServer(env.addr)
	if ErrorCode(err) != ErrCodeHostInUse || !strings.Contains(err.Error(), "无法删除") || !strings.Contains(err.Error(), "被引用的网络") {
		t.Fatalf("RemoveHostServer while referenced: want HOST_IN_USE with explanation, got %v", err)
	}
	if _, err := m.ChangeHostServerAddress(env.addr, "relay2.example.com"); ErrorCode(err) != ErrCodeHostInUse || !strings.Contains(err.Error(), "无法修改") {
		t.Fatalf("ChangeHostServerAddress while referenced: want HOST_IN_USE with explanation, got %v", err)
	}
	if hi, ok := m.HostInfo(env.addr); !ok || !hi.FingerprintPinned || !hi.HasHostKey {
		t.Fatalf("rejected operations must not change host profile: %+v ok=%v", hi, ok)
	}
	// 被拒绝后原服务器仍可正常连接。
	if err := m.ConnectNetwork(ctx, nid); err != nil {
		t.Fatalf("ConnectNetwork after rejected ops: %v", err)
	}

	// 移除网络（在线房主网络：尽力关闭服务端房间）后，服务器不再被引用。
	if err := m.RemoveNetwork(nid); err != nil {
		t.Fatalf("RemoveNetwork: %v", err)
	}
	if _, ok := m.Status(nid); ok {
		t.Fatal("network still present after RemoveNetwork")
	}

	// 旧地址重新探测得到待确认指纹；改地址后该待确认指纹必须作废（新地址是另一台服务器）。
	if _, err := m.ProbeHostFingerprint(ctx, env.addr); err != nil {
		t.Fatalf("probe before change: %v", err)
	}
	// 目标地址已有房主服务器档案 → HOST_EXISTS。
	if _, err := m.AddHostServer(env2.addr, env2.hostKey); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ChangeHostServerAddress(env.addr, env2.addr); ErrorCode(err) != ErrCodeHostExists {
		t.Fatalf("change to existing host: want HOST_EXISTS, got %v", err)
	}
	// 非法新地址 → INVALID_ARGUMENT。
	if _, err := m.ChangeHostServerAddress(env.addr, "bad host:xx"); ErrorCode(err) != ErrCodeInvalidArgument {
		t.Fatalf("change to invalid address: want INVALID_ARGUMENT, got %v", err)
	}

	// 正常迁移：规范化新地址（省略端口 → 443），迁移已固定指纹/备注名/建房密钥。
	newRaw := "  relay2.example.com  "
	newAddr := "relay2.example.com:443"
	hiNew, err := m.ChangeHostServerAddress(env.addr, newRaw)
	if err != nil {
		t.Fatalf("ChangeHostServerAddress: %v", err)
	}
	if hiNew.ServerAddress != newAddr || !hiNew.FingerprintPinned || hiNew.ServerFingerprint != env.fp.String() || hiNew.ServerName != "测试备注" ||
		!hiNew.HasHostKey || hiNew.HostKeyHint != hi.HostKeyHint || hiNew.HostKeyID != hi.HostKeyID || len(hiNew.NetworkIDs) != 0 || hiNew.Pending {
		t.Fatalf("changed HostInfo mismatch: %+v (old hint=%s id=%s)", hiNew, hi.HostKeyHint, hi.HostKeyID)
	}
	if _, ok := m.HostInfo(env.addr); ok {
		t.Fatal("old address still present after change")
	}
	if _, ok := m.PendingHostFingerprint(env.addr); ok {
		t.Fatal("old pending fingerprint should be cleared after change")
	}
	if _, ok := m.PendingHostFingerprint(newAddr); ok {
		t.Fatal("old pending fingerprint must not migrate to the new address")
	}
	m.mu.Lock()
	movedKey := m.secrets.HostKeys[newAddr]
	_, oldStillThere := m.secrets.HostKeys[env.addr]
	e2Key := m.secrets.HostKeys[env2.addr]
	m.mu.Unlock()
	canonical := env.hostKey // GenerateHostKey 输出即规范形式（glhost_ + 小写 z-base-32）
	if movedKey != canonical || oldStillThere {
		t.Fatalf("host key not moved correctly: moved=%q oldStillThere=%v", movedKey, oldStillThere)
	}
	if e2Key == "" || e2Key == movedKey {
		t.Fatalf("second server host key disturbed: %q", e2Key)
	}

	// 相同（规范化后）地址 → 幂等返回当前 HostInfo。
	hiSame, err := m.ChangeHostServerAddress("relay2.example.com", "relay2.example.com:443")
	if err != nil || hiSame.ServerAddress != newAddr || hiSame.HostKeyHint != hi.HostKeyHint {
		t.Fatalf("same-address change should be idempotent: %+v err=%v", hiSame, err)
	}

	// 迁移结果已落盘：重开管理器后新地址完整（指纹固定/密钥可读），旧地址与旧待确认指纹不存在。
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	m2, err := NewManager(fastOptions(dir))
	if err != nil {
		t.Fatalf("reopen after change: %v", err)
	}
	defer m2.Close()
	hi2, ok := m2.HostInfo(newAddr)
	if !ok || !hi2.FingerprintPinned || hi2.ServerFingerprint != env.fp.String() || !hi2.HasHostKey || hi2.HostKeyHint != hi.HostKeyHint || hi2.HostKeyID != hi.HostKeyID || hi2.ServerName != "测试备注" {
		t.Fatalf("reopened changed HostInfo mismatch: %+v ok=%v", hi2, ok)
	}
	if _, ok := m2.HostInfo(env.addr); ok {
		t.Fatal("old address resurrected after reopen")
	}
	hiE2, ok := m2.HostInfo(env2.addr)
	if !ok || !hiE2.HasHostKey {
		t.Fatalf("second server lost after reopen: %+v ok=%v", hiE2, ok)
	}
	// 新地址尚无待确认指纹：直接用旧指纹确认被拒绝（必须重新 Probe）。
	if err := m2.ConfirmHostFingerprint(newAddr, env.fp); ErrorCode(err) != ErrCodeFingerprintUnavailable {
		t.Fatalf("confirm at new address without probing: want FINGERPRINT_UNAVAILABLE, got %v", err)
	}
	// 重开后解除引用的新地址服务器可被删除。
	if err := m2.RemoveHostServer(newAddr); err != nil {
		t.Fatalf("RemoveHostServer after reopen: %v", err)
	}
	if err := m2.RemoveHostServer(env2.addr); err != nil {
		t.Fatalf("RemoveHostServer second server: %v", err)
	}
	if len(m2.HostInfos()) != 0 {
		t.Fatalf("all servers should be removed: %+v", m2.HostInfos())
	}
}
