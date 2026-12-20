package ui

import (
	"math"
	"strconv"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

// ── 右侧信息栏（原生版新增）──────────────────────────────────────────────
//
// 网页版没有这一列；用户要求单独在右侧放一列，用来直接编辑歌曲字段、谱面 BPM（当前难度
// 时间 0 的初始 BPM）、谱面 offset（音符区域起点 / 判定线距舞台底部高度，默认 62 px，
// 只上下移动编辑器里的谱面内容，不影响音频与导出）、
// 音频路径与「偏移补偿」（原底部播放条的「延迟」移到这里并改名，默认 70 ms，给 App 用的补偿）。
// 难度的三个等级（1..12）不在这里：直接在顶部难度页签上左右拖拽调整。

const rbW float32 = 250

const (
	rpInfoCount      = 7  // 歌曲信息字段数：ID / 曲名 / 曲名读音 / 作者名 / 作者读音 / 最低 BPM / 最高 BPM
	rpBpmIdx         = 7  // 谱面 BPM 输入框下标（当前难度时间 0 的初始 BPM，可写，可撤销）
	rpChartOffsetIdx = 8  // 谱面 offset 输入框下标（音符区域起点距舞台底部高度 px，可写，可撤销）
	rpAudioIdx       = 9  // 音频路径输入框下标
	rpOffsetIdx      = 10 // 偏移补偿输入框下标
	rpInputCount     = 11
)

type rpFieldDef struct {
	key      string
	label    string
	numeric  bool
	readonly bool
	textCol  render.Color
	ringCol  render.Color
}

var rpFieldDefs = []rpFieldDef{
	{key: "id", label: "歌曲 ID", numeric: true},
	{key: "title", label: "曲名"},
	{key: "titleHira", label: "曲名读音"},
	{key: "artist", label: "作者名"},
	{key: "artistHira", label: "作者读音"},
	{key: "bpmMin", label: "最低 BPM", readonly: true},
	{key: "bpmMax", label: "最高 BPM", readonly: true},
}

const (
	rpHintAudio       = "拖入音频文件，或输入路径后回车"
	rpHintOffset      = "给 App 用的偏移补偿，默认 70 ms"
	rpHintBpm         = "当前难度时间 0 的初始 BPM，可撤销"
	rpHintChartOffset = "音符区域起点距底部高度，拖拽/双击调（默认 62）"
)

// rpGeom 是右侧栏的布局（绘制与命中测试共用）。坐标为 CSS 逻辑像素。
type rpGeom struct {
	x, y, w, h                                          float32
	secX, secW                                          float32
	padTop, titleH, labelH, inputH                      float32
	rowStep                                             float32
	card1Y, card1H                                      float32
	cardBpmY, cardBpmH                                  float32
	cardChartOffY, cardChartOffH                        float32
	card2Y, card2H                                      float32
	card3Y, card3H                                      float32
	boxes                                               [rpInputCount]render.Rect
	labelYs                                             [rpInputCount]float32
	hintBpmY, hintChartOffsetY, hintAudioY, hintOffsetY float32
	contentBottom                                       float32 // 未滚动时最后一张卡片底边 y
	maxScroll                                           float32
	hasScroll                                           bool
}

func (a *App) rpLayout(c *canvas) rpGeom {
	var g rpGeom
	g.w = rbW
	g.x = c.w - rbW
	g.y = menuBarH
	g.h = c.h - menuBarH
	g.secX = g.x + 12

	g.padTop = c.bw + 8
	g.titleH = c.lhText("歌曲信息", 9.5, 700)
	g.labelH = c.lhText("曲名读音", 10, 400)
	g.inputH = 27
	g.rowStep = g.labelH + 2 + g.inputH + 3

	// 先按「没有滚动条」估算高度（卡片高度与宽度无关）
	c1Total := float32(rpInfoCount)*g.rowStep - 3
	bodyBpm := g.labelH + 2 + g.inputH + 3 + c.lhText(rpHintBpm, 10, 400)
	bodyChartOff := g.labelH + 2 + g.inputH + 3 + c.lhText(rpHintChartOffset, 10, 400)
	bodyCard := g.labelH + 2 + g.inputH + 3 + c.lhText(rpHintOffset, 10, 400)
	cardH1 := g.padTop + g.titleH + 8 + c1Total + g.padTop
	cardHBpm := g.padTop + g.titleH + 8 + bodyBpm + g.padTop
	cardHChartOff := g.padTop + g.titleH + 8 + bodyChartOff + g.padTop
	cardH2 := g.padTop + g.titleH + 8 + bodyCard + g.padTop

	g.hasScroll = false
	clamp := func(has bool) {
		g.card1Y = g.y + tbTopPad - a.rpScroll
		g.card1H = cardH1
		g.cardBpmY = g.card1Y + cardH1 + tbCardGap
		g.cardBpmH = cardHBpm
		g.cardChartOffY = g.cardBpmY + cardHBpm + tbCardGap
		g.cardChartOffH = cardHChartOff
		g.card2Y = g.cardChartOffY + cardHChartOff + tbCardGap
		g.card2H = cardH2
		g.card3Y = g.card2Y + cardH2 + tbCardGap
		g.card3H = cardH2
		g.contentBottom = g.card3Y + cardH2
		total := tbTopPad + cardH1 + tbCardGap + cardHBpm + tbCardGap + cardHChartOff + tbCardGap + cardH2 + tbCardGap + cardH2 + tbTopPad
		if total > g.h {
			g.maxScroll = total - g.h
			g.hasScroll = true
		} else {
			g.maxScroll = 0
		}
	}
	clamp(false)
	if g.hasScroll {
		g.secW = rbW - c.bw - 24 - 8
	} else {
		g.secW = rbW - c.bw - 24
	}
	if a.rpScroll > g.maxScroll {
		a.rpScroll = g.maxScroll
	}
	if a.rpScroll < 0 {
		a.rpScroll = 0
	}
	clamp(g.hasScroll)
	g.secW = rbW - c.bw - 24
	if g.hasScroll {
		g.secW -= 8
	}

	bx := g.secX + c.bw + 10
	bw := g.secW - 2*c.bw - 20

	// 歌曲信息字段
	bodyTop := g.card1Y + g.padTop + g.titleH + 8
	for i := 0; i < rpInfoCount; i++ {
		g.labelYs[i] = bodyTop + float32(i)*g.rowStep
		by := g.labelYs[i] + g.labelH + 2
		g.boxes[i] = rect(bx, by, bw, g.inputH)
	}
	// 谱面 BPM
	bodyBpmY := g.cardBpmY + g.padTop + g.titleH + 8
	g.labelYs[rpBpmIdx] = bodyBpmY
	g.boxes[rpBpmIdx] = rect(bx, bodyBpmY+g.labelH+2, bw, g.inputH)
	g.hintBpmY = bodyBpmY + g.labelH + 2 + g.inputH + 3
	// 谱面 offset
	bodyChartOffY := g.cardChartOffY + g.padTop + g.titleH + 8
	g.labelYs[rpChartOffsetIdx] = bodyChartOffY
	g.boxes[rpChartOffsetIdx] = rect(bx, bodyChartOffY+g.labelH+2, bw, g.inputH)
	g.hintChartOffsetY = bodyChartOffY + g.labelH + 2 + g.inputH + 3
	// 音频
	body2 := g.card2Y + g.padTop + g.titleH + 8
	g.labelYs[rpAudioIdx] = body2
	g.boxes[rpAudioIdx] = rect(bx, body2+g.labelH+2, bw, g.inputH)
	g.hintAudioY = body2 + g.labelH + 2 + g.inputH + 3
	// 偏移补偿
	body3 := g.card3Y + g.padTop + g.titleH + 8
	g.labelYs[rpOffsetIdx] = body3
	g.boxes[rpOffsetIdx] = rect(bx, body3+g.labelH+2, bw, g.inputH)
	g.hintOffsetY = body3 + g.labelH + 2 + g.inputH + 3
	return g
}

// rpInitInputs 创建右侧栏输入控件（New 时调用）。
func (a *App) rpInitInputs() {
	ins := make([]*textInput, rpInputCount)
	for i := 0; i < rpInfoCount; i++ {
		ins[i] = newInput("", rpFieldDefs[i].numeric)
		ins[i].maxLen = 120
	}
	ins[rpBpmIdx] = newInput("", true)
	ins[rpBpmIdx].maxLen = 12
	ins[rpChartOffsetIdx] = newInput("", true)
	ins[rpChartOffsetIdx].maxLen = 8
	ins[rpAudioIdx] = newInput("", false)
	ins[rpAudioIdx].maxLen = 500
	ins[rpAudioIdx].placeholder = "拖入音频，或点此输入路径"
	ins[rpOffsetIdx] = newInput("", true)
	ins[rpOffsetIdx].maxLen = 8
	a.rpInputs = ins
	a.rpFocus = -1
}

// liveBpmRange 按「有音符的难度才算」的规则实时推导当前 BPM 范围（与导出时 BpmRangeFromCharts 一致），
// 避免每帧为只读字段复制全部音符。
func (a *App) liveBpmRange() chart.BpmRange {
	type entry struct {
		hasNotes bool
		bpms     []chart.BpmEvent
	}
	var list []entry
	for _, d := range chart.DIFFS {
		if d == a.State.Difficulty {
			list = append(list, entry{hasNotes: len(a.State.Notes) > 0, bpms: a.State.BPMEvents})
		} else if s, ok := a.diffStore[d]; ok {
			list = append(list, entry{hasNotes: len(s.Notes) > 0, bpms: s.BPMEvents})
		}
	}
	use := list[:0]
	for _, e := range list {
		if e.hasNotes {
			use = append(use, e)
		}
	}
	if len(use) == 0 {
		use = list
	}
	minV, maxV := math.Inf(1), math.Inf(-1)
	for _, e := range use {
		for _, ev := range e.bpms {
			if !(ev.Bpm > 0) {
				continue
			}
			if ev.Bpm < minV {
				minV = ev.Bpm
			}
			if ev.Bpm > maxV {
				maxV = ev.Bpm
			}
		}
	}
	if math.IsInf(minV, 0) || math.IsInf(maxV, 0) || math.IsNaN(minV) || math.IsNaN(maxV) {
		return chart.BpmRange{Min: 150, Max: 150}
	}
	return chart.BpmRange{Min: minV, Max: maxV}
}

func optNum(p *float64) string {
	if p == nil {
		return ""
	}
	return jsNum(*p)
}

func optStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// rpDesired 返回某个输入框在「未聚焦」时应显示的文本。
func (a *App) rpDesired(idx int) string {
	info := &a.project.meta.Info
	switch idx {
	case rpBpmIdx:
		// 与舞台 BPM 线标签同一套数字格式；取当前难度时间 0 生效的 BPM
		return formatBpm(chart.BpmAt(a.State.BPMEvents, 0))
	case rpChartOffsetIdx:
		return strconv.FormatFloat(math.Round(a.State.NoteOffset), 'f', 0, 64)
	case rpAudioIdx:
		return a.project.audioPath
	case rpOffsetIdx:
		return strconv.FormatFloat(math.Round(a.State.Delay), 'f', 0, 64)
	case 0:
		return optNum(info.ID)
	case 1:
		return optStr(info.Title)
	case 2:
		return optStr(info.TitleHira)
	case 3:
		return optStr(info.Artist)
	case 4:
		return optStr(info.ArtistHira)
	case 5:
		return jsNum(a.liveBpmRange().Min)
	case 6:
		return jsNum(a.liveBpmRange().Max)
	}
	return ""
}

// syncRpInputs 让未聚焦的输入框跟随工程数据（弹窗修改/导入/撤销/切难度后自动刷新）。
func (a *App) syncRpInputs() {
	if len(a.rpInputs) != rpInputCount {
		return
	}
	for i, in := range a.rpInputs {
		if i == a.rpFocus {
			continue
		}
		want := a.rpDesired(i)
		if in.String() != want {
			in.SetText(want)
		}
	}
}

func (a *App) drawRightPanel(c *canvas) {
	if len(a.rpInputs) != rpInputCount {
		a.rpInitInputs()
	}
	g := a.rpLayout(c)
	a.syncRpInputs()

	top := c.snap(menuBarH)
	px := c.w - rbW
	// 背景（与左栏同色系）
	c.linearGrad(px, menuBarH, rbW-c.bw, c.h-menuBarH, true,
		render.Stop{Pos: 0, Color: render.Hex(0x0e1520)},
		render.Stop{Pos: 1, Color: render.Hex(0x0a0f17)},
	)
	lb := c.snap(px)
	c.r.FillRect(render.Rect{L: lb, T: top, R: lb + c.bw, B: c.h}, colLine)

	c.r.PushClip(render.Rect{L: lb, T: top, R: c.w, B: c.h})

	m := tbMetrics{x: px, y: menuBarH, w: rbW, h: c.h - menuBarH, hasScroll: g.hasScroll}
	labelSt := c.textStyle(10, 400, render.Hex(0x7f8da3))
	hintSt := c.textStyle(10, 400, render.Hex(0x66758b))

	// ── 1. 歌曲信息 ──
	a.tbSection(c, m, g.secX, g.card1Y, g.card1H, "歌曲信息", g.padTop, g.titleH, func(bx, by, bw float32) {
		for i, def := range rpFieldDefs {
			box := g.boxes[i]
			labelY := g.labelYs[i]
			c.drawTracked(def.label, box.L, labelY, g.labelH, labelSt, 0.4, 0)
			if def.readonly {
				bw1 := c.bw
				c.roundBoxBorder(box.L, box.T, box.W(), box.H(), 6, render.Hex(0x0a1018), render.Hex(0x222e42), bw1)
				val := a.rpDesired(i)
				stv := c.textStyle(12, 400, render.Hex(0xb7c5d8))
				c.textLeft(val, box.L+bw1+8, box.T+(box.H()-c.lh("0", 12, 400))/2, box.H(), stv)
				continue
			}
			focus := a.rpFocus == i
			a.drawInputEx(c, a.rpInputs[i], box, focus, def.ringCol, def.textCol)
		}
	})

	// ── 2. 谱面 BPM（当前难度时间 0 的初始 BPM，失焦/回车提交，可撤销）──
	a.tbSection(c, m, g.secX, g.cardBpmY, g.cardBpmH, "谱面 BPM", g.padTop, g.titleH, func(bx, by, bw float32) {
		box := g.boxes[rpBpmIdx]
		c.drawTracked("初始 BPM", box.L, g.labelYs[rpBpmIdx], g.labelH, labelSt, 0.4, 0)
		a.drawInputEx(c, a.rpInputs[rpBpmIdx], box, a.rpFocus == rpBpmIdx, render.Color{}, render.Color{})
		lh := c.lhText(rpHintBpm, 10, 400)
		c.textLeft(rpHintBpm, box.L, g.hintBpmY, lh, hintSt)
	})

	// ── 3. 谱面 offset（音符区域起点 / 判定线距舞台底部高度，默认 62 px；上下移动音符，不影响音频）──
	a.tbSection(c, m, g.secX, g.cardChartOffY, g.cardChartOffH, "谱面 offset", g.padTop, g.titleH, func(bx, by, bw float32) {
		box := g.boxes[rpChartOffsetIdx]
		dragging := a.offDrag != nil && a.offDrag.dragging
		lst := labelSt
		if dragging {
			lst.Color = render.Hex(0xffd27a)
		}
		c.drawTracked("音符区域起点", box.L, g.labelYs[rpChartOffsetIdx], g.labelH, lst, 0.4, 0)
		edge := render.Color{}
		if dragging {
			edge = render.Color{R: 1, G: 0xc4 / 255.0, B: 0x51 / 255.0, A: 0.85}
		}
		a.drawInputEx(c, a.rpInputs[rpChartOffsetIdx], box, a.rpFocus == rpChartOffsetIdx, edge, render.Color{})
		pxSt := c.textStyle(10.5, 400, render.Hex(0x7d8ba2))
		pxSt.VAlign = 1
		c.textLeft("px", box.R+c.bw+4, box.T, box.H(), pxSt)
		lh := c.lhText(rpHintChartOffset, 10, 400)
		c.textLeft(rpHintChartOffset, box.L, g.hintChartOffsetY, lh, hintSt)
	})

	// ── 4. 音频 ──
	a.tbSection(c, m, g.secX, g.card2Y, g.card2H, "音频", g.padTop, g.titleH, func(bx, by, bw float32) {
		box := g.boxes[rpAudioIdx]
		c.drawTracked("音频路径", box.L, g.labelYs[rpAudioIdx], g.labelH, labelSt, 0.4, 0)
		a.drawInputEx(c, a.rpInputs[rpAudioIdx], box, a.rpFocus == rpAudioIdx, render.Color{}, render.Color{})
		lh := c.lhText(rpHintAudio, 10, 400)
		c.textLeft(rpHintAudio, box.L, g.hintAudioY, lh, hintSt)
	})

	// ── 5. 偏移补偿 ──
	a.tbSection(c, m, g.secX, g.card3Y, g.card3H, "偏移补偿", g.padTop, g.titleH, func(bx, by, bw float32) {
		box := g.boxes[rpOffsetIdx]
		c.drawTracked("偏移补偿", box.L, g.labelYs[rpOffsetIdx], g.labelH, labelSt, 0.4, 0)
		a.drawInputEx(c, a.rpInputs[rpOffsetIdx], box, a.rpFocus == rpOffsetIdx, render.Color{}, render.Color{})
		msSt := c.textStyle(10.5, 400, render.Hex(0x7d8ba2))
		msSt.VAlign = 1
		c.textLeft("ms", box.R+c.bw+4, box.T, box.H(), msSt)
		lh := c.lhText(rpHintOffset, 10, 400)
		c.textLeft(rpHintOffset, box.L, g.hintOffsetY, lh, hintSt)
	})
	c.r.PopClip()

	// 滚动条（与左栏一致）
	if g.maxScroll > 0 {
		trackX := c.w - c.bw - 8
		c.fillRaw(trackX, top, 8, m.h, render.Color{R: 0, G: 0, B: 0, A: 0.12})
		th := m.h * (m.h / (m.h + g.maxScroll))
		if th < 24 {
			th = 24
		}
		ty := top + (m.h-th)*(a.rpScroll/g.maxScroll)
		c.roundBox(trackX, ty, 8, th, 4, render.Color{R: 0.42, G: 0.47, B: 0.55, A: 0.55})
	}
}

// ── 右侧栏交互 ───────────────────────────────────────────────────────────

// rpEditable 判断字段是否可写（最低/最高 BPM 只读）。
func rpEditable(idx int) bool {
	if idx < 0 || idx >= rpInputCount {
		return false
	}
	if idx < rpInfoCount && rpFieldDefs[idx].readonly {
		return false
	}
	return true
}

// rpCommitFocus 让当前聚焦的输入框失焦：偏移补偿/谱面 BPM/音频路径在这里才真正生效。
func (a *App) rpCommitFocus() {
	idx := a.rpFocus
	if idx < 0 || idx >= len(a.rpInputs) {
		a.rpFocus = -1
		return
	}
	in := a.rpInputs[idx]
	a.rpFocus = -1
	in.selDrag = false
	switch idx {
	case rpBpmIdx:
		text := strings.TrimSpace(in.String())
		if v, ok := parseJSNumber(text); ok && v > 0 && !math.IsInf(v, 0) {
			// 与 UpsertBpm 的 round3 对齐后再判一次，避免四舍五入成 0 的 BPM
			if rv := math.Round(v*1000) / 1000; rv > 0 {
				a.setInitialBpm(rv)
			}
		}
		in.SetText(a.rpDesired(idx))
	case rpChartOffsetIdx:
		// 谱面 offset：音符区域起点高度（24..420 px，取整到 1px，可撤销），失焦/回车才生效
		text := strings.TrimSpace(in.String())
		if v, ok := parseJSNumber(text); ok {
			a.setChartOffset(v)
		}
		in.SetText(a.rpDesired(idx))
	case rpOffsetIdx:
		text := strings.TrimSpace(in.String())
		if text == "" {
			a.changeDelay(0)
		} else if v, err := strconv.ParseFloat(text, 64); err == nil {
			a.changeDelay(v)
		}
		in.SetText(a.rpDesired(idx))
	case rpAudioIdx:
		path := strings.TrimSpace(in.String())
		if path != "" && path != a.project.audioPath {
			a.loadAudioFromPath(path)
		}
		in.SetText(a.rpDesired(idx))
	default:
		if !rpEditable(idx) {
			return
		}
		// 数值字段非法中间态（如仅输入 "-"）→ 还原为当前工程值
		in.SetText(a.rpDesired(idx))
	}
}

// setInitialBpm 把当前难度时间 0 的 BPM 设为 bpm（一次可撤销的编辑，Undo 可回退）。
// 与 BPM 变化工具改 BPM 数值一致：只改 BPM 事件表，不移动音符。
func (a *App) setInitialBpm(bpm float64) {
	if !(bpm > 0) || math.IsNaN(bpm) || math.IsInf(bpm, 0) {
		return
	}
	if cur := chart.BpmAt(a.State.BPMEvents, 0); math.Abs(cur-bpm) < 1e-9 {
		return
	}
	a.touch("rpbpm:0", true)
	a.State.BPMEvents = chart.UpsertBpm(a.State.BPMEvents, 0, bpm)
	a.State.Dirty = true
}

// rpAfterChange 输入内容变化后实时写回工程数据（文本/数值字段即时生效）。
func (a *App) rpAfterChange(idx int) {
	if idx == rpOffsetIdx {
		text := strings.TrimSpace(a.rpInputs[idx].String())
		if text == "" || text == "-" {
			return
		}
		if v, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(v) {
			a.changeDelay(v)
		}
		return
	}
	if idx < 0 || idx >= rpInfoCount {
		return
	}
	in := a.rpInputs[idx]
	text := in.String()
	info := &a.project.meta.Info
	parseNum := func() (float64, bool) {
		t := strings.TrimSpace(text)
		if t == "" || t == "-" || t == "." || t == "-." {
			if t == "" {
				return 0, true
			}
			return 0, false
		}
		v, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	}
	switch idx {
	case 0:
		if v, ok := parseNum(); ok {
			info.ID = &v
		}
	case 1:
		v := text
		info.Title = &v
		a.State.SongTitle = v
	case 2:
		v := text
		info.TitleHira = &v
	case 3:
		v := text
		info.Artist = &v
	case 4:
		v := text
		info.ArtistHira = &v
	default:
		return
	}
	a.State.Dirty = true
}

// rpMouseDown 处理右侧栏内的点击；命中或落在栏内都返回 true（不让事件穿透到舞台）。
func (a *App) rpMouseDown(x, y float32, mods uint32) bool {
	if a.r == nil {
		return false
	}
	c := newCanvas(a, a.r)
	if x < c.w-rbW || y < menuBarH || y < 0 || x >= c.w || y >= c.h {
		return false
	}
	g := a.rpLayout(c)
	shift := mods&win32.MK_SHIFT != 0
	for i := 0; i < rpInputCount; i++ {
		box := g.boxes[i]
		// 标签 + 输入框整块可点（与弹窗一致）
		if inRect(x, y, box.L-2, g.labelYs[i]-2, box.W()+4, (box.B+2)-(g.labelYs[i]-2)) {
			if !rpEditable(i) {
				if a.rpFocus >= 0 {
					a.rpCommitFocus()
				}
				return true
			}
			if i == rpChartOffsetIdx && a.rpFocus != i {
				// 谱面 offset：单击不编辑；按住左右拖拽调值，双击进入文本编辑
				a.rpOffsetFieldDown(x, y)
				return true
			}
			if a.rpFocus != i {
				if a.rpFocus >= 0 {
					a.rpCommitFocus()
				}
				a.rpFocus = i
				if i == rpOffsetIdx {
					a.rpOffsetBase = a.State.Delay
				}
				for _, in := range a.rpInputs {
					in.selDrag = false
				}
			}
			in := a.rpInputs[i]
			in.box = box
			if inRect(x, y, box.L, box.T, box.W(), box.H()) {
				a.inputHit(in, x, y, shift)
			} else {
				in.selectAll()
			}
			return true
		}
	}
	// 点右侧栏空白处：失焦提交
	if a.rpFocus >= 0 {
		a.rpCommitFocus()
	}
	return true
}

func (a *App) rpKeyDown(vk uint32, mods uint32) bool {
	if a.rpFocus < 0 || a.rpFocus >= len(a.rpInputs) {
		return false
	}
	in := a.rpInputs[a.rpFocus]
	switch vk {
	case vkReturn:
		if a.rpFocus == rpAudioIdx {
			a.rpCommitFocus()
		} else {
			// 文本/数值字段已实时生效：Enter 仅收尾
			a.rpCommitFocus()
		}
		return true
	case win32.VK_ESCAPE:
		// 取消本次编辑：还原为工程当前值并失焦（偏移补偿恢复为聚焦前的值）
		idx := a.rpFocus
		a.rpFocus = -1
		in.selDrag = false
		if idx == rpOffsetIdx {
			a.changeDelay(a.rpOffsetBase)
		}
		in.SetText(a.rpDesired(idx))
		return true
	case 0x09: // Tab：在可编辑字段间切换
		dir := 1
		if mods&win32.MK_SHIFT != 0 {
			dir = -1
		}
		cur := a.rpFocus
		next := cur
		for k := 0; k < rpInputCount; k++ {
			next = (next + dir + rpInputCount) % rpInputCount
			if rpEditable(next) {
				break
			}
		}
		if next != cur {
			a.rpCommitFocus()
			a.rpFocus = next
			for _, in2 := range a.rpInputs {
				in2.selDrag = false
			}
			a.rpInputs[next].selectAll()
		}
		return true
	}
	if h, changed := a.inputKey(in, vk, mods); h {
		if changed {
			a.rpAfterChange(a.rpFocus)
		}
		return true
	}
	// 输入框聚焦时吞掉所有按键（避免触发全局快捷键）
	return true
}

func (a *App) rpChar(r rune) bool {
	if a.rpFocus < 0 || a.rpFocus >= len(a.rpInputs) {
		return false
	}
	in := a.rpInputs[a.rpFocus]
	if in.inputChar(r) {
		a.rpAfterChange(a.rpFocus)
	}
	return true
}

// rpActiveInput 返回当前聚焦的右侧栏输入框（IME / 光标定位用）。
func (a *App) rpActiveInput() (*textInput, int) {
	if a.rpFocus < 0 || a.rpFocus >= len(a.rpInputs) {
		return nil, -1
	}
	return a.rpInputs[a.rpFocus], a.rpFocus
}

// rpWheel 处理右侧栏滚轮。
func (a *App) rpWheel(delta int, x, y float32) bool {
	if a.r == nil {
		return false
	}
	c := newCanvas(a, a.r)
	if x < c.w-rbW || y < menuBarH {
		return false
	}
	a.rpScroll -= float32(delta) / 120 * 100
	g := a.rpLayout(c)
	if a.rpScroll > g.maxScroll {
		a.rpScroll = g.maxScroll
	}
	if a.rpScroll < 0 {
		a.rpScroll = 0
	}
	return true
}

// rpSetAudioPath 音频成功载入后写入工程（由异步结果回调调用）。
func (a *App) rpSetAudioPath(path string) {
	a.project.audioPath = path
	if len(a.rpInputs) == rpInputCount && a.rpFocus != rpAudioIdx {
		a.rpInputs[rpAudioIdx].SetText(path)
	}
}
