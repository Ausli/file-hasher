// Package checksum 解析与格式化校验清单，并为 CLI 的生成/校验模式提供多文件编排。
//
// 支持的清单格式：
//   - GNU coreutils 风格（sha256sum/md5sum 等）："<hex>  <path>" 或 "<hex> *<path>"；
//     文件名含反斜杠/换行时按 GNU 规则在行首加反斜杠并转义（\\ → \，\n → 换行）
//   - BSD / OpenSSL 标签风格："ALGO (path) = <hex>"，如 SHA256 (a.bin) = ...、SHA3-256 (a.bin) = ...
//
// 生成时，SHA-2 / MD5 / SHA-1 / CRC32 等能按十六进制长度推断（或优先推断）的算法写 GNU 格式，
// 便于 sha256sum -c 等外部工具直接校验；SHA-3、BLAKE3 等与 SHA-2 同长度的算法写标签格式，
// 避免裸十六进制按长度被误判为 SHA-2。
package checksum

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// Entry 是校验清单里的一条校验项。
type Entry struct {
	Algorithm string // 归一化后的算法规范名
	Hex       string // 大写十六进制
	Path      string // 清单里记录的文件路径（已按 GNU 规则反转义）
	Line      int    // 在清单文件里的行号（从 1 开始）
}

// ParseIssue 是清单中无法解析的一行。
type ParseIssue struct {
	Line   int
	Text   string // 截断后的原文，便于报错展示
	Reason string
}

// ParseResult 是解析校验清单文本的结果。
type ParseResult struct {
	Entries []Entry
	Invalid []ParseIssue
}

// FormatLine 把一条校验项格式化为清单行（不含行尾换行符）。
// hex 可大写或小写，输出统一小写；path 原样写入（调用方负责使用 / 分隔的相对路径）。
func FormatLine(algorithm, hex, path string) (string, error) {
	algo, ok := hashing.NormalizeName(algorithm)
	if !ok {
		return "", fmt.Errorf("不支持的算法: %s", algorithm)
	}
	if path == "" {
		return "", errors.New("文件路径为空")
	}
	wantLen := hashing.HexLength(algo)
	if wantLen == 0 || len(hex) != wantLen || !isHexString(hex) {
		return "", fmt.Errorf("摘要格式无效（%s 需要 %d 位十六进制）", algo, wantLen)
	}
	lower := strings.ToLower(hex)

	// 长度唯一对应（或按 registry 优先对应）该算法时使用 sha256sum 兼容的 GNU 格式。
	if hashing.NameFromHexLen(wantLen) == algo {
		file := path
		prefix := ""
		if strings.ContainsAny(path, "\\\n") {
			prefix = "\\"
			var b strings.Builder
			for i := 0; i < len(path); i++ {
				switch path[i] {
				case '\\':
					b.WriteString(`\\`)
				case '\n':
					b.WriteString(`\n`)
				default:
					b.WriteByte(path[i])
				}
			}
			file = b.String()
		}
		return prefix + lower + "  " + file, nil
	}

	// 标签格式是逐行结构，文件名不能含换行。
	if strings.ContainsAny(path, "\r\n") {
		return "", fmt.Errorf("文件名包含换行符，无法写入标签格式: %q", path)
	}
	return fmt.Sprintf("%s (%s) = %s", algo, path, lower), nil
}

// ParseFile 读取并解析校验文件；支持 UTF-8（可带 BOM）与 UTF-16 LE/BE（带 BOM）。
// fallbackAlgorithm 非空时用于没有算法前缀的 GNU 格式行（必须与摘要长度匹配），
// 为空时按摘要长度推断算法（优先 SHA-2）。
func ParseFile(path, fallbackAlgorithm string) (ParseResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ParseResult{}, err
	}
	return ParseText(decodeText(data), fallbackAlgorithm), nil
}

// ParseText 解析校验清单文本。
func ParseText(text, fallbackAlgorithm string) ParseResult {
	fallback := ""
	if fallbackAlgorithm != "" {
		if algo, ok := hashing.NormalizeName(fallbackAlgorithm); ok {
			fallback = algo
		}
	}

	var res ParseResult
	lines := strings.Split(text, "\n")
	for i, raw := range lines {
		lineNo := i + 1
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		entry, reason, ok := parseLine(line, fallback)
		if !ok {
			res.Invalid = append(res.Invalid, ParseIssue{
				Line:   lineNo,
				Text:   truncateRunes(line, 160),
				Reason: reason,
			})
			continue
		}
		entry.Line = lineNo
		res.Entries = append(res.Entries, entry)
	}
	return res
}

// parseLine 尝试按 GNU 格式或 BSD/OpenSSL 标签格式解析一行。
func parseLine(line, fallback string) (Entry, string, bool) {
	s := line
	escaped := false
	if strings.HasPrefix(s, "\\") {
		escaped = true
		s = s[1:]
	}

	// GNU 格式：十六进制摘要 + 空白 + [空格或 '*' 标记] + 文件名。
	j := 0
	for j < len(s) && isHexDigit(s[j]) {
		j++
	}
	if j > 0 && j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		hex := s[:j]
		rest := s[j+1:]
		if strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "*") {
			rest = rest[1:]
		}
		if rest == "" {
			return Entry{}, "缺少文件名", false
		}
		filename := rest
		if escaped {
			filename = unescapeGNU(filename)
		}
		n := len(hex)
		var algo string
		if fallback != "" {
			want := hashing.HexLength(fallback)
			if n != want {
				return Entry{}, fmt.Sprintf("摘要长度 %d 与 -a 指定的算法 %s（%d 位）不匹配", n, fallback, want), false
			}
			algo = fallback
		} else {
			algo = hashing.NameFromHexLen(n)
			if algo == "" {
				return Entry{}, fmt.Sprintf("不支持的摘要长度 %d（可用 -a 指定算法）", n), false
			}
		}
		return Entry{Algorithm: algo, Hex: strings.ToUpper(hex), Path: filename}, "", true
	}

	// BSD / OpenSSL 标签格式：ALGO (path) = hex。
	eq := strings.LastIndexByte(line, '=')
	if eq < 0 {
		return Entry{}, "无法识别格式（应为 <哈希>  <文件名> 或 ALGO (文件名) = <哈希>）", false
	}
	left := strings.TrimSpace(line[:eq])
	right := strings.TrimSpace(line[eq+1:])
	if !strings.HasSuffix(left, ")") {
		return Entry{}, "无法识别格式（应为 <哈希>  <文件名> 或 ALGO (文件名) = <哈希>）", false
	}
	open := strings.IndexByte(left, '(')
	if open <= 0 {
		return Entry{}, "无法识别格式（应为 ALGO (文件名) = <哈希>）", false
	}
	algoRaw := strings.TrimSpace(left[:open])
	filename := left[open+1 : len(left)-1]
	if filename == "" {
		return Entry{}, "缺少文件名", false
	}
	algo, ok := hashing.NormalizeName(algoRaw)
	if !ok {
		return Entry{}, fmt.Sprintf("不支持的算法: %s", algoRaw), false
	}
	want := hashing.HexLength(algo)
	if len(right) != want || !isHexString(right) {
		return Entry{}, fmt.Sprintf("摘要格式无效（%s 需要 %d 位十六进制）", algo, want), false
	}
	return Entry{Algorithm: algo, Hex: strings.ToUpper(right), Path: filename}, "", true
}

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func isHexString(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isHexDigit(s[i]) {
			return false
		}
	}
	return true
}

// unescapeGNU 还原 GNU 校验文件里转义的文件名（\\ → \，\n → 换行）。
func unescapeGNU(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// decodeText 识别 UTF-8/UTF-16 BOM 并解码为字符串（无 BOM 时按 UTF-8 处理）。
// 支持 PowerShell 重定向生成的 UTF-16 LE 清单。
func decodeText(data []byte) string {
	if len(data) >= 2 {
		if data[0] == 0xFF && data[1] == 0xFE {
			return decodeUTF16(data[2:], binary.LittleEndian)
		}
		if data[0] == 0xFE && data[1] == 0xFF {
			return decodeUTF16(data[2:], binary.BigEndian)
		}
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	return string(data)
}

func decodeUTF16(data []byte, order binary.ByteOrder) string {
	u := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		u = append(u, order.Uint16(data[i:i+2]))
	}
	return string(utf16.Decode(u))
}

func truncateRunes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
