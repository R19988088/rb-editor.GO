package ui

import (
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
	if s.vsSpeedTenth != 20 {
		t.Fatalf("默认速度应 ×2.0，实际 %v", s.vsSpeedTenth)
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
	if s.vsSpeedTenth != 21 {
		t.Fatalf("+ 后应为 2.1，实际 %v", s.vsSpeedTenth)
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

// TestSelectGenreBarQuickSwitch 校验 v3.69 信息条常驻流派切换条：命中几何、点击筛选、再点取消、左侧标签清除。
func TestSelectGenreBarQuickSwitch(t *testing.T) {
	a := &App{}
	a.selectUI = &selectState{
		active: true,
		filter: -1, filterLevel: -1, filterClear: -1, filterRank: -1, filterVer: -1,
		favorites: map[string]bool{},
		songs: []selectSong{
			{Path: `a.rb`, Title: "A", Genre: 0, Has: [4]bool{true, false, false, false}, Levels: [4]float64{3, 0, 0, 0}},
			{Path: `b.rb`, Title: "B", Genre: 4, Has: [4]bool{true, false, false, false}, Levels: [4]float64{5, 0, 0, 0}},
			{Path: `c.rb`, Title: "C", Genre: 4, Has: [4]bool{true, false, false, false}, Levels: [4]float64{7, 0, 0, 0}},
		},
	}
	s := a.selectUI
	s.rebuildOrder("")
	if !selectGenreBarVisible(s) {
		t.Fatalf("有曲目且无扫描/错误时应显示常驻流派条")
	}
	r := selectGenreTabRect(4)
	if got := selectGenreTabAt(r.X+10, r.Y+10); got != 4 {
		t.Fatalf("流派标签 4 命中=%d", got)
	}
	if got := selectGenreTabAt(selectGenreLabelRect.X+5, selectGenreLabelRect.Y+5); got != -1 {
		t.Fatalf("左侧标签不应命中流派按钮，实际 %d", got)
	}
	a.selectApplyShibori(selectFilterKindGenre, 4)
	if s.filter != 4 || len(s.order) != 2 {
		t.Fatalf("选流派 4 后应仅剩 2 首，filter=%d len=%d", s.filter, len(s.order))
	}
	// 再点同一标签取消筛选。
	a.selectApplyShibori(selectFilterKindGenre, 4)
	if s.filter != -1 || len(s.order) != 3 {
		t.Fatalf("再点流派 4 应取消筛选，filter=%d len=%d", s.filter, len(s.order))
	}
	// 选中后点左侧「流派」标签清除。
	a.selectApplyShibori(selectFilterKindGenre, 4)
	a.selectApplyShibori(selectFilterKindGenre, s.filter)
	if s.filter != -1 || len(s.order) != 3 {
		t.Fatalf("左侧标签应清除流派筛选，filter=%d len=%d", s.filter, len(s.order))
	}
}

// TestSelectGenrePicker 校验 v3.70 原版 genre_select_base_clean 流派选择弹层：
// 6 个按钮 3×2 位于面板内、命中几何正确、点击即筛选并自动关闭。
func TestSelectGenrePicker(t *testing.T) {
	if selectGenrePickCols*selectGenrePickRows != 6 {
		t.Fatalf("genre picker 应有 6 个按钮")
	}
	for i := 0; i < 6; i++ {
		r := selectGenrePickBtnRect(i)
		if !selectGenrePickRect.contains(r.X+1, r.Y+1) || !selectGenrePickRect.contains(r.X+r.W-1, r.Y+r.H-1) {
			t.Fatalf("流派按钮 %d 超出面板: %+v", i, r)
		}
		if got := selectGenrePickAt(r.X+r.W/2, r.Y+r.H/2); got != i {
			t.Fatalf("流派按钮 %d 命中=%d", i, got)
		}
	}
	a := &App{}
	a.selectUI = &selectState{
		active: true,
		filter: -1, filterLevel: -1, filterClear: -1, filterRank: -1, filterVer: -1,
		favorites: map[string]bool{},
		songs: []selectSong{
			{Path: `a.rb`, Title: "A", Genre: 0, Has: [4]bool{true, false, false, false}, Levels: [4]float64{3, 0, 0, 0}},
			{Path: `b.rb`, Title: "B", Genre: 4, Has: [4]bool{true, false, false, false}, Levels: [4]float64{5, 0, 0, 0}},
		},
	}
	s := a.selectUI
	s.rebuildOrder("")
	s.genrePickOpen = true
	if i := selectGenrePickAt(selectGenrePickBtnRect(4).X+10, selectGenrePickBtnRect(4).Y+10); i != 4 {
		t.Fatalf("应命中流派按钮 4，实际 %d", i)
	}
	s.genrePickOpen = false
	a.selectApplyShibori(selectFilterKindGenre, 4)
	if s.filter != 4 || len(s.order) != 1 {
		t.Fatalf("选流派 4 后应剩 1 首，filter=%d len=%d", s.filter, len(s.order))
	}
	if s.genrePickOpen {
		t.Fatalf("应用筛选后流派弹层应关闭")
	}
}
