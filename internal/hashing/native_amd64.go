//go:build amd64 && !purego

package hashing

import "hash"

// detectSHA256AVX2 判断是否可以用翻译版 AVX2 压缩函数（SHA224/SHA256 共用）：
// 需要 AVX2 + BMI1 + BMI2、操作系统保存了 YMM 状态，并且没有 SHA-NI
// （有 SHA-NI 时 Go 标准库的 SHA-NI 汇编更快，交给它）。
func detectSHA256AVX2() bool {
	cpuFeatOnce.Do(detectCPUFeatures)
	return hasAVX2BMI2 && !hasSHA256Ext
}

// detectSHA224AVX2 与 SHA256 使用同一压缩函数与同一组 CPU 条件（SHA-NI 同样覆盖 SHA224）。
func detectSHA224AVX2() bool { return detectSHA256AVX2() }

// detectSHA512AVX2 判断是否可以用翻译版 SHA512 AVX2 压缩函数（SHA384/SHA512 共用）：
// 需要 AVX2 + BMI1 + BMI2（不依赖 SHA-NI；Go 标准库的 SHA512 也只用到 AVX2）。
func detectSHA512AVX2() bool {
	cpuFeatOnce.Do(detectCPUFeatures)
	return hasAVX2BMI2
}

// 以下构造函数登记在算法注册表的 newNative 字段上：CPU 不支持时返回 nil，
// NewState 会回退到标准库实现。

// newSHA224Native 返回翻译版 AVX2 的 SHA224 hash.Hash；CPU 不支持时返回 nil。
func newSHA224Native() hash.Hash {
	if !detectSHA224AVX2() {
		return nil
	}
	d := new(sha256AVX2Digest)
	d.is224 = true
	d.Reset()
	return d
}

// newSHA256Native 返回翻译版 AVX2 的 SHA256 hash.Hash；CPU 不支持时返回 nil。
func newSHA256Native() hash.Hash {
	if !detectSHA256AVX2() {
		return nil
	}
	d := new(sha256AVX2Digest)
	d.Reset()
	return d
}

// newSHA384Native 返回翻译版 AVX2 的 SHA384 hash.Hash；CPU 不支持时返回 nil。
func newSHA384Native() hash.Hash {
	if !detectSHA512AVX2() {
		return nil
	}
	d := new(sha512AVX2Digest)
	d.is384 = true
	d.Reset()
	return d
}

// newSHA512Native 返回翻译版 AVX2 的 SHA512 hash.Hash；CPU 不支持时返回 nil。
func newSHA512Native() hash.Hash {
	if !detectSHA512AVX2() {
		return nil
	}
	d := new(sha512AVX2Digest)
	d.Reset()
	return d
}
