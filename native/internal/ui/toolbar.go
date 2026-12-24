package ui

import (
	"math"
	"time"

	"rbeditor/internal/render"
)

const tbW float32 = 250

// 工具栏统一的垂直节奏：卡片间距与卡片内行间距都固定为 8 CSS px。
const (
	tbTopPad     float32 = 12
	tbCardGap    float32 = 8
	tbRowGap     float32 = 8
	tbCheckH     float32 = 15
	tbRowStepChk         = tbCheckH + tbRowGap
	tbVolRow     float32 = 20
	tbRowStepVol         = tbVolRow + tbRowGap
)

type tbDims struct {
	padTop, titleH              float32
	lhQ, lhSub, lhMini, lhSlash float32
	rowQ, quantH, rowSeg, segH  float32
	miniH, speedH               float32
	h1, h2, h3, h4, h5, h6      float32
	// 拍号卡（选中小节线时出现在工具栏顶部）
	hasMeter   bool
	lhMeterLbl float32
	meterInH   float32
	hMeter     float32
}

// tbDims 计算所有工具栏卡片的内部尺寸与高度；绘制、布局、命中测试均复用同一份数值，
// 避免行距/卡片高度在三处重复计算造成偏差。
func (a *App) tbDims(c *canvas) tbDims {
	d := tbDims{
		padTop:  c.bw + 10,
		titleH:  c.lhText("量化", 9.5, 700),
		lhQ:     c.lhText("1/16", 9.5, 400),
		lhSub:   c.lhText("下落速度", 9.5, 400),
		lhMini:  c.lhText("重新随机", 10.5, 400),
		lhSlash: c.lhText("/", 16, 400),
		speedH:  34,
	}
	d.rowQ = 10 + d.lhQ
	d.quantH = 6 + 2*c.bw + 2*d.rowQ + 3
	d.rowSeg = 12 + 15
	d.segH = 6 + 2*c.bw + 4*d.rowSeg + 3*3
	d.miniH = 2*c.bw + 12 + d.lhMini

	d.h1 = d.padTop + d.titleH + 8 + d.quantH + d.padTop
	d.h2 = d.padTop + d.titleH + 8 + d.segH + d.padTop
	d.h3 = d.padTop + d.titleH + 8 + 2*tbCheckH + 2*tbRowGap + d.miniH + d.padTop
	d.h4 = d.padTop + d.titleH + 8 + d.lhSub + 6 + d.speedH + 20 + tbCheckH + d.padTop
	// 显示：三行复选框之间留固定 8px 间距
	d.h5 = d.padTop + d.titleH + 8 + (3*tbCheckH + 2*tbRowGap) + d.padTop
	// 音量：两行滑杆之间同样留固定 8px 间距
	d.h6 = d.padTop + d.titleH + 8 + (2*tbVolRow + tbRowGap) + d.padTop
	// 拍号卡（条件显示）
	d.hasMeter = a.selBar >= 0
	d.lhMeterLbl = c.lhText("第 1 小节起生效", 10, 400)
	d.meterInH = 30
	d.hMeter = d.padTop + d.titleH + 8 + d.lhMeterLbl + 4 + d.meterInH + 6 + c.lhText("Ctrl+拖拽小节线", 9.5, 400) + d.padTop
	return d
}

type tbBtn struct {
	tool  Tool
	label string
}

// tbLayout 汇总工具栏垂直布局，供绘制与后续交互共用。
type tbMetrics struct {
	x, y, w, h float32 // 工具栏外框
	bodyX      float32
	bodyW      float32
	hasScroll  bool
	footY      float32
	footH      float32
	footW      float32
	contentEnd float32 // 未滚动时内容底部
	maxScroll  float32
}

func (a *App) tbLayout(c *canvas) tbMetrics {
	m := tbMetrics{x: 0, y: menuBarH, w: tbW, h: c.h - menuBarH}
	m.footH = c.bw + 20 + 22
	m.footY = c.h - m.footH
	m.footW = tbW - c.bw
	// 内容高度：padding 12 + 卡片（六个，选中小节线时多一个拍号卡）+ 间距 + footer（含负边距修正）
	d := a.tbDims(c)
	sectionsH := d.h1 + d.h2 + d.h3 + d.h4 + d.h5 + d.h6 + 5*tbCardGap
	if d.hasMeter {
		sectionsH += d.hMeter + tbCardGap
	}
	m.contentEnd = m.y + tbTopPad + sectionsH
	// overflow 容器内容总高 = 上内边距 + 卡片 + 卡片间距 + footer 前间距 + footer（负下边距抵消下内边距）
	total := tbTopPad + sectionsH + tbCardGap + m.footH
	clientH := m.h
	if total > clientH {
		m.hasScroll = true
		m.maxScroll = total - clientH
	}
	if m.hasScroll {
		m.bodyX = 12 + c.bw + 10
		m.bodyW = m.w - c.bw - 8 - 12 - 12 - 2*c.bw - 20
	} else {
		m.bodyX = 12 + c.bw + 10
		m.bodyW = m.w - c.bw - 12 - 12 - 2*c.bw - 20
	}
	if a.tbScroll > m.maxScroll {
		a.tbScroll = m.maxScroll
	}
	if a.tbScroll < 0 {
		a.tbScroll = 0
	}
	return m
}

func (a *App) drawToolbar(c *canvas) {
	m := a.tbLayout(c)
	top := c.snap(menuBarH)
	// 背景
	c.linearGrad(0, menuBarH, tbW-c.bw, c.h-menuBarH, true,
		render.Stop{Pos: 0, Color: render.Hex(0x0e1520)},
		render.Stop{Pos: 1, Color: render.Hex(0x0a0f17)},
	)
	// 右边框
	rb := c.snap(tbW)
	c.r.FillRect(render.Rect{L: rb - c.bw, T: top, R: rb, B: c.h}, colLine)

	clipB := c.h
	if m.hasScroll {
		// 滚动时内容裁到 footer 上沿，避免卡片滚进底部缩放栏
		clipB = m.footY
	}
	c.r.PushClip(render.Rect{L: 0, T: top, R: rb, B: clipB})
	scroll := a.tbScroll
	secX := float32(12)
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	d := a.tbDims(c)
	padTop, titleH := d.padTop, d.titleH
	quantH, segH, miniH, speedH := d.quantH, d.segH, d.miniH, d.speedH
	lhQ, lhSub, lhMini, lhSlash := d.lhQ, d.lhSub, d.lhMini, d.lhSlash
	rowQ, rowSeg := d.rowQ, d.rowSeg
	h1, h2, h3, h4, h5, h6 := d.h1, d.h2, d.h3, d.h4, d.h5, d.h6
	volRow := tbVolRow

	y := menuBarH + tbTopPad - scroll

	// ── 0. 拍号（选中小节线时显示）──
	if d.hasMeter {
		a.drawMeterCard(c, m, secX, y, d)
		y += d.hMeter + tbCardGap
	}

	// ── 1. 量化 ──
	a.tbSection(c, m, secX, y, h1, "量化", padTop, titleH, func(bx, by, bw float32) {
		vals := []string{"1/2", "1/3", "1/4", "1/6", "1/8", "1/12", "1/16", "1/24", "1/32", "1/64", "1/128"}
		quant := int(a.State.Quant)
		if quant <= 0 {
			quant = 16
		}
		c.roundBoxBorder(bx, by, bw, quantH, 9, render.Hex(0x0b1119), render.Hex(0x1b2534), c.bw)
		ix := bx + 3 + c.bw
		iy := by + 3 + c.bw
		iw := bw - 6 - 2*c.bw
		gap := float32(3)
		colW := (iw - 5*gap) / 6
		st := c.textStyle(9.5, 400, render.Hex(0x8a99b0))
		st.Tabular = true
		qnums := Quants
		for i, v := range vals {
			qn := 0
			if i < len(qnums) {
				qn = qnums[i]
			}
			rx := ix + float32(i%6)*(colW+gap)
			ry := iy + float32(i/6)*(rowQ+gap)
			on := qn == quant
			if on {
				// 外圈 0 0 0 1px rgba(90,170,255,.35)
				c.roundBox(rx-1, ry-1, colW+2, rowQ+2, 7, render.Color{R: 90.0 / 255, G: 170.0 / 255, B: 1, A: 0.35})
				c.r.FillRoundedGradient(c.snapRect(rx, ry, colW, rowQ), 6, 6,
					rx, ry, rx, ry+rowQ,
					render.Stop{Pos: 0, Color: render.Hex(0x2b4d78)},
					render.Stop{Pos: 1, Color: render.Hex(0x1d3554)},
				)
				// inset 0 1px 0 rgba(255,255,255,.1)：沿圆角顶部内缘的 1px 高光
				c.r.FillRoundedGradient(c.snapRect(rx, ry, colW, rowQ), 6, 6,
					rx, ry, rx, ry+rowQ,
					render.Stop{Pos: 0, Color: render.Color{R: 1, G: 1, B: 1, A: 0.1}},
					render.Stop{Pos: 1.0 / rowQ, Color: render.Color{R: 1, G: 1, B: 1, A: 0.1}},
					render.Stop{Pos: 1.06 / rowQ, Color: render.Color{}},
					render.Stop{Pos: 1, Color: render.Color{}},
				)
				st2 := st
				st2.Color = render.Hex(0xf2f8ff)
				st2.Align = 1
				st2.VAlign = 1
				c.text(v, render.Rect{L: rx, T: ry + 5, R: rx + colW, B: ry + 5 + lhQ}, st2)
			} else {
				st2 := st
				st2.Align = 1
				st2.VAlign = 1
				c.text(v, render.Rect{L: rx, T: ry + 5, R: rx + colW, B: ry + 5 + lhQ}, st2)
			}
		}
	})
	y += h1 + tbCardGap

	// ── 2. 放置 ──
	a.tbSection(c, m, secX, y, h2, "放置", padTop, titleH, func(bx, by, bw float32) {
		c.roundBoxBorder(bx, by, bw, segH, 9, render.Hex(0x0b1119), render.Hex(0x1b2534), c.bw)
		ix := bx + 3 + c.bw
		iy := by + 3 + c.bw
		iw := bw - 6 - 2*c.bw
		gap := float32(3)
		colW := (iw - gap) / 2
		items := Tools
		st := c.textStyle(11, 400, render.Hex(0x8a99b0))
		st.Tabular = true
		for i, it := range items {
			rx := ix + float32(i%2)*(colW+gap)
			ry := iy + float32(i/2)*(rowSeg+gap)
			on := a.State.Tool == it.ID
			iconCol := render.Hex(0x8a99b0)
			iconOp := float32(0.72)
			if on {
				c.r.FillRoundedGradient(c.snapRect(rx, ry, colW, rowSeg), 6, 6,
					rx, ry, rx, ry+rowSeg,
					render.Stop{Pos: 0, Color: render.Hex(0x2b4d78)},
					render.Stop{Pos: 1, Color: render.Hex(0x1d3554)},
				)
				c.r.FillRoundedGradient(c.snapRect(rx, ry, colW, rowSeg), 6, 6,
					rx, ry, rx, ry+rowSeg,
					render.Stop{Pos: 0, Color: render.Color{R: 1, G: 1, B: 1, A: 0.1}},
					render.Stop{Pos: 1.0 / rowSeg, Color: render.Color{R: 1, G: 1, B: 1, A: 0.1}},
					render.Stop{Pos: 1.06 / rowSeg, Color: render.Color{}},
					render.Stop{Pos: 1, Color: render.Color{}},
				)
				iconCol = render.Hex(0xf2f8ff)
				st.Color = render.Hex(0xf2f8ff)
				iconOp = 1
			} else {
				st.Color = render.Hex(0x8a99b0)
			}
			tw := c.measure(it.Label, st)
			total := 15 + 5 + tw
			sx := rx + (colW-total)/2
			c.drawToolIcon(it.ID, sx, ry+6, 15, iconCol, iconOp)
			st2 := st
			st2.VAlign = 1
			c.textLeft(it.Label, sx+15+5, ry+6, 15, st2)
		}
	})
	y += h2 + tbCardGap

	// ── 3. 轨道 ──
	a.tbSection(c, m, secX, y, h3, "轨道", padTop, titleH, func(bx, by, bw float32) {
		a.drawCheck(c, a.State.Place.Random, "随机轨道", bx, by)
		a.drawCheck(c, a.State.Place.JustReflec, "Just Reflec 金色音符", bx, by+tbCheckH+tbRowGap)
		mbY := by + 2*(tbCheckH+tbRowGap)
		c.roundBoxBorder(bx, mbY, bw, miniH, 7,
			render.Color{R: 70.0 / 255, G: 140.0 / 255, B: 1, A: 0.1},
			render.Color{R: 80.0 / 255, G: 160.0 / 255, B: 1, A: 0.32}, c.bw)
		st := c.textStyle(10.5, 400, render.Hex(0xbcd9ff))
		st.Align = 1
		st.VAlign = 1
		c.text("重新随机", render.Rect{L: bx, T: mbY + c.bw + 6, R: bx + bw, B: mbY + c.bw + 6 + lhMini}, st)
	})
	y += h3 + tbCardGap

	// ── 4. 下落 ──
	a.tbSection(c, m, secX, y, h4, "下落", padTop, titleH, func(bx, by, bw float32) {
		// 子标题
		subSt := c.textStyle(9.5, 400, render.Hex(0x66758b))
		c.drawTracked("下落速度", bx, by, lhSub, subSt, 0.76, 0)
		spY := by + lhSub + 6
		// 数字输入框 76×34
		inX := bx + 0
		twSlash := c.measure("/", c.textStyle(16, 400, render.Hex(0x7d8ba2)))
		const inW float32 = 76
		const selW float32 = 68
		gap := float32(8)
		total := inW + gap + twSlash + gap + selW
		startX := bx + (bw-total)/2
		inX = startX
		selX := startX + inW + gap + twSlash + gap
		// input
		inBorder := render.Hex(0x1b2534)
		if a.speedEdit {
			inBorder = render.Color{R: 90.0 / 255, G: 170.0 / 255, B: 1, A: 0.7}
		}
		c.roundBoxBorder(inX, spY, inW, speedH, 9, render.Hex(0x0b1119), inBorder, c.bw)
		if a.speedEdit {
			c.r.FillRoundedRing(c.snapRect(inX-2, spY-2, inW+4, speedH+4), 11, 11, 2,
				render.Color{R: 70.0 / 255, G: 140.0 / 255, B: 1, A: 0.15})
		}
		a.speedInRect = rect(inX, spY, inW, speedH)
		stIn := c.textStyle(14, 600, render.Hex(0xe9f0fa))
		stIn.Tabular = true
		stIn.Align = 1
		stIn.VAlign = 1
		disp, mixed, _ := a.speedDisplay()
		inBox := render.Rect{L: inX + c.bw + 6, T: spY + c.bw, R: inX + inW - c.bw - 6, B: spY + speedH - c.bw}
		if a.speedEdit {
			c.text(a.speedText, inBox, stIn)
			// 输入光标（530ms 闪烁，与网页版输入框一致）
			on := (time.Now().UnixMilli()/530)%2 == 0
			if on {
				tw := c.measure(a.speedText, stIn)
				cx := inBox.L + (inBox.W()-tw)/2 + tw + 1
				if cx > inBox.R-1 {
					cx = inBox.R - 1
				}
				c.fillRaw(cx, spY+8, 1, speedH-16, render.Hex(0xcfe3fb))
			}
		} else if mixed {
			stPh := c.textStyle(11, 500, render.Hex(0x7d8ba2))
			stPh.Align = 1
			stPh.VAlign = 1
			c.text("多值", inBox, stPh)
		} else {
			c.text(disp, inBox, stIn)
		}
		// slash
		slSt := c.textStyle(16, 400, render.Hex(0x7d8ba2))
		slSt.VAlign = 1
		c.text("/", render.Rect{L: inX + inW + gap, T: spY + (speedH-lhSlash)/2, R: inX + inW + gap + twSlash + 2, B: spY + (speedH-lhSlash)/2 + lhSlash}, slSt)
		// select
		c.roundBoxBorder(selX, spY, selW, speedH, 9, render.Hex(0x0b1119), render.Hex(0x1b2534), c.bw)
		a.speedSelRect = rect(selX, spY, selW, speedH)
		stSel := c.textStyle(14, 600, render.Hex(0xe9f0fa))
		stSel.Tabular = true
		stSel.Align = 1
		stSel.VAlign = 1
		c.text(c.strconvI(int(math.Round(a.State.Place.Den))), render.Rect{L: selX + c.bw, T: spY + c.bw, R: selX + selW - 12, B: spY + speedH - c.bw}, stSel)
		c.drawSelectArrow(selX+selW-9, spY+speedH/2, render.Hex(0xe2ecf9))
		a.denItems = a.denMenu(c, a.speedSelRect)
		// 分隔线
		divY := spY + speedH + 10
		c.fillRaw(bx, divY, bw, 1, colLineSft)
		// VO checkbox（place.vo=true = 勾选「直着下落（VO）」→ 新音符 voFlag 2）
		a.drawCheck(c, a.State.Place.Vo, "直着下落（VO）", bx, divY+1+9)
	})
	y += h4 + tbCardGap

	// ── 5. 显示 ──
	a.tbSection(c, m, secX, y, h5, "显示", padTop, titleH, func(bx, by, bw float32) {
		a.drawCheck(c, a.State.ShowGrid, "小节线 / 量化线", bx, by)
		a.drawCheck(c, a.State.ShowRandom, "用绿色虚线表示随机音符", bx, by+tbRowStepChk)
		a.drawCheck(c, a.State.SplitTop, "TOP 0123 TOP 456 TOP", bx, by+2*tbRowStepChk)
	})
	y += h5 + tbCardGap

	// ── 6. 音量 ──
	a.tbSection(c, m, secX, y, h6, "音量", padTop, titleH, func(bx, by, bw float32) {
		vols := []struct {
			label string
			val   float32
		}{
			{"音乐", float32(a.State.MusicVol)},
			{"打击音", float32(a.State.HitVol)},
		}
		lblSt := c.textStyle(10.5, 400, render.Hex(0x8f9fb6))
		lblSt.VAlign = 1
		valSt := c.textStyle(10.5, 500, render.Hex(0xb8c9df))
		valSt.Tabular = true
		valSt.Align = 2
		valSt.VAlign = 1
		for i, v := range vols {
			rowY := by + float32(i)*tbRowStepVol
			c.text(v.label, render.Rect{L: bx, T: rowY, R: bx + 34, B: rowY + volRow}, lblSt)
			// input 外盒（含 UA margin 2px）
			mx := bx + 34 + 8
			mw := bw - 34 - 34 - 16
			inX := mx + 2
			inY := rowY + 2
			inW := mw - 4
			c.drawRange(inX, inY, inW, 16, v.val, true)
			c.text(percentText(v.val), render.Rect{L: bx + bw - 34, T: rowY, R: bx + bw, B: rowY + volRow}, valSt)
		}
	})
	c.r.PopClip()

	// 滚动条（Chrome 覆盖式滚动条占 8px 宽）
	if m.maxScroll > 0 {
		trackX := m.w - c.bw - 8
		c.fillRaw(trackX, top, 8, m.h, render.Color{R: 0, G: 0, B: 0, A: 0.12})
		th := m.h * (m.h / (m.h + m.maxScroll))
		if th < 24 {
			th = 24
		}
		ty := top + (m.h-th)*(a.tbScroll/m.maxScroll)
		c.roundBox(trackX, ty, 8, th, 4, render.Color{R: 0.42, G: 0.47, B: 0.55, A: 0.55})
	}

	a.drawTbFooter(c, m)
	// 分音下拉菜单：自绘覆盖在其它卡片之上
	a.drawDenMenu(c)
}

// tbSection 绘制一个工具栏卡片及其标题，并回调内容区（bx, by, bw）。
func (a *App) tbSection(c *canvas, m tbMetrics, x, y, h float32, title string, padTop, titleH float32, body func(bx, by, bw float32)) {
	if y+h < menuBarH || y > c.h {
		return
	}
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	c.roundBoxBorder(x, y, secW, h, 10,
		render.Color{R: 1, G: 1, B: 1, A: 0.018}, colLineSft, c.bw)
	bx := x + c.bw + 10
	by := y + padTop
	// 标题色条 + 辉光
	titleY := by + (titleH-10)/2
	c.r.FillRadialGradient(c.snapRect(bx-7, titleY-6, 17, 22), bx+1.5, titleY+5, bx+1.5, titleY+5, 8.5, 11,
		render.Stop{Pos: 0, Color: render.Color{R: 80.0 / 255, G: 170.0 / 255, B: 1, A: 0.42}},
		render.Stop{Pos: 1, Color: render.Color{R: 80.0 / 255, G: 170.0 / 255, B: 1, A: 0}},
	)
	c.r.FillRoundedGradient(c.snapRect(bx, titleY, 3, 10), 1.5, 1.5,
		bx, titleY, bx, titleY+10,
		render.Stop{Pos: 0, Color: render.Hex(0x64d2ff)},
		render.Stop{Pos: 1, Color: render.Hex(0x2f7bff)},
	)
	st := c.textStyle(9.5, 700, render.Hex(0x7d8ba2))
	c.drawTracked(title, bx+9, by+0.55, titleH, st, 1.52, 0)

	bodyX := bx
	bodyY := by + titleH + 8
	bodyW := secW - 2*c.bw - 20
	body(bodyX, bodyY, bodyW)
	_ = padTop
}

// drawCheck 绘制自绘复选框与标签。
func (a *App) drawCheck(c *canvas, on bool, label string, x, y float32) {
	const lh = 14.85
	if on {
		// 0 0 8px rgba(80,170,255,.35)：CSS box-shadow 为高斯模糊，这里用分段径向近似衰减尾部。
		c.r.FillRadialGradient(c.snapRect(x-9, y-9, 33, 33), x+7.5, y+9, x+7.5, y+9, 16.5, 16.5,
			render.Stop{Pos: 0, Color: render.Color{R: 80.0 / 255, G: 170.0 / 255, B: 1, A: 0.35}},
			render.Stop{Pos: 0.45, Color: render.Color{R: 80.0 / 255, G: 170.0 / 255, B: 1, A: 0.20}},
			render.Stop{Pos: 0.62, Color: render.Color{R: 80.0 / 255, G: 170.0 / 255, B: 1, A: 0.075}},
			render.Stop{Pos: 0.80, Color: render.Color{R: 80.0 / 255, G: 170.0 / 255, B: 1, A: 0.02}},
			render.Stop{Pos: 1, Color: render.Color{R: 80.0 / 255, G: 170.0 / 255, B: 1, A: 0}},
		)
		c.angleGrad(x, y, 15, 15, 5, 160,
			render.Stop{Pos: 0, Color: render.Hex(0x6fd0ff)},
			render.Stop{Pos: 1, Color: render.Hex(0x2f9bff)},
		)
		// 1px 亮边 #61c2ff
		c.roundBoxBorder(x, y, 15, 15, 5, render.Color{}, render.Hex(0x61c2ff), c.bw)
		// 复刻 9px ✓ 字形（Segoe UI Symbol 在 Chromium 中偏细、较宽；用矢量折线保证笔画一致）
		cp := c.r.NewPath()
		cp.MoveTo(x+4.8, y+7.35)
		cp.LineTo(x+6.75, y+9.45)
		cp.LineTo(x+10.35, y+5.35)
		cp.EndOpen()
		cp.Stroke(render.Hex(0x06121f), 0.95, render.CapRound, render.JoinRound, render.DashSolid)
	} else {
		c.roundBoxBorder(x, y, 15, 15, 5, render.Hex(0x0b1119), render.Hex(0x33415a), c.bw)
	}
	st := c.textStyle(11, 400, render.Hex(0xc2cfe2))
	st.VAlign = 1
	c.textLeft(label, x+15+8, y-0.85, lh, st)
}

// drawSelectArrow 绘制下拉箭头（向下 chevron）。
func (c *canvas) drawSelectArrow(cx, cy float32, col render.Color) {
	w := float32(4.05)
	h := float32(3.9)
	th := float32(1.05)
	p := c.r.NewPath()
	p.MoveTo(cx-w, cy-h/2)
	p.LineTo(cx, cy+h/2)
	p.LineTo(cx+w, cy-h/2)
	p.EndOpen()
	p.Stroke(col, th, render.CapRound, render.JoinRound, render.DashSolid)
}

// drawRange 绘制 Chrome 风格 range 滑块（accent #3fa9ff）。
func (c *canvas) drawRange(x, y, w, h float32, val float32, accent bool) {
	if val < 0 {
		val = 0
	}
	if val > 1 {
		val = 1
	}
	// 轨道 8 CSS 高，水平内缩约 0.57 CSS
	tx := x + 0.57
	tw := w - 1.14
	ty := y + h/2 - 4
	tr := c.snapRect(tx, ty, tw, 8)
	c.r.FillRoundedRect(tr, 4, 4, render.Hex(0x858585))
	inner := render.Rect{L: tr.L + c.bw, T: tr.T + c.bw, R: tr.R - c.bw, B: tr.B - c.bw}
	ir := float32(4) - c.bw
	if ir < 0 {
		ir = 0
	}
	// 未填充轨道 #3b3b3b；accent 时左侧已填充段 #3fa9ff。
	c.r.FillRoundedRect(inner, ir, ir, render.Hex(0x3b3b3b))
	// 拇指中心
	cx := x + 8 + val*(w-16)
	cy := y + h/2
	if accent && val > 0.001 {
		fr := render.Rect{L: inner.L, T: inner.T, R: cx, B: inner.B}
		if fr.R > inner.R {
			fr.R = inner.R
		}
		if fr.R > fr.L {
			c.r.FillRoundedRect(fr, ir, ir, render.Hex(0x3fa9ff))
		}
	}
	c.circle(cx, cy, 8, render.Hex(0x3fa9ff))
}

func percentText(v float32) string {
	n := int(v*100 + 0.5)
	return itoa(n) + "%"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// drawTbFooter 绘制固定在底部的缩放栏。
func (a *App) drawTbFooter(c *canvas, m tbMetrics) {
	fy := m.footY
	fh := m.footH
	// 背景渐变（上端半透明）
	fr := c.snapRect(0, fy, m.footW, fh)
	c.r.FillLinearGradient(fr, fr.L, fr.T, fr.L, fr.B,
		render.Stop{Pos: 0, Color: rgba(10, 15, 23, 0.55)},
		render.Stop{Pos: 0.6, Color: render.Hex(0x0a0f17)},
		render.Stop{Pos: 1, Color: render.Hex(0x0a0f17)},
	)
	// 顶部边框
	top := c.snap(fy)
	c.r.FillRect(render.Rect{L: 0, T: top, R: c.snap(m.footW), B: top + c.bw}, colLineSft)
	// 内容
	contentY := fy + c.bw + 10
	contentH := float32(22)
	st := c.textStyle(10.5, 400, render.Hex(0x6f7e94))
	st.VAlign = 1
	c.text("缩放", render.Rect{L: 12, T: contentY, R: 60, B: contentY + contentH}, st)

	// 右侧 zoom 控件：− [100%] ＋
	const btnSize float32 = 22
	const zoomGap float32 = 6
	const bW float32 = 38
	groupW := btnSize + zoomGap + bW + zoomGap + btnSize
	gx := m.footW - 12 - groupW
	gy := contentY

	btnFill := render.Hex(0x111a26)
	btnBorder := render.Hex(0x263144)
	btnText := render.Hex(0xa9b8cd)
	c.roundBoxBorder(gx, gy, btnSize, btnSize, 6, btnFill, btnBorder, c.bw)
	stBtn := c.textStyle(13.3333, 400, btnText)
	stBtn.Align = 1
	stBtn.VAlign = 1
	c.text("−", render.Rect{L: gx, T: gy, R: gx + btnSize, B: gy + btnSize}, stBtn)

	stB := c.textStyle(10.5, 500, render.Hex(0xa7b8cf))
	stB.Align = 1
	stB.VAlign = 1
	c.text(itoa(int(math.Round(a.zoomValue()*100)))+"%", render.Rect{L: gx + btnSize + zoomGap, T: gy, R: gx + btnSize + zoomGap + bW, B: gy + contentH}, stB)

	px := gx + btnSize + zoomGap + bW + zoomGap
	c.roundBoxBorder(px, gy, btnSize, btnSize, 6, btnFill, btnBorder, c.bw)
	c.text("＋", render.Rect{L: px, T: gy, R: px + btnSize, B: gy + btnSize}, stBtn)
}
