package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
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

// TestDemoJustReflecSlideAndAttackBall 核对 JustReflec 命中后的横滑与攻击对方加速球几何：
//   - 横滑阶段 y 固定在判定线、x 沿单方向滑出并夹在墙内；
//   - 攻击球从己方判定线 y=1 加速飞到对方判定线 y=0（前半程位移小于一半 → 确实在加速）；
//   - lane=±2 折返两次撞墙，且始终在 court 内，终点落在 targetX。
func TestDemoJustReflecSlideAndAttackBall(t *testing.T) {
	f := demoJrFx{t0: 0, x: 0.62, y: 1.0, side: chart.SideRed, dir: 1, targetX: 0.62, seed: 3}
	x0 := demoJrSlideX(f, 0)
	if math.Abs(x0-0.62) > 1e-9 {
		t.Fatalf("横滑起点=%v want 0.62", x0)
	}
	xEnd := demoJrSlideX(f, demoJrSlideDur)
	if math.Abs(xEnd-0.84) > 1e-9 {
		t.Fatalf("横滑终点=%v want 0.84", xEnd)
	}
	xMid := demoJrSlideX(f, demoJrSlideDur*0.5)
	if !(xMid > 0.62 && xMid < xEnd) {
		t.Fatalf("横滑中点=%v 不在 (0.62, %v)", xMid, xEnd)
	}
	// 左滑夹墙：x=0.10 向左滑只能到 demoCurve。
	fl := demoJrFx{x: 0.10, dir: -1, targetX: 0.10}
	if got := demoJrSlideX(fl, demoJrSlideDur); math.Abs(got-demoCurve) > 1e-9 {
		t.Fatalf("左滑夹墙=%v want %v", got, demoCurve)
	}

	if _, _, ok, _ := demoJrBallPos(f, demoJrBallDelay-1e-6); ok {
		t.Fatal("横滑未结束不应发射攻击球")
	}
	bx0, by0, ok, _ := demoJrBallPos(f, demoJrBallDelay)
	if !ok || math.Abs(bx0-xEnd) > 1e-6 || math.Abs(by0-1.0) > 1e-9 {
		t.Fatalf("攻击球起点=(%v,%v) ok=%v want (%v,1)", bx0, by0, ok, xEnd)
	}
	_, byHalf, _, uHalf := demoJrBallPos(f, demoJrBallDelay+demoJrBallDur*0.5)
	if uHalf < 0.49 || uHalf > 0.51 {
		t.Fatalf("攻击球半程 u=%v", uHalf)
	}
	if byHalf <= 0.5 {
		t.Fatalf("攻击球半程 y=%v 应 >0.5（前半程位移小于一半，即加速运动）", byHalf)
	}
	bxEnd, byEnd, _, _ := demoJrBallPos(f, demoJrBallDelay+demoJrBallDur)
	if math.Abs(bxEnd-f.targetX) > 1e-6 || math.Abs(byEnd) > 1e-9 {
		t.Fatalf("攻击球终点=(%v,%v) want (%v,0)", bxEnd, byEnd, f.targetX)
	}

	// 采样整段：始终在墙内，且 x 方向发生多次反转（lane=±2 折返撞墙）。
	prevX, prevDX := xEnd, 0.0
	flips := 0
	for i := 1; i <= 200; i++ {
		age := demoJrBallDelay + demoJrBallDur*float64(i)/200
		bx, by, _, _ := demoJrBallPos(f, age)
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
}

// TestDemoJrFxAppendedAndExpires 命中事件进入 d.jrfx，超过 demoJrLife 后被清理（不会像旧版击中特效残留）。
func TestDemoJrFxAppendedAndExpires(t *testing.T) {
	a := newFixTestApp(t)
	d := &demoState{active: true, phase: demoPlaying, animT: 2.0, now: 1000.01}
	d.hits = []demoHitEv{{t: 1000, x: 0.24, y: 1.0, side: chart.SideRed, gold: true, jreflec: true}}
	a.demo = d
	a.demoAdvanceHits()
	if len(d.jrfx) != 1 {
		t.Fatalf("jrfx=%d want 1", len(d.jrfx))
	}
	if d.jrfx[0].dir != -1 {
		t.Fatalf("x=0.24 横滑方向=%d want -1", d.jrfx[0].dir)
	}
	if d.jrCount != 1 || d.jrBonus != demoJustReflecBonus {
		t.Fatalf("jrCount=%d jrBonus=%d", d.jrCount, d.jrBonus)
	}
	d.animT += demoJrLife + 0.01
	a.demoAdvanceHits()
	if len(d.jrfx) != 0 {
		t.Fatalf("jrfx 过期未清理: %d", len(d.jrfx))
	}
}
