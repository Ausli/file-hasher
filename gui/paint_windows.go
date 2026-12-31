//go:build windows

// GDI 绘制：双缓冲、圆角控件、文本、进度条与悬停/复制提示。

package main

import (
	"fmt"
	"unicode/utf16"
	"unsafe"
)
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
