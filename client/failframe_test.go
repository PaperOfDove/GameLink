package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// 本文件是 LN-R025-02（v0.2.6）客户端侧权威失败原因兜底解析的回归：
//   - failCloseAPICode：只接受最后一个 `; code=` 后缀 + 非空大写 [A-Z0-9_]（≤64）的 API 错误码；
//   - classifyMemberJoinFailure / classifyMemberResumeFailure / classifyHostAuthFailure：无失败帧时按兜底码
//     走与帧相同的分类（INVITE_INVALID/DEVICE_BANNED 等终态、RATE_LIMITED/INTERNAL/SERVER_BUSY 非终态）；
//     有失败帧时始终以帧为准；旧服务端无后缀（或非法后缀）时保持既有按关闭码回退（AUTH_FAILED → UNAUTHORIZED）；
//   - 端到端：最小化仿制对端在 MEMBER_JOIN / MEMBER_RESUME / HOST_AUTH / HELLO 上不写失败响应帧，直接以
//     携带 `; code=<API错误码>` 的 CONNECTION_CLOSE 关闭连接，验证客户端仍返回 INVITE_INVALID、
//     DEVICE_BANNED、UNAUTHORIZED、UNSUPPORTED_VERSION 而不是退化为通用错误。

// failCloseAppError 构造与 quic-go 远程 CONNECTION_CLOSE 等价的 *quic.ApplicationError。
func failCloseAppError(code protocol.ConnErrorCode, reason string) error {
	return &quic.ApplicationError{ErrorCode: quic.ApplicationErrorCode(code), ErrorMessage: reason, Remote: true}
}

func TestFailCloseAPICodeParsing(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		want   string
	}{
		{"join_invite_invalid", "auth failed; code=INVITE_INVALID", protocol.CodeInviteInvalid},
		{"join_device_banned", "auth failed; code=DEVICE_BANNED", protocol.CodeDeviceBanned},
		{"host_unauthorized", "auth failed; code=UNAUTHORIZED", protocol.CodeUnauthorized},
		{"resume_fingerprint_mismatch", "auth failed; code=FINGERPRINT_MISMATCH", protocol.CodeFingerprintMismatch},
		{"join_invite_expired", "auth failed; code=INVITE_EXPIRED", protocol.CodeInviteExpired},
		{"join_fingerprint_in_use", "auth failed; code=FINGERPRINT_IN_USE", protocol.CodeFingerprintInUse},
		{"join_member_limit", "auth failed; code=MEMBER_LIMIT", protocol.CodeMemberLimit},
		{"resume_member_not_found", "auth failed; code=MEMBER_NOT_FOUND", protocol.CodeMemberNotFound},
		{"join_network_not_found", "auth failed; code=NETWORK_NOT_FOUND", protocol.CodeNetworkNotFound},
		{"join_internal", "internal error; code=INTERNAL", protocol.CodeInternal},
		{"join_rate_limited", "auth rate limited; code=RATE_LIMITED", protocol.CodeRateLimited},
		{"hello_unsupported_version", "unsupported protocol version; code=UNSUPPORTED_VERSION", protocol.CodeUnsupportedVersion},
		{"control_rate_limited", "control rate limit exceeded; code=RATE_LIMITED", protocol.CodeRateLimited},
		{"malformed_bad_request", "too many malformed requests; code=BAD_REQUEST", protocol.CodeBadRequest},
		{"server_busy_token", "server busy; code=SERVER_BUSY", protocol.CodeServerBusy},
		{"digits_and_underscore", "x; code=ABC_123", "ABC_123"},
		{"last_suffix_wins", "auth failed; code=INVITE_INVALID; code=DEVICE_BANNED", protocol.CodeDeviceBanned},
		{"reason_contains_marker_lookalike_text", "note; codes=IGNORED; code=INVITE_INVALID", protocol.CodeInviteInvalid},

		// 不追加后缀的事件关闭与无失败帧关闭：必须返回空串（沿用既有按关闭码分类）。
		{"kicked", "kicked", ""},
		{"network_deleted", "network deleted", ""},
		{"replaced", "replaced", ""},
		{"server_shutdown", "server shutdown", ""},
		{"authentication_timeout", "authentication timeout", ""},
		{"server_busy_plain", "server busy", ""},
		{"old_server_auth_failed", "auth failed", ""},
		{"old_server_rate_limited", "auth rate limited", ""},
		{"old_server_internal", "internal error", ""},

		// 非法/畸形后缀：一律拒绝，绝不猜测或覆盖真实关闭码语义。
		{"empty_code", "auth failed; code=", ""},
		{"lowercase_code", "auth failed; code=invite_invalid", ""},
		{"mixed_case_code", "auth failed; code=Invite_Invalid", ""},
		{"hyphen_code", "auth failed; code=INVITE-INVALID", ""},
		{"space_in_code", "auth failed; code=INVITE INVALID", ""},
		{"trailing_space", "auth failed; code=INVITE_INVALID ", ""},
		{"leading_space_after_marker_is_ok_only_if_code_clean", "auth failed; code= INVITE_INVALID", ""},
		{"trailing_newline", "auth failed; code=INVITE_INVALID\n", ""},
		{"trailing_punctuation", "auth failed; code=INVITE_INVALID.", ""},
		{"overlong_code", "auth failed; code=" + strings.Repeat("A", 65), ""},
		{"max_len_code_rejected_if_not_known_shape", "auth failed; code=" + strings.Repeat("A", 64), strings.Repeat("A", 64)},
		{"marker_without_code_then_valid_earlier", "auth failed; code=BAD; code=bad", ""},
		{"unicode_code", "auth failed; code=邀请无效", ""},
		{"nul_in_code", "auth failed; code=INVITE_INVALID\x00", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := failCloseAPICode(tc.reason); got != tc.want {
				t.Fatalf("failCloseAPICode(%q) = %q, want %q", tc.reason, got, tc.want)
			}
			apiErr := failCloseAPIErrorFrom(failCloseAppError(protocol.ConnErrAuthFailed, tc.reason))
			if tc.want == "" {
				if apiErr != nil {
					t.Fatalf("failCloseAPIErrorFrom(%q) = %+v, want nil", tc.reason, apiErr)
				}
			} else if apiErr == nil || apiErr.Code != tc.want {
				t.Fatalf("failCloseAPIErrorFrom(%q) = %+v, want code %q", tc.reason, apiErr, tc.want)
			}
		})
	}
	// 非 ApplicationError / nil 关闭原因：不产生兜底 API 错误。
	if got := failCloseAPIErrorFrom(nil); got != nil {
		t.Fatalf("failCloseAPIErrorFrom(nil) = %+v, want nil", got)
	}
	if got := failCloseAPIErrorFrom(errors.New("auth failed; code=INVITE_INVALID")); got != nil {
		t.Fatalf("plain error must not be parsed as CONNECTION_CLOSE reason: %+v", got)
	}
	if got := failCloseAPIError(nil); got != nil {
		t.Fatalf("failCloseAPIError(nil controlConn) = %+v, want nil", got)
	}
}

func TestFailCloseTokenFallbackClassification(t *testing.T) {
	unrelatedTransportErr := func(reason string) error { return failCloseAppError(protocol.ConnErrAuthFailed, reason) }

	t.Run("member_join", func(t *testing.T) {
		cases := []struct {
			name       string
			err        error
			closedErr  error
			wantCode   string
			wantTerm   bool
			wantSubstr string
		}{
			{"fallback_invite_invalid", unrelatedTransportErr("auth failed; code=INVITE_INVALID"), unrelatedTransportErr("auth failed; code=INVITE_INVALID"), protocol.CodeInviteInvalid, true, ""},
			{"fallback_device_banned", unrelatedTransportErr("auth failed; code=DEVICE_BANNED"), unrelatedTransportErr("auth failed; code=DEVICE_BANNED"), protocol.CodeDeviceBanned, true, ""},
			{"fallback_rate_limited_nonterminal", unrelatedTransportErr("auth rate limited; code=RATE_LIMITED"), unrelatedTransportErr("auth rate limited; code=RATE_LIMITED"), protocol.CodeRateLimited, false, ""},
			{"fallback_internal_nonterminal", unrelatedTransportErr("internal error; code=INTERNAL"), unrelatedTransportErr("internal error; code=INTERNAL"), protocol.CodeInternal, false, ""},
			{"fallback_server_busy_nonterminal", unrelatedTransportErr("server busy; code=SERVER_BUSY"), unrelatedTransportErr("server busy; code=SERVER_BUSY"), protocol.CodeServerBusy, false, ""},
			{"fallback_unauthorized", unrelatedTransportErr("auth failed; code=UNAUTHORIZED"), unrelatedTransportErr("auth failed; code=UNAUTHORIZED"), protocol.CodeUnauthorized, true, ""},
			{"fallback_network_not_found", unrelatedTransportErr("auth failed; code=NETWORK_NOT_FOUND"), unrelatedTransportErr("auth failed; code=NETWORK_NOT_FOUND"), protocol.CodeNetworkNotFound, true, ""},
			{"old_server_no_suffix_falls_back_to_unauthorized", unrelatedTransportErr("auth failed"), unrelatedTransportErr("auth failed"), ErrCodeUnauthorized, true, "加入失败：服务端拒绝了认证"},
			{"old_server_close_code_rate_limited_nonterminal", unrelatedTransportErr("auth rate limited"), failCloseAppError(protocol.ConnErrRateLimited, "auth rate limited"), protocol.CodeRateLimited, false, ""},
			{"invalid_suffix_ignored_old_fallback", unrelatedTransportErr("auth failed; code=invite_invalid"), unrelatedTransportErr("auth failed; code=invite_invalid"), ErrCodeUnauthorized, true, "加入失败"},
			// 有失败帧时以帧为准：帧的 API 错误码优先于关闭原因里的兜底码。
			{"frame_wins_over_close_token", &protocol.APIError{Code: protocol.CodeDeviceBanned, Message: "frame says banned"}, unrelatedTransportErr("auth failed; code=INVITE_INVALID"), protocol.CodeDeviceBanned, true, ""},
			{"frame_rate_limited_nonterminal_wins", &protocol.APIError{Code: protocol.CodeRateLimited, RetryAfterMS: 700}, unrelatedTransportErr("auth failed; code=INVITE_INVALID"), protocol.CodeRateLimited, false, ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				ce := classifyMemberJoinFailure(tc.err, tc.closedErr)
				if ce == nil {
					t.Fatalf("classifyMemberJoinFailure returned nil")
				}
				if ce.Code != tc.wantCode || ce.Terminal != tc.wantTerm {
					t.Fatalf("classifyMemberJoinFailure = {Code:%s Terminal:%v Message:%q}, want {Code:%s Terminal:%v}", ce.Code, ce.Terminal, ce.Message, tc.wantCode, tc.wantTerm)
				}
				if tc.wantSubstr != "" && !strings.Contains(ce.Message, tc.wantSubstr) {
					t.Fatalf("message %q missing %q", ce.Message, tc.wantSubstr)
				}
			})
		}
		// 帧内 retry_after_ms 必须保留（有帧优先，不被无 RetryAfterMS 的关闭原因覆盖）。
		ce := classifyMemberJoinFailure(&protocol.APIError{Code: protocol.CodeRateLimited, RetryAfterMS: 700}, unrelatedTransportErr("auth failed; code=INVITE_INVALID"))
		if ce.RetryAfterMS != 700 {
			t.Fatalf("frame RetryAfterMS lost: %+v", ce)
		}
	})

	t.Run("member_resume", func(t *testing.T) {
		cases := []struct {
			name       string
			err        error
			closedErr  error
			wantCode   string
			wantTerm   bool
			wantSubstr string
		}{
			{"fallback_device_banned", unrelatedTransportErr("auth failed; code=DEVICE_BANNED"), unrelatedTransportErr("auth failed; code=DEVICE_BANNED"), protocol.CodeDeviceBanned, true, ""},
			{"fallback_fingerprint_mismatch_maps_to_changed", unrelatedTransportErr("auth failed; code=FINGERPRINT_MISMATCH"), unrelatedTransportErr("auth failed; code=FINGERPRINT_MISMATCH"), ErrCodeFingerprintChanged, true, ""},
			{"fallback_member_not_found", unrelatedTransportErr("auth failed; code=MEMBER_NOT_FOUND"), unrelatedTransportErr("auth failed; code=MEMBER_NOT_FOUND"), protocol.CodeMemberNotFound, true, ""},
			{"fallback_network_not_found", unrelatedTransportErr("auth failed; code=NETWORK_NOT_FOUND"), unrelatedTransportErr("auth failed; code=NETWORK_NOT_FOUND"), protocol.CodeNetworkNotFound, true, ""},
			{"fallback_unauthorized", unrelatedTransportErr("auth failed; code=UNAUTHORIZED"), unrelatedTransportErr("auth failed; code=UNAUTHORIZED"), protocol.CodeUnauthorized, true, ""},
			{"fallback_rate_limited_nonterminal", unrelatedTransportErr("auth rate limited; code=RATE_LIMITED"), unrelatedTransportErr("auth rate limited; code=RATE_LIMITED"), protocol.CodeRateLimited, false, ""},
			{"fallback_internal_nonterminal", unrelatedTransportErr("internal error; code=INTERNAL"), unrelatedTransportErr("internal error; code=INTERNAL"), protocol.CodeInternal, false, ""},
			{"fallback_server_busy_nonterminal", unrelatedTransportErr("internal error; code=SERVER_BUSY"), unrelatedTransportErr("internal error; code=SERVER_BUSY"), protocol.CodeServerBusy, false, ""},
			{"old_server_no_suffix_falls_back_to_unauthorized", unrelatedTransportErr("auth failed"), unrelatedTransportErr("auth failed"), ErrCodeUnauthorized, true, "成员认证失败"},
			{"old_server_close_code_rate_limited_nonterminal", unrelatedTransportErr("auth rate limited"), failCloseAppError(protocol.ConnErrRateLimited, "auth rate limited"), protocol.CodeRateLimited, false, ""},
			{"frame_wins_over_close_token", &protocol.APIError{Code: protocol.CodeDeviceBanned, Message: "frame says banned"}, unrelatedTransportErr("auth failed; code=FINGERPRINT_MISMATCH"), protocol.CodeDeviceBanned, true, ""},
			{"frame_fingerprint_mismatch_wins", &protocol.APIError{Code: protocol.CodeFingerprintMismatch}, unrelatedTransportErr("auth failed; code=DEVICE_BANNED"), ErrCodeFingerprintChanged, true, ""},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				ce := classifyMemberResumeFailure(tc.err, tc.closedErr)
				if ce == nil {
					t.Fatalf("classifyMemberResumeFailure returned nil")
				}
				if ce.Code != tc.wantCode || ce.Terminal != tc.wantTerm {
					t.Fatalf("classifyMemberResumeFailure = {Code:%s Terminal:%v Message:%q}, want {Code:%s Terminal:%v}", ce.Code, ce.Terminal, ce.Message, tc.wantCode, tc.wantTerm)
				}
				if tc.wantSubstr != "" && !strings.Contains(ce.Message, tc.wantSubstr) {
					t.Fatalf("message %q missing %q", ce.Message, tc.wantSubstr)
				}
			})
		}
	})

	t.Run("host_auth", func(t *testing.T) {
		cases := []struct {
			name       string
			err        error
			closedErr  error
			wantCode   string
			wantTerm   bool
			wantSubstr string
		}{
			{"fallback_unauthorized", unrelatedTransportErr("auth failed; code=UNAUTHORIZED"), unrelatedTransportErr("auth failed; code=UNAUTHORIZED"), protocol.CodeUnauthorized, true, "凭据或设备身份"},
			{"fallback_rate_limited_nonterminal", unrelatedTransportErr("auth rate limited; code=RATE_LIMITED"), unrelatedTransportErr("auth rate limited; code=RATE_LIMITED"), protocol.CodeRateLimited, false, ""},
			{"fallback_server_busy_nonterminal", unrelatedTransportErr("internal error; code=SERVER_BUSY"), unrelatedTransportErr("internal error; code=SERVER_BUSY"), protocol.CodeServerBusy, false, ""},
			{"fallback_internal_nonterminal", unrelatedTransportErr("internal error; code=INTERNAL"), unrelatedTransportErr("internal error; code=INTERNAL"), protocol.CodeInternal, false, ""},
			{"old_server_no_suffix_falls_back_to_unauthorized", unrelatedTransportErr("auth failed"), unrelatedTransportErr("auth failed"), ErrCodeUnauthorized, true, "建房密钥与服务端不匹配"},
			{"old_server_rate_limited_nonterminal", unrelatedTransportErr("auth rate limited"), failCloseAppError(protocol.ConnErrRateLimited, "auth rate limited"), protocol.CodeRateLimited, false, ""},
			{"frame_wins_over_close_token", &protocol.APIError{Code: protocol.CodeRateLimited, RetryAfterMS: 321}, unrelatedTransportErr("auth failed; code=UNAUTHORIZED"), protocol.CodeRateLimited, false, ""},
			{"invalid_suffix_ignored_old_fallback", unrelatedTransportErr("auth failed; code=unauthorized"), unrelatedTransportErr("auth failed; code=unauthorized"), ErrCodeUnauthorized, true, "建房密钥与服务端不匹配"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				ce := classifyHostAuthFailure(tc.err, tc.closedErr)
				if ce == nil {
					t.Fatalf("classifyHostAuthFailure returned nil")
				}
				if ce.Code != tc.wantCode || ce.Terminal != tc.wantTerm {
					t.Fatalf("classifyHostAuthFailure = {Code:%s Terminal:%v Message:%q}, want {Code:%s Terminal:%v}", ce.Code, ce.Terminal, ce.Message, tc.wantCode, tc.wantTerm)
				}
				if tc.wantSubstr != "" && !strings.Contains(ce.Message, tc.wantSubstr) {
					t.Fatalf("message %q missing %q", ce.Message, tc.wantSubstr)
				}
			})
		}
		ce := classifyHostAuthFailure(&protocol.APIError{Code: protocol.CodeRateLimited, RetryAfterMS: 321}, unrelatedTransportErr("auth failed; code=UNAUTHORIZED"))
		if ce.RetryAfterMS != 321 || ce.Terminal {
			t.Fatalf("frame retry_after_ms/terminal wrong: %+v", ce)
		}
	})
}

// failClosePlan 描述最小仿制对端在第几个请求上不写失败响应帧、直接以 CONNECTION_CLOSE 关闭：
// rejectType 为触发关闭的请求类型（TypeHello/TypeMemberJoin/TypeMemberResume/TypeHostAuth）；
// code/reason 是关闭码与携带（或不携带）`; code=<API错误码>` 后缀的 reason。
type failClosePlan struct {
	rejectType protocol.MessageType
	code       protocol.ConnErrorCode
	reason     string
}

// failCloseServer 是仅测试用的最小 gamelink/2 仿制对端：对非触发请求只实现 HELLO 成功响应；触发请求
// （失败帧丢失场景）不写任何响应帧而直接 CloseWithError。
type failCloseServer struct {
	t        *testing.T
	addr     string
	fp       protocol.Fingerprint
	hostKey  string
	plan     failClosePlan
	rejected atomic.Int32
}

func newFailCloseServer(t *testing.T, plan failClosePlan) *failCloseServer {
	t.Helper()
	cert, err := transport.GenerateSelfSignedCert("game-link-failclose-test", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("fail-close test cert: %v", err)
	}
	tlsCert, fp, err := transport.LoadServerCertificate(cert.CertPEM, cert.KeyPEM)
	if err != nil {
		t.Fatalf("load fail-close test cert: %v", err)
	}
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatalf("generate fail-close host key: %v", err)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t, "udp"))
	return listenFailCloseServer(t, plan, addr, tlsCert, fp, hostKey)
}

// listenFailCloseServer 在 addr 上以给定证书启动仿制对端；hostKey 仅用于 Host 流程测试的 AddHostServer 参数。
func listenFailCloseServer(t *testing.T, plan failClosePlan, addr string, tlsCert tls.Certificate, fp protocol.Fingerprint, hostKey string) *failCloseServer {
	t.Helper()
	lis, err := quic.ListenAddr(addr, transport.ServerTLSConfig(tlsCert), transport.ServerQUICConfig(protocol.DefaultLimits()))
	if err != nil {
		t.Fatalf("fail-close server listen %s: %v", addr, err)
	}
	s := &failCloseServer{t: t, addr: addr, fp: fp, hostKey: hostKey, plan: plan}
	go func() {
		for {
			conn, aerr := lis.Accept(context.Background())
			if aerr != nil {
				return
			}
			go s.handleConn(conn)
		}
	}()
	t.Cleanup(func() { _ = lis.Close() })
	return s
}

func newFailCloseServerWithCert(t *testing.T, plan failClosePlan, addr string, certPEM, keyPEM []byte) *failCloseServer {
	t.Helper()
	tlsCert, fp, err := transport.LoadServerCertificate(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("load prepared cert: %v", err)
	}
	return listenFailCloseServer(t, plan, addr, tlsCert, fp, "")
}

func (s *failCloseServer) handleConn(conn *quic.Conn) {
	defer func() { _ = conn.CloseWithError(0, "fail-close test server done") }()
	stream, err := conn.AcceptStream(context.Background())
	if err != nil {
		return
	}
	fw := protocol.NewFrameWriter(stream)
	for {
		f, rerr := protocol.ReadFrame(stream, protocol.MaxControlPayload)
		if rerr != nil {
			return
		}
		if !f.Type.IsRequest() {
			return
		}
		var reqID uint64
		switch f.Type {
		case protocol.TypeHello:
			var req protocol.HelloRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			reqID = req.ID
		default:
			var hdr struct {
				ID uint64 `json:"id"`
			}
			if protocol.DecodePayload(f, &hdr) != nil {
				return
			}
			reqID = hdr.ID
		}
		if f.Type == s.plan.rejectType {
			// 失败响应帧故意不写：只以携带兜底码（或旧式无后缀）的 reason 关闭连接。
			s.rejected.Add(1)
			_ = conn.CloseWithError(quic.ApplicationErrorCode(s.plan.code), s.plan.reason)
			return
		}
		if f.Type != protocol.TypeHello {
			// 本仿制对端只支持 HELLO；其他请求以 UNSUPPORTED_MESSAGE 保持连接（用于暴露非预期流程）。
			if fw.WriteFrame(protocol.ErrorFrame(f.Type, reqID, protocol.CodeUnsupportedMessage, "unsupported in fail-close test server")) != nil {
				return
			}
			continue
		}
		nonce, nerr := protocol.NewNonce()
		if nerr != nil {
			return
		}
		data := protocol.ServerHelloData{
			Protocol:   protocol.ProtocolVersion,
			Nonce:      nonce,
			ServerTime: time.Now().Unix(),
			ServerName: "fail-close-test",
			Limits:     protocol.DefaultLimits(),
		}
		fr, ferr := protocol.OKFrame(protocol.TypeHello, reqID, data)
		if ferr != nil {
			return
		}
		if fw.WriteFrame(fr) != nil {
			return
		}
	}
}

// testInviteCode 生成指向仿制对端的合法 GLI2 邀请码（随机 network_id 与非零 invite_key）。
func testInviteCode(t *testing.T, srv *failCloseServer) string {
	t.Helper()
	nid, err := protocol.NewNetworkID()
	if err != nil {
		t.Fatalf("NewNetworkID: %v", err)
	}
	var key protocol.InviteKey
	for i := range key {
		key[i] = byte(0x40 + i)
	}
	code, err := invite.Encode(invite.Invite{
		ServerAddress:   srv.addr,
		CertFingerprint: srv.fp,
		NetworkID:       nid,
		InviteKey:       key,
	})
	if err != nil {
		t.Fatalf("invite.Encode: %v", err)
	}
	return code
}

// TestFailCloseTokenFallbackMemberJoin 端到端：仿制对端在 MEMBER_JOIN 上不发失败帧，只以
// `auth failed; code=INVITE_INVALID` 关闭连接 → ImportInvite 必须返回终态 INVITE_INVALID（而非 UNAUTHORIZED）；
// 旧式无后缀 `auth failed` → 保持原有 UNAUTHORIZED 回退；HELLO 阶段的
// `unsupported protocol version; code=UNSUPPORTED_VERSION` → UNSUPPORTED_VERSION（无后缀旧行为为连接错误）。
func TestFailCloseTokenFallbackMemberJoin(t *testing.T) {
	t.Run("invite_invalid_from_close_token", func(t *testing.T) {
		srv := newFailCloseServer(t, failClosePlan{rejectType: protocol.TypeMemberJoin, code: protocol.ConnErrAuthFailed, reason: "auth failed; code=INVITE_INVALID"})
		c := newTestClient(t, nil, newFP("test/failclose-join-invalid"), "FailCloseJoinPC")
		t.Cleanup(func() { _ = c.mgr.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_, ierr := c.mgr.ImportInvite(ctx, testInviteCode(t, srv), ImportOptions{})
		if ErrorCode(ierr) != protocol.CodeInviteInvalid {
			t.Fatalf("ImportInvite error code = %s (%v), want INVITE_INVALID from close reason token", ErrorCode(ierr), ierr)
		}
		var ce *Error
		if !errors.As(ierr, &ce) || !ce.Terminal {
			t.Fatalf("INVITE_INVALID must be terminal: %+v", ierr)
		}
		if srv.rejected.Load() != 1 {
			t.Fatalf("fail-close server rejected requests = %d, want 1 MEMBER_JOIN", srv.rejected.Load())
		}
	})

	t.Run("old_server_without_token_stays_unauthorized", func(t *testing.T) {
		srv := newFailCloseServer(t, failClosePlan{rejectType: protocol.TypeMemberJoin, code: protocol.ConnErrAuthFailed, reason: "auth failed"})
		c := newTestClient(t, nil, newFP("test/failclose-join-oldsrv"), "FailCloseOldJoinPC")
		t.Cleanup(func() { _ = c.mgr.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_, ierr := c.mgr.ImportInvite(ctx, testInviteCode(t, srv), ImportOptions{})
		if ErrorCode(ierr) != ErrCodeUnauthorized {
			t.Fatalf("old-server ImportInvite error code = %s (%v), want UNAUTHORIZED fallback", ErrorCode(ierr), ierr)
		}
		var ce *Error
		if !errors.As(ierr, &ce) || !strings.Contains(ce.Message, "加入失败") {
			t.Fatalf("old-server fallback message changed: %+v", ierr)
		}
	})

	t.Run("rate_limited_token_via_close_code_is_nonterminal", func(t *testing.T) {
		// 关闭码本身也是 0x1002（auth rate limited 走 ConnErrAuthFailed）；仅靠关闭码会误判为终态 UNAUTHORIZED，
		// 兜底码 RATE_LIMITED 必须还原为非终态 RATE_LIMITED。
		srv := newFailCloseServer(t, failClosePlan{rejectType: protocol.TypeMemberJoin, code: protocol.ConnErrAuthFailed, reason: "auth rate limited; code=RATE_LIMITED"})
		c := newTestClient(t, nil, newFP("test/failclose-join-ratelimited"), "FailCloseRateJoinPC")
		t.Cleanup(func() { _ = c.mgr.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_, ierr := c.mgr.ImportInvite(ctx, testInviteCode(t, srv), ImportOptions{})
		if ErrorCode(ierr) != protocol.CodeRateLimited {
			t.Fatalf("ImportInvite error code = %s (%v), want RATE_LIMITED from close reason token", ErrorCode(ierr), ierr)
		}
		var ce *Error
		if !errors.As(ierr, &ce) || ce.Terminal {
			t.Fatalf("RATE_LIMITED from token must be non-terminal: %+v", ierr)
		}
	})

	t.Run("hello_unsupported_version_from_close_token", func(t *testing.T) {
		srv := newFailCloseServer(t, failClosePlan{rejectType: protocol.TypeHello, code: protocol.ConnErrProtocolError, reason: "unsupported protocol version; code=UNSUPPORTED_VERSION"})
		c := newTestClient(t, nil, newFP("test/failclose-hello-version"), "FailCloseHelloPC")
		t.Cleanup(func() { _ = c.mgr.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_, ierr := c.mgr.ImportInvite(ctx, testInviteCode(t, srv), ImportOptions{})
		if ErrorCode(ierr) != protocol.CodeUnsupportedVersion {
			t.Fatalf("ImportInvite HELLO error code = %s (%v), want UNSUPPORTED_VERSION from close reason token", ErrorCode(ierr), ierr)
		}
	})

	t.Run("hello_without_token_keeps_legacy_network_error", func(t *testing.T) {
		srv := newFailCloseServer(t, failClosePlan{rejectType: protocol.TypeHello, code: protocol.ConnErrProtocolError, reason: "unsupported protocol version"})
		c := newTestClient(t, nil, newFP("test/failclose-hello-oldsrv"), "FailCloseOldHelloPC")
		t.Cleanup(func() { _ = c.mgr.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_, ierr := c.mgr.ImportInvite(ctx, testInviteCode(t, srv), ImportOptions{})
		if ErrorCode(ierr) == protocol.CodeUnsupportedVersion {
			t.Fatalf("legacy close reason without token must not produce UNSUPPORTED_VERSION: %v", ierr)
		}
		if ErrorCode(ierr) != ErrCodeNetwork {
			t.Fatalf("legacy HELLO close fallback code = %s (%v), want NETWORK_ERROR", ErrorCode(ierr), ierr)
		}
	})
}

// TestFailCloseTokenFallbackMemberResumeEndToEnd 端到端：成员真实加入并在线后，停掉真实服务端并用同一证书在
// 相同监听地址启动仿制对端；成员会话自动重连时在 MEMBER_RESUME 上不发失败帧、只以
// `auth failed; code=DEVICE_BANNED` 关闭 → 成员网络必须进入终态 DEVICE_BANNED（外部 LN-R025-02 中 QA03
// “期望 DEVICE_BANNED 实际 UNAUTHORIZED”的同一语义；旧代码只按关闭码 0x1002 回退为 UNAUTHORIZED）。
func TestFailCloseTokenFallbackMemberResumeEndToEnd(t *testing.T) {
	env := newTestServer(t, nil)
	host := newTestClient(t, env, newFP("test/failclose-resume-host"), "HostResumeFailPC")
	host.setupHost()
	hst := host.createHostNetwork("恢复失败帧网络")
	nid := hst.NetworkID
	c := &cluster{env: env, host: host, nid: nid, hst: hst}
	waitVLANReady(t, host.mgr, nid)
	inv := c.newInvite(t, TTL1DaySeconds)
	member := newTestClient(t, env, newFP("test/failclose-resume-member"), "ResumeFailPC")
	t.Cleanup(func() { _ = member.mgr.Close() })
	member.importInvite(inv.Code)
	waitOnline(t, host.mgr, nid)
	if st, _ := member.mgr.Status(nid); !st.Connected || st.State != StateOnline {
		t.Fatalf("member not online before fail-close resume scenario: %+v", st)
	}

	// 停掉真实服务端（成员会话观察到断开后自动按退避重连），用同一证书在相同地址启动仿制对端。
	certPEM, err := os.ReadFile(env.cfg.CertFile)
	if err != nil {
		t.Fatalf("read test server cert: %v", err)
	}
	keyPEM, err := os.ReadFile(env.cfg.KeyFile)
	if err != nil {
		t.Fatalf("read test server key: %v", err)
	}
	env.shutdown()
	srv := newFailCloseServerWithCert(t, failClosePlan{rejectType: protocol.TypeMemberResume, code: protocol.ConnErrAuthFailed, reason: "auth failed; code=DEVICE_BANNED"}, env.addr, certPEM, keyPEM)

	st := waitStatus(t, member.mgr, nid, 12*time.Second, "member terminal DEVICE_BANNED from MEMBER_RESUME close token", func(st NetworkStatus) bool {
		return st.Terminal && st.ErrorCode == protocol.CodeDeviceBanned
	})
	if st.State != StateError || st.Connected {
		t.Fatalf("member terminal DEVICE_BANNED status wrong: state=%s connected=%v", st.State, st.Connected)
	}
	if srv.rejected.Load() != 1 {
		t.Fatalf("fail-close server rejected requests = %d, want 1 MEMBER_RESUME", srv.rejected.Load())
	}
}

// TestFailCloseTokenFallbackHostAuthEndToEnd 端到端：仿制对端在 HOST_AUTH 上不发失败帧，只以
// `auth failed; code=UNAUTHORIZED` 关闭 → CreateHostNetwork 返回终态 UNAUTHORIZED 且消息为 API 错误码
// 对应文本（帧同路径）；旧式无后缀 `auth failed` 仍走按关闭码回退的“建房密钥与服务端不匹配”文案。
func TestFailCloseTokenFallbackHostAuthEndToEnd(t *testing.T) {
	run := func(t *testing.T, reason, wantSubstr string, wantNotSubstr string) {
		srv := newFailCloseServer(t, failClosePlan{rejectType: protocol.TypeHostAuth, code: protocol.ConnErrAuthFailed, reason: reason})
		c := newTestClient(t, nil, newFP("test/failclose-host-"+strings.ReplaceAll(strings.ReplaceAll(reason, " ", "-"), ";", "")), "FailCloseHostPC")
		t.Cleanup(func() { _ = c.mgr.Close() })
		if _, err := c.mgr.AddHostServer(srv.addr, srv.hostKey); err != nil {
			t.Fatalf("AddHostServer: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		fp, err := c.mgr.ProbeHostFingerprint(ctx, srv.addr)
		if err != nil || fp != srv.fp {
			t.Fatalf("ProbeHostFingerprint = (%v, %v), want %v", fp, err, srv.fp)
		}
		if err := c.mgr.ConfirmHostFingerprint(srv.addr, fp); err != nil {
			t.Fatalf("ConfirmHostFingerprint: %v", err)
		}
		_, cerr := c.mgr.CreateHostNetwork(ctx, srv.addr, "失败帧主机网络")
		if ErrorCode(cerr) != protocol.CodeUnauthorized {
			t.Fatalf("CreateHostNetwork error code = %s (%v), want UNAUTHORIZED", ErrorCode(cerr), cerr)
		}
		var ce *Error
		if !errors.As(cerr, &ce) || !ce.Terminal {
			t.Fatalf("host auth UNAUTHORIZED must be terminal: %+v", cerr)
		}
		if wantSubstr != "" && !strings.Contains(ce.Message, wantSubstr) {
			t.Fatalf("message %q missing %q", ce.Message, wantSubstr)
		}
		if wantNotSubstr != "" && strings.Contains(ce.Message, wantNotSubstr) {
			t.Fatalf("message %q unexpectedly contains %q (fallback used instead of token?)", ce.Message, wantNotSubstr)
		}
		if srv.rejected.Load() != 1 {
			t.Fatalf("fail-close server rejected requests = %d, want 1 HOST_AUTH", srv.rejected.Load())
		}
	}
	t.Run("unauthorized_from_close_token", func(t *testing.T) {
		run(t, "auth failed; code=UNAUTHORIZED", "凭据或设备身份", "建房密钥与服务端不匹配")
	})
	t.Run("old_server_without_token_keeps_legacy_message", func(t *testing.T) {
		run(t, "auth failed", "建房密钥与服务端不匹配", "")
	})
}
