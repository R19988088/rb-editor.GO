package ui

import "time"

// v3.46：6 代官方 gmexp_effect.ifs 剩余对局演出接线（悠久皮肤）：
//
//   - exp_keep（31 shape）：空 → bomdef_00..29。reflecbeat.dll 0x10165540 判定记录号映射：
//     judge==3（KEEP，长按尾/滑条末点收尾判定）→ side0 rec7 exp_keep / side1 rec11 exp_keep。
//     演示长按尾命中事件改播本序列 + 官方 judge_keep 判定字（经典皮肤不变）。
//   - exp_loop（33 shape）：空 → bom_eff_ring_01(120×120) → bom_eff_ring_02(180×180) → bom_loop00..29(100×100)。
//     DLL 0x1015c1a0 长按尾部视觉对象槽 [this+0x70]；afp 名 exp_loop + bom_loop 循环帧 → 长按按住期间在按住点
//     起爆（ring01→ring02）后循环 bom_loop00..29（30 帧 / 0.5s；触发为推定，见进度文档）。
//   - 全连 / EXC 结束演出：exp_fullcombo_you / exp_exc_you（38 shape，60fps ≈ 0.633s，两套帧序相同：
//     空 → eff_line_00(100×450) → fullcombo_eff_red(64×106) → full_ef_b03/02/b02(46×44) → onpu_02(392×318) →
//     ef_tone_00..27（28 帧音波，170×140 递增到 384×320）→ onpu_06/05/04(392×318)）；
//     fullcombo_text_you（8 shape：空 → fullcombo_text_04/06/05/03/02/01/00）；
//     exc_text_you（5 shape：空 → exc_text_03/02/01/00）；
//     fullcombo_line_{red,yellow,green,blue,purple}（2 shape：空 → 72×720 竖光柱）。
//     演出只落在悠久皮肤结束瞬间（demoFinished 后 demoRFClearShowMS），期间画面压暗并播演出，点击跳过；
//     播完/跳过后进入既有「演奏完成」卡片。
//
// 所有尺寸取自 gmexp_effect_ifs/geo/<afp>_shape<id> 四顶点（单位 1/640 屏宽；PNG = geo + 2px 边）。

// demoRFAfpFrame 是一帧 afp shape：asset=="" 表示空 shape 帧；w/h 为 geo 原生宽高（1/640 屏宽单位）。
type demoRFAfpFrame struct {
	asset string
	w, h  float32
}

const (
	demoRFExpKeepFrames = 31
	demoRFExpLoopFPS    = 60.0
	demoRFClearShowFPS  = 60.0
	demoRFClearShowMS   = 2600.0 // 全连/EXC 官方演出时长（ms）；结束后进「演奏完成」卡片
)

// demoRFExpKeepSeq 是 gmexp_effect.ifs exp_keep 的 31 个 shape：空 → bomdef_00..29（尺寸同 exp1_just 的 bomdef 段）。
var demoRFExpKeepSeq = [demoRFExpKeepFrames]demoRFAfpFrame{
	{},
	{"rf/bomdef_00", 220, 220},
	{"rf/bomdef_01", 220, 300},
	{"rf/bomdef_02", 220, 300},
	{"rf/bomdef_03", 210, 300},
	{"rf/bomdef_04", 200, 300},
	{"rf/bomdef_05", 200, 300},
	{"rf/bomdef_06", 190, 280},
	{"rf/bomdef_07", 190, 250},
	{"rf/bomdef_08", 170, 250},
	{"rf/bomdef_09", 170, 230},
	{"rf/bomdef_10", 150, 230},
	{"rf/bomdef_11", 150, 200},
	{"rf/bomdef_12", 130, 200},
	{"rf/bomdef_13", 120, 200},
	{"rf/bomdef_14", 110, 180},
	{"rf/bomdef_15", 110, 180},
	{"rf/bomdef_16", 110, 180},
	{"rf/bomdef_17", 100, 170},
	{"rf/bomdef_18", 100, 180},
	{"rf/bomdef_19", 100, 180},
	{"rf/bomdef_20", 100, 220},
	{"rf/bomdef_21", 100, 220},
	{"rf/bomdef_22", 100, 200},
	{"rf/bomdef_23", 100, 150},
	{"rf/bomdef_24", 80, 150},
	{"rf/bomdef_25", 80, 200},
	{"rf/bomdef_26", 80, 200},
	{"rf/bomdef_27", 80, 160},
	{"rf/bomdef_28", 80, 140},
	{"rf/bomdef_29", 80, 120},
}

// demoRFExpKeepFrameAt 返回长按尾命中后 age 秒对应的 exp_keep 帧。
func demoRFExpKeepFrameAt(age float64) (demoRFAfpFrame, bool) {
	if age < 0 {
		return demoRFAfpFrame{}, false
	}
	fi := int(age * demoRFHitFxFPS)
	if fi < 0 || fi >= demoRFExpKeepFrames {
		return demoRFAfpFrame{}, false
	}
	return demoRFExpKeepSeq[fi], true
}

// drawDemoRFExpKeepFx 在长按尾判定点画 exp_keep 单帧（加法混合、geo 原生尺寸，与 exp1_just/exp_damage 同口径）。
func (a *App) drawDemoRFExpKeepFx(c *canvas, L demoLayout, f demoFx, age float64, p float32) bool {
	if c == nil || c.r == nil {
		return false
	}
	fr, inSeq := demoRFExpKeepFrameAt(age)
	if !inSeq {
		return false
	}
	if fr.asset == "" {
		return true // 空 shape 帧：序列内，本帧无贴图
	}
	if !c.r.HasImage(fr.asset) {
		return false
	}
	v := L.view(f.side)
	x, y := v.pt(f.x, f.y)
	unit := v.runX() / 640.0
	w, h := fr.w*unit, fr.h*unit
	fo := float32(1)
	if p > 0.72 {
		fo = demoClamp01F((1 - p) / 0.28)
	}
	if fo <= 0 {
		return true
	}
	c.r.SetAdditive(true)
	c.pushRotate(x, y, demoRotateDeg(v))
	c.r.DrawImageOpacity(fr.asset, rect(-w/2, -h/2, w, h), fo)
	c.resetTransform()
	c.r.SetAdditive(false)
	return true
}

// demoRFExpLoopFrameAt 返回长按按住后 age 秒对应的 exp_loop 帧：
// 空 → bom_eff_ring_01 → bom_eff_ring_02 → bom_loop00..29，之后循环 bom_loop 段（30 帧）。
func demoRFExpLoopFrameAt(age float64) (demoRFAfpFrame, bool) {
	if age < 0 {
		return demoRFAfpFrame{}, false
	}
	fi := int(age * demoRFExpLoopFPS)
	switch fi {
	case 0:
		return demoRFAfpFrame{}, true
	case 1:
		return demoRFAfpFrame{"rf/bom_eff_ring_01", 120, 120}, true
	case 2:
		return demoRFAfpFrame{"rf/bom_eff_ring_02", 180, 180}, true
	}
	return demoRFAfpFrame{"rf/bom_loop" + pad2((fi-3)%30), 100, 100}, true
}

// drawDemoRFExpLoopFx 在长按按住点 (cx,cy) 画 exp_loop 单帧（加法混合，geo 原生尺寸）。
func (a *App) drawDemoRFExpLoopFx(c *canvas, v demoCourtView, cx, cy float32, o *demoObj, nowMS float64) bool {
	if c == nil || c.r == nil || o == nil {
		return false
	}
	fr, inSeq := demoRFExpLoopFrameAt((nowMS - o.hitT) / 1000.0)
	if !inSeq || fr.asset == "" {
		return false
	}
	if !c.r.HasImage(fr.asset) {
		return false
	}
	unit := v.runX() / 640.0
	w, h := fr.w*unit, fr.h*unit
	c.r.SetAdditive(true)
	c.pushRotate(cx, cy, demoRotateDeg(v))
	c.r.DrawImageOpacity(fr.asset, rect(-w/2, -h/2, w, h), 1)
	c.resetTransform()
	c.r.SetAdditive(false)
	return true
}

// demoRFClearExpSeq 是 exp_fullcombo_you / exp_exc_you 的 38 个 shape（两套帧序相同）。
var demoRFClearExpSeq = [38]demoRFAfpFrame{
	{},
	{"rf/eff_line_00", 100, 450},
	{"rf/fullcombo_eff_red", 64, 106},
	{"rf/full_ef_b03", 46, 44},
	{"rf/full_ef_02", 46, 44},
	{"rf/full_ef_b02", 46, 44},
	{"rf/onpu_02", 392, 318},
	{"rf/ef_tone_00", 170, 140},
	{"rf/ef_tone_01", 80, 100},
	{"rf/ef_tone_02", 130, 160},
	{"rf/ef_tone_03", 160, 160},
	{"rf/ef_tone_04", 200, 200},
	{"rf/ef_tone_05", 220, 230},
	{"rf/ef_tone_06", 250, 240},
	{"rf/ef_tone_07", 270, 270},
	{"rf/ef_tone_08", 280, 260},
	{"rf/ef_tone_09", 280, 320},
	{"rf/ef_tone_10", 280, 320},
	{"rf/ef_tone_11", 300, 320},
	{"rf/ef_tone_12", 330, 320},
	{"rf/ef_tone_13", 330, 320},
	{"rf/ef_tone_14", 330, 320},
	{"rf/ef_tone_15", 300, 320},
	{"rf/ef_tone_16", 384, 320},
	{"rf/ef_tone_17", 384, 320},
	{"rf/ef_tone_18", 384, 320},
	{"rf/ef_tone_19", 384, 320},
	{"rf/ef_tone_20", 384, 320},
	{"rf/ef_tone_21", 384, 320},
	{"rf/ef_tone_22", 384, 320},
	{"rf/ef_tone_23", 384, 320},
	{"rf/ef_tone_24", 384, 320},
	{"rf/ef_tone_25", 384, 320},
	{"rf/ef_tone_26", 384, 320},
	{"rf/ef_tone_27", 384, 320},
	{"rf/onpu_06", 392, 318},
	{"rf/onpu_05", 392, 318},
	{"rf/onpu_04", 392, 318},
}

// demoRFClearFcTextSeq 是 fullcombo_text_you 的 8 个 shape（逐帧替换显示，末帧为完整 284×190 图）。
var demoRFClearFcTextSeq = [8]demoRFAfpFrame{
	{},
	{"rf/fullcombo_text_04", 56, 54},
	{"rf/fullcombo_text_06", 40, 52},
	{"rf/fullcombo_text_05", 70, 54},
	{"rf/fullcombo_text_03", 128, 100},
	{"rf/fullcombo_text_02", 44, 54},
	{"rf/fullcombo_text_01", 58, 54},
	{"rf/fullcombo_text_00", 284, 190},
}

// demoRFClearExcTextSeq 是 exc_text_you 的 5 个 shape（末帧 exc_text_00 216×142 完整图）。
var demoRFClearExcTextSeq = [5]demoRFAfpFrame{
	{},
	{"rf/exc_text_03", 522, 70},
	{"rf/exc_text_02", 182, 144},
	{"rf/exc_text_01", 268, 142},
	{"rf/exc_text_00", 216, 142},
}

// demoRFClearLineColors 是 fullcombo_line_* 五色竖光柱（72×720），从左到右排布。
var demoRFClearLineColors = [5]string{"red", "yellow", "green", "blue", "purple"}

// demoRFClearShowKind 返回悠久皮肤结束演出类型：0=无（非全连），1=FULL COMBO，2=EXCELLENT（全 JUST 全连）。
func (a *App) demoRFClearShowKind(d *demoState) int {
	if d == nil || len(d.hits) == 0 {
		return 0
	}
	hst := demoHudStatsAt(d.hits, len(d.hits), d.two, d.diff)
	fc := hst.Miss[0] == 0 && hst.Total[0] > 0
	if d.two {
		fc = fc && hst.Miss[1] == 0 && hst.Total[1] > 0
	}
	if !fc {
		return 0
	}
	exc := hst.Judges[0][demoJudgeJust] == hst.Total[0]
	if d.two {
		exc = exc && hst.Judges[1][demoJudgeJust] == hst.Total[1]
	}
	if exc {
		return 2
	}
	return 1
}

// demoRFClearShowActiveAt 报告 nowMS（墙钟毫秒）时刻悠久皮肤全连/EXC 演出是否正在进行。
func (a *App) demoRFClearShowActiveAt(nowMS float64) bool {
	d := a.demo
	if d == nil || d.phase != demoFinished || !d.isReflesia() || d.finishAtMS <= 0 || d.clearShowSkip {
		return false
	}
	if a.demoRFClearShowKind(d) == 0 {
		return false
	}
	age := nowMS - d.finishAtMS
	return age >= 0 && age < demoRFClearShowMS
}

// drawDemoRFClearShow 在悠久皮肤演奏结束瞬间播官方全连/EXC 演出；返回 true 表示本帧由演出接管（不画完成卡片）。
func (a *App) drawDemoRFClearShow(c *canvas, L demoLayout) bool {
	d := a.demo
	if c == nil || c.r == nil || d == nil || !a.demoRFClearShowActiveAt(float64(time.Now().UnixMilli())) {
		return false
	}
	nowMS := float64(time.Now().UnixMilli())
	if !a.demoRFClearShowActiveAt(nowMS) {
		return false
	}
	age := nowMS - d.finishAtMS
	kind := a.demoRFClearShowKind(d)
	// v3.63：优先走按 RecollectBeat 官方 rbrender 对齐的新结束演出（遮罩/爆裂/逐字文字/五色光柱）。
	if a.demoRFClearFinishDraw(c, L, d, kind, age) {
		return true
	}
	_ = kind
	cx, cy := c.w/2, L.midY()
	unit := c.w / 640.0
	fo := float32(1)
	if rem := demoRFClearShowMS - age; rem < 350 {
		fo = demoClamp01F(float32(rem / 350))
	}
	c.r.FillRect(rect(0, 0, c.w, c.h), rgba(4, 7, 12, 0.55*fo))

	// 五色竖光柱：从中心向外展开（260ms easeOut），前 130ms 淡入。
	c.r.SetAdditive(true)
	spread := float32(1)
	if age < 260 {
		t := float32(age / 260)
		spread = 1 - (1-t)*(1-t)*(1-t)
	}
	lineFo := float32(1)
	if age < 130 {
		lineFo = float32(age / 130)
	}
	for i, col := range demoRFClearLineColors {
		asset := "rf/fullcombo_line_" + col
		if !c.r.HasImage(asset) {
			continue
		}
		lw, lh := 72*unit, 720*unit
		off := float32(i-2) * 96 * unit * spread
		c.r.DrawImageOpacity(asset, rect(cx+off-lw/2, cy-lh/2, lw, lh), lineFo*fo)
	}
	// 官方 38 帧爆裂序列（60fps，播完后保持末帧 onpu_04）。
	efi := int(age * demoRFClearShowFPS / 1000.0)
	if efi >= len(demoRFClearExpSeq) {
		efi = len(demoRFClearExpSeq) - 1
	}
	if fr := demoRFClearExpSeq[efi]; fr.asset != "" && c.r.HasImage(fr.asset) {
		w, h := fr.w*unit, fr.h*unit
		c.r.DrawImageOpacity(fr.asset, rect(cx-w/2, cy-h/2, w, h), fo)
	}
	c.r.SetAdditive(false)

	// 全连 / EXC 文字序列（280ms 起逐帧替换，播完后保持完整图；普通 alpha 混合）。
	if age >= 280 {
		var seq []demoRFAfpFrame
		if kind == 2 {
			seq = demoRFClearExcTextSeq[:]
		} else {
			seq = demoRFClearFcTextSeq[:]
		}
		ti := int((age - 280) * demoRFClearShowFPS / 1000.0)
		if ti >= len(seq) {
			ti = len(seq) - 1
		}
		if fr := seq[ti]; fr.asset != "" && c.r.HasImage(fr.asset) {
			w, h := fr.w*unit, fr.h*unit
			c.r.DrawImageOpacity(fr.asset, rect(cx-w/2, cy-h/2, w, h), fo)
		}
	}
	return true
}
