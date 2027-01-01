package compute

// 计算管线的正确性、对抗性安全测试（故障注入、反压死锁、goroutine/句柄/堆泄漏、并发压力）
// 与读缓冲裁剪测试。随 go test ./... 一起跑。

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"hash/crc32"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ausli/file-hasher/internal/hashing"
)

const (
	md5Hello      = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello     = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha224Hello   = "95041DD60AB08C0BF5636D50BE85FE9790300F39EB84602858A9B430"
	sha256Hello   = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha384Hello   = "6B3B69FF0A404F28D75E98A066D3FC64FFFD9940870CC68BECE28545B9A75086B343D7A1366838083E4B8F3CA6FD3C80"
	sha512Hello   = "DB3974A97F2407B7CAE1AE637C0030687A11913274D578492558E39C16C017DE84EACDC8C62FE34EE4E12B4B1428817F09B6A2760C3F8A664CEAE94D2434A593"
	sha3_224Hello = "7EDA3E8D26F147821A258850956F9ED640FB0B3A8A04AE56A2F58A32"
	sha3_256Hello = "A8009A7A528D87778C356DA3A55D964719E818666A04E4F960C9E2439E35F138"
	sha3_384Hello = "28FC308D4D5C1EF9E60ACEDB13C3A1FCF7266560602C639000580AE3541DEA5CE78A685DE897E96B65A0FC15515C3780"
	sha3_512Hello = "4A936CBC1DB296BD08D1C0BBF5A66A1897F35EE6D93047E0EDFF893DFBCBA02F1E1570E85D1187EA26BEA6D54199E0656F1B7C21B9CC2102B8ED2A12769F4531"
	blake3Hello   = "DC5A4EDB8240B018124052C330270696F96771A63B45250A5C17D3000E823355"
	crc32Hello    = "AF083B2D"
)

// ---------------------------------------------------------------- 正确性

func TestFileKnownVectors(t *testing.T) {
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(hello, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	results, err := File(Options{
		Path:       hello,
		FileSize:   int64(len("hello world\n")),
		Algorithms: hashing.Algorithms(),
		ChunkSize:  4 << 20,
		NewState:   hashing.NewStdState,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"MD5":      md5Hello,
		"SHA1":     sha1Hello,
		"SHA224":   sha224Hello,
		"SHA256":   sha256Hello,
		"SHA384":   sha384Hello,
		"SHA512":   sha512Hello,
		"SHA3-224": sha3_224Hello,
		"SHA3-256": sha3_256Hello,
		"SHA3-384": sha3_384Hello,
		"SHA3-512": sha3_512Hello,
		"BLAKE3":   blake3Hello,
		"CRC32":    crc32Hello,
	}
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d", len(results), len(want))
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("%s: %v", r.Name, r.Err)
		}
		if r.Hex != want[r.Name] {
			t.Errorf("%s = %s, want %s", r.Name, r.Hex, want[r.Name])
		}
	}

	empty := filepath.Join(dir, "empty.bin")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	results, err = File(Options{
		Path:       empty,
		FileSize:   0,
		Algorithms: []string{"MD5", "CRC32", "SHA256", "SHA512", "SHA3-256", "BLAKE3"},
		ChunkSize:  1024,
		NewState:   hashing.NewStdState,
	})
	if err != nil {
		t.Fatal(err)
	}
	emptyWant := map[string]string{
		"MD5":      "D41D8CD98F00B204E9800998ECF8427E",
		"CRC32":    "00000000",
		"SHA256":   "E3B0C44298FC1C149AFBF4C8996FB92427AE41E4649B934CA495991B7852B855",
		"SHA512":   "CF83E1357EEFB8BDF1542850D66D8007D620E4050B5715DC83F4A921D36CE9CE47D0D13C5D85F2B0FF8318D2877EEC2F63B931BD47417A81A538327AF927DA3E",
		"SHA3-256": "A7FFC6F8BF1ED76651C14756A061D662F580FF4DE43B49FA82D80A4B80F8434A",
		"BLAKE3":   "AF1349B9F5F9A1A6A0404DEA36DCC9499BCB25C9ADC112B7CC9A93CAE41F3262",
	}
	for _, r := range results {
		if r.Err != nil || r.Hex != emptyWant[r.Name] {
			t.Errorf("empty %s = %s (err %v), want %s", r.Name, r.Hex, r.Err, emptyWant[r.Name])
		}
	}
}

func TestFileChunkBoundaries(t *testing.T) {
	// 300 KB 伪随机数据，块大小 4093（不能整除）→ 必须和一次性哈希结果一致
	data := make([]byte, 300*1024)
	x := uint32(12345)
	for i := range data {
		x = x*1664525 + 1013904223
		data[i] = byte(x >> 24)
	}
	p := filepath.Join(t.TempDir(), "rand.bin")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	results, err := File(Options{
		Path:       p,
		FileSize:   int64(len(data)),
		Algorithms: hashing.Algorithms(),
		ChunkSize:  4093,
		NewState:   hashing.NewStdState,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := md5.Sum(data)
	s1 := sha1.Sum(data)
	s224 := sha256.Sum224(data)
	s256 := sha256.Sum256(data)
	s384 := sha512.Sum384(data)
	s512 := sha512.Sum512(data)
	s3_224 := sha3.Sum224(data)
	s3_256 := sha3.Sum256(data)
	s3_384 := sha3.Sum384(data)
	s3_512 := sha3.Sum512(data)
	want := map[string]string{
		"MD5":      strings.ToUpper(hex.EncodeToString(m[:])),
		"SHA1":     strings.ToUpper(hex.EncodeToString(s1[:])),
		"SHA224":   strings.ToUpper(hex.EncodeToString(s224[:])),
		"SHA256":   strings.ToUpper(hex.EncodeToString(s256[:])),
		"SHA384":   strings.ToUpper(hex.EncodeToString(s384[:])),
		"SHA512":   strings.ToUpper(hex.EncodeToString(s512[:])),
		"SHA3-224": strings.ToUpper(hex.EncodeToString(s3_224[:])),
		"SHA3-256": strings.ToUpper(hex.EncodeToString(s3_256[:])),
		"SHA3-384": strings.ToUpper(hex.EncodeToString(s3_384[:])),
		"SHA3-512": strings.ToUpper(hex.EncodeToString(s3_512[:])),
		"BLAKE3":   "E9B35D5351187574A4AA44764F2E21FAC9F6CC1552E6A1A12B9AF78290E8A497",
		"CRC32":    fmt.Sprintf("%08X", crc32.ChecksumIEEE(data)),
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("%s: %v", r.Name, r.Err)
		}
		if r.Hex != want[r.Name] {
			t.Errorf("%s = %s, want %s", r.Name, r.Hex, want[r.Name])
		}
	}
}

func TestFileMissingFile(t *testing.T) {
	if _, err := File(Options{
		Path:       filepath.Join(t.TempDir(), "no-such-file"),
		FileSize:   -1,
		Algorithms: []string{"MD5"},
		ChunkSize:  1024,
		NewState:   hashing.NewStdState,
	}); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestFileProgress(t *testing.T) {
	data := make([]byte, 3<<20+123)
	rand.New(rand.NewSource(11)).Read(data)
	path := filepath.Join(t.TempDir(), "progress.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	const chunk = 1 << 20
	var calls int
	var prev, last int64
	res, err := File(Options{
		Path:       path,
		FileSize:   int64(len(data)),
		Algorithms: []string{"SHA256"},
		ChunkSize:  chunk,
		Progress: func(done int64) {
			calls++
			if done <= prev {
				t.Errorf("progress not increasing: %d after %d", done, prev)
			}
			prev = done
			last = done
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if last != int64(len(data)) {
		t.Errorf("final progress = %d, want %d", last, len(data))
	}
	if want := (len(data) + chunk - 1) / chunk; calls != want {
		t.Errorf("progress calls = %d, want %d", calls, want)
	}
}

func TestBufferPoolReuse(t *testing.T) {
	p := NewBufferPool()
	b1 := p.get(100_000)
	if len(b1) != 100_000 || cap(b1) < 100_000 {
		t.Fatalf("get(100000) len=%d cap=%d", len(b1), cap(b1))
	}
	p.put(b1)
	b2 := p.get(90_000)
	if len(b2) != 90_000 {
		t.Fatalf("get(90000) len=%d", len(b2))
	}
	if &b1[0] != &b2[0] {
		t.Error("expected same-size-class buffers to be reused")
	}
	p.put(b2)

	// nil 池等价于每次新分配，方法必须可安全调用。
	var nilPool *BufferPool
	b3 := nilPool.get(4096)
	if len(b3) != 4096 {
		t.Fatalf("nil pool get len=%d", len(b3))
	}
	nilPool.put(b3)
}

func TestFileInline(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 128<<10)
	rand.New(rand.NewSource(13)).Read(data)
	path := filepath.Join(dir, "inline.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	pool := NewBufferPool()
	var progressCalls int
	var progressLast int64
	res, err := File(Options{
		Path:        path,
		FileSize:    int64(len(data)),
		Algorithms:  []string{"MD5", "SHA256", "SHA512"},
		ChunkSize:   4 << 20,
		NewState:    hashing.NewStdState,
		Buffers:     pool,
		InlineLimit: 256 << 10,
		Progress: func(done int64) {
			progressCalls++
			progressLast = done
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if progressCalls != 1 || progressLast != int64(len(data)) {
		t.Fatalf("inline progress calls=%d last=%d", progressCalls, progressLast)
	}
	want, err := File(Options{
		Path:       path,
		FileSize:   int64(len(data)),
		Algorithms: []string{"MD5", "SHA256", "SHA512"},
		ChunkSize:  4 << 20,
		NewState:   hashing.NewStdState,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != len(want) {
		t.Fatalf("inline results=%d want=%d", len(res), len(want))
	}
	for i := range res {
		if res[i].Err != nil || res[i].Name != want[i].Name || res[i].Hex != want[i].Hex {
			t.Errorf("inline result[%d]=%+v want=%+v", i, res[i], want[i])
		}
	}

	// 空文件内联路径不读盘也应得到正确空摘要。
	empty := filepath.Join(dir, "empty.bin")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	emptyRes, err := File(Options{
		Path:        empty,
		FileSize:    0,
		Algorithms:  []string{"SHA256"},
		ChunkSize:   4 << 20,
		Buffers:     pool,
		InlineLimit: 256 << 10,
	})
	if err != nil || len(emptyRes) != 1 || emptyRes[0].Hex != "E3B0C44298FC1C149AFBF4C8996FB92427AE41E4649B934CA495991B7852B855" {
		t.Fatalf("inline empty = %+v err=%v", emptyRes, err)
	}
}

func TestFileInlineFailingWorker(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 64<<10)
	rand.New(rand.NewSource(14)).Read(data)
	path := filepath.Join(dir, "fail.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := strings.ToUpper(hex.EncodeToString(sum[:]))
	res, err := File(Options{
		Path:        path,
		FileSize:    int64(len(data)),
		Algorithms:  []string{"FAIL1", "OK"},
		ChunkSize:   4 << 20,
		Buffers:     NewBufferPool(),
		InlineLimit: 256 << 10,
		NewState: func(name string) (hashing.State, error) {
			if name == "FAIL1" {
				return &failingState{failAt: 1, h: sha256.New()}, nil
			}
			return &testStdState{sha256.New()}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Err == nil {
		t.Fatalf("inline failing results = %+v", res)
	}
	if res[1].Err != nil || res[1].Hex != want {
		t.Fatalf("inline OK = %+v, want %s", res[1], want)
	}
}

func TestReadBufferPlan(t *testing.T) {
	const chunk = 4 << 20
	cases := []struct {
		name      string
		size      int64
		chunk     int
		wantSize  int
		wantCount int
	}{
		{"unknown", -1, 4096, 4096, 4},
		{"unknown-default", -1, chunk, chunk, 4},
		{"empty", 0, 4096, 1, 1},
		{"one-byte", 1, 4096, 1, 1},
		{"small", 100, 4096, 100, 1},
		{"exact-chunk", 4096, 4096, 4096, 1},
		{"chunk-plus-one", 4097, 4096, 4096, 2},
		{"two-chunks", 2 * 4096, 4096, 4096, 2},
		{"three-chunks", 3 * 4096, 4096, 4096, 3},
		{"four-chunks", 4 * 4096, 4096, 4096, 4},
		{"five-chunks", 5 * 4096, 4096, 4096, 4},
	}
	for _, tc := range cases {
		gotSize, gotCount := readBufferPlan(tc.size, tc.chunk)
		if gotSize != tc.wantSize || gotCount != tc.wantCount {
			t.Errorf("%s: readBufferPlan(%d, %d) = (%d, %d), want (%d, %d)",
				tc.name, tc.size, tc.chunk, gotSize, gotCount, tc.wantSize, tc.wantCount)
		}
	}
}

// ---------------------------------------------------------------- 故障注入：Write 报错的工作线程

// testStdState 把 hash.Hash 适配成 hashing.State（测试用）。
type testStdState struct{ h hash.Hash }

func (s *testStdState) Write(p []byte) error { _, err := s.h.Write(p); return err }
func (s *testStdState) Sum() []byte          { return s.h.Sum(nil) }
func (s *testStdState) Close()               {}

type failingState struct {
	failAt int // 第几次 Write 开始报错（0 表示不报错）
	writes int
	h      hash.Hash
}

func (s *failingState) Write(p []byte) error {
	s.writes++
	if s.failAt > 0 && s.writes >= s.failAt {
		return fmt.Errorf("injected write error #%d", s.writes)
	}
	_, _ = s.h.Write(p)
	return nil
}
func (s *failingState) Sum() []byte { return s.h.Sum(nil) }
func (s *failingState) Close()      {}

func TestFileFailingWorker(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 256<<10)
	rand.New(rand.NewSource(7)).Read(data)
	path := filepath.Join(dir, "f.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := strings.ToUpper(hex.EncodeToString(sum[:]))

	var results []Result
	var err error
	done := make(chan struct{})
	go func() {
		results, err = File(Options{
			Path:       path,
			FileSize:   int64(len(data)),
			Algorithms: []string{"FAIL3", "OK", "FAIL1"},
			ChunkSize:  4 << 10,
			NewState: func(name string) (hashing.State, error) {
				switch name {
				case "FAIL3":
					return &failingState{failAt: 3, h: sha256.New()}, nil
				case "FAIL1":
					return &failingState{failAt: 1, h: sha256.New()}, nil
				default:
					return &testStdState{sha256.New()}, nil
				}
			},
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("File deadlocked with failing workers")
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results", len(results))
	}
	if results[0].Err == nil {
		t.Error("FAIL3 should have error")
	}
	if results[1].Err != nil || results[1].Hex != want {
		t.Errorf("OK = %s (err %v), want %s", results[1].Hex, results[1].Err, want)
	}
	if results[2].Err == nil {
		t.Error("FAIL1 should have error")
	}
	// 故障之后再跑一次正常任务，确认缓冲池/通道状态没有被污染
	res, err := File(Options{
		Path:       path,
		FileSize:   int64(len(data)),
		Algorithms: []string{"SHA256"},
		ChunkSize:  4 << 10,
		NewState:   hashing.NewState,
	})
	if err != nil || len(res) != 1 || res[0].Err != nil || res[0].Hex != want {
		t.Fatalf("after failure run: %+v err=%v", res, err)
	}
}

// ---------------------------------------------------------------- 小块 + 慢速工作线程（缓冲池反压、引用计数）

type slowState struct {
	h     hash.Hash
	delay time.Duration
}

func (s *slowState) Write(p []byte) error {
	time.Sleep(s.delay)
	_, err := s.h.Write(p)
	return err
}
func (s *slowState) Sum() []byte { return s.h.Sum(nil) }
func (s *slowState) Close()      {}

func TestFileSmallChunksSlowWorker(t *testing.T) {
	old := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(old)

	dir := t.TempDir()
	data := make([]byte, 64<<10)
	rand.New(rand.NewSource(8)).Read(data)
	path := filepath.Join(dir, "s.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := strings.ToUpper(hex.EncodeToString(sum[:]))

	// chunkSize=61（不能整除，覆盖 ReadFull 部分读）；一个慢速工作线程制造反压
	done := make(chan struct{})
	var res []Result
	var err error
	go func() {
		res, err = File(Options{
			Path:       path,
			FileSize:   int64(len(data)),
			Algorithms: []string{"SLOW", "FAST"},
			ChunkSize:  61,
			NewState: func(name string) (hashing.State, error) {
				if name == "SLOW" {
					return &slowState{h: sha256.New(), delay: 20 * time.Microsecond}, nil
				}
				return &testStdState{sha256.New()}, nil
			},
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("deadlock under backpressure")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Err != nil || r.Hex != want {
			t.Errorf("%s: %s (err %v), want %s", r.Name, r.Hex, r.Err, want)
		}
	}
}

// ---------------------------------------------------------------- goroutine / 句柄 / 堆泄漏

func TestFileNoLeaks(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 1<<20)
	rand.New(rand.NewSource(9)).Read(data)
	path := filepath.Join(dir, "leak.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	// 预热
	if _, err := File(Options{
		Path:       path,
		FileSize:   int64(len(data)),
		Algorithms: []string{"MD5", "SHA256", "SHA512"},
		ChunkSize:  64 << 10,
		NewState:   hashing.NewState,
	}); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	baseG := runtime.NumGoroutine()
	var m1 runtime.MemStats
	runtime.ReadMemStats(&m1)

	badFactory := func(string) (hashing.State, error) { return nil, fmt.Errorf("injected create error") }
	for i := 0; i < 100; i++ {
		if _, err := File(Options{
			Path:       path,
			FileSize:   int64(len(data)),
			Algorithms: []string{"MD5", "SHA256", "SHA512"},
			ChunkSize:  64 << 10,
			NewState:   hashing.NewState,
		}); err != nil {
			t.Fatal(err)
		}
		// 错误路径：状态创建失败
		if _, err := File(Options{
			Path:       path,
			FileSize:   int64(len(data)),
			Algorithms: []string{"BOGUS", "SHA256"},
			ChunkSize:  64 << 10,
			NewState:   badFactory,
		}); err == nil {
			t.Fatal("expected create error")
		}
		// 错误路径：文件不存在
		if _, err := File(Options{
			Path:       filepath.Join(dir, "nope.bin"),
			FileSize:   -1,
			Algorithms: []string{"SHA256"},
			ChunkSize:  64 << 10,
			NewState:   hashing.NewState,
		}); err == nil {
			t.Fatal("expected open error")
		}
		// 错误路径：路径是目录
		_, _ = File(Options{
			Path:       dir,
			FileSize:   -1,
			Algorithms: []string{"SHA256"},
			ChunkSize:  64 << 10,
			NewState:   hashing.NewState,
		})
	}
	time.Sleep(100 * time.Millisecond)
	runtime.GC()
	runtime.GC()
	var m2 runtime.MemStats
	runtime.ReadMemStats(&m2)
	gotG := runtime.NumGoroutine()
	if gotG > baseG+2 {
		t.Errorf("goroutine leak: %d -> %d", baseG, gotG)
	}
	if m2.HeapAlloc > m1.HeapAlloc+8<<20 {
		t.Errorf("heap leak: HeapAlloc %d -> %d", m1.HeapAlloc, m2.HeapAlloc)
	}
	// 句柄泄漏：Windows 上文件句柄没关的话 os.Remove 会失败
	if err := os.Remove(path); err != nil {
		t.Errorf("file handle leak (remove failed): %v", err)
	}
}

// ---------------------------------------------------------------- 并发压力（配合 -race）

func TestFileConcurrent(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 512<<10)
	rand.New(rand.NewSource(10)).Read(data)
	path := filepath.Join(dir, "c.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	algs := []string{"MD5", "SHA256", "SHA512"}
	want, err := File(Options{
		Path:       path,
		FileSize:   int64(len(data)),
		Algorithms: algs,
		ChunkSize:  64 << 10,
		NewState:   hashing.NewStdState,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantHex := map[string]string{}
	for _, r := range want {
		wantHex[r.Name] = r.Hex
	}

	chunks := []int{64, 1000, 4096, 64 << 10, 1 << 20}
	pool := NewBufferPool()
	var wg sync.WaitGroup
	errCh := make(chan string, 128)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				chunk := chunks[(g+i)%len(chunks)]
				factory := hashing.NewState
				if (g+i)%2 == 0 {
					factory = hashing.NewStdState
				}
				res, err := File(Options{
					Path:       path,
					FileSize:   int64(len(data)),
					Algorithms: algs,
					ChunkSize:  chunk,
					NewState:   factory,
					Buffers:    pool,
				})
				if err != nil {
					errCh <- fmt.Sprintf("g=%d i=%d err=%v", g, i, err)
					return
				}
				for _, r := range res {
					if r.Err != nil || r.Hex != wantHex[r.Name] {
						errCh <- fmt.Sprintf("g=%d i=%d %s=%s want %s err=%v", g, i, r.Name, r.Hex, wantHex[r.Name], r.Err)
						return
					}
				}
			}
		}(g)
	}
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Error(msg)
	}
}

// ---------------------------------------------------------------- 非法缓冲大小（防止空缓冲死循环）

func TestFileInvalidChunkSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.bin")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, cs := range []int{0, -1, -4096} {
		done := make(chan error, 1)
		go func(cs int) {
			_, err := File(Options{
				Path:       path,
				FileSize:   5,
				Algorithms: []string{"SHA256"},
				ChunkSize:  cs,
				NewState:   hashing.NewStdState,
			})
			done <- err
		}(cs)
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("chunkSize=%d: expected error", cs)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("chunkSize=%d: File hung", cs)
		}
	}
}

// TestFileNativeMatchesStdlib 验证 hashing.NewState（AVX2 汇编 + 标准库）与纯标准库
// 在整条计算链路上结果一致。
func TestFileNativeMatchesStdlib(t *testing.T) {
	data := make([]byte, 1<<20+12345)
	rand.New(rand.NewSource(3)).Read(data)
	p := filepath.Join(t.TempDir(), "native.bin")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := File(Options{
		Path:       p,
		FileSize:   int64(len(data)),
		Algorithms: hashing.Algorithms(),
		ChunkSize:  256 << 10,
		NewState:   hashing.NewState,
	})
	if err != nil {
		t.Fatal(err)
	}
	want, err := File(Options{
		Path:       p,
		FileSize:   int64(len(data)),
		Algorithms: hashing.Algorithms(),
		ChunkSize:  256 << 10,
		NewState:   hashing.NewStdState,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d results, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].Err != nil || got[i].Hex != want[i].Hex {
			t.Errorf("%s: got %s (err %v), want %s", want[i].Name, got[i].Hex, got[i].Err, want[i].Hex)
		}
	}
}
