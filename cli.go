package main

import (
	"fmt"
	"strings"

	"github.com/Ausli/file-hasher/internal/cliargs"
	"github.com/Ausli/file-hasher/internal/hashing"
)

// options 复用共享参数解析包的结果类型，字段定义见 internal/cliargs。
type options = cliargs.Options

// parseArgs 以命令行版的严格模式解析参数。
func parseArgs(args []string) (*options, error) {
	return cliargs.Parse(args, cliargs.Strict)
}

func printHelp() {
	fmt.Printf(`用法: file-hasher <文件路径> [-a 算法列表] [-nopause] [-noclipboard] [-b 缓冲MB]

  默认算法: %s（各占一个线程并行计算）
  可选算法: %s，多个用逗号分隔（CRC32 为非加密校验，仅用于完整性检查）
  剪贴板对比: 自动读取剪贴板里的文本哈希并比对，一致的算法会在结果里高亮标出。
              支持 sha256:xxxx、sha256=xxxx、SHA256 (文件名) = xxxx、裸十六进制、
              sha256sum 输出行（"哈希  文件名"）等格式；CRC32 需带算法前缀（如 crc32:xxxxxxxx），
              不支持裸 8 位十六进制。SHA3-224/256/384/512、BLAKE3 与 SHA-2 同长度，裸十六进制
              按长度从最常见算法开始依次匹配（SHA-2 → SHA-3 → BLAKE3，命中即停），也可带算法
              前缀（如 sha3-256:xxxxxxxx、blake3:xxxxxxxx）或由 -a 指定。
              剪贴板里带前缀但未计算的算法会自动加入本次计算。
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
		strings.Join(hashing.DefaultAlgorithms(), "、"),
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
