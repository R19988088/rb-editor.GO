package ui

import (
	"testing"
)

// v3.67：选曲顶部 DIFFICULTY 徽章仍是「选择当前曲目难度」（不改列表筛选）；
// 筛选弹层改为原版 6 流派筛选（genre_select_bt_00..05），再点同一流派取消筛选。
func TestSelectDifficultyVsGenreFilter(t *testing.T) {
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	s.songs = []selectSong{
		{Path: "a.rb", Kind: "rb", Title: "A", Artist: "x", Has: [4]bool{true, true, true, false}, Levels: [4]float64{3, 6, 9, 0}, Genre: 0, curDiff: 1},
		{Path: "b.rb", Kind: "rb", Title: "B", Artist: "y", Has: [4]bool{true, true, true, false}, Levels: [4]float64{4, 7, 10, 0}, Genre: 4, curDiff: 1},
		{Path: "c.rb", Kind: "rb", Title: "C", Artist: "z", Has: [4]bool{true, true, false, false}, Levels: [4]float64{2, 5, 0, 0}, Genre: 5, curDiff: 1},
	}
	s.order = []int{0, 1, 2}
	s.sel = 0
	s.scanning = false
	s.filter = -1

	// 点击难度徽章 Hard（2）：只切当前曲难度，不筛掉任何曲目。
	if d := s.badgeAt(selectBadgeRect(2).X+10, selectBadgeRect(2).Y+10); d != 2 {
		t.Fatalf("难度徽章命中错误: %d", d)
	}
	a.selectSelectDiff(2)
	if s.songs[0].curDiff != 2 {
		t.Fatalf("点击难度未切换当前曲难度: %d", s.songs[0].curDiff)
	}
	if len(s.order) != 3 || s.filter != -1 {
		t.Fatalf("选择难度不应筛选列表: order=%v filter=%d", s.order, s.filter)
	}

	// 流派筛选：选「东方改编」(4) → 只剩 B；再选同流派 → 取消筛选恢复全部。
	a.selectApplyFilter(4)
	if s.filter != 4 || len(s.order) != 1 || s.order[0] != 1 {
		t.Fatalf("流派筛选错误: filter=%d order=%v", s.filter, s.order)
	}
	a.selectApplyFilter(4)
	if s.filter != -1 || len(s.order) != 3 {
		t.Fatalf("再点同一流派应取消筛选: filter=%d order=%v", s.filter, s.order)
	}
	// 7 个流派按钮集中在 shibori 弹层，不存在“筛选难度”的 Basic/Medium/Hard。
	if len(selectGenreLabels) != 7 || selectGenreLabels[0] != "J-POP & 动漫" || selectGenreLabels[5] != "VOCALOID" || selectGenreLabels[6] != "ひなビタ♪" {
		t.Fatalf("流派标签应为原版 7 流派: %v", selectGenreLabels)
	}
	if len(selectSortModes) != 8 || selectSortModes[3].label != "流派顺" || selectSortModes[4].label != "通关类型顺" {
		t.Fatalf("排序项应为原版 8 项: %+v", selectSortModes)
	}
}

// v3.67：独立游戏窗口模式下「编辑谱面」另起编辑器进程，当前游戏窗口留在选曲。
func TestSelectEditChartSpawnsStandaloneWindow(t *testing.T) {
	a := newFixTestApp(t)
	a.openSelectScreen()
	a.EnableStandaloneGameWindow()
	s := a.selectUI
	s.songs = []selectSong{{Path: `E:\charts\demo.rb`, Kind: "rb", Title: "Demo", Artist: "x", Has: [4]bool{true, true, true, false}, Levels: [4]float64{1, 2, 3, 0}, curDiff: 2}}
	s.order = []int{0}
	s.sel = 0
	s.scanning = false
	var gotPath string
	gotDiff := -99
	a.spawnEditor = func(path string, diff int) error {
		gotPath, gotDiff = path, diff
		return nil
	}
	a.selectEditChart()
	if gotPath != `E:\charts\demo.rb` || gotDiff != 2 {
		t.Fatalf("未按当前歌曲/难度启动编辑器: path=%q diff=%d", gotPath, gotDiff)
	}
	if !s.active || a.demo != nil {
		t.Fatalf("游戏窗口不应离开选曲或进入编辑器内联布局: active=%v demo=%v", s.active, a.demo)
	}
	if s.coverOpen {
		t.Fatalf("启动后应收起封面菜单")
	}
}

// v3.67：编辑器窗口点「选曲」另起独立游戏窗口（不把编辑器窗口切成选曲）；
// 独立游戏窗口在选曲根层按 Esc 直接退出窗口（不落回编辑器）。
func TestSelectEntrySpawnsGameWindowAndEscQuits(t *testing.T) {
	a := newFixTestApp(t)
	a.openSelectScreen()
	spawned := false
	a.SetHostCallbacks(func() error { spawned = true; return nil }, nil)
	// 模拟“编辑器窗口里的选曲入口”：非 standalone + 当前不在选曲。
	a.standaloneGameWindow = false
	a.selectUI.active = false
	a.openSelectEntry()
	if !spawned || a.selectUI.active {
		t.Fatalf("编辑器选曲入口应另起游戏窗口: spawned=%v active=%v", spawned, a.selectUI.active)
	}
	// 独立游戏窗口：Esc（exitSelectScreen）走退出回调。
	a.EnableStandaloneGameWindow()
	a.selectUI.active = true
	quit := false
	a.SetHostCallbacks(nil, func() { quit = true })
	a.exitSelectScreen()
	if !quit {
		t.Fatalf("独立游戏窗口选曲根层按 Esc 应退出窗口")
	}
}

// v3.67：官方 768×1360 纵向游戏窗口下，悠久演示进入官方全屏布局（场地/框体/结算铺满整窗），
// 横向编辑器演示与经典皮肤保持原布局。
func TestDemoOfficialPortraitLayout(t *testing.T) {
	c := &canvas{w: 768, h: 1360}
	L := demoLayoutAtMode(c, false, true)
	if !L.official {
		t.Fatalf("768×1360 悠久应进入官方全屏布局")
	}
	if L.areaTop != 0 || L.areaBot != 1360 || L.topH != 0 {
		t.Fatalf("官方全屏应去掉顶栏/底栏: top=%.1f area=%.1f..%.1f", L.topH, L.areaTop, L.areaBot)
	}
	if L.courtR.boxL != 0 || L.courtR.boxT != 0 || L.courtR.boxR != 768 || L.courtR.boxB != 1360 {
		t.Fatalf("场地应铺满整窗: %.1f,%.1f..%.1f,%.1f", L.courtR.boxL, L.courtR.boxT, L.courtR.boxR, L.courtR.boxB)
	}
	if L.progHit.h() > 0 {
		t.Fatalf("官方全屏不应有自定义进度条命中区")
	}
	if L.menuBtn.w() <= 0 || L.pauseBtn.h() > 0 || L.exitBtn.h() > 0 {
		t.Fatalf("官方全屏应只有悬浮菜单入口: menu=%+v pause=%+v exit=%+v", L.menuBtn, L.pauseBtn, L.exitBtn)
	}
	// 悬浮控制面板位于窗口内、居中且包含难度/速度/重新开始/玩法/框体按钮。
	a := newFixTestApp(t)
	CL := a.demoCtrlLayout(c)
	if CL.diffBtns[0].L < 0 || CL.diffBtns[1].R > 768 || CL.spdTrack.h() <= 0 || CL.restartBtn.h() <= 0 || CL.howtoBtn.h() <= 0 || CL.frameStyleBtn.h() <= 0 {
		t.Fatalf("官方全屏悬浮面板几何异常: diff=%v spd=%+v restart=%+v howto=%+v frame=%+v", CL.diffBtns, CL.spdTrack, CL.restartBtn, CL.howtoBtn, CL.frameStyleBtn)
	}
	if absF((CL.diffBtns[0].L+CL.diffBtns[1].R)/2-384) > 1 {
		t.Fatalf("悬浮面板未水平居中: %.1f", (CL.diffBtns[0].L+CL.diffBtns[1].R)/2)
	}

	// 经典皮肤纵向窗口 / 悠久横向编辑器窗口都不应进入官方全屏。
	if Lc := demoLayoutAtMode(c, false, false); Lc.official {
		t.Fatalf("经典皮肤不应进入官方全屏模式")
	}
	if Ll := demoLayoutAtMode(&canvas{w: 1440, h: 900}, false, true); Ll.official {
		t.Fatalf("横向编辑器演示不应进入官方全屏模式")
	}
}

// v3.67：流派识别的保守兜底（.rb info 无流派字段）：明显东方/VOCALOID 关键词命中，其余归 0。
func TestSelectGenreFromMeta(t *testing.T) {
	cases := []struct {
		title, artist string
		want          int
	}{
		{"千年ノ理", "猫叉Master", 4},
		{"Help me, ERINNNNNN!!", "COOL&CREATE", 4},
		{"初音ミクの消失", "cosMo＠暴走P", 5},
		{"Unknown Song", "someone", 0},
	}
	for _, tc := range cases {
		if got := selectGenreFromMeta(tc.title, tc.artist); got != tc.want {
			t.Fatalf("selectGenreFromMeta(%q,%q)=%d want %d", tc.title, tc.artist, got, tc.want)
		}
	}
}
