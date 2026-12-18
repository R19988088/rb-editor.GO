package chart

// Clip 是复制的音符（连同它们之间的连线 / 链）。
type Clip struct {
	Notes    []MNote
	Links    []Link
	Chains   [][]string
	BaseTime float64
}

// CopyNotes 复制选中的音符，并记录基准时间。
func CopyNotes(notes []MNote, selected []string, links []Link, chains [][]string) *Clip {
	picked := make([]MNote, 0, len(selected))
	for i := range notes {
		if indexOfStr(selected, notes[i].ID) >= 0 {
			picked = append(picked, notes[i])
		}
	}
	if len(picked) == 0 {
		return nil
	}
	ids := make(map[string]bool, len(picked))
	baseTime := 0.0
	for i, n := range picked {
		ids[n.ID] = true
		if i == 0 || n.Time < baseTime {
			baseTime = n.Time
		}
	}
	cp := make([]MNote, len(picked))
	copy(cp, picked)
	outLinks := []Link{}
	for _, l := range links {
		if ids[l.From] && ids[l.To] {
			outLinks = append(outLinks, l)
		}
	}
	outChains := [][]string{}
	for _, g := range chains {
		all := true
		for _, id := range g {
			if !ids[id] {
				all = false
				break
			}
		}
		if all {
			outChains = append(outChains, append([]string{}, g...))
		}
	}
	return &Clip{Notes: cp, Links: outLinks, Chains: outChains, BaseTime: baseTime}
}

// PasteResult 是粘贴结果。
type PasteResult struct {
	Notes  []MNote
	Links  []Link
	Chains [][]string
}

// ClampLane 把轨道夹在有效范围内：上排 0..2，主轨 0..6。
func ClampLane(lane float64, top bool) float64 {
	hi := 6.0
	if top {
		hi = 2.0
	}
	return clampInt(lane, 0, hi)
}

// PasteNotes 把剪贴板内容粘到 baseTime，可整体平移轨道（laneShift）。
func PasteNotes(clip *Clip, baseTime float64, makeID func(int) string, laneShift float64) PasteResult {
	shift := baseTime - clip.BaseTime
	idMap := make(map[string]string, len(clip.Notes))
	notes := make([]MNote, len(clip.Notes))
	for i := range clip.Notes {
		n := clip.Notes[i]
		id := makeID(i)
		idMap[n.ID] = id
		next := n
		next.ID = id
		next.Time = n.Time + shift
		next.Lane = ClampLane(n.Lane+laneShift, n.IsTop())
		if n.SlidePath != nil {
			path := make([]SlidePoint, len(n.SlidePath))
			for k, p := range n.SlidePath {
				path[k] = SlidePoint{Lane: clampInt(p.Lane+laneShift, 0, 6), Time: p.Time + shift}
			}
			next.SlidePath = path
		} else {
			next.SlidePath = nil
		}
		if n.SlideTo != nil {
			next.SlideTo = &SlidePoint{Lane: clampInt(n.SlideTo.Lane+laneShift, 0, 6), Time: n.SlideTo.Time + shift}
		} else {
			next.SlideTo = nil
		}
		notes[i] = next
	}
	remap := func(id string) string {
		if v, ok := idMap[id]; ok {
			return v
		}
		return id
	}
	links := make([]Link, len(clip.Links))
	for i, l := range clip.Links {
		links[i] = Link{From: remap(l.From), To: remap(l.To)}
	}
	chains := make([][]string, len(clip.Chains))
	for i, g := range clip.Chains {
		ng := make([]string, len(g))
		for k, id := range g {
			ng[k] = remap(id)
		}
		chains[i] = ng
	}
	return PasteResult{Notes: notes, Links: links, Chains: chains}
}