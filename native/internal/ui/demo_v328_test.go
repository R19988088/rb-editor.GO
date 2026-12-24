package ui

import (
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
)

// TestDemoV328SkinToggle 校验自动演奏顶栏「经典 / 悠久」皮肤切换：默认悠久、布局在顶栏内且
// 不与暂停按钮重叠、点击可来回切换。
func TestDemoV328SkinToggle(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Difficulty = chart.Basic
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "bb", Side: chart.SideRed, Lane: 0, Time: 2000, Kind: chart.KindBigBang},
	}
	d := a.buildDemo()
	a.demo = d
	if d.skin != demoSkinReflesia {
		t.Fatalf("默认皮肤应为悠久(6 代)，实际 %v", d.skin)
	}
	L := a.demoLayoutNow()
	r0, r1 := L.skinBtns[0], L.skinBtns[1]
	if r0.w() <= 20 || r0.h() <= 10 || r1.w() <= 20 || r1.h() <= 10 {
		t.Fatalf("皮肤切换按钮尺寸异常: %+v %+v", r0, r1)
	}
	if r0.L < 0 || r1.R > L.pauseBtn.L+0.01 || r0.T < 0 || r0.B > L.topH {
		t.Fatalf("皮肤切换应位于顶栏且不压暂停按钮: skin=%+v,%+v pause=%+v topH=%v", r0, r1, L.pauseBtn, L.topH)
	}
	if !r0.contains(r0.L+r0.w()/2, r0.T+r0.h()/2) || r0.contains(r1.L+r1.w()/2, r1.T+r1.h()/2) {
		t.Fatal("皮肤切换两段命中区应互不重叠")
	}

	a.demoMouseMove(r0.L+r0.w()/2, r0.T+r0.h()/2)
	if !d.hoverSkin[0] || d.hoverSkin[1] {
		t.Fatalf("经典按钮 hover 状态错误: %+v", d.hoverSkin)
	}
	a.demoMouseDown(r0.L+r0.w()/2, r0.T+r0.h()/2)
	if d.skin != demoSkinClassic {
		t.Fatalf("点击经典应切到经典皮肤: %v", d.skin)
	}
	a.demoMouseDown(r1.L+r1.w()/2, r1.T+r1.h()/2)
	if d.skin != demoSkinReflesia {
		t.Fatalf("点击悠久应切回悠久皮肤: %v", d.skin)
	}
}

// TestDemoV328BigBangOnlyReflesia 校验 BigBang 只在悠久皮肤触发震屏/显示官方命中特效；经典皮肤不显示。
func TestDemoV328BigBangOnlyReflesia(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Difficulty = chart.Basic
	a.State.Notes = []chart.MNote{
		{ID: "bb1", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindBigBang},
		{ID: "bb2", Side: chart.SideRed, Lane: 3, Time: 2000, Kind: chart.KindBigBang},
	}
	d := a.buildDemo()
	a.demo = d
	a.setDemoSkin(demoSkinClassic)
	d.hitIdx = 0
	d.fx = d.fx[:0]
	d.animT = 0.10
	d.now = 1000
	d.shakeT = -10
	a.demoAdvanceHits()
	if d.shakeT >= 0 {
		t.Fatalf("经典皮肤下 BigBang 不应触发震屏: shakeT=%v", d.shakeT)
	}
	if len(d.fx) != 1 || !d.fx[0].bigbang || !d.fx[0].reflesia {
		t.Fatalf("BigBang 命中事件应带 reflesia 标记供经典皮肤过滤: %+v", d.fx)
	}
	a.setDemoSkin(demoSkinReflesia)
	d.animT = 0.20
	d.now = 2000
	a.demoAdvanceHits()
	if d.shakeT != 0.20 {
		t.Fatalf("悠久皮肤下 BigBang 应触发震屏: shakeT=%v", d.shakeT)
	}
	// 切回经典：未播完的悠久专属特效（含震屏）立即清除。
	a.setDemoSkin(demoSkinClassic)
	if d.shakeT >= 0 {
		t.Fatalf("切回经典应清除震屏: shakeT=%v", d.shakeT)
	}
	for _, f := range d.fx {
		if f.reflesia || f.bigbang {
			t.Fatalf("切回经典应过滤悠久专属特效: %+v", d.fx)
		}
	}
}

// TestDemoV328RFNoteAssets 校验悠久皮肤常规音符/长按/背景/TOP 辅助贴图的 6 代映射均存在。
func TestDemoV328RFNoteAssets(t *testing.T) {
	cases := []struct {
		o    demoObj
		want string
	}{
		{demoObj{kind: demoObjNote, side: chart.SideRed}, "rf/obj_normal_red"},
		{demoObj{kind: demoObjNote, side: chart.SideBlue}, "rf/obj_normal_blue"},
		{demoObj{kind: demoObjNote, side: chart.SideRed, top: true}, "rf/obj_top_red"},
		{demoObj{kind: demoObjNote, side: chart.SideBlue, jreflec: true}, "rf/obj_gold_blue"},
		// v3.32：按 DLL mismatch 规则——红（匹配）长按头 = long_head_* / long_head_top_red + bg；蓝（不匹配）= obj_* 全圆徽章
		{demoObj{kind: demoObjLong, side: chart.SideRed}, "rf/long_head_red"},
		{demoObj{kind: demoObjLong, side: chart.SideRed, top: true}, "rf/long_head_top_red"},
		{demoObj{kind: demoObjLong, side: chart.SideBlue}, "rf/obj_normal_blue"},
		{demoObj{kind: demoObjLong, side: chart.SideBlue, top: true}, "rf/obj_top_blue"},
	}
	for _, tc := range cases {
		if got := demoRFNoteAsset(&tc.o); got != tc.want {
			t.Fatalf("demoRFNoteAsset=%q want %q", got, tc.want)
		}
		if _, err := assets.Read(tc.want + ".png"); err != nil {
			t.Fatalf("缺少内嵌素材 %s: %v", tc.want, err)
		}
	}
	for _, n := range []string{"rf/long_body_red", "rf/long_body_blue", "rf/long_body_top",
		"rf/long_tail_red", "rf/long_tail_blue", "rf/long_tail_top",
		"rf/eff_douji_normal", "rf/top_assist_bg", "rf/top_assist_line", "rf/gmbg_00"} {
		if _, err := assets.Read(n + ".png"); err != nil {
			t.Fatalf("缺少内嵌素材 %s: %v", n, err)
		}
	}
	if demoRFNoteSizeUX != 72 || demoRFLongWUX != 92 {
		t.Fatalf("6 代尺寸口径错误: note=%v longW=%v", demoRFNoteSizeUX, demoRFLongWUX)
	}
}
