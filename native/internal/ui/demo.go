package ui

import (
	"math"
	"sort"
	"strconv"
	"time"

	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

// ── 游戏演示模式（自动演奏）────────────────────────────────────────────────
//
// 右下角悬浮按钮进入：全窗口切换为「游戏场地」视图，按谱面时间自动跑完整首曲子——
// 音符沿原版 ReflecBeatNext 的折返轨迹（FoldedFlight）飞向判定线，到点自动命中并
// 结算连击，同时复用编辑器音频引擎播放 BGM 与打击音（有音频时以引擎时钟为准，
// 没有音频时退回墙钟）。空格 暂停/继续，R 重播，Esc 或右上角按钮返回编辑器。
//
// 轨迹公式来自对 ReflecBeatNext v1.2.0 libandroid_platform.so 的反推
// （见仓库根目录《轨道算法-反推-v1.2.0.md》§4 / §6 / §7 / §10）：
//
//	x = C + (1-2C)·fold(u0 + (u1-u0)·k)
//	y = yStart + (yEnd-yStart)·k
//	k = (t - start) / (hit - start)，start = hit - fly
//
// v1.9.0 按 .so 与 APK 内 y1.y0.a()（rbff → Chart JSON 转换器）继续反推后改正的「角度」：
//   - 折返墙内缩 C 不是常数：JudgeEngine ctor 按设置取三档线性系数（见 demoCurveFor）；
//   - TOP（绿球，kind=2）：spawnX = 0.5（正中起飞）、lane = 0、x1 = topLaneCenters[topLane]，
//     落点是上排 yEnd = 1 − 199/722 —— 斜着飞向自己的 TOP 轨；
//   - 主轨普通音符：bounces = 0（不折返），x0 = 随机一条主轨中心，x1 = 自己的轨中心；
//   - 主轨长按：与前后最近命中时刻差 ≥180ms 时 bounces 随机取 {−1,0,+1}，否则 0；
//   - slide（C0 kind 2..4）：isVertical → spawnX = laneX、lane = 0，垂直直落。
//
// 场地坐标 → 屏幕像素 一并照 rbcore::Viewport 复刻（makeViewport / courtToScreen）：
//
//	unit    = min(W/640, H/1024)            （FullScreen，无系统栏内缩，速度 1x）
//	boxW    = unit·640，boxH = H            （宽屏时场地居中留黑，竖屏铺满）
//	runway  = 1024 − 302 = 722              （stageRunwayUnits）
//	屏幕 x  = boxLeft + court.x · boxW
//	屏幕 y  = boxBottom − unit·(laserInset + runway) + court.y · unit·runway   （laserInset = 151）
//
// 即 court.y=1 是主判定线（在 box 底边上方 151·unit 的「laser」触控带之上），
// court.y=0.137 起飞、向 y 增大方向（屏幕下方）飞行；TOP 音符终点 y = 1 − 199/722。
// 2P（红蓝双侧都有音符）时仍是一块全屏 Viewport（.so：makeViewport 不读 ViewportMode，frame 只调一次
// glViewport(0,0,w,h)）：1P 红正向，2P 蓝把同一份 court 坐标按 (1−x, 1−y) 旋转 180° 叠画（buildSceneSnapshot
// 里 side==1 的音符/圆盘整体取 1−）；绿球（TOP）从正中（spawnX = 0.5）斜飞到自己的 TOP 轨。

const (
	demoH       = 722.0             // stageRunwayUnits：速度 1.0 → 1024 − 302
	demoYStart  = 99.0 / demoH      // 起飞点 y ≈ 0.1371
	demoYEndTop = 1.0 - 199.0/demoH // 上排音符终点 y ≈ 0.7244
	demoLaneW   = 7.0 / 54.0        // 主轨宽度（归一化；相邻中心距同为 7/54）

	demoRefW      = 640.0  // Viewport 参考宽（court 单位）
	demoRefH      = 1024.0 // Viewport 参考高（court 单位）
	demoRunwayRaw = 1024.0
	demoLaserRaw  = 151.0 // effectivePlayerLaserInset：FullScreen 且无 offset 时恒为 151
	demoLaserMin  = 151.0

	// demoPocketRadius 上排三圆圈（.so topPocket，element=2）的半径（court x 单位）：
	// buildSceneSnapshot 传 double 0.05625（.rodata 0x123d18），radiusPx = r·vp.dx，
	// 所以屏幕直径 = 2·0.05625·runX = 0.1125·boxW。位置固定在 court (0.11/0.5/0.89, demoYEndTop)：
	// y = 1 − 199/max(320, runway)，与上排判定线重合；中轨圆圈仅在谱面用到中上轨时发。
	demoPocketRadius = 0.05625

	// demoCurveMode / demoCurveV：JudgeEngine ctor 里 curve 取自设置（this+0x2c 档位、
	// this+0x68 数值 v，范围 420..720 —— engine+0xd18 的初值就是 420）。应用实际传值未坐实，
	// 这里取默认值档位 0、v=420（三档公式都已实现，见 demoCurveFor）。
	demoCurveMode = 0
	demoCurveV    = 420.0
)

// FoldedFlight 的折返墙内缩 C（JudgeEngine ctor，decompiled 59658–59713）：
//
//	t = clamp01((v − 420) / 300)
//	mode 0: max(0.040625, 0.057432432432432436 − 0.016807432432432434·t)
//	mode 1: max(0.0484375, 0.06756756756756757 − 0.01913006756756757·t)
//	mode 2: max(0.05625,  0.08108108108108109 − 0.024831081081081084·t)
//
// t == 1 时直接取各档下限（.rodata 0x23d18 / 0x240d0 / 0x23df0 / 0x23dd8 / 0x23f60 /
// 0x23d58 / 0x23fd0 / 0x23d48 / 0x24020 的原始 double）。
var (
	demoCurveFloor  = [3]float64{0.040625, 0.0484375, 0.05625}
	demoCurveSlope  = [3]float64{-0.016807432432432434, -0.01913006756756757, -0.024831081081081084}
	demoCurveAtZero = [3]float64{0.057432432432432436, 0.06756756756756757, 0.08108108108108109}
	demoCurve       = demoCurveFor(demoCurveMode, demoCurveV)
)

func demoCurveFor(mode int, v float64) float64 {
	if mode < 0 || mode > 2 {
		mode = 0
	}
	t := demoClamp01((v - 420.0) / 300.0)
	if t == 1.0 {
		return demoCurveFloor[mode]
	}
	c := demoCurveAtZero[mode] + demoCurveSlope[mode]*t
	if c < demoCurveFloor[mode] {
		c = demoCurveFloor[mode]
	}
	return c
}

// demoCourtView 是单侧场地的 Viewport（court 坐标 → 屏幕像素）。
// 屏幕坐标 = (x0 + court.x·dx, y0 + court.y·dy)；dx/dy 为负即 180° 镜像（2P 上方场）。
type demoCourtView struct {
	side                   chart.Side
	flipped                bool
	boxL, boxT, boxR, boxB float32 // 视口 box（屏幕像素）
	unit                   float64
	x0, y0                 float64
	dx, dy                 float64
}

// makeDemoCourtView 复刻 rbcore::makeViewport(mode=FullScreen, W=w, H=h, insets=0,
// container 默认值, speed=1, !special, offset=0)：返回一块 w×h 区域内的场地映射。
func makeDemoCourtView(side chart.Side, areaX, areaY, w, h float32, flipped bool) demoCourtView {
	v := demoCourtView{side: side, flipped: flipped}
	if w <= 0 || h <= 0 {
		return v
	}
	unit := math.Min(float64(w)/demoRefW, float64(h)/demoRefH)
	if unit <= 0 {
		return v
	}
	boxW := unit * demoRefW
	boxH := math.Max(float64(h), unit*demoRefH)
	// makeViewport：refH = max(H/unit, 1024) → boxH = max(H, 1024·unit)；H 不足时 box 垂直居中。
	boxL := float64(areaX) + (float64(w)-boxW)*0.5
	boxT := float64(areaY) + (float64(h)-boxH)*0.5
	boxR, boxB := boxL+boxW, boxT+boxH

	// effectivePlayerLaserInset(refH, false, offset=0)：min(max(0.5·refH − 310, 151), 151) = 151。
	refH := boxH / unit
	laser := math.Max(0.5*refH-310.0, demoLaserMin)
	if laser > demoLaserRaw {
		laser = demoLaserRaw
	}
	runway := demoRunwayRaw - 302.0 // 722

	v.boxL, v.boxT, v.boxR, v.boxB = float32(boxL), float32(boxT), float32(boxR), float32(boxB)
	v.unit = unit
	if flipped {
		// 180° 旋转：court.x=0 在 box 右缘，court.y=0 在下方、y=1 判定线贴近 box 顶边。
		v.x0, v.dx = boxR, -boxW
		v.y0, v.dy = boxT+unit*(laser+runway), -unit*runway
	} else {
		v.x0, v.dx = boxL, boxW
		v.y0, v.dy = boxB-unit*(laser+runway), unit*runway
	}
	return v
}

// pt 把 court 坐标换算成屏幕像素。
func (v demoCourtView) pt(cx, cy float64) (float32, float32) {
	return float32(v.x0 + cx*v.dx), float32(v.y0 + cy*v.dy)
}

func (v demoCourtView) xAt(cx float64) float32 { return float32(v.x0 + cx*v.dx) }

func (v demoCourtView) lineY(cy float64) float32 { return float32(v.y0 + cy*v.dy) }

// runX 是 court x ∈ [0,1] 的屏幕宽度（像素）。
func (v demoCourtView) runX() float32 {
	d := v.dx
	if d < 0 {
		d = -d
	}
	return float32(d)
}

// runY 是 court y ∈ [0,1] 的屏幕高度（像素）。
func (v demoCourtView) runY() float32 {
	d := v.dy
	if d < 0 {
		d = -d
	}
	return float32(d)
}

func (v demoCourtView) valid() bool { return v.boxR > v.boxL && v.runX() > 1 }

var (
	// 7 条主轨中心：y0 静态表 f11394n（.rodata 0x2f968 原始 double，非 6/54 近似值）
	demoMainX = [7]float64{0.1111, 0.2407, 0.3704, 0.5, 0.6296, 0.7593, 0.8889}
	// 3 条 TOP 轨中心：0.11 / 0.5 / 0.89（y0 静态表 f11393m / .rodata 0x2f950）
	demoTopX = [3]float64{0.11, 0.5, 0.89}
)

// 右下角「游戏演示」悬浮按钮（编辑器界面）。
const (
	demoBtnW    float32 = 126
	demoBtnH    float32 = 42
	demoBtnOffX float32 = 18
	demoBtnOffY float32 = 18
	demoFabLift float32 = demoBtnH + 12 // 提示条（toast）上移量，避开悬浮按钮
)

func (a *App) demoButtonRect(c *canvas) uiRect {
	return uiRect{
		L: c.w - demoBtnOffX - demoBtnW, T: c.h - demoBtnOffY - demoBtnH,
		R: c.w - demoBtnOffX, B: c.h - demoBtnOffY,
	}
}

// demoButtonHit 命中测试右下角「游戏演示」按钮（与 drawDemoButton 共用几何）。
func (a *App) demoButtonHit(x, y float32) bool {
	if a.r == nil {
		return false
	}
	return a.demoButtonRect(newCanvas(a, a.r)).contains(x, y)
}

// drawDemoButton 绘制编辑器右下角的悬浮按钮（红 → 橙 → 金渐变胶囊 + 播放三角）。
func (a *App) drawDemoButton(c *canvas) {
	r := a.demoButtonRect(c)
	x, y, w, h := r.L, r.T, r.w(), r.h()
	const rad float32 = 21
	// 投影
	for i := 3; i >= 1; i-- {
		e := float32(i) * 2.5
		dy := float32(i) * 2
		c.r.FillRoundedRect(render.Rect{L: x - e, T: y + dy, R: x + w + e, B: y + h + dy + e*0.5}, rad+e, rad+e,
			render.Color{R: 0, G: 0, B: 0, A: 0.09})
	}
	// 渐变底
	stops := []render.Stop{
		{Pos: 0, Color: render.Hex(0xff3d5f)},
		{Pos: 0.52, Color: render.Hex(0xff7f4a)},
		{Pos: 1, Color: render.Hex(0xffc451)},
	}
	if a.demoBtnHover {
		stops = []render.Stop{
			{Pos: 0, Color: render.Hex(0xff5d7c)},
			{Pos: 0.52, Color: render.Hex(0xff9a6b)},
			{Pos: 1, Color: render.Hex(0xffd87c)},
		}
	}
	c.angleGrad(x, y, w, h, rad, 115, stops...)
	// 高光描边
	c.r.FillRoundedRing(c.snapRect(x, y, w, h), rad, rad, c.bw, rgba(255, 240, 215, 0.50))
	// 内容：▶ 游戏演示（整体水平居中）
	st := c.textStyle(13.5, 700, render.Hex(0xfffaf2))
	tw := c.measure("游戏演示", st)
	const iconW float32 = 11
	const gap float32 = 8
	startX := x + (w-(iconW+gap+tw))/2
	tri := c.r.NewPath()
	tri.MoveTo(startX, y+h/2-7)
	tri.LineTo(startX+iconW, y+h/2)
	tri.LineTo(startX, y+h/2+7)
	tri.ClosePath()
	tri.Fill(render.Hex(0xfffaf2))
	st.VAlign = 1
	c.textLeft("游戏演示", startX+iconW+gap, y, h, st)
}

// ── 演示状态 ────────────────────────────────────────────────────────────────

type demoPhase int

const (
	demoPlaying demoPhase = iota
	demoPaused
	demoFinished
)

const demoFxLife = 0.46 // 命中特效时长（秒，动画时钟）

type demoObjKind int

const (
	demoObjNote demoObjKind = iota
	demoObjLong
	demoObjSlide
)

// demoTraj 是一条 FoldedFlight 轨迹（归一化场地坐标：x/y ∈ [0,1]，y 向下）。
type demoTraj struct {
	x0, x1     float64
	yEnd       float64
	c, p       float64 // C 与 P = 1 − 2C
	u0, u1     float64 // 展开坐标（u1 已含镜像 + lane）
	baseFly    float64 // 1.0x 时的基础飞行时长（ms），调速只改 start 不改 hit
	start, hit float64 // 实际起飞 / 命中时间（谱面 ms）
}

// demoNode 是 slide 路径节点（归一化 x + 命中时间）。
type demoNode struct {
	x, t float64
}

// demoObj 是一个演示音符（普通 / 长按 / slide 头）。
type demoObj struct {
	kind   demoObjKind
	side   chart.Side
	top    bool
	sim    bool
	asset  string  // 音符贴图名（parts/*）
	size   float32 // 贴图基准尺寸（36 / 34）
	head   demoTraj
	hitT   float64
	endT   float64 // 长按尾 / slide 末节点时间
	longMs float64
	nodes  []demoNode // slide 路径（含头）
	hx, hy float64    // 头部命中点（归一化）
}

// demoHitEv 是一次自动命中（连击 +1、出特效）。
type demoHitEv struct {
	t, x, y float64
	side    chart.Side
	gold    bool // 上排 / slide → 金色特效
	small   bool // 长按尾 / slide 中间节点 → 小特效、不弹 JUST
}

// demoFx 是一次命中特效（按动画时钟 animT 播放）。
type demoFx struct {
	t0    float64
	x, y  float64
	side  chart.Side
	gold  bool
	small bool
}

type demoState struct {
	active  bool
	phase   demoPhase
	title   string
	diff    string
	two     bool // 红蓝两侧都有音符 → 2P 同屏（上 2P 蓝 / 下 1P 红，上下分屏）
	hasRed  bool // 至少有一颗红（1P）音符
	hasBlue bool // 至少有一颗蓝（2P）音符

	startMS  float64 // 演示起点（谱面时间 ms）
	endMS    float64 // 演示结束时间
	now      float64 // 当前谱面时间（ms）
	savedNow float64 // 进入前的编辑器播放头（退出时还原）

	useEngine      bool    // 时间由音频引擎驱动（有音频且起播成功）
	lastTick       time.Time
	animT          float64 // 动画时钟（秒；暂停时不前进）
	speed          float64 // 演示倍速 1.0–3.0（步进 0.1；右侧滑块左右拖拽）
	seekDrag       bool    // 正在按住进度条无级倒带/快进（期间时钟冻结，松手按原状态续播）
	seekWasPlaying bool    // 按下进度条前处于播放态
	speedDrag      bool    // 正在左右拖拽右侧速度滑块

	notes  []demoObj
	hits   []demoHitEv
	hitIdx int
	fx     []demoFx

	combo       int
	maxCombo    int
	noteCount   int
	lastHitAnim float64

	hoverPause, hoverExit, hoverReplay, hoverBack bool
	hoverSpd, hoverRestart                        bool
	hoverDiff                                     [3]bool
}

// 演示倍速范围：1.0–3.0，步进 0.1（用户需求：右侧切换，小数点后 1 位，如 x2.5）。
const (
	demoSpeedMin  = 1.0
	demoSpeedMax  = 3.0
	demoSpeedStep = 0.1
)

// demoClampSpeed 把倍速规整到 1.0–3.0、0.1 步进（按十分位取整，避免浮点漂移）。
func demoClampSpeed(v float64) float64 {
	t := math.Round(v * 10)
	minT := math.Round(demoSpeedMin * 10)
	maxT := math.Round(demoSpeedMax * 10)
	if t < minT {
		t = minT
	}
	if t > maxT {
		t = maxT
	}
	return t / 10
}

// demoSpeedFromX 把右侧速度滑块上的 x 坐标换算成倍速（左端 1.0、右端 3.0，按 0.1 吸附）。
func demoSpeedFromX(L demoLayout, x float32) float64 {
	w := L.spdTrack.w()
	if w <= 0 {
		return demoSpeedMin
	}
	f := float64((x - L.spdTrack.L) / w)
	if f < 0 {
		f = 0
	} else if f > 1 {
		f = 1
	}
	return demoClampSpeed(demoSpeedMin + f*(demoSpeedMax-demoSpeedMin))
}

// demoRng 是 APK 转换器实际使用的 RNG w.a（C0995a）：32 位 Mulberry32。
//
//	long s = (state + 0x6D2B79F5) & 0xffffffff;
//	long j4 = (((s >>> 15) ^ s) * (s | 1)) & 0xffffffff;
//	long j5 = j4 ^ (((((j4 >>> 7) ^ j4) * (61 | j4)) & 0xffffffff) + j4) & 0xffffffff;
//	return ((j5 ^ (j5 >>> 14)) & 0xffffffff) / 4294967296.0;
//
// b(int[] arr, int n) = arr[min((int)(a() * n), n - 1)]。
// 真机种子 = sha256(rbff 原文件字节)[0:4] 按小端读成 uint32（y0.i()）；编辑器工程不保存
// rbff 字节，演示模式用工程里的 RandSeed 代替（同一工程内结果确定、可复现）。
type demoRng struct{ s uint32 }

func (r *demoRng) next32() uint32 {
	r.s += 0x6D2B79F5
	j3 := r.s
	j4 := ((j3 >> 15) ^ j3) * (j3 | 1)
	j5 := j4 ^ (((j4>>7)^j4)*(61|j4) + j4)
	return j5 ^ (j5 >> 14)
}

// float 返回 [0,1) 均匀小数（w.a.a()）。
func (r *demoRng) float() float64 {
	return float64(r.next32()) / 4294967296.0
}

// pick 对应 w.a.b(arr, n)：等概率取 0..n−1。
func (r *demoRng) pick(n int) int {
	v := int(r.float() * float64(n))
	if v > n-1 {
		v = n - 1
	}
	return v
}

// demoELut 是 y0 静态表 f11392l：rbff target1（原始轨位）→ y0 的 lane 编码（镜像）。
var demoELut = [10]int{6, 5, 4, 3, 2, 1, 0, 9, 8, 7}

// demoE 是 y1.y0.e(int)：−3↔−4 互换，0..9 查表，其余（含 −1）→ −2（随机轨）。
func demoE(v int) int {
	switch {
	case v == -3:
		return -4
	case v == -4:
		return -3
	case v >= 0 && v < len(demoELut):
		return demoELut[v]
	}
	return -2
}

// demoConvNote 是单颗音符经 EncodeRbff + 转换器 y0 换算后的中间量（全局下标对齐 st.Notes）。
type demoConvNote struct {
	num       int  // rbff note number（C0.c）：EncodeRbff 按 Time 稳定排序后的序号
	hit       int  // hitTime（C0.b）= round(Time)
	longMs    int  // m(note)：kind==long 且 target0>0 时的长按时长，否则 0
	lane      int  // y0 的 lane：主轨 e(target1)（0..6）、上排 target1+7（7..9）、−2 随机
	laneIdx   int  // y0 的 v39：0≤lane<7 时 = 6−lane（主轨中心下标），否则 −1
	top       bool // 7 ≤ lane < 10
	hasParent bool // JSON parentId ≥ 0（rbff fromNote 有效 / 编辑器 Links 的 To 且 From 存在）
	inChain   bool // rbff flags & 8（C0.k）
	chainNext int  // rbff Next（C0.m，全局下标），−1 表示无
	chainPrev int  // rbff Last（C0.l，全局下标），−1 表示无
}

// demoPlan 是单颗音符最终的轨迹参数（x0=spawnX、x1=laneX、foldLane=.so FoldedFlight 的 lane 整数）。
type demoPlan struct {
	x0, x1   float64
	foldLane int
	top      bool
}

// demoNoteName 是 y0.a() 里给 JSON "kind" 字段起的名字（.so 再把它解析回枚举）。
func demoNoteName(n *chart.MNote, longMs int, top bool) string {
	switch {
	case n.Kind == chart.KindSlide:
		return "slide"
	case longMs > 0:
		return "long"
	case top:
		return "top"
	}
	return "normal"
}

// demoIsVertical 是 y1.y0.l(note, lane, version)（权威 pc 0x0000–0x0020）：
// slide/bigbang/switch_long 恒真；其余需 version ≥ 13、非上排、0 ≤ lane < 7 且 target2 & 2（Vo）。
func demoIsVertical(n *chart.MNote, lane, version int) bool {
	if n.Kind == chart.KindSlide {
		return true
	}
	if version < 13 {
		return false
	}
	if n.IsTop() || lane < 0 || lane >= 7 {
		return false
	}
	return n.IsVo()
}

// demoVersion 是 EncodeRbff 最终写进 rbff 头的版本号（0 或 <12 → 13；含 slide 且 <14 → 14），
// 即 y0 转换器 param 看到的 version。
func demoVersion(st *State, notes []chart.MNote) int {
	version := st.Version
	if version == 0 || version < 12 {
		version = 13
	}
	for i := range notes {
		if notes[i].Kind == chart.KindSlide {
			if version < 14 {
				version = 14
			}
			break
		}
	}
	return int(version)
}

// demoBuildConv 按 EncodeRbff 的落盘结果 + y0 的读法，把当前谱面换算成 demoConvNote 表。
//
//	version：EncodeRbff 写出时 0/<12→13、带 slide 时 ≥14；
//	note number：EncodeRbff 先按 Time 稳定排序，i 即 C0.c；
//	lane（y0.a 0x0019–0x00a4）：
//	  slide → e(target1)（合法 [0,7)，否则 SOP 首个合法 lane，否则 3）；
//	  上排 → target1 + 7（target1 越界时 e 表外的语义由 (short) 决定，不另加猜测）；
//	  主轨：version ≤ 12 → −2（旧版随机布局）；IsRandom（target1=0xFFFF→(short)−1）→ e(−1)=−2；
//	        否则 e(target1)。
//	hasParent：Links 里 To 且 From 也在谱面中（EncodeRbff 写 fromNote，否则 0xffff）。
//	inChain/chainNext/chainPrev：EncodeRbff 对 st.Chains 每组按 Time 稳定排序后写 Last/Next。
func demoBuildConv(notes []chart.MNote, st *State) []demoConvNote {
	cv := make([]demoConvNote, len(notes))
	byID := make(map[string]int, len(notes))
	for i := range notes {
		byID[notes[i].ID] = i
	}
	// note number：Time 稳定升序后的序号
	idxs := make([]int, len(notes))
	for i := range idxs {
		idxs[i] = i
	}
	sort.SliceStable(idxs, func(a, b int) bool { return notes[idxs[a]].Time < notes[idxs[b]].Time })
	for rank, i := range idxs {
		cv[i].num = rank
	}
	// 版本（与 EncodeRbff 一致）
	verInt := demoVersion(st, notes)
	// 反射子音符：Links 的 To（From 必须存在）
	for _, lk := range st.Links {
		fi, okF := byID[lk.From]
		ti, okT := byID[lk.To]
		if okF && okT && fi != ti {
			cv[ti].hasParent = true
		}
	}
	// 链（与 EncodeRbff 完全相同的分组/排序/Last/Next 写盘）
	for i := range cv {
		cv[i].chainNext = -1
		cv[i].chainPrev = -1
	}
	inChainBool := make([]bool, len(notes))
	for _, group := range st.Chains {
		nums := make([]int, 0, len(group))
		for _, id := range group {
			if idx, ok := byID[id]; ok {
				nums = append(nums, idx)
			}
		}
		sort.SliceStable(nums, func(a, b int) bool { return notes[nums[a]].Time < notes[nums[b]].Time })
		for i, gi := range nums {
			if i > 0 {
				cv[gi].chainPrev = nums[i-1]
				inChainBool[gi] = true
			}
			if i+1 < len(nums) {
				cv[gi].chainNext = nums[i+1]
				inChainBool[gi] = true
			}
		}
	}
	for i := range notes {
		n := &notes[i]
		cv[i].hit = int(math.Round(n.Time))
		if n.Kind == chart.KindLong {
			v := int(math.Round(n.GetLongTime()))
			v = demoClampInt(v, 0, 0xffff)
			cv[i].longMs = v
		}
		rawLane := int(math.Round(n.Lane))
		var lane int
		switch {
		case n.Kind == chart.KindSlide:
			lane = demoE(rawLane)
			if lane < 0 || lane >= 7 {
				// 非法：取 SOP 首个 0 ≤ lane < 7 的原始 lane，否则 3（y0.a 0x006f–0x00a3）
				lane = 3
				for _, p := range n.SlidePath {
					if pl := int(math.Round(p.Lane)); pl >= 0 && pl < 7 {
						lane = pl
						break
					}
				}
			}
		case n.IsTop():
			// EncodeRbff：IsRandom 的音符 target1 写 0xFFFF（(short)→−1），否则写 Lane
			raw := rawLane
			if n.IsRandom() {
				raw = -1
			}
			lane = raw + 7
		default:
			if verInt <= 12 || n.IsRandom() {
				lane = -2
			} else {
				lane = demoE(rawLane)
			}
		}
		cv[i].lane = lane
		cv[i].top = lane >= 7 && lane < 10
		if lane >= 0 && lane < 7 {
			cv[i].laneIdx = 6 - lane
		} else {
			cv[i].laneIdx = -1
		}
		cv[i].inChain = inChainBool[i]
		if n.Raw != nil && n.Raw.ExtraFlags&8 != 0 {
			cv[i].inChain = true
		}
	}
	return cv
}

// demoPlanSide 对一侧（1P 红 / 2P 蓝）的已排序音符列表复刻 y1.y0.a() 的主算法
// （权威 pc：链构建 0x00ab–0x0193、分组 0x0195–0x021c、override 0x0914–0x0968、
// spawn/抽签/override 0x09a3–0x0a77、bounces 0x0aa5–0x0ada）+ .so LiveNote ctor。
//
//	order：该侧音符的全局下标，已按 (round(hitTime), note number) 升序（y0.i 的排序器）；
//	结果写入 out[全局下标]。
func demoPlanSide(notes []chart.MNote, cv []demoConvNote, order []int, version int, two bool, side chart.Side, rng *demoRng, out []demoPlan) {
	n := len(order)
	if n == 0 {
		return
	}
	nextArr := make([]int, n)
	prevArr := make([]int, n)
	for i := range nextArr {
		nextArr[i] = -1
		prevArr[i] = -1
	}
	// hashMap2：in-chain 且 (normal || m>0) 的音符，note number → 侧内下标（首个）
	hmap := make(map[int]int, n)
	for i, gi := range order {
		if cv[gi].inChain && (notes[gi].Kind == chart.KindNote || cv[gi].longMs > 0) {
			if _, ok := hmap[cv[gi].num]; !ok {
				hmap[cv[gi].num] = i
			}
		}
	}
	// f(nextArr, prevArr, list, lanes, i3, i4)：合法链节 A(i3)→B(i4) 才挂上（y0.f）
	f := func(a, b int) {
		if nextArr[a] >= 0 || prevArr[b] >= 0 {
			return
		}
		ga, gb := order[a], order[b]
		if cv[gb].hit <= cv[ga].hit { // B 必须命中更晚（严格）
			return
		}
		if cv[ga].longMs > 0 { // 长按不能作链的前驱
			return
		}
		if cv[ga].top != cv[gb].top {
			return
		}
		if cv[ga].chainNext >= 0 && cv[ga].chainNext != gb {
			return
		}
		if cv[gb].chainPrev >= 0 && cv[gb].chainPrev != ga {
			return
		}
		nextArr[a] = b
		prevArr[b] = a
	}
	for i, gi := range order {
		if v, ok := hmap[cv[gi].num]; !ok || v != i {
			continue
		}
		if nx := cv[gi].chainNext; nx >= 0 {
			if j, ok := hmap[cv[nx].num]; ok {
				f(i, j)
			}
		}
		if pv := cv[gi].chainPrev; pv >= 0 {
			if j, ok := hmap[cv[pv].num]; ok {
				f(j, i)
			}
		}
	}
	// 链组：从链头（prev<0 && next≥0）沿 next 走；lane 有效（0≤lane<10）时按「同轨段」切分，
	// 段长 ≥2 才成组（y0.a 0x0195–0x021c）。
	groups := make([][]int, 0)
	for i := 0; i < n; i++ {
		if prevArr[i] >= 0 || nextArr[i] < 0 {
			continue
		}
		cur := make([]int, 0, 4)
		lastLane := -1
		for p := i; p >= 0; p = nextArr[p] {
			lane := cv[order[p]].lane
			if lane >= 0 && lane < 10 {
				if lastLane < 0 {
					lastLane = lane
				} else if lane != lastLane {
					if len(cur) >= 2 {
						groups = append(groups, cur)
					}
					cur = make([]int, 0, 4)
					lastLane = lane
				}
			}
			cur = append(cur, p)
		}
		if len(cur) >= 2 {
			groups = append(groups, cur)
		}
	}
	groupOf := make([]int, n) // 1 基组号，0 = 无组
	for g, mem := range groups {
		for _, p := range mem {
			groupOf[p] = g + 1
		}
	}
	// over[g]（0x0914–0x0968）：组内音符依次扫描，纵向 → 该音符主轨中心；否则
	// 「上排 && parentId ≥ 0」→ 0.5；后写覆盖先写。NaN = 未覆盖。
	nan := math.NaN()
	override := make([]float64, len(groups)+1)
	cache := make([]float64, len(groups)+1)
	for i := range override {
		override[i] = nan
		cache[i] = nan
	}
	for g, mem := range groups {
		for _, p := range mem {
			gi := order[p]
			lane := cv[gi].lane
			if demoIsVertical(&notes[gi], lane, version) {
				if li := cv[gi].laneIdx; li >= 0 && li < len(demoMainX) {
					override[g+1] = demoMainX[li]
				}
			} else if lane >= 7 && lane < 10 && cv[gi].hasParent {
				override[g+1] = 0.5
			}
		}
	}
	// marks：同侧命中时刻去重升序（列表已按 hit 排序）
	marks := make([]int, 0, n)
	for _, gi := range order {
		h := cv[gi].hit
		if len(marks) == 0 || marks[len(marks)-1] != h {
			marks = append(marks, h)
		}
	}
	gapAt := func(hit int) int {
		pos := sort.SearchInts(marks, hit)
		best := math.MaxInt32
		if pos > 0 {
			best = hit - marks[pos-1]
		}
		if pos+1 < len(marks) {
			if d := marks[pos+1] - hit; d < best {
				best = d
			}
		}
		return best
	}
	// 主循环（0x09a3–0x0ada）：每颗音符按侧内排序依次处理，RNG 消耗顺序与 dex 完全一致。
	bounceLut := [3]int{-1, 1, 0} // (int)(rng.a()*3) 0→−1、1→+1、2→0（0x0ace–0x0ad9）
	for i, gi := range order {
		lane := cv[gi].lane
		top := cv[gi].top
		gid := groupOf[i]
		// x1 = laneX：上排 topLaneCenters[9−lane]（JSON topLane）；主轨 mainCenters[v39]。
		var x1 float64
		if top {
			tl := 9 - lane
			x1 = demoTopX[demoClampInt(tl, 0, len(demoTopX)-1)]
			// .so LiveNote ctor：2P 引擎（0x5a==1）先取 topLaneCenters[2−topLane] 再整体镜像
			// x→1−x；演示模式 2P 蓝方场地用 180° 翻转视口（屏幕 = 1−court），故传 court 值时
			// 取镜像前的 2−topLane 下标，经翻转视口后屏幕位置与真机一致。
			if two && side == chart.SideBlue {
				x1 = demoTopX[demoClampInt(2-tl, 0, len(demoTopX)-1)]
			}
		} else {
			li := cv[gi].laneIdx
			if li < 0 {
				// 随机轨（y0 lane=−2）：真机由 y0.a 0x043b–0x08f8 的随机布局分配算法抽轨；
				// 该段尚未复刻，这里暂按编辑轨道落点（已知差异，见反推文档 §13.7）。
				li = demoClampInt(int(math.Round(notes[gi].Lane)), 0, len(demoMainX)-1)
			}
			x1 = demoMainX[demoClampInt(li, 0, len(demoMainX)-1)]
		}
		// 先抽签（无论之后是否被 vertical/0.5/override 覆盖，都消耗 RNG）；
		// 在链组（gid>0）里首次抽签缓存进 cache[gid]，同组共用（0x0a2f–0x0a50）。
		var draw float64
		if gid > 0 {
			if math.IsNaN(cache[gid]) {
				cache[gid] = demoMainX[rng.pick(len(demoMainX))]
			}
			draw = cache[gid]
		} else {
			draw = demoMainX[rng.pick(len(demoMainX))]
		}
		// spawnX（0x0a50–0x0a77）：vertical → laneX；上排且 parentId<0 → 0.5；
		// 否则 override[gid] 有效则用之，否则用抽签值。
		vert := demoIsVertical(&notes[gi], lane, version)
		var x0 float64
		switch {
		case vert:
			x0 = x1
		case top && !cv[gi].hasParent:
			x0 = 0.5
		case gid > 0 && !math.IsNaN(override[gid]):
			x0 = override[gid]
		default:
			x0 = draw
		}
		// bounces（0x0aa5–0x0ada）：name=="normal"、不在链组、lane<0 || lane≥7、
		// 到最近命中时刻 ≥180ms、parentId ≥ 0（是反射子音符）→ 随机 {−1,+1,0}。
		bounces := 0
		if demoNoteName(&notes[gi], cv[gi].longMs, top) == "normal" && gid == 0 &&
			(lane < 0 || lane >= 7) && gapAt(cv[gi].hit) >= 180 && cv[gi].hasParent {
			v := demoClampInt(int(rng.float()*3.0), 0, 2)
			bounces = bounceLut[v]
		}
		// .so LiveNote ctor：FoldedFlight 的 lane 整数 = ±bounces，仅当 chainGroupId<1 且非纵向；
		// 2P 引擎取负（pJVar45[0x5a]==1 → local_1e8 取反）。
		foldLane := 0
		if !vert && gid == 0 {
			foldLane = bounces
			if two && side == chart.SideBlue {
				foldLane = -bounces
			}
		}
		out[gi] = demoPlan{x0: x0, x1: x1, foldLane: foldLane, top: top}
	}
}

func demoFold(u float64) float64 {
	a := math.Abs(u - math.Trunc(u*0.5)*2.0)
	if a > 1.0 {
		return 2.0 - a
	}
	return a
}

func demoClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func demoClamp01(v float64) float64 { return demoClamp(v, 0, 1) }

func demoClamp01F(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func demoClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// newDemoTraj 对应 FoldedFlight 构造（§4.3）。
func newDemoTraj(x0, x1 float64, lane int, top bool, start, hit float64) demoTraj {
	c := demoCurve
	p := 1 - 2*c
	u0 := demoClamp01((x0 - c) / p)
	u1 := demoClamp01((x1 - c) / p)
	if lane&1 != 0 {
		u1 = 1 - u1
	}
	u1 += float64(lane)
	yEnd := 1.0
	if top {
		yEnd = demoYEndTop
	}
	return demoTraj{x0: x0, x1: x1, yEnd: yEnd, c: c, p: p, u0: u0, u1: u1, baseFly: hit - start, start: start, hit: hit}
}

// setSpeed 按音符速度倍率重算起飞时刻：命中时刻 hit 与谱面/歌曲时钟不变，
// 起飞 = hit − baseFly/speed。speed>1 时音符在轨道上飞得更快，同轨相邻音符的
// 路径间距按 speed 放大（v1.13 的「整体加速」bug 修正：不再改音频/谱面播放速率）。
func (t *demoTraj) setSpeed(speed float64) {
	if speed <= 0 || t.baseFly <= 0 {
		return
	}
	t.start = t.hit - t.baseFly/speed
}

// posAtK 是展开进度 k 处的位置（unclampedPositionAt，§4.4；k 越界夹到端点）。
func (t *demoTraj) posAtK(k float64) (x, y float64) {
	if k <= 0 {
		return demoClamp(t.x0, t.c, 1-t.c), demoYStart
	}
	if k >= 1 || t.hit <= t.start {
		return demoClamp(t.x1, t.c, 1-t.c), t.yEnd
	}
	u := t.u0 + (t.u1-t.u0)*k
	return t.c + t.p*demoFold(u), demoYStart + (t.yEnd-demoYStart)*k
}

// kAt 返回时间 t 对应的展开进度（可 <0 或 >1）。
func (t *demoTraj) kAt(now float64) float64 {
	if t.hit <= t.start {
		return 1
	}
	return (now - t.start) / (t.hit - t.start)
}

// posAt 返回谱面时间 now 时的归一化位置。
func (t *demoTraj) posAt(now float64) (x, y float64) {
	return t.posAtK(t.kAt(now))
}

// ── 组装演示数据 ────────────────────────────────────────────────────────────

// buildDemo 把当前难度的谱面换算成演示对象与命中事件表。
func (a *App) buildDemo() *demoState {
	st := &a.State
	d := &demoState{
		active:      true,
		phase:       demoPlaying,
		title:       st.SongTitle,
		diff:        string(st.Difficulty),
		lastTick:    time.Now(),
		lastHitAnim: -10,
	}
	if d.title == "" {
		d.title = "未命名谱面"
	}
	flyDefault := st.FlyTime
	if flyDefault <= 0 {
		flyDefault = 2400
	}
	rng := &demoRng{s: uint32(st.RandSeed)}
	notes := st.Notes
	// 反射目标（links 的 to 端点）用 target 贴图（noteAsset isTarget）。
	targets := make(map[string]bool, len(st.Links))
	for _, lk := range st.Links {
		targets[lk.To] = true
	}
	// 双人（红蓝两侧都有音符）→ 2P 同屏上下分屏。
	hasRed, hasBlue := false, false
	for i := range notes {
		switch notes[i].Side {
		case chart.SideBlue:
			hasBlue = true
		default:
			hasRed = true
		}
	}
	d.two = hasRed && hasBlue
	d.hasRed, d.hasBlue = hasRed, hasBlue
	// v1.10.0：按 y1.y0.a() + .so LiveNote ctor 的完整规则算出每颗音符的 x0 / x1 / 折返 lane。
	conv := demoBuildConv(notes, st)
	verInt := demoVersion(st, notes)
	plans := make([]demoPlan, len(notes))
	order := make([]int, 0, len(notes))
	for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
		order = order[:0]
		for i := range notes {
			if notes[i].Side == side {
				order = append(order, i)
			}
		}
		sort.SliceStable(order, func(x, y int) bool { // y0.i：每侧按 (hitTime, id) 升序
			ha, hb := conv[order[x]].hit, conv[order[y]].hit
			if ha != hb {
				return ha < hb
			}
			return conv[order[x]].num < conv[order[y]].num
		})
		// 1P（红）先处理、2P（蓝）后处理，RNG 是同一个实例——顺序与 y0.i 一致。
		demoPlanSide(notes, conv, order, verInt, d.two, side, rng, plans)
	}
	for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
		order = order[:0]
		for i := range notes {
			if notes[i].Side == side {
				order = append(order, i)
			}
		}
		for _, idx := range order {
			n := &notes[idx]
			plan := plans[idx]
			x0, x1, lane, top := plan.x0, plan.x1, plan.foldLane, plan.top
			fly := flyDefault
			if n.Fly != nil {
				fly = *n.Fly
			}
			if fly < 1 {
				fly = 1
			}
			hit := n.Time
			// x0（spawnX）/ x1（laneX）/ 折返 lane / top 已由 demoPlanSide 按 y1.y0.a() +
			// .so LiveNote ctor 的完整规则统一算出（链组抽签缓存、纵向直落、override、bounces）。
			asset, size := noteAsset(n, targets[n.ID])
			switch {
			case n.Kind == chart.KindLong:
				longMs := n.GetLongTime()
				if longMs < 0 {
					longMs = 0
				}
				tr := newDemoTraj(x0, x1, lane, top, hit-fly, hit)
				hx := demoClamp(x1, tr.c, 1-tr.c)
				d.notes = append(d.notes, demoObj{
					kind: demoObjLong, side: side, top: top, sim: n.IsSim(), asset: asset, size: size,
					head: tr, hitT: hit, endT: hit + longMs, longMs: longMs, hx: hx, hy: tr.yEnd,
				})
				d.hits = append(d.hits, demoHitEv{t: hit, x: hx, y: tr.yEnd, side: side, gold: top})
				if longMs >= 1 {
					d.hits = append(d.hits, demoHitEv{t: hit + longMs, x: hx, y: tr.yEnd, side: side, gold: top, small: true})
				}
			case n.Kind == chart.KindSlide && len(n.SlidePath) >= 2:
				headLane := demoClampInt(int(math.Round(n.Lane)), 0, len(demoMainX)-1)
				hx := demoMainX[headLane]
				tr := newDemoTraj(x0, hx, lane, false, hit-fly, hit)
				nodes := []demoNode{{x: hx, t: hit}}
				last := hit
				for k := 1; k < len(n.SlidePath); k++ {
					p := n.SlidePath[k]
					li := demoClampInt(int(math.Round(p.Lane)), 0, len(demoMainX)-1)
					tk := math.Max(p.Time, last+1)
					nodes = append(nodes, demoNode{x: demoMainX[li], t: tk})
					last = tk
				}
				d.notes = append(d.notes, demoObj{
					kind: demoObjSlide, side: side, sim: n.IsSim(), asset: asset, size: size,
					head: tr, hitT: hit, endT: last, nodes: nodes, hx: hx, hy: 1.0,
				})
				for k, nd := range nodes {
					d.hits = append(d.hits, demoHitEv{t: nd.t, x: nd.x, y: 1.0, side: side, gold: true, small: k > 0})
				}
			default:
				tr := newDemoTraj(x0, x1, lane, top, hit-fly, hit)
				hx := demoClamp(x1, tr.c, 1-tr.c)
				d.notes = append(d.notes, demoObj{
					kind: demoObjNote, side: side, top: top, sim: n.IsSim(), asset: asset, size: size,
					head: tr, hitT: hit, endT: hit, hx: hx, hy: tr.yEnd,
				})
				d.hits = append(d.hits, demoHitEv{t: hit, x: hx, y: tr.yEnd, side: side, gold: top})
			}
		}
	}

	sort.SliceStable(d.hits, func(i, j int) bool { return d.hits[i].t < d.hits[j].t })

	// 起点 = 最早起飞时刻（不早于 0）；终点 = 最后一个命中 + 1.5s 收尾
	minStart := math.Inf(1)
	for i := range d.notes {
		if s := d.notes[i].head.start; s < minStart {
			minStart = s
		}
	}
	if math.IsInf(minStart, 1) || minStart < 0 {
		minStart = 0
	}
	d.startMS = minStart
	lastT := d.startMS
	if len(d.hits) > 0 {
		lastT = d.hits[len(d.hits)-1].t
	}
	d.endMS = lastT + 1500
	if d.endMS < d.startMS+1000 {
		d.endMS = d.startMS + 1000
	}
	if st.HasAudio && st.Duration > lastT+300 && d.endMS > st.Duration {
		d.endMS = st.Duration
	}
	d.noteCount = len(d.hits)
	d.now = d.startMS
	return d
}

// ── 进入 / 退出 / 重播 / 暂停 ──────────────────────────────────────────────

// enterDemo 由右下角「游戏演示」按钮触发：切到游戏演示模式并自动开始演奏。
func (a *App) enterDemo() {
	if a.r == nil || (a.demo != nil && a.demo.active) {
		return
	}
	if len(a.State.Notes) == 0 {
		a.showToast("当前难度没有音符，无法演示", false)
		return
	}
	a.rpCommitFocus()
	a.speedDenOpen = false
	a.menuOpen = -1
	a.menuHoverItm = -1
	a.mouseInField = false
	a.hoverTip = ""
	a.demoBtnHover = false
	a.seeking = false
	a.volDrag = 0

	d := a.buildDemo()
	d.savedNow = a.State.Now
	d.speed = 1.0

	if a.engine != nil {
		if a.engine.State().Playing {
			a.engine.Pause()
		}
		a.State.Playing = false
		// 演示从 1.0x 起步（右侧控件可调 1.0–3.0）；其余（音量 / 延迟 / 谱面 offset / 打击音开关）沿用用户设置
		a.pushSettingsToEngine()
		a.engine.SetRate(1.0) // 演示固定 1.0x 歌曲速度；右侧速度只作用于音符飞行速度
		a.engine.SetNotes(a.currentNotes())
		if a.State.HasAudio {
			a.engine.Seek(d.startMS)
			a.engine.Play()
			if st := a.engine.State(); st.Playing {
				d.useEngine = true
				d.now = a.engine.NowMS()
			}
		}
	}
	if !d.useEngine {
		d.now = d.startMS
	}
	a.demo = d
	a.demoAdvanceHits()
}

// exitDemo 退出演示模式，并把音频引擎 / 播放头还原到进入前。
func (a *App) exitDemo() {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	d.active = false
	a.demo = nil
	a.demoBtnHover = false
	a.mouseInField = false
	a.hoverTip = ""
	if a.engine != nil {
		a.engine.Pause()
		a.pushSettingsToEngine()
		a.engine.Seek(d.savedNow)
		a.engine.SetNotes(a.currentNotes())
	}
	a.State.Playing = false
	a.State.Now = d.savedNow
}

// demoResumeEngine 从当前 d.now 重新起播音频（无音频 / 引擎未加载时静默退回墙钟）。
func (a *App) demoResumeEngine() {
	d := a.demo
	if d == nil || a.engine == nil || !a.State.HasAudio {
		return
	}
	a.engine.SetRate(1.0)
	a.engine.Seek(d.now)
	a.engine.Play()
	if st := a.engine.State(); st.Playing {
		d.useEngine = true
		d.now = a.engine.NowMS()
	} else {
		d.useEngine = false
	}
}

// diffHasNotes 该难度是否已有音符（演示中右侧难度按钮的可用性 / 切换前校验）。
func (a *App) diffHasNotes(diff chart.Difficulty) bool {
	if diff == a.State.Difficulty {
		return len(a.State.Notes) > 0
	}
	if snap, ok := a.diffStore[diff]; ok {
		return len(snap.Notes) > 0
	}
	return false
}

// demoSwitchDifficulty 演示中切换难度：沿用编辑器 switchDifficulty（保存当前难度谱面、载入目标难度），
// 保留进入演示前的编辑器播放头与当前倍速，按新难度谱面重建演示并从头自动演奏。
func (a *App) demoSwitchDifficulty(diff chart.Difficulty) {
	d := a.demo
	if d == nil || !d.active || diff == a.State.Difficulty {
		return
	}
	if !a.diffHasNotes(diff) {
		a.showToast("该难度没有音符，无法演示", false)
		return
	}
	saved := d.savedNow
	speed := d.speed
	if a.engine != nil && a.engine.State().Playing {
		a.engine.Pause()
	}
	a.switchDifficulty(diff)
	nd := a.buildDemo()
	nd.savedNow = saved
	nd.speed = speed
	nd.applyNoteSpeed()
	if a.engine != nil {
		a.pushSettingsToEngine()
		a.engine.SetRate(1.0)
		a.engine.SetNotes(a.currentNotes())
		if a.State.HasAudio {
			a.engine.Seek(nd.startMS)
			a.engine.Play()
			if st := a.engine.State(); st.Playing {
				nd.useEngine = true
				nd.now = a.engine.NowMS()
			}
		}
	}
	if !nd.useEngine {
		nd.now = nd.startMS
	}
	a.demo = nd
	a.demoAdvanceHits()
}

// restartDemo 从头再放一遍（结束画面「再看一遍」/ R 键）。
func (a *App) restartDemo() {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	d.phase = demoPlaying
	d.now = d.startMS
	d.combo = 0
	d.maxCombo = 0
	d.hitIdx = 0
	d.fx = d.fx[:0]
	d.lastHitAnim = -10
	d.lastTick = time.Now()
	// 重播时重新起播音频：BGM 比谱面短时首次播放末尾已切到墙钟（useEngine=false），
	// 这里只要工程有音频就重新尝试接管，保证「再看一遍」同样带 BGM 与打击音。
	d.useEngine = false
	if a.engine != nil && a.State.HasAudio {
		a.engine.SetRate(1.0)
		a.engine.Seek(d.startMS)
		a.engine.Play()
		if st := a.engine.State(); st.Playing {
			d.useEngine = true
			d.now = a.engine.NowMS()
		}
	}
}

// toggleDemoPause 空格 / 暂停按钮：暂停 ⇄ 继续；已结束时改为重播。
func (a *App) toggleDemoPause() {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	switch d.phase {
	case demoFinished:
		a.restartDemo()
	case demoPlaying:
		if d.useEngine && a.engine != nil {
			d.now = a.engine.NowMS()
			a.engine.Pause()
		}
		d.phase = demoPaused
	case demoPaused:
		d.phase = demoPlaying
		d.lastTick = time.Now()
		if d.useEngine && a.engine != nil {
			a.engine.Seek(d.now)
			a.engine.Play()
			if st := a.engine.State(); st.Playing {
				d.now = a.engine.NowMS()
			} else {
				d.useEngine = false
			}
		}
	}
}

// setDemoSpeed 调整音符速度倍率（1.0–3.0，0.1 步进）：只改音符飞行速度/轨迹间距，
// 不改歌曲播放速度、谱面时钟、BGM 与打击音时刻（引擎固定 1.0x）。
func (a *App) setDemoSpeed(v float64) {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	v = demoClampSpeed(v)
	if v == d.speed {
		return
	}
	d.speed = v
	d.applyNoteSpeed()
}

// applyNoteSpeed 把 d.speed 应用到当前演示里所有音符轨迹（重新计算起飞时刻）。
func (d *demoState) applyNoteSpeed() {
	if d == nil {
		return
	}
	for i := range d.notes {
		d.notes[i].head.setSpeed(d.speed)
	}
}

// demoSeek 把演示播放头跳到指定谱面时间（倒带 / 快进）：重置连击与特效，按新时间点重算已命中数
// （不补放此前命中的爆点特效），并同步音频引擎（播放中从新位置续播，暂停中只移动位置）。
func (a *App) demoSeek(t float64) {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	if t < d.startMS {
		t = d.startMS
	}
	if t > d.endMS {
		t = d.endMS
	}
	d.now = t
	d.lastTick = time.Now()
	d.hitIdx = 0
	d.combo = 0
	d.fx = d.fx[:0]
	d.lastHitAnim = -10
	for d.hitIdx < len(d.hits) && d.hits[d.hitIdx].t <= d.now+0.001 {
		d.hitIdx++
		d.combo++
	}
	d.maxCombo = d.combo
	if d.seekDrag {
		// 无级拖动中：时钟冻结（demoTick 不推进），只把引擎位置跟到新时间点（引擎此时已暂停），
		// 指针左移右移都能逐像素精确跟手，松手由 demoMouseUp 决定是否续播。
		if a.engine != nil && a.State.HasAudio {
			a.engine.Seek(d.now)
		}
		return
	}
	if d.phase == demoFinished && d.now < d.endMS {
		d.phase = demoPlaying
	}
	if a.engine != nil && a.State.HasAudio && (d.phase == demoPlaying || d.phase == demoPaused) {
		if d.phase == demoPlaying && !a.engine.State().Playing {
			a.engine.SetRate(1.0)
			a.engine.Seek(d.now)
			a.engine.Play()
		} else {
			a.engine.Seek(d.now) // 播放中：Seek 内部按新位置续播；暂停中：只移动位置
		}
		if d.phase == demoPlaying {
			if a.engine.State().Playing {
				d.useEngine = true
				d.now = a.engine.NowMS()
			} else {
				d.useEngine = false
			}
		}
	}
}

// demoProgressMsAt 把底部进度条上的 x 坐标换算成谱面时间（夹在 startMS..endMS）。
func (a *App) demoProgressMsAt(L demoLayout, x float32) float64 {
	d := a.demo
	if d == nil || L.progW <= 0 {
		return 0
	}
	f := float64((x - L.progX) / L.progW)
	if f < 0 {
		f = 0
	} else if f > 1 {
		f = 1
	}
	return d.startMS + (d.endMS-d.startMS)*f
}

// demoTick 由 16ms 定时器驱动（演示模式下接管 Tick）：推进谱面时间、结算自动命中、清理特效。
func (a *App) demoTick() bool {
	d := a.demo
	if d == nil || !d.active {
		return false
	}
	nowT := time.Now()
	dt := float64(nowT.Sub(d.lastTick)) / 1e6 // ms
	d.lastTick = nowT
	if dt < 0 || dt > 200 {
		dt = 16
	}
	if d.phase == demoPlaying && !d.seekDrag {
		d.animT += dt / 1000
		if d.useEngine && a.engine != nil {
			if a.engine.State().Playing {
				d.now = a.engine.NowMS()
			} else {
				// BGM 比谱面短时引擎会先自然播完（playing=false，时钟冻结）：
				// 保留冻结时刻，切回墙钟把剩下的谱面跑完。
				d.now = a.engine.NowMS()
				d.useEngine = false
			}
		} else {
			d.now += dt
		}
		if d.now >= d.endMS {
			d.now = d.endMS
			d.phase = demoFinished
			if d.useEngine && a.engine != nil {
				a.engine.Pause()
			}
		}
		a.demoAdvanceHits()
	}
	return true
}

// demoAdvanceHits 把已到点的命中事件一次性结算（连击 +1、出特效），并清掉过期特效。
func (a *App) demoAdvanceHits() {
	d := a.demo
	if d == nil {
		return
	}
	for d.hitIdx < len(d.hits) && d.hits[d.hitIdx].t <= d.now+0.001 {
		ev := d.hits[d.hitIdx]
		d.hitIdx++
		d.combo++
		if d.combo > d.maxCombo {
			d.maxCombo = d.combo
		}
		d.lastHitAnim = d.animT
		d.fx = append(d.fx, demoFx{t0: d.animT, x: ev.x, y: ev.y, side: ev.side, gold: ev.gold, small: ev.small})
	}
	if len(d.fx) > 0 {
		out := d.fx[:0]
		for _, f := range d.fx {
			if d.animT-f.t0 < demoFxLife {
				out = append(out, f)
			}
		}
		d.fx = out
	}
}

// ── 演示模式输入 ────────────────────────────────────────────────────────────

func (a *App) demoKeyDown(vk uint32, mods uint32) bool {
	d := a.demo
	if d == nil || !d.active {
		return false
	}
	switch vk {
	case win32.VK_ESCAPE:
		a.exitDemo()
	case ' ':
		a.toggleDemoPause()
	case 'R':
		a.restartDemo()
	case win32.VK_LEFT:
		a.demoSeek(d.now - 2000)
	case win32.VK_RIGHT:
		a.demoSeek(d.now + 2000)
	}
	return true
}

func (a *App) demoLayoutNow() demoLayout {
	two := false
	if a.demo != nil {
		two = a.demo.two
	}
	return demoLayoutAt(newCanvas(a, a.r), two)
}

func (a *App) demoMouseMove(x, y float32) {
	d := a.demo
	if d == nil || a.r == nil {
		return
	}
	L := a.demoLayoutNow()
	if d.seekDrag {
		a.demoSeek(a.demoProgressMsAt(L, x))
		return
	}
	if d.speedDrag {
		a.setDemoSpeed(demoSpeedFromX(L, x))
		return
	}
	d.hoverPause = L.pauseBtn.contains(x, y)
	d.hoverExit = L.exitBtn.contains(x, y)
	d.hoverSpd = L.spdTrack.contains(x, y)
	d.hoverRestart = L.restartBtn.contains(x, y)
	for i := range L.diffBtns {
		d.hoverDiff[i] = L.diffBtns[i].contains(x, y) && a.diffHasNotes(chart.DIFFS[i])
	}
	d.hoverReplay = d.phase == demoFinished && L.replayBtn.contains(x, y)
	d.hoverBack = d.phase == demoFinished && L.backBtn.contains(x, y)
}

func (a *App) demoMouseLeave() {
	d := a.demo
	if d == nil {
		return
	}
	d.hoverPause, d.hoverExit, d.hoverReplay, d.hoverBack = false, false, false, false
	d.hoverSpd, d.hoverRestart = false, false
	d.hoverDiff = [3]bool{}
}

// demoMouseUp 松手：结束速度拖拽；结束进度条无级倒带并按按下前的状态续播（播放态 → 从松手位置继续播放；
// 暂停态保持暂停；结束态往回拖 → 恢复播放）。
func (a *App) demoMouseUp(x, y float32) {
	d := a.demo
	if d == nil {
		return
	}
	d.speedDrag = false
	if !d.seekDrag {
		return
	}
	d.seekDrag = false
	d.lastTick = time.Now()
	if d.phase == demoFinished {
		if d.now < d.endMS {
			d.phase = demoPlaying
			a.demoResumeEngine()
		}
		return
	}
	if d.phase == demoPlaying && d.seekWasPlaying {
		a.demoResumeEngine()
	}
}

func (a *App) demoMouseDown(x, y float32) {
	d := a.demo
	if d == nil || a.r == nil {
		return
	}
	L := a.demoLayoutNow()
	if L.progHit.contains(x, y) {
		// 无级倒带：按下即冻结时钟（暂停引擎但不切 phase，不弹暂停遮罩），拖动期间 demoSeek 精确跟随
		// 指针（可左右来回缩），松手由 demoMouseUp 恢复。
		d.seekDrag = true
		d.seekWasPlaying = d.phase == demoPlaying
		if d.useEngine && a.engine != nil {
			if a.engine.State().Playing {
				d.now = a.engine.NowMS()
				a.engine.Pause()
			}
		}
		a.demoSeek(a.demoProgressMsAt(L, x))
		return
	}
	for i := range L.diffBtns {
		if L.diffBtns[i].contains(x, y) {
			a.demoSwitchDifficulty(chart.DIFFS[i])
			return
		}
	}
	switch {
	case L.exitBtn.contains(x, y):
		a.exitDemo()
	case L.pauseBtn.contains(x, y):
		a.toggleDemoPause()
	case L.spdTrack.contains(x, y):
		d.speedDrag = true
		a.setDemoSpeed(demoSpeedFromX(L, x))
	case L.restartBtn.contains(x, y):
		a.restartDemo()
	case d.phase == demoFinished && L.replayBtn.contains(x, y):
		a.restartDemo()
	case d.phase == demoFinished && L.backBtn.contains(x, y):
		a.exitDemo()
	}
}

// ── 演示布局 ────────────────────────────────────────────────────────────────

type demoLayout struct {
	w, h      float32
	padX      float32
	topH      float32
	areaTop   float32 // 场地可用区上沿（顶栏下方）
	areaBot   float32 // 场地可用区下沿（进度条上方）
	twoPlayer bool
	courtR    demoCourtView // 1P 红：正向场
	courtB    demoCourtView // 2P 蓝：与 1P 同一块全屏场地；双人时 flipped=true（(1−x,1−y) 旋转 180°）
	progY     float32
	hintY     float32
	pauseBtn   uiRect
	exitBtn    uiRect
	replayBtn  uiRect
	backBtn    uiRect
	diffBtns   [3]uiRect // 右侧难度切换按钮 Basic / Medium / Hard
	spdTrack   uiRect    // 右侧速度滑块（左右拖拽 1.0–3.0，步进 0.1）
	restartBtn uiRect    // 右侧「重新开始」按钮
	progX      float32   // 底部进度条左端
	progW      float32   // 底部进度条宽度
	progHit    uiRect    // 进度条命中区（含上下留白，可点击/拖动无级倒带）
}

// view 返回该侧场地映射。单人（只有一侧有音符）时红蓝共用同一块正向场地。
func (l demoLayout) view(side chart.Side) demoCourtView {
	if side == chart.SideBlue {
		return l.courtB
	}
	return l.courtR
}

// midY 是场地可用区的垂直中点（暂停遮罩 / 完成卡片 / 按钮定位用）。
func (l demoLayout) midY() float32 { return (l.areaTop + l.areaBot) / 2 }

func demoLayoutAt(c *canvas, twoPlayer bool) demoLayout {
	var L demoLayout
	L.w, L.h = c.w, c.h
	L.padX = float32(math.Max(26, math.Min(96, float64(c.w)*0.05)))
	// 顶栏/底栏留空（编辑器 UI 布局，非 .so 反推场地几何）：按用户要求上下各减 20%。
	// 原：topH=44、areaTop=topH+2、底栏 56（progY=h-40、hintY=h-16）。
	// 现：topH=35.2、areaTop=36.8、底栏 44.8（progY=h-32、hintY=h-12.8）。
	const (
		demoTopH       float32 = 44 * 0.8
		demoTopGap     float32 = 2 * 0.8
		demoBottomBand float32 = 56 * 0.8
	)
	L.topH = demoTopH
	L.areaTop = L.topH + demoTopGap
	L.areaBot = c.h - demoBottomBand
	if L.areaBot < L.areaTop+160 {
		L.areaBot = L.areaTop + 160
	}
	L.twoPlayer = twoPlayer
	h := L.areaBot - L.areaTop
	if twoPlayer {
		// 2P 同屏（.so 实测）：全场只有一块 Viewport、一次 glViewport(0,0,w,h)——1P 红与 2P 蓝共用
		// 同一块全屏场地、同一尺度（unit 与单人完全相同）；蓝方不是另一块小视口，而是把同一份
		// court 坐标按 (1−x, 1−y) 画出来（buildSceneSnapshot 里 side==1 的音符/圆盘整体 180° 旋转：
		// 判定线在顶边、TOP 圆盘在 y=199/runway、主轨左右对调）。等价于同一 box 的 180° 翻转视口。
		L.courtR = makeDemoCourtView(chart.SideRed, 0, L.areaTop, c.w, h, false)
		L.courtB = makeDemoCourtView(chart.SideBlue, 0, L.areaTop, c.w, h, true)
	} else {
		L.courtR = makeDemoCourtView(chart.SideRed, 0, L.areaTop, c.w, h, false)
		L.courtB = makeDemoCourtView(chart.SideBlue, 0, L.areaTop, c.w, h, false)
	}
	L.progY = c.h - 32
	L.hintY = c.h - 12.8
	L.progX = L.padX + 70
	L.progW = c.w - 2*L.padX - 140
	if L.progW < 24 {
		L.progW = 24
	}
	L.progHit = uiRect{L: L.progX - 8, T: L.progY - 12, R: L.progX + L.progW + 8, B: L.progY + 12}

	// 顶栏右侧按钮：退出 / 暂停（顶栏减 20% 后按钮高度 30→26，垂直居中）
	const btnH float32 = 26
	btnY := (L.topH - btnH) / 2
	L.exitBtn = uiRect{L: c.w - L.padX - 104, T: btnY, R: c.w - L.padX, B: btnY + btnH}
	L.pauseBtn = uiRect{L: L.exitBtn.L - 8 - 96, T: btnY, R: L.exitBtn.L - 8, B: btnY + btnH}

	// 右侧面板（贴右缘、场地垂直中点）：难度切换 3 按钮 / 速度滑块（左右拖拽）/ 重新开始
	const (
		panelW   float32 = 160
		diffLblH float32 = 16
		spdLblH  float32 = 18
		diffBH   float32 = 30
		spdBH    float32 = 22
		restartH float32 = 36
	)
	panelL := c.w - L.padX - panelW
	panelR := c.w - L.padX
	totalH := diffLblH + 4 + diffBH + 16 + spdLblH + 6 + spdBH + 16 + restartH
	y := L.midY() - totalH/2
	const dGap float32 = 6
	dw := (panelW - 2*dGap) / 3
	for i := 0; i < 3; i++ {
		bx := panelL + float32(i)*(dw+dGap)
		L.diffBtns[i] = uiRect{L: bx, T: y + diffLblH + 4, R: bx + dw, B: y + diffLblH + 4 + diffBH}
	}
	y += diffLblH + 4 + diffBH + 16 + spdLblH + 6
	L.spdTrack = uiRect{L: panelL, T: y, R: panelR, B: y + spdBH}
	y += spdBH + 16
	L.restartBtn = uiRect{L: panelL, T: y, R: panelR, B: y + restartH}

	// 结束卡片按钮（居中）
	cx, cy := c.w/2, L.midY()
	L.replayBtn = uiRect{L: cx - 178, T: cy + 34, R: cx - 10, B: cy + 76}
	L.backBtn = uiRect{L: cx + 10, T: cy + 34, R: cx + 178, B: cy + 76}
	return L
}

// noteSize 把编辑器里的贴图基准尺寸（480 宽单侧下的 34/36）换算到演示场地（按该侧 court 宽）。
func (l demoLayout) noteSize(side chart.Side, base float32) float32 {
	if base <= 0 {
		base = 36
	}
	sz := l.view(side).runX() * base / 480.0 * 1.26
	if sz < 22 {
		sz = 22
	}
	if sz > 76 {
		sz = 76
	}
	return sz
}

// ── 演示绘制 ────────────────────────────────────────────────────────────────

func demoRGB(side chart.Side, gold bool) (float32, float32, float32) {
	if gold {
		return 255, 205, 100
	}
	if side == chart.SideBlue {
		return 90, 180, 255
	}
	return 255, 95, 125
}

func demoRGBA(side chart.Side, gold bool, alpha float32) render.Color {
	r, g, b := demoRGB(side, gold)
	return rgba(r, g, b, demoClamp01F(alpha))
}

// drawDemo 绘制整个游戏演示画面（演示模式下取代编辑器界面）。
func (a *App) drawDemo(c *canvas) {
	d := a.demo
	if d == nil {
		return
	}
	L := demoLayoutAt(c, d.two)

	// 1. 背景
	c.r.FillRect(rect(0, 0, c.w, c.h), render.Hex(0x05070c))
	bx, by := c.w/2, L.areaTop+(L.areaBot-L.areaTop)*0.25
	c.r.FillRadialGradient(rect(0, 0, c.w, c.h), bx, by, bx, by, c.w*0.72, c.h*0.85,
		render.Stop{Pos: 0, Color: render.Hex(0x142033)},
		render.Stop{Pos: 0.55, Color: render.Hex(0x121a28)},
		render.Stop{Pos: 1, Color: render.Hex(0x05070c)},
	)

	// 2. 场地（.so：全场只有一块 Viewport）——单人：一块正向场；双人：红蓝共用同一块全屏场地，
	//    2P 蓝方把整块场地按 (1−x, 1−y) 旋转 180° 叠画在同一 box 上（底只铺一次）。
	if d.two {
		a.drawDemoCourt(c, L, chart.SideBlue, true)
		a.drawDemoCourt(c, L, chart.SideRed, false)
	} else {
		if d.hasBlue {
			a.drawDemoCourt(c, L, chart.SideBlue, true)
		}
		if d.hasRed {
			a.drawDemoCourt(c, L, chart.SideRed, true)
		}
	}

	// 3. 音符 / 命中特效
	a.drawDemoObjects(c, L)
	a.drawDemoFx(c, L)

	// 4. 暂停遮罩（压在场地之上、HUD 之下，按钮保持可读）
	if d.phase == demoPaused {
		a.drawDemoPaused(c, L)
	}

	// 5. 顶栏 + 进度条
	a.drawDemoHUD(c, L)

	// 6. 演奏完成卡片
	if d.phase == demoFinished {
		a.drawDemoFinished(c, L)
	}

	// 7. 右侧操作面板（难度 / 速度 / 重新开始）——压在完成卡片遮罩之上，任何阶段都可见可点
	a.drawDemoPanel(c, L)
}

// drawDemoCourt 画单侧场地（全部按 Viewport 的 court 坐标）：视口 box、7 条主轨、3 条 TOP 轨、
// 上排判定金线（court.y = 1−199/722）、主判定线（court.y = 1）、侧别标签。
func (a *App) drawDemoCourt(c *canvas, L demoLayout, side chart.Side, withBg bool) {
	v := L.view(side)
	if !v.valid() {
		return
	}
	accent := colRed
	label := "1P · 红"
	if side == chart.SideBlue {
		accent = colBlue
		label = "2P · 蓝"
	}
	box := render.Rect{L: v.boxL, T: v.boxT, R: v.boxR, B: v.boxB}
	c.r.PushClip(box)
	if withBg {
		// v2.0：场地底板使用 APK official_skin / 素材 00_Share 的 gm_bg_classic_default.png
		// （shader_3：背景 720×1024 按 cover 铺满 innerRect，非 pastel 时亮度 ×0.65）。
		if c.r != nil && c.r.HasImage("gm/gm_bg_classic_default") {
			iw, ih := c.r.ImageSize("gm/gm_bg_classic_default")
			bw, bh := box.R-box.L, box.B-box.T
			if iw > 0 && ih > 0 && bw > 0 && bh > 0 {
				sc := math.Max(float64(bw)/float64(iw), float64(bh)/float64(ih))
				dw, dh := float32(float64(iw)*sc), float32(float64(ih)*sc)
				c.r.DrawImage("gm/gm_bg_classic_default", render.Rect{
					L: box.L + (bw-dw)/2, T: box.T + (bh-dh)/2,
					R: box.L + (bw+dw)/2, B: box.T + (bh+dh)/2,
				})
				c.r.FillRect(box, rgba(0, 0, 0, 0.35))
			}
		} else {
			c.r.FillRoundedGradient(box, 14, 14, v.boxL, box.T, v.boxL, box.B,
				render.Stop{Pos: 0, Color: render.Hex(0x0f1829)},
				render.Stop{Pos: 1, Color: render.Hex(0x080c14)},
			)
			c.r.FillRoundedRing(box, 14, 14, c.bw, render.Hex(0x1d2c44))
		}
	}

	// 场地有效区：court.y ∈ [0,1] 的屏幕上下沿（镜像场里上下对调）
	yA, yB := v.lineY(0), v.lineY(1)
	top, bot := yA, yB
	if top > bot {
		top, bot = bot, top
	}

	// 主轨 7 条（court.x = 主轨中心 ± 半轨宽，贯穿 court.y 0→1）
	lw := v.runX() * float32(demoLaneW)
	for i := 0; i < len(demoMainX); i++ {
		cx := v.xAt(demoMainX[i])
		lx := cx - lw/2
		col := rgba(255, 255, 255, 0.016)
		if i%2 == 1 {
			col = rgba(255, 255, 255, 0.034)
		}
		c.r.FillRect(render.Rect{L: lx, T: top, R: lx + lw, B: bot}, col)
		c.r.FillRect(render.Rect{L: lx + lw - c.bw, T: top, R: lx + lw, B: bot}, rgba(255, 255, 255, 0.05))
	}
	// TOP 3 条（court.x = TOP 轨中心 0.11/0.5/0.89，贯穿 court.y 0 → 1−199/722）
	tA, tB := v.lineY(0), v.lineY(demoYEndTop)
	ttop, tbot := tA, tB
	if ttop > tbot {
		ttop, tbot = tbot, ttop
	}
	tw := v.runX() * 0.17
	for i := 0; i < len(demoTopX); i++ {
		cx := v.xAt(demoTopX[i])
		lx := cx - tw/2
		c.fillSnap(lx, ttop, tw, tbot-ttop, rgba(255, 196, 81, 0.045))
		c.dashedVPhysical(lx, ttop, tbot, rgba(255, 196, 81, 0.20), true)
		c.dashedVPhysical(lx+tw, ttop, tbot, rgba(255, 196, 81, 0.20), false)
	}
	// 上排判定线（金）
	ty := v.lineY(demoYEndTop)
	c.r.FillRect(render.Rect{L: v.boxL + 10, T: ty - 1, R: v.boxR - 10, B: ty + 1}, rgba(255, 196, 81, 0.42))

	// 上排三圆圈（.so topPocket，sceneElement=2）：固定在 court (demoTopX[i], demoYEndTop)，
	// 素材取自 APK assets/official_skin/gm_parts1.png，按 frag shader pocket() 合成（ring
	// 4,636–204,836 + 三角/横条 teamRect + 绿光晕 208,636–408,836）。
	// 朝向固定不随时间旋转（用户要求「绿球的圈不要旋转」）；只有 2P 镜像场随整块场地 180° 对调。
	pocket := "parts/pocket_red"
	if side == chart.SideBlue {
		pocket = "parts/pocket_blue"
	}
	deg := float32(0)
	if v.flipped {
		deg = 180
	}
	psz := float32(2 * demoPocketRadius * float64(v.runX()))
	pocketDrawn := false
	pocketImg := ""
	if c.r != nil {
		if sk := a.gmSkin(); sk != nil {
			gpx := gmBakePx(c, psz)
			if sp := sk.Pocket(side == chart.SideBlue, gpx); sp != nil {
				pocketImg = "gmsp/pocket/" + strconv.Itoa(b2i(side == chart.SideBlue)) + "/" + strconv.Itoa(gpx)
				if !c.r.HasImage(pocketImg) {
					c.r.PutImage(pocketImg, sp.W, sp.H, sp.Pix)
				}
				pocketDrawn = true
			}
		}
	}
	for i := 0; i < len(demoTopX); i++ {
		px, py := v.pt(demoTopX[i], demoYEndTop)
		if pocketDrawn {
			c.pushRotate(px, py, deg)
			c.r.DrawImage(pocketImg, rect(-psz/2, -psz/2, psz, psz))
			c.resetTransform()
			continue
		}
		if c.r != nil && c.r.HasImage(pocket) {
			c.pushRotate(px, py, deg)
			c.r.DrawImage(pocket, rect(-psz/2, -psz/2, psz, psz))
			c.resetTransform()
			continue
		}
		// 无渲染器（单测）时的矢量回退：细圆环 + 横条
		c.circle(px, py, psz*0.5, accent)
		c.circle(px, py, psz*0.5-c.bw*1.5, render.Hex(0x0b1220))
		c.fill(px-psz*0.44, py-c.bw*1.5, psz*0.88, c.bw*3, accent)
	}

	// 主判定线（court.y = 1，发光）
	jy := v.lineY(1)
	c.r.FillRect(render.Rect{L: v.boxL, T: jy - 10, R: v.boxR, B: jy + 6}, rgba(accent.R*255, accent.G*255, accent.B*255, 0.10))
	c.r.FillRect(render.Rect{L: v.boxL, T: jy - 4.5, R: v.boxR, B: jy + 4.5}, rgba(accent.R*255, accent.G*255, accent.B*255, 0.55))
	c.r.FillRect(render.Rect{L: v.boxL, T: jy - 1.5, R: v.boxR, B: jy + 1.5}, rgba(255, 255, 255, 0.92))

	c.r.PopClip()

	// 侧别标签（正向场在 box 左上角；镜像场的左上角是判定线，放左下角）
	ly := v.boxT + 6
	if v.flipped {
		ly = v.boxB - 24
	}
	c.circle(v.boxL+16, ly+9, 3.5, accent)
	st := c.textStyle(11, 600, render.Hex(0xc7d6ea))
	st.VAlign = 1
	c.textLeft(label, v.boxL+26, ly, 18, st)
}

// drawDemoObjects 画当前时刻的所有演示音符（slide 光带 → 长按连续光带 → 飞行音符 → 长按保持头）。
func (a *App) drawDemoObjects(c *canvas, L demoLayout) {
	d := a.demo
	t := d.now
	c.r.PushClip(render.Rect{L: 0, T: L.areaTop - 2, R: c.w, B: L.areaBot + 2})

	// 1. slide 光带与节点光球（都在主判定线 court.y = 1 上）
	for i := range d.notes {
		o := &d.notes[i]
		if o.kind != demoObjSlide || len(o.nodes) < 2 || t < o.head.start {
			continue
		}
		fade := float32(1)
		if t > o.endT {
			fade = demoClamp01F(float32(1 - (t-o.endT)/400))
		}
		if fade <= 0 {
			continue
		}
		v := L.view(o.side)
		// v2.0：slide 光带优先用 shader_2 ribbon() 官方贴图（slideRibbon：head→tail 金色条带；
		// 末段 spriteVariant=1 在 extents（尾）端加 116×54 金色 dome）。
		gmRib := false
		if c.r != nil {
			sz := L.noteSize(o.side, o.size)
			blue := o.side == chart.SideBlue
			last := len(o.nodes) - 2
			gmRib = true
			for k := 0; k <= last; k++ {
				ax, ay := v.pt(o.nodes[k].x, 1.0)
				bx, by := v.pt(o.nodes[k+1].x, 1.0)
				variant := uint32(0)
				if k == last {
					variant = 1
				}
				if !a.gmDrawRibbon(c, gameskin.SlideRibbon, blue, variant, ax, ay, bx, by, sz*0.55, fade, false, variant == 1) {
					gmRib = false
					break
				}
			}
		}
		if !gmRib {
			for k := 0; k+1 < len(o.nodes); k++ {
				ax, ay := v.pt(o.nodes[k].x, 1.0)
				bx, by := v.pt(o.nodes[k+1].x, 1.0)
				c.r.DrawLine(ax, ay, bx, by, rgba(255, 196, 81, 0.16*fade), 14, render.CapRound, render.DashSolid)
				c.r.DrawLine(ax, ay, bx, by, rgba(255, 206, 100, 0.72*fade), 4.5, render.CapRound, render.DashSolid)
				c.r.DrawLine(ax, ay, bx, by, rgba(255, 240, 200, 0.75*fade), 1.5, render.CapRound, render.DashSolid)
			}
		}
		for k := 1; k < len(o.nodes); k++ {
			nd := o.nodes[k]
			if t > nd.t+140 {
				continue
			}
			nx, ny := v.pt(nd.x, 1.0)
			app := demoClamp01F(float32((nd.t - t + 2600) / 500))
			if app <= 0 {
				continue
			}
			nr := v.runX() * 0.021
			c.r.FillEllipseRadialGradient(nx, ny, nr*2.6, nr*2.6, nx, ny, nr*2.6,
				render.Stop{Pos: 0, Color: rgba(255, 210, 110, 0.55*app)},
				render.Stop{Pos: 1, Color: rgba(255, 200, 90, 0)})
			c.circle(nx, ny, nr, rgba(255, 238, 190, 0.95*app))
			c.circle(nx, ny, nr*0.55, render.Color{R: 1, G: 1, B: 1, A: app})
		}
	}

	// 2. 长按：头—尾连续光带（沿折返轨迹）+ 尾珠（未命中时也画，整条光带拖着头飞）
	for i := range d.notes {
		o := &d.notes[i]
		if o.kind == demoObjLong {
			a.drawDemoHoldBeam(c, L, o, t)
		}
	}

	// 3. 飞行中的音符头
	for i := range d.notes {
		o := &d.notes[i]
		if t > o.hitT || t < o.head.start {
			continue
		}
		a.drawDemoFly(c, L, o)
	}

	// 4. 长按保持中：贴在判定点上的音符头（光带由 drawDemoHoldBeam 连着）
	for i := range d.notes {
		o := &d.notes[i]
		if o.kind != demoObjLong || o.longMs < 1 || t < o.hitT || t >= o.endT {
			continue
		}
		a.drawDemoHold(c, L, o)
	}

	c.r.PopClip()
}

// drawDemoTrail 画飞行音符身后的一小段轨迹拖尾（沿 FoldedFlight 折返路径采样，越靠近音符越亮）。
func (a *App) drawDemoTrail(c *canvas, L demoLayout, o *demoObj, t float64) {
	k := o.head.kAt(t)
	if k <= 0 {
		return
	}
	v := L.view(o.side)
	r, g, b := demoRGB(o.side, o.top)
	// 三段叠加：长而淡 → 短而亮，形成拖尾渐隐
	passes := [3]struct {
		span, alpha float64
		width       float32
	}{
		{0.18, 0.07, 3.2},
		{0.11, 0.14, 3.4},
		{0.05, 0.26, 3.6},
	}
	const n = 8
	for _, ps := range passes {
		p := c.r.NewPath()
		for i := 0; i <= n; i++ {
			kk := k - ps.span*(float64(n-i)/n)
			if kk < 0 {
				kk = 0
			}
			x, y := o.head.posAtK(kk)
			sx, sy := v.pt(x, y)
			if i == 0 {
				p.MoveTo(sx, sy)
			} else {
				p.LineTo(sx, sy)
			}
		}
		p.Stroke(rgba(r, g, b, float32(ps.alpha)), ps.width, render.CapRound, render.JoinRound, render.DashSolid)
	}
}

// drawDemoFly 画一颗沿轨迹飞向判定线的音符头。
func (a *App) drawDemoFly(c *canvas, L demoLayout, o *demoObj) {
	d := a.demo
	v := L.view(o.side)
	x, y := o.head.posAt(d.now)
	sx, sy := v.pt(x, y)
	sz := L.noteSize(o.side, o.size)
	r, g, b := demoRGB(o.side, o.top)

	if o.kind != demoObjLong { // 长按的拖尾就是它的光带本身
		a.drawDemoTrail(c, L, o, d.now)
	}

	// 光晕
	c.r.FillEllipseRadialGradient(sx, sy, sz*1.05, sz*1.05, sx, sy, sz*1.05,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.34)},
		render.Stop{Pos: 0.55, Color: rgba(r, g, b, 0.14)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	// v2.0：优先用官方图集按 shader_2 烘焙的音符精灵（normalPuck/topPuck/slideHead*/长按帽）。
	if !a.gmDrawNoteHead(c, o, sx, sy, sz, 1) {
		c.r.DrawImage(o.asset, rect(sx-sz/2, sy-sz/2, sz, sz))
	}
	if o.sim {
		c.drawSimRing(sx, sy, sz*1.72)
	}
}

// drawDemoHold 画长按保持中贴在判定点上的音符头（光带由 drawDemoHoldBeam 画，连着这个头）。
func (a *App) drawDemoHold(c *canvas, L demoLayout, o *demoObj) {
	d := a.demo
	v := L.view(o.side)
	r, g, b := demoRGB(o.side, o.top)
	sx, jy := v.pt(o.hx, o.hy)
	sz := L.noteSize(o.side, o.size)
	pulse := float32(1 + 0.05*math.Sin(d.animT*16))
	hs := sz * pulse
	c.r.FillEllipseRadialGradient(sx, jy, hs*0.95, hs*0.95, sx, jy, hs*0.95,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.46)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	if !a.gmDrawNoteHead(c, o, sx, jy, hs, 1) {
		c.r.DrawImage(o.asset, rect(sx-hs/2, jy-hs/2, hs, hs))
	}
	if o.sim {
		c.drawSimRing(sx, jy, hs*1.72)
	}
}

// demoPt 是 court 坐标里的一点。
type demoPt struct{ x, y float64 }

// demoHoldPoints 取长按光带的折线顶点：k ∈ [kA, kB] 的两端 + 中间的折返撞墙拐点。
// 每个折返臂内 x、y 都是 k 的线性函数（直线），所以只需连这些拐点，不会切角。
func demoHoldPoints(tr demoTraj, kA, kB float64) []demoPt {
	pts := make([]demoPt, 0, 4)
	add := func(k float64) {
		x, y := tr.posAtK(k)
		pts = append(pts, demoPt{x, y})
	}
	add(kA)
	if d := tr.u1 - tr.u0; math.Abs(d) > 1e-12 {
		lo, hi := tr.u0+d*kA, tr.u0+d*kB
		if lo > hi {
			lo, hi = hi, lo
		}
		for m := math.Ceil(lo); m < hi-1e-9; m++ {
			if kk := (m - tr.u0) / d; kk > kA+1e-9 && kk < kB-1e-9 {
				add(kk)
			}
		}
	}
	add(kB)
	return pts
}

// drawDemoHoldBeam 画长按的连续光带（.so：longHoldBeam，从尾到头）。
// 长按 = 同一条 FoldedFlight 轨迹上相隔 longMs 的两个点：头 k(t)（命中后钉在判定点 k=1），
// 尾 k(t−longMs)（还没起飞时贴在起飞点 k=0，命中后继续沿轨迹滑向判定线）。
// 因此任意时刻 t ∈ [start, hit+longMs] 都有一条从尾连到头的光带（会随折返拐弯），
// 到 t = hit+longMs 时尾珠到达判定点与头「两半合一」。
func (a *App) drawDemoHoldBeam(c *canvas, L demoLayout, o *demoObj, t float64) {
	if t < o.head.start || t > o.endT {
		return
	}
	kHead := o.head.kAt(t)
	if kHead > 1 {
		kHead = 1
	}
	kTail := o.head.kAt(t - o.longMs)
	if kTail < 0 {
		kTail = 0
	}
	if kHead <= kTail {
		return
	}
	v := L.view(o.side)
	sz := L.noteSize(o.side, o.size)
	r, g, b := demoRGB(o.side, o.top)
	pts := demoHoldPoints(o.head, kTail, kHead)
	n := len(pts) - 1
	// v2.0：优先用 shader_2 ribbon() 官方贴图（longHoldBeam：条带 + 两端 116×54 dome；
	// 长按从尾（A）到头（B），尾端帽在 A 外侧、头端帽在 B 外侧，折返多段时只在最外两端加帽）。
	gmBeam := false
	if n > 0 && c.r != nil {
		blue := o.side == chart.SideBlue
		bw := sz * 1.20
		gmBeam = true
		for j := 0; j < n; j++ {
			ax, ay := v.pt(pts[j].x, pts[j].y)
			bx, by := v.pt(pts[j+1].x, pts[j+1].y)
			if !a.gmDrawRibbon(c, gameskin.LongHoldBeam, blue, 0, ax, ay, bx, by, bw, 1, j == 0, j == n-1) {
				gmBeam = false
				break
			}
		}
	}
	if !gmBeam {
		// 回落：逐段画（尾淡头浓）：外发光 → 主体 → 白色芯线
		for j := 0; j < n; j++ {
			f := float32(j+1) / float32(n) // 0 尾 → 1 头
			ax, ay := v.pt(pts[j].x, pts[j].y)
			bx, by := v.pt(pts[j+1].x, pts[j+1].y)
			c.r.DrawLine(ax, ay, bx, by, rgba(r, g, b, 0.05+0.09*f), sz*1.20, render.CapRound, render.DashSolid)
			c.r.DrawLine(ax, ay, bx, by, rgba(r, g, b, 0.30+0.46*f), sz*0.62, render.CapRound, render.DashSolid)
			c.r.DrawLine(ax, ay, bx, by, rgba(255, 255, 255, 0.20+0.42*f), sz*0.16, render.CapRound, render.DashSolid)
		}
	}
	// 尾珠：长按的另一半（t → hit+longMs 时与判定点上的头合一）
	tx, ty := pts[0].x, pts[0].y
	sx, sy := v.pt(tx, ty)
	tsz := sz * 0.74
	c.r.FillEllipseRadialGradient(sx, sy, tsz*0.88, tsz*0.88, sx, sy, tsz*0.88,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.42)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	// v2.0：尾珠也用官方图集音符头（普通/上排），无皮肤时回落旧贴图。
	tailDrawn := false
	if c.r != nil {
		if sk := a.gmSkin(); sk != nil {
			el := gameskin.NormalPuck
			if o.top {
				el = gameskin.TopPuck
			}
			bpx := gmBakePx(c, tsz)
			blueTail := o.side == chart.SideBlue
			if sp := sk.Puck(el, blueTail, bpx); sp != nil {
				key := "puck/" + strconv.Itoa(int(el)) + "/" + strconv.Itoa(b2i(blueTail)) + "/" + strconv.Itoa(bpx)
				tailDrawn = a.gmDraw(c, key, sp, rect(sx-tsz/2, sy-tsz/2, tsz, tsz), 1)
			}
		}
	}
	if !tailDrawn {
		c.r.DrawImage(o.asset, rect(sx-tsz/2, sy-tsz/2, tsz, tsz))
	}
}

// drawDemoFx 画命中特效：中心闪光 + 扩散圆环 + JUST 浮字。
func (a *App) drawDemoFx(c *canvas, L demoLayout) {
	d := a.demo
	for _, f := range d.fx {
		age := d.animT - f.t0
		if age < 0 || age >= demoFxLife {
			continue
		}
		p := float32(age / demoFxLife) // 0 → 1
		v := L.view(f.side)
		x, y := v.pt(f.x, f.y)
		base := float32(0.058) * v.runX()
		r, g, b := demoRGB(f.side, f.gold)
		fade := (1 - p) * (1 - p)

		// v2.0：命中爆炸优先用 gm_red_classic / gm_blue_classic 的 12×6 帧图
		// （shader_2 explosion()：frame = clamp(int(glowStrength·24),0,23)）。
		gmFx := false
		if c.r != nil {
			if sk := a.gmSkin(); sk != nil {
				frame := int(p * 24)
				if frame > 23 {
					frame = 23
				}
				diam := base * 2.6
				if f.small {
					diam = base * 1.5
				}
				bpx := gmBakePx(c, diam)
				blue := f.side == chart.SideBlue
				sp := sk.Explosion(blue, 0, frame, bpx)
				key := "expl/" + strconv.Itoa(b2i(blue)) + "/0/" + strconv.Itoa(frame) + "/" + strconv.Itoa(bpx)
				gmFx = a.gmDraw(c, key, sp, rect(x-diam/2, y-diam/2, diam, diam), 1)
			}
		}

		if !gmFx {
			// 中心闪光
			rad := base * (1.1 + 0.9*p)
			c.r.FillEllipseRadialGradient(x, y, rad, rad, x, y, rad,
				render.Stop{Pos: 0, Color: rgba(r, g, b, 0.14+0.50*fade)},
				render.Stop{Pos: 0.5, Color: rgba(r, g, b, 0.25*fade)},
				render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
			// 扩散圆环
			rr := base * (0.5 + 1.6*p)
			c.r.StrokeEllipse(x, y, rr, rr, rgba(255, 245, 220, 0.85*fade), 2.4*(1-p)+0.6, render.DashSolid)
			c.r.StrokeEllipse(x, y, rr*1.18, rr*1.18, rgba(r, g, b, 0.55*fade), 3.6*(1-p)+0.6, render.DashSolid)
		}

		// JUST 浮字（长按尾 / slide 中间节点不弹）
		if !f.small && p < 0.85 {
			ta := float32(1)
			if p > 0.55 {
				ta = (0.85 - p) / 0.30
			}
			if p < 0.08 {
				ta = p / 0.08
			}
			ta = demoClamp01F(ta)
			st := c.textStyle(12.5, 800, render.Hex(0xffe38a))
			st.Align = 1
			st.VAlign = 1
			ty := y - base*0.55 - p*26
			box := render.Rect{L: x - 40, T: ty - 10, R: x + 40, B: ty + 10}
			sh := st
			sh.Color = render.Color{R: 0, G: 0, B: 0, A: 0.55 * ta}
			for _, o := range [][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				c.r.Text("JUST", render.Rect{L: box.L + o[0], T: box.T + o[1], R: box.R + o[0], B: box.B + o[1]}, sh)
			}
			st.Color = render.Color{R: 1, G: 0.89, B: 0.54, A: ta}
			c.r.Text("JUST", box, st)
		}
	}
}

// drawDemoPaused 画暂停遮罩（只压场地范围，顶栏与按钮保持清晰）。
func (a *App) drawDemoPaused(c *canvas, L demoLayout) {
	c.r.FillRect(rect(0, L.areaTop, c.w, L.areaBot-L.areaTop), rgba(5, 8, 14, 0.62))
	cx := c.w / 2
	cy := L.midY()
	st := c.textStyle(30, 800, render.Hex(0xeef4ff))
	st.Align = 1
	st.VAlign = 1
	c.text("已暂停", render.Rect{L: cx - 200, T: cy - 44, R: cx + 200, B: cy - 2}, st)
	st2 := c.textStyle(13, 400, render.Hex(0x9fb0c7))
	st2.Align = 1
	st2.VAlign = 1
	c.text("按 空格 继续自动演奏", render.Rect{L: cx - 200, T: cy + 6, R: cx + 200, B: cy + 34}, st2)
}

// drawDemoHUD 画顶栏（AUTO 徽标 / 标题 / 连击 / 按钮）与底部进度条。
func (a *App) drawDemoHUD(c *canvas, L demoLayout) {
	d := a.demo

	// 顶栏底
	c.r.FillLinearGradient(rect(0, 0, c.w, L.topH), 0, 0, 0, L.topH,
		render.Stop{Pos: 0, Color: rgba(10, 15, 24, 0.94)},
		render.Stop{Pos: 1, Color: rgba(8, 12, 18, 0.74)})
	c.r.FillRect(render.Rect{L: 0, T: c.snap(L.topH) - c.bw, R: c.w, B: c.snap(L.topH)}, render.Hex(0x1b283c))

	// 左：AUTO 徽标 + 标题（顶栏 35.2，内容按 0.8 比例压紧）
	chip := render.Rect{L: L.padX, T: 7, R: L.padX + 46, B: 29}
	c.r.FillRoundedGradient(chip, 6, 6, chip.L, chip.T, chip.R, chip.B,
		render.Stop{Pos: 0, Color: render.Hex(0xffc451)},
		render.Stop{Pos: 1, Color: render.Hex(0xff8a4c)})
	stA := c.textStyle(10.5, 800, render.Hex(0x1a1206))
	stA.Align = 1
	stA.VAlign = 1
	c.text("AUTO", chip, stA)

	tx := chip.R + 10
	title := "游戏演示模式"
	stTitle := c.textStyle(14, 700, render.Hex(0xeaf2fd))
	stTitle.VAlign = 1
	c.textLeft(title, tx, 1, 18, stTitle)
	tw := c.measure(title, stTitle)
	stSub := c.textStyle(12, 400, render.Hex(0x8b9db6))
	stSub.VAlign = 1
	c.textLeft("自动演奏 · "+d.title+" · "+d.diff, tx+tw+10, 15, 17, stSub)

	// 中：连击
	cx := c.w / 2
	if d.combo > 0 {
		pop := float32(1)
		if dt := d.animT - d.lastHitAnim; dt >= 0 && dt < 0.16 {
			pop = 1 + 0.30*float32(1-dt/0.16)
		}
		stNum := c.textStyle(22*pop, 800, render.Hex(0xffe19a))
		stNum.Align = 1
		stNum.VAlign = 1
		stNum.Tabular = true
		c.text(strconv.Itoa(d.combo), render.Rect{L: cx - 120, T: -2, R: cx + 120, B: 27}, stNum)
		stLbl := c.textStyle(8.5, 600, render.Hex(0xb3955a))
		stLbl.Align = 1
		stLbl.VAlign = 1
		c.text("COMBO", render.Rect{L: cx - 60, T: 26, R: cx + 60, B: 35}, stLbl)
	} else {
		stR := c.textStyle(12, 600, render.Hex(0x5f7391))
		stR.Align = 1
		stR.VAlign = 1
		c.text("READY", render.Rect{L: cx - 80, T: 2, R: cx + 80, B: 33}, stR)
	}

	// 右：按钮
	pauseLabel := "暂停 空格"
	if d.phase == demoPaused {
		pauseLabel = "继续 空格"
	} else if d.phase == demoFinished {
		pauseLabel = "重播 R"
	}
	a.drawDemoHudBtn(c, L.pauseBtn, pauseLabel, d.hoverPause, false)
	a.drawDemoHudBtn(c, L.exitBtn, "退出 Esc", d.hoverExit, true)

	// 底部进度条
	a.drawDemoProgress(c, L)
}

// drawDemoPanel 画右侧操作面板：难度切换（Basic / Medium / Hard，当前难度金色高亮，无音符的难度压暗）、
// 速度滑块（水平拖轨，左 1.0 → 右 3.0，0.1 吸附，标题行右侧显示 x1.0 读数）、「重新开始」按钮。
func (a *App) drawDemoPanel(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil {
		return
	}
	stLbl := c.textStyle(11, 600, render.Hex(0x8b9db6))
	stLbl.VAlign = 1
	// 难度
	c.textLeft("难度", L.diffBtns[0].L, L.diffBtns[0].T-4-16, 16, stLbl)
	for i, dr := range L.diffBtns {
		cur := string(a.State.Difficulty) == string(chart.DIFFS[i])
		has := a.diffHasNotes(chart.DIFFS[i])
		fill := rgba(255, 255, 255, 0.06)
		border := render.Hex(0x2a3a52)
		txt := render.Hex(0xcfe0f4)
		if cur {
			fill = rgba(255, 196, 81, 0.16)
			border = rgba(255, 196, 81, 0.65)
			txt = render.Hex(0xffe19a)
		} else if d.hoverDiff[i] && has {
			fill = rgba(255, 255, 255, 0.13)
			border = render.Hex(0x4b6a94)
			txt = render.Hex(0xffffff)
		}
		if !has {
			txt = render.Hex(0x56667f)
		}
		c.roundBoxBorder(dr.L, dr.T, dr.w(), dr.h(), 8, fill, border, c.bw)
		st := c.textStyle(10.5, 600, txt)
		st.Align = 1
		st.VAlign = 1
		c.text(string(chart.DIFFS[i]), render.Rect{L: dr.L, T: dr.T, R: dr.R, B: dr.B}, st)
	}

	// 速度：标题行「速度」+ 读数 x1.0；下方滑轨左右拖拽
	slTop := L.spdTrack.T - 6 - 18
	c.textLeft("速度", L.spdTrack.L, slTop, 18, stLbl)
	stVal := c.monoStyle(13, 700, render.Hex(0xffe19a))
	stVal.Align = 2
	stVal.VAlign = 1
	c.text("x"+strconv.FormatFloat(d.speed, 'f', 1, 64),
		render.Rect{L: L.spdTrack.L, T: slTop, R: L.spdTrack.R, B: slTop + 18}, stVal)

	cy := (L.spdTrack.T + L.spdTrack.B) / 2
	trL, trR := L.spdTrack.L, L.spdTrack.R
	frac := demoClamp01F(float32((d.speed - demoSpeedMin) / (demoSpeedMax - demoSpeedMin)))
	c.roundBox(trL, cy-3, trR-trL, 6, 3, rgba(255, 255, 255, 0.10))
	kx := trL + (trR-trL)*frac
	if kx-trL > 6 {
		c.r.FillRoundedGradient(render.Rect{L: trL, T: cy - 3, R: kx, B: cy + 3}, 3, 3, trL, cy, trR, cy,
			render.Stop{Pos: 0, Color: render.Hex(0xff6a4c)},
			render.Stop{Pos: 1, Color: render.Hex(0xffc451)})
	}
	active := d.speedDrag || d.hoverSpd
	if active {
		c.circle(kx, cy, 11, rgba(255, 196, 81, 0.22))
	}
	knobCol := render.Hex(0xfff1c9)
	if active {
		knobCol = render.Hex(0xffffff)
	}
	c.circle(kx, cy, 7, knobCol)

	// 重新开始
	rf := rgba(255, 255, 255, 0.06)
	rb := render.Hex(0x2a3a52)
	rt := render.Hex(0xcfe0f4)
	if d.hoverRestart {
		rf = rgba(255, 255, 255, 0.13)
		rb = render.Hex(0x4b6a94)
		rt = render.Hex(0xffffff)
	}
	c.roundBoxBorder(L.restartBtn.L, L.restartBtn.T, L.restartBtn.w(), L.restartBtn.h(), 8, rf, rb, c.bw)
	stR := c.textStyle(12.5, 600, rt)
	stR.Align = 1
	stR.VAlign = 1
	c.text("重新开始", render.Rect{L: L.restartBtn.L, T: L.restartBtn.T, R: L.restartBtn.R, B: L.restartBtn.B}, stR)
}

func (a *App) drawDemoHudBtn(c *canvas, r uiRect, label string, hover, danger bool) {
	fill := rgba(255, 255, 255, 0.06)
	border := render.Hex(0x2a3a52)
	txt := render.Hex(0xcfe0f4)
	if hover {
		fill = rgba(255, 255, 255, 0.13)
		border = render.Hex(0x4b6a94)
		txt = render.Hex(0xffffff)
	}
	if danger && hover {
		fill = rgba(255, 80, 100, 0.20)
		border = rgba(255, 120, 140, 0.70)
	}
	c.roundBoxBorder(r.L, r.T, r.w(), r.h(), 8, fill, border, c.bw)
	st := c.textStyle(12, 600, txt)
	st.Align = 1
	st.VAlign = 1
	c.text(label, render.Rect{L: r.L, T: r.T, R: r.R, B: r.B}, st)
}

func (a *App) drawDemoProgress(c *canvas, L demoLayout) {
	d := a.demo
	centerY := L.progY
	st := c.monoStyle(10.5, 400, render.Hex(0x9fb0c7))
	st.VAlign = 1
	lh := c.monoLH(10.5)
	c.textLeft(formatTime(d.now), L.padX, centerY-lh/2, lh, st)
	stR := st
	stR.Align = 2
	c.text(formatTime(d.endMS), render.Rect{L: c.w - L.padX - 80, T: centerY - lh/2, R: c.w - L.padX, B: centerY + lh/2}, stR)

	bx := L.progX
	bw := L.progW
	frac := float32(0)
	if d.endMS > d.startMS {
		frac = float32((d.now - d.startMS) / (d.endMS - d.startMS))
	}
	frac = demoClamp01F(frac)
	c.roundBox(bx, centerY-3, bw, 6, 3, rgba(255, 255, 255, 0.08))
	fw := bw * frac
	if fw > 6 {
		c.r.FillRoundedGradient(render.Rect{L: bx, T: centerY - 3, R: bx + fw, B: centerY + 3}, 3, 3, bx, centerY, bx+bw, centerY,
			render.Stop{Pos: 0, Color: render.Hex(0xff6a4c)},
			render.Stop{Pos: 1, Color: render.Hex(0xffc451)})
	}
	c.circle(bx+fw, centerY, 5, render.Hex(0xfff1c9))

	stH := c.textStyle(10.5, 400, render.Hex(0x5f6f88))
	stH.Align = 1
	stH.VAlign = 1
	c.text("空格 暂停 / 继续 · R 重播 · Esc 退出 · 进度条拖动倒带 · 右侧调速 1.0–3.0x", render.Rect{L: c.w/2 - 280, T: L.hintY - 9, R: c.w/2 + 280, B: L.hintY + 9}, stH)
}

// drawDemoFinished 画演奏完成卡片：统计 + 「再看一遍」「返回编辑器」。
func (a *App) drawDemoFinished(c *canvas, L demoLayout) {
	d := a.demo
	c.r.FillRect(rect(0, 0, c.w, c.h), rgba(4, 7, 12, 0.70))

	cardW, cardH := float32(460), float32(236)
	cx, cy := c.w/2, L.midY()
	x, y := cx-cardW/2, cy-cardH/2
	for i := 4; i >= 1; i-- {
		e := float32(i) * 4
		c.roundBox(x-e, y-e+float32(i)*3, cardW+2*e, cardH+2*e, 18+e, render.Color{R: 0, G: 0, B: 0, A: 0.08})
	}
	card := render.Rect{L: x, T: y, R: x + cardW, B: y + cardH}
	c.r.FillRoundedGradient(card, 18, 18, x, y, x, y+cardH,
		render.Stop{Pos: 0, Color: render.Hex(0x16233c)},
		render.Stop{Pos: 1, Color: render.Hex(0x0c1424)})
	c.r.FillRoundedRing(card, 18, 18, c.bw, render.Hex(0x35507a))

	stT := c.textStyle(26, 800, render.Hex(0xffe19a))
	stT.Align = 1
	stT.VAlign = 1
	c.text("演奏完成", render.Rect{L: cx - 200, T: y + 22, R: cx + 200, B: y + 64}, stT)

	stSub := c.textStyle(12.5, 400, render.Hex(0x8b9db6))
	stSub.Align = 1
	stSub.VAlign = 1
	c.text(d.title+" · "+d.diff, render.Rect{L: cx - 210, T: y + 68, R: cx + 210, B: y + 90}, stSub)

	stS := c.textStyle(15, 600, render.Hex(0xdbe8fa))
	stS.Align = 1
	stS.VAlign = 1
	c.text("最大连击 "+strconv.Itoa(d.maxCombo)+"  ·  音符 "+strconv.Itoa(d.noteCount)+"  ·  自动演奏",
		render.Rect{L: cx - 210, T: y + 98, R: cx + 210, B: y + 126}, stS)

	a.drawDemoBigBtn(c, L.replayBtn, "再看一遍  R", d.hoverReplay, true)
	a.drawDemoBigBtn(c, L.backBtn, "返回编辑器  Esc", d.hoverBack, false)
}

// drawDemoBigBtn 画结束卡片上的主/次按钮。
func (a *App) drawDemoBigBtn(c *canvas, r uiRect, label string, hover, primary bool) {
	var fill, border, txt render.Color
	if primary {
		stops := []render.Stop{{Pos: 0, Color: render.Hex(0x2f86d8)}, {Pos: 1, Color: render.Hex(0x164a86)}}
		if hover {
			stops = []render.Stop{{Pos: 0, Color: render.Hex(0x4b9bea)}, {Pos: 1, Color: render.Hex(0x1f5da4)}}
		}
		c.r.FillRoundedGradient(c.snapRect(r.L, r.T, r.w(), r.h()), 10, 10, r.L, r.T, r.L, r.B, stops...)
		c.r.FillRoundedRing(c.snapRect(r.L, r.T, r.w(), r.h()), 10, 10, c.bw, render.Hex(0x5fb2ff))
		txt = render.Hex(0xf2f9ff)
	} else {
		fill = rgba(255, 255, 255, 0.06)
		border = render.Hex(0x2f415c)
		txt = render.Hex(0xcfe0f4)
		if hover {
			fill = rgba(255, 255, 255, 0.14)
			border = render.Hex(0x5a7aa8)
			txt = render.Hex(0xffffff)
		}
		c.roundBoxBorder(r.L, r.T, r.w(), r.h(), 10, fill, border, c.bw)
	}
	st := c.textStyle(13.5, 700, txt)
	st.Align = 1
	st.VAlign = 1
	c.text(label, render.Rect{L: r.L, T: r.T, R: r.R, B: r.B}, st)
}
