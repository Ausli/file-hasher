//go:build amd64 && !purego

package hashing

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/rand"
	"testing"
)

func newTestSHA224Digest() *sha256AVX2Digest {
	d := new(sha256AVX2Digest)
	d.is224 = true
	d.Reset()
	return d
}

func sha224NativeSum(t *testing.T, data []byte) []byte {
	t.Helper()
	d := newTestSHA224Digest()
	if _, err := d.Write(data); err != nil {
		t.Fatal(err)
	}
	return d.Sum(nil)
}

func TestSHA224AVX2KnownVectors(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	cases := []struct {
		in   string
		want string
	}{
		{"", "d14a028c2a3a2bc9476102bb288234c415a2b01f828ea62ac5b3e42f"},
		{"abc", "23097d223405d8228642a477bda255b32aadbce4bda0b3f7e36c9da7"},
		{"hello world\n", "95041dd60ab08c0bf5636d50be85fe9790300f39eb84602858a9b430"},
	}
	for _, c := range cases {
		if got := hex.EncodeToString(sha224NativeSum(t, []byte(c.in))); got != c.want {
			t.Errorf("sha224(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestSHA224AVX2MatchesStdlib(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	rng := rand.New(rand.NewSource(41))
	sizes := []int{
		0, 1, 2, 3, 54, 55, 56, 57, 63, 64, 65, 111, 112, 119, 120, 127, 128, 129,
		183, 184, 191, 192, 193, 255, 256, 257, 511, 512, 513, 1000, 4096, 65537, 1<<20 + 17,
	}
	for _, n := range sizes {
		data := make([]byte, n)
		rng.Read(data)
		want := sha256.Sum224(data)
		wantHex := hex.EncodeToString(want[:])

		d := newTestSHA224Digest()
		if d.Size() != 28 || d.BlockSize() != 64 {
			t.Fatalf("size=%d blockSize=%d", d.Size(), d.BlockSize())
		}
		if got := sha224NativeSum(t, data); !bytes.Equal(got, want[:]) {
			t.Fatalf("size %d single Write: got %x want %s", n, got, wantHex)
		}

		d = newTestSHA224Digest()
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

		if n > 0 {
			d2 := newTestSHA224Digest()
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

func TestSHA224AVX2BlockBoundary(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	iv := sha224IV
	for n := 0; n <= 63; n++ {
		var data []byte
		if n > 0 {
			data = make([]byte, n)
			rand.New(rand.NewSource(int64(300 + n))).Read(data)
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

	base := make([]byte, 130*64+17)
	rand.New(rand.NewSource(78)).Read(base)
	for n := 64; n <= 257; n++ {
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

	for _, blocks := range []int{1, 2, 3, 4, 5, 15, 16, 17, 31, 32, 33, 63, 64, 65, 127, 128, 129} {
		data := base[:blocks*64]
		h := iv
		sha256BlockAVX2(&h, data)
		var pad [64]byte
		pad[0] = 0x80
		binary.BigEndian.PutUint64(pad[56:], uint64(blocks*64)<<3)
		sha256BlockAVX2(&h, pad[:])
		var out [28]byte
		for i := 0; i < 7; i++ {
			binary.BigEndian.PutUint32(out[i*4:], h[i])
		}
		want := sha256.Sum224(data)
		if out != want {
			t.Fatalf("blocks=%d: got %x want %x", blocks, out, want)
		}
	}
}

func TestSHA224AVX2DigestExhaustiveSplits(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 200)
	rand.New(rand.NewSource(42)).Read(data)
	for n := 0; n <= len(data); n++ {
		sub := data[:n]
		want := sha256.Sum224(sub)

		d := newTestSHA224Digest()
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
			d := newTestSHA224Digest()
			d.Write(nil)
			d.Write(sub[:s])
			wantPrefix := sha256.Sum224(sub[:s])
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

func TestSHA224AVX2DigestResetAndSumSemantics(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	d := newTestSHA224Digest()
	d.Write(bytes.Repeat([]byte{0xFF}, 63))
	_ = d.Sum(nil)
	d.Reset()
	abc := []byte("abc")
	d.Write(abc)
	wantABC := sha256.Sum224(abc)
	if got := d.Sum(nil); !bytes.Equal(got, wantABC[:]) {
		t.Fatalf("after Reset: got %x want %x", got, wantABC)
	}

	buf := make([]byte, 500)
	rand.New(rand.NewSource(43)).Read(buf)
	orig := append([]byte(nil), buf...)
	d.Reset()
	d.Write(buf[:37])
	d.Write(buf[37:100])
	for i := range buf {
		buf[i] ^= 0xA5
	}
	d.Write(orig[100:])
	want := sha256.Sum224(orig)
	if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
		t.Fatalf("caller buffer mutation leaked: got %x want %x", got, want)
	}

	d.Reset()
	d.Write(orig[:200])
	want = sha256.Sum224(orig[:200])
	prefix := []byte("prefix:")
	out := d.Sum(prefix)
	if !bytes.HasPrefix(out, prefix) || !bytes.Equal(out[len(prefix):], want[:]) {
		t.Fatalf("Sum(prefix) = %x", out)
	}
	for i := len(prefix); i < len(out); i++ {
		out[i] ^= 0xFF
	}
	if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
		t.Fatalf("mutating Sum result affected digest: got %x want %x", got, want)
	}
	d.Write(orig[200:])
	want = sha256.Sum224(orig)
	if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
		t.Fatalf("Sum-then-continue: got %x want %x", got, want)
	}

	d.Reset()
	empty := sha256.Sum224(nil)
	if got := d.Sum(nil); !bytes.Equal(got, empty[:]) {
		t.Fatalf("empty digest: got %x want %x", got, empty)
	}
	if n, err := d.Write(orig[:10]); n != 10 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
}

func TestDetectSHA224AVX2(t *testing.T) {
	t.Logf("detectSHA224AVX2=%v detectSHA256AVX2=%v", detectSHA224AVX2(), detectSHA256AVX2())
	if detectSHA224AVX2() != detectSHA256AVX2() {
		t.Fatal("SHA224/SHA256 detection should match")
	}
	if detectSHA224AVX2() {
		if h := newSHA224Native(); h == nil {
			t.Fatal("detectSHA224AVX2 true but newSHA224Native returned nil")
		}
		if spec := lookup("SHA224"); spec == nil || spec.newNative == nil || spec.newNative() == nil {
			t.Fatal("registry native factory for SHA224 returned nil")
		}
	}
}

func FuzzSHA224AVX2(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("abc"))
	f.Add(make([]byte, 55))
	f.Add(make([]byte, 56))
	f.Add(make([]byte, 64))
	f.Add(make([]byte, 65))
	f.Add(make([]byte, 127))
	f.Add(make([]byte, 128))
	f.Fuzz(func(t *testing.T, data []byte) {
		if !cpuHasAVX2BMI2() {
			t.Skip("CPU lacks AVX2/BMI2")
		}
		d := newTestSHA224Digest()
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
				wantP := sha256.Sum224(data[:written])
				if got := d.Sum(nil); !bytes.Equal(got, wantP[:]) {
					t.Fatalf("mid-stream mismatch at %d/%d bytes", written, len(data))
				}
			}
		}
		want := sha256.Sum224(data)
		if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
			t.Fatalf("mismatch for %d bytes", len(data))
		}
	})
}
