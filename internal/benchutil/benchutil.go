// Package benchutil 提供基准测试用的辅助函数（随机文件生成、页缓存驱逐），
// 供根包（BenchmarkCLI）与 internal/compute（BenchmarkComputeHashes）的 benchsha256 基准共用。
package benchutil

import (
	"math/rand"
	"os"
	"testing"
)

// WriteFile 用固定种子的伪随机数据生成大小为 size 的文件。
// 写完后 Sync，让页缓存页变为干净页，Linux 的 POSIX_FADV_DONTNEED 才能驱逐。
func WriteFile(b *testing.B, path string, size int64) {
	b.Helper()
	f, err := os.Create(path)
	if err != nil {
		b.Fatalf("create %s: %v", path, err)
	}
	buf := make([]byte, 1<<20)
	rng := rand.New(rand.NewSource(1))
	for written := int64(0); written < size; {
		n := int64(len(buf))
		if rem := size - written; rem < n {
			n = rem
		}
		rng.Read(buf[:n])
		if _, err := f.Write(buf[:n]); err != nil {
			f.Close()
			b.Fatalf("write %s: %v", path, err)
		}
		written += n
	}
	if err := f.Sync(); err != nil {
		f.Close()
		b.Fatalf("sync %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		b.Fatalf("close %s: %v", path, err)
	}
}
