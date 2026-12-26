package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// 悠久反射子音符：父音符判定前隐藏；父命中/漏按后，子音符从父命中点在对方半场的镜像位置起跳，
// 飞向自身目标点，并在自身命中时刻到达。
func TestDemoReflectChildSpawnsFromParentJudge(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Version = 14
	a.State.FlyTime = 2400
	a.State.Notes = []chart.MNote{
		{ID: "src", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "refl", Side: chart.SideBlue, Lane: 4, Time: 3400, Kind: chart.KindNote},
	}
	a.State.Links = []chart.Link{{From: "src", To: "refl"}}
	d := a.buildDemo()
	si, ri := -1, -1
	for i := range d.notes {
		switch d.notes[i].id {
		case "src":
			si = i
		case "refl":
			ri = i
		}
	}
	if si < 0 || ri < 0 {
		t.Fatalf("未找到源/反射子音符: src=%d refl=%d notes=%d", si, ri, len(d.notes))
	}
	src, refl := &d.notes[si], &d.notes[ri]
	if refl.parentPlus1 != si+1 {
		t.Fatalf("反射子音符 parentPlus1=%d want %d", refl.parentPlus1, si+1)
	}
	if d.reflectReady(ri) {
		t.Fatal("父音符未判定前反射子音符应隐藏")
	}
	// 父命中（提前到 950ms）：子音符 950ms 从父命中点镜像坐标起跳
	d.headJudge[si] = 1
	d.headJudgeT[si] = 950
	d.syncReflectTrajs()
	if !d.reflectReady(ri) {
		t.Fatal("父音符判定后反射子音符应出现")
	}
	if refl.head.start != 950 || refl.head.hit != refl.hitT {
		t.Fatalf("反射子音符起跳/命中时刻 = %.1f/%.1f, want 950/%.1f", refl.head.start, refl.head.hit, refl.hitT)
	}
	sx, sy := refl.head.posAt(refl.head.start)
	if math.Abs(sx-(1-src.hx)) > 1e-9 || math.Abs(sy-(1-src.hy)) > 1e-9 {
		t.Fatalf("反射起跳点=(%.4f,%.4f), want 父命中镜像点=(%.4f,%.4f)", sx, sy, 1-src.hx, 1-src.hy)
	}
	ex, ey := refl.head.posAt(refl.hitT)
	if math.Abs(ex-refl.hx) > 1e-9 || math.Abs(ey-refl.hy) > 1e-9 {
		t.Fatalf("反射终点=(%.4f,%.4f), want 自身目标点=(%.4f,%.4f)", ex, ey, refl.hx, refl.hy)
	}
	// 父漏按（1200ms MISS）同样触发反射子音符起跳
	d.headJudge[si] = 2
	d.headJudgeT[si] = 1200
	d.syncReflectTrajs()
	if !d.reflectReady(ri) || refl.head.start != 1200 {
		t.Fatalf("父 MISS 后反射子音符未按判定时刻起跳: ready=%v start=%.1f", d.reflectReady(ri), refl.head.start)
	}
}

// 未按到的长按：头钉在判定线，光带在 longMs 内原地回缩到 0，随后按 7 步 1/60s、每步 −0.15 淡出。
func TestDemoMissedLongRetractsAndFades(t *testing.T) {
	tr := newDemoTrajTopY(0.5, 0.5, 0, false, 1000-2400, 1000, 1.0)
	o := demoObj{kind: demoObjLong, side: chart.SideRed, hitT: 1000, endT: 2600, longMs: 1600, hx: 0.5, hy: 1.0, head: tr}
	d := &demoState{notes: []demoObj{o}}
	d.ensureHeadState()

	if _, _, miss := d.longMissState(0, 999); miss {
		t.Fatal("到达判定线前不应进入漏按回缩状态")
	}
	scale, alpha, miss := d.longMissState(0, 1000)
	if !miss || math.Abs(scale-1) > 1e-9 || alpha != 1 {
		t.Fatalf("命中时刻漏按状态: miss=%v scale=%v alpha=%v", miss, scale, alpha)
	}
	scale, alpha, miss = d.longMissState(0, 1800)
	if !miss || math.Abs(scale-0.5) > 1e-9 || alpha != 1 {
		t.Fatalf("回缩中点: miss=%v scale=%v alpha=%v, want 0.5/1", miss, scale, alpha)
	}
	pts := longMissPoints(&d.notes[0], scale)
	if len(pts) != 2 {
		t.Fatalf("回缩光带点数=%d want 2", len(pts))
	}
	if math.Abs(pts[1].x-0.5) > 1e-9 || math.Abs(pts[1].y-1.0) > 1e-9 {
		t.Fatalf("漏按长按头未钉在判定点: %+v", pts[1])
	}
	if !(pts[0].y > 0.1125 && pts[0].y < 1.0) {
		t.Fatalf("回缩尾点应位于原尾点和判定点之间: %+v", pts[0])
	}
	scale, alpha, miss = d.longMissState(0, 2600)
	if !miss || scale != 0 || alpha != 1 {
		t.Fatalf("回缩结束时: miss=%v scale=%v alpha=%v, want 0/1", miss, scale, alpha)
	}
	step := 1000.0 / 60.0
	_, alpha, _ = d.longMissState(0, 2600+step+1)
	if math.Abs(float64(alpha)-0.85) > 1e-5 {
		t.Fatalf("淡出第 1 步 alpha=%v want 0.85", alpha)
	}
	_, alpha, _ = d.longMissState(0, 2600+7*step+1)
	if alpha > 0.0001 {
		t.Fatalf("淡出 7 步后 alpha=%v want 0", alpha)
	}
	// 命中头部的长按保持正常长按显示，不进入漏按回缩
	d.headJudge[0] = 1
	if _, _, miss := d.longMissState(0, 1800); miss {
		t.Fatal("已命中头部的长按不应走漏按回缩")
	}
}

// 难度 1/2（Basic/Medium）只显示左右两个绿点，难度 3/4（Hard/Special）才显示三个。
func TestDemoTopIdxsDifficulty(t *testing.T) {
	if got := demoTopIdxs(false); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Fatalf("Basic/Medium 绿点=%v want [0 2]", got)
	}
	if got := demoTopIdxs(true); len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("Hard/Special 绿点=%v want [0 1 2]", got)
	}
}