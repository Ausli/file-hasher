package main

// 病态命令行参数测试与命令行参数 fuzz。
// 剪贴板解析的对抗性测试在 internal/clipboard，汇编层的在 internal/hashing，
// 计算管线的对抗性测试（故障注入、反压死锁、泄漏、并发压力）在 internal/compute。

import (
	"strings"
	"testing"
)

func TestParseArgsWeird(t *testing.T) {
	cases := [][]string{
		{"-b", "0", "x"}, {"-b", "-1", "x"}, {"-b", "257", "x"}, {"-b", "abc", "x"},
		{"-b", "999999999999999999999999", "x"}, {"-BufferSize", "4095", "x"}, {"-BufferSize", "4096", "x"},
		{"-BufferSize", "67108865", "x"}, {"-a", "", "x"}, {"-a", strings.Repeat("a", 1<<16), "x"},
		{"-FilePath", "x", "-FilePath", "y"}, {strings.Repeat("-", 1<<12)}, {"\x00"}, {"x", "-unknown"},
		{"-install-menu", strings.Repeat("z", 1<<16)}, {"-a=SHA256,SHA512", "x"}, {"-b=1", "x"},
	}
	for _, args := range cases {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("parseArgs panicked on %q: %v", args, r)
				}
			}()
			_, _ = parseArgs(args)
		}()
	}
}

func FuzzParseArgs(f *testing.F) {
	f.Add("file.bin\x00-a\x00SHA256")
	f.Add("-b\x001\x00x")
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = parseArgs(strings.Split(s, "\x00"))
	})
}
