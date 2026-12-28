//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------- Win32 控制台

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procSetConsoleOutputCP      = kernel32.NewProc("SetConsoleOutputCP")
	procGetStdHandle            = kernel32.NewProc("GetStdHandle")
	procSetConsoleTextAttribute = kernel32.NewProc("SetConsoleTextAttribute")
	procGetConsoleMode          = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode          = kernel32.NewProc("SetConsoleMode")
	procGlobalLock              = kernel32.NewProc("GlobalLock")
	procGlobalUnlock            = kernel32.NewProc("GlobalUnlock")

	user32                         = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
)

const (
	stdOutputHandle = uintptr(0xFFFFFFF5) // (DWORD)-11
	cfUnicodeText   = 13
)

func enableUTF8Console() {
	procSetConsoleOutputCP.Call(65001)
}

// setColor 只在真实控制台下生效；输出被重定向到管道/文件时静默失败，不会留下转义字符。
func setColor(attr uintptr) {
	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if h == 0 {
		return
	}
	procSetConsoleTextAttribute.Call(h, attr)
}

// stdoutIsConsole 判断标准输出是否连着一个可见的控制台窗口。
// 右键启动、双击、终端里直接运行时为 true；输出被管道/文件重定向时为 false（脚本调用不该卡住）。
func stdoutIsConsole() bool {
	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if h == 0 || h == ^uintptr(0) {
		return false
	}
	var mode uint32
	r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode)))
	return r != 0
}

// waitForKey 等待任意键。直接打开控制台输入设备 CONIN$，
// 这样即使启动方把 stdin 重定向到了 NUL/管道，只要窗口还在，也照样能等到按键。
func waitForKey() {
	in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		// 极少数没有控制台的情况：退回读 stdin
		var b [1]byte
		_, _ = os.Stdin.Read(b[:])
		return
	}
	defer in.Close()

	const (
		enableProcessedInput = 0x0001
		enableLineInput      = 0x0002
		enableEchoInput      = 0x0004
	)
	h := in.Fd()
	var mode uint32
	if r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode))); r != 0 {
		raw := mode &^ (enableProcessedInput | enableLineInput | enableEchoInput)
		if r2, _, _ := procSetConsoleMode.Call(h, uintptr(raw)); r2 != 0 {
			var b [1]byte
			_, _ = in.Read(b[:])
			procSetConsoleMode.Call(h, uintptr(mode))
			return
		}
	}
	// 退路：按回车结束
	_, _ = bufio.NewReader(in).ReadByte()
}

// ---------------------------------------------------------------- 剪贴板（Win32）

// uintptrToPointer 把 Win32 API 返回的 uintptr 转成指针。
// （vet 不接受直接的 uintptr→unsafe.Pointer 转换，这里经由指针变量转一道；
// 剪贴板内存由 GlobalLock 锁定，期间不会被 GC 移动，可以安全使用。）
func uintptrToPointer(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// readClipboardText 读取剪贴板里的纯文本（CF_UNICODETEXT）；没有文本时返回错误。
func readClipboardText() (string, error) {
	// OpenClipboard/CloseClipboard 要求在同一线程内成对调用
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	opened := false
	for i := 0; i < 10; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			opened = true
			break
		}
		time.Sleep(30 * time.Millisecond) // 剪贴板可能正被其他程序占用
	}
	if !opened {
		return "", errors.New("剪贴板被其他程序占用，无法读取")
	}
	defer procCloseClipboard.Call()

	if r, _, _ := procIsClipboardFormatAvailable.Call(cfUnicodeText); r == 0 {
		return "", errors.New("无文本内容")
	}
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", errors.New("无文本内容")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return "", errors.New("剪贴板读取失败")
	}
	defer procGlobalUnlock.Call(h)

	// 内存里是 UTF-16 且以 0 结尾，先找结尾再转字符串
	base := uintptr(uintptrToPointer(p))
	const maxChars = 1 << 20
	n := 0
	for n < maxChars {
		if *(*uint16)(uintptrToPointer(base + uintptr(n)*2)) == 0 {
			break
		}
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(uintptrToPointer(base)), n)), nil
}

// ---------------------------------------------------------------- 哈希引擎

// newStateFactory：Windows 与 Linux / macOS 使用同一套实现——Go 标准库 + 翻译自
// OpenSSL 的 AVX2 SHA-2 汇编（sha256_openssl_avx2_amd64.s / sha512_openssl_avx2_amd64.s）：
//   - SHA224/SHA256：无 SHA-NI、有 AVX2+BMI2 的 amd64 CPU 用 AVX2 汇编；
//     有 SHA-NI 时交给 Go 标准库（标准库自带 SHA-NI 汇编，更快）；
//   - SHA384/SHA512：有 AVX2+BMI2 的 amd64 CPU 用 AVX2 汇编，否则用 Go 标准库；
//   - MD5 / SHA1：Go 标准库（SHA1 含 AVX2 汇编）。
//
// 不再动态加载 libcrypto DLL：去掉外部依赖与 DLL 搜索路径劫持面，行为跨平台一致。
// HASH_DEBUG=1 会在 stderr 打印实际使用的引擎。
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

// ---------------------------------------------------------------- 右键菜单安装（当前用户，无需管理员）

const (
	menuVerbPath      = `Software\Classes\*\shell\FileHasher`
	menuLegacyAllPath = `Software\Classes\*\shell\FileHasherAll` // 早期版本可能留下的独立「全部」菜单项

	hkeyCurrentUser = uintptr(0x80000001)
	keyWrite        = uintptr(0x20006) // KEY_WRITE
	regSZ           = uintptr(1)       // REG_SZ
)

var (
	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegDeleteKeyW   = advapi32.NewProc("RegDeleteKeyW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")
)

func regSetString(path, name, value string) error {
	subKey, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var h uintptr
	var disp uint32
	r, _, _ := procRegCreateKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, 0, 0, keyWrite, 0,
		uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		return fmt.Errorf("打开/创建注册表项失败 (code %d): %s", r, path)
	}
	defer procRegCloseKey.Call(h)

	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	u16 := syscall.StringToUTF16(value)
	r, _, _ = procRegSetValueExW.Call(h, uintptr(unsafe.Pointer(namePtr)), 0, regSZ,
		uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)*2))
	if r != 0 {
		return fmt.Errorf("写入注册表值失败 (code %d): %s", r, name)
	}
	return nil
}

func regDeleteSubkey(path string) error {
	subKey, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, _ := procRegDeleteKeyW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)))
	if r != 0 && r != 2 { // 2 = ERROR_FILE_NOT_FOUND，本来就不存在视为成功
		return fmt.Errorf("删除注册表项失败 (code %d): %s", r, path)
	}
	return nil
}

// installMenu 写入/覆盖当前用户的右键菜单项。菜单只有一个入口，模式二选一：
//   - regular（默认）：常规，MD5 + SHA256 + SHA512
//   - all：全部算法，MD5 + SHA1 + SHA224 + SHA256 + SHA384 + SHA512
//
// 重复执行会用新配置覆盖旧配置。
func installMenu(mode string) (string, error) {
	var label, extra string
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "regular", "default", "normal", "常规":
		label = "查看文件哈希（常规）"
		extra = ""
	case "all", "full", "全部":
		label = "查看文件哈希（全部）"
		extra = " -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512"
	default:
		return "", fmt.Errorf("未知模式: %s（可选: regular / all）", mode)
	}

	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	cmd := fmt.Sprintf(`"%s" -FilePath "%%1"%s`, exe, extra)

	if err := regSetString(menuVerbPath, "MUIVerb", label); err != nil {
		return "", err
	}
	if err := regSetString(menuVerbPath, "Icon", "imageres.dll,-102"); err != nil {
		return "", err
	}
	if err := regSetString(menuVerbPath+`\command`, "", cmd); err != nil {
		return "", err
	}
	// 清掉早期实验留下的独立「全部」菜单项，保证右键里只有一个入口
	_ = regDeleteSubkey(menuLegacyAllPath + `\command`)
	_ = regDeleteSubkey(menuLegacyAllPath)

	return fmt.Sprintf("右键菜单已设为「%s」：%s", label, cmd), nil
}

// uninstallMenu 删除当前用户安装的右键菜单项。
func uninstallMenu() (string, error) {
	_ = regDeleteSubkey(menuLegacyAllPath + `\command`)
	_ = regDeleteSubkey(menuLegacyAllPath)
	if err := regDeleteSubkey(menuVerbPath + `\command`); err != nil {
		return "", err
	}
	if err := regDeleteSubkey(menuVerbPath); err != nil {
		return "", err
	}
	return "右键菜单已移除", nil
}
