//go:build amd64 && !purego

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"math/rand"
	"os"
	"testing"
)

func avx2Sum(t *testing.T, data []byte) string {
	t.Helper()
	d := new(sha256AVX2Digest)
	d.Reset()
	if _, err := d.Write(data); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(d.Sum(nil))
}

func TestSHA256AVX2KnownVectors(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	cases := []struct {
		in   string
		want string
	}{
		{"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"hello world\n", "a948904f2f0f479b8f8197694b30184b0d2ed1c1cd2a1ec0fb85d299a192a447"},
	}
	for _, c := range cases {
		if got := avx2Sum(t, []byte(c.in)); got != c.want {
			t.Errorf("sha256(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

// TestSHA256AVX2MatchesStdlib 覆盖各种长度、各种写入切分方式，
// 尤其是 64 字节块的奇数/偶数块（双块路径与单块路径）以及 55/56/64 字节填充边界。
func TestSHA256AVX2MatchesStdlib(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	rng := rand.New(rand.NewSource(1))
	sizes := []int{
		0, 1, 2, 3, 54, 55, 56, 57, 63, 64, 65, 111, 112, 119, 120, 127, 128, 129,
		183, 184, 191, 192, 193, 255, 256, 257, 319, 320, 321, 383, 384, 385,
		511, 512, 513, 1000, 4096, 65537, 1<<20 + 17, 3<<20 + 63,
	}
	for _, n := range sizes {
		data := make([]byte, n)
		rng.Read(data)
		want := sha256.Sum256(data)
		wantHex := hex.EncodeToString(want[:])

		if got := avx2Sum(t, data); got != wantHex {
			t.Fatalf("size %d single Write: got %s want %s", n, got, wantHex)
		}

		// 任意切分（覆盖缓冲内 nx 累积、跨块、整块直通）
		d := new(sha256AVX2Digest)
		d.Reset()
		for off := 0; off < n; {
			step := 1 + rng.Intn(200)
			if off+step > n {
				step = n - off
			}
			if _, err := d.Write(data[off : off+step]); err != nil {
				t.Fatal(err)
			}
			off += step
		}
		if got := hex.EncodeToString(d.Sum(nil)); got != wantHex {
			t.Fatalf("size %d chunked Write: got %s want %s", n, got, wantHex)
		}

		// Sum 不应改变状态：Sum 之后继续写，结果应与一次性写完整数据一致
		if n > 0 {
			d2 := new(sha256AVX2Digest)
			d2.Reset()
			half := n / 2
			d2.Write(data[:half])
			_ = d2.Sum(nil)
			d2.Write(data[half:])
			if got := hex.EncodeToString(d2.Sum(nil)); got != wantHex {
				t.Fatalf("size %d Sum-then-continue: got %s want %s", n, got, wantHex)
			}
		}
	}
}

// TestSHA256AVX2BlockDirect 直接调用压缩函数，验证连续多块（含奇数块）的链接正确。
func TestSHA256AVX2BlockDirect(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	rng := rand.New(rand.NewSource(2))
	for blocks := 1; blocks <= 9; blocks++ {
		data := make([]byte, blocks*64)
		rng.Read(data)
		h := [8]uint32{
			0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
			0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
		}
		sha256BlockAVX2(&h, data)
		// 用标准库对同样数据做无填充压缩不方便，改为比较完整消息：
		// 构造 64 字节块后按 SHA-256 填充再比一次完整摘要。
		full := append(append([]byte{}, data...), 0x80)
		for len(full)%64 != 56 {
			full = append(full, 0)
		}
		var lb [8]byte
		bits := uint64(blocks*64) << 3
		for i := 0; i < 8; i++ {
			lb[7-i] = byte(bits >> (8 * i))
		}
		full = append(full, lb[:]...)
		h2 := h
		// h 已经是 blocks*64 字节压缩后的中间状态，再压缩填充块
		sha256BlockAVX2(&h2, full[blocks*64:])
		var out [32]byte
		for i, v := range h2 {
			out[i*4] = byte(v >> 24)
			out[i*4+1] = byte(v >> 16)
			out[i*4+2] = byte(v >> 8)
			out[i*4+3] = byte(v)
		}
		want := sha256.Sum256(data)
		if !bytes.Equal(out[:], want[:]) {
			t.Fatalf("blocks=%d: got %x want %x", blocks, out, want)
		}
	}
}

func TestDetectSHA256AVX2(t *testing.T) {
	t.Logf("cpuHasAVX2BMI2=%v detectSHA256AVX2=%v", cpuHasAVX2BMI2(), detectSHA256AVX2())
	if detectSHA256AVX2() {
		if h := newSHA256Native(); h == nil {
			t.Fatal("detectSHA256AVX2 true but newSHA256Native returned nil")
		}
	}
}

// TestNewNativeStateMatchesStdlib 验证 newNativeState 与纯标准库在整条 computeHashes 链路上结果一致。
func TestNewNativeStateMatchesStdlib(t *testing.T) {
	data := make([]byte, 1<<20+12345)
	rand.New(rand.NewSource(3)).Read(data)
	p := t.TempDir() + "/native.bin"
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := computeHashes(p, supportedAlgorithms, 256<<10, newNativeState)
	if err != nil {
		t.Fatal(err)
	}
	want, err := computeHashes(p, supportedAlgorithms, 256<<10, newStdState)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d results, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].name != want[i].name || got[i].err != nil || got[i].hex != want[i].hex {
			t.Errorf("%s: got %s (err %v), want %s", want[i].name, got[i].hex, got[i].err, want[i].hex)
		}
	}
}

// TestSHA256AVX2UnalignedAndManyBlocks 验证非对齐切片与多块（含奇数块单块路径）的正确性。
func TestSHA256AVX2UnalignedAndManyBlocks(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	base := make([]byte, 64*1001+64)
	rand.New(rand.NewSource(11)).Read(base)
	for _, blocks := range []int{1, 2, 3, 4, 7, 8, 17, 1001} {
		for off := 0; off < 64; off++ {
			data := base[off : off+64*blocks]
			d := new(sha256AVX2Digest)
			d.Reset()
			d.Write(data)
			want := sha256.Sum256(data)
			if !bytes.Equal(d.Sum(nil), want[:]) {
				t.Fatalf("blocks=%d off=%d mismatch", blocks, off)
			}
		}
	}
	// 直接调用压缩函数：非对齐切片 + 1..33 块
	iv := [8]uint32{0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19}
	for blocks := 1; blocks <= 33; blocks++ {
		for off := 0; off < 8; off++ {
			data := base[off : off+64*blocks]
			h := iv
			sha256BlockAVX2(&h, data)
			// 数据长度是 64 的倍数，填充恒为 1 块
			var pad [64]byte
			pad[0] = 0x80
			bits := uint64(blocks*64) << 3
			for i := 0; i < 8; i++ {
				pad[56+i] = byte(bits >> (56 - 8*i))
			}
			sha256BlockAVX2(&h, pad[:])
			var out [32]byte
			for i, v := range h {
				out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
			}
			want := sha256.Sum256(data)
			if out != want {
				t.Fatalf("direct blocks=%d off=%d mismatch", blocks, off)
			}
		}
	}
}

// TestSHA256AVX2LargeLengthBoundary 验证长度字段跨 2^32 位（512 MiB）边界时的填充编码。
func TestSHA256AVX2LargeLengthBoundary(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	if testing.Short() {
		t.Skip("skipping 512 MiB boundary test in short mode")
	}
	chunk := make([]byte, 4<<20)
	rand.New(rand.NewSource(12)).Read(chunk)
	for _, total := range []int64{512 << 20, 512<<20 + 1} {
		d := new(sha256AVX2Digest)
		d.Reset()
		s := sha256.New()
		for rem := total; rem > 0; {
			n := int64(len(chunk))
			if n > rem {
				n = rem
			}
			d.Write(chunk[:n])
			s.Write(chunk[:n])
			rem -= n
		}
		got := hex.EncodeToString(d.Sum(nil))
		want := hex.EncodeToString(s.Sum(nil))
		if got != want {
			t.Fatalf("total=%d: got %s want %s", total, got, want)
		}
	}
}

func FuzzSHA256AVX2(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("abc"))
	f.Add(make([]byte, 55))
	f.Add(make([]byte, 56))
	f.Add(make([]byte, 64))
	f.Add(make([]byte, 128))
	f.Add(make([]byte, 129))
	f.Fuzz(func(t *testing.T, data []byte) {
		if !cpuHasAVX2BMI2() {
			t.Skip("CPU lacks AVX2/BMI2")
		}
		d := new(sha256AVX2Digest)
		d.Reset()
		rest := data
		for len(rest) > 0 {
			n := 1 + int(rest[0])%131
			if n > len(rest) {
				n = len(rest)
			}
			d.Write(rest[:n])
			rest = rest[n:]
		}
		want := sha256.Sum256(data)
		if !bytes.Equal(d.Sum(nil), want[:]) {
			t.Fatalf("mismatch for %d bytes", len(data))
		}
	})
}
