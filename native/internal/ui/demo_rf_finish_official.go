package ui

import (
	"fmt"
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// v3.63：悠久（6 代）结束演出按 RecollectBeat 官方 rbrender 的实现对齐：
//   - renderer/finish.rs：黑色背景遮罩（age 1..178 淡入/保持/淡出）与五色判定线光柱
//     （fullcombo_line_*，age 1..59：先纵向展开、再横向收窄纵向伸长）；
//   - renderer/finish_burst.rs：ef_tone_00..27 尘爆 + onpu_* 音符 + eff_line/fullcombo_eff_red 光柱
//     + full_ef_* 星屑，EXCELLENT 放大 1638/1024 并水平镜像一份；
//   - renderer/finish_text.rs：FULL COMBO 逐字（fullcombo_text_00..06）与 EXCELLENT 逐字
//     （exc_text_00..03）的入场/停留/退场与金属闪层。
// 官方 age = elapsed_ms / (1000/60) * 1.22；所有坐标基于 768×1360 逻辑画布，经 courtR 等比映射。

const demoRFMatchAgeFPS = 1000.0 / 60.0 * 1.22

func demoRFClearFinishAge(elapsedMS float64) int {
	if elapsedMS < 0 {
		return -1
	}
	return int(math.Floor(elapsedMS / demoRFMatchAgeFPS))
}

// demoRFClearFinishDraw 是新的官方结束演出绘制入口；素材齐全时返回 true。
func (a *App) demoRFClearFinishDraw(c *canvas, L demoLayout, d *demoState, kind int, elapsedMS float64) bool {
	if c == nil || c.r == nil || d == nil || !c.r.HasImage("rf/ef_tone_00") {
		return false
	}
	v := L.courtR
	u := (v.boxR - v.boxL) / 768.0
	if u <= 0 {
		return false
	}
	box := render.Rect{L: v.boxL, T: v.boxT, R: v.boxR, B: v.boxB}
	age := demoRFClearFinishAge(elapsedMS)
	excellent := kind == 2

	c.r.PushClip(box)
	defer func() {
		c.r.SetAdditive(false)
		c.resetTransform()
		c.r.PopClip()
	}()

	// 1) 黑色遮罩（finish::backdrop）。
	if byteA := demoRFFinishBackdropByte(age); byteA > 0 {
		c.r.FillRect(box, rgba(0, 0, 0, float32(byteA)/255.0))
	}
	// 2) 爆裂演出（finish_burst::draw，age 0..87）。
	if age >= 0 && age < 88 {
		for _, mirror := range rfBurstCopies(excellent) {
			a.drawRFFinishBurst(c, box, u, age, excellent, mirror)
		}
	}
	// 3) 文字层（finish_text::draw，age 0..179）。
	if age >= 0 && age < 180 {
		if excellent {
			drawRFFinishExcellent(c, box, u, age)
		} else {
			drawRFFinishFullCombo(c, box, u, age)
		}
	}
	// 4) 判定线五色光柱（finish::BEAMS，age 1..59）。
	if age >= 1 && age <= 59 {
		a.drawRFFinishBeams(c, box, u, d, age)
	}
	return true
}

func demoRFFinishBackdropByte(age int) int {
	switch {
	case age >= 1 && age <= 9:
		return age * 128 / 10
	case age >= 10 && age <= 120:
		return 128
	case age >= 121 && age <= 178:
		return (179 - age) * 128 / 59
	default:
		return 0
	}
}

// ── 通用精灵绘制（逻辑 768×1360 → 屏幕 box） ────────────────────────────────

func rfPaint(c *canvas, box render.Rect, u, lx, ly, lw, lh, angle, alpha float32, asset string) {
	if alpha <= 0 || lw <= 0 || lh <= 0 || asset == "" || !c.r.HasImage(asset) {
		return
	}
	x := box.L + lx*u
	y := box.T + ly*u
	w, h := lw*u, lh*u
	if angle != 0 {
		c.pushRotate(x, y, angle)
		c.r.DrawImageOpacity(asset, rect(-w/2, -h/2, w, h), alpha)
		c.resetTransform()
		return
	}
	c.r.DrawImageOpacity(asset, rect(x-w/2, y-h/2, w, h), alpha)
}

// rfo 对应 finish_burst::opacity：8 位通道按关键帧线性插值。
func rfo(start, end, age, length int) float32 {
	cl := age
	if cl < 0 {
		cl = 0
	} else if cl > length {
		cl = length
	}
	rem := length - cl
	fixed := (start*rem + end*(length-rem)) / length
	if fixed > 128 {
		fixed--
	}
	return float32(fixed) / 255.0
}

func rfTwips(v float32) float32 { return float32(math.Floor(float64(v*20))) / 20 }

func rfBurstCopies(excellent bool) []bool {
	if excellent {
		return []bool{false, true}
	}
	return []bool{false}
}

func rfBurstScale(excellent bool) float32 {
	if excellent {
		return 1638.0 / 1024.0
	}
	return 1
}

// rfBurstCenter 对应 Burst::center（EXCELLENT 以判定线为基准放大 1.6 倍并上移 659.7344）。
func rfBurstCenter(x, y float32, excellent, mirror bool) (float32, float32) {
	scale := rfBurstScale(excellent)
	dx := (x - 384.0) * scale
	yy := y
	if excellent {
		yy = y*scale - 659.7344
	}
	if mirror {
		return 384.0 - dx, yy
	}
	return 384.0 + dx, yy
}

var rfToneAssets = func() [28]string {
	var out [28]string
	for i := range out {
		out[i] = fmt.Sprintf("rf/ef_tone_%02d", i)
	}
	return out
}()

var rfToneTrim = [16][4]int{
	{170, 140, 214, 0}, {80, 100, 104, 50}, {130, 160, 94, 0}, {160, 160, 104, 50},
	{200, 200, 84, 90}, {220, 230, 102, 50}, {250, 240, 134, 20}, {270, 270, 114, 50},
	{280, 260, 104, 60}, {280, 320, 104, 0}, {280, 320, 104, 0}, {300, 320, 84, 0},
	{330, 320, 54, 0}, {330, 320, 54, 0}, {330, 320, 54, 0}, {300, 320, 84, 0},
}

// finish_burst.rs 的 shafts 纵向缩放表（60 步）。
var rfShaftSY = [60]int{
	0, 750, 2023, 3406, 4769, 6024, 7094, 7872, 8192, 8176, 8140, 8091, 8033, 7968, 7898,
	7824, 7746, 7665, 7582, 7496, 7409, 7321, 7231, 7140, 7047, 6955, 6861, 6766, 6672,
	6576, 6480, 6384, 6288, 6192, 6095, 5999, 5903, 5807, 5711, 5615, 5521, 5426, 5332,
	5240, 5147, 5056, 4966, 4878, 4791, 4705, 4622, 4541, 4463, 4389, 4319, 4254, 4196,
	4147, 4111, 4096,
}

var rfStarColors = [3]string{"rf/full_ef_02", "rf/full_ef_b02", "rf/full_ef_b03"}

// rfStarEmitters：start, x, y, color。
var rfStarEmitters = [16][4]int{
	{5, 653, 788, 1}, {5, 365, 1089, 2}, {5, 636, 1147, 1}, {5, 282, 1286, 2},
	{5, 298, 1109, 1}, {5, 718, 1077, 1}, {10, 646, 1053, 0}, {15, 108, 1080, 0},
	{15, 574, 1077, 2}, {26, 33, 1071, 2}, {26, 302, 1053, 0}, {26, 280, 1290, 0},
	{35, 594, 980, 0}, {35, 673, 764, 2}, {40, 325, 1033, 1}, {45, 365, 1088, 0},
}

// drawRFFinishBurst 复刻 finish_burst.rs 的一份爆裂（EXCELLENT 画原版 + 水平镜像两份）。
func (a *App) drawRFFinishBurst(c *canvas, box render.Rect, u float32, frame int, excellent, mirror bool) {
	scale := rfBurstScale(excellent)
	spr := func(asset string, x, y, w, h, angle, alpha float32) {
		if alpha <= 0 || w <= 0 || h <= 0 {
			return
		}
		cx, cy := rfBurstCenter(x, y, excellent, mirror)
		if mirror {
			angle = -angle
		}
		rfPaint(c, box, u, cx, cy, w*scale, h*scale, angle, alpha, asset)
	}

	// dust：ef_tone_00..27（每 2 步一帧，0..55）。
	if frame >= 0 && frame < 56 {
		pose := frame / 2
		if pose < len(rfToneTrim) {
			t := rfToneTrim[pose]
			spr(rfToneAssets[pose], 384+float32(t[2]), 1031+float32(t[3]), 2*float32(t[0]), 2*float32(t[1]), 0, 1)
		}
	}

	// clefs：onpu_04/05/06/02 四个音符 + 两侧尘爆（age = frame-5，0..53）。
	if age := frame - 5; age >= 0 && age < 54 {
		t := float32(age)
		split := float32(math.Min(float64(t), 7)) * 83.0 / 7.0
		right := 384 + rfTwips(float32(split)+maxF32(t-7, 0)*57.0/47.0)
		left := 384 + rfTwips(-float32(split)-maxF32(t-7, 0))
		flash := rfo(256, 0, age, 20)
		alpha := rfo(128, 0, age-10, 44)
		if age <= 10 {
			alpha = flash
		}
		gold := rfo(256, 0, age, 54)
		clefs := []struct {
			asset string
			x     float32
			sc    float32
			a     float32
		}{
			{"rf/onpu_04", 384, 1.0, flash},
			{"rf/onpu_05", right, 2.0, alpha},
			{"rf/onpu_06", left, 2.0, alpha},
			{"rf/onpu_02", 384, 2.0 + 0.1*t/54.0, gold},
		}
		for _, cl := range clefs {
			spr(cl.asset, cl.x, 1031, 392.0*cl.sc, 318.0*cl.sc, 0, cl.a)
		}
		// 两侧尘爆（tone 的 pose 按 age 同帧）。
		if age >= 0 && age < 56 && alpha > 0 {
			pose := age / 2
			if pose < len(rfToneTrim) {
				tr := rfToneTrim[pose]
				for _, x := range []float32{right, left} {
					spr(rfToneAssets[pose], x+float32(tr[2]), 1031+float32(tr[3]), 2*float32(tr[0]), 2*float32(tr[1]), 0, alpha)
				}
			}
		}
	}

	// shafts：垂直/水平光柱 + 细长光条（age 0..59）。
	if frame >= 0 && frame < len(rfShaftSY) {
		sy := float32(rfShaftSY[frame]) / 1024.0
		t := float32(frame)
		fade := rfo(256, 0, frame-8, 51)
		wide := float32(14.0) - sy*0.5
		if t <= 8.0 {
			wide = 10.0
		}
		for _, width := range []float32{5.0, wide} {
			spr("rf/fullcombo_eff_red", 385.0, 1112.0-sy*53.0, 64.0*width, 106.0*sy, 0, fade)
		}
		var crossW, crossH, streakW, streakH float32
		switch {
		case t <= 5.0:
			crossW, crossH, streakW, streakH = 1.0+0.8*t, 7.34*t/5.0, 1.0, t/5.0
		case t <= 8.0:
			f := (t - 5.0) / 3.0
			crossW, crossH, streakW, streakH = 5.0-3.0*f, 7.34+11.38*f, 1.0-0.5*f, 1.0+2.0*f
		default:
			f := (t - 8.0) / 52.0
			crossW, crossH, streakW, streakH = 2.0*(1.0-f), 18.72+0.168*f, 0.5*(1.0-f), 3.0
		}
		for _, side := range [][3]float32{{1.0, 283.0, 289.0}, {-1.0, 491.0, 497.0}} {
			dir, root, line := side[0], side[1], side[2]
			angle := dir * 90.0
			for i := 0; i < 2; i++ {
				spr("rf/fullcombo_eff_red", root+dir*53.0*crossH, 1099.0, 64.0*crossW, 106.0*crossH, angle, 1.0)
			}
			spr("rf/eff_line_00", line+dir*225.0*streakH, 1098.0, 100.0*streakW, 450.0*streakH, angle, 1.0)
		}
	}

	// stars：16 个固定发射点，3 色，每 5 步闪 3 步。
	for _, st := range rfStarEmitters {
		t := frame - st[0]
		if t < 1 || t >= 45 || t%5 >= 3 {
			continue
		}
		var sc float32
		if t <= 15 {
			sc = float32(t) / 15.0
			if t >= 14 {
				sc = 14.0 / 15.0
			}
		} else {
			sc = float32(45-t) / 30.0
		}
		spr(rfStarColors[st[3]], float32(st[1]), float32(st[2]), 46.0*sc, 44.0*sc, 3.0*float32(t), 1.0)
	}
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// ── finish_text.rs：FULL COMBO / EXCELLENT 逐字 ─────────────────────────────

var rfFinishEnter = [11]float32{0, 25, 51, 76, 102, 128, 152, 178, 203, 229, 255}
var rfFinishDim = [23]float32{
	255, 246, 238, 230, 222, 214, 206, 197, 189, 181, 173, 165, 157, 149, 140, 132, 125, 117, 109,
	101, 93, 84, 76,
}

// FULL：7 个字形（fullcombo_text_00..06），9 个字母位置。
var (
	rfFullGlyphW = [7]float32{284, 58, 44, 128, 56, 70, 40}
	rfFullGlyphH = [7]float32{190, 54, 54, 100, 54, 54, 52}
	rfFullLetters = [9]struct {
		index            int
		start            int
		x, y             float32
		entryDX, exitDX  float32
	}{
		{0, 0, 298, 762, -110, -60},
		{1, 3, 389, 787, -50, -50},
		{2, 6, 439, 787, -50, -40},
		{2, 9, 481, 787, -50, -30},
		{3, 6, 328, 863, 50, 20},
		{4, 9, 423, 840, 50, 30},
		{5, 12, 479, 841, 50, 40},
		{6, 15, 536, 840, 50, 50},
		{4, 18, 584, 840, 50, 60},
	}
	rfExcGlyphW = [4]float32{216, 268, 182, 522}
	rfExcGlyphH = [4]float32{142, 142, 144, 70}
)

func rfFadeAlpha(peak float32, elapsed, length int) float32 {
	if elapsed < 0 {
		elapsed = 0
	}
	rem := length - elapsed
	if rem < 0 {
		rem = 0
	}
	return peak * float32(rem) / float32(length) / 255.0
}

func rfEnterAlpha(age int) float32 {
	if age < 0 {
		return 0
	}
	if age >= len(rfFinishEnter) {
		age = len(rfFinishEnter) - 1
	}
	return rfFinishEnter[age] / 255.0
}

// drawRFFinishFullCombo 绘制 FULL COMBO（Hidden 主层；frame≥120 追加 Shown 闪层）。
func drawRFFinishFullCombo(c *canvas, box render.Rect, u float32, frame int) {
	draw := func(shine bool) {
		exit := frame - 120
		if exit < 0 {
			exit = 0
		}
		fadeEnd := 59
		if shine {
			fadeEnd = 60
		}
		for _, L := range rfFullLetters {
			age := frame - L.start
			if age < 0 {
				continue
			}
			enter := age
			if enter > 10 {
				enter = 10
			}
			scale := float32(1)
			if !shine {
				e := enter
				if e > 9 {
					e = 9
				}
				scale = float32(2048-(e*1024+9)/10) / 1024.0
			}
			x := L.x + L.entryDX*float32(10-enter)/10.0 + rfTwips(L.exitDX*float32(exit)/59.0)
			var alpha float32
			if exit == 0 {
				alpha = rfEnterAlpha(enter)
			} else {
				alpha = rfFadeAlpha(255, exit, fadeEnd)
			}
			asset := fmt.Sprintf("rf/fullcombo_text_%02d", L.index)
			rfPaint(c, box, u, x, L.y, rfFullGlyphW[L.index]*scale, rfFullGlyphH[L.index]*scale, 0, alpha, asset)
			if shine {
				// 闪层：同一字形加色叠加一层，随时间向中央收束（官方 ShineState::Shown）。
				c.r.SetAdditive(true)
				rfPaint(c, box, u, x, L.y, rfFullGlyphW[L.index]*scale, rfFullGlyphH[L.index]*scale, 0, alpha*0.55, asset)
				c.r.SetAdditive(false)
			}
		}
	}
	draw(false)
	if frame >= 120 {
		draw(true)
	}
}

// drawRFFinishExcellent 绘制 EXCELLENT 逐字（exc_text_00..03，末字「ENT」带循环闪层）。
func drawRFFinishExcellent(c *canvas, box render.Rect, u float32, frame int) {
	starts := [4]int{0, 8, 16, 31}
	origins := [4]float32{181, 372, 550, 414}
	exit := frame - 120
	if exit < 0 {
		exit = 0
	}
	for i := 0; i < 4; i++ {
		age := frame - starts[i]
		if age < 0 {
			continue
		}
		word := i == 3
		drift := float32(60.0 / 198.0)
		if word {
			drift = -0.2
		}
		x := origins[i] + rfTwips(float32(age)*drift)
		scale := 2.0 - float32(minInt(age, 7))/8.0
		var alpha float32
		if word || age < 18 {
			a := age
			if a > 10 {
				a = 10
			}
			alpha = rfEnterAlpha(a)
		} else {
			d := age - 17
			if d < 0 {
				d = 0
			}
			if d > len(rfFinishDim)-1 {
				d = len(rfFinishDim) - 1
			}
			alpha = rfFinishDim[d] / 255.0
		}
		asset := fmt.Sprintf("rf/exc_text_%02d", i)
		w, h := rfExcGlyphW[i]*scale, rfExcGlyphH[i]*scale
		fa := rfFadeAlpha(255, exit, 59) * alpha
		rfPaint(c, box, u, x, 740, w, h, 0, fa, asset)
		if word && age%4 < 2 && age < 120 {
			sh := rfFadeAlpha(255, maxInt(age-60, 0), 60) * alpha
			c.r.SetAdditive(true)
			rfPaint(c, box, u, x, 740, w, h, 0, sh*0.6, asset)
			c.r.SetAdditive(false)
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ── finish::BEAMS 五色光柱 ────────────────────────────────────────────────

var rfBeamColors = [5]string{"red", "blue", "yellow", "green", "purple"}

// demoRFFinishBeamAnchors 取该侧最后 5 个命中事件的落点（768×1360 逻辑坐标）。
// 官方为最后 5 颗音符的 final_slot 像素位置；演示里用判定事件 x（0..1 → 0..768）与判定线 y=1112 近似。
func demoRFFinishBeamAnchors(d *demoState, blue bool) [5][2]float32 {
	out := [5][2]float32{{-100, 0}, {-100, 0}, {-100, 0}, {-100, 0}, {-100, 0}}
	if d == nil {
		return out
	}
	n := 0
	for i := len(d.hits) - 1; i >= 0 && n < 5; i-- {
		ev := d.hits[i]
		if ev.judge == demoJudgeMiss {
			continue
		}
		if blue {
			if ev.side != chart.SideBlue {
				continue
			}
		} else if ev.side != chart.SideRed {
			continue
		}
		x := float32(ev.x) * 768.0
		if x < 24 {
			x = 24
		} else if x > 744 {
			x = 744
		}
		out[n] = [2]float32{x, 1112}
		n++
	}
	return out
}

func (a *App) drawRFFinishBeams(c *canvas, box render.Rect, u float32, d *demoState, age int) {
	if d == nil {
		return
	}
	var sx, sy float32
	switch {
	case age >= 1 && age <= 10:
		a9 := age
		if a9 > 9 {
			a9 = 9
		}
		sx = 1.0
		sy = float32(a9) / 10.0
	case age >= 11 && age <= 59:
		sx = float32(60-age) / 50.0
		sy = 1.0 + float32(age-10)/500.0
	default:
		return
	}
	w := 72.0 * sx
	h := 720.0 * sy
	c.r.SetAdditive(true)
	drawSide := func(blue bool) {
		upper := blue
		anchors := demoRFFinishBeamAnchors(d, blue)
		for i, col := range rfBeamColors {
			ax, ay := anchors[i][0], anchors[i][1]
			if ax < 0 {
				continue
			}
			cy := ay - h/2
			if upper {
				cy = ay + h/2
			}
			angle := float32(0)
			if upper {
				angle = 180
			}
			rfPaint(c, box, u, ax, cy, w, h, angle, 1.0, "rf/fullcombo_line_"+col)
		}
	}
	drawSide(false)
	if d.two {
		drawSide(true)
	}
	c.r.SetAdditive(false)
}