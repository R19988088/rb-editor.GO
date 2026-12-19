package chart

import "math"

// 谱面 offset（原生版新增）：谱面时间 0 对应的音频时间（毫秒）。
//
// RB 客户端播放时把音频起点固定后移 1500 ms（谱面时间 0 ↔ 音频 1500 ms），
// 但每张谱面实际从音频哪个时间开始是可以不同的（音频前奏长短、导出的对齐等）。
// 每个难度各存一份（ChartData.OffsetMS），缺省 1500；顶部难度页签上显示并用左右拖拽调整。
// .rb 格式没有这个字段：导出时把 (offset − 1500) 补进音符 / BPM / 滑动节点的时间。
const (
	// DefaultOffsetMS 是未设置时的谱面 offset（= RB 客户端固定提前量 1500 ms）。
	DefaultOffsetMS = 1500.0
	// MaxOffsetMS 是谱面 offset 可调上限（60 秒）。
	MaxOffsetMS = 60000.0
)

// ClampOffset 把谱面 offset 规整到 [0, MaxOffsetMS] 并取整到 1 ms。
func ClampOffset(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > MaxOffsetMS {
		return MaxOffsetMS
	}
	return math.Round(v)
}

// ChartOffset 返回谱面的 offset（谱面时间 0 对应的音频毫秒数）；未设置时返回默认 1500。
func ChartOffset(c *ChartData) float64 {
	if c == nil || c.OffsetMS == nil {
		return DefaultOffsetMS
	}
	v := *c.OffsetMS
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return DefaultOffsetMS
	}
	return ClampOffset(v)
}

// ShiftChart 返回把所有时间整体平移 delta 毫秒后的谱面副本（不改原谱面）。
// 导出时用：delta = 谱面 offset − 1500，让游戏里（客户端固定 1500 提前量）的对齐与编辑器一致。
func ShiftChart(c *ChartData, delta float64) *ChartData {
	if c == nil || delta == 0 || math.IsNaN(delta) {
		return c
	}
	out := *c
	if len(c.Notes) > 0 {
		out.Notes = make([]MNote, len(c.Notes))
		for i := range c.Notes {
			n := c.Notes[i]
			n.Time += delta
			if n.SlideTo != nil {
				p := *n.SlideTo
				p.Time += delta
				n.SlideTo = &p
			}
			if len(n.SlidePath) > 0 {
				sp := make([]SlidePoint, len(n.SlidePath))
				for k, pt := range n.SlidePath {
					pt.Time += delta
					sp[k] = pt
				}
				n.SlidePath = sp
			}
			out.Notes[i] = n
		}
	}
	if len(c.BpmEvents) > 0 {
		out.BpmEvents = make([]BpmEvent, len(c.BpmEvents))
		for i, ev := range c.BpmEvents {
			ev.Time += delta
			out.BpmEvents[i] = ev
		}
	}
	return &out
}
