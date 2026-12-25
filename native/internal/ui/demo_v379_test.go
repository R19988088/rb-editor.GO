package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV379AreaMakerRandomLanes： v3.79 把悠久 6 代随机轨分配从 APK y0.a 换成
// rbsim AreaMaker 版。下面的谱面与 rb.TestAssignAreaMakerLanesSynthetic 同一组输入，
// 期望 rbsim.Build(chart,1,0) 的 FinalSlot−9 = [0,6,1,TOP,4,5,0,5,5,4]，
// 对应编辑器 laneIdx=6−lane、x1=mainX[laneIdx]。
func TestDemoV379AreaMakerRandomLanes(t *testing.T) {
	a := newFixTestApp(t)
	a.editorSkin = demoSkinReflesia
	a.State.Version = 20
	a.State.FlyTime = 1000
	a.State.RandSeed = 1
	a.State.Notes = []chart.MNote{
		{ID: "r0", Side: chart.SideRed, Lane: 0, Time: 3000, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "r1", Side: chart.SideRed, Lane: 0, Time: 3300, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "top", Side: chart.SideRed, Lane: 1, Time: 3500, Kind: chart.KindNote, Top: chart.Bool(true)},
		{ID: "r3", Side: chart.SideRed, Lane: 0, Time: 3700, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "r4", Side: chart.SideRed, Lane: 0, Time: 6000, Kind: chart.KindLong, LongTime: chart.Num(800), Random: chart.Bool(true)},
		{ID: "r5", Side: chart.SideRed, Lane: 0, Time: 6300, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "b6", Side: chart.SideBlue, Lane: 0, Time: 3000, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "c7", Side: chart.SideRed, Lane: 0, Time: 9000, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "c8", Side: chart.SideRed, Lane: 5, Time: 9200, Kind: chart.KindNote}, // 链成员（自身固定轨5，应继承链首 lane5→laneIdx1）
		{ID: "r9", Side: chart.SideRed, Lane: 2, Time: 10000, Kind: chart.KindNote},
	}
	a.State.Chains = [][]string{{"c7", "c8"}}
	d := a.buildDemo()
	if len(d.notes) != len(a.State.Notes) {
		t.Fatalf("demo notes=%d want %d", len(d.notes), len(a.State.Notes))
	}
	type key struct {
		side chart.Side
		t    float64
	}
	byKey := map[key]demoObj{}
	for _, o := range d.notes {
		byKey[key{o.side, o.hitT}] = o
	}
	lanes := map[string]int{
		"r0": 0, "b6": 6, "r1": 1, "r3": 4, "r4": 5, "r5": 0, "c7": 5, "c8": 5, "r9": 4,
	}
	sideOf := map[string]chart.Side{
		"r0": chart.SideRed, "r1": chart.SideRed, "r3": chart.SideRed, "r4": chart.SideRed,
		"r5": chart.SideRed, "b6": chart.SideBlue, "c7": chart.SideRed, "c8": chart.SideRed, "r9": chart.SideRed,
	}
	timeOf := map[string]float64{
		"r0": 3000, "r1": 3300, "r3": 3700, "r4": 6000, "r5": 6300,
		"b6": 3000, "c7": 9000, "c8": 9200, "r9": 10000,
	}
	for id, lane := range lanes {
		o, ok := byKey[key{sideOf[id], timeOf[id]}]
		if !ok {
			t.Fatalf("找不到音符 %s", id)
		}
		want := demoRFMainX[6-lane] // 编辑器 laneIdx = 6 − rbsim lane
		if math.Abs(o.head.x1-want) > 1e-12 {
			t.Fatalf("%s x1=%v want laneIdx %d x=%v (rbsim lane=%d)", id, o.head.x1, 6-lane, want, lane)
		}
	}
	// TOP 音符仍走官方上排轨位（Position1 → topLane1 = 384/768）
	top, ok := byKey[key{chart.SideRed, 3500}]
	if !ok || math.Abs(top.head.x1-demoRFTopX[1]) > 1e-12 {
		t.Fatalf("TOP x1=%v want %v", top.head.x1, demoRFTopX[1])
	}
}