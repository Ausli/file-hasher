//go:build linux && amd64

package benchutil

import (
	"os"
	"syscall"
)

const posixFadvDontNeed = 4 // POSIX_FADV_DONTNEED

// DropFileCache 用 posix_fadvise(POSIX_FADV_DONTNEED) 驱逐 path 的页缓存。
// 返回 supported=false 表示平台不支持；当前仅 linux/amd64 实现。
func DropFileCache(path string) (supported bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return true, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return true, err
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), 0, uintptr(fi.Size()), posixFadvDontNeed, 0, 0)
	if errno != 0 {
		return true, errno
	}
	return true, nil
}
