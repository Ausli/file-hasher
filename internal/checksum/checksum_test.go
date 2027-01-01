package checksum

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

const (
	md5Hello      = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello     = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha256Hello   = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha3_256Hello = "A8009A7A528D87778C356DA3A55D964719E818666A04E4F960C9E2439E35F138"
	blake3Hello   = "DC5A4EDB8240B018124052C330270696F96771A63B45250A5C17D3000E823355"
)

func TestFormatLineAndRoundTrip(t *testing.T) {
	line, err := FormatLine("SHA256", strings.ToUpper(sha256Hello), "dir/a b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.ToLower(sha256Hello) + "  dir/a b.txt"; line != want {
		t.Fatalf("GNU line = %q, want %q", line, want)
	}

	// SHA3-256 与 SHA-256 长度相同，必须写标签格式，否则会被误推断为 SHA-256。
	line, err = FormatLine("SHA3-256", sha3_256Hello, "dir/a b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if want := "SHA3-256 (dir/a b.txt) = " + strings.ToLower(sha3_256Hello); line != want {
		t.Fatalf("tagged line = %q, want %q", line, want)
	}
	res := ParseText(line, "")
	if len(res.Entries) != 1 || res.Invalid != nil {
		t.Fatalf("round trip parse = %+v", res)
	}
	e := res.Entries[0]
	if e.Algorithm != "SHA3-256" || e.Hex != sha3_256Hello || e.Path != "dir/a b.txt" {
		t.Fatalf("round trip entry = %+v", e)
	}

	// BLAKE3 写标签格式；CRC32 的长度 8 在清单里可推断，写 GNU 格式。
	line, err = FormatLine("BLAKE3", blake3Hello, "x.bin")
	if err != nil {
		t.Fatal(err)
	}
	if want := "BLAKE3 (x.bin) = " + strings.ToLower(blake3Hello); line != want {
		t.Fatalf("BLAKE3 line = %q, want %q", line, want)
	}
	line, err = FormatLine("CRC32", "1A2B3C4D", "c.bin")
	if err != nil {
		t.Fatal(err)
	}
	if want := "1a2b3c4d  c.bin"; line != want {
		t.Fatalf("CRC32 line = %q, want %q", line, want)
	}
	res = ParseText(line, "")
	if len(res.Entries) != 1 || res.Entries[0].Algorithm != "CRC32" || res.Entries[0].Hex != "1A2B3C4D" {
		t.Fatalf("CRC32 round trip = %+v", res)
	}

	// GNU 转义：含反斜杠 / 换行的文件名。
	weird := "a\\b\nc"
	line, err = FormatLine("SHA256", sha256Hello, weird)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, "\\"+strings.ToLower(sha256Hello)+"  ") {
		t.Fatalf("escaped line = %q", line)
	}
	res = ParseText(line, "")
	if len(res.Entries) != 1 || res.Entries[0].Path != weird {
		t.Fatalf("escaped round trip = %+v", res)
	}

	// 标签格式无法表示含换行的文件名。
	if _, err := FormatLine("BLAKE3", blake3Hello, "a\nb"); err == nil {
		t.Fatal("expected error for newline in tagged format")
	}
	// 非法参数。
	if _, err := FormatLine("SHA256", "zz", "a"); err == nil {
		t.Fatal("expected error for invalid hex")
	}
	if _, err := FormatLine("SHA256", sha256Hello, ""); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := FormatLine("BOGUS", sha256Hello, "a"); err == nil {
		t.Fatal("expected error for unsupported algorithm")
	}
}

func TestParseGNUFormats(t *testing.T) {
	escaped := `\` + strings.ToLower(sha256Hello) + `  a\\b\nc`
	text := strings.Join([]string{
		"# comment",
		"",
		strings.ToLower(sha256Hello) + "  hello.txt",
		strings.ToUpper(md5Hello) + " *bin.dat",
		sha1Hello + " single.txt",
		escaped,
	}, "\n")
	res := ParseText(text, "")
	if len(res.Invalid) != 0 {
		t.Fatalf("unexpected invalid: %+v", res.Invalid)
	}
	if len(res.Entries) != 4 {
		t.Fatalf("entries = %+v", res.Entries)
	}
	want := []struct {
		algo, hex, path string
		line            int
	}{
		{"SHA256", sha256Hello, "hello.txt", 3},
		{"MD5", md5Hello, "bin.dat", 4},
		{"SHA1", sha1Hello, "single.txt", 5},
		{"SHA256", sha256Hello, "a\\b\nc", 6},
	}
	for i, w := range want {
		e := res.Entries[i]
		if e.Algorithm != w.algo || e.Hex != w.hex || e.Path != w.path || e.Line != w.line {
			t.Errorf("entry[%d] = %+v, want %+v", i, e, w)
		}
	}
}

func TestParseFallbackAndInvalidLines(t *testing.T) {
	// 无算法前缀的行可用 -a 指定算法；未指定时按长度推断（含 CRC32，与剪贴板裸 8 位规则不同）。
	for _, tc := range []struct {
		algo, line, wantAlgo string
		ok                   bool
	}{
		{"BLAKE3", strings.ToLower(blake3Hello) + "  h.txt", "BLAKE3", true},
		{"SHA3-256", strings.ToLower(sha3_256Hello) + "  h.txt", "SHA3-256", true},
		{"CRC32", "1a2b3c4d  c.bin", "CRC32", true},
		{"", "1a2b3c4d  c.bin", "CRC32", true},
		{"SHA256", strings.ToLower(md5Hello) + "  h.txt", "", false}, // 长度不匹配
		{"", "1a2b3c  x.bin", "", false},                             // 不支持的长度
	} {
		res := ParseText(tc.line, tc.algo)
		if tc.ok {
			if len(res.Entries) != 1 || res.Invalid != nil {
				t.Errorf("fallback %q line %q: %+v", tc.algo, tc.line, res)
				continue
			}
			if res.Entries[0].Algorithm != tc.wantAlgo {
				t.Errorf("fallback %q line %q algo = %q, want %q", tc.algo, tc.line, res.Entries[0].Algorithm, tc.wantAlgo)
			}
		} else if len(res.Invalid) != 1 || len(res.Entries) != 0 {
			t.Errorf("expected invalid for fallback %q line %q: %+v", tc.algo, tc.line, res)
		}
	}

	lines := []string{
		"not a checksum",
		strings.Repeat("a", 33) + "  odd.txt",
		"MD4 (x) = " + strings.Repeat("a", 32),
		"SHA256 (x) = " + strings.Repeat("a", 63),
		strings.Repeat("a", 64), // 没有分隔符和文件名
	}
	res := ParseText(strings.Join(lines, "\n"), "")
	if len(res.Entries) != 0 || len(res.Invalid) != len(lines) {
		t.Fatalf("invalid result = %+v", res)
	}
	for i, issue := range res.Invalid {
		if issue.Line != i+1 || issue.Reason == "" {
			t.Errorf("issue[%d] = %+v", i, issue)
		}
	}
	if !strings.Contains(res.Invalid[2].Reason, "不支持的算法") {
		t.Errorf("unsupported algorithm reason = %q", res.Invalid[2].Reason)
	}
}

func TestParseBSDFormats(t *testing.T) {
	lines := []string{
		"SHA-256 (a b.txt) = " + sha256Hello,
		"sha3-256(a.txt)=" + strings.ToLower(sha3_256Hello),
		"BLAKE3 (x) = " + blake3Hello,
		"CRC32 (c.bin) = 1a2b3c4d",
		"SHA256 (a)b.txt) = " + sha256Hello,
	}
	res := ParseText(strings.Join(lines, "\n"), "")
	if len(res.Invalid) != 0 || len(res.Entries) != len(lines) {
		t.Fatalf("BSD parse = %+v", res)
	}
	want := []struct{ algo, hex, path string }{
		{"SHA256", sha256Hello, "a b.txt"},
		{"SHA3-256", sha3_256Hello, "a.txt"},
		{"BLAKE3", blake3Hello, "x"},
		{"CRC32", "1A2B3C4D", "c.bin"},
		{"SHA256", sha256Hello, "a)b.txt"},
	}
	for i, w := range want {
		e := res.Entries[i]
		if e.Algorithm != w.algo || e.Hex != w.hex || e.Path != w.path {
			t.Errorf("entry[%d] = %+v, want %+v", i, e, w)
		}
	}
}

func TestParseFileBOM(t *testing.T) {
	content := "# comment\r\n" + strings.ToLower(sha256Hello) + "  hello.txt\r\n"
	dir := t.TempDir()

	utf8Path := filepath.Join(dir, "utf8.sums")
	if err := os.WriteFile(utf8Path, append([]byte{0xEF, 0xBB, 0xBF}, []byte(content)...), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ParseFile(utf8Path, "")
	if err != nil || len(res.Entries) != 1 || res.Entries[0].Path != "hello.txt" {
		t.Fatalf("UTF-8 BOM parse = %+v, %v", res, err)
	}

	utf16Path := filepath.Join(dir, "utf16.sums")
	u := utf16.Encode([]rune(content))
	buf := []byte{0xFF, 0xFE}
	for _, v := range u {
		var tmp [2]byte
		binary.LittleEndian.PutUint16(tmp[:], v)
		buf = append(buf, tmp[:]...)
	}
	if err := os.WriteFile(utf16Path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = ParseFile(utf16Path, "")
	if err != nil || len(res.Entries) != 1 || res.Entries[0].Path != "hello.txt" {
		t.Fatalf("UTF-16LE BOM parse = %+v, %v", res, err)
	}
}
