package ui

import (
	"math"

	"rbeditor/internal/render"
)

// ── 手动游玩（默认）与自动演奏开关 ──────────────────────────────────────────
//
// 用户需求（2026-12-26）：
//   - 默认关闭自动演奏：P1 手动点击/按住判定（RIVAL 蓝侧仍由 CpuRivalAgent 自动打）；
//   - 演奏菜单（右上「菜单」悬浮控制面板）提供「自动演奏」开关，可随时重新开启/关闭；
//   - 全程不降级画面/时间精度，切开关无感（已结算判定保留，未结算事件按新口径继续）。
//
// 判定口径沿用 RB_悠久 rbsim 的 6 代官方帧窗（60fps，c0 = 到点帧 − 当前帧）：
//   WindowsA：JUST c0∈[-2,+3] → dt=now−t ∈[-50,+33.3]ms；GREAT c0∈[-5,+5] → |dt|≤83.3ms；
//   更宽但仍命中判定区 → GOOD；超过迟到上限（t+150ms）仍未输入 → MISS。
// 空间判定：触点必须落在音符当前飞行位置（头部）或落点（长按尾 / slide / Switch 节点）附近的
// 判定矩形内；下侧（1P）另加官方底部门槛 MinBottomHitY=976（768×1360 逻辑像素）。

const (
	demoManualJustEarly = 50.0  // 提前 JUST 上限（ms，dt 负）
	demoManualJustLate  = 33.4  // 滞后 JUST 上限（ms）
	demoManualGreatMS   = 83.4  // GREAT 窗（|dt|）
	demoManualLateMS    = 150.0 // 迟到上限：超过 t+150ms 自动 MISS
	demoManualBottomY   = 976.0 / 1360.0
)

// demoTouch 是一根按下的手指（屏幕逻辑坐标，id=0 为主指针/鼠标）。
type demoTouch struct {
	id   int64
	x, y float32
}

// autoPlayEnabled 返回当前是否自动演奏（零值 manual=false 兼容旧自动测试）。
func (d *demoState) autoPlayEnabled() bool { return d == nil || !d.manual }

func (d *demoState) ensureManualArrays() {
	if d == nil {
		return
	}
	if len(d.manualPend) != len(d.hits) {
		d.manualPend = make([]bool, len(d.hits))
	}
	if len(d.manualNoteHead) != len(d.notes) {
		d.manualNoteHead = make([]int8, len(d.notes))
	}
	if len(d.manualHold) != len(d.notes) {
		d.manualHold = make([]bool, len(d.notes))
	}
	if len(d.manualHoldT) != len(d.notes) {
		d.manualHoldT = make([]float64, len(d.notes))
	}
}

// resetLocalManualHits 把本地（非 CPU）判定恢复为默认 JUST（重开/倒带前调用）。
func (d *demoState) resetLocalManualHits() {
	if d == nil {
		return
	}
	for i := range d.hits {
		if d.hits[i].cpu {
			continue
		}
		d.hits[i].judge = demoJudgeJust
		d.hits[i].jrLaunch = false
	}
}

// armManualPending 以 from 为起点重新布置手动待判事件（from 之前的事件视为已结算）。
func (d *demoState) armManualPending(from int) {
	if d == nil {
		return
	}
	d.ensureManualArrays()
	d.ensureHeadState()
	for i := range d.manualPend {
		d.manualPend[i] = false
	}
	for i := range d.manualNoteHead {
		d.manualNoteHead[i] = 0
		d.manualHold[i] = false
		d.manualHoldT[i] = 0
	}
	for i := range d.headJudge {
		d.headJudge[i] = 0
		d.headJudgeT[i] = 0
	}
	d.touches = nil
	if !d.manual {
		return
	}
	if from < 0 {
		from = 0
	}
	if from > len(d.hits) {
		from = len(d.hits)
	}
	for i := 0; i < from; i++ {
		ev := &d.hits[i]
		if ev.small || ev.noteIdx < 0 || ev.noteIdx >= len(d.manualNoteHead) {
			continue
		}
		if ev.judge == demoJudgeMiss {
			d.headJudge[ev.noteIdx] = 2
		} else {
			d.headJudge[ev.noteIdx] = 1
		}
		d.headJudgeT[ev.noteIdx] = ev.t
		if ev.cpu {
			continue
		}
		if ev.judge == demoJudgeMiss {
			d.manualNoteHead[ev.noteIdx] = 2
		} else {
			d.manualNoteHead[ev.noteIdx] = 1
		}
	}
	for i := from; i < len(d.hits); i++ {
		if d.hits[i].cpu {
			continue
		}
		d.manualPend[i] = true
	}
}

// setDemoAutoPlay 切换自动演奏（true=自动 / false=手动）。
// 开启自动：未结算的本地事件立即按 JUST 自动结算并推进到当前时间（无感续播）。
// 关闭自动：从当前游标起后续本地事件改为等待玩家输入。
func (a *App) setDemoAutoPlay(on bool) {
	d := a.demo
	if d == nil {
		return
	}
	if on {
		if !d.manual {
			return
		}
		d.ensureManualArrays()
		for i := 0; i < len(d.hits); i++ {
			if d.hits[i].cpu {
				continue
			}
			if i < d.hitIdx {
				continue
			}
			if i < len(d.manualPend) && d.manualPend[i] {
				d.hits[i].judge = demoJudgeJust
				d.manualPend[i] = false
			}
		}
		d.manual = false
		d.touches = nil
		a.demoAdvanceHits()
		return
	}
	if d.manual {
		return
	}
	d.manual = true
	d.armManualPending(d.hitIdx)
}

// courtFromScreen 把屏幕像素换算回 court 归一化坐标（不裁切，允许落在场地外）。
func courtFromScreen(v demoCourtView, x, y float32) (float64, float64) {
	if v.dx == 0 || v.dy == 0 {
		return 0, 0
	}
	return (float64(x) - v.x0) / v.dx, (float64(y) - v.y0) / v.dy
}

// demoManualGrade 由 dt=now−t（ms）换算判定等级。
func demoManualGrade(dt float64) demoJudge {
	if dt >= -demoManualJustEarly && dt <= demoManualJustLate {
		return demoJudgeJust
	}
	if math.Abs(dt) <= demoManualGreatMS {
		return demoJudgeGreat
	}
	return demoJudgeGood
}

// demoManualRect 返回某待判事件当前的判定中心与半宽/半高（court 归一化，768×1360 官方口径）。
func demoManualRect(d *demoState, o *demoObj, ev *demoHitEv) (ex, ey, halfW, halfH float64) {
	if ev.small {
		ex, ey = ev.x, ev.y
		halfW, halfH = 150.0/768.0, 108.0/1360.0
		if o != nil && o.kind == demoObjLong {
			halfH = 112.0 / 1360.0
		}
		return
	}
	k := demoClamp01(o.head.kAt(d.now))
	ex, ey = o.head.posAtK(k)
	halfW, halfH = 140.0/768.0, 100.0/1360.0
	if o != nil {
		switch o.kind {
		case demoObjBigBang:
			halfW, halfH = 230.0/768.0, 110.0/1360.0
			if o.big {
				halfW = 320.0 / 768.0
			}
		case demoObjLong, demoObjSwitch:
			halfW, halfH = 150.0/768.0, 110.0/1360.0
		case demoObjSlide:
			halfW = 160.0 / 768.0
		}
		if o.top {
			halfW, halfH = 190.0/768.0, 112.0/1360.0
		}
	}
	return
}

// demoManualResolve 写入某事件的判定结果；头部 MISS 时同音符后续节点/尾一并 MISS。
func (a *App) demoManualResolve(j int, grade demoJudge) {
	d := a.demo
	if d == nil || j < 0 || j >= len(d.hits) {
		return
	}
	ev := &d.hits[j]
	if j < len(d.manualPend) {
		d.manualPend[j] = false
	}
	ev.judge = grade
	if ev.small {
		return
	}
	ni := ev.noteIdx
	if ni < 0 || ni >= len(d.manualNoteHead) {
		return
	}
	if grade == demoJudgeMiss {
		d.manualNoteHead[ni] = 2
		d.setHeadJudge(ni, demoJudgeMiss, d.now)
		for k := j + 1; k < len(d.hits); k++ {
			e2 := &d.hits[k]
			if e2.noteIdx != ni || e2.cpu {
				continue
			}
			if k < len(d.manualPend) && d.manualPend[k] {
				d.manualPend[k] = false
				e2.judge = demoJudgeMiss
			}
		}
		return
	}
	d.manualNoteHead[ni] = 1
	d.setHeadJudge(ni, grade, d.now)
}

// demoManualPress 处理一次新按下（触屏手指或鼠标左键）：命中最近的待判事件。
func (a *App) demoManualPress(x, y float32) {
	d := a.demo
	if d == nil || !d.manual || d.phase != demoPlaying {
		return
	}
	if d.ctrlOpen || d.howtoPage > 0 || d.seekDrag || d.speedDrag {
		return
	}
	d.ensureManualArrays()
	L := a.demoLayoutNow()
	best := -1
	bestScore := math.Inf(1)
	bestGrade := demoJudgeJust
	for j := d.hitIdx; j < len(d.hits); j++ {
		ev := &d.hits[j]
		if ev.cpu || j >= len(d.manualPend) || !d.manualPend[j] {
			if ev.t > d.now+demoManualLateMS+1 {
				break
			}
			continue
		}
		dt := d.now - ev.t
		if dt < -demoManualLateMS || dt > demoManualLateMS {
			if dt < -demoManualLateMS {
				break
			}
			continue
		}
		ni := ev.noteIdx
		if ni < 0 || ni >= len(d.notes) {
			continue
		}
		o := &d.notes[ni]
		if ev.small {
			if d.manualNoteHead[ni] != 1 {
				continue
			}
		} else if d.manualNoteHead[ni] != 0 {
			continue
		}
		if !d.reflectReady(ni) {
			continue // 反射子音符：父音符未判定前不可见，也不可被点中
		}
		d.syncReflectTraj(ni)
		ex, ey, halfW, halfH := demoManualRect(d, o, ev)
		v := L.view(ev.side)
		tx, ty := courtFromScreen(v, x, y)
		if !o.top && ty < demoManualBottomY {
			continue
		}
		if math.Abs(tx-ex) > halfW || math.Abs(ty-ey) > halfH {
			continue
		}
		score := math.Abs(dt)/demoManualLateMS + 0.08*math.Hypot(tx-ex, ty-ey)
		if score < bestScore {
			bestScore = score
			best = j
			bestGrade = demoManualGrade(dt)
		}
	}
	if best >= 0 {
		a.demoManualResolve(best, bestGrade)
		a.demoAdvanceHits()
	}
}

// demoManualPoll 在每次判定推进前调用：持续按住的手指可完成长按尾 / slide 节点 / Switch 检查点，
// 并结算超过 t+150ms 仍未输入的 MISS。
func (a *App) demoManualPoll() {
	d := a.demo
	if d == nil || !d.manual {
		return
	}
	d.ensureManualArrays()
	L := a.demoLayoutNow()
	// 1) 活跃触点续判（仅后续节点/尾，头部必须新按下）
	if len(d.touches) > 0 {
		for j := d.hitIdx; j < len(d.hits); j++ {
			ev := &d.hits[j]
			if ev.t > d.now+demoManualLateMS+1 {
				break
			}
			if !ev.small || ev.cpu || j >= len(d.manualPend) || !d.manualPend[j] {
				continue
			}
			ni := ev.noteIdx
			if ni < 0 || ni >= len(d.notes) || d.manualNoteHead[ni] != 1 {
				continue
			}
			dt := d.now - ev.t
			if dt < -demoManualJustEarly || dt > demoManualLateMS {
				continue
			}
			o := &d.notes[ni]
			ex, ey, halfW, halfH := demoManualRect(d, o, ev)
			v := L.view(ev.side)
			hit := false
			for i := range d.touches {
				tx, ty := courtFromScreen(v, d.touches[i].x, d.touches[i].y)
				if !o.top && ty < demoManualBottomY {
					continue
				}
				if math.Abs(tx-ex) <= halfW && math.Abs(ty-ey) <= halfH {
					hit = true
					break
				}
			}
			if hit {
				a.demoManualResolve(j, demoManualGrade(dt))
			}
		}
	}
	// 2) 超时 MISS
	for j := d.hitIdx; j < len(d.hits); j++ {
		ev := &d.hits[j]
		if ev.t > d.now+demoManualLateMS+1 {
			break
		}
		if ev.cpu || j >= len(d.manualPend) || !d.manualPend[j] {
			continue
		}
		if d.now < ev.t+demoManualLateMS {
			continue
		}
		a.demoManualResolve(j, demoJudgeMiss)
		d = a.demo
	}
}

// ── 触点记录（主指针 id=0 由鼠标/首指事件驱动；额外手指 id>0 由 SDL3 多指事件驱动）──

func (a *App) demoPointerDown(id int64, x, y float32) {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	found := false
	for i := range d.touches {
		if d.touches[i].id == id {
			d.touches[i].x, d.touches[i].y = x, y
			found = true
			break
		}
	}
	if !found {
		d.touches = append(d.touches, demoTouch{id: id, x: x, y: y})
	}
	a.demoManualPress(x, y)
}

func (a *App) demoPointerMove(id int64, x, y float32) {
	d := a.demo
	if d == nil {
		return
	}
	for i := range d.touches {
		if d.touches[i].id == id {
			d.touches[i].x, d.touches[i].y = x, y
			return
		}
	}
}

func (a *App) demoPointerUp(id int64, x, y float32) {
	d := a.demo
	if d == nil {
		return
	}
	for i := range d.touches {
		if d.touches[i].id == id {
			d.touches = append(d.touches[:i], d.touches[i+1:]...)
			return
		}
	}
}

// TouchDown / TouchMove / TouchUp 供 SDL3 额外手指（非首指）驱动多指同时判定。
func (a *App) TouchDown(finger int64, x, y float32) {
	if a.r == nil || finger == 0 {
		return
	}
	if a.demo != nil && a.demo.active {
		a.demoPointerDown(finger, x, y)
	}
}

func (a *App) TouchMove(finger int64, x, y float32) {
	if a.r == nil || finger == 0 {
		return
	}
	if a.demo != nil && a.demo.active {
		a.demoPointerMove(finger, x, y)
	}
}

func (a *App) TouchUp(finger int64, x, y float32) {
	if a.r == nil || finger == 0 {
		return
	}
	if a.demo != nil && a.demo.active {
		a.demoPointerUp(finger, x, y)
	}
}

// drawDemoAutoBtn 绘制菜单里的「自动演奏：开/关」开关（开启时高亮）。
func (a *App) drawDemoAutoBtn(c *canvas, r uiRect, hover bool) {
	d := a.demo
	if d == nil || r.h() <= 0 {
		return
	}
	on := d.autoPlayEnabled()
	fill := rgba(255, 255, 255, 0.06)
	border := render.Hex(0x2a3a52)
	txt := render.Hex(0xcfe0f4)
	if on {
		fill = rgba(255, 196, 81, 0.18)
		border = render.Hex(0xffc451)
		txt = render.Hex(0xffe19a)
	}
	if hover {
		if on {
			fill = rgba(255, 196, 81, 0.30)
			border = render.Hex(0xffd77a)
			txt = render.Hex(0xffffff)
		} else {
			fill = rgba(255, 255, 255, 0.13)
			border = render.Hex(0x4b6a94)
			txt = render.Hex(0xffffff)
		}
	}
	c.roundBoxBorder(r.L, r.T, r.w(), r.h(), 8, fill, border, c.bw)
	st := c.textStyle(11.5, 600, txt)
	st.Align = 1
	st.VAlign = 1
	label := "自动演奏：关"
	if on {
		label = "自动演奏：开"
	}
	c.text(label, render.Rect{L: r.L, T: r.T, R: r.R, B: r.B}, st)
}
