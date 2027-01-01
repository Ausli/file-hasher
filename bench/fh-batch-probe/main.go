// 临时基准探针：验证单进程连续/并发校验多文件时，Go 本地时区初始化与耗时变化。
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Ausli/file-hasher/internal/flow"
)

func gen(dir string, count int, size int64) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	rng := rand.New(rand.NewSource(1))
	for i := range buf {
		buf[i] = byte(rng.Intn(256))
	}
	for i := 0; i < count; i++ {
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("File %d.bin", i)))
		if err != nil {
			return err
		}
		var written int64
		for written < size {
			n := int64(len(buf))
			if size-written < n {
				n = size - written
			}
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			written += n
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

type result struct {
	wall         time.Duration
	files        int
	bytes        int64
	firstFormat  time.Duration
	restFormat   time.Duration
	formatCalls  int
	sampleDigest string
}

func runFiles(files []string, algs []string, chunk int, workers int, doFormat bool) result {
	var res result
	var mu sync.Mutex
	var wg sync.WaitGroup
	jobs := make(chan string)
	start := time.Now()
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range jobs {
				info, err := os.Stat(path)
				if err != nil {
					panic(err)
				}
				var fmtDur time.Duration
				if doFormat {
					t0 := time.Now()
					_ = info.ModTime().Format("2006-01-02 15:04:05")
					fmtDur = time.Since(t0)
				}
				out, err := flow.Run(flow.Options{
					Path:       path,
					FileSize:   info.Size(),
					Algorithms: algs,
					ChunkSize:  chunk,
				})
				if err != nil {
					panic(err)
				}
				mu.Lock()
				if doFormat {
					if res.formatCalls == 0 {
						res.firstFormat = fmtDur
					} else {
						res.restFormat += fmtDur
					}
					res.formatCalls++
				}
				res.files++
				res.bytes += info.Size()
				if res.sampleDigest == "" && len(out.Results) > 0 {
					res.sampleDigest = out.Results[len(out.Results)-1].Hex
				}
				mu.Unlock()
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, f := range files {
			jobs <- f
		}
	}()
	wg.Wait()
	res.wall = time.Since(start)
	return res
}

func listFiles(dir string) []string {
	var files []string
	if err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		panic(err)
	}
	sort.Strings(files)
	return files
}

func main() {
	mode := flag.String("mode", "bench", "gen|bench")
	dir := flag.String("dir", "", "data dir")
	count := flag.Int("count", 0, "gen: file count")
	size := flag.Int64("size", 0, "gen: file size")
	algsFlag := flag.String("algs", "MD5,SHA256,SHA512", "algorithms")
	chunkMB := flag.Int("chunk", 4, "chunk size MB")
	workers := flag.Int("workers", 1, "concurrent file workers")
	format := flag.Bool("format", false, "call modTime.Format per file")
	passes := flag.Int("passes", 1, "measured passes")
	flag.Parse()

	if *mode == "gen" {
		if err := gen(*dir, *count, *size); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("generated %d x %d bytes in %s\n", *count, *size, *dir)
		return
	}
	if *dir == "" {
		flag.Usage()
		os.Exit(1)
	}
	chunkBytes := *chunkMB << 20
	algs := strings.Split(*algsFlag, ",")
	files := listFiles(*dir)
	// 预热一次，保证数据在缓存中（不计入统计）
	_ = runFiles(files, algs, chunkBytes, 1, false)
	for p := 1; p <= *passes; p++ {
		r := runFiles(files, algs, chunkBytes, *workers, *format)
		mb := float64(r.bytes) / (1 << 20)
		fmt.Printf("pass=%d workers=%d format=%v files=%d size=%.1fMB wall=%.3fs throughput=%.1f MB/s files/s=%.0f firstFormat=%v restFormat=%v formatCalls=%d digest=%s...\n",
			p, *workers, *format, r.files, mb, r.wall.Seconds(), mb/r.wall.Seconds(), float64(r.files)/r.wall.Seconds(),
			r.firstFormat, r.restFormat, r.formatCalls, r.sampleDigest[:8])
	}
}
