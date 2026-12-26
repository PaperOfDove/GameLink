package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/extmanifest"
	"github.com/game-link/game-link/pkg/protocol"
)

/* ------------------------------ 合成清单/扩展包 ------------------------------ */

func testKeyPair(seed string) (ed25519.PrivateKey, ed25519.PublicKey) {
	sum := sha256.Sum256([]byte(seed))
	priv := ed25519.NewKeyFromSeed(sum[:])
	return priv, priv.Public().(ed25519.PublicKey)
}

func testVerifyWith(pub ed25519.PublicKey) func([]byte) (*extmanifest.VerifiedManifest, error) {
	return func(raw []byte) (*extmanifest.VerifiedManifest, error) {
		return extmanifest.Verify(pub, raw)
	}
}

func testVLANZip(t *testing.T, helperContent string, extra map[string]string, omit []string) []byte {
	t.Helper()
	meta := map[string]any{
		"schema":             1,
		"id":                 "virtual-lan",
		"version":            "1.0.0",
		"name":               "虚拟局域网",
		"description":        "通过 Game Link 组起 IPv4 虚拟局域网",
		"platforms":          []string{"windows"},
		"min_client_version": "0.2.5",
		"min_server_version": "0.2.5",
		"helper_executable":  "gamelink-vlan-helper.exe",
		"service_name":       "GameLinkVlanHelper",
		"wintun_dll":         "wintun.dll",
	}
	metaRaw, _ := json.MarshalIndent(meta, "", "  ")
	files := []struct{ name, content string }{
		{"extension.json", string(metaRaw)},
		{"gamelink-vlan-helper.exe", helperContent},
		{"wintun.dll", "MZ-wintun-test-dll"},
		{"LICENSE", "MIT License (test fixture)"},
		{"THIRD_PARTY_NOTICES.txt", "Third party notices (test fixture)"},
		{"README.txt", "readme fixture"},
	}
	for name, content := range extra {
		files = append(files, struct{ name, content string }{name, content})
	}
	skip := map[string]bool{}
	for _, n := range omit {
		skip[n] = true
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		if skip[f.name] {
			continue
		}
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatalf("zip create %s: %v", f.name, err)
		}
		if _, err := w.Write([]byte(f.content)); err != nil {
			t.Fatalf("zip write %s: %v", f.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func testEntryForZip(zipBytes []byte) extmanifest.Extension {
	sum := sha256.Sum256(zipBytes)
	return extmanifest.Extension{
		ID:               extmanifest.ExtensionIDVirtualLAN,
		Name:             "虚拟局域网",
		Description:      "通过 Game Link 组起 IPv4 虚拟局域网",
		Version:          extmanifest.ExtensionVersionVirtualLAN,
		ReleaseTag:       extmanifest.VLANReleaseTag,
		AssetName:        extmanifest.VLANAssetName,
		DownloadURL:      extmanifest.DownloadURLFor(extmanifest.VLANReleaseTag, extmanifest.VLANAssetName),
		Size:             int64(len(zipBytes)),
		SHA256:           hex.EncodeToString(sum[:]),
		MinClientVersion: "0.2.5",
		MinServerVersion: "0.2.5",
		Platforms:        []string{"windows"},
	}
}

func testSignedManifest(t *testing.T, priv ed25519.PrivateKey, entry extmanifest.Extension) []byte {
	t.Helper()
	m := extmanifest.Manifest{Schema: 1, GeneratedAt: 1800000000, Extensions: []extmanifest.Extension{entry}}
	raw, err := extmanifest.BuildSignedEnvelope(priv, &m)
	if err != nil {
		t.Fatalf("BuildSignedEnvelope: %v", err)
	}
	return raw
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testHTTPClient(handler roundTripFunc) *http.Client {
	c := newOfficialHTTPClient()
	c.Timeout = 10 * time.Second
	c.Transport = handler
	return c
}

func serveBytes(status int, body []byte, contentType string) roundTripFunc {
	return func(r *http.Request) (*http.Response, error) {
		hdr := http.Header{}
		if contentType != "" {
			hdr.Set("Content-Type", contentType)
		}
		return &http.Response{
			StatusCode:    status,
			Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:        hdr,
			Body:          io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	}
}

/* ------------------------------ fake helper 运行时 ------------------------------ */

type fakeHelperRuntime struct {
	mu             sync.Mutex
	supported      bool
	info           helperInstallInfo
	sid            string
	installCalls   []string
	uninstallCalls []string
	installErr     error
	uninstallErr   error
	dialFn         func(ctx context.Context) (io.ReadWriteCloser, error)
}

func newFakeHelperRuntime() *fakeHelperRuntime {
	return &fakeHelperRuntime{supported: true, sid: "S-1-5-21-1000-2000-3000-1001"}
}

func (f *fakeHelperRuntime) Supported() bool { return f.supported }

func (f *fakeHelperRuntime) InstallInfo() (helperInstallInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.info, nil
}

func (f *fakeHelperRuntime) CurrentUserSID() (string, error) {
	if f.sid == "" {
		return "", errors.New("无法读取当前用户 SID")
	}
	return f.sid, nil
}

func (f *fakeHelperRuntime) ElevateInstall(ctx context.Context, helperExePath, userSID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installCalls = append(f.installCalls, helperExePath+"|"+userSID)
	if f.installErr != nil {
		return f.installErr
	}
	version := filepath.Base(filepath.Dir(helperExePath))
	f.info = helperInstallInfo{ServiceInstalled: true, InstalledVersion: version, InstallDir: filepath.Dir(helperExePath)}
	return nil
}

func (f *fakeHelperRuntime) ElevateUninstall(ctx context.Context, helperExePath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uninstallCalls = append(f.uninstallCalls, helperExePath)
	if f.uninstallErr != nil {
		return f.uninstallErr
	}
	f.info = helperInstallInfo{}
	return nil
}

func (f *fakeHelperRuntime) Dial(ctx context.Context) (io.ReadWriteCloser, error) {
	f.mu.Lock()
	fn := f.dialFn
	f.mu.Unlock()
	if fn == nil {
		return nil, errors.New("虚拟局域网服务未运行（fake：未配置管道）")
	}
	return fn(ctx)
}

func (f *fakeHelperRuntime) installCallsCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.installCalls...)
}

func (f *fakeHelperRuntime) uninstallCallsCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.uninstallCalls...)
}

func (f *fakeHelperRuntime) setInstallErr(err error) {
	f.mu.Lock()
	f.installErr = err
	f.mu.Unlock()
}

func (f *fakeHelperRuntime) setUninstallErr(err error) {
	f.mu.Lock()
	f.uninstallErr = err
	f.mu.Unlock()
}

/* ------------------------------ fake helper 服务端（内存管道 + 共享 IPC 编解码） ------------------------------ */

type fakeHelper struct {
	t        *testing.T
	mu       sync.Mutex
	writeMu  sync.Mutex
	ops      []protocol.IPCRequest
	status   protocol.IPCStatus
	conn     io.Writer
	conns    []io.Closer
	hellos   int
	failNext string
	dataRead [][]byte
}

func startFakeHelper(t *testing.T, rt *fakeHelperRuntime) *fakeHelper {
	t.Helper()
	h := &fakeHelper{t: t, status: protocol.IPCStatus{State: protocol.IPCStateDisabled, AdapterName: protocol.VLANAdapterName, DiscoveryFirewall: true}}
	rt.mu.Lock()
	rt.dialFn = func(ctx context.Context) (io.ReadWriteCloser, error) {
		client, server := net.Pipe()
		h.mu.Lock()
		h.conns = append(h.conns, server)
		h.mu.Unlock()
		go h.serve(server)
		return client, nil
	}
	rt.mu.Unlock()
	return h
}

func (h *fakeHelper) write(conn io.Writer, frameType protocol.IPCFrameType, payload []byte) error {
	h.writeMu.Lock()
	defer h.writeMu.Unlock()
	return protocol.WriteIPCFrame(conn, frameType, payload)
}

func (h *fakeHelper) serve(conn io.ReadWriteCloser) {
	defer conn.Close()
	first, err := protocol.ReadIPCFrame(conn)
	if err != nil {
		return
	}
	if first.Type != protocol.IPCFrameHello {
		return
	}
	hello, err := protocol.ParseIPCHello(first.Payload)
	if err != nil {
		return
	}
	h.mu.Lock()
	h.hellos++
	h.conn = conn
	st := h.status
	h.mu.Unlock()
	ack := protocol.IPCHelloAck{Version: protocol.VLANIPCVersion, HelperVersion: "1.0.0", ServiceName: protocol.VLANServiceName, Status: st}
	raw, _ := json.Marshal(ack)
	if err := h.write(conn, protocol.IPCFrameHelloAck, raw); err != nil {
		return
	}
	_ = hello
	for {
		frame, err := protocol.ReadIPCFrame(conn)
		if err != nil {
			return
		}
		if frame.Type == protocol.IPCFrameData {
			h.mu.Lock()
			h.dataRead = append(h.dataRead, append([]byte(nil), frame.Payload...))
			h.mu.Unlock()
			continue
		}
		if frame.Type != protocol.IPCFrameRequest {
			return
		}
		req, err := protocol.ParseIPCRequest(frame.Payload)
		if err != nil {
			return
		}
		if err := req.Validate(); err != nil {
			h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: false, Error: &protocol.IPCError{Code: protocol.IPCCodeBadRequest, Message: err.Error()}})
			continue
		}
		h.mu.Lock()
		h.ops = append(h.ops, *req)
		cur := h.status
		failNext := h.failNext
		h.failNext = ""
		h.mu.Unlock()
		if failNext != "" {
			h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: false, Error: &protocol.IPCError{Code: failNext, Message: "fake injected failure"}})
			continue
		}
		switch req.Op {
		case protocol.IPCOpPing, protocol.IPCOpStatus:
			h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: true, Data: mustJSON(cur)})
		case protocol.IPCOpEnable, protocol.IPCOpUpdateLease:
			if req.Config == nil {
				h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: false, Error: &protocol.IPCError{Code: protocol.IPCCodeBadRequest, Message: "missing config"}})
				continue
			}
			if req.Op == protocol.IPCOpUpdateLease && !cur.Enabled {
				h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: false, Error: &protocol.IPCError{Code: protocol.IPCCodeNotEnabled}})
				continue
			}
			next := protocol.IPCStatus{
				State: protocol.IPCStateEnabled, Enabled: true, AdapterName: protocol.VLANAdapterName,
				NetworkID: req.Config.NetworkID.String(), RoomID: req.Config.RoomID.String(), IP: req.Config.IP,
				PrefixLen: req.Config.PrefixLen, Subnet: req.Config.Subnet, MTU: req.Config.MTU,
				DiscoveryFirewall: true, FirewallRules: 4, UpdatedAt: time.Now().Unix(),
			}
			h.mu.Lock()
			h.status = next
			h.mu.Unlock()
			h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: true, Data: mustJSON(next)})
		case protocol.IPCOpDisable:
			next := protocol.IPCStatus{State: protocol.IPCStateDisabled, AdapterName: protocol.VLANAdapterName, DiscoveryFirewall: true}
			h.mu.Lock()
			h.status = next
			h.mu.Unlock()
			h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: true, Data: mustJSON(next)})
		default:
			h.respond(conn, protocol.IPCResponse{ID: req.ID, OK: false, Error: &protocol.IPCError{Code: protocol.IPCCodeUnsupportedOp}})
		}
	}
}

func (h *fakeHelper) respond(conn io.Writer, resp protocol.IPCResponse) {
	raw, _ := json.Marshal(resp)
	if err := h.write(conn, protocol.IPCFrameResponse, raw); err != nil {
		h.t.Logf("fake helper respond write: %v", err)
	}
}

func mustJSON(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

func (h *fakeHelper) opsCopy() []protocol.IPCRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]protocol.IPCRequest{}, h.ops...)
}

func (h *fakeHelper) dataReadCopy() [][]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([][]byte, 0, len(h.dataRead))
	for _, p := range h.dataRead {
		out = append(out, append([]byte(nil), p...))
	}
	return out
}

func (h *fakeHelper) waitOp(t *testing.T, op string, timeout time.Duration) protocol.IPCRequest {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ops := h.opsCopy()
		for i := len(ops) - 1; i >= 0; i-- {
			if ops[i].Op == op {
				return ops[i]
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("fake helper did not receive op %q; ops=%+v", op, h.opsCopy())
	return protocol.IPCRequest{}
}

func (h *fakeHelper) emitEvent(t *testing.T, ev protocol.IPCEvent) {
	t.Helper()
	if err := ev.Validate(); err != nil {
		t.Fatalf("invalid test event: %v", err)
	}
	h.mu.Lock()
	conn := h.conn
	h.mu.Unlock()
	if conn == nil {
		t.Fatalf("fake helper has no connection")
	}
	raw, _ := json.Marshal(ev)
	if err := h.write(conn, protocol.IPCFrameEvent, raw); err != nil {
		t.Fatalf("emit event: %v", err)
	}
}

func (h *fakeHelper) emitData(t *testing.T, pkt []byte) {
	t.Helper()
	h.mu.Lock()
	conn := h.conn
	h.mu.Unlock()
	if conn == nil {
		t.Fatalf("fake helper has no connection")
	}
	if err := h.write(conn, protocol.IPCFrameData, pkt); err != nil {
		t.Fatalf("emit data: %v", err)
	}
}

func (h *fakeHelper) setFailNext(code string) {
	h.mu.Lock()
	h.failNext = code
	h.mu.Unlock()
}

func (h *fakeHelper) closeConns() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.conns {
		_ = c.Close()
	}
	h.conns = nil
	h.conn = nil
}

/* ------------------------------ IPv4 / VLANStatus 测试夹具 ------------------------------ */

func testIPv4Packet(t *testing.T, src, dst string) []byte {
	t.Helper()
	pkt := make([]byte, 20)
	pkt[0] = 0x45
	pkt[1] = 0
	binary.BigEndian.PutUint16(pkt[2:4], 20)
	binary.BigEndian.PutUint16(pkt[4:6], 0x1234) // id
	pkt[8] = 64
	pkt[9] = 17 // UDP
	parse := func(ip string) [4]byte {
		var b [4]byte
		var a1, a2, a3, a4 byte
		if _, err := fmt.Sscanf(ip, "%d.%d.%d.%d", &a1, &a2, &a3, &a4); err != nil {
			t.Fatalf("bad ip %s: %v", ip, err)
		}
		b = [4]byte{a1, a2, a3, a4}
		return b
	}
	s := parse(src)
	d := parse(dst)
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	// header checksum
	var sum uint32
	for i := 0; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(pkt[i : i+2]))
	}
	for sum > 0xffff {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	cs := ^uint16(sum)
	binary.BigEndian.PutUint16(pkt[10:12], cs)
	return pkt
}

func testSupportedVLANStatus(networkID, roomID, subnet, ip string) client.VLANStatus {
	nid, _ := protocol.ParseNetworkID(networkID)
	rid, _ := protocol.ParseVLANRoomID(roomID)
	prefix := strings.TrimSuffix(subnet, "0/24")
	room := protocol.VLANRoom{
		RoomID: rid, NetworkID: nid, Name: "主房间", Subnet: subnet,
		PoolStart: prefix + "10", PoolEnd: prefix + "20", StaticStart: prefix + "100", StaticEnd: prefix + "110",
	}
	lease := protocol.VLANLease{NetworkID: nid, RoomID: rid, OwnerType: "host", IP: ip, Mode: "static"}
	cap := protocol.DefaultVLANCapability()
	return client.VLANStatus{
		NetworkID: networkID, Connected: true, CapabilityKnown: true, Supported: true,
		Capabilities: []string{"vlan"}, Capability: &cap, Synced: true, StateKnown: true, Active: true,
		Rooms: []protocol.VLANRoom{room}, Leases: []protocol.VLANLease{lease},
		MyLease: &lease, MyRoom: &room, CanManageRooms: true, CanJoin: true,
	}
}
