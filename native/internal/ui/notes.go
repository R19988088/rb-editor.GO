package ui

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
	"rbeditor/internal/render"
)

// P5 画布音符层：音符 / 长按 / Slide / Chain / 反射连线 / 随机环 / 球速标签 /
// 选中框 / 悬停提示 / 框选矩形。

type noteView struct {
	g          stageGeom
	now        float64
	px         float64
	layout     chart.LaneLayout
	notes      []chart.MNote
	byID       map[string]*chart.MNote
	selected   map[string]bool
	linked     map[string]bool
	targets    map[string]bool
	speed      map[string]string
	showRandom bool
}

func (a *App) zoomValue() float64 {
	z := a.State.Zoom
	if z <= 0 {
		return 1
	}
	if z < 0.25 {
		return 0.25
	}
	if z > 4 {
		return 4
	}
	return z
}

func (a *App) pxPerMs() float64 {
	chart.SetZoom(a.zoomValue())
	return chart.PxPerMs()
}

func (c *canvas) pushRotate(ax, ay, deg float32) {
	rad := float64(deg) * math.Pi / 180
	cs, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
	// v3.26：叠加震屏全局偏移（默认 0,0 时与原行为完全一致）。
	c.r.SetTransform(cs, sn, -sn, cs, ax+c.ox, ay+c.oy)
}

func (c *canvas) resetTransform() { c.r.SetTransform(1, 0, 0, 1, c.ox, c.oy) }

// setOriginOffset 设置震屏全局平移偏移（CSS 像素）并立即作用到当前变换。
// 必须与 resetTransform 的恢复语义配合：震屏区域内 resetTransform 回到该偏移而非单位阵。
func (c *canvas) setOriginOffset(dx, dy float32) {
	c.ox, c.oy = dx, dy
	c.resetTransform()
}

func (a *App) newNoteView(g stageGeom) *noteView {
	now := a.State.Now
	px := a.pxPerMs()
	v := &noteView{
		g:          g,
		now:        now,
		px:         px,
		layout:     a.laneLayout(),
		notes:      rb.MarkSim(a.State.Notes),
		selected:   make(map[string]bool, len(a.State.Selected)),
		linked:     make(map[string]bool),
		targets:    make(map[string]bool),
		showRandom: a.State.ShowRandom,
	}
	for _, id := range a.State.Selected {
		v.selected[id] = true
	}
	for _, l := range a.State.Links {
		v.linked[l.From] = true
		v.linked[l.To] = true
		v.targets[l.From] = true
	}
	v.byID = make(map[string]*chart.MNote, len(v.notes))
	for i := range v.notes {
		v.byID[v.notes[i].ID] = &v.notes[i]
	}
	if a.State.Tool == ToolSpeed {
		den := a.State.Place.Den
		fly := a.State.FlyTime
		if fly <= 0 {
			fly = 2400
		}
		v.speed = make(map[string]string, len(v.notes))
		for i := range v.notes {
			n := &v.notes[i]
			sp := chart.SpeedOfNote(n.Time, n.Fly, a.State.BPMEvents, fly, &den)
			v.speed[n.ID] = chart.SpeedLabel(sp.Num)
		}
	}
	return v
}

// 场地区域内坐标（field 左上角为原点，CSS 逻辑像素）。
func (v *noteView) xLane(side chart.Side, lane float64, top bool) float32 {
	if top {
		return float32(chart.TopLaneX(side, int(lane), v.layout))
	}
	return float32(chart.MainLaneX(side, int(lane), v.layout))
}

func (v *noteView) xNote(n *chart.MNote) float32 { return v.xLane(n.Side, n.Lane, n.IsTop()) }

func (v *noteView) yTime(t float64) float32 {
	return float32(float64(v.g.judgeY) - (t-v.now)*v.px)
}

// 屏幕绝对坐标。
func (v *noteView) sxNote(n *chart.MNote) float32 { return v.g.fieldL + v.xNote(n) }
func (v *noteView) sxLane(side chart.Side, lane float64, top bool) float32 {
	return v.g.fieldL + v.xLane(side, lane, top)
}
func (v *noteView) syTime(t float64) float32 { return v.g.fieldT + v.yTime(t) }

func (v *noteView) visibleRange() chart.TimeRange {
	// 场地 body 的屏幕 y 范围是 [bodyT, hState]（field 局部坐标）；音符 y=judgeY-(t-now)*px。
	// 按当前 judgeY 反推整个可见场地对应的时间段，哨兵/极端布局下也不会漏画底部音符。
	px := v.px
	if !(px > 0) {
		h := float64(v.g.bodyHState)
		return chart.TimeRange{From: v.now - h, To: v.now + h}
	}
	top := v.now + float64(v.g.judgeY-v.g.bodyT)/px
	bottom := v.now + float64(v.g.judgeY-v.g.hState)/px
	if bottom > top {
		bottom, top = top, bottom
	}
	pad := 24 / px
	return chart.TimeRange{From: bottom - pad, To: top + pad}
}

// ── Chain 连线 ──────────────────────────────────────────────────────────

func (a *App) drawChainLinks(c *canvas, v *noteView) {
	if len(a.State.Chains) == 0 {
		return
	}
	rng := v.visibleRange()
	clip := c.snapRect(v.g.fieldL, v.g.bodyT, v.g.fieldW, v.g.bodyHState)
	c.r.PushClip(clip)
	for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
		byID := make(map[string]*chart.MNote)
		for i := range v.notes {
			n := &v.notes[i]
			if n.Side == side && chart.NoteVisible(n, rng) {
				byID[n.ID] = n
			}
		}
		if len(byID) == 0 {
			continue
		}
		for _, group := range a.State.Chains {
			for idx := 0; idx+1 < len(group); idx++ {
				na := byID[group[idx]]
				nb := byID[group[idx+1]]
				if na == nil || nb == nil {
					continue
				}
				x1 := v.sxNote(na)
				x2 := v.sxNote(nb)
				y1 := v.syTime(na.Time)
				y2 := v.syTime(nb.Time)
				dx, dy := x2-x1, y2-y1
				length := float32(math.Hypot(float64(dx), float64(dy)))
				if length < 1 {
					length = 1
				}
				angle := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
				midX, midY := (x1+x2)/2, (y1+y2)/2
				col := rgba(255, 70, 110, 0.95)
				glow := rgba(255, 60, 100, 0.18)
				if side == chart.SideBlue {
					col = rgba(80, 175, 255, 0.95)
					glow = rgba(70, 160, 255, 0.18)
				}
				if na.IsTop() {
					col = rgba(140, 230, 90, 0.92)
					glow = rgba(120, 220, 80, 0.18)
				}
				c.pushRotate(midX, midY, angle)
				c.r.FillRoundedRect(render.Rect{L: -length/2 - 2, T: -3.5, R: length/2 + 2, B: 3.5}, 3.5, 3.5, glow)
				c.r.FillRoundedRect(render.Rect{L: -length / 2, T: -1.5, R: length / 2, B: 1.5}, 1.5, 1.5, col)
				c.resetTransform()
			}
		}
	}
	c.r.PopClip()
}

// ── 音符 ────────────────────────────────────────────────────────────────

// editorRefSkin 返回编辑器当前是否为悠久（6 代）皮肤。
func (a *App) editorRefSkin() bool { return a.editorSkin == demoSkinReflesia }

// editorRFNoteAsset 返回编辑器悠久皮肤下的音符贴图（6 代官方素材，36px 基准）：
// 普通→obj_normal_*；上排→obj_top_*；金/JustReflec→obj_gold_*；目标落点→top_assist_line。
func editorRFNoteAsset(n *chart.MNote, isTarget bool) (name string, size float32) {
	col := "red"
	if n.Side == chart.SideBlue {
		col = "blue"
	}
	if isTarget && !n.IsTop() {
		return "rf/top_assist_line", 34
	}
	if n.IsTop() {
		// 上排音符：6 代 obj_top 贴图本身含三圆圈/箭头结构
		return "rf/obj_top_" + col, 36
	}
	if n.IsJustReflec() {
		return "rf/obj_gold_" + col, 36
	}
	return "rf/obj_normal_" + col, 36
}

func noteAsset(n *chart.MNote, isTarget bool) (name string, size float32) {
	blue := n.Side == chart.SideBlue
	if n.IsTop() {
		if blue {
			return "parts/top_blue", 34
		}
		return "parts/top_red", 34
	}
	if n.IsJustReflec() {
		// 金色普通音符（Just Reflec）：使用 gm_parts1 官方 goldPuck(10) 裁出的
		// 圆盘贴图（与演示 GoldPuck 同一素材），不要用旧 VO 心形金盘。
		if blue {
			return "parts/justreflec_blue", 36
		}
		return "parts/justreflec_red", 36
	}
	if isTarget {
		if n.IsVo() || n.IsRandom() || n.IsPlain() {
			if blue {
				return "parts/target_blue", 36
			}
			return "parts/target_red", 36
		}
		if blue {
			return "parts/vo_gold_blue", 36
		}
		return "parts/vo_gold_red", 36
	}
	if n.IsVo() || n.IsRandom() || n.IsPlain() {
		if blue {
			return "parts/note_blue", 36
		}
		return "parts/note_red", 36
	}
	if blue {
		return "parts/vo_blue", 36
	}
	return "parts/vo_red", 36
}

// drawRandomRing 画绿色虚线圆环（带内外淡黑描边）。
func (c *canvas) drawRandomRing(cx, cy, radius float32) {
	// border 2px 位于盒内；盒 46 → 半径 23，描边中心半径 22
	c.r.StrokeEllipse(cx, cy, radius+1.5, radius+1.5, rgba(0, 0, 0, 0.32), 1, render.DashSolid)
	c.r.StrokeEllipse(cx, cy, radius-1.5, radius-1.5, rgba(0, 0, 0, 0.32), 1, render.DashSolid)
	c.r.StrokeEllipse(cx, cy, radius, radius, rgba(70, 255, 114, 0.42), 2, render.DashDash)
}

func (c *canvas) drawSimRing(cx, cy, size float32) {
	c.r.DrawImage("parts/ring_gold", rect(cx-size/2, cy-size/2, size, size))
}

// drawSelectionOutline 复刻上游 .note--selected / .long.note--selected：
// outline 2px solid rgba(120,210,255,.95)，outline-offset 1px（直角方框，非圆角），
// 外加 filter: drop-shadow(0 0 6px rgba(90,190,255,.6))，这里用逐层方框环近似高斯辉光。
func (c *canvas) drawSelectionOutline(l, t, rr, b float32) {
	for i := 1; i <= 4; i++ {
		p := float32(i) * 1.5
		a := []float32{0.20, 0.15, 0.10, 0.06}[i-1]
		c.r.FillRoundedRing(render.Rect{L: l - p, T: t - p, R: rr + p, B: b + p}, 0, 0, 1.5, rgba(90, 190, 255, a))
	}
	// 175% DPI 下 Chromium 把 2px outline 栅格成 3 物理像素（≈1.71 CSS），取 1.75 对齐。
	c.r.FillRoundedRing(render.Rect{L: l, T: t, R: rr, B: b}, 0, 0, 1.75, rgba(120, 210, 255, 0.95))
}

// drawSpeedLabel 绘制球速绿字（黑描边 + 绿字，居中于 cx,cy）。
func (a *App) drawSpeedLabel(c *canvas, text string, cx, cy float32) {
	if text == "" {
		return
	}
	st := c.textStyle(10.5, 800, render.Hex(0x55ff7d))
	st.Tabular = true
	st.Align = 1
	st.VAlign = 1
	w := a.measure(text, st) + 12
	const lineH float32 = 10.5
	box := render.Rect{L: cx - w/2, T: cy - lineH/2, R: cx + w/2, B: cy + lineH/2}
	// 2.6px 黑色描边（paint-order: stroke fill）：用 8 向偏移近似描边层
	outline := st
	outline.Color = render.Color{R: 0, G: 0, B: 0, A: 1}
	const r float32 = 1.3
	offs := [][2]float32{{-r, 0}, {r, 0}, {0, -r}, {0, r}, {-r, -r}, {r, -r}, {-r, r}, {r, r}, {-0.65 * r, -r}, {0.65 * r, -r}, {-0.65 * r, r}, {0.65 * r, r}}
	for _, o := range offs {
		rr := render.Rect{L: box.L + o[0], T: box.T + o[1], R: box.R + o[0], B: box.B + o[1]}
		c.r.Text(text, rr, outline)
	}
	c.r.Text(text, box, st)
}

// drawNoteGlyph 画普通音符 / 长按头 / slide 头共用的基础音符（贴图+光环+随机环+速度字+选中）。
func (a *App) drawNoteGlyph(c *canvas, v *noteView, n *chart.MNote, cx, cy float32, size float32) {
	isTarget := !n.IsTop() && v.targets[n.ID]
	asset, sz := noteAsset(n, isTarget)
	if a.editorRefSkin() {
		asset, sz = editorRFNoteAsset(n, isTarget)
	}
	if size > 0 {
		sz = size
	}
	if v.selected[n.ID] {
		half := sz / 2
		if n.IsTop() && !a.editorRefSkin() {
			half = 17
		}
		c.drawSelectionOutline(cx-half-3, cy-half-3, cx+half+3, cy+half+3)
	}
	// v3.68：编辑器悠久皮肤的上排绿球同样补上官方旋转光效 rf/line_top_eff
	// （60 帧一圈、角度 = −(stage_tick % 60)×6°，与演奏 drawDemoRFRings6 同一口径）。
	if a.editorRefSkin() && n.IsTop() && c.r.HasImage("rf/line_top_eff") {
		frame := int64(math.Floor(v.now * 60.0 / 1000.0))
		tick := (frame + 355) % 60
		if tick < 0 {
			tick += 60
		}
		d := sz * 74.0 / 72.0
		c.r.SetAdditive(true)
		c.pushRotate(cx, cy, -float32(tick)*6.0)
		c.r.DrawImage("rf/line_top_eff", rect(-d/2, -d/2, d, d))
		c.resetTransform()
		c.r.SetAdditive(false)
	}
	c.r.DrawImage(asset, rect(cx-sz/2, cy-sz/2, sz, sz))
	if n.IsSim() {
		if a.editorRefSkin() && c.r.HasImage("rf/eff_douji_normal") {
			// 6 代同押金环：官方 eff_douji_normal（102×102u，按音符直径 72 换算 → 62px 基准）。
			d := sz * float32(102.0/72.0)
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity("rf/eff_douji_normal", rect(cx-d/2, cy-d/2, d, d), 0.92)
			c.r.SetAdditive(false)
		} else {
			c.drawSimRing(cx, cy, 62) // inset -13 → 36 + 26
		}
	}
	if v.showRandom && n.IsRandom() {
		if a.editorRefSkin() && c.r.HasImage("rf/eff_loop_32") {
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity("rf/eff_loop_32", rect(cx-24, cy-24, 48, 48), 0.9)
			c.r.SetAdditive(false)
		} else {
			c.drawRandomRing(cx, cy, 22) // 46px 盒 → 半径 23，边框中心 22
		}
	}
	if v.speed != nil {
		a.drawSpeedLabel(c, v.speed[n.ID], cx, cy)
	}
}

func longColors(n *chart.MNote) (stops []render.Stop, inset, outer render.Color) {
	if n.IsTop() {
		return []render.Stop{
			// 顶部不透明度保持与 18% 处接近：尾盖贴图是空心拱环，
			// 若首段过淡，拱环内部会露出底色，看起来像尾巴缺一块贴图。
			{Pos: 0, Color: rgba(150, 235, 90, 0.60)},
			{Pos: 0.18, Color: rgba(110, 215, 50, 0.70)},
			{Pos: 0.55, Color: rgba(150, 240, 100, 0.55)},
			{Pos: 1, Color: rgba(110, 215, 50, 0.76)},
		}, rgba(150, 240, 110, 0.32), rgba(100, 210, 60, 0.55)
	}
	if n.Side == chart.SideBlue {
		return []render.Stop{
			{Pos: 0, Color: rgba(110, 185, 255, 0.60)},
			{Pos: 0.18, Color: rgba(80, 165, 255, 0.66)},
			{Pos: 0.55, Color: rgba(130, 200, 255, 0.52)},
			{Pos: 1, Color: rgba(80, 165, 255, 0.72)},
		}, rgba(120, 190, 255, 0.30), rgba(80, 150, 255, 0.55)
	}
	return []render.Stop{
		{Pos: 0, Color: rgba(255, 110, 155, 0.60)},
		{Pos: 0.18, Color: rgba(255, 92, 142, 0.66)},
		{Pos: 0.55, Color: rgba(255, 128, 170, 0.52)},
		{Pos: 1, Color: rgba(255, 92, 142, 0.72)},
	}, rgba(255, 130, 170, 0.30), rgba(255, 80, 130, 0.55)
}

func (a *App) drawLongNote(c *canvas, v *noteView, n *chart.MNote) {
	cx := v.sxNote(n)
	yHead := v.syTime(n.Time)
	yTail := v.syTime(n.Time + n.GetLongTime())
	h := yHead - yTail
	if h < 14 {
		h = 14
	}
	containerTop := yTail
	sel := v.selected[n.ID]
	if sel {
		c.drawSelectionOutline(cx-18-3, containerTop-3, cx+18+3, containerTop+h+3)
	}

	stops, inset, outerGlow := longColors(n)
	// body：top=-15, bottom=-12，宽 30，圆角 15
	bodyTop := containerTop - 15
	bodyH := h + 27
	body := render.Rect{L: cx - 15, T: bodyTop, R: cx + 15, B: bodyTop + bodyH}
	c.r.FillRoundedRect(render.Rect{L: body.L - 1, T: body.T - 1, R: body.R + 1, B: body.B + 1}, 16, 16, render.Color{R: outerGlow.R, G: outerGlow.G, B: outerGlow.B, A: outerGlow.A * 0.35})
	c.r.FillRoundedGradient(body, 15, 15, cx, bodyTop, cx, bodyTop+bodyH, stops...)
	// inset 高光近似：沿圆角边缘内描边
	c.r.StrokeRoundedRect(render.Rect{L: body.L + 1.5, T: body.T + 1.5, R: body.R - 1.5, B: body.B - 1.5}, 13.5, 13.5, inset, 2.4)

	// head 贴图：36×28，top = 100% - 10px，puck 圆心约在贴图 34% 高度
	headTop := containerTop + h - 10
	headAsset := "parts/red-hold-head"
	if n.IsTop() && n.Side == chart.SideBlue {
		headAsset = "parts/blue-top-hold-head"
	} else if n.IsTop() {
		headAsset = "parts/red-top-hold-head"
	} else if n.Side == chart.SideBlue {
		headAsset = "parts/blue-hold-head"
	}
	c.r.DrawImage(headAsset, rect(cx-18, headTop, 36, 28))
	puckY := headTop + 0.34*28
	if n.IsSim() {
		c.drawSimRing(cx, puckY, 54)
	}
	if v.showRandom && n.IsRandom() {
		c.drawRandomRing(cx, puckY, 21) // 44px 盒 → 半径 22，边框中心 21
	}

	// cap 尾盖：36×18，top = -18（底边对齐尾巴时间点）
	capAsset := "parts/hold_cap_red"
	if n.IsTop() && n.Side == chart.SideBlue {
		capAsset = "parts/blue-top-hold-tail"
	} else if n.IsTop() {
		capAsset = "parts/red-top-hold-tail"
	} else if n.Side == chart.SideBlue {
		capAsset = "parts/hold_cap_blue"
	}
	c.r.DrawImage(capAsset, rect(cx-18, containerTop-18, 36, 18))

	if v.speed != nil {
		a.drawSpeedLabel(c, v.speed[n.ID], cx, containerTop+h+4)
	}
}

// drawEditorRFLongNote 在编辑器画布用 6 代官方素材绘制长按（悠久皮肤，v3.31 单打口径）：
// 光带 long_body_*（加法）、头 obj_normal_*/obj_top_*（完整圆徽章，DLL 0x10155f10 mismatch 分支，
// 加法 (3,3)）、尾帽 long_tail_* + long_tail_bg_*（加法 (3,3)）。
func (a *App) drawEditorRFLongNote(c *canvas, v *noteView, n *chart.MNote) bool {
	if c == nil || c.r == nil || !c.r.HasImage("rf/long_body_top") {
		return false
	}
	col := "red"
	if n.Side == chart.SideBlue {
		col = "blue"
	}
	bodyAsset := "rf/long_body_" + col
	// v3.32：与演示一致按 DLL mismatch 规则：红（匹配）→ long_head_* + bg；蓝（不匹配）→ obj_* 全圆徽章。
	headAsset := "rf/long_head_" + col
	headBgAsset := "rf/long_head_bg_" + col
	tailAsset := "rf/long_tail_" + col
	tailBgAsset := "rf/long_tail_bg_" + col
	if n.Side == chart.SideBlue {
		headAsset = "rf/obj_normal_blue"
		headBgAsset = ""
	}
	if n.IsTop() {
		bodyAsset = "rf/long_body_top"
		tailAsset = "rf/long_tail_top"
		tailBgAsset = "rf/long_tail_bg_top"
		if n.Side == chart.SideBlue {
			headAsset = "rf/obj_top_blue"
			headBgAsset = ""
		} else {
			headAsset = "rf/long_head_top_red"
			headBgAsset = "rf/long_head_bg_top"
		}
	}
	cx := v.sxNote(n)
	yHead := v.syTime(n.Time)
	yTail := v.syTime(n.Time + n.GetLongTime())
	if yTail > yHead {
		yTail = yHead
	}
	const headSz float32 = 36
	const bodyW float32 = 46 // 36 * 92/72：与 demo 的 demoRFLongWUX/demoRFNoteSizeUX 一致
	if v.selected[n.ID] {
		c.drawSelectionOutline(cx-bodyW/2-3, yTail-headSz/2-3, cx+bodyW/2+3, yHead+headSz/2+3)
	}
	if h := yHead - yTail; h > 1 && c.r.HasImage(bodyAsset) {
		c.r.SetAdditive(true)
		c.r.DrawImage(bodyAsset, rect(cx-bodyW/2, yTail, bodyW, h))
		c.r.SetAdditive(false)
	}
	c.r.SetAdditive(true)
	if c.r.HasImage(tailBgAsset) {
		c.r.DrawImage(tailBgAsset, rect(cx-headSz/2, yTail-headSz/2, headSz, headSz))
	}
	if c.r.HasImage(tailAsset) {
		c.r.DrawImage(tailAsset, rect(cx-headSz/2, yTail-headSz/2, headSz, headSz))
	}
	if headBgAsset != "" && c.r.HasImage(headBgAsset) {
		c.r.DrawImage(headBgAsset, rect(cx-headSz/2, yHead-headSz/2, headSz, headSz))
	}
	if c.r.HasImage(headAsset) {
		c.r.DrawImage(headAsset, rect(cx-headSz/2, yHead-headSz/2, headSz, headSz))
	}
	c.r.SetAdditive(false)
	if n.IsSim() {
		if c.r.HasImage("rf/eff_douji_normal") {
			d := headSz * float32(102.0/72.0)
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity("rf/eff_douji_normal", rect(cx-d/2, yHead-d/2, d, d), 0.92)
			c.r.SetAdditive(false)
		} else {
			c.drawSimRing(cx, yHead, 54)
		}
	}
	if v.showRandom && n.IsRandom() {
		if c.r.HasImage("rf/eff_loop_32") {
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity("rf/eff_loop_32", rect(cx-23, yHead-23, 46, 46), 0.9)
			c.r.SetAdditive(false)
		} else {
			c.drawRandomRing(cx, yHead, 21)
		}
	}
	if v.speed != nil {
		a.drawSpeedLabel(c, v.speed[n.ID], cx, yHead+20)
	}
	return true
}

// drawEditorRFSlideNote 在编辑器画布用 6 代素材绘制 slide（悠久皮肤）：
// 光带 = long_body_top（官方黄绿长按带，加法），节点 = obj_gold_*，头 = drawNoteGlyph，
// 尾 = long_tail_top（按末段切线旋转）。
func (a *App) drawEditorRFSlideNote(c *canvas, v *noteView, n *chart.MNote, nodes []chart.SlidePoint) bool {
	if c == nil || c.r == nil || len(nodes) < 2 || !c.r.HasImage("rf/long_body_top") {
		return false
	}
	col := "red"
	if n.Side == chart.SideBlue {
		col = "blue"
	}
	pts := make([]pt, len(nodes))
	for i, p := range nodes {
		pts[i] = pt{x: v.sxLane(n.Side, p.Lane, false), y: v.syTime(p.Time)}
	}
	const bodyW float32 = 32
	// 1) 光带（逐段）
	c.r.SetAdditive(true)
	for i := 0; i+1 < len(pts); i++ {
		ax, ay := pts[i].x, pts[i].y
		bx, by := pts[i+1].x, pts[i+1].y
		dx, dy := float64(bx-ax), float64(by-ay)
		length := float32(math.Hypot(dx, dy))
		if length < 1 {
			continue
		}
		deg := float32(math.Atan2(-dx, dy) * 180 / math.Pi)
		c.pushRotate((ax+bx)/2, (ay+by)/2, deg)
		c.r.DrawImage("rf/long_body_top", rect(-bodyW/2, -length/2, bodyW, length))
		c.resetTransform()
	}
	c.r.SetAdditive(false)
	// 2) 节点圆盘（官方金盘）
	if c.r.HasImage("rf/obj_gold_" + col) {
		for i := 0; i+1 < len(pts); i++ {
			c.r.DrawImage("rf/obj_gold_"+col, rect(pts[i].x-18, pts[i].y-18, 36, 36))
		}
	}
	// 3) 头（按普通音符口径）
	a.drawNoteGlyph(c, v, n, pts[0].x, pts[0].y, 0)
	// 4) 尾帽：long_tail_top + long_tail_bg_top 沿末段切线摆放（加法混合，与 DLL 0x1015c560 一致）
	if c.r.HasImage("rf/long_tail_bg_top") || c.r.HasImage("rf/long_tail_top") {
		aLast, bLast := pts[len(pts)-2], pts[len(pts)-1]
		dx, dy := bLast.x-aLast.x, bLast.y-aLast.y
		bang := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
		c.r.SetAdditive(true)
		c.pushRotate(bLast.x, bLast.y, bang+90)
		if c.r.HasImage("rf/long_tail_bg_top") {
			c.r.DrawImage("rf/long_tail_bg_top", rect(-18, -18, 36, 36))
		}
		if c.r.HasImage("rf/long_tail_top") {
			c.r.DrawImage("rf/long_tail_top", rect(-18, -18, 36, 36))
		}
		c.resetTransform()
		c.r.SetAdditive(false)
	}
	return true
}

// slideNodesFor 返回 slide 的节点（仅当有 >=2 个节点时，否则不按 slide 绘制）。
func slideNodesFor(n *chart.MNote) []chart.SlidePoint {
	if len(n.SlidePath) >= 2 {
		return n.SlidePath
	}
	if n.SlideTo != nil {
		return []chart.SlidePoint{{Lane: n.Lane, Time: n.Time}, {Lane: n.SlideTo.Lane, Time: n.SlideTo.Time}}
	}
	return nil
}

const slideBeamStops = 4

func slideBeamGradient(alphaMul float32) []render.Stop {
	return []render.Stop{
		{Pos: 0, Color: rgba(255, 196, 81, 0.08*alphaMul)},
		{Pos: 0.10, Color: rgba(255, 200, 90, 0.34*alphaMul)},
		{Pos: 0.55, Color: rgba(255, 216, 130, 0.50*alphaMul)},
		{Pos: 1, Color: rgba(255, 196, 81, 0.38*alphaMul)},
	}
}

// drawSlideBeam 画一段金色光带：从 A 到 B（屏幕坐标），两端各延伸 R=15。
func (c *canvas) drawSlideBeam(ax, ay, bx, by, alphaMul float32) {
	dx, dy := bx-ax, by-ay
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 1 {
		length = 1
	}
	ux, uy := dx/length, dy/length
	const R float32 = 15
	width := length + R*2
	angle := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
	anchorX := ax - ux*R
	anchorY := ay - uy*R
	c.pushRotate(anchorX, anchorY, angle)
	if alphaMul >= 0.999 {
		// 外发光 + 内高光近似盒阴影
		c.r.StrokeRoundedRect(render.Rect{L: -1, T: -16, R: width + 1, B: 16}, 16, 16, rgba(255, 196, 81, 0.16), 2)
	}
	rr := render.Rect{L: 0, T: -15, R: width, B: 15}
	c.r.FillRoundedGradient(rr, 15, 15, 0, 0, width, 0, slideBeamGradient(alphaMul)...)
	if alphaMul >= 0.999 {
		c.r.StrokeRoundedRect(render.Rect{L: 1.2, T: -13.8, R: width - 1.2, B: 13.8}, 13.8, 13.8, rgba(255, 225, 160, 0.16), 2)
	}
	c.resetTransform()
}

func (a *App) drawSlideNote(c *canvas, v *noteView, n *chart.MNote, nodes []chart.SlidePoint) {
	// v3.29：悠久皮肤使用 6 代素材绘制 slide；经典皮肤保持下方 5 代金色矢量光带/parts 贴图。
	if a.editorRefSkin() && a.drawEditorRFSlideNote(c, v, n, nodes) {
		return
	}
	// 节点坐标（屏幕绝对）
	pts := make([]pt, len(nodes))
	for i, p := range nodes {
		pts[i] = pt{x: v.sxLane(n.Side, p.Lane, false), y: v.syTime(p.Time)}
	}
	// 1. 光带
	for i := 0; i+1 < len(pts); i++ {
		c.drawSlideBeam(pts[i].x, pts[i].y, pts[i+1].x, pts[i+1].y, 1)
	}
	// 2. 拐点箭头（不含最后一个节点）
	dirOf := func(i int) string {
		for k := i; k < len(pts)-1; k++ {
			dx := pts[k+1].x - pts[k].x
			if math.Abs(float64(dx)) > 0.5 {
				if dx > 0 {
					return "right"
				}
				return "left"
			}
		}
		for k := i - 1; k >= 0; k-- {
			dx := pts[k+1].x - pts[k].x
			if math.Abs(float64(dx)) > 0.5 {
				if dx > 0 {
					return "right"
				}
				return "left"
			}
		}
		return "right"
	}
	for i := 0; i+1 < len(pts); i++ {
		dir := dirOf(i)
		asset := "parts/slide_" + dir + "_red"
		if n.Side == chart.SideBlue {
			asset = "parts/slide_" + dir + "_blue"
		}
		c.r.DrawImage(asset, rect(pts[i].x-18, pts[i].y-18, 36, 36))
	}
	// 3. 头（与普通音符一致，挂在 n.time/n.lane）
	headX, headY := v.sxNote(n), v.syTime(n.Time)
	a.drawNoteGlyph(c, v, n, headX, headY, 0)
	// 4. 尾帽：沿末段外推 9px，旋转 bang+90
	aLast, bLast := pts[len(pts)-2], pts[len(pts)-1]
	dx, dy := bLast.x-aLast.x, bLast.y-aLast.y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 1 {
		length = 1
	}
	ux, uy := dx/length, dy/length
	bang := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
	capCenterX := bLast.x + ux*9
	capCenterY := bLast.y + uy*9
	asset := "parts/arc_red"
	if n.Side == chart.SideBlue {
		asset = "parts/arc_blue"
	}
	c.pushRotate(capCenterX, capCenterY, bang+90)
	c.r.DrawImage(asset, rect(-18, -9, 36, 18))
	c.resetTransform()
}

// drawEditorBigBang 在编辑器画布用官方横条素材绘制 RBFF v20 BigBang（36px 基准高，大 180×36 / 小 120×36）。
// 位置口径与演示模式一致：pos 0/6 为大胶囊且中心落在 180/640 处，1/3/5 为小胶囊居中于对应主轨。
func (a *App) drawEditorBigBang(c *canvas, v *noteView, n *chart.MNote) {
	cx, cy := v.sxNote(n), v.syTime(n.Time)
	pos := int(math.Round(n.Lane))
	big := pos == 0 || pos == 6
	w := float32(120)
	if big {
		w = 180
	}
	const h float32 = 36
	if big {
		sideLeft := v.g.fieldL
		if n.Side == chart.SideBlue {
			sideLeft += v.g.fieldW / 2
		}
		sideW := v.g.fieldW / 2
		if pos == 0 {
			cx = sideLeft + sideW*(180.0/640.0)
		} else {
			cx = sideLeft + sideW*(1.0-180.0/640.0)
		}
	}
	if v.selected[n.ID] {
		c.drawSelectionOutline(cx-w/2-3, cy-h/2-3, cx+w/2+3, cy+h/2+3)
	}
	col := "red"
	if n.Side == chart.SideBlue {
		col = "blue"
	}
	name := "rf/obj_bigbang_small_" + col
	if big {
		name = "rf/obj_bigbang_big_" + col
	}
	if c.r.HasImage(name) {
		c.r.DrawImage(name, rect(cx-w/2, cy-h/2, w, h))
		return
	}
	r, g, b := demoRGB(n.Side, false)
	c.roundBox(cx-w/2, cy-h/2, w, h, h/2, rgba(r, g, b, 0.86))
	c.roundBoxBorder(cx-w/2, cy-h/2, w, h, h/2, render.Color{}, rgba(255, 255, 255, 0.75), 2.2)
	c.text("REFLEC BEAT", render.Rect{L: cx - w/2, T: cy - h*0.42, R: cx + w/2, B: cy + h*0.42}, render.TextStyle{
		Size: h * 0.30, Color: rgba(255, 255, 255, 0.94), Align: 1, VAlign: 1, Weight: 700,
	})
}

// drawEditorSwitch 在编辑器画布绘制 RBFF v20 Switch（v3.68 按悠久官方 switch.rs 对齐）：
//   - 机身从头部（n.Time）向尾部按 SwitchPath 检查点分段，段 0 靠头部 = ON 黄，段 1 = OFF 紫，交替；
//   - 检查点边界：偶数索引 OFF（swich_off_00 + swich_off_01 X 覆盖层 + swich_eff_off），奇数索引 ON（swich_on）；
//   - 检查点数量为奇数时最后一点画尾帽（long_tail_bg_switch + long_tail_switch）；
//   - 头部圆钮为 OFF（含 X 覆盖层）。
func (a *App) drawEditorSwitch(c *canvas, v *noteView, n *chart.MNote) {
	cx, headY := v.sxNote(n), v.syTime(n.Time)
	if v.selected[n.ID] {
		c.drawSelectionOutline(cx-18-3, headY-18-3, cx+18+3, headY+18+3)
	}
	const headSz float32 = 36
	// v3.27 6 代 swich_long_body_* 94×314（uv 92×312，内部黄/紫光条 74 宽）：画布宽按 92/72 放大到
	// 可视光条与 36px 圆钮同宽；新素材为黑底不透明 RGB → 加法混合去掉黑底。
	const bodyW float32 = headSz * 92.0 / 72.0
	cps := make([]chart.SwitchPoint, len(n.SwitchPath))
	copy(cps, n.SwitchPath)
	sort.SliceStable(cps, func(i, j int) bool { return cps[i].Time < cps[j].Time })
	type swPt struct{ y float32 }
	pts := []swPt{{y: headY}}
	for _, cp := range cps {
		y := v.syTime(cp.Time)
		if y > headY {
			y = headY
		}
		pts = append(pts, swPt{y: y})
	}
	if len(pts) == 1 {
		if dur := n.GetLongTime(); dur > 0 {
			y := v.syTime(n.Time + dur)
			if y > headY {
				y = headY
			}
			pts = append(pts, swPt{y: y})
		}
	}
	drawSeg := func(i int) {
		if i+1 >= len(pts) {
			return
		}
		y0, y1 := pts[i].y, pts[i+1].y
		if y0 < y1 {
			y0, y1 = y1, y0
		}
		h := y0 - y1
		if h < 1 {
			return
		}
		on := i%2 == 0
		body := "rf/swich_long_body_off"
		if on {
			body = "rf/swich_long_body_on"
		}
		if c.r.HasImage(body) {
			c.r.SetAdditive(true)
			c.r.DrawImage(body, rect(cx-bodyW/2, y1, bodyW, h))
			c.r.SetAdditive(false)
			return
		}
		col := rgba(158, 107, 245, 0.9)
		if on {
			col = rgba(255, 205, 70, 0.92)
		}
		c.roundBox(cx-bodyW/2, y1, bodyW, h, bodyW*0.35, col)
	}
	for i := 0; i+1 < len(pts); i++ {
		drawSeg(i)
	}
	drawMarker := func(y float32, on bool) {
		sz := headSz
		rc := rect(cx-sz/2, y-sz/2, sz, sz)
		base := "rf/swich_off_00"
		if on {
			base = "rf/swich_on"
		}
		if c.r.HasImage(base) {
			c.r.DrawImage(base, rc)
			if !on {
				if c.r.HasImage("rf/swich_eff_off") {
					c.r.SetAdditive(true)
					c.r.DrawImageOpacity("rf/swich_eff_off", rc, 0.95)
					c.r.SetAdditive(false)
				}
				if c.r.HasImage("rf/swich_off_01") {
					c.r.DrawImage("rf/swich_off_01", rc)
				}
			}
			return
		}
		col := rgba(158, 107, 245, 0.92)
		if on {
			col = rgba(255, 214, 77, 0.95)
		}
		c.circle(cx, y, sz*0.44, col)
		c.circle(cx, y, sz*0.30, rgba(255, 255, 255, 0.25))
	}
	drawTail := func(y float32) {
		sz := headSz
		rc := rect(cx-sz/2, y-sz/2, sz, sz)
		if c.r.HasImage("rf/long_tail_bg_switch") {
			c.r.DrawImage("rf/long_tail_bg_switch", rc)
		}
		if c.r.HasImage("rf/long_tail_switch") {
			c.r.DrawImage("rf/long_tail_switch", rc)
		}
	}
	m := len(pts) - 1
	limit := m
	if m%2 == 1 {
		drawTail(pts[m].y)
		limit = m - 1
	}
	for k := 0; k < limit; k++ {
		drawMarker(pts[k+1].y, k%2 == 1)
	}
	// 头部（OFF 圆钮 + X 覆盖层 + 紫环）
	drawMarker(headY, false)
}

func (a *App) drawNotes(c *canvas, v *noteView) {
	clip := c.snapRect(v.g.fieldL, v.g.bodyT, v.g.fieldW, v.g.bodyHState)
	c.r.PushClip(clip)
	rng := v.visibleRange()
	for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
		for i := range v.notes {
			n := &v.notes[i]
			if n.Side != side || !chart.NoteVisible(n, rng) {
				continue
			}
			if n.Kind == chart.KindBigBang {
				a.drawEditorBigBang(c, v, n)
				continue
			}
			if n.Kind == chart.KindSwitch {
				a.drawEditorSwitch(c, v, n)
				continue
			}
			if n.Kind == chart.KindLong {
				if a.editorRefSkin() && a.drawEditorRFLongNote(c, v, n) {
					continue
				}
				a.drawLongNote(c, v, n)
				continue
			}
			if n.Kind == chart.KindSlide {
				if nodes := slideNodesFor(n); len(nodes) >= 2 {
					a.drawSlideNote(c, v, n, nodes)
					continue
				}
			}
			cx, cy := v.sxNote(n), v.syTime(n.Time)
			a.drawNoteGlyph(c, v, n, cx, cy, 0)
		}
	}
	c.r.PopClip()
}

// ── 反射连线 ────────────────────────────────────────────────────────────

func quadCtrl(ax, ay, bx, by float32) (float32, float32) {
	cx := (ax + bx) / 2
	cy := (ay+by)/2 - float32(math.Min(46, math.Abs(float64(ax-bx))*0.12+18))
	return cx, cy
}

func segDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = ((px-ax)*dx + (py-ay)*dy) / l2
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	return math.Hypot(px-(ax+dx*t), py-(ay+dy*t))
}

// linkPoint 返回音符在 field 内的滚动后坐标（屏幕绝对 + 静态 y 用于命中）。
func (v *noteView) linkPoint(id string) (x, yScreen, yStatic float32) {
	n := v.byID[id]
	if n == nil {
		return v.g.fieldL, v.g.fieldT, 0
	}
	x = v.sxNote(n)
	yScreen = v.syTime(n.Time)
	yStatic = v.yTime(n.Time) - float32(v.now*v.px)
	return
}

func (a *App) drawArrowHead(c *canvas, ex, ey, tx, ty, size float32, col render.Color) {
	l := float32(math.Hypot(float64(tx), float64(ty)))
	if l < 1e-4 {
		return
	}
	ux, uy := tx/l, ty/l
	// SVG marker：viewBox 10×10, refX=9 refY=5, 宽高 5×strokeWidth
	s := 0.5 * size
	c.pushRotate(ex, ey, float32(math.Atan2(float64(uy), float64(ux))*180/math.Pi))
	p := c.r.NewPath()
	p.MoveTo(-9*s, -5*s)
	p.LineTo(1*s, 0)
	p.LineTo(-9*s, 5*s)
	p.ClosePath()
	p.Fill(col)
	c.resetTransform()
}

func (a *App) drawLinks(c *canvas, v *noteView) {
	if a.State.Tool != ToolReflect {
		return
	}
	hover := make(map[string]bool, len(a.hoverLinks))
	for _, k := range a.hoverLinks {
		hover[k] = true
	}
	gold := rgba(255, 196, 81, 0.38)
	goldSolid := render.Hex(0xffc451)
	arrowCol := render.Hex(0xffc451)
	// preview
	if a.pendingSrc != "" && a.hasPending {
		ax, ay, _ := v.linkPoint(a.pendingSrc)
		bx := v.g.fieldL + a.pendingPos.x
		by := v.g.fieldT + a.pendingPos.y + float32(v.now*v.px)
		cx, cy := quadCtrl(ax, ay, bx, by)
		p := c.r.NewPath()
		p.MoveTo(ax, ay)
		p.QuadTo(cx, cy, bx, by)
		p.StrokeDashed(render.Hex(0xffd27a), 1.4, render.CapFlat, render.JoinRound, []float32{3, 4})
		a.drawArrowHead(c, bx, by, bx-cx, by-cy, 1.4, arrowCol)
	}
	for _, l := range a.State.Links {
		na, nb := v.byID[l.From], v.byID[l.To]
		if na == nil || nb == nil {
			continue
		}
		ax, ay, _ := v.linkPoint(l.From)
		bx, by, _ := v.linkPoint(l.To)
		cx, cy := quadCtrl(ax, ay, bx, by)
		key := l.From + "-" + l.To
		p := c.r.NewPath()
		p.MoveTo(ax, ay)
		p.QuadTo(cx, cy, bx, by)
		if hover[key] {
			p.Stroke(goldSolid, 1.6, render.CapFlat, render.JoinRound, render.DashSolid)
			a.drawArrowHead(c, bx, by, bx-cx, by-cy, 1.6, arrowCol)
		} else {
			p.StrokeDashed(gold, 1, render.CapFlat, render.JoinRound, []float32{4, 6})
			a.drawArrowHead(c, bx, by, bx-cx, by-cy, 1, arrowCol)
		}
	}
}

// ── Slide 创建预览 / 框选矩形 / 悬停提示 ─────────────────────────────────

func (a *App) drawSlidePreview(c *canvas, v *noteView) {
	if a.State.Tool != ToolSlide || a.slideStart == nil || !a.hasSlidePos {
		return
	}
	n := v.byID[a.slideStart.id]
	if n == nil {
		return
	}
	path := chart.SlideNodes(n)
	last := path[len(path)-1]
	x1 := v.sxLane(n.Side, last.Lane, false)
	y1 := v.syTime(last.Time)
	x2 := v.g.fieldL + a.slidePos.x
	y2 := v.g.fieldT + a.slidePos.y + float32(v.now*v.px)
	if math.Hypot(float64(x2-x1), float64(y2-y1)) < 1 {
		return
	}
	c.drawSlideBeam(x1, y1, x2, y2, 0.55)
}

func (a *App) drawBand(c *canvas, g stageGeom) {
	d := a.drag
	if d == nil {
		return
	}
	l := float32(math.Min(float64(d.x1), float64(d.x2))) + g.fieldL
	t := float32(math.Min(float64(d.y1), float64(d.y2))) + g.fieldT
	w := float32(math.Abs(float64(d.x2 - d.x1)))
	h := float32(math.Abs(float64(d.y2 - d.y1)))
	border := rgba(140, 230, 90, 0.85)
	fill := rgba(140, 230, 90, 0.12)
	if d.mode == "select" {
		border = rgba(120, 180, 255, 0.90)
		fill = rgba(70, 130, 240, 0.14)
	}
	c.roundBoxBorder(l, t, w, h, 4, fill, border, 1)
}

func (a *App) drawHoverTip(c *canvas, g stageGeom) {
	if a.hoverTip == "" {
		return
	}
	st := c.monoStyle(11, 400, render.Hex(0xcfe6ff))
	tw := a.measure(a.hoverTip, st)
	lineH := float32(14.6)
	padX, padY := float32(7), float32(3)
	boxW := tw + 2*padX + 2
	boxH := lineH + 2*padY + 2
	x := g.fieldL + a.hoverTipX + 14
	y := g.fieldT + a.hoverTipY + 16
	c.roundBoxBorder(x, y, boxW, boxH, 6, rgba(10, 16, 24, 0.92), rgba(120, 200, 255, 0.35), 1)
	st.VAlign = 1
	c.textLeft(a.hoverTip, x+1+padX, y+1+padY, lineH, st)
}

func noteTipText(n *chart.MNote) string {
	side := "1P"
	if n.Side == chart.SideBlue {
		side = "2P"
	}
	lane := strconv.FormatFloat(n.Lane+1, 'f', -1, 64)
	s := side + " 轨道 " + lane + " · " + formatTime(n.Time)
	if n.Kind == chart.KindLong {
		s += " · 长按 " + strconv.FormatInt(int64(math.Round(n.GetLongTime())), 10) + "ms"
	}
	if n.Kind == chart.KindSlide {
		s += " · slide"
	}
	if n.Kind == chart.KindBigBang {
		s += " · BigBang（大胶囊）"
		if int(math.Round(n.Lane)) != 0 && int(math.Round(n.Lane)) != 6 {
			s = strings.TrimSuffix(s, "（大胶囊）") + "（小胶囊）"
		}
	}
	if n.Kind == chart.KindSwitch {
		s += " · Switch 检查点×" + strconv.Itoa(len(n.SwitchPath))
	}
	if n.IsTop() {
		s += " · 上排"
	}
	if n.IsRandom() {
		s += " · 随机"
	}
	return s
}
