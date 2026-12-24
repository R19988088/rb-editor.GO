package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// v3.51：悠久（6 代）官方判定字 caption 动画测试。
// 数据源：gmparts.anim.json 的 judge_just / judge_great / judge_good / judge_keep / judge_miss 场景。

func demoV351Near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

func TestDemoV351CaptionJustTable(t *testing.T) {
	var q [2]demoRFCaptionQuad
	if n := demoRFCaptionQuads(demoRFCapJust, 0, &q); n != 2 {
		t.Fatalf("just 第 0 帧应为主字+残影 2 个矩形，实际 %d", n)
	}
	if q[0].name != "just_00" || !demoV351Near(q[0].w, 55.2) || !demoV351Near(q[0].h, 24) || q[0].add || !demoV351Near(q[0].alpha, 1) {
		t.Fatalf("just 帧0主字异常：%+v", q[0])
	}
	if !q[1].add || !demoV351Near(q[1].alpha, 0.796) || !demoV351Near(q[1].y, -7) {
		t.Fatalf("just 帧0残影异常（应加法、alpha≈0.796）：%+v", q[1])
	}
	// 第 4 帧：切到 judge_just_02，放大到 1.10（92×40 × 1.10 = 101.2×44）
	if n := demoRFCaptionQuads(demoRFCapJust, 4, &q); n != 2 || q[0].name != "just_02" || !demoV351Near(q[0].w, 101.2) || !demoV351Near(q[0].h, 44) {
		t.Fatalf("just 帧4异常：n=%d %+v", n, q)
	}
	// 第 15 帧：残影 alpha 归零（仍返回 2 个矩形，绘制时按 alpha<=0 跳过）
	if n := demoRFCaptionQuads(demoRFCapJust, 15, &q); n != 2 || q[1].alpha != 0 {
		t.Fatalf("just 帧15残影应 alpha=0：n=%d %+v", n, q[1])
	}
	// 第 16 帧起：稳定态 0.99（91×39.6），单矩形，贴图每 2 帧轮换 00→01→02→03→00
	for _, tc := range []struct {
		frame int
		name  string
	}{{16, "just_00"}, {18, "just_01"}, {20, "just_02"}, {22, "just_03"}, {24, "just_00"}, {29, "just_02"}} {
		if n := demoRFCaptionQuads(demoRFCapJust, tc.frame, &q); n != 1 || q[0].name != tc.name || !demoV351Near(q[0].w, 91) || !demoV351Near(q[0].h, 39.6) {
			t.Fatalf("just 帧%d：n=%d %+v want name=%s 91×39.6", tc.frame, n, q[0], tc.name)
		}
	}
}

func TestDemoV351CaptionRamps(t *testing.T) {
	var q [2]demoRFCaptionQuad
	// great：纵向 0→0.24→…→1.20→1.10 后保持，宽恒 124
	wantGreat := []float32{0, 0.24, 0.48, 0.72, 0.96, 1.2, 1.1, 1.1}
	for i, s := range wantGreat {
		if n := demoRFCaptionQuads(demoRFCapGreat, i, &q); n != 1 || q[0].name != "great" || !demoV351Near(q[0].w, 124) || !demoV351Near(q[0].h, 32*s) {
			t.Fatalf("great 帧%d：%+v want h=%v", i, q[0], 32*s)
		}
	}
	// good / keep：纵向 0→0.2→0.4→0.6→0.8 后保持
	wantGood := []float32{0, 0.2, 0.4, 0.6, 0.8, 0.8}
	for i, s := range wantGood {
		if n := demoRFCaptionQuads(demoRFCapGood, i, &q); n != 1 || q[0].name != "good" || !demoV351Near(q[0].w, 116) || !demoV351Near(q[0].h, 32*s) {
			t.Fatalf("good 帧%d：%+v want h=%v", i, q[0], 32*s)
		}
		if n := demoRFCaptionQuads(demoRFCapKeep, i, &q); n != 1 || q[0].name != "keep" || !demoV351Near(q[0].w, 96) || !demoV351Near(q[0].h, 32*s) {
			t.Fatalf("keep 帧%d：%+v want h=%v", i, q[0], 32*s)
		}
	}
	// miss：alpha 25/83/139/197/255 渐显，dy −10→0，之后保持
	wantAlpha := []float32{0.098, 0.325, 0.545, 0.773, 1, 1}
	wantDY := []float32{-10, -7.5, -5, -2.5, 0, 0}
	for i := range wantAlpha {
		if n := demoRFCaptionQuads(demoRFCapMiss, i, &q); n != 1 || q[0].name != "miss" || !demoV351Near(q[0].alpha, wantAlpha[i]) || !demoV351Near(q[0].y, -16+wantDY[i]) || !demoV351Near(q[0].w, 92) || !demoV351Near(q[0].h, 32) {
			t.Fatalf("miss 帧%d：%+v want alpha=%v dy=%v", i, q[0], wantAlpha[i], wantDY[i])
		}
	}
}

func TestDemoV351CaptionGradeAndAnchor(t *testing.T) {
	if g := demoRFCaptionGrade(demoFx{judge: demoJudgeJust}); g != demoRFCapJust {
		t.Fatalf("JUST grade=%d", g)
	}
	if g := demoRFCaptionGrade(demoFx{judge: demoJudgeJust, keep: true, small: true}); g != demoRFCapKeep {
		t.Fatalf("KEEP grade=%d", g)
	}
	if g := demoRFCaptionGrade(demoFx{judge: demoJudgeGreat}); g != demoRFCapGreat {
		t.Fatalf("GREAT grade=%d", g)
	}
	if g := demoRFCaptionGrade(demoFx{judge: demoJudgeGood}); g != demoRFCapGood {
		t.Fatalf("GOOD grade=%d", g)
	}
	if g := demoRFCaptionGrade(demoFx{judge: demoJudgeMiss}); g != demoRFCapMiss {
		t.Fatalf("MISS grade=%d", g)
	}

	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	L1 := demoLayoutAtMode(c, false, true)
	cases := []struct {
		name     string
		L        demoLayout
		f        demoFx
		wantX, y float32
	}{
		{"1P 普通左列", L1, demoFx{x: 0.10, side: chart.SideRed, judge: demoJudgeJust}, 192, 1028},
		{"1P 普通中列", L1, demoFx{x: 0.50, side: chart.SideRed, judge: demoJudgeGood}, 384, 1028},
		{"1P 普通右列", L1, demoFx{x: 0.90, side: chart.SideRed, judge: demoJudgeGreat}, 576, 1028},
		{"1P TOP 左列", L1, demoFx{x: 0.10, side: chart.SideRed, judge: demoJudgeJust, top: true}, 128, 801},
		{"1P TOP 右列", L1, demoFx{x: 0.90, side: chart.SideRed, judge: demoJudgeJust, top: true}, 640, 801},
		{"1P TOP MISS 归普通列/行", L1, demoFx{x: 0.10, side: chart.SideRed, judge: demoJudgeMiss, top: true}, 192, 1028},
	}
	for _, tc := range cases {
		x, y := demoRFCaptionAnchor(tc.L, tc.f)
		if !demoV351Near(x, tc.wantX) || !demoV351Near(y, tc.y) {
			t.Fatalf("%s：anchor=(%v,%v) want (%v,%v)", tc.name, x, y, tc.wantX, tc.y)
		}
	}

	// 2P 双人（上 2P 蓝侧翻转）：普通 y=204+80=284，TOP y=431+80=511
	L2 := demoLayoutAtMode(c, true, true)
	if x, y := demoRFCaptionAnchor(L2, demoFx{x: 0.50, side: chart.SideBlue, judge: demoJudgeJust}); x != 384 || y != 284 {
		t.Fatalf("2P 普通 anchor=(%v,%v) want (384,284)", x, y)
	}
	if x, y := demoRFCaptionAnchor(L2, demoFx{x: 0.50, side: chart.SideBlue, judge: demoJudgeJust, top: true}); x != 384 || y != 511 {
		t.Fatalf("2P TOP anchor=(%v,%v) want (384,511)", x, y)
	}
	// 单人蓝侧不翻转为 upper：仍按 1P 下方行
	if _, y := demoRFCaptionAnchor(L1, demoFx{x: 0.50, side: chart.SideBlue, judge: demoJudgeJust}); y != 1028 {
		t.Fatalf("单人蓝侧不应走上排，y=%v want 1028", y)
	}
}

func TestDemoV351CaptionDraw(t *testing.T) {
	for _, n := range []string{"rf/judge_just_00", "rf/judge_just_01", "rf/judge_just_02", "rf/judge_just_03", "rf/judge_great", "rf/judge_good", "rf/judge_keep", "rf/judge_miss"} {
		demoV346AssetExists(t, n)
	}
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	L := demoLayoutAtMode(c, false, true)

	just := demoFx{x: 0.5, y: 1, side: chart.SideRed, judge: demoJudgeJust, top: false}
	for _, fr := range []int{0, 1, 4, 8, 15, 16, 24, 29} {
		if !a.drawDemoRfCaption6(c, L, just, fr) {
			t.Fatalf("JUST 帧 %d 应成功绘制", fr)
		}
	}
	// 超出 30 帧字幕寿命：视为已处理（不再回落矢量字）
	if !a.drawDemoRfCaption6(c, L, just, 30) {
		t.Fatalf("超出字幕寿命应返回 true（已处理，不回落文字）")
	}
	for _, f := range []demoFx{
		{x: 0.2, side: chart.SideRed, judge: demoJudgeGreat},
		{x: 0.4, side: chart.SideBlue, judge: demoJudgeGood},
		{x: 0.6, side: chart.SideRed, judge: demoJudgeJust, keep: true, small: true},
		{x: 0.8, side: chart.SideRed, judge: demoJudgeMiss},
		{x: 0.5, side: chart.SideRed, judge: demoJudgeJust, top: true},
	} {
		if !a.drawDemoRfCaption6(c, L, f, 2) {
			t.Fatalf("判定字应可绘制：%+v", f)
		}
	}
	// JustReflec 不走判定字 caption
	if a.drawDemoRfCaption6(c, L, demoFx{x: 0.5, side: chart.SideRed, judge: demoJudgeJust, jreflec: true}, 2) {
		t.Fatalf("jreflec 不应绘制判定字 caption")
	}
	// p 进度 → 60fps 帧号换算：p=0.5 → 17 帧；p≥30/34 时不再绘制
	p := float32(0.5)
	if got := int(p*demoFxLifeFrames + 0.5); got != 17 {
		t.Fatalf("帧号换算异常：%d", got)
	}
}

// TestDemoV351EntryWaitScale 校验悠久（6 代）音源物件入场等待一拍：
// 入场等待拍 = 60000/到达时 BPM（官方 source_entry_steps）；等待期内停在入场线，
// head_scale=0.7+0.3·entry_alpha、opacity=entry_alpha；经典皮肤不启用（wait=0）。
func TestDemoV351EntryWaitScale(t *testing.T) {
	a := newFixTestApp(t)
	a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 120}} // 一拍 500ms
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 3, Time: 3000, Kind: chart.KindNote},
	}
	d := a.buildDemo()
	a.demo = d
	if len(d.notes) != 1 {
		t.Fatalf("notes=%d want 1", len(d.notes))
	}
	o := &d.notes[0]
	tr := o.head
	if !demoV351Near(float32(tr.wait), 500) || !demoV351Near(float32(tr.baseWait), 500) {
		t.Fatalf("入场等待拍 wait=%v baseWait=%v want 500ms", tr.wait, tr.baseWait)
	}
	if tr.hit-tr.start != 2400 {
		t.Fatalf("飞行段时长=%v want 2400（等待拍不计入起飞时刻）", tr.hit-tr.start)
	}
	if spawn := tr.spawnAt(); !demoV351Near(float32(spawn), float32(tr.start-500)) {
		t.Fatalf("spawnAt=%v want start-500=%v", spawn, tr.start-500)
	}
	// demo 起点应覆盖入场等待（startMS = 最早 spawnAt）
	if !demoV351Near(float32(d.startMS), float32(tr.spawnAt())) {
		t.Fatalf("startMS=%v want spawnAt=%v", d.startMS, tr.spawnAt())
	}
	// 等待期中段：停在入场点（k<0 夹到 k=0）、缩放 0.85、透明度 0.5
	mid := tr.spawnAt() + 250
	if k := tr.kAt(mid); k >= 0 {
		t.Fatalf("等待期 k=%v 应 <0", k)
	}
	x, y := tr.posAt(mid)
	if demoV351Near(float32(x), float32(tr.x0)) == false || demoV351Near(float32(y), float32(demoYStart)) == false {
		t.Fatalf("等待期位置=(%v,%v) 应停在入场点 (%v,%v)", x, y, tr.x0, demoYStart)
	}
	if e := tr.entryAlphaAt(mid); !demoV351Near(e, 0.5) {
		t.Fatalf("等待中段 entry_alpha=%v want 0.5", e)
	}
	if s := tr.entryScaleAt(mid); !demoV351Near(s, 0.85) {
		t.Fatalf("等待中段 scale=%v want 0.85", s)
	}
	if e := tr.entryAlphaAt(tr.spawnAt()); e != 0 {
		t.Fatalf("入场瞬间 entry_alpha=%v want 0", e)
	}
	if s := tr.entryScaleAt(tr.spawnAt()); !demoV351Near(s, 0.7) {
		t.Fatalf("入场瞬间 scale=%v want 0.7", s)
	}
	if e, s := tr.entryAlphaAt(tr.start), tr.entryScaleAt(tr.start); e != 1 || s != 1 {
		t.Fatalf("起飞时 entry_alpha=%v scale=%v want 1/1", e, s)
	}
	// 飞行段中点仍按原线性进度（起飞后才移动）
	if k := tr.kAt((tr.start + tr.hit) / 2); !demoV351Near(float32(k), 0.5) {
		t.Fatalf("飞行段中点 k=%v want 0.5", k)
	}
	// 2x 倍速：飞行段与等待拍同时减半，命中时刻不变
	tr.setSpeed(2)
	if tr.hit-3000 != 0 || tr.start != 1800 || !demoV351Near(float32(tr.wait), 250) {
		t.Fatalf("2x 后 start=%v wait=%v（want 1800/250）", tr.start, tr.wait)
	}
	tr.setSpeed(1)
	if tr.start != 600 || !demoV351Near(float32(tr.wait), 500) {
		t.Fatalf("还原 1x 后 start=%v wait=%v（want 600/500）", tr.start, tr.wait)
	}

	// 等待期渲染不崩（入场缩放/淡入路径）
	d.now = tr.spawnAt() + 10
	a.Render()

	// 经典皮肤不启用入场等待拍
	a.setDemoSkin(demoSkinClassic)
	d2 := a.buildDemo()
	if len(d2.notes) == 0 {
		t.Fatalf("经典皮肤应生成音符")
	}
	if d2.notes[0].head.wait != 0 || d2.notes[0].head.baseWait != 0 {
		t.Fatalf("经典皮肤 wait 应为 0：%+v", d2.notes[0].head)
	}
	if d2.notes[0].head.spawnAt() != d2.notes[0].head.start {
		t.Fatalf("经典皮肤 spawnAt 应等于 start")
	}
}
