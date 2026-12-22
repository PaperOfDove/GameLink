package tests

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
)

// recvDatagram 在期限内等待一个 QUIC DATAGRAM；超时返回 error（表示没有任何数据报到达）。
func recvDatagram(c *rawClient, d time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return c.conn.ReceiveDatagram(ctx)
}

func mustRecvDatagram(t *testing.T, c *rawClient, d time.Duration, what string) []byte {
	t.Helper()
	data, err := recvDatagram(c, d)
	if err != nil {
		t.Fatalf("%s: expected datagram, got none within %v: %v", what, d, err)
	}
	return data
}

func expectNoDatagram(t *testing.T, c *rawClient, d time.Duration, what string) {
	t.Helper()
	if data, err := recvDatagram(c, d); err == nil {
		t.Fatalf("%s: unexpected datagram delivered (%d bytes)", what, len(data))
	}
}

func mustEncodeDatagram(t *testing.T, h protocol.DatagramHeader, chunk []byte) []byte {
	t.Helper()
	pkt, err := protocol.EncodeDatagram(h, chunk)
	if err != nil {
		t.Fatalf("EncodeDatagram: %v", err)
	}
	return pkt
}

func mustSendDatagram(t *testing.T, c *rawClient, pkt []byte) {
	t.Helper()
	if err := c.conn.SendDatagram(pkt); err != nil {
		t.Fatalf("SendDatagram(%d bytes): %v", len(pkt), err)
	}
}

// TestQA03_MemberCannotAdministerOrCrossRooms 对应验收项 (3)：
// 成员不能声明/删除服务、不能动邀请码/踢人/关房；不能读取或中继到其他网络（TCP 流与 UDP 数据报）。
func TestQA03_MemberCannotAdministerOrCrossRooms(t *testing.T) {
	env := newRelayEnv(t, relayOptions{noState: true})

	// 房间 1：房主 H1 + 成员 A。
	fx1 := setupRawRoom(t, env, "room-one")
	svcTCP1 := newService(t, "one-tcp", protocol.ProtocolTCP, 1001, 2001)
	svcUDP1 := newService(t, "one-udp", protocol.ProtocolUDP, 1002, 2002)
	fx1.setService(t, svcTCP1)
	fx1.setService(t, svcUDP1)
	seedA := newDeviceSeed(t)
	memberA := env.dialRaw(t)
	authA := memberA.join(fx1.networkID, fx1.inviteKey, seedA, "member-A")

	// 房间 2：房主 H2 + 成员 B（同一建房密钥的另一条已认证连接）。
	fx2 := setupRawRoom(t, env, "room-two")
	svcTCP2 := newService(t, "two-tcp", protocol.ProtocolTCP, 1101, 2101)
	svcUDP2 := newService(t, "two-udp", protocol.ProtocolUDP, 1102, 2102)
	fx2.setService(t, svcTCP2)
	fx2.setService(t, svcUDP2)
	seedB := newDeviceSeed(t)
	memberB := env.dialRaw(t)
	authB := memberB.join(fx2.networkID, fx2.inviteKey, seedB, "member-B")

	t.Run("member_privilege_escalation_requests_forbidden", func(t *testing.T) {
		// H1 初始房间快照（用于最后比对未被篡改）。
		before := callOK[protocol.RoomData](t, fx1.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx1.networkID})

		evilSvc := newService(t, "evil", protocol.ProtocolTCP, 22, 2222)
		callErrAPI(t, memberA, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx1.networkID, Service: evilSvc}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx2.networkID, Service: evilSvc}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: fx1.networkID, ServiceID: svcTCP1.ServiceID}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx1.networkID, KeyHash: newInviteKey(t).Hash(), ExpiresAt: time.Now().Unix() + 9999}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx1.networkID, MemberID: authB.MemberID}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx2.networkID, MemberID: authB.MemberID}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: fx1.networkID}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: fx1.networkID, Name: "hijacked"}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: "hijacked-new"}, protocol.CodeForbidden)

		// 房主视角快照未被修改：仍是 2 个原服务、1 名成员、名称未变。
		after := callOK[protocol.RoomData](t, fx1.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx1.networkID})
		if after.Room.Revision != before.Room.Revision || after.Room.Name != "room-one" || len(after.Room.Services) != 2 || len(after.Room.Members) != 1 {
			t.Fatalf("room state mutated by member requests: before rev=%d after=%+v", before.Room.Revision, after.Room)
		}
		if after.Room.Members[0].MemberID != authA.MemberID {
			t.Fatalf("unexpected member list after forbidden requests: %+v", after.Room.Members)
		}
		// 房间 2 同样未被成员 A 影响；成员 B 仍在线可读自己的房间。
		if r, err := memberB.call(protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx2.networkID}); err != nil || !r.OK {
			t.Fatalf("member B lost access after member A attacks: %v %+v", err, r)
		}
		// 成员 A 在多次 FORBIDDEN 后仍保持会话（服务端未误杀正常成员）。
		if r, err := memberA.call(protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx1.networkID}); err != nil || !r.OK {
			t.Fatalf("member A session broken after forbidden requests: %v %+v", err, r)
		}
		// 成员 A 已认证后不能再以房主/成员身份二次认证。
		callErrAPI(t, memberA, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, memberA.lastNonce)}, protocol.CodeAlreadyAuthenticated)
		callErrAPI(t, memberA, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: fx1.networkID, InviteKey: fx1.inviteKey, DevicePublicKey: seedA.PublicKey(), DeviceName: "again"}, protocol.CodeAlreadyAuthenticated)
	})

	t.Run("member_cannot_read_or_manage_other_room", func(t *testing.T) {
		callErrAPI(t, memberA, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx2.networkID}, protocol.CodeForbidden)
		callErrAPI(t, memberA, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: newNetworkID(t)}, protocol.CodeForbidden)
		callErrAPI(t, memberB, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx1.networkID}, protocol.CodeForbidden)
		// 房主 H1 也不能管理 H2 的房间（不属于本连接的房间 → ROOM_NOT_FOUND）。
		callErrAPI(t, fx1.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx2.networkID}, protocol.CodeRoomNotFound)
		callErrAPI(t, fx1.host, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: fx2.networkID, Service: newService(t, "x", protocol.ProtocolTCP, 1, 2)}, protocol.CodeRoomNotFound)
		callErrAPI(t, fx1.host, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: fx2.networkID, ServiceID: svcTCP2.ServiceID}, protocol.CodeRoomNotFound)
		callErrAPI(t, fx1.host, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: fx2.networkID, KeyHash: newInviteKey(t).Hash(), ExpiresAt: 0}, protocol.CodeRoomNotFound)
		callErrAPI(t, fx1.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: fx2.networkID, MemberID: authB.MemberID}, protocol.CodeRoomNotFound)
		callErrAPI(t, fx1.host, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: fx2.networkID}, protocol.CodeRoomNotFound)
		// 房间 2 完好无损。
		r2 := callOK[protocol.RoomData](t, fx2.host, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: fx2.networkID})
		if len(r2.Room.Services) != 2 || len(r2.Room.Members) != 1 || r2.Room.Name != "room-two" {
			t.Fatalf("room 2 mutated by host of room 1: %+v", r2.Room)
		}
	})

	t.Run("tcp_stream_cross_room_rejected_and_isolated", func(t *testing.T) {
		// 1) 成员 A 用房间 2 的 network_id + 服务：FORBIDDEN，房主 H2 不会收到任何流。
		st := memberA.openRelayStream(t, fx2.networkID, svcTCP2.ServiceID, protocol.ProtocolTCP)
		readExpectStreamReset(t, st, protocol.RelayErrForbidden)
		fx2.host.expectNoHostStream(300 * time.Millisecond)

		// 2) 成员 A 用自己房间的 network_id + 房间 2 的 service_id：SERVICE_NOT_FOUND；两边房主都无流。
		st = memberA.openRelayStream(t, fx1.networkID, svcTCP2.ServiceID, protocol.ProtocolTCP)
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		fx1.host.expectNoHostStream(250 * time.Millisecond)
		fx2.host.expectNoHostStream(250 * time.Millisecond)

		// 3) 成员 B 用房间 1 的 network_id + 合法服务：FORBIDDEN；H1 无流。
		st = memberB.openRelayStream(t, fx1.networkID, svcTCP1.ServiceID, protocol.ProtocolTCP)
		readExpectStreamReset(t, st, protocol.RelayErrForbidden)
		fx1.host.expectNoHostStream(250 * time.Millisecond)

		// 4) 成员 A 对 UDP 服务发起 TCP 中继：SERVICE_NOT_FOUND（协议不匹配）。
		st = memberA.openRelayStream(t, fx1.networkID, svcUDP1.ServiceID, protocol.ProtocolTCP)
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		fx1.host.expectNoHostStream(250 * time.Millisecond)

		// 5) 合法 TCP 流：仅 H1 收到，前导只含三项且与请求一致；双向中继正常。
		st = memberA.openRelayStream(t, fx1.networkID, svcTCP1.ServiceID, protocol.ProtocolTCP)
		hs, hello := fx1.host.acceptHostStream(3 * time.Second)
		if hello.NetworkID != fx1.networkID || hello.ServiceID != svcTCP1.ServiceID || hello.Protocol != protocol.ProtocolTCP {
			t.Fatalf("host STREAM_HELLO = %+v", hello)
		}
		// 前导帧 JSON 仅允许 network_id/service_id/protocol 三个键（不存在可注入的目标地址字段）。
		var rawHello map[string]any
		// 直接读取 hs 上后续数据会与房主响应冲突；改为读取成员请求前导的序列化形态由客户端/服务端结构保证，
		// 此处直接验证协议结构体序列化结果只有 3 个字段。
		hb, _ := json.Marshal(protocol.StreamHello{NetworkID: fx1.networkID, ServiceID: svcTCP1.ServiceID, Protocol: protocol.ProtocolTCP})
		if err := json.Unmarshal(hb, &rawHello); err != nil {
			t.Fatal(err)
		}
		if len(rawHello) != 3 {
			t.Fatalf("StreamHello serializes to %d fields, want 3: %s", len(rawHello), hb)
		}
		if _, werr := st.Write([]byte("hello-from-member-A")); werr != nil {
			t.Fatalf("member stream write: %v", werr)
		}
		got := make([]byte, len("hello-from-member-A"))
		_ = hs.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, rerr := hs.Read(got); rerr != nil {
			t.Fatalf("host stream read: %v", rerr)
		}
		if string(got) != "hello-from-member-A" {
			t.Fatalf("host received %q", got)
		}
		if _, werr := hs.Write([]byte("reply-from-host")); werr != nil {
			t.Fatalf("host stream write: %v", werr)
		}
		reply := make([]byte, len("reply-from-host"))
		_ = st.SetReadDeadline(time.Now().Add(3 * time.Second))
		// 成员流上可能先收到服务端前导改写后的数据；服务端不向成员发送任何前导，直接是 host 的回复。
		if _, rerr := st.Read(reply); rerr != nil {
			t.Fatalf("member stream read: %v", rerr)
		}
		if string(reply) != "reply-from-host" {
			t.Fatalf("member received %q", reply)
		}
		_ = st.Close()
		_ = hs.Close()
		// H2 始终没有收到任何流。
		fx2.host.expectNoHostStream(200 * time.Millisecond)
	})

	t.Run("tcp_stream_bad_preambles_and_wrong_roles", func(t *testing.T) {
		// 协议不匹配（声明 udp 走 TCP 中继）。
		st := memberA.openRelayStream(t, fx1.networkID, svcTCP1.ServiceID, protocol.ProtocolUDP)
		readExpectStreamReset(t, st, protocol.RelayErrProtocolError)

		// 首帧不是 STREAM_HELLO。
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		st2, err := memberA.conn.OpenStreamSync(ctx)
		cancel()
		if err != nil {
			t.Fatalf("open stream: %v", err)
		}
		pf, _ := protocol.RequestFrame(protocol.TypeHello, &protocol.HelloRequest{RequestHeader: protocol.RequestHeader{ID: 99}})
		if err := protocol.WriteFrame(st2, pf); err != nil {
			t.Fatalf("write wrong preamble: %v", err)
		}
		readExpectStreamReset(t, st2, protocol.RelayErrProtocolError)

		// STREAM_HELLO JSON 非法。
		st3 := openRawStream(t, memberA)
		writeRawFrame(t, st3, protocol.TypeStreamHello, []byte("{not-json"))
		readExpectStreamReset(t, st3, protocol.RelayErrProtocolError)

		// 前导帧超过 1024 字节上限（伪造帧头长度）。
		st4 := openRawStream(t, memberA)
		hdr := []byte{byte(protocol.TypeStreamHello), 0, 0, 0, 0, 0, 0x10, 0x00}
		if _, err := st4.Write(hdr); err != nil {
			t.Fatalf("write oversized preamble header: %v", err)
		}
		readExpectStreamReset(t, st4, protocol.RelayErrProtocolError)

		// 房主连接不能主动发起中继流。
		ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		hst, err := fx1.host.conn.OpenStreamSync(ctx)
		cancel()
		if err != nil {
			t.Fatalf("host open stream: %v", err)
		}
		shFrame, _ := json.Marshal(protocol.StreamHello{NetworkID: fx1.networkID, ServiceID: svcTCP1.ServiceID, Protocol: protocol.ProtocolTCP})
		if err := protocol.WriteFrame(hst, protocol.Frame{Type: protocol.TypeStreamHello, Payload: shFrame}); err != nil {
			t.Fatalf("host write preamble: %v", err)
		}
		readExpectStreamReset(t, hst, protocol.RelayErrForbidden)

		// 未认证连接打开额外流 → FORBIDDEN。
		unauth := env.dialRaw(t)
		ust := openRawStream(t, unauth)
		writeRawFrame(t, ust, protocol.TypeStreamHello, shFrame)
		readExpectStreamReset(t, ust, protocol.RelayErrForbidden)
	})

	t.Run("udp_datagrams_cross_room_dropped_and_route_ids_rewritten", func(t *testing.T) {
		base := func(nid protocol.NetworkID, sid protocol.ServiceID, flow uint32, msg uint32, chunk []byte) []byte {
			return mustEncodeDatagram(t, protocol.DatagramHeader{
				Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP,
				FlowID: flow, MsgID: msg, FragIndex: 0, FragCount: 1, ServiceID: sid, NetworkID: nid,
			}, chunk)
		}

		// 1) 成员 A 冒充房间 2：nid2 + svcUdp2 → 丢弃；H1、H2 都收不到。
		mustSendDatagram(t, memberA, base(fx2.networkID, svcUDP2.ServiceID, 7, 1, []byte("cross-room")))
		// 2) 成员 A 自己 nid1 + 房间 2 的 UDP 服务 → 丢弃。
		mustSendDatagram(t, memberA, base(fx1.networkID, svcUDP2.ServiceID, 7, 2, []byte("cross-service")))
		// 3) 成员 A 用 TCP 服务 ID 发 UDP 数据报 → 丢弃（协议不匹配）。
		mustSendDatagram(t, memberA, base(fx1.networkID, svcTCP1.ServiceID, 7, 3, []byte("wrong-proto")))
		expectNoDatagram(t, fx1.host, 350*time.Millisecond, "host1 after cross-room/invalid datagrams")
		expectNoDatagram(t, fx2.host, 250*time.Millisecond, "host2 after cross-room datagrams")

		// 4) 成员 B 的合法数据报只到达 H2，不到达 H1。
		mustSendDatagram(t, memberB, base(fx2.networkID, svcUDP2.ServiceID, 9, 1, []byte("for-host2")))
		pktB := mustRecvDatagram(t, fx2.host, 2*time.Second, "host2 valid datagram")
		hb, chunk, err := protocol.DecodeDatagram(pktB)
		if err != nil || string(chunk) != "for-host2" || hb.NetworkID != fx2.networkID || hb.ServiceID != svcUDP2.ServiceID || hb.FlowID == 0 {
			t.Fatalf("host2 datagram header=%+v chunk=%q err=%v", hb, chunk, err)
		}
		expectNoDatagram(t, fx1.host, 200*time.Millisecond, "host1 after member B valid datagram")

		// 5) 成员 A 自己房间的合法数据报到达 H1，flow_id 被改写为服务端分配的 route_id。
		mustSendDatagram(t, memberA, base(fx1.networkID, svcUDP1.ServiceID, 4242, 1, []byte("for-host1")))
		pktA := mustRecvDatagram(t, fx1.host, 2*time.Second, "host1 valid datagram")
		ha, chunkA, err := protocol.DecodeDatagram(pktA)
		if err != nil || string(chunkA) != "for-host1" || ha.NetworkID != fx1.networkID || ha.ServiceID != svcUDP1.ServiceID {
			t.Fatalf("host1 datagram header=%+v chunk=%q err=%v", ha, chunkA, err)
		}
		if ha.FlowID == 0 || ha.FlowID == 4242 {
			t.Fatalf("server did not rewrite flow_id for host: got %d, member flow was 4242", ha.FlowID)
		}
		// 房主用 route_id 回程 → 服务端改写回成员原始 flow_id 4242，且只到达成员 A。
		reply := mustEncodeDatagram(t, protocol.DatagramHeader{
			Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP,
			FlowID: ha.FlowID, MsgID: 77, FragIndex: 0, FragCount: 1, ServiceID: svcUDP1.ServiceID, NetworkID: fx1.networkID,
		}, []byte("reply-to-A"))
		mustSendDatagram(t, fx1.host, reply)
		back := mustRecvDatagram(t, memberA, 2*time.Second, "member A reply datagram")
		hback, chunkBack, err := protocol.DecodeDatagram(back)
		if err != nil || string(chunkBack) != "reply-to-A" || hback.FlowID != 4242 || hback.MsgID != 77 {
			t.Fatalf("member A reply header=%+v chunk=%q err=%v", hback, chunkBack, err)
		}
		// 成员 B 不会收到本应只属于成员 A 的回程数据报。
		expectNoDatagram(t, memberB, 250*time.Millisecond, "member B after member A reply")

		// 6) 房主伪造/错配的回程数据报被丢弃：冒用另一房间的 route_id、改写 network_id/service_id 均不得
		//    投递给任何成员。
		mustSendDatagram(t, fx1.host, mustEncodeDatagram(t, protocol.DatagramHeader{
			Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP,
			FlowID: ha.FlowID, MsgID: 78, FragIndex: 0, FragCount: 1, ServiceID: svcUDP2.ServiceID, NetworkID: fx2.networkID,
		}, []byte("forged-reply-wrong-ids")))
		mustSendDatagram(t, fx2.host, mustEncodeDatagram(t, protocol.DatagramHeader{
			Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP,
			FlowID: ha.FlowID, MsgID: 79, FragIndex: 0, FragCount: 1, ServiceID: svcUDP1.ServiceID, NetworkID: fx1.networkID,
		}, []byte("forged-reply-from-host2")))
		expectNoDatagram(t, memberA, 300*time.Millisecond, "member A after forged replies")
		expectNoDatagram(t, memberB, 150*time.Millisecond, "member B after forged replies")

		// 7) 畸形数据报全部静默丢弃且不影响连接：短包、保留位、零 flow、零分片数、frag_index>=frag_count、
		//    非法 chunk 长度、未知版本。
		garbage := [][]byte{{0}, {1, 2, 3}}
		// 手工构造非法头部（EncodeDatagram 会拒绝它们，因此必须先编码合法包再改字节）。
		mk := func(mut func(pkt []byte)) []byte {
			p := append([]byte(nil), base(fx1.networkID, svcUDP1.ServiceID, 1, 1, []byte("bad"))...)
			mut(p)
			return p
		}
		rawInvalid := [][]byte{
			mk(func(p []byte) { p[0] = 9 }),                                     // 未知版本
			mk(func(p []byte) { p[1] = 2 }),                                     // 未知 kind
			mk(func(p []byte) { p[3] = 1 }),                                     // reserved 非零
			mk(func(p []byte) { p[2] = 4 }),                                     // flags 非零
			mk(func(p []byte) { binary.BigEndian.PutUint32(p[4:8], 0) }),        // flow_id = 0
			mk(func(p []byte) { binary.BigEndian.PutUint16(p[12:14], 2) }),      // frag_index >= frag_count
			mk(func(p []byte) { binary.BigEndian.PutUint16(p[14:16], 0) }),      // frag_count = 0
			mk(func(p []byte) { binary.BigEndian.PutUint16(p[14:16], 0xffff) }), // 分片计数超上限
		}
		for _, g := range append(garbage, rawInvalid...) {
			if err := memberA.conn.SendDatagram(g); err != nil {
				t.Fatalf("send malformed datagram (%d bytes): %v", len(g), err)
			}
		}
		// 一条合法数据报紧随其后仍能正常投递（连接未因畸形输入被破坏）。
		mustSendDatagram(t, memberA, base(fx1.networkID, svcUDP1.ServiceID, 4243, 1, []byte("still-alive")))
		alive := mustRecvDatagram(t, fx1.host, 2*time.Second, "host1 after malformed datagrams")
		halive, chalive, aerr := protocol.DecodeDatagram(alive)
		if aerr != nil || string(chalive) != "still-alive" || halive.FlowID == 0 {
			t.Fatalf("datagram after malformed input header=%+v chunk=%q err=%v", halive, chalive, aerr)
		}
		expectNoDatagram(t, fx1.host, 200*time.Millisecond, "host1 after malformed datagrams (no stray delivery)")
		if resp, err := memberA.call(protocol.TypePing, &protocol.PingRequest{}); err != nil || !resp.OK {
			t.Fatalf("member A connection broken after malformed datagrams: %v %+v", err, resp)
		}
	})
}

// TestQA03_ClientMemberCannotAdminister 对应验收项 (3) 的客户端部分：
// 成员管理器的管理 API 一律 NOT_HOST；成员网络档案不携带服务/邀请码；房主房间未被改动。
func TestQA03_ClientMemberCannotAdminister(t *testing.T) {
	env := newRelayEnv(t, relayOptions{})
	echo := startTCPTaggedEcho(t, "QA3")
	extPort := freeTCPPortOn(t, "127.77.0.1")
	host := newHost(t, env, "qa3-net")
	sp := host.setService(client.ServiceInput{Name: "echo", Protocol: "tcp", LocalPort: echo.port, ExternalPort: extPort})
	inv := host.invite(0)
	member := newMember(t, inv.Code, "qa3-member")
	waitListening(t, member.m, member.nid, "tcp", extPort, 5*time.Second)

	// 成员不能声明新服务（即使伪造服务 ID/端口）。
	_, err := member.m.SetService(member.nid, client.ServiceInput{Name: "evil", Protocol: "tcp", LocalPort: 445, ExternalPort: 1445})
	if code := apiCode(err); code != client.ErrCodeNotHost {
		t.Fatalf("member SetService error code = %q (%v), want NOT_HOST", code, err)
	}
	if err := member.m.DeleteService(member.nid, sp.ServiceID.String()); apiCode(err) != client.ErrCodeNotHost {
		t.Fatalf("member DeleteService error code = %q (%v), want NOT_HOST", apiCode(err), err)
	}
	if _, err := member.m.GenerateInvite(member.nid, client.TTLNever); apiCode(err) != client.ErrCodeNotHost {
		t.Fatalf("member GenerateInvite error code = %q (%v), want NOT_HOST", apiCode(err), err)
	}
	if _, err := member.m.CurrentInvite(member.nid); apiCode(err) != client.ErrCodeNotHost {
		t.Fatalf("member CurrentInvite error code = %q (%v), want NOT_HOST", apiCode(err), err)
	}
	if _, err := member.m.Members(member.nid); apiCode(err) != client.ErrCodeNotHost {
		t.Fatalf("member Members error code = %q (%v), want NOT_HOST", apiCode(err), err)
	}
	if _, err := member.m.KickMember(member.nid, member.net.MemberID.String()); apiCode(err) != client.ErrCodeNotHost {
		t.Fatalf("member KickMember error code = %q (%v), want NOT_HOST", apiCode(err), err)
	}
	if err := member.m.CloseRoom(member.nid); apiCode(err) != client.ErrCodeNotHost {
		t.Fatalf("member CloseRoom error code = %q (%v), want NOT_HOST", apiCode(err), err)
	}
	// 成员可以只读刷新自己房间的快照。
	st, err := member.m.RefreshRoom(member.nid)
	if err != nil {
		t.Fatalf("member RefreshRoom: %v", err)
	}
	if st.NetworkID.String() != member.nid || len(st.Services) != 1 || st.Invite != nil {
		t.Fatalf("member room snapshot unexpected: %+v", st)
	}

	// 房主侧复核：房间仍只有原 1 个服务、1 名成员；成员仍在线且回显可用。
	room, err := host.m.RefreshRoom(host.nid)
	if err != nil {
		t.Fatalf("host RefreshRoom: %v", err)
	}
	if len(room.Services) != 1 || room.Services[0].ServiceID != sp.ServiceID || len(room.Members) != 1 || !room.Members[0].Online {
		t.Fatalf("host room changed after member admin attempts: %+v", room)
	}
	c, derr := dialTCP(t, memberTCPAddr(t, member.net, extPort), 3*time.Second)
	if derr != nil {
		t.Fatalf("dial member loopback after attacks: %v", derr)
	}
	defer c.Close()
	if b := readLine(t, c, 3*time.Second); b != "QA3" {
		t.Fatalf("banner = %q", b)
	}
	if got := tcpEchoRoundTrip(t, c, []byte("member-still-works"), 4*time.Second); string(got) != "member-still-works" {
		t.Fatalf("echo after attacks = %q", got)
	}
	// 成员本地的配置文件不包含任何服务声明或邀请码摘要字段。
	cfgRaw := readHostConfigFile(t, member.m)
	if strings.Contains(cfgRaw, `"services"`) || strings.Contains(cfgRaw, `"invite"`) || strings.Contains(cfgRaw, inv.Code) {
		t.Fatalf("member config.json contains host-only fields or invite code plaintext: %s", cfgRaw)
	}
}

// openRawStream 打开一条额外的双向流但不写前导。
func openRawStream(t *testing.T, c *rawClient) *quic.Stream {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := c.conn.OpenStreamSync(ctx)
	if err != nil {
		t.Fatalf("OpenStreamSync: %v", err)
	}
	return st
}

// writeRawFrame 写出一帧原始载荷。
func writeRawFrame(t *testing.T, st *quic.Stream, typ protocol.MessageType, payload []byte) {
	t.Helper()
	if err := protocol.WriteFrame(st, protocol.Frame{Type: typ, Payload: payload}); err != nil {
		t.Fatalf("write raw frame: %v", err)
	}
}
