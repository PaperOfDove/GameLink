package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"
)

func testDatagramHeader() DatagramHeader {
	return DatagramHeader{
		Version:   DatagramVersion,
		Kind:      DatagramKindUDP,
		FlowID:    0x11223344,
		MsgID:     0x55667788,
		FragIndex: 0,
		FragCount: 1,
		ServiceID: testServiceID(),
		NetworkID: testNetworkID(),
	}
}

func TestDatagramWireLayout(t *testing.T) {
	h := testDatagramHeader()
	h.FragIndex = 1
	h.FragCount = 3
	pkt, err := EncodeDatagram(h, []byte{0xde, 0xad, 0xbe, 0xef})
	if err != nil {
		t.Fatal(err)
	}
	if len(pkt) != DatagramHeaderSize+4 || DatagramHeaderSize != 40 {
		t.Fatalf("packet length = %d, header size = %d", len(pkt), DatagramHeaderSize)
	}
	want := []byte{
		0x02, 0x01, 0x00, 0x00, // version=2, kind=UDP, flags, reserved
		0x11, 0x22, 0x33, 0x44, // flow_id
		0x55, 0x66, 0x77, 0x88, // msg_id
		0x00, 0x01, 0x00, 0x03, // frag_index=1, frag_count=3
		1, 2, 3, 4, 5, 6, 7, 8, // service_id
		0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, // network_id
		0xde, 0xad, 0xbe, 0xef,
	}
	if !bytes.Equal(pkt, want) {
		t.Fatalf("encoded datagram:\n got % x\nwant % x", pkt, want)
	}
	gotH, chunk, err := DecodeDatagram(pkt)
	if err != nil {
		t.Fatalf("DecodeDatagram: %v", err)
	}
	if gotH != h || !bytes.Equal(chunk, []byte{0xde, 0xad, 0xbe, 0xef}) {
		t.Fatalf("decoded header/chunk mismatch: %+v % x", gotH, chunk)
	}
}

func TestDatagramValidation(t *testing.T) {
	base := testDatagramHeader()
	good, err := EncodeDatagram(base, []byte("abc"))
	if err != nil {
		t.Fatal(err)
	}
	clone := func() []byte {
		c := make([]byte, len(good))
		copy(c, good)
		return c
	}
	cases := []struct {
		name string
		pkt  []byte
		want error
	}{
		{"nil", nil, ErrInvalidDatagram},
		{"short header", good[:39], ErrInvalidDatagram},
		{"bad version", func() []byte { p := clone(); p[0] = 3; return p }(), ErrInvalidDatagram},
		{"bad kind", func() []byte { p := clone(); p[1] = 2; return p }(), ErrInvalidDatagram},
		{"nonzero flags", func() []byte { p := clone(); p[2] = 1; return p }(), ErrInvalidDatagram},
		{"nonzero reserved", func() []byte { p := clone(); p[3] = 1; return p }(), ErrInvalidDatagram},
		{"zero flow id", func() []byte { p := clone(); p[4], p[5], p[6], p[7] = 0, 0, 0, 0; return p }(), ErrInvalidDatagram},
		{"zero frag count", func() []byte { p := clone(); binary.BigEndian.PutUint16(p[14:16], 0); return p }(), ErrInvalidDatagram},
		{"frag index == count", func() []byte {
			p := clone()
			binary.BigEndian.PutUint16(p[12:14], 1)
			binary.BigEndian.PutUint16(p[14:16], 1)
			return p
		}(), ErrInvalidDatagram},
		{"zero service id", func() []byte {
			p := clone()
			for i := 16; i < 24; i++ {
				p[i] = 0
			}
			return p
		}(), ErrInvalidDatagram},
		{"zero network id", func() []byte {
			p := clone()
			for i := 24; i < 40; i++ {
				p[i] = 0
			}
			return p
		}(), ErrInvalidDatagram},
		{"oversize chunk", append(clone(), make([]byte, MaxUDPChunkSize)...), ErrInvalidDatagram},
	}
	for _, tc := range cases {
		if _, _, err := DecodeDatagram(tc.pkt); !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v", tc.name, err, tc.want)
		}
	}
	// 多分片消息中的空分片非法。
	multi := base
	multi.FragCount = 2
	multi.FragIndex = 1
	if _, err := EncodeDatagram(multi, nil); !errors.Is(err, ErrInvalidDatagram) {
		t.Errorf("empty multi-fragment chunk error = %v", err)
	}
	// 单分片消息允许零长度载荷。
	single, err := EncodeDatagram(base, nil)
	if err != nil || len(single) != DatagramHeaderSize {
		t.Errorf("zero-length single fragment: len=%d err=%v", len(single), err)
	}
	if _, chunk, err := DecodeDatagram(single); err != nil || len(chunk) != 0 {
		t.Errorf("decode zero-length single fragment: %v %d", err, len(chunk))
	}
	// 头部字段非法（编码侧）。
	for _, mutate := range []func(*DatagramHeader){
		func(h *DatagramHeader) { h.Version = 9 },
		func(h *DatagramHeader) { h.Kind = 9 },
		func(h *DatagramHeader) { h.Flags = 1 },
		func(h *DatagramHeader) { h.FlowID = 0 },
		func(h *DatagramHeader) { h.FragCount = 0 },
		func(h *DatagramHeader) { h.FragIndex = 5; h.FragCount = 2 },
		func(h *DatagramHeader) { h.ServiceID = ServiceID{} },
		func(h *DatagramHeader) { h.NetworkID = NetworkID{} },
	} {
		h := base
		mutate(&h)
		if _, err := EncodeDatagram(h, []byte("x")); !errors.Is(err, ErrInvalidDatagram) {
			t.Errorf("EncodeDatagram invalid header (%+v) error = %v", h, err)
		}
	}
	if _, err := EncodeDatagram(base, make([]byte, MaxUDPChunkSize+1)); !errors.Is(err, ErrInvalidDatagram) {
		t.Errorf("oversize chunk encode error = %v", err)
	}
}

func TestFragmentUDPRoundTrip(t *testing.T) {
	sizes := []int{0, 1, 100, 1160, 1161, 1162, 2320, 2321, 5000, 30000, MaxUDPPayloadSize}
	for _, size := range sizes {
		for _, maxSize := range []int{MaxRelayDatagramSize, 576, 700} {
			payload := make([]byte, size)
			for i := range payload {
				payload[i] = byte((i*31 + size) % 251)
			}
			h := testDatagramHeader()
			h.FragIndex = 7 // 应被覆盖
			h.FragCount = 9
			pkts, err := FragmentUDP(h, payload, maxSize)
			if err != nil {
				t.Fatalf("size %d max %d: FragmentUDP: %v", size, maxSize, err)
			}
			chunkSize := maxSize - DatagramHeaderSize
			wantCount := (size + chunkSize - 1) / chunkSize
			if wantCount == 0 {
				wantCount = 1
			}
			if len(pkts) != wantCount {
				t.Fatalf("size %d max %d: fragments = %d, want %d", size, maxSize, len(pkts), wantCount)
			}
			r := NewReassembler(ReassemblerOptions{})
			now := time.Unix(1700000000, 0)
			var got []byte
			completed := false
			for i, pkt := range pkts {
				if len(pkt) > maxSize {
					t.Fatalf("size %d max %d: fragment %d length %d exceeds max", size, maxSize, i, len(pkt))
				}
				hd, chunk, err := DecodeDatagram(pkt)
				if err != nil {
					t.Fatalf("size %d max %d: decode fragment %d: %v", size, maxSize, i, err)
				}
				if hd.FragIndex != uint16(i) || hd.FragCount != uint16(wantCount) || hd.FlowID != h.FlowID ||
					hd.MsgID != h.MsgID || hd.ServiceID != h.ServiceID || hd.NetworkID != h.NetworkID {
					t.Fatalf("size %d max %d: fragment %d header wrong: %+v", size, maxSize, i, hd)
				}
				if i < len(pkts)-1 && len(chunk) != chunkSize {
					t.Fatalf("size %d max %d: non-final fragment %d chunk len %d, want %d", size, maxSize, i, len(chunk), chunkSize)
				}
				out, done, err := r.Add(pkt, now)
				if err != nil {
					t.Fatalf("size %d max %d: reassemble fragment %d: %v", size, maxSize, i, err)
				}
				if done {
					if completed {
						t.Fatalf("completed twice")
					}
					completed = true
					got = out
				} else if i == len(pkts)-1 {
					t.Fatalf("size %d max %d: not completed after final fragment", size, maxSize)
				}
			}
			if !completed {
				t.Fatalf("size %d max %d: not completed", size, maxSize)
			}
			if got == nil || !bytes.Equal(got, payload) {
				t.Fatalf("size %d max %d: reassembled payload mismatch (len %d vs %d, nil=%v)", size, maxSize, len(got), len(payload), got == nil)
			}
			if r.InFlight() != 0 {
				t.Fatalf("size %d max %d: reassembler leaked %d entries", size, maxSize, r.InFlight())
			}
		}
	}
}

func TestFragmentUDPErrors(t *testing.T) {
	h := testDatagramHeader()
	for _, maxSize := range []int{0, 39, 40, 41, 1201, -1} {
		if maxSize == 41 {
			if _, err := FragmentUDP(h, []byte("x"), maxSize); err != nil {
				t.Errorf("maxSize 41 should be valid: %v", err)
			}
			continue
		}
		if _, err := FragmentUDP(h, []byte("x"), maxSize); !errors.Is(err, ErrInvalidDatagram) {
			t.Errorf("maxSize %d error = %v, want ErrInvalidDatagram", maxSize, err)
		}
	}
	if _, err := FragmentUDP(h, make([]byte, MaxUDPPayloadSize+1), MaxRelayDatagramSize); !errors.Is(err, ErrInvalidDatagram) {
		t.Errorf("oversize payload error = %v", err)
	}
	// 合法边界：恰好 1200 字节数据报 → 1160 数据字节 + 40 头。
	if _, err := FragmentUDP(h, make([]byte, MaxUDPChunkSize), MaxRelayDatagramSize); err != nil {
		t.Errorf("exact chunk payload: %v", err)
	}
}

func TestReassemblerOutOfOrderDuplicateAndInterleaved(t *testing.T) {
	now := time.Unix(1700000000, 0)
	h := testDatagramHeader()
	h.MsgID = 1
	payloadA := bytes.Repeat([]byte("A"), 3000)
	payloadB := bytes.Repeat([]byte("B"), 2500)
	pktsA, err := FragmentUDP(h, payloadA, MaxRelayDatagramSize)
	if err != nil {
		t.Fatal(err)
	}
	h2 := h
	h2.MsgID = 2
	pktsB, err := FragmentUDP(h2, payloadB, MaxRelayDatagramSize)
	if err != nil {
		t.Fatal(err)
	}
	if len(pktsA) != 3 || len(pktsB) != 3 {
		t.Fatalf("fragment counts = %d, %d", len(pktsA), len(pktsB))
	}
	r := NewReassembler(ReassemblerOptions{MaxInFlight: 8, Timeout: time.Second})

	// 交错、乱序、重复：A[2], B[1], A[0], A[0] 重复, B[0], B[2], A[1]。
	feed := func(pkt []byte) ([]byte, bool) {
		out, done, err := r.Add(pkt, now)
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		return out, done
	}
	if _, done := feed(pktsA[2]); done {
		t.Fatal("A completed early")
	}
	if _, done := feed(pktsB[1]); done {
		t.Fatal("B completed early")
	}
	if _, done := feed(pktsA[0]); done {
		t.Fatal("A completed early")
	}
	// 重复分片忽略，不增加计数。
	if _, done := feed(pktsA[0]); done {
		t.Fatal("duplicate fragment completed A")
	}
	if r.InFlight() != 2 {
		t.Fatalf("InFlight = %d, want 2", r.InFlight())
	}
	if _, done := feed(pktsB[0]); done {
		t.Fatal("B completed early")
	}
	outB, done := feed(pktsB[2])
	if !done || !bytes.Equal(outB, payloadB) {
		t.Fatalf("B not reassembled correctly")
	}
	outA, done := feed(pktsA[1])
	if !done || !bytes.Equal(outA, payloadA) {
		t.Fatalf("A not reassembled correctly")
	}
	if r.InFlight() != 0 {
		t.Fatalf("InFlight = %d after completion", r.InFlight())
	}
}

func TestReassemblerTimeoutAndEviction(t *testing.T) {
	t0 := time.Unix(1700000000, 0)
	h := testDatagramHeader()
	payload := bytes.Repeat([]byte("x"), 2500)
	pkts, _ := FragmentUDP(h, payload, MaxRelayDatagramSize)
	// 3 片：先喂前两片，超时后第三片到达不应完成。
	r := NewReassembler(ReassemblerOptions{MaxInFlight: 4, Timeout: 5 * time.Second})
	if _, done, err := r.Add(pkts[0], t0); err != nil || done {
		t.Fatalf("first fragment: done=%v err=%v", done, err)
	}
	if _, done, err := r.Add(pkts[1], t0.Add(time.Second)); err != nil || done {
		t.Fatalf("second fragment: done=%v err=%v", done, err)
	}
	// 超时后（>5s 自条目创建时间）条目被清理；后续分片作为新条目不完整。
	if _, done, err := r.Add(pkts[2], t0.Add(6*time.Second)); err != nil || done {
		t.Fatalf("late fragment should not complete: done=%v err=%v", done, err)
	}
	if r.InFlight() != 1 {
		t.Fatalf("late fragment should start new partial entry, InFlight=%d", r.InFlight())
	}
	r2 := NewReassembler(ReassemblerOptions{Timeout: time.Second})
	_, _, _ = r2.Add(pkts[0], t0)
	_, _, _ = r2.Add(pkts[1], t0.Add(500*time.Millisecond))
	if r2.InFlight() != 1 {
		t.Fatalf("InFlight = %d, want 1", r2.InFlight())
	}
	// 非分片消息（单分片）超时参与 GC。
	other := testDatagramHeader()
	other.MsgID = 7
	single, _ := EncodeDatagram(other, []byte("hello"))
	if _, done, err := r2.Add(single, t0.Add(2*time.Second)); err != nil || !done {
		t.Fatalf("single fragment: done=%v err=%v", done, err)
	}
	if r2.InFlight() != 0 {
		t.Fatalf("InFlight after GC = %d, want 0", r2.InFlight())
	}

	// 淘汰最旧：MaxInFlight=2，三个不同消息各喂 1 片，第一个应被淘汰而无法补全。
	r3 := NewReassembler(ReassemblerOptions{MaxInFlight: 2, Timeout: time.Minute})
	mk := func(msgID uint32) [][]byte {
		hh := testDatagramHeader()
		hh.MsgID = msgID
		parts, err := FragmentUDP(hh, bytes.Repeat([]byte{byte(msgID)}, 2000), MaxRelayDatagramSize)
		if err != nil || len(parts) != 2 {
			t.Fatalf("fragments: %v %d", err, len(parts))
		}
		return parts
	}
	m1, m2, m3 := mk(1), mk(2), mk(3)
	_, _, _ = r3.Add(m1[0], t0)
	_, _, _ = r3.Add(m2[0], t0.Add(time.Millisecond))
	_, _, _ = r3.Add(m3[0], t0.Add(2*time.Millisecond)) // 淘汰 m1[0]
	if r3.InFlight() != 2 {
		t.Fatalf("InFlight = %d, want 2", r3.InFlight())
	}
	if out, done, _ := r3.Add(m2[1], t0.Add(3*time.Millisecond)); !done || len(out) != 2000 {
		t.Fatalf("m2 should complete")
	}
	if out, done, _ := r3.Add(m3[1], t0.Add(4*time.Millisecond)); !done || len(out) != 2000 {
		t.Fatalf("m3 should complete")
	}
	// m1 的第一片已被淘汰：后到的第二片只能开启一个新的不完整条目，不会完成。
	if _, done, _ := r3.Add(m1[1], t0.Add(5*time.Millisecond)); done {
		t.Fatalf("evicted message should not complete")
	}
}

func TestReassemblerErrors(t *testing.T) {
	now := time.Unix(1700000000, 0)
	r := NewReassembler(ReassemblerOptions{})
	if _, _, err := r.Add([]byte{1, 2, 3}, now); !errors.Is(err, ErrInvalidDatagram) {
		t.Errorf("short packet error = %v", err)
	}
	h := testDatagramHeader()
	parts, _ := FragmentUDP(h, bytes.Repeat([]byte("z"), 3000), MaxRelayDatagramSize) // 3 片
	if _, _, err := r.Add(parts[0], now); err != nil {
		t.Fatalf("first fragment: %v", err)
	}
	// 同一消息的第二片声称 frag_count 不同 → 冲突错误且条目被丢弃。
	conflict, err := EncodeDatagram(DatagramHeader{
		Version: DatagramVersion, Kind: DatagramKindUDP, FlowID: h.FlowID, MsgID: h.MsgID,
		FragIndex: 0, FragCount: 2, ServiceID: h.ServiceID, NetworkID: h.NetworkID,
	}, []byte("bad"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Add(conflict, now); !errors.Is(err, ErrInvalidDatagram) {
		t.Errorf("conflict error = %v, want ErrInvalidDatagram", err)
	}
	if r.InFlight() != 0 {
		t.Errorf("conflicting entry not dropped")
	}
	// 零长度消息：complete=true 且 payload 为非 nil 空切片。
	h0 := testDatagramHeader()
	h0.MsgID = 99
	empty, _ := FragmentUDP(h0, nil, MaxRelayDatagramSize)
	out, done, err := r.Add(empty[0], now)
	if err != nil || !done || out == nil || len(out) != 0 {
		t.Errorf("zero-length message: out=%v done=%v err=%v", out, done, err)
	}
}
