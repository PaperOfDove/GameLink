//go:build windows

package vlanhelper

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/game-link/game-link/pkg/protocol"
	"golang.org/x/sys/windows"
)

// Wintun 0.14.1 integration (official signed DLL distributed alongside the
// helper; see third_party/THIRD_PARTY_NOTICES.txt). Only the documented public
// API from wintun.h is used, resolved dynamically from the DLL beside the
// executable so no cgo/import library is needed.
//
// The adapter is a pure L3 IPv4 TUN named "GameLink VLAN" with a fixed GUID so
// NLA generates a deterministic network profile across restarts.

const (
	wintunSessionCapacity = 0x400000 // 4 MiB ring (power of two, within Wintun limits)
	wintunTunnelType      = "GameLinkVLAN"
	maxWintunPacketBytes  = 0xFFFF
)

// wintunAdapterGUID is a fixed, locally generated GUID (never random per
// launch) used as RequestedGUID for deterministic NLA generation.
var wintunAdapterGUID = windows.GUID{
	Data1: 0x67616d65, // "game"
	Data2: 0x4c69,     // "Li"
	Data3: 0x6e6b,     // "nk"
	Data4: [8]byte{0x56, 0x4c, 0x41, 0x4e, 0x30, 0x32, 0x35, 0x01},
}

type wintunLibrary struct {
	dll *windows.DLL

	createAdapter        *windows.Proc
	openAdapter          *windows.Proc
	closeAdapter         *windows.Proc
	startSession         *windows.Proc
	endSession           *windows.Proc
	getReadWaitEvent     *windows.Proc
	receivePacket        *windows.Proc
	releaseReceivePacket *windows.Proc
	allocateSendPacket   *windows.Proc
	sendPacket           *windows.Proc
	runningDriverVersion *windows.Proc
}

func loadWintunLibrary(dllPath string) (*wintunLibrary, error) {
	if !filepath.IsAbs(dllPath) {
		return nil, fmt.Errorf("wintun.dll path must be absolute: %q", dllPath)
	}
	dll, err := windows.LoadDLL(dllPath)
	if err != nil {
		return nil, fmt.Errorf("load official wintun.dll: %w", err)
	}
	lib := &wintunLibrary{dll: dll}
	procs := []struct {
		name string
		dst  **windows.Proc
	}{
		{"WintunCreateAdapter", &lib.createAdapter},
		{"WintunOpenAdapter", &lib.openAdapter},
		{"WintunCloseAdapter", &lib.closeAdapter},
		{"WintunStartSession", &lib.startSession},
		{"WintunEndSession", &lib.endSession},
		{"WintunGetReadWaitEvent", &lib.getReadWaitEvent},
		{"WintunReceivePacket", &lib.receivePacket},
		{"WintunReleaseReceivePacket", &lib.releaseReceivePacket},
		{"WintunAllocateSendPacket", &lib.allocateSendPacket},
		{"WintunSendPacket", &lib.sendPacket},
		{"WintunGetRunningDriverVersion", &lib.runningDriverVersion},
	}
	for _, entry := range procs {
		proc, err := dll.FindProc(entry.name)
		if err != nil {
			_ = dll.Release()
			return nil, fmt.Errorf("wintun.dll is missing %s (unexpected Wintun version): %w", entry.name, err)
		}
		*entry.dst = proc
	}
	return lib, nil
}

// wintunProvider lazily loads the DLL and opens/creates the dedicated adapter.
type wintunProvider struct {
	dllPath string
	mu      sync.Mutex
	lib     *wintunLibrary
}

func newWintunProvider(dllPath string) *wintunProvider {
	return &wintunProvider{dllPath: dllPath}
}

func (p *wintunProvider) load() (*wintunLibrary, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lib != nil {
		return p.lib, nil
	}
	lib, err := loadWintunLibrary(p.dllPath)
	if err != nil {
		return nil, err
	}
	p.lib = lib
	return lib, nil
}

func wintunUTF16(s string) (*uint16, error) {
	return windows.UTF16PtrFromString(s)
}

func win32CallErr(err error) error {
	if err == nil {
		return errors.New("unknown Win32 error")
	}
	if errno, ok := err.(syscall.Errno); ok && errno == 0 {
		return errors.New("unknown Win32 error")
	}
	return err
}

// Open creates the Wintun adapter (falling back to opening an existing adapter
// with the same name if one survived an unclean shutdown) and starts a session.
func (p *wintunProvider) Open(alias string) (TUN, error) {
	lib, err := p.load()
	if err != nil {
		return nil, err
	}
	namePtr, err := wintunUTF16(alias)
	if err != nil {
		return nil, err
	}
	tunnelPtr, err := wintunUTF16(wintunTunnelType)
	if err != nil {
		return nil, err
	}
	adapter, _, callErr := lib.createAdapter.Call(
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(unsafe.Pointer(tunnelPtr)),
		uintptr(unsafe.Pointer(&wintunAdapterGUID)),
	)
	created := adapter != 0
	if adapter == 0 {
		adapter, _, callErr = lib.openAdapter.Call(uintptr(unsafe.Pointer(namePtr)))
		if adapter == 0 {
			return nil, fmt.Errorf("WintunCreateAdapter/WintunOpenAdapter(%q): %w", alias, win32CallErr(callErr))
		}
	}
	session, _, callErr := lib.startSession.Call(adapter, uintptr(wintunSessionCapacity))
	if session == 0 {
		lib.closeAdapter.Call(adapter)
		return nil, fmt.Errorf("WintunStartSession(%q): %w", alias, win32CallErr(callErr))
	}
	return &wintunTUN{lib: lib, adapter: adapter, session: session, created: created}, nil
}

// CleanupOrphans opens/closes a stale adapter (if any) to release it. Actual
// device removal is done by the adapter remover (Remove-NetAdapter) through
// Engine.CleanupOrphans; a missing DLL is not fatal for orphan cleanup.
func (p *wintunProvider) CleanupOrphans(ctx context.Context) error {
	_ = ctx
	lib, err := p.load()
	if err != nil {
		return nil
	}
	namePtr, err := wintunUTF16(protocol.VLANAdapterName)
	if err != nil {
		return err
	}
	adapter, _, _ := lib.openAdapter.Call(uintptr(unsafe.Pointer(namePtr)))
	if adapter != 0 {
		lib.closeAdapter.Call(adapter)
	}
	return nil
}

// wintunTUN implements TUN over a Wintun session.
//
// Concurrency: sessionMu serialises session API calls against Close. The read
// path waits for packets with a short bounded timeout while holding the read
// lock, so Close (write lock) can always complete within the timeout, end the
// session, remove a created adapter and release the handle without any
// use-after-free of the session pointer.
type wintunTUN struct {
	lib     *wintunLibrary
	adapter uintptr
	session uintptr
	created bool

	sessionMu sync.RWMutex
	closed    atomic.Bool
	closeOnce sync.Once
	closeErr  error
}

func (t *wintunTUN) ReadPacket() ([]byte, error) {
	for {
		t.sessionMu.RLock()
		if t.closed.Load() {
			t.sessionMu.RUnlock()
			return nil, errors.New("wintun session closed")
		}
		var size uint32
		pktPtr, _, callErr := t.lib.receivePacket.Call(t.session, uintptr(unsafe.Pointer(&size)))
		if pktPtr != 0 {
			n := int(size)
			if n > maxWintunPacketBytes {
				n = maxWintunPacketBytes
			}
			pkt := make([]byte, n)
			if n > 0 {
				// pktPtr is memory owned by the Wintun ring (not Go heap) and
				// is released immediately below. unsafe.Add keeps go vet's
				// unsafeptr check satisfied while constructing the slice header.
				copy(pkt, unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(nil), pktPtr)), n))
			}
			t.lib.releaseReceivePacket.Call(t.session, pktPtr)
			t.sessionMu.RUnlock()
			return pkt, nil
		}
		if errors.Is(callErr, windows.ERROR_NO_MORE_ITEMS) {
			ev, _, evErr := t.lib.getReadWaitEvent.Call(t.session)
			if ev == 0 {
				t.sessionMu.RUnlock()
				return nil, fmt.Errorf("WintunGetReadWaitEvent: %w", win32CallErr(evErr))
			}
			// Bounded wait: wake immediately on adapter traffic, otherwise
			// re-check closed so Close can acquire the write lock promptly.
			_, _ = windows.WaitForSingleObject(windows.Handle(ev), 200)
			t.sessionMu.RUnlock()
			continue
		}
		t.sessionMu.RUnlock()
		if t.closed.Load() || errors.Is(callErr, windows.ERROR_HANDLE_EOF) {
			return nil, errors.New("wintun adapter terminating")
		}
		return nil, fmt.Errorf("WintunReceivePacket: %w", win32CallErr(callErr))
	}
}

func (t *wintunTUN) WritePacket(pkt []byte) error {
	if len(pkt) == 0 || len(pkt) > maxWintunPacketBytes {
		return fmt.Errorf("wintun: invalid packet length %d", len(pkt))
	}
	t.sessionMu.RLock()
	defer t.sessionMu.RUnlock()
	if t.closed.Load() {
		return errors.New("wintun session closed")
	}
	// Keep the slice alive across the two calls that use the ring pointer.
	dstPtr, _, callErr := t.lib.allocateSendPacket.Call(t.session, uintptr(len(pkt)))
	if dstPtr == 0 {
		if errors.Is(callErr, windows.ERROR_BUFFER_OVERFLOW) {
			return ErrTUNQueueFull
		}
		if errors.Is(callErr, windows.ERROR_HANDLE_EOF) {
			return errors.New("wintun adapter terminating")
		}
		return fmt.Errorf("WintunAllocateSendPacket: %w", win32CallErr(callErr))
	}
	copy(unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(nil), dstPtr)), len(pkt)), pkt)
	t.lib.sendPacket.Call(t.session, dstPtr)
	return nil
}

func (t *wintunTUN) Close() error {
	t.closeOnce.Do(func() {
		t.closed.Store(true)
		t.sessionMu.Lock()
		if t.session != 0 {
			t.lib.endSession.Call(t.session)
			t.session = 0
		}
		if t.adapter != 0 {
			// WintunCloseAdapter removes the adapter if this handle created it.
			t.lib.closeAdapter.Call(t.adapter)
			t.adapter = 0
		}
		t.sessionMu.Unlock()
	})
	return t.closeErr
}
