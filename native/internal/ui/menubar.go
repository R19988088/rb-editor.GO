package ui

import "rbeditor/internal/render"

const menuBarH float32 = 46

// drawMenuBar 绘制顶部菜单栏，并在有展开菜单时绘制下拉面板与菜单项。
// 所有命中几何与这里绘制使用同一份 menuBarGeom，保证像素与点击区域一致。
func (a *App) drawMenuBar(c *canvas) {
	const topH = menuBarH
	// 背景渐变与底部边框
	c.linearGrad(0, 0, c.w, topH, true,
		render.Stop{Pos: 0, Color: render.Hex(0x121a26)},
		render.Stop{Pos: 1, Color: render.Hex(0x0d141e)},
	)
	// 底边线：对齐物理像素的最后一行
	bottom := c.snap(topH)
	c.r.FillRect(render.Rect{L: 0, T: bottom - c.bw, R: c.w, B: bottom}, colLine)

	contentH := topH - c.bw

	// 品牌 logo
	logoY := (contentH - 30) / 2
	c.r.DrawImage("parts/note_red", c.snapRect(12, logoY, 30, 30))

	g := a.menuBarGeom(c)
	normalCol := render.Hex(0xb8c5d9)
	activeCol := render.Hex(0xeef4fd)
	hoverBg := render.Color{R: 1, G: 1, B: 1, A: 0.07}
	btnStyle := c.textStyle(12.5, 400, normalCol)

	// 文件 / 编辑菜单按钮
	for i, it := range g.buttons {
		col := normalCol
		if a.menuOpen == i || a.menuHoverBtn == i {
			col = activeCol
			c.roundBox(it.rect.L, it.rect.T, it.rect.w(), it.rect.h(), 6, hoverBg)
		}
		c.drawMenuIcon(it.icon, it.rect.L+11, g.btnY+(g.btnH-14)/2, 14, col)
		st := btnStyle
		st.Color = col
		st.VAlign = 1
		c.textLeft(it.label, it.rect.L+11+14+6, g.btnY+6, g.lineH, st)
	}

	// Github 外链按钮
	ghCol := normalCol
	if a.githubHover {
		ghCol = activeCol
		c.roundBox(g.github.L, g.github.T, g.github.w(), g.github.h(), 6, hoverBg)
	}
	c.drawMenuIcon("github", g.github.L+11, g.btnY+(g.btnH-14)/2, 14, ghCol)
	ghSt := btnStyle
	ghSt.Color = ghCol
	ghSt.VAlign = 1
	c.textLeft("Github", g.github.L+11+14+6, g.btnY+6, g.lineH, ghSt)

	// 曲名 + 未保存小圆点（对应 MenuBar.tsx .songtitle / .menubar__dot）
	// CSS：.menubar gap 14px；.songtitle margin-right 14px；max-width 340px；ellipsis；font-size 12px。
	if a.State.SongTitle != "" {
		avail := g.skinContainer.L - 14 - (g.github.R + 14)
		if avail > 0 {
			const maxTitleW float32 = 340
			if avail > maxTitleW {
				avail = maxTitleW
			}
			songSt := c.textStyle(12, 400, render.Hex(0x8b9bb2))
			songSt.VAlign = 1
			dotW := float32(0)
			if a.State.Dirty {
				dotW = 6 + 6 // margin-left 6 + width 6
			}
			tw := c.measure(a.State.SongTitle, songSt)
			label := a.State.SongTitle
			if tw+dotW > avail {
				label = ellipsize(c, a.State.SongTitle, songSt, avail-dotW)
				tw = c.measure(label, songSt)
			}
			if avail-dotW < 0 {
				label = ""
				tw = 0
			}
			startX := g.skinContainer.L - 14 - (tw + dotW)
			ty := (contentH - g.lineH) / 2
			if label != "" {
				c.textLeft(label, startX, ty, g.lineH, songSt)
			}
			if a.State.Dirty {
				dx := startX + tw + 6
				dy := ty + g.lineH/2 - 3
				c.roundBox(dx, dy, 6, 6, 3, render.Hex(0xffb54a))
			}
		}
	}

	// 难度页签：难度名 + 该难度的等级数值（1..12，左右拖拽调整）
	tabStyle := c.textStyle(11.5, 400, render.Hex(0x8b9bb2))
	tabValStyle := c.monoStyle(10, 400, render.Hex(0x8b9bb2))
	c.roundBoxBorder(g.tabContainer.L, g.tabContainer.T, g.tabContainer.w(), g.tabContainer.h(), 8,
		render.Hex(0x101822), render.Hex(0x1f2a3b), c.bw)
	for i, d := range g.tabLabels {
		r := g.tabs[i]
		active := string(a.State.Difficulty) == d
		dragging := a.diffDrag != nil && a.diffDrag.dragging && a.diffDrag.idx == i
		if active {
			c.r.FillRoundedGradient(c.snapRect(r.L, r.T, r.w(), r.h()), 6, 6,
				r.L, r.T, r.L, r.B,
				render.Stop{Pos: 0, Color: render.Hex(0x2c3f5b)},
				render.Stop{Pos: 1, Color: render.Hex(0x223149)},
			)
			// box-shadow: inset 0 1px 0 rgba(255,255,255,.08)
			c.r.FillRect(render.Rect{L: r.L + 3, T: r.T, R: r.R - 3, B: r.T + 1},
				render.Color{R: 1, G: 1, B: 1, A: 0.08})
		}
		st := tabStyle
		if active {
			st.Color = render.Hex(0xeef6ff)
		} else if a.diffHover == i || dragging {
			st.Color = render.Hex(0xdce8f7)
		}
		// 等级数值：拖拽中金色高亮；当前难度亮蓝；其余按标签的明暗
		vst := tabValStyle
		switch {
		case dragging:
			vst.Color = render.Hex(0xffd27a)
		case active:
			vst.Color = render.Hex(0x8fd0ff)
		case a.diffHover == i:
			vst.Color = render.Hex(0x9db9d8)
		default:
			vst.Color = render.Hex(0x7793b3)
		}
		st.VAlign = 1
		vst.VAlign = 1
		nameW := c.measure(d, tabStyle)
		valTxt := a.diffTabLevelText(d)
		valW := c.measure(valTxt, tabValStyle)
		c.text(d, render.Rect{L: r.L + diffTabPadX, T: r.T + 5, R: r.L + diffTabPadX + nameW, B: r.B - 1}, st)
		c.text(valTxt, render.Rect{L: r.R - diffTabPadX - valW, T: r.T + 5, R: r.R - diffTabPadX, B: r.B - 1}, vst)
	}

	// v3.29：编辑器顶栏「经典 / 悠久」皮肤切换（与演示顶栏同一配色语义：当前皮肤暖金高亮）。
	skinLabels := [2]string{"经典", "悠久"}
	c.roundBoxBorder(g.skinContainer.L, g.skinContainer.T, g.skinContainer.w(), g.skinContainer.h(), 8,
		render.Hex(0x101822), render.Hex(0x1f2a3b), c.bw)
	for i := 0; i < 2; i++ {
		r := g.skinBtns[i]
		active := a.editorSkin == demoSkinOrder[i]
		hover := a.editorSkinHoverBtn == i+1
		rr := render.Rect{L: r.L, T: r.T, R: r.R, B: r.B}
		st := c.textStyle(11.5, 400, render.Hex(0x8b9bb2))
		st.Align = 1
		st.VAlign = 1
		if active {
			c.r.FillRoundedGradient(c.snapRect(r.L, r.T, r.w(), r.h()), 6, 6,
				r.L, r.T, r.R, r.B,
				render.Stop{Pos: 0, Color: render.Hex(0xffc451)},
				render.Stop{Pos: 1, Color: render.Hex(0xff9a4c)})
			st.Color = render.Hex(0x1a1206)
			st.Weight = 700
		} else if hover {
			c.roundBox(r.L, r.T, r.w(), r.h(), 6, rgba(255, 255, 255, 0.10))
			st.Color = render.Hex(0xeef6ff)
		}
		c.text(skinLabels[i], rr, st)
	}

	// 展开的菜单面板：绘制在最上层（脱离工具栏裁剪区）
	if a.menuOpen >= 0 && a.menuOpen < len(g.panels) {
		a.drawMenuPanel(c, g, a.menuOpen)
	}
}

// ellipsize 按可用宽度截断文本并追加省略号（对应 CSS text-overflow: ellipsis）。
func ellipsize(c *canvas, s string, st render.TextStyle, maxW float32) string {
	if maxW <= 0 {
		return ""
	}
	if c.measure(s, st) <= maxW {
		return s
	}
	rs := []rune(s)
	for len(rs) > 0 {
		rs = rs[:len(rs)-1]
		if c.measure(string(rs)+"…", st) <= maxW {
			return string(rs) + "…"
		}
	}
	return ""
}

func (a *App) drawMenuPanel(c *canvas, g menuBarGeom, idx int) {
	p := g.panels[idx]
	// 近似 CSS box-shadow: 0 20px 44px rgba(0,0,0,.55)
	for i := 6; i >= 1; i-- {
		e := float32(i) * 3.5
		dy := float32(i)*3.0 + 2
		c.roundBox(p.rect.L-e, p.rect.T+dy, p.rect.w()+2*e, p.rect.h()+2*e, 10+e,
			render.Color{R: 0, G: 0, B: 0, A: 0.085})
	}
	c.roundBoxBorder(p.rect.L, p.rect.T, p.rect.w(), p.rect.h(), 10,
		render.Hex(0x141c29), render.Hex(0x26334a), c.bw)

	defs := menuDefs[idx].items
	itemStyle := c.textStyle(12.5, 400, render.Hex(0xdbe5f3))
	hintStyle := c.textStyle(10.5, 400, render.Hex(0x6c7c94))
	iconCol := render.Hex(0xdbe5f3)
	for i, it := range defs {
		r := p.items[i]
		if a.menuHoverItm == i {
			c.roundBox(r.L, r.T, r.w(), r.h(), 6, render.Hex(0x22304a))
		}
		c.drawMenuIcon(it.icon, r.L+9, r.T+(r.h()-14)/2, 14, iconCol)
		st := itemStyle
		st.VAlign = 1
		c.text(it.label, render.Rect{L: r.L + 9 + 14 + 9, T: r.T, R: r.R - 9, B: r.B}, st)
		if it.hint != "" {
			hs := hintStyle
			hs.Align = 2
			hs.VAlign = 1
			c.text(it.hint, render.Rect{L: r.L + 9, T: r.T, R: r.R - 9, B: r.B}, hs)
		}
	}
}
