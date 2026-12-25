package ui

import (
	"errors"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"rbeditor/internal/rb"
	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

// v3.72：顶部三张信息卡（歌曲目录 / 玩家 / 对手）整体移除，原位置交给原版 menu_up_base 顶栏
//（木纹 + 米色铭牌 + 右上计时球，不透明高度 86，计时球伸到 y≈150）。
// 下面的主面板 / 排序条 / 信息条 / 位置条整体上移，曲目网格由 3 行扩到 5 行，底部补回
// menu_under_base 木纹底栏（选择歌曲目录 / 刷新 / 子目录切换 + 提示语）。
//
//	 y=0..86      menu_up_base（MUSIC SELECT / ROUND 1ST / TIME 40）
//	 y=86..356    主面板 752×270
//	 y=356..408   排序条 768×52
//	 y=409..457   信息条 / 常驻流派条 738×48
//	 y=457..483   位置条 754×26
//	 y=485..1257  曲目网格 3 列 × 5 行（步进 154）
//	 y=1230..1360 menu_under_base 底栏
//
// 与原版 / RB_悠久 相同的 768×1360 逻辑布局。
// 用户手动选择歌曲目录（底栏左一按钮）后自动扫描其中 .rb / .rbproj / .ply（后台进行，边扫边显示）。

const (
	selectLogicalW = 768.0
	selectLogicalH = 1360.0

	selectTrimTop    = 0.0
	selectTrimBottom = 1360.0

	selectCardW      = 326.0
	selectCardH      = 156.0
	selectCardStride = 328.0
	selectRowStride  = 154.0
	// v3.72：每列 5 行（原 3 行），列优先 snake 排布；selectGridCols 名称保留为历史别名 = 每列行数。
	selectGridRows = 5
	selectGridCols = selectGridRows

	// 纵向基准（v3.72 去掉顶部卡片后的新布局）
	selectTopBarH = float32(86)  // menu_up_base 木纹栏不透明下沿
	selectMainY   = float32(86)  // 主面板顶
	selectSortY   = float32(356) // 排序/筛选跳转条顶
	selectInfoY   = float32(409) // info_base 提示条顶（48 高，原版对话提示）
	selectPosY    = float32(457) // position_base 顶（26 高）
	selectGridY   = float32(485) // 网格首行顶（5 行末行底 1257，底栏不透明起始 1265）
)

type selectRect struct{ X, Y, W, H float32 }

func (r selectRect) contains(x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// ── 原版布局几何（逻辑 768×1360 坐标） ───────────────────────────────────────

var (
	// v3.72：顶部三张信息卡与好友切换条/页签全部移除，控制移到原版底栏（menu_under_base）。
	// 底栏按钮热区（逻辑坐标；绘制在木纹底栏 y=1272..1318 内）：
	selectFolderBtnRect = selectRect{24, 1268, 214, 50} // 选择歌曲目录（原版目录条左段）
	selectRefreshRect   = selectRect{368, 1270, 46, 46} // 刷新曲库（原版目录条右端绿色圆钮）
	selectTab0Rect      = selectRect{242, 1268, 120, 50} // 子目录递归开关（包含子目录 / 仅当前目录）
	selectTab1Rect      = selectTab0Rect

	// v3.72：顶部三卡已移除；以下空矩形只让旧的未调用绘制函数保持可编译，命中检测不再引用。
	selectDirectoryCardRect = selectRect{}
	selectProfileLeftRect   = selectRect{}
	selectProfileRightRect  = selectRect{}
	selectSkillBarRect      = selectRect{}

	selectMainPanelRect = selectRect{8, selectMainY, 752, 270}
	selectCoverRect     = selectRect{44, selectMainY + 26, 218, 218}
	selectCoverImgRect  = selectRect{47, selectMainY + 29, 212, 212}
	selectDecideRect    = selectRect{504, selectMainY + 162, 240, 90}

	// 封面展开后的操作菜单（位于封面框内，不改变原版布局）
	selectCoverStartRect = selectRect{59, selectMainY + 61, 188, 64}
	selectCoverEditRect  = selectRect{59, selectMainY + 141, 188, 64}

	// 排序条（原 y=665 → 上移 309）：官方 6 代底栏从左到右是 絞り込み(筛选) → 並び替え(排序) → jump_bt_* 跳转键。
	// v3.75：修正此前与官方相反的左右顺序（排序在左、筛选在右）。
	selectFilterRect = selectRect{4, selectSortY + 6, 100, 40}
	selectSortRect   = selectRect{118, selectSortY + 7, 94, 40}
	selectJumpX0     = float32(222)
	selectJumpStep   = float32(35)
	selectJumpY      = selectSortY + 11
	selectJumpSize   = float32(30)

	selectPositionRect = selectRect{7, selectPosY, 754, 26}

	// 原版排序弹层 sort_select_base 124×414（本地 base (3,0)，8 行 sort_bt_title_*_clean 步进 50）：
	// 从底栏排序按钮上方展开，底边正好贴住 sort_base 顶边 y=665。
	selectSortPopupRect = selectRect{3, selectSortY, 124, 414}
	// 原版筛选弹层 shibori_select_base 730×584（dl_m_shibori_select.json 实测 @ (20,86)）。
	selectGenrePopupRect   = selectRect{20, 86, 730, 584}
	selectShiboriPopupRect = selectGenrePopupRect
)

// v3.68：排序弹层 8 行（每行 50 步进，与 dl_m_sort_select_base.json 本地 (15,7+50i) 对应）。
func selectSortRowRect(i int) selectRect {
	return selectRect{18, selectSortY + 7 + 50*float32(i), 100, 48}
}

// v3.68：原版 shibori_select 弹层各条件按钮坐标（来自 dl_m_shibori_select.json 实测）：
//   - 曲目/谱面/我的收藏：y=131，3 个 92×32 @ x=60/170/281；
//   - 通关类型（clear 00..04）：y=181，x=61+110i；
//   - 评级（rank 00..06）：y=261，x=60+94i；
//   - 等级（level 00..15）：3 行 6 列，y=311+50*row，x=60+110*col；
//   - 版本（ver 00..05）：y=461，x=60+110i；
//   - 流派（genre 00..06）：前 6 个 y=511 一行 6 列，第 7 个（ひなビタ♪）y=591 x=60。
func selectShiboriMusicRect(i int) selectRect {
	x := float32(60)
	switch i {
	case 1:
		x = 170
	case 2:
		x = 281
	}
	return selectRect{x, 131, 92, 32}
}

func selectShiboriClearRect(i int) selectRect {
	return selectRect{61 + 110*float32(i), 181, 92, 32}
}

func selectShiboriRankRect(i int) selectRect {
	return selectRect{60 + 94*float32(i), 261, 92, 32}
}

func selectShiboriLevelRect(i int) selectRect {
	return selectRect{60 + 110*float32(i%6), 311 + 50*float32(i/6), 92, 32}
}

func selectShiboriVerRect(i int) selectRect {
	return selectRect{60 + 110*float32(i), 461, 92, 32}
}

func selectShiboriGenreRect(i int) selectRect {
	return selectRect{60 + 110*float32(i%6), 511 + 80*float32(i/6), 92, 32}
}

// selectGenreBtnRect 保留旧名（v3.68 起指向 shibori 弹层里的流派按钮，7 个流派 00..06）。
func selectGenreBtnRect(i int) selectRect { return selectShiboriGenreRect(i) }

// 流派简称（shibori 筛选弹层底部的 7 个流派筛选按钮用；中文动态宋体，不贴烘字贴图）。
var selectGenreShortLabels = [7]string{"J-POP/动漫", "游戏", "综艺", "原创", "东方改编", "VOCALOID", "雏比特♪"}

func selectBadgeRect(i int) selectRect {
	return selectRect{274 + 54*float32(i), selectMainY + 186, 52, 56}
}

func selectLevelJumpRect(i int) selectRect {
	return selectRect{selectJumpX0 + selectJumpStep*float32(i), selectJumpY, selectJumpSize, selectJumpSize}
}

func selectCardSlotRect(slot int, scrollX float32) selectRect {
	col, row := slot/selectGridRows, slot%selectGridRows
	if row < 0 {
		row += selectGridRows
	}
	return selectRect{
		X: 4 + selectCardStride*float32(col) - scrollX,
		Y: selectGridY + selectRowStride*float32(row),
		W: selectCardW, H: selectCardH,
	}
}

// ── 排序 / 筛选定义 ────────────────────────────────────────────────────────

type selectSortDef struct {
	tex   string
	label string
}

// 排序 8 项完全对齐原版（RB_悠久 screen_music.go sortModes）；
// 4..7 的通关/评级/技能数据当前曲库无战绩来源，暂以零值稳定排序（按曲名兜底）。
var selectSortModes = []selectSortDef{
	{"sort_bt_title_level_clean", "等级顺"},
	{"sort_bt_title_musicname_clean", "曲名顺"},
	{"sort_bt_title_artistname_clean", "艺术家顺"},
	{"sort_bt_title_genre_clean", "流派顺"},
	{"sort_bt_title_clear_clean", "通关类型顺"},
	{"sort_bt_title_rank_clean", "评级顺"},
	{"sort_bt_title_skillpoint_clean", "技能点顺"},
	{"sort_bt_title_skillrate_clean", "技能率顺"},
}

// 筛选（流派）7 个按钮，对齐原版 shibori_bt_genre_00..06 / genre_select_bt_00..06_clean：
// 06 = ひなビタ♪。未知流派按原版 GenreIndex 归 0（J-POP & 动漫）。再点已选中的流派 = 取消筛选。
var selectGenreLabels = [7]string{"J-POP & 动漫", "游戏", "综艺", "原创", "东方改编", "VOCALOID", "ひなビタ♪"}
var selectGenreTexKeys = [7]string{"00", "01", "02", "03", "04", "05", "06"}

// v3.68：原版 shibori_select 筛选条件种类。
const (
	selectFilterKindNone = iota
	selectFilterKindGenre
	selectFilterKindLevel
	selectFilterKindClear
	selectFilterKindRank
	selectFilterKindVer
	selectFilterKindMusic
	selectFilterKindMyList
)

// v3.68：底栏排序键对应右侧跳转按钮组（原版 jump_bt_* 素材）。
type selectJumpDef struct {
	prefix string
	count  int
	w, h   float32
	step   float32
}

var selectJumpDefs = [8]selectJumpDef{
	{"jump_bt_level", 15, 30, 30, 35},
	{"jump_bt_name", 10, 50, 32, 54},
	{"jump_bt_name", 10, 50, 32, 54},
	{"jump_bt_genre", 7, 74, 32, 77},
	{"jump_bt_clear", 5, 104, 32, 108},
	{"jump_bt_rank", 8, 64, 32, 67.4},
	{"jump_bt_skillrate", 10, 50, 32, 54},
	{"jump_bt_skillrate", 10, 50, 32, 54},
}

func selectJumpRect(sortMode, i int) selectRect {
	if sortMode < 0 || sortMode >= len(selectJumpDefs) {
		sortMode = 0
	}
	d := selectJumpDefs[sortMode]
	if sortMode == 0 {
		return selectLevelJumpRect(i)
	}
	// v3.72 修复：所有排序键的跳转按钮都跟随排序条上移到 selectJumpY；
	// 此前非等级键（流派/通关/评级等 h=32）仍写死旧布局 y=676，卡片网格上移后会悬浮在网格里。
	return selectRect{selectJumpX0 + d.step*float32(i), selectJumpY, d.w, d.h}
}

// 列表显示快照（空/非空提示）。
var selectDiffLongNames = [4]string{"BASIC", "MEDIUM", "HARD", "SPECIAL"}

// ── 扫描消息与状态 ────────────────────────────────────────────────────────

type selectScanKind int

const (
	selectMsgBegin selectScanKind = iota
	selectMsgSong
	selectMsgDone
)

type selectScanMsg struct {
	kind    selectScanKind
	gen     int
	song    *selectSong
	total   int
	scanned int
	failed  int
}

// selectLoadResult 是后台解析谱面的结果（v3.77：选曲开始游戏时与 READY 语音并行读取，避免卡顿）。
type selectLoadResult struct {
	kind   string // "ply" / "rb"
	ply    *rb.RbChart
	pkg    *rb.RbPackage
	diff   int
	title  string
	path   string
	lastD  string
	err    error
}

type selectState struct {
	active bool

	root      string
	recursive bool

	songs []selectSong
	order []int
	sel   int

	sortMode     int
	filter       int // 流派筛选：-1 全部，0..6 对应 selectGenreLabels（7 项）
	filterLevel  int // v3.68：等级筛选 -1 全部，0..15 对应等级 1..16
	filterClear  int // 通关类型筛选 -1 全部，0..4
	filterRank   int // 评级筛选 -1 全部，0..6
	filterVer    int // 版本筛选 -1 全部，0..5
	filterActive int // 底栏筛选按钮当前展示的条件种类（selectFilterKind*）
	mylistOnly   bool
	favorites    map[string]bool

	scrollX, scrollFrom, scrollTo, scrollT float32

	coverOpen bool
	coverAnim float32
	starting  bool // 「开始游戏」后等待音频解码应用完成，期间保持选曲画面并屏蔽输入

	// v3.77：ARE YOU READY? 启动页 —— 点击开始后立刻铺满暗底 READY 标志并播放 GAME READY 语音；
	// 谱面在后台 goroutine 解析（.ply ParseRbff / .rb LoadRbPackage），语音结束且谱面+音频就绪才真正开局。
	ready      bool
	readyT     float64 // 毫秒，自语音起播计时
	readyCh    chan selectLoadResult
	readyErr   string
	readyPly   *rb.RbChart
	readyPkg   *rb.RbPackage
	readyDiff  int
	readyKind  string // "ply" / "rb"
	readyPath  string
	readyTitle string
	readyErrAt bool // 已收到后台结果（无论成败）

	// v3.68：悠久 GMVS 准备画面（点「游玩此乐曲」后进入，按「プレーを始める」才真正载入演奏）。
	vsOpen       bool
	vsAnim       float32 // 入场动画 0→1
	vsT          float32 // 秒，驱动开始按钮 gmvs_eff_bt_00..59 脉冲
	vsHover      int     // 悬停控件：-1 无，0 开始，1 收藏开关，2 减速，3 加速，4..6 颜色
	vsJustCol    bool    // JUST COLLECTION 开关
	vsSpeedTenth float32 // ハイスピード 倍速 ×10（10..30，步进 1）
	vsColor      int     // カラーセレクト 0..2（0 粉、1 RANDOM、2 蓝）
	vsTimeLeft   float32 // v3.69：GMVS 倒计时剩余秒数（顶部菜单 timer 球，15 秒到 0 自动开演）

	// v3.66：UI 过渡动画（按帧步进，60fps 定时器下约 0.1–0.3s）
	enterT    float32 // 进入选曲：整页向上滑入 0→1
	mainAnim  float32 // 主面板内容切换：淡入+轻微上移 0→1
	selAnim   float32 // 选中卡片/难度切换：描边高亮爆光 0→1（渐隐）
	gridAnim  float32 // 排序/筛选/重排：卡片网格淡入+上移 0→1
	sortAnim  float32 // 排序弹层展开/收起 0→1
	genreAnim float32 // 筛选弹层展开/收起 0→1

	// v3.66：顶部左右两张信息卡（玩家 YOU / 对手 RIVAL），数据来自 player.txt 或随机
	youName, rivalName     string
	youShop, rivalShop     string
	youAvatar, rivalAvatar int
	youLevel, rivalLevel   int
	youSkill, rivalSkill   int
	youRank, rivalRank     int
	profileFresh           bool // 选曲页展示的资料尚未被演示重新随机（选曲→演示沿用同一份资料）
	hoverYouCard           bool
	hoverRivalCard         bool

	scanning   bool
	scanCh     chan selectScanMsg
	scanAbort  chan struct{}
	scanGen    int
	scanned    int
	failed     int
	total      int
	orderDirty bool
	status     string

	hoverFolder  bool
	hoverRefresh bool
	hoverTab     int
	hoverCover   bool
	hoverDecide  bool
	hoverBadge   int
	hoverSort    bool
	hoverFilter  bool
	hoverLevel   int
	hoverCard    int
	hoverStart   bool
	hoverEdit    bool

	// 原版弹层（排序 8 行 / shibori 筛选条件）
	sortOpen        bool
	genreOpen       bool
	hoverSortOpt    int
	hoverFilterOpt  int
	hoverFilterKind int
	hoverFilterIdx  int
	hoverJump       int

	// 顶部目录卡随机角色头像（characard_s_000..085）
	avatar int

	// 选曲预览（.rb 包内 pre）：后台解码通过 preCh 回传
	preCh        chan selectPreviewMsg
	preGen       int
	preTarget    string
	preDue       time.Time
	preBusy      bool
	preCachePath string
	preCachePCM  []float32
	preCacheRate int

	pressCard       int
	dragStartX      float32
	dragStartScroll float32
	dragging        bool
	dragMoved       bool

	// returnToSelect：本次演示是从选曲画面点「开始游戏」进入的，退出演示/结算次へ 后回到选曲。
	returnToSelect bool
}

func (a *App) ensureSelectState() *selectState {
	if a.selectUI == nil {
		a.selectUI = &selectState{
			filter:          -1,
			filterLevel:     -1,
			filterClear:     -1,
			filterRank:      -1,
			filterVer:       -1,
			filterActive:    selectFilterKindNone,
			favorites:       map[string]bool{},
			recursive:       true,
			sortMode:        0,
			scanCh:          make(chan selectScanMsg, 256),
			hoverTab:        -1,
			hoverBadge:      -1,
			hoverLevel:      -1,
			hoverJump:       -1,
			hoverCard:       -1,
			hoverSortOpt:    -1,
			hoverFilterOpt:  -1,
			hoverFilterKind: selectFilterKindNone,
			hoverFilterIdx:  -1,
			avatar:          rand.Intn(demoRFAvatarCount),
			pressCard:       -1,
			youAvatar:       -1,
			rivalAvatar:     -1,
			mainAnim:        1,
			selAnim:         1,
			gridAnim:        1,
		}
	}
	s := a.selectUI
	if s.scanCh == nil {
		s.scanCh = make(chan selectScanMsg, 256)
	}
	if s.hoverBadge == 0 && !s.hoverCover { // 默认零值 0 会误命中 Basic；用哨兵值初始化一次
		s.hoverBadge = -1
	}
	return s
}

// selectRefreshProfiles 为顶部左右信息卡准备「玩家 / 对手」资料：
// player.txt 指定的字段固定，其余随机（与游戏模式底部资料同一套数据源）。
func (a *App) selectRefreshProfiles() {
	s := a.ensureSelectState()
	p := a.applyDemoProfile()
	s.youName, s.rivalName = p.YouName, p.RivalName
	s.youShop, s.rivalShop = p.YouShop, p.RivalShop
	s.youAvatar = demoAvatarCardNorm(p.YouAvatar)
	s.rivalAvatar = demoAvatarCardNorm(p.RivalAvatar)
	s.youLevel = 28 + rand.Intn(32)   // 28..59
	s.rivalLevel = 24 + rand.Intn(36) // 24..59
	s.youSkill = 1800 + rand.Intn(2400)
	s.rivalSkill = 1600 + rand.Intn(2400)
	s.youRank = rand.Intn(8)
	s.rivalRank = rand.Intn(8)
	s.profileFresh = true
}

// openSelectScreen 从编辑器/菜单进入选曲画面（启动时默认进入也走这里，见 OpenSelectHome）。
func (a *App) openSelectScreen() {
	s := a.ensureSelectState()
	a.menuOpen = -1
	a.menuHoverItm = -1
	a.demoBtnHover = false
	s.active = true
	s.returnToSelect = false
	s.coverOpen = false
	s.coverAnim = 0
	s.sortOpen = false
	s.genreOpen = false
	s.hoverSortOpt = -1
	s.hoverFilterOpt = -1
	s.hoverFilterKind = selectFilterKindNone
	s.hoverFilterIdx = -1
	s.hoverJump = -1
	s.hoverYouCard = false
	s.hoverRivalCard = false
	s.avatar = rand.Intn(demoRFAvatarCount)
	s.pressCard = -1
	s.dragging = false
	s.starting = false
	s.ready = false
	s.readyCh = nil
	s.readyErr = ""
	s.readyErrAt = false
	s.readyPly = nil
	s.readyPkg = nil
	// v3.66：入场过渡动画复位（整页上滑 + 全屏淡入）与两侧信息卡资料。
	s.enterT = 0
	s.mainAnim = 1
	s.selAnim = 1
	s.gridAnim = 1
	s.sortAnim = 0
	s.genreAnim = 0
	a.selectRefreshProfiles()
	// 调试/自动化：允许通过 RB_SELECT_DIR 指定初始曲库目录，进入选曲即开始扫描。
	if s.root == "" {
		if dir := os.Getenv("RB_SELECT_DIR"); dir != "" {
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				s.root = dir
				a.startSelectScan()
			}
		} else if dir := a.selectRootSaved; dir != "" {
			// v3.66：恢复上次选过的歌曲目录（settings.json），默认进入选曲即可直接看到曲库。
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				s.root = dir
				s.recursive = a.selectRecursiveSaved
				if len(s.songs) == 0 && !s.scanning {
					a.startSelectScan()
				}
			}
		}
	}
	a.selectEnterAudio()
	a.startScreenFade()
}

// OpenSelectHome 启动时默认进入选曲模式（恢复上次曲库目录并扫描；无目录时显示选择目录卡片）。
func (a *App) OpenSelectHome() {
	a.openSelectScreen()
}

func (a *App) exitSelectScreen() {
	s := a.selectUI
	if s == nil || !s.active {
		return
	}
	// v3.67：独立游戏窗口没有编辑器工程，选曲根层按 Esc 直接关闭整个窗口，避免落入挤在纵向窗口里的空编辑器。
	if a.standaloneGameWindow && a.quitFn != nil {
		a.selectLeaveAudio()
		a.quitFn()
		return
	}
	s.active = false
	s.coverOpen = false
	s.sortOpen = false
	s.genreOpen = false
	s.returnToSelect = false
	a.selectLeaveAudio()
	a.selectSE("sys_window_close", 0.42)
	a.startScreenFade()
}

// selectSE 播放 6 代官方 UI 音效（懒加载声效库）。
func (a *App) selectSE(name string, gain float64) {
	if name == "" {
		return
	}
	if a.demoSE == nil || a.demoSE.eng != a.engine {
		a.demoSE = newDemoSEBank(a.engine)
	}
	a.demoSE.PlayR6(name, gain)
}

// ── 目录选择与扫描 ────────────────────────────────────────────────────────

func (a *App) selectChooseFolder() {
	s := a.ensureSelectState()
	initial := s.root
	if initial == "" {
		initial = a.project.lastDir
	}
	if initial == "" && a.project.lastRuby != "" {
		initial = filepath.Dir(a.project.lastRuby)
	}
	dir, ok := win32.PickFolderDialog(a.hwnd, "选择歌曲目录（支持 .rb / .rbproj / .ply）", initial)
	if !ok || dir == "" {
		return
	}
	s.root = dir
	s.status = ""
	// v3.66：记住上次曲库目录（settings.json），下次启动默认进入选曲时自动恢复扫描。
	a.selectRootSaved = dir
	a.selectRecursiveSaved = s.recursive
	a.startSelectScan()
	a.saveSettingsIfEnabled()
}

func (a *App) startSelectScan() {
	s := a.ensureSelectState()
	if s.root == "" {
		return
	}
	if s.scanAbort != nil {
		close(s.scanAbort)
		s.scanAbort = nil
	}
	abort := make(chan struct{})
	s.scanAbort = abort
	s.scanGen++
	gen := s.scanGen
	if s.scanCh == nil {
		s.scanCh = make(chan selectScanMsg, 256)
	}
	ch := s.scanCh
	s.songs = nil
	s.order = nil
	s.sel = 0
	s.scrollX, s.scrollFrom, s.scrollTo, s.scrollT = 0, 0, 0, 1
	s.scanning = true
	s.scanned, s.failed, s.total = 0, 0, 0
	s.status = ""
	s.coverOpen = false
	s.coverAnim = 0
	s.orderDirty = false
	s.pressCard = -1
	s.sortOpen = false
	s.genreOpen = false
	root, rec := s.root, s.recursive
	go func() {
		aborted := func() bool {
			select {
			case <-abort:
				return true
			default:
				return false
			}
		}
		emit := func(m selectScanMsg) {
			m.gen = gen
			select {
			case ch <- m:
			case <-abort:
			}
		}
		scanSelectDir(root, rec, aborted, emit, emit)
	}()
}

// selectReadyVoiceMS 是 ARE YOU READY? 启动页的语音时长（sys_vox_gameready1 语音约 2.0s 结束，取 2.05s 收尾）。
const selectReadyVoiceMS = 2050.0

// isSelectReadyAudioDone 判断异步载入的歌曲音频是否已完成解码应用（无音频则视为就绪）。
func (a *App) isSelectReadyAudioDone() bool {
	if len(a.project.audioBytes) == 0 {
		return true
	}
	return a.audioLoadedEpoch == a.audioEpoch
}

// selectTick 由 App.Tick 在选曲画面激活时调用。
func (a *App) selectTick() bool {
	s := a.selectUI
	if s == nil || !s.active || a.r == nil {
		return false
	}
	dirty := false
	// 选曲循环 BGM / 窗口音后语音 / 当前曲目 pre 预览。
	a.selectTickPreview()
	// 选曲「开始游戏」等待音频载入：在这里收取异步音频结果。
	if a.consumeAudioResult() {
		dirty = true
	}
	// v3.77：ARE YOU READY? 启动页（语音与后台谱面解析并行，语音结束后再开局）。
	if s.ready {
		s.readyT += 1000.0 / 60.0
		if s.readyCh != nil {
			select {
			case res := <-s.readyCh:
				s.readyCh = nil
				s.readyErrAt = true
				if res.err != nil {
					s.readyErr = res.err.Error()
				} else if res.kind == "ply" {
					if err := a.applyParsedPly(res.ply, res.title, res.diff); err != nil {
						s.readyErr = err.Error()
					} else {
						a.project.lastDir = filepath.Dir(res.path)
						a.project.lastRuby = res.path
					}
				} else {
					if err := a.applyRbPackage(res.pkg); err != nil {
						s.readyErr = err.Error()
					} else {
						if so := s.activeSong(); so != nil && so.Has[res.diff] {
							if want := selectDiffs[res.diff]; a.State.Difficulty != want {
								a.switchDifficulty(want)
							}
						}
						a.project.lastDir = filepath.Dir(res.path)
						a.project.lastRuby = res.path
					}
				}
			default:
			}
		}
		if s.readyErr != "" {
			errMsg := s.readyErr
			s.ready = false
			s.readyCh = nil
			s.readyErr = ""
			s.readyErrAt = false
			s.readyPly = nil
			s.readyPkg = nil
			s.status = "无法打开：" + errMsg
			a.selectSE("sys_common_cancel", 0.6)
			a.selectPlaySelectBGM()
			a.selectRequestPreview()
			return true
		}
		// 等待：①后台解析完成 ②音频解码就绪（若有）③语音播完（约 2.05s）。
		if s.readyErrAt && a.isSelectReadyAudioDone() && s.readyT >= selectReadyVoiceMS {
			s.ready = false
			s.readyCh = nil
			s.readyErrAt = false
			s.readyPly = nil
			s.readyPkg = nil
			s.active = false
			a.readyVoicePlayed = true // enterDemo 不再重播语音/内置 READY 动画
			a.selectLeaveAudio()
			a.enterDemo()
			return true
		}
		return true
	}
	if s.starting {
		if a.pendingDemoStart && a.audioLoadedEpoch == a.audioEpoch {
			a.pendingDemoStart = false
			s.starting = false
			s.active = false
			a.selectLeaveAudio()
			a.enterDemo()
		}
		return true
	}
	// v3.68：GMVS 准备画面持续推进（60fps 脉冲光 + 入场动画）。
	// v3.77：GMVS 准备画面不再自动倒计时（对照官方 VS/READY 画面，倒计时暂停），需按「开始游玩」才进入游戏。
	if s.vsOpen {
		s.vsT += 1.0 / 60.0
		selectAdvanceAnim(&s.vsAnim, 1, 1.0/12.0)
		dirty = true
	}
	for {
		select {
		case m := <-s.scanCh:
			if m.gen != s.scanGen {
				continue
			}
			dirty = true
			switch m.kind {
			case selectMsgBegin:
				s.total = m.total
				s.scanned = 0
				s.failed = 0
			case selectMsgSong:
				if m.song != nil {
					s.songs = append(s.songs, *m.song)
					s.orderDirty = true
				}
				s.scanned = m.scanned
			case selectMsgDone:
				s.scanning = false
				s.scanned = m.scanned
				s.failed = m.failed
				s.total = m.total
				s.orderDirty = true
				if len(s.songs) == 0 {
					if s.failed > 0 {
						s.status = "未找到可播放谱面（部分文件可能为加密包或格式不支持）"
					} else {
						s.status = "该目录下没有 .rb / .rbproj / .ply 文件"
					}
				}
			}
		default:
			goto drained
		}
	}
drained:
	if s.orderDirty {
		keep := ""
		if so := s.activeSong(); so != nil {
			keep = so.Path
		}
		s.rebuildOrder(keep)
		s.orderDirty = false
		a.selectRequestPreview()
		dirty = true
	}
	// v3.66：过渡动画推进（按 60fps 帧步进；全部结束后不再要求重绘，空闲保持省电）。
	if selectAdvanceAnim(&s.enterT, 1, 1.0/18.0) {
		dirty = true
	}
	if selectAdvanceAnim(&s.mainAnim, 1, 1.0/9.0) {
		dirty = true
	}
	if selectAdvanceAnim(&s.selAnim, 1, 1.0/11.0) {
		dirty = true
	}
	if selectAdvanceAnim(&s.gridAnim, 1, 1.0/10.0) {
		dirty = true
	}
	coverTarget := float32(0)
	if s.coverOpen {
		coverTarget = 1
	}
	if selectAdvanceAnim(&s.coverAnim, coverTarget, 1.0/10.0) {
		dirty = true
	}
	sortTarget := float32(0)
	if s.sortOpen {
		sortTarget = 1
	}
	if selectAdvanceAnim(&s.sortAnim, sortTarget, 1.0/7.0) {
		dirty = true
	}
	genreTarget := float32(0)
	if s.genreOpen {
		genreTarget = 1
	}
	if selectAdvanceAnim(&s.genreAnim, genreTarget, 1.0/7.0) {
		dirty = true
	}
	// 卡片列滚动动画（0.20s easeOutCubic，与原版一致）
	if s.scrollT < 1 {
		s.scrollT += (1.0 / 60.0) / 0.20
		if s.scrollT > 1 {
			s.scrollT = 1
		}
		t := s.scrollT
		ease := 1 - (1-t)*(1-t)*(1-t)
		s.scrollX = s.scrollFrom + (s.scrollTo-s.scrollFrom)*ease
		dirty = true
	}
	if s.scanning {
		dirty = true
	}
	return dirty
}

// ── 排序 / 筛选 / 选择 ────────────────────────────────────────────────────

func (a *App) selectActiveSong() *selectSong {
	s := a.selectUI
	if s == nil || len(s.order) == 0 || s.sel < 0 || s.sel >= len(s.order) {
		return nil
	}
	idx := s.order[s.sel]
	if idx < 0 || idx >= len(s.songs) {
		return nil
	}
	return &s.songs[idx]
}

// activeSong 返回当前选中歌曲（selectState 方法，供 Tick/绘制使用）。
func (s *selectState) activeSong() *selectSong {
	if s == nil || len(s.order) == 0 || s.sel < 0 || s.sel >= len(s.order) {
		return nil
	}
	idx := s.order[s.sel]
	if idx < 0 || idx >= len(s.songs) {
		return nil
	}
	return &s.songs[idx]
}

func selectLower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (s *selectState) rebuildOrder(keepPath string) {
	idx := make([]int, 0, len(s.songs))
	for i := range s.songs {
		so := &s.songs[i]
		// v3.68：原版 shibori 多条件筛选（流派/等级/通关/评级/版本/收藏）同时生效。
		if s.filter >= 0 && so.Genre != s.filter {
			continue
		}
		if s.filterLevel >= 0 && so.EffLevel() != s.filterLevel+1 {
			continue
		}
		if s.filterClear >= 0 && so.Clear != s.filterClear {
			continue
		}
		if s.filterRank >= 0 && so.Rank != s.filterRank {
			continue
		}
		if s.filterVer >= 0 && so.EffVer() != s.filterVer {
			continue
		}
		if s.mylistOnly && !s.favorites[so.Path] && !so.Favorite {
			continue
		}
		idx = append(idx, i)
	}
	cmpInt := func(a, b int) int {
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
		return 0
	}
	cmpStr := func(a, b string) int {
		la, lb := selectLower(a), selectLower(b)
		if la < lb {
			return -1
		}
		if la > lb {
			return 1
		}
		return 0
	}
	// 与原版 RB_悠久 screen_music.go applyFilterSort 一致：
	// 0 等级顺(当前难度) / 1 曲名顺 / 2 艺术家顺 / 3 流派顺(同流派等级降序)
	// 4 通关类型顺 / 5 评级顺 / 6 技能点顺 / 7 技能率顺（无战绩来源时各项为 0，按曲名+路径稳定兜底）。
	cmp := func(i, j int) int {
		si, sj := &s.songs[i], &s.songs[j]
		switch s.sortMode {
		case 0:
			if r := cmpInt(si.EffLevel(), sj.EffLevel()); r != 0 {
				return r
			}
		case 1:
			if r := cmpStr(si.Title, sj.Title); r != 0 {
				return r
			}
		case 2:
			if r := cmpStr(si.Artist, sj.Artist); r != 0 {
				return r
			}
		case 3:
			if r := cmpInt(si.Genre, sj.Genre); r != 0 {
				return r
			}
			if r := cmpInt(sj.EffLevel(), si.EffLevel()); r != 0 {
				return r
			}
		case 4:
			if r := cmpInt(sj.Clear, si.Clear); r != 0 {
				return r
			}
		case 5:
			if r := cmpInt(sj.Rank, si.Rank); r != 0 {
				return r
			}
		case 6:
			if r := cmpInt(sj.SkillPoint, si.SkillPoint); r != 0 {
				return r
			}
		case 7:
			if r := cmpInt(sj.SkillRate, si.SkillRate); r != 0 {
				return r
			}
		}
		if r := cmpStr(si.Title, sj.Title); r != 0 {
			return r
		}
		if si.Path < sj.Path {
			return -1
		}
		if si.Path > sj.Path {
			return 1
		}
		return 0
	}
	sort.SliceStable(idx, func(x, y int) bool {
		return cmp(idx[x], idx[y]) < 0
	})
	changed := len(idx) != len(s.order)
	if !changed {
		for k := range idx {
			if idx[k] != s.order[k] {
				changed = true
				break
			}
		}
	}
	s.order = idx
	// v3.66：排序/筛选/扫描完成导致顺序变化时，网格做一次淡入+上移过渡（扫描中途不重置，避免闪烁）。
	if changed {
		if s.scanning {
			s.gridAnim = 1
			s.selAnim = 1
		} else {
			s.gridAnim = 0
			s.selAnim = 0
		}
	}
	s.sel = 0
	if keepPath != "" {
		for k, i := range idx {
			if s.songs[i].Path == keepPath {
				s.sel = k
				break
			}
		}
	}
	if s.sel >= len(s.order) {
		s.sel = len(s.order) - 1
	}
	if s.sel < 0 {
		s.sel = 0
	}
	s.snapToCol(float32(s.sel/selectGridCols), true)
	s.coverOpen = false
}

func (s *selectState) maxCol() int {
	cols := (len(s.order) + selectGridCols - 1) / selectGridCols
	if cols < 1 {
		cols = 1
	}
	return cols - 1
}

func (s *selectState) maxScroll() float32 {
	return float32(s.maxCol()) * selectCardStride
}

func (s *selectState) snapToCol(col float32, instant bool) {
	if col < 0 {
		col = 0
	}
	if mc := float32(s.maxCol()); col > mc {
		col = mc
	}
	s.scrollFrom = s.scrollX
	s.scrollTo = col * selectCardStride
	if max := s.maxScroll(); s.scrollTo > max {
		s.scrollTo = max
	}
	if s.scrollTo < 0 {
		s.scrollTo = 0
	}
	if instant || math.Abs(float64(s.scrollTo-s.scrollX)) < 0.5 {
		s.scrollX = s.scrollTo
		s.scrollFrom = s.scrollTo
		s.scrollT = 1
		return
	}
	s.scrollT = 0
}

func (a *App) selectSelectSlot(slot int, sound bool) {
	s := a.selectUI
	if s == nil || slot < 0 || slot >= len(s.order) {
		return
	}
	if slot == s.sel {
		return
	}
	s.sel = slot
	s.coverOpen = false
	s.mainAnim = 0
	s.selAnim = 0
	if s.status != "" && len(s.songs) > 0 {
		s.status = ""
	}
	if sound {
		a.selectSE("sys_select_music", 0.65)
	}
	s.snapToCol(float32(slot/selectGridCols), false)
	a.selectRequestPreview()
}

func (a *App) selectSelectDiff(d int) {
	s := a.selectUI
	so := a.selectActiveSong()
	if s == nil || so == nil || d < 0 || d > 3 || !so.Has[d] || so.curDiff == d {
		return
	}
	so.curDiff = d
	s.mainAnim = 0
	s.selAnim = 0
	if s.sortMode != 0 {
		s.gridAnim = 0 // 非等级排序时顺序不变，也让网格轻微淡入以提示难度切换
	}
	a.selectSE("sys_select_difficulty", 0.65)
	if s.sortMode == 0 {
		s.rebuildOrder(so.Path)
	}
	// 选择难度后重排只改变卡片顺序，当前歌曲仍为选中项；主面板保持不收起。
}

// selectCycleSelectedDiff 复刻官方逻辑：再次点击已选中的乐曲面板时，按 BASIC→MEDIUM→HARD→SPECIAL
// 顺序循环切换到下一个可用难度（官方 info_text_01「再度タッチすると、プレー難易度を変更できます」）。
func (a *App) selectCycleSelectedDiff() {
	so := a.selectActiveSong()
	if a.selectUI == nil || so == nil {
		return
	}
	for k := 1; k <= 4; k++ {
		d := (so.curDiff + k) % 4
		if d >= 0 && d < 4 && so.Has[d] {
			if d != so.curDiff {
				a.selectSelectDiff(d)
			}
			return
		}
	}
}

func (a *App) selectCycleSort() {
	s := a.selectUI
	if s == nil {
		return
	}
	keep := ""
	if so := a.selectActiveSong(); so != nil {
		keep = so.Path
	}
	s.sortMode = (s.sortMode + 1) % len(selectSortModes)
	s.rebuildOrder(keep)
	a.selectSE("sys_sort_change", 0.6)
	a.selectRequestPreview()
}

func (a *App) selectCycleFilter() {
	s := a.selectUI
	if s == nil {
		return
	}
	keep := ""
	if so := a.selectActiveSong(); so != nil {
		keep = so.Path
	}
	if s.filter < len(selectGenreLabels)-1 {
		s.filter++
	} else {
		s.filter = -1
	}
	s.rebuildOrder(keep)
	a.selectSE("sys_sort_change", 0.6)
	a.selectRequestPreview()
}

// selectJumpBy 对应原版底栏 jump_bt_*：按当前排序键跳到首个同组曲目（等级/曲名/艺术家/流派/通关/评级/技能）。
func (a *App) selectJumpBy(sortMode, idx int) bool {
	s := a.selectUI
	if s == nil || idx < 0 {
		return false
	}
	if sortMode < 0 || sortMode >= len(selectJumpDefs) || idx >= selectJumpDefs[sortMode].count {
		return false
	}
	for slot, si := range s.order {
		if si < 0 || si >= len(s.songs) {
			continue
		}
		if selectJumpGroup(sortMode, &s.songs[si]) == idx {
			s.sel = slot
			s.coverOpen = false
			s.mainAnim = 0
			s.selAnim = 0
			s.gridAnim = 0
			s.snapToCol(float32(slot/selectGridCols), false)
			a.selectSE("sys_sort_decide", 0.65)
			a.selectRequestPreview()
			return true
		}
	}
	a.selectSE("sys_common_cancel", 0.55)
	return false
}

func (a *App) selectJumpLevel(lv int) bool {
	return a.selectJumpBy(0, lv-1)
}

// selectToggleCover 点击封面：有歌曲时展开/收起操作菜单（开始游戏 / 编辑谱面）；无歌曲时去选目录。
func (a *App) selectToggleCover() {
	s := a.ensureSelectState()
	if a.selectActiveSong() == nil {
		a.selectChooseFolder()
		return
	}
	if s.coverOpen {
		s.coverOpen = false
		a.selectSE("sys_common_cancel", 0.55)
		return
	}
	s.coverOpen = true
	a.selectSE("sys_window_open", 0.42)
}

func (a *App) selectOpenCoverMenu() {
	s := a.ensureSelectState()
	if a.selectActiveSong() == nil {
		return
	}
	s.coverOpen = true
	a.selectSE("sys_window_open", 0.42)
}

// openSelectSong 把选中的歌曲载入当前工程（编辑与演示共用）。会先确认未保存修改。
func (a *App) openSelectSong(so *selectSong, diff int) error {
	if so == nil {
		return errors.New("没有选中歌曲")
	}
	if !a.confirmDiscard() {
		return errors.New("已取消")
	}
	if diff < 0 || diff > 3 || !so.Has[diff] {
		diff = so.curDiff
		if diff < 0 || diff > 3 || !so.Has[diff] {
			diff = pickInitialDiff(so.Has)
		}
	}
	var err error
	if so.Kind == "ply" {
		path := so.PlyPaths[diff]
		if path == "" {
			for i := 0; i < 4; i++ {
				if so.PlyPaths[i] != "" {
					path = so.PlyPaths[i]
					diff = i
					break
				}
			}
		}
		var data []byte
		data, err = os.ReadFile(path)
		if err == nil {
			err = a.importPlyBytes(data, so.Title, diff)
			if err == nil {
				a.project.lastDir = filepath.Dir(path)
				a.project.lastRuby = path
			}
		}
	} else {
		if err = a.OpenPath(so.Path); err == nil && so.Has[diff] {
			if want := selectDiffs[diff]; a.State.Difficulty != want {
				a.switchDifficulty(want)
			}
		}
	}
	return err
}

// selectStartGame 从选曲画面点「开始游戏」/「游玩此乐曲」：载入歌曲并直接用悠久皮肤进入演奏演示。
// v3.77：对照官方 6 代流程——点击后立刻切到 ARE YOU READY? 暗底启动页并播放 GAME READY 语音；
// 谱面读取/解析放到后台 goroutine 与语音并行（不卡界面），语音播完且谱面与音频就绪后才真正开局。
func (a *App) selectStartGame() {
	so := a.selectActiveSong()
	if so == nil {
		a.selectChooseFolder()
		return
	}
	s := a.selectUI
	if s == nil {
		return
	}
	// 异步路径：支持 .ply 与 .rb；无音频引擎（单元测试）或其它格式走原同步流程。
	if (so.Kind == "ply" || so.Kind == "rb") && a.r != nil && a.engine != nil && !s.ready {
		diff := so.curDiff
		if diff < 0 || diff > 3 || !so.Has[diff] {
			diff = pickInitialDiff(so.Has)
		}
		path := so.Path
		if so.Kind == "ply" {
			if path = so.PlyPaths[diff]; path == "" {
				for i := 0; i < 4; i++ {
					if so.PlyPaths[i] != "" {
						path = so.PlyPaths[i]
						diff = i
						break
					}
				}
			}
		}
		if path != "" {
			if !a.confirmDiscard() {
				return
			}
			s.coverOpen = false
			s.sortOpen = false
			s.genreOpen = false
			s.vsOpen = false
			s.vsHover = vsHoverNone
			a.editorSkin = demoSkinReflesia
			a.pendingDemoStart = false
			if s.vsSpeedTenth >= float32(demoSpeedMin*10) && s.vsSpeedTenth <= float32(demoSpeedMax*10) {
				a.pendingDemoSpeed = float64(s.vsSpeedTenth) / 10
			}
			s.returnToSelect = true
			// 停选曲 BGM/预览，立刻进入暗底 READY 启动页并播放语音。
			s.preGen++
			s.preTarget = ""
			s.preBusy = false
			if b := a.demoSE; b != nil {
				b.StopLoop()
				b.StopPreview()
			}
			s.ready = true
			s.readyT = 0
			s.readyErr = ""
			s.readyErrAt = false
			s.readyPly = nil
			s.readyPkg = nil
			s.readyKind = so.Kind
			s.readyDiff = diff
			s.readyPath = path
			s.readyTitle = so.Title
			ch := make(chan selectLoadResult, 1)
			s.readyCh = ch
			a.selectSE("sys_vox_gameready1", 0.72)
			go func(kind, path, title string, diff int) {
				res := selectLoadResult{kind: kind, diff: diff, title: title, path: path}
				data, err := os.ReadFile(path)
				if err != nil {
					res.err = err
				} else if kind == "ply" {
					res.ply, res.err = rb.ParseRbff(data)
				} else {
					res.pkg, res.err = rb.LoadRbPackage(data)
				}
				ch <- res
			}(so.Kind, path, so.Title, diff)
			return
		}
	}
	if err := a.openSelectSong(so, so.curDiff); err != nil {
		if err.Error() != "已取消" {
			s.status = "无法打开：" + err.Error()
			a.selectSE("sys_common_cancel", 0.6)
		}
		return
	}
	s.coverOpen = false
	s.sortOpen = false
	s.genreOpen = false
	s.vsOpen = false
	s.vsHover = vsHoverNone
	a.editorSkin = demoSkinReflesia
	a.pendingDemoStart = false
	if s.vsSpeedTenth >= float32(demoSpeedMin*10) && s.vsSpeedTenth <= float32(demoSpeedMax*10) {
		a.pendingDemoSpeed = float64(s.vsSpeedTenth) / 10
	}
	s.returnToSelect = true // 退出演示 / 结算「次へ」后回到选曲画面
	a.selectStopPreviewAudio()
	if len(a.project.audioBytes) > 0 {
		// 音频在后台解码：保持选曲画面（显示“正在载入乐曲…”），解码应用完成后再 enterDemo。
		s.starting = true
		a.pendingDemoStart = true
		a.audioLoadedEpoch = -1
		a.selectSE("sys_decide_music", 0.68)
		return
	}
	s.active = false
	a.selectLeaveAudio()
	a.selectSE("sys_decide_music", 0.68)
	a.enterDemo()
}

// EnableStandaloneGameWindow 由宿主在默认（无文件参数）启动时调用：当前进程作为独立游戏窗口，
// 选曲「编辑谱面」改为另起同目录 RBEditor.exe 编辑器窗口，不再把当前窗口切回编辑器布局。
func (a *App) EnableStandaloneGameWindow() {
	a.standaloneGameWindow = true
}

// SetHostCallbacks 由宿主注入窗口级回调（测试保持 nil 走单窗口旧路径）：
//   - spawnGame：编辑器窗口点「选曲」时另起一个无参数的独立游戏窗口进程；
//   - quit：独立游戏窗口在选曲根层按 Esc 时投递关闭窗口消息（不落回编辑器画面）。
func (a *App) SetHostCallbacks(spawnGame func() error, quit func()) {
	a.spawnGame = spawnGame
	a.quitFn = quit
}

// openSelectEntry 从编辑器（按钮 / Ctrl+M / 菜单「选曲」）打开选曲：
// v3.67 起游戏页面必须在 768×1360 纵向游戏窗口里，所以优先另起独立游戏窗口，编辑器窗口原样保留；
// 无宿主回调（单元测试）或拉起失败时退回当前窗口内打开。
func (a *App) openSelectEntry() {
	if a.spawnGame != nil && !a.standaloneGameWindow && !a.selectActiveWindow() {
		if err := a.spawnGame(); err == nil {
			a.showToast("已在新窗口打开选曲", false)
			return
		}
	}
	a.openSelectScreen()
}

func (a *App) selectActiveWindow() bool {
	return a.selectUI != nil && a.selectUI.active
}

// OpenEditorTarget 供编辑器进程启动参数使用：打开 .rb/.rbproj/.ply，并尽量切换到指定难度（0..3，-1 默认）。
func (a *App) OpenEditorTarget(path string, diff int) error {
	if strings.EqualFold(filepath.Ext(path), ".ply") && diff >= 0 && diff < 4 {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := a.importPlyBytes(data, titleFromFile(path), diff); err != nil {
			return err
		}
		a.project.lastDir = filepath.Dir(path)
		a.project.lastRuby = path
		return nil
	}
	if err := a.OpenPath(path); err != nil {
		return err
	}
	if diff >= 0 && diff < 4 {
		a.switchDifficulty(selectDiffs[diff])
	}
	return nil
}

// selectEditChart 从选曲画面点「编辑谱面」：
//   - 独立游戏窗口模式（v3.67）：另起同目录 RBEditor.exe 独立编辑器窗口，游戏窗口留在选曲；
//   - 经典单窗口模式（测试 / 旧入口）：载入歌曲并切回当前窗口的编辑器。
func (a *App) selectEditChart() {
	so := a.selectActiveSong()
	if so == nil {
		return
	}
	s := a.selectUI
	if a.standaloneGameWindow {
		path, diff := so.Path, so.curDiff
		if so.Kind == "ply" {
			if p := so.PlyPaths[diff]; p != "" {
				path = p
			} else {
				for i := 0; i < 4; i++ {
					if so.PlyPaths[i] != "" {
						path, diff = so.PlyPaths[i], i
						break
					}
				}
			}
		}
		launch := a.spawnEditor
		if launch == nil {
			launch = spawnEditorProcess
		}
		if err := launch(path, diff); err != nil {
			s.status = "无法启动编辑器：" + err.Error()
			a.showToast("无法启动编辑器："+err.Error(), true)
			a.selectSE("sys_common_cancel", 0.6)
			return
		}
		s.coverOpen = false
		a.selectSE("sys_decide_music", 0.68)
		a.showToast("已在新窗口打开编辑器", false)
		return
	}
	if err := a.openSelectSong(so, so.curDiff); err != nil {
		if err.Error() != "已取消" {
			s.status = "无法打开：" + err.Error()
			a.selectSE("sys_common_cancel", 0.6)
		}
		return
	}
	s.coverOpen = false
	s.sortOpen = false
	s.genreOpen = false
	s.active = false
	s.returnToSelect = false
	a.selectLeaveAudio()
	a.selectSE("sys_decide_music", 0.68)
	a.startScreenFade()
}

// spawnEditorProcess 用同目录可执行文件另起一个编辑器进程，打开指定谱面与难度。
func spawnEditorProcess(path string, diff int) error {
	args := []string{path}
	if diff >= 0 && diff < 4 {
		args = append(args, "-diff", strconv.Itoa(diff))
	}
	return spawnSelfProcess(args...)
}

// SpawnGameWindowProcess 另起一个独立游戏窗口进程（编辑器「选曲」按钮用）；-play 跳过启动模式弹窗。
func SpawnGameWindowProcess() error {
	return spawnSelfProcess("-play")
}

func spawnSelfProcess(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

// ── 坐标换算 / 命中测试 ────────────────────────────────────────────────────

// selectBoxFor 返回虚拟逻辑框（仍按 0..1360 标注）与缩放比 u。
// v3.66：按去掉上下空位后的可视区 [selectTrimTop, selectTrimBottom] 等比居中，
// 因此 virtual box.T 会小于实际可视上边（可能为负）；px(x,y)=box.L+x*u / box.T+y*u 仍成立。
func selectBoxFor(c *canvas) (render.Rect, float32) {
	w, h := float32(0), float32(0)
	if c != nil {
		w, h = c.w, c.h
	}
	return selectBoxForSize(w, h)
}

// selectBoxForSize 是 selectBoxFor 的纯计算版本（便于单元测试）。
func selectBoxForSize(w, h float32) (render.Rect, float32) {
	u := float32(1)
	if w > 0 && h > 0 {
		visH := float32(selectTrimBottom - selectTrimTop)
		uw := w / selectLogicalW
		uh := h / visH
		u = uw
		if uh < u {
			u = uh
		}
	}
	visW := selectLogicalW * u
	visH := float32(selectTrimBottom-selectTrimTop) * u
	left := (w - visW) / 2
	top := (h - visH) / 2
	vt := top - selectTrimTop*u
	return render.Rect{L: left, T: vt, R: left + visW, B: vt + selectLogicalH*u}, u
}

// selectVisibleRect 返回实际可视的屏幕矩形（裁掉上下空位后的区域）。
func selectVisibleRect(box render.Rect, u float32) render.Rect {
	return render.Rect{
		L: box.L,
		T: box.T + selectTrimTop*u,
		R: box.R,
		B: box.T + selectTrimBottom*u,
	}
}

func selectLogicalAt(c *canvas, x, y float32) (lx, ly float32, ok bool) {
	box, u := selectBoxFor(c)
	vis := selectVisibleRect(box, u)
	if u <= 0 || x < vis.L || x >= vis.R || y < vis.T || y >= vis.B {
		return 0, 0, false
	}
	return (x - box.L) / u, (y - box.T) / u, true
}

func (s *selectState) cardAt(lx, ly float32) int {
	// v3.72：网格区从 selectGridY(485) 到 5 行末行底(1257)；底栏/信息条/位置条都不命中卡片。
	if ly < selectGridY || ly >= selectGridY+4*selectRowStride+selectCardH {
		return -1
	}
	for slot := range s.order {
		if selectCardSlotRect(slot, s.scrollX).contains(lx, ly) {
			return slot
		}
	}
	return -1
}

func (s *selectState) badgeAt(lx, ly float32) int {
	for i := 0; i < 4; i++ {
		r := selectBadgeRect(i)
		if (selectRect{r.X - 4, r.Y - 4, r.W + 8, r.H + 12}).contains(lx, ly) {
			return i
		}
	}
	return -1
}

func selectLevelAt(lx, ly float32) int {
	for i := 0; i < 15; i++ {
		if selectLevelJumpRect(i).contains(lx, ly) {
			return i
		}
	}
	return -1
}

// selectJumpAt 返回当前排序键下点击到的跳转按钮序号（按当前 sortMode 的 jump_bt_* 组）。
func selectJumpAt(sortMode int, lx, ly float32) int {
	if sortMode < 0 || sortMode >= len(selectJumpDefs) {
		sortMode = 0
	}
	n := selectJumpDefs[sortMode].count
	for i := 0; i < n; i++ {
		if selectJumpRect(sortMode, i).contains(lx, ly) {
			return i
		}
	}
	return -1
}

// selectJumpGroup 返回曲目在指定排序键下的跳转分组编号（对应 jump_bt_*_XX）。
func selectJumpGroup(sortMode int, so *selectSong) int {
	if so == nil {
		return -1
	}
	switch sortMode {
	case 0:
		lv := so.EffLevel()
		if lv < 1 {
			return -1
		}
		return lv - 1
	case 1:
		return selectNameJumpGroup(so.Title)
	case 2:
		return selectNameJumpGroup(so.Artist)
	case 3:
		if so.Genre < 0 || so.Genre > 6 {
			return -1
		}
		return so.Genre
	case 4:
		if so.Clear < 0 {
			return -1
		}
		if so.Clear > 4 {
			return 4
		}
		return so.Clear
	case 5:
		r := so.Rank
		if r == 7 {
			return 7
		}
		if r < 0 || r > 6 {
			return 7
		}
		return r
	case 6:
		return selectSkillJumpGroup(so.SkillPoint)
	case 7:
		return selectSkillJumpGroup(so.SkillRate)
	}
	return -1
}

// selectNameJumpGroup 对应原版 jump_bt_name_00..09（あ行…わ行）：
// 日文平假名/片假名按行归组；ASCII 字母按 A–Z 十段近似归组；其他归 0。
func selectNameJumpGroup(text string) int {
	rs := []rune(strings.TrimSpace(text))
	if len(rs) == 0 {
		return 0
	}
	r := rs[0]
	// 平假名/片假名归一化到 あ(0x3042) 起的偏移。
	if r >= 0x30A1 && r <= 0x30F6 {
		r -= 0x60
	}
	if r >= 0x3041 && r <= 0x3096 {
		switch {
		case r >= 0x3042 && r <= 0x304A: // あ行
			return 0
		case r >= 0x304B && r <= 0x3053: // か行
			return 1
		case r >= 0x3055 && r <= 0x305D: // さ行
			return 2
		case r >= 0x305F && r <= 0x3068: // た行
			return 3
		case r >= 0x306A && r <= 0x306E: // な行
			return 4
		case r >= 0x306F && r <= 0x307D: // は行
			return 5
		case r >= 0x307E && r <= 0x3082: // ま行
			return 6
		case r >= 0x3083 && r <= 0x3088: // や行
			return 7
		case r >= 0x3089 && r <= 0x308D: // ら行
			return 8
		case r >= 0x308F && r <= 0x3093: // わ行
			return 9
		}
	}
	if r >= 'A' && r <= 'Z' {
		g := int(r-'A') / 3
		if g > 9 {
			g = 9
		}
		return g
	}
	if r >= 'a' && r <= 'z' {
		g := int(r-'a') / 3
		if g > 9 {
			g = 9
		}
		return g
	}
	return 0
}

// selectSkillJumpGroup 对应原版 jump_bt_skillrate_00..09（1桁台…10桁台）。
func selectSkillJumpGroup(v int) int {
	if v < 0 {
		v = 0
	}
	digits := len(strconv.Itoa(v))
	if digits < 1 {
		digits = 1
	}
	if digits > 10 {
		digits = 10
	}
	return digits - 1
}

// filterSummary 返回底栏筛选按钮显示的当前条件文字（无筛选时「全部」）。
func (s *selectState) filterSummary() string {
	switch s.filterActive {
	case selectFilterKindGenre:
		if s.filter >= 0 && s.filter < len(selectGenreLabels) {
			return selectGenreLabels[s.filter]
		}
	case selectFilterKindLevel:
		if s.filterLevel >= 0 {
			return "等级 " + strconv.Itoa(s.filterLevel+1)
		}
	case selectFilterKindClear:
		if s.filterClear >= 0 && s.filterClear < len(selectClearLabels) {
			return selectClearLabels[s.filterClear]
		}
	case selectFilterKindRank:
		if s.filterRank >= 0 && s.filterRank < len(selectRankLabels) {
			return selectRankLabels[s.filterRank]
		}
	case selectFilterKindVer:
		if s.filterVer >= 0 && s.filterVer < len(selectVerLabels) {
			return selectVerLabels[s.filterVer]
		}
	case selectFilterKindMyList:
		if s.mylistOnly {
			return "我的收藏"
		}
	}
	if s.filter >= 0 && s.filter < len(selectGenreLabels) {
		return selectGenreLabels[s.filter]
	}
	return "全部"
}

var (
	selectClearLabels = [5]string{"全连", "红谱通关", "已通关", "玩过", "未玩过"}
	selectRankLabels  = [7]string{"S", "AAA+", "AAA", "AA", "A", "B", "C"}
	selectVerLabels   = [6]string{"初代", "limelight", "colette", "groovin'!!", "VOLZZA", "悠久"}
)

// selectShiboriHit 返回原版 shibori_select 弹层中命中的条件按钮。
func selectShiboriHit(lx, ly float32) (kind, idx int, ok bool) {
	for i := 0; i < 3; i++ {
		if selectShiboriMusicRect(i).contains(lx, ly) {
			if i == 2 {
				return selectFilterKindMyList, 0, true
			}
			return selectFilterKindMusic, i, true
		}
	}
	for i := 0; i < 5; i++ {
		if selectShiboriClearRect(i).contains(lx, ly) {
			return selectFilterKindClear, i, true
		}
	}
	for i := 0; i < 7; i++ {
		if selectShiboriRankRect(i).contains(lx, ly) {
			return selectFilterKindRank, i, true
		}
	}
	for i := 0; i < 16; i++ {
		if selectShiboriLevelRect(i).contains(lx, ly) {
			return selectFilterKindLevel, i, true
		}
	}
	for i := 0; i < 6; i++ {
		if selectShiboriVerRect(i).contains(lx, ly) {
			return selectFilterKindVer, i, true
		}
	}
	for i := 0; i < len(selectGenreLabels); i++ {
		if selectShiboriGenreRect(i).contains(lx, ly) {
			return selectFilterKindGenre, i, true
		}
	}
	return selectFilterKindNone, -1, false
}

// selectFuncPtr 是排序/筛选弹层键盘确认用的目标指针。
func (s *selectState) genreOptionAt(lx, ly float32) int {
	kind, idx, ok := selectShiboriHit(lx, ly)
	if ok && kind == selectFilterKindGenre {
		return idx
	}
	return -1
}

// selectApplyShibori 应用原版 shibori_select 条件：同类同项再点一次取消；点「全ての楽曲」清空全部条件；
// 「全ての譜面」清空等级/通关/评级等谱面条件；「我的收藏」切换收藏筛选。
func (a *App) selectApplyShibori(kind, idx int) {
	s := a.selectUI
	if s == nil {
		return
	}
	keep := ""
	if so := a.selectActiveSong(); so != nil {
		keep = so.Path
	}
	switch kind {
	case selectFilterKindMusic:
		if idx == 0 { // しぼり込み 全ての楽曲：清空全部筛选
			s.filter, s.filterLevel, s.filterClear, s.filterRank, s.filterVer = -1, -1, -1, -1, -1
			s.mylistOnly = false
			s.filterActive = selectFilterKindNone
		} else { // しぼり込み 全ての譜面：清空等级/通关/评级
			s.filterLevel, s.filterClear, s.filterRank = -1, -1, -1
			if s.filterActive == selectFilterKindLevel || s.filterActive == selectFilterKindClear || s.filterActive == selectFilterKindRank {
				s.filterActive = selectFilterKindNone
			}
		}
	case selectFilterKindMyList:
		s.mylistOnly = !s.mylistOnly
		if s.mylistOnly {
			s.filterActive = selectFilterKindMyList
		} else if s.filterActive == selectFilterKindMyList {
			s.filterActive = selectFilterKindNone
		}
	case selectFilterKindGenre:
		if idx < 0 || idx >= len(selectGenreLabels) {
			return
		}
		if s.filter == idx {
			s.filter = -1
			if s.filterActive == selectFilterKindGenre {
				s.filterActive = selectFilterKindNone
			}
		} else {
			s.filter = idx
			s.filterActive = selectFilterKindGenre
		}
	case selectFilterKindLevel:
		if idx < 0 || idx >= 16 {
			return
		}
		if s.filterLevel == idx {
			s.filterLevel = -1
			if s.filterActive == selectFilterKindLevel {
				s.filterActive = selectFilterKindNone
			}
		} else {
			s.filterLevel = idx
			s.filterActive = selectFilterKindLevel
		}
	case selectFilterKindClear:
		if idx < 0 || idx >= len(selectClearLabels) {
			return
		}
		if s.filterClear == idx {
			s.filterClear = -1
			if s.filterActive == selectFilterKindClear {
				s.filterActive = selectFilterKindNone
			}
		} else {
			s.filterClear = idx
			s.filterActive = selectFilterKindClear
		}
	case selectFilterKindRank:
		if idx < 0 || idx >= len(selectRankLabels) {
			return
		}
		if s.filterRank == idx {
			s.filterRank = -1
			if s.filterActive == selectFilterKindRank {
				s.filterActive = selectFilterKindNone
			}
		} else {
			s.filterRank = idx
			s.filterActive = selectFilterKindRank
		}
	case selectFilterKindVer:
		if idx < 0 || idx >= len(selectVerLabels) {
			return
		}
		if s.filterVer == idx {
			s.filterVer = -1
			if s.filterActive == selectFilterKindVer {
				s.filterActive = selectFilterKindNone
			}
		} else {
			s.filterVer = idx
			s.filterActive = selectFilterKindVer
		}
	default:
		return
	}
	s.rebuildOrder(keep)
	s.sortOpen = false
	s.genreOpen = false
	s.hoverFilterOpt = -1
	s.hoverFilterKind = selectFilterKindNone
	s.hoverFilterIdx = -1
	a.selectSE("sys_sort_decide", 0.65)
	a.selectRequestPreview()
}

// selectApplyFilter 保留旧接口：流派筛选（v3.68 起为 7 流派）。
func (a *App) selectApplyFilter(i int) {
	a.selectApplyShibori(selectFilterKindGenre, i)
}

// ── 原版弹层（排序 / 筛选） ────────────────────────────────────────────────

func (s *selectState) sortOptionAt(lx, ly float32) int {
	for i := 0; i < len(selectSortModes); i++ {
		if selectSortRowRect(i).contains(lx, ly) {
			return i
		}
	}
	return -1
}

func (a *App) selectApplySortMode(i int) {
	s := a.selectUI
	if s == nil || i < 0 || i >= len(selectSortModes) {
		return
	}
	keep := ""
	if so := a.selectActiveSong(); so != nil {
		keep = so.Path
	}
	s.sortMode = i
	s.rebuildOrder(keep)
	s.sortOpen = false
	s.genreOpen = false
	s.hoverSortOpt = -1
	a.selectSE("sys_sort_decide", 0.65)
	a.selectRequestPreview()
}

func (a *App) selectClosePopups(sound bool) {
	s := a.selectUI
	if s == nil {
		return
	}
	wasOpen := s.sortOpen || s.genreOpen
	s.sortOpen = false
	s.genreOpen = false
	s.hoverSortOpt = -1
	s.hoverFilterOpt = -1
	s.hoverFilterKind = selectFilterKindNone
	s.hoverFilterIdx = -1
	if wasOpen && sound {
		a.selectSE("sys_window_close", 0.42)
	}
}

// ── 鼠标 / 键盘 / 滚轮输入 ────────────────────────────────────────────────

func (a *App) selectMouseDownWin(x, y float32) {
	s := a.ensureSelectState()
	if a.r == nil || s.starting || s.ready {
		return
	}
	lx, ly, ok := selectLogicalAt(newCanvas(a, a.r), x, y)
	if !ok {
		return
	}
	if s.vsOpen {
		a.selectVSMouseDown(lx, ly)
		return
	}
	// 排序弹层打开时：点选项应用，点弹层外/再次点排序按钮收起。
	if s.sortOpen {
		if i := s.sortOptionAt(lx, ly); i >= 0 {
			a.selectApplySortMode(i)
			return
		}
		if selectSortPopupRect.contains(lx, ly) {
			return
		}
		a.selectClosePopups(true)
		return
	}
	// 筛选弹层（shibori_select_base）打开时：点条件按钮应用，点弹层外/再次点筛选按钮收起。
	if s.genreOpen {
		if kind, idx, ok := selectShiboriHit(lx, ly); ok {
			a.selectApplyShibori(kind, idx)
			return
		}
		if selectShiboriPopupRect.contains(lx, ly) {
			return
		}
		a.selectClosePopups(true)
		return
	}
	// 封面展开菜单打开时优先处理菜单，点其它位置仅收起菜单。
	if s.coverOpen {
		if s.coverAnim >= 0.5 && selectCoverStartRect.contains(lx, ly) {
			s.coverOpen = false
			a.selectOpenVS()
			return
		}
		if s.coverAnim >= 0.5 && selectCoverEditRect.contains(lx, ly) {
			s.coverOpen = false
			a.selectEditChart()
			return
		}
		if selectCoverRect.contains(lx, ly) {
			a.selectToggleCover()
			return
		}
		s.coverOpen = false
		a.selectSE("sys_common_cancel", 0.55)
		return
	}

	// 歌曲目录（底栏左一按钮）/ 刷新 / 子目录开关
	if selectFolderBtnRect.contains(lx, ly) {
		a.selectSE("sys_common_ok", 0.6)
		a.selectChooseFolder()
		return
	}
	// 刷新
	if selectRefreshRect.contains(lx, ly) {
		if s.root != "" {
			a.selectSE("sys_common_ok", 0.6)
			a.startSelectScan()
		}
		return
	}
	// 子目录开关（原页签）：全部曲目（含子目录）⇄ 仅当前目录
	if selectTab0Rect.contains(lx, ly) {
		s.recursive = !s.recursive
		a.selectRecursiveSaved = s.recursive
		a.selectSE("sys_tab_change", 0.6)
		if s.root != "" {
			a.startSelectScan()
		}
		return
	}

	if so := a.selectActiveSong(); so != nil {
		// 封面（点击展开/收起操作菜单）
		if selectCoverRect.contains(lx, ly) {
			a.selectToggleCover()
			return
		}
		// 难度徽章
		if d := s.badgeAt(lx, ly); d >= 0 {
			a.selectSelectDiff(d)
			return
		}
		// 「游玩此乐曲」→ 打开悠久 GMVS 准备画面（再按「プレーを始める」才载入演奏）
		if selectDecideRect.contains(lx, ly) {
			a.selectOpenVS()
			return
		}
	}

	// 排序 / 筛选弹层（原版 sort_select_base / shibori_select_base）；等级/流派等跳转键直接触发。
	// 官方底栏顺序：左侧 絞り込み(筛选) → 並び替え(排序) → 右侧 jump_bt_* 跳转键。
	if selectFilterRect.contains(lx, ly) {
		s.sortOpen = false
		s.genreOpen = true
		s.genreAnim = 0.18
		s.hoverFilterOpt = -1
		s.hoverFilterKind = selectFilterKindNone
		s.hoverFilterIdx = -1
		a.selectSE("sys_window_open", 0.42)
		return
	}
	if selectSortRect.contains(lx, ly) {
		s.genreOpen = false
		s.sortOpen = true
		s.sortAnim = 0.18 // 立即给一帧初值，随后由 selectTick 推到 1（上滑淡入）
		s.hoverSortOpt = -1
		a.selectSE("sys_window_open", 0.42)
		return
	}
	// 底栏右侧 jump_bt_*：按当前排序键是一组不同的跳转按钮。
	if idx := selectJumpAt(s.sortMode, lx, ly); idx >= 0 {
		a.selectJumpBy(s.sortMode, idx)
		return
	}
	// 底部位置条：点击跳转到对应曲目列
	if selectPositionRect.contains(lx, ly) && s.maxCol() > 0 {
		frac := (lx - 22) / (768 - 34 - 22)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		s.snapToCol(float32(int(math.Round(float64(frac*float32(s.maxCol()))))), false)
		return
	}

	// 卡片：按下记录起点，松开时区分点击与横向拖拽
	if slot := s.cardAt(lx, ly); slot >= 0 {
		s.pressCard = slot
		s.dragging = true
		s.dragMoved = false
		s.dragStartX = lx
		s.dragStartScroll = s.scrollX
		return
	}
}

func (a *App) selectMouseMoveWin(x, y float32) {
	s := a.selectUI
	if s == nil || s.scanCh == nil {
		return
	}
	lx, ly, ok := selectLogicalAt(newCanvas(a, a.r), x, y)
	if !ok {
		lx, ly = -1, -1
	}
	if s.vsOpen {
		s.vsHover = selectVSHoverAt(lx, ly)
		return
	}
	if s.sortOpen {
		s.hoverYouCard, s.hoverRivalCard = false, false
		s.hoverSortOpt = s.sortOptionAt(lx, ly)
		return
	}
	if s.genreOpen {
		s.hoverYouCard, s.hoverRivalCard = false, false
		if kind, idx, ok := selectShiboriHit(lx, ly); ok {
			s.hoverFilterKind, s.hoverFilterIdx = kind, idx
			if kind == selectFilterKindGenre {
				s.hoverFilterOpt = idx
			} else {
				s.hoverFilterOpt = -1
			}
		} else {
			s.hoverFilterKind, s.hoverFilterIdx, s.hoverFilterOpt = selectFilterKindNone, -1, -1
		}
		return
	}
	if s.dragging {
		s.hoverYouCard, s.hoverRivalCard = false, false
		dx := lx - s.dragStartX
		if dx > 4 || dx < -4 {
			s.dragMoved = true
		}
		if s.dragMoved {
			sc := s.dragStartScroll - dx
			if sc < 0 {
				sc = 0
			}
			if max := s.maxScroll(); sc > max {
				sc = max
			}
			s.scrollX = sc
			s.scrollFrom, s.scrollTo, s.scrollT = sc, sc, 1
		}
		return
	}
	s.hoverFolder = selectFolderBtnRect.contains(lx, ly)
	s.hoverRefresh = selectRefreshRect.contains(lx, ly)
	s.hoverTab = -1
	if selectTab0Rect.contains(lx, ly) {
		s.hoverTab = 0
	}
	s.hoverCover = false
	s.hoverDecide = false
	s.hoverBadge = -1
	s.hoverStart = false
	s.hoverEdit = false
	if s.coverOpen {
		s.hoverStart = selectCoverStartRect.contains(lx, ly)
		s.hoverEdit = selectCoverEditRect.contains(lx, ly)
	} else if a.selectActiveSong() != nil {
		s.hoverCover = selectCoverRect.contains(lx, ly)
		s.hoverDecide = selectDecideRect.contains(lx, ly)
		s.hoverBadge = s.badgeAt(lx, ly)
	}
	s.hoverSort = selectSortRect.contains(lx, ly)
	s.hoverFilter = selectFilterRect.contains(lx, ly)
	s.hoverLevel = selectJumpAt(s.sortMode, lx, ly)
	s.hoverJump = s.hoverLevel
	s.hoverYouCard = !s.coverOpen && selectProfileLeftRect.contains(lx, ly)
	s.hoverRivalCard = !s.coverOpen && selectProfileRightRect.contains(lx, ly)
	s.hoverCard = -1
	if !s.coverOpen && ly >= selectGridY && ly < selectGridY+4*selectRowStride+selectCardH {
		s.hoverCard = s.cardAt(lx, ly)
	}
}

func (a *App) selectMouseUpWin(x, y float32) {
	s := a.selectUI
	if s == nil || !s.dragging {
		return
	}
	s.dragging = false
	slot := s.pressCard
	s.pressCard = -1
	if s.dragMoved {
		s.dragMoved = false
		col := int(math.Round(float64(s.scrollX / selectCardStride)))
		s.snapToCol(float32(col), false)
		a.selectSE("sys_scrollbar_moves", 0.5)
		return
	}
	if slot < 0 || slot >= len(s.order) {
		return
	}
	if slot == s.sel {
		// 原版官方逻辑：再次点击已选中的乐曲面板 → 循环切换当前曲目的游玩难度
		// （BASIC→MEDIUM→HARD→SPECIAL/WHITE HARD；封面菜单仍由点击左上方封面展开）。
		a.selectCycleSelectedDiff()
		return
	}
	a.selectSelectSlot(slot, true)
}

func (a *App) selectWheel(delta int) bool {
	s := a.selectUI
	if s == nil || !s.active || delta == 0 || len(s.order) == 0 || s.starting || s.ready {
		return false
	}
	if s.sortOpen || s.genreOpen {
		return true
	}
	cur := int(math.Round(float64(s.scrollTo / selectCardStride)))
	if delta < 0 {
		cur++
	} else {
		cur--
	}
	if cur < 0 {
		cur = 0
	}
	if mc := s.maxCol(); cur > mc {
		cur = mc
	}
	if float32(cur)*selectCardStride != s.scrollTo {
		s.snapToCol(float32(cur), false)
		a.selectSE("sys_scrollbar_moves", 0.5)
	}
	return true
}

func (a *App) selectKeyDown(vk uint32, mods uint32) bool {
	s := a.ensureSelectState()
	if s.starting || s.ready {
		return true
	}
	if s.vsOpen {
		return a.selectVSKeyDown(vk)
	}
	if s.sortOpen || s.genreOpen {
		switch vk {
		case win32.VK_ESCAPE:
			a.selectClosePopups(true)
		case vkReturn:
			if s.sortOpen && s.hoverSortOpt >= 0 {
				a.selectApplySortMode(s.hoverSortOpt)
			} else if s.genreOpen {
				if s.hoverFilterKind != selectFilterKindNone {
					a.selectApplyShibori(s.hoverFilterKind, s.hoverFilterIdx)
				} else if s.hoverFilterOpt >= 0 {
					a.selectApplyFilter(s.hoverFilterOpt)
				}
			}
		case 0x26: // ↑
			if s.sortOpen {
				if s.hoverSortOpt > 0 {
					s.hoverSortOpt--
				} else {
					s.hoverSortOpt = len(selectSortModes) - 1
				}
			} else {
				if s.hoverFilterOpt > 0 {
					s.hoverFilterOpt--
				} else {
					s.hoverFilterOpt = len(selectGenreLabels) - 1
				}
			}
		case 0x28: // ↓
			if s.sortOpen {
				if s.hoverSortOpt < len(selectSortModes)-1 {
					s.hoverSortOpt++
				} else {
					s.hoverSortOpt = 0
				}
			} else {
				if s.hoverFilterOpt < len(selectGenreLabels)-1 {
					s.hoverFilterOpt++
				} else {
					s.hoverFilterOpt = 0
				}
			}
		}
		return true
	}
	if s.coverOpen {
		switch vk {
		case win32.VK_ESCAPE:
			s.coverOpen = false
			a.selectSE("sys_common_cancel", 0.55)
		case vkReturn:
			s.coverOpen = false
			a.selectOpenVS()
		case 'E':
			s.coverOpen = false
			a.selectEditChart()
		}
		return true
	}
	switch vk {
	case win32.VK_ESCAPE:
		a.exitSelectScreen()
	case vkReturn:
		a.selectOpenVS()
	case 'E':
		a.selectEditChart()
	case ' ':
		a.selectToggleCover()
	case win32.VK_LEFT:
		a.selectMoveSlot(s.sel - selectGridCols)
	case win32.VK_RIGHT:
		a.selectMoveSlot(s.sel + selectGridCols)
	case 0x26:
		if s.sel%selectGridCols > 0 {
			a.selectMoveSlot(s.sel - 1)
		}
	case 0x28:
		if s.sel%selectGridCols < selectGridCols-1 {
			a.selectMoveSlot(s.sel + 1)
		}
	case 0x74:
		if s.root != "" {
			a.startSelectScan()
		}
	}
	return true
}

func (a *App) selectMoveSlot(slot int) {
	s := a.selectUI
	if s == nil || slot < 0 || slot >= len(s.order) {
		return
	}
	if slot != s.sel {
		s.sel = slot
		s.coverOpen = false
		s.mainAnim = 0
		s.selAnim = 0
		s.snapToCol(float32(slot/selectGridCols), false)
		a.selectSE("sys_common_cursor", 0.55)
		a.selectRequestPreview()
	}
}

// selectCoverAnimEase 返回封面菜单展开的缓动进度（0..1）。
func (s *selectState) coverAnimEase() float32 {
	t := s.coverAnim
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return 1 - (1-t)*(1-t)
}
