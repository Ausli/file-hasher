package checksum

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const helloText = "hello world\n"

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateDirectory(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), helloText)
	writeTestFile(t, filepath.Join(root, "sub", "b.txt"), "second\n")
	// 已存在的输出文件在递归目录里应被排除。
	sumPath := filepath.Join(root, "SHA256SUMS")
	writeTestFile(t, sumPath, "stale\n")

	res, err := Generate(GenerateOptions{
		Inputs:     []string{root},
		OutputPath: sumPath,
		Algorithm:  "SHA256",
		ChunkBytes: 1 << 20,
		Jobs:       4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failures) != 0 {
		t.Fatalf("failures = %+v", res.Failures)
	}
	if len(res.Files) != 2 {
		t.Fatalf("files = %+v", res.Files)
	}
	if res.TotalBytes != int64(len(helloText)+len("second\n")) {
		t.Fatalf("total bytes = %d", res.TotalBytes)
	}
	byPath := make(map[string]GeneratedFile)
	for _, f := range res.Files {
		byPath[f.Path] = f
	}
	a, ok := byPath["a.txt"]
	if !ok {
		t.Fatalf("missing a.txt in %+v", byPath)
	}
	if a.Line != strings.ToLower(sha256Hello)+"  a.txt" || a.Hex != sha256Hello {
		t.Fatalf("a.txt entry = %+v", a)
	}
	b, ok := byPath["sub/b.txt"]
	if !ok {
		t.Fatalf("missing sub/b.txt in %+v", byPath)
	}
	if !strings.HasSuffix(b.Line, "  sub/b.txt") {
		t.Fatalf("sub/b.txt line = %q", b.Line)
	}
}

func TestGenerateStdoutBaseDirAndTagged(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), helloText)
	t.Chdir(root)

	res, err := Generate(GenerateOptions{Inputs: []string{"a.txt"}, Algorithm: "MD5", Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Path != "a.txt" ||
		res.Files[0].Line != strings.ToLower(md5Hello)+"  a.txt" {
		t.Fatalf("MD5 stdout generate = %+v", res)
	}

	// 非 SHA-2 算法写标签格式并能被 ParseText 还原。
	res, err = Generate(GenerateOptions{Inputs: []string{"a.txt"}, Algorithm: "BLAKE3", Jobs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Line != "BLAKE3 (a.txt) = "+strings.ToLower(blake3Hello) {
		t.Fatalf("BLAKE3 generate = %+v", res)
	}
	parsed := ParseText(res.Files[0].Line, "")
	if len(parsed.Entries) != 1 || parsed.Entries[0].Algorithm != "BLAKE3" {
		t.Fatalf("tagged parse = %+v", parsed)
	}
}

func TestGenerateDedupeAndErrors(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	writeTestFile(t, file, helloText)

	// 目录与其中的文件重复传入时去重。
	res, err := Generate(GenerateOptions{Inputs: []string{root, file}, Algorithm: "SHA256", Jobs: 2})
	if err != nil || len(res.Files) != 1 {
		t.Fatalf("dedupe = %+v, %v", res, err)
	}

	empty := t.TempDir()
	if _, err := Generate(GenerateOptions{Inputs: []string{empty}, Algorithm: "SHA256"}); err == nil {
		t.Fatal("expected error for empty directory")
	}
	if _, err := Generate(GenerateOptions{Inputs: []string{filepath.Join(root, "nope.txt")}, Algorithm: "SHA256"}); err == nil {
		t.Fatal("expected error for missing input")
	}
	if _, err := Generate(GenerateOptions{Inputs: []string{file}, Algorithm: "SHA256,MD5"}); err == nil {
		t.Fatal("expected error for multiple algorithms")
	}
}

func setupVerifyDir(t *testing.T) (dir, sumPath string) {
	t.Helper()
	dir = t.TempDir()
	writeTestFile(t, filepath.Join(dir, "hello.txt"), helloText)
	writeTestFile(t, filepath.Join(dir, "sub", "b.txt"), "second\n")
	sumPath = filepath.Join(dir, "SHA256SUMS")
	res, err := Generate(GenerateOptions{
		Inputs:     []string{dir},
		OutputPath: sumPath,
		Algorithm:  "SHA256",
		ChunkBytes: 1 << 20,
		Jobs:       2,
	})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range res.Files {
		b.WriteString(f.Line)
		b.WriteByte('\n')
	}
	writeTestFile(t, sumPath, b.String())
	return dir, sumPath
}

func TestVerifyAllPassRelativeToChecksumDir(t *testing.T) {
	_, sumPath := setupVerifyDir(t)
	// 校验相对路径以清单所在目录为基准，与当前工作目录无关。
	other := t.TempDir()
	t.Chdir(other)

	res, err := Verify(VerifyOptions{ChecksumFile: sumPath, ChunkBytes: 1 << 20, Jobs: 4})
	if err != nil {
		t.Fatal(err)
	}
	c := res.Counts()
	if c.OK != 2 || c.Mismatch != 0 || c.Missing != 0 || c.ReadError != 0 || c.Invalid != 0 {
		t.Fatalf("counts = %+v, items = %+v", c, res.Items)
	}
	if res.Items[0].Entry.Path != "hello.txt" || res.Items[0].ActualHex != sha256Hello {
		t.Fatalf("item = %+v", res.Items[0])
	}
	if res.Items[1].Entry.Path != "sub/b.txt" {
		t.Fatalf("item[1] = %+v", res.Items[1])
	}
}

func TestVerifyStatusesAndGrouping(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "hello.txt"), helloText)
	if err := os.MkdirAll(filepath.Join(dir, "adir"), 0o755); err != nil {
		t.Fatal(err)
	}
	sumPath := filepath.Join(dir, "SUMS")
	lines := []string{
		strings.ToLower(md5Hello) + "  hello.txt",
		"SHA256 (hello.txt) = " + strings.ToLower(sha256Hello),
		strings.Repeat("0", 64) + "  hello.txt",
		strings.ToLower(sha256Hello) + "  missing.txt",
		strings.ToLower(sha256Hello) + "  adir",
		"not a checksum line",
	}
	if err := os.WriteFile(sumPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Verify(VerifyOptions{ChecksumFile: sumPath, Jobs: 4})
	if err != nil {
		t.Fatal(err)
	}
	c := res.Counts()
	if c.OK != 2 || c.Mismatch != 1 || c.Missing != 1 || c.ReadError != 1 || c.Invalid != 1 {
		t.Fatalf("counts = %+v items=%+v invalid=%+v", c, res.Items, res.Invalid)
	}
	if res.Items[0].Status != StatusOK || res.Items[0].Entry.Algorithm != "MD5" {
		t.Errorf("md5 item = %+v", res.Items[0])
	}
	if res.Items[1].Status != StatusOK || res.Items[1].Entry.Algorithm != "SHA256" {
		t.Errorf("sha256 item = %+v", res.Items[1])
	}
	if res.Items[2].Status != StatusMismatch || res.Items[2].ActualHex != sha256Hello {
		t.Errorf("mismatch item = %+v", res.Items[2])
	}
	if res.Items[3].Status != StatusMissing {
		t.Errorf("missing item = %+v", res.Items[3])
	}
	if res.Items[4].Status != StatusReadError || res.Items[4].Err == nil {
		t.Errorf("dir item = %+v", res.Items[4])
	}
	if res.Invalid[0].Line != 6 {
		t.Errorf("invalid issue = %+v", res.Invalid[0])
	}
}

func TestVerifyFallbackAndAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello.txt")
	writeTestFile(t, hello, helloText)

	// 无算法前缀的 BLAKE3 行：不指定 -a 会被按长度推断成 SHA256（不一致）。
	plain := filepath.Join(dir, "B3PLAIN")
	if err := os.WriteFile(plain, []byte(strings.ToLower(blake3Hello)+"  hello.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Verify(VerifyOptions{ChecksumFile: plain})
	if err != nil {
		t.Fatal(err)
	}
	if c := res.Counts(); c.Mismatch != 1 {
		t.Fatalf("plain blake3 without fallback counts = %+v", c)
	}
	res, err = Verify(VerifyOptions{ChecksumFile: plain, FallbackAlgorithm: "BLAKE3"})
	if err != nil {
		t.Fatal(err)
	}
	if c := res.Counts(); c.OK != 1 {
		t.Fatalf("plain blake3 with fallback counts = %+v", c)
	}

	// 绝对路径条目（统一 / 分隔）。
	absSum := filepath.Join(dir, "ABS")
	if err := os.WriteFile(absSum, []byte(strings.ToLower(sha256Hello)+"  "+filepath.ToSlash(hello)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Verify(VerifyOptions{ChecksumFile: absSum})
	if err != nil {
		t.Fatal(err)
	}
	if c := res.Counts(); c.OK != 1 {
		t.Fatalf("absolute path verify counts = %+v", c)
	}
}

func TestVerifyEmptyAndInvalidOnly(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "EMPTY")
	if err := os.WriteFile(empty, []byte("# only comment\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(VerifyOptions{ChecksumFile: empty}); err == nil {
		t.Fatal("expected error for empty checksum file")
	}

	invalid := filepath.Join(dir, "INVALID")
	if err := os.WriteFile(invalid, []byte("garbage line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Verify(VerifyOptions{ChecksumFile: invalid})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 0 || len(res.Invalid) != 1 {
		t.Fatalf("invalid-only result = %+v", res)
	}
	if _, err := Verify(VerifyOptions{ChecksumFile: filepath.Join(dir, "missing.sums")}); err == nil {
		t.Fatal("expected error for missing checksum file")
	}
}
