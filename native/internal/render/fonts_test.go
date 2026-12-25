//go:build windows

package render

import (
	"encoding/binary"
	"math"
	"testing"

	"rbeditor/internal/assets"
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

// v3.74：文渊宋体原始 TTF 未声明日语代码页，DirectWrite 会把假名回退成黑体；
// 内存补丁必须只改 OS/2 ulCodePageRange1 的日语位，并保持长度与其余字节不变。
func TestPatchFontJapaneseSupport(t *testing.T) {
	data, err := assets.ReadFont("WenYuanSerifSC-Bold.ttf")
	if err != nil || len(data) == 0 {
		t.Fatalf("读取内嵌文渊字体失败: %v", err)
	}
	os2 := -1
	numTables := int(binary.BigEndian.Uint16(data[4:6]))
	for i := 0; i < numTables; i++ {
		rec := 12 + i*16
		if string(data[rec:rec+4]) == "OS/2" {
			os2 = int(binary.BigEndian.Uint32(data[rec+8 : rec+12]))
			break
		}
	}
	if os2 < 0 || os2+82 > len(data) {
		t.Fatalf("OS/2 表缺失或过短: %d", os2)
	}
	before := binary.BigEndian.Uint32(data[os2+78 : os2+82])
	if before&(1<<17) != 0 {
		t.Fatalf("原始字体的日语代码页位已是 1，无需补丁")
	}
	patched := patchFontJapaneseSupport(data)
	if len(patched) != len(data) {
		t.Fatalf("补丁改变了字体长度: %d -> %d", len(data), len(patched))
	}
	after := binary.BigEndian.Uint32(patched[os2+78 : os2+82])
	if after&(1<<17) == 0 {
		t.Fatalf("补丁后日语代码页位仍为 0: %08x", after)
	}
	if after&^uint32(1<<17) != before {
		t.Fatalf("补丁误改了其它代码页位: %08x -> %08x", before, after)
	}
	if binary.BigEndian.Uint32(data[os2+78:os2+82]) != before {
		t.Fatalf("补丁不应修改原始切片（需复制后再改）")
	}
}
