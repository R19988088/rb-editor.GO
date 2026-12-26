package ui

import (
	"math"
	"strings"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

// ── P6 模态弹窗框架 ──────────────────────────────────────────────────────
//
// 对应网页版 components/Dialogs.tsx 的 Modal：遮罩 + 居中面板（740 宽，wide）+
// 头部（标题/副标题/✕）+ 主体 + 底部按钮。全部自绘，无系统控件。

type modalKind int

const (
	modalSong modalKind = iota
	modalCover
	modalExport
)

const win32MKShift = platform.ModShift

type mBtn struct {
	id       string
	label    string
	r        render.Rect
	primary  bool
	disabled bool
}

type modalState struct {
	kind  modalKind
	focus int

	panel  render.Rect
	body   render.Rect
	foot   render.Rect
	closeR render.Rect
	btns   []mBtn

	// 歌曲信息
	sID, sTitle, sTitleHira, sTitleRoman *textInput
	sArtist, sArtistHira, sArtistRoman   *textInput
	sBasic, sMedium, sHard               *textInput
	bpmMin, bpmMax                       float64
	fieldBoxes                           []render.Rect
	suggestOpen                          bool // 难度等级 1–15 快捷建议列表是否展开

	// 封面
	coverBytes   []byte
	coverTex     string
	coverBaseTex string

	// 导出
	exportIssues []issueRow
	exportName   string
}

type issueRow struct {
	level string // "error" / "warn"
	text  string
}

const exportEntriesHint = "note_bas / note_med / note_har（三难度）、info、bgm（没有原条目时用解码后的音频重新加密）、artwork / artwork2x（如果换过封面）；其余条目（pre、title_*、artist_*）原样复制。"

// modalInputs 返回弹窗内可聚焦的输入框（Tab 顺序）。
func (m *modalState) inputs() []*textInput {
	if m.kind != modalSong {
		return nil
	}
	return []*textInput{m.sID, m.sTitle, m.sTitleHira, m.sTitleRoman,
		m.sArtist, m.sArtistHira, m.sArtistRoman, m.sBasic, m.sMedium, m.sHard}
}

func (a *App) modalOpen() bool { return a.modal != nil }

// OpenDialog 按名字打开弹窗（仅供命令行验收/截图：-dialog song|cover|export）。
func (a *App) OpenDialog(kind string) {
	switch kind {
	case "song":
		a.openSongDialog()
	case "cover":
		a.openCoverDialog()
	case "export":
		a.openExportDialog()
	}
}

func (a *App) closeModal() {
	a.modal = nil
	a.scrimImg = ""
	a.hoverTip = ""
}

// ── 开关 ────────────────────────────────────────────────────────────────

func rbStr(p *string) string { return rb.Str(p) }

func chartBpmRange(a *App) chart.BpmRange {
	return chart.BpmRangeFromCharts(a.collectCharts())
}

func levelTextOf(info rb.Info, idx int) string {
	if info.Levels == nil {
		return ""
	}
	switch idx {
	case 0:
		return jsNum(info.Levels.Basic)
	case 1:
		return jsNum(info.Levels.Medium)
	}
	return jsNum(info.Levels.Hard)
}

func (a *App) openSongDialog() {
	a.captureScrimBackdrop()
	info := a.project.meta.Info
	rng := chartBpmRange(a)
	id := "0"
	if info.ID != nil {
		id = jsNum(*info.ID)
	}
	txt := func(s string) string {
		if s == "" {
			return ""
		}
		return s
	}
	m := &modalState{kind: modalSong, focus: -1, bpmMin: math.Round(rng.Min), bpmMax: math.Round(rng.Max)}
	m.sID = newInput(id, true)
	m.sTitle = newInput(txt(rbStr(info.Title)), false)
	m.sTitleHira = newInput(rbStr(info.TitleHira), false)
	m.sTitleRoman = newInput(rbStr(info.TitleRoman), false)
	m.sArtist = newInput(rbStr(info.Artist), false)
	m.sArtistHira = newInput(rbStr(info.ArtistHira), false)
	m.sArtistRoman = newInput(rbStr(info.ArtistRoman), false)
	m.sBasic = newInput(levelTextOf(info, 0), true)
	m.sMedium = newInput(levelTextOf(info, 1), true)
	m.sHard = newInput(levelTextOf(info, 2), true)
	a.modal = m
}

func (a *App) openCoverDialog() {
	a.captureScrimBackdrop()
	m := &modalState{kind: modalCover}
	a.modal = m
}

func (a *App) openExportDialog() {
	a.captureScrimBackdrop()
	m := &modalState{kind: modalExport}
	for _, it := range a.exportIssues() {
		m.exportIssues = append(m.exportIssues, issueRow{level: it.Level, text: it.Text})
	}
	m.exportName = a.songName() + ".rb"
	a.modal = m
}

// ── 布局 ────────────────────────────────────────────────────────────────

const (
	dlgPadHeadX = 18
	dlgPadHeadT = 16
	dlgPadHeadB = 12
	dlgPadBodyX = 18
	dlgPadBodyY = 16
	dlgPadFootX = 18
	dlgPadFootY = 12
	dlgBtnH     = 29
)

func (a *App) modalSub(k modalKind) string {
	if k == modalExport {
		return "复用音频与图片，重新生成 note_* 与 info"
	}
	return ""
}

func (a *App) modalTitle(k modalKind) string {
	switch k {
	case modalSong:
		return "歌曲信息"
	case modalCover:
		return "设置封面"
	default:
		return "导出 .rb 谱面"
	}
}

// modalBodyHeight 返回主体内容自然高度（不含上下 padding）。
func (a *App) modalBodyHeight(c *canvas, m *modalState) float32 {
	switch m.kind {
	case modalSong:
		labelH := c.lh("难度 Basic", 10, 400)
		return 4*(labelH+5+32) + 3*12
	case modalCover:
		return 12 + 196 + 7 + 15 + 12
	default:
		return a.exportBodyHeight(c, m)
	}
}

func (a *App) layoutModal(c *canvas, m *modalState) {
	w := float32(740)
	sub := a.modalSub(m.kind)
	titleH := c.lh("歌曲信息", 15, 600)
	headH := dlgPadHeadT + titleH + 1 + dlgPadHeadB
	if sub != "" {
		headH += 4 + c.lh(sub, 10.5, 400)
	}
	footH := float32(dlgPadFootY + dlgBtnH + 1 + dlgPadFootY)
	bodyH := a.modalBodyHeight(c, m) + 2*dlgPadBodyY
	h := headH + bodyH + footH
	maxH := c.h * 0.88
	if h > maxH {
		bodyH -= h - maxH
		h = maxH
	}
	x := float32(math.Round(float64((c.w - w) / 2)))
	y := float32(math.Round(float64((c.h - h) / 2)))
	m.panel = rect(x, y, w, h)
	m.body = rect(x+dlgPadBodyX, y+headH+dlgPadBodyY, w-2*dlgPadBodyX, bodyH-2*dlgPadBodyY)
	m.foot = rect(x, y+h-footH, w, footH)

	stClose := c.textStyle(13, 400, render.Hex(0x64748b))
	cw := c.measure("✕", stClose)
	m.closeR = rect(x+w-dlgPadHeadX-cw-8, y+dlgPadHeadT-2, cw+8, titleH+4)
}

type btnSpec struct {
	id, label string
	primary   bool
	disabled  bool
}

// layoutButtons 从右往左排按钮（与 flex justify-end 一致：specs 按视觉左→右给出）。
func (a *App) layoutButtons(c *canvas, m *modalState, specs []btnSpec) {
	m.btns = nil
	right := m.foot.R - dlgPadFootX
	st := c.textStyle(11.5, 400, render.Color{})
	for i := len(specs) - 1; i >= 0; i-- {
		s := specs[i]
		bw := c.measure(s.label, st) + 30
		r := rect(right-bw, m.foot.T+dlgPadFootY, bw, dlgBtnH)
		m.btns = append([]mBtn{{id: s.id, label: s.label, r: r, primary: s.primary, disabled: s.disabled}}, m.btns...)
		right -= bw + 8
	}
}

// ── 绘制 ────────────────────────────────────────────────────────────────

func (a *App) drawModal(c *canvas) {
	m := a.modal
	if m == nil {
		return
	}
	a.layoutModal(c, m)

	switch m.kind {
	case modalSong:
		a.layoutButtons(c, m, []btnSpec{
			{id: "cancel", label: "取消"},
			{id: "song-ok", label: "确定", primary: true},
		})
	case modalCover:
		a.layoutButtons(c, m, []btnSpec{
			{id: "cancel", label: "取消"},
			{id: "cover-clear", label: "清除"},
			{id: "cover-apply", label: "应用", primary: true, disabled: len(m.coverBytes) == 0},
		})
	case modalExport:
		errs, _ := a.exportRows(m)
		a.layoutButtons(c, m, []btnSpec{
			{id: "cancel", label: "取消"},
			{id: "export-go", label: "导出", primary: true, disabled: len(errs) > 0},
		})
	}

	a.drawScrimBackdrop(c)
	c.r.FillRect(rect(0, 0, c.w, c.h), render.Color{R: 3.0 / 255, G: 6.0 / 255, B: 11.0 / 255, A: 0.62})

	// 阴影：0 32px 90px rgba(0,0,0,0.65) 的近似
	cx := (m.panel.L + m.panel.R) / 2
	by := m.panel.B + 34
	c.r.FillRadialGradient(rect(m.panel.L-70, m.panel.T-40, m.panel.W()+140, m.panel.H()+150),
		cx, by, cx, by, m.panel.W()/2+70, m.panel.H()/2+60,
		render.Stop{Pos: 0, Color: render.Color{R: 0, G: 0, B: 0, A: 0.5}},
		render.Stop{Pos: 1, Color: render.Color{R: 0, G: 0, B: 0, A: 0}},
	)
	c.roundBoxBorder(m.panel.L, m.panel.T, m.panel.W(), m.panel.H(), 14, render.Hex(0x111926), render.Hex(0x26324a), c.bw)

	// 头部
	titleH := c.lh("歌曲信息", 15, 600)
	stTitle := c.textStyle(15, 600, render.Hex(0xeaf1fb))
	c.textLeft(a.modalTitle(m.kind), m.panel.L+dlgPadHeadX, m.panel.T+dlgPadHeadT, titleH, stTitle)
	if sub := a.modalSub(m.kind); sub != "" {
		stSub := c.textStyle(10.5, 400, render.Hex(0x6d7c93))
		c.textLeft(sub, m.panel.L+dlgPadHeadX, m.panel.T+dlgPadHeadT+titleH+4, c.lh(sub, 10.5, 400), stSub)
	}
	stClose := c.textStyle(13, 400, render.Hex(0x64748b))
	stClose.Align = 1
	stClose.VAlign = 1
	c.text("✕", m.closeR, stClose)

	headBottom := m.body.T - dlgPadBodyY
	c.fillRaw(m.panel.L, headBottom, m.panel.W(), 1, render.Hex(0x1d2738))

	// 底部
	c.fillRaw(m.foot.L, m.foot.T, m.foot.W(), m.foot.H(), render.Hex(0x0e151f))
	c.fillRaw(m.foot.L, m.foot.T, m.foot.W(), 1, render.Hex(0x1d2738))

	c.r.PushClip(render.Rect{L: m.body.L - 2, T: m.body.T, R: m.body.R + 2, B: m.foot.T - 1})
	switch m.kind {
	case modalSong:
		a.drawSongBody(c, m)
	case modalCover:
		a.drawCoverBody(c, m)
	case modalExport:
		a.drawExportBody(c, m)
	}
	c.r.PopClip()

	for _, b := range m.btns {
		a.drawDialogBtn(c, b)
	}
	if m.kind == modalSong {
		a.drawSongSuggest(c, m)
	}

	if m.kind == modalExport {
		stNote := c.textStyle(10, 400, render.Hex(0x64748b))
		note := "导出后可直接推到 Documents/rb 导入"
		noteLH := c.lh(note, 10, 400)
		c.textLeft(note, m.foot.L+dlgPadFootX, m.foot.T+(m.foot.H()-noteLH)/2, noteLH, stNote)
	}
}

func (a *App) drawDialogBtn(c *canvas, b mBtn) {
	if b.disabled {
		// .btn:disabled { opacity: .45 }：与底栏底色混合近似
		bg := render.Hex(0x0e151f)
		blend := func(col render.Color) render.Color {
			return render.Color{
				R: col.R*0.45 + bg.R*0.55,
				G: col.G*0.45 + bg.G*0.55,
				B: col.B*0.45 + bg.B*0.55,
				A: 1,
			}
		}
		if b.primary {
			c.roundBox(b.r.L, b.r.T, b.r.W(), b.r.H(), 8, blend(render.Hex(0x2471d0)))
		} else {
			c.roundBoxBorder(b.r.L, b.r.T, b.r.W(), b.r.H(), 8, blend(render.Hex(0x17202e)), blend(render.Hex(0x2a3648)), c.bw)
		}
		st := c.textStyle(11.5, 400, blend(render.Hex(0xc7d3e4)))
		st.Align = 1
		st.VAlign = 1
		c.text(b.label, b.r, st)
		return
	}
	st := c.textStyle(11.5, 400, render.Hex(0xc7d3e4))
	if b.primary {
		st.Color = render.Hex(0xf4faff)
		c.r.FillRoundedGradient(c.snapRect(b.r.L, b.r.T, b.r.W(), b.r.H()), 8, 8,
			b.r.L, b.r.T, b.r.L, b.r.B,
			render.Stop{Pos: 0, Color: render.Hex(0x2f9bff)},
			render.Stop{Pos: 1, Color: render.Hex(0x1f6fd0)},
		)
		c.r.FillRoundedRing(c.snapRect(b.r.L, b.r.T, b.r.W(), b.r.H()), 8, 8, c.bw, render.Hex(0x52b0ff))
	} else {
		c.roundBoxBorder(b.r.L, b.r.T, b.r.W(), b.r.H(), 8, render.Hex(0x17202e), render.Hex(0x2a3648), c.bw)
	}
	st.Align = 1
	st.VAlign = 1
	c.text(b.label, b.r, st)
}

// drawHintText 绘制 9.5px / 1.55 行高的灰色提示文本，支持换行。
func (a *App) drawHintText(c *canvas, s string, x, y, maxW float32) float32 {
	st := c.textStyle(9.5, 400, render.Hex(0x5d6b80))
	lines := a.wrapText(s, 9.5, 400, maxW)
	lh := float32(14.73)
	for i, ln := range lines {
		c.textLeft(ln, x, y+float32(i)*lh, lh, st)
	}
	return float32(len(lines)) * lh
}

// wrapText 按宽度折行（CJK 逐字断，西文按空格断）。
func (a *App) wrapText(s string, size float32, weight int, maxW float32) []string {
	if s == "" {
		return nil
	}
	st := cStyle(size, weight)
	var lines []string
	var cur strings.Builder
	var curW float32
	flush := func() {
		lines = append(lines, cur.String())
		cur.Reset()
		curW = 0
	}
	for _, r := range s {
		w := a.measure(string(r), st)
		if curW+w > maxW && cur.Len() > 0 {
			// 西文尽量在空格处断行
			txt := cur.String()
			if idx := strings.LastIndexByte(txt, ' '); idx > 0 && r != ' ' {
				head, tail := txt[:idx], txt[idx+1:]
				lines = append(lines, head)
				cur.Reset()
				cur.WriteString(tail)
				curW = a.measure(tail, st)
			} else {
				flush()
			}
		}
		cur.WriteRune(r)
		curW += w
	}
	if cur.Len() > 0 || len(lines) == 0 {
		lines = append(lines, cur.String())
	}
	return lines
}

func cStyle(size float32, weight int) render.TextStyle {
	return render.TextStyle{Family: fontUI, Size: size, Weight: weight, NoClip: true}
}

// ── 交互 ────────────────────────────────────────────────────────────────

func (a *App) modalMouseDown(x, y float32, mods uint32) {
	m := a.modal
	if m == nil {
		return
	}
	if !inRect(x, y, m.panel.L, m.panel.T, m.panel.W(), m.panel.H()) {
		a.closeModal()
		return
	}
	// 难度等级快捷建议浮层在弹窗按钮/其它字段之上，优先命中
	if m.kind == modalSong && a.songSuggestClick(m, x, y) {
		return
	}
	if inRect(x, y, m.closeR.L, m.closeR.T, m.closeR.W(), m.closeR.H()) {
		a.closeModal()
		return
	}
	for _, b := range m.btns {
		if inRect(x, y, b.r.L, b.r.T, b.r.W(), b.r.H()) {
			a.modalButton(b.id, b.disabled)
			return
		}
	}
	switch m.kind {
	case modalSong:
		a.songMouseDown(m, x, y, mods&win32MKShift != 0)
	case modalCover:
		a.coverMouseDown(m, x, y)
	}
}

func (a *App) modalButton(id string, disabled bool) {
	m := a.modal
	if m == nil || disabled {
		return
	}
	switch id {
	case "cancel":
		a.closeModal()
	case "song-ok":
		a.applySongDialog(m)
		a.closeModal()
	case "cover-clear":
		a.applyCover(nil)
		a.closeModal()
	case "cover-apply":
		if m.coverBytes != nil {
			a.applyCover(m.coverBytes)
		}
		a.closeModal()
	case "export-go":
		a.closeModal()
		a.doExport()
	}
}

func (a *App) modalMouseMove(x, y float32) {
	m := a.modal
	if m == nil {
		return
	}
	a.updateModalHoverTip(x, y)
	if m.kind != modalSong {
		return
	}
	ins := m.inputs()
	if m.focus >= 0 && m.focus < len(ins) && ins[m.focus].selDrag {
		a.inputDrag(ins[m.focus], x)
	}
}

func (a *App) modalMouseUp() {
	m := a.modal
	if m == nil {
		return
	}
	for _, in := range m.inputs() {
		in.selDrag = false
	}
}

func (a *App) modalKeyDown(vk uint32, mods uint32) bool {
	m := a.modal
	if m == nil {
		return false
	}
	if vk == platform.VKEscape {
		if m.suggestOpen {
			m.suggestOpen = false
		}
		return true // 网页版 Esc 不关闭弹窗（只吞掉按键）；先收起建议列表
	}
	if vk == 0x09 { // Tab
		ins := m.inputs()
		if len(ins) > 0 {
			if mods&win32MKShift != 0 {
				m.focus = (m.focus - 1 + len(ins)) % len(ins)
			} else {
				m.focus = (m.focus + 1) % len(ins)
			}
			for _, in := range ins {
				in.selDrag = false
			}
			ins[m.focus].selectAll()
			m.suggestOpen = m.kind == modalSong && m.focus >= 7 && m.focus <= 9
		}
		return true
	}
	if m.kind == modalSong {
		ins := m.inputs()
		if m.focus >= 0 && m.focus < len(ins) {
			if h, _ := a.inputKey(ins[m.focus], vk, mods); h {
				return true
			}
		}
	}
	return true
}

func (a *App) modalChar(r rune) bool {
	m := a.modal
	if m == nil {
		return false
	}
	if m.kind == modalSong {
		ins := m.inputs()
		if m.focus >= 0 && m.focus < len(ins) {
			ins[m.focus].inputChar(r)
			if m.focus >= 7 && m.focus <= 9 {
				m.suggestOpen = true
			}
		}
	}
	return true
}

// ImeText 输入法上屏回调（宿主在 WM_IME_COMPOSITION 里调用）。
func (a *App) ImeText(text string) bool {
	if a.modal == nil {
		if in, _ := a.rpActiveInput(); in != nil {
			if in.insertText(text) {
				a.rpAfterChange(a.rpFocus)
			}
			return true
		}
		return false
	}
	m := a.modal
	if m.kind == modalSong {
		ins := m.inputs()
		if m.focus >= 0 && m.focus < len(ins) {
			ins[m.focus].insertText(text)
			if m.focus >= 7 && m.focus <= 9 {
				m.suggestOpen = true
			}
		}
	}
	return true
}

func (a *App) caretRectOf(in *textInput) (x, y, w, h float32, ok bool) {
	if in == nil || in.box.W() == 0 {
		return 0, 0, 0, 0, false
	}
	st := render.TextStyle{Family: fontUI, Size: in.fontSize, Weight: 400}
	cx := in.box.L + a.bwWidth() + in.padX + a.caretX(in, st, in.caret) - in.scroll
	if cx < in.box.L+1 {
		cx = in.box.L + 1
	}
	if cx > in.box.R-2 {
		cx = in.box.R - 2
	}
	return cx, in.box.T + 7, 1, in.box.H() - 14, true
}

// CaretRect 供宿主定位输入法组字窗（CSS 坐标）。
func (a *App) CaretRect() (x, y, w, h float32, ok bool) {
	if a.modal == nil {
		if in, _ := a.rpActiveInput(); in != nil {
			return a.caretRectOf(in)
		}
		return 0, 0, 0, 0, false
	}
	m := a.modal
	if m.kind != modalSong {
		return 0, 0, 0, 0, false
	}
	ins := m.inputs()
	if m.focus < 0 || m.focus >= len(ins) {
		return 0, 0, 0, 0, false
	}
	return a.caretRectOf(ins[m.focus])
}

// modalTick 弹窗打开时要求持续重绘（输入光标闪烁）。
func (a *App) modalTick() bool { return a.modal != nil }
