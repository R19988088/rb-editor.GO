package ui

import (
	"math"
	"strings"
	"time"

	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

// ── 自绘单行文本输入控件（P6）────────────────────────────────────────────
//
// 对应网页版的 <input>：支持光标、选区、Ctrl+A/C/V/X、Home/End、Shift 选择、
// 中文输入法上屏（wm ime）、Tab 焦点切换；数字输入框过滤非法字符。

type textInput struct {
	text        []rune
	caret       int
	anchor      int
	numeric     bool
	readonly    bool
	maxLen      int
	placeholder string

	// 绘制期几何（每次绘制刷新，供命中检测复用）
	scroll   float32
	box      render.Rect
	padX     float32
	fontSize float32
	selDrag  bool
}

func newInput(text string, numeric bool) *textInput {
	in := &textInput{numeric: numeric, padX: 9, fontSize: 12}
	in.SetText(text)
	return in
}

func (in *textInput) SetText(s string) {
	in.text = []rune(s)
	in.caret = len(in.text)
	in.anchor = in.caret
	in.scroll = 0
	in.selDrag = false
}

func (in *textInput) String() string { return string(in.text) }

func (in *textInput) hasSel() bool { return in.anchor != in.caret }

func (in *textInput) selRange() (int, int) {
	if in.anchor <= in.caret {
		return in.anchor, in.caret
	}
	return in.caret, in.anchor
}

func (in *textInput) selectAll() {
	in.anchor = 0
	in.caret = len(in.text)
}

// deleteSel 删除选区文本并返回是否有改动。
func (in *textInput) deleteSel() bool {
	if !in.hasSel() {
		return false
	}
	a, b := in.selRange()
	out := make([]rune, 0, len(in.text)-(b-a))
	out = append(out, in.text[:a]...)
	out = append(out, in.text[b:]...)
	in.text = out
	in.caret = a
	in.anchor = a
	return true
}

func (in *textInput) accepts(r rune) bool {
	if in.readonly {
		return false
	}
	if in.maxLen > 0 && len(in.text) >= in.maxLen && !in.hasSel() {
		return false
	}
	if !in.numeric {
		return r >= 32 && r != 127
	}
	if r >= '0' && r <= '9' {
		return true
	}
	if r == '.' {
		// 只允许一个小数点
		for _, c := range in.text {
			if c == '.' {
				return false
			}
		}
		return true
	}
	if r == '-' {
		// 只允许出现在开头且只有一个
		return in.caret == 0 && !strings.ContainsRune(string(in.text), '-')
	}
	return false
}

// insertText 插入文本（会替换选区），返回是否改动。
func (in *textInput) insertText(s string) bool {
	if in.readonly || s == "" {
		return false
	}
	var add []rune
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' {
			continue
		}
		if !in.numeric {
			add = append(add, r)
			continue
		}
		switch {
		case r >= '0' && r <= '9':
			add = append(add, r)
		case r == '-' && in.caret == 0 && !strings.ContainsRune(string(in.text), '-'):
			add = append(add, r)
		case r == '.' && !strings.ContainsRune(string(in.text), '.') && !strings.ContainsRune(string(add), '.'):
			// accepts() 放行小数点，这里也要保留（BPM 等数值字段允许小数）
			add = append(add, r)
		}
	}
	if len(add) == 0 {
		return false
	}
	in.deleteSel()
	idx := in.caret
	out := make([]rune, 0, len(in.text)+len(add))
	out = append(out, in.text[:idx]...)
	out = append(out, add...)
	out = append(out, in.text[idx:]...)
	in.text = out
	in.caret = idx + len(add)
	in.anchor = in.caret
	return true
}

func (in *textInput) moveCaret(to int, extend bool) {
	if to < 0 {
		to = 0
	}
	if to > len(in.text) {
		to = len(in.text)
	}
	in.caret = to
	if !extend {
		in.anchor = to
	}
}

// runeOffsets 返回每个字符起点的 x 偏移（相对文本起点）以及末尾偏移。
func (a *App) runeOffsets(in *textInput, st render.TextStyle) []float32 {
	out := make([]float32, len(in.text)+1)
	var x float32
	for i, r := range in.text {
		out[i] = x
		x += a.measure(string(r), st)
	}
	out[len(in.text)] = x
	return out
}

// caretX 返回 caret 处的 x 偏移。
func (a *App) caretX(in *textInput, st render.TextStyle, caret int) float32 {
	if caret <= 0 {
		return 0
	}
	if caret > len(in.text) {
		caret = len(in.text)
	}
	var x float32
	for i := 0; i < caret; i++ {
		x += a.measure(string(in.text[i]), st)
	}
	return x
}

// hitCaret 把点击位置换算成字符索引。
func (a *App) hitCaret(in *textInput, st render.TextStyle, lx float32) int {
	lx += in.scroll - in.padX
	if lx <= 0 {
		return 0
	}
	var x float32
	for i, r := range in.text {
		w := a.measure(string(r), st)
		if lx < x+w/2 {
			return i
		}
		x += w
	}
	return len(in.text)
}

// drawInput 绘制一个输入框。box 为外框（含 1px 边框），focus 决定边框色。
func (a *App) drawInput(c *canvas, in *textInput, box render.Rect, focus bool, extraBorder render.Color) {
	a.drawInputEx(c, in, box, focus, extraBorder, render.Color{})
}

// drawInputEx 同 drawInput，但可指定文本颜色（难度字段用绿/黄/红）。
func (a *App) drawInputEx(c *canvas, in *textInput, box render.Rect, focus bool, extraBorder, textCol render.Color) {
	bw := c.bw
	fill := render.Hex(0x0c121b)
	border := render.Hex(0x222e42)
	if in.readonly {
		fill = render.Hex(0x0a1018)
	}
	if extraBorder.A > 0 {
		border = extraBorder
	}
	if focus && !in.readonly {
		border = render.Hex(0x3d7fbf)
	}
	c.roundBoxBorder(box.L, box.T, box.W(), box.H(), 7, fill, border, bw)

	in.box = box
	st := c.textStyle(in.fontSize, 400, render.Hex(0xdfe8f5))
	if in.readonly {
		st.Color = render.Hex(0xb7c5d8)
	}
	if textCol.A > 0 {
		st.Color = textCol
	}
	inner := render.Rect{L: box.L + bw + in.padX, T: box.T, R: box.R - bw - in.padX, B: box.B}
	textY := box.T + (box.H()-c.lh("国Ag", in.fontSize, 400))/2

	// 水平滚动：保证光标在可视区
	caretX := a.caretX(in, st, in.caret)
	viewW := inner.W()
	if caretX-in.scroll > viewW {
		in.scroll = caretX - viewW
	}
	if caretX-in.scroll < 0 {
		in.scroll = caretX
	}
	if in.scroll < 0 {
		in.scroll = 0
	}

	c.r.PushClip(render.Rect{L: inner.L, T: box.T + bw, R: inner.R, B: box.B - bw})
	if in.hasSel() {
		s, e := in.selRange()
		x0 := a.caretX(in, st, s) - in.scroll
		x1 := a.caretX(in, st, e) - in.scroll
		if x1 > x0 {
			c.fillRaw(inner.L+x0, box.T+7, x1-x0, box.H()-14, render.Color{R: 0.184, G: 0.478, B: 0.898, A: 0.38})
		}
	}
	if len(in.text) == 0 && in.placeholder != "" && !focus {
		pst := st
		pst.Color = render.Hex(0x5b687e)
		c.textLeft(in.placeholder, inner.L-in.scroll, textY, box.H(), pst)
	} else {
		c.textLeft(string(in.text), inner.L-in.scroll, textY, box.H(), st)
	}
	c.r.PopClip()

	if focus && !in.readonly {
		// 光标闪烁（530ms 一个周期），由主循环 Tick 驱动重绘
		on := (time.Now().UnixMilli()/530)%2 == 0
		if on || in.selDrag {
			cx := inner.L + caretX - in.scroll
			if cx < inner.L {
				cx = inner.L
			}
			if cx > inner.R-1 {
				cx = inner.R - 1
			}
			c.r.FillRect(rect(cx, box.T+7, 1, box.H()-14), render.Hex(0xcfe3fb))
		}
	}
}

// inputHit 返回点击是否落在输入框内，并把光标移过去（shift 保留选区）。
func (a *App) inputHit(in *textInput, x, y float32, shift bool) bool {
	if in == nil {
		return false
	}
	if !inRect(x, y, in.box.L, in.box.T, in.box.W(), in.box.H()) {
		return false
	}
	if in.readonly {
		return true
	}
	st := render.TextStyle{Family: fontUI, Size: in.fontSize, Weight: 400}
	idx := a.hitCaret(in, st, x-(in.box.L+a.bwWidth()))
	if shift {
		in.caret = idx
	} else {
		in.caret = idx
		in.anchor = idx
	}
	in.selDrag = true
	return true
}

func (a *App) bwWidth() float32 {
	if a.r == nil {
		return 1
	}
	sc := a.r.Scale()
	if sc <= 0 {
		return 1
	}
	px := math.Floor(float64(sc))
	if px < 1 {
		px = 1
	}
	return float32(px / float64(sc))
}

// inputDrag 拖动选择中的光标移动。
func (a *App) inputDrag(in *textInput, x float32) bool {
	if in == nil || !in.selDrag || in.readonly {
		return false
	}
	st := render.TextStyle{Family: fontUI, Size: in.fontSize, Weight: 400}
	in.caret = a.hitCaret(in, st, x-(in.box.L+a.bwWidth()))
	return true
}

// inputKey 处理按键，返回是否消费。Tab 交给对话框做焦点切换。
func (a *App) inputKey(in *textInput, vk uint32, mods uint32) (handled bool, changed bool) {
	if in == nil {
		return false, false
	}
	ctrl := mods&platform.ModControl != 0
	shift := mods&platform.ModShift != 0
	if ctrl {
		switch vk {
		case 'A':
			in.selectAll()
			return true, false
		case 'C':
			if in.hasSel() {
				s, e := in.selRange()
				platform.SetClipboardText(string(in.text[s:e]))
			}
			return true, false
		case 'X':
			if !in.readonly && in.hasSel() {
				s, e := in.selRange()
				platform.SetClipboardText(string(in.text[s:e]))
				changed = in.deleteSel()
			}
			return true, changed
		case 'V':
			if !in.readonly {
				changed = in.insertText(platform.ClipboardText())
			}
			return true, changed
		}
		return false, false
	}
	switch vk {
	case vkLeft:
		if shift {
			in.moveCaret(in.caret-1, true)
		} else if in.hasSel() {
			s, _ := in.selRange()
			in.moveCaret(s, false)
		} else {
			in.moveCaret(in.caret-1, false)
		}
		return true, false
	case vkRight:
		if shift {
			in.moveCaret(in.caret+1, true)
		} else if in.hasSel() {
			_, e := in.selRange()
			in.moveCaret(e, false)
		} else {
			in.moveCaret(in.caret+1, false)
		}
		return true, false
	case 0x24: // Home
		in.moveCaret(0, shift)
		return true, false
	case 0x23: // End
		in.moveCaret(len(in.text), shift)
		return true, false
	case vkBack:
		if in.readonly {
			return true, false
		}
		if in.deleteSel() {
			return true, true
		}
		if in.caret > 0 {
			in.text = append(in.text[:in.caret-1], in.text[in.caret:]...)
			in.caret--
			in.anchor = in.caret
			return true, true
		}
		return true, false
	case vkDelete:
		if in.readonly {
			return true, false
		}
		if in.deleteSel() {
			return true, true
		}
		if in.caret < len(in.text) {
			in.text = append(in.text[:in.caret], in.text[in.caret+1:]...)
			return true, true
		}
		return true, false
	}
	return false, false
}

// inputChar 处理字符输入，返回是否改动。
func (in *textInput) inputChar(r rune) bool {
	if in == nil || !in.accepts(r) {
		return false
	}
	return in.insertText(string(r))
}
