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
	// v3.78：官方 draw_slide head_scale：入场等待拍 scale=0.7+0.3·entry_alpha（alpha 即 entry）。
	if alpha < 1 {
		sc := float32(0.7 + 0.3*alpha)
		w *= sc
		h *= sc
	}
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

// v3.68：Switch 圆钮按悠久官方 switch.rs 的 marker 绘制：
//   - ON：swich_on 底图；OFF：swich_off_00 底图 + swich_off_01 X 覆盖层；
//   - tick >= 0（命中点亮后）：叠加 10 步脉冲高亮 swich_eff_on/off，以及 40 步旋转的 swich_eff 高光；
//   - tick < 0（飞行中/边界静态标记）：只画底图与 OFF 的 X 覆盖层，不做脉冲。
func (a *App) drawDemoSwitchMarker(c *canvas, L demoLayout, o *demoObj, sx, sy, alpha float32, on bool, tick int) bool {
	if c == nil || c.r == nil || o == nil {
		return false
	}
	v := L.view(o.side)
	sz := v.rfUnit() * float32(demoSwitchHeadUX)
	// v3.78：入场等待拍按官方 switch head_scale=0.7+0.3·entry_alpha 放大淡入（alpha 即 entry）。
	if alpha < 1 {
		sz *= float32(0.7 + 0.3*alpha)
	}
	asset := demoSwitchHeadAsset(on)
	deg := demoRotateDeg(v)
	if !c.r.HasImage(asset) {
		col := rgba(209, 173, 71, 0.9*alpha)
		if on {
			col = rgba(255, 214, 77, 0.95*alpha)
		}
		c.circle(sx, sy, sz*0.46, col)
		c.circle(sx, sy, sz*0.34, rgba(255, 255, 255, 0.28*alpha))
		return false
	}
	rc := rect(-sz/2, -sz/2, sz, sz)
	// 外圈柔光（加法）
	r, g, b := float32(178), float32(108), float32(255)
	if on {
		r, g, b = 255, 235, 115
	}
	c.r.SetAdditive(true)
	c.r.FillEllipseRadialGradient(sx, sy, sz*1.15, sz*1.15, sx, sy, sz*1.15,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.30*alpha)},
		render.Stop{Pos: 0.6, Color: rgba(r, g, b, 0.10*alpha)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	c.r.SetAdditive(false)
	c.pushRotate(sx, sy, deg)
	if alpha < 1 {
		c.r.DrawImageOpacity(asset, rc, alpha)
	} else {
		c.r.DrawImage(asset, rc)
	}
	c.resetTransform()
	if tick >= 0 {
		pulse, rot := demoSwitchHeadPulse(tick)
		hl := "rf/swich_eff_off"
		if on {
			hl = "rf/swich_eff_on"
		}
		if c.r.HasImage(hl) && pulse > 0 {
			c.r.SetAdditive(true)
			c.pushRotate(sx, sy, deg)
			c.r.DrawImageOpacity(hl, rc, alpha*pulse)
			c.resetTransform()
			c.r.SetAdditive(false)
		}
		if c.r.HasImage("rf/swich_eff") {
			// 官方 angle = body_angle - rotation（40 帧一圈）
			c.r.SetAdditive(true)
			c.pushRotate(sx, sy, deg-rot*180/math.Pi)
			c.r.DrawImageOpacity("rf/swich_eff", rc, alpha)
			c.resetTransform()
			c.r.SetAdditive(false)
		}
	}
	if !on && c.r.HasImage("rf/swich_off_01") {
		// OFF 的 X 覆盖层（飞行中、边界标记与按住前的 OFF 头都带）
		c.pushRotate(sx, sy, deg)
		c.r.DrawImageOpacity("rf/swich_off_01", rc, alpha)
		c.resetTransform()
	}
	return true
}

// demoSwitchHeadPulse 对应官方 switch_head_pulse(tick)：10 步脉冲 alpha 与 40 步旋转角（弧度）。
func demoSwitchHeadPulse(tick int) (alpha, rotRad float32) {
	if tick < 0 {
		return 0, 0
	}
	phase := tick
	dist := phase%10 - 5
	if dist < 0 {
		dist = -dist
	}
	alpha = float32(int(256.0*(0.1+0.06*float64(dist)))) / 255.0
	rotRad = float32(phase%40) * math.Pi / 40.0
	return alpha, rotRad
}

func (a *App) drawDemoSwitchHead(c *canvas, L demoLayout, o *demoObj, sx, sy, alpha float32, on bool) bool {
	return a.drawDemoSwitchMarker(c, L, o, sx, sy, alpha, on, -1)
}

// demoSwitchSegPoint 是 Switch 链上某一点在当前帧的屏幕位置。
type demoSwitchSegPoint struct {
	x, y   float32
	gy     float64
	passed bool
}

// demoSwitchCheckpointPoint 按悠久 scene_render.rs / switch_geometry 的等价口径计算检查点位置：
// 检查点 k 的判定时刻为 Tk，当前帧 t 时它的轨迹进度等于头部在 t-(Tk-hitT) 时的进度；
// 一旦 Tk 已到达判定线就钉在判定线 (hx,1)，之后随头部一起被吞掉（passed）。
func demoSwitchCheckpointPoint(v demoCourtView, o *demoObj, t, tk float64) demoSwitchSegPoint {
	if t >= o.hitT && tk <= t {
		sx, sy := v.pt(o.hx, 1.0)
		return demoSwitchSegPoint{x: sx, y: sy, gy: 1.0, passed: true}
	}
	gx, gy := o.head.posAt(t - (tk - o.hitT))
	sx, sy := v.pt(gx, gy)
	return demoSwitchSegPoint{x: sx, y: sy, gy: gy}
}

// drawDemoSwitchSeg 画一段从 p0（靠判定线/头部）到 p1（靠尾）的光带。
// 悠久官方 switch.rs 以 312px 为机身基准长度按段拉长；画布宽 92px（含两侧黑底留白，加法发光）。
func (a *App) drawDemoSwitchSeg(c *canvas, bw float32, asset string, on bool, p0, p1 demoSwitchSegPoint) {
	if c == nil || c.r == nil {
		return
	}
	dx, dy := p1.x-p0.x, p1.y-p0.y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 1.5 {
		return
	}
	mx, my := (p0.x+p1.x)/2, (p0.y+p1.y)/2
	// 贴图竖直朝上为 0°；若该段在屏幕上不是纯竖直（折返/2P 翻转）则按段方向旋转对齐。
	ang := float32(math.Atan2(float64(dx), float64(-dy)) * 180 / math.Pi)
	if !c.r.HasImage(asset) {
		col := rgba(168, 96, 240, 0.92)
		if on {
			col = rgba(255, 205, 70, 0.92)
		}
		c.pushRotate(mx, my, ang)
		c.roundBox(-bw/2, -length/2, bw, length, bw*0.2, col)
		c.resetTransform()
		return
	}
	c.r.SetAdditive(true)
	c.pushRotate(mx, my, ang)
	c.r.DrawImage(asset, rect(-bw/2, -length/2, bw, length))
	c.resetTransform()
	c.r.SetAdditive(false)
}

// drawDemoSwitchTail 画悠久官方尾帽（奇数边界时最后一段的 ON 半圆）：long_tail_bg_switch + long_tail_switch。
func (a *App) drawDemoSwitchTail(c *canvas, L demoLayout, o *demoObj, sx, sy float32) {
	if c == nil || c.r == nil || o == nil {
		return
	}
	v := L.view(o.side)
	sz := v.rfUnit() * float32(demoSwitchHeadUX)
	deg := demoRotateDeg(v)
	rc := rect(-sz/2, -sz/2, sz, sz)
	if c.r.HasImage("rf/long_tail_bg_switch") {
		c.pushRotate(sx, sy, deg)
		c.r.DrawImage("rf/long_tail_bg_switch", rc)
		c.resetTransform()
	}
	if c.r.HasImage("rf/long_tail_switch") {
		c.pushRotate(sx, sy, deg)
		c.r.DrawImage("rf/long_tail_switch", rc)
		c.resetTransform()
	}
}

// drawDemoSwitchBody 画 Switch 的多段黄/紫交替机身与检查点标记（v3.68 按官方 switch.rs 重做）：
//   - 段 i 从头部/判定线近端向外数：偶数 = ON 黄（swich_long_body_on），奇数 = OFF 紫（swich_long_body_off）；
//   - 中间边界：偶数索引 = OFF（off_00 + X 覆盖层 + eff_off），奇数 = ON；
//   - 检查点数量 m 为奇数时，最后一个点是尾帽（long_tail_bg_switch/long_tail_switch）；偶数时全部是边界标记；
//   - 各段端点由 SwitchPath 每个检查点的时间按轨迹反推（demoSwitchCheckpointPoint），不是固定中点。
func (a *App) drawDemoSwitchBody(c *canvas, L demoLayout, o *demoObj, t float64) {
	if c == nil || c.r == nil || o == nil || t < o.head.start || t > o.endT {
		return
	}
	v := L.view(o.side)
	// 头部（命中前沿轨迹飞行，命中后钉在判定线）
	var head demoSwitchSegPoint
	if t >= o.hitT {
		head.x, head.y = v.pt(o.hx, 1.0)
		head.gy = 1.0
	} else {
		gx, gy := o.head.posAt(t)
		head.x, head.y = v.pt(gx, gy)
		head.gy = gy
	}
	pts := make([]demoSwitchSegPoint, 0, len(o.nodes))
	pts = append(pts, head)
	for k := 1; k < len(o.nodes); k++ {
		pts = append(pts, demoSwitchCheckpointPoint(v, o, t, o.nodes[k].t))
	}
	if len(pts) < 2 {
		return
	}
	bw := v.rfUnit() * float32(demoSwitchBodyFrameUX)
	for i := 0; i+1 < len(pts); i++ {
		on := i%2 == 0
		a.drawDemoSwitchSeg(c, bw, demoSwitchBodyAsset(on), on, pts[i], pts[i+1])
	}
	m := len(pts) - 1
	limit := m
	if m%2 == 1 {
		// 最后一点是尾帽（对应当前还没被完全吞掉的结束点）
		if !pts[m].passed {
			a.drawDemoSwitchTail(c, L, o, pts[m].x, pts[m].y)
		}
		limit = m - 1
	}
	for k := 0; k < limit; k++ {
		p := pts[k+1]
		if p.passed {
			continue
		}
		// v3.78：RecollectBeat switch_marks 要求 exposed && before_line 才画检查点；
		// exposed = 该检查点的轨迹进度已越过入场原点（等价于 t > start + (tk−hitT)）。
		// 注意：带环的未显露点官方仍会在原点画环（scene_render switch_rings 注释）。
		exposed := k+1 < len(o.nodes) && t > o.head.start+(o.nodes[k+1].t-o.hitT)
		if exposed {
			a.drawDemoSwitchMarker(c, L, o, p.x, p.y, 1, k%2 == 1, -1)
		}
		// SOP 检查点 route 低两位 = 同押环 bit0 / 斜向环 bit1（只画在非尾帽的边界点）。
		if k+1 < len(o.nodes) && o.nodes[k+1].route&1 != 0 {
			sz := v.rfUnit() * float32(demoRFNoteSizeUX)
			a.drawDemoRFDoujiRing(c, o.side, o.nodes[k+1].route&2 != 0, p.x, p.y, sz, 1)
		}
	}
}

// drawDemoSwitchHold 画命中后贴在判定线上的 ON 圆钮：按官方 light_age 帧号驱动
// 10 步脉冲高亮（swich_eff_on）与 40 步旋转高光（swich_eff），外加官方按住特效。
func (a *App) drawDemoSwitchHold(c *canvas, L demoLayout, o *demoObj, t float64) {
	if c == nil || o == nil {
		return
	}
	v := L.view(o.side)
	sx, sy := v.pt(o.hx, 1.0)
	a.drawDemoRFSwitchHoldFx(c, L, o, t)
	tick := int(math.Floor((t - o.hitT) * 60.0 / 1000.0))
	if tick < 0 {
		tick = 0
	}
	a.drawDemoSwitchMarker(c, L, o, sx, sy, 1, true, tick)
}
