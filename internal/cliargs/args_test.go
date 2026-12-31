package cliargs

import (
	"strings"
	"testing"
)

func TestParseLoose(t *testing.T) {
	opts, err := Parse([]string{"-FilePath", `C:\tmp\a b.bin`}, Loose)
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

	// GUI 兼容模式：忽略不认识的选项（-nopause/-b/-install-menu 等），不把选项值当文件名
	opts, err = Parse([]string{"-nopause", "-b", "8", "-x", "a.bin", "-a", "SHA1,SHA256", "-NoClipboard"}, Loose)
	if err != nil {
		t.Fatal(err)
	}
	if opts.File != "a.bin" || strings.Join(opts.Algorithms, ",") != "SHA1,SHA256" || !opts.NoClipboard {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if opts.ChunkBytes != 8<<20 {
		t.Fatalf("chunkBytes = %d, want 8MB", opts.ChunkBytes)
	}

	// = 写法与重复文件取第一个
	opts, err = Parse([]string{"-FilePath=x.bin", "-FilePath=y.bin", "-a=md5", "-BufferSize=1048576"}, Loose)
	if err != nil {
		t.Fatal(err)
	}
	if opts.File != "x.bin" || opts.ChunkBytes != 1<<20 || strings.Join(opts.Algorithms, ",") != "MD5" {
		t.Fatalf("unexpected options: %+v", opts)
	}

	// 非法算法仍然报错（与 CLI 一致）
	if _, err := Parse([]string{"x.bin", "-a", "bogus"}, Loose); err == nil {
		t.Fatal("expected error for unsupported algorithm")
	}
	// 缺少文件路径报错
	if _, err := Parse([]string{"-nopause"}, Loose); err == nil {
		t.Fatal("expected error for missing file")
	}
	// 非法缓冲大小在宽松模式下忽略，保留默认值
	opts, err = Parse([]string{"x.bin", "-b", "0"}, Loose)
	if err != nil || opts.ChunkBytes != 4<<20 {
		t.Fatalf("loose invalid -b: %+v, %v", opts, err)
	}
	// 缺少参数值不 panic、不吞掉后续选项
	opts, err = Parse([]string{"x.bin", "-a"}, Loose)
	if err != nil || strings.Join(opts.Algorithms, ",") != "MD5,SHA256,SHA512" {
		t.Fatalf("loose trailing -a: %+v, %v", opts, err)
	}
}

func TestParseStrictUnknownFlag(t *testing.T) {
	if _, err := Parse([]string{"x.bin", "-Bogus"}, Strict); err == nil {
		t.Fatal("expected error for unknown flag after file")
	}
	if _, err := Parse([]string{"x.bin", "-a"}, Strict); err == nil {
		t.Fatal("expected error for missing algorithm value")
	}
	if _, err := Parse([]string{"x.bin", "-b", "0"}, Strict); err == nil {
		t.Fatal("expected error for invalid buffer size")
	}
}
