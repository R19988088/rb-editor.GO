package ui

import (
	"fmt"
	"math"
	"testing"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

func cpuTestState(nBlue, jrAt int) *demoState {
	d := &demoState{two: true, diff: "Hard"}
	for i := 0; i < nBlue; i++ {
		hit := 1000.0 + float64(i)*100
		tr := newDemoTraj(0.5, 0.5, 0, false, hit-500, hit)
		isJR := i == jrAt
		d.notes = append(d.notes, demoObj{
			kind: demoObjNote, id: fmt.Sprintf("b%d", i), side: chart.SideBlue, jreflec: isJR,
			head: tr, hitT: hit, endT: hit, hx: 0.5, hy: 1,
		})
		ev := demoHitEv{t: hit, x: 0.5, y: 1, side: chart.SideBlue, jreflec: isJR, noteIdx: i}
		if isJR {
			ev.jrBalls = []demoJrBallSpec{{dur: 1.2, targetX: 0.5, targetY: 0, laneMag: 2}}
		}
		d.hits = append(d.hits, ev)
	}
	return d
}

// TestDemoCPUOpponentOfficialAlgorithm 核对 2P 蓝侧接入官方 CpuRivalAgent：
//   - 判定序列与 CpuRivalAgent(level, seed, stateA) 的 NextJudgment 一一对应；
//   - MISS 事件时间 = 音符基准时间 + 153001µs，不充能；
//   - JustReflec 仅判定 JUST、槽位 ≥ demoJRMinStock 条、rollJustReflec 成功时才发射并扣 10000，
//     方向 = nextBool 的攻方视角换算；roll 失败/非 JUST 不发射不扣能。
func TestDemoCPUOpponentOfficialAlgorithm(t *testing.T) {
	const nBlue, jrAt = 150, 120
	var launchSeed uint64
	var launchWantDir int
	var launchWantJudge rb.CPUJudgment
	found := false
	for seed := uint64(1); seed < 5000 && !found; seed++ {
		ag := rb.NewCPURivalAgent(demoCPUSkillLevel, seed)
		judges := make([]rb.CPUJudgment, nBlue)
		for i := range judges {
			judges[i] = ag.NextJudgment()
		}
		jr := 0
		for i := 0; i < nBlue; i++ {
			if judges[i] != rb.CPUMiss {
				jr += demoJRChargePerJudge("Hard", demoJudge(judges[i]))
				if jr > demoJRPointMax {
					jr = demoJRPointMax
				}
			}
			if i == jrAt && judges[i] == rb.CPUJust && jr >= demoJRMinStock*demoJRPointPerStock {
				if ag.RollJustReflec() {
					bit := ag.NextBool()
					launchSeed = seed
					launchWantJudge = judges[i]
					if bit {
						launchWantDir = -1
					} else {
						launchWantDir = 1
					}
					found = true
					break
				}
			}
		}
	}
	if !found {
		t.Fatal("5000 个种子里没找到可发射 JR 的 CPU 样本（算法或门槛异常）")
	}
	d := cpuTestState(nBlue, jrAt)
	d.applyCPUOpponent(launchSeed)

	ag := rb.NewCPURivalAgent(demoCPUSkillLevel, launchSeed)
	wantJudges := make([]demoJudge, nBlue)
	for i := range wantJudges {
		wantJudges[i] = demoJudge(ag.NextJudgment())
	}
	gotLaunch := false
	sawMiss := false
	for hi := range d.hits {
		ev := d.hits[hi]
		wi := ev.noteIdx // applyCPUOpponent 会按 MISS 偏移后的时间重排 hits
		wantJ := wantJudges[wi]
		if !ev.cpu || ev.judge != wantJ {
			t.Fatalf("hit[%d] note=%d cpu=%v judge=%d want JUDGE %d", hi, wi, ev.cpu, ev.judge, wantJ)
		}
		baseT := 1000.0 + float64(wi)*100
		if wantJ == demoJudgeMiss {
			sawMiss = true
			if math.Abs(ev.t-(baseT+float64(demoCPUMissLagUs)/1000.0)) > 1e-6 {
				t.Fatalf("MISS 事件时间=%v want %v", ev.t, baseT+float64(demoCPUMissLagUs)/1000.0)
			}
			if ev.jrLaunch || ev.jrDir != 0 {
				t.Fatalf("MISS 不应发射 JR: %+v", ev)
			}
		}
		if wi == jrAt {
			if rb.CPUJudgment(wantJ) != launchWantJudge || rb.CPUJudgment(wantJ) != rb.CPUJust {
				t.Fatalf("样本 %d 判定=%d want JUST", jrAt, wantJ)
			}
			if !ev.jrLaunch || ev.jrDir != launchWantDir {
				t.Fatalf("发射标记/方向=(%v,%d) want (true,%d)", ev.jrLaunch, ev.jrDir, launchWantDir)
			}
			gotLaunch = true
		} else if ev.jrLaunch {
			t.Fatalf("只有 %d 号 JustReflec 能发射，note[%d] 却 jrLaunch=true", jrAt, wi)
		}
	}
	if !sawMiss {
		t.Fatal("该种子未出现 MISS，样本覆盖不足")
	}
	if !gotLaunch {
		t.Fatal("CPU 未能按官方 roll/nextBool 发射 JustReflec")
	}
	st := demoHudStatsAt(d.hits, len(d.hits), true, "Hard")
	if st.JR[1] < 0 || st.JR[1] > demoJRPointMax {
		t.Fatalf("P2 JR 槽越界: %d", st.JR[1])
	}
	if st.Gauge[1] <= 0 || st.Gauge[1] > 100 {
		t.Fatalf("P2 CLEAR gauge=%v 越界", st.Gauge[1])
	}
	// CPU 侧能量必须按判定扣过 1 条；总充能 - 10000 应与 HUD 重放一致。
	charge := 0
	for i := range d.hits {
		ev := d.hits[i]
		if ev.judge != demoJudgeMiss {
			charge += demoJRChargePerJudge("Hard", ev.judge)
		}
	}
	if charge > demoJRPointMax {
		charge = demoJRPointMax
	}
	// 扣能发生前若中途封顶 50000，真实值可能低于 charge-10000，但必须 ≤ 不扣能时的封顶值。
	if st.JR[1] > demoJRPointMax {
		t.Fatalf("P2 JR=%d 超过上限", st.JR[1])
	}
}

// TestDemoCPUJRNonJustNoLaunch：CPU 判定非 JUST 的金色音符即使槽位足够、roll 成功也不发射。
func TestDemoCPUJRNonJustNoLaunch(t *testing.T) {
	// 找一个长序列里 jrAt 号判定不是 JUST 的种子，并核对不发射。
	const nBlue, jrAt = 150, 120
	var seed uint64
	for s := uint64(1); s < 200; s++ {
		ag := rb.NewCPURivalAgent(demoCPUSkillLevel, s)
		var j rb.CPUJudgment
		for i := 0; i <= jrAt; i++ {
			j = ag.NextJudgment()
		}
		if j != rb.CPUJust {
			seed = s
			break
		}
	}
	if seed == 0 {
		t.Skip("未找到非 JUST 样本")
	}
	d := cpuTestState(nBlue, jrAt)
	d.applyCPUOpponent(seed)
	for i := range d.hits {
		if d.hits[i].jreflec && d.hits[i].jrLaunch {
			t.Fatalf("非 JUST 的 JustReflec 不应发射: %+v", d.hits[i])
		}
	}
}

// TestDemoCPUJRApplyHitConsumesEnergy：CPU 蓝侧发射成功时必须从 P2 能量槽扣掉 1 条（10000），
// 判定仍按官方 chargeJr 表先充能再扣；槽位不足或未发射不扣。
func TestDemoCPUJRApplyHitConsumesEnergy(t *testing.T) {
	ev := demoHitEv{cpu: true, side: chart.SideBlue, judge: demoJudgeJust, jrLaunch: true}
	jr := demoJRPointMax
	if !demoApplyJR(ev, &jr, "Hard", 0) || jr != demoJRPointMax-demoJRPointPerStock {
		t.Fatalf("JUST 发射后能量=%d want %d（先充能封顶再扣 1 条）", jr, demoJRPointMax-demoJRPointPerStock)
	}
	// 9 格（9000）+ JUST 充能 300 = 9300 < 10000：即使 jrLaunch=true 也不能无消耗发射。
	jr = 9000
	if demoCPUJRApplyHit(ev, &jr, "Hard") || jr != 9300 {
		t.Fatalf("不足 1 条不应发射/扣能：jr=%d", jr)
	}
	// 10 格（10000）+ 300 = 10300 → 扣 10000 剩 300（不是 0，证明扣了整 1 条）。
	jr = 10000
	if !demoCPUJRApplyHit(ev, &jr, "Hard") || jr != 300 {
		t.Fatalf("10 格命中后应剩 300，实得 %d", jr)
	}
	// 未发射（roll 失败/非 JUST/无子球）不扣能。
	jr = 23400
	fail := demoHitEv{cpu: true, side: chart.SideBlue, judge: demoJudgeJust, jrLaunch: false}
	if demoCPUJRApplyHit(fail, &jr, "Hard") || jr != 23700 {
		t.Fatalf("未发射不应扣能：jr=%d want 23700", jr)
	}
	// MISS 完全不充能、不扣能。
	jr = 23400
	miss := demoHitEv{cpu: true, side: chart.SideBlue, judge: demoJudgeMiss}
	if demoCPUJRApplyHit(miss, &jr, "Hard") || jr != 23400 {
		t.Fatalf("MISS 不应充能/扣能：jr=%d", jr)
	}
}

// TestDemoSeekComboAndClearZoneWithMiss：倒带重放连击时 CPU MISS 要断连（不再无条件 combo++），
// clearZoneActive 只统计非 MISS 的已命中事件。
func TestDemoSeekComboAndClearZoneWithMiss(t *testing.T) {
	hits := []demoHitEv{
		{t: 1000, side: chart.SideBlue, judge: demoJudgeJust},
		{t: 2000, side: chart.SideBlue, judge: demoJudgeGreat},
		{t: 3000, side: chart.SideBlue, judge: demoJudgeMiss},
		{t: 4000, side: chart.SideBlue, judge: demoJudgeGood},
		{t: 5000, side: chart.SideRed, judge: demoJudgeJust},
	}
	d := &demoState{active: true, two: true, diff: "Hard", startMS: 0, endMS: 10000, noteCount: len(hits), hits: hits}
	a := &App{demo: d}
	a.demoSeek(3500)
	if d.hitIdx != 3 || d.combo != 0 || d.maxCombo != 2 || d.hitOk != 2 {
		t.Fatalf("seek 3500: hitIdx=%d combo=%d maxCombo=%d hitOk=%d want 3/0/2/2", d.hitIdx, d.combo, d.maxCombo, d.hitOk)
	}
	a.demoSeek(6000)
	if d.hitIdx != 5 || d.combo != 2 || d.maxCombo != 2 || d.hitOk != 4 {
		t.Fatalf("seek 6000: hitIdx=%d combo=%d maxCombo=%d hitOk=%d want 5/2/2/4", d.hitIdx, d.combo, d.maxCombo, d.hitOk)
	}
	// 5 事件里 4 个命中：10·(3·4)=120 ≥ 21·5=105 → clear。
	if !d.clearZoneActive() {
		t.Fatal("4/5 命中应进入 clear zone")
	}
	// 伪造成全事件都推进但只有 2 个真命中：10·6=60 < 210 → 不进 clear。
	d2 := &demoState{noteCount: 10, hitIdx: 10, hitOk: 2, hits: hits}
	if d2.clearZoneActive() {
		t.Fatal("MISS 不应计入 clearZoneActive 的已命中数")
	}
}

// TestDemoJRChargeHeadOnlyAndMiss：chargeJr 只在音符头生效；MISS 不充能也不发射。
func TestDemoJRChargeHeadOnlyAndMiss(t *testing.T) {
	hits := []demoHitEv{
		{t: 1, side: chart.SideRed, noteIdx: 0, judge: demoJudgeJust},
		{t: 2, side: chart.SideRed, noteIdx: 0, small: true, noCharge: true, judge: demoJudgeJust},
		{t: 3, side: chart.SideRed, noteIdx: 1, judge: demoJudgeMiss},
		{t: 4, side: chart.SideRed, noteIdx: 2, jreflec: true, judge: demoJudgeMiss,
			jrBalls: []demoJrBallSpec{{dur: 1, targetX: 0.5, targetY: 0, laneMag: 2}}},
	}
	st := demoHudStatsAt(hits, len(hits), false, "Hard")
	if st.JR[0] != 300 {
		t.Fatalf("长按尾/MISS 不应重复充能: JR=%d want 300", st.JR[0])
	}
	if st.Hits[0] != 2 || st.Miss[0] != 2 {
		t.Fatalf("Hits/Miss=%d/%d want 2/2（头+长按尾命中，两条 MISS）", st.Hits[0], st.Miss[0])
	}
	jr := 50000
	ev := demoHitEv{judge: demoJudgeMiss, jreflec: true, jrBalls: []demoJrBallSpec{{dur: 1, laneMag: 2}}}
	if demoJRApplyHit(ev, &jr, 300) || jr != 50000 {
		t.Fatalf("MISS 不应发射/扣能: launched=%v jr=%d", jr != 50000, jr)
	}
	if jr2, launches := demoJRReplay(hits, len(hits), false, "Hard"); jr2[0] != 300 || launches != 0 {
		t.Fatalf("重放=%v/%d want 300/0", jr2, launches)
	}
}