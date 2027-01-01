package flow

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ausli/file-hasher/internal/clipboard"
)

const (
	md5Hello      = "6F5902AC237024BDD0C176CB93063DC4"
	sha1Hello     = "22596363B3DE40B06F981FB85D82312E8C0ED511"
	sha256Hello   = "A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447"
	sha3_256Hello = "A8009A7A528D87778C356DA3A55D964719E818666A04E4F960C9E2439E35F138"
	blake3Hello   = "DC5A4EDB8240B018124052C330270696F96771A63B45250A5C17D3000E823355"
)

const helloText = "hello world\n"

func writeHello(t *testing.T) (path string, size int64) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte(helloText), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, int64(len(helloText))
}

func TestRunInitialOnly(t *testing.T) {
	path, size := writeHello(t)
	var rounds []Round
	out, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5", "SHA256"},
		ChunkSize:  4 << 20,
		OnRound:    func(r Round) { rounds = append(rounds, r) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 1 || !rounds[0].Initial || strings.Join(rounds[0].Algorithms, ",") != "MD5,SHA256" {
		t.Fatalf("rounds = %+v", rounds)
	}
	if len(out.Results) != 2 || out.Computed["MD5"] != md5Hello || out.Computed["SHA256"] != sha256Hello {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	if len(out.Attempted) != 2 || !out.Attempted["MD5"] || !out.Attempted["SHA256"] {
		t.Fatalf("attempted = %+v", out.Attempted)
	}
	if !out.Clipboard.Disabled || out.Clipboard.Checked || len(out.Clipboard.Matched) != 0 || len(out.Clipboard.Candidates) != 0 {
		t.Fatalf("unexpected clipboard data: %+v", out.Clipboard)
	}
}

func TestRunExplicitClipboardCandidate(t *testing.T) {
	path, size := writeHello(t)
	var rounds []Round
	out, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5", "SHA256"},
		ChunkSize:  4 << 20,
		ReadClipboard: func() (string, error) {
			return "sha1:" + strings.ToLower(sha1Hello), nil
		},
		OnRound: func(r Round) { rounds = append(rounds, r) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 2 {
		t.Fatalf("expected 2 rounds, got %+v", rounds)
	}
	r := rounds[1]
	if r.Initial || r.Index != 1 || r.Total != 1 || strings.Join(r.Algorithms, ",") != "SHA1" ||
		strings.Join(r.Explicit, ",") != "SHA1" || len(r.Bare) != 0 {
		t.Fatalf("supplementary round = %+v", r)
	}
	if out.Computed["SHA1"] != sha1Hello || !out.Clipboard.Matched["SHA1"] || len(out.Results) != 3 {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	if !out.Clipboard.Checked || out.Clipboard.ReadErr != nil || len(out.Clipboard.Results) != 1 ||
		out.Clipboard.Results[0].Status != clipboard.StatusMatched || out.Clipboard.Results[0].MatchedAlgo != "SHA1" {
		t.Fatalf("unexpected clipboard report: %+v", out.Clipboard)
	}
}

func TestRunBareMatchStopsEarly(t *testing.T) {
	path, size := writeHello(t)
	var rounds []Round
	out, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5", "SHA256", "SHA512"},
		ChunkSize:  4 << 20,
		ReadClipboard: func() (string, error) {
			return strings.ToLower(sha3_256Hello), nil
		},
		OnRound: func(r Round) { rounds = append(rounds, r) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 2 {
		t.Fatalf("expected initial + 1 bare round, got %+v", rounds)
	}
	r := rounds[1]
	if r.Index != 1 || r.Total != 2 || strings.Join(r.Bare, ",") != "SHA3-256" || strings.Join(r.Algorithms, ",") != "SHA3-256" {
		t.Fatalf("bare round = %+v", r)
	}
	if out.Computed["SHA3-256"] != sha3_256Hello || !out.Clipboard.Matched["SHA3-256"] || out.Clipboard.Matched["BLAKE3"] {
		t.Fatalf("unexpected matched: %+v", out.Clipboard.Matched)
	}
	if out.Attempted["BLAKE3"] || out.Computed["BLAKE3"] != "" {
		t.Fatalf("BLAKE3 should not be attempted after SHA3-256 match: %+v", out.Attempted)
	}
}

func TestRunBareMismatchExhaustsCandidates(t *testing.T) {
	path, size := writeHello(t)
	var rounds []Round
	out, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5", "SHA256", "SHA512"},
		ChunkSize:  4 << 20,
		ReadClipboard: func() (string, error) {
			return strings.Repeat("0", 64), nil
		},
		OnRound: func(r Round) { rounds = append(rounds, r) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rounds) != 3 {
		t.Fatalf("expected initial + 2 bare rounds, got %+v", rounds)
	}
	if strings.Join(rounds[1].Bare, ",") != "SHA3-256" || strings.Join(rounds[2].Bare, ",") != "BLAKE3" ||
		rounds[2].Index != 2 || rounds[2].Total != 2 {
		t.Fatalf("bare rounds = %+v", rounds[1:])
	}
	if len(out.Clipboard.Matched) != 0 {
		t.Fatalf("matched = %+v, want none", out.Clipboard.Matched)
	}
	for _, a := range []string{"SHA256", "SHA3-256", "BLAKE3"} {
		if !out.Attempted[a] {
			t.Fatalf("algorithm %s should be attempted: %+v", a, out.Attempted)
		}
	}
	if len(out.Clipboard.Results) != 1 || out.Clipboard.Results[0].Status != clipboard.StatusMismatch {
		t.Fatalf("unexpected clipboard results: %+v", out.Clipboard.Results)
	}
}

// TestRunWaitsForClipboardAfterInitialRound 验证首轮计算先完成，随后等待并发中的
// 剪贴板读取结果并继续执行补算轮。
func TestRunWaitsForClipboardAfterInitialRound(t *testing.T) {
	path, size := writeHello(t)
	readStarted := make(chan struct{})
	release := make(chan struct{})
	type runResult struct {
		out Outcome
		err error
	}
	done := make(chan runResult, 1)
	go func() {
		out, err := Run(Options{
			Path:       path,
			FileSize:   size,
			Algorithms: []string{"MD5"},
			ChunkSize:  4 << 20,
			ReadClipboard: func() (string, error) {
				close(readStarted)
				<-release
				return "sha1:" + strings.ToLower(sha1Hello), nil
			},
		})
		done <- runResult{out, err}
	}()
	select {
	case <-readStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("ReadClipboard was not started")
	}
	select {
	case r := <-done:
		t.Fatalf("Run returned before clipboard read finished: %+v", r)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.out.Computed["MD5"] != md5Hello || !r.out.Clipboard.Checked || !r.out.Clipboard.Matched["SHA1"] {
			t.Fatalf("unexpected outcome: %+v", r.out)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not finish after clipboard released")
	}
}

// TestRunInitialErrorDoesNotWaitForClipboard 验证首轮计算失败时立即返回，
// 不等待仍在阻塞中的剪贴板读取。
func TestRunInitialErrorDoesNotWaitForClipboard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.bin")
	readStarted := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	type runResult struct {
		out Outcome
		err error
	}
	done := make(chan runResult, 1)
	go func() {
		out, err := Run(Options{
			Path:       path,
			FileSize:   -1,
			Algorithms: []string{"MD5"},
			ChunkSize:  4 << 20,
			ReadClipboard: func() (string, error) {
				close(readStarted)
				<-release
				return "sha1:" + strings.ToLower(sha1Hello), nil
			},
		})
		done <- runResult{out, err}
	}()
	select {
	case <-readStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("ReadClipboard was not started")
	}
	select {
	case r := <-done:
		if r.err == nil {
			t.Fatal("expected error for missing file")
		}
		if len(r.out.Results) != 0 || len(r.out.Computed) != 0 || len(r.out.Clipboard.Matched) != 0 {
			t.Fatalf("unexpected outcome on error: %+v", r.out)
		}
		if r.out.Clipboard.Checked {
			t.Fatalf("clipboard should not be marked checked: %+v", r.out.Clipboard)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run blocked waiting for clipboard after initial round error")
	}
	unblock()
}

func TestRunSupplementaryErrorKeepsPriorResults(t *testing.T) {
	path, size := writeHello(t)
	out, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5", "SHA256"},
		ChunkSize:  4 << 20,
		ReadClipboard: func() (string, error) {
			return "sha1:" + sha1Hello, nil
		},
		OnRound: func(r Round) {
			if !r.Initial {
				// 补算轮开始前删掉文件，让补算轮读取失败。
				if rmErr := os.Remove(path); rmErr != nil {
					t.Fatal(rmErr)
				}
			}
		},
	})
	if err == nil {
		t.Fatal("expected error for supplementary round")
	}
	if len(out.Results) != 2 || out.Computed["MD5"] != md5Hello || out.Computed["SHA256"] != sha256Hello {
		t.Fatalf("prior results should be preserved: %+v", out)
	}
	if out.Attempted["SHA1"] != true {
		t.Fatalf("failed round algorithm should be marked attempted: %+v", out.Attempted)
	}
	if len(out.Failed) != 1 || out.Failed[0] != "SHA1" {
		t.Fatalf("failed round algorithms = %v, want [SHA1]", out.Failed)
	}
	if len(out.Clipboard.Results) != 1 || out.Clipboard.Results[0].Status != clipboard.StatusUnavailable {
		t.Fatalf("unexpected clipboard report on error: %+v", out.Clipboard)
	}
}

func TestRunProgressResetsPerRound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(path, make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	var perRound [][]int64
	var cur []int64
	_, err := Run(Options{
		Path:       path,
		FileSize:   1024,
		Algorithms: []string{"MD5", "SHA256"},
		ChunkSize:  256,
		ReadClipboard: func() (string, error) {
			return "sha1:" + sha1Hello, nil
		},
		OnRound: func(r Round) {
			if r.Initial {
				cur = nil
			} else {
				perRound = append(perRound, cur)
				cur = nil
			}
		},
		OnProgress: func(done int64) { cur = append(cur, done) },
	})
	if err != nil {
		t.Fatal(err)
	}
	perRound = append(perRound, cur)
	if len(perRound) != 2 {
		t.Fatalf("expected progress for 2 rounds, got %v", perRound)
	}
	want := []int64{256, 512, 768, 1024}
	for i, got := range perRound {
		if len(got) != len(want) {
			t.Fatalf("round %d progress = %v, want %v", i, got, want)
		}
		for j := range want {
			if got[j] != want[j] {
				t.Fatalf("round %d progress = %v, want %v", i, got, want)
			}
		}
	}
}

// TestOutcomeRows 验证展示行带上匹配标记与顺序。
func TestOutcomeRows(t *testing.T) {
	path, size := writeHello(t)
	out, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5", "SHA256"},
		ChunkSize:  4 << 20,
		ReadClipboard: func() (string, error) {
			return "md5:" + strings.ToLower(md5Hello), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := out.Rows()
	if len(rows) != 2 || rows[0].Name != "MD5" || rows[0].Hex != md5Hello || !rows[0].Matched {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[1].Name != "SHA256" || rows[1].Hex != sha256Hello || rows[1].Matched {
		t.Fatalf("rows = %+v", rows)
	}
}
