package rb

import (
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
		if n.IsTop == 1 || n.Type == 3 || n.Type == 4 {
			return false
		}
		if noMainLanes {
			return true
		}
		// v20 普通音符允许 position -4..-1（原版转换器里的特殊/随机轨编码）；
		// 编辑器模型没有这些编码，统一按随机轨处理，避免写出负轨位。
		if c.Version >= 20 && n.Position < 0 {
			return true
		}
		return n.Position > 6
	}

	type seg struct{ seg, lane, time int }
	segsByNote := map[int][]seg{}
	for _, s := range c.Slides {
		segsByNote[s.Number] = append(segsByNote[s.Number], seg{s.Seg, s.Lane, s.Time})
	}
	switchByNote := map[int][]RbSwitchCP{}
	for _, cp := range c.SwitchCP {
		switchByNote[cp.Parent] = append(switchByNote[cp.Parent], cp)
	}

	out := make([]chart.MNote, 0, len(c.Notes))
	for i := range c.Notes {
		n := &c.Notes[i]
		top := n.IsTop == 1
		isRandom := randomOf(n)
		kind := chart.KindNote
		switch {
		case n.Type == 3:
			kind = chart.KindBigBang
		case n.Type == 4:
			kind = chart.KindSwitch
		case c.Version < 20 && n.Type == 2:
			kind = chart.KindSlide
		case n.Type == 1 && n.LongTime > 0:
			kind = chart.KindLong
		}
		hit := n.HitTime
		extraFlags := n.Flags & EXTRA_FLAGS_MASK
		if c.Version >= 20 {
			// v20 语料实测出现的 flags 位：0x01 Plain、0x08 chain、0x10 BigBang、0x20 出射 reflect，
			// 以及编辑器不管理的 0x02 / 0x04（另有 2431 颗普通音符、132 颗长按带 0x10）。
			// 除 0x01（Plain 管理）、0x08（Chains 管理）外全部按原值保留回写，避免导出时丢位。
			extraFlags = n.Flags & 0x36
		}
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
		voRaw := 0
		if c.Version >= 20 && n.VoFlag != 0 && n.VoFlag != 2 {
			// 语料里存在 voFlag=1 的长按（London EVOLVED 2 颗），语义未知：只原样保留回写。
			voRaw = n.VoFlag
		}
		if n.SameTimeReflects != 0 || extraFlags != 0 || voRaw != 0 || (c.Version >= 20 && n.BeatPhase != 0) {
			raw := &chart.NoteRaw{SameTimeReflects: n.SameTimeReflects, ExtraFlags: extraFlags}
			if c.Version >= 20 {
				raw.BeatPhase = n.BeatPhase
				raw.VoRaw = voRaw
			}
			item.Raw = raw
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
		if kind == chart.KindSwitch {
			cps := append([]RbSwitchCP(nil), switchByNote[n.Number]...)
			sort.SliceStable(cps, func(a, b int) bool { return cps[a].Seq < cps[b].Seq })
			sp := make([]chart.SwitchPoint, 0, len(cps))
			for _, cp := range cps {
				sp = append(sp, chart.SwitchPoint{Time: float64(cp.Time), Route: cp.Route})
			}
			item.SwitchPath = sp
			if len(sp) > 0 {
				item.LongTime = chart.Num(float64(sp[len(sp)-1].Time - float64(hit)))
			}
		}
		out = append(out, item)
	}
	if c.Version >= 20 {
		return AssignAreaMakerRandomLanes(c, out, seed)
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
	type simKey struct {
		side chart.Side
		t    int64
	}
	counts := make(map[simKey]int, len(notes))
	keyOf := func(n *chart.MNote) simKey {
		return simKey{side: n.Side, t: int64(jsRound(n.Time))}
	}
	for i := range notes {
		counts[keyOf(&notes[i])]++
	}
	dirty := false
	out := make([]chart.MNote, len(notes))
	for i := range notes {
		n := notes[i]
		sim := counts[keyOf(&n)] > 1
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

// ChartDataFromRb 把解析出的 RBFF 谱面转成编辑器模型（导入 .rb/.ply 与格式转换共用）。
func ChartDataFromRb(c *RbChart, seed int) *chart.ChartData {
	notes := ChartToNotes(c, seed)
	bpms := make([]chart.BpmEvent, 0, len(c.Bpms))
	for _, b := range c.Bpms {
		bpms = append(bpms, chart.BpmEvent{Time: float64(b.Time), Bpm: b.Bpm})
	}
	out := &chart.ChartData{
		Notes:     notes,
		Chains:    ChartChains(c),
		BpmEvents: chart.BpmEventsFromChart(c.Bpm, bpms),
		Links:     ChartLinks(c),
		Version:   float64(c.Version),
		FlyTime:   chart.CommonFly(notes, 2400),
	}
	// 6 代（v20）谱面的时间直接对应音频时间：原版包没有 5 代客户端固定 1500ms 前导，
	// 默认 offset 必须为 0，否则悠久谱面音频会比谱面早约 1.5 秒。
	if c.Version == 20 {
		zero := 0.0
		out.OffsetMS = &zero
	}
	return out
}
