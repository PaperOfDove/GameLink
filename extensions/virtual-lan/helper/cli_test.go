package vlanhelper

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

func TestParseUserSIDArgs(t *testing.T) {
	cases := []struct {
		args []string
		want string
		ok   bool
	}{
		{[]string{"--user-sid", "S-1-5-21-1-2-3-4"}, "S-1-5-21-1-2-3-4", true},
		{[]string{"--user-sid=S-1-5-21-1-2-3-4"}, "S-1-5-21-1-2-3-4", true},
		{[]string{"--user-sid"}, "", false},
		{[]string{"--user-sid", "S-1", "extra"}, "", false},
		{[]string{"--other", "S-1"}, "", false},
		{[]string{}, "", false},
	}
	for _, tc := range cases {
		got, err := parseUserSIDArgs(tc.args)
		if tc.ok != (err == nil) || got != tc.want {
			t.Errorf("parseUserSIDArgs(%v) = %q, %v; want %q ok=%v", tc.args, got, err, tc.want, tc.ok)
		}
	}
}

func TestMainVersionHelpAndUsageErrors(t *testing.T) {
	runMain := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := Main(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	code, out, errb := runMain("version")
	if code != 0 || !strings.Contains(out, "gamelink-vlan-helper "+helperVersion) || errb != "" {
		t.Errorf("version: code=%d out=%q err=%q", code, out, errb)
	}
	for _, arg := range []string{"help", "--help", "-h"} {
		code, out, errb = runMain(arg)
		if code != 0 || !strings.Contains(out, "Usage:") || !strings.Contains(out, "install --user-sid <SID>") || !strings.Contains(out, "uninstall") || errb != "" {
			t.Errorf("%s: code=%d out=%q err=%q", arg, code, out, errb)
		}
	}
	code, out, errb = runMain()
	if code != 2 || out != "" || !strings.Contains(errb, "Usage:") {
		t.Errorf("no args: code=%d out=%q err=%q", code, out, errb)
	}
	code, _, errb = runMain("frobnicate")
	if code != 2 || !strings.Contains(errb, `unknown command "frobnicate"`) || !strings.Contains(errb, "Usage:") {
		t.Errorf("unknown command: code=%d err=%q", code, errb)
	}
	for _, args := range [][]string{
		{"install"},
		{"install", "--user-sid"},
		{"install", "--user-sid", "S-1", "extra"},
		{"install", "--bogus", "S-1"},
		{"uninstall", "--force"},
		{"service", "extra"},
	} {
		code, _, errb = runMain(args...)
		if code != 2 || errb == "" {
			t.Errorf("args %v: code=%d err=%q, want usage error exit 2", args, code, errb)
		}
	}
}

func TestMainNonWindowsStubRefusesPrivilegedCommands(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows stub behavior is only observable on other GOOS builds")
	}
	for _, args := range [][]string{
		{"install", "--user-sid", "S-1-5-21-1-2-3-4"},
		{"uninstall"},
		{"service"},
		{"status"},
		{"cleanup"},
	} {
		var out, errb bytes.Buffer
		code := Main(args, &out, &errb)
		if code != 1 || !strings.Contains(errb.String(), "only available on Windows") {
			t.Errorf("stub %v: code=%d out=%q err=%q", args, code, out.String(), errb.String())
		}
	}
}
