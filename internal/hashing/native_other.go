//go:build !amd64 || purego

package hashing

import "hash"

// 非 amd64（或 purego 构建）没有 AVX2 汇编，统一回退 Go 标准库。
func detectSHA224AVX2() bool { return false }
func detectSHA256AVX2() bool { return false }
func detectSHA512AVX2() bool { return false }

// NativeAvailable 报告是否有任意 SHA-2 算法可走 AVX2 汇编（非 amd64 恒为 false）。
func NativeAvailable() bool { return false }

// NativeAlgorithms 返回当前 CPU 上可走 AVX2 汇编的算法名（非 amd64 恒为 nil）。
func NativeAlgorithms() []string { return nil }

func newSHA224Native() hash.Hash     { return nil }
func newSHA256Native() hash.Hash     { return nil }
func newSHA384Native() hash.Hash     { return nil }
func newSHA512Native() hash.Hash     { return nil }
func newNativeHash(string) hash.Hash { return nil }
