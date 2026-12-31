//go:build windows

// 界面状态、主题配色、系统主题查询、字体与文本测量。

package main

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)
// ---------------------------------------------------------------- 界面状态

type button struct {
	rc    rect
	id    int // >=0: 复制该行；-1: 复制全部；-2: 关闭
	label string
}

type palette struct {
	bg, fg, muted, accent  uint32
	btnBg, btnHover, btnFg uint32
	divider, okFg, matchBg uint32
}

type fonts struct {
	title, ui, mono, btn uintptr
}

var (
	gData    displayData
	gScale   = 1.0
	gDark    bool
	gFonts   fonts
	gHover   = -1 // gButtons 下标，-1 无
	gCopied  string
	gButtons []button
	gRects   struct {
		title, path, meta, divider rect
		labels                     []rect
		values                     []rect
		clip                       rect
		bar                        rect
		copyAll, close             rect
		errRect                    rect
	}
	gValueLines  [][]string
	gClientH     int32 // 内容总高度（可能大于可视高度）
	gBaseClientW int32 // 窗口客户区宽度（含滚动条占位，不含窗口边框）
	gViewH       int32 // 当前可视高度（受屏幕工作区限制）
	gScrollY     int32 // 内容滚动偏移（0..gMaxScroll）
	gMaxScroll   int32
	gResultsCh   chan displayData
)

func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

func currentPalette() palette {
	if gDark {
		return palette{
			bg: rgb(0x1e, 0x1e, 0x1e), fg: rgb(0xf2, 0xf2, 0xf2),
			muted: rgb(0x9a, 0x9a, 0x9a), accent: rgb(0x7f, 0xb3, 0xff),
			btnBg: rgb(0x3a, 0x3a, 0x3a), btnHover: rgb(0x4c, 0x4c, 0x4c), btnFg: rgb(0xf2, 0xf2, 0xf2),
			divider: rgb(0x33, 0x33, 0x33), okFg: rgb(0x6c, 0xcb, 0x7a),
			matchBg: rgb(0x1e, 0x3a, 0x26),
		}
	}
	return palette{
		bg: rgb(0xfa, 0xfa, 0xfa), fg: rgb(0x1a, 0x1a, 0x1a),
		muted: rgb(0x6b, 0x6b, 0x6b), accent: rgb(0x1f, 0x6f, 0xeb),
		btnBg: rgb(0xe9, 0xe9, 0xe9), btnHover: rgb(0xd6, 0xd6, 0xd6), btnFg: rgb(0x1a, 0x1a, 0x1a),
		divider: rgb(0xe2, 0xe2, 0xe2), okFg: rgb(0x1a, 0x7f, 0x37),
		matchBg: rgb(0xe6, 0xf4, 0xea),
	}
}

// ---------------------------------------------------------------- 系统设置查询

// systemUsesDarkTheme 读注册表 AppsUseLightTheme（0 = 深色）。
func systemUsesDarkTheme() bool {
	path, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	val, _ := syscall.UTF16PtrFromString("AppsUseLightTheme")
	var v uint32
	var size uint32 = 4
	r, _, _ := procRegGetValueW.Call(0x80000001 /* HKCU */, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(val)),
		0x10 /* RRF_RT_REG_DWORD */, 0, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return v == 0
	}
	return false
}

// ---------------------------------------------------------------- 字体与测量

func initFonts() {
	s := gScale
	mk := func(px float64, weight int32, face string) uintptr {
		fp, _ := syscall.UTF16PtrFromString(face)
		h, _, _ := procCreateFontW.Call(
			uintptr(int32(-px*s)), 0, 0, 0,
			uintptr(weight), 0, 0, 0,
			defaultCharset, outDefaultPrecis, clipDefaultPrecis, cleartypeQuality,
			defaultPitch, uintptr(unsafe.Pointer(fp)))
		return h
	}
	gFonts.title = mk(19, fwSemibold, "Microsoft YaHei UI")
	gFonts.ui = mk(12.5, fwNormal, "Microsoft YaHei UI")
	gFonts.mono = mk(14.5, fwNormal, "Consolas")
	gFonts.btn = mk(12.5, fwMedium, "Microsoft YaHei UI")
}

func textWidth(hdc, font uintptr, text string) int32 {
	u := utf16.Encode([]rune(text))
	if len(u) == 0 {
		return 0
	}
	old, _, _ := procSelectObject.Call(hdc, font)
	var sz sizeStruct
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&sz)))
	procSelectObject.Call(hdc, old)
	return sz.Cx
}

func wrapString(s string, n int) []string {
	if n < 1 {
		n = 1
	}
	if len(s) <= n {
		return []string{s}
	}
	var out []string
	for len(s) > 0 {
		k := n
		if k > len(s) {
			k = len(s)
		}
		out = append(out, s[:k])
		s = s[k:]
	}
	return out
}
