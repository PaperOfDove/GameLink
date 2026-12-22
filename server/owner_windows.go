//go:build windows

package server

import "os"

// preserveOwner 在 Windows 上为空操作：文件属主/ACL 由 Windows 安全描述符表达，不由 POSIX uid/gid
// 决定。原子替换后的新文件由执行 init 的用户（及其继承的目录 ACL）拥有；权限位仅保留 Go 的
// 只读位语义。跨平台行为说明见 owner_unix.go 与 writeFileAtomic。
func preserveOwner(string, *os.File) error { return nil }
