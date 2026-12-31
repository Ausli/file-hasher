//go:build !windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ---------------------------------------------------------------- 终端（ANSI 颜色）

// ansiFor 把语义化样式映射成 ANSI 转义序列。
func ansiFor(s Style) string {
	switch s {
	case StyleCyan:
		return "\x1b[36m"
	case StyleGreen:
		return "\x1b[32m"
	case StyleRed:
		return "\x1b[31m"
	case StyleYellow:
		return "\x1b[33m"
	case StyleMatch:
		return "\x1b[30;42m" // 黑字 + 绿底：命中剪贴板的那一行
	default:
		return "\x1b[0m"
	}
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// EnableUTF8Console 在 Unix 上是空操作（终端默认 UTF-8）。
func EnableUTF8Console() {}

// SetColor 只在终端下输出 ANSI 转义；输出被重定向到管道/文件时不输出任何控制字符。
func SetColor(s Style) {
	if !isTerminal(os.Stdout) {
		return
	}
	fmt.Fprint(os.Stdout, ansiFor(s))
}

// StdoutIsConsole 报告标准输出是否连着终端。
func StdoutIsConsole() bool { return isTerminal(os.Stdout) }

// WaitForKey 在终端里等待用户按键（按回车结束）。打开 /dev/tty，stdin 被重定向时也能等。
func WaitForKey() {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		var b [1]byte
		_, _ = os.Stdin.Read(b[:])
		return
	}
	defer tty.Close()
	var b [1]byte
	_, _ = tty.Read(b[:])
}

// ---------------------------------------------------------------- 剪贴板

// ReadClipboardText 读取剪贴板文本：macOS 用 pbpaste；Linux 依次尝试 wl-paste / xclip / xsel。
func ReadClipboardText() (string, error) {
	type cmdSpec struct {
		name string
		args []string
	}
	var specs []cmdSpec
	if runtime.GOOS == "darwin" {
		specs = []cmdSpec{{"pbpaste", nil}}
	} else {
		specs = []cmdSpec{
			{"wl-paste", []string{"--no-newline"}},
			{"xclip", []string{"-selection", "clipboard", "-o"}},
			{"xsel", []string{"--clipboard", "--output"}},
		}
	}

	found := false
	for _, sp := range specs {
		path, err := exec.LookPath(sp.name)
		if err != nil {
			continue
		}
		found = true
		out, err := exec.Command(path, sp.args...).Output()
		if err != nil {
			continue // 例如 SSH 会话里没有图形剪贴板，换下一个工具试
		}
		text := string(out)
		if strings.TrimSpace(text) == "" {
			return "", errors.New("无文本内容")
		}
		return text, nil
	}
	if !found {
		return "", errors.New("未找到剪贴板工具（Linux 需要 wl-paste、xclip 或 xsel）")
	}
	return "", errors.New("无文本内容")
}

// WriteClipboardText 在非 Windows 平台暂不提供写入（图形界面仅 Windows）。
func WriteClipboardText(text string) error {
	return errors.New("剪贴板写入仅支持 Windows")
}

// ---------------------------------------------------------------- 右键菜单（仅 Windows）

// InstallMenu 在非 Windows 平台返回错误。
func InstallMenu(mode string, allAlgorithms []string) (string, error) {
	return "", errors.New("右键菜单仅支持 Windows")
}

// UninstallMenu 在非 Windows 平台返回错误。
func UninstallMenu() (string, error) {
	return "", errors.New("右键菜单仅支持 Windows")
}
