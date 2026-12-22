package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/protocol"
)

func TestRoomAndServiceLifecycle(t *testing.T) {
	env := newTestEnv(t, nil)
	host := env.dial(t)
	sh := host.hello()
	loginAfterHello(t, host, env, sh.Nonce)
	netID := newNetworkID(t)
	now := env.clock.Now().Unix()

	// 新建房间：revision=1、空数组、无邀请码、host_online=true。
	resp, err := host.call(protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: netID, Name: "room-a"})
	if err != nil || !resp.OK {
		t.Fatalf("ROOM_OPEN: resp=%+v err=%v", resp, err)
	}
	if !strings.Contains(string(resp.Data), `"services":[]`) || !strings.Contains(string(resp.Data), `"members":[]`) {
		t.Fatalf("empty services/members must serialize as []: %s", resp.Data)
	}
	rd, _ := protocol.DataAs[protocol.RoomData](resp)
	st := rd.Room
	if st.NetworkID != netID || st.Name != "room-a" || !st.HostOnline || st.Revision != 1 {
		t.Fatalf("new room snapshot wrong: %+v", st)
	}
	if st.CreatedAt != now || st.UpdatedAt != now {
		t.Fatalf("timestamps = %d/%d, want %d", st.CreatedAt, st.UpdatedAt, now)
	}
	if st.Invite == nil || st.Invite.Configured || st.Invite.ExpiresAt != 0 {
		t.Fatalf("new room invite info wrong: %+v", st.Invite)
	}

	// 同连接幂等恢复；无变化不递增 revision。
	if st2 := openRoom(t, host, netID, "room-a"); st2.Revision != 1 {
		t.Fatalf("idempotent reopen bumped revision to %d", st2.Revision)
	}
	if st2 := openRoom(t, host, netID, ""); st2.Revision != 1 || st2.Name != "room-a" {
		t.Fatalf("empty name should not rename or bump: %+v", st2)
	}
	env.clock.Advance(5 * time.Second)
	if st2 := openRoom(t, host, netID, "room-b"); st2.Revision != 2 || st2.Name != "room-b" || st2.UpdatedAt != now+5 {
		t.Fatalf("rename wrong: %+v", st2)
	}
	if g := callOK[protocol.RoomData](t, host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: netID}); g.Room.Revision != 2 || g.Room.Name != "room-b" {
		t.Fatalf("ROOM_GET mismatch: %+v", g.Room)
	}

	// 非法名称 / 零 network_id。
	callErr(t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: ""}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: " padded "}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: strings.Repeat("x", 97)}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: "bad\x00name"}, protocol.CodeBadRequest)
	callErr(t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: netID, Name: " x"}, protocol.CodeBadRequest)

	// 服务 upsert。
	s1 := newService(t, "Minecraft TCP", "tcp", 25565, 25565)
	s2 := newService(t, "Minecraft UDP", "udp", 25565, 25565)
	r := callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: s1})
	if r.Room.Revision != 3 || len(r.Room.Services) != 1 || r.Room.Services[0] != s1 {
		t.Fatalf("add s1 wrong: %+v", r.Room)
	}
	// 幂等：完全相同 → 不递增 revision。
	if r2 := callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: s1}); r2.Room.Revision != 3 {
		t.Fatalf("idempotent SERVICE_SET bumped revision: %d", r2.Room.Revision)
	}
	// 不同协议同 external_port 允许。
	r = callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: s2})
	if r.Room.Revision != 4 || len(r.Room.Services) != 2 {
		t.Fatalf("add s2 wrong: %+v", r.Room)
	}
	// 服务按 service_id 升序。
	if compareIDs(r.Room.Services[0].ServiceID[:], r.Room.Services[1].ServiceID[:]) >= 0 {
		t.Fatalf("services not sorted by service_id: %+v", r.Room.Services)
	}

	// 同协议 external_port 冲突。
	s3 := newService(t, "conflict", "tcp", 9999, 25565)
	callErr(t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: s3}, protocol.CodePortConflict)

	// 更新现有服务（修改端口/名称）→ revision++。
	s1b := s1
	s1b.Name = "MC TCP v2"
	s1b.ExternalPort = 25566
	r = callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: s1b})
	if r.Room.Revision != 5 {
		t.Fatalf("update revision = %d, want 5", r.Room.Revision)
	}
	// 改成与另一服务冲突的端口 → PORT_CONFLICT。
	s4 := newService(t, "web", "tcp", 8080, 8080)
	r = callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: s4})
	if r.Room.Revision != 6 {
		t.Fatalf("add s4 revision = %d, want 6", r.Room.Revision)
	}
	s1c := s1b
	s1c.ExternalPort = 8080
	callErr(t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: s1c}, protocol.CodePortConflict)

	// 校验失败 → BAD_REQUEST，不产生状态变化。
	for _, bad := range []protocol.Service{
		{ServiceID: protocol.ServiceID{}, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 1},
		{ServiceID: s3.ServiceID, Name: "", Protocol: "tcp", LocalPort: 1, ExternalPort: 1},
		{ServiceID: s3.ServiceID, Name: "x", Protocol: "sctp", LocalPort: 1, ExternalPort: 1},
		{ServiceID: s3.ServiceID, Name: "x", Protocol: "tcp", LocalPort: 0, ExternalPort: 1},
		{ServiceID: s3.ServiceID, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 65536},
		{ServiceID: s3.ServiceID, Name: "x", Protocol: "TCP", LocalPort: 1, ExternalPort: 1},
	} {
		callErr(t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: bad}, protocol.CodeBadRequest)
	}
	if g := callOK[protocol.RoomData](t, host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: netID}); g.Room.Revision != 6 || len(g.Room.Services) != 3 {
		t.Fatalf("invalid requests changed state: %+v", g.Room)
	}

	// SERVICE_DELETE。
	callErr(t, host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: netID, ServiceID: protocol.ServiceID{9, 9}}, protocol.CodeServiceNotFound)
	callErr(t, host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: netID}, protocol.CodeBadRequest)
	r = callOK[protocol.RoomData](t, host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: netID, ServiceID: s4.ServiceID})
	if r.Room.Revision != 7 || len(r.Room.Services) != 2 {
		t.Fatalf("delete s4 wrong: %+v", r.Room)
	}
	for _, svc := range r.Room.Services {
		if svc.ServiceID == s4.ServiceID {
			t.Fatal("deleted service still present")
		}
	}
}

func TestRoomAndServiceLimits(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) {
		cfg.Limits.MaxRooms = 2
		cfg.Limits.MaxServicesPerRoom = 1
	})
	host := env.dial(t)
	sh := host.hello()
	loginAfterHello(t, host, env, sh.Nonce)

	r1, r2, r3 := newNetworkID(t), newNetworkID(t), newNetworkID(t)
	openRoom(t, host, r1, "one")
	openRoom(t, host, r2, "two")
	callErr(t, host, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: r3, Name: "three"}, protocol.CodeRoomLimit)

	// 已存在房间的恢复/改名不受房间数上限影响。
	if st := openRoom(t, host, r2, "two-renamed"); st.Name != "two-renamed" {
		t.Fatalf("rename failed: %+v", st)
	}

	// 服务上限。
	s1 := newService(t, "one", "tcp", 1, 1)
	s2 := newService(t, "two", "udp", 2, 2)
	callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: r1, Service: s1})
	callErr(t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: r1, Service: s2}, protocol.CodeServiceLimit)
	// 更新已有服务不触发上限。
	s1b := s1
	s1b.Name = "one-renamed"
	callOK[protocol.RoomData](t, host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: r1, Service: s1b})

	// 关闭房间释放名额。
	callOK[protocol.RoomCloseData](t, host, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: r2})
	openRoom(t, host, r3, "three")
}

func TestRoomCloseAndReopen(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "closing-room")
	aliceID := newMemberIdentity(t, "alice", fx.inviteKey)
	alice := env.dial(t)
	aliceJoin := alice.join(fx.networkID, aliceID)
	hostEv := fx.host.waitRoomEvent(2 * time.Second)
	if hostEv.Revision != aliceJoin.Room.Revision {
		t.Fatalf("host event revision %d != join response revision %d", hostEv.Revision, aliceJoin.Room.Revision)
	}

	// 房主关闭房间。
	closeData := callOK[protocol.RoomCloseData](t, fx.host, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: fx.networkID})
	if closeData.NetworkID != fx.networkID {
		t.Fatalf("ROOM_CLOSE data = %+v", closeData)
	}
	// 成员收到 EVENT_ROOM_CLOSED，随后连接以 ConnErrRoomClosed 关闭。
	f := alice.waitEvent(protocol.TypeEventRoomClosed, 3*time.Second)
	var closedEv protocol.RoomClosedEvent
	if err := protocol.DecodePayload(f, &closedEv); err != nil {
		t.Fatalf("decode ROOM_CLOSED: %v", err)
	}
	if closedEv.NetworkID != fx.networkID || closedEv.Reason != "room closed" {
		t.Fatalf("EVENT_ROOM_CLOSED = %+v", closedEv)
	}
	alice.waitClosed(protocol.ConnErrRoomClosed, 3*time.Second)

	// 房主连接保持可用；房间已不存在。
	callOK[protocol.PingData](t, fx.host, protocol.TypePing, &protocol.PingRequest{})
	callErr(t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}, protocol.CodeRoomNotFound)
	callErr(t, fx.host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: fx.networkID, ServiceID: protocol.ServiceID{1}}, protocol.CodeRoomNotFound)

	// 重新打开同一 network_id：全新房间（revision=1，旧成员/旧邀请码全部失效）。
	env.clock.Advance(10 * time.Second)
	st := openRoom(t, fx.host, fx.networkID, "reborn")
	if st.Revision != 1 || !st.HostOnline || len(st.Members) != 0 || len(st.Services) != 0 || st.Invite == nil || st.Invite.Configured {
		t.Fatalf("reopened room is not fresh: %+v invite=%+v", st, st.Invite)
	}
	// 旧成员凭设备身份恢复 → MEMBER_NOT_FOUND。
	c2 := env.dial(t)
	sh2 := c2.hello()
	callErr(t, c2, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
		NetworkID: fx.networkID, MemberID: aliceJoin.MemberID,
		Signature: protocol.SignMemberResume(aliceID.seed.PrivateKey(), sh2.Nonce, fx.networkID, aliceJoin.MemberID),
	}, protocol.CodeMemberNotFound)
	c2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 旧邀请码加入 → INVITE_INVALID。
	c3 := env.dial(t)
	c3.hello()
	callErr(t, c3, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
		NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: aliceID.pub, DeviceName: "alice",
	}, protocol.CodeInviteInvalid)
	c3.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}

func TestInviteValidation(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "invite-room")
	base := env.clock.Now().Unix()

	// 相同 (key_hash, expires_at) → 幂等无操作。
	before := callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}).Room.Revision
	r := callOK[protocol.RoomData](t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: fx.inviteKey.Hash(), ExpiresAt: fx.expiresAt})
	if r.Room.Revision != before {
		t.Fatalf("idempotent INVITE_SET bumped revision %d -> %d", before, r.Room.Revision)
	}

	// 非法输入。
	key2, _ := protocol.NewInviteKey()
	callErr(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: fx.inviteKey.Hash(), ExpiresAt: base}, protocol.CodeInviteExpiryInvalid)
	callErr(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: fx.inviteKey.Hash(), ExpiresAt: base - 1}, protocol.CodeInviteExpiryInvalid)
	callErr(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: fx.inviteKey.Hash(), ExpiresAt: -1}, protocol.CodeBadRequest)
	callErr(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: protocol.InviteKeyHash{}, ExpiresAt: base + 100}, protocol.CodeBadRequest)
	callErr(t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: protocol.NetworkID{}, KeyHash: key2.Hash(), ExpiresAt: base + 100}, protocol.CodeBadRequest)

	// 同哈希仅改有效期 → 更新（不清墓碑，另测）；长期有效 expires_at=0。
	r = callOK[protocol.RoomData](t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: fx.inviteKey.Hash(), ExpiresAt: 0})
	if r.Room.Revision != before+1 {
		t.Fatalf("expiry change revision = %d, want %d", r.Room.Revision, before+1)
	}
	if r.Room.Invite == nil || !r.Room.Invite.Configured || r.Room.Invite.ExpiresAt != 0 || r.Room.Invite.UpdatedAt != base {
		t.Fatalf("invite info after long-term update: %+v", r.Room.Invite)
	}
	// 更换为新的哈希。
	r = callOK[protocol.RoomData](t, fx.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: key2.Hash(), ExpiresAt: base + 86400})
	if r.Room.Revision != before+2 || !r.Room.Invite.Configured || r.Room.Invite.ExpiresAt != base+86400 {
		t.Fatalf("invite rotation wrong: rev=%d invite=%+v", r.Room.Revision, r.Room.Invite)
	}
}

func TestMemberJoinAndResume(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "member-room")

	// 无效字段 → BAD_REQUEST，连接不关闭，可继续在同一连接上成功加入。
	c := env.dial(t)
	c.hello()
	key := fx.inviteKey
	seedSeed := newMemberIdentity(t, "dave", key)
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: protocol.NetworkID{}, InviteKey: key, DevicePublicKey: seedSeed.pub, DeviceName: "dave"}, protocol.CodeBadRequest)
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: protocol.InviteKey{}, DevicePublicKey: seedSeed.pub, DeviceName: "dave"}, protocol.CodeBadRequest)
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: key, DevicePublicKey: protocol.PublicKey{}, DeviceName: "dave"}, protocol.CodeBadRequest)
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: key, DevicePublicKey: seedSeed.pub, DeviceName: ""}, protocol.CodeBadRequest)
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: key, DevicePublicKey: seedSeed.pub, DeviceName: " lead"}, protocol.CodeBadRequest)
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: key, DevicePublicKey: seedSeed.pub, DeviceName: strings.Repeat("a", 97)}, protocol.CodeBadRequest)

	resp, err := c.call(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: key, DevicePublicKey: seedSeed.pub, DeviceName: "dave"})
	if err != nil || !resp.OK {
		t.Fatalf("MEMBER_JOIN: resp=%+v err=%v", resp, err)
	}
	if strings.Contains(string(resp.Data), `"invite"`) {
		t.Fatalf("member response must not contain invite: %s", resp.Data)
	}
	daveData, _ := protocol.DataAs[protocol.MemberAuthData](resp)
	if daveData.MemberID.IsZero() {
		t.Fatal("zero member_id")
	}
	if daveData.Room.Invite != nil {
		t.Fatalf("member snapshot has invite: %+v", daveData.Room.Invite)
	}
	if !daveData.Room.HostOnline || len(daveData.Room.Members) != 1 || daveData.Room.Members[0].MemberID != daveData.MemberID || !daveData.Room.Members[0].Online || daveData.Room.Members[0].DeviceName != "dave" {
		t.Fatalf("join snapshot wrong: %+v", daveData.Room)
	}
	if daveData.Room.Members[0].JoinedAt != env.clock.Now().Unix() || daveData.Room.Members[0].LastSeenAt != env.clock.Now().Unix() {
		t.Fatalf("member timestamps wrong: %+v", daveData.Room.Members[0])
	}

	// 房主收到房间状态事件（含 invite、含新成员）。
	hostEv := fx.host.waitRoomEvent(2 * time.Second)
	if hostEv.Revision != daveData.Room.Revision || len(hostEv.Members) != 1 || hostEv.Invite == nil || !hostEv.Invite.Configured {
		t.Fatalf("host event wrong: %+v invite=%+v", hostEv, hostEv.Invite)
	}

	// 第二名成员加入：按 (joined_at, member_id) 排序；已有成员与房主收到不含 invite 的事件。
	env.clock.Advance(1 * time.Second)
	erin := newMemberIdentity(t, "erin", fx.inviteKey)
	ec := env.dial(t)
	erinData := ec.join(fx.networkID, erin)
	if erinData.Room.Revision != daveData.Room.Revision+1 || len(erinData.Room.Members) != 2 {
		t.Fatalf("second join snapshot wrong: rev=%d members=%d", erinData.Room.Revision, len(erinData.Room.Members))
	}
	if erinData.Room.Invite != nil {
		t.Fatal("second join snapshot contains invite")
	}
	if erinData.Room.Members[0].JoinedAt > erinData.Room.Members[1].JoinedAt {
		t.Fatalf("members not sorted by joined_at: %+v", erinData.Room.Members)
	}
	dEv := c.waitRoomEvent(2 * time.Second)
	if dEv.Revision != erinData.Room.Revision || len(dEv.Members) != 2 || dEv.Invite != nil {
		t.Fatalf("dave event wrong: %+v invite=%+v", dEv, dEv.Invite)
	}
	if hEv := fx.host.waitRoomEvent(2 * time.Second); hEv.Revision != erinData.Room.Revision || len(hEv.Members) != 2 || hEv.Invite == nil {
		t.Fatalf("host event for second join wrong: %+v", hEv)
	}

	// 成员 ROOM_GET：本房间可见且不含 invite；其他 network_id → FORBIDDEN。
	g := callOK[protocol.RoomData](t, c, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID})
	if g.Room.Invite != nil || g.Room.Revision != erinData.Room.Revision || len(g.Room.Members) != 2 {
		t.Fatalf("member ROOM_GET wrong: %+v", g.Room)
	}
	callErr(t, c, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: newNetworkID(t)}, protocol.CodeForbidden)
	callErr(t, c, protocol.TypeRoomGet, &protocol.RoomGetRequest{}, protocol.CodeForbidden)

	// erin 断开：记录保留为离线，revision++，其余在线会话收到事件。
	_ = ec.conn.CloseWithError(0, "bye")
	dOff := c.waitRoomEvent(2 * time.Second)
	hOff := fx.host.waitRoomEvent(2 * time.Second)
	if dOff.Revision != hOff.Revision || len(dOff.Members) != 2 || dOff.Invite != nil {
		t.Fatalf("offline event mismatch: dave=%+v host=%+v", dOff, hOff)
	}
	var erinRec *protocol.Member
	for i := range dOff.Members {
		if dOff.Members[i].MemberID == erinData.MemberID {
			erinRec = &dOff.Members[i]
		}
	}
	if erinRec == nil || erinRec.Online {
		t.Fatalf("erin should be offline and retained: %+v", dOff.Members)
	}
	if dOff.Revision <= erinData.Room.Revision {
		t.Fatalf("offline did not bump revision: %d", dOff.Revision)
	}

	// erin 用设备私钥恢复 → 重新在线，收到事件；不依赖邀请码是否过期。
	env.clock.Advance(time.Hour) // 邀请码 [base, base+3600) 已过期
	ec2 := env.dial(t)
	erinResume := ec2.resume(fx.networkID, erinData.MemberID, erin.seed)
	if erinResume.MemberID != erinData.MemberID || erinResume.Room.Invite != nil || !erinResume.Room.Members[1].Online || erinResume.Room.Members[1].LastSeenAt != env.clock.Now().Unix() {
		t.Fatalf("resume data wrong: %+v", erinResume)
	}
	if erinResume.Room.Revision != dOff.Revision+1 {
		t.Fatalf("resume revision = %d, want %d", erinResume.Room.Revision, dOff.Revision+1)
	}
	if ev := c.waitRoomEvent(2 * time.Second); ev.Revision != erinResume.Room.Revision || ev.Members[1].MemberID != erinData.MemberID || !ev.Members[1].Online {
		t.Fatalf("dave event after resume wrong: %+v", ev)
	}
	if ev := fx.host.waitRoomEvent(2 * time.Second); ev.Revision != erinResume.Room.Revision || ev.Invite == nil {
		t.Fatalf("host event after resume wrong: %+v", ev)
	}

	// 恢复失败的各类错误。
	t.Run("resume_unknown_member", func(t *testing.T) {
		u := env.dial(t)
		sh := u.hello()
		unknown := protocol.MemberID{0xaa, 0xbb, 0xcc}
		callErr(t, u, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
			NetworkID: fx.networkID, MemberID: unknown,
			Signature: protocol.SignMemberResume(erin.seed.PrivateKey(), sh.Nonce, fx.networkID, unknown),
		}, protocol.CodeMemberNotFound)
		u.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("resume_wrong_signature", func(t *testing.T) {
		u := env.dial(t)
		sh := u.hello()
		otherSeed, err := protocol.GenerateDeviceSeed()
		if err != nil {
			t.Fatal(err)
		}
		wrong := protocol.SignMemberResume(otherSeed.PrivateKey(), sh.Nonce, fx.networkID, erinData.MemberID)
		callErr(t, u, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: fx.networkID, MemberID: erinData.MemberID, Signature: wrong}, protocol.CodeUnauthorized)
		u.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("resume_zero_signature", func(t *testing.T) {
		u := env.dial(t)
		u.hello()
		callErr(t, u, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: fx.networkID, MemberID: erinData.MemberID}, protocol.CodeUnauthorized)
		u.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("resume_bad_fields_stay_open", func(t *testing.T) {
		u := env.dial(t)
		sh := u.hello()
		callErr(t, u, protocol.TypeMemberResume, &protocol.MemberResumeRequest{MemberID: erinData.MemberID}, protocol.CodeBadRequest)
		callErr(t, u, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: fx.networkID}, protocol.CodeBadRequest)
		// 仍可用同一 nonce 正确恢复。
		data := callOK[protocol.MemberAuthData](t, u, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
			NetworkID: fx.networkID, MemberID: erinData.MemberID,
			Signature: protocol.SignMemberResume(erin.seed.PrivateKey(), sh.Nonce, fx.networkID, erinData.MemberID),
		})
		if data.MemberID != erinData.MemberID {
			t.Fatal("resume after BAD_REQUEST failed")
		}
		_ = u
		// 该恢复接管了 ec2；ec2 应以 ConnErrGoingAway 关闭。
		ec2.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
	})
}

func TestMemberTakeoverAndResumeAfterInviteExpiry(t *testing.T) {
	env := newTestEnv(t, nil)

	t.Run("invite_expired_blocks_join_but_not_resume", func(t *testing.T) {
		fx := setupRoom(t, env, "expiring")
		alice := newMemberIdentity(t, "alice", fx.inviteKey)
		ac := env.dial(t)
		data := ac.join(fx.networkID, alice)
		fx.host.waitRoomEvent(2 * time.Second)
		// 整数秒边界：now == expires_at 即过期。
		env.clock.Advance(time.Duration(fx.expiresAt-env.clock.Now().Unix()) * time.Second)
		if env.clock.Now().Unix() != fx.expiresAt {
			t.Fatalf("clock setup wrong: now=%d expires=%d", env.clock.Now().Unix(), fx.expiresAt)
		}
		// 新设备加入 → INVITE_EXPIRED 并关闭。
		bob := newMemberIdentity(t, "bob", fx.inviteKey)
		bc := env.dial(t)
		bc.hello()
		callErr(t, bc, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: bob.pub, DeviceName: "bob"}, protocol.CodeInviteExpired)
		bc.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
		// 已加入成员断开后仍可恢复。
		_ = ac.conn.CloseWithError(0, "bye")
		fx.host.waitRoomEvent(2 * time.Second)
		ac2 := env.dial(t)
		rd := ac2.resume(fx.networkID, data.MemberID, alice.seed)
		if rd.MemberID != data.MemberID || !rd.Room.Members[0].Online {
			t.Fatalf("resume after expiry wrong: %+v", rd)
		}
		fx.host.waitRoomEvent(2 * time.Second)
		// 用已过期邀请码尝试 MEMBER_JOIN（同一设备公钥）→ 仍然 INVITE_EXPIRED。
		ac3 := env.dial(t)
		ac3.hello()
		callErr(t, ac3, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: alice.pub, DeviceName: "alice"}, protocol.CodeInviteExpired)
		ac3.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("member_resume_takeover", func(t *testing.T) {
		env := newTestEnv(t, nil)
		fx := setupRoom(t, env, "takeover")
		alice := newMemberIdentity(t, "alice", fx.inviteKey)
		c1 := env.dial(t)
		first := c1.join(fx.networkID, alice)
		fx.host.waitRoomEvent(2 * time.Second)

		// 同一设备用新连接恢复：旧连接被接管（ConnErrGoingAway），不断言事件。
		c2 := env.dial(t)
		sh := c2.hello()
		second := callOK[protocol.MemberAuthData](t, c2, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
			NetworkID: fx.networkID, MemberID: first.MemberID,
			Signature: protocol.SignMemberResume(alice.seed.PrivateKey(), sh.Nonce, fx.networkID, first.MemberID),
		})
		c1.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		if second.MemberID != first.MemberID || len(second.Room.Members) != 1 || !second.Room.Members[0].Online {
			t.Fatalf("takeover resume data wrong: %+v", second)
		}
		// 新连接接管后房主收到 revision 递增的广播。
		ev := fx.host.waitRoomEvent(2 * time.Second)
		if ev.Revision != second.Room.Revision || len(ev.Members) != 1 || !ev.Members[0].Online {
			t.Fatalf("host event after member takeover wrong: %+v", ev)
		}
		// 旧连接不再拥有会话：ROOM_GET 无法成功。
		if _, err := c1.call(protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}); err == nil {
			t.Fatal("old connection still served requests after takeover")
		}
		// 新连接正常可用。
		g := callOK[protocol.RoomData](t, c2, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID})
		if g.Room.Invite != nil || g.Room.Revision != second.Room.Revision {
			t.Fatalf("new connection ROOM_GET wrong: %+v", g.Room)
		}
	})
}

func TestMemberPermissions(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "perm-room")
	// 房主先声明一个服务，便于观察成员越权请求不会改动状态。
	svc := newService(t, "svc", "tcp", 25565, 25565)
	callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: svc})
	before := callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}).Room

	alice := newMemberIdentity(t, "alice", fx.inviteKey)
	mc := env.dial(t)
	mc.join(fx.networkID, alice)
	fx.host.waitRoomEvent(2 * time.Second)
	beforeRev := callOK[protocol.RoomData](t, mc, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}).Room.Revision

	// 成员发送所有房主管理请求 → FORBIDDEN，且不执行任何动作。
	callErr(t, mc, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: fx.networkID, Name: "hijack"}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: "hijack"}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: fx.networkID}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: newService(t, "evil", "udp", 1, 1)}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: fx.networkID, ServiceID: svc.ServiceID}, protocol.CodeForbidden)
	key, _ := protocol.NewInviteKey()
	callErr(t, mc, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: key.Hash(), ExpiresAt: env.clock.Now().Unix() + 100}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: protocol.MemberID{1}}, protocol.CodeForbidden)
	callErr(t, mc, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: newNetworkID(t)}, protocol.CodeForbidden)

	// 成员已认证后再次 HOST_AUTH → ALREADY_AUTHENTICATED，角色不变（仍是成员）。
	// 直接发送任意签名（已是已认证成员，不会走到签名验证）。
	callErr(t, mc, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.Signature{1}}, protocol.CodeAlreadyAuthenticated)
	callErr(t, mc, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: fx.networkID, MemberID: protocol.MemberID{1}}, protocol.CodeAlreadyAuthenticated)
	callErr(t, mc, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: alice.pub, DeviceName: "alice"}, protocol.CodeAlreadyAuthenticated)

	// 状态完全未变；连接仍可用。
	after := callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}).Room
	if after.Revision != beforeRev || after.Name != before.Name || len(after.Services) != len(before.Services) || after.Invite.ExpiresAt != before.Invite.ExpiresAt || after.Invite.UpdatedAt != before.Invite.UpdatedAt {
		t.Fatalf("member forbidden requests changed room state: before=%+v after=%+v", before, after)
	}
	callOK[protocol.PingData](t, mc, protocol.TypePing, &protocol.PingRequest{})
}

func TestKickRevokesDevice(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "kick-room")
	aliceID := newMemberIdentity(t, "alice", fx.inviteKey)
	alice := env.dial(t)
	aliceData := alice.join(fx.networkID, aliceID)
	fx.host.waitRoomEvent(2 * time.Second)
	env.clock.Advance(1 * time.Second)
	bobID := newMemberIdentity(t, "bob", fx.inviteKey)
	bob := env.dial(t)
	bobData := bob.join(fx.networkID, bobID)
	alice.waitRoomEvent(2 * time.Second)
	fx.host.waitRoomEvent(2 * time.Second)

	// 踢未知成员 / 零 member_id。
	callErr(t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: protocol.MemberID{0xde, 0xad}}, protocol.CodeMemberNotFound)
	callErr(t, fx.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID}, protocol.CodeBadRequest)

	// 踢出在线成员 alice。
	kickResp, err := fx.host.call(protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: aliceData.MemberID})
	if err != nil || !kickResp.OK {
		t.Fatalf("MEMBER_KICK: resp=%+v err=%v", kickResp, err)
	}
	kickedRoom, _ := protocol.DataAs[protocol.RoomData](kickResp)
	if len(kickedRoom.Room.Members) != 1 || kickedRoom.Room.Members[0].MemberID != bobData.MemberID {
		t.Fatalf("room after kick wrong: %+v", kickedRoom.Room.Members)
	}
	if kickedRoom.Room.Revision <= bobData.Room.Revision {
		t.Fatalf("revision did not advance after kick: %d", kickedRoom.Room.Revision)
	}
	// alice 收到 EVENT_KICKED 后以 ConnErrKicked 关闭。
	kf := alice.waitEvent(protocol.TypeEventKicked, 3*time.Second)
	var kev protocol.KickedEvent
	if err := protocol.DecodePayload(kf, &kev); err != nil {
		t.Fatalf("decode KICKED: %v", err)
	}
	if kev.NetworkID != fx.networkID || kev.Reason != "kicked" {
		t.Fatalf("EVENT_KICKED = %+v", kev)
	}
	alice.waitClosed(protocol.ConnErrKicked, 3*time.Second)
	// bob 收到只含自己的状态事件（不会收到 KICKED）。
	bev := bob.waitRoomEvent(2 * time.Second)
	if bev.Revision != kickedRoom.Room.Revision || len(bev.Members) != 1 || bev.Members[0].MemberID != bobData.MemberID || bev.Invite != nil {
		t.Fatalf("bob event after kick wrong: %+v", bev)
	}

	// 被吊销设备：MEMBER_RESUME → DEVICE_REVOKED；用仍然有效的旧邀请码 MEMBER_JOIN → DEVICE_REVOKED。
	env.clock.Advance(2 * time.Second)
	c1 := env.dial(t)
	sh1 := c1.hello()
	callErr(t, c1, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
		NetworkID: fx.networkID, MemberID: aliceData.MemberID,
		Signature: protocol.SignMemberResume(aliceID.seed.PrivateKey(), sh1.Nonce, fx.networkID, aliceData.MemberID),
	}, protocol.CodeDeviceRevoked)
	c1.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	c2 := env.dial(t)
	c2.hello()
	callErr(t, c2, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: aliceID.pub, DeviceName: "alice"}, protocol.CodeDeviceRevoked)
	c2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 新设备用同一邀请码仍可加入。
	charlieID := newMemberIdentity(t, "charlie", fx.inviteKey)
	charlie := env.dial(t)
	charlieData := charlie.join(fx.networkID, charlieID)
	_ = charlieData
	bob.waitRoomEvent(2 * time.Second)
	fx.host.waitRoomEvent(2 * time.Second)

	// 同一哈希仅延长有效期：不清墓碑。
	if _, err := fx.host.call(protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: fx.inviteKey.Hash(), ExpiresAt: fx.expiresAt + 7200}); err != nil {
		t.Fatalf("INVITE_SET same hash new expiry: %v", err)
	}
	bob.waitRoomEvent(2 * time.Second)
	charlie.waitRoomEvent(2 * time.Second)
	c3 := env.dial(t)
	c3.hello()
	callErr(t, c3, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: aliceID.pub, DeviceName: "alice"}, protocol.CodeDeviceRevoked)
	c3.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 更换邀请码（新哈希）→ 清空墓碑：原被踢设备凭新邀请码可再次加入。
	newKey, _ := protocol.NewInviteKey()
	if _, err := fx.host.call(protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx.networkID, KeyHash: newKey.Hash(), ExpiresAt: fx.expiresAt + 7200}); err != nil {
		t.Fatalf("INVITE_SET rotate: %v", err)
	}
	bob.waitRoomEvent(2 * time.Second)
	charlie.waitRoomEvent(2 * time.Second)
	alice2 := env.dial(t)
	aliceNewKey := &memberIdentity{seed: aliceID.seed, pub: aliceID.pub, name: "alice-again", key: newKey}
	aliceRe := alice2.join(fx.networkID, aliceNewKey)
	if aliceRe.MemberID == aliceData.MemberID {
		t.Fatal("rejoined device reused revoked member_id")
	}
	if len(aliceRe.Room.Members) != 3 {
		t.Fatalf("members after rejoin = %d, want 3", len(aliceRe.Room.Members))
	}
	bob.waitRoomEvent(2 * time.Second)
	charlie.waitRoomEvent(2 * time.Second)
	fx.host.waitRoomEvent(2 * time.Second)

	// 离线成员也可被踢：Bob 断开后被踢，其墓碑阻止恢复。
	_ = bob.conn.CloseWithError(0, "bye")
	fx.host.waitRoomEvent(2 * time.Second)
	alice2.waitRoomEvent(2 * time.Second)
	charlie.waitRoomEvent(2 * time.Second)
	if _, err := fx.host.call(protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: bobData.MemberID}); err != nil {
		t.Fatalf("kick offline member: %v", err)
	}
	alice2.waitRoomEvent(2 * time.Second)
	charlie.waitRoomEvent(2 * time.Second)
	c4 := env.dial(t)
	sh4 := c4.hello()
	callErr(t, c4, protocol.TypeMemberResume, &protocol.MemberResumeRequest{
		NetworkID: fx.networkID, MemberID: bobData.MemberID,
		Signature: protocol.SignMemberResume(bobID.seed.PrivateKey(), sh4.Nonce, fx.networkID, bobData.MemberID),
	}, protocol.CodeDeviceRevoked)
	c4.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}

func TestMemberLimit(t *testing.T) {
	env := newTestEnv(t, func(cfg *config.ServerConfig) {
		cfg.Limits.MaxMembersPerRoom = 2
	})
	fx := setupRoom(t, env, "small-room")
	a := newMemberIdentity(t, "a", fx.inviteKey)
	b := newMemberIdentity(t, "b", fx.inviteKey)
	ca := env.dial(t)
	da := ca.join(fx.networkID, a)
	fx.host.waitRoomEvent(2 * time.Second)
	cb := env.dial(t)
	db := cb.join(fx.networkID, b)
	ca.waitRoomEvent(2 * time.Second)
	fx.host.waitRoomEvent(2 * time.Second)

	c := newMemberIdentity(t, "c", fx.inviteKey)
	cc := env.dial(t)
	cc.hello()
	callErr(t, cc, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: c.pub, DeviceName: "c"}, protocol.CodeMemberLimit)
	cc.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 离线成员仍占名额：b 断开后 c 仍不能加入。
	_ = cb.conn.CloseWithError(0, "bye")
	ca.waitRoomEvent(2 * time.Second)
	fx.host.waitRoomEvent(2 * time.Second)
	cc2 := env.dial(t)
	cc2.hello()
	callErr(t, cc2, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx.networkID, InviteKey: fx.inviteKey, DevicePublicKey: c.pub, DeviceName: "c"}, protocol.CodeMemberLimit)
	cc2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 踢掉离线成员释放名额后可加入。
	if _, err := fx.host.call(protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx.networkID, MemberID: db.MemberID}); err != nil {
		t.Fatalf("kick b: %v", err)
	}
	ca.waitRoomEvent(2 * time.Second)
	cc3 := env.dial(t)
	dc := cc3.join(fx.networkID, c)
	if len(dc.Room.Members) != 2 {
		t.Fatalf("members after kick+join = %d", len(dc.Room.Members))
	}
	_ = da
}

func TestJoinWithoutConfiguredInvite(t *testing.T) {
	env := newTestEnv(t, nil)
	host := env.dial(t)
	sh := host.hello()
	loginAfterHello(t, host, env, sh.Nonce)
	netID := newNetworkID(t)
	openRoom(t, host, netID, "no-invite")
	key, _ := protocol.NewInviteKey()
	m := newMemberIdentity(t, "m", key)
	c := env.dial(t)
	c.hello()
	callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: netID, InviteKey: key, DevicePublicKey: m.pub, DeviceName: "m"}, protocol.CodeInviteInvalid)
	c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	// 未知房间 → ROOM_NOT_FOUND（先于邀请码校验）。
	c2 := env.dial(t)
	c2.hello()
	callErr(t, c2, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: newNetworkID(t), InviteKey: key, DevicePublicKey: m.pub, DeviceName: "m"}, protocol.CodeRoomNotFound)
	c2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
}

func TestHostDisconnectReconnect(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "persist-room")
	svc := newService(t, "svc", "tcp", 25565, 25565)
	callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: svc})
	alice := newMemberIdentity(t, "alice", fx.inviteKey)
	mc := env.dial(t)
	mdata := mc.join(fx.networkID, alice)
	fx.host.waitRoomEvent(2 * time.Second)

	// 房主直接断开连接：房间保留，进入 host_online=false，成员保持在线并收到事件。
	_ = fx.host.conn.CloseWithError(0, "host gone")
	off := mc.waitRoomEvent(2 * time.Second)
	if off.HostOnline || off.Invite != nil || off.Name != "persist-room" || len(off.Services) != 1 || len(off.Members) != 1 || !off.Members[0].Online {
		t.Fatalf("host offline snapshot wrong: %+v", off)
	}
	if off.Revision <= mdata.Room.Revision {
		t.Fatalf("host offline did not bump revision: %d", off.Revision)
	}
	// 成员仍可 ROOM_GET 看到 host_online=false。
	if g := callOK[protocol.RoomData](t, mc, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}); g.Room.HostOnline || g.Room.Revision != off.Revision {
		t.Fatalf("member ROOM_GET during host offline wrong: %+v", g.Room)
	}
	// 成员在房主离线期间仍可加入新成员（房间存在且邀请有效）。
	env.clock.Advance(1 * time.Second)
	bob := newMemberIdentity(t, "bob", fx.inviteKey)
	bc := env.dial(t)
	bdata := bc.join(fx.networkID, bob)
	if bdata.Room.HostOnline {
		t.Fatal("host should be offline")
	}
	mc.waitRoomEvent(2 * time.Second)

	// 新连接：HELLO → HOST_AUTH → ROOM_OPEN（name 为空 = 不改名）→ 恢复 host_online=true，状态完整。
	env.clock.Advance(1 * time.Second)
	h2 := env.dial(t)
	sh := h2.hello()
	loginAfterHello(t, h2, env, sh.Nonce)
	st := openRoom(t, h2, fx.networkID, "")
	if !st.HostOnline || st.Name != "persist-room" || st.Revision != bdata.Room.Revision+1 {
		t.Fatalf("host reconnect snapshot wrong: %+v", st)
	}
	if len(st.Services) != 1 || st.Services[0] != svc || len(st.Members) != 2 {
		t.Fatalf("services/members not retained: %+v", st)
	}
	if st.Invite == nil || !st.Invite.Configured || st.Invite.ExpiresAt != fx.expiresAt {
		t.Fatalf("invite not retained: %+v", st.Invite)
	}
	for _, s := range []*testClient{mc, bc} {
		ev := s.waitRoomEvent(2 * time.Second)
		if !ev.HostOnline || ev.Revision != st.Revision || ev.Invite != nil {
			t.Fatalf("member event after host reconnect wrong: %+v", ev)
		}
	}
}

func TestHostTakeover(t *testing.T) {
	t.Run("last_room_goes_away", func(t *testing.T) {
		env := newTestEnv(t, nil)
		fx := setupRoom(t, env, "takeover-room")
		alice := newMemberIdentity(t, "alice", fx.inviteKey)
		mc := env.dial(t)
		mdata := mc.join(fx.networkID, alice)
		fx.host.waitRoomEvent(2 * time.Second)

		h2 := env.dial(t)
		sh := h2.hello()
		loginAfterHello(t, h2, env, sh.Nonce)
		st := openRoom(t, h2, fx.networkID, "")
		if !st.HostOnline || st.Revision != mdata.Room.Revision+1 || st.Invite == nil || !st.Invite.Configured {
			t.Fatalf("takeover snapshot wrong: %+v", st)
		}
		// 旧房主连接不再持有任何房间 → EVENT_GOING_AWAY{reason:"replaced"} 后 ConnErrGoingAway。
		gf := fx.host.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
		var gev protocol.GoingAwayEvent
		if err := protocol.DecodePayload(gf, &gev); err != nil {
			t.Fatalf("decode GOING_AWAY: %v", err)
		}
		if gev.Reason != "replaced" {
			t.Fatalf("GOING_AWAY reason = %q, want replaced", gev.Reason)
		}
		fx.host.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		// 成员收到 revision 递增、host_online 仍为 true 的事件。
		ev := mc.waitRoomEvent(2 * time.Second)
		if !ev.HostOnline || ev.Revision != st.Revision {
			t.Fatalf("member event after takeover wrong: %+v", ev)
		}
		// 新房主可读取状态；成员保持在线。
		g := callOK[protocol.RoomData](t, h2, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID})
		if g.Room.Revision != st.Revision || len(g.Room.Members) != 1 || !g.Room.Members[0].Online {
			t.Fatalf("new host ROOM_GET wrong: %+v", g.Room)
		}
	})

	t.Run("keeps_other_rooms", func(t *testing.T) {
		env := newTestEnv(t, nil)
		fx := setupRoom(t, env, "room-one")
		secondNet := newNetworkID(t)
		// 旧房主连接同时持有两个房间。
		openRoom(t, fx.host, secondNet, "room-two")
		alice := newMemberIdentity(t, "alice", fx.inviteKey)
		mc := env.dial(t)
		mc.join(fx.networkID, alice)
		fx.host.waitRoomEvent(2 * time.Second)

		h2 := env.dial(t)
		sh := h2.hello()
		loginAfterHello(t, h2, env, sh.Nonce)
		st := openRoom(t, h2, fx.networkID, "")
		if !st.HostOnline {
			t.Fatalf("takeover snapshot: %+v", st)
		}
		// 旧连接仍持有 room-two：不被关闭，也不收到 GOING_AWAY。
		fx.host.expectNoEvent(protocol.TypeEventGoingAway, 120*time.Millisecond)
		callErr(t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx.networkID}, protocol.CodeRoomNotFound)
		callOK[protocol.RoomData](t, fx.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: secondNet})
		callOK[protocol.PingData](t, fx.host, protocol.TypePing, &protocol.PingRequest{})
		// 新连接只持有 room-one。
		callErr(t, h2, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: secondNet}, protocol.CodeRoomNotFound)
		mc.waitRoomEvent(2 * time.Second)

		// 第三个房主连接接管 room-two：旧连接失去最后一个房间 → GOING_AWAY + 关闭。
		h3 := env.dial(t)
		sh3 := h3.hello()
		loginAfterHello(t, h3, env, sh3.Nonce)
		openRoom(t, h3, secondNet, "")
		gf := fx.host.waitEvent(protocol.TypeEventGoingAway, 3*time.Second)
		var gev protocol.GoingAwayEvent
		_ = protocol.DecodePayload(gf, &gev)
		if gev.Reason != "replaced" {
			t.Fatalf("GOING_AWAY reason = %q", gev.Reason)
		}
		fx.host.waitClosed(protocol.ConnErrGoingAway, 3*time.Second)
		callOK[protocol.RoomData](t, h3, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: secondNet})
	})
}

func TestEventAndRawSnapshotEncoding(t *testing.T) {
	env := newTestEnv(t, nil)
	fx := setupRoom(t, env, "encode-room")
	alice := newMemberIdentity(t, "alice", fx.inviteKey)
	mc := env.dial(t)
	mc.join(fx.networkID, alice)
	fx.host.waitRoomEvent(2 * time.Second)
	// 触发一次成员可见变化，检查发给成员的事件 JSON 中完全没有 invite 键。
	callOK[protocol.RoomData](t, fx.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx.networkID, Service: newService(t, "s", "tcp", 1, 2)})
	f := mc.waitEvent(protocol.TypeEventRoomState, 2*time.Second)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(f.Payload, &raw); err != nil {
		t.Fatalf("event payload not JSON object: %v", err)
	}
	roomRaw := raw["room"]
	var roomMap map[string]json.RawMessage
	if err := json.Unmarshal(roomRaw, &roomMap); err != nil {
		t.Fatalf("event.room not object: %v", err)
	}
	if _, has := roomMap["invite"]; has {
		t.Fatalf("member event leaked invite field: %s", f.Payload)
	}
	if _, has := roomMap["services"]; !has {
		t.Fatalf("services missing in event: %s", f.Payload)
	}
	if _, has := roomMap["members"]; !has {
		t.Fatalf("members missing in event: %s", f.Payload)
	}
}
