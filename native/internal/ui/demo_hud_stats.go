package ui

import "rbeditor/internal/chart"

// ── 官方 HUD 分数 / JUST REFLEC 槽统计（v3.14，反推自 libandroid_platform.so v1.2.0）──
//
// ScoreState::apply（0x197cd8）：
//   - +0x50 分数：JUST +3（自动演奏全部 JUST），全连（miss≤2）末了加 DAT_0012f9e0[0]=50；
//   - +0x74 JR 点数：chargeJr（0x197e60）按难度 JUST 充能 Basic/Medium/Hard = 500/400/300，
//     上限 50000；JustReflec 自动发射（armJr/launchAutoJr）前要求点数 ≥10000 并消耗 10000；
//   - jrPercent = jrPoints*100/50000，jrStock = jrPoints/10000（≥5 显示 MAX）。
//
// 演示自动演奏没有 MISS，因此按命中事件顺序重放即可得到与 .so 一致的 HUD 数值。
// 双人时 P1（下半场）统计红侧事件、P2（上半场）统计蓝侧事件；单人时所有事件归 P1。

const (
	demoJRPointMax      = 50000
	demoJRPointPerStock = 10000
	demoScorePerJust    = 3
	demoScoreFullCombo  = 50
)

type demoHudStats struct {
	Score     [2]uint64 // [0]=P1（下/红），[1]=P2（上/蓝）
	Hits      [2]int
	Total     [2]int
	JR        [2]int // 当前 JR 点数 0..50000
	JRStock   [2]int
	JRPercent [2]float64
}

// demoJRChargePerJust 返回 chargeJr 对 JUST 判定的充能值：Basic 500 / Medium 400 / Hard 300。
func demoJRChargePerJust(diff string) int {
	switch diff {
	case "Basic":
		return 500
	case "Medium":
		return 400
	default:
		return 300
	}
}

// demoHudStatsAt 从命中事件表（已按时间升序）重放前 hitIdx 个事件，得到双方分数与 JR 槽。
func demoHudStatsAt(hits []demoHitEv, hitIdx int, two bool, diff string) demoHudStats {
	var st demoHudStats
	if hitIdx < 0 {
		hitIdx = 0
	} else if hitIdx > len(hits) {
		hitIdx = len(hits)
	}
	sideOf := func(h demoHitEv) int {
		if two && h.side == chart.SideBlue {
			return 1
		}
		return 0
	}
	for i := range hits {
		st.Total[sideOf(hits[i])]++
	}
	rate := demoJRChargePerJust(diff)
	for i := 0; i < hitIdx; i++ {
		h := hits[i]
		k := sideOf(h)
		st.Hits[k]++
		st.Score[k] += demoScorePerJust
		// armJr 在判定前检查点数 ≥10000；JustReflec 命中后扣除 1 格（10000）。
		if h.jreflec && st.JR[k] >= demoJRPointPerStock {
			st.JR[k] -= demoJRPointPerStock
		}
		st.JR[k] += rate
		if st.JR[k] > demoJRPointMax {
			st.JR[k] = demoJRPointMax
		}
	}
	for k := 0; k < 2; k++ {
		if st.Total[k] > 0 && st.Hits[k] == st.Total[k] {
			st.Score[k] += demoScoreFullCombo
		}
		st.JRStock[k] = st.JR[k] / demoJRPointPerStock
		if st.JRStock[k] > 5 {
			st.JRStock[k] = 5
		}
		st.JRPercent[k] = float64(st.JR[k]) * 100 / demoJRPointMax
	}
	return st
}
