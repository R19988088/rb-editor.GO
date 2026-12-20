// Code generated from libandroid_platform.so (ReflecBeatNext v1.2.0) — DO NOT EDIT MANUALLY.
//
// glyphAtlas 反推（v3.2）：
//   - glyphCharacters @ ELF 0x2e310：42 个字形，顺序为 0-9 / A-Z / . % ! / + -
//   - rasterizeGlyphAtlas @ 0x5b548 / glyphStrokes @ 0x5e034：42 段笔画折线（标称 0..10 坐标）
//     以 10 为画布；x'=5+0.72*(x-5)、y'=5+0.78*(y-5)；描边半径 0.69、羽化 0.09，
//     每字形占 128x160 像素，图集 8x6 = 1024x960；像素 alpha=clamp((0.69-d)/0.09,0,1)。
//   - fallbackAdvances @ ELF 0x2a5f0：42 个字形步进（相对字号），空格/未知字符 0.34。
//   - shader_9 shape 1：uv=(vec2(cellCol,cellRow)+clamp(p,0.01,0.99))/vec2(8,6)。
package gameskin

import (
	"math"
	"sync"
)

const (
	GlyphAtlasW   = 1024
	GlyphAtlasH   = 960
	GlyphCellW    = 128
	GlyphCellH    = 160
	GlyphAtlasCol = 8
	GlyphAtlasRow = 6
	glyphCount    = 42
)

// GlyphOrder 是图集 42 个格子的字符顺序（glyphCharacters）。
const GlyphOrder = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ.%!/+-"

// GlyphAdvances 是 fallbackAdvances（每个字形的步进/字号，单位与字号 param_3 相同）。
var GlyphAdvances = [glyphCount]float32{
	0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70,
	0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.27, 0.60,
	0.70, 0.61, 0.76, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70, 0.70,
	0.70, 0.70, 0.76, 0.70, 0.70, 0.70, 0.25, 0.70, 0.25, 0.60,
	0.60, 0.60,
}

// 标点索引表 DAT_0012f7ec：输入字节为 ch-'!'（0..14），映射到图集索引。
var glyphPunctIndex = [15]int{38, -1, -1, -1, 37, -1, -1, -1, -1, -1, 40, -1, 41, 36, 39}

type glyphPoint struct{ x, y float32 }

// glyphStrokes 是 glyphStrokes @ 0x5e034 的 42 个字形折线（标称 0..10 坐标）。
// 注意：原版 rasterizer 的 lambda 跳过点数 <=1 的折线，因此 '.' 与 '!' 的点不出像素，
// 这里按原版数据保留（'.' 为单点折线，绘制时同样跳过），不做“修正”。
var glyphStrokes = map[byte][][]glyphPoint{
	'0': {{{5, 1}, {6.34, 1.3}, {7.47, 2.17}, {8.23, 3.47}, {8.5, 5}, {8.23, 6.53}, {7.47, 7.83}, {6.34, 8.7}, {5, 9}, {3.66, 8.7}, {2.53, 7.83}, {1.77, 6.53}, {1.5, 5}, {1.77, 3.47}, {2.53, 2.17}, {3.66, 1.3}, {5, 1}}},
	'1': {{{3.1, 2.6}, {5.6, 1}, {5.6, 9}}},
	'2': {{{1.6, 2.5}, {3.2, 1}, {6.7, 1}, {8.4, 2.5}, {8.1, 4}, {1.6, 9}, {8.4, 9}}},
	'3': {{{1.7, 1.5}, {3.8, 1}, {6.5, 1}, {8.4, 2.2}, {8, 3.8}, {5.7, 4.7}, {8.4, 6}, {8.4, 7.6}, {6.5, 9}, {3.3, 9}, {1.5, 8}}},
	'4': {{{6.7, 1}, {1.3, 6.6}, {8.7, 6.6}}, {{6.8, 3.8}, {6.8, 9}}},
	'5': {{{8.1, 1}, {2.3, 1}, {1.9, 4.5}, {5.8, 4.3}, {8.3, 5.6}, {8.3, 7.4}, {6.5, 9}, {3.2, 9}, {1.5, 8}}},
	'6': {{{8, 1.5}, {5.3, 1}, {2.6, 2.2}, {1.5, 4.6}, {1.6, 7.1}, {3.5, 9}, {6.6, 9}, {8.4, 7.4}, {8.4, 5.7}, {6.6, 4.5}, {3.4, 4.5}, {1.8, 5.5}}},
	'7': {{{1.5, 1}, {8.5, 1}, {4, 9}}},
	'8': {{{3.8, 4.6}, {1.9, 3.5}, {1.9, 2.1}, {3.5, 1}, {6.5, 1}, {8.1, 2.1}, {8.1, 3.5}, {6.2, 4.6}, {3.8, 4.6}, {1.5, 6}, {1.5, 7.5}, {3.4, 9}, {6.6, 9}, {8.5, 7.5}, {8.5, 6}, {6.2, 4.6}}},
	'9': {{{2, 8.5}, {4.7, 9}, {7.4, 7.8}, {8.5, 5.4}, {8.4, 2.9}, {6.5, 1}, {3.4, 1}, {1.6, 2.6}, {1.6, 4.3}, {3.4, 5.5}, {6.6, 5.5}, {8.2, 4.5}}},
	'A': {{{1.1, 9}, {4.7, 1}, {5.3, 1}, {8.9, 9}}, {{2.7, 6}, {7.3, 6}}},
	'B': {{{1.8, 9}, {1.8, 1}, {6.5, 1}, {8, 2.2}, {8, 3.5}, {6.5, 4.7}, {1.8, 4.7}}, {{6.5, 4.7}, {8.5, 6}, {8.5, 7.7}, {6.7, 9}, {1.8, 9}}},
	'C': {{{8.5, 2}, {6.5, 1}, {3.5, 1}, {1.5, 3}, {1.5, 7}, {3.5, 9}, {6.5, 9}, {8.5, 8}}},
	'D': {{{1.7, 1}, {5.8, 1}, {8.4, 3}, {8.4, 7}, {5.8, 9}, {1.7, 9}, {1.7, 1}}},
	'E': {{{8, 1}, {2, 1}, {2, 9}, {8, 9}}, {{2, 5}, {6.8, 5}}},
	'F': {{{8.4, 1}, {2.2, 1}, {2.2, 9}}, {{2.2, 5}, {7, 5}}},
	'G': {{{8.4, 2}, {6.6, 1}, {3.4, 1}, {1.5, 3}, {1.5, 7}, {3.5, 9}, {6.5, 9}, {8.5, 7.8}, {8.5, 5.5}, {5, 5.5}}},
	'H': {{{1.7, 1}, {1.7, 9}}, {{8.3, 1}, {8.3, 9}}, {{1.7, 5}, {8.3, 5}}},
	'I': {{{5, 1}, {5, 9}}},
	'J': {{{8, 1}, {8, 7}, {6.5, 9}, {3.5, 9}, {2, 7.4}}},
	'K': {{{1.8, 1}, {1.8, 9}}, {{8.3, 1}, {2, 6}, {8.4, 9}}},
	'L': {{{2, 1}, {2, 9}, {8.5, 9}}},
	'M': {{{1.2, 9}, {1.2, 1}, {5, 5.8}, {8.8, 1}, {8.8, 9}}},
	'N': {{{1.7, 9}, {1.7, 1}, {8.3, 9}, {8.3, 1}}},
	'O': {{{3.7, 1}, {6.3, 1}, {8.6, 3}, {8.6, 7}, {6.3, 9}, {3.7, 9}, {1.4, 7}, {1.4, 3}, {3.7, 1}}},
	'P': {{{1.9, 9}, {1.9, 1}, {6.5, 1}, {8.4, 2.4}, {8.4, 3.8}, {6.5, 5.2}, {1.9, 5.2}}},
	'Q': {{{3.7, 1}, {6.3, 1}, {8.6, 3}, {8.6, 7}, {6.3, 9}, {3.7, 9}, {1.4, 7}, {1.4, 3}, {3.7, 1}}, {{5.7, 6.8}, {8.8, 9.3}}},
	'R': {{{1.9, 9}, {1.9, 1}, {6.5, 1}, {8.4, 2.3}, {8.4, 3.8}, {6.5, 5.1}, {1.9, 5.1}}, {{5.2, 5.1}, {8.7, 9}}},
	'S': {{{8.4, 2}, {6.3, 1}, {3.2, 1}, {1.7, 2.2}, {1.7, 3.6}, {3.2, 4.5}, {6.8, 5.4}, {8.4, 6.4}, {8.4, 7.7}, {6.8, 9}, {3.3, 9}, {1.5, 8}}},
	'T': {{{1.3, 1}, {8.7, 1}}, {{5, 1}, {5, 9}}},
	'U': {{{1.7, 1}, {1.7, 7.2}, {3.6, 9}, {6.4, 9}, {8.3, 7.2}, {8.3, 1}}},
	'V': {{{1.2, 1}, {4.7, 9}, {5.3, 9}, {8.8, 1}}},
	'W': {{{1, 1}, {2.5, 9}, {3, 9}, {5, 4.5}, {7, 9}, {7.5, 9}, {9, 1}}},
	'X': {{{1.4, 1}, {8.6, 9}}, {{8.6, 1}, {1.4, 9}}},
	'Y': {{{1.4, 1}, {5, 5.2}, {8.6, 1}}, {{5, 5.2}, {5, 9}}},
	'Z': {{{1.5, 1}, {8.5, 1}, {1.5, 9}, {8.5, 9}}},
	'.': nil,
	'%': {{{1.6, 9}, {8.4, 1}}, {{3, 1}, {4.2, 1.7}, {4.2, 2.8}, {3, 3.5}, {1.8, 2.8}, {1.8, 1.7}, {3, 1}}, {{7, 6.5}, {8.2, 7.2}, {8.2, 8.3}, {7, 9}, {5.8, 8.3}, {5.8, 7.2}, {7, 6.5}}},
	'!': {{{5, 1}, {5, 6.7}}, {{5, 8.9}}},
	'/': {{{2, 9}, {8, 1}}},
	'+': {{{2, 5}, {8, 5}}, {{5, 2}, {5, 8}}},
	'-': {{{2, 5}, {8, 5}}},
}

// GlyphIndex 返回字符在图集中的格子索引（0..41）；空格或未知字符返回 -1。
func GlyphIndex(ch byte) int {
	if ch >= '0' && ch <= '9' {
		return int(ch - '0')
	}
	if ch >= 'A' && ch <= 'Z' {
		return int(ch-'A') + 10
	}
	if ch >= '!' && ch <= '/' {
		return glyphPunctIndex[ch-'!']
	}
	return -1
}

// GlyphAdvance 返回字符的排版步进（以字号 charStep 为单位）；空格/未知字符为 0.34。
func GlyphAdvance(ch byte) float32 {
	if i := GlyphIndex(ch); i >= 0 {
		return GlyphAdvances[i]
	}
	return 0.34
}

// GlyphMeasure 返回字符串宽度（charStep 单位）。对应 FUN_0016f680 的宽度累加。
func GlyphMeasure(text string) float32 {
	var w float32
	for i := 0; i < len(text); i++ {
		w += GlyphAdvance(text[i])
	}
	return w
}

var (
	glyphAtlasOnce sync.Once
	glyphAtlasPix  []byte
)

// glyphAtlasPixels 返回只读图集底层切片（内部烘焙复用，避免每次复制 4 MB）。
func glyphAtlasPixels() []byte {
	glyphAtlasOnce.Do(func() {
		glyphAtlasPix = rasterizeGlyphAtlas()
	})
	return glyphAtlasPix
}

// GlyphAtlasRGBA 返回按原版 rasterizeGlyphAtlas 程序化生成的 1024x960 直通 RGBA 图集（白色 + alpha）。
func GlyphAtlasRGBA() []byte {
	src := glyphAtlasPixels()
	out := make([]byte, len(src))
	copy(out, src)
	return out
}

func rasterizeGlyphAtlas() []byte {
	buf := make([]byte, GlyphAtlasW*GlyphAtlasH*4)
	for i := 0; i < glyphCount; i++ {
		rasterizeGlyph(buf, i, glyphStrokes[GlyphOrder[i]])
	}
	return buf
}

func rasterizeGlyph(buf []byte, idx int, strokes [][]glyphPoint) {
	col, row := idx%GlyphAtlasCol, idx/GlyphAtlasCol
	const (
		radius  = 0.69
		feather = 0.09
	)
	for _, poly := range strokes {
		if len(poly) < 2 {
			continue // 原版 lambda: 点数 <=1 直接返回
		}
		pts := make([]glyphPoint, len(poly))
		for i, p := range poly {
			pts[i] = glyphPoint{5.0 + 0.72*(p.x-5.0), 5.0 + 0.78*(p.y-5.0)}
		}
		for si := 0; si+1 < len(pts); si++ {
			x1, y1 := pts[si].x, pts[si].y
			x2, y2 := pts[si+1].x, pts[si+1].y
			minX, maxX := x1, x2
			if maxX < minX {
				minX, maxX = maxX, minX
			}
			minY, maxY := y1, y2
			if maxY < minY {
				minY, maxY = maxY, minY
			}
			x0 := int((minX - radius) * float32(GlyphCellW) / 10.0)
			if x0 < 16 {
				x0 = 16
			}
			x1i := int((maxX + radius) * float32(GlyphCellW) / 10.0)
			if x1i > 112 {
				x1i = 112
			}
			y0 := int((minY - radius) * float32(GlyphCellH) / 10.0)
			if y0 < 16 {
				y0 = 16
			}
			y1i := int((maxY + radius) * float32(GlyphCellH) / 10.0)
			if y1i > 144 {
				y1i = 144
			}
			vx, vy := x2-x1, y2-y1
			l2 := vx*vx + vy*vy
			for py := y0; py < y1i; py++ {
				sy := (float32(py) + 0.5) * 10.0 / float32(GlyphCellH)
				for px := x0; px < x1i; px++ {
					sx := (float32(px) + 0.5) * 10.0 / float32(GlyphCellW)
					var d float32
					if l2 == 0 {
						d = float32(math.Hypot(float64(sx-x1), float64(sy-y1)))
					} else {
						t := ((sx-x1)*vx + (sy-y1)*vy) / l2
						if t < 0 {
							t = 0
						} else if t > 1 {
							t = 1
						}
						d = float32(math.Hypot(float64(sx-(x1+t*vx)), float64(sy-(y1+t*vy))))
					}
					a := (radius - d) / feather
					if a <= 0 {
						continue
					}
					if a > 1 {
						a = 1
					}
					v := byte(int(a * 255.0))
					off := (col*GlyphCellW + px) + (row*GlyphCellH+py)*GlyphAtlasW
					off *= 4
					for c := 0; c < 4; c++ {
						if buf[off+c] < v {
							buf[off+c] = v
						}
					}
				}
			}
		}
	}
}

// GlyphTextMetrics 返回 FUN_0016f680 排版下的位图尺寸（未乘 pixelScale）。
// charStep 为字形步进（param_3），cellH 为字高（param_4）。空字符串返回 0,0。
func GlyphTextMetrics(text string, charStep, cellH float32) (float32, float32) {
	if len(text) == 0 || charStep <= 0 || cellH <= 0 {
		return 0, 0
	}
	return GlyphMeasure(text) * charStep, cellH
}

// BakeGlyphText 按 shader_9 shape1 + FUN_0016f680 的排版烘焙官方字形文字位图（直通 RGBA）。
// 返回 w,h 与 RGBA 字节（RGB 为 paint.rgb，A=glyphAlpha*paint.a）。
// 原版 rightAlign 是 RTL 排布 + flipX，与 LTR 正常排布视觉等价；这里统一输出正常阅读方向。
func BakeGlyphText(text string, charStep, cellH float32, r, g, b, a float32, pixelScale int) (int, int, []byte) {
	if len(text) == 0 || charStep <= 0 || cellH <= 0 {
		return 0, 0, nil
	}
	if pixelScale < 1 {
		pixelScale = 1
	}
	atlas := glyphAtlasPixels()
	step := charStep * float32(pixelScale)
	ch := cellH * float32(pixelScale)
	totalW := float32(math.Ceil(float64(GlyphMeasure(text) * step)))
	H := int(math.Ceil(float64(ch)))
	if totalW < 1 || H < 1 {
		return 0, 0, nil
	}
	W := int(totalW)
	out := make([]byte, W*H*4)
	pr := byte(clamp01f(r) * 255)
	pg := byte(clamp01f(g) * 255)
	pb := byte(clamp01f(b) * 255)
	pa := clamp01f(a)
	cursor := float32(0)
	for i := 0; i < len(text); i++ {
		chByte := text[i]
		adv := GlyphAdvance(chByte)
		idx := GlyphIndex(chByte)
		advPx := adv * step
		if idx >= 0 {
			// FUN_0016f680: 字形 quad 宽 = step（param_3），高 = ch（param_4），
			// x = cursor + (advPx-step)/2
			qx0 := int(math.Round(float64(cursor + (advPx-step)*0.5)))
			qw := int(math.Round(float64(step)))
			if qw < 1 {
				qw = 1
			}
			cellCol, cellRow := idx%GlyphAtlasCol, idx/GlyphAtlasCol
			for dy := 0; dy < H; dy++ {
				for dx := 0; dx < qw; dx++ {
					x := qx0 + dx
					if x < 0 || x >= W {
						continue
					}
					// 3×3 超采样：小字号（如 HUD 的 RIVAL / 11s 标签）单点采样会漏掉
					// 细竖笔（L 的竖线），改按像素覆盖面积累积图集 alpha。
					var cov float32
					const ss = 3
					for sy := 0; sy < ss; sy++ {
						py := (float32(dy) + (float32(sy)+0.5)/ss) / ch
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
					off := (dy*W + x) * 4
					out[off] = pr
					out[off+1] = pg
					out[off+2] = pb
					out[off+3] = byte(cov*pa*255.0 + 0.5)
				}
			}
		}
		cursor += advPx
	}
	return W, H, out
}

func sampleAtlasAlpha(atlas []byte, x, y float64) float32 {
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x > GlyphAtlasW-1.001 {
		x = GlyphAtlasW - 1.001
	}
	if y > GlyphAtlasH-1.001 {
		y = GlyphAtlasH - 1.001
	}
	x0, y0 := int(x), int(y)
	fx, fy := float32(x-float64(x0)), float32(y-float64(y0))
	at := func(px, py int) float32 {
		if px < 0 {
			px = 0
		}
		if py < 0 {
			py = 0
		}
		if px >= GlyphAtlasW {
			px = GlyphAtlasW - 1
		}
		if py >= GlyphAtlasH {
			py = GlyphAtlasH - 1
		}
		return float32(atlas[(py*GlyphAtlasW+px)*4+3]) / 255.0
	}
	a00, a10 := at(x0, y0), at(x0+1, y0)
	a01, a11 := at(x0, y0+1), at(x0+1, y0+1)
	top := a00*(1-fx) + a10*fx
	bot := a01*(1-fx) + a11*fx
	return top*(1-fy) + bot*fy
}

func clamp01f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
