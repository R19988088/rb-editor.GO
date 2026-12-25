package ui

import (
	"strconv"
	"time"

	"rbeditor/internal/render"
)

// v3.25：官方 HOW TO PLAY 教程弹层（IPA ReflecBeat 2.1.0 根目录 how_1..6_ja@2x~ipad.png，
// CgBI 解码并等比缩到 640×764 后内嵌到 assets/howto/how_1..6.png）。
//
// 页面内容：
//
//	how_1 基本玩法（左右两个绿色 TOP 目标圈）
//	how_2 GOOD / GREAT / JUST 判定与分数
//	how_3 音符图鉴（黑/普通/金/TOP/长按/连锁/同时押）
//	how_4 音符图鉴续（含 Slide / 方向说明）
//	how_5 JUST REFLEC 与能量槽
//	how_6 PAUSE 画面（继续 / 最初から / 終了）

const demoHowtoPageCount = 6

// demoHowtoRects 计算教程弹层的面板、教程图、关闭/上一页/下一页矩形（固定居中于场地可用区）。
func demoHowtoRects(L demoLayout) (panel, img, prev, next, closeR uiRect) {
	availW := L.w - 2*L.padX
	availH := L.areaBot - L.areaTop
	pw := availW * 0.66
	if pw > 760 {
		pw = 760
	}
	if pw < 380 {
		pw = 380
	}
	topBar, botBar := float32(50), float32(48)
	imgW := pw - 48
	imgH := imgW * 764.0 / 640.0
	maxH := availH * 0.94
	if imgH+topBar+botBar > maxH {
		imgH = maxH - topBar - botBar
		if imgH < 200 {
			imgH = 200
		}
		imgW = imgH * 640.0 / 764.0
		pw = imgW + 48
	}
	ph := imgH + topBar + botBar
	px := (L.w - pw) / 2
	py := L.areaTop + (availH-ph)/2
	panel = uiRect{L: px, T: py, R: px + pw, B: py + ph}
	img = uiRect{L: px + 24, T: py + topBar, R: px + 24 + imgW, B: py + topBar + imgH}
	closeR = uiRect{L: px + pw - 72, T: py + 11, R: px + pw - 16, B: py + 41}
	prev = uiRect{L: px + 24, T: py + ph - 40, R: px + 24 + 120, B: py + ph - 10}
	next = uiRect{L: px + pw - 24 - 120, T: py + ph - 40, R: px + pw - 24, B: py + ph - 10}
	return
}

// openDemoHowto 打开教程弹层并冻结演奏时钟（若正在播放则暂停音频引擎，关闭后恢复）。
func (a *App) openDemoHowto(page int) {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	if page < 1 {
		page = 1
	}
	if page > demoHowtoPageCount {
		page = demoHowtoPageCount
	}
	if d.howtoPage == 0 {
		d.howtoWasPlay = d.phase == demoPlaying && !d.seekDrag
		if d.howtoWasPlay && d.useEngine && a.engine != nil && a.engine.State().Playing {
			d.now = a.engine.NowMS()
			a.engine.Pause()
		}
	}
	d.howtoPage = page
	a.demoPlayUISound(d, "se_window_open", "sys_window_open", 0.38)
}

// closeDemoHowto 关闭教程弹层；若打开前在播放则从冻结处恢复音频与时钟。
func (a *App) closeDemoHowto() {
	d := a.demo
	if d == nil || d.howtoPage == 0 {
		return
	}
	wasPlay := d.howtoWasPlay
	d.howtoPage = 0
	d.howtoWasPlay = false
	d.lastTick = time.Now()
	a.demoPlayUISound(d, "se_window_close", "sys_window_close", 0.36)
	if wasPlay && d.phase == demoPlaying {
		a.demoResumeEngine()
		if !d.useEngine {
			d.lastTick = time.Now()
		}
	}
}

func (a *App) demoHowtoStep(delta int) {
	d := a.demo
	if d == nil || d.howtoPage == 0 {
		return
	}
	page := d.howtoPage + delta
	if page < 1 {
		page = demoHowtoPageCount
	}
	if page > demoHowtoPageCount {
		page = 1
	}
	d.howtoPage = page
	a.demoPlayUISound(d, "se_tab", "sys_tab_change", 0.28)
}

// drawDemoHowto 绘制教程弹层（置于最顶层，包含操作面板之上）。
func (a *App) drawDemoHowto(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || d.howtoPage == 0 {
		return
	}
	c.r.FillRect(rect(0, 0, c.w, c.h), rgba(3, 6, 11, 0.78))
	panel, img, prev, next, closeR := demoHowtoRects(L)
	for i := 4; i >= 1; i-- {
		e := float32(i) * 4
		c.roundBox(panel.L-e, panel.T-e+float32(i)*3, panel.w()+2*e, panel.h()+2*e, 18+e, render.Color{R: 0, G: 0, B: 0, A: 0.08})
	}
	c.r.FillRoundedGradient(rect(panel.L, panel.T, panel.w(), panel.h()), 16, 16, panel.L, panel.T, panel.L, panel.B,
		render.Stop{Pos: 0, Color: render.Hex(0x172741)},
		render.Stop{Pos: 1, Color: render.Hex(0x0b1424)})
	c.r.FillRoundedRing(rect(panel.L, panel.T, panel.w(), panel.h()), 16, 16, c.bw, render.Hex(0x3a5a88))

	stTitle := c.textStyle(18, 800, render.Hex(0xffe19a))
	stTitle.VAlign = 1
	c.textLeft("HOW TO PLAY", panel.L+22, panel.T+12, 28, stTitle)
	stPage := c.textStyle(12, 600, render.Hex(0x9fb0c7))
	stPage.VAlign = 1
	stPage.Align = 1
	c.text("玩法说明  "+strconv.Itoa(d.howtoPage)+" / "+strconv.Itoa(demoHowtoPageCount),
		render.Rect{L: panel.L + 160, T: panel.T + 12, R: closeR.L - 12, B: panel.T + 40}, stPage)

	// 教程图（官方 CgBI 解码后的 how_1..6）；缺图时显示文字兜底。
	asset := "howto/how_" + strconv.Itoa(d.howtoPage)
	if c.r.HasImage(asset) {
		c.r.DrawImage(asset, rect(img.L, img.T, img.w(), img.h()))
	} else {
		c.r.FillRect(rect(img.L, img.T, img.w(), img.h()), rgba(255, 255, 255, 0.05))
		st := c.textStyle(14, 500, render.Hex(0xcfe0f4))
		st.Align = 1
		st.VAlign = 1
		c.text("官方教程页 how_"+strconv.Itoa(d.howtoPage), render.Rect{L: img.L, T: img.T, R: img.R, B: img.B}, st)
	}

	a.drawDemoHudBtn(c, prev, "上一页", d.hoverHowPrev, false)
	a.drawDemoHudBtn(c, next, "下一页", d.hoverHowNext, false)
	a.drawDemoHudBtn(c, closeR, "关闭 X", d.hoverHowClose, true)

	stHint := c.textStyle(11, 400, render.Hex(0x7e93b0))
	stHint.Align = 1
	stHint.VAlign = 1
	c.text("← → 翻页 · H / Esc 关闭", render.Rect{L: panel.L + 150, T: prev.T, R: panel.R - 150, B: prev.B}, stHint)
}
