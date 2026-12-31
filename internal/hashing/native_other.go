//go:build !amd64 || purego

package hashing

import "hash"

// 非 amd64（或 purego 构建）没有 AVX2 汇编：注册表的原生构造函数全部返回 nil，
// NewState / NativeAlgorithms 自动回退 Go 标准库。
func newSHA224Native() hash.Hash { return nil }
func newSHA256Native() hash.Hash { return nil }
func newSHA384Native() hash.Hash { return nil }
func newSHA512Native() hash.Hash { return nil }
