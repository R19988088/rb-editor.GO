//go:build windows

package render

import (
	"math"
	"testing"
)

// v3.72：验证两款内嵌 TTF 已进入 DirectWrite 私有字体集合，并且布局实际切换到该字体（度量与系统回退不同）。
func TestEmbeddedCustomFontsLoad(t *testing.T) {
	r, err := New(0)
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	defer r.Close()
	for _, fam := range []string{FontWenYuan, FontJiangCheng} {
		if !r.HasCustomFont(fam) {
			t.Fatalf("私有字体集合未载入: %s", fam)
		}
	}
	// 纯 CJK 在两款字库里都是全角 1em（宽度会完全相同）；混合拉丁字母才能区分字体的真实度量。
	sample := "RBEditor 选择歌曲目录 500W abc"
	prev := float32(-1)
	for _, fam := range []string{FontWenYuan, FontJiangCheng, "Segoe UI"} {
		w, h := r.Measure(sample, TextStyle{Family: fam, Size: 24})
		if w <= 0 || h <= 0 {
			t.Fatalf("%s 度量失败: %.2f×%.2f", fam, w, h)
		}
		if prev >= 0 && math.Abs(float64(w-prev)) < 0.01 {
			t.Fatalf("%s 宽度与上一字体重合（%.2f），疑似未真正切换字体", fam, w)
		}
		if fam == "Segoe UI" {
			// 两个内嵌字体必须和系统回退字体有可测差异
			wW, _ := r.Measure(sample, TextStyle{Family: FontWenYuan, Size: 24})
			wJ, _ := r.Measure(sample, TextStyle{Family: FontJiangCheng, Size: 24})
			if math.Abs(float64(wW-w)) < 0.01 || math.Abs(float64(wJ-w)) < 0.01 {
				t.Fatalf("内嵌字体与 Segoe UI 度量相同: wen=%.2f jc=%.2f segoe=%.2f", wW, wJ, w)
			}
		}
		prev = w
	}
}
