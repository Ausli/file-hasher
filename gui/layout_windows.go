//go:build windows

// 布局计算：按内容与窗口宽度计算各区域矩形与按钮位置。

package main

import (
	"unicode/utf16"
	"unsafe"
)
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
