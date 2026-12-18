package chart

import "math"

// 纯几何常量与时间↔像素换算。
const (
	BPM        = 175
	BEATMS     = 60000.0 / BPM
	PXPERBEAT  = 76.0
	PXPERMS    = PXPERBEAT / BEATMS
	JUDGEGAP   = 62.0
	HEADERH    = 48.0
	PAD        = 14.0
	RULERW     = 52.0
	MAINLANEW  = 48.0
	TOPLANEW   = 48.0
	TOPGAP     = 0.0
	GUTTERW    = 84.0
	SIDEW      = MAINLANEW*7 + TOPGAP + TOPLANEW*3
	FIELDW     = PAD*2 + RULERW + SIDEW*2 + GUTTERW
)

// LaneLayout 是轨道显示布局：classic 为现有布局，split 为 TOP 0123 TOP 456 TOP。
type LaneLayout string

const (
	LayoutClassic LaneLayout = "classic"
	LayoutSplit   LaneLayout = "split"
)

// LaneCell 是单侧轨道格子。
type LaneCell struct {
	K string // "top" | "lane" | "gap"
	I int    // 仅 top / lane 有效
}

// SideX 是单侧左边缘的 x。
func SideX(side Side) float64 {
	if side == SideRed {
		return PAD + RULERW
	}
	return PAD + RULERW + SIDEW + GUTTERW
}

// LaneCellWidth 是格子宽度。
func LaneCellWidth(c LaneCell) float64 {
	switch c.K {
	case "gap":
		return TOPGAP
	case "top":
		return TOPLANEW
	default:
		return MAINLANEW
	}
}

// LaneCells 返回一侧从左到右的轨道格子。
func LaneCells(side Side, layout LaneLayout) []LaneCell {
	if layout == LayoutSplit {
		out := []LaneCell{{K: "top", I: 0}}
		for i := 0; i <= 3; i++ {
			out = append(out, LaneCell{K: "lane", I: i})
		}
		out = append(out, LaneCell{K: "top", I: 1})
		for i := 4; i <= 6; i++ {
			out = append(out, LaneCell{K: "lane", I: i})
		}
		out = append(out, LaneCell{K: "top", I: 2})
		return out
	}
	if side == SideRed {
		out := []LaneCell{{K: "top", I: 0}, {K: "top", I: 1}, {K: "top", I: 2}, {K: "gap"}}
		for i := 0; i <= 6; i++ {
			out = append(out, LaneCell{K: "lane", I: i})
		}
		return out
	}
	out := make([]LaneCell, 0, 11)
	for i := 0; i <= 6; i++ {
		out = append(out, LaneCell{K: "lane", I: i})
	}
	out = append(out, LaneCell{K: "gap"}, LaneCell{K: "top", I: 0}, LaneCell{K: "top", I: 1}, LaneCell{K: "top", I: 2})
	return out
}

func laneX(side Side, kind string, index int, layout LaneLayout) float64 {
	x := SideX(side)
	for _, c := range LaneCells(side, layout) {
		w := LaneCellWidth(c)
		if c.K == kind && c.I == index {
			return x + w/2
		}
		x += w
	}
	return x
}

// MainLaneX 是主轨道 0–6 的中心 x。
func MainLaneX(side Side, lane int, layout LaneLayout) float64 {
	return laneX(side, "lane", lane, layout)
}

// TopLaneX 是上排 0–2 的中心 x。
func TopLaneX(side Side, idx int, layout LaneLayout) float64 {
	return laneX(side, "top", idx, layout)
}

// zoom 是手动缩放（1 = 100%，夹在 0.25–4）。
var zoom = 1.0

// SetZoom 设置缩放。
func SetZoom(z float64) { zoom = math.Min(4, math.Max(0.25, z)) }

// GetZoom 返回当前缩放。
func GetZoom() float64 { return zoom }

// PxPerMs 返回当前缩放下的 毫秒→像素。
func PxPerMs() float64 { return (PXPERBEAT * zoom) / BEATMS }

// YFor 返回时间 → 屏幕 y（judgeY 为判定线 y，now 为播放头时间）。
func YFor(time, judgeY, now float64) float64 {
	return judgeY - (time-now)*PxPerMs()
}