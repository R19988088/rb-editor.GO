package ui

import (
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// toolbarClick 处理左侧面板的按钮 / 下拉 / 复选框 / 滑杆命中（P5：量化、7 种工具、
// 轨道选项、显示选项、底部缩放；数字/分母下拉与音量滑杆在 P6 自绘输入控件统一完善）。

func inRect(x, y float32, l, t, w, h float32) bool {
	return x >= l && x <= l+w && y >= t && y <= t+h
}

func (a *App) zoomStep(dir int) {
	z := a.zoomValue()
	if dir > 0 {
		z *= 1.25
	} else {
		z /= 1.25
	}
	if z < 0.25 {
		z = 0.25
	}
	if z > 4 {
		z = 4
	}
	a.State.Zoom = z
	chart.SetZoom(z)
}

func checkHitWidth(a *App, c *canvas, label string) float32 {
	st := c.textStyle(11, 400, render.Hex(0xc2cfe2))
	return 15 + 8 + a.measure(label, st)
}

func (a *App) toolbarClick(x, y float32) {
	if a.r == nil {
		return
	}
	c := newCanvas(a, a.r)
	m := a.tbLayout(c)
	if x >= tbW-c.bw || y < menuBarH || y >= c.h {
		return
	}
	// 底部缩放栏
	if y >= m.footY {
		const btnSize float32 = 22
		const zoomGap float32 = 6
		const bW float32 = 38
		groupW := btnSize + zoomGap + bW + zoomGap + btnSize
		gx := m.footW - 12 - groupW
		gy := m.footY + c.bw + 10
		if inRect(x, y, gx, gy, btnSize, btnSize) {
			a.zoomStep(-1)
			return
		}
		px := gx + btnSize + zoomGap + bW + zoomGap
		if inRect(x, y, px, gy, btnSize, btnSize) {
			a.zoomStep(1)
			return
		}
		return
	}

	secX := float32(12)
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	bx := secX + c.bw + 10
	bw := secW - 2*c.bw - 20
	d := a.tbDims(c)
	padTop, titleH := d.padTop, d.titleH
	rowQ, rowSeg, miniH, speedH := d.rowQ, d.rowSeg, d.miniH, d.speedH
	lhSub := d.lhSub
	h1, h2, h3, h4, h5 := d.h1, d.h2, d.h3, d.h4, d.h5

	ys := menuBarH + tbTopPad - a.tbScroll
	if d.hasMeter {
		if a.meterCardClick(x, y, ys, bx, bw, d) {
			return
		}
		ys += d.hMeter + tbCardGap
	}
	// ── 1. 量化 ──
	by := ys + padTop + titleH + 8
	ix, iy := bx+3+c.bw, by+3+c.bw
	iw := bw - 6 - 2*c.bw
	gap := float32(3)
	colW := (iw - 5*gap) / 6
	for i, q := range Quants {
		rx := ix + float32(i%6)*(colW+gap)
		ry := iy + float32(i/6)*(rowQ+gap)
		if inRect(x, y, rx, ry, colW, rowQ) {
			a.State.Quant = q
			return
		}
	}
	ys += h1 + tbCardGap

	// ── 2. 放置 ──
	by = ys + padTop + titleH + 8
	ix, iy = bx+3+c.bw, by+3+c.bw
	iw = bw - 6 - 2*c.bw
	colW = (iw - gap) / 2
	for i, it := range Tools {
		rx := ix + float32(i%2)*(colW+gap)
		ry := iy + float32(i/2)*(rowSeg+gap)
		if inRect(x, y, rx, ry, colW, rowSeg) {
			a.setTool(it.ID)
			return
		}
	}
	ys += h2 + tbCardGap

	// ── 3. 轨道 ──
	by = ys + padTop + titleH + 8
	if inRect(x, y, bx, by, checkHitWidth(a, c, "随机轨道"), tbCheckH) {
		v := !a.State.Place.Random
		a.patchPlace(chart.PlacementPatch{Random: &v})
		return
	}
	if inRect(x, y, bx, by+tbCheckH+tbRowGap, checkHitWidth(a, c, "Just Reflec 金色音符"), tbCheckH) {
		v := !a.State.Place.JustReflec
		a.patchPlace(chart.PlacementPatch{JustReflec: &v})
		return
	}
	mbY := by + 2*(tbCheckH+tbRowGap)
	if inRect(x, y, bx, mbY, bw, miniH) {
		a.reshuffle()
		return
	}
	ys += h3 + tbCardGap

	// ── 4. 下落 ──
	by = ys + padTop + titleH + 8
	spY := by + lhSub + 6
	divY := spY + speedH + 10
	// 分音下拉菜单（覆盖层，优先命中）
	if a.speedDenOpen {
		for _, it := range a.denItems {
			if inRect(x, y, it.r.L, it.r.T, it.r.W(), it.r.H()) {
				den := float64(it.den)
				a.patchPlace(chart.PlacementPatch{Den: &den})
				a.speedDenOpen = false
				return
			}
		}
		a.speedDenOpen = false
	}
	if inRect(x, y, a.speedInRect.L, a.speedInRect.T, a.speedInRect.W(), a.speedInRect.H()) {
		a.speedEdit = true
		a.speedText, _, _ = a.speedDisplay()
		return
	}
	if inRect(x, y, a.speedSelRect.L, a.speedSelRect.T, a.speedSelRect.W(), a.speedSelRect.H()) {
		a.speedDenOpen = !a.speedDenOpen
		return
	}
	if inRect(x, y, bx, divY+1+9, checkHitWidth(a, c, "直着下落（VO）"), tbCheckH) {
		v := !a.State.Place.Vo
		a.patchPlace(chart.PlacementPatch{Vo: &v})
		return
	}
	ys += h4 + tbCardGap

	// ── 5. 显示 ──
	by = ys + padTop + titleH + 8
	if inRect(x, y, bx, by, checkHitWidth(a, c, "小节线 / 量化线"), tbCheckH) {
		a.State.ShowGrid = !a.State.ShowGrid
		return
	}
	if inRect(x, y, bx, by+tbRowStepChk, checkHitWidth(a, c, "用绿色虚线表示随机音符"), tbCheckH) {
		a.State.ShowRandom = !a.State.ShowRandom
		return
	}
	if inRect(x, y, bx, by+2*tbRowStepChk, checkHitWidth(a, c, "TOP 0123 TOP 456 TOP"), tbCheckH) {
		a.State.SplitTop = !a.State.SplitTop
		return
	}
	ys += h5 + tbCardGap

	// ── 6. 音量（点击 / 拖动滑杆，1% 步进并持久化到设置）──
	if a.toolbarVolumeHit(x, y) {
		return
	}
	_ = d.h6
	_ = math.Abs(float64(x - y))
}
