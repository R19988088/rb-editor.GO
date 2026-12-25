package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// v3.67：游戏窗口恢复官方 768×1360 纵向比例，选曲整幅显示（可视逻辑区 = 0..1360，不再裁上下空位）。
func TestSelectTrimLayout(t *testing.T) {
	// 1440×900 编辑窗口：按 768×1360 整幅等比居中（左右由整窗渐变铺满）。
	box, u := selectBoxForSize(1440, 900)
	vis := selectVisibleRect(box, u)
	if absF(vis.L-box.L) > 0.01 || absF(vis.R-box.R) > 0.01 || absF(vis.T-box.T) > 0.01 || absF(vis.B-box.B) > 0.01 {
		t.Fatalf("整幅模式下可视区应等于逻辑框: vis=%+v box=%+v", vis, box)
	}
	if absF(u-900.0/1360.0) > 1e-4 {
		t.Fatalf("缩放应按 1360 高度计算: u=%.5f want %.5f", u, 900.0/1360.0)
	}
	if absF(box.T) > 0.01 || absF(box.L-float32((1440-768*u)/2)) > 0.01 {
		t.Fatalf("逻辑框居中错误: box=%+v", box)
	}
	// 官方纵向游戏窗口 768×1360：u=1、整框贴合窗口四边。
	box2, u2 := selectBoxForSize(768, 1360)
	if absF(u2-1) > 1e-5 || absF(box2.L) > 0.01 || absF(box2.T) > 0.01 || absF(box2.R-768) > 0.01 || absF(box2.B-1360) > 0.01 {
		t.Fatalf("768×1360 应 1:1 整幅: u=%.4f box=%+v", u2, box2)
	}
	vis2 := selectVisibleRect(box2, u2)
	if absF(vis2.T) > 0.01 || absF(vis2.B-1360) > 0.01 {
		t.Fatalf("游戏窗口可视区应贴满: %.2f..%.2f", vis2.T, vis2.B)
	}
	c := &canvas{w: 768, h: 1360}
	lx, ly, ok := selectLogicalAt(c, 10, 0)
	if !ok || absF(lx-10) > 0.01 || absF(ly) > 0.01 {
		t.Fatalf("逻辑映射错误 lx=%.2f ly=%.2f ok=%v", lx, ly, ok)
	}
	if _, ly, ok := selectLogicalAt(c, 10, 1359.5); !ok || absF(ly-1359.5) > 0.01 {
		t.Fatalf("可视底边应可点击且映射到原版逻辑底部: ly=%.2f ok=%v", ly, ok)
	}
	// 卡片网格仍完整位于原版 1360 高度内（末行底边 1251）。
	last := selectCardSlotRect((3*selectGridCols)-1, 0)
	if last.Y+last.H > selectLogicalH {
		t.Fatalf("末行卡片超出画布: %.1f > %.1f", last.Y+last.H, selectLogicalH)
	}
	if selectProfileLeftRect.X+selectProfileLeftRect.W >= selectDirectoryCardRect.X {
		t.Fatalf("左信息卡与目录卡重叠")
	}
	if selectProfileRightRect.X <= selectDirectoryCardRect.X+selectDirectoryCardRect.W {
		t.Fatalf("右信息卡与目录卡重叠")
	}
	if selectProfileRightRect.X+selectProfileRightRect.W > selectLogicalW {
		t.Fatalf("右信息卡超出画布")
	}
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// v3.66：顶部左右两张信息卡从 player.txt 读取资料并正常绘制/悬停。
func TestSelectProfileCards(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "player.txt")
	if err := os.WriteFile(cfg, []byte("you_name=测试玩家\nrival_name=测试对手\nyou_shop=成都・春熙路\nrival_shop=東京・秋葉原\nyou_avatar=12\nrival_avatar=34\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RB_PLAYER_TXT", cfg)
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	if s.youName != "测试玩家" || s.rivalName != "测试对手" {
		t.Fatalf("信息卡名字未读取配置: %q %q", s.youName, s.rivalName)
	}
	if s.youShop != "成都・春熙路" || s.rivalShop != "東京・秋葉原" {
		t.Fatalf("信息卡店铺未读取配置: %q %q", s.youShop, s.rivalShop)
	}
	if s.youAvatar != 12 || s.rivalAvatar != 34 {
		t.Fatalf("信息卡头像未读取配置: %d %d", s.youAvatar, s.rivalAvatar)
	}
	if s.youLevel < 1 || s.rivalLevel < 1 || s.youSkill <= 0 || s.rivalSkill <= 0 || s.youRank < 0 || s.youRank > 7 {
		t.Fatalf("信息卡数值异常: %+v", s)
	}
	if !s.profileFresh {
		t.Fatalf("进入选曲后资料应标记为新鲜（选曲→演示沿用）")
	}
	// 悬停命中左右信息卡
	c := newCanvas(a, a.r)
	box, u := selectBoxFor(c)
	mx := box.L + (selectProfileLeftRect.X+selectProfileLeftRect.W/2)*u
	my := box.T + (selectProfileLeftRect.Y+selectProfileLeftRect.H/2)*u
	a.selectMouseMoveWin(mx, my)
	if !s.hoverYouCard || s.hoverRivalCard {
		t.Fatalf("左卡悬停失败: you=%v rival=%v", s.hoverYouCard, s.hoverRivalCard)
	}
	rx := box.L + (selectProfileRightRect.X+selectProfileRightRect.W/2)*u
	a.selectMouseMoveWin(rx, my)
	if s.hoverYouCard || !s.hoverRivalCard {
		t.Fatalf("右卡悬停失败: you=%v rival=%v", s.hoverYouCard, s.hoverRivalCard)
	}
	a.Render() // 画一帧（含两卡）无 panic
	if got := selectSkillText(3286); got != "3,286" {
		t.Fatalf("TOTAL SKILL 格式错误: %q", got)
	}
}

// v3.66：入场/弹层/重排/切换曲目动画按帧推进并回到目标值。
func TestSelectMotionAnimations(t *testing.T) {
	a := newFixTestApp(t)
	a.openSelectScreen()
	s := a.selectUI
	if s.enterT != 0 || a.screenFade <= 0 {
		t.Fatalf("入场动画未复位 enterT=%.2f fade=%.2f", s.enterT, a.screenFade)
	}
	a.selectTick()
	if s.enterT <= 0 || s.enterT >= 1 {
		t.Fatalf("入场动画未推进: %.3f", s.enterT)
	}
	for i := 0; i < 30; i++ {
		a.selectTick()
	}
	if s.enterT != 1 {
		t.Fatalf("入场动画未结束: %.3f", s.enterT)
	}
	// 全屏淡入：App.Tick 推进到 0
	for i := 0; i < 20; i++ {
		a.Tick()
	}
	if a.screenFade != 0 {
		t.Fatalf("全屏淡入未结束: %.3f", a.screenFade)
	}
	// 准备两首歌
	s.songs = []selectSong{
		{Path: "a.rb", Kind: "rb", Title: "B Song", Artist: "Z", Bpm: 150, Has: [4]bool{true, false, false, false}, Levels: [4]float64{5, 0, 0, 0}},
		{Path: "b.rb", Kind: "rb", Title: "A Song", Artist: "Y", Bpm: 120, Has: [4]bool{true, true, true, false}, Levels: [4]float64{3, 7, 9, 0}},
	}
	s.order = []int{0, 1}
	s.sel = 0
	s.scanning = false

	c := newCanvas(a, a.r)
	box, u := selectBoxFor(c)
	clickLogical := func(lx, ly float32) {
		a.selectMouseDownWin(box.L+lx*u, box.T+ly*u)
	}
	// 排序弹层：打开 → 动画推到 1；收起 → 衰减回 0；中途 Render 不 panic
	clickLogical(selectSortRect.X+10, selectSortRect.Y+10)
	if !s.sortOpen || s.sortAnim <= 0 {
		t.Fatalf("排序弹层打开/动画初值异常 open=%v anim=%.2f", s.sortOpen, s.sortAnim)
	}
	a.Render()
	a.selectTick()
	a.Render()
	for i := 0; i < 20; i++ {
		a.selectTick()
	}
	if s.sortAnim != 1 {
		t.Fatalf("排序弹层展开未完成: %.2f", s.sortAnim)
	}
	a.selectClosePopups(false)
	a.selectTick()
	a.Render()
	for i := 0; i < 20; i++ {
		a.selectTick()
	}
	if s.sortAnim != 0 || s.genreAnim != 0 {
		t.Fatalf("弹层收起动画未归零: sort=%.2f genre=%.2f", s.sortAnim, s.genreAnim)
	}
	// 筛选弹层动画
	clickLogical(selectFilterRect.X+10, selectFilterRect.Y+10)
	if !s.genreOpen || s.genreAnim <= 0 {
		t.Fatalf("筛选弹层打开/动画初值异常")
	}
	a.selectClosePopups(false)
	for i := 0; i < 20; i++ {
		a.selectTick()
	}
	if s.genreAnim != 0 {
		t.Fatalf("筛选弹层收起动画未归零: %.2f", s.genreAnim)
	}
	// 选中曲目切换：主面板/卡片高亮复位并推进到 1
	s.sel = 1
	s.mainAnim = 0
	s.selAnim = 0
	a.selectTick()
	if s.mainAnim <= 0 || s.mainAnim >= 1 || s.selAnim <= 0 || s.selAnim >= 1 {
		t.Fatalf("主面板/高亮动画未推进: main=%.2f sel=%.2f", s.mainAnim, s.selAnim)
	}
	for i := 0; i < 20; i++ {
		a.selectTick()
	}
	if s.mainAnim != 1 || s.selAnim != 1 {
		t.Fatalf("主面板/高亮动画未结束: main=%.2f sel=%.2f", s.mainAnim, s.selAnim)
	}
	// 排序变化触发网格重排动画
	s.sortMode = 0
	s.rebuildOrder("")
	if s.gridAnim != 0 {
		t.Fatalf("重排后网格动画未复位: %.2f", s.gridAnim)
	}
	for i := 0; i < 20; i++ {
		a.selectTick()
	}
	if s.gridAnim != 1 {
		t.Fatalf("网格动画未结束: %.2f", s.gridAnim)
	}
	a.Render()
}

// v3.66：启动默认进入选曲、恢复上次目录与是否递归，并把选择目录写进 settings.json。
func TestOpenSelectHomeAndPersist(t *testing.T) {
	dir := t.TempDir()
	a := newFixTestApp(t)
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	sd := defaultSettings()
	sd.Zoom = 1
	sd.SelectRoot = dir
	sd.SelectRecursive = false
	if err := os.WriteFile(settingsPath, []byte(settingsJSON(sd)), 0o644); err != nil {
		t.Fatal(err)
	}
	a.loadSettingsFrom(settingsPath)
	if a.selectRootSaved != dir || a.selectRecursiveSaved {
		t.Fatalf("设置未读入选曲目录: root=%q recursive=%v", a.selectRootSaved, a.selectRecursiveSaved)
	}
	a.OpenSelectHome()
	s := a.selectUI
	if s == nil || !s.active {
		t.Fatalf("OpenSelectHome 未进入选曲")
	}
	if s.root != dir || s.recursive {
		t.Fatalf("默认进入选曲未恢复上次目录: root=%q rec=%v", s.root, s.recursive)
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.scanning && time.Now().Before(deadline) {
		a.Tick()
		time.Sleep(5 * time.Millisecond)
	}
	if s.scanning {
		t.Fatalf("默认目录扫描超时")
	}
	if s.youName == "" || s.rivalName == "" {
		t.Fatalf("默认进入选曲未生成左右信息卡资料")
	}
	// 模拟选择目录后写盘
	a.settingsPath = settingsPath
	a.settingsOn = true
	a.lastSettings = ""
	s.root = dir
	s.recursive = true
	a.selectRootSaved = dir
	a.selectRecursiveSaved = true
	a.saveSettingsIfEnabled()
	b, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var got settingsData
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("settings.json 解析失败: %v", err)
	}
	if got.SelectRoot != dir || !got.SelectRecursive {
		t.Fatalf("settings.json 未保存选曲目录: %+v", got)
	}
}
