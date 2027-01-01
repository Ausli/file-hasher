// Command upperbound measures the same-machine pure-memory hashing upper bounds
// used by the README performance table (bench-compare workflow, Windows job).
//
// Methodology (same as docs/DEVELOPMENT.md §4): 32 MiB buffer, production
// hashing implementations (internal/hashing.NewState). Each measurement hashes
// the buffer repeatedly (default 8 iterations) so the timing window is long
// enough to smooth CPU frequency noise, and the best (maximum) of 3 rounds is
// reported because this is an optimistic pure-memory upper bound:
//   - single_md5 / single_sha256 / single_sha512: one thread, full buffer
//   - parallel_sha256: N goroutines (N = min(NumCPU, 8)) each hashing the buffer
//   - parallel_triple: N goroutines each hashing MD5, SHA256, SHA512 in sequence
//     over the buffer (same total CPU work as three parallel algorithm workers)
//
// I/O, syscalls, scheduling, manifest output and process startup are ignored.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// UpperBound 写入 OpenHashTab 报告段的 upper_bound 字段，并由 benchtable 映射到各行。
type UpperBound struct {
	SingleMD5      float64 `json:"single_md5"`
	SingleSHA256   float64 `json:"single_sha256"`
	SingleSHA512   float64 `json:"single_sha512"`
	Threads        int     `json:"threads"`
	ParallelSHA256 float64 `json:"parallel_sha256"`
	ParallelTriple float64 `json:"parallel_triple"`
}

func main() {
	out := flag.String("out", "", "output JSON file (default stdout)")
	rounds := flag.Int("rounds", 3, "measured rounds (best/max)")
	sizeMiB := flag.Int("size-mib", 32, "buffer size in MiB")
	iters := flag.Int("iters", 8, "buffer passes per measured round")
	threads := flag.Int("threads", 0, "parallel workers (0 = min(NumCPU, 8))")
	flag.Parse()

	if *rounds < 1 || *sizeMiB < 1 || *iters < 1 {
		fmt.Fprintln(os.Stderr, "upperbound: -rounds, -size-mib and -iters must be >= 1")
		os.Exit(2)
	}
	n := *threads
	if n <= 0 {
		n = runtime.NumCPU()
		if n > 8 {
			n = 8
		}
	}
	if n < 1 {
		n = 1
	}

	size := *sizeMiB << 20
	data := make([]byte, size)
	rand.New(rand.NewSource(1)).Read(data)

	oldGC := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(oldGC)

	single := func(algo string) (float64, error) {
		if _, err := hashBuffer(algo, data, 1); err != nil {
			return 0, err // warmup
		}
		rates := make([]float64, 0, *rounds)
		for i := 0; i < *rounds; i++ {
			rate, err := hashBuffer(algo, data, *iters)
			if err != nil {
				return 0, err
			}
			rates = append(rates, rate)
		}
		return best(rates), nil
	}

	md5Rate, err := single("MD5")
	if err != nil {
		fatal(err)
	}
	sha256Rate, err := single("SHA256")
	if err != nil {
		fatal(err)
	}
	sha512Rate, err := single("SHA512")
	if err != nil {
		fatal(err)
	}

	parallel := func(algos []string) (float64, error) {
		if _, err := hashParallel(algos, data, n, 1); err != nil {
			return 0, err // warmup
		}
		rates := make([]float64, 0, *rounds)
		for i := 0; i < *rounds; i++ {
			rate, err := hashParallel(algos, data, n, *iters)
			if err != nil {
				return 0, err
			}
			rates = append(rates, rate)
		}
		return best(rates), nil
	}

	parSHA256, err := parallel([]string{"SHA256"})
	if err != nil {
		fatal(err)
	}
	parTriple, err := parallel([]string{"MD5", "SHA256", "SHA512"})
	if err != nil {
		fatal(err)
	}

	ub := UpperBound{
		SingleMD5:      round1(md5Rate),
		SingleSHA256:   round1(sha256Rate),
		SingleSHA512:   round1(sha512Rate),
		Threads:        n,
		ParallelSHA256: round1(parSHA256),
		ParallelTriple: round1(parTriple),
	}
	summary := fmt.Sprintf("upperbound: size=%d MiB rounds=%d iters=%d threads=%d\n"+
		"  single MD5=%.1f SHA256=%.1f SHA512=%.1f MB/s\n"+
		"  parallel SHA256=%.1f triple=%.1f MB/s",
		*sizeMiB, *rounds, *iters, n, ub.SingleMD5, ub.SingleSHA256, ub.SingleSHA512, ub.ParallelSHA256, ub.ParallelTriple)
	fmt.Fprintln(os.Stderr, summary)

	dataOut, err := json.MarshalIndent(ub, "", "  ")
	if err != nil {
		fatal(err)
	}
	dataOut = append(dataOut, '\n')
	if *out == "" {
		if _, err := os.Stdout.Write(dataOut); err != nil {
			fatal(err)
		}
		return
	}
	if err := os.WriteFile(*out, dataOut, 0o644); err != nil {
		fatal(err)
	}
}

func hashBuffer(algo string, data []byte, iters int) (float64, error) {
	st, err := hashing.NewState(algo)
	if err != nil {
		return 0, err
	}
	defer st.Close()
	start := time.Now()
	for i := 0; i < iters; i++ {
		if err := st.Write(data); err != nil {
			return 0, err
		}
	}
	_ = st.Sum()
	elapsed := time.Since(start).Seconds()
	if elapsed <= 0 {
		return 0, fmt.Errorf("zero elapsed time for %s", algo)
	}
	return float64(len(data)*iters) / elapsed / (1 << 20), nil
}

// hashParallel 启动 n 个 goroutine，每个 goroutine 依次对 data 计算 algos 中的每个算法。
// 统计吞吐按文件字节数（每 goroutine 一份 data）计算，与 file-hasher 批量模式口径一致。
func hashParallel(algos []string, data []byte, n, iters int) (float64, error) {
	start := make(chan struct{})
	errCh := make(chan error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			<-start
			for _, algo := range algos {
				st, err := hashing.NewState(algo)
				if err != nil {
					errCh <- err
					return
				}
				for j := 0; j < iters; j++ {
					if err := st.Write(data); err != nil {
						st.Close()
						errCh <- err
						return
					}
				}
				_ = st.Sum()
				st.Close()
			}
		}()
	}
	t0 := time.Now()
	close(start)
	wg.Wait()
	elapsed := time.Since(t0).Seconds()
	select {
	case err := <-errCh:
		return 0, err
	default:
	}
	if elapsed <= 0 {
		return 0, fmt.Errorf("zero elapsed time")
	}
	return float64(n) * float64(len(data)) * float64(iters) / elapsed / (1 << 20), nil
}

func best(values []float64) float64 {
	best := 0.0
	for _, v := range values {
		if v > best {
			best = v
		}
	}
	return best
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "upperbound:", err)
	os.Exit(1)
}
