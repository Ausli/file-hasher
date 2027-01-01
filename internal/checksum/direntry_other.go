//go:build !windows

package checksum

import "io/fs"

// dirEntrySize 在非 Windows 平台返回 false：DirEntry.Info 会触发逐个 lstat，
// 留给文件 worker 内并行 os.Stat，避免遍历阶段串行 stat 拖慢大目录。
func dirEntrySize(fs.DirEntry) (int64, bool) { return 0, false }
