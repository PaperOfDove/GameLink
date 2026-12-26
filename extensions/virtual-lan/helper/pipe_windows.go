//go:build windows

package vlanhelper

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows named-pipe transport for the helper IPC.
//
// The pipe is byte-mode, duplex, local-only (PIPE_REJECT_REMOTE_CLIENTS) and
// created with an explicit protected DACL: NT AUTHORITY\SYSTEM and
// BUILTIN\Administrators get full access, plus exactly the interactive user
// SID recorded by "install --user-sid". No other user/group ACE is present
// (no Everyone / Authenticated Users / inherited entries).
//
// All handles use overlapped (asynchronous) I/O. This is required because the
// helper reads the next IPC frame while its writer goroutine sends responses,
// events and data on the same pipe handle; synchronous ReadFile and WriteFile
// on one handle serialise and would deadlock. Each connection keeps one
// auto-reset event for reads and one for writes (one reader and one writer
// goroutine per side); Close cancels pending I/O, waits for in-flight calls to
// release their events, then closes the handle.

// ErrListenerClosed is returned by Accept after the listener is closed.
var ErrListenerClosed = errors.New("vlanhelper: named pipe listener closed")

const (
	pipeMaxInstances = 8
	pipeBufferSize   = 64 << 10
)

// BuildPipeSecurityDescriptor builds the protected DACL for the helper pipe.
// allowedUserSID may be empty, in which case only SYSTEM and Administrators
// can open the pipe. A malformed or overly broad SID is rejected.
func BuildPipeSecurityDescriptor(allowedUserSID string) (*windows.SECURITY_DESCRIPTOR, error) {
	sddl, err := pipeSDDL(allowedUserSID)
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, fmt.Errorf("build pipe security descriptor: %w", err)
	}
	return sd, nil
}

// pipeSDDL returns the protected DACL definition: SYSTEM, Administrators and
// optionally exactly one interactive user SID. Nothing else is granted access.
func pipeSDDL(allowedUserSID string) (string, error) {
	// D:P = protected DACL (no inherited ACEs); GA = generic all / full control.
	// SY = NT AUTHORITY\SYSTEM, BA = BUILTIN\Administrators.
	sddl := "D:P(A;;GA;;;SY)(A;;GA;;;BA)"
	if allowedUserSID != "" {
		if err := ValidateSIDSyntax(allowedUserSID); err != nil {
			return "", fmt.Errorf("allowed user SID: %w", err)
		}
		if _, err := windows.StringToSid(allowedUserSID); err != nil {
			return "", fmt.Errorf("allowed user SID is not valid on this system: %w", err)
		}
		sddl += "(A;;GA;;;" + allowedUserSID + ")"
	}
	return sddl, nil
}

type namedPipeListener struct {
	pipeName string
	namePtr  *uint16
	sd       *windows.SECURITY_DESCRIPTOR
	acceptCh chan Conn

	closeCh   chan struct{}
	closeOnce sync.Once
	closed    atomicBool
	pendingMu sync.Mutex
	pending   windows.Handle
	fatalMu   sync.Mutex
	fatalErr  error
	loopDone  chan struct{}
}

// atomicBool is a tiny wrapper so the listener/connection state is race-free
// without pulling sync/atomic naming into lots of call sites.
type atomicBool struct {
	mu sync.Mutex
	v  bool
}

func (b *atomicBool) Load() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.v
}

func (b *atomicBool) Store(v bool) {
	b.mu.Lock()
	b.v = v
	b.mu.Unlock()
}

// NewNamedPipeListener creates a listener for pipeName (e.g.
// \\.\pipe\GameLinkVlanHelper) with the restricted DACL.
func NewNamedPipeListener(pipeName, allowedUserSID string) (Listener, error) {
	if !strings.HasPrefix(pipeName, `\\.\pipe\`) || len(pipeName) > 256 {
		return nil, fmt.Errorf("invalid local pipe name %q", pipeName)
	}
	namePtr, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return nil, err
	}
	sd, err := BuildPipeSecurityDescriptor(allowedUserSID)
	if err != nil {
		return nil, err
	}
	l := &namedPipeListener{
		pipeName: pipeName,
		namePtr:  namePtr,
		sd:       sd,
		acceptCh: make(chan Conn, pipeMaxInstances),
		closeCh:  make(chan struct{}),
		loopDone: make(chan struct{}),
	}
	go l.acceptLoop()
	return l, nil
}

func (l *namedPipeListener) createInstance() (windows.Handle, error) {
	sa := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: l.sd,
	}
	mode := uint32(windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE | windows.PIPE_WAIT | windows.PIPE_REJECT_REMOTE_CLIENTS)
	// FILE_FLAG_OVERLAPPED is an open-mode flag for CreateNamedPipe.
	return windows.CreateNamedPipe(l.namePtr, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED, mode, pipeMaxInstances, pipeBufferSize, pipeBufferSize, 0, &sa)
}

func (l *namedPipeListener) shutdown(err error) {
	l.closeOnce.Do(func() {
		if err != nil {
			l.fatalMu.Lock()
			l.fatalErr = err
			l.fatalMu.Unlock()
		}
		l.closed.Store(true)
		close(l.closeCh)
		l.pendingMu.Lock()
		h := l.pending
		l.pending = 0
		l.pendingMu.Unlock()
		if h != 0 {
			// Cancel the pending overlapped ConnectNamedPipe; acceptLoop owns
			// the handle and its event and closes both once cancelled.
			_ = windows.CancelIoEx(h, nil)
		}
	})
}

func (l *namedPipeListener) acceptLoop() {
	defer close(l.loopDone)
	for {
		if l.closed.Load() {
			return
		}
		h, err := l.createInstance()
		if err != nil {
			if l.closed.Load() {
				return
			}
			l.shutdown(fmt.Errorf("create named pipe instance: %w", err))
			return
		}
		// Initiate the overlapped ConnectNamedPipe while holding pendingMu so
		// Close either observes an already-pending handle to cancel, or runs
		// first and makes this loop observe closed before it issues the call.
		ev, everr := windows.CreateEvent(nil, 0, 0, nil)
		if everr != nil {
			_ = windows.CloseHandle(h)
			if l.closed.Load() {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		ov := windows.Overlapped{HEvent: ev}
		l.pendingMu.Lock()
		if l.closed.Load() {
			l.pendingMu.Unlock()
			_ = windows.CloseHandle(ev)
			_ = windows.CloseHandle(h)
			return
		}
		l.pending = h
		err = windows.ConnectNamedPipe(h, &ov)
		l.pendingMu.Unlock()
		switch {
		case err == nil || errors.Is(err, windows.ERROR_PIPE_CONNECTED):
			err = nil
		case errors.Is(err, windows.ERROR_IO_PENDING):
			var n uint32
			err = windows.GetOverlappedResult(h, &ov, &n, true)
		}
		_ = windows.CloseHandle(ev)
		l.pendingMu.Lock()
		if l.pending == h {
			l.pending = 0
		}
		l.pendingMu.Unlock()
		if err != nil {
			_ = windows.CloseHandle(h)
			if l.closed.Load() || errors.Is(err, windows.ERROR_OPERATION_ABORTED) || errors.Is(err, windows.ERROR_INVALID_HANDLE) {
				return
			}
			// Transient accept error: back off briefly rather than spin.
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if l.closed.Load() {
			_ = windows.CloseHandle(h)
			return
		}
		c, cerr := newPipeConn(h)
		if cerr != nil {
			_ = windows.CloseHandle(h)
			continue
		}
		select {
		case l.acceptCh <- c:
		case <-l.closeCh:
			_ = c.Close()
			return
		}
	}
}

func (l *namedPipeListener) Accept() (Conn, error) {
	select {
	case c := <-l.acceptCh:
		return c, nil
	case <-l.closeCh:
		l.fatalMu.Lock()
		err := l.fatalErr
		l.fatalMu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, ErrListenerClosed
	}
}

func (l *namedPipeListener) Close() error {
	l.shutdown(nil)
	return nil
}

// pipeConn wraps one connected named-pipe instance as an overlapped byte
// stream. One reader and one writer may be active concurrently.
type pipeConn struct {
	h          windows.Handle
	readEvent  windows.Handle
	writeEvent windows.Handle
	readMu     sync.Mutex
	writeMu    sync.Mutex

	stateMu   sync.Mutex
	closed    bool
	activeOps int
	idle      *sync.Cond
	closeErr  error
}

func newPipeConn(h windows.Handle) (*pipeConn, error) {
	re, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("create pipe read event: %w", err)
	}
	we, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(re)
		return nil, fmt.Errorf("create pipe write event: %w", err)
	}
	c := &pipeConn{h: h, readEvent: re, writeEvent: we}
	c.idle = sync.NewCond(&c.stateMu)
	return c, nil
}

// issueRead registers an in-flight overlapped read and starts it while holding
// stateMu. This serialises initiation against Close: once Close marks the
// connection closed no new I/O can be issued, and any I/O issued earlier is
// pending when Close calls CancelIoEx.
func (c *pipeConn) issueRead(p []byte, ov *windows.Overlapped, n *uint32) (bool, error) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if c.closed {
		return false, nil
	}
	c.activeOps++
	err := windows.ReadFile(c.h, p, n, ov)
	return true, err
}

func (c *pipeConn) issueWrite(p []byte, ov *windows.Overlapped, n *uint32) (bool, error) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if c.closed {
		return false, nil
	}
	c.activeOps++
	err := windows.WriteFile(c.h, p, n, ov)
	return true, err
}

func (c *pipeConn) endOp() {
	c.stateMu.Lock()
	c.activeOps--
	if c.activeOps == 0 {
		c.idle.Broadcast()
	}
	c.stateMu.Unlock()
}

func mapPipeReadErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, windows.ERROR_BROKEN_PIPE),
		errors.Is(err, windows.ERROR_PIPE_NOT_CONNECTED),
		errors.Is(err, windows.ERROR_NO_DATA),
		errors.Is(err, windows.ERROR_HANDLE_EOF),
		errors.Is(err, windows.ERROR_OPERATION_ABORTED),
		errors.Is(err, windows.ERROR_INVALID_HANDLE):
		return io.EOF
	default:
		return err
	}
}

// Read performs one overlapped ReadFile. It returns io.EOF when the peer
// closes the pipe or this side is closed.
func (c *pipeConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.readMu.Lock()
	defer c.readMu.Unlock()
	var ov windows.Overlapped
	ov.HEvent = c.readEvent
	var n uint32
	issued, err := c.issueRead(p, &ov, &n)
	if !issued {
		return 0, io.EOF
	}
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		err = windows.GetOverlappedResult(c.h, &ov, &n, true)
	}
	c.endOp()
	if err != nil {
		if mapped := mapPipeReadErr(err); mapped == io.EOF {
			return int(n), io.EOF
		}
		return int(n), err
	}
	return int(n), nil
}

// Write performs overlapped WriteFile calls until the complete frame is sent.
func (c *pipeConn) Write(p []byte) (int, error) {
	total := 0
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	for len(p) > 0 {
		var ov windows.Overlapped
		ov.HEvent = c.writeEvent
		var n uint32
		issued, err := c.issueWrite(p, &ov, &n)
		if !issued {
			return total, io.ErrClosedPipe
		}
		if errors.Is(err, windows.ERROR_IO_PENDING) {
			err = windows.GetOverlappedResult(c.h, &ov, &n, true)
		}
		c.endOp()
		total += int(n)
		if err != nil {
			if errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_BROKEN_PIPE) ||
				errors.Is(err, windows.ERROR_PIPE_NOT_CONNECTED) || errors.Is(err, windows.ERROR_OPERATION_ABORTED) ||
				errors.Is(err, windows.ERROR_INVALID_HANDLE) {
				return total, io.ErrClosedPipe
			}
			return total, err
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
		p = p[n:]
	}
	return total, nil
}

// Close cancels any pending overlapped I/O, waits for active calls to leave,
// then closes the completion events and the pipe handle. Idempotent.
func (c *pipeConn) Close() error {
	c.stateMu.Lock()
	if c.closed {
		c.stateMu.Unlock()
		return nil
	}
	c.closed = true
	c.stateMu.Unlock()
	// Make already-issued overlapped calls complete promptly; calls that start
	// after this point observe closed in beginOp and never touch the handle.
	_ = windows.CancelIoEx(c.h, nil)
	c.stateMu.Lock()
	for c.activeOps > 0 {
		c.idle.Wait()
	}
	c.stateMu.Unlock()
	_ = windows.CloseHandle(c.readEvent)
	_ = windows.CloseHandle(c.writeEvent)
	c.closeErr = windows.CloseHandle(c.h)
	return c.closeErr
}
