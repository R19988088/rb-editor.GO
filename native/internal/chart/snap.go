package chart

import (
	"math"
	"sort"
)

func sortBpm(events []BpmEvent) []BpmEvent {
	evs := make([]BpmEvent, len(events))
	copy(evs, events)
	sort.SliceStable(evs, func(a, b int) bool { return evs[a].Time < evs[b].Time })
	return evs
}

// BpmAt 取某个时间点生效的 BPM（分段查找，未命中用第一段；空事件回退 150）。
func BpmAt(events []BpmEvent, time float64) float64 {
	if len(events) == 0 {
		return 150
	}
	sorted := sortBpm(events)
	bpm := sorted[0].Bpm
	if bpm == 0 {
		bpm = 150
	}
	for _, ev := range sorted {
		if ev.Time <= time+1e-6 && ev.Bpm > 0 {
			bpm = ev.Bpm
		} else if ev.Time > time+1e-6 {
			break
		}
	}
	return bpm
}

// SnapStepMs 是吸附步长（毫秒）：1/quant 小节 = 4/quant 拍。
func SnapStepMs(events []BpmEvent, time float64, quant float64) float64 {
	bpm := BpmAt(events, time)
	q := 16.0
	if quant > 0 {
		q = quant
	}
	return (60000 / bpm) * (4 / q)
}

// GridOrigin 是格点原点：第一段 BPM 的起点。
func GridOrigin(events []BpmEvent) float64 {
	if len(events) == 0 {
		return 0
	}
	lo := math.Inf(1)
	for _, e := range events {
		if e.Time < lo {
			lo = e.Time
		}
	}
	return lo
}

// SnapTime 把时间吸附到最近的格点（以第一段 BPM 的起点为原点）。
func SnapTime(events []BpmEvent, time float64, quant float64) float64 {
	step := SnapStepMs(events, time, quant)
	origin := GridOrigin(events)
	return origin + jsRound((time-origin)/step)*step
}