package chart

import (
	"math"
	"sort"
)

// BoxRect 是框选矩形（场内 x 坐标）。
type BoxRect struct {
	X1       float64
	X2       float64
	FromTime float64
	ToTime   float64
}

// NotesInRect 框选音符：所有侧、主轨/上排都算，只要中心落在矩形内。
func NotesInRect(notes []MNote, rect BoxRect, layout LaneLayout) []MNote {
	xlo := math.Min(rect.X1, rect.X2)
	xhi := math.Max(rect.X1, rect.X2)
	tA := math.Min(rect.FromTime, rect.ToTime)
	tB := math.Max(rect.FromTime, rect.ToTime)
	out := []MNote{}
	for i := range notes {
		n := notes[i]
		x := NoteCenterX(&n, layout)
		if x < xlo || x > xhi {
			continue
		}
		if n.Time < tA || n.Time > tB {
			continue
		}
		out = append(out, n)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Time != out[b].Time {
			return out[a].Time < out[b].Time
		}
		if out[a].Side != out[b].Side {
			// JS localeCompare 默认英文序："blue" < "red"
			return out[a].Side < out[b].Side
		}
		return out[a].Lane < out[b].Lane
	})
	return out
}

// ChainRect 是 chain 框选矩形。
type ChainRect struct {
	Side     Side
	Top      bool
	X1       float64
	X2       float64
	FromTime float64
	ToTime   float64
}

// NoteCenterX 音符在场地里的横向中心。
func NoteCenterX(n *MNote, layout LaneLayout) float64 {
	if n.IsTop() {
		return TopLaneX(n.Side, int(n.Lane), layout)
	}
	return MainLaneX(n.Side, int(n.Lane), layout)
}

// ChainCandidates 框选 chain 候选：同一侧、同类轨道、落在矩形内的音符（左右各放宽半条轨道）。
func ChainCandidates(notes []MNote, rect ChainRect, layout LaneLayout) []MNote {
	xlo := math.Min(rect.X1, rect.X2) - MAINLANEW/2
	xhi := math.Max(rect.X1, rect.X2) + MAINLANEW/2
	tA := math.Min(rect.FromTime, rect.ToTime)
	tB := math.Max(rect.FromTime, rect.ToTime)
	out := []MNote{}
	for i := range notes {
		n := notes[i]
		if n.Side != rect.Side {
			continue
		}
		if rect.Top != n.IsTop() {
			continue
		}
		x := NoteCenterX(&n, layout)
		if x < xlo || x > xhi {
			continue
		}
		if n.Time < tA || n.Time > tB {
			continue
		}
		out = append(out, n)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Time != out[b].Time {
			return out[a].Time < out[b].Time
		}
		return out[a].Lane < out[b].Lane
	})
	return out
}