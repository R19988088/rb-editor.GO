package ui

import (
	"strings"
	"testing"
	"time"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
)

// v3.46：悠久皮肤官方 gmexp_effect 余下演出接线测试。
// 帧序与尺寸全部来自 gmexp_effect_ifs/afp/afplist.xml + geo/<afp>_shape<id>。

func demoV346AssetExists(t *testing.T, key string) {
	t.Helper()
	for _, n := range assets.Names() {
		if strings.TrimSuffix(n, ".png") == key {
			return
		}
	}
	t.Fatalf("assets 缺少贴图 %s", key)
}

// TestDemoV346SequenceTables 校验 exp_keep / exp_loop / 全连·EXC 演出帧序表与内嵌贴图一致。
func TestDemoV346SequenceTables(t *testing.T) {
	// exp_keep：31 shape = 空 → bomdef_00..29，尺寸与 exp1_just 的 bomdef 段（v3.48 起 demoRFHitFxSizeUX[0..29]，与编号一一对应）逐帧一致。
	if len(demoRFExpKeepSeq) != 31 || demoRFExpKeepFrames != 31 {
		t.Fatalf("exp_keep 应为 31 个 shape，实际 %d/%d", len(demoRFExpKeepSeq), demoRFExpKeepFrames)
	}
	if fr := demoRFExpKeepSeq[0]; fr.asset != "" || fr.w != 0 || fr.h != 0 {
		t.Fatalf("exp_keep 第 0 帧应为空 shape：%+v", fr)
	}
	for i := 1; i < len(demoRFExpKeepSeq); i++ {
		fr := demoRFExpKeepSeq[i]
		want := "rf/bomdef_" + pad2(i-1)
		wantSz := demoRFHitFxSizeUX[i-1]
		if fr.asset != want || fr.w != wantSz[0] || fr.h != wantSz[1] {
			t.Fatalf("exp_keep 第 %d 帧=%+v want %s %v×%v", i, fr, want, wantSz[0], wantSz[1])
		}
		demoV346AssetExists(t, fr.asset)
	}
	if fr, ok := demoRFExpKeepFrameAt(0); !ok || fr.asset != "" {
		t.Fatalf("age=0 应为空 shape 帧：%+v ok=%v", fr, ok)
	}
	if fr, ok := demoRFExpKeepFrameAt(1.5 / 60); !ok || fr.asset != "rf/bomdef_00" || fr.w != 220 || fr.h != 220 {
		t.Fatalf("age=1.5/60 = %+v ok=%v want rf/bomdef_00 220×220", fr, ok)
	}
	if fr, ok := demoRFExpKeepFrameAt(30.5 / 60); !ok || fr.asset != "rf/bomdef_29" || fr.w != 80 || fr.h != 120 {
		t.Fatalf("age=30.5/60 = %+v ok=%v want rf/bomdef_29 80×120", fr, ok)
	}
	if _, ok := demoRFExpKeepFrameAt(31.0 / 60); ok {
		t.Fatalf("age=31/60 应已出 exp_keep 序列")
	}
	if 31.0/60.0 >= demoFxLife {
		t.Fatalf("exp_keep 时长 %v 超出 demoFxLife=%v", 31.0/60.0, demoFxLife)
	}

	// exp_loop：33 shape = 空 → ring_01(120) → ring_02(180) → bom_loop00..29(100)，之后循环 bom_loop 段。
	if fr, ok := demoRFExpLoopFrameAt(0); !ok || fr.asset != "" {
		t.Fatalf("exp_loop age=0 应为空 shape：%+v ok=%v", fr, ok)
	}
	if fr, ok := demoRFExpLoopFrameAt(1.5 / 60); !ok || fr.asset != "rf/bom_eff_ring_01" || fr.w != 120 || fr.h != 120 {
		t.Fatalf("exp_loop 第 1 帧=%+v ok=%v want rf/bom_eff_ring_01 120×120", fr, ok)
	}
	if fr, ok := demoRFExpLoopFrameAt(2.5 / 60); !ok || fr.asset != "rf/bom_eff_ring_02" || fr.w != 180 || fr.h != 180 {
		t.Fatalf("exp_loop 第 2 帧=%+v ok=%v want rf/bom_eff_ring_02 180×180", fr, ok)
	}
	for k := 0; k < 30; k++ {
		fr, ok := demoRFExpLoopFrameAt((float64(k) + 3.5) / 60)
		if !ok || fr.asset != "rf/bom_loop"+pad2(k) || fr.w != 100 || fr.h != 100 {
			t.Fatalf("exp_loop bom_loop 第 %d 帧=%+v ok=%v", k, fr, ok)
		}
		demoV346AssetExists(t, fr.asset)
	}
	// 循环：第 33 帧回到 bom_loop00，再往后取模。
	if fr, ok := demoRFExpLoopFrameAt(33.5 / 60); !ok || fr.asset != "rf/bom_loop00" {
		t.Fatalf("exp_loop 循环帧=%+v ok=%v want rf/bom_loop00", fr, ok)
	}
	if fr, ok := demoRFExpLoopFrameAt((3 + 30 + 7 + 0.5) / 60); !ok || fr.asset != "rf/bom_loop07" {
		t.Fatalf("exp_loop 第二圈第 7 帧=%+v ok=%v want rf/bom_loop07", fr, ok)
	}
	if _, ok := demoRFExpLoopFrameAt(-0.01); ok {
		t.Fatalf("负 age 不应在 exp_loop 序列内")
	}

	// exp_fullcombo_you / exp_exc_you：38 shape。
	if len(demoRFClearExpSeq) != 38 {
		t.Fatalf("exp_fullcombo/exp_exc 应为 38 个 shape，实际 %d", len(demoRFClearExpSeq))
	}
	checks := map[int]demoRFAfpFrame{
		0:  {},
		1:  {"rf/eff_line_00", 100, 450},
		2:  {"rf/fullcombo_eff_red", 64, 106},
		3:  {"rf/full_ef_b03", 46, 44},
		4:  {"rf/full_ef_02", 46, 44},
		5:  {"rf/full_ef_b02", 46, 44},
		6:  {"rf/onpu_02", 392, 318},
		7:  {"rf/ef_tone_00", 170, 140},
		8:  {"rf/ef_tone_01", 80, 100},
		23: {"rf/ef_tone_16", 384, 320},
		34: {"rf/ef_tone_27", 384, 320},
		35: {"rf/onpu_06", 392, 318},
		36: {"rf/onpu_05", 392, 318},
		37: {"rf/onpu_04", 392, 318},
	}
	for i, fr := range demoRFClearExpSeq {
		if want, ok := checks[i]; ok && fr != want {
			t.Fatalf("exp 序列第 %d 帧=%+v want %+v", i, fr, want)
		}
		if fr.asset != "" {
			demoV346AssetExists(t, fr.asset)
		}
	}
	for k := 0; k < 28; k++ {
		if got := demoRFClearExpSeq[7+k].asset; got != "rf/ef_tone_"+pad2(k) {
			t.Fatalf("exp 序列第 %d 帧=%s want ef_tone_%s", 7+k, got, pad2(k))
		}
	}

	// fullcombo_text_you（8）与 exc_text_you（5）。
	wantFc := []string{"", "rf/fullcombo_text_04", "rf/fullcombo_text_06", "rf/fullcombo_text_05", "rf/fullcombo_text_03", "rf/fullcombo_text_02", "rf/fullcombo_text_01", "rf/fullcombo_text_00"}
	wantExc := []string{"", "rf/exc_text_03", "rf/exc_text_02", "rf/exc_text_01", "rf/exc_text_00"}
	if len(demoRFClearFcTextSeq) != len(wantFc) || len(demoRFClearExcTextSeq) != len(wantExc) {
		t.Fatalf("全连/EXC 文本帧数异常：%d/%d", len(demoRFClearFcTextSeq), len(demoRFClearExcTextSeq))
	}
	for i, w := range wantFc {
		if demoRFClearFcTextSeq[i].asset != w {
			t.Fatalf("fullcombo_text 第 %d 帧=%s want %s", i, demoRFClearFcTextSeq[i].asset, w)
		}
		if w != "" {
			demoV346AssetExists(t, w)
		}
	}
	for i, w := range wantExc {
		if demoRFClearExcTextSeq[i].asset != w {
			t.Fatalf("exc_text 第 %d 帧=%s want %s", i, demoRFClearExcTextSeq[i].asset, w)
		}
		if w != "" {
			demoV346AssetExists(t, w)
		}
	}
	if last := demoRFClearFcTextSeq[len(demoRFClearFcTextSeq)-1]; last.w != 284 || last.h != 190 {
		t.Fatalf("fullcombo_text_00 原生尺寸应为 284×190：%+v", last)
	}
	if last := demoRFClearExcTextSeq[len(demoRFClearExcTextSeq)-1]; last.w != 216 || last.h != 142 {
		t.Fatalf("exc_text_00 原生尺寸应为 216×142：%+v", last)
	}
	// fullcombo_line_* 五色光柱 72×720。
	for _, col := range demoRFClearLineColors {
		demoV346AssetExists(t, "rf/fullcombo_line_"+col)
	}
	// 38 帧 @60fps ≈ 0.633s，整段演出（2600ms）应覆盖序列 + 文本序列。
	if 38.0/demoRFClearShowFPS*1000 > demoRFClearShowMS {
		t.Fatalf("exp 序列时长超出演出总时长")
	}
	if 280+7*1000/demoRFClearShowFPS >= demoRFClearShowMS {
		t.Fatalf("文本序列在演出结束前播不完")
	}
}

// TestDemoV346LongTailKeep 校验长按尾命中：keep 标记 → 悠久皮肤判字 judge_keep + exp_keep 序列。
func TestDemoV346LongTailKeep(t *testing.T) {
	a := newFixTestApp(t)
	d := &demoState{
		active: true, phase: demoPlaying, animT: 1.0, now: 1500.01, diff: "Hard",
		hits: []demoHitEv{
			{t: 1000, x: 0.24, y: 1.0, side: chart.SideRed, judge: demoJudgeJust},
			{t: 1500, x: 0.24, y: 1.0, side: chart.SideRed, small: true, keep: true, noCharge: true, judge: demoJudgeJust},
		},
	}
	a.demo = d
	a.demoAdvanceHits()
	if len(d.fx) != 2 {
		t.Fatalf("fx=%d want 2: %+v", len(d.fx), d.fx)
	}
	k := d.fx[1]
	if !k.keep || !k.small || k.judge != demoJudgeJust {
		t.Fatalf("长按尾特效应保留 small+keep 标记：%+v", k)
	}
	if d.fx[0].keep {
		t.Fatalf("普通音符不应带 keep 标记：%+v", d.fx[0])
	}
	if got := demoRFJudgeAsset(k); got != "rf/judge_keep" {
		t.Fatalf("长按尾判定字应=rf/judge_keep，实际 %s", got)
	}
	if got := demoRFJudgeAsset(d.fx[0]); got != "rf/judge_just_00" {
		t.Fatalf("普通 JUST 判定字应=rf/judge_just_00，实际 %s", got)
	}
	// 非 JUST（如 GREAT）的 small 事件仍走 judge_great，不画 judge_keep。
	if got := demoRFJudgeAsset(demoFx{small: true, keep: true, judge: demoJudgeGreat}); got != "rf/judge_great" {
		t.Fatalf("非 JUST 的 keep 事件判定字=%s want rf/judge_great", got)
	}
	c := newCanvas(a, a.r)
	L := demoLayoutAt(c, d.two)
	if !a.drawDemoRFExpKeepFx(c, L, k, 0.5/60, 0.05) {
		t.Fatalf("空 shape 帧应视为序列内")
	}
	if !a.drawDemoRFExpKeepFx(c, L, k, 1.5/60, 0.05) {
		t.Fatalf("age=1.5/60 应能画 exp_keep 首帧 rf/bomdef_00")
	}
	if a.drawDemoRFExpKeepFx(c, L, k, 31.5/60, 0.9) {
		t.Fatalf("超出 31 帧后不应再画 exp_keep")
	}
	// drawDemoRfJudge 对 keep 事件使用 judge_keep 贴图（返回 true 表示已画）。
	if !a.drawDemoRfJudge(c, L, k, 0.2, 0.05*float32(c.w)) {
		t.Fatalf("drawDemoRfJudge 应能绘制 judge_keep")
	}
}

// TestDemoV346ClearShowKind 校验结束演出类型判定与激活条件（全连 / EXC / 普通结算）。
func TestDemoV346ClearShowKind(t *testing.T) {
	a := newFixTestApp(t)
	mk := func(judges ...demoJudge) *demoState {
		d := &demoState{active: true, phase: demoFinished, skin: demoSkinReflesia, diff: "Hard", finishAtMS: 1000}
		for i, j := range judges {
			d.hits = append(d.hits, demoHitEv{t: float64(i), x: 0.2, y: 1, side: chart.SideRed, judge: j})
		}
		return d
	}
	cases := []struct {
		name string
		d    *demoState
		want int
	}{
		{"全 JUST", mk(demoJudgeJust, demoJudgeJust, demoJudgeJust), 2},
		{"含 GREAT", mk(demoJudgeJust, demoJudgeGreat, demoJudgeJust), 1},
		{"含 MISS", mk(demoJudgeJust, demoJudgeMiss), 0},
	}
	for _, tc := range cases {
		a.demo = tc.d
		if got := a.demoRFClearShowKind(tc.d); got != tc.want {
			t.Fatalf("%s: kind=%d want %d", tc.name, got, tc.want)
		}
	}
	// 2P：一侧 MISS → 非全连。
	d2 := mk(demoJudgeJust, demoJudgeJust)
	d2.two = true
	d2.hits = append(d2.hits, demoHitEv{t: 5, x: 0.2, y: 1, side: chart.SideBlue, judge: demoJudgeJust}, demoHitEv{t: 6, x: 0.2, y: 1, side: chart.SideBlue, judge: demoJudgeMiss})
	if got := a.demoRFClearShowKind(d2); got != 0 {
		t.Fatalf("2P 一侧 MISS 应为 0，实际 %d", got)
	}

	// 激活窗口：finishAtMS 起 demoRFClearShowMS 内有效，仅悠久皮肤 + demoFinished。
	a.demo = mk(demoJudgeJust, demoJudgeJust)
	if !a.demoRFClearShowActiveAt(1000) || !a.demoRFClearShowActiveAt(1000+demoRFClearShowMS-1) {
		t.Fatalf("演出窗口内应处于激活态")
	}
	if a.demoRFClearShowActiveAt(1000 + demoRFClearShowMS) {
		t.Fatalf("演出超时后不应激活")
	}
	if a.demoRFClearShowActiveAt(999) {
		t.Fatalf("演出开始前不应激活")
	}
	a.demo.clearShowSkip = true
	if a.demoRFClearShowActiveAt(1200) {
		t.Fatalf("已跳过的演出不应激活")
	}
	a.demo.clearShowSkip = false
	a.demo.skin = demoSkinClassic
	if a.demoRFClearShowActiveAt(1200) {
		t.Fatalf("经典皮肤不应有全连/EXC 演出")
	}
	a.demo.skin = demoSkinReflesia
	a.demo.phase = demoPlaying
	if a.demoRFClearShowActiveAt(1200) {
		t.Fatalf("播放中不应激活结束演出")
	}
	a.demo.phase = demoFinished
	a.demo.finishAtMS = 0
	if a.demoRFClearShowActiveAt(1200) {
		t.Fatalf("未记录 finishAtMS（旧状态）不应激活")
	}
}

// TestDemoV346ClearShowDraw 校验结束演出绘制可正常完成（含五色光柱/38 帧序列/文本序列），过期或跳过返回 false。
func TestDemoV346ClearShowDraw(t *testing.T) {
	a := newFixTestApp(t)
	d := &demoState{active: true, phase: demoFinished, skin: demoSkinReflesia, diff: "Hard"}
	for i := 0; i < 4; i++ {
		d.hits = append(d.hits, demoHitEv{t: float64(i), x: 0.2, y: 1, side: chart.SideRed, judge: demoJudgeJust})
	}
	a.demo = d
	c := newCanvas(a, a.r)
	L := demoLayoutAt(c, d.two)
	if a.drawDemoRFClearShow(c, L) {
		t.Fatalf("finishAtMS=0 不应画演出")
	}
	nowMS := float64(time.Now().UnixMilli())
	d.finishAtMS = nowMS - 100
	if !a.drawDemoRFClearShow(c, L) {
		t.Fatalf("演出窗口内 drawDemoRFClearShow 应返回 true（接管完成卡片）")
	}
	if !a.drawDemoRFClearShow(c, L) {
		t.Fatalf("演出文本阶段（age≈100ms）应正常绘制")
	}
	d.finishAtMS = nowMS - 500
	if !a.drawDemoRFClearShow(c, L) {
		t.Fatalf("演出文本阶段（age≈500ms）应正常绘制")
	}
	d.finishAtMS = nowMS - demoRFClearShowMS - 10
	if a.drawDemoRFClearShow(c, L) {
		t.Fatalf("演出超时应返回 false 交给完成卡片")
	}
	d.finishAtMS = nowMS - 100
	d.clearShowSkip = true
	if a.drawDemoRFClearShow(c, L) {
		t.Fatalf("跳过后应返回 false")
	}
}