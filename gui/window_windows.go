//go:build windows

// Win32 GDI 自绘窗口（无第三方依赖）：现代简洁风格，支持深/浅色主题、
// 圆角窗口（Win11）、逐项复制 / 全部复制按钮与悬停高亮。
//
// 按职责拆分：win32_windows.go（绑定/常量/结构体）、theme_windows.go
// （状态/主题/字体）、layout_windows.go（布局）、paint_windows.go（绘制）、
// scroll_windows.go（滚动）、本文件（交互、消息循环与窗口入口）。

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Ausli/file-hasher/internal/platform"
)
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
		if platform.WriteClipboardText(row.value) == nil {
			gCopied = "已复制 " + row.name
			startCopiedTimer(hwnd)
		}
	case id == -1:
		var sb strings.Builder
		for _, r := range gData.rows {
			sb.WriteString(r.name + ": " + r.value + "\r\n")
		}
		if platform.WriteClipboardText(strings.TrimRight(sb.String(), "\r\n")) == nil {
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
