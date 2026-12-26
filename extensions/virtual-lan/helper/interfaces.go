// Package vlanhelper implements the Game Link Virtual LAN Windows helper/service
// (gamelink-vlan-helper.exe): the user-mode side of the L3 Wintun tunnel, the
// restricted named-pipe IPC server, firewall/adapter configuration and the
// elevated install/uninstall commands.
//
// Platform-neutral orchestration lives in this package and is exercised by
// pure Go tests with fake backends. The Windows-only files bind these
// interfaces to Wintun, the Service Control Manager, the registry and named
// pipes; non-Windows builds compile a stub that refuses privileged operations.
package vlanhelper

import (
	"context"
	"errors"
	"io"

	"github.com/game-link/game-link/pkg/protocol"
)

var (
	// ErrUnsupportedPlatform is returned by the non-Windows stub for any
	// operation that needs Windows (service, install, uninstall, Wintun, pipes).
	ErrUnsupportedPlatform = errors.New("vlanhelper: operation requires Windows")
	// ErrTUNQueueFull means the adapter's bounded send queue refused a packet;
	// the packet is dropped (the overlay is deliberately unreliable).
	ErrTUNQueueFull = errors.New("vlanhelper: tun send queue is full")
	// ErrAdminRequired means an install/uninstall/cleanup command was invoked
	// without an elevated administrator token.
	ErrAdminRequired = errors.New("vlanhelper: administrator privileges are required (run elevated through UAC)")
)

// Conn is a bidirectional byte-mode stream: one connected named-pipe instance
// in production, net.Pipe in tests. Reads and Writes must unblock when Close is
// called from another goroutine.
type Conn interface {
	io.Reader
	io.Writer
	io.Closer
}

// Listener accepts local helper connections.
type Listener interface {
	Accept() (Conn, error)
	Close() error
}

// TUN is a layer-3 IPv4 tunnel device. Implementations deliver complete
// IPv4 packets and never perform DHCP, IPv6, ARP or routing.
type TUN interface {
	// ReadPacket blocks until one packet arrives from the virtual adapter.
	// The returned slice is owned by the caller. Close unblocks it with an error.
	ReadPacket() ([]byte, error)
	// WritePacket hands one packet to the virtual adapter. It never blocks on
	// the network stack: when its bounded queue/ring is full it returns
	// ErrTUNQueueFull (or another error) and the caller drops the packet.
	WritePacket(pkt []byte) error
	// Close releases the session and adapter resources; it is idempotent.
	Close() error
}

// TUNProvider opens (creating if needed) the dedicated virtual adapter and
// starts a packet session.
type TUNProvider interface {
	Open(alias string) (TUN, error)
}

// TUNOrphanCleaner is optionally implemented by a TUNProvider to release or
// remove a stale adapter left behind by a crashed helper instance.
type TUNOrphanCleaner interface {
	CleanupOrphans(ctx context.Context) error
}

// LinkChecker is an optional health probe used by the monitor loop to detect
// an adapter that lost its configuration after sleep/wake or a network change.
type LinkChecker interface {
	CheckLink(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig) error
}

// AdapterConfigurator applies the IPv4 address, subnet mask, MTU and interface
// metric to the virtual adapter. It must never install a default gateway, DNS
// servers, DHCP or IPv6.
type AdapterConfigurator interface {
	ApplyIPv4(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig) (warnings []string, err error)
	// ClearIPv4 removes the static IPv4 address previously applied to alias.
	ClearIPv4(ctx context.Context, alias string, ip string) error
}

// AdapterRemover is optionally implemented by an AdapterConfigurator to remove
// an orphaned virtual adapter on service startup or uninstall.
type AdapterRemover interface {
	RemoveAdapter(ctx context.Context, alias string) error
}

// Firewall applies the private network location and the inbound rules scoped
// to the virtual adapter + room subnet, and removes them again.
type Firewall interface {
	Enable(ctx context.Context, alias string, cfg protocol.IPCLeaseConfig, discovery bool) (ruleCount int, err error)
	Disable(ctx context.Context, alias string) error
	CleanupOrphans(ctx context.Context, alias string) error
}

// Backend bundles the three external effects the engine needs.
type Backend struct {
	TUN      TUNProvider
	Net      AdapterConfigurator
	Firewall Firewall
}

// Command is one external command invocation (netsh / Windows PowerShell).
type Command struct {
	Name        string   // executable, e.g. "netsh" or "powershell.exe"
	Args        []string // arguments without the executable
	Description string   // short, non-sensitive diagnostic label
}

// CommandResult is the captured outcome of a command that ran to completion.
// ExitCode is the process exit status; stdout/stderr are bounded diagnostics.
type CommandResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// CommandExecutor runs commands. Run returns a non-nil error only when the
// process could not be started or the context ended; a non-zero process exit
// is reported through CommandResult.ExitCode. Tests inject fakes.
type CommandExecutor interface {
	Run(ctx context.Context, cmd Command) (CommandResult, error)
}
