package ui

import (
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// v3.25：RBFF v20 新增音符的官方素材绘制。
// v3.27：素材整体更新为 6 代（REFLEC BEAT 悠久のリフレシア）官方 note 素材包
// （用户提供「6代note参考用.7z」，218 张 PNG + texturelist.xml）：
//
//	BigBang：obj_bigbang_big_{red,blue} 362×74（uv 720×144 / 2，有效 360×72，四周 1px 留白）
//	         obj_bigbang_small_{red,blue} 242×74（有效 240×72）
//	Switch ：swich_on / swich_off_00 / swich_off_01 74×74（有效 72×72，1px 留白）
//	         swich_long_body_on/off 94×314（uv 184×624 / 2 = 92×312；两侧各 10px 黑底留白，
//	         可视黄/紫光条宽 74，与 72 圆钮同宽；黑底按官方加法发光绘制）
//	命中特效：ef_jc_bigbang_{00..02} 402×102 / ef_jc_bigbang_s_{00..02} 282×102
//	         （与 362×74 / 242×74 胶囊外扩 20×14px 对齐的 3 帧描边闪光），
//	         ef_jc_bigbang_or 102×102（橙色径向爆闪）；均为黑底 RGB 加法素材。
//
// 场地宽度 640 单位（runX），素材按 6 代 texturelist 的 1× 比例换算：
// BigBang 横条高 72/640·runX、Switch 圆钮直径 72/640·runX，Switch 竖条画布宽 92/640·runX。

func demoBigBangAsset(side chart.Side, big bool) string {
	col := "red"
	if side == chart.SideBlue {
		col = "blue"
	}
	if big {
		return "rf/obj_bigbang_big_" + col
	}
	return "rf/obj_bigbang_small_" + col
}

func demoSwitchHeadAsset(on bool) string {
	if on {
		return "rf/swich_on"
	}
	return "rf/swich_off_00"
}

func demoSwitchBodyAsset(on bool) string {
	if on {
		return "rf/swich_long_body_on"
	}
	return "rf/swich_long_body_off"
}

// v3.27 6 代官方素材尺寸（court 单位，640 宽口径；来源 texturelist.xml 的 2× imgrect/uvrect 折半）。
const (
	demoBigBangBigWUX     = 360.0
	demoBigBangSmallWUX   = 240.0
	demoBigBangHUX        = 72.0
	demoSwitchHeadUX      = 72.0
	demoSwitchBodyFrameUX = 92.0 // uvrect 184/2：画布 92×312，内部黄/紫光条 74 宽与 72 圆钮同宽
	demoBigBangFxFrames   = 3    // ef_jc_bigbang_00..02（大）/ ef_jc_bigbang_s_00..02（小）
	demoBigBangFxFPS      = 60.0 // v3.42：按 libafp 实证 afp 编码帧率 60.0fps（原 24.0 为占位）；3 帧循环描边闪光
)

// 6 代 BigBang 命中描边闪光帧（大：402×102 / 小：282×102，文件名两位数帧号 00..02）。
// v3.36：官方 afp 形状顺序为 shape5(空) → shape10(ef_jc_bigbang_02) → shape13(_01) → shape16(_00)，
// 因此播放序是 02 → 01 → 00，而不是文件名正序。
var (
	demoBigBangHitFrames      = [demoBigBangFxFrames]string{"rf/ef_jc_bigbang_02", "rf/ef_jc_bigbang_01", "rf/ef_jc_bigbang_00"}
	demoBigBangHitFramesSmall = [demoBigBangFxFrames]string{"rf/ef_jc_bigbang_s_02", "rf/ef_jc_bigbang_s_01", "rf/ef_jc_bigbang_s_00"}
)

// demoBigBangHitFxAsset 返回 6 代 BigBang 命中描边闪光帧贴图名（大：ef_jc_bigbang_XX，小：ef_jc_bigbang_s_XX）。
func demoBigBangHitFxAsset(big bool, frame int) string {
	f := ((frame % demoBigBangFxFrames) + demoBigBangFxFrames) % demoBigBangFxFrames
	if big {
		return demoBigBangHitFrames[f]
	}
	return demoBigBangHitFramesSmall[f]
}

// demoBigBangHitFxFrame 按命中后的动画秒数取 3 帧循环序号。
func demoBigBangHitFxFrame(age float64) int {
	if age < 0 {
		return 0
	}
	return int(age*demoBigBangFxFPS) % demoBigBangFxFrames
}

// demoBigBangHitFxSize 返回描边闪光贴图的绘制宽高：与 BigBang 底图同中心，
// 按 6 代官方图像留白对齐（402×102 对应 362×74、282×102 对应 242×74）。
// unit 为 6 代官方逻辑像素→屏幕像素比例（v.rfUnit()）。
func demoBigBangHitFxSize(unit float32, big bool) (fw, fh float32) {
	baseW := float32(demoBigBangSmallWUX)
	if big {
		baseW = float32(demoBigBangBigWUX)
	}
	bw := unit * baseW
	bh := unit * float32(demoBigBangHUX)
	fw = bw * 402.0 / 362.0
	if !big {
		fw = bw * 282.0 / 242.0
	}
	fh = bh * 102.0 / 74.0
	return fw, fh
}

// demoBigBangHitFxAlpha 是描边闪光在 demoFxLife 窗口内的不透明度包络：前 55% 满亮，后段线性淡出。
func demoBigBangHitFxAlpha(p float32) float32 {
	if p < 0 || p > 1 {
		return 0
	}
	if p <= 0.55 {
		return 1
	}
	return demoClamp01F((1 - p) / 0.45)
}

func demoRotateDeg(v demoCourtView) float32 {
	if v.flipped {
		return 180
	}
	return 0
}

// drawDemoBigBang 画 BigBang 横条（命中前飞行 / 命中后的命中特效由命中闪光处理）。
// 返回 false 表示贴图缺失，由 drawDemoFly 回退到几何胶囊条。
func (a *App) drawDemoBigBang(c *canvas, L demoLayout, o *demoObj, sx, sy, alpha float32) bool {
	if c == nil || c.r == nil || o == nil || !c.r.HasImage(demoBigBangAsset(o.side, o.big)) {
		return false
	}
	v := L.view(o.side)
	// v3.49：BigBang 官方原生像素（360/240×72）按 768 宽口径换算。
	unit := v.rfUnit()
	w := unit * float32(demoBigBangSmallWUX)
	if o.big {
		w = unit * float32(demoBigBangBigWUX)
	}
	h := unit * float32(demoBigBangHUX)
	if alpha < 1 {
		// 先画一层柔光再画贴图，保持官方横条边缘清晰
		col := [3]float32{255, 82, 82}
		if o.side == chart.SideBlue {
			col = [3]float32{82, 158, 255}
		}
		c.r.SetAdditive(true)
		c.r.FillEllipseRadialGradient(sx, sy, w*0.62, h*1.8, sx, sy, w*0.62,
			render.Stop{Pos: 0, Color: rgba(col[0], col[1], col[2], 0.20*alpha)},
			render.Stop{Pos: 1, Color: rgba(col[0], col[1], col[2], 0)})
		c.r.SetAdditive(false)
	}
	c.pushRotate(sx, sy, demoRotateDeg(v))
	rc := rect(-w/2, -h/2, w, h)
	if alpha < 1 {
		c.r.DrawImageOpacity(demoBigBangAsset(o.side, o.big), rc, alpha)
	} else {
		c.r.DrawImage(demoBigBangAsset(o.side, o.big), rc)
	}
	c.resetTransform()
	return true
}

// drawDemoBigBangHitFx 画 6 代官方 BigBang 命中特效（v3.27）：
//   - ef_jc_bigbang_{00..02}（大）/ ef_jc_bigbang_s_{00..02}（小）：60fps（v3.42 实证）循环的 3 帧胶囊描边闪光，
//     尺寸按 6 代素材留白与底图对齐（402×102 ↔ 362×74、282×102 ↔ 242×74）；
//   - ef_jc_bigbang_or：102×102 橙色径向爆闪，与描边同中心同高度。
//
// 两张图都是 alpha 全 255 的黑底 RGB 素材（texturelist argb8888rev），必须走加法混合，黑色不盖底。
func (a *App) drawDemoBigBangHitFx(c *canvas, L demoLayout, f demoFx, age float64, p float32) {
	if c == nil || c.r == nil {
		return
	}
	asset := demoBigBangHitFxAsset(f.bigbangBig, demoBigBangHitFxFrame(age))
	if !c.r.HasImage(asset) {
		return
	}
	fo := demoBigBangHitFxAlpha(p)
	if fo <= 0 {
		return
	}
	v := L.view(f.side)
	sx, sy := v.pt(f.x, f.y)
	// v3.30：官方 gmexp_00 exp1_bigbang 主特效（金色竖光柱 eff_line_00 + ef_a 星屑 + ef_b 星环 + ef 星芒）。
	a.drawDemoRFBigBangExpFx(c, L, f, age, fo)
	fw, fh := demoBigBangHitFxSize(v.rfUnit(), f.bigbangBig)
	c.r.SetAdditive(true)
	c.pushRotate(sx, sy, demoRotateDeg(v))
	c.r.DrawImageOpacity(asset, rect(-fw/2, -fh/2, fw, fh), 0.88*fo)
	if c.r.HasImage("rf/ef_jc_bigbang_or") {
		c.r.DrawImageOpacity("rf/ef_jc_bigbang_or", rect(-fh/2, -fh/2, fh, fh), 0.72*fo)
	}
	c.resetTransform()
	c.r.SetAdditive(false)
}

// drawDemoBigBangFallback 在无贴图时绘制圆角胶囊替代（单元测试/资源损坏兜底）。
func (a *App) drawDemoBigBangFallback(c *canvas, L demoLayout, o *demoObj, sx, sy float32) {
	v := L.view(o.side)
	// v3.49：BigBang 官方原生像素（360/240×72）按 768 宽口径换算。
	unit := v.rfUnit()
	w := unit * float32(demoBigBangSmallWUX)
	if o.big {
		w = unit * float32(demoBigBangBigWUX)
	}
	h := unit * float32(demoBigBangHUX)
	r, g, b := demoRGB(o.side, false)
	c.pushRotate(sx, sy, demoRotateDeg(v))
	c.roundBox(-w/2, -h/2, w, h, h/2, rgba(r, g, b, 0.86))
	c.roundBoxBorder(-w/2, -h/2, w, h, h/2, render.Color{}, rgba(255, 255, 255, 0.75), 2.2)
	c.resetTransform()
	c.text("REFLEC BEAT", render.Rect{L: sx - w/2, T: sy - h*0.42, R: sx + w/2, B: sy + h*0.42}, render.TextStyle{
		Size: h * 0.30, Color: rgba(255, 255, 255, 0.94), Align: 1, VAlign: 1, Weight: 700,
	})
}

func (a *App) drawDemoSwitchHead(c *canvas, L demoLayout, o *demoObj, sx, sy, alpha float32, on bool) bool {
	if c == nil || c.r == nil || o == nil {
		return false
	}
	v := L.view(o.side)
	sz := v.rfUnit() * float32(demoSwitchHeadUX)
	asset := demoSwitchHeadAsset(on)
	// 外圈柔光（加法）
	r, g, b := float32(255), float32(204), float32(64)
	if on {
		r, g, b = 255, 235, 115
	}
	if c.r.HasImage(asset) {
		c.r.SetAdditive(true)
		c.r.FillEllipseRadialGradient(sx, sy, sz*1.15, sz*1.15, sx, sy, sz*1.15,
			render.Stop{Pos: 0, Color: rgba(r, g, b, 0.36*alpha)},
			render.Stop{Pos: 0.6, Color: rgba(r, g, b, 0.12*alpha)},
			render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
		c.r.SetAdditive(false)
		c.pushRotate(sx, sy, demoRotateDeg(v))
		rc := rect(-sz/2, -sz/2, sz, sz)
		if alpha < 1 {
			c.r.DrawImageOpacity(asset, rc, alpha)
		} else {
			c.r.DrawImage(asset, rc)
		}
		c.resetTransform()
		// v3.30：官方高亮环 swich_eff_on（ON 黄环）/ swich_eff_off（OFF 紫环）叠在圆钮之上。
		eff := "rf/swich_eff_off"
		if on {
			eff = "rf/swich_eff_on"
		}
		if c.r.HasImage(eff) {
			c.r.SetAdditive(true)
			c.pushRotate(sx, sy, demoRotateDeg(v))
			c.r.DrawImageOpacity(eff, rc, 0.90*alpha)
			c.resetTransform()
			c.r.SetAdditive(false)
		}
		return true
	}
	// 兜底：黄色圆钮
	col := rgba(209, 173, 71, 0.9*alpha)
	if on {
		col = rgba(255, 214, 77, 0.95*alpha)
	}
	c.circle(sx, sy, sz*0.46, col)
	c.circle(sx, sy, sz*0.34, rgba(255, 255, 255, 0.28*alpha))
	return false
}

// drawDemoSwitchBody 画 Switch 的黄色竖条主体：头在判定线之前时从头拖到尾（on=false），
// 命中后保持阶段固定在判定线与尾之间（on=true），到尾后消失。
func (a *App) drawDemoSwitchBody(c *canvas, L demoLayout, o *demoObj, t float64) {
	if c == nil || c.r == nil || o == nil || t < o.head.start || t > o.endT {
		return
	}
	v := L.view(o.side)
	headX, headY := o.head.posAt(t)
	if t >= o.hitT {
		headX, headY = o.hx, 1.0
	}
	dur := o.endT - o.hitT
	tailX, tailY := o.head.posAt(t - dur)
	_ = tailX
	hx, hy := v.pt(headX, headY)
	tx, ty := v.pt(headX, tailY)
	_ = tx
	if hy < ty {
		hy, ty = ty, hy
	}
	bodyH := hy - ty
	if bodyH < 2 {
		return
	}
	// 6 代官方 uvrect 184/2=92：画布 94×314（含 1px 外边 + 两侧黑底留白），内部黄/紫光条 74 宽。
	bw := v.rfUnit() * float32(demoSwitchBodyFrameUX)
	cx, cy := hx, (hy+ty)/2
	sz := v.rfUnit() * float32(demoSwitchHeadUX)
	deg := demoRotateDeg(v)
	asset := demoSwitchBodyAsset(false)
	onAsset := demoSwitchBodyAsset(true)
	// 命中后（悠久长按，官方截图 5）：尾端是金色 ON 圆钮；上半段紫带（OFF）到中段开关钮，
	// 中段开关钮（紫底 X swich_off_01 + swich_eff_off 金环），下半段黄带（ON）到判定点 ON 圆钮。
	// 命中前：整段紫带 OFF，头部为 OFF 圆钮，尾端挂 ON 圆钮。
	if t < o.hitT {
		c.r.SetAdditive(true)
		if c.r.HasImage(asset) {
			c.pushRotate(cx, cy, deg)
			c.r.DrawImage(asset, rect(-bw/2, -bodyH/2, bw, bodyH))
			c.resetTransform()
		}
		c.r.SetAdditive(false)
		// 尾端 ON 圆钮（截图 5 顶部金 ON）
		a.drawDemoSwitchHead(c, L, o, hx, ty, 1, true)
		return
	}
	// 命中保持：两段异色光带 + 中段开关钮 + 尾端 ON 圆钮
	midY := (hy + ty) / 2
	upH := midY - ty // 上半段：紫 OFF
	dnH := hy - midY // 下半段：黄 ON
	c.r.SetAdditive(true)
	if c.r.HasImage(asset) && upH > 1 {
		c.pushRotate(cx, ty+upH/2, deg)
		c.r.DrawImage(asset, rect(-bw/2, -upH/2, bw, upH))
		c.resetTransform()
	}
	if c.r.HasImage(onAsset) && dnH > 1 {
		c.pushRotate(cx, midY+dnH/2, deg)
		c.r.DrawImage(onAsset, rect(-bw/2, -dnH/2, bw, dnH))
		c.resetTransform()
	}
	c.r.SetAdditive(false)
	// 尾端 ON 圆钮
	a.drawDemoSwitchHead(c, L, o, hx, ty, 1, true)
	// 中段 Switch 开关钮（OFF/X 圆钮 + 紫色高亮环）
	midBtn := "rf/swich_off_01"
	if c.r.HasImage(midBtn) {
		c.pushRotate(cx, midY, deg)
		c.r.DrawImage(midBtn, rect(-sz/2, -sz/2, sz, sz))
		if c.r.HasImage("rf/swich_eff_off") {
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity("rf/swich_eff_off", rect(-sz/2, -sz/2, sz, sz), 0.90)
			c.r.SetAdditive(false)
		}
		c.resetTransform()
	}
}

// drawDemoSwitchHold 画命中后贴在判定线上的 ON 圆钮（带脉冲）。
func (a *App) drawDemoSwitchHold(c *canvas, L demoLayout, o *demoObj, t float64) {
	if c == nil || o == nil {
		return
	}
	v := L.view(o.side)
	sx, sy := v.pt(o.hx, 1.0)
	sz := v.rfUnit() * float32(demoSwitchHeadUX)
	pulse := float32(1 + 0.06*math.Sin(t*0.02))
	a.drawDemoRFSwitchHoldFx(c, L, o, t)
	a.drawDemoSwitchHead(c, L, o, sx, sy, 1, true)
	// 命中脉冲环
	ringR := sz * 0.56 * pulse
	c.r.SetAdditive(true)
	c.r.FillEllipseRadialGradient(sx, sy, ringR*1.4, ringR*1.4, sx, sy, ringR*1.4,
		render.Stop{Pos: 0, Color: rgba(255, 235, 128, 0.16)},
		render.Stop{Pos: 1, Color: rgba(255, 230, 102, 0)})
	c.r.SetAdditive(false)
}
