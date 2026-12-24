package ui

import (
	"bytes"
	"image/png"
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
)

// TestDemoV334JustReflecSeq 校验 6 代 JustReflec 命中特效 eff_justreflec / eff_justreflec_top 的素材。
// v3.48：按官方 afp 时间线（124 帧 @60fps）改写为「尾迹 ef_jr_a/b_00..30 每 4 帧换姿态 + 双环 + 双拱弧」多层合成；
// 这里校验尾迹帧映射、全部贴图内嵌可解码，以及 exp1_just 帧表已改为 40 帧。
func TestDemoV334JustReflecSeq(t *testing.T) {
	if demoRFJrFxFrames != 124 {
		t.Fatalf("eff_justreflec 官方时间线应为 124 帧，实际 %d", demoRFJrFxFrames)
	}
	cases := []struct {
		side  chart.Side
		frame int
		want  string
		w, h  float32
		ok    bool
	}{
		{chart.SideRed, 0, "rf/ef_jr_a_00", 207, 414, true},
		{chart.SideBlue, 0, "rf/ef_jr_b_00", 207, 414, true},
		{chart.SideRed, 3, "rf/ef_jr_a_00", 207, 414, true},
		{chart.SideRed, 4, "rf/ef_jr_a_01", 207, 414, true},
		{chart.SideBlue, 4, "rf/ef_jr_b_01", 207, 414, true},
		{chart.SideRed, 120, "rf/ef_jr_a_30", 207, 414, true},
		{chart.SideBlue, 123, "rf/ef_jr_b_30", 207, 414, true},
		{chart.SideRed, 124, "", 0, 0, false},
		{chart.SideRed, -1, "", 0, 0, false},
	}
	for _, tc := range cases {
		got, w, h, ok := demoRFJrTail(tc.side, tc.frame)
		if got != tc.want || w != tc.w || h != tc.h || ok != tc.ok {
			t.Fatalf("demoRFJrTail(%v,%d) = (%q,%v,%v,%v) want (%q,%v,%v,%v)",
				tc.side, tc.frame, got, w, h, ok, tc.want, tc.w, tc.h, tc.ok)
		}
		if got == "" {
			continue
		}
		data, err := assets.Read(got + ".png")
		if err != nil {
			t.Fatalf("缺少内嵌贴图 %s.png：%v", got, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Dx() == 0 {
			t.Fatalf("%s.png 解码失败：%v", got, err)
		}
	}
	// 红/蓝两套共用的 62 张 ef_jr_a/b 贴图 + 2 张头弧 + 2 张环都要在。
	for _, c := range []string{"a", "b"} {
		for i := 0; i < 31; i++ {
			name := "rf/ef_jr_" + c + "_" + pad2(i)
			if _, err := assets.Read(name + ".png"); err != nil {
				t.Fatalf("缺少内嵌贴图 %s.png：%v", name, err)
			}
		}
	}
	for _, n := range []string{"rf/eff_just_head_red", "rf/eff_just_head_blue", "rf/eff_loop_31", "rf/eff_loop_32", "rf/ef_jc_ring", "rf/bomdef_31"} {
		if _, err := assets.Read(n + ".png"); err != nil {
			t.Fatalf("缺少内嵌贴图 %s.png：%v", n, err)
		}
	}
	// 官方 exp1_just 40 帧：第 0 帧即主爆炸 bomdef_00。
	if len(demoRFHitFxOrder) != demoRFHitFxFrames || demoRFHitFxOrder[0] != 0 {
		t.Fatalf("exp1_just 应为 40 帧且第 0 帧为 bomdef_00：%v", demoRFHitFxOrder)
	}
}