package ui

import (
	"math"
	"strconv"
	"strings"

	"rbeditor/internal/rb"
	"rbeditor/internal/render"
)

// ── 歌曲信息弹窗（对应 Dialogs.tsx 的 SongInfoDialog）─────────────────────

const (
	songColGap = 14
	songRowGap = 12
	songInputH = 32
)

type songField struct {
	label    string
	input    *textInput
	readonly bool
	value    string
	textCol  render.Color
	ringCol  render.Color
}

// songFields 按网页版顺序返回 12 个字段：ID/最低BPM/最高BPM、三组曲名、三组作者、三难度。
func (a *App) songFields(m *modalState) []songField {
	return []songField{
		{label: "歌曲 ID", input: m.sID},
		{label: "最低 BPM", readonly: true, value: jsNum(m.bpmMin)},
		{label: "最高 BPM", readonly: true, value: jsNum(m.bpmMax)},
		{label: "曲名", input: m.sTitle},
		{label: "曲名读音", input: m.sTitleHira},
		{label: "曲名罗马字", input: m.sTitleRoman},
		{label: "作者名", input: m.sArtist},
		{label: "作者读音", input: m.sArtistHira},
		{label: "作者罗马字", input: m.sArtistRoman},
		{label: "难度 Basic", input: m.sBasic, textCol: render.Hex(0x4ade80), ringCol: render.Color{R: 0x4a, G: 0xde, B: 0x80, A: 0.38}},
		{label: "难度 Medium", input: m.sMedium, textCol: render.Hex(0xffc451), ringCol: render.Color{R: 0xff / 255.0, G: 0xc4 / 255.0, B: 0x51 / 255.0, A: 0.38}},
		{label: "难度 Hard", input: m.sHard, textCol: render.Hex(0xff5c7a), ringCol: render.Color{R: 1, G: 0x5c / 255.0, B: 0x7a / 255.0, A: 0.38}},
	}
}

// songBoxes 返回每个字段输入框的位置（body 内容坐标）。
func (a *App) songBoxes(c *canvas, m *modalState) []render.Rect {
	labelH := c.lh("难度 Basic", 10, 400)
	colW := (m.body.W() - 2*songColGap) / 3
	rowH := labelH + 5 + songInputH
	out := make([]render.Rect, 12)
	for i := 0; i < 12; i++ {
		row, col := i/3, i%3
		x := m.body.L + float32(col)*(colW+songColGap)
		y := m.body.T + float32(row)*(rowH+songRowGap) + labelH + 5
		out[i] = rect(x, y, colW, songInputH)
	}
	return out
}

func (a *App) drawSongBody(c *canvas, m *modalState) {
	fields := a.songFields(m)
	boxes := a.songBoxes(c, m)
	m.fieldBoxes = boxes
	labelH := c.lh("难度 Basic", 10, 400)
	for i, f := range fields {
		box := boxes[i]
		labelY := box.T - 5 - labelH + 1
		st := c.textStyle(10, 400, render.Hex(0x7f8da3))
		c.drawTracked(f.label, box.L, labelY, labelH, st, 0.4, 0)

		if f.readonly {
			bw := c.bw
			c.roundBoxBorder(box.L, box.T, box.W(), box.H(), 7, render.Hex(0x0a1018), render.Hex(0x222e42), bw)
			stv := c.textStyle(12, 400, render.Hex(0xb7c5d8))
			inner := rect(box.L+bw+9, box.T, box.W()-2*(bw+9), box.H())
			c.textLeft(f.value, inner.L, box.T+(box.H()-c.lh(f.value, 12, 400))/2, box.H(), stv)
			continue
		}
		focus := m.focus == a.songFocusIndex(i)
		border := f.ringCol
		text := f.textCol
		a.drawInputEx(c, f.input, box, focus, border, text)
	}
}

// songFocusIndex 把 12 格布局索引映射到 inputs() 的下标（BPM 字段不可聚焦）。
func (a *App) songFocusIndex(cell int) int {
	switch {
	case cell == 0:
		return 0
	case cell >= 3 && cell <= 8:
		return cell - 2
	case cell >= 9:
		return cell - 2
	}
	return -1
}

func (a *App) songCellOfFocus(focus int) int {
	switch {
	case focus == 0:
		return 0
	case focus >= 1 && focus <= 6:
		return focus + 2
	case focus >= 7:
		return focus + 2
	}
	return -1
}

func (a *App) songMouseDown(m *modalState, x, y float32, shift bool) {
	// 难度等级 1–15 快捷建议列表优先命中
	if a.songSuggestClick(m, x, y) {
		return
	}
	fields := a.songFields(m)
	boxes := m.fieldBoxes
	if len(boxes) != len(fields) {
		return
	}
	for i, f := range fields {
		if f.readonly {
			continue
		}
		box := boxes[i]
		// 点击标签或输入框都聚焦
		if inRect(x, y, box.L, box.T-19, box.W(), box.H()+19) {
			m.focus = a.songFocusIndex(i)
			// 难度等级字段聚焦时展开 1–15 快捷建议（对应网页版 datalist）
			m.suggestOpen = m.focus >= 7 && m.focus <= 9
			if inRect(x, y, box.L, box.T, box.W(), box.H()) {
				a.inputHit(f.input, x, y, shift)
			} else {
				f.input.selectAll()
			}
			return
		}
	}
	m.focus = -1 // 点击弹窗空白处：输入框失焦
	m.suggestOpen = false
}

// applySongDialog 把表单写回 info（对应 onSave 里的 Number(...) || 0）。
func (a *App) applySongDialog(m *modalState) {
	num := func(s string) float64 {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return v
	}
	id := num(m.sID.String())
	title := m.sTitle.String()
	titleHira := m.sTitleHira.String()
	titleRoman := m.sTitleRoman.String()
	artist := m.sArtist.String()
	artistHira := m.sArtistHira.String()
	artistRoman := m.sArtistRoman.String()
	minV, maxV := m.bpmMin, m.bpmMax
	info := rb.Info{
		ID:          &id,
		Title:       &title,
		TitleHira:   &titleHira,
		TitleRoman:  &titleRoman,
		Artist:      &artist,
		ArtistHira:  &artistHira,
		ArtistRoman: &artistRoman,
		BpmMin:      &minV,
		BpmMax:      &maxV,
		Levels: &rb.Levels{
			Basic:  num(m.sBasic.String()),
			Medium: num(m.sMedium.String()),
			Hard:   num(m.sHard.String()),
		},
	}
	a.project.meta.Info = info
	a.State.SongTitle = rb.Str(info.Title)
}
