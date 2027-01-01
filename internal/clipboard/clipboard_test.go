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
	md5Hello      = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello     = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha224Hello   = "95041DD60AB08C0BF5636D50BE85FE9790300F39EB84602858A9B430"
	sha256Hello   = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha384Hello   = "6B3B69FF0A404F28D75E98A066D3FC64FFFD9940870CC68BECE28545B9A75086B343D7A1366838083E4B8F3CA6FD3C80"
	sha512Hello   = "DB3974A97F2407B7CAE1AE637C0030687A11913274D578492558E39C16C017DE84EACDC8C62FE34EE4E12B4B1428817F09B6A2760C3F8A664CEAE94D2434A593"
	sha3_256Hello = "A8009A7A528D87778C356DA3A55D964719E818666A04E4F960C9E2439E35F138"
	sha3_512Hello = "4A936CBC1DB296BD08D1C0BBF5A66A1897F35EE6D93047E0EDFF893DFBCBA02F1E1570E85D1187EA26BEA6D54199E0656F1B7C21B9CC2102B8ED2A12769F4531"
	blake3Hello   = "DC5A4EDB8240B018124052C330270696F96771A63B45250A5C17D3000E823355"
	crc32Hello    = "AF083B2D"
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
		{"crc32 prefix colon", "crc32:" + strings.ToLower(crc32Hello), "CRC32", crc32Hello, 1},
		{"crc32 prefix equals hyphenated", "CRC-32 = " + crc32Hello, "CRC32", crc32Hello, 1},
		{"crc32 prefix ieee alias", "CRC32-IEEE: " + strings.ToLower(crc32Hello), "CRC32", crc32Hello, 1},
		{"crc32 prefix inside sentence", "固件校验值 crc32:" + strings.ToLower(crc32Hello) + " 请核对", "CRC32", crc32Hello, 1},
		{"crc32 bsd style", "CRC32 (firmware.bin) = " + strings.ToLower(crc32Hello), "CRC32", crc32Hello, 1},
		{"crc32 bare hex ignored", crc32Hello, "", "", 0},
		{"crc32 wrong length ignored", "crc32:" + strings.Repeat("a", 9), "", "", 0},
		{"crc32 long hex ignored", "crc32:" + strings.Repeat("a", 64), "", "", 0},
		{"prefix sha3-256", "sha3-256:" + strings.ToLower(sha3_256Hello), "SHA3-256", sha3_256Hello, 1},
		{"prefix sha3 underscore equals", "SHA3_256 = " + sha3_256Hello, "SHA3-256", sha3_256Hello, 1},
		{"prefix sha3-512", "SHA3-512: " + strings.ToLower(sha3_512Hello), "SHA3-512", sha3_512Hello, 1},
		{"bsd style sha3-256", "SHA3-256 (setup.exe) = " + strings.ToLower(sha3_256Hello), "SHA3-256", sha3_256Hello, 1},
		{"bare sha3-256 length maps to sha256", strings.ToLower(sha3_256Hello), "SHA256", sha3_256Hello, 1},
		{"prefix blake3", "blake3:" + strings.ToLower(blake3Hello), "BLAKE3", blake3Hello, 1},
		{"prefix blake3 hyphen equals", "BLAKE-3 = " + blake3Hello, "BLAKE3", blake3Hello, 1},
		{"bsd style blake3", "BLAKE3 (setup.exe) = " + strings.ToLower(blake3Hello), "BLAKE3", blake3Hello, 1},
		{"bare blake3 length maps to sha256", strings.ToLower(blake3Hello), "SHA256", blake3Hello, 1},
		{"unsupported sha3 variant", "sha3-999:" + strings.Repeat("a", 64), "", strings.Repeat("A", 64), 1},
		{"unsupported blake2", "blake2b:" + strings.ToLower(sha512Hello), "", sha512Hello, 1},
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
		{Algo: "CRC32", Hex: crc32Hello},
		{Algo: "", RawAlgo: "blake2b", Hex: sha256Hello},
	}
	computed := map[string]string{
		"SHA256": sha256Hello,
		"MD5":    "00000000000000000000000000000000",
		"CRC32":  crc32Hello,
	}
	got := Match(cands, computed)
	if !got["SHA256"] || !got["CRC32"] || got["MD5"] || got["SHA1"] || len(got) != 2 {
		t.Fatalf("unexpected matched set: %+v", got)
	}
}

// TestCompare 验证候选核对状态：匹配 / 不一致 / 不支持 / 无可用结果，
// 以及裸哈希多候选算法命中的具体算法与裸单算法候选。
func TestCompare(t *testing.T) {
	computed := map[string]string{
		"SHA256":   sha256Hello,
		"MD5":      strings.Repeat("1", 32),
		"SHA3-256": strings.Repeat("0", 64),
		"BLAKE3":   strings.Repeat("0", 64),
	}
	cands := []Candidate{
		{Algo: "SHA256", Hex: strings.ToLower(sha256Hello)},
		{Algo: "MD5", Hex: md5Hello},
		{Algo: "SHA1", Hex: sha1Hello},
		{Algo: "", RawAlgo: "blake2b", Hex: sha256Hello},
		{Algo: "SHA256", Bare: true, Algos: []string{"SHA256", "SHA3-256", "BLAKE3"}, Hex: strings.ToLower(sha256Hello)},
		{Algo: "SHA256", Bare: true, Algos: []string{"SHA256", "SHA3-256", "BLAKE3"}, Hex: strings.Repeat("f", 64)},
		{Algo: "SHA1", Bare: true, Algos: []string{"SHA1"}, Hex: sha1Hello},
	}
	got := Compare(cands, computed)
	want := []struct {
		status  Status
		matched string
	}{
		{StatusMatched, "SHA256"},
		{StatusMismatch, ""},
		{StatusUnavailable, ""},
		{StatusUnsupported, ""},
		{StatusMatched, "SHA256"},
		{StatusMismatch, ""},
		{StatusUnavailable, ""},
	}
	if len(got) != len(want) {
		t.Fatalf("Compare returned %d results, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Status != w.status || got[i].MatchedAlgo != w.matched {
			t.Errorf("result[%d] = {%v, %q}, want {%v, %q}", i, got[i].Status, got[i].MatchedAlgo, w.status, w.matched)
		}
	}
}

func TestCompareBareMatchesLaterAlgo(t *testing.T) {
	cands := Parse(strings.ToLower(sha3_256Hello))
	computed := map[string]string{
		"SHA256":   strings.Repeat("0", 64),
		"SHA3-256": sha3_256Hello,
	}
	got := Compare(cands, computed)
	if len(got) != 1 || got[0].Status != StatusMatched || got[0].MatchedAlgo != "SHA3-256" {
		t.Fatalf("unexpected compare result: %+v", got)
	}
}

// TestParseBareAlgos 验证裸十六进制候选携带同长度算法列表（按常见度排序），带前缀候选不是 Bare。
func TestParseBareAlgos(t *testing.T) {
	cases := []struct {
		hex  string
		want []string
	}{
		{strings.Repeat("a", 32), []string{"MD5"}},
		{strings.Repeat("a", 40), []string{"SHA1"}},
		{strings.Repeat("a", 56), []string{"SHA224", "SHA3-224"}},
		{strings.Repeat("a", 64), []string{"SHA256", "SHA3-256", "BLAKE3"}},
		{strings.Repeat("a", 96), []string{"SHA384", "SHA3-384"}},
		{strings.Repeat("a", 128), []string{"SHA512", "SHA3-512"}},
	}
	for _, tc := range cases {
		got := Parse(tc.hex)
		if len(got) != 1 {
			t.Fatalf("len=%d: expected 1 candidate, got %+v", len(tc.hex), got)
		}
		c := got[0]
		if !c.Bare || c.Algo != tc.want[0] || c.RawAlgo != "" {
			t.Fatalf("len=%d: unexpected candidate %+v", len(tc.hex), c)
		}
		if strings.Join(c.Algos, ",") != strings.Join(tc.want, ",") {
			t.Fatalf("len=%d: algos = %v, want %v", len(tc.hex), c.Algos, tc.want)
		}
	}

	for _, text := range []string{"sha3-256:" + sha3_256Hello, "blake3:" + blake3Hello, "SHA256 (f) = " + sha256Hello} {
		got := Parse(text)
		if len(got) != 1 || got[0].Bare || len(got[0].Algos) != 1 || got[0].Algo != got[0].Algos[0] {
			t.Fatalf("%q: expected prefixed candidate, got %+v", text, got)
		}
	}
}

// TestMatchBare 验证裸哈希候选会比对同长度全部候选算法。
func TestMatchBare(t *testing.T) {
	cands := Parse(strings.ToLower(sha3_256Hello)) // 64 位裸哈希：SHA256 / SHA3-256 / BLAKE3
	got := Match(cands, map[string]string{"SHA256": sha256Hello})
	if len(got) != 0 {
		t.Fatalf("SHA256 value differs, should not match: %+v", got)
	}
	got = Match(cands, map[string]string{"SHA256": sha256Hello, "SHA3-256": sha3_256Hello})
	if !got["SHA3-256"] || got["SHA256"] || got["BLAKE3"] || len(got) != 1 {
		t.Fatalf("unexpected matched set: %+v", got)
	}
}

// TestMatcherSequential 验证依次匹配：从最常见开始、每轮推进一个、命中即停。
func TestMatcherSequential(t *testing.T) {
	// 64 位裸哈希（BLAKE3 值），主计算已算 SHA256（不匹配）：第 1 轮 SHA3-256，第 2 轮 BLAKE3。
	cands := Parse(strings.ToLower(blake3Hello))
	computed := map[string]string{"SHA256": sha256Hello}
	attempted := map[string]bool{"SHA256": true}
	m := NewMatcher(cands, computed, attempted)

	step := m.Next()
	if strings.Join(step.Algorithms, ",") != "SHA3-256" || strings.Join(step.Bare, ",") != "SHA3-256" || len(step.Explicit) != 0 {
		t.Fatalf("round 1 step = %+v", step)
	}
	if step.Round != 1 || step.Total != 2 {
		t.Fatalf("round 1 round/total = %d/%d, want 1/2", step.Round, step.Total)
	}
	computed["SHA3-256"] = sha3_256Hello
	attempted["SHA3-256"] = true

	step = m.Next()
	if strings.Join(step.Algorithms, ",") != "BLAKE3" || step.Round != 2 || step.Total != 2 {
		t.Fatalf("round 2 step = %+v", step)
	}
	computed["BLAKE3"] = blake3Hello
	attempted["BLAKE3"] = true

	if step = m.Next(); !step.Empty() {
		t.Fatalf("expected finished, got %+v", step)
	}
}

// TestMatcherStopsOnMatch 验证命中后不再推进后续候选算法。
func TestMatcherStopsOnMatch(t *testing.T) {
	cands := Parse(strings.ToLower(sha3_256Hello))
	computed := map[string]string{"SHA256": sha256Hello}
	attempted := map[string]bool{"SHA256": true}
	m := NewMatcher(cands, computed, attempted)

	step := m.Next()
	if strings.Join(step.Algorithms, ",") != "SHA3-256" || step.Total != 2 {
		t.Fatalf("round 1 step = %+v", step)
	}
	computed["SHA3-256"] = sha3_256Hello
	attempted["SHA3-256"] = true
	if step = m.Next(); !step.Empty() {
		t.Fatalf("SHA3-256 matched, should stop without trying BLAKE3, got %+v", step)
	}
}

// TestMatcherAlreadyComputed 验证主计算已匹配或已算的扩展算法匹配时不再补算。
func TestMatcherAlreadyComputed(t *testing.T) {
	// 裸 64 位 = SHA256 值，主计算已算 SHA256 → 不补算。
	m := NewMatcher(Parse(strings.ToLower(sha256Hello)),
		map[string]string{"SHA256": sha256Hello}, map[string]bool{"SHA256": true})
	if step := m.Next(); !step.Empty() {
		t.Fatalf("SHA256 already matched, got %+v", step)
	}
	// 用户指定了 -a BLAKE3（已算且匹配），即使它不是最常见算法也不再补算 SHA256/SHA3-256。
	m = NewMatcher(Parse(strings.ToLower(blake3Hello)),
		map[string]string{"BLAKE3": blake3Hello}, map[string]bool{"BLAKE3": true})
	if step := m.Next(); !step.Empty() {
		t.Fatalf("BLAKE3 already matched, got %+v", step)
	}
}

// TestMatcherExplicitPrefix 验证带前缀缺失算法一轮补算（不参与依次轮次）。
func TestMatcherExplicitPrefix(t *testing.T) {
	m := NewMatcher(Parse("sha1:"+strings.ToLower(sha1Hello)), map[string]string{}, map[string]bool{})
	step := m.Next()
	if strings.Join(step.Algorithms, ",") != "SHA1" || strings.Join(step.Explicit, ",") != "SHA1" || len(step.Bare) != 0 {
		t.Fatalf("step = %+v", step)
	}
	if step.Round != 1 || step.Total != 1 {
		t.Fatalf("round/total = %d/%d, want 1/1", step.Round, step.Total)
	}
}

// TestMatcherMultiBare 验证多个裸候选同轮各自推进一个算法（单轮并行）。
func TestMatcherMultiBare(t *testing.T) {
	cands := Parse(strings.Repeat("a", 64) + "\n" + strings.Repeat("b", 128))
	computed := map[string]string{}
	attempted := map[string]bool{}
	m := NewMatcher(cands, computed, attempted)

	step := m.Next()
	if strings.Join(step.Algorithms, ",") != "SHA256,SHA512" || step.Round != 1 || step.Total != 3 {
		t.Fatalf("round 1 step = %+v", step)
	}
	for _, a := range step.Algorithms {
		attempted[a] = true
		computed[a] = "00"
	}
	step = m.Next()
	if strings.Join(step.Algorithms, ",") != "SHA3-256,SHA3-512" || step.Round != 2 || step.Total != 3 {
		t.Fatalf("round 2 step = %+v", step)
	}
	for _, a := range step.Algorithms {
		attempted[a] = true
		computed[a] = "00"
	}
	step = m.Next()
	if strings.Join(step.Algorithms, ",") != "BLAKE3" || step.Round != 3 || step.Total != 3 {
		t.Fatalf("round 3 step = %+v", step)
	}
	for _, a := range step.Algorithms {
		attempted[a] = true
		computed[a] = "00"
	}
	if step = m.Next(); !step.Empty() {
		t.Fatalf("expected finished, got %+v", step)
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
		"crc32:" + strings.Repeat("a", 1<<20),
	}
	// 阈值随环境调整：CI 的 QEMU 用户态模拟（带 -test.short）下 1 MiB 病态输入约需 300ms，
	// 放宽到 2s 避免 TCG 抖动误报；原生环境保持 300ms，用于守住线性复杂度。
	limit := 300 * time.Millisecond
	if testing.Short() {
		limit = 2 * time.Second
	}
	for i, in := range inputs {
		start := time.Now()
		got := Parse(in)
		elapsed := time.Since(start)
		if elapsed > limit {
			t.Errorf("input %d (len=%d) too slow: %v (limit %v)", i, len(in), elapsed, limit)
		}
		_ = got
	}
}

// ---------------------------------------------------------------- 与旧正则实现对拍

var (
	refReClipAlgoSep = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*[:=][ \t]*([0-9a-f]{32,128})`)
	refReClipBsd     = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*\([^)\r\n]{0,512}\)[ \t]*=[ \t]*([0-9a-f]{32,128})`)
	refReClipHexLine = regexp.MustCompile(`(?i)^[ \t]*(?:#+[ \t]*)?([0-9a-f]{32,128})(?:[ \t]|$)`)
	// 短摘要（目前只有 CRC32 的 8 位）只接受带算法前缀、长度恰好且后面不紧跟十六进制字符的形式。
	refReClipShortSep = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*[:=][ \t]*([0-9a-f]{8})`)
	refReClipShortBsd = regexp.MustCompile(`(?i)([a-z][a-z0-9_-]{1,15})[ \t]*\([^)\r\n]{0,512}\)[ \t]*=[ \t]*([0-9a-f]{8})`)
)

// parseClipboardHashesRef 是正则参考实现，作为语义基准用于对拍。
func parseClipboardHashesRef(text string) []Candidate {
	var out []Candidate
	seen := make(map[string]bool)
	add := func(algo, rawAlgo, hex string, bare bool, algos []string) {
		hex = strings.ToUpper(hex)
		key := algo + "|" + hex
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Candidate{Algo: algo, RawAlgo: rawAlgo, Hex: hex, Bare: bare, Algos: algos})
	}
	addRaw := func(raw, hex string) {
		if algo, ok := hashing.NormalizeName(raw); ok {
			add(algo, raw, hex, false, []string{algo})
		} else if looksLikeUnsupportedHash(raw) {
			add("", raw, hex, false, nil)
		}
	}
	// 阶段顺序与 Parse 一致：常规摘要 sep / BSD，然后短摘要（CRC32）sep / BSD。
	addLong := func(re *regexp.Regexp) {
		n := 0
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			raw, hex := m[1], m[2]
			if algo, ok := hashing.NormalizeName(raw); ok && hashing.HexLength(algo) < 32 {
				continue // 短摘要不接受 32..128 位十六进制
			}
			n++
			addRaw(raw, hex)
			if n >= 32 {
				break
			}
		}
	}
	addShort := func(re *regexp.Regexp) {
		n := 0
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			raw, hex := text[m[2]:m[3]], text[m[4]:m[5]]
			if m[1] < len(text) && isHexDigit(text[m[1]]) {
				continue // 后面还紧跟十六进制数字：不是恰好 8 位
			}
			algo, ok := hashing.NormalizeName(raw)
			if !ok {
				continue
			}
			want := hashing.HexLength(algo)
			if want == 0 || want >= 32 || len(hex) != want {
				continue
			}
			n++
			addRaw(raw, hex)
			if n >= 32 {
				break
			}
		}
	}
	addLong(refReClipAlgoSep)
	addLong(refReClipBsd)
	addShort(refReClipShortSep)
	addShort(refReClipShortBsd)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if m := refReClipHexLine.FindStringSubmatch(line); m != nil {
			hex := m[1]
			if algos := hashing.AlgorithmsForHexLen(len(hex)); len(algos) > 0 {
				add(algos[0], "", hex, true, algos)
			}
		}
	}
	return out
}

func genRandomClipboardText(rng *rand.Rand) string {
	algoNames := []string{"sha256", "SHA256", "SHA-512", "sha-256", "md5", "MD5", "sha1", "SHA", "crc32", "CRC-32", "CRC32-IEEE", "sha3-256", "blake3", "sha_256", "x", "ab", "abc-def_ghi", "a234567890123456", "a2345678901234567", "1abc", "-abc", "k", "sm3"}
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
			if rng.Intn(4) == 0 {
				b.WriteString(randHex(8))
			} else {
				b.WriteString(randHex(28 + rng.Intn(40)))
			}
		case 1:
			b.WriteString(algoNames[rng.Intn(len(algoNames))])
			b.WriteString(" (")
			b.WriteString(files[rng.Intn(len(files))])
			b.WriteString(") = ")
			if rng.Intn(4) == 0 {
				b.WriteString(randHex(8))
			} else {
				b.WriteString(randHex(32 + rng.Intn(20)))
			}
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

func sameCandidate(a, b Candidate) bool {
	if a.Algo != b.Algo || a.RawAlgo != b.RawAlgo || a.Hex != b.Hex || a.Bare != b.Bare || len(a.Algos) != len(b.Algos) {
		return false
	}
	for i := range a.Algos {
		if a.Algos[i] != b.Algos[i] {
			return false
		}
	}
	return true
}

func diffCandidates(a, b []Candidate) string {
	if len(a) != len(b) {
		return fmt.Sprintf("len %d != %d\nref=%+v\ngot=%+v", len(a), len(b), a, b)
	}
	for i := range a {
		if !sameCandidate(a[i], b[i]) {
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

// TestBareCandidateAlgos 验证裸十六进制候选算法收集（只收多候选裸哈希、去重、保持顺序）。
func TestBareCandidateAlgos(t *testing.T) {
	cands := []Candidate{
		{Algo: "MD5", Hex: strings.Repeat("a", 32), Bare: true, Algos: []string{"MD5"}},
		{Algo: "SHA256", Hex: strings.Repeat("b", 64), Bare: true, Algos: []string{"SHA256", "SHA3-256", "BLAKE3"}},
		{Algo: "SHA256", RawAlgo: "SHA256", Hex: strings.Repeat("c", 64), Algos: []string{"SHA256"}},
		{Algo: "SHA3-256", Hex: strings.Repeat("d", 64), Bare: true, Algos: []string{"SHA256", "SHA3-256", "BLAKE3"}},
	}
	got := BareCandidateAlgos(cands)
	want := "SHA256,SHA3-256,BLAKE3"
	if strings.Join(got, ",") != want {
		t.Fatalf("BareCandidateAlgos = %v, want %s", got, want)
	}
	if got := BareCandidateAlgos(nil); len(got) != 0 {
		t.Fatalf("BareCandidateAlgos(nil) = %v", got)
	}
}

func FuzzParseClipboard(f *testing.F) {
	f.Add("sha256:" + strings.Repeat("ab", 32))
	f.Add("SHA256 (file.bin) = " + strings.Repeat("cd", 32))
	f.Add("crc32:" + crc32Hello)
	f.Add("CRC32 (firmware.bin) = af083b2d")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		got := Parse(s)
		for _, c := range got {
			if c.Algo == "CRC32" {
				if len(c.Hex) != 8 {
					t.Fatalf("bad CRC32 hex len %d", len(c.Hex))
				}
				continue
			}
			if len(c.Hex) < 32 || len(c.Hex) > 128 {
				t.Fatalf("bad hex len %d", len(c.Hex))
			}
			if c.Bare && (len(c.Algos) == 0 || c.Algo != c.Algos[0]) {
				t.Fatalf("bad bare candidate: %+v", c)
			}
		}
		if msg := diffCandidates(parseClipboardHashesRef(s), got); msg != "" {
			t.Fatalf("input %q: %s", s, msg)
		}
	})
}
