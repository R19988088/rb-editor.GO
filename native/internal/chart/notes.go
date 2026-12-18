package chart

import "sort"

// TimeRange 是可见时间窗。
type TimeRange struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// NoteEnd 是音符占据的时间区间终点：长按看 longTime，slide 看路径末端。
func NoteEnd(n *MNote) float64 {
	if n.Kind == KindLong {
		return n.Time + n.GetLongTime()
	}
	if n.Kind == KindSlide {
		if len(n.SlidePath) > 0 {
			return max2(n.Time, n.SlidePath[len(n.SlidePath)-1].Time)
		}
		if n.SlideTo != nil {
			return max2(n.Time, n.SlideTo.Time)
		}
	}
	return n.Time
}

func max2(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// NoteVisible 判断音符是否落在（或跨过）可见时间窗里。
func NoteVisible(n *MNote, r TimeRange) bool {
	return NoteEnd(n) >= r.From && n.Time <= r.To
}

// HitEvent 是判定线打击音事件。
type HitEvent struct {
	Time float64 `json:"time"`
	Side Side    `json:"side"`
}

// HitEvents 每颗音符一次，slide 的每个节点（含末端）各一次，按时间稳定排序。
func HitEvents(notes []MNote) []HitEvent {
	out := make([]HitEvent, 0, len(notes))
	for i := range notes {
		n := &notes[i]
		out = append(out, HitEvent{Time: n.Time, Side: n.Side})
		for k := 1; k < len(n.SlidePath); k++ {
			out = append(out, HitEvent{Time: n.SlidePath[k].Time, Side: n.Side})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Time < out[b].Time })
	return out
}