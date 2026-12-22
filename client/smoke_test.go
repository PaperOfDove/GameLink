package client

import (
	"bytes"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/invite"
	"github.com/game-link/game-link/pkg/protocol"
)

// TestSmokeHostMemberTCP 用真实服务端验证：房主建房/服务/邀请码 → 成员导入 → 127.77 回环 TCP 转发。
func TestSmokeHostMemberTCP(t *testing.T) {
	env := newTestServer(t, false, nil)
	echoPort, hits := startTCPEcho(t)
	host, np := newTestHost(t, env, "冒烟测试网络")
	nid := np.NetworkID.String()

	// 房主在连接后声明 TCP 服务并生成邀请码。
	sp, inv := addServiceAndInvite(t, host, nid, ServiceInput{Name: "Echo", Protocol: "tcp", LocalPort: echoPort, ExternalPort: echoPort}, invite.TTL1Day)
	if sp.ServiceID.IsZero() {
		t.Fatal("zero service id")
	}
	if inv.Expired || inv.NeverExpires || inv.ExpiresAt == 0 {
		t.Fatalf("unexpected invite result: %+v", inv)
	}

	// 预览邀请码。
	pv, err := host.PreviewInvite(inv.Code)
	if err != nil {
		t.Fatalf("PreviewInvite: %v", err)
	}
	if pv.ServerAddress != env.addr || pv.CertFingerprint != env.fp.String() || pv.NetworkID != nid || pv.ExpiredLocally {
		t.Fatalf("unexpected preview: %+v", pv)
	}

	// 成员导入邀请码（容忍换行/空白和小写）。
	noisy := "\n  " + inv.Code[:20] + "\n\t" + inv.Code[20:] + "  \n"
	member, mp := newTestMember(t, noisy, "小明的电脑")
	if mp.NetworkID != np.NetworkID {
		t.Fatalf("member network id mismatch")
	}
	if !protocol.IsMappingIPString(mp.LoopbackIP) {
		t.Fatalf("member loopback %s not in 127.77.0.0/16", mp.LoopbackIP)
	}

	st, ok := member.Status(mp.NetworkID.String())
	if !ok || st.State != StateOnline || !st.HostOnline || !st.Connected {
		t.Fatalf("member status not online: %+v", st)
	}
	if len(st.Services) != 1 || !st.Services[0].Listening || st.Services[0].ListenAddress != net.JoinHostPort(mp.LoopbackIP, strconv.Itoa(echoPort)) {
		t.Fatalf("unexpected member services: %+v", st.Services)
	}

	// 房主成员列表应看到该成员在线。
	waitFor(t, 3*time.Second, "host member list shows online member", func() bool {
		ms, err := host.Members(nid)
		return err == nil && len(ms) == 1 && ms[0].Online && ms[0].DeviceName == "小明的电脑" && ms[0].MemberID == mp.MemberID
	})

	// 成员连接 127.77.x.y:port → 房主 → 127.0.0.1:echoPort 回显。
	c := dialLoopback(t, mp.LoopbackIP, echoPort)
	defer c.Close()
	msg := bytes.Repeat([]byte("game-link-echo-"), 2000) // 32KB 往返，覆盖多分片/流控
	if _, err := c.Write(msg); err != nil {
		t.Fatalf("write: %v", err)
	}
	got := readFullTimeout(t, c, len(msg), 10*time.Second)
	if !bytes.Equal(got, msg) {
		t.Fatalf("echo mismatch: got %d bytes", len(got))
	}
	if hits.Load() == 0 {
		t.Fatal("host local echo server was not reached")
	}

	// 半关闭传播：写端 CloseWrite 后仍能读完回显。
	c2 := dialLoopback(t, mp.LoopbackIP, echoPort)
	small := []byte("half-close-test")
	if _, err := c2.Write(small); err != nil {
		t.Fatalf("write c2: %v", err)
	}
	if err := c2.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}
	_ = c2.SetReadDeadline(time.Now().Add(5 * time.Second))
	rest, err := io.ReadAll(c2)
	if err != nil || !bytes.Equal(rest, small) {
		t.Fatalf("half-close echo: %q err=%v", rest, err)
	}
	_ = c2.Close()

	// 房主状态：在线、成员列表含成员。
	hst, ok := host.Status(nid)
	if !ok || hst.State != StateOnline || !hst.HostOnline || hst.Invite == nil || !hst.Invite.Available || hst.Invite.Expired {
		t.Fatalf("unexpected host status: %+v", hst)
	}
}
