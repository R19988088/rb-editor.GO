package ui

import (
	"math"
	"strconv"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

type pt struct{ x, y float32 }

type slideStartState struct {
	id      string
	lane    int
	created bool
}

type dragBox struct {
	mode     string // "chain" | "select"
	side     chart.Side
	kind     string // "main" | "top"
	x1, y1   float32
	x2, y2   float32
	startID  string
	additive bool
}

type holdRef struct {
	id        string
	startTime float64
}

type bpmDragState struct {
	index  int
	startY float32
	moved  bool
}

type speedDragState struct {
	id        string
	startX    float32
	startY    float32
	baseNum   float64
	den       float64
	bpm       float64
	lastSteps float64
}

// fieldLocal 把客户区 CSS 坐标换算为 field 设计坐标（field 等比缩放 fs 时 x/y 同时反向缩放）。
func fieldLocal(g stageGeom, x, y float32) (float32, float32) {
	fs := g.fs
	if fs <= 0 {
		fs = 1
	}
	return (x - g.fieldL) / fs, (y - g.fieldT) / fs
}

func (a *App) geom() stageGeom {
	c := newCanvas(a, a.r)
	return a.stageLayout(c)
}

func (a *App) yToTime(g stageGeom, yField float32) float64 {
	return a.State.Now + (float64(g.judgeY)-float64(yField))/a.pxPerMs()
}

func (a *App) snapTime(t float64) float64 {
	q := float64(a.State.Quant)
	if q <= 0 {
		q = 16
	}
	return chart.SnapTime(a.State.BPMEvents, t, q)
}

func (a *App) snapStepMs() float64 {
	q := float64(a.State.Quant)
	if q <= 0 {
		q = 16
	}
	return chart.SnapStepMs(a.State.BPMEvents, a.State.Now, q)
}

func (a *App) flyTime() float64 {
	if a.State.FlyTime > 0 {
		return a.State.FlyTime
	}
	return 2400
}

// ── 命中测试（坐标均为 field 本地 CSS 像素）────────────────────────────────

type laneHit struct {
	side chart.Side
	kind string
	lane int
}

func (a *App) laneAt(x float32) *laneHit {
	layout := a.laneLayout()
	for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
		x0 := float32(chart.SideX(side))
		if x < x0 || x >= x0+float32(chart.SIDEW) {
			continue
		}
		cx := x0
		for _, cell := range chart.LaneCells(side, layout) {
			w := float32(chart.LaneCellWidth(cell))
			if x >= cx && x < cx+w {
				if cell.K == "gap" {
					return nil
				}
				kind := "main"
				if cell.K == "top" {
					kind = "top"
				}
				return &laneHit{side: side, kind: kind, lane: cell.I}
			}
			cx += w
		}
	}
	return nil
}

// noteAt 返回鼠标下的 [data-id] 元素对应的音符（后画的在上）。
func (a *App) noteAt(v *noteView, mx, my float32) (string, *chart.MNote) {
	for i := len(v.notes) - 1; i >= 0; i-- {
		n := &v.notes[i]
		cx := v.xNote(n)
		cy := v.yTime(n.Time)
		if n.Kind == chart.KindLong {
			yTail := v.yTime(n.Time + n.GetLongTime())
			h := cy - yTail
			if h < 14 {
				h = 14
			}
			if mx >= cx-18 && mx <= cx+18 && my >= yTail && my <= yTail+h {
				return n.ID, n
			}
			continue
		}
		if n.Kind == chart.KindSlide {
			if nodes := slideNodesFor(n); len(nodes) >= 2 {
				half := float32(18)
				if n.IsTop() {
					half = 17
				}
				if mx >= cx-half && mx <= cx+half && my >= cy-half && my <= cy+half {
					return n.ID, n
				}
				continue
			}
		}
		half := float32(18)
		if n.IsTop() {
			half = 17
		}
		if mx >= cx-half && mx <= cx+half && my >= cy-half && my <= cy+half {
			return n.ID, n
		}
	}
	return "", nil
}

// slideNodeAt 找到带 [data-slide-id] 的节点（头/拐点/尾帽）。
func (a *App) slideNodeAt(v *noteView, mx, my float32) (string, int, bool) {
	for i := len(v.notes) - 1; i >= 0; i-- {
		n := &v.notes[i]
		if n.Kind != chart.KindSlide {
			continue
		}
		nodes := slideNodesFor(n)
		if len(nodes) < 2 {
			continue
		}
		pts := make([]pt, len(nodes))
		for k, p := range nodes {
			pts[k] = pt{x: v.xLane(n.Side, p.Lane, false), y: v.yTime(p.Time)}
		}
		// 尾帽（最后绘制，最上层）
		aLast, bLast := pts[len(pts)-2], pts[len(pts)-1]
		dx, dy := bLast.x-aLast.x, bLast.y-aLast.y
		l := float32(math.Hypot(float64(dx), float64(dy)))
		if l < 1 {
			l = 1
		}
		ux, uy := dx/l, dy/l
		capX, capY := bLast.x+ux*9, bLast.y+uy*9
		deg := float32(math.Atan2(float64(dy), float64(dx))*180/math.Pi) + 90
		if inRotatedBox(mx-capX, my-capY, deg, 18, 9) {
			return n.ID, len(nodes) - 1, true
		}
		// 头（index 0）
		hx, hy := v.xNote(n), v.yTime(n.Time)
		half := float32(18)
		if mx >= hx-half && mx <= hx+half && my >= hy-half && my <= hy+half {
			return n.ID, 0, true
		}
		// 拐点（倒序）
		for k := len(pts) - 2; k >= 0; k-- {
			if mx >= pts[k].x-18 && mx <= pts[k].x+18 && my >= pts[k].y-18 && my <= pts[k].y+18 {
				return n.ID, k, true
			}
		}
	}
	return "", 0, false
}

func inRotatedBox(lx, ly, deg, hw, hh float32) bool {
	rad := -float64(deg) * math.Pi / 180
	cs, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
	rx := lx*cs - ly*sn
	ry := lx*sn + ly*cs
	return rx >= -hw && rx <= hw && ry >= -hh && ry <= hh
}

// linkUnder 返回鼠标附近（<8px）的反射连线 key（"from-to"）。
func (a *App) linkUnder(v *noteView, mx, my float32) string {
	best := ""
	bestD := 8.0
	px := v.px
	now := v.now
	g := v.g
	staticY := float64(my) - now*px
	_ = staticY
	for _, l := range a.State.Links {
		na, nb := v.byID[l.From], v.byID[l.To]
		if na == nil || nb == nil {
			continue
		}
		ax := float64(v.xNote(na))
		ay := float64(g.judgeY) - na.Time*px
		bx := float64(v.xNote(nb))
		by := float64(g.judgeY) - nb.Time*px
		cx := (ax + bx) / 2
		cy := (ay+by)/2 - math.Min(46, math.Abs(ax-bx)*0.12+18)
		prevX, prevY := ax, ay
		const N = 28
		for i := 1; i <= N; i++ {
			t := float64(i) / N
			it := 1 - t
			// 二次贝塞尔（控制点 cx,cy）
			x := it*it*ax + 2*it*t*cx + t*t*bx
			y := it*it*ay + 2*it*t*cy + t*t*by
			d := segDist(float64(mx), staticY, prevX, prevY, x, y)
			if d < bestD {
				bestD = d
				best = l.From + "-" + l.To
			}
			prevX, prevY = x, y
		}
	}
	return best
}

// ── 鼠标事件 ────────────────────────────────────────────────────────────

func (a *App) MouseDown(x, y float32, button int, mods uint32) {
	if a.r == nil {
		return
	}
	a.uiTip = ""
	// 游戏演示模式：只响应顶栏按钮 / 结束卡片按钮
	if a.demo != nil && a.demo.active {
		if button == 0 {
			a.demoMouseDown(x, y)
			if a.demo != nil && a.demo.active {
				a.demoPointerDown(0, x, y)
			}
		}
		return
	}
	// v3.64：选曲画面单独接管全部鼠标事件
	if a.selectUI != nil && a.selectUI.active {
		if button == 0 {
			a.selectMouseDownWin(x, y)
		}
		return
	}
	if a.prompt != nil {
		a.promptMouseDown(x, y)
		return
	}
	if a.modal != nil {
		a.modalMouseDown(x, y, mods)
		return
	}
	// 右侧栏输入框失焦提交（点其它任何地方先提交）
	if a.rpFocus >= 0 {
		cc := newCanvas(a, a.r)
		if !(x >= cc.w-rbW && y >= menuBarH && x < cc.w && y < cc.h) {
			a.rpCommitFocus()
		}
	}
	// 分音下拉：点菜单项选中，点其它任何地方关闭后继续正常处理
	if a.speedDenOpen {
		for _, it := range a.denItems {
			if inRect(x, y, it.r.L, it.r.T, it.r.W(), it.r.H()) {
				den := float64(it.den)
				a.patchPlace(chart.PlacementPatch{Den: &den})
				a.speedDenOpen = false
				return
			}
		}
		a.speedDenOpen = false
	}
	// 分子输入框失焦即结束编辑（输入即写回，无需提交）
	if a.speedEdit && !inRect(x, y, a.speedInRect.L-2, a.speedInRect.T-2, a.speedInRect.W()+4, a.speedInRect.H()+4) {
		a.speedEdit = false
	}
	if button == 1 {
		a.menuOpen = -1
		a.contextMenu(x, y)
		return
	}
	if button != 0 {
		return
	}
	// 编辑器右下角「选曲」与「游戏演示」悬浮按钮（优先于右侧栏/舞台的点击判定）
	if a.selectButtonHit(x, y) {
		a.openSelectEntry()
		return
	}
	if a.demoButtonHit(x, y) {
		a.enterDemo()
		return
	}
	if a.menuMouseDown(x, y) {
		return
	}
	// 右侧信息栏（在左侧工具栏之前判断；栏内点击一律由它消费）
	if a.rpMouseDown(x, y, mods) {
		return
	}
	if x >= 0 && x < tbW && y >= menuBarH {
		a.toolbarClick(x, y)
		return
	}
	// 点到工具栏/谱面其它地方：拍号输入框失焦
	if a.meterFocus != 0 {
		a.meterBlur()
	}
	g := a.geom()
	if a.transportMouseDown(x, y, mods) {
		return
	}
	mx, my := fieldLocal(g, x, y)
	if mx < 0 || mx >= g.fieldW || my < 0 || my >= g.fieldH {
		return
	}
	a.fieldMouseDown(g, mx, my, mods)
}

func (a *App) fieldMouseDown(g stageGeom, mx, my float32, mods uint32) {
	// 侧轨头部（48px）：不放置音符，只响应红/蓝打击音喇叭按钮
	if my < 48 {
		if side, ok := a.sideMuteAt(mx, my); ok {
			a.toggleHitSoundSide(side)
		}
		return
	}
	// v3.58：中央 AUDIO 时间轴列：点击任意位置直接跳转进度（按住继续拖动则连续调节），
	// 优先级高于判定线抓取与当前工具，不触发放置音符。
	if a.fieldCenterSeekAt(g, mx, my) {
		a.clickCenterSeek(g, my)
		return
	}
	// v3.56：中间判定线（时间胶囊）与左侧小节标尺可直接拖拽进度，优先级高于音符/小节线操作，
	// 拖拽期间及松开前都不会触发放置音符。
	if a.fieldScrubAt(g, mx, my) {
		a.beginFieldScrub(my)
		return
	}
	shift := mods&platform.ModShift != 0
	tool := a.State.Tool
	// 小节线：Ctrl+按住拖拽 = 拉伸小节并重算 BPM；点击 = 选中该小节（左侧出现拍号卡）。
	// 若鼠标正好压在已有音符上，仍交给当前工具处理，避免抢占音符操作。
	if bar := a.barLineAt(g, mx, my); bar > 0 {
		v := a.newNoteView(g)
		id, _ := a.noteAt(v, mx, my)
		if mods&platform.ModControl != 0 {
			if bar >= 2 {
				a.startBarDrag(g, bar)
				return
			}
			if id == "" {
				a.selectBarLine(bar - 1)
				return
			}
		} else if id == "" {
			a.selectBarLine(bar - 1)
			return
		}
	}
	if tool == ToolChain || tool == ToolSelect {
		hit := a.laneAt(mx)
		if tool == ToolChain && hit == nil {
			return
		}
		v := a.newNoteView(g)
		id, _ := a.noteAt(v, mx, my)
		d := &dragBox{mode: "select", x1: mx, y1: my, x2: mx, y2: my, startID: id, additive: shift, side: chart.SideRed, kind: "main"}
		if tool == ToolChain {
			d.mode = "chain"
		}
		if hit != nil {
			d.side = hit.side
			d.kind = hit.kind
		}
		a.drag = d
		return
	}
	if tool == ToolSpeed {
		v := a.newNoteView(g)
		id, n := a.noteAt(v, mx, my)
		if id == "" || n == nil {
			return
		}
		den := a.State.Place.Den
		sp := chart.SpeedOfNote(n.Time, n.Fly, a.State.BPMEvents, a.flyTime(), &den)
		a.selectNote(id, shift)
		a.speedDrag = &speedDragState{
			id: id, startX: mx, startY: my,
			baseNum: sp.Num, den: a.State.Place.Den,
			bpm: chart.BpmAt(a.State.BPMEvents, n.Time),
		}
		return
	}

	hit := a.laneAt(mx)
	if hit == nil {
		return
	}
	t := a.snapTime(a.yToTime(g, my))
	v := a.newNoteView(g)
	id, existing := a.noteAt(v, mx, my)

	switch tool {
	case ToolNote:
		if id != "" {
			a.selectNote(id, shift)
			return
		}
		a.clearSelection()
		newID := newNoteID()
		isTop := hit.kind == "top"
		just := !isTop && a.State.Place.JustReflec
		isRandom := !just && chart.RandomEnabled(a.State.Place, isTop)
		// 普通入场（Place.Vo=false）有随机入场角度；勾选「直着下落（VO）」才是 voFlag=2 直落。
		vo := !isTop && a.State.Place.Vo
		a.addNote(chart.MNote{
			ID: newID, Side: hit.side, Lane: float64(hit.lane), Top: chart.Bool(isTop),
			Time: t, Kind: chart.KindNote, Random: chart.Bool(isRandom), Vo: chart.Bool(vo),
			JustReflec: chart.Bool(just),
			Fly:        chart.Num(chart.FractionToMs(a.State.Place.Num, a.State.Place.Den, chart.BpmAt(a.State.BPMEvents, t))),
		})
		a.hold = &holdRef{id: newID, startTime: t}

	case ToolBPM:
		tRaw := a.yToTime(g, my)
		px := a.pxPerMs()
		ev := chart.NearestBpm(a.State.BPMEvents, tRaw, 8/px)
		if ev != nil {
			idx := -1
			for i := range a.State.BPMEvents {
				if a.State.BPMEvents[i].Time == ev.Time {
					idx = i
					break
				}
			}
			a.bpmDrag = &bpmDragState{index: idx, startY: my}
			return
		}
		def := strconv.FormatFloat(chart.BpmAt(a.State.BPMEvents, tRaw), 'f', -1, 64)
		at := t
		a.openPrompt("新的 BPM", def, func(text string) {
			if strings.TrimSpace(text) == "" {
				return
			}
			num, ok := parseJSNumber(text)
			if ok && num > 0 {
				a.addBpm(at, num)
			}
		})

	case ToolReflect:
		if id == "" {
			return
		}
		if a.pendingSrc == "" {
			a.pendingSrc = id
			a.hasPending = false
			return
		}
		if a.pendingSrc == id {
			return
		}
		na, nb := v.byID[a.pendingSrc], v.byID[id]
		if na == nil || nb == nil || na.Side == nb.Side {
			return
		}
		from, to := a.pendingSrc, id
		if nb.Time < na.Time {
			from, to = id, a.pendingSrc
		}
		a.addLink(from, to)
		a.pendingSrc = ""
		a.hasPending = false

	case ToolSlide:
		if hit.kind != "main" {
			return
		}
		if a.slideStart == nil {
			if existing != nil {
				if existing.IsRandom() {
					eid := existing.ID
					a.updateNote(eid, func(n *chart.MNote) { n.Random = chart.Bool(false) })
				}
				a.slideStart = &slideStartState{id: existing.ID, lane: hit.lane, created: false}
				a.hasSlidePos = false
				return
			}
			newID := newNoteID()
			a.addNote(chart.MNote{
				ID: newID, Side: hit.side, Lane: float64(hit.lane), Time: t, Kind: chart.KindNote,
				Random: chart.Bool(false), Vo: chart.Bool(a.State.Place.Vo),
				Fly: chart.Num(chart.FractionToMs(a.State.Place.Num, a.State.Place.Den, chart.BpmAt(a.State.BPMEvents, t))),
			})
			a.slideStart = &slideStartState{id: newID, lane: hit.lane, created: true}
			a.hasSlidePos = false
			return
		}
		a.addSlideNode(a.slideStart.id, float64(hit.lane), t)
	}
}

func (a *App) MouseMove(x, y float32) {
	if a.r == nil || a.prompt != nil {
		return
	}
	if a.demo != nil && a.demo.active {
		a.demoPointerMove(0, x, y)
		a.demoMouseMove(x, y)
		return
	}
	if a.selectUI != nil && a.selectUI.active {
		a.selectMouseMoveWin(x, y)
		return
	}
	if a.modal != nil {
		a.modalMouseMove(x, y)
		return
	}
	a.demoBtnHover = a.demoButtonHit(x, y)
	a.selectBtnHov = a.selectButtonHit(x, y)
	// 右侧栏输入框拖动选字
	if in, _ := a.rpActiveInput(); in != nil && in.selDrag {
		a.inputDrag(in, x)
		return
	}
	// 右侧栏「谱面 offset」字段左右拖拽调值
	if a.offDrag != nil {
		a.dragOffsetField(x)
		return
	}
	// 顶部难度页签左右拖拽：调该难度的等级（1..12）
	if a.diffDrag != nil {
		a.dragDiffLevel(x)
		return
	}
	// 拖拽中间判定线 / 左侧标尺调节进度（v3.56；不触发当前工具放音符）
	if a.fieldScrub != nil {
		g := a.geom()
		_, my := fieldLocal(g, x, y)
		a.dragFieldScrub(g, my)
		return
	}
	// Ctrl 拖拽小节线（拉伸重算 BPM）
	if a.barDrag != nil {
		g := a.geom()
		_, my := fieldLocal(g, x, y)
		a.updateBarDrag(g, my)
		return
	}
	// 拖动进度条 / 音量滑杆
	if a.seeking {
		_, t, _ := a.transportRect()
		a.seekFromX(t, x)
		return
	}
	if a.volDrag != 0 {
		a.applyVolumeDrag(x)
		return
	}
	a.updateMenuHover(x, y)
	a.updateEditorHoverTip(x, y)
	g := a.geom()
	mx, my := fieldLocal(g, x, y)
	inside := mx >= 0 && mx < g.fieldW && my >= 0 && my < g.fieldH
	if !inside {
		if a.mouseInField {
			a.mouseInField = false
			if a.drag != nil || a.speedDrag != nil {
				a.finishDrag()
			}
			a.hasPending = false
			a.hasSlidePos = false
			a.hoverTip = ""
		}
		return
	}
	a.mouseInField = true
	v := a.newNoteView(g)

	// 悬停连线（反射工具）
	if a.State.Tool != ToolReflect {
		a.hoverLinks = nil
	} else {
		next := []string{}
		if id, _ := a.noteAt(v, mx, my); id != "" {
			for _, l := range a.State.Links {
				if l.From == id || l.To == id {
					next = append(next, l.From+"-"+l.To)
				}
			}
		}
		if len(next) == 0 {
			if near := a.linkUnder(v, mx, my); near != "" {
				next = append(next, near)
			}
		}
		a.hoverLinks = next
	}

	// 悬停提示
	if id, n := a.noteAt(v, mx, my); id != "" && n != nil {
		a.hoverTip = noteTipText(n)
		a.hoverTipX, a.hoverTipY = mx, my
	} else {
		a.hoverTip = ""
	}

	if a.State.Tool == ToolReflect && a.pendingSrc != "" {
		a.pendingPos = pt{x: mx, y: my - float32(a.State.Now*a.pxPerMs())}
		a.hasPending = true
	}
	if a.State.Tool == ToolSlide && a.slideStart != nil {
		a.slidePos = pt{x: mx, y: my - float32(a.State.Now*a.pxPerMs())}
		a.hasSlidePos = true
	}

	if a.bpmDrag != nil && a.State.Tool == ToolBPM {
		if math.Abs(float64(my-a.bpmDrag.startY)) > 2 {
			a.bpmDrag.moved = true
		}
		if a.bpmDrag.moved {
			a.moveBpm(a.bpmDrag.index, math.Round(a.yToTime(g, my)))
		}
		return
	}
	if a.speedDrag != nil && a.State.Tool == ToolSpeed {
		sd := a.speedDrag
		dx := float64(mx - sd.startX)
		dy := float64(my - sd.startY)
		steps := chart.SpeedDragSteps(dx, dy)
		if steps != sd.lastSteps {
			nextNum := chart.SpeedNumAfterDrag(sd.baseNum, dx, dy)
			fly := chart.FractionToMs(nextNum, sd.den, sd.bpm)
			a.updateNote(sd.id, func(n *chart.MNote) { n.Fly = chart.Num(fly) })
			sd.lastSteps = steps
		}
		return
	}
	if a.drag != nil {
		a.drag.x2 = mx
		a.drag.y2 = my
		return
	}
	if a.hold != nil && a.State.Tool == ToolNote {
		t := a.snapTime(a.yToTime(g, my))
		length := math.Abs(t - a.hold.startTime)
		if length > a.snapStepMs()*0.5 {
			start := a.hold.startTime
			id := a.hold.id
			a.updateNote(id, func(n *chart.MNote) {
				n.Kind = chart.KindLong
				if t < start {
					n.Time = t
				} else {
					n.Time = start
				}
				n.LongTime = chart.Num(math.Round(length))
			})
		}
	}
}

func (a *App) MouseLeave() {
	if a.r == nil || a.prompt != nil {
		return
	}
	a.uiTip = ""
	if a.demo != nil && a.demo.active {
		a.demoMouseLeave()
		return
	}
	a.demoBtnHover = false
	a.menuHoverBtn = -1
	a.menuHoverItm = -1
	a.githubHover = false
	a.diffHover = -1
	if a.mouseInField {
		a.mouseInField = false
		if a.drag != nil || a.speedDrag != nil {
			a.finishDrag()
		}
		a.hasPending = false
		a.hasSlidePos = false
		a.hoverTip = ""
	}
}

func (a *App) MouseUp(x, y float32, button int, mods uint32) {
	if a.r == nil || a.prompt != nil || button != 0 {
		return
	}
	if a.demo != nil && a.demo.active {
		a.demoMouseUp(x, y)
		if a.demo != nil && a.demo.active {
			a.demoPointerUp(0, x, y)
		}
		return
	}
	if a.selectUI != nil && a.selectUI.active {
		a.selectMouseUpWin(x, y)
		return
	}
	if a.modal != nil {
		a.modalMouseUp()
		return
	}
	if in, _ := a.rpActiveInput(); in != nil && in.selDrag {
		in.selDrag = false
		return
	}
	// 右侧栏「谱面 offset」字段松手：结束拖拽（没拖动的单击只记下时间供双击判定）
	if a.offDrag != nil {
		a.rpOffsetFieldUp(x, y)
		return
	}
	// 顶部难度页签松手：拖过 = 改完该难度的等级；没拖 = 点击切换难度
	if a.diffDrag != nil {
		a.diffTabMouseUp()
		return
	}
	if a.fieldScrub != nil {
		a.endFieldScrub()
		return
	}
	if a.seeking {
		a.seeking = false
		return
	}
	if a.volDrag != 0 {
		a.volDrag = 0
		return
	}
	a.finishDrag()
}

// sideMuteAt 命中侧轨标题上的打击音按钮（field 本地坐标）。
func (a *App) sideMuteAt(mx, my float32) (chart.Side, bool) {
	if a.r == nil || my < 0 || my > 24 {
		return "", false
	}
	c := newCanvas(a, a.r)
	titleStyle := c.textStyle(9.5, 400, render.Hex(0x8b9bb2))
	const titleH, ls float32 = 14, 0.95
	for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
		sideX := float32(chart.SideX(side))
		label := "1P · 红"
		if side == chart.SideBlue {
			label = "2P · 蓝"
		}
		tw := c.trackedWidth(label, titleStyle, ls)
		var muteX float32
		if side == chart.SideRed {
			dotX := sideX + 8
			textX := dotX + 6 + 6
			muteX = textX + tw + 6
		} else {
			muteX = sideX + 480 - 8 - 18
		}
		_ = titleH
		if inRect(mx, my, muteX, 4, 18, 14) {
			return side, true
		}
	}
	return "", false
}

func (a *App) finishDrag() {
	if a.barDrag != nil {
		a.barDrag = nil
		return
	}
	if a.speedDrag != nil {
		a.speedDrag = nil
		return
	}
	if a.bpmDrag != nil {
		bd := a.bpmDrag
		a.bpmDrag = nil
		if !bd.moved {
			if bd.index >= 0 && bd.index < len(a.State.BPMEvents) {
				ev := a.State.BPMEvents[bd.index]
				a.openPrompt("BPM（留空删除）", strconv.FormatFloat(ev.Bpm, 'f', -1, 64), func(text string) {
					if strings.TrimSpace(text) == "" {
						a.removeBpm(ev.Time)
						return
					}
					num, ok := parseJSNumber(text)
					if ok && num > 0 {
						a.addBpm(ev.Time, num)
					}
				})
			}
		}
		return
	}
	d := a.drag
	a.drag = nil
	a.hold = nil
	if d == nil || a.r == nil {
		return
	}
	g := a.geom()
	v := a.newNoteView(g)
	if d.mode == "select" {
		moved := math.Abs(float64(d.x2-d.x1)) > 3 || math.Abs(float64(d.y2-d.y1)) > 3
		if !moved {
			if d.startID != "" {
				a.selectNote(d.startID, d.additive)
			} else if !d.additive {
				a.clearSelection()
			}
			return
		}
		picked := chart.NotesInRect(v.notes, chart.BoxRect{
			X1: float64(d.x1), X2: float64(d.x2),
			FromTime: a.yToTime(g, d.y1), ToTime: a.yToTime(g, d.y2),
		}, a.laneLayout())
		if len(picked) > 0 || !d.additive {
			ids := make([]string, len(picked))
			for i := range picked {
				ids[i] = picked[i].ID
			}
			a.selectMany(ids, d.additive)
		}
		return
	}
	// chain
	picked := chart.ChainCandidates(v.notes, chart.ChainRect{
		Side: d.side, Top: d.kind == "top",
		X1: float64(d.x1), X2: float64(d.x2),
		FromTime: a.yToTime(g, d.y1), ToTime: a.yToTime(g, d.y2),
	}, a.laneLayout())
	if len(picked) >= 2 {
		ids := make([]string, len(picked))
		for i := range picked {
			ids[i] = picked[i].ID
		}
		plan := chart.PlanChain(v.notes, ids)
		if !plan.Ok {
			msg := plan.Error
			if msg == "" {
				msg = "chain 不合法"
			}
			platform.MessageBox(0, msg, "RB谱面编辑器", platform.MBOK|platform.MBIconWarning)
			return
		}
		a.addChain(plan.Group, plan.Relane)
	}
}

func (a *App) contextMenu(x, y float32) {
	g := a.geom()
	mx, my := fieldLocal(g, x, y)
	if mx < 0 || mx >= g.fieldW || my < 0 || my >= g.fieldH {
		return
	}
	v := a.newNoteView(g)
	tool := a.State.Tool
	if tool == ToolReflect && a.pendingSrc != "" {
		a.pendingSrc = ""
		a.hasPending = false
		return
	}
	id, _ := a.noteAt(v, mx, my)
	if tool == ToolReflect {
		lit := a.hoverLinks
		if len(lit) == 0 && id != "" {
			for _, l := range a.State.Links {
				if l.From == id || l.To == id {
					lit = append(lit, l.From+"-"+l.To)
				}
			}
		}
		if len(lit) > 0 {
			a.removeLinks(lit)
		}
		return
	}
	if tool == ToolBPM {
		tRaw := a.yToTime(g, my)
		if ev := chart.NearestBpm(a.State.BPMEvents, tRaw, 8/a.pxPerMs()); ev != nil {
			a.removeBpm(ev.Time)
		}
		return
	}
	if tool == ToolSlide {
		if a.slideStart != nil {
			sid := a.slideStart.id
			path := []chart.SlidePoint{}
			if n := v.byID[sid]; n != nil {
				path = chart.SlideNodes(n)
			}
			if a.slideStart.created && len(path) < 2 {
				a.removeNote(sid)
			}
			a.slideStart = nil
			a.hasSlidePos = false
			return
		}
		if sid, idx, ok := a.slideNodeAt(v, mx, my); ok {
			a.removeSlideNode(sid, idx)
			return
		}
	}
	if id == "" {
		return
	}
	if tool == ToolChain {
		for i, g2 := range a.State.Chains {
			for _, x := range g2 {
				if x == id {
					a.removeChain(i)
					return
				}
			}
		}
		return
	}
	a.removeNote(id)
}

// ── 提示框交互（BPM 数值输入）────────────────────────────────────────────

type promptState struct {
	title  string
	value  string
	selAll bool // window.prompt 默认全选初始文本，首次输入/退格会整体替换
	onOK   func(string)
}

func (a *App) openPrompt(title, def string, onOK func(string)) {
	a.prompt = &promptState{title: title, value: def, selAll: true, onOK: onOK}
}

func (a *App) promptConfirm() {
	p := a.prompt
	if p == nil {
		return
	}
	a.prompt = nil
	if p.onOK != nil {
		p.onOK(p.value)
	}
}

func (a *App) promptCancel() { a.prompt = nil }

func parseJSNumber(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, true
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// ── 键盘 ────────────────────────────────────────────────────────────────

const (
	vkBack   = 0x08
	vkReturn = 0x0D
	vkLeft   = 0x25
	vkRight  = 0x27
	vkDelete = 0x2E
)

func (a *App) KeyDown(vk uint32, mods uint32) bool {
	// 游戏演示模式：Esc 退出、空格 暂停/继续、R 重播，其余按键一律吞掉
	if a.demo != nil && a.demo.active {
		return a.demoKeyDown(vk, mods)
	}
	// v3.64：选曲画面键盘：Esc 返回、方向键换列/选曲、空格展开封面、Enter 开始游戏、E 编辑谱面
	if a.selectUI != nil && a.selectUI.active {
		return a.selectKeyDown(vk, mods)
	}
	// Ctrl+M：打开选曲画面
	if vk == 'M' && mods&platform.ModControl != 0 && a.prompt == nil && a.modal == nil {
		a.openSelectEntry()
		return true
	}
	if a.prompt != nil {
		switch vk {
		case vkReturn:
			a.promptConfirm()
		case platform.VKEscape:
			a.promptCancel()
		case vkBack:
			if a.prompt.selAll {
				a.prompt.value = ""
				a.prompt.selAll = false
			} else {
				rs := []rune(a.prompt.value)
				if len(rs) > 0 {
					a.prompt.value = string(rs[:len(rs)-1])
				}
			}
		}
		return true
	}
	if a.modal != nil {
		return a.modalKeyDown(vk, mods)
	}
	if in, _ := a.rpActiveInput(); in != nil {
		return a.rpKeyDown(vk, mods)
	}
	if a.barDrag != nil && vk == platform.VKEscape {
		a.cancelBarDrag()
		return true
	}
	if a.meterFocus != 0 {
		return a.meterKeyDown(vk, mods)
	}
	if a.speedEdit {
		a.speedKey(vk, mods)
		return true // 输入框聚焦时吞掉全局快捷键（与网页版 isEditableTarget 一致）
	}
	if vk == ' ' {
		// 编辑器空格：有音频缓冲时播放/暂停；暂停停在当前位置，再按空格从停留位置继续
		a.togglePlay()
		return true
	}
	if a.menuOpen >= 0 {
		if vk == platform.VKEscape {
			a.menuOpen = -1
			a.menuHoverItm = -1
			return true
		}
	}
	ctrl := mods&platform.ModControl != 0
	shift := mods&platform.ModShift != 0
	if ctrl {
		switch vk {
		case 'Z':
			if shift {
				a.Redo()
			} else {
				a.Undo()
			}
			return true
		case 'Y':
			a.Redo()
			return true
		case 'C':
			a.copySelection()
			return true
		case 'A':
			if a.State.Tool == ToolSelect {
				ids := make([]string, len(a.State.Notes))
				for i := range a.State.Notes {
					ids[i] = a.State.Notes[i].ID
				}
				a.State.Selected = ids
				return true
			}
			return false
		case 'V':
			a.pasteClipboard()
			return true
		case 'O':
			if shift {
				a.cmdOpenProject()
			} else {
				a.cmdImport()
			}
			return true
		case 'S':
			a.cmdSaveProject()
			return true
		case 'E':
			a.cmdExportRB()
			return true
		case 'N':
			a.cmdNew()
			return true
		}
	}
	switch vk {
	case vkDelete, vkBack:
		if len(a.State.Selected) > 0 {
			a.deleteSelected()
			return true
		}
		return false
	case platform.VKEscape:
		if a.selBar >= 0 {
			a.clearBarSel()
			return true
		}
		a.clearSelection()
		return true
	case vkLeft, vkRight:
		step := 200.0
		if shift {
			step = 1000.0
		}
		if vk == vkLeft {
			step = -step
		}
		a.nudgeNow(step)
		return true
	}
	return false
}

// Char 处理 WM_CHAR 文本输入（提示框 / 延迟输入框）。
func (a *App) Char(r rune) bool {
	if a.demo != nil && a.demo.active {
		return true
	}
	if a.modal != nil {
		return a.modalChar(r)
	}
	if in, _ := a.rpActiveInput(); in != nil {
		return a.rpChar(r)
	}
	if a.meterFocus != 0 {
		return a.meterChar(r)
	}
	if a.speedEdit {
		return a.speedChar(r)
	}
	if a.prompt == nil {
		return false
	}
	if r >= 32 && r != 127 {
		if a.prompt.selAll {
			a.prompt.value = ""
			a.prompt.selAll = false
		}
		a.prompt.value += string(r)
	}
	return true
}

// ── 滚轮 ────────────────────────────────────────────────────────────────

func (a *App) Wheel(delta int, x, y float32, mods uint32) bool {
	if a.r == nil || a.prompt != nil {
		return false
	}
	if a.demo != nil && a.demo.active {
		return true
	}
	if a.selectUI != nil && a.selectUI.active {
		return a.selectWheel(delta)
	}
	if a.modal != nil {
		return true
	}
	if x >= 0 && x < tbW && y >= menuBarH {
		a.tbScroll -= float32(delta) / 120 * 100
		m := a.tbLayout(newCanvas(a, a.r))
		if a.tbScroll > m.maxScroll {
			a.tbScroll = m.maxScroll
		}
		if a.tbScroll < 0 {
			a.tbScroll = 0
		}
		return true
	}
	if a.rpWheel(delta, x, y) {
		return true
	}
	g := a.geom()
	if x >= g.fieldL && x < g.fieldRScreen && y >= g.fieldT && y < g.fieldBScreen {
		if mods&platform.ModControl != 0 {
			// Win32 滚轮向上为正；浏览器 deltaY 向上为负，所以向上放大、向下缩小
			dir := 1
			if delta < 0 {
				dir = -1
			}
			z := a.zoomValue()
			if dir > 0 {
				z *= 1.25
			} else {
				z /= 1.25
			}
			if z < 0.25 {
				z = 0.25
			}
			if z > 4 {
				z = 4
			}
			a.State.Zoom = z
			chart.SetZoom(z)
		} else {
			// 浏览器 deltaY 向下为正；Win32 滚轮向上为正，换算时取反
			browserDeltaY := -float64(delta) / 120 * 100
			a.scrollBy(browserDeltaY)
		}
		return true
	}
	return false
}

func (a *App) scrollBy(deltaY float64) {
	msPerPx := 1 / a.pxPerMs()
	target := a.clampNowMS(a.State.Now - deltaY*3*msPerPx)
	a.setNow(target)
}

var _ = render.DashSolid
