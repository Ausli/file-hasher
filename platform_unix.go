//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ---------------------------------------------------------------- 终端（ANSI 颜色）

// ansiFor 把 main.go 里的 Windows 控制台属性编号映射成 ANSI 转义序列。
func ansiFor(attr uintptr) string {
	switch attr {
	case attrCyan:
		return "\x1b[36m"
	case attrGreen:
		return "\x1b[32m"
	case attrRed:
		return "\x1b[31m"
	case attrYellow:
		return "\x1b[33m"
	case attrMatch:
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

func enableUTF8Console() {}

// setColor 只在终端下输出 ANSI 转义；输出被重定向到管道/文件时不输出任何控制字符。
func setColor(attr uintptr) {
	if !isTerminal(os.Stdout) {
		return
	}
	fmt.Fprint(os.Stdout, ansiFor(attr))
}

func stdoutIsConsole() bool { return isTerminal(os.Stdout) }

// waitForKey 在终端里等待用户按键（按回车结束）。打开 /dev/tty，stdin 被重定向时也能等。
func waitForKey() {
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

// readClipboardText 读取剪贴板文本：macOS 用 pbpaste；Linux 依次尝试 wl-paste / xclip / xsel。
func readClipboardText() (string, error) {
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

// newStateFactory：Linux / macOS 使用 Go 标准库 + 翻译自 OpenSSL 的 AVX2 SHA-2 汇编：
// SHA224/SHA256 在无 SHA-NI 的 amd64 CPU 上走 AVX2 汇编，SHA384/SHA512 在有
// AVX2+BMI2 的 amd64 CPU 上走 AVX2 汇编（其余情况仍用标准库自带的汇编/SHA-NI）。
func newStateFactory() func(string) (hashState, error) {
	if strings.TrimSpace(os.Getenv("HASH_DEBUG")) != "" {
		if nativeHashAvailable() {
			fmt.Fprintf(os.Stderr, "[engine] Go 标准库 + AVX2 %s 汇编\n", strings.Join(nativeAlgorithms(), "/"))
		} else {
			fmt.Fprintln(os.Stderr, "[engine] Go 标准库")
		}
	}
	return newNativeState
}

// ---------------------------------------------------------------- 右键菜单（仅 Windows）

func installMenu(mode string) (string, error) {
	return "", errors.New("右键菜单仅支持 Windows")
}

func uninstallMenu() (string, error) {
	return "", errors.New("右键菜单仅支持 Windows")
}
