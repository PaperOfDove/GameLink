//go:build !windows

package vlanhelper

import (
	"fmt"
	"io"
)

// Non-Windows builds are compile-only stubs for the root module and tests.
// They deliberately refuse every privileged or system-modifying operation.

func unsupportedStub(stdout, stderr io.Writer, what string) int {
	_ = stdout
	fmt.Fprintf(stderr, "gamelink-vlan-helper: %s is only available on Windows (this %s build is a stub; nothing was changed)\n", what, "non-Windows")
	return 1
}

func platformRunService(stdout, stderr io.Writer) int {
	return unsupportedStub(stdout, stderr, "service")
}
func platformInstall(sid string, stdout, stderr io.Writer) int {
	_ = sid
	return unsupportedStub(stdout, stderr, "install")
}
func platformUninstall(stdout, stderr io.Writer) int {
	return unsupportedStub(stdout, stderr, "uninstall")
}
func platformStatus(stdout, stderr io.Writer) int {
	return unsupportedStub(stdout, stderr, "status")
}
func platformCleanup(_, stderr io.Writer) int { return unsupportedStub(nil, stderr, "cleanup") }

// newPlatformListener and newPlatformBackend are intentionally absent on
// non-Windows: only the fakes in tests implement the interfaces there.
