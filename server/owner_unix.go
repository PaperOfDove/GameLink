//go:build unix

package server

import (
	"errors"
	"os"
	"syscall"
)

// 包级变量是测试注入点（生产环境始终为默认实现；测试替换后以 t.Cleanup 还原）。
var (
	// statOriginalOwner 读取将被替换的已有目标文件的属主/属组（默认真实 os.Stat）。
	statOriginalOwner = statFileOwnerFromPath
	// chownReplacement 对同目录临时文件执行 fchown（uid/gid = 原文件属主/属组）。
	chownReplacement = func(f *os.File, uid, gid int) error { return f.Chown(uid, gid) }
)

// statFileOwnerFromPath 返回普通文件 path 的 POSIX uid/gid。
func statFileOwnerFromPath(path string) (uid, gid int, regular bool, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, false, err
	}
	if !info.Mode().IsRegular() {
		return 0, 0, false, nil
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false, errors.New("no POSIX uid/gid available from stat")
	}
	return int(st.Uid), int(st.Gid), true, nil
}

// fileOwnerFromFile 返回已打开文件当前的 POSIX uid/gid（fstat）。
func fileOwnerFromFile(f *os.File) (uid, gid int, err error) {
	info, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, errors.New("no POSIX uid/gid available from fstat")
	}
	return int(st.Uid), int(st.Gid), nil
}

// preserveOwner 在原子替换（rename）之前把临时文件的属主/属组设置为原目标文件的属主/属组，
// 使 root 执行 init --force / init --rotate-host-key（以及 state_file 覆盖写）时保留诸如
// server.json = root:gamelink(0640)、server.key.pem = gamelink:gamelink(0600) 的属主关系，
// 避免替换后变为 root:root 导致 gamelink 服务用户无法读取。
// 决策与回退策略见 preserveOwnerCore（owner.go）；调用顺序见 writeFileAtomic。
func preserveOwner(path string, tmp *os.File) error {
	return preserveOwnerCore(path, tmp, statOriginalOwner, fileOwnerFromFile, chownReplacement)
}
