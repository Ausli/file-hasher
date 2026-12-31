package main

import (
	"strings"
	"testing"
)

func TestRenderProgress(t *testing.T) {
	got := renderProgress("计算 MD5、SHA256", 0, 100)
	if !strings.Contains(got, "[------------------------]") || !strings.Contains(got, "  0%") {
		t.Fatalf("0%%: %q", got)
	}
	got = renderProgress("计算", 50, 100)
	if !strings.Contains(got, "[############------------]") || !strings.Contains(got, " 50%") || !strings.Contains(got, "50 B/100 B") {
		t.Fatalf("50%%: %q", got)
	}
	got = renderProgress("计算", 200, 100)
	if !strings.Contains(got, "[########################]") || !strings.Contains(got, "100%") {
		t.Fatalf("clamp: %q", got)
	}
	if got := renderProgress("计算", 0, 0); !strings.Contains(got, "计算") {
		t.Fatalf("total=0: %q", got)
	}
}

func TestDisplayWidth(t *testing.T) {
	if w := displayWidth("abc"); w != 3 {
		t.Fatalf("displayWidth(abc) = %d, want 3", w)
	}
	if w := displayWidth("计算 SHA256"); w != 11 {
		t.Fatalf("displayWidth(计算 SHA256) = %d, want 11", w)
	}
}

// TestProgressBarWritesAndClears 验证进度条原地刷新与 Finish 清除整行（不依赖真实控制台）。
func TestProgressBarWritesAndClears(t *testing.T) {
	out := captureStdout(t, func() {
		p := &progressBar{label: "计算哈希", total: 100, enabled: true}
		p.Update(50)
		p.Update(100)
		p.Finish()
	})
	if !strings.Contains(out, "\r   计算哈希 [") {
		t.Fatalf("missing progress line: %q", out)
	}
	if !strings.Contains(out, " 50%") || !strings.Contains(out, "100%") {
		t.Fatalf("missing percentages: %q", out)
	}
	if !strings.HasSuffix(out, "\r") {
		t.Fatalf("progress line not cleared: %q", out)
	}
}

// TestProgressBarDisabledWritesNothing 验证非控制台下不输出任何进度字符。
func TestProgressBarDisabledWritesNothing(t *testing.T) {
	out := captureStdout(t, func() {
		p := &progressBar{label: "计算哈希", total: 100}
		p.Update(50)
		p.Update(100)
		p.Finish()
	})
	if out != "" {
		t.Fatalf("disabled progress bar wrote %q", out)
	}
}
