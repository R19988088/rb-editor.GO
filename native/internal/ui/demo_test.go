package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
	"rbeditor/internal/win32"
)

// TestDemoFoldedFlight 轨迹公式（反推自 libandroid_platform.so 的 FoldedFlight）：
// 起点 = (x0, yStart)、终点 = (x1, yEnd)；lane 奇偶镜像、大小定折返次数。
func TestDemoFoldedFlight(t *testing.T) {
	// fold：三角波 0→1→0→1…
	cases := []struct{ u, want float64 }{{0, 0}, {0.5, 0.5}, {1, 1}, {1.5, 0.5}, {2, 0}, {2.5, 0.5}, {3, 1}, {-0.5, 0.5}}
	for _, c := range cases {
		if got := demoFold(c.u); math.Abs(got-c.want) > 1e-12 {
			t.Fatalf("fold(%v)=%v want %v", c.u, got, c.want)
		}
	}

	x0, x1 := demoMainX[0], demoMainX[6] // 1/9 → 8/9
	// lane=0：不折返，单调直线
	tr := newDemoTraj(x0, x1, 0, false, 0, 1000)
	if x, y := tr.posAtK(0); math.Abs(x-x0) > 1e-9 || math.Abs(y-demoYStart) > 1e-9 {
		t.Fatalf("lane0 k=0: (%v,%v)", x, y)
	}
	if x, y := tr.posAtK(1); math.Abs(x-x1) > 1e-9 || math.Abs(y-1.0) > 1e-9 {
		t.Fatalf("lane0 k=1: (%v,%v)", x, y)
	}
	if xm, _ := tr.posAtK(0.5); math.Abs(xm-(x0+x1)/2) > 1e-9 {
		t.Fatalf("lane0 k=0.5: x=%v want %v", xm, (x0+x1)/2)
	}

	// lane=1：奇偶镜像 → 中途撞一次墙，k=1 回到 x1
	tr1 := newDemoTraj(x0, x1, 1, false, 0, 1000)
	if x, _ := tr1.posAtK(1); math.Abs(x-x1) > 1e-9 {
		t.Fatalf("lane1 k=1: x=%v want %v", x, x1)
	}
	C := demoCurve
	P := 1 - 2*C
	u0 := (x0 - C) / P
	u1 := 1 - (x1-C)/P + 1 // 镜像后 +1
	xm, _ := tr1.posAtK(0.5)
	want := C + P*demoFold(u0+(u1-u0)*0.5)
	if math.Abs(xm-want) > 1e-9 {
		t.Fatalf("lane1 k=0.5: x=%v want %v", xm, want)
	}
	if math.Abs(xm-(x0+x1)/2) < 1e-3 {
		t.Fatalf("lane1 应当是折返轨迹，不应落在直线上: %v", xm)
	}

	// TOP 音符终点 y = 1 − 199/722，x 仍按 [0,1] 场地坐标；命中点夹在 [C, 1−C]
	trTop := newDemoTraj(demoTopX[0], demoTopX[2], 0, true, 0, 1000)
	if _, y := trTop.posAtK(1); math.Abs(y-demoYEndTop) > 1e-9 {
		t.Fatalf("top yEnd=%v want %v", y, demoYEndTop)
	}
	if x, _ := trTop.posAtK(1); math.Abs(x-demoTopX[2]) > 1e-9 {
		t.Fatalf("top x=%v want %v", x, demoTopX[2])
	}
	// 时间轴：k=(t−start)/(hit−start)
	trT := newDemoTraj(x0, x1, 2, false, 1000, 3000)
	if k := trT.kAt(2000); math.Abs(k-0.5) > 1e-12 {
		t.Fatalf("kAt(2000)=%v want 0.5", k)
	}
	_ = trT
}

func demoTestNotes() []chart.MNote {
	to := chart.SlidePoint{Lane: 4, Time: 2900}
	return []chart.MNote{
		{ID: "a", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindNote},
		{ID: "b", Side: chart.SideRed, Lane: 6, Time: 1000, Kind: chart.KindNote},
		{ID: "c", Side: chart.SideBlue, Lane: 3, Time: 1500, Kind: chart.KindNote},
		{ID: "d", Side: chart.SideRed, Lane: 2, Time: 2000, Kind: chart.KindLong, LongTime: chart.Num(500)},
		{ID: "e", Side: chart.SideBlue, Lane: 1, Time: 2500, Kind: chart.KindSlide,
			SlidePath: []chart.SlidePoint{{Lane: 1, Time: 2500}, {Lane: 4, Time: 2900}}, SlideTo: &to},
		{ID: "f", Side: chart.SideRed, Lane: 0, Top: chart.Bool(true), Time: 3000, Kind: chart.KindNote},
	}
}

// TestDemoButtonEntersAndAutoplays 右下角「游戏演示」按钮：点击进入演示模式，
// 自动结算全部命中 → 连击 = 音符数 → 演奏完成 → 重播 / Esc 返回编辑器。
func TestDemoButtonEntersAndAutoplays(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	a.State.Now = 1234
	a.Render()

	c := newCanvas(a, a.r)
	btn := a.demoButtonRect(c)
	// 按钮贴在窗口右下角
	if math.Abs(float64(c.w-btn.R-demoBtnOffX)) > 0.01 || math.Abs(float64(c.h-btn.B-demoBtnOffY)) > 0.01 {
		t.Fatalf("按钮不在右下角: btn=%+v canvas=%vx%v", btn, c.w, c.h)
	}
	cx, cy := (btn.L+btn.R)/2, (btn.T+btn.B)/2
	a.MouseMove(cx, cy)
	if !a.demoBtnHover {
		t.Fatalf("悬停未命中右下角按钮")
	}
	a.MouseMove(60, 60)
	if a.demoBtnHover {
		t.Fatalf("悬停应清除")
	}

	clickAt(a, cx, cy)
	d := a.demo
	if d == nil || !d.active {
		t.Fatalf("点击右下角按钮没有进入演示模式")
	}
	if d.phase != demoPlaying {
		t.Fatalf("phase=%v want demoPlaying", d.phase)
	}
	if d.noteCount != 8 {
		t.Fatalf("命中事件=%d want 8（2 同时押 + 1 + 长按2 + slide2 + 上排1）", d.noteCount)
	}
	if d.startMS != 0 || d.endMS != 4500 {
		t.Fatalf("起止=%v..%v want 0..4500", d.startMS, d.endMS)
	}
	if a.State.Playing {
		t.Fatalf("演示模式不应改动编辑器的播放状态")
	}

	// 逐段渲染（2P 上下分屏：单人场 / 命中特效 / 长按光带 / slide 光带 / 上排飞行）不应崩
	for _, now := range []float64{0, 500, 1000, 1100, 2200, 2600, 3000, 4499} {
		d.now = now
		a.demoAdvanceHits()
		a.Render()
	}
	if d.combo != 8 || d.maxCombo != 8 || d.hitIdx != 8 {
		t.Fatalf("自动命中: combo=%d max=%d idx=%d want 8/8/8", d.combo, d.maxCombo, d.hitIdx)
	}

	// 空格 暂停 / 继续
	a.KeyDown(' ', 0)
	if d.phase != demoPaused {
		t.Fatalf("空格后 phase=%v want demoPaused", d.phase)
	}
	pausedAt := d.now
	a.Tick()
	if d.now != pausedAt {
		t.Fatalf("暂停时时间不应前进: %v → %v", pausedAt, d.now)
	}
	a.Render()
	a.KeyDown(' ', 0)
	if d.phase != demoPlaying {
		t.Fatalf("再按空格应继续: %v", d.phase)
	}

	// 时间到 → 演奏完成
	d.now = d.endMS
	a.Tick()
	if d.phase != demoFinished {
		t.Fatalf("到终点应结束: %v", d.phase)
	}
	a.Render()
	L := demoLayoutAt(newCanvas(a, a.r), d.two)
	if !L.replayBtn.contains((L.replayBtn.L+L.replayBtn.R)/2, (L.replayBtn.T+L.replayBtn.B)/2) {
		t.Fatalf("重播按钮几何异常")
	}
	// 点「再看一遍」→ 重置并重新演奏
	clickAt(a, (L.replayBtn.L+L.replayBtn.R)/2, (L.replayBtn.T+L.replayBtn.B)/2)
	if d.phase != demoPlaying || d.combo != 0 || d.hitIdx != 0 || d.now != d.startMS {
		t.Fatalf("重播未重置: phase=%v combo=%d idx=%d now=%v", d.phase, d.combo, d.hitIdx, d.now)
	}
	// 演示中的其它点击不应退出
	clickAt(a, 10, 10)
	if a.demo == nil || !a.demo.active {
		t.Fatalf("演示中点到别处不应退出")
	}
	// Esc 返回编辑器，播放头还原
	a.KeyDown(win32.VK_ESCAPE, 0)
	if a.demo != nil {
		t.Fatalf("Esc 后应退出演示模式")
	}
	if a.State.Now != 1234 {
		t.Fatalf("退出后播放头=%v want 1234", a.State.Now)
	}
	a.Render()

	// 再次进入后点右上角「退出」按钮也能退出
	clickAt(a, cx, cy)
	if a.demo == nil || !a.demo.active {
		t.Fatalf("第二次进入失败")
	}
	L = demoLayoutAt(newCanvas(a, a.r), d.two)
	clickAt(a, (L.exitBtn.L+L.exitBtn.R)/2, (L.exitBtn.T+L.exitBtn.B)/2)
	if a.demo != nil {
		t.Fatalf("点退出按钮应退出演示模式")
	}
}

// TestDemoEnterDoesNotLeakToEditor 点击悬浮按钮不应触发右侧栏 / 舞台的编辑行为；空谱面给出提示。
func TestDemoEnterDoesNotLeakToEditor(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	a.Render()
	c := newCanvas(a, a.r)
	btn := a.demoButtonRect(c)
	clickAt(a, (btn.L+btn.R)/2, (btn.T+btn.B)/2)
	if a.demo == nil {
		t.Fatalf("未进入演示")
	}
	if a.State.Dirty || a.State.Selected != nil && len(a.State.Selected) != 0 {
		t.Fatalf("进入演示不应改动工程数据")
	}
	if a.rpFocus != -1 {
		t.Fatalf("不应聚焦右侧栏输入框: %d", a.rpFocus)
	}
	a.KeyDown(win32.VK_ESCAPE, 0)

	// 空谱面：提示而不进入
	a2 := newFixTestApp(t)
	a2.State.Notes = nil
	a2.Render()
	c2 := newCanvas(a2, a2.r)
	b2 := a2.demoButtonRect(c2)
	clickAt(a2, (b2.L+b2.R)/2, (b2.T+b2.B)/2)
	if a2.demo != nil {
		t.Fatalf("空谱面不应进入演示")
	}
	if a2.toastText == "" {
		t.Fatalf("空谱面应给出提示")
	}
}

// TestDemoBuildDeterministic 相同 RandSeed 下轨迹可复现，发射轨 / 折返 lane 取值合法。
func TestDemoBuildDeterministic(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	a.State.RandSeed = 7
	d1 := a.buildDemo()
	d2 := a.buildDemo()
	if len(d1.notes) != len(d2.notes) {
		t.Fatalf("对象数不一致")
	}
	for i := range d1.notes {
		o1, o2 := d1.notes[i], d2.notes[i]
		if o1.head != o2.head || o1.asset != o2.asset || o1.hitT != o2.hitT {
			t.Fatalf("同种子轨迹不一致: %+v vs %+v", o1.head, o2.head)
		}
		for k, x := range demoMainX {
			if o1.head.x1 == x {
				_ = k
			}
		}
		if o1.head.x1 < demoCurve || o1.head.x1 > 1-demoCurve {
			t.Fatalf("目标轨越界: %v", o1.head.x1)
		}
		if o1.head.start >= o1.head.hit {
			t.Fatalf("起飞时间应早于命中时间: %v >= %v", o1.head.start, o1.head.hit)
		}
	}
	// 改种子后至少有一条轨迹的发射轨或折返 lane 不同（概率上必然）
	a.State.RandSeed = 99
	d3 := a.buildDemo()
	same := true
	for i := range d1.notes {
		if d1.notes[i].head != d3.notes[i].head {
			same = false
			break
		}
	}
	if same {
		t.Fatalf("换 RandSeed 后轨迹完全没变")
	}
}

// TestDemoViewportTwoPlayer 复刻 rbcore::makeViewport：单侧一块正向场；红蓝都有音符时上下分屏，
// 上 = 2P 蓝（180° 镜像：判定线在 box 顶边、音符朝上飞），下 = 1P 红（正向：判定线在 box 底边）。
func TestDemoViewportTwoPlayer(t *testing.T) {
	c := &canvas{w: 1426.3, h: 868, bw: 1}
	// 单人：红蓝共用同一块正向场地
	single := demoLayoutAt(c, false)
	if single.courtR.flipped || single.courtB.flipped || !single.courtR.valid() ||
		single.courtR.boxL != single.courtB.boxL || single.courtR.boxT != single.courtB.boxT ||
		single.courtR.x0 != single.courtB.x0 || single.courtR.y0 != single.courtB.y0 ||
		single.courtR.dx != single.courtB.dx || single.courtR.dy != single.courtB.dy {
		t.Fatalf("单侧场应为一块正向场地: R=%+v B=%+v", single.courtR, single.courtB)
	}
	// 双人：蓝在上、红在下，面积相等
	two := demoLayoutAt(c, true)
	b, r := two.courtB, two.courtR
	if !b.valid() || !r.valid() {
		t.Fatalf("双人场地无效: B=%+v R=%+v", b, r)
	}
	if !b.flipped || r.flipped {
		t.Fatalf("上=2P 镜像 flipped=%v，下=1P 正向 flipped=%v", b.flipped, r.flipped)
	}
	if b.boxB > r.boxT+0.01 {
		t.Fatalf("2P 蓝场应在 1P 红场上方: blue.boxB=%v red.boxT=%v", b.boxB, r.boxT)
	}
	// 2P：court.y=1 的判定线在 box 顶边（下方留 151 单位激光区），court.y=0 在下
	if !(b.lineY(1) < b.lineY(0)) || r.lineY(1) <= r.lineY(0) {
		t.Fatalf("y 方向: blue lineY(1)=%v lineY(0)=%v, red lineY(1)=%v lineY(0)=%v", b.lineY(1), b.lineY(0), r.lineY(1), r.lineY(0))
	}
	laser := float32(demoLaserRaw) * float32(b.unit)
	if math.Abs(float64(b.lineY(1)-(b.boxT+laser))) > 0.05 {
		t.Fatalf("蓝场判定线应在 box 顶下 151u: got %v want %v", b.lineY(1), b.boxT+laser)
	}
	if math.Abs(float64(r.boxB-r.lineY(1)-laser)) > 0.05 {
		t.Fatalf("红场判定线应在 box 底上 151u: got %v want %v", r.boxB-r.lineY(1), laser)
	}
	// 两块场地尺度一致：runway = 722u，宽 = 640u（或受高度限制）
	if math.Abs(float64(b.unit-r.unit)) > 1e-6 || math.Abs(float64(b.runY()-r.runY())) > 1e-3 {
		t.Fatalf("两块场地尺度应一致: unit %v/%v runY %v/%v", b.unit, r.unit, b.runY(), r.runY())
	}
	if math.Abs(float64(r.runY())-722*r.unit) > 1e-3 {
		t.Fatalf("runway=%v want 722u=%v", r.runY(), 722*r.unit)
	}
	// 镜像场 x 反向：court.x=0 在右、1 在左
	if !(b.xAt(0) > b.xAt(1)) || !(r.xAt(0) < r.xAt(1)) {
		t.Fatalf("x 方向: blue x(0)=%v x(1)=%v, red x(0)=%v x(1)=%v", b.xAt(0), b.xAt(1), r.xAt(0), r.xAt(1))
	}
	// 2P 判定线 c=0.05625、主轨中心 7 条均落在 [C, 1−C] 内
	for _, x := range demoMainX {
		if x < demoCurve-1e-9 || x > 1-demoCurve+1e-9 {
			t.Fatalf("主轨中心越界: %v", x)
		}
	}

	// buildDemo：红蓝都有 → two；只有红 → 非 two
	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	if d := a.buildDemo(); !d.two || !d.hasRed || !d.hasBlue {
		t.Fatalf("红蓝都有音符应 two=true: %+v", d)
	}
	onlyRed := []chart.MNote{
		{ID: "a", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindNote},
		{ID: "b", Side: chart.SideRed, Lane: 6, Time: 1200, Kind: chart.KindNote},
	}
	a.State.Notes = onlyRed
	if d := a.buildDemo(); d.two || !d.hasRed || d.hasBlue {
		t.Fatalf("仅红方音符应 two=false: %+v", d)
	}
}

// TestDemoTopPuckFromCenter TOP（绿球，.so kind==2）：
//   - .so：yEnd = 1 − 199/722（上排判定线），x1 = topLaneCenters[topLane]（0.11 / 0.5 / 0.89）；
//   - APK 转换器 y1.y0.a()：isTop 且固定轨 → spawnX = 0.5、bounces = 0，
//     所以绿球从正中（0.5, yStart）斜飞向自己的 TOP 轨 —— 左轨向左斜、右轨向右斜。
func TestDemoTopPuckFromCenter(t *testing.T) {
	a := newFixTestApp(t)
	a.State.RandSeed = 11
	a.State.Notes = demoTestNotes()
	d := a.buildDemo()
	found := false
	for _, o := range d.notes {
		if !o.top {
			continue
		}
		found = true
		if o.head.x0 != 0.5 {
			t.Fatalf("TOP spawnX=%v want 0.5（正中起飞）", o.head.x0)
		}
		if math.Abs(o.head.yEnd-demoYEndTop) > 1e-12 {
			t.Fatalf("TOP yEnd=%v want %v", o.head.yEnd, demoYEndTop)
		}
		// bounces = 0 → u1 == 展开后的 (x1 − C)/(1 − 2C)（无镜像、无 +lane）
		wantU1 := demoClamp01((o.head.x1 - demoCurve) / (1 - 2*demoCurve))
		if math.Abs(o.head.u1-wantU1) > 1e-12 {
			t.Fatalf("TOP 不应折返: u1=%v want %v", o.head.u1, wantU1)
		}
		if x, y := o.head.posAtK(0); math.Abs(x-0.5) > 1e-9 || math.Abs(y-demoYStart) > 1e-9 {
			t.Fatalf("TOP k=0: (%v,%v) want (0.5,%v)", x, y, demoYStart)
		}
		if x, y := o.head.posAtK(1); math.Abs(x-o.head.x1) > 1e-9 || math.Abs(y-demoYEndTop) > 1e-9 {
			t.Fatalf("TOP k=1: (%v,%v) want (%v,%v)", x, y, o.head.x1, demoYEndTop)
		}
		inTop := false
		for _, tx := range demoTopX {
			if math.Abs(o.head.x1-tx) < 1e-9 {
				inTop = true
			}
		}
		if !inTop {
			t.Fatalf("TOP 命中点应在 TOP 轨中心位置: %v", o.head.x1)
		}
	}
	if !found {
		t.Fatalf("未生成 TOP 对象")
	}

	// 三条 TOP 轨各自的角度：左轨中点 < 0.5、中轨直落 = 0.5、右轨 > 0.5
	a.State.Notes = []chart.MNote{
		{ID: "t0", Side: chart.SideRed, Lane: 0, Top: chart.Bool(true), Time: 3000, Kind: chart.KindNote},
		{ID: "t1", Side: chart.SideRed, Lane: 1, Top: chart.Bool(true), Time: 3100, Kind: chart.KindNote},
		{ID: "t2", Side: chart.SideRed, Lane: 2, Top: chart.Bool(true), Time: 3200, Kind: chart.KindNote},
	}
	d2 := a.buildDemo()
	if len(d2.notes) != 3 {
		t.Fatalf("应生成 3 个 TOP 对象: %d", len(d2.notes))
	}
	mid := make([]float64, 3)
	for i, o := range d2.notes {
		if !o.top || o.head.x0 != 0.5 {
			t.Fatalf("TOP[%d] 应从正中起飞: %+v", i, o.head)
		}
		mid[i], _ = o.head.posAtK(0.5)
	}
	if !(mid[0] < 0.5-1e-6 && math.Abs(mid[1]-0.5) < 1e-9 && mid[2] > 0.5+1e-6) {
		t.Fatalf("TOP 三轨中点 x 应有左斜/直落/右斜: %v", mid)
	}
}

// TestDemoCurveFromSo 折返墙内缩 C：JudgeEngine ctor 的三档线性公式
// （系数为 .so .rodata 的原始 double，t = clamp01((v−420)/300)，t==1 取各档下限）。
func TestDemoCurveFromSo(t *testing.T) {
	cases := []struct {
		mode int
		v    float64
		want float64
	}{
		{0, 420, 0.057432432432432436},
		{0, 570, 0.04902871621621622},
		{0, 720, 0.040625},
		{1, 420, 0.06756756756756757},
		{1, 570, 0.058002533783783786},
		{1, 720, 0.0484375},
		{2, 420, 0.08108108108108109},
		{2, 570, 0.06866554054054054},
		{2, 720, 0.05625},
		{0, 100, 0.057432432432432436}, // v < 420 → t = 0
		{2, 999, 0.05625},              // v > 720 → t = 1 → 下限
	}
	for _, c := range cases {
		if got := demoCurveFor(c.mode, c.v); math.Abs(got-c.want) > 1e-12 {
			t.Fatalf("curve(mode=%d,v=%v)=%v want %v", c.mode, c.v, got, c.want)
		}
	}
	if math.Abs(demoCurve-demoCurveFor(demoCurveMode, demoCurveV)) > 1e-15 {
		t.Fatalf("demoCurve 未按 demoCurveFor 初始化")
	}
}

// TestDemoBouncesByKind 折返 lane（Chart JSON bounces）按转换器规则：
//   - 主轨普通音符：永远 0（不折返），x0 = 某条主轨中心，x1 = 自己的轨中心；
//   - 主轨长按：距最近命中时刻 ≥180ms → 随机 {−1,0,+1}；
//   - slide：isVertical → x0 = x1、lane = 0。
func TestDemoBouncesByKind(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindNote},
		{ID: "n2", Side: chart.SideRed, Lane: 3, Time: 1600, Kind: chart.KindNote},
		{ID: "l1", Side: chart.SideRed, Lane: 6, Time: 2400, Kind: chart.KindLong, LongTime: chart.Num(300)},
		{ID: "n3", Side: chart.SideRed, Lane: 5, Time: 3000, Kind: chart.KindNote},
		{ID: "l3", Side: chart.SideRed, Lane: 1, Time: 3100, Kind: chart.KindLong, LongTime: chart.Num(300)}, // 距 3000 仅 100ms <180
	}
	c, p := demoCurve, 1-2*demoCurve
	sawBounce := false
	for seed := 1; seed <= 40; seed++ {
		a.State.RandSeed = seed
		d := a.buildDemo()
		if len(d.notes) != 5 {
			t.Fatalf("对象数=%d want 5", len(d.notes))
		}
		for _, o := range d.notes {
			tr := o.head
			uPlain := demoClamp01((tr.x1 - c) / p)
			switch {
			case o.kind == demoObjLong && o.hitT == 2400 && tr.x1 == demoMainX[6]:
				// l1：前后最近命中时刻 1600/3000 → gap = 600 ≥180 → 可折返
				if math.Abs(tr.u1-uPlain) > 1e-12 {
					sawBounce = true
					if math.Abs(tr.u1-(2-uPlain)) > 1e-12 && math.Abs(tr.u1-(-uPlain)) > 1e-12 {
						t.Fatalf("长按 lane 只能是 −1/0/+1: u1=%v uPlain=%v", tr.u1, uPlain)
					}
				}
			case o.kind == demoObjLong && o.hitT == 3100:
				// l3：距 3000 的命中时刻只有 100ms → gap < 180 → lane 必为 0
				if math.Abs(tr.u1-uPlain) > 1e-12 {
					t.Fatalf("密集处（gap=100ms）的长按不应折返: u1=%v want %v (seed %d)", tr.u1, uPlain, seed)
				}
			default:
				if math.Abs(tr.u1-uPlain) > 1e-12 {
					t.Fatalf("普通音符不应折返: kind=%v u1=%v want %v", o.kind, tr.u1, uPlain)
				}
				inMain := false
				for _, x := range demoMainX {
					if math.Abs(tr.x0-x) < 1e-12 {
						inMain = true
					}
				}
				if !inMain {
					t.Fatalf("主轨音符 x0=%v 应在某条主轨中心", tr.x0)
				}
				if tr.yEnd != 1.0 {
					t.Fatalf("主轨音符 yEnd=%v want 1.0", tr.yEnd)
				}
			}
		}
	}
	if !sawBounce {
		t.Fatalf("长按在 40 个种子下都没抽到折返 lane")
	}
}

// TestDemoHoldBeam TOP 之外的长按：光带 = 同一条 FoldedFlight 上「尾 k(t−longMs) → 头 k(t)」，
// 采样折线包含折返拐点；命中后头钉在判定点、尾继续滑到 t=hit+longMs「两半合一」。
func TestDemoHoldBeam(t *testing.T) {
	// 构造一条中途折返的轨迹（lane=1 且 u 跨度跨过 2 个整数墙点）
	x0, x1 := demoMainX[0], demoMainX[6]
	tr := newDemoTraj(x0, x1, 4, false, 0, 1000)
	lo := math.Min(tr.u0, tr.u1)
	hi := math.Max(tr.u0, tr.u1)
	pts := demoHoldPoints(tr, 0, 1)
	want := 2
	for m := math.Ceil(lo); m < hi-1e-9; m++ {
		want++
	}
	if len(pts) != want || want < 3 {
		t.Fatalf("折线顶点数=%d want %d (u∈[%v,%v])", len(pts), want, lo, hi)
	}
	// 中间拐点都在墙 / 边界上
	for _, p := range pts[1 : len(pts)-1] {
		if math.Abs(p.x-demoCurve) > 1e-6 && math.Abs(p.x-(1-demoCurve)) > 1e-6 {
			t.Fatalf("拐点不在墙内缩线上: x=%v", p.x)
		}
	}
	// 直线轨迹（lane=0）只有两个端点
	tr0 := newDemoTraj(x0, x1, 0, false, 0, 1000)
	if p := demoHoldPoints(tr0, 0.2, 0.8); len(p) != 2 {
		t.Fatalf("直线轨迹应只有两端点: %d", len(p))
	}

	// 长按对象：命中后 100ms，头应钉在判定点（k≥1），尾仍 <1；到 endT 尾追到头
	a := newFixTestApp(t)
	a.State.Notes = []chart.MNote{
		{ID: "d", Side: chart.SideRed, Lane: 3, Time: 2000, Kind: chart.KindLong, LongTime: chart.Num(500)},
	}
	d := a.buildDemo()
	if len(d.notes) != 1 || d.notes[0].kind != demoObjLong {
		t.Fatalf("应生成 1 个长按对象: %+v", d.notes)
	}
	o := d.notes[0]
	if o.longMs != 500 || math.Abs(o.endT-o.hitT-500) > 1e-9 {
		t.Fatalf("长按时长: longMs=%v endT-hitT=%v", o.longMs, o.endT-o.hitT)
	}
	if o.head.hit-o.head.start <= 500 {
		t.Fatalf("飞行时间应大于长按时长才能看到完整光带: %v", o.head.hit-o.head.start)
	}
	tMid := o.hitT + 100
	if k := o.head.kAt(tMid); k <= 1 {
		t.Fatalf("命中后头应钉在 k=1: %v", k)
	}
	if k := o.head.kAt(tMid - o.longMs); k <= 0 || k >= 1 {
		t.Fatalf("命中+100ms 时尾应仍在轨迹中途: %v", k)
	}
	if k := o.head.kAt(o.endT - o.longMs); math.Abs(k-1) > 1e-9 {
		t.Fatalf("endT 时尾应到达判定点: %v", k)
	}
	// 起飞瞬间：头 k=0、尾贴起飞点，光带为空（kHead<=kTail 不画）；开始飞行后光带出现
	if o.head.kAt(o.head.start-1) >= 0 {
		t.Fatalf("起飞前 k 应 <0")
	}
	// 渲染各阶段（含光带折返 / 尾珠）不崩
	d.now = o.head.start + 1
	a.Render()
	for _, now := range []float64{o.hitT - 50, o.hitT, tMid, o.endT - 1, o.endT} {
		d.now = now
		a.Render()
	}
}
