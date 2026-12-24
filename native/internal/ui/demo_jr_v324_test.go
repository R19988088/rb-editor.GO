package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoJrAutoDirFromChildX1：.so 自动分支 a5984–a5994 的方向位来自子音符 Trajectory.x1
// （LiveNote+0x98），不是 yEnd；子球翻转 180° 后 w3=(x1>0.5) 对应攻方 dir=-1。
func TestDemoJrAutoDirFromChildX1(t *testing.T) {
	cases := []struct {
		x1   float64
		want int
	}{
		{0.9, -1}, {0.5001, -1}, {0.5, 1}, {0.4999, 1}, {0.1, 1},
	}
	for _, c := range cases {
		if got := demoJrAutoDir(c.x1); got != c.want {
			t.Fatalf("demoJrAutoDir(%v)=%d want %d", c.x1, got, c.want)
		}
	}
}

// TestAssignJrReboundsAutoDirUsesSelectedChild：prepareRebounds 选中主球子音符后，
// 父命中事件的 jrDir 必须按主球 x1 计算（x1>0.5 → -1；x1<0.5 → +1）。
func TestAssignJrReboundsAutoDirUsesSelectedChild(t *testing.T) {
	for _, x1 := range []float64{0.72, 0.28} {
		d := &demoState{}
		pTr := newDemoTraj(0.5, 0.5, 0, false, 0, 1000)   // 父命中 1000ms，飞行 1s
		cTr := newDemoTraj(0.5, x1, 0, false, 1000, 6000) // 子命中 6000ms，该子原飞行 5000ms；Δ=5000ms=F
		d.notes = []demoObj{
			{kind: demoObjNote, id: "p", side: chart.SideRed, jreflec: true, head: pTr, hitT: 1000, endT: 1000},
			{kind: demoObjNote, id: "c", side: chart.SideBlue, head: cTr, hitT: 6000, endT: 6000},
		}
		d.hits = []demoHitEv{{t: 1000, side: chart.SideRed, jreflec: true, noteIdx: 0}}
		d.assignJrRebounds(nil, []int{0})
		ev := d.hits[0]
		if len(ev.jrBalls) != 1 {
			t.Fatalf("x1=%v 应选出 1 颗主球，got %d", x1, len(ev.jrBalls))
		}
		wantDir := 1
		if x1 > 0.5 {
			wantDir = -1
		}
		if ev.jrDir != wantDir {
			t.Fatalf("x1=%v 主球方向 jrDir=%d want %d", x1, ev.jrDir, wantDir)
		}
		// 主球属性：飞行时长=子命中−父命中=5s，落点 = 1−x1。
		b := ev.jrBalls[0]
		if math.Abs(b.dur-5.0) > 1e-9 || math.Abs(b.targetX-(1-x1)) > 1e-9 {
			t.Fatalf("主球 dur=%v targetX=%v want 5/%v", b.dur, b.targetX, 1-x1)
		}
	}
}

// TestDemoJrChildLaneSoRules：a5bac–a5c08 的逐 kind lane 规则：
//   - kind0 普通：±2；
//   - kind1 LONG：lane<0 仍 ±2；lane=0→-1、lane=2→+1（攻方翻转后 +1/-1）；lane=1→±1；
//   - kind2 TOP：lane<0 或 1→±1；lane=0→-1、lane=2→+1（攻方翻转后 +1/-1）。
func TestDemoJrChildLaneSoRules(t *testing.T) {
	type c struct {
		name       string
		o          demoObj
		mag, fixed int
	}
	cases := []c{
		{"normal", demoObj{kind: demoObjNote}, 2, 0},
		{"normal-lane-neg", demoObj{kind: demoObjNote, lane: -1}, 2, 0},
		{"long-lane-neg", demoObj{kind: demoObjLong, lane: -1}, 2, 0},
		{"long-lane-neg2", demoObj{kind: demoObjLong, lane: -2}, 2, 0},
		{"long-lane0", demoObj{kind: demoObjLong, lane: 0}, 1, 1},
		{"long-lane1", demoObj{kind: demoObjLong, lane: 1}, 1, 0},
		{"long-lane2", demoObj{kind: demoObjLong, lane: 2}, 1, -1},
		{"top-lane-neg", demoObj{kind: demoObjNote, top: true, lane: -1}, 1, 0},
		{"top-lane0", demoObj{kind: demoObjNote, top: true, lane: 0}, 1, 1},
		{"top-lane1", demoObj{kind: demoObjNote, top: true, lane: 1}, 1, 0},
		{"top-lane2", demoObj{kind: demoObjNote, top: true, lane: 2}, 1, -1},
	}
	for _, tc := range cases {
		mag, fixed := demoJrChildLane(&tc.o)
		if mag != tc.mag || fixed != tc.fixed {
			t.Fatalf("%s: lane=(%d,%d) want (%d,%d)", tc.name, mag, fixed, tc.mag, tc.fixed)
		}
	}
}

// TestDemoJrChainLinksSoRules：装载循环 +0x160 的顺链条件（决定实战弹球数量）。
func TestDemoJrChainLinksSoRules(t *testing.T) {
	mk := func(id string, tMS, x1 float64, k demoObjKind, top bool, lane int) demoObj {
		return demoObj{kind: k, id: id, top: top, lane: lane, hitT: tMS, endT: tMS, head: demoTraj{x1: x1, hit: tMS}}
	}
	run := func(notes []demoObj, group []string) map[int]int {
		return demoJrChainLinks(&demoState{notes: notes}, [][]string{group})
	}
	// x1 差 0.04：恰好等于阈值连、超过 0.001 不连。
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, false, 0), mk("b", 2, 0.44, demoObjNote, false, 0)}, []string{"a", "b"}); l[0] != 1 {
		t.Fatalf("|Δx1|=0.04 应连链: %v", l)
	}
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, false, 0), mk("b", 2, 0.441, demoObjNote, false, 0)}, []string{"a", "b"}); len(l) != 0 {
		t.Fatalf("|Δx1|>0.04 不应连链: %v", l)
	}
	// 同时间不连（cur.hitUs <= prev.hitUs）。
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, false, 0), mk("b", 1, 0.41, demoObjNote, false, 0)}, []string{"a", "b"}); len(l) != 0 {
		t.Fatalf("同时间不应连链: %v", l)
	}
	// 上一颗 LONG：永不连。
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjLong, false, 0), mk("b", 2, 0.41, demoObjNote, false, 0)}, []string{"a", "b"}); len(l) != 0 {
		t.Fatalf("prev LONG 不应连链: %v", l)
	}
	// 普通 → TOP 不连；普通 → LONG(lane>=0) 连；普通 → LONG(lane<0) 不连。
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, false, 0), mk("b", 2, 0.41, demoObjNote, true, 0)}, []string{"a", "b"}); len(l) != 0 {
		t.Fatalf("普通→TOP 不应连链: %v", l)
	}
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, false, 0), mk("b", 2, 0.41, demoObjLong, false, 0)}, []string{"a", "b"}); l[0] != 1 {
		t.Fatalf("普通→LONG(lane0) 应连链: %v", l)
	}
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, false, 0), mk("b", 2, 0.41, demoObjLong, false, -1)}, []string{"a", "b"}); len(l) != 0 {
		t.Fatalf("普通→LONG(lane<0) 不应连链: %v", l)
	}
	// TOP → TOP 连；TOP → 普通 不连；TOP → LONG(lane<0) 连；TOP → LONG(lane>=0) 不连。
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, true, 0), mk("b", 2, 0.41, demoObjNote, true, 0)}, []string{"a", "b"}); l[0] != 1 {
		t.Fatalf("TOP→TOP 应连链: %v", l)
	}
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, true, 0), mk("b", 2, 0.41, demoObjNote, false, 0)}, []string{"a", "b"}); len(l) != 0 {
		t.Fatalf("TOP→普通 不应连链: %v", l)
	}
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, true, 0), mk("b", 2, 0.41, demoObjLong, false, -1)}, []string{"a", "b"}); l[0] != 1 {
		t.Fatalf("TOP→LONG(lane<0) 应连链: %v", l)
	}
	if l := run([]demoObj{mk("a", 1, 0.40, demoObjNote, true, 0), mk("b", 2, 0.41, demoObjLong, false, 0)}, []string{"a", "b"}); len(l) != 0 {
		t.Fatalf("TOP→LONG(lane>=0) 不应连链: %v", l)
	}
}

// TestAssignJrReboundsChainCount：主流选出的主球之后，只追加满足 +0x160 条件的顺链子球。
func TestAssignJrReboundsChainCount(t *testing.T) {
	for _, tc := range []struct {
		name string
		x2   float64
		want int
	}{
		{"x1差<=0.04 连成2球", 0.43, 2},
		{"x1差>0.04 只1球", 0.46, 1},
	} {
		d := &demoState{}
		d.notes = []demoObj{
			{kind: demoObjNote, id: "p", side: chart.SideRed, jreflec: true, head: newDemoTraj(0.5, 0.5, 0, false, 0, 1000), hitT: 1000, endT: 1000},
			{kind: demoObjNote, id: "c1", side: chart.SideBlue, head: newDemoTraj(0.5, 0.40, 0, false, 1000, 6000), hitT: 6000, endT: 6000},
			{kind: demoObjNote, id: "c2", side: chart.SideBlue, head: newDemoTraj(0.5, tc.x2, 0, false, 1000, 7600), hitT: 7600, endT: 7600},
		}
		d.hits = []demoHitEv{{t: 1000, side: chart.SideRed, jreflec: true, noteIdx: 0}}
		d.assignJrRebounds([][]string{{"c1", "c2"}}, []int{0, 0, 0})
		if got := len(d.hits[0].jrBalls); got != tc.want {
			t.Fatalf("%s: balls=%d want %d", tc.name, got, tc.want)
		}
		if tc.want == 2 {
			bs := d.hits[0].jrBalls
			if bs[0].primary == bs[1].primary || !bs[0].primary || bs[1].primary {
				t.Fatalf("仅主球 primary: %+v", bs)
			}
			if math.Abs(bs[1].dur-6.6) > 1e-9 || math.Abs(bs[1].targetX-(1-tc.x2)) > 1e-9 {
				t.Fatalf("顺链球 dur/targetX=%v/%v", bs[1].dur, bs[1].targetX)
			}
		}
	}
}

// TestDemoJrStraightBallFromPrepareTrajectory：prepareTrajectory 9e7b0–9e7c0：
// 子音符 +0x7c==1（纵向/滑动）→ lane=0 且 x0=x1，轨迹直落（x 恒为落点），y 仍时间线性。
func TestDemoJrStraightBallFromPrepareTrajectory(t *testing.T) {
	f := demoJrFx{dir: 1, startX: 0.8}
	b := demoJrBallSpec{
		dur: 2, startX: 0.8, startY: 0.75, targetX: 0.3, targetY: 0.1,
		gold: false, vert: true, straight: true, primary: true,
	}
	for _, u := range []float64{0, 0.25, 0.5, 0.9, 1} {
		x, y, ok, _ := demoJrBallPos(f, b, u*b.dur)
		if !ok {
			t.Fatalf("u=%v 不应失效", u)
		}
		if math.Abs(x-0.3) > 1e-12 {
			t.Fatalf("u=%v straight x=%v want 0.3（不折返）", u, x)
		}
		wantY := 0.75 + (0.1-0.75)*u
		if math.Abs(y-wantY) > 1e-12 {
			t.Fatalf("u=%v y=%v want %v（时间线性）", u, y, wantY)
		}
	}
}
