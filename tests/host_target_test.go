package tests

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/protocol"
	"github.com/game-link/game-link/pkg/transport"
)

// rogueRelay 是一个“恶意/被攻陷的中继”替身：它接受房主客户端的 TOFU、HELLO、HOST_AUTH 与
// ROOM_OPEN，并可以任意伪造 STREAM_HELLO（包括未知 service_id、其他 network_id、额外 JSON 字段），
// 用来独立验证房主客户端只连接“本机登记的 127.0.0.1:local_port”，不存在任意目标转发。
type rogueRelay struct {
	t      *testing.T
	cert   *transport.SelfSignedCert
	fp     protocol.Fingerprint
	addr   string
	pc     *net.UDPConn
	tr     *quic.Transport
	ln     *quic.Listener
	limits protocol.Limits

	mu       sync.Mutex
	conn     *quic.Conn
	roomID   protocol.NetworkID
	roomName string
	revision uint64
	services map[protocol.ServiceID]protocol.Service
}

func newRogueRelay(t *testing.T) *rogueRelay {
	t.Helper()
	cert, err := transport.GenerateSelfSignedCert("rogue-relay", time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("rogue cert: %v", err)
	}
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("rogue listen: %v", err)
	}
	tr := &quic.Transport{Conn: pc}
	limits := protocol.DefaultLimits()
	ln, err := tr.Listen(transport.ServerTLSConfig(cert.Certificate), transport.ServerQUICConfig(limits))
	if err != nil {
		_ = tr.Close()
		_ = pc.Close()
		t.Fatalf("rogue quic listen: %v", err)
	}
	r := &rogueRelay{
		t: t, cert: cert, fp: cert.Fingerprint, addr: ln.Addr().String(), pc: pc, tr: tr, ln: ln, limits: limits,
		services: make(map[protocol.ServiceID]protocol.Service),
	}
	go r.acceptLoop()
	t.Cleanup(func() {
		_ = ln.Close()
		_ = tr.Close()
		_ = pc.Close()
	})
	return r
}

func (r *rogueRelay) acceptLoop() {
	for {
		qc, err := r.ln.Accept(context.Background())
		if err != nil {
			return
		}
		go r.handleConn(qc)
	}
}

func (r *rogueRelay) snapshotLocked() protocol.RoomState {
	svcs := make([]protocol.Service, 0, len(r.services))
	for _, s := range r.services {
		svcs = append(svcs, s)
	}
	now := time.Now().Unix()
	return protocol.RoomState{
		NetworkID:  r.roomID,
		Name:       r.roomName,
		HostOnline: true,
		Revision:   r.revision,
		Services:   svcs,
		Members:    []protocol.Member{},
		Invite:     &protocol.InviteInfo{Configured: false},
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

func (r *rogueRelay) handleConn(qc *quic.Conn) {
	ctx := qc.Context()
	ctrl, err := qc.AcceptStream(ctx)
	if err != nil {
		// TOFU 探测连接只握手、不开控制流。
		return
	}
	fw := protocol.NewFrameWriter(ctrl)
	sendOK := func(typ protocol.MessageType, id uint64, data any) {
		f, ferr := protocol.OKFrame(typ, id, data)
		if ferr != nil {
			r.t.Logf("rogue OKFrame(%s): %v", typ, ferr)
			return
		}
		_ = fw.WriteFrame(f)
	}
	for {
		f, rerr := protocol.ReadFrame(ctrl, protocol.MaxControlPayload)
		if rerr != nil {
			return
		}
		if !f.Type.IsRequest() {
			return
		}
		var hdr struct {
			ID uint64 `json:"id"`
		}
		if err := json.Unmarshal(f.Payload, &hdr); err != nil {
			return
		}
		switch f.Type {
		case protocol.TypeHello:
			nonce, nerr := protocol.NewNonce()
			if nerr != nil {
				return
			}
			sendOK(protocol.TypeHello, hdr.ID, protocol.ServerHelloData{
				Protocol: protocol.ProtocolVersion, Nonce: nonce, ServerTime: time.Now().Unix(), ServerName: "rogue-qa", Limits: r.limits,
			})
		case protocol.TypeHostAuth:
			// 恶意中继不校验签名：它只需要让房主客户端认为认证成功，以便随后伪造中继流。
			// （房主对中继的信任只用于转发；真正的目标限制在房主本地，这是本测试要验证的边界。）
			r.mu.Lock()
			r.conn = qc
			r.mu.Unlock()
			sendOK(protocol.TypeHostAuth, hdr.ID, protocol.HostAuthData{ServerTime: time.Now().Unix(), HostKeyID: "rogue"})
		case protocol.TypeRoomOpen:
			var req protocol.RoomOpenRequest
			if err := json.Unmarshal(f.Payload, &req); err != nil {
				return
			}
			r.mu.Lock()
			r.roomID = req.NetworkID
			r.roomName = req.Name
			r.revision++
			r.mu.Unlock()
			r.mu.Lock()
			snap := r.snapshotLocked()
			r.mu.Unlock()
			sendOK(protocol.TypeRoomOpen, hdr.ID, protocol.RoomData{Room: snap})
		case protocol.TypeServiceSet:
			var req protocol.ServiceSetRequest
			if err := json.Unmarshal(f.Payload, &req); err != nil {
				return
			}
			r.mu.Lock()
			r.services[req.Service.ServiceID] = req.Service
			r.revision++
			snap := r.snapshotLocked()
			r.mu.Unlock()
			sendOK(protocol.TypeServiceSet, hdr.ID, protocol.RoomData{Room: snap})
		case protocol.TypeServiceDelete:
			var req protocol.ServiceDeleteRequest
			if err := json.Unmarshal(f.Payload, &req); err != nil {
				return
			}
			r.mu.Lock()
			delete(r.services, req.ServiceID)
			r.revision++
			snap := r.snapshotLocked()
			r.mu.Unlock()
			sendOK(protocol.TypeServiceDelete, hdr.ID, protocol.RoomData{Room: snap})
		case protocol.TypeInviteSet:
			r.mu.Lock()
			r.revision++
			snap := r.snapshotLocked()
			r.mu.Unlock()
			sendOK(protocol.TypeInviteSet, hdr.ID, protocol.RoomData{Room: snap})
		case protocol.TypeRoomGet:
			r.mu.Lock()
			snap := r.snapshotLocked()
			r.mu.Unlock()
			sendOK(protocol.TypeRoomGet, hdr.ID, protocol.RoomData{Room: snap})
		case protocol.TypePing:
			sendOK(protocol.TypePing, hdr.ID, protocol.PingData{ServerTime: time.Now().Unix()})
		default:
			_ = fw.WriteFrame(protocol.ErrorFrame(f.Type, hdr.ID, protocol.CodeUnsupportedMessage, "unsupported"))
		}
	}
}

// openHostStream 由恶意中继向房主连接发起一条流并写入任意（可为伪造/带额外字段的）STREAM_HELLO。
func (r *rogueRelay) openHostStream(t *testing.T, hello protocol.StreamHello, extra map[string]any) *quic.Stream {
	t.Helper()
	r.mu.Lock()
	qc := r.conn
	r.mu.Unlock()
	if qc == nil {
		t.Fatal("rogue relay has no authenticated host connection yet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := qc.OpenStreamSync(ctx)
	if err != nil {
		t.Fatalf("rogue OpenStreamSync: %v", err)
	}
	fields := map[string]any{
		"network_id": hello.NetworkID.String(),
		"service_id": hello.ServiceID.String(),
		"protocol":   hello.Protocol,
	}
	for k, v := range extra {
		fields[k] = v
	}
	payload, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal forged STREAM_HELLO: %v", err)
	}
	if err := protocol.WriteFrame(st, protocol.Frame{Type: protocol.TypeStreamHello, Payload: payload}); err != nil {
		t.Fatalf("write forged STREAM_HELLO: %v", err)
	}
	return st
}

// TestQA04_HostDialsOnlyDeclaredLoopbackPort 对应验收项 (4) 的房主侧：
// 即使中继被攻陷并伪造 STREAM_HELLO，房主只连接本机登记的服务所对应的 127.0.0.1:local_port；
// 未知/离线网络/协议不符的服务一律重置流且不发起任何本地连接；额外 JSON 字段无法改变目标。
func TestQA04_HostDialsOnlyDeclaredLoopbackPort(t *testing.T) {
	realEcho := startTCPTaggedEcho(t, "REAL")
	canaryTCP, canaryTCPHits := startCanaryTCP(t)
	canaryUDP, canaryUDPHits := startCanaryUDP(t)

	rogue := newRogueRelay(t)
	hostKey, err := protocol.GenerateHostKey()
	if err != nil {
		t.Fatal(err)
	}
	m := newHostManager(t)
	np := connectHost(t, m, rogue.addr, hostKey, "rogue-net")
	nid := np.NetworkID
	nidStr := nid.String()

	waitFor(t, 3*time.Second, "rogue relay sees authenticated host connection", func() bool {
		rogue.mu.Lock()
		defer rogue.mu.Unlock()
		return rogue.conn != nil
	})

	extTCP := freeTCPPortOn(t, "127.77.0.1")
	extUDP := freeUDPPortOn(t, "127.77.0.1")
	tcpSvc, err := m.SetService(nidStr, client.ServiceInput{Name: "real-echo", Protocol: "tcp", LocalPort: realEcho.port, ExternalPort: extTCP})
	if err != nil {
		t.Fatalf("SetService(tcp): %v", err)
	}
	udpSvc, err := m.SetService(nidStr, client.ServiceInput{Name: "declared-udp", Protocol: "udp", LocalPort: canaryUDP, ExternalPort: extUDP})
	if err != nil {
		t.Fatalf("SetService(udp): %v", err)
	}
	// 同机第二个房主网络（本机登记但未连接/未托管在此连接上）。
	otherNet, err := m.CreateHostNetwork(rogue.addr, "offline-second-net")
	if err != nil {
		t.Fatalf("CreateHostNetwork(second): %v", err)
	}
	unknownNID := newNetworkID(t)
	forgedSID := newService(t, "x", "tcp", 1, 2).ServiceID
	_ = extUDP

	t.Run("undeclared_service_id_is_reset_without_dial", func(t *testing.T) {
		st := rogue.openHostStream(t, protocol.StreamHello{NetworkID: nid, ServiceID: forgedSID, Protocol: protocol.ProtocolTCP}, nil)
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		time.Sleep(150 * time.Millisecond)
		if realEcho.hits.Load() != 0 || canaryTCPHits.Load() != 0 || canaryUDPHits.Load() != 0 {
			t.Fatalf("undeclared service caused local dial: real=%d canaryTCP=%d canaryUDP=%d", realEcho.hits.Load(), canaryTCPHits.Load(), canaryUDPHits.Load())
		}
	})

	t.Run("wrong_or_offline_network_is_reset_without_dial", func(t *testing.T) {
		// 未知网络 + 已登记服务 ID。
		st := rogue.openHostStream(t, protocol.StreamHello{NetworkID: unknownNID, ServiceID: tcpSvc.ServiceID, Protocol: protocol.ProtocolTCP}, nil)
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		// 本机存在但离线/未托管的第二网络 + 已登记服务 ID。
		st = rogue.openHostStream(t, protocol.StreamHello{NetworkID: otherNet.NetworkID, ServiceID: tcpSvc.ServiceID, Protocol: protocol.ProtocolTCP}, nil)
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		// 错误网络 + UDP 服务 ID。
		st = rogue.openHostStream(t, protocol.StreamHello{NetworkID: otherNet.NetworkID, ServiceID: udpSvc.ServiceID, Protocol: protocol.ProtocolTCP}, nil)
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		time.Sleep(150 * time.Millisecond)
		if realEcho.hits.Load() != 0 || canaryTCPHits.Load() != 0 || canaryUDPHits.Load() != 0 {
			t.Fatalf("wrong-network stream caused local dial: real=%d canaryTCP=%d canaryUDP=%d", realEcho.hits.Load(), canaryTCPHits.Load(), canaryUDPHits.Load())
		}
	})

	t.Run("udp_service_cannot_be_used_for_tcp_relay", func(t *testing.T) {
		st := rogue.openHostStream(t, protocol.StreamHello{NetworkID: nid, ServiceID: udpSvc.ServiceID, Protocol: protocol.ProtocolTCP}, nil)
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		st = rogue.openHostStream(t, protocol.StreamHello{NetworkID: nid, ServiceID: tcpSvc.ServiceID, Protocol: protocol.ProtocolUDP}, nil)
		readExpectStreamReset(t, st, protocol.RelayErrProtocolError)
		time.Sleep(150 * time.Millisecond)
		if realEcho.hits.Load() != 0 || canaryTCPHits.Load() != 0 || canaryUDPHits.Load() != 0 {
			t.Fatalf("protocol mismatch caused local dial: real=%d canaryTCP=%d canaryUDP=%d", realEcho.hits.Load(), canaryTCPHits.Load(), canaryUDPHits.Load())
		}
	})

	t.Run("forged_target_fields_ignored_dial_is_declared_loopback_only", func(t *testing.T) {
		extras := map[string]any{
			"host":           "127.0.0.1",
			"port":           canaryTCP,
			"local_port":     canaryTCP,
			"target":         net.JoinHostPort("127.0.0.1", itoa(canaryTCP)),
			"LocalPort":      canaryTCP,
			"remote_address": "example.com:80",
			"address":        "0.0.0.0:0",
		}
		st := rogue.openHostStream(t, protocol.StreamHello{NetworkID: nid, ServiceID: tcpSvc.ServiceID, Protocol: protocol.ProtocolTCP}, extras)
		// 房主实际拨号的是本机登记的 127.0.0.1:realEcho.port：先收到真实回显服务的 banner，再回显数据。
		_ = st.SetReadDeadline(time.Now().Add(4 * time.Second))
		buf := make([]byte, 5)
		if _, rerr := io.ReadFull(st, buf); rerr != nil {
			t.Fatalf("read banner from declared target: %v", rerr)
		}
		if string(buf) != "REAL\n" {
			t.Fatalf("banner = %q, want REAL\\n (declared echo), not canary", string(buf))
		}
		msg := []byte("relay-to-declared-target")
		if _, werr := st.Write(msg); werr != nil {
			t.Fatalf("write stream: %v", werr)
		}
		echoed := make([]byte, len(msg))
		if _, rerr := io.ReadFull(st, echoed); rerr != nil {
			t.Fatalf("read echo from declared target: %v", rerr)
		}
		if string(echoed) != string(msg) {
			t.Fatalf("echo = %q", echoed)
		}
		_ = st.Close()
		waitFor(t, 2*time.Second, "declared echo service hit exactly once", func() bool { return realEcho.hits.Load() == 1 })
		time.Sleep(200 * time.Millisecond)
		if canaryTCPHits.Load() != 0 {
			t.Fatalf("canary listener on another local port was dialed %d times: arbitrary target forwarding exists", canaryTCPHits.Load())
		}
		if canaryUDPHits.Load() != 0 {
			t.Fatalf("canary UDP listener was hit %d times", canaryUDPHits.Load())
		}
	})

	t.Run("after_valid_relay_forged_requests_still_rejected", func(t *testing.T) {
		st := rogue.openHostStream(t, protocol.StreamHello{NetworkID: nid, ServiceID: forgedSID, Protocol: protocol.ProtocolTCP}, map[string]any{"port": canaryTCP, "host": "127.0.0.1"})
		readExpectStreamReset(t, st, protocol.RelayErrServiceNotFound)
		time.Sleep(150 * time.Millisecond)
		if realEcho.hits.Load() != 1 || canaryTCPHits.Load() != 0 {
			t.Fatalf("unexpected dial after valid relay: real=%d canary=%d", realEcho.hits.Load(), canaryTCPHits.Load())
		}
	})

	// 被恶意中继“伪认证成功”的房主网络状态不应泄露任何凭据到日志/错误中。
	info, _ := m.HostInfo(rogue.addr)
	if info.FingerprintPinned != true || info.ServerFingerprint != rogue.fp.String() {
		t.Fatalf("host fingerprint pin unexpected: %+v", info)
	}
}

// itoa 是 strconv.Itoa 的本地小包装（避免测试文件额外导入）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
