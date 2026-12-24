package ui

import (
	"fmt"
	"math"
	"strconv"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// stageGeom 是舞台区布局（全部为 CSS 逻辑像素，与浏览器 getBoundingClientRect 一致）。
type stageGeom struct {
	stageX, stageY, stageW, stageH float32
	legendY, legendH               float32
	transportY, transportH         float32
	fieldL, fieldT, fieldW, fieldH float32
	fieldR, fieldB                 float32
	fieldRScreen, fieldBScreen     float32 // 缩放后 field 在屏幕上的右/下边界（设计坐标 fieldR/fieldB 仍是 fieldL+fieldW / fieldT+fieldH）
	fs                             float32 // field 等比缩放：stage 宽度不足 1124 时 x/y 用同一个 fs（音符/圆环保持正圆，不被压扁）
	bodyT, bodyH                   float32 // CSS 布局 body 高度（field__bg/grid 用）
	hState                         float32 // Playfield 中 h 状态：field.clientHeight（取整）
	bodyHState                     float32 // hState - 48（ruler/wavecol/side body 用）
	judgeY                         float32 // hState - 固定判定线基准 62（音符区域起点，布局常量）
}

func (a *App) stageLayout(c *canvas) stageGeom {
	var g stageGeom
	g.stageX = tbW
	g.stageY = menuBarH
	g.stageW = c.w - tbW - rbW
	if g.stageW < 100 {
		g.stageW = 100
	}
	g.stageH = c.h - menuBarH
	g.legendH = 30
	g.transportH = 16 + 30 + c.bw
	g.fieldW = 1124
	g.fs = g.stageW / g.fieldW
	if g.fs > 1 {
		g.fs = 1
	}
	if g.fs <= 0 {
		g.fs = 1
	}
	// 等比缩放：设计坐标仍是 1124 宽，但高度按 1/fs 放大，使屏幕上的 field 正好填满 stage 可用区域，
	// x/y 同一缩放系数 → 音符、圆环、文字都保持原始长宽比，不会被横向压成椭圆。
	g.fieldH = (g.stageH - g.legendH - g.transportH) / g.fs
	g.legendY = g.stageY + g.fieldH*g.fs
	g.transportY = g.legendY + g.legendH
	g.fieldL = g.stageX + (g.stageW-g.fieldW*g.fs)/2
	g.fieldR = g.fieldL + g.fieldW
	g.fieldRScreen = g.fieldL + g.fieldW*g.fs
	g.fieldT = g.stageY
	g.fieldB = g.fieldT + g.fieldH
	g.fieldBScreen = g.fieldT + g.fieldH*g.fs
	g.bodyT = g.fieldT + 48
	g.bodyH = g.fieldH - 48
	g.hState = float32(math.Round(float64(g.fieldH)))
	g.bodyHState = g.hState - 48
	g.judgeY = g.hState - float32(chart.DefaultNoteOffset)
	return g
}

func (a *App) drawStage(c *canvas) {
	g := a.stageLayout(c)
	stageClip := c.snapRect(g.stageX, g.stageY, g.stageW, g.stageH)
	c.r.PushClip(stageClip)

	// 1. stage 径向渐变底
	cx := g.stageX + g.stageW/2
	cy := g.stageY - 0.08*g.stageH
	c.r.FillRadialGradient(rect(g.stageX, g.stageY, g.stageW, g.stageH),
		cx, cy, cx, cy, 1100, 620,
		render.Stop{Pos: 0, Color: render.Hex(0x101a2a)},
		render.Stop{Pos: 0.62, Color: render.Hex(0x080b11)},
		render.Stop{Pos: 1, Color: render.Hex(0x080b11)},
	)

	// 2. legend（静态块，在 ::before 遮罩之下）
	a.drawLegendBg(c, g)
	a.drawLegendContent(c, g)

	// 3. stage::before：ti_bg cover + blur + saturate，opacity .1，叠在 legend 之上、field 之下
	if name := a.ensureStageBg(int(math.Round(float64((g.stageW+40)*c.scale))), int(math.Round(float64((g.stageH+40)*c.scale)))); name != "" {
		c.r.DrawImageOpacity(name, rect(g.stageX-20, g.stageY-20, g.stageW+40, g.stageH+40), 0.1)
	}

	// 4. field（stage 太窄时整体等比缩小到可视宽度；field 内部仍用 1124 设计坐标系）
	if g.fs != 1 {
		c.r.SetTransform(g.fs, 0, 0, g.fs, g.fieldL*(1-g.fs), g.fieldT*(1-g.fs))
	}
	a.drawField(c, g)
	if g.fs != 1 {
		c.r.ResetTransform()
	}

	// 5. transport 播放条
	a.drawTransport(c, g)

	c.r.PopClip()
}

// ── 图例 ────────────────────────────────────────────────────────────────

type legendItem struct {
	kind  string
	label string
	iw    float32
	ih    float32
}

var legendItems = []legendItem{
	{"note", "普通音符", 14, 14},
	{"target", "反射目标", 16, 16},
	{"sim", "同时押", 16, 16},
	{"top", "上排", 16, 16},
	{"long", "长按", 6, 13},
	{"slide", "slide", 14, 6},
	{"chain", "chain", 3, 14},
	{"bpm", "BPM 变化", 16, 2},
	{"link", "反射连线", 14, 0},
}

func (a *App) drawLegendBg(c *canvas, g stageGeom) {
	r := c.snapRect(g.stageX, g.legendY, g.stageW, g.legendH)
	c.r.FillRect(r, render.Hex(0x080b11))
	// border-top 1 物理像素 #17202e
	c.r.FillRect(render.Rect{L: r.L, T: r.T, R: r.R, B: r.T + c.bw}, colLineSft)
}

func (a *App) drawLegendContent(c *canvas, g stageGeom) {
	st := c.textStyle(10, 400, render.Hex(0x6b7a90))
	texts := make([]float32, len(legendItems))
	widths := make([]float32, len(legendItems))
	total := float32(0)
	const gap = 16
	const innerGap = 6
	for i, it := range legendItems {
		texts[i] = c.measure(it.label, st)
		widths[i] = it.iw + innerGap + texts[i]
		total += widths[i]
		if i > 0 {
			total += gap
		}
	}
	centerY := g.legendY + (30+c.bw)/2
	x := g.stageX + (g.stageW-total)/2
	for i, it := range legendItems {
		ix := x + it.iw/2
		switch it.kind {
		case "note":
			c.circle(x+it.iw/2, centerY, it.iw/2, render.Hex(0x888888))
			c.r.DrawImage("parts/vo_red", rect(x, centerY-it.ih/2, it.iw, it.ih))
		case "target":
			c.circle(x+it.iw/2, centerY, it.iw/2, render.Hex(0x888888))
			c.r.DrawImage("parts/vo_gold_red", rect(x, centerY-it.ih/2, it.iw, it.ih))
		case "sim":
			c.circle(x+it.iw/2, centerY, it.iw/2, render.Hex(0x888888))
			c.r.DrawImage("parts/ring_gold", rect(x, centerY-it.ih/2, it.iw, it.ih))
		case "top":
			c.circle(x+it.iw/2, centerY, it.iw/2, render.Hex(0x888888))
			c.r.DrawImage("parts/top_red", rect(x, centerY-it.ih/2, it.iw, it.ih))
		case "long":
			l := x
			t := centerY - it.ih/2
			c.roundBoxBorder(l, t, it.iw, it.ih, 3, render.Color{}, rgba(255, 150, 185, 0.55), c.bw)
			if ir := c.snapRect(l, t, it.iw, it.ih); ir.W() > 2*c.bw && ir.H() > 2*c.bw {
				in := render.Rect{L: ir.L + c.bw, T: ir.T + c.bw, R: ir.R - c.bw, B: ir.B - c.bw}
				rad := float32(3) - c.bw
				if rad < 0 {
					rad = 0
				}
				c.r.FillRoundedGradient(in, rad, rad, in.L, in.T, in.L, in.B,
					render.Stop{Pos: 0, Color: rgba(255, 110, 155, 0.25)},
					render.Stop{Pos: 1, Color: rgba(255, 92, 142, 0.7)},
				)
			}
		case "slide":
			c.roundBox(x, centerY-it.ih/2, it.iw, it.ih, 3, rgba(255, 200, 90, 0.85))
		case "chain":
			c.roundBox(x, centerY-it.ih/2, it.iw, it.ih, 1, rgba(255, 70, 110, 0.95))
		case "bpm":
			// 0 0 6px rgba(255,196,81,.4) 辉光
			c.r.FillRadialGradient(c.snapRect(ix-11, centerY-10, 22, 20), ix, centerY, ix, centerY, 11, 10,
				render.Stop{Pos: 0, Color: rgba(255, 196, 81, 0.40)},
				render.Stop{Pos: 0.55, Color: rgba(255, 196, 81, 0.16)},
				render.Stop{Pos: 1, Color: rgba(255, 196, 81, 0)},
			)
			c.roundBox(x, centerY-it.ih/2, it.iw, it.ih, 1, render.Hex(0xffc451))
		case "link":
			// border-top: 1.5px dashed gold（宽 14，元素高 0）
			ly := centerY
			c.r.DrawLine(x, ly+0.75, x+it.iw, ly+0.75, render.Hex(0xffc451), 1.5, render.CapFlat, render.DashDash)
		}
		tx := x + it.iw + innerGap
		th := c.lhText(it.label, 10, 400)
		st2 := st
		st2.VAlign = 1
		c.textLeft(it.label, tx, centerY-th/2, th, st2)
		x += widths[i] + gap
	}
}

// ── 播放条 ──────────────────────────────────────────────────────────────

func (a *App) drawTransport(c *canvas, g stageGeom) {
	ty := g.transportY
	th := g.transportH
	// 背景（半透明）与顶部边框
	box := c.snapRect(g.stageX, ty, g.stageW, th)
	c.r.FillRect(box, rgba(8, 12, 18, 0.92))
	top := c.snap(ty)
	c.r.FillRect(render.Rect{L: box.L, T: top, R: box.R, B: top + c.bw}, render.Hex(0x26334a))

	t := a.transportGeom(c, g)
	centerY := t.centerY
	lhMono11 := c.monoLH(11)

	// 播放 / 暂停按钮
	playLabel := "▶"
	if a.State.Playing {
		playLabel = "❚❚"
	}
	c.drawPlayButton(t.playX, t.playY, 30, 30, playLabel, 10, 400)

	// 小节徽标（#N 随播放位置更新）
	c.roundBox(t.barX, t.barY, t.barW, t.barH, 5, rgba(255, 255, 255, 0.06))
	barTxt := "#" + strconv.Itoa(chart.BarAtMeters(a.State.BPMEvents, a.State.Meters, a.State.Now))
	barSt := c.monoStyle(11, 400, render.Hex(0xa8c4e6))
	barSt.VAlign = 1
	c.textLeft(barTxt, t.barX+6, t.barY+1, lhMono11, barSt)

	// 左时间
	timeSt := c.monoStyle(11, 400, render.Hex(0x9fb0c7))
	timeSt.Align = 1
	timeSt.VAlign = 1
	c.text(formatTime(a.State.Now), render.Rect{L: t.time1X, T: centerY - lhMono11/2, R: t.time1X + t.timeW, B: centerY + lhMono11/2}, timeSt)

	// 进度条
	val := float32(0)
	lo := a.minNowMS()
	hi := math.Max(a.State.Duration, lo+1)
	if hi > lo {
		val = float32((a.State.Now - lo) / (hi - lo))
	}
	c.drawRange(t.seekX, t.seekY, t.seekW, 16, val, true)

	// 右时间（总时长）
	c.text(formatTime(a.State.Duration), render.Rect{L: t.time2X, T: centerY - lhMono11/2, R: t.time2X + t.timeW, B: centerY + lhMono11/2}, timeSt)

	// 倍速步进控件：− [数值框] ＋（每次 ±0.1，范围 0.1x~1.0x；数值框只读）
	a.drawRateStepper(c, t)
}

// drawRateStepper 绘制底部播放条右端的倍速步进控件（与左下缩放栏 − [数值] ＋ 同一视觉语言）。
func (a *App) drawRateStepper(c *canvas, t transportGeom) {
	tenths := rateTenths(a.State.Rate)
	btnFill := render.Hex(0x111a26)
	btnBorder := render.Hex(0x263144)
	btnText := render.Hex(0xa9b8cd)
	offBorder := render.Hex(0x1a2433)
	offText := render.Hex(0x46556c)
	valFill := render.Hex(0x0b1119)
	valBorder := render.Hex(0x33415a)

	drawBtn := func(x float32, label string, enabled bool) {
		border, txt := offBorder, offText
		if enabled {
			border, txt = btnBorder, btnText
		}
		c.roundBoxBorder(x, t.rateY, t.rateBtnW, t.rateBtnH, 6, btnFill, border, c.bw)
		st := c.textStyle(13, 400, txt)
		st.Align = 1
		st.VAlign = 1
		c.text(label, render.Rect{L: x, T: t.rateY, R: x + t.rateBtnW, B: t.rateY + t.rateBtnH}, st)
	}
	drawBtn(t.rateDecX, "−", tenths > rateMinTenths)

	c.roundBoxBorder(t.rateValX, t.rateY, t.rateValW, t.rateBtnH, 6, valFill, valBorder, c.bw)
	stVal := c.monoStyle(11, 500, render.Hex(0xe3f1ff))
	stVal.Align = 1
	stVal.VAlign = 1
	c.text(fmtRate(float64(tenths)/10)+"x", render.Rect{L: t.rateValX, T: t.rateY, R: t.rateValX + t.rateValW, B: t.rateY + t.rateBtnH}, stVal)

	drawBtn(t.rateIncX, "＋", tenths < rateMaxTenths)
}

// drawPlayButton 绘制圆形/椭圆渐变按钮（播放键）。
func (c *canvas) drawPlayButton(x, y, w, h float32, label string, fs float32, weight int) {
	cx, cy := x+w/2, y+h/2
	rx, ry := w/2, h/2
	// 外描边（1 物理像素 #2f6fb8）由外椭圆填色 + 内椭圆渐变形成
	c.r.FillEllipse(cx, cy, rx, ry, render.Hex(0x2f6fb8))
	gx := x + 0.4*w
	gy := y + 0.3*h
	// radial-gradient(circle at 40% 30%, #2f86d8, #164a86)：默认 farthest-corner
	maxD := float32(0)
	for _, pt := range [][2]float32{{x, y}, {x + w, y}, {x, y + h}, {x + w, y + h}} {
		d := float32(math.Hypot(float64(pt[0]-gx), float64(pt[1]-gy)))
		if d > maxD {
			maxD = d
		}
	}
	c.r.FillEllipseRadialGradient(cx, cy, rx-c.bw, ry-c.bw, gx, gy, maxD-c.bw,
		render.Stop{Pos: 0, Color: render.Hex(0x2f86d8)},
		render.Stop{Pos: 1, Color: render.Hex(0x164a86)},
	)
	st := c.textStyle(fs, weight, render.Hex(0xe3f1ff))
	st.Align = 1
	st.VAlign = 1
	c.text(label, render.Rect{L: x, T: y, R: x + w, B: y + h}, st)
}

// fmtRate 把倍速格式化为一位小数（1.0 / 0.9 / … / 0.1）。
func fmtRate(r float64) string {
	t := rateTenths(r)
	return string([]byte{'0' + byte(t/10), '.', '0' + byte(t%10)})
}

func formatTime(ms float64) string {
	if ms < 0 {
		ms = 0
	}
	total := int(math.Round(ms))
	m := total / 60000
	s := (total / 1000) % 60
	rem := total % 1000
	if m < 100 {
		// 定长模板手写数字，避免播放时每帧 fmt.Sprintf 的反射/格式化开销。
		var b [9]byte
		b[0] = byte('0' + m/10)
		b[1] = byte('0' + m%10)
		b[2] = ':'
		b[3] = byte('0' + s/10)
		b[4] = byte('0' + s%10)
		b[5] = '.'
		b[6] = byte('0' + rem/100)
		b[7] = byte('0' + (rem/10)%10)
		b[8] = byte('0' + rem%10)
		return string(b[:])
	}
	return fmt.Sprintf("%02d:%02d.%03d", m, s, rem)
}
