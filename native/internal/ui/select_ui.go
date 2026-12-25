package ui

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"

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

	// v3.72：当前绘制文本使用的字体族；v3.74 起选曲默认统一使用文渊宋体（对齐 RB_悠久 原始项目做法，
	// 动态中文/日文均为宋体，不再大面积切到圆体黑体）。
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

// drawBottomBar 绘制原版 menu_under_base 底栏：上方提示语，木纹内三枚按钮 + 右侧曲库摘要。
func (p *selectPaint) drawBottomBar() {
	s := p.s

	p.blitRaw("r6/menu/menu_under_base", -1, 1230, 770, 130, 1)
	// 底部操作提示（与上方原版 info_base 对话提示条区分：这里提示本程序的操作方式）。
	hint := p.shrinkText(p.bottomHint(), 13.5, 712, 600)
	p.textBox(hint, 28+1.2, 1327+1.6, 712, 20, 13.5, rgba(0, 0, 0, 0.76), 600, 0, 1)
	p.textBox(hint, 28, 1327, 712, 20, 13.5, render.Hex(0xfff4dc), 600, 0, 1)

	// v3.77：目录选择 / 刷新 / 子目录改用原版风格木条（对应官方经典顶条：深木底 + 分隔竖线 + 右端绿色圆形刷新钮），
	// 文字全部动态宋体，不使用烘焙日文贴图。
	barX, barY, barW, barH := float32(16), float32(1266), float32(404), float32(54)
	p.roundRect(barX+1, barY+3, barW, barH, 14, rgba(0, 0, 0, 0.42))
	p.roundRect(barX-2, barY-2, barW+4, barH+4, 16, rgba(255, 240, 196, 0.95))
	p.roundRect(barX-1, barY-1, barW+2, barH+2, 15, render.Hex(0x5b3417))
	p.roundRect(barX, barY, barW, barH, 14, render.Hex(0x3a1e0a))
	p.roundRect(barX+2, barY+2, barW-4, barH*0.48, 12, render.Hex(0x6b3a16))
	p.roundRect(barX+4, barY+3, barW-8, barH*0.22, 9, rgba(255, 226, 170, 0.18))
	// 分隔竖线（原版顶条槽位之间的细竖线）
	for _, dx := range []float32{238, 362} {
		p.fillRect(barX+dx, barY+8, 1.4, barH-16, render.Hex(0xf8e8c0))
	}
	// 段 1：选择歌曲目录
	if p.s.hoverFolder {
		p.roundRect(barX+4, barY+4, 218, barH-8, 11, rgba(255, 255, 255, 0.16))
	}
	p.textShadowBox("选择歌曲目录", barX+8, barY, 218, barH, 16, render.Hex(0xfff4dc), 1)
	// 段 2：子目录开关
	if p.s.hoverTab >= 0 || p.s.recursive {
		if p.s.hoverTab >= 0 {
			p.roundRect(barX+228, barY+4, 128, barH-8, 11, rgba(255, 255, 255, 0.16))
		}
	}
	subLabel := "包含子目录"
	if !s.recursive {
		subLabel = "仅当前目录"
	}
	p.textShadowBox(subLabel, barX+228, barY, 128, barH, 13.5, render.Hex(0xffe9bc), 1)
	// 段 3：绿色圆形刷新钮（原版 ↻ 图标位）
	rr := selectRefreshRect
	cx, cy := rr.X+rr.W/2, rr.Y+rr.H/2
	if p.s.hoverRefresh {
		p.roundRect(cx-25, cy-25, 50, 50, 25, rgba(120, 255, 170, 0.28))
	}
	p.roundRect(rr.X+1, rr.Y+3, rr.W, rr.H, 23, rgba(0, 0, 0, 0.45))
	p.roundRect(rr.X-1, rr.Y-1, rr.W+2, rr.H+2, 24, render.Hex(0xfff0c4))
	p.roundRect(rr.X+1, rr.Y+1, rr.W-2, rr.H-2, 22, render.Hex(0x2f8a5a))
	p.roundRect(rr.X+3, rr.Y+3, rr.W-6, rr.H*0.48, 19, render.Hex(0x66c58c))
	p.roundRect(rr.X+5, rr.Y+4, rr.W-10, rr.H*0.20, 14, rgba(255, 255, 255, 0.30))
	// 白色刷新箭头（3/4 圆弧 + 箭头），矢量绘制，不依赖字体符号（按 p.u / box 转换到设备坐标）。
	rad := float32(12.5)
	segN := 26
	white := render.Hex(0xffffff)
	line := func(x1, y1, x2, y2 float32) {
		l1, t1 := p.px(x1, y1)
		l2, t2 := p.px(x2, y2)
		p.c.r.DrawLine(l1, t1, l2, t2, white, 3.2*p.u, render.CapRound, render.DashSolid)
	}
	prevX, prevY := float32(0), float32(0)
	for i := 0; i <= segN; i++ {
		ang := -110.0 + 300.0*float64(i)/float64(segN)
		ar := ang * math.Pi / 180
		x := float32(cx + rad*float32(math.Cos(ar)))
		y := float32(cy + rad*float32(math.Sin(ar)))
		if i > 0 {
			line(prevX, prevY, x, y)
		}
		prevX, prevY = x, y
	}
	// 箭头（位于弧线起点，指向顺时针切线方向）
	a0 := (-110.0) * math.Pi / 180
	ax := float32(cx + rad*float32(math.Cos(a0)))
	ay := float32(cy + rad*float32(math.Sin(a0)))
	dir := a0 + math.Pi/2
	ca, sa := float32(math.Cos(dir)), float32(math.Sin(dir))
	na, nb := float32(-sa), float32(ca)
	line(ax-ca*10, ay-sa*10, ax, ay)
	line(ax-ca*8-na*6.5, ay-sa*8-nb*6.5, ax, ay)
	line(ax-ca*8+na*6.5, ay-sa*8+nb*6.5, ax, ay)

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

// drawSelectReady 绘制官方 ARE YOU READY? 启动页（v3.77）：纯暗背景 + 金色 ready_text_all_00/01 标志，
// 语音播放与后台谱面解析并行，结束后由 selectTick 切入演奏。
func (a *App) drawSelectReady(c *canvas, box render.Rect, u float32) {
	s := a.selectUI
	if s == nil || c == nil || c.r == nil {
		return
	}
	// 全窗暗底（带微弱中心亮晕，模拟官方暗场）。
	c.linearGrad(0, 0, c.w, c.h, true,
		render.Stop{Pos: 0, Color: render.Hex(0x0b0a12)},
		render.Stop{Pos: 0.5, Color: render.Hex(0x06060a)},
		render.Stop{Pos: 1, Color: render.Hex(0x020203)},
	)
	p := &selectPaint{a: a, c: c, box: box, u: u, s: s, alpha: 1}
	// 入场淡入（约 220ms）。
	in := demoClamp01F(float32(s.readyT / 220.0))
	in = selectEaseOutCubic(in)
	c.r.PushClip(render.Rect{L: box.L, T: box.T, R: box.R, B: box.B})
	// 中央柔光
	cx, cy := float32(selectLogicalW/2), float32(610)
	c.r.FillEllipseRadialGradient(cx*u+box.L, cy*u+box.T, 330*u, 240*u, cx*u+box.L, cy*u+box.T, 330*u,
		render.Stop{Pos: 0, Color: rgba(255, 214, 130, 0.16*in)},
		render.Stop{Pos: 1, Color: rgba(255, 214, 130, 0)})
	dy := (1 - in) * 18
	// 轻微呼吸缩放感：以中心为锚上下错动
	p.blitRaw("rf/ready_text_all_00", 162, 404+dy, 444, 152, in)
	p.blitRaw("rf/ready_text_all_01", 203, 592+dy*1.3, 362, 104, in)
	// 若解析/音频耗时超过语音（>3s）才提示载入中转圈文字，避免正常流程下破坏官方纯暗场。
	if s.readyT > 3000 {
		pulse := float32(0.55 + 0.35*math.Sin(float64(s.readyT)/220.0))
		p.textBox("正在载入乐曲…", 184, 1010, 400, 34, 18, rgba(255, 232, 168, pulse), 600, 1, 1)
	}
	c.r.PopClip()
}

func (a *App) drawSelectScreen(c *canvas) {
	s := a.selectUI
	if s == nil || !s.active {
		return
	}
	box, u := selectBoxFor(c)
	if u <= 0 {
		return
	}
	if s.ready {
		a.drawSelectReady(c, box, u)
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
		p.textBox("支持 .rb / .rbproj / .ply", 277, oy+79, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.textBox("点击左下角「选择歌曲目录」", 277, oy+105, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.textBox("选择歌曲所在文件夹后即可选曲", 277, oy+127, 214, 20, 12, selInkSoft, 400, 0, 1)
		p.blitRaw("r6/music/main_decide_bt_base", selectDecideRect.X, selectDecideRect.Y, 240, 90, 0.4)
		p.textBox("游玩此乐曲", selectDecideRect.X+29, selectDecideRect.Y+25, 182, 40, 22, rgba(255, 255, 255, 0.7), 700, 1, 1)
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

	// 曲名 / 艺术家：官方标准为粉紫色宋体（对照原版选曲主面板）。
	title := p.shrinkText(so.Title, 15, 208, 700)
	artist := p.shrinkText(so.Artist, 13, 208, 700)
	p.textBox(title, ox+269, oy+69, 212, 22, 15, vsMagenta, 700, 0, 1)
	p.textBox(artist, ox+269, oy+117, 212, 22, 13, vsMagenta, 700, 0, 1)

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
			// 原版主面板只显示该曲实际存在的难度徽章（如没有 SPECIAL/WHITE HARD 就不画第 4 枚，
			// 也不再画半透明占位圆）。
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
	// 官方按钮字为白字 + 深紫描边；v3.74 起统一文渊宋体（与 RB_悠久 原始项目一致）。
	p.textOutlinedBox("游玩此乐曲", dr.X+29, dr.Y+24, 182, 42, 24, render.Hex(0xfff4ff), render.Hex(0x3d0c5c), 700, 1)
}

// ── 排序条 ────────────────────────────────────────────────────────────────

// drawSortBar 画原版底栏（官方 6 代顺序）：左 絞り込み/筛选 按钮 → 並び替え/排序 按钮 →
// 右侧按当前排序键切换的 jump_bt_* 跳转按钮组：
//
//	等级顺 → jump_bt_level 1..15
//	曲名顺/艺术家顺 → jump_bt_name 10
//	流派顺 → jump_bt_genre 00..06（7 个彩色流派跳转按钮，点击跳到该流派第一首）
//	通关 5 / 评级 8 / 技能 10
//
// v3.75：此前排序/筛选左右写反，且把「流派」另画成信息条上的常驻快捷筛选条（位置与用法都错）；
// 现在流派按钮回到排序条的 jump_bt_genre 位置，信息条恢复原版提示对话。
func (p *selectPaint) drawSortBar() {
	s := p.s
	sy := selectSortY
	p.blitGeo("r6/music/sort_base", 0, sy, 768, 52, 1)

	// 筛选按钮（原版底栏第 1 个槽位 selectFilterRect {4, sy+6, 100, 40}；76×32 贴图居中）。
	shiboriKey := "00"
	if s.filterActive == selectFilterKindGenre && s.filter >= 0 && s.filter < len(selectGenreTexKeys) {
		shiboriKey = selectGenreTexKeys[s.filter]
	}
	filterLabel := s.filterSummary()
	fx := selectFilterRect.X + (selectFilterRect.W-76)/2
	fy := selectFilterRect.Y + (selectFilterRect.H-32)/2
	if s.hoverFilter || s.genreOpen {
		p.roundRect(selectFilterRect.X+2, selectFilterRect.Y+2, selectFilterRect.W-4, selectFilterRect.H-4, 8, rgba(255, 255, 255, 0.14))
	}
	p.blitRaw("r6/music/shibori_bt_genre_"+shiboriKey+"_clean", fx, fy, 76, 32, 1)
	p.textShadowBox("筛选", fx, fy+1, 76, 12, 8.5, selWhite, 1)
	p.textShadowBox(p.shrinkText(filterLabel, 14, 68, 700), fx, fy+9.5, 76, 20, 14, selGold, 1)

	// 排序按钮（原版底栏第 2 个槽位 selectSortRect {118, sy+7, 94, 40}；92×32 贴图居中）。
	def := selectSortModes[s.sortMode%len(selectSortModes)]
	sx := selectSortRect.X + (selectSortRect.W-92)/2
	sy2 := selectSortRect.Y + (selectSortRect.H-32)/2
	if s.hoverSort || s.sortOpen {
		p.roundRect(selectSortRect.X+2, selectSortRect.Y+2, selectSortRect.W-4, selectSortRect.H-4, 8, rgba(255, 255, 255, 0.14))
	}
	p.blitRaw("r6/music/"+def.tex, sx, sy2, 92, 32, 1)
		p.textShadowBox(p.shrinkText(def.label, 15, 86, 700), sx, sy2+4.5, 92, 23, 15, selWhite, 1)

	// 右侧 jump_bt_*：随排序键切换素材与数量（流派顺时是 7 个彩色流派跳转按钮）。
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
		p.textBox(p.shrinkText(def.label, 14.5, r.W-8, 700), r.X+2, r.Y+13, r.W-4, 24, 14.5, selWhite, 700, 1, 1)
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
	// v3.76：使用去日文文字的底图（shibori_select_base_clean），标题与页脚提示改为动态中文宋体。
	px, py := selectShiboriPopupRect.X, selectShiboriPopupRect.Y
	p.blitGeo("r6/music/shibori_select_base_clean", px, py, selectShiboriPopupRect.W, selectShiboriPopupRect.H, 1)
	p.textShadowBox(p.shrinkText("请点击想要筛选的条件按钮进行选择。", 15, 620, 700), px+40, py+4, selectShiboriPopupRect.W-80, 28, 15, selWhite, 1)
	p.textBox("点击筛选窗口外部即可关闭窗口。", px+selectShiboriPopupRect.W-300, py+554, 276, 20, 10.5, render.Hex(0x5a3416), 700, 2, 1)

	// 选中态/悬停底板（官方阴影 + 官方粉色选中框，单层不叠金框）。
	drawFrame := func(kind, idx int, r selectRect, dw float32, selected bool) {
		// v3.70：接入原版 shibori_bt_sdw* 阴影底板（92×32 用 sdwa，76×32 流派用 sdwc）。
		sdw, sw := "shibori_bt_sdwa", float32(100)
		if dw < 90 {
			sdw, sw = "shibori_bt_sdwc", 84
		}
		p.blitRaw("r6/music/"+sdw, r.X-4, r.Y-4, sw, 40, 1)
		if selected {
			// 原版选中态粉色外框（普通按钮 select_00 98×50；76 宽流派按钮 select_02 82×50）。
			selAsset, selW := "shibori_bt_select_00", float32(98)
			if dw < 90 {
				selAsset, selW = "shibori_bt_select_02", 82
			}
			p.blitRaw("r6/music/"+selAsset, r.X+(r.W-selW)/2, r.Y+(r.H-50)/2, selW, 50, 1)
			// 原版 shibori_bt_select_eff_00 高光段（26×6）落在选中框顶部亮条。
			p.blitRaw("r6/music/shibori_bt_select_eff_00", r.X+r.W-42, r.Y+(r.H-50)/2+2, 26, 6, 0.85)
		} else if s.hoverFilterKind == kind && s.hoverFilterIdx == idx {
			p.roundRect(r.X-2, r.Y-2, r.W+4, r.H+4, 8, rgba(255, 255, 255, 0.22))
		}
	}

	// 顶部：全ての楽曲 / 全ての譜面 / マイリスト → 全部乐曲 / 全部谱面 / 我的收藏
	noFilter := s.filter < 0 && s.filterLevel < 0 && s.filterClear < 0 && s.filterRank < 0 && s.filterVer < 0 && !s.mylistOnly
	r0 := selectShiboriMusicRect(0)
	drawFrame(selectFilterKindMusic, 0, r0, 92, noFilter)
	p.shiboriButton(r0, 92, shiboriPalMusic0, "筛选", "全部乐曲", 13)
	r1 := selectShiboriMusicRect(1)
	sel1 := s.filterLevel < 0 && s.filterClear < 0 && s.filterRank < 0 && !noFilter
	drawFrame(selectFilterKindMusic, 1, r1, 92, sel1)
	p.shiboriButton(r1, 92, shiboriPalMusic1, "筛选", "全部谱面", 13)
	r2 := selectShiboriMusicRect(2)
	drawFrame(selectFilterKindMyList, 0, r2, 92, s.mylistOnly)
	p.shiboriButton(r2, 92, shiboriPalMusic2, "筛选", "我的收藏", 13)

	// 通关类型 clear 00..04（原版 FULL COMBO / HARD CLEARED / CLEARED / PLAYED / NO PLAY）
	clearCn := [5]string{"全连", "红谱通关", "已通关", "玩过", "未玩过"}
	for i := 0; i < 5; i++ {
		r := selectShiboriClearRect(i)
		drawFrame(selectFilterKindClear, i, r, 92, s.filterClear == i)
		p.shiboriButton(r, 92, shiboriPalClear[i], "通关类型", clearCn[i], 12.5)
	}
	// 评级 rank 00..06（S / AAA+ / AAA / AA / A / B / C）
	for i := 0; i < 7; i++ {
		r := selectShiboriRankRect(i)
		drawFrame(selectFilterKindRank, i, r, 92, s.filterRank == i)
		p.shiboriButton(r, 92, shiboriPalRank[i], "评级", selectRankLabels[i], 13.5)
	}
	// 等级 level 00..15（1..16）
	for i := 0; i < 16; i++ {
		r := selectShiboriLevelRect(i)
		drawFrame(selectFilterKindLevel, i, r, 92, s.filterLevel == i)
		p.shiboriButton(r, 92, shiboriPalLevel(i), "等级", strconv.Itoa(i+1), 14)
	}
	// 版本 ver 00..05
	for i := 0; i < 6; i++ {
		r := selectShiboriVerRect(i)
		drawFrame(selectFilterKindVer, i, r, 92, s.filterVer == i)
		p.shiboriButton(r, 92, shiboriPalVer[i], "版本", selectVerLabels[i], 12)
	}
	// 流派 genre 00..06（6 个一行 + 第 7 个（雏比特♪）在下一行）。
	for i := 0; i < len(selectGenreLabels); i++ {
		r := selectShiboriGenreRect(i)
		drawFrame(selectFilterKindGenre, i, r, 76, s.filter == i)
		pal := shiboriPalette{render.Hex(0xe8a6dc), render.Hex(0xc04aae), render.Hex(0x7c2674)}
		if i < len(shiboriPalGenre) {
			pal = shiboriPalGenre[i]
		}
		p.shiboriButton(r, 76, pal, "", selectGenreShortLabels[i], 10.5)
	}
}

// ── v3.76 汉化筛选弹层按钮：程序化绘制官方风格圆角渐变按钮 + 中文文渊宋体（不再贴烘焙日文贴图）──

type shiboriPalette struct{ top, mid, bot render.Color }

var (
	shiboriPalMusic0 = shiboriPalette{render.Hex(0xe8dca0), render.Hex(0xc4a244), render.Hex(0x86661c)}
	shiboriPalMusic1 = shiboriPalette{render.Hex(0xe4a6e0), render.Hex(0xbe52b2), render.Hex(0x842a7c)}
	shiboriPalMusic2 = shiboriPalette{render.Hex(0xb0e09a), render.Hex(0x5aac46), render.Hex(0x2c7022)}
	shiboriPalClear  = [5]shiboriPalette{
		{render.Hex(0xe4a4dc), render.Hex(0xb84caa), render.Hex(0x7e2c76)},
		{render.Hex(0xdc9c88), render.Hex(0xa85240), render.Hex(0x6c2a1e)},
		{render.Hex(0xa6dcaa), render.Hex(0x4a9e50), render.Hex(0x1e6622)},
		{render.Hex(0xa4d6e2), render.Hex(0x3f84ba), render.Hex(0x1c4c7a)},
		{render.Hex(0xd4d6d6), render.Hex(0x929698), render.Hex(0x5c6062)},
	}
	shiboriPalRank = [7]shiboriPalette{
		{render.Hex(0xe2aae8), render.Hex(0xb44ec6), render.Hex(0x722880)},
		{render.Hex(0xe8a8e4), render.Hex(0xd04cb8), render.Hex(0x8e2282)},
		{render.Hex(0xe8aa98), render.Hex(0xb85444), render.Hex(0x7e2c1e)},
		{render.Hex(0xe8cc98), render.Hex(0xc08a3a), render.Hex(0x7e4e16)},
		{render.Hex(0xe8dc9a), render.Hex(0xc0a642), render.Hex(0x80641a)},
		{render.Hex(0xaadcea), render.Hex(0x3f88bc), render.Hex(0x1c4c80)},
		{render.Hex(0xd6b2ea), render.Hex(0x8a56c2), render.Hex(0x4c2280)},
	}
	shiboriPalVer = [6]shiboriPalette{
		{render.Hex(0xc49ade), render.Hex(0x8a4eb0), render.Hex(0x4e1c6c)},
		{render.Hex(0xaadc8a), render.Hex(0x5a9c3c), render.Hex(0x2e6c1c)},
		{render.Hex(0x98d6de), render.Hex(0x3f919e), render.Hex(0x1c5c6c)},
		{render.Hex(0xdcd292), render.Hex(0xb08c3a), render.Hex(0x6e5416)},
		{render.Hex(0x9acae6), render.Hex(0x3f74b6), render.Hex(0x1a4680)},
		{render.Hex(0xcad8e8), render.Hex(0x7fa0c2), render.Hex(0x446a90)},
	}
	shiboriPalGenre = [6]shiboriPalette{
		{render.Hex(0xe4d68c), render.Hex(0xb89c3c), render.Hex(0x7a641e)},
		{render.Hex(0xd68ad0), render.Hex(0xa03ca0), render.Hex(0x6a1e6c)},
		{render.Hex(0x94d68c), render.Hex(0x3e9a3e), render.Hex(0x1e6622)},
		{render.Hex(0xdcb27c), render.Hex(0xa86c30), render.Hex(0x6a3c14)},
		{render.Hex(0xc298e0), render.Hex(0x7c48b0), render.Hex(0x421e6e)},
		{render.Hex(0x8ad0e8), render.Hex(0x347cb8), render.Hex(0x184680)},
	}
)

func shiboriPalLevel(i int) shiboriPalette {
	switch {
	case i <= 2: // 等级 1..3 绿
		return shiboriPalette{render.Hex(0xa6dcaa), render.Hex(0x3e9a3a), render.Hex(0x1f6a1c)}
	case i <= 5: // 4..6 黄绿
		return shiboriPalette{render.Hex(0xd6de94), render.Hex(0x8e9e34), render.Hex(0x5e6e14)}
	case i <= 8: // 7..9 金
		return shiboriPalette{render.Hex(0xdcc27a), render.Hex(0xb08432), render.Hex(0x7a5414)}
	case i <= 11: // 10..12 橙
		return shiboriPalette{render.Hex(0xe0a676), render.Hex(0xb86426), render.Hex(0x7e3e12)}
	case i <= 14: // 13..15 红
		return shiboriPalette{render.Hex(0xdc8a78), render.Hex(0xb04234), render.Hex(0x701e16)}
	default: // 16 青
		return shiboriPalette{render.Hex(0x5cf0e8), render.Hex(0x10c0b6), render.Hex(0x0a8882)}
	}
}

// shiboriButton 画一枚官方风格筛选按钮：深色圆角外框 + 三段竖向渐变 + 顶部高光 + 白色文渊宋体中文。
// kicker 为上方小字（如「筛选 等级」），label 为主文字（如「16」「已通关」）。
func (p *selectPaint) shiboriButton(r selectRect, dw float32, pal shiboriPalette, kicker, label string, labelSize float32) {
	x := r.X + (r.W-dw)/2
	y := r.Y + (r.H-32)/2
	w, h, rad := dw, float32(32), float32(7)
	p.roundRect(x, y, w, h, rad, render.Hex(0x46341c))
	p.roundRect(x+1, y+1, w-2, h-2, rad-1, pal.bot)
	p.roundRect(x+1.5, y+1.5, w-3, h*0.62, rad-1, pal.mid)
	p.roundRect(x+2, y+2, w-4, h*0.42, rad-1.2, pal.top)
	p.roundRect(x+3, y+2.5, w-6, 1.8, 1, rgba(255, 255, 255, 0.55))
	p.roundBorder(x+1.5, y+1.5, w-3, h-3, rad-1, 1, rgba(255, 255, 255, 0.22), rgba(255, 255, 255, 0.30))
	if kicker != "" {
		p.textShadowBox(p.shrinkText(kicker, 9, w-10, 700), x, y+2, w, 11, 9, selWhite, 1)
		p.textShadowBox(p.shrinkText(label, labelSize, w-8, 700), x, y+11, w, h-12, labelSize, selWhite, 1)
	} else {
		p.textShadowBox(p.shrinkText(label, labelSize, w-8, 700), x, y, w, h, labelSize, selWhite, 1)
	}
}

// ── 信息条 / 位置条 ────────────────────────────────────────────────────────

func (p *selectPaint) infoText() string {
	s := p.s
	// 状态/错误提示优先于常规引导（显示在 info_base 提示条内）。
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
	// 原版官方 info_text_01（对照 RB_悠久 screen_music.go musicInfoTexts 与 assets/music/info_text_01.png）：
	// 再次触摸已选中的乐曲面板 → 更改游玩难度。
	return "再次点击已选中的乐曲面板，即可更改游玩难度。"
}

// bottomHint 返回底栏最下方操作提示（与信息条 info_base 的原版对话提示分开，避免两处重复同一句）。
func (p *selectPaint) bottomHint() string {
	s := p.s
	if s.status != "" {
		return s.status
	}
	if len(s.songs) == 0 {
		if s.root == "" {
			return "点击左下角「选择歌曲目录」选择歌曲文件夹，支持 .rb / .rbproj / .ply。"
		}
		if s.scanning {
			return "正在扫描歌曲目录，请稍候…"
		}
		return "该目录下没有可用谱面，可重新选择歌曲目录。"
	}
	if s.coverOpen {
		return "选择「开始游戏」进入演奏，或选择「编辑谱面」在编辑器中打开。"
	}
	return "点击左上封面可展开「开始游戏 / 编辑谱面」；空格键同样展开，左右拖动 / 滚轮切换曲目。"
}

// drawInfoBar 原版底部提示对话条：info_base 738×48 @ (15,409) + 白色文渊宋体提示语。
// v3.75：恢复为原版 info 提示条（v3.69 曾在此处错误地常驻流派快捷筛选条）。
func (p *selectPaint) drawInfoBar() {
	s := p.s
	iy := selectInfoY
	p.blitGeo("r6/music/info_base", 15, iy, 738, 48, 1)
	if s.status != "" {
		p.textShadowBox(p.shrinkText(s.status, 17, 700, 700), 22, iy+8, 724, 32, 17, selWhite, 1)
		return
	}
	txt := p.shrinkText(p.infoText(), 17, 700, 700)
	p.textShadowBox(txt, 22, iy+8, 724, 32, 17, selWhite, 1)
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
		// 曲名 / 艺术家（对照原版标准：曲名为粉紫色宋体，艺术家为深色）
		t := p.shrinkText(so.Title, 14, 144, 700)
		a := p.shrinkText(so.Artist, 11, 144, 400)
		p.textBox(t, x+146, y+25, 144, 20, 14, vsMagenta, 700, 0, 1)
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
