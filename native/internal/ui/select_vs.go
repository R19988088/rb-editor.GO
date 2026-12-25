package ui

import (
	"fmt"
	"math"

	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

// v3.68：悠久 GMVS（VS/准备）画面。
// 布局严格取自官方显示列表 dl_gmvs.json（768×1360 逻辑坐标）：
//   - 背景 r6/bg/bg_00 全屏
//   - 左右玩家面板 gmvs_vs_player_base_red 380×420 @ (10,99) / (382,99)
//   - 主面板 gmvs_main_base 748×392 @ (11,513)：曲绘/曲名/艺术家/难度/开始按钮
//   - JUST COLLECTION 开关、ハイスピード ×1.0–3.0、カラーセレクト 3 色
//   - シンボルスタンプ gmvs_stamp_base 750×342 @ (10,898)，5×2 随机 10 张官方贴纸
// 流程：选曲点「游玩此乐曲」/封面菜单「开始游戏」/Enter → selectOpenVS() → 本画面；
// 按「プレーを始める」/Enter/空格 → selectStartGame() 真正载入并进入演奏。

// v3.69：原版公共菜单顶框/底框与右上倒计时球（素材来自官方 menu 包 menu_ifs）：
//   - menu_up_base 770×158 @ (-1,0)：木纹横幅 + 右上紫色圆盘（其中嵌 timer_base 106×106）
//   - menu_under_base 770×130 @ (-1,1230)：底部木纹长条
//   - timer_as_00..09 44×58 两位数字 @ (667,25)/(695,25)，timer_base @ (654,3)
//   - 倒计时 15 秒，到 0 自动开始演奏（原版 GMVS 限时）。
const vsTimeLimit = 15.0

var (
	vsStartRect = selectRect{266, 793, 232, 82}
	vsJustRect  = selectRect{565, 586, 118, 44}
	vsMinusRect = selectRect{523, 695, 50, 50}
	vsPlusRect  = selectRect{673, 695, 50, 50}
)

// v3.72：GMVS 中文文案（对齐 RB_悠久 screen_vs.go：去字底板 + 文渊宋体动态文字，不烘焙成贴图）。
const (
	vsTextJustSub   = "可更改未取得 JUST 的对象的显示。"
	vsTextSpeedHead = "高速选项"
	vsTextSpeedSub  = "可更改物体的速度。"
	vsTextColorHead = "颜色选择"
	vsTextColorSub  = "可选择物体的颜色。"
	vsTextStamp     = "触摸表情贴纸，向对手传达心情吧。"
	vsTextStart     = "开始游玩"
)

var (
	vsInk         = render.Hex(0x3e2a14) // 卡片 SHOP & NAME 正文
	vsNameGreen   = render.Hex(0x90d82c) // YOU 玩家名绿字
	vsMagenta     = render.Hex(0x7a1d5a) // MUSIC / ARTIST 曲名紫红
	vsOutlineDark = render.Hex(0x3a1608) // 米色/木条/深色副标条上的描边
)

var (
	vsTimerBaseX   = float32(654)
	vsTimerBaseY   = float32(3)
	vsTimerDigit0X = float32(667)
	vsTimerDigit1X = float32(695)
	vsTimerDigitY  = float32(25)
)

// v3.72：官方 gmvs 颜色按钮坐标（color_select_00 64×64 @ 521/593/664,813）。
var vsColorPos = [3][2]float32{{521, 813}, {593, 813}, {664, 813}}

// 难度球子动画原点（gmvs 主 AFP 的 80×80 占位矩形位置）。
var vsDifBallX, vsDifBallY = float32(409), float32(644)

func vsColorRect(i int) selectRect {
	if i < 0 || i >= len(vsColorPos) {
		return selectRect{}
	}
	p := vsColorPos[i]
	return selectRect{p[0], p[1], 64, 64}
}

const (
	vsHoverNone  = -1
	vsHoverStart = 0
	vsHoverJust  = 1
	vsHoverMinus = 2
	vsHoverPlus  = 3
	vsHoverColor = 4 // +0..2
)

// selectOpenVS 从选曲页打开悠久 GMVS 准备画面（不立即载入乐曲）。
func (a *App) selectOpenVS() {
	s := a.ensureSelectState()
	if s.activeSong() == nil {
		a.selectChooseFolder()
		return
	}
	if s.vsSpeedTenth < float32(demoSpeedMin*10) || s.vsSpeedTenth > float32(demoSpeedMax*10) {
		s.vsSpeedTenth = float32(demoDefaultSpeed * 10)
	}
	s.coverOpen = false
	s.sortOpen = false
	s.genreOpen = false
	s.genrePickOpen = false
	s.vsOpen = true
	s.vsAnim = 0
	s.vsT = 0
	s.vsHover = vsHoverNone
	s.vsTimeLeft = vsTimeLimit
	// v3.71：原版 screen_vs.Enter → PlayBGM("sys_bgm_ready")；
	// 同时 selectSE 仍走 r6/se 的 sys_common_ok。
	a.selectPlayReadyBGM()
	a.selectSE("sys_common_ok", 0.62)
}

func (a *App) selectCloseVS() {
	s := a.selectUI
	if s == nil {
		return
	}
	s.vsOpen = false
	s.vsHover = vsHoverNone
	s.vsTimeLeft = 0
	// 离开 GMVS 回到选曲：恢复原版选曲 BGM，而不是继续播 ready。
	a.selectPlaySelectBGM()
	a.selectSE("sys_common_cancel", 0.6)
}

func (a *App) selectVSMouseDown(lx, ly float32) {
	s := a.selectUI
	if s == nil {
		return
	}
	switch {
	case vsStartRect.contains(lx, ly):
		a.selectStartGame()
	case vsJustRect.contains(lx, ly):
		s.vsJustCol = !s.vsJustCol
		a.selectSE("sys_common_ok", 0.58)
	case vsMinusRect.contains(lx, ly):
		// 原版 screen_vs.adjustHspeed：已到下限播 cancel，成功变速播 cursor。
		if s.vsSpeedTenth <= float32(demoSpeedMin*10) {
			a.selectSE("sys_common_cancel", 0.55)
			return
		}
		s.vsSpeedTenth -= 1
		a.selectSE("sys_common_cursor", 0.55)
	case vsPlusRect.contains(lx, ly):
		if s.vsSpeedTenth >= float32(demoSpeedMax*10) {
			a.selectSE("sys_common_cancel", 0.55)
			return
		}
		s.vsSpeedTenth += 1
		a.selectSE("sys_common_cursor", 0.55)
	default:
		for i := 0; i < 3; i++ {
			if vsColorRect(i).contains(lx, ly) {
				s.vsColor = i
				a.selectSE("sys_common_ok", 0.58)
				return
			}
		}
	}
}

func selectVSHoverAt(lx, ly float32) int {
	switch {
	case vsStartRect.contains(lx, ly):
		return vsHoverStart
	case vsJustRect.contains(lx, ly):
		return vsHoverJust
	case vsMinusRect.contains(lx, ly):
		return vsHoverMinus
	case vsPlusRect.contains(lx, ly):
		return vsHoverPlus
	}
	for i := 0; i < 3; i++ {
		if vsColorRect(i).contains(lx, ly) {
			return vsHoverColor + i
		}
	}
	return vsHoverNone
}

// selectVSKeyDown 返回 true 表示已处理（VS 画面期间吞掉所有键）。
func (a *App) selectVSKeyDown(vk uint32) bool {
	s := a.selectUI
	if s == nil {
		return false
	}
	switch vk {
	case win32.VK_ESCAPE:
		a.selectCloseVS()
	case vkReturn, ' ':
		a.selectStartGame()
	case win32.VK_LEFT:
		if s.vsColor > 0 {
			s.vsColor--
			a.selectSE("sys_common_cursor", 0.55)
		}
	case win32.VK_RIGHT:
		if s.vsColor < 2 {
			s.vsColor++
			a.selectSE("sys_common_cursor", 0.55)
		}
	case 0x26: // ↑ 加速
		if s.vsSpeedTenth < float32(demoSpeedMax*10) {
			s.vsSpeedTenth++
			a.selectSE("sys_common_cursor", 0.55)
		} else {
			a.selectSE("sys_common_cancel", 0.55)
		}
	case 0x28: // ↓ 减速
		if s.vsSpeedTenth > float32(demoSpeedMin*10) {
			s.vsSpeedTenth--
			a.selectSE("sys_common_cursor", 0.55)
		} else {
			a.selectSE("sys_common_cancel", 0.55)
		}
	}
	return true
}

func (p *selectPaint) vsSpr(asset string, x, y, alpha float32) (float32, float32) {
	if !p.c.r.HasImage(asset) {
		return 0, 0
	}
	tw, th := p.c.r.ImageSize(asset)
	if tw <= 0 || th <= 0 {
		return 0, 0
	}
	p.blitRaw(asset, x, y, float32(tw), float32(th), alpha)
	return float32(tw), float32(th)
}

var gradeSmallOrbs = [11][2]float32{
	{64, 6}, {79, 21}, {84, 43}, {79, 64}, {64, 79}, {42, 85},
	{20, 79}, {5, 64}, {0, 43}, {5, 21}, {20, 6},
}

// vsGradeBadge 按原版 grade_icon 102×102 画布 ×0.48 绘制 GRADE 徽章（红球 + 11 枚空白小球 + 顶部红标）。
func (p *selectPaint) vsGradeBadge(gx, gy float32) {
	const sc = float32(0.48)
	p.blitRaw("rfui/gmvs_grade_red_orb", gx+16*sc, gy+16*sc, 70*sc, 70*sc, 1)
	for _, o := range gradeSmallOrbs {
		p.blitRaw("rfui/gmvs_grade_blank_s_orb", gx+o[0]*sc, gy+o[1]*sc, 18*sc, 18*sc, 1)
	}
	p.blitRaw("rfui/gmvs_grade_red_orb", gx+42*sc, gy+0*sc, 18*sc, 18*sc, 1)
}

// vsStampPicks 按曲目路径稳定选取 10 张不重复的官方符号贴纸（0..39）。
func vsStampPicks(path string) [10]int {
	var out [10]int
	var h uint32 = 2166136261
	for i := 0; i < len(path); i++ {
		h ^= uint32(path[i])
		h *= 16777619
	}
	used := make([]bool, 40)
	n := 0
	for step := uint32(13); n < 10; step += 17 {
		h = h*1664525 + 1013904223 + step
		idx := int((h >> 8) % 40)
		for used[idx] {
			idx = (idx + 1) % 40
		}
		used[idx] = true
		out[n] = idx
		n++
	}
	return out
}

func (a *App) drawSelectVS(c *canvas, box render.Rect, u float32) {
	s := a.selectUI
	if s == nil {
		return
	}
	vis := rect(box.L, box.T, selectLogicalW*u, selectLogicalH*u)
	p := &selectPaint{a: a, c: c, box: box, u: u, s: s, alpha: 1, font: fontSerif}
	me := selectEaseOutCubic(s.vsAnim)
	p.alpha = 0.25 + 0.75*me
	p.oy = (1 - me) * 10
	c.r.PushClip(vis)
	defer func() {
		c.r.SetAdditive(false)
		c.r.PopClip()
	}()

	// 1) 背景：r6/bg/bg_00（山湖景全屏），缺失时保留选曲的深蓝渐变。
	if !p.blitRaw("r6/bg/bg_00", 0, 0, selectLogicalW, selectLogicalH, 1) {
		p.fillRect(0, 0, selectLogicalW, selectLogicalH, render.Hex(0x0a2a4d))
	}

	// 2) シンボルスタンプ 面板 + 5×2 随机贴纸。
	so := s.activeSong()
	path := ""
	if so != nil {
		path = so.Path
	}
	p.vsSpr("rfui/gmvs_stamp_base_clean", 10, 898, 1)
	picks := vsStampPicks(path)
	for i, id := range picks {
		col, row := i%5, i/5
		// 对齐 RB_悠久 screen_vs.go：首槽 (64,962)，列距 129.5、行距 132，贴纸 122×122。
		x := float32(64) + float32(col)*129.5
		y := float32(962) + float32(row)*132
		p.vsSpr(fmt.Sprintf("rfui/gmvs_stamp_icon_%02d", id), x, y, 1)
	}
	// 贴纸面板标题是圆体/黑体（原版 gothic 粗白字），不是宋体。
	restoreStampFont := p.useFont(fontRound)
	p.textOutlinedBox(vsTextStamp, 95, 913, 580, 30, 23, selWhite, vsOutlineDark, 700, 1)
	restoreStampFont()

	// 3) 左右玩家面板（380×420 @ 10,99 / 382,99）。
	for side := 0; side < 2; side++ {
		bx := float32(10)
		if side == 1 {
			bx = 382
		}
		by := float32(99)
		// v3.70：YOU 用红色面板 + you_red，RIVAL 用原版蓝色面板 + rival_blue（对齐官方截图）。
		baseAsset := "rfui/gmvs_vs_player_base_red"
		banner := "rfui/gmvs_vs_player_you_red"
		if side == 1 {
			baseAsset = "rfui/gmvs_vs_player_base_blue"
			banner = "rfui/gmvs_vs_player_rival_blue"
		}
		p.vsSpr(baseAsset, bx, by, 1)
		p.vsSpr(banner, bx+13, by+15, 1)

		// 两个 160×230 立绘窗：左＝角色卡主立绘，右＝随行吉祥物。
		av := s.youAvatar
		if side == 1 {
			av = s.rivalAvatar
		}
		for f := 0; f < 2; f++ {
			fx, fy := bx+22, by+65
			who := av
			if f == 1 {
				fx, fy = bx+192, by+48.5
				who = s.rivalAvatar
				if side == 1 {
					who = s.youAvatar
				}
			}
			p.fillRect(fx, fy, 160, 230, render.Hex(0xfbf4de))
			p.blitRaw(demoAvatarCardAsset(who), fx, fy, 160, 230, 1)
			p.roundBorder(fx-1, fy-1, 162, 232, 2, 2.2, rgba(0, 0, 0, 0), render.Hex(0xd8b36a))
		}

		// SHOP & NAME 四行（对齐 RB_悠久：y+319 / 337 / 354 / 372，tx=bx+25.5）。
		// 玩家卡资料是黑体/圆体（原版 gothic），与主面板宋体的曲名/艺术家区分。
		restoreCardFont := p.useFont(fontRound)
		name, shop, lv := s.youName, s.youShop, s.youLevel
		if side == 1 {
			name, shop, lv = s.rivalName, s.rivalShop, s.rivalLevel
		}
		tx := bx + 25.5
		p.textBox(p.shrinkText(shop, 13, 152, 600), tx, by+319, 152, 16, 13, vsInk, 600, 0, 1)
		p.textBox(fmt.Sprintf("Lv.%d", lv), tx, by+337, 152, 16, 13, vsInk, 600, 0, 1)
		role := "玩家"
		if side == 1 {
			role = "CPU"
		}
		p.textBox(role, tx, by+354, 152, 14, 10.5, vsInk, 500, 0, 1)
		nameCol := vsInk
		if side == 0 {
			nameCol = vsNameGreen
		}
		p.textBox(p.shrinkText(name, 15.5, 152, 700), tx, by+372, 152, 16, 15.5, nameCol, 700, 0, 1)
		restoreCardFont()

		// GRADE 徽章（官方 gmvs_grade_red_orb / blank_s_orb，按原版 102 画布 ×0.48 绘制）+
		// CLASS 段位图（gmvs_class_00..14）。
		gx, gy := bx+248, by+290
		p.vsGradeBadge(gx, gy)
		cls := s.youRank
		if side == 1 {
			cls = s.rivalRank
		}
		cls %= 15
		if cls < 0 {
			cls += 15
		}
		p.vsSpr(fmt.Sprintf("rfui/gmvs_class_%02d", cls), bx+204, by+360, 1)
	}

	// 4) 主面板 748×392 @ (11,513)：v3.72 改用 gmvs_main_base_clean（擦掉原版日语副标/标题），
	// 所有中文改用文渊宋体动态绘制，坐标对齐 RB_悠久 screen_vs.go。
	dif := 0
	if so != nil {
		dif = so.curDiff
		if dif < 0 || dif > 3 {
			dif = 0
		}
	}
	key := selectDiffKeys[dif]
	p.vsSpr("rfui/gmvs_main_base_clean", 11, 513, 1)
	p.vsSpr("rfui/gmvs_main_kazari_ball_"+key, 22, 522, 1)
	p.vsSpr("rfui/gmvs_main_kazari_ball_"+key, 732, 877, 1)
	p.vsSpr("rfui/gmvs_main_mj_base_"+key, 44, 599, 1)
	if so != nil {
		p.drawCoverImage(so, 47, 602, 212, 212)
		// MUSIC / ARTIST：参考实测 y=553 / 604，字号 18.5 / 17.5。
		p.textBox(p.shrinkText(so.Title, 18.5, 206, 700), 280, 553, 206, 22, 18.5, vsMagenta, 700, 0, 1)
		p.textBox(p.shrinkText(so.Artist, 17.5, 206, 700), 280, 604, 206, 22, 17.5, vsMagenta, 700, 0, 1)
		// DIFFICULTY 框里的难度名（94×18 @ (279,691)，官方图形字保留原版外观）。
		p.vsSpr("rfui/gmvs_main_dif_"+key, 279, 691, 1)
		// 难度球子动画静态帧：base @+11,+11 / select @+1,+9 / difas @+22,+25 / title @+15,+8。
		lv := int(so.Levels[dif] + 0.5)
		if lv < 1 {
			lv = 1
		}
		if lv > 15 {
			lv = 15
		}
		p.vsSpr("rfui/gmvs_main_dif_base_"+key, vsDifBallX+11, vsDifBallY+11, 1)
		p.vsSpr("rfui/gmvs_main_dif_select", vsDifBallX+1, vsDifBallY+9, 1)
		p.vsSpr(fmt.Sprintf("rfui/gmvs_main_difas_%s_%02d", key, lv-1), vsDifBallX+22, vsDifBallY+25, 1)
		p.vsSpr("rfui/gmvs_main_dif_title_"+key, vsDifBallX+15, vsDifBallY+8, 1)
	}

	// 开始按钮：底板 + 阴影 + 60 帧脉冲光 + 文渊宋体动态文字「开始游玩」（不再用烘焙贴图）。
	if s.vsHover == vsHoverStart {
		p.roundBorder(260, 787, 244, 94, 22, 2.4, rgba(0, 0, 0, 0), rgba(255, 226, 140, 0.9))
	}
	p.vsSpr("rfui/gmvs_main_decide_bt_base_sdw", 269, 796, 1)
	p.vsSpr("rfui/gmvs_main_decide_bt_base", 266, 793, 1)
	ef := fmt.Sprintf("rfui/gmvs_eff_bt_%02d", int(s.vsT*60)%60)
	if p.c.r.HasImage(ef) {
		tw, th := p.c.r.ImageSize(ef)
		w, h := float32(tw)*1.96, float32(th)*1.96
		cx, cy := float32(266+116), float32(793+41)
		c.r.SetAdditive(true) // 官方 eff_bt_* 为黑底 RGB 帧，必须加法叠加
		p.blitRaw(ef, cx-w/2, cy-h/2, w, h, 0.92)
		c.r.SetAdditive(false)
	}
	// 开始按钮文字：圆体/黑体白字紫描边（官方按钮字形），不再用烘焙贴图。
	restoreStartFont := p.useFont(fontRound)
	p.textOutlinedBox(vsTextStart, 291, 814, 182, 40, 26, render.Hex(0xfff4ff), render.Hex(0x3d0c5c), 700, 1)
	restoreStartFont()

	// 5) 右列：JUST COLLECTION / 高速选项 / 颜色选择（clean 底板 + 圆体/黑体动态字）。
	restoreRightFont := p.useFont(fontRound)
	p.vsSpr("rfui/gmvs_justcol_bt_sdw", 570, 589, 1)
	justAsset := "rfui/gmvs_justcol_bt_01" // 00=ON 紫，01=OFF 蓝（默认 OFF）
	if s.vsJustCol {
		justAsset = "rfui/gmvs_justcol_bt_00"
	}
	if s.vsHover == vsHoverJust {
		p.roundBorder(571, 590, 106, 36, 6, 2, rgba(0, 0, 0, 0), rgba(255, 255, 255, 0.9))
	}
	p.vsSpr(justAsset, 573, 592, 1)
	p.textShadowBox(p.shrinkText(vsTextJustSub, 11.5, 202, 600), 516, 563, 216, 20, 11.5, selWhite, 1)

	p.textOutlinedBox(vsTextSpeedHead, 516, 640, 216, 29, 19, selWhite, vsOutlineDark, 700, 1)
	p.textShadowBox(p.shrinkText(vsTextSpeedSub, 11.5, 202, 600), 516, 670, 216, 20, 11.5, selWhite, 1)

	if s.vsHover == vsHoverMinus {
		p.roundBorder(523, 695, 50, 50, 10, 2, rgba(0, 0, 0, 0), rgba(255, 255, 255, 0.9))
	}
	// 官方 AFP：减 sdw @529,701 / 本体 @527,699；加 sdw @679,701 / 本体 @677,699。
	p.vsSpr("rfui/gmvs_hspeed_bt_sdw", 529, 701, 1)
	p.vsSpr("rfui/gmvs_hspeed_bt_minus", 527, 699, 1)
	if s.vsHover == vsHoverPlus {
		p.roundBorder(673, 695, 50, 50, 10, 2, rgba(0, 0, 0, 0), rgba(255, 255, 255, 0.9))
	}
	p.vsSpr("rfui/gmvs_hspeed_bt_sdw", 679, 701, 1)
	p.vsSpr("rfui/gmvs_hspeed_bt_plus", 677, 699, 1)
	tenths := int(s.vsSpeedTenth + 0.5)
	if tenths < int(demoSpeedMin*10) {
		tenths = int(demoSpeedMin * 10)
	}
	if tenths > int(demoSpeedMax*10) {
		tenths = int(demoSpeedMax * 10)
	}
	// 原版底图已烘焙「× .」，只需在官方槽位放两位数字：整数位 @608、小数位 @636（22×26）。
	p.vsSpr(fmt.Sprintf("rfui/gmvs_hspeed_as_%02d", (tenths/10)%10), 608, 708, 1)
	p.vsSpr(fmt.Sprintf("rfui/gmvs_hspeed_as_%02d", tenths%10), 636, 708, 1)

	p.vsSpr("rfui/gmvs_color_base_clean", 510, 755, 1)
	p.textOutlinedBox(vsTextColorHead, 516, 758, 216, 26, 18, selWhite, vsOutlineDark, 700, 1)
	p.textShadowBox(p.shrinkText(vsTextColorSub, 11.5, 202, 600), 516, 787, 216, 24, 11.5, selWhite, 1)
	for i := 0; i < 3; i++ {
		r := vsColorRect(i)
		if s.vsHover == vsHoverColor+i {
			p.roundBorder(r.X-2, r.Y-2, 68, 68, 34, 2, rgba(0, 0, 0, 0), rgba(255, 240, 180, 0.9))
		}
		if s.vsColor == i {
			// 选中态：原版 gmvs_color_select_00 桃红选中环 + 01 高光圈加法提亮。
			p.vsSpr("rfui/gmvs_color_select_00", r.X, r.Y, 1)
			p.c.r.SetAdditive(true)
			p.vsSpr("rfui/gmvs_color_select_01", r.X, r.Y, 0.42)
			p.c.r.SetAdditive(false)
		}
	}
	restoreRightFont()

	// 6) 官方公共菜单框：底部木纹栏 + 提示语（江城圆体）、顶部木纹横幅 + 标题字 + 倒计时球。
	p.vsSpr("r6/menu/menu_under_base", -1, 1360-130, 1)
	oldFont := p.font
	p.font = fontRound
	hint := p.shrinkText("选择高速选项与颜色后，点击「开始游玩」开始演奏；Esc 返回选曲。", 13.5, 712, 600)
	p.textBox(hint, 28+1.2, 1327+1.6, 712, 20, 13.5, rgba(0, 0, 0, 0.76), 600, 1, 1)
	p.textBox(hint, 28, 1327, 712, 20, 13.5, render.Hex(0xfff4dc), 600, 1, 1)
	p.font = oldFont
	p.vsSpr("r6/menu/menu_up_base", -1, 0, 1)
	p.textOutlinedBox("MUSIC SELECT", 30, 8, 390, 62, 39, render.Hex(0xfff2cf), render.Hex(0x3a1e0c), 700, 0)
	p.textBox("ROUND", 438, 14, 75, 22, 16, render.Hex(0x5b2b5e), 700, 0, 1)
	p.textOutlinedBox("1ST", 506, 4, 140, 50, 36, render.Hex(0x5b2b5e), render.Hex(0xfff2cf), 700, 0)
	// 倒计时球完整层叠（timer_base_eff 118×118 紫晕底 + timer_base 106×106 + 56 帧星屑加法）。
	if p.c.r.HasImage("r6/menu/timer_base_eff") {
		p.vsSpr("r6/menu/timer_base_eff", vsTimerBaseX-6, vsTimerBaseY-6, 1)
	}
	p.vsSpr("r6/menu/timer_base", vsTimerBaseX, vsTimerBaseY, 1)
	effFrame := int(s.vsT*60) % 56
	if effFrame < 0 {
		effFrame += 56
	}
	timerEff := fmt.Sprintf("rfui/gmvs_time_eff_%02d", effFrame)
	if !p.c.r.HasImage(timerEff) {
		timerEff = fmt.Sprintf("r6/menu/timer_eff_%02d", effFrame)
	}
	if p.c.r.HasImage(timerEff) {
		// 原版计时球星屑特效为 48×48 黑底 RGB 帧；放大 2× 居中覆盖球体并做加法叠加。
		p.c.r.SetAdditive(true)
		p.blitRaw(timerEff, vsTimerBaseX+5, vsTimerBaseY+5, 96, 96, 0.9)
		p.c.r.SetAdditive(false)
	}
	sec := int(math.Ceil(float64(s.vsTimeLeft)))
	if sec < 0 {
		sec = 0
	}
	if sec > 99 {
		sec = 99
	}
	p.vsSpr(fmt.Sprintf("r6/menu/timer_as_%02d", sec/10), vsTimerDigit0X, vsTimerDigitY, 1)
	p.vsSpr(fmt.Sprintf("r6/menu/timer_as_%02d", sec%10), vsTimerDigit1X, vsTimerDigitY, 1)
	// TIME 小字画在计时球上层（否则会被 timer_base 盖住）。
	p.textOutlinedBox("TIME", vsTimerBaseX, 5, 106, 20, 14, selWhite, render.Hex(0x3a1660), 700, 1)
}
