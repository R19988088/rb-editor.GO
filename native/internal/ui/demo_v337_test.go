package ui

import (
	"bytes"
	"image/png"
	"strings"
	"testing"

	"rbeditor/internal/assets"
)

// TestDemoV337AllEmbeddedDecode 校验内嵌 rf / gm 全部 PNG 均可完整解码（素材入库完整性巡检）。
func TestDemoV337AllEmbeddedDecode(t *testing.T) {
	counts := map[string]int{}
	for _, n := range assets.Names() {
		if !strings.HasSuffix(n, ".png") {
			continue
		}
		dir := strings.SplitN(n, "/", 2)[0]
		if dir != "rf" && dir != "gm" {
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
		counts[dir]++
	}
	if counts["rf"] != 620 || counts["gm"] != 8 {
		t.Fatalf("内嵌 PNG 数量异常: rf=%d want 620, gm=%d want 8", counts["rf"], counts["gm"])
	}
}