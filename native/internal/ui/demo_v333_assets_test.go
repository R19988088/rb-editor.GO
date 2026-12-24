package ui

import (
	"bytes"
	"fmt"
	"image/png"
	"testing"

	"rbeditor/internal/assets"
)

// TestDemoV333GmexpEffectAssets 校验 v3.33 从 6 代 gmexp_effect.ifs 整套导入的 99 张特效贴图
// 已全部内嵌且可解码。分组数量来自解包目录 gmexp_effect_ifs/tex（131 张，导入前 rf 已有 32 张）。
func TestDemoV333GmexpEffectAssets(t *testing.T) {
	groups := []struct {
		prefix string
		want   int
	}{
		{"exp_damage_", 14},
		{"bom_eff_ring_", 2},
		{"bom_loop", 30},
		{"ef_tone_", 28},
		{"exc_text_", 4},
		{"full_ef_", 3},
		{"fullcombo_line_", 5},
		{"fullcombo_text_", 7},
		{"fullcombo_text_all_", 2}, // 也匹配 fullcombo_text_ 前缀，单独核对编号即可
		{"onpu_", 4},
	}
	names := map[string]bool{}
	for _, n := range assets.Names() {
		if len(n) > 7 && n[:3] == "rf/" && n[len(n)-4:] == ".png" {
			names[n[3:len(n)-4]] = true
		}
	}
	check := func(name string) {
		if !names[name] {
			t.Fatalf("缺少内嵌贴图 rf/%s.png", name)
		}
		data, err := assets.Read("rf/" + name + ".png")
		if err != nil {
			t.Fatalf("读取 rf/%s.png 失败：%v", name, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("解码 rf/%s.png 失败：%v", name, err)
		}
		if img.Bounds().Dx() == 0 || img.Bounds().Dy() == 0 {
			t.Fatalf("rf/%s.png 尺寸为 0", name)
		}
	}
	for i := 0; i < 14; i++ {
		check(fmt.Sprintf("exp_damage_%02d", i))
	}
	check("bom_eff_ring_01")
	check("bom_eff_ring_02")
	for i := 0; i < 30; i++ {
		check(fmt.Sprintf("bom_loop%02d", i))
	}
	for i := 0; i < 28; i++ {
		check(fmt.Sprintf("ef_tone_%02d", i))
	}
	for i := 0; i < 4; i++ {
		check(fmt.Sprintf("exc_text_%02d", i))
	}
	for _, n := range []string{"full_ef_02", "full_ef_b02", "full_ef_b03"} {
		check(n)
	}
	for _, c := range []string{"blue", "green", "purple", "red", "yellow"} {
		check("fullcombo_line_" + c)
	}
	for i := 0; i < 7; i++ {
		check(fmt.Sprintf("fullcombo_text_%02d", i))
	}
	check("fullcombo_text_all_00")
	check("fullcombo_text_all_01")
	for _, n := range []string{"onpu_02", "onpu_04", "onpu_05", "onpu_06"} {
		check(n)
	}
	total := 0
	for _, g := range groups {
		c := 0
		for n := range names {
			if len(n) >= len(g.prefix) && n[:len(g.prefix)] == g.prefix {
				c++
			}
		}
		if c < g.want {
			t.Fatalf("前缀 %s 只找到 %d 张，至少应有 %d 张", g.prefix, c, g.want)
		}
		total += g.want
	}
	if total != 99 {
		t.Fatalf("分组数量合计=%d，应为 99", total)
	}
}
