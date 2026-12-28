//go:build !amd64 || purego

package main

import "hash"

// 非 amd64（或 purego 构建）没有自研 AVX2 汇编，统一回退 Go 标准库。
func detectSHA224AVX2() bool { return false }
func detectSHA256AVX2() bool { return false }
func detectSHA512AVX2() bool { return false }
func cpuHasSHA512Ext() bool  { return false }

func sha224NativeAvailable() bool { return false }
func sha256NativeAvailable() bool { return false }
func sha384NativeAvailable() bool { return false }
func sha512NativeAvailable() bool { return false }

func nativeHashAvailable() bool      { return false }
func nativeAlgorithms() []string     { return nil }
func newSHA224Native() hash.Hash     { return nil }
func newSHA256Native() hash.Hash     { return nil }
func newSHA384Native() hash.Hash     { return nil }
func newSHA512Native() hash.Hash     { return nil }
func newNativeHash(string) hash.Hash { return nil }
