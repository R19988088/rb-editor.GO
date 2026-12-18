package chart

import (
	"math"
	"reflect"
	"testing"
)

func note(over ...func(*MNote)) MNote {
	n := MNote{ID: "n", Side: SideRed, Lane: 0, Time: 1000, Kind: KindNote}
	for _, f := range over {
		f(&n)
	}
	return n
}

func ids(notes []MNote) []string {
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = n.ID
	}
	return out
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// ── notes.test ──

func TestNoteVisible(t *testing.T) {
	r := TimeRange{From: 10000, To: 14000}
	vis := func(n MNote) bool { return NoteVisible(&n, r) }
	if !vis(note(func(n *MNote) { n.Time = 12000 })) {
		t.Fatal("12000 should be visible")
	}
	if vis(note(func(n *MNote) { n.Time = 9000 })) {
		t.Fatal("9000 should not be visible")
	}
	if vis(note(func(n *MNote) { n.Time = 15000 })) {
		t.Fatal("15000 should not be visible")
	}
	long := note(func(n *MNote) { n.Time = 6000; n.Kind = KindLong; n.LongTime = Num(6000) })
	if !vis(long) {
		t.Fatal("long tail in window should be visible")
	}
	long2 := note(func(n *MNote) { n.Time = 13000; n.Kind = KindLong; n.LongTime = Num(20000) })
	if !vis(long2) {
		t.Fatal("long head in window should be visible")
	}
	if vis(note(func(n *MNote) { n.Time = 1000; n.Kind = KindLong; n.LongTime = Num(2000) })) {
		t.Fatal("long fully outside should be culled")
	}
	if vis(note(func(n *MNote) { n.Time = 20000; n.Kind = KindLong; n.LongTime = Num(2000) })) {
		t.Fatal("long fully after should be culled")
	}
	if !vis(note(func(n *MNote) { n.Time = 9000; n.Kind = KindLong; n.LongTime = Num(1000) })) {
		t.Fatal("long touching boundary should be visible")
	}
	if !vis(note(func(n *MNote) { n.Time = 14000; n.Kind = KindLong; n.LongTime = Num(1000) })) {
		t.Fatal("long touching right boundary should be visible")
	}
	slide := note(func(n *MNote) {
		n.Time = 5000
		n.Kind = KindSlide
		n.SlidePath = []SlidePoint{{Lane: 1, Time: 5000}, {Lane: 3, Time: 12000}}
	})
	if !vis(slide) {
		t.Fatal("slide tail in window should be visible")
	}
	slideOut := note(func(n *MNote) {
		n.Time = 1000
		n.Kind = KindSlide
		n.SlidePath = []SlidePoint{{Lane: 1, Time: 1000}, {Lane: 3, Time: 3000}}
	})
	if vis(slideOut) {
		t.Fatal("slide fully outside should be culled")
	}
}

func TestHitEvents(t *testing.T) {
	slide := note(func(n *MNote) {
		n.ID = "s"
		n.Side = SideBlue
		n.Kind = KindSlide
		n.Time = 1000
		n.SlidePath = []SlidePoint{{Lane: 0, Time: 1000}, {Lane: 1, Time: 1500}, {Lane: 2, Time: 1700}}
	})
	n := note(func(n *MNote) { n.ID = "r"; n.Time = 1200 })
	got := HitEvents([]MNote{slide, n})
	want := []HitEvent{
		{1000, SideBlue}, {1200, SideRed}, {1500, SideBlue}, {1700, SideBlue},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// ── selection.test ──

func TestToggleSelection(t *testing.T) {
	cases := []struct {
		cur  []string
		id   string
		add  bool
		want []string
	}{
		{[]string{}, "a", false, []string{"a"}},
		{[]string{"a"}, "b", false, []string{"b"}},
		{[]string{"a", "b"}, "b", false, []string{"b"}},
		{[]string{"a"}, "a", false, []string{"a"}},
		{[]string{"a"}, "b", true, []string{"a", "b"}},
		{[]string{"a", "b"}, "a", true, []string{"b"}},
	}
	for _, c := range cases {
		if got := ToggleSelection(c.cur, c.id, c.add); !reflect.DeepEqual(got, c.want) {
			t.Errorf("ToggleSelection(%v,%q,%v)=%v want %v", c.cur, c.id, c.add, got, c.want)
		}
	}
}

func TestWithoutIDs(t *testing.T) {
	items := []IDItem{{"a"}, {"b"}, {"c"}}
	got := WithoutIDs(items, []string{"a", "c"})
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("got %v", got)
	}
	empty := []IDItem{{"a"}}
	if got := WithoutIDs(empty, nil); len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("empty ids should return original, got %v", got)
	}
}

func TestWithoutIDsInGroups(t *testing.T) {
	got := WithoutIDsInGroups([][]string{{"a", "b"}, {"c", "d", "e"}}, []string{"a"}, 2)
	if !reflect.DeepEqual(got, [][]string{{"c", "d", "e"}}) {
		t.Fatalf("got %v", got)
	}
	got = WithoutIDsInGroups([][]string{{"a", "b", "c"}}, []string{"a", "c"}, 2)
	if len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestAddChain(t *testing.T) {
	got := AddChain([][]string{{"a", "b"}, {"c", "d"}}, []string{"b", "c"}, 2)
	if !reflect.DeepEqual(got, [][]string{{"b", "c"}}) {
		t.Fatalf("got %v", got)
	}
	got = AddChain([][]string{{"a", "b", "c"}, {"d", "e"}, {"f", "g"}}, []string{"d", "f"}, 2)
	if !reflect.DeepEqual(got, [][]string{{"a", "b", "c"}, {"d", "f"}}) {
		t.Fatalf("got %v", got)
	}
	once := AddChain(nil, []string{"a", "b"}, 2)
	if got := AddChain(once, []string{"a", "b"}, 2); !reflect.DeepEqual(got, [][]string{{"a", "b"}}) {
		t.Fatalf("got %v", got)
	}
}

func TestDuplicateChainNotes(t *testing.T) {
	if got := DuplicateChainNotes([][]string{{"a", "b"}, {"b", "c"}, {"d", "e"}}); !reflect.DeepEqual(got, []string{"b"}) {
		t.Fatalf("got %v", got)
	}
	if got := DuplicateChainNotes([][]string{{"a", "b"}, {"c", "d"}}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// ── boxSelect.test ──

func sortedIDs(list []MNote) []string {
	out := ids(list)
	// 简单插入排序，避免依赖 sort 包语义差异
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func TestNotesInRect(t *testing.T) {
	notes := []MNote{
		note(func(n *MNote) { n.ID = "r0"; n.Lane = 0 }),
		note(func(n *MNote) { n.ID = "b5"; n.Side = SideBlue; n.Lane = 5 }),
		note(func(n *MNote) { n.ID = "out"; n.Lane = 6; n.Time = 5000 }),
	}
	picked := NotesInRect(notes, BoxRect{X1: MainLaneX(SideRed, 0, LayoutClassic), X2: MainLaneX(SideBlue, 5, LayoutClassic), FromTime: 900, ToTime: 1100}, LayoutClassic)
	if got := sortedIDs(picked); !reflect.DeepEqual(got, []string{"b5", "r0"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Time = 1000 }),
		note(func(n *MNote) { n.ID = "b"; n.Time = 3000 }),
	}
	picked = NotesInRect(notes, BoxRect{X1: 0, X2: 2000, FromTime: 900, ToTime: 1500}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "top"; n.Top = Bool(true); n.Lane = 1 }),
		note(func(n *MNote) { n.ID = "main"; n.Lane = 1 }),
	}
	picked = NotesInRect(notes, BoxRect{X1: TopLaneX(SideRed, 1, LayoutClassic), X2: MainLaneX(SideRed, 1, LayoutClassic), FromTime: 0, ToTime: 2000}, LayoutClassic)
	if got := sortedIDs(picked); !reflect.DeepEqual(got, []string{"main", "top"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "in"; n.Lane = 2 }),
		note(func(n *MNote) { n.ID = "out"; n.Lane = 6 }),
	}
	picked = NotesInRect(notes, BoxRect{X1: MainLaneX(SideRed, 1, LayoutClassic), X2: MainLaneX(SideRed, 3, LayoutClassic), FromTime: 0, ToTime: 2000}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"in"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "late"; n.Time = 1200 }),
		note(func(n *MNote) { n.ID = "early"; n.Time = 900 }),
	}
	picked = NotesInRect(notes, BoxRect{X1: 0, X2: 2000, FromTime: 0, ToTime: 2000}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"early", "late"}) {
		t.Fatalf("got %v", got)
	}

	n := note(func(n *MNote) { n.ID = "m0"; n.Lane = 0 })
	x := MainLaneX(SideRed, 0, LayoutSplit)
	if got := ids(NotesInRect([]MNote{n}, BoxRect{X1: x, X2: x, FromTime: 0, ToTime: 2000}, LayoutSplit)); !reflect.DeepEqual(got, []string{"m0"}) {
		t.Fatalf("split: got %v", got)
	}
	if got := NotesInRect([]MNote{n}, BoxRect{X1: MainLaneX(SideRed, 0, LayoutClassic), X2: MainLaneX(SideRed, 0, LayoutClassic), FromTime: 0, ToTime: 2000}, LayoutSplit); len(got) != 0 {
		t.Fatalf("split should not match classic x: %v", got)
	}
}

// ── chainSelect.test ──

func TestChainCandidates(t *testing.T) {
	notes := []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Lane = 5; n.Time = 1100 }),
		note(func(n *MNote) { n.ID = "b"; n.Lane = 0; n.Time = 1000 }),
		note(func(n *MNote) { n.ID = "c"; n.Lane = 2; n.Time = 1200 }),
	}
	picked := ChainCandidates(notes, ChainRect{Side: SideRed, Top: false, X1: MainLaneX(SideRed, 0, LayoutClassic), X2: MainLaneX(SideRed, 5, LayoutClassic), FromTime: 900, ToTime: 1300}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"b", "a", "c"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Lane = 2 }),
		note(func(n *MNote) { n.ID = "b"; n.Lane = 3 }),
		note(func(n *MNote) { n.ID = "c"; n.Lane = 1 }),
	}
	picked = ChainCandidates(notes, ChainRect{Side: SideRed, X1: MainLaneX(SideRed, 2, LayoutClassic), X2: MainLaneX(SideRed, 2, LayoutClassic), FromTime: 900, ToTime: 1100}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Lane = 1; n.Time = 1000 }),
		note(func(n *MNote) { n.ID = "b"; n.Lane = 2; n.Time = 3000 }),
	}
	picked = ChainCandidates(notes, ChainRect{Side: SideRed, X1: MainLaneX(SideRed, 0, LayoutClassic), X2: MainLaneX(SideRed, 6, LayoutClassic), FromTime: 900, ToTime: 1500}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "red"; n.Lane = 1 }),
		note(func(n *MNote) { n.ID = "blue"; n.Side = SideBlue; n.Lane = 1 }),
		note(func(n *MNote) { n.ID = "top"; n.Top = Bool(true); n.Lane = 1 }),
	}
	picked = ChainCandidates(notes, ChainRect{Side: SideRed, X1: MainLaneX(SideRed, 0, LayoutClassic), X2: MainLaneX(SideRed, 2, LayoutClassic), FromTime: 0, ToTime: 2000}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"red"}) {
		t.Fatalf("got %v", got)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "top"; n.Top = Bool(true); n.Lane = 1 }),
		note(func(n *MNote) { n.ID = "main"; n.Lane = 1 }),
	}
	picked = ChainCandidates(notes, ChainRect{Side: SideRed, Top: true, X1: TopLaneX(SideRed, 0, LayoutClassic), X2: TopLaneX(SideRed, 2, LayoutClassic), FromTime: 0, ToTime: 2000}, LayoutClassic)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"top"}) {
		t.Fatalf("got %v", got)
	}

	n1 := note(func(n *MNote) { n.Lane = 4 })
	if NoteCenterX(&n1, LayoutClassic) != MainLaneX(SideRed, 4, LayoutClassic) {
		t.Fatal("noteCenterX main mismatch")
	}
	n2 := note(func(n *MNote) { n.Top = Bool(true); n.Lane = 2 })
	if NoteCenterX(&n2, LayoutClassic) != TopLaneX(SideRed, 2, LayoutClassic) {
		t.Fatal("noteCenterX top mismatch")
	}
}

func TestLaneCellsSplit(t *testing.T) {
	var got []string
	for _, c := range LaneCells(SideRed, LayoutSplit) {
		if c.K == "gap" {
			got = append(got, "")
		} else if c.K == "top" {
			got = append(got, "T"+string(rune('0'+c.I)))
		} else {
			got = append(got, "m"+string(rune('0'+c.I)))
		}
	}
	want := []string{"T0", "m0", "m1", "m2", "m3", "T1", "m4", "m5", "m6", "T2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	n := note(func(n *MNote) { n.ID = "m4"; n.Lane = 4 })
	x := MainLaneX(SideRed, 4, LayoutSplit)
	if NoteCenterX(&n, LayoutSplit) != x {
		t.Fatal("split center mismatch")
	}
	if x == MainLaneX(SideRed, 4, LayoutClassic) {
		t.Fatal("split x should differ from classic")
	}
	picked := ChainCandidates([]MNote{n}, ChainRect{Side: SideRed, X1: x, X2: x, FromTime: 0, ToTime: 2000}, LayoutSplit)
	if got := ids(picked); !reflect.DeepEqual(got, []string{"m4"}) {
		t.Fatalf("got %v", got)
	}
}

// ── chainPlan.test ──

func TestPlanChain(t *testing.T) {
	notes := []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Lane = 0; n.Time = 1000; n.Random = Bool(true) }),
		note(func(n *MNote) { n.ID = "b"; n.Lane = 3; n.Time = 1200; n.Random = Bool(true) }),
		note(func(n *MNote) { n.ID = "c"; n.Lane = 5; n.Time = 1100; n.Random = Bool(true) }),
	}
	plan := PlanChain(notes, []string{"c", "a", "b"})
	if !plan.Ok || !reflect.DeepEqual(plan.Group, []string{"a", "c", "b"}) || !reflect.DeepEqual(plan.Relane, map[string]float64{"b": 0, "c": 0}) || plan.Error != "" {
		t.Fatalf("plan=%+v", plan)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Lane = 2 }),
		note(func(n *MNote) { n.ID = "b"; n.Lane = 4; n.Random = Bool(true) }),
		note(func(n *MNote) { n.ID = "c"; n.Lane = 2 }),
	}
	plan = PlanChain(notes, []string{"a", "b", "c"})
	if !plan.Ok || !reflect.DeepEqual(plan.Relane, map[string]float64{"b": 2}) {
		t.Fatalf("plan=%+v", plan)
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Lane = 0 }),
		note(func(n *MNote) { n.ID = "b"; n.Lane = 4 }),
	}
	plan = PlanChain(notes, []string{"a", "b"})
	if plan.Ok || !contains(plan.Error, "同轨") || len(plan.Group) != 0 {
		t.Fatalf("plan=%+v", plan)
	}

	if PlanChain([]MNote{note(func(n *MNote) { n.ID = "a" })}, []string{"a"}).Ok {
		t.Fatal("single note should fail")
	}

	notes = []MNote{
		note(func(n *MNote) { n.ID = "a" }),
		note(func(n *MNote) { n.ID = "b"; n.Time = 2000 }),
	}
	plan = PlanChain(notes, []string{"a", "zz", "b"})
	if !plan.Ok || !reflect.DeepEqual(plan.Group, []string{"a", "b"}) {
		t.Fatalf("plan=%+v", plan)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// ── clipboard.test ──

func TestCopyPasteNotes(t *testing.T) {
	notes := []MNote{
		note(func(n *MNote) { n.ID = "a"; n.Time = 1000; n.Lane = 1 }),
		note(func(n *MNote) { n.ID = "b"; n.Time = 1500; n.Lane = 3 }),
		note(func(n *MNote) { n.ID = "c"; n.Time = 3000; n.Lane = 5 }),
	}
	clip := CopyNotes(notes, []string{"a", "b"}, nil, nil)
	if clip == nil || !reflect.DeepEqual(ids(clip.Notes), []string{"a", "b"}) || clip.BaseTime != 1000 {
		t.Fatalf("clip=%+v", clip)
	}
	clip = CopyNotes(notes, []string{"a", "b"}, []Link{{"a", "b"}, {"a", "c"}}, [][]string{{"a", "b"}, {"b", "c"}})
	if !reflect.DeepEqual(clip.Links, []Link{{"a", "b"}}) || !reflect.DeepEqual(clip.Chains, [][]string{{"a", "b"}}) {
		t.Fatalf("clip=%+v", clip)
	}
	if CopyNotes(notes, nil, nil, nil) != nil {
		t.Fatal("empty selection should return nil")
	}

	clip = CopyNotes(notes, []string{"a", "b"}, []Link{{"a", "b"}}, [][]string{{"a", "b"}})
	out := PasteNotes(clip, 5000, func(i int) string { return "p" + string(rune('0'+i)) }, 0)
	if out.Notes[0].Time != 5000 || out.Notes[1].Time != 5500 {
		t.Fatalf("times=%v", []float64{out.Notes[0].Time, out.Notes[1].Time})
	}
	if out.Notes[0].ID != "p0" || out.Notes[1].ID != "p1" {
		t.Fatalf("ids=%v", ids(out.Notes))
	}
	if !reflect.DeepEqual(out.Links, []Link{{"p0", "p1"}}) || !reflect.DeepEqual(out.Chains, [][]string{{"p0", "p1"}}) {
		t.Fatalf("out=%+v", out)
	}
	out = PasteNotes(clip, 0, func(i int) string { return "q" + string(rune('0'+i)) }, 2)
	if out.Notes[0].Lane != 3 || out.Notes[1].Lane != 5 {
		t.Fatalf("lanes=%v", []float64{out.Notes[0].Lane, out.Notes[1].Lane})
	}
	capped := PasteNotes(clip, 0, func(i int) string { return "r" + string(rune('0'+i)) }, 10)
	if capped.Notes[0].Lane != 6 || capped.Notes[1].Lane != 6 {
		t.Fatalf("lanes=%v", []float64{capped.Notes[0].Lane, capped.Notes[1].Lane})
	}

	s := note(func(n *MNote) {
		n.ID = "s"
		n.Kind = KindSlide
		n.SlidePath = []SlidePoint{{Lane: 1, Time: 1000}, {Lane: 3, Time: 1200}}
		n.SlideTo = &SlidePoint{Lane: 3, Time: 1200}
	})
	c := CopyNotes([]MNote{s}, []string{"s"}, nil, nil)
	out = PasteNotes(c, 4000, func(int) string { return "z" }, 1)
	wantPath := []SlidePoint{{Lane: 2, Time: 4000}, {Lane: 4, Time: 4200}}
	if !reflect.DeepEqual(out.Notes[0].SlidePath, wantPath) || out.Notes[0].SlideTo == nil || *out.Notes[0].SlideTo != (SlidePoint{Lane: 4, Time: 4200}) {
		t.Fatalf("slide=%+v", out.Notes[0])
	}

	s2 := note(func(n *MNote) {
		n.ID = "s"
		n.Kind = KindSlide
		n.Lane = 5
		n.SlidePath = []SlidePoint{{Lane: 5, Time: 1000}, {Lane: 6, Time: 1200}}
		n.SlideTo = &SlidePoint{Lane: 6, Time: 1200}
	})
	c2 := CopyNotes([]MNote{s2}, []string{"s"}, nil, nil)
	out2 := PasteNotes(c2, 0, func(int) string { return "z" }, 10)
	if out2.Notes[0].SlidePath[0].Lane != 6 || out2.Notes[0].SlidePath[1].Lane != 6 || out2.Notes[0].SlideTo == nil || out2.Notes[0].SlideTo.Lane != 6 {
		t.Fatalf("slide2=%+v", out2.Notes[0])
	}

	top := note(func(n *MNote) { n.ID = "t"; n.Top = Bool(true); n.Lane = 1 })
	ct := CopyNotes([]MNote{top}, []string{"t"}, nil, nil)
	outT := PasteNotes(ct, 0, func(int) string { return "u" }, 2)
	if outT.Notes[0].Lane != 2 {
		t.Fatalf("top lane=%v", outT.Notes[0].Lane)
	}
}

// ── hitSound.test ──

func TestHitSoundEvents(t *testing.T) {
	hs := func(over ...func(*MNote)) MNote {
		n := MNote{ID: "n", Side: SideRed, Lane: 0, Time: 0, Kind: KindNote}
		for _, f := range over {
			f(&n)
		}
		return n
	}
	if got := HitSoundEvents([]MNote{hs(func(n *MNote) { n.Time = 1000 })}, ""); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	notes := []MNote{
		hs(func(n *MNote) { n.ID = "r1"; n.Time = 1000 }),
		hs(func(n *MNote) { n.ID = "r2"; n.Time = 1000 }),
		hs(func(n *MNote) { n.ID = "b1"; n.Side = SideBlue; n.Time = 1000 }),
	}
	want := []SoundEvent{{1000, SoundOwn, SideRed}}
	if got := HitSoundEvents(notes, SideRed); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	b := []MNote{hs(func(n *MNote) { n.ID = "b"; n.Side = SideBlue; n.Time = 1000 })}
	if got := HitSoundEvents(b, SideRed); !reflect.DeepEqual(got, []SoundEvent{{1000, SoundSupplement, SideBlue}}) {
		t.Fatalf("got %v", got)
	}
	if got := HitSoundEvents(b, SideBlue); !reflect.DeepEqual(got, []SoundEvent{{1000, SoundOwn, SideBlue}}) {
		t.Fatalf("got %v", got)
	}
	notes = []MNote{
		hs(func(n *MNote) { n.ID = "r"; n.Side = SideRed; n.Time = 2000 }),
		hs(func(n *MNote) { n.ID = "b"; n.Side = SideBlue; n.Time = 1000 }),
		hs(func(n *MNote) { n.ID = "r2"; n.Side = SideRed; n.Time = 1000 }),
	}
	want = []SoundEvent{{1000, SoundOwn, SideBlue}, {2000, SoundSupplement, SideRed}}
	if got := HitSoundEvents(notes, SideBlue); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	slide := hs(func(n *MNote) {
		n.ID = "s"
		n.Side = SideBlue
		n.Kind = KindSlide
		n.Time = 1000
		n.SlidePath = []SlidePoint{{Lane: 0, Time: 1000}, {Lane: 1, Time: 1500}}
	})
	want = []SoundEvent{{1000, SoundSupplement, SideBlue}, {1500, SoundSupplement, SideBlue}}
	if got := HitSoundEvents([]MNote{slide}, SideRed); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestToggleSideSound(t *testing.T) {
	off := SideSound{}
	if got := ToggleSideSound(off, SideRed); got != (SideSound{Red: true}) {
		t.Fatalf("got %+v", got)
	}
	if got := ToggleSideSound(SideSound{Red: true}, SideBlue); got != (SideSound{Blue: true}) {
		t.Fatalf("got %+v", got)
	}
	if got := ToggleSideSound(SideSound{Blue: true}, SideBlue); got != (SideSound{}) {
		t.Fatalf("got %+v", got)
	}
	if got := ToggleSideSound(SideSound{Blue: true}, SideRed); got != (SideSound{Red: true}) {
		t.Fatalf("got %+v", got)
	}
}

// ── slideEdit.test ──

func TestSlideEdit(t *testing.T) {
	mkSlide := func() MNote {
		return MNote{
			ID: "s0", Side: SideRed, Lane: 3, Time: 1000, Kind: KindSlide,
			SlidePath: []SlidePoint{{Lane: 3, Time: 1000}, {Lane: 5, Time: 1200}},
			SlideTo:   &SlidePoint{Lane: 5, Time: 1200},
		}
	}
	a := AppendSlideNode(mkSlide(), 2, 1400)
	if !reflect.DeepEqual(a.SlidePath, []SlidePoint{{3, 1000}, {5, 1200}, {2, 1400}}) || *a.SlideTo != (SlidePoint{2, 1400}) {
		t.Fatalf("a=%+v", a)
	}
	b := AppendSlideNode(mkSlide(), 0, 900)
	if !(b.SlidePath[len(b.SlidePath)-1].Time > 1200) {
		t.Fatalf("b=%+v", b)
	}
	plain := MNote{ID: "x", Side: SideRed, Lane: 1, Time: 500, Kind: KindSlide}
	if got := SlideNodes(&plain); !reflect.DeepEqual(got, []SlidePoint{{1, 500}}) {
		t.Fatalf("nodes=%v", got)
	}
	out := AppendSlideNode(plain, 4, 800)
	if !reflect.DeepEqual(out.SlidePath, []SlidePoint{{1, 500}, {4, 800}}) {
		t.Fatalf("out=%v", out.SlidePath)
	}
	n := AppendSlideNode(mkSlide(), 2, 1400)
	rem := RemoveSlideNode(n, 1)
	if !reflect.DeepEqual(rem.SlidePath, []SlidePoint{{3, 1000}, {2, 1400}}) || *rem.SlideTo != (SlidePoint{2, 1400}) {
		t.Fatalf("rem=%+v", rem)
	}
	rem1 := RemoveSlideNode(mkSlide(), 1)
	if rem1.Kind != KindNote || rem1.SlidePath != nil || rem1.Lane != 3 || rem1.Time != 1000 {
		t.Fatalf("rem1=%+v", rem1)
	}
	rem0 := RemoveSlideNode(n, 0)
	if rem0.Kind != KindSlide || rem0.Lane != 5 || rem0.Time != 1200 || !reflect.DeepEqual(rem0.SlidePath, []SlidePoint{{5, 1200}, {2, 1400}}) || *rem0.SlideTo != (SlidePoint{2, 1400}) {
		t.Fatalf("rem0=%+v", rem0)
	}
	remHead := RemoveSlideNode(mkSlide(), 0)
	if remHead.Kind != KindNote || remHead.Lane != 5 || remHead.Time != 1200 || remHead.SlidePath != nil || remHead.SlideTo != nil {
		t.Fatalf("remHead=%+v", remHead)
	}
	randSlide := mkSlide()
	randSlide.Random = Bool(true)
	appended := AppendSlideNode(randSlide, 2, 1400)
	if appended.IsRandom() {
		t.Fatal("append should clear random")
	}
	sl := mkSlide()
	if FindSlideNode(&sl, 5, 1210, 40) != 1 || FindSlideNode(&sl, 3, 1210, 40) != -1 || FindSlideNode(&sl, 5, 1400, 40) != -1 {
		t.Fatal("findSlideNode mismatch")
	}
}