package client

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// TestV2CoreFlow 验证端到端主链路（真实 server 包）：
// 房主 TOFU→建网→邀请；成员导入（恒为访客）→升级玩家→自建 TCP 隧道→房主作为请求者经成员隧道回环访问。
func TestV2CoreFlow(t *testing.T) {
	env := newTestServer(t, nil)
	host := newTestClient(t, env, newFP("test/host-a"), "HostPC-Test")
	host.setupHost()
	hst := host.createHostNetwork("测试网络")
	nid := hst.NetworkID
	if hst.Name != "测试网络" || hst.MyRole != protocol.RoleHost || hst.LoopbackIP == "" {
		t.Fatalf("unexpected host status: %+v", hst)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	inv, err := host.mgr.GenerateInvite(ctx, nid, TTL1DaySeconds)
	if err != nil {
		t.Fatalf("GenerateInvite: %v", err)
	}
	if !strings.HasPrefix(inv.Code, "GLI2-") {
		t.Fatalf("invite code prefix: %q", inv.Code)
	}
	// 邀请码文本可解码且只含服务端地址/指纹/网络/密钥/有效期。
	cur, ok := host.mgr.CurrentInvite(nid)
	if !ok || cur.Code != inv.Code {
		t.Fatalf("CurrentInvite mismatch: ok=%v code=%q vs %q", ok, cur.Code, inv.Code)
	}

	mem := newTestClient(t, env, newFP("test/member-a"), "MemberA-Test")
	mst := mem.importInvite(inv.Code)
	if mst.MyRole != protocol.RoleGuest {
		t.Fatalf("new member role = %v, want guest", mst.MyRole)
	}
	if mst.State != StateOnline || len(mst.Snapshot.Members) != 1 {
		t.Fatalf("member status after join: state=%s members=%d", mst.State, len(mst.Snapshot.Members))
	}
	mid := mst.MyMemberID
	if mid == "" || mid != mst.Snapshot.Members[0].MemberID.String() {
		t.Fatalf("member id mismatch: %q", mid)
	}
	if mst.OwnInvite != nil {
		t.Fatalf("guest must not have own invite")
	}

	// 房主看到成员上线。
	hst = waitStatus(t, host.mgr, nid, 3*time.Second, "host sees member", func(s NetworkStatus) bool {
		return len(s.Snapshot.Members) == 1 && s.Snapshot.Members[0].Online
	})
	if hst.Snapshot.Members[0].Role != protocol.RoleGuest {
		t.Fatalf("host sees role %v, want guest", hst.Snapshot.Members[0].Role)
	}

	// 升级为玩家，成员状态实时更新。
	if _, err := host.mgr.SetMemberRole(ctx, nid, mid, protocol.RolePlayer); err != nil {
		t.Fatalf("SetMemberRole: %v", err)
	}
	mst = waitStatus(t, mem.mgr, nid, 3*time.Second, "member promoted to player", func(s NetworkStatus) bool {
		return s.MyRole == protocol.RolePlayer && s.Permissions.CanCreateTunnel
	})
	if len(mst.Snapshot.Members) != 1 || mst.Snapshot.Members[0].Role != protocol.RolePlayer {
		t.Fatalf("snapshot role not updated: %+v", mst.Snapshot.Members)
	}

	// 成员（玩家）自建 TCP 隧道指向其本机回显服务。
	localPort, stopEcho := startTCPEcho(t)
	defer stopEcho()
	extPort := freePort(t, "tcp")
	tctx, tcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer tcancel()
	mst, err = mem.mgr.CreateTunnel(tctx, nid, TunnelInput{Name: "EchoTCP", Protocol: "tcp", LocalPort: localPort, ExternalPort: extPort})
	if err != nil {
		t.Fatalf("CreateTunnel: %v", err)
	}
	tun, found := mst.FindTunnel(firstTunnelID(mst))
	if !found || !tun.Online || !tun.Enabled || tun.OwnerType != protocol.OwnerTypeMember || tun.OwnerID.String() != mid {
		t.Fatalf("tunnel not online: %+v", tun)
	}
	if len(mem.mgr.Statuses()[0].Snapshot.Tunnels) != 1 {
		t.Fatalf("expected 1 tunnel in snapshot")
	}
	// 房主（请求者）等待映射建立，然后通过自己的回环地址访问成员隧道。
	hst = waitStatus(t, host.mgr, nid, 5*time.Second, "host sees online member tunnel", func(s NetworkStatus) bool {
		tt, ok := s.FindTunnel(tun.ServiceID.String())
		return ok && tt.Online
	})
	addr := net.JoinHostPort(hst.LoopbackIP, fmt.Sprint(extPort))
	var conn net.Conn
	waitFor(t, 3*time.Second, "host loopback mapping", func() bool {
		c, derr := net.DialTimeout("tcp4", addr, 200*time.Millisecond)
		if derr != nil {
			return false
		}
		conn = c
		return true
	})
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping-through-member-tunnel")); err != nil {
		t.Fatalf("write relayed tcp: %v", err)
	}
	buf := make([]byte, len("ping-through-member-tunnel"))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read relayed tcp: %v", err)
	}
	if string(buf) != "ping-through-member-tunnel" {
		t.Fatalf("relay echo mismatch: %q", buf)
	}

	// StartNetwork 在已在线时幂等：不重置运行态、不重连。
	if err := host.mgr.StartNetwork(nid); err != nil {
		t.Fatalf("host StartNetwork idempotent: %v", err)
	}
	if s, _ := host.mgr.Status(nid); s.State != StateOnline || !s.Connected {
		t.Fatalf("host StartNetwork on online network reset runtime: state=%s connected=%v", s.State, s.Connected)
	}
	if err := mem.mgr.StartNetwork(nid); err != nil {
		t.Fatalf("member StartNetwork idempotent: %v", err)
	}
	if s, _ := mem.mgr.Status(nid); s.State != StateOnline || !s.Connected {
		t.Fatalf("member StartNetwork on online network reset runtime: state=%s connected=%v", s.State, s.Connected)
	}
}

func firstTunnelID(st NetworkStatus) string {
	if len(st.Snapshot.Tunnels) == 0 {
		return ""
	}
	return st.Snapshot.Tunnels[0].ServiceID.String()
}
