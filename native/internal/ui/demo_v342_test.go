package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestDemoV342AfpFPS60 校验 v3.42 按 libafp 实证把 6 代 afp 序列帧率统一为 60fps：
//
// 实证链：AP2 头 +0x18=0xf000(61440) → 解析器 bswap 后 ×1/1024 = 60.0f（0x100a8d30 写 node+8 /
// 0x100a9b60 写 info+0x14）→ afp_stream_get_info 0x10003230 填 buf+0x14 → 层构造 0x10003120
// 写 layer+0x30 → afp_pw_get_fps 0x10006ce0 读 layer+0x30。145/145 个 6 代 afp 样本一致。
// 因此 demo 的 70/24/0.46 占位全部按 60fps 重算：exp1_just 可视段 30 帧≈0.5s、exp1_bigbang 29 帧≈0.483s，
// demoFxLife 仍取 34/60；v3.48 起悠久 JustReflec 按官方 eff_justreflec 124 帧走独立寿命 demoRFJrLife=124/60≈2.067s。
func TestDemoV342AfpFPS60(t *testing.T) {
	if demoRFHitFxFPS != 60.0 || demoRFJrFxFPS != 60.0 || demoRFBigBangExpFPS != 60.0 || demoBigBangFxFPS != 60.0 {
		t.Fatalf("afp 序列帧率应统一为 60fps：hit=%v jr=%v bigbangExp=%v jc=%v",
			demoRFHitFxFPS, demoRFJrFxFPS, demoRFBigBangExpFPS, demoBigBangFxFPS)
	}
	if math.Abs(demoFxLife-34.0/60.0) > 1e-9 {
		t.Fatalf("demoFxLife = %v want 34/60=%v", demoFxLife, 34.0/60.0)
	}
	if math.Abs(demoRFJrLife-124.0/60.0) > 1e-9 {
		t.Fatalf("demoRFJrLife = %v want 124/60=%v", demoRFJrLife, 124.0/60.0)
	}
	// 窗口必须覆盖：exp1_just 主爆炸 30 帧（0.5s）与 exp1_bigbang 29 帧（≈0.483s）都落在 demoFxLife 内；
	// eff_justreflec 124 帧落在独立寿命 demoRFJrLife 内。
	if 30.0/60.0 > demoFxLife+1e-9 || float64(len(demoRFBigBangExpSeq))/60.0 > demoFxLife+1e-9 {
		t.Fatalf("exp1_just/exp1_bigbang 可视帧超出 demoFxLife=%v", demoFxLife)
	}
	if float64(demoRFJrFxFrames)/demoRFJrFxFPS > demoRFJrLife+1e-9 {
		t.Fatalf("eff_justreflec 共 %d 帧超出 demoRFJrLife=%v", demoRFJrFxFrames, demoRFJrLife)
	}

	// exp1_just（40 帧）：每帧 1/60s；主爆炸在第 0..29 帧（bomdef_00..29），30..39 帧序列内但无主爆炸贴图，40/60 之后出序列。
	if got, ok := demoRFHitFxAsset(0); !ok || got != "rf/bomdef_00" {
		t.Fatalf("exp1_just age=0 应为 bomdef_00：%q ok=%v", got, ok)
	}
	if got, ok := demoRFHitFxAsset(29.5 / 60.0); !ok || got != "rf/bomdef_29" {
		t.Fatalf("exp1_just 第 29 帧 = %q ok=%v want rf/bomdef_29", got, ok)
	}
	if got, ok := demoRFHitFxAsset(30.0 / 60.0); !ok || got != "" {
		t.Fatalf("exp1_just 第 30 帧应为序列内无主爆炸 (\"\",true)，实际 %q ok=%v", got, ok)
	}
	if got, ok := demoRFHitFxAsset(40.0 / 60.0); ok {
		t.Fatalf("exp1_just 40/60s 应已出序列，实际 %q ok=%v", got, ok)
	}
	// 每过 1/60s 前进一帧：00 → 01 → 02。
	if got, _ := demoRFHitFxAsset(1.5 / 60.0); got != "rf/bomdef_01" {
		t.Fatalf("exp1_just 第 1 帧 = %q want rf/bomdef_01", got)
	}
	if got, _ := demoRFHitFxAsset(2.5 / 60.0); got != "rf/bomdef_02" {
		t.Fatalf("exp1_just 第 2 帧 = %q want rf/bomdef_02", got)
	}

	// eff_justreflec（124 帧）：末帧 123 在 demoRFJrLife 窗口内且取到 ef_jr_a_30（姿态 = 帧/4）。
	ageLastJr := 123.5 / 60.0
	if ageLastJr >= demoRFJrLife {
		t.Fatalf("JrFx 末帧 age=%v 应落在 demoRFJrLife=%v 内", ageLastJr, demoRFJrLife)
	}
	if fi := int(ageLastJr * demoRFJrFxFPS); fi != 123 {
		t.Fatalf("JrFx 末帧序号 = %d want 123", fi)
	}
	if asset, _, _, ok := demoRFJrTail(chart.SideRed, 123); !ok || asset != "rf/ef_jr_a_30" {
		t.Fatalf("JrFx 第 123 帧尾迹 = %q ok=%v want rf/ef_jr_a_30", asset, ok)
	}

	// exp1_bigbang（29 帧）：末帧 28 取到 rf/ef；第 29 帧出序列。
	if fr, ok := demoRFBigBangExpAsset(28.5 / 60.0); !ok || fr.asset != "rf/ef" {
		t.Fatalf("exp1_bigbang 第 28 帧 = %+v ok=%v want rf/ef", fr, ok)
	}
	if _, ok := demoRFBigBangExpAsset(29.0 / 60.0); ok {
		t.Fatalf("exp1_bigbang 29/60s 应已播完")
	}

	// ef_jc_bigbang 3 帧循环描边闪光：每 1/60s 切一帧，3 帧循环。
	if demoBigBangHitFxFrame(0) != 0 || demoBigBangHitFxFrame(1.0/60.0) != 1 ||
		demoBigBangHitFxFrame(2.0/60.0) != 2 || demoBigBangHitFxFrame(3.0/60.0) != 0 {
		t.Fatalf("60fps 3 帧循环序号错误")
	}
}
