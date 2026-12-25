package ui

import (
	"math"
	"strconv"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// v3.49：悠久（6 代 REFLEC BEAT 悠久のリフレシア）演奏模式官方几何对齐。
//
// 依据（RecollectBeat 对 6 代官方反推，均已与 6 代解包贴图/场景数据核对）：
//   - 场地 768×1360 逻辑像素（非 5 代 640×1024）；
//   - 判定线 y=1098（1P 下）/ 204（2P 上）；入场线 y=276（距判定线 72）；
//     上排（TOP）落点线 y=871（距判定线 227）；边界线 y=80 / 1222；
//   - 主轨 7 条中心 x=96,192,…,672（间距 96）；上排 3 条 x=128,384,640；
//   - 音符原生直径 72px（=屏宽 9.375%，不是旧版的 72/640=11.25%）；长条画布宽 92px；
//   - HUD 坐标（gmparts 场景 cl_gauge_you / score / combo，单位同为 768×1360 像素）：
//     1P：分数数字中心 (384,624)（4 位、步进 44px，贴图 46×58）、标签 (384,582)；
//     连击数字中心 (384,737)（86×108，步进 84）、标签 (384,807)；
//     CLEAR GAUGE 底座 cl_gauge_base_you 中心 (384,968)（514×88），
//     进度条中心 (384,973)（502×20，填充自 x=134 起 420×20），
//     JR 反射槽 5 段 98×16 中心 x=184+100i、y=947；
//     判定计数 JUST/GREAT/GOOD/KEEP/MISS 标签中心 x=566/464/364/263/164、y=997，
//     数字中心 y=996、右起 x=618/518/418/317/217 步进 9（4 位）；
//     达成率三位整数 + 一位小数中心（446/456/468/484 + 127 = 573/583/595/611，y≈973..975），
//     % 符号中心 (614,975)。
//     2P 对手（侧 1）：分数 (384,516)/标签 560，连击 (384,300)/标签 269，
//     GAUGE 底座中心 y = 204 + 156 = 360，JR 槽 y=354。
//
// 换算口径：官方逻辑像素在屏幕上的比例 = 场地宽度 / 768。
// afp 命中特效等历史常量仍按「1/640 屏宽」口径（v3.48 已验收），保持不变。

const (
	demoRFW         = 768.0
	demoRFH         = 1360.0
	demoRFJudgeY    = 1098.0 // 1P（下）判定线 y
	demoRFOppJudgeY = 204.0  // 2P（上）判定线 y
	demoRFEntryY    = 276.0  // 入场线（距判定线 72）
	demoRFAuxY      = 871.0  // 上排（TOP）落点线（距 1P 判定线 227）
	demoRFLaneW     = 96.0
	demoRFNotePx    = 72.0
)

// demoRFPxPerCourtY 是官方纵向像素 / court y 单位换算（court y=1 ↔ 1P 判定线 1098，
// court y=demoYStart ↔ 入场线 276）。
func demoRFPxPerCourtY() float64 {
	return (demoRFJudgeY - demoRFEntryY) / (1.0 - demoYStart)
}

// demoRFTopYCourt 是 6 代官方上排落点线在 court 坐标里的 y（使 lineY 恰好落在官方 y=871）。
var demoRFTopYCourt = 1.0 - (demoRFJudgeY-demoRFAuxY)/demoRFPxPerCourtY()

// demoRFMainX 是 6 代官方 7 条主轨中心（96..672 / 768）。
var demoRFMainX = [7]float64{
	96.0 / demoRFW, 192.0 / demoRFW, 288.0 / demoRFW, 384.0 / demoRFW,
	480.0 / demoRFW, 576.0 / demoRFW, 672.0 / demoRFW,
}

// demoRFTopX 是 6 代官方 3 条上排轨中心（128 / 384 / 640 / 768）。
var demoRFTopX = [3]float64{128.0 / demoRFW, 384.0 / demoRFW, 640.0 / demoRFW}

// demoLaneSet 是一套轨位/上排落点几何（经典 5 代 .so 口径 或 悠久 6 代官方口径）。
type demoLaneSet struct {
	main     [7]float64
	top      [3]float64
	topY     float64
	bigInset float64 // BigBang 大横条（360 宽）中心距左右边缘的距离（court x 比例）
}

var (
	demoLanesClassic  = demoLaneSet{main: demoMainX, top: demoTopX, topY: demoYEndTop, bigInset: 180.0 / 640.0}
	demoLanesReflesia = demoLaneSet{main: demoRFMainX, top: demoRFTopX, topY: demoRFTopYCourt, bigInset: 180.0 / demoRFW}
)

// rfUnit 返回 6 代官方逻辑像素（768 宽口径）到屏幕像素的换算比例。
// 经典场地（640 口径 / 测试里手搭的经典 view）沿用 runX()/640，保持历史行为。
func (v demoCourtView) rfUnit() float32 {
	if v.reflesia {
		return v.runX() / float32(demoRFW)
	}
	return v.runX() / 640.0
}

// makeDemoReflesiaCourtView 生成悠久（6 代）官方 768×1360 场地映射：
//   - box 为 768:1360（9:16 弱化版 0.5647）等比适配 area；
//   - 1P（flipped=false）：court y=1 ↔ 判定线 1098，court y=demoYStart ↔ 入场线 276，
//     court x 直接等于官方 x/768（主轨/上排轨即 demoRFMainX / demoRFTopX）；
//   - 2P 上方（flipped=true）：180° 翻转，court y=1 ↔ 上方判定线 204，
//     court y=demoYStart ↔ 入场线 204+822=1026，上排落点线落在 204+227=431。
func makeDemoReflesiaCourtView(side chart.Side, areaX, areaY, w, h float32, flipped bool) demoCourtView {
	v := demoCourtView{side: side, flipped: flipped, reflesia: true}
	if w <= 0 || h <= 0 {
		return v
	}
	unit := math.Min(float64(w)/demoRFW, float64(h)/demoRFH)
	if unit <= 0 {
		return v
	}
	boxW := unit * demoRFW
	boxH := unit * demoRFH
	boxL := float64(areaX) + (float64(w)-boxW)*0.5
	boxT := float64(areaY) + (float64(h)-boxH)*0.5
	boxR, boxB := boxL+boxW, boxT+boxH
	v.boxL, v.boxT, v.boxR, v.boxB = float32(boxL), float32(boxT), float32(boxR), float32(boxB)
	v.unit = unit
	pxPer := demoRFPxPerCourtY()
	if flipped {
		v.x0, v.dx = boxR, -boxW
		v.y0, v.dy = boxT+unit*(demoRFOppJudgeY+pxPer), -unit*pxPer
	} else {
		v.x0, v.dx = boxL, boxW
		v.y0, v.dy = boxT+unit*(demoRFJudgeY-pxPer), unit*pxPer
	}
	return v
}

// demoRfHud6 把官方 768×1360 逻辑坐标换算到屏幕像素。
type demoRfHud6 struct {
	ox, oy float64 // 场地 box 左上角（屏幕像素）
	s      float64 // 每逻辑像素对应的屏幕像素
}

func (h demoRfHud6) x(px float64) float32 { return float32(h.ox + px*h.s) }
func (h demoRfHud6) y(py float64) float32 { return float32(h.oy + py*h.s) }

// sprite 以官方逻辑中心 (cx, cy) 居中绘制素材（PNG 自带 1px 外边距，按 PNG 像素等比放大即为官方视觉尺寸）。
func (h demoRfHud6) sprite(c *canvas, asset string, cx, cy float64, alpha float32) bool {
	if c == nil || c.r == nil || !c.r.HasImage(asset) {
		return false
	}
	iw, ih := c.r.ImageSize(asset)
	if iw <= 0 || ih <= 0 {
		return false
	}
	w, hh := float32(float64(iw-2)*h.s), float32(float64(ih-2)*h.s)
	rc := rect(h.x(cx)-w/2, h.y(cy)-hh/2, w, hh)
	if alpha < 0.999 {
		c.r.DrawImageOpacity(asset, rc, alpha)
	} else {
		c.r.DrawImage(asset, rc)
	}
	return true
}

// fillLeft 以官方逻辑左缘 left 为锚绘制一段宽度 width 的裁剪填充（用于进度条/JR 槽）。
func (h demoRfHud6) fillLeft(c *canvas, asset string, left, width, cy, artW float64, alpha float32) bool {
	if c == nil || c.r == nil || width <= 0 || !c.r.HasImage(asset) {
		return false
	}
	iw, ih := c.r.ImageSize(asset)
	if iw <= 0 || ih <= 0 {
		return false
	}
	w, hh := float32(float64(iw-2)*h.s), float32(float64(ih-2)*h.s)
	cx := left + artW/2
	x0 := h.x(left - 1)
	x1 := h.x(left + width)
	c.r.PushClip(render.Rect{L: x0, T: h.y(cy) - hh/2 - 1, R: x1, B: h.y(cy) + hh/2 + 1})
	rc := rect(h.x(cx)-w/2, h.y(cy)-hh/2, w, hh)
	if alpha < 0.999 {
		c.r.DrawImageOpacity(asset, rc, alpha)
	} else {
		c.r.DrawImage(asset, rc)
	}
	c.r.PopClip()
	return true
}

// digitsCentered 以官方步进 advance 绘制右对齐数字（居中于 cx），最多 maxDigits 位。
func (h demoRfHud6) digitsCentered(c *canvas, value uint64, maxDigits int, prefix string, cx, cy, advance float64, alpha float32) {
	if maxDigits <= 0 {
		maxDigits = 1
	}
	count := 1
	if maxDigits > 1 {
		for t := value; t >= 10 && count < maxDigits; t /= 10 {
			count++
		}
	}
	x := cx + float64(count-1)*advance/2
	num := value
	for i := 0; i < count; i++ {
		h.sprite(c, prefix+pad2(int(num%10)), x, cy, alpha)
		num /= 10
		x -= advance
	}
}

// v3.77：提取 JR/CLEAR GAUGE 三行面板绘制，HARD 与普通难度共用同一套 cl_gauge_base 面板与坐标。
func (a *App) drawDemoRfGaugeBlock(c *canvas, h demoRfHud6, rs demoRFStats, k int, col string, rival bool, jrY, gaugeY float64, danger bool) {
	hudX := 384.0
	// ── CLEAR GAUGE 块（底座 + JR 槽 + 进度条 + 判定计数 + 达成率）──
	if !rival {
		h.sprite(c, "rf/cl_gauge_base_you", hudX, gaugeY, 1)
	} else {
		h.sprite(c, "rf/cl_gauge_base_rival", hudX, gaugeY, 1)
	}

	// JustReflec 充能槽：5 段 98×16，中心 x=184+100i，每段 100 点（官方 gauge 0..500）
	jrAsset := "rf/jr_gauge_tubu_red"
	if col == "blue" {
		jrAsset = "rf/jr_gauge_tubu_blue"
	}
	for i := 0; i < 5; i++ {
		segX := hudX - 200.0 + 100.0*float64(i)
		segFrac := demoClamp01(float64(rs.Charge[k]-100*i) / 100.0)
		c.r.FillRect(rect(h.x(segX-49), h.y(jrY-8), float32(98*h.s), float32(16*h.s)), rgba(30, 26, 38, 0.62))
		if segFrac > 0 {
			h.fillLeft(c, jrAsset, segX-49, 98*segFrac, jrY, 98, 0.85)
		}
	}

	// CLEAR GAUGE 进度条：cl_gauge_line 502×20 居中 (384,973)，填充自 x=134 起 420×20（0..10000 映射 0..420px）
	frac := demoClamp01(float64(rs.ClearBP[k]) / 10000.0)
	if danger {
		drawDemoRFDangerZoneBar(c, h, rs, k)
	} else {
		h.sprite(c, "rf/cl_gauge_line", hudX, 973, 0.92)
		if frac > 0 {
			h.fillLeft(c, "rf/cl_gauge", 134, 420*frac, 973, 420, 0.78)
		}
	}

	if !rival {
		// 判定计数行（JUST/GREAT/GOOD/KEEP/MISS）：标签 x=566/464/364/263/164 y=997；数字右起 618/518/418/317/217，y=996
		labelNames := [5]string{"just", "great", "good", "keep", "miss"}
		labelX := [5]float64{566, 464, 364, 263, 164}
		rightX := [5]float64{618, 518, 418, 317, 217}
		vals := rs.Judges[k]
		for i := 0; i < 5; i++ {
			alpha := float32(1)
			if vals[i] == 0 {
				alpha = 0.5
			}
			h.sprite(c, "rf/cl_gauge_judge_"+labelNames[i], labelX[i], 997, alpha)
			v := vals[i]
			for d := 0; d < 4; d++ {
				h.sprite(c, "rf/cl_gauge_judge_as_"+pad2(v%10), rightX[i]-9.0*float64(d), 996, alpha)
				v /= 10
			}
		}

		// 达成率：整数三位（百位仅在 ≥100 时显示）+ 小数一位 + %（官方 achievement_tenths = floor(达成率×1000)）
		// DANGER ZONE 模式下达成率已显示在红条右侧白框内，不再重复绘制 AR 数字。
		if !danger {
			rate := rs.RateTenths[k]
			if rate < 0 {
				rate = 0
			} else if rate > 1000 {
				rate = 1000
			}
			h.sprite(c, "rf/cl_gauge_ars_as_white_"+pad2(rate%10), 611, 975, 1)
			rate /= 10
			for i, ax := range [3]struct{ x, y float64 }{{595, 973}, {583, 973}, {573, 973}} {
				if i > 1 && rate == 0 {
					break
				}
				h.sprite(c, "rf/cl_gauge_ar_as_white_"+pad2(rate%10), ax.x, ax.y, 1)
				rate /= 10
			}
			h.sprite(c, "rf/cl_gauge_ar_per_white", 614, 975, 1)
		}
	}
}

// drawDemoRFDangerZoneBar 绘制官方 HARD 低达成率时的 DANGER ZONE 红条（替换 CLEAR GAUGE 进度条行 + 达成率数字）。
// 对齐官方截图：红条 x 134..548（y 963..983），右侧白色边框百分比框 x 553..636 内显示达成率（如 7.5%）。
func drawDemoRFDangerZoneBar(c *canvas, h demoRfHud6, rs demoRFStats, k int) {
	if c == nil || c.r == nil {
		return
	}
	y := h.y(963)
	hh := float32(20 * h.s)
	lx := h.x(134)
	barW := float32(414 * h.s)
	// 红色渐变条（上亮下暗 + 细白边）
	c.r.FillRect(rect(lx, y, barW, hh), render.Hex(0xd2222a))
	c.r.FillRect(rect(lx, y, barW, hh*0.46), render.Hex(0xf05240))
	c.r.FillRect(rect(lx, y+hh*0.74, barW, hh*0.26), render.Hex(0x8d121a))
	c.r.FillRect(rect(lx, y, barW, float32(1.6*h.s)), render.Hex(0xffd9c0))
	c.r.FillRect(rect(lx, y+hh-float32(1.6*h.s), barW, float32(1.6*h.s)), render.Hex(0x5a0a10))
	// 白色衬线 DANGER ZONE（左对齐，离左边约 4px）
	st := c.textStyle(float32(13.5*h.s), 800, render.Hex(0xfff2ea))
	st.Align = 0
	st.VAlign = 1
	c.r.PushClip(rect(lx, y-1, barW, hh+2))
	c.text("DANGER ZONE", rect(lx+float32(4*h.s), y-1, barW, hh+2), st)
	c.r.PopClip()
	// 右侧百分比框（白底描边 + 深色衬线数字，如 0.0% / 7.5%）
	bx := h.x(553)
	bw := float32(83 * h.s)
	c.r.FillRect(rect(bx, y-1, bw, hh+2), render.Hex(0xf2e8d8))
	c.r.FillRect(rect(bx+float32(1.8*h.s), y+float32(0.8*h.s), bw-float32(3.6*h.s), hh+float32(0.4*h.s)), render.Hex(0x160c10))
	rate := rs.RateTenths[k]
	if rate < 0 {
		rate = 0
	}
	if rate > 1000 {
		rate = 1000
	}
	pct := strconv.Itoa(rate/10) + "." + strconv.Itoa(rate%10) + "%"
	pst := c.textStyle(float32(16*h.s), 700, render.Hex(0xfff8ee))
	pst.Align = 1
	pst.VAlign = 1
	c.text(pct, rect(bx, y-2, bw-float32(8*h.s), hh+4), pst)
}

// drawDemoRfHud6Side 画一侧的 6 代官方 HUD（sideIdx 0=本地 YOU / 1=2P 对手 RIVAL）。
// v3.50：数值改用 6 代原版规则（demoRFStats：6/4/2/1 计分、充能 0..500、达成率十分位、CLEAR GAUGE 曲线）。
func (a *App) drawDemoRfHud6Side(c *canvas, h demoRfHud6, rs demoRFStats, k int, col string, rival bool) {
	hudX := 384.0
	scoreY, scoreLabelY := 624.0, 582.0
	comboY, comboLabelY := 737.0, 807.0
	jrY := 947.0
	gaugeY := 968.0
	if rival {
		scoreY, scoreLabelY = 516.0, 560.0
		comboY, comboLabelY = 300.0, 269.0
		jrY = 354.0
		gaugeY = demoRFOppJudgeY + 156.0
	}
	unbroken := rs.Judges[k][4] == 0

	// ── 分数：score_as_small_{red,blue} 46×58（步进 44，最多 4 位）+ score_you/rival 标签 ──
	scoreLabel := "rf/score_you_" + col
	if rival {
		scoreLabel = "rf/score_rival_" + col
	}
	h.sprite(c, scoreLabel, hudX, scoreLabelY, 1)
	h.digitsCentered(c, uint64(rs.Score[k]), 4, "rf/score_as_small_"+col+"_", hudX, scoreY, 44, 1)

	// ── 连击：本地 combo_big_as_{yellow,white}（86×108 步进 84）/ 对手 combo_small_as_*（28×36 步进 28）
	// 未断连（无 MISS）→ 黄；断连 → 白（官方 score.rs：yellow = unbroken，white = broken）──
	combo := rs.Combo[k]
	if rival {
		label := "rf/combo_small_white"
		prefix := "rf/combo_small_as_white_"
		if unbroken {
			label = "rf/combo_small_yellow"
			prefix = "rf/combo_small_as_yellow_"
		}
		h.sprite(c, label, hudX, comboLabelY, 1)
		if combo > 0 {
			h.digitsCentered(c, uint64(combo), 4, prefix, hudX, comboY, 28, 1)
		}
	} else {
		label := "rf/combo_big_white"
		prefix := "rf/combo_big_as_white_"
		if unbroken {
			label = "rf/combo_big_yellow"
			prefix = "rf/combo_big_as_yellow_"
		}
		h.sprite(c, label, hudX, comboLabelY, 1)
		if combo > 0 {
			h.digitsCentered(c, uint64(combo), 4, prefix, hudX, comboY, 84, 1)
		}
	}

	a.drawDemoRfGaugeBlock(c, h, rs, k, col, rival, jrY, gaugeY, false)
}

// drawDemoRfOfficialHud6 是悠久（6 代）皮肤官方对局 HUD（取代旧 .so 布局混合版）。
func (a *App) drawDemoRfOfficialHud6(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || c == nil || c.r == nil || !d.active {
		return
	}
	v := L.courtR
	if !v.valid() {
		return
	}
	h := demoRfHud6{ox: float64(v.boxL), oy: float64(v.boxT), s: float64(v.rfUnit())}
	// v3.68：BigBang 命中时 HUD 全部子元素按官方 BUILTIN_X 曲线水平晃动（逻辑像素 × 比例）。
	if dx, _ := a.demoHudSwingNow(); dx != 0 {
		h.ox += float64(dx) * h.s
	}
	rs := demoRFStatsAt(d.hits, d.hitIdx, d.two, d.diff, demoRFBaseObjects(d))
	// v3.50：HARD 难度使用官方 HARD/HP HUD（hard.rs）：HP 条 + JR 面板 + HP 数字 + 连击 + 判定行。
	if L.hard {
		a.drawDemoRfHardHud6(c, h, L, rs)
		a.drawDemoRFDangerOverlay(c, h, L, rs)
		return
	}
	// v3.77：与框体一致，YOU 在左用蓝色、RIVAL 在右用红色。
	localCol, rivalCol := "blue", "red"
	a.drawDemoRfHud6Side(c, h, rs, 0, localCol, false)
	if d.two {
		a.drawDemoRfHud6Side(c, h, rs, 1, rivalCol, true)
	}
}
