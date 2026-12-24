package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

func nearF(a, b, eps float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= eps
}

// TestDemoV348HitColumns 校验 exp1_just 的两根常驻 bomdef_31 向上光柱按官方 afp 世界矩阵还原：
// 底边钉在命中点、宽 64*a（a：2.0 → 每帧 −0.2 → 第 12 帧 0）、高 106*d（第一根封顶 6.0，第二根封顶 9.0）。
func TestDemoV348HitColumns(t *testing.T) {
	if demoRFHitFxFrames != 40 {
		t.Fatalf("exp1_just 官方时间线应为 40 帧，实际 %d", demoRFHitFxFrames)
	}
	cases := []struct {
		frame            int
		w1, h1, w2, h2   float32
		ok               bool
	}{
		{0, 128, 0, 128, 0, true},
		{1, 128, 265, 128, 424, true},
		{2, 128, 530, 128, 848, true},
		{7, 64, 583, 64, 901, true},
		{11, 12.8, 625.4, 12.8, 943.4, true},
		{12, 0, 636, 0, 954, true},
		{13, 0, 636, 0, 954, true},
		{39, 0, 636, 0, 954, true},
		{-1, 0, 0, 0, 0, false},
		{40, 0, 0, 0, 0, false},
	}
	for _, tc := range cases {
		w1, h1, w2, h2, ok := demoRFHitColumnsUX(tc.frame)
		if ok != tc.ok || !nearF(w1, tc.w1, 0.05) || !nearF(h1, tc.h1, 0.05) || !nearF(w2, tc.w2, 0.05) || !nearF(h2, tc.h2, 0.05) {
			t.Fatalf("demoRFHitColumnsUX(%d) = (%v,%v,%v,%v,%v) want (%v,%v,%v,%v,%v)",
				tc.frame, w1, h1, w2, h2, ok, tc.w1, tc.h1, tc.w2, tc.h2, tc.ok)
		}
	}
}

// TestDemoV348JustReflecTimeline 校验 eff_justreflec 124 帧时间线：双环旋转/缩放脉冲、双拱弧 0.80↔1.00 宽度三角波、尾迹姿态与寿命。
func TestDemoV348JustReflecTimeline(t *testing.T) {
	if demoRFJrFxFrames != 124 || demoRFJrFxFPS != 60.0 {
		t.Fatalf("eff_justreflec 应为 124 帧 @60fps，实际 %d @ %v", demoRFJrFxFrames, demoRFJrFxFPS)
	}
	if math.Abs(demoRFJrLife-124.0/60.0) > 1e-9 {
		t.Fatalf("demoRFJrLife = %v want 124/60", demoRFJrLife)
	}
	// 双环：f0 第一枚 0°、第二枚相位 +90°；缩放 0.55222 与 0.61222（脉冲峰值）。
	d1, d2, s1, s2 := demoRFJrOrbit(0)
	if !nearF(d1, 0, 1e-3) || !nearF(d2, -90, 1e-3) || !nearF(s1, 0.55222, 1e-4) || !nearF(s2, 0.61222, 1e-3) {
		t.Fatalf("orbit(0) = deg(%v,%v) scale(%v,%v)", d1, d2, s1, s2)
	}
	// f60：脉冲收回最小值 0.55222；第一枚转了 60/119 圈。
	d1, d2, s1, s2 = demoRFJrOrbit(60)
	if !nearF(s2, 0.55222, 1e-3) || !nearF(s1, 0.55222, 1e-4) || !nearF(d1, -60*360.0/119.0, 0.05) || !nearF(d2, -(60*360.0/119.0 + 90), 0.05) {
		t.Fatalf("orbit(60) = deg(%v,%v) scale(%v,%v)", d1, d2, s1, s2)
	}
	// f118/f119：第一枚在 f118 定格 356.9°，第二枚 f119 转满一圈回到 +90°；之后保持不动。
	d118a, d118b, _, _ := demoRFJrOrbit(118)
	d119a, d119b, _, _ := demoRFJrOrbit(119)
	d123a, d123b, _, _ := demoRFJrOrbit(123)
	if !nearF(d118a, -118*360.0/119.0, 0.05) || !nearF(d119a, d118a, 1e-3) || !nearF(d123a, d118a, 1e-3) {
		t.Fatalf("第一枚环应在 f118 后定格: f118=%v f119=%v f123=%v", d118a, d119a, d123a)
	}
	if !nearF(d118b, -(118*360.0/119.0 + 90), 0.05) || !nearF(d119b, -450, 0.05) || !nearF(d123b, d119b, 1e-3) {
		t.Fatalf("第二枚环应在 f119 转满一圈定格: f118=%v f119=%v f123=%v", d118b, d119b, d123b)
	}
	// 拱弧宽度系数（1/1024 量化关键帧）：f0 [1.00, 0.80]、f1 [0.99, 0.81]、f15 [0.80, 0.99]、f29 [0.99, 0.81]、f30 [0.99, 0.80]。
	wantW := []struct {
		frame   int
		a1, a2  float32
	}{
		{0, 1024.0 / 1024, 819.0 / 1024},
		{1, 1010.0 / 1024, 833.0 / 1024},
		{15, 819.0 / 1024, 1010.0 / 1024},
		{29, 1010.0 / 1024, 833.0 / 1024},
		{30, 1010.0 / 1024, 819.0 / 1024},
		{45, 819.0 / 1024, 1010.0 / 1024},
	}
	for _, tc := range wantW {
		got1, got2 := demoRFJrCrestWidth(tc.frame, 0), demoRFJrCrestWidth(tc.frame, 15)
		if !nearF(got1, tc.a1, 1e-6) || !nearF(got2, tc.a2, 1e-6) {
			t.Fatalf("crest(%d) = (%v,%v) want (%v,%v)", tc.frame, got1, got2, tc.a1, tc.a2)
		}
	}
	// 尾迹：每 4 帧换一姿态，第 120..123 帧定格在姿态 30，尺寸 207×414（官方 a=1.5/d=−3.0）。
	for _, tc := range []struct {
		side  chart.Side
		frame int
		want  string
	}{
		{chart.SideRed, 0, "rf/ef_jr_a_00"},
		{chart.SideRed, 3, "rf/ef_jr_a_00"},
		{chart.SideRed, 4, "rf/ef_jr_a_01"},
		{chart.SideBlue, 7, "rf/ef_jr_b_01"},
		{chart.SideRed, 120, "rf/ef_jr_a_30"},
		{chart.SideBlue, 123, "rf/ef_jr_b_30"},
	} {
		got, w, h, ok := demoRFJrTail(tc.side, tc.frame)
		if !ok || got != tc.want || w != 207 || h != 414 {
			t.Fatalf("demoRFJrTail(%v,%d) = (%q,%v,%v,%v) want (%q,207,414)", tc.side, tc.frame, got, w, h, ok, tc.want)
		}
	}
	if _, _, _, ok := demoRFJrTail(chart.SideRed, 124); ok {
		t.Fatalf("第 124 帧应已出序列")
	}
}