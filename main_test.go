package main

import (
	"strings"
	"testing"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// hello world\n 的各算法期望值（app_test 校验输出用；全部算法的期望值在 internal/compute 测试里）。
const (
	md5Hello      = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello     = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha256Hello   = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha512Hello   = "DB3974A97F2407B7CAE1AE637C0030687A11913274D578492558E39C16C017DE84EACDC8C62FE34EE4E12B4B1428817F09B6A2760C3F8A664CEAE94D2434A593"
	sha3_256Hello = "A8009A7A528D87778C356DA3A55D964719E818666A04E4F960C9E2439E35F138"
	blake3Hello   = "DC5A4EDB8240B018124052C330270696F96771A63B45250A5C17D3000E823355"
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
	got, err = hashing.NormalizeAlgorithmList([]string{"sha3-256, sha3_256, SHA-3-256, sha3-512"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "SHA3-256,SHA3-512" {
		t.Fatalf("got %v, want [SHA3-256 SHA3-512]", got)
	}
	got, err = hashing.NormalizeAlgorithmList([]string{"blake3, BLAKE-3"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "BLAKE3" {
		t.Fatalf("got %v, want [BLAKE3]", got)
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
	if opts.File != `C:\tmp\a b.bin` {
		t.Fatalf("file = %q", opts.File)
	}
	if strings.Join(opts.Algorithms, ",") != "MD5,SHA256,SHA512" {
		t.Fatalf("default algorithms = %v", opts.Algorithms)
	}
	if opts.ChunkBytes != 4<<20 || opts.NoPause || opts.NoClipboard {
		t.Fatalf("unexpected defaults: %+v", opts)
	}

	opts, err = parseArgs([]string{"a.bin", "-a", "SHA1,SHA256", "-NoPause", "-NoClipboard", "-b", "8"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.File != "a.bin" || strings.Join(opts.Algorithms, ",") != "SHA1,SHA256" || !opts.NoPause || !opts.NoClipboard || opts.ChunkBytes != 8<<20 {
		t.Fatalf("unexpected options: %+v", opts)
	}

	opts, err = parseArgs([]string{"-FilePath=x.bin", "-BufferSize", "1048576", "-a=md5"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.File != "x.bin" || opts.ChunkBytes != 1<<20 || strings.Join(opts.Algorithms, ",") != "MD5" {
		t.Fatalf("unexpected options: %+v", opts)
	}

	opts, err = parseArgs([]string{"x.bin", "-a", "crc32"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.File != "x.bin" || strings.Join(opts.Algorithms, ",") != "CRC32" {
		t.Fatalf("unexpected options: %+v", opts)
	}

	opts, err = parseArgs([]string{"x.bin", "-a", "SHA3-256,SHA3-512"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.File != "x.bin" || strings.Join(opts.Algorithms, ",") != "SHA3-256,SHA3-512" {
		t.Fatalf("unexpected options: %+v", opts)
	}

	opts, err = parseArgs([]string{"x.bin", "-a", "BLAKE3,SHA3-256"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.File != "x.bin" || strings.Join(opts.Algorithms, ",") != "BLAKE3,SHA3-256" {
		t.Fatalf("unexpected options: %+v", opts)
	}

	if opts, err := parseArgs([]string{"-h"}); err != nil || !opts.Help {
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
	if err != nil || !opts.InstallMenu || opts.MenuMode != "" || opts.UninstallMenu {
		t.Fatalf("-install-menu: %+v, %v", opts, err)
	}
	opts, err = parseArgs([]string{"-install-menu", "all"})
	if err != nil || !opts.InstallMenu || opts.MenuMode != "all" {
		t.Fatalf("-install-menu all: %+v, %v", opts, err)
	}
	opts, err = parseArgs([]string{"-uninstall-menu"})
	if err != nil || !opts.UninstallMenu || opts.InstallMenu {
		t.Fatalf("-uninstall-menu: %+v, %v", opts, err)
	}
}

