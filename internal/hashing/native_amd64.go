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

// NativeAvailable 报告是否有任意 SHA-2 算法可走 AVX2 汇编。
func NativeAvailable() bool { return detectSHA256AVX2() || detectSHA512AVX2() }

// NativeAlgorithms 返回当前 CPU 上可走 AVX2 汇编的算法名（保持展示顺序）。
func NativeAlgorithms() []string {
	var out []string
	if detectSHA224AVX2() {
		out = append(out, "SHA224", "SHA256")
	}
	if detectSHA512AVX2() {
		out = append(out, "SHA384", "SHA512")
	}
	return out
}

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

// newNativeHash 返回对应算法的翻译版 AVX2 hash.Hash；不支持该算法或 CPU 不支持时返回 nil。
func newNativeHash(name string) hash.Hash {
	switch name {
	case "SHA224":
		return newSHA224Native()
	case "SHA256":
		return newSHA256Native()
	case "SHA384":
		return newSHA384Native()
	case "SHA512":
		return newSHA512Native()
	}
	return nil
}
