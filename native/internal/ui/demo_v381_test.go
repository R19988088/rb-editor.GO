package ui

import (
	"testing"

	"rbeditor/internal/render"
)

// TestDemoV381TitleFont 校验悠久顶部金色铭牌曲名使用内嵌文渊宋体。
func TestDemoV381TitleFont(t *testing.T) {
	st := demoRFTitleStyle(&canvas{}, 23, 0xfff1fb)
	if st.Family != render.FontWenYuan {
		t.Fatalf("框体曲名字体 = %q want %q", st.Family, render.FontWenYuan)
	}
	if st.Align != 1 || st.VAlign != 1 {
		t.Fatalf("框体曲名对齐 = (%d,%d) want centered", st.Align, st.VAlign)
	}
}
