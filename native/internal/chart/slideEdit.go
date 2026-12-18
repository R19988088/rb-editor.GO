package chart

import "math"

// SlideNodes 是 slide 的节点列表（含头）；没有路径时就只有头一个点。
func SlideNodes(n *MNote) []SlidePoint {
	if len(n.SlidePath) > 0 {
		return n.SlidePath
	}
	return []SlidePoint{{Lane: n.Lane, Time: n.Time}}
}

// AppendSlideNode 往路径末尾追加一段（时间不早于上一个点）；slide 不支持随机轨道。
func AppendSlideNode(n MNote, lane, time float64) MNote {
	base := SlideNodes(&n)
	path := append([]SlidePoint{}, base...)
	last := path[len(path)-1]
	t := math.Max(time, last.Time+1)
	path = append(path, SlidePoint{Lane: lane, Time: t})
	out := n
	out.Kind = KindSlide
	out.SlidePath = path
	to := path[len(path)-1]
	out.SlideTo = &to
	out.Random = Bool(false)
	return out
}

// RemoveSlideNode 删除第 index 个节点（0 是头）；删到只剩一个点就退回普通音符。
func RemoveSlideNode(n MNote, index int) MNote {
	base := SlideNodes(&n)
	if index < 0 || index >= len(base) || len(base) < 2 {
		return n
	}
	path := append([]SlidePoint{}, base...)
	path = append(path[:index], path[index+1:]...)
	head := path[0]
	out := n
	if len(path) < 2 {
		out.Kind = KindNote
		out.Lane = head.Lane
		out.Time = head.Time
		out.SlidePath = nil
		out.SlideTo = nil
		return out
	}
	out.Kind = KindSlide
	out.Lane = head.Lane
	out.Time = head.Time
	out.SlidePath = path
	to := path[len(path)-1]
	out.SlideTo = &to
	return out
}

// FindSlideNode 找离 (lane, time) 最近的节点下标（只在同一轨道上找；并列取靠后的）。
func FindSlideNode(n *MNote, lane, time, tolMs float64) int {
	path := SlideNodes(n)
	best := -1
	bestD := tolMs
	for i, p := range path {
		if p.Lane != lane {
			continue
		}
		d := math.Abs(p.Time - time)
		if d <= bestD {
			bestD = d
			best = i
		}
	}
	return best
}