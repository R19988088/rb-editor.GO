package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
)

func normDeg(d float32) float32 {
	for d <= -180 {
		d += 360
	}
	for d > 180 {
		d -= 360
	}
	return d
}

// TestDemoLongCapOrientation 长按帽朝向：.so buildSceneSnapshot 非 vertical 长按帽 = 轨迹切线 − π/2。
// 垂直光带（x0==x1）→ 帽子宽边水平（0°）；斜向 0.2→0.8 时应与屏幕切线 −90° 一致；2P 镜像场差 180°。
func TestDemoLongCapOrientation(t *testing.T) {
	L := demoLayout{
		courtR: makeDemoCourtView(chart.SideRed, 0, 0, 1000, 600, false),
		courtB: makeDemoCourtView(chart.SideBlue, 0, 0, 1000, 600, true),
	}
	vert := demoObj{kind: demoObjLong, side: chart.SideRed, head: newDemoTraj(0.5, 0.5, 0, false, 0, 1000)}
	if deg := demoLongCapDeg(L, &vert, 0.5); math.Abs(float64(normDeg(deg))) > 0.05 {
		t.Fatalf("垂直长按帽 deg=%v want 0", deg)
	}

	diagRed := demoObj{kind: demoObjLong, side: chart.SideRed, head: newDemoTraj(0.2, 0.8, 0, false, 0, 1000)}
	v := L.view(chart.SideRed)
	k := 0.5
	x0, y0 := diagRed.head.posAtK(k - 0.002)
	x1, y1 := diagRed.head.posAtK(k)
	sx0, sy0 := v.pt(x0, y0)
	sx1, sy1 := v.pt(x1, y1)
	wantRed := float32((math.Atan2(float64(sy1-sy0), float64(sx1-sx0)) - math.Pi/2) * 180 / math.Pi)
	gotRed := demoLongCapDeg(L, &diagRed, k)
	if math.Abs(float64(normDeg(gotRed-wantRed))) > 0.05 {
		t.Fatalf("红色斜向长按帽 deg=%v want %v", gotRed, wantRed)
	}
	if math.Abs(float64(normDeg(gotRed))) < 1 {
		t.Fatalf("斜向长按帽不应为 0°: %v", gotRed)
	}

	diagBlue := diagRed
	diagBlue.side = chart.SideBlue
	gotBlue := demoLongCapDeg(L, &diagBlue, k)
	if d := math.Abs(float64(normDeg(gotBlue - gotRed - 180))); d > 0.05 {
		t.Fatalf("2P 镜像场长按帽应比 1P 差 180°: red=%v blue=%v", gotRed, gotBlue)
	}
}

// TestDemoHoldRingDeg 按住环朝向（.so a8aa4）：
// 非 slide = 随机角 + 基底角（蓝 +π）；slide = −随机角 + 基底角。
func TestDemoHoldRingDeg(t *testing.T) {
	o := &demoObj{ringAng: math.Pi / 2} // 90°
	cases := []struct {
		blue, slide bool
		want        float32
	}{
		{false, false, 90},
		{true, false, 270},
		{false, true, 270},
		{true, true, 90}, // -90 + 180 = 90
	}
	for _, c := range cases {
		if got := demoHoldRingDeg(o, c.blue, c.slide); math.Abs(float64(normDeg(got-c.want))) > 0.05 {
			t.Fatalf("blue=%v slide=%v deg=%v want %v", c.blue, c.slide, got, c.want)
		}
	}
}

// TestDemoSlideXAt slide 命中后沿节点路径线性滑行：首节点命中时刻在头，末节点到终点，途中线性插值。
func TestDemoSlideXAt(t *testing.T) {
	o := &demoObj{nodes: []demoNode{{x: 0.2, t: 1000}, {x: 0.8, t: 2000}, {x: 0.4, t: 3000}}}
	if _, ok := demoSlideXAt(o, 999); ok {
		t.Fatal("命中前不应滑行")
	}
	if x, ok := demoSlideXAt(o, 1000); !ok || math.Abs(x-0.2) > 1e-12 {
		t.Fatalf("t=1000 x=%v ok=%v want 0.2", x, ok)
	}
	if x, ok := demoSlideXAt(o, 1500); !ok || math.Abs(x-0.5) > 1e-12 {
		t.Fatalf("t=1500 x=%v want 0.5", x)
	}
	if x, ok := demoSlideXAt(o, 2500); !ok || math.Abs(x-0.6) > 1e-12 {
		t.Fatalf("t=2500 x=%v want 0.6", x)
	}
	if x, ok := demoSlideXAt(o, 4000); !ok || math.Abs(x-0.4) > 1e-12 {
		t.Fatalf("结束后应停在末节点 x=%v", x)
	}
}

// TestSlideHeadVariantThreshold .so 滑条头变体阈值 = ±1e-9（不是 0.001）。
func TestSlideHeadVariantThreshold(t *testing.T) {
	mk := func(dx float64) *demoObj {
		return &demoObj{kind: demoObjSlide, nodes: []demoNode{{x: 0.5}, {x: 0.5 + dx}}}
	}
	if got := gmObjElement(mk(1e-10)); got != gameskin.SlideHeadStraight {
		t.Fatalf("dx=1e-10 element=%v want straight", got)
	}
	if got := gmObjElement(mk(-1e-8)); got != gameskin.SlideHeadLeft {
		t.Fatalf("dx=-1e-8 element=%v want left", got)
	}
	if got := gmObjElement(mk(1e-8)); got != gameskin.SlideHeadRight {
		t.Fatalf("dx=1e-8 element=%v want right", got)
	}
}

// TestDemoWallBounces 折返撞墙点（.so FoldedFlight::recentWallBounces）：
// x0=x1=0.5、lane=1 → u 0.5→1.5，在 k=0.5 撞右墙 (1−C)，t=1500；
// lane=−1 → u 0.5→−0.5，在 k=0.5 撞左墙 (C)，t=1500。
func TestDemoWallBounces(t *testing.T) {
	tr := newDemoTraj(0.5, 0.5, 1, false, 1000, 2000)
	bs := demoWallBounces(tr)
	if len(bs) != 1 {
		t.Fatalf("lane=1 bounces=%d want 1 (%+v)", len(bs), bs)
	}
	b := bs[0]
	if math.Abs(b.t-1500) > 1e-9 {
		t.Fatalf("bounce t=%v want 1500", b.t)
	}
	if math.Abs(b.x-(1-tr.c)) > 1e-12 {
		t.Fatalf("bounce x=%v want 1-C=%v", b.x, 1-tr.c)
	}
	wantY := demoYStart + (1-demoYStart)*0.5
	if math.Abs(b.y-wantY) > 1e-12 {
		t.Fatalf("bounce y=%v want %v", b.y, wantY)
	}

	tr2 := newDemoTraj(0.5, 0.5, -1, false, 1000, 2000)
	bs2 := demoWallBounces(tr2)
	if len(bs2) != 1 || math.Abs(bs2[0].x-tr2.c) > 1e-12 || math.Abs(bs2[0].t-1500) > 1e-9 {
		t.Fatalf("lane=-1 bounces=%+v want x=C t=1500", bs2)
	}
}

// TestDemoNoteBornAndWallSparkAnim wallSpark(12) 两个包络：
// NoteBorn: grow 0.45→0.85、alpha=(1−frac)·0.42；撞墙星芒: radius 0.052→0.024、alpha 1→0。
func TestDemoNoteBornAndWallSparkAnim(t *testing.T) {
	if g, a := demoNoteBornAnim(0); math.Abs(g-0.45) > 1e-12 || math.Abs(a-0.42) > 1e-12 {
		t.Fatalf("NoteBorn age=0 grow=%v alpha=%v", g, a)
	}
	if g, _ := demoNoteBornAnim(110); math.Abs(g-0.65) > 1e-12 {
		t.Fatalf("NoteBorn age=110 grow=%v want 0.65", g)
	}
	if g, a := demoNoteBornAnim(220); math.Abs(g-0.85) > 1e-12 || math.Abs(a) > 1e-12 {
		t.Fatalf("NoteBorn age=220 grow=%v alpha=%v", g, a)
	}
	if r, a := demoWallSparkAnim(0); math.Abs(r-0.052) > 1e-12 || math.Abs(a-1) > 1e-12 {
		t.Fatalf("WallSpark age=0 r=%v alpha=%v", r, a)
	}
	if r, a := demoWallSparkAnim(130); math.Abs(r-0.024) > 1e-12 || math.Abs(a) > 1e-12 {
		t.Fatalf("WallSpark age=130 r=%v alpha=%v", r, a)
	}
}

// TestDemoFlickerOn 闪烁位：(nowUS mod 66667) < 33333（约 15Hz）。
func TestDemoFlickerOn(t *testing.T) {
	cases := []struct {
		ms   float64
		want bool
	}{
		{0, true}, {33.332, true}, {33.333, false}, {66.666, false}, {66.667, true},
	}
	for _, c := range cases {
		if got := demoFlickerOn(c.ms); got != c.want {
			t.Fatalf("flicker(%v)=%v want %v", c.ms, got, c.want)
		}
	}
}

// TestDemoSlideTailDeg slide 尾帽/尾光朝向 = 末段屏幕切线 − π/2。
func TestDemoSlideTailDeg(t *testing.T) {
	L := demoLayout{
		courtR: makeDemoCourtView(chart.SideRed, 0, 0, 1000, 600, false),
		courtB: makeDemoCourtView(chart.SideBlue, 0, 0, 1000, 600, true),
	}
	red := demoObj{kind: demoObjSlide, side: chart.SideRed, nodes: []demoNode{{x: 0.3}, {x: 0.7}}}
	if deg := demoSlideTailDeg(L, &red); math.Abs(float64(normDeg(deg+90))) > 0.05 {
		t.Fatalf("红色向右 slide 尾端 deg=%v want -90", deg)
	}
	blue := demoObj{kind: demoObjSlide, side: chart.SideBlue, nodes: []demoNode{{x: 0.3}, {x: 0.7}}}
	if deg := demoSlideTailDeg(L, &blue); math.Abs(float64(normDeg(deg-90))) > 0.05 {
		t.Fatalf("蓝色 2P 翻场 slide 尾端 deg=%v want +90", deg)
	}
}

// TestDemoLongTailFlareDiam longTailFlare(35) 直径 = 音符直径 × 1.6129（.rodata 0x23d28）。
func TestDemoLongTailFlareDiam(t *testing.T) {
	if got := demoLongTailFlareDiam(100); math.Abs(float64(got-161.29)) > 1e-4 {
		t.Fatalf("flare diam=%v want 161.29", got)
	}
}

// TestDemoBeatPulseAt .so a60d0–a6168：拍点=1，拍中=0.65（0.3+0.7×0.5）。
func TestDemoBeatPulseAt(t *testing.T) {
	evs := []chart.BpmEvent{{Time: 0, Bpm: 120}, {Time: 1000, Bpm: 240}}
	if p := demoBeatPulseAt(evs, 0); math.Abs(p-1) > 1e-9 {
		t.Fatalf("pulse@0=%v want 1", p)
	}
	if p := demoBeatPulseAt(evs, 250); math.Abs(p-0.65) > 1e-9 {
		t.Fatalf("pulse@250=%v want 0.65", p)
	}
	if p := demoBeatPulseAt(evs, 1000); math.Abs(p-1) > 1e-9 {
		t.Fatalf("pulse@1000=%v want 1", p)
	}
	if p := demoBeatPulseAt(evs, 1125); math.Abs(p-0.65) > 1e-9 {
		t.Fatalf("pulse@1125=%v want 0.65", p)
	}
	// 无事件时按默认 150 BPM（400ms = 1 拍）。
	if p := demoBeatPulseAt(nil, 400); math.Abs(p-1) > 1e-9 {
		t.Fatalf("pulse default bpm=%v want 1", p)
	}
}

// TestDemoJudgmentRow 判定线片元公式：中心白芯 alpha=1，y=12 反射带≈0.24×glow。
func TestDemoJudgmentRow(t *testing.T) {
	r, g, b, a := demoJudgmentRow(1, 0.184314, 0.556863, 0, 0.8)
	if math.Abs(a-1) > 1e-9 || math.Abs(r-0.92) > 1e-9 || math.Abs(g-0.98) > 1e-9 || math.Abs(b-1) > 1e-9 {
		t.Fatalf("row(0)=(%v,%v,%v,%v) want core (0.92,0.98,1,1)", r, g, b, a)
	}
	_, _, _, a12 := demoJudgmentRow(1, 0.184314, 0.556863, 12, 0.8)
	want := (math.Exp(-12*0.37)*0.36 + 0.24) * 0.8
	if math.Abs(a12-want) > 1e-9 {
		t.Fatalf("row(12) alpha=%v want %v", a12, want)
	}
	stops := demoJudgmentStops(1, 0.184314, 0.556863, 0.8)
	if len(stops) != 2*len(demoJudgmentYs)-1 {
		t.Fatalf("stops=%d want %d", len(stops), 2*len(demoJudgmentYs)-1)
	}
	mid := stops[len(demoJudgmentYs)-1]
	if math.Abs(float64(mid.Pos-0.5)) > 1e-6 || math.Abs(float64(mid.Color.A-1)) > 1e-6 {
		t.Fatalf("center stop pos=%v alpha=%v", mid.Pos, mid.Color.A)
	}
	for i := 1; i < len(stops); i++ {
		if stops[i].Pos <= stops[i-1].Pos {
			t.Fatalf("stops not increasing at %d: %v <= %v", i, stops[i].Pos, stops[i-1].Pos)
		}
	}
}

// TestDemoVerticalPuckElement vertical 普通音符用 verticalPuck(21)，非 vertical 仍按 top 分 8/9。
func TestDemoVerticalPuckElement(t *testing.T) {
	if got := gmObjElement(&demoObj{kind: demoObjNote, vert: true}); got != gameskin.VerticalPuck {
		t.Fatalf("vertical element=%d want %d", got, gameskin.VerticalPuck)
	}
	if got := gmObjElement(&demoObj{kind: demoObjNote, top: true}); got != gameskin.TopPuck {
		t.Fatalf("top element=%d want %d", got, gameskin.TopPuck)
	}
	if got := gmObjElement(&demoObj{kind: demoObjNote}); got != gameskin.NormalPuck {
		t.Fatalf("normal element=%d want %d", got, gameskin.NormalPuck)
	}
}

// TestDemoFrameRingAlpha shader_3 framePass：d=0 时 line≈1 + glow 0.21 → 0.89；远端衰减到 0。
func TestDemoFrameRingAlpha(t *testing.T) {
	if a := demoFrameRingAlpha(0, 1); math.Abs(float64(a-0.89)) > 1e-3 {
		t.Fatalf("alpha(0)=%v want 0.89", a)
	}
	d5 := float32(5)
	want := 0.21 * math.Exp(-float64(d5)/10)
	if a := demoFrameRingAlpha(d5, 1); math.Abs(float64(a)-want) > 1e-5 {
		t.Fatalf("alpha(5)=%v want %v", a, want)
	}
	if a := demoFrameRingAlpha(200, 1); a >= 0.002 {
		t.Fatalf("alpha(200)=%v should decay near 0", a)
	}
}

// TestDemoClearZoneActive rbcore::ScoreState::clearZoneActive：10·(3·hit) ≥ 21·total（70% 权重）。
func TestDemoClearZoneActive(t *testing.T) {
	d := &demoState{noteCount: 10}
	if d.clearZoneActive() {
		t.Fatal("0 命中不应进入 clear zone")
	}
	d.hitIdx = 6 // 180 < 210
	if d.clearZoneActive() {
		t.Fatal("60% 不应进入 clear zone")
	}
	d.hitIdx = 7 // 210 >= 210
	if !d.clearZoneActive() {
		t.Fatal("70% 应进入 clear zone")
	}
	if (&demoState{}).clearZoneActive() {
		t.Fatal("noteCount=0 不应进入")
	}
}
