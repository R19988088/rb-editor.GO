package ui

import (
	"strings"
	"testing"

	"rbeditor/internal/win32"
)

// TestSelectVSFlow 校验 v3.68 悠久 GMVS 准备画面的状态与命中几何：
// 打开/关闭、JUST COLLECTION 开关、ハイスピード ±0.1（1.0–3.0 夹紧）、颜色三选一、10 张不重复贴纸。
func TestSelectVSFlow(t *testing.T) {
	a := &App{}
	a.selectUI = &selectState{active: true, songs: []selectSong{{Path: `demo.rb`, Kind: "rb", Title: "Demo", Has: [4]bool{true, true, true, false}, Levels: [4]float64{2, 5, 8, 0}, curDiff: 2}}, order: []int{0}, sel: 0}
	s := a.selectUI
	a.selectOpenVS()
	if !s.vsOpen || s.vsAnim != 0 || s.vsT != 0 {
		t.Fatalf("selectOpenVS 应打开 VS 并重置动画: open=%v anim=%v t=%v", s.vsOpen, s.vsAnim, s.vsT)
	}
	if s.vsSpeedTenth != 25 {
		t.Fatalf("默认速度应 ×2.5，实际 %v", s.vsSpeedTenth)
	}
	if s.vsTimeLeft != float32(vsTimeLimit) {
		t.Fatalf("打开 GMVS 应重置倒计时为 %v 秒，实际 %v", vsTimeLimit, s.vsTimeLeft)
	}
	if s.vsJustCol || s.vsColor != 0 {
		t.Fatalf("默认 JUST COLLECTION 应 OFF、颜色 0: just=%v color=%d", s.vsJustCol, s.vsColor)
	}

	// 点击 JUST COLLECTION → ON，再点 → OFF。
	a.selectVSMouseDown(vsJustRect.X+5, vsJustRect.Y+5)
	if !s.vsJustCol {
		t.Fatalf("点击 JUST COLLECTION 应切换为 ON")
	}
	a.selectVSMouseDown(vsJustRect.X+5, vsJustRect.Y+5)
	if s.vsJustCol {
		t.Fatalf("再次点击 JUST COLLECTION 应切换回 OFF")
	}
	// ハイスピード ±0.1，夹紧 1.0..3.0。
	a.selectVSMouseDown(vsPlusRect.X+5, vsPlusRect.Y+5)
	if s.vsSpeedTenth != 26 {
		t.Fatalf("+ 后应为 2.6，实际 %v", s.vsSpeedTenth)
	}
	for i := 0; i < 40; i++ {
		a.selectVSMouseDown(vsPlusRect.X+5, vsPlusRect.Y+5)
	}
	if s.vsSpeedTenth != 30 {
		t.Fatalf("速度上限应为 3.0，实际 %v", s.vsSpeedTenth)
	}
	for i := 0; i < 40; i++ {
		a.selectVSMouseDown(vsMinusRect.X+5, vsMinusRect.Y+5)
	}
	if s.vsSpeedTenth != 10 {
		t.Fatalf("速度下限应为 1.0，实际 %v", s.vsSpeedTenth)
	}
	// 颜色三选一。
	for i := 0; i < 3; i++ {
		r := vsColorRect(i)
		a.selectVSMouseDown(r.X+8, r.Y+8)
		if s.vsColor != i {
			t.Fatalf("点击颜色 %d 后 vsColor=%d", i, s.vsColor)
		}
		if got := selectVSHoverAt(r.X+8, r.Y+8); got != vsHoverColor+i {
			t.Fatalf("颜色 %d 悬停=%d", i, got)
		}
	}
	if got := selectVSHoverAt(vsStartRect.X+10, vsStartRect.Y+10); got != vsHoverStart {
		t.Fatalf("开始按钮悬停=%d", got)
	}
	if got := selectVSHoverAt(1, 1); got != vsHoverNone {
		t.Fatalf("空白处悬停应为 none，实际 %d", got)
	}
	// 键盘：←→ 换色，Esc 关闭。
	s.vsColor = 1
	a.selectVSKeyDown(win32.VK_RIGHT)
	if s.vsColor != 2 {
		t.Fatalf("→ 后颜色应为 2，实际 %d", s.vsColor)
	}
	a.selectVSKeyDown(win32.VK_LEFT)
	if s.vsColor != 1 {
		t.Fatalf("← 后颜色应为 1，实际 %d", s.vsColor)
	}
	a.selectVSKeyDown(win32.VK_ESCAPE)
	if s.vsOpen {
		t.Fatalf("Esc 应关闭 VS 画面")
	}

	// 10 张贴纸互不重复且稳定。
	p1 := vsStampPicks("a/b/c.rb")
	seen := map[int]bool{}
	for _, id := range p1 {
		if id < 0 || id >= 40 || seen[id] {
			t.Fatalf("贴纸选择非法或重复: %v", p1)
		}
		seen[id] = true
	}
	if p2 := vsStampPicks("a/b/c.rb"); p2 != p1 {
		t.Fatalf("同一路径贴纸应稳定: %v vs %v", p1, p2)
	}
}

// TestSelectSortBarOfficialLayout v3.75：官方 6 代底栏顺序 = 左 筛选(絞り込み) → 排序(並び替え) → 右 jump_bt_*；
// 流派按钮不再常驻在信息条上，而是排序为「流派顺」时的 jump_bt_genre_00..06（7 个彩色跳转键）。
func TestSelectSortBarOfficialLayout(t *testing.T) {
	// 筛选在左、排序在右，互不重叠且都落在排序条内。
	if !(selectFilterRect.X+selectFilterRect.W <= selectSortRect.X) {
		t.Fatalf("官方底栏应筛选在左、排序在右: filter=%+v sort=%+v", selectFilterRect, selectSortRect)
	}
	for _, r := range []selectRect{selectFilterRect, selectSortRect} {
		if r.Y < selectSortY || r.Y+r.H > selectSortY+52 || r.X < 0 || r.X+r.W > selectLogicalW {
			t.Fatalf("底栏按钮超出排序条: %+v", r)
		}
	}
	if d := selectJumpDefs[3]; d.prefix != "jump_bt_genre" || d.count != 7 {
		t.Fatalf("流派顺应对应 7 个 jump_bt_genre 跳转键: %+v", d)
	}
	// 流派顺的 7 个跳转键都在排序条内、互不重叠、不压住排序按钮。
	prevR := selectSortRect.X + selectSortRect.W
	for i := 0; i < selectJumpDefs[3].count; i++ {
		r := selectJumpRect(3, i)
		if r.X < prevR {
			t.Fatalf("流派跳转键 %d 与左侧按钮/前一键重叠: %+v (prevRight=%v)", i, r, prevR)
		}
		if r.Y < selectSortY || r.Y+r.H > selectSortY+52 || r.X+r.W > selectLogicalW+0.01 {
			t.Fatalf("流派跳转键 %d 超出排序条: %+v", i, r)
		}
		prevR = r.X + r.W
	}
}

// TestSelectGenreJumpAndInfoText v3.75：流派顺下点击彩色流派键 = 跳到该流派第一首（不是筛选），
// 底部信息条恢复原版提示对话（默认显示「再次点击已选中的乐曲面板，即可更改游玩难度。」）。
func TestSelectGenreJumpAndInfoText(t *testing.T) {
	a := &App{}
	a.selectUI = &selectState{
		active: true,
		filter: -1, filterLevel: -1, filterClear: -1, filterRank: -1, filterVer: -1,
		favorites: map[string]bool{},
		songs: []selectSong{
			{Path: `a.rb`, Title: "A", Genre: 0, Has: [4]bool{true, false, false, false}, Known: [4]bool{true, false, false, false}, Levels: [4]float64{3, 0, 0, 0}},
			{Path: `b.rb`, Title: "B", Genre: 4, Has: [4]bool{true, false, false, false}, Known: [4]bool{true, false, false, false}, Levels: [4]float64{5, 0, 0, 0}},
			{Path: `c.rb`, Title: "C", Genre: 4, Has: [4]bool{true, false, false, false}, Known: [4]bool{true, false, false, false}, Levels: [4]float64{7, 0, 0, 0}},
		},
	}
	s := a.selectUI
	s.sortMode = 3 // 流派顺
	s.rebuildOrder("")
	if len(s.order) != 3 {
		t.Fatalf("流派顺不应筛掉曲目: %v", s.order)
	}
	// 点流派跳转键 4（东方改编）→ 选中该流派第一首（同流派内等级降序 → C），列表不缩小、filter 不变。
	if !a.selectJumpBy(3, 4) {
		t.Fatalf("流派跳转键 4 应命中")
	}
	if so := a.selectActiveSong(); so == nil || so.Genre != 4 || so.Title != "C" {
		t.Fatalf("流派跳转结果错误: %+v", so)
	}
	if s.filter != -1 || len(s.order) != 3 {
		t.Fatalf("流派跳转不应改筛选: filter=%d len=%d", s.filter, len(s.order))
	}
	// 底部提示条：原版对话（默认）。
	p := &selectPaint{s: s}
	want := "再次点击已选中的乐曲面板，即可更改游玩难度。"
	if got := p.infoText(); got != want {
		t.Fatalf("底部原版提示对话错误: got %q want %q", got, want)
	}
	// 展开封面菜单时给出操作提示；无曲目时提示选择目录。
	s.coverOpen = true
	if got := p.infoText(); got != "请选择「开始游戏」进入演奏，或选择「编辑谱面」在编辑器中打开。" {
		t.Fatalf("封面菜单提示错误: %q", got)
	}
	s.coverOpen = false
	s.songs, s.order = nil, nil
	if got := p.infoText(); !strings.Contains(got, "选择歌曲目录") {
		t.Fatalf("空曲库应提示选择目录: %q", got)
	}
}

// TestSelectRetapSelectedCardCyclesDifficulty v3.75：再次点击已选中的乐曲面板（卡片）→
// 按 BASIC→MEDIUM→HARD→SPECIAL 循环切换到下一个可用难度（官方 info_text_01 逻辑），不再误弹封面菜单。
func TestSelectRetapSelectedCardCyclesDifficulty(t *testing.T) {
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	s.songs = []selectSong{
		{Path: "a.rb", Kind: "rb", Title: "A", Has: [4]bool{true, true, true, true}, Levels: [4]float64{3, 6, 9, 10}, curDiff: 0},
	}
	s.order = []int{0}
	s.sel = 0
	s.scanning = false
	retap := func() {
		s.dragging = true
		s.dragMoved = false
		s.pressCard = s.sel
		a.selectMouseUpWin(0, 0)
	}
	retap()
	if s.songs[0].curDiff != 1 {
		t.Fatalf("第一次再点选中卡应切到 MEDIUM(1)，实际 %d", s.songs[0].curDiff)
	}
	retap()
	if s.songs[0].curDiff != 2 {
		t.Fatalf("第二次再点应切到 HARD(2)，实际 %d", s.songs[0].curDiff)
	}
	retap()
	if s.songs[0].curDiff != 3 {
		t.Fatalf("第三次再点应切到 SPECIAL(3)，实际 %d", s.songs[0].curDiff)
	}
	retap()
	if s.songs[0].curDiff != 0 {
		t.Fatalf("第四次再点应循环回 BASIC(0)，实际 %d", s.songs[0].curDiff)
	}
	if s.coverOpen {
		t.Fatalf("再点选中卡切难度不应展开封面菜单")
	}
	// 不存在的难度要跳过：只有 BASIC + HARD 时 0 → 2 → 0。
	s.songs[0].Has = [4]bool{true, false, true, false}
	s.songs[0].curDiff = 0
	retap()
	if s.songs[0].curDiff != 2 {
		t.Fatalf("应跳过不存在的 MEDIUM 切到 HARD，实际 %d", s.songs[0].curDiff)
	}
	retap()
	if s.songs[0].curDiff != 0 {
		t.Fatalf("再点应跳过不存在的 SPECIAL 回到 BASIC，实际 %d", s.songs[0].curDiff)
	}
}
