// file-hasher —— 命令行 / 右键菜单查看文件哈希的小工具
//
// 设计要点：
//  1. 一次读盘：单读线程按 4 MB 分块读文件，把同一块广播给所有算法线程，
//     避免每个算法各读一遍文件，读与算重叠进行；读缓冲用固定数量的块循环复用（引用计数归还），
//     整份文件只分配固定几块内存。
//  2. 每个算法一个 goroutine，各自跑在一个 CPU 核心上（MD5/SHA-1/SHA-2 单文件无法拆块并行，
//     这是 Merkle–Damgård 结构决定的；能并行的只有“不同算法”）。
//  3. 哈希实现：Windows 上优先动态加载 OpenSSL 的汇编实现（libcrypto-4-x64.dll /
//     libcrypto-3-x64.dll 等，找到哪个用哪个）；SHA224/SHA256 在无 SHA-NI、有
//     AVX2+BMI2 的 amd64 CPU 上用自研/翻译的 AVX2 汇编（sha256_openssl_avx2_amd64.s），
//     SHA384/SHA512 在有 AVX2+BMI2 的 amd64 CPU 上用 AVX2 汇编
//     （sha512_openssl_avx2_amd64.s），其余情况退回 Go 标准库或 OpenSSL；
//     Linux / macOS 使用 Go 标准库 + 自研 AVX2 SHA-2（标准库内含 SHA-NI / ARMv8 SHA
//     等汇编实现，运行时自动选择）。
//  4. 默认计算 MD5、SHA256、SHA512，并自动读取剪贴板里的哈希文本进行比对、高亮一致项。
//  5. 原生可执行文件启动只需几毫秒。
package main

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var supportedAlgorithms = []string{"MD5", "SHA1", "SHA224", "SHA256", "SHA384", "SHA512"}

// 平台相关函数由 platform_windows.go / platform_unix.go 提供：
//
//	enableUTF8Console()        初始化终端编码
//	setColor(attr)             设置文字颜色（非终端时静默忽略）
//	stdoutIsConsole() bool     标准输出是否连着终端/控制台
//	waitForKey()               等待用户按键
//	readClipboardText()        读取剪贴板文本
//	newStateFactory()          创建哈希算法实例的工厂

const (
	attrDefault = 7
	attrCyan    = 11
	attrGreen   = 10
	attrRed     = 12
	attrYellow  = 14
	attrMatch   = 0xA0 // 黑字 + 亮绿底：命中剪贴板的那一行
)

func printLine(color uintptr, text string) {
	setColor(color)
	fmt.Println(text)
	setColor(attrDefault)
}

// pauseAtEnd 在终端窗口里默认停住，等用户按任意键再关闭窗口。
func pauseAtEnd() {
	fmt.Print("\n按任意键退出...")
	waitForKey()
	fmt.Println()
}

// ---------------------------------------------------------------- 剪贴板文本解析

type clipCandidate struct {
	algo    string // 归一化后的算法名；空字符串表示识别到了算法前缀但暂不支持
	rawAlgo string // 剪贴板里的原始写法
	hex     string // 大写十六进制
}

// 剪贴板解析全部用逐字节手写扫描，不用正则：
// 剪贴板文本长度不可控（可能是几 MB 的任意内容），Go 的 regexp 在这种模式上
// 扫 1 MB 要几百毫秒到几秒（实测病态输入可达 2 s），手写扫描是 O(n) 且常数极小。
//
// 格式与原来三条正则完全等价（ASCII 大小写不敏感）：
//   - 算法名 token：[A-Za-z][A-Za-z0-9_-]{1,15}，取最长的 2..16 字符
//   - 十六进制：连续的 [0-9a-fA-F]，至少 32 个；超过 128 个时取前 128 个（与原正则贪心上限一致）

func isAlgoTokenChar(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-'
}

func isASCIILetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func isHSpace(b byte) bool { return b == ' ' || b == '\t' }

// algoTokenBefore 从 end（不含）向前跳过空格/制表符，取出紧邻的算法名 token：
// 取以字母开头、由 [A-Za-z0-9_-] 组成、长度 2..16 的最长后缀（与正则贪心语义一致）。
// minStart 是本次搜索允许的最小起点（上一次匹配结束的位置，对应 FindAll 的非重叠规则）。
func algoTokenBefore(text string, end, minStart int) (raw string, start int, ok bool) {
	i := end - 1
	for i >= 0 && isHSpace(text[i]) {
		i--
	}
	if i < minStart || !isAlgoTokenChar(text[i]) {
		return "", 0, false
	}
	lo := i
	for lo > minStart && i-lo < 15 && isAlgoTokenChar(text[lo-1]) {
		lo--
	}
	for s := lo; s <= i; s++ {
		if n := i - s + 1; n >= 2 && n <= 16 && isASCIILetter(text[s]) {
			return text[s : i+1], s, true
		}
	}
	return "", 0, false
}

// hexRun 从 start 开始读连续的十六进制字符：至少 32 个才算命中，
// 连续超过 128 个时只取前 128 个（与正则 {32,128} 的贪心行为一致）。
func hexRun(text string, start int) (hex string, end int, ok bool) {
	j := start
	for j < len(text) && isHexDigit(text[j]) {
		j++
	}
	n := j - start
	if n < 32 {
		return "", 0, false
	}
	if n > 128 {
		n = 128
	}
	return text[start : start+n], start + n, true
}

// normalizeAlgoKey 把 SHA-256 / SHA2-256 / sha_256 之类统一成 SHA256
func normalizeAlgoKey(s string) string {
	k := strings.ToUpper(s)
	return strings.NewReplacer("-", "", "_", "", " ", "", ".", "").Replace(k)
}

func normalizeAlgoName(s string) (string, bool) {
	switch normalizeAlgoKey(s) {
	case "MD5":
		return "MD5", true
	case "SHA1", "SHA":
		return "SHA1", true
	case "SHA256", "SHA2256":
		return "SHA256", true
	case "SHA224", "SHA2224":
		return "SHA224", true
	case "SHA384", "SHA2384":
		return "SHA384", true
	case "SHA512", "SHA2512":
		return "SHA512", true
	}
	return "", false
}

func looksLikeUnsupportedHash(s string) bool {
	k := normalizeAlgoKey(s)
	for _, p := range []string{"SHA3", "SHA512224", "SHA512256", "KECCAK", "BLAKE", "SM3", "RIPEMD", "CRC", "XXH", "MD4", "MD2", "TIGER", "WHIRLPOOL", "GOST", "STREEBOG"} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

func algoFromHexLen(n int) string {
	switch n {
	case 32:
		return "MD5"
	case 40:
		return "SHA1"
	case 64:
		return "SHA256"
	case 56:
		return "SHA224"
	case 96:
		return "SHA384"
	case 128:
		return "SHA512"
	}
	return ""
}

// parseClipboardHashes 从剪贴板文本里找出所有可对比的哈希值。
// 支持：sha256:37b7… / sha256 = 37b7… / SHA256 (file) = 37b7… / 裸十六进制 / sha256sum 输出行。
func parseClipboardHashes(text string) []clipCandidate {
	var out []clipCandidate
	seen := make(map[string]bool)
	add := func(algo, rawAlgo, hex string) {
		hex = strings.ToUpper(hex)
		key := algo + "|" + hex
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, clipCandidate{algo: algo, rawAlgo: rawAlgo, hex: hex})
	}
	addRaw := func(raw, hex string) {
		if algo, ok := normalizeAlgoName(raw); ok {
			add(algo, raw, hex)
		} else if looksLikeUnsupportedHash(raw) {
			add("", raw, hex)
		}
	}

	const maxMatches = 32

	// 1) 全文里 "算法:哈希" / "算法=哈希" 形式（前后有其他文字也能认出来）
	searchStart := 0
	for pos, n := 0, 0; n < maxMatches; {
		if pos < searchStart {
			pos = searchStart
		}
		idx := strings.IndexAny(text[pos:], ":=")
		if idx < 0 {
			break
		}
		i := pos + idx
		pos = i + 1
		raw, _, ok := algoTokenBefore(text, i, searchStart)
		if !ok {
			continue
		}
		j := i + 1
		for j < len(text) && isHSpace(text[j]) {
			j++
		}
		hex, end, ok := hexRun(text, j)
		if !ok {
			continue
		}
		addRaw(raw, hex)
		n++
		searchStart = end
		pos = end
	}

	// 2) BSD / OpenSSL 风格 "SHA256 (文件名) = 哈希"
	searchStart = 0
	for pos, n := 0, 0; n < maxMatches; {
		if pos < searchStart {
			pos = searchStart
		}
		idx := strings.IndexByte(text[pos:], '=')
		if idx < 0 {
			break
		}
		eq := pos + idx
		pos = eq + 1
		k := eq - 1
		for k >= 0 && isHSpace(text[k]) {
			k--
		}
		if k < searchStart || text[k] != ')' {
			continue
		}
		// '(' 与 ')' 之间 0..512 个字符，且不能含 ')' 或换行
		lo := k - 513
		if lo < searchStart {
			lo = searchStart
		}
		if lo < 0 {
			lo = 0
		}
		segStart := lo
		for m := k - 1; m >= lo; m-- {
			c := text[m]
			if c == ')' || c == '\r' || c == '\n' {
				segStart = m + 1
				break
			}
		}
		// 在允许范围内找最靠左的、前面带合法算法名的 '('
		raw, open := "", -1
		for m := segStart; m < k; m++ {
			if text[m] != '(' {
				continue
			}
			if r, _, ok := algoTokenBefore(text, m, searchStart); ok {
				raw, open = r, m
				break
			}
		}
		if open < 0 {
			continue
		}
		j := eq + 1
		for j < len(text) && isHSpace(text[j]) {
			j++
		}
		hex, end, ok := hexRun(text, j)
		if !ok {
			continue
		}
		addRaw(raw, hex)
		n++
		searchStart = end
		pos = end
	}

	// 3) 行首十六进制（裸哈希，或 sha256sum 输出的 "哈希  文件名"）
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if len(line) < 32 {
			continue
		}
		i := 0
		for i < len(line) && isHSpace(line[i]) {
			i++
		}
		if i < len(line) && line[i] == '#' {
			for i < len(line) && line[i] == '#' {
				i++
			}
			for i < len(line) && isHSpace(line[i]) {
				i++
			}
		}
		j := i
		for j < len(line) && isHexDigit(line[j]) {
			j++
		}
		n := j - i
		if n < 32 || n > 128 {
			continue
		}
		if j < len(line) && !isHSpace(line[j]) {
			continue
		}
		if algo := algoFromHexLen(n); algo != "" {
			add(algo, "", line[i:j])
		}
	}
	return out
}

// ---------------------------------------------------------------- 哈希引擎（Go 标准库部分）

type hashState interface {
	Write(p []byte) error
	Sum() []byte // 调用后状态结束，只能调用一次
	Close()
}

type stdState struct{ h hash.Hash }

func (s *stdState) Write(p []byte) error { _, err := s.h.Write(p); return err }
func (s *stdState) Sum() []byte          { return s.h.Sum(nil) }
func (s *stdState) Close()               {}

func newStdState(name string) (hashState, error) {
	switch name {
	case "MD5":
		return &stdState{md5.New()}, nil
	case "SHA1":
		return &stdState{sha1.New()}, nil
	case "SHA224":
		return &stdState{sha256.New224()}, nil
	case "SHA256":
		return &stdState{sha256.New()}, nil
	case "SHA384":
		return &stdState{sha512.New384()}, nil
	case "SHA512":
		return &stdState{sha512.New()}, nil
	}
	return nil, fmt.Errorf("不支持的算法: %s", name)
}

// newNativeState：SHA224/SHA256 在无 SHA-NI、有 AVX2+BMI2 的 amd64 CPU 上用自研
// AVX2 汇编压缩函数；SHA384/SHA512 在有 AVX2+BMI2 的 amd64 CPU 上用自研 AVX2 汇编；
// 其余情况走 Go 标准库。
func newNativeState(name string) (hashState, error) {
	if h := newNativeHash(name); h != nil {
		return &stdState{h}, nil
	}
	return newStdState(name)
}

// ---------------------------------------------------------------- 核心计算

type algResult struct {
	name string
	hex  string
	err  error
}

type worker struct {
	name  string
	ch    chan *chunkBuf
	done  chan struct{}
	state hashState
	res   algResult
}

// chunkBuf 是读线程与工作线程之间传递的一块数据。
// 同一块会发给所有工作线程，最后一个用完的工作线程（refs 减到 0）把它还给缓冲池，
// 这样整份文件只分配固定几块内存，不再每块都 make 一个新的 4 MB 缓冲。
type chunkBuf struct {
	buf  []byte // 固定容量，供 io.ReadFull 读满
	data []byte // 本次实际读到的数据（buf[:n]）
	refs atomic.Int32
}

// computeHashes 单读线程 + 每算法一个工作线程：
// 读线程每读满一块就把同一份数据发给所有工作线程，再读下一块；
// 工作线程各自消费通道（容量 2，读线程最多领先约 2 块，内存有界）。
// 读缓冲用固定数量的块循环复用（refs 引用计数，归零回池），避免每块 4 MB 的反复分配与清零。
func computeHashes(path string, names []string, chunkSize int, newState func(string) (hashState, error)) ([]algResult, error) {
	if chunkSize <= 0 {
		return nil, fmt.Errorf("无效的缓冲大小: %d", chunkSize)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	workers := make([]*worker, 0, len(names))

	if len(names) == 0 {
		return []algResult{}, nil
	}

	// 先把所有算法的状态都创建好，再启动工作线程：
	// 任一算法创建失败时直接返回，不会留下阻塞在通道上的 goroutine。
	states := make([]hashState, 0, len(names))
	for _, name := range names {
		st, err := newState(name)
		if err != nil {
			for _, s := range states {
				s.Close()
			}
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		states = append(states, st)
	}

	// 读缓冲池：块数 = 通道容量 2 + 正在处理 1 + 正在读 1，读线程不会因为缺缓冲而空等。
	bufCount := 4
	freeBufs := make(chan *chunkBuf, bufCount)
	for i := 0; i < bufCount; i++ {
		freeBufs <- &chunkBuf{buf: make([]byte, chunkSize)}
	}

	for i, name := range names {
		w := &worker{
			name:  name,
			ch:    make(chan *chunkBuf, 2),
			done:  make(chan struct{}),
			state: states[i],
			res:   algResult{name: name},
		}
		workers = append(workers, w)
		go func(w *worker) {
			defer close(w.done)
			defer w.state.Close()
			for chunk := range w.ch {
				if w.res.err == nil {
					if werr := w.state.Write(chunk.data); werr != nil {
						w.res.err = werr
					}
				}
				// 出错也要归还缓冲，否则读线程会卡在缓冲池上
				if chunk.refs.Add(-1) == 0 {
					freeBufs <- chunk
				}
			}
			if w.res.err == nil {
				sum := w.state.Sum()
				if len(sum) == 0 {
					w.res.err = errors.New("计算失败")
				} else {
					w.res.hex = strings.ToUpper(hex.EncodeToString(sum))
				}
			}
		}(w)
	}

	// 单读线程：从池里取空闲缓冲读盘，发出去后由工作线程用完归还，不再每块新分配。
	var readErr error
	for {
		cb := <-freeBufs
		n, err := io.ReadFull(f, cb.buf)
		if n > 0 {
			cb.data = cb.buf[:n]
			cb.refs.Store(int32(len(workers)))
			for _, w := range workers {
				w.ch <- cb
			}
		} else {
			freeBufs <- cb // 没读到数据，缓冲直接还回去
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				readErr = err
			}
			break
		}
	}
	for _, w := range workers {
		close(w.ch)
	}

	results := make([]algResult, 0, len(workers))
	for _, w := range workers {
		<-w.done
		results = append(results, w.res)
	}
	return results, readErr
}

// ---------------------------------------------------------------- 参数与输出

type options struct {
	file          string
	algorithms    []string
	noPause       bool
	noClipboard   bool
	installMenu   bool
	uninstallMenu bool
	menuMode      string
	chunkBytes    int
	help          bool
}

func normalizeAlgorithms(raw []string) ([]string, error) {
	seen := make(map[string]bool)
	var out []string
	isSep := func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '，' || r == '；' || r == '、'
	}
	for _, item := range raw {
		for _, part := range strings.FieldsFunc(item, isSep) {
			name := strings.ToUpper(part)
			valid := false
			for _, s := range supportedAlgorithms {
				if s == name {
					valid = true
					break
				}
			}
			if !valid {
				return nil, fmt.Errorf("不支持的算法: %s（可选: %s）", part, strings.Join(supportedAlgorithms, "、"))
			}
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("未指定任何哈希算法")
	}
	return out, nil
}

func parseArgs(args []string) (*options, error) {
	opts := &options{chunkBytes: 4 << 20}
	var rawAlgs []string

	// 兼容 PowerShell 版的命名参数（如右键注册表里的 `-FilePath "%1"`）：
	// -FilePath / -Path / -FullName / -File 都等价于位置参数；大小写不敏感，也支持 -Name=value 写法。
	isFileFlag := func(l string) bool {
		switch l {
		case "-filepath", "--filepath", "-path", "--path", "-fullname", "--fullname", "-file", "--file":
			return true
		}
		return false
	}
	isAlgFlag := func(l string) bool {
		switch l {
		case "-a", "--a", "-algorithms", "--algorithms", "-algorithm", "--algorithm", "-hash", "--hash", "-hashes", "--hashes":
			return true
		}
		return false
	}
	isBufMBFlag := func(l string) bool {
		switch l {
		case "-b", "--b", "-buf", "--buf", "-buffer", "--buffer":
			return true
		}
		return false
	}
	setFile := func(v string) error {
		if opts.file != "" {
			return fmt.Errorf("只能指定一个文件: %s", v)
		}
		opts.file = v
		return nil
	}

	for i := 0; i < len(args); i++ {
		a := args[i]
		lower := strings.ToLower(a)
		switch {
		case lower == "-nopause" || lower == "--nopause":
			opts.noPause = true
		case lower == "-noclipboard" || lower == "--noclipboard" || lower == "-noclip":
			opts.noClipboard = true
		case lower == "-install-menu" || lower == "--install-menu" || lower == "-installmenu" || lower == "-install":
			opts.installMenu = true
			// 可选的模式参数：regular（默认）/ all
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				opts.menuMode = args[i]
			}
		case lower == "-uninstall-menu" || lower == "--uninstall-menu" || lower == "-uninstallmenu" || lower == "-uninstall":
			opts.uninstallMenu = true
		case isFileFlag(lower):
			if i+1 >= len(args) {
				return nil, fmt.Errorf("参数 %s 后面缺少文件路径", a)
			}
			i++
			if err := setFile(args[i]); err != nil {
				return nil, err
			}
		case isAlgFlag(lower):
			if i+1 >= len(args) {
				return nil, fmt.Errorf("参数 %s 后面缺少算法列表", a)
			}
			i++
			rawAlgs = append(rawAlgs, args[i])
		case isBufMBFlag(lower):
			if i+1 >= len(args) {
				return nil, fmt.Errorf("参数 %s 后面缺少缓冲大小（MB）", a)
			}
			i++
			mb, err := strconv.Atoi(args[i])
			if err != nil || mb < 1 || mb > 256 {
				return nil, fmt.Errorf("缓冲大小应为 1~256 的整数（MB）: %s", args[i])
			}
			opts.chunkBytes = mb << 20
		case lower == "-buffersize" || lower == "--buffersize":
			// 与 PowerShell 版 -BufferSize 一致，单位是字节
			if i+1 >= len(args) {
				return nil, fmt.Errorf("参数 %s 后面缺少缓冲大小（字节）", a)
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 4<<10 || n > 64<<20 {
				return nil, fmt.Errorf("缓冲大小应为 4KB~64MB 之间的字节数: %s", args[i])
			}
			opts.chunkBytes = n
		case strings.HasPrefix(a, "-") && strings.Contains(a, "="):
			name, v, _ := strings.Cut(a, "=")
			switch {
			case isFileFlag(strings.ToLower(name)):
				if err := setFile(v); err != nil {
					return nil, err
				}
			case isAlgFlag(strings.ToLower(name)):
				rawAlgs = append(rawAlgs, v)
			case strings.ToLower(name) == "-buffersize" || strings.ToLower(name) == "--buffersize":
				n, err := strconv.Atoi(v)
				if err != nil || n < 4<<10 || n > 64<<20 {
					return nil, fmt.Errorf("缓冲大小应为 4KB~64MB 之间的字节数: %s", v)
				}
				opts.chunkBytes = n
			default:
				return nil, fmt.Errorf("未知参数: %s（用 -h 查看用法）", a)
			}
		case lower == "-h" || lower == "-help" || lower == "--help" || lower == "/?":
			opts.help = true
		case strings.HasPrefix(a, "-") && a != "-" && opts.file == "":
			return nil, fmt.Errorf("未知参数: %s（用 -h 查看用法）", a)
		default:
			if err := setFile(a); err != nil {
				return nil, err
			}
		}
	}
	if len(rawAlgs) > 0 {
		algs, err := normalizeAlgorithms(rawAlgs)
		if err != nil {
			return nil, err
		}
		opts.algorithms = algs
	} else {
		opts.algorithms = []string{"MD5", "SHA256", "SHA512"} // 默认：MD5 + SHA256 + SHA512
	}
	if opts.file == "" && !opts.help && !opts.installMenu && !opts.uninstallMenu {
		return nil, errors.New("缺少文件路径")
	}
	return opts, nil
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

func printHelp() {
	fmt.Println(`用法: file-hasher <文件路径> [-a 算法列表] [-nopause] [-noclipboard] [-b 缓冲MB]

  默认算法: MD5、SHA256、SHA512（各占一个线程并行计算）
  可选算法: MD5、SHA1、SHA224、SHA256、SHA384、SHA512，多个用逗号分隔
  剪贴板对比: 自动读取剪贴板里的文本哈希并比对，一致的算法会在结果里高亮标出。
              支持 sha256:xxxx、sha256=xxxx、SHA256 (文件名) = xxxx、裸十六进制、
              sha256sum 输出行（"哈希  文件名"）等格式；剪贴板里出现了某个算法时
              会自动把它加入本次计算。
  -FilePath <路径>         文件路径（位置参数亦可）
  -a, -Algorithms <列表>   指定要计算的算法，如 -a SHA1,SHA256
  -nopause                 结束时不等待按键（脚本/命令行调用）
  -noclipboard             不读取剪贴板、不进行对比
  -b <MB>                  读缓冲大小，默认 4 MB
  -BufferSize <字节>       读缓冲大小（按字节计）
  -install-menu [模式]     安装/覆盖 Windows 右键菜单（单入口，二选一）：
                             regular（默认）＝「查看文件哈希（常规）」MD5+SHA256+SHA512
                             all            ＝「查看文件哈希（全部）」5 种算法全算
  -uninstall-menu          移除 Windows 右键菜单

示例:
  file-hasher "D:\downloads\setup.exe"
  file-hasher -FilePath "D:\downloads\setup.exe"
  file-hasher "D:\downloads\setup.exe" -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512
  file-hasher "D:\downloads\setup.exe" -a SHA256 -nopause
  file-hasher -install-menu            # 右键菜单设为「常规」
  file-hasher -install-menu all        # 改为「全部」（覆盖之前的配置）`)
}

func main() {
	os.Exit(run())
}

func hasNoPauseArg(args []string) bool {
	for _, a := range args {
		l := strings.ToLower(a)
		if l == "-nopause" || l == "--nopause" {
			return true
		}
	}
	return false
}

func run() int {
	start := time.Now()
	enableUTF8Console()

	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		printLine(attrRed, fmt.Sprintf("\n[错误] %s", err.Error()))
		printLine(attrYellow, "用法: file-hasher <文件路径> [-a 算法列表] [-nopause]，-h 查看完整帮助")
		// 参数错误也要停住，否则右键/双击时窗口一闪而过，看不到报错
		if !hasNoPauseArg(os.Args[1:]) && stdoutIsConsole() {
			pauseAtEnd()
		}
		return 1
	}
	if opts.help {
		printHelp()
		return 0
	}

	if opts.installMenu {
		msg, err := installMenu(opts.menuMode)
		if err != nil {
			printLine(attrRed, fmt.Sprintf("\n[错误] 安装右键菜单失败: %s", err.Error()))
			if !opts.noPause && stdoutIsConsole() {
				pauseAtEnd()
			}
			return 1
		}
		printLine(attrGreen, "\n✅ "+msg)
		if !opts.noPause && stdoutIsConsole() {
			pauseAtEnd()
		}
		return 0
	}
	if opts.uninstallMenu {
		msg, err := uninstallMenu()
		if err != nil {
			printLine(attrRed, fmt.Sprintf("\n[错误] 移除右键菜单失败: %s", err.Error()))
			if !opts.noPause && stdoutIsConsole() {
				pauseAtEnd()
			}
			return 1
		}
		printLine(attrGreen, "\n✅ "+msg)
		if !opts.noPause && stdoutIsConsole() {
			pauseAtEnd()
		}
		return 0
	}

	code := doWork(opts, start)
	if !opts.noPause && stdoutIsConsole() {
		pauseAtEnd()
	}
	return code
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func printClipboardReport(status string, cands []clipCandidate, computed map[string]string) {
	fmt.Println()
	setColor(attrCyan)
	fmt.Println("📋 剪贴板对比")
	setColor(attrDefault)

	if status != "" {
		setColor(attrYellow)
		fmt.Printf("   %s\n", status)
		setColor(attrDefault)
		return
	}
	for _, c := range cands {
		if c.algo == "" {
			setColor(attrYellow)
			fmt.Printf("   ⚠️  剪贴板里的 %s: 暂不支持该算法（支持 %s）\n", c.rawAlgo, strings.Join(supportedAlgorithms, "、"))
			setColor(attrDefault)
			continue
		}
		actual := computed[c.algo]
		if actual == "" {
			setColor(attrRed)
			fmt.Printf("   ❌ %s 无法对比（该算法计算失败）\n", c.algo)
			setColor(attrDefault)
			continue
		}
		if strings.EqualFold(actual, c.hex) {
			setColor(attrGreen)
			fmt.Printf("   ✅ %s 一致\n", c.algo)
			setColor(attrDefault)
		} else {
			setColor(attrRed)
			fmt.Printf("   ❌ %s 不一致（剪贴板: %s）\n", c.algo, c.hex)
			setColor(attrDefault)
		}
	}
}

func doWork(opts *options, start time.Time) int {
	info, err := os.Stat(opts.file)
	if err != nil || info.IsDir() {
		printLine(attrRed, fmt.Sprintf("\n[错误] 文件路径不存在或不是文件: %s", opts.file))
		return 1
	}
	absPath, err := filepath.Abs(opts.file)
	if err != nil {
		absPath = opts.file
	}

	// 先读剪贴板：里面的哈希文本会在算完后比对；若出现了某个算法（比如 sha256:xxxx）
	// 而默认/指定的算法列表里没有它，就自动补上一起算，保证能比出结果。
	var clipCands []clipCandidate
	clipStatus := ""
	if !opts.noClipboard {
		text, cerr := readClipboardText()
		if cerr != nil {
			clipStatus = fmt.Sprintf("剪贴板: %s，未做对比", cerr.Error())
		} else {
			clipCands = parseClipboardHashes(text)
			if len(clipCands) == 0 {
				clipStatus = "剪贴板里没有识别到哈希文本（支持 原始十六进制，或 sha256:xxxx 这类“算法:哈希”格式）"
			} else {
				for _, c := range clipCands {
					if c.algo != "" && !containsString(opts.algorithms, c.algo) {
						opts.algorithms = append(opts.algorithms, c.algo)
					}
				}
			}
		}
	}

	// 显示文件信息
	setColor(attrCyan)
	fmt.Printf("\n📁 文件信息\n════════════════════════════\n")
	fmt.Printf("名称:   %s\n", info.Name())
	fmt.Printf("路径:   %s\n", absPath)
	fmt.Printf("大小:   %s\n", formatFileSize(info.Size()))
	fmt.Printf("修改:   %s\n", info.ModTime().Format("2006-01-02 15:04:05"))
	fmt.Println()
	setColor(attrDefault)

	// 执行哈希计算
	printLine(attrCyan, fmt.Sprintf("🔍 开始计算哈希值（%s）...\n", strings.Join(opts.algorithms, "、")))
	results, readErr := computeHashes(absPath, opts.algorithms, opts.chunkBytes, newStateFactory())
	if readErr != nil {
		printLine(attrRed, fmt.Sprintf("\n[错误] 读取文件失败: %s", readErr.Error()))
		return 1
	}

	// 汇总计算结果，并找出与剪贴板一致的算法
	computed := make(map[string]string, len(results))
	matched := make(map[string]bool)
	for _, r := range results {
		if r.err == nil {
			computed[r.name] = strings.ToUpper(r.hex)
		}
	}
	for _, c := range clipCands {
		if c.algo != "" && computed[c.algo] != "" && strings.EqualFold(computed[c.algo], c.hex) {
			matched[c.algo] = true
		}
	}

	// 输出结果（与剪贴板一致的算法整行高亮）
	setColor(attrGreen)
	fmt.Println("🔒 哈希值结果")
	setColor(attrDefault)
	maxWidth := 0
	for _, r := range results {
		if len(r.name) > maxWidth {
			maxWidth = len(r.name)
		}
	}
	maxWidth += 2
	for _, r := range results {
		value := r.hex
		if r.err != nil {
			value = "错误: " + r.err.Error()
		}
		line := fmt.Sprintf("%-*s: %s", maxWidth, r.name, value)
		if matched[r.name] {
			setColor(attrMatch)
			fmt.Println(line + "  ✅ 与剪贴板一致")
			setColor(attrDefault)
		} else {
			fmt.Println(line)
		}
	}

	// 剪贴板对比小结
	if !opts.noClipboard {
		printClipboardReport(clipStatus, clipCands, computed)
	}

	fmt.Println()
	setColor(attrGreen)
	elapsed := time.Since(start).Seconds()
	fmt.Printf("✅ 计算完成 [耗时: %.2fs]\n", elapsed)
	setColor(attrDefault)
	return 0
}
