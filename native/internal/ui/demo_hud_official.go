package ui

import (
	"fmt"
	"math"
	"strconv"

	"rbeditor/internal/gameskin"
	"rbeditor/internal/render"
)

// ── 官方游戏内 HUD（v3.3）────────────────────────────────────────────────────
//
// 复刻 libandroid_platform.so v1.2.0 的 FUN_0016d668 主分支（0x16d668–0x16e03c）：
// 单人底部 CLEAR GAUGE（clear mode；LIFE mode 的判定/文案未在演示触发）。
// 顶点由 shader_8 展开、shader_9 着色：
//   - 外框  shape0 圆角矩形：paint=(0.027,0.082,0.102,0.78) 深色底、trim=(0.84,0.94,0.98,0.87) 描边 1.4s；
//   - 标签  shape1 字形 quad：FUN_0016f680("CLEAR GAUGE", charStep=8s, cellH=11s, rgb=(0.93,0.98,1), a=0.97)；
//   - 轨道  shape2 上升条：paint=(0.17,0.86,0.93,0.88) → trim=(1.0,0.78,0.36,0.94) 自底向顶混合 0.64；
//     rim=(0.72,0.90,0.95,0.49) 厚度 params.y=s；填充比例 params.z=frac；params.w=flip；
//   - 70% 刻度 shape0 金色 1.6s×14s（fill=(1.0,0.78,0.36,0.94)），位于轨道 70% 处；
//   - 百分比 shape1：floor(percent*10) 一位小数，charStep=10.3s、cellH=17s，位于轨道右侧。

type demoOfficialGaugeGeom struct {
	frameX, frameY, frameW, frameH float32
	radius, stroke                 float32
	labelX, labelY                 float32
	trackX, trackY, trackW, trackH float32
	markX, markY, markW, markH     float32
	markRadius, markStroke         float32
	pctX, pctY                     float32
	pctCharStep, pctCellH          float32
}

// demoOfficialGaugeLayout 对应 FUN_0016d668 的 P1（param_7=0）主分支几何（s=viewport 单位，
// centerX=viewport 中心，bottom=viewport 底边，boxW=viewport 宽）。
func demoOfficialGaugeLayout(centerX, bottom, boxW, s float32) demoOfficialGaugeGeom {
	var g demoOfficialGaugeGeom
	if s <= 0 || boxW <= 0 {
		return g
	}
	halfW := boxW * 0.86
	if lim := s * 461; lim < halfW {
		halfW = lim
	}
	halfW *= 0.5
	paramY := bottom - 133*s
	f34 := halfW / s // fVar34 = halfW / s
	g.frameX = centerX - halfW
	g.frameY = paramY - 17*s
	g.frameW = 2 * halfW
	g.frameH = 34 * s
	g.radius = 17 * s
	g.stroke = 1.4 * s

	charStep := s * 8
	labelW := gameskin.GlyphMeasure("CLEAR GAUGE") * charStep
	g.labelX = centerX + (64*s - halfW) - labelW*0.5
	g.labelY = paramY - 13*s // (paramY + s*1*(-7.5)) - s*11/2

	g.trackX = centerX + (15*s - halfW)
	g.trackY = paramY - 5*s
	g.trackW = 2*halfW - 104*s
	g.trackH = 16 * s

	g.markW = 1.6 * s
	g.markH = 14 * s
	g.markX = centerX + s*((15-f34)+(2*f34-104)*0.7-0.8)
	g.markY = paramY - 3*s
	g.markRadius = g.markW * 0.5
	if g.markRadius > 5.5*s {
		g.markRadius = 5.5 * s
	}
	g.markStroke = 1.05 * s

	g.pctCharStep = s * 10.3
	g.pctCellH = s * 17
	pctW := gameskin.GlyphMeasure("100.0%") * g.pctCharStep
	g.pctX = centerX + (halfW - 47.5*s) - pctW*0.5
	g.pctY = paramY - 8.5*s
	return g
}

// demoGaugePercent 对应 rbcore::ScoreState::gaugePercent：自动演奏全部 JUST，
// weighted = 3·hitIdx，total = noteCount → 100·hitIdx/noteCount（夹 0..100）。
func demoGaugePercent(hitIdx, noteCount int) float64 {
	if noteCount <= 0 {
		return 0
	}
	p := 100 * float64(hitIdx) / float64(noteCount)
	if p < 0 {
		p = 0
	} else if p > 100 {
		p = 100
	}
	return p
}

// demoGaugePercentText 按 FUN_0016d668 的显示格式：floor(percent*10)/10，保留 1 位小数。
// 原版 fallback 字形图集中 '.' 格为空（lambda 跳过 ≤1 点折线），因此烘焙后小数点不可见，保留原版行为。
func demoGaugePercentText(percent float64) string {
	t := int(math.Floor(percent * 10))
	if t < 0 {
		t = 0
	} else if t > 1000 {
		t = 1000
	}
	return strconv.FormatFloat(float64(t)/10, 'f', 1, 64) + "%"
}

func demoGaugeCover(d float32) float32 {
	// shader_9 cover(d) = 1 - smoothstep(-0.65, 0.65, d)
	return 1 - demoSmoothstep(-0.65, 0.65, d)
}

// bakeDemoGaugeTrack 逐像素复刻 shader_9 shape2（上升条）：
// 返回直通 RGBA 位图（物理像素 W×H），由 PutImage 预乘后上屏。
func bakeDemoGaugeTrack(wpx, hpx int, frac float32, strokePx float32) []byte {
	if wpx < 1 || hpx < 1 {
		return nil
	}
	frac = demoClamp01F(frac)
	W, H := float32(wpx), float32(hpx)
	paint := [4]float32{0.17, 0.86, 0.93, 0.88}
	trim := [4]float32{1.0, 0.78, 0.36, 0.94}
	rim := [4]float32{0.72, 0.90, 0.95, 0.49}
	out := make([]byte, wpx*hpx*4)
	filled := frac > 0.0001
	for y := 0; y < hpx; y++ {
		qy := float32(y) + 0.5
		fromBase := H - qy
		for x := 0; x < wpx; x++ {
			qx := float32(x) + 0.5
			xn := qx / W
			if xn < 0 {
				xn = 0
			} else if xn > 1 {
				xn = 1
			}
			rise := (3 + 11*demoSmoothstep(0, 0.70, xn) + 2*demoSmoothstep(0.70, 1.0, xn)) / 16
			d := -qx
			if qx-W > d {
				d = qx - W
			}
			if -fromBase > d {
				d = -fromBase
			}
			if fromBase-H*rise > d {
				d = fromBase - H*rise
			}
			var fa float32
			if filled {
				edge := demoGaugeCover(qx - frac*W)
				fa = demoGaugeCover(d+0.4) * edge
			}
			if fa > 0 {
				mix := fromBase / H
				if mix < 0 {
					mix = 0
				} else if mix > 1 {
					mix = 1
				}
				mix *= 0.64
				var fc [4]float32
				for i := 0; i < 4; i++ {
					fc[i] = paint[i] + (trim[i]-paint[i])*mix
				}
				fa *= fc[3]
				// 预乘填充
				fr, fg, fb := fc[0]*fa, fc[1]*fa, fc[2]*fa
				ra := rim[3] * demoGaugeCover(d) * (1 - demoGaugeCover(d+strokePx))
				rr, rg, rb := rim[0]*ra, rim[1]*ra, rim[2]*ra
				oa := ra + fa*(1-ra)
				if oa > 0.0001 {
					or := rr + fr*(1-ra)
					og := rg + fg*(1-ra)
					ob := rb + fb*(1-ra)
					i := (y*wpx + x) * 4
					out[i] = demoHudByte(or / oa)
					out[i+1] = demoHudByte(og / oa)
					out[i+2] = demoHudByte(ob / oa)
					out[i+3] = demoHudByte(oa)
				}
			} else {
				ra := rim[3] * demoGaugeCover(d) * (1 - demoGaugeCover(d+strokePx))
				if ra > 0.0001 {
					i := (y*wpx + x) * 4
					out[i] = demoHudByte(rim[0])
					out[i+1] = demoHudByte(rim[1])
					out[i+2] = demoHudByte(rim[2])
					out[i+3] = demoHudByte(ra)
				}
			}
		}
	}
	return out
}

func demoHudByte(v float32) byte {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return byte(v*255 + 0.5)
}

// drawOfficialGlyphText 用官方 glyph 图集排版一段 HUD 文字并上屏（逻辑坐标 x,y 为左上角）；
// 返回逻辑宽高。每个字符按「字符 + 0.05px 量化字号 + 8 位颜色」单独烘焙并缓存，透明度在绘制时
// 用 DrawImageOpacity 叠加：分数/百分比/连击等数值每次变化都不需要重烘焙整串，演奏中零字形烘焙开销。
func drawOfficialGlyphText(c *canvas, text string, x, y, charStep, cellH, r, g, b, a float32) (float32, float32) {
	if c == nil || c.r == nil || text == "" || charStep <= 0 || cellH <= 0 {
		return 0, 0
	}
	sc := c.scale
	if sc <= 0 {
		sc = 1
	}
	stepQ := int(math.Round(float64(charStep*sc) * 20))
	hQ := int(math.Round(float64(cellH*sc) * 20))
	if stepQ < 1 {
		stepQ = 1
	}
	if hQ < 1 {
		hQ = 1
	}
	quant := func(v float32) int {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return int(v*255 + 0.5)
	}
	rQ, gQ, bQ := quant(r), quant(g), quant(b)
	stepPx := float32(stepQ) / 20
	cellPx := float32(hQ) / 20
	op := a
	if op < 0 {
		op = 0
	} else if op > 1 {
		op = 1
	}
	if op <= 0 {
		return float32(math.Ceil(float64(gameskin.GlyphMeasure(text)*stepPx))) / sc, float32(math.Ceil(float64(cellPx))) / sc
	}
	Hpx := int(math.Ceil(float64(cellPx)))
	cursor := float32(0)
	for i := 0; i < len(text); i++ {
		ch := text[i]
		adv := gameskin.GlyphAdvance(ch)
		advPx := adv * stepPx
		if gameskin.GlyphIndex(ch) >= 0 {
			// 与 BakeGlyphText 相同的 FUN_0016f680 排版：字形 quad 宽 = step，高 = cellH，
			// x = cursor + (advPx − step)/2（与整串烘焙时的像素取整一致）。
			qx0 := int(math.Round(float64(cursor + (advPx-stepPx)*0.5)))
			qw := int(math.Round(float64(stepPx)))
			if qw < 1 {
				qw = 1
			}
			name := fmt.Sprintf("hudglyph1/%c/%d/%d/%d/%d/%d", ch, stepQ, hQ, rQ, gQ, bQ)
			if !c.r.HasImage(name) {
				Wpx, Hc, pix := gameskin.BakeGlyphCell(ch, stepPx, cellPx, float32(rQ)/255, float32(gQ)/255, float32(bQ)/255)
				if Wpx > 0 && Hc > 0 && len(pix) > 0 {
					c.r.PutImage(name, Wpx, Hc, pix)
					c.trackGlyphImage(name)
				}
			}
			if c.r.HasImage(name) {
				l := x + float32(qx0)/sc
				w := float32(qw) / sc
				h := float32(Hpx) / sc
				dst := render.Rect{L: l, T: y, R: l + w, B: y + h}
				if op >= 0.999 {
					c.r.DrawImage(name, dst)
				} else {
					c.r.DrawImageOpacity(name, dst, op)
				}
			}
		}
		cursor += advPx
	}
	return float32(math.Ceil(float64(gameskin.GlyphMeasure(text)*stepPx))) / sc, float32(Hpx) / sc
}

// trackGlyphImage 记录新建的字形位图；超过 512 张时释放最旧 64 张（含 GPU 位图），防止演奏中无限增长。
func (c *canvas) trackGlyphImage(name string) {
	if c == nil || c.App == nil || c.r == nil {
		return
	}
	a := c.App
	a.glyphOrder = append(a.glyphOrder, name)
	if len(a.glyphOrder) > 512 {
		for _, old := range a.glyphOrder[:64] {
			c.r.RemoveImage(old)
		}
		a.glyphOrder = append(a.glyphOrder[:0], a.glyphOrder[64:]...)
	}
}

// demoOfficialGaugeGeomFor 计算演示布局下 1P 底部 CLEAR GAUGE 的最终几何（v3.9 用户要求）：
// 进度条（外框中心）放在红色主判定线上方「两个音符直径」的高度处（音符直径 = L.noteSize(36)），
// 其余尺寸/文字仍沿用 FUN_0016d668 / shader_8/9 公式。
// 官方布局里外框中心 = paramY = bottom − 133s，因此传入 bottom = judgeY − 2·noteDia + 133s，
// 使外框中心正好落在 judgeY − 2·noteDia（底边距判定线 = 2·noteDia − 17s）。
func demoOfficialGaugeGeomFor(L demoLayout) demoOfficialGaugeGeom {
	return demoOfficialGaugeGeomForSide(L, false)
}

// demoOfficialGaugeGeomForSide 计算指定半场的 CLEAR GAUGE 几何：
//   - upper=false：1P 红色下半场，外框中心在红判定线上方 2·noteDia；
//   - upper=true ：2P 蓝色上半场（FUN_0016d668 param_7=1），按场地 180° 对称镜像，
//     外框中心在蓝判定线下方 2·noteDia（两行 HUD 之间留白更大，符合 v3.10 共用场地语义）。
//
// 演示在桌面正向查看，因此顶部 gauge 的文字/轨道保持正向可读，不旋转 180°。
func demoOfficialGaugeGeomForSide(L demoLayout, upper bool) demoOfficialGaugeGeom {
	v := L.courtR
	if upper {
		v = L.courtB
	}
	if !v.valid() {
		return demoOfficialGaugeGeom{}
	}
	s := float32(v.unit)
	if s <= 0 {
		return demoOfficialGaugeGeom{}
	}
	viewportW := v.boxR - v.boxL
	centerX := (v.boxL + v.boxR) * 0.5
	judgeY := v.lineY(1)
	noteDia := L.noteSize(v.side, 36)
	if upper {
		// 官方 paramY = bottom − 133s → 传入 bottom = judgeY + 2·noteDia + 133s。
		return demoOfficialGaugeLayout(centerX, judgeY+2*noteDia+133*s, viewportW, s)
	}
	return demoOfficialGaugeLayout(centerX, judgeY-2*noteDia+133*s, viewportW, s)
}

// demoHudColor4 把 .so 的 RGBA 浮点数组转成渲染颜色。
func demoHudColor4(c4 [4]float32) render.Color {
	return render.Color{R: c4[0], G: c4[1], B: c4[2], A: c4[3]}
}

// drawDemoOfficialGauge 按 .so shader_8/9 的几何绘制一条 CLEAR GAUGE（底部 P1 / 顶部 P2 共用）。
func drawDemoOfficialGauge(c *canvas, g demoOfficialGaugeGeom, s float32, percent float64) {
	if c == nil || c.r == nil || g.frameW <= 0 || g.trackW <= 1 {
		return
	}
	// 外框（shape0）：paint 深色填充 + trim 亮边描边（stroke=1.4s）。
	fill := rgba(0.027*255, 0.082*255, 0.102*255, 0.78)
	edge := rgba(0.84*255, 0.94*255, 0.98*255, 0.87)
	c.roundBoxBorder(g.frameX, g.frameY, g.frameW, g.frameH, g.radius, fill, edge, g.stroke)

	// 标签（shape1）：CLEAR GAUGE
	drawOfficialGlyphText(c, "CLEAR GAUGE", g.labelX, g.labelY, s*8, s*11, 0.93, 0.98, 1.0, 0.97)

	// 轨道（shape2）：按物理像素烘焙上升条并填充到当前 gauge 比例。
	frac := float32(percent / 100.0)
	wpx := int(math.Round(float64(g.trackW * c.scale)))
	hpx := int(math.Round(float64(g.trackH * c.scale)))
	if wpx < 1 {
		wpx = 1
	}
	if hpx < 1 {
		hpx = 1
	}
	bucket := int(math.Round(float64(frac) * 200))
	if bucket < 0 {
		bucket = 0
	} else if bucket > 200 {
		bucket = 200
	}
	tex := fmt.Sprintf("hud/track/%dx%d/%d", wpx, hpx, bucket)
	if !c.r.HasImage(tex) {
		pix := bakeDemoGaugeTrack(wpx, hpx, float32(bucket)/200, s*c.scale)
		if len(pix) == 0 {
			return
		}
		c.r.PutImage(tex, wpx, hpx, pix)
	}
	c.r.DrawImage(tex, render.Rect{L: g.trackX, T: g.trackY, R: g.trackX + g.trackW, B: g.trackY + g.trackH})

	// 70% 刻度（shape0 金色竖条，固定位于轨道 70% 处）。
	gold := rgba(1.0*255, 0.78*255, 0.36*255, 0.94)
	c.roundBoxBorder(g.markX, g.markY, g.markW, g.markH, g.markRadius, gold, render.Color{}, g.markStroke)

	// 百分比（shape1）：轨道右侧一位小数。
	pct := demoGaugePercentText(percent)
	drawOfficialGlyphText(c, pct, g.pctX, g.pctY, g.pctCharStep, g.pctCellH, 0.93, 0.98, 1.0, 0.97)
}

// drawDemoScoreRow 绘制 FUN_0016c0e0 的一行分数（glyph 文本）。
func drawDemoScoreRow(c *canvas, g demoScoreGeom, col [4]float32) {
	if c == nil || c.r == nil || g.Text == "" || g.CharStep <= 0 || g.CellH <= 0 {
		return
	}
	drawOfficialGlyphText(c, g.Text, g.X, g.Y, g.CharStep, g.CellH, col[0], col[1], col[2], col[3])
}

// drawDemoJRGauge 绘制 FUN_0016e040 的新样式 JUST REFLEC GAUGE（外框/标签/库存块/进度条）。
func drawDemoJRGauge(c *canvas, centerX, y, s float32, jrPercent float64, stock int, secondTeam, flip bool) {
	if c == nil || c.r == nil || s <= 0 {
		return
	}
	g := demoJRGaugeLayout(centerX, y, s, 1.0, jrPercent, stock, secondTeam, flip)
	if g.Frame.W <= 0 || g.Frame.H <= 0 {
		return
	}
	base := demoHudColor4(g.FrameBase)
	// 外框
	c.roundBoxBorder(g.Frame.X, g.Frame.Y, g.Frame.W, g.Frame.H, g.FrameRadius,
		base, demoHudColor4(g.FrameEdge), g.FrameStroke)
	// 标签 JUST REFLEC GAUGE
	drawOfficialGlyphText(c, g.Label, g.LabelX, g.LabelY, g.LabelCharStep, g.LabelCellH,
		g.LabelColor[0], g.LabelColor[1], g.LabelColor[2], g.LabelColor[3])
	// 库存块（24s×18s）+ 数字/MAX
	panelBase := demoHudColor4(g.PanelBase)
	panelEdge := demoHudColor4(g.PanelEdge)
	c.roundBoxBorder(g.Icon.X, g.Icon.Y, g.Icon.W, g.Icon.H, g.IconRadius, panelBase, panelEdge, g.IconStroke)
	drawOfficialGlyphText(c, g.Stock, g.StockX, g.StockY, g.StockCharStep, g.StockCellH,
		g.StockColor[0], g.StockColor[1], g.StockColor[2], g.StockColor[3])
	// 进度条底
	c.roundBoxBorder(g.BarBg.X, g.BarBg.Y, g.BarBg.W, g.BarBg.H, g.BarBgRadius, panelBase, panelEdge, g.BarBgStroke)
	// 进度填充（队伍色）
	if g.BarFillOn && g.BarFill.W > 0 {
		c.roundBoxBorder(g.BarFill.X, g.BarFill.Y, g.BarFill.W, g.BarFill.H, g.BarFillR,
			demoHudColor4(g.BarFillCol), render.Color{}, 0)
	}
}

// drawDemoWindowBar 绘制 FUN_0016a374 flags[0x10] 的判定窗口条（背景/宽窗/JUST 窗/中线）。
func drawDemoWindowBar(c *canvas, g demoWindowBarGeom) {
	if c == nil || c.r == nil || g.Bg.W <= 0 || g.Bg.H <= 0 {
		return
	}
	c.roundBoxBorder(g.Bg.X, g.Bg.Y, g.Bg.W, g.Bg.H, g.BgRadius,
		demoHudColor4(g.BgFill), demoHudColor4(g.Edge), g.BgStroke)
	if g.Wide.W > 0 && g.Wide.H > 0 {
		c.roundBoxBorder(g.Wide.X, g.Wide.Y, g.Wide.W, g.Wide.H, g.WideRadius,
			demoHudColor4(g.WideFill), render.Color{}, 0)
	}
	if g.Just.W > 0 && g.Just.H > 0 {
		c.roundBoxBorder(g.Just.X, g.Just.Y, g.Just.W, g.Just.H, g.JustRadius,
			demoHudColor4(g.JustFill), render.Color{}, 0)
	}
	if g.Mid.W > 0 && g.Mid.H > 0 {
		c.roundBoxBorder(g.Mid.X, g.Mid.Y, g.Mid.W, g.Mid.H, g.MidRadius,
			demoHudColor4(g.MidFill), render.Color{}, 0)
	}
}

// drawDemoRival 绘制 FUN_0016ed9c 的 "RIVAL" 标签与 P1−P2 分差文本。
func drawDemoRival(c *canvas, g demoRivalGeom) {
	if c == nil || c.r == nil || g.LabelText == "" {
		return
	}
	drawOfficialGlyphText(c, g.LabelText, g.LabelX, g.LabelY, g.LabelCharStep, g.LabelCellH,
		g.LabelColor[0], g.LabelColor[1], g.LabelColor[2], g.LabelColor[3])
	drawOfficialGlyphText(c, g.DiffText, g.DiffX, g.DiffY, g.DiffCharStep, g.DiffCellH,
		g.DiffColor[0], g.DiffColor[1], g.DiffColor[2], g.DiffColor[3])
}

// drawDemoOfficialHud 在演示场地内绘制 .so 原版 HUD（v3.15）：
//   - 底部 1P CLEAR GAUGE（FUN_0016d668）；2P 时再加顶部 P2 CLEAR GAUGE；
//   - 分数两行（FUN_0016c0e0）：P1 下、2P 时 P2 上；
//   - JUST REFLEC GAUGE（FUN_0016e040）：P1 右侧粉紫，2P 时 P2 左侧青蓝；
//   - 判定窗口条（flags[0x10]）：底部红色判定线正上方；
//   - RIVAL 分差（flags[3] → FUN_0016ed9c）：2P 时显示 P1−P2。
//
// 注：.so 调度器 FUN_0016a374 在单人对战 CPU 时也画 P2 分数/槽；演示单人没有 CPU 对手数据，
// 因此 P2 行仅在双人谱面（红蓝两侧都有音符）显示。
func (a *App) drawDemoOfficialHud(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || c == nil || c.r == nil || !d.active {
		return
	}
	// v3.29：悠久（6 代）皮肤改用 6 代官方 gmparts HUD 贴图（分数/进度条/反射槽），
	// 几何仍沿用 .so 布局不挪位；经典皮肤继续走下方 .so 原生矢量/字形 HUD。
	if d.isReflesia() {
		a.drawDemoRfOfficialHud(c, L)
		return
	}
	v := L.courtR
	if !v.valid() {
		return
	}
	s := float32(v.unit)
	if s <= 0 {
		return
	}
	st := demoHudStatsAt(d.hits, d.hitIdx, d.two, d.diff)
	ax := demoHudAxisLayout(v.boxL, v.boxR, v.boxT, v.boxB, s)
	viewW := v.boxR - v.boxL

	// 1) CLEAR / LIFE GAUGE（FUN_0016d668）
	drawDemoOfficialGauge(c, demoOfficialGaugeGeomForSide(L, false), s, st.Gauge[0])
	if d.two {
		drawDemoOfficialGauge(c, demoOfficialGaugeGeomForSide(L, true), s, st.Gauge[1])
	}

	// 2) 判定窗口条（FUN_0016a374 flags[0x10]，Hard 67000/17000µs，其余 102000/34000µs）。
	drawDemoWindowBar(c, demoWindowBarLayout(ax.CenterX, v.boxB, s, d.diff == "Hard"))

	// 3) 分数两行（FUN_0016c0e0）：默认 P2 青蓝 / P1 紫。
	p2Col, p1Col := demoScoreColors(false)
	drawDemoScoreRow(c, demoScoreLayout(st.Score[0], ax.ScoreP1Y, ax.CenterX, viewW, s, false), p1Col)
	if d.two {
		drawDemoScoreRow(c, demoScoreLayout(st.Score[1], ax.ScoreP2Y, ax.CenterX, viewW, s, true), p2Col)
	}

	// 4) JUST REFLEC GAUGE（FUN_0016e040）：P1 粉紫 / P2 青蓝。
	drawDemoJRGauge(c, ax.JRGaugeX1, ax.ScoreP1Y, s, st.JRPercent[0], st.JRStock[0], false, false)
	if d.two {
		drawDemoJRGauge(c, ax.JRGaugeX2, ax.ScoreP2Y, s, st.JRPercent[1], st.JRStock[1], true, true)
	}

	// 5) RIVAL 分差（FUN_0016ed9c）：2P 时 P1−P2。
	if d.two {
		drawDemoRival(c, demoRivalLayout(v.boxL, ax.ScoreP1Y, s, st.Score[0], st.Score[1]))
	}
}
