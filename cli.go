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
	fmt.Printf(`用法:
  file-hasher <文件路径> [选项]                单文件哈希 + 剪贴板比对
  file-hasher -g [选项] <文件或目录>...         生成校验文件（默认 SHA256）
  file-hasher -c <校验文件> [选项]              按校验文件逐文件校验

  单文件默认算法: %s（各占一个线程并行计算）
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
                           -g 生成模式：默认 SHA256；可指定多个算法（每个文件一次读取并行计算全部算法）
                           -c 校验模式：可选，用于没有算法前缀的清单行（默认按摘要长度推断 SHA-2）
  -g, -generate            生成校验文件模式：支持多个文件参数，目录会递归遍历
                           默认写标准输出（纯清单文本，可直接重定向）；-o 指定输出文件
                           相对路径以输出文件所在目录为基准（写标准输出时以当前目录为基准）
  -c, -check <校验文件>    校验模式：按清单逐项核对，全部通过退出码 0，否则 1
                           支持 sha256sum 风格（<哈希>  <文件名> / *<文件名>）与
                           BSD/OpenSSL 标签风格（ALGO (<文件名>) = <哈希>）
                           相对路径相对校验文件所在目录解析
  -o, -output <路径>       生成模式输出文件路径（UTF-8、LF；建议 Windows 用 -o 避免 PowerShell 重定向编码问题）
  -j, -jobs <N>            多文件并发数（1~256，默认 min(CPU核数, 8)）
  -nopause                 结束时不等待按键（脚本/命令行调用）
  -noclipboard             不读取剪贴板、不进行对比（单文件模式）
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
  file-hasher -g . -o SHA256SUMS                      # 递归当前目录生成 SHA256 校验文件
  file-hasher -g a.zip b.zip -o SHA256SUMS             # 多文件生成校验文件
  file-hasher -g a.zip b.zip -a BLAKE3 -o BLAKE3SUMS    # 非 SHA-2 算法写成标签格式
  file-hasher -g dir -a MD5,SHA256,SHA512 -o CHECKSUMS # 一次读取生成多算法清单（每文件每算法一行）
  file-hasher -c SHA256SUMS                            # 按清单逐文件校验（退出码 0=全过，1=有失败）
  file-hasher -c SHA256SUMS -j 8 -nopause
  file-hasher -g dir -a SHA256 -o SHA256SUMS           # 标准 sha256sum 格式，外部 sha256sum -c 也可复核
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
