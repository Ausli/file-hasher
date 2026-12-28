// Package clipboard 解析剪贴板文本里的哈希值，并与本次计算出的摘要做比对。
//
// 解析全部用逐字节手写扫描，不用正则：剪贴板文本长度不可控（可能是几 MB 的任意内容），
// Go 的 regexp 在这种模式上扫 1 MB 要几百毫秒到几秒（实测病态输入可达 2 s），
// 手写扫描是 O(n) 且常数极小。
//
// 支持的格式（与原先三条正则语义完全等价，ASCII 大小写不敏感）：
//   - 算法名 token：[A-Za-z][A-Za-z0-9_-]{1,15}，取最长的 2..16 字符
//   - 十六进制：连续的 [0-9a-fA-F]，至少 32 个；超过 128 个时取前 128 个
//   - sha256:xxxx / sha256 = xxxx / SHA256 (文件名) = xxxx / 裸十六进制 / sha256sum 输出行
package clipboard

import (
	"strings"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// Candidate 是从剪贴板文本里识别出的一个哈希候选。
type Candidate struct {
	Algo    string // 归一化后的算法名；空字符串表示识别到了算法前缀但暂不支持
	RawAlgo string // 剪贴板里的原始写法
	Hex     string // 大写十六进制
}

// Match 返回与剪贴板候选一致的算法集合（算法名 → true）。
func Match(cands []Candidate, computed map[string]string) map[string]bool {
	matched := make(map[string]bool)
	for _, c := range cands {
		if c.Algo != "" && computed[c.Algo] != "" && strings.EqualFold(computed[c.Algo], c.Hex) {
			matched[c.Algo] = true
		}
	}
	return matched
}

func isAlgoTokenChar(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-'
}

func isASCIILetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func isHSpace(b byte) bool { return b == ' ' || b == '\t' }

// algoTokenBefore 从 end（不含）向前跳过空格/制表符，取出紧邻的算法名 token：
// 取以字母开头、由 [A-Za-z0-9_-] 组成、长度 2..16 的最长后缀（与正则贪心语义一致）。
// minStart 是本次搜索允许的最小起点（上一次匹配结束的位置，对应 FindAll 的非重叠规则）。
func algoTokenBefore(text string, end, minStart int) (raw string, start int, ok bool) {
	i := end - 1
	for i >= 0 && isHSpace(text[i]) {
		i--
	}
	if i < minStart || !isAlgoTokenChar(text[i]) {
		return "", 0, false
	}
	lo := i
	for lo > minStart && i-lo < 15 && isAlgoTokenChar(text[lo-1]) {
		lo--
	}
	for s := lo; s <= i; s++ {
		if n := i - s + 1; n >= 2 && n <= 16 && isASCIILetter(text[s]) {
			return text[s : i+1], s, true
		}
	}
	return "", 0, false
}

// hexRun 从 start 开始读连续的十六进制字符：至少 32 个才算命中，
// 连续超过 128 个时只取前 128 个（与正则 {32,128} 的贪心行为一致）。
func hexRun(text string, start int) (hex string, end int, ok bool) {
	j := start
	for j < len(text) && isHexDigit(text[j]) {
		j++
	}
	n := j - start
	if n < 32 {
		return "", 0, false
	}
	if n > 128 {
		n = 128
	}
	return text[start : start+n], start + n, true
}

// looksLikeUnsupportedHash 识别常见但本工具不支持的算法前缀（用于给出友好提示）。
func looksLikeUnsupportedHash(s string) bool {
	k := hashing.NormalizeKey(s)
	for _, p := range []string{"SHA3", "SHA512224", "SHA512256", "KECCAK", "BLAKE", "SM3", "RIPEMD", "CRC", "XXH", "MD4", "MD2", "TIGER", "WHIRLPOOL", "GOST", "STREEBOG"} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

// Parse 从剪贴板文本里找出所有可对比的哈希值。
func Parse(text string) []Candidate {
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
	addRaw := func(raw, hex string) {
		if algo, ok := hashing.NormalizeName(raw); ok {
			add(algo, raw, hex)
		} else if looksLikeUnsupportedHash(raw) {
			add("", raw, hex)
		}
	}

	const maxMatches = 32

	// 1) 全文里 "算法:哈希" / "算法=哈希" 形式（前后有其他文字也能认出来）
	searchStart := 0
	for pos, n := 0, 0; n < maxMatches; {
		if pos < searchStart {
			pos = searchStart
		}
		idx := strings.IndexAny(text[pos:], ":=")
		if idx < 0 {
			break
		}
		i := pos + idx
		pos = i + 1
		raw, _, ok := algoTokenBefore(text, i, searchStart)
		if !ok {
			continue
		}
		j := i + 1
		for j < len(text) && isHSpace(text[j]) {
			j++
		}
		hex, end, ok := hexRun(text, j)
		if !ok {
			continue
		}
		addRaw(raw, hex)
		n++
		searchStart = end
		pos = end
	}

	// 2) BSD / OpenSSL 风格 "SHA256 (文件名) = 哈希"
	searchStart = 0
	for pos, n := 0, 0; n < maxMatches; {
		if pos < searchStart {
			pos = searchStart
		}
		idx := strings.IndexByte(text[pos:], '=')
		if idx < 0 {
			break
		}
		eq := pos + idx
		pos = eq + 1
		k := eq - 1
		for k >= 0 && isHSpace(text[k]) {
			k--
		}
		if k < searchStart || text[k] != ')' {
			continue
		}
		// '(' 与 ')' 之间 0..512 个字符，且不能含 ')' 或换行
		lo := k - 513
		if lo < searchStart {
			lo = searchStart
		}
		if lo < 0 {
			lo = 0
		}
		segStart := lo
		for m := k - 1; m >= lo; m-- {
			c := text[m]
			if c == ')' || c == '\r' || c == '\n' {
				segStart = m + 1
				break
			}
		}
		// 在允许范围内找最靠左的、前面带合法算法名的 '('
		raw, open := "", -1
		for m := segStart; m < k; m++ {
			if text[m] != '(' {
				continue
			}
			if r, _, ok := algoTokenBefore(text, m, searchStart); ok {
				raw, open = r, m
				break
			}
		}
		if open < 0 {
			continue
		}
		j := eq + 1
		for j < len(text) && isHSpace(text[j]) {
			j++
		}
		hex, end, ok := hexRun(text, j)
		if !ok {
			continue
		}
		addRaw(raw, hex)
		n++
		searchStart = end
		pos = end
	}

	// 3) 行首十六进制（裸哈希，或 sha256sum 输出的 "哈希  文件名"）
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if len(line) < 32 {
			continue
		}
		i := 0
		for i < len(line) && isHSpace(line[i]) {
			i++
		}
		if i < len(line) && line[i] == '#' {
			for i < len(line) && line[i] == '#' {
				i++
			}
			for i < len(line) && isHSpace(line[i]) {
				i++
			}
		}
		j := i
		for j < len(line) && isHexDigit(line[j]) {
			j++
		}
		n := j - i
		if n < 32 || n > 128 {
			continue
		}
		if j < len(line) && !isHSpace(line[j]) {
			continue
		}
		if algo := hashing.NameFromHexLen(n); algo != "" {
			add(algo, "", line[i:j])
		}
	}
	return out
}
