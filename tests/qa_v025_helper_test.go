package tests

// v0.2.5 Windows VLAN helper 可自动验证部分的独立 QA（不启动真实服务/不加载 Wintun/不执行 netsh 或 PowerShell）：
//   - pkg/protocol IPC 帧编解码（HELLO/REQUEST/RESPONSE/DATA、长度/版本/保留位/负载校验）；
//   - helper.ManagedFirewallRules 规则集合（仅 Private+本适配器+房间子网由实现生成，本文件核对规则清单/协议/端口）；
//   - helper.IPv4ConfigureCommands / IPv4ClearCommands / PrefixMask 的无网关/无 DHCP/无 DNS 策略与静态 IPv4/MTU/metric；
//   - helper.ValidateSIDSyntax 的个人 SID 接受与宽泛内置主体拒绝。
// 真实 Wintun 驱动/命名管道服务/SCM/防火墙生效/UAC/休眠恢复仍需真实 Windows 环境人工验证（本地技术归档
// docs-internal/extensions/virtual-lan/docs/MANUAL_VERIFICATION.md 与 scripts/manual-verify.ps1 提供清单/诊断），
// 不把本文件当作真实系统集成已通过。

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	helper "github.com/game-link/game-link/extensions/virtual-lan/helper"
	"github.com/game-link/game-link/pkg/protocol"
)

func qaIPCLeaseConfig(t *testing.T) protocol.IPCLeaseConfig {
	t.Helper()
	nid, err := protocol.ParseNetworkID("00112233445566778899aabbccddeeff")
	if err != nil {
		t.Fatalf("ParseNetworkID: %v", err)
	}
	rid, err := protocol.ParseVLANRoomID("0123456789abcdef")
	if err != nil {
		t.Fatalf("ParseVLANRoomID: %v", err)
	}
	return protocol.IPCLeaseConfig{NetworkID: nid, RoomID: rid, IP: "10.42.0.10", PrefixLen: 24, Subnet: "10.42.0.0/24", MTU: 1400}
}

func qaArgsText(args []string) string { return strings.Join(args, " ") }

// TestQA13_VLANHelperPolicyAndIPCCodec 独立核对 helper 导出策略函数与 IPC 帧边界。
func TestQA13_VLANHelperPolicyAndIPCCodec(t *testing.T) {
	// 1) PrefixMask：常见掩码与非法前缀。
	for prefix, want := range map[int]string{16: "255.255.0.0", 24: "255.255.255.0", 25: "255.255.255.128", 29: "255.255.255.248", 0: "0.0.0.0", 32: "255.255.255.255"} {
		got, err := helper.PrefixMask(prefix)
		if err != nil || got != want {
			t.Fatalf("PrefixMask(%d) = %q, err=%v, want %q", prefix, got, err, want)
		}
	}
	for _, bad := range []int{-1, 33, 64} {
		if got, err := helper.PrefixMask(bad); err == nil || got != "" {
			t.Fatalf("PrefixMask(%d) accepted invalid prefix: %q %v", bad, got, err)
		}
	}

	// 2) IPv4 配置命令：静态 IPv4/掩码/MTU/metric，无网关、无 DHCP、无 DNS、无默认路由。
	cfg := qaIPCLeaseConfig(t)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("test lease config unexpectedly invalid: %v", err)
	}
	cmds, err := helper.IPv4ConfigureCommands("GameLink VLAN", cfg)
	if err != nil {
		t.Fatalf("IPv4ConfigureCommands: %v", err)
	}
	if len(cmds) != 4 {
		t.Fatalf("IPv4ConfigureCommands returned %d commands, want 4: %+v", len(cmds), cmds)
	}
	if cmds[0].Name != "powershell.exe" {
		t.Fatalf("first command should disable IPv6 binding via PowerShell, got %q", cmds[0].Name)
	}
	psScript := qaArgsText(cmds[0].Args)
	for _, want := range []string{"Get-NetAdapterBinding", "ms_tcpip6", "Disable-NetAdapterBinding", "throw"} {
		if !strings.Contains(psScript, want) {
			t.Fatalf("IPv6 disable script missing %q: %s", want, psScript)
		}
	}
	if strings.Contains(psScript, "Enable-NetAdapterBinding") {
		t.Fatal("script must not enable IPv6")
	}
	if cmds[1].Name != "netsh" || cmds[2].Name != "netsh" || cmds[3].Name != "netsh" {
		t.Fatalf("address/MTU/metric commands should be netsh: %+v", cmds[1:])
	}
	addrArgs := qaArgsText(cmds[1].Args)
	for _, want := range []string{"interface ipv4 set address", "name=GameLink VLAN", "source=static", "address=10.42.0.10", "mask=255.255.255.0", "gateway=none"} {
		if !strings.Contains(addrArgs, want) {
			t.Fatalf("static address command missing %q: %s", want, addrArgs)
		}
	}
	mtuArgs := qaArgsText(cmds[2].Args)
	if !strings.Contains(mtuArgs, "mtu=1400") || !strings.Contains(mtuArgs, "store=active") || !strings.Contains(mtuArgs, "interface=GameLink VLAN") {
		t.Fatalf("MTU command args wrong: %s", mtuArgs)
	}
	metricArgs := qaArgsText(cmds[3].Args)
	if !strings.Contains(metricArgs, "metric=4270") || !strings.Contains(metricArgs, "interface=GameLink VLAN") || !strings.Contains(metricArgs, "store=active") {
		t.Fatalf("metric command args wrong: %s", metricArgs)
	}
	for _, cmd := range cmds {
		all := strings.ToLower(cmd.Name + " " + qaArgsText(cmd.Args))
		for _, forbidden := range []string{"dhcp", "set dns", "add dns", "defaultgateway", "gateway=0.0.0.0", "route add", "new-netroute"} {
			if strings.Contains(all, forbidden) {
				t.Fatalf("configure command contains forbidden %q: %s %s", forbidden, cmd.Name, qaArgsText(cmd.Args))
			}
		}
	}
	clearCmds := helper.IPv4ClearCommands("GameLink VLAN", "10.42.0.10")
	if len(clearCmds) != 1 || clearCmds[0].Name != "netsh" {
		t.Fatalf("IPv4ClearCommands unexpected: %+v", clearCmds)
	}
	clearArgs := qaArgsText(clearCmds[0].Args)
	for _, want := range []string{"interface ipv4 delete address", "name=GameLink VLAN", "address=10.42.0.10"} {
		if !strings.Contains(clearArgs, want) {
			t.Fatalf("clear command missing %q: %s", want, clearArgs)
		}
	}
	if strings.Contains(strings.ToLower(clearArgs), "dhcp") || len(helper.IPv4ClearCommands("GameLink VLAN", "")) != 0 {
		t.Fatalf("clear command must delete static address (never switch to DHCP) and be empty without IP: %+v", clearCmds)
	}
	// 公网/非 RFC1918/非法 MTU 配置必须被拒绝，不生成任何命令。
	for _, mut := range []func(*protocol.IPCLeaseConfig){
		func(c *protocol.IPCLeaseConfig) { c.IP = "203.0.113.1"; c.Subnet = "203.0.113.0/24" },
		func(c *protocol.IPCLeaseConfig) { c.IP = "10.42.0.0" },   // 网络地址
		func(c *protocol.IPCLeaseConfig) { c.IP = "10.42.0.255" }, // 广播地址
		func(c *protocol.IPCLeaseConfig) { c.MTU = 100 },
		func(c *protocol.IPCLeaseConfig) { c.Subnet = "10.42.1.0/24" }, // 与 IP/前缀不一致
	} {
		bad := cfg
		mut(&bad)
		if got, err := helper.IPv4ConfigureCommands("GameLink VLAN", bad); err == nil || got != nil {
			t.Fatalf("invalid lease config accepted: cfg=%+v cmds=%+v", bad, got)
		}
	}

	// 3) 防火墙规则清单：默认为本房间 TCP/UDP Any；启用发现加 mDNS UDP5353 与 SSDP UDP1900，全部 GameLink-VLAN-*。
	base := helper.ManagedFirewallRules(false)
	if len(base) != 2 {
		t.Fatalf("ManagedFirewallRules(false) len=%d, want 2: %+v", len(base), base)
	}
	if base[0].Name == "" || !strings.HasPrefix(base[0].Name, "GameLink-VLAN-") || base[0].Protocol != "TCP" || base[0].LocalPort != "Any" || base[0].RemotePort != "Any" ||
		!strings.HasPrefix(base[1].Name, "GameLink-VLAN-") || base[1].Protocol != "UDP" || base[1].LocalPort != "Any" || base[1].RemotePort != "Any" {
		t.Fatalf("base firewall rules wrong: %+v", base)
	}
	disc := helper.ManagedFirewallRules(true)
	if len(disc) != 4 {
		t.Fatalf("ManagedFirewallRules(true) len=%d, want 4: %+v", len(disc), disc)
	}
	ports := map[string]bool{}
	for _, r := range disc {
		if !strings.HasPrefix(r.Name, "GameLink-VLAN-") {
			t.Fatalf("managed rule name not prefixed GameLink-VLAN-: %+v", r)
		}
		ports[r.Protocol+"/"+r.LocalPort] = true
	}
	for _, want := range []string{"TCP/Any", "UDP/Any", "UDP/5353", "UDP/1900"} {
		if !ports[want] {
			t.Fatalf("discovery firewall rules missing %s: %+v", want, disc)
		}
	}

	// 4) SID 语法/宽泛主体拒绝（安装命令 --user-sid 的独立账户边界）。
	goodSID := "S-1-5-21-111111111-222222222-333333333-1001"
	if err := helper.ValidateSIDSyntax(goodSID); err != nil {
		t.Fatalf("valid individual SID rejected: %v", err)
	}
	for _, bad := range []string{"", "S-1-1-0", "S-1-5-11", "S-1-5-18", "S-1-5-32-544", "S-1-5-32-545", "S-1-5-32-546", "S-1-5-4", "S-1-5-21-01", "S-2-5-21-1", " S-1-5-21-1", "S-1-5-21-99999999999"} {
		if err := helper.ValidateSIDSyntax(bad); err == nil {
			t.Fatalf("invalid/broad SID accepted: %q", bad)
		}
	}

	// 5) IPC 帧编解码：JSON 控制帧与原始 IPv4 数据帧往返；坏帧/越界/错类型拒绝。
	reqPayload, err := json.Marshal(protocol.IPCRequest{ID: 7, Op: protocol.IPCOpStatus})
	if err != nil {
		t.Fatalf("marshal IPCRequest: %v", err)
	}
	var wire bytes.Buffer
	if err := protocol.WriteIPCFrame(&wire, protocol.IPCFrameRequest, reqPayload); err != nil {
		t.Fatalf("WriteIPCFrame request: %v", err)
	}
	frame, err := protocol.ReadIPCFrame(&wire)
	if err != nil || frame.Type != protocol.IPCFrameRequest || !bytes.Equal(frame.Payload, reqPayload) {
		t.Fatalf("ReadIPCFrame request mismatch: type=%v payload=%s err=%v", frame.Type, frame.Payload, err)
	}
	parsedReq, err := protocol.ParseIPCRequest(frame.Payload)
	if err != nil || parsedReq.ID != 7 || parsedReq.Op != protocol.IPCOpStatus || parsedReq.Config != nil || parsedReq.Options != nil {
		t.Fatalf("ParseIPCRequest = %+v err=%v", parsedReq, err)
	}
	if _, err := protocol.ReadIPCFrame(&wire); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadIPCFrame clean EOF = %v, want io.EOF", err)
	}
	// 错误响应往返（ID 回显 + 结构化错误码可 errors.As 取出）。
	errRespPayload, _ := json.Marshal(protocol.IPCResponse{ID: 7, OK: false, Error: &protocol.IPCError{Code: protocol.IPCCodeUnsupportedOp, Message: "unknown op"}})
	respFrame, err := protocol.EncodeIPCFrame(protocol.IPCFrameResponse, errRespPayload)
	if err != nil {
		t.Fatalf("EncodeIPCFrame response: %v", err)
	}
	decoded, err := protocol.DecodeIPCFrame(respFrame)
	if err != nil || decoded.Type != protocol.IPCFrameResponse {
		t.Fatalf("DecodeIPCFrame response: %+v err=%v", decoded, err)
	}
	parsedResp, err := protocol.ParseIPCResponse(decoded.Payload)
	if err != nil || parsedResp.ID != 7 || parsedResp.OK {
		t.Fatalf("ParseIPCResponse = %+v err=%v", parsedResp, err)
	}
	if _, derr := parsedResp.DecodeStatus(); derr == nil {
		t.Fatal("error IPCResponse DecodeStatus unexpectedly succeeded")
	} else {
		var ipcErr *protocol.IPCError
		if !errors.As(derr, &ipcErr) || ipcErr.Code != protocol.IPCCodeUnsupportedOp {
			t.Fatalf("DecodeStatus error = %v, want IPCError UNSUPPORTED_OP", derr)
		}
	}
	// DATA 帧：完整合法 IPv4 包往返；无效 IPv4 拒绝。
	ipPkt := qaVLANPacket(t, "10.42.0.10", "10.42.0.255", []byte("qa-ipc-data"))
	dataFrame, err := protocol.EncodeIPCFrame(protocol.IPCFrameData, ipPkt)
	if err != nil {
		t.Fatalf("EncodeIPCFrame data: %v", err)
	}
	gotData, err := protocol.DecodeIPCFrame(dataFrame)
	if err != nil || gotData.Type != protocol.IPCFrameData || !bytes.Equal(gotData.Payload, ipPkt) {
		t.Fatalf("DecodeIPCFrame data mismatch: %+v err=%v", gotData, err)
	}
	if _, err := protocol.EncodeIPCFrame(protocol.IPCFrameData, []byte("not-an-ipv4-packet")); !errors.Is(err, protocol.ErrInvalidIPCFrame) {
		t.Fatalf("invalid DATA payload error = %v, want ErrInvalidIPCFrame", err)
	}
	if _, err := protocol.EncodeIPCFrame(protocol.IPCFrameRequest, []byte("not-json")); !errors.Is(err, protocol.ErrInvalidIPCFrame) {
		t.Fatalf("non-JSON control payload error = %v, want ErrInvalidIPCFrame", err)
	}
	// 坏帧头：版本错、保留位非零、长度不符、未知类型全部拒绝。
	badCases := []struct {
		name string
		mut  func([]byte) []byte
	}{
		{"bad version", func(b []byte) []byte { b[0] = 9; return b }},
		{"reserved nonzero", func(b []byte) []byte { b[2] = 1; return b }},
		{"length mismatch", func(b []byte) []byte { binary.BigEndian.PutUint32(b[4:8], 12345); return b }},
		{"unknown type", func(b []byte) []byte { b[1] = 0x7f; return b }},
		{"truncated", func(b []byte) []byte { return b[:len(b)-1] }},
	}
	for _, tc := range badCases {
		b := append([]byte(nil), respFrame...)
		b = tc.mut(b)
		if _, err := protocol.DecodeIPCFrame(b); !errors.Is(err, protocol.ErrInvalidIPCFrame) {
			t.Fatalf("%s: DecodeIPCFrame error = %v, want ErrInvalidIPCFrame", tc.name, err)
		}
	}
	if _, err := protocol.DecodeIPCFrame(nil); !errors.Is(err, protocol.ErrInvalidIPCFrame) {
		t.Fatalf("nil frame error = %v, want ErrInvalidIPCFrame", err)
	}
}
