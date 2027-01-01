// Command benchtable parses benchmark outputs, merges report fragments, and
// renders the performance tables embedded in README.md / README.en.md.
//
// Subcommands:
//
//	benchtable parse-openssl -raw openssl-raw.txt -cpu ... -cpus ... -os ... -openssl ... -out openssl.json
//	benchtable merge -version v1.5.0 -date 2027-01-01 -openssl openssl.json -openhashtab oht.json -out benchmark.json
//	benchtable render -in docs/benchmarks/v1.5.0.json -write
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const schemaVersion = 1

const (
	markerStart = "<!-- bench:start -->"
	markerEnd   = "<!-- bench:end -->"
)

// Report 是一次版本性能对比的完整数据（docs/benchmarks/<version>.json）。
type Report struct {
	Schema      int         `json:"schema"`
	Version     string      `json:"version,omitempty"`
	Date        string      `json:"date,omitempty"`
	OpenSSL     *PeerReport `json:"openssl,omitempty"`
	OpenHashTab *PeerReport `json:"openhashtab,omitempty"`
}

// PeerReport 是某一对比对象的分段结果（环境 + 数据行；OpenHashTab 段还可带理论上界）。
type PeerReport struct {
	Environment Environment `json:"environment"`
	UpperBound  *UpperBound `json:"upper_bound,omitempty"`
	Rows        []Row       `json:"rows"`
}

// UpperBound 是同机纯内存哈希理论上界（由 tools/benchcompare/upperbound 测得）。
type UpperBound struct {
	SingleMD5      float64 `json:"single_md5"`
	SingleSHA256   float64 `json:"single_sha256"`
	SingleSHA512   float64 `json:"single_sha512"`
	Threads        int     `json:"threads"`
	ParallelSHA256 float64 `json:"parallel_sha256"`
	ParallelTriple float64 `json:"parallel_triple"`
}

// Environment 记录测量环境；两个分段分别记录各自 runner / 机器的信息。
type Environment struct {
	CPU         string `json:"cpu"`
	LogicalCPUs int    `json:"logical_cpus,omitempty"`
	SHANI       *bool  `json:"sha_ni,omitempty"`
	OS          string `json:"os"`
	Go          string `json:"go"`
	OpenSSL     string `json:"openssl,omitempty"`
	OpenHashTab string `json:"openhashtab,omitempty"`
}

// Row 是表格中的一行：本项目与对比对象的吞吐（MB/s）及比值。
type Row struct {
	Algo         string  `json:"algo,omitempty"`
	Key          string  `json:"key,omitempty"`
	LabelZH      string  `json:"label_zh,omitempty"`
	LabelEN      string  `json:"label_en,omitempty"`
	OursMBps     float64 `json:"ours_mbps"`
	PeerMBps     float64 `json:"peer_mbps"`
	UpperMBps    float64 `json:"upper_mbps,omitempty"`
	Ratio        float64 `json:"ratio,omitempty"`
	RatioCILow   float64 `json:"ratio_ci_low,omitempty"`
	RatioCIHigh  float64 `json:"ratio_ci_high,omitempty"`
	OursWallMBps float64 `json:"ours_wall_mbps,omitempty"`
	WallRatio    float64 `json:"wall_ratio,omitempty"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "parse-openssl":
		err = runParseOpenSSL(os.Args[2:])
	case "merge":
		err = runMerge(os.Args[2:])
	case "render":
		err = runRender(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "benchtable:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  benchtable parse-openssl -raw <go-test-output> -cpu <cpu> -cpus <n> -os <os> -openssl <ver> [-out file]
  benchtable merge -version <ver> [-date YYYY-MM-DD] -openssl <json> -openhashtab <json> [-upper upper.json] [-out file]
  benchtable render -in <report.json> [-write] [-readme README.md] [-readme-en README.en.md] [-zh-out file] [-en-out file]`)
}

// ---------- parse-openssl ----------

func runParseOpenSSL(args []string) error {
	fs := flag.NewFlagSet("parse-openssl", flag.ContinueOnError)
	rawPath := fs.String("raw", "", "go test output file (TestBenchSHA256/SHA384/SHA512/MD5 -v)")
	cpu := fs.String("cpu", "", "CPU model name")
	cpus := fs.Int("cpus", 0, "logical CPU count")
	osName := fs.String("os", "", "OS / runner label")
	opensslVer := fs.String("openssl", "", "OpenSSL version")
	out := fs.String("out", "", "output JSON file (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *rawPath == "" {
		return errors.New("parse-openssl: -raw is required")
	}
	raw, err := os.ReadFile(*rawPath)
	if err != nil {
		return err
	}
	env := Environment{CPU: *cpu, LogicalCPUs: *cpus, OS: *osName, OpenSSL: *opensslVer}
	report, err := parseOpenSSLOutput(string(raw), env)
	if err != nil {
		return err
	}
	return writeJSON(*out, report)
}

type opensslAlgoData struct {
	summaries map[string]float64
	pairs     map[string]float64
	rounds    []map[string]float64
}

// parseOpenSSLOutput 解析 internal/hashing 配对基准的 -v 输出。
// 输出中每个 TestBench* 先打印 BENCH 行，再打印 SUMMARY / PAIR 行；
// SHA-256 的 BENCH 行没有 algo= 字段，默认按 SHA256 处理。
func parseOpenSSLOutput(raw string, env Environment) (PeerReport, error) {
	states := make(map[string]*opensslAlgoData)
	get := func(algo string) *opensslAlgoData {
		st := states[algo]
		if st == nil {
			st = &opensslAlgoData{
				summaries: make(map[string]float64),
				pairs:     make(map[string]float64),
			}
			states[algo] = st
		}
		return st
	}

	current := ""
	var detectedGo string
	var detectedSHANI *bool
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "BENCH "):
			fields := strings.Fields(line)
			current = "SHA256"
			for _, f := range fields[1:] {
				if v, ok := strings.CutPrefix(f, "algo="); ok {
					current = v
				}
				if v, ok := strings.CutPrefix(f, "go="); ok && detectedGo == "" {
					detectedGo = v
				}
				if v, ok := strings.CutPrefix(f, "sha_ni="); ok {
					if b, err := parseBool(v); err == nil {
						detectedSHANI = &b
					}
				}
			}
			get(current)
		case strings.HasPrefix(line, "ROUND "):
			if current != "" {
				if vals := parseRoundValues(line); len(vals) > 0 {
					st := get(current)
					st.rounds = append(st.rounds, vals)
				}
			}
		case strings.HasPrefix(line, "SUMMARY "):
			algo, name, median, ok := parseSummaryLine(line, current)
			if ok {
				get(algo).summaries[name] = median
			}
		case strings.HasPrefix(line, "PAIR "):
			algo, a, b, ratio, ok := parsePairLine(line, current)
			if ok {
				get(algo).pairs[a+"/"+b] = ratio
			}
		}
	}

	if env.Go == "" {
		env.Go = detectedGo
	}
	if env.SHANI == nil {
		env.SHANI = detectedSHANI
	}

	expected := []struct {
		algo string
		ours string
	}{
		{"SHA256", "ours"},
		{"SHA384", "ossl-asm"},
		{"SHA512", "ossl-asm"},
		{"MD5", "go-stdlib"},
	}
	rows := make([]Row, 0, len(expected))
	for _, e := range expected {
		st := states[e.algo]
		if st == nil {
			return PeerReport{}, fmt.Errorf("parse-openssl: missing benchmark output for %s", e.algo)
		}
		ours := st.summaries[e.ours]
		peer := st.summaries["openssl"]
		if ours <= 0 || peer <= 0 {
			return PeerReport{}, fmt.Errorf("parse-openssl: missing %s SUMMARY for ours(%s)=%.1f or openssl=%.1f (is BENCH_OPENSSL_BIN set?)", e.algo, e.ours, ours, peer)
		}
		ratio := st.pairs[e.ours+"/openssl"]
		if ratio <= 0 {
			if inv := st.pairs["openssl/"+e.ours]; inv > 0 {
				ratio = 1 / inv
			}
		}
		if ratio <= 0 {
			ratio = ours / peer
		}
		row := Row{
			Algo:     e.algo,
			OursMBps: round1(ours),
			PeerMBps: round1(peer),
			Ratio:    round4(ratio),
		}
		if series := pairedRatios(st.rounds, e.ours, "openssl"); len(series) >= 2 {
			if lo, hi, ok := bootstrapMedianCI(series, 2000); ok {
				row.RatioCILow = round4(lo)
				row.RatioCIHigh = round4(hi)
			}
		}
		rows = append(rows, row)
	}
	return PeerReport{Environment: env, Rows: rows}, nil
}

func parseSummaryLine(line, current string) (algo, name string, median float64, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 || fields[0] != "SUMMARY" {
		return "", "", 0, false
	}
	mi := -1
	for i := 1; i < len(fields); i++ {
		if strings.HasPrefix(fields[i], "median=") {
			mi = i
			break
		}
	}
	if mi < 1 {
		return "", "", 0, false
	}
	v, err := parseFloat(strings.TrimPrefix(fields[mi], "median="))
	if err != nil {
		return "", "", 0, false
	}
	mid := fields[1:mi]
	switch len(mid) {
	case 1:
		algo, name = current, mid[0]
	case 2:
		algo, name = mid[0], mid[1]
	default:
		return "", "", 0, false
	}
	if algo == "" {
		return "", "", 0, false
	}
	return algo, name, v, true
}

func parsePairLine(line, current string) (algo, a, b string, ratio float64, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "PAIR" {
		return "", "", "", 0, false
	}
	slash := -1
	for i := 1; i < len(fields); i++ {
		if fields[i] == "/" {
			slash = i
			break
		}
	}
	if slash < 2 || slash+2 >= len(fields) {
		return "", "", "", 0, false
	}
	switch slash {
	case 2:
		algo, a, b = current, fields[1], fields[3]
	case 3:
		algo, a, b = fields[1], fields[2], fields[4]
	default:
		return "", "", "", 0, false
	}
	for i := slash + 2; i < len(fields); i++ {
		if v, ok := strings.CutPrefix(fields[i], "median="); ok {
			f, err := parseFloat(v)
			if err == nil {
				return algo, a, b, f, true
			}
		}
	}
	return "", "", "", 0, false
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	return f, err
}

func parseBool(s string) (bool, error) {
	switch s {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("invalid bool %q", s)
}

// parseRoundValues 解析 ROUND 行中 name=value 形式的各实现吞吐（忽略轮次/算法名等无 = 的字段）。
func parseRoundValues(line string) map[string]float64 {
	vals := make(map[string]float64)
	for _, f := range strings.Fields(line)[1:] {
		name, num, ok := strings.Cut(f, "=")
		if !ok {
			continue
		}
		if v, err := strconv.ParseFloat(num, 64); err == nil {
			vals[name] = v
		}
	}
	return vals
}

// pairedRatios 从逐轮输出重建 a/b 的逐轮配对比值序列。
func pairedRatios(rounds []map[string]float64, a, b string) []float64 {
	out := make([]float64, 0, len(rounds))
	for _, r := range rounds {
		va, oka := r[a]
		vb, okb := r[b]
		if oka && okb && vb > 0 {
			out = append(out, va/vb)
		}
	}
	return out
}

// bootstrapMedianCI 对配对比值序列做固定种子 bootstrap，返回中位数的 95% 置信区间。
// 固定种子与迭代次数保证同一份 raw 日志重复解析得到相同 CI。
func bootstrapMedianCI(x []float64, iters int) (lo, hi float64, ok bool) {
	if len(x) < 2 || iters <= 0 {
		return 0, 0, false
	}
	rng := rand.New(rand.NewSource(1))
	n := len(x)
	buf := make([]float64, n)
	meds := make([]float64, iters)
	for i := 0; i < iters; i++ {
		for j := 0; j < n; j++ {
			buf[j] = x[rng.Intn(n)]
		}
		sort.Float64s(buf)
		if n%2 == 1 {
			meds[i] = buf[n/2]
		} else {
			meds[i] = (buf[n/2-1] + buf[n/2]) / 2
		}
	}
	sort.Float64s(meds)
	lo = meds[int(math.Floor(0.025*float64(iters-1)))]
	hi = meds[int(math.Ceil(0.975*float64(iters-1)))]
	return lo, hi, hi >= lo
}

// ---------- merge ----------

func runMerge(args []string) error {
	fs := flag.NewFlagSet("merge", flag.ContinueOnError)
	version := fs.String("version", "", "release version, e.g. v1.5.0")
	date := fs.String("date", "", "measurement date YYYY-MM-DD (default today UTC)")
	opensslPath := fs.String("openssl", "", "OpenSSL fragment JSON")
	ohtPath := fs.String("openhashtab", "", "OpenHashTab fragment JSON")
	upperPath := fs.String("upper", "", "optional theoretical upper bound JSON (tools/benchcompare/upperbound)")
	out := fs.String("out", "", "output report JSON (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *version == "" {
		return errors.New("merge: -version is required")
	}
	if *opensslPath == "" || *ohtPath == "" {
		return errors.New("merge: -openssl and -openhashtab are required")
	}
	var sslPeer, ohtPeer PeerReport
	if err := readJSON(*opensslPath, &sslPeer); err != nil {
		return err
	}
	if err := readJSON(*ohtPath, &ohtPeer); err != nil {
		return err
	}
	if len(sslPeer.Rows) == 0 || len(ohtPeer.Rows) == 0 {
		return errors.New("merge: benchmark fragments must contain rows")
	}
	if *upperPath != "" {
		var ub UpperBound
		if err := readJSON(*upperPath, &ub); err != nil {
			return err
		}
		ohtPeer.UpperBound = &ub
		for i := range ohtPeer.Rows {
			upper := upperForRow(ohtPeer.Rows[i].Key, ub)
			if upper <= 0 {
				return fmt.Errorf("merge: cannot map upper bound to row key %q", ohtPeer.Rows[i].Key)
			}
			ohtPeer.Rows[i].UpperMBps = upper
		}
	}
	d := *date
	if d == "" {
		d = time.Now().UTC().Format("2006-01-02")
	}
	report := Report{
		Schema:      schemaVersion,
		Version:     *version,
		Date:        d,
		OpenSSL:     &sslPeer,
		OpenHashTab: &ohtPeer,
	}
	return writeJSON(*out, report)
}

// upperForRow 按 OpenHashTab 对比场景把同机理论上界映射到行：
// 单文件取单核上限（SHA-256 为自身单核，三算法受最慢单算法限制）；
// 多文件取 N 线程纯内存吞吐（SHA-256 或三算法）。
func upperForRow(key string, ub UpperBound) float64 {
	switch {
	case strings.HasPrefix(key, "single-sha256"):
		return ub.SingleSHA256
	case strings.HasPrefix(key, "single-triple"):
		return minPositive(ub.SingleMD5, ub.SingleSHA256, ub.SingleSHA512)
	case strings.Contains(key, "triple"):
		return ub.ParallelTriple
	case strings.Contains(key, "sha256"):
		return ub.ParallelSHA256
	}
	return 0
}

func minPositive(values ...float64) float64 {
	min := 0.0
	for _, v := range values {
		if v <= 0 {
			continue
		}
		if min == 0 || v < min {
			min = v
		}
	}
	return min
}

// ---------- render ----------

func runRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	in := fs.String("in", "", "benchmark report JSON")
	write := fs.Bool("write", false, "update README.md and README.en.md in place")
	readmeZH := fs.String("readme", "README.md", "Chinese README path for -write")
	readmeEN := fs.String("readme-en", "README.en.md", "English README path for -write")
	zhOut := fs.String("zh-out", "", "write Chinese block to file")
	enOut := fs.String("en-out", "", "write English block to file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("render: -in is required")
	}
	var report Report
	if err := readJSON(*in, &report); err != nil {
		return err
	}
	zh := RenderBlock(&report, "zh")
	en := RenderBlock(&report, "en")
	if *zhOut != "" {
		if err := os.WriteFile(*zhOut, []byte(zh+"\n"), 0o644); err != nil {
			return err
		}
	}
	if *enOut != "" {
		if err := os.WriteFile(*enOut, []byte(en+"\n"), 0o644); err != nil {
			return err
		}
	}
	if *write {
		if err := updateReadme(*readmeZH, zh); err != nil {
			return err
		}
		if err := updateReadme(*readmeEN, en); err != nil {
			return err
		}
	}
	if !*write && *zhOut == "" && *enOut == "" {
		fmt.Println(zh)
		fmt.Println()
		fmt.Println(en)
	}
	return nil
}

// RenderBlock 渲染单个语言的 README 表格块（不含标记行）。
func RenderBlock(r *Report, lang string) string {
	zh := lang == "zh"
	var b strings.Builder

	if r.OpenSSL != nil && len(r.OpenSSL.Rows) > 0 {
		peerName := "OpenSSL"
		if v := r.OpenSSL.Environment.OpenSSL; v != "" {
			peerName += " " + v
		}
		if zh {
			fmt.Fprintf(&b, "**核心哈希（AVX2 路径，对比 %s%s）**\n\n", peerName, cpuTag(r.OpenSSL.Environment, zh))
			b.WriteString("| 算法 | file-hasher | " + peerName + " | 相对 |\n")
			b.WriteString("| :--- | ---: | ---: | ---: |\n")
		} else {
			fmt.Fprintf(&b, "**Core hashing (AVX2 path vs %s%s)**\n\n", peerName, cpuTag(r.OpenSSL.Environment, zh))
			b.WriteString("| Algorithm | file-hasher | " + peerName + " | Relative |\n")
			b.WriteString("| :--- | ---: | ---: | ---: |\n")
		}
		for _, row := range r.OpenSSL.Rows {
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n",
				algoLabel(row.Algo), fmtMBps(row.OursMBps), fmtMBps(row.PeerMBps), fmtRelative(row))
		}
		b.WriteString("\n")
	}

	if r.OpenHashTab != nil && len(r.OpenHashTab.Rows) > 0 {
		hasUpper := false
		for _, row := range r.OpenHashTab.Rows {
			if row.UpperMBps > 0 {
				hasUpper = true
				break
			}
		}
		if zh {
			b.WriteString("**Windows 端到端（对比 OpenHashTab" + cpuTag(r.OpenHashTab.Environment, zh) + "）**\n\n")
			if hasUpper {
				b.WriteString("| 场景 | 理论上界 | file-hasher | 上界占比 | OpenHashTab | 上界占比 | 相对 |\n")
				b.WriteString("| :--- | ---: | ---: | ---: | ---: | ---: | ---: |\n")
			} else {
				b.WriteString("| 场景 | file-hasher | OpenHashTab | 相对 |\n")
				b.WriteString("| :--- | ---: | ---: | ---: |\n")
			}
		} else {
			b.WriteString("**Windows end-to-end (vs OpenHashTab" + cpuTag(r.OpenHashTab.Environment, zh) + ")**\n\n")
			if hasUpper {
				b.WriteString("| Scenario | Upper bound | file-hasher | % of bound | OpenHashTab | % of bound | Relative |\n")
				b.WriteString("| :--- | ---: | ---: | ---: | ---: | ---: | ---: |\n")
			} else {
				b.WriteString("| Scenario | file-hasher | OpenHashTab | Relative |\n")
				b.WriteString("| :--- | ---: | ---: | ---: |\n")
			}
		}
		for _, row := range r.OpenHashTab.Rows {
			label := row.LabelZH
			if !zh {
				label = row.LabelEN
			}
			if label == "" {
				label = row.Key
			}
			if label == "" {
				label = row.Algo
			}
			if hasUpper {
				if row.UpperMBps > 0 {
					fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n",
						label, fmtMBps(row.UpperMBps),
						fmtMBps(row.OursMBps), fmtPct(row.OursMBps/row.UpperMBps),
						fmtMBps(row.PeerMBps), fmtPct(row.PeerMBps/row.UpperMBps),
						fmtRelative(row))
				} else {
					fmt.Fprintf(&b, "| %s | — | %s | — | %s | — | %s |\n",
						label, fmtMBps(row.OursMBps), fmtMBps(row.PeerMBps), fmtRelative(row))
				}
			} else {
				fmt.Fprintf(&b, "| %s | %s | %s | %s |\n",
					label, fmtMBps(row.OursMBps), fmtMBps(row.PeerMBps), fmtRelative(row))
			}
		}
		b.WriteString("\n")
	}

	// 脚注：两个分段的环境可能不同（CI 上分别在 Linux / Windows runner 测得）；
	// 同机测量时公共环境只写一次，避免重复。
	b.WriteString("<sub>" + measurementNote(r, zh) + "</sub>")
	if hasUpperBound(r.OpenHashTab) {
		threads := 0
		if r.OpenHashTab != nil && r.OpenHashTab.UpperBound != nil {
			threads = r.OpenHashTab.UpperBound.Threads
		}
		b.WriteString("<br>\n<sub>")
		if zh {
			t := "多线程"
			if threads > 0 {
				t = fmt.Sprintf("%d 线程", threads)
			}
			b.WriteString("理论上界：同机同实现纯内存哈希上限（单文件取最慢单算法单核吞吐，多文件取 " + t + "纯内存吞吐；忽略 I/O、系统调用、调度、清单输出与进程启动）。")
		} else {
			t := "multi-threaded"
			if threads > 0 {
				t = fmt.Sprintf("%d-thread", threads)
			}
			b.WriteString("Upper bound: same-machine pure-memory hashing limit with the same implementation (slowest single-core algorithm for single-file, " + t + " pure-memory throughput for multi-file; ignoring I/O, syscalls, scheduling, manifest output and process startup).")
		}
		b.WriteString("</sub>")
	}
	return b.String()
}

func hasUpperBound(peer *PeerReport) bool {
	if peer == nil {
		return false
	}
	for _, row := range peer.Rows {
		if row.UpperMBps > 0 {
			return true
		}
	}
	return false
}

func measurementNote(r *Report, zh bool) string {
	sep := "，"
	if !zh {
		sep = ", "
	}
	ssl := r.OpenSSL
	oht := r.OpenHashTab
	sameHost := ssl != nil && oht != nil &&
		ssl.Environment.CPU != "" && ssl.Environment.CPU == oht.Environment.CPU &&
		ssl.Environment.LogicalCPUs > 0 && ssl.Environment.LogicalCPUs == oht.Environment.LogicalCPUs &&
		ssl.Environment.OS != "" && ssl.Environment.OS == oht.Environment.OS
	if sameHost {
		env := ssl.Environment
		common := []string{env.CPU}
		if zh {
			common = append(common, fmt.Sprintf("%d 线程", env.LogicalCPUs))
		} else {
			common = append(common, fmt.Sprintf("%d threads", env.LogicalCPUs))
		}
		common = append(common, env.OS)
		sameGo := env.Go != "" && env.Go == oht.Environment.Go
		if sameGo {
			common = append(common, env.Go)
		}
		var sslOnly, ohtOnly []string
		if !sameGo && env.Go != "" {
			sslOnly = append(sslOnly, env.Go)
		}
		if !sameGo && oht.Environment.Go != "" {
			ohtOnly = append(ohtOnly, oht.Environment.Go)
		}
		if note := shaNote(env, zh); note != "" {
			sslOnly = append(sslOnly, note)
		}
		if env.OpenSSL != "" {
			sslOnly = append(sslOnly, "OpenSSL "+env.OpenSSL)
		}
		if oht.Environment.OpenHashTab != "" {
			ohtOnly = append(ohtOnly, "OpenHashTab "+oht.Environment.OpenHashTab)
		}
		if zh {
			return "测量于 " + r.Date + "；测量环境：" + strings.Join(common, sep) +
				"；核心哈希：" + strings.Join(sslOnly, sep) +
				"；Windows 端到端：" + strings.Join(ohtOnly, sep) +
				"。" + ratioLegend(true)
		}
		return "Measured on " + r.Date + "; environment: " + strings.Join(common, sep) +
			"; core hashing: " + strings.Join(sslOnly, sep) +
			"; Windows end-to-end: " + strings.Join(ohtOnly, sep) +
			". " + ratioLegend(false)
	}
	if zh {
		return "测量于 " + r.Date + "；核心哈希：" + envParts(ssl, true, zh, sep) + "；Windows 端到端：" + envParts(oht, false, zh, sep) + "。" + ratioLegend(true)
	}
	return "Measured on " + r.Date + "; core hashing: " + envParts(ssl, true, zh, sep) + "; Windows end-to-end: " + envParts(oht, false, zh, sep) + ". " + ratioLegend(false)
}

// cpuTag 把测量机器写进表题，提醒读者比值是硬件相关的（不是跨 CPU 常数）。
func cpuTag(env Environment, zh bool) string {
	if env.CPU == "" {
		return ""
	}
	if zh {
		return "；" + env.CPU
	}
	return "; " + env.CPU
}

// ratioLegend 是性能表脚注的共同尾部：说明列含义、±（95% CI）与 ≈（不显著）标记，
// 并明确同机比值并非“硬件无关”（跨 CPU 微架构 / 虚拟化拓扑仍可能有系统差异）。
func ratioLegend(zh bool) string {
	if zh {
		return "「相对」列以对比对象为 100%，显示点估计与方括号内的 95% 置信区间（单次运行内逐轮配对 bootstrap），≈ 表示该区间跨过 100%（本次运行内差异不显著）；跨运行/跨主机差异可能超出该区间，且比值随 CPU 微架构与虚拟化拓扑变化（表题标注本次测量的 CPU，跨 CPU 可差数个百分点、端到端可差十余个百分点），请勿视为跨硬件常数；核心哈希为单线程纯内存 AVX2 微基准（CPU 支持 SHA-NI 时仍强制走 AVX2），端到端为生产调度路径且来自共享 runner；绝对值请勿跨表比较，仅供参考。完整数据见 [开发与实现细节](docs/DEVELOPMENT.md#性能)。"
	}
	return "In the Relative column the peer counts as 100%; each cell shows the point estimate followed by the bracketed 95% confidence interval from a paired-round bootstrap within this single run, and ≈ marks intervals that cross 100% (not significant within this run). Run-to-run or host-level differences may exceed that interval, and ratios change with CPU microarchitecture and virtualization topology (each table title names the CPU used; cross-CPU shifts can reach several percentage points for core hashing and 10+ percentage points end-to-end), so do not treat them as hardware-independent constants. Core hashing is a single-thread pure-memory AVX2 microbenchmark (AVX2 is forced even when SHA-NI is present); end-to-end uses the production dispatch path on shared runners; do not compare absolute MB/s across tables — values are for reference only. Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能)."
}

func shaNote(env Environment, zh bool) string {
	if env.SHANI == nil {
		return ""
	}
	switch {
	case *env.SHANI && zh:
		return "支持 SHA-NI（对比强制走 AVX2）"
	case *env.SHANI:
		return "SHA-NI present (AVX2 path compared)"
	case zh:
		return "无 SHA-NI"
	default:
		return "no SHA-NI"
	}
}

func envParts(peer *PeerReport, withSHA bool, zh bool, sep string) string {
	if peer == nil {
		return ""
	}
	env := peer.Environment
	var parts []string
	if env.CPU != "" {
		parts = append(parts, env.CPU)
	}
	if env.LogicalCPUs > 0 {
		if zh {
			parts = append(parts, fmt.Sprintf("%d 线程", env.LogicalCPUs))
		} else {
			parts = append(parts, fmt.Sprintf("%d threads", env.LogicalCPUs))
		}
	}
	if env.OS != "" {
		parts = append(parts, env.OS)
	}
	if withSHA {
		if note := shaNote(env, zh); note != "" {
			parts = append(parts, note)
		}
	}
	if env.Go != "" {
		parts = append(parts, env.Go)
	}
	if env.OpenSSL != "" {
		parts = append(parts, "OpenSSL "+env.OpenSSL)
	}
	if env.OpenHashTab != "" {
		parts = append(parts, "OpenHashTab "+env.OpenHashTab)
	}
	return strings.Join(parts, sep)
}

func algoLabel(algo string) string {
	switch strings.ToUpper(algo) {
	case "SHA224":
		return "SHA-224"
	case "SHA256":
		return "SHA-256"
	case "SHA384":
		return "SHA-384"
	case "SHA512":
		return "SHA-512"
	default:
		return algo
	}
}

func rowRatio(row Row) float64 {
	if row.Ratio > 0 {
		return row.Ratio
	}
	if row.PeerMBps > 0 {
		return row.OursMBps / row.PeerMBps
	}
	return 0
}

func fmtMBps(v float64) string {
	return fmt.Sprintf("%.0f MB/s", math.Round(v))
}

func fmtPct(r float64) string {
	return fmt.Sprintf("%.0f%%", math.Round(r*100))
}

// fmtRelative 渲染「相对」列：有 95% CI 时显示“97.2% [96.9–98.4]”（点估计 + 方括号内的 CI，
// 窄区间保留 1 位小数避免核心哈希被取整成同一数字），CI 跨过 100% 时前置 ≈；
// 旧报告没有 CI 字段时退回纯百分比。
func fmtRelative(row Row) string {
	ratio := rowRatio(row)
	if row.RatioCILow <= 0 || row.RatioCIHigh <= 0 {
		return fmtPct(ratio)
	}
	decimals := 0
	if (row.RatioCIHigh-row.RatioCILow)*100 < 2 {
		decimals = 1
	}
	cell := fmt.Sprintf("%s%% [%s–%s]",
		fmtPctValue(ratio, decimals),
		fmtPctValue(row.RatioCILow, decimals),
		fmtPctValue(row.RatioCIHigh, decimals))
	if row.RatioCILow <= 1 && row.RatioCIHigh >= 1 {
		return "≈ " + cell
	}
	return cell
}

func fmtPctValue(ratio float64, decimals int) string {
	return fmt.Sprintf("%.*f", decimals, ratio*100)
}

func updateReadme(path, block string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	updated, err := replaceMarkedBlock(string(data), block)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, []byte(updated), 0o644)
}

func replaceMarkedBlock(content, block string) (string, error) {
	if strings.Count(content, markerStart) != 1 || strings.Count(content, markerEnd) != 1 {
		return "", errors.New("expected exactly one <!-- bench:start --> and <!-- bench:end --> marker")
	}
	start := strings.Index(content, markerStart) + len(markerStart)
	rest := content[start:]
	end := strings.Index(rest, markerEnd)
	if end < 0 {
		return "", errors.New("bench:end marker must follow bench:start")
	}
	body := "\n" + strings.TrimSpace(block) + "\n"
	return content[:start] + body + rest[end:], nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func readJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if path == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
