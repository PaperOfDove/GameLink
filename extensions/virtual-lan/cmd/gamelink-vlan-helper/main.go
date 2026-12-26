// Command gamelink-vlan-helper is the independent Windows extension helper and
// GameLinkVlanHelper service executable. It is never linked into GameLink.exe.
package main

import (
	"os"

	"github.com/game-link/game-link/extensions/virtual-lan/helper"
)

func main() {
	os.Exit(vlanhelper.Main(os.Args[1:], os.Stdout, os.Stderr))
}
