//go:build !amd64 || purego

package main

import "hash"

// 非 amd64（或 purego 构建）没有自研 AVX2 汇编，统一回退 Go 标准库。
func detectSHA256AVX2() bool { return false }

func sha256NativeAvailable() bool { return false }

func newSHA256Native() hash.Hash { return nil }
