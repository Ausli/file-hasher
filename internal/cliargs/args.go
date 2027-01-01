// Package cliargs 解析 file-hasher 的命令行参数，供命令行版与 Windows GUI 共用：
// 两者接受同一组文件、算法与剪贴板选项，区别只在严格程度：
//   - Strict：命令行版，未知参数、重复文件、缺文件均报错；
//   - Loose：GUI 兼容模式，忽略不认识的选项（右键菜单/旧参数不会导致 GUI 启动失败），
//     重复文件取第一个，缺少文件仍报错。
package cliargs

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// Options 是解析后的选项。
type Options struct {
	File          string   // 单文件模式的路径（也是 Files 的第一个元素）
	Files         []string // 位置参数/ -FilePath 按出现顺序收集；生成模式可多个，单文件模式校验后只允许一个
	Algorithms    []string
	AlgorithmsSet bool // 是否通过 -a 显式指定过算法
	NoPause       bool
	NoClipboard   bool
	InstallMenu   bool
	UninstallMenu bool
	MenuMode      string
	ChunkBytes    int
	Help          bool

	Generate  bool   // -g：多文件生成校验文件模式
	Check     bool   // -c <校验文件>：按校验文件逐项校验模式
	CheckFile string // -c 指定的校验文件
	Output    string // -o：生成模式的输出校验文件（空表示标准输出）
	Jobs      int    // -j：多文件并发数（0 表示自动）
}

// Mode 选择解析的严格程度。
type Mode int

const (
	// Strict 是命令行版的严格模式：未知参数、重复文件、缺文件都报错。
	Strict Mode = iota
	// Loose 是 GUI 的兼容模式：忽略不认识的选项，重复文件取第一个。
	Loose
)

const (
	defaultChunkBytes = 4 << 20
	minBufferSize     = 4 << 10
	maxBufferSize     = 64 << 20
)

func isFileFlag(l string) bool {
	switch l {
	case "-filepath", "--filepath", "-path", "--path", "-fullname", "--fullname", "-file", "--file":
		return true
	}
	return false
}

func isAlgFlag(l string) bool {
	switch l {
	case "-a", "--a", "-algorithms", "--algorithms", "-algorithm", "--algorithm", "-hash", "--hash", "-hashes", "--hashes":
		return true
	}
	return false
}

func isBufMBFlag(l string) bool {
	switch l {
	case "-b", "--b", "-buf", "--buf", "-buffer", "--buffer":
		return true
	}
	return false
}

func isBufferSizeFlag(l string) bool {
	return l == "-buffersize" || l == "--buffersize"
}

func isGenerateFlag(l string) bool {
	switch l {
	case "-g", "--g", "-gen", "--gen", "-generate", "--generate":
		return true
	}
	return false
}

func isCheckFlag(l string) bool {
	switch l {
	case "-c", "--c", "-check", "--check", "-verify", "--verify":
		return true
	}
	return false
}

func isOutputFlag(l string) bool {
	switch l {
	case "-o", "--o", "-out", "--out", "-output", "--output":
		return true
	}
	return false
}

func isJobsFlag(l string) bool {
	switch l {
	case "-j", "--j", "-jobs", "--jobs":
		return true
	}
	return false
}

func parseJobs(raw string) (int, bool) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 256 {
		return 0, false
	}
	return n, true
}

// Parse 解析 args。兼容 PowerShell 版的命名参数（如右键注册表里的 `-FilePath "%1"`）：
// -FilePath / -Path / -FullName / -File 都等价于位置参数；大小写不敏感，也支持 -Name=value 写法。
func Parse(args []string, mode Mode) (*Options, error) {
	opts := &Options{ChunkBytes: defaultChunkBytes}
	loose := mode == Loose
	var rawAlgs []string

	setFile := func(v string) error {
		if len(opts.Files) > 0 && loose {
			return nil // GUI 兼容模式：重复文件取第一个
		}
		if opts.File == "" {
			opts.File = v
		}
		opts.Files = append(opts.Files, v)
		return nil
	}
	setCheckFile := func(v string) error {
		if v == "" {
			return errors.New("校验文件路径不能为空")
		}
		if opts.CheckFile != "" {
			return fmt.Errorf("只能指定一个校验文件: %s", v)
		}
		opts.Check = true
		opts.CheckFile = v
		return nil
	}
	setOutput := func(v string) error {
		if v == "" {
			return errors.New("输出文件路径不能为空")
		}
		if opts.Output != "" {
			return fmt.Errorf("只能指定一个输出文件: %s", v)
		}
		opts.Output = v
		return nil
	}
	setBufBytes := func(raw string) error {
		n, err := strconv.Atoi(raw)
		if err != nil || n < minBufferSize || n > maxBufferSize {
			if loose {
				return nil
			}
			return fmt.Errorf("缓冲大小应为 4KB~64MB 之间的字节数: %s", raw)
		}
		opts.ChunkBytes = n
		return nil
	}

	for i := 0; i < len(args); i++ {
		a := args[i]
		lower := strings.ToLower(a)
		switch {
		case lower == "-nopause" || lower == "--nopause":
			opts.NoPause = true
		case lower == "-noclipboard" || lower == "--noclipboard" || lower == "-noclip":
			opts.NoClipboard = true
		case lower == "-install-menu" || lower == "--install-menu" || lower == "-installmenu" || lower == "-install":
			opts.InstallMenu = true
			// 可选的模式参数：regular（默认）/ all
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				opts.MenuMode = args[i]
			}
		case lower == "-uninstall-menu" || lower == "--uninstall-menu" || lower == "-uninstallmenu" || lower == "-uninstall":
			opts.UninstallMenu = true
		case isGenerateFlag(lower):
			if !loose {
				opts.Generate = true
			}
		case isCheckFlag(lower):
			if i+1 >= len(args) {
				if loose {
					continue
				}
				return nil, fmt.Errorf("参数 %s 后面缺少校验文件路径", a)
			}
			i++
			if !loose {
				if err := setCheckFile(args[i]); err != nil {
					return nil, err
				}
			}
		case isOutputFlag(lower):
			if i+1 >= len(args) {
				if loose {
					continue
				}
				return nil, fmt.Errorf("参数 %s 后面缺少输出文件路径", a)
			}
			i++
			if !loose {
				if err := setOutput(args[i]); err != nil {
					return nil, err
				}
			}
		case isJobsFlag(lower):
			if i+1 >= len(args) {
				if loose {
					continue
				}
				return nil, fmt.Errorf("参数 %s 后面缺少并发数", a)
			}
			i++
			n, ok := parseJobs(args[i])
			if !ok {
				if loose {
					continue
				}
				return nil, fmt.Errorf("并发数应为 1~256 的整数: %s", args[i])
			}
			if !loose {
				opts.Jobs = n
			}
		case isFileFlag(lower):
			if i+1 >= len(args) {
				if loose {
					continue
				}
				return nil, fmt.Errorf("参数 %s 后面缺少文件路径", a)
			}
			i++
			if err := setFile(args[i]); err != nil {
				return nil, err
			}
		case isAlgFlag(lower):
			if i+1 >= len(args) {
				if loose {
					continue
				}
				return nil, fmt.Errorf("参数 %s 后面缺少算法列表", a)
			}
			i++
			rawAlgs = append(rawAlgs, args[i])
		case isBufMBFlag(lower):
			if i+1 >= len(args) {
				if loose {
					continue
				}
				return nil, fmt.Errorf("参数 %s 后面缺少缓冲大小（MB）", a)
			}
			i++
			mb, err := strconv.Atoi(args[i])
			if err != nil || mb < 1 || mb > 256 {
				if loose {
					continue
				}
				return nil, fmt.Errorf("缓冲大小应为 1~256 的整数（MB）: %s", args[i])
			}
			opts.ChunkBytes = mb << 20
		case isBufferSizeFlag(lower):
			// 与 PowerShell 版 -BufferSize 一致，单位是字节
			if i+1 >= len(args) {
				if loose {
					continue
				}
				return nil, fmt.Errorf("参数 %s 后面缺少缓冲大小（字节）", a)
			}
			i++
			if err := setBufBytes(args[i]); err != nil {
				return nil, err
			}
		case strings.HasPrefix(a, "-") && strings.Contains(a, "="):
			name, v, _ := strings.Cut(a, "=")
			switch {
			case isFileFlag(strings.ToLower(name)):
				if err := setFile(v); err != nil {
					return nil, err
				}
			case isAlgFlag(strings.ToLower(name)):
				rawAlgs = append(rawAlgs, v)
			case isBufferSizeFlag(strings.ToLower(name)):
				if err := setBufBytes(v); err != nil {
					return nil, err
				}
			case isCheckFlag(strings.ToLower(name)):
				if !loose {
					if err := setCheckFile(v); err != nil {
						return nil, err
					}
				}
			case isOutputFlag(strings.ToLower(name)):
				if !loose {
					if err := setOutput(v); err != nil {
						return nil, err
					}
				}
			case isJobsFlag(strings.ToLower(name)):
				n, ok := parseJobs(v)
				if !ok {
					if !loose {
						return nil, fmt.Errorf("并发数应为 1~256 的整数: %s", v)
					}
				} else if !loose {
					opts.Jobs = n
				}
			default:
				if !loose {
					return nil, fmt.Errorf("未知参数: %s（用 -h 查看用法）", a)
				}
			}
		case lower == "-h" || lower == "-help" || lower == "--help" || lower == "/?":
			opts.Help = true
		case strings.HasPrefix(a, "-") && a != "-":
			if !loose {
				return nil, fmt.Errorf("未知参数: %s（用 -h 查看用法）", a)
			}
			// GUI 兼容模式：忽略不认识的选项
		default:
			if err := setFile(a); err != nil {
				return nil, err
			}
		}
	}

	if len(rawAlgs) > 0 {
		algs, err := hashing.NormalizeAlgorithmList(rawAlgs)
		if err != nil {
			return nil, err
		}
		opts.Algorithms = algs
		opts.AlgorithmsSet = true
	} else {
		opts.Algorithms = hashing.DefaultAlgorithms() // 默认：MD5 + SHA256 + SHA512
	}
	if opts.Generate && opts.Check {
		return nil, errors.New("生成校验模式（-g）与校验模式（-c）不能同时使用")
	}
	if opts.Output != "" && !opts.Generate {
		return nil, errors.New("参数 -o 只能与生成校验模式（-g）一起使用")
	}
	if opts.Generate {
		if !opts.AlgorithmsSet {
			opts.Algorithms = []string{"SHA256"}
		}
		if len(opts.Algorithms) != 1 {
			return nil, errors.New("生成校验模式只支持单个算法（用 -a 指定，默认 SHA256）")
		}
	}
	if opts.Check && opts.AlgorithmsSet && len(opts.Algorithms) != 1 {
		return nil, errors.New("校验模式 -a 只支持指定一个算法（用于无算法前缀的清单行）")
	}
	if opts.Help {
		return opts, nil
	}
	switch {
	case opts.Generate:
		if len(opts.Files) == 0 {
			return nil, errors.New("生成校验模式需要至少一个文件或目录")
		}
	case opts.Check:
		if len(opts.Files) > 0 {
			return nil, fmt.Errorf("校验模式不接受额外文件参数: %s", opts.Files[0])
		}
	default:
		if len(opts.Files) == 0 {
			if loose || (!opts.Help && !opts.InstallMenu && !opts.UninstallMenu) {
				return nil, errors.New("缺少文件路径")
			}
		} else if !loose && len(opts.Files) > 1 {
			return nil, fmt.Errorf("只能指定一个文件: %s", opts.Files[1])
		}
	}
	return opts, nil
}
