package ui

import (
	"math"
	"strconv"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

// ── 左栏「下落速度」控件（分子输入 + 分音下拉）────────────────────────────
//
// 网页版语义：分子是 number 输入（min 1 / max 999，onChange 取 Math.floor 且 ≥1 才写回），
// 分音是 select（3/4/6/8/16）。选中音符时按当前分音显示它们的分子，多值显示「多值」占位。

type denItem struct {
	den int
	r   render.Rect
}

var speedDens = []int{3, 4, 6, 8, 16}

type speedSummary struct {
	ok    bool
	num   float64
	beats float64
	ms    float64
	count int
	mixed bool
}

// selectedSpeed 汇总选中音符的下落时间（BPM 取各自 hit 时刻，分子按当前分音换算）。
func (a *App) selectedSpeed() speedSummary {
	ids := a.State.Selected
	if len(ids) == 0 {
		return speedSummary{}
	}
	den := a.State.Place.Den
	byID := make(map[string]*chart.MNote, len(a.State.Notes))
	for i := range a.State.Notes {
		byID[a.State.Notes[i].ID] = &a.State.Notes[i]
	}
	var out speedSummary
	for _, id := range ids {
		n := byID[id]
		if n == nil {
			continue
		}
		sp := chart.SpeedOfNote(n.Time, n.Fly, a.State.BPMEvents, a.flyTime(), &den)
		if !out.ok {
			out = speedSummary{ok: true, num: sp.Num, beats: sp.Beats, ms: sp.Ms, count: 1}
			continue
		}
		out.count++
		if math.Abs(sp.Beats-out.beats) > 0.0005 {
			out.mixed = true
		}
	}
	if !out.ok {
		return speedSummary{}
	}
	return out
}

// speedDisplay 返回分子输入要显示的文本；mixed 时返回空串（显示「多值」占位）。
func (a *App) speedDisplay() (text string, mixed bool, num float64) {
	if sel := a.selectedSpeed(); sel.ok {
		if sel.mixed {
			return "", true, a.State.Place.Num
		}
		return chart.FormatNum(sel.num), false, sel.num
	}
	return chart.FormatNum(a.State.Place.Num), false, a.State.Place.Num
}

// speedTitle 对应 title 提示：选中时显示汇总，否则显示拍数/毫秒（BPM）。
func (a *App) speedTitle() string {
	bpm := chart.BpmAt(a.State.BPMEvents, a.State.Now)
	if sel := a.selectedSpeed(); sel.ok {
		if sel.mixed {
			return "选中 " + strconv.Itoa(sel.count) + " 个音符：多值"
		}
		return "选中 " + strconv.Itoa(sel.count) + " 个音符 · " + chart.FormatNum(sel.beats) +
			" 拍 · 约 " + strconv.Itoa(int(math.Round(sel.ms))) + " ms"
	}
	beats := a.State.Place.Num * 4 / a.State.Place.Den
	ms := chart.FractionToMs(a.State.Place.Num, a.State.Place.Den, bpm)
	return chart.FormatNum(beats) + " 拍 · 约 " + strconv.Itoa(int(math.Round(ms))) +
		" ms（BPM " + chart.FormatNum(bpm) + "）"
}

// speedCommitText 对应网页版 onChange：Math.floor(Number(text))，≥1 时写回并夹到 999。
func (a *App) speedCommitText(text string) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	f := math.Floor(v)
	if f < 1 {
		return
	}
	if f > 999 {
		f = 999
	}
	n := f
	a.patchPlace(chart.PlacementPatch{Num: &n})
}

// speedKey 处理分子编辑框按键（输入即写回，与网页版一致）。
func (a *App) speedKey(vk uint32, mods uint32) bool {
	if !a.speedEdit {
		return false
	}
	switch vk {
	case vkReturn:
		a.speedEdit = false
		return true
	case platform.VKEscape:
		a.speedEdit = false
		return true
	case vkBack:
		if a.speedText != "" {
			rs := []rune(a.speedText)
			a.speedText = string(rs[:len(rs)-1])
		}
		return true
	case vkLeft, vkRight, 0x24, 0x23:
		return true
	}
	if mods&platform.ModControl != 0 && vk == 'A' {
		a.speedText = ""
		return true
	}
	return false
}

// speedChar 处理数字输入。
func (a *App) speedChar(r rune) bool {
	if !a.speedEdit {
		return false
	}
	if r < '0' || r > '9' {
		return true
	}
	a.speedText += string(r)
	if f, err := strconv.ParseFloat(a.speedText, 64); err == nil && f >= 1 {
		a.speedCommitText(a.speedText)
	}
	return true
}

// denMenu 计算分音下拉的条目位置（绘制与命中共用）。
func (a *App) denMenu(c *canvas, sel render.Rect) []denItem {
	const itemH float32 = 24
	out := make([]denItem, len(speedDens))
	y := sel.B + 4
	for i, d := range speedDens {
		out[i] = denItem{den: d, r: rect(sel.L, y+float32(i)*itemH, sel.W(), itemH)}
	}
	return out
}

func (a *App) drawDenMenu(c *canvas) {
	if !a.speedDenOpen || len(a.denItems) == 0 {
		return
	}
	first := a.denItems[0].r
	last := a.denItems[len(a.denItems)-1].r
	box := rect(first.L-4, first.T-4, first.W()+8, last.B-first.T+8)
	c.roundBoxBorder(box.L, box.T, box.W(), box.H(), 8, render.Hex(0x111926), render.Hex(0x26324a), c.bw)
	st := c.textStyle(13, 600, render.Hex(0xe9f0fa))
	st.Tabular = true
	st.Align = 1
	st.VAlign = 1
	for _, it := range a.denItems {
		if int(a.State.Place.Den) == it.den {
			c.roundBox(it.r.L+1, it.r.T, it.r.W()-2, it.r.H(), 6, render.Hex(0x1b2534))
		}
		c.text(strconv.Itoa(it.den), it.r, st)
	}
}
