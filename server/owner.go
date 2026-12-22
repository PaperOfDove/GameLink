package server

import (
	"errors"
	"fmt"
	"os"
)

// 属主保留的“决策核心”与平台无关：Unix 实现（owner_unix.go）提供真实的 stat/fchown 访问器，
// Windows 实现（owner_windows.go）为空操作。把决策逻辑抽到本文件后，可在任意平台（含 Windows）
// 通过注入的访问器单测失败/回退策略；Unix 构建下的 build-tag 测试再验证真实文件系统集成。
type (
	// ownerLookup 读取将被替换的已有文件的属主/属组。文件不存在时 err 满足 errors.Is(err, os.ErrNotExist)；
	// regular=false 表示目标不是普通文件。
	ownerLookup func(path string) (uid, gid int, regular bool, err error)
	// fileOwnerReader 返回已打开临时文件当前的属主/属组（fstat）。
	fileOwnerReader func(f *os.File) (uid, gid int, err error)
	// ownerChanger 对临时文件执行 fchown（uid/gid = 原文件属主/属组）。
	ownerChanger func(f *os.File, uid, gid int) error
)

// ownerPreserver 是 writeFileAtomic 调用的属主保留入口：生产环境为平台实现（owner_unix.go /
// owner_windows.go）；测试可替换它以在任意平台验证“保留失败 → 清理临时文件、原文件不变”的原子性。
var ownerPreserver = preserveOwner

// preserveOwnerCore 决定如何让临时文件 tmp 在 rename 替换 path 后保持原文件的属主/属组。
// 调用顺序由 writeFileAtomic 保证：写入数据 → preserveOwner（fchown）→ Chmod(perm) → Sync →
// Close → Rename；先 chown 再 chmod 可避免 chown 清除 setuid/setgid 位造成最终权限不确定。
//
// 策略：
//   - 原文件不存在（新建文件）：不 chown，属主为执行者；
//   - 原文件不是普通文件：不 chown（后续 rename 行为由文件系统决定）；
//   - 原文件为普通文件：chown(tmp, 原 uid, 原 gid)；
//   - chown 失败但 tmp 当前已是原 uid/gid（非 root 且原文件属主就是执行者时的无害情形）：视为成功；
//   - 其他 chown 失败：返回明确错误 → writeFileAtomic 清理临时文件并中止覆盖，原文件保持不变
//     （绝不静默产出属主错误的文件）。
func preserveOwnerCore(path string, tmp *os.File, lookup ownerLookup, current fileOwnerReader, chown ownerChanger) error {
	uid, gid, regular, err := lookup(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read original ownership of %q: %w", path, err)
	}
	if !regular {
		return nil
	}
	if chErr := chown(tmp, uid, gid); chErr != nil {
		if curUID, curGID, statErr := current(tmp); statErr == nil && curUID == uid && curGID == gid {
			return nil
		}
		return fmt.Errorf("cannot preserve owner %d:%d of %q on replacement file: %w (run as root or as the file owner, or fix ownership first; original file left unchanged)", uid, gid, path, chErr)
	}
	return nil
}
