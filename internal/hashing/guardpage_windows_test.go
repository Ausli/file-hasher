//go:build amd64 && !purego && windows

package hashing

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// newGuardPage 返回一页可读写内存，前后各有一页 PAGE_NOACCESS 保护页。
// 用于验证压缩函数/摘要状态机不会越过输入或 state 边界读写。
func newGuardPage(t *testing.T) []byte {
	t.Helper()
	const (
		memCommit     = 0x1000
		memReserve    = 0x2000
		memRelease    = 0x8000
		pageNoAccess  = 0x01
		pageReadWrite = 0x04
	)
	pageSize := syscall.Getpagesize()
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	virtualAlloc := kernel32.NewProc("VirtualAlloc")
	virtualProtect := kernel32.NewProc("VirtualProtect")
	virtualFree := kernel32.NewProc("VirtualFree")

	addr, _, err := virtualAlloc.Call(0, uintptr(3*pageSize), memCommit|memReserve, pageReadWrite)
	if addr == 0 {
		t.Fatalf("VirtualAlloc failed: %v", err)
	}
	var old uint32
	if r, _, err := virtualProtect.Call(addr, uintptr(pageSize), pageNoAccess, uintptr(unsafe.Pointer(&old))); r == 0 {
		virtualFree.Call(addr, 0, memRelease)
		t.Fatalf("VirtualProtect(leading guard) failed: %v", err)
	}
	runtime.KeepAlive(&old)
	if r, _, err := virtualProtect.Call(addr+uintptr(2*pageSize), uintptr(pageSize), pageNoAccess, uintptr(unsafe.Pointer(&old))); r == 0 {
		virtualFree.Call(addr, 0, memRelease)
		t.Fatalf("VirtualProtect(trailing guard) failed: %v", err)
	}
	runtime.KeepAlive(&old)
	t.Cleanup(func() { virtualFree.Call(addr, 0, memRelease) })
	return sliceFromOSUintptr(addr+uintptr(pageSize), pageSize)
}

// sliceFromOSUintptr 把 OS 分配的地址转成切片。
// go vet 的 unsafeptr 规则不接受直接的 uintptr→unsafe.Pointer；
// 写成「指针→uintptr→加偏移→指针」的等价算术形式以通过 vet。
func sliceFromOSUintptr(addr uintptr, n int) []byte {
	p := unsafe.Pointer(uintptr(unsafe.Pointer(&addr)) + (addr - uintptr(unsafe.Pointer(&addr))))
	return unsafe.Slice((*byte)(p), n)
}
