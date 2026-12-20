package ui

import (
	"testing"

	"rbeditor/internal/chart"
)

// TestEditorJustReflecToggleAndAsset 轨道卡片 JustReflec 开关：应用到选中普通音符并换金色贴图，
// 与随机轨道互斥；长按/上排不保留标志。
func TestEditorJustReflecToggleAndAsset(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "t1", Side: chart.SideRed, Lane: 0, Time: 1200, Kind: chart.KindNote, Top: chart.Bool(true)},
		{ID: "l1", Side: chart.SideBlue, Lane: 1, Time: 1400, Kind: chart.KindLong, LongTime: chart.Num(300)},
	}
	a.State.Selected = []string{"n1", "t1", "l1"}

	on := true
	a.patchPlace(chart.PlacementPatch{JustReflec: &on})
	if !a.State.Place.JustReflec {
		t.Fatal("Place.JustReflec 未置位")
	}
	if !a.State.Notes[0].IsJustReflec() {
		t.Fatalf("选中普通音符未获得 isJustReflec: %+v", a.State.Notes[0])
	}
	if a.State.Notes[1].JustReflec != nil || a.State.Notes[2].JustReflec != nil {
		t.Fatalf("TOP/长按不应保留 isJustReflec: %+v / %+v", a.State.Notes[1], a.State.Notes[2])
	}
	asset, sz := noteAsset(&a.State.Notes[0], false)
	if asset != "parts/justreflec_red" || sz != 36 {
		t.Fatalf("金色普通音符贴图=%q/%v", asset, sz)
	}
	blue := chart.MNote{Kind: chart.KindNote, Side: chart.SideBlue, JustReflec: chart.Bool(true)}
	if asset, _ := noteAsset(&blue, false); asset != "parts/justreflec_blue" {
		t.Fatalf("蓝方金色音符贴图=%q", asset)
	}

	// 打开随机轨道会关闭 JustReflec，并清掉选中音符上的标志。
	a.patchPlace(chart.PlacementPatch{Random: &on})
	if a.State.Place.JustReflec || !a.State.Place.Random {
		t.Fatalf("Random 与 JustReflec 未互斥: %+v", a.State.Place)
	}
	if a.State.Notes[0].IsJustReflec() {
		t.Fatalf("切随机轨道后仍保留 isJustReflec: %+v", a.State.Notes[0])
	}
}
