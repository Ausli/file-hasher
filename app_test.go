package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func withClipboardReader(t *testing.T, fn func() (string, error)) {
	t.Helper()
	old := readClipboardText
	readClipboardText = fn
	t.Cleanup(func() { readClipboardText = old })
}

// captureStdout 替换 os.Stdout 并收集 fn 期间的输出。
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	return string(out)
}

// TestDoWorkClipboardMissingAlgorithm 验证剪贴板含未预置算法时触发补算并正确比对，
// 同时覆盖大小写/连字符/空白归一化以及重复候选只补算一次。
func TestDoWorkClipboardMissingAlgorithm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		clipboard string
	}{
		{"lowercase colon", "sha1:" + strings.ToLower(sha1Hello)},
		{"hyphen whitespace equals", "  SHA-1 \t=\t" + sha1Hello + "  "},
		{"duplicate candidates", "sha1:" + sha1Hello + "\nsha1:" + strings.Repeat("0", 40)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withClipboardReader(t, func() (string, error) { return tc.clipboard, nil })
			opts := &options{
				file:       path,
				algorithms: []string{"MD5", "SHA256", "SHA512"},
				chunkBytes: 4 << 20,
			}
			var code int
			out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
			if code != 0 {
				t.Fatalf("doWork = %d, want 0\n%s", code, out)
			}
			if !strings.Contains(out, "剪贴板含未预置的算法（SHA1）") {
				t.Errorf("missing supplementary computation notice:\n%s", out)
			}
			if strings.Count(out, sha1Hello) != 1 {
				t.Errorf("SHA1 result should appear exactly once, got %d:\n%s", strings.Count(out, sha1Hello), out)
			}
			if !strings.Contains(out, "✅ SHA1 一致") {
				t.Errorf("missing SHA1 clipboard match:\n%s", out)
			}
			for _, want := range []string{md5Hello, sha256Hello, sha512Hello} {
				if !strings.Contains(out, want) {
					t.Errorf("missing default algorithm result %s:\n%s", want, out)
				}
			}
		})
	}
}

// TestDoWorkClipboardMissingSHA3 验证剪贴板里带连字符的 SHA3-256 前缀能触发补算并正确比对。
func TestDoWorkClipboardMissingSHA3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withClipboardReader(t, func() (string, error) {
		return "sha3-256:" + strings.ToLower(sha3_256Hello), nil
	})
	opts := &options{
		file:       path,
		algorithms: []string{"MD5", "SHA256", "SHA512"},
		chunkBytes: 4 << 20,
	}
	var code int
	out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("doWork = %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "剪贴板含未预置的算法（SHA3-256）") {
		t.Errorf("missing supplementary computation notice:\n%s", out)
	}
	if !strings.Contains(out, "✅ SHA3-256 一致") {
		t.Errorf("missing SHA3-256 clipboard match:\n%s", out)
	}
}

// TestDoWorkClipboardMissingBLAKE3 验证剪贴板里的 blake3: 前缀能触发补算并正确比对。
func TestDoWorkClipboardMissingBLAKE3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withClipboardReader(t, func() (string, error) {
		return "blake3:" + strings.ToLower(blake3Hello), nil
	})
	opts := &options{
		file:       path,
		algorithms: []string{"MD5", "SHA256", "SHA512"},
		chunkBytes: 4 << 20,
	}
	var code int
	out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("doWork = %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "剪贴板含未预置的算法（BLAKE3）") {
		t.Errorf("missing supplementary computation notice:\n%s", out)
	}
	if !strings.Contains(out, "✅ BLAKE3 一致") {
		t.Errorf("missing BLAKE3 clipboard match:\n%s", out)
	}
}

// TestDoWorkClipboardBareSHA3StopsOnMatch 验证剪贴板裸 64 位哈希按长度依次匹配：
// 默认算法（含 SHA256）不匹配后，第 1 轮补算 SHA3-256 命中即停，不再尝试 BLAKE3。
func TestDoWorkClipboardBareSHA3StopsOnMatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withClipboardReader(t, func() (string, error) { return strings.ToLower(sha3_256Hello), nil })
	opts := &options{
		file:       path,
		algorithms: []string{"MD5", "SHA256", "SHA512"},
		chunkBytes: 4 << 20,
	}
	var code int
	out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("doWork = %d, want 0\n%s", code, out)
	}
	for _, want := range []string{
		"剪贴板裸哈希按长度依次匹配（第 1/2 轮）：SHA3-256",
		"✅ SHA3-256 一致（裸哈希按长度依次匹配）",
		sha3_256Hello,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"BLAKE3", blake3Hello, "第 2/2 轮", "\r"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("unexpected %q in output:\n%s", unwanted, out)
		}
	}
}

// TestDoWorkClipboardBareBLAKE3SecondRound 验证裸 64 位哈希为 BLAKE3 值时依次走完两轮并命中。
func TestDoWorkClipboardBareBLAKE3SecondRound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withClipboardReader(t, func() (string, error) { return strings.ToLower(blake3Hello), nil })
	opts := &options{
		file:       path,
		algorithms: []string{"MD5", "SHA256", "SHA512"},
		chunkBytes: 4 << 20,
	}
	var code int
	out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("doWork = %d, want 0\n%s", code, out)
	}
	for _, want := range []string{
		"剪贴板裸哈希按长度依次匹配（第 1/2 轮）：SHA3-256",
		"剪贴板裸哈希按长度依次匹配（第 2/2 轮）：BLAKE3",
		"✅ BLAKE3 一致（裸哈希按长度依次匹配）",
		blake3Hello,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
}

// TestDoWorkClipboardBareSHA256NoExtraCompute 验证主计算已匹配时不做任何补算。
func TestDoWorkClipboardBareSHA256NoExtraCompute(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withClipboardReader(t, func() (string, error) { return strings.ToLower(sha256Hello), nil })
	opts := &options{
		file:       path,
		algorithms: []string{"MD5", "SHA256", "SHA512"},
		chunkBytes: 4 << 20,
	}
	var code int
	out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("doWork = %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "✅ SHA256 一致（裸哈希按长度依次匹配）") {
		t.Errorf("missing SHA256 match:\n%s", out)
	}
	for _, unwanted := range []string{"依次匹配（第", "SHA3-256", "BLAKE3"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("unexpected %q in output:\n%s", unwanted, out)
		}
	}
}

// TestDoWorkClipboardBareMismatch 验证裸哈希与同长度候选全部不匹配时的报告。
func TestDoWorkClipboardBareMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withClipboardReader(t, func() (string, error) { return strings.Repeat("0", 64), nil })
	opts := &options{
		file:       path,
		algorithms: []string{"MD5", "SHA256", "SHA512"},
		chunkBytes: 4 << 20,
	}
	var code int
	out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("doWork = %d, want 0\n%s", code, out)
	}
	for _, want := range []string{
		"剪贴板裸哈希按长度依次匹配（第 1/2 轮）：SHA3-256",
		"剪贴板裸哈希按长度依次匹配（第 2/2 轮）：BLAKE3",
		"❌ 裸哈希与同长度候选均不一致（已依次尝试: SHA256、SHA3-256、BLAKE3",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
}

// TestDoWorkClipboardBareMainMissingCommonFirst 验证主计算未包含最常见算法时，
// 第 1 轮先补算最常见算法（SHA256），命中后不再尝试 SHA3-256 / BLAKE3。
func TestDoWorkClipboardBareMainMissingCommonFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withClipboardReader(t, func() (string, error) { return strings.ToLower(sha256Hello), nil })
	opts := &options{
		file:       path,
		algorithms: []string{"MD5"},
		chunkBytes: 4 << 20,
	}
	var code int
	out := captureStdout(t, func() { code = doWork(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("doWork = %d, want 0\n%s", code, out)
	}
	for _, want := range []string{
		"剪贴板裸哈希按长度依次匹配（第 1/3 轮）：SHA256",
		"✅ SHA256 一致（裸哈希按长度依次匹配）",
		sha256Hello,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in output:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"SHA3-256", "BLAKE3"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("unexpected %q in output:\n%s", unwanted, out)
		}
	}
}

// TestDoWorkComputeErrorDoesNotWaitForClipboard 验证 compute.File 提前出错时直接返回，
// 不等待仍在阻塞中的剪贴板读取；释放后后台 goroutine 可把结果写入带缓冲通道并退出。
func TestDoWorkComputeErrorDoesNotWaitForClipboard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	withClipboardReader(t, func() (string, error) {
		close(started)
		<-release
		defer close(finished)
		return "sha1:" + sha1Hello, nil
	})

	opts := &options{file: path, algorithms: []string{"BOGUS"}, chunkBytes: 4 << 20}
	codeCh := make(chan int, 1)
	out := captureStdout(t, func() {
		go func() { codeCh <- doWork(opts, time.Now()) }()

		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("clipboard reader did not start")
		}
		select {
		case code := <-codeCh:
			if code != 1 {
				t.Fatalf("doWork = %d, want 1", code)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("doWork blocked waiting for clipboard after computeHashes error")
		}
		unblock()
		select {
		case <-finished:
		case <-time.After(2 * time.Second):
			t.Fatal("clipboard goroutine did not finish after release")
		}
	})
	if !strings.Contains(out, "读取文件失败") {
		t.Errorf("missing compute error output:\n%s", out)
	}
}
