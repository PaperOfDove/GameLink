//go:build windows

package vlanhelper

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWintunProviderFailsCleanlyWhenDLLMissingOrInvalid(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist", "wintun.dll")
	p := newWintunProvider(missing)
	if _, err := p.Open("GameLink VLAN"); err == nil {
		t.Fatal("Open should fail when official wintun.dll is absent")
	} else if !strings.Contains(err.Error(), "wintun.dll") {
		t.Errorf("error should name wintun.dll: %v", err)
	}
	// Orphan cleanup tolerates a missing DLL (adapter removal is done through
	// the PowerShell adapter remover in Engine.CleanupOrphans).
	if err := p.CleanupOrphans(context.Background()); err != nil {
		t.Errorf("CleanupOrphans with missing DLL = %v, want nil", err)
	}
	// A relative path is rejected before LoadLibrary.
	rel := newWintunProvider("wintun.dll")
	if _, err := rel.Open("GameLink VLAN"); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Errorf("relative dll path error = %v", err)
	}
	// A bogus DLL file fails cleanly (no driver is installed).
	bogus := filepath.Join(t.TempDir(), "wintun.dll")
	if err := os.WriteFile(bogus, []byte("not a PE file"), 0o644); err != nil {
		t.Fatal(err)
	}
	bp := newWintunProvider(bogus)
	if _, err := bp.Open("GameLink VLAN"); err == nil {
		t.Fatal("Open should fail for a non-PE wintun.dll")
	}
}
