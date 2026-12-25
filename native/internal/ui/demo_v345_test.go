package ui

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"rbeditor/internal/assets"
)

// TestDemoV345RFUiComplete 校验 v3.45 入库的 6 代余下官方 UI 素材（rfui/）数量、可解码性与代表尺寸：
// gmframe_00..05 ×76、gmvs 256、gmdemo 3、extra_reflesia 7、gmbg 背景/曲绘 4，共 726 张；
// v3.47 又从在线版补入 gmvs 缺失 7 张；v3.68 补入 40 张官方 stamp_icon_00..39（gmvs_stamp_icon_*），
// 合计 773 张（gmvs 303 张）。
func TestDemoV345RFUiComplete(t *testing.T) {
	counts := map[string]int{}
	dims := map[string][2]int{}
	wantDims := map[string][2]int{
		"rfui/extra_boss_img_00.png":    {870, 1462},
		"rfui/gmdemo_base.png":          {508, 268},
		"rfui/gmbg00_bg.png":            {386, 616},
		"rfui/gmframe00_frame_down.png": {800, 234},
	}
	total := 0
	for _, n := range assets.Names() {
		if !strings.HasPrefix(n, "rfui/") || !strings.HasSuffix(n, ".png") {
			continue
		}
		b, err := assets.Read(n)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", n, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			t.Fatalf("%s 解码失败: %v (%dx%d)", n, err, cfg.Width, cfg.Height)
		}
		base := strings.TrimPrefix(n, "rfui/")
		switch {
		case strings.HasPrefix(base, "gmframe0"):
			counts["gmframe"]++
		case strings.HasPrefix(base, "gmvs_"):
			counts["gmvs"]++
		case strings.HasPrefix(base, "gmdemo_"):
			counts["gmdemo"]++
		case strings.HasPrefix(base, "extra_"):
			counts["extra"]++
		case strings.HasPrefix(base, "gmbg"):
			counts["gmbg"]++
		default:
			t.Fatalf("未归类的 rfui 素材: %s", n)
		}
		dims[n] = [2]int{cfg.Width, cfg.Height}
		total++
	}
	if total != 778 {
		t.Fatalf("rfui 内嵌 PNG 应为 778 张，实际 %d", total)
	}
	if counts["gmframe"] != 456 || counts["gmvs"] != 308 || counts["gmdemo"] != 3 || counts["extra"] != 7 || counts["gmbg"] != 4 {
		t.Fatalf("rfui 分类计数异常: %+v", counts)
	}
	for n, want := range wantDims {
		if got := dims[n]; got != want {
			t.Fatalf("%s 尺寸应为 %dx%d，实际 %dx%d", n, want[0], want[1], got[0], got[1])
		}
	}
	// rf/ 对局素材现为 620 张（v3.77 新增 ready_title_r / ready_title_eady），未被本次入库改动。
	rf := 0
	for _, n := range assets.Names() {
		if strings.HasPrefix(n, "rf/") && strings.HasSuffix(n, ".png") {
			rf++
		}
	}
	if rf != 620 {
		t.Fatalf("rf 内嵌 PNG 应保持 620 张，实际 %d", rf)
	}
}
