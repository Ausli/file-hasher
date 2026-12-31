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
