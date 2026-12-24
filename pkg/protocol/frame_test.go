package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

func TestFrameWireLayout(t *testing.T) {
	f := Frame{Type: TypeHello, Payload: []byte(`{}`)}
	raw, err := EncodeFrame(f)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02, '{', '}'}
	if !bytes.Equal(raw, want) {
		t.Fatalf("encoded frame = % x, want % x", raw, want)
	}
	// 长度字段为网络字节序 uint32。
	big := Frame{Type: TypeTunnelCreate, Payload: make([]byte, 300)}
	raw, _ = EncodeFrame(big)
	if got := binary.BigEndian.Uint32(raw[4:8]); got != 300 {
		t.Fatalf("length field = %d, want 300", got)
	}
}

func TestFrameRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		typ     MessageType
		payload []byte
		max     int
	}{
		{TypeHello, []byte(`{"id":1}`), MaxPreAuthPayload},
		{TypeNetworkCreate, bytes.Repeat([]byte("a"), 100), MaxControlPayload},
		{TypePing, []byte{}, MaxPreAuthPayload},
		{TypeNetworkCreate, bytes.Repeat([]byte("z"), MaxControlPayload), MaxControlPayload},
	} {
		raw, err := EncodeFrame(Frame{Type: tc.typ, Payload: tc.payload})
		if err != nil {
			t.Fatalf("EncodeFrame: %v", err)
		}
		got, err := ReadFrame(bytes.NewReader(raw), tc.max)
		if err != nil {
			t.Fatalf("ReadFrame: %v", err)
		}
		if got.Type != tc.typ || got.Flags != 0 || !bytes.Equal(got.Payload, tc.payload) {
			t.Fatalf("round trip mismatch for %s (payload len %d)", tc.typ, len(tc.payload))
		}
	}
}

func TestReadFrameTooLarge(t *testing.T) {
	// 声称 5000 字节但上下文限制为 4096：必须在分配/读取前拒绝。
	raw := []byte{0x01, 0, 0, 0, 0, 0, 0x13, 0x88} // 5000
	_, err := ReadFrame(bytes.NewReader(raw), MaxPreAuthPayload)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("error = %v, want ErrFrameTooLarge", err)
	}
	// 超过协议硬上限（1 MiB）：即使 maxPayload 传得更大也按硬上限拒绝。
	huge := []byte{0x05, 0, 0, 0, 0, 0x10, 0x00, 0x01} // 1048577 = MaxControlPayload+1
	_, err = ReadFrame(bytes.NewReader(huge), 1<<30)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("error = %v, want ErrFrameTooLarge", err)
	}
	if _, err := EncodeFrame(Frame{Type: TypeNetworkCreate, Payload: make([]byte, MaxControlPayload+1)}); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("EncodeFrame oversize error = %v, want ErrFrameTooLarge", err)
	}
}

func TestReadFrameMalformed(t *testing.T) {
	cases := [][]byte{
		{0x01, 0x01, 0, 0, 0, 0, 0, 0}, // flags 非零
		{0x01, 0, 0x01, 0, 0, 0, 0, 0}, // reserved 非零
		{0x01, 0, 0, 0x01, 0, 0, 0, 0},
	}
	for i, raw := range cases {
		if _, err := ReadFrame(bytes.NewReader(raw), MaxControlPayload); !errors.Is(err, ErrMalformedFrame) {
			t.Errorf("case %d: error = %v, want ErrMalformedFrame", i, err)
		}
	}
	if _, err := EncodeFrame(Frame{Type: TypeHello, Flags: 1}); !errors.Is(err, ErrMalformedFrame) {
		t.Errorf("EncodeFrame flags error = %v", err)
	}
}

func TestReadFrameTruncatedAndEOF(t *testing.T) {
	// 干净 EOF（无任何字节）。
	if _, err := ReadFrame(bytes.NewReader(nil), MaxControlPayload); !errors.Is(err, io.EOF) {
		t.Errorf("empty reader error = %v, want io.EOF", err)
	}
	// 头部截断。
	if _, err := ReadFrame(bytes.NewReader([]byte{0x01, 0, 0}), MaxControlPayload); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("short header error = %v, want io.ErrUnexpectedEOF", err)
	}
	// 载荷截断。
	raw, _ := EncodeFrame(Frame{Type: TypeHello, Payload: []byte(`{"id":1}`)})
	if _, err := ReadFrame(bytes.NewReader(raw[:len(raw)-1]), MaxControlPayload); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("short payload error = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestFrameWriterConcurrent(t *testing.T) {
	var buf bytes.Buffer
	fw := NewFrameWriter(&buf)
	const writers = 16
	const perWriter = 25
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				payload := []byte(strings.Repeat(string(rune('a'+w)), i+1))
				if err := fw.WriteFrame(Frame{Type: TypeNetworkCreate, Payload: payload}); err != nil {
					t.Errorf("write: %v", err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	r := bytes.NewReader(buf.Bytes())
	counts := map[byte]int{}
	total := 0
	for {
		f, err := ReadFrame(r, MaxControlPayload)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if len(f.Payload) == 0 {
			t.Fatalf("empty payload")
		}
		b := f.Payload[0]
		counts[b]++
		total++
	}
	if total != writers*perWriter {
		t.Fatalf("read %d frames, want %d", total, writers*perWriter)
	}
	for b, n := range counts {
		if n != perWriter {
			t.Fatalf("writer %q frames = %d, want %d", b, n, perWriter)
		}
	}
}
