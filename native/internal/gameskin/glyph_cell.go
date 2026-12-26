package gameskin

import "math"

// BakeGlyphCell 按与 BakeGlyphText 完全相同的 shader_9 采样/排版规则烘焙单个字符的 quad 位图：
// 宽 round(charStep)、高 ceil(cellH) 物理像素，直通 RGBA（RGB=角色 r,g,b，A=字形覆盖度）。
// 空格/未知字符返回 0,0,nil（调用方按 GlyphAdvance 正常推进光标即可）。
//
// 用途：HUD 文字（分数/百分比/连击等）每个字符只烘焙一次并缓存，整串绘制时按 GlyphAdvance 排布，
// 数值每帧/每次命中变化也不需要重新烘焙整串文字，彻底消除演奏中的字形烘焙卡顿。
func BakeGlyphCell(ch byte, charStep, cellH, r, g, b float32) (int, int, []byte) {
	idx := GlyphIndex(ch)
	if idx < 0 || charStep <= 0 || cellH <= 0 {
		return 0, 0, nil
	}
	atlas := glyphAtlasPixels()
	qw := int(math.Round(float64(charStep)))
	if qw < 1 {
		qw = 1
	}
	H := int(math.Ceil(float64(cellH)))
	if H < 1 {
		return 0, 0, nil
	}
	out := make([]byte, qw*H*4)
	pr := byte(clamp01f(r) * 255)
	pg := byte(clamp01f(g) * 255)
	pb := byte(clamp01f(b) * 255)
	cellCol, cellRow := idx%GlyphAtlasCol, idx/GlyphAtlasCol
	for dy := 0; dy < H; dy++ {
		for dx := 0; dx < qw; dx++ {
			var cov float32
			const ss = 3
			for sy := 0; sy < ss; sy++ {
				py := (float32(dy) + (float32(sy)+0.5)/ss) / cellH
				if py < 0.01 {
					py = 0.01
				} else if py > 0.99 {
					py = 0.99
				}
				ty := float64((float32(cellRow)+py)*GlyphCellH) - 0.5
				for sx := 0; sx < ss; sx++ {
					px := (float32(dx) + (float32(sx)+0.5)/ss) / float32(qw)
					if px < 0.01 {
						px = 0.01
					} else if px > 0.99 {
						px = 0.99
					}
					tx := float64((float32(cellCol)+px)*GlyphCellW) - 0.5
					cov += sampleAtlasAlpha(atlas, tx, ty)
				}
			}
			cov /= ss * ss
			if cov <= 0 {
				continue
			}
			off := (dy*qw + dx) * 4
			out[off] = pr
			out[off+1] = pg
			out[off+2] = pb
			out[off+3] = byte(cov*255.0 + 0.5)
		}
	}
	return qw, H, out
}