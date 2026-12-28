//go:build windows

// 窗口图标：内嵌自绘的 icon.ico（蓝底白色 # 符号），运行时从 ICO 数据创建 HICON。

package main

import (
	_ "embed"
	"encoding/binary"
	"unsafe"
)

//go:embed icon.ico
var iconData []byte

var procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")

// loadAppIcons 返回窗口小图标（任务栏/标题栏）与大图标。
func loadAppIcons() (small, big uintptr) {
	small = iconFromICO(iconData, 32)
	big = iconFromICO(iconData, 256)
	if big == 0 {
		big = iconFromICO(iconData, 48)
	}
	if small == 0 {
		small = big
	}
	return
}

// iconFromICO 在 ICO 数据中找尺寸最接近 size 的条目并创建 HICON。
// ICO 条目是 PNG 格式（Vista+），CreateIconFromResourceEx 传 cx/cy = 0 使用原尺寸。
func iconFromICO(data []byte, size int) uintptr {
	if len(data) < 6 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	best := -1
	bestScore := 1 << 30
	for i := 0; i < count; i++ {
		e := 6 + i*16
		if e+16 > len(data) {
			break
		}
		w := int(data[e])
		if w == 0 {
			w = 256
		}
		d := w - size
		if d < 0 {
			d = -d
		}
		if d < bestScore {
			bestScore = d
			best = i
		}
	}
	if best < 0 {
		return 0
	}
	e := 6 + best*16
	sz := int(binary.LittleEndian.Uint32(data[e+8 : e+12]))
	off := int(binary.LittleEndian.Uint32(data[e+12 : e+16]))
	if off < 0 || sz <= 0 || off+sz > len(data) {
		return 0
	}
	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&data[off])), uintptr(sz),
		1,          // fIcon
		0x00030000, // dwVer
		0, 0,       // cx, cy：PNG 数据传 0 使用原尺寸
		0,          // LR_DEFAULTCOLOR
	)
	return h
}
