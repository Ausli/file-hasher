// Package clipboard 解析剪贴板文本里的哈希值，并与本次计算出的摘要做比对。
//
// 解析全部用逐字节手写扫描，不用正则：剪贴板文本长度不可控（可能是几 MB 的任意内容），
// Go 的 regexp 在这种模式上扫 1 MB 要几百毫秒到几秒（实测病态输入可达 2 s），
// 手写扫描是 O(n) 且常数极小。
//
// 支持的格式（ASCII 大小写不敏感）：
//   - 算法名 token：[A-Za-z][A-Za-z0-9_-]{1,15}，取最长的 2..16 字符
//   - 十六进制：连续的 [0-9a-fA-F]；常规摘要 32..128 个（超过 128 个时取前 128 个），
//     CRC32 等短摘要只支持带算法前缀且必须恰好等于摘要长度（CRC32 为 8 个）
//   - sha256:xxxx / sha256 = xxxx / SHA256 (文件名) = xxxx / 裸十六进制 / sha256sum 输出行
//   - 裸十六进制按长度推断算法（仅 32..128，裸 8 位十六进制不识别，避免误报）；
//     SHA3-224/256/384/512、BLAKE3 等与 SHA-2 同长度的扩展算法不需要前缀：
//     同一长度对应多个算法时按常见度（SHA-2 → SHA-3 → BLAKE3）依次匹配，命中即停
package clipboard

import (
	"strings"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// Candidate 是从剪贴板文本里识别出的一个哈希候选。
type Candidate struct {
	Algo    string // 归一化后的算法名（裸十六进制时为最常见算法）；空字符串表示识别到了算法前缀但暂不支持
	RawAlgo string // 剪贴板里的原始写法；裸十六进制为空
	Hex     string // 大写十六进制
	// Bare 表示裸十六进制（无算法前缀，按长度推断）：同长度可能有多个算法（如 64 位 =
	// SHA256 / SHA3-256 / BLAKE3），依次匹配时按 Algos 顺序从最常见开始尝试。
	Bare  bool
	Algos []string // 该候选可能对应的算法（按常见度排序）；带前缀候选为 [Algo]；不支持的算法为 nil
}

// Algorithms 返回该候选可能对应的算法（按常见度排序）；不支持的算法返回 nil。
func (c Candidate) Algorithms() []string {
	if len(c.Algos) > 0 {
		return c.Algos
	}
	if c.Algo != "" {
		return []string{c.Algo}
	}
	return nil
}

// matchValue 报告 computed 里某个算法的值是否与剪贴板哈希一致（不区分大小写；空值不算）。
func matchValue(actual, want string) bool {
	return actual != "" && strings.EqualFold(actual, want)
}

// Status 是单个剪贴板候选与计算结果的核对状态。
// 展示层只根据状态渲染文案，不再自行重复匹配规则。
type Status int

const (
	// StatusMatched：候选与某个已算出的算法摘要一致。
	StatusMatched Status = iota
	// StatusMismatch：候选有可比对的结果，但均不一致。
	StatusMismatch
	// StatusUnsupported：识别到了不支持的算法前缀。
	StatusUnsupported
	// StatusUnavailable：候选对应的算法没有可用结果（计算失败）。
	StatusUnavailable
)

// Result 是一个剪贴板候选的核对结果。
type Result struct {
	Candidate   Candidate
	Status      Status
	MatchedAlgo string // StatusMatched 时命中的算法名（裸哈希为具体命中的候选算法）
}

// Compare 逐个核对剪贴板候选与已计算结果。
// 裸十六进制候选对应同长度多个算法时，按 Algos 顺序取第一个命中的算法。
func Compare(cands []Candidate, computed map[string]string) []Result {
	out := make([]Result, 0, len(cands))
	for _, c := range cands {
		res := Result{Candidate: c}
		switch {
		case c.Algo == "":
			res.Status = StatusUnsupported
		case c.Bare && len(c.Algos) > 1:
			res.Status = StatusMismatch
			for _, algo := range c.Algos {
				if matchValue(computed[algo], c.Hex) {
					res.Status = StatusMatched
					res.MatchedAlgo = algo
					break
				}
			}
		default:
			actual := computed[c.Algo]
			switch {
			case actual == "":
				res.Status = StatusUnavailable
			case strings.EqualFold(actual, c.Hex):
				res.Status = StatusMatched
				res.MatchedAlgo = c.Algo
			default:
				res.Status = StatusMismatch
			}
		}
		out = append(out, res)
	}
	return out
}

// Match 返回与剪贴板候选一致的算法集合（算法名 → true）。
// 裸十六进制候选会检查同长度全部候选算法，任一算法与剪贴板值一致即标为匹配。
func Match(cands []Candidate, computed map[string]string) map[string]bool {
	matched := make(map[string]bool)
	for _, r := range Compare(cands, computed) {
		if r.Status == StatusMatched {
			matched[r.MatchedAlgo] = true
		}
	}
	return matched
}

// BareCandidateAlgos 收集裸十六进制候选（同长度有多个算法）的全部候选算法
// （去重、保持出现顺序），供展示层说明“已依次尝试哪些算法”。
func BareCandidateAlgos(cands []Candidate) []string {
	var out []string
	seen := make(map[string]bool)
	for _, c := range cands {
		if !c.Bare || len(c.Algos) <= 1 {
			continue
		}
		for _, a := range c.Algos {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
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
	for j < len(text) && j-start < 128 && isHexDigit(text[j]) {
		j++
	}
	if j-start < 32 {
		return "", 0, false
	}
	return text[start:j], j, true
}

type hexDisposition int

const (
	hexReject hexDisposition = iota // 长度不符合本阶段规则：不消耗，继续扫描
	hexAccept                       // 命中：产出候选并推进到哈希末尾
	hexDrop                         // 长度像长摘要但不该产出（如长阶段里的 crc32:<32+ 位>）：消耗但不产出
)

// hexRunMode 按扫描阶段选择十六进制长度规则：
//   - shortOnly=false：常规摘要与未知/不支持的 token 走 hexRun（32..128 位）；已注册的短摘要
//     （CRC32）遇到长十六进制时消耗掉但不产出候选，避免把 `crc32:<64 位>` 误当成 CRC32；
//   - shortOnly=true：只接受已注册的短摘要，且连续十六进制串必须恰好等于摘要长度（CRC32 为 8 位）。
func hexRunMode(text string, start int, rawAlgo string, shortOnly bool) (hex string, end int, disp hexDisposition) {
	algo, known := hashing.NormalizeName(rawAlgo)
	if known {
		if want := hashing.HexLength(algo); want > 0 && want < 32 {
			if !shortOnly {
				if _, e, ok := hexRun(text, start); ok {
					return "", e, hexDrop
				}
				return "", 0, hexReject
			}
			j := start
			for j < len(text) && j-start <= want && isHexDigit(text[j]) {
				j++
			}
			if j-start != want {
				return "", 0, hexReject
			}
			return text[start:j], j, hexAccept
		}
	}
	if shortOnly {
		return "", 0, hexReject
	}
	h, e, ok := hexRun(text, start)
	if !ok {
		return "", 0, hexReject
	}
	return h, e, hexAccept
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

// scanSepPrefixed 扫描 "算法:哈希" / "算法=哈希" 形式（前后有其他文字也能认出来）。
// shortOnly 选择扫描阶段：false 处理常规摘要，true 只处理短摘要。
// 每个阶段各自最多命中 maxMatches 次；命中后把 searchStart 推进到哈希末尾，避免把哈希串本身
// 当成算法名 token。
func scanSepPrefixed(text string, shortOnly bool, maxMatches int, onMatch func(raw, hex string)) {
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
		hex, end, disp := hexRunMode(text, j, raw, shortOnly)
		if disp == hexReject {
			continue
		}
		if disp == hexAccept {
			onMatch(raw, hex)
		}
		n++
		searchStart = end
		pos = end
	}
}

// scanBSDPrefixed 扫描 BSD / OpenSSL 风格 "SHA256 (文件名) = 哈希" 形式。
func scanBSDPrefixed(text string, shortOnly bool, maxMatches int, onMatch func(raw, hex string)) {
	searchStart := 0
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
		hex, end, disp := hexRunMode(text, j, raw, shortOnly)
		if disp == hexReject {
			continue
		}
		if disp == hexAccept {
			onMatch(raw, hex)
		}
		n++
		searchStart = end
		pos = end
	}
}

// mayHaveShortHash 保守预筛文本里是否可能出现短摘要算法的算法名（忽略大小写与 - _ . 空格）。
// 返回 false 时一定没有短摘要候选，用来避免给只含长摘要的文本多做一次全量扫描。
func mayHaveShortHash(text string) bool {
	for _, key := range hashing.ShortAlgorithmKeys() {
		if key == "" {
			continue
		}
		for i := 0; i < len(text); i++ {
			if toUpperASCII(text[i]) != key[0] {
				continue
			}
			k, j := 1, i+1
			for j < len(text) && k < len(key) {
				switch text[j] {
				case '-', '_', '.', ' ':
					j++
					continue
				}
				if toUpperASCII(text[j]) != key[k] {
					break
				}
				j++
				k++
			}
			if k == len(key) {
				return true
			}
		}
	}
	return false
}

func toUpperASCII(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - ('a' - 'A')
	}
	return b
}

// Parse 从剪贴板文本里找出所有可对比的哈希值。
func Parse(text string) []Candidate {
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

	const maxMatches = 32

	// 1) "算法:哈希" / "算法=哈希" 与 BSD / OpenSSL 风格：常规摘要和短摘要（CRC32）分阶段扫描。
	//    短摘要要求带算法前缀且长度恰好 8 位；裸 8 位十六进制不识别（误报率高）。
	scanSepPrefixed(text, false, maxMatches, addRaw)
	scanBSDPrefixed(text, false, maxMatches, addRaw)
	if mayHaveShortHash(text) {
		scanSepPrefixed(text, true, maxMatches, addRaw)
		scanBSDPrefixed(text, true, maxMatches, addRaw)
	}

	// 2) 行首十六进制（裸哈希，或 sha256sum 输出的 "哈希  文件名"）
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
		if algos := hashing.AlgorithmsForHexLen(n); len(algos) > 0 {
			add(algos[0], "", line[i:j], true, algos)
		}
	}
	return out
}
