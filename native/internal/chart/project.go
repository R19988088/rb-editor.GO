package chart

// EmptyChart 对应 project.ts 的 emptyChart(bpm=150)。
func EmptyChart(bpm float64) *ChartData {
	return &ChartData{
		Notes:     []MNote{},
		Chains:    [][]string{},
		BpmEvents: []BpmEvent{{Time: 0, Bpm: bpm}},
		Links:     []Link{},
		Version:   13,
		FlyTime:   2400,
	}
}

// CloneChart 浅拷贝音符元素，深拷贝其余切片。
func CloneChart(c *ChartData) *ChartData {
	out := &ChartData{
		Notes:     append([]MNote{}, c.Notes...),
		Chains:    make([][]string, len(c.Chains)),
		BpmEvents: make([]BpmEvent, len(c.BpmEvents)),
		Links:     make([]Link, len(c.Links)),
		Version:   c.Version,
		FlyTime:   c.FlyTime,
		Meters:    append([]MeterEvent(nil), c.Meters...),
	}
	for i, g := range c.Chains {
		out.Chains[i] = append([]string{}, g...)
	}
	copy(out.BpmEvents, c.BpmEvents)
	copy(out.Links, c.Links)
	return out
}

// CommonFly 把一组音符里最常见的 flyTime 当作默认值（先到先赢，严格大于）。
func CommonFly(notes []MNote, fallback float64) float64 {
	counts := make(map[float64]int)
	var order []float64
	for i := range notes {
		n := &notes[i]
		if n.Fly == nil || *n.Fly == 0 {
			continue
		}
		f := *n.Fly
		if _, ok := counts[f]; !ok {
			order = append(order, f)
		}
		counts[f]++
	}
	best := fallback
	bestCount := 0
	for _, fly := range order {
		if counts[fly] > bestCount {
			best = fly
			bestCount = counts[fly]
		}
	}
	return best
}