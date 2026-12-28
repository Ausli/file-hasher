//go:build amd64 && !purego

package main

import (
	"bytes"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"math/rand"
	"runtime"
	"sync"
	"testing"
	"time"
)

func newTestSHA512Digest(is384 bool) *sha512AVX2Digest {
	d := new(sha512AVX2Digest)
	d.is384 = is384
	d.Reset()
	return d
}

func sha512NativeSum(t *testing.T, is384 bool, data []byte) []byte {
	t.Helper()
	d := newTestSHA512Digest(is384)
	if _, err := d.Write(data); err != nil {
		t.Fatal(err)
	}
	return d.Sum(nil)
}

func sha512StdlibSum(is384 bool, data []byte) []byte {
	if is384 {
		s := sha512.Sum384(data)
		return s[:]
	}
	s := sha512.Sum512(data)
	return s[:]
}

func TestSHA512AVX2KnownVectors(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	cases := []struct {
		in         string
		sha512Want string
		sha384Want string
	}{
		{
			"",
			"cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e",
			"38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b",
		},
		{
			"abc",
			"ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
			"cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7",
		},
		{
			"hello world\n",
			"db3974a97f2407b7cae1ae637c0030687a11913274d578492558e39c16c017de84eacdc8c62fe34ee4e12b4b1428817f09b6a2760c3f8a664ceae94d2434a593",
			"6b3b69ff0a404f28d75e98a066d3fc64fffd9940870cc68bece28545b9a75086b343d7a1366838083e4b8f3ca6fd3c80",
		},
	}
	for _, c := range cases {
		if got := hex.EncodeToString(sha512NativeSum(t, false, []byte(c.in))); got != c.sha512Want {
			t.Errorf("sha512(%q) = %s, want %s", c.in, got, c.sha512Want)
		}
		if got := hex.EncodeToString(sha512NativeSum(t, true, []byte(c.in))); got != c.sha384Want {
			t.Errorf("sha384(%q) = %s, want %s", c.in, got, c.sha384Want)
		}
	}
}

func TestSHA512AVX2MatchesStdlib(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	rng := rand.New(rand.NewSource(31))
	sizes := []int{
		0, 1, 2, 3, 110, 111, 112, 113, 119, 120, 127, 128, 129,
		239, 240, 241, 247, 248, 255, 256, 257, 383, 384, 385,
		511, 512, 513, 1000, 4096, 65537, 1<<20 + 17, 3<<20 + 127,
	}
	for _, is384 := range []bool{false, true} {
		name := "SHA512"
		if is384 {
			name = "SHA384"
		}
		t.Run(name, func(t *testing.T) {
			for _, n := range sizes {
				data := make([]byte, n)
				rng.Read(data)
				want := sha512StdlibSum(is384, data)
				wantHex := hex.EncodeToString(want)

				d := newTestSHA512Digest(is384)
				if d.Size() != len(want) || d.BlockSize() != 128 {
					t.Fatalf("size=%d blockSize=%d", d.Size(), d.BlockSize())
				}
				if got := sha512NativeSum(t, is384, data); !bytes.Equal(got, want) {
					t.Fatalf("size %d single Write: got %x want %s", n, got, wantHex)
				}

				d = newTestSHA512Digest(is384)
				for off := 0; off < n; {
					step := 1 + rng.Intn(300)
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

				if n > 0 {
					d2 := newTestSHA512Digest(is384)
					half := n / 2
					d2.Write(data[:half])
					_ = d2.Sum(nil)
					d2.Write(data[half:])
					if got := hex.EncodeToString(d2.Sum(nil)); got != wantHex {
						t.Fatalf("size %d Sum-then-continue: got %s want %s", n, got, wantHex)
					}
				}
			}
		})
	}
}

// TestSHA512AVX2BlockBoundary 检查压缩函数对长度边界的处理：
// 空/短输入不改 state 且不读输入；非 128 倍数只处理完整块；块数覆盖配对循环边界。
func TestSHA512AVX2BlockBoundary(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	iv := sha512IV

	// nil 与 0..127 字节：无操作，不读取输入
	for n := 0; n <= 127; n++ {
		var data []byte
		if n > 0 {
			data = make([]byte, n)
			rand.New(rand.NewSource(int64(200 + n))).Read(data)
		}
		h := iv
		sha512BlockAVX2(&h, data)
		if h != iv {
			t.Fatalf("len=%d: state changed: %x", n, h)
		}
	}
	h := iv
	sha512BlockAVX2(&h, nil)
	if h != iv {
		t.Fatal("nil slice: state changed")
	}

	// 非 128 倍数：只处理 floor(len/128) 个完整块
	base := make([]byte, 130*128+31)
	rand.New(rand.NewSource(77)).Read(base)
	for n := 128; n <= 257; n++ {
		data := base[:n]
		full := n &^ 127
		got := iv
		sha512BlockAVX2(&got, data)
		want := iv
		sha512BlockAVX2(&want, data[:full])
		if got != want {
			t.Fatalf("len=%d: got %x want %x", n, got, want)
		}
	}

	// 块数边界：直接压缩后接填充块，与标准库完整摘要对比
	for _, blocks := range []int{1, 2, 3, 4, 5, 15, 16, 17, 31, 32, 33, 63, 64, 65, 127, 128, 129} {
		data := base[:blocks*128]
		h := iv
		sha512BlockAVX2(&h, data)
		var pad [128]byte
		pad[0] = 0x80
		binary.BigEndian.PutUint64(pad[112:], 0)
		binary.BigEndian.PutUint64(pad[120:], uint64(blocks*128)<<3)
		sha512BlockAVX2(&h, pad[:])
		var out [64]byte
		for i, v := range h {
			binary.BigEndian.PutUint64(out[i*8:], v)
		}
		want := sha512.Sum512(data)
		if out != want {
			t.Fatalf("blocks=%d: got %x want %x", blocks, out, want)
		}
	}
}

func TestSHA512AVX2DigestExhaustiveSplits(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 200)
	rand.New(rand.NewSource(32)).Read(data)
	for _, is384 := range []bool{false, true} {
		for n := 0; n <= len(data); n++ {
			sub := data[:n]
			want := sha512StdlibSum(is384, sub)

			d := newTestSHA512Digest(is384)
			if wn, err := d.Write(nil); wn != 0 || err != nil {
				t.Fatalf("is384=%v n=%d Write(nil) = %d, %v", is384, n, wn, err)
			}
			if wn, err := d.Write(sub); wn != n || err != nil {
				t.Fatalf("is384=%v n=%d Write = %d, %v", is384, n, wn, err)
			}
			if wn, err := d.Write([]byte{}); wn != 0 || err != nil {
				t.Fatalf("is384=%v n=%d Write(empty) = %d, %v", is384, n, wn, err)
			}
			if got := d.Sum(nil); !bytes.Equal(got, want) {
				t.Fatalf("is384=%v n=%d single write: got %x want %x", is384, n, got, want)
			}
			if got := d.Sum(nil); !bytes.Equal(got, want) {
				t.Fatalf("is384=%v n=%d repeated Sum: got %x want %x", is384, n, got, want)
			}

			for s := 0; s <= n; s++ {
				d := newTestSHA512Digest(is384)
				d.Write(nil)
				d.Write(sub[:s])
				wantPrefix := sha512StdlibSum(is384, sub[:s])
				if mid := d.Sum(nil); !bytes.Equal(mid, wantPrefix) {
					t.Fatalf("is384=%v n=%d split=%d mid Sum: got %x want %x", is384, n, s, mid, wantPrefix)
				}
				if mid := d.Sum(nil); !bytes.Equal(mid, wantPrefix) {
					t.Fatalf("is384=%v n=%d split=%d repeated mid Sum: got %x want %x", is384, n, s, mid, wantPrefix)
				}
				d.Write([]byte{})
				d.Write(sub[s:])
				if got := d.Sum(nil); !bytes.Equal(got, want) {
					t.Fatalf("is384=%v n=%d split=%d: got %x want %x", is384, n, s, got, want)
				}
			}

			d.Reset()
			for i := 0; i < n; i++ {
				d.Write(sub[i : i+1])
				if i&15 == 7 {
					d.Write(nil)
				}
			}
			if got := d.Sum(nil); !bytes.Equal(got, want) {
				t.Fatalf("is384=%v n=%d byte-at-a-time: got %x want %x", is384, n, got, want)
			}
		}
	}
}

func TestSHA512AVX2DigestResetAndSumSemantics(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	for _, is384 := range []bool{false, true} {
		// Reset 必须丢弃内部缓冲里的旧字节与旧长度
		d := newTestSHA512Digest(is384)
		d.Write(bytes.Repeat([]byte{0xFF}, 127))
		_ = d.Sum(nil)
		d.Reset()
		abc := []byte("abc")
		d.Write(abc)
		if got := d.Sum(nil); !bytes.Equal(got, sha512StdlibSum(is384, abc)) {
			t.Fatalf("is384=%v after Reset: got %x", is384, got)
		}

		// Write 后修改调用方缓冲不能影响已写入内容
		buf := make([]byte, 900)
		rand.New(rand.NewSource(33)).Read(buf)
		orig := append([]byte(nil), buf...)
		d.Reset()
		d.Write(buf[:37])
		d.Write(buf[37:200])
		for i := range buf {
			buf[i] ^= 0xA5
		}
		d.Write(orig[200:])
		want := sha512StdlibSum(is384, orig)
		if got := d.Sum(nil); !bytes.Equal(got, want) {
			t.Fatalf("is384=%v caller buffer mutation leaked: got %x want %x", is384, got, want)
		}

		// Sum 追加到 in，且修改返回切片不影响 d
		d.Reset()
		d.Write(orig[:400])
		want = sha512StdlibSum(is384, orig[:400])
		prefix := []byte("prefix:")
		out := d.Sum(prefix)
		if !bytes.HasPrefix(out, prefix) || !bytes.Equal(out[len(prefix):], want) {
			t.Fatalf("is384=%v Sum(prefix) = %x", is384, out)
		}
		for i := len(prefix); i < len(out); i++ {
			out[i] ^= 0xFF
		}
		if got := d.Sum(nil); !bytes.Equal(got, want) {
			t.Fatalf("is384=%v mutating Sum result affected digest: got %x want %x", is384, got, want)
		}
		// Sum 之后继续写
		d.Write(orig[400:])
		want = sha512StdlibSum(is384, orig)
		if got := d.Sum(nil); !bytes.Equal(got, want) {
			t.Fatalf("is384=%v Sum-then-continue: got %x want %x", is384, got, want)
		}

		// 空摘要与 Write 返回值
		d.Reset()
		if got := d.Sum(nil); !bytes.Equal(got, sha512StdlibSum(is384, nil)) {
			t.Fatalf("is384=%v empty digest: got %x", is384, got)
		}
		if n, err := d.Write(orig[:10]); n != 10 || err != nil {
			t.Fatalf("is384=%v Write = %d, %v", is384, n, err)
		}
	}
}

// TestSHA512AVX2ConcurrentStress 在并发哈希的同时反复 runtime.Stack + GC，
// 验证非 NOSPLIT 汇编栈帧/栈增长/回溯与 GC 扫描下不会出错。
func TestSHA512AVX2ConcurrentStress(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 256<<10)
	rand.New(rand.NewSource(34)).Read(data)
	want512 := sha512.Sum512(data)
	want512Prefix := sha512.Sum512(data[:100])
	want384 := sha512.Sum384(data)
	want384Prefix := sha512.Sum384(data[:100])

	stop := make(chan struct{})
	errCh := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			is384 := i%2 == 1
			want := want512[:]
			wantPrefix := want512Prefix[:]
			if is384 {
				want = want384[:]
				wantPrefix = want384Prefix[:]
			}
			d := newTestSHA512Digest(is384)
			for {
				select {
				case <-stop:
					return
				default:
				}
				d.Reset()
				d.Write(data[:100])
				if got := d.Sum(nil); !bytes.Equal(got, wantPrefix) {
					errCh <- fmt.Errorf("is384=%v prefix mismatch: %x", is384, got)
					return
				}
				d.Write(data[100:])
				if got := d.Sum(nil); !bytes.Equal(got, want) {
					errCh <- fmt.Errorf("is384=%v full mismatch: %x", is384, got)
					return
				}
			}
		}(i)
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

func TestDetectSHA512AVX2(t *testing.T) {
	t.Logf("cpuHasAVX2BMI2=%v detectSHA512AVX2=%v cpuHasSHA512Ext=%v", cpuHasAVX2BMI2(), detectSHA512AVX2(), cpuHasSHA512Ext())
	if detectSHA512AVX2() {
		for _, h := range []hash.Hash{newSHA384Native(), newSHA512Native()} {
			if h == nil {
				t.Fatal("detectSHA512AVX2 true but native constructor returned nil")
			}
		}
	}
}

// TestSHA512AVX2UnalignedAndManyBlocks 验证非对齐切片与多块（含奇数块单块路径）的正确性。
func TestSHA512AVX2UnalignedAndManyBlocks(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	base := make([]byte, 128*1001+128)
	rand.New(rand.NewSource(35)).Read(base)
	for _, blocks := range []int{1, 2, 3, 4, 7, 8, 17, 1001} {
		for off := 0; off < 16; off++ {
			data := base[off : off+128*blocks]
			d := newTestSHA512Digest(false)
			d.Write(data)
			want := sha512.Sum512(data)
			if !bytes.Equal(d.Sum(nil), want[:]) {
				t.Fatalf("blocks=%d off=%d mismatch", blocks, off)
			}
		}
	}
	// 直接调用压缩函数：非对齐切片 + 1..33 块
	for blocks := 1; blocks <= 33; blocks++ {
		for off := 0; off < 16; off++ {
			data := base[off : off+128*blocks]
			h := sha512IV
			sha512BlockAVX2(&h, data)
			var pad [128]byte
			pad[0] = 0x80
			binary.BigEndian.PutUint64(pad[120:], uint64(blocks*128)<<3)
			sha512BlockAVX2(&h, pad[:])
			var out [64]byte
			for i, v := range h {
				binary.BigEndian.PutUint64(out[i*8:], v)
			}
			want := sha512.Sum512(data)
			if out != want {
				t.Fatalf("direct blocks=%d off=%d mismatch", blocks, off)
			}
		}
	}
}

func FuzzSHA512AVX2(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("abc"))
	f.Add(make([]byte, 111))
	f.Add(make([]byte, 112))
	f.Add(make([]byte, 113))
	f.Add(make([]byte, 127))
	f.Add(make([]byte, 128))
	f.Add(make([]byte, 129))
	f.Add(make([]byte, 239))
	f.Add(make([]byte, 240))
	f.Add(make([]byte, 241))
	f.Fuzz(func(t *testing.T, data []byte) {
		if !cpuHasAVX2BMI2() {
			t.Skip("CPU lacks AVX2/BMI2")
		}
		for _, is384 := range []bool{false, true} {
			d := newTestSHA512Digest(is384)
			rest := data
			written := 0
			for len(rest) > 0 {
				if rest[0]&1 == 0 {
					d.Write(nil)
				}
				n := 1 + int(rest[0])%263
				if n > len(rest) {
					n = len(rest)
				}
				d.Write(rest[:n])
				rest = rest[n:]
				written += n
				if len(rest) == 0 || rest[0]&7 == 0 {
					wantP := sha512StdlibSum(is384, data[:written])
					if got := d.Sum(nil); !bytes.Equal(got, wantP) {
						t.Fatalf("is384=%v mid-stream mismatch at %d/%d bytes", is384, written, len(data))
					}
				}
			}
			want := sha512StdlibSum(is384, data)
			if got := d.Sum(nil); !bytes.Equal(got, want) {
				t.Fatalf("is384=%v mismatch for %d bytes", is384, len(data))
			}
		}
	})
}
