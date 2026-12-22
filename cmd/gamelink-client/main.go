// Command gamelink-client 是客户端核心的测试/命令行入口（基础架构占位）。
// client-core 任务负责将其替换为完整实现（不依赖 GUI 的测试入口/CLI）。
package main

import (
	"fmt"
	"os"

	_ "github.com/game-link/game-link/client"
)

func main() {
	fmt.Fprintln(os.Stderr, "gamelink-client: 基础架构占位（stub）。客户端核心实现由 client-core 任务提供，协议见 docs/protocol.md。")
	os.Exit(2)
}
