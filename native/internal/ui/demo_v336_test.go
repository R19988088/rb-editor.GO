package ui

import (
	"strings"
	"testing"

	"rbeditor/internal/assets"
)

// TestDemoV336GMPartsComplete 校验 6 代 gmparts.ifs 244 张贴图已全量入库（v3.36 补齐余下 170 张：
// cl_gauge 92 / combo_small 22 / life_as 20 / combo_big 11 / ready_text 6 / danger_eff 4 / score_as_small 20 /
// reflesia_life 3 / damage_eff 2 / failed_base 2 / life_rival 2 / life_you 2 / score_rival 2 / danger_font 1 /
// reflesia_gauge 1 / judge 8 / line_* 10 / hard_gauge* 2 / jr_gauge_tubu* 2 / fullcombo_line 5 / score_you 2）。
// 不猜用途：仅素材入库，HUD/仪表接线另行取证。
func TestDemoV336GMPartsComplete(t *testing.T) {
	have := map[string]bool{}
	for _, n := range assets.Names() {
		if strings.HasPrefix(n, "rf/") && strings.HasSuffix(n, ".png") {
			have[strings.TrimSuffix(strings.TrimPrefix(n, "rf/"), ".png")] = true
		}
	}
	groups := map[string][]string{
		"cl_gauge":    {"cl_gauge_ar_as_red_00", "cl_gauge_ar_as_red_09", "cl_gauge_ar_as_yellow_00", "cl_gauge_ar_as_green_00", "cl_gauge_ar_as_white_00", "cl_gauge_ar_per_red", "cl_gauge_ars_as_red_00", "cl_gauge_ars_as_red_09"},
		"combo":       {"combo_small_yellow", "combo_small_white", "combo_small_as_yellow_00", "combo_small_as_white_09", "combo_big_yellow", "combo_big_white", "combo_big_as_yellow_00", "combo_big_as_white_09"},
		"life":        {"life_as_red_00", "life_as_red_09", "life_as_yellow_00", "life_as_yellow_09", "reflesia_life_gauge_you", "reflesia_life_gauge_rival", "reflesia_life_gauge_line", "reflesia_gauge_base_you", "life_you_red", "life_you_blue", "life_rival_red", "life_rival_blue"},
		"score":       {"score_as_small_red_00", "score_as_small_red_09", "score_as_small_blue_00", "score_as_small_blue_09", "score_you_red", "score_you_blue", "score_rival_red", "score_rival_blue"},
		"danger":      {"danger_eff_00", "danger_eff_01", "danger_eff_02", "danger_eff_03", "danger_font", "damage_eff_red", "damage_eff_blue"},
		"ready":       {"ready_text_00", "ready_text_01", "ready_text_02", "ready_text_03", "ready_text_all_00", "ready_text_all_01"},
		"judge":       {"judge_just_00", "judge_just_01", "judge_just_02", "judge_just_03", "judge_good", "judge_great", "judge_keep", "judge_miss"},
		"gauge":       {"hard_gauge", "hard_gauge_line", "jr_gauge_tubu_red", "jr_gauge_tubu_blue"},
		"lines":       {"line_normal_red", "line_normal_red_bg", "line_normal_blue", "line_normal_blue_bg", "line_top_red", "line_top_blue", "line_top_eff", "line_top_parts", "line_top_red_mark_you", "line_top_red_mark_rival", "line_top_blue_mark_you", "line_top_blue_mark_rival"},
		"fullcombo":   {"fullcombo_line_red", "fullcombo_line_blue", "fullcombo_line_green", "fullcombo_line_yellow", "fullcombo_line_purple"},
		"failed_base": {"failed_base_00", "failed_base_01"},
	}
	for g, names := range groups {
		for _, n := range names {
			if !have[n] {
				t.Fatalf("gmparts 组 %s 缺贴图 rf/%s.png", g, n)
			}
		}
	}
}

// TestDemoV336BigBangHitFrameOrder 校验 BigBang 命中描边闪光按官方 afp 形状序播放：
// eff_justcollection_bigbang_b/s：shape5(空) → shape10(ef_jc_bigbang_02) → shape13(_01) → shape16(_00)。
func TestDemoV336BigBangHitFrameOrder(t *testing.T) {
	for i, want := range []string{"rf/ef_jc_bigbang_02", "rf/ef_jc_bigbang_01", "rf/ef_jc_bigbang_00"} {
		if got := demoBigBangHitFxAsset(true, i); got != want {
			t.Fatalf("大 BigBang 第 %d 帧=%q want %q", i, got, want)
		}
	}
	for i, want := range []string{"rf/ef_jc_bigbang_s_02", "rf/ef_jc_bigbang_s_01", "rf/ef_jc_bigbang_s_00"} {
		if got := demoBigBangHitFxAsset(false, i); got != want {
			t.Fatalf("小 BigBang 第 %d 帧=%q want %q", i, got, want)
		}
	}
}