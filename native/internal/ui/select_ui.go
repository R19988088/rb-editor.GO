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

	// v3.66：过渡动画用——整组透明度与逻辑偏移（px 时叠加，动画结束恢复 1/0）。
	alpha float32
	ox    float32
	oy    float32

	// v3.72：当前绘制文本使用的字体族（空 = 文渊宋体；底栏/提示等切到 fontRound 江城圆体）。
	font string
}

func (p *selectPaint) curFont() string {
	if p.font != "" {
		return p.font
	}
	return fontSerif
}

// useFont 临时切换后续文字字体族，返回恢复函数（配合 defer 使用）。
func (p *selectPaint) useFont(fam string) func() {
	old := p.font
	p.font = fam
	return func() { p.font = old }
}

func (p *selectPaint) effAlpha(a float32) float32 {
	if p.alpha <= 0 {
		return 0
	}
	a *= p.alpha
	if a > 1 {
		return 1
	}
	return a
}

func (p *selectPaint) px(x, y float32) (float32, float32) {
	return p.box.L + (x+p.ox)*p.u, p.box.T + (y+p.oy)*p.u
}

func (p *selectPaint) fillRect(x, y, w, h float32, col render.Color) {
	if col.A = p.effAlpha(col.A); col.A <= 0 {
		return
	}
	l, t := p.px(x, y)
	p.c.r.FillRect(rect(l, t, w*p.u, h*p.u), col)
}

func (p *selectPaint) roundRect(x, y, w, h, rad float32, col render.Color) {
	if col.A = p.effAlpha(col.A); col.A <= 0 {
		return
	}
	l, t := p.px(x, y)
	p.c.r.FillRoundedRect(rect(l, t, w*p.u, h*p.u), rad*p.u, rad*p.u, col)
}

func (p *selectPaint) roundBorder(x, y, w, h, rad, bw float32, fill, border render.Color) {
	fill.A = p.effAlpha(fill.A)
	border.A = p.effAlpha(border.A)
	if fill.A <= 0 && border.A <= 0 {
		return
	}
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
	alpha = p.effAlpha(alpha)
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
	alpha = p.effAlpha(alpha)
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
	if col.A = p.effAlpha(col.A); col.A <= 0 {
		return
	}
	l, t := p.px(x, y)
	st := p.c.textStyle(size*p.u, weight, col)
	st.Family = p.curFont()
	st.Align = align
	st.VAlign = valign
	p.c.text(s, rect(l, t, w*p.u, h*p.u), st)
}

func (p *selectPaint) textW(s string, size float32, weight int) float32 {
	st := p.c.textStyle(size*p.u, weight, selWhite)
	st.Family = p.curFont()
	return p.c.measure(s, st) / p.u
}

func (p *selectPaint) textShadowBox(s string, x, y, w, h, size float32, col render.Color, align int) {
	if s == "" {
		return
	}
	p.textBox(s, x+1.2, y+1.6, w, h, size, rgba(0, 0, 0, col.A*0.68), 700, align, 1)
	p.textBox(s, x, y, w, h, size, col, 700, align, 1)
}

// textOutlinedBox 用 8 向细描边 + 阴影绘制自定义字体文字（原版木纹顶栏/彩色底的标题字）。
func (p *selectPaint) textOutlinedBox(s string, x, y, w, h, size float32, col, outline render.Color, weight, align int) {
	if s == "" {
		return
	}
	p.textBox(s, x+1.4, y+2.0, w, h, size, rgba(0, 0, 0, 0.45*col.A), weight, align, 1)
	offs := [8][2]float32{{-1.6, 0}, {1.6, 0}, {0, -1.6}, {0, 1.6}, {-1.2, -1.2}, {1.2, -1.2}, {-1.2, 1.2}, {1.2, 1.2}}
	for _, o := range offs {
		p.textBox(s, x+o[0], y+o[1], w, h, size, outline, weight, align, 1)
	}
	p.textBox(s, x, y, w, h, size, col, weight, align, 1)
}

// ── v3.72 原版公共菜单框：顶栏（MUSIC SELECT / ROUND 1ST / TIME）与底栏（按钮 + 提示） ──

func (p *selectPaint) drawTopBar() {
	p.font = fontSerif
	// menu_up_base 770×158 @(-1,0)：木纹横幅 + 米色铭牌 + 右上紫色圆盘（树莓色星屑球）。
	p.blitRaw("r6/menu/menu_up_base", -1, 0, 770, 158, 1)
	if p.c.r.HasImage("r6/menu/timer_base_eff") {
		p.blitRaw("r6/menu/timer_base_eff", vsTimerBaseX-6, vsTimerBaseY-6, 118, 118, 1)
	}
	p.blitRaw("r6/menu/timer_base", vsTimerBaseX, vsTimerBaseY, 106, 106, 1)
	if p.c.r.HasImage("rfui/gmvs_time_eff_00") {
		p.c.r.SetAdditive(true)
		p.blitRaw("rfui/gmvs_time_eff_00", vsTimerBaseX+5, vsTimerBaseY+5, 96, 96, 0.8)
		p.c.r.SetAdditive(false)
	}
	// 选曲页与原版一致固定显示 TIME 40（倒计时逻辑只在 GMVS 15 秒限时中使用）。
	p.blitRaw("r6/menu/timer_as_04", vsTimerDigit0X, vsTimerDigitY, 44, 58, 1)
	p.blitRaw("r6/menu/timer_as_00", vsTimerDigit1X, vsTimerDigitY, 44, 58, 1)
	p.textOutlinedBox("TIME", vsTimerBaseX, 5, 106, 20, 14, selWhite, render.Hex(0x3a1660), 700, 1)

	// 左侧木纹上的原版标题 MUSIC SELECT（文渊宋体加粗 + 深棕描边/奶油填充）。
	p.textOutlinedBox("MUSIC SELECT", 30, 8, 390, 62, 39, render.Hex(0xfff2cf), render.Hex(0x3a1e0c), 700, 0)
	// 中间米色铭牌显示 ROUND 1ST（深紫字）。
	p.textBox("ROUND", 438, 14, 75, 22, 16, render.Hex(0x5b2b5e), 700, 0, 1)
	p.textOutlinedBox("1ST", 506, 4, 140, 50, 36, render.Hex(0x5b2b5e), render.Hex(0xfff2cf), 700, 0)
}

// drawBottomBar 绘制原版 menu_under_base 底栏：上方提示语，木纹内三枚圆体按钮 + 右侧曲库摘要。
func (p *selectPaint) drawBottomBar() {
	s := p.s
	oldFont := p.font
	p.font = fontRound
	defer func() { p.font = oldFont }()

	p.blitRaw("r6/menu/menu_under_base", -1, 1230, 770, 130, 1)
	// 提示语（放在底栏木纹下方留白带，不遮挡 5 行网格的最后一行；沿用原版居中细提示语风格）
	hint := p.shrinkText(p.infoText(), 13.5, 712, 600)
	p.textBox(hint, 28+1.2, 1327+1.6, 712, 20, 13.5, rgba(0, 0, 0, 0.76), 600, 0, 1)
	p.textBox(hint, 28, 1327, 712, 20, 13.5, render.Hex(0xfff4dc), 600, 0, 1)

	// 三枚胶囊按钮：选择歌曲目录 / 刷新曲库 / 子目录开关（均动态文字，不用烘焙日语按钮贴图）。
	p.bottomButton(selectFolderBtnRect, "选择歌曲目录", render.Hex(0xd87828), render.Hex(0xf2b45c), p.s.hoverFolder, false)
	p.bottomButton(selectRefreshRect, "刷新曲库", render.Hex(0x2f8a5a), render.Hex(0x66c58c), p.s.hoverRefresh, false)
	subLabel := "子目录：开"
	if !s.recursive {
		subLabel = "仅当前目录"
	}
	p.bottomButton(selectTab0Rect, subLabel, render.Hex(0x7b4ab5), render.Hex(0xb88ae0), p.s.hoverTab >= 0, s.recursive)

	// 右侧曲库摘要（两行圆体字）
	line1 := "本地曲库"
	if s.root == "" {
		line1 = "尚未选择歌曲目录"
	} else if s.scanning && s.total > 0 {
		line1 = fmt.Sprintf("扫描中 %d / %d", s.scanned, s.total)
	} else if s.scanning {
		line1 = "正在扫描歌曲目录…"
	} else {
		line1 = fmt.Sprintf("本地曲库 · 共 %d 首", len(s.songs))
	}
	p.textBox(line1, 440, 1272, 312, 24, 15.5, selWhite, 700, 0, 1)
	p.textBox(line1+".", 440+1.2, 1272+1.6, 312, 24, 15.5, rgba(0, 0, 0, 0.55), 700, 0, 1) // 阴影在下方会盖字，改为先影后字由下面补正
	// 上一行顺序反了：重绘一次主字覆盖阴影偏移，保证白字在最上层。
	p.textBox(line1, 440, 1272, 312, 24, 15.5, selWhite, 700, 0, 1)
	line2 := "支持 .rb / .rbproj / .ply"
	if s.root != "" {
		base := filepath.Base(s.root)
		if s.failed > 0 && !s.scanning {
			line2 = fmt.Sprintf("目录：%s · 已跳过 %d 个无法解析文件", base, s.failed)
		} else {
			line2 = "目录：" + base
		}
	}
	p.textBox(p.shrinkText(line2, 11, 310, 500), 440+1, 1298+1, 312, 18, 11, rgba(0, 0, 0, 0.7), 500, 0, 1)
	p.textBox(p.shrinkText(line2, 11, 310, 500), 440, 1298, 312, 18, 11, render.Hex(0xffe9bc), 500, 0, 1)
}

// bottomButton 绘制底栏圆角渐变胶囊按钮（hover 白光边；active 加金色选中边）。
func (p *selectPaint) bottomButton(r selectRect, label string, body, hi render.Color, hover, active bool) {
	x, y, w, h := r.X, r.Y, r.W, r.H
	rad := h / 2
	p.roundRect(x+1, y+3, w, h, rad, rgba(0, 0, 0, 0.42))
	p.roundRect(x-2, y-2, w+4, h+4, rad+2, rgba(255, 240, 196, 0.95))
	p.roundRect(x-1, y-1, w+2, h+2, rad+1, render.Hex(0x5b3417))
	// 竖向渐变：上亮下暗（用 3 层圆角叠出）
	p.roundRect(x, y, w, h, rad, body)
	p.roundRect(x+2, y+2, w-4, h*0.52, rad-2, hi)
	p.roundRect(x+4, y+3, w-8, h*0.24, rad-4, rgba(255, 255, 255, 0.26))
	if active {
		p.roundBorder(x-3, y-3, w+6, h+6, rad+3, 2, rgba(0, 0, 0, 0), rgba(255, 232, 145, 0.95))
	}
	if hover {
		p.roundBorder(x-2, y-2, w+4, h+4, rad+2, 2, rgba(0, 0, 0, 0), rgba(255, 255, 255, 0.85))
	}
	p.textShadowBox(p.shrinkText(label, 15, w-18, 700), x, y, w, h, 15, selWhite, 1)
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
	box, u := selectBoxFor(c)
	if u <= 0 {
		return
	}
	if s.vsOpen {
		a.drawSelectVS(c, box, u)
		return
	}
	// v3.66：背景渐变铺满整窗（不再留左右/上下黑边），选曲内容按裁掉上下空位后的可视区等比居中。
	c.linearGrad(0, 0, c.w, c.h, true,
		render.Stop{Pos: 0, Color: render.Hex(0x103f6d)},
		render.Stop{Pos: 0.55, Color: render.Hex(0x0a2a4d)},
		render.Stop{Pos: 1, Color: render.Hex(0x04101f)},
	)
	vis := selectVisibleRect(box, u)
	p := &selectPaint{a: a, c: c, box: box, u: u, s: s, alpha: 1}
	// 入场过渡：整页从下方 12px（逻辑）滑到原位（缓出），叠加 App 层全屏淡入。
	enter := selectEaseOutCubic(s.enterT)
	p.oy = (1 - enter) * 12
	c.r.PushClip(vis)
	// v3.72：背景改用原版 r6/bg/bg_00（蓝天草坡山湖景，GMVS 同款）；缺失时退回深蓝渐变。
	if !p.blitRaw("r6/bg/bg_00", 0, 0, selectLogicalW, selectLogicalH, 1) {
		p.fillRect(0, 0, selectLogicalW, selectLogicalH, render.Hex(0x0a2a4d))
	}

	// v3.72：去掉顶部三张信息卡（目录/玩家/对手），内容整体上移并补回原版顶底木纹框；
	// 曲目网格扩到 3 列 × 5 行。
	p.drawMainPanel()
	p.drawSortBar()
	p.drawInfoBar()
	p.drawPositionBar()
	p.drawCardGrid()
	p.drawTopBar()
	p.drawBottomBar()
	p.drawSortPopup()
	p.drawGenrePopup()
	p.drawGenrePicker()
	p.drawCoverMenu()
	if s.starting {
		p.fillRect(0, selectTrimTop, selectLogicalW, selectTrimBottom-selectTrimTop, rgba(0, 0, 0, 0.52))
		cy := float32((selectTrimTop + selectTrimBottom) / 2)
		p.roundRect(184, cy-38, 400, 76, 16, rgba(16, 10, 36, 0.86))
		p.roundBorder(184, cy-38, 400, 76, 16, 2, rgba(0, 0, 0, 0), rgba(255, 222, 130, 0.85))
		p.textShadowBox("正在载入乐曲…", 184, cy-38, 400, 76, 22, selWhite, 1)
	}

	c.r.SetAdditive(false)
	c.r.PopClip()
}

// ── 顶部左右信息卡（原版 4 人好友卡位：玩家 / 对手） ──────────────────────

// drawProfileCard 绘制一张 190×310 原版好友卡样式的信息卡：木牌名字、店铺、角色立绘、段位贴纸、等级与 TOTAL SKILL 条。
func (p *selectPaint) drawProfileCard(r selectRect, waku, role, name, shop string, avatar, level, skill, rank int, hover bool) {
	ax, ay := r.X, r.Y
	// 羊皮纸底 + 原版金/银边好友卡框
	p.fillRect(ax+9, ay+10, 172, 290, render.Hex(0xfaf0d8))
	p.blitGeo("r6/music/"+waku, ax+9, ay+10, 172, 290, 1)
	if hover {
		p.roundBorder(ax+6, ay+7, 178, 296, 12, 2.2, rgba(0, 0, 0, 0), rgba(255, 233, 160, 0.85))
	}
	// 顶部小徽章位：玩家/对手头像（characard_s_000..085）
	p.drawAvatarCard(avatar, ax+82, ay+11, 26)
	// 木牌名字（原版好友卡玩家名位置）
	p.textShadowBox(p.shrinkText(name, 14.5, 152, 700), ax+14, ay+38, 162, 24, 14.5, selWhite, 1)
	// 店铺
	p.textBox(p.shrinkText(shop, 11.5, 150, 600), ax+14, ay+68, 162, 18, 11.5, selInkSoft, 600, 1, 1)
	p.fillRect(ax+36, ay+89, 118, 1, rgba(125, 100, 64, 0.32))

	// 角色立绘（整张官方 characard 等比，84×120），深棕描金相框 + 段位贴纸
	pw := float32(84)
	ph := pw * demoRFAvatarCardH / demoRFAvatarCardW
	px, py := ax+53, ay+94
	p.roundRect(px-4, py-4, pw+8, ph+8, 8, render.Hex(0x2f1d0c))
	p.blitRaw(demoAvatarCardAsset(avatar), px, py, pw, ph, 1)
	p.roundBorder(px-4, py-4, pw+8, ph+8, 8, 2, rgba(0, 0, 0, 0), rgba(255, 220, 140, 0.92))
	rk := rank % 8
	if rk < 0 {
		rk += 8
	}
	p.blitGeo(fmt.Sprintf("r6/music/friend_card_rank_as_%02d", rk), px-12, py-9, 22, 24, 1)

	// 等级 + 身份
	p.textBox(fmt.Sprintf("Lv.%d · %s", level, role), ax+14, ay+218, 162, 20, 12.5, selInk, 700, 1, 1)

	// 原版 TOTAL SKILL 条（friend_card_as_bg 154×34）
	sb := selectSkillBarRect
	p.blitGeo("r6/music/friend_card_as_bg", ax+sb.X, ay+sb.Y, sb.W, sb.H, 1)
	p.textBox("TOTAL SKILL", ax+sb.X, ay+sb.Y+1, sb.W, 12, 7.5, rgba(255, 255, 255, 0.82), 600, 1, 1)
	p.textShadowBox(selectSkillText(skill), ax+sb.X, ay+sb.Y+12, sb.W, 19, 14.5, selWhite, 1)
}

// selectSkillText 千分位格式（如 3,286）。
func selectSkillText(v int) string {
	if v < 0 {
		v = 0
	}
	s := fmt.Sprintf("%d", v)
	if len(s) <= 3 {
		return s
	}
	var b []byte
	pre := len(s) % 3
	if pre > 0 {
		b = append(b, s[:pre]...)
		if len(s) > pre {
			b = append(b, ',')
		}
	}
	for i := pre; i < len(s); i += 3 {
		b = append(b, s[i:i+3]...)
		if i+3 < len(s) {
			b = append(b, ',')
		}
	}
	return string(b)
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
	ox, oy := float32(8), selectMainY
	so := p.s.activeSong()
	// v3.66：切换曲目/难度时主面板动态内容淡入 + 轻微上移（约 0.15s）；底板与四角装饰不参与动画。
	me := selectEaseOutCubic(p.s.mainAnim)
	oldA, oldOy := p.alpha, p.oy
	animOn := func() {
		p.alpha = oldA * (0.35 + 0.65*me)
		p.oy = oldOy + (1-me)*5
	}
	animOff := func() { p.alpha, p.oy = oldA, oldOy }
	if so == nil {
		p.blitGeo("r6/music/main_base", ox, oy, 752, 270, 1)
		p.blitGeo("r6/music/main_kazari_ball_b", ox+14, oy+12, 16, 16, 1)
		p.blitGeo("r6/music/main_kazari_ball_b", ox+724, oy+243, 16, 16, 1)
		animOn()
		p.blitGeo("r6/music/main_mj_base_b", selectCoverRect.X, selectCoverRect.Y, 218, 218, 1)
		p.drawCoverImage(nil, selectCoverImgRect.X, selectCoverImgRect.Y, 212, 212)
		p.textBox("尚未选择歌曲目录", 277, oy+43, 214, 26, 16, selInk, 700, 0, 1)
		// 未选曲空态是操作提示（不是曲目数据），统一黑体/圆体。
		restoreFont := p.useFont(fontRound)
		p.textBox("尚未选择歌曲目录", 277, oy+43, 214, 26, 16, selInk, 700, 0, 1)
		p.textBox("支持 .rb / .rbproj / .ply", 277, oy+79, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.textBox("点击左下角「选择歌曲目录」", 277, oy+105, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.textBox("选择歌曲所在文件夹后即可选曲", 277, oy+127, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.blitRaw("r6/music/main_decide_bt_base", selectDecideRect.X, selectDecideRect.Y, 240, 90, 0.4)
		p.textBox("游玩此乐曲", selectDecideRect.X+29, selectDecideRect.Y+25, 182, 40, 22, rgba(255, 255, 255, 0.7), 700, 1, 1)
		restoreFont()
		animOff()
		return
	}
	dif := so.curDiff
	p.blitGeo("r6/music/main_base", ox, oy, 752, 270, 1)
	p.blitGeo("r6/music/main_kazari_ball_b", ox+14, oy+12, 16, 16, 1)
	p.blitGeo("r6/music/main_kazari_ball_b", ox+724, oy+243, 16, 16, 1)
	animOn()
	defer animOff()

	// 封面 212×212 @ (47,424)，外框 218×218 @ (44,421)：先画原版金属外框，再把曲绘盖在框内，
	// 否则底板会把曲绘整个盖成缺省 mj_none（v3.67 修复）。
	p.blitGeo("r6/music/main_mj_base_b", selectCoverRect.X, selectCoverRect.Y, 218, 218, 1)
	p.drawCoverImage(so, selectCoverImgRect.X, selectCoverImgRect.Y, 212, 212)
	if p.s.hoverCover && !p.s.coverOpen {
		p.roundRect(selectCoverImgRect.X, selectCoverImgRect.Y, 212, 212, 4, rgba(255, 255, 255, 0.10))
		p.roundBorder(selectCoverRect.X, selectCoverRect.Y, 218, 218, 8, 2, rgba(0, 0, 0, 0), rgba(255, 226, 140, 0.85))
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
		bx, by := r.X, r.Y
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

	// 「游玩此乐曲」决定按钮 240×90 @ (504,557)
	dr := selectDecideRect
	p.blitGeo("r6/music/main_decide_bt_base_sdw", dr.X+4, dr.Y+5, 232, 82, 1)
	p.blitGeo("r6/music/main_decide_bt_base", dr.X, dr.Y, 240, 90, 1)
	if p.s.hoverDecide {
		p.roundRect(dr.X+10, dr.Y+10, dr.W-20, dr.H-20, 24, rgba(255, 255, 255, 0.10))
	}
	// 官方按钮字为白字 + 深紫描边、圆体/黑体字形（与 GMVS「开始游玩」一致）；曲名/艺术家信息才是宋体。
	restoreFont := p.useFont(fontRound)
	p.textOutlinedBox("游玩此乐曲", dr.X+29, dr.Y+24, 182, 42, 24, render.Hex(0xfff4ff), render.Hex(0x3d0c5c), 700, 1)
	restoreFont()
}

// ── 排序条 ────────────────────────────────────────────────────────────────

// drawSortBar 画原版底栏：左排序按钮（sort_base + sort_bt_title_*）、筛选按钮（当前条件）、
// 右侧按当前排序键切换的 jump_bt_* 跳转按钮组（等级 15 / 曲名 10 / 艺术家 10 / 流派 7 /
// 通关 5 / 评级 8 / 技能率 10）。
func (p *selectPaint) drawSortBar() {
	s := p.s
	// 底栏排序/筛选标签是圆体黑字（对齐原版烘焙的 gothic 标签），不是宋体。
	defer p.useFont(fontRound)()
	sy := selectSortY
	p.blitGeo("r6/music/sort_base", 0, sy, 768, 52, 1)

	// 排序按钮 92×32 @ (6,675)（整体随排序条上移到 selectSortY+10）
	def := selectSortModes[s.sortMode%len(selectSortModes)]
	if s.hoverSort || s.sortOpen {
		p.roundRect(4, sy+8, 96, 36, 6, rgba(255, 255, 255, 0.14))
	}
	p.blitRaw("r6/music/"+def.tex, 6, sy+10, 92, 32, 1)
	p.textShadowBox("排序", 6, sy+10.5, 92, 12, 8.5, selWhite, 1)
	p.textShadowBox(p.shrinkText(def.label, 15, 86, 700), 6, sy+20, 92, 20, 15, selWhite, 1)

	// 筛选按钮（原版底栏 shibori 条件按钮，未筛选用 genre_00_clean 底 + 「全部」）
	shiboriKey := "00"
	if s.filterActive == selectFilterKindGenre && s.filter >= 0 && s.filter < len(selectGenreTexKeys) {
		shiboriKey = selectGenreTexKeys[s.filter]
	}
	filterLabel := s.filterSummary()
	if s.hoverFilter || s.genreOpen {
		p.roundRect(123, sy+8, 84, 38, 6, rgba(255, 255, 255, 0.14))
	}
	p.blitRaw("r6/music/shibori_bt_genre_"+shiboriKey+"_clean", 127, sy+11, 76, 32, 1)
	p.textShadowBox("筛选", 127, sy+11.5, 76, 12, 8.5, selWhite, 1)
	p.textShadowBox(p.shrinkText(filterLabel, 14.5, 68, 700), 127, sy+21, 76, 20, 14.5, selGold, 1)

	// 右侧 jump_bt_*：随排序键切换素材与数量
	defJ := selectJumpDefs[s.sortMode%len(selectJumpDefs)]
	curGroup := -1
	if so := s.activeSong(); so != nil {
		curGroup = selectJumpGroup(s.sortMode, so)
	}
	for i := 0; i < defJ.count; i++ {
		r := selectJumpRect(s.sortMode, i)
		asset := fmt.Sprintf("r6/music/%s_%02d", defJ.prefix, i)
		p.blitGeo(asset, r.X, r.Y, r.W, r.H, 1)
		if curGroup == i {
			p.roundBorder(r.X, r.Y, r.W, r.H, 7, 2, rgba(255, 210, 63, 0.34), rgba(255, 226, 120, 0.95))
		}
		if s.hoverJump == i {
			p.roundRect(r.X, r.Y, r.W, r.H, 6, rgba(255, 255, 255, 0.25))
		}
	}
}

// ── 顶部随机头像 / 原版排序与筛选弹层 ──────────────────────────────────────

// drawSelectAvatar 在目录卡顶部原徽章位绘制一张随机官方角色卡（裁出脸部）。
func (p *selectPaint) drawSelectAvatar(x, y, size float32) {
	p.drawAvatarCard(p.s.avatar, x, y, size)
}

// drawAvatarCard 在圆形徽章位绘制指定角色卡的脸部裁切（目录卡/玩家卡/对手卡共用）。
func (p *selectPaint) drawAvatarCard(idx int, x, y, size float32) {
	idx = demoAvatarCardNorm(idx)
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

// drawSortPopup 复刻原版排序弹层 sort_select_base（8 行）；v3.66 加入上滑淡入/淡出过渡。
func (p *selectPaint) drawSortPopup() {
	s := p.s
	// 排序弹层文字为黑体/圆体（原版 sort_bt_title 为 gothic）。
	defer p.useFont(fontRound)()
	if s.sortAnim <= 0 {
		return
	}
	e := selectEaseOutCubic(s.sortAnim)
	oldA, oldOy := p.alpha, p.oy
	p.alpha = oldA * e
	p.oy = oldOy - 8*(1-e)
	defer func() { p.alpha, p.oy = oldA, oldOy }()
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

// drawGenrePopup 复刻原版 shibori_select_base（730×584 @ (20,86)）多条件筛选弹层：
//
//	顶部 3 个：全ての楽曲 / 全ての譜面 / マイリスト；通关类型 5 个；评级 7 个；
//	等级 16 个（3 行 6 列）；版本 6 个；流派 7 个（含 06 ひなビタ♪）。
//	按 dl_m_shibori_select.json 实测坐标排布，点条件即应用并关闭；同一条件再点取消。
func (p *selectPaint) drawGenrePopup() {
	s := p.s
	if s.genreAnim <= 0 {
		return
	}
	e := selectEaseOutCubic(s.genreAnim)
	oldA, oldOy := p.alpha, p.oy
	p.alpha = oldA * e
	p.oy = oldOy + 10*(1-e)
	defer func() { p.alpha, p.oy = oldA, oldOy }()
	// 弹层外全屏压暗
	p.fillRect(0, 0, selectLogicalW, selectLogicalH, rgba(0, 0, 0, 0.46))
	p.blitGeo("r6/music/shibori_select_base", selectShiboriPopupRect.X, selectShiboriPopupRect.Y, selectShiboriPopupRect.W, selectShiboriPopupRect.H, 1)

	drawOpt := func(kind, idx int, r selectRect, asset string, dw, dh float32, selected bool) {
		// v3.70：接入原版 shibori_bt_sdw* 阴影底板（92×32 用 sdwa，76×32 流派用 sdwc）。
		sdw := "shibori_bt_sdwa"
		sw := float32(100)
		if dw < 90 {
			sdw, sw = "shibori_bt_sdwc", 84
		}
		p.blitRaw("r6/music/"+sdw, r.X-4, r.Y-4, sw, 40, 1)
		if selected {
			// v3.70：原版选中态粉色外框（普通按钮 select_00 98×50；76 宽流派按钮 select_02 82×50）。
			selAsset, selW := "shibori_bt_select_00", float32(98)
			if dw < 90 {
				selAsset, selW = "shibori_bt_select_02", 82
			}
			p.blitRaw("r6/music/"+selAsset, r.X+(r.W-selW)/2, r.Y+(r.H-50)/2, selW, 50, 1)
			// v3.70：原版 shibori_bt_select_eff_00 高光段（26×6）落在选中框顶部亮条。
			p.blitRaw("r6/music/shibori_bt_select_eff_00", r.X+r.W-42, r.Y+(r.H-50)/2+2, 26, 6, 0.85)
			p.roundBorder(r.X-3, r.Y-3, r.W+6, r.H+6, 10, 2, rgba(255, 210, 63, 0.24), rgba(255, 230, 120, 0.96))
		} else if s.hoverFilterKind == kind && s.hoverFilterIdx == idx {
			p.roundRect(r.X-2, r.Y-2, r.W+4, r.H+4, 8, rgba(255, 255, 255, 0.22))
		}
		x := r.X + (r.W-dw)/2
		y := r.Y + (r.H-dh)/2
		p.blitRaw("r6/music/"+asset, x, y, dw, dh, 1)
	}

	// 顶部：全ての楽曲 / 全ての譜面 / マイリスト
	noFilter := s.filter < 0 && s.filterLevel < 0 && s.filterClear < 0 && s.filterRank < 0 && s.filterVer < 0 && !s.mylistOnly
	drawOpt(selectFilterKindMusic, 0, selectShiboriMusicRect(0), "shibori_bt_music_00", 92, 32, noFilter)
	drawOpt(selectFilterKindMusic, 1, selectShiboriMusicRect(1), "shibori_bt_music_01", 92, 32, s.filterLevel < 0 && s.filterClear < 0 && s.filterRank < 0 && !noFilter)
	drawOpt(selectFilterKindMyList, 0, selectShiboriMusicRect(2), "shibori_bt_mylist", 92, 32, s.mylistOnly)

	// 通关类型 clear 00..04
	for i := 0; i < 5; i++ {
		drawOpt(selectFilterKindClear, i, selectShiboriClearRect(i), fmt.Sprintf("shibori_bt_clear_%02d", i), 92, 32, s.filterClear == i)
	}
	// 评级 rank 00..06
	for i := 0; i < 7; i++ {
		drawOpt(selectFilterKindRank, i, selectShiboriRankRect(i), fmt.Sprintf("shibori_bt_rank_%02d", i), 92, 32, s.filterRank == i)
	}
	// 等级 level 00..15（1..16）
	for i := 0; i < 16; i++ {
		drawOpt(selectFilterKindLevel, i, selectShiboriLevelRect(i), fmt.Sprintf("shibori_bt_level_%02d", i), 92, 32, s.filterLevel == i)
	}
	// 版本 ver 00..05
	for i := 0; i < 6; i++ {
		drawOpt(selectFilterKindVer, i, selectShiboriVerRect(i), fmt.Sprintf("shibori_bt_ver_%02d", i), 92, 32, s.filterVer == i)
	}
	// 流派 genre 00..06（6 个一行 + 07 第 7 个在下一行）
	for i := 0; i < len(selectGenreLabels); i++ {
		r := selectShiboriGenreRect(i)
		// 流派素材 76×32，居中放进 92×32 命中框
		drawOpt(selectFilterKindGenre, i, r, fmt.Sprintf("shibori_bt_genre_%02d", i), 76, 32, s.filter == i)
	}
}

// drawGenrePicker 绘制 v3.70 原版流派选择弹层（genre_select_base_clean 730×282 @ (20,540)）：
// 6 个 186×62 彩色按钮（genre_select_bt_00..05_clean + 共享阴影 sdw），坐标对齐 dl_m_genre_select.json。
func (p *selectPaint) drawGenrePicker() {
	s := p.s
	// 弹层标题与 6 个彩色按钮文案为黑体/圆体。
	defer p.useFont(fontRound)()
	if s.genrePickAnim <= 0 {
		return
	}
	e := selectEaseOutCubic(s.genrePickAnim)
	p.fillRect(0, 0, selectLogicalW, selectLogicalH, rgba(0, 0, 0, 0.46*e))
	p.blitGeo("r6/music/genre_select_base_clean", selectGenrePickRect.X, selectGenrePickRect.Y, selectGenrePickRect.W, selectGenrePickRect.H, 1)
	// 木质标题栏与提示（原版底图标题被擦除为 _clean，按本地化用中文绘制）。
	p.textShadowBox("流派选择", 36, 545, 180, 24, 17, selWhite, 1)
	if s.filter >= 0 && s.filter < len(selectGenreLabels) {
		p.textBox("当前："+selectGenreLabels[s.filter], 228, 548, 230, 20, 11.5, selGold, 600, 1, 1)
	} else {
		p.textBox("当前：全部流派", 228, 548, 160, 20, 11.5, rgba(255, 238, 198, 0.9), 600, 1, 1)
	}
	p.textBox("点击切换 · 再点取消 · Esc / 点击外部关闭", 430, 548, 300, 20, 10.5, rgba(255, 238, 198, 0.88), 400, 1, 1)
	for i := 0; i < selectGenrePickCols*selectGenrePickRows; i++ {
		r := selectGenrePickBtnRect(i)
		hover := s.hoverGenrePick == i
		p.blitRaw("r6/music/genre_select_bt_sdw", r.X-1, r.Y-1, 194, 70, 1)
		p.blitRaw(fmt.Sprintf("r6/music/genre_select_bt_%02d_clean", i), r.X, r.Y, r.W, r.H, 1)
		if s.filter == i {
			p.roundBorder(r.X-2, r.Y-2, r.W+4, r.H+4, 12, 2.4, rgba(255, 215, 90, 0.3), rgba(255, 238, 150, 0.98))
		}
		if hover {
			p.roundRect(r.X+3, r.Y+3, r.W-6, r.H-6, 10, rgba(255, 255, 255, 0.18))
		}
		p.textShadowBox(p.shrinkText(selectGenrePickLabels[i], 20, r.W-16, 700), r.X, r.Y, r.W, r.H, 20, selWhite, 1)
	}
}

// ── 信息条 / 位置条 ────────────────────────────────────────────────────────

func (p *selectPaint) infoText() string {
	s := p.s
	// v3.66：底部提示语区域已裁掉，扫描/打开失败等状态改在信息条显示（优先于操作提示）。
	if s.status != "" {
		return s.status
	}
	if s.scanning && s.total > 0 {
		return fmt.Sprintf("正在扫描歌曲目录… %d / %d", s.scanned, s.total)
	}
	if len(s.songs) == 0 {
		if s.root == "" {
			return "请点击左下角「选择歌曲目录」选择歌曲所在文件夹，支持 .rb / .rbproj / .ply。"
		}
		if s.scanning {
			return "正在扫描歌曲目录，请稍候…"
		}
		return "该目录下没有可用谱面，可点击左下角「选择歌曲目录」重新选择。"
	}
	if s.coverOpen {
		return "请选择「开始游戏」进入演奏，或选择「编辑谱面」在编辑器中打开。"
	}
	return "点击封面展开操作，或直接点击「游玩此乐曲」开始游戏，左右拖动/滚轮切换曲目。"
}

func (p *selectPaint) drawInfoBar() {
	s := p.s
	oldFont := p.font
	p.font = fontRound
	defer func() { p.font = oldFont }()
	iy := selectInfoY
	p.blitGeo("r6/music/info_base", 15, iy, 738, 48, 1)
	// v3.69：常驻流派快速切换条（参考图 ジャンル別 标签行）——点击直接筛选/取消流派。
	if selectGenreBarVisible(s) {
		if s.hoverGenreLabel || s.filter >= 0 {
			p.roundRect(selectGenreLabelRect.X, selectGenreLabelRect.Y, selectGenreLabelRect.W, selectGenreLabelRect.H, 7, rgba(255, 214, 110, 0.16))
		}
		p.textShadowBox("流派", 18, iy+2, 62, 24, 15, selGold, 1)
		p.textShadowBox("点击切换", 18, iy+22, 62, 16, 8.5, rgba(255, 240, 200, 0.92), 1)
		for i := 0; i < len(selectGenreLabels); i++ {
			r := selectGenreTabRect(i)
			if s.filter == i {
				// v3.70：选中流派标签叠原版 shibori_bt_select_02 粉色外框（82×50 居中）。
				p.blitRaw("r6/music/shibori_bt_select_02", r.X+(r.W-82)/2, r.Y+(r.H-50)/2, 82, 50, 1)
			}
			p.blitRaw("r6/music/shibori_bt_genre_"+selectGenreTexKeys[i]+"_clean", r.X, r.Y, r.W, r.H, 1)
			if s.filter == i {
				p.roundBorder(r.X-1, r.Y-1, r.W+2, r.H+2, 7, 2, rgba(255, 210, 63, 0.28), rgba(255, 233, 140, 0.98))
			}
			if s.hoverGenreTab == i && s.filter != i {
				p.roundRect(r.X+2, r.Y+2, r.W-4, r.H-4, 5, rgba(255, 255, 255, 0.18))
			}
			p.textShadowBox(p.shrinkText(selectGenreShortLabels[i], 12.5, r.W-8, 700), r.X, r.Y, r.W, r.H, 12.5, selWhite, 1)
		}
		return
	}
	txt := p.shrinkText(p.infoText(), 15, 690, 700)
	p.textShadowBox(txt, 22, iy+8, 724, 32, 15, selWhite, 1)
}

func (p *selectPaint) drawPositionBar() {
	s := p.s
	py := selectPosY
	p.blitGeo("r6/music/position_base", 7, py, 754, 26, 1)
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
	p.blitGeo("r6/music/position_point", x, py+2, 20, 22, 1)
}

// ── 卡片网格 ──────────────────────────────────────────────────────────────

func (p *selectPaint) drawCardGrid() {
	s := p.s
	if len(s.order) == 0 {
		if s.scanning {
			p.textShadowBox("正在扫描歌曲目录…", 40, selectGridY+300, 688, 30, 18, selWhite, 1)
		} else if s.root != "" {
			p.textShadowBox("没有符合条件的曲目", 40, selectGridY+300, 688, 30, 18, rgba(255, 255, 255, 0.75), 1)
		}
		return
	}
	// v3.66：排序/筛选/换曲重排时整组网格淡入 + 上移 10px（缓出约 0.17s）。
	ge := selectEaseOutCubic(s.gridAnim)
	oldA, oldOy := p.alpha, p.oy
	p.alpha = oldA * (0.25 + 0.75*ge)
	p.oy = oldOy + (1-ge)*10
	defer func() { p.alpha, p.oy = oldA, oldOy }()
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
			// v3.70：原版选中卡片高光条（card_select_eff_01 318×6 铺顶边，eff_00 52×6 点缀左下）。
			if p.c.r.HasImage("r6/music/card_select_eff_01") {
				p.blitRaw("r6/music/card_select_eff_01", x+3, y+1, 318, 6, 0.92)
			}
			if p.c.r.HasImage("r6/music/card_select_eff_00") {
				p.blitRaw("r6/music/card_select_eff_00", x+3, y+selectCardH-7, 52, 6, 0.8)
			}
			// v3.66：切换选中项/难度时描边高亮爆光，随 selAnim 渐隐（约 0.18s）。
			if s.selAnim < 1 {
				g := 1 - selectEaseOutCubic(s.selAnim)
				p.roundRect(x, y, selectCardW, selectCardH, 8, rgba(255, 245, 205, 0.22*g))
				p.roundBorder(x-3, y-3, selectCardW+6, selectCardH+6, 11, 3, rgba(0, 0, 0, 0), rgba(255, 236, 165, 0.92*g))
			}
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
	// 封面菜单按钮/提示为黑体/圆体。
	defer p.useFont(fontRound)()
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
	p.roundRect(selectCoverImgRect.X, selectCoverImgRect.Y, 212, 212, 6, render.Color{R: 0.07, G: 0.03, B: 0.14, A: 0.88 * alpha})
	p.roundBorder(selectCoverRect.X, selectCoverRect.Y, 218, 218, 9, 2.2, rgba(0, 0, 0, 0), rgba(255, 222, 130, 0.92*alpha))

	title := p.shrinkText(so.Title, 11, 184, 600)
	p.textShadowBox(title, 61, selectCoverImgRect.Y+4, 184, 20, 11, render.Color{R: 1, G: 1, B: 1, A: alpha}, 1)

	// 中心 (153, 219) 缩放展开
	cx, cy := float32(153), selectCoverImgRect.Y+104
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

	p.textBox("点击封面收起", 59, selectCoverImgRect.Y+179, 188, 18, 9.5, rgba(255, 255, 255, 0.72*alpha), 400, 1, 1)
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
