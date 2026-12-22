package server

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

func mustMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if isWindows() {
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if st.Mode().Perm() != want {
		t.Fatalf("mode of %s = %o, want %o", path, st.Mode().Perm(), want)
	}
}

func TestStatePersistenceAcrossRestart(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "persist-room")
	s1 := newService(t, "Minecraft TCP", "tcp", 25565, 25565)
	s2 := newService(t, "Minecraft UDP", "udp", 25565, 25565)
	callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: s1})
	callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: s2})

	aliceID := newMemberIdentity(t, "alice", fx.inviteKey)
	ac := env.dial(t)
	aliceData := ac.join(fx.networkID, aliceID)
	fx.host.waitRoomEvent(2 * time.Second)
	env.clock.Advance(2 * time.Second)
	bobID := newMemberIdentity(t, "bob", fx.inviteKey)
	bc := env.dial(t)
	bobData := bc.join(fx.networkID, bobID)
	ac.waitRoomEvent(2 * time.Second)
	fx.host.waitRoomEvent(2 * time.Second)
	env.clock.Advance(2 * time.Second)
	charlieID := newMemberIdentity(t, "charlie", fx.inviteKey)
	cc := env.dial(t)
	charlieData := cc.join(fx.networkID, charlieID)
	ac.waitRoomEvent(2 * time.Second)
	bc.waitRoomEvent(2 * time.Second)
	fx.host.waitRoomEvent(2 * time.Second)
	// 踢出 bob → 写入吊销墓碑。
	kickResp := callOK[protocol.RoomData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: bobData.MemberID})
	ac.waitRoomEvent(2 * time.Second)
	cc.waitRoomEvent(2 * time.Second)
	bc.waitClosed(protocol.ConnErrKicked, 3*time.Second)
	revBefore := kickResp.Room.Revision
	// 记录一份房主快照便于对比。
	snapBefore := callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}).Room

	// 检查 state_file 内容：仅元数据，绝无明文密钥/建房密钥/设备种子；权限 0600。
	rawState, err := os.ReadFile(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	mustMode(t, env.cfg.StateFile, 0o600)
	stateText := string(rawState)
	for name, secret := range map[string]string{
		"host key":        env.hostKey,
		"invite key":      fx.inviteKey.String(),
		"alice seed":      aliceID.seed.String(),
		"bob seed":        bobID.seed.String(),
		"charlie seed":    charlieID.seed.String(),
		"host key prefix": "glhost_",
	} {
		if secret != "" && strings.Contains(stateText, secret) {
			t.Fatalf("state file leaks %s", name)
		}
	}
	var parsed persistedState
	if err := json.Unmarshal(rawState, &parsed); err != nil {
		t.Fatalf("state file is not valid persistedState JSON: %v", err)
	}
	if parsed.Version != stateVersion || len(parsed.Rooms) != 1 {
		t.Fatalf("persisted state header/rooms wrong: version=%d rooms=%d", parsed.Version, len(parsed.Rooms))
	}
	pr := parsed.Rooms[0]
	if pr.Name != "persist-room" || pr.Revision != revBefore || len(pr.Services) != 2 || len(pr.Members) != 2 || len(pr.Revoked) != 1 {
		t.Fatalf("persisted room wrong: %+v", pr)
	}
	if !pr.Invite.Configured || pr.Invite.ExpiresAt != fx.expiresAt || pr.Invite.KeyHash != fx.inviteKey.Hash() {
		t.Fatalf("persisted invite wrong: %+v", pr.Invite)
	}
	if pr.Revoked[0].MemberID != bobData.MemberID || pr.Revoked[0].DevicePublicKey != bobID.pub {
		t.Fatalf("persisted tombstone wrong: %+v", pr.Revoked[0])
	}
	// 明文邀请密钥不应出现；持久化结构不应包含敏感字段名。
	for _, forbidden := range []string{`"invite_key"`, `"device_seed"`, `"host_key"`, `"signature"`} {
		if strings.Contains(stateText, forbidden) {
			t.Fatalf("state file contains forbidden field %s", forbidden)
		}
	}

	// ---- 第一次重启 ----
	env2 := env.restart(t)
	h2 := env2.dial(t)
	sh := h2.hello()
	loginAfterHello(t, h2, env2, sh.Nonce)
	st := openRoom(t, h2, fx.networkID, "")
	if !st.HostOnline || st.Name != "persist-room" || st.Revision != revBefore+1 {
		t.Fatalf("after restart ROOM_OPEN snapshot wrong: %+v", st)
	}
	if len(st.Services) != 2 || st.Services[0] != s1 && st.Services[0] != s2 || len(st.Members) != 2 {
		t.Fatalf("after restart services/members wrong: %+v", st)
	}
	for _, m := range st.Members {
		if m.Online {
			t.Fatalf("all members must be offline after restart: %+v", st.Members)
		}
	}
	if st.CreatedAt != snapBefore.CreatedAt || st.Invite == nil || !st.Invite.Configured || st.Invite.ExpiresAt != fx.expiresAt || st.Invite.UpdatedAt != snapBefore.Invite.UpdatedAt {
		t.Fatalf("after restart metadata wrong: %+v invite=%+v", st, st.Invite)
	}

	// Alice 凭设备私钥恢复成功（不依赖邀请码），revision 继续递增并广播。
	env2.clock.Advance(1 * time.Second)
	a2 := env2.dial(t)
	aResume := a2.resume(fx.networkID, aliceData.MemberID, aliceID.seed)
	if aResume.Room.Revision != st.Revision+1 || aResume.Room.Invite != nil || len(aResume.Room.Members) != 2 {
		t.Fatalf("alice resume after restart wrong: rev=%d", aResume.Room.Revision)
	}
	if ev := h2.waitRoomEvent(2 * time.Second); ev.Revision != aResume.Room.Revision || !memberOnline(ev.Members, aliceData.MemberID) {
		t.Fatalf("host event after alice resume wrong: %+v", ev)
	}
	// Charlie 恢复成功。
	c2 := env2.dial(t)
	cResume := c2.resume(fx.networkID, charlieData.MemberID, charlieID.seed)
	if cResume.Room.Revision != aResume.Room.Revision+1 {
		t.Fatalf("charlie resume revision wrong: %d", cResume.Room.Revision)
	}
	h2.waitRoomEvent(2 * time.Second)
	a2.waitRoomEvent(2 * time.Second)

	// Bob（被踢设备）重启后仍被拒绝：MEMBER_RESUME → DEVICE_REVOKED。
	br := env2.dial(t)
	shb := br.hello()
	callErr(t, br, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
		NetworkID: fx.networkID, MemberID: bobData.MemberID,
		Signature: protocol.SignMemberResume(bobID.seed.PrivateKey(), shb.Nonce, fx.networkID, bobData.MemberID),
	}, protocol.CodeDeviceRevoked)
	br.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 用旧邀请码重新 JOIN 同样被拒绝（设备公钥在墓碑中）。
	bj := env2.dial(t)
	bj.hello()
	callErr(t, bj, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: bobID.pub, DeviceName: "bob"}, protocol.CodeDeviceRevoked)
	bj.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 房主更换邀请码（新哈希）→ 清空墓碑并立即持久化。
	newKey, _ := protocol.NewInviteKey()
	rot := callOK[protocol.RoomData](t, h2, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: newKey.Hash(), ExpiresAt: env2.clock.Now().Unix() + 7200})
	a2.waitRoomEvent(2 * time.Second)
	c2.waitRoomEvent(2 * time.Second)
	_ = rot

	// ---- 第二次重启 ----
	env3 := env2.restart(t)
	h3 := env3.dial(t)
	sh3 := h3.hello()
	loginAfterHello(t, h3, env3, sh3.Nonce)
	st3 := openRoom(t, h3, fx.networkID, "")
	if st3.Invite == nil || !st3.Invite.Configured || st3.Invite.ExpiresAt != env2.clock.Now().Unix()+7200 || len(st3.Members) != 2 {
		t.Fatalf("after second restart room wrong: %+v invite=%+v", st3, st3.Invite)
	}
	if st3.Revision <= rot.Room.Revision {
		t.Fatalf("revision did not continue increasing across restarts: %d vs %d", st3.Revision, rot.Room.Revision)
	}
	// 墓碑已清空：Bob 凭新邀请码重新加入成功（新 member_id）。
	b3 := env3.dial(t)
	b3.hello()
	bobAgain := callOK[protocol.MemberAuthData](t, b3, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: newKey, DevicePublicKey: bobID.pub, DeviceName: "bob-again"})
	if bobAgain.MemberID == bobData.MemberID || bobAgain.MemberID.IsZero() {
		t.Fatalf("bob rejoin after invite rotation wrong: %+v", bobAgain.MemberID)
	}
	// 旧邀请码已失效（对新加入）。
	oldKeyJoin := env3.dial(t)
	oldKeyJoin.hello()
	callErr(t, oldKeyJoin, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: aliceID.pub, DeviceName: "alice-old"}, protocol.CodeInviteInvalid)
	oldKeyJoin.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}

func memberOnline(members []protocol.Member, id protocol.MemberID) bool {
	for _, m := range members {
		if m.MemberID == id {
			return m.Online
		}
	}
	return false
}

func TestMemoryModeRestartLosesState(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) { cfg.StateFile = "" })
	fx := setupRoom(t, env, "memory-room")
	aliceID := newMemberIdentity(t, "alice", fx.inviteKey)
	ac := env.dial(t)
	ad := ac.join(fx.networkID, aliceID)
	fx.host.waitRoomEvent(2 * time.Second)
	// 纯内存模式不写任何状态文件。
	if env.cfg.StateFile != "" {
		t.Fatalf("test setup: state file should be empty")
	}

	env2 := env.restart(t)
	h2 := env2.dial(t)
	sh := h2.hello()
	loginAfterHello(t, h2, env2, sh.Nonce)
	// ROOM_OPEN 创建全新房间（revision=1，旧服务/成员/邀请码全部丢失）。
	st := openRoom(t, h2, fx.networkID, "fresh-name")
	if st.Revision != 1 || len(st.Members) != 0 || len(st.Services) != 0 || st.Invite == nil || st.Invite.Configured {
		t.Fatalf("memory-mode restart should start fresh: %+v", st)
	}
	// 旧成员恢复 → MEMBER_NOT_FOUND；旧邀请码加入 → INVITE_INVALID。
	c := env2.dial(t)
	shc := c.hello()
	callErr(t, c, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
		NetworkID: fx.networkID, MemberID: ad.MemberID,
		Signature: protocol.SignMemberResume(aliceID.seed.PrivateKey(), shc.Nonce, fx.networkID, ad.MemberID),
	}, protocol.CodeMemberNotFound)
	c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	c2 := env2.dial(t)
	c2.hello()
	callErr(t, c2, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: aliceID.pub, DeviceName: "alice"}, protocol.CodeInviteInvalid)
	c2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}

func TestCorruptOrInvalidStateFileFailsStartup(t *testing.T) {
	env := newTestEnv(t, nil)
	valid := config.ServerConfig(*env.cfg)
	cases := map[string]string{
		"not_json":           "{broken",
		"wrong_version":      `{"version":99,"rooms":[]}`,
		"zero_network":       `{"version":1,"rooms":[{"network_id":"00000000000000000000000000000000","name":"x","revision":1,"created_at":1,"updated_at":1,"services":[],"members":[],"revoked":[],"invite":{"configured":false,"expires_at":0}}]}`,
		"invalid_name":       `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":" bad","revision":1,"created_at":1,"updated_at":1,"services":[],"members":[],"revoked":[],"invite":{"configured":false,"expires_at":0}}]}`,
		"revision_zero":      `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":"ok","revision":0,"created_at":1,"updated_at":1,"services":[],"members":[],"revoked":[],"invite":{"configured":false,"expires_at":0}}]}`,
		"invite_zero_hash":   `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":"ok","revision":1,"created_at":1,"updated_at":1,"services":[],"members":[],"revoked":[],"invite":{"configured":true,"expires_at":0}}]}`,
		"unconfigured_hash":  `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":"ok","revision":1,"created_at":1,"updated_at":1,"services":[],"members":[],"revoked":[],"invite":{"configured":false,"key_hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","expires_at":0}}]}`,
		"duplicate_room":     `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":"a","revision":1,"created_at":1,"updated_at":1,"services":[],"members":[],"revoked":[],"invite":{"configured":false,"expires_at":0}},{"network_id":"00112233445566778899aabbccddeeff","name":"b","revision":1,"created_at":1,"updated_at":1,"services":[],"members":[],"revoked":[],"invite":{"configured":false,"expires_at":0}}]}`,
		"bad_service":        `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":"ok","revision":1,"created_at":1,"updated_at":1,"services":[{"service_id":"0102030405060708","name":"s","protocol":"sctp","local_port":1,"external_port":1}],"members":[],"revoked":[],"invite":{"configured":false,"expires_at":0}}]}`,
		"member_and_revoked": `{"version":1,"rooms":[{"network_id":"00112233445566778899aabbccddeeff","name":"ok","revision":1,"created_at":1,"updated_at":1,"services":[],"members":[{"member_id":"11111111111111111111111111111111","device_public_key":"2222222222222222222222222222222222222222222222222222222222222222","device_name":"m","joined_at":1,"last_seen_at":1}],"revoked":[{"member_id":"11111111111111111111111111111111","device_public_key":"2222222222222222222222222222222222222222222222222222222222222222"}],"invite":{"configured":false,"expires_at":0}}]}`,
	}
	for i, tc := range cases {
		name := i
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			statePath := filepath.Join(dir, "state.json")
			if err := os.WriteFile(statePath, []byte(tc), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg := valid
			cfg.StateFile = statePath
			if srv, err := New(&cfg, Options{Logger: testLogger()}); err == nil {
				_ = srv
				t.Fatalf("New accepted invalid state file: %s", tc)
			}
		})
	}
	// 不存在的 state_file 视为空状态，正常启动。
	cfg := valid
	cfg.StateFile = filepath.Join(t.TempDir(), "missing", "state.json")
	srv, err := New(&cfg, Options{Logger: testLogger()})
	if err != nil {
		t.Fatalf("New with missing state file should succeed: %v", err)
	}
	_ = srv
}

func TestNewConfigAndCertErrors(t *testing.T) {
	env := newTestEnv(t, nil)
	base := config.ServerConfig(*env.cfg)

	// 零房主公钥。
	cfg := base
	cfg.HostPublicKey = protocol.PublicKey{}
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("zero host_public_key accepted")
	}
	// 证书文件不存在。
	cfg = base
	cfg.CertFile = filepath.Join(env.dir, "nope.pem")
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("missing cert file accepted")
	}
	// 证书与私钥不匹配。
	dir := t.TempDir()
	cert2, gerr := generateOtherCert(dir)
	if gerr != nil {
		t.Fatal(gerr)
	}
	cfg = base
	cfg.CertFile = cert2
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("mismatched cert/key accepted")
	}
	// 非法 limits（负值）。
	cfg = base
	cfg.Limits.MaxRooms = -1
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("negative limits accepted")
	}
	// 非法 listen。
	cfg = base
	cfg.Listen = "not-an-address"
	if _, err := New(&cfg, Options{}); err == nil {
		t.Fatal("invalid listen accepted")
	}
	// 端口 0 被允许（临时端口，Start 返回真实地址）。
	cfg = base
	cfg.Listen = "127.0.0.1:0"
	srv, err := New(&cfg, Options{Logger: testLogger(), Now: env.clock.Now})
	if err != nil {
		t.Fatalf("ephemeral listen rejected: %v", err)
	}
	addr, err := srv.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if addr == nil || strings.HasSuffix(addr.String(), ":0") {
		t.Fatalf("Start did not report real port: %v", addr)
	}
	if _, err := srv.Start(); err == nil {
		t.Fatal("second Start should fail")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("second Shutdown should be idempotent: %v", err)
	}
}

// generateOtherCert 在 dir 写出另一张自签证书（及不匹配的私钥组合）用于错误路径测试。
func generateOtherCert(dir string) (string, error) {
	// 复用 init 逻辑生成独立的一套证书；返回证书路径（与 env 的私钥不匹配）。
	_, err := Init(InitOptions{ConfigPath: filepath.Join(dir, "c.json"), CertFile: filepath.Join(dir, "other.crt.pem"), KeyFile: filepath.Join(dir, "other.key.pem"), NoState: true})
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "other.crt.pem"), nil
}

func TestShutdownGracefulGoingAway(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "shutdown-room")
	aliceID := newMemberIdentity(t, "alice", fx.inviteKey)
	ac := env.dial(t)
	ac.join(fx.networkID, aliceID)
	fx.host.waitRoomEvent(2 * time.Second)
	// 一个未认证连接（仅 HELLO）。
	unauth := env.dial(t)
	unauth.hello()

	// 先落盘一次基线；Shutdown 会把状态再次写入。
	stateBefore, err := os.ReadFile(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("read state before shutdown: %v", err)
	}
	if !bytes.Contains(stateBefore, []byte("shutdown-room")) {
		t.Fatalf("state file missing room before shutdown: %s", stateBefore)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := env.srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// 已认证会话：EVENT_GOING_AWAY{reason:"server shutdown", reconnect_after_ms:1500}，随后 ConnErrGoingAway。
	for name, c := range map[string]*testClient{"host": fx.host, "member": ac} {
		f := c.waitEvent(protocol.TypeEventGoingAway, 2*time.Second)
		var ev protocol.GoingAwayEvent
		if err := protocol.DecodePayload(f, &ev); err != nil {
			t.Fatalf("%s decode GOING_AWAY: %v", name, err)
		}
		if ev.Reason != "server shutdown" || ev.ReconnectAfterMS != goingAwayReconnectAfterMS {
			t.Fatalf("%s GOING_AWAY = %+v", name, ev)
		}
		c.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
	}
	// 未认证连接直接以 ConnErrGoingAway 关闭，不发送事件。
	unauth.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
	unauth.expectNoEvent(protocol.TypeEventGoingAway, 80*time.Millisecond)

	// 停机后状态文件仍包含完整房间元数据（供重启恢复）。
	rawState, err := os.ReadFile(env.cfg.StateFile)
	if err != nil {
		t.Fatalf("read state after shutdown: %v", err)
	}
	var parsed persistedState
	if err := json.Unmarshal(rawState, &parsed); err != nil || len(parsed.Rooms) != 1 || parsed.Rooms[0].Name != "shutdown-room" {
		t.Fatalf("state after shutdown wrong: err=%v %s", err, rawState)
	}
	if len(parsed.Rooms[0].Members) != 1 || parsed.Rooms[0].Members[0].DeviceName != "alice" {
		t.Fatalf("members not persisted at shutdown: %+v", parsed.Rooms[0].Members)
	}

	// 停机后服务端不再监听：新拨号失败。
	tlsConf, terr := transport.ClientTLSConfig(env.fp)
	if terr != nil {
		t.Fatalf("ClientTLSConfig: %v", terr)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel2()
	if conn, err := quic.DialAddr(ctx2, env.addr, tlsConf, transport.ClientQUICConfig()); err == nil {
		_ = conn.CloseWithError(0, "unexpected")
		t.Fatal("dial succeeded after shutdown")
	}
}
