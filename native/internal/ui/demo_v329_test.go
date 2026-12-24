package ui

import (
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV329RFHitFxNativeSize 校验悠久命中爆炸按官方 exp1_just 原生四边形尺寸绘制，
// 不再把各帧不同高宽比（220×220 / 220×300 / 150×230 …）统一拉成正方形。
// v3.48：按 6 代官方 afp 时间线校正为 40 帧（主爆炸 bomdef_00..29 占第 0..29 帧，30..39 帧主爆炸已结束；
// 另有两根常驻子层 bomdef_31 向上光柱见 TestDemoV348HitColumns）。
func TestDemoV329RFHitFxNativeSize(t *testing.T) {
	if len(demoRFHitFxOrder) != demoRFHitFxFrames || demoRFHitFxFrames != 40 || len(demoRFHitFxSizeUX) != 30 {
		t.Fatalf("exp1_just 帧表长度错误: frames=%d order=%d size=%d", demoRFHitFxFrames, len(demoRFHitFxOrder), len(demoRFHitFxSizeUX))
	}
	for i := 0; i < 30; i++ {
		if demoRFHitFxOrder[i] != i {
			t.Fatalf("exp1_just 第 %d 帧应为主爆炸 bomdef_%02d，实际 %d", i, i, demoRFHitFxOrder[i])
		}
	}
	for i := 30; i < demoRFHitFxFrames; i++ {
		if demoRFHitFxOrder[i] != -1 {
			t.Fatalf("exp1_just 第 %d 帧主爆炸应已结束(-1)，实际 %d", i, demoRFHitFxOrder[i])
		}
	}
	// 关键帧原生尺寸与官方 bbox 对照。
	want := map[int][2]float32{
		0:  {220, 220}, // bomdef_00
		1:  {220, 300}, // bomdef_01
		10: {150, 230}, // bomdef_10
		29: {80, 120},  // bomdef_29
	}
	for i, sz := range want {
		if demoRFHitFxSizeUX[i] != sz {
			t.Fatalf("bomdef_%02d 尺寸=%v want %v", i, demoRFHitFxSizeUX[i], sz)
		}
	}
	// 逐帧检查尺寸非零，且高宽比随帧变化（至少存在非正方形帧）。
	sawTall := false
	for i, sz := range demoRFHitFxSizeUX {
		if sz[0] <= 0 || sz[1] <= 0 {
			t.Fatalf("bomdef_%02d 尺寸非法: %v", i, sz)
		}
		if sz[1] > sz[0] {
			sawTall = true
		}
	}
	if !sawTall {
		t.Fatal("bomdef 各帧应按原生高宽比绘制，不应全部为正方形")
	}
	// age → 贴图映射按官方 40 帧：第 0..29 帧 bomdef_00..29，30..39 帧序列内但无主爆炸贴图。
	if got, ok := demoRFHitFxAsset(0); !ok || got != "rf/bomdef_00" {
		t.Fatalf("age=0 应为 bomdef_00，实际 %q ok=%v", got, ok)
	}
	if got, ok := demoRFHitFxAsset(1.5 / demoRFHitFxFPS); !ok || got != "rf/bomdef_01" {
		t.Fatalf("第 1 帧应为 bomdef_01，实际 %q ok=%v", got, ok)
	}
	if got, ok := demoRFHitFxAsset(29.5 / demoRFHitFxFPS); !ok || got != "rf/bomdef_29" {
		t.Fatalf("第 29 帧应为 bomdef_29，实际 %q ok=%v", got, ok)
	}
	if got, ok := demoRFHitFxAsset(30.0 / demoRFHitFxFPS); !ok || got != "" {
		t.Fatalf("第 30 帧应为序列内无主爆炸 (\"\",true)，实际 %q ok=%v", got, ok)
	}
	if got, ok := demoRFHitFxAsset(40.0 / demoRFHitFxFPS); ok {
		t.Fatalf("40/60s 应已出序列，实际 %q ok=%v", got, ok)
	}
}

// TestEditorSkinToggle 校验编辑页顶栏「经典 / 悠久」切换：几何位于难度页签左侧、点击可切换且与演示皮肤双向同步。
func TestEditorSkinToggle(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	g := a.menuBarGeom(c)
	if g.skinContainer.R > g.tabContainer.L+0.01 {
		t.Fatalf("皮肤切换容器应紧邻难度页签左侧且不重叠: skin=%+v tabs=%+v", g.skinContainer, g.tabContainer)
	}
	if g.skinContainer.L < g.github.R {
		t.Fatalf("皮肤切换容器不应压住 Github 按钮: skin=%+v github=%+v", g.skinContainer, g.github)
	}
	for i, r := range g.skinBtns {
		if r.w() < 30 || r.h() < 14 {
			t.Fatalf("皮肤切换按钮 %d 尺寸异常: %+v (c.w=%v)", i, r, c.w)
		}
		t.Logf("skinBtn[%d] = %+v", i, r)
	}
	if g.skinBtns[0].L < g.skinContainer.L || g.skinBtns[1].R > g.skinContainer.R ||
		g.skinBtns[0].R > g.skinBtns[1].L {
		t.Fatalf("皮肤切换按钮越界或重叠: cont=%+v btns=%+v", g.skinContainer, g.skinBtns)
	}
	// 默认悠久；点「经典」→ Classic；点「悠久」→ Reflesia。
	if a.editorSkin != demoSkinReflesia {
		t.Fatalf("编辑器默认皮肤应为悠久，实际 %v", a.editorSkin)
	}
	a.editorSkinHoverBtn = 0
	a.MouseMove(g.skinBtns[0].L+g.skinBtns[0].w()/2, g.skinBtns[0].T+g.skinBtns[0].h()/2)
	if a.editorSkinHoverBtn != 1 {
		t.Fatalf("悬停经典按钮应置 hover=1，实际 %d", a.editorSkinHoverBtn)
	}
	a.MouseDown(g.skinBtns[0].L+g.skinBtns[0].w()/2, g.skinBtns[0].T+g.skinBtns[0].h()/2, 0, 0)
	if a.editorSkin != demoSkinClassic {
		t.Fatalf("点击经典应切到经典皮肤，实际 %v", a.editorSkin)
	}
	a.MouseDown(g.skinBtns[1].L+g.skinBtns[1].w()/2, g.skinBtns[1].T+g.skinBtns[1].h()/2, 0, 0)
	if a.editorSkin != demoSkinReflesia {
		t.Fatalf("点击悠久应切回悠久皮肤，实际 %v", a.editorSkin)
	}
	// 进入演示应继承当前编辑页皮肤；演示中切换同步回编辑页。
	a.MouseDown(g.skinBtns[0].L+g.skinBtns[0].w()/2, g.skinBtns[0].T+g.skinBtns[0].h()/2, 0, 0)
	a.State.Difficulty = chart.Basic
	d := a.buildDemo()
	if d.skin != demoSkinClassic {
		t.Fatalf("演示应继承编辑器经典皮肤，实际 %v", d.skin)
	}
	a.demo = d
	a.setDemoSkin(demoSkinReflesia)
	if a.editorSkin != demoSkinReflesia {
		t.Fatalf("演示切回悠久应同步编辑器皮肤，实际 %v", a.editorSkin)
	}
}

// TestEditorRFNoteAssets 校验编辑页悠久皮肤的音符 / 长按 / slide 使用 6 代官方素材，经典皮肤回退旧 parts。
func TestEditorRFNoteAssets(t *testing.T) {
	tr, fa := true, false
	cases := []struct {
		n    chart.MNote
		want string
	}{
		{chart.MNote{Side: chart.SideRed, Kind: chart.KindNote}, "rf/obj_normal_red"},
		{chart.MNote{Side: chart.SideBlue, Kind: chart.KindNote}, "rf/obj_normal_blue"},
		{chart.MNote{Side: chart.SideRed, Kind: chart.KindNote, Top: &tr}, "rf/obj_top_red"},
		{chart.MNote{Side: chart.SideBlue, Kind: chart.KindNote, JustReflec: &tr}, "rf/obj_gold_blue"},
		{chart.MNote{Side: chart.SideBlue, Kind: chart.KindNote, Vo: &tr}, "rf/obj_normal_blue"},
		{chart.MNote{Side: chart.SideRed, Kind: chart.KindNote, Plain: &tr}, "rf/obj_normal_red"},
		{chart.MNote{Side: chart.SideRed, Kind: chart.KindNote, Top: &fa}, "rf/obj_normal_red"},
	}
	for _, tc := range cases {
		n := tc.n
		if got, _ := editorRFNoteAsset(&n, false); got != tc.want {
			t.Fatalf("editorRFNoteAsset(side=%v top=%v jr=%v vo=%v)=%q want %q", n.Side, n.Top, n.IsJustReflec(), n.IsVo(), got, tc.want)
		}
	}
	// 非上排目标落点：6 代官方绿色上指箭头。
	n := chart.MNote{Side: chart.SideRed, Kind: chart.KindNote}
	if got, _ := editorRFNoteAsset(&n, true); got != "rf/top_assist_line" {
		t.Fatalf("目标落点贴图=%q want rf/top_assist_line", got)
	}
	// 经典皮肤下 editorRefSkin 应为 false（走旧 parts 矢量/贴图路径）。
	a := newFixTestApp(t)
	a.editorSkin = demoSkinClassic
	if a.editorRefSkin() {
		t.Fatal("经典皮肤下 editorRefSkin 应返回 false")
	}
	a.editorSkin = demoSkinReflesia
	if !a.editorRefSkin() {
		t.Fatal("悠久皮肤下 editorRefSkin 应返回 true")
	}
}
