package main

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ausli/file-hasher/internal/hashing"
)

const (
	md5Hello    = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello   = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha224Hello = "95041DD60AB08C0BF5636D50BE85FE9790300F39EB84602858A9B430"
	sha256Hello = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha384Hello = "6B3B69FF0A404F28D75E98A066D3FC64FFFD9940870CC68BECE28545B9A75086B343D7A1366838083E4B8F3CA6FD3C80"
	sha512Hello = "DB3974A97F2407B7CAE1AE637C0030687A11913274D578492558E39C16C017DE84EACDC8C62FE34EE4E12B4B1428817F09B6A2760C3F8A664CEAE94D2434A593"
	crc32Hello  = "AF083B2D"
)

func TestNormalizeAlgorithms(t *testing.T) {
	got, err := hashing.NormalizeAlgorithmList([]string{"md5, sha256;MD5、sha512"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"MD5", "SHA256", "SHA512"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := hashing.NormalizeAlgorithmList([]string{"sha999"}); err == nil {
		t.Fatal("expected error for unsupported algorithm")
	}
	got, err = hashing.NormalizeAlgorithmList([]string{"sha224, sha384, sha512"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "SHA224,SHA384,SHA512" {
		t.Fatalf("got %v", got)
	}
	got, err = hashing.NormalizeAlgorithmList([]string{"crc32, CRC-32-IEEE"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "CRC32" {
		t.Fatalf("got %v, want [CRC32]", got)
	}
	if _, err := hashing.NormalizeAlgorithmList([]string{" , "}); err == nil {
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

	opts, err = parseArgs([]string{"x.bin", "-a", "crc32"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.file != "x.bin" || strings.Join(opts.algorithms, ",") != "CRC32" {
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
	results, err := computeHashes(hello, int64(len("hello world\n")), hashing.Algorithms(), 4<<20, hashing.NewStdState)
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
		"CRC32":  crc32Hello,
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
	results, err = computeHashes(empty, 0, []string{"MD5", "CRC32", "SHA256", "SHA512"}, 1024, hashing.NewStdState)
	if err != nil {
		t.Fatal(err)
	}
	emptyWant := map[string]string{
		"MD5":    "D41D8CD98F00B204E9800998ECF8427E",
		"CRC32":  "00000000",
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
	results, err := computeHashes(p, int64(len(data)), hashing.Algorithms(), 4093, hashing.NewStdState)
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
		"CRC32":  fmt.Sprintf("%08X", crc32.ChecksumIEEE(data)),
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
	if _, err := computeHashes(filepath.Join(t.TempDir(), "no-such-file"), -1, []string{"MD5"}, 1024, hashing.NewStdState); err == nil {
		t.Fatal("expected error for missing file")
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
