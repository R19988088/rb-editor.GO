package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

func TestDemoJRChargePerJust(t *testing.T) {
	if v := demoJRChargePerJust("Basic"); v != 500 {
		t.Fatalf("Basic rate=%d", v)
	}
	if v := demoJRChargePerJust("Medium"); v != 400 {
		t.Fatalf("Medium rate=%d", v)
	}
	if v := demoJRChargePerJust("Hard"); v != 300 {
		t.Fatalf("Hard rate=%d", v)
	}
}

func TestDemoHudStatsSingleScoreAndFullComboBonus(t *testing.T) {
	hits := []demoHitEv{
		{t: 100, side: chart.SideRed},
		{t: 200, side: chart.SideBlue}, // 单人时蓝侧也归 P1
		{t: 300, side: chart.SideRed, jreflec: true},
	}
	st0 := demoHudStatsAt(hits, 0, false, "Hard")
	if st0.Score[0] != 0 || st0.Total[0] != 3 {
		t.Fatalf("hit0 stats=%+v", st0)
	}
	// 前两击：6 分，未全连不加成；JR=300+300
	st2 := demoHudStatsAt(hits, 2, false, "Hard")
	if st2.Score[0] != 6 || st2.Hits[0] != 2 || st2.JR[0] != 600 {
		t.Fatalf("hit2 stats=%+v", st2)
	}
	if st2.JRStock[0] != 0 || math.Abs(st2.JRPercent[0]-1.2) > 1e-9 {
		t.Fatalf("hit2 jr percent/stock=%v/%d", st2.JRPercent[0], st2.JRStock[0])
	}
	// 全部命中：9 + 全连 50 = 59；JR=900
	st3 := demoHudStatsAt(hits, 3, false, "Hard")
	if st3.Score[0] != 59 || st3.Hits[0] != 3 || st3.JR[0] != 900 {
		t.Fatalf("hit3 stats=%+v", st3)
	}
	if st3.Total[1] != 0 || st3.Score[1] != 0 {
		t.Fatalf("单人不该有 P2 数据: %+v", st3)
	}
}

func TestDemoHudStatsTwoPlayerSplitAndBonus(t *testing.T) {
	hits := []demoHitEv{
		{t: 100, side: chart.SideRed},
		{t: 200, side: chart.SideBlue},
		{t: 300, side: chart.SideRed},
		{t: 400, side: chart.SideBlue},
	}
	// P1 红侧先打完（第 3 击）拿全连 +50；P2 蓝侧在第 4 击拿 +50。
	st3 := demoHudStatsAt(hits, 3, true, "Basic")
	if st3.Score[0] != 6+50 || st3.Score[1] != 3 {
		t.Fatalf("hit3 twoP score=%v/%v", st3.Score[0], st3.Score[1])
	}
	st4 := demoHudStatsAt(hits, 4, true, "Basic")
	if st4.Score[0] != 56 || st4.Score[1] != 6+50 {
		t.Fatalf("hit4 twoP score=%v/%v", st4.Score[0], st4.Score[1])
	}
	// Basic 每击 500：双方各 2 击 = 1000 -> 2%
	if st4.JR[0] != 1000 || st4.JR[1] != 1000 {
		t.Fatalf("JR=%v/%v", st4.JR[0], st4.JR[1])
	}
	if st4.Hits[0] != 2 || st4.Total[0] != 2 || st4.Hits[1] != 2 || st4.Total[1] != 2 {
		t.Fatalf("hits/total=%+v", st4)
	}
}

// TestDemoHudStatsJRGaugeConsumeAndMax：v3.22 用户口径「能量槽大于 1（≥2 条）才能发射，一次消耗 1 条」，
// 触发后至少剩 1 条（HUD 不会显示 0 格）。
// Basic 500/击：前 40 击 = 20000（2 条）；第 41 击为带反弹子球的 JustReflec：
// 先充 500 → 20500，满足 >1 条发射扣 10000 => 10500（1 条）。
func TestDemoHudStatsJRGaugeConsumeAndMax(t *testing.T) {
	hits := make([]demoHitEv, 0, 45)
	for i := 0; i < 45; i++ {
		h := demoHitEv{t: float64(i), side: chart.SideRed, jreflec: i == 40}
		if i == 40 {
			h.jrBalls = []demoJrBallSpec{{dur: 2.4, targetX: 0.5}}
		}
		hits = append(hits, h)
	}
	st := demoHudStatsAt(hits, 41, false, "Basic")
	if st.JR[0] != 10500 || st.JRStock[0] != 1 {
		t.Fatalf("consume JR=%d stock=%d want 10500/1", st.JR[0], st.JRStock[0])
	}
	// 只重放到第 41 击：41*3 分，还没打完不加全连；重放全部 45 击才 +50。
	if st.Score[0] != 41*3 {
		t.Fatalf("score=%d", st.Score[0])
	}
	stAll := demoHudStatsAt(hits, len(hits), false, "Basic")
	if stAll.Score[0] != 45*3+50 {
		t.Fatalf("all-hit score=%d", stAll.Score[0])
	}
	if stAll.JR[0] != 12500 {
		t.Fatalf("all-hit JR=%d", stAll.JR[0])
	}
	// Hard 达到 50000 上限需要 167 击；用 200 击验证夹紧与 MAX 槽。
	hard := make([]demoHitEv, 200)
	for i := range hard {
		hard[i] = demoHitEv{t: float64(i), side: chart.SideRed}
	}
	stMax := demoHudStatsAt(hard, len(hard), false, "Hard")
	if stMax.JR[0] != demoJRPointMax || stMax.JRStock[0] != 5 ||
		math.Abs(stMax.JRPercent[0]-100) > 1e-9 {
		t.Fatalf("max JR=%d stock=%d pct=%v", stMax.JR[0], stMax.JRStock[0], stMax.JRPercent[0])
	}
}
