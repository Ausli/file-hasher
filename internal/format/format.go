// Package format 提供展示层共用的格式化函数，命令行版与 Windows GUI 共用。
package format

import "fmt"

// FileSize 把字节数格式化为 "1.50 KB" 这样的可读文本（1024 进制，两位小数）。
func FileSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
