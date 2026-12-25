package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func selectTestInBounds(t *testing.T, name string, r selectRect) {
	t.Helper()
	if r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > selectLogicalW+0.01 || r.Y+r.H > selectLogicalH+0.01 {
		t.Fatalf("%s 越界: %+v", name, r)
	}
}

// TestSelectGeometry 原版 768×1360 选曲布局几何：关键区域在界内、互不重叠、封面菜单位于封面框内。
func TestSelectGeometry(t *testing.T) {
	rects := []struct {
		name string
		r    selectRect
	}{
		{"folderBtn", selectFolderBtnRect},
		{"refresh", selectRefreshRect},
		{"tab0", selectTab0Rect},
		{"tab1", selectTab1Rect},
		{"mainPanel", selectMainPanelRect},
		{"cover", selectCoverRect},
		{"coverImg", selectCoverImgRect},
		{"decide", selectDecideRect},
		{"coverStart", selectCoverStartRect},
		{"coverEdit", selectCoverEditRect},
		{"sort", selectSortRect},
		{"filter", selectFilterRect},
		{"position", selectPositionRect},
	}
	for _, x := range rects {
		selectTestInBounds(t, x.name, x.r)
	}
	// v3.72：顶部三卡已移除；控制按钮落在底栏木纹的不透明区内，且彼此不重叠。
	prevRight := float32(-1)
	for _, b := range []selectRect{selectFolderBtnRect, selectRefreshRect, selectTab0Rect} {
		if b.Y < 1265 || b.Y+b.H > selectLogicalH || b.X <= prevRight {
			t.Fatalf("底栏按钮布局异常: %+v prevRight=%.1f", b, prevRight)
		}
		prevRight = b.X + b.W
	}
	coverBox := selectRect{44 + 8, 421 + 26, 218, 218} // 原版封面框位置（与 selectCoverRect 同域）
	_ = coverBox
	// 封面展开菜单：两个按钮完整落在封面矩形内且彼此不重叠，且不超出封面框。
	for _, r := range []selectRect{selectCoverStartRect, selectCoverEditRect} {
		if r.X < selectCoverRect.X || r.Y < selectCoverRect.Y ||
			r.X+r.W > selectCoverRect.X+selectCoverRect.W || r.Y+r.H > selectCoverRect.Y+selectCoverRect.H {
			t.Fatalf("封面菜单按钮 %+v 超出封面 %+v", r, selectCoverRect)
		}
	}
	if selectCoverStartRect.Y+selectCoverStartRect.H > selectCoverEditRect.Y {
		t.Fatalf("开始游戏/编辑谱面按钮重叠")
	}
	// 徽章不压到标题/决定按钮区域，且在面板内。
	for i := 0; i < 4; i++ {
		b := selectBadgeRect(i)
		selectTestInBounds(t, "badge", b)
		if b.Y < selectMainPanelRect.Y || b.Y+b.H > selectMainPanelRect.Y+selectMainPanelRect.H {
			t.Fatalf("徽章 %d 超出主面板: %+v", i, b)
		}
		if i > 0 && selectBadgeRect(i-1).X+selectBadgeRect(i-1).W > b.X {
			t.Fatalf("徽章 %d 与前一徽章重叠", i)
		}
	}
	// 等级跳转键 15 个在 768 内。
	last := selectLevelJumpRect(14)
	selectTestInBounds(t, "levelJump14", last)
	for i := 1; i < 15; i++ {
		if selectLevelJumpRect(i-1).X+selectLevelJumpRect(i-1).W > selectLevelJumpRect(i).X {
			t.Fatalf("等级键 %d 重叠", i)
		}
	}
	// v3.72：列优先纵向 5 行（slot/5=列，slot%5=行），行距 154，列距 328；
	// 前两列完整可见，第三列部分可见（可横向滚动露出）。
	for _, slot := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14} {
		r := selectCardSlotRect(slot, 0)
		if r.Y < selectGridY || r.Y+r.H > selectLogicalH {
			t.Fatalf("slot %d 纵向越界: %+v", slot, r)
		}
		if slot/selectGridRows < 2 && r.X+r.W > selectLogicalW+0.01 {
			t.Fatalf("slot %d 前两列应完整可见: %+v", slot, r)
		}
	}
	if r := selectCardSlotRect(10, 0); r.X != 4+2*selectCardStride || r.X+r.W <= selectLogicalW {
		t.Fatalf("第三列应部分可见: %+v", r)
	}
	if got := selectCardSlotRect(5, 0); got.X != 4+selectCardStride || got.Y != selectGridY {
		t.Fatalf("第二列位置错误: %+v", got)
	}
	if got := selectCardSlotRect(1, 100); got.X != 4-100 || got.Y != selectGridY+selectRowStride {
		t.Fatalf("第二行/scroll 偏移错误: %+v", got)
	}
	if got := selectCardSlotRect(4, 0); got.Y+got.H != 1257 {
		t.Fatalf("第 5 行底边应贴底栏上沿 1257: %+v", got)
	}
	// 命中判定边界。
	if !selectCoverRect.contains(selectCoverRect.X, selectCoverRect.Y) ||
		selectCoverRect.contains(selectCoverRect.X+selectCoverRect.W, selectCoverRect.Y) {
		t.Fatalf("selectRect.contains 边界语义错误")
	}
	for _, i := range []int{0, 4, 14} {
		r := selectLevelJumpRect(i)
		if selectLevelAt(r.X+10, r.Y+10) != i {
			t.Fatalf("等级键 %d 命中错误", i)
		}
	}
	if selectLevelAt(10, 10) != -1 {
		t.Fatalf("空白处不应命中等级键")
	}
	// v3.72 回归：所有排序键的 jump_bt_* 按钮都必须落在排序条内（流派/通关/评级等不能残留旧 y=676）。
	for mode, def := range selectJumpDefs {
		prevRight := float32(-1)
		for i := 0; i < def.count; i++ {
			r := selectJumpRect(mode, i)
			if r.Y < selectSortY || r.Y+r.H > selectSortY+52 || r.X < 0 || r.X+r.W > selectLogicalW+0.01 {
				t.Fatalf("排序键 %d 第 %d 个跳转按钮越界: %+v", mode, i, r)
			}
			if r.X < prevRight {
				t.Fatalf("排序键 %d 第 %d 个跳转按钮重叠: %+v", mode, i, r)
			}
			prevRight = r.X + r.W
		}
	}
}

// TestSelectScanRealPLYDir 扫描官方 .ply 目录：按 _b/_m/_h/_w/_wh/_s 分组，多难度合并为一首。
func TestSelectScanRealPLYDir(t *testing.T) {
	dir := `E:\000 app\RB_悠久\assets\charts`
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Skipf("样本目录不存在: %s", dir)
	}
	var songs []*selectSong
	gotDone := false
	scanSelectDir(dir, false, func() bool { return false },
		func(m selectScanMsg) {
			if m.kind == selectMsgSong && m.song != nil {
				songs = append(songs, m.song)
			}
		},
		func(m selectScanMsg) {
			if m.kind == selectMsgDone {
				gotDone = true
				if m.total <= 0 {
					t.Fatalf("total=%d", m.total)
				}
			}
		})
	if !gotDone {
		t.Fatalf("扫描未发出 Done")
	}
	if len(songs) == 0 {
		t.Fatalf("官方 ply 目录扫描结果为空")
	}
	grouped, unknownArtist, withMulti, knownLevels := 0, 0, 0, 0
	for _, so := range songs {
		if so.Title == "" || so.Kind != "ply" {
			t.Fatalf("条目不合法: %+v", so)
		}
		n := 0
		for _, h := range so.Has {
			if h {
				n++
			}
		}
		if n == 0 {
			t.Fatalf("歌曲无任何可用难度: %+v", so)
		}
		if n > 1 {
			withMulti++
		}
		if so.Artist == "unknown artist" {
			unknownArtist++
		}
		if so.Known[so.curDiff] {
			knownLevels++
		}
		if so.pathInDir(dir) {
			grouped++
		}
	}
	t.Logf("扫描 %s → %d 首（多难度 %d，等级已知 %d，unknown artist %d，目录内 %d）", dir, len(songs), withMulti, knownLevels, unknownArtist, grouped)
	if grouped != len(songs) {
		t.Fatalf("存在目录外路径的条目")
	}
	if knownLevels == 0 {
		t.Logf("警告：该目录 .ply 未解析出已知等级（可能均为无 meta 的裸谱面），界面显示 ?")
	}
}

// TestSelectScanRealRbDir 扫描 .rb 曲包目录（存在时）：应解析出真实曲名/艺术家/封面。
func TestSelectScanRealRbDir(t *testing.T) {
	cands := []string{
		`E:\下载\动感弹珠 rb 谱面_回收\RBHOT AC colette PACK`,
		`E:\下载\动感弹珠 rb 谱面\RB plus 官谱合集\官谱`,
	}
	dir := ""
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			dir = c
			break
		}
	}
	if dir == "" {
		t.Skip("无 .rb 样本目录")
	}
	var songs []*selectSong
	scanSelectDir(dir, true, func() bool { return false },
		func(m selectScanMsg) {
			if m.kind == selectMsgSong && m.song != nil {
				songs = append(songs, m.song)
			}
		}, func(m selectScanMsg) {})
	if len(songs) == 0 {
		t.Fatalf("%s 未扫描出 .rb 歌曲", dir)
	}
	rbCount, withCover := 0, 0
	for _, so := range songs {
		if so.Kind == "rb" {
			rbCount++
			if len(so.Cover) > 0 && isPNG(so.Cover) {
				withCover++
			}
		}
	}
	t.Logf("%s → %d 首（.rb %d，带 PNG 封面 %d）", dir, len(songs), rbCount, withCover)
	if rbCount == 0 {
		t.Fatalf("未解析到任何 .rb")
	}
}

func (s *selectSong) pathInDir(dir string) bool { return filepath.Dir(s.Path) == dir }
func TestSelectStateSearchScan(t *testing.T) {
	dir := `E:\000 app\RB_悠久\assets\charts`
	if _, err := os.Stat(dir); err != nil {
		t.Skip("无样本目录")
	}
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	s.root = dir
	s.recursive = false
	s.filter = -1
	a.startSelectScan()
	deadline := time.Now().Add(8 * time.Second)
	for s.scanning && time.Now().Before(deadline) {
		a.selectTick()
		time.Sleep(5 * time.Millisecond)
	}
	if s.scanning {
		t.Fatalf("扫描超时")
	}
	if len(s.songs) == 0 || len(s.order) != len(s.songs) {
		t.Fatalf("选曲列表为空或 order 未更新: songs=%d order=%d", len(s.songs), len(s.order))
	}
	if s.scanned == 0 || s.total == 0 {
		t.Fatalf("计数异常 scanned=%d total=%d", s.scanned, s.total)
	}
	// 排序/筛选
	orig := len(s.order)
	s.filter = 3
	s.rebuildOrder("")
	if len(s.order) > orig {
		t.Fatalf("筛选后条目变多")
	}
	s.filter = -1
	s.sortMode = 1
	s.rebuildOrder("")
	if len(s.order) != orig {
		t.Fatalf("取消筛选后应恢复全部: %d != %d", len(s.order), orig)
	}
	// 曲名顺应非降序
	for i := 1; i < len(s.order); i++ {
		if selectLower(s.songs[s.order[i-1]].Title) > selectLower(s.songs[s.order[i]].Title) {
			t.Fatalf("曲名排序错误 @%d", i)
		}
	}
	// 进入演示再退出应回到选曲（直接选一首 .ply，无音频）
	so := s.activeSong()
	if so == nil {
		t.Fatalf("无选中歌曲")
	}
	before := len(s.songs)
	if before == 0 {
		t.Fatalf("empty")
	}
	a.selectStartGame()
	if a.demo == nil || !a.demo.active {
		t.Fatalf("开始游戏未进入演示")
	}
	if a.editorSkin != demoSkinReflesia {
		t.Fatalf("游戏皮肤不是悠久: %v", a.editorSkin)
	}
	if s.active {
		t.Fatalf("进入演示后选曲画面应隐藏")
	}
	if !s.returnToSelect {
		t.Fatalf("returnToSelect 未置位")
	}
	a.exitDemo()
	if !s.active || s.returnToSelect {
		t.Fatalf("退出演示未回到选曲画面 active=%v ret=%v", s.active, s.returnToSelect)
	}
}

// TestSelectCoverMenuClick 点击封面展开封面菜单，点击「编辑谱面」载入 .ply 并回到编辑器。
func TestSelectCoverMenuClick(t *testing.T) {
	dir := `E:\000 app\RB_悠久\assets\charts`
	if _, err := os.Stat(dir); err != nil {
		t.Skip("无样本目录")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skip(err)
	}
	var ply string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".ply" {
			ply = filepath.Join(dir, e.Name())
			break
		}
	}
	if ply == "" {
		t.Skip("无 .ply")
	}
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	s.root = dir
	s.songs = []selectSong{{
		Path: ply, Kind: "ply", Title: "sample", Artist: "unknown artist", Bpm: 120,
		Has: [4]bool{false, false, true, false}, Known: [4]bool{false, false, true, false},
		Levels: [4]float64{0, 0, 5, 0}, curDiff: 2, PlyPaths: [4]string{"", "", ply, ""},
	}}
	s.order = []int{0}
	s.sel = 0
	s.scanning = false

	c := newCanvas(a, a.r)
	a.Render() // 画一帧确保无 panic
	box, u := selectBoxFor(c)
	toWin := func(lx, ly float32) (float32, float32) { return box.L + lx*u, box.T + ly*u }

	// 点击封面中心 → 展开
	cx, cy := toWin(selectCoverRect.X+selectCoverRect.W/2, selectCoverRect.Y+selectCoverRect.H/2)
	clickAt(a, cx, cy)
	if !s.coverOpen {
		t.Fatalf("点击封面未展开封面菜单")
	}
	for i := 0; i < 15; i++ {
		a.selectTick()
	}
	a.Render() // 展开动画中途/完成均应可绘制
	// 悬停「开始游戏」按钮
	sx, sy := toWin(selectCoverStartRect.X+selectCoverStartRect.W/2, selectCoverStartRect.Y+selectCoverStartRect.H/2)
	a.MouseMove(sx, sy)
	if !s.hoverStart {
		t.Fatalf("悬停开始游戏未命中")
	}
	// 点击「编辑谱面」→ 退出选曲并载入 .ply
	ex, ey := toWin(selectCoverEditRect.X+selectCoverEditRect.W/2, selectCoverEditRect.Y+selectCoverEditRect.H/2)
	clickAt(a, ex, ey)
	if s.active {
		t.Fatalf("编辑谱面后选曲画面应关闭")
	}
	if len(a.State.Notes) == 0 {
		t.Fatalf("编辑谱面未载入 .ply 音符")
	}
	if a.State.Difficulty != selectDiffs[2] {
		t.Fatalf("难度未切到 Hard: %q", a.State.Difficulty)
	}
}
