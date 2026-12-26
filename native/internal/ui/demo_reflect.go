package ui

import (
	"math"

	"rbeditor/internal/chart"
)

// ── 头部判定状态 / 反射子音符 / 漏按长按官方表现 ─────────────────────────────

func (d *demoState) ensureHeadState() {
	if d == nil {
		return
	}
	n := len(d.notes)
	if len(d.headJudge) != n {
		d.headJudge = make([]int8, n)
		d.headJudgeT = make([]float64, n)
	} else if len(d.headJudgeT) != n {
		d.headJudgeT = make([]float64, n)
	}
}

// setHeadJudge 写入某音符头部判定状态（0 未判 / 1 命中 / 2 MISS）与判定时刻。
func (d *demoState) setHeadJudge(ni int, judge demoJudge, at float64) {
	if d == nil || ni < 0 || ni >= len(d.notes) {
		return
	}
	d.ensureHeadState()
	if judge == demoJudgeMiss {
		d.headJudge[ni] = 2
	} else {
		d.headJudge[ni] = 1
	}
	d.headJudgeT[ni] = at
}

// rebuildHeadJudgePrefix 按已结算前缀重建头部判定状态（倒带 / 重放 / 切换手动模式时调用）。
func (d *demoState) rebuildHeadJudgePrefix(prefix int) {
	if d == nil {
		return
	}
	d.ensureHeadState()
	for i := range d.headJudge {
		d.headJudge[i] = 0
		d.headJudgeT[i] = 0
	}
	if prefix < 0 {
		prefix = 0
	}
	if prefix > len(d.hits) {
		prefix = len(d.hits)
	}
	for i := 0; i < prefix; i++ {
		ev := &d.hits[i]
		if ev.small || ev.noteIdx < 0 || ev.noteIdx >= len(d.notes) {
			continue
		}
		if ev.judge == demoJudgeMiss {
			d.headJudge[ev.noteIdx] = 2
		} else {
			d.headJudge[ev.noteIdx] = 1
		}
		d.headJudgeT[ev.noteIdx] = ev.t
	}
}

// attachReflectionLinks 把 Links（From→To）接到演示对象：
// 官方 Reflesia 反射子音符在父音符判定（命中或 MISS）瞬间，从父音符目标点出现并飞向自己目标点。
// 双人同屏时对方半场是 180° 翻转坐标，因此父命中点需镜像到子音符场地坐标。
func (d *demoState) attachReflectionLinks(links []chart.Link) {
	if d == nil || len(links) == 0 || len(d.notes) == 0 {
		return
	}
	byID := make(map[string]int, len(d.notes))
	for i := range d.notes {
		if d.notes[i].id != "" {
			byID[d.notes[i].id] = i
		}
	}
	for _, lk := range links {
		pi, okP := byID[lk.From]
		ci, okC := byID[lk.To]
		if !okP || !okC || pi == ci {
			continue
		}
		p := &d.notes[pi]
		ch := &d.notes[ci]
		// 真正的反射子音符在对方半场（Links 必须跨侧）；同侧 Links 仅为自定义/测试用，
		// 继续按普通音符飞行，避免破坏折返轨与 JR 子球候选计算。
		if ch.kind != demoObjNote || ch.parentPlus1 != 0 || ch.side == p.side {
			continue
		}
		ex, ey := 1-p.hx, 1-p.hy // 对方半场 180° 翻转，父命中点折到子音符场地坐标
		ch.parentPlus1 = pi + 1
		ch.head = newDemoReflectTraj(ex, ey, ch.hx, ch.hy, ch.hitT)
	}
}

// reflectParent 返回反射子音符的父音符下标；-1 表示不是反射子音符。
func (d *demoState) reflectParent(ni int) int {
	if d == nil || ni < 0 || ni >= len(d.notes) {
		return -1
	}
	p := d.notes[ni].parentPlus1
	if p <= 0 || p-1 >= len(d.notes) {
		return -1
	}
	return p - 1
}

// reflectReady 子音符只有在父音符已判定后才出现。
func (d *demoState) reflectReady(ni int) bool {
	p := d.reflectParent(ni)
	if p < 0 {
		return true
	}
	d.ensureHeadState()
	return d.headJudge[p] != 0
}

// syncReflectTraj 用父音符实际判定时刻更新子音符起飞时刻（保持自身命中时刻不变）。
func (d *demoState) syncReflectTraj(ni int) {
	if d == nil || ni < 0 || ni >= len(d.notes) {
		return
	}
	p := d.reflectParent(ni)
	if p < 0 {
		return
	}
	d.ensureHeadState()
	if d.headJudge[p] == 0 {
		return
	}
	o := &d.notes[ni]
	start := d.headJudgeT[p]
	if start > o.hitT-16 {
		start = o.hitT - 16
	}
	o.head.start = start
	o.head.hit = o.hitT
}

func (d *demoState) syncReflectTrajs() {
	if d == nil {
		return
	}
	for i := range d.notes {
		if d.notes[i].parentPlus1 > 0 {
			d.syncReflectTraj(i)
		}
	}
}

// longMissState 返回未按到的长按在时刻 t 的官方表现参数：
//   - tailScale：光带尾端相对原始长度的缩放（1→0 向钉在判定线的头部回缩）；
//   - alpha：回缩完成后按每 1/60s 帧 −0.15 淡出；
//   - active：当前是否仍需要绘制“漏按长按”（t < hitT 或已判定命中均返回 false）。
func (d *demoState) longMissState(ni int, t float64) (tailScale float64, alpha float32, active bool) {
	if d == nil || ni < 0 || ni >= len(d.notes) {
		return 0, 0, false
	}
	o := &d.notes[ni]
	if o.kind != demoObjLong || o.longMs < 1 || t < o.hitT {
		return 0, 1, false
	}
	d.ensureHeadState()
	if ni < len(d.headJudge) && d.headJudge[ni] == 1 {
		return 0, 1, false // 头部已命中：保持正常长按表现
	}
	retractEnd := o.hitT + o.longMs
	if t <= retractEnd {
		p := (t - o.hitT) / o.longMs
		if p < 0 {
			p = 0
		}
		if p > 1 {
			p = 1
		}
		return 1 - p, 1, true
	}
	age := t - retractEnd
	step := age / (1000.0 / 60.0)
	al := 1 - 0.15*math.Floor(step)
	if al <= 0.0001 {
		return 0, 0, true
	}
	return 0, float32(al), true
}

// longMissPoints 返回漏按长按回缩后的光带折线：头固定钉在判定点，尾点沿原到达位移线性缩回。
func longMissPoints(o *demoObj, tailScale float64) []demoPt {
	tail0X, tail0Y := o.head.posAtK(demoTrajTailKAtHit(o))
	headX, headY := o.hx, o.hy
	if tailScale < 0 {
		tailScale = 0
	}
	if tailScale > 1 {
		tailScale = 1
	}
	tx := headX + (tail0X-headX)*tailScale
	ty := headY + (tail0Y-headY)*tailScale
	return []demoPt{{x: tx, y: ty}, {x: headX, y: headY}}
}

// demoTrajTailKAtHit 是长按到达命中时刻时尾点原本所在的轨迹进度 k。
func demoTrajTailKAtHit(o *demoObj) float64 {
	if o == nil || o.head.hit <= o.head.start {
		return 1
	}
	k := (o.hitT - o.longMs - o.head.start) / (o.hitT - o.head.start)
	if k < 0 {
		return 0
	}
	if k > 1 {
		return 1
	}
	return k
}

// longMissFadeTotalMS 是回缩完成后 7 步 × 1/60s 的淡出总时长（最后一步不可见）。
func longMissFadeTotalMS() float64 { return 7 * (1000.0 / 60.0) }
