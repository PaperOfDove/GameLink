package server

import (
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

func TestHelloAndPing(t *testing.T) {
	env := newTestEnv(t, nil)
	c1 := env.dial(t)
	sh1 := c1.hello()
	if sh1.Protocol != protocol.ProtocolVersion {
		t.Fatalf("protocol = %d, want %d", sh1.Protocol, protocol.ProtocolVersion)
	}
	if sh1.Nonce.IsZero() {
		t.Fatal("server nonce is zero")
	}
	if sh1.ServerTime != env.clock.Now().Unix() {
		t.Fatalf("server_time = %d, want %d", sh1.ServerTime, env.clock.Now().Unix())
	}
	if sh1.ServerName != "game-link-test" {
		t.Fatalf("server_name = %q", sh1.ServerName)
	}
	if sh1.Limits != env.srv.limits {
		t.Fatalf("advertised limits differ: %+v vs %+v", sh1.Limits, env.srv.limits)
	}

	// 认证前的 PING 允许，且时间来自服务端时钟。
	p1 := callOK[protocol.PingData](t, c1, protocol.TypePing, &protocol.PingRequest{ClientTime: 123})
	if p1.ServerTime != env.clock.Now().Unix() {
		t.Fatalf("ping server_time = %d", p1.ServerTime)
	}
	env.clock.Advance(42 * time.Second)
	p2 := callOK[protocol.PingData](t, c1, protocol.TypePing, &protocol.PingRequest{})
	if p2.ServerTime != p1.ServerTime+42 {
		t.Fatalf("ping after clock advance = %d, want %d", p2.ServerTime, p1.ServerTime+42)
	}

	// 每条连接获得不同的随机 nonce。
	c2 := env.dial(t)
	sh2 := c2.hello()
	if sh2.Nonce == sh1.Nonce {
		t.Fatal("two connections received the same nonce")
	}
	if sh2.Nonce.IsZero() {
		t.Fatal("zero nonce")
	}
}

func TestProtocolViolationsCloseConnection(t *testing.T) {
	t.Run("first_frame_not_hello", func(t *testing.T) {
		env := newTestEnv(t, nil)
		// 首帧是响应类型（0x9F）而不是 HELLO：协议违规。
		c := env.dial(t)
		if err := c.sendFrame(protocol.ErrorFrame(protocol.TypePing, 1, "X", "Y")); err != nil {
			t.Fatalf("send response frame: %v", err)
		}
		c.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
		// 直接发请求帧类型的 PING（而不是响应）：首帧非 HELLO。
		c2 := env.dial(t)
		f, _ := protocol.RequestFrame(protocol.TypePing, &protocol.PingRequest{RequestHeader: protocol.RequestHeader{ID: 1}})
		if err := c2.sendFrame(f); err != nil {
			t.Fatalf("send PING: %v", err)
		}
		c2.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
	})

	t.Run("duplicate_hello", func(t *testing.T) {
		env := newTestEnv(t, nil)
		c := env.dial(t)
		c.hello()
		if _, err := c.call(protocol.TypeHello, &protocol.HelloRequest{}); err == nil {
			t.Fatal("duplicate HELLO unexpectedly got a response")
		}
		c.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
	})

	t.Run("non_request_frame_types", func(t *testing.T) {
		for _, typ := range []protocol.MessageType{
			protocol.TypeEventRoomState, protocol.TypeEventKicked, protocol.TypeEventRoomClosed, protocol.TypeEventGoingAway,
			protocol.TypeStreamHello, protocol.TypeHello.ResponseType(), protocol.MessageType(0x00), protocol.MessageType(0xFF),
		} {
			env := newTestEnv(t, nil)
			c := env.dial(t)
			c.hello()
			if err := c.sendFrame(protocol.Frame{Type: typ, Payload: []byte(`{}`)}); err != nil {
				t.Fatalf("send frame: %v", err)
			}
			c.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
		}
	})

	t.Run("nonzero_flags_or_reserved", func(t *testing.T) {
		for _, hdr := range [][2]byte{{1, 0}, {0, 1}} {
			env := newTestEnv(t, nil)
			c := env.dial(t)
			c.hello()
			payload := []byte(`{"id":2}`)
			raw := make([]byte, 8+len(payload))
			raw[0] = byte(protocol.TypePing)
			raw[1] = hdr[0]
			binary.BigEndian.PutUint16(raw[2:4], uint16(hdr[1]))
			binary.BigEndian.PutUint32(raw[4:8], uint32(len(payload)))
			copy(raw[8:], payload)
			if err := c.writeBytes(raw); err != nil {
				t.Fatalf("write raw: %v", err)
			}
			c.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
		}
	})

	t.Run("preauth_oversized_frame", func(t *testing.T) {
		env := newTestEnv(t, nil)
		c := env.dial(t)
		c.hello()
		raw := make([]byte, 8)
		raw[0] = byte(protocol.TypePing)
		binary.BigEndian.PutUint32(raw[4:8], protocol.MaxPreAuthPayload+1)
		if err := c.writeBytes(raw); err != nil {
			t.Fatalf("write raw: %v", err)
		}
		c.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
	})

	t.Run("postauth_oversized_frame", func(t *testing.T) {
		env := newTestEnv(t, nil)
		c := env.dial(t)
		sh := c.hello()
		loginAfterHello(t, c, env, sh.Nonce)
		raw := make([]byte, 8)
		raw[0] = byte(protocol.TypePing)
		binary.BigEndian.PutUint32(raw[4:8], uint32(env.srv.limits.MaxControlPayload)+1)
		if err := c.writeBytes(raw); err != nil {
			t.Fatalf("write raw: %v", err)
		}
		c.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
	})
}

func TestHostAuth(t *testing.T) {
	env := newTestEnv(t, nil)

	t.Run("wrong_key_then_closed", func(t *testing.T) {
		_, otherPriv, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		c := env.dial(t)
		sh := c.hello()
		resp, err := c.call(protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(otherPriv, sh.Nonce)})
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeUnauthorized {
			t.Fatalf("want UNAUTHORIZED, got %+v", resp)
		}
		c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("zero_signature", func(t *testing.T) {
		c := env.dial(t)
		c.hello()
		callErr(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{}, protocol.CodeUnauthorized)
		c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("wrong_nonce_signature", func(t *testing.T) {
		c := env.dial(t)
		sh := c.hello()
		other := sh.Nonce
		other[0] ^= 0xff
		callErr(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, other)}, protocol.CodeUnauthorized)
		c.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)
	})

	t.Run("malformed_signature_is_bad_request_and_conn_stays", func(t *testing.T) {
		c := env.dial(t)
		sh := c.hello()
		f, _ := protocol.RequestFrame(protocol.TypeHostAuth, map[string]any{"id": 77, "signature": "zz"})
		resp, err := c.callFrameWithID(protocol.TypeHostAuth, 77, f)
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest || resp.ID != 77 {
			t.Fatalf("want BAD_REQUEST id=77, got %+v", resp)
		}
		// 连接未关闭：同一 nonce 下仍可用正确签名认证。
		data := loginAfterHello(t, c, env, sh.Nonce)
		if data.HostKeyID != protocol.HostKeyID(env.hostPub) {
			t.Fatalf("host_key_id = %q", data.HostKeyID)
		}
	})

	t.Run("success_and_already_authenticated", func(t *testing.T) {
		c := env.dial(t)
		sh := c.hello()
		data := loginAfterHello(t, c, env, sh.Nonce)
		if data.HostKeyID != protocol.HostKeyID(env.hostPub) {
			t.Fatalf("host_key_id = %q, want %q", data.HostKeyID, protocol.HostKeyID(env.hostPub))
		}
		if data.ServerTime != env.clock.Now().Unix() {
			t.Fatalf("server_time = %d", data.ServerTime)
		}
		// 再次认证 → ALREADY_AUTHENTICATED，角色保持为 host。
		callErr(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, sh.Nonce)}, protocol.CodeAlreadyAuthenticated)
		netID := newNetworkID(t)
		st := openRoom(t, c, netID, "still-host")
		if st.Name != "still-host" {
			t.Fatalf("role lost after ALREADY_AUTHENTICATED: %+v", st)
		}
		// 已认证后再次 MEMBER_JOIN → ALREADY_AUTHENTICATED。
		key, _ := protocol.NewInviteKey()
		callErr(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{
			NetworkID: netID, InviteKey: key, DevicePublicKey: protocol.PublicKey{1}, DeviceName: "x",
		}, protocol.CodeAlreadyAuthenticated)
	})
}

func TestAuthTimeout(t *testing.T) {
	env := newTestEnvOpts(t, nil, func(o *Options) { o.AuthTimeout = 200 * time.Millisecond })

	// 1) 已 HELLO 但未认证：超时以 ConnErrAuthFailed 关闭。
	c1 := env.dial(t)
	c1.hello()
	c1.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 2) 连控制流都不打开：同样超时关闭。
	c2 := env.dial(t)
	_ = c2
	c2.waitClosed(protocol.ConnErrAuthFailed, 3*time.Second)

	// 3) 在超时前完成认证：连接保持可用。
	c3 := env.dial(t)
	sh := c3.hello()
	loginAfterHello(t, c3, env, sh.Nonce)
	time.Sleep(350 * time.Millisecond)
	if p := callOK[protocol.PingData](t, c3, protocol.TypePing, &protocol.PingRequest{}); p.ServerTime == 0 {
		t.Fatal("ping failed after auth")
	}
}

func TestUnknownAndMalformedRequests(t *testing.T) {
	env := newTestEnv(t, nil)

	t.Run("unknown_request_type", func(t *testing.T) {
		c := env.dial(t)
		c.hello()
		payload, _ := json.Marshal(map[string]any{"id": 42, "whatever": true})
		resp, err := c.callFrameWithID(protocol.MessageType(0x20), 42, protocol.Frame{Type: 0x20, Payload: payload})
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeUnsupportedMessage || resp.ID != 42 {
			t.Fatalf("want UNSUPPORTED_MESSAGE id=42, got %+v", resp)
		}
		// 连接保持可用。
		callOK[protocol.PingData](t, c, protocol.TypePing, &protocol.PingRequest{})
	})

	t.Run("malformed_json_id_zero_and_third_closes", func(t *testing.T) {
		c := env.dial(t)
		c.hello()
		// 第 1 次：非法 JSON → BAD_REQUEST，id=0。
		resp, err := c.callFrameWithID(protocol.TypeRoomOpen, 0, protocol.Frame{Type: protocol.TypeRoomOpen, Payload: []byte("{not json")})
		if err != nil {
			t.Fatalf("call 1: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest || resp.ID != 0 {
			t.Fatalf("want BAD_REQUEST id=0, got %+v", resp)
		}
		// 第 2 次：id == 0 → BAD_REQUEST，回显 id=0。
		resp, err = c.callFrameWithID(protocol.TypeRoomOpen, 0, protocol.Frame{Type: protocol.TypeRoomOpen, Payload: []byte(`{"id":0,"network_id":"zz"}`)})
		if err != nil {
			t.Fatalf("call 2: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest || resp.ID != 0 {
			t.Fatalf("want BAD_REQUEST id=0, got %+v", resp)
		}
		// 第 3 次：JSON 字段类型错误 → BAD_REQUEST，随后以 ConnErrProtocolError 关闭。
		resp, err = c.callFrameWithID(protocol.TypePing, 12, protocol.Frame{Type: protocol.TypePing, Payload: []byte(`{"id":12,"client_time":"not-a-number"}`)})
		if err != nil {
			t.Fatalf("call 3: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest || resp.ID != 12 {
			t.Fatalf("want BAD_REQUEST id=12, got %+v", resp)
		}
		c.waitClosed(protocol.ConnErrProtocolError, 3*time.Second)
	})

	t.Run("invalid_hex_and_semantic_bad_request", func(t *testing.T) {
		c := env.dial(t)
		sh := c.hello()
		loginAfterHello(t, c, env, sh.Nonce)
		// 非法十六进制 → BAD_REQUEST（不关闭连接）。
		f, _ := protocol.RequestFrame(protocol.TypeRoomOpen, map[string]any{"id": 5, "network_id": "xyz", "name": "ok"})
		resp, err := c.callFrameWithID(protocol.TypeRoomOpen, 5, f)
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest || resp.ID != 5 {
			t.Fatalf("want BAD_REQUEST id=5, got %+v", resp)
		}
		// 语义校验失败（零 network_id、非法名称）→ BAD_REQUEST，也不计入畸形请求关闭。
		callErr(t, c, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{Name: "valid"}, protocol.CodeBadRequest)
		callErr(t, c, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: "   "}, protocol.CodeBadRequest)
		callErr(t, c, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: newNetworkID(t), Name: "bad\nname"}, protocol.CodeBadRequest)
		callOK[protocol.PingData](t, c, protocol.TypePing, &protocol.PingRequest{})
	})
}

func TestUnauthenticatedRequests(t *testing.T) {
	env := newTestEnv(t, nil)
	c := env.dial(t)
	c.hello()
	netID := newNetworkID(t)
	key, _ := protocol.NewInviteKey()

	// HELLO 之后、认证之前：管理请求 → NOT_AUTHENTICATED；PING 仍允许。
	callErr(t, c, protocol.TypeRoomOpen, &protocol.RoomOpenRequest{NetworkID: netID, Name: "x"}, protocol.CodeNotAuthenticated)
	callErr(t, c, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: netID}, protocol.CodeNotAuthenticated)
	callErr(t, c, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: netID}, protocol.CodeNotAuthenticated)
	callErr(t, c, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: newService(t, "s", "tcp", 1, 1)}, protocol.CodeNotAuthenticated)
	callErr(t, c, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: netID, ServiceID: protocol.ServiceID{1}}, protocol.CodeNotAuthenticated)
	callErr(t, c, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: netID, KeyHash: key.Hash()}, protocol.CodeNotAuthenticated)
	callErr(t, c, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: protocol.MemberID{1}}, protocol.CodeNotAuthenticated)
	callOK[protocol.PingData](t, c, protocol.TypePing, &protocol.PingRequest{})
}

func TestUnauthenticatedHostRequestsBeforeRoomOpen(t *testing.T) {
	env := newTestEnv(t, nil)
	c := env.dial(t)
	sh := c.hello()
	loginAfterHello(t, c, env, sh.Nonce)
	netID := newNetworkID(t)
	key, _ := protocol.NewInviteKey()
	callErr(t, c, protocol.TypeRoomClose, &protocol.RoomCloseRequest{NetworkID: netID}, protocol.CodeRoomNotFound)
	callErr(t, c, protocol.TypeRoomGet, &protocol.RoomGetRequest{NetworkID: netID}, protocol.CodeRoomNotFound)
	callErr(t, c, protocol.TypeServiceSet, &protocol.ServiceSetRequest{NetworkID: netID, Service: newService(t, "s", "tcp", 1, 1)}, protocol.CodeRoomNotFound)
	callErr(t, c, protocol.TypeServiceDelete, &protocol.ServiceDeleteRequest{NetworkID: netID, ServiceID: protocol.ServiceID{1}}, protocol.CodeRoomNotFound)
	callErr(t, c, protocol.TypeInviteSet, &protocol.InviteSetRequest{NetworkID: netID, KeyHash: key.Hash()}, protocol.CodeRoomNotFound)
	callErr(t, c, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: netID, MemberID: protocol.MemberID{1}}, protocol.CodeRoomNotFound)
}
