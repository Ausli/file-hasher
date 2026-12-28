//go:build benchsha256 && amd64 && !purego

package main

// 配对基准测试（只在带 benchsha256 构建标签时编译，不影响正常测试）：
//
//	go test -tags benchsha256 -run TestBenchSHA256 -v -count=1 .
//
// 同一进程内交替测量：生产实现 base、若干生成器变体（见 sha256_avx2_gen.go）、
// Go 标准库；若设置了 BENCH_OPENSSL_BIN（CI 中由 gcc 编译的 bench/openssl_bench.c），
// 还把 OpenSSL EVP 作为第三方子进程加入同一轮。每轮按正序+逆序对称采样
// （ABCC...CBA），用逐轮配对比值抵消 CPU 频率漂移，因此结果可在不同 runner 硬件间
// 比较“比值”（绝对 MB/s 只在同一次 job 内可比）。
//
// CI 中由 .github/workflows/bench-sha256.yml 运行。

import (
	"crypto/sha256"
	"encoding/binary"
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

// 基准变体（由 sha256_avx2_gen.go 生成到 sha256_avx2_bench_amd64.s）。
//
//go:noescape
func sha256BlockBenchPtr8(state *[8]uint32, data []byte)

//go:noescape
func sha256BlockBenchAlign16(state *[8]uint32, data []byte)

//go:noescape
func sha256BlockBenchSchedFirst(state *[8]uint32, data []byte)

//go:noescape
func sha256BlockBenchSchedFirstPtr(state *[8]uint32, data []byte)

//go:noescape
func sha256BlockBenchPtr8a16(state *[8]uint32, data []byte)

//go:noescape
func sha256BlockBenchPtr8na(state *[8]uint32, data []byte)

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

// benchDigest 与 sha256AVX2Digest 等价，但压缩函数可替换，用于测试生成的各个变体。
type benchDigest struct {
	h     [8]uint32
	x     [64]byte
	nx    int
	len   uint64
	block func(*[8]uint32, []byte)
}

func (d *benchDigest) Reset() {
	d.h = [8]uint32{
		0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
		0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
	}
	d.nx = 0
	d.len = 0
}

func (d *benchDigest) Write(p []byte) error {
	nn := len(p)
	d.len += uint64(nn)
	if d.nx > 0 {
		n := copy(d.x[d.nx:], p)
		d.nx += n
		if d.nx == 64 {
			d.block(&d.h, d.x[:])
			d.nx = 0
		}
		p = p[n:]
	}
	if len(p) >= 64 {
		n := len(p) &^ 63
		d.block(&d.h, p[:n])
		p = p[n:]
	}
	if len(p) > 0 {
		d.nx = copy(d.x[:], p)
	}
	return nil
}

func (d *benchDigest) Sum() []byte {
	d0 := *d
	var tmp [128]byte
	n := d0.nx
	copy(tmp[:], d0.x[:n])
	tmp[n] = 0x80
	padLen := 64
	if n >= 56 {
		padLen = 128
	}
	binary.BigEndian.PutUint64(tmp[padLen-8:], d0.len<<3)
	d0.block(&d0.h, tmp[:64])
	if padLen == 128 {
		d0.block(&d0.h, tmp[64:])
	}
	var out [32]byte
	for i, v := range d0.h {
		binary.BigEndian.PutUint32(out[i*4:], v)
	}
	return out[:]
}

func (d *benchDigest) Close() {}

func benchVariant(block func(*[8]uint32, []byte)) func(string) (hashState, error) {
	return func(name string) (hashState, error) {
		if name != "SHA256" {
			return nil, fmt.Errorf("unsupported algorithm %q", name)
		}
		d := new(benchDigest)
		d.block = block
		d.Reset()
		return d, nil
	}
}

func TestBenchSHA256(t *testing.T) {
	cpuFeatOnce.Do(detectCPUFeatures)
	fmt.Printf("BENCH go=%s os=%s/%s avx2+bmi2=%v sha_ni=%v OPENSSL_ia32cap=%q\n",
		runtime.Version(), runtime.GOOS, runtime.GOARCH, hasAVX2BMI2, hasSHA256Ext, os.Getenv("OPENSSL_ia32cap"))
	if !hasAVX2BMI2 {
		t.Skip("CPU lacks AVX2/BMI2; native AVX2 benchmark not applicable")
	}

	baseFactory := func(name string) (hashState, error) {
		if name != "SHA256" {
			return nil, fmt.Errorf("unsupported algorithm %q", name)
		}
		d := new(sha256AVX2Digest)
		d.Reset()
		return &stdState{d}, nil
	}
	names := []string{"base", "ptr8", "align16", "schedfirst", "sf-ptr", "ptr8-a16", "ptr8-na", "stdlib"}
	factories := []func(string) (hashState, error){
		baseFactory,
		benchVariant(sha256BlockBenchPtr8),
		benchVariant(sha256BlockBenchAlign16),
		benchVariant(sha256BlockBenchSchedFirst),
		benchVariant(sha256BlockBenchSchedFirstPtr),
		benchVariant(sha256BlockBenchPtr8a16),
		benchVariant(sha256BlockBenchPtr8na),
		newStdState,
	}
	opensslIdx := -1
	if bin := os.Getenv("BENCH_OPENSSL_BIN"); bin != "" {
		opensslIdx = len(names)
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

	rounds := 15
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

	printPair := func(a, b int) {
		ratios := make([]float64, 0, rounds)
		for r := 0; r < rounds; r++ {
			ratios = append(ratios, perRound[r][a]/perRound[r][b])
		}
		sort.Float64s(ratios)
		med := ratios[len(ratios)/2]
		fmt.Printf("PAIR %-12s / %-12s median=%.4f (%+.2f%%) p25=%.4f p75=%.4f\n",
			names[a], names[b], med, (med-1)*100, ratios[len(ratios)/4], ratios[len(ratios)*3/4])
	}
	for k := 1; k < n; k++ {
		printPair(0, k) // base 对各实现
	}
	if opensslIdx >= 0 {
		for k := 0; k < n; k++ {
			if k != opensslIdx {
				printPair(k, opensslIdx)
			}
		}
	}
}
