package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// v3.78：补齐悠久（6 代）音符遗漏规则——
//  1) 同押/斜向环按原始 RBFF magic 位（bit0 sim、bit1 diagonal）而不是 MarkSim 推断；
//  2) Switch SOP 检查点 route 低两位接送同押/斜向环；
//  3) Slide 小号（raw 1/2/4/5）±64 逻辑像素外移（rbsim geometry.go XSlot）。
func TestDemoV378SimAndDiagFromRawFlags(t *testing.T) {
	a := newFixTestApp(t)
	plain := func(v bool) *bool { return &v }
	a.State.Notes = []chart.MNote{
		// 同刻同侧：a 的 raw bit0+bit1 置位（同押环+斜向环），b 的 raw bit0 未置位（MarkSim 会误判）。
		{ID: "a", Side: chart.SideRed, Lane: 1, Time: 2000, Kind: chart.KindNote, Plain: plain(true), Raw: &chart.NoteRaw{ExtraFlags: 0x02}},
		{ID: "b", Side: chart.SideRed, Lane: 3, Time: 2000, Kind: chart.KindNote, Plain: plain(false)},
		// 无 Plain 字段（手工谱面）：回退 MarkSim，同刻同侧两音都应有环，但都不应斜向。
		{ID: "c", Side: chart.SideRed, Lane: 1, Time: 1500, Kind: chart.KindNote},
		{ID: "d", Side: chart.SideRed, Lane: 3, Time: 1500, Kind: chart.KindNote},
		// Slide 永不画同押环。
		{ID: "big", Side: chart.SideRed, Lane: 1, Time: 2500, Kind: chart.KindBigBang, Plain: plain(true),
			SlidePath: []chart.SlidePoint{{Lane: 1, Time: 2500}, {Lane: 3, Time: 2600}}},
		// Switch 检查点 route 原样进入节点。
		{ID: "sw", Side: chart.SideRed, Lane: 3, Time: 3000, Kind: chart.KindSwitch, Plain: plain(true),
			SwitchPath: []chart.SwitchPoint{{Time: 3200, Route: 1}, {Time: 3400, Route: 3}}},
	}
	d := a.buildDemo()
	byID := map[string]*demoObj{}
	for i := range d.notes {
		byID[d.notes[i].id] = &d.notes[i]
	}
	if o := byID["a"]; o == nil || !o.sim || !o.diag {
		t.Fatalf("a 应按 raw bit0+bit1 同时开启 sim/diag: %+v", o)
	}
	if o := byID["b"]; o == nil || o.sim || o.diag {
		t.Fatalf("b raw bit0=false 不应画同押环: %+v", o)
	}
	if o := byID["c"]; o == nil || !o.sim || o.diag {
		t.Fatalf("c 手工谱面应回退 MarkSim 开环且非斜向: %+v", o)
	}
	if o := byID["d"]; o == nil || !o.sim || o.diag {
		t.Fatalf("d 手工谱面应回退 MarkSim 开环且非斜向: %+v", o)
	}
	if o := byID["big"]; o == nil || o.sim || o.diag {
		t.Fatalf("Slide 不应画同押环: %+v", o)
	}
	sw := byID["sw"]
	if sw == nil || len(sw.nodes) != 3 {
		t.Fatalf("switch 节点数异常: %+v", sw)
	}
	if sw.nodes[1].route != 1 || sw.nodes[2].route != 3 {
		t.Fatalf("switch 检查点 route 未保留: %+v", sw.nodes)
	}
}

func TestDemoV378BigBangSmallOffset(t *testing.T) {
	W := 768.0
	near := func(name string, got, want float64) {
		if math.Abs(got-want) > 1e-6 {
			t.Fatalf("%s=%.6f want %.6f", name, got, want)
		}
	}
	// 大号 0/6 与中号 3 不偏移；小号 1/2 外移到主轨1中心−64、4/5 到主轨5中心+64。
	near("pos0", demoBigBangXIn(0, &demoLanesReflesia), 192/W)
	near("pos1", demoBigBangXIn(1, &demoLanesReflesia), 128/W)
	near("pos2", demoBigBangXIn(2, &demoLanesReflesia), 128/W)
	near("pos3", demoBigBangXIn(3, &demoLanesReflesia), 384/W)
	near("pos4", demoBigBangXIn(4, &demoLanesReflesia), 640/W)
	near("pos5", demoBigBangXIn(5, &demoLanesReflesia), 640/W)
	near("pos6", demoBigBangXIn(6, &demoLanesReflesia), 576/W)
}