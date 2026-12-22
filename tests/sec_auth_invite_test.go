package tests

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/server"
)

// TestQA01_HostAuthRejectsUnauthorizedAndWeakKeys 对应验收项 (1)：
// 未授权/弱建房密钥、伪造/重放签名、成员设备密钥冒充房主均不能建房。
func TestQA01_HostAuthRejectsUnauthorizedAndWeakKeys(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})

	t.Run("zero_signature", func(t *testing.T) {
		c := env.dialRaw(t)
		c.hello()
		e := callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{}, protocol.CodeUnauthorized)
		if strings.Contains(strings.ToLower(e.Message), "glhost_") {
			t.Fatalf("error message leaks key material: %q", e.Message)
		}
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	})

	t.Run("wrong_random_host_key", func(t *testing.T) {
		otherKey, err := protocol.GenerateHostKey()
		if err != nil {
			t.Fatal(err)
		}
		if otherKey == env.hostKey {
			t.Fatal("two generated host keys are identical")
		}
		raw, err := protocol.ParseHostKey(otherKey)
		if err != nil {
			t.Fatal(err)
		}
		otherPriv, otherPub := protocol.DeriveHostKeyPair(raw)
		if protocol.PublicKeyFromEd25519(otherPub) == env.hostPub {
			t.Fatal("distinct host keys derived the same public key")
		}
		c := env.dialRaw(t)
		sh := c.hello()
		callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(otherPriv, sh.Nonce)}, protocol.CodeUnauthorized)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	})

	t.Run("weak_low_entropy_key_rejected", func(t *testing.T) {
		// 原始材料仅 1 bit 置位（几乎全零）的“弱密钥”：格式合法但公钥与服务端不匹配。
		var weakRaw [32]byte
		weakRaw[31] = 1
		weakPriv, weakPub := protocol.DeriveHostKeyPair(weakRaw)
		if protocol.PublicKeyFromEd25519(weakPub) == env.hostPub {
			t.Fatal("test setup error: weak key equals host key")
		}
		c := env.dialRaw(t)
		sh := c.hello()
		callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(weakPriv, sh.Nonce)}, protocol.CodeUnauthorized)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)

		// 全零原始材料：ParseHostKey 必须直接拒绝，不能接受为“密钥”。
		zero := protocol.FormatHostKey([32]byte{})
		if _, err := protocol.ParseHostKey(zero); !errors.Is(err, protocol.ErrInvalidHostKey) {
			t.Fatalf("ParseHostKey(zero raw) err = %v, want ErrInvalidHostKey", err)
		}
	})

	t.Run("non_replayable_signature_across_connections", func(t *testing.T) {
		c1 := env.dialRaw(t)
		sh1 := c1.hello()
		sig1 := protocol.SignHostAuth(env.hostPriv, sh1.Nonce)

		c2 := env.dialRaw(t)
		sh2 := c2.hello()
		if sh1.Nonce == sh2.Nonce {
			t.Fatal("server reused nonce across connections")
		}
		// 在连接 2 上重放连接 1 的合法签名：nonce 不同必须拒绝。
		callErrAPI(t, c2, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: sig1}, protocol.CodeUnauthorized)
		c2.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)

		// 同一签名在它原本绑定的连接 c1 上仍然有效（证明拒绝 c2 是因为 nonce 绑定，而不是签名损坏）。
		callOK[protocol.HostAuthData](t, c1, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: sig1})
	})

	t.Run("device_key_cannot_impersonate_host", func(t *testing.T) {
		seed := newDeviceSeed(t)
		c := env.dialRaw(t)
		sh := c.hello()
		callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(seed.PrivateKey(), sh.Nonce)}, protocol.CodeUnauthorized)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	})

	t.Run("host_auth_before_hello_is_protocol_error", func(t *testing.T) {
		c := env.dialRaw(t)
		frame, ferr := protocol.RequestFrame(protocol.TypeHostAuth, &protocol.HostAuthRequest{RequestHeader: protocol.RequestHeader{ID: 1}, Signature: protocol.Signature{1}})
		if ferr != nil {
			t.Fatal(ferr)
		}
		if err := c.sendFrame(frame); err != nil {
			t.Fatalf("send HOST_AUTH before HELLO: %v", err)
		}
		c.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
	})

	t.Run("duplicate_hello_closes_connection", func(t *testing.T) {
		c := env.dialRaw(t)
		c.hello()
		if resp, err := c.call(protocol.TypeHello, &protocol.HelloRequest{}); err == nil {
			t.Fatalf("duplicate HELLO unexpectedly answered: %+v", resp)
		}
		c.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
	})

	t.Run("unauthenticated_host_cannot_create_room", func(t *testing.T) {
		c := env.dialRaw(t)
		c.hello()
		nid := newNetworkID(t)
		callErrAPI(t, c, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid, Name: "forged-room"}, protocol.CodeNotAuthenticated)
		// 该连接随后用真实密钥认证成功（未因一次 NOT_AUTHENTICATED 被关闭），
		// 再建房时必须是全新房间（revision=1），说明未认证请求没有产生任何房间状态。
		callOK[protocol.HostAuthData](t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, c.helloNonceForTest(t))})
		rd := callOK[protocol.RoomData](t, c, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid, Name: "legit-room"})
		if rd.Room.Revision != 1 || rd.Room.Name != "legit-room" || len(rd.Room.Services) != 0 {
			t.Fatalf("room state polluted by unauthenticated request: %+v", rd.Room)
		}
	})

	t.Run("server_still_accepts_real_host_after_attacks", func(t *testing.T) {
		host := env.dialRaw(t)
		host.hostLogin(env)
		nid := newNetworkID(t)
		rd := callOK[protocol.RoomData](t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nid, Name: "healthy-room"})
		if rd.Room.Revision != 1 || !rd.Room.HostOnline {
			t.Fatalf("unexpected room snapshot: %+v", rd.Room)
		}
	})
}

// helloNonceForTest 重新发送 HELLO 并取 nonce 会违反“仅一次 HELLO”，所以这里直接从
// 认证书签名路径取 nonce：测试只需一个 fresh 连接上的 nonce。
// 该辅助在 c.hello() 已完成后不可用；仅供未认证→认证流程在 HELLO 之后单独签名使用。
func (c *rawClient) helloNonceForTest(t *testing.T) protocol.Nonce {
	t.Helper()
	// 控制流上的 nonce 不会回显；测试在 hello() 时已收到 SERVER_HELLO，但 rawClient.hello()
	// 只返回数据。这里通过重新实现一次 HELLO 读取来保留 nonce 不可行，故为测试保留的
	// nonce 缓存字段由 hello() 填充（见 harness 中的 lastNonce）。
	if c.lastNonce.IsZero() {
		t.Fatal("hello nonce was not captured")
	}
	return c.lastNonce
}

// TestQA01_InitAndServerConfigDoNotStoreOrAcceptWeakHostKeys 对应验收项 (1)：
// init 生成的建房密钥为 256 位随机材料且不落盘；服务端配置缺少/使用零公钥时拒绝启动。
func TestQA01_InitAndServerConfigDoNotStoreOrAcceptWeakHostKeys(t *testing.T) {
	dir := t.TempDir()
	res, err := server.Init(server.InitOptions{
		ConfigPath: filepath.Join(dir, "server.json"),
		CertFile:   filepath.Join(dir, "certs", "server.crt.pem"),
		KeyFile:    filepath.Join(dir, "certs", "server.key.pem"),
		StateFile:  filepath.Join(dir, "data", "state.json"),
		Listen:     "127.0.0.1:443",
		ServerName: "qa-init",
	})
	if err != nil {
		t.Fatalf("server.Init: %v", err)
	}
	if !strings.HasPrefix(res.HostKey, protocol.HostKeyPrefix) {
		t.Fatalf("init host key missing prefix: %q", res.HostKey)
	}
	raw, err := protocol.ParseHostKey(res.HostKey)
	if err != nil {
		t.Fatalf("init produced unparsable host key: %v", err)
	}
	_, pub := protocol.DeriveHostKeyPair(raw)
	if protocol.PublicKeyFromEd25519(pub) != res.HostPublicKey {
		t.Fatal("init result host public key does not match derived key")
	}
	cfgBytes, err := os.ReadFile(res.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	cfgText := string(cfgBytes)
	if strings.Contains(cfgText, res.HostKey) || strings.Contains(cfgText, protocol.HostKeyPrefix) {
		t.Fatal("server config persists the plaintext host key")
	}
	var cfgOnDisk map[string]any
	if err := json.Unmarshal(cfgBytes, &cfgOnDisk); err != nil {
		t.Fatalf("server config is not valid JSON: %v", err)
	}
	hpk, _ := cfgOnDisk["host_public_key"].(string)
	if len(hpk) == 0 {
		t.Fatal("server config has no host_public_key")
	}
	if strings.Contains(strings.ToLower(hpk), strings.ToLower(protocol.HostKeyPrefix)) {
		t.Fatal("host_public_key contains host key prefix")
	}
	if want := hex.EncodeToString(res.HostPublicKey[:]); hpk != want {
		t.Fatalf("host_public_key = %q, want derived public key hex", hpk)
	}
	if _, err := os.Stat(res.CertFile); err != nil {
		t.Fatalf("cert not written: %v", err)
	}
	keyInfo, err := os.Stat(res.KeyFile)
	if err != nil {
		t.Fatalf("key not written: %v", err)
	}
	if keyInfo.Size() == 0 {
		t.Fatal("server TLS key file is empty")
	}

	// 再次 init 到另一个目录：建房密钥必须不同（256 位随机材料）。
	dir2 := t.TempDir()
	res2, err := server.Init(server.InitOptions{
		ConfigPath: filepath.Join(dir2, "server.json"),
		CertFile:   filepath.Join(dir2, "certs", "server.crt.pem"),
		KeyFile:    filepath.Join(dir2, "certs", "server.key.pem"),
		NoState:    true,
		Listen:     "127.0.0.1:443",
	})
	if err != nil {
		t.Fatalf("second server.Init: %v", err)
	}
	if res2.HostKey == res.HostKey {
		t.Fatal("two init runs produced the same host key")
	}

	// 服务端配置：房主公钥为零 → 拒绝启动。
	loaded, err := config.LoadServer(res.ConfigPath)
	if err != nil {
		t.Fatalf("load generated config: %v", err)
	}
	loaded.HostPublicKey = protocol.PublicKey{}
	if _, err := server.New(loaded, server.Options{}); err == nil {
		t.Fatal("server.New accepted a config with zero host_public_key")
	}
}

// TestQA02_WrongExpiredRotatedInvitesRejected 对应验收项 (2) 的服务端部分：
// 错误/已更换/过期邀请码被拒绝；成员快照不泄露邀请信息；已加入成员不因邀请码过期而失效。
func TestQA02_WrongExpiredRotatedInvitesRejected(t *testing.T) {
	clock := newFakeClock(time.Unix(1800000000, 0))
	env := newRelayEnv(t, relayOptions{clock: clock, noState: true})
	fx := setupRawRoom(t, env, "qa-invite-room")
	wrongKey := newInviteKey(t)

	t.Run("wrong_invite_key_rejected", func(t *testing.T) {
		c := env.dialRaw(t)
		sh := c.hello()
		_ = sh
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: wrongKey, DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "intruder",
		}, protocol.CodeInviteInvalid)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	})

	t.Run("wrong_network_with_valid_key_rejected", func(t *testing.T) {
		c := env.dialRaw(t)
		c.hello()
		other := newNetworkID(t)
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: other, InviteKey: fx.inviteKey, DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "lost",
		}, protocol.CodeRoomNotFound)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	})

	// 合法成员加入。
	seedA := newDeviceSeed(t)
	memberA := env.dialRaw(t)
	shA := memberA.hello()
	joinResp, err := memberA.call(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: seedA.PublicKey(), DeviceName: "member-A",
	})
	_ = shA
	if err != nil {
		t.Fatalf("valid MEMBER_JOIN failed: %v", err)
	}
	authA, derr := protocol.DataAs[protocol.MemberAuthData](joinResp)
	if derr != nil {
		t.Fatalf("decode member auth: %v", joinResp.Error)
	}
	if authA.MemberID.IsZero() || authA.Room.NetworkID != fx.networkID || !authA.Room.HostOnline {
		t.Fatalf("unexpected member auth: %+v", authA)
	}
	if authA.Room.Invite != nil {
		t.Fatalf("member room snapshot must not contain invite info: %+v", authA.Room.Invite)
	}
	if strings.Contains(string(joinResp.Data), `"invite"`) || strings.Contains(string(joinResp.Data), `"key_hash"`) {
		t.Fatalf("member auth response leaks invite fields: %s", joinResp.Data)
	}
	// 成员 ROOM_GET 只返回本房间、不含 invite。
	getResp, err := memberA.call(protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID})
	if err != nil || !getResp.OK {
		t.Fatalf("member ROOM_GET failed: %v %+v", err, getResp)
	}
	if strings.Contains(string(getResp.Data), `"invite"`) || strings.Contains(string(getResp.Data), `"key_hash"`) {
		t.Fatalf("member ROOM_GET leaks invite fields: %s", getResp.Data)
	}

	// 房主更换邀请码：旧码对新加入立即失效，新码可用，已加入成员会话不受影响。
	key2 := newInviteKey(t)
	exp2 := clock.Now().Unix() + 600
	snap := fx.setInvite(t, key2, exp2)
	if snap.Invite == nil || snap.Invite.ExpiresAt != exp2 {
		t.Fatalf("host invite summary not updated: %+v", snap.Invite)
	}
	{
		c := env.dialRaw(t)
		c.hello()
		e := callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: newInviteKey(t), DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "stale-1",
		}, protocol.CodeInviteInvalid)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
		_ = e
	}
	seedB := newDeviceSeed(t)
	memberB := env.dialRaw(t)
	memberB.hello()
	callOK[protocol.MemberAuthData](t, memberB, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: fx.networkID, InviteKey: key2, DevicePublicKey: seedB.PublicKey(), DeviceName: "member-B",
	})
	// 成员 A 收到由 B 加入触发的房间快照事件；成员视角事件载荷同样不得包含 invite 字段。
	evFrame := memberA.waitEvent(protocol.TypeEventRoomState, 3*time.Second)
	if strings.Contains(string(evFrame.Payload), `"invite"`) || strings.Contains(string(evFrame.Payload), `"key_hash"`) {
		t.Fatalf("member room-state event leaks invite fields: %s", evFrame.Payload)
	}

	// 旧邀请码（key1）在更换后对新加入必须被拒绝，而不仅仅是“不匹配”。
	{
		c := env.dialRaw(t)
		c.hello()
		// 注意：此时 fx.inviteKey 已是 key2；使用显式保存的旧密钥场景在客户端层测试覆盖，
		// 这里重复验证一个不同的随机密钥同样被拒绝。
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: newInviteKey(t), DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "stale-2",
		}, protocol.CodeInviteInvalid)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	}

	// 已加入成员 A 在邀请码更换后仍然在线且可继续读取房间。
	if resp, err := memberA.call(protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}); err != nil || !resp.OK {
		t.Fatalf("member A lost access after invite rotation: %v %+v", err, resp)
	}

	// 邀请码过期：新加入被拒绝（INVITE_EXPIRED）；已加入成员仍可恢复会话与读取房间。
	clock.Advance(601 * time.Second)
	{
		c := env.dialRaw(t)
		c.hello()
		e := callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: key2, DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "late-joiner",
		}, protocol.CodeInviteExpired)
		if !strings.Contains(strings.ToLower(e.Code), "invite_expired") {
			t.Fatalf("unexpected expired error: %+v", e)
		}
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	}
	resumeClient := env.dialRaw(t)
	resp, err := resumeClient.resume(fx.networkID, authA.MemberID, seedA)
	if err != nil || !resp.OK {
		t.Fatalf("existing member resume after invite expiry failed: %v %+v", err, resp)
	}
	if r, err := memberB.call(protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}); err != nil || !r.OK {
		t.Fatalf("member B lost access after invite expiry: %v %+v", err, r)
	}

	// 房主不能登记已过期/负数的有效期。
	callErrAPI(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: newInviteKey(t).Hash(), ExpiresAt: clock.Now().Unix()}, protocol.CodeInviteExpiryInvalid)
	callErrAPI(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: newInviteKey(t).Hash(), ExpiresAt: clock.Now().Unix() - 10}, protocol.CodeInviteExpiryInvalid)
	callErrAPI(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: newInviteKey(t).Hash(), ExpiresAt: -1}, protocol.CodeBadRequest)
}

// TestQA02_KickTombstoneAndInviteRotation 对应验收项 (2) 的吊销部分：
// 被踢成员立即断开（EVENT_KICKED + 0x1004）；旧成员身份/设备无法恢复或凭当前邀请码重新加入；
// 换码清墓碑后同一设备才能用新码重新加入，旧码同时作废。
func TestQA02_KickTombstoneAndInviteRotation(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	fx := setupRawRoom(t, env, "qa-kick-room")
	key1 := fx.inviteKey

	seedA, seedB := newDeviceSeed(t), newDeviceSeed(t)
	memberA := env.dialRaw(t)
	authA := memberA.join(fx.networkID, key1, seedA, "member-A")
	memberB := env.dialRaw(t)
	authB := memberB.join(fx.networkID, key1, seedB, "member-B")
	if authA.MemberID == authB.MemberID {
		t.Fatal("two members received the same member_id")
	}
	memberA.expectNoEvent(protocol.TypeEventKicked, 200*time.Millisecond)
	memberB.expectNoEvent(protocol.TypeEventKicked, 100*time.Millisecond)

	// 房主踢出成员 A。
	kick := callOK[protocol.RoomData](t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: authA.MemberID})
	if len(kick.Room.Members) != 1 || kick.Room.Members[0].MemberID != authB.MemberID || kick.Room.Members[0].Online != true {
		t.Fatalf("room members after kick = %+v", kick.Room.Members)
	}

	// 被踢连接必须收到 EVENT_KICKED 并被以 0x1004 关闭。
	ev := memberA.waitEvent(protocol.TypeEventKicked, 3*time.Second)
	var ked protocol.KickedEvent
	if err := protocol.DecodePayload(ev, &ked); err != nil {
		t.Fatalf("decode KICKED event: %v", err)
	}
	if ked.NetworkID != fx.networkID {
		t.Fatalf("KICKED event network = %s, want %s", ked.NetworkID, fx.networkID)
	}
	memberA.expectClosed(protocol.ConnErrKicked, 4*time.Second)

	// 旧成员 1) 不能 RESUME；2) 不能凭当前有效邀请码用同一设备公钥重新 JOIN。
	c1 := env.dialRaw(t)
	resp, err := c1.resume(fx.networkID, authA.MemberID, seedA)
	if err == nil && resp.OK {
		t.Fatal("kicked member resumed successfully")
	}
	if err == nil && (resp.Error == nil || resp.Error.Code != protocol.CodeDeviceRevoked) {
		t.Fatalf("kicked member RESUME error = %+v, want DEVICE_REVOKED", resp.Error)
	}
	c1.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)

	c2 := env.dialRaw(t)
	c2.hello()
	callErrAPI(t, c2, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: fx.networkID, InviteKey: key1, DevicePublicKey: seedA.PublicKey(), DeviceName: "member-A-again",
	}, protocol.CodeDeviceRevoked)
	c2.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)

	// 踢人不会使邀请码失效：全新设备仍可用当前邀请码加入（协议设计，界面需提示更换邀请码）。
	seedC := newDeviceSeed(t)
	memberC := env.dialRaw(t)
	memberC.join(fx.networkID, key1, seedC, "member-C")
	if authB.Room.Invite != nil {
		t.Fatal("member snapshot unexpectedly includes invite")
	}

	// 房主更换邀请码（key2）：清空墓碑，旧码作废。
	key2 := newInviteKey(t)
	exp2 := time.Now().Unix() + 3600
	fx.setInvite(t, key2, exp2)
	{
		c := env.dialRaw(t)
		c.hello()
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: fx.networkID, InviteKey: key1, DevicePublicKey: newDeviceSeed(t).PublicKey(), DeviceName: "stale-code",
		}, protocol.CodeInviteInvalid)
		c.expectClosed(protocol.ConnErrAuthFailed, 4*time.Second)
	}

	// 被踢设备用新邀请码重新加入成功（新成员身份）。
	seedA2 := seedA
	memberA2 := env.dialRaw(t)
	authA2 := memberA2.join(fx.networkID, key2, seedA2, "member-A-rejoined")
	if authA2.MemberID.IsZero() || authA2.MemberID == authA.MemberID {
		t.Fatalf("rejoined member id = %s, old = %s", authA2.MemberID, authA.MemberID)
	}
	if authA2.Room.Invite != nil {
		t.Fatal("rejoined member snapshot includes invite")
	}

	// 既有成员 B（用旧码加入，仍在连接上）不受换码影响。
	if r, err := memberB.call(protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}); err != nil || !r.OK {
		t.Fatalf("existing member B lost access after invite rotation: %v %+v", err, r)
	}

	// 房主快照：B、C、A2 三名成员在线。
	final := callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID})
	if len(final.Room.Members) != 3 {
		t.Fatalf("final member count = %d, want 3: %+v", len(final.Room.Members), final.Room.Members)
	}
	for _, m := range final.Room.Members {
		if !m.Online {
			t.Fatalf("member %s not online: %+v", m.DeviceName, m)
		}
	}
}

// TestQA01_ClientRefusesWrongOrWeakHostKey 对应验收项 (1) 的客户端部分：
// 客户端拒绝格式非法/全零的弱建房密钥；格式合法但错误的密钥无法建房（服务端 UNAUTHORIZED），
// 更正密钥后可恢复，且错误信息不回显密钥/签名。
func TestQA01_ClientRefusesWrongOrWeakHostKey(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	m := newHostManager(t)

	// 格式非法 / 全零“弱密钥”：本地即拒绝，不写入档案。
	badKeys := []string{
		"",
		"not-a-key",
		"glhost_short",
		protocol.FormatHostKey([32]byte{}), // 全零原始材料
		env.hostKey + "extra",
	}
	for _, k := range badKeys {
		_, err := m.AddHostServer(env.addr, k)
		if err == nil {
			t.Fatalf("AddHostServer accepted invalid/weak host key %q", k)
		}
		if code := apiCode(err); code != client.ErrCodeInvalidHostKey {
			t.Fatalf("AddHostServer(%q) code = %s, want INVALID_HOST_KEY (%v)", k, code, err)
		}
	}
	if infos := m.HostInfos(); len(infos) != 0 {
		t.Fatalf("invalid keys created host profiles: %+v", infos)
	}

	// 格式合法但错误的（低熵）密钥：可通过本地格式校验，但无法通过服务端认证。
	otherKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddHostServer(env.addr, otherKey); err != nil {
		t.Fatalf("AddHostServer(valid-format wrong key): %v", err)
	}
	ctx := ctxQA(t, 20*time.Second)
	fp, err := m.ProbeHostFingerprint(ctx, env.addr)
	if err != nil {
		t.Fatalf("ProbeHostFingerprint: %v", err)
	}
	if fp != env.fp {
		t.Fatalf("probed fingerprint mismatch")
	}
	if err := m.ConfirmHostFingerprint(env.addr, fp); err != nil {
		t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
	np, err := m.CreateHostNetwork(env.addr, "wrong-key-net")
	if err != nil {
		t.Fatalf("CreateHostNetwork: %v", err)
	}
	nid := np.NetworkID.String()
	err = m.ConnectNetwork(ctx, nid)
	if err == nil {
		t.Fatal("host connected with a wrong host key")
	}
	ce := asClientErr(t, err)
	if ce.Code != protocol.CodeUnauthorized || !ce.Terminal {
		t.Fatalf("wrong-key ConnectNetwork error = %+v, want terminal UNAUTHORIZED", ce)
	}
	if strings.Contains(ce.Message+ce.Error(), env.hostKey) || strings.Contains(ce.Message+ce.Error(), otherKey) {
		t.Fatal("error leaks host key material")
	}
	st := mustStatus(t, m, nid)
	if st.State != client.StateError || st.ErrorCode != protocol.CodeUnauthorized {
		t.Fatalf("wrong-key status = state %s code %s msg %s", st.State, st.ErrorCode, st.ErrorMessage)
	}

	// 服务端不得因错误的密钥产生任何房间：用真实密钥打开同一 network_id 必须是全新 revision=1。
	rawHost := env.dialRaw(t)
	rawHost.hostLogin(env)
	nidParsed, perr := protocol.ParseNetworkID(nid)
	if perr != nil {
		t.Fatal(perr)
	}
	rd := callOK[protocol.RoomData](t, rawHost, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: nidParsed, Name: "legit-after-wrong-key"})
	if rd.Room.Revision != 1 || rd.Room.Name != "legit-after-wrong-key" {
		t.Fatalf("server room state was touched by wrong-key attempt: %+v", rd.Room)
	}

	// 更正为真实建房密钥后，档案中的密钥提示已更新且不泄露明文/完整密钥。
	if _, err := m.AddHostServer(env.addr, env.hostKey); err != nil {
		t.Fatalf("AddHostServer(real key): %v", err)
	}
	if info, ok := m.HostInfo(env.addr); !ok || !info.HasHostKey || strings.Contains(info.HostKeyHint, strings.TrimPrefix(env.hostKey, protocol.HostKeyPrefix)) {
		t.Fatalf("HostInfo after key update suspicious: %+v ok=%v", info, ok)
	}
	// 说明：更正密钥后的“再次 ConnectNetwork”恢复流程存在一个已知缺陷（旧终态错误残留导致
	// ConnectNetwork 立刻返回过期的 UNAUTHORIZED，而后台实际已重连成功）。对应的严格复现测试
	// 位于 findings_qa_test.go（build tag: qa_findings），缺陷编号 F1，已在 QA 报告中列出。
}
