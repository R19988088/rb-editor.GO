package ui

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"strconv"
	"time"

	"rbeditor/internal/assets"
	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

const (
	fontUI   = "Inter"
	fontMono = "Cascadia Mono"
	// v3.72：悠久 UI 的两款内嵌动态字体（render/fonts.go 私有 DirectWrite 字体集合，绝不烘焙成贴图）。
	fontSerif = render.FontWenYuan    // 文渊宋体（标题 / 曲名 / 难度 / 面板正文）
	fontRound = render.FontJiangCheng // 江城圆体（底栏按钮 / 提示 / 状态）
)

// 主题色（对应 styles.css :root 与各组件字面色）。
var (
	colBg      = render.Hex(0x070a0f)
	colPanel   = render.Hex(0x0d131c)
	colPanel2  = render.Hex(0x111926)
	colLine    = render.Hex(0x202b3c)
	colLineSft = render.Hex(0x17202e)
	colText    = render.Hex(0xe9f0fa)
	colMuted   = render.Hex(0x7d8ba2)
	colMuted2  = render.Hex(0x5b687e)
	colRed     = render.Hex(0xff3d5f)
	colBlue    = render.Hex(0x2fa4ff)
	colGold    = render.Hex(0xffc451)
)

type appKey struct {
	text string
	size float32
	fam  string
}

type textKey struct {
	text   string
	family string
	size   float32
	weight int
}

// App 持有界面运行时状态与渲染缓存。
type App struct {
	State State
	r     *render.Renderer

	loaded bool
	tiBg   image.Image

	widths  map[textKey]float32
	heights map[appKey]float32

	tbScroll float32
	tbMax    float32
	scrollX  float32

	// 顶部菜单栏交互状态
	menuOpen     int
	menuHoverBtn int
	menuHoverItm int
	githubHover  bool
	diffHover    int
	// v3.29：编辑器皮肤（经典 5 代 / 悠久 6 代），顶栏切换；0 = 悠久（demoSkinReflesia）。
	editorSkin         demoSkin
	editorSkinHoverBtn int              // 0 无，1 经典，2 悠久
	demoFrameStyle     int              // v3.54：悠久演奏模式街机框体风格（0..5 → gmframe_00..05）
	demoAvatarYou      int              // v3.61：悠久演奏框体左下 YOU 头像（characard_s_000..085，随机）
	demoAvatarRival    int              // v3.61：悠久演奏框体右下 RIVAL 头像（characard_s_000..085，随机）
	demoYouName        string           // v3.65：悠久框体左下玩家名（默认随机，player.txt 可固定）
	demoRivalName      string           // v3.65：悠久框体右下对手名
	demoYouShop        string           // v3.65：悠久框体左下店铺名
	demoRivalShop      string           // v3.65：悠久框体右下店铺名
	demoBestAR         map[string]int   // v3.63：本次会话内各曲目/难度的历史最佳达成率（×100 bp），用于结算 PREV BEST
	diffDrag           *diffDragState   // 顶部难度页签按下/左右拖拽（调该难度的等级 1..12）
	offDrag            *offsetDragState // 右侧栏「谱面 offset」字段拖拽调值
	offClick           offsetClickInfo  // 上次在「谱面 offset」字段上按下的时间/位置（双击判定）

	// P5 编辑交互（瞬时状态，不参与保存）
	diffStore    map[chart.Difficulty]chartSnapshot
	history      map[chart.Difficulty]*historyState
	lastTouchKey string
	lastTouchAt  time.Time
	clip         *chart.Clip
	hoverLinks   []string
	pendingSrc   string
	pendingPos   pt
	hasPending   bool
	slideStart   *slideStartState
	slidePos     pt
	hasSlidePos  bool
	drag         *dragBox
	hold         *holdRef
	bpmDrag      *bpmDragState
	barDrag      *barDragState // Ctrl 拖拽小节线（拉伸重算 BPM）
	selBar       int           // 选中的小节起点线（0 起小节序号；-1 无）
	meterFocus   int           // 拍号卡片输入焦点：0 无，1 分子，2 分母
	meterInputs  [2]*textInput // 拍号分子/分母输入框
	meterBoxes   [2]render.Rect
	speedDrag    *speedDragState
	prompt       *promptState
	modal        *modalState
	coverSeq     int

	// 左下「下落速度」分子输入 / 分音下拉（P6 补齐 C 节最后两个控件）
	speedInRect  render.Rect
	speedSelRect render.Rect
	speedEdit    bool
	speedText    string
	speedDenOpen bool
	denItems     []denItem

	scrimImg     string
	hoverTip     string
	hoverTipX    float32
	hoverTipY    float32
	mouseInField bool

	// 编辑器通用悬停提示（工具栏 / 播放条 / 缩放栏，见 uitip.go）
	uiTip         string
	uiTipX        float32
	uiTipY        float32
	uiTipLines    []string
	uiTipLinesFor string
	lastStampMs   int64

	bgName string
	bgW    int
	bgH    int
	bgPix  []byte

	// P7 外壳状态：工程数据（元信息/原始包/音频字节/密钥）与异步音频/设置/提示
	project      projectState
	hwnd         uintptr
	engine       *audio.Engine
	audioEpoch   int
	audioSlot    audioResultSlot
	toastText    string
	toastErr     bool
	toastUntil   time.Time
	settingsPath string
	settingsOn   bool
	lastSettings string

	// 播放条 / 音量 / 延迟输入交互状态
	seeking    bool
	fieldScrub *fieldScrubState // 拖拽中间判定线/标尺尺子调节进度（松开后空格从当前位置继续播放）
	volDrag    int              // 0 无，1 音乐，2 打击音

	// v3.57：编辑器波形显示（高分辨率包络 + 分块位图缓存，滚动时只重建边缘块）
	waveHi    *waveformHi
	waveCache waveCache

	// 右侧栏（歌曲信息 / 音频 / 偏移补偿）
	rpInputs     []*textInput
	rpFocus      int     // -1 无焦点，否则 rpInputs 下标
	rpOffsetBase float64 // 聚焦偏移补偿前的值（Esc 取消时还原）
	rpScroll     float32
	pendingAudio *pendingAudioLoad

	// 游戏演示模式（右下角悬浮按钮进入，自动演奏；demo.go）
	demo         *demoState
	demoBtnHover bool

	// 游戏模式 classic 皮肤（v2.0，gameskin 懒加载；gm_demo.go）
	gmRT *gmRuntime
	// HUD 官方字形文字位图缓存顺序（drawOfficialGlyphText），超上限时释放最旧位图
	glyphOrder []string
	// 演奏精灵空闲预烘焙队列（demoPrebakeStep）：在选曲/编辑器空闲帧分批烘焙并上传演奏中首次用到的序列/特效精灵
	prebakeInit  bool
	prebakeItems []gmPrebakeItem
	prebakeIdx   int
	prebakeW     float32
	prebakeH     float32

	// 游戏模式声效库（v3.24，内嵌官方 SHOT/SE 解码 + 独立音效队列；demo_se.go）
	demoSE *demoSEBank

	// v3.64：悠久选曲画面（5 代/6 代原版 MUSIC SELECT 皮肤 UI）；select.go / select_ui.go
	selectUI     *selectState
	selectBtnHov bool
	// 选曲「开始游戏」：等新载入的音频解码/应用完成后再进入演示，避免开场无声
	pendingDemoStart bool
	pendingDemoSpeed float64 // v3.68：GMVS 画面选择的ハイスピード（0 表示用默认 2.0）
	audioLoadedEpoch int
	// v3.66：页面切换淡入动画（编辑器/选曲/演示之间）与记住的选曲目录
	screenFade           float32
	selectRootSaved      string
	selectRecursiveSaved bool
	// v3.67：独立游戏窗口模式（选曲/演奏/结算保持 768×1360 纵向比例），编辑谱面另起编辑器进程
	standaloneGameWindow bool
	spawnEditor          func(path string, diff int) error
	spawnGame            func() error // 编辑器窗口点「选曲」：另起独立游戏窗口（v3.67）
	quitFn               func()       // 独立游戏窗口在选曲根层按 Esc：退出整个游戏窗口（v3.67）
}

// New 创建界面实例并登记内嵌素材。
func New(r *render.Renderer) *App {
	a := &App{
		State:        DefaultState(),
		r:            r,
		widths:       make(map[textKey]float32),
		heights:      make(map[appKey]float32),
		menuOpen:     -1,
		menuHoverBtn: -1,
		menuHoverItm: -1,
		diffHover:    -1,
		diffStore:    make(map[chart.Difficulty]chartSnapshot),
		rpFocus:      -1,
		selBar:       -1,
		audioEpoch:   1,
		demoFrameStyle: demoRFFrameStyle, // v3.77：默认 gmframe05 深紫框体
		// v3.66：选曲目录默认含子目录（与 selectState.recursive 默认 true 一致）
		selectRecursiveSaved: true,
		project: projectState{
			audioName: "bgm.m4a",
			keyName:   "K1",
		},
	}
	a.rpInitInputs()
	a.loadAssets()
	return a
}

func (a *App) loadAssets() {
	if a.loaded || a.r == nil {
		return
	}
	a.loaded = true
	for _, name := range assets.Names() {
		data, err := assets.Read(name)
		if err != nil {
			continue
		}
		key := name
		if n := len(key); n > 4 && key[n-4] == '.' {
			key = key[:n-4]
		}
		if name == "colette/ti_bg.png" {
			if img, err := png.Decode(bytes.NewReader(data)); err == nil {
				a.tiBg = img
			}
		}
		_ = a.r.AddImage(key, data)
	}
	demoInstallClearBg(a.r)
}

// canvas 是一帧绘制的轻量上下文。
type canvas struct {
	*App
	r     *render.Renderer
	w, h  float32
	scale float32
	bw    float32 // 1 CSS px 边框在当前 DPI 下的物理对齐宽度（165% 等非整数缩放时为 1 物理像素）
	// v3.26：全局平移偏移（BigBang 命中震屏）。pushRotate/resetTransform 都会把该偏移叠回去，
	// 使震屏区域内所有绘制（含旋转/图片/文字）保持一致位移。
	ox, oy float32
}

func newCanvas(a *App, r *render.Renderer) *canvas {
	w, h := r.Size()
	sc := r.Scale()
	if sc <= 0 {
		sc = 1
	}
	px := math.Floor(float64(sc))
	if px < 1 {
		px = 1
	}
	return &canvas{App: a, r: r, w: w, h: h, scale: sc, bw: float32(px / float64(sc))}
}

// snap 把 CSS 坐标对齐到最近物理像素边界（Chromium 实心盒绘制按物理像素对齐）。
func (c *canvas) snap(v float32) float32 {
	return float32(math.Round(float64(v*c.scale))) / c.scale
}

// snapRect 返回四边对齐到物理像素的矩形。
func (c *canvas) snapRect(l, t, w, h float32) render.Rect {
	pl := c.snap(l)
	pt := c.snap(t)
	pr := c.snap(l + w)
	pb := c.snap(t + h)
	if pr < pl {
		pr = pl
	}
	if pb < pt {
		pb = pt
	}
	return render.Rect{L: pl, T: pt, R: pr, B: pb}
}

func rect(l, t, w, h float32) render.Rect {
	return render.Rect{L: l, T: t, R: l + w, B: t + h}
}

// fillSnap 绘制对齐物理像素的实心矩形。
func (c *canvas) fillSnap(l, t, w, h float32, col render.Color) {
	c.r.FillRect(c.snapRect(l, t, w, h), col)
}

// fillRaw 绘制不做像素对齐的矩形（细线、需要亚像素抗锯齿的覆盖层）。
func (c *canvas) fillRaw(l, t, w, h float32, col render.Color) {
	c.r.FillRect(rect(l, t, w, h), col)
}

// fill 绘制普通矩形（默认对齐物理像素）。
func (c *canvas) fill(l, t, w, h float32, col render.Color) {
	c.fillSnap(l, t, w, h, col)
}

// roundBox 绘制圆角实心矩形。
func (c *canvas) roundBox(l, t, w, h, rad float32, col render.Color) {
	c.r.FillRoundedRect(c.snapRect(l, t, w, h), rad, rad, col)
}

// roundBoxBorder 绘制 CSS 风格的圆角边框盒（边框在盒内，1 物理像素宽）。
func (c *canvas) roundBoxBorder(l, t, w, h, rad float32, fill, border render.Color, bw float32) {
	r := c.snapRect(l, t, w, h)
	if r.W() <= 0 || r.H() <= 0 {
		return
	}
	if fill.A > 0 && r.W() > 2*bw && r.H() > 2*bw {
		ir := render.Rect{L: r.L + bw, T: r.T + bw, R: r.R - bw, B: r.B - bw}
		irr := rad - bw
		if irr < 0 {
			irr = 0
		}
		c.r.FillRoundedRect(ir, irr, irr, fill)
	}
	if border.A > 0 {
		c.r.FillRoundedRing(r, rad, rad, bw, border)
	}
}

// linearGrad 绘制垂直（vertical=true）或水平线性渐变矩形（自动对齐物理像素）。
func (c *canvas) linearGrad(l, t, w, h float32, vertical bool, stops ...render.Stop) {
	r := c.snapRect(l, t, w, h)
	if vertical {
		c.r.FillLinearGradient(r, r.L, r.T, r.L, r.B, stops...)
	} else {
		c.r.FillLinearGradient(r, r.L, r.T, r.R, r.T, stops...)
	}
}

// circle 绘制实心圆。
func (c *canvas) circle(cx, cy, rad float32, col render.Color) {
	c.r.FillEllipse(cx, cy, rad, rad, col)
}

// angleGrad 按 CSS linear-gradient(<deg>) 角度绘制圆角矩形渐变。
func (c *canvas) angleGrad(l, t, w, h, rad, deg float32, stops ...render.Stop) {
	rr := c.snapRect(l, t, w, h)
	rad2 := deg * math.Pi / 180
	dx := float32(math.Sin(float64(rad2)))
	dy := float32(-math.Cos(float64(rad2)))
	length := float32(math.Abs(float64(w*dx))) + float32(math.Abs(float64(h*dy)))
	cx, cy := l+w/2, t+h/2
	x1, y1 := cx-dx*length/2, cy-dy*length/2
	x2, y2 := cx+dx*length/2, cy+dy*length/2
	c.r.FillRoundedGradient(rr, rad, rad, x1, y1, x2, y2, stops...)
}

func (c *canvas) textStyle(size float32, weight int, col render.Color) render.TextStyle {
	return render.TextStyle{Family: fontUI, Size: size, Weight: weight, Color: col, NoClip: true}
}

func (c *canvas) monoStyle(size float32, weight int, col render.Color) render.TextStyle {
	return render.TextStyle{Family: fontMono, Size: size, Weight: weight, Color: col, NoClip: true}
}

// text 在矩形内绘制文本（默认单行、不裁剪）。
func (c *canvas) text(s string, r render.Rect, st render.TextStyle) {
	if s == "" {
		return
	}
	if st.Family == "" {
		st.Family = fontUI
	}
	st.NoClip = true
	c.r.Text(s, r, st)
}

// textLeft 在 (x, y) 左上角绘制单行文本，行盒高 lh。
func (c *canvas) textLeft(s string, x, y, lh float32, st render.TextStyle) {
	if s == "" {
		return
	}
	if st.Family == "" {
		st.Family = fontUI
	}
	st.NoClip = true
	c.r.Text(s, render.Rect{L: x, T: y, R: x + 4000, B: y + lh}, st)
}

// measure 返回文本宽度（带缓存，含尾随空白）。
func (a *App) measure(s string, st render.TextStyle) float32 {
	if s == "" {
		return 0
	}
	fam := st.Family
	if fam == "" {
		fam = fontUI
	}
	wt := st.Weight
	if wt <= 0 {
		wt = 400
	}
	k := textKey{text: s, family: fam, size: st.Size, weight: wt}
	if w, ok := a.widths[k]; ok {
		return w
	}
	w, _ := a.r.Measure(s, st)
	a.widths[k] = w
	return w
}

// measureHeight 返回字体自然行高（DWrite 布局高度）。
func (a *App) measureHeight(s string, st render.TextStyle) float32 {
	fam := st.Family
	if fam == "" {
		fam = fontUI
	}
	wt := st.Weight
	if wt <= 0 {
		wt = 400
	}
	k := appKey{text: s, size: st.Size, fam: fam}
	if h, ok := a.heights[k]; ok {
		return h
	}
	// 行高使用常规字重测量：与 Chromium 「line-height: normal」按字体度量（而非合成粗体）取高的行为对齐。
	st2 := st
	st2.Family = fam
	st2.Weight = 400
	_, h := a.r.Measure(s, st2)
	a.heights[k] = h
	return h
}

// lh 返回与 Chromium 一致的自然行盒高度：按字体行高四舍五入到物理像素。
func (c *canvas) lh(s string, size float32, weight int) float32 {
	h := c.measureHeight(s, render.TextStyle{Size: size, Weight: weight})
	// 纯 CJK（量化/下落速度）用正文文本测一次，拉丁文本自身的度量保持原样。
	return float32(math.Round(float64(h*c.scale))) / c.scale
}

// lhUI 测常见中文/混排标题的行盒。
func (c *canvas) lhText(s string, size float32, weight int) float32 {
	return c.lh(s, size, weight)
}

// monoLH 返回 Cascadia Mono 的自然行盒（按 Chromium 在 175% 等缩放下的整像素行高实测校准）。
func (c *canvas) monoLH(size float32) float32 {
	// 先用 DWrite 高度量化到物理像素，再校准 Chrome 对等宽字体单独舍入造成的 1 物理像素差。
	h := c.measureHeight("00:00.000", render.TextStyle{Family: fontMono, Size: size})
	px := math.Round(float64(h * c.scale))
	if size >= 10.5 && size < 12.5 {
		px = math.Round(float64(12.78*c.scale)) + 1
	}
	return float32(px) / c.scale
}

// trackedWidth 返回带字距的文本宽度（CSS letter-spacing 会在最后一个字符后也保留间距）。
func (a *App) trackedWidth(s string, st render.TextStyle, ls float32) float32 {
	if s == "" {
		return 0
	}
	if ls == 0 {
		return a.measure(s, st)
	}
	runes := []rune(s)
	var total float32
	for _, ru := range runes {
		total += a.measure(string(ru), st) + ls
	}
	return total
}

// drawTracked 绘制带 CSS letter-spacing 的单行文本。
// align: 0 左（x 为起点）, 1 居中（x 为中心）, 2 右（x 为右边界，含尾随字距）。
func (c *canvas) drawTracked(s string, x, y, boxH float32, st render.TextStyle, ls float32, align int) {
	if s == "" {
		return
	}
	if ls == 0 {
		st.Family = fontUI
		st.NoClip = true
		if align == 1 {
			st.Align = 1
			c.text(s, render.Rect{L: x - 500, T: y, R: x + 500, B: y + boxH}, st)
		} else if align == 2 {
			st.Align = 2
			c.text(s, render.Rect{L: x - 500, T: y, R: x, B: y + boxH}, st)
		} else {
			c.textLeft(s, x, y, boxH, st)
		}
		return
	}
	total := c.trackedWidth(s, st, ls)
	start := x
	if align == 1 {
		start = x - total/2
	} else if align == 2 {
		start = x - total
	}
	st.NoClip = true
	cur := start
	for _, ru := range s {
		ch := string(ru)
		w := c.measure(ch, st)
		if ru != ' ' {
			c.r.Text(ch, render.Rect{L: cur, T: y, R: cur + w + 2, B: y + boxH}, st)
		}
		cur += w + ls
	}
}

// Render 绘制完整界面（每帧由主循环调用）。
func (a *App) Render() {
	if a.r == nil {
		return
	}
	c := newCanvas(a, a.r)
	// 游戏演示模式：整窗切换为游戏场地视图（自动演奏）
	if a.demo != nil && a.demo.active {
		a.drawDemo(c)
		a.drawScreenFade(c)
		return
	}
	// v3.64：悠久选曲画面（768×1208 可视布局等比居中，背景铺满整窗）
	if a.selectUI != nil && a.selectUI.active {
		a.drawSelectScreen(c)
		a.drawScreenFade(c)
		return
	}
	c.r.FillRect(rect(0, 0, c.w, c.h), colBg)
	workTop := c.snap(menuBarH)
	c.r.PushClip(render.Rect{L: 0, T: workTop, R: c.w, B: c.h})
	a.drawToolbar(c)
	a.drawStage(c)
	a.drawRightPanel(c)
	c.r.PopClip()
	a.drawMenuBar(c)
	// 右下角「游戏演示」悬浮按钮（弹窗 / 输入提示打开时隐藏）
	if a.modal == nil && a.prompt == nil {
		a.drawSelectButton(c)
		a.drawDemoButton(c)
	}
	if a.prompt == nil && a.menuOpen < 0 && a.uiTip != "" {
		a.drawEditorHoverTip(c)
	}
	if a.modal != nil {
		a.drawModal(c)
	}
	if a.prompt != nil {
		a.drawPrompt(c)
	}
	if a.toastText != "" {
		a.drawToast(c)
	}
	a.drawScreenFade(c)
}

func (c *canvas) strconvI(v int) string { return strconv.Itoa(v) }

// rgba 用浮点分量（0-255 与 0-1 alpha）构造颜色。
func rgba(r, g, b, a float32) render.Color {
	return render.Color{R: r / 255, G: g / 255, B: b / 255, A: a}
}
