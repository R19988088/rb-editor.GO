package ui

import (
	"math"

	"rbeditor/internal/chart"
)

// v3.50：悠久（6 代）官方上排目标圈（gmparts line_top_*），对齐 RecollectBeat rings.rs：
//
//	对每个上排轨 x ∈ ring_xs（Basic/Medium: 128/640；Hard: 128/384/640），y = 上排落点线（1P 871 / 2P 431）：
//	  1. line_top_{red,blue}（74×12 横条，普通混合）alpha = beat_pulse × 0.5
//	  2. line_top_{red,blue}_mark_{you,rival}（74×74 圆盘+倒三角，加法混合）alpha = beat_pulse × 0.5
//	  3. line_top_eff（74×74 旋转光效，加法混合）alpha = 1，角度 = −(stage_tick % 60) × 6°（60 帧一圈）
//	  4. line_top_parts（74×74 外圈描边，加法混合）alpha = 1
//
// 颜色跟谱面侧（红/蓝）；mark 的 you/rival 跟本地/对手：单人为 you，2P 时蓝方对手为 rival。
// beat_pulse = 1 − frac(beat)（官方 6 代口径，入场前恒为 1）。
func (a *App) drawDemoRFRings6(c *canvas, L demoLayout, side chart.Side, topIdxs []int) bool {
	d := a.demo
	if d == nil || c == nil || c.r == nil || !c.r.HasImage("rf/line_top_red_mark_you") {
		return false
	}
	v := L.view(side)
	if !v.valid() {
		return false
	}
	u := float64(v.rfUnit())
	if u <= 0 {
		return false
	}
	localSide := chart.SideRed
	if !d.hasRed && d.hasBlue {
		localSide = chart.SideBlue
	}
	col := "red"
	if side == chart.SideBlue {
		col = "blue"
	}
	mark := "rf/line_top_" + col + "_mark_you"
	if d.two && side != localSide {
		mark = "rf/line_top_" + col + "_mark_rival"
	}
	stripe := "rf/line_top_" + col
	pulse := float32(demoRFBeatPulseAt(d.bpms, d.now) * 0.5)
	frame := int64(math.Floor(d.now * 60.0 / 1000.0))
	stageTick := frame + 355
	tick := stageTick % 60
	if tick < 0 {
		tick += 60
	}
	deg := -float32(tick) * 6.0 // (−tick × 360/60)°
	size := func(asset string) (float32, float32) {
		iw, ih := c.r.ImageSize(asset)
		if iw <= 0 || ih <= 0 {
			return 0, 0
		}
		// 解包 PNG 自带 1px 外边距，逻辑尺寸 = PNG − 2。
		return float32(iw-2) * float32(u), float32(ih-2) * float32(u)
	}
	// 贴图相对侧旋转（2P 翻转场 180°）。
	sideDeg := float32(0)
	if v.flipped {
		sideDeg = 180
	}
	for _, ti := range topIdxs {
		px, py := v.pt(demoRFTopX[ti], demoRFTopYCourt)
		// 1. 横条（普通混合）+ 2. mark（加法，拍点律动）
		c.pushRotate(px, py, sideDeg)
		if sw, sh := size(stripe); sw > 0 {
			c.r.SetAdditive(false)
			if pulse < 0.999 {
				c.r.DrawImageOpacity(stripe, rect(-sw/2, -sh/2, sw, sh), pulse)
			} else {
				c.r.DrawImage(stripe, rect(-sw/2, -sh/2, sw, sh))
			}
		}
		if mw, mh := size(mark); mw > 0 {
			c.r.SetAdditive(true)
			if pulse < 0.999 {
				c.r.DrawImageOpacity(mark, rect(-mw/2, -mh/2, mw, mh), pulse)
			} else {
				c.r.DrawImage(mark, rect(-mw/2, -mh/2, mw, mh))
			}
		}
		c.resetTransform()
		// 3. line_top_eff 旋转光效（加法，60 帧一圈）
		if c.r.HasImage("rf/line_top_eff") {
			if ew, eh := size("rf/line_top_eff"); ew > 0 {
				c.r.SetAdditive(true)
				c.pushRotate(px, py, sideDeg+deg)
				c.r.DrawImage("rf/line_top_eff", rect(-ew/2, -eh/2, ew, eh))
				c.resetTransform()
			}
		}
		// 4. 外圈描边（加法）
		if c.r.HasImage("rf/line_top_parts") {
			if ow, oh := size("rf/line_top_parts"); ow > 0 {
				c.r.SetAdditive(true)
				c.pushRotate(px, py, sideDeg)
				c.r.DrawImage("rf/line_top_parts", rect(-ow/2, -oh/2, ow, oh))
				c.resetTransform()
			}
		}
	}
	c.r.SetAdditive(false)
	return true
}

// demoRFStagePulse 供测试/对齐：官方节拍脉冲与其 30..100 发光百分比。
func demoRFStagePulse(bpms []chart.BpmEvent, nowMS float64) (float64, float64) {
	return demoRFBeatPulseAt(bpms, nowMS), demoRFGlowPercent(bpms, nowMS)
}