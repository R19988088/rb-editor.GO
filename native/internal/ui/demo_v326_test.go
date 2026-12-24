package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV326BigBangShakeTrigger 校验只有 BigBang 命中会触发震屏，
// 偏移按 animT 衰减，暂停/结束后归零，普通音符不会误触发。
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

	// 手工推进：先命中普通音符，再命中 BigBang，再命中普通音符。
	c := newCanvas(a, a.r)
	a.demo = &demoState{
		active: true, phase: demoPlaying,
		animT: 0, now: 0, hitIdx: 0,
		hits: []demoHitEv{
			{t: 100, x: 0.5, y: 0.9, side: chart.SideRed, noteIdx: -1},
			{t: 200, x: 0.3, y: 1, side: chart.SideRed, gold: true, noteIdx: -1, bigbang: true},
			{t: 300, x: 0.6, y: 0.9, side: chart.SideBlue, noteIdx: -1},
		},
		shakeT: -10, lastHitAnim: -10,
	}
	d = a.demo

	// 普通音符命中：不触发。
	d.now, d.animT = 100, 0.50
	a.demoAdvanceHits()
	if d.shakeT >= 0 {
		t.Fatalf("普通音符不应触发震屏: shakeT=%v", d.shakeT)
	}
	if dx, dy := a.demoBigBangShakeOffsetNow(c); dx != 0 || dy != 0 {
		t.Fatalf("未触发时偏移应为 0: %v,%v", dx, dy)
	}

	// BigBang 命中：shakeT 记录当前 animT。
	d.now, d.animT = 200, 1.00
	a.demoAdvanceHits()
	if d.shakeT != 1.00 {
		t.Fatalf("BigBang 命中应触发震屏: shakeT=%v", d.shakeT)
	}
	amp := demoBigBangShakeAmp(c)
	if amp <= 0 {
		t.Fatalf("震屏幅度应 > 0")
	}
	// 命中后一帧（16ms）偏移应明显非零。
	d.animT = 1.016
	dx, dy := a.demoBigBangShakeOffsetNow(c)
	if dx == 0 && dy == 0 {
		t.Fatalf("命中后 16ms 应有明显偏移（age=%v amp=%v）", d.animT-d.shakeT, amp)
	}
	if math.Hypot(float64(dx), float64(dy)) > float64(amp)*1.2 {
		t.Fatalf("偏移超出峰值约束: dx=%v dy=%v amp=%v", dx, dy, amp)
	}
	// 暂停：偏移为 0；恢复后同一时刻继续震。
	d.phase = demoPaused
	if dx, dy := a.demoBigBangShakeOffsetNow(c); dx != 0 || dy != 0 {
		t.Fatalf("暂停时不应震屏: %v,%v", dx, dy)
	}
	d.phase = demoPlaying
	// 衰减至时长外归零。
	d.animT = 1.00 + demoBigBangShakeLife + 0.001
	if dx, dy := a.demoBigBangShakeOffsetNow(c); dx != 0 || dy != 0 {
		t.Fatalf("震屏结束后应归零: %v,%v", dx, dy)
	}

	// 后续普通音符命中：shakeT 不更新。
	d.now, d.animT = 300, 2.00
	a.demoAdvanceHits()
	if d.shakeT != 1.00 {
		t.Fatalf("普通音符不应重置震屏: shakeT=%v", d.shakeT)
	}
}

// TestDemoV326ShakeOffsetCurve 校验震屏偏移曲线的边界、幅度上限与衰减。
func TestDemoV326ShakeOffsetCurve(t *testing.T) {
	const amp float32 = 20
	if dx, dy := demoBigBangShakeOffset(0, amp); dx != 0 || dy != 0 {
		t.Fatalf("age=0 应从 0 起步: %v,%v", dx, dy)
	}
	if dx, dy := demoBigBangShakeOffset(-0.01, amp); dx != 0 || dy != 0 {
		t.Fatalf("age<0 应为 0: %v,%v", dx, dy)
	}
	if dx, dy := demoBigBangShakeOffset(demoBigBangShakeLife, amp); dx != 0 || dy != 0 {
		t.Fatalf("age=life 应为 0: %v,%v", dx, dy)
	}
	if dx, dy := demoBigBangShakeOffset(0.016, 0); dx != 0 || dy != 0 {
		t.Fatalf("amp=0 应为 0: %v,%v", dx, dy)
	}
	peak := float64(0)
	for age := 0.0; age < demoBigBangShakeLife; age += 0.004 {
		dx, dy := demoBigBangShakeOffset(age, amp)
		if math.Abs(float64(dx)) > float64(amp)+1e-3 || math.Abs(float64(dy)) > float64(amp)*0.79+1e-3 {
			t.Fatalf("age=%v 偏移超出峰值: dx=%v dy=%v", age, dx, dy)
		}
		if m := math.Hypot(float64(dx), float64(dy)); m > peak {
			peak = m
		}
	}
	if peak < float64(amp)*0.5 {
		t.Fatalf("震屏峰值太小，未形成可见抖动: peak=%v amp=%v", peak, amp)
	}
	// 起手阶段幅度应大于尾段（衰减）。
	dx0, dy0 := demoBigBangShakeOffset(0.016, amp)
	dx1, dy1 := demoBigBangShakeOffset(demoBigBangShakeLife*0.85, amp)
	if math.Hypot(float64(dx0), float64(dy0)) <= math.Hypot(float64(dx1), float64(dy1)) {
		t.Fatalf("震屏应随时间衰减: early=(%v,%v) late=(%v,%v)", dx0, dy0, dx1, dy1)
	}
}

// TestDemoV326ShakeReset 校验重播 / 拖动进度条会清除震屏状态。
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
		t.Fatalf("restartDemo 后应清除震屏: %v", d.shakeT)
	}
	d.shakeT = 0.25
	a.demoSeek(500)
	if d.shakeT >= 0 {
		t.Fatalf("demoSeek 后应清除震屏: %v", d.shakeT)
	}
	// 重新构建演示（切换难度走同一 buildDemo）：新状态不带旧震屏。
	if nd := a.buildDemo(); nd.shakeT >= 0 {
		t.Fatalf("重新构建演示后应清除震屏: %v", nd.shakeT)
	}
}
