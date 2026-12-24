package rb

import (
	"math"
	"math/rand"
	"sort"

	"rbeditor/internal/chart"
)

// 随机轨道分配：1P/2P 共用同一套按时间生成的随机结果；链/长按/slide 整段占轨。

func mulberry32(a uint32) func() float64 {
	return func() float64 {
		a += 0x6d2b79f5
		t := a
		t = (t ^ (t >> 15)) * (1 | t)
		t = (t + (t^(t>>7))*(61|t)) ^ t
		return float64(t^(t>>14)) / 4294967296
	}
}

func spanOf(n *chart.MNote) float64 {
	return math.Max(120, chart.NoteEnd(n)-n.Time+120)
}

const (
	lanes = 7
	edge  = 40.0
)

type busySpan struct {
	lane  int
	start float64
	end   float64
}

func conflictsOf(busy []busySpan, start, end float64) [lanes]int {
	var conflicts [lanes]int
	for _, b := range busy {
		if start < b.end && end > b.start {
			conflicts[b.lane]++
		}
	}
	return conflicts
}

func pickLane(busy []busySpan, start, end float64, rnd func() float64) int {
	conflicts := conflictsOf(busy, start, end)
	minConflict := conflicts[0]
	for l := 1; l < lanes; l++ {
		if conflicts[l] < minConflict {
			minConflict = conflicts[l]
		}
	}
	candidates := make([]int, 0, lanes)
	for l := 0; l < lanes; l++ {
		if conflicts[l] == minConflict {
			candidates = append(candidates, l)
		}
	}
	idx := int(math.Floor(rnd()*float64(len(candidates)))) % len(candidates)
	return candidates[idx]
}

type lanePart struct {
	busy  []busySpan
	start float64
	end   float64
}

func pickLaneAcross(parts []lanePart, rnd func() float64) int {
	var conflicts [lanes]int
	for _, p := range parts {
		c := conflictsOf(p.busy, p.start, p.end)
		for l := 0; l < lanes; l++ {
			conflicts[l] += c[l]
		}
	}
	minConflict := conflicts[0]
	for l := 1; l < lanes; l++ {
		if conflicts[l] < minConflict {
			minConflict = conflicts[l]
		}
	}
	candidates := make([]int, 0, lanes)
	for l := 0; l < lanes; l++ {
		if conflicts[l] == minConflict {
			candidates = append(candidates, l)
		}
	}
	idx := int(math.Floor(rnd()*float64(len(candidates)))) % len(candidates)
	return candidates[idx]
}

func timeRng(seed int, time float64, slot int) func() float64 {
	h := uint32(int32(seed)) ^ (uint32(int32(jsRound(time))) * 0x9e3779b1) ^ (uint32(int32(slot+1)) * 0x85ebca6b)
	h = (h ^ (h >> 16)) * 0x7feb352d
	h = (h ^ (h >> 15)) * 0x846ca68b
	h ^= h >> 16
	return mulberry32(h)
}

// PickFreeLane 给一颗新音符挑一条没被占用的轨道（长按/音符/slide 都算占用）。
func PickFreeLane(notes []chart.MNote, side chart.Side, time float64, rnd func() float64) int {
	if rnd == nil {
		rnd = rand.Float64
	}
	busy := make([]busySpan, 0)
	for i := range notes {
		n := &notes[i]
		if n.Side != side {
			continue
		}
		start := n.Time - edge
		end := n.Time + spanOf(n)
		if end < time-edge*2 || start > time+edge*2 {
			continue
		}
		busy = append(busy, busySpan{lane: int(math.Trunc(n.Lane)), start: start, end: end})
	}
	return pickLane(busy, time-edge, time+edge, rnd)
}

type randomUnit struct {
	time      float64
	noteIDs   []string
	start     float64
	end       float64
	chainSpan *[2]float64
}

type chainInfo struct {
	side    chart.Side
	members []*chart.MNote
	start   float64
	end     float64
}

// AssignRandomLanes 给随机音符分配轨道（同 seed / 时间 / 配对序号 → 同一随机序列）。
// 注意：链里有固定成员时会把整条链都吸到第一个固定成员的轨道上（旧版 JS 语义，oracle 钉死）。
// v20 谱面链成员各自带明确轨道（如 Giant Strength / Snow Eagle 一链跨多轨），导入走下面带 keepFixed 的版本。
func AssignRandomLanes(notes []chart.MNote, seed int, chains [][]string) []chart.MNote {
	return assignRandomLanes(notes, seed, chains, false)
}

// AssignRandomLanesKeepFixedChains 与 AssignRandomLanes 相同，但链里已固定（非随机）的成员保留各自轨道，
// 只把链内随机成员拉到第一个固定成员的轨道上。
func AssignRandomLanesKeepFixedChains(notes []chart.MNote, seed int, chains [][]string) []chart.MNote {
	return assignRandomLanes(notes, seed, chains, true)
}

func assignRandomLanes(notes []chart.MNote, seed int, chains [][]string, keepFixed bool) []chart.MNote {
	out := make([]chart.MNote, len(notes))
	for i, n := range notes {
		cp := n
		if cp.IsTop() {
			cp.Random = chart.Bool(false)
		}
		out[i] = cp
	}
	byID := make(map[string]*chart.MNote, len(out))
	for i := range out {
		byID[out[i].ID] = &out[i]
	}
	busy := map[chart.Side][]busySpan{chart.SideRed: {}, chart.SideBlue: {}}

	inChain := map[string]bool{}
	var chainInfos []chainInfo
	for _, group := range chains {
		for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
			members := make([]*chart.MNote, 0, len(group))
			for _, id := range group {
				if n, ok := byID[id]; ok && n.Side == side {
					members = append(members, n)
				}
			}
			if len(members) < 2 {
				continue
			}
			sort.SliceStable(members, func(a, b int) bool { return members[a].Time < members[b].Time })
			for _, m := range members {
				inChain[m.ID] = true
			}
			last := members[len(members)-1]
			chainInfos = append(chainInfos, chainInfo{
				side:    side,
				members: members,
				start:   members[0].Time - edge,
				end:     last.Time + spanOf(last) + edge,
			})
		}
	}

	// 固定轨道的非链音符先占位
	for i := range out {
		n := &out[i]
		if n.IsRandom() || inChain[n.ID] {
			continue
		}
		busy[n.Side] = append(busy[n.Side], busySpan{lane: int(math.Trunc(n.Lane)), start: n.Time - edge, end: n.Time + spanOf(n)})
	}

	units := make([]randomUnit, 0)

	// 链：有固定成员就跟固定轨；全随机链作为整体参与配对
	for _, info := range chainInfos {
		var fixed *chart.MNote
		for _, m := range info.members {
			if !m.IsRandom() {
				fixed = m
				break
			}
		}
		if fixed != nil {
			lane := fixed.Lane
			for _, m := range info.members {
				if m.IsRandom() || !keepFixed {
					m.Lane = lane
				}
				busy[info.side] = append(busy[info.side], busySpan{lane: int(math.Trunc(m.Lane)), start: m.Time - edge, end: m.Time + spanOf(m)})
			}
			busy[info.side] = append(busy[info.side], busySpan{lane: int(math.Trunc(lane)), start: info.start, end: info.end})
			continue
		}
		ids := make([]string, len(info.members))
		for i, m := range info.members {
			ids[i] = m.ID
		}
		span := [2]float64{info.start, info.end}
		units = append(units, randomUnit{
			time:      jsRound(info.members[0].Time),
			noteIDs:   ids,
			start:     info.start,
			end:       info.end,
			chainSpan: &span,
		})
	}

	// 其余随机单音符（slide 不参与随机重排）
	for i := range out {
		n := &out[i]
		if !n.IsRandom() || inChain[n.ID] || n.Kind == chart.KindSlide {
			continue
		}
		units = append(units, randomUnit{
			time:    jsRound(n.Time),
			noteIDs: []string{n.ID},
			start:   n.Time - edge,
			end:     n.Time + spanOf(n),
		})
	}

	type timeGroup struct {
		red  []*randomUnit
		blue []*randomUnit
	}
	byTime := map[float64]*timeGroup{}
	for i := range units {
		u := &units[i]
		side := byID[u.noteIDs[0]].Side
		g, ok := byTime[u.time]
		if !ok {
			g = &timeGroup{}
			byTime[u.time] = g
		}
		if side == chart.SideRed {
			g.red = append(g.red, u)
		} else {
			g.blue = append(g.blue, u)
		}
	}
	times := make([]float64, 0, len(byTime))
	for tt := range byTime {
		times = append(times, tt)
	}
	sort.Float64s(times)
	if seed == 0 {
		seed = 1
	}
	for _, tt := range times {
		g := byTime[tt]
		for _, list := range [][]*randomUnit{g.red, g.blue} {
			sort.SliceStable(list, func(a, b int) bool {
				if list[a].start != list[b].start {
					return list[a].start < list[b].start
				}
				if list[a].end != list[b].end {
					return list[a].end < list[b].end
				}
				return list[a].noteIDs[0] < list[b].noteIDs[0]
			})
		}
		slotCount := len(g.red)
		if len(g.blue) > slotCount {
			slotCount = len(g.blue)
		}
		for slot := 0; slot < slotCount; slot++ {
			var red, blue *randomUnit
			if slot < len(g.red) {
				red = g.red[slot]
			}
			if slot < len(g.blue) {
				blue = g.blue[slot]
			}
			rnd := timeRng(seed, tt, slot)
			parts := make([]lanePart, 0, 2)
			if red != nil {
				parts = append(parts, lanePart{busy: busy[chart.SideRed], start: red.start, end: red.end})
			}
			if blue != nil {
				parts = append(parts, lanePart{busy: busy[chart.SideBlue], start: blue.start, end: blue.end})
			}
			lane := pickLaneAcross(parts, rnd)
			for _, unit := range []*randomUnit{red, blue} {
				if unit == nil {
					continue
				}
				side := byID[unit.noteIDs[0]].Side
				for _, id := range unit.noteIDs {
					n := byID[id]
					n.Lane = float64(lane)
					busy[side] = append(busy[side], busySpan{lane: lane, start: n.Time - edge, end: n.Time + spanOf(n)})
				}
				if unit.chainSpan != nil {
					busy[side] = append(busy[side], busySpan{lane: lane, start: unit.chainSpan[0], end: unit.chainSpan[1]})
				}
			}
		}
	}
	return out
}