//go:build amd64 && !purego && (windows || linux || darwin)

package hashing

import (
	"bytes"
	"crypto/sha256"
	"math/rand"
	"testing"
	"unsafe"
)

func sha512DigestSumBytes(is384 bool, data []byte) []byte {
	d := newTestSHA512Digest(is384)
	d.Write(data)
	return d.Sum(nil)
}

func sha224DigestSumBytes(data []byte) []byte {
	d := newTestSHA224Digest()
	d.Write(data)
	return d.Sum(nil)
}

// TestSHA512AVX2GuardPageDigest 把输入放在紧贴保护页的位置，覆盖 SHA512/SHA384
// 各种长度（末尾贴保护页、页首起始、多种切分），任何越界读取都会触发访问违例。
func TestSHA512AVX2GuardPageDigest(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	page := newGuardPage(t)
	rand.New(rand.NewSource(201)).Read(page)
	ps := len(page)

	for _, is384 := range []bool{false, true} {
		for n := 0; n <= ps; n++ {
			data := page[ps-n : ps]
			want := sha512StdlibSum(is384, data)
			if got := sha512DigestSumBytes(is384, data); !bytes.Equal(got, want) {
				t.Fatalf("is384=%v len=%d end-at-guard: got %x want %x", is384, n, got, want)
			}
		}
		for _, n := range []int{0, 1, 111, 112, 113, 119, 120, 127, 128, 129, 239, 240, 241, 255, 256, 257, 383, 384, 385, 511, 512, 513, ps} {
			if n > ps {
				continue
			}
			data := page[:n]
			want := sha512StdlibSum(is384, data)
			if got := sha512DigestSumBytes(is384, data); !bytes.Equal(got, want) {
				t.Fatalf("is384=%v len=%d start-at-guard: got %x want %x", is384, n, got, want)
			}
		}
		for _, n := range []int{0, 1, 111, 112, 113, 119, 120, 127, 128, 129, 239, 240, 241, 255, 256, 257, 511, 512, 513, 1000, ps} {
			if n > ps {
				continue
			}
			data := page[ps-n : ps]
			want := sha512StdlibSum(is384, data)
			d := newTestSHA512Digest(is384)
			for off := 0; off < len(data); {
				step := 1 + (off*7+n)%23
				if step > len(data)-off {
					step = len(data) - off
				}
				d.Write(nil)
				d.Write(data[off : off+step])
				off += step
			}
			if got := d.Sum(nil); !bytes.Equal(got, want) {
				t.Fatalf("is384=%v len=%d chunked end-at-guard: got %x want %x", is384, n, got, want)
			}
		}
	}
}

// TestSHA512AVX2GuardPageDirect 直接调用 SHA512 压缩函数：
// 数据/state 紧贴保护页边界读写不越界；短/非 128 倍数输入不越界读。
func TestSHA512AVX2GuardPageDirect(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	dataPage := newGuardPage(t)
	statePage := newGuardPage(t)
	rand.New(rand.NewSource(202)).Read(dataPage)
	ps := len(dataPage)
	iv := sha512IV

	runAt := func(stateOff int, data []byte) [8]uint64 {
		st := (*[8]uint64)(unsafe.Pointer(&statePage[stateOff]))
		*st = iv
		sha512BlockAVX2(st, data)
		return *st
	}
	refOnHeap := func(data []byte) [8]uint64 {
		h := iv
		buf := append([]byte(nil), data...)
		sha512BlockAVX2(&h, buf)
		return h
	}

	maxBlocks := ps / 128
	for blocks := 1; blocks <= maxBlocks; blocks++ {
		data := dataPage[ps-blocks*128 : ps]
		ref := refOnHeap(data)
		if got := runAt(ps-64, data); got != ref {
			t.Fatalf("blocks=%d state-at-tail: got %x want %x", blocks, got, ref)
		}
		if got := runAt(0, data); got != ref {
			t.Fatalf("blocks=%d state-at-head: got %x want %x", blocks, got, ref)
		}
	}

	for _, blocks := range []int{1, 2, 3, 4, 5, 17, 32} {
		if blocks > maxBlocks {
			continue
		}
		data := dataPage[:blocks*128]
		ref := refOnHeap(data)
		if got := runAt(ps-64, data); got != ref {
			t.Fatalf("blocks=%d start-at-guard: got %x want %x", blocks, got, ref)
		}
	}

	for _, n := range []int{0, 1, 2, 15, 16, 31, 63, 64, 127, 129, 130, 255, 257, 383, 385, 511, 513} {
		data := dataPage[ps-n : ps]
		full := data[:len(data)&^127]
		ref := iv
		if len(full) > 0 {
			ref = refOnHeap(full)
		}
		if got := runAt(ps-64, data); got != ref {
			t.Fatalf("len=%d short/unaligned: got %x want %x", n, got, ref)
		}
	}
}

// TestSHA224AVX2GuardPageDigest 覆盖 SHA224 摘要状态机贴保护页的读写边界。
func TestSHA224AVX2GuardPageDigest(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	page := newGuardPage(t)
	rand.New(rand.NewSource(203)).Read(page)
	ps := len(page)

	for n := 0; n <= ps; n++ {
		data := page[ps-n : ps]
		want := sha256.Sum224(data)
		if got := sha224DigestSumBytes(data); !bytes.Equal(got, want[:]) {
			t.Fatalf("len=%d end-at-guard: got %x want %x", n, got, want)
		}
	}
	for _, n := range []int{0, 1, 55, 56, 57, 63, 64, 65, 111, 112, 119, 120, 127, 128, 129, 255, 256, 257, ps} {
		if n > ps {
			continue
		}
		data := page[:n]
		want := sha256.Sum224(data)
		if got := sha224DigestSumBytes(data); !bytes.Equal(got, want[:]) {
			t.Fatalf("len=%d start-at-guard: got %x want %x", n, got, want)
		}
	}
	for _, n := range []int{0, 1, 55, 56, 57, 63, 64, 65, 111, 112, 119, 120, 127, 128, 129, 255, 256, 257, 511, 512, 513, 1000, ps} {
		if n > ps {
			continue
		}
		data := page[ps-n : ps]
		want := sha256.Sum224(data)
		d := newTestSHA224Digest()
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
