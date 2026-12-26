package ui

import (
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
)

// TestDemoV330LongNoteFillAssets 校验 6 代长按头/尾的官方底填充层（long_*_bg_*）与
// 环/帽层都已入库，且 demo/编辑器映射到正确贴图。
func TestDemoV330LongNoteFillAssets(t *testing.T) {
	need := []string{
		"long_head_bg_red", "long_head_bg_blue", "long_head_bg_top",
		"long_tail_bg_red", "long_tail_bg_blue", "long_tail_bg_top",
		"long_head_red", "long_head_blue", "long_head_top_red", "long_head_top_blue",
		"long_tail_red", "long_tail_blue", "long_tail_top",
	}
	for _, n := range need {
		if _, err := assets.Read("rf/" + n + ".png"); err != nil {
			t.Fatalf("缺少 rf/%s.png: %v", n, err)
		}
	}
	redBottom := &demoObj{kind: demoObjLong, side: chart.SideRed}
	blueBottom := &demoObj{kind: demoObjLong, side: chart.SideBlue}
	redTop := &demoObj{kind: demoObjLong, side: chart.SideRed, top: true}
	blueTop := &demoObj{kind: demoObjLong, side: chart.SideBlue, top: true}
	// v3.81：官方 hold.rs 的 parts.fill（long_head_bg_*）对红/蓝/上排都绘制，
	// 用来盖住光带在头部处的平直截断边（旧版蓝侧不画导致缺口）。
	if got := demoRFLongHeadBgAsset(redBottom); got != "rf/long_head_bg_red" {
		t.Fatalf("红下排长按头底 = %s", got)
	}
	if got := demoRFLongHeadBgAsset(redTop); got != "rf/long_head_bg_top" {
		t.Fatalf("红上排长按头底 = %s", got)
	}
	if got := demoRFLongHeadBgAsset(blueBottom); got != "rf/long_head_bg_blue" {
		t.Fatalf("蓝下排长按头底 = %s", got)
	}
	if got := demoRFLongHeadBgAsset(blueTop); got != "rf/long_head_bg_top" {
		t.Fatalf("蓝上排长按头底 = %s", got)
	}
	if got := demoRFLongHeadBgAsset(&demoObj{kind: demoObjNote}); got != "" {
		t.Fatalf("普通音符不应有长按头底: %s", got)
	}
	if got := demoRFLongTailBgAsset(redBottom); got != "rf/long_tail_bg_red" {
		t.Fatalf("红下排长按尾底 = %s", got)
	}
	if got := demoRFLongTailBgAsset(blueTop); got != "rf/long_tail_bg_top" {
		t.Fatalf("蓝上排长按尾底 = %s", got)
	}
}

// TestDemoV330TouchFxAssets 校验 6 代触点光效：eff_just_{red,blue}_00..02 6 张星芒
// （v3.31 起不再把 eff_loop 当触点循环）、触点透明度/抖动参数；BigBang 主特效 29 帧。
func TestDemoV330TouchFxAssets(t *testing.T) {
	// CTouchEffectManager：alpha 0x50 起每帧 −3（60fps），≈0.444s 归零；抖动 ±18
	if a := demoRFTouchSparkOpacity(0); a < 0.31 || a > 0.32 {
		t.Fatalf("触点星芒初值 alpha = %v want ≈0.314", a)
	}
	if a := demoRFTouchSparkOpacity(demoRFTouchSparkLife + 0.001); a != 0 {
		t.Fatalf("触点星芒 %.3fs 后应归零，实际 %v", demoRFTouchSparkLife, a)
	}
	if demoRFTouchSparkLife < 0.43 || demoRFTouchSparkLife > 0.46 {
		t.Fatalf("触点星芒寿命 = %v want ≈0.444s", demoRFTouchSparkLife)
	}
	if demoRFTouchSparkUX != 72 {
		t.Fatalf("触点星芒尺寸 = %v want 72", demoRFTouchSparkUX)
	}
	jx, jy := demoRFTouchJitter(1)
	if jx < -18 || jx > 18 || jy < -18 || jy > 18 {
		t.Fatalf("触点抖动越界: (%v,%v)", jx, jy)
	}
	for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
		col := "red"
		if side == chart.SideBlue {
			col = "blue"
		}
		for v := 0; v < 3; v++ {
			n := "eff_just_" + col + "_" + pad2(v)
			if _, err := assets.Read("rf/" + n + ".png"); err != nil {
				t.Fatalf("缺少触点星芒 rf/%s.png: %v", n, err)
			}
			if got := demoRFTouchSparkAsset(side, v); got != "rf/"+n {
				t.Fatalf("触点星芒映射 = %s want rf/%s", got, "rf/"+n)
			}
		}
		if got := demoRFTouchSparkAsset(side, 3); got != demoRFTouchSparkAsset(side, 0) {
			t.Fatalf("触点星芒变体应循环: %s", got)
		}
	}
	// 长按尾光
	for _, n := range []string{"eff_long_tail_red", "eff_long_tail_blue", "eff_long_tail_switch"} {
		if _, err := assets.Read("rf/" + n + ".png"); err != nil {
			t.Fatalf("缺少长按尾光 rf/%s.png: %v", n, err)
		}
	}
	// BigBang exp1_bigbang
	if len(demoRFBigBangExpSeq) != 29 {
		t.Fatalf("exp1_bigbang 帧数 = %d want 29", len(demoRFBigBangExpSeq))
	}
	if _, ok := demoRFBigBangExpAsset(0); ok {
		t.Fatalf("第 0 帧应为空帧")
	}
	for i, fr := range demoRFBigBangExpSeq {
		if fr.asset == "" {
			continue
		}
		age := (float64(i) + 0.5) / demoRFBigBangExpFPS
		got, ok := demoRFBigBangExpAsset(age)
		if !ok || got != fr {
			t.Fatalf("第 %d 帧 = %+v ok=%v want %+v", i, got, ok, fr)
		}
		if _, err := assets.Read(fr.asset + ".png"); err != nil {
			t.Fatalf("缺少 exp1_bigbang 贴图 %s.png: %v", fr.asset, err)
		}
	}
	beam := demoRFBigBangExpSeq[12]
	if beam.asset != "rf/eff_line_00" || beam.w != 100 || beam.h != 450 {
		t.Fatalf("exp1_bigbang 金色光柱帧 = %+v", beam)
	}
	if demoRFBigBangExpSeq[13].asset != "rf/fullcombo_eff_red" || demoRFBigBangExpSeq[13].w != 64 || demoRFBigBangExpSeq[13].h != 106 {
		t.Fatalf("exp1_bigbang 火焰柱帧 = %+v", demoRFBigBangExpSeq[13])
	}
	if demoRFBigBangExpSeq[28].asset != "rf/ef" || demoRFBigBangExpSeq[28].w != 320 || demoRFBigBangExpSeq[28].h != 240 {
		t.Fatalf("exp1_bigbang 星芒帧 = %+v", demoRFBigBangExpSeq[28])
	}
}
