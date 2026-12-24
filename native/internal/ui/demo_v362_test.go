package ui

import (
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// v3.62：经典判定线渐变 + 悠久官方结算画面（素材/规则/时序/几何）回归测试。

func TestDemoV362ClassicJudgmentStopsOverEight(t *testing.T) {
	stops := demoJudgmentStops(0.0784, 0.7843, 1.0, 0.8)
	if len(stops) != 59 {
		t.Fatalf("经典判定线应生成 59 个 shader 采样色标，实际 %d", len(stops))
	}
	if len(stops) <= 8 {
		t.Fatalf("经典判定线色标数必须 >8 才会走 FillLinearGradient 直连路径（当前实现已支持）")
	}
}

func TestDemoV362ResultAssetsEmbedded(t *testing.T) {
	names := []string{
		"r6/bg/bg_00.png",
		"r6/result/result_base_03.png",
		"r6/result/clear_font_all.png",
		"r6/result/failed_font_all.png",
		"r6/result/sc_newrecord_00.png",
		"r6/result/sc_ti_just_03.png",
		"r6/result/sc_ti_jr_03.png",
		"r6/result/main_decide_bt_base.png",
		"r6/result/main_decide_bt_base_sdw.png",
		"r6/result/main_decide_bt_text_00.png",
		"r6/music/main_base.png",
		"r6/music/main_kazari_ball_b.png",
		"r6/music/main_mj_base_b.png",
		"r6/music/main_dif_select.png",
		"r6/anim/clear_00.json",
		"r6/anim/failed_00.json",
	}
	for i := 0; i < 7; i++ {
		names = append(names, "r6/result/result_rank_l_"+twoDigits(i)+".png")
	}
	for i := 0; i < 10; i++ {
		names = append(names, "r6/result/result_sc_"+twoDigits(i)+".png")
	}
	for i := 0; i < 11; i++ {
		names = append(names, "r6/result/bpm_as_"+twoDigits(i)+".png")
	}
	for _, kind := range []string{"clear", "failed"} {
		for i := 0; i < 3; i++ {
			names = append(names, "r6/result/"+kind+"_font_"+twoDigits(i)+".png")
		}
	}
	for _, k := range []string{"b", "m", "h", "wh"} {
		names = append(names, "r6/music/main_dif_"+k+".png", "r6/music/main_dif_base_"+k+".png", "r6/music/main_dif_title_"+k+".png")
		for i := 0; i < 15; i++ {
			names = append(names, "r6/music/main_difas_"+k+"_"+twoDigits(i)+".png")
		}
	}
	for _, n := range names {
		if _, err := assets.Read(n); err != nil {
			t.Fatalf("缺少结算素材 %s: %v", n, err)
		}
	}
}

func twoDigits(i int) string {
	if i < 10 {
		return "0" + string(rune('0'+i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}

func TestDemoV362IntroAnimParsed(t *testing.T) {
	for _, clear := range []bool{true, false} {
		anim := demoRFIntroAnimFor(clear)
		if anim == nil {
			t.Fatalf("clear=%v 入场动画解析失败", clear)
		}
		if len(anim.FrameData) != demoRFResultIntroFrames {
			t.Fatalf("clear=%v 帧数=%d，期望 %d", clear, len(anim.FrameData), demoRFResultIntroFrames)
		}
		if len(anim.Refs) < 4 {
			t.Fatalf("clear=%v refs=%d", clear, len(anim.Refs))
		}
		for _, recs := range anim.FrameData {
			for _, rec := range recs {
				if len(rec) < 12 {
					t.Fatalf("clear=%v 记录字段不足: %v", clear, rec)
				}
			}
		}
	}
}

func TestDemoV362ResultStatsAndRank(t *testing.T) {
	d := &demoState{
		skin: demoSkinReflesia,
		two:  true,
		diff: string(chart.Hard),
		hits: []demoHitEv{
			{t: 0, side: chart.SideRed, judge: demoJudgeJust},
			{t: 1, side: chart.SideRed, judge: demoJudgeJust},
			{t: 2, side: chart.SideRed, judge: demoJudgeJust, keep: true},
			{t: 3, side: chart.SideBlue, judge: demoJudgeJust},
			{t: 4, side: chart.SideBlue, judge: demoJudgeMiss},
		},
	}
	a := &App{}
	res := a.buildDemoRFResult6(d)
	// 红侧：2 JUST + 1 KEEP = 13 分 + 结尾连击奖励 50 = 63；AR=13/18=72.22% → RANK A，Hard 通关线 75% 未达。
	if res.Score != 63 || res.Just != 2 || res.Keep != 1 || res.MaxCombo != 3 || res.TheoryCombo != 3 {
		t.Fatalf("红侧统计错误: %+v", res)
	}
	if res.ARBP != 7222 || res.Rank != 2 || res.Clear {
		t.Fatalf("AR/RANK/Clear 错误: %+v", res)
	}
	if res.RedJust != 2 || res.RedTotal != 3 || res.BlueJust != 1 || res.BlueTotal != 2 {
		t.Fatalf("JUST COLLECTION 错误: %+v", res)
	}
	// RANK 阈值（RecollectBeat rbsim score.rs）。
	cases := []struct {
		bp   int
		rank int
	}{{5499, 0}, {5500, 1}, {6500, 2}, {8000, 3}, {9000, 4}, {9500, 5}, {9800, 6}}
	for _, c := range cases {
		if got := demoRFRankFromBP(c.bp); got != c.rank {
			t.Fatalf("bp=%d rank=%d want %d", c.bp, got, c.rank)
		}
	}
}

func TestDemoV362ResultTimingAndGeometry(t *testing.T) {
	a := &App{}
	d := &demoState{skin: demoSkinReflesia, phase: demoFinished, finishAtMS: 1000}
	if got := a.demoRFResultStartMS(d); got != 1000 {
		t.Fatalf("无全连演出时应从 finishAtMS 开始，实际 %v", got)
	}
	if !a.demoRFResultIntroActiveAt(d, 1000) || !a.demoRFResultIntroActiveAt(d, 1000+demoRFResultIntroMS-1) {
		t.Fatalf("入场动画窗口 [0,2000) 应生效")
	}
	if a.demoRFResultIntroActiveAt(d, 1000+demoRFResultIntroMS) {
		t.Fatalf("2000ms 后入场动画应结束")
	}
	if !a.demoRFResultPanelReadyAt(d, 1000+demoRFResultIntroMS) {
		t.Fatalf("入场动画结束后结算面板应可见")
	}
	d.resultIntroSkip = true
	if a.demoRFResultIntroActiveAt(d, 1100) || !a.demoRFResultPanelReadyAt(d, 1100) {
		t.Fatalf("跳过入场动画后应直接显示结算面板")
	}

	// 点击跳过全连演出后，入场动画从跳过时刻重新起算。
	d2 := &demoState{
		skin:        demoSkinReflesia,
		phase:       demoFinished,
		finishAtMS:  1000,
		resultStartMS: 2500,
		hits:        []demoHitEv{{t: 0, side: chart.SideRed, judge: demoJudgeJust}},
	}
	if got := a.demoRFResultStartMS(d2); got != 2500 {
		t.Fatalf("跳过演出后的 resultStartMS=%v", got)
	}
	if !a.demoRFResultIntroActiveAt(d2, 2500) {
		t.Fatalf("resultStartMS 之后入场动画应开始")
	}

	c := &canvas{w: 1426, h: 868}
	L := demoLayoutAtMode(c, true, true)
	nr := demoRFResultNextRect(L)
	if nr.w() <= 100 || nr.h() < 40 {
		t.Fatalf("次へ按钮矩形异常: %+v", nr)
	}
	if nr.L < L.courtR.boxL || nr.R > L.courtR.boxR || nr.T < L.courtR.boxT || nr.B > L.courtR.boxB {
		t.Fatalf("次へ按钮超出场地框: btn=%+v box=%+v", nr, L.courtR)
	}
}

func TestDemoV362ResultMeta(t *testing.T) {
	title, artist := "測試曲", "Artist"
	bpm := 156.0
	a := &App{}
	a.project.meta.Info = rb.Info{
		Title:   &title,
		Artist:  &artist,
		BpmMax:  &bpm,
		Levels:  &rb.Levels{Basic: 3, Medium: 6, Hard: 9},
	}
	d := &demoState{diff: string(chart.Hard), title: "fallback"}
	gotTitle, gotArtist, gotBPM, lv, diffIdx := a.demoRFResultMeta(d)
	if gotTitle != title || gotArtist != artist || gotBPM != 156 || diffIdx != 2 {
		t.Fatalf("meta 错误: %q %q %d %d", gotTitle, gotArtist, gotBPM, diffIdx)
	}
	if lv != [4]int{3, 6, 9, 9} {
		t.Fatalf("levels=%v", lv)
	}
}