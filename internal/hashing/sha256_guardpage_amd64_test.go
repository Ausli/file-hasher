//go:build amd64 && !purego && (windows || linux || darwin)

package hashing

import (
	"bytes"
	"crypto/sha256"
	"math/rand"
	"testing"
	"unsafe"
)

func digestSumBytes(data []byte) []byte {
	d := new(sha256AVX2Digest)
	d.Reset()
	d.Write(data)
	return d.Sum(nil)
}

// TestSHA256AVX2GuardPageDigest 把输入放在紧贴保护页的位置，覆盖所有长度 0..4096
// （末尾对齐保护页，起点自然覆盖 0..63 的所有非对齐偏移）、页首起始以及多种切分，
// 任何越过输入末尾/开头的读取都会触发访问违例。
func TestSHA256AVX2GuardPageDigest(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	page := newGuardPage(t)
	rand.New(rand.NewSource(101)).Read(page)
	ps := len(page)

	// 所有长度 0..页大小，末尾紧贴尾部保护页
	for n := 0; n <= ps; n++ {
		data := page[ps-n : ps]
		want := sha256.Sum256(data)
		if got := digestSumBytes(data); !bytes.Equal(got, want[:]) {
			t.Fatalf("len=%d end-at-guard: got %x want %x", n, got, want)
		}
	}

	// 起点紧贴前部保护页
	for _, n := range []int{0, 1, 55, 56, 63, 64, 65, 111, 112, 119, 120, 127, 128, 129, 191, 192, 193, 255, 256, 257, ps} {
		data := page[:n]
		want := sha256.Sum256(data)
		if got := digestSumBytes(data); !bytes.Equal(got, want[:]) {
			t.Fatalf("len=%d start-at-guard: got %x want %x", n, got, want)
		}
	}

	// 末尾贴保护页 + 多种切分（含零长度写入与跨块写入）
	for _, n := range []int{0, 1, 55, 56, 57, 63, 64, 65, 111, 112, 113, 119, 120, 121, 127, 128, 129, 191, 192, 193, 255, 256, 257, 511, 512, 513, 1000, ps} {
		data := page[ps-n : ps]
		want := sha256.Sum256(data)
		d := new(sha256AVX2Digest)
		d.Reset()
		for off := 0; off < len(data); {
			step := 1 + (off*7+n)%17
			if step > len(data)-off {
				step = len(data) - off
			}
			d.Write(nil)
			d.Write(data[off : off+step])
			off += step
		}
		if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
			t.Fatalf("len=%d chunked end-at-guard: got %x want %x", n, got, want)
		}
	}
}

// TestSHA256AVX2GuardPageDirect 直接调用压缩函数，验证：
//   - 1..64 块输入末尾紧贴保护页不越界读；
//   - 输入起点紧贴前部保护页不越界读；
//   - state 放在保护页边界（前后）不越界读写；
//   - 空/短/非 64 倍数输入（紧贴保护页）安全返回或只处理完整块。
func TestSHA256AVX2GuardPageDirect(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	dataPage := newGuardPage(t)
	statePage := newGuardPage(t)
	rand.New(rand.NewSource(102)).Read(dataPage)
	ps := len(dataPage)
	iv := [8]uint32{0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19}

	runAt := func(stateOff int, data []byte) [8]uint32 {
		st := (*[8]uint32)(unsafe.Pointer(&statePage[stateOff]))
		*st = iv
		sha256BlockAVX2(st, data)
		return *st
	}
	refOnHeap := func(data []byte) [8]uint32 {
		h := iv
		buf := append([]byte(nil), data...)
		sha256BlockAVX2(&h, buf)
		return h
	}

	// 1..64 块：数据末尾紧贴尾部保护页；state 分别紧贴前/后保护页
	for blocks := 1; blocks <= 64; blocks++ {
		data := dataPage[ps-blocks*64 : ps]
		ref := refOnHeap(data)
		if got := runAt(ps-32, data); got != ref {
			t.Fatalf("blocks=%d state-at-tail: got %x want %x", blocks, got, ref)
		}
		if got := runAt(0, data); got != ref {
			t.Fatalf("blocks=%d state-at-head: got %x want %x", blocks, got, ref)
		}
	}

	// 数据起点紧贴前部保护页
	for _, blocks := range []int{1, 2, 3, 4, 5, 17, 64} {
		data := dataPage[:blocks*64]
		ref := refOnHeap(data)
		if got := runAt(ps-32, data); got != ref {
			t.Fatalf("blocks=%d start-at-guard: got %x want %x", blocks, got, ref)
		}
	}

	// 短输入/非 64 倍数输入末尾紧贴保护页：不得越界读
	for _, n := range []int{0, 1, 2, 7, 31, 32, 63, 65, 127, 129, 130, 191, 193, 255, 257} {
		data := dataPage[ps-n : ps] // n=0 时指针指向保护页起点，但长度为 0，不应被读取
		full := data[:len(data)&^63]
		ref := iv
		if len(full) > 0 {
			ref = refOnHeap(full)
		}
		if got := runAt(ps-32, data); got != ref {
			t.Fatalf("len=%d short/unaligned: got %x want %x", n, got, ref)
		}
	}
}
