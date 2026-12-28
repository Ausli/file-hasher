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

// ---------------------------------------------------------------- OpenSSL EVP 引擎

type evpEngine struct {
	ctxNew, ctxFree, initEx, update, finalEx *syscall.LazyProc
	md                                       map[string]*syscall.LazyProc
	path                                     string // 实际加载的 DLL 路径
	version                                  string // 例如 "OpenSSL 4.1.1 1 Dec 2026"
}

type evpState struct {
	e    *evpEngine
	ctx  uintptr
	out  [64]byte
	name string
}

func (s *evpState) Write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	r, _, _ := s.e.update.Call(s.ctx, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)))
	if r != 1 {
		return errors.New("EVP_DigestUpdate 失败")
	}
	return nil
}

func (s *evpState) Sum() []byte {
	var outlen uint32
	r, _, _ := s.e.finalEx.Call(s.ctx, uintptr(unsafe.Pointer(&s.out[0])), uintptr(unsafe.Pointer(&outlen)))
	if r != 1 || outlen == 0 || outlen > 64 {
		return nil
	}
	res := make([]byte, outlen)
	copy(res, s.out[:outlen])
	return res
}

func (s *evpState) Close() {
	if s.ctx != 0 {
		s.e.ctxFree.Call(s.ctx)
		s.ctx = 0
	}
}

func (e *evpEngine) New(name string) (hashState, error) {
	mdProc, ok := e.md[name]
	if !ok {
		return nil, fmt.Errorf("不支持的算法: %s", name)
	}
	mdPtr, _, _ := mdProc.Call()
	if mdPtr == 0 {
		return nil, fmt.Errorf("OpenSSL 不提供算法 %s", name)
	}
	ctx, _, _ := e.ctxNew.Call()
	if ctx == 0 {
		return nil, errors.New("EVP_MD_CTX_new 失败")
	}
	if r, _, _ := e.initEx.Call(ctx, mdPtr, 0); r != 1 {
		e.ctxFree.Call(ctx)
		return nil, fmt.Errorf("EVP_DigestInit_ex 失败 (%s)", name)
	}
	return &evpState{e: e, ctx: ctx, name: name}, nil
}

// openSSLPathCandidates 按优先级列出所有可能位置的 libcrypto DLL：
//
//  1. 环境变量 HASH_OPENSSL_DLL 指定的路径（手动强制某个版本）
//  2. exe 同目录（放什么用什么的最高优先级）
//  3. OpenSSL 官方安装包的默认位置（OpenSSL-Win64\bin）
//  4. PATH 各目录里的 4.x 版（libcrypto-4-x64.dll，OpenSSL 4.0 起库名改为 4）
//  5. Git for Windows 自带的 3.x 版
//  6. PATH 各目录里的 3.x 版（含 Git\cmd 旁边的 mingw64\bin）
//  7. 最后交给系统默认搜索规则
func openSSLPathCandidates() []string {
	var out []string
	seen := make(map[string]bool)
	add := func(p string) {
		if p == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(p))
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}
	addDir := func(dir string, names ...string) {
		if dir == "" {
			return
		}
		for _, n := range names {
			add(filepath.Join(dir, n))
		}
	}

	if p := strings.TrimSpace(os.Getenv("HASH_OPENSSL_DLL")); p != "" {
		add(p)
	}

	if exe, err := os.Executable(); err == nil {
		addDir(filepath.Dir(exe), "libcrypto-4-x64.dll", "libcrypto-4.dll", "libcrypto-3-x64.dll", "libcrypto-3.dll")
	}

	for _, env := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if base := os.Getenv(env); base != "" {
			addDir(filepath.Join(base, "OpenSSL-Win64", "bin"), "libcrypto-4-x64.dll", "libcrypto-4.dll", "libcrypto-3-x64.dll", "libcrypto-3.dll")
			addDir(filepath.Join(base, "OpenSSL-Win32", "bin"), "libcrypto-3.dll", "libcrypto-3-x64.dll")
		}
	}

	var pathDirs []string
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		d = strings.Trim(strings.TrimSpace(d), `"`)
		if d != "" {
			pathDirs = append(pathDirs, d)
		}
	}

	// 整个 PATH 先找一遍 4.x（新版本优先，不受 PATH 里其他软件自带的旧 3.x 干扰）
	for _, d := range pathDirs {
		addDir(d, "libcrypto-4-x64.dll", "libcrypto-4.dll")
	}

	// Git for Windows 自带的 3.x
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if base := os.Getenv(env); base != "" {
			addDir(filepath.Join(base, "Git", "mingw64", "bin"), "libcrypto-3-x64.dll", "libcrypto-3.dll")
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		addDir(filepath.Join(local, "Programs", "Git", "mingw64", "bin"), "libcrypto-3-x64.dll", "libcrypto-3.dll")
	}

	// 再在整个 PATH 里找 3.x
	for _, d := range pathDirs {
		addDir(d, "libcrypto-3-x64.dll", "libcrypto-3.dll")
		if strings.EqualFold(filepath.Base(filepath.Clean(d)), "cmd") {
			addDir(filepath.Join(filepath.Dir(filepath.Clean(d)), "mingw64", "bin"), "libcrypto-3-x64.dll", "libcrypto-3.dll")
		}
	}

	add("libcrypto-4-x64.dll")
	add("libcrypto-3-x64.dll")
	add("libcrypto-3.dll")
	return out
}

// loadOpenSSL 依次尝试候选 DLL，返回第一个能加载且导出函数齐全的 OpenSSL 引擎。
func loadOpenSSL() *evpEngine {
	for _, path := range openSSLPathCandidates() {
		if filepath.IsAbs(path) {
			if _, err := os.Stat(path); err != nil {
				continue
			}
		}
		dll := syscall.NewLazyDLL(path)
		if err := dll.Load(); err != nil {
			continue
		}
		e := &evpEngine{
			ctxNew:  dll.NewProc("EVP_MD_CTX_new"),
			ctxFree: dll.NewProc("EVP_MD_CTX_free"),
			initEx:  dll.NewProc("EVP_DigestInit_ex"),
			update:  dll.NewProc("EVP_DigestUpdate"),
			finalEx: dll.NewProc("EVP_DigestFinal_ex"),
			md: map[string]*syscall.LazyProc{
				"MD5":    dll.NewProc("EVP_md5"),
				"SHA1":   dll.NewProc("EVP_sha1"),
				"SHA224": dll.NewProc("EVP_sha224"),
				"SHA256": dll.NewProc("EVP_sha256"),
				"SHA384": dll.NewProc("EVP_sha384"),
				"SHA512": dll.NewProc("EVP_sha512"),
			},
			path: path,
		}
		ok := true
		for _, p := range []*syscall.LazyProc{e.ctxNew, e.ctxFree, e.initEx, e.update, e.finalEx} {
			if err := p.Find(); err != nil {
				ok = false
				break
			}
		}
		if ok {
			for _, p := range e.md {
				if err := p.Find(); err != nil {
					ok = false
					break
				}
			}
		}
		if !ok {
			continue
		}
		// 读取版本字符串（OpenSSL_version(OPENSSL_VERSION=0)）
		if p := dll.NewProc("OpenSSL_version"); p.Find() == nil {
			if r, _, _ := p.Call(0); r != 0 {
				e.version = cString(r)
			}
		}
		return e
	}
	return nil
}

// cString 读取 Win32 返回的以 0 结尾的 ANSI 字符串指针。
func cString(p uintptr) string {
	base := uintptr(uintptrToPointer(p))
	const maxLen = 256
	n := 0
	for n < maxLen {
		if *(*byte)(uintptrToPointer(base + uintptr(n))) == 0 {
			break
		}
		n++
	}
	if n == 0 {
		return ""
	}
	return string(unsafe.Slice((*byte)(uintptrToPointer(base)), n))
}

// newStateFactory 返回创建哈希状态的函数；环境变量 HASH_ENGINE=go/openssl 可强制指定引擎（测试用），
// HASH_DEBUG=1 会在 stderr 打印实际使用的引擎和 DLL 路径。
//
// 自动模式（HASH_ENGINE 未设置）：
//   - 找到 OpenSSL：MD5/SHA1 用 OpenSSL；SHA224/SHA256 在无 SHA-NI 但有 AVX2+BMI2 的
//     CPU 上用自研 AVX2 汇编，SHA384/SHA512 在有 AVX2+BMI2 的 CPU 上用自研 AVX2 汇编，
//     其余情况用 OpenSSL。
//   - 没找到 OpenSSL：走 Go 标准库 + 自研 AVX2 SHA-2 汇编。
func newStateFactory() func(string) (hashState, error) {
	pref := strings.ToLower(strings.TrimSpace(os.Getenv("HASH_ENGINE")))
	debug := strings.TrimSpace(os.Getenv("HASH_DEBUG")) != ""
	if pref != "go" {
		if eng := loadOpenSSL(); eng != nil {
			if debug {
				fmt.Fprintf(os.Stderr, "[engine] %s (%s)\n", eng.version, eng.path)
			}
			if pref == "openssl" {
				return eng.New
			}
			if nativeHashAvailable() {
				nativeAlgs := nativeAlgorithms()
				if cpuHasSHA512Ext() {
					// OpenSSL 4.x 在支持 SHA512 扩展的 CPU 上会走硬件汇编（vsha512rnds2），
					// 比 AVX2 快得多；SHA384/SHA512 交给 OpenSSL，其余继续用自研 AVX2。
					filtered := make([]string, 0, len(nativeAlgs))
					for _, a := range nativeAlgs {
						if a != "SHA384" && a != "SHA512" {
							filtered = append(filtered, a)
						}
					}
					nativeAlgs = filtered
				}
				if len(nativeAlgs) > 0 {
					if debug {
						fmt.Fprintf(os.Stderr, "[engine] %s 使用自研 AVX2 汇编，其余算法使用 OpenSSL\n", strings.Join(nativeAlgs, "/"))
					}
					useOpenSSLSHA512Ext := cpuHasSHA512Ext()
					return func(name string) (hashState, error) {
						if useOpenSSLSHA512Ext && (name == "SHA384" || name == "SHA512") {
							return eng.New(name)
						}
						if h := newNativeHash(name); h != nil {
							return &stdState{h}, nil
						}
						return eng.New(name)
					}
				}
			}
			return eng.New
		}
		if pref == "openssl" {
			return func(string) (hashState, error) {
				return nil, errors.New("未找到 libcrypto-4-x64.dll / libcrypto-3-x64.dll")
			}
		}
	}
	if debug {
		if nativeHashAvailable() {
			fmt.Fprintf(os.Stderr, "[engine] Go 标准库 + 自研 AVX2 %s 汇编\n", strings.Join(nativeAlgorithms(), "/"))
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
