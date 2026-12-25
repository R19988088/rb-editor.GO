package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// TestV20ChartDefaultOffsetZero 6 代 v20 谱面默认 offset=0；5 代旧包保持默认 1500。
func TestV20ChartDefaultOffsetZero(t *testing.T) {
	v20 := `E:\下载\动感弹珠 rb 谱面\悠久还原\7 Colors.rb`
	if data, err := os.ReadFile(v20); err == nil {
		p, err := rb.LoadRbPackage(data)
		if err == nil && len(p.Charts) > 0 {
			for d, rc := range p.Charts {
				if rc == nil || rc.Version != 20 {
					continue
				}
				c := chartFromRbChart(rc, 1)
				if got := chart.ChartOffset(c); got != 0 {
					t.Fatalf("v20 难度 %v 默认 offset got %v want 0", d, got)
				}
				break
			}
		}
	}
	v11 := `E:\下载\动感弹珠 rb 谱面_回收\RBHOT AC colette PACK\7 Colors.rb`
	if data, err := os.ReadFile(v11); err == nil {
		p, err := rb.LoadRbPackage(data)
		if err == nil && len(p.Charts) > 0 {
			for d, rc := range p.Charts {
				if rc == nil {
					continue
				}
				c := chartFromRbChart(rc, 1)
				if rc.Version < 20 {
					if got := chart.ChartOffset(c); got != chart.DefaultOffsetMS {
						t.Fatalf("5 代难度 %v 默认 offset got %v want %v", d, got, chart.DefaultOffsetMS)
					}
					break
				}
			}
		}
	}
}

// TestV20ImportOffsetZero 导入 .rb 后编辑器谱面 offset 直接是 0（悠久谱面音频不再比谱面早 1.5s）。
func TestV20ImportOffsetZero(t *testing.T) {
	path := `E:\下载\动感弹珠 rb 谱面\悠久还原\7 Colors.rb`
	if _, err := os.Stat(path); err != nil {
		t.Skip("无悠久还原样包")
	}
	a := newFixTestApp(t)
	if err := a.OpenPath(path); err != nil {
		t.Fatalf("OpenPath: %v", err)
	}
	cur := a.diffStore[a.State.Difficulty]
	if got := chart.ChartOffset(&chart.ChartData{OffsetMS: &cur.OffsetMS}); got != 0 {
		t.Fatalf("导入 v20 后当前难度 offset got %v want 0", got)
	}
}

func TestDemoProfileConfigParse(t *testing.T) {
	raw := "\ufeff# 注释\n玩家名＝悠久旅行者\r\nyou_shop: 成都・春熙路\nrival_name=星屑对手\nrival_shop：大阪・梅田\n玩家头像=7\nrival_avatar=random\n"
	p := parseDemoProfileConfig(raw)
	if p.YouName != "悠久旅行者" || p.YouShop != "成都・春熙路" || p.RivalName != "星屑对手" || p.RivalShop != "大阪・梅田" {
		t.Fatalf("解析结果错误: %+v", p)
	}
	if p.YouAvatar != 7 || p.RivalAvatar != -1 {
		t.Fatalf("头像解析错误: %+v", p)
	}
	if got := demoProfileParseAvatar("characard_s_085.png"); got != 85 {
		t.Fatalf("路径头像解析 got %d", got)
	}
	if got := demoProfileParseAvatar("999"); got != -1 {
		t.Fatalf("越界头像应回 -1，got %d", got)
	}
}

func TestDemoProfileApplyFromFile(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "player.txt")
	content := "you_name=小悠\nrival_name=小久\nyou_shop=成都店\nrival_shop=重庆店\nyou_avatar=3\nrival_avatar=3\n"
	if err := os.WriteFile(cfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RB_PLAYER_TXT", cfg)
	a := newFixTestApp(t)
	a.pickDemoAvatars()
	if a.demoYouName != "小悠" || a.demoRivalName != "小久" || a.demoYouShop != "成都店" || a.demoRivalShop != "重庆店" {
		t.Fatalf("应用配置错误: you=%q/%q rival=%q/%q", a.demoYouName, a.demoYouShop, a.demoRivalName, a.demoRivalShop)
	}
	if a.demoAvatarYou != 3 || a.demoAvatarRival != 3 {
		t.Fatalf("固定头像错误: %d %d", a.demoAvatarYou, a.demoAvatarRival)
	}
	// 清除环境变量后恢复随机，名字/店铺/头像都应合法。
	t.Setenv("RB_PLAYER_TXT", filepath.Join(dir, "not-exist.txt"))
	a.pickDemoAvatars()
	if a.demoYouName == "" || a.demoRivalName == "" || a.demoYouShop == "" || a.demoRivalShop == "" {
		t.Fatalf("随机资料为空")
	}
	if a.demoAvatarYou < 0 || a.demoAvatarYou >= demoRFAvatarCount || a.demoAvatarRival < 0 || a.demoAvatarRival >= demoRFAvatarCount {
		t.Fatalf("随机头像越界: %d %d", a.demoAvatarYou, a.demoAvatarRival)
	}
}

// TestSelectSortGenrePopups 排序/筛选改为原版弹层：点按钮打开弹层，点选项应用并关闭。
func TestSelectSortGenrePopups(t *testing.T) {
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	s.songs = []selectSong{
		{Path: "a.rb", Kind: "rb", Title: "B Song", Artist: "Z", Bpm: 150, Genre: 0, Has: [4]bool{true, false, false, false}, Levels: [4]float64{5, 0, 0, 0}},
		{Path: "b.rb", Kind: "rb", Title: "A Song", Artist: "Y", Bpm: 120, Genre: 4, Has: [4]bool{true, true, true, false}, Levels: [4]float64{3, 7, 9, 0}},
	}
	s.order = []int{0, 1}
	s.sel = 0
	s.scanning = false
	s.avatar = 42

	c := newCanvas(a, a.r)
	a.Render() // 画一帧（含随机头像）确保无 panic
	box, u := selectBoxFor(c)
	toWin := func(lx, ly float32) (float32, float32) { return box.L + lx*u, box.T + ly*u }

	x, y := toWin(selectSortRect.X+10, selectSortRect.Y+10)
	a.selectMouseDownWin(x, y)
	if !s.sortOpen || s.genreOpen {
		t.Fatalf("点排序未打开排序弹层: sort=%v genre=%v", s.sortOpen, s.genreOpen)
	}
	a.Render()
	// 点第 2 行「曲名顺」
	r := selectSortRowRect(1)
	x, y = toWin(r.X+r.W/2, r.Y+r.H/2)
	a.selectMouseDownWin(x, y)
	if s.sortOpen || s.sortMode != 1 {
		t.Fatalf("选择曲名顺失败: open=%v mode=%d", s.sortOpen, s.sortMode)
	}
	if s.order[0] != 1 {
		t.Fatalf("曲名排序结果错误: %v", s.order)
	}
	// 打开流派筛选弹层并选「东方改编」(index 4 → filter=4)
	x, y = toWin(selectFilterRect.X+10, selectFilterRect.Y+10)
	a.selectMouseDownWin(x, y)
	if !s.genreOpen || s.sortOpen {
		t.Fatalf("点筛选未打开筛选弹层")
	}
	a.Render()
	r = selectGenreBtnRect(4)
	x, y = toWin(r.X+r.W/2, r.Y+r.H/2)
	a.selectMouseDownWin(x, y)
	if s.genreOpen || s.filter != 4 {
		t.Fatalf("筛选 东方改编 失败: open=%v filter=%d", s.genreOpen, s.filter)
	}
	if len(s.order) != 1 || s.order[0] != 1 {
		t.Fatalf("流派筛选结果错误: %v", s.order)
	}
	// 再点一次同一个流派 = 取消筛选（回到全部）。
	x, y = toWin(selectFilterRect.X+10, selectFilterRect.Y+10)
	a.selectMouseDownWin(x, y)
	a.Render()
	r = selectGenreBtnRect(4)
	x, y = toWin(r.X+r.W/2, r.Y+r.H/2)
	a.selectMouseDownWin(x, y)
	if s.filter != -1 || len(s.order) != 2 {
		t.Fatalf("再点已选流派应取消筛选: filter=%d order=%v", s.filter, s.order)
	}
	// 流派顺排序：按 Genre 升序（东方改编在 J-POP 后）。
	s.sortMode = 3
	s.rebuildOrder("")
	if len(s.order) != 2 || s.order[0] != 0 || s.order[1] != 1 {
		t.Fatalf("流派排序错误: %v", s.order)
	}
}

// TestSelectPreviewPrefetch 选中 .rb 后后台提取/解码 pre 并缓存（无设备时也能验证解码结果）。
func TestSelectPreviewPrefetch(t *testing.T) {
	path := `E:\下载\动感弹珠 rb 谱面\悠久还原\7 Colors.rb`
	if _, err := os.Stat(path); err != nil {
		t.Skip("无悠久还原样包")
	}
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	s.songs = []selectSong{{Path: path, Kind: "rb", Title: "7 Colors", Artist: "kors k", Bpm: 158, Has: [4]bool{true, true, false, false}}}
	s.order = []int{0}
	s.sel = 0
	s.preTarget = ""
	a.selectRequestPreview()
	if s.preTarget != path {
		t.Fatalf("preTarget=%q want %q", s.preTarget, path)
	}
	s.preDue = time.Now().Add(-time.Millisecond)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		a.selectTickPreview()
		if s.preCachePath == path && len(s.preCachePCM) > 0 && s.preCacheRate > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("预览解码超时: cache=%q busy=%v", s.preCachePath, s.preBusy)
}
