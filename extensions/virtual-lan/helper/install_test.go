package vlanhelper

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/game-link/game-link/pkg/extmanifest"
)

type fakeServices struct {
	mu           sync.Mutex
	exists       bool
	state        ServiceState
	spec         ServiceSpec
	events       []string
	stopErrs     []error
	registerErrs []error
	startErrs    []error
	deleteErrs   []error
}

func popErr(queue *[]error) error {
	if len(*queue) == 0 {
		return nil
	}
	err := (*queue)[0]
	*queue = (*queue)[1:]
	return err
}

func (s *fakeServices) State(name string) (ServiceState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.exists {
		return ServiceNotFound, nil
	}
	return s.state, nil
}

func (s *fakeServices) Stop(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, "stop")
	if err := popErr(&s.stopErrs); err != nil {
		return err
	}
	if s.exists {
		s.state = ServiceStopped
	}
	return nil
}

func (s *fakeServices) Register(ctx context.Context, spec ServiceSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, "register:"+spec.ExecutablePath)
	if err := popErr(&s.registerErrs); err != nil {
		return err
	}
	s.spec = spec
	s.exists = true
	if s.state != ServiceRunning {
		s.state = ServiceStopped
	}
	return nil
}

func (s *fakeServices) Start(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, "start")
	if err := popErr(&s.startErrs); err != nil {
		if s.exists {
			s.state = ServiceStopped
		}
		return err
	}
	if !s.exists {
		return errors.New("service is not installed")
	}
	s.state = ServiceRunning
	return nil
}

func (s *fakeServices) Delete(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, "delete")
	if err := popErr(&s.deleteErrs); err != nil {
		return err
	}
	s.exists = false
	s.state = ServiceNotFound
	s.spec = ServiceSpec{}
	return nil
}

type fakeRegistry struct {
	mu        sync.Mutex
	values    map[string]string
	getErr    error
	setErr    error
	deleteErr error
	sets      int
	deletes   int
}

func (r *fakeRegistry) Get(ctx context.Context, subkey string) (map[string]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.getErr != nil {
		return nil, r.getErr
	}
	out := map[string]string{}
	for k, v := range r.values {
		out[k] = v
	}
	return out, nil
}

func (r *fakeRegistry) Set(ctx context.Context, subkey string, values map[string]string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sets++
	if r.setErr != nil {
		return r.setErr
	}
	r.values = map[string]string{}
	for k, v := range values {
		r.values[k] = v
	}
	return nil
}

func (r *fakeRegistry) Delete(ctx context.Context, subkey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deletes++
	if r.deleteErr != nil {
		return r.deleteErr
	}
	r.values = nil
	return nil
}

func (r *fakeRegistry) snapshot() map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]string{}
	for k, v := range r.values {
		out[k] = v
	}
	return out
}

type fakeCleanup struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (c *fakeCleanup) CleanupOrphans(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return c.err
}

type installFixture struct {
	inst  *Installer
	svc   *fakeServices
	reg   *fakeRegistry
	clean *fakeCleanup
	pf    string
	src   string
	logs  *logBuffer
}

func writePackageFiles(t *testing.T, dir, marker string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"gamelink-vlan-helper.exe": marker + "-helper-exe",
		"wintun.dll":               marker + "-wintun-dll",
		"extension.json":           `{"schema":1,"id":"virtual-lan","version":"1.0.0"}`,
		"LICENSE":                  marker + "-license",
		"THIRD_PARTY_NOTICES.txt":  marker + "-notices",
		"README.txt":               marker + "-readme",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newInstallFixture(t *testing.T) *installFixture {
	t.Helper()
	root := t.TempDir()
	fx := &installFixture{
		svc:   &fakeServices{},
		reg:   &fakeRegistry{},
		clean: &fakeCleanup{},
		pf:    filepath.Join(root, "Program Files"),
		src:   filepath.Join(root, "AppData", "extensions", "virtual-lan", "1.0.0"),
		logs:  &logBuffer{},
	}
	writePackageFiles(t, fx.src, "new")
	// Unrelated files in the user extension dir must never be copied.
	if err := os.WriteFile(filepath.Join(fx.src, "unexpected.txt"), []byte("do not copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	fx.inst = NewInstaller(InstallEnv{
		Services:    fx.svc,
		Registry:    fx.reg,
		Cleanup:     fx.clean,
		IsAdmin:     func() bool { return true },
		ValidateSID: ValidateSIDSyntax,
		Logf:        fx.logs.logf,
	}, "1.0.0", fx.src, fx.pf)
	return fx
}

func (fx *installFixture) seedOld(t *testing.T, version string, running bool, sids ...string) (oldDir string) {
	t.Helper()
	oldDir = filepath.Join(fx.inst.InstallRoot(), version)
	writePackageFiles(t, oldDir, "old-"+version)
	sid := "S-1-5-21-1111-2222-3333-1001"
	if len(sids) > 0 {
		sid = sids[0]
	}
	fx.reg.values = registryValues(sid, version, oldDir)
	fx.svc.exists = true
	fx.svc.state = ServiceStopped
	if running {
		fx.svc.state = ServiceRunning
	}
	fx.svc.spec = ServiceSpec{Name: "GameLinkVlanHelper", ExecutablePath: filepath.Join(oldDir, "gamelink-vlan-helper.exe"), Arguments: []string{"service"}, Account: "LocalSystem", StartTypeAuto: true}
	return oldDir
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func listDirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestInstallFreshCreatesLayoutRegistrationAndService(t *testing.T) {
	fx := newInstallFixture(t)
	sid := "S-1-5-21-1111-2222-3333-1001"
	if err := fx.inst.Install(context.Background(), sid); err != nil {
		t.Fatalf("Install: %v", err)
	}
	target := filepath.Join(fx.pf, "GameLink", "Extensions", "virtual-lan", "1.0.0")
	if got := fx.inst.InstallRoot(); got != filepath.Join(fx.pf, "GameLink", "Extensions", "virtual-lan") {
		t.Errorf("InstallRoot = %q", got)
	}
	// Only allowlisted regular files were installed.
	wantNames := []string{"LICENSE", "README.txt", "THIRD_PARTY_NOTICES.txt", "extension.json", "gamelink-vlan-helper.exe", "wintun.dll"}
	if got := listDirNames(t, target); !reflect.DeepEqual(got, wantNames) {
		t.Errorf("installed files = %v, want %v", got, wantNames)
	}
	if readFileString(t, filepath.Join(target, "gamelink-vlan-helper.exe")) != "new-helper-exe" {
		t.Error("helper executable content mismatch")
	}
	if _, err := os.Stat(filepath.Join(target, "unexpected.txt")); !os.IsNotExist(err) {
		t.Error("unknown file from source directory must not be installed")
	}
	// No staging/backup leftovers.
	if got := listDirNames(t, fx.inst.InstallRoot()); !reflect.DeepEqual(got, []string{"1.0.0"}) {
		t.Errorf("install root entries = %v, want only 1.0.0", got)
	}
	// Registry registration values.
	wantReg := map[string]string{
		"AllowedUserSid":   sid,
		"InstalledVersion": "1.0.0",
		"InstallDir":       target,
	}
	if got := fx.reg.snapshot(); !reflect.DeepEqual(got, wantReg) {
		t.Errorf("registry values = %v, want %v", got, wantReg)
	}
	// Service registration: auto-start LocalSystem helper from protected dir with "service" arg.
	svc := fx.svc.spec
	if svc.Name != "GameLinkVlanHelper" || svc.DisplayName != "Game Link VLAN Helper" || svc.Account != "LocalSystem" || !svc.StartTypeAuto {
		t.Errorf("service spec = %+v", svc)
	}
	if svc.ExecutablePath != filepath.Join(target, "gamelink-vlan-helper.exe") || !reflect.DeepEqual(svc.Arguments, []string{"service"}) {
		t.Errorf("service executable/args = %q %v", svc.ExecutablePath, svc.Arguments)
	}
	if want := `"` + filepath.Join(target, "gamelink-vlan-helper.exe") + `" service`; svc.ImagePath() != want {
		t.Errorf("ImagePath = %q, want %q", svc.ImagePath(), want)
	}
	if fx.svc.state != ServiceRunning {
		t.Errorf("service state = %v, want running", fx.svc.state)
	}
	if fx.clean.calls != 1 {
		t.Errorf("orphan cleanup calls = %d, want 1", fx.clean.calls)
	}
	wantEvents := []string{"register:" + filepath.Join(target, "gamelink-vlan-helper.exe"), "start"}
	if !reflect.DeepEqual(fx.svc.events, wantEvents) {
		t.Errorf("service events = %v, want %v", fx.svc.events, wantEvents)
	}
}

func TestInstallReinstallSameVersionIsIdempotentAndUpdatesSID(t *testing.T) {
	fx := newInstallFixture(t)
	oldSID := "S-1-5-21-1111-2222-3333-1001"
	newSID := "S-1-5-21-1111-2222-3333-1002"
	if err := fx.inst.Install(context.Background(), oldSID); err != nil {
		t.Fatalf("first Install: %v", err)
	}
	writePackageFiles(t, fx.src, "rebuilt")
	if err := fx.inst.Install(context.Background(), newSID); err != nil {
		t.Fatalf("second Install: %v", err)
	}
	target := filepath.Join(fx.inst.InstallRoot(), "1.0.0")
	if readFileString(t, filepath.Join(target, "gamelink-vlan-helper.exe")) != "rebuilt-helper-exe" {
		t.Error("reinstall did not replace files")
	}
	if got := fx.reg.snapshot()["AllowedUserSid"]; got != newSID {
		t.Errorf("AllowedUserSid = %q, want updated %q", got, newSID)
	}
	if fx.svc.state != ServiceRunning {
		t.Errorf("service state = %v, want running", fx.svc.state)
	}
	if got := listDirNames(t, fx.inst.InstallRoot()); !reflect.DeepEqual(got, []string{"1.0.0"}) {
		t.Errorf("install root leftovers = %v", got)
	}
	wantEvents := []string{
		"register:" + filepath.Join(target, "gamelink-vlan-helper.exe"),
		"start",
		"stop",
		"register:" + filepath.Join(target, "gamelink-vlan-helper.exe"),
		"start",
	}
	if !reflect.DeepEqual(fx.svc.events, wantEvents) {
		t.Errorf("events = %v, want %v", fx.svc.events, wantEvents)
	}
}

func TestInstallUpdateSwitchesVersionStopsOldAndCleansOldDir(t *testing.T) {
	fx := newInstallFixture(t)
	oldDir := fx.seedOld(t, "0.9.0", true, "S-1-5-21-1111-2222-3333-1001")
	newSID := "S-1-5-21-1111-2222-3333-1002"
	if err := fx.inst.Install(context.Background(), newSID); err != nil {
		t.Fatalf("Install update: %v", err)
	}
	target := filepath.Join(fx.inst.InstallRoot(), "1.0.0")
	if fx.svc.spec.ExecutablePath != filepath.Join(target, "gamelink-vlan-helper.exe") {
		t.Errorf("service still points at %q", fx.svc.spec.ExecutablePath)
	}
	if fx.svc.state != ServiceRunning {
		t.Errorf("service state = %v, want running", fx.svc.state)
	}
	wantReg := registryValues(newSID, "1.0.0", target)
	if got := fx.reg.snapshot(); !reflect.DeepEqual(got, wantReg) {
		t.Errorf("registry = %v, want %v", got, wantReg)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Errorf("old version directory %s should be removed", oldDir)
	}
	if got := listDirNames(t, fx.inst.InstallRoot()); !reflect.DeepEqual(got, []string{"1.0.0"}) {
		t.Errorf("install root entries = %v", got)
	}
	if len(fx.svc.events) < 3 || fx.svc.events[0] != "stop" || fx.svc.events[1] != "register:"+filepath.Join(target, "gamelink-vlan-helper.exe") || fx.svc.events[2] != "start" {
		t.Errorf("update event order = %v (old must be stopped before switching, then new started)", fx.svc.events)
	}
}

func TestInstallStartFailureRollsBackFreshInstall(t *testing.T) {
	fx := newInstallFixture(t)
	fx.svc.startErrs = []error{errors.New("service stopped before it became running (win32 exit code 1)")}
	err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1001")
	if err == nil || !strings.Contains(err.Error(), "start service") {
		t.Fatalf("Install err = %v, want start failure", err)
	}
	if fx.svc.exists || fx.svc.state != ServiceNotFound {
		t.Errorf("failed fresh install left service registered: exists=%v state=%v", fx.svc.exists, fx.svc.state)
	}
	if got := fx.reg.snapshot(); len(got) != 0 {
		t.Errorf("failed fresh install left registry values: %v", got)
	}
	if _, statErr := os.Stat(fx.inst.InstallRoot()); !os.IsNotExist(statErr) {
		t.Errorf("failed fresh install left install root entries: %v", listDirNames(t, fx.inst.InstallRoot()))
	}
	if !strings.Contains(strings.Join(fx.svc.events, ","), "delete") {
		t.Errorf("failed fresh install did not delete service: %v", fx.svc.events)
	}
	if fx.clean.calls != 1 {
		t.Errorf("cleanup calls = %d, want 1", fx.clean.calls)
	}
}

func TestInstallStartFailureRollsBackUpdateToOldVersion(t *testing.T) {
	fx := newInstallFixture(t)
	oldSID := "S-1-5-21-1111-2222-3333-1001"
	oldDir := fx.seedOld(t, "0.9.0", true, oldSID)
	oldSpec := fx.svc.spec
	oldReg := fx.reg.snapshot()
	fx.svc.startErrs = []error{errors.New("new service failed to start"), nil} // new start fails, rollback old start succeeds
	err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1002")
	if err == nil || !strings.Contains(err.Error(), "start service") {
		t.Fatalf("Install update err = %v, want start failure", err)
	}
	if !fx.svc.exists || fx.svc.state != ServiceRunning {
		t.Errorf("old service not restored: exists=%v state=%v", fx.svc.exists, fx.svc.state)
	}
	if fx.svc.spec.ExecutablePath != oldSpec.ExecutablePath {
		t.Errorf("service rolled back to %q, want old %q", fx.svc.spec.ExecutablePath, oldSpec.ExecutablePath)
	}
	if got := fx.reg.snapshot(); !reflect.DeepEqual(got, oldReg) {
		t.Errorf("registry rollback = %v, want old %v", got, oldReg)
	}
	if _, statErr := os.Stat(filepath.Join(fx.inst.InstallRoot(), "1.0.0")); !os.IsNotExist(statErr) {
		t.Errorf("new version directory should be removed on rollback")
	}
	if _, statErr := os.Stat(oldDir); statErr != nil {
		t.Errorf("old version directory missing after rollback: %v", statErr)
	}
	if got := listDirNames(t, fx.inst.InstallRoot()); !reflect.DeepEqual(got, []string{"0.9.0"}) {
		t.Errorf("install root after rollback = %v, want [0.9.0]", got)
	}
	// Order: stop old, register new, start new fails, register old, start old succeeds.
	ev := fx.svc.events
	if len(ev) != 5 || ev[0] != "stop" || ev[3] != "register:"+oldSpec.ExecutablePath || ev[4] != "start" {
		t.Errorf("rollback events = %v", ev)
	}
}

func TestInstallRegisterFailureRestoresOldService(t *testing.T) {
	fx := newInstallFixture(t)
	oldDir := fx.seedOld(t, "0.9.0", true, "S-1-5-21-1111-2222-3333-1001")
	oldSpec := fx.svc.spec
	oldReg := fx.reg.snapshot()
	fx.svc.registerErrs = []error{errors.New("UpdateConfig access denied"), nil}
	err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1002")
	if err == nil || !strings.Contains(err.Error(), "register service") {
		t.Fatalf("Install err = %v", err)
	}
	if fx.svc.spec.ExecutablePath != oldSpec.ExecutablePath || fx.svc.state != ServiceRunning {
		t.Errorf("old service not restored: spec=%q state=%v", fx.svc.spec.ExecutablePath, fx.svc.state)
	}
	if got := fx.reg.snapshot(); !reflect.DeepEqual(got, oldReg) {
		t.Errorf("registry changed on register failure: %v", got)
	}
	if _, statErr := os.Stat(filepath.Join(fx.inst.InstallRoot(), "1.0.0")); !os.IsNotExist(statErr) {
		t.Error("new version dir should not remain after register failure")
	}
	if _, statErr := os.Stat(oldDir); statErr != nil {
		t.Errorf("old dir missing: %v", statErr)
	}
}

func TestInstallSameVersionStartFailureRestoresPreviousFiles(t *testing.T) {
	fx := newInstallFixture(t)
	oldDir := fx.seedOld(t, "1.0.0", true, "S-1-5-21-1111-2222-3333-1001")
	oldReg := fx.reg.snapshot()
	fx.svc.startErrs = []error{errors.New("start failed"), nil}
	if err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1002"); err == nil {
		t.Fatal("expected install failure")
	}
	if got := readFileString(t, filepath.Join(oldDir, "gamelink-vlan-helper.exe")); got != "old-1.0.0-helper-exe" {
		t.Errorf("previous binary content not restored: %q", got)
	}
	if got := fx.reg.snapshot(); !reflect.DeepEqual(got, oldReg) {
		t.Errorf("registry not restored: %v", got)
	}
	if fx.svc.state != ServiceRunning {
		t.Errorf("old service not restarted: %v", fx.svc.state)
	}
	if got := listDirNames(t, fx.inst.InstallRoot()); !reflect.DeepEqual(got, []string{"1.0.0"}) {
		t.Errorf("backup/staging leftovers: %v", got)
	}
}

func TestInstallCopyFailureRestartsOldServiceWithoutChanges(t *testing.T) {
	fx := newInstallFixture(t)
	oldDir := fx.seedOld(t, "0.9.0", true, "S-1-5-21-1111-2222-3333-1001")
	oldReg := fx.reg.snapshot()
	// Remove a required file from the source to force the copy stage to fail.
	if err := os.Remove(filepath.Join(fx.src, "wintun.dll")); err != nil {
		t.Fatal(err)
	}
	err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1002")
	if err == nil || !strings.Contains(err.Error(), "copy package files") {
		t.Fatalf("Install err = %v, want copy failure", err)
	}
	if got := fx.reg.snapshot(); !reflect.DeepEqual(got, oldReg) {
		t.Errorf("registry changed on copy failure: %v", got)
	}
	if fx.svc.state != ServiceRunning || fx.svc.spec.ExecutablePath != filepath.Join(oldDir, "gamelink-vlan-helper.exe") {
		t.Errorf("old service not running after copy failure: state=%v spec=%q", fx.svc.state, fx.svc.spec.ExecutablePath)
	}
	if !reflect.DeepEqual(fx.svc.events, []string{"stop", "start"}) {
		t.Errorf("events = %v, want stop then restart old", fx.svc.events)
	}
	if _, statErr := os.Stat(filepath.Join(fx.inst.InstallRoot(), "1.0.0")); !os.IsNotExist(statErr) {
		t.Error("new version dir should not exist")
	}
	if got := listDirNames(t, fx.inst.InstallRoot()); !reflect.DeepEqual(got, []string{"0.9.0"}) {
		t.Errorf("staging leftovers: %v", got)
	}
}

func TestInstallRequiresAdminAndValidSIDAndSource(t *testing.T) {
	fx := newInstallFixture(t)
	fx.inst.Env.IsAdmin = func() bool { return false }
	if err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1001"); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin Install err = %v, want ErrAdminRequired", err)
	}
	if len(fx.svc.events) != 0 || fx.reg.sets != 0 || fx.clean.calls != 0 {
		t.Error("non-admin install must not touch service/registry/cleanup")
	}
	if err := fx.inst.Uninstall(context.Background()); !errors.Is(err, ErrAdminRequired) {
		t.Fatalf("non-admin Uninstall err = %v, want ErrAdminRequired", err)
	}

	fx.inst.Env.IsAdmin = func() bool { return true }
	for _, bad := range []string{"", "Everyone", "S-1-5-21-abc", "S-1-1-0", "S-1-5-18", "S-1-5-32-544", "S-1-5-32-545", "S-2-5-21-1", "S-1-5-21-4294967296", " S-1-5-21-1-2-3-4"} {
		if err := fx.inst.Install(context.Background(), bad); err == nil {
			t.Errorf("Install accepted invalid SID %q", bad)
		}
	}
	if len(fx.svc.events) != 0 {
		t.Errorf("invalid SID must not touch SCM: %v", fx.svc.events)
	}
	// Version and source validation.
	badVer := NewInstaller(fx.inst.Env, "../evil", fx.src, fx.pf)
	if err := badVer.Install(context.Background(), "S-1-5-21-1111-2222-3333-1001"); err == nil {
		t.Error("traversal version must be rejected")
	}
	badPF := NewInstaller(fx.inst.Env, "1.0.0", fx.src, "relative/path")
	if err := badPF.Install(context.Background(), "S-1-5-21-1111-2222-3333-1001"); err == nil {
		t.Error("non-absolute ProgramFiles must be rejected")
	}
	missingSrc := NewInstaller(fx.inst.Env, "1.0.0", filepath.Join(t.TempDir(), "missing"), fx.pf)
	if err := missingSrc.Install(context.Background(), "S-1-5-21-1111-2222-3333-1001"); err == nil {
		t.Error("missing source dir must be rejected")
	}
	if len(fx.svc.events) != 0 {
		t.Errorf("validation failures touched SCM: %v", fx.svc.events)
	}
}

func TestCopyPackageFilesRejectsNonRegularRequiredAndSkipsOptional(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	writePackageFiles(t, src, "x")
	// Optional file absent is fine.
	if err := os.Remove(filepath.Join(src, "README.txt")); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dst")
	if err := copyPackageFiles(src, dst); err != nil {
		t.Fatalf("copyPackageFiles: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "README.txt")); !os.IsNotExist(err) {
		t.Error("absent optional file should not be created")
	}
	if _, err := os.Stat(filepath.Join(dst, "unexpected.txt")); !os.IsNotExist(err) {
		t.Error("unexpected file copied")
	}
	// A required entry that is a directory is rejected.
	src2 := filepath.Join(root, "src2")
	writePackageFiles(t, src2, "x")
	_ = os.Remove(filepath.Join(src2, "wintun.dll"))
	if err := os.Mkdir(filepath.Join(src2, "wintun.dll"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyPackageFiles(src2, filepath.Join(root, "dst2")); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("directory wintun.dll err = %v", err)
	}
}

func TestValidateSIDSyntax(t *testing.T) {
	valid := []string{
		"S-1-5-21-1111-2222-3333-1001",
		"S-1-5-21-111111111-222222222-333333333-1001",
		"S-1-12-1-1111-2222-3333-1001",
		"S-1-5-21-0-0-0-500",
	}
	for _, sid := range valid {
		if err := ValidateSIDSyntax(sid); err != nil {
			t.Errorf("valid SID %q rejected: %v", sid, err)
		}
	}
	invalid := []string{
		"", "S-1", "S-1-5", "S-1-5-", "S-1-5-21--1", "S-1-5-21-01", "S-1-5-21-abc",
		"S-1-5-21-4294967296", "S-2-5-21-1", "s-1-5-21-1", "S-1-5-21-1-2-3-4-5-6-7-8-9-10-11-12-13-14-15-16",
		"S-1-1-0", "S-1-5-11", "S-1-5-18", "S-1-5-32-544", "S-1-5-32-545", strings.Repeat("S", 200),
	}
	for _, sid := range invalid {
		if err := ValidateSIDSyntax(sid); err == nil {
			t.Errorf("invalid SID %q accepted", sid)
		}
	}
}

func TestUninstallIdempotentRemovesOnlyManagedResources(t *testing.T) {
	fx := newInstallFixture(t)
	// Unrelated files: inside Program Files\GameLink and a user extension dir.
	other := filepath.Join(fx.pf, "GameLink", "other-extension.txt")
	userDir := filepath.Join(filepath.Dir(fx.src), "user-data", "keep.txt")
	for _, p := range []string{other, userDir} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1001"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	// Also leave a fake old version dir under our root to prove cleanup scope.
	stale := filepath.Join(fx.inst.InstallRoot(), "0.8.0")
	writePackageFiles(t, stale, "stale")
	if err := fx.inst.Uninstall(context.Background()); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if fx.svc.exists || fx.svc.state != ServiceNotFound {
		t.Errorf("service still exists after uninstall: exists=%v state=%v", fx.svc.exists, fx.svc.state)
	}
	if _, err := os.Stat(fx.inst.InstallRoot()); !os.IsNotExist(err) {
		t.Errorf("managed install root still exists after uninstall")
	}
	if got := fx.reg.snapshot(); len(got) != 0 {
		t.Errorf("registration values remain: %v", got)
	}
	if readFileString(t, other) != "keep" || readFileString(t, userDir) != "keep" {
		t.Error("uninstall touched unrelated/user files")
	}
	if readFileString(t, filepath.Join(fx.src, "gamelink-vlan-helper.exe")) == "" {
		t.Error("user extension source directory must not be deleted by helper uninstall")
	}
	if fx.clean.calls != 2 { // once during install, once during uninstall
		t.Errorf("cleanup calls = %d, want 2", fx.clean.calls)
	}
	// Second uninstall is a successful no-op (idempotent) and still attempts cleanup.
	if err := fx.inst.Uninstall(context.Background()); err != nil {
		t.Fatalf("second Uninstall: %v", err)
	}
	if fx.clean.calls != 3 {
		t.Errorf("uninstall retry cleanup calls = %d, want 3", fx.clean.calls)
	}
	// Fresh machine with nothing installed: Uninstall succeeds.
	fx2 := newInstallFixture(t)
	if err := fx2.inst.Uninstall(context.Background()); err != nil {
		t.Fatalf("Uninstall on clean machine: %v", err)
	}
}

func TestUninstallContinuesAndReportsIncomplete(t *testing.T) {
	fx := newInstallFixture(t)
	if err := fx.inst.Install(context.Background(), "S-1-5-21-1111-2222-3333-1001"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	fx.clean.err = errors.New("firewall rule removal denied")
	fx.svc.deleteErrs = []error{errors.New("service marked for deletion")}
	err := fx.inst.Uninstall(context.Background())
	if err == nil {
		t.Fatal("Uninstall should report incomplete cleanup")
	}
	msg := err.Error()
	for _, want := range []string{"uninstall incomplete", "delete service: service marked for deletion", "remove firewall rules and virtual adapter: firewall rule removal denied"} {
		if !strings.Contains(msg, want) {
			t.Errorf("uninstall error missing %q: %s", want, msg)
		}
	}
	// Steps after failures were still attempted.
	if got := fx.reg.snapshot(); len(got) != 0 {
		t.Errorf("registration should still be removed despite earlier failures: %v", got)
	}
	if _, err := os.Stat(fx.inst.InstallRoot()); !os.IsNotExist(err) {
		t.Error("install directory should still be removed despite service delete failure")
	}
	// Retry after fixing the transient errors succeeds.
	fx.clean.err = nil
	if err := fx.inst.Uninstall(context.Background()); err != nil {
		t.Fatalf("retry Uninstall: %v", err)
	}
}

func TestRegistryValuesUseContractNames(t *testing.T) {
	vals := registryValues("S-1-5-21-1-2-3-4", "1.0.0", `C:\Program Files\GameLink\Extensions\virtual-lan\1.0.0`)
	want := map[string]string{
		"AllowedUserSid":   "S-1-5-21-1-2-3-4",
		"InstalledVersion": "1.0.0",
		"InstallDir":       `C:\Program Files\GameLink\Extensions\virtual-lan\1.0.0`,
	}
	if !reflect.DeepEqual(vals, want) {
		t.Errorf("registry values = %v, want %v", vals, want)
	}
	if ServiceRegistryKey != `SOFTWARE\GameLink\VlanHelper` || ServiceDisplayName != "Game Link VLAN Helper" {
		t.Errorf("registration constants drift: key=%q display=%q", ServiceRegistryKey, ServiceDisplayName)
	}
	// Required file allowlist comes from the shared extmanifest contract.
	if !reflect.DeepEqual(extmanifest.VLANRequiredFiles(), []string{"extension.json", "gamelink-vlan-helper.exe", "wintun.dll", "LICENSE", "THIRD_PARTY_NOTICES.txt"}) {
		t.Errorf("extmanifest required files changed: %v", extmanifest.VLANRequiredFiles())
	}
}
