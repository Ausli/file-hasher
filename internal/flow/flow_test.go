package flow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	if len(out.Matched) != 0 || len(out.Candidates) != 0 {
		t.Fatalf("unexpected clipboard data: %+v", out)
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
		Candidates: func() []clipboard.Candidate {
			return clipboard.Parse("sha1:" + strings.ToLower(sha1Hello))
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
	if out.Computed["SHA1"] != sha1Hello || !out.Matched["SHA1"] || len(out.Results) != 3 {
		t.Fatalf("unexpected outcome: %+v", out)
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
		Candidates: func() []clipboard.Candidate {
			return clipboard.Parse(strings.ToLower(sha3_256Hello))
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
	if out.Computed["SHA3-256"] != sha3_256Hello || !out.Matched["SHA3-256"] || out.Matched["BLAKE3"] {
		t.Fatalf("unexpected matched: %+v", out.Matched)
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
		Candidates: func() []clipboard.Candidate {
			return clipboard.Parse(strings.Repeat("0", 64))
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
	if len(out.Matched) != 0 {
		t.Fatalf("matched = %+v, want none", out.Matched)
	}
	for _, a := range []string{"SHA256", "SHA3-256", "BLAKE3"} {
		if !out.Attempted[a] {
			t.Fatalf("algorithm %s should be attempted: %+v", a, out.Attempted)
		}
	}
}

func TestRunCandidatesWaitsForInitialRound(t *testing.T) {
	path, size := writeHello(t)
	initialDone := false
	called := false
	_, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5"},
		ChunkSize:  4 << 20,
		Candidates: func() []clipboard.Candidate {
			called = true
			if !initialDone {
				t.Error("Candidates called before initial round finished")
			}
			return nil
		},
		OnRound: func(r Round) {
			if r.Initial {
				initialDone = true
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("Candidates was not called")
	}
}

func TestRunInitialErrorSkipsCandidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.bin")
	called := false
	out, err := Run(Options{
		Path:       path,
		FileSize:   -1,
		Algorithms: []string{"MD5"},
		ChunkSize:  4 << 20,
		Candidates: func() []clipboard.Candidate {
			called = true
			return nil
		},
	})
	if err == nil {
		t.Fatal("expected error for missing file")
	}
	if called {
		t.Fatal("Candidates should not be called when initial round fails")
	}
	if len(out.Results) != 0 || len(out.Computed) != 0 || len(out.Matched) != 0 {
		t.Fatalf("unexpected outcome on error: %+v", out)
	}
}

func TestRunSupplementaryErrorKeepsPriorResults(t *testing.T) {
	path, size := writeHello(t)
	out, err := Run(Options{
		Path:       path,
		FileSize:   size,
		Algorithms: []string{"MD5", "SHA256"},
		ChunkSize:  4 << 20,
		Candidates: func() []clipboard.Candidate {
			// 首轮结束后删掉文件，让补算轮读取失败；同时提供可匹配主计算结果的候选。
			if rmErr := os.Remove(path); rmErr != nil {
				t.Fatal(rmErr)
			}
			return clipboard.Parse("sha1:" + sha1Hello)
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
		Candidates: func() []clipboard.Candidate {
			return clipboard.Parse("sha1:" + sha1Hello)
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
