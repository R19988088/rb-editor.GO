package chart

import (
	"math"
	"sort"
	"strconv"
)

// GridLine 是一条网格线。
type GridLine struct {
	Y    float64
	Kind string // "bar" | "beat" | "sub"
	Key  string
}

// GridBar 是小节线。
type GridBar struct {
	Y   float64
	Num int
}

// GridOptions 是 buildGrid 的入参。
type GridOptions struct {
	Events  []BpmEvent
	Meters  []MeterEvent // 拍号分段（为空 = 全曲 4/4）
	Quant   float64
	Zoom    float64
	From    float64
	To      float64
	JudgeY  float64
	PxPerMs float64
	EndTime float64
}

// GridResult 是 buildGrid 的返回值。
type GridResult struct {
	Lines []GridLine
	Bars  []GridBar
}

func gridEvents(events []BpmEvent) []BpmEvent {
	if len(events) == 0 {
		return []BpmEvent{{Time: 0, Bpm: 175}}
	}
	evs := make([]BpmEvent, len(events))
	copy(evs, events)
	sort.SliceStable(evs, func(a, b int) bool { return evs[a].Time < evs[b].Time })
	return evs
}

// BuildGrid 生成网格线和小节线（纯函数）。拍号分段通过 o.Meters 传入，为空时等价于全曲 4/4。
func BuildGrid(o GridOptions) GridResult {
	lines := []GridLine{}
	bars := []GridBar{}
	events := gridEvents(o.Events)
	meters := normalizeMeters(o.Meters)

	q := o.Quant
	if !(q > 0) {
		q = 16
	}
	stepBeats := 4 / q
	pxStep := stepBeats * PXPERBEAT * o.Zoom
	stride := math.Max(1, math.Ceil(5/math.Max(pxStep, 0.001)))
	step := stepBeats * stride

	origin := events[0].Time
	end := math.Max(o.EndTime, 1000)
	from := math.Max(origin-1, o.From)
	to := math.Min(end, o.To)
	if to <= from {
		return GridResult{Lines: lines, Bars: bars}
	}

	// 小节表：覆盖到 to 时刻之后的若干小节，用于把「全局拍位置」映射成小节号。
	totalBeats := beatsAtTime(events, to)
	plan := barPlan(meters, totalBeats+BeatsPerBar(DefaultMeterNum, DefaultMeterDen)*2+1)
	barAtBeat := func(k float64) int {
		// 二分查找 k 所在/恰好落在的小节起点
		lo, hi := 0, len(plan)-1
		for lo <= hi {
			mid := (lo + hi) / 2
			d := k - plan[mid].StartBeat
			if math.Abs(d) < 1e-6 {
				return plan[mid].Bar
			}
			if d < 0 {
				hi = mid - 1
			} else {
				lo = mid + 1
			}
		}
		return 0
	}

	seenBars := map[int]bool{}
	beatAt := 0.0
	appendBar := func(num int, y float64) {
		if num <= 0 || seenBars[num] {
			return
		}
		seenBars[num] = true
		bars = append(bars, GridBar{Y: y, Num: num})
	}

	for i := 0; i < len(events); i++ {
		segStart := events[i].Time
		if i == 0 {
			segStart = origin
		}
		segEnd := math.Inf(1)
		if i+1 < len(events) {
			segEnd = events[i+1].Time
		}
		bpm := events[i].Bpm
		if !(bpm > 0) {
			bpm = 120
		}
		beatMs := 60000 / bpm

		if segStart < to && segEnd > from {
			k0 := math.Max(beatAt, math.Ceil((beatAt-1e-9)/step)*step)
			for k := k0; ; k += step {
				t := segStart + (k-beatAt)*beatMs
				if t >= segEnd || t > to {
					break
				}
				if t < from {
					continue
				}
				y := o.JudgeY - t*o.PxPerMs
				barNum := barAtBeat(k)
				isBar := barNum > 0
				isBeat := math.Abs(k-jsRound(k)) < 1e-6
				kind := "sub"
				if isBar {
					kind = "bar"
				} else if isBeat {
					kind = "beat"
				}
				lines = append(lines, GridLine{
					Y:    y,
					Kind: kind,
					Key:  "s" + strconv.Itoa(i) + "-" + strconv.FormatFloat(jsRound(k*1000), 'f', 0, 64),
				})
				if isBar {
					appendBar(barNum, y)
				}
				// 防御：极端参数下避免浮点死循环（正常网格不会触发）
				if k+step == k {
					break
				}
			}
		}

		if math.IsInf(segEnd, 1) {
			break
		}
		beatAt += (segEnd - segStart) / beatMs
	}

	// 小节线兜底：非 4/4 拍号或大步长跳线时，格点循环可能跨过小节线，这里单独补齐。
	for _, b := range plan {
		if b.StartBeat > totalBeats+1e-6 {
			break
		}
		if seenBars[b.Bar] {
			continue
		}
		t := timeAtBeat(events, b.StartBeat)
		if t < from || t > to {
			continue
		}
		y := o.JudgeY - t*o.PxPerMs
		appendBar(b.Bar, y)
		lines = append(lines, GridLine{Y: y, Kind: "bar", Key: "b" + strconv.Itoa(b.Bar)})
	}

	// 统一按时间从早到晚（y 从大到小，即屏幕从下到上）排序，保证绘制顺序稳定。
	sort.SliceStable(lines, func(a, b int) bool { return lines[a].Y > lines[b].Y })
	sort.SliceStable(bars, func(a, b int) bool { return bars[a].Y > bars[b].Y })
	return GridResult{Lines: lines, Bars: bars}
}

// BarAt 返回某个时间点在第几小节（从第一个 BPM 事件起算，默认 4/4 拍）。
func BarAt(events []BpmEvent, time float64) int {
	return BarAtMeters(events, nil, time)
}