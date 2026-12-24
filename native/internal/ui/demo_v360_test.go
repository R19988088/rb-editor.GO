package ui

import (
	"math"
	"testing"
)

// v3.60：悠久 HARD DANGER 覆层状态机 / 字带几何 / 四张边框素材测试。

func TestDemoV360DangerState(t *testing.T) {
	var s demoRFDangerState
	// 首次 wanted：visible 立即置位、step=0 → danger alpha=0、effectAlpha=1（边框先亮）。
	if a, e := s.advance(0, true); a != 0 || e != 1 {
		t.Fatalf("tick0 show: alpha=%v effect=%v want 0/1", a, e)
	}
	if a, e := s.advance(1, true); math.Abs(float64(a)-0.05) > 1e-6 || e != 1 {
		t.Fatalf("tick1 show: alpha=%v effect=%v want 0.05/1", a, e)
	}
	// 同一 tick 重复调用不累计。
	_, _ = s.advance(1, true)
	if a, _ := s.advance(1, true); math.Abs(float64(a)-0.05) > 1e-6 {
		t.Fatalf("重复 tick 不应推进: alpha=%v", a)
	}
	for tick := 2; tick <= 20; tick++ {
		if a, e := s.advance(tick, true); e != 1 || math.Abs(float64(a)-float64(tick)/20) > 1e-6 {
			t.Fatalf("tick %d show: alpha=%v effect=%v want %v/1", tick, a, e, float64(tick)/20)
		}
	}
	if a, e := s.advance(40, true); a != 1 || e != 1 {
		t.Fatalf("保持可见: alpha=%v effect=%v want 1/1", a, e)
	}
	// 隐藏：首个 tick 进入 hiding（仍全亮），之后 20 拍线性衰减，最后归零。
	if a, e := s.advance(41, false); a != 1 || e != 1 {
		t.Fatalf("hide 首拍: alpha=%v effect=%v want 1/1", a, e)
	}
	for tick := 42; tick <= 61; tick++ {
		step := tick - 41
		want := float32(1 - float64(step)/20)
		if a, e := s.advance(tick, false); math.Abs(float64(a)-float64(want)) > 1e-6 || math.Abs(float64(e)-float64(want)) > 1e-6 {
			t.Fatalf("hide 第 %d 拍: alpha=%v effect=%v want %v", step+1, a, e, want)
		}
	}
	if a, e := s.advance(62, false); a != 0 || e != 0 || s.visible || s.hiding {
		t.Fatalf("hide 完成应归零: alpha=%v effect=%v state=%+v", a, e, s)
	}
	// 重新进入危险：从头渐入。
	if a, e := s.advance(63, true); a != 0 || e != 1 || !s.visible {
		t.Fatalf("再次 show: alpha=%v effect=%v state=%+v", a, e, s)
	}
	// 舞台时钟回退（重播/换谱）：状态整体重置。
	if a, e := s.advance(2, true); a != 0 || e != 1 || s.step != 0 {
		t.Fatalf("tick 回退应重置: alpha=%v effect=%v state=%+v", a, e, s)
	}
	// 归零后 wanted=false 不再触发。
	var e0 demoRFDangerState
	if a, e := e0.advance(0, false); a != 0 || e != 0 {
		t.Fatalf("未危险不应显示: %v/%v", a, e)
	}
}

func TestDemoV360DangerWanted(t *testing.T) {
	life := func(cur int) demoRFLife { return demoRFLife{Current: cur, Max: demoRFLifeMax} }
	if !demoRFDangerWanted(true, true, life(390)) { // 30.0% 边界 ≤30%
		t.Fatalf("390/1300=30%% 应触发 DANGER")
	}
	if demoRFDangerWanted(true, true, life(391)) {
		t.Fatalf("391/1300>30%% 不应触发 DANGER")
	}
	if demoRFDangerWanted(false, true, life(100)) || demoRFDangerWanted(true, false, life(100)) {
		t.Fatalf("仅悠久皮肤 HARD 难度触发 DANGER")
	}
}

func TestDemoV360DangerBandGeometry(t *testing.T) {
	if math.Abs(demoRFDangerFontX(0)-780) > 1e-9 {
		t.Fatalf("tick0 x=%v want 780", demoRFDangerFontX(0))
	}
	if math.Abs(demoRFDangerFontX(60)-(780-5.2343*60)) > 1e-9 {
		t.Fatalf("tick60 x=%v want 465.942", demoRFDangerFontX(60))
	}
	if demoRFDangerFontX(-5) != 780 {
		t.Fatalf("负 tick 应夹到 0")
	}
	for _, tick := range []int{0, 17, 60, 240} {
		xs := demoRFDangerBandXs(tick)
		if len(xs) < 4 {
			t.Fatalf("tick %d 字带平铺过少: %v", tick, xs)
		}
		if math.Abs(xs[0]-(demoRFDangerFontX(tick)-304*3)) > 1e-9 {
			t.Fatalf("tick %d 首片 x=%v 应为 x0−912", tick, xs[0])
		}
		// 平铺必须覆盖整个 0..768 宽度（字体宽 306，半宽 153；首片左缘 ≤ 0、末片右缘 ≥ 768）。
		if xs[0]-153 > 0 || xs[len(xs)-1]+153 < 768 {
			t.Fatalf("tick %d 字带未覆盖整宽: %v..%v", tick, xs[0], xs[len(xs)-1])
		}
		for i := 1; i < len(xs); i++ {
			if math.Abs((xs[i]-xs[i-1])-304) > 1e-9 {
				t.Fatalf("tick %d 字带间距=%v want 304", tick, xs[i]-xs[i-1])
			}
		}
	}
}

func TestDemoV360DangerRender(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	for _, n := range []string{"rf/danger_font", "rf/danger_eff_00", "rf/danger_eff_01", "rf/danger_eff_02", "rf/danger_eff_03"} {
		if !c.r.HasImage(n) {
			t.Fatalf("渲染器缺 DANGER 素材 %s", n)
		}
	}
	h := demoRfHud6{ox: 0, oy: 0, s: 1}
	if !a.drawDemoRFDanger6(c, h, 0, 1, 1) {
		t.Fatalf("drawDemoRFDanger6 应返回已绘制")
	}
	if !a.drawDemoRFDanger6(c, h, 30, 0.5, 0.5) {
		t.Fatalf("drawDemoRFDanger6 半透明应返回已绘制")
	}
	if a.drawDemoRFDanger6(c, h, 0, 0, 0) {
		t.Fatalf("alpha 全 0 不应绘制")
	}
}
