// file-hasher —— 命令行 / 右键菜单查看文件哈希的小工具
//
// 架构（分层，依赖方向：main / gui → internal/*）：
//   - app.go              入口与流程编排（参数 → 菜单/帮助/计算 → 输出）
//   - cli.go              命令行帮助文本（参数解析在 internal/cliargs）
//   - batch.go            CLI 多文件校验清单模式（-g 生成 / -c 校验）的输出与退出码
//   - output.go           终端输出格式化（样式走 platform.Style）
//   - progress.go         终端进度条
//   - internal/cliargs    命令行参数解析（CLI 严格模式 / GUI 宽松模式共用）
//   - internal/flow       唯一高层接口：计算与剪贴板编排（并发读剪贴板 → 主计算 → 补算/裸哈希依次匹配 → 结构化报告）
//   - internal/checksum   校验清单解析/格式化与多文件生成、校验编排（CLI -g / -c）
//   - internal/compute    计算管线：单读线程 + 每算法工作线程 + 读缓冲池（一次读盘，多算法并行）
//   - internal/hashing    算法注册表、Go 标准库适配、翻译自 OpenSSL 的 AVX2 SHA-2 汇编
//   - internal/clipboard  剪贴板文本解析与比对
//   - internal/format     展示层共用格式化（文件大小）
//   - internal/platform   终端/控制台、等待按键、剪贴板读取、Windows 右键菜单
//
// 分工：CLI（本包）只做入口、参数解析、终端渲染、进度条与退出码；GUI（gui/）只做窗口/GDI 绘制
// 与交互；两者都通过 internal/flow 获取结构化 Outcome（展示行、剪贴板核对状态），不做算法计算或
// 匹配判定；hashing / compute / clipboard / checksum 是纯计算与解析引擎。
//
// 设计要点：
//  1. 一次读盘：单读线程按 4 MB 分块读文件，把同一块广播给所有算法线程，
//     避免每个算法各读一遍文件，读与算重叠进行；读缓冲用固定数量的块循环复用（引用计数归还），
//     整份文件只分配固定几块内存。
//  2. 每个算法一个 goroutine，各自跑在一个 CPU 核心上（MD5/SHA-1/SHA-2 单文件无法拆块并行，
//     这是 Merkle–Damgård 结构决定的；能并行的只有“不同算法”）。
//  3. 哈希实现：Go 标准库 + 翻译自 OpenSSL 的 AVX2 SHA-2 汇编。SHA224/SHA256 在无 SHA-NI、
//     有 AVX2+BMI2 的 amd64 CPU 上用 AVX2 汇编（有 SHA-NI 时交给标准库的 SHA-NI 汇编）；
//     SHA384/SHA512 在有 AVX2+BMI2 的 amd64 CPU 上用 AVX2 汇编；其余情况（含非 amd64）走
//     Go 标准库。不依赖、也不动态加载外部 OpenSSL DLL，行为在 Windows / Linux / macOS 上一致。
//  4. 默认计算 MD5、SHA256、SHA512，并自动读取剪贴板里的哈希文本进行比对、高亮一致项。
//  5. 原生可执行文件启动只需几毫秒。
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/Ausli/file-hasher/internal/hashing"
	"github.com/Ausli/file-hasher/internal/platform"
)

func main() {
	os.Exit(run())
}

func run() int {
	start := time.Now()
	platform.EnableUTF8Console()

	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		printLine(styleRed, fmt.Sprintf("\n[错误] %s", err.Error()))
		printLine(styleYellow, "用法: file-hasher <文件路径> [-a 算法列表] [-nopause]，-h 查看完整帮助")
		// 参数错误也要停住，否则右键/双击时窗口一闪而过，看不到报错
		if !hasNoPauseArg(os.Args[1:]) && platform.StdoutIsConsole() {
			pauseAtEnd()
		}
		return 1
	}
	if opts.Help {
		printHelp()
		return 0
	}

	if opts.InstallMenu {
		msg, err := platform.InstallMenu(opts.MenuMode, hashing.Algorithms())
		return finishMenu(msg, err, "安装右键菜单失败", opts.NoPause)
	}
	if opts.UninstallMenu {
		msg, err := platform.UninstallMenu()
		return finishMenu(msg, err, "移除右键菜单失败", opts.NoPause)
	}

	if opts.Generate {
		code := doGenerate(opts, start)
		// 写标准输出时保持纯清单文本，不等待按键（重定向/管道不污染输出）。
		if !opts.NoPause && opts.Output != "" && platform.StdoutIsConsole() {
			pauseAtEnd()
		}
		return code
	}
	if opts.Check {
		code := doVerify(opts, start)
		if !opts.NoPause && platform.StdoutIsConsole() {
			pauseAtEnd()
		}
		return code
	}

	code := doWork(opts, start)
	if !opts.NoPause && platform.StdoutIsConsole() {
		pauseAtEnd()
	}
	return code
}

// finishMenu 输出右键菜单操作结果并返回退出码。
func finishMenu(msg string, err error, failPrefix string, noPause bool) int {
	code := 0
	if err != nil {
		printLine(styleRed, fmt.Sprintf("\n[错误] %s: %s", failPrefix, err.Error()))
		code = 1
	} else {
		printLine(styleGreen, "\n✅ "+msg)
	}
	if !noPause && platform.StdoutIsConsole() {
		pauseAtEnd()
	}
	return code
}
