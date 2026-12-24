package ui

import (
	"testing"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// TestDiffTabLevelDrag 顶部难度页签：显示四个难度各自的等级（info.Levels，默认 0），
// 在页签上左右拖拽调整该难度的等级（每 8px 一级，钳到 1..12），没拖动的点击仍然切换难度。
func TestDiffTabLevelDrag(t *testing.T) {
	a := newFixTestApp(t)
	a.Render()
	g := a.menuBarGeom(newCanvas(a, a.r))
	if len(g.tabs) != len(diffLabels) {
		t.Fatalf("tabs=%d", len(g.tabs))
	}
	for i, d := range diffLabels {
		if got := a.diffTabLevelText(d); got != "0" {
			t.Fatalf("%s 等级文本=%q want 0", d, got)
		}
		if g.tabs[i].w() < 60 {
			t.Fatalf("页签 %s 宽度没给等级留位: %v", d, g.tabs[i])
		}
	}

	// 先切到 Hard（点页签，不拖动）
	g = a.menuBarGeom(newCanvas(a, a.r))
	clickAt(a, (g.tabs[2].L+g.tabs[2].R)/2, (g.tabs[2].T+g.tabs[2].B)/2)
	if a.State.Difficulty != chart.Hard {
		t.Fatalf("点击 Hard 没切难度: %v", a.State.Difficulty)
	}

	// 当前难度 Hard：在 Hard 页签上向右拖 24px → Hard 等级 3（0 + 24/8），难度不变
	g = a.menuBarGeom(newCanvas(a, a.r))
	h := g.tabs[2]
	cx, cy := (h.L+h.R)/2, (h.T+h.B)/2
	a.MouseMove(cx, cy)
	a.MouseDown(cx, cy, 0, 0)
	a.MouseMove(cx+24, cy)
	if a.State.Difficulty != chart.Hard || a.diffLevelValue(chart.Hard) != 3 {
		t.Fatalf("拖 Hard: diff=%v lv=%v want Hard 3", a.State.Difficulty, a.diffLevelValue(chart.Hard))
	}
	if !a.State.Dirty {
		t.Fatal("拖拽后应标记 Dirty")
	}
	a.MouseUp(cx+24, cy, 0, 0)
	if a.State.Difficulty != chart.Hard || a.diffLevelValue(chart.Hard) != 3 {
		t.Fatalf("松手后: diff=%v lv=%v", a.State.Difficulty, a.diffLevelValue(chart.Hard))
	}
	if a.project.meta.Info.Levels == nil || a.project.meta.Info.Levels.Hard != 3 {
		t.Fatalf("Info.Levels=%+v", a.project.meta.Info.Levels)
	}
	if got := a.diffTabLevelText("Hard"); got != "3" {
		t.Fatalf("Hard 页签显示=%q want 3", got)
	}

	// 继续向右拖远超范围：钳到 12
	a.MouseMove(cx, cy)
	a.MouseDown(cx, cy, 0, 0)
	a.MouseMove(cx+1000, cy)
	if a.diffLevelValue(chart.Hard) != diffLevelMax {
		t.Fatalf("向右越界未钳到 %d: %v", diffLevelMax, a.diffLevelValue(chart.Hard))
	}
	a.MouseUp(cx+1000, cy, 0, 0)
	if got := a.diffTabLevelText("Hard"); got != "12" {
		t.Fatalf("Hard 页签显示=%q want 12", got)
	}

	// 非当前难度：在 Basic 页签上拖 +16 → Basic = 2，不切难度
	b := a.menuBarGeom(newCanvas(a, a.r)).tabs[0]
	bx, by := (b.L+b.R)/2, (b.T+b.B)/2
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx+16, by)
	a.MouseUp(bx+16, by, 0, 0)
	if a.State.Difficulty != chart.Hard {
		t.Fatalf("拖 Basic 不应切难度: %v", a.State.Difficulty)
	}
	if got := a.diffLevelValue(chart.Basic); got != 2 {
		t.Fatalf("Basic 等级=%v want 2", got)
	}
	if got := a.diffTabLevelText("Basic"); got != "2" {
		t.Fatalf("Basic 页签显示=%q want 2", got)
	}
	if a.project.meta.Info.Levels.Hard != 12 {
		t.Fatalf("拖 Basic 不应改 Hard: %+v", a.project.meta.Info.Levels)
	}

	// 没拖动的点击仍切难度：点 Basic → 切到 Basic
	g = a.menuBarGeom(newCanvas(a, a.r))
	b = g.tabs[0]
	clickAt(a, (b.L+b.R)/2, (b.T+b.B)/2)
	if a.State.Difficulty != chart.Basic {
		t.Fatalf("点击 Basic 没切难度: %v", a.State.Difficulty)
	}

	// 位移 < 3px 不算拖拽：仍按点击切难度；Medium 未设置（0），向左拖钳到 1
	g = a.menuBarGeom(newCanvas(a, a.r))
	m := g.tabs[1]
	mx, my := (m.L+m.R)/2, (m.T+m.B)/2
	a.MouseMove(mx, my)
	a.MouseDown(mx, my, 0, 0)
	a.MouseMove(mx+2, my)
	a.MouseUp(mx+2, my, 0, 0)
	if a.State.Difficulty != chart.Medium {
		t.Fatalf("2px 位移应按点击切到 Medium: %v", a.State.Difficulty)
	}
	if got := a.diffLevelValue(chart.Medium); got != 0 {
		t.Fatalf("2px 位移不应改 Medium 等级: %v", got)
	}

	// 现在 Medium 是当前难度：向左拖 → 未设置(0) 钳到下限 1
	a.MouseMove(mx, my)
	a.MouseDown(mx, my, 0, 0)
	a.MouseMove(mx-40, my)
	if got := a.diffLevelValue(chart.Medium); got != diffLevelMin {
		t.Fatalf("向左越界未钳到 %d: %v", diffLevelMin, got)
	}
	a.MouseUp(mx-40, my, 0, 0)
	if got := a.diffTabLevelText("Medium"); got != "1" {
		t.Fatalf("Medium 页签显示=%q want 1", got)
	}

	// 往右拖回：1 + round(32/8)=5
	a.MouseMove(mx, my)
	a.MouseDown(mx, my, 0, 0)
	a.MouseMove(mx+32, my)
	a.MouseUp(mx+32, my, 0, 0)
	if got := a.diffLevelValue(chart.Medium); got != 5 {
		t.Fatalf("Medium 等级=%v want 5", got)
	}

	// 已导入的等级（如 9）显示与拖拽都正常，且不改 Info 其它字段
	a.project.meta.Info.Levels = &rb.Levels{Basic: 2, Medium: 5, Hard: 9}
	if got := a.diffTabLevelText("Hard"); got != "9" {
		t.Fatalf("Hard 显示=%q want 9", got)
	}
}
