//go:build windows

package render

import (
	"math"
	"runtime"
	"unsafe"

	"rbeditor/internal/win32"
)

// TextStyle 描述一次文本绘制的样式（数值对应 CSS）。
type TextStyle struct {
	Family     string  // 字体族；空 = "Segoe UI"（中文由系统回退到微软雅黑 UI）
	Size       float32 // CSS font-size（px = DIP）
	Weight     int     // 400 / 500 / 600 / 700 ...
	Color      Color
	Align      int     // 0 左 1 中 2 右
	VAlign     int     // 0 上 1 中 2 下
	LineHeight float32 // CSS line-height（px）；0 = 默认字体行高
	Wrap       bool    // 是否自动换行（默认不换行）
	NoClip     bool    // 是否允许文字溢出绘制矩形（默认裁剪）
	Tabular    bool    // font-variant-numeric: tabular-nums（启用 OpenType tnum）
}

type textMetrics struct {
	Left                             float32
	Top                              float32
	Width                            float32
	WidthIncludingTrailingWhitespace float32
	Height                           float32
	LayoutWidth                      float32
	LayoutHeight                     float32
	MaxBidiReorderingDepth           uint32
	LineCount                        uint32
}

func (st TextStyle) normalized() TextStyle {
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

type textFormatKey struct {
	family   string
	sizeBits uint32
	lineBits uint32
	weight   int
	align    int
	valign   int
	wrap     bool
}

type textLayoutKey struct {
	text    string
	format  uintptr
	wBits   uint32
	hBits   uint32
	opts    uint8
	tabular bool
}

func (r *Renderer) textFormat(st TextStyle) uintptr {
	st = st.normalized()
	key := textFormatKey{
		family: st.Family, sizeBits: math.Float32bits(st.Size), lineBits: math.Float32bits(st.LineHeight),
		weight: st.Weight, align: st.Align, valign: st.VAlign, wrap: st.Wrap,
	}
	if f, ok := r.formats[key]; ok {
		return f
	}
	if r.dwrite == 0 {
		return 0
	}
	// v3.72：私有字体集合不能直接传给 CreateTextFormat；先用系统族占位，
	// 真正的族名与字体集合在 textLayout 创建后由 applyCustomFont 整段覆盖。
	createFamily := st.Family
	if r.fontCollections[st.Family] != 0 {
		createFamily = "Segoe UI"
	}
	family := win32.UTF16(createFamily)
	locale := win32.UTF16("zh-CN")
	var f uintptr
	hr := win32.ComMethod(r.dwrite, dwCreateTextFormat,
		uintptr(unsafe.Pointer(family)),
		0, // 系统字体集合
		uintptr(st.Weight),
		0, // DWRITE_FONT_STYLE_NORMAL
		5, // DWRITE_FONT_STRETCH_NORMAL
		f32(st.Size),
		uintptr(unsafe.Pointer(locale)),
		uintptr(unsafe.Pointer(&f)),
	)
	if win32.ComFailed(hr) || f == 0 {
		return 0
	}
	// DWRITE_TEXT_ALIGNMENT：LEADING=0 TRAILING=1 CENTER=2
	align := uint32(0)
	switch st.Align {
	case 1:
		align = 2
	case 2:
		align = 1
	}
	win32.ComMethod(f, tfSetTextAlignment, uintptr(align))
	// DWRITE_PARAGRAPH_ALIGNMENT：NEAR=0 FAR=1 CENTER=2
	valign := uint32(0)
	switch st.VAlign {
	case 1:
		valign = 2 // CENTER
	case 2:
		valign = 1 // FAR
	}
	win32.ComMethod(f, tfSetParagraphAlignment, uintptr(valign))
	// DWRITE_WORD_WRAPPING：WRAP=0 NO_WRAP=1
	wrap := uintptr(1)
	if st.Wrap {
		wrap = 0
	}
	win32.ComMethod(f, tfSetWordWrapping, wrap)
	if st.LineHeight > 0 {
		// DWRITE_LINE_SPACING_METHOD_UNIFORM = 1；baseline 取行高的 0.8 倍作为初始近似，P4 按 CSS 度量校准
		win32.ComMethod(f, tfSetLineSpacing, 1, f32(st.LineHeight), f32(st.LineHeight*0.8))
	}
	r.formats[key] = f
	return f
}

// textLayout 返回缓存的 IDWriteTextLayout：同类文本只在首次出现时创建布局（含 shaping/换行/对齐
// 与 tabular-nums OpenType 特性），之后每帧直接 DrawTextLayout，避免 D2D DrawText 每帧内部重建布局。
func (r *Renderer) textLayout(text string, format uintptr, family string, w, h float32, opts uintptr, tabular bool) uintptr {
	if format == 0 || r.dwrite == 0 || text == "" {
		return 0
	}
	key := textLayoutKey{
		text: text, format: format, wBits: math.Float32bits(w), hBits: math.Float32bits(h),
		opts: uint8(opts), tabular: tabular,
	}
	if lay, ok := r.layouts[key]; ok {
		return lay
	}
	u := win32.UTF16Slice(text)
	if len(u) == 0 {
		return 0
	}
	var layout uintptr
	hr := win32.ComMethod(r.dwrite, dwCreateTextLayout,
		uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), format,
		f32(w), f32(h), uintptr(unsafe.Pointer(&layout)))
	runtime.KeepAlive(u)
	if win32.ComFailed(hr) || layout == 0 {
		return 0
	}
	r.applyCustomFont(layout, family, len(u))
	if tabular {
		if !r.applyTnum(layout) {
			win32.ComRelease(&layout)
			return 0
		}
	}
	const maxLayouts = 8192
	if len(r.layouts) >= maxLayouts {
		r.layoutEvicts++
		// 达到上限后只淘汰最旧的一小批（而不是一半）：批量 ComRelease 太大时会在一次绘制里
		// 造成几十毫秒卡顿，小批淘汰把释放成本摊平到多帧。
		drop := 256
		if drop > len(r.layoutOrder) {
			drop = len(r.layoutOrder)
		}
		if drop < 1 {
			drop = 1
		}
		for _, old := range r.layoutOrder[:drop] {
			if old == key {
				continue
			}
			if lay, ok := r.layouts[old]; ok {
				win32.ComRelease(&lay)
				delete(r.layouts, old)
			}
		}
		r.layoutOrder = append(r.layoutOrder[:0], r.layoutOrder[drop:]...)
	}
	r.layouts[key] = layout
	r.layoutOrder = append(r.layoutOrder, key)
	return layout
}

// Text 在 rect 内绘制单行/多行文本（坐标与尺寸均为 CSS 逻辑像素）。
func (r *Renderer) Text(text string, rect Rect, st TextStyle) {
	if r.rt == 0 || text == "" || rect.Empty() {
		return
	}
	st = st.normalized()
	format := r.textFormat(st)
	if format == 0 {
		return
	}
	brush := r.solidBrush(st.Color)
	if brush == 0 {
		return
	}
	opts := uintptr(2) // D2D1_DRAW_TEXT_OPTIONS_CLIP
	if st.NoClip {
		opts = 0
	}
	if layout := r.textLayout(text, format, st.Family, rect.W(), rect.H(), opts, st.Tabular); layout != 0 {
		win32.ComMethod(r.rt, rtDrawTextLayout, packPoint(rect.L, rect.T), layout, brush, opts, 0)
		return
	}
	// 布局创建失败时回落到 DrawText（保持原有可用性）。
	u := win32.UTF16Slice(text)
	if len(u) == 0 {
		return
	}
	d := [4]float32{rect.L, rect.T, rect.R, rect.B}
	win32.ComMethod(r.rt, rtDrawText,
		uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), format,
		uintptr(unsafe.Pointer(&d)), brush, opts, 0 /* DWRITE_MEASURING_MODE_NATURAL */)
	runtime.KeepAlive(u)
}

func (r *Renderer) applyTnum(layout uintptr) bool {
	var typo uintptr
	hr := win32.ComMethod(r.dwrite, dwCreateTypography, uintptr(unsafe.Pointer(&typo)))
	if win32.ComFailed(hr) || typo == 0 {
		return false
	}
	// DWRITE_FONT_FEATURE { nameTag, parameter } 为 8 字节结构体，按值占用一个寄存器；
	// DWRITE_MAKE_OPENTYPE_TAG('t','n','u','m')：首字符位于最低字节。
	const tnumTag = uintptr('t' | 'n'<<8 | 'u'<<16 | 'm'<<24)
	const fullRange = uintptr(uint64(0) | uint64(0xFFFFFFFF)<<32)
	hr = win32.ComMethod(typo, typoAddFontFeature, tnumTag|uintptr(1)<<32)
	if win32.ComFailed(hr) {
		win32.ComRelease(&typo)
		return false
	}
	hr = win32.ComMethod(layout, tlSetTypography, typo, fullRange)
	win32.ComRelease(&typo)
	return !win32.ComFailed(hr)
}

// Measure 返回文本在给定样式下的排版尺寸（CSS 逻辑像素）。
func (r *Renderer) Measure(text string, st TextStyle) (float32, float32) {
	st = st.normalized()
	if text == "" {
		return 0, 0
	}
	format := r.textFormat(st)
	if format == 0 || r.dwrite == 0 {
		return 0, 0
	}
	u := win32.UTF16Slice(text)
	if len(u) == 0 {
		return 0, 0
	}
	const big = float32(100000)
	var layout uintptr
	hr := win32.ComMethod(r.dwrite, dwCreateTextLayout,
		uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)), format,
		f32(big), f32(big), uintptr(unsafe.Pointer(&layout)))
	runtime.KeepAlive(u)
	r.applyCustomFont(layout, st.Family, len(u))
	if win32.ComFailed(hr) || layout == 0 {
		return 0, 0
	}
	defer win32.ComRelease(&layout)
	if st.Tabular && r.dwrite != 0 {
		r.applyTnum(layout)
	}
	var m textMetrics
	hr = win32.ComMethod(layout, tlGetMetrics, uintptr(unsafe.Pointer(&m)))
	if win32.ComFailed(hr) {
		return 0, 0
	}
	return m.WidthIncludingTrailingWhitespace, m.Height
}
