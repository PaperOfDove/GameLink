//go:build windows

package vlanhelper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
	"golang.org/x/sys/windows"
)

func currentUserSID(t *testing.T) string {
	t.Helper()
	tok := windows.GetCurrentProcessToken()
	user, err := tok.GetTokenUser()
	if err != nil {
		t.Fatalf("GetTokenUser: %v", err)
	}
	sid := user.User.Sid.String()
	if err := ValidateSIDSyntax(sid); err != nil {
		// The SID still has to be accepted by the production validator.
		t.Fatalf("current user SID %q rejected by ValidateSIDSyntax: %v", sid, err)
	}
	return sid
}

func TestPipeSDDLIsProtectedAndExplicit(t *testing.T) {
	sddl, err := pipeSDDL("")
	if err != nil {
		t.Fatalf("pipeSDDL(empty): %v", err)
	}
	if want := "D:P(A;;GA;;;SY)(A;;GA;;;BA)"; sddl != want {
		t.Errorf("pipeSDDL(empty) = %q, want %q", sddl, want)
	}
	sid := currentUserSID(t)
	sddl, err = pipeSDDL(sid)
	if err != nil {
		t.Fatalf("pipeSDDL(user): %v", err)
	}
	want := "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;" + sid + ")"
	if sddl != want {
		t.Errorf("pipeSDDL(user) = %q, want %q", sddl, want)
	}
	for _, banned := range []string{";;;WD)", ";;;AU)", ";;;BU)", ";;;SU)", ";;;IU)", ";;;AN)", ";;;LS)", ";;;NS)", ";;;WN)"} {
		if bytes.Contains([]byte(sddl), []byte(banned)) {
			t.Errorf("pipe SDDL contains broad principal %q: %s", banned, sddl)
		}
	}
	if _, err := BuildPipeSecurityDescriptor(sid); err != nil {
		t.Errorf("BuildPipeSecurityDescriptor(user): %v", err)
	}
	if _, err := BuildPipeSecurityDescriptor(""); err != nil {
		t.Errorf("BuildPipeSecurityDescriptor(empty): %v", err)
	}
	for _, bad := range []string{"S-1-1-0", "S-1-5-11", "not-a-sid", "S-1-5-21-x"} {
		if _, err := pipeSDDL(bad); err == nil {
			t.Errorf("pipeSDDL(%q) should be rejected", bad)
		}
	}
}

func uniqueTestPipeName() string {
	return fmt.Sprintf(`\\.\pipe\GameLinkVlanHelper-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
}

// dialPipeClient connects to a named pipe as the current user (who is either
// the registered allowed SID or a member of Administrators in the test env).
func dialPipeClient(t *testing.T, pipeName string) *pipeConn {
	t.Helper()
	namePtr, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		h, err := windows.CreateFile(namePtr, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			c, cerr := newPipeConn(h)
			if cerr != nil {
				_ = windows.CloseHandle(h)
				t.Fatalf("newPipeConn: %v", cerr)
			}
			return c
		}
		if !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) && !errors.Is(err, windows.ERROR_PIPE_BUSY) {
			t.Fatalf("connect to test pipe %s: %v", pipeName, err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out connecting to test pipe %s: %v", pipeName, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// pipeTestConn adapts pipeConn to net.Conn for the shared testClient. Named
// pipe reads below block in synchronous ReadFile; deadlines are intentionally
// no-ops (tests use bounded frames and test timeouts).
type pipeTestConn struct {
	*pipeConn
}

type pipeTestAddr string

func (pipeTestAddr) Network() string                       { return "pipe" }
func (a pipeTestAddr) String() string                      { return string(a) }
func (p *pipeTestConn) LocalAddr() net.Addr                { return pipeTestAddr("local") }
func (p *pipeTestConn) RemoteAddr() net.Addr               { return pipeTestAddr("remote") }
func (p *pipeTestConn) SetDeadline(t time.Time) error      { return nil }
func (p *pipeTestConn) SetReadDeadline(t time.Time) error  { return nil }
func (p *pipeTestConn) SetWriteDeadline(t time.Time) error { return nil }

func TestNamedPipeRealTransportEngineRoundTrip(t *testing.T) {
	sid := currentUserSID(t)
	pipeName := uniqueTestPipeName()
	ln, err := NewNamedPipeListener(pipeName, sid)
	if err != nil {
		t.Fatalf("NewNamedPipeListener: %v", err)
	}
	tunP := &fakeTUNProvider{}
	netP := &fakeNet{}
	fwP := &fakeFirewall{}
	engine := NewEngine(Backend{TUN: tunP, Net: netP, Firewall: fwP}, EngineOptions{
		HelperVersion:    "1.0.0",
		Alias:            "GameLink VLAN",
		HandshakeTimeout: 2 * time.Second,
		DataQueueSize:    16,
		MonitorInterval:  -1,
		Logf:             t.Logf,
	})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- engine.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-served:
		case <-time.After(5 * time.Second):
			t.Error("engine.Serve did not stop with real named pipe")
		}
	})

	client := dialPipeClient(t, pipeName)
	tc := &testClient{t: t, conn: &pipeTestConn{client}}
	t.Cleanup(func() { _ = client.Close() })
	ack := tc.mustHello()
	if ack.Status.State != "disabled" || ack.HelperVersion != "1.0.0" || ack.ServiceName != "GameLinkVlanHelper" {
		t.Fatalf("ack over real pipe = %+v", ack)
	}
	cfg := defaultLeaseConfig()
	st := tc.mustStatus("enable", &cfg, nil)
	if !st.Enabled || st.IP != cfg.IP || st.FirewallRules != 4 || st.AdapterName != "GameLink VLAN" {
		t.Fatalf("enable over real pipe = %+v", st)
	}
	// TUN -> IPC -> client bytes over the real pipe.
	tun := tunP.latest(t)
	pkt := buildIPv4("10.42.0.150", "10.42.0.255", []byte("real-pipe-broadcast"))
	tun.inject(pkt)
	got := tc.waitData(2 * time.Second)
	if !bytes.Equal(got, pkt) {
		t.Fatalf("TUN->IPC packet over real pipe changed: %x", got)
	}
	// Client -> IPC -> TUN over the real pipe.
	reply := buildIPv4("10.42.0.151", "10.42.0.150", []byte("real-pipe-unicast"))
	if err := tc.writeFrame(protocol.IPCFrameData, reply); err != nil {
		t.Fatalf("write data frame over real pipe: %v", err)
	}
	if out := tun.waitOut(t, 2*time.Second); !bytes.Equal(out, reply) {
		t.Fatalf("IPC->TUN packet over real pipe changed: %x", out)
	}
	st = tc.mustStatus("configure", nil, &protocol.IPCOptions{DiscoveryFirewall: boolPtr(false)})
	if !st.Enabled || st.FirewallRules != 2 || st.DiscoveryFirewall {
		t.Fatalf("configure over real pipe = %+v", st)
	}
	// Client disconnect triggers immediate cleanup while service keeps running.
	_ = client.Close()
	waitFor(t, 3*time.Second, "real pipe disconnect cleanup", func() bool {
		// enable opened #1; configure rebuilt the plane (closed #1, opened #2);
		// disconnect closed #2 and cleaned firewall + IPv4 configuration.
		return engine.Status().State == protocol.IPCStateDisabled && tunP.closeCount() == 2 && fwP.disableCount() >= 2 && netP.clearCount() >= 2
	})
	// A new client can reconnect over the same listener and gets a clean disabled state.
	client2 := dialPipeClient(t, pipeName)
	defer client2.Close()
	tc2 := &testClient{t: t, conn: &pipeTestConn{client2}}
	ack2 := tc2.mustHello()
	if ack2.Status.State != protocol.IPCStateDisabled || ack2.Status.FirewallRules != 0 || !ack2.Status.DiscoveryFirewall {
		t.Fatalf("reconnect ack over real pipe = %+v", ack2.Status)
	}
	st = tc2.mustStatus("enable", &cfg, nil)
	if !st.Enabled || st.IP != cfg.IP || tunP.openCount() != 3 {
		t.Fatalf("re-enable over real pipe = %+v opens=%d", st, tunP.openCount())
	}
}

func TestNamedPipeRealTransportHandshakeTimeoutAndCancel(t *testing.T) {
	sid := currentUserSID(t)
	pipeName := uniqueTestPipeName()
	ln, err := NewNamedPipeListener(pipeName, sid)
	if err != nil {
		t.Fatalf("NewNamedPipeListener: %v", err)
	}
	engine := NewEngine(Backend{TUN: &fakeTUNProvider{}, Net: &fakeNet{}, Firewall: &fakeFirewall{}}, EngineOptions{
		HandshakeTimeout: 90 * time.Millisecond,
		DataQueueSize:    8,
		MonitorInterval:  -1,
	})
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- engine.Serve(ctx, ln) }()
	client := dialPipeClient(t, pipeName)
	defer client.Close()
	// ConnectNamedPipe may have completed before ConnectNamedPipe was called
	// (ERROR_PIPE_CONNECTED) or via the call; either way the server accepts.
	start := time.Now()
	buf := make([]byte, 8)
	n, err := client.Read(buf)
	if err == nil {
		t.Fatalf("silent client read %d bytes without error; handshake timeout did not close the real pipe", n)
	}
	if !errors.Is(err, io.EOF) {
		t.Logf("read returned %v", err)
	}
	if elapsed := time.Since(start); elapsed < 50*time.Millisecond {
		t.Errorf("real pipe handshake timeout fired too early (%v)", elapsed)
	}
	// Wait for the connection handler to finish (timer closed it), then verify
	// the listener still accepts a well-behaved client.
	client2 := dialPipeClient(t, pipeName)
	defer client2.Close()
	tc2 := &testClient{t: t, conn: &pipeTestConn{client2}}
	_ = tc2.mustHello()
	// Stopping the service must unblock Accept and return promptly via CancelIoEx.
	stopStart := time.Now()
	cancel()
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("Serve returned error on cancel: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not stop promptly; named pipe listener Close likely failed to cancel ConnectNamedPipe")
	}
	if elapsed := time.Since(stopStart); elapsed > 2*time.Second {
		t.Errorf("Serve shutdown took %v", elapsed)
	}
}
