// Package hashing 提供文件哈希工具用到的摘要算法状态机：
//   - 算法注册表（规范名、别名、十六进制长度、默认构造）——算法元数据的唯一来源；
//   - Go 标准库摘要的适配（NewStdState；SHA-3 使用 Go 1.24+ 标准库 crypto/sha3）；
//   - BLAKE3 使用 lukechampine.com/blake3 v1.5.3（MIT）：正常构建走其 AVX2/AVX-512/NEON
//     汇编；`-tags purego` 改用内置的纯 Go 子集（internal/blake3），不编译任何汇编与 cpuid；
//   - amd64 上的翻译版 AVX2 SHA-2 压缩函数（sha256_openssl_avx2_amd64.s /
//     sha512_openssl_avx2_amd64.s）及 CPU 特性检测（cpu_amd64.go / native_amd64.go）。
//
// 调用方只需要 State 接口和 NewState / NewStdState 两个工厂。
package hashing

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"strings"
)

// State 是增量哈希状态机（与 hash.Hash 类似，但 Write 返回 error、Sum 调用后状态结束）。
type State interface {
	Write(p []byte) error
	Sum() []byte
	Close()
}

// algSpec 是单个算法的元数据。
// newNative 是可选的原生实现构造（如翻译版 AVX2 汇编）；返回 nil 表示当前平台/CPU
// 不可用，NewState 会回退到 newStd。
type algSpec struct {
	name      string   // 规范名（大写），也是 -a 参数接受的写法
	aliases   []string // 归一化（大写、去掉 - _ . 空格）后的别名
	hexLen    int      // 十六进制摘要长度
	newStd    func() hash.Hash
	newNative func() hash.Hash
}

// registry 按展示顺序登记所有支持的算法。
var registry = []algSpec{
	{name: "MD5", aliases: []string{"MD5"}, hexLen: 32, newStd: md5.New},
	{name: "SHA1", aliases: []string{"SHA1", "SHA"}, hexLen: 40, newStd: sha1.New},
	{name: "SHA224", aliases: []string{"SHA224", "SHA2224"}, hexLen: 56, newStd: sha256.New224, newNative: newSHA224Native},
	{name: "SHA256", aliases: []string{"SHA256", "SHA2256"}, hexLen: 64, newStd: sha256.New, newNative: newSHA256Native},
	{name: "SHA384", aliases: []string{"SHA384", "SHA2384"}, hexLen: 96, newStd: sha512.New384, newNative: newSHA384Native},
	{name: "SHA512", aliases: []string{"SHA512", "SHA2512"}, hexLen: 128, newStd: sha512.New, newNative: newSHA512Native},
	// SHA-3（FIPS 202）是扩展算法，不加入默认列表；规范名保留标准写法里的连字符，
	// 别名用 NormalizeKey 归一化后的形式（SHA3-256 / SHA3_256 / SHA-3-256 都归一化为 SHA3256）。
	// 摘要长度与 SHA-2 对应档位相同，registry 顺序保证裸十六进制仍优先按 SHA-2 识别。
	{name: "SHA3-224", aliases: []string{"SHA3224"}, hexLen: 56, newStd: func() hash.Hash { return sha3.New224() }},
	{name: "SHA3-256", aliases: []string{"SHA3256"}, hexLen: 64, newStd: func() hash.Hash { return sha3.New256() }},
	{name: "SHA3-384", aliases: []string{"SHA3384"}, hexLen: 96, newStd: func() hash.Hash { return sha3.New384() }},
	{name: "SHA3-512", aliases: []string{"SHA3512"}, hexLen: 128, newStd: func() hash.Hash { return sha3.New512() }},
	// BLAKE3 是扩展算法（默认 256 位输出）：正常构建用 lukechampine.com/blake3 的汇编实现，
	// -tags purego 用内置的纯 Go 子集（internal/blake3）；与 SHA256 / SHA3-256 同为 64 位
	// 十六进制，裸值仍按 SHA-2 识别，需带前缀（blake3:）或 -a 指定。
	{name: "BLAKE3", aliases: []string{"BLAKE3"}, hexLen: 64, newStd: newBLAKE3},
	// CRC32 是可选的非加密校验（IEEE 802.3 / zlib / PKZIP 同一算法），不加入默认列表。
	{name: "CRC32", aliases: []string{"CRC32", "CRC32IEEE", "CRC32ISOHDLC"}, hexLen: 8, newStd: func() hash.Hash { return crc32.NewIEEE() }},
}

// Algorithms 返回支持的算法规范名（保持注册顺序）。
func Algorithms() []string {
	out := make([]string, len(registry))
	for i, s := range registry {
		out[i] = s.name
	}
	return out
}

// defaultAlgorithms 是未指定 -a 时的默认算法（按展示顺序：MD5 + SHA256 + SHA512）。
var defaultAlgorithms = []string{"MD5", "SHA256", "SHA512"}

// DefaultAlgorithms 返回未指定 -a 时的默认算法列表（副本，调用方可安全修改）。
func DefaultAlgorithms() []string { return append([]string(nil), defaultAlgorithms...) }

// NormalizeAlgorithmList 归一化命令行 / GUI 传入的算法列表参数：每个元素可包含多个算法名
// （以逗号、分号、空白或中文标点分隔），返回大写规范名（去重、保持首次出现顺序）。
// 未指定任何算法或含未知算法时返回错误。命令行与图形界面共用这一份逻辑。
func NormalizeAlgorithmList(raw []string) ([]string, error) {
	seen := make(map[string]bool)
	var out []string
	isSep := func(r rune) bool {
		switch r {
		case ',', ';', ' ', '\t', '\n', '\r', '，', '；', '、':
			return true
		}
		return false
	}
	for _, item := range raw {
		for _, part := range strings.FieldsFunc(item, isSep) {
			name, ok := NormalizeName(part)
			if !ok {
				return nil, fmt.Errorf("不支持的算法: %s（可选: %s）", part, strings.Join(Algorithms(), "、"))
			}
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("未指定任何哈希算法")
	}
	return out, nil
}

// IsSupported 报告 name（大写规范名）是否是支持的算法。
func IsSupported(name string) bool {
	return lookup(name) != nil
}

func lookup(name string) *algSpec {
	for i := range registry {
		if registry[i].name == name {
			return &registry[i]
		}
	}
	return nil
}

// keyCleaner 复用一个 Replacer，避免每次归一化都构造一次替换表。
var keyCleaner = strings.NewReplacer("-", "", "_", "", " ", "", ".", "")

// NormalizeKey 把 SHA-256 / SHA2-256 / sha_256 之类统一成 SHA256 形式（大写、去掉 - _ . 空格）。
func NormalizeKey(s string) string {
	return keyCleaner.Replace(strings.ToUpper(s))
}

// NormalizeName 把剪贴板/用户输入里的算法写法归一化成规范名（如 "SHA-512" → "SHA512"）。
func NormalizeName(s string) (string, bool) {
	k := NormalizeKey(s)
	for _, spec := range registry {
		for _, a := range spec.aliases {
			if a == k {
				return spec.name, true
			}
		}
	}
	return "", false
}

// AlgorithmsForHexLen 返回十六进制摘要长度 n 对应的全部算法（按 registry 顺序，即常见度从高到低：
// SHA-2 → SHA-3 → BLAKE3）。短摘要（n < 32，如 CRC32）不参与裸十六进制推断，返回 nil。
// 同一长度对应多个算法时（如 64 位 = SHA256 / SHA3-256 / BLAKE3），剪贴板裸哈希按此顺序依次匹配。
func AlgorithmsForHexLen(n int) []string {
	if n < 32 {
		return nil
	}
	var out []string
	for _, s := range registry {
		if s.hexLen == n {
			out = append(out, s.name)
		}
	}
	return out
}

// NameFromHexLen 按十六进制摘要长度推断最常见的算法名；无法识别时返回 ""。
// 同长度有多个算法时返回 registry 中最先登记的算法（SHA-2），其余候选由剪贴板依次匹配。
func NameFromHexLen(n int) string {
	for _, s := range registry {
		if s.hexLen == n {
			return s.name
		}
	}
	return ""
}

// HexLength 返回规范名对应摘要的十六进制长度；未知算法返回 0。
// name 需是规范名（可先用 NormalizeName 归一化别名）。
func HexLength(name string) int {
	if s := lookup(name); s != nil {
		return s.hexLen
	}
	return 0
}

// ShortAlgorithmKeys 返回短摘要算法（十六进制长度 < 32，如 CRC32）的归一化别名键
// （大写、去掉 - _ . 空格），供剪贴板解析做快速预筛。
func ShortAlgorithmKeys() []string {
	var out []string
	for _, s := range registry {
		if s.hexLen > 0 && s.hexLen < 32 {
			out = append(out, s.aliases...)
		}
	}
	return out
}

// NewStdState 返回注册表默认实现（Go 标准库摘要；BLAKE3 为内置的纯 Go/汇编实现）的状态；未知算法返回错误。
func NewStdState(name string) (State, error) {
	spec := lookup(name)
	if spec == nil {
		return nil, fmt.Errorf("不支持的算法: %s", name)
	}
	return &stdState{h: spec.newStd()}, nil
}

// NewState 返回当前 CPU 上最快的算法状态：注册了原生实现的算法（SHA224/SHA256/SHA384/SHA512
// 在支持 AVX2+BMI2 的 amd64 CPU 上走翻译版 AVX2 汇编，SHA224/SHA256 有 SHA-NI 时让位给标准库）
// 优先用原生实现，否则回退 Go 标准库。
func NewState(name string) (State, error) {
	spec := lookup(name)
	if spec == nil {
		return nil, fmt.Errorf("不支持的算法: %s", name)
	}
	if spec.newNative != nil {
		if h := spec.newNative(); h != nil {
			return &stdState{h: h}, nil
		}
	}
	return &stdState{h: spec.newStd()}, nil
}

// NativeAlgorithms 返回当前 CPU 上可走原生实现（AVX2 汇编）的算法名（按注册顺序）。
func NativeAlgorithms() []string {
	var out []string
	for i := range registry {
		s := &registry[i]
		if s.newNative != nil && s.newNative() != nil {
			out = append(out, s.name)
		}
	}
	return out
}

// NativeAvailable 报告是否有任意算法可走原生实现。
func NativeAvailable() bool { return len(NativeAlgorithms()) > 0 }

// stdState 把 hash.Hash 适配成 State。
type stdState struct{ h hash.Hash }

func (s *stdState) Write(p []byte) error { _, err := s.h.Write(p); return err }
func (s *stdState) Sum() []byte          { return s.h.Sum(nil) }
func (s *stdState) Close()               {}
