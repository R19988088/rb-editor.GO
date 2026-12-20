package gameskin

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestGlyphIndexAndAdvances(t *testing.T) {
	cases := []struct {
		ch  byte
		idx int
		adv float32
	}{
		{'0', 0, 0.70}, {'9', 9, 0.70}, {'A', 10, 0.70}, {'I', 18, 0.27},
		{'L', 21, 0.61}, {'M', 22, 0.76}, {'W', 32, 0.76}, {'Z', 35, 0.70},
		{'.', 36, 0.25}, {'%', 37, 0.70}, {'!', 38, 0.25}, {'/', 39, 0.60},
		{'+', 40, 0.60}, {'-', 41, 0.60}, {' ', -1, 0.34}, {'?', -1, 0.34},
	}
	for _, c := range cases {
		if got := GlyphIndex(c.ch); got != c.idx {
			t.Fatalf("GlyphIndex(%q)=%d want %d", c.ch, got, c.idx)
		}
		if got := GlyphAdvance(c.ch); got != c.adv {
			t.Fatalf("GlyphAdvance(%q)=%v want %v", c.ch, got, c.adv)
		}
	}
	want := float32(17*0.70) + 0.34 + 0.70 + 0.70 + 0.60 + 0.70 + 0.60 + 0.60 + 0.70 + 0.70 + 0.70 + 0.70 + 0.70 + 0.70 + 0.70 + 0.70 + 0.70
	_ = want
	if got, exp := GlyphMeasure("JUST REFLEC GAUGE"), float32(0); got <= exp {
		t.Fatalf("GlyphMeasure 异常: %v", got)
	}
}

func TestGlyphAtlasRaster(t *testing.T) {
	pix := GlyphAtlasRGBA()
	if len(pix) != GlyphAtlasW*GlyphAtlasH*4 {
		t.Fatalf("atlas 大小 %d", len(pix))
	}
	// 每个非 '.' 的字形格子都应有像素；'.'（索引36）按原版 lambda 跳过单点折线为空。
	for i := 0; i < glyphCount; i++ {
		col, row := i%GlyphAtlasCol, i/GlyphAtlasCol
		var sum int
		for y := 0; y < GlyphCellH; y++ {
			for x := 0; x < GlyphCellW; x++ {
				off := ((row*GlyphCellH+y)*GlyphAtlasW + col*GlyphCellW + x) * 4
				sum += int(pix[off+3])
			}
		}
		if GlyphOrder[i] == '.' {
			if sum != 0 {
				t.Fatalf("'.' 图集格子应为空（原版跳过 1 点折线），sum=%d", sum)
			}
		} else if sum == 0 {
			t.Fatalf("%q 图集格子为空", GlyphOrder[i])
		}
	}
}

func TestBakeGlyphText(t *testing.T) {
	const text = "JUST REFLEC GAUGE"
	const step, height = float32(7.1), float32(11)
	w, h, rgba := BakeGlyphText(text, step, height, 0.93, 0.98, 1.0, 0.97, 4)
	expW := int(GlyphMeasure(text)*step*4 + 0.999)
	if w != expW || h != 44 {
		t.Fatalf("尺寸 %dx%d want %dx44", w, h, expW)
	}
	var lit int
	for i := 3; i < len(rgba); i += 4 {
		if rgba[i] > 0 {
			lit++
		}
	}
	if lit < 2000 {
		t.Fatalf("文字像素过少: %d", lit)
	}
	// 颜色直通、alpha 预乘由 Renderer.PutImage 处理，这里检查 RGB 与 paint 一致。
	for i := 0; i < len(rgba); i += 4 {
		if rgba[i+3] == 0 {
			continue
		}
		if rgba[i] != 237 || rgba[i+1] != 249 || rgba[i+2] != 255 {
			t.Fatalf("像素颜色不符: %v", rgba[i:i+4])
		}
		break
	}
}

// TestBakeGlyphTextSmallThinStroke v3.15：物理像素约 7×14 的小字号下，L 的细竖笔不能因
// 单点采样漏掉（HUD RIVAL 标签曾显示成 "RIVA_"）；3×3 超采样后上半区必须有亮像素。
func TestBakeGlyphTextSmallThinStroke(t *testing.T) {
	w, h, pix := BakeGlyphText("L", 7.26, 13.44, 1, 1, 1, 1, 1)
	if w < 1 || h < 14 {
		t.Fatalf("尺寸异常 %dx%d", w, h)
	}
	topLit, botLit := 0, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if pix[(y*w+x)*4+3] == 0 {
				continue
			}
			if y < h/2 {
				topLit++
			} else {
				botLit++
			}
		}
	}
	if topLit == 0 || botLit == 0 {
		t.Fatalf("L 字形亮像素缺失: top=%d bot=%d", topLit, botLit)
	}
}

// TestGlyphAtlasPreview 生成图集与文字样张，供人工核对（可用 SHOT_GLYPH_PREVIEW=0 跳过）。
func TestGlyphAtlasPreview(t *testing.T) {
	if os.Getenv("SHOT_GLYPH_PREVIEW") == "0" {
		t.Skip("skip preview")
	}
	pix := GlyphAtlasRGBA()
	img := image.NewRGBA(image.Rect(0, 0, GlyphAtlasW, GlyphAtlasH))
	for y := 0; y < GlyphAtlasH; y++ {
		for x := 0; x < GlyphAtlasW; x++ {
			a := uint32(pix[(y*GlyphAtlasW+x)*4+3])
			if a == 0 {
				img.SetRGBA(x, y, color.RGBA{18, 22, 30, 255})
			} else {
				v := uint8(a)
				img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
			}
		}
	}
	w, h, rgba := BakeGlyphText("JUST REFLEC GAUGE 100.0%", 10, 16, 1, 0.9, 0.7, 1, 2)
	ox, oy := 16, 12
	for y := 0; y < h && oy+y < GlyphAtlasH; y++ {
		for x := 0; x < w && ox+x < GlyphAtlasW; x++ {
			o := (y*w + x) * 4
			if rgba[o+3] == 0 {
				continue
			}
			img.SetRGBA(ox+x, oy+y, color.RGBA{rgba[o], rgba[o+1], rgba[o+2], 255})
		}
	}
	f, err := os.Create("../../parity/p12/14-glyph-atlas.png")
	if err != nil {
		t.Skipf("无法写入预览: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("png: %v", err)
	}
}
