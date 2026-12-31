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
	File          string
	Algorithms    []string
	NoPause       bool
	NoClipboard   bool
	InstallMenu   bool
	UninstallMenu bool
	MenuMode      string
	ChunkBytes    int
	Help          bool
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

// Parse 解析 args。兼容 PowerShell 版的命名参数（如右键注册表里的 `-FilePath "%1"`）：
// -FilePath / -Path / -FullName / -File 都等价于位置参数；大小写不敏感，也支持 -Name=value 写法。
func Parse(args []string, mode Mode) (*Options, error) {
	opts := &Options{ChunkBytes: defaultChunkBytes}
	loose := mode == Loose
	var rawAlgs []string

	setFile := func(v string) error {
		if opts.File != "" {
			if loose {
				return nil // GUI 兼容模式：重复文件取第一个
			}
			return fmt.Errorf("只能指定一个文件: %s", v)
		}
		opts.File = v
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
	} else {
		opts.Algorithms = hashing.DefaultAlgorithms() // 默认：MD5 + SHA256 + SHA512
	}
	if opts.File == "" {
		if loose || (!opts.Help && !opts.InstallMenu && !opts.UninstallMenu) {
			return nil, errors.New("缺少文件路径")
		}
	}
	return opts, nil
}
