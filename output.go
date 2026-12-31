package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Ausli/file-hasher/internal/clipboard"
	"github.com/Ausli/file-hasher/internal/compute"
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

func formatFileSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	idx := int(math.Floor(math.Log(float64(bytes)) / math.Log(1024)))
	if idx >= len(units) {
		idx = len(units) - 1
	}
	return fmt.Sprintf("%.2f %s", float64(bytes)/math.Pow(1024, float64(idx)), units[idx])
}

func printFileInfo(name, path string, size int64, modTime time.Time) {
	platform.SetColor(styleCyan)
	fmt.Printf("\n📁 文件信息\n════════════════════════════\n")
	fmt.Printf("名称:   %s\n", name)
	fmt.Printf("路径:   %s\n", path)
	fmt.Printf("大小:   %s\n", formatFileSize(size))
	fmt.Printf("修改:   %s\n", modTime.Format("2006-01-02 15:04:05"))
	fmt.Println()
	platform.SetColor(styleDefault)
}

// printResults 打印各算法结果（与剪贴板一致的算法整行高亮）。
func printResults(results []compute.Result, matched map[string]bool) {
	platform.SetColor(styleGreen)
	fmt.Println("🔒 哈希值结果")
	platform.SetColor(styleDefault)
	maxWidth := 0
	for _, r := range results {
		if len(r.Name) > maxWidth {
			maxWidth = len(r.Name)
		}
	}
	maxWidth += 2
	for _, r := range results {
		value := r.Hex
		if r.Err != nil {
			value = "错误: " + r.Err.Error()
		}
		line := fmt.Sprintf("%-*s: %s", maxWidth, r.Name, value)
		if matched[r.Name] {
			platform.SetColor(styleMatch)
			fmt.Println(line + "  ✅ 与剪贴板一致")
			platform.SetColor(styleDefault)
		} else {
			fmt.Println(line)
		}
	}
}

func printClipboardReport(status string, cands []clipboard.Candidate, computed map[string]string) {
	fmt.Println()
	platform.SetColor(styleCyan)
	fmt.Println("📋 剪贴板对比")
	platform.SetColor(styleDefault)

	if status != "" {
		platform.SetColor(styleYellow)
		fmt.Printf("   %s\n", status)
		platform.SetColor(styleDefault)
		return
	}
	for _, c := range cands {
		if c.Algo == "" {
			platform.SetColor(styleYellow)
			fmt.Printf("   ⚠️  剪贴板里的 %s: 暂不支持该算法（支持 %s）\n", c.RawAlgo, strings.Join(hashing.Algorithms(), "、"))
			platform.SetColor(styleDefault)
			continue
		}
		if c.Bare && len(c.Algos) > 1 {
			matched := ""
			for _, a := range c.Algos {
				if actual := computed[a]; actual != "" && strings.EqualFold(actual, c.Hex) {
					matched = a
					break
				}
			}
			if matched != "" {
				platform.SetColor(styleGreen)
				fmt.Printf("   ✅ %s 一致（裸哈希按长度依次匹配）\n", matched)
				platform.SetColor(styleDefault)
			} else {
				platform.SetColor(styleRed)
				fmt.Printf("   ❌ 裸哈希与同长度候选均不一致（已依次尝试: %s；剪贴板: %s）\n", strings.Join(c.Algos, "、"), c.Hex)
				platform.SetColor(styleDefault)
			}
			continue
		}
		actual := computed[c.Algo]
		if actual == "" {
			platform.SetColor(styleRed)
			fmt.Printf("   ❌ %s 无法对比（该算法计算失败）\n", c.Algo)
			platform.SetColor(styleDefault)
			continue
		}
		if strings.EqualFold(actual, c.Hex) {
			platform.SetColor(styleGreen)
			fmt.Printf("   ✅ %s 一致\n", c.Algo)
			platform.SetColor(styleDefault)
		} else {
			platform.SetColor(styleRed)
			fmt.Printf("   ❌ %s 不一致（剪贴板: %s）\n", c.Algo, c.Hex)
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
