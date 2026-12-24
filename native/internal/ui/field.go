package ui

import (
	"math"
	"strconv"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

func (a *App) drawField(c *canvas, g stageGeom) {
	view := a.newNoteView(g)
	scrollPx := float32(view.now * view.px)
	// 裁剪到 field 宽度 & stage 高度（stage overflow hidden 已在外层）
	// ── 1. field__bg：轨道底色 ──
	a.drawLaneBackground(c, g)

	// 音频波形/频谱曲线扩展到左右两侧整个谱面区域（位于网格与音符之下）
	a.drawWaveSides(c, g)

	// ── 2. field__grid：网格线 + 标尺 ──
	grid := c.snapRect(g.fieldL, g.fieldT+48, g.fieldW, g.fieldB-(g.fieldT+48))
	c.r.PushClip(grid)
	gridRes := chart.GridResult{}
	zoom := a.zoomValue()
	if a.State.ShowGrid {
		gridRes = a.buildGrid(g, zoom)
		for _, ln := range gridRes.Lines {
			y := g.bodyT + float32(ln.Y) + scrollPx
			var col render.Color
			switch ln.Kind {
			case "bar":
				col = rgba(255, 255, 255, 0.30)
			case "beat":
				col = rgba(160, 195, 235, 0.26)
			default:
				col = rgba(150, 180, 215, 0.16)
			}
			c.r.FillRect(rect(g.fieldL, y, g.fieldW, 1), col)
		}
	}
	c.r.PopClip()

	// ruler（z2，无底色，仅右边框与数字）
	if a.State.ShowGrid {
		rTop := c.snap(g.bodyT)
		rBot := c.snap(g.bodyT + g.bodyHState)
		c.r.FillRect(render.Rect{L: c.snap(g.fieldL+52) - c.bw, T: rTop, R: c.snap(g.fieldL + 52), B: rBot}, colLineSft)
		lhNum := c.monoLH(9)
		stNum := c.monoStyle(9, 400, render.Hex(0x93a1b8))
		stNum.Align = 2
		stNum.VAlign = 1
		c.r.PushClip(c.snapRect(g.fieldL, g.bodyT, 52, g.bodyHState))
		for _, b := range gridRes.Bars {
			y := g.bodyT + float32(b.Y) + scrollPx - lhNum/2 - 5
			c.text(strconv.Itoa(b.Num), render.Rect{L: g.fieldL, T: y, R: g.fieldL + 52 - c.bw - 5, B: y + lhNum}, stNum)
		}
		c.r.PopClip()
	}

	// 选中/拖拽的小节高亮（盖在轨道底色与网格线上、音符之下）
	a.drawBarSelection(c, g)

	// ── 3. wavecol ──
	a.drawWaveCol(c, g)

	// ── 4. SideTrack 头部（红/蓝） ──
	a.drawSide(c, g, chart.SideRed)
	a.drawSide(c, g, chart.SideBlue)

	// ── 5. Chain 连线（位于 BPM 线 / 连线之下、音符之下） ──
	a.drawChainLinks(c, view)

	// ── 6. BPM 变化横线 ──
	a.drawBpmLines(c, g, zoom)

	// ── 7. 反射连线（仅反射工具，z-index 1） ──
	a.drawLinks(c, view)

	// ── 8. 音符层（含长按 / Slide / 随机环 / 速度字 / 选中） ──
	a.drawNotes(c, view)

	// ── 9. Slide 创建跟随预览（z-index 3） ──
	a.drawSlidePreview(c, view)

	// ── 10. 判定线（z-index 4） ──
	a.drawJudge(c, g)

	// ── 11. 框选框（z-index 6）与悬停提示（z-index 40） ──
	a.drawBand(c, g)
	a.drawHoverTip(c, g)
}

func (a *App) buildGrid(g stageGeom, zoom float64) chart.GridResult {
	px := a.pxPerMs()
	now := a.State.Now
	// 与音符区域一致：可见场地 y∈[bodyT, hState] 对应 judgeY-(t-now)*px，按偏移动态换算时间范围。
	top := now + float64(g.judgeY-g.bodyT)/px
	bottom := now + float64(g.judgeY-g.hState)/px
	if bottom > top {
		bottom, top = top, bottom
	}
	pad := 24 / px
	from := bottom - pad
	to := top + pad
	margin := math.Max(1000, (to-from)*0.6)
	quant := float64(a.State.Quant)
	if quant <= 0 {
		quant = 16
	}
	endT := math.Max(a.State.EndTime, 1000)
	if a.State.Duration > endT {
		endT = a.State.Duration
	}
	return chart.BuildGrid(chart.GridOptions{
		Events:  a.State.BPMEvents,
		Meters:  a.State.Meters,
		Quant:   quant,
		Zoom:    zoom,
		From:    from - margin,
		To:      to + margin,
		JudgeY:  float64(g.judgeY - 48),
		PxPerMs: px,
		EndTime: endT,
	})
}

func (a *App) drawLaneBackground(c *canvas, g stageGeom) {
	layout := chart.LayoutClassic
	if a.State.SplitTop {
		layout = chart.LayoutSplit
	}
	redX := g.fieldL + float32(chart.SideX(chart.SideRed))
	blueX := g.fieldL + float32(chart.SideX(chart.SideBlue))
	y0 := g.bodyT
	h := g.fieldB - g.bodyT
	// 红侧
	a.drawSideLanesBg(c, g, chart.SideRed, redX, blueX, layout, y0, h)
	// 蓝侧
	a.drawSideLanesBg(c, g, chart.SideBlue, redX, blueX, layout, y0, h)
}

func (a *App) drawSideLanesBg(c *canvas, g stageGeom, side chart.Side, redX, blueX float32, layout chart.LaneLayout, y0, h float32) {
	baseX := redX
	if side == chart.SideBlue {
		baseX = blueX
	}
	// 顶组底色 + 左右 1px dashed 边框
	if layout == chart.LayoutClassic {
		gx := redX
		if side == chart.SideBlue {
			gx = blueX + 336
		}
		c.fillSnap(gx, y0, 144, h, rgba(255, 196, 81, 0.035))
		// 左右虚线边框：物理像素 3 on / 2 off，锚定在 body 顶部
		c.dashedVPhysical(gx, y0, y0+h, rgba(255, 196, 81, 0.16), true)
		c.dashedVPhysical(gx+144, y0, y0+h, rgba(255, 196, 81, 0.16), false)
	}
	// 上排 3 条
	for i := 0; i < 3; i++ {
		cx := baseX + float32(chart.TopLaneX(side, i, layout)-chart.SideX(side))
		c.drawLane(cx-24, y0, 48, h, rgba(255, 196, 81, 0.05), false)
	}
	// 主轨 7 条
	for i := 0; i < 7; i++ {
		cx := baseX + float32(chart.MainLaneX(side, i, layout)-chart.SideX(side))
		col := rgba(255, 255, 255, 0.008)
		if i%2 == 1 {
			col = rgba(255, 255, 255, 0.026)
		}
		c.drawLane(cx-24, y0, 48, h, col, true)
	}
	_ = g
}

func (c *canvas) drawLane(x, y, w, h float32, col render.Color, border bool) {
	c.fillSnap(x, y, w, h, col)
	if border {
		right := c.snap(x + w)
		top := c.snap(y)
		bot := c.snap(y + h)
		c.r.FillRect(render.Rect{L: right - c.bw, T: top, R: right, B: bot}, rgba(255, 255, 255, 0.06))
	}
}

// dashedVPhysical 绘制 1 物理像素宽的竖向虚线（3 on / 2 off 物理像素，锚定在 y0 的物理像素）。
// 用一条自定义虚线样式的 D2D DrawLine 绘制，替代逐物理行数百次 FillRect（旧实现每帧约 800+ 次调用）。
func (c *canvas) dashedVPhysical(x, y0, y1 float32, col render.Color, leftEdge bool) {
	var colPx int
	if leftEdge {
		colPx = int(math.Round(float64(x * c.scale)))
	} else {
		colPx = int(math.Round(float64((x)*c.scale))) - 1
	}
	row0 := int(math.Round(float64(y0 * c.scale)))
	row1 := int(math.Round(float64(y1 * c.scale)))
	if row1 <= row0 {
		return
	}
	c.r.DrawDashedVLinePhysical(float32(colPx)+0.5, float32(row0), float32(row1), col, c.scale, 3, 2)
}

func (a *App) drawWaveCol(c *canvas, g stageGeom) {
	x := g.fieldL + 546
	y := g.bodyT
	w := float32(84)
	h := g.bodyHState
	box := c.snapRect(x, y, w, h)
	// 背景 rgba(6,9,14,.45)
	c.r.FillRect(box, rgba(6, 9, 14, 0.45))
	// 左右边框 1 物理像素 #202b3c（在盒内）
	c.r.FillRect(render.Rect{L: box.L, T: box.T, R: box.L + c.bw, B: box.B}, colLine)
	c.r.FillRect(render.Rect{L: box.R - c.bw, T: box.T, R: box.R, B: box.B}, colLine)
	// 裁剪到内容区（padding box）
	inner := render.Rect{L: box.L + c.bw, T: box.T + c.bw, R: box.R - c.bw, B: box.B - c.bw}
	c.r.PushClip(inner)
	// 中线：canvas 坐标 center=42 → fillRect(41.5,0,1,H)，原点在 padding box 左上
	cx := x + c.bw + 41.5
	c.r.FillRect(rect(cx, y+c.bw, 1, h), rgba(120, 150, 180, 0.25))
	a.drawWaveCenter(c, g, inner)
	c.r.PopClip()

	// AUDIO 标签
	lblSt := c.textStyle(8, 400, render.Hex(0x4e6a86))
	const ls float32 = 1.28
	tw := c.trackedWidth("AUDIO", lblSt, ls)
	lhA := c.lhText("AUDIO", 8, 400)
	lblW := tw + 10
	lblH := lhA + 2
	centerX := x + c.bw + (w-2*c.bw)/2
	lblX := centerX - lblW/2
	lblY := y + 6
	c.roundBox(lblX, lblY, lblW, lblH, 3, render.Hex(0x0a1119))
	lblSt.VAlign = 1
	c.drawTracked("AUDIO", lblX+5, lblY+1, lhA, lblSt, ls, 0)
}

func (a *App) drawSide(c *canvas, g stageGeom, side chart.Side) {
	sideX := g.fieldL + float32(chart.SideX(side))
	const sideW float32 = 480
	fieldTop := g.fieldT

	// 头部背景箱（对齐物理像素）
	headBox := c.snapRect(sideX, fieldTop, sideW, 48)
	c.r.FillLinearGradient(headBox, headBox.L, headBox.T, headBox.L, headBox.B,
		render.Stop{Pos: 0, Color: render.Hex(0x18202d)},
		render.Stop{Pos: 1, Color: render.Hex(0x111823)},
	)
	// inset 0 2px 0 红/蓝
	accent := colRed
	if side == chart.SideBlue {
		accent = colBlue
	}
	c.r.PushClip(headBox)
	c.r.FillRect(render.Rect{L: sideX, T: fieldTop, R: sideX + sideW, B: fieldTop + 2}, accent)
	c.r.PopClip()
	// border-bottom 1 物理像素 #26334a
	c.r.FillRect(render.Rect{L: headBox.L, T: headBox.B - c.bw, R: headBox.R, B: headBox.B}, render.Hex(0x26334a))

	// 标题行：y=fieldTop+4，高14，padding 0 8，gap 6
	titleY := fieldTop + 4
	const titleH float32 = 14
	titleStyle := c.textStyle(9.5, 400, render.Hex(0x8b9bb2))
	const ls float32 = 0.95
	label := "1P · 红"
	if side == chart.SideBlue {
		label = "2P · 蓝"
	}
	tw := c.trackedWidth(label, titleStyle, ls)
	muteW, muteH := float32(18), float32(14)
	dotSize := float32(6)
	padX := float32(8)
	var dotX, textX, muteX float32
	if side == chart.SideRed {
		dotX = sideX + padX
		textX = dotX + dotSize + 6
		muteX = textX + tw + 6
	} else {
		muteX = sideX + sideW - padX - muteW
		textX = muteX - 6 - tw
		dotX = textX - 6 - dotSize
	}
	c.circle(dotX+dotSize/2, titleY+titleH/2, 3, accent)
	// 文本（带字距，含尾随间距占位）
	titleStyle.VAlign = 1
	c.drawTracked(label, textX, titleY, titleH, titleStyle, ls, 0)
	// 静音按钮
	soundOn := a.State.HitSound[side]
	fill := rgba(255, 255, 255, 0.04)
	border := render.Hex(0x2b3850)
	iconCol := render.Hex(0x9fb0c7)
	if !soundOn {
		fill = rgba(255, 120, 100, 0.12)
		border = rgba(255, 120, 100, 0.55)
		iconCol = render.Hex(0xff9b86)
	}
	c.roundBoxBorder(muteX, titleY, muteW, muteH, 4, fill, border, c.bw)
	c.drawSpeakerIcon(muteX+(muteW-11)/2, titleY+(muteH-11)/2, !soundOn, iconCol)

	// 轨道表头：y=fieldTop+18，高30
	lanesY := titleY + titleH
	cells := chart.LaneCells(side, a.laneLayout())
	cx := sideX
	for _, cell := range cells {
		if cell.K == "gap" {
			continue
		}
		w := float32(48)
		// 右边框 rgba(255,255,255,.05) 1 物理像素
		right := cx + w
		c.r.FillRect(render.Rect{
			L: c.snap(right) - c.bw, T: lanesY,
			R: c.snap(right), B: lanesY + 30,
		}, rgba(255, 255, 255, 0.05))
		if cell.K == "top" {
			st := c.textStyle(11, 400, rgba(255, 196, 81, 0.8))
			st.Tabular = true
			digit := strconv.Itoa(cell.I)
			dw := c.measure(digit, st)
			total := 13 + 4 + dw
			sx := cx + (w-total)/2
			c.r.DrawImageOpacity("topslot", rect(sx, lanesY+(30-13)/2, 13, 13), 0.9)
			st.VAlign = 1
			c.textLeft(digit, sx+17, lanesY, 30, st)
		} else {
			st := c.textStyle(11, 400, render.Hex(0x93a1b8))
			st.Tabular = true
			st.Align = 1
			st.VAlign = 1
			c.text(strconv.Itoa(cell.I), render.Rect{L: cx, T: lanesY, R: cx + w, B: lanesY + 30}, st)
		}
		cx += w
	}
}

func (a *App) laneLayout() chart.LaneLayout {
	if a.State.SplitTop {
		return chart.LayoutSplit
	}
	return chart.LayoutClassic
}

func (a *App) drawBpmLines(c *canvas, g stageGeom, zoom float64) {
	px := float32(a.pxPerMs())
	scrollPx := float32(a.State.Now * a.pxPerMs())
	for _, ev := range a.State.BPMEvents {
		y := g.fieldT + g.judgeY - float32(ev.Time)*px + scrollPx
		// 横线 2px 高，水平渐变
		c.r.FillLinearGradient(rect(g.fieldL, y, g.fieldW, 2), g.fieldL, y, g.fieldR, y,
			render.Stop{Pos: 0, Color: rgba(255, 196, 81, 0.95)},
			render.Stop{Pos: 0.45, Color: rgba(255, 196, 81, 0.55)},
			render.Stop{Pos: 1, Color: rgba(255, 196, 81, 0.25)},
		)
		// 标签
		txt := formatBpm(ev.Bpm)
		st := c.monoStyle(10, 600, render.Hex(0xffe1a3))
		tw := c.measure(txt, st)
		lw := tw + 10 + 2*c.bw
		const lhLine float32 = 15 // line-height: 1.5
		lh := lw * 0
		_ = lh
		lhBox := 2*c.bw + 2 + lhLine
		lx := g.fieldL + 3
		ly := y - 9
		// box-shadow 0 0 8px rgba(255,196,81,.18)
		c.r.FillRadialGradient(c.snapRect(lx-8, ly-8, lw+16, lhBox+16), lx+lw/2, ly+lhBox/2, lx+lw/2, ly+lhBox/2, lw/2+8, lhBox/2+8,
			render.Stop{Pos: 0, Color: rgba(255, 196, 81, 0.18)},
			render.Stop{Pos: 1, Color: rgba(255, 196, 81, 0)},
		)
		c.roundBoxBorder(lx, ly, lw, lhBox, 3, render.Hex(0x3a2a10), rgba(255, 196, 81, 0.75), c.bw)
		st.VAlign = 1
		c.textLeft(txt, lx+c.bw+5, ly+c.bw+1, lhLine, st)
	}
}

func formatBpm(v float64) string {
	if v == math.Trunc(v) {
		return strconv.Itoa(int(v))
	}
	return strconv.FormatFloat(v, 'g', 6, 64)
}

func (a *App) drawJudge(c *canvas, g stageGeom) {
	jy := g.fieldT + g.judgeY
	// 红色判定线：left=sideX(red)=66, width=1044, top=judgeY-1, height=2
	c.r.FillRect(rect(g.fieldL+66, jy-1, 1044, 2), render.Hex(0xff3b52))
	// 时间标签
	txt := formatTime(a.State.Now)
	st := c.monoStyle(9.5, 400, render.Hex(0xcfe3fb))
	tw := c.measure(txt, st)
	lh := c.monoLH(9.5)
	boxW := tw + 14 + 2*c.bw
	boxH := lh + 4 + 2*c.bw
	centerX := g.fieldL + 588
	bx := centerX - boxW/2
	by := jy - boxH/2
	c.roundBoxBorder(bx, by, boxW, boxH, 5, render.Hex(0x0b1220), render.Hex(0x2e3f57), c.bw)
	st.VAlign = 1
	c.textLeft(txt, bx+c.bw+7, by+c.bw+2, lh, st)
}
