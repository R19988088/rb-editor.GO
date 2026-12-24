package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV343ExpDamageSeq 校验 v3.43 判定 MISS → gmexp_effect.ifs exp_damage 序列：
// 16 个 shape（前两帧空 shape + exp_damage_00..13），geo 原生尺寸 1/640 屏宽，60fps。
func TestDemoV343ExpDamageSeq(t *testing.T) {
	if len(demoRFExpDamageSeq) != 16 || demoRFExpDamageFrames != 16 {
		t.Fatalf("exp_damage 应为 16 个 shape，实际 %d/%d", len(demoRFExpDamageSeq), demoRFExpDamageFrames)
	}
	if demoRFExpDamageFPS != 60.0 {
		t.Fatalf("exp_damage 帧率应=60（afp 编码 60fps 实证），实际 %v", demoRFExpDamageFPS)
	}
	wantW := [16]float32{0, 0, 180, 100, 200, 210, 220, 250, 250, 250, 250, 250, 250, 250, 250, 220}
	for i, fr := range demoRFExpDamageSeq {
		if i < 2 {
			if fr.asset != "" || fr.w != 0 || fr.h != 0 {
				t.Fatalf("exp_damage 第 %d 帧应为空 shape：%+v", i, fr)
			}
			continue
		}
		wantAsset := "rf/exp_damage_" + pad2(i-2)
		if fr.asset != wantAsset || fr.w != wantW[i] || fr.h != wantW[i] {
			t.Fatalf("exp_damage 第 %d 帧=%+v want %s %v×%v", i, fr, wantAsset, wantW[i], wantW[i])
		}
	}

	// 空 shape 帧（0、1）在序列内但无贴图；第 2 帧 (1/30 s) 起为 exp_damage_00；15.5/60 为末帧 _13；16/60 出序列。
	if got, _, _, ok := demoRFExpDamageAsset(0); !ok || got != "" {
		t.Fatalf("age=0 应为空 shape 帧：%q ok=%v", got, ok)
	}
	if got, _, _, ok := demoRFExpDamageAsset(1.5 / 60.0); !ok || got != "" {
		t.Fatalf("age=1.5/60 应为第 2 个空 shape 帧：%q ok=%v", got, ok)
	}
	if got, w, h, ok := demoRFExpDamageAsset(2.5 / 60.0); !ok || got != "rf/exp_damage_00" || w != 180 || h != 180 {
		t.Fatalf("age=2.5/60 = (%q,%v,%v,ok=%v) want rf/exp_damage_00 180×180", got, w, h, ok)
	}
	if got, w, h, ok := demoRFExpDamageAsset(15.5 / 60.0); !ok || got != "rf/exp_damage_13" || w != 220 || h != 220 {
		t.Fatalf("age=15.5/60 = (%q,%v,%v,ok=%v) want rf/exp_damage_13 220×220", got, w, h, ok)
	}
	if _, _, _, ok := demoRFExpDamageAsset(16.0 / 60.0); ok {
		t.Fatalf("age=16/60 应已出 exp_damage 序列")
	}
	if _, _, _, ok := demoRFExpDamageAsset(-0.01); ok {
		t.Fatalf("负 age 不应在序列内")
	}
	// 总时长 16/60 ≈ 0.267s 必须被 demoFxLife（34/60）覆盖。
	if 16.0/60.0 >= demoFxLife {
		t.Fatalf("exp_damage 时长 %v 超出 demoFxLife=%v", 16.0/60.0, demoFxLife)
	}
}

// TestDemoV343MissSpawnsExpDamage 校验判定 MISS 事件：连击清零、不发普通命中特效，
// 但在悠久皮肤下生成 reflesia 标记的 MISS 特效（供 drawDemoFx 走 exp_damage；经典皮肤被过滤）。
func TestDemoV343MissSpawnsExpDamage(t *testing.T) {
	a := newFixTestApp(t)
	d := &demoState{
		active: true, phase: demoPlaying, animT: 1.0, now: 1000.01, diff: "Hard",
		hits: []demoHitEv{
			{t: 1000, x: 0.24, y: 1.0, side: chart.SideRed, judge: demoJudgeJust},
			{t: 999, x: 0.30, y: 1.0, side: chart.SideBlue, judge: demoJudgeMiss, cpu: true},
			{t: 1000, x: 0.40, y: 1.0, side: chart.SideBlue, judge: demoJudgeGreat},
		},
	}
	// hits 需按时间有序：把 MISS 放最前。
	d.hits = []demoHitEv{d.hits[1], d.hits[0], d.hits[2]}
	a.demo = d
	a.demoAdvanceHits()
	if d.hitIdx != 3 {
		t.Fatalf("hitIdx=%d want 3", d.hitIdx)
	}
	if len(d.fx) != 3 {
		t.Fatalf("fx=%d want 3（MISS 1 + 命中 2）: %+v", len(d.fx), d.fx)
	}
	m := d.fx[0]
	if m.judge != demoJudgeMiss || !m.reflesia || m.jreflec || m.bigbang || m.gold || m.x != 0.30 || m.side != chart.SideBlue || m.t0 != 1.0 {
		t.Fatalf("MISS 事件应生成 reflesia 标记的 MISS 特效（无金爆/无 bigbang）：%+v", m)
	}
	if d.fx[1].judge != demoJudgeJust || d.fx[1].reflesia {
		t.Fatalf("普通命中特效不应带 reflesia 标记：%+v", d.fx[1])
	}
	if d.combo != 2 {
		t.Fatalf("MISS 断连后两条命中应 combo=2，实际 %d", d.combo)
	}
	// MISS 不出普通命中判定字/特效：MISS 特效在真机上由 drawDemoFx 的 MISS 分支画 exp_damage（不画 judge_* 浮字）。
	c := newCanvas(a, a.r)
	L := demoLayoutAt(c, d.two)
	if !a.drawDemoRFExpDamageFx(c, L, m, 2.5/60.0) {
		t.Fatalf("MISS 后 2.5/60 s 应能画 exp_damage_00（rf/exp_damage_00 贴图存在）")
	}
	if a.drawDemoRFExpDamageFx(c, L, m, 20.0/60.0) {
		t.Fatalf("超出 16 帧后不应再画 exp_damage")
	}
	// 序列内空 shape 帧（0、1）返回 true 但不绘制。
	if !a.drawDemoRFExpDamageFx(c, L, m, 0.5/60.0) || !a.drawDemoRFExpDamageFx(c, L, m, 1.5/60.0) {
		t.Fatalf("空 shape 帧应视为序列内")
	}
	// age 恰好等于 MISS 特效寿命边界：与 demoFxLife 关系（清理用 d.animT - t0 < demoFxLife）。
	if math.Abs((demoRFExpDamageFrames/demoRFExpDamageFPS)-(16.0/60.0)) > 1e-12 {
		t.Fatalf("exp_damage 总时长常量异常")
	}
}
