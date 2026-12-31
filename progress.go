package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/Ausli/file-hasher/internal/format"
	"github.com/Ausli/file-hasher/internal/platform"
)

// progressBar 是命令行进度条：只在真实控制台下绘制（输出重定向到管道/文件时不输出任何进度字符，
// 避免污染脚本与测试输出）。用 \r 原地刷新，完成后清除整行。
type progressBar struct {
	label   string
	total   int64
	enabled bool
	last    time.Time
	width   int // 上次绘制的显示列宽
}

func newProgressBar(label string, total int64) *progressBar {
	return &progressBar{
		label:   label,
		total:   total,
		enabled: platform.StdoutIsConsole() && total > 0,
	}
}

// Update 实现 compute.Options.Progress：按 80ms 节流刷新（完成时总是绘制）。
func (p *progressBar) Update(done int64) {
	if !p.enabled {
		return
	}
	now := time.Now()
	if !p.last.IsZero() && now.Sub(p.last) < 80*time.Millisecond && done < p.total {
		return
	}
	p.last = now
	text := renderProgress(p.label, done, p.total)
	w := displayWidth(text)
	if w < p.width {
		text += strings.Repeat(" ", p.width-w)
	} else {
		p.width = w
	}
	fmt.Print("\r" + text)
}

// Finish 清除进度行，让后续正常输出从行首开始。
func (p *progressBar) Finish() {
	if !p.enabled || p.width == 0 {
		return
	}
	fmt.Print("\r" + strings.Repeat(" ", p.width) + "\r")
	p.width = 0
}

// renderProgress 渲染一行进度文本：标签 + 24 格进度条 + 百分比 + 已读/总大小。
func renderProgress(label string, done, total int64) string {
	if total <= 0 {
		return fmt.Sprintf("   %s …", label)
	}
	if done < 0 {
		done = 0
	}
	if done > total {
		done = total
	}
	const barWidth = 24
	filled := int(done * barWidth / total)
	bar := strings.Repeat("#", filled) + strings.Repeat("-", barWidth-filled)
	return fmt.Sprintf("   %s [%s] %3d%% %s/%s", label, bar, done*100/total, format.FileSize(done), format.FileSize(total))
}

// displayWidth 估算字符串在等宽终端里的显示列宽：ASCII 算 1 列，CJK/全角字符算 2 列。
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if isWideRune(r) {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func isWideRune(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115f,
		r == 0x2329 || r == 0x232a,
		r >= 0x2e80 && r <= 0xa4cf && r != 0x303f,
		r >= 0xac00 && r <= 0xd7a3,
		r >= 0xf900 && r <= 0xfaff,
		r >= 0xfe30 && r <= 0xfe6f,
		r >= 0xff00 && r <= 0xff60,
		r >= 0xffe0 && r <= 0xffe6:
		return true
	}
	return false
}
