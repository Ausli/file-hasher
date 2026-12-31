//go:build purego

package hashing

import (
	"hash"

	"github.com/Ausli/file-hasher/internal/blake3"
)

// newBLAKE3 返回 BLAKE3-256 状态：-tags purego 构建使用内置的纯 Go 子集，
// 不编译汇编与 cpuid。
func newBLAKE3() hash.Hash { return blake3.New(32, nil) }
