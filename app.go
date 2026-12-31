package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ausli/file-hasher/internal/clipboard"
	"github.com/Ausli/file-hasher/internal/flow"
	"github.com/Ausli/file-hasher/internal/hashing"
	"github.com/Ausli/file-hasher/internal/platform"
)

// newStateFactory 返回创建哈希状态的工厂：默认走 hashing.NewState（翻译版 AVX2 汇编 +
// Go 标准库）；HASH_DEBUG=1 时在 stderr 打印当前 CPU 实际可用的引擎。
func newStateFactory() func(string) (hashing.State, error) {
	if strings.TrimSpace(os.Getenv("HASH_DEBUG")) != "" {
		if hashing.NativeAvailable() {
			fmt.Fprintf(os.Stderr, "[engine] Go 标准库 + AVX2 %s 汇编\n", strings.Join(hashing.NativeAlgorithms(), "/"))
		} else {
			fmt.Fprintln(os.Stderr, "[engine] Go 标准库")
		}
	}
	return hashing.NewState
}

// clipboardResult 是后台剪贴板读取/解析 goroutine 的结果。
type clipboardResult struct {
	cands []clipboard.Candidate
	err   error
}

// readClipboardText 读取剪贴板文本；测试可替换以注入固定内容。
var readClipboardText = platform.ReadClipboardText

// doWork 是主流程：校验文件 → 启动剪贴板读取（与计算并发）→ 通过共享 flow 执行
// 主计算与剪贴板补算/裸哈希依次匹配 → 输出结果与对比报告。
func doWork(opts *options, start time.Time) int {
	info, err := os.Stat(opts.File)
	if err != nil || info.IsDir() {
		printLine(styleRed, fmt.Sprintf("\n[错误] 文件路径不存在或不是文件: %s", opts.File))
		return 1
	}
	absPath, err := filepath.Abs(opts.File)
	if err != nil {
		absPath = opts.File
	}

	// 剪贴板读取/解析与哈希计算并发：Windows 上可能有打开剪贴板重试，Unix 上可能要 fork
	// pbpaste / wl-paste / xclip，这些延迟通常可以完全被计算时间遮住。
	var clipCh chan clipboardResult
	if !opts.NoClipboard {
		clipCh = make(chan clipboardResult, 1)
		go func() {
			text, cerr := readClipboardText()
			if cerr != nil {
				clipCh <- clipboardResult{err: cerr}
				return
			}
			clipCh <- clipboardResult{cands: clipboard.Parse(text)}
		}()
	}

	printFileInfo(info.Name(), absPath, info.Size(), info.ModTime())

	// 执行哈希计算（先用请求/默认的算法列表，不等剪贴板）
	printLine(styleCyan, fmt.Sprintf("🔍 开始计算哈希值（%s）...\n", strings.Join(opts.Algorithms, "、")))
	factory := newStateFactory()

	var (
		bar        *progressBar
		clipStatus string
	)
	finishBar := func() {
		if bar != nil {
			bar.Finish()
			bar = nil
		}
	}

	// candidates 在首轮计算结束后由 flow 调用：先清掉进度行，再等待并发的剪贴板结果。
	var candidates func() []clipboard.Candidate
	if !opts.NoClipboard {
		candidates = func() []clipboard.Candidate {
			finishBar()
			cr := <-clipCh
			if cr.err != nil {
				clipStatus = fmt.Sprintf("剪贴板: %s，未做对比", cr.err.Error())
				return nil
			}
			if len(cr.cands) == 0 {
				clipStatus = "剪贴板里没有识别到哈希文本（支持 原始十六进制，或 sha256:xxxx 这类“算法:哈希”格式）"
				return nil
			}
			return cr.cands
		}
	}

	outcome, err := flow.Run(flow.Options{
		Path:       absPath,
		FileSize:   info.Size(),
		Algorithms: opts.Algorithms,
		ChunkSize:  opts.ChunkBytes,
		NewState:   factory,
		Candidates: candidates,
		OnRound: func(r flow.Round) {
			finishBar()
			if r.Initial {
				bar = newProgressBar("计算哈希", info.Size())
				return
			}
			if len(r.Explicit) > 0 {
				printLine(styleCyan, fmt.Sprintf("📋 剪贴板含未预置的算法（%s），补充计算中...\n", strings.Join(r.Explicit, "、")))
			}
			if len(r.Bare) > 0 {
				printLine(styleCyan, fmt.Sprintf("🔎 剪贴板裸哈希按长度依次匹配（第 %d/%d 轮）：%s，计算中...\n", r.Index, r.Total, strings.Join(r.Bare, "、")))
			}
			label := "补算 " + strings.Join(r.Algorithms, "、")
			if len(r.Bare) > 0 && len(r.Explicit) == 0 {
				label = "依次匹配 " + strings.Join(r.Bare, "、")
			}
			bar = newProgressBar(label, info.Size())
		},
		OnProgress: func(done int64) {
			if bar != nil {
				bar.Update(done)
			}
		},
	})
	finishBar()
	if err != nil {
		printLine(styleRed, fmt.Sprintf("\n[错误] 读取文件失败: %s", err.Error()))
		return 1
	}

	printResults(outcome.Results, outcome.Matched)

	// 剪贴板对比小结
	if !opts.NoClipboard {
		printClipboardReport(clipStatus, outcome.Candidates, outcome.Computed)
	}

	printDone(time.Since(start))
	return 0
}
