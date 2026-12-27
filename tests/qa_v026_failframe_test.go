package tests

// v0.2.6 LN-R025-02 独立 QA 黑盒回归（仅改 tests/，不修改产品/部署/desktop/docs）：
//
// 背景：v0.2.5 的 QA 服务端夹具把 FlushDelay 压到 5ms；旧服务端在权威失败响应（MEMBER_JOIN 的
// INVITE_INVALID/DEVICE_BANNED/FINGERPRINT_IN_USE、HOST_AUTH/MEMBER_RESUME 的 UNAUTHORIZED、HELLO 的
// UNSUPPORTED_VERSION 等）写出后只等固定 FlushDelay 就 CloseWithError，高负载下未发出的失败 STREAM 帧随
// sendQueue 一起被丢弃，对端只拿到关闭码（如 0x1002）而退化成通用 UNAUTHORIZED（LN-R025-02）。
//
// v0.2.6 服务端加固后：权威失败响应帧写出后保持连接等待对端确认（真实 client 读完错误响应即关闭）或
// DefaultFailCloseGrace 到期，期间 QUIC 正常重传；关闭 reason 追加 `; code=<API错误码>` 作旧客户端兜底。
// 本文件只经公开协议帧 / client.Manager 公开 API 与真实进程内 server 验证：
//   1. QA 共享夹具使用生产默认时序（DefaultFlushDelay=75ms、DefaultFailCloseGrace=1s），不再覆盖短 flush；
//   2. 权威失败响应帧在首次尝试即带正确 API 错误码送达，关闭码不变且 reason 带兜底后缀（原始协议，无客户端兜底）；
//   3. 并发/高负载下大量权威失败请求（原始协议 12 worker × 2 轮 × 4 类 + 真实 client 12 worker × 2 轮 × 3 类）
//      仍逐次交付权威错误码，失败导入不创建本地档案；
//   4. 慢读对端（150–400ms 不读取控制流，远超 75ms 事件冲刷窗口）仍先读到失败响应帧，随后才收到有界关闭；
//   5. 显式最短事件冲刷环境（FlushDelay<0，仅此专项回归覆盖，共享夹具不覆盖）下失败帧仍交付，证明其不依赖 FlushDelay。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

// qa14WaitServerFailClose 等待对端观察到服务端以权威失败码关闭 QUIC 连接，并核对关闭 reason 的兜底后缀。
// 仅用于“对端读到失败响应后保持静默、等待服务端有界宽限到期关闭”的黑盒断言。
func qa14WaitServerFailClose(t *testing.T, conn *quic.Conn, want protocol.ConnErrorCode, wantSuffix string, timeout time.Duration) {
	t.Helper()
	select {
	case <-conn.Context().Done():
	case <-time.After(timeout):
		t.Fatalf("timeout waiting for server fail-close 0x%X (%s)", uint64(want), protocol.ConnErrorText(want))
	}
	cause := context.Cause(conn.Context())
	var ae *quic.ApplicationError
	if !errors.As(cause, &ae) {
		t.Fatalf("connection closed without application error (want 0x%X %s): %v", uint64(want), protocol.ConnErrorText(want), cause)
	}
	if quic.ApplicationErrorCode(want) != ae.ErrorCode {
		t.Fatalf("fail-close code = 0x%X (%s: %s), want 0x%X (%s)", uint64(ae.ErrorCode), protocol.ConnErrorText(protocol.ConnErrorCode(ae.ErrorCode)), ae.ErrorMessage, uint64(want), protocol.ConnErrorText(want))
	}
	if wantSuffix != "" && !strings.HasSuffix(ae.ErrorMessage, wantSuffix) {
		t.Fatalf("fail-close reason = %q, want suffix %q (authoritative API code fallback)", ae.ErrorMessage, wantSuffix)
	}
}

// TestQA14_V026ServerFailCloseFixtureDefaults 核对 QA 夹具已恢复生产默认时序：
//   - 公开常量 DefaultFlushDelay=75ms、DefaultFailCloseGrace=1s 未被产品侧改动；
//   - 共享 newQAEnv 下，原始对端读到 HOST_AUTH 的 UNAUTHORIZED 失败响应后保持静默不主动关闭，
//     服务端不会在旧夹具 5ms/75ms 事件冲刷窗口后立刻关闭，而是等待默认有界宽限（约 1s）后才关闭，
//     关闭码为 ConnErrAuthFailed，reason 追加 `; code=UNAUTHORIZED`。
func TestQA14_V026ServerFailCloseFixtureDefaults(t *testing.T) {
	if server.DefaultFlushDelay != 75*time.Millisecond {
		t.Fatalf("server.DefaultFlushDelay = %v, want 75ms", server.DefaultFlushDelay)
	}
	if server.DefaultFailCloseGrace != time.Second {
		t.Fatalf("server.DefaultFailCloseGrace = %v, want 1s", server.DefaultFailCloseGrace)
	}
	env := newQAEnv(t, nil)
	raw := env.dialRaw(t)
	raw.hello()
	resp, err := raw.call(protocol.TypeHostAuth, &protocol.HostAuthRequest{})
	if err != nil {
		t.Fatalf("HOST_AUTH with zero signature call: %v", err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeUnauthorized {
		t.Fatalf("HOST_AUTH response = %+v, want UNAUTHORIZED failure frame", resp)
	}
	start := time.Now()
	qa14WaitServerFailClose(t, raw.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeUnauthorized, 5*time.Second)
	elapsed := time.Since(start)
	// 旧夹具 5ms/默认事件冲刷 75ms 后即关闭时，对端读完失败帧后的剩余关闭等待接近 0；这里必须显著更久。
	if elapsed < server.DefaultFailCloseGrace/4 {
		t.Fatalf("server closed silent failure peer %v after failure frame; shared QA fixture must use production DefaultFailCloseGrace=%v, not a short flush", elapsed, server.DefaultFailCloseGrace)
	}
	t.Logf("shared QA fixture: silent peer closed by server after %v (DefaultFailCloseGrace=%v, DefaultFlushDelay=%v)", elapsed, server.DefaultFailCloseGrace, server.DefaultFlushDelay)
}

// TestQA14_V026RawAuthoritativeFailureWireContract 用完全独立于 client 兜底解析的原始协议对端逐项验证：
// 权威失败响应帧（错误码在帧内）先送达，随后服务端才以既有权威关闭码关闭；关闭 reason 末尾带 `; code=<API错误码>`。
// 各子用例并行且对端读完响应后保持静默（不主动关闭），由服务端有界宽限到期关闭。
func TestQA14_V026RawAuthoritativeFailureWireContract(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA14 权威失败关闭线协议")

	// 在线成员 A：用于 FINGERPRINT_IN_USE 与 MEMBER_RESUME 错误签名。
	fpA := qaFPHash("qa14-wire-held-device")
	seedA := qaNewDeviceSeed(t)
	keyA, _ := f.createInvite(t, 86400)
	cA := env.dialRawHello(t)
	authA := callOK[protocol.MemberAuthData](t, cA, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: keyA, DevicePublicKey: seedA.PublicKey(), FingerprintHash: fpA, DeviceName: "QA14HeldPC"})
	if authA.MemberID.IsZero() {
		t.Fatal("held member A joined with zero member id")
	}

	// 成员 B 加入后被踢出：其指纹进入永久拉黑集合，用于 DEVICE_BANNED。
	fpB := qaFPHash("qa14-wire-banned-device")
	seedB := qaNewDeviceSeed(t)
	keyB, _ := f.createInvite(t, 86400)
	cB := env.dialRawHello(t)
	authB := callOK[protocol.MemberAuthData](t, cB, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: keyB, DevicePublicKey: seedB.PublicKey(), FingerprintHash: fpB, DeviceName: "QA14BannedPC"})
	callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: authB.MemberID})
	cB.waitEvent(protocol.TypeEventKicked, 5*time.Second)
	cB.expectClosed(protocol.ConnErrKicked, 5*time.Second)

	// 当前有效邀请码：供 FINGERPRINT_IN_USE 尝试使用（失败加入不消费邀请）。
	activeKey, _ := f.createInvite(t, 86400)

	t.Run("invite_invalid", func(t *testing.T) {
		t.Parallel()
		c := env.dialRawHello(t)
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: qaNewInviteKey(t), DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("qa14-wire-invalid-device"), DeviceName: "QA14InvalidPC"}, protocol.CodeInviteInvalid)
		qa14WaitServerFailClose(t, c.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeInviteInvalid, 5*time.Second)
	})
	t.Run("device_banned", func(t *testing.T) {
		t.Parallel()
		c := env.dialRawHello(t)
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: activeKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpB, DeviceName: "QA14BannedAgainPC"}, protocol.CodeDeviceBanned)
		qa14WaitServerFailClose(t, c.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeDeviceBanned, 5*time.Second)
	})
	t.Run("fingerprint_in_use", func(t *testing.T) {
		t.Parallel()
		c := env.dialRawHello(t)
		callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: activeKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpA, DeviceName: "QA14DupFingerprintPC"}, protocol.CodeFingerprintInUse)
		qa14WaitServerFailClose(t, c.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeFingerprintInUse, 5*time.Second)
	})
	t.Run("host_auth_unauthorized", func(t *testing.T) {
		t.Parallel()
		c := env.dialRaw(t)
		c.hello()
		callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{}, protocol.CodeUnauthorized)
		qa14WaitServerFailClose(t, c.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeUnauthorized, 5*time.Second)
	})
	t.Run("member_resume_unauthorized", func(t *testing.T) {
		t.Parallel()
		c := env.dialRawHello(t)
		wrongSeed := qaNewDeviceSeed(t)
		sig := protocol.SignMemberResume(wrongSeed.PrivateKey(), c.lastNonce, f.nid, authA.MemberID)
		callErrAPI(t, c, protocol.TypeMemberResume, &protocol.MemberResumeRequest{NetworkID: f.nid, MemberID: authA.MemberID, FingerprintHash: fpA, Signature: sig}, protocol.CodeUnauthorized)
		qa14WaitServerFailClose(t, c.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeUnauthorized, 5*time.Second)
	})
	t.Run("unsupported_version", func(t *testing.T) {
		t.Parallel()
		c := env.dialRaw(t)
		resp, err := c.call(protocol.TypeHello, &protocol.HelloRequest{Protocol: 1, ClientName: "qa14-legacy-client", Platform: "test"})
		if err != nil {
			t.Fatalf("HELLO protocol=1 call: %v", err)
		}
		if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeUnsupportedVersion {
			t.Fatalf("HELLO protocol=1 response = %+v, want UNSUPPORTED_VERSION failure frame", resp)
		}
		qa14WaitServerFailClose(t, c.conn, protocol.ConnErrProtocolError, "; code="+protocol.CodeUnsupportedVersion, 5*time.Second)
	})
}

// TestQA14_V026RawFailureFrameStorm 并发/高负载回归（原始协议，无任何客户端兜底解析）：
// 12 个并行 worker 各 2 轮，每轮依次发起 INVITE_INVALID / FINGERPRINT_IN_USE / DEVICE_BANNED /
// HOST_AUTH UNAUTHORIZED 四类权威失败（共 96 次失败握手）；每次都必须直接收到带正确 API 错误码的失败响应帧。
// 原始对端读到失败帧后立即关闭连接（模拟生产 client 的确认），避免服务端宽限等待拖慢压力。
func TestQA14_V026RawFailureFrameStorm(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA14 并发失败帧风暴")

	fpA := qaFPHash("qa14-storm-held-device")
	seedA := qaNewDeviceSeed(t)
	keyA, _ := f.createInvite(t, 86400)
	cA := env.dialRawHello(t)
	callOK[protocol.MemberAuthData](t, cA, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: keyA, DevicePublicKey: seedA.PublicKey(), FingerprintHash: fpA, DeviceName: "QA14StormHeldPC"})

	fpB := qaFPHash("qa14-storm-banned-device")
	seedB := qaNewDeviceSeed(t)
	keyB, _ := f.createInvite(t, 86400)
	cB := env.dialRawHello(t)
	authB := callOK[protocol.MemberAuthData](t, cB, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: keyB, DevicePublicKey: seedB.PublicKey(), FingerprintHash: fpB, DeviceName: "QA14StormBannedPC"})
	callOK[protocol.NetworkData](t, f.host, protocol.TypeMemberKick, &protocol.MemberKickRequest{NetworkID: f.nid, MemberID: authB.MemberID})
	cB.waitEvent(protocol.TypeEventKicked, 5*time.Second)
	cB.expectClosed(protocol.ConnErrKicked, 5*time.Second)

	activeKey, _ := f.createInvite(t, 86400)
	const workers, rounds = 12, 2
	for w := 0; w < workers; w++ {
		w := w
		t.Run(fmt.Sprintf("raw_worker_%02d", w), func(t *testing.T) {
			t.Parallel()
			for r := 0; r < rounds; r++ {
				// 1) 不存在的邀请码 → INVITE_INVALID。
				c := env.dialRawHello(t)
				callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: qaNewInviteKey(t), DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash(fmt.Sprintf("qa14-storm-invalid-%d-%d", w, r)), DeviceName: "QA14StormInvalidPC"}, protocol.CodeInviteInvalid)
				_ = c.conn.CloseWithError(0, "qa14: failure frame read")

				// 2) 同网络已绑定指纹 → FINGERPRINT_IN_USE。
				c = env.dialRawHello(t)
				callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: activeKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpA, DeviceName: "QA14StormDupPC"}, protocol.CodeFingerprintInUse)
				_ = c.conn.CloseWithError(0, "qa14: failure frame read")

				// 3) 被踢拉黑指纹（即便持有效邀请码）→ DEVICE_BANNED。
				c = env.dialRawHello(t)
				callErrAPI(t, c, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: f.nid, InviteKey: activeKey, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: fpB, DeviceName: "QA14StormBannedAgainPC"}, protocol.CodeDeviceBanned)
				_ = c.conn.CloseWithError(0, "qa14: failure frame read")

				// 4) 房主认证错误签名 → UNAUTHORIZED。
				c = env.dialRaw(t)
				c.hello()
				callErrAPI(t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{}, protocol.CodeUnauthorized)
				_ = c.conn.CloseWithError(0, "qa14: failure frame read")
			}
		})
	}
}

// TestQA14_V026ClientAuthoritativeCodesUnderConcurrency 并发/高负载回归（真实 client.Manager 公开 API）：
// 12 个并行 worker 各 2 轮，每轮分别以
//   - 已被替换的旧邀请码 → INVITE_INVALID；
//   - 与在线成员相同设备指纹的新客户端 + 当前有效邀请码 → FINGERPRINT_IN_USE；
//   - 被踢拉黑指纹的新客户端 + 当前有效邀请码 → DEVICE_BANNED
//
// 调用 ImportInvite。每次都必须得到服务端权威 API 错误码（而非退化为通用 UNAUTHORIZED），且失败导入不创建本地档案。
func TestQA14_V026ClientAuthoritativeCodesUnderConcurrency(t *testing.T) {
	c := newQACluster(t, "QA14 并发失败帧客户端")

	fpHeld := newQAFP("qa/v026-failframe", "held-device")
	_, heldSt := c.join(t, "QA14HeldFPPC", fpHeld)
	if heldSt.MyMemberID == "" {
		t.Fatal("held fingerprint guest joined with empty member id")
	}
	fpBanned := newQAFP("qa/v026-failframe", "banned-device")
	banned, bannedSt := c.join(t, "QA14BannedFPPC", fpBanned)
	if _, err := c.host.mgr.KickMember(qaOpCtx(t), c.nid, bannedSt.MyMemberID); err != nil {
		t.Fatalf("KickMember(banned fingerprint device): %v", err)
	}
	qaWaitStatus(t, banned.mgr, c.nid, 6*time.Second, "banned member terminal KICKED", func(s client.NetworkStatus) bool {
		return s.Terminal && s.State == client.StateError && s.ErrorCode == client.ErrCodeKicked
	})
	qaWaitFor(t, 5*time.Second, "host snapshot removed banned member", func() bool {
		_, ok := qaMember(qaStatus(t, c.host.mgr, c.nid), bannedSt.MyMemberID)
		return !ok
	})

	// 连续生成邀请码：每次生成都会替换上一枚，因此除最后一枚 activeInv 外，oldCodes 均为“格式有效但已被替换”
	// 的邀请码，可使真实客户端走到服务端并得到权威 INVITE_INVALID（而非本地格式/校验失败）。
	const workers, rounds = 12, 2
	prev := c.hostInvite(client.TTL1DaySeconds)
	oldCodes := make([]string, workers)
	for i := 0; i < workers; i++ {
		next := c.hostInvite(client.TTL1DaySeconds)
		oldCodes[i] = prev.Code
		prev = next
	}
	activeInv := prev

	for w := 0; w < workers; w++ {
		w := w
		t.Run(fmt.Sprintf("real_client_worker_%02d", w), func(t *testing.T) {
			t.Parallel()
			invalidClient := newQAClient(t, c.env, newQAFP("qa/v026-failframe", fmt.Sprintf("invalid-device-%d", w)), "QA14InvalidPC")
			dupClient := newQAClient(t, c.env, newQAFP("qa/v026-failframe", "held-device"), "QA14DupFPPC")
			bannedClient := newQAClient(t, c.env, newQAFP("qa/v026-failframe", "banned-device"), "QA14BannedRejoinPC")

			for r := 0; r < rounds; r++ {
				_, err := invalidClient.mgr.ImportInvite(qaOpCtx(t), oldCodes[w], client.ImportOptions{})
				qaExpectErrCode(t, err, protocol.CodeInviteInvalid)

				_, err = dupClient.mgr.ImportInvite(qaOpCtx(t), activeInv.Code, client.ImportOptions{})
				qaExpectErrCode(t, err, protocol.CodeFingerprintInUse)

				_, err = bannedClient.mgr.ImportInvite(qaOpCtx(t), activeInv.Code, client.ImportOptions{})
				qaExpectErrCode(t, err, protocol.CodeDeviceBanned)

				for name, cl := range map[string]*qaClient{"invalid": invalidClient, "fingerprint_in_use": dupClient, "device_banned": bannedClient} {
					if sts := cl.mgr.Statuses(); len(sts) != 0 {
						t.Fatalf("%s failed ImportInvite created local profile: %+v", name, sts)
					}
				}
			}
		})
	}
}

// qa14SlowPeer 是不启动读循环的原始协议对端：用于模拟“应用层暂不读取控制流”的慢端点。
// 与 rawClient 不同，它不会在后台读取/消费响应帧，验证服务端在失败响应帧未被对端及时读取时仍保持连接等待确认/宽限。
type qa14SlowPeer struct {
	t    *testing.T
	conn *quic.Conn
	ctrl *quic.Stream
	fw   *protocol.FrameWriter
}

func qa14DialSlowPeer(t *testing.T, env *qaEnv) *qa14SlowPeer {
	t.Helper()
	tlsConf, err := transport.ClientTLSConfig(env.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, env.addr, tlsConf, transport.ClientQUICConfig())
	if err != nil {
		t.Fatalf("dial relay %s: %v", env.addr, err)
	}
	ctrl, err := conn.OpenStreamSync(ctx)
	if err != nil {
		_ = conn.CloseWithError(0, "qa14: open control stream failed")
		t.Fatalf("open control stream: %v", err)
	}
	t.Cleanup(func() { _ = conn.CloseWithError(0, "qa14: slow peer test finished") })
	return &qa14SlowPeer{t: t, conn: conn, ctrl: ctrl, fw: protocol.NewFrameWriter(ctrl)}
}

func (p *qa14SlowPeer) write(typ protocol.MessageType, req any) {
	p.t.Helper()
	f, err := protocol.RequestFrame(typ, req)
	if err != nil {
		p.t.Fatalf("RequestFrame(%s): %v", typ, err)
	}
	if err := p.fw.WriteFrame(f); err != nil {
		p.t.Fatalf("write %s frame: %v", typ, err)
	}
}

func (p *qa14SlowPeer) readResponse(wantID uint64) *protocol.Response {
	p.t.Helper()
	f, err := protocol.ReadFrame(p.ctrl, protocol.MaxControlPayload)
	if err != nil {
		p.t.Fatalf("read response id=%d: %v", wantID, err)
	}
	resp, err := protocol.ParseResponse(f)
	if err != nil {
		p.t.Fatalf("parse response id=%d: %v", wantID, err)
	}
	if resp.ID != wantID {
		p.t.Fatalf("response id = %d, want %d", resp.ID, wantID)
	}
	return resp
}

// TestQA14_V026SlowRawPeerReceivesFailureFrame 构造慢环境：原始对端写出 HELLO 与失败 MEMBER_JOIN 后，
// 在 150ms/250ms/400ms 内完全不读取控制流（均超过 75ms 事件冲刷窗口，仍小于 1s 失败宽限）。
// 恢复读取后必须先读到 HELLO OK 响应与带 INVITE_INVALID 的失败响应帧，随后才收到服务端有界关闭（ConnErrAuthFailed + 兜底后缀）。
func TestQA14_V026SlowRawPeerReceivesFailureFrame(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA14 慢读对端失败帧")
	delays := []time.Duration{150 * time.Millisecond, 250 * time.Millisecond, 400 * time.Millisecond}
	for i, delay := range delays {
		i, delay := i, delay
		t.Run(fmt.Sprintf("slow_reader_%dms", delay.Milliseconds()), func(t *testing.T) {
			t.Parallel()
			p := qa14DialSlowPeer(t, env)
			p.write(protocol.TypeHello, &protocol.HelloRequest{RequestHeader: protocol.RequestHeader{ID: 1}, Protocol: protocol.ProtocolVersion, ClientName: "gamelink-qa-slow-peer", ClientVersion: client.ClientVersion, Platform: "test"})
			p.write(protocol.TypeMemberJoin, &protocol.MemberJoinRequest{RequestHeader: protocol.RequestHeader{ID: 2}, NetworkID: f.nid, InviteKey: qaNewInviteKey(t), DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash(fmt.Sprintf("qa14-slow-peer-device-%d", i)), DeviceName: "QA14SlowPC"})
			time.Sleep(delay) // 慢/卡顿端点：应用层暂不读取控制流。
			_ = p.ctrl.SetReadDeadline(time.Now().Add(4 * time.Second))
			hello := p.readResponse(1)
			if !hello.OK {
				t.Fatalf("HELLO response not OK: %+v", hello.Error)
			}
			join := p.readResponse(2)
			if join.OK || join.Error == nil || join.Error.Code != protocol.CodeInviteInvalid {
				t.Fatalf("MEMBER_JOIN response = %+v, want INVITE_INVALID failure frame", join)
			}
			// 已读到失败响应帧；对端此后仍保持静默（不主动关闭），等待服务端宽限到期后的有界关闭。
			qa14WaitServerFailClose(t, p.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeInviteInvalid, 5*time.Second)
		})
	}
}

// TestQA14_V026FailureFramesIndependentOfShortEventFlush 构造短环境：仅此专项回归通过 serverOpts 显式把事件冲刷
// 窗口设为最短（FlushDelay<0，事件关闭路径完全不等待冲刷；共享夹具仍使用生产默认 75ms，不覆盖）。权威失败响应帧
// 的交付必须不依赖 FlushDelay：原始静默对端仍先读到 UNAUTHORIZED 帧，随后约 1s 宽限到期才关闭；真实客户端用已替换
// 的旧邀请码仍得到 INVITE_INVALID（而非通用 UNAUTHORIZED）。
func TestQA14_V026FailureFramesIndependentOfShortEventFlush(t *testing.T) {
	env := newQAEnvOpts(t, qaEnvOpts{serverOpts: func(o *server.Options) {
		// 只压缩事件关闭路径的冲刷等待；FailCloseGrace 保持零值=DefaultFailCloseGrace(1s)。
		o.FlushDelay = -1
	}})
	c := newQAClusterOnEnv(t, env, "QA14 短事件冲刷失败帧")
	oldInv := c.hostInvite(client.TTL1DaySeconds)
	_ = c.hostInvite(client.TTL1DaySeconds) // 替换 oldInv：oldInv 成为已撤销但格式有效的邀请码。

	const n = 4
	for i := 0; i < n; i++ {
		i := i
		t.Run(fmt.Sprintf("raw_silent_peer_%d", i), func(t *testing.T) {
			t.Parallel()
			raw := env.dialRaw(t)
			raw.hello()
			callErrAPI(t, raw, protocol.TypeHostAuth, &protocol.HostAuthRequest{}, protocol.CodeUnauthorized)
			qa14WaitServerFailClose(t, raw.conn, protocol.ConnErrAuthFailed, "; code="+protocol.CodeUnauthorized, 5*time.Second)
		})
		t.Run(fmt.Sprintf("real_client_replaced_invite_%d", i), func(t *testing.T) {
			t.Parallel()
			cl := newQAClient(t, env, newQAFP("qa/v026-failframe", fmt.Sprintf("short-flush-device-%d", i)), "QA14ShortFlushPC")
			_, err := cl.mgr.ImportInvite(qaOpCtx(t), oldInv.Code, client.ImportOptions{})
			qaExpectErrCode(t, err, protocol.CodeInviteInvalid)
			if sts := cl.mgr.Statuses(); len(sts) != 0 {
				t.Fatalf("failed ImportInvite in short-flush env created local profile: %+v", sts)
			}
		})
	}
}
