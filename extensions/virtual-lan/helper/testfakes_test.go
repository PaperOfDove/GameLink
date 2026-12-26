package vlanhelper

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

// ---------- fake backend ----------

type fakeTUN struct {
	provider  *fakeTUNProvider
	in        chan []byte
	out       chan []byte
	done      chan struct{}
	readErrCh chan error
	writeErr  error
	closeOnce sync.Once
}

func (f *fakeTUN) ReadPacket() ([]byte, error) {
	select {
	case p := <-f.in:
		return p, nil
	case err := <-f.readErrCh:
		return nil, err
	case <-f.done:
		return nil, net.ErrClosed
	}
}

func (f *fakeTUN) WritePacket(pkt []byte) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	select {
	case f.out <- append([]byte(nil), pkt...):
		return nil
	default:
		return ErrTUNQueueFull
	}
}

func (f *fakeTUN) Close() error {
	f.closeOnce.Do(func() {
		close(f.done)
		f.provider.recordClose(f)
	})
	return nil
}

func (f *fakeTUN) inject(pkt []byte) {
	f.in <- append([]byte(nil), pkt...)
}

func (f *fakeTUN) injectReadError(err error) {
	f.readErrCh <- err
}

// waitOut waits for the helper to write one packet to the fake adapter.
func (f *fakeTUN) waitOut(t *testing.T, timeout time.Duration) []byte {
	t.Helper()
	select {
	case p := <-f.out:
		return p
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for packet written to virtual adapter")
		return nil
	}
}

func (f *fakeTUN) expectNoOut(t *testing.T, wait time.Duration) {
	t.Helper()
	select {
	case p := <-f.out:
		t.Fatalf("unexpected packet written to virtual adapter (%d bytes)", len(p))
	case <-time.After(wait):
	}
}

type fakeTUNProvider struct {
	mu           sync.Mutex
	opens        int
	openErrs     []error
	opened       []*fakeTUN
	closed       []*fakeTUN
	outCap       int
	cleanupErrs  []error
	cleanupCalls int
	lastAlias    string
}

func (p *fakeTUNProvider) Open(alias string) (TUN, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.opens++
	p.lastAlias = alias
	if len(p.openErrs) > 0 {
		err := p.openErrs[0]
		p.openErrs = p.openErrs[1:]
		if err != nil {
			return nil, err
		}
	}
	capOut := p.outCap
	if capOut <= 0 {
		capOut = 64
	}
	f := &fakeTUN{
		provider:  p,
		in:        make(chan []byte, 128),
		out:       make(chan []byte, capOut),
		done:      make(chan struct{}),
		readErrCh: make(chan error, 1),
	}
	p.opened = append(p.opened, f)
	return f, nil
}

func (p *fakeTUNProvider) recordClose(f *fakeTUN) {
	p.mu.Lock()
	p.closed = append(p.closed, f)
	p.mu.Unlock()
}

func (p *fakeTUNProvider) CleanupOrphans(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cleanupCalls++
	if len(p.cleanupErrs) > 0 {
		err := p.cleanupErrs[0]
		p.cleanupErrs = p.cleanupErrs[1:]
		return err
	}
	return nil
}

func (p *fakeTUNProvider) latest(t *testing.T) *fakeTUN {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.opened) == 0 {
		t.Fatal("no fake TUN opened")
	}
	return p.opened[len(p.opened)-1]
}

func (p *fakeTUNProvider) closeCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.closed)
}

func (p *fakeTUNProvider) openCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.opens
}

func (p *fakeTUNProvider) cleanupCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cleanupCalls
}

type applyCall struct {
	alias string
	cfg   protocol.IPCLeaseConfig
}

type fakeNet struct {
	mu            sync.Mutex
	applies       []applyCall
	clears        []string
	applyErrs     []error
	clearErrs     []error
	warnings      []string
	removeCalls   int
	removeErr     error
	checkLinkErrs []error
	checkLinkCall int
	lastAlias     string
}

func (n *fakeNet) ApplyIPv4(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig) ([]string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.applies = append(n.applies, applyCall{alias: alias, cfg: cfg})
	n.lastAlias = alias
	if len(n.applyErrs) > 0 {
		err := n.applyErrs[0]
		n.applyErrs = n.applyErrs[1:]
		if err != nil {
			return nil, err
		}
	}
	return append([]string(nil), n.warnings...), nil
}

func (n *fakeNet) ClearIPv4(ctx context.Context, alias, ip string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.clears = append(n.clears, ip)
	if len(n.clearErrs) > 0 {
		err := n.clearErrs[0]
		n.clearErrs = n.clearErrs[1:]
		return err
	}
	return nil
}

func (n *fakeNet) RemoveAdapter(ctx context.Context, alias string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.removeCalls++
	return n.removeErr
}

func (n *fakeNet) CheckLink(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.checkLinkCall++
	if len(n.checkLinkErrs) > 0 {
		err := n.checkLinkErrs[0]
		n.checkLinkErrs = n.checkLinkErrs[1:]
		return err
	}
	return nil
}

func (n *fakeNet) applyCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.applies)
}

func (n *fakeNet) clearCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.clears)
}

func (n *fakeNet) clearList() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.clears...)
}

func (n *fakeNet) checkLinkCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.checkLinkCall
}

type fakeFirewall struct {
	mu           sync.Mutex
	enables      []fwEnableCall
	disableCalls int
	cleanupCalls int
	enableErrs   []error
	disableErrs  []error
	cleanupErrs  []error
}

type fwEnableCall struct {
	alias     string
	cfg       protocol.IPCLeaseConfig
	discovery bool
}

func (f *fakeFirewall) Enable(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig, discovery bool) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enables = append(f.enables, fwEnableCall{alias: alias, cfg: cfg, discovery: discovery})
	if len(f.enableErrs) > 0 {
		err := f.enableErrs[0]
		f.enableErrs = f.enableErrs[1:]
		if err != nil {
			return 0, err
		}
	}
	return len(ManagedFirewallRules(discovery)), nil
}

func (f *fakeFirewall) Disable(ctx context.Context, alias string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disableCalls++
	if len(f.disableErrs) > 0 {
		err := f.disableErrs[0]
		f.disableErrs = f.disableErrs[1:]
		return err
	}
	return nil
}

func (f *fakeFirewall) CleanupOrphans(ctx context.Context, alias string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleanupCalls++
	if len(f.cleanupErrs) > 0 {
		err := f.cleanupErrs[0]
		f.cleanupErrs = f.cleanupErrs[1:]
		return err
	}
	return nil
}

func (f *fakeFirewall) enableCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.enables)
}

func (f *fakeFirewall) disableCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.disableCalls
}

func (f *fakeFirewall) lastEnable() fwEnableCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.enables) == 0 {
		return fwEnableCall{}
	}
	return f.enables[len(f.enables)-1]
}

// ---------- in-memory listener + IPC test client ----------

type memListener struct {
	conns  chan Conn
	closed chan struct{}
	once   sync.Once
}

func newMemListener() *memListener {
	return &memListener{conns: make(chan Conn, 16), closed: make(chan struct{})}
}

func (l *memListener) Accept() (Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memListener) dial(t *testing.T) *testClient {
	t.Helper()
	server, client := net.Pipe()
	select {
	case l.conns <- server:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out handing connection to listener")
	}
	return &testClient{t: t, conn: client}
}

type testClient struct {
	t      *testing.T
	conn   net.Conn
	id     uint64
	events []protocol.IPCEvent
	data   [][]byte
}

func (c *testClient) close() {
	_ = c.conn.Close()
}

func (c *testClient) writeFrame(typ protocol.IPCFrameType, payload []byte) error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	return protocol.WriteIPCFrame(c.conn, typ, payload)
}

func (c *testClient) readFrame(timeout time.Duration) (protocol.IPCFrame, error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(timeout))
	return protocol.ReadIPCFrame(c.conn)
}

func (c *testClient) sendJSON(typ protocol.IPCFrameType, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.writeFrame(typ, raw)
}

func (c *testClient) hello() (*protocol.IPCHelloAck, error) {
	if err := c.sendJSON(protocol.IPCFrameHello, protocol.IPCHello{Version: protocol.VLANIPCVersion, ClientVersion: "0.2.5", ClientPID: 4242}); err != nil {
		return nil, err
	}
	f, err := c.readFrame(3 * time.Second)
	if err != nil {
		return nil, err
	}
	if f.Type != protocol.IPCFrameHelloAck {
		return nil, fmt.Errorf("expected HELLO_ACK, got %s", f.Type)
	}
	return protocol.ParseIPCHelloAck(f.Payload)
}

func (c *testClient) mustHello() *protocol.IPCHelloAck {
	c.t.Helper()
	ack, err := c.hello()
	if err != nil {
		c.t.Fatalf("hello failed: %v", err)
	}
	return ack
}

// readNext reads one frame and files it into events/data buffers as needed.
func (c *testClient) readNext(timeout time.Duration) (protocol.IPCFrame, error) {
	f, err := c.readFrame(timeout)
	if err != nil {
		return f, err
	}
	switch f.Type {
	case protocol.IPCFrameEvent:
		ev, perr := protocol.ParseIPCEvent(f.Payload)
		if perr != nil {
			return f, fmt.Errorf("server sent invalid event: %w", perr)
		}
		c.events = append(c.events, *ev)
	case protocol.IPCFrameData:
		c.data = append(c.data, append([]byte(nil), f.Payload...))
	}
	return f, nil
}

func (c *testClient) nextRequestID() uint64 {
	c.id++
	return c.id
}

func (c *testClient) sendRequest(op string, cfg *protocol.IPCLeaseConfig, opts *protocol.IPCOptions) uint64 {
	id := c.nextRequestID()
	req := protocol.IPCRequest{ID: id, Op: op, Config: cfg, Options: opts}
	if err := c.sendJSON(protocol.IPCFrameRequest, req); err != nil {
		c.t.Fatalf("send request %s: %v", op, err)
	}
	return id
}

// request sends a request and reads interleaved events/data until its response
// arrives. Events and data frames are buffered on the client for assertions.
func (c *testClient) request(op string, cfg *protocol.IPCLeaseConfig, opts *protocol.IPCOptions) (*protocol.IPCResponse, error) {
	id := c.sendRequest(op, cfg, opts)
	deadline := time.Now().Add(4 * time.Second)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, fmt.Errorf("timed out waiting for response id=%d op=%s", id, op)
		}
		f, err := c.readFrame(remaining)
		if err != nil {
			return nil, err
		}
		switch f.Type {
		case protocol.IPCFrameEvent:
			ev, perr := protocol.ParseIPCEvent(f.Payload)
			if perr != nil {
				return nil, fmt.Errorf("server sent invalid event: %w", perr)
			}
			c.events = append(c.events, *ev)
		case protocol.IPCFrameData:
			c.data = append(c.data, append([]byte(nil), f.Payload...))
		case protocol.IPCFrameResponse:
			resp, perr := protocol.ParseIPCResponse(f.Payload)
			if perr != nil {
				return nil, fmt.Errorf("server sent invalid response: %w", perr)
			}
			if resp.ID != id {
				// Responses to earlier requests should already have been consumed
				// by request(); a mismatch is a protocol error in the server.
				return nil, fmt.Errorf("response id mismatch: got %d want %d", resp.ID, id)
			}
			return resp, nil
		default:
			return nil, fmt.Errorf("unexpected frame type %s after handshake", f.Type)
		}
	}
}

func (c *testClient) mustStatus(op string, cfg *protocol.IPCLeaseConfig, opts *protocol.IPCOptions) protocol.IPCStatus {
	c.t.Helper()
	resp, err := c.request(op, cfg, opts)
	if err != nil {
		c.t.Fatalf("request %s: %v", op, err)
	}
	st, err := resp.DecodeStatus()
	if err != nil {
		c.t.Fatalf("%s should succeed: %v", op, err)
	}
	if err := st.Validate(); err != nil {
		c.t.Fatalf("%s produced invalid IPCStatus: %v (%+v)", op, err, st)
	}
	return st
}

func (c *testClient) mustFail(op string, cfg *protocol.IPCLeaseConfig, opts *protocol.IPCOptions, wantCode string) *protocol.IPCError {
	c.t.Helper()
	resp, err := c.request(op, cfg, opts)
	if err != nil {
		c.t.Fatalf("request %s: %v", op, err)
	}
	if resp.OK {
		c.t.Fatalf("%s unexpectedly succeeded: %s", op, resp.Data)
	}
	st, derr := resp.DecodeStatus()
	_ = st
	ipcErr, ok := derr.(*protocol.IPCError)
	if !ok {
		c.t.Fatalf("%s error response did not decode to *IPCError: %v", op, derr)
	}
	if ipcErr.Code != wantCode {
		c.t.Fatalf("%s error code = %s (%s), want %s", op, ipcErr.Code, ipcErr.Message, wantCode)
	}
	return ipcErr
}

func (c *testClient) waitEvent(timeout time.Duration, pred func(protocol.IPCEvent) bool) protocol.IPCEvent {
	c.t.Helper()
	for i, ev := range c.events {
		if pred(ev) {
			c.events = append(c.events[:i], c.events[i+1:]...)
			return ev
		}
	}
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			c.t.Fatalf("timed out waiting for matching events; buffered=%v", c.events)
		}
		f, err := c.readFrame(remaining)
		if err != nil {
			c.t.Fatalf("waiting for event: %v", err)
		}
		switch f.Type {
		case protocol.IPCFrameEvent:
			ev, err := protocol.ParseIPCEvent(f.Payload)
			if err != nil {
				c.t.Fatalf("invalid event: %v", err)
			}
			if pred(*ev) {
				return *ev
			}
			c.events = append(c.events, *ev)
		case protocol.IPCFrameData:
			c.data = append(c.data, append([]byte(nil), f.Payload...))
		case protocol.IPCFrameResponse:
			// No request should be outstanding here; keep it for diagnostics.
			c.t.Fatalf("unexpected response while waiting for event: %s", f.Payload)
		}
	}
}

func (c *testClient) waitData(timeout time.Duration) []byte {
	c.t.Helper()
	if len(c.data) > 0 {
		p := c.data[0]
		c.data = c.data[1:]
		return p
	}
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			c.t.Fatalf("timed out waiting for IPC data frame")
		}
		f, err := c.readFrame(remaining)
		if err != nil {
			c.t.Fatalf("waiting for data frame: %v", err)
		}
		switch f.Type {
		case protocol.IPCFrameData:
			return append([]byte(nil), f.Payload...)
		case protocol.IPCFrameEvent:
			ev, err := protocol.ParseIPCEvent(f.Payload)
			if err == nil {
				c.events = append(c.events, *ev)
			}
		case protocol.IPCFrameResponse:
			c.t.Fatalf("unexpected response while waiting for data: %s", f.Payload)
		}
	}
}

// ---------- harness ----------

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(&l.buf, format+"\n", args...)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

type harness struct {
	t      *testing.T
	tun    *fakeTUNProvider
	net    *fakeNet
	fw     *fakeFirewall
	engine *Engine
	ln     *memListener
	cancel context.CancelFunc
	served chan error
	logs   *logBuffer
	closed bool
}

func newHarness(t *testing.T) *harness {
	return newHarnessWith(t, nil)
}

func newHarnessWith(t *testing.T, tune func(*EngineOptions)) *harness {
	t.Helper()
	h := &harness{
		t:      t,
		tun:    &fakeTUNProvider{},
		net:    &fakeNet{},
		fw:     &fakeFirewall{},
		ln:     newMemListener(),
		logs:   &logBuffer{},
		served: make(chan error, 1),
	}
	opts := EngineOptions{
		HelperVersion:    "1.0.0",
		Alias:            protocol.VLANAdapterName,
		HandshakeTimeout: time.Second,
		DataQueueSize:    16,
		MonitorInterval:  -1, // no periodic ticker unless a test opts in
		Logf:             h.logs.logf,
	}
	if tune != nil {
		tune(&opts)
	}
	h.engine = NewEngine(Backend{TUN: h.tun, Net: h.net, Firewall: h.fw}, opts)
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go func() { h.served <- h.engine.Serve(ctx, h.ln) }()
	t.Cleanup(func() { h.close() })
	return h
}

func (h *harness) close() {
	if h.closed {
		return
	}
	h.closed = true
	h.cancel()
	select {
	case err := <-h.served:
		if err != nil {
			h.t.Logf("Serve returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		h.t.Errorf("Serve did not stop within timeout; logs:\n%s", h.logs.String())
	}
}

func (h *harness) connect() *testClient {
	c := h.ln.dial(h.t)
	h.t.Cleanup(c.close)
	return c
}

func uniqueTestRoomID() protocol.VLANRoomID {
	var id protocol.VLANRoomID
	for i := range id {
		id[i] = byte(0x10 + i)
	}
	return id
}

func uniqueTestNetworkID() protocol.NetworkID {
	var id protocol.NetworkID
	for i := range id {
		id[i] = byte(0xa0 + i)
	}
	return id
}

func testLeaseConfig(ip string, prefixLen int, subnet string, mtu int) protocol.IPCLeaseConfig {
	return protocol.IPCLeaseConfig{
		NetworkID: uniqueTestNetworkID(),
		RoomID:    uniqueTestRoomID(),
		IP:        ip,
		PrefixLen: prefixLen,
		Subnet:    subnet,
		MTU:       mtu,
	}
}

func defaultLeaseConfig() protocol.IPCLeaseConfig {
	return testLeaseConfig("10.42.0.150", 24, "10.42.0.0/24", 1400)
}

func boolPtr(b bool) *bool { return &b }

func buildIPv4(src, dst string, payload []byte) []byte {
	total := 20 + len(payload)
	pkt := make([]byte, total)
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(total))
	pkt[6] = 0x40 // DF
	pkt[8] = 64
	pkt[9] = 17
	s := netip.MustParseAddr(src).As4()
	d := netip.MustParseAddr(dst).As4()
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	binary.BigEndian.PutUint16(pkt[10:12], protocol.IPv4HeaderChecksum(pkt[:20]))
	copy(pkt[20:], payload)
	return pkt
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
