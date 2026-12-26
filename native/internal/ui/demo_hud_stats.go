package ui

import "rbeditor/internal/chart"

// ── 官方 HUD 分数 / JUST REFLEC 槽统计（v3.14，反推自 libandroid_platform.so v1.2.0）──
//
// ScoreState::apply（0x197cd8）：
//   - +0x50 分数：JUST +3 / GREAT +2 / GOOD +1；MISS 无保护时扣 3（下限 0）并断连；
//     全判定完成且 miss≤2 时加 DAT_0012f9e0[miss] = [50,25,10]；
//   - +0x74 JR 点数：chargeJr（0x197e60）按难度/判定充能
//     Basic [500,300,100] / Medium [400,200,100] / Hard [300,200,100]（JUST/GREAT/GOOD），
//     上限 50000；只在音符头充能（长按尾/slide 后续节点不充能，对应 recordJudgment part!=tail）；
//   - v3.22 按用户口径「能量槽大于 1 才能用，一条对应一次」「0 能量不应该触发加分」：
//     demoJRMinStock=2（本次命中先充能后，能量必须 ≥2 整条 = 20000 才发射；触发即扣 1 条=10000），
//     因此 0 条/1 条都不触发，触发瞬间 HUD 剩余库存至少 1 条，不会再出现「显示 0 格却弹 +10」；
//   - jrPercent = jrPoints*100/50000，jrStock = jrPoints/10000（≥5 显示 MAX）。
//
// v3.23：2P 时 P2（蓝侧）由官方 CpuRivalAgent 生成非全 JUST 判定；CPU 的 JustReflec 只在该音符
// 判定为 JUST、槽位 ≥2 条、rollJustReflec 成功且有反弹子球时发射并扣 10000（见 demo_cpu.go），
// 因此统计重放时 CPU 事件按 ev.jrLaunch 直接扣能，判定充能仍按上表逐判定计算。

const (
	demoJRPointMax      = 50000
	demoJRPointPerStock = 10000
	demoScorePerJust    = 3
	demoScoreFullCombo  = 50
	// v3.22：用户口径「能量槽大于 1 才能用（一次消耗 1）」「0 能量不应该触发加分」。
	// 本次命中先充能，再要求能量 ≥2 条（20000）才发射；发射扣 1 条（10000）。
	// 这样 0 条、1 条都不会触发；触发后至少还剩 1 条（HUD 永远不会在 0 格时弹 JUST REFLEC +10）。
	// 注：.so 原版条件是 ≥1 条（10000）；此处按用户明确要求收紧为 >1 条（CPU 侧同样沿用）。
	demoJRMinStock = 2
)

// demoFullComboBonus 对应 DAT_0012f9e0[miss]：全判完成时按 MISS 数奖励（miss≥3 无奖励）。
var demoFullComboBonus = [3]uint64{50, 25, 10}

type demoHudStats struct {
	Score     [2]uint64 // [0]=P1（下/红），[1]=P2（上/蓝）
	Hits      [2]int    // 非 MISS 的命中次数
	Total     [2]int    // 判定事件总数（含 MISS）
	Miss      [2]int
	Judges    [2][4]int // 判定细分，下标为 demoJudgeJust/Great/Good/Miss
	Keep      [2]int    // v3.49：长按尾 KEEP 判定次数（单独统计，不计入 JUST 行）
	JR        [2]int    // 当前 JR 点数 0..50000
	JRStock   [2]int
	JRPercent [2]float64
	Gauge     [2]float64 // CLEAR GAUGE：100*(3*JUST+2*GREAT+GOOD)/(3*Total)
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

// demoJRApplyHit 复刻自动判定顺序（recordJudgment 前充能 → launchAutoJr）并按 v3.22 用户口径加门槛：
//  1. 先给本次判定充能 chargeJr（仅音符头；长按尾/slide 后续节点 noCharge=true 不重复充能，MISS 不充能），
//     封顶 50000；
//  2. 再对 JustReflec 检查：该音符在 prepareRebounds 里有真实反弹子球（children 非空）
//     且当前能量 ≥2 条（jr ≥ 20000，即能量槽 >1 条；0/1 条都不触发）；
//     满足才发射，并扣 10000（一条对应一次）。触发后剩余能量 ≥1 条，HUD 不会显示 0 格。
//
// 注意本次命中自己的充能先入账再判断（例如 19700 命中 JustReflec +300 → 20000，满 2 条即可发射，
// 扣 10000 后剩 10000 = 1 条）；停在 19500 命中 JustReflec +300=19800（1 条）不发射。
// 没有合格子球的 JustReflec 不扣点数（发射失败直接跳过扣能量）。
func demoJRApplyHit(h demoHitEv, jr *int, rate int) bool {
	if jr == nil || h.judge == demoJudgeMiss {
		return false
	}
	if !h.noCharge {
		*jr += rate
		if *jr > demoJRPointMax {
			*jr = demoJRPointMax
		}
	}
	if h.jreflec && len(h.jrBalls) > 0 && *jr >= demoJRMinStock*demoJRPointPerStock {
		*jr -= demoJRPointPerStock
		return true
	}
	return false
}

// demoCPUJRApplyHit 结算 P2 CPU 事件：判定充能按官方 chargeJr 表（JUST/GREAT/GOOD），
// 是否发射/扣能由构建期按官方 CpuRivalAgent 时间线预计算的 ev.jrLaunch 决定。
func demoCPUJRApplyHit(h demoHitEv, jr *int, diff string) bool {
	if jr == nil || h.judge == demoJudgeMiss {
		return false
	}
	if !h.noCharge {
		*jr += demoJRChargePerJudge(diff, h.judge)
		if *jr > demoJRPointMax {
			*jr = demoJRPointMax
		}
	}
	if h.jrLaunch && *jr >= demoJRPointPerStock {
		*jr -= demoJRPointPerStock
		return true
	}
	return false
}

// demoApplyJR 统一分派自动演奏（P1）与 CPU 对手（P2）的 JR 槽结算。
// 手动游玩时 P1 也会打出 GREAT/GOOD：按官方 chargeJr 表充能，且只有 JUST 的 JustReflec 才发射。
func demoApplyJR(h demoHitEv, jr *int, diff string, rate int) bool {
	if h.cpu {
		return demoCPUJRApplyHit(h, jr, diff)
	}
	if h.judge == demoJudgeJust {
		return demoJRApplyHit(h, jr, rate)
	}
	if jr == nil || h.judge == demoJudgeMiss {
		return false
	}
	if !h.noCharge {
		*jr += demoJRChargePerJudge(diff, h.judge)
		if *jr > demoJRPointMax {
			*jr = demoJRPointMax
		}
	}
	return false
}

// demoJRReplay 重放前 hitIdx 个命中事件，返回两侧能量槽与成功发射次数（供 demoSeek 倒带/快进后
// 重算 jrPts/jrCount/jrBonus）。与 demoHudStatsAt 同口径：先充能再判、发射成功才扣 10000；
// 只有成功发射的 JustReflec 才计入 launches（对应 v3.22：0 能量/无反弹子球不触发 +10 加分）。
func demoJRReplay(hits []demoHitEv, hitIdx int, two bool, diff string) ([2]int, int) {
	var jr [2]int
	launches := 0
	if hitIdx < 0 {
		hitIdx = 0
	} else if hitIdx > len(hits) {
		hitIdx = len(hits)
	}
	rate := demoJRChargePerJust(diff)
	for i := 0; i < hitIdx; i++ {
		h := hits[i]
		k := 0
		if two && h.side == chart.SideBlue {
			k = 1
		}
		if demoApplyJR(h, &jr[k], diff, rate) {
			launches++
		}
	}
	return jr, launches
}

// demoHudStatsAt 从判定事件表（已按时间升序）重放前 hitIdx 个事件，得到双方分数与 JR 槽。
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
	var just, great, good, done [2]int
	for i := 0; i < hitIdx; i++ {
		h := hits[i]
		k := sideOf(h)
		done[k]++
		if h.judge == demoJudgeMiss {
			st.Miss[k]++
			st.Judges[k][demoJudgeMiss]++
			if st.Score[k] >= demoScorePerJust {
				st.Score[k] -= demoScorePerJust
			} else {
				st.Score[k] = 0
			}
			continue
		}
		st.Hits[k]++
		if h.keep && h.judge == demoJudgeJust {
			// v3.49：长按尾 KEEP 走独立计数行（6 代 HUD 判定计数 JUST/GREAT/GOOD/KEEP/MISS）
			st.Keep[k]++
		} else if int(h.judge) >= 0 && int(h.judge) < 4 {
			st.Judges[k][h.judge]++
		}
		switch h.judge {
		case demoJudgeGreat:
			st.Score[k] += 2
			great[k]++
		case demoJudgeGood:
			st.Score[k] += 1
			good[k]++
		default:
			st.Score[k] += demoScorePerJust
			just[k]++
		}
		jr := st.JR[k]
		demoApplyJR(h, &jr, diff, rate)
		st.JR[k] = jr
	}
	for k := 0; k < 2; k++ {
		if st.Total[k] > 0 && done[k] == st.Total[k] && st.Miss[k] <= 2 {
			st.Score[k] += demoFullComboBonus[st.Miss[k]]
		}
		st.JRStock[k] = st.JR[k] / demoJRPointPerStock
		if st.JRStock[k] > 5 {
			st.JRStock[k] = 5
		}
		st.JRPercent[k] = float64(st.JR[k]) * 100 / demoJRPointMax
		if st.Total[k] > 0 {
			weighted := 3*just[k] + 2*great[k] + good[k]
			p := 100 * float64(weighted) / float64(3*st.Total[k])
			if p < 0 {
				p = 0
			} else if p > 100 {
				p = 100
			}
			st.Gauge[k] = p
		}
	}
	return st
}
