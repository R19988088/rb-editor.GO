package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV326BigBangShakeTrigger 校验官方 swing.rs 口径：只有本地侧 BigBang 命中触发 HUD 晃动，
// 普通音符与 2P 对手（蓝侧）BigBang 不触发；暂停/结束后归零。
func TestDemoV326BigBangShakeTrigger(t *testing.T) {
	a := newFixTestApp(t)
	notes := []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "bb", Side: chart.SideRed, Lane: 0, Time: 2000, Kind: chart.KindBigBang},
		{ID: "bb2", Side: chart.SideBlue, Lane: 6, Time: 3000, Kind: chart.KindBigBang},
	}
	a.State.Notes = notes
	d := a.buildDemo()
	flags := map[string]bool{}
	for _, ev := range d.hits {
		if ev.bigbang {
			flags[d.notes[ev.noteIdx].id] = true
		}
	}
	if flags["bb"] != true || flags["bb2"] != true {
		t.Fatalf("BigBang 事件未标记: %+v", flags)
	}
	if flags["n1"] {
		t.Fatalf("普通音符不应标记 bigbang")
	}

	c := newCanvas(a, a.r)
	a.demo = &demoState{
		active: true, phase: demoPlaying, hasRed: true, hasBlue: true,
		animT: 0, now: 0, hitIdx: 0,
		hits: []demoHitEv{
			{t: 100, x: 0.5, y: 0.9, side: chart.SideRed, noteIdx: -1},
			{t: 200, x: 0.3, y: 1, side: chart.SideRed, gold: true, noteIdx: -1, bigbang: true},
			{t: 300, x: 0.6, y: 1, side: chart.SideBlue, gold: true, noteIdx: -1, bigbang: true},
			{t: 400, x: 0.6, y: 0.9, side: chart.SideRed, noteIdx: -1},
		},
		shakeT: -10, lastHitAnim: -10,
	}
	d = a.demo

	// 普通音符命中：不触发。
	d.now, d.animT = 100, 0.50
	a.demoAdvanceHits()
	if d.shakeT >= 0 {
		t.Fatalf("普通音符不应触发晃动: shakeT=%v", d.shakeT)
	}
	if dx, dxBar := a.demoHudSwingNow(); dx != 0 || dxBar != 0 {
		t.Fatalf("未触发时偏移应为 0: %v,%v", dx, dxBar)
	}

	// 本地（红侧）BigBang 命中：shakeT 记录当前 animT。
	d.now, d.animT = 200, 1.00
	a.demoAdvanceHits()
	if d.shakeT != 1.00 {
		t.Fatalf("本地 BigBang 命中应触发 HUD 晃动: shakeT=%v", d.shakeT)
	}
	// tick 0 为静止（rest=384），tick 1 起开始位移。
	if dx, _ := a.demoHudSwingNow(); dx != 0 {
		t.Fatalf("tick0 应为 0: %v", dx)
	}
	d.animT = 1.00 + 1.0/60.0 + 1e-6
	dx, dxBar := a.demoHudSwingNow()
	if math.Abs(float64(dx)+10.35) > 1e-3 || math.Abs(float64(dxBar)+10.0) > 1e-3 {
		t.Fatalf("tick1 偏移=(%v,%v) want (-10.35,-10)", dx, dxBar)
	}
	// tick4 = -40px（峰值），tick11 = +36px，tick17 = -16px。
	d.animT = 1.00 + 4.0/60.0
	if dx, _ := a.demoHudSwingNow(); math.Abs(float64(dx)+40) > 1e-3 {
		t.Fatalf("tick4 偏移=%v want -40", dx)
	}
	d.animT = 1.00 + 11.0/60.0
	if dx, _ := a.demoHudSwingNow(); math.Abs(float64(dx)-36) > 1e-3 {
		t.Fatalf("tick11 偏移=%v want +36", dx)
	}
	d.animT = 1.00 + 17.0/60.0
	if dx, _ := a.demoHudSwingNow(); math.Abs(float64(dx)+16) > 1e-3 {
		t.Fatalf("tick17 偏移=%v want -16", dx)
	}
	// 暂停：偏移为 0；恢复后同一时刻继续晃。
	d.phase = demoPaused
	if dx, dxBar := a.demoHudSwingNow(); dx != 0 || dxBar != 0 {
		t.Fatalf("暂停时不应晃动: %v,%v", dx, dxBar)
	}
	d.phase = demoPlaying
	// tick >= 32（0.533s 后）归零。
	d.animT = 1.00 + 32.0/60.0 + 1e-6
	if dx, dxBar := a.demoHudSwingNow(); dx != 0 || dxBar != 0 {
		t.Fatalf("32 帧后应归零: %v,%v", dx, dxBar)
	}

	// 2P 蓝侧（对手）BigBang：不重置本地触发时刻。
	d.now, d.animT = 300, 2.00
	a.demoAdvanceHits()
	if d.shakeT != 1.00 {
		t.Fatalf("对手侧 BigBang 不应触发本地 HUD 晃动: shakeT=%v", d.shakeT)
	}
	// 之后普通音符命中也不更新。
	d.now, d.animT = 400, 3.00
	a.demoAdvanceHits()
	if d.shakeT != 1.00 {
		t.Fatalf("普通音符不应重置晃动: shakeT=%v", d.shakeT)
	}
	_ = c
}

// TestDemoV326ShakeOffsetCurve 校验官方 BUILTIN_X / BUILTIN_BAR_X 两条 32 步曲线的关键帧与边界。
func TestDemoV326ShakeOffsetCurve(t *testing.T) {
	if dx := demoHudSwingOffset(-1, false); dx != 0 {
		t.Fatalf("tick<0 应为 0: %v", dx)
	}
	if dx := demoHudSwingOffset(32, false); dx != 0 {
		t.Fatalf("tick=32 应为 0: %v", dx)
	}
	if dx := demoHudSwingOffset(0, false); dx != 0 {
		t.Fatalf("tick0 应为 rest 0: %v", dx)
	}
	cases := []struct {
		tick int
		body float32
		bar  float32
	}{
		{1, -10.35, -10.0},
		{4, -40.0, -40.0},
		{11, 36.0, 36.0},
		{17, -16.0, -16.0},
		{31, -2.45, -2.25},
	}
	for _, tc := range cases {
		if got := demoHudSwingOffset(tc.tick, false); math.Abs(float64(got-tc.body)) > 1e-3 {
			t.Fatalf("tick=%d body=%v want %v", tc.tick, got, tc.body)
		}
		if got := demoHudSwingOffset(tc.tick, true); math.Abs(float64(got-tc.bar)) > 1e-3 {
			t.Fatalf("tick=%d bar=%v want %v", tc.tick, got, tc.bar)
		}
	}
	// 两条曲线应在中段存在官方差量（tick12 起 0.35/0.3/...px，末尾 0.2px），不是同一条。
	if a, b := demoHudSwingOffset(12, false), demoHudSwingOffset(12, true); a-b < 0.3 {
		t.Fatalf("tick12 两条曲线应有差量: body=%v bar=%v", a, b)
	}
	// 幅度约束：最大水平偏移 40px，且只沿水平轴（y 恒为 0，无整屏正弦抖动）。
	maxAbs := float32(0)
	for tick := 0; tick < demoHudSwingFrames; tick++ {
		if v := float32(math.Abs(float64(demoHudSwingOffset(tick, false)))); v > maxAbs {
			maxAbs = v
		}
	}
	if maxAbs != 40 {
		t.Fatalf("峰值幅度=%v want 40", maxAbs)
	}
}

// TestDemoV326ShakeReset 校验重播 / 拖动进度条会清除晃动状态。
func TestDemoV326ShakeReset(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = []chart.MNote{
		{ID: "bb", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindBigBang},
	}
	a.demo = a.buildDemo()
	d := a.demo
	d.active = true
	d.phase = demoPlaying
	d.shakeT = 0.25
	a.restartDemo()
	if d.shakeT >= 0 {
		t.Fatalf("restartDemo 后应清除晃动: %v", d.shakeT)
	}
	d.shakeT = 0.25
	a.demoSeek(500)
	if d.shakeT >= 0 {
		t.Fatalf("demoSeek 后应清除晃动: %v", d.shakeT)
	}
	if nd := a.buildDemo(); nd.shakeT >= 0 {
		t.Fatalf("重新构建演示后应清除晃动: %v", nd.shakeT)
	}
}
