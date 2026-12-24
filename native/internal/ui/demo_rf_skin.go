package ui

import (
	"math"
	"strconv"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// v3.29：悠久（REFLEC BEAT 悠久のリフレシア / 6 代）皮肤补全。
//
// 素材来源（6 代官方包，全部从 IFS 原样解包入库 internal/assets/rf/）：
//   - gmexp_00.ifs exp1_just：bomdef_31（起爆前尘）→ bomdef_00..29（30 帧蓝白弧爆闪），
//     对局内普通命中（JUST/GREAT/GOOD）专用，替代 5 代 gm_red/blue_classic 爆炸。
//   - gmparts.ifs：judge_just_00..03 / judge_great / judge_good / judge_keep / judge_miss 判定字；
//     combo_big_as_yellow_00..09 + combo_big_yellow 连击数字/标签；
//     score_as_small_{red,blue}_00..09 + score_you_{red,blue} 分数数字/标签；
//     cl_gauge_line / cl_gauge（普通）/ hard_gauge_line / hard_gauge（Hard）进度条与填充；
//     cl_gauge_ars_as_white_00..09 + cl_gauge_pct_white 百分比；
//     jr_gauge_tubu_{red,blue} 反射槽填充。
//
// 注：bomdef_* 为黑底不透明 RGB（alpha=255），按官方加法发光混合绘制；
// gmparts 的判定字/数字带真实 alpha，走普通 alpha 混合。

// v3.48：按 6 代官方 afp 时间线（与在线站 anim json 同源）校正 exp1_just：
// 官方共 40 帧（@60fps）：主爆炸 bomdef_00..29 占第 0..29 帧（逐帧替换），同时另有
// 两根常驻子层 bomdef_31 向上光柱贯穿第 0..39 帧（第 12 帧起宽系数 a=0 不可见，见 demoRFHitColumnsUX）。
// 旧版把 afplist 的 32 个 shape 误当作 32 帧（空→bomdef_31→bomdef_00..29）逐帧替换，漏掉了光柱的真实拉伸与时长。
const demoRFHitFxFrames = 40

// demoRFHitFxOrder 是 exp1_just 第 f 帧的主爆炸编号（0..29）；30..39 帧主爆炸已结束记 -1。
var demoRFHitFxOrder = func() [demoRFHitFxFrames]int {
	var o [demoRFHitFxFrames]int
	for i := range o {
		if i < 30 {
			o[i] = i
		} else {
			o[i] = -1
		}
	}
	return o
}()

// demoRFHitFxSizeUX 是 exp1_just 主爆炸 bomdef_00..29 的官方几何尺寸（单位 1/640 屏宽，取自 rbafp 评估的
// 官方 bbox）：各帧高宽比不同，不能统一当正方形拉伸（bomdef_00 220×220、bomdef_01 220×300、bomdef_10 150×230…）。
var demoRFHitFxSizeUX = [30][2]float32{
	{220, 220}, // bomdef_00
	{220, 300}, // 01
	{220, 300}, // 02
	{210, 300}, // 03
	{200, 300}, // 04
	{200, 300}, // 05
	{190, 280}, // 06
	{190, 250}, // 07
	{170, 250}, // 08
	{170, 230}, // 09
	{150, 230}, // 10
	{150, 200}, // 11
	{130, 200}, // 12
	{120, 200}, // 13
	{110, 180}, // 14
	{110, 180}, // 15
	{110, 180}, // 16
	{100, 170}, // 17
	{100, 180}, // 18
	{100, 180}, // 19
	{100, 220}, // 20
	{100, 220}, // 21
	{100, 200}, // 22
	{100, 150}, // 23
	{80, 150},  // 24
	{80, 200},  // 25
	{80, 200},  // 26
	{80, 160},  // 27
	{80, 140},  // 28
	{80, 120},  // 29
}

// v3.42：帧率按 libafp 实证（AP2 头 +0x18=0xf000 → ×1/1024 = 60.0f → afp_pw_get_fps 读 layer+0x30）。
// 40 帧 / 60fps ≈ 0.667s。
const demoRFHitFxFPS = 60.0

// demoRFHitFxAsset 返回命中后 age 秒对应的 6 代官方主爆炸贴图名与是否处于序列内。
// 主爆炸只存在于第 0..29 帧；第 30..39 帧返回 ("", true)——仍在官方序列内，只是无主爆炸贴图。
func demoRFHitFxAsset(age float64) (string, bool) {
	if age < 0 {
		return "", false
	}
	f := int(age * demoRFHitFxFPS)
	if f < 0 || f >= len(demoRFHitFxOrder) {
		return "", false
	}
	if demoRFHitFxOrder[f] < 0 {
		return "", true
	}
	return "rf/bomdef_" + pad2(demoRFHitFxOrder[f]), true
}

// demoRFHitColumnsUX 返回官方 exp1_just 的两根 bomdef_31 向上光柱在第 frame 帧的宽高（640 宽单位）。
// 官方世界矩阵（rbafp 评估 exp1_just，场景 250×2000，命中点 = (125,1000)）：
//   - 两柱共用 bomdef_31（geo 64×106），底边恒钉在命中点 y=1000、水平居中 x=125；
//   - 宽系数 a：第 0..2 帧 2.0（宽 128），第 3 帧起每帧 −0.2，第 12 帧降到 0（之后不可见）；
//   - 高系数 d：第一根 2.5→5.0→每帧 +0.1 封顶 6.0（高 636u）；第二根 4.0→8.0→每帧 +0.1 封顶 9.0（高 954u）。
// 第 0 帧 d=0（零高度）不绘制。
func demoRFHitColumnsUX(frame int) (w1, h1, w2, h2 float32, ok bool) {
	if frame < 0 || frame >= demoRFHitFxFrames {
		return 0, 0, 0, 0, false
	}
	a := float32(2.0)
	if frame > 2 {
		if a = 2.0 - 0.2*float32(frame-2); a < 0 {
			a = 0
		}
	}
	var d1, d2 float32
	switch {
	case frame == 0:
	case frame == 1:
		d1, d2 = 2.5, 4.0
	case frame == 2:
		d1, d2 = 5.0, 8.0
	default:
		d1 = 5.0 + 0.1*float32(frame-2)
		if d1 > 6.0 {
			d1 = 6.0
		}
		d2 = 8.0 + 0.1*float32(frame-2)
		if d2 > 9.0 {
			d2 = 9.0
		}
	}
	return 64 * a, 106 * d1, 64 * a, 106 * d2, true
}

func pad2(v int) string {
	if v < 0 {
		v = 0
	}
	if v < 10 {
		return "0" + strconv.Itoa(v)
	}
	return strconv.Itoa(v)
}

// drawDemoRfHitFx 画 6 代官方普通命中特效 exp1_just：主爆炸 bomdef_00..29 + 两根 bomdef_31 向上光柱（加法混合）。
// 返回 false 表示贴图缺失或序列已播完，由调用方回退矢量光环。
func (a *App) drawDemoRfHitFx(c *canvas, L demoLayout, f demoFx, age float64, p float32, base float32) bool {
	_ = base
	if c == nil || c.r == nil {
		return false
	}
	fi := int(age * demoRFHitFxFPS)
	if age < 0 || fi < 0 || fi >= demoRFHitFxFrames {
		return false
	}
	idx := demoRFHitFxOrder[fi]
	burst := idx >= 0 && c.r.HasImage("rf/bomdef_"+pad2(idx))
	cw1, ch1, cw2, ch2, hasCols := demoRFHitColumnsUX(fi)
	col := hasCols && ch1 > 0 && c.r.HasImage("rf/bomdef_31")
	if !burst && !col {
		return idx < 0 // 第 30..39 帧：主爆炸已结束，仅剩已不可见的光柱子层 → 仍算序列内，不回退矢量
	}
	v := L.view(f.side)
	x, y := v.pt(f.x, f.y)
	// 官方 exp1_just 几何：主爆炸以命中点为四边形中心，按各帧原生尺寸等比绘制。
	unit := v.runX() / 640.0
	fo := float32(1)
	if p > 0.72 {
		fo = demoClamp01F((1 - p) / 0.28)
	}
	if fo <= 0 {
		return true
	}
	c.r.SetAdditive(true)
	c.pushRotate(x, y, demoRotateDeg(v))
	if burst {
		sz := demoRFHitFxSizeUX[idx]
		w, h := sz[0]*unit, sz[1]*unit
		c.r.DrawImageOpacity("rf/bomdef_"+pad2(idx), rect(-w/2, -h/2, w, h), fo)
	}
	if col {
		// 两根光柱：底边钉在命中点，向上生长（屏幕 y 向下，矩形顶 = -h）。
		for _, ch := range [2][2]float32{{cw1 * unit, ch1 * unit}, {cw2 * unit, ch2 * unit}} {
			if ch[0] > 0 && ch[1] > 0 {
				c.r.DrawImageOpacity("rf/bomdef_31", rect(-ch[0]/2, -ch[1], ch[0], ch[1]), fo)
			}
		}
	}
	c.resetTransform()
	c.r.SetAdditive(false)
	return true
}

// v3.48：6 代 JustReflec 命中特效 —— gmobject.ifs eff_justreflec / eff_justreflec_top。
// 官方 afp 时间线 124 帧（@60fps ≈ 2.067s；rbafp 评估场景 300×600，命中点 = 场景中心 (150,300)）：
//   - 尾迹 ef_jr_{a,b}_00..30（每 4 帧换一姿态）：官方世界矩阵 a=1.5 / d=−3.0（垂直翻转）、tx=46.5 / ty=594
//     → 207×414，相对命中点向下偏移 +87（顶 −120、底 +294）；
//   - 两枚旋转圆环 eff_loop_31（红方/金）/ eff_loop_32（蓝方/青）：中心即命中点、直径 180；
//     第一枚 0.55222 倍、119 帧匀转约一圈后定格（第 119 帧 356.9°）；第二枚相差 90°，
//     缩放 0.55222→0.61222→0.55222（前半程放大、后半程收回，第 60 帧最小）；
//   - 两枚拱顶光弧 eff_just_head_{red,blue}：156×132，中心 x 对齐命中点、顶边在命中点上方 67；
//     宽度按 1/1024 量化关键帧 0.80↔1.00 往返（周期 30 帧，两枚相差 15 帧）。
// 旧版把它当作 34 个 shape 的单张贴图逐帧替换（138×138 星爆 / 180 环 / 156 头各只画 1 帧），层数、尺寸、时长都不对。
const (
	demoRFJrFxFrames = 124
	demoRFJrFxFPS    = 60.0
	demoRFJrLife     = demoRFJrFxFrames / demoRFJrFxFPS // 124/60 ≈ 2.067s，官方整段演出时长（悠久皮肤 JustReflec 用）
)

// demoRFJrTail 返回 JustReflec 尾迹第 frame 帧的贴图名（ef_jr_{a,b}_00..30，每 4 帧换一帧）与官方尺寸（640 宽单位）。
func demoRFJrTail(side chart.Side, frame int) (asset string, w, h float32, ok bool) {
	if frame < 0 || frame >= demoRFJrFxFrames {
		return "", 0, 0, false
	}
	letter := "a"
	if side == chart.SideBlue {
		letter = "b"
	}
	pose := frame / 4
	if pose > 30 {
		pose = 30
	}
	return "rf/ef_jr_" + letter + "_" + pad2(pose), 207, 414, true
}

// demoRFJrOrbit 返回两枚旋转圆环第 frame 帧的旋转角（度，pushRotate 口径，y 向下坐标系）与缩放。
func demoRFJrOrbit(frame int) (deg1, deg2, scale1, scale2 float32) {
	step := frame
	if step < 0 {
		step = 0
	}
	if step > 119 {
		step = 119
	}
	first := step
	if first > 118 {
		first = 118
	}
	deg1 = -float32(first) * 360.0 / 119.0
	deg2 = -(float32(step)*360.0/119.0 + 90.0)
	pulse := float64(0)
	if step <= 60 {
		pulse = float64(60-step) / 60.0
	} else {
		pulse = float64(step-60) / 59.0
	}
	scale1 = 0.55222
	scale2 = float32(0.55222 + pulse*0.05999)
	return
}

// demoRFJrCrestWidth 返回拱顶光弧第 frame 帧（offsetSteps=0 第一枚 / 15 第二枚）的宽度系数。
// 对应官方 1/1024 量化关键帧：半周期 15 帧在 1024↔819 之间线性往返（每帧 205/15≈13.67），
// t=(min(frame,120)+offset)%30；t=0 取 1010（仅首帧第一枚为整宽 1024）。
func demoRFJrCrestWidth(frame, offsetSteps int) float32 {
	tick := frame
	if tick < 0 {
		tick = 0
	}
	if tick > 120 {
		tick = 120
	}
	t := (tick + offsetSteps) % 30
	width := 1010
	if t == 0 {
		if frame == 0 && offsetSteps == 0 {
			width = 1024
		}
	} else if t <= 15 {
		width = 1024 - (t*205+7)/15
	} else {
		width = 819 + ((t-15)*205+7)/15
	}
	return float32(width) / 1024.0
}

// drawDemoRFJrFx 按官方 124 帧时间线绘制悠久 JustReflec 命中特效（尾迹 + 双环 + 双拱弧，加法混合，随 2P 翻转）。
// 返回 false 表示序列已播完，由调用方回退矢量光环。
func (a *App) drawDemoRFJrFx(c *canvas, L demoLayout, f demoFx, age float64, p float32) bool {
	_ = p
	if c == nil || c.r == nil || age < 0 {
		return false
	}
	fi := int(age * demoRFJrFxFPS)
	if fi < 0 || fi >= demoRFJrFxFrames {
		return false
	}
	v := L.view(f.side)
	x, y := v.pt(f.x, f.y)
	unit := v.runX() / 640.0
	blue := f.side == chart.SideBlue
	orbitAsset, headAsset := "rf/eff_loop_31", "rf/eff_just_head_red"
	if blue {
		orbitAsset, headAsset = "rf/eff_loop_32", "rf/eff_just_head_blue"
	}
	tailAsset, tailW, tailH, _ := demoRFJrTail(f.side, fi)
	dir := float32(1)
	if v.flipped {
		dir = -1
	}
	c.r.SetAdditive(true)
	// 尾迹：官方垂直翻转（d=−3），中心相对命中点沿行进方向 +87u（2P 翻转后朝上）。
	if c.r.HasImage(tailAsset) {
		w, h := tailW*unit, tailH*unit
		c.r.SetTransform(1, 0, 0, -1, x+c.ox, y+c.oy)
		c.r.DrawImageOpacity(tailAsset, rect(-w/2, -(dir*87*unit + h/2), w, h), 1)
		c.resetTransform()
	}
	// 两枚旋转圆环：中心 = 命中点。
	if c.r.HasImage(orbitAsset) {
		deg1, deg2, s1, s2 := demoRFJrOrbit(fi)
		for _, o := range [2]struct {
			deg float32
			s   float32
		}{{deg1, s1}, {deg2, s2}} {
			w := 180 * o.s * unit
			c.pushRotate(x, y, o.deg)
			c.r.DrawImageOpacity(orbitAsset, rect(-w/2, -w/2, w, w), 1)
		}
		c.resetTransform()
	}
	// 两枚拱顶光弧：顶边在命中点上方 67u，中心 x 对齐命中点。
	if c.r.HasImage(headAsset) {
		h := float32(132) * unit
		c.pushRotate(x, y, demoRotateDeg(v))
		for _, off := range [2]int{0, 15} {
			w := 156 * demoRFJrCrestWidth(fi, off) * unit
			c.r.DrawImageOpacity(headAsset, rect(-w/2, -67*unit, w, h), 1)
		}
		c.resetTransform()
	}
	c.r.SetAdditive(false)
	return true
}

// demoRFJudgeAsset 返回 6 代判定字贴图（JUST 区分红/蓝方配色：红方金、蓝方蓝；v3.46：长按尾 KEEP 用 judge_keep）。
func demoRFJudgeAsset(f demoFx) string {
	if f.keep && f.judge == demoJudgeJust {
		return "rf/judge_keep"
	}
	switch f.judge {
	case demoJudgeGreat:
		return "rf/judge_great"
	case demoJudgeGood:
		return "rf/judge_good"
	default:
		if f.side == chart.SideBlue {
			return "rf/judge_just_02"
		}
		return "rf/judge_just_00"
	}
}

// drawDemoRfJudge 画 6 代官方判定字（judge_* 贴图），位置/淡入淡出与 5 代浮字一致。
func (a *App) drawDemoRfJudge(c *canvas, L demoLayout, f demoFx, p float32, base float32) bool {
	if c == nil || c.r == nil || f.jreflec {
		return false
	}
	asset := demoRFJudgeAsset(f)
	if !c.r.HasImage(asset) {
		return false
	}
	iw, ih := c.r.ImageSize(asset)
	if iw <= 0 || ih <= 0 {
		return false
	}
	v := L.view(f.side)
	x, y := v.pt(f.x, f.y)
	unit := v.runX() / 640.0
	w := unit * 54.0
	if f.judge == demoJudgeGreat {
		w = unit * 60.0
	} else if f.judge == demoJudgeGood {
		w = unit * 56.0
	} else if f.keep {
		w = unit * 58.0
	}
	h := w * float32(ih) / float32(iw)
	ta := float32(1)
	if p > 0.55 {
		ta = (0.85 - p) / 0.30
	}
	if p < 0.08 {
		ta = p / 0.08
	}
	ta = demoClamp01F(ta)
	if ta <= 0 {
		return true
	}
	ty := y - base*0.55 - p*26
	c.r.DrawImageOpacity(asset, rect(x-w/2, ty-h/2, w, h), ta)
	return true
}

// drawDemoRfDigits 用 6 代官方数字贴图绘制十进制数字，返回占用宽度。
// prefix 形如 "rf/combo_big_as_yellow_" / "rf/score_as_small_red_" / "rf/cl_gauge_ars_as_white_"。
func drawDemoRfDigits(c *canvas, text, prefix string, x, y, w, h, gap, alpha float32) float32 {
	if c == nil || c.r == nil || text == "" || w <= 0 || h <= 0 {
		return 0
	}
	cx := x
	for _, ru := range text {
		if ru < '0' || ru > '9' {
			if ru == '.' || ru == '%' {
				cx += w * 0.35
			}
			continue
		}
		asset := prefix + pad2(int(ru-'0'))
		if c.r.HasImage(asset) {
			if alpha < 0.999 {
				c.r.DrawImageOpacity(asset, rect(cx, y, w, h), alpha)
			} else {
				c.r.DrawImage(asset, rect(cx, y, w, h))
			}
		}
		cx += w + gap
	}
	return cx - x
}

func demoRfDigitsWidth(text string, w, gap float32) float32 {
	n := 0
	extra := float32(0)
	for _, ru := range text {
		if ru >= '0' && ru <= '9' {
			n++
		} else if ru == '.' || ru == '%' {
			extra += w * 0.35
		}
	}
	if n == 0 {
		return extra
	}
	return float32(n)*w + float32(n-1)*gap + extra
}

// drawDemoRfCombo 在演示顶栏用 6 代官方 combo_big_as_yellow 数字 + combo_big_yellow 标签画连击。
func (a *App) drawDemoRfCombo(c *canvas, cx float32, combo int, pop float32) bool {
	if c == nil || c.r == nil || !c.r.HasImage("rf/combo_big_as_yellow_00") {
		return false
	}
	txt := strconv.Itoa(combo)
	h := 21 * pop
	w := h * 86.0 / 108.0
	gap := float32(0.5)
	total := demoRfDigitsWidth(txt, w, gap)
	x := cx - total/2
	y := 15 - h/2
	drawDemoRfDigits(c, txt, "rf/combo_big_as_yellow_", x, y, w, h, gap, 1)
	if c.r.HasImage("rf/combo_big_yellow") {
		lw := float32(36)
		lh := lw * 22.0 / 98.0
		c.r.DrawImage("rf/combo_big_yellow", rect(cx-lw/2, 26, lw, lh))
	}
	return true
}

// drawDemoRfScoreRow 用 6 代官方 score_as_small 数字与 score_you 标签绘制分数行（场地内大分数）。
func (a *App) drawDemoRfScoreRow(c *canvas, score uint64, yCenter, cx, s, viewW float32, blue bool) bool {
	if c == nil || c.r == nil {
		return false
	}
	prefix := "rf/score_as_small_red_"
	label := "rf/score_you_red"
	if blue {
		prefix = "rf/score_as_small_blue_"
		label = "rf/score_you_blue"
	}
	if !c.r.HasImage(prefix + "00") {
		return false
	}
	txt := demoScoreText(score)
	// 数字尺寸：6 代官方数字 46×58，按场地高度 1.15 倍（约 67s）并受屏宽约束（≤ viewW*0.16/字宽系数）。
	h := s * 66
	w := h * 46.0 / 58.0
	gap := w * 0.04
	maxW := viewW * 0.34
	if tw := demoRfDigitsWidth(txt, w, gap); tw > maxW && tw > 0 {
		k := maxW / tw
		h *= k
		w *= k
		gap *= k
	}
	total := demoRfDigitsWidth(txt, w, gap)
	drawDemoRfDigits(c, txt, prefix, cx-total/2, yCenter-h/2, w, h, gap, 1)
	if c.r.HasImage(label) {
		lw := s * 62
		lh := lw * 16.0 / 126.0
		c.r.DrawImage(label, rect(cx-lw/2, yCenter-h/2-lh-2*s, lw, lh))
	}
	return true
}

// drawDemoRfGauge 用 6 代官方 cl_gauge*/hard_gauge* 贴图绘制 CLEAR GAUGE。
// hard=true 用 Hard 专用 hard_gauge_line + hard_gauge（红条）；否则 cl_gauge_line + cl_gauge（紫金条）。
func drawDemoRfGauge(c *canvas, g demoOfficialGaugeGeom, s float32, percent float64, hard bool) bool {
	if c == nil || c.r == nil || g.frameW <= 0 {
		return false
	}
	lineAsset := "rf/cl_gauge_line"
	barAsset := "rf/cl_gauge"
	if hard {
		lineAsset = "rf/hard_gauge_line"
		barAsset = "rf/hard_gauge"
	}
	if !c.r.HasImage(lineAsset) {
		return false
	}
	// 深色底，保证在星空/场景背景上可读
	c.roundBoxBorder(g.frameX, g.frameY, g.frameW, g.frameH, g.radius,
		rgba(2, 8, 12, 0.72), rgba(200, 240, 250, 0.28), g.stroke)
	// 进度条轨道（线与填充都按官方 504×22 纹理比例摆放）
	lh := g.frameH * 0.92
	ly := g.frameY + (g.frameH-lh)/2
	c.r.DrawImage(lineAsset, rect(g.frameX, ly, g.frameW, lh))
	frac := demoClamp01F(float32(percent / 100.0))
	// cl_gauge.png 422×22 为填充条本体；对齐线稿中轨道段 x≈100..430 / 504。
	if c.r.HasImage(barAsset) && frac > 0 {
		tx := g.frameX + g.frameW*(100.0/504.0)
		tw := g.frameW * (330.0 / 504.0)
		th := lh * 0.56
		ty := g.frameY + (g.frameH-th)/2
		c.r.PushClip(render.Rect{L: tx, T: ty - 2, R: tx + tw*frac, B: ty + th + 2})
		c.r.DrawImage(barAsset, rect(tx, ty, tw, th))
		c.r.PopClip()
	}
	// 右侧百分比框：cl_gauge_ars_as_white 数字（12×16）+ 裁剪出的 % 贴图
	pct := int(math.Floor(percent + 1e-9))
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	txt := strconv.Itoa(pct)
	dh := lh * 0.64
	dw := dh * 12.0 / 16.0
	gap := dw * 0.12
	pctW := dh * 18.0 / 12.0
	total := demoRfDigitsWidth(txt, dw, gap) + pctW*0.9
	boxX := g.frameX + g.frameW*(438.0/504.0)
	boxW := g.frameW * (66.0 / 504.0)
	dx := boxX + (boxW-total)/2
	dy := g.frameY + (g.frameH-dh)/2
	if c.r.HasImage("rf/cl_gauge_ars_as_white_00") {
		drawDemoRfDigits(c, txt, "rf/cl_gauge_ars_as_white_", dx, dy, dw, dh, gap, 1)
		if c.r.HasImage("rf/cl_gauge_pct_white") {
			c.r.DrawImage("rf/cl_gauge_pct_white", rect(dx+demoRfDigitsWidth(txt, dw, gap)+dw*0.05, dy+dh*0.04, pctW, dh*0.92))
		}
	}
	return true
}

// drawDemoRfJRGauge 在 6 代皮肤下沿用 .so 布局，但进度填充改用官方 jr_gauge_tubu 贴图。
func drawDemoRfJRGauge(c *canvas, centerX, y, s float32, jrPercent float64, stock int, secondTeam, flip bool) {
	if c == nil || c.r == nil || s <= 0 {
		return
	}
	g := demoJRGaugeLayout(centerX, y, s, 1.0, jrPercent, stock, secondTeam, flip)
	if g.Frame.W <= 0 || g.Frame.H <= 0 {
		return
	}
	c.roundBoxBorder(g.Frame.X, g.Frame.Y, g.Frame.W, g.Frame.H, g.FrameRadius,
		demoHudColor4(g.FrameBase), demoHudColor4(g.FrameEdge), g.FrameStroke)
	drawOfficialGlyphText(c, g.Label, g.LabelX, g.LabelY, g.LabelCharStep, g.LabelCellH,
		g.LabelColor[0], g.LabelColor[1], g.LabelColor[2], g.LabelColor[3])
	panelBase := demoHudColor4(g.PanelBase)
	panelEdge := demoHudColor4(g.PanelEdge)
	c.roundBoxBorder(g.Icon.X, g.Icon.Y, g.Icon.W, g.Icon.H, g.IconRadius, panelBase, panelEdge, g.IconStroke)
	drawOfficialGlyphText(c, g.Stock, g.StockX, g.StockY, g.StockCharStep, g.StockCellH,
		g.StockColor[0], g.StockColor[1], g.StockColor[2], g.StockColor[3])
	c.roundBoxBorder(g.BarBg.X, g.BarBg.Y, g.BarBg.W, g.BarBg.H, g.BarBgRadius, panelBase, panelEdge, g.BarBgStroke)
	if g.BarFillOn && g.BarFill.W > 0 {
		asset := "rf/jr_gauge_tubu_red"
		if secondTeam {
			asset = "rf/jr_gauge_tubu_blue"
		}
		if c.r.HasImage(asset) {
			c.r.DrawImage(asset, rect(g.BarFill.X, g.BarFill.Y, g.BarFill.W, g.BarFill.H))
		} else {
			c.roundBoxBorder(g.BarFill.X, g.BarFill.Y, g.BarFill.W, g.BarFill.H, g.BarFillR,
				demoHudColor4(g.BarFillCol), render.Color{}, 0)
		}
	}
}

// drawDemoRfOfficialHud 是悠久（6 代）皮肤的对局 HUD：
// 布局沿用既有 .so 口径不挪位，仅把分数 / 进度条 / 反射槽替换为 6 代官方 gmparts 贴图。
func (a *App) drawDemoRfOfficialHud(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || c == nil || c.r == nil || !d.active {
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

	// CLEAR GAUGE（官方 cl_gauge_*/hard_gauge_* 贴图；失败时回退既有 .so 绘制）
	hard := d.diff == "Hard"
	g1 := demoOfficialGaugeGeomForSide(L, false)
	if !drawDemoRfGauge(c, g1, s, st.Gauge[0], hard) {
		drawDemoOfficialGauge(c, g1, s, st.Gauge[0])
	}
	if d.two {
		g2 := demoOfficialGaugeGeomForSide(L, true)
		if !drawDemoRfGauge(c, g2, s, st.Gauge[1], hard) {
			drawDemoOfficialGauge(c, g2, s, st.Gauge[1])
		}
	}

	drawDemoWindowBar(c, demoWindowBarLayout(ax.CenterX, v.boxB, s, hard))

	// 分数两行：6 代官方 score_as_small 数字 + YOUR SCORE 标签
	if !a.drawDemoRfScoreRow(c, st.Score[0], ax.ScoreP1Y, ax.CenterX, s, viewW, false) {
		_, p1Col := demoScoreColors(false)
		drawDemoScoreRow(c, demoScoreLayout(st.Score[0], ax.ScoreP1Y, ax.CenterX, viewW, s, false), p1Col)
	}
	if d.two {
		if !a.drawDemoRfScoreRow(c, st.Score[1], ax.ScoreP2Y, ax.CenterX, s, viewW, true) {
			p2Col, _ := demoScoreColors(false)
			drawDemoScoreRow(c, demoScoreLayout(st.Score[1], ax.ScoreP2Y, ax.CenterX, viewW, s, true), p2Col)
		}
	}

	// JUST REFLEC GAUGE：官方 jr_gauge_tubu 填充
	drawDemoRfJRGauge(c, ax.JRGaugeX1, ax.ScoreP1Y, s, st.JRPercent[0], st.JRStock[0], false, false)
	if d.two {
		drawDemoRfJRGauge(c, ax.JRGaugeX2, ax.ScoreP2Y, s, st.JRPercent[1], st.JRStock[1], true, true)
	}

	if d.two {
		drawDemoRival(c, demoRivalLayout(v.boxL, ax.ScoreP1Y, s, st.Score[0], st.Score[1]))
	}
}
