// Package hashing 提供文件哈希工具用到的摘要算法状态机：
//   - 算法注册表（规范名、别名、十六进制长度、Go 标准库构造）——算法元数据的唯一来源；
//   - Go 标准库摘要的适配（NewStdState）；
//   - amd64 上的翻译版 AVX2 SHA-2 压缩函数（sha256_openssl_avx2_amd64.s /
//     sha512_openssl_avx2_amd64.s）及 CPU 特性检测（cpu_amd64.go / native_amd64.go）。
//
// 调用方只需要 State 接口和 NewState / NewStdState 两个工厂。
package hashing

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash"
	"strings"
)

// State 是增量哈希状态机（与 hash.Hash 类似，但 Write 返回 error、Sum 调用后状态结束）。
type State interface {
	Write(p []byte) error
	Sum() []byte
	Close()
}

// algSpec 是单个算法的元数据。
type algSpec struct {
	name    string   // 规范名（大写），也是 -a 参数接受的写法
	aliases []string // 归一化（大写、去掉 - _ . 空格）后的别名
	hexLen  int      // 十六进制摘要长度
	newStd  func() hash.Hash
}

// registry 按展示顺序登记所有支持的算法。
var registry = []algSpec{
	{name: "MD5", aliases: []string{"MD5"}, hexLen: 32, newStd: md5.New},
	{name: "SHA1", aliases: []string{"SHA1", "SHA"}, hexLen: 40, newStd: sha1.New},
	{name: "SHA224", aliases: []string{"SHA224", "SHA2224"}, hexLen: 56, newStd: sha256.New224},
	{name: "SHA256", aliases: []string{"SHA256", "SHA2256"}, hexLen: 64, newStd: sha256.New},
	{name: "SHA384", aliases: []string{"SHA384", "SHA2384"}, hexLen: 96, newStd: sha512.New384},
	{name: "SHA512", aliases: []string{"SHA512", "SHA2512"}, hexLen: 128, newStd: sha512.New},
}

// Algorithms 返回支持的算法规范名（保持注册顺序）。
func Algorithms() []string {
	out := make([]string, len(registry))
	for i, s := range registry {
		out[i] = s.name
	}
	return out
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

// NormalizeKey 把 SHA-256 / SHA2-256 / sha_256 之类统一成 SHA256 形式（大写、去掉 - _ . 空格）。
func NormalizeKey(s string) string {
	k := strings.ToUpper(s)
	return strings.NewReplacer("-", "", "_", "", " ", "", ".", "").Replace(k)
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

// NameFromHexLen 按十六进制摘要长度推断算法名；无法识别时返回 ""。
func NameFromHexLen(n int) string {
	for _, s := range registry {
		if s.hexLen == n {
			return s.name
		}
	}
	return ""
}

// NewStdState 返回走 Go 标准库的算法状态；未知算法返回错误。
func NewStdState(name string) (State, error) {
	spec := lookup(name)
	if spec == nil {
		return nil, fmt.Errorf("不支持的算法: %s", name)
	}
	return &stdState{h: spec.newStd()}, nil
}

// NewState 返回当前 CPU 上最快的算法状态：SHA224/SHA256/SHA384/SHA512 在支持 AVX2+BMI2 的
// amd64 CPU 上走翻译版 AVX2 汇编（SHA224/SHA256 有 SHA-NI 时让位给标准库），其余走 Go 标准库。
func NewState(name string) (State, error) {
	if h := newNativeHash(name); h != nil {
		return &stdState{h: h}, nil
	}
	return NewStdState(name)
}

// stdState 把 hash.Hash 适配成 State。
type stdState struct{ h hash.Hash }

func (s *stdState) Write(p []byte) error { _, err := s.h.Write(p); return err }
func (s *stdState) Sum() []byte          { return s.h.Sum(nil) }
func (s *stdState) Close()               {}
