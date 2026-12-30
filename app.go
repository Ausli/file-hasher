package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Ausli/file-hasher/internal/clipboard"
	"github.com/Ausli/file-hasher/internal/platform"
)

// doWork 是主流程：校验文件 → 读剪贴板并解析/补算算法 → 计算哈希 → 输出结果与对比报告。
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

	// 先读剪贴板：里面的哈希文本会在算完后比对；若出现了某个算法（比如 sha256:xxxx）
	// 而默认/指定的算法列表里没有它，就自动补上一起算，保证能比出结果。
	var clipCands []clipboard.Candidate
	clipStatus := ""
	if !opts.noClipboard {
		text, cerr := platform.ReadClipboardText()
		if cerr != nil {
			clipStatus = fmt.Sprintf("剪贴板: %s，未做对比", cerr.Error())
		} else {
			clipCands = clipboard.Parse(text)
			if len(clipCands) == 0 {
				clipStatus = "剪贴板里没有识别到哈希文本（支持 原始十六进制，或 sha256:xxxx 这类“算法:哈希”格式）"
			} else {
				for _, c := range clipCands {
					if c.Algo != "" && !slices.Contains(opts.algorithms, c.Algo) {
						opts.algorithms = append(opts.algorithms, c.Algo)
					}
				}
			}
		}
	}

	printFileInfo(info.Name(), absPath, info.Size(), info.ModTime())

	// 执行哈希计算
	printLine(styleCyan, fmt.Sprintf("🔍 开始计算哈希值（%s）...\n", strings.Join(opts.algorithms, "、")))
	results, readErr := computeHashes(absPath, info.Size(), opts.algorithms, opts.chunkBytes, newStateFactory())
	if readErr != nil {
		printLine(styleRed, fmt.Sprintf("\n[错误] 读取文件失败: %s", readErr.Error()))
		return 1
	}

	// 汇总计算结果，并找出与剪贴板一致的算法
	computed := make(map[string]string, len(results))
	for _, r := range results {
		if r.err == nil {
			computed[r.name] = strings.ToUpper(r.hex)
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
