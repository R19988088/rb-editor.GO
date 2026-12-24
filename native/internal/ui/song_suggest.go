package ui

import (
	"strconv"

	"rbeditor/internal/render"
)

// 歌曲信息弹窗的难度等级快捷建议（对齐网页版 <datalist id="rb-level-presets"> 1–15）：
// 输入框仍可键入任意数字；聚焦 Basic / Medium / Hard 时在输入框下方弹出 3×5 网格快捷选择，
// 点击某一格即填入对应数字并收起，Esc 收起，点击其它位置/其它字段按常规处理。

const (
	songSuggestCount = 15
	songSuggestCols  = 3
	songSuggestRows  = 5
	songSuggestCellH = 24.0
	songSuggestPad   = 4.0
	songSuggestGap   = 2.0
)

type songSuggestGeomT struct {
	ok    bool
	box   render.Rect
	cells [songSuggestCount]render.Rect
}

// songSuggestGeometry 计算建议列表的位置：优先贴在聚焦字段下方，下方空间不足时翻到输入框上方；
// 始终保持整个面板在弹窗内部（不越过底部按钮栏 / 顶部标题）。
func (a *App) songSuggestGeometry(m *modalState) songSuggestGeomT {
	var sg songSuggestGeomT
	if m == nil || m.kind != modalSong || !m.suggestOpen || m.focus < 7 || m.focus > 9 {
		return sg
	}
	cellIdx := a.songCellOfFocus(m.focus)
	if cellIdx < 0 || cellIdx >= len(m.fieldBoxes) {
		return sg
	}
	field := m.fieldBoxes[cellIdx]
	if field.W() <= 0 {
		return sg
	}
	h := float32(songSuggestPad*2) + songSuggestRows*songSuggestCellH + (songSuggestRows-1)*songSuggestGap
	y := field.B + 4
	if m.foot.H() > 0 && y+h > m.foot.T-8 {
		y = field.T - 4 - h // 翻到输入框上方
	}
	topLimit := m.panel.T + 8
	if topLimit == 0 {
		topLimit = 0
	}
	if y < topLimit {
		y = topLimit
	}
	if m.foot.T > 0 && y+h > m.foot.T-4 {
		y = m.foot.T - 4 - h
		if y < topLimit {
			y = topLimit
		}
	}
	w := field.W()
	sg.box = rect(field.L, y, w, h)
	innerW := w - float32(2*songSuggestPad) - float32(songSuggestCols-1)*songSuggestGap
	cellW := innerW / songSuggestCols
	for i := 0; i < songSuggestCount; i++ {
		col, row := i%songSuggestCols, i/songSuggestCols
		cx := sg.box.L + songSuggestPad + float32(col)*(cellW+songSuggestGap)
		cy := sg.box.T + songSuggestPad + float32(row)*(songSuggestCellH+songSuggestGap)
		sg.cells[i] = rect(cx, cy, cellW, songSuggestCellH)
	}
	sg.ok = true
	return sg
}

// drawSongSuggest 绘制建议网格（绘制在弹窗按钮之上，确保不被其它字段遮挡）。
func (a *App) drawSongSuggest(c *canvas, m *modalState) {
	sg := a.songSuggestGeometry(m)
	if !sg.ok {
		return
	}
	// 轻微阴影 + 面板
	c.roundBox(sg.box.L, sg.box.T+2, sg.box.W(), sg.box.H(), 7, render.Color{R: 0, G: 0, B: 0, A: 0.35})
	c.roundBoxBorder(sg.box.L, sg.box.T, sg.box.W(), sg.box.H(), 7, render.Hex(0x101a27), render.Hex(0x35527a), c.bw)
	ins := m.inputs()
	cur := ""
	if m.focus >= 0 && m.focus < len(ins) {
		cur = ins[m.focus].String()
	}
	for i := 0; i < songSuggestCount; i++ {
		cell := sg.cells[i]
		label := strconv.Itoa(i + 1)
		selected := cur == label
		fill, border, txt := render.Hex(0x142033), render.Hex(0x22344c), render.Hex(0xc7d6ea)
		if selected {
			fill, border, txt = render.Hex(0x1f4f8a), render.Hex(0x4b9ef0), render.Hex(0xf4faff)
		}
		c.roundBoxBorder(cell.L, cell.T, cell.W(), cell.H(), 5, fill, border, c.bw)
		st := c.monoStyle(11, 500, txt)
		st.Align = 1
		st.VAlign = 1
		c.text(label, cell, st)
	}
}

// songSuggestClick 处理建议网格点击：命中则写入对应数字并收起列表。
func (a *App) songSuggestClick(m *modalState, x, y float32) bool {
	sg := a.songSuggestGeometry(m)
	if !sg.ok {
		return false
	}
	if !inRect(x, y, sg.box.L, sg.box.T, sg.box.W(), sg.box.H()) {
		return false
	}
	ins := m.inputs()
	if m.focus < 0 || m.focus >= len(ins) {
		return false
	}
	for i := 0; i < songSuggestCount; i++ {
		cell := sg.cells[i]
		if inRect(x, y, cell.L, cell.T, cell.W(), cell.H()) {
			ins[m.focus].SetText(strconv.Itoa(i + 1))
			m.suggestOpen = false
			return true
		}
	}
	return true // 点在面板内空隙也吞掉，不穿透到后面的字段
}
