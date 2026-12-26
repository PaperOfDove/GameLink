package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/netip"
	"testing"
	"time"
)

func vlanBuildIPv4Packet(src, dst string, payload []byte) []byte {
	total := 20 + len(payload)
	pkt := make([]byte, total)
	pkt[0] = 0x45
	binary.BigEndian.PutUint16(pkt[2:4], uint16(total))
	pkt[6] = 0x40 // DF
	pkt[8] = 64   // TTL
	pkt[9] = 17   // UDP
	s := netip.MustParseAddr(src).As4()
	d := netip.MustParseAddr(dst).As4()
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	binary.BigEndian.PutUint16(pkt[10:12], IPv4HeaderChecksum(pkt[:20]))
	copy(pkt[20:], payload)
	return pkt
}

func vlanBuildIPv4WithOptions(src, dst string, payload []byte) []byte {
	pkt := make([]byte, 24+len(payload))
	pkt[0] = 0x46 // version 4, IHL 24
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(pkt)))
	pkt[8], pkt[9] = 64, 6
	s := netip.MustParseAddr(src).As4()
	d := netip.MustParseAddr(dst).As4()
	copy(pkt[12:16], s[:])
	copy(pkt[16:20], d[:])
	pkt[20], pkt[21], pkt[22], pkt[23] = 1, 1, 1, 0 // NOP NOP NOP EOL
	binary.BigEndian.PutUint16(pkt[10:12], IPv4HeaderChecksum(pkt[:24]))
	copy(pkt[24:], payload)
	return pkt
}

func vlanFixedHeader() VLANHeader {
	return VLANHeader{
		Version:   VLANDatagramVersion,
		Kind:      VLANDatagramKind,
		MsgID:     0x55667788,
		FragIndex: 0,
		FragCount: 1,
		SrcIP:     [4]byte{10, 42, 0, 10},
		RoomID:    vlanTestRoomID(0x21),
		NetworkID: vlanTestNetworkID(),
	}
}

func TestVLANDatagramWireLayout(t *testing.T) {
	h := vlanFixedHeader()
	h.MsgID = 0x11223344
	h.FragIndex = 1
	h.FragCount = 3
	pkt, err := EncodeVLANDatagram(h, []byte{0xde, 0xad, 0xbe, 0xef})
	if err != nil {
		t.Fatal(err)
	}
	if len(pkt) != VLANHeaderSize+4 || VLANHeaderSize != 40 {
		t.Fatalf("packet length = %d, header size = %d", len(pkt), VLANHeaderSize)
	}
	want := []byte{
		0x02, 0x02, 0x00, 0x00, // version=2, kind=VLAN, flags, reserved
		0x11, 0x22, 0x33, 0x44, // msg_id
		0x00, 0x01, 0x00, 0x03, // frag_index=1, frag_count=3
		10, 42, 0, 10, // src_ip
		0x21, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, // room_id
		0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, // network_id
		0xde, 0xad, 0xbe, 0xef,
	}
	if !bytes.Equal(pkt, want) {
		t.Fatalf("encoded VLAN datagram:\n got % x\nwant % x", pkt, want)
	}
	gotH, chunk, err := DecodeVLANDatagram(pkt)
	if err != nil {
		t.Fatalf("DecodeVLANDatagram: %v", err)
	}
	if gotH != h || !bytes.Equal(chunk, []byte{0xde, 0xad, 0xbe, 0xef}) {
		t.Fatalf("decoded header/chunk mismatch: %+v %x", gotH, chunk)
	}
}

func TestVLANDatagramValidation(t *testing.T) {
	base := vlanFixedHeader()
	good, err := EncodeVLANDatagram(base, []byte("abc"))
	if err != nil {
		t.Fatal(err)
	}
	encodeBad := map[string]struct {
		h     VLANHeader
		chunk []byte
	}{
		"version":      {func() VLANHeader { h := base; h.Version = 1; return h }(), []byte("a")},
		"kind":         {func() VLANHeader { h := base; h.Kind = 1; return h }(), []byte("a")},
		"flags":        {func() VLANHeader { h := base; h.Flags = 1; return h }(), []byte("a")},
		"src_zero":     {func() VLANHeader { h := base; h.SrcIP = [4]byte{}; return h }(), []byte("a")},
		"src_loopback": {func() VLANHeader { h := base; h.SrcIP = [4]byte{127, 0, 0, 1}; return h }(), []byte("a")},
		"src_class_d":  {func() VLANHeader { h := base; h.SrcIP = [4]byte{224, 0, 0, 1}; return h }(), []byte("a")},
		"src_broadcast": {func() VLANHeader {
			h := base
			h.SrcIP = [4]byte{255, 255, 255, 255}
			return h
		}(), []byte("a")},
		"src_zeronet":     {func() VLANHeader { h := base; h.SrcIP = [4]byte{0, 1, 2, 3}; return h }(), []byte("a")},
		"frag_count_zero": {func() VLANHeader { h := base; h.FragCount = 0; return h }(), []byte("a")},
		"frag_count_over": {func() VLANHeader { h := base; h.FragCount = MaxVLANFragmentCount + 1; return h }(), []byte("a")},
		"frag_index_ge":   {func() VLANHeader { h := base; h.FragIndex = 1; return h }(), []byte("a")},
		"room_zero":       {func() VLANHeader { h := base; h.RoomID = VLANRoomID{}; return h }(), []byte("a")},
		"network_zero":    {func() VLANHeader { h := base; h.NetworkID = NetworkID{}; return h }(), []byte("a")},
		"empty_chunk":     {base, nil},
		"chunk_too_large": {base, make([]byte, MaxVLANChunkSize+1)},
	}
	for name, tc := range encodeBad {
		if _, err := EncodeVLANDatagram(tc.h, tc.chunk); !errors.Is(err, ErrInvalidVLANDatagram) {
			t.Errorf("encode %s: err = %v, want ErrInvalidVLANDatagram", name, err)
		}
	}
	if pkt, err := EncodeVLANDatagram(base, make([]byte, MaxVLANChunkSize)); err != nil || len(pkt) != MaxVLANDatagramSize {
		t.Errorf("max chunk encode: len=%d err=%v", len(pkt), err)
	}

	clone := func() []byte { return append([]byte(nil), good...) }
	decodeBad := map[string][]byte{
		"short_header":    good[:39],
		"oversize":        append(clone(), make([]byte, MaxVLANDatagramSize-len(good)+1)...),
		"reserved":        func() []byte { p := clone(); p[3] = 1; return p }(),
		"version":         func() []byte { p := clone(); p[0] = 1; return p }(),
		"kind":            func() []byte { p := clone(); p[1] = 1; return p }(),
		"flags":           func() []byte { p := clone(); p[2] = 1; return p }(),
		"src_zero":        func() []byte { p := clone(); copy(p[12:16], []byte{0, 0, 0, 0}); return p }(),
		"frag_count_zero": func() []byte { p := clone(); p[10], p[11] = 0, 0; return p }(),
		"frag_count_over": func() []byte { p := clone(); p[11] = MaxVLANFragmentCount + 1; return p }(),
		"frag_index_ge":   func() []byte { p := clone(); p[9] = 1; return p }(),
		"room_zero":       func() []byte { p := clone(); clear(p[16:24]); return p }(),
		"network_zero":    func() []byte { p := clone(); clear(p[24:40]); return p }(),
		"empty_chunk":     clone()[:40],
	}
	for name, pkt := range decodeBad {
		if _, _, err := DecodeVLANDatagram(pkt); !errors.Is(err, ErrInvalidVLANDatagram) {
			t.Errorf("decode %s: err = %v, want ErrInvalidVLANDatagram", name, err)
		}
	}
}

func TestDatagramKindDemux(t *testing.T) {
	udpPkt, err := EncodeDatagram(testDatagramHeader(), []byte("abc"))
	if err != nil {
		t.Fatal(err)
	}
	vlanPkt, err := EncodeVLANDatagram(vlanFixedHeader(), []byte("abc"))
	if err != nil {
		t.Fatal(err)
	}
	if DatagramKindUDP != 1 || DatagramKindVLAN != 2 {
		t.Fatalf("datagram kinds changed: UDP=%d VLAN=%d", DatagramKindUDP, DatagramKindVLAN)
	}
	if got := PeekDatagramKind(udpPkt); got != DatagramKindUDP {
		t.Fatalf("UDP kind = %d, want 1", got)
	}
	if got := PeekDatagramKind(vlanPkt); got != DatagramKindVLAN {
		t.Fatalf("VLAN kind = %d, want 2", got)
	}
	for _, p := range [][]byte{nil, {}, {0x02}} {
		if got := PeekDatagramKind(p); got != 0 {
			t.Errorf("PeekDatagramKind(%v) = %d, want 0", p, got)
		}
	}
	// 旧 UDP 解码器必须把 VLAN 数据报视为非法（旧服务端/客户端静默丢弃，不误解为 UDP）。
	if _, _, err := DecodeDatagram(vlanPkt); !errors.Is(err, ErrInvalidDatagram) {
		t.Fatalf("DecodeDatagram(VLAN) err = %v, want ErrInvalidDatagram", err)
	}
	// 新 VLAN 解码器拒绝 UDP 中继数据报。
	if _, _, err := DecodeVLANDatagram(udpPkt); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Fatalf("DecodeVLANDatagram(UDP) err = %v, want ErrInvalidVLANDatagram", err)
	}
}

func TestFragmentVLANAndReassemblerRoundTrip(t *testing.T) {
	h := vlanFixedHeader()
	src := netipMustVLAN("10.42.0.10")
	for _, size := range []int{20, 21, 60, 536, 1159, 1160, 1161, 1400, 1500} {
		payload := make([]byte, size-20)
		for i := range payload {
			payload[i] = byte(i*7 + size)
		}
		pkt := vlanBuildIPv4Packet(src.String(), "10.42.0.20", payload)
		if len(pkt) != size {
			t.Fatalf("built packet size %d, want %d", len(pkt), size)
		}
		for _, maxDS := range []int{576, 700, 1130, 1200} {
			h.MsgID = uint32(size*1000 + maxDS)
			frags, err := FragmentVLAN(h, pkt, maxDS)
			if err != nil {
				t.Fatalf("FragmentVLAN(size=%d,maxDS=%d): %v", size, maxDS, err)
			}
			wantCount := (size + (maxDS - VLANHeaderSize) - 1) / (maxDS - VLANHeaderSize)
			if len(frags) != wantCount || len(frags) > MaxVLANFragmentCount {
				t.Fatalf("size=%d maxDS=%d fragments=%d, want %d (max %d)", size, maxDS, len(frags), wantCount, MaxVLANFragmentCount)
			}
			for i, fp := range frags {
				if len(fp) > maxDS || len(fp) <= VLANHeaderSize {
					t.Fatalf("fragment %d length %d out of range (maxDS=%d)", i, len(fp), maxDS)
				}
				fh, chunk, err := DecodeVLANDatagram(fp)
				if err != nil {
					t.Fatalf("decode fragment %d: %v", i, err)
				}
				if fh.Version != VLANDatagramVersion || fh.Kind != VLANDatagramKind || fh.Flags != 0 ||
					fh.MsgID != h.MsgID || fh.SrcIP != h.SrcIP || fh.RoomID != h.RoomID || fh.NetworkID != h.NetworkID ||
					fh.FragIndex != uint16(i) || fh.FragCount != uint16(len(frags)) || len(chunk) == 0 {
					t.Fatalf("fragment %d header mismatch: %+v (chunk %d)", i, fh, len(chunk))
				}
			}
			// 乱序（逆序）重组。
			r := NewVLANReassembler(VLANReassemblerOptions{})
			now := time.Unix(1800000000, 0)
			var got []byte
			for i := len(frags) - 1; i >= 0; i-- {
				out, complete, err := r.Add(frags[i], now)
				if err != nil {
					t.Fatalf("Add fragment %d: %v", i, err)
				}
				if i > 0 && complete {
					t.Fatalf("completed early at fragment %d", i)
				}
				if complete {
					got = out
				}
			}
			if got == nil || !bytes.Equal(got, pkt) {
				t.Fatalf("reassembled mismatch (size=%d,maxDS=%d): got %d bytes", size, maxDS, len(got))
			}
			if r.InFlight() != 0 {
				t.Fatalf("in-flight after completion = %d", r.InFlight())
			}
		}
	}
	// 默认 1200 字节数据报：1400 MTU 的包恰好 2 片。
	pkt1400 := vlanBuildIPv4Packet(src.String(), "10.42.0.20", make([]byte, 1380))
	frags, err := FragmentVLAN(h, pkt1400, MaxVLANDatagramSize)
	if err != nil || len(frags) != 2 {
		t.Fatalf("1400-byte packet at 1200: frags=%d err=%v", len(frags), err)
	}
}

func netipMustVLAN(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestFragmentVLANErrors(t *testing.T) {
	h := vlanFixedHeader()
	src := "10.42.0.10"
	good := vlanBuildIPv4Packet(src, "10.42.0.20", []byte("payload"))
	if _, err := FragmentVLAN(h, good, 40); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("maxDatagramSize 40 err = %v", err)
	}
	if _, err := FragmentVLAN(h, good, 1201); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("maxDatagramSize 1201 err = %v", err)
	}
	// 最大分片数约束：41 字节数据报一次仅 1 字节分片 → 100 字节包需 100 片 > 4。
	if _, err := FragmentVLAN(h, vlanBuildIPv4Packet(src, "10.42.0.20", make([]byte, 80)), 41); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("too many fragments err = %v", err)
	}
	// 外层 src_ip 与内层 IPv4 源不一致。
	mismatch := h
	mismatch.SrcIP = [4]byte{10, 42, 0, 11}
	if _, err := FragmentVLAN(mismatch, good, 1200); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("src mismatch err = %v", err)
	}
	// 非法 IPv4（校验和错误）。
	badSum := vlanBuildIPv4Packet(src, "10.42.0.20", []byte("payload"))
	badSum[10] ^= 0xff
	if _, err := FragmentVLAN(h, badSum, 1200); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("bad checksum err = %v", err)
	}
	// 非法 IPv4（IPv6）。
	if _, err := FragmentVLAN(h, make([]byte, 60), 1200); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("zero packet err = %v", err)
	}
	// 超过 1500 字节的 IPv4 包。
	big := make([]byte, 1501)
	big[0] = 0x45
	binary.BigEndian.PutUint16(big[2:4], 1501)
	big[8], big[9] = 64, 17
	s := netip.MustParseAddr(src).As4()
	copy(big[12:16], s[:])
	d := netip.MustParseAddr("10.42.0.20").As4()
	copy(big[16:20], d[:])
	binary.BigEndian.PutUint16(big[10:12], IPv4HeaderChecksum(big[:20]))
	if _, err := FragmentVLAN(h, big, 1200); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("1501-byte packet err = %v", err)
	}
	// 空载荷。
	if _, err := FragmentVLAN(h, nil, 1200); !errors.Is(err, ErrInvalidVLANDatagram) {
		t.Errorf("nil packet err = %v", err)
	}
}

func TestVLANReassemblerEdgeCases(t *testing.T) {
	h := vlanFixedHeader()
	src := "10.42.0.10"
	pkt := vlanBuildIPv4Packet(src, "10.42.0.20", bytes.Repeat([]byte{0xab}, 1300)) // 1320 bytes → 2 fragments at 1200
	frags, err := FragmentVLAN(h, pkt, 1200)
	if err != nil || len(frags) != 2 {
		t.Fatalf("fragment: %d %v", len(frags), err)
	}
	t0 := time.Unix(1800000000, 0)

	t.Run("duplicate_fragment_ignored", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{})
		for i := 0; i < 3; i++ {
			if _, complete, err := r.Add(frags[0], t0); err != nil || complete {
				t.Fatalf("dup add #%d: complete=%v err=%v", i, complete, err)
			}
		}
		out, complete, err := r.Add(frags[1], t0)
		if err != nil || !complete || !bytes.Equal(out, pkt) {
			t.Fatalf("complete after duplicates: complete=%v err=%v len=%d", complete, err, len(out))
		}
	})

	t.Run("interleaved_senders_same_msg_id", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{})
		// 另一发送者（不同 src_ip）使用相同 msg_id 与房间，不得与第一个发送者的分片混淆。
		h2 := h
		h2.SrcIP = [4]byte{10, 42, 0, 11}
		pkt2 := vlanBuildIPv4Packet("10.42.0.11", "10.42.0.20", bytes.Repeat([]byte{0xcd}, 1300))
		frags2, err := FragmentVLAN(h2, pkt2, 1200)
		if err != nil || len(frags2) != 2 {
			t.Fatalf("fragment2: %d %v", len(frags2), err)
		}
		if _, complete, err := r.Add(frags[0], t0); err != nil || complete {
			t.Fatalf("sender1 frag0: %v %v", complete, err)
		}
		if _, complete, err := r.Add(frags2[0], t0); err != nil || complete {
			t.Fatalf("sender2 frag0: %v %v", complete, err)
		}
		out1, complete, err := r.Add(frags[1], t0)
		if err != nil || !complete || !bytes.Equal(out1, pkt) {
			t.Fatalf("sender1 completion failed: %v %v", complete, err)
		}
		out2, complete, err := r.Add(frags2[1], t0)
		if err != nil || !complete || !bytes.Equal(out2, pkt2) {
			t.Fatalf("sender2 completion failed: %v %v", complete, err)
		}
	})

	t.Run("timeout_discards_incomplete", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{Timeout: 5 * time.Second})
		if _, complete, err := r.Add(frags[0], t0); err != nil || complete {
			t.Fatalf("frag0: %v %v", complete, err)
		}
		// 超时后 frag1 到来：旧条目先被清理，frag1 成为新的不完整条目。
		if _, complete, err := r.Add(frags[1], t0.Add(6*time.Second)); err != nil || complete {
			t.Fatalf("frag1 after timeout should not complete: complete=%v err=%v", complete, err)
		}
		if r.InFlight() != 1 {
			t.Fatalf("in-flight after timeout+lone fragment = %d, want 1", r.InFlight())
		}
	})

	t.Run("eviction_oldest_when_full", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{MaxInFlight: 2})
		mk := func(msg uint32) []byte {
			hh := h
			hh.MsgID = msg
			p := vlanBuildIPv4Packet(src, "10.42.0.20", bytes.Repeat([]byte{1}, 1300))
			ff, err := FragmentVLAN(hh, p, 1200)
			if err != nil {
				t.Fatal(err)
			}
			return ff[0]
		}
		if _, _, err := r.Add(mk(1), t0); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.Add(mk(2), t0.Add(1*time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.Add(mk(3), t0.Add(2*time.Second)); err != nil {
			t.Fatal(err)
		}
		if r.InFlight() != 2 {
			t.Fatalf("in-flight = %d, want 2 (bounded)", r.InFlight())
		}
	})

	t.Run("inconsistent_fragment_count", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{})
		hh := h
		hh.FragCount = 2
		first, err := EncodeVLANDatagram(hh, []byte{1, 2, 3})
		if err != nil {
			t.Fatal(err)
		}
		if _, complete, err := r.Add(first, t0); err != nil || complete {
			t.Fatalf("first: %v %v", complete, err)
		}
		hh.FragCount = 3
		second, err := EncodeVLANDatagram(hh, []byte{4, 5, 6})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.Add(second, t0); !errors.Is(err, ErrInvalidVLANDatagram) {
			t.Fatalf("inconsistent frag_count err = %v", err)
		}
		if r.InFlight() != 0 {
			t.Fatalf("entry should be dropped, in-flight=%d", r.InFlight())
		}
	})

	t.Run("accumulated_oversize", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{})
		hh := h
		hh.FragCount = 4
		for i := 0; i < 4; i++ {
			hh.FragIndex = uint16(i)
			fp, err := EncodeVLANDatagram(hh, make([]byte, 500))
			if err != nil {
				t.Fatal(err)
			}
			_, complete, err := r.Add(fp, t0)
			switch {
			case i < 3 && (err != nil || complete):
				t.Fatalf("fragment %d: complete=%v err=%v", i, complete, err)
			case i == 3 && !errors.Is(err, ErrInvalidVLANDatagram):
				t.Fatalf("fragment %d: err=%v, want ErrInvalidVLANDatagram", i, err)
			}
		}
		if r.InFlight() != 0 {
			t.Fatalf("oversize entry not dropped")
		}
	})

	t.Run("assembled_too_short", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{})
		fp, err := EncodeVLANDatagram(h, make([]byte, 10))
		if err != nil {
			t.Fatal(err)
		}
		if _, complete, err := r.Add(fp, t0); complete || !errors.Is(err, ErrInvalidVLANDatagram) {
			t.Fatalf("short packet: complete=%v err=%v", complete, err)
		}
		if r.InFlight() != 0 {
			t.Fatal("short entry not dropped")
		}
	})

	t.Run("invalid_datagram", func(t *testing.T) {
		r := NewVLANReassembler(VLANReassemblerOptions{})
		if _, _, err := r.Add([]byte{1, 2, 3}, t0); !errors.Is(err, ErrInvalidVLANDatagram) {
			t.Fatalf("short datagram err = %v", err)
		}
	})
}

func TestParseIPv4PacketAndChecksum(t *testing.T) {
	pkt := vlanBuildIPv4Packet("10.42.0.10", "10.42.0.20", []byte("hello"))
	info, err := ParseIPv4Packet(pkt)
	if err != nil {
		t.Fatalf("ParseIPv4Packet: %v", err)
	}
	if info.IHL != 20 || info.TotalLength != len(pkt) || info.Src.String() != "10.42.0.10" || info.Dst.String() != "10.42.0.20" ||
		info.Protocol != 17 || info.TTL != 64 || info.MoreFragments || info.FragmentOffset != 0 {
		t.Fatalf("info mismatch: %+v", info)
	}
	// IPv4 选项（IHL=24）应被接受；校验和覆盖完整首部。
	withOpts := vlanBuildIPv4WithOptions("10.42.0.10", "10.42.0.20", []byte("xyz"))
	info, err = ParseIPv4Packet(withOpts)
	if err != nil || info.IHL != 24 || info.TotalLength != len(withOpts) || info.Dst.String() != "10.42.0.20" {
		t.Fatalf("options packet: %+v %v", info, err)
	}
	// IP 层分片标志（MF/offset）允许透传。
	frag := vlanBuildIPv4Packet("10.42.0.10", "10.42.0.20", []byte("fragment"))
	binary.BigEndian.PutUint16(frag[6:8], 0x2000|0x0010)
	binary.BigEndian.PutUint16(frag[10:12], 0)
	binary.BigEndian.PutUint16(frag[10:12], IPv4HeaderChecksum(frag[:20]))
	info, err = ParseIPv4Packet(frag)
	if err != nil || !info.MoreFragments || info.FragmentOffset != 0x10 {
		t.Fatalf("fragmented packet: %+v %v", info, err)
	}

	// 校验和辅助：置零字段计算后写回，整包校验和折叠为 0xFFFF。
	hdr := append([]byte(nil), pkt[:20]...)
	hdr[10], hdr[11] = 0, 0
	sum := IPv4HeaderChecksum(hdr)
	binary.BigEndian.PutUint16(hdr[10:12], sum)
	if !ipv4HeaderChecksumValid(hdr) {
		t.Fatalf("IPv4HeaderChecksum did not verify")
	}

	clonePkt := func() []byte { return append([]byte(nil), pkt...) }
	bad := map[string]func() []byte{
		"nil":           func() []byte { return nil },
		"short_19":      func() []byte { return pkt[:19] },
		"version6":      func() []byte { p := clonePkt(); p[0] = 0x65; return p },
		"ihl_too_small": func() []byte { p := clonePkt(); p[0] = 0x44; return p },
		"ihl_gt_len":    func() []byte { p := clonePkt(); p[0] = 0x4f; return p },
		"total_lt_ihl":  func() []byte { p := clonePkt(); binary.BigEndian.PutUint16(p[2:4], 16); return p },
		"total_ne_len": func() []byte {
			p := clonePkt()
			binary.BigEndian.PutUint16(p[2:4], uint16(len(p)+1))
			return p
		},
		"trailing_bytes": func() []byte { return append(clonePkt(), 0x00) },
		"bad_checksum":   func() []byte { p := clonePkt(); p[10] ^= 0x01; return p },
		"reserved_flag": func() []byte {
			p := clonePkt()
			binary.BigEndian.PutUint16(p[6:8], 0x8000)
			binary.BigEndian.PutUint16(p[10:12], 0)
			binary.BigEndian.PutUint16(p[10:12], IPv4HeaderChecksum(p[:20]))
			return p
		},
		"ipv6_packet": func() []byte {
			p := make([]byte, 40)
			p[0] = 0x60
			return p
		},
		"too_large_1501": func() []byte {
			p := make([]byte, 1501)
			p[0] = 0x45
			binary.BigEndian.PutUint16(p[2:4], 1501)
			p[8], p[9] = 64, 17
			s := netip.MustParseAddr("10.42.0.10").As4()
			d := netip.MustParseAddr("10.42.0.20").As4()
			copy(p[12:16], s[:])
			copy(p[16:20], d[:])
			binary.BigEndian.PutUint16(p[10:12], IPv4HeaderChecksum(p[:20]))
			return p
		},
	}
	for name, fn := range bad {
		if _, err := ParseIPv4Packet(fn()); !errors.Is(err, ErrInvalidIPv4Packet) {
			t.Errorf("ParseIPv4Packet(%s) err = %v, want ErrInvalidIPv4Packet", name, err)
		}
	}
}

func TestClassifyVLANDestination(t *testing.T) {
	room := vlanTestRoom(1)
	plan, err := room.Plan()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]VLANDestinationKind{
		"10.42.0.1":       VLANDestUnicast,
		"10.42.0.10":      VLANDestUnicast,
		"10.42.0.254":     VLANDestUnicast,
		"10.42.0.255":     VLANDestSubnetBroadcast,
		"255.255.255.255": VLANDestLimitedBroadcast,
		"224.0.0.251":     VLANDestMulticast, // mDNS
		"239.255.255.250": VLANDestMulticast, // SSDP
		"224.0.0.1":       VLANDestMulticast,
		"239.255.255.255": VLANDestMulticast,
		"10.42.0.0":       VLANDestInvalid, // 网络地址
		"10.43.0.1":       VLANDestInvalid, // 子网外单播
		"203.0.113.1":     VLANDestInvalid, // 公网（RFC5737 文档地址示例）：无出口网关
		"172.16.0.1":      VLANDestInvalid, // 其他私网但不在本房间子网
		"192.168.1.1":     VLANDestInvalid,
		"0.0.0.0":         VLANDestInvalid,
		"240.0.0.1":       VLANDestInvalid, // 保留范围
		"127.0.0.1":       VLANDestInvalid,
		"10.42.1.255":     VLANDestInvalid, // 不是本房间子网广播
	}
	for s, want := range cases {
		if got := plan.ClassifyDestination(netip.MustParseAddr(s)); got != want {
			t.Errorf("ClassifyDestination(%s) = %s, want %s", s, got, want)
		}
	}
	if got := plan.ClassifyDestination(netip.MustParseAddr("fd00::1")); got != VLANDestInvalid {
		t.Errorf("IPv6 destination must be invalid, got %s", got)
	}
	for kind, want := range map[VLANDestinationKind]string{
		VLANDestInvalid: "invalid", VLANDestUnicast: "unicast", VLANDestSubnetBroadcast: "subnet_broadcast",
		VLANDestLimitedBroadcast: "limited_broadcast", VLANDestMulticast: "multicast",
	} {
		if got := kind.String(); got != want {
			t.Errorf("kind String = %q, want %q", got, want)
		}
	}
	if got := VLANDestinationKind(99).String(); got == "" {
		t.Error("unknown kind String should not be empty")
	}
	pkt := vlanBuildIPv4Packet("10.42.0.10", "239.255.255.250", []byte("ssdp"))
	info, kind, err := plan.ClassifyPacket(pkt)
	if err != nil || kind != VLANDestMulticast || info.Dst.String() != "239.255.255.250" {
		t.Fatalf("ClassifyPacket = %+v %s %v", info, kind, err)
	}
	if _, kind, err := plan.ClassifyPacket([]byte{0x60}); err == nil || kind != VLANDestInvalid {
		t.Fatalf("ClassifyPacket invalid should fail: kind=%s err=%v", kind, err)
	}
}
