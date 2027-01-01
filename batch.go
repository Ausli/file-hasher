package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Ausli/file-hasher/internal/checksum"
	"github.com/Ausli/file-hasher/internal/format"
	"github.com/Ausli/file-hasher/internal/platform"
)

func printIndented(style platform.Style, format string, args ...any) {
	platform.SetColor(style)
	fmt.Printf(format, args...)
	platform.SetColor(styleDefault)
}

// doGenerate 执行 -g 生成校验文件模式：每个文件只读一次并计算全部请求算法，
// 按文件顺序、每个文件内按 -a 顺序写出清单行（长度可推断的算法用 GNU 格式，其余用标签格式）。
// 未指定 -o 时只向标准输出写清单行（不加标题/颜色/暂停），便于重定向或管道使用。
func doGenerate(opts *options, start time.Time) int {
	res, err := checksum.Generate(checksum.GenerateOptions{
		Inputs:     opts.Files,
		OutputPath: opts.Output,
		Algorithms: opts.Algorithms,
		ChunkBytes: opts.ChunkBytes,
		Jobs:       opts.Jobs,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[错误] %s\n", err.Error())
		return 1
	}
	if len(res.Failures) > 0 {
		for _, f := range res.Failures {
			fmt.Fprintf(os.Stderr, "❌ %s: %s\n", f.Path, f.Err.Error())
		}
		fmt.Fprintf(os.Stderr, "生成校验文件失败：%d 个文件无法读取或格式化，未写入输出\n", len(res.Failures))
		return 1
	}

	var b strings.Builder
	for _, f := range res.Files {
		for _, h := range f.Hashes {
			b.WriteString(h.Line)
			b.WriteByte('\n')
		}
	}
	content := b.String()

	if opts.Output == "" {
		fmt.Fprint(os.Stdout, content)
		return 0
	}
	if err := os.WriteFile(opts.Output, []byte(content), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "[错误] 写入校验文件失败: %s: %s\n", opts.Output, err.Error())
		return 1
	}
	fmt.Println()
	printLine(styleGreen, fmt.Sprintf("✅ 已生成校验文件: %s", opts.Output))
	platform.SetColor(styleDefault)
	fmt.Printf("   算法: %s · 文件数: %d · 合计: %s · 耗时: %.3fs\n",
		strings.Join(opts.Algorithms, "、"), len(res.Files), format.FileSize(res.TotalBytes), time.Since(start).Seconds())
	return 0
}

// doVerify 执行 -c 校验模式：逐条核对清单，全部通过退出码 0，否则 1。
func doVerify(opts *options, start time.Time) int {
	fallback := ""
	if opts.AlgorithmsSet {
		fallback = opts.Algorithms[0]
	}
	res, err := checksum.Verify(checksum.VerifyOptions{
		ChecksumFile:      opts.CheckFile,
		FallbackAlgorithm: fallback,
		ChunkBytes:        opts.ChunkBytes,
		Jobs:              opts.Jobs,
	})
	if err != nil {
		printLine(styleRed, fmt.Sprintf("\n[错误] %s", err.Error()))
		return 1
	}

	fmt.Println()
	for _, item := range res.Items {
		switch item.Status {
		case checksum.StatusOK:
			printIndented(styleGreen, "   ✅ %s (%s)\n", item.Entry.Path, item.Entry.Algorithm)
		case checksum.StatusMismatch:
			printIndented(styleRed, "   ❌ %s (%s) 不一致\n", item.Entry.Path, item.Entry.Algorithm)
			fmt.Printf("      期望: %s\n      实际: %s\n", item.Entry.Hex, item.ActualHex)
		case checksum.StatusMissing:
			printIndented(styleYellow, "   ⚠️  %s (%s) 文件不存在\n", item.Entry.Path, item.Entry.Algorithm)
		case checksum.StatusReadError:
			printIndented(styleYellow, "   ⚠️  %s (%s) 读取失败: %s\n", item.Entry.Path, item.Entry.Algorithm, item.Err.Error())
		}
	}
	for _, issue := range res.Invalid {
		printIndented(styleYellow, "   ⚠️  第 %d 行无法解析（%s）: %s\n", issue.Line, issue.Reason, issue.Text)
	}

	c := res.Counts()
	summary := fmt.Sprintf("通过 %d / 不一致 %d / 缺失 %d / 读取失败 %d", c.OK, c.Mismatch, c.Missing, c.ReadError)
	if c.Invalid > 0 {
		summary += fmt.Sprintf(" / 无效行 %d", c.Invalid)
	}
	elapsed := fmt.Sprintf("[耗时: %.3fs]", time.Since(start).Seconds())
	ok := c.OK > 0 && c.Mismatch == 0 && c.Missing == 0 && c.ReadError == 0 && c.Invalid == 0
	if ok {
		printLine(styleGreen, fmt.Sprintf("✅ 校验完成：%s %s", summary, elapsed))
		return 0
	}
	printLine(styleRed, fmt.Sprintf("❌ 校验完成：%s %s", summary, elapsed))
	return 1
}
