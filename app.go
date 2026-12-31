package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ausli/file-hasher/internal/clipboard"
	"github.com/Ausli/file-hasher/internal/compute"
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

// doWork 是主流程：校验文件 → 启动剪贴板读取（与计算并发）→ 计算哈希 →
// 剪贴板里带前缀的缺失算法直接补算，裸十六进制按常见度依次匹配（命中即停）→ 输出结果与对比报告。
func doWork(opts *options, start time.Time) int {
	info, err := os.Stat(opts.file)
	if err != nil || info.IsDir() {
		printLine(styleRed, fmt.Sprintf("\n[错误] 文件路径不存在或不是文件: %s", opts.file))
		return 1
	}
	absPath, err := filepath.Abs(opts.file)
	if err != nil {
		absPath = opts.file
	}

	// 剪贴板读取/解析与哈希计算并发：Windows 上可能有打开剪贴板重试，Unix 上可能要 fork
	// pbpaste / wl-paste / xclip，这些延迟通常可以完全被计算时间遮住。
	var clipCh chan clipboardResult
	if !opts.noClipboard {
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
	printLine(styleCyan, fmt.Sprintf("🔍 开始计算哈希值（%s）...\n", strings.Join(opts.algorithms, "、")))
	factory := newStateFactory()
	bar := newProgressBar("计算哈希", info.Size())
	results, readErr := compute.File(compute.Options{
		Path:       absPath,
		FileSize:   info.Size(),
		Algorithms: opts.algorithms,
		ChunkSize:  opts.chunkBytes,
		NewState:   factory,
		Progress:   bar.Update,
	})
	bar.Finish()
	if readErr != nil {
		printLine(styleRed, fmt.Sprintf("\n[错误] 读取文件失败: %s", readErr.Error()))
		return 1
	}

	// 获取剪贴板结果
	var clipCands []clipboard.Candidate
	clipStatus := ""
	if !opts.noClipboard {
		cr := <-clipCh
		if cr.err != nil {
			clipStatus = fmt.Sprintf("剪贴板: %s，未做对比", cr.err.Error())
		} else {
			clipCands = cr.cands
			if len(clipCands) == 0 {
				clipStatus = "剪贴板里没有识别到哈希文本（支持 原始十六进制，或 sha256:xxxx 这类“算法:哈希”格式）"
			}
		}
	}

	// 汇总主计算结果
	computed := make(map[string]string, len(results))
	for _, r := range results {
		if r.Err == nil {
			computed[r.Name] = strings.ToUpper(r.Hex)
		}
	}
	attempted := make(map[string]bool, len(opts.algorithms))
	for _, a := range opts.algorithms {
		attempted[a] = true
	}

	// 剪贴板比对需要的算法：带前缀的直接补算；裸十六进制按常见度依次匹配（每轮推进一个候选算法，
	// 命中即停）。同一轮的多个算法仍走一次读盘并行计算，避免多轮重读大文件。
	matcher := clipboard.NewMatcher(clipCands, computed, attempted)
	for {
		step := matcher.Next()
		if step.Empty() {
			break
		}
		if len(step.Explicit) > 0 {
			printLine(styleCyan, fmt.Sprintf("📋 剪贴板含未预置的算法（%s），补充计算中...\n", strings.Join(step.Explicit, "、")))
		}
		if len(step.Bare) > 0 {
			printLine(styleCyan, fmt.Sprintf("🔎 剪贴板裸哈希按长度依次匹配（第 %d/%d 轮）：%s，计算中...\n", step.Round, step.Total, strings.Join(step.Bare, "、")))
		}
		label := "补算 " + strings.Join(step.Algorithms, "、")
		if len(step.Bare) > 0 && len(step.Explicit) == 0 {
			label = "依次匹配 " + strings.Join(step.Bare, "、")
		}
		bar := newProgressBar(label, info.Size())
		extra, extraErr := compute.File(compute.Options{
			Path:       absPath,
			FileSize:   info.Size(),
			Algorithms: step.Algorithms,
			ChunkSize:  opts.chunkBytes,
			NewState:   factory,
			Progress:   bar.Update,
		})
		bar.Finish()
		if extraErr != nil {
			printLine(styleRed, fmt.Sprintf("\n[错误] 读取文件失败: %s", extraErr.Error()))
			return 1
		}
		results = append(results, extra...)
		for _, r := range extra {
			if r.Err == nil {
				computed[r.Name] = strings.ToUpper(r.Hex)
			}
		}
		for _, a := range step.Algorithms {
			attempted[a] = true
		}
	}

	matched := clipboard.Match(clipCands, computed)

	printResults(results, matched)

	// 剪贴板对比小结
	if !opts.noClipboard {
		printClipboardReport(clipStatus, clipCands, computed)
	}

	printDone(time.Since(start))
	return 0
}
