package sdl3

import (
	"image"
	"image/draw"
	"math"
	"strings"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"rbeditor/internal/assets"
	"rbeditor/internal/render"
)

// 字形图集：2048×2048 RGBA32（白底透明，alpha 为字形覆盖率）。
const (
	atlasSize = 2048
)

type faceKey struct {
	font  string // "wen" / "jiang"
	sizeQ int32  // 1/16 px 量化字号
}

type fontFace struct {
	face    font.Face
	font    string
	sizeQ   int32
	ascent  float32
	descent float32
}

type glyphKey struct {
	font  string
	sizeQ int32
	r     rune
}

type glyphInfo struct {
	u0, v0, u1, v1    float32
	xoff, yoff        float32
	w, h              int
	adv               float32
	missing           bool
	drawn             bool // 是否已写入图集
	atlasGen          uint32
}

func canonicalFont(family string) (key, file string) {
	switch family {
	case render.FontWenYuan, "文渊宋体", "WenYuan":
		return "wen", "WenYuanSerifSC-Bold.ttf"
	case render.FontJiangCheng, "江城圆体":
		return "jiang", "JiangChengYuanTi-500W.ttf"
	default:
		// 编辑器使用的 Inter / Segoe UI / Cascadia Mono 及空族名统一映射到圆体，
		// 保证 Windows / Android / iOS 三种平台字形与度量完全一致。
		return "jiang", "JiangChengYuanTi-500W.ttf"
	}
}

func otherFont(key string) string {
	if key == "wen" {
		return "jiang"
	}
	return "wen"
}

// HasCustomFont 报告该族名是否由内嵌字体提供（SDL3 后端始终提供两款内嵌字体）。
func (r *Renderer) HasCustomFont(family string) bool {
	switch family {
	case render.FontWenYuan, "文渊宋体", "WenYuan", render.FontJiangCheng, "江城圆体":
		return true
	}
	return false
}

func (r *Renderer) loadTTF(fontKey, file string) *opentype.Font {
	if f := r.ttf[fontKey]; f != nil {
		return f
	}
	data, err := assets.ReadFont(file)
	if err != nil || len(data) == 0 {
		r.ttf[fontKey] = nil
		return nil
	}
	r.fontData[fontKey] = data
	f, err := opentype.Parse(data)
	if err != nil {
		r.ttf[fontKey] = nil
		return nil
	}
	r.ttf[fontKey] = f
	return f
}

func (r *Renderer) faceEntry(fontKey string, sizeQ int32) *fontFace {
	k := faceKey{font: fontKey, sizeQ: sizeQ}
	if f, ok := r.faces[k]; ok {
		return f
	}
	_, file := canonicalFont("")
	if fontKey == "wen" {
		file = "WenYuanSerifSC-Bold.ttf"
	}
	tt := r.loadTTF(fontKey, file)
	if tt == nil {
		r.faces[k] = nil
		return nil
	}
	sz := float64(sizeQ) / 16
	face, err := opentype.NewFace(tt, &opentype.FaceOptions{
		Size:    sz,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		r.faces[k] = nil
		return nil
	}
	m := face.Metrics()
	ff := &fontFace{
		face:    face,
		font:    fontKey,
		sizeQ:   sizeQ,
		ascent:  float32(m.Ascent) / 64,
		descent: float32(m.Descent) / 64,
	}
	r.faces[k] = ff
	return ff
}

func (r *Renderer) ensureAtlas() {
	if r.atlasTex != nil {
		return
	}
	r.atlasW = atlasSize
	r.atlasH = atlasSize
	r.atlasPix = make([]byte, r.atlasW*r.atlasH*4)
	r.atlasX = 1
	r.atlasY = 1
	r.atlasRow = 0
	tex := sdl.CreateTexture(r.sr, sdl.PixelFormatRGBA32, sdl.TextureAccessStreaming, int32(r.atlasW), int32(r.atlasH))
	if tex != nil {
		_ = sdl.SetTextureBlendMode(tex, sdl.BlendModeBlend)
		_ = sdl.SetTextureScaleMode(tex, sdl.ScaleModeLinear)
	}
	r.atlasTex = tex
}

// rasterGlyph 把单个字形光栅化成 alpha 覆盖率数组。
func rasterGlyph(face font.Face, ch rune) (w, h int, xoff, yoff, adv float32, alpha []byte, ok bool) {
	if face == nil {
		return 0, 0, 0, 0, 0, nil, false
	}
	dr, mask, maskp, advance, ok := face.Glyph(fixed.Point26_6{}, ch)
	if !ok {
		return 0, 0, 0, 0, 0, nil, false
	}
	adv = float32(advance) / 64
	w, h = dr.Dx(), dr.Dy()
	xoff = float32(dr.Min.X)
	yoff = float32(dr.Min.Y)
	if w <= 0 || h <= 0 || mask == nil {
		return 0, 0, xoff, yoff, adv, nil, true
	}
	dst := image.NewAlpha(image.Rect(0, 0, w, h))
	draw.DrawMask(dst, dst.Bounds(), image.White, image.Point{}, mask, maskp, draw.Src)
	alpha = make([]byte, w*h)
	for y := 0; y < h; y++ {
		row := dst.Pix[y*dst.Stride : y*dst.Stride+w]
		copy(alpha[y*w:(y+1)*w], row)
	}
	return w, h, xoff, yoff, adv, alpha, true
}

// glyphFor 返回指定字体中某个字形的图集信息；字体缺字时返回 missing。
func (r *Renderer) glyphFor(fontKey string, sizeQ int32, ch rune) glyphInfo {
	k := glyphKey{font: fontKey, sizeQ: sizeQ, r: ch}
	if g, ok := r.glyphs[k]; ok {
		return g
	}
	ff := r.faceEntry(fontKey, sizeQ)
	if ff == nil {
		g := glyphInfo{missing: true}
		r.glyphs[k] = g
		return g
	}
	w, h, xoff, yoff, adv, alpha, ok := rasterGlyph(ff.face, ch)
	if !ok {
		g := glyphInfo{missing: true, adv: float32(sizeQ) / 16 * 0.5}
		r.glyphs[k] = g
		return g
	}
	g := glyphInfo{xoff: xoff, yoff: yoff, w: w, h: h, adv: adv, drawn: true}
	if w > 0 && h > 0 {
		r.ensureAtlas()
		if r.atlasTex == nil {
			g.w, g.h = 0, 0
			r.glyphs[k] = g
			return g
		}
		if r.atlasX+w+1 > r.atlasW {
			r.atlasX = 1
			r.atlasY += r.atlasRow + 1
			r.atlasRow = 0
		}
		if r.atlasY+h+1 > r.atlasH {
			// 图集耗尽（极少数超长多语言场景）：放弃该字形绘制，避免中途重置导致旧批次串图。
			g.missing = true
			g.drawn = false
			g.w, g.h = 0, 0
			r.glyphs[k] = g
			return g
		}
		ax, ay := r.atlasX, r.atlasY
		r.atlasX += w + 1
		if h > r.atlasRow {
			r.atlasRow = h
		}
		aw := r.atlasW
		for y := 0; y < h; y++ {
			src := alpha[y*w : (y+1)*w]
			dstOff := ((ay+y)*aw + ax) * 4
			for x := 0; x < w; x++ {
				a := src[x]
				if a != 0 {
					r.atlasPix[dstOff+x*4+0] = 255
					r.atlasPix[dstOff+x*4+1] = 255
					r.atlasPix[dstOff+x*4+2] = 255
					r.atlasPix[dstOff+x*4+3] = a
				}
			}
		}
		rc := sdl.Rect{X: int32(ax), Y: int32(ay), W: int32(w), H: int32(h)}
		ptr := unsafe.Add(unsafe.Pointer(&r.atlasPix[0]), ((ay*aw+ax)*4))
		sdl.UpdateTexture(r.atlasTex, &rc, ptr, int32(aw*4))
		g.u0 = float32(ax) / float32(aw)
		g.v0 = float32(ay) / float32(r.atlasH)
		g.u1 = float32(ax+w) / float32(aw)
		g.v1 = float32(ay+h) / float32(r.atlasH)
	}
	r.glyphs[k] = g
	return g
}

// resolveGlyph 先查主字体，缺字时回落到另一款内嵌字体。
func (r *Renderer) resolveGlyph(primary string, sizeQ int32, ch rune) (glyphInfo, string) {
	g := r.glyphFor(primary, sizeQ, ch)
	if !g.missing {
		return g, primary
	}
	alt := otherFont(primary)
	g2 := r.glyphFor(alt, sizeQ, ch)
	if !g2.missing {
		return g2, alt
	}
	return glyphInfo{missing: true, adv: float32(sizeQ) / 16 * 0.5}, primary
}

func normalizeStyle(st render.TextStyle) render.TextStyle {
	if st.Family == "" {
		st.Family = "Segoe UI"
	}
	if st.Size <= 0 {
		st.Size = 12
	}
	if st.Weight <= 0 {
		st.Weight = 400
	}
	return st
}

func sizeQuantized(size float32) int32 {
	if size <= 0 {
		size = 12
	}
	q := int32(math.Round(float64(size) * 16))
	if q < 1 {
		q = 1
	}
	return q
}

func defaultLineHeight(st render.TextStyle) float32 {
	if st.LineHeight > 0 {
		return st.LineHeight
	}
	return st.Size * 1.2
}

func (r *Renderer) kern(primary string, sizeQ int32, a, b rune) float32 {
	if a == 0 || b == 0 {
		return 0
	}
	ff := r.faceEntry(primary, sizeQ)
	if ff == nil {
		return 0
	}
	return float32(ff.face.Kern(a, b)) / 64
}

func (r *Renderer) lineWidth(primary string, sizeQ int32, line string) float32 {
	var w float32
	var prev rune
	for _, ch := range line {
		w += r.kern(primary, sizeQ, prev, ch)
		g, _ := r.resolveGlyph(primary, sizeQ, ch)
		w += g.adv
		prev = ch
	}
	return w
}

// wrapLines 把文本按换行符/宽度拆成多行。
func (r *Renderer) wrapLines(text string, maxW float32, wrap bool, primary string, sizeQ int32) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	paras := strings.Split(text, "\n")
	if !wrap || maxW <= 0 {
		return paras
	}
	var out []string
	for _, para := range paras {
		if para == "" {
			out = append(out, "")
			continue
		}
		runes := []rune(para)
		start := 0
		curW := float32(0)
		lastSpace := -1
		var prev rune
		for i := 0; i < len(runes); i++ {
			ch := runes[i]
			adv := r.kern(primary, sizeQ, prev, ch)
			g, _ := r.resolveGlyph(primary, sizeQ, ch)
			adv += g.adv
			if curW+adv > maxW && i > start {
				// 优先在最近的空格处折行，避免截断英文单词。
				cut := i
				nextStart := i
				if lastSpace >= start {
					cut = lastSpace
					nextStart = lastSpace + 1
				}
				out = append(out, string(runes[start:cut]))
				// 跳过折行后的前导空格
				for nextStart < len(runes) && runes[nextStart] == ' ' {
					nextStart++
				}
				start = nextStart
				curW = 0
				prev = 0
				lastSpace = -1
				// 重新从新行起点累计到当前字符
				for j := start; j <= i; j++ {
					curW += r.kern(primary, sizeQ, prev, runes[j])
					gj, _ := r.resolveGlyph(primary, sizeQ, runes[j])
					curW += gj.adv
					if runes[j] == ' ' {
						lastSpace = j
					}
					prev = runes[j]
				}
				continue
			}
			curW += adv
			if ch == ' ' {
				lastSpace = i
			}
			prev = ch
		}
		if start < len(runes) {
			out = append(out, string(runes[start:]))
		} else if len(out) == 0 {
			out = append(out, "")
		}
	}
	return out
}

// Measure 返回单行（含显式换行）文本尺寸，语义与 D2D 版对齐。
func (r *Renderer) Measure(text string, st render.TextStyle) (float32, float32) {
	if text == "" {
		return 0, 0
	}
	st = normalizeStyle(st)
	primary, _ := canonicalFont(st.Family)
	sizeQ := sizeQuantized(st.Size)
	lines := r.wrapLines(text, 0, false, primary, sizeQ)
	maxW := float32(0)
	for _, ln := range lines {
		if w := r.lineWidth(primary, sizeQ, ln); w > maxW {
			maxW = w
		}
	}
	lineH := defaultLineHeight(st)
	if lineH <= 0 {
		lineH = st.Size * 1.2
	}
	h := lineH * float32(len(lines))
	if len(lines) > 1 {
		h = lineH * float32(len(lines))
	}
	return maxW, h
}

func (r *Renderer) drawTextLine(line string, x, baseline float32, col render.Color, primary string, sizeQ int32) {
	if line == "" || r.atlasTex == nil {
		return
	}
	penX := x
	var prev rune
	for _, ch := range line {
		penX += r.kern(primary, sizeQ, prev, ch)
		g, _ := r.resolveGlyph(primary, sizeQ, ch)
		if g.drawn && g.w > 0 && g.h > 0 {
			x0 := penX + g.xoff
			y0 := baseline + g.yoff
			x1 := x0 + float32(g.w)
			y1 := y0 + float32(g.h)
			r.addQuad(r.atlasTex,
				r.vertex(x0, y0, col, g.u0, g.v0),
				r.vertex(x1, y0, col, g.u1, g.v0),
				r.vertex(x1, y1, col, g.u1, g.v1),
				r.vertex(x0, y1, col, g.u0, g.v1),
			)
		}
		penX += g.adv
		prev = ch
	}
}

// Text 在 rect 内绘制文本，对齐 / 换行 / 裁剪语义与 D2D 版保持一致。
func (r *Renderer) Text(text string, rect render.Rect, st render.TextStyle) {
	if text == "" || rect.Empty() {
		return
	}
	st = normalizeStyle(st)
	primary, _ := canonicalFont(st.Family)
	sizeQ := sizeQuantized(st.Size)
	lineH := defaultLineHeight(st)
	lines := r.wrapLines(text, rect.W(), st.Wrap, primary, sizeQ)
	if len(lines) == 0 {
		return
	}
	totalH := lineH * float32(len(lines))
	top := rect.T
	switch st.VAlign {
	case 1:
		top = rect.T + (rect.H()-totalH)/2
	case 2:
		top = rect.B - totalH
	}
	ff := r.faceEntry(primary, sizeQ)
	ascent := st.Size * 0.88
	if ff != nil {
		ascent = ff.ascent
	}
	if !st.NoClip {
		r.PushClip(rect)
		defer r.PopClip()
	}
	y := top
	for _, ln := range lines {
		w := r.lineWidth(primary, sizeQ, ln)
		x := rect.L
		switch st.Align {
		case 1:
			x = rect.L + (rect.W()-w)/2
		case 2:
			x = rect.R - w
		}
		// 基线：行盒内垂直居中字形自身行高（近似 CSS line-height 布局）。
		baseline := y + (lineH-(ascent+float32(0)))/2 + ascent
		if ff != nil {
			baseline = y + (lineH-(ff.ascent+ff.descent))/2 + ff.ascent
		}
		r.drawTextLine(ln, x, baseline, st.Color, primary, sizeQ)
		y += lineH
	}
}
