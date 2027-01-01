package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ausli/file-hasher/internal/checksum"
)

const helloTextForTest = "hello world\n"

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()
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

func TestDoGenerateToFileAndVerify(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte(helloTextForTest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sumPath := filepath.Join(dir, "SHA256SUMS")

	opts, err := parseArgs([]string{"-g", dir, "-o", sumPath, "-a", "SHA256", "-j", "2", "-nopause"})
	if err != nil {
		t.Fatal(err)
	}
	var code int
	out := captureStdout(t, func() { code = doGenerate(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("generate code = %d, out=%s", code, out)
	}
	requireContains(t, out, "已生成校验文件", "SHA256", "文件数: 2")

	data, err := os.ReadFile(sumPath)
	if err != nil {
		t.Fatal(err)
	}
	sumText := string(data)
	requireContains(t, sumText,
		strings.ToLower(sha256Hello)+"  hello.txt\n",
		"  sub/b.txt\n",
	)
	requireNotContains(t, sumText, "SHA256SUMS")

	// 校验通过。
	vopts, err := parseArgs([]string{"-c", sumPath, "-j", "2", "-nopause"})
	if err != nil {
		t.Fatal(err)
	}
	out = captureStdout(t, func() { code = doVerify(vopts, time.Now()) })
	if code != 0 {
		t.Fatalf("verify code = %d, out=%s", code, out)
	}
	requireContains(t, out, "通过 2 / 不一致 0 / 缺失 0 / 读取失败 0", "✅ hello.txt (SHA256)", "✅ sub/b.txt (SHA256)")

	// 篡改一个文件 → 不一致，退出码 1。
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out = captureStdout(t, func() { code = doVerify(vopts, time.Now()) })
	if code != 1 {
		t.Fatalf("tampered verify code = %d, out=%s", code, out)
	}
	requireContains(t, out, "❌ sub/b.txt (SHA256) 不一致", "通过 1 / 不一致 1 / 缺失 0 / 读取失败 0")

	// 删除文件 → 缺失，退出码 1。
	if err := os.Remove(filepath.Join(dir, "sub", "b.txt")); err != nil {
		t.Fatal(err)
	}
	out = captureStdout(t, func() { code = doVerify(vopts, time.Now()) })
	if code != 1 {
		t.Fatalf("missing verify code = %d, out=%s", code, out)
	}
	requireContains(t, out, "sub/b.txt (SHA256) 文件不存在", "通过 1 / 不一致 0 / 缺失 1 / 读取失败 0")
}

func TestDoGenerateToStdout(t *testing.T) {
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(hello, []byte(helloTextForTest), 0o644); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(b, []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	opts, err := parseArgs([]string{"-g", hello, b})
	if err != nil {
		t.Fatal(err)
	}
	var code int
	out := captureStdout(t, func() { code = doGenerate(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("code = %d, out=%q", code, out)
	}
	// stdout 模式必须是纯清单行：无标题、无空行、无耗时摘要。
	requireNotContains(t, out, "已生成", "耗时", "文件数")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdout lines = %q", lines)
	}
	parsed := checksum.ParseText(out, "")
	if len(parsed.Entries) != 2 || len(parsed.Invalid) != 0 {
		t.Fatalf("parsed stdout = %+v", parsed)
	}
	for _, e := range parsed.Entries {
		if e.Algorithm != "SHA256" || len(e.Hex) != len(sha256Hello) {
			t.Errorf("entry = %+v", e)
		}
	}
}

func TestDoGenerateFailureKeepsExistingOutput(t *testing.T) {
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(hello, []byte(helloTextForTest), 0o644); err != nil {
		t.Fatal(err)
	}
	sumPath := filepath.Join(dir, "SHA256SUMS")
	if err := os.WriteFile(sumPath, []byte("OLD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := &options{
		Generate:   true,
		Files:      []string{hello, filepath.Join(dir, "nope.txt")},
		Output:     sumPath,
		Algorithms: []string{"SHA256"},
		ChunkBytes: 4 << 20,
	}
	var code int
	errOut := captureStderr(t, func() {
		_ = captureStdout(t, func() { code = doGenerate(opts, time.Now()) })
	})
	if code != 1 {
		t.Fatalf("code = %d, stderr=%s", code, errOut)
	}
	if !strings.Contains(errOut, "nope.txt") {
		t.Fatalf("stderr = %q", errOut)
	}
	data, err := os.ReadFile(sumPath)
	if err != nil || string(data) != "OLD\n" {
		t.Fatalf("existing output changed: %q, %v", data, err)
	}
}

func TestDoVerifyFallbackAlgorithm(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte(helloTextForTest), 0o644); err != nil {
		t.Fatal(err)
	}
	sumPath := filepath.Join(dir, "B3PLAIN")
	if err := os.WriteFile(sumPath, []byte(strings.ToLower(blake3Hello)+"  hello.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts, err := parseArgs([]string{"-c", sumPath, "-a", "BLAKE3", "-nopause"})
	if err != nil {
		t.Fatal(err)
	}
	var code int
	out := captureStdout(t, func() { code = doVerify(opts, time.Now()) })
	if code != 0 {
		t.Fatalf("code = %d, out=%s", code, out)
	}
	requireContains(t, out, "✅ hello.txt (BLAKE3)", "通过 1 / 不一致 0 / 缺失 0 / 读取失败 0")
}
