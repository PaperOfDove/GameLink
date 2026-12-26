//go:build windows

package vlanhelper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/game-link/game-link/pkg/protocol"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
)

// windowsPlatform wires the real executor, firewall, IPv4 configurator and
// Wintun provider for the executable's directory.
type windowsPlatform struct {
	exec     CommandExecutor
	firewall *PowerShellFirewall
	net      *WindowsNetConfigurator
	tun      *wintunProvider
}

func newWindowsPlatformWithExec(exeDir string, exec CommandExecutor) *windowsPlatform {
	return &windowsPlatform{
		exec:     exec,
		firewall: NewPowerShellFirewall(exec),
		net:      NewWindowsNetConfigurator(exec),
		tun:      newWintunProvider(filepath.Join(exeDir, "wintun.dll")),
	}
}

func currentExecutableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve helper executable path: %w", err)
	}
	return filepath.Dir(exe), nil
}

func newWindowsPlatform() (*windowsPlatform, error) {
	dir, err := currentExecutableDir()
	if err != nil {
		return nil, err
	}
	return newWindowsPlatformWithExec(dir, windowsExecutor{}), nil
}

func (p *windowsPlatform) backend() Backend {
	return Backend{TUN: p.tun, Net: p.net, Firewall: p.firewall}
}

// CleanupOrphans removes extension firewall rules, releases any stale Wintun
// adapter handle and removes an orphaned "GameLink VLAN" network adapter.
func (p *windowsPlatform) CleanupOrphans(ctx context.Context) error {
	engine := NewEngine(p.backend(), EngineOptions{Alias: protocol.VLANAdapterName})
	return engine.CleanupOrphans(ctx)
}

type orphanCleanupFunc func(ctx context.Context) error

func (f orphanCleanupFunc) CleanupOrphans(ctx context.Context) error { return f(ctx) }

func programFilesDir() (string, error) {
	for _, key := range []string{"ProgramFiles", "ProgramW6432"} {
		if v := os.Getenv(key); v != "" {
			return v, nil
		}
	}
	return "", errors.New("ProgramFiles environment variable is not set")
}

func cliLogf(stderr io.Writer) func(format string, args ...any) {
	return func(format string, args ...any) {
		fmt.Fprintf(stderr, "vlanhelper: "+format+"\n", args...)
	}
}

func installEnvFor(stderr io.Writer, p *windowsPlatform) InstallEnv {
	return InstallEnv{
		Services:    windowsServices{},
		Registry:    windowsRegistry{},
		Cleanup:     orphanCleanupFunc(func(ctx context.Context) error { return p.CleanupOrphans(ctx) }),
		IsAdmin:     isElevatedAdmin,
		ValidateSID: validateSIDOnWindows,
		Logf:        cliLogf(stderr),
	}
}

func platformInstall(userSID string, stdout, stderr io.Writer) int {
	dir, err := currentExecutableDir()
	if err != nil {
		fmt.Fprintf(stderr, "install failed: %v\n", err)
		return 1
	}
	pf, err := programFilesDir()
	if err != nil {
		fmt.Fprintf(stderr, "install failed: %v\n", err)
		return 1
	}
	p := newWindowsPlatformWithExec(dir, windowsExecutor{})
	inst := NewInstaller(InstallEnv{}, helperVersion, dir, pf)
	inst.ServiceName = protocol.VLANServiceName
	inst.Env = installEnvFor(stderr, p)
	if err := inst.Install(context.Background(), userSID); err != nil {
		fmt.Fprintf(stderr, "install failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "installed %s %s in %s\n", inst.ServiceName, helperVersion, inst.InstallRoot())
	return 0
}

func platformUninstall(stdout, stderr io.Writer) int {
	dir, err := currentExecutableDir()
	if err != nil {
		fmt.Fprintf(stderr, "uninstall failed: %v\n", err)
		return 1
	}
	pf, err := programFilesDir()
	if err != nil {
		fmt.Fprintf(stderr, "uninstall failed: %v\n", err)
		return 1
	}
	p := newWindowsPlatformWithExec(dir, windowsExecutor{})
	inst := NewInstaller(InstallEnv{}, helperVersion, dir, pf)
	inst.ServiceName = protocol.VLANServiceName
	inst.Env = installEnvFor(stderr, p)
	if err := inst.Uninstall(context.Background()); err != nil {
		fmt.Fprintf(stderr, "uninstall incomplete: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "uninstalled %s and removed its protected install directory\n", inst.ServiceName)
	return 0
}

func serviceStateName(state ServiceState) string {
	switch state {
	case ServiceNotFound:
		return "not_installed"
	case ServiceStopped:
		return "stopped"
	case ServiceRunning:
		return "running"
	case ServicePending:
		return "pending"
	default:
		return "unknown"
	}
}

// platformStatus is a read-only diagnostic command (no UAC required).
func platformStatus(stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "helper_version=%s\n", helperVersion)
	fmt.Fprintf(stdout, "service_name=%s\n", protocol.VLANServiceName)
	values, regErr := windowsRegistry{}.Get(context.Background(), ServiceRegistryKey)
	if regErr != nil {
		fmt.Fprintf(stdout, "registration_error=%v\n", regErr)
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(stdout, "%s=%s\n", k, values[k])
	}
	state, err := windowsServices{}.State(protocol.VLANServiceName)
	if err != nil {
		fmt.Fprintf(stdout, "service_error=%v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "service_state=%s\n", serviceStateName(state))
	return 0
}

func platformCleanup(stdout, stderr io.Writer) int {
	if !isElevatedAdmin() {
		fmt.Fprintf(stderr, "cleanup failed: %v\n", ErrAdminRequired)
		return 1
	}
	p, err := newWindowsPlatform()
	if err != nil {
		fmt.Fprintf(stderr, "cleanup failed: %v\n", err)
		return 1
	}
	if err := p.CleanupOrphans(context.Background()); err != nil {
		fmt.Fprintf(stderr, "cleanup incomplete: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "orphaned virtual LAN firewall rules and adapter removed")
	return 0
}

func makeServiceLogf(el *eventlog.Log, stderr io.Writer) func(format string, args ...any) {
	var mu sync.Mutex
	return func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		mu.Lock()
		defer mu.Unlock()
		if el != nil {
			_ = el.Info(1, msg)
			return
		}
		if stderr != nil {
			fmt.Fprintf(stderr, "vlanhelper: %s\n", msg)
		}
	}
}

func platformRunService(stdout, stderr io.Writer) int {
	_ = stdout
	dir, err := currentExecutableDir()
	if err != nil {
		fmt.Fprintf(stderr, "service failed: %v\n", err)
		return 1
	}
	p := newWindowsPlatformWithExec(dir, windowsExecutor{})
	el := openServiceEventLog(protocol.VLANServiceName)
	if el != nil {
		defer el.Close()
	}
	logf := makeServiceLogf(el, stderr)

	// The SID comes from the protected HKLM registration written by the
	// elevated installer, never from a client-supplied claim.
	allowedSID := ""
	values, regErr := windowsRegistry{}.Get(context.Background(), ServiceRegistryKey)
	if regErr != nil {
		logf("read registration warning: %v", regErr)
	}
	if v := values[RegistryValueAllowedUserSid]; v != "" {
		if err := validateSIDOnWindows(v); err != nil {
			logf("ignoring invalid AllowedUserSid in registration: %v", err)
		} else {
			allowedSID = v
		}
	}
	listener, err := NewNamedPipeListener(protocol.VLANIPCPipeName, allowedSID)
	if err != nil {
		logf("create IPC named pipe failed: %v", err)
		fmt.Fprintf(stderr, "service start failed: %v\n", err)
		return 1
	}
	defer listener.Close()
	engine := NewEngine(p.backend(), EngineOptions{
		HelperVersion: helperVersion,
		Alias:         protocol.VLANAdapterName,
		Logf:          logf,
	})
	handler := &vlanService{engine: engine, listener: listener, logf: logf}
	if err := svc.Run(protocol.VLANServiceName, handler); err != nil {
		logf("service run failed: %v", err)
		fmt.Fprintf(stderr, "service failed: %v\n", err)
		return 1
	}
	return 0
}
