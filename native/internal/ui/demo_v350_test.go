package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV350ScoreAndCharge 校验 6 代原版计分（6/4/2/1/0）与 JustReflec 充能档位。
func TestDemoV350ScoreAndCharge(t *testing.T) {
	if demoRFGaugeTier(200) != 0 || demoRFGaugeTier(201) != 1 || demoRFGaugeTier(400) != 1 || demoRFGaugeTier(401) != 2 {
		t.Fatalf("充能档位边界错误: %d %d %d %d", demoRFGaugeTier(200), demoRFGaugeTier(201), demoRFGaugeTier(400), demoRFGaugeTier(401))
	}
	hits := []demoHitEv{
		{side: chart.SideRed, judge: demoJudgeJust},
		{side: chart.SideRed, judge: demoJudgeJust},
		{side: chart.SideRed, judge: demoJudgeGreat},
		{side: chart.SideRed, judge: demoJudgeGood},
		{side: chart.SideRed, judge: demoJudgeJust, keep: true},
	}
	rs := demoRFStatsAt(hits, 4, false, "Hard", [2]int{100, 0})
	// 前 4 条：6+6+4+2 = 18
	if rs.Score[0] != 18 {
		t.Fatalf("Score(4 hits)=%d want 18", rs.Score[0])
	}
	// 充能 tier0：5+5+3+1 = 14
	if rs.Charge[0] != 14 {
		t.Fatalf("Charge(4 hits)=%d want 14", rs.Charge[0])
	}
	if rs.Judges[0] != [5]int{2, 1, 1, 0, 0} {
		t.Fatalf("Judges=%v", rs.Judges[0])
	}
	// 全部 5 条（含 KEEP +1）：score=19，全判完成加连击奖励 min(50, 5*50/5)=50 → 69
	rs = demoRFStatsAt(hits, 5, false, "Hard", [2]int{100, 0})
	if rs.Score[0] != 69 {
		t.Fatalf("Score(全判)=%d want 69", rs.Score[0])
	}
	if rs.Judges[0][3] != 1 {
		t.Fatalf("KEEP=%d want 1", rs.Judges[0][3])
	}
	// 达成率 = (6*2+4*1+2*1+1)/30 = 19/30 → 633
	if rs.RateTenths[0] != 633 {
		t.Fatalf("RateTenths=%d want 633", rs.RateTenths[0])
	}
}

// TestDemoV350JustReflec 校验充能 ≥100 即发射（扣 100、+10 分），长按尾/不充能节点不充能。
func TestDemoV350JustReflec(t *testing.T) {
	var hits []demoHitEv
	for i := 0; i < 20; i++ {
		hits = append(hits, demoHitEv{side: chart.SideRed, judge: demoJudgeJust, noCharge: i > 0 && i%5 == 0})
	}
	hits[19].jreflec = true
	hits[19].jrBalls = []demoJrBallSpec{{}}
	rs := demoRFStatsAt(hits, 20, false, "Hard", [2]int{50, 0})
	// 20 条 JUST，其中 3 条 noCharge（i=5,10,15）不充能 → 17*5=85 <100？20 条中 i=0..19，noCharge 在 5/10/15 → 17 条充能 = 85。
	// 先把 19 号改回有充能再测发射：单独构造。
	for i := range hits {
		hits[i].noCharge = false
	}
	for i := 0; i < 18; i++ {
		hits[i].noCharge = true // 前 18 条不充能，仅末 2 条各 +5 → 10
	}
	rs = demoRFStatsAt(hits, 20, false, "Hard", [2]int{50, 0})
	if rs.Charge[0] != 10 || rs.Launches[0] != 0 {
		t.Fatalf("前 18 条不充能时应只有 10 充能且不发射: charge=%d launches=%d", rs.Charge[0], rs.Launches[0])
	}
	// 20 条全充能 → 100；第 20 条（jreflec）发射 → charge 0, +10 分；全判完成 + 连击奖励 50。
	// score = 20×6 + 10 + 50 = 180
	for i := range hits {
		hits[i].noCharge = false
	}
	rs = demoRFStatsAt(hits, 20, false, "Hard", [2]int{50, 0})
	if rs.Charge[0] != 0 || rs.Launches[0] != 1 {
		t.Fatalf("应发射 1 次且充能归零: charge=%d launches=%d", rs.Charge[0], rs.Launches[0])
	}
	if rs.Score[0] != 180 {
		t.Fatalf("Score=%d want 180（20 JUST×6 + JR 10 + 连击奖励 50）", rs.Score[0])
	}
}

// TestDemoV350ClearBasis 校验 6 代 CLEAR GAUGE 曲线（与 rbsim score.rs 表值一致）。
func TestDemoV350ClearBasis(t *testing.T) {
	cases := []struct {
		just, notes int
		diff        string
		want        int
	}{
		{489, 997, "Medium", 5282},
		{195, 300, "Medium", 7000},
		{209, 300, "Medium", 7400},
		{300, 300, "Hard", 10000},
		{0, 300, "Hard", 0},
	}
	for _, c := range cases {
		hits := make([]demoHitEv, 0, c.notes)
		for i := 0; i < c.notes; i++ {
			g := demoJudgeMiss
			if i < c.just {
				g = demoJudgeJust
			}
			hits = append(hits, demoHitEv{side: chart.SideRed, judge: g})
		}
		rs := demoRFStatsAt(hits, c.notes, false, c.diff, [2]int{300, 0})
		if rs.ClearBP[0] != c.want {
			t.Fatalf("%s %d/%d ClearBP=%d want %d (achieve=%v)", c.diff, c.just, c.notes, rs.ClearBP[0], c.want, rs.Achieve[0])
		}
	}
}

// TestDemoV350HardLife 校验 HARD HP：初始 130、JUST +1（封顶）/GOOD −2/MISS −5、阈值与显示。
func TestDemoV350HardLife(t *testing.T) {
	l := demoRFLifeFull()
	if l.Display() != 130 || !l.FractionEq(1) {
		t.Fatalf("初始 life=%v 显示=%d", l.Fraction(), l.Display())
	}
	l.Apply(0) // JUST：满血保持 130
	if l.Display() != 130 {
		t.Fatalf("满血 JUST 后=%d want 130", l.Display())
	}
	l.Apply(2) // GOOD −2 → 128
	if l.Display() != 128 || l.Low() {
		t.Fatalf("GOOD 后=%d want 128", l.Display())
	}
	l.Apply(4) // MISS −5 → 123
	if l.Display() != 123 {
		t.Fatalf("MISS 后=%d want 123", l.Display())
	}
	if l.Danger() {
		t.Fatalf("123/130 不应 DANGER")
	}
	l.Current = 430 // 43.0 ≤ 1/3 → 红字
	if !l.Low() || l.Danger() {
		t.Fatalf("43.0 应红字不 DANGER: low=%v danger=%v", l.Low(), l.Danger())
	}
	l.Current = 390 // 39.0 ≤ 30% → DANGER
	if !l.Danger() || !l.Low() {
		t.Fatalf("39.0 应 DANGER")
	}
	l.Current = 10
	l.Apply(4)
	if l.Current != 0 {
		t.Fatalf("扣到 0 应下限夹紧: %d", l.Current)
	}
}

// TestDemoV350BeatPulse 校验 6 代节拍脉冲（1−frac）与判定线发光 30..100 区间。
func TestDemoV350BeatPulse(t *testing.T) {
	bpms := []chart.BpmEvent{{Time: 0, Bpm: 120}}
	if p := demoRFBeatPulseAt(bpms, 0); p != 1 {
		t.Fatalf("t=0 pulse=%v want 1", p)
	}
	if p := demoRFBeatPulseAt(bpms, -10); p != 1 {
		t.Fatalf("t<0 pulse=%v want 1", p)
	}
	if p := demoRFBeatPulseAt(bpms, 250); math.Abs(p-0.5) > 1e-9 {
		t.Fatalf("t=250ms@120bpm pulse=%v want 0.5", p)
	}
	if p := demoRFBeatPulseAt(bpms, 500); math.Abs(p-1) > 1e-9 {
		t.Fatalf("t=500ms@120bpm pulse=%v want 1", p)
	}
	for ms := 1; ms < 2000; ms += 37 {
		g := demoRFGlowPercent(bpms, float64(ms))
		if g < 0.30-1e-9 || g > 1.0+1e-9 {
			t.Fatalf("glow(%dms)=%v 超出 0.30..1.00", ms, g)
		}
	}
}

// TestDemoV350BaseObjects 校验 base 物件计数（源音符 + Switch 检查点；sim 不计）。
func TestDemoV350BaseObjects(t *testing.T) {
	d := &demoState{two: false, notes: []demoObj{
		{side: chart.SideRed, kind: demoObjNote},
		{side: chart.SideRed, kind: demoObjLong},
		{side: chart.SideBlue, kind: demoObjSwitch, nodes: []demoNode{{}, {}, {}}}, // 1 + 2 检查点
		{side: chart.SideRed, kind: demoObjNote, sim: true},
	}}
	b := demoRFBaseObjects(d)
	if b[0] != 5 || b[1] != 0 {
		t.Fatalf("单人 base=%v want [5 0]（note 1 + long 1 + switch 1+2 检查点）", b)
	}
	d.two = true
	b = demoRFBaseObjects(d)
	if b[0] != 2 || b[1] != 3 {
		t.Fatalf("双人 base=%v want [2 3]（红侧 2，蓝侧 switch 1+2 检查点）", b)
	}
}

// TestDemoV350Hud6Draw 校验普通与 HARD 官方 HUD 都能用内嵌 6 代素材绘制（含新增 combo_*_white / life_* / hard 面板）。
func TestDemoV350Hud6Draw(t *testing.T) {
	a := newFixTestApp(t)
	if a.r == nil {
		t.Skip("无渲染器")
	}
	for _, n := range []string{
		"rf/combo_big_white", "rf/combo_big_as_white_00", "rf/combo_small_yellow", "rf/combo_small_as_yellow_00",
		"rf/life_as_red_00", "rf/life_as_yellow_00", "rf/life_you_red", "rf/life_you_blue", "rf/life_rival_red", "rf/life_rival_blue",
		"rf/reflesia_life_gauge_line", "rf/reflesia_life_gauge_you", "rf/reflesia_life_gauge_rival",
		"rf/reflesia_gauge_base_you", "rf/cl_gauge_base_rival", "rf/cl_gauge_judge_ar",
		"rf/line_top_eff", "rf/line_top_parts", "rf/line_top_red", "rf/line_top_blue_mark_rival",
	} {
		if !a.r.HasImage(n) {
			t.Fatalf("缺少官方素材: %s", n)
		}
	}
	c := newCanvas(a, a.r)
	mk := func(diff string) *demoState {
		d := &demoState{active: true, phase: demoPlaying, skin: demoSkinReflesia, geoReflesia: true, diff: diff,
			hasRed: true, lanes: demoLanesReflesia, bpms: []chart.BpmEvent{{Time: 0, Bpm: 150}}, hitIdx: 0}
		for i := 0; i < 40; i++ {
			g := demoJudgeJust
			if i%7 == 6 {
				g = demoJudgeGreat
			}
			d.hits = append(d.hits, demoHitEv{t: float64(i) * 200, x: 0.5, y: 1, side: chart.SideRed, judge: g})
		}
		d.hitIdx = 18
		d.now = 3000
		return d
	}
	d := mk("Extra")
	a.demo = d
	L := demoLayoutAtMode(c, false, true)
	L.hard = false
	a.drawDemoRfOfficialHud6(c, L)
	// 2P 普通 HUD
	d2 := mk("Extra")
	d2.two, d2.hasBlue = true, true
	a.demo = d2
	L2 := demoLayoutAtMode(c, true, true)
	L2.hard = false
	a.drawDemoRfOfficialHud6(c, L2)
	// HARD HUD（本地 + 对手）
	a.demo = mk("Hard")
	Lh := demoLayoutAtMode(c, false, true)
	Lh.hard = true
	a.drawDemoRfOfficialHud6(c, Lh)
	a.demo = d2
	a.demo.diff = "Hard"
	Lh2 := demoLayoutAtMode(c, true, true)
	Lh2.hard = true
	a.drawDemoRfOfficialHud6(c, Lh2)
	// 悠久上排目标圈（含 rotation 分支）
	if !a.drawDemoRFRings6(c, L, chart.SideRed, demoTopIdxs(true)) {
		t.Fatalf("drawDemoRFRings6 应成功绘制")
	}
}

// FractionEq 是 life.Fraction()≈v 的测试辅助。
func (l demoRFLife) FractionEq(v float32) bool {
	return math.Abs(float64(l.Fraction()-v)) < 1e-6
}