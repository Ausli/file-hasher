//go:build amd64 && !purego

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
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

// TestSHA256AVX2BlockBoundary 检查压缩函数对长度边界的处理：
// 空输入/短输入不改 state 且不读输入；非 64 倍数长度只处理完整块；
// 同时覆盖块数在 16/32/64/128 附近的配对循环边界。
func TestSHA256AVX2BlockBoundary(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	iv := [8]uint32{0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19}

	// nil 与 0..63 字节：必须是无操作（不读取输入）
	for _, n := range []int{0, 1, 2, 7, 31, 32, 63} {
		var data []byte
		if n > 0 {
			data = make([]byte, n)
			rand.New(rand.NewSource(int64(100 + n))).Read(data)
		}
		h := iv
		sha256BlockAVX2(&h, data)
		if h != iv {
			t.Fatalf("len=%d: state changed: %x", n, h)
		}
	}
	h := iv
	sha256BlockAVX2(&h, nil)
	if h != iv {
		t.Fatal("nil slice: state changed")
	}

	// 非 64 倍数：只处理 floor(len/64) 个完整块
	base := make([]byte, 130*64+17)
	rand.New(rand.NewSource(77)).Read(base)
	for _, n := range []int{64, 65, 127, 128, 129, 130, 191, 192, 193, 255, 256, 257} {
		data := base[:n]
		full := n &^ 63
		got := iv
		sha256BlockAVX2(&got, data)
		want := iv
		sha256BlockAVX2(&want, data[:full])
		if got != want {
			t.Fatalf("len=%d: got %x want %x", n, got, want)
		}
	}

	// 块数边界：直接压缩后接填充块，与标准库完整摘要对比
	for _, blocks := range []int{1, 2, 3, 4, 5, 15, 16, 17, 31, 32, 33, 63, 64, 65, 127, 128, 129} {
		data := base[:blocks*64]
		h := iv
		sha256BlockAVX2(&h, data)
		var pad [64]byte
		pad[0] = 0x80
		binary.BigEndian.PutUint64(pad[56:], uint64(blocks*64)<<3)
		sha256BlockAVX2(&h, pad[:])
		var out [32]byte
		for i, v := range h {
			binary.BigEndian.PutUint32(out[i*4:], v)
		}
		want := sha256.Sum256(data)
		if out != want {
			t.Fatalf("blocks=%d: got %x want %x", blocks, out, want)
		}
	}
}

// TestSHA256AVX2DigestExhaustiveSplits 穷举 0..200 字节的所有二段切分、
// 逐字节写入、零长度写入与中途 Sum 的不变性。
func TestSHA256AVX2DigestExhaustiveSplits(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 200)
	rand.New(rand.NewSource(21)).Read(data)
	for n := 0; n <= len(data); n++ {
		sub := data[:n]
		want := sha256.Sum256(sub)

		d := new(sha256AVX2Digest)
		d.Reset()
		if wn, err := d.Write(nil); wn != 0 || err != nil {
			t.Fatalf("n=%d Write(nil) = %d, %v", n, wn, err)
		}
		if wn, err := d.Write(sub); wn != n || err != nil {
			t.Fatalf("n=%d Write = %d, %v", n, wn, err)
		}
		if wn, err := d.Write([]byte{}); wn != 0 || err != nil {
			t.Fatalf("n=%d Write(empty) = %d, %v", n, wn, err)
		}
		if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
			t.Fatalf("n=%d single write: got %x want %x", n, got, want)
		}
		if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
			t.Fatalf("n=%d repeated Sum: got %x want %x", n, got, want)
		}

		for s := 0; s <= n; s++ {
			d := new(sha256AVX2Digest)
			d.Reset()
			d.Write(nil)
			d.Write(sub[:s])
			wantPrefix := sha256.Sum256(sub[:s])
			if mid := d.Sum(nil); !bytes.Equal(mid, wantPrefix[:]) {
				t.Fatalf("n=%d split=%d mid Sum: got %x want %x", n, s, mid, wantPrefix)
			}
			if mid := d.Sum(nil); !bytes.Equal(mid, wantPrefix[:]) {
				t.Fatalf("n=%d split=%d repeated mid Sum: got %x want %x", n, s, mid, wantPrefix)
			}
			d.Write([]byte{})
			d.Write(sub[s:])
			if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
				t.Fatalf("n=%d split=%d: got %x want %x", n, s, got, want)
			}
		}

		d.Reset()
		for i := 0; i < n; i++ {
			d.Write(sub[i : i+1])
			if i&15 == 7 {
				d.Write(nil)
			}
		}
		if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
			t.Fatalf("n=%d byte-at-a-time: got %x want %x", n, got, want)
		}
	}
}

// TestSHA256AVX2DigestResetAndSumSemantics 检查 Reset 清理、Sum 不改状态/不保留外部缓冲引用、
// Sum 追加到 in、写入返回值等 hash.Hash 契约边界。
func TestSHA256AVX2DigestResetAndSumSemantics(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	// Reset 必须丢弃内部缓冲里的旧字节与旧长度
	d := new(sha256AVX2Digest)
	d.Reset()
	d.Write(bytes.Repeat([]byte{0xFF}, 63))
	_ = d.Sum(nil)
	d.Reset()
	abc := []byte("abc")
	d.Write(abc)
	wantABC := sha256.Sum256(abc)
	if got := d.Sum(nil); !bytes.Equal(got, wantABC[:]) {
		t.Fatalf("after Reset: got %x want %x", got, wantABC)
	}

	// Write 后修改调用方缓冲不能影响已写入内容
	buf := make([]byte, 500)
	rand.New(rand.NewSource(22)).Read(buf)
	orig := append([]byte(nil), buf...)
	d.Reset()
	d.Write(buf[:37])
	d.Write(buf[37:100])
	for i := range buf {
		buf[i] ^= 0xA5
	}
	d.Write(orig[100:])
	want := sha256.Sum256(orig)
	if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
		t.Fatalf("caller buffer mutation leaked into digest: got %x want %x", got, want)
	}

	// Sum 追加到 in，且修改返回切片不影响 d
	d.Reset()
	d.Write(orig[:200])
	want = sha256.Sum256(orig[:200])
	prefix := []byte("prefix:")
	out := d.Sum(prefix)
	if !bytes.HasPrefix(out, prefix) || !bytes.Equal(out[len(prefix):], want[:]) {
		t.Fatalf("Sum(prefix) = %x, want prefix %q + %x", out, prefix, want)
	}
	for i := len(prefix); i < len(out); i++ {
		out[i] ^= 0xFF
	}
	if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
		t.Fatalf("mutating Sum result affected digest: got %x want %x", got, want)
	}
	// Sum 之后继续写
	d.Write(orig[200:])
	want = sha256.Sum256(orig)
	if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
		t.Fatalf("Sum-then-continue: got %x want %x", got, want)
	}

	// 空摘要与 Write 返回值
	d.Reset()
	empty := sha256.Sum256(nil)
	if got := d.Sum(nil); !bytes.Equal(got, empty[:]) {
		t.Fatalf("empty digest: got %x want %x", got, empty)
	}
	if n, err := d.Write(orig[:10]); n != 10 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
}

// TestSHA256AVX2ConcurrentStress 在并发哈希的同时反复 runtime.Stack + GC，
// 验证汇编栈帧/寄存器使用在回溯与 GC 扫描下不会出错。
func TestSHA256AVX2ConcurrentStress(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 256<<10)
	rand.New(rand.NewSource(23)).Read(data)
	want := sha256.Sum256(data)
	want100 := sha256.Sum256(data[:100])

	stop := make(chan struct{})
	errCh := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := new(sha256AVX2Digest)
			for {
				select {
				case <-stop:
					return
				default:
				}
				d.Reset()
				d.Write(data[:100])
				if got := d.Sum(nil); !bytes.Equal(got, want100[:]) {
					errCh <- fmt.Errorf("prefix mismatch: %x", got)
					return
				}
				d.Write(data[100:])
				if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
					errCh <- fmt.Errorf("full mismatch: %x", got)
					return
				}
			}
		}()
	}

	dur := 300 * time.Millisecond
	if testing.Short() {
		dur = 100 * time.Millisecond
	}
	deadline := time.Now().Add(dur)
	buf := make([]byte, 1<<20)
	for i := 0; time.Now().Before(deadline); i++ {
		if i%8 == 0 {
			runtime.GC()
		}
		if n := runtime.Stack(buf, true); n == 0 {
			t.Fatal("runtime.Stack returned 0")
		}
	}
	close(stop)
	wg.Wait()
	select {
	case err := <-errCh:
		t.Fatal(err)
	default:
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
	f.Add(make([]byte, 65))
	f.Add(make([]byte, 127))
	f.Add(make([]byte, 128))
	f.Add(make([]byte, 129))
	f.Fuzz(func(t *testing.T, data []byte) {
		if !cpuHasAVX2BMI2() {
			t.Skip("CPU lacks AVX2/BMI2")
		}
		d := new(sha256AVX2Digest)
		d.Reset()
		rest := data
		written := 0
		for len(rest) > 0 {
			if rest[0]&1 == 0 {
				d.Write(nil)
			}
			n := 1 + int(rest[0])%131
			if n > len(rest) {
				n = len(rest)
			}
			d.Write(rest[:n])
			rest = rest[n:]
			written += n
			if len(rest) == 0 || rest[0]&7 == 0 {
				wantP := sha256.Sum256(data[:written])
				if !bytes.Equal(d.Sum(nil), wantP[:]) {
					t.Fatalf("mid-stream mismatch at %d/%d bytes", written, len(data))
				}
			}
		}
		want := sha256.Sum256(data)
		if !bytes.Equal(d.Sum(nil), want[:]) {
			t.Fatalf("mismatch for %d bytes", len(data))
		}
	})
}
