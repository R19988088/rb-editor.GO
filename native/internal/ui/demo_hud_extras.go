package ui

import "strconv"

// ── 官方 HUD 扩展元素（v3.15，反推自 libandroid_platform.so v1.2.0）────────────
//
// 1) 判定窗口条（FUN_0016a374 flags[0x10]，Ghidra 23591–23784 行）：
//    背景 240s×14s 圆角 2s 描边 s，位于 (centerX−120s, bottom−73s)；
//    宽判定窗 2·(120s/153000)·window（Hard 67000µs / 普通 102000µs），
//    JUST 窗 2·(120s/153000)·spring（Hard 17000µs / 普通 34000µs），
//    均高 12s、y=bottom−66s、圆角 min(w/2, s)；中线 1.2s×14s 贯穿背景。
// 2) RIVAL 分差（FUN_0016a374 flags[3] → FUN_0016ed9c，26652–26795 行）：
//    标签 "RIVAL" 在 (layout.x+24s, scoreP1Y−10s 垂直中心)，charStep 5.4s、cellH 10s，
//    色 (0.75,0.87,0.90,0.83)；差值文本起点 = layout.x+57s（标签起点 +33s），同样字号，
//    色 (0.93,0.98,1.0,0.97)；正数带 '+'，负数自带 '-'，0 显示 "0"。

type demoWindowBarGeom struct {
	Bg, Wide, Just, Mid         demoRectF
	BgRadius, BgStroke          float32
	WideRadius, JustRadius      float32
	MidRadius                   float32
	BgFill, Edge                [4]float32
	WideFill, JustFill, MidFill [4]float32
}

// demoWindowBarLayout 复刻 FUN_0016a374 的判定窗口条几何与配色。
func demoWindowBarLayout(centerX, bottom, s float32, hard bool) demoWindowBarGeom {
	var g demoWindowBarGeom
	if s <= 0 {
		return g
	}
	g.Bg = demoRectF{X: centerX - 120*s, Y: bottom - 73*s, W: 240 * s, H: 14 * s}
	g.BgRadius = demoMinF(g.Bg.H*0.5, 2*s)
	g.BgStroke = s
	g.BgFill = [4]float32{0.027, 0.082, 0.102, 0.78}
	g.Edge = [4]float32{0.68, 0.84, 0.91, 0.64}

	windowUs := float32(102000)
	springUs := float32(34000)
	if hard {
		windowUs = 67000
		springUs = 17000
	}
	scale := (120 * s) / 153000.0
	wideW := 2 * scale * windowUs
	justW := 2 * scale * springUs
	barY := bottom - 66*s
	g.Wide = demoRectF{X: centerX - wideW*0.5, Y: barY, W: wideW, H: 12 * s}
	g.WideRadius = demoMinF(wideW*0.5, s)
	g.WideFill = [4]float32{0.43, 0.19, 0.30, 0.93}

	g.Just = demoRectF{X: centerX - justW*0.5, Y: barY, W: justW, H: 12 * s}
	g.JustRadius = demoMinF(justW*0.5, s)
	g.JustFill = [4]float32{0.53, 0.41, 0.19, 0.95}

	g.Mid = demoRectF{X: centerX - 0.6*s, Y: bottom - 73*s, W: 1.2 * s, H: 14 * s}
	g.MidRadius = 0
	g.MidFill = [4]float32{0.93, 0.98, 1.0, 0.97}
	return g
}

type demoRivalGeom struct {
	LabelText      string
	LabelX, LabelY float32
	LabelCharStep  float32
	LabelCellH     float32
	LabelColor     [4]float32

	DiffText                string
	DiffX, DiffY            float32
	DiffCharStep, DiffCellH float32
	DiffColor               [4]float32
}

// demoRivalDiffText 复刻 FUN_0016ed9c 的差值格式：正数前置 '+'，负数保留 '-'。
func demoRivalDiffText(p1, p2 uint64) string {
	d := int64(p1) - int64(p2)
	if d > 0 {
		return "+" + strconv.FormatInt(d, 10)
	}
	return strconv.FormatInt(d, 10)
}

// demoRivalLayout 复刻 FUN_0016ed9c：标签与差值在 scoreP1Y−10s 一行，X 从 boxL+24s/57s 起。
func demoRivalLayout(boxL, scoreP1Y, s float32, p1, p2 uint64) demoRivalGeom {
	var g demoRivalGeom
	if s <= 0 {
		return g
	}
	const (
		charStep = 5.4
		cellH    = 10.0
	)
	rowCenter := scoreP1Y - 10*s
	topY := rowCenter - (cellH*0.5)*s
	g.LabelText = "RIVAL"
	g.LabelX = boxL + 24*s
	g.LabelY = topY
	g.LabelCharStep = charStep * s
	g.LabelCellH = cellH * s
	g.LabelColor = [4]float32{0.75, 0.87, 0.90, 0.83}

	g.DiffText = demoRivalDiffText(p1, p2)
	g.DiffX = boxL + (24+33)*s
	g.DiffY = topY
	g.DiffCharStep = charStep * s
	g.DiffCellH = cellH * s
	g.DiffColor = [4]float32{0.93, 0.98, 1.0, 0.97}
	return g
}
