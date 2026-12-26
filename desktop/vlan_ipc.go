package main

// vlan_ipc.go：桌面后端 ↔ GameLinkVlanHelper 的受限命名管道 IPC 客户端（协议编解码使用 pkg/protocol 共享实现）。
// 平台无关：运行时通过 helperRuntime.Dial 提供字节流（Windows 真实命名管道；测试使用内存管道 + fake helper）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/game-link/game-link/pkg/protocol"
)

const helperIPCDataQueue = 64

type helperIPC struct {
	rwc      io.ReadWriteCloser
	writeMu  sync.Mutex
	dataCh   chan []byte
	stopData chan struct{}
	closed   chan struct{}

	closeOnce  sync.Once
	userClosed atomic.Bool
	termErrMu  sync.Mutex
	termErr    error

	pendingMu sync.Mutex
	pending   map[uint64]chan *protocol.IPCResponse
	nextID    atomic.Uint64

	ackCh   chan *protocol.IPCHelloAck
	ackOnce sync.Once
	helloOK atomic.Bool
	onEvent func(protocol.IPCEvent)
	onData  func([]byte)
	onClose func(error)
	lastErr atomic.Value // string
}

// newHelperIPC 在已连接的字节流上启动读循环与数据写协程；尚未握手（需先调用 Hello）。
func newHelperIPC(rwc io.ReadWriteCloser, onEvent func(protocol.IPCEvent), onData func([]byte), onClose func(error)) *helperIPC {
	c := &helperIPC{
		rwc:      rwc,
		dataCh:   make(chan []byte, helperIPCDataQueue),
		stopData: make(chan struct{}),
		closed:   make(chan struct{}),
		pending:  make(map[uint64]chan *protocol.IPCResponse),
		ackCh:    make(chan *protocol.IPCHelloAck, 1),
		onEvent:  onEvent,
		onData:   onData,
		onClose:  onClose,
	}
	go c.readLoop()
	go c.dataLoop()
	return c
}

func (c *helperIPC) setError(err error) {
	if err != nil {
		c.termErrMu.Lock()
		c.termErr = err
		c.termErrMu.Unlock()
		c.lastErr.Store(err.Error())
	}
}

func (c *helperIPC) terminate(err error, notify bool) {
	c.closeOnce.Do(func() {
		c.setError(err)
		close(c.closed)
		_ = c.rwc.Close()
		if notify && c.onClose != nil {
			msg := c.closeError()
			go c.onClose(msg)
		}
	})
}

func (c *helperIPC) Close() {
	c.userClosed.Store(true)
	c.terminate(nil, false)
}

func (c *helperIPC) closeError() error {
	c.termErrMu.Lock()
	defer c.termErrMu.Unlock()
	if c.termErr != nil {
		return c.termErr
	}
	if c.userClosed.Load() {
		return errors.New("与虚拟局域网服务的连接已关闭")
	}
	return errors.New("与虚拟局域网服务的连接已断开")
}

func (c *helperIPC) writeFrame(t protocol.IPCFrameType, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := protocol.WriteIPCFrame(c.rwc, t, payload); err != nil {
		return fmt.Errorf("写入虚拟局域网服务失败：%v", err)
	}
	return nil
}

func (c *helperIPC) dataLoop() {
	defer close(c.stopData)
	for {
		select {
		case <-c.closed:
			return
		case pkt := <-c.dataCh:
			if err := c.writeFrame(protocol.IPCFrameData, pkt); err != nil {
				c.terminate(err, true)
				return
			}
		}
	}
}

func (c *helperIPC) readLoop() {
	for {
		frame, err := protocol.ReadIPCFrame(c.rwc)
		if err != nil {
			if c.userClosed.Load() {
				c.terminate(nil, false)
			} else {
				c.terminate(fmt.Errorf("与虚拟局域网服务的连接已断开：%v", err), true)
			}
			return
		}
		switch frame.Type {
		case protocol.IPCFrameHelloAck:
			if c.helloOK.Load() {
				c.terminate(errors.New("虚拟局域网服务协议错误：重复的握手应答"), true)
				return
			}
			ack, perr := protocol.ParseIPCHelloAck(frame.Payload)
			if perr != nil {
				c.terminate(fmt.Errorf("虚拟局域网服务握手应答非法：%v", perr), true)
				return
			}
			c.helloOK.Store(true)
			c.ackOnce.Do(func() { c.ackCh <- ack })
		case protocol.IPCFrameResponse:
			if !c.helloOK.Load() {
				c.terminate(errors.New("虚拟局域网服务协议错误：握手完成前收到响应"), true)
				return
			}
			resp, perr := protocol.ParseIPCResponse(frame.Payload)
			if perr != nil {
				c.terminate(fmt.Errorf("虚拟局域网服务响应非法：%v", perr), true)
				return
			}
			c.pendingMu.Lock()
			ch := c.pending[resp.ID]
			delete(c.pending, resp.ID)
			c.pendingMu.Unlock()
			if ch != nil {
				select {
				case ch <- resp:
				default:
				}
			}
		case protocol.IPCFrameEvent:
			if !c.helloOK.Load() {
				c.terminate(errors.New("虚拟局域网服务协议错误：握手完成前收到事件"), true)
				return
			}
			ev, perr := protocol.ParseIPCEvent(frame.Payload)
			if perr != nil {
				c.terminate(fmt.Errorf("虚拟局域网服务事件非法：%v", perr), true)
				return
			}
			if c.onEvent != nil {
				c.onEvent(*ev)
			}
		case protocol.IPCFrameData:
			if !c.helloOK.Load() {
				c.terminate(errors.New("虚拟局域网服务协议错误：握手完成前收到数据"), true)
				return
			}
			if c.onData != nil {
				c.onData(frame.Payload)
			}
		default:
			c.terminate(fmt.Errorf("虚拟局域网服务协议错误：意外的帧类型 %s", frame.Type), true)
			return
		}
	}
}

// Hello 发送握手首帧并等待 HELLO_ACK（受 ctx 超时约束；失败会关闭连接）。
func (c *helperIPC) Hello(ctx context.Context, clientVersion string) (protocol.IPCHelloAck, error) {
	var ack protocol.IPCHelloAck
	payload, err := json.Marshal(protocol.IPCHello{
		Version:       protocol.VLANIPCVersion,
		ClientVersion: clientVersion,
		ClientPID:     uint32(os.Getpid()),
	})
	if err != nil {
		c.terminate(err, false)
		return ack, err
	}
	hello := &protocol.IPCHello{Version: protocol.VLANIPCVersion, ClientVersion: clientVersion, ClientPID: uint32(os.Getpid())}
	if err := hello.Validate(); err != nil {
		c.terminate(err, false)
		return ack, fmt.Errorf("客户端版本信息非法：%v", err)
	}
	if err := c.writeFrame(protocol.IPCFrameHello, payload); err != nil {
		c.terminate(err, false)
		return ack, err
	}
	select {
	case got := <-c.ackCh:
		return *got, nil
	case <-ctx.Done():
		c.terminate(fmt.Errorf("虚拟局域网服务握手超时：%v", ctx.Err()), false)
		return ack, errors.New("虚拟局域网服务握手超时（请确认服务已启动且当前用户已获授权）")
	case <-c.closed:
		return ack, c.closeError()
	}
}

// Call 发送控制请求并等待同一 ID 的响应，返回校验后的 IPCStatus 或 *protocol.IPCError。
func (c *helperIPC) Call(ctx context.Context, op string, cfg *protocol.IPCLeaseConfig, opts *protocol.IPCOptions) (protocol.IPCStatus, error) {
	var st protocol.IPCStatus
	id := c.nextID.Add(1)
	req := protocol.IPCRequest{ID: id, Op: op, Config: cfg, Options: opts}
	if err := req.Validate(); err != nil {
		return st, err
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return st, err
	}
	ch := make(chan *protocol.IPCResponse, 1)
	c.pendingMu.Lock()
	c.pending[id] = ch
	c.pendingMu.Unlock()
	removePending := func() {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
	}
	if err := c.writeFrame(protocol.IPCFrameRequest, payload); err != nil {
		removePending()
		return st, err
	}
	select {
	case resp := <-ch:
		st, derr := resp.DecodeStatus()
		if derr != nil {
			var ipcErr *protocol.IPCError
			if errors.As(derr, &ipcErr) {
				return st, fmt.Errorf("%s", ipcErr.Error())
			}
			return st, fmt.Errorf("虚拟局域网服务响应非法：%v", derr)
		}
		return st, nil
	case <-ctx.Done():
		removePending()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return st, errors.New("虚拟局域网服务响应超时")
		}
		return st, errors.New("已取消虚拟局域网操作")
	case <-c.closed:
		removePending()
		return st, c.closeError()
	}
}

// SendData 把完整 IPv4 包非阻塞地排入 IPC 数据发送队列（队列满/已关闭时丢弃并返回 false）。
func (c *helperIPC) SendData(packet []byte) bool {
	select {
	case <-c.closed:
		return false
	default:
	}
	cp := append([]byte(nil), packet...)
	select {
	case c.dataCh <- cp:
		return true
	default:
		return false
	}
}

// Ping 在给定超时内探活（status/ping 任意时刻可用）。
func (c *helperIPC) Ping(ctx context.Context) (protocol.IPCStatus, error) {
	return c.Call(ctx, protocol.IPCOpPing, nil, nil)
}

func helperOpTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}
