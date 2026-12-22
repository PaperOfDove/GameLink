// Command gamelink-server 是中继服务端可执行文件（基础架构占位）。
// server-core 任务负责将其替换为完整实现（init / run 等子命令）。
package main

import (
	"fmt"
	"os"

	_ "github.com/game-link/game-link/server"
)

func main() {
	fmt.Fprintln(os.Stderr, "gamelink-server: 基础架构占位（stub）。服务端实现由 server-core 任务提供，协议见 docs/protocol.md。")
	os.Exit(2)
}
