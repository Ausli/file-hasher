package main

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	md5Hello    = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello   = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha224Hello = "95041DD60AB08C0BF5636D50BE85FE9790300F39EB84602858A9B430"
	sha256Hello = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha384Hello = "6B3B69FF0A404F28D75E98A066D3FC64FFFD9940870CC68BECE28545B9A75086B343D7A1366838083E4B8F3CA6FD3C80"
	sha512Hello = "DB3974A97F2407B7CAE1AE637C0030687A11913274D578492558E39C16C017DE84EACDC8C62FE34EE4E12B4B1428817F09B6A2760C3F8A664CEAE94D2434A593"
)

func TestParseClipboardHashes(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		algo  string
		hex   string
		count int
	}{
		{"prefix colon lowercase", "sha256:" + strings.ToLower(sha256Hello), "SHA256", sha256Hello, 1},
		{"prefix equals uppercase", "SHA256 = " + sha256Hello, "SHA256", sha256Hello, 1},
		{"prefix hyphenated", "SHA-512: " + strings.ToLower(sha512Hello), "SHA512", sha512Hello, 1},
		{"prefix sha224", "SHA-224: " + strings.ToLower(sha224Hello), "SHA224", sha224Hello, 1},
		{"raw hex sha224", strings.ToLower(sha224Hello), "SHA224", sha224Hello, 1},
		{"prefix inside sentence", "校验值 sha256:" + strings.ToLower(sha256Hello) + " 请核对", "SHA256", sha256Hello, 1},
		{"raw hex sha512", strings.ToLower(sha512Hello), "SHA512", sha512Hello, 1},
		{"raw hex md5", strings.ToLower(md5Hello), "MD5", md5Hello, 1},
		{"raw hex sha1", strings.ToLower(sha1Hello), "SHA1", sha1Hello, 1},
		{"sha256sum line", strings.ToLower(sha256Hello) + "  setup.exe", "SHA256", sha256Hello, 1},
		{"bsd style", "SHA256 (setup.exe) = " + strings.ToLower(sha256Hello), "SHA256", sha256Hello, 1},
		{"unsupported sha3", "sha3-256:" + strings.ToLower(sha256Hello), "", sha256Hello, 1},
		{"plain text", "hello world, no hash here", "", "", 0},
		{"empty", "", "", "", 0},
		{"whitespace only", "   \n\t ", "", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseClipboardHashes(c.text)
			if c.count == 0 {
				if len(got) != 0 {
					t.Fatalf("expected no candidates, got %+v", got)
				}
				return
			}
			if len(got) != c.count {
				t.Fatalf("expected %d candidate(s), got %d: %+v", c.count, len(got), got)
			}
			if got[0].algo != c.algo || got[0].hex != c.hex {
				t.Fatalf("got %+v, want algo=%q hex=%q", got[0], c.algo, c.hex)
			}
		})
	}
}

func TestParseClipboardHashesMultiple(t *testing.T) {
	text := "下载说明\r\nsha256:" + strings.ToLower(sha256Hello) + "\r\nMD5: " + strings.ToLower(md5Hello) + "\r\n"
	got := parseClipboardHashes(text)
	if len(got) != 2 {
		t.Fatalf("expected 2 candidates, got %d: %+v", len(got), got)
	}
	if got[0].algo != "SHA256" || got[1].algo != "MD5" {
		t.Fatalf("unexpected order: %+v", got)
	}
}

func TestNormalizeAlgorithms(t *testing.T) {
	got, err := normalizeAlgorithms([]string{"md5, sha256;MD5、sha512"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"MD5", "SHA256", "SHA512"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := normalizeAlgorithms([]string{"sha999"}); err == nil {
		t.Fatal("expected error for unsupported algorithm")
	}
	got, err = normalizeAlgorithms([]string{"sha224, sha384, sha512"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "SHA224,SHA384,SHA512" {
		t.Fatalf("got %v", got)
	}
	if _, err := normalizeAlgorithms([]string{" , "}); err == nil {
		t.Fatal("expected error for empty algorithm list")
	}
}

func TestParseArgs(t *testing.T) {
	opts, err := parseArgs([]string{"-FilePath", `C:\tmp\a b.bin`})
	if err != nil {
		t.Fatal(err)
	}
	if opts.file != `C:\tmp\a b.bin` {
		t.Fatalf("file = %q", opts.file)
	}
	if strings.Join(opts.algorithms, ",") != "MD5,SHA256,SHA512" {
		t.Fatalf("default algorithms = %v", opts.algorithms)
	}
	if opts.chunkBytes != 4<<20 || opts.noPause || opts.noClipboard {
		t.Fatalf("unexpected defaults: %+v", opts)
	}

	opts, err = parseArgs([]string{"a.bin", "-a", "SHA1,SHA256", "-NoPause", "-NoClipboard", "-b", "8"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.file != "a.bin" || strings.Join(opts.algorithms, ",") != "SHA1,SHA256" || !opts.noPause || !opts.noClipboard || opts.chunkBytes != 8<<20 {
		t.Fatalf("unexpected options: %+v", opts)
	}

	opts, err = parseArgs([]string{"-FilePath=x.bin", "-BufferSize", "1048576", "-a=md5"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.file != "x.bin" || opts.chunkBytes != 1<<20 || strings.Join(opts.algorithms, ",") != "MD5" {
		t.Fatalf("unexpected options: %+v", opts)
	}

	if opts, err := parseArgs([]string{"-h"}); err != nil || !opts.help {
		t.Fatalf("-h should set help, got %+v, %v", opts, err)
	}
	if _, err := parseArgs([]string{"-Bogus", "x.bin"}); err == nil {
		t.Fatal("expected error for unknown flag")
	}
	if _, err := parseArgs([]string{"a.bin", "b.bin"}); err == nil {
		t.Fatal("expected error for two files")
	}
	if _, err := parseArgs(nil); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestParseMenuArgs(t *testing.T) {
	opts, err := parseArgs([]string{"-install-menu"})
	if err != nil || !opts.installMenu || opts.menuMode != "" || opts.uninstallMenu {
		t.Fatalf("-install-menu: %+v, %v", opts, err)
	}
	opts, err = parseArgs([]string{"-install-menu", "all"})
	if err != nil || !opts.installMenu || opts.menuMode != "all" {
		t.Fatalf("-install-menu all: %+v, %v", opts, err)
	}
	opts, err = parseArgs([]string{"-uninstall-menu"})
	if err != nil || !opts.uninstallMenu || opts.installMenu {
		t.Fatalf("-uninstall-menu: %+v, %v", opts, err)
	}
}

func TestComputeHashesKnownVectors(t *testing.T) {
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(hello, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	results, err := computeHashes(hello, supportedAlgorithms, 4<<20, newStdState)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"MD5":    md5Hello,
		"SHA1":   sha1Hello,
		"SHA224": sha224Hello,
		"SHA256": sha256Hello,
		"SHA384": sha384Hello,
		"SHA512": sha512Hello,
	}
	if len(results) != len(want) {
		t.Fatalf("got %d results, want %d", len(results), len(want))
	}
	for _, r := range results {
		if r.err != nil {
			t.Fatalf("%s: %v", r.name, r.err)
		}
		if r.hex != want[r.name] {
			t.Errorf("%s = %s, want %s", r.name, r.hex, want[r.name])
		}
	}

	empty := filepath.Join(dir, "empty.bin")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	results, err = computeHashes(empty, []string{"MD5", "SHA256", "SHA512"}, 1024, newStdState)
	if err != nil {
		t.Fatal(err)
	}
	emptyWant := map[string]string{
		"MD5":    "D41D8CD98F00B204E9800998ECF8427E",
		"SHA256": "E3B0C44298FC1C149AFBF4C8996FB92427AE41E4649B934CA495991B7852B855",
		"SHA512": "CF83E1357EEFB8BDF1542850D66D8007D620E4050B5715DC83F4A921D36CE9CE47D0D13C5D85F2B0FF8318D2877EEC2F63B931BD47417A81A538327AF927DA3E",
	}
	for _, r := range results {
		if r.err != nil || r.hex != emptyWant[r.name] {
			t.Errorf("empty %s = %s (err %v), want %s", r.name, r.hex, r.err, emptyWant[r.name])
		}
	}
}

func TestComputeHashesChunkBoundaries(t *testing.T) {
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
	results, err := computeHashes(p, supportedAlgorithms, 4093, newStdState)
	if err != nil {
		t.Fatal(err)
	}
	m := md5.Sum(data)
	s1 := sha1.Sum(data)
	s224 := sha256.Sum224(data)
	s256 := sha256.Sum256(data)
	s384 := sha512.Sum384(data)
	s512 := sha512.Sum512(data)
	want := map[string]string{
		"MD5":    strings.ToUpper(hex.EncodeToString(m[:])),
		"SHA1":   strings.ToUpper(hex.EncodeToString(s1[:])),
		"SHA224": strings.ToUpper(hex.EncodeToString(s224[:])),
		"SHA256": strings.ToUpper(hex.EncodeToString(s256[:])),
		"SHA384": strings.ToUpper(hex.EncodeToString(s384[:])),
		"SHA512": strings.ToUpper(hex.EncodeToString(s512[:])),
	}
	for _, r := range results {
		if r.err != nil {
			t.Fatalf("%s: %v", r.name, r.err)
		}
		if r.hex != want[r.name] {
			t.Errorf("%s = %s, want %s", r.name, r.hex, want[r.name])
		}
	}
}

func TestComputeHashesMissingFile(t *testing.T) {
	if _, err := computeHashes(filepath.Join(t.TempDir(), "no-such-file"), []string{"MD5"}, 1024, newStdState); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestFormatFileSize(t *testing.T) {
	cases := map[int64]string{
		0:       "0 B",
		1023:    "1023 B",
		1024:    "1.00 KB",
		1536:    "1.50 KB",
		1 << 20: "1.00 MB",
	}
	for in, want := range cases {
		if got := formatFileSize(in); got != want {
			t.Errorf("formatFileSize(%d) = %q, want %q", in, got, want)
		}
	}
}
