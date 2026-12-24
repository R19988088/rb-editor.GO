package ui

import (
	"testing"

	"rbeditor/internal/chart"
)

// TestPlacementVoPolarity 回归：不勾选「直着下落（VO）」= 普通入场（voFlag 0，演示有随机入场角度）；
// 勾选后新音符才带 vo=2（直落）；随机轨道强制普通入场（vo=false）。
func TestPlacementVoPolarity(t *testing.T) {
	a := newFixTestApp(t)
	if a.State.Place.Vo {
		t.Fatal("默认应不勾选「直着下落（VO）」")
	}
	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	layout := chart.LayoutClassic
	if a.State.SplitTop {
		layout = chart.LayoutSplit
	}
	laneX := float32(chart.MainLaneX(chart.SideRed, 2, layout))
	placeNote := func(dy float32) chart.MNote {
		sx := g.fieldL + laneX*g.fs
		sy := g.fieldT + (g.judgeY-dy)*g.fs
		a.MouseMove(sx, sy)
		a.MouseDown(sx, sy, 0, 0)
		a.MouseUp(sx, sy, 0, 0)
		if len(a.State.Notes) == 0 {
			t.Fatal("点击场地未放置音符")
		}
		return a.State.Notes[len(a.State.Notes)-1]
	}

	// 1) 默认：新音符普通入场 vo=false（演示里 x0 抽签，有角度）
	if n := placeNote(200); n.IsVo() || n.IsRandom() {
		t.Fatalf("默认新音符应为普通入场（vo=false, random=false）: %+v", n)
	}

	// 与 toolbar_click.go 相同的布局推算
	m := a.tbLayout(c)
	d := a.tbDims(c)
	secX := float32(12)
	_ = secX
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	bx := float32(12) + c.bw + 10
	bw := secW - 2*c.bw - 20
	_ = bw
	ys := float32(menuBarH + tbTopPad - a.tbScroll)
	if d.hasMeter {
		ys += d.hMeter + tbCardGap
	}
	clickChk := func(x, y float32) {
		a.MouseDown(x, y, 0, 0)
		a.MouseUp(x, y, 0, 0)
	}
	// 2) 点「直着下落（VO）」复选框 → 勾上
	ys4 := ys + d.h1 + tbCardGap + d.h2 + tbCardGap + d.h3 + tbCardGap
	by4 := ys4 + d.padTop + d.titleH + 8
	divY := by4 + d.lhSub + 6 + d.speedH + 10
	clickChk(bx+20, divY+1+9+tbCheckH/2)
	if !a.State.Place.Vo {
		t.Fatal("点击后应勾选「直着下落（VO）」")
	}
	if n := placeNote(150); !n.IsVo() || n.IsRandom() {
		t.Fatalf("勾选 VO 后新音符应为 vo=true(random=false): %+v", n)
	}

	// 3) 点「随机轨道」→ 自动取消 VO，新音符普通入场且随机
	ys3 := ys + d.h1 + tbCardGap + d.h2 + tbCardGap
	by3 := ys3 + d.padTop + d.titleH + 8
	clickChk(bx+20, by3+tbCheckH/2)
	if a.State.Place.Vo || !a.State.Place.Random {
		t.Fatalf("勾随机后应自动取消 VO: %+v", a.State.Place)
	}
	if n := placeNote(100); n.IsVo() || !n.IsRandom() {
		t.Fatalf("随机音符应为普通入场（vo=false, random=true）: %+v", n)
	}
}