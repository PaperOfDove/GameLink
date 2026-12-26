//go:build windows

package vlanhelper

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

// Windows implementations of the privileged installer interfaces: Service
// Control Manager (auto-start LocalSystem service), HKLM registration values
// and administrator/SID checks. Exercised only through fakes in automated
// tests; real SCM/UAC behavior is tracked as NOT RUN in the manual checklist.

func isServiceNotExist(err error) bool {
	return err != nil && (errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) ||
		errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) ||
		errors.Is(err, windows.ERROR_FILE_NOT_FOUND))
}

// isElevatedAdmin reports whether the current process token has the
// Administrators group enabled (an elevated/UAC-approved or LocalSystem token).
func isElevatedAdmin() bool {
	sid, err := windows.CreateWellKnownSid(windows.WELL_KNOWN_SID_TYPE(windows.WinBuiltinAdministratorsSid))
	if err != nil {
		return false
	}
	member, err := windows.GetCurrentProcessToken().IsMember(sid)
	return err == nil && member
}

// validateSIDOnWindows checks the strict textual form and asks Windows to
// convert the SID (rejecting SIDs not representable on this system).
func validateSIDOnWindows(sid string) error {
	if err := ValidateSIDSyntax(sid); err != nil {
		return err
	}
	if _, err := windows.StringToSid(sid); err != nil {
		return fmt.Errorf("invalid Windows SID: %w", err)
	}
	return nil
}

// windowsServices implements ServiceController with x/sys/windows/svc/mgr.
type windowsServices struct{}

func (windowsServices) State(name string) (ServiceState, error) {
	m, err := mgr.Connect()
	if err != nil {
		return ServiceNotFound, fmt.Errorf("connect SCM: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		if isServiceNotExist(err) {
			return ServiceNotFound, nil
		}
		return ServiceNotFound, fmt.Errorf("open service %s: %w", name, err)
	}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		if isServiceNotExist(err) {
			return ServiceNotFound, nil
		}
		return ServiceNotFound, fmt.Errorf("query service %s: %w", name, err)
	}
	switch st.State {
	case svc.Stopped:
		return ServiceStopped, nil
	case svc.Running:
		return ServiceRunning, nil
	default:
		return ServicePending, nil
	}
}

func (windowsServices) Stop(ctx context.Context, name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		if isServiceNotExist(err) {
			return nil
		}
		return fmt.Errorf("open service %s: %w", name, err)
	}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		if isServiceNotExist(err) {
			return nil
		}
		return fmt.Errorf("query service %s: %w", name, err)
	}
	if st.State == svc.Stopped {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil &&
		!errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) &&
		!errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
		return fmt.Errorf("stop service %s: %w", name, err)
	}
	timeout := 30 * time.Second
	if dl, ok := ctx.Deadline(); ok {
		if remain := time.Until(dl); remain < timeout {
			timeout = remain
		}
	}
	deadline := time.Now().Add(timeout)
	for {
		st, err := s.Query()
		if err != nil {
			if isServiceNotExist(err) {
				return nil
			}
			return fmt.Errorf("query service %s while stopping: %w", name, err)
		}
		if st.State == svc.Stopped {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for service %s to stop (state=%d)", name, st.State)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for service %s to stop: %w", name, ctx.Err())
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func serviceMgrConfig(spec ServiceSpec) mgr.Config {
	startType := uint32(windows.SERVICE_DEMAND_START)
	if spec.StartTypeAuto {
		startType = windows.SERVICE_AUTO_START
	}
	return mgr.Config{
		ServiceType:      windows.SERVICE_WIN32_OWN_PROCESS,
		StartType:        startType,
		ErrorControl:     windows.SERVICE_ERROR_NORMAL,
		BinaryPathName:   mgrImagePath(spec),
		DisplayName:      spec.DisplayName,
		Description:      spec.Description,
		ServiceStartName: spec.Account,
	}
}

func mgrImagePath(spec ServiceSpec) string {
	line := syscall.EscapeArg(spec.ExecutablePath)
	for _, a := range spec.Arguments {
		line += " " + syscall.EscapeArg(a)
	}
	return line
}

func (windowsServices) Register(ctx context.Context, spec ServiceSpec) error {
	_ = ctx
	if strings.TrimSpace(spec.ExecutablePath) == "" {
		return errors.New("service executable path is empty")
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM: %w", err)
	}
	defer m.Disconnect()
	cfg := serviceMgrConfig(spec)
	existing, err := m.OpenService(spec.Name)
	if err != nil {
		if !isServiceNotExist(err) {
			return fmt.Errorf("open service %s: %w", spec.Name, err)
		}
		created, cerr := m.CreateService(spec.Name, spec.ExecutablePath, cfg, spec.Arguments...)
		if cerr != nil {
			return fmt.Errorf("create service %s: %w", spec.Name, cerr)
		}
		_ = created.Close()
		// Register the event source for service diagnostics (best effort; the
		// service runs fine if the source is unavailable).
		_ = eventlog.InstallAsEventCreate(spec.Name, eventlog.Info|eventlog.Warning|eventlog.Error)
		return nil
	}
	defer existing.Close()
	if err := existing.UpdateConfig(cfg); err != nil {
		return fmt.Errorf("update service %s configuration: %w", spec.Name, err)
	}
	return nil
}

func (windowsServices) Start(ctx context.Context, name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("open service %s: %w", name, err)
	}
	defer s.Close()
	st, qerr := s.Query()
	if qerr == nil && st.State == svc.Running {
		return nil
	}
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return fmt.Errorf("start service %s: %w", name, err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		st, err := s.Query()
		if err != nil {
			return fmt.Errorf("query service %s while starting: %w", name, err)
		}
		switch st.State {
		case svc.Running:
			return nil
		case svc.Stopped:
			return fmt.Errorf("service %s stopped before it became running (win32 exit code %d)", name, st.Win32ExitCode)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for service %s to start (state=%d)", name, st.State)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for service %s to start: %w", name, ctx.Err())
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func (windowsServices) Delete(ctx context.Context, name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM: %w", err)
	}
	s, err := m.OpenService(name)
	if err != nil {
		_ = m.Disconnect()
		if isServiceNotExist(err) {
			return nil
		}
		return fmt.Errorf("open service %s: %w", name, err)
	}
	if st, qerr := s.Query(); qerr == nil && st.State != svc.Stopped {
		_, _ = s.Control(svc.Stop)
		stopDeadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(stopDeadline) {
			if st2, e := s.Query(); e == nil && st2.State == svc.Stopped {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
	}
	if derr := s.Delete(); derr != nil && !isServiceNotExist(derr) && !errors.Is(derr, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		_ = s.Close()
		_ = m.Disconnect()
		return fmt.Errorf("delete service %s: %w", name, derr)
	}
	_ = s.Close()
	_ = m.Disconnect()
	// DeleteService marks the service for deletion; poll until it is gone so
	// an immediate reinstall/uninstall retry does not observe a half-deleted
	// registration.
	deadline := time.Now().Add(15 * time.Second)
	for {
		m2, cerr := mgr.Connect()
		if cerr == nil {
			s2, oerr := m2.OpenService(name)
			if oerr == nil {
				_ = s2.Close()
				_ = m2.Disconnect()
			} else {
				_ = m2.Disconnect()
				if errors.Is(oerr, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
					return nil
				}
				if !errors.Is(oerr, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
					return fmt.Errorf("confirm service %s deletion: %w", name, oerr)
				}
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for service %s deletion (still marked for deletion)", name)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for service %s deletion: %w", name, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// windowsRegistry implements RegistryStore over HKLM.
type windowsRegistry struct{}

func isRegNotExist(err error) bool {
	return err != nil && (errors.Is(err, registry.ErrNotExist) || errors.Is(err, syscall.ERROR_FILE_NOT_FOUND))
}

func (windowsRegistry) Get(ctx context.Context, subkey string) (map[string]string, error) {
	_ = ctx
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, subkey, registry.QUERY_VALUE)
	if err != nil {
		if isRegNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("open HKLM\\%s: %w", subkey, err)
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, fmt.Errorf("enumerate HKLM\\%s: %w", subkey, err)
	}
	out := make(map[string]string)
	for _, name := range names {
		switch name {
		case RegistryValueAllowedUserSid, RegistryValueInstalledVersion, RegistryValueInstallDir:
		default:
			continue
		}
		val, _, err := k.GetStringValue(name)
		if err != nil {
			return nil, fmt.Errorf("read HKLM\\%s\\%s: %w", subkey, name, err)
		}
		out[name] = val
	}
	return out, nil
}

func (windowsRegistry) Set(ctx context.Context, subkey string, values map[string]string) error {
	_ = ctx
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, subkey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("open HKLM\\%s for writing: %w", subkey, err)
	}
	defer k.Close()
	for _, name := range []string{RegistryValueAllowedUserSid, RegistryValueInstalledVersion, RegistryValueInstallDir} {
		val, ok := values[name]
		if !ok {
			continue
		}
		if err := k.SetStringValue(name, val); err != nil {
			return fmt.Errorf("write HKLM\\%s\\%s: %w", subkey, name, err)
		}
	}
	return nil
}

func (windowsRegistry) Delete(ctx context.Context, subkey string) error {
	_ = ctx
	if err := registry.DeleteKey(registry.LOCAL_MACHINE, subkey); err != nil && !isRegNotExist(err) {
		return fmt.Errorf("delete HKLM\\%s: %w", subkey, err)
	}
	return nil
}

// serviceLogf adapts the Windows event log (when the source is registered) to
// the engine's Logf callback. It never logs packet payloads or credentials.
func openServiceEventLog(name string) *eventlog.Log {
	l, err := eventlog.Open(name)
	if err != nil {
		return nil
	}
	return l
}
