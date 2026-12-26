package client

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// oldServer 是一个最小化的“v0.2.4 旧服务端”仿制品（仅测试用）：它不识别 HELLO.capabilities/VLAN：
//   - SERVER_HELLO 省略 capabilities/vlan（旧形状，protocol=2）；
//   - CAPABILITY_QUERY 返回 UNSUPPORTED_MESSAGE 并保持连接；
//   - VLAN_* 请求同样返回 UNSUPPORTED_MESSAGE 并计数（客户端对旧服务端不应发送任何 VLAN_* 请求）。
//
// 它实现房主 CreateHostNetwork 所需的最小流程（HELLO/HOST_AUTH/NETWORK_CREATE/NETWORK_OPEN/INVITE_LIST/NETWORK_GET），
// 用于真实验证客户端对旧服务端的兼容降级路径（无需旧二进制）。
type oldServer struct {
	t        *testing.T
	addr     string
	fp       protocol.Fingerprint
	hostKey  string
	mu       sync.Mutex
	hello    *protocol.HelloRequest
	capQs    int
	vlanReqs int

	snapMu  sync.Mutex
	network protocol.NetworkState
}

func newOldServer(t *testing.T) *oldServer {
	t.Helper()
	cert, err := transport.GenerateSelfSignedCert("game-link-old-v024-test", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("old server cert: %v", err)
	}
	tlsCert, fp, err := transport.LoadServerCertificate(cert.CertPEM, cert.KeyPEM)
	if err != nil {
		t.Fatalf("old server load cert: %v", err)
	}
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatalf("old server host key: %v", err)
	}
	lis, err := quic.ListenAddr("127.0.0.1:0", transport.ServerTLSConfig(tlsCert), transport.ServerQUICConfig(protocol.DefaultLimits()))
	if err != nil {
		t.Fatalf("old server listen: %v", err)
	}
	o := &oldServer{t: t, addr: lis.Addr().String(), fp: fp, hostKey: hostKey}
	go func() {
		for {
			conn, aerr := lis.Accept(context.Background())
			if aerr != nil {
				return
			}
			go o.handleConn(conn)
		}
	}()
	t.Cleanup(func() { _ = lis.Close() })
	return o
}

func (o *oldServer) counts() (capQs, vlanReqs int, hello *protocol.HelloRequest) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var hcp *protocol.HelloRequest
	if o.hello != nil {
		v := *o.hello
		hcp = &v
	}
	return o.capQs, o.vlanReqs, hcp
}

func (o *oldServer) currentNetwork(createReq protocol.NetworkCreateRequest, name string, id protocol.NetworkID) protocol.NetworkState {
	o.snapMu.Lock()
	defer o.snapMu.Unlock()
	if o.network.NetworkID.IsZero() {
		now := time.Now().Unix()
		o.network = protocol.NetworkState{
			NetworkID: id,
			Name:      name,
			Revision:  1,
			Host:      protocol.HostState{DeviceName: "OldHostPC", Online: true, LastSeenAt: now},
			Members:   []protocol.Member{},
			Tunnels:   []protocol.Tunnel{},
			CreatedAt: now,
			UpdatedAt: now,
		}
	}
	if o.network.NetworkID == id && name != "" {
		// 同 ID 重连保持快照不变。
	}
	return o.network
}

func (o *oldServer) handleConn(conn *quic.Conn) {
	defer func() { _ = conn.CloseWithError(0, "old server done") }()
	stream, err := conn.AcceptStream(context.Background())
	if err != nil {
		return
	}
	fw := protocol.NewFrameWriter(stream)
	writeErr := func(reqType protocol.MessageType, id uint64, code, msg string) bool {
		return fw.WriteFrame(protocol.ErrorFrame(reqType, id, code, msg)) == nil
	}
	writeOK := func(reqType protocol.MessageType, id uint64, data any) bool {
		f, ferr := protocol.OKFrame(reqType, id, data)
		if ferr != nil {
			return false
		}
		return fw.WriteFrame(f) == nil
	}
	for {
		f, rerr := protocol.ReadFrame(stream, protocol.MaxControlPayload)
		if rerr != nil {
			if !errors.Is(rerr, net.ErrClosed) {
				_ = rerr
			}
			return
		}
		if !f.Type.IsRequest() {
			return
		}
		switch f.Type {
		case protocol.TypeHello:
			var req protocol.HelloRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			o.mu.Lock()
			cp := req
			o.hello = &cp
			o.mu.Unlock()
			nonce, nerr := protocol.NewNonce()
			if nerr != nil {
				return
			}
			// 旧服务端响应：无 capabilities / vlan 字段。
			data := protocol.ServerHelloData{
				Protocol:   protocol.ProtocolVersion,
				Nonce:      nonce,
				ServerTime: time.Now().Unix(),
				ServerName: "old-v024",
				Limits:     protocol.DefaultLimits(),
			}
			if !writeOK(protocol.TypeHello, req.ID, data) {
				return
			}
		case protocol.TypeHostAuth:
			var req protocol.HostAuthRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			if !writeOK(protocol.TypeHostAuth, req.ID, protocol.HostAuthData{ServerTime: time.Now().Unix()}) {
				return
			}
		case protocol.TypeNetworkCreate:
			var req protocol.NetworkCreateRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			snap := o.currentNetwork(req, req.Name, req.NetworkID)
			if !writeOK(protocol.TypeNetworkCreate, req.ID, protocol.NetworkData{Network: snap}) {
				return
			}
		case protocol.TypeNetworkOpen:
			var req protocol.NetworkOpenRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			snap := o.currentNetwork(protocol.NetworkCreateRequest{NetworkID: req.NetworkID}, "", req.NetworkID)
			if !writeOK(protocol.TypeNetworkOpen, req.ID, protocol.NetworkData{Network: snap}) {
				return
			}
		case protocol.TypeNetworkGet:
			var req protocol.NetworkGetRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			snap := o.currentNetwork(protocol.NetworkCreateRequest{NetworkID: req.NetworkID}, "", req.NetworkID)
			if !writeOK(protocol.TypeNetworkGet, req.ID, protocol.NetworkData{Network: snap}) {
				return
			}
		case protocol.TypeInviteList:
			var req protocol.InviteListRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			if !writeOK(protocol.TypeInviteList, req.ID, protocol.InviteListData{Invites: []protocol.InviteRecord{}}) {
				return
			}
		case protocol.TypeCapabilityQuery:
			var req protocol.CapabilityQueryRequest
			if protocol.DecodePayload(f, &req) != nil {
				return
			}
			o.mu.Lock()
			o.capQs++
			o.mu.Unlock()
			if !writeErr(protocol.TypeCapabilityQuery, req.ID, protocol.CodeUnsupportedMessage, "unsupported message type") {
				return
			}
		case protocol.TypeVLANRoomList, protocol.TypeVLANRoomCreate, protocol.TypeVLANRoomUpdate,
			protocol.TypeVLANRoomDelete, protocol.TypeVLANJoin, protocol.TypeVLANLeave, protocol.TypeVLANLeaseRequest:
			var hdr struct {
				ID uint64 `json:"id"`
			}
			if protocol.DecodePayload(f, &hdr) != nil {
				return
			}
			o.mu.Lock()
			o.vlanReqs++
			o.mu.Unlock()
			// 旧服务端通用未知消息行为：UNSUPPORTED_MESSAGE 并保持连接（若客户端错误发送了 VLAN_*，本测试将据此失败）。
			if !writeErr(f.Type, hdr.ID, protocol.CodeUnsupportedMessage, "unsupported message type") {
				return
			}
		default:
			var hdr struct {
				ID uint64 `json:"id"`
			}
			if protocol.DecodePayload(f, &hdr) != nil {
				return
			}
			if !writeErr(f.Type, hdr.ID, protocol.CodeUnsupportedMessage, "unsupported in old server") {
				return
			}
		}
	}
}

// TestVLANOldServerUnsupportedExplicitAndNonFatal 验证对旧服务端（无 VLAN 能力）的完整兼容降级：
// HELLO 能力缺失 → 明确不可用状态（不崩溃、不发送 VLAN 请求）；CAPABILITY_QUERY → 回退 HELLO 结果（不是错误）；
// 所有 VLAN 操作返回可识别 VLAN_UNSUPPORTED；连接保持在线可用。
func TestVLANOldServerUnsupportedExplicitAndNonFatal(t *testing.T) {
	old := newOldServer(t)
	dir := filepath.Join(t.TempDir(), "client")
	fp := newFP("test/vlan-old-host")
	m, err := NewManager(Options{
		DataDir:           dir,
		FingerprintFunc:   fp.hash,
		DeviceNameFunc:    func() string { return "OldHostPC" },
		ConnectTimeout:    4 * time.Second,
		RequestTimeout:    2 * time.Second,
		ReconnectMinDelay: 30 * time.Millisecond,
		ReconnectMaxDelay: 150 * time.Millisecond,
		EventBuffer:       128,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if _, err = m.AddHostServer(old.addr, old.hostKey); err != nil {
		t.Fatalf("AddHostServer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	probed, err := m.ProbeHostFingerprint(ctx, old.addr)
	if err != nil || probed != old.fp {
		t.Fatalf("ProbeHostFingerprint = %v err=%v, want %v", probed, err, old.fp)
	}
	if err = m.ConfirmHostFingerprint(old.addr, probed); err != nil {
		t.Fatalf("ConfirmHostFingerprint: %v", err)
	}
	st, err := m.CreateHostNetwork(ctx, old.addr, "旧服务端网络")
	if err != nil {
		t.Fatalf("CreateHostNetwork against old server: %v", err)
	}
	nid := st.NetworkID
	if st.State != StateOnline || !st.Connected || st.ErrorCode != "" {
		t.Fatalf("old server host network status wrong: %+v", st)
	}

	// 1) HELLO 上报 2.0.5 且携带 capabilities=["vlan"]（旧服务端忽略未知字段，不崩溃）。
	waitFor(t, 2*time.Second, "old server captured HELLO", func() bool {
		_, _, h := old.counts()
		return h != nil
	})
	capQs, vlanReqs, hello := old.counts()
	if hello.ClientVersion != "2.0.5" || hello.Protocol != protocol.ProtocolVersion || !protocol.HasCapability(hello.Capabilities, protocol.CapabilityVLAN) {
		t.Fatalf("client HELLO wrong: version=%q protocol=%d capabilities=%v", hello.ClientVersion, hello.Protocol, hello.Capabilities)
	}
	if capQs != 0 || vlanReqs != 0 {
		t.Fatalf("unexpected early capability/vlan requests: capQs=%d vlanReqs=%d", capQs, vlanReqs)
	}

	// 2) 旧服务端：明确的可识别“不支持 VLAN”状态（不报未知消息、不崩溃），且客户端未发送 VLAN 请求。
	vs := waitVLANStatus(t, m, nid, 3*time.Second, "old server VLAN state explicit unsupported", func(vs VLANStatus) bool {
		return vs.Connected && vs.CapabilityKnown && !vs.Supported && vs.UnsupportedReason != ""
	})
	if vs.Supported || vs.Synced || vs.Active || vs.Capability != nil || vs.UnsupportedReason == "" {
		t.Fatalf("old server VLANStatus wrong: %+v", vs)
	}
	if vs.Capabilities == nil || len(vs.Capabilities) != 0 {
		t.Fatalf("old server capabilities should be non-nil empty: %v", vs.Capabilities)
	}
	if vs.Rooms == nil || vs.Leases == nil || len(vs.Rooms) != 0 || len(vs.Leases) != 0 || vs.MyLease != nil || vs.MyRoom != nil {
		t.Fatalf("old server VLAN snapshot should be empty non-nil arrays: %+v", vs)
	}
	if vs.CanManageRooms || vs.CanJoin {
		t.Fatalf("old server VLAN permissions must be false: %+v", vs)
	}
	_, vlanReqs, _ = old.counts()
	if vlanReqs != 0 {
		t.Fatalf("client must not send VLAN_* requests to old server, got %d", vlanReqs)
	}
	nst, _ := m.Status(nid)
	if nst.VLAN == nil || nst.VLAN.Supported || nst.Permissions.CanManageVLANRooms || nst.Permissions.CanJoinVLAN {
		t.Fatalf("old server NetworkStatus.VLAN/Permissions wrong: vlan=%+v perms=%+v", nst.VLAN, nst.Permissions)
	}

	// 3) CAPABILITY_QUERY 被旧服务端以 UNSUPPORTED_MESSAGE 拒绝：回退 HELLO 结果，返回明确状态而非错误，连接保持。
	caps, err := m.QueryCapabilities(ctx, nid)
	if err != nil {
		t.Fatalf("QueryCapabilities on old server should fallback without error, got %v", err)
	}
	if caps.VLANSupported || caps.VLAN != nil || caps.Source != "hello" || caps.UnsupportedReason == "" {
		t.Fatalf("QueryCapabilities fallback wrong: %+v", caps)
	}
	if caps.Capabilities == nil || len(caps.Capabilities) != 0 {
		t.Fatalf("fallback capabilities should be non-nil empty: %v", caps.Capabilities)
	}
	waitFor(t, 2*time.Second, "old server saw CAPABILITY_QUERY", func() bool { q, _, _ := old.counts(); return q == 1 })
	// 连接未断：再次查询与刷新网络仍成功（旧服务端保持连接；客户端没有因未知消息崩溃/断开）。
	caps2, err := m.QueryCapabilities(ctx, nid)
	if err != nil || caps2.VLANSupported || caps2.Source != "hello" {
		t.Fatalf("second QueryCapabilities on old server = %+v err=%v", caps2, err)
	}
	if _, err = m.RefreshNetwork(ctx, nid); err != nil {
		t.Fatalf("RefreshNetwork after unknown-message responses failed (connection should stay alive): %v", err)
	}
	if nst, _ = m.Status(nid); nst.State != StateOnline || !nst.Connected {
		t.Fatalf("network should remain online after capability fallback: state=%s connected=%v", nst.State, nst.Connected)
	}

	// 4) 所有 VLAN 操作在旧服务端上返回可识别 VLAN_UNSUPPORTED（非致命、不发送 VLAN_* 请求、不改变连接）。
	validRoom := "0123456789abcdef"
	checkUnsupported := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected VLAN_UNSUPPORTED, got nil", what)
		}
		if code := ErrorCode(err); code != ErrCodeVLANUnsupported {
			t.Fatalf("%s: code=%s (%v), want VLAN_UNSUPPORTED", what, code, err)
		}
		var ce *Error
		if !errors.As(err, &ce) || ce.Terminal {
			t.Fatalf("%s: expected non-terminal *Error, got %#v", what, err)
		}
		if msg := ce.Message; !strings.Contains(msg, "VLAN") || !strings.Contains(msg, "服务端") {
			t.Fatalf("%s: error message not informative: %q", what, msg)
		}
		if ErrorText(ErrCodeVLANUnsupported) == "" {
			t.Fatalf("ErrorText(VLAN_UNSUPPORTED) empty")
		}
	}
	_, err = m.RefreshVLAN(ctx, nid)
	checkUnsupported("RefreshVLAN", err)
	_, err = m.CreateVLANRoom(ctx, nid, roomInputMain())
	checkUnsupported("CreateVLANRoom", err)
	_, err = m.UpdateVLANRoom(ctx, nid, validRoom, roomInputMain())
	checkUnsupported("UpdateVLANRoom", err)
	_, err = m.DeleteVLANRoom(ctx, nid, validRoom)
	checkUnsupported("DeleteVLANRoom", err)
	_, err = m.JoinVLANAuto(ctx, nid, validRoom)
	checkUnsupported("JoinVLANAuto", err)
	_, err = m.JoinVLANStatic(ctx, nid, validRoom, "10.42.0.100")
	checkUnsupported("JoinVLANStatic", err)
	_, err = m.LeaveVLAN(ctx, nid, validRoom)
	checkUnsupported("LeaveVLAN", err)
	_, err = m.RequestVLANLeaseAuto(ctx, nid, validRoom)
	checkUnsupported("RequestVLANLeaseAuto", err)
	_, err = m.RequestVLANLeaseStatic(ctx, nid, validRoom, "10.42.0.100")
	checkUnsupported("RequestVLANLeaseStatic", err)
	checkUnsupported("SendVLANPacket", m.SendVLANPacket(nid, makeTestIPv4(t, "10.42.0.10", "10.42.0.11", []byte("old-server-send"))))
	// 本地参数错误仍优先于“不支持”（例如非法 room_id）——API 语义一致。
	_, err = m.JoinVLANAuto(ctx, nid, "bad-room")
	expectCode(t, err, ErrCodeInvalidArgument, "JoinVLANAuto malformed room id on old server")
	// 旧服务端从未收到任何 VLAN_*（0x21..0x27）请求；CAPABILITY_QUERY 仅 2 次。
	capQs, vlanReqs, _ = old.counts()
	if vlanReqs != 0 {
		t.Fatalf("old server received %d VLAN_* requests, want 0", vlanReqs)
	}
	if capQs != 2 {
		t.Fatalf("old server CAPABILITY_QUERY count = %d, want 2", capQs)
	}
	// 连接依旧在线；最后再复核一次能力仍正常回退。
	if caps3, cerr := m.QueryCapabilities(ctx, nid); cerr != nil || caps3.VLANSupported {
		t.Fatalf("QueryCapabilities after VLAN ops on old server = %+v err=%v", caps3, cerr)
	}
	if nst, _ = m.Status(nid); nst.State != StateOnline || !nst.Connected {
		t.Fatalf("network went offline after VLAN ops on old server: state=%s connected=%v err=%s", nst.State, nst.Connected, nst.ErrorCode)
	}
}
