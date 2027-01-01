//go:build windows

// file-hasher-gui：file-hasher 的图形窗口版本（windowsgui 子系统），供 Windows 右键菜单使用。
//
// 分工：GUI 只负责 Windows 窗口/GDI 绘制/交互/复制（展示与 GUI 连接层），不做算法计算、
// 剪贴板解析与匹配；这些全部由命令行版也共用的 internal/flow 编排并返回结构化结果
// （连同 internal/compute、internal/hashing、internal/clipboard、internal/cliargs、
// internal/format、internal/platform）。窗口用 Win32 GDI 自绘（无第三方依赖），
// 显示文件名/路径/大小/时间与各算法哈希，支持逐项复制和全部复制，并显示剪贴板比对结果。
//
// 构建：go build -ldflags "-s -w -H=windowsgui" -o file-hasher-gui.exe ./gui
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/Ausli/file-hasher/internal/cliargs"
	"github.com/Ausli/file-hasher/internal/flow"
	"github.com/Ausli/file-hasher/internal/format"
	"github.com/Ausli/file-hasher/internal/platform"
)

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

func main() {
	// 窗口消息循环必须固定在创建窗口的 OS 线程上（窗口消息队列是线程绑定的）；
	// Go 的 main goroutine 默认不绑定线程，消息循环可能被调度到别的线程上导致窗口无响应。
	runtime.LockOSThread()

	// 解析与命令行版兼容的参数（右键菜单传 -FilePath "%1"，all 模式还带 -a ...）；
	// 宽松模式忽略不认识的选项，避免命令行选项让 GUI 启动失败。
	opts, err := cliargs.Parse(os.Args[1:], cliargs.Loose)
	if err != nil {
		showError("参数错误", err.Error())
		return
	}
	info, err := os.Stat(opts.File)
	if err != nil || info.IsDir() {
		showError("无法读取文件", "文件路径不存在或不是文件:\n"+opts.File)
		return
	}
	absPath, err := filepath.Abs(opts.File)
	if err != nil {
		absPath = opts.File
	}

	algos := append([]string(nil), opts.Algorithms...)
	setStage("正在计算 " + strings.Join(algos, "、"))

	base := displayData{
		fileName:  info.Name(),
		path:      absPath,
		sizeText:  format.FileSize(info.Size()),
		timeText:  info.ModTime().Format("2006-01-02 15:04:05"),
		computing: true,
		algos:     algos,
		totalSize: info.Size(),
	}

	// 哈希计算放到后台 goroutine：窗口先显示「正在计算…」+ 进度，算完后更新界面。
	// 计算与剪贴板补算编排与命令行版共用 internal/flow（底层走 internal/compute：
	// 一次读盘、多算法并行）。
	showWindow(base, func() displayData {
		// 阶段提示文本与命令行版的补算/依次匹配文案保持同一套信息。
		stageFor := func(r flow.Round) string {
			if r.Initial {
				return "正在计算 " + strings.Join(r.Algorithms, "、")
			}
			var parts []string
			if len(r.Explicit) > 0 {
				parts = append(parts, "补算 "+strings.Join(r.Explicit, "、"))
			}
			if len(r.Bare) > 0 {
				parts = append(parts, fmt.Sprintf("裸哈希依次匹配（第 %d/%d 轮）：%s", r.Index, r.Total, strings.Join(r.Bare, "、")))
			}
			return strings.Join(parts, "；")
		}

		outcome, cerr := flow.Run(flow.Options{
			Path:          absPath,
			FileSize:      info.Size(),
			Algorithms:    algos,
			ChunkSize:     opts.ChunkBytes, // 与命令行版默认块大小一致（默认 4 MB）
			ReadClipboard: platform.ReadClipboardText,
			NoClipboard:   opts.NoClipboard,
			OnRound: func(r flow.Round) {
				setStage(stageFor(r))
				gProgress.Store(0)
			},
			OnProgress: updateProgress,
		})

		rows := outcome.Rows()
		results := make([]displayRow, 0, len(rows)+len(outcome.Failed))
		var matchedNames []string
		for _, r := range rows {
			value := r.Hex
			if r.Err != nil {
				value = "错误: " + r.Err.Error()
			}
			results = append(results, displayRow{name: r.Name, value: value, matched: r.Matched})
			if r.Matched {
				matchedNames = append(matchedNames, r.Name)
			}
		}
		if cerr != nil {
			for _, name := range outcome.Failed {
				results = append(results, displayRow{name: name, value: "错误: " + cerr.Error()})
			}
		}

		d := base
		d.computing = false
		d.rows = results
		clip := outcome.Clipboard
		switch {
		case len(matchedNames) > 0:
			d.clipNote = strings.Join(matchedNames, "、") + " 与剪贴板一致"
			d.clipOK = true
		case clip.Disabled || !clip.Checked:
			// 未启用剪贴板读取，或首轮就失败、还没拿到剪贴板结果：不显示对比说明。
		case clip.ReadErr != nil:
			d.clipNote = "剪贴板: " + clip.ReadErr.Error() + "，未做对比"
		case len(clip.Candidates) == 0:
			d.clipNote = "剪贴板里没有识别到哈希文本"
		case len(clip.BareAlgos()) > 0:
			d.clipNote = "剪贴板裸哈希与同长度候选（" + strings.Join(clip.BareAlgos(), "、") + "）均不一致"
		default:
			d.clipNote = "剪贴板里有哈希，但与计算结果不一致"
		}
		return d
	})
}
