//go:build benchsha256 && amd64 && !purego

package main

// 配对基准测试（只在带 benchsha256 构建标签时编译，不影响正常测试）：
//
//	go test -tags benchsha256 -run TestBenchSHA256 -v -count=1 .
//
// 同一进程内交替测量 自研 AVX2 / Go 标准库；若设置了 BENCH_OPENSSL_BIN
// （CI 中由 gcc 编译的 bench/openssl_bench.c），则把 OpenSSL EVP 作为第三方
// 子进程参与同一轮的 ABCCBA 对称采样，用逐轮配对比值抵消 CPU 频率漂移。
//
// CI 中由 .github/workflows/bench-sha256.yml 运行。

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

const benchSize = 32 << 20

// throughputReporter 由自行计时的状态实现（如 OpenSSL 子进程）：
// 其 Write 内部已完成计时，measure 直接读取它报告的结果，不再用 Go 侧墙钟重复计时。
type throughputReporter interface {
	ReportedMBps() float64
}

// subprocessState 通过外部程序测量 OpenSSL 吞吐（bench/openssl_bench.c）。
type subprocessState struct {
	bin  string
	mbps float64
}

func (s *subprocessState) Write(p []byte) error {
	out, err := exec.Command(s.bin, strconv.Itoa(benchSize>>20)).Output()
	if err != nil {
		return fmt.Errorf("openssl bench failed: %v: %s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "MBPS="); ok {
			s.mbps, err = strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("parse MBPS: %v", err)
			}
			return nil
		}
	}
	return fmt.Errorf("no MBPS in openssl bench output: %s", out)
}

func (s *subprocessState) Sum() []byte           { return make([]byte, 32) }
func (s *subprocessState) Close()                {}
func (s *subprocessState) ReportedMBps() float64 { return s.mbps }

func TestBenchSHA256(t *testing.T) {
	cpuFeatOnce.Do(detectCPUFeatures)
	fmt.Printf("BENCH go=%s os=%s/%s avx2+bmi2=%v sha_ni=%v OPENSSL_ia32cap=%q\n",
		runtime.Version(), runtime.GOOS, runtime.GOARCH, hasAVX2BMI2, hasSHA256Ext, os.Getenv("OPENSSL_ia32cap"))
	if !hasAVX2BMI2 {
		t.Skip("CPU lacks AVX2/BMI2; native AVX2 benchmark not applicable")
	}

	native := func(name string) (hashState, error) {
		if name != "SHA256" {
			return nil, fmt.Errorf("unsupported algorithm %q", name)
		}
		d := new(sha256AVX2Digest)
		d.Reset()
		return &stdState{d}, nil
	}
	names := []string{"native-avx2", "stdlib"}
	factories := []func(string) (hashState, error){native, newStdState}
	if bin := os.Getenv("BENCH_OPENSSL_BIN"); bin != "" {
		names = append(names, "openssl")
		factories = append(factories, func(string) (hashState, error) {
			return &subprocessState{bin: bin}, nil
		})
	} else {
		fmt.Println("BENCH BENCH_OPENSSL_BIN not set; openssl skipped")
	}

	data := make([]byte, benchSize)
	rand.New(rand.NewSource(1)).Read(data)

	// 先校验各实现输出一致（自行计时的子进程不参与内容校验）
	want := sha256.Sum256(data)
	wantHex := hex.EncodeToString(want[:])
	for i, name := range names {
		st, err := factories[i]("SHA256")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, isReporter := st.(throughputReporter); isReporter {
			st.Close()
			continue
		}
		if err := st.Write(data); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := hex.EncodeToString(st.Sum())
		st.Close()
		if got != wantHex {
			t.Fatalf("%s hash mismatch: got %s want %s", name, got, wantHex)
		}
	}

	measure := func(f func(string) (hashState, error)) float64 {
		st, err := f("SHA256")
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

	rounds := 21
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
		line := fmt.Sprintf("ROUND %02d", r)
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
		fmt.Printf("SUMMARY %-12s median=%.1f mean=%.1f min=%.1f max=%.1f MB/s\n",
			name, s[len(s)/2], mean, s[0], s[len(s)-1])
	}

	for k := 1; k < n; k++ {
		ratios := make([]float64, 0, rounds)
		for r := 0; r < rounds; r++ {
			ratios = append(ratios, perRound[r][0]/perRound[r][k])
		}
		sort.Float64s(ratios)
		med := ratios[len(ratios)/2]
		fmt.Printf("PAIR native-avx2/%-11s median=%.4f (%+.2f%%) p25=%.4f p75=%.4f\n",
			names[k], med, (med-1)*100, ratios[len(ratios)/4], ratios[len(ratios)*3/4])
	}
}
