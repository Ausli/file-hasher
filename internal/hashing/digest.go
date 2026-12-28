package hashing

import "encoding/binary"

// mdBuffer 是 Merkle–Damgård 摘要的公共输入缓冲与长度计数（SHA-224/256 与 SHA-384/512 共用）。
// x 取最大块长 128 字节；len 记录已写入的总字节数（用于填充时的位长度字段）。
type mdBuffer struct {
	x   [128]byte
	nx  int
	len uint64
}

func (b *mdBuffer) reset() {
	b.nx = 0
	b.len = 0
}

// mdWrite 把 p 增量喂给摘要：缓冲凑满 blockSize 或 p 里已有整块时调用 compress。
// 返回写入的字节数。
func mdWrite[S any](b *mdBuffer, st *S, p []byte, blockSize int, compress func(*S, []byte)) int {
	nn := len(p)
	b.len += uint64(nn)
	if b.nx > 0 {
		n := copy(b.x[b.nx:blockSize], p)
		b.nx += n
		if b.nx == blockSize {
			compress(st, b.x[:blockSize])
			b.nx = 0
		}
		p = p[n:]
	}
	if len(p) >= blockSize {
		n := len(p) &^ (blockSize - 1)
		compress(st, p[:n])
		p = p[n:]
	}
	if len(p) > 0 {
		b.nx = copy(b.x[:blockSize], p)
	}
	return nn
}

// mdPad 把缓冲区的剩余字节 + FIPS 180-4 填充（0x80 + 补零 + 大端位长度）写入 tmp
// （tmp 至少 2*blockSize 字节），返回需要压缩的 1~2 个块。
//
// 返回切片而不是回调：调用方直接把切片交给 //go:noescape 的压缩函数，
// 编译器能证明 tmp 不会逃逸，Sum 保持零堆分配。
// lenField 是长度字段的字节数：SHA-256 为 8；SHA-512 为 16（高 64 位 = 字节数 >> 61）。
func mdPad(b *mdBuffer, tmp []byte, blockSize, lenField int) (first, second []byte) {
	n := b.nx
	copy(tmp, b.x[:n])
	tmp[n] = 0x80
	padLen := blockSize
	if n > blockSize-lenField-1 {
		padLen = 2 * blockSize
	}
	if lenField == 8 {
		binary.BigEndian.PutUint64(tmp[padLen-8:], b.len<<3)
	} else {
		binary.BigEndian.PutUint64(tmp[padLen-16:], b.len>>61)
		binary.BigEndian.PutUint64(tmp[padLen-8:], b.len<<3)
	}
	first = tmp[:blockSize]
	if padLen == 2*blockSize {
		second = tmp[blockSize:padLen]
	}
	return first, second
}
