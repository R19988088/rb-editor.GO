package ui

// v3.74：启动弹窗（演奏模式 / 编辑模式二选一）。
// 由宿主在无启动参数的普通双击启动时显示一个小窗口，选完后按模式再创建对应的
// 768×1360 游戏窗口或 1440×900 编辑器窗口；命令行带谱面或 -dialog / -play 时跳过。

import "rbeditor/internal/render"

const (
	launcherBtnH   float32 = 64
	launcherBtnGap float32 = 16
	launcherBtnMax float32 = 320
)

// launcherLayout 根据客户区逻辑尺寸计算两枚模式按钮矩形：0=演奏模式，1=编辑模式。
func launcherLayout(w, h float32) [2]render.Rect {
	bw := float32(launcherBtnMax)
	if w-56 < bw {
		bw = w - 56
	}
	if bw < 200 {
		bw = 200
	}
	x := (w - bw) / 2
	top := h*0.335 + 4
	if top < 108 {
		top = 108
	}
	var out [2]render.Rect
	for i := 0; i < 2; i++ {
		y := top + float32(i)*(launcherBtnH+launcherBtnGap)
		out[i] = render.Rect{L: x, T: y, R: x + bw, B: y + launcherBtnH}
	}
	return out
}

// LauncherHit 返回坐标命中的模式按钮下标（0=演奏，1=编辑，-1=未命中）。
func LauncherHit(x, y, w, h float32) int {
	rs := launcherLayout(w, h)
	for i, r := range rs {
		if x >= r.L && x <= r.R && y >= r.T && y <= r.B {
			return i
		}
	}
	return -1
}

// DrawLauncher 绘制启动模式选择弹窗；hover 为当前悬停按钮下标（-1 无）。
func DrawLauncher(r *render.Renderer, hover int) {
	if r == nil {
		return
	}
	w, h := r.Size()
	if w <= 0 || h <= 0 {
		return
	}
	full := render.Rect{L: 0, T: 0, R: w, B: h}
	r.FillLinearGradient(full, 0, 0, 0, h,
		render.Stop{Pos: 0, Color: render.Hex(0x121c42)},
		render.Stop{Pos: 0.55, Color: render.Hex(0x0d1633)},
		render.Stop{Pos: 1, Color: render.Hex(0x080d1e)},
	)
	// 顶部柔光与金边内框，和悠久选曲的木纹/金属装饰呼应，但保持轻量弹窗观感。
	r.FillRadialGradient(full, w/2, -h*0.08, w/2, -h*0.08, w*0.68, h*0.62,
		render.Stop{Pos: 0, Color: render.Color{R: 0.48, G: 0.35, B: 0.86, A: 0.34}},
		render.Stop{Pos: 1, Color: render.Color{R: 0.1, G: 0.1, B: 0.25, A: 0}},
	)
	inner := render.Rect{L: 9, T: 9, R: w - 9, B: h - 9}
	r.StrokeRoundedRect(inner, 16, 16, render.Color{R: 1, G: 0.86, B: 0.55, A: 0.28}, 1.3)
	r.StrokeRoundedRect(render.Rect{L: 12, T: 12, R: w - 12, B: h - 12}, 14, 14, render.Color{R: 0, G: 0, B: 0, A: 0.35}, 1)

	titleRect := render.Rect{L: 0, T: h*0.085 + 4, R: w, B: h*0.085 + 50}
	r.Text("RBEditor", titleRect, render.TextStyle{
		Family: render.FontWenYuan, Size: 33, Weight: 700,
		Color: render.Hex(0xfff2cf), Align: 1, VAlign: 1, NoClip: true,
	})
	subRect := render.Rect{L: 0, T: titleRect.T + 46, R: w, B: titleRect.T + 70}
	r.Text("请选择启动模式", subRect, render.TextStyle{
		Family: render.FontWenYuan, Size: 14.5, Weight: 600,
		Color: render.Hex(0xcfd8f5), Align: 1, VAlign: 1, NoClip: true,
	})

	rects := launcherLayout(w, h)
	drawBtn := func(rr render.Rect, idx int, title, sub string, cTop, cMid, cBot render.Color, border render.Color) {
		// 底部投影 + 渐变胶囊 + 细描边（悬停时描边提亮）。
		r.FillRoundedRect(render.Rect{L: rr.L + 2, T: rr.T + 5, R: rr.R + 2, B: rr.B + 6}, 17, 17, render.Color{R: 0, G: 0, B: 0, A: 0.42})
		stops := []render.Stop{{Pos: 0, Color: cTop}, {Pos: 0.55, Color: cMid}, {Pos: 1, Color: cBot}}
		if hover == idx {
			cTop = lighten(cTop, 0.16)
			cMid = lighten(cMid, 0.16)
			cBot = lighten(cBot, 0.14)
			stops = []render.Stop{{Pos: 0, Color: cTop}, {Pos: 0.55, Color: cMid}, {Pos: 1, Color: cBot}}
			border.A = 1
		}
		r.FillRoundedGradient(rr, 17, 17, rr.L, rr.T, rr.R, rr.B, stops...)
		r.FillRoundedRing(rr, 17, 17, 1.8, border)
		// 顶部高光条，增加按钮的立体感。
		r.FillRoundedRect(render.Rect{L: rr.L + 10, T: rr.T + 3, R: rr.R - 10, B: rr.T + 21}, 9, 9, render.Color{R: 1, G: 1, B: 1, A: 0.12})

		tRect := render.Rect{L: rr.L, T: rr.T + 8, R: rr.R, B: rr.T + 41}
		r.Text(title, tRect, render.TextStyle{
			Family: render.FontWenYuan, Size: 23, Weight: 700,
			Color: render.Hex(0xfff8ff), Align: 1, VAlign: 1, NoClip: true,
		})
		sRect := render.Rect{L: rr.L, T: rr.T + 37, R: rr.R, B: rr.B - 5}
		r.Text(sub, sRect, render.TextStyle{
			Family: render.FontWenYuan, Size: 11.5, Weight: 500,
			Color: render.Color{R: 1, G: 0.95, B: 1, A: 0.88}, Align: 1, VAlign: 1, NoClip: true,
		})
	}
	drawBtn(rects[0], 0, "演奏模式", "选曲 · 演奏 · 悠久模式",
		render.Hex(0x5a2fb8), render.Hex(0x9b3cdf), render.Hex(0xd85ad4),
		render.Hex(0xffd27a),
	)
	drawBtn(rects[1], 1, "编辑模式", "谱面编辑器 · 编辑 / 导入 / 导出",
		render.Hex(0x1c4e9e), render.Hex(0x277fd0), render.Hex(0x36b0e2),
		render.Hex(0x9fdcff),
	)
	footRect := render.Rect{L: 0, T: rects[1].B + 10, R: w, B: h - 8}
	r.Text("Enter 演奏模式 · Esc 关闭", footRect, render.TextStyle{
		Family: render.FontWenYuan, Size: 11, Weight: 500,
		Color: render.Color{R: 0.68, G: 0.75, B: 0.9, A: 0.82}, Align: 1, VAlign: 1, NoClip: true,
	})
}

func lighten(c render.Color, k float32) render.Color {
	c.R += (1 - c.R) * k
	c.G += (1 - c.G) * k
	c.B += (1 - c.B) * k
	return c
}
