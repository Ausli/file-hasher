//go:build benchsha256

package main

// CLI 端到端基准（仅 -tags benchsha256 编译）：
//
//	go test -tags benchsha256 -run '^$' -bench '^BenchmarkCLI$' -benchtime=10x -v .
//
// 编译当前包为临时二进制后，对 10 KB / 1 MB / 256 MiB 三档文件分别运行
// `file-hasher <file> -nopause -noclipboard`，测从进程启动到退出的墙钟耗时，
// 用于记录 fileSize 裁剪等端到端收益（冷文件驱逐页缓存仅 linux/amd64 支持）。
// BENCH_CLI_BIN 可指定已编译的二进制（例如旧版本），便于前后对比。
// 注意：CLI 耗时包含进程启动与文件打开，小文件档的差异可能被这部分固定开销淹没。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Ausli/file-hasher/internal/benchutil"
)

func cliBenchBinary(b *testing.B) string {
	b.Helper()
	if bin := os.Getenv("BENCH_CLI_BIN"); bin != "" {
		return bin
	}
	bin := filepath.Join(b.TempDir(), "file-hasher-cli-bench")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		b.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func runCLIOnce(bin, file string) (time.Duration, error) {
	cmd := exec.Command(bin, file, "-nopause", "-noclipboard")
	start := time.Now()
	if err := cmd.Run(); err != nil {
		return 0, err
	}
	return time.Since(start), nil
}

func BenchmarkCLI(b *testing.B) {
	bin := cliBenchBinary(b)
	sizes := []struct {
		name string
		size int64
	}{
		{"10KB", 10 << 10},
		{"1MB", 1 << 20},
		{"256MiB", 256 << 20},
	}
	for _, s := range sizes {
		s := s
		b.Run(s.name, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), fmt.Sprintf("cli-%s.bin", s.name))
			benchutil.WriteFile(b, path, s.size)
			b.Run("hot", func(b *testing.B) {
				if _, err := runCLIOnce(bin, path); err != nil { // 预热页缓存与进程启动
					b.Fatal(err)
				}
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := runCLIOnce(bin, path); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("cold", func(b *testing.B) {
				ok, err := benchutil.DropFileCache(path)
				if err != nil {
					b.Skipf("page-cache eviction failed on this platform: %v", err)
				}
				if !ok {
					b.Skip("page-cache eviction unsupported on this platform (linux/amd64 only)")
				}
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					b.StopTimer()
					if ok, err := benchutil.DropFileCache(path); err != nil || !ok {
						b.Fatalf("drop page cache before iter %d: ok=%v err=%v", i, ok, err)
					}
					b.StartTimer()
					if _, err := runCLIOnce(bin, path); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
