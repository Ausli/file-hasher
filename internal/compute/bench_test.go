//go:build benchsha256

package compute

// 端到端 File 基准（仅 -tags benchsha256 编译）：
//
//	go test -tags benchsha256 -run '^$' -bench '^BenchmarkComputeHashes$' -benchtime=5x -v ./internal/compute
//
// 覆盖「单算法(SHA256) vs 默认三算法(MD5+SHA256+SHA512)」×「热文件 vs 冷文件」；
// 默认跑 64 MiB 与 256 MiB 两档（区分首帧 16 MB 缓冲分配开销与稳态吞吐），
// 可用 BENCH_COMPUTE_MIB 覆盖为单个指定 MiB；块大小固定 4 MiB（与 CLI 默认一致）。
// 冷文件使用 Linux/amd64 的 posix_fadvise(POSIX_FADV_DONTNEED) 驱逐页缓存（需文件已 Sync），
// 其它平台该子项会跳过（b.Skip）。

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Ausli/file-hasher/internal/benchutil"
	"github.com/Ausli/file-hasher/internal/hashing"
)

const benchComputeChunk = 4 << 20

// benchComputeSizes 返回要跑的 MiB 档位：默认 64 与 256；BENCH_COMPUTE_MIB 可覆盖为单档。
func benchComputeSizes() []int {
	if s := os.Getenv("BENCH_COMPUTE_MIB"); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			return []int{v}
		}
	}
	return []int{64, 256}
}

func benchFile(path string, size int64, algs []string) error {
	_, err := File(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: algs,
		ChunkSize:  benchComputeChunk,
		NewState:   hashing.NewState,
	})
	return err
}

func BenchmarkComputeHashes(b *testing.B) {
	cases := []struct {
		name string
		algs []string
	}{
		{"single-sha256", []string{"SHA256"}},
		{"default3", hashing.DefaultAlgorithms()},
	}

	for _, mib := range benchComputeSizes() {
		mib := mib
		b.Run(fmt.Sprintf("%dMiB", mib), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), fmt.Sprintf("bench-compute-%dMiB.bin", mib))
			size := int64(mib) << 20
			benchutil.WriteFile(b, path, size)
			b.Logf("file: %s (%d MiB), chunk=%d MiB", filepath.Base(path), mib, benchComputeChunk>>20)

			for _, tc := range cases {
				tc := tc
				b.Run(tc.name+"/hot", func(b *testing.B) {
					// 先读一遍预热页缓存。
					if err := benchFile(path, size, tc.algs); err != nil {
						b.Fatal(err)
					}
					b.SetBytes(size)
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						if err := benchFile(path, size, tc.algs); err != nil {
							b.Fatal(err)
						}
					}
				})
				b.Run(tc.name+"/cold", func(b *testing.B) {
					ok, err := benchutil.DropFileCache(path)
					if err != nil {
						b.Skipf("page-cache eviction failed on this platform: %v", err)
					}
					if !ok {
						b.Skip("page-cache eviction unsupported on this platform (linux/amd64 only)")
					}
					b.SetBytes(size)
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						b.StopTimer()
						if ok, err := benchutil.DropFileCache(path); err != nil || !ok {
							b.Fatalf("drop page cache before iter %d: ok=%v err=%v", i, ok, err)
						}
						b.StartTimer()
						if err := benchFile(path, size, tc.algs); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		})
	}
}
