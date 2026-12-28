package clipboard

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Ausli/file-hasher/internal/hashing"
)

const (
	md5Hello    = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello   = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha224Hello = "95041DD60AB08C0BF5636D50BE85FE9790300F39EB84602858A9B430"
	sha256Hello = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha384Hello = "6B3B69FF0A404F28D75E98A066D3FC64FFFD9940870CC68BECE28545B9A75086B343D7A1366838083E4B8F3CA6FD3C80"
	sha512Hello = "DB3974A97F2407B7CAE1AE637C0030687A11913274D578492558E39C16C017DE84EACDC8C62FE34EE4E12B4B1428817F09B6A2760C3F8A664CEAE94D2434A593"
)

func TestParse(t *testing.T) {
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
			got := Parse(c.text)
			if c.count == 0 {
				if len(got) != 0 {
					t.Fatalf("expected no candidates, got %+v", got)
				}
				return
			}
			if len(got) != c.count {
				t.Fatalf("expected %d candidate(s), got %d: %+v", c.count, len(got), got)
			}
			if got[0].Algo != c.algo || got[0].Hex != c.hex {
				t.Fatalf("got %+v, want algo=%q hex=%q", got[0], c.algo, c.hex)
			}
		})
	}
}

func TestParseMultiple(t *testing.T) {
	text := "下载说明\r\nsha256:" + strings.ToLower(sha256Hello) + "\r\nMD5: " + strings.ToLower(md5Hello) + "\r\n"
	got := Parse(text)
	if len(got) != 2 {
		t.Fatalf("expected 2 candidates, got %d: %+v", len(got), got)
	}
	if got[0].Algo != "SHA256" || got[1].Algo != "MD5" {
		t.Fatalf("unexpected order: %+v", got)
	}
}

func TestMatch(t *testing.T) {
	cands := []Candidate{
		{Algo: "SHA256", Hex: sha256Hello},
		{Algo: "MD5", Hex: md5Hello},
		{Algo: "SHA1", Hex: sha1Hello},
		{Algo: "", RawAlgo: "sha3-256", Hex: sha256Hello},
	}
	computed := map[string]string{
		"SHA256": sha256Hello,
		"MD5":    "00000000000000000000000000000000",
	}
	got := Match(cands, computed)
	if !got["SHA256"] || got["MD5"] || got["SHA1"] || len(got) != 1 {
		t.Fatalf("unexpected matched set: %+v", got)
	}
}

// TestPathological 病态剪贴板输入：不得超时/崩溃。
func TestPathological(t *testing.T) {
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
		got := Parse(in)
		elapsed := time.Since(start)
		if elapsed > 300*time.Millisecond {
			t.Errorf("input %d (len=%d) too slow: %v", i, len(in), elapsed)
		}
		_ = got
	}
}

// ---------------------------------------------------------------- 与旧正则实现对拍

var (
	refReClipAlgoSep = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*[:=][ \t]*([0-9a-f]{32,128})`)
	refReClipBsd     = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*\([^)\r\n]{0,512}\)[ \t]*=[ \t]*([0-9a-f]{32,128})`)
	refReClipHexLine = regexp.MustCompile(`(?i)^[ \t]*(?:#+[ \t]*)?([0-9a-f]{32,128})(?:[ \t]|$)`)
)

// parseClipboardHashesRef 是手写扫描之前的正则实现，作为语义基准用于对拍。
func parseClipboardHashesRef(text string) []Candidate {
	var out []Candidate
	seen := make(map[string]bool)
	add := func(algo, rawAlgo, hex string) {
		hex = strings.ToUpper(hex)
		key := algo + "|" + hex
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Candidate{Algo: algo, RawAlgo: rawAlgo, Hex: hex})
	}
	for _, m := range refReClipAlgoSep.FindAllStringSubmatch(text, 32) {
		raw, hex := m[1], m[2]
		if algo, ok := hashing.NormalizeName(raw); ok {
			add(algo, raw, hex)
		} else if looksLikeUnsupportedHash(raw) {
			add("", raw, hex)
		}
	}
	for _, m := range refReClipBsd.FindAllStringSubmatch(text, 32) {
		raw, hex := m[1], m[2]
		if algo, ok := hashing.NormalizeName(raw); ok {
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
			if algo := hashing.NameFromHexLen(len(hex)); algo != "" {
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

func diffCandidates(a, b []Candidate) string {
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

func TestParseMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 4000; i++ {
		in := genRandomClipboardText(rng)
		if msg := diffCandidates(parseClipboardHashesRef(in), Parse(in)); msg != "" {
			t.Fatalf("iter %d input %q: %s", i, in, msg)
		}
	}
}

func FuzzParseClipboard(f *testing.F) {
	f.Add("sha256:" + strings.Repeat("ab", 32))
	f.Add("SHA256 (file.bin) = " + strings.Repeat("cd", 32))
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		got := Parse(s)
		for _, c := range got {
			if len(c.Hex) < 32 || len(c.Hex) > 128 {
				t.Fatalf("bad hex len %d", len(c.Hex))
			}
		}
		if msg := diffCandidates(parseClipboardHashesRef(s), got); msg != "" {
			t.Fatalf("input %q: %s", s, msg)
		}
	})
}
