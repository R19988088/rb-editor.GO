package rb

import (
	"fmt"
	"sort"
	"strconv"

	"rbeditor/internal/chart"
)

// EXTRA_FLAGS_MASK 是编辑器不管理、但要原样回写的 flags 位（0x02 / 0x40 / 0x80）。
const EXTRA_FLAGS_MASK = 0xc2

// ChartToNotes 把解析出来的 RBFF 谱面转成编辑器内部模型。
func ChartToNotes(c *RbChart, seed int) []chart.MNote {
	noMainLanes := c.Version <= 11
	randomOf := func(n *RbNote) bool {
		if n.IsTop == 1 {
			return false
		}
		if noMainLanes {
			return true
		}
		return n.Position > 6
	}

	type seg struct{ seg, lane, time int }
	segsByNote := map[int][]seg{}
	for _, s := range c.Slides {
		segsByNote[s.Number] = append(segsByNote[s.Number], seg{s.Seg, s.Lane, s.Time})
	}

	out := make([]chart.MNote, 0, len(c.Notes))
	for i := range c.Notes {
		n := &c.Notes[i]
		top := n.IsTop == 1
		isRandom := randomOf(n)
		kind := chart.KindNote
		if n.Type == 1 && n.LongTime > 0 {
			kind = chart.KindLong
		} else if n.Type == 2 {
			kind = chart.KindSlide
		}
		hit := n.HitTime
		extraFlags := n.Flags & EXTRA_FLAGS_MASK
		lane := float64(n.Position)
		if isRandom {
			lane = 0
		}
		item := chart.MNote{
			ID:       "n" + strconv.Itoa(n.Number),
			Side:     chart.SideRed,
			Lane:     lane,
			Top:      chart.Bool(top),
			Time:     float64(hit),
			Kind:     kind,
			LongTime: chart.Num(float64(n.LongTime)),
			Vo:       chart.Bool(n.VoFlag == 2),
			Plain:    chart.Bool(n.Flags&0x01 != 0),
			Random:   chart.Bool(isRandom),
		}
		if n.Color != 0 {
			item.Side = chart.SideBlue
		}
		if n.FlyTime != 0 {
			item.Fly = chart.Num(float64(n.FlyTime))
		}
		if n.SameTimeReflects != 0 || extraFlags != 0 {
			item.Raw = &chart.NoteRaw{SameTimeReflects: n.SameTimeReflects, ExtraFlags: extraFlags}
		}
		if kind == chart.KindSlide {
			segs := append([]seg{}, segsByNote[n.Number]...)
			sort.SliceStable(segs, func(a, b int) bool { return segs[a].seg < segs[b].seg })
			startLane := 0
			if n.Position <= 6 {
				startLane = n.Position
			} else if len(segs) > 0 {
				startLane = segs[0].lane
			}
			lead := hit - n.StartTime
			path := make([]chart.SlidePoint, 0, 1+len(segs))
			path = append(path, chart.SlidePoint{Lane: float64(startLane), Time: float64(n.StartTime + lead)})
			for _, s := range segs {
				path = append(path, chart.SlidePoint{Lane: float64(s.lane), Time: float64(s.time + lead)})
			}
			if len(path) >= 2 {
				item.SlidePath = path
				to := path[len(path)-1]
				item.SlideTo = &to
				item.Lane = float64(startLane)
				item.Random = chart.Bool(false)
			}
		}
		out = append(out, item)
	}
	return AssignRandomLanes(out, seed, ChartChains(c))
}

// ChartChains 把 RBFF 的 chain 块（flags & 0x08）转成分组。
func ChartChains(c *RbChart) [][]string {
	nextOf := map[int]int{}
	hasPrev := map[int]bool{}
	for i := range c.Notes {
		n := &c.Notes[i]
		if n.Chain == nil {
			continue
		}
		if n.Chain.Last != 0xffff {
			hasPrev[n.Number] = true
		}
		if n.Chain.Next != 0xffff {
			nextOf[n.Number] = n.Chain.Next
		}
	}
	groups := [][]string{}
	seen := map[int]bool{}
	for i := range c.Notes {
		n := &c.Notes[i]
		if n.Chain == nil || seen[n.Number] || hasPrev[n.Number] {
			continue
		}
		group := []string{}
		cur := n.Number
		hasCur := true
		for hasCur && !seen[cur] {
			seen[cur] = true
			group = append(group, "n"+strconv.Itoa(cur))
			nxt, ok := nextOf[cur]
			cur, hasCur = nxt, ok
		}
		if len(group) >= 2 {
			groups = append(groups, group)
		}
	}
	return groups
}

// MarkSim 同侧同时押：同一侧、同一时间（±1ms）有 2 个以上音符。
func MarkSim(notes []chart.MNote) []chart.MNote {
	counts := map[string]int{}
	key := func(n *chart.MNote) string {
		return fmt.Sprintf("%s:%s", n.Side, strconv.FormatFloat(jsRound(n.Time), 'f', -1, 64))
	}
	for i := range notes {
		counts[key(&notes[i])]++
	}
	dirty := false
	out := make([]chart.MNote, len(notes))
	for i := range notes {
		n := notes[i]
		sim := counts[key(&n)] > 1
		if sim == n.IsSim() {
			out[i] = n
			continue
		}
		dirty = true
		cp := n
		cp.Sim = chart.Bool(sim)
		out[i] = cp
	}
	if !dirty {
		return notes
	}
	return out
}

// ChartLinks 反射配对：源 → 目标。
func ChartLinks(c *RbChart) []chart.Link {
	out := []chart.Link{}
	for i := range c.Notes {
		n := &c.Notes[i]
		for _, t := range n.Reflect {
			out = append(out, chart.Link{From: "n" + strconv.Itoa(n.Number), To: "n" + strconv.Itoa(t)})
		}
	}
	return out
}