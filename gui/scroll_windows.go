//go:build windows

// 窗口滚动与尺寸自适应：屏幕工作区限制、滚动条同步、窗口定位。

package main

import "unsafe"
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
