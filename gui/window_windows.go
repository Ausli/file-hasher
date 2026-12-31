//go:build windows

// Win32 GDI 自绘窗口（无第三方依赖）：现代简洁风格，支持深/浅色主题、
// 圆角窗口（Win11）、逐项复制 / 全部复制按钮与悬停高亮。

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

func logErr(msg string) {
	if f, err := os.OpenFile(filepath.Join(os.TempDir(), "fh_gui_err.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, msg)
		f.Close()
	}
}

// ---------------------------------------------------------------- Win32 绑定

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
)

var (
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procCreateIcon                    = user32.NewProc("CreateIcon")
	procSetCursor                     = user32.NewProc("SetCursor")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procInvalidateRect                = user32.NewProc("InvalidateRect")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procGetDC                         = user32.NewProc("GetDC")
	procReleaseDC                     = user32.NewProc("ReleaseDC")
	procDrawTextW                     = user32.NewProc("DrawTextW")
	procFillRect                      = user32.NewProc("FillRect")
	procAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procTrackMouseEvent               = user32.NewProc("TrackMouseEvent")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procSetScrollInfo                 = user32.NewProc("SetScrollInfo")
	procOpenClipboard                 = user32.NewProc("OpenClipboard")
	procEmptyClipboard                = user32.NewProc("EmptyClipboard")
	procSetClipboardData              = user32.NewProc("SetClipboardData")
	procCloseClipboard                = user32.NewProc("CloseClipboard")

	procCreateFontW            = gdi32.NewProc("CreateFontW")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procRoundRect              = gdi32.NewProc("RoundRect")
	procGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
	procGetStockObject         = gdi32.NewProc("GetStockObject")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procSetViewportOrgEx       = gdi32.NewProc("SetViewportOrgEx")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")
	procGetLastError          = kernel32.NewProc("GetLastError")
	procGlobalAlloc           = kernel32.NewProc("GlobalAlloc")
	procGlobalLock            = kernel32.NewProc("GlobalLock")
	procGlobalUnlock          = kernel32.NewProc("GlobalUnlock")
	procRegGetValueW          = advapi32.NewProc("RegGetValueW")
)

const (
	wmDestroy     = 0x0002
	wmPaint       = 0x000F
	wmEraseBkgnd  = 0x0014
	wmSetCursor   = 0x0020
	wmSetIcon     = 0x0080
	wmKeyDown     = 0x0100
	wmTimer       = 0x0113
	wmVScroll     = 0x0115
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmMouseWheel  = 0x020A
	wmMouseLeave  = 0x02A3
	wmAppDone     = 0x8001 // 自定义消息：后台计算完成

	wsPopup   = 0x80000000
	wsCaption = 0x00C00000
	wsSysMenu = 0x00080000
	wsVScroll = 0x00200000

	sbVert = 1

	sbLineUp        = 0
	sbLineDown      = 1
	sbPageUp        = 2
	sbPageDown      = 3
	sbThumbPosition = 4
	sbThumbTrack    = 5
	sbTop           = 6
	sbBottom        = 7

	sifRange = 0x0001
	sifPage  = 0x0002
	sifPos   = 0x0004

	spiGetWorkArea = 0x0030

	swShow       = 5
	cwUseDefault = 0x80000000

	csHRedraw = 0x0002
	csVRedraw = 0x0001

	idcArrow = 32512
	idcHand  = 32649
	idiApp   = 32512

	vkEscape = 0x1B

	dtLeft        = 0x0000
	dtCenter      = 0x0001
	dtVCenter     = 0x0004
	dtWordBreak   = 0x0010
	dtSingleLine  = 0x0020
	dtCalcRect    = 0x0400
	dtNoPrefix    = 0x0800
	dtEndEllipsis = 0x8000

	transparent  = 1
	nullPenStock = 8

	fwNormal   = 400
	fwMedium   = 500
	fwSemibold = 600

	defaultCharset    = 1
	cleartypeQuality  = 5
	outDefaultPrecis  = 0
	clipDefaultPrecis = 0
	defaultPitch      = 0

	gmemMoveable  = 0x0002
	cfUnicodeText = 13
	srcCopy       = 0x00CC0020

	tmeLeave = 0x00000002

	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	smCxScreen  = 0
	smCyScreen  = 1
	smCxVScroll = 2
)

// ---------------------------------------------------------------- Win32 结构体

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type sizeStruct struct{ Cx, Cy int32 }

type msgStruct struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type scrollInfo struct {
	CbSize    uint32
	FMask     uint32
	NMin      int32
	NMax      int32
	NPage     uint32
	NPos      int32
	NTrackPos int32
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type trackMouseEvent struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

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

// ---------------------------------------------------------------- 布局

func measureTextRect(hdc, font uintptr, text string, rc *rect) {
	u := utf16.Encode([]rune(text))
	if len(u) == 0 {
		return
	}
	old, _, _ := procSelectObject.Call(hdc, font)
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(rc)), dtLeft|dtWordBreak|dtCalcRect|dtNoPrefix)
	procSelectObject.Call(hdc, old)
}

func layout(clientW int32, hdc uintptr) {
	s := gScale
	pad := int32(28 * s)
	right := clientW - pad

	if gData.errMsg != "" {
		layoutError(hdc, pad, right, s)
		return
	}

	y := int32(22 * s)
	gRects.title = rect{pad, y, right, y + int32(30*s)}
	y += int32(34 * s)
	gRects.path = rect{pad, y, right, y + int32(20*s)}
	y += int32(19 * s)
	gRects.meta = rect{pad, y, right, y + int32(20*s)}
	y += int32(24 * s)
	gRects.divider = rect{pad, y, right, y + 1}
	y += int32(16 * s)

	charW := textWidth(hdc, gFonts.mono, "0")
	if charW < 1 {
		charW = int32(8 * s)
	}
	availW := right - pad
	charsPerLine := int(availW / charW)
	if charsPerLine < 16 {
		charsPerLine = 16
	}

	gButtons = gButtons[:0]
	gRects.labels = gRects.labels[:0]
	gRects.values = gRects.values[:0]
	gValueLines = gValueLines[:0]

	btnW := int32(62 * s)
	btnH := int32(26 * s)
	labelH := int32(22 * s)
	lineH := int32(23 * s)

	if gData.computing {
		// 计算中：算法名 + 「计算中…」占位，无复制按钮
		for range gData.algos {
			gRects.labels = append(gRects.labels, rect{pad, y, right, y + labelH})
			y += labelH + int32(4*s)
			gValueLines = append(gValueLines, []string{"计算中…"})
			gRects.values = append(gRects.values, rect{pad, y, right, y + lineH})
			y += lineH + int32(16*s)
		}
		gRects.clip = rect{pad, y, right, y + int32(20*s)}
		y += int32(24 * s)
		gRects.bar = rect{pad, y, right, y + int32(10*s)}
		y += int32(22 * s)
	} else {
		gRects.bar = rect{}
		for i, r := range gData.rows {
			// 标签行：左侧算法名，右侧「复制」按钮
			gRects.labels = append(gRects.labels, rect{pad, y, right - btnW - int32(12*s), y + labelH})
			gButtons = append(gButtons, button{
				rc:    rect{right - btnW, y - int32(2*s), right, y - int32(2*s) + btnH},
				id:    i,
				label: "复制",
			})
			y += labelH + int32(4*s)
			// 哈希值（按宽度折行）
			lines := wrapString(r.value, charsPerLine)
			gValueLines = append(gValueLines, lines)
			valH := int32(len(lines)) * lineH
			gRects.values = append(gRects.values, rect{pad, y, right, y + valH})
			y += valH + int32(16*s)
		}

		if gData.clipNote != "" {
			gRects.clip = rect{pad, y, right, y + int32(20*s)}
			y += int32(24 * s)
		} else {
			gRects.clip = rect{}
		}
	}

	y += int32(2 * s)
	by := y
	bh := int32(32 * s)
	closeW := int32(72 * s)
	copyAllW := int32(92 * s)
	gRects.close = rect{right - closeW, by, right, by + bh}
	gRects.copyAll = rect{right - closeW - int32(10*s) - copyAllW, by, right - closeW - int32(10*s), by + bh}
	gButtons = append(gButtons,
		button{rc: gRects.copyAll, id: -1, label: "复制全部"},
		button{rc: gRects.close, id: -2, label: "关闭"},
	)
	y += bh + int32(22*s)
	gClientH = y
}

// layoutError 是错误模式的布局：大标题（fileName）+ 错误正文（自动折行）+ 「关闭」按钮。
func layoutError(hdc uintptr, pad, right int32, s float64) {
	y := int32(22 * s)
	gRects.title = rect{pad, y, right, y + int32(30*s)}
	y += int32(34 * s)

	rc := rect{pad, y, right, y + int32(40*s)}
	measureTextRect(hdc, gFonts.ui, gData.errMsg, &rc)
	gRects.errRect = rc
	y = rc.B + int32(20*s)

	gButtons = gButtons[:0]
	gRects.labels = gRects.labels[:0]
	gRects.values = gRects.values[:0]
	gValueLines = gValueLines[:0]
	gRects.clip = rect{}
	gRects.bar = rect{}
	gRects.copyAll = rect{}

	bh := int32(32 * s)
	closeW := int32(72 * s)
	gRects.close = rect{right - closeW, y, right, y + bh}
	gButtons = append(gButtons, button{rc: gRects.close, id: -2, label: "关闭"})
	y += bh + int32(22*s)
	gClientH = y
}

// ---------------------------------------------------------------- 绘制

func fillRect(hdc uintptr, rc rect, color uint32) {
	br, _, _ := procCreateSolidBrush.Call(uintptr(color))
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), br)
	procDeleteObject.Call(br)
}

func drawText(hdc, font uintptr, color uint32, rc rect, text string, flags uint32) {
	if text == "" {
		return
	}
	u := utf16.Encode([]rune(text))
	if len(u) == 0 {
		return
	}
	old, _, _ := procSelectObject.Call(hdc, font)
	procSetTextColor.Call(hdc, uintptr(color))
	procSetBkMode.Call(hdc, transparent)
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), uintptr(unsafe.Pointer(&rc)), uintptr(flags|dtNoPrefix))
	procSelectObject.Call(hdc, old)
}

func drawButton(hdc uintptr, b button, idx int, pal palette) {
	bg := pal.btnBg
	if gHover == idx {
		bg = pal.btnHover
	}
	br, _, _ := procCreateSolidBrush.Call(uintptr(bg))
	oldBrush, _, _ := procSelectObject.Call(hdc, br)
	nullPen, _, _ := procGetStockObject.Call(nullPenStock)
	oldPen, _, _ := procSelectObject.Call(hdc, nullPen)
	rad := uintptr(int32(8 * gScale))
	procRoundRect.Call(hdc, uintptr(b.rc.L), uintptr(b.rc.T), uintptr(b.rc.R), uintptr(b.rc.B), rad, rad)
	procSelectObject.Call(hdc, oldPen)
	procSelectObject.Call(hdc, oldBrush)
	procDeleteObject.Call(br)
	drawText(hdc, gFonts.btn, pal.btnFg, b.rc, b.label, dtCenter|dtVCenter|dtSingleLine)
}

func fillRoundRect(hdc uintptr, rc rect, color uint32) {
	rad := int32(10 * gScale)
	if h := rc.B - rc.T; rad > h {
		rad = h
	}
	if w := rc.R - rc.L; rad > w {
		rad = w
	}
	fillRoundRectEx(hdc, rc, rad, color)
}

func fillRoundRectEx(hdc uintptr, rc rect, ellipse int32, color uint32) {
	br, _, _ := procCreateSolidBrush.Call(uintptr(color))
	oldBrush, _, _ := procSelectObject.Call(hdc, br)
	nullPen, _, _ := procGetStockObject.Call(nullPenStock)
	oldPen, _, _ := procSelectObject.Call(hdc, nullPen)
	procRoundRect.Call(hdc, uintptr(rc.L), uintptr(rc.T), uintptr(rc.R), uintptr(rc.B), uintptr(ellipse), uintptr(ellipse))
	procSelectObject.Call(hdc, oldPen)
	procSelectObject.Call(hdc, oldBrush)
	procDeleteObject.Call(br)
}

// drawProgressBar 绘制进度条：圆角底槽 + 按百分比填充的强调色进度块。
func drawProgressBar(hdc uintptr, rc rect, pct int, pal palette) {
	if rc.R <= rc.L || rc.B <= rc.T {
		return
	}
	ellipse := rc.B - rc.T
	fillRoundRectEx(hdc, rc, ellipse, pal.divider)
	if pct <= 0 {
		return
	}
	w := int32(int64(rc.R-rc.L) * int64(pct) / 100)
	if w < ellipse {
		w = ellipse
	}
	if w > rc.R-rc.L {
		w = rc.R - rc.L
	}
	fillRoundRectEx(hdc, rect{rc.L, rc.T, rc.L + w, rc.B}, ellipse, pal.accent)
}

func paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var client rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	w := client.R - client.L
	h := client.B - client.T
	if w <= 0 || h <= 0 {
		return
	}

	// 双缓冲：先画到内存位图，再一次性 BitBlt 到窗口，
	// 避免点击复制 / 悬停变化引起的整窗重绘闪一下。
	memDC, _, _ := procCreateCompatibleDC.Call(hdc)
	if memDC == 0 {
		paintContent(hdc, client)
		return
	}
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	oldBmp, _, _ := procSelectObject.Call(memDC, bmp)

	paintContent(memDC, client)

	procBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, srcCopy)

	procSelectObject.Call(memDC, oldBmp)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(memDC)
}

// paintContent 把界面内容画到 hdc（由 paint 通过双缓冲调用）。
func paintContent(hdc uintptr, client rect) {
	pal := currentPalette()
	fillRect(hdc, client, pal.bg)

	// 滚动偏移：逻辑坐标整体上移 gScrollY（绘制区域仍由客户区裁剪）。
	if gScrollY != 0 {
		procSetViewportOrgEx.Call(hdc, 0, uintptr(uint32(-gScrollY)), 0)
	}

	if gData.errMsg != "" {
		// 错误模式：标题 + 错误正文（自动折行）+ 「关闭」按钮
		drawText(hdc, gFonts.title, pal.fg, gRects.title, gData.fileName, dtLeft|dtSingleLine|dtEndEllipsis)
		drawText(hdc, gFonts.ui, pal.fg, gRects.errRect, gData.errMsg, dtLeft|dtWordBreak)
		for i, b := range gButtons {
			drawButton(hdc, b, i, pal)
		}
		return
	}

	drawText(hdc, gFonts.title, pal.fg, gRects.title, gData.fileName, dtLeft|dtSingleLine|dtEndEllipsis)
	drawText(hdc, gFonts.ui, pal.muted, gRects.path, gData.path, dtLeft|dtSingleLine|dtEndEllipsis)
	drawText(hdc, gFonts.ui, pal.muted, gRects.meta, gData.sizeText+" · "+gData.timeText, dtLeft|dtSingleLine)
	fillRect(hdc, gRects.divider, pal.divider)

	lineH := int32(23 * gScale)
	if gData.computing {
		for i := range gRects.labels {
			drawText(hdc, gFonts.ui, pal.accent, gRects.labels[i], gData.algos[i], dtLeft|dtSingleLine)
			drawText(hdc, gFonts.mono, pal.muted, gRects.values[i], "计算中…", dtLeft|dtSingleLine)
		}
		pct := 0
		if gData.totalSize > 0 {
			pct = int(gProgress.Load() * 100 / gData.totalSize)
			if pct > 100 {
				pct = 100
			}
			if pct < 0 {
				pct = 0
			}
		}
		stage := currentStage()
		if stage == "" {
			stage = "正在计算"
		}
		drawText(hdc, gFonts.ui, pal.muted, gRects.clip, fmt.Sprintf("%s … %d%%", stage, pct), dtLeft|dtSingleLine|dtEndEllipsis)
		drawProgressBar(hdc, gRects.bar, pct, pal)
	} else {
		// 匹配剪贴板的行整行高亮（浅绿圆角底 + 绿色文字），未匹配的保持原样
		pad := int32(10 * gScale)
		for i, r := range gData.rows {
			if !r.matched {
				continue
			}
			bg := rect{
				gRects.labels[i].L - pad, gRects.labels[i].T - int32(6*gScale),
				gRects.values[i].R + pad, gRects.values[i].B + int32(6*gScale),
			}
			fillRoundRect(hdc, bg, pal.matchBg)
		}
		for i, r := range gData.rows {
			label := r.name
			labelCol := pal.accent
			valCol := pal.fg
			if r.matched {
				label += "  ✓ 与剪贴板一致"
				labelCol = pal.okFg
				valCol = pal.okFg
			}
			drawText(hdc, gFonts.ui, labelCol, gRects.labels[i], label, dtLeft|dtSingleLine)
			vr := gRects.values[i]
			for j, line := range gValueLines[i] {
				lrc := rect{vr.L, vr.T + int32(j)*lineH, vr.R, vr.T + int32(j+1)*lineH}
				drawText(hdc, gFonts.mono, valCol, lrc, line, dtLeft|dtSingleLine)
			}
		}

		if gData.clipNote != "" {
			col := pal.muted
			if gData.clipOK {
				col = pal.okFg
			}
			drawText(hdc, gFonts.ui, col, gRects.clip, gData.clipNote, dtLeft|dtSingleLine|dtEndEllipsis)
		}
	}

	for i, b := range gButtons {
		drawButton(hdc, b, i, pal)
	}

	if gCopied != "" {
		rc := rect{gRects.copyAll.L - int32(200*gScale), gRects.copyAll.T, gRects.copyAll.L - int32(10*gScale), gRects.copyAll.B}
		drawText(hdc, gFonts.ui, pal.okFg, rc, gCopied, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
}

// ---------------------------------------------------------------- 剪贴板

func uintptrToPointer(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func setClipboardText(hwnd uintptr, text string) bool {
	u := utf16.Encode([]rune(text))
	u = append(u, 0)
	if r, _, _ := procOpenClipboard.Call(hwnd); r == 0 {
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(u))*2)
	if h == 0 {
		return false
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return false
	}
	dst := unsafe.Slice((*uint16)(uintptrToPointer(p)), len(u))
	copy(dst, u)
	procGlobalUnlock.Call(h)
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		return false
	}
	return true
}

// ---------------------------------------------------------------- 交互

func hitButton(x, y int32) int {
	for i, b := range gButtons {
		if x >= b.rc.L && x < b.rc.R && y >= b.rc.T && y < b.rc.B {
			return i
		}
	}
	return -1
}

func activateButton(hwnd uintptr, idx int) {
	if idx < 0 || idx >= len(gButtons) {
		return
	}
	switch id := gButtons[idx].id; {
	case id >= 0 && id < len(gData.rows):
		row := gData.rows[id]
		if setClipboardText(hwnd, row.value) {
			gCopied = "已复制 " + row.name
			startCopiedTimer(hwnd)
		}
	case id == -1:
		var sb strings.Builder
		for _, r := range gData.rows {
			sb.WriteString(r.name + ": " + r.value + "\r\n")
		}
		if setClipboardText(hwnd, strings.TrimRight(sb.String(), "\r\n")) {
			gCopied = "已复制全部"
			startCopiedTimer(hwnd)
		}
	case id == -2:
		procDestroyWindow.Call(hwnd)
	}
	procInvalidateRect.Call(hwnd, 0, 0)
}

func startCopiedTimer(hwnd uintptr) {
	procSetTimer.Call(hwnd, 1, 1800, 0)
}

// ---------------------------------------------------------------- 滚动

func workArea() rect {
	var r rect
	if ok, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0); ok != 0 && r.R > r.L && r.B > r.T {
		return r
	}
	scrW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	return rect{0, 0, int32(scrW), int32(scrH)}
}

// maxClientHeight 返回窗口客户区允许的最大高度（不超过屏幕工作区，预留少量边距）。
func maxClientHeight() int32 {
	wa := workArea()
	rc := rect{0, 0, 100, 100}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), uintptr(wsPopup|wsCaption|wsSysMenu|wsVScroll), 0, 0)
	overhead := (rc.B - rc.T) - 100
	maxH := (wa.B - wa.T) - overhead - int32(12*gScale)
	minH := int32(260 * gScale)
	if maxH < minH {
		maxH = minH
	}
	return maxH
}

func scrollTo(hwnd uintptr, y int32) {
	if y < 0 {
		y = 0
	}
	if y > gMaxScroll {
		y = gMaxScroll
	}
	if y == gScrollY {
		return
	}
	gScrollY = y
	si := scrollInfo{
		CbSize: uint32(unsafe.Sizeof(scrollInfo{})),
		FMask:  sifPos,
		NPos:   y,
	}
	procSetScrollInfo.Call(hwnd, sbVert, uintptr(unsafe.Pointer(&si)), 1)
	procInvalidateRect.Call(hwnd, 0, 0)
}

func scrollBy(hwnd uintptr, dy int32) {
	scrollTo(hwnd, gScrollY+dy)
}

func handleVScroll(hwnd uintptr, wparam uintptr) {
	line := int32(48 * gScale)
	page := gViewH - line
	if page < line {
		page = line
	}
	switch wparam & 0xFFFF {
	case sbLineUp:
		scrollBy(hwnd, -line)
	case sbLineDown:
		scrollBy(hwnd, line)
	case sbPageUp:
		scrollBy(hwnd, -page)
	case sbPageDown:
		scrollBy(hwnd, page)
	case sbThumbPosition, sbThumbTrack:
		scrollTo(hwnd, int32(int16((wparam>>16)&0xFFFF)))
	case sbTop:
		scrollTo(hwnd, 0)
	case sbBottom:
		scrollTo(hwnd, gMaxScroll)
	}
}

// fitWindow 按内容高度决定窗口高度（超过屏幕工作区时启用垂直滚动），并同步滚动条。
func fitWindow(hwnd uintptr, baseClientW int32) {
	hdc, _, _ := procGetDC.Call(hwnd)
	defer procReleaseDC.Call(hwnd, hdc)

	sbW := int32(0)
	if r, _, _ := procGetSystemMetrics.Call(smCxVScroll); r > 0 {
		sbW = int32(r)
	}
	maxH := maxClientHeight()
	scrollbar := gMaxScroll > 0
	var viewH, usableW int32
	for i := 0; i < 4; i++ {
		usableW = baseClientW
		if scrollbar {
			usableW -= sbW
		}
		if usableW < 200 {
			usableW = 200
		}
		layout(usableW, hdc)
		viewH = gClientH
		if viewH > maxH {
			viewH = maxH
		}
		want := gClientH > viewH
		if want == scrollbar {
			break
		}
		scrollbar = want
	}
	// 用最终宽度重新布局一次，确保 gRects 与滚动条状态一致。
	usableW = baseClientW
	if scrollbar {
		usableW -= sbW
	}
	if usableW < 200 {
		usableW = 200
	}
	layout(usableW, hdc)
	viewH = gClientH
	if viewH > maxH {
		viewH = maxH
	}
	gViewH = viewH
	gMaxScroll = gClientH - viewH
	if gMaxScroll < 0 {
		gMaxScroll = 0
	}
	if gScrollY < 0 {
		gScrollY = 0
	}
	if gScrollY > gMaxScroll {
		gScrollY = gMaxScroll
	}
	nMax := gClientH - 1
	if nMax < 0 {
		nMax = 0
	}
	si := scrollInfo{
		CbSize: uint32(unsafe.Sizeof(scrollInfo{})),
		FMask:  sifRange | sifPage | sifPos,
		NMin:   0,
		NMax:   nMax,
		NPage:  uint32(viewH),
		NPos:   gScrollY,
	}
	procSetScrollInfo.Call(hwnd, sbVert, uintptr(unsafe.Pointer(&si)), 1)

	rc := rect{0, 0, baseClientW, viewH}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), uintptr(wsPopup|wsCaption|wsSysMenu|wsVScroll), 0, 0)
	var wr rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	procSetWindowPos.Call(hwnd, 0, uintptr(wr.L), uintptr(wr.T), uintptr(rc.R-rc.L), uintptr(rc.B-rc.T), swpNoZOrder|swpNoActivate)
	procInvalidateRect.Call(hwnd, 0, 0)
}

func clampToWorkArea(hwnd uintptr) {
	var wr rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	wa := workArea()
	w, h := wr.R-wr.L, wr.B-wr.T
	x, y := wr.L, wr.T
	if x+w > wa.R {
		x = wa.R - w
	}
	if y+h > wa.B {
		y = wa.B - h
	}
	if x < wa.L {
		x = wa.L
	}
	if y < wa.T {
		y = wa.T
	}
	if x != wr.L || y != wr.T {
		procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoZOrder|swpNoActivate)
	}
}

func wndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmPaint:
		paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmMouseMove:
		x := int32(int16(lparam & 0xFFFF))
		y := int32(int16((lparam>>16)&0xFFFF)) + gScrollY
		idx := hitButton(x, y)
		if idx != gHover {
			gHover = idx
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		tme := trackMouseEvent{CbSize: uint32(unsafe.Sizeof(trackMouseEvent{})), DwFlags: tmeLeave, HwndTrack: hwnd}
		procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0
	case wmMouseLeave:
		if gHover != -1 {
			gHover = -1
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonDown:
		x := int32(int16(lparam & 0xFFFF))
		y := int32(int16((lparam>>16)&0xFFFF)) + gScrollY
		activateButton(hwnd, hitButton(x, y))
		return 0
	case wmMouseWheel:
		delta := int32(int16((wparam >> 16) & 0xFFFF))
		if delta != 0 && gMaxScroll > 0 {
			step := delta * int32(64*gScale) / 120
			if step == 0 {
				if delta > 0 {
					step = int32(48 * gScale)
				} else {
					step = -int32(48 * gScale)
				}
			}
			scrollBy(hwnd, -step)
		}
		return 0
	case wmVScroll:
		handleVScroll(hwnd, wparam)
		return 0
	case wmSetCursor:
		if lparam&0xFFFF == 1 /* HTCLIENT */ && gHover >= 0 {
			c, _, _ := procLoadCursorW.Call(0, idcHand)
			procSetCursor.Call(c)
			return 1
		}
	case wmKeyDown:
		if wparam == vkEscape {
			procDestroyWindow.Call(hwnd)
		}
		return 0
	case wmTimer:
		if wparam == 2 {
			// 进度刷新（计算中）
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		procKillTimer.Call(hwnd, 1)
		gCopied = ""
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmAppDone:
		select {
		case d := <-gResultsCh:
			gData = d
			relayout(hwnd)
		default:
		}
		procKillTimer.Call(hwnd, 2)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
	return r
}

var gWndProc = syscall.NewCallback(wndProc)

// ---------------------------------------------------------------- 入口

// relayout 重新计算布局并调整窗口尺寸（后台计算完成、界面内容变化后调用）。
func relayout(hwnd uintptr) {
	fitWindow(hwnd, gBaseClientW)
	clampToWorkArea(hwnd)
}

func showWindow(initial displayData, compute func() displayData) {
	gData = initial
	gResultsCh = make(chan displayData, 1)

	procSetProcessDpiAwarenessContext.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 = -4
	dpi, _, _ := procGetDpiForSystem.Call()
	if dpi == 0 {
		dpi = 96
	}
	gScale = float64(dpi) / 96.0
	gDark = systemUsesDarkTheme()

	hinst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("FileHasherGUIWindow")
	winTitle := "文件哈希 — " + gData.fileName
	if gData.errMsg != "" {
		winTitle = "文件哈希"
	}
	titlePtr, _ := syscall.UTF16PtrFromString(winTitle)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	smallIcon, bigIcon := loadAppIcons()

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   gWndProc,
		HInstance:     hinst,
		HIcon:         bigIcon,
		HCursor:       cursor,
		LpszClassName: className,
		HIconSm:       smallIcon,
	}
	if r, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		le, _, _ := procGetLastError.Call()
		logErr(fmt.Sprintf("RegisterClassExW failed err=%d", le))
		return
	}

	style := uint32(wsPopup | wsCaption | wsSysMenu | wsVScroll)
	clientW := int32(680 * gScale)
	gBaseClientW = clientW
	gScrollY = 0
	gMaxScroll = 0

	rc := rect{0, 0, clientW, 200}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), uintptr(style), 0, 0)
	hwnd, _, _ := procCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(titlePtr)),
		uintptr(style), cwUseDefault, cwUseDefault,
		uintptr(rc.R-rc.L), uintptr(rc.B-rc.T), 0, 0, hinst, 0)
	if hwnd == 0 {
		le, _, _ := procGetLastError.Call()
		logErr(fmt.Sprintf("CreateWindowExW failed err=%d", le))
		return
	}

	initFonts()
	fitWindow(hwnd, gBaseClientW)
	var wr rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	winW := wr.R - wr.L
	winH := wr.B - wr.T
	wa := workArea()
	x := wa.L + (wa.R-wa.L-winW)/2
	y := wa.T + (wa.B-wa.T-winH)/2
	if x < wa.L {
		x = wa.L
	}
	if y < wa.T {
		y = wa.T
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), uintptr(winW), uintptr(winH), swpNoZOrder|swpNoActivate)

	// 标题栏 / 边框颜色跟随内容主题（Win11：DWMWA_BORDER_COLOR=34、
	// DWMWA_CAPTION_COLOR=35、DWMWA_TEXT_COLOR=36），去掉系统默认的蓝色标题栏。
	pal := currentPalette()
	caption := pal.bg
	procDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&caption)), 4)
	textCol := pal.fg
	procDwmSetWindowAttribute.Call(hwnd, 36, uintptr(unsafe.Pointer(&textCol)), 4)
	border := pal.divider
	procDwmSetWindowAttribute.Call(hwnd, 34, uintptr(unsafe.Pointer(&border)), 4)
	if gDark {
		v := uint32(1)
		procDwmSetWindowAttribute.Call(hwnd, 20 /* DWMWA_USE_IMMERSIVE_DARK_MODE */, uintptr(unsafe.Pointer(&v)), 4)
	}

	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)

	// 后台计算：算完后通过 PostMessage 通知窗口线程刷新界面（计算期间定时刷新进度）
	if compute != nil {
		go func() {
			d := compute()
			gResultsCh <- d
			procPostMessageW.Call(hwnd, wmAppDone, 0, 0)
		}()
		procSetTimer.Call(hwnd, 2, 100, 0)
	}

	var msg msgStruct
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	// 窗口销毁后直接退出进程，避免任何情况下残留无窗口的僵尸进程
	os.Exit(0)
}
