package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

// ── 小节线与拍号（原生版新增）─────────────────────────────────────────────
//
// 全曲默认 4/4 铺满；点击任一小节线 → 左侧出现「拍号」卡片，可把从该小节起的拍号改成
// 其他分段（如 5/4、1/6）；Ctrl + 按住小节线拖动 → 拉伸该小节并自动重算 BPM，
// 小节内音符按比例缩放、后面所有小节与音符整体平移。

type barDragState struct {
	barIndex   int // 被拉伸的小节（0 起；拖动的是它结束处的小节线）
	barNum     int // 被拖动的小节线是第 barNum 小节的起始线（1 起，= barIndex+2）
	startY     float32
	moved      bool
	touched    bool
	newEnd     float64
	baseNotes  []chart.MNote
	baseBpms   []chart.BpmEvent
	baseMeters []chart.MeterEvent
}

func (a *App) ensureMeterInputs() {
	if a.meterInputs[0] != nil {
		return
	}
	for i := 0; i < 2; i++ {
		in := newInput("", true)
		in.maxLen = 2
		a.meterInputs[i] = in
	}
}

// barLineLocalY 返回第 bar 小节（从 1 起）起始小节线在 field 本地坐标里的 y（与 drawField 的网格公式一致）。
func (a *App) barLineLocalY(g stageGeom, bar int) float32 {
	t := chart.BarStartTime(a.State.BPMEvents, a.State.Meters, bar)
	px := a.pxPerMs()
	return g.judgeY + float32((a.State.Now-t)*px)
}

// barLineAt 命中小节线（容差约 5 CSS px），返回它是第几小节的起始线（1 起）；没命中返回 0。
func (a *App) barLineAt(g stageGeom, mx, my float32) int {
	if my < 48 || my >= g.fieldH {
		return 0
	}
	if !a.State.ShowGrid {
		return 0
	}
	tAt := a.yToTime(g, my)
	center := chart.BarAtMeters(a.State.BPMEvents, a.State.Meters, tAt)
	best, bestD := 0, float32(5)
	for bar := center - 2; bar <= center+2; bar++ {
		if bar < 1 {
			continue
		}
		y := a.barLineLocalY(g, bar)
		d := float32(math.Abs(float64(y - my)))
		if d <= bestD {
			if d < bestD || best == 0 {
				best, bestD = bar, d
			}
		}
	}
	return best
}

// selectBarLine 选中第 idx 小节（0 起）的起始小节线并展开左侧「拍号」卡片。
func (a *App) selectBarLine(idx int) {
	if idx < 0 {
		idx = 0
	}
	a.selBar = idx
	a.meterFocus = 0
	a.tbScroll = 0
	a.ensureMeterInputs()
	num, den := chart.MeterAt(a.State.Meters, idx+1)
	a.meterInputs[0].SetText(strconv.Itoa(num))
	a.meterInputs[1].SetText(strconv.Itoa(den))
}

func (a *App) clearBarSel() {
	a.selBar = -1
	a.meterFocus = 0
}

// startBarDrag 开始拖动第 barNum 小节起始处的小节线（拉伸第 barNum-1 小节）。
func (a *App) startBarDrag(g stageGeom, bar int) {
	if bar < 2 {
		return
	}
	a.barDrag = &barDragState{
		barIndex:   bar - 2,
		barNum:     bar,
		startY:     a.barLineLocalY(g, bar),
		newEnd:     chart.BarStartTime(a.State.BPMEvents, a.State.Meters, bar),
		baseNotes:  cloneNotes(a.State.Notes),
		baseBpms:   append([]chart.BpmEvent(nil), a.State.BPMEvents...),
		baseMeters: append([]chart.MeterEvent(nil), a.State.Meters...),
	}
	a.selBar = bar - 1
	a.meterFocus = 0
	a.tbScroll = 0
}

// updateBarDrag 根据鼠标 y 计算新的小节结束时间并实时应用拉伸结果。
func (a *App) updateBarDrag(g stageGeom, my float32) {
	bd := a.barDrag
	if bd == nil {
		return
	}
	if math.Abs(float64(my-bd.startY)) > 2 {
		bd.moved = true
	}
	if !bd.moved {
		return
	}
	s := chart.BarStartTime(bd.baseBpms, bd.baseMeters, bd.barIndex+1)
	q := float64(a.State.Quant)
	if q <= 0 {
		q = 16
	}
	newEnd := chart.SnapTime(bd.baseBpms, a.yToTime(g, my), q)
	if newEnd < s+20 {
		newEnd = s + 20
	}
	notes, bpms, ok := chart.StretchBar(bd.baseNotes, bd.baseBpms, bd.baseMeters, bd.barIndex, newEnd)
	if !ok {
		return
	}
	if !bd.touched {
		a.touch("stretch:"+strconv.Itoa(bd.barIndex), true)
		bd.touched = true
	}
	bd.newEnd = newEnd
	a.State.Notes = notes
	a.State.BPMEvents = bpms
	a.State.Dirty = true
}

// cancelBarDrag 取消拖拽并还原到拖拽前的状态（不留下撤销步骤）。
func (a *App) cancelBarDrag() {
	bd := a.barDrag
	a.barDrag = nil
	if bd == nil {
		return
	}
	if bd.touched {
		h := a.hist()
		if len(h.past) > 0 {
			h.past = h.past[:len(h.past)-1]
		}
	}
	a.State.Notes = cloneNotes(bd.baseNotes)
	a.State.BPMEvents = append([]chart.BpmEvent(nil), bd.baseBpms...)
}

// meterBlur 让拍号输入框失焦，并把文本还原为当前生效值。
func (a *App) meterBlur() {
	a.meterFocus = 0
	if a.selBar < 0 {
		return
	}
	a.ensureMeterInputs()
	num, den := chart.MeterAt(a.State.Meters, a.selBar+1)
	a.meterInputs[0].SetText(strconv.Itoa(num))
	a.meterInputs[1].SetText(strconv.Itoa(den))
}

// meterApply 把拍号输入框里的分子/分母实时写回当前选中分段的拍号。
func (a *App) meterApply() {
	if a.selBar < 0 {
		return
	}
	bar := a.selBar + 1
	num, den := chart.MeterAt(a.State.Meters, bar)
	parse := func(in *textInput) (int, bool) {
		t := strings.TrimSpace(in.String())
		if t == "" {
			return 0, false
		}
		v, err := strconv.Atoi(t)
		if err != nil {
			return 0, false
		}
		if v < 1 {
			v = 1
		}
		if v > chart.MaxMeterValue {
			v = chart.MaxMeterValue
		}
		return v, true
	}
	n, ok1 := parse(a.meterInputs[0])
	if !ok1 {
		n = num
	}
	d, ok2 := parse(a.meterInputs[1])
	if !ok2 {
		d = den
	}
	if n == num && d == den {
		return
	}
	a.touch("meter:"+strconv.Itoa(bar), false)
	a.State.Meters = chart.SetMeter(a.State.Meters, bar, n, d)
	a.State.Dirty = true
}

func (a *App) meterKeyDown(vk uint32, mods uint32) bool {
	if a.meterFocus == 0 {
		return false
	}
	idx := a.meterFocus - 1
	in := a.meterInputs[idx]
	switch vk {
	case vkReturn, platform.VKEscape:
		a.meterBlur()
		return true
	case 0x09: // Tab：在分子/分母间切换
		a.meterBlur()
		next := 1 - idx
		a.meterFocus = next + 1
		a.meterInputs[next].selectAll()
		return true
	}
	if h, changed := a.inputKey(in, vk, mods); h {
		if changed {
			a.meterApply()
		}
		return true
	}
	return true
}

func (a *App) meterChar(r rune) bool {
	if a.meterFocus == 0 {
		return false
	}
	if a.meterInputs[a.meterFocus-1].inputChar(r) {
		a.meterApply()
	}
	return true
}

// drawMeterCard 在左侧工具栏顶部绘制「拍号」卡片（仅当选中小节线时出现）。
func (a *App) drawMeterCard(c *canvas, m tbMetrics, secX, y float32, d tbDims) {
	bar := a.selBar + 1
	num, den := chart.MeterAt(a.State.Meters, bar)
	a.ensureMeterInputs()
	if a.meterFocus != 1 && a.meterInputs[0].String() != strconv.Itoa(num) {
		a.meterInputs[0].SetText(strconv.Itoa(num))
	}
	if a.meterFocus != 2 && a.meterInputs[1].String() != strconv.Itoa(den) {
		a.meterInputs[1].SetText(strconv.Itoa(den))
	}
	beats := chart.BeatsPerBar(num, den)
	hint := "Ctrl+拖拽小节线 = 拉伸重算 BPM"
	a.tbSection(c, m, secX, y, d.hMeter, "拍号", d.padTop, d.titleH, func(bx, by, bw float32) {
		lblSt := c.textStyle(10, 400, render.Hex(0x7f8da3))
		lbl := fmt.Sprintf("第 %d 小节起生效 · %s 拍", bar, trimFloat(beats))
		c.drawTracked(lbl, bx, by, d.lhMeterLbl, lblSt, 0.4, 0)
		rowY := by + d.lhMeterLbl + 4
		const inW float32 = 56
		const gap float32 = 8
		slSt := c.textStyle(16, 400, render.Hex(0x7d8ba2))
		twSlash := c.measure("/", slSt)
		total := inW + gap + twSlash + gap + inW
		startX := bx + (bw-total)/2
		b1 := rect(startX, rowY, inW, d.meterInH)
		b2 := rect(startX+inW+gap+twSlash+gap, rowY, inW, d.meterInH)
		a.meterBoxes[0], a.meterBoxes[1] = b1, b2
		a.drawInputEx(c, a.meterInputs[0], b1, a.meterFocus == 1, render.Color{}, render.Color{})
		a.drawInputEx(c, a.meterInputs[1], b2, a.meterFocus == 2, render.Color{}, render.Color{})
		slY := rowY + (d.meterInH-d.lhSlash)/2
		c.text("/", render.Rect{L: b1.R + gap, T: slY, R: b1.R + gap + twSlash + 2, B: slY + d.lhSlash}, slSt)
		hintSt := c.textStyle(9.5, 400, render.Hex(0x66758b))
		hintY := rowY + d.meterInH + 6
		c.drawTracked(hint, bx, hintY, c.lhText(hint, 9.5, 400), hintSt, 0, 0)
	})
}

// trimFloat 把拍数（如 4、5、0.6667）格式化为简短小数。
func trimFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	}
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 3, 64), "0"), ".")
}

// meterCardClick 处理左侧「拍号」卡片内的点击（返回是否消费）。
func (a *App) meterCardClick(x, y, ys, bx, bw float32, d tbDims) bool {
	if y < ys || y > ys+d.hMeter {
		return false
	}
	a.ensureMeterInputs()
	for i := 0; i < 2; i++ {
		b := a.meterBoxes[i]
		if inRect(x, y, b.L-2, b.T-2, b.W()+4, b.H()+4) {
			a.meterFocus = i + 1
			a.meterInputs[i].selectAll()
			return true
		}
	}
	if a.meterFocus != 0 {
		a.meterBlur()
	}
	return true
}

// drawBarSelection 在谱面上高亮选中的小节（起始线加粗、整小节淡蓝底色）；拖拽中显示目标线。
// 必须在 drawField 的坐标系内调用（设计坐标）。
func (a *App) drawBarSelection(c *canvas, g stageGeom) {
	if a.selBar < 0 && a.barDrag == nil {
		return
	}
	bar := a.selBar + 1
	if bar < 1 {
		return
	}
	grid := c.snapRect(g.fieldL, g.bodyT, g.fieldW, g.bodyHState)
	c.r.PushClip(grid)
	yStart := g.fieldT + a.barLineLocalY(g, bar)
	yEnd := g.fieldT + a.barLineLocalY(g, bar+1)
	if yEnd < yStart {
		c.fillRaw(g.fieldL, yEnd, g.fieldW, yStart-yEnd, rgba(47, 164, 255, 0.10))
		c.fillRaw(g.fieldL, yEnd-1, g.fieldW, 1, rgba(47, 164, 255, 0.40))
	}
	c.fillRaw(g.fieldL, yStart-1, g.fieldW, 2, rgba(47, 164, 255, 0.85))
	if bd := a.barDrag; bd != nil && bd.moved {
		px := a.pxPerMs()
		yNew := g.fieldT + g.judgeY + float32((a.State.Now-bd.newEnd)*px)
		c.fillRaw(g.fieldL, yNew-1, g.fieldW, 2, rgba(255, 196, 81, 0.90))
	}
	c.r.PopClip()
}