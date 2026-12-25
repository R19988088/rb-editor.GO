package ui

import (
	"fmt"
	"path/filepath"

	"rbeditor/internal/render"
)

// v3.64：选曲画面绘制（768×1360 原版布局）。所有坐标与 select.go 中的命中几何一致。

var (
	selInk     = render.Hex(0x3a2a12)
	selInkSoft = render.Hex(0x6b5940)
	selWhite   = render.Hex(0xffffff)
	selGold    = render.Hex(0xffe27a)
)

type selectPaint struct {
	a   *App
	c   *canvas
	box render.Rect
	u   float32
	s   *selectState
}

func (p *selectPaint) px(x, y float32) (float32, float32) {
	return p.box.L + x*p.u, p.box.T + y*p.u
}

func (p *selectPaint) fillRect(x, y, w, h float32, col render.Color) {
	l, t := p.px(x, y)
	p.c.r.FillRect(rect(l, t, w*p.u, h*p.u), col)
}

func (p *selectPaint) roundRect(x, y, w, h, rad float32, col render.Color) {
	l, t := p.px(x, y)
	p.c.r.FillRoundedRect(rect(l, t, w*p.u, h*p.u), rad*p.u, rad*p.u, col)
}

func (p *selectPaint) roundBorder(x, y, w, h, rad, bw float32, fill, border render.Color) {
	l, t := p.px(x, y)
	r := rect(l, t, w*p.u, h*p.u)
	if fill.A > 0 {
		p.c.r.FillRoundedRect(r, rad*p.u, rad*p.u, fill)
	}
	if border.A > 0 {
		p.c.r.FillRoundedRing(r, rad*p.u, rad*p.u, bw*p.u, border)
	}
}

// blitRaw 把整张贴图缩放到逻辑矩形 (x,y,w,h)。
func (p *selectPaint) blitRaw(asset string, x, y, w, h, alpha float32) bool {
	if alpha <= 0 || w <= 0 || h <= 0 {
		return false
	}
	if !p.c.r.HasImage(asset) {
		return false
	}
	l, t := p.px(x, y)
	p.c.r.DrawImageOpacity(asset, rect(l, t, w*p.u, h*p.u), alpha)
	return true
}

// blitGeo 复刻 RB_悠久 gfx.Canvas.BlitGeo：贴图带 +2px 边距，按逻辑内容盒 (x,y,gw,gh) 居中绘制原始像素尺寸。
func (p *selectPaint) blitGeo(asset string, x, y, gw, gh, alpha float32) bool {
	if alpha <= 0 || gw <= 0 || gh <= 0 {
		return false
	}
	if !p.c.r.HasImage(asset) {
		return false
	}
	tw, th := p.c.r.ImageSize(asset)
	if tw <= 0 || th <= 0 {
		return false
	}
	px := (float32(tw) - gw) / 2
	py := (float32(th) - gh) / 2
	l, t := p.px(x-px, y-py)
	p.c.r.DrawImageOpacity(asset, rect(l, t, float32(tw)*p.u, float32(th)*p.u), alpha)
	return true
}

func (p *selectPaint) textBox(s string, x, y, w, h, size float32, col render.Color, weight, align, valign int) {
	if s == "" || size <= 0 {
		return
	}
	l, t := p.px(x, y)
	st := p.c.textStyle(size*p.u, weight, col)
	st.Align = align
	st.VAlign = valign
	p.c.text(s, rect(l, t, w*p.u, h*p.u), st)
}

func (p *selectPaint) textW(s string, size float32, weight int) float32 {
	st := p.c.textStyle(size*p.u, weight, selWhite)
	return p.c.measure(s, st) / p.u
}

func (p *selectPaint) textShadowBox(s string, x, y, w, h, size float32, col render.Color, align int) {
	if s == "" {
		return
	}
	p.textBox(s, x+1.2, y+1.6, w, h, size, rgba(0, 0, 0, col.A*0.68), 700, align, 1)
	p.textBox(s, x, y, w, h, size, col, 700, align, 1)
}

func (p *selectPaint) shrinkText(s string, size, maxW float32, weight int) string {
	if s == "" {
		return s
	}
	if p.textW(s, size, weight) <= maxW {
		return s
	}
	rs := []rune(s)
	for len(rs) > 0 {
		cand := string(rs) + "…"
		if p.textW(cand, size, weight) <= maxW {
			return cand
		}
		rs = rs[:len(rs)-1]
	}
	return ""
}

func (p *selectPaint) wrapLines(s string, size, maxW float32, maxLines int) []string {
	rs := []rune(s)
	var out []string
	for len(rs) > 0 && len(out) < maxLines {
		n := len(rs)
		for n > 1 && p.textW(string(rs[:n]), size, 400) > maxW {
			n--
		}
		out = append(out, string(rs[:n]))
		rs = rs[n:]
	}
	if len(rs) > 0 && len(out) > 0 {
		// 最后一行补省略号
		last := []rune(out[len(out)-1])
		for len(last) > 1 && p.textW(string(last)+"…", size, 400) > maxW {
			last = last[:len(last)-1]
		}
		out[len(out)-1] = string(last) + "…"
	}
	return out
}

// ── 入口绘制 ───────────────────────────────────────────────────────────────

func (a *App) drawSelectScreen(c *canvas) {
	s := a.selectUI
	if s == nil || !s.active {
		return
	}
	// 窗口铺底（左右黑边），再把 768×1360 原版画布等比居中。
	c.r.FillRect(rect(0, 0, c.w, c.h), render.Hex(0x030b15))
	box, u := selectBoxFor(c)
	if u <= 0 {
		return
	}
	p := &selectPaint{a: a, c: c, box: box, u: u, s: s}

	c.r.PushClip(box)
	c.linearGrad(box.L, box.T, box.R-box.L, box.B-box.T, true,
		render.Stop{Pos: 0, Color: render.Hex(0x103f6d)},
		render.Stop{Pos: 0.55, Color: render.Hex(0x0a2a4d)},
		render.Stop{Pos: 1, Color: render.Hex(0x04101f)},
	)
	// 顶部高光带（原版 768×6 浅青半透明）
	p.fillRect(0, 0, selectLogicalW, 6, rgba(95, 212, 255, 0.53))

	p.drawDirectoryCard()
	p.drawStatusStrip()
	p.drawTabs()
	p.drawMainPanel()
	p.drawSortBar()
	p.drawInfoBar()
	p.drawPositionBar()
	p.drawCardGrid()
	p.drawSortPopup()
	p.drawGenrePopup()
	p.drawCoverMenu()
	p.drawBottomHints()
	if s.starting {
		p.fillRect(0, 0, selectLogicalW, selectLogicalH, rgba(0, 0, 0, 0.52))
		p.roundRect(184, 632, 400, 76, 16, rgba(16, 10, 36, 0.86))
		p.roundBorder(184, 632, 400, 76, 16, 2, rgba(0, 0, 0, 0), rgba(255, 222, 130, 0.85))
		p.textShadowBox("正在载入乐曲…", 184, 632, 400, 76, 22, selWhite, 1)
	}

	c.r.SetAdditive(false)
	c.r.PopClip()
	// 原版画布外框细线，避免与窗口黑边融为一体
	c.r.FillRoundedRing(rect(box.L-1, box.T-1, box.R-box.L+2, box.B-box.T+2), 2, 2, 1, rgba(120, 170, 220, 0.28))
}

// ── 歌曲目录卡（原好友卡位） ────────────────────────────────────────────────

func (p *selectPaint) drawDirectoryCard() {
	s := p.s
	ax, ay := float32(289), float32(57)
	p.fillRect(ax+9, ay+10, 172, 290, render.Hex(0xfaf0d8))
	p.blitGeo("r6/music/friend_card_waku_00", ax+9, ay+10, 172, 290, 1)
	// 原版好友卡顶部小徽章位 → 每次进入选曲随机角色头像（characard_s_000..085）。
	p.drawSelectAvatar(ax+82, ay+11, 26)
	// 木牌标题（原版玩家名位置）
	p.textShadowBox("歌曲目录", ax+14, ay+38, 162, 24, 15.5, selWhite, 1)

	if s.root == "" {
		p.textBox("尚未选择目录", ax+12, ay+88, 166, 22, 14, selInk, 600, 1, 1)
		p.textBox("支持 .rb / .rbproj / .ply", ax+6, ay+116, 178, 18, 10.5, selInkSoft, 400, 1, 1)
		p.textBox("点击下方按钮", ax+12, ay+150, 166, 18, 12, selInkSoft, 400, 1, 1)
		p.textBox("选择歌曲所在文件夹", ax+12, ay+170, 166, 18, 12, selInkSoft, 400, 1, 1)
	} else {
		base := filepath.Base(s.root)
		lines := p.wrapLines(base, 14.5, 152, 2)
		y := float32(ay + 84)
		for _, ln := range lines {
			p.textBox(ln, ax+14, y, 162, 21, 14.5, selInk, 600, 1, 1)
			y += 21
		}
		count := ""
		switch {
		case s.scanning && s.total > 0:
			count = fmt.Sprintf("扫描中 %d / %d", s.scanned, s.total)
		case s.scanning:
			count = "正在检索文件…"
		case s.status != "" && len(s.songs) == 0:
			count = "未找到可用谱面"
		default:
			count = fmt.Sprintf("可用曲目 %d 首", len(s.songs))
		}
		p.textBox(count, ax+10, ay+132, 170, 22, 14, selInk, 700, 1, 1)
		if s.failed > 0 && !s.scanning {
			p.textBox(fmt.Sprintf("已跳过 %d 个无法解析文件", s.failed), ax+8, ay+155, 174, 16, 10, selInkSoft, 400, 1, 1)
		}
		// 目录路径（3 行小字）
		pl := p.wrapLines(s.root, 9.5, 152, 3)
		py := float32(ay + 182)
		for _, ln := range pl {
			p.textBox(ln, ax+14, py, 162, 15, 9.5, selInkSoft, 400, 1, 1)
			py += 15
		}
	}

	// 「选择歌曲目录…」按钮（原版卡底 TOTAL SKILL 条位置，尺寸放大到可点击）
	br := selectFolderBtnRect
	if p.s.hoverFolder {
		p.roundRect(br.X-2, br.Y-2, br.W+4, br.H+4, 10, rgba(255, 226, 150, 0.35))
	}
	p.blitRaw("r6/music/main_decide_bt_base", br.X, br.Y, br.W, br.H, 1)
	p.textShadowBox("选择歌曲目录…", br.X, br.Y, br.W, br.H, 13, render.Hex(0xfff4ff), 1)
}

// ── 状态条（原好友切换条） ──────────────────────────────────────────────────

func (p *selectPaint) drawStatusStrip() {
	s := p.s
	p.blitGeo("r6/music/friend_switch_base_clean", 401, 358, 380, 42, 1)
	p.textShadowBox("本地曲库", 401+14, 358+5, 86, 32, 13, selWhite, 1)
	txt := "未选择目录"
	if s.root != "" {
		if s.scanning && s.total > 0 {
			txt = fmt.Sprintf("扫描中 %d / %d", s.scanned, s.total)
		} else if s.scanning {
			txt = "扫描中…"
		} else {
			txt = fmt.Sprintf("共 %d 首", len(s.songs))
		}
	}
	p.textShadowBox(txt, 401+100, 358+4, 190, 32, 18, selWhite, 1)

	// 刷新按钮
	p.blitGeo("r6/music/friend_switch_bt_sdw", 401+294, 358+6, 60, 34, 1)
	alpha := float32(1)
	if s.root == "" {
		alpha = 0.45
	}
	p.blitGeo("r6/music/friend_switch_bt", 401+296, 358+8, 52, 26, alpha)
	if s.hoverRefresh && s.root != "" {
		p.roundRect(401+296, 358+8, 52, 26, 13, rgba(255, 255, 255, 0.22))
	}
	p.textShadowBox("刷新", 401+296, 358+8, 52, 26, 11, selWhite, 1)
}

// ── 页签：全部曲目 / 仅当前目录 ─────────────────────────────────────────────

func (p *selectPaint) drawTabs() {
	s := p.s
	p.blitGeo("r6/music/music_memory_base_event", 0, 361, 342, 36, 1)
	if s.recursive {
		p.blitGeo("r6/music/music_memory_base", 0, 361, 190, 36, 1)
	}
	// 左：全部曲目（递归子目录）
	a0 := float32(1)
	if !s.recursive {
		a0 = 0.72
	}
	p.blitGeo("r6/music/music_memory_bt_clean", 25, 365, 140, 28, a0)
	if s.hoverTab == 0 {
		p.roundRect(25, 365, 140, 28, 14, rgba(255, 255, 255, 0.18))
	}
	p.textBox("全部曲目（含子目录）", 25, 365, 140, 28, 12, render.Hex(0x4a2408), 700, 1, 1)
	// 右：仅当前目录
	a1 := float32(1)
	if s.recursive {
		a1 = 0.78
	}
	p.blitGeo("r6/music/music_memory_bt_event_clean", 196, 365, 140, 28, a1)
	if s.hoverTab == 1 {
		p.roundRect(196, 365, 140, 28, 14, rgba(255, 255, 255, 0.18))
	}
	p.textShadowBox("仅当前目录", 196, 365, 140, 28, 13, selWhite, 1)
}

// ── 选中曲主面板 ──────────────────────────────────────────────────────────

func (p *selectPaint) coverTexture(so *selectSong) string {
	if so == nil || len(so.Cover) == 0 {
		return ""
	}
	if so.CoverTex != "" {
		if so.CoverTex == "-" {
			return ""
		}
		return so.CoverTex
	}
	name := "selcov:" + so.Path
	if !p.c.r.HasImage(name) {
		if err := p.c.r.AddImage(name, so.Cover); err != nil {
			so.CoverTex = "-"
			return ""
		}
	}
	so.CoverTex = name
	return name
}

func (p *selectPaint) drawCoverImage(so *selectSong, x, y, w, h float32) {
	if so != nil {
		if tex := p.coverTexture(so); tex != "" {
			p.blitRaw(tex, x, y, w, h, 1)
			return
		}
	}
	// 无封面（.ply / 缺省）：用 6 代/在线模式官方缺省曲绘 mj_none（主面板 212）/ mjs_none（卡片 120）。
	ph := "r6/music/mjs_none"
	if w >= 180 {
		ph = "r6/music/mj_none"
	}
	p.blitRaw(ph, x, y, w, h, 1)
}

func (p *selectPaint) drawMainPanel() {
	ox, oy := float32(8), float32(395)
	so := p.s.activeSong()
	if so == nil {
		p.blitGeo("r6/music/main_base", ox, oy, 752, 270, 1)
		p.blitGeo("r6/music/main_kazari_ball_b", ox+14, oy+12, 16, 16, 1)
		p.blitGeo("r6/music/main_kazari_ball_b", ox+724, oy+243, 16, 16, 1)
		p.blitGeo("r6/music/main_mj_base_b", ox+36, oy+26, 218, 218, 1)
		p.drawCoverImage(nil, 47, 424, 212, 212)
		p.textBox("尚未选择歌曲目录", 277, 438, 214, 26, 16, selInk, 700, 0, 1)
		p.textBox("支持 .rb / .rbproj / .ply", 277, 474, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.textBox("点击左上角「歌曲目录」卡", 277, 500, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.textBox("选择歌曲所在文件夹后即可选曲", 277, 522, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.blitRaw("r6/music/main_decide_bt_base", 504, 557, 240, 90, 0.4)
		p.textBox("游玩此乐曲", 504+29, 557+25, 182, 40, 22, rgba(255, 255, 255, 0.7), 700, 1, 1)
		return
	}
	dif := so.curDiff
	p.blitGeo("r6/music/main_base", ox, oy, 752, 270, 1)
	p.blitGeo("r6/music/main_kazari_ball_b", ox+14, oy+12, 16, 16, 1)
	p.blitGeo("r6/music/main_kazari_ball_b", ox+724, oy+243, 16, 16, 1)

	// 封面 212×212 @ (47,424)，外框 218×218 @ (44,421)
	p.drawCoverImage(so, 47, 424, 212, 212)
	p.blitGeo("r6/music/main_mj_base_b", ox+36, oy+26, 218, 218, 1)
	if p.s.hoverCover && !p.s.coverOpen {
		p.roundRect(47, 424, 212, 212, 4, rgba(255, 255, 255, 0.10))
		p.roundBorder(44, 421, 218, 218, 8, 2, rgba(0, 0, 0, 0), rgba(255, 226, 140, 0.85))
	}

	// 曲名 / 艺术家
	title := p.shrinkText(so.Title, 15, 208, 600)
	artist := p.shrinkText(so.Artist, 13, 208, 400)
	p.textBox(title, ox+269, oy+69, 212, 22, 15, selInk, 600, 0, 1)
	p.textBox(artist, ox+269, oy+117, 212, 22, 13, selInkSoft, 400, 0, 1)

	// BPM 数字 bpm_as_00..09（18×22，步进 11）+ 波浪 bpm_as_10
	if so.Bpm > 0 {
		digits := fmt.Sprintf("%d", so.Bpm)
		if len(digits) > 3 {
			digits = digits[:3]
		}
		for i := 0; i < len(digits); i++ {
			p.blitGeo("r6/music/bpm_as_0"+string(digits[i]), ox+318+11*float32(i), oy+25, 18, 22, 1)
		}
		p.blitGeo("r6/music/bpm_as_10", ox+315+11*float32(len(digits))+6, oy+30, 22, 12, 1)
	}

	// DIFFICULTY 标题（随当前难度切换 b / m / h / wh）
	p.blitGeo("r6/music/main_dif_"+selectDiffKeys[dif], ox+271, oy+166, 92, 16, 1)

	// 四档难度徽章 52×52 @ (274+54*i, 581)
	for i := 0; i < 4; i++ {
		key := selectDiffKeys[i]
		r := selectBadgeRect(i)
		bx, by := r.X, float32(581)
		if !so.Has[i] {
			p.blitGeo("r6/music/main_dif_base_"+key, bx, by, 52, 52, 0.34)
			continue
		}
		p.blitGeo("r6/music/main_dif_base_"+key, bx, by, 52, 52, 1)
		if i == dif {
			p.blitGeo("r6/music/main_dif_select", bx-13, by-5, 78, 62, 1)
		}
		p.blitGeo("r6/music/main_dif_title_"+key, bx+1, by-3, 50, 24, 1)
		lvTxt := so.LevelText(i)
		if lvTxt != "" && lvTxt != "?" && so.Known[i] {
			lv := int(so.Levels[i] + 0.5)
			if lv < 1 {
				lv = 1
			}
			if lv > 15 {
				lv = 15
			}
			p.blitGeo(fmt.Sprintf("r6/music/main_difas_%s_%02d", key, lv-1), bx+8, by+12, 36, 32, 1)
		} else {
			p.textBox("?", bx+8, by+12, 36, 32, 19, selInk, 700, 1, 1)
		}
		if p.s.hoverBadge == i && i != dif {
			p.roundRect(bx, by, 52, 52, 6, rgba(255, 255, 255, 0.18))
		}
	}

	// 原「切换到技能率显示」位置 → 改为操作提示（底板仍用原版 _clean 贴图）
	p.blitGeo("r6/music/main_change_bt_00_clean", ox+376, oy+161, 106, 24, 1)
	p.textShadowBox("点击封面展开操作", ox+376, oy+161, 106, 24, 10, selWhite, 1)

	// 「游玩此乐曲」决定按钮 240×90 @ (504,557)
	dr := selectDecideRect
	p.blitGeo("r6/music/main_decide_bt_base_sdw", dr.X+4, dr.Y+5, 232, 82, 1)
	p.blitGeo("r6/music/main_decide_bt_base", dr.X, dr.Y, 240, 90, 1)
	if p.s.hoverDecide {
		p.roundRect(dr.X+10, dr.Y+10, dr.W-20, dr.H-20, 24, rgba(255, 255, 255, 0.10))
	}
	p.textBox("游玩此乐曲", dr.X+29+1, dr.Y+25+2, 182, 40, 23, rgba(60, 8, 90, 0.75), 700, 1, 1)
	p.textBox("游玩此乐曲", dr.X+29, dr.Y+25, 182, 40, 23, render.Hex(0x3d0c5c), 700, 1, 1)
}

// ── 排序条 ────────────────────────────────────────────────────────────────

func (p *selectPaint) drawSortBar() {
	s := p.s
	p.blitGeo("r6/music/sort_base", 0, 665, 768, 52, 1)

	// 排序按钮 92×32 @ (6,675)
	def := selectSortModes[s.sortMode%len(selectSortModes)]
	if s.hoverSort || s.sortOpen {
		p.roundRect(4, 673, 96, 36, 6, rgba(255, 255, 255, 0.14))
	}
	p.blitRaw("r6/music/"+def.tex, 6, 675, 92, 32, 1)
	p.textShadowBox("排序", 6, 675.5, 92, 12, 8.5, selWhite, 1)
	p.textShadowBox(p.shrinkText(def.label, 15, 86, 700), 6, 685, 92, 20, 15, selWhite, 1)

	// 筛选按钮 76×32 @ (127,676)
	idx := s.filter + 1
	if idx < 0 || idx >= len(selectFilterLabels) {
		idx = 0
	}
	if s.hoverFilter || s.genreOpen {
		p.roundRect(123, 673, 84, 38, 6, rgba(255, 255, 255, 0.14))
	}
	p.blitRaw("r6/music/shibori_bt_genre_"+selectFilterTexKeys[idx]+"_clean", 127, 676, 76, 32, 1)
	p.textShadowBox("筛选", 127, 676.5, 76, 12, 8.5, selWhite, 1)
	p.textShadowBox(selectFilterLabels[idx], 127, 686, 76, 20, 14.5, selGold, 1)

	// 15 个等级跳转键
	curLv := 0
	if so := s.activeSong(); so != nil {
		curLv = so.EffLevel()
	}
	for i := 0; i < 15; i++ {
		r := selectLevelJumpRect(i)
		p.blitGeo(fmt.Sprintf("r6/music/jump_bt_level_%02d", i), r.X, r.Y, r.W, r.H, 1)
		if curLv == i+1 {
			p.roundBorder(r.X, r.Y, r.W, r.H, 7, 2, rgba(255, 210, 63, 0.34), rgba(255, 226, 120, 0.95))
		}
		if s.hoverLevel == i {
			p.roundRect(r.X, r.Y, r.W, r.H, 6, rgba(255, 255, 255, 0.25))
		}
	}
}

// ── 顶部随机头像 / 原版排序与筛选弹层 ──────────────────────────────────────

// drawSelectAvatar 在目录卡顶部原徽章位绘制一张随机官方角色卡（裁出脸部）。
func (p *selectPaint) drawSelectAvatar(x, y, size float32) {
	idx := demoAvatarCardNorm(p.s.avatar)
	asset := demoAvatarCardAsset(idx)
	if !p.c.r.HasImage(asset) {
		return
	}
	// 底衬 + 金边
	p.roundRect(x-2, y-2, size+4, size+4, 8, render.Hex(0x3a2410))
	l, t := p.px(x, y)
	clip := rect(l, t, size*p.u, size*p.u)
	p.c.r.PushClip(clip)
	// 角色卡 162×232，脸部约在源坐标 (21,0)-(141,120)：缩放到目标方框并裁切。
	scale := size / 120.0
	p.blitRaw(asset, x-21*scale, y-0*scale, demoRFAvatarCardW*scale, demoRFAvatarCardH*scale, 1)
	p.c.r.PopClip()
	p.roundBorder(x-2, y-2, size+4, size+4, 8, 1.6, rgba(0, 0, 0, 0), rgba(255, 226, 150, 0.92))
}

// drawSortPopup 复刻原版排序弹层 sort_select_base（8 行）。
func (p *selectPaint) drawSortPopup() {
	s := p.s
	if !s.sortOpen {
		return
	}
	p.blitGeo("r6/music/sort_select_base", selectSortPopupRect.X, selectSortPopupRect.Y, selectSortPopupRect.W, selectSortPopupRect.H, 1)
	for i, def := range selectSortModes {
		r := selectSortRowRect(i)
		if i == s.sortMode {
			p.roundBorder(r.X+2, r.Y+2, r.W-4, r.H-4, 8, 2, rgba(255, 210, 63, 0.30), rgba(255, 226, 120, 0.95))
		}
		if i == s.hoverSortOpt && i != s.sortMode {
			p.roundRect(r.X+2, r.Y+2, r.W-4, r.H-4, 8, rgba(255, 255, 255, 0.22))
		}
		p.blitRaw("r6/music/"+def.tex, r.X+4, r.Y+8, r.W-8, r.H-16, 1)
		p.textBox("排序", r.X+2, r.Y+5, r.W-4, 12, 8.5, selWhite, 700, 1, 1)
		p.textBox(p.shrinkText(def.label, 13.5, r.W-8, 700), r.X+2, r.Y+17, r.W-4, 22, 13.5, selWhite, 700, 1, 1)
	}
}

// drawGenrePopup 复刻原版筛选弹层 genre_select_base_clean（5 项：全部 / 4 难度）。
func (p *selectPaint) drawGenrePopup() {
	s := p.s
	if !s.genreOpen {
		return
	}
	p.blitGeo("r6/music/genre_select_base_clean", selectGenrePopupRect.X, selectGenrePopupRect.Y, selectGenrePopupRect.W, selectGenrePopupRect.H, 1)
	p.textShadowBox("筛选难度", 40, 550, 300, 30, 18, selWhite, 0)
	curIdx := s.filter + 1
	if curIdx < 0 || curIdx >= len(selectFilterLabels) {
		curIdx = 0
	}
	for i, label := range selectFilterLabels {
		r := selectGenreBtnRect(i)
		if i == curIdx {
			p.roundBorder(r.X-3, r.Y-3, r.W+6, r.H+6, 12, 2, rgba(255, 210, 63, 0.25), rgba(255, 226, 120, 0.95))
		}
		if i == s.hoverFilterOpt && i != curIdx {
			p.roundRect(r.X-2, r.Y-2, r.W+4, r.H+4, 12, rgba(255, 255, 255, 0.22))
		}
		p.blitRaw("r6/music/genre_select_bt_sdw", r.X+3, r.Y+5, r.W-2, r.H-2, 0.85)
		p.blitRaw("r6/music/genre_select_bt_"+selectFilterTexKeys[i]+"_clean", r.X, r.Y, r.W, r.H, 1)
		p.textShadowBox(label, r.X, r.Y, r.W, r.H, 17, selWhite, 1)
	}
}

// ── 信息条 / 位置条 ────────────────────────────────────────────────────────

func (p *selectPaint) infoText() string {
	s := p.s
	if len(s.songs) == 0 {
		if s.root == "" {
			return "请点击上方「歌曲目录」卡选择歌曲所在文件夹，支持 .rb / .rbproj / .ply。"
		}
		if s.scanning {
			return "正在扫描歌曲目录，请稍候…"
		}
		return "该目录下没有可用谱面，可点击「选择歌曲目录…」重新选择。"
	}
	if s.coverOpen {
		return "请选择「开始游戏」进入演奏，或选择「编辑谱面」在编辑器中打开。"
	}
	return "点击封面展开操作，或直接点击「游玩此乐曲」开始游戏，左右拖动/滚轮切换曲目。"
}

func (p *selectPaint) drawInfoBar() {
	p.blitGeo("r6/music/info_base", 15, 716, 738, 48, 1)
	txt := p.shrinkText(p.infoText(), 15, 690, 700)
	p.textShadowBox(txt, 22, 724, 724, 32, 15, selWhite, 1)
}

func (p *selectPaint) drawPositionBar() {
	s := p.s
	p.blitGeo("r6/music/position_base", 7, 761, 754, 26, 1)
	frac := float32(0)
	if ms := s.maxScroll(); ms > 0 {
		frac = s.scrollX / ms
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
	}
	x := 22 + frac*(768-34-22)
	p.blitGeo("r6/music/position_point", x, 763, 20, 22, 1)
}

// ── 卡片网格 ──────────────────────────────────────────────────────────────

func (p *selectPaint) drawCardGrid() {
	s := p.s
	if len(s.order) == 0 {
		if s.scanning {
			p.textShadowBox("正在扫描歌曲目录…", 40, 900, 688, 30, 18, selWhite, 1)
		} else if s.root != "" {
			p.textShadowBox("没有符合条件的曲目", 40, 900, 688, 30, 18, rgba(255, 255, 255, 0.75), 1)
		}
		return
	}
	for slot, idx := range s.order {
		if idx < 0 || idx >= len(s.songs) {
			continue
		}
		so := &s.songs[idx]
		r := selectCardSlotRect(slot, s.scrollX)
		if r.X > selectLogicalW+20 || r.X+r.W < -40 {
			continue
		}
		x, y := r.X, r.Y
		dif := so.curDiff
		key := selectDiffKeys[dif]

		p.blitGeo("r6/music/card_base_sdw", x-2, y-1, 330, 160, 1)
		p.blitGeo("r6/music/card_base_"+key, x, y, selectCardW, selectCardH, 1)

		// 封面 120×120 @ 槽内 (20,19)
		p.drawCoverImage(so, x+20, y+19, 120, 120)
		// 曲名 / 艺术家
		t := p.shrinkText(so.Title, 14, 144, 600)
		a := p.shrinkText(so.Artist, 11, 144, 400)
		p.textBox(t, x+146, y+25, 144, 20, 14, selInk, 600, 0, 1)
		p.textBox(a, x+146, y+56, 144, 20, 11, selInkSoft, 400, 0, 1)

		// 难度徽章 52×52 @ 槽内 (239,87)
		dx, dy := x+239, y+87
		p.blitGeo("r6/music/card_dif_base_"+key, dx, dy, 52, 52, 1)
		lvTxt := so.LevelText(dif)
		if lvTxt != "" && lvTxt != "?" && so.Known[dif] {
			lv := int(so.Levels[dif] + 0.5)
			if lv < 1 {
				lv = 1
			}
			if lv > 15 {
				lv = 15
			}
			p.blitGeo(fmt.Sprintf("r6/music/main_difas_%s_%02d", key, lv-1), dx+8, dy+11, 36, 32, 1)
		} else {
			p.textBox("?", dx+8, dy+11, 36, 32, 19, selInk, 700, 1, 1)
		}

		if slot != s.sel && s.hoverCard == slot {
			p.roundRect(x, y, selectCardW, selectCardH, 8, rgba(255, 255, 255, 0.08))
		}
		if slot == s.sel {
			p.blitGeo("r6/music/card_select", x+3, y-3, 320, 162, 1)
			p.blitGeo("r6/music/card_base_light", x-1, y-1, 328, 158, 1)
		}
	}
}

// ── 点击封面展开的操作菜单（开始游戏 / 编辑谱面） ───────────────────────────

func selectScaleRect(r selectRect, cx, cy, sc float32) selectRect {
	return selectRect{
		X: cx + (r.X-cx)*sc,
		Y: cy + (r.Y-cy)*sc,
		W: r.W * sc,
		H: r.H * sc,
	}
}

func (p *selectPaint) drawCoverMenu() {
	s := p.s
	if s.coverAnim <= 0 {
		return
	}
	so := s.activeSong()
	if so == nil {
		return
	}
	alpha := s.coverAnim
	t := s.coverAnimEase()

	// 封面内暗幕 + 金色描边（叠在封面上，不移位任何原版元素）
	p.roundRect(47, 424, 212, 212, 6, render.Color{R: 0.07, G: 0.03, B: 0.14, A: 0.88 * alpha})
	p.roundBorder(44, 421, 218, 218, 9, 2.2, rgba(0, 0, 0, 0), rgba(255, 222, 130, 0.92*alpha))

	title := p.shrinkText(so.Title, 11, 184, 600)
	p.textShadowBox(title, 61, 428, 184, 20, 11, render.Color{R: 1, G: 1, B: 1, A: alpha}, 1)

	// 中心 (153, 528) 缩放展开
	const cx, cy = float32(153), float32(528)
	sc := 0.86 + 0.14*t
	withA := func(col render.Color) render.Color {
		col.A *= alpha
		return col
	}

	// 开始游戏
	sr := selectScaleRect(selectCoverStartRect, cx, cy, sc)
	if s.hoverStart {
		p.roundRect(sr.X-3, sr.Y-3, sr.W+6, sr.H+6, 16, withA(rgba(255, 226, 140, 0.45)))
	}
	p.blitRaw("r6/music/main_decide_bt_base", sr.X, sr.Y, sr.W, sr.H, alpha)
	p.textShadowBox("开始游戏", sr.X, sr.Y, sr.W, sr.H, 19, withA(render.Hex(0xfff4ff)), 1)

	// 编辑谱面
	er := selectScaleRect(selectCoverEditRect, cx, cy, sc)
	if s.hoverEdit {
		p.roundRect(er.X-3, er.Y-3, er.W+6, er.H+6, 16, withA(rgba(255, 255, 255, 0.28)))
	}
	// 木纹底板拉伸成同尺寸按钮 + 金色描边
	p.roundRect(er.X, er.Y, er.W, er.H, 25, withA(rgba(0, 0, 0, 0.35)))
	p.blitRaw("r6/music/music_memory_base", er.X, er.Y, er.W, er.H, alpha)
	p.roundBorder(er.X, er.Y, er.W, er.H, 24, 2, rgba(0, 0, 0, 0), withA(rgba(255, 224, 150, 0.85)))
	p.textShadowBox("编辑谱面", er.X, er.Y, er.W, er.H, 19, withA(selWhite), 1)

	p.textBox("点击封面收起", 59, 603, 188, 18, 9.5, rgba(255, 255, 255, 0.72*alpha), 400, 1, 1)
}

// ── 底部提示与状态 ─────────────────────────────────────────────────────────

func (p *selectPaint) drawBottomHints() {
	s := p.s
	hint := "Esc 返回编辑器   ·   ←/→ 切换曲目列   ·   ↑/↓ 选择曲目   ·   空格 展开封面   ·   Enter 开始游戏   ·   E 编辑谱面"
	p.textBox(hint, 10, 1274, 748, 24, 11, rgba(255, 255, 255, 0.62), 400, 1, 1)
	msg := ""
	col := render.Hex(0xffd27a)
	switch {
	case s.status != "":
		msg = s.status
		col = render.Hex(0xffb36b)
	case s.scanning && s.total > 0:
		msg = fmt.Sprintf("正在扫描歌曲目录… %d / %d", s.scanned, s.total)
	case s.scanning:
		msg = "正在扫描歌曲目录…"
	}
	if msg != "" {
		p.textBox(msg, 10, 1304, 748, 24, 13, col, 600, 1, 1)
	}
}

// ── 编辑器右下角「选曲」悬浮按钮（位于「游戏演示」按钮正上方，同尺寸） ──────

const (
	selectBtnW   float32 = 126
	selectBtnH   float32 = 42
	selectBtnGap float32 = 12
)

func (a *App) selectButtonRect(c *canvas) uiRect {
	d := a.demoButtonRect(c)
	return uiRect{L: d.L, T: d.T - selectBtnH - selectBtnGap, R: d.R, B: d.T - selectBtnGap}
}

func (a *App) selectButtonHit(x, y float32) bool {
	if a.r == nil {
		return false
	}
	return a.selectButtonRect(newCanvas(a, a.r)).contains(x, y)
}

// drawSelectButton 绘制编辑器右下角「选曲」悬浮按钮：6 代决定按钮同款的靛蓝→紫→粉渐变胶囊。
func (a *App) drawSelectButton(c *canvas) {
	r := a.selectButtonRect(c)
	x, y, w, h := r.L, r.T, r.w(), r.h()
	const rad float32 = 21
	for i := 3; i >= 1; i-- {
		e := float32(i) * 2.5
		dy := float32(i) * 2
		c.r.FillRoundedRect(render.Rect{L: x - e, T: y + dy, R: x + w + e, B: y + h + dy + e*0.5}, rad+e, rad+e,
			render.Color{R: 0, G: 0, B: 0, A: 0.09})
	}
	stops := []render.Stop{
		{Pos: 0, Color: render.Hex(0x3b2fb8)},
		{Pos: 0.5, Color: render.Hex(0x7a3be0)},
		{Pos: 1, Color: render.Hex(0xc94fe8)},
	}
	if a.selectBtnHov {
		stops = []render.Stop{
			{Pos: 0, Color: render.Hex(0x5247d6)},
			{Pos: 0.5, Color: render.Hex(0x9858f0)},
			{Pos: 1, Color: render.Hex(0xe26df5)},
		}
	}
	c.angleGrad(x, y, w, h, rad, 115, stops...)
	c.r.FillRoundedRing(c.snapRect(x, y, w, h), rad, rad, c.bw, rgba(255, 235, 255, 0.55))
	st := c.textStyle(13.5, 700, render.Hex(0xfff8ff))
	st.Align = 1
	st.VAlign = 1
	c.text("选曲", render.Rect{L: x, T: y, R: x + w, B: y + h}, st)
}
