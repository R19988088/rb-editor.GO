package ui

import (
	"math"
	"testing"
	"time"

	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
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
	// 2026-12-26：进入演示默认手动游玩；这里通过菜单开关切到自动演奏，验证自动分支仍全 JUST。
	if !d.manual {
		t.Fatalf("进入演示应默认手动模式（自动演奏关闭）")
	}
	a.setDemoAutoPlay(true)
	if d.manual {
		t.Fatalf("菜单开关应能重新开启自动演奏")
	}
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

// TestDemoViewportTwoPlayer 复刻 rbcore::makeViewport + buildSceneSnapshot（v1.11.0）：
// 全场只有一块 Viewport、一次 glViewport(0,0,w,h)；makeViewport 的 ViewportMode(w0) 在反汇编里从未被读，
// 没有「2P 镜像视口」。双人时红蓝共用同一块全屏场地（同一 box、同一 unit、与单人同尺度），2P 蓝方只是
// 把同一份 court 坐标按 (1−x,1−y) 旋转 180° 叠画（.so：side==1 的音符/圆盘整体取 1−v）。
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
	// 双人：红蓝同一块全屏场地（box 完全重合、scale 与单人相同），仅蓝方 flipped
	two := demoLayoutAt(c, true)
	b, r := two.courtB, two.courtR
	if !b.valid() || !r.valid() {
		t.Fatalf("双人场地无效: B=%+v R=%+v", b, r)
	}
	if !b.flipped || r.flipped {
		t.Fatalf("2P 蓝应 flipped=%v，1P 红应正向 flipped=%v", b.flipped, r.flipped)
	}
	if b.boxL != r.boxL || b.boxT != r.boxT || b.boxR != r.boxR || b.boxB != r.boxB {
		t.Fatalf("2P 应与 1P 共用同一块全屏场地: blue box=(%v,%v,%v,%v) red box=(%v,%v,%v,%v)",
			b.boxL, b.boxT, b.boxR, b.boxB, r.boxL, r.boxT, r.boxR, r.boxB)
	}
	if r.boxL != single.courtR.boxL || r.boxT != single.courtR.boxT ||
		r.boxR != single.courtR.boxR || r.boxB != single.courtR.boxB ||
		math.Abs(float64(b.unit-r.unit)) > 1e-6 || math.Abs(float64(b.unit-single.courtR.unit)) > 1e-6 {
		t.Fatalf("2P 场地尺度应与单人一致: two unit=%v single unit=%v", b.unit, single.courtR.unit)
	}
	// 2P 蓝 = 同一场地 180° 旋转：x 反向、y 反向（判定线在 box 顶边）
	if !(b.lineY(1) < b.lineY(0)) || r.lineY(1) <= r.lineY(0) {
		t.Fatalf("y 方向: blue lineY(1)=%v lineY(0)=%v, red lineY(1)=%v lineY(0)=%v", b.lineY(1), b.lineY(0), r.lineY(1), r.lineY(0))
	}
	// v3.10：不裁掉上下，保留完整 640×1024 box，只把上下激光留白从 151u 缩到 demoLaserDemo=72u，
	// 中间 runway 722u→880u（上下留白仍在，中间判定线距离拉大）。
	laser := float32(demoLaserDemo) * float32(r.unit)
	if math.Abs(float64(b.lineY(1)-(b.boxT+laser))) > 0.05 {
		t.Fatalf("蓝场判定线应在 box 顶下 %vu: got %v want %v", demoLaserDemo, b.lineY(1), b.boxT+laser)
	}
	if math.Abs(float64(r.boxB-r.lineY(1)-laser)) > 0.05 {
		t.Fatalf("红场判定线应在 box 底上 %vu: got %v want %v", demoLaserDemo, r.boxB-r.lineY(1), laser)
	}
	if math.Abs(float64(r.lineY(0)-(r.boxT+laser))) > 0.05 || math.Abs(float64(b.lineY(0)-(b.boxB-laser))) > 0.05 {
		t.Fatalf("起飞边应距对侧 box 边 %vu: red y0=%v boxT=%v; blue y0=%v boxB=%v", demoLaserDemo, r.lineY(0), r.boxT, b.lineY(0), b.boxB)
	}
	if math.Abs(float64(r.runY())-demoRunway*r.unit) > 1e-3 {
		t.Fatalf("runway=%v want %vu=%v", r.runY(), demoRunway, demoRunway*r.unit)
	}
	if !(demoLaserDemo > 0 && demoLaserDemo < demoLaserRaw) || !(demoRunway > 722 && demoRunway < demoRefH) {
		t.Fatalf("比例调节应保留上下留白并放大中间: laser=%v runway=%v", demoLaserDemo, demoRunway)
	}
	if math.Abs(float64(r.boxB-r.boxT)-demoRefH*r.unit) > 0.05 || math.Abs(float64(r.boxR-r.boxL)-demoRefW*r.unit) > 0.05 {
		t.Fatalf("场地 box 应保持 640×1024 原比例: box=%vx%v unit=%v", r.boxR-r.boxL, r.boxB-r.boxT, r.unit)
	}
	// 高度受限窗口下 box 仍铺满 areaTop..areaBot
	if math.Abs(float64(r.boxT-single.areaTop)) > 0.05 || math.Abs(float64(r.boxB-single.areaBot)) > 0.05 {
		t.Fatalf("场地 box 应铺满可用高度: box=%v..%v area=%v..%v", r.boxT, r.boxB, single.areaTop, single.areaBot)
	}
	// 镜像场 x 反向：court.x=0 在右、1 在左
	if !(b.xAt(0) > b.xAt(1)) || !(r.xAt(0) < r.xAt(1)) {
		t.Fatalf("x 方向: blue x(0)=%v x(1)=%v, red x(0)=%v x(1)=%v", b.xAt(0), b.xAt(1), r.xAt(0), r.xAt(1))
	}
	// 180°：blue.pt(cx,cy) 恒等于 red.pt(1−cx, 1−cy)（x、y 同时翻，不是只翻 y）
	for _, p := range [][2]float64{{0, 0}, {1, 1}, {0.11, 1 - 199.0/722.0}, {0.37, 0.5}, {0.89, 0.276}} {
		bx, by := b.pt(p[0], p[1])
		rx, ry := r.pt(1-p[0], 1-p[1])
		if math.Abs(float64(bx-rx)) > 0.05 || math.Abs(float64(by-ry)) > 0.05 {
			t.Fatalf("180° 关系不成立 court(%v,%v): blue=(%v,%v) red(1−)= (%v,%v)", p[0], p[1], bx, by, rx, ry)
		}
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
		// v3.49：默认悠久皮肤改用 6 代官方上排落点线（y=871/1360），经典皮肤仍为 demoYEndTop。
		if math.Abs(o.head.yEnd-demoRFTopYCourt) > 1e-12 {
			t.Fatalf("TOP yEnd=%v want %v", o.head.yEnd, demoRFTopYCourt)
		}
		// bounces = 0 → u1 == 展开后的 (x1 − C)/(1 − 2C)（无镜像、无 +lane）
		wantU1 := demoClamp01((o.head.x1 - demoCurve) / (1 - 2*demoCurve))
		if math.Abs(o.head.u1-wantU1) > 1e-12 {
			t.Fatalf("TOP 不应折返: u1=%v want %v", o.head.u1, wantU1)
		}
		if x, y := o.head.posAtK(0); math.Abs(x-0.5) > 1e-9 || math.Abs(y-demoYStart) > 1e-9 {
			t.Fatalf("TOP k=0: (%v,%v) want (0.5,%v)", x, y, demoYStart)
		}
		if x, y := o.head.posAtK(1); math.Abs(x-o.head.x1) > 1e-9 || math.Abs(y-demoRFTopYCourt) > 1e-9 {
			t.Fatalf("TOP k=1: (%v,%v) want (%v,%v)", x, y, o.head.x1, demoRFTopYCourt)
		}
		inTop := false
		for _, tx := range demoRFTopX {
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

	// 三条 TOP 轨各自的角度（v1.10.0，按 y0.a + .so ctor 推导）：
	// 编辑器上排 Lane L → rbff target1=L → y0 lane=L+7 → JSON topLane=9−(L+7)=2−L
	// → .so x1=topLaneCenters[2−L]。即上排在转换器里还做了一次左右镜像：
	// 编辑器 Lane 0（左）→ 0.89（右）、Lane 1 → 0.5（直落）、Lane 2（右）→ 0.11（左）。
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
	wantX1 := []float64{demoRFTopX[2], demoRFTopX[1], demoRFTopX[0]} // v3.49：默认悠久=6 代官方上排轨
	for i, o := range d2.notes {
		if !o.top || o.head.x0 != 0.5 {
			t.Fatalf("TOP[%d] 应从正中起飞: %+v", i, o.head)
		}
		if math.Abs(o.head.x1-wantX1[i]) > 1e-12 {
			t.Fatalf("TOP[%d] x1=%v want %v（转换器 topLane 镜像）", i, o.head.x1, wantX1[i])
		}
		mid[i], _ = o.head.posAtK(0.5)
	}
	if !(mid[0] > 0.5+1e-6 && math.Abs(mid[1]-0.5) < 1e-9 && mid[2] < 0.5-1e-6) {
		t.Fatalf("TOP 三轨中点 x 应为 右斜/直落/左斜: %v", mid)
	}
}

// TestDemoTwoPlayerTopMirror 2P 时 blue 方的上排落点：
// .so LiveNote ctor 在 2P 引擎里（0x5a==1）先取 topLaneCenters[2−topLane] 再整体镜像 x→1−x；
// 演示模式 blue 场地是 180° 翻转视口（屏幕 x = 1 − court），因此 court 值取 2−topLane 下标后，
// 屏幕上 red 的 Lane L 与 blue 的 Lane L 处在同一对称位置。
func TestDemoTwoPlayerTopMirror(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Version = 14
	a.State.Notes = []chart.MNote{
		{ID: "r0", Side: chart.SideRed, Lane: 0, Top: chart.Bool(true), Time: 3000, Kind: chart.KindNote},
		{ID: "r2", Side: chart.SideRed, Lane: 2, Top: chart.Bool(true), Time: 3400, Kind: chart.KindNote},
		{ID: "b0", Side: chart.SideBlue, Lane: 0, Top: chart.Bool(true), Time: 3200, Kind: chart.KindNote},
		{ID: "b2", Side: chart.SideBlue, Lane: 2, Top: chart.Bool(true), Time: 3600, Kind: chart.KindNote},
	}
	d := a.buildDemo()
	if !d.two {
		t.Fatalf("红蓝都有音符应 two=true")
	}
	type want struct {
		side  chart.Side
		hitT  float64
		court float64 // newDemoTraj 收到的场地 x1
	}
	wants := []want{
		{chart.SideRed, 3000, demoRFTopX[2]},  // red Lane 0 → 官方上排右轨 640/768
		{chart.SideRed, 3400, demoRFTopX[0]},  // red Lane 2 → 官方上排左轨 128/768
		{chart.SideBlue, 3200, demoRFTopX[0]}, // blue Lane 0 → 左轨（镜像后再被翻转视口翻回屏幕右）
		{chart.SideBlue, 3600, demoRFTopX[2]}, // blue Lane 2 → 右轨
	}
	for _, w := range wants {
		found := false
		for _, o := range d.notes {
			if !o.top || o.side != w.side || o.hitT != w.hitT {
				continue
			}
			found = true
			if math.Abs(o.head.x1-w.court) > 1e-12 {
				t.Fatalf("%s top@%v court x1=%v want %v", w.side, w.hitT, o.head.x1, w.court)
			}
			if o.head.x0 != 0.5 {
				t.Fatalf("%s top@%v 无父应从正中起飞: x0=%v", w.side, w.hitT, o.head.x0)
			}
		}
		if !found {
			t.Fatalf("找不到 %s top@%v", w.side, w.hitT)
		}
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

// TestDemoRngMulberry32 转换器的 w.a：32 位 Mulberry32（每步 state += 0x6D2B79F5）。
// 期望值由独立参考实现（Python）算出，防止 Go 侧位运算写错。
func TestDemoRngMulberry32(t *testing.T) {
	want := map[uint32][]float64{
		0:  {0.26642920868471265, 0.0003297457005828619, 0.2232720274478197},
		1:  {0.6270739405881613, 0.002735721180215478, 0.5274470399599522},
		7:  {0.011704753153026104, 0.06195825757458806, 0.97690763277933},
		11: {0.5115870486479253, 0.5299464082345366, 0.6081185641232878},
		99: {0.2604658124037087, 0.8048227655235678, 0.5408715349622071},
	}
	for seed, seq := range want {
		r := &demoRng{s: seed}
		for i, w := range seq {
			if got := r.float(); math.Abs(got-w) > 1e-15 {
				t.Fatalf("seed=%d 第%d个 float=%v want %v", seed, i, got, w)
			}
		}
	}
	// 全 [0,1) 且 pick(7) 只落 0..6
	r := &demoRng{s: 12345}
	for i := 0; i < 10000; i++ {
		v := r.float()
		if v < 0 || v >= 1 {
			t.Fatalf("float 越界: %v", v)
		}
	}
	r = &demoRng{s: 3}
	for i := 0; i < 1000; i++ {
		if p := r.pick(7); p < 0 || p > 6 {
			t.Fatalf("pick(7)=%d", p)
		}
	}
}

// TestDemoBouncesByKind 折返 lane（Chart JSON bounces）—— y0.a 0x0aa5–0x0ada：
// 仅当 name=="normal" && 不在链组 && (lane<0 || lane≥7) && gap≥180 && parentId≥0 才抽 {−1,+1,0}。
// 由于上排音符的 name 是 "top"、"long" 的 name 是 "long"，实际只有随机轨（lane=−2）普通音符
// 且有父（Links.To）+ 非链组 + 时间间隔 ≥180ms 时才会折返；长按永不折返。
func TestDemoBouncesByKind(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Version = 14
	a.State.Notes = []chart.MNote{
		{ID: "p1", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindNote},
		{ID: "r1", Side: chart.SideRed, Lane: 2, Time: 2000, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "r2", Side: chart.SideRed, Lane: 2, Time: 2400, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "l1", Side: chart.SideRed, Lane: 5, Time: 3000, Kind: chart.KindLong, LongTime: chart.Num(300)},
		{ID: "t1", Side: chart.SideRed, Lane: 1, Time: 4000, Kind: chart.KindNote, Top: chart.Bool(true)},
	}
	a.State.Links = []chart.Link{
		{From: "p1", To: "r1"},
		{From: "p1", To: "l1"},
		{From: "p1", To: "t1"},
	}
	c, p := demoCurve, 1-2*demoCurve
	sawBounce := false
	for seed := 1; seed <= 60; seed++ {
		a.State.RandSeed = seed
		d := a.buildDemo()
		if len(d.notes) != 5 {
			t.Fatalf("对象数=%d want 5", len(d.notes))
		}
		for _, o := range d.notes {
			tr := o.head
			uPlain := demoClamp01((tr.x1 - c) / p)
			switch o.hitT {
			case 2000: // r1：随机轨 + 有父 + gap=400 ≥180 → 可折返
				if math.Abs(tr.u1-uPlain) <= 1e-12 {
					continue
				}
				sawBounce = true
				if math.Abs(tr.u1-(2-uPlain)) > 1e-12 && math.Abs(tr.u1-(-uPlain)) > 1e-12 {
					t.Fatalf("bounces 只能是 −1/0/+1: u1=%v uPlain=%v", tr.u1, uPlain)
				}
				inMainR := false
				for _, x := range demoRFMainX {
					if math.Abs(tr.x0-x) < 1e-12 {
						inMainR = true
					}
				}
				if !inMainR {
					t.Fatalf("随机轨 x0=%v 应为抽签的主轨中心", tr.x0)
				}
			case 3000: // l1：长按 → name="long" → 永不折返
				if math.Abs(tr.u1-uPlain) > 1e-12 {
					t.Fatalf("长按不应折返: u1=%v want %v (seed %d)", tr.u1, uPlain, seed)
				}
			case 4000: // t1：上排且是反射子音符（parentId≥0）→ 不再固定 x0=0.5，走抽签 draw
				if math.Abs(tr.u1-uPlain) > 1e-12 {
					t.Fatalf("上排不应折返: u1=%v want %v", tr.u1, uPlain)
				}
				if tr.x1 != demoRFTopX[1] { // v3.49：默认悠久官方上排中轨 384/768=0.5
					t.Fatalf("上排 L1 x1=%v want %v", tr.x1, demoRFTopX[1])
				}
				inMain := false
				for _, x := range demoRFMainX {
					if math.Abs(tr.x0-x) < 1e-12 {
						inMain = true
					}
				}
				if !inMain {
					t.Fatalf("有父的上排音符 x0=%v 应为抽签的主轨中心（override 未命中时）", tr.x0)
				}
			default: // p1、r2（r2 随机轨但无父）
				if math.Abs(tr.u1-uPlain) > 1e-12 {
					t.Fatalf("不应折返: hitT=%v u1=%v want %v", o.hitT, tr.u1, uPlain)
				}
			}
		}
	}
	if !sawBounce {
		t.Fatalf("随机轨有父音符在 60 个种子下都没抽到折返 lane")
	}
}

// TestDemoChainGroupSharedDraw 链组（y0.a 分组 + cache）：
// 同一条链、同一轨上的音符属于一个组，组内抽签只掷一次（cache[gid]），x0 相同；
// 且 gid>0 时 bounces 恒为 0（不折返）。
func TestDemoChainGroupSharedDraw(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Version = 14
	a.State.Notes = []chart.MNote{
		{ID: "c1", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "c2", Side: chart.SideRed, Lane: 2, Time: 1800, Kind: chart.KindNote},
		{ID: "c3", Side: chart.SideRed, Lane: 2, Time: 2600, Kind: chart.KindNote},
		{ID: "x1", Side: chart.SideRed, Lane: 1, Time: 3400, Kind: chart.KindNote},
	}
	a.State.Chains = [][]string{{"c1", "c2", "c3"}}
	differs := false
	for seed := 1; seed <= 20; seed++ {
		a.State.RandSeed = seed
		d := a.buildDemo()
		// 自动演奏链组连线：相邻音符按 hitT 升序两两成对。
		if len(d.chains) != 2 {
			t.Fatalf("chains=%d want 2", len(d.chains))
		}
		for i, pr := range d.chains {
			wantA, wantB := float64(1000+i*800), float64(1800+i*800)
			if d.notes[pr[0]].hitT != wantA || d.notes[pr[1]].hitT != wantB {
				t.Fatalf("chain[%d] = %.0f→%.0f want %.0f→%.0f", i,
					d.notes[pr[0]].hitT, d.notes[pr[1]].hitT, wantA, wantB)
			}
		}
		var gx [3]float64
		gi := 0
		for _, o := range d.notes {
			if o.hitT == 3400 {
				// x1 独立音符不应记录
				continue
			}
			gx[gi] = o.head.x0
			gi++
			if o.head.x1 != demoRFMainX[2] {
				t.Fatalf("链组音符 x1=%v want %v", o.head.x1, demoRFMainX[2])
			}
		}
		if gi != 3 {
			t.Fatalf("链组音符数=%d want 3", gi)
		}
		if gx[0] != gx[1] || gx[1] != gx[2] {
			t.Fatalf("链组内 x0 应共用同一次抽签: %v", gx)
		}
		inMain := false
		for _, x := range demoRFMainX {
			if x == gx[0] {
				inMain = true
			}
		}
		if !inMain {
			t.Fatalf("链组 x0=%v 应在主轨中心表", gx[0])
		}
		if seed > 1 {
			// 跨种子不要求必异，但至少出现过一次变化
		}
		if gx[0] != demoMainX[0] && gx[0] != demoMainX[6] {
			differs = true
		}
	}
	if !differs {
		t.Logf("提示：链组抽签恰好总落在两端（仍合法）")
	}
}

// TestDemoVoVertical 纵向直落（y0.l）：version ≥13、非上排、0≤lane<7、Vo=true → isVertical，
// spawnX = laneX（直落）。同谱面去掉 Vo 则 x0 为抽签值（x0 与 x1 不强制相等）。
func TestDemoVoVertical(t *testing.T) {
	notes := []chart.MNote{
		{ID: "v1", Side: chart.SideRed, Lane: 1, Time: 1000, Kind: chart.KindNote, Vo: chart.Bool(true)},
		{ID: "v2", Side: chart.SideRed, Lane: 4, Time: 2000, Kind: chart.KindNote, Vo: chart.Bool(true)},
	}
	for seed := 1; seed <= 5; seed++ {
		a := newFixTestApp(t)
		a.State.Version = 14
		a.State.Notes = notes
		a.State.RandSeed = seed
		d := a.buildDemo()
		for _, o := range d.notes {
			if o.head.x0 != o.head.x1 || o.head.u0 != o.head.u1 {
				t.Fatalf("Vo 音符应纵向直落: x0=%v x1=%v u0=%v u1=%v", o.head.x0, o.head.x1, o.head.u0, o.head.u1)
			}
		}
	}
	// version ≤12：不纵向（y0.l 要求 version≥13）
	a := newFixTestApp(t)
	a.State.Version = 12
	a.State.Notes = []chart.MNote{
		{ID: "v1", Side: chart.SideRed, Lane: 1, Time: 1000, Kind: chart.KindNote, Vo: chart.Bool(true)},
	}
	a.State.RandSeed = 5
	// 注意：EncodeRbff 会把 version<12 抬到 13；12 保持 12。
	d := a.buildDemo()
	o := d.notes[0]
	if o.head.x0 == o.head.x1 && o.head.u0 == o.head.u1 {
		// 允许偶然抽到同轨，但此 seed 下按 Mulberry32 应不同；再换几个 seed 兜底
		same := true
		for seed := 1; seed <= 20; seed++ {
			a.State.RandSeed = seed
			dd := a.buildDemo()
			if dd.notes[0].head.x0 != dd.notes[0].head.x1 {
				same = false
				break
			}
		}
		if same {
			t.Fatalf("version=12 时 Vo 不应纵向直落")
		}
	}
}

// TestDemoRandomFallback 随机轨（y0 lane=−2）：0x043b–0x08f8 随机布局分配已复刻，
// 不再回退到编辑轨道；单音质量情况下等价于 rng.pick(7) 抽主轨中心。
func TestDemoRandomFallback(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Version = 14
	a.State.Notes = []chart.MNote{
		{ID: "q1", Side: chart.SideRed, Lane: 3, Time: 1000, Kind: chart.KindNote, Random: chart.Bool(true)},
	}
	a.State.RandSeed = 4
	d := a.buildDemo()
	o := d.notes[0]
	// Mulberry32(4) 第一次 pick(7) → 6 → v3.49 默认悠久主轨 demoRFMainX[6]=672/768=0.875
	want := demoRFMainX[6]
	if math.Abs(o.head.x1-want) > 1e-12 {
		t.Fatalf("随机轨落点 x1=%v want %v", o.head.x1, want)
	}
	if math.Abs(o.head.u1-demoClamp01((o.head.x1-demoCurve)/(1-2*demoCurve))) > 1e-12 {
		t.Fatalf("随机轨无父不应折返")
	}
	// 多颗同刻随机轨：掩码互斥，不能落同一轨
	a.State.Notes = []chart.MNote{
		{ID: "a", Side: chart.SideRed, Lane: 3, Time: 1000, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "b", Side: chart.SideRed, Lane: 3, Time: 1000, Kind: chart.KindNote, Random: chart.Bool(true)},
		{ID: "c", Side: chart.SideRed, Lane: 3, Time: 1000, Kind: chart.KindNote, Random: chart.Bool(true)},
	}
	a.State.RandSeed = 9
	dd := a.buildDemo()
	seen := map[float64]bool{}
	for _, no := range dd.notes {
		ok := false
		for _, x := range demoRFMainX {
			if math.Abs(no.head.x1-x) < 1e-12 {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("随机轨不在主轨中心表: x1=%v", no.head.x1)
		}
		if seen[no.head.x1] {
			t.Fatalf("同刻随机轨撞轨: x1=%v", no.head.x1)
		}
		seen[no.head.x1] = true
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

// TestDemoPocketConstant 上排三圆圈（.so topPocket，element=2）：半径 .rodata 0x123d18 = 0.05625，
// radiusPx = r·vp.dx → 直径 0.1125·boxW；位置固定 court (demoTopX[i], demoYEndTop)，压在上排判定线上
// （判定线内侧 199u：v3.10 保留上下 72u 留白，红方 lineY(1)−199u、蓝方翻转后 lineY(1)+199u）；x 取 0.11/0.5/0.89。
func TestDemoPocketConstant(t *testing.T) {
	if demoPocketRadius != 0.05625 {
		t.Fatalf("demoPocketRadius=%v want 0.05625", demoPocketRadius)
	}
	c := &canvas{w: 1426.3, h: 868, bw: 1}
	two := demoLayoutAt(c, true)
	r, b := two.courtR, two.courtB
	rz := 2 * demoPocketRadius * float64(r.runX())
	if math.Abs(rz-0.1125*float64(r.runX())) > 1e-9 {
		t.Fatalf("pocket 直径=%v want 0.1125·runX=%v", rz, 0.1125*float64(r.runX()))
	}
	u := float64(r.unit)
	if want := float64(r.lineY(1)) - 199*u; math.Abs(float64(r.lineY(demoYEndTop))-want) > 0.05 {
		t.Fatalf("红圈心应在判定线上方 199u: got %v want %v", r.lineY(demoYEndTop), want)
	}
	if want := float64(b.lineY(1)) + 199*u; math.Abs(float64(b.lineY(demoYEndTop))-want) > 0.05 {
		t.Fatalf("蓝圈心应在判定线下方 199u: got %v want %v", b.lineY(demoYEndTop), want)
	}
	for _, cx := range demoTopX {
		bx, by := b.pt(cx, demoYEndTop)
		rx, ry := r.pt(1-cx, 1-demoYEndTop)
		if math.Abs(float64(bx-rx)) > 0.05 || math.Abs(float64(by-ry)) > 0.05 {
			t.Fatalf("三圆圈 180° 关系不成立 x=%v: blue=(%v,%v) red(1−)=(%v,%v)", cx, bx, by, rx, ry)
		}
	}
}

// TestDemoSpeedControl 演示音符速度（v1.13.1 修正语义）：右侧水平滑块左右拖拽（1.0–3.0，0.1 吸附）；
// 歌曲/谱面时钟保持 1.0x（不再整体加速），速度只让音符在轨道上飞得更快、同轨间距变大。
func TestDemoSpeedControl(t *testing.T) {
	for _, tc := range []struct{ in, want float64 }{
		{0.2, 1.0}, {1.0, 1.0}, {1.04, 1.0}, {1.05, 1.1}, {2.5, 2.5}, {2.54, 2.5},
		{2.96, 3.0}, {3.0, 3.0}, {3.6, 3.0},
	} {
		if got := demoClampSpeed(tc.in); got != tc.want {
			t.Fatalf("demoClampSpeed(%v)=%v want %v", tc.in, got, tc.want)
		}
	}

	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	a.Render()
	c := newCanvas(a, a.r)
	btn := a.demoButtonRect(c)
	clickAt(a, (btn.L+btn.R)/2, (btn.T+btn.B)/2)
	d := a.demo
	if d == nil || !d.active {
		t.Fatalf("未进入演示")
	}
	if demoDefaultSpeed != 2.5 || d.speed != 2.5 {
		t.Fatalf("默认倍速=%v want 2.5", d.speed)
	}
	L := demoLayoutAtMode(c, d.two, d.isReflesia())
	// 滑块在右侧面板：窗口右半区、贴右缘内 padX，且在场地可用区内
	if L.spdTrack.L < c.w/2 || math.Abs(float64(L.spdTrack.R-(c.w-L.padX))) > 0.01 {
		t.Fatalf("速度滑块未在右侧: track=%+v w=%v padX=%v", L.spdTrack, c.w, L.padX)
	}
	if L.spdTrack.T < L.areaTop || L.restartBtn.B > L.areaBot {
		t.Fatalf("右侧面板超出场地可用区: track=%+v restart=%+v area=%v..%v", L.spdTrack, L.restartBtn, L.areaTop, L.areaBot)
	}

	cy := (L.spdTrack.T + L.spdTrack.B) / 2
	xAt := func(v float64) float32 {
		return L.spdTrack.L + L.spdTrack.w()*float32((v-demoSpeedMin)/(demoSpeedMax-demoSpeedMin))
	}
	// 按下滑块 40%（x1.8）→ 拖动到 75%（x2.5）
	a.MouseDown(xAt(1.8), cy, 0, 0)
	if !d.speedDrag {
		t.Fatalf("按下滑块应进入拖拽状态")
	}
	if math.Abs(d.speed-1.8) > 1e-9 {
		t.Fatalf("按下 1.8 位置倍速=%v want 1.8", d.speed)
	}
	a.MouseMove(xAt(2.5), cy)
	if math.Abs(d.speed-2.5) > 1e-9 {
		t.Fatalf("拖到 2.5 位置倍速=%v want 2.5", d.speed)
	}
	// 连续拖到两端并越界：夹到 3.0 / 1.0
	a.MouseMove(L.spdTrack.R+80, cy)
	if d.speed != 3.0 {
		t.Fatalf("拖过右端倍速=%v want 3.0", d.speed)
	}
	a.MouseMove(L.spdTrack.L-80, cy)
	if d.speed != 1.0 {
		t.Fatalf("拖过左端倍速=%v want 1.0", d.speed)
	}
	// 0.1 吸附：x2.0 右移 2px 仍 2.0，右移 5px → 2.1
	a.MouseMove(xAt(2.0)+2, cy)
	if math.Abs(d.speed-2.0) > 1e-9 {
		t.Fatalf("2.0+2px 倍速=%v want 2.0（0.1 吸附）", d.speed)
	}
	a.MouseMove(xAt(2.0)+5, cy)
	if math.Abs(d.speed-2.1) > 1e-9 {
		t.Fatalf("2.0+5px 倍速=%v want 2.1（0.1 吸附）", d.speed)
	}
	a.MouseMove(xAt(2.0), cy)
	a.MouseUp(xAt(2.0), cy, 0, 0)
	if d.speedDrag {
		t.Fatalf("松手应结束速度拖拽")
	}
	sp := d.speed
	a.MouseMove(xAt(2.8), cy)
	if d.speed != sp {
		t.Fatalf("松手后移动不应再改倍速: %v → %v", sp, d.speed)
	}
	a.Render()

	// 记录 1.0x 轨迹（hit / baseFly）
	type trSnap struct{ start, hit, baseFly float64 }
	snaps := make([]trSnap, len(d.notes))
	for i, o := range d.notes {
		snaps[i] = trSnap{o.head.start, o.head.hit, o.head.baseFly}
		if o.head.baseFly <= 0 {
			t.Fatalf("音符 %d baseFly=%v 应 >0", i, o.head.baseFly)
		}
	}

	// 墙钟路径（无音频）：调速不改谱面/歌曲时钟，lastTick 回拨 100ms → 谱面只前进 ~100ms
	d.phase = demoPlaying
	d.now = 0
	a.setDemoSpeed(2.5)
	if d.speed != 2.5 {
		t.Fatalf("速度=%v want 2.5", d.speed)
	}
	d.lastTick = time.Now().Add(-100 * time.Millisecond)
	a.Tick()
	if d.now < 70 || d.now > 150 {
		t.Fatalf("2.5x 墙钟 100ms 后 now=%v want≈100（歌曲时钟保持 1x）", d.now)
	}
	if a.engine != nil && a.engine.State().Playing { // 无音频时引擎不应被拉起
		t.Fatalf("无音频不应启动引擎")
	}
	if a.engine != nil {
		if r := a.engine.State().Rate; math.Abs(r-1.0) > 1e-9 {
			t.Fatalf("引擎 rate=%v want 1.0（速度只作用于音符）", r)
		}
	}

	// 音符轨迹：hit 不变，start = hit − baseFly/speed
	for i, o := range d.notes {
		s := snaps[i]
		if math.Abs(o.head.hit-s.hit) > 1e-9 {
			t.Fatalf("音符 %d hit 被改: %v → %v", i, s.hit, o.head.hit)
		}
		want := s.hit - s.baseFly/2.5
		if math.Abs(o.head.start-want) > 1e-9 {
			t.Fatalf("音符 %d start=%v want %v（2.5x）", i, o.head.start, want)
		}
	}

	// 轨道间距：同轨两颗音符在 1x 下的归一化 y 间距，2.5x 下放大 2.5 倍
	t1 := newDemoTraj(0.5, 0.5, 0, false, 0, 1000)   // baseFly=1000
	t2 := newDemoTraj(0.5, 0.5, 0, false, 400, 1400) // 同轨晚 400ms 命中
	at := 1100.0
	_, y1a := t1.posAt(at)
	_, y2a := t2.posAt(at)
	gap1 := y2a - y1a
	t1.setSpeed(2.5)
	t2.setSpeed(2.5)
	_, y1b := t1.posAt(at)
	_, y2b := t2.posAt(at)
	gap2 := y2b - y1b
	if gap1 == 0 || math.Abs(math.Abs(gap2/gap1)-2.5) > 1e-9 {
		t.Fatalf("同轨间距未按速度放大: 1x=%v 2.5x=%v ratio=%v", gap1, gap2, math.Abs(gap2/gap1))
	}
	// 回到 1.0x 应精确还原
	t1.setSpeed(1.0)
	t2.setSpeed(1.0)
	if t1.start != 0 || t2.start != 400 {
		t.Fatalf("1.0x 未还原 start: %v / %v", t1.start, t2.start)
	}
	a.KeyDown(win32.VK_ESCAPE, 0)
}

// TestDemoSeekRewind 演示无级倒带：按住底部进度条拖动时冻结时钟、左右来回都精确跟手（可往回缩），
// 松手恢复播放；点进度条跳转重算连击/特效；←/→ 每次 ±2s；结束态往回拖恢复播放。
func TestDemoSeekRewind(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = demoTestNotes()
	a.Render()
	c := newCanvas(a, a.r)
	btn := a.demoButtonRect(c)
	clickAt(a, (btn.L+btn.R)/2, (btn.T+btn.B)/2)
	d := a.demo
	if d == nil || !d.active {
		t.Fatalf("未进入演示")
	}
	L := demoLayoutAt(c, d.two)
	cy := L.progY

	// 点进度条 50% → 谱面时间≈2250ms，已命中数=该时刻前的事件数，不产生爆点特效
	clickAt(a, L.progX+L.progW*0.5, cy)
	if math.Abs(d.now-2250) > 1 {
		t.Fatalf("点 50%% 进度条 now=%v want≈2250", d.now)
	}
	wantCombo := 0
	for _, ev := range d.hits {
		if ev.t <= d.now+0.001 {
			wantCombo++
		}
	}
	if d.combo != wantCombo || d.hitIdx != wantCombo || len(d.fx) != 0 || d.maxCombo != wantCombo {
		t.Fatalf("倒带后结算: combo=%d idx=%d max=%d fx=%d want %d/0fx", d.combo, d.hitIdx, d.maxCombo, len(d.fx), wantCombo)
	}
	a.Render()

	// 无级拖动：按下冻结时钟（不切 phase），左右来回拖都能逐像素跟手
	a.MouseDown(L.progX+L.progW*0.8, cy, 0, 0)
	if !d.seekDrag || d.phase != demoPlaying {
		t.Fatalf("按进度条应进入拖动且保持 demoPlaying: drag=%v phase=%v", d.seekDrag, d.phase)
	}
	if math.Abs(d.now-3600) > 1 {
		t.Fatalf("按下 80%% now=%v want 3600", d.now)
	}
	// 拖动中 Tick 不推进谱面时间
	d.lastTick = time.Now().Add(-100 * time.Millisecond)
	a.Tick()
	if math.Abs(d.now-3600) > 1 {
		t.Fatalf("拖动中 Tick 不应推进: now=%v want 3600", d.now)
	}
	a.MouseMove(L.progX+L.progW*0.2, cy)
	if math.Abs(d.now-900) > 1 {
		t.Fatalf("拖到 20%% now=%v want≈900", d.now)
	}
	a.MouseMove(L.progX+L.progW*0.21, cy) // 945：继续向右
	if math.Abs(d.now-945) > 0.01 {
		t.Fatalf("拖到 21%% now=%v want 945", d.now)
	}
	a.MouseMove(L.progX+L.progW*0.195, cy) // 877.5：往回缩
	if math.Abs(d.now-877.5) > 0.01 {
		t.Fatalf("往回缩到 19.5%% now=%v want 877.5", d.now)
	}
	a.MouseMove(L.progX+L.progW*0.2, cy)
	a.MouseUp(L.progX+L.progW*0.2, cy, 0, 0)
	if d.seekDrag {
		t.Fatalf("松手应结束拖动")
	}
	if d.phase != demoPlaying {
		t.Fatalf("松手后应恢复播放: %v", d.phase)
	}
	at := d.now
	a.MouseMove(L.progX+L.progW*0.9, cy)
	if d.now != at {
		t.Fatalf("松手后移动不应再跳转: %v → %v", at, d.now)
	}

	// 暂停态拖动：松手保持暂停、时间停在新位置
	a.KeyDown(' ', 0)
	if d.phase != demoPaused {
		t.Fatalf("空格应暂停: %v", d.phase)
	}
	a.MouseDown(L.progX+L.progW*0.6, cy, 0, 0)
	a.MouseMove(L.progX+L.progW*0.4, cy)
	a.MouseUp(L.progX+L.progW*0.4, cy, 0, 0)
	if d.phase != demoPaused || math.Abs(d.now-1800) > 1 {
		t.Fatalf("暂停态拖动后应仍暂停且 now≈1800: phase=%v now=%v", d.phase, d.now)
	}
	a.KeyDown(' ', 0) // 继续

	// ←/→ 退/进 2 秒（夹在 startMS..endMS）
	a.KeyDown(win32.VK_RIGHT, 0)
	if math.Abs(d.now-3800) > 1 {
		t.Fatalf("→ 后 now=%v want≈3800", d.now)
	}
	a.KeyDown(win32.VK_LEFT, 0)
	a.KeyDown(win32.VK_LEFT, 0)
	if d.now != d.startMS {
		t.Fatalf("← 两次应夹到起点: now=%v", d.now)
	}
	a.KeyDown(win32.VK_RIGHT, 0)
	if math.Abs(d.now-2000) > 1 {
		t.Fatalf("起点 → now=%v want 2000", d.now)
	}

	// 演奏完成后往回拖 → 回到播放态并继续
	d.now = d.endMS
	a.Tick()
	if d.phase != demoFinished {
		t.Fatalf("到终点应 finished: %v", d.phase)
	}
	a.Render()
	clickAt(a, L.progX+L.progW*0.3, cy)
	if d.phase != demoPlaying {
		t.Fatalf("结束态倒带后应恢复播放: %v", d.phase)
	}
	a.Render()
	a.KeyDown(win32.VK_ESCAPE, 0)
}

// TestDemoPanelSwitch 演示模式右侧面板（v1.14.0）：4 个难度切换（Basic / Medium / Hard / Special，2×2 网格，保留倍速、
// 按新难度重建从头演奏、无音符难度拒绝切换）、「重新开始」按钮、顶部留空压紧。
func TestDemoPanelSwitch(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Difficulty = chart.Basic
	a.State.Notes = demoTestNotes()
	medNotes := []chart.MNote{
		{ID: "m1", Side: chart.SideRed, Lane: 3, Time: 500, Kind: chart.KindNote},
		{ID: "m2", Side: chart.SideRed, Lane: 2, Time: 1200, Kind: chart.KindNote},
	}
	a.diffStore = map[chart.Difficulty]chartSnapshot{
		chart.Medium: {Notes: medNotes, FlyTime: 2400, Version: 13, OffsetMS: chart.DefaultOffsetMS},
	}
	a.Render()
	c := newCanvas(a, a.r)
	btn := a.demoButtonRect(c)
	clickAt(a, (btn.L+btn.R)/2, (btn.T+btn.B)/2)
	d := a.demo
	if d == nil || !d.active {
		t.Fatalf("未进入演示")
	}
	if d.diff != "Basic" || d.noteCount != 8 {
		t.Fatalf("初始演示 diff=%q noteCount=%d want Basic/8", d.diff, d.noteCount)
	}
	L := demoLayoutAtMode(c, d.two, d.isReflesia())
	// 上下留空（编辑器 UI 布局，非 .so 场地常数）各减 20%：topH 44→35.2、areaTop 46→36.8、底栏 56→44.8
	if math.Abs(float64(L.topH-44*0.8)) > 0.01 || math.Abs(float64(L.areaTop-46*0.8)) > 0.01 {
		t.Fatalf("顶部留空 topH=%v areaTop=%v want 35.2/36.8", L.topH, L.areaTop)
	}
	if bot := c.h - L.areaBot; math.Abs(float64(bot-56*0.8)) > 0.01 {
		t.Fatalf("底部留空=%v want 44.8", bot)
	}
	// 4 个难度按钮：位于右侧、2×2 网格、互不重叠
	for i := 0; i < 4; i++ {
		b := L.diffBtns[i]
		if b.L < c.w/2 {
			t.Fatalf("难度按钮 %d 不在右侧: %+v", i, b)
		}
		for j := 0; j < i; j++ {
			o := L.diffBtns[j]
			if b.L < o.R && o.L < b.R && b.T < o.B && o.T < b.B {
				t.Fatalf("难度按钮 %d 与 %d 重叠: %+v vs %+v", i, j, b, o)
			}
		}
	}
	if L.diffBtns[1].L < L.diffBtns[0].R || L.diffBtns[3].L < L.diffBtns[2].R || L.diffBtns[2].T < L.diffBtns[0].B {
		t.Fatalf("难度按钮 2×2 排布异常: %+v", L.diffBtns)
	}
	// 竖向顺序：难度按钮 → 速度滑块 → 重新开始，整体在场地可用区内
	minDiffB := L.diffBtns[0].B
	for _, b := range L.diffBtns {
		if b.B > minDiffB {
			minDiffB = b.B
		}
	}
	if L.spdTrack.T < minDiffB || L.restartBtn.T < L.spdTrack.B {
		t.Fatalf("右侧面板竖向顺序异常: diff=%+v spd=%+v restart=%+v", L.diffBtns[0], L.spdTrack, L.restartBtn)
	}
	if L.diffBtns[0].T < L.areaTop || L.restartBtn.B > L.areaBot {
		t.Fatalf("右侧面板超出场地可用区: diffT=%v restartB=%v area=%v..%v", L.diffBtns[0].T, L.restartBtn.B, L.areaTop, L.areaBot)
	}

	// 先把倍速拖到 x2.0
	cyS := (L.spdTrack.T + L.spdTrack.B) / 2
	x20 := L.spdTrack.L + L.spdTrack.w()*0.5
	a.MouseDown(x20, cyS, 0, 0)
	a.MouseUp(x20, cyS, 0, 0)
	if math.Abs(d.speed-2.0) > 1e-9 {
		t.Fatalf("拖到 x2.0 后倍速=%v", d.speed)
	}
	// 点 Medium → 切换编辑器难度并重建演示（保留倍速 2.0、从起点开始、音符数=2）
	clickAt(a, (L.diffBtns[1].L+L.diffBtns[1].R)/2, (L.diffBtns[1].T+L.diffBtns[1].B)/2)
	d = a.demo
	if d == nil || !d.active {
		t.Fatalf("切换 Medium 后演示丢失")
	}
	if a.State.Difficulty != chart.Medium || d.diff != "Medium" || d.noteCount != 2 {
		t.Fatalf("切换 Medium 后: state=%v demo.diff=%q noteCount=%d", a.State.Difficulty, d.diff, d.noteCount)
	}
	if len(a.State.Notes) != len(medNotes) {
		t.Fatalf("切换 Medium 后编辑器谱面音符=%d want %d", len(a.State.Notes), len(medNotes))
	}
	if math.Abs(d.speed-2.0) > 1e-9 || d.phase != demoPlaying || d.now != d.startMS || d.combo != 0 {
		t.Fatalf("切换 Medium 后演示状态: speed=%v phase=%v now=%v combo=%d", d.speed, d.phase, d.now, d.combo)
	}
	// Basic 已存回 diffStore → 点 Basic 切回
	clickAt(a, (L.diffBtns[0].L+L.diffBtns[0].R)/2, (L.diffBtns[0].T+L.diffBtns[0].B)/2)
	d = a.demo
	if d == nil || a.State.Difficulty != chart.Basic || d.diff != "Basic" || d.noteCount != 8 {
		t.Fatalf("切回 Basic 失败: state=%v demo=%+v", a.State.Difficulty, d)
	}
	if math.Abs(d.speed-2.0) > 1e-9 {
		t.Fatalf("切回 Basic 后倍速=%v want 2.0（应保留）", d.speed)
	}
	// 无音符的 Hard：拒绝切换，保持 Basic 演示
	clickAt(a, (L.diffBtns[2].L+L.diffBtns[2].R)/2, (L.diffBtns[2].T+L.diffBtns[2].B)/2)
	if a.State.Difficulty != chart.Basic || a.demo == nil || a.demo.diff != "Basic" {
		t.Fatalf("无音符 Hard 不应切换: state=%v demo=%+v", a.State.Difficulty, a.demo)
	}
	// 「重新开始」：中途中点后点击 → 回到起点、连击/特效清零
	d = a.demo
	a.MouseDown(L.progX+L.progW*0.5, L.progY, 0, 0)
	a.MouseUp(L.progX+L.progW*0.5, L.progY, 0, 0)
	if d.now < 1000 || d.combo == 0 {
		t.Fatalf("倒带到中点应已有连击: now=%v combo=%d", d.now, d.combo)
	}
	clickAt(a, (L.restartBtn.L+L.restartBtn.R)/2, (L.restartBtn.T+L.restartBtn.B)/2)
	if d.phase != demoPlaying || d.now != d.startMS || d.combo != 0 || d.hitIdx != 0 || len(d.fx) != 0 {
		t.Fatalf("重新开始未重置: phase=%v now=%v combo=%d idx=%d fx=%d", d.phase, d.now, d.combo, d.hitIdx, len(d.fx))
	}
	a.Render()
	a.KeyDown(win32.VK_ESCAPE, 0)
}

// TestDemoFxExpiresAndPauseClears 命中特效按 animT 0.46s 过期；暂停时清空，结束后绘制层也不残留。

// TestDemoJustReflecGoldNote 金色普通音符（isJustReflec）：演示固定选圆形 goldPuck（与编辑器
// 预览 justreflec_* 一致，即使同时带 VO 也不变心形金盘），命中时金爆/左右滑光刃 + JUST REFLEC +10
// 奖励分，seek/restart 正确重置/重算。
func TestDemoJustReflecGoldNote(t *testing.T) {
	if got := gmObjElement(&demoObj{kind: demoObjNote, jreflec: true, top: false}); got != gameskin.GoldPuck {
		t.Fatalf("jreflec normal element=%v want GoldPuck", got)
	}
	if got := gmObjElement(&demoObj{kind: demoObjNote, jreflec: true, vert: true}); got != gameskin.GoldPuck {
		t.Fatalf("jreflec vertical element=%v want GoldPuck（金色音符保持圆形）", got)
	}
	if got := gmObjElement(&demoObj{kind: demoObjNote, jreflec: true, top: true}); got != gameskin.TopPuck {
		t.Fatalf("jreflec top should fall back TopPuck, got %v", got)
	}

	a := newFixTestApp(t)
	a.State.Notes = []chart.MNote{{
		ID: "jr1", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote,
		JustReflec: chart.Bool(true),
	}}
	a.Render()
	c := newCanvas(a, a.r)
	btn := a.demoButtonRect(c)
	clickAt(a, (btn.L+btn.R)/2, (btn.T+btn.B)/2)
	d := a.demo
	if d == nil || !d.active || len(d.notes) != 1 || len(d.hits) != 1 {
		t.Fatalf("进入演示失败: %+v", d)
	}
	if !d.notes[0].jreflec {
		t.Fatalf("demoObj 未带上 jreflec: %+v", d.notes[0])
	}
	el := gmObjElement(&d.notes[0])
	if el != gameskin.GoldPuck && el != gameskin.VerticalGoldPuck {
		t.Fatalf("金色音符元素=%v", el)
	}
	if !d.hits[0].jreflec || !d.hits[0].gold {
		t.Fatalf("命中事件未标记 JustReflec/金色: %+v", d.hits[0])
	}

	// v3.22：0 能量时 JustReflec 命中不触发 +10/金爆/横滑，按普通 JUST 处理。
	// 2026-12-26：进入演示默认手动；该测试校验自动分支，先开启自动演奏。
	a.setDemoAutoPlay(true)
	d.animT = 1
	d.now = d.hits[0].t + 0.01
	a.demoAdvanceHits()
	if d.jrCount != 0 || d.jrBonus != 0 {
		t.Fatalf("0 能量不应加分: jrCount=%d jrBonus=%d want 0/0", d.jrCount, d.jrBonus)
	}
	if len(d.jrfx) != 0 {
		t.Fatalf("0 能量不应生成横滑/攻击球: %d", len(d.jrfx))
	}
	if len(d.fx) != 1 || d.fx[0].jreflec || d.fx[0].gold {
		t.Fatalf("0 能量命中应为普通 JUST 特效: %+v", d.fx)
	}

	// 构造带时间顺序的命中表：33 普通(9900) + JR1(+300=10200，仅 1 条，不发射) +
	// 33 普通(+9900=20100，2 条) + JR2(+300=20400，>1 条，发射扣 10000 剩 10400=库存 1)。
	d.animT = 2
	d.hits = make([]demoHitEv, 0, 68)
	for i := 0; i < 33; i++ {
		d.hits = append(d.hits, demoHitEv{t: float64(10 + i*10), x: 0.24, y: 1, side: chart.SideRed})
	}
	ball := []demoJrBallSpec{{dur: 2.4, targetX: 0.5, primary: true}}
	d.hits = append(d.hits, demoHitEv{
		t: 400, x: 0.24, y: 1, side: chart.SideRed, gold: true, jreflec: true, jrBalls: ball,
	})
	for i := 0; i < 33; i++ {
		d.hits = append(d.hits, demoHitEv{t: float64(410 + i*10), x: 0.24, y: 1, side: chart.SideRed})
	}
	d.hits = append(d.hits, demoHitEv{
		t: 1000, x: 0.24, y: 1, side: chart.SideRed, gold: true, jreflec: true, jrBalls: ball,
	})
	d.startMS, d.endMS = 0, 2000
	d.noteCount = len(d.hits)
	a.demoSeek(0)
	if d.jrCount != 0 || d.jrBonus != 0 || d.jrPts[0] != 0 {
		t.Fatalf("倒带未重置: count=%d bonus=%d jr=%d", d.jrCount, d.jrBonus, d.jrPts[0])
	}
	a.demoSeek(0.5)
	if d.jrCount != 0 || d.jrBonus != 0 {
		t.Fatalf("仅普通命中不应加分: %d/%d", d.jrCount, d.jrBonus)
	}
	a.demoSeek(401)
	if d.jrCount != 0 || d.jrBonus != 0 || d.jrPts[0] != 10200 {
		t.Fatalf("JR1 仅 1 条能量不应发射/加分: count=%d bonus=%d jr=%d", d.jrCount, d.jrBonus, d.jrPts[0])
	}
	a.demoSeek(1001)
	if d.jrCount != 1 || d.jrBonus != demoJustReflecBonus {
		t.Fatalf("JR2 发射后未计 1 次 +10: count=%d bonus=%d", d.jrCount, d.jrBonus)
	}
	if d.jrPts[0] != 10400 {
		t.Fatalf("seek 后 jrPts=%d want 10400（20400−10000，库存 1）", d.jrPts[0])
	}
	a.demoSeek(0)
	if d.jrCount != 0 || d.jrBonus != 0 {
		t.Fatalf("再次倒带未重置: %d/%d", d.jrCount, d.jrBonus)
	}
	a.restartDemo()
	if d.jrCount != 0 || d.jrBonus != 0 {
		t.Fatalf("restart 未重置: %d/%d", d.jrCount, d.jrBonus)
	}
}

// TestDemoSimAndTargetMatchEditor 编辑器预览里的两类金色标记必须带进自动演奏：
//   - 同时押(sim)：编辑器用 rb.MarkSim 动态计算（工程里不一定存 sim 字段）；
//   - 反射源(Links.From)：编辑器 targets[l.From] 让该音符显示金球，演示用 GoldPuck。
func TestDemoSimAndTargetMatchEditor(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Version = 14
	a.State.Notes = []chart.MNote{
		{ID: "s1", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindNote},
		{ID: "s2", Side: chart.SideRed, Lane: 4, Time: 1000, Kind: chart.KindNote},
		{ID: "src", Side: chart.SideRed, Lane: 2, Time: 1600, Kind: chart.KindNote},
		{ID: "tg", Side: chart.SideRed, Lane: 5, Time: 2200, Kind: chart.KindNote},
	}
	a.State.Links = []chart.Link{{From: "src", To: "tg"}}
	d := a.buildDemo()
	simCount, targetIndex, plainIndex := 0, -1, -1
	for i := range d.notes {
		o := &d.notes[i]
		if o.id == "s1" || o.id == "s2" {
			if !o.sim {
				t.Fatalf("同时押 %s 未能在演示中标记 sim", o.id)
			}
			simCount++
		}
		if o.id == "src" {
			targetIndex = i
			if !o.target {
				t.Fatalf("反射源 src 未标记 target")
			}
		}
		if o.id == "tg" {
			plainIndex = i
			if o.target {
				t.Fatalf("反射子音符 tg 不应标记 target（编辑器只给 Links.From 金球）")
			}
		}
	}
	if simCount != 2 {
		t.Fatalf("同时押音符数=%d want 2", simCount)
	}
	if targetIndex < 0 || plainIndex < 0 {
		t.Fatalf("未找到 src/tg: %d/%d", targetIndex, plainIndex)
	}
	if got := gmObjElement(&d.notes[targetIndex]); got != gameskin.GoldPuck {
		t.Fatalf("反射源元素=%v want GoldPuck", got)
	}
	if got := gmObjElement(&d.notes[plainIndex]); got == gameskin.GoldPuck {
		t.Fatalf("反射子音符不应是 GoldPuck")
	}
	foundGold := false
	for _, h := range d.hits {
		if h.t == 1600 && h.gold {
			foundGold = true
		}
	}
	if !foundGold {
		t.Fatalf("反射源命中事件未标记金色特效")
	}
}

func TestDemoFxExpiresAndPauseClears(t *testing.T) {
	a := newFixTestApp(t)
	a.demo = &demoState{
		active: true, phase: demoPlaying, animT: 1.0,
		fx: []demoFx{{t0: 0.0, x: 0.2, y: 1}, {t0: 0.8, x: 0.4, y: 1}},
	}
	a.demoAdvanceHits()
	if len(a.demo.fx) != 1 || a.demo.fx[0].t0 != 0.8 {
		t.Fatalf("过期特效未清理: %+v", a.demo.fx)
	}
	a.toggleDemoPause()
	if a.demo.phase != demoPaused || len(a.demo.fx) != 0 {
		t.Fatalf("暂停未清空特效: phase=%v fx=%d", a.demo.phase, len(a.demo.fx))
	}
	// 结束态 drawDemoFx 直接返回（不应再画残留特效）。
	a.demo.phase = demoFinished
	a.demo.fx = []demoFx{{t0: 0.8, x: 0.4, y: 1}}
	c := newCanvas(a, a.r)
	a.drawDemoFx(c, demoLayoutAt(c, false))
}
