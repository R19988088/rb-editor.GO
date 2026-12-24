package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV349ReflesiaGeometry 校验悠久（6 代）官方 768×1360 场地映射：
// 1P 判定线 y=1098、入场线 276、上排落点 871；主轨 96..672、上排 128/384/640；
// 2P 翻转后判定线 y=204、上排落点 431，屏幕 x 镜像。
func TestDemoV349ReflesiaGeometry(t *testing.T) {
	const areaX, areaY, w, h = float32(0), float32(0), float32(768), float32(1360)
	v := makeDemoReflesiaCourtView(chart.SideRed, areaX, areaY, w, h, false)
	if !v.valid() || !v.reflesia {
		t.Fatalf("悠久 view 无效: %+v", v)
	}
	u := float64(v.rfUnit())
	if math.Abs(u-1) > 1e-9 {
		t.Fatalf("768 宽下 rfUnit=%v want 1", u)
	}
	if math.Abs(float64(v.lineY(1))-1098) > 1e-3 {
		t.Fatalf("1P 判定线 y=%v want 1098", v.lineY(1))
	}
	if math.Abs(float64(v.lineY(demoYStart))-276) > 1e-3 {
		t.Fatalf("1P 入场线 y=%v want 276", v.lineY(demoYStart))
	}
	if math.Abs(float64(v.lineY(demoRFTopYCourt))-871) > 1e-3 {
		t.Fatalf("1P 上排落点 y=%v want 871", v.lineY(demoRFTopYCourt))
	}
	for i, lx := range demoRFMainX {
		x, _ := v.pt(lx, 1)
		if math.Abs(float64(x)-(96+96*float64(i))) > 1e-3 {
			t.Fatalf("主轨 %d x=%v want %d", i, x, 96+96*i)
		}
	}
	for i, tx := range demoRFTopX {
		x, _ := v.pt(tx, demoRFTopYCourt)
		if math.Abs(float64(x)-[]float64{128, 384, 640}[i]) > 1e-3 {
			t.Fatalf("上排轨 %d x=%v", i, x)
		}
	}

	// 2P 上方（翻转）
	fv := makeDemoReflesiaCourtView(chart.SideBlue, areaX, areaY, w, h, true)
	if math.Abs(float64(fv.lineY(1))-204) > 1e-3 {
		t.Fatalf("2P 判定线 y=%v want 204", fv.lineY(1))
	}
	if math.Abs(float64(fv.lineY(demoRFTopYCourt))-431) > 1e-3 {
		t.Fatalf("2P 上排落点 y=%v want 431", fv.lineY(demoRFTopYCourt))
	}
	fx, _ := fv.pt(demoRFMainX[0], 1) // 左轨 → 屏幕右侧
	if math.Abs(float64(fx)-(768-96)) > 1e-3 {
		t.Fatalf("2P 翻转后主轨 0 屏幕 x=%v want 672", fx)
	}
}

// TestDemoV349LayoutModeSwitch 校验经典皮肤保持 5 代 640×1024 场地，悠久皮肤走 768×1360，
// 且切换皮肤后演奏进度保留。
func TestDemoV349LayoutModeSwitch(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Notes = []chart.MNote{
		{ID: "n1", Side: chart.SideRed, Lane: 0, Time: 1000, Kind: chart.KindNote},
		{ID: "n2", Side: chart.SideRed, Lane: 6, Time: 5000, Kind: chart.KindNote},
	}
	d := a.buildDemo()
	a.demo = d
	if !d.isReflesia() || !d.geoReflesia {
		t.Fatalf("默认应为悠久几何")
	}
	L := a.demoLayoutNow()
	if !L.courtR.reflesia {
		t.Fatalf("悠久布局应使用 768×1360 官方 view")
	}
	ratio := (L.courtR.boxR - L.courtR.boxL) / (L.courtR.boxB - L.courtR.boxT)
	if math.Abs(float64(ratio)-768.0/1360.0) > 1e-4 {
		t.Fatalf("悠久场地宽高比=%v want 768/1360", ratio)
	}
	if math.Abs(d.lanes.main[2]-demoRFMainX[2]) > 1e-12 || math.Abs(d.lanes.top[2]-demoRFTopX[2]) > 1e-12 {
		t.Fatalf("悠久演示应使用官方轨位表: main=%v top=%v", d.lanes.main, d.lanes.top)
	}

	// 切到经典：保持同一 *demoState 指针，几何回到 5 代 640×1024，进度保留。
	d.now = 1200
	a.setDemoSkin(demoSkinClassic)
	if a.demo != d {
		t.Fatalf("切皮肤后 demoState 指针应保持")
	}
	if d.skin != demoSkinClassic || d.geoReflesia {
		t.Fatalf("切经典失败: skin=%v geo=%v", d.skin, d.geoReflesia)
	}
	Lc := a.demoLayoutNow()
	if Lc.courtR.reflesia {
		t.Fatalf("经典布局不应用悠久官方 view")
	}
	if math.Abs(d.now-1200) > 1e-6 {
		t.Fatalf("切皮肤后进度应保留: now=%v", d.now)
	}
	// 切回悠久
	a.setDemoSkin(demoSkinReflesia)
	if !d.geoReflesia || !d.isReflesia() {
		t.Fatalf("切回悠久失败")
	}
	if math.Abs(d.now-1200) > 1e-6 {
		t.Fatalf("切回后进度应保留: now=%v", d.now)
	}
}

// TestDemoV349RFUnit 校验 rfUnit 口径：悠久 = runX/768，经典/手搭 = runX/640。
func TestDemoV349RFUnit(t *testing.T) {
	rv := makeDemoReflesiaCourtView(chart.SideRed, 0, 0, 384, 680, false)
	if math.Abs(float64(rv.rfUnit()-0.5)) > 1e-6 {
		t.Fatalf("悠久 rfUnit=%v want 0.5", rv.rfUnit())
	}
	if math.Abs(float64(rv.rfUnit()*demoRFNotePx)-36) > 1e-3 {
		t.Fatalf("悠久音符直径=%v want 36px（屏宽 9.375%%）", rv.rfUnit()*demoRFNotePx)
	}
	cv := demoCourtView{x0: 0, dx: 640, boxL: 0, boxR: 640}
	if math.Abs(float64(cv.rfUnit()-1)) > 1e-6 {
		t.Fatalf("经典 view rfUnit=%v want 1", cv.rfUnit())
	}
}

// TestDemoV349OfficialHudAssets 校验官方 6 代 HUD 用到的贴图全部内嵌。
func TestDemoV349OfficialHudAssets(t *testing.T) {
	a := newFixTestApp(t)
	if a.r == nil {
		t.Skip("无渲染器")
	}
	need := []string{
		"rf/cl_gauge_base_you", "rf/cl_gauge_base_rival", "rf/cl_gauge_line", "rf/cl_gauge",
		"rf/score_you_red", "rf/score_you_blue", "rf/score_rival_red", "rf/score_rival_blue",
		"rf/combo_big_yellow", "rf/combo_small_white",
		"rf/jr_gauge_tubu_red", "rf/jr_gauge_tubu_blue",
		"rf/cl_gauge_ar_per_white",
	}
	for _, n := range []string{"just", "great", "good", "keep", "miss"} {
		need = append(need, "rf/cl_gauge_judge_"+n)
	}
	for i := 0; i < 10; i++ {
		p := pad2(i)
		need = append(need,
			"rf/score_as_small_red_"+p, "rf/score_as_small_blue_"+p,
			"rf/combo_big_as_yellow_"+p, "rf/combo_small_as_white_"+p,
			"rf/cl_gauge_judge_as_"+p,
			"rf/cl_gauge_ar_as_white_"+p, "rf/cl_gauge_ars_as_white_"+p,
		)
	}
	for _, id := range need {
		if !a.r.HasImage(id) {
			t.Fatalf("官方 HUD 素材缺失: %s", id)
		}
	}
}

// TestDemoV349KeepStatSeparate 校验 KEEP（长按尾 Just）单独计入 Keep，不再混进 JUST 行。
func TestDemoV349KeepStatSeparate(t *testing.T) {
	hits := []demoHitEv{
		{t: 0, x: 0.5, y: 1, side: chart.SideRed, judge: demoJudgeJust},
		{t: 100, x: 0.5, y: 1, side: chart.SideRed, judge: demoJudgeJust, keep: true},
	}
	st := demoHudStatsAt(hits, 2, false, "Basic")
	if st.Keep[0] != 1 {
		t.Fatalf("Keep=%d want 1", st.Keep[0])
	}
	if st.Judges[0][demoJudgeJust] != 1 {
		t.Fatalf("Judges[Just]=%d want 1（keep 不应计入 JUST 行）", st.Judges[0][demoJudgeJust])
	}
	if st.Hits[0] != 2 {
		t.Fatalf("Hits=%d want 2", st.Hits[0])
	}
	// KEEP 仍是有效命中：CLEAR GAUGE 按满权重计
	if math.Abs(st.Gauge[0]-100) > 1e-9 {
		t.Fatalf("Gauge=%v want 100", st.Gauge[0])
	}
}