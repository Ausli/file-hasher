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

func TestParseGenerateAndCheck(t *testing.T) {
	opts, err := Parse([]string{"-g", "a.txt", "dir", "-o", "SHA256SUMS"}, Strict)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Generate || opts.Check || len(opts.Files) != 2 || opts.Files[0] != "a.txt" || opts.Files[1] != "dir" {
		t.Fatalf("generate opts = %+v", opts)
	}
	if opts.Output != "SHA256SUMS" || opts.Algorithms[0] != "SHA256" || len(opts.Algorithms) != 1 || opts.AlgorithmsSet {
		t.Fatalf("generate defaults = %+v", opts)
	}

	opts, err = Parse([]string{"-generate", "-a", "BLAKE3", "-o=out.sums", "-j", "4", "a", "b"}, Strict)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Generate || opts.Output != "out.sums" || opts.Jobs != 4 || !opts.AlgorithmsSet || opts.Algorithms[0] != "BLAKE3" {
		t.Fatalf("generate opts = %+v", opts)
	}

	// -g 支持多个算法（保持传入顺序、去重）；每个文件一次读取计算全部算法。
	opts, err = Parse([]string{"-g", "-a", "SHA256, MD5,sha256", "-o", "multi.sums", "a", "b"}, Strict)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Generate || len(opts.Algorithms) != 2 || opts.Algorithms[0] != "SHA256" || opts.Algorithms[1] != "MD5" {
		t.Fatalf("generate multi-algorithm opts = %+v", opts)
	}

	opts, err = Parse([]string{"-c", "SHA256SUMS"}, Strict)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Check || opts.Generate || opts.CheckFile != "SHA256SUMS" || opts.AlgorithmsSet || len(opts.Files) != 0 {
		t.Fatalf("check opts = %+v", opts)
	}

	opts, err = Parse([]string{"-check=SUMS", "-a", "blake3"}, Strict)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Check || opts.CheckFile != "SUMS" || !opts.AlgorithmsSet || opts.Algorithms[0] != "BLAKE3" {
		t.Fatalf("check opts = %+v", opts)
	}

	bad := [][]string{
		{"-g"},                             // 没有输入
		{"-g", "-a", "SHA256,NOPE", "a"},   // 未知算法
		{"-g", "-a", "SHA256", "-o"},       // 缺少 -o 值
		{"-g", "-j", "0", "a"},             // 非法并发数
		{"-g", "-c", "SUMS", "a"},          // 模式冲突
		{"-o", "out", "a"},                 // -o 只能配合 -g
		{"-c"},                             // 缺少校验文件
		{"-c", "SUMS", "a"},                // 校验模式不接受额外文件
		{"-c", "SUMS", "-a", "MD5,SHA256"}, // 校验模式 -a 只支持单算法
	}
	for _, args := range bad {
		if _, err := Parse(args, Strict); err == nil {
			t.Errorf("expected error for %q", args)
		}
	}

	// GUI 宽松模式：忽略 -g/-c/-o/-j 等批量选项，但正确吃掉它们的值。
	opts, err = Parse([]string{"-c", "SUMS", "-o", "out", "-j", "4", "x.bin"}, Loose)
	if err != nil || opts.File != "x.bin" || opts.Check || opts.Output != "" || opts.Jobs != 0 {
		t.Fatalf("loose batch flags = %+v, %v", opts, err)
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
