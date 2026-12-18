package chart

import (
	"math"
	"sort"
)

// MeterEvent 是拍号分段：从第 Bar 小节（从 1 起）开始生效，拍号为 Num/Den。
// 默认全曲 4/4；只有显式改过的分段才会出现在列表里（按 Bar 升序、去重、去掉与上一段相同的项）。
type MeterEvent struct {
	Bar int `json:"bar"`
	Num int `json:"num"`
	Den int `json:"den"`
}

// 默认拍号 4/4。
const (
	DefaultMeterNum = 4
	DefaultMeterDen = 4
	MaxMeterValue   = 64
)

// normalizeMeters 过滤非法项、按小节排序、同小节后者覆盖、去掉与上一段等效的项。
func normalizeMeters(ms []MeterEvent) []MeterEvent {
	if len(ms) == 0 {
		return nil
	}
	evs := make([]MeterEvent, 0, len(ms))
	for _, m := range ms {
		if m.Bar < 1 || m.Num < 1 || m.Den < 1 || m.Num > MaxMeterValue || m.Den > MaxMeterValue {
			continue
		}
		evs = append(evs, m)
	}
	if len(evs) == 0 {
		return nil
	}
	sort.SliceStable(evs, func(a, b int) bool { return evs[a].Bar < evs[b].Bar })
	// 同小节保留最后一个
	uniq := evs[:0]
	for i := 0; i < len(evs); i++ {
		if i+1 < len(evs) && evs[i+1].Bar == evs[i].Bar {
			continue
		}
		uniq = append(uniq, evs[i])
	}
	out := make([]MeterEvent, 0, len(uniq))
	prevNum, prevDen := DefaultMeterNum, DefaultMeterDen
	for _, m := range uniq {
		if m.Num == prevNum && m.Den == prevDen {
			continue // 与上一段相同，冗余
		}
		out = append(out, m)
		prevNum, prevDen = m.Num, m.Den
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// MeterAt 返回第 bar 小节（从 1 起）生效的拍号分子/分母。
func MeterAt(meters []MeterEvent, bar int) (int, int) {
	num, den := DefaultMeterNum, DefaultMeterDen
	for _, m := range meters {
		if m.Bar <= bar && m.Num > 0 && m.Den > 0 {
			num, den = m.Num, m.Den
		}
	}
	return num, den
}

// BeatsPerBar 把拍号换算成拍数（以四分音符为一拍）：Num/Den 小节 = Num * 4 / Den 拍。
// 4/4 → 4，5/4 → 5，6/8 → 3，1/6 → 2/3。
func BeatsPerBar(num, den int) float64 {
	if num <= 0 || den <= 0 {
		return 4
	}
	return float64(num) * 4 / float64(den)
}

// SetMeter 返回把第 bar 小节（从 1 起）起的拍号改为 num/den 之后的新分段表。
// 改回 4/4 且与前后等效时对应事件会被自动清理。
func SetMeter(meters []MeterEvent, bar, num, den int) []MeterEvent {
	if bar < 1 {
		bar = 1
	}
	if num < 1 {
		num = 1
	}
	if num > MaxMeterValue {
		num = MaxMeterValue
	}
	if den < 1 {
		den = 1
	}
	if den > MaxMeterValue {
		den = MaxMeterValue
	}
	out := make([]MeterEvent, 0, len(meters)+1)
	replaced := false
	for _, m := range meters {
		if m.Bar == bar {
			out = append(out, MeterEvent{Bar: bar, Num: num, Den: den})
			replaced = true
		} else {
			out = append(out, m)
		}
	}
	if !replaced {
		if bar == 1 && num == DefaultMeterNum && den == DefaultMeterDen {
			return normalizeMeters(out)
		}
		out = append(out, MeterEvent{Bar: bar, Num: num, Den: den})
	}
	return normalizeMeters(out)
}

// barSpan 是一小节的拍区间（全局拍位置，以四分音符为一拍，从第一段 BPM 起点计）。
type barSpan struct {
	Bar       int
	Num, Den  int
	StartBeat float64
	EndBeat   float64
}

// barPlan 生成从第 1 小节起直到覆盖 limitBeat 的小节表（防御上限 200000 小节）。
func barPlan(meters []MeterEvent, limitBeat float64) []barSpan {
	out := make([]barSpan, 0, 64)
	cum := 0.0
	for bar := 1; bar <= 200000; bar++ {
		num, den := MeterAt(meters, bar)
		b := BeatsPerBar(num, den)
		out = append(out, barSpan{Bar: bar, Num: num, Den: den, StartBeat: cum, EndBeat: cum + b})
		cum += b
		if cum > limitBeat+1e-9 && bar > 1 {
			break
		}
	}
	return out
}

// beatsAtTime 返回 time 时刻对应的全局拍位置（第一段 BPM 起点前按 0 拍算）。
func beatsAtTime(events []BpmEvent, time float64) float64 {
	evs := gridEvents(events)
	origin := evs[0].Time
	if time <= origin {
		return 0
	}
	beats := 0.0
	for i := 0; i < len(evs); i++ {
		segStart := evs[i].Time
		if i == 0 {
			segStart = origin
		}
		segEnd := math.Inf(1)
		if i+1 < len(evs) {
			segEnd = evs[i+1].Time
		}
		bpm := evs[i].Bpm
		if !(bpm > 0) {
			bpm = 120
		}
		beatMs := 60000 / bpm
		end := math.Min(time, segEnd)
		if end > segStart {
			beats += (end - segStart) / beatMs
		}
		if time <= segEnd {
			break
		}
	}
	return beats
}

// timeAtBeat 返回全局拍位置 beat 对应的时间（beatsAtTime 的逆运算）。
func timeAtBeat(events []BpmEvent, beat float64) float64 {
	evs := gridEvents(events)
	origin := evs[0].Time
	beatAt := 0.0
	lastTime := origin
	lastBeat := 0.0
	lastBeatMs := 60000 / 120.0
	for i := 0; i < len(evs); i++ {
		segStart := evs[i].Time
		if i == 0 {
			segStart = origin
		}
		segEnd := math.Inf(1)
		if i+1 < len(evs) {
			segEnd = evs[i+1].Time
		}
		bpm := evs[i].Bpm
		if !(bpm > 0) {
			bpm = 120
		}
		beatMs := 60000 / bpm
		if i == 0 {
			lastTime, lastBeat, lastBeatMs = segStart, 0, beatMs
		}
		if math.IsInf(segEnd, 1) {
			return segStart + (beat-beatAt)*beatMs
		}
		span := (segEnd - segStart) / beatMs
		if beat <= beatAt+span+1e-9 {
			return segStart + (beat-beatAt)*beatMs
		}
		beatAt += span
		lastTime, lastBeat, lastBeatMs = segEnd, beatAt, beatMs
	}
	return lastTime + (beat-lastBeat)*lastBeatMs
}

// BarAtMeters 返回 time 所在的小节号（从 1 起），按拍号分段计算。
func BarAtMeters(events []BpmEvent, meters []MeterEvent, time float64) int {
	beats := beatsAtTime(events, time)
	if beats < 0 {
		beats = 0
	}
	cum := 0.0
	for bar := 1; bar <= 200000; bar++ {
		num, den := MeterAt(meters, bar)
		b := BeatsPerBar(num, den)
		if beats < cum+b-1e-9 {
			return bar
		}
		cum += b
	}
	return 200000
}

// BarStartBeat 返回第 bar 小节（从 1 起）起点的全局拍位置。
func BarStartBeat(meters []MeterEvent, bar int) float64 {
	if bar < 1 {
		bar = 1
	}
	cum := 0.0
	for b := 1; b < bar && b <= 200000; b++ {
		num, den := MeterAt(meters, b)
		cum += BeatsPerBar(num, den)
	}
	return cum
}

// BarStartTime 返回第 bar 小节（从 1 起）起点的时间。
func BarStartTime(events []BpmEvent, meters []MeterEvent, bar int) float64 {
	return timeAtBeat(events, BarStartBeat(meters, bar))
}

// StretchBarAmount 把时间 t 映射到「第 barIndex 小节（从 0 起）被拉伸到 newEnd 时刻」之后的新时间：
// 小节内按比例缩放；小节之后整体平移；小节之前不动。
func stretchMap(t, s, e, newE float64) float64 {
	if t <= s {
		return t
	}
	if t < e {
		ratio := (newE - s) / (e - s)
		return s + (t-s)*ratio
	}
	return t + (newE - e)
}

// StretchBar 把第 barIndex 小节（从 0 起）的结束小节线拉到 newEnd：
//   - 该小节内音符（起点/长按时长/slide 节点）按比例缩放；
//   - 之后的小节与音符整体平移 delta；
//   - BPM 事件：小节内重算为单一 BPM（拍数*60000/新时长），小节结束处恢复原来的 BPM，
//     之后的事件与音符一起平移，保证后续网格与音符仍然对齐。
//
// 返回新的音符、BPM 事件与是否成功；入参不会被修改。
func StretchBar(notes []MNote, bpms []BpmEvent, meters []MeterEvent, barIndex int, newEnd float64) ([]MNote, []BpmEvent, bool) {
	if barIndex < 0 {
		return notes, bpms, false
	}
	num, den := MeterAt(meters, barIndex+1)
	beats := BeatsPerBar(num, den)
	s := BarStartTime(bpms, meters, barIndex+1)
	e := BarStartTime(bpms, meters, barIndex+2)
	if !(e > s) || math.IsNaN(newEnd) || math.IsInf(newEnd, 0) {
		return notes, bpms, false
	}
	if newEnd < s+20 {
		newEnd = s + 20
	}
	if math.Abs(newEnd-e) < 1e-6 {
		return notes, bpms, true
	}
	oldDur := e - s
	ratio := (newEnd - s) / oldDur
	delta := newEnd - e

	// 新 BPM：该小节拍数 / 新时长；结束处恢复小节后面的原 BPM
	newBpm := math.Round(beats*60000/ (newEnd-s)*1000) / 1000
	if newBpm < 1 {
		newBpm = 1
	}
	afterBpm := BpmAt(bpms, e+1e-3)
	evs := gridEvents(bpms)
	outB := make([]BpmEvent, 0, len(evs)+2)
	for _, ev := range evs {
		if ev.Time < s-0.5 {
			outB = append(outB, ev)
		}
	}
	outB = append(outB, BpmEvent{Time: s, Bpm: newBpm})
	outB = append(outB, BpmEvent{Time: newEnd, Bpm: afterBpm})
	for _, ev := range evs {
		if ev.Time > e+0.5 {
			outB = append(outB, BpmEvent{Time: ev.Time + delta, Bpm: ev.Bpm})
		}
	}
	outB = normalizeBpm(outB)

	outN := make([]MNote, len(notes))
	for i := range notes {
		n := cloneNoteDeep(notes[i])
		nt := stretchMap(n.Time, s, e, newEnd)
		// 浮点误差清理：保持 0.01ms 精度以内不引入噪声
		nt = math.Round(nt*1000) / 1000
		if n.LongTime != nil {
			end := stretchMap(n.Time+*n.LongTime, s, e, newEnd)
			nl := math.Round((end-nt)*1000) / 1000
			if nl < 0 {
				nl = 0
			}
			n.LongTime = Num(nl)
		}
		n.Time = nt
		if n.SlideTo != nil {
			p := *n.SlideTo
			p.Time = math.Round(stretchMap(p.Time, s, e, newEnd)*1000) / 1000
			n.SlideTo = &p
		}
		if len(n.SlidePath) > 0 {
			for j := range n.SlidePath {
				n.SlidePath[j].Time = math.Round(stretchMap(n.SlidePath[j].Time, s, e, newEnd)*1000) / 1000
			}
		}
		_ = ratio
		outN[i] = n
	}
	return outN, outB, true
}

// normalizeBpm 排序、合并同一时间点（后者覆盖），并去掉与上一段相同的相邻项。
func normalizeBpm(evs []BpmEvent) []BpmEvent {
	sort.SliceStable(evs, func(a, b int) bool { return evs[a].Time < evs[b].Time })
	out := make([]BpmEvent, 0, len(evs))
	for i := 0; i < len(evs); i++ {
		if i+1 < len(evs) && math.Abs(evs[i+1].Time-evs[i].Time) < 0.5 {
			continue // 同一时间点保留最后一个
		}
		if len(out) > 0 && math.Abs(evs[i].Bpm-out[len(out)-1].Bpm) < 1e-9 && evs[i].Time > out[len(out)-1].Time {
			// 与上一段 BPM 相同：若上一段就是这个值则冗余（保留首事件，避免空表）
			// 注意：保留时间点会在后续被再次拉伸时当作分段边界，这里直接丢弃不会改变时间↔拍映射。
			continue
		}
		out = append(out, evs[i])
	}
	return out
}

// cloneNoteDeep 深拷贝一颗音符（chart 包内部用，避免依赖 ui 的 cloneNote）。
func cloneNoteDeep(n MNote) MNote {
	out := n
	if n.LongTime != nil {
		out.LongTime = Num(*n.LongTime)
	}
	if n.SlideTo != nil {
		p := *n.SlideTo
		out.SlideTo = &p
	}
	if n.SlidePath != nil {
		out.SlidePath = append([]SlidePoint(nil), n.SlidePath...)
	}
	return out
}