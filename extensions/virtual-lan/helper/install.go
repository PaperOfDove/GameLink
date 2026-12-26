package vlanhelper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/game-link/game-link/pkg/extmanifest"
)

// Elevated installation/update/uninstall logic.
//
// The desktop never writes Program Files or the SCM directly: after verifying
// and extracting the signed package into the user extension directory it
// invokes the verified helper executable through UAC with "install --user-sid"
// or "uninstall". Everything here is platform-neutral orchestration over
// ServiceController/RegistryStore/OrphanCleaner interfaces and real os file
// operations; the Windows implementations live in installenv_windows.go.

const (
	// ServiceRegistryKey is the HKLM subkey holding helper registration values.
	ServiceRegistryKey = `SOFTWARE\GameLink\VlanHelper`
	// RegistryValueAllowedUserSid is the interactive user SID allowed to open
	// the helper named pipe (in addition to SYSTEM and Administrators).
	RegistryValueAllowedUserSid = "AllowedUserSid"
	// RegistryValueInstalledVersion is the installed extension version.
	RegistryValueInstalledVersion = "InstalledVersion"
	// RegistryValueInstallDir is the protected helper installation directory.
	RegistryValueInstallDir = "InstallDir"
	// ServiceDisplayName is the SCM display name for the helper service.
	ServiceDisplayName = "Game Link VLAN Helper"
	// ServiceDescription is the SCM service description.
	ServiceDescription = "Game Link Virtual LAN helper: Wintun L3 IPv4 overlay for active rooms only. No default gateway, DNS or public forwarding."
)

// ServiceState is the subset of SCM states relevant to install/uninstall.
type ServiceState int

const (
	ServiceNotFound ServiceState = iota
	ServiceStopped
	ServiceRunning
	ServicePending // start/stop/pause pending: treat as needing a stop
)

// ServiceSpec describes the helper service registration.
type ServiceSpec struct {
	Name            string
	DisplayName     string
	Description     string
	ExecutablePath  string   // absolute path to the verified helper executable
	Arguments       []string // ["service"] for the SCM entry point
	Account         string   // "LocalSystem"
	StartTypeAuto   bool
	ErrorControlNom bool
}

// ImagePath returns the human-readable SCM command line for logging/tests.
func (s ServiceSpec) ImagePath() string {
	line := `"` + s.ExecutablePath + `"`
	for _, a := range s.Arguments {
		line += " " + a
	}
	return line
}

// ServiceController abstracts the Windows Service Control Manager.
type ServiceController interface {
	State(name string) (ServiceState, error)
	Stop(ctx context.Context, name string) error
	// Register creates the service or updates an existing registration.
	Register(ctx context.Context, spec ServiceSpec) error
	// Start starts the service and waits until it is running.
	Start(ctx context.Context, name string) error
	// Delete stops (if needed), deletes the service and waits until gone.
	Delete(ctx context.Context, name string) error
}

// RegistryStore abstracts HKLM\SOFTWARE\GameLink\VlanHelper string values.
type RegistryStore interface {
	// Get returns the string values of subkey, or an empty map if missing.
	Get(ctx context.Context, subkey string) (map[string]string, error)
	Set(ctx context.Context, subkey string, values map[string]string) error
	// Delete removes subkey (and values); missing key is not an error.
	Delete(ctx context.Context, subkey string) error
}

// OrphanCleaner removes stale firewall rules and the virtual adapter.
type OrphanCleaner interface {
	CleanupOrphans(ctx context.Context) error
}

// InstallEnv bundles the privileged environment used by Installer.
type InstallEnv struct {
	Services    ServiceController
	Registry    RegistryStore
	Cleanup     OrphanCleaner
	IsAdmin     func() bool
	ValidateSID func(sid string) error
	Logf        func(format string, args ...any)
}

// Installer implements install/update/uninstall for one extension version.
type Installer struct {
	Env          InstallEnv
	ServiceName  string
	Version      string
	SourceDir    string
	ProgramFiles string
}

// InstallSubdir is the fixed directory under %ProgramFiles% managed by the
// helper. Uninstall removes only this subtree (never the user extension dir).
var InstallSubdir = filepath.Join("GameLink", "Extensions", "virtual-lan")

// NewInstaller builds an Installer with contract constants as defaults.
func NewInstaller(env InstallEnv, version, sourceDir, programFiles string) *Installer {
	return &Installer{
		Env:          env,
		ServiceName:  vlanServiceName,
		Version:      version,
		SourceDir:    sourceDir,
		ProgramFiles: programFiles,
	}
}

// keep in sync with protocol.VLANServiceName without importing protocol twice
// in tests that tweak it; real CLI always uses the contract value.
const vlanServiceName = "GameLinkVlanHelper"

func (in *Installer) logf(format string, args ...any) {
	if in.Env.Logf != nil {
		in.Env.Logf(format, args...)
	}
}

func (in *Installer) validateBase() error {
	if in.Env.Services == nil || in.Env.Registry == nil {
		return errors.New("installer environment is incomplete")
	}
	if in.ServiceName != vlanServiceName {
		return fmt.Errorf("unexpected service name %q", in.ServiceName)
	}
	if _, err := extmanifest.ParseSemver(in.Version); err != nil {
		return fmt.Errorf("invalid helper version %q: %w", in.Version, err)
	}
	if strings.TrimSpace(in.ProgramFiles) == "" || !filepath.IsAbs(in.ProgramFiles) {
		return fmt.Errorf("invalid ProgramFiles path %q", in.ProgramFiles)
	}
	if strings.TrimSpace(in.SourceDir) == "" || !filepath.IsAbs(in.SourceDir) {
		return fmt.Errorf("invalid source directory %q", in.SourceDir)
	}
	return nil
}

// InstallRoot returns %ProgramFiles%\GameLink\Extensions\virtual-lan.
func (in *Installer) InstallRoot() string {
	return filepath.Join(in.ProgramFiles, InstallSubdir)
}

func (in *Installer) versionDir(version string) string {
	return filepath.Join(in.InstallRoot(), version)
}

func (in *Installer) specFor(versionDir string) ServiceSpec {
	exe := filepath.Join(versionDir, "gamelink-vlan-helper.exe")
	return ServiceSpec{
		Name:            in.ServiceName,
		DisplayName:     ServiceDisplayName,
		Description:     ServiceDescription,
		ExecutablePath:  exe,
		Arguments:       []string{"service"},
		Account:         "LocalSystem",
		StartTypeAuto:   true,
		ErrorControlNom: true,
	}
}

// ValidateSIDSyntax validates the textual SID format accepted by
// "install --user-sid" before it is used in the named-pipe DACL. It rejects
// broad built-in principals (Everyone, Authenticated Users, Administrators,
// SYSTEM, Users, Guests, ...) so the allowed SID is an individual account.
func ValidateSIDSyntax(sid string) error {
	if sid == "" || len(sid) > 184 {
		return errors.New("SID must be a non-empty string of at most 184 characters")
	}
	if strings.TrimSpace(sid) != sid {
		return errors.New("SID must not contain surrounding whitespace")
	}
	parts := strings.Split(sid, "-")
	if len(parts) < 4 || len(parts) > 18 || parts[0] != "S" || parts[1] != "1" {
		return fmt.Errorf("malformed SID %q (expected S-1-<authority>-<subauthority>...)", sid)
	}
	parseSmall := func(s string) (uint64, error) {
		if s == "" || (len(s) > 1 && s[0] == '0') {
			return 0, fmt.Errorf("malformed SID component %q", s)
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return 0, fmt.Errorf("malformed SID component %q", s)
			}
		}
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("malformed SID component %q", s)
		}
		return v, nil
	}
	if _, err := parseSmall(parts[2]); err != nil {
		return err
	}
	for _, p := range parts[3:] {
		v, err := parseSmall(p)
		if err != nil {
			return err
		}
		if v > 0xffffffff {
			return fmt.Errorf("SID subauthority %q exceeds 32 bits", p)
		}
	}
	switch strings.ToUpper(sid) {
	case "S-1-1-0", // Everyone
		"S-1-5-7",      // Anonymous Logon
		"S-1-5-11",     // Authenticated Users
		"S-1-5-18",     // LocalSystem
		"S-1-5-19",     // Local Service
		"S-1-5-20",     // Network Service
		"S-1-5-32-544", // BUILTIN\Administrators
		"S-1-5-32-545", // BUILTIN\Users
		"S-1-5-32-546", // BUILTIN\Guests
		"S-1-5-4":      // INTERACTIVE (group, not an individual account)
		return fmt.Errorf("SID %s is a broad built-in principal and cannot be the allowed interactive user", sid)
	}
	return nil
}

func copyRegularFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", src)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// copyPackageFiles copies only allowlisted extension package files from the
// verified source directory. Required files must exist as regular files (no
// symlinks/directories); optional files are copied when present and regular.
func copyPackageFiles(sourceDir, targetDir string) error {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	required := extmanifest.VLANRequiredFiles()
	optional := extmanifest.VLANOptionalFiles()
	allowed := append(append([]string{}, required...), optional...)
	for _, name := range allowed {
		if !extmanifest.IsAllowedVLANPackageFile(name) {
			return fmt.Errorf("internal allowlist mismatch for %q", name)
		}
	}
	for _, name := range append(append([]string{}, required...), optional...) {
		src := filepath.Join(sourceDir, name)
		info, err := os.Lstat(src)
		isRequired := false
		for _, r := range required {
			if r == name {
				isRequired = true
				break
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			if isRequired {
				return fmt.Errorf("source package is missing required file %q", name)
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			if isRequired {
				return fmt.Errorf("source package entry %q is not a regular file", name)
			}
			continue
		}
		if err := copyRegularFile(src, filepath.Join(targetDir, name)); err != nil {
			return fmt.Errorf("copy %s: %w", name, err)
		}
	}
	return nil
}

func (in *Installer) cleanupStaleVersionDirs(keepVersion string) {
	entries, err := os.ReadDir(in.InstallRoot())
	if err != nil {
		in.logf("install: list install root: %v", err)
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == keepVersion || !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if _, err := extmanifest.ParseSemver(name); err != nil {
			continue // never delete anything that is not one of our version dirs
		}
		if err := os.RemoveAll(filepath.Join(in.InstallRoot(), name)); err != nil {
			in.logf("install: remove old version dir %s: %v", name, err)
		}
	}
}

// registryValues returns the values recorded for an installed helper.
func registryValues(userSID, version, installDir string) map[string]string {
	return map[string]string{
		RegistryValueAllowedUserSid:   userSID,
		RegistryValueInstalledVersion: version,
		RegistryValueInstallDir:       installDir,
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// restoreServiceRegistration best-effort reverts the service to the previous
// install directory after a failed install/update.
func (in *Installer) restoreOldService(ctx context.Context, oldDir, oldVersion string, oldWasRunning bool, hadOldService bool) {
	if !hadOldService || oldDir == "" {
		_ = in.Env.Services.Delete(ctx, in.ServiceName)
		return
	}
	if _, err := os.Stat(filepath.Join(oldDir, "gamelink-vlan-helper.exe")); err != nil {
		in.logf("install rollback: previous helper executable unavailable in %s: %v", oldDir, err)
	} else {
		if err := in.Env.Services.Register(ctx, in.specFor(oldDir)); err != nil {
			in.logf("install rollback: restore service registration: %v", err)
		}
		if oldWasRunning {
			if err := in.Env.Services.Start(ctx, in.ServiceName); err != nil {
				in.logf("install rollback: restart previous service: %v", err)
			}
		}
	}
	_ = oldVersion
}

// Install (idempotently) installs or updates the helper service.
func (in *Installer) Install(ctx context.Context, userSID string) error {
	if err := in.validateBase(); err != nil {
		return err
	}
	if in.Env.IsAdmin == nil || !in.Env.IsAdmin() {
		return ErrAdminRequired
	}
	validateSID := in.Env.ValidateSID
	if validateSID == nil {
		validateSID = ValidateSIDSyntax
	}
	if err := validateSID(userSID); err != nil {
		return fmt.Errorf("invalid --user-sid: %w", err)
	}
	sourceExe := filepath.Join(in.SourceDir, "gamelink-vlan-helper.exe")
	if info, err := os.Lstat(sourceExe); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("source directory %s does not contain the helper executable: %v", in.SourceDir, err)
	}

	oldValues, err := in.Env.Registry.Get(ctx, ServiceRegistryKey)
	if err != nil {
		return fmt.Errorf("read service registration: %w", err)
	}
	if oldValues == nil {
		oldValues = map[string]string{}
	}
	oldDir := oldValues[RegistryValueInstallDir]
	oldVersion := oldValues[RegistryValueInstalledVersion]
	oldState, stateErr := in.Env.Services.State(in.ServiceName)
	if stateErr != nil {
		return fmt.Errorf("query existing service: %w", stateErr)
	}
	hadOldService := oldState != ServiceNotFound
	oldWasRunning := oldState == ServiceRunning || oldState == ServicePending

	targetDir := in.versionDir(in.Version)
	if oldDir != "" && filepath.Clean(oldDir) == filepath.Clean(targetDir) {
		// Same-version reinstall/repair: the registry points at the directory
		// we are about to replace; keep that directory as the rollback target.
		oldDir = targetDir
	}
	if oldState != ServiceNotFound && oldState != ServiceStopped {
		if err := in.Env.Services.Stop(ctx, in.ServiceName); err != nil {
			return fmt.Errorf("stop existing %s service: %w", in.ServiceName, err)
		}
	}
	// Best-effort orphan removal while no helper session can be active. The
	// new service also performs its own startup cleanup.
	if in.Env.Cleanup != nil {
		if err := in.Env.Cleanup.CleanupOrphans(ctx); err != nil {
			in.logf("install: orphan cleanup warning: %v", err)
		}
	}
	if err := os.MkdirAll(in.InstallRoot(), 0o755); err != nil {
		return fmt.Errorf("create install root: %w", err)
	}
	stagingDir, err := os.MkdirTemp(in.InstallRoot(), ".staging-*")
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	stagingLive := true
	defer func() {
		if stagingLive {
			_ = os.RemoveAll(stagingDir)
		}
	}()
	if err := copyPackageFiles(in.SourceDir, stagingDir); err != nil {
		if oldWasRunning && hadOldService {
			_ = in.Env.Services.Start(ctx, in.ServiceName)
		}
		return fmt.Errorf("copy package files: %w", err)
	}

	backupDir := ""
	if _, err := os.Lstat(targetDir); err == nil {
		backupDir = targetDir + fmt.Sprintf(".old-%d", time.Now().UnixNano())
		if err := os.Rename(targetDir, backupDir); err != nil {
			if oldWasRunning && hadOldService {
				_ = in.Env.Services.Start(ctx, in.ServiceName)
			}
			return fmt.Errorf("move existing version directory aside: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("inspect target directory: %w", err)
	}
	if err := os.Rename(stagingDir, targetDir); err != nil {
		if backupDir != "" {
			_ = os.Rename(backupDir, targetDir)
		}
		if oldWasRunning && hadOldService {
			_ = in.Env.Services.Start(ctx, in.ServiceName)
		}
		return fmt.Errorf("activate new version directory: %w", err)
	}
	stagingLive = false
	createdTarget := oldDir != targetDir

	rollbackFiles := func() {
		if backupDir != "" {
			_ = os.RemoveAll(targetDir)
			_ = os.Rename(backupDir, targetDir)
		} else if createdTarget {
			_ = os.RemoveAll(targetDir)
			// os.Remove only deletes an empty directory, so this removes the
			// protected root only when the failed fresh install left nothing.
			_ = os.Remove(in.InstallRoot())
		}
	}
	rollbackRegistry := func() {
		if len(oldValues) == 0 {
			_ = in.Env.Registry.Delete(ctx, ServiceRegistryKey)
		} else {
			_ = in.Env.Registry.Set(ctx, ServiceRegistryKey, cloneStringMap(oldValues))
		}
	}
	fail := func(stage string, cause error) error {
		rollbackFiles()
		rollbackRegistry()
		in.restoreOldService(ctx, oldDir, oldVersion, oldWasRunning, hadOldService)
		return fmt.Errorf("%s: %w", stage, cause)
	}

	if err := in.Env.Services.Register(ctx, in.specFor(targetDir)); err != nil {
		return fail("register service", err)
	}
	if err := in.Env.Registry.Set(ctx, ServiceRegistryKey, registryValues(userSID, in.Version, targetDir)); err != nil {
		return fail("record service registration", err)
	}
	if err := in.Env.Services.Start(ctx, in.ServiceName); err != nil {
		return fail("start service", err)
	}
	if backupDir != "" {
		if err := os.RemoveAll(backupDir); err != nil {
			in.logf("install: remove backup dir warning: %v", err)
		}
	}
	in.cleanupStaleVersionDirs(in.Version)
	in.logf("installed %s %s to %s (allowed user SID recorded)", in.ServiceName, in.Version, targetDir)
	return nil
}

// Uninstall idempotently stops and removes the helper service, its firewall
// rules and virtual adapter, the protected install directory and registration
// values. It never touches %APPDATA% user extension files or unrelated data.
// All steps are attempted even when an earlier one fails; the combined error
// tells the desktop what was left behind so it can report truthfully.
func (in *Installer) Uninstall(ctx context.Context) error {
	if err := in.validateBase(); err != nil {
		return err
	}
	if in.Env.IsAdmin == nil || !in.Env.IsAdmin() {
		return ErrAdminRequired
	}
	var failures []string
	record := func(step string, err error) {
		if err != nil {
			failures = append(failures, step+": "+err.Error())
		}
	}
	values, regErr := in.Env.Registry.Get(ctx, ServiceRegistryKey)
	record("read registration", regErr)
	if values == nil {
		values = map[string]string{}
	}
	state, err := in.Env.Services.State(in.ServiceName)
	if err != nil {
		record("query service", err)
	} else if state != ServiceNotFound {
		if state != ServiceStopped {
			record("stop service", in.Env.Services.Stop(ctx, in.ServiceName))
		}
		record("delete service", in.Env.Services.Delete(ctx, in.ServiceName))
	}
	if in.Env.Cleanup != nil {
		record("remove firewall rules and virtual adapter", in.Env.Cleanup.CleanupOrphans(ctx))
	}
	root := in.InstallRoot()
	if err := os.RemoveAll(root); err != nil {
		record("remove install directory", err)
	}
	record("delete registration", in.Env.Registry.Delete(ctx, ServiceRegistryKey))
	if len(failures) > 0 {
		sort.Strings(failures)
		return fmt.Errorf("uninstall incomplete: %s", strings.Join(failures, "; "))
	}
	in.logf("uninstalled %s and removed %s", in.ServiceName, root)
	return nil
}
