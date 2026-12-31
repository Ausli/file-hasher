//go:build windows

// Win32 DLL/过程绑定、常量与结构体（GUI 专用）。

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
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

	srcCopy = 0x00CC0020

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
