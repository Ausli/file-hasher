package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// defaultAlgorithms 是未指定 -a 时的默认算法。
var defaultAlgorithms = []string{"MD5", "SHA256", "SHA512"}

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
			if !hashing.IsSupported(name) {
				return nil, fmt.Errorf("不支持的算法: %s（可选: %s）", part, strings.Join(hashing.Algorithms(), "、"))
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
		opts.algorithms = append([]string(nil), defaultAlgorithms...) // 默认：MD5 + SHA256 + SHA512
	}
	if opts.file == "" && !opts.help && !opts.installMenu && !opts.uninstallMenu {
		return nil, errors.New("缺少文件路径")
	}
	return opts, nil
}

func printHelp() {
	fmt.Printf(`用法: file-hasher <文件路径> [-a 算法列表] [-nopause] [-noclipboard] [-b 缓冲MB]

  默认算法: %s（各占一个线程并行计算）
  可选算法: %s，多个用逗号分隔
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
                             all            ＝「查看文件哈希（全部）」全部算法
  -uninstall-menu          移除 Windows 右键菜单

示例:
  file-hasher "D:\downloads\setup.exe"
  file-hasher -FilePath "D:\downloads\setup.exe"
  file-hasher "D:\downloads\setup.exe" -a %s
  file-hasher "D:\downloads\setup.exe" -a SHA256 -nopause
  file-hasher -install-menu            # 右键菜单设为「常规」
  file-hasher -install-menu all        # 改为「全部」（覆盖之前的配置）`,
		strings.Join(defaultAlgorithms, "、"),
		strings.Join(hashing.Algorithms(), "、"),
		strings.Join(hashing.Algorithms(), ","))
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
