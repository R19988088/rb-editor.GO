package chart

import (
	"math"
	"sort"
)

// UpsertBpm 新增或覆盖某个时间点的 BPM（±1ms 视为同一点）。
func UpsertBpm(events []BpmEvent, time, bpm float64) []BpmEvent {
	t := jsRound(time)
	v := round3(bpm)
	rest := make([]BpmEvent, 0, len(events)+1)
	for _, e := range events {
		if math.Abs(e.Time-t) > 1 {
			rest = append(rest, e)
		}
	}
	rest = append(rest, BpmEvent{Time: t, Bpm: v})
	sort.SliceStable(rest, func(a, b int) bool { return rest[a].Time < rest[b].Time })
	return rest
}

// RemoveBpmAt 删除某个时间点附近的 BPM 事件。
func RemoveBpmAt(events []BpmEvent, time, tol float64) []BpmEvent {
	out := make([]BpmEvent, 0, len(events))
	for _, e := range events {
		if math.Abs(e.Time-time) > tol {
			out = append(out, e)
		}
	}
	return out
}

const maxSafeInteger = 9007199254740991

// SetBpmTimeAt 拖动 BPM 线：改第 index 条事件的时间，不越过相邻事件（至少留 1ms），不允许为负。
func SetBpmTimeAt(events []BpmEvent, index int, time float64) []BpmEvent {
	if index < 0 || index >= len(events) {
		return events
	}
	type indexed struct {
		e BpmEvent
		i int
	}
	sorted := make([]indexed, len(events))
	for i, e := range events {
		sorted[i] = indexed{e: e, i: i}
	}
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].e.Time < sorted[b].e.Time })
	pos := -1
	for k, x := range sorted {
		if x.i == index {
			pos = k
			break
		}
	}
	if pos < 0 {
		return events
	}
	lo := 0.0
	if pos > 0 {
		lo = sorted[pos-1].e.Time + 1
	}
	hi := float64(maxSafeInteger)
	if pos+1 < len(sorted) {
		hi = sorted[pos+1].e.Time - 1
	}
	if lo > hi {
		return events
	}
	t := math.Max(lo, math.Min(hi, jsRound(time)))
	out := make([]BpmEvent, len(events))
	copy(out, events)
	out[index].Time = t
	return out
}

// BpmEventsFromChart 把谱面头里的 BPM + 事件表转成编辑器的 BPM 事件。
// 时间 0 的 BPM 事件与谱面头并存时以事件为准（v20 语料 Vairocana.rb：头 BPM=290，t=0 事件 BPM=145，
// 直到 28138ms 才切回 290；旧实现直接丢掉 t=0 事件导致开头 28 秒 BPM 变成 290）。
func BpmEventsFromChart(header float64, bpms []BpmEvent) []BpmEvent {
	h := 150.0
	if header > 0 {
		h = header
	}
	list := make([]BpmEvent, 0, len(bpms))
	for _, b := range bpms {
		if b.Bpm <= 0 {
			continue
		}
		if b.Time <= 0 {
			h = b.Bpm
			continue
		}
		list = append(list, b)
	}
	sort.SliceStable(list, func(a, b int) bool { return list[a].Time < list[b].Time })
	if len(list) > 0 && list[0].Time > 0 && list[0].Bpm == h {
		return list
	}
	out := make([]BpmEvent, 0, len(list)+1)
	out = append(out, BpmEvent{Time: 0, Bpm: h})
	out = append(out, list...)
	return out
}

// BpmRange 是 BPM 范围。
type BpmRange struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// BpmRangeFromCharts 从各难度谱面的 BPM 事件推导 BpmMin / BpmMax（没有音符的难度不算）。
func BpmRangeFromCharts(charts map[Difficulty]*ChartData) BpmRange {
	all := []*ChartData{}
	for _, d := range DIFFS {
		if c := charts[d]; c != nil {
			all = append(all, c)
		}
	}
	withNotes := []*ChartData{}
	for _, c := range all {
		if len(c.Notes) > 0 {
			withNotes = append(withNotes, c)
		}
	}
	use := withNotes
	if len(use) == 0 {
		use = all
	}
	minV := math.Inf(1)
	maxV := math.Inf(-1)
	for _, c := range use {
		for _, e := range c.BpmEvents {
			if !(e.Bpm > 0) {
				continue
			}
			if e.Bpm < minV {
				minV = e.Bpm
			}
			if e.Bpm > maxV {
				maxV = e.Bpm
			}
		}
	}
	if math.IsInf(minV, 0) || math.IsInf(maxV, 0) || math.IsNaN(minV) || math.IsNaN(maxV) {
		return BpmRange{Min: 150, Max: 150}
	}
	return BpmRange{Min: minV, Max: maxV}
}

// NearestBpm 找出离某个时间最近的 BPM 事件（并列取靠后的）。
func NearestBpm(events []BpmEvent, time, tol float64) *BpmEvent {
	var best *BpmEvent
	bestD := tol
	for i := range events {
		e := events[i]
		d := math.Abs(e.Time - time)
		if d <= bestD {
			bestD = d
			cp := e
			best = &cp
		}
	}
	return best
}