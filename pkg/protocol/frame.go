package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
)

// 帧格式（网络字节序）：
//
//	偏移 0: type    uint8  消息类型（见 types.go）
//	偏移 1: flags   uint8  保留，必须为 0
//	偏移 2: reserved uint16 保留，必须为 0
//	偏移 3:
//	偏移 4: length  uint32 载荷字节数（不含 8 字节帧头）
//	偏移 8: payload [length]byte  控制帧为 UTF-8 JSON；TCP 中继流仅首个帧为 JSON 前导
//
// 不同上下文的最大载荷：
//   - 认证前（HELLO/HOST_AUTH/MEMBER_JOIN/MEMBER_RESUME/PING 及其响应）：MaxPreAuthPayload（4096）
//   - 认证后控制流：服务端通告的 limits.max_control_payload（默认 131072，硬上限 MaxControlPayload = 1048576）
//   - 中继流前导帧：MaxStreamPreamblePayload（1024）
const FrameHeaderSize = 8

// 最大载荷（不含 8 字节帧头）。
const (
	// MaxControlPayload 是认证后控制帧载荷的协议硬上限（1 MiB）。
	// gamelink/2 的网络快照含成员昵称/设备名/多所有者隧道，硬上限提升到 1 MiB 以覆盖协议硬上限内的
	// 最坏 JSON 转义体积；默认通告值仍为 DefaultLimits().MaxControlPayload（131072 = 128 KiB）。
	MaxControlPayload        = 1 << 20 // 1048576，硬上限
	MaxPreAuthPayload        = 4 << 10 // 4096（未变）
	MaxStreamPreamblePayload = 1 << 10 // 1024（未变）
)

var (
	// ErrMalformedFrame 表示帧头保留位/标志位非零或帧被截断。
	ErrMalformedFrame = errors.New("protocol: malformed frame")
	// ErrFrameTooLarge 表示载荷长度超过当前上下文允许的最大值。
	ErrFrameTooLarge = errors.New("protocol: frame too large")
)

// Frame 是一帧的解析结果。Payload 为原始字节；调用方按类型解析 JSON。
type Frame struct {
	Type    MessageType
	Flags   uint8
	Payload []byte
}

// ReadFrame 从 r 读取一帧，最多允许 maxPayload 字节载荷。
// maxPayload <= 0 或超过硬上限时按 MaxControlPayload 处理（调用方应显式传入上下文限制）。
// 遇到超限长度时立即返回 ErrFrameTooLarge，不会分配超限内存。
// 流干净结束返回 io.EOF；帧中途截断返回 io.ErrUnexpectedEOF / ErrMalformedFrame。
func ReadFrame(r io.Reader, maxPayload int) (Frame, error) {
	if maxPayload <= 0 || maxPayload > MaxControlPayload {
		maxPayload = MaxControlPayload
	}
	var hdr [FrameHeaderSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Frame{}, err
	}
	if hdr[1] != 0 || hdr[2] != 0 || hdr[3] != 0 {
		return Frame{}, fmt.Errorf("%w: flags/reserved bytes must be zero", ErrMalformedFrame)
	}
	n := binary.BigEndian.Uint32(hdr[4:8])
	if uint64(n) > uint64(maxPayload) {
		return Frame{}, fmt.Errorf("%w: payload %d exceeds limit %d", ErrFrameTooLarge, n, maxPayload)
	}
	payload := make([]byte, int(n))
	if _, err := io.ReadFull(r, payload); err != nil {
		if errors.Is(err, io.EOF) {
			return Frame{}, io.ErrUnexpectedEOF
		}
		return Frame{}, err
	}
	return Frame{Type: MessageType(hdr[0]), Payload: payload}, nil
}

// EncodeFrame 校验并序列化一帧（flags 必须为 0，载荷不超过 MaxControlPayload）。
func EncodeFrame(f Frame) ([]byte, error) {
	if f.Flags != 0 {
		return nil, fmt.Errorf("%w: flags must be zero", ErrMalformedFrame)
	}
	if len(f.Payload) > MaxControlPayload {
		return nil, fmt.Errorf("%w: payload %d exceeds limit %d", ErrFrameTooLarge, len(f.Payload), MaxControlPayload)
	}
	out := make([]byte, FrameHeaderSize+len(f.Payload))
	out[0] = byte(f.Type)
	out[1] = 0
	out[2] = 0
	out[3] = 0
	binary.BigEndian.PutUint32(out[4:8], uint32(len(f.Payload)))
	copy(out[FrameHeaderSize:], f.Payload)
	return out, nil
}

// WriteFrame 将一帧完整写入 w（处理短写）。并发写同一流时必须由调用方串行化，
// 或使用 FrameWriter。
func WriteFrame(w io.Writer, f Frame) error {
	b, err := EncodeFrame(f)
	if err != nil {
		return err
	}
	for len(b) > 0 {
		n, err := w.Write(b)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

// FrameWriter 为同一流上的并发帧写入提供互斥保护（例如控制流同时发送响应与事件）。
type FrameWriter struct {
	mu sync.Mutex
	w  io.Writer
}

// NewFrameWriter 包装 w 为并发安全的帧写入器。
func NewFrameWriter(w io.Writer) *FrameWriter {
	return &FrameWriter{w: w}
}

// WriteFrame 串行地写入一帧。
func (fw *FrameWriter) WriteFrame(f Frame) error {
	fw.mu.Lock()
	defer fw.mu.Unlock()
	return WriteFrame(fw.w, f)
}
