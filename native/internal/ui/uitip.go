package ui

import (
	"strings"

	"rbeditor/internal/render"
)

// 编辑器通用悬停提示（对齐网页版 35 处 title 提示）：左侧工具栏、底部播放条、缩放栏。
// 与音符悬停信息框（hoverTip，仅舞台内）分开保存，坐标是窗口逻辑像素。

func toolTipText(t Tool) string {
	switch t {
	case ToolSelect:
		return "选择：框选音符，Shift 追加；Ctrl+C / Ctrl+V 复制粘贴到播放头"
	case ToolNote:
		return "音符：点击放置，按住向下拖成长按"
	case ToolSlide:
		return "Slide：点主轨生成头，再点追加拐点，右键确认生成；非创建状态右键删节点（含头）"
	case ToolBPM:
		return "BPM 变化：点空白新增，拖动已有线改时间，右键删除"
	case ToolReflect:
		return "反射目标：先点源音符，再点目标"
	case ToolChain:
		return "Chain：框选（成员必须同轨），右键拆链"
	case ToolSpeed:
		return "下落速度：按住音符拖动，向右/上拖增加、向左/下拖减小；每 40px 改 0.5 个绿字数值"
	}
	return ""
}

// updateEditorHoverTip 在鼠标移动时刷新 uiTip；指针在谱面舞台内时清空（由音符信息框接管）。
func (a *App) updateEditorHoverTip(x, y float32) {
	a.uiTipX, a.uiTipY = x, y
	if a.r == nil {
		a.uiTip = ""
		return
	}
	if a.menuOpen >= 0 || a.demoButtonHit(x, y) || a.selectButtonHit(x, y) {
		a.uiTip = ""
		return
	}
	g := a.geom()
	mx, my := fieldLocal(g, x, y)
	if mx >= 0 && mx < g.fieldW && my >= 0 && my < g.fieldH {
		if side, ok := a.sideMuteAt(mx, my); ok {
			if a.State.HitSound[side] {
				a.uiTip = "静音本侧判定线打击音"
			} else {
				a.uiTip = "恢复本侧判定线打击音"
			}
			return
		}
		a.uiTip = ""
		return
	}
	if x >= 0 && x < tbW && y >= menuBarH {
		a.uiTip = a.toolbarTipAt(x, y)
		return
	}
	if y >= 0 && y < menuBarH {
		a.uiTip = a.menuBarTipAt(x, y)
		return
	}
	if x >= g.stageX && x < g.stageX+g.stageW && y >= g.transportY && y < g.transportY+g.transportH {
		a.uiTip = a.transportTipAt(x, y)
		return
	}
	a.uiTip = ""
}

func (a *App) toolbarTipAt(x, y float32) string {
	if a.r == nil {
		return ""
	}
	c := newCanvas(a, a.r)
	m := a.tbLayout(c)
	if x < 0 || x >= tbW-c.bw || y < menuBarH || y >= c.h {
		return ""
	}
	// 底部缩放栏
	if y >= m.footY {
		const btnSize float32 = 22
		const zoomGap float32 = 6
		const bW float32 = 38
		groupW := btnSize + zoomGap + bW + zoomGap + btnSize
		gx := m.footW - 12 - groupW
		gy := m.footY + c.bw + 10
		if inRect(x, y, gx, gy, btnSize, btnSize) {
			return "缩小"
		}
		if inRect(x, y, gx+btnSize+zoomGap, gy, bW, btnSize) {
			return "缩放比例（25%–400%）"
		}
		if inRect(x, y, gx+btnSize+zoomGap+bW+zoomGap, gy, btnSize, btnSize) {
			return "放大"
		}
		return ""
	}
	if m.hasScroll && y >= m.footY {
		return ""
	}

	secX := float32(12)
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	bx := secX + c.bw + 10
	bw := secW - 2*c.bw - 20
	d := a.tbDims(c)
	padTop, titleH := d.padTop, d.titleH
	rowSeg, miniH, speedH := d.rowSeg, d.miniH, d.speedH
	lhSub := d.lhSub
	h1, h2, h3, h4, h5 := d.h1, d.h2, d.h3, d.h4, d.h5

	ys := menuBarH + tbTopPad - a.tbScroll
	if d.hasMeter {
		ys += d.hMeter + tbCardGap
	}
	// 卡片标题提示（对齐网页版 h3.tb__title 的 title）
	heading := func(cardY float32, tip string) string {
		if y >= cardY+padTop-2 && y <= cardY+padTop+titleH+4 {
			return tip
		}
		return ""
	}
	if tip := heading(ys, "小节线按 4/4 显示，细分线随量化变化"); tip != "" {
		return tip
	}
	ys += h1 + tbCardGap // 量化卡片

	// 放置工具
	if tip := heading(ys, "放置工具"); tip != "" {
		return tip
	}
	by := ys + padTop + titleH + 8
	ix, iy := bx+3+c.bw, by+3+c.bw
	iw := bw - 6 - 2*c.bw
	const gap float32 = 3
	colW := (iw - gap) / 2
	for i, it := range Tools {
		rx := ix + float32(i%2)*(colW+gap)
		ry := iy + float32(i/2)*(rowSeg+gap)
		if inRect(x, y, rx, ry, colW, rowSeg) {
			return toolTipText(it.ID)
		}
	}
	ys += h2 + tbCardGap

	// 轨道
	by = ys + padTop + titleH + 8
	if inRect(x, y, bx, by, checkHitWidth(a, c, "随机轨道"), tbCheckH) {
		if a.State.Tool == ToolSlide {
			return "Slide 固定轨道，不能随机（开关保留给其它工具）"
		}
		return "随机轨道（position = 0xFFFF）：开局由客户端分配；只有普通入场能随机；上排（TOP）永远是固定轨"
	}
	if inRect(x, y, bx, by+tbCheckH+tbRowGap, checkHitWidth(a, c, "Just Reflec 金色音符"), tbCheckH) {
		return "Just Reflec 金色音符：演示模式使用金盘并命中奖励 +10 分"
	}
	mbY := by + 2*(tbCheckH+tbRowGap)
	if inRect(x, y, bx, mbY, bw, miniH) {
		return "按当前随机种子重新分配随机音符的轨道（上排不变）"
	}
	ys += h3 + tbCardGap

	// 下落
	if tip := heading(ys, "下落速度：分子 = 当前分音下的个数（分音 4 时 5 = 5 拍），可输入任意数值"); tip != "" {
		return tip
	}
	by = ys + padTop + titleH + 8
	spY := by + lhSub + 6
	if inRect(x, y, a.speedInRect.L, a.speedInRect.T, a.speedInRect.W(), a.speedInRect.H()) {
		return "分子：当前分音下的个数（分音 4 时 5 = 5 拍）"
	}
	if inRect(x, y, a.speedSelRect.L, a.speedSelRect.T, a.speedSelRect.W(), a.speedSelRect.H()) {
		return "分音（分母）：3 / 4 / 6 / 8 / 16"
	}
	divY := spY + speedH + 10
	if inRect(x, y, bx, divY+1+9, checkHitWidth(a, c, "直着下落（VO）"), tbCheckH) {
		return "勾选 = 直着下落（VO，voFlag 2，固定轨）；不勾选 = 普通入场（voFlag 0，有随机入场角度，可随机）"
	}
	ys += h4 + tbCardGap

	// 显示
	if tip := heading(ys, "显示选项"); tip != "" {
		return tip
	}
	by = ys + padTop + titleH + 8
	if inRect(x, y, bx, by, checkHitWidth(a, c, "小节线 / 量化线"), tbCheckH) {
		return "显示小节线与量化细分线"
	}
	if inRect(x, y, bx, by+tbRowStepChk, checkHitWidth(a, c, "用绿色虚线表示随机音符"), tbCheckH) {
		return "用绿色虚线圆环标记随机轨道的音符"
	}
	if inRect(x, y, bx, by+2*tbRowStepChk, checkHitWidth(a, c, "TOP 0123 TOP 456 TOP"), tbCheckH) {
		return "将轨道排列改为 TOP 0123 TOP 456 TOP"
	}
	_ = h5
	// 音量
	if tip := heading(ys, "音乐 / 打击音音量（编辑器设置，不写进谱面）"); tip != "" {
		return tip
	}
	v := a.tbVolumeGeom(c)
	if inRect(x, y, v.inX[0], v.inY[0]-2, v.inW, 20) {
		return "音乐音量"
	}
	if inRect(x, y, v.inX[1], v.inY[1]-2, v.inW, 20) {
		return "判定线打击音音量"
	}
	return ""
}

// updateModalHoverTip 弹窗内的悬停提示（对齐网页版 Dialogs.tsx 的 title）：
// 难度字段输入框、由谱面 BPM 推导的只读最低/最高 BPM。
func (a *App) updateModalHoverTip(x, y float32) {
	a.uiTipX, a.uiTipY = x, y
	a.uiTip = ""
	m := a.modal
	if m == nil || m.kind != modalSong || len(m.fieldBoxes) != 12 {
		return
	}
	for i, box := range m.fieldBoxes {
		if box.W() <= 0 {
			continue
		}
		if !inRect(x, y, box.L, box.T-19, box.W(), box.H()+19) {
			continue
		}
		switch {
		case i == 1 || i == 2:
			a.uiTip = "由谱面 BPM 推导，不可编辑"
		case i >= 9 && i <= 11:
			a.uiTip = "可直接输入任意数字；下拉列表 1–15 只是快捷选择"
		}
		return
	}
}

// menuBarTipAt 顶部菜单栏的悬停提示（品牌、Github、皮肤切换、难度页签）。
func (a *App) menuBarTipAt(x, y float32) string {
	if a.r == nil {
		return ""
	}
	c := newCanvas(a, a.r)
	g := a.menuBarGeom(c)
	if x >= 8 && x <= 48 {
		return "RB谱面编辑器"
	}
	if inRect(x, y, g.github.L, g.github.T, g.github.w(), g.github.h()) {
		return "打开 GitHub 仓库"
	}
	for i, tb := range g.skinBtns {
		if inRect(x, y, tb.L, tb.T, tb.w(), tb.h()) {
			if i == 0 {
				return "使用经典皮肤"
			}
			return "使用悠久（6 代）皮肤"
		}
	}
	for i, tb := range g.tabs {
		if inRect(x, y, tb.L, tb.T, tb.w(), tb.h()) {
			label := "当前难度"
			if i >= 0 && i < len(g.tabLabels) {
				label = g.tabLabels[i]
			}
			return label + "：点击切换难度；左右拖拽调整难度等级（1–12）"
		}
	}
	return ""
}

func (a *App) transportTipAt(x, y float32) string {
	_, t, _ := a.transportRect()
	if inRect(x, y, t.playX, t.playY, t.playW, 30) {
		if a.State.Playing {
			return "暂停（空格）"
		}
		return "播放（空格）"
	}
	if inRect(x, y, t.rateDecX, t.rateY, t.rateBtnW, t.rateBtnH) {
		return "降低播放倍速 0.1x"
	}
	if inRect(x, y, t.rateIncX, t.rateY, t.rateBtnW, t.rateBtnH) {
		return "提高播放倍速 0.1x"
	}
	if inRect(x, y, t.rateValX, t.rateY, t.rateValW, t.rateBtnH) {
		return "播放倍速（0.1x–1.0x，每次 0.1）"
	}
	if inRect(x, y, t.barX, t.barY, t.barW, t.barH) {
		return "当前小节"
	}
	if inRect(x, y, t.seekX, t.seekY-2, t.seekW, 20) {
		return "点击或拖动跳转进度"
	}
	return ""
}

// wrapEditorTip 把提示文本按最大宽度折行（按 rune 折行，中文/英文混排都适用）。
func (a *App) wrapEditorTip(text string, st render.TextStyle, maxW float32) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		rs := []rune(para)
		if len(rs) == 0 {
			lines = append(lines, "")
			continue
		}
		start := 0
		for start < len(rs) {
			end := start + 1
			for end <= len(rs) {
				if a.measure(string(rs[start:end]), st) > maxW {
					end--
					break
				}
				end++
			}
			if end <= start {
				end = start + 1
			}
			if end > len(rs) {
				end = len(rs)
			}
			lines = append(lines, string(rs[start:end]))
			start = end
		}
	}
	return lines
}

// drawEditorHoverTip 在窗口顶层绘制 uiTip（靠近鼠标，自动避开窗口右/下边界）。
func (a *App) drawEditorHoverTip(c *canvas) {
	if a.uiTip == "" {
		return
	}
	st := c.textStyle(11, 400, render.Hex(0xcfe6ff))
	st.VAlign = 1
	if a.uiTipLinesFor != a.uiTip {
		a.uiTipLines = a.wrapEditorTip(a.uiTip, st, 360)
		a.uiTipLinesFor = a.uiTip
	}
	lines := a.uiTipLines
	if len(lines) == 0 {
		return
	}
	const lineH float32 = 17
	const padX, padY float32 = 9, 6
	maxW := float32(0)
	for _, ln := range lines {
		if w := a.measure(ln, st); w > maxW {
			maxW = w
		}
	}
	boxW := maxW + 2*padX + 2
	boxH := float32(len(lines))*lineH + 2*padY
	x := a.uiTipX + 14
	y := a.uiTipY + 20
	if x+boxW > c.w-6 {
		x = a.uiTipX - boxW - 12
		if x < 6 {
			x = 6
		}
	}
	if y+boxH > c.h-6 {
		y = a.uiTipY - boxH - 12
		if y < 6 {
			y = 6
		}
	}
	c.roundBoxBorder(x, y, boxW, boxH, 6, rgba(10, 16, 24, 0.95), rgba(120, 200, 255, 0.38), c.bw)
	for i, ln := range lines {
		c.textLeft(ln, x+1+padX, y+1+padY+float32(i)*lineH, lineH, st)
	}
}
