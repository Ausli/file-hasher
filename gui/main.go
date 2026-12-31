//go:build windows

// FileHasher-GUI：file-hasher 的图形窗口版本（windowsgui 子系统），供 Windows 右键菜单使用。
//
// 计算逻辑与命令行版（FileHasher.exe，console 子系统）共用 internal/compute（读盘与计算管线）、
// internal/hashing、internal/clipboard、internal/platform；窗口用 Win32 GDI 自绘（无第三方依赖），
// 显示文件名/路径/大小/时间与各算法哈希，支持逐项复制和全部复制，并显示剪贴板比对结果。
//
// 构建：go build -ldflags "-s -w -H=windowsgui" -o FileHasher-GUI.exe ./gui
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/Ausli/file-hasher/internal/clipboard"
	"github.com/Ausli/file-hasher/internal/compute"
	"github.com/Ausli/file-hasher/internal/hashing"
	"github.com/Ausli/file-hasher/internal/platform"
)

type options struct {
	file        string
	algorithms  []string
	noClipboard bool
}

// parseArgs 解析与命令行版兼容的参数（右键菜单传 -FilePath "%1"，all 模式还带 -a ...）。
// 未知的 - 开头参数（如 -nopause、-b）忽略，避免命令行选项让 GUI 启动失败。
func parseArgs(args []string) (*options, error) {
	opts := &options{}
	var rawAlgs []string
	isFileFlag := func(l string) bool {
		switch l {
		case "-filepath", "--filepath", "-path", "--path", "-fullname", "--fullname", "-file", "--file":
			return true
		}
		return false
	}
	isAlgFlag := func(l string) bool {
		switch l {
		case "-a", "--a", "-algorithms", "--algorithms", "-algorithm", "--algorithm", "-hash", "--hash":
			return true
		}
		return false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		lower := strings.ToLower(a)
		switch {
		case lower == "-noclipboard" || lower == "--noclipboard" || lower == "-noclip":
			opts.noClipboard = true
		case isFileFlag(lower):
			if i+1 < len(args) {
				i++
				opts.file = args[i]
			}
		case isAlgFlag(lower):
			if i+1 < len(args) {
				i++
				rawAlgs = append(rawAlgs, args[i])
			}
		case strings.HasPrefix(a, "-") && strings.Contains(a, "="):
			name, v, _ := strings.Cut(a, "=")
			switch {
			case isFileFlag(strings.ToLower(name)):
				opts.file = v
			case isAlgFlag(strings.ToLower(name)):
				rawAlgs = append(rawAlgs, v)
			}
		case strings.HasPrefix(a, "-"):
			// 忽略其他命令行选项
		default:
			if opts.file == "" {
				opts.file = a
			}
		}
	}
	if opts.file == "" {
		return nil, errors.New("缺少文件路径")
	}
	if len(rawAlgs) > 0 {
		algs, err := hashing.NormalizeAlgorithmList(rawAlgs)
		if err != nil {
			return nil, err
		}
		opts.algorithms = algs
	} else {
		opts.algorithms = hashing.DefaultAlgorithms()
	}
	return opts, nil
}

// ---------------------------------------------------------------- 计算

type displayRow struct {
	name    string
	value   string
	matched bool
}

type displayData struct {
	fileName  string
	path      string
	sizeText  string
	timeText  string
	rows      []displayRow
	clipNote  string
	clipOK    bool
	computing bool     // true = 还在计算，界面显示占位与进度
	algos     []string // 计算中的占位算法列表
	totalSize int64
	errMsg    string // 错误模式：显示错误信息（无 rows、无计算）
}

// showError 用与主窗口同风格的自绘窗口显示错误（替代老式 MessageBox）。
func showError(title, msg string) {
	showWindow(displayData{fileName: title, errMsg: msg}, nil)
}

// gProgress 是已读字节数的最大值（各算法 goroutine 共用于进度显示）。
var gProgress atomic.Int64

// gStage 是计算中的阶段提示（如「正在计算 MD5、SHA256、SHA512」「裸哈希依次匹配（第 1/2 轮）：SHA3-256」）。
// 后台计算 goroutine 写、窗口线程在定时器重绘时读，用 atomic.Value 避免数据竞争。
var gStage atomic.Value

func setStage(s string) { gStage.Store(s) }

func currentStage() string {
	if v := gStage.Load(); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func updateProgress(v int64) {
	for {
		old := gProgress.Load()
		if v <= old {
			return
		}
		if gProgress.CompareAndSwap(old, v) {
			return
		}
	}
}

func formatSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func main() {
	// 窗口消息循环必须固定在创建窗口的 OS 线程上（窗口消息队列是线程绑定的）；
	// Go 的 main goroutine 默认不绑定线程，消息循环可能被调度到别的线程上导致窗口无响应。
	runtime.LockOSThread()

	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		showError("参数错误", err.Error())
		return
	}
	info, err := os.Stat(opts.file)
	if err != nil || info.IsDir() {
		showError("无法读取文件", "文件路径不存在或不是文件:\n"+opts.file)
		return
	}
	absPath, err := filepath.Abs(opts.file)
	if err != nil {
		absPath = opts.file
	}

	// 剪贴板里的哈希：带算法前缀的直接加入本次计算；裸十六进制候选在主计算后按常见度依次匹配
	// （命中即停，不预先全算），由后台计算里的 clipboard.Matcher 调度。
	var cands []clipboard.Candidate
	clipRead := false
	if !opts.noClipboard {
		if text, cerr := platform.ReadClipboardText(); cerr == nil {
			clipRead = true
			cands = clipboard.Parse(text)
			for _, c := range cands {
				if c.Bare || c.Algo == "" || slices.Contains(opts.algorithms, c.Algo) {
					continue
				}
				opts.algorithms = append(opts.algorithms, c.Algo)
			}
		}
	}

	algos := append([]string(nil), opts.algorithms...)
	setStage("正在计算 " + strings.Join(algos, "、"))

	base := displayData{
		fileName:  info.Name(),
		path:      absPath,
		sizeText:  formatSize(info.Size()),
		timeText:  info.ModTime().Format("2006-01-02 15:04:05"),
		computing: true,
		algos:     algos,
		totalSize: info.Size(),
	}

	// 哈希计算放到后台 goroutine：窗口先显示「正在计算…」+ 进度，算完后更新界面。
	// 计算管线与命令行版共用 internal/compute：一次读盘、多算法并行（大文件不再每个算法各读一遍）。
	showWindow(base, func() displayData {
		results := make([]displayRow, 0, len(algos))
		computed := make(map[string]string, len(algos))
		attempted := make(map[string]bool, len(algos))

		// run 执行一轮计算并更新阶段提示与进度；失败时给该轮算法填错误行。
		run := func(list []string, stage string) error {
			setStage(stage)
			gProgress.Store(0)
			res, cerr := compute.File(compute.Options{
				Path:       absPath,
				FileSize:   info.Size(),
				Algorithms: list,
				ChunkSize:  4 << 20, // 与命令行版默认块大小一致
				Progress:   updateProgress,
			})
			for _, a := range list {
				attempted[a] = true
			}
			if cerr != nil {
				for _, name := range list {
					results = append(results, displayRow{name: name, value: "错误: " + cerr.Error()})
				}
				return cerr
			}
			for _, r := range res {
				value := r.Hex
				if r.Err != nil {
					value = "错误: " + r.Err.Error()
				} else {
					computed[r.Name] = strings.ToUpper(r.Hex)
				}
				results = append(results, displayRow{name: r.Name, value: value})
			}
			return nil
		}

		if cerr := run(algos, "正在计算 "+strings.Join(algos, "、")); cerr == nil {
			// 剪贴板比对：带前缀的缺失算法直接补算；裸十六进制按常见度依次匹配（命中即停）。
			matcher := clipboard.NewMatcher(cands, computed, attempted)
			for {
				step := matcher.Next()
				if step.Empty() {
					break
				}
				var parts []string
				if len(step.Explicit) > 0 {
					parts = append(parts, "补算 "+strings.Join(step.Explicit, "、"))
				}
				if len(step.Bare) > 0 {
					parts = append(parts, fmt.Sprintf("裸哈希依次匹配（第 %d/%d 轮）：%s", step.Round, step.Total, strings.Join(step.Bare, "、")))
				}
				if cerr = run(step.Algorithms, strings.Join(parts, "；")); cerr != nil {
					break
				}
			}
		}

		matched := clipboard.Match(cands, computed)
		var matchedNames []string
		for i := range results {
			if matched[results[i].name] {
				results[i].matched = true
				matchedNames = append(matchedNames, results[i].name)
			}
		}

		d := base
		d.computing = false
		d.rows = results
		switch {
		case len(matchedNames) > 0:
			d.clipNote = strings.Join(matchedNames, "、") + " 与剪贴板一致"
			d.clipOK = true
		case clipRead && len(cands) > 0:
			if bare := bareCandidateAlgos(cands); len(bare) > 0 {
				d.clipNote = "剪贴板裸哈希与同长度候选（" + strings.Join(bare, "、") + "）均不一致"
			} else {
				d.clipNote = "剪贴板里有哈希，但与计算结果不一致"
			}
		case clipRead:
			d.clipNote = "剪贴板里没有识别到哈希文本"
		}
		return d
	})
}

// bareCandidateAlgos 收集裸十六进制候选（同长度有多个算法）的全部候选算法（去重、保持顺序）。
func bareCandidateAlgos(cands []clipboard.Candidate) []string {
	var out []string
	seen := make(map[string]bool)
	for _, c := range cands {
		if !c.Bare || len(c.Algos) <= 1 {
			continue
		}
		for _, a := range c.Algos {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}
