package ui

import (
	"bytes"
	"image/png"
	"testing"

	"rbeditor/internal/assets"
)

// TestDemoV347OnlineGmvsPatch 校验 v3.47 从 RecollectBeat 在线版补入的 7 张 gmvs 贴图（rfui/）：
// 在线版贴图已裁掉四周 1px，本工程沿用 rfui/ 的 +2px 边距约定，故尺寸 = 在线尺寸 + 2。
func TestDemoV347OnlineGmvsPatch(t *testing.T) {
	want := map[string][2]int{
		"rfui/gmvs_color_base.png":          {230, 132},
		"rfui/gmvs_color_base_cover.png":    {224, 126},
		"rfui/gmvs_main_base.png":           {748, 392},
		"rfui/gmvs_main_skip_bt_text.png":   {182, 40},
		"rfui/gmvs_record_change_bt_00.png": {176, 66},
		"rfui/gmvs_record_stone_info.png":   {434, 34},
		"rfui/gmvs_stamp_base.png":          {750, 342},
	}
	for n, dim := range want {
		b, err := assets.Read(n)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", n, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			t.Fatalf("%s 解码失败: %v", n, err)
		}
		if cfg.Width != dim[0] || cfg.Height != dim[1] {
			t.Fatalf("%s 尺寸应为 %dx%d，实际 %dx%d", n, dim[0], dim[1], cfg.Width, cfg.Height)
		}
	}
}
