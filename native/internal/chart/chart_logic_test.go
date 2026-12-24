package chart

import (
	"math"
	"reflect"
	"testing"
)

// ── placement.test ──

func TestNormalizePlacement(t *testing.T) {
	base := Placement{Num: 5, Den: 4}
	got := NormalizePlacement(Placement{Num: 5, Den: 4, Random: true})
	if got != (Placement{Num: 5, Den: 4, Random: true}) {
		t.Fatalf("got %+v", got)
	}
	if got := NormalizePlacement(base); got != base {
		t.Fatalf("got %+v", got)
	}
	// 直着下落（Vo=true）不能开随机：强制回普通入场（Vo=false）
	voRandom := Placement{Num: 5, Den: 8, Vo: true, Random: true}
	if got := NormalizePlacement(voRandom); got != (Placement{Num: 5, Den: 8, Vo: false, Random: true}) {
		t.Fatalf("got %+v", got)
	}
}

func TestPatchPlacement(t *testing.T) {
	base := Placement{Num: 5, Den: 4}
	if got := PatchPlacement(base, PlacementPatch{Random: Bool(true)}); got != (Placement{Num: 5, Den: 4, Random: true}) {
		t.Fatalf("got %+v", got)
	}
	random := Placement{Num: 5, Den: 4, Random: true}
	if got := PatchPlacement(random, PlacementPatch{Vo: Bool(true)}); got != (Placement{Num: 5, Den: 4, Vo: true}) {
		t.Fatalf("got %+v", got)
	}
	// 取消「直着下落」不会误删随机
	if got := PatchPlacement(Placement{Num: 5, Den: 4, Vo: true, Random: false}, PlacementPatch{Vo: Bool(false)}); got != (Placement{Num: 5, Den: 4}) {
		t.Fatalf("got %+v", got)
	}
	if got := PatchPlacement(base, PlacementPatch{Den: Num(8)}); got != (Placement{Num: 10, Den: 8}) {
		t.Fatalf("got %+v", got)
	}
	if got := PatchPlacement(base, PlacementPatch{Den: Num(3)}); got != (Placement{Num: 3.75, Den: 3}) {
		t.Fatalf("got %+v", got)
	}
	if got := PatchPlacement(base, PlacementPatch{Num: Num(5), Den: Num(8)}); got != (Placement{Num: 5, Den: 8}) {
		t.Fatalf("got %+v", got)
	}
}

func TestApplyPlacementToNote(t *testing.T) {
	n := MNote{Vo: Bool(false), Random: Bool(false)}
	if got := ApplyPlacementToNote(n, NotePlacementPatch{Random: Bool(true)}); got.IsVo() || !got.IsRandom() || got.Vo == nil || got.Random == nil {
		t.Fatalf("got %+v", got)
	}
	n2 := MNote{Vo: Bool(true), Random: Bool(true)}
	if got := ApplyPlacementToNote(n2, NotePlacementPatch{Vo: Bool(true)}); !got.IsVo() || got.IsRandom() {
		t.Fatalf("got %+v", got)
	}
	n3 := MNote{Vo: Bool(false), Random: Bool(false), Lane: 3}
	if got := ApplyPlacementToNote(n3, NotePlacementPatch{}); got.Lane != 3 || !reflect.DeepEqual(got, n3) {
		t.Fatalf("got %+v", got)
	}
	n4 := MNote{Vo: Bool(false), Random: Bool(false), Top: Bool(true)}
	if got := ApplyPlacementToNote(n4, NotePlacementPatch{Random: Bool(true)}); got.IsRandom() || got.IsVo() {
		t.Fatalf("top note should stay fixed: %+v", got)
	}
}

func TestRandomEnabled(t *testing.T) {
	cases := []struct {
		p    Placement
		top  bool
		want bool
	}{
		{Placement{Random: true, Vo: false}, false, true},
		{Placement{Random: true, Vo: true}, false, false},
		{Placement{Random: true, Vo: false}, true, false},
		{Placement{Random: false, Vo: false}, false, false},
	}
	for _, c := range cases {
		if got := RandomEnabled(c.p, c.top); got != c.want {
			t.Errorf("RandomEnabled(%+v,%v)=%v", c.p, c.top, got)
		}
	}
}

func TestFractionBeatsAndMs(t *testing.T) {
	if FractionToBeats(5, 4) != 5 || FractionToBeats(5, 8) != 2.5 || FractionToBeats(21, 16) != 5.25 {
		t.Fatal("fractionToBeats mismatch")
	}
	if MsPerBeat(150) != 400 || FractionToMs(5, 4, 150) != 2000 || FractionToMs(5, 8, 150) != 1000 {
		t.Fatal("ms mismatch")
	}
	den8 := 8.0
	den3 := 3.0
	_ = den3
	for _, c := range []struct {
		beats float64
		den   *float64
		want  Fraction
	}{
		{5, nil, Fraction{5, 4}},
		{5.5, nil, Fraction{11, 8}},
		{5.25, nil, Fraction{21, 16}},
		{4.75, nil, Fraction{19, 16}},
		{5, &den8, Fraction{10, 8}},
	} {
		if got := BeatsToFraction(c.beats, c.den); got != c.want {
			t.Errorf("BeatsToFraction(%v)=%+v want %+v", c.beats, got, c.want)
		}
	}
	if MsToBeats(2000, 150) != 5 || MsToBeats(125, 120) != 0.25 {
		t.Fatal("msToBeats mismatch")
	}
	if MsPerBeat(0) != 400 {
		t.Fatal("invalid bpm should fallback 150")
	}
	if BeatsToMs(0.0001, 150) != 1 {
		t.Fatal("beatsToMs should be at least 1")
	}
}

func TestSpeedOfNote(t *testing.T) {
	events := []BpmEvent{{0, 150}}
	den4, den8, den16 := 4.0, 8.0, 16.0
	fly := Num(2000)
	s := SpeedOfNote(1000, fly, events, 2400, &den4)
	if s.Num != 5 || s.Den != 4 || s.Beats != 5 || s.Ms != 2000 {
		t.Fatalf("speed=%+v", s)
	}
	if SpeedLabel(s.Num) != "5" {
		t.Fatalf("label=%q", SpeedLabel(s.Num))
	}
	s2 := SpeedOfNote(1000, fly, events, 2400, &den8)
	if s2.Num != 10 || s2.Den != 8 {
		t.Fatalf("speed=%+v", s2)
	}
	s3 := SpeedOfNote(1000, fly, events, 2400, &den16)
	if s3.Num != 20 || s3.Den != 16 {
		t.Fatalf("speed=%+v", s3)
	}
	evs := []BpmEvent{{0, 150}, {500, 120}}
	s4 := SpeedOfNote(1000, Num(2500), evs, 2400, nil)
	if s4.Num != 5 || s4.Den != 4 {
		t.Fatalf("speed=%+v", s4)
	}
	s5 := SpeedOfNote(0, nil, events, 2400, nil)
	if s5.Ms != 2400 {
		t.Fatalf("ms=%v", s5.Ms)
	}
	if FormatNum(5) != "5" || FormatNum(5.25) != "5.25" {
		t.Fatal("formatNum mismatch")
	}
}

func TestSpeedDrag(t *testing.T) {
	steps := []struct{ dx, dy, want float64 }{
		{40, 0, 1}, {0, -40, 1}, {80, -80, 4}, {-40, 0, -1}, {0, 40, -1}, {20, 0, 0},
	}
	for _, c := range steps {
		if got := SpeedDragSteps(c.dx, c.dy); got != c.want {
			t.Errorf("SpeedDragSteps(%v,%v)=%v want %v", c.dx, c.dy, got, c.want)
		}
	}
	nums := []struct{ base, dx, dy, want float64 }{
		{5, 40, 0, 5.5}, {5, 0, -40, 5.5}, {5, -40, 0, 4.5}, {5, 0, 40, 4.5}, {5, 80, -80, 7}, {5, 20, 0, 5}, {0.5, 0, 40, 0.5},
	}
	for _, c := range nums {
		if got := SpeedNumAfterDrag(c.base, c.dx, c.dy); got != c.want {
			t.Errorf("SpeedNumAfterDrag(%v,%v,%v)=%v want %v", c.base, c.dx, c.dy, got, c.want)
		}
	}
}

// ── snap.test ──

func TestBpmAtAndSnap(t *testing.T) {
	events := []BpmEvent{{0, 120}, {4000, 240}}
	if BpmAt(nil, 1000) != 150 {
		t.Fatal("empty should be 150")
	}
	if BpmAt(events, 0) != 120 || BpmAt(events, 3999) != 120 || BpmAt(events, 4000) != 240 || BpmAt(events, 9000) != 240 {
		t.Fatal("bpmAt segment mismatch")
	}
	if BpmAt([]BpmEvent{{4000, 240}, {0, 120}}, 5000) != 240 {
		t.Fatal("unsorted should work")
	}
	if BpmAt(events, -500) != 120 {
		t.Fatal("before first should use first")
	}
	if !near(SnapStepMs(events, 1000, 16), 125, 1e-6) || !near(SnapStepMs(events, 5000, 16), 62.5, 1e-6) {
		t.Fatal("snapStepMs mismatch")
	}
	if !near(SnapStepMs(events, 0, 4), 500, 1e-6) {
		t.Fatal("1/4 quant mismatch")
	}
	if !near(SnapTime(events, 130, 16), 125, 1e-6) || !near(SnapTime(events, 160, 16), 125, 1e-6) || !near(SnapTime(events, 4040, 16), 4062.5, 1e-6) {
		t.Fatal("snapTime mismatch")
	}
	if !near(SnapStepMs(events, 0, 0), 125, 1e-6) {
		t.Fatal("quant 0 fallback mismatch")
	}
	shifted := []BpmEvent{{500, 120}, {4500, 240}}
	if !near(SnapTime(shifted, 620, 16), 625, 1e-6) || !near(SnapTime(shifted, 1180, 16), 1125, 1e-6) {
		t.Fatal("shifted origin mismatch")
	}
}

// ── grid.test ──

func TestBuildGrid(t *testing.T) {
	base := GridOptions{
		Events:  []BpmEvent{{0, 120}},
		Quant:   16,
		Zoom:    1,
		JudgeY:  0,
		PxPerMs: 76.0 / 500,
		EndTime: 20000,
	}
	o := base
	o.From, o.To = 0, 4000
	res := BuildGrid(o)
	if len(res.Lines) < 2 {
		t.Fatalf("lines=%d", len(res.Lines))
	}
	for i := 1; i < len(res.Lines); i++ {
		if !near(math.Abs(res.Lines[i].Y-res.Lines[i-1].Y), 125*(76.0/500), 1e-3) {
			t.Fatalf("gap mismatch at %d", i)
		}
	}
	var barNums []int
	for _, b := range res.Bars {
		barNums = append(barNums, b.Num)
	}
	if !reflect.DeepEqual(barNums, []int{1, 2, 3}) {
		t.Fatalf("bars=%v", barNums)
	}
	if !near(res.Bars[0].Y, 0, 1e-6) || !near(res.Bars[1].Y, -2000*(76.0/500), 1e-6) {
		t.Fatalf("bar y mismatch %+v", res.Bars)
	}

	// 变速
	o = base
	o.Events = []BpmEvent{{0, 120}, {4000, 240}}
	o.From, o.To = 0, 6000
	res = BuildGrid(o)
	var before, after []GridLine
	for _, l := range res.Lines {
		if l.Y > -4000*(76.0/500) {
			before = append(before, l)
		} else {
			after = append(after, l)
		}
	}
	if len(before) < 2 || len(after) < 2 {
		t.Fatalf("before=%d after=%d", len(before), len(after))
	}
	gapBefore := math.Abs(before[1].Y - before[0].Y)
	gapAfter := math.Abs(after[1].Y - after[0].Y)
	if !near(gapAfter, gapBefore/2, 1e-3) {
		t.Fatalf("gapAfter=%v gapBefore=%v", gapAfter, gapBefore)
	}

	// 小节号连续
	o = base
	o.Events = []BpmEvent{{0, 120}, {3500, 180}, {8000, 90}}
	o.From, o.To, o.EndTime = 0, 20000, 20000
	res = BuildGrid(o)
	nums := map[int]int{}
	for _, b := range res.Bars {
		nums[b.Num]++
	}
	if len(nums) != len(res.Bars) {
		t.Fatal("duplicate bar numbers")
	}
	for i := 1; i < len(res.Bars); i++ {
		if res.Bars[i].Num != res.Bars[i-1].Num+1 {
			t.Fatalf("bar nums not consecutive: %+v", res.Bars)
		}
	}

	// 窗口外不生成线
	o = base
	o.From, o.To = 10000, 12000
	res = BuildGrid(o)
	for _, l := range res.Lines {
		tt := -l.Y / (76.0 / 500)
		if tt < 10000-1 || tt > 12000+1 {
			t.Fatalf("line outside window t=%v", tt)
		}
	}

	// 缩放加倍 y 加倍
	a := BuildGrid(func() GridOptions { x := base; x.From, x.To = 0, 4000; return x }())
	b := BuildGrid(func() GridOptions {
		x := base
		x.From, x.To = 0, 4000
		x.Zoom = 2
		x.PxPerMs = (76.0 * 2) / 500
		return x
	}())
	if len(a.Lines) < 2 || len(b.Lines) < 2 || !near(b.Lines[1].Y, a.Lines[1].Y*2, 1e-6) {
		t.Fatal("zoom y mismatch")
	}

	// 大跨度跳线
	o = base
	o.Quant = 128
	o.Zoom = 0.25
	o.PxPerMs = (76 * 0.25) / 500
	o.From, o.To = 0, 10000
	res = BuildGrid(o)
	if len(res.Lines) < 2 {
		t.Fatal("no lines")
	}
	if gap := math.Abs(res.Lines[1].Y - res.Lines[0].Y); gap < 5 {
		t.Fatalf("stride gap=%v < 5", gap)
	}
}

func TestBuildGridBoundary(t *testing.T) {
	base := GridOptions{
		Events:  []BpmEvent{{0, 120}, {4000, 240}},
		Quant:   16,
		Zoom:    1,
		JudgeY:  0,
		PxPerMs: 76.0 / 500,
		EndTime: 20000,
		From:    0,
		To:      8000,
	}
	res := BuildGrid(base)
	ys := map[int]bool{}
	for _, l := range res.Lines {
		k := int(jsRound(l.Y * 1000))
		if ys[k] {
			t.Fatalf("duplicate line at y=%v", l.Y)
		}
		ys[k] = true
	}
	groups := [2][]float64{}
	for _, l := range res.Lines {
		g := 0
		if l.Y <= -4000*(76.0/500) {
			g = 1
		}
		groups[g] = append(groups[g], l.Y)
	}
	for _, g := range groups {
		if len(g) < 4 {
			continue
		}
		first := math.Abs(g[3] - g[2])
		for i := 4; i < len(g); i++ {
			if !near(math.Abs(g[i]-g[i-1]), first, 0.01) {
				t.Fatalf("non-uniform gap in group: %v", g)
			}
		}
	}
}

func TestBarAt(t *testing.T) {
	ev := []BpmEvent{{0, 120}}
	if BarAt(ev, 0) != 1 || BarAt(ev, 1999) != 1 || BarAt(ev, 2000) != 2 || BarAt(ev, 4000) != 3 {
		t.Fatal("constant bpm barAt mismatch")
	}
	ev = []BpmEvent{{0, 120}, {2000, 240}}
	if BarAt(ev, 1999) != 1 || BarAt(ev, 2000) != 2 || BarAt(ev, 3000) != 3 {
		t.Fatal("variable bpm barAt mismatch")
	}
	ev = []BpmEvent{{1000, 120}}
	if BarAt(ev, 500) != 1 || BarAt(ev, 3000) != 2 {
		t.Fatal("nonzero origin barAt mismatch")
	}
}

// ── bpmEdit.test ──

func TestBpmEdit(t *testing.T) {
	base := []BpmEvent{{0, 150}, {1000, 180}, {2000, 120}}

	out := UpsertBpm(base, 1500, 200)
	if len(out) != 4 || out[0].Time != 0 || out[1].Time != 1000 || out[2].Time != 1500 || out[3].Time != 2000 || out[2].Bpm != 200 {
		t.Fatalf("upsert=%+v", out)
	}
	out = UpsertBpm(base, 1000.4, 90)
	if len(out) != 3 {
		t.Fatalf("upsert overwrite len=%d", len(out))
	}
	for _, e := range out {
		if math.Abs(e.Time-1000) <= 1 && e.Bpm != 90 {
			t.Fatalf("overwrite bpm=%v", e.Bpm)
		}
	}
	out = UpsertBpm(nil, 100, 123.456789)
	if out[0].Bpm != 123.457 {
		t.Fatalf("round3 bpm=%v", out[0].Bpm)
	}

	times := func(evs []BpmEvent) []float64 {
		r := make([]float64, len(evs))
		for i, e := range evs {
			r[i] = e.Time
		}
		return r
	}
	if got := times(RemoveBpmAt(base, 1000, 1)); !reflect.DeepEqual(got, []float64{0, 2000}) {
		t.Fatalf("remove=%v", got)
	}
	if got := times(RemoveBpmAt(base, 0, 1)); !reflect.DeepEqual(got, []float64{1000, 2000}) {
		t.Fatalf("remove0=%v", got)
	}
	if got := RemoveBpmAt([]BpmEvent{{0, 150}}, 0, 1); len(got) != 0 {
		t.Fatalf("remove all=%v", got)
	}
	if got := times(RemoveBpmAt(base, 1000.6, 1)); !reflect.DeepEqual(got, []float64{0, 2000}) {
		t.Fatalf("remove tol=%v", got)
	}

	if got := times(SetBpmTimeAt(base, 1, 1500)); !reflect.DeepEqual(got, []float64{0, 1500, 2000}) {
		t.Fatalf("set=%v", got)
	}
	if got := times(SetBpmTimeAt(base, 1, 5000)); !reflect.DeepEqual(got, []float64{0, 1999, 2000}) {
		t.Fatalf("set clamp hi=%v", got)
	}
	if got := times(SetBpmTimeAt(base, 1, -50)); !reflect.DeepEqual(got, []float64{0, 1, 2000}) {
		t.Fatalf("set clamp lo=%v", got)
	}
	if got := SetBpmTimeAt(base, 0, -100)[0].Time; got != 0 {
		t.Fatalf("first negative=%v", got)
	}
	if got := SetBpmTimeAt(base, 0, 500)[0].Time; got != 500 {
		t.Fatalf("first=%v", got)
	}
	orig := SetBpmTimeAt(base, 9, 100)
	if len(orig) != 3 || orig[0].Time != 0 || orig[1].Time != 1000 {
		t.Fatalf("invalid index should return original: %+v", orig)
	}

	if nb := NearestBpm(base, 1050, 100); nb == nil || nb.Time != 1000 {
		t.Fatalf("nearest=%v", nb)
	}
	if nb := NearestBpm(base, 1150, 100); nb != nil {
		t.Fatalf("nearest outside tol=%v", nb)
	}

	if got := BpmEventsFromChart(150, []BpmEvent{{1000, 180}}); !reflect.DeepEqual(got, []BpmEvent{{0, 150}, {1000, 180}}) {
		t.Fatalf("fromChart=%v", got)
	}
	if got := BpmEventsFromChart(150, []BpmEvent{{500, 150}}); !reflect.DeepEqual(got, []BpmEvent{{500, 150}}) {
		t.Fatalf("fromChart origin=%v", got)
	}
	if got := BpmEventsFromChart(150, []BpmEvent{{500, 180}}); !reflect.DeepEqual(times(got), []float64{0, 500}) {
		t.Fatalf("fromChart diff=%v", got)
	}
	if got := BpmEventsFromChart(0, nil); !reflect.DeepEqual(got, []BpmEvent{{0, 150}}) {
		t.Fatalf("fromChart fallback=%v", got)
	}

	chartOf := func(bpms []float64, hasNotes bool) *ChartData {
		c := EmptyChart(150)
		c.BpmEvents = make([]BpmEvent, len(bpms))
		for i, b := range bpms {
			c.BpmEvents[i] = BpmEvent{Time: float64(i) * 1000, Bpm: b}
		}
		if hasNotes {
			c.Notes = []MNote{note(func(n *MNote) { n.ID = "n"; n.Time = 0 })}
		}
		return c
	}
	rng := BpmRangeFromCharts(map[Difficulty]*ChartData{
		Basic:  chartOf([]float64{120, 160}, true),
		Medium: chartOf([]float64{180}, true),
		Hard:   chartOf([]float64{150}, false),
	})
	if rng != (BpmRange{120, 180}) {
		t.Fatalf("range=%+v", rng)
	}
	rng = BpmRangeFromCharts(map[Difficulty]*ChartData{
		Basic:  chartOf([]float64{140}, false),
		Medium: chartOf([]float64{200}, false),
		Hard:   chartOf([]float64{150}, false),
	})
	if rng != (BpmRange{140, 200}) {
		t.Fatalf("range fallback=%+v", rng)
	}
}