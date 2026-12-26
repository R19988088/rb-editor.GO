package ui

import (
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// v3.28：自动演奏顶栏「经典 / 悠久」皮肤切换 + 6 代（悠久）常规音符绘制。
//
// 悠久官方包（E:\下载\动感弹珠 rb 悠久 contents\contents\data\graphics_rb6）核对结论：
//   - gmobject.ifs：obj_normal_* / obj_gold_* / obj_top_* / long_* / swich_* / obj_bigbang_*
//     / ef_jc_bigbang_* / ef_jc_ring / eff_bt / eff_loop / ef_jr / eff_just / eff_douji / top_assist_*；
//     v3.27 入库的 218 张全来自此包（BigBang、Switch、Unicode 命中特效都在这里）。
//   - gmbg_00.ifs：gmbg_00.png 386×616 为 6 代对局场地背景（v3.28 入库 rf/gmbg_00）；
//     gmbg_01 与 00 内容相同，gmbg_02 为联动曲背景（不采用）。
//   - gmexp_00/01.ifs：bomdef_* 爆炸帧；gmexp_effect.ifs：exp_damage_* / ef_tone_* / eff_line；
//     gmparts.ifs：6 代 HUD 零件；gmframe_00..05.ifs：街机木框 UI 部件；本版只接入场地背景与
//     top_assist_bg/line，其余保持原布局不动。
//   - BigBang（大按钮）只在悠久素材里存在：经典皮肤不绘制 BigBang / Switch 及其命中特效。
//
// 6 代 texturelist.xml 的坐标是 2×（uvrect/2 = 640 宽场地单位），所以普通音符、长按头尾、
// Switch 圆钮有效尺寸均为 72×72u，长按/Switch 竖条画布宽 92u，BigBang 360/240×72u。

const (
	demoRFNoteSizeUX = 72.0 // 6 代 obj_* / long_head_* / long_tail_* 官方原生直径（768 宽场地的 72px）
	demoRFLongWUX    = 92.0 // long_body_* 官方画布宽（94px 含 1px 留白；可视条宽 74）
)

// demoRFNoteAsset 返回悠久皮肤下普通 / 金色 / 上排 / 长按头的 6 代官方贴图名。
func demoRFNoteAsset(o *demoObj) string {
	if o == nil {
		return ""
	}
	col := "red"
	if o.side == chart.SideBlue {
		col = "blue"
	}
	if o.kind == demoObjLong {
		// v3.32：按 DLL 0x1014a530 mismatch（[ctx+0x14] 玩家色 != 音符色，[note+0x148]）：
		// 单打 1P 红视角下，红音符匹配 → long_head_*（下排）/ long_head_top_*（上排）+ long_head_bg_* 底填充；
		// 蓝音符不匹配 → obj_normal_blue（下排）/ obj_top_blue（上排）全圆徽章。
		// 对应官方截图 4（下排粉长按＝long_head_red 小圆徽+外环发光）与实机 f_007/f_010（上排蓝长按＝obj_top_blue 完整绿圆）。
		if o.side == chart.SideBlue {
			if o.top {
				return "rf/obj_top_blue"
			}
			return "rf/obj_normal_blue"
		}
		if o.top {
			return "rf/long_head_top_red"
		}
		return "rf/long_head_red"
	}
	if o.kind == demoObjSlide {
		return "rf/obj_gold_" + col
	}
	if o.top {
		return "rf/obj_top_" + col
	}
	if o.jreflec || o.target {
		return "rf/obj_gold_" + col
	}
	return "rf/obj_normal_" + col
}

// demoRFLongHeadBgAsset：6 代长按头底填充（半圆形端帽），红/蓝/上排都要画：
// 它盖住光带在音符头处的平直截断边，形成圆弧过渡（RecollectBeat hold.rs 的 parts.fill 始终绘制）。
func demoRFLongHeadBgAsset(o *demoObj) string {
	if o == nil || o.kind != demoObjLong {
		return ""
	}
	if o.top {
		return "rf/long_head_bg_top"
	}
	if o.side == chart.SideBlue {
		return "rf/long_head_bg_blue"
	}
	return "rf/long_head_bg_red"
}

// drawDemoRFNote 画 6 代音符头；长按头与 DLL 0x10155a00 一致走加法混合 (3,3)。
func (a *App) drawDemoRFNote(c *canvas, o *demoObj, cx, cy, sz, deg float32) bool {
	return a.drawDemoRFNoteAlpha(c, o, cx, cy, sz, deg, 1)
}

// drawDemoRFNoteAlpha 同 drawDemoRFNote，alpha 为整张音符头的整体不透明度（v3.51 入场淡入用）。
func (a *App) drawDemoRFNoteAlpha(c *canvas, o *demoObj, cx, cy, sz, deg, alpha float32) bool {
	if c == nil || c.r == nil || o == nil || sz <= 0 {
		return false
	}
	asset := demoRFNoteAsset(o)
	if asset == "" || !c.r.HasImage(asset) {
		return false
	}
	draw := func(img string, r render.Rect) {
		if alpha < 0.999 {
			c.r.DrawImageOpacity(img, r, alpha)
		} else {
			c.r.DrawImage(img, r)
		}
	}
	if o.kind == demoObjLong {
		c.r.SetAdditive(true)
	}
	if bg := demoRFLongHeadBgAsset(o); bg != "" && c.r.HasImage(bg) {
		c.pushRotate(cx, cy, deg)
		draw(bg, rect(-sz/2, -sz/2, sz, sz))
		c.resetTransform()
	}
	c.pushRotate(cx, cy, deg)
	draw(asset, rect(-sz/2, -sz/2, sz, sz))
	c.resetTransform()
	if o.kind == demoObjLong {
		c.r.SetAdditive(false)
	}
	return true
}

// demoRFLongTailBgAsset 返回 6 代长按尾帽底填充（gmobject long_tail_bg_*）。
func demoRFLongTailBgAsset(o *demoObj) string {
	if o == nil {
		return ""
	}
	if o.top {
		return "rf/long_tail_bg_top"
	}
	if o.side == chart.SideBlue {
		return "rf/long_tail_bg_blue"
	}
	return "rf/long_tail_bg_red"
}

// drawDemoRFSim 画 6 代同押（sim）光环（加法发光，素材有效 102×102u，102/72 倍音符直径）。
// v3.78：magic bit1（diagonal_ring）时改用斜向环素材 eff_douji_naname_{red,blue}
// （RecollectBeat skin.rs：DoujiRingDiagonalRed/Blue；普通同押仍用 eff_douji_normal）。
func (a *App) drawDemoRFSim(c *canvas, o *demoObj, cx, cy, sz, opacity float32) {
	if o == nil {
		return
	}
	a.drawDemoRFDoujiRing(c, o.side, o.diag, cx, cy, sz, 0.90*opacity)
}

// drawDemoRFDoujiRing 是悠久同押/斜向环的共用绘制：侧别决定斜向素材红/蓝，透明度可指定
// （Switch 头部入场等待期传 entry_alpha）。素材缺失时静默跳过。
func (a *App) drawDemoRFDoujiRing(c *canvas, side chart.Side, diagonal bool, cx, cy, sz, opacity float32) {
	if c == nil || c.r == nil || sz <= 0 || opacity <= 0 {
		return
	}
	asset := "rf/eff_douji_normal"
	if diagonal {
		asset = "rf/eff_douji_naname_red"
		if side == chart.SideBlue {
			asset = "rf/eff_douji_naname_blue"
		}
	}
	if !c.r.HasImage(asset) {
		asset = "rf/eff_douji_normal"
		if !c.r.HasImage(asset) {
			return
		}
	}
	diam := sz * float32(102.0/72.0)
	c.r.SetAdditive(true)
	c.pushRotate(cx, cy, 0)
	c.r.DrawImageOpacity(asset, rect(-diam/2, -diam/2, diam, diam), opacity)
	c.resetTransform()
	c.r.SetAdditive(false)
}

// drawDemoRFLongBeam 画悠久皮肤的长按光带与尾帽：
//   - 光带：gmobject 的 long_body_{red,blue} / long_body_top（94×314，有效 92×312u），
//     逐段从尾（pts[0]）铺到头（pts[last]）；黑底 RGB 素材走加法混合；
//   - 尾帽：long_tail_{red,blue} / long_tail_top（有效 72×72u），朝向 = 轨迹尾端切线角。
func (a *App) drawDemoRFLongBeam(c *canvas, L demoLayout, o *demoObj, pts []demoPt, kTail float64) {
	a.drawDemoRFLongBeamAlpha(c, L, o, pts, kTail, 1)
}

// drawDemoRFLongBeamAlpha 同 drawDemoRFLongBeam，alpha 用于漏按长按回缩后的整体淡出。
func (a *App) drawDemoRFLongBeamAlpha(c *canvas, L demoLayout, o *demoObj, pts []demoPt, kTail float64, alpha float32) {
	if c == nil || c.r == nil || o == nil || len(pts) < 2 || alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	v := L.view(o.side)
	// v3.49：6 代官方逻辑像素（768 宽）→ 屏幕像素；经典测试 view 回退 runX/640。
	unitPx := v.rfUnit()
	bw := unitPx * float32(demoRFLongWUX)
	bodyAsset := "rf/long_body_top"
	tailAsset := "rf/long_tail_top"
	if !o.top {
		col := "red"
		if o.side == chart.SideBlue {
			col = "blue"
		}
		bodyAsset = "rf/long_body_" + col
		tailAsset = "rf/long_tail_" + col
	}
	tailBgAsset := demoRFLongTailBgAsset(o)
	r, g, b := demoRGB(o.side, o.top)
	if c.r.HasImage(bodyAsset) {
		c.r.SetAdditive(true)
		for j := 0; j+1 < len(pts); j++ {
			ax, ay := v.pt(pts[j].x, pts[j].y)
			bx, by := v.pt(pts[j+1].x, pts[j+1].y)
			dx, dy := float64(bx-ax), float64(by-ay)
			length := float32(math.Hypot(dx, dy))
			if length < 1 {
				continue
			}
			deg := float32(math.Atan2(-dx, dy) * 180 / math.Pi)
			c.pushRotate((ax+bx)/2, (ay+by)/2, deg)
			if alpha < 0.999 {
				c.r.DrawImageOpacity(bodyAsset, rect(-bw/2, -length/2, bw, length), alpha)
			} else {
				c.r.DrawImage(bodyAsset, rect(-bw/2, -length/2, bw, length))
			}
			c.resetTransform()
		}
		c.r.SetAdditive(false)
	} else {
		// 贴图缺失兜底：折线光带
		for j := 0; j+1 < len(pts); j++ {
			ax, ay := v.pt(pts[j].x, pts[j].y)
			bx, by := v.pt(pts[j+1].x, pts[j+1].y)
			c.r.DrawLine(ax, ay, bx, by, rgba(r, g, b, 0.55*alpha), bw*0.8, render.CapRound, render.DashSolid)
			c.r.DrawLine(ax, ay, bx, by, rgba(255, 255, 255, 0.55*alpha), bw*0.22, render.CapRound, render.DashSolid)
		}
	}
	// 尾帽
	tx, ty := pts[0].x, pts[0].y
	sx, sy := v.pt(tx, ty)
	tsz := unitPx * float32(demoRFNoteSizeUX)
	tailAng := demoLongCapDeg(L, o, kTail)
	c.r.SetAdditive(true)
	c.r.FillEllipseRadialGradient(sx, sy, tsz*0.88, tsz*0.88, sx, sy, tsz*0.88,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.42*alpha)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	c.r.SetAdditive(false)
	// 尾帽：DLL 0x1015c560 的长按尾主贴图 + 尾底填充都以加法混合 (3,3) 绘制。
	c.r.SetAdditive(true)
	if c.r.HasImage(tailBgAsset) {
		c.pushRotate(sx, sy, tailAng)
		if alpha < 0.999 {
			c.r.DrawImageOpacity(tailBgAsset, rect(-tsz/2, -tsz/2, tsz, tsz), alpha)
		} else {
			c.r.DrawImage(tailBgAsset, rect(-tsz/2, -tsz/2, tsz, tsz))
		}
		c.resetTransform()
	}
	if c.r.HasImage(tailAsset) {
		c.pushRotate(sx, sy, tailAng)
		if alpha < 0.999 {
			c.r.DrawImageOpacity(tailAsset, rect(-tsz/2, -tsz/2, tsz, tsz), alpha)
		} else {
			c.r.DrawImage(tailAsset, rect(-tsz/2, -tsz/2, tsz, tsz))
		}
		c.resetTransform()
		c.r.SetAdditive(false)
		return
	}
	c.r.SetAdditive(false)
	c.circle(sx, sy, tsz*0.34, rgba(r, g, b, 0.85*alpha))
}

// drawDemoSkinToggle 画顶栏「经典 / 悠久」两段式皮肤切换（当前皮肤暖金高亮）。
func (a *App) drawDemoSkinToggle(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || c.r == nil {
		return
	}
	r0, r1 := L.skinBtns[0], L.skinBtns[1]
	box := render.Rect{L: r0.L, T: r0.T, R: r1.R, B: r0.B}
	c.r.FillRoundedRect(box, 8, 8, rgba(255, 255, 255, 0.055))
	c.r.FillRoundedRing(box, 8, 8, c.bw, render.Hex(0x2a3a52))
	for i := 0; i < 2; i++ {
		r := L.skinBtns[i]
		active := d.skin == demoSkinOrder[i]
		rr := render.Rect{L: r.L + 2, T: r.T + 2, R: r.R - 2, B: r.B - 2}
		if active {
			c.r.FillRoundedGradient(rr, 6, 6, rr.L, rr.T, rr.R, rr.B,
				render.Stop{Pos: 0, Color: render.Hex(0xffc451)},
				render.Stop{Pos: 1, Color: render.Hex(0xff9a4c)})
		} else if d.hoverSkin[i] {
			c.r.FillRoundedRect(rr, 6, 6, rgba(255, 255, 255, 0.10))
		}
		txt := render.Hex(0xcfe0f4)
		if active {
			txt = render.Hex(0x1a1206)
		} else if d.hoverSkin[i] {
			txt = render.Hex(0xffffff)
		}
		st := c.textStyle(11, 700, txt)
		st.Align = 1
		st.VAlign = 1
		c.text(demoSkinLabels[i], render.Rect{L: r.L, T: r.T, R: r.R, B: r.B}, st)
	}
}
