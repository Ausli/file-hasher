//go:build amd64 && !purego

package hashing

import "encoding/binary"

// sha256BlockAVX2 压缩 data 中完整的 64 字节块（len(data) 向下取整到 64 的倍数；
// 不足 64 字节时不做任何事）。调用方传入的切片必须覆盖这些完整块。
//
//go:noescape
func sha256BlockAVX2(state *[8]uint32, data []byte)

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
	buf   mdBuffer
	is224 bool
}

func (d *sha256AVX2Digest) Reset() {
	if d.is224 {
		d.h = sha224IV
	} else {
		d.h = sha256IV
	}
	d.buf.reset()
}

func (d *sha256AVX2Digest) Size() int {
	if d.is224 {
		return 28
	}
	return 32
}
func (d *sha256AVX2Digest) BlockSize() int { return 64 }

func (d *sha256AVX2Digest) Write(p []byte) (int, error) {
	return mdWrite(&d.buf, &d.h, p, 64, sha256BlockAVX2), nil
}

// Sum 不改动 d 本身（在副本上做填充），与标准库 hash.Hash 的约定一致。
func (d *sha256AVX2Digest) Sum(in []byte) []byte {
	d0 := *d
	var tmp [128]byte
	b1, b2 := mdPad(&d0.buf, tmp[:], 64, 8)
	sha256BlockAVX2(&d0.h, b1)
	if b2 != nil {
		sha256BlockAVX2(&d0.h, b2)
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
