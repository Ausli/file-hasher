//go:build amd64 && !purego

package main

import (
	"encoding/binary"
	"hash"
	"sync"
)

//go:noescape
func cpuid(eax, ecx uint32) (a, b, c, d uint32)

//go:noescape
func xgetbv() (eax, edx uint32)

// sha256BlockAVX2 压缩 data 中完整的 64 字节块（len(data) 向下取整到 64 的倍数；
// 不足 64 字节时不做任何事）。调用方传入的切片必须覆盖这些完整块。
//
//go:noescape
func sha256BlockAVX2(state *[8]uint32, data []byte)

var (
	cpuFeatOnce  sync.Once
	hasAVX2BMI2  bool
	hasSHA256Ext bool
	hasSHA512Ext bool
)

func detectCPUFeatures() {
	maxLeaf, _, _, _ := cpuid(0, 0)
	if maxLeaf < 7 {
		return
	}
	_, _, c1, _ := cpuid(1, 0)
	const osxsave, avx = 1 << 27, 1 << 28
	if c1&osxsave == 0 || c1&avx == 0 {
		return
	}
	if xcr0, _ := xgetbv(); xcr0&0x6 != 0x6 { // XMM + YMM 状态
		return
	}
	a7, b7, _, _ := cpuid(7, 0)
	const avx2, bmi1, bmi2, sha = 1 << 5, 1 << 3, 1 << 8, 1 << 29
	hasAVX2BMI2 = b7&avx2 != 0 && b7&bmi1 != 0 && b7&bmi2 != 0
	hasSHA256Ext = b7&sha != 0
	// CPUID leaf 7 subleaf 1 EAX bit 0 = Intel SHA512 扩展（vsha512rnds2/msg1/msg2）。
	if a7 >= 1 {
		a71, _, _, _ := cpuid(7, 1)
		hasSHA512Ext = a71&1 != 0
	}
}

// cpuHasAVX2BMI2 报告 CPU + 操作系统是否支持 AVX2 + BMI1 + BMI2（不关心 SHA-NI）。
func cpuHasAVX2BMI2() bool {
	cpuFeatOnce.Do(detectCPUFeatures)
	return hasAVX2BMI2
}

// cpuHasSHA512Ext 报告 CPU 是否支持 Intel SHA512 扩展（vsha512rnds2/msg1/msg2）。
// Windows 自动模式在支持该扩展时会让 SHA384/SHA512 走 OpenSSL 的硬件汇编路径。
func cpuHasSHA512Ext() bool {
	cpuFeatOnce.Do(detectCPUFeatures)
	return hasSHA512Ext
}

// detectSHA256AVX2 判断是否可以用自研的 AVX2 压缩函数（SHA224/SHA256 共用）：
// 需要 AVX2 + BMI1 + BMI2、操作系统保存了 YMM 状态，并且没有 SHA-NI
// （有 SHA-NI 时 Go 标准库的 SHA-NI 汇编更快，交给它）。
func detectSHA256AVX2() bool {
	cpuFeatOnce.Do(detectCPUFeatures)
	return hasAVX2BMI2 && !hasSHA256Ext
}

// detectSHA224AVX2 与 SHA256 使用同一压缩函数与同一组 CPU 条件（SHA-NI 同样覆盖 SHA224）。
func detectSHA224AVX2() bool { return detectSHA256AVX2() }

// detectSHA512AVX2 判断是否可以用自研的 SHA512 AVX2 压缩函数（SHA384/SHA512 共用）：
// 需要 AVX2 + BMI1 + BMI2（不依赖 SHA-NI；Go 标准库的 SHA512 也只用到 AVX2）。
func detectSHA512AVX2() bool {
	cpuFeatOnce.Do(detectCPUFeatures)
	return hasAVX2BMI2
}

// sha224NativeAvailable / sha256NativeAvailable / sha384NativeAvailable / sha512NativeAvailable
// 报告对应算法是否走自研 AVX2 汇编（供 HASH_DEBUG 输出）。
func sha224NativeAvailable() bool { return detectSHA224AVX2() }
func sha256NativeAvailable() bool { return detectSHA256AVX2() }
func sha384NativeAvailable() bool { return detectSHA512AVX2() }
func sha512NativeAvailable() bool { return detectSHA512AVX2() }

// nativeHashAvailable 报告是否有任意 SHA-2 算法可走自研 AVX2 汇编。
func nativeHashAvailable() bool { return detectSHA256AVX2() || detectSHA512AVX2() }

// nativeAlgorithms 返回当前 CPU 上可走自研 AVX2 汇编的算法名（保持展示顺序）。
func nativeAlgorithms() []string {
	var out []string
	if detectSHA224AVX2() {
		out = append(out, "SHA224", "SHA256")
	}
	if detectSHA512AVX2() {
		out = append(out, "SHA384", "SHA512")
	}
	return out
}

// newSHA224Native 返回自研 AVX2 的 SHA224 hash.Hash；CPU 不支持时返回 nil。
func newSHA224Native() hash.Hash {
	if !detectSHA224AVX2() {
		return nil
	}
	d := new(sha256AVX2Digest)
	d.is224 = true
	d.Reset()
	return d
}

// newSHA256Native 返回自研 AVX2 的 SHA256 hash.Hash；CPU 不支持时返回 nil。
func newSHA256Native() hash.Hash {
	if !detectSHA256AVX2() {
		return nil
	}
	d := new(sha256AVX2Digest)
	d.Reset()
	return d
}

// newNativeHash 返回对应算法的自研 AVX2 hash.Hash；不支持该算法或 CPU 不支持时返回 nil。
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

var (
	sha256IV = [8]uint32{
		0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
		0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
	}
	sha224IV = [8]uint32{
		0xc1059ed8, 0x367cd507, 0x3070dd17, 0xf70e5939,
		0xffc00b31, 0x68581511, 0x64f98fa7, 0xbefa4fa4,
	}
)

// sha256AVX2Digest 是使用 sha256BlockAVX2 的 SHA224/SHA256 状态（FIPS 180-4 填充）。
type sha256AVX2Digest struct {
	h     [8]uint32
	x     [64]byte
	nx    int
	len   uint64
	is224 bool
}

func (d *sha256AVX2Digest) Reset() {
	if d.is224 {
		d.h = sha224IV
	} else {
		d.h = sha256IV
	}
	d.nx = 0
	d.len = 0
}

func (d *sha256AVX2Digest) Size() int {
	if d.is224 {
		return 28
	}
	return 32
}
func (d *sha256AVX2Digest) BlockSize() int { return 64 }

func (d *sha256AVX2Digest) Write(p []byte) (int, error) {
	nn := len(p)
	d.len += uint64(nn)
	if d.nx > 0 {
		n := copy(d.x[d.nx:], p)
		d.nx += n
		if d.nx == 64 {
			sha256BlockAVX2(&d.h, d.x[:])
			d.nx = 0
		}
		p = p[n:]
	}
	if len(p) >= 64 {
		n := len(p) &^ 63
		sha256BlockAVX2(&d.h, p[:n])
		p = p[n:]
	}
	if len(p) > 0 {
		d.nx = copy(d.x[:], p)
	}
	return nn, nil
}

// Sum 不改动 d 本身（在副本上做填充），与标准库 hash.Hash 的约定一致。
func (d *sha256AVX2Digest) Sum(in []byte) []byte {
	d0 := *d
	var tmp [128]byte
	n := d0.nx
	copy(tmp[:], d0.x[:n])
	tmp[n] = 0x80
	padLen := 64
	if n >= 56 {
		padLen = 128
	}
	binary.BigEndian.PutUint64(tmp[padLen-8:], d0.len<<3)
	if padLen == 128 {
		sha256BlockAVX2(&d0.h, tmp[:64])
		sha256BlockAVX2(&d0.h, tmp[64:])
	} else {
		sha256BlockAVX2(&d0.h, tmp[:64])
	}
	var out [32]byte
	for i, v := range d0.h {
		binary.BigEndian.PutUint32(out[i*4:], v)
	}
	size := 32
	if d.is224 {
		size = 28
	}
	return append(in, out[:size]...)
}
