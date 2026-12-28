//go:build benchsha256 && amd64 && !purego

package main

// 配对基准测试（只在带 benchsha256 构建标签时编译，不影响正常测试）：
//
//	go test -tags benchsha256 -run TestBenchSHA256 -v -count=1 .
//
// 同一进程内交替测量 自研 AVX2 / Go 标准库 / OpenSSL（若可用），每轮按
// 正序+逆序 对称采样（ABCCBA）抵消 CPU 频率漂移，输出各实现中位数与
// 逐轮配对比值。CI 中由 .github/workflows/bench-sha256.yml 运行。

import (
	"crypto/sha256"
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

// benchOpenSSLFactory 由平台文件提供（linux+cgo 时是 OpenSSL EVP，其他情况为 nil）。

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
	if benchOpenSSLFactory != nil {
		names = append(names, "openssl")
		factories = append(factories, benchOpenSSLFactory)
	} else {
		fmt.Println("BENCH openssl factory unavailable on this platform; skipped")
	}

	const size = 32 << 20
	data := make([]byte, size)
	rand.New(rand.NewSource(1)).Read(data)

	// 先校验各实现输出一致
	want := sha256.Sum256(data)
	wantHex := hex.EncodeToString(want[:])
	for i, name := range names {
		st, err := factories[i]("SHA256")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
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
		start := time.Now()
		if err := st.Write(data); err != nil {
			t.Fatal(err)
		}
		_ = st.Sum()
		elapsed := time.Since(start).Seconds()
		st.Close()
		return float64(size) / elapsed / (1 << 20)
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
