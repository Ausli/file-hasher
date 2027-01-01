//go:build benchsha256 && amd64 && !purego

package hashing

// SHA-384 / SHA-512 / MD5 配对基准（与 bench_sha256_amd64_test.go 同一套 ABCCBA 方法：
// 同进程正序+逆序交替测量，用逐轮配对比值抵消 CPU 频率漂移）。
// 仅在 -tags benchsha256 下编译；设置 BENCH_OPENSSL_BIN 可把 compare-baselines 分支的 bench/openssl_bench.c
// 编译出的 OpenSSL 子进程加入同一轮配对。

import (
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"runtime/debug"
	"sort"
	"testing"
	"time"
)

const benchRounds = 25

type benchStateFactory func(string) (State, error)

// runABCCBA 对 algo 做 rounds 轮 ABCCBA 配对测量；names[0]/factories[0] 作基准。
func runABCCBA(t *testing.T, algo string, names []string, factories []benchStateFactory, rounds int) {
	t.Helper()
	cpuFeatOnce.Do(detectCPUFeatures)
	fmt.Printf("BENCH algo=%s go=%s os=%s/%s avx2+bmi2=%v sha_ni=%v OPENSSL_ia32cap=%q\n",
		algo, runtime.Version(), runtime.GOOS, runtime.GOARCH, hasAVX2BMI2, hasSHA256Ext, os.Getenv("OPENSSL_ia32cap"))

	data := make([]byte, benchSize)
	rand.New(rand.NewSource(1)).Read(data)

	// 以 Go 标准库结果作为参考，校验各实现输出一致（自行计时的子进程不参与内容校验）。
	ref, err := NewStdState(algo)
	if err != nil {
		t.Fatalf("stdlib ref %s: %v", algo, err)
	}
	if err := ref.Write(data); err != nil {
		t.Fatalf("stdlib ref %s write: %v", algo, err)
	}
	wantHex := hex.EncodeToString(ref.Sum())
	ref.Close()
	for i, name := range names {
		st, err := factories[i](algo)
		if err != nil {
			t.Fatalf("%s/%s: %v", algo, name, err)
		}
		if _, isReporter := st.(throughputReporter); isReporter {
			st.Close()
			continue
		}
		if err := st.Write(data); err != nil {
			t.Fatalf("%s/%s write: %v", algo, name, err)
		}
		got := hex.EncodeToString(st.Sum())
		st.Close()
		if got != wantHex {
			t.Fatalf("%s/%s hash mismatch: got %s want %s", algo, name, got, wantHex)
		}
	}

	measure := func(f benchStateFactory) float64 {
		st, err := f(algo)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if rs, ok := st.(throughputReporter); ok {
			if err := st.Write(nil); err != nil {
				t.Fatal(err)
			}
			return rs.ReportedMBps()
		}
		start := time.Now()
		if err := st.Write(data); err != nil {
			t.Fatal(err)
		}
		_ = st.Sum()
		elapsed := time.Since(start).Seconds()
		return float64(benchSize) / elapsed / (1 << 20)
	}

	// 预热
	for _, f := range factories {
		measure(f)
	}

	oldGC := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(oldGC)

	n := len(factories)
	raw := make([][]float64, n)
	perRound := make([][]float64, rounds)
	for r := 0; r < rounds; r++ {
		vals := make([]float64, n)
		for k := 0; k < n; k++ {
			vals[k] += measure(factories[k])
		}
		for k := n - 1; k >= 0; k-- {
			vals[k] += measure(factories[k])
		}
		line := fmt.Sprintf("ROUND %s %02d", algo, r)
		for k := 0; k < n; k++ {
			vals[k] /= 2
			raw[k] = append(raw[k], vals[k])
			line += fmt.Sprintf(" %s=%.1f", names[k], vals[k])
		}
		perRound[r] = vals
		fmt.Println(line)
	}

	for k, name := range names {
		s := append([]float64(nil), raw[k]...)
		sort.Float64s(s)
		mean := 0.0
		for _, v := range raw[k] {
			mean += v
		}
		mean /= float64(len(raw[k]))
		fmt.Printf("SUMMARY %-10s %-12s median=%.1f mean=%.1f min=%.1f max=%.1f MB/s\n",
			algo, name, s[len(s)/2], mean, s[0], s[len(s)-1])
	}

	printPair := func(a, b int) {
		ratios := make([]float64, 0, rounds)
		for r := 0; r < rounds; r++ {
			ratios = append(ratios, perRound[r][a]/perRound[r][b])
		}
		sort.Float64s(ratios)
		med := ratios[len(ratios)/2]
		fmt.Printf("PAIR %s %-10s / %-10s median=%.4f (%+.2f%%) p25=%.4f p75=%.4f\n",
			algo, names[a], names[b], med, (med-1)*100, ratios[len(ratios)/4], ratios[len(ratios)*3/4])
	}
	for k := 1; k < n; k++ {
		printPair(0, k) // 基准对其它实现
	}
}

func benchSHA2Paired(t *testing.T, algo, opensslAlgo string) {
	t.Helper()
	cpuFeatOnce.Do(detectCPUFeatures)
	if !hasAVX2BMI2 {
		t.Skip("CPU lacks AVX2/BMI2; native AVX2 benchmark not applicable")
	}
	names := []string{"ossl-asm", "stdlib"}
	factories := []benchStateFactory{NewState, NewStdState}
	if bin := os.Getenv("BENCH_OPENSSL_BIN"); bin != "" {
		names = append(names, "openssl")
		factories = append(factories, func(string) (State, error) {
			return &subprocessState{bin: bin, algo: opensslAlgo}, nil
		})
	} else {
		fmt.Printf("BENCH algo=%s BENCH_OPENSSL_BIN not set; openssl skipped\n", algo)
	}
	runABCCBA(t, algo, names, factories, benchRounds)
}

func TestBenchSHA512(t *testing.T) { benchSHA2Paired(t, "SHA512", "sha512") }
func TestBenchSHA384(t *testing.T) { benchSHA2Paired(t, "SHA384", "sha384") }

func TestBenchMD5(t *testing.T) {
	names := []string{"go-stdlib"}
	factories := []benchStateFactory{NewState}
	if bin := os.Getenv("BENCH_OPENSSL_BIN"); bin != "" {
		names = append(names, "openssl")
		factories = append(factories, func(string) (State, error) {
			return &subprocessState{bin: bin, algo: "md5"}, nil
		})
	} else {
		fmt.Println("BENCH algo=MD5 BENCH_OPENSSL_BIN not set; openssl skipped")
	}
	runABCCBA(t, "MD5", names, factories, benchRounds)
}
