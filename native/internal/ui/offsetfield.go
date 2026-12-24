package ui

import (
	"math"
	"time"

	"rbeditor/internal/chart"
)

// 右侧栏「谱面 offset」字段的交互：拖拽调值 + 双击编辑。
//
// 该字段是谱面 offset：当前难度谱面时间 0 对应的音频毫秒（默认 1500），
// 与「偏移补偿」叠加为有效音频偏移，参与编辑器播放/波形/时长、导出时间平移与演示模式。
//
//   - 在字段上按住左右拖拽：1px = 1ms（向右加=音频偏移变大，向左减，不设上下限，取整 ms），
//     整次拖拽合并成一步撤销；拖拽中不进入文本编辑；
//   - 在字段上双击：进入文本编辑并全选，输入数字后回车/失焦提交；
//   - 单击（没拖动）不进入编辑。

const (
	offDragThreshold float32 = 3 // 超过这个位移才算拖拽
	offDblClick              = 450 * time.Millisecond
	offDblClickSlop  float32 = 4
)

type offsetDragState struct {
	startX   float32
	orig     float64
	cur      float64
	dragging bool
	touched  bool // 本次拖拽是否已经记过撤销快照
}

type offsetClickInfo struct {
	at   time.Time
	x, y float32
}

// rpOffsetFieldDown 处理「谱面 offset」字段上的鼠标按下：
// 双击 → 进入文本编辑并全选；否则先记下起点，等 MouseMove 超过阈值才算拖拽调值。
func (a *App) rpOffsetFieldDown(x, y float32) {
	now := time.Now()
	if a.rpFocus >= 0 {
		a.rpCommitFocus()
	}
	near := math.Abs(float64(x-a.offClick.x)) <= float64(offDblClickSlop) &&
		math.Abs(float64(y-a.offClick.y)) <= float64(offDblClickSlop)
	if !a.offClick.at.IsZero() && now.Sub(a.offClick.at) <= offDblClick && near {
		// 双击：进入文本编辑并全选
		a.offClick = offsetClickInfo{}
		a.offDrag = nil
		a.rpFocus = rpChartOffsetIdx
		for _, in := range a.rpInputs {
			in.selDrag = false
		}
		a.rpInputs[rpChartOffsetIdx].selectAll()
		return
	}
	a.offClick = offsetClickInfo{}
	a.offDrag = &offsetDragState{startX: x, orig: a.State.Lead, cur: a.State.Lead}
}

// rpOffsetFieldUp 谱面 offset 字段松手：结束拖拽；没拖动的单击记下来（供双击判定）。
func (a *App) rpOffsetFieldUp(x, y float32) {
	d := a.offDrag
	a.offDrag = nil
	if d != nil && !d.dragging {
		a.offClick = offsetClickInfo{at: time.Now(), x: x, y: y}
	}
}

// dragOffsetField 谱面 offset 字段拖拽中：按水平位移调当前难度的音频 offset（1px = 1ms）。
func (a *App) dragOffsetField(x float32) {
	d := a.offDrag
	if d == nil {
		return
	}
	dx := x - d.startX
	if !d.dragging {
		if dx > -offDragThreshold && dx < offDragThreshold {
			return
		}
		d.dragging = true
	}
	v := chart.ClampOffset(d.orig + math.Round(float64(dx)))
	if v == d.cur {
		return
	}
	if !d.touched {
		a.touch("rpoffset", true)
		d.touched = true
	}
	d.cur = v
	a.setDifficultyOffset(a.State.Difficulty, v)
}
