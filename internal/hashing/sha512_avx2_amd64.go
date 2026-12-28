//go:build amd64 && !purego

package hashing

import "encoding/binary"

// sha512BlockAVX2 压缩 data 中完整的 128 字节块（len(data) 向下取整到 128 的倍数；
// 不足 128 字节时不做任何事）。调用方传入的切片必须覆盖这些完整块。
//
//go:noescape
func sha512BlockAVX2(state *[8]uint64, data []byte)

var (
	sha512IV = [8]uint64{
		0x6a09e667f3bcc908, 0xbb67ae8584caa73b, 0x3c6ef372fe94f82b, 0xa54ff53a5f1d36f1,
		0x510e527fade682d1, 0x9b05688c2b3e6c1f, 0x1f83d9abfb41bd6b, 0x5be0cd19137e2179,
	}
	sha384IV = [8]uint64{
		0xcbbb9d5dc1059ed8, 0x629a292a367cd507, 0x9159015a3070dd17, 0x152fecd8f70e5939,
		0x67332667ffc00b31, 0x8eb44a8768581511, 0xdb0c2e0d64f98fa7, 0x47b5481dbefa4fa4,
	}
)

// sha512AVX2Digest 是使用 sha512BlockAVX2 的 SHA384/SHA512 状态（FIPS 180-4 填充）。
type sha512AVX2Digest struct {
	h     [8]uint64
	buf   mdBuffer
	is384 bool
}

func (d *sha512AVX2Digest) Reset() {
	if d.is384 {
		d.h = sha384IV
	} else {
		d.h = sha512IV
	}
	d.buf.reset()
}

func (d *sha512AVX2Digest) Size() int {
	if d.is384 {
		return 48
	}
	return 64
}
func (d *sha512AVX2Digest) BlockSize() int { return 128 }

func (d *sha512AVX2Digest) Write(p []byte) (int, error) {
	return mdWrite(&d.buf, &d.h, p, 128, sha512BlockAVX2), nil
}

// Sum 不改动 d 本身（在副本上做填充），与标准库 hash.Hash 的约定一致。
func (d *sha512AVX2Digest) Sum(in []byte) []byte {
	d0 := *d
	var tmp [256]byte
	b1, b2 := mdPad(&d0.buf, tmp[:], 128, 16)
	sha512BlockAVX2(&d0.h, b1)
	if b2 != nil {
		sha512BlockAVX2(&d0.h, b2)
	}
	var out [64]byte
	for i, v := range d0.h {
		binary.BigEndian.PutUint64(out[i*8:], v)
	}
	size := 64
	if d.is384 {
		size = 48
	}
	return append(in, out[:size]...)
}
