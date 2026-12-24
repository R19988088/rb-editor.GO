package ui

import (
	"math"

	"rbeditor/internal/chart"
)

// v3.31：悠久（6 代）点击 / 按住光效，严格按 reflecbeat.dll CTouchEffectManager 反推。
//
//   - 0x1015c920 OnTouch：在触点创建 1 个 sprite（0x1002ab70 建、0x1002ae40 包装）。
//   - 贴图表 0x1036bf34：eff_just_red_00..02 / eff_just_blue_00..02（42×42 星芒）。
//   - index = (rand()%2 + touchKind*3) % 6（优先不重复，>5 回退 0）；触摸点随机抖动 ±0x12。
//   - alpha 初值 0x50(80)，每帧 −3（60fps ≈ 0.444s 淡出）；加法混合 (3,3)。
//   - 0x1015c790 每帧只做 alpha 衰减，不做序列帧。
//
// v3.30 误把 gmobject 的 eff_loop_00..30（102×102 蓝色粒子烟花，非触点素材）当触点循环，
// v3.31 全部移除：普通点击/长按按住/slide/Switch 按住只使用官方 eff_just_* 星芒。
const (
	demoRFTouchSparkUX       = 72.0 // 实机触点星芒显示直径（640 宽场地单位，约 42px 贴图的 1.7×）
	demoRFTouchSparkVariants = 3
	demoRFTouchSparkAlpha    = float32(0x50) / 255.0 // 初值 80/255 ≈ 0.314
	demoRFTouchSparkDecay    = 3.0                   // 每帧 −3（60fps）
	demoRFTouchSparkTickFPS  = 60.0
	demoRFTouchSparkLife     = (float64(0x50) / demoRFTouchSparkDecay) / demoRFTouchSparkTickFPS // ≈0.444s
	demoRFTouchSparkJitter   = 18.0 // 0x12：随机偏移 ±18（640 宽单位）
	demoRFTouchHoldOpacity   = 0.31   // 按住期间持续显示的星芒透明度（与按下初值同档）
)

// demoRFTouchSparkAsset 返回触点星芒贴图：红方/蓝方各 3 种形状（eff_just_{red,blue}_00..02）。
func demoRFTouchSparkAsset(side chart.Side, variant int) string {
	col := "red"
	if side == chart.SideBlue {
		col = "blue"
	}
	v := ((variant % demoRFTouchSparkVariants) + demoRFTouchSparkVariants) % demoRFTouchSparkVariants
	return "rf/eff_just_" + col + "_" + pad2(v)
}

// demoRFTouchSparkOpacity 返回按下后 age 秒的星芒透明度：80→0 每帧 −3（60fps）。
func demoRFTouchSparkOpacity(age float64) float32 {
	if age < 0 {
		return 0
	}
	a := float64(demoRFTouchSparkAlpha) - demoRFTouchSparkDecay*demoRFTouchSparkTickFPS*age/255.0
	if a <= 0 {
		return 0
	}
	return float32(a)
}

// demoRFTouchJitter 返回按下时触点随机抖动（±18 场地单位）；自动演奏无真随机，用事件种子
// 做确定性哈希，保持每次重播同一命中位置稳定。
func demoRFTouchJitter(seed int) (float64, float64) {
	h := uint32(seed)*2654435761 + 0x9e3779b9
	h ^= h >> 15
	h *= 0x85ebca6b
	h ^= h >> 13
	hx := float64(h&0xffff)/65535.0*2 - 1
	hy := float64((h>>16)&0xffff)/65535.0*2 - 1
	return hx * demoRFTouchSparkJitter, hy * demoRFTouchSparkJitter
}

// drawDemoRFTouchSpark 在触点 (cx,cy) 绘制 6 代官方触点星芒（eff_just_*，加法发光，随 2P 翻转）。
func (a *App) drawDemoRFTouchSpark(c *canvas, v demoCourtView, cx, cy float32, side chart.Side, variant int, opacity float32) bool {
	if c == nil || c.r == nil || opacity <= 0 {
		return false
	}
	asset := demoRFTouchSparkAsset(side, variant)
	if !c.r.HasImage(asset) {
		return false
	}
	d := v.runX() * float32(demoRFTouchSparkUX) / 640.0
	c.r.SetAdditive(true)
	c.pushRotate(cx, cy, demoRotateDeg(v))
	c.r.DrawImageOpacity(asset, rect(-d/2, -d/2, d, d), opacity)
	c.resetTransform()
	c.r.SetAdditive(false)
	return true
}

// drawDemoRFLongTailFlare 在长按按住点叠 6 代官方 longTailFlare（eff_long_tail_{red,blue}，
// 130×102 五星星弧，加法发光）：对应经典皮肤 gmDrawLongTailFlare（半径 = 音符半径 ×1.6129）。
// 闪烁节奏沿用 demoFlickerOn（15Hz）。
func (a *App) drawDemoRFLongTailFlare(c *canvas, o *demoObj, cx, cy, sz, deg float32, t float64) bool {
	if c == nil || c.r == nil || o == nil || sz <= 0 || !demoFlickerOn(t) {
		return false
	}
	col := "red"
	if o.side == chart.SideBlue {
		col = "blue"
	}
	asset := "rf/eff_long_tail_" + col
	if !c.r.HasImage(asset) {
		return false
	}
	d := sz * 1.6129
	c.r.SetAdditive(true)
	c.pushRotate(cx, cy, deg)
	c.r.DrawImageOpacity(asset, rect(-d/2, -d/2, d, d), 0.92)
	c.resetTransform()
	c.r.SetAdditive(false)
	return true
}

// drawDemoRFSwitchHoldFx 画 Switch 按住时的触点星芒（替代 v3.30 错误的 eff_loop 循环）。
// 高亮环 swich_eff_on 由 drawDemoSwitchHead 叠在圆钮之上绘制（与编辑器一致）。
func (a *App) drawDemoRFSwitchHoldFx(c *canvas, L demoLayout, o *demoObj, t float64) {
	if c == nil || c.r == nil || o == nil {
		return
	}
	v := L.view(o.side)
	sx, sy := v.pt(o.hx, 1.0)
	variant := int(math.Floor(o.hitT/97.0)) + o.lane
	a.drawDemoRFTouchSpark(c, v, sx, sy, o.side, variant, demoRFTouchHoldOpacity)
}

// drawDemoRFSlideTouchFx 画 slide 按住滑行时触点处的官方星芒（不再使用 eff_loop 粒子球）。
func (a *App) drawDemoRFSlideTouchFx(c *canvas, L demoLayout, o *demoObj, sx, sy float32, t float64) {
	if c == nil || c.r == nil || o == nil {
		return
	}
	v := L.view(o.side)
	variant := int(math.Floor(o.hitT/89.0)) + o.lane
	a.drawDemoRFTouchSpark(c, v, sx, sy, o.side, variant, demoRFTouchHoldOpacity)
}