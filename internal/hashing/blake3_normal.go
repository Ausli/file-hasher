//go:build !purego

package hashing

import (
	"hash"

	"lukechampine.com/blake3"
)

// newBLAKE3 返回 BLAKE3-256 状态：正常构建使用上游模块（含 AVX2/AVX-512/NEON 汇编）。
func newBLAKE3() hash.Hash { return blake3.New(32, nil) }
