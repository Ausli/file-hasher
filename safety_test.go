package main

// 对抗性安全测试：故障注入、反压死锁、goroutine/句柄/堆泄漏、并发压力、
// 病态剪贴板文本与命令行参数，以及解析器与旧正则实现的对拍（Fuzz）。
// 这些测试不依赖具体平台，随 go test ./... 一起跑。

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------- 故障注入：Write 报错的工作线程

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

func TestComputeHashesFailingWorker(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 256<<10)
	rand.New(rand.NewSource(7)).Read(data)
	path := filepath.Join(dir, "f.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := strings.ToUpper(hex.EncodeToString(sum[:]))

	var results []algResult
	var err error
	done := make(chan struct{})
	go func() {
		results, err = computeHashes(path, []string{"FAIL3", "OK", "FAIL1"}, 4<<10, func(name string) (hashState, error) {
			switch name {
			case "FAIL3":
				return &failingState{failAt: 3, h: sha256.New()}, nil
			case "FAIL1":
				return &failingState{failAt: 1, h: sha256.New()}, nil
			default:
				return &stdState{sha256.New()}, nil
			}
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("computeHashes deadlocked with failing workers")
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results", len(results))
	}
	if results[0].err == nil {
		t.Error("FAIL3 should have error")
	}
	if results[1].err != nil || results[1].hex != want {
		t.Errorf("OK = %s (err %v), want %s", results[1].hex, results[1].err, want)
	}
	if results[2].err == nil {
		t.Error("FAIL1 should have error")
	}
	// 故障之后再跑一次正常任务，确认缓冲池/通道状态没有被污染
	res, err := computeHashes(path, []string{"SHA256"}, 4<<10, newNativeState)
	if err != nil || len(res) != 1 || res[0].err != nil || res[0].hex != want {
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

func TestComputeHashesSmallChunksSlowWorker(t *testing.T) {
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
	var res []algResult
	var err error
	go func() {
		res, err = computeHashes(path, []string{"SLOW", "FAST"}, 61, func(name string) (hashState, error) {
			if name == "SLOW" {
				return &slowState{h: sha256.New(), delay: 20 * time.Microsecond}, nil
			}
			return &stdState{sha256.New()}, nil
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
		if r.err != nil || r.hex != want {
			t.Errorf("%s: %s (err %v), want %s", r.name, r.hex, r.err, want)
		}
	}
}

// ---------------------------------------------------------------- goroutine / 句柄 / 堆泄漏

func TestComputeHashesNoLeaks(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 1<<20)
	rand.New(rand.NewSource(9)).Read(data)
	path := filepath.Join(dir, "leak.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	// 预热
	if _, err := computeHashes(path, []string{"MD5", "SHA256", "SHA512"}, 64<<10, newNativeState); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	baseG := runtime.NumGoroutine()
	var m1 runtime.MemStats
	runtime.ReadMemStats(&m1)

	badFactory := func(string) (hashState, error) { return nil, fmt.Errorf("injected create error") }
	for i := 0; i < 100; i++ {
		if _, err := computeHashes(path, []string{"MD5", "SHA256", "SHA512"}, 64<<10, newNativeState); err != nil {
			t.Fatal(err)
		}
		// 错误路径：状态创建失败
		if _, err := computeHashes(path, []string{"BOGUS", "SHA256"}, 64<<10, badFactory); err == nil {
			t.Fatal("expected create error")
		}
		// 错误路径：文件不存在
		if _, err := computeHashes(filepath.Join(dir, "nope.bin"), []string{"SHA256"}, 64<<10, newNativeState); err == nil {
			t.Fatal("expected open error")
		}
		// 错误路径：路径是目录
		_, _ = computeHashes(dir, []string{"SHA256"}, 64<<10, newNativeState)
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

func TestComputeHashesConcurrent(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 512<<10)
	rand.New(rand.NewSource(10)).Read(data)
	path := filepath.Join(dir, "c.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	algs := []string{"MD5", "SHA256", "SHA512"}
	want, err := computeHashes(path, algs, 64<<10, newStdState)
	if err != nil {
		t.Fatal(err)
	}
	wantHex := map[string]string{}
	for _, r := range want {
		wantHex[r.name] = r.hex
	}

	chunks := []int{64, 1000, 4096, 64 << 10, 1 << 20}
	var wg sync.WaitGroup
	errCh := make(chan string, 128)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				chunk := chunks[(g+i)%len(chunks)]
				factory := newNativeState
				if (g+i)%2 == 0 {
					factory = newStdState
				}
				res, err := computeHashes(path, algs, chunk, factory)
				if err != nil {
					errCh <- fmt.Sprintf("g=%d i=%d err=%v", g, i, err)
					return
				}
				for _, r := range res {
					if r.err != nil || r.hex != wantHex[r.name] {
						errCh <- fmt.Sprintf("g=%d i=%d %s=%s want %s err=%v", g, i, r.name, r.hex, wantHex[r.name], r.err)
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

func TestComputeHashesInvalidChunkSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.bin")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, cs := range []int{0, -1, -4096} {
		done := make(chan error, 1)
		go func(cs int) {
			_, err := computeHashes(path, []string{"SHA256"}, cs, newStdState)
			done <- err
		}(cs)
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("chunkSize=%d: expected error", cs)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("chunkSize=%d: computeHashes hung", cs)
		}
	}
}

// ---------------------------------------------------------------- 病态输入：剪贴板解析 / 命令行解析

func TestClipboardPathological(t *testing.T) {
	inputs := []string{
		strings.Repeat("a", 1<<20),
		strings.Repeat("0", 1<<20),
		strings.Repeat("sha256:", 1<<17),
		strings.Repeat("sha256 (", 1<<17) + strings.Repeat("a", 1<<17),
		strings.Repeat(" ", 1<<20),
		strings.Repeat("sha256: ", 1<<17),
		strings.Repeat("f", 1<<20) + " " + strings.Repeat("a", 1<<20),
	}
	for i, in := range inputs {
		start := time.Now()
		got := parseClipboardHashes(in)
		elapsed := time.Since(start)
		if elapsed > 300*time.Millisecond {
			t.Errorf("input %d (len=%d) too slow: %v", i, len(in), elapsed)
		}
		_ = got
	}
}

func TestParseArgsWeird(t *testing.T) {
	cases := [][]string{
		{"-b", "0", "x"}, {"-b", "-1", "x"}, {"-b", "257", "x"}, {"-b", "abc", "x"},
		{"-b", "999999999999999999999999", "x"}, {"-BufferSize", "4095", "x"}, {"-BufferSize", "4096", "x"},
		{"-BufferSize", "67108865", "x"}, {"-a", "", "x"}, {"-a", strings.Repeat("a", 1<<16), "x"},
		{"-FilePath", "x", "-FilePath", "y"}, {strings.Repeat("-", 1<<12)}, {"\x00"}, {"x", "-unknown"},
		{"-install-menu", strings.Repeat("z", 1<<16)}, {"-a=SHA256,SHA512", "x"}, {"-b=1", "x"},
	}
	for _, args := range cases {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("parseArgs panicked on %q: %v", args, r)
				}
			}()
			_, _ = parseArgs(args)
		}()
	}
}

// ---------------------------------------------------------------- 剪贴板解析：与旧正则实现对拍

var (
	refReClipAlgoSep = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*[:=][ \t]*([0-9a-f]{32,128})`)
	refReClipBsd     = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*\([^)\r\n]{0,512}\)[ \t]*=[ \t]*([0-9a-f]{32,128})`)
	refReClipHexLine = regexp.MustCompile(`(?i)^[ \t]*(?:#+[ \t]*)?([0-9a-f]{32,128})(?:[ \t]|$)`)
)

// parseClipboardHashesRef 是手写扫描之前的正则实现，作为语义基准用于对拍。
func parseClipboardHashesRef(text string) []clipCandidate {
	var out []clipCandidate
	seen := make(map[string]bool)
	add := func(algo, rawAlgo, hex string) {
		hex = strings.ToUpper(hex)
		key := algo + "|" + hex
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, clipCandidate{algo: algo, rawAlgo: rawAlgo, hex: hex})
	}
	for _, m := range refReClipAlgoSep.FindAllStringSubmatch(text, 32) {
		raw, hex := m[1], m[2]
		if algo, ok := normalizeAlgoName(raw); ok {
			add(algo, raw, hex)
		} else if looksLikeUnsupportedHash(raw) {
			add("", raw, hex)
		}
	}
	for _, m := range refReClipBsd.FindAllStringSubmatch(text, 32) {
		raw, hex := m[1], m[2]
		if algo, ok := normalizeAlgoName(raw); ok {
			add(algo, raw, hex)
		} else if looksLikeUnsupportedHash(raw) {
			add("", raw, hex)
		}
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if m := refReClipHexLine.FindStringSubmatch(line); m != nil {
			hex := m[1]
			if algo := algoFromHexLen(len(hex)); algo != "" {
				add(algo, "", hex)
			}
		}
	}
	return out
}

func genRandomClipboardText(rng *rand.Rand) string {
	algoNames := []string{"sha256", "SHA256", "SHA-512", "sha-256", "md5", "MD5", "sha1", "SHA", "sha3-256", "blake3", "sha_256", "x", "ab", "abc-def_ghi", "a234567890123456", "a2345678901234567", "1abc", "-abc", "k", "sm3"}
	seps := []string{":", " = ", "=", ":", "  :  ", "：", " :", ": ", "\t=\t"}
	files := []string{"", "file.bin", "a b c.zip", "x(y)z", "(nested)", strings.Repeat("n", 600)}
	hexChars := "0123456789abcdefABCDEF"
	randHex := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(hexChars[rng.Intn(len(hexChars))])
		}
		return b.String()
	}
	randNoise := func(n int) string {
		chars := "abcXYZ01239 \t\r\n()#:=-_.，。"
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(chars[rng.Intn(len(chars))])
		}
		return b.String()
	}
	var b strings.Builder
	parts := 1 + rng.Intn(6)
	for p := 0; p < parts; p++ {
		switch rng.Intn(6) {
		case 0:
			b.WriteString(algoNames[rng.Intn(len(algoNames))])
			b.WriteString(seps[rng.Intn(len(seps))])
			b.WriteString(randHex(28 + rng.Intn(40)))
		case 1:
			b.WriteString(algoNames[rng.Intn(len(algoNames))])
			b.WriteString(" (")
			b.WriteString(files[rng.Intn(len(files))])
			b.WriteString(") = ")
			b.WriteString(randHex(32 + rng.Intn(20)))
		case 2:
			b.WriteString(randNoise(rng.Intn(20)))
		case 3:
			b.WriteString("\n")
		case 4:
			b.WriteString("  # ")
			b.WriteString(randHex(30 + rng.Intn(20)))
			b.WriteString("  file")
		case 5:
			b.WriteString(algoNames[rng.Intn(len(algoNames))])
			b.WriteString(" (f) = ")
			b.WriteString(randHex(0))
		}
		b.WriteString(randNoise(rng.Intn(3)))
	}
	return b.String()
}

func diffClipCandidates(a, b []clipCandidate) string {
	if len(a) != len(b) {
		return fmt.Sprintf("len %d != %d\nref=%+v\ngot=%+v", len(a), len(b), a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			return fmt.Sprintf("idx %d: %+v != %+v\nref=%+v\ngot=%+v", i, a[i], b[i], a, b)
		}
	}
	return ""
}

func TestParseClipboardMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 4000; i++ {
		in := genRandomClipboardText(rng)
		if msg := diffClipCandidates(parseClipboardHashesRef(in), parseClipboardHashes(in)); msg != "" {
			t.Fatalf("iter %d input %q: %s", i, in, msg)
		}
	}
}

// ---------------------------------------------------------------- Fuzz 目标

func FuzzParseClipboard(f *testing.F) {
	f.Add("sha256:" + strings.Repeat("ab", 32))
	f.Add("SHA256 (file.bin) = " + strings.Repeat("cd", 32))
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		got := parseClipboardHashes(s)
		for _, c := range got {
			if len(c.hex) < 32 || len(c.hex) > 128 {
				t.Fatalf("bad hex len %d", len(c.hex))
			}
		}
		if msg := diffClipCandidates(parseClipboardHashesRef(s), got); msg != "" {
			t.Fatalf("input %q: %s", s, msg)
		}
	})
}

func FuzzParseArgs(f *testing.F) {
	f.Add("file.bin\x00-a\x00SHA256")
	f.Add("-b\x001\x00x")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = parseArgs(strings.Split(s, "\x00"))
	})
}
