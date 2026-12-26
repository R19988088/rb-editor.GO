package ui

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"time"

	"rbeditor/internal/assets"
	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
	"rbeditor/internal/platform"
	"rbeditor/internal/rb"
	"rbeditor/internal/render"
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
// 场地坐标 → 屏幕像素 照 rbcore::Viewport 复刻（makeViewport / courtToScreen），
// 但演示模式自 v3.10 起按用户要求调节上下留白比例：不裁掉上下（box 仍 640×1024），
// 把上下激光带从官方 151u 缩到 demoLaserDemo=72u，中间 runway 由 722u 拉大到 880u：
//
//	unit    = min(W/640, H/1024)            （与官方 FullScreen 相同）
//	boxW    = unit·640，boxH = unit·1024
//	屏幕 x  = boxLeft + court.x · boxW
//	屏幕 y  = boxBottom − unit·(72 + 880) + court.y · unit·880   （红正向；蓝 flipped 为 (1−x,1−y)）
//
// 即 court.y=1 是主判定线（在 box 底边上方 72·unit 留白带之上），
// court.y≈0.1125 起飞、向 y 增大方向（屏幕下方）飞行；TOP 音符终点 y = 1 − 199/880（距判定线仍 199u）。
// 官方 .so 的 151u/722u 常量保留在 demoLaserRaw 注释与测试对照中，轨迹公式不依赖 runway 绝对数值。
// 2P（红蓝双侧都有音符）时仍是一块全屏 Viewport（.so：makeViewport 不读 ViewportMode，frame 只调一次
// glViewport(0,0,w,h)）：1P 红正向，2P 蓝把同一份 court 坐标按 (1−x, 1−y) 旋转 180° 叠画（buildSceneSnapshot
// 里 side==1 的音符/圆盘整体取 1−）；绿球（TOP）从正中（spawnX = 0.5）斜飞到自己的 TOP 轨。

const (
	demoH       = demoRunway        // 演示 runway 单位数（v3.10：880；起落点距两端仍为 99u / 199u）
	demoYStart  = 99.0 / demoH      // 起飞点 y ≈ 0.1125
	demoYEndTop = 1.0 - 199.0/demoH // 上排音符终点 y ≈ 0.7739
	demoLaneW   = 7.0 / 54.0        // 主轨宽度（归一化；相邻中心距同为 7/54）

	demoRefW = 640.0  // Viewport 参考宽（court 单位）
	demoRefH = 1024.0 // 完整场地参考高（保留官方上下留白带，不裁掉）
	// v3.10：用户澄清不是砍掉上下，而是调节比例——上下激光留白带保留但缩窄（151u→72u），
	// 中间有效 runway 由 722u 拉大到 880u（1024−2×72），场地整体仍按 640×1024 原比例显示。
	demoLaserDemo = 72.0
	demoRunway    = demoRefH - 2*demoLaserDemo // 880u
	demoLaserRaw  = 151.0                      // 官方 effectivePlayerLaserInset（仅文档/对照保留）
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
	reflesia               bool    // v3.49：悠久（6 代）768×1360 官方场地几何
	boxL, boxT, boxR, boxB float32 // 视口 box（屏幕像素）
	unit                   float64
	x0, y0                 float64
	dx, dy                 float64
}

// makeDemoCourtView 生成演示用场地映射（640×1024 完整比例，不裁掉上下，只调节比例）：
// 上下各保留 demoLaserDemo=72u 留白带（官方 151u 的一半不到），中间 court 有效 runway=880u
// （官方 722u → 880u，中间判定线距离拉大约 +22%；场地整体尺寸/横向比例与官方 1024 一致）。
// 蓝方仍是同一 box 的 180° 翻转（红 y=0/1 对应 box 顶下 72u / 底上 72u，蓝恰好相反）。
// demoYStart=99/880、demoYEndTop=1−199/880 仍保证起落点距两端判定线 99u / 199u。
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
	boxH := unit * demoRefH
	boxL := float64(areaX) + (float64(w)-boxW)*0.5
	boxT := float64(areaY) + (float64(h)-boxH)*0.5
	boxR, boxB := boxL+boxW, boxT+boxH

	laser := demoLaserDemo
	runway := demoRunway
	v.boxL, v.boxT, v.boxR, v.boxB = float32(boxL), float32(boxT), float32(boxR), float32(boxB)
	v.unit = unit
	if flipped {
		// 180° 旋转：court.x=0 在 box 右缘，court.y=0 在下方、y=1 判定线距 box 顶 72u。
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

// v3.42：按 libafp 实证 afp 编码帧率 60.0fps 重算窗口——覆盖最长官方序列 eff_justreflec 34 帧 = 34/60 ≈ 0.567s
// （exp1_just 32 帧 ≈ 0.533s、exp1_bigbang 29 帧 ≈ 0.483s 均在窗口内）。原 0.46 为估算占位。
const demoFxLife = 34.0 / 60.0

type demoObjKind int

const (
	demoObjNote demoObjKind = iota
	demoObjLong
	demoObjSlide
	demoObjBigBang
	demoObjSwitch
)

// demoSkin 是自动演奏模式的两套皮肤（顶栏切换）：
//   - 悠久（零值/默认）：6 代官方素材（gmobject.ifs 218 张 + gmbg_00 场地背景），
//     有 BigBang / Switch 与官方命中特效；
//   - 经典：原 RB+ 5 代 classic 皮肤（gm/* 图集）；大按钮只在悠久出现，经典不绘制 BigBang / Switch。
type demoSkin int

const (
	demoSkinReflesia demoSkin = iota // 悠久（默认，6 代）
	demoSkinClassic                  // 经典（5 代）
)

var (
	demoSkinLabels = [2]string{"经典", "悠久"}
	demoSkinOrder  = [2]demoSkin{demoSkinClassic, demoSkinReflesia}
)

// isReflesia 返回当前演示是否使用悠久皮肤（大按钮/BigBang 仅此时可见）。
func (d *demoState) isReflesia() bool {
	return d != nil && d.skin == demoSkinReflesia
}

// demoTraj 是一条 FoldedFlight 轨迹（归一化场地坐标：x/y ∈ [0,1]，y 向下）。
type demoTraj struct {
	x0, x1     float64
	yStart     float64
	yEnd       float64
	linear     bool    // 反射子音符：从反射源命中点直线飞向自身目标点（不走 FoldedFlight 折返）
	c, p       float64 // C 与 P = 1 − 2C
	u0, u1     float64 // 展开坐标（u1 已含镜像 + lane）
	baseFly    float64 // 1.0x 时的基础飞行时长（ms），调速只改 start 不改 hit
	start, hit float64 // 实际起飞 / 命中时间（谱面 ms）
	// v3.51：悠久（6 代）音源物件入场等待拍（官方 source_entry_steps = 1 拍）：
	// 在 [start−wait, start) 停在入场线，头部按 entry_alpha 由 0.7 放大到 1.0 并淡入；
	// 经典皮肤与 JR 反射子球 wait=0（行为不变）。
	wait, baseWait float64
}

// demoNode 是 slide/Switch 路径节点（归一化 x + 命中时间）。
// 对 Switch 节点：route 是 RBFF v20 SOP 表原始低 2 位（bit0 同押环、bit1 斜向环）。
type demoNode struct {
	x, t  float64
	route int
}

// demoObj 是一个演示音符（普通 / 长按 / slide 头）。
type demoObj struct {
	kind    demoObjKind
	id      string // 源音符 ID（用于链组/连线映射）
	side    chart.Side
	top     bool
	lane    int // 谱面原始 lane（.so LiveNote+0x84；v3.20 用于 launchJrChildren 的 long/top 子球 lane 规则）
	vert    bool
	sim     bool
	jreflec bool    // JustReflec 金色普通音符（可左右滑加分）
	target  bool    // 反射源（Links 的 From 端点）：编辑器显示金色 target_* 球，演示用 GoldPuck 同款金色
	big     bool    // v3.25：BigBang 大号横条（RBFF v20 raw position 0/6 → obj_bigbang_big_*；1/3/5 → small）
	diag    bool    // v3.78：悠久 magic bit1（0x02）→ 斜向同押环 eff_douji_naname_{red,blue}（RecollectBeat scene_render diagonal_ring）
	asset   string  // 音符贴图名（parts/*）
	size    float32 // 贴图基准尺寸（36 / 34）
	head    demoTraj
	hitT    float64
	endT    float64 // 长按尾 / slide 末节点时间
	longMs  float64
	nodes   []demoNode // slide 路径（含头）
	hx, hy  float64    // 头部命中点（归一化）

	// v2.3：.so buildSceneSnapshot 长按/滑条按住环（holdJudgmentRing 16 / slideHoldRing 34）
	// 的每音符随机装饰（a6adc/a6ae0 存 [sp+0x2ac]/[sp+0x2b0]）：
	// ringAng ∈ [0,2π)（x12×2π/3,000,000），ringVar = 0..4（spriteVariant）。
	ringAng float64
	ringVar uint32

	// parentPlus1：反射子音符（Links 的 To）指向父音符在 notes 中的下标 +1；0 = 普通音符。
	// 子音符在父音符判定前不显示，判定后从父音符命中点（对方半场镜像坐标）反弹飞向自身目标点。
	parentPlus1 int
}

// demoJudge 是一次判定的结果（对应 .so rbcore::Judgment：0=JUST,1=GREAT,2=GOOD,3=MISS）。
// 零值 = JUST：P1 自动演奏全部 JUST，旧测试/旧事件无需改动。
type demoJudge uint8

const (
	demoJudgeJust demoJudge = iota
	demoJudgeGreat
	demoJudgeGood
	demoJudgeMiss
)

// demoCPUSkillLevel 是演示模式 P2 对手（蓝侧）使用的官方 CpuRivalAgent 技能等级（1..10）。
// 官方单人对战把 CPU 等级放在 JudgeSettings+0x1c；演示没有对局设置界面，固定取最强 Lv.10
// （能力 s∈[0.85,0.91]、JR 概率 0.70），行为随机流仍由当前谱面的 RandSeed 确定性派生。
const demoCPUSkillLevel = 10

// demoHitEv 是一次判定事件（普通音符/长按头/长按尾/slide 节点都各有一条）。
type demoHitEv struct {
	t, x, y float64
	side    chart.Side
	gold    bool             // 上排 / slide / 成功发射的 JustReflec → 金色特效（v3.22：未发射的 JR 命中不置金）
	jreflec bool             // JustReflec 金色普通音符（谱面标志；是否触发 +10/横滑由发射结果决定）
	small   bool             // 长按尾 / slide 中间节点 → 小特效、不弹 JUST
	keep    bool             // v3.46：长按尾收尾判定（KEEP）→ 悠久皮肤播官方 exp_keep 序列 + judge_keep 判定字
	head    demoTraj         // v3.20：普通音符命中事件的父轨迹副本（供 jrAttack 切线朝向）
	jrBalls []demoJrBallSpec // v3.17：.so prepareRebounds 选出的反弹子球（飞行时长/落点；nil=无合格候选）

	// v3.23：官方判定 / CPU 对手 / 能量与方向
	judge      demoJudge // 判定结果；默认 0=JUST
	cpu        bool      // 属于 P2 CPU 对手（2P 蓝侧），由 CpuRivalAgent 生成判定与 JR 决策
	noCharge   bool      // 长按尾 / slide 后续节点：官方 recordJudgment 只在音符头 chargeJr，不重复充能
	noteIdx    int       // 构建期指向 demoState.notes 下标（-1=无；attach CPU 判定用）
	jrLaunch   bool      // CPU：本次 JustReflec 已通过官方 rollJustReflec → 发射并扣 1 条
	jrDir      int       // JustReflec 横滑/攻击球攻方视角折返方向 ±1（官方 launchJrChildren bool 第三参数换算）
	bigbang    bool      // v3.26：RBFF v20 BigBang 大音符命中 → 触发官方独有画面震动特效
	bigbangBig bool      // v3.27：BigBang 命中事件的大/小形态（true=pos 0/6 大胶囊）
	reflesia   bool      // v3.28：悠久专属音符（Switch）命中 → 经典皮肤不画特效
	top        bool      // v3.32：上排大音符（TOP）命中 → 悠久金色大光柱/星屑爆闪
}

// demoFx 是一次命中特效（按动画时钟 animT 播放）。
type demoFx struct {
	t0         float64
	x, y       float64
	side       chart.Side
	gold       bool // 金色命中光环
	jreflec    bool // v3.22：仅成功发射的 JUST REFLEC 为 true → 金色 +10 浮字/金爆/横滑
	small      bool
	keep       bool      // v3.46：长按尾 KEEP 判定（exp_keep 序列 + judge_keep 判定字）
	judge      demoJudge // v3.23：浮字 JUST / GREAT / GOOD
	bigbang    bool      // v3.27：6 代官方 BigBang 命中描边闪光（ef_jc_bigbang_*）
	bigbangBig bool      // v3.27：BigBang 大/小形态
	reflesia   bool      // v3.28：悠久专属音符（BigBang/Switch）命中特效；经典皮肤不绘制
	bigNote    bool      // v3.32：上排大音符（TOP）命中 → 悠久金色光柱 + 星屑爆闪（exp1_bigbang 素材）
	top        bool      // v3.51：上排（TOP）命中（官方判字 TOP 列 / TOP 行落点）
	touchVar   int       // v3.30：悠久触点星芒 eff_just_* 形状变体 0..2（按命中次序确定性轮换）
}

type demoState struct {
	active      bool
	phase       demoPhase
	title       string
	diff        string
	two         bool              // 红蓝两侧都有音符 → 2P 同屏（上 2P 蓝 / 下 1P 红，上下分屏）
	hasRed      bool              // 至少有一颗红（1P）音符
	hasBlue     bool              // 至少有一颗蓝（2P）音符
	skin        demoSkin          // v3.28：自动演奏皮肤（悠久=6 代 / 经典=5 代原皮肤）
	geoReflesia bool              // v3.49：演示轨迹/场地是否按 6 代官方 768×1360 几何构建
	lanes       demoLaneSet       // v3.49：该演示使用的轨位/上排落点几何
	danger      demoRFDangerState // v3.60：悠久 HARD DANGER 覆层（20 拍渐入/渐出）

	startMS  float64 // 演示起点（谱面时间 ms）
	endMS    float64 // 演示结束时间
	now      float64 // 当前谱面时间（ms）
	savedNow float64 // 进入前的编辑器播放头（退出时还原）

	useEngine      bool // 时间由音频引擎驱动（有音频且起播成功）
	lastTick       time.Time
	animT          float64 // 动画时钟（秒；暂停时不前进）
	clearMix       float64 // shader_3/4 clearState 过渡（0=default，1=clear；clearZoneActive 时按 1/s 上升）
	speed          float64 // 演示倍速 1.0–3.0（步进 0.1；右侧滑块左右拖拽；默认 2.0）
	seekDrag       bool    // 正在按住进度条无级倒带/快进（期间时钟冻结，松手按原状态续播）
	seekWasPlaying bool    // 按下进度条前处于播放态
	speedDrag      bool    // 正在左右拖拽右侧速度滑块

	notes  []demoObj
	chains [][2]int // 连锁音符相邻对（按 hitT 升序，索引指向 notes；自动演奏连线用）
	hits   []demoHitEv
	hitIdx int
	hitOk  int // 已结算命中事件中的非 MISS 数（clearZoneActive：10·(3·hitOk) ≥ 21·noteCount）

	// 手动游玩（默认）：P1 事件等待玩家输入判定；零值 manual=false 为自动演奏（兼容旧测试/自动开关）。
	manual         bool
	manualPend     []bool    // len(hits)：true=等待玩家输入（仅本地事件）
	manualNoteHead []int8    // len(notes)：0=未判 1=头已命中 2=头 MISS
	manualHold     []bool    // len(notes)：保留字段（长按按住状态）
	manualHoldT    []float64 // len(notes)：最近有效按住时刻
	touches        []demoTouch
	fx             []demoFx
	jrfx           []demoJrFx       // v3.11：JustReflec 命中后的横滑 + 攻击对方加速球（见 demo_jr.go）
	bpms           []chart.BpmEvent // v2.6：按时间升序的 BPM 事件（.so 判定线 glowStrength 按拍脉冲）

	combo     int
	maxCombo  int
	noteCount int
	// headJudge/headJudgeT：每个音符头部判定状态（0=未判 1=命中 2=MISS）与实际判定时刻（ms）。
	// 用于反射子音符判定时刻起跳，以及未按到的长按按官方表现钉在判定线回缩淡出。
	headJudge     []int8
	headJudgeT    []float64
	jrCount       int    // v3.22：成功发射（能量 >1 条=≥2 条且有反弹子球）的 JustReflec 次数
	jrBonus       int    // v3.22：成功发射才结算的 JustReflec 奖励分（每次 +10）
	jrPts         [2]int // JR 能量槽点数 0..50000（P1/P2；.so ScoreState+0x74，1 格=10000）
	lastHitAnim   float64
	shakeT        float64 // v3.26：最近一次 BigBang 命中时的 animT（秒）；<0 表示尚未触发震屏
	finishAtMS    float64 // v3.46：进入 demoFinished 时的墙钟毫秒（全连/EXC 官方演出计时起点；0=未记录）
	clearShowSkip bool    // v3.46：全连/EXC 演出被点击跳过 → 直接进完成卡片
	// v3.62：悠久官方结算入场（clear_00/failed_00）与结算面板状态。
	resultStartMS   float64 // 入场动画起算墙钟 ms（0=finishAtMS + 全连演出时长自动推导）
	resultIntroSkip bool    // 入场动画被点击跳过
	resultCoverTex  string  // 结算封面纹理名（prepareDemoResultCover 预载）
	// v3.63：悠久（6 代）官方音效状态。
	rfLongHoldUntil  float64 // 谱面时间：正在按住的长按/Switch 尾（0=无）；期间约每 280ms 播 long_loop
	rfLongLoopWallMS int64   // 上一次 long_loop 的墙钟毫秒
	rfDamageWallMS   int64   // 上一次 sys_shot_damage 的墙钟毫秒（节流）
	rfResultOKPlayed bool    // 结算入场是否已播 sys_common_ok
	rfNextClicked    bool    // 结算「次へ」点击：已播 sys_common_ok，退出时不再叠窗口音
	rfPrevBestBP     int     // 本次演奏前的历史最佳达成率（×100），-1=无历史
	rfBestDone       bool    // 本次结算是否已完成「读取历史最佳并写入新最佳」

	hoverPause, hoverExit, hoverReplay, hoverBack bool
	hoverSpd, hoverRestart                        bool
	hoverDiff                                     [4]bool
	hoverSkin                                     [2]bool // v3.28：顶栏「经典 / 悠久」皮肤切换悬停
	// v3.25：官方 HOW TO PLAY 弹层（how_1..6）与像素级暂停面板按钮交互
	howtoPage       int  // 0=关闭，1..6=打开对应官方教程页
	howtoWasPlay    bool // 打开弹层前是否处于播放态（关闭时恢复）
	hoverHowto      bool
	hoverFrameStyle bool // v3.54：右侧「框体 N/6」按钮悬停
	hoverAuto       bool // 自动演奏开关悬停
	hoverHowPrev    bool
	hoverHowNext    bool
	hoverHowClose   bool
	hoverPResume    bool
	hoverPRestart   bool
	hoverPExit      bool
	// v3.67：独立纵向游戏窗口（768×1360 官方全屏）下，自定义操作收进左上角「菜单」悬浮层。
	ctrlOpen  bool // 控制面板是否展开
	hoverMenu bool // 左上角菜单按钮悬停
}

// 演示倍速范围：1.0–3.0，步进 0.1（用户需求：右侧切换，小数点后 1 位，如 x2.5）；默认 2.0。
const (
	demoSpeedMin     = 1.0
	demoSpeedMax     = 3.0
	demoSpeedStep    = 0.1
	demoDefaultSpeed = 2.5 // 进入演示时的初始倍速（用户 2026-12-26：默认 2.5 倍；仍可 1.0–3.0 调节）
)

// Just Reflec 奖励分：ReflecBeat 官方规则为每次成功触发的 JUST REFLEC +10 分
// （普通 JUST +3，额外奖励 +10）。v3.22：与能量槽绑定——只有本次命中充能后能量 >1 条（≥2 条）、
// 存在合格反弹子球并成功发射（.so launchJrChildren / note+0x1ba=1）才 +10；0/1 条能量不触发加分。
const demoJustReflecBonus = 10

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
	topLane  int // 上排落点下标（0/1/2；非 Hard 不允许 1）
	vert     bool
}

// demoNoteName 是 y0.a() 里给 JSON "kind" 字段起的名字（.so 再把它解析回枚举）。
func demoNoteName(n *chart.MNote, longMs int, top bool) string {
	switch {
	case n.Kind == chart.KindSlide:
		return "slide"
	case n.Kind == chart.KindBigBang:
		return "bigbang"
	case n.Kind == chart.KindSwitch:
		return "switch_long"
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
	if n.Kind == chart.KindSlide || n.Kind == chart.KindBigBang || n.Kind == chart.KindSwitch {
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
		switch notes[i].Kind {
		case chart.KindSlide:
			if version < 14 {
				version = 14
			}
		case chart.KindBigBang, chart.KindSwitch:
			// RBFF v20 才有 type 3/4；出现新类型时按 v20 转换口径处理。
			if version < 20 {
				version = 20
			}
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
		case n.Kind == chart.KindBigBang || n.Kind == chart.KindSwitch:
			// v20 新类型：固定主轨（BigBang 0/1/3/5/6、Switch 0..6），纵向直落。
			lane = demoE(demoClampInt(rawLane, 0, 6))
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

// demoLaneSpan 是 y0.b() 写入轨道占用表的半开区间：b 已含 +5ms 余量。
type demoLaneSpan struct{ a, b int64 }

// demoAssignRandomLanes 复刻 y1.y0.a() 0x021c–0x08f8：
//   - 0x021c–0x028b：链组内显式 laneIdx 向整组传播（首成员为上排的组跳过）；
//   - 0x02e2–0x043b：生成主/上排序列、每音结束时刻、固定轨 slide 占轨区间；
//   - 0x043b–0x08f8：按 650/500/150/117/220/116ms 阈值与 7 轨掩码给随机轨抽签并写回 laneIdx。
//
// 随机抽取用与 dex 相同的 rng（w.C0995a.b(int[],int) = pick）。
func demoAssignRandomLanes(notes []chart.MNote, cv []demoConvNote, order []int, groups [][]int, groupOf []int, rng *demoRng) {
	n := len(order)
	// 0x021c–0x028b：组内 laneIdx 传播
	for _, mem := range groups {
		if len(mem) == 0 {
			continue
		}
		firstLane := cv[order[mem[0]]].lane
		if firstLane >= 7 && firstLane < 10 {
			continue
		}
		li := -1
		for _, p := range mem {
			if v := cv[order[p]].laneIdx; v >= 0 {
				li = v
				break
			}
		}
		if li >= 0 {
			for _, p := range mem {
				cv[order[p]].laneIdx = li
			}
		}
	}
	hit := make([]int64, n)
	end := make([]int64, n)
	for i, gi := range order {
		h := int64(cv[gi].hit)
		hit[i] = h
		e := h
		switch notes[gi].Kind {
		case chart.KindSlide:
			// y0.a：取 SOP 末点时间（C1.m.w0 = 列表末元素）；为空则回到命中时刻
			if m := len(notes[gi].SlidePath); m > 0 {
				e = int64(math.Round(notes[gi].SlidePath[m-1].Time))
			}
		case chart.KindSwitch:
			if m := len(notes[gi].SwitchPath); m > 0 {
				e = int64(math.Round(notes[gi].SwitchPath[m-1].Time))
			}
		case chart.KindLong:
			e = h + int64(cv[gi].longMs)
		}
		end[i] = e
	}
	mainIdx := make([]int, 0, n)
	mainCum := make([]int64, 0, n)
	topIdx := make([]int, 0, n)
	topCum := make([]int64, 0, n)
	var laneNotes [7][]int
	var laneSpans [7][]demoLaneSpan
	addSpan := func(l0, l1 int, a, b int64) {
		if l0 < 0 {
			l0 = 0
		}
		if l1 > 6 {
			l1 = 6
		}
		if l0 > l1 {
			return
		}
		b += 5 // y0.b()：r9 += 5
		for l := l0; l <= l1; l++ {
			laneSpans[l] = append(laneSpans[l], demoLaneSpan{a: a, b: b})
		}
	}
	mainMax, topMax := int64(math.MinInt64), int64(math.MinInt64)
	for i, gi := range order {
		lane := cv[gi].lane
		if lane >= 7 && lane < 10 {
			if end[i] > topMax {
				topMax = end[i]
			}
			topIdx = append(topIdx, i)
			topCum = append(topCum, topMax)
		} else {
			if end[i] > mainMax {
				mainMax = end[i]
			}
			mainIdx = append(mainIdx, i)
			mainCum = append(mainCum, mainMax)
		}
		li := cv[gi].laneIdx
		if li < 0 {
			continue
		}
		if notes[gi].Kind == chart.KindSlide {
			prevLane, prevT := li, hit[i]
			if len(notes[gi].SlidePath) == 0 {
				addSpan(prevLane, prevLane, prevT, prevT)
			} else {
				for _, sp := range notes[gi].SlidePath {
					nl := prevLane
					if rl := int(math.Round(sp.Lane)); rl >= 0 && rl < 7 {
						nl = 6 - rl
					}
					lo, hi := prevLane, nl
					if lo > hi {
						lo, hi = hi, lo
					}
					pt := int64(math.Round(sp.Time))
					addSpan(lo, hi, prevT, pt)
					prevLane = nl
					prevT = pt
				}
			}
		} else {
			laneNotes[li] = append(laneNotes[li], i)
		}
	}
	spanMax := [7][]int64{}
	for l := 0; l < 7; l++ {
		sp := laneSpans[l]
		sort.SliceStable(sp, func(a, b int) bool { return sp[a].a < sp[b].a })
		pm := make([]int64, len(sp))
		mx := int64(math.MinInt64)
		for i := range sp {
			if sp[i].b > mx {
				mx = sp[i].b
			}
			pm[i] = mx
		}
		spanMax[l] = pm
	}
	var laneCursor [7]int
	laneEnd := [7]int64{}
	for l := range laneEnd {
		laneEnd[l] = math.MinInt64
	}
	tieLanes := make([]int, 7)
	tieFiltered := make([]int, 7)
	absInt := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	for mi := 0; mi < len(mainIdx); mi++ {
		j := mainIdx[mi]
		hitJ := hit[j]
		winEnd := mi + 1
		if groupOf[j] == 0 { // 非链组：窗口延伸到 hit+5ms 内的下一主轨音符
			for winEnd < len(mainIdx) && hit[mainIdx[winEnd]] <= hitJ+5 {
				winEnd++
			}
		}
		occupied, freeLane, freeCount := 0, -1, 0
		for k := mi; k < winEnd; k++ {
			o := mainIdx[k]
			ol := cv[order[o]].laneIdx
			if groupOf[o] == 0 {
				freeCount++
				if ol >= 0 {
					freeLane = ol
				}
			}
			if ol >= 0 {
				occupied |= 1 << uint(ol)
				if notes[order[o]].Kind != chart.KindSlide {
					if v := end[o] + 5; v > laneEnd[ol] {
						laneEnd[ol] = v
					}
				}
			}
		}
		lastWin := mainIdx[winEnd-1]
		for l := 0; l < 7; l++ {
			for laneCursor[l] < len(laneNotes[l]) && laneNotes[l][laneCursor[l]] <= lastWin {
				laneCursor[l]++
			}
		}
		for k := mi; k < winEnd; k++ {
			j = mainIdx[k]
			hitJ = hit[j]
			if cv[order[j]].laneIdx >= 0 {
				continue
			}
			g := groupOf[j]
			var group []int
			ref := j
			if g > 0 {
				group = groups[g-1]
				ref = group[len(group)-1] // C1.m.v0 = 末元素
			}
			refEnd := end[ref]
			thr := int64(117)
			if refEnd > hit[ref] {
				thr = 150
			}
			winStart := hitJ - 650
			winA := refEnd + thr
			winB := winA + 500
			loMain := sort.Search(k, func(x int) bool { return mainCum[x] >= winStart })
			var bonusMask, nearMask, midMask uint32
			for t := loMain; t < len(mainIdx); t++ {
				o := mainIdx[t]
				if hit[o] > winB {
					break
				}
				if notes[order[o]].Kind == chart.KindSlide {
					continue
				}
				ol := cv[order[o]].laneIdx
				if ol < 0 {
					continue
				}
				if g > 0 && groupOf[o] == g {
					continue
				}
				otherEnd := end[o]
				othr := int64(117)
				if otherEnd > hit[o] {
					othr = 150
				}
				otherLimit := otherEnd + othr + 500
				if otherLimit < hitJ {
					continue
				}
				bit := uint32(1) << uint(ol)
				if hit[o] <= winB && hitJ <= otherLimit {
					nearMask |= bit
				}
				if hit[o] <= refEnd+220 && hitJ <= otherEnd+220 {
					midMask |= bit
				}
				if hit[o] <= winA && hitJ <= otherEnd+othr {
					bonusMask |= bit
					nearMask |= (bit >> 1) | (bit << 1)
				}
			}
			isLongJ := end[j] > hitJ
			thr2 := int64(116)
			if thr == 150 {
				thr2 = 150
			}
			limitTop := refEnd + thr2
			loTop := sort.Search(len(topCum), func(x int) bool { return topCum[x] >= hitJ-116 })
			var topLaneMask uint32
			lastTopLane := -1
			for t := loTop; t < len(topIdx); t++ {
				tj := topIdx[t]
				if hit[tj] > limitTop {
					break
				}
				if end[tj]+116 < hitJ {
					continue
				}
				tl := 9 - cv[order[tj]].lane // 0..2
				nearMask |= uint32(1) << uint(tl*3)
				if isLongJ && hit[tj] <= refEnd {
					if lastTopLane < 0 {
						lastTopLane = tl
					}
					topLaneMask |= 1 << uint(tl)
				}
			}
			if topLaneMask == 7 && lastTopLane >= 0 {
				topLaneMask &^= 1 << uint(lastTopLane)
			}
			for tl := 0; tl < 3; tl++ {
				if topLaneMask&(1<<uint(tl)) != 0 {
					base := uint32(1) << uint(tl*3)
					nearMask |= (base >> 1) | (base << 1)
				}
			}
			laneMask := nearMask & 0x7f
			special := freeCount == 2 && g == 0 && freeLane >= 0
			if occupied == 0x7f { // 三轨以上同时占满时清空掩码（y0 L6e7）
				occupied = 0
			}
			bestTime := int64(math.MaxInt64)
			bestScore := 4
			bestCnt := 0
			for c := 0; c < 7; c++ {
				bit := uint32(1) << uint(c)
				if uint32(occupied)&bit != 0 {
					continue
				}
				laneTime := int64(math.MinInt64)
				if laneEnd[c] >= hitJ {
					laneTime = laneEnd[c]
				}
				sp := laneSpans[c]
				lo := sort.Search(len(sp), func(x int) bool { return sp[x].a > refEnd })
				prevEnd := int64(math.MinInt64)
				if lo > 0 {
					prevEnd = spanMax[c][lo-1]
				}
				if prevEnd < hitJ {
					prevEnd = math.MinInt64
				}
				scoreTime := laneTime
				if prevEnd > scoreTime {
					scoreTime = prevEnd
				}
				if laneCursor[c] < len(laneNotes[c]) {
					if ni := laneNotes[c][laneCursor[c]]; hit[ni] <= refEnd {
						if v := end[ni] + 5; v > scoreTime {
							scoreTime = v
						}
					}
				}
				base := 1
				if special && absInt(c-freeLane) < 2 {
					base = 0
				}
				score := base
				switch {
				case scoreTime != math.MinInt64:
					score = 4
				case bonusMask&bit != 0:
					score = 3
				case midMask&bit != 0:
					score = 2
				case laneMask&bit != 0:
					score = 1
				}
				if scoreTime < bestTime || (scoreTime == bestTime && score < bestScore) {
					bestTime = scoreTime
					bestScore = score
					bestCnt = 0
				}
				if scoreTime == bestTime && score == bestScore {
					tieLanes[bestCnt] = c
					bestCnt++
				}
			}
			chosen := 0
			if bestCnt <= 0 {
				chosen = rng.pick(7)
			} else if special && bestCnt > 1 {
				fc := 0
				for x := 0; x < bestCnt; x++ {
					if absInt(tieLanes[x]-freeLane) >= 2 {
						tieFiltered[fc] = tieLanes[x]
						fc++
					}
				}
				if fc > 0 {
					chosen = tieFiltered[rng.pick(fc)]
				} else {
					chosen = tieLanes[rng.pick(bestCnt)]
				}
			} else {
				chosen = tieLanes[rng.pick(bestCnt)]
			}
			if g == 0 {
				cv[order[j]].laneIdx = chosen
			} else {
				for _, mem := range group {
					cv[order[mem]].laneIdx = chosen
				}
			}
			occupied |= 1 << uint(chosen)
			if refEnd > laneEnd[chosen] {
				laneEnd[chosen] = refEnd
			}
		}
	}
}

// demoBigBangBig 是 RBFF v20 type3（6 代大/滑条音符）的宽变体：position 0/6 为大号（360×72），其余为小号（240×72）。
func demoBigBangBig(pos int) bool { return pos == 0 || pos == 6 }

// demoBigBangLane 按原始悠久 rbsim/runtime.go 的 slide 重映射把 v20 type3 的
// position（0..6）归到实际落点主轨：0→1（宽）、1/2→1、3→3、4/5→5、6→5（宽）。
func demoBigBangLane(pos int) int {
	switch pos {
	case 0, 1, 2:
		return 1
	case 4, 5, 6:
		return 5
	default:
		return 3
	}
}

func demoBigBangX(pos int) float64 { return demoBigBangXIn(pos, &demoLanesClassic) }

// demoBigBangXIn 按重映射后的 1/3/5 主轨中心返回大/滑条音符 center x。
// v3.78：原始 rbsim/geometry.go XSlot 对 t190=1（小号 240 宽）在 13..15 槽做 ±b70（64px）补偿：
// 以 1P 红侧（局部镜像后）为准，raw 1/2 落在主轨 1 中心 −64px（128/768），
// raw 4/5 落在主轨 5 中心 +64px（640/768）；raw 0/3/6（宽/中）无偏移。
func demoBigBangXIn(pos int, lanes *demoLaneSet) float64 {
	if lanes == nil {
		lanes = &demoLanesClassic
	}
	lane := demoClampInt(demoBigBangLane(pos), 0, len(lanes.main)-1)
	x := lanes.main[lane]
	if lanes.bigInset > 0 {
		off := 64.0 * lanes.bigInset / 180.0 // 64 / 场地逻辑宽度（由 bigInset=180/W 反推）
		switch pos {
		case 1, 2:
			x -= off
		case 4, 5:
			x += off
		}
	}
	return x
}

// demoPlanSide 对一侧（1P 红 / 2P 蓝）的已排序音符列表复刻 y1.y0.a() 的主算法
// （权威 pc：链构建 0x00ab–0x0193、分组 0x0195–0x021c、override 0x0914–0x0968、
// spawn/抽签/override 0x09a3–0x0a77、bounces 0x0aa5–0x0ada）+ .so LiveNote ctor。
//
//	v3.25：非 Hard 难度绿球（TOP）落点只保留左右两岸 0/2（与 IPA 官方谱面/教程一致）；
//	       谱面若仍出现中心 Lane 1，按出现顺序左右交替重映射（不消耗布局 RNG）。
//
//	order：该侧音符的全局下标，已按 (round(hitTime), note number) 升序（y0.i 的排序器）；
//	结果写入 out[全局下标]。
func demoPlanSide(notes []chart.MNote, cv []demoConvNote, order []int, version int, two bool, hard bool, areaAssigned bool, side chart.Side, rng *demoRng, out []demoPlan, lanes *demoLaneSet) {
	if lanes == nil {
		lanes = &demoLanesClassic
	}
	mainX, topX := lanes.main, lanes.top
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
	// 0x021c–0x08f8：链组 laneIdx 传播 + 随机轨（lane=−2）布局分配；写回 cv[].laneIdx。
	// 悠久 6 代皮肤已由 rbsim AreaMaker 版在 buildDemo 中预先分配（areaAssigned），这里不再跑 APK y0.a 抽签。
	if !areaAssigned {
		demoAssignRandomLanes(notes, cv, order, groups, groupOf, rng)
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
				if li := cv[gi].laneIdx; li >= 0 && li < len(mainX) {
					override[g+1] = mainX[li]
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
	centerTopLeft := false        // 非 Hard 中心 TOP 重映射：true→左(0)，false→右(2)
	for i, gi := range order {
		lane := cv[gi].lane
		top := cv[gi].top
		gid := groupOf[i]
		// x1 = laneX：上排 topLaneCenters[9−lane]（JSON topLane）；主轨 mainCenters[v39]。
		planTopLane := -1
		var x1 float64
		if top {
			tl := 9 - lane
			if !hard && tl == 1 {
				// 非 Hard：绿球落点/目标圈只有左右两个；中心 lane 防御性交替映射到 0/2。
				if centerTopLeft {
					tl = 0
				} else {
					tl = 2
				}
				centerTopLeft = !centerTopLeft
			}
			planTopLane = demoClampInt(tl, 0, len(topX)-1)
			x1 = topX[planTopLane]
			// .so LiveNote ctor：2P 引擎（0x5a==1）先取 topLaneCenters[2−topLane] 再整体镜像
			// x→1−x；演示模式 2P 蓝方场地用 180° 翻转视口（屏幕 = 1−court），故传 court 值时
			// 取镜像前的 2−topLane 下标，经翻转视口后屏幕位置与真机一致。
			if two && side == chart.SideBlue {
				x1 = topX[demoClampInt(2-planTopLane, 0, len(topX)-1)]
			}
		} else {
			li := cv[gi].laneIdx
			if li < 0 {
				// 随机轨已在 demoAssignRandomLanes（y0.a 0x043b–0x08f8）写回 laneIdx；
				// 这里仅作异常谱面的防御性兜底。
				li = 0
			}
			x1 = mainX[demoClampInt(li, 0, len(mainX)-1)]
			if notes[gi].Kind == chart.KindBigBang {
				x1 = demoBigBangXIn(demoClampInt(int(math.Round(notes[gi].Lane)), 0, 6), lanes)
			}
		}
		// 先抽签（无论之后是否被 vertical/0.5/override 覆盖，都消耗 RNG）；
		// 在链组（gid>0）里首次抽签缓存进 cache[gid]，同组共用（0x0a2f–0x0a50）。
		var draw float64
		if gid > 0 {
			if math.IsNaN(cache[gid]) {
				cache[gid] = mainX[rng.pick(len(mainX))]
			}
			draw = cache[gid]
		} else {
			draw = mainX[rng.pick(len(mainX))]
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
		out[gi] = demoPlan{x0: x0, x1: x1, foldLane: foldLane, top: top, topLane: planTopLane, vert: vert}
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
	return newDemoTrajTopY(x0, x1, lane, top, start, hit, demoYEndTop)
}

// newDemoTrajTopY 同 newDemoTraj，但显式指定上排（TOP）落点线的 court y（v3.49 悠久用官方 871/1360）。
func newDemoTrajTopY(x0, x1 float64, lane int, top bool, start, hit, topY float64) demoTraj {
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
		yEnd = topY
	}
	return demoTraj{x0: x0, x1: x1, yStart: demoYStart, yEnd: yEnd, c: c, p: p, u0: u0, u1: u1, baseFly: hit - start, start: start, hit: hit}
}

// newDemoReflectTraj 构造反射子音符的直线轨迹：从反射源命中点 (x0,y0) 飞向自身目标点 (x1,y1)。
// 起飞时刻由父音符实际判定时刻决定（见 syncReflectTrajs），这里只固定几何与命中时刻。
func newDemoReflectTraj(x0, y0, x1, y1, hit float64) demoTraj {
	start := hit - 300
	if start > hit-16 {
		start = hit - 16
	}
	return demoTraj{x0: x0, x1: x1, yStart: y0, yEnd: y1, linear: true, baseFly: hit - start, start: start, hit: hit}
}

// setSpeed 按音符速度倍率重算起飞时刻：命中时刻 hit 与谱面/歌曲时钟不变，
// 起飞 = hit − baseFly/speed。speed>1 时音符在轨道上飞得更快，同轨相邻音符的
// 路径间距按 speed 放大（v1.13 的「整体加速」bug 修正：不再改音频/谱面播放速率）。
func (t *demoTraj) setSpeed(speed float64) {
	if speed <= 0 || t.baseFly <= 0 {
		return
	}
	t.start = t.hit - t.baseFly/speed
	if t.baseWait > 0 {
		t.wait = t.baseWait / speed // v3.51：入场等待拍同样随倍速缩放，飞行段仍保持 baseFly/speed
	}
}

// setWait 设置悠久（6 代）音源物件入场等待拍（ms）。等待占用的时间不能吃掉飞行段，
// 上限取 baseFly−200ms（保证至少约 12 帧的可见飞行）。
func (t *demoTraj) setWait(ms float64) {
	if ms < 0 || math.IsNaN(ms) {
		ms = 0
	}
	if max := t.baseFly - 200; ms > max {
		ms = max
	}
	if ms < 0 || t.hit <= t.start {
		ms = 0
	}
	t.baseWait, t.wait = ms, ms
}

// spawnAt 是音符在入场线出现的时刻（悠久=起飞前一拍；经典=起飞时刻）。
func (t *demoTraj) spawnAt() float64 { return t.start - t.wait }

// entryAlphaAt 是官方 SceneNote::entry_alpha：等待拍内 age/hold_beat_steps（0→1），起飞后恒 1。
func (t *demoTraj) entryAlphaAt(now float64) float32 {
	if t.wait <= 0 || now >= t.start {
		return 1
	}
	e := (now - (t.start - t.wait)) / t.wait
	if e <= 0 {
		return 0
	}
	return float32(e)
}

// entryScaleAt 是官方 head_scale 的入场系数 0.7 + 0.3·entry_alpha。
func (t *demoTraj) entryScaleAt(now float64) float32 {
	return 0.7 + 0.3*t.entryAlphaAt(now)
}

// posAtK 是展开进度 k 处的位置（unclampedPositionAt，§4.4；k 越界夹到端点）。
func (t *demoTraj) posAtK(k float64) (x, y float64) {
	if t.linear {
		if k <= 0 {
			return t.x0, t.yStart
		}
		if k >= 1 || t.hit <= t.start {
			return t.x1, t.yEnd
		}
		return t.x0 + (t.x1-t.x0)*k, t.yStart + (t.yEnd-t.yStart)*k
	}
	ys := t.yStart
	if ys == 0 && t.yEnd != 0 {
		ys = demoYStart
	}
	if k <= 0 {
		return demoClamp(t.x0, t.c, 1-t.c), ys
	}
	if k >= 1 || t.hit <= t.start {
		return demoClamp(t.x1, t.c, 1-t.c), t.yEnd
	}
	u := t.u0 + (t.u1-t.u0)*k
	return t.c + t.p*demoFold(u), ys + (t.yEnd-ys)*k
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
		shakeT:      -10,
		skin:        a.editorSkin,
	}
	if d.title == "" {
		d.title = "未命名谱面"
	}
	flyDefault := st.FlyTime
	if flyDefault <= 0 {
		flyDefault = 2400
	}
	rng := &demoRng{s: uint32(st.RandSeed)}
	// 同时押(sim)：经典皮肤沿用编辑器 rb.MarkSim（同侧同刻 ≥2 个音符）。
	// v3.78：悠久皮肤按 6 代原始 magic 位（RecollectBeat scene_render.rs）：
	//   bit0(0x01) = simultaneous_ring（该音符自身画同押环，不是按“同刻≥2”临时推断）；
	//   bit1(0x02) = diagonal_ring（斜向环 eff_douji_naname_{red,blue}）；
	//   Slide(type3) 永不画同押环；Switch 在头部命中后不再画（见 drawDemoFly/drawDemoHold）。
	//   RBFF v20 导入的音符 Plain 字段恒非 nil（= magic&1），手工谱面 Plain=nil 时退回 MarkSim。
	notes := rb.MarkSim(st.Notes)
	// 反射源（Links 的 From 端点）用 target 贴图（与编辑器 notes.go: targets[l.From]=true 完全一致）。
	targets := make(map[string]bool, len(st.Links))
	for _, lk := range st.Links {
		targets[lk.From] = true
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
	// v3.49：悠久（6 代）皮肤使用官方 768×1360 场地几何（轨位 96..672 / 上排 128·384·640 / 落点线 871）。
	d.geoReflesia = d.skin == demoSkinReflesia
	if d.geoReflesia {
		for i := range notes {
			n := &notes[i]
			if n.Kind == chart.KindBigBang {
				n.Sim = chart.Bool(false)
				continue
			}
			if n.Plain != nil {
				n.Sim = chart.Bool(n.IsPlain())
			}
		}
	}
	// 斜向环位：RBFF v20 extraFlags bit1（0x02），按音符 ID 在构造对象时查询。
	diagByID := make(map[string]bool)
	for i := range st.Notes {
		n := &st.Notes[i]
		if n.Raw != nil && n.Raw.ExtraFlags&0x02 != 0 {
			diagByID[n.ID] = true
		}
	}
	d.lanes = demoLanesClassic
	if d.geoReflesia {
		d.lanes = demoLanesReflesia
	}
	// v1.10.0：按 y1.y0.a() + .so LiveNote ctor 的完整规则算出每颗音符的 x0 / x1 / 折返 lane。
	conv := demoBuildConv(notes, st)
	// 悠久 6 代：随机轨分配使用 rbsim 版 AreaMaker（替换 APK y0.a 的 650/500/... 阈值抽签）；
	// 经典 5 代皮肤仍保持 APK y0.a 原始逻辑。
	areaAssigned := false
	if d.geoReflesia {
		demoAssignAreaMakerLanes(notes, conv, st, uint32(st.RandSeed))
		areaAssigned = true
	}
	verInt := demoVersion(st, notes)
	hard := st.Difficulty == chart.Hard || st.Difficulty == chart.Special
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
		demoPlanSide(notes, conv, order, verInt, d.two, hard || d.geoReflesia, areaAssigned, side, rng, plans, &d.lanes)
	}
	noteHit := make([]int, 0, len(notes)) // d.notes[i] 头部命中事件在 d.hits 中的下标（非普通命中记 -1）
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
			objLane := int(math.Round(n.Lane))
			if top && plan.topLane >= 0 {
				objLane = plan.topLane // 非 Hard 中心 TOP 重映射后的落点轨（JR 子球规则也用实际轨）
			}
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
			// JustReflec 判定与编辑器预览金球保持一致：工程显式 isJustReflec，
			// 或官谱 RBFF 0x20 side_object（导入为 Links.From，编辑器用 target 贴图画金球）。
			// APK y1.AbstractC1175y0 导出 chart JSON：isJustReflec = pointCount>0 || flags&0x20。
			jreflec := n.IsJustReflec() || (n.Kind == chart.KindNote && !n.IsTop() && targets[n.ID])
			switch {
			case n.Kind == chart.KindLong:
				longMs := n.GetLongTime()
				if longMs < 0 {
					longMs = 0
				}
				tr := newDemoTrajTopY(x0, x1, lane, top, hit-fly, hit, d.lanes.topY)
				hx := demoClamp(x1, tr.c, 1-tr.c)
				ni := len(d.notes)
				d.notes = append(d.notes, demoObj{
					kind: demoObjLong, id: n.ID, side: side, top: top, lane: objLane, vert: plan.vert, sim: n.IsSim(), diag: diagByID[n.ID], asset: asset, size: size,
					head: tr, hitT: hit, endT: hit + longMs, longMs: longMs, hx: hx, hy: tr.yEnd,
				})
				noteHit = append(noteHit, -1)
				d.hits = append(d.hits, demoHitEv{t: hit, x: hx, y: tr.yEnd, side: side, gold: top, noteIdx: ni})
				if longMs >= 1 {
					d.hits = append(d.hits, demoHitEv{t: hit + longMs, x: hx, y: tr.yEnd, side: side, gold: top, small: true, keep: true, noCharge: true, noteIdx: ni})
				}
			case n.Kind == chart.KindSlide && len(n.SlidePath) >= 2:
				headLane := demoClampInt(int(math.Round(n.Lane)), 0, len(d.lanes.main)-1)
				hx := d.lanes.main[headLane]
				tr := newDemoTraj(x0, hx, lane, false, hit-fly, hit)
				nodes := []demoNode{{x: hx, t: hit}}
				last := hit
				for k := 1; k < len(n.SlidePath); k++ {
					p := n.SlidePath[k]
					li := demoClampInt(int(math.Round(p.Lane)), 0, len(d.lanes.main)-1)
					tk := math.Max(p.Time, last+1)
					nodes = append(nodes, demoNode{x: d.lanes.main[li], t: tk})
					last = tk
				}
				ni := len(d.notes)
				d.notes = append(d.notes, demoObj{
					kind: demoObjSlide, id: n.ID, side: side, vert: true, sim: n.IsSim(), diag: diagByID[n.ID], asset: asset, size: size,
					head: tr, hitT: hit, endT: last, nodes: nodes, hx: hx, hy: 1.0,
				})
				noteHit = append(noteHit, -1)
				for k, nd := range nodes {
					d.hits = append(d.hits, demoHitEv{t: nd.t, x: nd.x, y: 1.0, side: side, gold: true, small: k > 0, noCharge: k > 0, noteIdx: ni})
				}
			case n.Kind == chart.KindBigBang:
				// RBFF v20 BigBang：纵向直落横条，命中为单次普通判定（不参与 JustReflec 发射）。
				tr := newDemoTrajTopY(x0, x1, 0, false, hit-fly, hit, d.lanes.topY)
				hx := demoClamp(x1, tr.c, 1-tr.c)
				ni := len(d.notes)
				rawPos := demoClampInt(int(math.Round(n.Lane)), 0, 6)
				d.notes = append(d.notes, demoObj{
					kind: demoObjBigBang, id: n.ID, side: side, lane: rawPos, vert: true, sim: n.IsSim(), big: demoBigBangBig(rawPos),
					head: tr, hitT: hit, endT: hit, hx: hx, hy: 1,
				})
				noteHit = append(noteHit, -1)
				d.hits = append(d.hits, demoHitEv{t: hit, x: hx, y: 1, side: side, gold: true, noteIdx: ni, bigbang: true, bigbangBig: demoBigBangBig(rawPos)})
			case n.Kind == chart.KindSwitch:
				// RBFF v20 Switch：黄色 ON 长条；头 + 每个 SOP 检查点各一条判定事件（检查点不重复充能）。
				tr := newDemoTrajTopY(x0, x1, 0, false, hit-fly, hit, d.lanes.topY)
				hx := demoClamp(x1, tr.c, 1-tr.c)
				nodes := []demoNode{{x: hx, t: hit}}
				last := hit
				for _, cp := range n.SwitchPath {
					tk := math.Max(cp.Time, last+1)
					nodes = append(nodes, demoNode{x: hx, t: tk, route: cp.Route})
					last = tk
				}
				ni := len(d.notes)
				d.notes = append(d.notes, demoObj{
					kind: demoObjSwitch, id: n.ID, side: side, lane: demoClampInt(objLane, 0, 6), vert: true, sim: n.IsSim(), diag: diagByID[n.ID],
					head: tr, hitT: hit, endT: last, longMs: last - hit, nodes: nodes, hx: hx, hy: 1,
				})
				noteHit = append(noteHit, -1)
				for k, nd := range nodes {
					d.hits = append(d.hits, demoHitEv{t: nd.t, x: nd.x, y: 1, side: side, gold: true, small: k > 0, noCharge: k > 0, noteIdx: ni, reflesia: true})
				}
			default:
				target := !top && targets[n.ID]
				tr := newDemoTrajTopY(x0, x1, lane, top, hit-fly, hit, d.lanes.topY)
				hx := demoClamp(x1, tr.c, 1-tr.c)
				ni := len(d.notes)
				d.notes = append(d.notes, demoObj{
					kind: demoObjNote, id: n.ID, side: side, top: top, lane: objLane, vert: plan.vert, sim: n.IsSim(), diag: diagByID[n.ID], jreflec: jreflec, target: target, asset: asset, size: size,
					head: tr, hitT: hit, endT: hit, hx: hx, hy: tr.yEnd,
				})
				noteHit = append(noteHit, len(d.hits))
				// v3.24：自动分支方向位 w3=(子音符主球 x1>0.5) 依赖 prepareRebounds 选出的主球，
				// 不能在构建父音符时用 yEnd 猜；由 assignJrRebounds 填 jrDir（CPU 蓝侧随后覆盖）。
				d.hits = append(d.hits, demoHitEv{t: hit, x: hx, y: tr.yEnd, side: side, gold: top || jreflec || target, jreflec: jreflec, top: top, head: tr, noteIdx: ni})
			}
		}
	}

	// 反射子音符（Links.To）：父音符判定后从父命中点（对方半场镜像）反弹飞向自身目标点。
	d.attachReflectionLinks(st.Links)

	// 链组连线：把 st.Chains 每组按 hitT 升序排成相邻对，存 notes 索引；
	// 自动演奏时按当前时间算两端位置画 chainBeam(6)（编辑器预览里的绿色/红蓝连线）。
	if len(st.Chains) > 0 {
		byID := make(map[string]int, len(d.notes))
		for i := range d.notes {
			byID[d.notes[i].id] = i
		}
		for _, group := range st.Chains {
			idx := make([]int, 0, len(group))
			for _, id := range group {
				if k, ok := byID[id]; ok {
					idx = append(idx, k)
				}
			}
			sort.SliceStable(idx, func(i, j int) bool { return d.notes[idx[i]].hitT < d.notes[idx[j]].hitT })
			for i := 0; i+1 < len(idx); i++ {
				d.chains = append(d.chains, [2]int{idx[i], idx[i+1]})
			}
		}
	}

	// v3.17：.so prepareRebounds —— 为每个 JustReflec 父音符在对方半场选真实反弹子音符，
	// 命中时子球飞行时长 = 子音符谱面命中时间 − 父命中时间（不是常数猜测）。
	d.assignJrRebounds(st.Chains, noteHit)

	// v2.3：给每个音符生成按住环的随机角/变体（.so a6adc/a6ae0：角度 = 随机整数 × 2π/3,000,000，
	// 变体 = 0..4）。用确定性的 splitmix64 由序号/命中时间/侧/类型派生，不消耗布局 rng，不改变既有轨位。
	for i := range d.notes {
		o := &d.notes[i]
		seed := uint64(uint32(int64(o.hitT)*1000))<<1 ^ uint64(i+1)*0x9e3779b97f4a7c15
		sideBit := uint64(0)
		if o.side == chart.SideBlue {
			sideBit = 1
		}
		seed ^= sideBit << 41
		seed ^= uint64(int(o.kind)+1) << 47
		if o.top {
			seed ^= 1 << 53
		}
		z := demoRingRand(seed)
		o.ringAng = float64(z>>11) / float64(uint64(1)<<53) * 2 * math.Pi
		o.ringVar = uint32((demoRingRand(z) >> 33) % 5)
	}

	sort.SliceStable(d.hits, func(i, j int) bool { return d.hits[i].t < d.hits[j].t })
	// v3.23：2P 时 P2（蓝侧）接入官方 CpuRivalAgent 算法（判定分布 / MISS 延迟 / JR roll 与方向 /
	// 仅 JUST 才触发 / 能量扣 1 条）；红侧仍为 P1 自动演奏（全 JUST）。
	d.applyCPUOpponent(uint64(uint32(st.RandSeed))*0x9e3779b97f4a7c15 + 0x43505501)
	sort.SliceStable(d.hits, func(i, j int) bool { return d.hits[i].t < d.hits[j].t })

	// v2.6：判定线 glowStrength 的拍脉冲需要 BPM 事件表（.so buildSceneSnapshot a60d0–a6168）。
	if len(st.BPMEvents) > 0 {
		d.bpms = append([]chart.BpmEvent(nil), st.BPMEvents...)
		sort.SliceStable(d.bpms, func(i, j int) bool { return d.bpms[i].Time < d.bpms[j].Time })
	}

	// v3.51：悠久（6 代）音源物件入场等待一拍（官方 rbsim source_entry_steps：3600/到达时 BPM 帧）：
	// 音符先在入场线由 70% 放大到 100% 并淡入（entry_alpha），再起飞。经典皮肤不启用。
	if d.geoReflesia {
		for i := range d.notes {
			o := &d.notes[i]
			if o.parentPlus1 > 0 {
				continue // 反射子音符入场由父判定时刻决定，不走普通入场等待拍
			}
			bpm := demoBpmAtMS(d.bpms, o.hitT)
			if bpm > 0 {
				o.head.setWait(60000.0 / bpm)
			}
		}
	}

	// 起点 = 最早入场时刻（不早于 0）；有音频时再向前预卷到音频 0 对应时刻，
	// 这样调节 offset 后从头演奏不会裁掉 offset 前面的音频（原版悠久/经典同样从音频开头播放）。
	minStart := math.Inf(1)
	for i := range d.notes {
		if s := d.notes[i].head.spawnAt(); s < minStart {
			minStart = s
		}
	}
	if math.IsInf(minStart, 1) || minStart < 0 {
		minStart = 0
	}
	if st.HasAudio {
		pre := -(st.Lead + math.Round(st.Delay))
		if pre < minStart {
			minStart = pre
		}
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
	d.ensureHeadState()
	d.now = d.startMS
	return d
}

// demoBpmAtMS 返回谱面时间 ms 处的 BPM（与 demoRFBeatPulseAt 同口径：默认 150，忽略非法事件）。
func demoBpmAtMS(bpms []chart.BpmEvent, ms float64) float64 {
	bpm := 150.0
	for _, e := range bpms {
		if !(e.Bpm > 0) || math.IsNaN(e.Time) || math.IsNaN(e.Bpm) {
			continue
		}
		if e.Time > ms {
			break
		}
		bpm = e.Bpm
	}
	return bpm
}

// demoBeatPulseAt 复刻 .so buildSceneSnapshot a60d0–a6168 的节拍脉冲：
// beat = 段起点拍 + Δt·bpm/60；脉冲 = 0.3 + 0.7·(1 − frac(beat))。拍点处为 1，线性衰减到拍尾 0.3。
func demoBeatPulseAt(bpms []chart.BpmEvent, nowMS float64) float64 {
	bpm := 150.0
	beat := 0.0
	t0 := 0.0
	for _, e := range bpms {
		if !(e.Bpm > 0) || math.IsNaN(e.Time) || math.IsNaN(e.Bpm) || e.Time < t0 {
			continue
		}
		if e.Time > nowMS {
			break
		}
		beat += (e.Time - t0) * bpm / 60000.0
		t0 = e.Time
		bpm = e.Bpm
	}
	beat += (nowMS - t0) * bpm / 60000.0
	frac := beat - math.Floor(beat)
	if frac < 0 {
		frac += 1
	}
	return 0.3 + 0.7*(1-frac)
}

// demoJudgmentRow 是 shader_2 judgmentLine(5) 的单行输出（y 已除以 max(0.75, r)）：
//
//	beam = exp(-y²·0.75); glow = exp(-y·0.37)·0.36; band = (y−12)·0.59;
//	reflection = exp(-band²)·0.24; alpha = min(1, beam + (glow+reflection)·glowStrength);
//	laser = mix(rim, core, exp(-y²·4))；core = (0.92,0.98,1)。
func demoJudgmentRow(rimR, rimG, rimB, y, glow float64) (r, g, b, a float64) {
	yy := math.Abs(y)
	beam := math.Exp(-yy * yy * 0.75)
	gl := math.Exp(-yy*0.37) * 0.36
	band := (yy - 12.0) * 0.59
	refl := math.Exp(-band*band) * 0.24
	a = math.Min(1, beam+(gl+refl)*glow)
	mix := math.Exp(-yy * yy * 4.0)
	r = rimR*(1-mix) + 0.92*mix
	g = rimG*(1-mix) + 0.98*mix
	b = rimB*(1-mix) + 1.0*mix
	return
}

var demoJudgmentYs = []float64{
	0, 0.2, 0.4, 0.65, 0.9, 1.15, 1.4, 1.7, 2.0, 2.4, 2.9, 3.5, 4.2, 5.0, 6.0,
	7.0, 8.0, 9.0, 9.8, 10.5, 11.0, 11.5, 12.0, 12.5, 13.0, 13.6, 14.4, 15.5, 16.7, 18.0,
}

// demoJudgmentStops 生成覆盖 y∈[−18,18] 的对称纵向渐变停靠点（位置 0 顶 → 1 底，中心 0.5 为判定线）。
func demoJudgmentStops(rimR, rimG, rimB, glow float64) []render.Stop {
	const yMax = 18.0
	ys := demoJudgmentYs
	n := len(ys)
	out := make([]render.Stop, 0, n*2-1)
	for i := n - 1; i >= 0; i-- {
		y := ys[i]
		r, g, b, a := demoJudgmentRow(rimR, rimG, rimB, y, glow)
		out = append(out, render.Stop{Pos: float32((-y + yMax) / (2 * yMax)), Color: render.Color{R: float32(r), G: float32(g), B: float32(b), A: float32(a)}})
	}
	for i := 1; i < n; i++ {
		y := ys[i]
		r, g, b, a := demoJudgmentRow(rimR, rimG, rimB, y, glow)
		out = append(out, render.Stop{Pos: float32((y + yMax) / (2 * yMax)), Color: render.Color{R: float32(r), G: float32(g), B: float32(b), A: float32(a)}})
	}
	return out
}

// demoRingRand 是 splitmix64 的一次混合，用于给按住环派生稳定的随机角/变体。
func demoRingRand(seed uint64) uint64 {
	z := seed + 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// demoSlideXAt 返回 slide 头部命中后（hitT..endT）在判定线上沿节点路径滑行的当前 x（court 坐标）。
// 节点即 demoNode{x = 主轨 x, t = 命中时刻}，两节点之间线性插值；结束时停在末节点。
func demoSlideXAt(o *demoObj, t float64) (float64, bool) {
	if o == nil || len(o.nodes) == 0 || t < o.nodes[0].t {
		return 0, false
	}
	last := len(o.nodes) - 1
	if t >= o.nodes[last].t {
		return o.nodes[last].x, true
	}
	for k := 0; k < last; k++ {
		a, b := o.nodes[k], o.nodes[k+1]
		if t >= a.t && t < b.t {
			if b.t <= a.t {
				return b.x, true
			}
			u := (t - a.t) / (b.t - a.t)
			return a.x + (b.x-a.x)*u, true
		}
	}
	return 0, false
}

// demoWallBounce 是一次折返撞墙（FoldedFlight 展开坐标 u 穿过整数 n 的时刻）。
type demoWallBounce struct {
	t, x, y float64 // 谱面时间 ms、撞墙点 court 坐标
}

// demoWallBounces 复刻 buildSceneSnapshot a7bdc 的 FoldedFlight::recentWallBounces：
// 轨迹展开坐标 u(k)=u0+(u1−u0)k 穿过整数 n 时撞墙，x = n 偶数? C : 1−C，
// y 随 k 线性插值；时间 = start + (hit−start)·k。最多 8 个（span<WallBounce, 8>）。
func demoWallBounces(tr demoTraj) []demoWallBounce {
	d := tr.u1 - tr.u0
	if math.Abs(d) < 1e-12 || tr.hit <= tr.start {
		return nil
	}
	lo, hi := tr.u0, tr.u1
	if lo > hi {
		lo, hi = hi, lo
	}
	out := make([]demoWallBounce, 0, 4)
	for n := math.Floor(lo) + 1; n < hi-1e-9; n++ {
		if n <= lo+1e-9 {
			continue
		}
		kk := (n - tr.u0) / d
		if kk <= 1e-9 || kk >= 1-1e-9 {
			continue
		}
		x := tr.c
		if int64(math.Round(n))&1 != 0 {
			x = 1 - tr.c
		}
		y := demoYStart + (tr.yEnd-demoYStart)*kk
		bt := tr.start + (tr.hit-tr.start)*kk
		out = append(out, demoWallBounce{t: bt, x: x, y: y})
		if len(out) >= 8 {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].t < out[j].t })
	if len(out) > 8 {
		out = out[len(out)-8:]
	}
	return out
}

// demoNoteBornAnim 复刻 wallSpark(12, variant0) 的 220ms 出生光球包络（a7098–a719c）：
// frac = age/220000；半径系数 grow = min(0.4·frac+0.45, 0.85)（frac==1 时取 0.85），
// 透明度 alpha = (1−frac)·0.42；实际半径 = grow·curve，直径 = 2·半径。
func demoNoteBornAnim(ageMS float64) (grow, alpha float64) {
	frac := demoClamp01(ageMS / 220.0)
	if frac >= 1 {
		grow = 0.85
	} else {
		grow = 0.4*frac + 0.45
		if grow > 0.85 {
			grow = 0.85
		}
	}
	alpha = (1 - frac) * 0.42
	return grow, alpha
}

// demoWallSparkAnim 复刻 wallSpark(12, variant1) 的 130ms 撞墙星芒包络（a7c00–a7cc4）：
// frac = age/130000；court 半径 = 0.052 − 0.028·frac（0.023e78 / 0.23ee8），
// 透明度 alpha = 1−frac（coreColor.a = palette.a·(1−frac)·globalAlpha）。
func demoWallSparkAnim(ageMS float64) (radiusCourt, alpha float64) {
	frac := demoClamp01(ageMS / 130.0)
	return 0.052 - 0.028*frac, 1 - frac
}

// demoSlideTailDeg 返回 slide 尾端 longCapBracket(15 variant1) / longTailFlare(35)
// 的屏幕旋转角：末段切线角 atan2(dy,dx) − π/2（a8c60–a8c74，.rodata 0x23d88 = −π/2）。
// 直接取屏幕坐标切线，2P 180° 翻转由 v.pt 自动带出。
func demoSlideTailDeg(L demoLayout, o *demoObj) float32 {
	if o == nil || len(o.nodes) < 2 {
		return 0
	}
	n := len(o.nodes)
	a, b := o.nodes[n-2], o.nodes[n-1]
	v := L.view(o.side)
	x0, y0 := v.pt(a.x, 1.0)
	x1, y1 := v.pt(b.x, 1.0)
	dx, dy := float64(x1-x0), float64(y1-y0)
	if math.Hypot(dx, dy) < 1e-7 {
		return 0
	}
	return float32((math.Atan2(dy, dx) - math.Pi/2) * 180 / math.Pi)
}

// demoFlickerOn 复刻 buildSceneSnapshot a684c–a6930 的闪烁位 [sp+0x2c4]：
// 时间单位为微秒，(nowUS mod 66667) < 33333 → 约 15Hz、亮 33.333ms / 灭 33.334ms。
func demoFlickerOn(nowMS float64) bool {
	us := int64(math.Floor(nowMS * 1000))
	m := us % 66667
	if m < 0 {
		m += 66667
	}
	return m < 33333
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
	a.fieldScrub = nil
	a.volDrag = 0

	d := a.buildDemo()
	d.savedNow = a.State.Now
	// 用户 2026-12-26：默认关闭自动演奏，进入即手动点击游玩（菜单内可重新开启自动）。
	d.manual = true
	d.armManualPending(0)
	d.speed = demoDefaultSpeed
	if a.pendingDemoSpeed >= demoSpeedMin && a.pendingDemoSpeed <= demoSpeedMax {
		d.speed = demoClampSpeed(a.pendingDemoSpeed)
	}
	a.pendingDemoSpeed = 0
	// v3.61：每次进入演示随机两位玩家的悠久角色卡头像（框体下方 YOU/RIVAL 头像窗）。
	// v3.66：从选曲页进入时沿用顶部左右信息卡正在展示的玩家/对手资料，保持前后一致。
	if sel := a.selectUI; sel != nil && sel.profileFresh {
		sel.profileFresh = false
	} else {
		a.pickDemoAvatars()
	}

	if a.engine != nil {
		if a.engine.State().Playing {
			a.engine.Pause()
		}
		a.State.Playing = false
		// 演示从 2.0x 起步（右侧控件可调 1.0–3.0）；其余（音量 / 延迟 / 打击音开关）沿用用户设置。
		// 有效音频偏移 = 谱面 offset（Lead，ms）+ 偏移补偿（Delay，ms），演示与编辑器共用同一引擎参数；官方场地几何不变。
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
	if a.demoSE == nil || a.demoSE.eng != a.engine {
		a.demoSE = newDemoSEBank(a.engine)
	}
	a.demoSE.Reset()
	a.prepareDemoResultCover(d)
	a.demo = d
	if d.isReflesia() {
		// 6 代官方 screen_play.Enter 只播「GAME READY」语音（不走经典 se_window_open），
		// 决定音 sys_decide_music 已由选曲/GMVS 开始动作播放。完整演奏 UI 上的 ARE YOU READY 动画由 drawDemoRfReady6 播放。
		a.demoSE.PlayR6("sys_vox_gameready1", 0.72)
	} else {
		a.demoSE.Play("se_window_open", 0.40)
		a.playDemoStartVoice(d, "SD_CV_REFLECBEAT", 0.62, 0)
	}
	a.demoAdvanceHits()
	// v3.66：进入演奏的全屏淡入（保留音频/语音起播时刻不变，只做视觉过渡）。
	a.startScreenFade()
}

// playDemoStartVoice 播放开局/难度播报语音：demo 有 pre-roll（startMS<0，从音频 0 起播）时
// 延迟到谱面时间 0 再播，保持与之前「语音贴着 0 时刻音乐起播」的相对时机一致。
func (a *App) playDemoStartVoice(d *demoState, name string, gain float64, extraDelay time.Duration) {
	if a == nil || a.demoSE == nil || name == "" {
		return
	}
	delay := extraDelay
	if d != nil && d.startMS < 0 {
		delay += time.Duration(math.Round(-d.startMS)) * time.Millisecond
	}
	if delay > 0 {
		a.demoSE.PlayVoiceAfter(name, delay, gain)
		return
	}
	a.demoSE.PlayVoice(name, gain)
}

// exitDemo 退出演示模式，并把音频引擎 / 播放头还原到进入前。
func (a *App) exitDemo() {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	a.demo = d
	a.demoSE.Reset()
	if d.isReflesia() {
		if !d.rfNextClicked {
			a.demoSE.PlayR6("sys_window_close", 0.42)
		}
	} else {
		a.demoSE.Play("se_window_close", 0.38)
		a.playDemoVoice("SD_CV_THANKYOU", 0.55)
	}
	d.active = false
	d.ctrlOpen = false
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
	// v3.64：从选曲画面进入的演示，退出后回到选曲画面（继续选下一首），否则回编辑器。
	a.pendingDemoStart = false
	if sel := a.selectUI; sel != nil && sel.returnToSelect {
		sel.returnToSelect = false
		sel.starting = false
		sel.active = true
		sel.coverOpen = false
		sel.sortOpen = false
		sel.genreOpen = false
		sel.hoverSortOpt = -1
		sel.hoverFilterOpt = -1
		sel.hoverYouCard = false
		sel.hoverRivalCard = false
		sel.avatar = rand.Intn(demoRFAvatarCount)
		sel.enterT = 0 // v3.66：返回选曲重新播放入场上滑过渡
		sel.mainAnim = 1
		sel.selAnim = 1
		sel.gridAnim = 1
		a.selectRefreshProfiles()
		a.selectEnterAudio()
	}
	a.startScreenFade()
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
	nd.skin = d.skin     // v3.28：切换难度保留当前皮肤
	nd.manual = d.manual // 保留手动/自动模式
	if nd.manual {
		nd.armManualPending(0)
	}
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
	a.demoSE.Reset()
	if nd.isReflesia() {
		a.demoSE.PlayR6("sys_select_difficulty", 0.62)
		a.demoSE.PlayR6("sys_vox_gameready1", 0.70)
	} else {
		a.demoSE.Play("se_select", 0.45)
		a.playDemoStartVoice(nd, demoDifficultyVoice(diff), 0.65, 0)
		a.playDemoStartVoice(nd, "SD_CV_BATTLESTART", 0.62, 340*time.Millisecond)
	}
	a.demoAdvanceHits()
}

// setDemoSkin 顶栏切换「经典 / 悠久」皮肤（v3.28）。立即生效、不打断播放；
// 切到经典时清掉尚未播完的悠久专属命中特效与震屏（大按钮只在悠久显示）。
func (a *App) setDemoSkin(sk demoSkin) {
	// v3.29：演示与编辑器共用同一套皮肤选择（编辑器顶栏也提供切换）。
	a.editorSkin = sk
	d := a.demo
	if d == nil || !d.active || d.skin == sk {
		return
	}
	// v3.49：经典（5 代 640×1024 轨位）与悠久（6 代官方 768×1360 轨位）场地几何不同：
	// 切换皮肤时按新几何重建演示，并用 demoSeek 无缝回到当前演奏进度。
	if d.geoReflesia != (sk == demoSkinReflesia) {
		a.rebuildDemoForSkin(sk)
		if sk == demoSkinReflesia {
			a.demoSE.PlayR6("sys_tab_change", 0.45)
		} else {
			a.demoSE.Play("se_tab", 0.30)
		}
		return
	}
	d.skin = sk
	if sk != demoSkinReflesia {
		if len(d.fx) > 0 {
			out := d.fx[:0]
			for _, f := range d.fx {
				if !f.reflesia && !f.bigbang {
					out = append(out, f)
				}
			}
			d.fx = out
		}
		d.shakeT = -10
	}
	if sk == demoSkinReflesia {
		a.demoSE.PlayR6("sys_tab_change", 0.45)
	} else {
		a.demoSE.Play("se_tab", 0.30)
	}
}

// rebuildDemoForSkin 在演示进行中切换皮肤且场地几何变化（经典 ↔ 悠久）时重建演示：
// 保留演奏进度/倍速/阶段/动画时钟，重放命中前缀（combo/JR/分数状态），不打断引擎播放位置。
func (a *App) rebuildDemoForSkin(sk demoSkin) {
	old := a.demo
	if old == nil {
		return
	}
	now, saved, speed, animT := old.now, old.savedNow, old.speed, old.animT
	phase, finishAt, manual := old.phase, old.finishAtMS, old.manual
	howtoPage, howtoWasPlay := old.howtoPage, old.howtoWasPlay
	nd := a.buildDemo()
	nd.skin = sk
	nd.savedNow = saved
	nd.speed = speed
	nd.manual = manual
	nd.applyNoteSpeed()
	nd.animT = animT
	nd.howtoPage = howtoPage
	nd.howtoWasPlay = howtoWasPlay
	nd.phase = phase
	// 原地更新结构体，保持持有 *demoState 的外部引用（界面/测试）继续有效。
	*old = *nd
	a.demo = old
	a.demoSeek(now)
	old.phase = phase
	old.finishAtMS = finishAt
	a.demoSE.Reset()
}

// restartDemo 从头再放一遍（结束画面「再看一遍」/ R 键）。
func (a *App) restartDemo() {
	d := a.demo
	if d == nil || !d.active {
		return
	}
	d.phase = demoPlaying
	d.ctrlOpen = false
	if d.manual {
		// 手动模式重开：本地判定全部恢复为待判（此前打出的 GOOD/MISS 不残留）
		d.resetLocalManualHits()
		d.armManualPending(0)
	}
	// v3.61：重新开始同样随机换一组 YOU/RIVAL 头像。
	a.pickDemoAvatars()
	a.demoSE.Reset()
	if d.isReflesia() {
		a.demoSE.PlayR6("sys_common_ok", 0.58)
		a.demoSE.PlayR6("sys_vox_gameready1", 0.70)
	} else {
		a.demoSE.Play("se_tab", 0.25)
		a.playDemoStartVoice(d, "SD_CV_BATTLESTART", 0.62, 0)
	}
	d.now = d.startMS
	d.combo = 0
	d.maxCombo = 0
	d.jrCount = 0
	d.jrBonus = 0
	d.jrPts = [2]int{}
	d.hitIdx = 0
	d.hitOk = 0
	d.fx = d.fx[:0]
	d.jrfx = d.jrfx[:0]
	d.lastHitAnim = -10
	d.shakeT = -10
	d.clearMix = 0
	d.finishAtMS = 0
	d.clearShowSkip = false
	d.resultStartMS = 0
	d.resultIntroSkip = false
	d.rfLongHoldUntil = 0
	d.rfLongLoopWallMS = 0
	d.rfDamageWallMS = 0
	d.rfResultOKPlayed = false
	d.rfPrevBestBP = -1
	d.rfBestDone = false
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
		if d.isReflesia() {
			a.demoSE.PlayR6("sys_window_open", 0.45)
		} else {
			a.demoSE.Play("se_window_open", 0.40)
		}
		// 暂停时清空命中特效，避免暂停遮罩下半透明的爆炸/JUST 永久冻在屏幕上。
		d.fx = d.fx[:0]
		d.jrfx = d.jrfx[:0]
	case demoPaused:
		d.phase = demoPlaying
		if d.isReflesia() {
			a.demoSE.PlayR6("sys_window_close", 0.42)
		} else {
			a.demoSE.Play("se_window_close", 0.38)
		}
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
		if d.notes[i].parentPlus1 > 0 {
			continue // 反射子音符的起飞时刻由父判定决定，不随音符速度缩放
		}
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
	a.demoSE.Reset()
	d.lastTick = time.Now()
	if d.manual {
		// 手动游玩拖进度条：本地判定恢复默认（已结算前缀按自动 JUST 回放），游标之后重新待判
		d.resetLocalManualHits()
		d.touches = nil
	}
	d.hitIdx = 0
	d.hitOk = 0
	d.combo = 0
	d.jrCount = 0
	d.jrBonus = 0
	d.jrPts = [2]int{}
	d.fx = d.fx[:0]
	d.jrfx = d.jrfx[:0]
	d.lastHitAnim = -10
	d.shakeT = -10
	d.finishAtMS = 0
	d.clearShowSkip = false
	d.resultStartMS = 0
	d.resultIntroSkip = false
	d.rfLongHoldUntil = 0
	d.rfLongLoopWallMS = 0
	d.rfResultOKPlayed = false
	d.rfPrevBestBP = -1
	d.rfBestDone = false
	// 按前缀重放连击：CPU MISS 断连（与 demoAdvanceHits 同口径），maxCombo 取前缀历史最大值。
	combo, maxCombo := 0, 0
	for d.hitIdx < len(d.hits) && d.hits[d.hitIdx].t <= d.now+0.001 {
		ev := d.hits[d.hitIdx]
		d.hitIdx++
		if ev.judge == demoJudgeMiss {
			combo = 0
			continue
		}
		d.hitOk++
		combo++
		if combo > maxCombo {
			maxCombo = combo
		}
	}
	d.combo, d.maxCombo = combo, maxCombo
	if d.manual {
		// armManualPending 会同时按已结算前缀重建 headJudge/headJudgeT。
		d.armManualPending(d.hitIdx)
	} else {
		d.rebuildHeadJudgePrefix(d.hitIdx)
	}
	// 倒带到目标时刻时，JR 能量槽与 +10 奖励按同一自动判定顺序重放到 hitIdx：
	// 只有成功发射（能量 >1 条且有合格反弹子球）的 JustReflec 才计次数/奖励（与 HUD 统计同源）。
	d.jrPts, d.jrCount = demoJRReplay(d.hits, d.hitIdx, d.two, d.diff)
	d.jrBonus = d.jrCount * demoJustReflecBonus
	if d.clearZoneActive() {
		d.clearMix = 1
	} else {
		d.clearMix = 0
	}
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
	a.demoSE.Tick()
	nowT := time.Now()
	dt := float64(nowT.Sub(d.lastTick)) / 1e6 // ms
	d.lastTick = nowT
	if d.howtoPage > 0 {
		// v3.25：HOW TO PLAY 弹层打开时冻结谱面时钟与动画时钟（音频引擎已在 openDemoHowto 暂停）。
		return true
	}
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
			d.finishAtMS = float64(time.Now().UnixMilli())
			d.clearShowSkip = false
			d.resultStartMS = 0
			d.resultIntroSkip = false
			d.rfLongHoldUntil = 0
			d.rfResultOKPlayed = false
			d.rfPrevBestBP = -1
			d.rfBestDone = false
			if d.useEngine && a.engine != nil {
				a.engine.Pause()
			}
		}
		a.demoAdvanceHits()
		// shader_4 clearMix：clearZoneActive 时以 1.0/s 上升，否则以 1.0/s 回到 0（.so frame 66b68–66c8c）。
		target := 0.0
		if d.clearZoneActive() {
			target = 1
		}
		step := dt / 1000
		if target > d.clearMix {
			d.clearMix = math.Min(1, d.clearMix+step)
		} else {
			d.clearMix = math.Max(0, d.clearMix-step)
		}
		if d.phase == demoFinished {
			// 演奏完成时 animT 停止，最后一批命中特效若不主动清掉会永远留在完成画面。
			d.fx = d.fx[:0]
			d.jrfx = d.jrfx[:0]
			a.playDemoFinishSE(d)
			if d.isReflesia() && !d.rfBestDone {
				// 结算前读取本次会话历史最佳，并把本次成绩写回（供 PREV BEST / NEW RECORD 使用）。
				d.rfPrevBestBP = a.demoRFPrevBestBP(d)
				cur := a.buildDemoRFResult6(d)
				a.demoRFRememberBest(d, cur.ARBP)
				d.rfBestDone = true
			}
		}
		a.demoTickRFSE(d)
	}
	return true
}

// clearZoneActive 复刻 rbcore::ScoreState::clearZoneActive（.so 0x97c08）：
// 自动演奏把每次命中按 JUST 计（权重 3），10·(3·已命中) ≥ 21·总判定数（即权重达到 70%）。
// 另需 total!=0、模式==0、未失败；演示没有 miss/failed 分支。
func (d *demoState) clearZoneActive() bool {
	if d == nil || d.noteCount <= 0 {
		return false
	}
	// v3.23：2P CPU 会 MISS；MISS 不算已命中（只推进游标 hitIdx，不进 hitOk），
	// 否则漏键也会把 clear 进度推上去。无 hits 的单元测试沿用 hitIdx 口径。
	hit := d.hitOk
	if len(d.hits) == 0 {
		hit = d.hitIdx
	}
	return 10*(3*hit) >= 21*d.noteCount
}

// demoAdvanceHits 把已到点的命中事件一次性结算（连击 +1、出特效），并清掉过期特效。
func (a *App) demoAdvanceHits() {
	d := a.demo
	if d == nil {
		return
	}
	if d.manual {
		a.demoManualPoll()
	}
	rate := demoJRChargePerJust(d.diff)
	for d.hitIdx < len(d.hits) {
		ev := d.hits[d.hitIdx]
		manualEv := d.manual && !ev.cpu && d.hitIdx < len(d.manualPend)
		if manualEv {
			if d.manualPend[d.hitIdx] {
				break // 等待玩家输入（或超时 MISS）
			}
			// 玩家已判定：提前命中的事件立即出特效（触手即反馈）；MISS 仍等到事件时刻再结算。
			if ev.judge == demoJudgeMiss && ev.t > d.now+0.001 {
				break
			}
		} else if ev.t > d.now+0.001 {
			break
		}
		d.hitIdx++
		// 记录头部实际判定时刻：反射子音符据此起跳，漏按长按据此回缩淡出。
		if !ev.small && ev.noteIdx >= 0 {
			d.ensureHeadState()
			if ev.noteIdx < len(d.headJudge) && d.headJudge[ev.noteIdx] == 0 {
				if ev.judge == demoJudgeMiss {
					d.headJudge[ev.noteIdx] = 2
				} else {
					d.headJudge[ev.noteIdx] = 1
				}
				d.headJudgeT[ev.noteIdx] = ev.t
			}
		}
		if ev.judge == demoJudgeMiss {
			// v3.23：CPU 判定 MISS —— 断连、不出命中特效、不充能、不发射 JR。
			// v3.43 更正：官方判定 MISS 仍出专属特效 exp_damage（reflecbeat 0x10153a50→0x10148980→0x10165540
			// judge=4 → rec8(side0)/rec12(side1)，gmexp_effect.ifs）；只是不发 gmexp_00 exp1_just 那套普通命中爆炸。
			// reflesia 标记供经典皮肤过滤（6 代专属）。
			d.combo = 0
			if !ev.small && d.isReflesia() && a.demoSE != nil {
				if now := time.Now().UnixMilli(); now-d.rfDamageWallMS >= 50 {
					a.demoSE.PlayR6("sys_shot_damage", 0.55)
					d.rfDamageWallMS = now
				}
			}
			if !ev.small {
				d.fx = append(d.fx, demoFx{t0: d.animT, x: ev.x, y: ev.y, side: ev.side, judge: demoJudgeMiss, small: ev.small, top: ev.top, reflesia: true})
			}
			continue
		}
		// v3.24：官方 SHOT 判定音（玩家取对应判定，CPU 对手用 RIVAL；长按尾/slide 节点 small 不重复播）。
		if !ev.small {
			if d.isReflesia() {
				a.playDemoRFHitSE(d, ev)
			} else if name := demoHitSEName(ev); name != "" {
				a.demoSE.Play(name, 0.60)
			}
		} else if d.isReflesia() && ev.keep {
			if ev.cpu {
				a.demoSE.PlayR6("sys_shot_default1_rival", 0.55)
			} else {
				a.demoSE.PlayR6("sys_shot_default1_long_end", 0.55)
			}
		}
		d.combo++
		if d.combo > d.maxCombo {
			d.maxCombo = d.combo
		}
		d.hitOk++
		d.lastHitAnim = d.animT
		if ev.bigbang && d.isReflesia() && ev.side == demoLocalSide(d) {
			// v3.26：BigBang 命中 → 官方独有振動エフェクト；v3.68 按官方 swing.rs 只在本地侧
			// （1P）BigBang 命中时触发 HUD 水平晃动，2P 对手命中不晃自己的 HUD。
			d.shakeT = d.animT
		}
		// 自动判定（P1）/ CPU 对手（P2）：先按本次判定充能 JR 槽，再结算 JustReflec 发射。
		// 2P 时蓝侧用 P2 自己的能量槽；1P 全归 P1。
		k := 0
		if d.two && ev.side == chart.SideBlue {
			k = 1
		}
		launched := demoApplyJR(ev, &d.jrPts[k], d.diff, rate)
		// v3.22：JustReflec 的 +10 加分/浮字/金爆/横滑/攻击球全部与能量绑定——
		// 只有本次命中充能后能量 >1 条（≥2 条）且存在合格反弹子球、launchJrChildren 成功（.so note+0x1ba=1）
		// 才触发；0/1 条能量或未发射时按普通判定结算（不显示 JUST REFLEC +10、不播横滑）。
		fxGold, fxJR := ev.gold, false
		if ev.jreflec {
			if launched {
				d.jrCount++
				d.jrBonus += demoJustReflecBonus
				fxJR = true
				if d.isReflesia() {
					if ev.cpu || (d.two && ev.side == chart.SideBlue) {
						a.demoSE.PlayR6("sys_shot_default1_bigbang_rival", 0.60)
					} else {
						a.demoSE.PlayR6("sys_shot_default1_bigbang", 0.60)
					}
				} else {
					a.demoSE.Play("se_special", 0.55)
				}
				// v3.23：方向不再自造——自动分支用 .so a5984/a5994 的 (主球 x1>0.5) 换算（demoJrAutoDir），
				// CPU 分支用 rollJustReflec→nextBool（demoJrCPUDir）；jrDir==0 仅作为旧测试构造事件的兼容回落。
				dir := ev.jrDir
				if dir == 0 {
					dir = demoJrFlickDir(ev.x, d.jrCount)
				}
				// v3.11：JustReflec 命中 → 金色音符横滑 + 攻击对方加速球（.so launchJrChildren/横滑）
				d.jrfx = append(d.jrfx, demoJrFx{
					t0: d.animT, hitMS: ev.t, x: ev.x, y: ev.y, startX: 1 - ev.x, side: ev.side,
					dir: dir, seed: uint32(d.jrCount)*2654435761 + 1,
					head: ev.head, balls: ev.jrBalls,
				})
			} else {
				fxGold = false
			}
		}
		d.fx = append(d.fx, demoFx{t0: d.animT, x: ev.x, y: ev.y, side: ev.side, gold: fxGold, jreflec: fxJR, small: ev.small, keep: ev.keep, judge: ev.judge, bigbang: ev.bigbang, bigbangBig: ev.bigbangBig, reflesia: ev.bigbang || ev.reflesia, bigNote: ev.top && !ev.bigbang && !ev.small, top: ev.top, touchVar: (d.hitOk + b2i(ev.side == chart.SideBlue)) % 3})
	}
	if len(d.fx) > 0 {
		out := d.fx[:0]
		refFxLife := d.isReflesia()
		for _, f := range d.fx {
			life := demoFxLife
			if refFxLife && f.jreflec {
				life = demoRFJrLife // v3.48：悠久 JustReflec 走官方 124 帧演出
			}
			if d.animT-f.t0 < life {
				out = append(out, f)
			}
		}
		d.fx = out
	}
	if len(d.jrfx) > 0 {
		outJ := d.jrfx[:0]
		for i := range d.jrfx {
			if d.animT-d.jrfx[i].t0 < d.jrfx[i].life() {
				outJ = append(outJ, d.jrfx[i])
			}
		}
		d.jrfx = outJ
	}
}

// ── 演示模式输入 ────────────────────────────────────────────────────────────

func (a *App) demoKeyDown(vk uint32, mods uint32) bool {
	d := a.demo
	if d == nil || !d.active {
		return false
	}
	if d.howtoPage > 0 {
		switch vk {
		case platform.VKEscape, 'H':
			a.closeDemoHowto()
		case platform.VKLeft:
			a.demoHowtoStep(-1)
		case platform.VKRight:
			a.demoHowtoStep(1)
		}
		return true
	}
	switch vk {
	case platform.VKEscape:
		if d.ctrlOpen {
			d.ctrlOpen = false
			return true
		}
		a.exitDemo()
	case ' ':
		a.toggleDemoPause()
	case 'R':
		a.restartDemo()
	case 'H':
		a.openDemoHowto(1)
	case 'M':
		if a.demoLayoutNow().official {
			d.ctrlOpen = !d.ctrlOpen
		}
	case 'A':
		a.setDemoAutoPlay(!d.autoPlayEnabled())
	case platform.VKReturn:
		if d.phase == demoFinished && d.isReflesia() {
			nowMS := float64(time.Now().UnixMilli())
			if a.demoRFClearShowActiveAt(nowMS) {
				d.clearShowSkip = true
				d.resultStartMS = nowMS
			} else if a.demoRFResultIntroActiveAt(d, nowMS) {
				d.resultIntroSkip = true
			} else if a.demoRFResultPanelReadyAt(d, nowMS) {
				a.exitDemo()
			}
		}
	case platform.VKLeft:
		a.demoSeek(d.now - 2000)
	case platform.VKRight:
		a.demoSeek(d.now + 2000)
	}
	return true
}

func (a *App) demoLayoutNow() demoLayout {
	two := false
	hard := a.State.Difficulty == chart.Hard || a.State.Difficulty == chart.Special
	reflesia := false
	if a.demo != nil {
		two = a.demo.two
		hard = a.demo.diff == string(chart.Hard) || a.demo.diff == string(chart.Special)
		reflesia = a.demo.isReflesia()
	} else {
		reflesia = a.editorSkin == demoSkinReflesia
	}
	L := demoLayoutAtMode(newCanvas(a, a.r), two, reflesia)
	L.hard = hard
	return L
}

func (a *App) demoMouseMove(x, y float32) {
	d := a.demo
	if d == nil || a.r == nil {
		return
	}
	L := a.demoLayoutNow()
	if d.howtoPage > 0 {
		_, _, prev, next, closeR := demoHowtoRects(L)
		d.hoverHowPrev = prev.contains(x, y)
		d.hoverHowNext = next.contains(x, y)
		d.hoverHowClose = closeR.contains(x, y)
		return
	}
	var CL demoLayout
	if L.official {
		CL = a.demoCtrlLayout(&canvas{w: L.w, h: L.h})
	}
	d.hoverHowto = L.howtoBtn.contains(x, y)
	d.hoverFrameStyle = L.frameStyleBtn.h() > 0 && L.frameStyleBtn.contains(x, y)
	d.hoverAuto = CL.autoBtn.contains(x, y) || (!L.official && L.autoBtn.contains(x, y))
	if d.phase == demoPaused {
		d.hoverPResume = L.pResumeBtn.contains(x, y)
		d.hoverPRestart = L.pRestartBtn.contains(x, y)
		d.hoverPExit = L.pExitBtn.contains(x, y)
	}
	if d.seekDrag {
		a.demoSeek(a.demoProgressMsAt(L, x))
		return
	}
	if d.speedDrag {
		if L.official {
			a.setDemoSpeed(demoSpeedFromX(CL, x))
		} else {
			a.setDemoSpeed(demoSpeedFromX(L, x))
		}
		return
	}
	if L.official {
		d.hoverMenu = L.menuBtn.contains(x, y)
		d.hoverPause, d.hoverExit = false, false
		d.hoverSpd, d.hoverRestart = false, false
		d.hoverHowto, d.hoverFrameStyle, d.hoverAuto = false, false, false
		d.hoverSkin = [2]bool{}
		d.hoverDiff = [4]bool{}
		if d.ctrlOpen {
			d.hoverSpd = CL.spdTrack.contains(x, y)
			d.hoverRestart = CL.restartBtn.contains(x, y)
			d.hoverHowto = CL.howtoBtn.contains(x, y)
			d.hoverFrameStyle = CL.frameStyleBtn.h() > 0 && CL.frameStyleBtn.contains(x, y)
			d.hoverAuto = CL.autoBtn.contains(x, y)
			for i := range CL.diffBtns {
				d.hoverDiff[i] = CL.diffBtns[i].contains(x, y) && a.diffHasNotes(chart.DIFFS[i])
			}
		}
		nowMS := float64(time.Now().UnixMilli())
		showOn := a.demoRFClearShowActiveAt(nowMS)
		rfResult := d.phase == demoFinished && (a.demoRFResultIntroActiveAt(d, nowMS) || a.demoRFResultPanelReadyAt(d, nowMS))
		d.hoverReplay = d.phase == demoFinished && !showOn && !rfResult && !d.ctrlOpen && L.replayBtn.contains(x, y)
		d.hoverBack = d.phase == demoFinished && !showOn && !rfResult && !d.ctrlOpen && L.backBtn.contains(x, y)
		return
	}
	d.hoverPause = L.pauseBtn.contains(x, y)
	d.hoverExit = L.exitBtn.contains(x, y)
	d.hoverSpd = L.spdTrack.contains(x, y)
	d.hoverRestart = L.restartBtn.contains(x, y)
	for i := range L.skinBtns {
		d.hoverSkin[i] = L.skinBtns[i].contains(x, y)
	}
	for i := range L.diffBtns {
		d.hoverDiff[i] = L.diffBtns[i].contains(x, y) && a.diffHasNotes(chart.DIFFS[i])
	}
	// v3.46：悠久皮肤全连/EXC 演出进行中不响应卡片按钮悬停（演出期间点击=跳过，见 demoMouseDown）。
	nowMS := float64(time.Now().UnixMilli())
	showOn := a.demoRFClearShowActiveAt(nowMS)
	rfResult := d.isReflesia() && d.phase == demoFinished && (a.demoRFResultIntroActiveAt(d, nowMS) || a.demoRFResultPanelReadyAt(d, nowMS))
	d.hoverReplay = d.phase == demoFinished && !showOn && !rfResult && L.replayBtn.contains(x, y)
	d.hoverBack = d.phase == demoFinished && !showOn && !rfResult && L.backBtn.contains(x, y)
}

func (a *App) demoMouseLeave() {
	d := a.demo
	if d == nil {
		return
	}
	d.hoverPause, d.hoverExit, d.hoverReplay, d.hoverBack = false, false, false, false
	d.hoverSpd, d.hoverRestart = false, false
	d.hoverDiff = [4]bool{}
	d.hoverSkin = [2]bool{}
	d.hoverHowto, d.hoverHowPrev, d.hoverHowNext, d.hoverHowClose = false, false, false, false
	d.hoverFrameStyle = false
	d.hoverPResume, d.hoverPRestart, d.hoverPExit = false, false, false
	d.hoverAuto = false
	d.hoverMenu = false
}

// demoMouseUp 松手：结束速度拖拽；结束进度条无级倒带并按按下前的状态续播（播放态 → 从松手位置继续播放；
// 暂停态保持暂停；结束态往回拖 → 恢复播放）。
func (a *App) demoMouseUp(x, y float32) {
	d := a.demo
	if d == nil {
		return
	}
	wasSpdDrag := d.speedDrag
	d.speedDrag = false
	if wasSpdDrag {
		if d.isReflesia() {
			// 悠久：只播 6 代原版确认音，绝不叠经典的声音/语音（原版调速无 SD_CV_DECIDE）。
			a.demoSE.PlayR6("sys_common_ok", 0.50)
		} else {
			a.demoSE.Play("se_tab", 0.25)
			a.playDemoVoice("SD_CV_DECIDE", 0.50)
		}
	}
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
	if d.howtoPage > 0 {
		_, _, prev, next, closeR := demoHowtoRects(L)
		switch {
		case closeR.contains(x, y):
			a.closeDemoHowto()
		case prev.contains(x, y):
			a.demoHowtoStep(-1)
		case next.contains(x, y):
			a.demoHowtoStep(1)
		}
		return
	}
	if L.official {
		// 官方全屏纵向游戏窗口：左上/右上「菜单」按钮展开悬浮控制面板。
		if L.menuBtn.contains(x, y) {
			d.ctrlOpen = !d.ctrlOpen
			return
		}
		if d.ctrlOpen {
			CL := a.demoCtrlLayout(&canvas{w: L.w, h: L.h})
			for i := range CL.diffBtns {
				if CL.diffBtns[i].contains(x, y) {
					d.ctrlOpen = false
					a.demoSwitchDifficulty(chart.DIFFS[i])
					return
				}
			}
			switch {
			case CL.spdTrack.contains(x, y):
				d.speedDrag = true
				a.setDemoSpeed(demoSpeedFromX(CL, x))
			case CL.restartBtn.contains(x, y):
				d.ctrlOpen = false
				a.restartDemo()
			case CL.howtoBtn.contains(x, y):
				d.ctrlOpen = false
				a.openDemoHowto(1)
			case CL.frameStyleBtn.h() > 0 && CL.frameStyleBtn.contains(x, y):
				a.cycleDemoFrameStyle()
			case CL.autoBtn.h() > 0 && CL.autoBtn.contains(x, y):
				a.setDemoAutoPlay(!a.demo.autoPlayEnabled())
			default:
				d.ctrlOpen = false
			}
			return
		}
	}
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
	for i := range L.skinBtns {
		if L.skinBtns[i].contains(x, y) {
			a.setDemoSkin(demoSkinOrder[i])
			return
		}
	}
	for i := range L.diffBtns {
		if L.diffBtns[i].contains(x, y) {
			a.demoSwitchDifficulty(chart.DIFFS[i])
			return
		}
	}
	if d.phase == demoPaused {
		switch {
		case L.pResumeBtn.contains(x, y):
			a.toggleDemoPause()
			return
		case L.pRestartBtn.contains(x, y):
			a.restartDemo()
			return
		case L.pExitBtn.contains(x, y):
			a.exitDemo()
			return
		}
	}
	switch {
	case L.frameStyleBtn.h() > 0 && L.frameStyleBtn.contains(x, y):
		a.cycleDemoFrameStyle()
	case L.autoBtn.h() > 0 && L.autoBtn.contains(x, y):
		a.setDemoAutoPlay(!a.demo.autoPlayEnabled())
	case L.howtoBtn.contains(x, y):
		a.openDemoHowto(1)
	case L.exitBtn.contains(x, y):
		a.exitDemo()
	case L.pauseBtn.contains(x, y):
		a.toggleDemoPause()
	case L.spdTrack.contains(x, y):
		d.speedDrag = true
		a.setDemoSpeed(demoSpeedFromX(L, x))
	case L.restartBtn.contains(x, y):
		a.restartDemo()
	case d.phase == demoFinished && a.demoRFResultPanelReadyAt(d, float64(time.Now().UnixMilli())) && demoRFResultNextRect(L).contains(x, y):
		if d.isReflesia() {
			a.demoSE.PlayR6("sys_common_ok", 0.60)
			d.rfNextClicked = true
		}
		a.exitDemo()
	case d.phase == demoFinished && L.replayBtn.contains(x, y):
		a.restartDemo()
	case d.phase == demoFinished && L.backBtn.contains(x, y):
		a.exitDemo()
	default:
		// v3.46：悠久皮肤全连/EXC 演出播放中，点到按钮/进度条之外的场地任意位置 → 跳过演出直接进入场动画。
		if d.phase == demoFinished {
			nowMS := float64(time.Now().UnixMilli())
			if a.demoRFClearShowActiveAt(nowMS) {
				d.clearShowSkip = true
				d.resultStartMS = nowMS
			} else if a.demoRFResultIntroActiveAt(d, nowMS) {
				// v3.62：点击跳过 120 帧官方入场动画，直接进详细分数面板。
				d.resultIntroSkip = true
			}
		}
	}
}

// ── 演示布局 ────────────────────────────────────────────────────────────────

type demoLayout struct {
	w, h          float32
	padX          float32
	topH          float32
	areaTop       float32 // 场地可用区上沿（顶栏下方）
	areaBot       float32 // 场地可用区下沿（进度条上方）
	twoPlayer     bool
	hard          bool          // v3.25：Hard 才显示中心 TOP 轨/目标圈；Basic/Medium 只保留左右两个
	courtR        demoCourtView // 1P 红：正向场
	courtB        demoCourtView // 2P 蓝：与 1P 同一块全屏场地；双人时 flipped=true（(1−x,1−y) 旋转 180°）
	progY         float32
	hintY         float32
	pauseBtn      uiRect
	exitBtn       uiRect
	skinBtns      [2]uiRect // v3.28：顶栏皮肤切换（[0]=经典 / [1]=悠久）
	replayBtn     uiRect
	backBtn       uiRect
	diffBtns      [4]uiRect // 右侧难度切换按钮 Basic / Medium / Hard / Special（2×2）
	spdTrack      uiRect    // 右侧速度滑块（左右拖拽 1.0–3.0，步进 0.1）
	restartBtn    uiRect    // 右侧「重新开始」按钮
	howtoBtn      uiRect    // 右侧「玩法说明」按钮（打开 IPA how_1..6 官方教程）
	frameStyleBtn uiRect    // v3.54：悠久皮肤右侧「框体 1/6」切换按钮（经典皮肤为空）
	autoBtn       uiRect    // 自动演奏 开/关 开关（默认关=手动游玩）
	// v3.25：暂停面板三按钮（对应 how_6：つづける / 最初から / 終了）
	pResumeBtn  uiRect
	pRestartBtn uiRect
	pExitBtn    uiRect
	progX       float32 // 底部进度条左端
	progW       float32 // 底部进度条宽度
	progHit     uiRect  // 进度条命中区（含上下留白，可点击/拖动无级倒带）

	// v3.67：悠久纵向窗口（官方 768×1360 全屏）模式：场地/框体/结算铺满整窗，
	// 顶栏/底部进度/右侧面板隐藏，自定义控制改由左上角「菜单」悬浮层提供。
	official bool
	menuBtn  uiRect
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

// demoLayoutAt 是经典（5 代 640×1024）场地布局（测试/经典皮肤默认口径）。
func demoLayoutAt(c *canvas, twoPlayer bool) demoLayout { return demoLayoutAtMode(c, twoPlayer, false) }

// demoLayoutAtMode 按皮肤构建布局：reflesia=true 时场地改用 6 代官方 768×1360 几何。
func demoLayoutAtMode(c *canvas, twoPlayer, reflesia bool) demoLayout {
	// v3.67：悠久 + 纵向游戏窗口（宽高比接近 768×1360）→ 官方全屏模式：去掉自定义顶栏/底栏/右面板，
	// 场地与 gmframe 798×1360 按整窗等比铺满，背景/结算 bg_00 也整窗显示；自定义控制收进悬浮菜单。
	if reflesia && c != nil && c.w > 0 && c.h > c.w*1.25 {
		return demoLayoutOfficial(c, twoPlayer)
	}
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
	if reflesia {
		L.courtR = makeDemoReflesiaCourtView(chart.SideRed, 0, L.areaTop, c.w, h, false)
		L.courtB = makeDemoReflesiaCourtView(chart.SideBlue, 0, L.areaTop, c.w, h, twoPlayer)
	} else if twoPlayer {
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
	// v3.28：顶栏皮肤切换（经典 / 悠久），两段式胶囊紧邻暂停按钮左侧
	const skinSegW float32 = 48
	skinR := L.pauseBtn.L - 8
	skinL := skinR - 2*skinSegW
	L.skinBtns[0] = uiRect{L: skinL, T: btnY, R: skinL + skinSegW, B: btnY + btnH}
	L.skinBtns[1] = uiRect{L: skinL + skinSegW, T: btnY, R: skinR, B: btnY + btnH}

	// 右侧面板（贴右缘、场地垂直中点）：难度切换 3 按钮 / 速度滑块（左右拖拽）/ 重新开始
	const (
		panelW   float32 = 160
		diffLblH float32 = 16
		spdLblH  float32 = 18
		diffBH   float32 = 30
		spdBH    float32 = 22
		restartH float32 = 36
		howtoH   float32 = 32
		frameH   float32 = 32
		autoH    float32 = 32
	)
	panelL := c.w - L.padX - panelW
	panelR := c.w - L.padX
	const diffGridGap float32 = 6
	diffGridH := 2*diffBH + diffGridGap
	totalH := diffLblH + 4 + diffGridH + 16 + spdLblH + 6 + spdBH + 16 + restartH + 10 + howtoH + 8 + autoH
	if reflesia {
		totalH += 8 + frameH
	}
	y := L.midY() - totalH/2
	const dGap float32 = 6
	dw := (panelW - dGap) / 2
	for i := 0; i < 4; i++ {
		col, row := i%2, i/2
		bx := panelL + float32(col)*(dw+dGap)
		by := y + diffLblH + 4 + float32(row)*(diffBH+diffGridGap)
		L.diffBtns[i] = uiRect{L: bx, T: by, R: bx + dw, B: by + diffBH}
	}
	y += diffLblH + 4 + diffGridH + 16 + spdLblH + 6
	L.spdTrack = uiRect{L: panelL, T: y, R: panelR, B: y + spdBH}
	y += spdBH + 16
	L.restartBtn = uiRect{L: panelL, T: y, R: panelR, B: y + restartH}
	// v3.25：重新开始下方新增「玩法说明 H」（官方 how_1..6 教程弹层入口）
	L.howtoBtn = uiRect{L: panelL, T: y + restartH + 10, R: panelR, B: y + restartH + 10 + howtoH}
	// v3.54：悠久皮肤在「玩法说明」下方提供官方街机框体风格切换（gmframe_00..05）。
	ay := L.howtoBtn.B + 8
	if reflesia {
		ft := y + restartH + 10 + howtoH + 8
		L.frameStyleBtn = uiRect{L: panelL, T: ft, R: panelR, B: ft + frameH}
		ay = L.frameStyleBtn.B + 8
	}
	L.autoBtn = uiRect{L: panelL, T: ay, R: panelR, B: ay + autoH}

	// 暂停面板三按钮（居中横排，对应官方 how_6 的三项：继续 / 最初から / 終了）
	pw, ph, pgap := float32(150), float32(42), float32(16)
	ptotal := 3*pw + 2*pgap
	py := L.midY() + 18
	px0 := c.w/2 - ptotal/2
	L.pResumeBtn = uiRect{L: px0, T: py, R: px0 + pw, B: py + ph}
	L.pRestartBtn = uiRect{L: px0 + pw + pgap, T: py, R: px0 + 2*pw + pgap, B: py + ph}
	L.pExitBtn = uiRect{L: px0 + 2*(pw+pgap), T: py, R: px0 + 3*pw + 2*pgap, B: py + ph}

	// 结束卡片按钮（居中）
	cx, cy := c.w/2, L.midY()
	// 结束卡片（v3.24 加高到 320：含官方分数与 JUST/GREAT/GOOD/MISS 判定统计）
	L.replayBtn = uiRect{L: cx - 178, T: cy + 86, R: cx - 10, B: cy + 128}
	L.backBtn = uiRect{L: cx + 10, T: cy + 86, R: cx + 178, B: cy + 128}
	return L
}

// demoLayoutOfficial 是悠久皮肤在纵向游戏窗口（768×1360）下的原版全屏布局：
// 无自定义顶栏/进度条/右侧面板，场地(side 0/0/全窗) 与官方框体/结算同比例铺满整窗。
func demoLayoutOfficial(c *canvas, twoPlayer bool) demoLayout {
	var L demoLayout
	L.w, L.h = c.w, c.h
	L.padX = 26
	L.topH = 0
	L.areaTop = 0
	L.areaBot = c.h
	L.twoPlayer = twoPlayer
	L.official = true
	L.courtR = makeDemoReflesiaCourtView(chart.SideRed, 0, 0, c.w, c.h, false)
	L.courtB = makeDemoReflesiaCourtView(chart.SideBlue, 0, 0, c.w, c.h, twoPlayer)
	L.progY = -999
	L.hintY = -999
	L.progHit = uiRect{}
	pw, ph, pgap := float32(150), float32(42), float32(16)
	ptotal := 3*pw + 2*pgap
	py := L.midY() + 18
	px0 := c.w/2 - ptotal/2
	L.pResumeBtn = uiRect{L: px0, T: py, R: px0 + pw, B: py + ph}
	L.pRestartBtn = uiRect{L: px0 + pw + pgap, T: py, R: px0 + 2*pw + pgap, B: py + ph}
	L.pExitBtn = uiRect{L: px0 + 2*(pw+pgap), T: py, R: px0 + 3*pw + 2*pgap, B: py + ph}
	cx, cy := c.w/2, L.midY()
	L.replayBtn = uiRect{L: cx - 178, T: cy + 86, R: cx - 10, B: cy + 128}
	L.backBtn = uiRect{L: cx + 10, T: cy + 86, R: cx + 178, B: cy + 128}
	L.menuBtn = uiRect{L: c.w - 64, T: 84, R: c.w - 8, B: 114}
	return L
}

// demoCtrlLayout 返回官方全屏模式下悬浮控制面板的按钮坐标（复用横向布局的右侧面板几何，
// 面板中心与全屏窗口居中对齐，避免窄屏下溢出）。
func (a *App) demoCtrlLayout(c *canvas) demoLayout {
	// 用一个略矮于 1.25 比例阈值的画布拿到标准横向面板几何（含悠久皮肤「框体」按钮），
	// 再把整块面板平移：水平居中于当前窗口，垂直居中于整窗。
	tmp := &canvas{w: c.w, h: c.w * 1.2}
	CL := demoLayoutAtMode(tmp, false, true)
	dx := c.w/2 - (CL.diffBtns[0].L+CL.diffBtns[1].R)/2
	dy := (c.h - tmp.h) / 2
	if dx != 0 || dy != 0 {
		shift := func(r *uiRect) { r.L += dx; r.R += dx; r.T += dy; r.B += dy }
		for i := range CL.diffBtns {
			shift(&CL.diffBtns[i])
		}
		shift(&CL.spdTrack)
		shift(&CL.restartBtn)
		shift(&CL.howtoBtn)
		shift(&CL.frameStyleBtn)
		shift(&CL.autoBtn)
	}
	CL.w, CL.h = c.w, c.h
	return CL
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
// drawDemoChainStroke 画编辑器同款圆角连线（上排绿色/红蓝队伍色，非官方光带）。
func drawDemoChainStroke(c *canvas, ax, ay, bx, by float32, col, glow render.Color) {
	dx, dy := bx-ax, by-ay
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 1 {
		length = 1
	}
	angle := float32(math.Atan2(float64(dy), float64(dx)) * 180 / math.Pi)
	midX, midY := (ax+bx)/2, (ay+by)/2
	c.pushRotate(midX, midY, angle)
	c.r.FillRoundedRect(render.Rect{L: -length/2 - 2, T: -4, R: length/2 + 2, B: 4}, 4, 4, glow)
	c.r.FillRoundedRect(render.Rect{L: -length / 2, T: -1.8, R: length / 2, B: 1.8}, 1.8, 1.8, col)
	c.resetTransform()
}

// drawDemoChains 按 Chain 组画相邻音符之间的连线：
//   - 下排（非 TOP）：官方 gm_parts1 chainBeam(6) 红/蓝渐变光带（加法发光，无端帽）；
//   - 上排（TOP）：官方素材只有红/蓝 chainBeam，沿用编辑器预览的绿色连线；
//   - 两端位置随当前时间移动：未命中取飞行轨迹当前位置，已命中一端钉在判定点，
//     后一个音符也过线后该段消失（和编辑器里音符过判定线后的表现一致）。
func (a *App) drawDemoChains(c *canvas, L demoLayout, t float64) {
	d := a.demo
	if d == nil || c.r == nil || len(d.chains) == 0 {
		return
	}
	anchor := func(o *demoObj) (float32, float32) {
		v := L.view(o.side)
		if t <= o.hitT {
			x, y := o.head.posAt(t)
			return v.pt(x, y)
		}
		return v.pt(o.hx, o.hy)
	}
	for _, pr := range d.chains {
		oa, ob := &d.notes[pr[0]], &d.notes[pr[1]]
		if oa.side != ob.side || t > ob.hitT {
			continue
		}
		ax, ay := anchor(oa)
		bx, by := anchor(ob)
		distance := math.Hypot(float64(bx-ax), float64(by-ay))
		// v3.78：悠久 6 代链带按 RecollectBeat push_chain_link：
		//   eff_chain_{red,blue}（26×48，原生有效 46u 跨度），center=A+d·0.5·ratio，高=length·ratio，
		//   ratio=48/46；屏幕距离 <36u 抑制（不足半个球径）；alpha=两端 opacity 乘积；加法混合；
		//   TOP 链同样使用该素材（不再走 5 代绿色手绘线）。
		if d.isReflesia() {
			if distance < 1 {
				continue
			}
			v := L.view(oa.side)
			unit := v.rfUnit()
			if distance < 36*float64(unit) {
				continue
			}
			asset := "rf/eff_chain_red"
			if oa.side == chart.SideBlue {
				asset = "rf/eff_chain_blue"
			}
			if !c.r.HasImage(asset) {
				continue
			}
			ratio := 48.0 / 46.0
			dx, dy := float64(bx-ax), float64(by-ay)
			mx := float32(float64(ax) + dx*0.5*ratio)
			my := float32(float64(ay) + dy*0.5*ratio)
			w := unit * 26.0
			h := float32(distance * ratio)
			deg := float32(math.Atan2(-dx, dy) * 180 / math.Pi)
			alpha := oa.head.entryAlphaAt(t) * ob.head.entryAlphaAt(t)
			if alpha <= 0.001 {
				continue
			}
			c.r.SetAdditive(true)
			c.pushRotate(mx, my, deg)
			c.r.DrawImageOpacity(asset, rect(-w/2, -h/2, w, h), alpha)
			c.resetTransform()
			c.r.SetAdditive(false)
			continue
		}
		if distance < 1 {
			continue
		}
		if oa.top || ob.top {
			drawDemoChainStroke(c, ax, ay, bx, by,
				rgba(140, 230, 90, 0.95), rgba(120, 220, 80, 0.22))
			continue
		}
		sz := L.noteSize(oa.side, oa.size)
		blue := oa.side == chart.SideBlue
		c.r.SetAdditive(true)
		ok := a.gmDrawRibbon(c, gameskin.ChainBeam, blue, 0, ax, ay, bx, by, sz*0.24, 1, false, false)
		c.r.SetAdditive(false)
		if !ok {
			col, glow := rgba(255, 70, 110, 0.95), rgba(255, 60, 100, 0.22)
			if blue {
				col, glow = rgba(80, 175, 255, 0.95), rgba(70, 160, 255, 0.22)
			}
			drawDemoChainStroke(c, ax, ay, bx, by, col, glow)
		}
	}
}

func (a *App) drawDemo(c *canvas) {
	d := a.demo
	if d == nil {
		return
	}
	L := demoLayoutAtMode(c, d.two, d.isReflesia())
	L.hard = d.diff == string(chart.Hard) || d.diff == string(chart.Special)

	// 1. 背景：官方全屏模式（纵向 768×1360 游戏窗口）直接整窗黑底，随后由场地背景/框体/结算 bg_00 铺满；
	//    横向编辑器演示仍画 shader_3 framePass（场地外侧 chrome）。
	if !L.official {
		a.drawDemoFrame(c, L)
	} else {
		c.r.FillRect(rect(0, 0, c.w, c.h), render.Hex(0x000000))
	}

	// 1.5 v3.68：BigBang 命中「振動エフェクト」按悠久官方 swing.rs 改为仅 HUD 子元素水平晃动
	// （普通/HARD 共用 BUILTIN_X，HARD 对向血条线单独 BUILTIN_BAR_X，32 帧 60fps）。
	// 场地、侧轨、判定线、音符本体、街机框体与编辑器面板都保持固定，不再做整屏 x+y 正弦平移。
	// 具体位移在 drawDemoOfficialHud 内施加。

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
	// 2.2 场地四段侧轨线（.so buildSceneSnapshot a618c–a6388：左/右 x=0/1，
	// 上半 y 0→0.5 蓝、下半 y 0.5→1 红，generic SDF type=2 胶囊线）。
	a.drawDemoCourtRails(c, L)
	// 2.4 判定线（.so 元素 5，a63a4–a64d8）：红 y=1 / 蓝 y=0，glowStrength 按拍脉冲。
	a.drawDemoJudgmentLines(c, L)

	// 3. 官方游戏内 HUD（官方 frame.rs 顺序：背景/判定线 → HUD → 全部音符/光带/特效）
	//    控件与分数层永远在音符之下，所有音符（含长按光带）统一绘制在 HUD 之上。
	a.drawDemoOfficialHud(c, L)
	// 3.2 音符（不参与震屏：v3.68 起震屏只作用于 HUD 子元素，场景与音符始终固定）
	a.drawDemoObjects(c, L)
	// 3.5 命中特效（在音符之上、READY 与街机框体之下）
	a.drawDemoJRFx(c, L)
	a.drawDemoFx(c, L)

	// 3.6 v3.53：悠久（6 代）开局 READY 字样（"ARE YOU / READY?" 金字 + 压暗，官方 ready.rs 110 帧动画）
	// ——压在音符/特效/HUD 之上、街机框体之下（对齐官方 frame.rs：scene → ready → frame）。
	if d.isReflesia() {
		a.drawDemoRfReady6(c, L)
	}
	// 3.8 v3.52：悠久（6 代）官方街机框体 overlay（gmframe 798×1360，含顶部 ROUND/DIFFICULTY 铭牌、
	// 底部双人名牌 + VS 徽章、timer_eff 循环动画）；压在场地/音符/特效/HUD 之上，不随震屏移动。
	if d.isReflesia() {
		a.drawDemoRfFrame6(c, L)
	}

	// 4. 暂停遮罩（压在场地之上、HUD 之下，按钮保持可读）
	if d.phase == demoPaused {
		a.drawDemoPaused(c, L)
	}

	// 5. 顶栏 + 进度条（官方全屏模式隐藏，只留左上角「菜单」按钮）
	if !L.official {
		a.drawDemoHUD(c, L)
	} else {
		a.drawDemoOfficialMenu(c, L)
	}

	// 6. 演奏完成卡片
	if d.phase == demoFinished {
		a.drawDemoFinished(c, L)
	}

	// 7. 右侧操作面板（难度 / 速度 / 重新开始 / 玩法说明）；官方全屏模式改为可展开的居中悬浮菜单
	if !L.official {
		a.drawDemoPanel(c, L)
	} else if d.ctrlOpen {
		a.drawDemoOfficialCtrl(c, L)
	}

	// 8. v3.25 官方 HOW TO PLAY 教程弹层（最顶层）
	if d.howtoPage > 0 {
		a.drawDemoHowto(c, L)
	}
}

func demoSmoothstep(e0, e1, x float32) float32 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := (x - e0) / (e1 - e0)
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// demoFrameRingAlpha 是 shader_3 framePass 场地外侧 halo+line 的混合系数（classic theme=0）：
//
//	distanceToCourt = d（像素，场地外沿距离）
//	glow = 0.21·exp(−d / max(1, 10·stageScale))
//	width = max(0.7, 1.8·stageScale)
//	line = 1 − smoothstep(width−0.5, width+0.5, d)
//	alpha = glow + 0.68·line   （shader 中 mix(ink, edge, glow + 0.68·line)）
func demoFrameRingAlpha(d, stageScale float32) float32 {
	if d < 0 {
		d = 0
	}
	if stageScale <= 0 {
		stageScale = 1
	}
	den := 10 * stageScale
	if den < 1 {
		den = 1
	}
	glow := 0.21 * float32(math.Exp(-float64(d/den)))
	width := 1.8 * stageScale
	if width < 0.7 {
		width = 0.7
	}
	line := 1 - demoSmoothstep(width-0.5, width+0.5, d)
	a := glow + 0.68*line
	if a > 1 {
		a = 1
	}
	return a
}

// demoFramePixel 返回 shader_3 framePass（classic theme=0）在逻辑坐标 (lx,ly) 的最终 RGB（0..1）。
// 场地矩形内部会被 drawDemoCourt 覆盖，这里同样按 framePass 公式算（d=0），保证角落/边框连续。
func demoFramePixel(lx, ly, w, h float64, box render.Rect, stageScale float64) (float64, float64, float64) {
	if stageScale <= 0 {
		stageScale = 1
	}
	t := ly / h
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	// theme=0: top=(16,25,38), bottom=(11,17,26), edge=(136,188,235)
	ir := (16.0 + (11.0-16.0)*t) / 255
	ig := (25.0 + (17.0-25.0)*t) / 255
	ib := (38.0 + (26.0-38.0)*t) / 255
	er, eg, eb := 136.0/255, 188.0/255, 235.0/255

	period := 18.0 * stageScale
	if period < 8 {
		period = 8
	}
	f := (lx + ly) / period
	f -= math.Floor(f)
	stripe := demoSmoothstepF(0.79, 0.97, f)
	inkR := ir + 0.025*stripe*er
	inkG := ig + 0.025*stripe*eg
	inkB := ib + 0.025*stripe*eb

	// distanceToCourt：到场地矩形的欧氏距离（场地外 >0，场地内 =0）。
	var dx, dy float64
	if lx < float64(box.L) {
		dx = float64(box.L) - lx
	} else if lx > float64(box.R) {
		dx = lx - float64(box.R)
	}
	if ly < float64(box.T) {
		dy = float64(box.T) - ly
	} else if ly > float64(box.B) {
		dy = ly - float64(box.B)
	}
	d := math.Hypot(dx, dy)
	den := 10.0 * stageScale
	if den < 1 {
		den = 1
	}
	glow := 0.21 * math.Exp(-d/den)
	width := 1.8 * stageScale
	if width < 0.7 {
		width = 0.7
	}
	line := 1.0 - demoSmoothstepF(width-0.5, width+0.5, d)
	a := glow + 0.68*line
	if a > 1 {
		a = 1
	}
	if a < 0 {
		a = 0
	}
	return inkR + (er-inkR)*a, inkG + (eg-inkG)*a, inkB + (eb-inkB)*a
}

func demoSmoothstepF(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := (x - e0) / (e1 - e0)
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// drawDemoFrame 画 shader_3 framePass：场地外侧的全屏背景、对角斜纹与贴场地的 edge 光晕/描边。
// 整张背景按物理像素烘焙成一张位图并缓存，每帧只 DrawImage 一次——
// 逐帧画数百条 D2D 斜线会拖垮帧率（dt 被钳成 16ms 后谱面变慢、命中特效看起来永远不消失）。
func (a *App) drawDemoFrame(c *canvas, L demoLayout) {
	if c == nil || c.r == nil {
		return
	}
	w, h := c.w, c.h
	if w <= 0 || h <= 0 {
		return
	}
	sc := c.scale
	if sc <= 0 {
		sc = 1
	}
	W := int(math.Round(float64(w * sc)))
	H := int(math.Round(float64(h * sc)))
	if W < 1 || H < 1 {
		return
	}
	if W > 8192 {
		W = 8192
	}
	if H > 8192 {
		H = 8192
	}
	stage := float64(L.courtR.unit)
	if stage <= 0 {
		stage = 1
	}
	v := L.courtR
	box := render.Rect{L: v.boxL, T: v.boxT, R: v.boxR, B: v.boxB}
	key := fmt.Sprintf("demo/framebg/%dx%d/%d/%d/%d/%d/%d", W, H,
		int(math.Round(float64(box.L)*2)), int(math.Round(float64(box.T)*2)),
		int(math.Round(float64(box.R)*2)), int(math.Round(float64(box.B)*2)),
		int(math.Round(stage*1000)))
	if !c.r.HasImage(key) {
		pix := make([]byte, W*H*4)
		inv := 1 / sc
		for iy := 0; iy < H; iy++ {
			ly := (float64(iy) + 0.5) * float64(inv)
			row := iy * W * 4
			for ix := 0; ix < W; ix++ {
				lx := (float64(ix) + 0.5) * float64(inv)
				r, g, b := demoFramePixel(lx, ly, float64(w), float64(h), box, stage)
				o := row + ix*4
				pix[o+0] = uint8(demoClamp01(r)*255 + 0.5)
				pix[o+1] = uint8(demoClamp01(g)*255 + 0.5)
				pix[o+2] = uint8(demoClamp01(b)*255 + 0.5)
				pix[o+3] = 255
			}
		}
		c.r.PutImage(key, W, H, pix)
	}
	c.r.DrawImage(key, rect(0, 0, w, h))
}

// demoInstallClearBg 预合成 shader_3 的 clear 背景：
//
//	clearSample = gm_bg_classic_clear
//	comp.rgb = clamp(clearSample.rgb + default.rgb·(1−clearSample.a))
//
// 原始 PNG 为直通 alpha，D2D 标准混合不能直接做「加色 + 反向 alpha 遮罩」，
// 所以启动时按 720×1024 像素算一次并注册为 gm/gm_bg_classic_clear_comp；
// 运行时用 DrawImageOpacity(comp, clearMix) 与 default 交叉淡入（shader_4 clearMix）。
func demoInstallClearBg(r render.Backend) {
	if r == nil {
		return
	}
	defData, err := assets.Read("gm/gm_bg_classic_default.png")
	if err != nil {
		return
	}
	clrData, err := assets.Read("gm/gm_bg_classic_clear.png")
	if err != nil {
		return
	}
	defIm, err := png.Decode(bytes.NewReader(defData))
	if err != nil {
		return
	}
	clrIm, err := png.Decode(bytes.NewReader(clrData))
	if err != nil {
		return
	}
	db, cb := defIm.Bounds(), clrIm.Bounds()
	if db.Dx() != cb.Dx() || db.Dy() != cb.Dy() || db.Dx() <= 0 || db.Dy() <= 0 {
		return
	}
	w, h := db.Dx(), db.Dy()
	pix := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dc := color.NRGBAModel.Convert(defIm.At(db.Min.X+x, db.Min.Y+y)).(color.NRGBA)
			cc := color.NRGBAModel.Convert(clrIm.At(cb.Min.X+x, cb.Min.Y+y)).(color.NRGBA)
			ca := float64(cc.A) / 255
			rr := float64(cc.R) + float64(dc.R)*(1-ca)
			gg := float64(cc.G) + float64(dc.G)*(1-ca)
			bb := float64(cc.B) + float64(dc.B)*(1-ca)
			o := (y*w + x) * 4
			pix[o+0] = uint8(math.Min(255, rr+0.5))
			pix[o+1] = uint8(math.Min(255, gg+0.5))
			pix[o+2] = uint8(math.Min(255, bb+0.5))
			pix[o+3] = 255
		}
	}
	r.PutImage("gm/gm_bg_classic_clear_comp", w, h, pix)
}

// drawDemoCourt 画单侧场地（全部按 Viewport 的 court 坐标）：视口 box、7 条主轨、3 条 TOP 轨、
// 上排判定金线（court.y = 1−199/722）、主判定线（court.y = 1）、侧别标签。
// demoTopIdxs 返回当前难度要显示的绿色 TOP 轨/目标圈下标：
// v3.25：IPA 官方谱面与教程（how_1 只有左右两个绿圈）证实 Basic/Medium 只有左右两个（0/2），
// Hard 才包含中心（0/1/2）；旧代码在非 Hard 也恒画 3 条/3 个圈，现按难度显隐。
func demoTopIdxs(hard bool) []int {
	if hard {
		return []int{0, 1, 2}
	}
	return []int{0, 2}
}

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
	refSkin := a.demo != nil && a.demo.skin == demoSkinReflesia
	// 场地的轨位/上排落点几何：悠久（6 代）用官方 96..672 / 128·384·640 / 871，经典沿用 5 代 .so 表。
	mainX, topX, topY := demoMainX, demoTopX, demoYEndTop
	if L.courtR.reflesia {
		mainX, topX, topY = demoRFMainX, demoRFTopX, demoRFTopYCourt
	}
	c.r.PushClip(box)
	if withBg {
		// v3.28：悠久皮肤使用 6 代官方场地背景 gmbg_00.ifs（386×616）。
		// v3.55：按官方 gmbg_00 场景原版还原——3 片星空瓦片按 240 帧/片无缝向下滚动 +
		// 底层 bg_cover 黑色渐变遮罩 + 开场 100 帧淡入（animT 驱动，暂停时冻结）。
		if refSkin && c.r != nil && c.r.HasImage("rf/gmbg_00") {
			t := float64(0)
			if a.demo != nil {
				t = a.demo.animT
			}
			if a.drawDemoRFAnimatedBackground(c, box, t) {
				ew := c.bw
				ec := rgba(255, 214, 150, 0.50)
				c.r.FillRect(render.Rect{L: box.L, T: box.T, R: box.R, B: box.T + ew}, ec)
				c.r.FillRect(render.Rect{L: box.L, T: box.B - ew, R: box.R, B: box.B}, ec)
				c.r.FillRect(render.Rect{L: box.L, T: box.T + ew, R: box.L + ew, B: box.B - ew}, ec)
				c.r.FillRect(render.Rect{L: box.R - ew, T: box.T + ew, R: box.R, B: box.B - ew}, ec)
			}
		} else if c.r != nil && c.r.HasImage("gm/gm_bg_classic_default") {
			// v2.0：场地底板使用 APK official_skin / 素材 00_Share 的 gm_bg_classic_default.png
			// （shader_3：背景 720×1024 按 cover 铺满 innerRect，非 pastel 时亮度 ×0.65）。
			iw, ih := c.r.ImageSize("gm/gm_bg_classic_default")
			bw, bh := box.R-box.L, box.B-box.T
			if iw > 0 && ih > 0 && bw > 0 && bh > 0 {
				sc := math.Max(float64(bw)/float64(iw), float64(bh)/float64(ih))
				dw, dh := float32(float64(iw)*sc), float32(float64(ih)*sc)
				dst := render.Rect{
					L: box.L + (bw-dw)/2, T: box.T + (bh-dh)/2,
					R: box.L + (bw+dw)/2, B: box.T + (bh+dh)/2,
				}
				c.r.DrawImage("gm/gm_bg_classic_default", dst)
				// v3.0：clearState/clearMix —— 交叉淡入 shader_3 的 clear 合成背景。
				if a.demo != nil && a.demo.clearMix > 0 && c.r.HasImage("gm/gm_bg_classic_clear_comp") {
					c.r.DrawImageOpacity("gm/gm_bg_classic_clear_comp", dst, float32(math.Min(1, a.demo.clearMix)))
				}
				// v3.70：接入原版 gm_bg_clear_eff 白金闪光叠加层（clearMix 淡入）。
				if a.demo != nil && a.demo.clearMix > 0 && c.r.HasImage("gm/gm_bg_clear_eff") {
					c.r.SetAdditive(true)
					c.r.DrawImageOpacity("gm/gm_bg_clear_eff", dst, float32(math.Min(1, a.demo.clearMix))*0.72)
					c.r.SetAdditive(false)
				}
				c.r.FillRect(box, rgba(0, 0, 0, 0.35))
				// shader_3 内边框（classic theme=0）：edge=(136,188,235)/255，
				// line = 1 − smoothstep(0.35, 1.5, min(inset.x, inset.y))，mix(ink, edge, line×0.72)。
				// 用 1 物理像素（c.bw）内描边近似 0.35→1.5px 的过渡带。
				ew := c.bw
				ec := rgba(136, 188, 235, 0.72)
				c.r.FillRect(render.Rect{L: box.L, T: box.T, R: box.R, B: box.T + ew}, ec)
				c.r.FillRect(render.Rect{L: box.L, T: box.B - ew, R: box.R, B: box.B}, ec)
				c.r.FillRect(render.Rect{L: box.L, T: box.T + ew, R: box.L + ew, B: box.B - ew}, ec)
				c.r.FillRect(render.Rect{L: box.R - ew, T: box.T + ew, R: box.R, B: box.B - ew}, ec)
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

	// 主轨 7 条（court.x = 主轨中心 ± 半轨宽，贯穿 court.y 0→1）；v3.32 悠久官方场地（截图1）无可见竖轨。
	lw := v.runX() * float32(demoLaneW)
	if !refSkin {
		for i := 0; i < len(mainX); i++ {
			cx := v.xAt(mainX[i])
			lx := cx - lw/2
			col := rgba(255, 255, 255, 0.016)
			if i%2 == 1 {
				col = rgba(255, 255, 255, 0.034)
			}
			c.r.FillRect(render.Rect{L: lx, T: top, R: lx + lw, B: bot}, col)
			c.r.FillRect(render.Rect{L: lx + lw - c.bw, T: top, R: lx + lw, B: bot}, rgba(255, 255, 255, 0.05))
		}
	}
	// TOP 3 条（court.x = TOP 轨中心 0.11/0.5/0.89，贯穿 court.y 0 → 1−199/722）
	tA, tB := v.lineY(0), v.lineY(topY)
	ttop, tbot := tA, tB
	if ttop > tbot {
		ttop, tbot = tbot, ttop
	}
	tw := v.runX() * 0.17
	// 难度 1/2（Basic/Medium）只有左右两个绿点；难度 3/4（Hard/Special）才有三个绿点。
	topIdxs := demoTopIdxs(L.hard)
	for _, ti := range topIdxs {
		if refSkin {
			// v3.32：悠久官方 TOP 轨道无常驻竖柱；绿色光柱 top_assist_bg 只在命中特效里出现（见 drawDemoRfHitFx）。
			continue
		}
		cx := v.xAt(topX[ti])
		lx := cx - tw/2
		c.fillSnap(lx, ttop, tw, tbot-ttop, rgba(255, 196, 81, 0.045))
		c.dashedVPhysical(lx, ttop, tbot, rgba(255, 196, 81, 0.20), true)
		c.dashedVPhysical(lx+tw, ttop, tbot, rgba(255, 196, 81, 0.20), false)
	}
	// 上排判定线（金）；悠久皮肤改为官方 gmparts 目标圈（见下）。
	if !refSkin {
		ty := v.lineY(topY)
		c.r.FillRect(render.Rect{L: v.boxL + 10, T: ty - 1, R: v.boxR - 10, B: ty + 1}, rgba(255, 196, 81, 0.42))
	}

	// 上排三圆圈（.so topPocket，sceneElement=2）：固定在 court (demoTopX[i], demoYEndTop)，
	// 素材取自 APK assets/official_skin/gm_parts1.png，按 frag shader pocket() 合成（ring
	// 4,636–204,836 + 三角/横条 teamRect + 绿光晕 208,636–408,836）。
	// 朝向固定不随时间旋转（用户要求「绿球的圈不要旋转」）；只有 2P 镜像场随整块场地 180° 对调。
	if refSkin && c.r != nil && c.r.HasImage("rf/line_top_red_mark_you") {
		// v3.50：悠久官方 TOP 目标圈（rings.rs 四层：横条/ mark / 旋转 line_top_eff / 外圈描边 + 拍点律动）。
		a.drawDemoRFRings6(c, L, side, topIdxs)
	} else {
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
		if pocketDrawn && c.r != nil {
			// shader_2 topPocket 输出 vec4(rgb, 0)：GL 混合下是纯加法发光（PS 线性减淡）。
			c.r.SetAdditive(true)
		}
		for _, ti := range topIdxs {
			px, py := v.pt(topX[ti], topY)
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
		if pocketDrawn && c.r != nil {
			c.r.SetAdditive(false)
		}
	}

	// □ 主判定线已移到 drawDemoJudgmentLines（按 .so buildSceneSnapshot 元素 5 的
	// 世界坐标统一画：红 y=1 / 蓝 y=0，add 1P 也能看到顶部蓝线）。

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

// drawDemoCourtRails 画 .so buildSceneSnapshot a618c–a6388 的四段场地侧轨线（generic SDF type=2）。
// 位置：court.x=0/1 两边缘；court.y 0→0.5 蓝（primary 0x23870 / secondary 0x23300），
// 0.5→1 红（primary 0x23880 / secondary 0x239a0）；半径 = viewport.unit×0.96（rodata 0x23d20），
// glowStrength=0.18（0x3e3851ec）。shader 边缘混合 rim×0.82；细线整体以 rim 为主。
func (a *App) drawDemoCourtRails(c *canvas, L demoLayout) {
	v := L.courtR
	if c == nil || c.r == nil || !v.valid() || v.reflesia {
		// v3.49：6 代官方场地无 5 代 .so 的四段侧轨线。
		return
	}
	r := float32(0.96 * v.unit)
	if r < 0.35 {
		return
	}
	xL, xR := v.xAt(0), v.xAt(1)
	y0, ym, y1 := v.lineY(0), v.lineY(0.5), v.lineY(1)
	drawSeg := func(x, ya, yb float32, core, rim [3]float64) {
		// paint = mix(core, rim, 0.82·smoothstep)；r≈1px 细线整条落在 rim 区，取 0.75 近似。
		pr := core[0]*0.25 + rim[0]*0.75
		pg := core[1]*0.25 + rim[1]*0.75
		pb := core[2]*0.25 + rim[2]*0.75
		// halo = rim.a·glowStrength·0.28·exp(-d/max(1,0.16r))：外晕 2px 近似。
		haloA := 0.18 * 0.28
		c.r.DrawLine(x, ya, x, yb, rgba(float32(rim[0]*255), float32(rim[1]*255), float32(rim[2]*255), float32(haloA)), 2*(r+2), render.CapRound, render.DashSolid)
		c.r.DrawLine(x, ya, x, yb, rgba(float32(pr*255), float32(pg*255), float32(pb*255), 0.96), 2*r, render.CapRound, render.DashSolid)
	}
	blueCore := [3]float64{0.0784314, 0.784314, 1.0}
	blueRim := [3]float64{0.2, 0.42, 1.0}
	redCore := [3]float64{1.0, 0.184314, 0.556863}
	redRim := [3]float64{0.55, 0.35, 1.0}
	drawSeg(xL, y0, ym, blueCore, blueRim)
	drawSeg(xR, y0, ym, blueCore, blueRim)
	drawSeg(xL, ym, y1, redCore, redRim)
	drawSeg(xR, ym, y1, redCore, redRim)
}

// drawDemoJudgmentLines 画 .so 元素 5（buildSceneSnapshot a63a4–a64d8）两条判定线：
// 蓝方 court.y=0（rim=(0.0784,0.7843,1)）、红方 court.y=1（rim=(1,0.1843,0.5569)），
// core=(0.92,0.98,1)；半径 = viewport.unit×2.24（rodata 0x23fb0），glowStrength = 0.8×拍脉冲
// （a63d0 s15=d11×0.8，a63a4 d8=2.24）。片元公式见 demoJudgmentRow。
func (a *App) drawDemoJudgmentLines(c *canvas, L demoLayout) {
	v := L.courtR
	if c == nil || c.r == nil || !v.valid() {
		return
	}
	r := float32(2.24 * v.unit)
	rEff := r
	if rEff < 0.75 {
		rEff = 0.75
	}
	// vertex padding.y = max(radius×17,3)+2 → 四边半高 = r + padding.y = 18r+2。
	half := 18*rEff + 2
	glow := 0.8
	if a.demo != nil {
		glow = 0.8 * demoBeatPulseAt(a.demo.bpms, a.demo.now)
	}
	c.r.PushClip(render.Rect{L: v.boxL, T: v.boxT, R: v.boxR, B: v.boxB})
	if a.demo != nil && a.demo.isReflesia() && c.r.HasImage("rf/line_normal_red") {
		// v3.50：悠久官方判定线（background.rs draw_judge_line）：
		//   - 底带 line_normal_{red,blue}_bg(800×74) 加法混合，alpha = judge_line_glow_percent/100（0.30..1.00，拍点律动，
		//     由「下一帧」节拍包络预测）；
		//   - 前线 line_normal_{red,blue}(800×14) 普通混合 alpha = 1；
		//   - 每侧只画自己的判定线（本地 1P 红：下 1098；2P 翻转蓝：上 204）。
		d := a.demo
		unit := v.rfUnit() // v3.49：6 代官方 800×74/800×14 原生像素按 768 宽口径
		fw := unit * 800
		bgH := unit * 74
		lnH := unit * 14
		glowA := float32(demoRFGlowPercent(d.bpms, d.now))
		drawSide := func(sd chart.Side) {
			vv := L.view(sd)
			if !vv.valid() {
				return
			}
			col := "red"
			if sd == chart.SideBlue {
				col = "blue"
			}
			bgAsset, lnAsset := "rf/line_normal_"+col+"_bg", "rf/line_normal_"+col
			if !c.r.HasImage(lnAsset) {
				return
			}
			cx, jy := (vv.boxL+vv.boxR)/2, vv.lineY(1)
			deg := float32(0)
			if vv.flipped {
				deg = 180
			}
			if c.r.HasImage(bgAsset) {
				c.r.SetAdditive(true)
				c.pushRotate(cx, jy, deg)
				c.r.DrawImageOpacity(bgAsset, rect(-fw/2, -bgH/2, fw, bgH), glowA)
				c.resetTransform()
				c.r.SetAdditive(false)
			}
			c.pushRotate(cx, jy, deg)
			c.r.DrawImage(lnAsset, rect(-fw/2, -lnH/2, fw, lnH))
			c.resetTransform()
		}
		if d.two {
			drawSide(chart.SideBlue)
			drawSide(chart.SideRed)
		} else {
			if d.hasBlue {
				drawSide(chart.SideBlue)
			}
			if d.hasRed {
				drawSide(chart.SideRed)
			}
		}
		c.r.PopClip()
		return
	}
	drawLine := func(jy float32, rimR, rimG, rimB float64) {
		if jy+half < v.boxT || jy-half > v.boxB {
			return
		}
		stops := demoJudgmentStops(rimR, rimG, rimB, glow)
		c.r.FillLinearGradient(render.Rect{L: v.boxL, T: jy - half, R: v.boxR, B: jy + half},
			0, jy-half, 0, jy+half, stops...)
	}
	drawLine(v.lineY(0), 0.0784314, 0.784314, 1.0) // 蓝：court.y=0（2P 翻转后与 top 蓝线同位）
	drawLine(v.lineY(1), 1.0, 0.184314, 0.556863)  // 红：court.y=1
	c.r.PopClip()
}

// drawDemoObjects 画当前时刻的所有演示音符（slide 光带 → 长按连续光带 → 飞行音符 → 长按保持头）。
func (a *App) drawDemoObjects(c *canvas, L demoLayout) {
	d := a.demo
	t := d.now
	refSkin := d.isReflesia()
	d.syncReflectTrajs()
	c.r.PushClip(render.Rect{L: 0, T: L.areaTop - 2, R: c.w, B: L.areaBot + 2})

	// 1. slide 光带与节点光球（都在主判定线 court.y = 1 上；shader 输出 alpha=0 → 加法发光）
	if c.r != nil {
		c.r.SetAdditive(true)
	}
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
	if c.r != nil {
		c.r.SetAdditive(false)
	}

	// 1.2 slide 尾端：longCapBracket(15 variant1) 彩虹弧帽 + 15Hz 闪烁 longTailFlare(35)
	// （buildSceneSnapshot a8c18–a8d44：末段可见时在尾端点发 15；[sp+0x3c] 且 [sp+0x2c4] 亮时再发 35）。
	a.drawDemoSlideTails(c, L, t)

	// 1.5 链组连线：.so buildSceneSnapshot 不直接发 chainBeam(6)，但编辑器/官方素材都有
	// 「连锁音符相连」视觉；按 Chain 组相邻音符实时位置画连线（下排用官方 ChainBeam 光带，
	// 上排官方素材无绿色变体，沿用编辑器同款绿线）。
	a.drawDemoChains(c, L, t)

	// 2. 长按：头—尾连续光带（沿折返轨迹）+ 尾珠（未命中时也画，整条光带拖着头飞）。
	//    与其它音符同在 HUD 之上绘制，不再单独置顶层（官方 frame.rs：HUD → 全部音符）。
	for i := range d.notes {
		o := &d.notes[i]
		if o.kind == demoObjLong {
			a.drawDemoHoldBeam(c, L, i, o, t)
		}
	}
	// 2.2 v3.25 RBFF v20 Switch：黄色 ON/OFF 长条本体（swich_long_body_on/off）；v3.28 仅悠久皮肤显示
	if refSkin {
		for i := range d.notes {
			o := &d.notes[i]
			if o.kind == demoObjSwitch {
				a.drawDemoSwitchBody(c, L, o, t)
			}
		}
	}

	// 2.5 wallSpark(12)：起飞 220ms 的 NoteBorn 光球（variant0）与撞墙 130ms 的星芒（variant1）
	a.drawDemoWallFx(c, L, t)

	// v3.21：金色加分音符飞行中不再画 jrAttack/jrSparkle 拖尾（.so +0x79 只在发射后的主球上；
	// 未发射的 +0x78 只有自身 goldPuck 球体）。

	// 3. 飞行中的音符头
	for i := range d.notes {
		o := &d.notes[i]
		if t > o.hitT || t < o.head.spawnAt() {
			continue
		}
		if !d.reflectReady(i) {
			continue // 反射子音符：父音符判定前隐藏
		}
		a.drawDemoFly(c, L, o)
	}

	// 3.5 slide 命中后的滑行段：头部（slideHead 24..26）+ slideSop(27) 箭头 +
	// slideHoldRing(34) 按住环一起沿节点路径滑行（.so buildSceneSnapshot 对 kind==slide
	// 且 state!=3 持续发这三个元素，位置取 LiveNote 当前滑行点）。
	for i := range d.notes {
		o := &d.notes[i]
		if o.kind != demoObjSlide || len(o.nodes) < 2 || o.endT <= o.hitT {
			continue
		}
		if t <= o.hitT || t > o.endT {
			continue
		}
		x, ok := demoSlideXAt(o, t)
		if !ok {
			continue
		}
		v := L.view(o.side)
		sx, sy := v.pt(x, 1.0)
		sz := L.noteSize(o.side, o.size)
		if refSkin {
			// v3.31：slide 按住滑行时触点只显示官方 eff_just_* 星芒（drawDemoRFSlideTouchFx 内绘制）。
			a.drawDemoRFSlideTouchFx(c, L, o, sx, sy, d.animT)
			// v3.49：滑行头用 6 代 obj_gold 官方贴图（72px，按 768 口径），不再用 5 代 noteHead。
			rsz := v.rfUnit() * float32(demoRFNoteSizeUX)
			if !a.drawDemoRFNote(c, o, sx, sy, rsz, demoRotateDeg(v)) {
				c.r.DrawImage(o.asset, rect(sx-rsz/2, sy-rsz/2, rsz, rsz))
			}
			continue
		}
		if !a.gmDrawNoteHead(c, o, sx, sy, sz, 1, 0) {
			c.r.DrawImage(o.asset, rect(sx-sz/2, sy-sz/2, sz, sz))
		}
		a.gmDrawSlideSop(c, o, sx, sy, sz, 1)
		a.gmDrawHoldRing(c, o, sx, sy, sz, 1, true)
	}

	// 4. 长按保持中：贴在判定点上的音符头（光带由 drawDemoHoldBeam 连着）。
	//    未按到的长按按官方表现：头部钉在判定线，光带向头部回缩，回缩完后按 7 步淡出。
	for i := range d.notes {
		o := &d.notes[i]
		if o.kind != demoObjLong || o.longMs < 1 || t < o.hitT {
			continue
		}
		if _, alpha, miss := d.longMissState(i, t); miss {
			if alpha > 0 {
				a.drawDemoHoldMissed(c, L, o, alpha)
			}
			continue
		}
		if t >= o.endT {
			continue
		}
		a.drawDemoHold(c, L, o)
	}
	// 4.2 v3.25 Switch 按住中：判定点上的 ON 圆钮（swich_on）；v3.28 仅悠久皮肤显示
	if refSkin {
		for i := range d.notes {
			o := &d.notes[i]
			if o.kind != demoObjSwitch || t < o.hitT || t >= o.endT {
				continue
			}
			a.drawDemoSwitchHold(c, L, o, t)
		}
	}

	c.r.PopClip()
}

// drawDemoSlideTails 画 slide 尾端的彩虹弧帽（longCapBracket 15 variant1）与闪烁尾光
// （longTailFlare 35）。尾端位置 = 最后一个节点 (x, 1.0)；末段切线角见 demoSlideTailDeg。
func (a *App) drawDemoSlideTails(c *canvas, L demoLayout, t float64) {
	d := a.demo
	if d == nil || c.r == nil {
		return
	}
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
		lastX := o.nodes[len(o.nodes)-1].x
		sx, sy := v.pt(lastX, 1.0)
		sz := L.noteSize(o.side, o.size)
		deg := demoSlideTailDeg(L, o)
		a.gmDrawSlideTail(c, o, sx, sy, sz, fade, deg, demoFlickerOn(t))
	}
}

// drawDemoWallFx 画 wallSpark(12) 两种发射（buildSceneSnapshot a7098–a719c / a7cc4）：
//   - variant0 NoteBorn 光球：起飞后 220ms 内，在轨迹起点 (x0, yStart)，半径 grow·curve、alpha (1−frac)·0.42；
//   - variant1 撞墙星芒：每个折返撞墙点后 130ms 内，半径 0.052−0.028·frac、alpha 1−frac，
//     朝向 ±90°（物理左半场 +90、右半场 −90；2P 翻场在屏幕坐标里取镜像后的左右）。
//
// 两者 shader 都输出 vec4(rgb*coreColor.a, 0) → 加法发光。
func (a *App) drawDemoWallFx(c *canvas, L demoLayout, t float64) {
	d := a.demo
	if d == nil || c.r == nil {
		return
	}
	refSkin := d.isReflesia()
	for i := range d.notes {
		o := &d.notes[i]
		if !refSkin && (o.kind == demoObjBigBang || o.kind == demoObjSwitch) {
			continue // 经典皮肤不显示 BigBang/Switch，也不显示它们的起飞/撞墙光效
		}
		if t < o.head.spawnAt() {
			continue
		}
		v := L.view(o.side)
		// NoteBorn 光球（wallSpark variant0）：v3.51 起在入场线出现（spawnAt）时点亮。
		if age := t - o.head.spawnAt(); age <= 220 {
			grow, alpha := demoNoteBornAnim(age)
			if alpha > 0.001 {
				diam := float32(2 * grow * o.head.c * float64(v.runX()))
				x, y := o.head.posAtK(0)
				sx, sy := v.pt(x, y)
				// 固定按最大直径（grow 上限 0.85）烘焙一档，按当前直径缩放绘制。
				bornBake := float32(2 * 0.85 * o.head.c * float64(v.runX()))
				a.gmDrawNoteBornSized(c, o, sx, sy, bornBake, diam, float32(alpha))
			}
		}
		// 撞墙星芒（wallSpark variant1）
		blue := o.side == chart.SideBlue
		for _, b := range demoWallBounces(o.head) {
			age := t - b.t
			if age < 0 || age > 130 {
				continue
			}
			rad, alpha := demoWallSparkAnim(age)
			if alpha <= 0.001 {
				continue
			}
			sx, sy := v.pt(b.x, b.y)
			// .so 先对 blue 做 (1−x,1−y) 镜像再按镜像后 x<0.5 选表：左半场 +π/2、右半场 −π/2。
			physX := b.x
			if blue {
				physX = 1 - b.x
			}
			deg := float32(90)
			if physX >= 0.5 {
				deg = -90
			}
			diam := float32(2 * rad * float64(v.runX()))
			// 固定按最大半径 0.052 烘焙一档，按当前收缩半径缩放绘制。
			wallBake := float32(2 * 0.052 * float64(v.runX()))
			a.gmDrawWallSparkSized(c, blue, sx, sy, wallBake, diam, float32(alpha), deg)
		}
	}
}

// drawDemoFly 画一颗沿轨迹飞向判定线的音符头。
func (a *App) drawDemoFly(c *canvas, L demoLayout, o *demoObj) {
	d := a.demo
	refSkin := d.isReflesia()
	v := L.view(o.side)
	additive := func(on bool) {
		if c.r != nil {
			c.r.SetAdditive(on)
		}
	}
	x, y := o.head.posAt(d.now)
	sx, sy := v.pt(x, y)
	// v3.25 RBFF v20 新音符：BigBang 横条 / Switch OFF 圆钮，使用 6 代官方素材。
	// v3.28：大按钮（BigBang）与 Switch 只在悠久皮肤显示，经典皮肤直接跳过。
	if o.kind == demoObjBigBang {
		if !refSkin {
			return
		}
		// v3.78：Slide 入场等待拍按官方 head_scale(0.7+0.3·entry_alpha) 淡入放大。
		entry := o.head.entryAlphaAt(d.now)
		if !a.drawDemoBigBang(c, L, o, sx, sy, entry) {
			a.drawDemoBigBangFallback(c, L, o, sx, sy)
		}
		return
	}
	if o.kind == demoObjSwitch {
		if !refSkin {
			return
		}
		// v3.78：Switch 头同样按 entry_alpha 淡入缩放（缩放系数在 drawDemoSwitchMarker 内按 alpha 换算）；
		// 头部同押/斜向环只在飞行阶段画，命中后由 drawDemoSwitchHold 接管、不再画环。
		entry := o.head.entryAlphaAt(d.now)
		a.drawDemoSwitchHead(c, L, o, sx, sy, entry, false)
		if o.sim {
			sz := v.rfUnit() * float32(demoRFNoteSizeUX) * (0.7 + 0.3*entry)
			a.drawDemoRFDoujiRing(c, o.side, o.diag, sx, sy, sz, entry)
		}
		return
	}
	if refSkin {
		// v3.49：悠久皮肤所有音符头（含 slide 金球）使用 6 代 gmobject 官方贴图（官方原生 72px，按 768 宽口径）。
		// v3.51：入场等待拍内按官方 head_scale(0.7+0.3·entry_alpha) 缩放、opacity=entry_alpha 淡入。
		entry := o.head.entryAlphaAt(d.now)
		sz := v.rfUnit() * float32(demoRFNoteSizeUX) * (0.7 + 0.3*entry)
		ang := demoRotateDeg(v)
		if o.kind == demoObjLong {
			ang = demoLongCapDeg(L, o, o.head.kAt(d.now))
		}
		r, g, b := demoRGB(o.side, o.top || o.jreflec || o.target)
		additive(true)
		c.r.FillEllipseRadialGradient(sx, sy, sz*1.05, sz*1.05, sx, sy, sz*1.05,
			render.Stop{Pos: 0, Color: rgba(r, g, b, 0.34*entry)},
			render.Stop{Pos: 0.55, Color: rgba(r, g, b, 0.14*entry)},
			render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
		additive(false)
		if !a.drawDemoRFNoteAlpha(c, o, sx, sy, sz, ang, entry) {
			if entry < 0.999 {
				c.r.DrawImageOpacity(o.asset, rect(sx-sz/2, sy-sz/2, sz, sz), entry)
			} else {
				c.r.DrawImage(o.asset, rect(sx-sz/2, sy-sz/2, sz, sz))
			}
		}
		if o.sim {
			a.drawDemoRFSim(c, o, sx, sy, sz, entry)
		}
		return
	}
	sz := L.noteSize(o.side, o.size)
	r, g, b := demoRGB(o.side, o.top || o.jreflec || o.target)
	ang := float32(0)
	if o.kind == demoObjLong {
		ang = demoLongCapDeg(L, o, o.head.kAt(d.now))
	}

	additive(true)
	// 音符自身不带拖尾（v2.5：去掉自制 drawDemoTrail；.so buildSceneSnapshot 不发射飞行拖尾元素）。
	// 光晕（加法发光）
	c.r.FillEllipseRadialGradient(sx, sy, sz*1.05, sz*1.05, sx, sy, sz*1.05,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.34)},
		render.Stop{Pos: 0.55, Color: rgba(r, g, b, 0.14)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	additive(false)
	// v2.0：优先用官方图集按 shader_2 烘焙的音符精灵（normalPuck/topPuck/slideHead*/长按帽）。
	if !a.gmDrawNoteHead(c, o, sx, sy, sz, 1, ang) {
		c.r.DrawImage(o.asset, rect(sx-sz/2, sy-sz/2, sz, sz))
	}
	// .so buildSceneSnapshot：slideHead 飞行时同位置再发 slideSop(27) 光环（state!=3）。
	if o.kind == demoObjSlide {
		a.gmDrawSlideSop(c, o, sx, sy, sz, 1)
	}
	if o.sim {
		a.gmDrawSimBurst(c, o, sx, sy, sz, 1)
		// 同时押金环：再叠编辑器同款 parts/ring_gold（62/36 = 1.722×音符直径），
		// 与谱面预览的金色放射光环一致，避免官方 chordSunburst 在缩小后只像淡光晕。
		c.drawSimRing(sx, sy, sz*1.722)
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
	ang := demoLongCapDeg(L, o, 1)
	if d.isReflesia() {
		// v3.28：悠久皮肤长按保持头用 6 代 long_head_* 官方贴图（72u，随切线旋转）。
		// v3.31：实机长按按住点只显示 6 代官方触点星芒（eff_just_*，0x50 档透明度）+ 尾光；
		// v3.30 的 eff_loop 粒子球不是触点素材，已移除。
		rsz := v.rfUnit() * float32(demoRFNoteSizeUX) * pulse
		if c.r != nil {
			c.r.SetAdditive(true)
			c.r.FillEllipseRadialGradient(sx, jy, rsz*0.95, rsz*0.95, sx, jy, rsz*0.95,
				render.Stop{Pos: 0, Color: rgba(r, g, b, 0.46)},
				render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
			c.r.SetAdditive(false)
		}
		if !a.drawDemoRFNote(c, o, sx, jy, rsz, ang) {
			c.r.DrawImage(o.asset, rect(sx-rsz/2, jy-rsz/2, rsz, rsz))
		}
		a.drawDemoRFLongTailFlare(c, o, sx, jy, rsz, ang, d.now)
		// v3.46：长按按住期间在按住点播 gmexp_effect exp_loop（bom_eff_ring_01/02 起爆后循环 bom_loop00..29）。
		a.drawDemoRFExpLoopFx(c, v, sx, jy, o, d.now)
		a.drawDemoRFTouchSpark(c, v, sx, jy, o.side, int(o.hitT)+o.lane, demoRFTouchHoldOpacity)
		if o.sim {
			a.drawDemoRFSim(c, o, sx, jy, rsz, 1)
		}
		return
	}
	if c.r != nil {
		c.r.SetAdditive(true)
	}
	c.r.FillEllipseRadialGradient(sx, jy, hs*0.95, hs*0.95, sx, jy, hs*0.95,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.46)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	if c.r != nil {
		c.r.SetAdditive(false)
	}
	if !a.gmDrawNoteHead(c, o, sx, jy, hs, 1, ang) {
		c.r.DrawImage(o.asset, rect(sx-hs/2, jy-hs/2, hs, hs))
	}
	if o.sim {
		a.gmDrawSimBurst(c, o, sx, jy, hs, 1)
		c.drawSimRing(sx, jy, hs*1.722)
	}
	// .so buildSceneSnapshot 长按辅助 a939c（a9928–a9a4c）：按住态（state==1）先按闪烁位
	// 叠 longTailFlare(35)（a99c0，半径 = 音符半径 × 1.6129、角度同长按帽切线角），
	// 再发 holdJudgmentRing(16)（a9a4c，半径 × 1.8125，随机角 + 随机变体 0..4）。
	if d.now >= 0 && demoFlickerOn(d.now) {
		a.gmDrawLongTailFlare(c, o, sx, jy, sz, 1, ang)
	}
	a.gmDrawHoldRing(c, o, sx, jy, sz, 1, false)
}

// drawDemoHoldMissed 画未按到的长按在判定线上淡出的头部（不画 KEEP/触点星芒等按住态特效）。
func (a *App) drawDemoHoldMissed(c *canvas, L demoLayout, o *demoObj, alpha float32) {
	d := a.demo
	if d == nil || c == nil || c.r == nil || o == nil || alpha <= 0 {
		return
	}
	v := L.view(o.side)
	r, g, b := demoRGB(o.side, o.top)
	sx, jy := v.pt(o.hx, o.hy)
	ang := demoLongCapDeg(L, o, 1)
	if d.isReflesia() {
		rsz := v.rfUnit() * float32(demoRFNoteSizeUX)
		c.r.SetAdditive(true)
		c.r.FillEllipseRadialGradient(sx, jy, rsz*0.95, rsz*0.95, sx, jy, rsz*0.95,
			render.Stop{Pos: 0, Color: rgba(r, g, b, 0.46*alpha)},
			render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
		c.r.SetAdditive(false)
		if !a.drawDemoRFNoteAlpha(c, o, sx, jy, rsz, ang, alpha) && c.r.HasImage(o.asset) {
			c.r.DrawImageOpacity(o.asset, rect(sx-rsz/2, jy-rsz/2, rsz, rsz), alpha)
		}
		return
	}
	hs := L.noteSize(o.side, o.size)
	c.r.SetAdditive(true)
	c.r.FillEllipseRadialGradient(sx, jy, hs*0.95, hs*0.95, sx, jy, hs*0.95,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.46*alpha)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	c.r.SetAdditive(false)
	if alpha >= 0.999 {
		if !a.gmDrawNoteHead(c, o, sx, jy, hs, 1, ang) && c.r.HasImage(o.asset) {
			c.r.DrawImage(o.asset, rect(sx-hs/2, jy-hs/2, hs, hs))
		}
	} else if c.r.HasImage(o.asset) {
		c.r.DrawImageOpacity(o.asset, rect(sx-hs/2, jy-hs/2, hs, hs), alpha)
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
// 头部未按到时按官方表现：头钉在判定线不动，光带在 longMs 内原地回缩到 0，随后按 7 步淡出。
func (a *App) drawDemoHoldBeam(c *canvas, L demoLayout, ni int, o *demoObj, t float64) bool {
	d := a.demo
	alpha := float32(1)
	var kTail float64
	var pts []demoPt
	if d != nil {
		if scale, al, miss := d.longMissState(ni, t); miss {
			if al <= 0 || scale <= 0.0001 {
				return false // 光带已完全回缩或淡出，只剩头部淡出
			}
			alpha = al
			kTail = scale
			pts = longMissPoints(o, scale)
		}
	}
	if len(pts) == 0 {
		if t < o.head.start || t > o.endT {
			return false
		}
		kHead := o.head.kAt(t)
		if kHead > 1 {
			kHead = 1
		}
		kTail = o.head.kAt(t - o.longMs)
		if kTail < 0 {
			kTail = 0
		}
		if kHead <= kTail {
			return false
		}
		pts = demoHoldPoints(o.head, kTail, kHead)
	}
	v := L.view(o.side)
	sz := L.noteSize(o.side, o.size)
	r, g, b := demoRGB(o.side, o.top)
	n := len(pts) - 1
	// v3.28：悠久皮肤长按光带 / 尾帽改用 6 代 gmobject 官方 long_body_* / long_tail_* 贴图。
	if d != nil && d.isReflesia() && n > 0 {
		a.drawDemoRFLongBeamAlpha(c, L, o, pts, kTail, alpha)
		return true
	}
	// v2.0：优先用 shader_2 ribbon() 官方贴图（longHoldBeam：条带 + 两端 116×54 dome；
	// 长按从尾（A）到头（B），尾端帽在 A 外侧、头端帽在 B 外侧，折返多段时只在最外两端加帽）。
	// v2.1：light beam / dome 在 shader 里输出 alpha=0 → 加法混合发光。
	if c.r != nil {
		c.r.SetAdditive(true)
	}
	gmBeam := false
	if n > 0 && c.r != nil && alpha >= 0.999 {
		blue := o.side == chart.SideBlue
		bw := sz * 1.20
		beamEl := gameskin.LongHoldBeam
		if o.vert {
			// .so helper a97c0：LiveNote+0x7c!=0 用 verticalLongBeam(33)，
			// 否则 longHoldBeam(7)；TOP 长按用 variant 1（topLong 金色条带/端帽）。
			beamEl = gameskin.VerticalLongBeam
		}
		beamVar := uint32(0)
		if o.top {
			beamVar = 1
		}
		gmBeam = true
		for j := 0; j < n; j++ {
			ax, ay := v.pt(pts[j].x, pts[j].y)
			bx, by := v.pt(pts[j+1].x, pts[j+1].y)
			if !a.gmDrawRibbon(c, beamEl, blue, beamVar, ax, ay, bx, by, bw, alpha, j == 0, j == n-1) {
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
			c.r.DrawLine(ax, ay, bx, by, rgba(r, g, b, (0.05+0.09*f)*alpha), sz*1.20, render.CapRound, render.DashSolid)
			c.r.DrawLine(ax, ay, bx, by, rgba(r, g, b, (0.30+0.46*f)*alpha), sz*0.62, render.CapRound, render.DashSolid)
			c.r.DrawLine(ax, ay, bx, by, rgba(255, 255, 255, (0.20+0.42*f)*alpha), sz*0.16, render.CapRound, render.DashSolid)
		}
	}
	// 尾端帽：.so helper a9838 在尾点发 longCapBracket(15 variant 1/TOP=3) 拱环，
	// 不再画 normalPuck 尾珠（之前把尾帽误当成和头帽同位置的第二层，导致自动演奏缺长按尾巴）。
	tx, ty := pts[0].x, pts[0].y
	sx, sy := v.pt(tx, ty)
	tsz := sz * 0.74
	c.r.FillEllipseRadialGradient(sx, sy, tsz*0.88, tsz*0.88, sx, sy, tsz*0.88,
		render.Stop{Pos: 0, Color: rgba(r, g, b, 0.42*alpha)},
		render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
	if c.r != nil {
		c.r.SetAdditive(false)
	}
	tailAng := demoLongCapDeg(L, o, kTail)
	if alpha >= 0.999 {
		if !a.gmDrawLongTail(c, o, sx, sy, sz, 1, tailAng) {
			c.r.DrawImage(o.asset, rect(sx-tsz/2, sy-tsz/2, tsz, tsz))
		}
	} else if c.r != nil {
		c.r.SetAdditive(true)
		if c.r.HasImage(o.asset) {
			c.r.DrawImageOpacity(o.asset, rect(sx-tsz/2, sy-tsz/2, tsz, tsz), alpha)
		} else {
			c.r.FillEllipse(sx, sy, tsz*0.34, tsz*0.34, rgba(r, g, b, 0.85*alpha))
		}
		c.r.SetAdditive(false)
	}
	return true
}

// drawDemoFx 画命中特效：中心闪光 + 扩散圆环 + JUST 浮字。
func (a *App) drawDemoFx(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || d.phase != demoPlaying {
		return
	}
	refSkin := d.isReflesia()
	for _, f := range d.fx {
		if (f.reflesia || f.bigbang) && !refSkin {
			continue // v3.28：BigBang/Switch 及其命中特效只在悠久皮肤显示
		}
		age := d.animT - f.t0
		// v3.48：悠久皮肤 JustReflec 走官方 eff_justreflec 124 帧（≈2.067s），其余特效仍用 demoFxLife（34 帧）。
		life := demoFxLife
		if refSkin && f.jreflec {
			life = demoRFJrLife
		}
		if age < 0 || age >= life {
			continue
		}
		p := float32(age / life) // 0 → 1
		v := L.view(f.side)
		x, y := v.pt(f.x, f.y)
		base := float32(0.058) * v.runX()
		r, g, b := demoRGB(f.side, f.gold || f.jreflec)
		fade := (1 - p) * (1 - p)

		// v2.0：命中爆炸优先用 gm_red_classic / gm_blue_classic 的 12×6 帧图
		// （shader_2 explosion()：frame = clamp(int(glowStrength·24),0,23)）。
		// v2.1：explosion 输出 alpha=0 → 加法混合；回退矢量也走加法发光。
		// JustReflec 不走红/蓝 explosion，改画 gold 扩散光环 + chordSunburst 金爆（见下）。
		if c.r != nil {
			c.r.SetAdditive(true)
		}
		// v3.43：悠久皮肤 MISS 判定 → 官方 exp_damage 序列（不画普通命中爆炸/判定字）。
		// v3.51：MISS 判定字走官方 gmparts judge_miss 字幕（dy −10→0 + alpha 渐显）。
		if refSkin && f.judge == demoJudgeMiss {
			a.drawDemoRFExpDamageFx(c, L, f, age)
			if c.r != nil {
				c.r.SetAdditive(false)
			}
			if !f.small && p < float32(demoRFCaptionLife)/demoFxLifeFrames {
				a.drawDemoRfJudge(c, L, f, p, base)
			}
			continue
		}
		gmFx := false
		rfFx := false
		// v3.29：悠久（6 代）普通命中改走官方 gmexp_00 exp1_just 的 bomdef 序列（蓝白弧爆闪），
		// 不再复用 5 代 gm_red/blue_classic 爆炸；经典皮肤保持既有 5 代 explosion 不变。
		// v3.46：长按尾 KEEP 判定改播 gmexp_effect exp_keep 序列（同为 bomdef_00..29，DLL judge==3 → rec7/rec11）。
		if c.r != nil && refSkin && !f.jreflec && !f.bigbang && !f.bigNote {
			if f.keep && f.judge == demoJudgeJust {
				rfFx = a.drawDemoRFExpKeepFx(c, L, f, age, p)
			} else {
				rfFx = a.drawDemoRfHitFx(c, L, f, age, p, base)
			}
		}
		// v3.32：大音符（TOP）单击走官方 exp1_bigbang 序列（gmexp_00：ef_a 星屑 → eff_line_00 金柱 →
		// fullcombo_eff_red 金焰 → ef_b 金环爆 → ef 星芒），按 afp 原生帧尺寸逐帧播放，不再自造拉伸叠层。
		if c.r != nil && refSkin && f.bigNote {
			fo := demoBigBangHitFxAlpha(p)
			if a.drawDemoRFBigBangExpFx(c, L, f, age, fo) {
				rfFx = true
			}
		}
		// v3.34：悠久 JustReflec 命中改走 6 代官方 eff_justreflec / eff_justreflec_top 34 帧序列
		// （拱顶光弧 → 金/蓝环 → ef_jr_a/b 31 帧星爆），不再复用 5 代 chordSunburst 金爆。
		if c.r != nil && refSkin && f.jreflec {
			rfFx = a.drawDemoRFJrFx(c, L, f, age, p)
		}
		// v3.31：悠久触点星芒（CTouchEffectManager 0x1015c920：eff_just_{red,blue}_00..02，
		// 随机形状 + 触点抖动 ±18，alpha 0x50 起每帧 −3 ≈0.444s 淡出，加法混合）。
		if c.r != nil && refSkin && !f.jreflec {
			if op := demoRFTouchSparkOpacity(age); op > 0 {
				jx, jy := demoRFTouchJitter(int(f.t0*1000) + f.touchVar*131 + b2i(f.side == chart.SideBlue)*977)
				ux := v.runX() / 640.0
				a.drawDemoRFTouchSpark(c, v, x+float32(jx)*ux, y+float32(jy)*ux, f.side, f.touchVar, op)
			}
		}
		// v2.0：经典命中爆炸用 gm_red_classic / gm_blue_classic 的 12×6 帧图
		// （shader_2 explosion()：frame = clamp(int(glowStrength·24),0,23)）。
		// v2.1：explosion 输出 alpha=0 → 加法混合；回退矢量也走加法发光。
		// JustReflec 不走红/蓝 explosion，改画 gold 扩散光环 + chordSunburst 金爆（见下）。
		// v3.28：BigBang 命中不再叠普通爆炸，只保留 6 代官方 ef_jc_bigbang_* + or。
		if c.r != nil && !refSkin && !f.jreflec && !f.bigbang {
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

		if !gmFx && !rfFx && !f.bigbang {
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

		// v3.27：6 代官方 BigBang 命中特效——ef_jc_bigbang_{00..02}/_s 3 帧描边闪光循环 + ef_jc_bigbang_or 橙爆。
		if f.bigbang && refSkin {
			a.drawDemoBigBangHitFx(c, L, f, age, p)
		}

		// Just Reflec：先叠一层金色 chordSunburst 爆发环（与编辑器同押/金色光环同一素材），
		// 再向左右两侧滑出光刃（自动演奏同时演示两个可滑方向）。
		// v3.34：仅经典皮肤走 5 代 chordSunburst；悠久皮肤已改走 drawDemoRFJrFx（eff_justreflec 序列）。
		if f.jreflec && c.r != nil && !refSkin {
			ease := float32(1 - (1-p)*(1-p))
			if sk := a.gmSkin(); sk != nil {
				diam := base * (2.8 + 3.4*ease)
				// 光环最大直径 base*6.2 固定烘焙一次，缩放绘制，避免扩散动画每帧按新尺寸烘焙/上传。
				bpx := gmBakePx(c, base*6.2)
				blue := f.side == chart.SideBlue
				if sp := sk.Effect(gameskin.ChordSunburst, blue, 0, bpx); sp != nil {
					key := "fx/" + strconv.Itoa(int(gameskin.ChordSunburst)) + "/" + strconv.Itoa(b2i(blue)) + "/0/" + strconv.Itoa(bpx)
					// 用 gmDrawSpriteRot（跳过 mip）：扩散直径小于烘焙直径一半时不再为每档目标尺寸生成 mip 贴图。
					a.gmDrawSpriteRot(c, key, sp, x, y, diam, diam, fade, 0)
				}
			}
		}
		// Just Reflec 的单方向横滑金盘 + 攻击对方加速球改由 drawDemoJRFx（demo_jr.go）绘制。

		if c.r != nil {
			c.r.SetAdditive(false)
		}
		// JUST 浮字（长按尾 / slide 中间节点不弹）
		// v3.29：悠久皮肤改用 6 代官方 judge_* 判定字贴图（JUST/GREAT/GOOD），
		// 经典皮肤保持 .so 字形浮字；JUST REFLEC +10 仍用浮字。
		judgeDrawn := false
		// v3.51：悠久皮肤判定字改播官方 gmparts caption 帧动画（60fps，30 帧寿命）。
		if refSkin && !f.jreflec && (!f.small || (f.keep && f.judge == demoJudgeJust)) && p < float32(demoRFCaptionLife)/demoFxLifeFrames {
			judgeDrawn = a.drawDemoRfJudge(c, L, f, p, base)
		}
		if !judgeDrawn && !f.small && p < 0.85 {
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
			label := "JUST"
			col := render.Hex(0xffe38a)
			halfW := float32(40)
			switch f.judge {
			case demoJudgeGreat:
				label = "GREAT"
				col = render.Hex(0x9fe8ff)
				st.Size = 11.5
			case demoJudgeGood:
				label = "GOOD"
				col = render.Hex(0xd8f5c8)
				st.Size = 11.5
			}
			if f.jreflec {
				label = "JUST REFLEC +10"
				halfW = 92
				st.Size = 14
				col = render.Hex(0xffe38a)
			}
			ty := y - base*0.55 - p*26
			box := render.Rect{L: x - halfW, T: ty - 11, R: x + halfW, B: ty + 11}
			sh := st
			sh.Color = render.Color{R: 0, G: 0, B: 0, A: 0.55 * ta}
			for _, o := range [][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				c.r.Text(label, render.Rect{L: box.L + o[0], T: box.T + o[1], R: box.R + o[0], B: box.B + o[1]}, sh)
			}
			st.Color = col
			st.Color.A = ta
			c.r.Text(label, box, st)
		}
	}
}

// drawDemoPaused 画暂停遮罩（只压场地范围，顶栏与按钮保持清晰）。
func (a *App) drawDemoPaused(c *canvas, L demoLayout) {
	d := a.demo
	c.r.FillRect(rect(0, L.areaTop, c.w, L.areaBot-L.areaTop), rgba(5, 8, 14, 0.68))
	cx := c.w / 2
	cy := L.midY()
	st := c.textStyle(32, 800, render.Hex(0xeef4ff))
	st.Align = 1
	st.VAlign = 1
	c.text("PAUSE", render.Rect{L: cx - 200, T: cy - 92, R: cx + 200, B: cy - 48}, st)
	st2 := c.textStyle(13, 400, render.Hex(0x9fb0c7))
	st2.Align = 1
	st2.VAlign = 1
	c.text("已暂停 · 按 空格 继续自动演奏", render.Rect{L: cx - 220, T: cy - 46, R: cx + 220, B: cy - 18}, st2)
	// v3.25：对应官方 how_6 暂停画面的三按钮（つづける / 最初から / 終了）
	a.drawDemoHudBtn(c, L.pResumeBtn, "继续 空格", d != nil && d.hoverPResume, false)
	a.drawDemoHudBtn(c, L.pRestartBtn, "重新开始 R", d != nil && d.hoverPRestart, false)
	a.drawDemoHudBtn(c, L.pExitBtn, "退出 Esc", d != nil && d.hoverPExit, true)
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
	sub := "自动演奏 · " + d.title + " · " + d.diff
	if d.jrBonus > 0 {
		sub += " · JustReflec " + strconv.Itoa(d.jrCount) + " 次 +" + strconv.Itoa(d.jrBonus)
	}
	c.textLeft(sub, tx+tw+10, 15, 17, stSub)

	// 中：连击（v3.49：悠久皮肤连击由场内官方 HUD 绘制，顶栏不再重复显示）
	cx := c.w / 2
	if !d.isReflesia() {
		if d.combo > 0 {
			pop := float32(1)
			if dt := d.animT - d.lastHitAnim; dt >= 0 && dt < 0.16 {
				pop = 1 + 0.30*float32(1-dt/0.16)
			}
			// v3.29：悠久皮肤用 6 代官方 combo_big_as_yellow 数字 + combo_big_yellow 标签；
			// 贴图缺失时回退原文本方案。
			if d.isReflesia() && a.drawDemoRfCombo(c, cx, d.combo, pop) {
				// drawn
			} else {
				stNum := c.textStyle(22*pop, 800, render.Hex(0xffe19a))
				stNum.Align = 1
				stNum.VAlign = 1
				stNum.Tabular = true
				c.text(strconv.Itoa(d.combo), render.Rect{L: cx - 120, T: -2, R: cx + 120, B: 27}, stNum)
				stLbl := c.textStyle(8.5, 600, render.Hex(0xb3955a))
				stLbl.Align = 1
				stLbl.VAlign = 1
				c.text("COMBO", render.Rect{L: cx - 60, T: 26, R: cx + 60, B: 35}, stLbl)
			}
		} else {
			stR := c.textStyle(12, 600, render.Hex(0x5f7391))
			stR.Align = 1
			stR.VAlign = 1
			c.text("READY", render.Rect{L: cx - 80, T: 2, R: cx + 80, B: 33}, stR)
		}
	}

	// 右：皮肤切换（经典 / 悠久）+ 按钮
	a.drawDemoSkinToggle(c, L)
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
// 速度滑块（水平拖轨，左 1.0 → 右 3.0，0.1 吸附，默认 2.0，标题行右侧显示 x2.0 读数）、「重新开始」按钮。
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

	// 速度：标题行「速度」+ 读数 x2.0（默认）；下方滑轨左右拖拽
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

	// v3.25：玩法说明按钮（打开官方 HOW TO PLAY 教程页）
	a.drawDemoHudBtn(c, L.howtoBtn, "玩法说明 H", d.hoverHowto, false)
	// v3.54：悠久皮肤框体风格切换（gmframe_00..05 六种官方街机框体）
	if L.frameStyleBtn.h() > 0 {
		a.drawDemoHudBtn(c, L.frameStyleBtn, demoRFFrameStyleLabel(a.demoFrameStyle), d.hoverFrameStyle, false)
	}
	// 自动演奏开关（默认关=手动游玩；开启后 P1 恢复自动 JUST）
	if L.autoBtn.h() > 0 {
		a.drawDemoAutoBtn(c, L.autoBtn, d.hoverAuto)
	}
}

func (a *App) drawDemoOfficialMenu(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil {
		return
	}
	a.drawDemoHudBtn(c, L.menuBtn, "菜单", d.hoverMenu || d.ctrlOpen, false)
}

// drawDemoOfficialCtrl 是官方全屏（768×1360 纵向）下展开的悬浮控制面板：
// 背景压暗整窗，面板居中显示难度 / 速度 / 重新开始 / 玩法说明 / 框体风格（沿用横向右侧面板）。
func (a *App) drawDemoOfficialCtrl(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil {
		return
	}
	CL := a.demoCtrlLayout(c)
	c.r.FillRect(rect(0, 0, c.w, c.h), rgba(4, 7, 12, 0.80))
	x0 := CL.diffBtns[0].L - 14
	y0 := CL.diffBtns[0].T - 28
	x1 := CL.diffBtns[1].R + 14
	y1 := CL.frameStyleBtn.B + 14
	if CL.frameStyleBtn.h() <= 0 {
		y1 = CL.howtoBtn.B + 14
	}
	if CL.autoBtn.h() > 0 {
		y1 = CL.autoBtn.B + 14
	}
	c.roundBoxBorder(x0, y0, x1-x0, y1-y0, 16, rgba(12, 18, 30, 0.97), render.Hex(0x35507a), c.bw)
	a.drawDemoPanel(c, CL)
	st := c.textStyle(11, 500, render.Hex(0x8b9db6))
	st.Align = 1
	st.VAlign = 1
	c.text("点空白处或按 M 关闭 · 空格 暂停 · R 重开", render.Rect{L: 40, T: y1 + 14, R: c.w - 40, B: y1 + 42}, st)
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
	c.text("空格 暂停 / 继续 · R 重播 · H 玩法说明 · Esc 退出 · 进度条拖动倒带 · 右侧调速 1.0–3.0x", render.Rect{L: c.w/2 - 330, T: L.hintY - 9, R: c.w/2 + 330, B: L.hintY + 9}, stH)
}

// drawDemoFinished 画演奏完成卡片：统计 + 「再看一遍」「返回编辑器」。
func (a *App) drawDemoFinished(c *canvas, L demoLayout) {
	d := a.demo
	// v3.46：悠久皮肤全连/EXC 官方演出期间先播演出（点击跳过），播完再画完成卡片。
	if a.drawDemoRFClearShow(c, L) {
		return
	}
	// v3.62：悠久皮肤播完官方演出后进入原版 6 代结算（入场动画 + 详细分数面板）。
	if a.drawDemoRFResult6(c, L) {
		return
	}
	c.r.FillRect(rect(0, 0, c.w, c.h), rgba(4, 7, 12, 0.70))

	cardW, cardH := float32(460), float32(320)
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
		render.Rect{L: cx - 210, T: y + 96, R: cx + 210, B: y + 122}, stS)

	// v3.24：结算卡片补全官方统计——分数 + JUST/GREAT/GOOD/MISS 判定细分（2P 分别列 P1/P2）。
	hst := demoHudStatsAt(d.hits, len(d.hits), d.two, d.diff)
	stScore := c.textStyle(14, 700, render.Hex(0xffe19a))
	stScore.Align = 1
	stScore.VAlign = 1
	if d.two {
		c.text(fmt.Sprintf("P1 %d  ·  P2 %d", hst.Score[0], hst.Score[1]),
			render.Rect{L: cx - 210, T: y + 124, R: cx + 210, B: y + 146}, stScore)
	} else {
		c.text(fmt.Sprintf("得分 %d", hst.Score[0]),
			render.Rect{L: cx - 210, T: y + 124, R: cx + 210, B: y + 146}, stScore)
	}
	stJudge := c.textStyle(12, 500, render.Hex(0xbcd0e8))
	stJudge.Align = 1
	stJudge.VAlign = 1
	fmtJudge := func(k int) string {
		j := hst.Judges[k]
		return fmt.Sprintf("JUST %d · GREAT %d · GOOD %d · MISS %d", j[demoJudgeJust], j[demoJudgeGreat], j[demoJudgeGood], j[demoJudgeMiss])
	}
	if d.two {
		c.text("P1  "+fmtJudge(0), render.Rect{L: cx - 220, T: y + 148, R: cx + 220, B: y + 168}, stJudge)
		c.text("P2  "+fmtJudge(1), render.Rect{L: cx - 220, T: y + 168, R: cx + 220, B: y + 188}, stJudge)
	} else {
		c.text(fmtJudge(0), render.Rect{L: cx - 220, T: y + 148, R: cx + 220, B: y + 168}, stJudge)
	}
	stJR := c.textStyle(12.5, 700, render.Hex(0xffd77a))
	stJR.Align = 1
	stJR.VAlign = 1
	jrLine := "Just Reflec " + strconv.Itoa(d.jrCount) + " 次  ·  奖励分 +" + strconv.Itoa(d.jrBonus)
	if d.two {
		full := hst.Miss[0] == 0 && hst.Miss[1] == 0 && hst.Total[0] > 0 && hst.Total[1] > 0
		if full {
			jrLine += "  ·  FULL COMBO"
		}
	} else if hst.Miss[0] == 0 && hst.Total[0] > 0 {
		jrLine += "  ·  FULL COMBO"
	}
	c.text(jrLine, render.Rect{L: cx - 220, T: y + 198, R: cx + 220, B: y + 220}, stJR)

	a.drawDemoBigBtn(c, L.replayBtn, "再看一遍  R", d.hoverReplay, true)
	backLabel := "返回编辑器  Esc"
	if a.selectUI != nil && a.selectUI.returnToSelect {
		backLabel = "返回选曲  Esc"
	}
	a.drawDemoBigBtn(c, L.backBtn, backLabel, d.hoverBack, false)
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
