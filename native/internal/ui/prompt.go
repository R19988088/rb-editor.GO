package ui

import (
	"rbeditor/internal/render"
)

// 轻量输入提示框：用于 BPM 工具的新增 / 编辑数值（对应网页版 window.prompt）。
// P6 的统一自绘输入控件与对话框落地后再统一视觉风格。

type promptRects struct {
	panel, input, ok, cancel render.Rect
}

func promptLayout(c *canvas) promptRects {
	const w, h float32 = 380, 156
	x := float32(float64((c.w - w) / 2))
	y := float32(float64((c.h - h) / 2))
	panel := rect(x, y, w, h)
	input := rect(x+18, y+50, w-36, 32)
	ok := rect(x+w-18-76, y+h-18-28, 76, 28)
	cancel := rect(ok.L-10-76, ok.T, 76, 28)
	return promptRects{panel: panel, input: input, ok: ok, cancel: cancel}
}

func (a *App) drawPrompt(c *canvas) {
	p := a.prompt
	if p == nil {
		return
	}
	c.r.FillRect(rect(0, 0, c.w, c.h), render.Color{R: 0, G: 0, B: 0, A: 0.55})
	pr := promptLayout(c)
	c.r.FillRadialGradient(rect(pr.panel.L-18, pr.panel.T-18, pr.panel.W()+36, pr.panel.H()+36),
		(pr.panel.L+pr.panel.R)/2, (pr.panel.T+pr.panel.B)/2, (pr.panel.L+pr.panel.R)/2, (pr.panel.T+pr.panel.B)/2,
		pr.panel.W()/2+18, pr.panel.H()/2+18,
		render.Stop{Pos: 0, Color: render.Color{R: 0, G: 0, B: 0, A: 0.45}},
		render.Stop{Pos: 1, Color: render.Color{R: 0, G: 0, B: 0, A: 0}},
	)
	c.roundBoxBorder(pr.panel.L, pr.panel.T, pr.panel.W(), pr.panel.H(), 10, render.Hex(0x0d131c), render.Hex(0x27364d), 1)

	stTitle := c.textStyle(14, 600, render.Hex(0xe9f0fa))
	c.textLeft(p.title, pr.panel.L+18, pr.panel.T+16, 20, stTitle)

	c.roundBoxBorder(pr.input.L, pr.input.T, pr.input.W(), pr.input.H(), 7, render.Hex(0x0b1119), render.Hex(0x1b2534), 1)
	stIn := c.textStyle(13, 400, render.Hex(0xe9f0fa))
	tw := a.measure(p.value, stIn)
	lineH := float32(18)
	c.textLeft(p.value, pr.input.L+9, pr.input.T+(pr.input.H()-lineH)/2, lineH, stIn)
	// 光标
	c.r.FillRect(rect(pr.input.L+9+tw+1, pr.input.T+7, 1, pr.input.H()-14), render.Hex(0xcfe3fb))

	drawBtn := func(r render.Rect, label string, primary bool) {
		fill := render.Hex(0x111a26)
		border := render.Hex(0x2b3850)
		col := render.Hex(0xcfe3fb)
		if primary {
			fill = render.Hex(0x24507c)
			border = render.Hex(0x3f7fbf)
			col = render.Hex(0xf2f8ff)
		}
		c.roundBoxBorder(r.L, r.T, r.W(), r.H(), 6, fill, border, 1)
		st := c.textStyle(12, 500, col)
		st.Align = 1
		st.VAlign = 1
		c.text(label, render.Rect{L: r.L, T: r.T, R: r.R, B: r.B}, st)
	}
	drawBtn(pr.cancel, "取消", false)
	drawBtn(pr.ok, "确定", true)
}

func (a *App) promptMouseDown(x, y float32) {
	if a.prompt == nil || a.r == nil {
		return
	}
	c := newCanvas(a, a.r)
	pr := promptLayout(c)
	in := func(r render.Rect, px, py float32) bool {
		return px >= r.L && px <= r.R && py >= r.T && py <= r.B
	}
	if in(pr.ok, x, y) {
		a.promptConfirm()
	} else if in(pr.cancel, x, y) {
		a.promptCancel()
	}
}