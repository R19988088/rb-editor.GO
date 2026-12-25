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
	vsJustRect  = selectRect{573, 592, 102, 32}
	vsMinusRect = selectRect{523, 695, 50, 50}
	vsPlusRect  = selectRect{673, 695, 50, 50}
)

var (
	vsTimerBaseX   = float32(654)
	vsTimerBaseY   = float32(3)
	vsTimerDigit0X = float32(667)
	vsTimerDigit1X = float32(695)
	vsTimerDigitY  = float32(25)
)

func vsColorRect(i int) selectRect {
	return selectRect{521 + float32(i)*71.5, 813, 64, 64}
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
	p := &selectPaint{a: a, c: c, box: box, u: u, s: s, alpha: 1}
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
	p.vsSpr("rfui/gmvs_stamp_base", 10, 898, 1)
	picks := vsStampPicks(path)
	for i, id := range picks {
		col, row := i%5, i/5
		x := float32(64 + col*136)
		y := float32(960 + row*146)
		p.vsSpr(fmt.Sprintf("rfui/gmvs_stamp_icon_%02d", id), x, y, 1)
	}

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

		// 名字 / 店铺 / 身份（SHOP & NAME 区）。
		name, shop, lv := s.youName, s.youShop, s.youLevel
		if side == 1 {
			name, shop, lv = s.rivalName, s.rivalShop, s.rivalLevel
		}
		p.textBox(p.shrinkText(shop, 11, 152, 600), bx+24, by+319, 160, 18, 11, render.Hex(0x6b4a2a), 600, 0, 1)
		p.textBox(p.shrinkText(name, 12.5, 152, 700), bx+24, by+338, 160, 20, 12.5, selInk, 700, 0, 1)
		p.textBox(fmt.Sprintf("Lv.%d  %s", lv, map[int]string{0: "プレイヤー", 1: "CPU"}[side]), bx+24, by+372, 160, 18, 10.5, selInkSoft, 500, 0, 1)

		// GRADE 宝石 + CLASS 段位图（gmvs_class_00..14）。
		gx, gy := bx+258, by+291
		p.roundRect(gx, gy, 80, 80, 36, rgba(255, 245, 214, 0.85))
		p.roundRect(gx+18, gy+16, 44, 48, 22, render.Hex(0xe2304a))
		p.roundRect(gx+30, gy+24, 14, 18, 7, rgba(255, 255, 255, 0.55))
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

	// 4) 主面板 748×392 @ (11,513)。
	p.vsSpr("rfui/gmvs_main_base", 11, 513, 1)
	p.vsSpr("rfui/gmvs_main_kazari_ball_b", 22, 522, 1)
	p.vsSpr("rfui/gmvs_main_kazari_ball_b", 732, 877, 1)
	p.vsSpr("rfui/gmvs_main_mj_base_b", 44, 599, 1)
	if so != nil {
		p.drawCoverImage(so, 47, 602, 212, 212)
		p.textBox(p.shrinkText(so.Title, 19, 206, 700), 280, 557, 208, 26, 19, render.Hex(0x5a2d8f), 700, 0, 1)
		p.textBox(p.shrinkText(so.Artist, 14.5, 206, 600), 280, 607, 208, 24, 14.5, render.Hex(0xa52473), 600, 0, 1)
		dif := so.curDiff
		if dif < 0 || dif > 3 {
			dif = 0
		}
		key := selectDiffKeys[dif]
		p.vsSpr("rfui/gmvs_main_dif_"+key, 279, 691, 1)
		p.vsSpr("rfui/gmvs_main_dif_select", 409, 644, 1)
		lv := int(so.Levels[dif]+0.5) - 1
		if lv < 0 {
			lv = 0
		}
		if lv > 14 {
			lv = 14
		}
		p.vsSpr(fmt.Sprintf("rfui/gmvs_main_difas_%s_%02d", key, lv), 409+21, 644+15, 1)
	}

	// 开始按钮：底板 + 阴影 + 60 帧脉冲光 + 文字图；悬停加亮边。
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
	p.vsSpr("rfui/gmvs_main_skip_bt_text", 291, 814, 1)

	// 5) 右列：JUST COLLECTION / ハイスピード / カラーセレクト。
	p.vsSpr("rfui/gmvs_justcol_bt_sdw", 570, 589, 1)
	justAsset := "rfui/gmvs_justcol_bt_01" // 00=ON 紫，01=OFF 蓝（默认 OFF）
	if s.vsJustCol {
		justAsset = "rfui/gmvs_justcol_bt_00"
	}
	if s.vsHover == vsHoverJust {
		p.roundBorder(571, 590, 106, 36, 6, 2, rgba(0, 0, 0, 0), rgba(255, 255, 255, 0.9))
	}
	p.vsSpr(justAsset, 573, 592, 1)

	if s.vsHover == vsHoverMinus {
		p.roundBorder(523, 695, 50, 50, 10, 2, rgba(0, 0, 0, 0), rgba(255, 255, 255, 0.9))
	}
	// v3.70：接入原版 gmvs_hspeed_bt_sdw 按钮阴影（官方 AFP：减 @529,701 / 加 @679,701）。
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
	// ×2.3 数字使用官方 gmvs_hspeed_as_00..09（22×26），小数点用文字绘制。
	spdCol := render.Hex(0x5c2f12)
	p.textBox("×", 586, 708, 20, 26, 22, spdCol, 700, 1, 1)
	p.vsSpr(fmt.Sprintf("rfui/gmvs_hspeed_as_%02d", (tenths/10)%10), 608, 708, 1)
	p.textBox(".", 629, 706, 8, 26, 22, spdCol, 700, 1, 1)
	p.vsSpr(fmt.Sprintf("rfui/gmvs_hspeed_as_%02d", tenths%10), 638, 708, 1)

	p.vsSpr("rfui/gmvs_color_base", 510, 755, 1)
	for i := 0; i < 3; i++ {
		r := vsColorRect(i)
		if s.vsHover == vsHoverColor+i {
			p.roundBorder(r.X-2, r.Y-2, 68, 68, 34, 2, rgba(0, 0, 0, 0), rgba(255, 240, 180, 0.9))
		}
		if s.vsColor == i {
			// v3.70：选中态使用原版 gmvs_color_select_00 桃红选中环 + 01 高光圈加法提亮。
			p.vsSpr("rfui/gmvs_color_select_00", r.X, r.Y, 1)
			p.c.r.SetAdditive(true)
			p.vsSpr("rfui/gmvs_color_select_01", r.X, r.Y, 0.42)
			p.c.r.SetAdditive(false)
		}
	}

	// 6) v3.69 官方公共菜单框：顶部木纹横幅 + 右上倒计时球、底部木纹底栏（素材 770 宽，左右各出 1px）。
	p.vsSpr("r6/menu/menu_under_base", -1, 1360-130, 1)
	p.vsSpr("r6/menu/menu_up_base", -1, 0, 1)
	// v3.70：倒计时球完整层叠（timer_base_eff 118×118 紫晕底 + timer_base 106×106 + 56 帧 gmvs_time_eff 星屑加法）。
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
}
