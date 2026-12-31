//go:build windows

package platform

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
	procGlobalAlloc             = kernel32.NewProc("GlobalAlloc")

	user32                         = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
)

const (
	stdOutputHandle = uintptr(0xFFFFFFF5) // (DWORD)-11
	cfUnicodeText   = 13
	gmemMoveable    = 0x0002
)

// styleAttr 把语义化样式映射成 Win32 控制台文字属性。
func styleAttr(s Style) uintptr {
	switch s {
	case StyleCyan:
		return 11
	case StyleGreen:
		return 10
	case StyleRed:
		return 12
	case StyleYellow:
		return 14
	case StyleMatch:
		return 0xA0 // 黑字 + 亮绿底
	default:
		return 7
	}
}

// EnableUTF8Console 把控制台输出代码页设为 UTF-8。
func EnableUTF8Console() {
	procSetConsoleOutputCP.Call(65001)
}

// SetColor 只在真实控制台下生效；输出被重定向到管道/文件时静默失败，不会留下转义字符。
func SetColor(s Style) {
	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if h == 0 {
		return
	}
	procSetConsoleTextAttribute.Call(h, styleAttr(s))
}

// StdoutIsConsole 判断标准输出是否连着一个可见的控制台窗口。
// 右键启动、双击、终端里直接运行时为 true；输出被管道/文件重定向时为 false（脚本调用不该卡住）。
func StdoutIsConsole() bool {
	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if h == 0 || h == ^uintptr(0) {
		return false
	}
	var mode uint32
	r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode)))
	return r != 0
}

// WaitForKey 等待任意键。直接打开控制台输入设备 CONIN$，
// 这样即使启动方把 stdin 重定向到了 NUL/管道，只要窗口还在，也照样能等到按键。
func WaitForKey() {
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

// openClipboard 打开剪贴板：剪贴板可能正被其他程序短暂占用，最多重试 10 次（每次 30ms）。
// 调用方需先 runtime.LockOSThread，保证 OpenClipboard/CloseClipboard 在同一线程内成对调用。
func openClipboard() bool {
	for i := 0; i < 10; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(30 * time.Millisecond)
	}
	return false
}

// ReadClipboardText 读取剪贴板里的纯文本（CF_UNICODETEXT）；没有文本时返回错误。
func ReadClipboardText() (string, error) {
	// OpenClipboard/CloseClipboard 要求在同一线程内成对调用
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if !openClipboard() {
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

// WriteClipboardText 把纯文本写入剪贴板（CF_UNICODETEXT）。
func WriteClipboardText(text string) error {
	// OpenClipboard/CloseClipboard 要求在同一线程内成对调用
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	u := syscall.StringToUTF16(text) // 含结尾 0，长度按 UTF-16 码元计
	if !openClipboard() {
		return errors.New("剪贴板被其他程序占用，无法写入")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()

	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(u))*2)
	if h == 0 {
		return errors.New("剪贴板内存分配失败")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return errors.New("剪贴板写入失败")
	}
	copy(unsafe.Slice((*uint16)(uintptrToPointer(p)), len(u)), u)
	procGlobalUnlock.Call(h)
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		return errors.New("剪贴板写入失败")
	}
	return nil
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

// findGUIExe 在 dir 下查找 GUI 版可执行文件，找不到返回空串。
func findGUIExe(dir string) string {
	for _, name := range []string{"file-hasher-gui.exe", "FileHasher-GUI.exe"} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// InstallMenu 写入/覆盖当前用户的右键菜单项。菜单只有一个入口，模式二选一：
//   - regular（默认）：常规，MD5 + SHA256 + SHA512
//   - all：全部算法（allAlgorithms 为调用方传入的全部算法名）
//
// 重复执行会用新配置覆盖旧配置。platform 不感知算法注册表，算法列表由调用方传入。
func InstallMenu(mode string, allAlgorithms []string) (string, error) {
	var label, extra string
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "regular", "default", "normal", "常规":
		label = "查看文件哈希（常规）"
		extra = ""
	case "all", "full", "全部":
		label = "查看文件哈希（全部）"
		extra = " -a " + strings.Join(allAlgorithms, ",")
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
	// 同目录有 GUI 版就用它：自绘窗口、可复制、不经控制台；否则退回 console 版
	// 并用 conhost.exe 显式托管（绕过「默认终端」委托的 Windows Terminal 冷启动约 1 秒）。
	// 首选与发布包/CI 产物一致的名字 file-hasher-gui.exe，兼容早期手动构建的 FileHasher-GUI.exe。
	cmd := ""
	if guiExe := findGUIExe(filepath.Dir(exe)); guiExe != "" {
		cmd = fmt.Sprintf(`"%s" -FilePath "%%1"%s`, guiExe, extra)
	} else {
		cmd = fmt.Sprintf(`conhost.exe "%s" -FilePath "%%1"%s`, exe, extra)
	}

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

// UninstallMenu 删除当前用户安装的右键菜单项。
func UninstallMenu() (string, error) {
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
