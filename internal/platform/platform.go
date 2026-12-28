// Package platform 封装与操作系统相关的交互：终端样式/控制台、等待按键、
// 读取剪贴板文本、Windows 右键菜单安装。
//
// 其余包只依赖这里导出的、跨平台一致的 API（Windows 与 Unix 各有实现文件）。
package platform

// Style 是终端输出样式（语义化颜色，由各平台映射到控制台属性或 ANSI 转义序列）。
type Style int

const (
	StyleDefault Style = iota
	StyleCyan
	StyleGreen
	StyleRed
	StyleYellow
	StyleMatch // 命中剪贴板的高亮行
)
