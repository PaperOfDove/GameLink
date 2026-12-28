package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/config"
	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
	"github.com/game-link/game-link/server"
)

// syntheticGLI1Vector 是 v0.1.x 的合成已知向量（仅用于验证旧码被明确拒绝；非真实凭据）。
const syntheticGLI1Vector = "GLI1-yrkzr-3mccf-h1h3m-acfsz-y5dff-3ts65-j4go4-dgyen-ycnyk-bo8by-rowna-cbw8y-6rytn-ejtef-esnhc-b1go5-doqth-83ywn-o4fe7-rwsuk-xkfji-ki43m-pqi7y-rno1d-etnwc-t4ejf-frsun-pj38i-ywk1k-pkfki-1zmbc-iws4h-mixf6-yyyyy-ygs1q-1ydb4-agc44-c"

func qaSha256File(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func qaValidServerConfig(t *testing.T, dir string) config.ServerConfig {
	t.Helper()
	cert, err := transport.GenerateSelfSignedCert("qa-incompat", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("GenerateSelfSignedCert: %v", err)
	}
	certPath := filepath.Join(dir, "server.crt.pem")
	keyPath := filepath.Join(dir, "server.key.pem")
	if err := os.WriteFile(certPath, cert.CertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, cert.KeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatalf("GenerateHostKey: %v", err)
	}
	raw, err := protocol.ParseHostKey(hostKey)
	if err != nil {
		t.Fatalf("ParseHostKey: %v", err)
	}
	_, pub := protocol.DeriveHostKeyPair(raw)
	cfg := config.DefaultServerConfig()
	cfg.Listen = "127.0.0.1:0"
	cfg.CertFile = certPath
	cfg.KeyFile = keyPath
	cfg.HostPublicKey = protocol.PublicKeyFromEd25519(pub)
	return cfg
}

// TestQA09_OldVersionIncompatible 验证 v0.1.x（gamelink/1）旧邀请码、旧配置、旧服务端状态、旧 ALPN、旧 HELLO 协议
// 均被明确拒绝且不迁移/不覆盖旧文件。
func TestQA09_OldVersionIncompatible(t *testing.T) {
	// ---- 版本常量（gamelink/2）----
	if protocol.ProtocolVersion != 2 || protocol.ALPN != "gamelink/2" || protocol.DatagramVersion != 2 {
		t.Fatalf("protocol v2 constants drifted")
	}
	if config.ConfigVersion != 2 || config.StateVersion != 2 {
		t.Fatalf("config/state version constants = %d/%d, want 2/2", config.ConfigVersion, config.StateVersion)
	}
	// v0.2.7 仅桌面客户端 UI 更新：client 核心/CLI 版本期望保持 2.0.6。
	if client.ClientVersion != "2.0.6" {
		t.Fatalf("client.ClientVersion = %q, want 2.0.6", client.ClientVersion)
	}

	// ---- GLI1 旧邀请码 → ErrUnsupportedVersion ----
	if inv, err := invite.Decode(syntheticGLI1Vector); !errors.Is(err, invite.ErrUnsupportedVersion) {
		t.Fatalf("Decode(GLI1) = %+v, %v; want ErrUnsupportedVersion", inv, err)
	}
	// 形似 GLI1 的其它文本同样拒绝；截断/篡改 GLI2 → ErrMalformed/ErrChecksum（不静默接受）。
	if _, err := invite.Decode("GLI1-not-a-valid-code"); !errors.Is(err, invite.ErrUnsupportedVersion) && !errors.Is(err, invite.ErrMalformed) {
		t.Fatalf("Decode(other GLI1) error = %v, want unsupported/malformed", err)
	}
	validCode := qaGLI2ValidVector(t)
	if !strings.HasPrefix(validCode, "GLI2-") {
		t.Fatalf("invite v2 code prefix = %q, want GLI2-", validCode[:5])
	}
	if _, err := invite.Decode(validCode); err != nil {
		t.Fatalf("control: valid GLI2 vector rejected: %v", err)
	}
	if _, err := invite.Decode(validCode[:len(validCode)-5] + "xxxxx"); err == nil {
		t.Fatal("tampered GLI2 checksum unexpectedly accepted")
	}

	// ---- 旧服务端状态 v1 → ErrUnsupportedStateVersion；损坏/非法 v2 → 错误 ----
	v1State := []byte(`{"version":1,"rooms":[{"room_id":"00112233445566778899aabbccddeeff"}]}`)
	if _, err := config.ParseServerState(v1State); !errors.Is(err, config.ErrUnsupportedStateVersion) {
		t.Fatalf("ParseServerState(v1) error = %v, want ErrUnsupportedStateVersion", err)
	}
	for _, bad := range [][]byte{
		[]byte(`{"version":2,"networks":[`),
		[]byte(`{"version":2,"networks":[{"network_id":"zz"}]}`),
		[]byte(`{"version":3,"networks":[]}`),
		[]byte(`not-json`),
		[]byte(`[]`),
	} {
		if _, err := config.ParseServerState(bad); err == nil {
			t.Fatalf("ParseServerState(%q) unexpectedly accepted", string(bad))
		}
	}

	// ---- server.New 遇 v1/损坏状态：明确错误拒绝启动，且原文件逐字节不被覆盖 ----
	dir := t.TempDir()
	for name, content := range map[string][]byte{
		"v1-state.json":      v1State,
		"corrupt-state.json": []byte(`{"version":2,"networks":[{"network_id":"deadbeef"}]}`),
	} {
		statePath := filepath.Join(dir, name)
		if err := os.WriteFile(statePath, content, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg := qaValidServerConfig(t, dir)
		cfg.StateFile = statePath
		before := qaSha256File(t, statePath)
		srv, err := server.New(&cfg, server.Options{})
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(ctx)
			cancel()
			t.Fatalf("server.New accepted %s", name)
		}
		if strings.Contains(name, "v1") && !errors.Is(err, config.ErrUnsupportedStateVersion) {
			t.Fatalf("server.New(%s) error = %v, want wrapped ErrUnsupportedStateVersion", name, err)
		}
		after := qaSha256File(t, statePath)
		if before != after {
			t.Fatalf("server.New(%s) modified/overwrote the rejected state file", name)
		}
		if !strings.Contains(strings.ToLower(err.Error()), "version") && !strings.Contains(err.Error(), "state") {
			t.Fatalf("server.New(%s) error message not explanatory: %v", name, err)
		}
	}

	// ---- v1 服务端配置 / v1 客户端配置 → Load* 拒绝 ----
	cfgDir := t.TempDir()
	v1ServerCfg := filepath.Join(cfgDir, "server-v1.json")
	if err := os.WriteFile(v1ServerCfg, []byte(`{"version":1,"listen":"127.0.0.1:443","cert_file":"a","key_file":"b","host_public_key":"`+strings.Repeat("ab", 32)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadServer(v1ServerCfg); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("LoadServer(v1) error = %v, want version rejection", err)
	}
	v1ClientCfg := filepath.Join(cfgDir, "client-v1.json")
	if err := os.WriteFile(v1ClientCfg, []byte(`{"version":1,"networks":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadClient(v1ClientCfg); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("LoadClient(v1) error = %v, want version rejection", err)
	}
	// client.NewManager 遇 v1 配置/状态：明确拒绝。
	v1Dir := filepath.Join(t.TempDir(), "client-v1")
	if err := os.MkdirAll(v1Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v1Dir, "config.json"), []byte(`{"version":1,"networks":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if m, err := client.NewManager(client.Options{DataDir: v1Dir, FingerprintFunc: newQAFP("qa/v1").hash, DeviceNameFunc: func() string { return "V1PC" }}); err == nil {
		_ = m.Close()
		t.Fatal("client.NewManager accepted v1 config.json")
	} else if !strings.Contains(err.Error(), "version") {
		t.Fatalf("client.NewManager(v1 config) error not explanatory: %v", err)
	}
	// 注：客户端私有 state.json 仅保存本机终态/回退设备名，非共享契约；加载遇到损坏/旧格式时
	// 按实现容忍为空的默认本地状态（不影响服务端 v1 状态严格拒绝的断言）。

	// ---- 网络层旧协议：HELLO protocol=1 → UNSUPPORTED_VERSION 后 ConnErrProtocolError；旧 ALPN gamelink/1 握手失败 ----
	env := newQAEnv(t, nil)
	c := env.dialRaw(t)
	resp, err := c.call(protocol.TypeHello, &protocol.HelloRequest{Protocol: 1, ClientName: "qa-old-client", ClientVersion: "0.1.1"})
	if err != nil {
		t.Fatalf("HELLO protocol=1 call error: %v", err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeUnsupportedVersion {
		t.Fatalf("HELLO protocol=1 response = %+v, want UNSUPPORTED_VERSION", resp)
	}
	c.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	tlsConf, err := transport.ClientTLSConfig(env.fp)
	if err != nil {
		t.Fatalf("ClientTLSConfig: %v", err)
	}
	tlsConf.NextProtos = []string{"gamelink/1"}
	dctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, derr := quic.DialAddr(dctx, env.addr, tlsConf, transport.ClientQUICConfig())
	if derr == nil {
		_ = conn.CloseWithError(0, "unexpected")
		t.Fatal("QUIC handshake with old ALPN gamelink/1 unexpectedly succeeded")
	}

	// ---- UDP 数据报版本：v1 头被拒绝；gamelink/2 用 DatagramVersion 2 ----
	h1 := protocol.DatagramHeader{Version: 1, Kind: protocol.DatagramKindUDP, FlowID: 1, MsgID: 1, FragCount: 1, ServiceID: qaNewServiceID(t), NetworkID: qaNewNetworkID(t)}
	if _, err := protocol.EncodeDatagram(h1, []byte("x")); !errors.Is(err, protocol.ErrInvalidDatagram) {
		t.Fatalf("EncodeDatagram(version=1) error = %v, want ErrInvalidDatagram", err)
	}
}

// qaGLI2ValidVector 返回由 pkg/invite 用合成字段编码的合法 GLI2 文本（非真实凭据）。
func qaGLI2ValidVector(t *testing.T) string {
	t.Helper()
	key := protocol.InviteKey{}
	for i := range key {
		key[i] = byte(0x40 + i)
	}
	nid := protocol.NetworkID{}
	for i := range nid {
		nid[i] = byte(0xa0 + i)
	}
	inv := invite.Invite{ServerAddress: "relay.example.com:443", NetworkID: nid, InviteKey: key, ExpiresAt: 1800000000}
	fp := protocol.Fingerprint{}
	for i := range fp {
		fp[i] = byte(i)
	}
	inv.CertFingerprint = fp
	code, err := invite.Encode(inv)
	if err != nil {
		t.Fatalf("invite.Encode: %v", err)
	}
	return code
}

// TestQA09_MalformedAndUnknownRequests 验证未知请求/畸形 JSON/id=0/首帧非 HELLO/重复 HELLO/控制流发事件/超限帧的处理。
func TestQA09_MalformedAndUnknownRequests(t *testing.T) {
	env := newQAEnv(t, nil)
	f := newRawFixture(t, env, "QA 畸形请求网络")

	// ---- 未知请求类型 0x3F → UNSUPPORTED_MESSAGE（回显 id），不执行动作/不断连接 ----
	unknown := protocol.MessageType(0x3F)
	resp, err := f.host.callFrameWithID(unknown, 77, protocol.Frame{Type: unknown, Payload: []byte(`{"id":77}`)})
	if err != nil {
		t.Fatalf("unknown request call error: %v", err)
	}
	if resp.OK || resp.ID != 77 || resp.Error == nil || resp.Error.Code != protocol.CodeUnsupportedMessage {
		t.Fatalf("unknown request response = %+v, want UNSUPPORTED_MESSAGE id=77", resp)
	}
	// 未知类型（0x20..0x3F 范围外的已定义类型？0x15..0x1E 未分配）→ 同样 UNSUPPORTED_MESSAGE。
	resp, err = f.host.callFrameWithID(protocol.MessageType(0x15), 78, protocol.Frame{Type: protocol.MessageType(0x15), Payload: []byte(`{"id":78}`)})
	if err != nil || resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeUnsupportedMessage || resp.ID != 78 {
		t.Fatalf("unassigned request 0x15 response = %+v err=%v, want UNSUPPORTED_MESSAGE id=78", resp, err)
	}

	// ---- 已知请求但 JSON 类型错误 → BAD_REQUEST（id 能解析则回显）----
	resp, err = f.host.callFrameWithID(protocol.TypePing, 5, protocol.Frame{Type: protocol.TypePing, Payload: []byte(`{"id":5,"client_time":"not-a-number"}`)})
	if err != nil {
		t.Fatalf("malformed PING call error: %v", err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest || resp.ID != 5 {
		t.Fatalf("malformed PING response = %+v, want BAD_REQUEST id=5", resp)
	}
	// ---- id == 0 → BAD_REQUEST（id=0 回显）----
	resp, err = f.host.callFrameWithID(protocol.TypePing, 0, protocol.Frame{Type: protocol.TypePing, Payload: []byte(`{"id":0}`)})
	if err != nil {
		t.Fatalf("id=0 PING call error: %v", err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest {
		t.Fatalf("id=0 PING response = %+v, want BAD_REQUEST", resp)
	}
	// 2 次畸形后连接仍可用（阈值 3 才关闭）：正常 PING 成功。
	_ = callOK[protocol.PingData](t, f.host, protocol.TypePing, &protocol.PingRequest{})
	// 第 3 次畸形请求（非法十六进制网络 ID）：BAD_REQUEST 后连接以 ConnErrProtocolError 关闭。
	resp, err = f.host.callFrameWithID(protocol.TypeNetworkGet, 6, protocol.Frame{Type: protocol.TypeNetworkGet, Payload: []byte(`{"id":6,"network_id":"zz"}`)})
	if err != nil || resp.OK || resp.Error == nil || resp.Error.Code != protocol.CodeBadRequest || resp.ID != 6 {
		t.Fatalf("invalid hex network_id response = %+v err=%v, want BAD_REQUEST id=6", resp, err)
	}
	f.host.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	// ---- 同一连接累计 3 次畸形请求 → 第 3 次响应后 ConnErrProtocolError 关闭 ----
	bad := env.dialRaw(t)
	bad.hello()
	for i := 0; i < 3; i++ {
		_, _ = bad.callFrameWithID(protocol.TypePing, uint64(100+i), protocol.Frame{Type: protocol.TypePing, Payload: []byte(`{"id":100,"client_time":"bad"}`)})
	}
	bad.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	// ---- 首帧非 HELLO → ConnErrProtocolError ----
	first := env.dialRaw(t)
	frame, _ := protocol.RequestFrame(protocol.TypePing, &protocol.PingRequest{})
	_ = first.sendFrame(frame)
	first.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	// ---- 重复 HELLO → ConnErrProtocolError ----
	dup := env.dialRawHello(t)
	dup.sendFrame(mustReqFrame(t, protocol.TypeHello, &protocol.HelloRequest{Protocol: 2}))
	dup.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	// ---- 控制流上发送事件/响应/中继前导类型 → ConnErrProtocolError ----
	for _, typ := range []protocol.MessageType{protocol.TypeEventNetworkState, protocol.MessageType(0x80 | 0x01), protocol.TypeStreamHello} {
		badc := env.dialRawHello(t)
		_ = badc.sendFrame(protocol.Frame{Type: typ, Payload: []byte(`{}`)})
		badc.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
	}

	// ---- 认证前载荷超 MaxPreAuthPayload(4096)、认证后超 max_control_payload(131072) → ConnErrProtocolError ----
	pre := env.dialRawHello(t)
	bigPre := make([]byte, protocol.MaxPreAuthPayload+64)
	for i := range bigPre {
		bigPre[i] = ' '
	}
	copy(bigPre, []byte(`{"id":9,"client_time":1}`))
	_ = pre.sendFrame(protocol.Frame{Type: protocol.TypePing, Payload: bigPre})
	pre.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	hostNew := env.dialRaw(t)
	hostNew.hostLogin(env)
	over := make([]byte, protocol.DefaultLimits().MaxControlPayload+64)
	for i := range over {
		over[i] = ' '
	}
	copy(over, []byte(`{"id":9,"client_time":1}`))
	_ = hostNew.sendFrame(protocol.Frame{Type: protocol.TypePing, Payload: over})
	hostNew.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)

	// ---- 帧头 flags/reserved 非零 / 未知版本 → ConnErrProtocolError（直接写原始字节）----
	badHdr := env.dialRawHello(t)
	// 帧头：version(1)=2, type(2)=0x1F, flags(1)=1(非法), reserved(1)=0, length(4)=2, payload "{}"
	raw := []byte{2, 0, byte(protocol.TypePing), 1, 0, 0, 0, 0, 2, '{', '}'}
	_ = badHdr.writeBytes(raw)
	badHdr.expectClosed(protocol.ConnErrProtocolError, 4*time.Second)
}

func mustReqFrame(t *testing.T, typ protocol.MessageType, req any) protocol.Frame {
	t.Helper()
	f, err := protocol.RequestFrame(typ, req)
	if err != nil {
		t.Fatalf("RequestFrame(%s): %v", typ, err)
	}
	return f
}

// TestQA09_LimitsResourcesAndRateLimits 验证通告 Limits、网络/成员/隧道总数上限、端口唯一性、参数校验、玩家配额顺序、
// 控制请求限流与关闭、UDP 分片硬上限。
func TestQA09_LimitsResourcesAndRateLimits(t *testing.T) {
	t.Run("advertised_limits_and_resource_caps", func(t *testing.T) {
		env := newQAEnv(t, func(cfg *config.ServerConfig) {
			cfg.Limits.MaxNetworks = 1
			cfg.Limits.MaxTunnelsPerNetwork = 3
			cfg.Limits.MaxMembersPerNetwork = 3
			cfg.Limits.MaxControlPayload = 65536 // 最小值（合法）
		})
		c := env.dialRaw(t)
		sh := c.hello()
		want := protocol.DefaultLimits()
		want.MaxNetworks = 1
		want.MaxTunnelsPerNetwork = 3
		want.MaxMembersPerNetwork = 3
		want.MaxControlPayload = 65536
		if sh.Limits != want {
			t.Fatalf("SERVER_HELLO limits = %+v, want %+v", sh.Limits, want)
		}
		// 用该连接认证房主并建第一个网络。
		callOK[protocol.HostAuthData](t, c, protocol.TypeHostAuth, &protocol.HostAuthRequest{Signature: protocol.SignHostAuth(env.hostPriv, c.lastNonce)})
		nid := qaNewNetworkID(t)
		callOK[protocol.NetworkData](t, c, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: nid, Name: "QA 上限网络", DeviceName: "CapHostPC"})
		// 同 ID 再现 → NETWORK_EXISTS；新 ID → NETWORK_LIMIT（顺序：已存在先于上限）。
		callErrAPI(t, c, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: nid, Name: "dup", DeviceName: "CapHostPC"}, protocol.CodeNetworkExists)
		callErrAPI(t, c, protocol.TypeNetworkCreate, &protocol.NetworkCreateRequest{NetworkID: qaNewNetworkID(t), Name: "second", DeviceName: "CapHostPC"}, protocol.CodeNetworkLimit)

		// 隧道参数校验（BAD_REQUEST）。
		for i, req := range []*protocol.TunnelCreateRequest{
			{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "", Protocol: "tcp", LocalPort: 1, ExternalPort: 50001},
			{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "x", Protocol: "TCP", LocalPort: 1, ExternalPort: 50001},
			{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "x", Protocol: "sctp", LocalPort: 1, ExternalPort: 50001},
			{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 0, ExternalPort: 50001},
			{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 65536},
			{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "x", Protocol: "tcp", LocalPort: 65536, ExternalPort: 50001},
			{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: strings.Repeat("n", 97), Protocol: "tcp", LocalPort: 1, ExternalPort: 50001},
			{NetworkID: nid, ServiceID: protocol.ServiceID{}, Name: "x", Protocol: "tcp", LocalPort: 1, ExternalPort: 50001},
		} {
			callErrAPI(t, c, protocol.TypeTunnelCreate, req, protocol.CodeBadRequest)
			_ = i
		}
		t1 := qaNewServiceID(t)
		rawCreateTunnel(t, c, nid, t1, "tcp-1", "tcp", 29001, 50001)
		// service_id 已存在 → TUNNEL_EXISTS。
		callErrAPI(t, c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: nid, ServiceID: t1, Name: "dup", Protocol: "tcp", LocalPort: 29002, ExternalPort: 50002}, protocol.CodeTunnelExists)
		// 同 (protocol, external_port) 冲突 → PORT_CONFLICT。
		callErrAPI(t, c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "conflict", Protocol: "tcp", LocalPort: 29002, ExternalPort: 50001}, protocol.CodePortConflict)
		// 不同协议同端口允许，local_port 可重复。
		t2 := qaNewServiceID(t)
		rawCreateTunnel(t, c, nid, t2, "udp-same-port", "udp", 29001, 50001)
		t3 := qaNewServiceID(t)
		rawCreateTunnel(t, c, nid, t3, "tcp-2", "tcp", 29001, 50002)
		// 达到 max_tunnels_per_network=3：新 tunnel → TUNNEL_LIMIT；已存在 service_id → TUNNEL_EXISTS（顺序）。
		callErrAPI(t, c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: nid, ServiceID: qaNewServiceID(t), Name: "over-limit", Protocol: "tcp", LocalPort: 29003, ExternalPort: 50003}, protocol.CodeTunnelLimit)
		callErrAPI(t, c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: nid, ServiceID: t2, Name: "dup-limit", Protocol: "udp", LocalPort: 29003, ExternalPort: 50004}, protocol.CodeTunnelExists)

		// 成员上限 3：加入 3 个后第 4 个 → MEMBER_LIMIT（邀请本身有效）。
		for i := 0; i < 3; i++ {
			key, _ := func() (protocol.InviteKey, protocol.InviteRecord) {
				k := qaNewInviteKey(t)
				d := callOK[protocol.InviteData](t, c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: nid, KeyHash: k.Hash(), TTLSeconds: 86400})
				return k, d.Invite
			}()
			jc := env.dialRawHello(t)
			callOK[protocol.MemberAuthData](t, jc, protocol.TypeMemberJoin, &protocol.MemberJoinRequest{NetworkID: nid, InviteKey: key, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("cap-member-" + itoaInt(i)), DeviceName: "CapMember" + itoaInt(i) + "PC"})
		}
		key4, _ := func() (protocol.InviteKey, protocol.InviteRecord) {
			k := qaNewInviteKey(t)
			d := callOK[protocol.InviteData](t, c, protocol.TypeInviteCreate, &protocol.InviteCreateRequest{NetworkID: nid, KeyHash: k.Hash(), TTLSeconds: 86400})
			return k, d.Invite
		}()
		expectJoinErr(t, env, &protocol.MemberJoinRequest{NetworkID: nid, InviteKey: key4, DevicePublicKey: qaNewDeviceSeed(t).PublicKey(), FingerprintHash: qaFPHash("cap-member-over"), DeviceName: "CapOverPC"}, protocol.CodeMemberLimit)
	})

	t.Run("player_quota_create_order", func(t *testing.T) {
		env := newQAEnv(t, nil)
		f := newRawFixture(t, env, "QA 玩家配额创建")
		p := f.join(t, "quota-create", protocol.RolePlayer)
		s1, s2 := qaNewServiceID(t), qaNewServiceID(t)
		rawCreateTunnel(t, p.c, f.nid, s1, "p1", "tcp", 29101, 51001)
		rawCreateTunnel(t, p.c, f.nid, s2, "p2", "tcp", 29102, 51002)
		// 第 3 条：即使端口冲突也先报 QUOTA_EXCEEDED（顺序 6 先于 7）。
		callErrAPI(t, p.c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: f.nid, ServiceID: qaNewServiceID(t), Name: "p3", Protocol: "tcp", LocalPort: 29103, ExternalPort: 51001}, protocol.CodeQuotaExceeded)
		callErrAPI(t, p.c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: f.nid, ServiceID: qaNewServiceID(t), Name: "p3b", Protocol: "tcp", LocalPort: 29103, ExternalPort: 51003}, protocol.CodeQuotaExceeded)
		// 重复 service_id 先于配额 → TUNNEL_EXISTS。
		callErrAPI(t, p.c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: f.nid, ServiceID: s1, Name: "dup", Protocol: "tcp", LocalPort: 29103, ExternalPort: 51003}, protocol.CodeTunnelExists)
		// 管理员不受 2 条配额限制；降玩家后超额者 quota_disabled（前面已覆盖）。
		// 访客创建 → FORBIDDEN。
		g := f.join(t, "quota-guest", protocol.RoleGuest)
		callErrAPI(t, g.c, protocol.TypeTunnelCreate, &protocol.TunnelCreateRequest{NetworkID: f.nid, ServiceID: qaNewServiceID(t), Name: "g", Protocol: "tcp", LocalPort: 29104, ExternalPort: 51004}, protocol.CodeForbidden)
	})

	t.Run("control_rate_limit", func(t *testing.T) {
		env := newQAEnv(t, func(cfg *config.ServerConfig) {
			cfg.RateLimits.ControlRequestsPerSecondPerConn = 2
		})
		c := env.dialRawHello(t)
		limited := 0
		closedErr := false
		for i := 0; i < 40; i++ {
			resp, err := c.call(protocol.TypePing, &protocol.PingRequest{})
			if err != nil {
				closedErr = true
				break
			}
			if !resp.OK && resp.Error != nil && resp.Error.Code == protocol.CodeRateLimited {
				limited++
				if resp.Error.RetryAfterMS < 0 {
					t.Fatalf("RATE_LIMITED retry_after_ms negative: %d", resp.Error.RetryAfterMS)
				}
			}
		}
		if limited == 0 {
			t.Fatal("control rate limit (2 req/s) never triggered during 40 rapid PINGs")
		}
		if !closedErr {
			// 持续滥用达阈值后应断开；若循环结束仍未断开则等待关闭。
			c.expectClosed(protocol.ConnErrRateLimited, 3*time.Second)
		} else {
			// 已断开：若曾限流则关闭码应为 ConnErrRateLimited（或连接因限流关闭）。
			c.expectClosed(protocol.ConnErrRateLimited, 3*time.Second)
		}
	})

	t.Run("datagram_and_fragment_hard_limits", func(t *testing.T) {
		sid := qaNewServiceID(t)
		nid := qaNewNetworkID(t)
		hdr := protocol.DatagramHeader{Version: protocol.DatagramVersion, Kind: protocol.DatagramKindUDP, FlowID: 1, MsgID: 1, FragIndex: 0, FragCount: 1, ServiceID: sid, NetworkID: nid}
		// 单 UDP 载荷 > 65507 → 拒绝（不一致：IPv4 UDP 上限）。
		if _, err := protocol.FragmentUDP(hdr, make([]byte, protocol.MaxUDPPayloadSize+1), protocol.MaxRelayDatagramSize); err == nil {
			t.Fatal("FragmentUDP accepted payload > MaxUDPPayloadSize")
		}
		// maxDatagramSize 非法（< 头大小+1 或 > 协议硬上限 1200）→ 拒绝。
		for _, mds := range []int{0, 39, 40, protocol.MaxRelayDatagramSize + 1, 65535} {
			if _, err := protocol.FragmentUDP(hdr, []byte("abc"), mds); err == nil {
				t.Fatalf("FragmentUDP accepted invalid maxDatagramSize %d", mds)
			}
		}
		// 合法上限：精确 1200 字节单分片、1160 分片 chunk。
		pkts, err := protocol.FragmentUDP(hdr, make([]byte, 1160), protocol.MaxRelayDatagramSize)
		if err != nil || len(pkts) != 1 || len(pkts[0]) != 1200 {
			t.Fatalf("FragmentUDP(1160 @1200) = %d pkts err=%v, want 1 packet of 1200 bytes", len(pkts), err)
		}
		if _, _, err := protocol.DecodeDatagram(pkts[0]); err != nil {
			t.Fatalf("DecodeDatagram: %v", err)
		}
		// 超长 chunk / flags 非零 / flow_id=0 / network_id 零 → 解码/编码拒绝。
		bad := append([]byte(nil), pkts[0][:40]...)
		bad = append(bad, make([]byte, 1161)...)
		if _, _, err := protocol.DecodeDatagram(bad); !errors.Is(err, protocol.ErrInvalidDatagram) {
			t.Fatalf("DecodeDatagram(overlong chunk) error = %v, want ErrInvalidDatagram", err)
		}
		for name, mutate := range map[string]func([]byte){
			"version": func(b []byte) { b[0] = 1 },
			"kind":    func(b []byte) { b[1] = 9 },
			"flags":   func(b []byte) { b[2] = 1 },
			"flow0":   func(b []byte) { b[4], b[5], b[6], b[7] = 0, 0, 0, 0 },
		} {
			b := append([]byte(nil), pkts[0]...)
			mutate(b)
			if _, _, err := protocol.DecodeDatagram(b); !errors.Is(err, protocol.ErrInvalidDatagram) {
				t.Fatalf("DecodeDatagram(%s mutated) error = %v, want ErrInvalidDatagram", name, err)
			}
		}
	})
}

// TestQA09_SourceCopyWithoutGit 在“无 .git 的源码副本”中构建并运行核心测试与一组 QA 测试，
// 验证构建/测试不依赖仓库 .git 元数据或工作区运行产物。
func TestQA09_SourceCopyWithoutGit(t *testing.T) {
	if os.Getenv("GAMELINK_QA_COPY_CHILD") == "1" {
		t.Skip("child run inside source copy")
	}
	if runtime.GOOS != "windows" {
		t.Skip("workspace go toolchain path is Windows-specific; covered on Windows CI")
	}
	root := qaRepoRoot(t)
	goExe := filepath.Join(root, ".tools", "go", "bin", "go.exe")
	if _, err := os.Stat(goExe); err != nil {
		t.Skipf("workspace go toolchain not found at %s", goExe)
	}
	copyDir := filepath.Join(t.TempDir(), "source-copy")
	files := qaCandidateFiles(t, root)
	copied := 0
	for _, rel := range files {
		// 不复制可执行文件/二进制（候选集本应已排除，此处再做防御）。
		if strings.HasSuffix(strings.ToLower(rel), ".exe") {
			continue
		}
		src := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(src)
		if err != nil || info.IsDir() {
			continue
		}
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		dst := filepath.Join(copyDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
		copied++
	}
	if copied < 80 {
		t.Fatalf("copied only %d files, copy incomplete", copied)
	}
	if _, err := os.Stat(filepath.Join(copyDir, ".git")); err == nil {
		t.Fatal("source copy unexpectedly contains .git")
	}
	// 绝不让副本里的测试再递归创建副本。
	env := append(os.Environ(),
		"GOROOT="+filepath.Join(root, ".tools", "go"),
		"GOTOOLCHAIN=local",
		"GOPATH="+filepath.Join(root, ".tools", "gopath"),
		"GOCACHE="+filepath.Join(root, ".tools", "gocache"),
		"GOTMPDIR="+filepath.Join(root, ".tools", "tmp"),
		"GOTELEMETRY=off",
		"GOSUMDB=sum.golang.google.cn",
		"GAMELINK_QA_COPY_CHILD=1",
	)
	run := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, goExe, args...)
		cmd.Dir = copyDir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			tail := string(out)
			if len(tail) > 4000 {
				tail = tail[len(tail)-4000:]
			}
			t.Fatalf("copy-tree go %s failed: %v\n%s", strings.Join(args, " "), err, tail)
		}
		return string(out)
	}
	// 1) 无 .git 副本中构建全部根模块包。
	run("build", "./...")
	// 2) 运行全部共享包/服务端/客户端/CLI 测试。
	out := run("test", "-count=1", "./pkg/...", "./server/...", "./client/...", "./cmd/...")
	t.Logf("copy-tree core tests output tail:\n%s", tailLines(out, 12))
	// 3) 在副本中运行一组不依赖 .git 的 QA 测试与仓库扫描（验证 git 缺失时回退文件遍历）。
	run("test", "-count=1", "./tests/", "-run", "TestQA01_ClientSidePrecheckRejects|TestQA02_InviteLifecycleServer|TestQA03_FingerprintHashFormat")
	run("test", "-count=1", "./tests/", "-run", "TestQA09_RepositoryHygieneAndSecretScan")
}

func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

var _ = bytes.Equal
