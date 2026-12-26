package vlanhelper

import (
	"fmt"
	"io"
	"strings"
)

const cliUsage = `gamelink-vlan-helper - Game Link Virtual LAN helper/service

Usage:
  gamelink-vlan-helper.exe install --user-sid <SID>   Install or update the helper service (elevated / UAC)
  gamelink-vlan-helper.exe uninstall                  Stop and remove the helper service and its rules (elevated / UAC)
  gamelink-vlan-helper.exe service                    Service Control Manager entry point (not for interactive use)
  gamelink-vlan-helper.exe status                     Print the installed service/registration summary
  gamelink-vlan-helper.exe cleanup                    Remove orphaned virtual adapter/firewall rules (elevated / UAC)
  gamelink-vlan-helper.exe version                    Print helper version
  gamelink-vlan-helper.exe help                       Show this help
`

func parseUserSIDArgs(args []string) (string, error) {
	switch {
	case len(args) == 2 && args[0] == "--user-sid":
		return args[1], nil
	case len(args) == 1 && strings.HasPrefix(args[0], "--user-sid="):
		return strings.TrimPrefix(args[0], "--user-sid="), nil
	default:
		return "", fmt.Errorf("install requires exactly: --user-sid <SID>")
	}
}

// Main is the command-line entry point. It returns the process exit code.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, cliUsage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help", "/?":
		fmt.Fprint(stdout, cliUsage)
		return 0
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "gamelink-vlan-helper %s\n", helperVersion)
		return 0
	case "install":
		sid, err := parseUserSIDArgs(args[1:])
		if err != nil {
			fmt.Fprintf(stderr, "gamelink-vlan-helper: %v\n", err)
			return 2
		}
		return platformInstall(sid, stdout, stderr)
	case "uninstall":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "gamelink-vlan-helper: uninstall takes no arguments")
			return 2
		}
		return platformUninstall(stdout, stderr)
	case "service":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "gamelink-vlan-helper: service takes no arguments (it is started by the Service Control Manager)")
			return 2
		}
		return platformRunService(stdout, stderr)
	case "status":
		return platformStatus(stdout, stderr)
	case "cleanup":
		return platformCleanup(stdout, stderr)
	default:
		fmt.Fprintf(stderr, "gamelink-vlan-helper: unknown command %q\n\n%s", args[0], cliUsage)
		return 2
	}
}
