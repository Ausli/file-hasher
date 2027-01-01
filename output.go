package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/Ausli/file-hasher/internal/clipboard"
	"github.com/Ausli/file-hasher/internal/flow"
	"github.com/Ausli/file-hasher/internal/format"
	"github.com/Ausli/file-hasher/internal/hashing"
	"github.com/Ausli/file-hasher/internal/platform"
)

// 输出样式统一走 platform.Style（Windows 映射为控制台属性，Unix 映射为 ANSI 转义）。
const (
	styleDefault = platform.StyleDefault
	styleCyan    = platform.StyleCyan
	styleGreen   = platform.StyleGreen
	styleRed     = platform.StyleRed
	styleYellow  = platform.StyleYellow
	styleMatch   = platform.StyleMatch
)

func printLine(style platform.Style, text string) {
	platform.SetColor(style)
	fmt.Println(text)
	platform.SetColor(styleDefault)
}

// pauseAtEnd 在终端窗口里默认停住，等用户按任意键再关闭窗口。
func pauseAtEnd() {
	fmt.Print("\n按任意键退出...")
	platform.WaitForKey()
	fmt.Println()
}

func printFileInfo(name, path string, size int64, modTime time.Time) {
	platform.SetColor(styleCyan)
	fmt.Printf("\n📁 文件信息\n════════════════════════════\n")
	fmt.Printf("名称:   %s\n", name)
	fmt.Printf("路径:   %s\n", path)
	fmt.Printf("大小:   %s\n", format.FileSize(size))
	fmt.Printf("修改:   %s\n", modTime.Format("2006-01-02 15:04:05"))
	fmt.Println()
	platform.SetColor(styleDefault)
}

// printResults 打印各算法结果（与剪贴板一致的算法整行高亮）。
func printResults(rows []flow.Row) {
	platform.SetColor(styleGreen)
	fmt.Println("🔒 哈希值结果")
	platform.SetColor(styleDefault)
	maxWidth := 0
	for _, r := range rows {
		if len(r.Name) > maxWidth {
			maxWidth = len(r.Name)
		}
	}
	maxWidth += 2
	for _, r := range rows {
		value := r.Hex
		if r.Err != nil {
			value = "错误: " + r.Err.Error()
		}
		line := fmt.Sprintf("%-*s: %s", maxWidth, r.Name, value)
		if r.Matched {
			platform.SetColor(styleMatch)
			fmt.Println(line + "  ✅ 与剪贴板一致")
			platform.SetColor(styleDefault)
		} else {
			fmt.Println(line)
		}
	}
}

// printClipboardReport 渲染 flow 返回的结构化剪贴板核对结果。
func printClipboardReport(report flow.ClipboardReport) {
	fmt.Println()
	platform.SetColor(styleCyan)
	fmt.Println("📋 剪贴板对比")
	platform.SetColor(styleDefault)

	if report.ReadErr != nil {
		platform.SetColor(styleYellow)
		fmt.Printf("   剪贴板: %s，未做对比\n", report.ReadErr.Error())
		platform.SetColor(styleDefault)
		return
	}
	if len(report.Candidates) == 0 {
		platform.SetColor(styleYellow)
		fmt.Println("   剪贴板里没有识别到哈希文本（支持 原始十六进制，或 sha256:xxxx 这类“算法:哈希”格式）")
		platform.SetColor(styleDefault)
		return
	}
	for _, res := range report.Results {
		c := res.Candidate
		switch res.Status {
		case clipboard.StatusUnsupported:
			platform.SetColor(styleYellow)
			fmt.Printf("   ⚠️  剪贴板里的 %s: 暂不支持该算法（支持 %s）\n", c.RawAlgo, strings.Join(hashing.Algorithms(), "、"))
			platform.SetColor(styleDefault)
		case clipboard.StatusMatched:
			platform.SetColor(styleGreen)
			if c.Bare && len(c.Algos) > 1 {
				fmt.Printf("   ✅ %s 一致（裸哈希按长度依次匹配）\n", res.MatchedAlgo)
			} else {
				fmt.Printf("   ✅ %s 一致\n", c.Algo)
			}
			platform.SetColor(styleDefault)
		case clipboard.StatusUnavailable:
			platform.SetColor(styleRed)
			fmt.Printf("   ❌ %s 无法对比（该算法计算失败）\n", c.Algo)
			platform.SetColor(styleDefault)
		case clipboard.StatusMismatch:
			platform.SetColor(styleRed)
			if c.Bare && len(c.Algos) > 1 {
				fmt.Printf("   ❌ 裸哈希与同长度候选均不一致（已依次尝试: %s；剪贴板: %s）\n", strings.Join(c.Algos, "、"), c.Hex)
			} else {
				fmt.Printf("   ❌ %s 不一致（剪贴板: %s）\n", c.Algo, c.Hex)
			}
			platform.SetColor(styleDefault)
		}
	}
}

func printDone(elapsed time.Duration) {
	fmt.Println()
	platform.SetColor(styleGreen)
	fmt.Printf("✅ 计算完成 [耗时: %.2fs]\n", elapsed.Seconds())
	platform.SetColor(styleDefault)
}
