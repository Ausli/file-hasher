//go:build amd64 && !purego && (linux || darwin)

package hashing

import (
	"syscall"
	"testing"
)

// newGuardPage 返回一页可读写内存，前后各有一页 PROT_NONE 保护页。
// 用于验证压缩函数/摘要状态机不会越过输入或 state 边界读写。
func newGuardPage(t *testing.T) []byte {
	t.Helper()
	pageSize := syscall.Getpagesize()
	mem, err := syscall.Mmap(-1, 0, 3*pageSize, syscall.PROT_NONE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatalf("mmap: %v", err)
	}
	if err := syscall.Mprotect(mem[pageSize:2*pageSize], syscall.PROT_READ|syscall.PROT_WRITE); err != nil {
		_ = syscall.Munmap(mem)
		t.Fatalf("mprotect: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(mem) })
	return mem[pageSize : 2*pageSize]
}
