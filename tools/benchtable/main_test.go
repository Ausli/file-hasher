package main

import (
	"strings"
	"testing"
)

const sampleOpenSSLOutput = `
BENCH go=go1.27.5 os=windows/amd64 avx2+bmi2=true sha_ni=false OPENSSL_ia32cap=""
SUMMARY ours         median=430.8 mean=433.5 min=395.1 max=458.7 MB/s
SUMMARY ossl-asm     median=435.3 mean=437.5 min=408.6 max=461.2 MB/s
SUMMARY stdlib       median=384.7 mean=377.7 min=352.1 max=389.7 MB/s
SUMMARY openssl      median=454.6 mean=445.9 min=414.5 max=463.4 MB/s
PAIR ours         / ossl-asm     median=0.9929 (-0.71%) p25=0.9759 p75=1.0024
PAIR ours         / openssl      median=0.9726 (-2.74%) p25=0.9100 p75=1.0280
PAIR ours         / openssl      median=0.9726 (-2.74%) p25=0.9100 p75=1.0280
BENCH algo=SHA512 go=go1.27.5 os=windows/amd64 avx2+bmi2=true sha_ni=false OPENSSL_ia32cap=""
SUMMARY SHA512     ossl-asm     median=652.1 mean=643.9 min=551.9 max=680.0 MB/s
SUMMARY SHA512     stdlib       median=549.8 mean=545.2 min=478.4 max=579.7 MB/s
SUMMARY SHA512     openssl      median=676.5 mean=670.8 min=608.3 max=717.5 MB/s
PAIR SHA512 ossl-asm   / stdlib     median=1.1797 (+17.97%) p25=1.1537 p75=1.2081
PAIR SHA512 ossl-asm   / openssl    median=0.9690 (-3.10%) p25=0.9236 p75=1.0013
BENCH algo=SHA384 go=go1.27.5 os=windows/amd64 avx2+bmi2=true sha_ni=false OPENSSL_ia32cap=""
SUMMARY SHA384     ossl-asm     median=654.1 mean=649.6 min=586.7 max=689.9 MB/s
SUMMARY SHA384     stdlib       median=553.2 mean=553.6 min=503.2 max=583.0 MB/s
SUMMARY SHA384     openssl      median=668.8 mean=660.7 min=598.6 max=691.5 MB/s
PAIR SHA384 ossl-asm   / openssl    median=0.9831 (-1.69%) p25=0.9582 p75=1.0105
BENCH algo=MD5 go=go1.27.5 os=windows/amd64 avx2+bmi2=true sha_ni=false OPENSSL_ia32cap=""
SUMMARY MD5        go-stdlib    median=768.0 mean=767.7 min=722.8 max=792.4 MB/s
SUMMARY MD5        openssl      median=756.2 mean=756.7 min=729.2 max=774.5 MB/s
PAIR MD5 go-stdlib  / openssl    median=1.0202 (+2.02%) p25=1.0014 p75=1.0264
`

func TestParseOpenSSLOutput(t *testing.T) {
	env := Environment{CPU: "i5-9300H", LogicalCPUs: 8, OS: "Windows", OpenSSL: "4.1.1"}
	report, err := parseOpenSSLOutput(sampleOpenSSLOutput, env)
	if err != nil {
		t.Fatal(err)
	}
	if report.Environment.Go != "go1.27.5" {
		t.Errorf("go = %q, want go1.27.5", report.Environment.Go)
	}
	if report.Environment.SHANI == nil || *report.Environment.SHANI {
		t.Errorf("sha_ni = %v, want false", report.Environment.SHANI)
	}
	if len(report.Rows) != 4 {
		t.Fatalf("rows = %d, want 4", len(report.Rows))
	}
	want := []struct {
		algo  string
		ours  float64
		peer  float64
		ratio float64
	}{
		{"SHA256", 430.8, 454.6, 0.9726},
		{"SHA384", 654.1, 668.8, 0.9831},
		{"SHA512", 652.1, 676.5, 0.969},
		{"MD5", 768.0, 756.2, 1.0202},
	}
	for i, w := range want {
		got := report.Rows[i]
		if got.Algo != w.algo || got.OursMBps != w.ours || got.PeerMBps != w.peer || got.Ratio != w.ratio {
			t.Errorf("row[%d] = %+v, want %+v", i, got, w)
		}
	}
}

func TestParseOpenSSLOutputCI(t *testing.T) {
	rounds := "ROUND 00 ours=429.0 ossl-asm=428.0 openssl=441.0\n" +
		"ROUND 01 ours=432.0 ossl-asm=431.0 openssl=444.0\n" +
		"ROUND 02 ours=430.0 ossl-asm=429.0 openssl=442.5\n" +
		"ROUND 03 ours=431.0 ossl-asm=430.0 openssl=443.5\n"
	raw := strings.Replace(sampleOpenSSLOutput,
		"SUMMARY ours         median=430.8", rounds+"SUMMARY ours         median=430.8", 1)
	report, err := parseOpenSSLOutput(raw, Environment{})
	if err != nil {
		t.Fatal(err)
	}
	row := report.Rows[0]
	if row.Algo != "SHA256" || row.RatioCILow <= 0 || row.RatioCIHigh <= row.RatioCILow {
		t.Fatalf("SHA256 row missing bootstrap CI: %+v", row)
	}
	if row.RatioCILow >= 0.9726 || row.RatioCIHigh <= 0.9726 {
		t.Fatalf("CI [%.4f, %.4f] should bracket ratio %.4f", row.RatioCILow, row.RatioCIHigh, row.Ratio)
	}
	// 未提供 ROUND 行的算法不应凭空生成 CI。
	if report.Rows[1].RatioCILow != 0 || report.Rows[1].RatioCIHigh != 0 {
		t.Errorf("SHA384 unexpectedly got CI: %+v", report.Rows[1])
	}
}

func TestBootstrapMedianCI(t *testing.T) {
	x := []float64{0.98, 0.99, 1.00, 1.01, 1.02}
	lo, hi, ok := bootstrapMedianCI(x, 500)
	if !ok || lo <= 0 || hi < lo || hi > 1.02 || lo > 1.0 {
		t.Fatalf("bootstrapMedianCI = [%v, %v], ok=%v", lo, hi, ok)
	}
	if _, _, ok := bootstrapMedianCI([]float64{1}, 500); ok {
		t.Error("single sample should not produce a CI")
	}
}

func TestRenderBlockCI(t *testing.T) {
	report := &Report{
		Schema: schemaVersion,
		OpenSSL: &PeerReport{
			Environment: Environment{CPU: "CPU-X", OS: "Linux", OpenSSL: "1.0"},
			Rows: []Row{
				{Algo: "SHA256", OursMBps: 100, PeerMBps: 100, Ratio: 1.0, RatioCILow: 0.998, RatioCIHigh: 1.002},
				{Algo: "SHA512", OursMBps: 98, PeerMBps: 100, Ratio: 0.98, RatioCILow: 0.975, RatioCIHigh: 0.985},
				// 宽 CI 行也必须保留 1 位小数，同一列精度一致。
				{Algo: "MD5", OursMBps: 105, PeerMBps: 100, Ratio: 1.05, RatioCILow: 0.9, RatioCIHigh: 1.2},
			},
		},
	}
	zh := RenderBlock(report, "zh")
	for _, want := range []string{
		"**核心哈希（AVX2 路径，对比 OpenSSL 1.0；CPU-X）**",
		"| SHA-256 | 100 MB/s | 100 MB/s | ≈100.0% | 99.8–100.2 |",
		"| SHA-512 | 98 MB/s | 100 MB/s | 98.0% | 97.5–98.5 |",
		"| MD5 | 105 MB/s | 100 MB/s | ≈105.0% | 90.0–120.0 |",
	} {
		if !strings.Contains(zh, want) {
			t.Errorf("zh CI block missing %q\n%s", want, zh)
		}
	}
	en := RenderBlock(report, "en")
	for _, want := range []string{
		"**Core hashing (AVX2 path vs OpenSSL 1.0; CPU-X)**",
		"| SHA-256 | 100 MB/s | 100 MB/s | ≈100.0% | 99.8–100.2 |",
		"| SHA-512 | 98 MB/s | 100 MB/s | 98.0% | 97.5–98.5 |",
		"| MD5 | 105 MB/s | 100 MB/s | ≈105.0% | 90.0–120.0 |",
	} {
		if !strings.Contains(en, want) {
			t.Errorf("en CI block missing %q\n%s", want, en)
		}
	}
}

func TestParseOpenSSLOutputMissingOpenSSL(t *testing.T) {
	raw := `BENCH go=go1.27.5 os=linux/amd64 avx2+bmi2=true sha_ni=true OPENSSL_ia32cap=""
SUMMARY ours median=100.0 mean=100.0 min=100.0 max=100.0 MB/s
`
	if _, err := parseOpenSSLOutput(raw, Environment{}); err == nil {
		t.Fatal("expected error for missing OpenSSL results")
	}
}

func TestRenderBlock(t *testing.T) {
	shaNI := false
	report := &Report{
		Schema:  schemaVersion,
		Version: "v1.5.0",
		Date:    "2027-01-01",
		OpenSSL: &PeerReport{
			Environment: Environment{CPU: "i5-9300H", LogicalCPUs: 8, SHANI: &shaNI, OS: "Windows", Go: "go1.27.5", OpenSSL: "4.1.1"},
			Rows: []Row{
				{Algo: "SHA256", OursMBps: 430.8, PeerMBps: 454.6, Ratio: 0.9726},
				{Algo: "SHA512", OursMBps: 652.1, PeerMBps: 676.5, Ratio: 0.969},
			},
		},
		OpenHashTab: &PeerReport{
			Environment: Environment{CPU: "i5-9300H", LogicalCPUs: 8, OS: "Windows", Go: "go1.27.5", OpenHashTab: "2a44515"},
			UpperBound: &UpperBound{
				SingleMD5: 771.8, SingleSHA256: 445.4, SingleSHA512: 661.8,
				Threads: 8, ParallelSHA256: 1829.9, ParallelTriple: 866.6,
			},
			Rows: []Row{
				{Key: "single-sha256", LabelZH: "单文件 1 GiB · SHA-256", LabelEN: "Single 1 GiB · SHA-256", OursMBps: 439.5, PeerMBps: 383.3, UpperMBps: 445.4, Ratio: 1.1466},
				{Key: "small-triple-c", LabelZH: "小文件 256 MiB · 三算法 `-c`", LabelEN: "Small 256 MiB · triple `-c`", OursMBps: 568.9, PeerMBps: 600.5, UpperMBps: 866.6, Ratio: 0.9474},
			},
		},
	}
	zh := RenderBlock(report, "zh")
	for _, want := range []string{
		"**核心哈希（AVX2 路径，对比 OpenSSL 4.1.1；i5-9300H）**",
		"| 算法 | file-hasher | OpenSSL 4.1.1 | 相对 | 95% CI |",
		"| SHA-256 | 431 MB/s | 455 MB/s | 97% | — |",
		"| SHA-512 | 652 MB/s | 677 MB/s | 97% | — |",
		"| 单文件 1 GiB · SHA-256 | 445 MB/s | 440 MB/s (99%) | 383 MB/s (86%) | 115% | — |",
		"| 小文件 256 MiB · 三算法 `-c` | 867 MB/s | 569 MB/s (66%) | 601 MB/s (69%) | 95% | — |",
		"测量于 2027-01-01",
		"无 SHA-NI",
		"OpenHashTab 2a44515",
		"上界=同机同实现纯内存极限",
		"多文件取 8 线程；忽略 I/O、调度、清单与启动",
		"95% CI 列为单次运行内逐轮配对 bootstrap 的 95% 置信区间（%）",
		"≈ 表示 95% CI 跨过 100%",
		"比值随 CPU/runner 变化",
	} {
		if !strings.Contains(zh, want) {
			t.Errorf("zh block missing %q\n%s", want, zh)
		}
	}
	en := RenderBlock(report, "en")
	for _, want := range []string{
		"**Core hashing (AVX2 path vs OpenSSL 4.1.1; i5-9300H)**",
		"| Algorithm | file-hasher | OpenSSL 4.1.1 | Relative | 95% CI |",
		"| SHA-256 | 431 MB/s | 455 MB/s | 97% | — |",
		"| Scenario | Upper bound | file-hasher | OpenHashTab | Relative | 95% CI |",
		"| Single 1 GiB · SHA-256 | 445 MB/s | 440 MB/s (99%) | 383 MB/s (86%) | 115% | — |",
		"no SHA-NI",
		"8-thread for multi-file",
		"the 95% CI column is the within-run paired-round bootstrap interval (%)",
		"Ratios vary with CPU/runner",
	} {
		if !strings.Contains(en, want) {
			t.Errorf("en block missing %q\n%s", want, en)
		}
	}
}

func TestMeasurementNoteSharedHost(t *testing.T) {
	shaNI := false
	report := &Report{
		Date: "2027-01-01",
		OpenSSL: &PeerReport{Environment: Environment{
			CPU: "i5-9300H", LogicalCPUs: 8, SHANI: &shaNI, OS: "Windows", Go: "go1.27.5", OpenSSL: "4.1.1",
		}},
		OpenHashTab: &PeerReport{Environment: Environment{
			CPU: "i5-9300H", LogicalCPUs: 8, OS: "Windows", Go: "go1.27.5", OpenHashTab: "2a44515",
		}},
	}
	zh := measurementNote(report, true)
	if strings.Count(zh, "i5-9300H") != 1 || strings.Count(zh, "8 线程") != 1 {
		t.Errorf("shared host fields should appear once:\n%s", zh)
	}
	if strings.Contains(zh, "与硬件无关") {
		t.Errorf("footnote must not claim hardware-independence:\n%s", zh)
	}
	if !strings.Contains(zh, "测量于 2027-01-01；i5-9300H，8 线程，Windows，go1.27.5；核心哈希：无 SHA-NI，OpenSSL 4.1.1；端到端：OpenHashTab 2a44515") {
		t.Errorf("unexpected zh footnote:\n%s", zh)
	}
	en := measurementNote(report, false)
	if strings.Count(en, "i5-9300H") != 1 || strings.Count(en, "8 threads") != 1 {
		t.Errorf("shared host fields should appear once (en):\n%s", en)
	}
	if strings.Contains(en, "hardware-independent;") || strings.Contains(en, "hardware-independent,") {
		t.Errorf("footnote must not claim hardware-independence (en):\n%s", en)
	}
}

func TestMeasurementNoteDifferentHosts(t *testing.T) {
	shaNI := true
	report := &Report{
		Date: "2027-01-01",
		OpenSSL: &PeerReport{Environment: Environment{
			CPU: "EPYC-Linux", LogicalCPUs: 4, SHANI: &shaNI, OS: "Linux (ubuntu-latest)", Go: "go1.27.5", OpenSSL: "3.5.5",
		}},
		OpenHashTab: &PeerReport{Environment: Environment{
			CPU: "Xeon-Windows", LogicalCPUs: 4, OS: "Windows (windows-latest)", Go: "go1.27.5", OpenHashTab: "2a44515",
		}},
	}
	zh := measurementNote(report, true)
	if !strings.Contains(zh, "核心哈希：EPYC-Linux，4 线程，Linux (ubuntu-latest)，支持 SHA-NI（对比强制走 AVX2），go1.27.5，OpenSSL 3.5.5") {
		t.Errorf("expected full core-hashing environment:\n%s", zh)
	}
	if !strings.Contains(zh, "端到端：Xeon-Windows，4 线程，Windows (windows-latest)，go1.27.5，OpenHashTab 2a44515") {
		t.Errorf("expected full end-to-end environment:\n%s", zh)
	}
}

func TestUpperForRow(t *testing.T) {
	ub := UpperBound{SingleMD5: 700, SingleSHA256: 400, SingleSHA512: 600, Threads: 8, ParallelSHA256: 1600, ParallelTriple: 800}
	cases := map[string]float64{
		"single-sha256":  400,
		"single-triple":  400,
		"many-sha256-g":  1600,
		"many-triple-g":  800,
		"small-triple-c": 800,
		"unknown":        0,
	}
	for key, want := range cases {
		if got := upperForRow(key, ub); got != want {
			t.Errorf("upperForRow(%q) = %v, want %v", key, got, want)
		}
	}
	// 三算法单文件上界取最慢单算法（此处 MD5 最慢）。
	ub2 := UpperBound{SingleMD5: 500, SingleSHA256: 700, SingleSHA512: 600}
	if got := upperForRow("single-triple", ub2); got != 500 {
		t.Errorf("upperForRow(single-triple, md5 slowest) = %v, want 500", got)
	}
}

func TestReplaceMarkedBlock(t *testing.T) {
	content := "# title\n\n<!-- bench:start -->\nold\n<!-- bench:end -->\n\n## next\n"
	got, err := replaceMarkedBlock(content, "new\nblock")
	if err != nil {
		t.Fatal(err)
	}
	want := "# title\n\n<!-- bench:start -->\nnew\nblock\n<!-- bench:end -->\n\n## next\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if _, err := replaceMarkedBlock("no markers", "x"); err == nil {
		t.Error("expected error without markers")
	}
}
