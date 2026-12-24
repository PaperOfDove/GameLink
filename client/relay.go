package client

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/quic-go/quic-go"

	"github.com/game-link/game-link/pkg/protocol"
)

const (
	// relayBufferSize 是中继双向转发的缓冲区大小（§6.3 建议 32 KiB）。
	relayBufferSize = 32 * 1024
	// relayStreamOpenTimeout 是打开/写入中继流前导的等待上限。
	relayStreamOpenTimeout = 10 * time.Second
	// relayDialTimeout 是所有者拨号本机 127.0.0.1:local_port 的超时（§6.2 建议 5s）。
	relayDialTimeout = 5 * time.Second
	// relayPreambleReadTimeout 是等待中继流首帧前导的超时。
	relayPreambleReadTimeout = 10 * time.Second
)

// streamHelloFrame 把 STREAM_HELLO 编码为中继流首帧（类型 0xC0，载荷 ≤ 1024）。
func streamHelloFrame(sh protocol.StreamHello) (protocol.Frame, error) {
	payload, err := json.Marshal(sh)
	if err != nil {
		return protocol.Frame{}, err
	}
	if len(payload) > protocol.MaxStreamPreamblePayload {
		return protocol.Frame{}, protocol.ErrFrameTooLarge
	}
	return protocol.Frame{Type: protocol.TypeStreamHello, Payload: payload}, nil
}

// readStreamHello 读取并校验中继流首帧：必须是 STREAM_HELLO 且 JSON 合法。
func readStreamHello(r io.Reader) (protocol.StreamHello, error) {
	var sh protocol.StreamHello
	f, err := protocol.ReadFrame(r, protocol.MaxStreamPreamblePayload)
	if err != nil {
		return sh, err
	}
	if f.Type != protocol.TypeStreamHello {
		return sh, protocol.ErrMalformedFrame
	}
	if err := json.Unmarshal(f.Payload, &sh); err != nil {
		return sh, protocol.ErrMalformedFrame
	}
	return sh, nil
}

func relayCode(c protocol.RelayErrorCode) quic.StreamErrorCode {
	return quic.StreamErrorCode(c)
}

// resetRelayStream 以指定中继错误码重置流的两端（RESET_STREAM + STOP_SENDING）。
func resetRelayStream(stream *quic.Stream, code protocol.RelayErrorCode) {
	stream.CancelWrite(relayCode(code))
	stream.CancelRead(relayCode(code))
	_ = stream.Close()
}

// bridgeResult 描述一次 TCP 中继桥接结束时观察到的远端流重置信息（用于界面提示）。
type bridgeResult struct {
	ResetCode quic.StreamErrorCode
	HasReset  bool
}

// bridgeStreamTCP 在一条 QUIC 双向流与一条本地 TCP 连接之间双向转发原始字节。
//
// 语义（对应 docs/protocol.md §6.3）：
//   - 任一方读到 EOF（FIN）时，只对另一方调用 CloseWrite/Close 传播半关闭，反向继续传输；
//   - 任一方收到 *quic.StreamError（对端 RESET_STREAM/STOP_SENDING）时中止本地 TCP，
//     并把同一错误码传播回流的另一方向；
//   - 本地 TCP 读/写错误时以 RelayErrLocalConnectFailed 重置流并关闭本地连接。
//
// 返回时本地 TCP 连接与流都已关闭（或半关闭完成）。
func bridgeStreamTCP(stream *quic.Stream, tcp *net.TCPConn) bridgeResult {
	var wg sync.WaitGroup
	var resetMu sync.Mutex
	var result bridgeResult
	recordReset := func(code quic.StreamErrorCode) {
		resetMu.Lock()
		if !result.HasReset {
			result.HasReset = true
			result.ResetCode = code
		}
		resetMu.Unlock()
	}
	remoteReset := func() (quic.StreamErrorCode, bool) {
		resetMu.Lock()
		defer resetMu.Unlock()
		return result.ResetCode, result.HasReset
	}

	// 方向 A：本地 TCP → QUIC 流
	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, relayBufferSize)
		_, err := io.CopyBuffer(stream, tcp, buf)
		if err == nil {
			// 本地应用发送 FIN：向对端发送 FIN（半关闭），仍可继续接收对方数据。
			_ = stream.Close()
			return
		}
		var se *quic.StreamError
		if errors.As(err, &se) {
			// 对端重置/停止了我方写方向：中止本地 TCP，并以同一错误码停止读取对端。
			recordReset(se.ErrorCode)
			_ = tcp.Close()
			stream.CancelRead(se.ErrorCode)
			return
		}
		// 本地 TCP 读错误（连接被重置等）或流写失败：中止本地连接并重置流。
		_ = tcp.Close()
		code := relayCode(protocol.RelayErrLocalConnectFailed)
		if c, ok := remoteReset(); ok {
			code = c
		}
		stream.CancelWrite(code)
		stream.CancelRead(code)
	}()

	// 方向 B：QUIC 流 → 本地 TCP
	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, relayBufferSize)
		_, err := io.CopyBuffer(tcp, stream, buf)
		if err == nil {
			// 对端发送 FIN：传播半关闭给本地应用，仍可继续向对端发送数据。
			_ = tcp.CloseWrite()
			return
		}
		var se *quic.StreamError
		if errors.As(err, &se) {
			// 对端重置了流（如所有者离线/隧道被锁定/本地目标连接失败）：中止本地 TCP。
			recordReset(se.ErrorCode)
			_ = tcp.Close()
			return
		}
		// 写本地 TCP 失败（本地应用关闭）或传输层断开：中止本地连接，并停止读取对端。
		_ = tcp.Close()
		code := relayCode(protocol.RelayErrLocalConnectFailed)
		if c, ok := remoteReset(); ok {
			code = c
		}
		stream.CancelRead(code)
	}()
	wg.Wait()
	_ = tcp.Close()
	_ = stream.Close()
	resetMu.Lock()
	defer resetMu.Unlock()
	return result
}
