package ui

import (
	"bytes"
	"image/png"
	"math"
	"strings"
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
)

// TestDemoV327AssetsUpdated 校验内嵌 rf 素材已整体换成 6 代官方 note 素材包
// （「6代note参考用.7z」218 张 PNG；旧 IPA 8 张同名文件被 6 代新图覆盖）。
func TestDemoV327AssetsUpdated(t *testing.T) {
	rf := 0
	for _, n := range assets.Names() {
		if strings.HasPrefix(n, "rf/") && strings.HasSuffix(n, ".png") {
			rf++
		}
	}
	if rf != 618 {
		t.Fatalf("rf 内嵌 PNG 应为 6 代 gmobject 218 张 + gmbg_00 1 张 + v3.29 官方爆发/判定/连击/分数/gauge 素材 90 张 + v3.30 gmexp_00 exp1_bigbang 主特效 28 张 + v3.32 gmparts 场地判定线/TOP 目标圈 12 张 + v3.33 gmexp_effect 全套 99 张 + v3.36 gmparts 余下 170 张（HUD 数字/仪表/血条/受伤/危机等）= 618，实际 %d", rf)
	}
	dims := []struct {
		name string
		w, h int
	}{
		// v3.36：gmparts.ifs 余下 170 张（244/244 全量入库）代表尺寸。
		{"reflesia_life_gauge_you", 242, 20},
		{"reflesia_life_gauge_rival", 242, 20},
		{"reflesia_life_gauge_line", 534, 56},
		{"reflesia_gauge_base_you", 516, 66},
		{"hard_gauge", 422, 22},
		{"hard_gauge_line", 504, 22},
		{"damage_eff_red", 800, 142},
		{"danger_eff_00", 770, 102},
		{"danger_eff_02", 70, 944},
		{"danger_font", 306, 54},
		{"failed_base_00", 416, 1362},
		{"ready_text_00", 186, 152},
		{"ready_text_all_00", 444, 152},
		{"combo_big_as_white_00", 86, 108},
		{"combo_small_as_white_00", 30, 38},
		{"life_as_red_00", 76, 94},
		{"score_as_small_red_00", 46, 58},
		{"judge_just_00", 94, 42},
		{"judge_good", 118, 34},
		{"cl_gauge_ar_as_red_00", 14, 18},
		{"cl_gauge_ar_per_red", 26, 12},
		{"line_normal_red", 800, 14},
		{"line_top_red", 76, 14},
		{"obj_bigbang_big_red", 362, 74},
		{"obj_bigbang_big_blue", 362, 74},
		{"obj_bigbang_small_red", 242, 74},
		{"obj_bigbang_small_blue", 242, 74},
		{"swich_on", 74, 74},
		{"swich_off_00", 74, 74},
		{"swich_off_01", 74, 74},
		{"swich_long_body_on", 94, 314},
		{"swich_long_body_off", 94, 314},
		{"ef_jc_bigbang_00", 402, 102},
		{"ef_jc_bigbang_01", 402, 102},
		{"ef_jc_bigbang_02", 402, 102},
		{"ef_jc_bigbang_s_00", 282, 102},
		{"ef_jc_bigbang_s_01", 282, 102},
		{"ef_jc_bigbang_s_02", 282, 102},
		{"ef_jc_bigbang_or", 102, 102},
		{"ef_jc_ring", 90, 90},
		// 6 代整套里的其它音符/特效（本次全部入库，供后续接线）。
		{"obj_normal_red", 74, 74},
		{"obj_gold_blue", 74, 74},
		{"obj_top_red", 74, 74},
		{"long_body_red", 94, 314},
		{"long_head_top_red", 74, 74},
		{"eff_just_red_00", 42, 42},
		{"eff_douji_classic", 138, 138},
		{"eff_loop_00", 102, 102},
		{"eff_bt_00", 94, 32},
		{"ef_jr_a_00", 140, 140},
		{"eff_chain_red", 26, 48},
		{"top_assist_bg", 76, 202},
		{"gmbg_00", 386, 616},
		// v3.33：gmexp_effect.ifs 全套（exp_damage / exp_loop / 全连·EXC 演出）。
		{"exp_damage_00", 182, 182},
		{"exp_damage_13", 222, 222},
		{"bom_loop00", 102, 102},
		{"bom_eff_ring_01", 122, 122},
		{"bom_eff_ring_02", 182, 182},
		{"ef_tone_00", 172, 142},
		{"ef_tone_27", 386, 322},
		{"exc_text_00", 218, 144},
		{"fullcombo_text_00", 286, 192},
		{"full_ef_02", 48, 46},
		{"fullcombo_line_red", 74, 722},
		{"onpu_02", 394, 320},
	}
	for _, d := range dims {
		b, err := assets.Read("rf/" + d.name + ".png")
		if err != nil || len(b) < 32 {
			t.Fatalf("rf 素材未内嵌 %s: %v (%d B)", d.name, err, len(b))
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("解码 %s 失败: %v", d.name, err)
		}
		if cfg.Width != d.w || cfg.Height != d.h {
			t.Fatalf("%s 尺寸=%dx%d want %dx%d", d.name, cfg.Width, cfg.Height, d.w, d.h)
		}
	}
}

// TestDemoV327BigBangHitFxAsset 校验 6 代官方 BigBang 命中贴图选择、3 帧循环、尺寸对齐与透明度包络。
func TestDemoV327BigBangHitFxAsset(t *testing.T) {
	// v3.36：官方 afp 形状序 shape5(空)→shape10(_02)→shape13(_01)→shape16(_00)，播放序 02→01→00。
	wantBig := []string{"rf/ef_jc_bigbang_02", "rf/ef_jc_bigbang_01", "rf/ef_jc_bigbang_00"}
	wantSmall := []string{"rf/ef_jc_bigbang_s_02", "rf/ef_jc_bigbang_s_01", "rf/ef_jc_bigbang_s_00"}
	for i := 0; i < 3; i++ {
		if got := demoBigBangHitFxAsset(true, i); got != wantBig[i] {
			t.Fatalf("大 BigBang 第 %d 帧=%q want %q", i, got, wantBig[i])
		}
		if got := demoBigBangHitFxAsset(false, i); got != wantSmall[i] {
			t.Fatalf("小 BigBang 第 %d 帧=%q want %q", i, got, wantSmall[i])
		}
	}
	if got := demoBigBangHitFxAsset(true, 3); got != wantBig[0] {
		t.Fatalf("大 BigBang 帧应 3 帧循环: %q", got)
	}
	if got := demoBigBangHitFxAsset(false, -1); got != wantSmall[2] {
		t.Fatalf("负帧号应归一化到末帧: %q", got)
	}
	if demoBigBangHitFxFrame(0) != 0 || demoBigBangHitFxFrame(1.0/demoBigBangFxFPS) != 1 ||
		demoBigBangHitFxFrame(2.0/demoBigBangFxFPS) != 2 || demoBigBangHitFxFrame(3.0/demoBigBangFxFPS) != 0 {
		t.Fatalf("60fps 3 帧循环序号错误")
	}

	// 尺寸：与底图同中心，按 6 代官方留白对齐（402×102 ↔ 362×74、282×102 ↔ 242×74）。
	// v3.49：函数参数改为 768 宽口径 unit（640 宽下 unit=1）。
	const unit float32 = 1
	fw, fh := demoBigBangHitFxSize(unit, true)
	if math.Abs(float64(fw-360.0*402.0/362.0)) > 1e-4 || math.Abs(float64(fh-72.0*102.0/74.0)) > 1e-4 {
		t.Fatalf("大 BigBang 命中贴图尺寸=%v×%v", fw, fh)
	}
	sw, sh := demoBigBangHitFxSize(unit, false)
	if math.Abs(float64(sw-240.0*282.0/242.0)) > 1e-4 || math.Abs(float64(sh-fh)) > 1e-4 {
		t.Fatalf("小 BigBang 命中贴图尺寸=%v×%v want 高 %v", sw, sh, fh)
	}
	if fw <= 360 || sw <= 240 {
		t.Fatalf("描边闪光应比底图四周外扩: big=%v small=%v", fw, sw)
	}

	// 透明度包络：前 55% 满亮，之后线性淡出到 0。
	if a := demoBigBangHitFxAlpha(0); a != 1 {
		t.Fatalf("p=0 alpha=%v want 1", a)
	}
	if a := demoBigBangHitFxAlpha(0.55); a != 1 {
		t.Fatalf("p=0.55 alpha=%v want 1", a)
	}
	if a := demoBigBangHitFxAlpha(1); a != 0 {
		t.Fatalf("p=1 alpha=%v want 0", a)
	}
	if a := demoBigBangHitFxAlpha(0.775); math.Abs(float64(a-0.5)) > 1e-6 {
		t.Fatalf("p=0.775 alpha=%v want 0.5", a)
	}
	if a := demoBigBangHitFxAlpha(-0.1); a != 0 {
		t.Fatalf("p<0 alpha=%v want 0", a)
	}
	if a := demoBigBangHitFxAlpha(1.1); a != 0 {
		t.Fatalf("p>1 alpha=%v want 0", a)
	}
}

// TestDemoV327BigBangHitFxEvents 校验大/小 BigBang 命中事件带上形态标记，并在命中时生成
// 带 bigbang 标记的命中特效（普通音符不生成），同时仍触发震屏。
func TestDemoV327BigBangHitFxEvents(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Difficulty = chart.Basic
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 2, Time: 1000, Kind: chart.KindNote},
		{ID: "bbBig", Side: chart.SideRed, Lane: 0, Time: 2000, Kind: chart.KindBigBang},
		{ID: "bbSmall", Side: chart.SideBlue, Lane: 3, Time: 3000, Kind: chart.KindBigBang},
	}
	d := a.buildDemo()
	gotBig := map[string]bool{}
	for _, ev := range d.hits {
		if ev.bigbang {
			gotBig[d.notes[ev.noteIdx].id] = ev.bigbangBig
		}
	}
	if v, ok := gotBig["bbBig"]; !ok || !v {
		t.Fatalf("bbBig 事件应标记 bigbangBig=true: %+v", gotBig)
	}
	if v, ok := gotBig["bbSmall"]; !ok || v {
		t.Fatalf("bbSmall 事件应标记 bigbangBig=false: %+v", gotBig)
	}
	if _, ok := gotBig["n1"]; ok {
		t.Fatalf("普通音符不应标记 bigbang")
	}

	// 手工推进：普通 → 大 BigBang → 小 BigBang，检查 d.fx 上的标记与清理期限。
	d = &demoState{
		active: true, phase: demoPlaying, animT: 0, now: 0, hitIdx: 0, shakeT: -10, lastHitAnim: -10,
		hits: []demoHitEv{
			{t: 100, x: 0.5, y: 1, side: chart.SideRed, gold: true, noteIdx: -1},
			{t: 200, x: 180.0 / 640.0, y: 1, side: chart.SideRed, gold: true, noteIdx: -1, bigbang: true, bigbangBig: true},
			{t: 300, x: demoMainX[3], y: 1, side: chart.SideBlue, gold: true, noteIdx: -1, bigbang: true, bigbangBig: false},
		},
	}
	a.demo = d
	d.now, d.animT = 100, 0.10
	a.demoAdvanceHits()
	if len(d.fx) != 1 || d.fx[0].bigbang {
		t.Fatalf("普通命中不应生成 bigbang 特效: %+v", d.fx)
	}
	d.now, d.animT = 200, 0.20
	a.demoAdvanceHits()
	if len(d.fx) != 2 || !d.fx[1].bigbang || !d.fx[1].bigbangBig {
		t.Fatalf("大 BigBang 命中应生成大号命中描边特效: %+v", d.fx)
	}
	if d.shakeT != 0.20 {
		t.Fatalf("大 BigBang 命中仍应触发震屏: shakeT=%v", d.shakeT)
	}
	d.now, d.animT = 300, 0.30
	a.demoAdvanceHits()
	if len(d.fx) != 3 || !d.fx[2].bigbang || d.fx[2].bigbangBig {
		t.Fatalf("小 BigBang 命中应生成小号命中描边特效: %+v", d.fx)
	}
	// 超过 demoFxLife 的旧特效会被清理。
	d.animT = 0.30 + demoFxLife + 0.01
	a.demoAdvanceHits()
	if len(d.fx) != 0 {
		t.Fatalf("超时 BigBang 命中特效应清理: %+v", d.fx)
	}
}

// TestDemoV327SwitchGeom 校验 6 代 Switch 尺寸口径：72 圆钮、92 画布宽（可视光条 74 与圆钮同宽）。
func TestDemoV327SwitchGeom(t *testing.T) {
	if demoSwitchHeadUX != 72 || demoSwitchBodyFrameUX != 92 {
		t.Fatalf("6 代 Switch 尺寸口径变化: head=%v body=%v", demoSwitchHeadUX, demoSwitchBodyFrameUX)
	}
	// 94px 画布中可视光条 74px → 画布宽 92 时可视宽 = 92×74/94 ≈ 72.43，与 72 圆钮对齐（差 ≤0.5u）。
	vis := float64(demoSwitchBodyFrameUX) * 74.0 / 94.0
	if math.Abs(vis-float64(demoSwitchHeadUX)) > 0.5 {
		t.Fatalf("Switch 可视光条宽=%v 与圆钮 72 不对齐", vis)
	}
}
