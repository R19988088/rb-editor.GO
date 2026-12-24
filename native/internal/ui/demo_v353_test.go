package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// v3.53：悠久（6 代）开局 READY 字样动画（官方 ready.rs：ARE YOU / READY? 金字，tick 1..110）。

func TestDemoV353ReadyWindowAndTick(t *testing.T) {
	if demoRFReadyEndMS != 1350 || demoRFReadyFrames != 110 || demoRFReadyAudioLeadMS != 1500 {
		t.Fatalf("READY 时间常量异常: end=%v frames=%d lead=%v", demoRFReadyEndMS, demoRFReadyFrames, demoRFReadyAudioLeadMS)
	}
	a := newFixTestApp(t)
	a.State.Notes = []chart.MNote{{ID: "n1", Side: chart.SideRed, Lane: 3, Time: 2000, Kind: chart.KindNote}}
	d := a.buildDemo()
	a.demo = d
	if !d.isReflesia() {
		t.Fatalf("默认应为悠久皮肤")
	}
	// 首音符 2000ms → 入场等待拍+飞行前移后 startMS 应为 0，READY 窗口 [0,1350]
	if d.startMS != 0 {
		t.Fatalf("startMS=%v want 0", d.startMS)
	}
	s, e, ok := demoRFReadyWindow(d)
	if !ok || s != 0 || e != 1350 {
		t.Fatalf("READY 窗口=(%v,%v,%v) want (0,1350,true)", s, e, ok)
	}
	// 压缩到 1350ms 时窗口内线性覆盖 tick 1..110
	if tk, ok := demoRFReadyTickAt(s, e, 0); !ok || tk != 1 {
		t.Fatalf("tick(0)=%d,%v want 1", tk, ok)
	}
	if tk, ok := demoRFReadyTickAt(s, e, 1350); !ok || tk != 110 {
		t.Fatalf("tick(1350)=%d,%v want 110", tk, ok)
	}
	if tk, ok := demoRFReadyTickAt(s, e, 1350.0/2); !ok || math.Abs(float64(tk)-55.5) > 1.0 {
		t.Fatalf("tick(675)=%d want ≈55", tk)
	}
	if _, ok := demoRFReadyTickAt(s, e, 1400); ok {
		t.Fatalf("超出窗口不应有 tick")
	}

	// 首音符很晚 → demo 起点 > 1350 → 不播
	a.State.Notes = []chart.MNote{{ID: "n1", Side: chart.SideRed, Lane: 3, Time: 9000, Kind: chart.KindNote}}
	d2 := a.buildDemo()
	if d2.startMS <= demoRFReadyEndMS {
		t.Fatalf("晚起点用例 startMS=%v 应 > 1350", d2.startMS)
	}
	if _, _, ok := demoRFReadyWindow(d2); ok {
		t.Fatalf("起点晚于 1350 不应播 READY")
	}

	// 经典皮肤不播 READY
	a.setDemoSkin(demoSkinClassic)
	d3 := a.buildDemo()
	d3.active = true
	d3.phase = demoPlaying
	if _, _, ok := demoRFReadyWindow(d3); ok {
		t.Fatalf("经典皮肤不应播 6 代 READY")
	}
}

func TestDemoV353ReadyAnimData(t *testing.T) {
	// 压暗：tick 1 → floor(0.1×178)=17 → 17/255；tick 10 → 178/255；tick 110 → 0
	if got := demoRFReadyDim(0); got != 0 {
		t.Fatalf("dim(0)=%v want 0", got)
	}
	if got := demoRFReadyDim(1); !demoV351Near(got, 17.0/255.0) {
		t.Fatalf("dim(1)=%v want 17/255", got)
	}
	if got := demoRFReadyDim(10); !demoV351Near(got, 178.0/255.0) {
		t.Fatalf("dim(10)=%v want 178/255", got)
	}
	if got := demoRFReadyDim(37); !demoV351Near(got, 178.0/255.0) {
		t.Fatalf("dim(37)=%v want 178/255", got)
	}
	if got := demoRFReadyDim(110); got != 0 {
		t.Fatalf("dim(110)=%v want 0", got)
	}
	// 行数据对齐官方 ready.rs ROWS
	r0, r1 := demoRFReadyRows[0], demoRFReadyRows[1]
	if r0.initial != [2]float64{212, 601} || r0.ending != [2]float64{426, 620} || r0.joined != [2]float64{343, 601} ||
		r0.initialSize != [2]float64{184, 150} || r0.endingSize != [2]float64{274, 58} || r0.joinedSize != [2]float64{442, 150} ||
		r0.start != 12 || r0.shine != 37 || r0.exitDir != -1 {
		t.Fatalf("READY 行0 数据异常: %+v", r0)
	}
	if r1.initial != [2]float64{364, 694} || r1.ending != [2]float64{534, 706} || r1.joined != [2]float64{468, 694} ||
		r1.initialSize != [2]float64{158, 102} || r1.endingSize != [2]float64{226, 64} || r1.joinedSize != [2]float64{360, 102} ||
		r1.start != 20 || r1.shine != 44 || r1.exitDir != 1 {
		t.Fatalf("READY 行1 数据异常: %+v", r1)
	}
	if r0.initialAsset != "rf/ready_text_00" || r0.endingAsset != "rf/ready_text_01" || r0.joinedAsset != "rf/ready_text_all_00" ||
		r1.initialAsset != "rf/ready_text_02" || r1.endingAsset != "rf/ready_text_03" || r1.joinedAsset != "rf/ready_text_all_01" {
		t.Fatalf("READY 贴图名异常")
	}
	for _, n := range []string{"rf/ready_text_00", "rf/ready_text_01", "rf/ready_text_02", "rf/ready_text_03", "rf/ready_text_all_00", "rf/ready_text_all_01"} {
		demoV346AssetExists(t, n)
	}
}

func TestDemoV353ReadyDraw(t *testing.T) {
	a := newFixTestApp(t)
	a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 150}}
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 2, Time: 2000, Kind: chart.KindNote},
		{ID: "n2", Side: chart.SideRed, Lane: 4, Time: 3200, Kind: chart.KindNote},
	}
	d := a.buildDemo()
	a.demo = d
	// 覆盖 READY 全程各阶段：入场缩放（tick 12..35）、揭开（tick 22..44）、合成整行（tick 44..96）、
	// 扫光（37..91）、退场（96..110），以及窗口外
	for _, now := range []float64{0, 100, 200, 400, 600, 800, 1000, 1200, 1340, 1350, 1400, 2000} {
		d.now = now
		a.Render()
	}
	// 经典皮肤不画 READY 也不崩
	a.setDemoSkin(demoSkinClassic)
	for _, now := range []float64{0, 500, 1000} {
		d.now = now
		a.Render()
	}
}
