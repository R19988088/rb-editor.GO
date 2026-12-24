package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
)

// TestDemoJustReflecTrailGeometry 核对 .so buildSceneSnapshot 的 JR 轨迹/光弧参数：
//   - jrAttack(11) 越过判定线后继续飞 79.42/runway（.rodata 0x123ed8）；
//   - posAtExactK 在 k>1 时仍沿折返轨迹延伸；
//   - SplitMix64 拖尾哈希确定且三档变体都能落到。
func TestDemoJustReflecTrailGeometry(t *testing.T) {
	tr := demoTraj{x0: 0.24, x1: 0.24, yEnd: 1.0, c: demoCurve, p: 1 - 2*demoCurve, u0: 0.2, u1: 0.2, start: 0, hit: 1000}
	tr.u0 = (tr.x0 - tr.c) / tr.p
	tr.u1 = tr.u0
	o := &demoObj{kind: demoObjNote, jreflec: true, side: chart.SideRed, head: tr}
	end := demoJrAttackEndMS(o)
	if end <= tr.hit {
		t.Fatalf("jrAttack end=%v 应超过命中时刻 %v", end, tr.hit)
	}
	tailK := tr.kAt(end)
	_, y := tr.posAtExactK(tailK)
	wantY := 1.0 + demoJrTailCourtUnits/demoRunway
	if math.Abs(y-wantY) > 1e-6 {
		t.Fatalf("jrAttack 尾端 y=%v want %v", y, wantY)
	}
	if _, yMid := tr.posAtExactK(0.5); math.Abs(yMid-(demoYStart+(1-demoYStart)*0.5)) > 1e-9 {
		t.Fatalf("posAtExactK(0.5) y=%v", yMid)
	}

	seen := map[uint64]uint32{}
	for step := int64(1); step <= 30; step++ {
		h := demoJrHash(7, step)
		if h2 := demoJrHash(7, step); h != h2 {
			t.Fatalf("哈希不确定 step=%d", step)
		}
		seen[h] = uint32(h % 3)
	}
	if len(seen) == 0 {
		t.Fatal("拖尾哈希为空")
	}
	var v0, v1, v2 bool
	for _, v := range seen {
		switch v {
		case 0:
			v0 = true
		case 1:
			v1 = true
		case 2:
			v2 = true
		}
	}
	if !(v0 && v1 && v2) {
		t.Fatalf("jrSparkle 变体未覆盖 0/1/2: %v/%v/%v", v0, v1, v2)
	}

	// 方向：靠左往左滑、靠右往右滑、正中交替。
	if d := demoJrFlickDir(0.24, 1); d != -1 {
		t.Fatalf("x=0.24 dir=%d want -1", d)
	}
	if d := demoJrFlickDir(0.76, 1); d != 1 {
		t.Fatalf("x=0.76 dir=%d want 1", d)
	}
	if d1, d2 := demoJrFlickDir(0.5, 1), demoJrFlickDir(0.5, 2); d1 == d2 {
		t.Fatalf("正中轨横滑方向未交替: %d/%d", d1, d2)
	}
}

// TestDemoJustReflecSlideAndAttackBall 核对 JustReflec 命中后的横滑与攻击球几何（v3.17）：
//   - 横滑阶段 y 固定在判定线、x 沿单方向滑出并夹在墙内；
//   - 攻击球按 .so launchJrChildren/FoldedFlight：从球网中线 y=0.5 匀速飞到对方判定线 y=0，
//     y 对时间严格线性（半程 y=0.25，无幂次加速）；起点 x = 攻方视角 1−父命中 x（子球属对方半场 180° 翻转）；
//   - 飞行时长取 b.dur（.so 子音符命中时间 − 父命中时间），不再是手写常数；
//   - lane=±2 折返两次撞墙，且始终在 court 内，终点落在 targetX。
func TestDemoJustReflecSlideAndAttackBall(t *testing.T) {
	const dur = 2.742857142857143 // userlike 谱 r4(4457.142857) → b5(7200) 的真实 Δ（秒）
	b := demoJrBallSpec{dur: dur, targetX: 0.5, targetY: 0}
	f := demoJrFx{t0: 0, x: 0.2407, y: 1.0, startX: 1 - 0.2407, side: chart.SideRed, dir: 1, seed: 3, balls: []demoJrBallSpec{b}}
	x0 := demoJrSlideX(f, 0)
	if math.Abs(x0-f.x) > 1e-9 {
		t.Fatalf("横滑起点=%v want %v", x0, f.x)
	}
	xEnd := demoJrSlideX(f, demoJrSlideDur)
	if math.Abs(xEnd-(f.x+demoJrSlideDist)) > 1e-9 {
		t.Fatalf("横滑终点=%v want %v", xEnd, f.x+demoJrSlideDist)
	}
	xMid := demoJrSlideX(f, demoJrSlideDur*0.5)
	if !(xMid > f.x && xMid < xEnd) {
		t.Fatalf("横滑中点=%v 不在 (%v, %v)", xMid, f.x, xEnd)
	}
	// 左滑夹墙：x=0.10 向左滑只能到 demoCurve。
	fl := demoJrFx{x: 0.10, dir: -1}
	if got := demoJrSlideX(fl, demoJrSlideDur); math.Abs(got-demoCurve) > 1e-9 {
		t.Fatalf("左滑夹墙=%v want %v", got, demoCurve)
	}

	if _, _, ok, _ := demoJrBallPos(f, b, -1e-6); ok {
		t.Fatal("age<0 不应有攻击球")
	}
	bx0, by0, ok, _ := demoJrBallPos(f, b, 0)
	if !ok || math.Abs(bx0-f.startX) > 1e-6 || math.Abs(by0-demoJrBallStartY) > 1e-9 {
		t.Fatalf("攻击球起点=(%v,%v) ok=%v want (%v,%v)（攻方视角 1−父命中 x、球网中线）", bx0, by0, ok, f.startX, demoJrBallStartY)
	}
	// .so FoldedFlight：y 与 u 线性 → 半程 y=0.25；且四等分点 y 等差递减。
	wantY := []float64{0.5, 0.375, 0.25, 0.125, 0}
	for i, want := range wantY {
		age := dur * float64(i) / 4
		_, by, _, _ := demoJrBallPos(f, b, age)
		if math.Abs(by-want) > 1e-9 {
			t.Fatalf("u=%d/4 y=%v want %v（应严格线性匀速）", i, by, want)
		}
	}
	_, byHalf, _, uHalf := demoJrBallPos(f, b, dur*0.5)
	if uHalf < 0.499 || uHalf > 0.501 {
		t.Fatalf("攻击球半程 u=%v", uHalf)
	}
	if math.Abs(byHalf-0.25) > 1e-9 {
		t.Fatalf("攻击球半程 y=%v want 0.25（线性，不再加速幂）", byHalf)
	}
	bxEnd, byEnd, _, _ := demoJrBallPos(f, b, dur)
	if math.Abs(bxEnd-b.targetX) > 1e-6 || math.Abs(byEnd) > 1e-9 {
		t.Fatalf("攻击球终点=(%v,%v) want (%v,0)", bxEnd, byEnd, b.targetX)
	}
	if _, _, ok, _ := demoJrBallPos(f, b, dur+1e-6); ok {
		t.Fatal("age>dur 不应再有飞行中的球")
	}

	// 采样整段：始终在墙内，且 x 方向发生多次反转（lane=±2 折返撞墙）。
	prevX, prevDX := bx0, 0.0
	flips := 0
	for i := 1; i <= 400; i++ {
		age := dur * float64(i) / 400
		bx, by, _, _ := demoJrBallPos(f, b, age)
		if bx < demoCurve-1e-9 || bx > 1-demoCurve+1e-9 {
			t.Fatalf("攻击球越墙 x=%v age=%v", bx, age)
		}
		if by < -1e-9 || by > 1+1e-9 {
			t.Fatalf("攻击球 y 越界 y=%v", by)
		}
		dx := bx - prevX
		if math.Abs(dx) > 1e-3 {
			if prevDX*dx < 0 {
				flips++
			}
			prevDX = dx
		}
		prevX = bx
	}
	if flips < 2 {
		t.Fatalf("攻击球折返次数=%d want ≥2（lane=±2）", flips)
	}

	// 折返三角波每段斜率大小恒定（FoldedFlight 线性折返）：在任意同一段内取等 Δu 的两点，
	// |Δx| 应等于 span·|lane|·Δu（=2·span·Δu），与所在段无关 —— 证明没有加速幂/缓动。
	span := 1 - 2*demoCurve
	u0 := (demoClamp(f.startX, demoCurve, 1-demoCurve) - demoCurve) / span
	u1 := (b.targetX-demoCurve)/span + float64(demoJrBallLaneMag*f.dir)
	wantDX := span * math.Abs(u1-u0) * 0.01
	for _, base := range []float64{0.05, 0.30, 0.72} {
		xA, _, _, _ := demoJrBallPos(f, b, dur*base)
		xB, _, _, _ := demoJrBallPos(f, b, dur*(base+0.01))
		if math.Abs(math.Abs(xB-xA)-wantDX) > 1e-6 {
			t.Fatalf("u∈[%v,%v] 的 |Δx|=%v want %v（折返段内应匀速）", base, base+0.01, math.Abs(xB-xA), wantDX)
		}
	}
}

// TestDemoJrPrepareRebounds 核对 .so prepareRebounds 候选筛选/误差最小/无候选行为，
// 使用 userlike 演示谱的真实 JustReflec 时间与对方半场音符（飞行时长均为 2400ms）。
//   - r4(4457.142857ms) → b5(7200ms)：Δ=2742.857ms（|Δ−F|=342.857 最小），不是 0.40s；
//   - b7(8914.2857ms)  → r11(11314.2857ms)：Δ=2400ms 正好等于候选飞行时长（误差 0）；
//   - r11 之后对方半场没有满足窗口的音符 → 不生成攻击球（.so 无合格候选时只横滑）。
func TestDemoJrPrepareRebounds(t *testing.T) {
	// 边界公式（.so 整数运算）
	if got := demoJrLowerUs(2400000); got != 1560000 {
		t.Fatalf("lower(2.4s)=%d want 1560000", got)
	}
	if got := demoJrUpperUs(2400000); got != 3960000 {
		t.Fatalf("upper(2.4s)=%d want 3960000", got)
	}
	if got := demoJrBreakUs(2400000); got != 3960000 {
		t.Fatalf("break(2.4s)=%d want 3960000", got)
	}

	mk := func(id string, side chart.Side, tMS, x1 float64, jr bool) demoObj {
		return demoObj{
			kind: demoObjNote, id: id, side: side, jreflec: jr,
			head: demoTraj{x1: x1, yEnd: 1.0, baseFly: 2400}, hitT: tMS, endT: tMS, hx: x1, hy: 1.0,
		}
	}
	d := &demoState{two: true}
	add := func(o demoObj) int {
		d.notes = append(d.notes, o)
		return len(d.notes) - 1
	}
	red, blue := chart.SideRed, chart.SideBlue
	r4 := add(mk("r4", red, 4457.142857, demoMainX[1], true))
	add(mk("b3", blue, 4800, demoMainX[2], false))
	add(mk("b4", blue, 6171.428571, demoMainX[4], false))
	add(mk("b5", blue, 7200, demoMainX[3], false))
	add(mk("b6", blue, 7200, demoMainX[3], false))
	add(demoObj{kind: demoObjSlide, id: "s2", side: blue, vert: true, head: demoTraj{x1: 0.5, yEnd: 1, baseFly: 2400}, hitT: 7542.857142, endT: 7542.857142})
	b7 := add(mk("b7", blue, 8914.285714, demoMainX[3], true))
	add(mk("b9", blue, 11657.142857, demoMainX[5], false))
	add(mk("b10", blue, 12342.857142, demoMainX[1], false))
	r11 := add(mk("r11", red, 11314.285714, demoMainX[4], true))
	d.hits = make([]demoHitEv, len(d.notes))
	noteHit := make([]int, len(d.notes))
	for i := range noteHit {
		noteHit[i] = i
	}
	d.assignJrRebounds(nil, noteHit)

	if got := len(d.hits[r4].jrBalls); got != 1 {
		t.Fatalf("r4 子球数=%d want 1", got)
	}
	ball := d.hits[r4].jrBalls[0]
	wantDur := (7200.0 - 4457.142857) / 1000
	if math.Abs(ball.dur-wantDur) > 1e-6 {
		t.Fatalf("r4 子球飞行时长=%v want %v（b5 命中时间 − r4 命中时间）", ball.dur, wantDur)
	}
	if math.Abs(ball.targetX-(1-demoMainX[3])) > 1e-6 || math.Abs(ball.targetY) > 1e-9 {
		t.Fatalf("r4 子球落点=(%v,%v) want (%v,0)（b5 对方半场 180° 翻转）", ball.targetX, ball.targetY, 1-demoMainX[3])
	}
	if got := len(d.hits[b7].jrBalls); got != 1 {
		t.Fatalf("b7 子球数=%d want 1", got)
	}
	ball = d.hits[b7].jrBalls[0]
	if math.Abs(ball.dur-2.4) > 1e-6 {
		t.Fatalf("b7 子球飞行时长=%v want 2.4（r11−b7=2400ms）", ball.dur)
	}
	if math.Abs(ball.targetX-(1-demoMainX[4])) > 1e-6 {
		t.Fatalf("b7 子球落点 x=%v want %v", ball.targetX, 1-demoMainX[4])
	}
	if got := len(d.hits[r11].jrBalls); got != 0 {
		t.Fatalf("r11 无合格候选应有 0 个子球，得 %d", got)
	}

	// 1P 单侧谱面（.so 会把音符镜像复制到 side=1）：候选 = 全谱未来音符，规则相同。
	d1 := &demoState{two: false}
	d1.notes = append(d1.notes,
		demoObj{kind: demoObjNote, id: "p1", side: red, jreflec: true, head: demoTraj{x1: demoMainX[2], yEnd: 1, baseFly: 2400}, hitT: 1000, endT: 1000},
		demoObj{kind: demoObjNote, id: "n1", side: red, head: demoTraj{x1: demoMainX[0], yEnd: 1, baseFly: 2400}, hitT: 3400, endT: 3400},
		demoObj{kind: demoObjNote, id: "n2", side: red, head: demoTraj{x1: demoMainX[5], yEnd: 1, baseFly: 2400}, hitT: 3500, endT: 3500},
	)
	d1.hits = make([]demoHitEv, 3)
	d1.assignJrRebounds(nil, []int{0, 1, 2})
	if len(d1.hits[0].jrBalls) != 1 {
		t.Fatalf("1P 子球数=%d want 1", len(d1.hits[0].jrBalls))
	}
	if math.Abs(d1.hits[0].jrBalls[0].dur-2.4) > 1e-6 {
		t.Fatalf("1P 子球时长=%v want 2.4（选 n1@3400 而非 n2@3500）", d1.hits[0].jrBalls[0].dur)
	}
}

// TestDemoJrFxAppendedAndExpires 命中事件进入 d.jrfx（带上 .so 子球），超过动态 life() 后被清理。
// v3.20 门槛：能量槽预置 2 条（20000），命中先 +300 再扣 10000，剩 10300（1 条）。
func TestDemoJrFxAppendedAndExpires(t *testing.T) {
	a := newFixTestApp(t)
	d := &demoState{active: true, phase: demoPlaying, animT: 2.0, now: 1000.01, diff: "Hard", jrPts: [2]int{20000, 0}}
	balls := []demoJrBallSpec{{dur: 2.742857, targetX: 0.5}}
	d.hits = []demoHitEv{{t: 1000, x: 0.24, y: 1.0, side: chart.SideRed, gold: true, jreflec: true, jrBalls: balls}}
	a.demo = d
	a.demoAdvanceHits()
	if len(d.jrfx) != 1 {
		t.Fatalf("jrfx=%d want 1", len(d.jrfx))
	}
	if d.jrPts[0] != 10300 {
		t.Fatalf("jrPts[0]=%d want 10300（20000+300−10000）", d.jrPts[0])
	}
	if d.jrfx[0].dir != -1 {
		t.Fatalf("x=0.24 横滑方向=%d want -1", d.jrfx[0].dir)
	}
	if math.Abs(d.jrfx[0].startX-0.76) > 1e-9 {
		t.Fatalf("startX=%v want 0.76（1−父命中 x）", d.jrfx[0].startX)
	}
	if len(d.jrfx[0].balls) != 1 || math.Abs(d.jrfx[0].balls[0].dur-2.742857) > 1e-9 {
		t.Fatalf("jrfx 未携带子球: %+v", d.jrfx[0].balls)
	}
	if d.jrCount != 1 || d.jrBonus != demoJustReflecBonus {
		t.Fatalf("jrCount=%d jrBonus=%d", d.jrCount, d.jrBonus)
	}
	life := d.jrfx[0].life()
	if math.Abs(life-(2.742857+demoJrImpactDur+0.02)) > 1e-6 {
		t.Fatalf("life=%v want %v", life, 2.742857+demoJrImpactDur+0.02)
	}
	d.animT += life - 0.01
	a.demoAdvanceHits()
	if len(d.jrfx) != 1 {
		t.Fatalf("未到期 jrfx 被提前清理: %d", len(d.jrfx))
	}
	d.animT += 0.02
	a.demoAdvanceHits()
	if len(d.jrfx) != 0 {
		t.Fatalf("jrfx 过期未清理: %d", len(d.jrfx))
	}
}

// TestDemoJrEnergyGate 核对 v3.22 用户口径「能量槽大于 1 才能用，一条对应一次」「0 能量不应该触发加分」：
//   - Hard 每次 JUST +300；本次命中先充能，再看是否 ≥2 条（demoJRMinStock=2 → 20000），即能量槽 >1 条；
//   - 每次发射成功扣 10000（1 条对应 1 次），触发后剩余 ≥1 条 → HUD 永远不会在 0 格时弹 JUST REFLEC +10；
//   - 32 普通(9600) + JR(+300)=9900（0 条）→ 不发射、不扣；
//   - 33 普通(9900) + JR(+300)=10200（1 条，不够 >1 条）→ 不发射、不扣，HUD 库存 1；
//   - 65 普通(19500) + JR(+300)=19800（1 条）→ 不发射、不扣；
//   - 66 普通(19800) + JR(+300)=20100（2 条，>1 条）→ 发射扣 10000 剩 10100（库存 1）；
//   - Basic 39 普通(19500) + JR(+500)=20000（恰好 2 条）→ 发射扣 10000 剩 10000（库存 1）；
//   - 连续两发 JR（起始 30000）：30000+300−10000=20300；第二发 +300=20600 ≥20000 → 再发射扣到 10600；
//   - 没有反弹子球的 JustReflec 不发射也不扣能量；
//   - HUD 重放 demoHudStatsAt 与运行时 d.jrPts 结果一致。
func TestDemoJrEnergyGate(t *testing.T) {
	ball := []demoJrBallSpec{{dur: 2.4, targetX: 0.5}}
	mkHit := func(jr bool, t float64) demoHitEv {
		h := demoHitEv{t: t, x: 0.24, y: 1.0, side: chart.SideRed, jreflec: jr}
		if jr {
			h.gold = true
			h.jrBalls = ball
		}
		return h
	}
	// 32 普通 + JR：9600+300=9900，不足 2 条 → 不发射、不扣。
	hits := make([]demoHitEv, 0, 70)
	for i := 0; i < 32; i++ {
		hits = append(hits, mkHit(false, float64(i)*100))
	}
	hits = append(hits, mkHit(true, 3200))
	jr := 0
	for i, h := range hits {
		if demoJRApplyHit(h, &jr, demoJRChargePerJust("Hard")) {
			t.Fatalf("hit %d 不应发射攻击球（9900 不足 2 条）", i)
		}
	}
	if jr != 9900 {
		t.Fatalf("32 普通 + JR 后 jr=%d want 9900", jr)
	}

	// 33 普通 + JR：9900+300=10200（1 条）→ 仍不发射（必须 >1 条），库存 1。
	hits = hits[:33]
	hits[32] = mkHit(false, 3200)
	hits = append(hits, mkHit(true, 3300))
	jr = 0
	for i, h := range hits {
		if demoJRApplyHit(h, &jr, demoJRChargePerJust("Hard")) {
			t.Fatalf("hit %d 1 条能量不应发射（必须 >1 条）", i)
		}
	}
	if jr != 10200 {
		t.Fatalf("33 普通 + JR 后 jr=%d want 10200（不扣能量）", jr)
	}
	st := demoHudStatsAt(hits, len(hits), false, "Hard")
	if st.JR[0] != 10200 || st.JRStock[0] != 1 {
		t.Fatalf("HUD JR=%d stock=%d want 10200/1", st.JR[0], st.JRStock[0])
	}

	// Basic：38 普通(19000)+JR(500)=19500（1 条）不发射。
	basicHits := make([]demoHitEv, 0, 40)
	for i := 0; i < 38; i++ {
		basicHits = append(basicHits, mkHit(false, float64(i)*100))
	}
	basicHits = append(basicHits, mkHit(true, 3800))
	jr = 0
	for i, h := range basicHits {
		if demoJRApplyHit(h, &jr, demoJRChargePerJust("Basic")) {
			t.Fatalf("Basic 38 普通+JR（19500）不应发射 hit=%d", i)
		}
	}
	if jr != 19500 {
		t.Fatalf("Basic 38 普通+JR 后 jr=%d want 19500", jr)
	}
	// Basic：39 普通(19500)+JR(500)=20000（恰好 2 条）→ 发射扣到 10000（剩 1 条）。
	basicHits = basicHits[:39]
	basicHits[38] = mkHit(false, 3800)
	basicHits = append(basicHits, mkHit(true, 3900))
	jr = 0
	for i, h := range basicHits {
		got := demoJRApplyHit(h, &jr, demoJRChargePerJust("Basic"))
		wantFire := i == len(basicHits)-1
		if got != wantFire {
			t.Fatalf("Basic hit %d launch=%v want %v", i, got, wantFire)
		}
	}
	if jr != 10000 {
		t.Fatalf("Basic 恰好 2 条发射后 jr=%d want 10000（20000−10000，剩 1 条）", jr)
	}

	// 65 普通 + JR：19500+300=19800（1 条）→ 不发射、不扣。
	hits65 := make([]demoHitEv, 0, 66)
	for i := 0; i < 65; i++ {
		hits65 = append(hits65, mkHit(false, float64(i)*100))
	}
	hits65 = append(hits65, mkHit(true, 6500))
	jr = 0
	for i, h := range hits65 {
		if demoJRApplyHit(h, &jr, demoJRChargePerJust("Hard")) {
			t.Fatalf("hit %d 19800（1 条）不应发射", i)
		}
	}
	if jr != 19800 {
		t.Fatalf("65 普通 + JR 后 jr=%d want 19800", jr)
	}
	st = demoHudStatsAt(hits65, len(hits65), false, "Hard")
	if st.JR[0] != 19800 || st.JRStock[0] != 1 {
		t.Fatalf("HUD JR=%d stock=%d want 19800/1", st.JR[0], st.JRStock[0])
	}

	// 66 普通 + JR：19800+300=20100（2 条，>1 条）→ 发射，扣 10000 剩 10100（库存 1）。
	hits66 := make([]demoHitEv, 0, 67)
	for i := 0; i < 66; i++ {
		hits66 = append(hits66, mkHit(false, float64(i)*100))
	}
	hits66 = append(hits66, mkHit(true, 6600))
	jr = 0
	for i, h := range hits66 {
		wantFire := i == len(hits66)-1
		if got := demoJRApplyHit(h, &jr, demoJRChargePerJust("Hard")); got != wantFire {
			t.Fatalf("hit %d launch=%v want %v", i, got, wantFire)
		}
	}
	if jr != 10100 {
		t.Fatalf("66 普通 + JR 后 jr=%d want 10100（20100−10000）", jr)
	}
	st = demoHudStatsAt(hits66, len(hits66), false, "Hard")
	if st.JR[0] != 10100 || st.JRStock[0] != 1 {
		t.Fatalf("HUD JR=%d stock=%d want 10100/1（触发时/触发后不会显示 0 格）", st.JR[0], st.JRStock[0])
	}

	// 连续两发 JR（起始 30000）：第一发 30000+300−10000=20300；第二发 +300=20600 ≥20000 → 再发射扣到 10600。
	d := &demoState{active: true, phase: demoPlaying, animT: 1.0, now: 3300.01, diff: "Hard", jrPts: [2]int{30000, 0}}
	d.hits = []demoHitEv{mkHit(true, 3300), mkHit(true, 3300)}
	a := &App{demo: d}
	a.demoAdvanceHits()
	if len(d.jrfx) != 2 {
		t.Fatalf("jrfx=%d want 2", len(d.jrfx))
	}
	if len(d.jrfx[0].balls) != 1 || len(d.jrfx[1].balls) != 1 {
		t.Fatalf("两次 JR 都应带 1 颗攻击球: %d/%d", len(d.jrfx[0].balls), len(d.jrfx[1].balls))
	}
	if d.jrPts[0] != 10600 {
		t.Fatalf("连续两发后 jrPts=%d want 10600（30000+300−10000+300−10000）", d.jrPts[0])
	}

	// 无合格子球的 JustReflec：即使能量充足也不发射、不扣能量。
	noBall := mkHit(true, 3300)
	noBall.jrBalls = nil
	jr = 20000
	if demoJRApplyHit(noBall, &jr, 300) {
		t.Fatal("无反弹子球的 JR 不应发射")
	}
	if jr != 20300 {
		t.Fatalf("无子球 JR 不应扣能量: jr=%d want 20300", jr)
	}

	// 2P 能量槽互相独立：蓝侧命中只充 P2 的槽，P1 不变。
	hits2 := []demoHitEv{{t: 1, side: chart.SideBlue}, {t: 2, side: chart.SideRed}, {t: 3, side: chart.SideBlue}}
	st2 := demoHudStatsAt(hits2, len(hits2), true, "Basic")
	if st2.JR[0] != 500 || st2.JR[1] != 1000 {
		t.Fatalf("2P JR=%v want [500 1000]", st2.JR)
	}
}

// TestDemoJrLongCandidate 候选允许 long（LiveNote kind 1，只排除 kind 3..5 的 slide 与纵向音符）。
func TestDemoJrLongCandidate(t *testing.T) {
	red := chart.SideRed
	d := &demoState{two: false}
	d.notes = []demoObj{
		{kind: demoObjNote, id: "jr", side: red, jreflec: true, head: demoTraj{x1: demoMainX[2], yEnd: 1, baseFly: 2400}, hitT: 1000, endT: 1000},
		// 普通音符误差 100ms；long 音符误差 0 → 应选 long 且落点 yEnd=1、dur=2.4s。
		{kind: demoObjNote, id: "n1", side: red, head: demoTraj{x1: demoMainX[0], yEnd: 1, baseFly: 2400}, hitT: 3500, endT: 3500},
		{kind: demoObjLong, id: "l1", side: red, head: demoTraj{x1: demoMainX[4], yEnd: 1, baseFly: 2400}, hitT: 3400, endT: 3800},
	}
	d.hits = make([]demoHitEv, 3)
	d.assignJrRebounds(nil, []int{0, 1, 2})
	if len(d.hits[0].jrBalls) != 1 {
		t.Fatalf("long 候选未被选中: %+v", d.hits[0].jrBalls)
	}
	b := d.hits[0].jrBalls[0]
	if math.Abs(b.dur-2.4) > 1e-6 {
		t.Fatalf("long 候选 dur=%v want 2.4", b.dur)
	}
	if math.Abs(b.targetX-(1-demoMainX[4])) > 1e-6 {
		t.Fatalf("long 候选落点 x=%v want %v", b.targetX, 1-demoMainX[4])
	}
}

// TestDemoRbffLinksFromIsJreflec 官谱 RBFF 0x20 side_object 导入后只表现为 Links.From：
// 编辑器预览把它画成金球；演示必须同样把它当 JustReflec（jreflec=true + 参与 prepareRebounds），
// 否则 .rb 官谱自动演奏永远没有攻击球（预览有金球、游玩无加分的根因）。
func TestDemoRbffLinksFromIsJreflec(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Version = 14
	a.State.FlyTime = 2400
	a.State.Notes = []chart.MNote{
		{ID: "jr", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "tg", Side: chart.SideRed, Lane: 4, Time: 3400, Kind: chart.KindNote},
	}
	a.State.Links = []chart.Link{{From: "jr", To: "tg"}}
	d := a.buildDemo()
	var jo *demoObj
	for i := range d.notes {
		if d.notes[i].id == "jr" {
			jo = &d.notes[i]
		}
	}
	if jo == nil || !jo.target {
		t.Fatalf("Links.From 未标 target: %+v", jo)
	}
	if !jo.jreflec {
		t.Fatalf("官谱 Links.From 金球未当 JustReflec：%+v", jo)
	}
	found := false
	for _, h := range d.hits {
		if math.Abs(h.t-1000) < 0.5 {
			found = true
			if !h.jreflec || len(h.jrBalls) != 1 {
				t.Fatalf("官谱金球命中应带 JustReflec 与反弹子球: %+v", h)
			}
		}
	}
	if !found {
		t.Fatal("未找到 jr 命中事件")
	}
}

// TestDemoJrChildLaneAndChainStart 核对从 .so launchJrChildren 补出的逐球差异：
//   - 折返 lane：普通子音符 ±2；long/top 读 +0x84：0→−1、2→+1、其他→按奇偶 ±1；
//     子球在对方半场 180° 翻转后攻方视角方向取反（lane0→+1、lane2→−1）；
//   - v3.23 修正：a5b98 / a5d7c 主球起点 = 被选中子音符（主球本身）原轨迹在父命中时刻的位置
//     （x 夹 [c,1−c]、y 夹 [0,0.5]），再 180° 翻转成攻方视角 (1−x,1−y)；
//     同一次发射的顺链后继球共享主球起点（decomp local_90/dStack_88 固定），终点/时长各自取自身；
//   - 后续球飞行时长仍 = 自己命中时间 − 父命中时间。
func TestDemoJrChildLaneAndChainStart(t *testing.T) {
	cases := []struct {
		name      string
		o         demoObj
		wantMag   int
		wantFixed int
	}{
		{"普通", demoObj{kind: demoObjNote}, 2, 0},
		{"long lane0", demoObj{kind: demoObjLong, lane: 0}, 1, 1},
		{"long lane2", demoObj{kind: demoObjLong, lane: 2}, 1, -1},
		{"long 其他", demoObj{kind: demoObjLong, lane: 3}, 1, 0},
		{"top lane0", demoObj{kind: demoObjNote, top: true, lane: 0}, 1, 1},
		{"top lane2", demoObj{kind: demoObjNote, top: true, lane: 2}, 1, -1},
		{"top 其他", demoObj{kind: demoObjNote, top: true, lane: 1}, 1, 0},
	}
	for _, c := range cases {
		mag, fixed := demoJrChildLane(&c.o)
		if mag != c.wantMag || fixed != c.wantFixed {
			t.Fatalf("%s: lane=(%d,%d) want (%d,%d)", c.name, mag, fixed, c.wantMag, c.wantFixed)
		}
	}

	// 链组 [c1,c2]：c1(2800ms) 误差 600 比 c2(4400ms) 误差 700 更小 → 选中 c1；
	// c2 在父命中 1000ms 时已在自己的原轨迹上飞了一段（start=300,hit=4400），起点应取它当时的 x。
	red := chart.SideRed
	parentHead := newDemoTraj(0.30, 0.30, 0, false, 0, 1000)
	c1Head := newDemoTraj(0.80, 0.40, 0, false, 400, 2800)
	c2Head := newDemoTraj(0.20, 0.43, 0, false, 300, 4400)
	// v3.24：+0x160 要求相邻链音符 |x1 差| ≤ 0.04，c1.x1=0.40、c2.x1=0.43 满足才会连链。
	d := &demoState{two: false}
	d.notes = []demoObj{
		{kind: demoObjNote, id: "jr", side: red, jreflec: true, head: parentHead, hitT: 1000, endT: 1000, hx: 0.30, hy: 1},
		{kind: demoObjNote, id: "c1", side: red, head: c1Head, hitT: 2800, endT: 2800, hx: 0.40, hy: 1},
		{kind: demoObjNote, id: "c2", side: red, head: c2Head, hitT: 4400, endT: 4400, hx: 0.43, hy: 1},
	}
	d.hits = make([]demoHitEv, 3)
	d.assignJrRebounds([][]string{{"c1", "c2"}}, []int{0, 1, 2})
	balls := d.hits[0].jrBalls
	if len(balls) != 2 {
		t.Fatalf("链组应弹 1+1 共 2 球，得 %d: %+v", len(balls), balls)
	}
	wantPrimXLocal := demoClamp(demoJrXAtMS(&c1Head, 1000), demoCurve, 1-demoCurve)
	wantPrim := 1 - wantPrimXLocal
	if math.Abs(balls[0].startX-wantPrim) > 1e-9 {
		t.Fatalf("首球起点=%v want %v（主球子音符自身原轨迹在父命中 1000ms 的 x，再 180° 翻转）", balls[0].startX, wantPrim)
	}
	wantSuccX := wantPrim // 顺链后继复用主球 local_90/dStack_88，不再各算自身起点
	if math.Abs(balls[1].startX-wantSuccX) > 1e-9 {
		t.Fatalf("顺链球起点=%v want %v（与主球共享同一次发射的起点）", balls[1].startX, wantSuccX)
	}
	_, wantYLocal := c1Head.posAt(1000)
	wantYLocal = demoClamp(wantYLocal, 0, 0.5)
	wantY := 1 - wantYLocal
	if math.Abs(balls[0].startY-wantY) > 1e-9 || math.Abs(balls[1].startY-wantY) > 1e-9 {
		t.Fatalf("起点 y=%v/%v want %v（clamp 原轨迹 y∈[0,0.5] 后翻转）", balls[0].startY, balls[1].startY, wantY)
	}
	if math.Abs(balls[0].dur-1.8) > 1e-9 || math.Abs(balls[1].dur-3.4) > 1e-9 {
		t.Fatalf("链组球 dur=%v/%v want 1.8/3.4", balls[0].dur, balls[1].dur)
	}
	for i, b := range balls {
		if b.laneMag != 2 || b.laneFixed != 0 {
			t.Fatalf("普通链子球[%d] lane=(%d,%d) want (2,0)", i, b.laneMag, b.laneFixed)
		}
	}
	// v3.21：只有 prepareRebounds 选中的主球带 +0x79=1（jrAttack/jrSparkle）。
	if !balls[0].primary || balls[1].primary {
		t.Fatalf("primary 标记=%v/%v want true/false（仅主球 +0x79=1）", balls[0].primary, balls[1].primary)
	}
	if balls[0].gold || balls[1].gold || balls[0].vert || balls[1].vert {
		t.Fatalf("普通子音符球体应为 normalPuck（gold=false,vert=false）: %+v", balls)
	}

	// 逐球 lane 真正进入 demoJrBallPos：laneFixed=+1 与旧默认 ±2 在同一时刻的位置不同，但终点一致。
	f := demoJrFx{startX: 0.5, dir: -1}
	bFix := demoJrBallSpec{dur: 1, targetX: 0.5, targetY: 0, laneMag: 1, laneFixed: 1}
	bOld := demoJrBallSpec{dur: 1, targetX: 0.5, targetY: 0}
	xFix, _, _, _ := demoJrBallPos(f, bFix, 0.2)
	xOld, _, _, _ := demoJrBallPos(f, bOld, 0.2)
	if math.Abs(xFix-xOld) < 1e-3 {
		t.Fatalf("laneFixed 未生效：xFix=%v xOld=%v", xFix, xOld)
	}
	if got := demoJrBallFoldLane(bFix, -1); got != 1 {
		t.Fatalf("laneFixed 应压过 dir: lane=%d want 1", got)
	}
	if got := demoJrBallFoldLane(bOld, -1); got != -2 {
		t.Fatalf("旧默认 lane=%d want -2", got)
	}
	endX, _, _, _ := demoJrBallPos(f, bFix, 1.0)
	if math.Abs(endX-0.5) > 1e-9 {
		t.Fatalf("laneFixed 球终点 x=%v want 0.5", endX)
	}

	// long 子音符被选中时 lane 走 long 规则（lane=0 → 攻方视角 +1）。
	dl := &demoState{two: false}
	dl.notes = []demoObj{
		{kind: demoObjNote, id: "jr", side: red, jreflec: true, head: parentHead, hitT: 1000, endT: 1000, hx: 0.30, hy: 1},
		{kind: demoObjLong, id: "l1", side: red, lane: 0, head: newDemoTraj(0.60, 0.60, 0, false, 400, 2800), hitT: 2800, endT: 3200, hx: 0.60, hy: 1},
	}
	dl.hits = make([]demoHitEv, 2)
	dl.assignJrRebounds(nil, []int{0, 1})
	if len(dl.hits[0].jrBalls) != 1 {
		t.Fatalf("long 子球数=%d want 1", len(dl.hits[0].jrBalls))
	}
	if b := dl.hits[0].jrBalls[0]; b.laneMag != 1 || b.laneFixed != 1 {
		t.Fatalf("long lane0 子球 lane=(%d,%d) want (1,1)", b.laneMag, b.laneFixed)
	}
}

// TestDemoJrArcFollowsTrajectoryAngle 核对 v3.22：jrAttack(11) 烘焙后尖端沿 +x（gameskin.Effect
// 已按 .so shader 的 axis 交换把原图旋转 90°），所以旋转角 = 屏幕速度方向 atan2(dy,dx)，不能再 +90°；
// 折返音符在撞墙前后切线方向翻转，光弧尖端（cos/sin 方向）必须始终与轨迹切线一致。
//   - 右移→deg=0（尖端朝右）；下移→deg=+90（尖端朝下）；左移→±180；上移→−90。
func TestDemoJrArcFollowsTrajectoryAngle(t *testing.T) {
	if d := demoJrArcDeg(1, 0); math.Abs(float64(d)) > 1e-4 {
		t.Fatalf("向右速度 deg=%v want 0（烘焙贴图尖端默认朝右）", d)
	}
	if d := demoJrArcDeg(0, 1); math.Abs(float64(d)-90) > 1e-4 {
		t.Fatalf("向下速度 deg=%v want +90", d)
	}
	if d := demoJrArcDeg(0, -1); math.Abs(float64(d)+90) > 1e-4 {
		t.Fatalf("向上速度 deg=%v want -90", d)
	}
	// 红方 6.615s 实拍场景：球向右上飞（屏幕 dx>0,dy<0）时尖端必须朝右上，而不是右下。
	if d := demoJrArcDeg(1, -1); !(d < 0 && d > -90) {
		t.Fatalf("右上速度 deg=%v want -45（尖端朝右上）", d)
	}

	v := demoCourtView{x0: 0, y0: 1000, dx: 100, dy: -100}
	// 折返 lane=+2：u 从 ~0.8386 走到 2.1614，k≈0.122 与 k≈0.878 两次擦墙反向。
	tr := newDemoTraj(0.80, 0.20, 2, false, 0, 1000)
	degA := demoJrTrajTangentDeg(&tr, 50, v)  // k=0.05
	degB := demoJrTrajTangentDeg(&tr, 500, v) // k=0.50：折返反向
	if math.Abs(float64(degA-degB)) < 60 {
		t.Fatalf("折返前后切线角应明显翻转：degA=%v degB=%v", degA, degB)
	}
	// 尖端方向（烘焙后为 (cos deg, sin deg)）的水平分量在撞墙前后应反号。
	cosA, cosB := math.Cos(float64(degA)*math.Pi/180), math.Cos(float64(degB)*math.Pi/180)
	if cosA*cosB >= 0 {
		t.Fatalf("折返前后尖端水平方向未反向：cosA=%v cosB=%v", cosA, cosB)
	}
	// 任意采样点：尖端方向必须与屏幕速度方向夹角为 0（点积≈1）。
	for _, at := range []float64{50, 250, 500, 750, 950} {
		k := tr.kAt(at)
		x, y := tr.posAtExactK(k)
		x2, y2 := tr.posAtExactK(k + 0.012)
		sx, sy := v.pt(x, y)
		sx2, sy2 := v.pt(x2, y2)
		dx, dy := sx2-sx, sy2-sy
		n := math.Hypot(float64(dx), float64(dy))
		if n < 1e-6 {
			continue
		}
		deg := demoJrArcDeg(dx, dy)
		rad := float64(deg) * math.Pi / 180
		dot := math.Cos(rad)*float64(dx)/n + math.Sin(rad)*float64(dy)/n
		if dot < 0.999 {
			t.Fatalf("at=%vms 尖端方向与速度不一致：deg=%v dot=%v", at, deg, dot)
		}
	}
	// 未折返的直落音符：court y 增大，v.dy=-100 → 屏幕向上（dy<0）→ deg≈−90，尖端朝上。
	trS := newDemoTraj(0.50, 0.50, 0, false, 0, 1000)
	degS := demoJrTrajTangentDeg(&trS, 500, v)
	if math.Abs(float64(degS)+90) > 0.5 {
		t.Fatalf("直落音符 jrAttack 应跟随竖直向上轨迹，deg=%v want -90", degS)
	}
	// 退化轨迹（测试手工构造的零值 head）返回 0，不 panic。
	var zero demoTraj
	_ = demoJrTrajTangentDeg(&zero, 0, v)
}

// TestDemoJrBallPuckElement 核对 v3.21 .so buildSceneSnapshot 72583–72621 的球体选择：
// 发射球体不是统一的 GoldPuck，而是按被选中子音符自己的 +0x78 / +0x7c 选
// normalPuck(8) / goldPuck(10) / verticalPuck(21) / verticalGoldPuck(22)。
func TestDemoJrBallPuckElement(t *testing.T) {
	cases := []struct {
		name string
		b    demoJrBallSpec
		want gameskin.Element
	}{
		{"普通子音符", demoJrBallSpec{primary: true}, gameskin.NormalPuck},
		{"金色子音符", demoJrBallSpec{gold: true, primary: true}, gameskin.GoldPuck},
		{"纵向普通", demoJrBallSpec{vert: true}, gameskin.VerticalPuck},
		{"纵向金色", demoJrBallSpec{vert: true, gold: true}, gameskin.VerticalGoldPuck},
	}
	for _, c := range cases {
		if got := demoJrBallPuckElement(c.b); got != c.want {
			t.Fatalf("%s: element=%d want %d", c.name, got, c.want)
		}
	}

	// 链组里选中金色 JustReflec 子音符时，gold=true 且只有首球 primary=true。
	red := chart.SideRed
	d := &demoState{two: false}
	d.notes = []demoObj{
		{kind: demoObjNote, id: "jr", side: red, jreflec: true, head: newDemoTraj(0.30, 0.30, 0, false, 0, 1000), hitT: 1000, endT: 1000, hx: 0.30, hy: 1},
		{kind: demoObjNote, id: "g1", side: red, jreflec: true, head: newDemoTraj(0.80, 0.40, 0, false, 400, 2800), hitT: 2800, endT: 2800, hx: 0.40, hy: 1},
		{kind: demoObjNote, id: "g2", side: red, head: newDemoTraj(0.20, 0.43, 0, false, 300, 4400), hitT: 4400, endT: 4400, hx: 0.43, hy: 1},
	}
	d.hits = make([]demoHitEv, 3)
	d.assignJrRebounds([][]string{{"g1", "g2"}}, []int{0, 1, 2})
	balls := d.hits[0].jrBalls
	if len(balls) != 2 {
		t.Fatalf("球数=%d want 2", len(balls))
	}
	if !balls[0].primary || !balls[0].gold || balls[1].primary || balls[1].gold {
		t.Fatalf("逐球 gold/primary 标记错误: %+v", balls)
	}
	if got := demoJrBallPuckElement(balls[0]); got != gameskin.GoldPuck {
		t.Fatalf("金色主球 element=%d want GoldPuck", got)
	}
	if got := demoJrBallPuckElement(balls[1]); got != gameskin.NormalPuck {
		t.Fatalf("普通顺链子球 element=%d want NormalPuck", got)
	}
}

// TestDemoJustReflecZeroEnergyNoBonus 核对 v3.22 用户口径「0 能量不应该触发加分，和能量绑定」：
//   - 能量 0 的 JustReflec 命中：只算普通 JUST 命中（+300 充能），不发射、不扣能量、
//     不出现 JUST REFLEC +10 浮字/金爆/横滑/jrfx，jrCount/jrBonus 均不增加；
//   - 能量 1 条（10200）命中也不触发（必须 >1 条）；能量 19700+300=20000（满 2 条）且存在反弹子球：
//     发射成功才 +10、金爆、横滑与攻击球，扣 10000 后剩 10000（HUD 仍显示 1 条，不会出现 0 格加 10）；
//   - demoJRReplay（seek 倒带/快进重算）与 demoAdvanceHits 同口径：65 普通+JR=19800 不计，
//     66 普通+JR=20100 发射扣 10000 剩 10100（库存 1）计 1 次。
func TestDemoJustReflecZeroEnergyNoBonus(t *testing.T) {
	balls := []demoJrBallSpec{{dur: 2.4, targetX: 0.5, primary: true}}
	a := newFixTestApp(t)
	d := &demoState{active: true, phase: demoPlaying, animT: 1, now: 1000.01, diff: "Hard"}
	d.hits = []demoHitEv{{t: 1000, x: 0.24, y: 1, side: chart.SideRed, gold: true, jreflec: true, jrBalls: balls}}
	a.demo = d
	a.demoAdvanceHits()
	if d.jrPts[0] != 300 {
		t.Fatalf("0 能量 JustReflec 命中后 jrPts=%d want 300（照常充能）", d.jrPts[0])
	}
	if d.jrCount != 0 || d.jrBonus != 0 {
		t.Fatalf("0 能量不应触发加分：jrCount=%d jrBonus=%d want 0/0", d.jrCount, d.jrBonus)
	}
	if len(d.jrfx) != 0 {
		t.Fatalf("0 能量不应播放横滑/攻击球：jrfx=%d", len(d.jrfx))
	}
	if len(d.fx) != 1 || d.fx[0].jreflec || d.fx[0].gold {
		t.Fatalf("0 能量命中应为普通 JUST 特效（非金爆/非 JUST REFLEC +10）：%+v", d.fx)
	}

	// 能量 1 条（10200）仍不足 >1 条：不发射、不 +10、不扣能量。
	d.animT = 2
	d.now = 2000.01
	d.hitIdx = 0
	d.jrPts = [2]int{10200, 0}
	d.jrCount, d.jrBonus = 0, 0
	d.fx = nil
	d.hits = []demoHitEv{{t: 2000, x: 0.24, y: 1, side: chart.SideRed, gold: true, jreflec: true, jrBalls: balls}}
	a.demoAdvanceHits()
	if d.jrPts[0] != 10500 || d.jrCount != 0 || d.jrBonus != 0 || len(d.jrfx) != 0 || d.fx[0].jreflec || d.fx[0].gold {
		t.Fatalf("1 条能量不应触发加分: jr=%d count=%d bonus=%d jrfx=%d fx=%+v", d.jrPts[0], d.jrCount, d.jrBonus, len(d.jrfx), d.fx)
	}

	// 能量 19700：本次 JR +300 = 20000（满 2 条 >1 条）→ 发射扣 10000 剩 10000（库存 1），才计 +10/金爆/横滑。
	d.animT = 3
	d.now = 3000.01
	d.hitIdx = 0
	d.jrPts = [2]int{19700, 0}
	d.jrCount, d.jrBonus = 0, 0
	d.fx = nil
	d.hits = []demoHitEv{{t: 3000, x: 0.24, y: 1, side: chart.SideRed, gold: true, jreflec: true, jrBalls: balls}}
	a.demoAdvanceHits()
	if d.jrPts[0] != 10000 {
		t.Fatalf("19700+300−10000 jrPts=%d want 10000（剩 1 条，HUD 不显示 0）", d.jrPts[0])
	}
	if d.jrCount != 1 || d.jrBonus != demoJustReflecBonus {
		t.Fatalf("发射成功才 +10：jrCount=%d jrBonus=%d", d.jrCount, d.jrBonus)
	}
	if len(d.jrfx) != 1 || len(d.jrfx[0].balls) != 1 {
		t.Fatalf("发射成功应生成横滑+攻击球：%+v", d.jrfx)
	}
	if len(d.fx) != 1 || !d.fx[0].jreflec || !d.fx[0].gold {
		t.Fatalf("发射成功命中应为金爆/JUST REFLEC：%+v", d.fx)
	}

	// demoJRReplay 与运行时同口径。
	mkHits := func(nNormal int) []demoHitEv {
		hs := make([]demoHitEv, 0, nNormal+1)
		for i := 0; i < nNormal; i++ {
			hs = append(hs, demoHitEv{t: float64(i), x: 0.24, y: 1, side: chart.SideRed})
		}
		hs = append(hs, demoHitEv{t: float64(nNormal), x: 0.24, y: 1, side: chart.SideRed, gold: true, jreflec: true, jrBalls: balls})
		return hs
	}
	if jr, n := demoJRReplay(mkHits(65), 66, false, "Hard"); n != 0 || jr[0] != 19800 {
		t.Fatalf("65 普通+JR: launches=%d jr=%v want 0/19800", n, jr)
	}
	if jr, n := demoJRReplay(mkHits(66), 67, false, "Hard"); n != 1 || jr[0] != 10100 {
		t.Fatalf("66 普通+JR: launches=%d jr=%v want 1/10100", n, jr)
	}
}
