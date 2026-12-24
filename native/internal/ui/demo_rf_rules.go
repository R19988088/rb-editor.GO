package ui

import (
	"math"

	"rbeditor/internal/chart"
)

// v3.50：悠久（6 代 REFLEC BEAT 悠久のリフレシア）原版计分 / 量表 / HARD HP 规则。
//
// 依据 RecollectBeat 对 6 代官方的反推（crates/rbsim/src/score.rs、sim.rs、sim/judgement.rs）：
//   - 分数：JUST +6 / GREAT +4 / GOOD +2 / KEEP +1 / MISS +0（上限 9999）；
//     JustReflec 发射成功 +10（消耗 100 充能）；全判完成时加连击奖励
//     min(50, maxCombo × 50 / units)（units = 该侧判定事件总数，含长按尾与 switch 段）。
//   - 达成率 = (6·JUST + 4·GREAT + 2·GOOD + KEEP) / (6 × units)；HUD 显示 floor(达成率×1000) 的十分位。
//   - CLEAR GAUGE（普通量表）：难度阈值 Basic 55% / Medium 65% / 其它 75% 映射到 70% 槽长，
//     其余达成率线性映射到后 30%：below = min(率,阈值)×7000/阈值；above = max(率−阈值,0)×3000/(100−阈值)。
//     槽长 0..10000（= 420px 进度条，0..100%）。
//   - JustReflec 充能槽（gauge 0..500，5 段 × 100）：按该侧 base 物件数分档
//     tier0 ≤200：[JUST,GREAT,GOOD,KEEP,MISS] = [5,3,1,0,5]
//     tier1 ≤400：[4,2,1,0,4]；tier2 >400：[3,2,1,0,3]；
//     MISS 若属于长按/滑条体（本编辑器 h.small）或长按尾（h.keep）不扣；
//     充能 ≥100 即可发射（官方 gauge ≥ 100），发射扣 100 并 +10 分。
//   - HARD 模式 HP：初始 130.0（满 1300 单位，JUST +1 / GOOD −2 / MISS −5 / GREAT·KEEP 0，
//     上限 130 封顶）；显示值四舍五入到整数；≤30% 为 DANGER，≤1/3 数字转红。

const (
	demoRFLifeMax  = 1300 // 130.0
	demoRFGaugeMax = 500  // 5 × 100
	demoRFScoreCap = 9999
)

// demoRFGaugeTable 是 6 代官方充能增量表（按 tier）：[JUST, GREAT, GOOD, KEEP, MISS]。
var demoRFGaugeTable = [3][5]int{
	{5, 3, 1, 0, 5},
	{4, 2, 1, 0, 4},
	{3, 2, 1, 0, 3},
}

// demoRFFracGrade 把判定事件归一到 5 档（0=JUST 1=GREAT 2=GOOD 3=KEEP 4=MISS）。
func demoRFFracGrade(h demoHitEv) int {
	if h.judge == demoJudgeMiss {
		return 4
	}
	if h.keep && h.judge == demoJudgeJust {
		return 3
	}
	switch h.judge {
	case demoJudgeGreat:
		return 1
	case demoJudgeGood:
		return 2
	default:
		return 0
	}
}

// demoRFLife 是 6 代 HARD 模式 HP（单位 0.1 点）。
type demoRFLife struct {
	Current int
	Max     int
}

func demoRFLifeFull() demoRFLife { return demoRFLife{Current: demoRFLifeMax, Max: demoRFLifeMax} }

// Apply 按 6 代官方规则结算一次判定（KEEP 用 grade=3 表示）。
func (l *demoRFLife) Apply(grade int) {
	delta := 0
	switch grade {
	case 0:
		delta = 10 // JUST +1.0
	case 2:
		delta = -20 // GOOD −2.0
	case 4:
		delta = -50 // MISS −5.0
	}
	if l.Max <= 0 {
		l.Max = demoRFLifeMax
	}
	l.Current += delta
	if l.Current < 0 {
		l.Current = 0
	}
	if l.Current > l.Max {
		l.Current = l.Max
	}
}

// Display 是整数显示值（四舍五入）。
func (l demoRFLife) Display() int { return (l.Current + 5) / 10 }

// Fraction 是血条比例 0..1（满条 240px）。
func (l demoRFLife) Fraction() float32 {
	if l.Max <= 0 {
		return 0
	}
	return float32(l.Current) / float32(l.Max)
}

// Danger 是 DANGER 判定：life ≤ 30%。
func (l demoRFLife) Danger() bool { return l.Current*10 <= l.Max*3 }

// Low 是数字转红阈值：life ≤ 1/3。
func (l demoRFLife) Low() bool { return l.Current*3 <= l.Max }

// demoRFGaugeTier 按该侧 base 物件数返回充能档位（≤200 / ≤400 / >400）。
func demoRFGaugeTier(base int) int {
	if base <= 200 {
		return 0
	}
	if base <= 400 {
		return 1
	}
	return 2
}

// demoRFBaseObjects 统计演示谱面每侧的 base 物件数（6 代 gauge tier / reflec_limit 口径）：
// 每个源音符 1 个 + Switch 的每个路径检查点 1 个（对应官方 sopoints）。
func demoRFBaseObjects(d *demoState) [2]int {
	var base [2]int
	if d == nil {
		return base
	}
	for i := range d.notes {
		o := &d.notes[i]
		if o.sim {
			continue
		}
		k := 0
		if d.two && o.side == chart.SideBlue {
			k = 1
		}
		base[k]++
		if o.kind == demoObjSwitch && len(o.nodes) > 1 {
			base[k] += len(o.nodes) - 1
		}
	}
	return base
}

// demoRFStats 是 6 代官方 HUD 所需的全部统计量（分侧）。
type demoRFStats struct {
	Score      [2]int     // 0..9999（含 JR +10 与结尾连击奖励）
	Combo      [2]int     // 当前连击
	MaxCombo   [2]int     // 最大连击
	Judges     [2][5]int  // JUST, GREAT, GOOD, KEEP, MISS
	Total      [2]int     // units（判定事件总数）
	Judged     [2]int     // 已结算事件数
	Base       [2]int     // base 物件数
	Tier       [2]int     // 充能档位 0..2
	Achieve    [2]float64 // 0..1
	RateTenths [2]int     // floor(达成率×1000)
	ClearBP    [2]int     // CLEAR GAUGE 0..10000
	Charge     [2]int     // JustReflec 充能 0..500
	Life       [2]demoRFLife
	Launches   [2]int
}

// demoRFClearBasis 是 6 代普攻 CLEAR GAUGE 曲线：难度阈值 → 70% 槽长，其余 → 后 30%。
func demoRFClearBasis(achieve float64, diff string) int {
	if achieve <= 0 {
		return 0
	}
	// 官方为 32 位浮点（x87 single）运算：按 float32 逐步计算以对齐整数边界（489/997 → 5282）。
	threshold := float32(75.0)
	switch diff {
	case "Basic":
		threshold = 55.0
	case "Medium":
		threshold = 65.0
	}
	rate := float32(achieve) * 100.0
	below := rate
	if below > threshold {
		below = threshold
	}
	below = below * 7000.0 / threshold
	above := rate - threshold
	if above < 0 {
		above = 0
	}
	above = above * 3000.0 / (100.0 - threshold)
	bp := int(below + above)
	if bp < 0 {
		bp = 0
	} else if bp > 10000 {
		bp = 10000
	}
	return bp
}

// demoRFStatsAt 重放前 hitIdx 条判定事件，按 6 代官方规则计算双方 HUD 统计。
func demoRFStatsAt(hits []demoHitEv, hitIdx int, two bool, diff string, base [2]int) demoRFStats {
	var st demoRFStats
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
	for k := 0; k < 2; k++ {
		st.Life[k] = demoRFLifeFull()
		st.Base[k] = base[k]
		st.Tier[k] = demoRFGaugeTier(base[k])
	}
	for i := 0; i < hitIdx; i++ {
		h := hits[i]
		k := sideOf(h)
		st.Judged[k]++
		g := demoRFFracGrade(h)
		st.Judges[k][g]++
		st.Life[k].Apply(g)
		if g == 4 {
			st.Combo[k] = 0
			// MISS 不充能；长按/滑条体（small）、长按尾（keep）与不充能节点（noCharge）也不扣充能
			if !h.noCharge && !h.small && !h.keep {
				st.Charge[k] -= demoRFGaugeTable[st.Tier[k]][4]
				if st.Charge[k] < 0 {
					st.Charge[k] = 0
				}
			}
			continue
		}
		st.Combo[k]++
		if st.Combo[k] > st.MaxCombo[k] {
			st.MaxCombo[k] = st.Combo[k]
		}
		switch g {
		case 0:
			st.Score[k] += 6
		case 1:
			st.Score[k] += 4
		case 2:
			st.Score[k] += 2
		case 3:
			st.Score[k] += 1
		}
		if st.Score[k] > demoRFScoreCap {
			st.Score[k] = demoRFScoreCap
		}
		if !h.noCharge {
			st.Charge[k] += demoRFGaugeTable[st.Tier[k]][g]
			if st.Charge[k] > demoRFGaugeMax {
				st.Charge[k] = demoRFGaugeMax
			}
		}
		// JustReflec：充能 ≥100 即发射，扣 100 并 +10 分（自动演奏：有合格反弹子球即发射；
		// CPU 对手按已算好的 jrLaunch 时间线发射）。只在音符头（!noCharge）可发射。
		launch := false
		if !h.noCharge {
			if h.cpu {
				launch = h.jrLaunch && st.Charge[k] >= 100
			} else {
				launch = h.jreflec && len(h.jrBalls) > 0 && st.Charge[k] >= 100
			}
		}
		if launch {
			st.Charge[k] -= 100
			st.Launches[k]++
			st.Score[k] += 10
			if st.Score[k] > demoRFScoreCap {
				st.Score[k] = demoRFScoreCap
			}
		}
	}
	for k := 0; k < 2; k++ {
		if st.Total[k] > 0 && st.Judged[k] == st.Total[k] {
			bonus := st.MaxCombo[k] * 50 / st.Total[k]
			if bonus > 50 {
				bonus = 50
			}
			st.Score[k] += bonus
			if st.Score[k] > demoRFScoreCap {
				st.Score[k] = demoRFScoreCap
			}
		}
		if st.Total[k] > 0 {
			j := st.Judges[k]
			weighted := 6*j[0] + 4*j[1] + 2*j[2] + j[3]
			st.Achieve[k] = float64(weighted) / float64(6*st.Total[k])
			st.RateTenths[k] = int(st.Achieve[k] * 1000.0)
			if st.RateTenths[k] > 1000 {
				st.RateTenths[k] = 1000
			}
			st.ClearBP[k] = demoRFClearBasis(st.Achieve[k], diff)
		}
	}
	return st
}

// demoRFBeatPulseAt 是 6 代官方的节拍脉冲：beat_pulse = 1 − frac(beat)（拍点 1 → 拍尾 0），
// 音乐时间 ≤0（入场前）恒为 1。与 5 代 .so 的 0.3 + 0.7·(1−frac) 不同。
func demoRFBeatPulseAt(bpms []chart.BpmEvent, nowMS float64) float64 {
	if nowMS <= 0 {
		return 1
	}
	bpm := 150.0
	beat := 0.0
	t0 := 0.0
	for _, e := range bpms {
		if !(e.Bpm > 0) || math.IsNaN(e.Time) || math.IsNaN(e.Bpm) || e.Time < t0 {
			continue
		}
		if e.Time > nowMS {
			break
		}
		beat += (e.Time - t0) * bpm / 60000.0
		t0 = e.Time
		bpm = e.Bpm
	}
	beat += (nowMS - t0) * bpm / 60000.0
	frac := beat - math.Floor(beat)
	return 1 - frac
}

// demoRFGlowPercent 复刻 6 代判定线发光强度（judge_line_glow_percent，30..100）：
// 用「下一帧」的节拍包络预测：envelope = 1 − frac(beats + 一帧拍步进)，
// scaled = trunc(envelope × −70)，30 − scaled = 30 + trunc(envelope×70)。
func demoRFGlowPercent(bpms []chart.BpmEvent, nowMS float64) float64 {
	if nowMS <= 0 {
		return 0.5
	}
	p0 := demoRFBeatPulseAt(bpms, nowMS-1000.0/60.0)
	p1 := demoRFBeatPulseAt(bpms, nowMS)
	env := p1 + (p1 - p0)
	if env < 0 {
		env = 0
	}
	if env > 1 {
		env = 1
	}
	return float64(30+int(env*70)) / 100.0
}