package ui

import (
	"math"
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
)

// TestDemoV325TopLanesByDifficulty 非 Hard 绿球落点只允许左右（0/2），中心 Lane 1 防御性交替重映射；
// Hard 才保留中心 0.5；TOP 轨/目标圈下标同步（Basic/Medium 2 个、Hard 3 个）。
func TestDemoV325TopLanesByDifficulty(t *testing.T) {
	notes := []chart.MNote{
		{ID: "t0", Side: chart.SideRed, Lane: 0, Top: chart.Bool(true), Time: 1000, Kind: chart.KindNote},
		{ID: "t1a", Side: chart.SideRed, Lane: 1, Top: chart.Bool(true), Time: 1500, Kind: chart.KindNote},
		{ID: "t1b", Side: chart.SideRed, Lane: 1, Top: chart.Bool(true), Time: 2000, Kind: chart.KindNote},
		{ID: "t2", Side: chart.SideRed, Lane: 2, Top: chart.Bool(true), Time: 2500, Kind: chart.KindNote},
	}
	// 悠久（6 代，默认皮肤）：所有难度都保留三条 TOP 轨（三个绿球目标圈），中心 lane 不再重映射。
	for _, diff := range []chart.Difficulty{chart.Basic, chart.Medium, chart.Hard, chart.Special} {
		a := newFixTestApp(t)
		a.State.Difficulty = diff
		a.State.Notes = notes
		d := a.buildDemo()
		if len(d.hits) != len(notes) {
			t.Fatalf("%s hits=%d want %d", diff, len(d.hits), len(notes))
		}
		if math.Abs(d.hits[1].x-0.5) > 1e-9 || math.Abs(d.hits[2].x-0.5) > 1e-9 {
			t.Fatalf("%s 悠久应保留中心绿球落点 0.5: %v %v", diff, d.hits[1].x, d.hits[2].x)
		}
	}
	// 经典皮肤：Basic/Medium 仍只有左右两轨，中心 lane 交替重映射；Hard 保留中心。
	for _, diff := range []chart.Difficulty{chart.Basic, chart.Medium} {
		a := newFixTestApp(t)
		a.editorSkin = demoSkinClassic
		a.State.Difficulty = diff
		a.State.Notes = notes
		d := a.buildDemo()
		remapped := 0
		for _, ev := range d.hits {
			if math.Abs(ev.x-0.5) < 1e-9 {
				t.Fatalf("经典 %s 非 Hard 不应出现中心绿球落点 0.5: %+v", diff, ev)
			}
			if math.Abs(ev.x-0.5) < 1e-9 {
				continue
			}
			remapped++
		}
		if remapped != len(notes) {
			t.Fatalf("经典 %s 两轨落点数=%d", diff, remapped)
		}
		if math.Abs(d.hits[1].x-d.hits[2].x) < 1e-9 {
			t.Fatalf("经典 %s 两颗中心绿球应交替映射到左右两侧: %v / %v", diff, d.hits[1].x, d.hits[2].x)
		}
	}
	// 经典 Hard：中心 lane 保留 0.5
	a := newFixTestApp(t)
	a.editorSkin = demoSkinClassic
	a.State.Difficulty = chart.Hard
	a.State.Notes = notes
	dh := a.buildDemo()
	if math.Abs(dh.hits[1].x-0.5) > 1e-9 || math.Abs(dh.hits[2].x-0.5) > 1e-9 {
		t.Fatalf("Hard 中心绿球应保留 0.5: %v %v", dh.hits[1].x, dh.hits[2].x)
	}
	if got := demoTopIdxs(false); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Fatalf("非 Hard TOP 轨下标=%v", got)
	}
	if got := demoTopIdxs(true); len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("Hard TOP 轨下标=%v", got)
	}
}

// TestDemoV325BigBangAndSwitch 检查 RBFF v20 BigBang/Switch 在演示里的事件、位置与素材尺寸口径。
func TestDemoV325BigBangAndSwitch(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Difficulty = chart.Basic
	a.State.Notes = []chart.MNote{
		{ID: "bbBig", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindBigBang},
		{ID: "bbSmall", Side: chart.SideRed, Lane: 3, Time: 2000, Kind: chart.KindBigBang},
		{ID: "sw", Side: chart.SideRed, Lane: 5, Time: 3000, Kind: chart.KindSwitch,
			SwitchPath: []chart.SwitchPoint{{Time: 3500, Route: 1}, {Time: 4000, Route: 2}}},
	}
	d := a.buildDemo()
	if len(d.notes) != 3 {
		t.Fatalf("notes=%d", len(d.notes))
	}
	if d.notes[0].kind != demoObjBigBang || !d.notes[0].big || d.notes[1].kind != demoObjBigBang || d.notes[1].big {
		t.Fatalf("BigBang 对象: %+v / %+v", d.notes[0], d.notes[1])
	}
	if d.notes[2].kind != demoObjSwitch || len(d.notes[2].nodes) != 3 || d.notes[2].nodes[2].t != 4000 {
		t.Fatalf("Switch 对象: %+v", d.notes[2])
	}
	// 事件：BigBang 各 1 条 + Switch 头/两个检查点 = 5 条
	if len(d.hits) != 5 {
		t.Fatalf("hits=%d want 5: %+v", len(d.hits), d.hits)
	}
	if math.Abs(d.hits[0].x-demoRFMainX[1]) > 1e-9 {
		t.Fatalf("v20 type3 pos0 宽变体重映射主轨1 x=%v want %v", d.hits[0].x, demoRFMainX[1])
	}
	if math.Abs(d.hits[1].x-demoRFMainX[3]) > 1e-9 {
		t.Fatalf("BigBang small pos3 x=%v want %v", d.hits[1].x, demoRFMainX[3])
	}
	if math.Abs(d.hits[2].x-demoRFMainX[5]) > 1e-9 {
		t.Fatalf("Switch lane5 x=%v want %v", d.hits[2].x, demoRFMainX[5])
	}
	if d.hits[3].t != 3500 || d.hits[4].t != 4000 || !d.hits[3].noCharge || !d.hits[4].noCharge {
		t.Fatalf("Switch 检查点事件: %+v / %+v", d.hits[3], d.hits[4])
	}
	if demoVersion(&a.State, a.State.Notes) != 20 {
		t.Fatalf("含 BigBang/Switch 应升到 v20")
	}
	for _, n := range []chart.MNote{
		{Kind: chart.KindBigBang, Lane: 0}, {Kind: chart.KindBigBang, Lane: 6},
		{Kind: chart.KindBigBang, Lane: 1}, {Kind: chart.KindBigBang, Lane: 3}, {Kind: chart.KindBigBang, Lane: 5},
		{Kind: chart.KindSwitch, Lane: 2},
	} {
		if !demoIsVertical(&n, 0, 20) {
			t.Fatalf("新音符应恒为纵向: %+v", n)
		}
	}
	// v3.76：原始悠久 rbsim/runtime.go 的 slide（v20 type3）重映射：
	// 0→主轨1（宽）、1/2→1、3→3、4/5→5、6→5（宽）。
	for _, tc := range []struct{ pos, lane int }{
		{0, 1}, {1, 1}, {2, 1}, {3, 3}, {4, 5}, {5, 5}, {6, 5},
	} {
		if got := demoBigBangLane(tc.pos); got != tc.lane {
			t.Fatalf("type3 pos=%d 重映射轨=%d want %d", tc.pos, got, tc.lane)
		}
	}
	if !demoBigBangBig(0) || !demoBigBangBig(6) || demoBigBangBig(1) || demoBigBangBig(3) || demoBigBangBig(5) {
		t.Fatalf("宽变体应仅 pos 0/6")
	}
}

// TestDemoV325AssetsAndHowto 校验内嵌的官方语音/教程页/BigBang/Switch 素材齐全，
// 以及教程弹层几何落在场地可用区内。
func TestDemoV325AssetsAndHowto(t *testing.T) {
	if len(demoVoiceNames) != 18 {
		t.Fatalf("Classic 语音应为 18 个，实际 %d", len(demoVoiceNames))
	}
	for _, name := range demoSENames {
		if _, err := assets.Read("se/" + name + ".m4a"); err != nil {
			t.Fatalf("SE 未内嵌 %s: %v", name, err)
		}
	}
	for _, name := range demoVoiceNames {
		b, err := assets.Read("voice/" + name + ".m4a")
		if err != nil || len(b) < 1000 {
			t.Fatalf("语音未内嵌 %s: %v (%d B)", name, err, len(b))
		}
	}
	for _, n := range []string{
		"obj_bigbang_big_red", "obj_bigbang_big_blue", "obj_bigbang_small_red", "obj_bigbang_small_blue",
		"swich_on", "swich_off_00", "swich_long_body_on", "swich_long_body_off",
	} {
		b, err := assets.Read("rf/" + n + ".png")
		if err != nil || len(b) < 200 || string(b[:4]) != "\x89PNG" {
			t.Fatalf("rf 素材未内嵌/非 PNG %s: %v", n, err)
		}
	}
	for i := 1; i <= demoHowtoPageCount; i++ {
		b, err := assets.Read("howto/how_" + string(rune('0'+i)) + ".png")
		if err != nil || len(b) < 1000 || string(b[:4]) != "\x89PNG" {
			t.Fatalf("教程页 how_%d 未内嵌/非 PNG: %v (%d B)", i, err, len(b))
		}
	}
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	L := demoLayoutAt(c, false)
	if L.howtoBtn.w() <= 0 || L.howtoBtn.h() <= 0 {
		t.Fatalf("玩法说明按钮矩形无效: %+v", L.howtoBtn)
	}
	panel, img, prev, next, closeR := demoHowtoRects(L)
	if panel.T < L.areaTop-0.5 || panel.B > L.areaBot+0.5 || panel.L < 0 || panel.R > L.w {
		t.Fatalf("教程弹层超出场地: panel=%+v area=(%v,%v)", panel, L.areaTop, L.areaBot)
	}
	if img.w() <= 0 || img.h() <= 0 || prev.R > next.L || closeR.L < panel.L {
		t.Fatalf("教程弹层子矩形异常: img=%+v prev=%+v next=%+v close=%+v", img, prev, next, closeR)
	}
	if L.pResumeBtn.T < L.midY() || L.pExitBtn.R > L.w {
		t.Fatalf("暂停面板按钮异常: %+v %+v", L.pResumeBtn, L.pExitBtn)
	}
	// 打开/关闭教程弹层：页面切换 + 关闭恢复
	a.State.Notes = demoTestNotes()
	d := a.buildDemo()
	d.active = true
	d.phase = demoPaused
	a.demo = d
	a.openDemoHowto(1)
	if d.howtoPage != 1 || d.howtoWasPlay {
		t.Fatalf("openDemoHowto 状态异常: page=%d wasPlay=%v", d.howtoPage, d.howtoWasPlay)
	}
	a.demoHowtoStep(1)
	if d.howtoPage != 2 {
		t.Fatalf("翻页失败: %d", d.howtoPage)
	}
	a.demoHowtoStep(-1)
	a.demoHowtoStep(-1)
	if d.howtoPage != demoHowtoPageCount {
		t.Fatalf("上一页应循环到末页: %d", d.howtoPage)
	}
	a.closeDemoHowto()
	if d.howtoPage != 0 {
		t.Fatalf("关闭失败: %d", d.howtoPage)
	}
}
