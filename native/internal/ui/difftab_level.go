package ui

import (
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// 顶部难度页签的「难度等级」显示与左右拖拽调整。
//
// 三个页签（Basic / Medium / Hard）显示的是各自的难度等级（1..12，来自 info 的 Levels）：
//   - 在页签上左右拖拽即可调整该难度的等级（每 8 px 调 1 级，钳到 1..12）；
//   - 没拖动（位移 < 3 px）仍按点击处理：切换难度。

const (
	diffDragThreshold float32 = 3 // 超过这个位移才算拖拽，否则算点击切难度
	diffLevelStepPx   float32 = 8 // 每 8 px 调 1 级难度
	diffLevelMin              = 1
	diffLevelMax              = 12
)

type diffDragState struct {
	idx      int     // 页签下标（diffLabels）
	startX   float32 // 按下时的鼠标 x
	orig     float64 // 按下时该难度的等级
	cur      float64 // 当前已应用到的等级
	dragging bool
}

// diffLevelValue 返回某个难度的等级（info.Levels，未设置 → 0）。
func (a *App) diffLevelValue(d chart.Difficulty) float64 {
	if a.project.meta.Info.Levels == nil {
		return 0
	}
	lv := a.project.meta.Info.Levels
	switch d {
	case chart.Basic:
		return lv.Basic
	case chart.Medium:
		return lv.Medium
	case chart.Hard:
		return lv.Hard
	case chart.Special:
		return lv.Special
	}
	return 0
}

// diffTabLevelText 返回难度页签上显示的等级文本（如「10」；未设置显示「0」）。
func (a *App) diffTabLevelText(d string) string {
	return jsNum(a.diffLevelValue(chart.Difficulty(d)))
}

// setDifficultyLevel 设置某个难度的等级（钳到 1..12，取整）。写回 info.Levels 并标 Dirty。
func (a *App) setDifficultyLevel(d chart.Difficulty, v float64) {
	v = math.Round(v)
	if v < diffLevelMin {
		v = diffLevelMin
	}
	if v > diffLevelMax {
		v = diffLevelMax
	}
	if a.diffLevelValue(d) == v {
		return
	}
	lv := rb.Levels{}
	if a.project.meta.Info.Levels != nil {
		lv = *a.project.meta.Info.Levels
	}
	switch d {
	case chart.Basic:
		lv.Basic = v
	case chart.Medium:
		lv.Medium = v
	case chart.Hard:
		lv.Hard = v
	case chart.Special:
		lv.Special = v
	}
	a.project.meta.Info.Levels = &lv
	a.State.Dirty = true
}

// diffTabMouseDown 难度页签按下：不立刻切难度，先记下起点；松手时没拖动才切。
func (a *App) diffTabMouseDown(idx int, x float32) {
	orig := a.diffLevelValue(chart.Difficulty(diffLabels[idx]))
	a.diffDrag = &diffDragState{idx: idx, startX: x, orig: orig, cur: orig}
}

// dragDiffLevel 难度页签拖拽中：按水平位移调该难度的等级（向右 = 加，每 8 px 一级）。
func (a *App) dragDiffLevel(x float32) {
	d := a.diffDrag
	if d == nil {
		return
	}
	dx := x - d.startX
	if !d.dragging {
		if dx > -diffDragThreshold && dx < diffDragThreshold {
			return
		}
		d.dragging = true
	}
	v := d.orig + math.Round(float64(dx/diffLevelStepPx))
	if v < diffLevelMin {
		v = diffLevelMin
	}
	if v > diffLevelMax {
		v = diffLevelMax
	}
	if v == d.cur {
		return
	}
	d.cur = v
	a.setDifficultyLevel(chart.Difficulty(diffLabels[d.idx]), v)
}

// diffTabMouseUp 难度页签松手：拖过就结束拖拽，没拖过就是点击 → 切换难度。
func (a *App) diffTabMouseUp() {
	d := a.diffDrag
	a.diffDrag = nil
	if d == nil || d.dragging {
		return
	}
	a.switchDifficulty(chart.Difficulty(diffLabels[d.idx]))
}
