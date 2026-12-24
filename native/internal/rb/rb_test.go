package rb

import (
	"bytes"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"

	"rbeditor/internal/chart"
)

func note(over ...func(*chart.MNote)) chart.MNote {
	n := chart.MNote{ID: "n0", Side: chart.SideRed, Lane: 0, Time: 0, Kind: chart.KindNote}
	for _, f := range over {
		f(&n)
	}
	return n
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// ── blowfish.test ──

func TestBlowfishRoundTrip(t *testing.T) {
	key := K2
	for _, ln := range []int{1, 7, 8, 9, 37, 64, 1000} {
		plain := make([]byte, ln)
		for i := range plain {
			plain[i] = byte((i*37 + 11) & 0xff)
		}
		enc := EncryptEntry(plain, key)
		dec, err := DecryptEntry(enc, key)
		if err != nil {
			t.Fatalf("len %d decrypt error: %v", ln, err)
		}
		if !bytes.Equal(dec, plain) {
			t.Fatalf("len %d roundtrip mismatch", ln)
		}
		enc2 := EncryptEntry(plain, key)
		if !bytes.Equal(enc, enc2) {
			t.Fatalf("len %d encrypt not deterministic", ln)
		}
	}
	// 两把 key 不同
	plain := []byte("RBFF test payload 12345")
	if bytes.Equal(EncryptEntry(plain, K1), EncryptEntry(plain, K2)) {
		t.Fatal("K1 and K2 should produce different ciphertext")
	}
	// 坏 trailer
	if _, err := DecryptEntry(make([]byte, 16), K1); err == nil {
		t.Fatal("bad trailer should fail")
	}
	if _, err := DecryptEntry([]byte{1, 2, 3}, K1); err == nil {
		t.Fatal("short entry should fail")
	}
}

// ── rbffEncode.test ──

func TestRbffEncodeParseRoundTrip(t *testing.T) {
	notes := []chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 2; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Side = chart.SideBlue; n.Lane = 4; n.Time = 1300; n.Top = chart.Bool(true) }),
		note(func(n *chart.MNote) { n.ID = "c"; n.Lane = 1; n.Time = 2000; n.Kind = chart.KindLong; n.LongTime = chart.Num(900) }),
		note(func(n *chart.MNote) {
			n.ID = "d"
			n.Side = chart.SideBlue
			n.Lane = 3
			n.Time = 3000
			n.Kind = chart.KindSlide
			n.SlidePath = []chart.SlidePoint{{Lane: 3, Time: 3000}, {Lane: 5, Time: 3200}, {Lane: 2, Time: 3400}}
		}),
		note(func(n *chart.MNote) { n.ID = "e"; n.Lane = 6; n.Time = 4000; n.Random = chart.Bool(true) }),
	}
	c := &chart.ChartData{
		Notes:     notes,
		Chains:    [][]string{{"a", "b"}},
		BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 160}, {Time: 2500, Bpm: 120}},
		Links:     []chart.Link{{From: "c", To: "d"}},
		Version:   14,
		FlyTime:   2400,
	}
	raw, err := EncodeRbff(c, 8000)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseRbff(raw)
	if err != nil {
		t.Fatal(err)
	}
	if back.Version != 14 || !near(back.Bpm, 160, 1e-3) || len(back.Notes) != 5 || len(back.Bpms) != 1 {
		t.Fatalf("header=%+v", back)
	}
	if back.Bpms[0].Time != 2500 || !near(back.Bpms[0].Bpm, 120, 1e-3) {
		t.Fatalf("bpms=%+v", back.Bpms)
	}
	a, b, cc, d, e := back.Notes[0], back.Notes[1], back.Notes[2], back.Notes[3], back.Notes[4]
	if a.HitTime != 1000 || a.Color != 0 || a.Position != 2 {
		t.Fatalf("a=%+v", a)
	}
	if b.IsTop != 1 || b.Color != 1 {
		t.Fatalf("b=%+v", b)
	}
	if cc.Type != 1 || cc.LongTime != 900 {
		t.Fatalf("c=%+v", cc)
	}
	if d.Type != 2 || d.Position != 3 {
		t.Fatalf("d=%+v", d)
	}
	if e.Position != 0xffff || e.VoFlag != 0 {
		t.Fatalf("e=%+v", e)
	}
	if a.Chain == nil || a.Chain.Next != 1 || b.Chain == nil || b.Chain.Last != 0 {
		t.Fatalf("chain a=%+v b=%+v", a.Chain, b.Chain)
	}
	if !reflect.DeepEqual(cc.Reflect, []int{3}) {
		t.Fatalf("reflect=%v", cc.Reflect)
	}
	if len(back.Slides) != 2 || back.Slides[0].Lane != 5 || back.Slides[1].Lane != 2 || back.Slides[0].Seg != 0 || back.Slides[1].Seg != 1 {
		t.Fatalf("slides=%+v", back.Slides)
	}
	if back.Slides[0].Time != 3200-2400 || back.Slides[0].Number != 3 {
		t.Fatalf("slide0=%+v", back.Slides[0])
	}
}

func TestRbffEncodeVoPlainRandom(t *testing.T) {
	mk := func(notes []chart.MNote) *RbChart {
		c := &chart.ChartData{Notes: notes, Chains: [][]string{}, BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}}, Links: []chart.Link{}, Version: 14, FlyTime: 2400}
		raw, err := EncodeRbff(c, 4000)
		if err != nil {
			t.Fatal(err)
		}
		back, err := ParseRbff(raw)
		if err != nil {
			t.Fatal(err)
		}
		return back
	}
	back := mk([]chart.MNote{note(func(n *chart.MNote) { n.ID = "v"; n.Lane = 5; n.Time = 1000; n.Vo = chart.Bool(true) })})
	if back.Notes[0].VoFlag != 2 || back.Notes[0].Position != 5 {
		t.Fatalf("vo=%+v", back.Notes[0])
	}
	back = mk([]chart.MNote{note(func(n *chart.MNote) { n.ID = "d"; n.Side = chart.SideBlue; n.Lane = 6; n.Time = 1000; n.Vo = chart.Bool(false) })})
	if back.Notes[0].VoFlag != 0 || back.Notes[0].Position != 6 {
		t.Fatalf("plain=%+v", back.Notes[0])
	}
	back = mk([]chart.MNote{
		note(func(n *chart.MNote) { n.ID = "r"; n.Lane = 0; n.Time = 1000; n.Random = chart.Bool(true) }),
		note(func(n *chart.MNote) { n.ID = "f"; n.Side = chart.SideBlue; n.Lane = 4; n.Time = 2000 }),
	})
	if back.Notes[0].Position != 0xffff || back.Notes[1].Position != 4 || back.Notes[0].VoFlag != 0 {
		t.Fatalf("random=%+v %+v", back.Notes[0], back.Notes[1])
	}

	back = mk([]chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 3; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Side = chart.SideBlue; n.Lane = 2; n.Time = 1600 }),
	})
	_ = back
	c2 := &chart.ChartData{
		Notes: []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 3; n.Time = 1000 }),
			note(func(n *chart.MNote) { n.ID = "b"; n.Side = chart.SideBlue; n.Lane = 2; n.Time = 1600 }),
		},
		Chains:    [][]string{},
		BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}},
		Links:     []chart.Link{{From: "a", To: "b"}},
		Version:   14,
		FlyTime:   2400,
	}
	raw, _ := EncodeRbff(c2, 4000)
	pb, _ := ParseRbff(raw)
	if pb.Notes[0].Flags&0x20 != 0x20 || pb.Notes[1].Flags&0x20 != 0 || !reflect.DeepEqual(pb.Notes[0].Reflect, []int{1}) {
		t.Fatalf("reflect flags=%+v", pb.Notes)
	}
	if pb.Notes[0].FromNote != 0xffff || pb.Notes[1].FromNote != 0 {
		t.Fatalf("fromNote=%d %d", pb.Notes[0].FromNote, pb.Notes[1].FromNote)
	}

	c3 := &chart.ChartData{
		Notes: []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 3; n.Time = 1000 }),
			note(func(n *chart.MNote) { n.ID = "b"; n.Lane = 3; n.Time = 1300 }),
			note(func(n *chart.MNote) { n.ID = "c"; n.Side = chart.SideBlue; n.Lane = 1; n.Time = 2000; n.Plain = chart.Bool(true) }),
		},
		Chains:    [][]string{{"a", "b"}},
		BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}},
		Links:     []chart.Link{},
		Version:   14,
		FlyTime:   2400,
	}
	raw, _ = EncodeRbff(c3, 4000)
	pb, _ = ParseRbff(raw)
	if pb.Notes[0].Flags&0x08 != 0x08 || pb.Notes[1].Flags&0x08 != 0x08 || pb.Notes[2].Flags&0x01 != 0x01 || pb.Notes[0].Chain.Next != 1 {
		t.Fatalf("chain flags=%+v", pb.Notes)
	}

	c4 := &chart.ChartData{
		Notes: []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 2; n.Time = 1000 }),
			note(func(n *chart.MNote) { n.ID = "b"; n.Lane = 2; n.Time = 1500 }),
			note(func(n *chart.MNote) { n.ID = "c"; n.Lane = 2; n.Time = 1800 }),
		},
		Chains:    [][]string{{"a", "b", "c"}},
		BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}},
		Links:     []chart.Link{},
		Version:   14,
		FlyTime:   2400,
	}
	raw, _ = EncodeRbff(c4, 6000)
	pb, _ = ParseRbff(raw)
	var segsV, timesV, lasts, nexts []int
	for _, n := range pb.Notes {
		segsV = append(segsV, n.Chain.Seg)
		timesV = append(timesV, n.Chain.Time)
		lasts = append(lasts, n.Chain.Last)
		nexts = append(nexts, n.Chain.Next)
	}
	if !reflect.DeepEqual(segsV, []int{0, 1, 2}) || !reflect.DeepEqual(timesV, []int{500, 300, 0}) || !reflect.DeepEqual(lasts, []int{0xffff, 0, 1}) || !reflect.DeepEqual(nexts, []int{1, 2, 0xffff}) {
		t.Fatalf("chain seg=%v time=%v last=%v next=%v", segsV, timesV, lasts, nexts)
	}

	c5 := &chart.ChartData{
		Notes: []chart.MNote{
			note(func(n *chart.MNote) {
				n.ID = "a"
				n.Lane = 2
				n.Time = 1000
				n.Raw = &chart.NoteRaw{SameTimeReflects: 5, ExtraFlags: 0x42}
			}),
		},
		Chains:    [][]string{},
		BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}},
		Links:     []chart.Link{},
		Version:   14,
		FlyTime:   2400,
	}
	raw, _ = EncodeRbff(c5, 4000)
	pb, _ = ParseRbff(raw)
	if pb.Notes[0].SameTimeReflects != 5 || pb.Notes[0].Flags&0x42 != 0x42 {
		t.Fatalf("raw=%+v", pb.Notes[0])
	}
}

func TestBuildInfoXml(t *testing.T) {
	id := 999100066.0
	title := "魔理沙test"
	titleHira := "まりさてすと"
	artist := "ARM(IOSYS)"
	bytesXML := BuildInfoXml(Info{
		ID:     &id,
		Title:  &title,
		TitleHira: &titleHira,
		Artist: &artist,
		Levels: &Levels{Basic: 5, Medium: 9, Hard: 11},
		BpmMin: floatPtr(170),
		BpmMax: floatPtr(170),
	})
	if bytesXML[0] != 0xef || bytesXML[1] != 0xbb || bytesXML[2] != 0xbf {
		t.Fatal("missing BOM")
	}
	xmlStr := string(bytesXML[3:])
	for _, sub := range []string{"魔理沙test", "まりさてすと", "<integer>999100066</integer>", "<key>Version</key>"} {
		if !strings.Contains(xmlStr, sub) {
			t.Fatalf("missing %q in xml", sub)
		}
	}
	title2 := "A&B<C>"
	x2 := string(BuildInfoXml(Info{Title: &title2, Levels: &Levels{Basic: 1, Medium: 1, Hard: 1}})[3:])
	if !strings.Contains(x2, "A&amp;B&lt;C&gt;") {
		t.Fatalf("escape failed: %s", x2)
	}
	// 无 levels 时空 info 不应崩溃
	_ = BuildInfoXml(Info{})
}

// ── random.test ──

func TestAssignRandomLanes(t *testing.T) {
	n := func(over ...func(*chart.MNote)) chart.MNote {
		m := chart.MNote{ID: "n", Side: chart.SideRed, Lane: 0, Time: 0, Kind: chart.KindNote}
		for _, f := range over {
			f(&m)
		}
		return m
	}
	find := func(list []chart.MNote, id string) chart.MNote {
		for _, x := range list {
			if x.ID == id {
				return x
			}
		}
		return chart.MNote{}
	}

	// 上排强制清 random
	top := n(func(m *chart.MNote) { m.ID = "t"; m.Top = chart.Bool(true); m.Random = chart.Bool(true); m.Lane = 0; m.Time = 1000 })
	out := AssignRandomLanes([]chart.MNote{top}, 7, nil)
	if out[0].IsRandom() || out[0].Lane != 0 {
		t.Fatalf("top=%+v", out[0])
	}

	// 不落进同轨长按
	hold := n(func(m *chart.MNote) { m.ID = "h"; m.Lane = 3; m.Time = 1000; m.Kind = chart.KindLong; m.LongTime = chart.Num(2000) })
	rnd := n(func(m *chart.MNote) { m.ID = "r"; m.Random = chart.Bool(true); m.Time = 1500 })
	out = AssignRandomLanes([]chart.MNote{hold, rnd}, 3, nil)
	if out[1].Lane == 3 {
		t.Fatalf("random fell into hold lane: %+v", out)
	}

	// 全占时复用
	fixed := make([]chart.MNote, 0, 7)
	for lane := 0; lane < 7; lane++ {
		l := lane
		fixed = append(fixed, n(func(m *chart.MNote) {
			m.ID = "f" + string(rune('0'+lane))
			m.Lane = float64(l)
			m.Time = 5000
		}))
	}
	rnd5 := n(func(m *chart.MNote) { m.ID = "r"; m.Random = chart.Bool(true); m.Time = 5000 })
	out = AssignRandomLanes(append(fixed, rnd5), 5, nil)
	if out[len(out)-1].Lane < 0 || out[len(out)-1].Lane >= 7 {
		t.Fatalf("lane=%v", out[len(out)-1].Lane)
	}

	// 同种子稳定，不同种子不同
	var many []chart.MNote
	for i := 0; i < 60; i++ {
		idx := i
		many = append(many, n(func(m *chart.MNote) { m.ID = "n" + itoa(idx); m.Random = chart.Bool(true); m.Time = 1000 + float64(idx)*120 }))
	}
	lanesOf := func(list []chart.MNote) []float64 {
		r := make([]float64, len(list))
		for i, x := range list {
			r[i] = x.Lane
		}
		return r
	}
	a := lanesOf(AssignRandomLanes(many, 42, nil))
	b := lanesOf(AssignRandomLanes(many, 42, nil))
	c := lanesOf(AssignRandomLanes(many, 43, nil))
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed should be stable")
	}
	if reflect.DeepEqual(a, c) {
		t.Fatal("different seeds should differ")
	}

	// 散布在多轨
	var many80 []chart.MNote
	for i := 0; i < 80; i++ {
		idx := i
		many80 = append(many80, n(func(m *chart.MNote) { m.ID = "n" + itoa(idx); m.Random = chart.Bool(true); m.Time = 1000 + float64(idx)*400 }))
	}
	used := map[float64]bool{}
	for _, x := range AssignRandomLanes(many80, 9, nil) {
		used[x.Lane] = true
	}
	if len(used) < 5 {
		t.Fatalf("lanes used=%d", len(used))
	}

	// 左右互不影响
	redHold := n(func(m *chart.MNote) { m.ID = "h"; m.Side = chart.SideRed; m.Lane = 0; m.Time = 1000; m.Kind = chart.KindLong; m.LongTime = chart.Num(2000) })
	blue := n(func(m *chart.MNote) { m.ID = "b"; m.Side = chart.SideBlue; m.Lane = 0; m.Time = 1500; m.Random = chart.Bool(true) })
	out = AssignRandomLanes([]chart.MNote{redHold, blue}, 2, nil)
	if find(out, "h").Lane != 0 || find(out, "b").Lane < 0 || find(out, "b").Lane > 6 {
		t.Fatalf("sides=%+v", out)
	}

	// 1P/2P 同时间同轨
	rb := []chart.MNote{
		n(func(m *chart.MNote) { m.ID = "r"; m.Side = chart.SideRed; m.Random = chart.Bool(true); m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "b"; m.Side = chart.SideBlue; m.Random = chart.Bool(true); m.Time = 1000 }),
	}
	out = AssignRandomLanes(rb, 42, nil)
	if find(out, "r").Lane != find(out, "b").Lane {
		t.Fatalf("1P/2P paired should share lane: %+v", out)
	}

	hold2 := n(func(m *chart.MNote) { m.ID = "h"; m.Side = chart.SideRed; m.Lane = 0; m.Time = 1000; m.Kind = chart.KindLong; m.LongTime = chart.Num(1000) })
	rb = []chart.MNote{
		hold2,
		n(func(m *chart.MNote) { m.ID = "r"; m.Side = chart.SideRed; m.Random = chart.Bool(true); m.Time = 1500 }),
		n(func(m *chart.MNote) { m.ID = "b"; m.Side = chart.SideBlue; m.Random = chart.Bool(true); m.Time = 1500 }),
	}
	out = AssignRandomLanes(rb, 7, nil)
	if find(out, "r").Lane != find(out, "b").Lane || find(out, "r").Lane == 0 {
		t.Fatalf("paired with hold: %+v", out)
	}

	rb = []chart.MNote{
		n(func(m *chart.MNote) { m.ID = "r1"; m.Side = chart.SideRed; m.Random = chart.Bool(true); m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "r2"; m.Side = chart.SideRed; m.Random = chart.Bool(true); m.Time = 1500 }),
		n(func(m *chart.MNote) { m.ID = "b2"; m.Side = chart.SideBlue; m.Random = chart.Bool(true); m.Time = 1500 }),
	}
	out = AssignRandomLanes(rb, 9, nil)
	if find(out, "r2").Lane != find(out, "b2").Lane {
		t.Fatalf("extra-side pairing mismatch: %+v", out)
	}

	rb = []chart.MNote{
		n(func(m *chart.MNote) { m.ID = "ra"; m.Side = chart.SideRed; m.Random = chart.Bool(true); m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "rb"; m.Side = chart.SideRed; m.Random = chart.Bool(true); m.Time = 1300 }),
		n(func(m *chart.MNote) { m.ID = "ba"; m.Side = chart.SideBlue; m.Random = chart.Bool(true); m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "bb"; m.Side = chart.SideBlue; m.Random = chart.Bool(true); m.Time = 1300 }),
	}
	out = AssignRandomLanes(rb, 5, [][]string{{"ra", "rb"}, {"ba", "bb"}})
	if find(out, "ra").Lane != find(out, "rb").Lane || find(out, "ba").Lane != find(out, "bb").Lane || find(out, "ra").Lane != find(out, "ba").Lane {
		t.Fatalf("chain head pairing mismatch: %+v", out)
	}

	// chain 跟随链头
	chainNotes := []chart.MNote{
		n(func(m *chart.MNote) { m.ID = "a"; m.Random = chart.Bool(true); m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "b"; m.Random = chart.Bool(true); m.Time = 1200 }),
		n(func(m *chart.MNote) { m.ID = "c"; m.Random = chart.Bool(true); m.Time = 1400 }),
		n(func(m *chart.MNote) { m.ID = "d"; m.Random = chart.Bool(true); m.Time = 1600 }),
	}
	out = AssignRandomLanes(chainNotes, 3, [][]string{{"a", "b", "c"}, {"d"}})
	if find(out, "b").Lane != find(out, "a").Lane || find(out, "c").Lane != find(out, "a").Lane {
		t.Fatalf("chain follow mismatch: %+v", out)
	}

	rb = []chart.MNote{
		n(func(m *chart.MNote) { m.ID = "h"; m.Lane = 5; m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "b"; m.Random = chart.Bool(true); m.Time = 1200 }),
		n(func(m *chart.MNote) { m.ID = "c"; m.Random = chart.Bool(true); m.Time = 1400 }),
	}
	out = AssignRandomLanes(rb, 1, [][]string{{"h", "b", "c"}})
	if out[0].Lane != 5 || out[1].Lane != 5 || out[2].Lane != 5 {
		t.Fatalf("fixed head chain=%+v", out)
	}

	var eight []chart.MNote
	for i := 0; i < 8; i++ {
		idx := i
		eight = append(eight, n(func(m *chart.MNote) { m.ID = "n" + itoa(idx); m.Random = chart.Bool(true); m.Time = 1000 + float64(idx)*500 }))
	}
	out = AssignRandomLanes(eight, 8, [][]string{{"n0", "n1"}, {"n2", "n3"}, {"n4", "n5"}, {"n6", "n7"}})
	heads := map[float64]bool{find(out, "n0").Lane: true, find(out, "n2").Lane: true, find(out, "n4").Lane: true, find(out, "n6").Lane: true}
	if len(heads) <= 1 {
		t.Fatalf("heads should spread: %+v", out)
	}
	for _, pair := range [][2]string{{"n0", "n1"}, {"n2", "n3"}, {"n4", "n5"}, {"n6", "n7"}} {
		if find(out, pair[0]).Lane != find(out, pair[1]).Lane {
			t.Fatalf("pair %v mismatch", pair)
		}
	}

	// chain 整段占轨
	for _, tc := range []struct {
		earlyOrder bool
		seed       int
	}{
		{false, 5}, {true, 11},
	} {
		chain := []chart.MNote{
			n(func(m *chart.MNote) { m.ID = "c0"; m.Random = chart.Bool(true); m.Time = 1000 }),
			n(func(m *chart.MNote) { m.ID = "c1"; m.Random = chart.Bool(true); m.Time = 1200 }),
			n(func(m *chart.MNote) { m.ID = "c2"; m.Random = chart.Bool(true); m.Time = 1400 }),
		}
		inside := n(func(m *chart.MNote) { m.ID = "inside"; m.Random = chart.Bool(true); m.Time = 1300 })
		var list []chart.MNote
		if tc.earlyOrder {
			list = append([]chart.MNote{inside}, chain...)
		} else {
			list = append(chain, inside)
		}
		out = AssignRandomLanes(list, tc.seed, [][]string{{"c0", "c1", "c2"}})
		if find(out, "c0").Lane != find(out, "c1").Lane || find(out, "c1").Lane != find(out, "c2").Lane {
			t.Fatalf("chain lanes not same: %+v", out)
		}
		if find(out, "inside").Lane == find(out, "c0").Lane {
			t.Fatalf("inside note overlapped chain lane: %+v", out)
		}
	}

	// 链外远处可同轨但必须合法
	chain2 := []chart.MNote{
		n(func(m *chart.MNote) { m.ID = "c0"; m.Random = chart.Bool(true); m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "c1"; m.Random = chart.Bool(true); m.Time = 1200 }),
	}
	far := n(func(m *chart.MNote) { m.ID = "far"; m.Random = chart.Bool(true); m.Time = 5000 })
	out = AssignRandomLanes(append(chain2, far), 2, [][]string{{"c0", "c1"}})
	if find(out, "far").Lane < 0 || find(out, "far").Lane >= 7 {
		t.Fatalf("far lane=%v", find(out, "far").Lane)
	}

	// reshuffle 保留固定音符/时间
	notes20 := []chart.MNote{
		n(func(m *chart.MNote) { m.ID = "fixed1"; m.Lane = 2; m.Time = 1000 }),
		n(func(m *chart.MNote) { m.ID = "fixed2"; m.Lane = 5; m.Time = 2000 }),
	}
	for i := 0; i < 20; i++ {
		idx := i
		notes20 = append(notes20, n(func(m *chart.MNote) { m.ID = "r" + itoa(idx); m.Random = chart.Bool(true); m.Time = 1500 + float64(idx)*400 }))
	}
	out = AssignRandomLanes(notes20, 7, nil)
	if find(out, "fixed1").Lane != 2 || find(out, "fixed2").Lane != 5 || len(out) != len(notes20) {
		t.Fatalf("reshuffle fixed mismatch")
	}
	for i := range notes20 {
		if out[i].Time != notes20[i].Time {
			t.Fatal("reshuffle changed time")
		}
	}
	var ra, rbLanes []float64
	for _, x := range AssignRandomLanes(notes20, 1, nil) {
		if x.IsRandom() {
			ra = append(ra, x.Lane)
		}
	}
	for _, x := range AssignRandomLanes(notes20, 2, nil) {
		if x.IsRandom() {
			rbLanes = append(rbLanes, x.Lane)
		}
	}
	if reflect.DeepEqual(ra, rbLanes) {
		t.Fatal("different seeds should differ in reshuffle")
	}
}

func TestPickFreeLane(t *testing.T) {
	hold := note(func(n *chart.MNote) { n.ID = "h"; n.Side = chart.SideRed; n.Lane = 3; n.Time = 1000; n.Kind = chart.KindLong; n.LongTime = chart.Num(2000) })
	notes := []chart.MNote{hold}
	rnd := seededRand(1)
	for i := 0; i < 40; i++ {
		if PickFreeLane(notes, chart.SideRed, 1500, rnd) == 3 {
			t.Fatal("picked hold lane")
		}
	}
	blue := note(func(n *chart.MNote) { n.ID = "b"; n.Side = chart.SideBlue; n.Lane = 6; n.Time = 1000 })
	lane := PickFreeLane([]chart.MNote{hold, blue}, chart.SideRed, 1200, rnd)
	if lane < 0 || lane >= 7 {
		t.Fatalf("lane=%d", lane)
	}
	far := note(func(n *chart.MNote) { n.ID = "f"; n.Side = chart.SideRed; n.Lane = 0; n.Time = 60000; n.Kind = chart.KindLong; n.LongTime = chart.Num(3000) })
	lanes := map[int]bool{}
	for i := 0; i < 30; i++ {
		lanes[PickFreeLane([]chart.MNote{far}, chart.SideRed, 1000, nil)] = true
	}
	if len(lanes) <= 1 {
		t.Fatalf("far hold should not occupy: %v", lanes)
	}
	all := make([]chart.MNote, 0, 7)
	for l := 0; l < 7; l++ {
		lv := l
		all = append(all, note(func(n *chart.MNote) { n.ID = "x" + itoa(lv); n.Side = chart.SideRed; n.Lane = float64(lv); n.Time = 1000 }))
	}
	l := PickFreeLane(all, chart.SideRed, 1000, nil)
	if l < 0 || l >= 7 {
		t.Fatalf("all occupied lane=%d", l)
	}
}

// ── toEditor.test ──

func rbNote(over ...func(*RbNote)) RbNote {
	n := RbNote{Index: 0, StartTime: 0, FlyTime: 2400, HitTime: 2400, Number: 0, FromNote: 0xffff, Reflect: []int{}, SameTimeReflects: 0, Color: 0, IsTop: 0, Type: 0, LongTime: 0, Position: 0, VoFlag: 0, Flags: 0x14}
	for _, f := range over {
		f(&n)
	}
	return n
}

func mkRbChart(notes []RbNote) *RbChart {
	return &RbChart{Version: 13, Bpm: 150, EndTime: 60000, Notes: notes, Bpms: []RbBpm{}, Slides: []RbSlide{}}
}

func TestMarkSim(t *testing.T) {
	notes := []chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "c"; n.Time = 2000 }),
	}
	out := MarkSim(notes)
	var got []string
	for _, n := range out {
		if n.IsSim() {
			got = append(got, n.ID)
		}
	}
	if !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("got %v", got)
	}
	notes = []chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Time = 1000; n.Side = chart.SideRed }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Time = 1000; n.Side = chart.SideBlue }),
	}
	for _, n := range MarkSim(notes) {
		if n.IsSim() {
			t.Fatal("different side should not be sim")
		}
	}
	notes = []chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Time = 2000 }),
	}
	if len(MarkSim(notes)) != 2 {
		t.Fatal("no sim should keep length")
	}
	notes = []chart.MNote{
		note(func(n *chart.MNote) { n.ID = "s"; n.Kind = chart.KindSlide; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "n"; n.Time = 1000 }),
	}
	out = MarkSim(notes)
	if !out[0].IsSim() || !out[1].IsSim() {
		t.Fatalf("slide head sim: %+v", out)
	}
}

func TestChartChains(t *testing.T) {
	notes := []RbNote{
		rbNote(func(n *RbNote) { n.Number = 0; n.Chain = &RbChain{Last: 0xffff, Next: 1, Seg: 2, Time: 400} }),
		rbNote(func(n *RbNote) { n.Number = 1; n.Chain = &RbChain{Last: 0, Next: 2, Seg: 2, Time: 400} }),
		rbNote(func(n *RbNote) { n.Number = 2; n.Chain = &RbChain{Last: 1, Next: 0xffff, Seg: 2, Time: 0} }),
		rbNote(func(n *RbNote) { n.Number = 3 }),
	}
	if got := ChartChains(mkRbChart(notes)); !reflect.DeepEqual(got, [][]string{{"n0", "n1", "n2"}}) {
		t.Fatalf("got %v", got)
	}
	notes = []RbNote{
		rbNote(func(n *RbNote) { n.Number = 0; n.Chain = &RbChain{Last: 0xffff, Next: 1} }),
		rbNote(func(n *RbNote) { n.Number = 1; n.Chain = &RbChain{Last: 0, Next: 0xffff} }),
		rbNote(func(n *RbNote) { n.Number = 2; n.Chain = &RbChain{Last: 0xffff, Next: 3} }),
		rbNote(func(n *RbNote) { n.Number = 3; n.Chain = &RbChain{Last: 2, Next: 0xffff} }),
	}
	groups := ChartChains(mkRbChart(notes))
	if len(groups) != 2 || !reflect.DeepEqual(groups[0], []string{"n0", "n1"}) || !reflect.DeepEqual(groups[1], []string{"n2", "n3"}) {
		t.Fatalf("groups=%v", groups)
	}
	if got := ChartChains(mkRbChart([]RbNote{rbNote(), rbNote(func(n *RbNote) { n.Number = 1 })})); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestChartToNotes(t *testing.T) {
	c := mkRbChart([]RbNote{
		rbNote(func(n *RbNote) { n.Number = 0; n.Color = 1; n.IsTop = 1; n.Position = 2; n.HitTime = 500 }),
		rbNote(func(n *RbNote) { n.Number = 1; n.Color = 0; n.Type = 1; n.LongTime = 800; n.Position = 3; n.HitTime = 1000 }),
		rbNote(func(n *RbNote) { n.Number = 2; n.Color = 0; n.Position = 0xffff; n.HitTime = 1500 }),
	})
	out := ChartToNotes(c, 1)
	if out[0].Side != chart.SideBlue || !out[0].IsTop() || out[0].Lane != 2 || out[0].Time != 500 {
		t.Fatalf("out0=%+v", out[0])
	}
	if out[1].Side != chart.SideRed || out[1].Kind != chart.KindLong || out[1].GetLongTime() != 800 || out[1].Lane != 3 {
		t.Fatalf("out1=%+v", out[1])
	}
	if !out[2].IsRandom() {
		t.Fatalf("out2=%+v", out[2])
	}

	var notes []RbNote
	for i := 0; i < 40; i++ {
		idx := i
		notes = append(notes, rbNote(func(n *RbNote) { n.Number = idx; n.Position = 0xffff; n.HitTime = 1000 + idx*300 }))
	}
	out = ChartToNotes(mkRbChart(notes), 7)
	lanes := map[float64]bool{}
	for _, n := range out {
		lanes[n.Lane] = true
	}
	if len(lanes) <= 3 {
		t.Fatalf("lanes=%d", len(lanes))
	}

	// v11
	var notes60 []RbNote
	for i := 0; i < 60; i++ {
		idx := i
		notes60 = append(notes60, rbNote(func(n *RbNote) { n.Number = idx; n.Position = 0; n.Flags = 0x14; n.HitTime = 1000 + idx*400 }))
	}
	v11 := &RbChart{Version: 11, Bpm: 150, EndTime: 60000, Notes: notes60, Bpms: []RbBpm{}, Slides: []RbSlide{}}
	out = ChartToNotes(v11, 3)
	lanes = map[float64]bool{}
	for _, n := range out {
		lanes[n.Lane] = true
	}
	if len(lanes) < 5 {
		t.Fatalf("v11 lanes=%d", len(lanes))
	}
	v11top := &RbChart{Version: 11, Bpm: 150, EndTime: 60000, Notes: []RbNote{
		rbNote(func(n *RbNote) { n.Number = 0; n.IsTop = 1; n.Position = 2; n.HitTime = 2000 }),
		rbNote(func(n *RbNote) { n.Number = 1; n.IsTop = 1; n.Position = 0; n.HitTime = 3000 }),
	}, Bpms: []RbBpm{}, Slides: []RbSlide{}}
	out = ChartToNotes(v11top, 1)
	if out[0].Lane != 2 || out[1].Lane != 0 || out[0].IsRandom() || out[1].IsRandom() {
		t.Fatalf("v11 top=%+v", out)
	}
	c13 := mkRbChart([]RbNote{
		rbNote(func(n *RbNote) { n.Number = 0; n.Position = 3; n.Flags = 0x34; n.HitTime = 1000 }),
		rbNote(func(n *RbNote) { n.Number = 1; n.Position = 0xffff; n.HitTime = 2000 }),
	})
	out = ChartToNotes(c13, 1)
	if out[0].IsRandom() || out[0].Lane != 3 || !out[1].IsRandom() {
		t.Fatalf("v13=%+v", out)
	}

	// slide 路径时间
	sn := rbNote(func(n *RbNote) { n.Number = 0; n.Type = 2; n.Position = 3; n.StartTime = 1000; n.FlyTime = 2000; n.HitTime = 3000 })
	sc := &RbChart{Version: 14, Bpm: 160, EndTime: 60000, Notes: []RbNote{sn}, Bpms: []RbBpm{}, Slides: []RbSlide{
		{Number: 0, Seg: 0, Lane: 5, Time: 1187, Fly: 0},
		{Number: 0, Seg: 1, Lane: 2, Time: 1375, Fly: 0},
		{Number: 0, Seg: 2, Lane: 4, Time: 1562, Fly: 0},
	}}
	out = ChartToNotes(sc, 1)
	s0 := out[0]
	if s0.Kind != chart.KindSlide || s0.Time != 3000 {
		t.Fatalf("s0=%+v", s0)
	}
	var pt, pl []float64
	for _, p := range s0.SlidePath {
		pt = append(pt, p.Time)
		pl = append(pl, p.Lane)
	}
	if !reflect.DeepEqual(pt, []float64{3000, 3187, 3375, 3562}) || !reflect.DeepEqual(pl, []float64{3, 5, 2, 4}) {
		t.Fatalf("path times=%v lanes=%v", pt, pl)
	}
}

func TestEncodeParseToEditorRoundTrip(t *testing.T) {
	chartOf := func(notes []chart.MNote) *chart.ChartData {
		return &chart.ChartData{Notes: notes, Chains: [][]string{}, BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}}, Links: []chart.Link{}, Version: 14, FlyTime: 2400}
	}
	source := chartOf([]chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 1; n.Time = 1000 }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Lane = 4; n.Time = 2000; n.Side = chart.SideBlue }),
		note(func(n *chart.MNote) { n.ID = "c"; n.Lane = 2; n.Time = 3000 }),
	})
	raw, err := EncodeRbff(source, 8000)
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParseRbff(raw)
	if err != nil {
		t.Fatal(err)
	}
	back := ChartToNotes(p, 1)
	for i, n := range back {
		if n.IsRandom() {
			t.Fatalf("note %d unexpectedly random", i)
		}
	}
	if back[0].Lane != 1 || back[1].Lane != 4 || back[2].Lane != 2 {
		t.Fatalf("lanes=%v %v %v", back[0].Lane, back[1].Lane, back[2].Lane)
	}

	source = chartOf([]chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 1; n.Time = 3000; n.Fly = chart.Num(1800) }),
		note(func(n *chart.MNote) { n.ID = "b"; n.Lane = 4; n.Time = 5000; n.Side = chart.SideBlue; n.Fly = chart.Num(3000) }),
	})
	raw, _ = EncodeRbff(source, 9000)
	p, _ = ParseRbff(raw)
	back = ChartToNotes(p, 1)
	if back[0].Fly == nil || *back[0].Fly != 1800 || back[1].Fly == nil || *back[1].Fly != 3000 {
		t.Fatalf("fly=%+v", back)
	}

	source = chartOf([]chart.MNote{
		note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 1; n.Time = 1000; n.Raw = &chart.NoteRaw{SameTimeReflects: 3, ExtraFlags: 0x42} }),
	})
	raw, _ = EncodeRbff(source, 4000)
	p, _ = ParseRbff(raw)
	back = ChartToNotes(p, 1)
	if back[0].Raw == nil || *back[0].Raw != (chart.NoteRaw{SameTimeReflects: 3, ExtraFlags: 0x42}) {
		t.Fatalf("raw=%+v", back[0].Raw)
	}
}

// ── validate.test ──

func vchart(over ...func(*chart.ChartData)) *chart.ChartData {
	c := &chart.ChartData{
		Notes:     []chart.MNote{},
		Chains:    [][]string{},
		BpmEvents: []chart.BpmEvent{{Time: 0, Bpm: 150}},
		Links:     []chart.Link{},
		Version:   14,
		FlyTime:   2400,
	}
	for _, f := range over {
		f(c)
	}
	return c
}

func hasIssue(issues []Issue, level, sub string) bool {
	for _, i := range issues {
		if i.Level == level && strings.Contains(i.Text, sub) {
			return true
		}
	}
	return false
}

func TestValidateChart(t *testing.T) {
	issues := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Time = 1000 }),
			note(func(n *chart.MNote) { n.ID = "b"; n.Time = 2000; n.Lane = 3; n.Side = chart.SideBlue }),
		}
		c.Links = []chart.Link{{From: "a", To: "b"}}
	}))
	if HasError(issues) || len(issues) != 0 {
		t.Fatalf("clean chart issues=%+v", issues)
	}

	issues = ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Time = 1000 }),
			note(func(n *chart.MNote) { n.ID = "a"; n.Time = 2000 }),
		}
	}))
	if !hasIssue(issues, "error", "重复") {
		t.Fatalf("dup id issues=%+v", issues)
	}
	if !HasError(ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) { n.Time = -5 })}
	}))) {
		t.Fatal("negative time should error")
	}

	zero := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) { n.Kind = chart.KindLong; n.LongTime = chart.Num(0) })}
	}))
	if !hasIssue(zero, "warn", "长度为 0") {
		t.Fatalf("zero issues=%+v", zero)
	}
	long := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) { n.Kind = chart.KindLong; n.LongTime = chart.Num(40000) })}
	}))
	if !hasIssue(long, "warn", "30 秒") {
		t.Fatalf("long issues=%+v", long)
	}

	bad := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) {
			n.Kind = chart.KindSlide
			n.SlidePath = []chart.SlidePoint{{Lane: 0, Time: 1000}, {Lane: 2, Time: 900}}
		})}
	}))
	if !HasError(bad) {
		t.Fatalf("bad slide issues=%+v", bad)
	}
	oob := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) {
			n.Kind = chart.KindSlide
			n.SlidePath = []chart.SlidePoint{{Lane: 0, Time: 1000}, {Lane: 9, Time: 1200}}
		})}
	}))
	if !hasIssue(oob, "error", "轨道越界") {
		t.Fatalf("oob issues=%+v", oob)
	}

	missing := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) { n.ID = "a" })}
		c.Links = []chart.Link{{From: "a", To: "zz"}}
	}))
	if !HasError(missing) {
		t.Fatalf("missing issues=%+v", missing)
	}
	self := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) { n.ID = "a" })}
		c.Links = []chart.Link{{From: "a", To: "a"}}
	}))
	if !hasIssue(self, "warn", "自连") {
		t.Fatalf("self issues=%+v", self)
	}

	if !HasError(ValidateChart(vchart(func(c *chart.ChartData) { c.BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 0}} }))) {
		t.Fatal("zero bpm should error")
	}
	if !HasError(ValidateChart(vchart(func(c *chart.ChartData) { c.BpmEvents = []chart.BpmEvent{} }))) {
		t.Fatal("no bpm should error")
	}
	if !HasError(ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) { n.ID = "a" })}
		c.Chains = [][]string{{"a", "zz"}}
	}))) {
		t.Fatal("chain missing note should error")
	}
	dup := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a" }),
			note(func(n *chart.MNote) { n.ID = "b" }),
			note(func(n *chart.MNote) { n.ID = "c" }),
		}
		c.Chains = [][]string{{"a", "b"}, {"b", "c"}}
	}))
	if !hasIssue(dup, "error", "同时在多条 chain") {
		t.Fatalf("dup chain issues=%+v", dup)
	}
	fixed := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 0 }),
			note(func(n *chart.MNote) { n.ID = "b"; n.Lane = 4 }),
		}
		c.Chains = [][]string{{"a", "b"}}
	}))
	if !hasIssue(fixed, "error", "同一条轨道") {
		t.Fatalf("fixed chain issues=%+v", fixed)
	}
	random := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Lane = 0; n.Random = chart.Bool(true) }),
			note(func(n *chart.MNote) { n.ID = "b"; n.Lane = 4; n.Random = chart.Bool(true) }),
		}
		c.Chains = [][]string{{"a", "b"}}
	}))
	if hasIssue(random, "error", "同一条轨道") {
		t.Fatalf("random chain issues=%+v", random)
	}
	sameSide := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a" }),
			note(func(n *chart.MNote) { n.ID = "b" }),
		}
		c.Links = []chart.Link{{From: "a", To: "b"}}
	}))
	if !hasIssue(sameSide, "warn", "跨侧") {
		t.Fatalf("same side issues=%+v", sameSide)
	}
	topWarn := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{note(func(n *chart.MNote) { n.ID = "a"; n.Top = chart.Bool(true); n.Random = chart.Bool(true); n.Vo = chart.Bool(true) })}
	}))
	if !hasIssue(topWarn, "warn", "随机轨道") || !hasIssue(topWarn, "warn", "VO") {
		t.Fatalf("top warnings=%+v", topWarn)
	}
	overlap := ValidateChart(vchart(func(c *chart.ChartData) {
		c.Notes = []chart.MNote{
			note(func(n *chart.MNote) { n.ID = "a"; n.Kind = chart.KindLong; n.Time = 1000; n.LongTime = chart.Num(1000) }),
			note(func(n *chart.MNote) { n.ID = "b"; n.Time = 1500; n.Lane = 0 }),
		}
	}))
	if !hasIssue(overlap, "warn", "重叠") {
		t.Fatalf("overlap issues=%+v", overlap)
	}
}

// ── projFile.test ──

func TestMigrateProject(t *testing.T) {
	p, err := MigrateProject([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != 2 || p.KeyName != "K1" || p.Charts[chart.Hard].FlyTime != 2400 {
		t.Fatalf("p=%+v", p)
	}
	keys := []string{}
	for k := range p.Charts {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, []string{"Basic", "Hard", "Medium"}) || p.Charts[chart.Special] != nil {
		t.Fatalf("keys=%v special=%+v", keys, p.Charts[chart.Special])
	}
	if !reflect.DeepEqual(p.Charts[chart.Hard].BpmEvents, []chart.BpmEvent{{Time: 0, Bpm: 150}}) {
		t.Fatalf("bpm=%+v", p.Charts[chart.Hard].BpmEvents)
	}
	// meta.info {}
	if p.Info != (Info{}) {
		t.Fatalf("info=%+v", p.Info)
	}

	p, err = MigrateProject([]byte(`{"charts":{"Hard":{"notes":[{"id":"n1","side":"red","lane":0,"time":1000,"kind":"note"}]}},"audioName":"bgm.m4a"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Charts[chart.Hard].Notes) != 1 || len(p.Charts[chart.Hard].Links) != 0 || len(p.Charts[chart.Hard].Chains) != 0 ||
		!reflect.DeepEqual(p.Charts[chart.Hard].BpmEvents, []chart.BpmEvent{{Time: 0, Bpm: 150}}) ||
		p.AudioName == nil || *p.AudioName != "bgm.m4a" {
		t.Fatalf("p.Hard=%+v audio=%v", p.Charts[chart.Hard], p.AudioName)
	}

	p, err = MigrateProject([]byte(`{"meta":{"info":{"id":123,"title":"T"}},"charts":{"Basic":{"notes":[],"chains":[["a","b"]],"bpmEvents":[{"time":0,"bpm":180}],"links":[{"from":"a","to":"b"}],"version":13,"flyTime":3000}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Charts[chart.Basic].Version != 13 || p.Charts[chart.Basic].FlyTime != 3000 || len(p.Charts[chart.Basic].Links) != 1 || p.Info.Title == nil || *p.Info.Title != "T" || p.Info.ID == nil || *p.Info.ID != 123 {
		t.Fatalf("p.Basic=%+v info=%+v", p.Charts[chart.Basic], p.Info)
	}
}

func TestProjectFileSaveLoad(t *testing.T) {
	charts := map[chart.Difficulty]*chart.ChartData{}
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	charts[chart.Hard].Notes = []chart.MNote{note(func(n *chart.MNote) { n.ID = "n1"; n.Lane = 2; n.Time = 1000 })}
	base := NewOrderedBytes()
	base.Set("pre", []byte{1, 2, 3})
	base.Set("title_b", []byte{4, 5})
	id := 100000101.0
	title := "T"
	audioName := "bgm.m4a"
	bytesOut, err := SaveProjectFile(ProjectMeta{Info: Info{ID: &id, Title: &title}, Cover: []byte{9, 9, 9}}, charts, []byte{7, 7}, &audioName, base, "K2")
	if err != nil {
		t.Fatal(err)
	}
	out, err := LoadProjectFile(bytesOut)
	if err != nil {
		t.Fatal(err)
	}
	if out.Meta.Info.ID == nil || *out.Meta.Info.ID != 100000101 || out.Meta.Info.Title == nil || *out.Meta.Info.Title != "T" {
		t.Fatalf("info=%+v", out.Meta.Info)
	}
	if !bytes.Equal(out.Meta.Cover, []byte{9, 9, 9}) || !bytes.Equal(out.Audio, []byte{7, 7}) || out.AudioName == nil || *out.AudioName != "bgm.m4a" || out.KeyName != "K2" {
		t.Fatalf("out=%+v", out)
	}
	if !bytes.Equal(out.Base.M["pre"], []byte{1, 2, 3}) || !bytes.Equal(out.Base.M["title_b"], []byte{4, 5}) {
		t.Fatalf("base=%v", out.Base)
	}
	if len(out.Charts[chart.Hard].Notes) != 1 || out.Charts[chart.Hard].Notes[0].Lane != 2 {
		t.Fatalf("notes=%+v", out.Charts[chart.Hard].Notes)
	}

	// 保存两次 JSON 字节一致（清除时间戳影响后比较 project.json）
	files1, _ := Unzip(bytesOut)
	bytesOut2, _ := SaveProjectFile(ProjectMeta{Info: Info{ID: &id, Title: &title}, Cover: []byte{9, 9, 9}}, charts, []byte{7, 7}, &audioName, base, "K2")
	files2, _ := Unzip(bytesOut2)
	if !bytes.Equal(files1.M["project.json"], files2.M["project.json"]) {
		t.Fatalf("project.json not stable:\n%s\n%s", files1.M["project.json"], files2.M["project.json"])
	}
}

// ── exportRb.test ──

func TestExportPackage(t *testing.T) {
	NOTE := note(func(n *chart.MNote) { n.ID = "a"; n.Side = chart.SideRed; n.Lane = 2; n.Time = 1000 })
	build := func(charts map[chart.Difficulty]*chart.ChartData, raw *OrderedBytes) *OrderedBytes {
		id := 100000101.0
		title := "T"
		bytesOut, err := ExportPackage(ExportOptions{
			Raw:        raw,
			Audio:      []byte{9, 9, 9},
			Meta:       ProjectMeta{Info: Info{ID: &id, Title: &title}},
			Charts:     charts,
			Key:        K1,
			DurationMs: 60000,
		})
		if err != nil {
			t.Fatal(err)
		}
		files, err := Unzip(bytesOut)
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	emptyCharts := func() map[chart.Difficulty]*chart.ChartData {
		m := map[chart.Difficulty]*chart.ChartData{}
		for _, d := range chart.DIFFS {
			m[d] = chart.EmptyChart(150)
		}
		return m
	}

	charts := emptyCharts()
	charts[chart.Hard].Notes = []chart.MNote{NOTE}
	raw := NewOrderedBytes()
	raw.Set("pre", []byte{1, 2})
	files := build(charts, raw)
	wantKeys := []string{"bgm", "info", "note_har", "pre"}
	sort.Strings(wantKeys)
	if !reflect.DeepEqual(files.SortedKeys(), wantKeys) {
		t.Fatalf("keys=%v want %v", files.SortedKeys(), wantKeys)
	}
	plain, err := DecryptEntry(files.M["note_har"], K1)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRbff(plain)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Notes) != 1 || parsed.Notes[0].Position != 2 || parsed.EndTime < 60000 {
		t.Fatalf("parsed=%+v", parsed)
	}
	infoBytes, _ := DecryptEntry(files.M["info"], K1)
	infoStr := string(infoBytes[3:])
	if !strings.Contains(infoStr, "<key>ID</key>") || !strings.Contains(infoStr, "100000101") {
		t.Fatalf("info=%s", infoStr)
	}

	charts = emptyCharts()
	charts[chart.Basic].Notes = []chart.MNote{NOTE}
	charts[chart.Basic].BpmEvents = []chart.BpmEvent{{Time: 0, Bpm: 120}, {Time: 1000, Bpm: 200}}
	files = build(charts, raw)
	infoBytes, _ = DecryptEntry(files.M["info"], K1)
	infoStr = string(infoBytes[3:])
	if !strings.Contains(infoStr, "<key>BpmMin</key>\n\t<integer>120</integer>") || !strings.Contains(infoStr, "<key>BpmMax</key>\n\t<integer>200</integer>") {
		t.Fatalf("info bpm=%s", infoStr)
	}

	charts = emptyCharts()
	files = build(charts, NewOrderedBytes())
	if _, ok := files.Get("note_har"); ok {
		t.Fatal("empty hard should not create note_har")
	}
	if _, ok := files.Get("bgm"); !ok {
		t.Fatal("bgm should be created from audio")
	}

	charts = emptyCharts()
	rawBgm := NewOrderedBytes()
	rawBgm.Set("bgm", []byte{7, 7, 7})
	files = build(charts, rawBgm)
	if !bytes.Equal(files.M["bgm"], []byte{7, 7, 7}) {
		t.Fatalf("raw bgm should be reused: %v", files.M["bgm"])
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func seededRand(seed uint32) func() float64 {
	return mulberry32(seed)
}