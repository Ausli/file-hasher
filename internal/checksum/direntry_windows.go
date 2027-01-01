//go:build windows

package checksum

import "io/fs"

// dirEntrySize 返回目录项在枚举时已携带的文件大小。
// Windows 上 DirEntry.Info 直接来自目录枚举缓冲区，不产生额外 syscall。
func dirEntrySize(d fs.DirEntry) (int64, bool) {
	fi, err := d.Info()
	if err != nil || fi == nil {
		return 0, false
	}
	return fi.Size(), true
}
