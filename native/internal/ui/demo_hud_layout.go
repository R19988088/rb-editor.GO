package ui

import (
	"strconv"

	"rbeditor/internal/gameskin"
)

// ── 官方 HUD 布局算法库（v3.13，反推自 libandroid_platform.so v1.2.0）────────────
//
// 本文件只放「纯几何/配色」函数，不直接上屏，便于单测锁定 .so 公式；
// v3.14 起由 drawDemoOfficialHud（demo_hud_official.go）直接消费这些结构。
//
// 对应函数：
//   - FUN_0016a374 主 HUD 调度：分数两行、CLEAR/LIFE GAUGE、JUST REFLEC GAUGE 坐标；
//   - FUN_0016c0e0 分数：十进制文本 + 自适应字号（CAP=94s 与 viewW*0.39 双上限）；
//   - FUN_0016e040 新样式（param_9&1==0）JUST REFLEC GAUGE：
//     160s×38s 圆角外框 + 标签 + 24s×18s 图标块 + 库存数字 / "MAX" + 100s×18s 进度条（填充最大 96s）。

// 分数颜色（FUN_0016a374 23531–23548）：flags[0x16] 在两个队伍色之间交换。
// P2（上半场）默认青蓝 (0.384,0.784,0.855)，P1（下半场）默认紫 (0.714,0.471,0.784)；alpha 恒 0.58。
var (
	demoHudScoreP2 = [4]float32{0.384, 0.784, 0.855, 0.58}
	demoHudScoreP1 = [4]float32{0.714, 0.471, 0.784, 0.58}
)

// 新样式 JR gauge 面板配色（.rodata 0x1233c0.. / 0x123860.. / 0x123780.. / 0x124150..）：
// 外框 base=(0.027,0.082,0.102,0.78)，edge RGB=(0.84,0.94,0.98)，edge alpha 随 beat 脉冲；
// 图标块/进度条底 base 同上，edge=(0.68,0.84,0.91,0.64)。
var (
	demoHudPanelBase    = [4]float32{0.027, 0.082, 0.102, 0.78}
	demoHudPanelEdgeRGB = [3]float32{0.84, 0.94, 0.98}
	demoHudSubEdge      = [4]float32{0.68, 0.84, 0.91, 0.64}
	demoHudLabelColor   = [4]float32{0.93, 0.98, 1.0, 0.97}
)

// 新样式 JR gauge 队伍色（FUN_0016e040 26131–26143 / 26371–26379）：
// secondTeam=false（param_7==0）=(0.93,0.39,0.69) 粉紫；true（param_7==1）=(0.28,0.85,0.96) 青蓝。
func demoJRTeamColor(secondTeam bool, alpha float32) [4]float32 {
	a := alpha*0.35 + 0.65
	if secondTeam {
		return [4]float32{0.28, 0.85, 0.96, a * 0.88}
	}
	return [4]float32{0.93, 0.39, 0.69, a * 0.88}
}

// demoScoreColors 返回 P2（上）与 P1（下）分数 RGBA。teamSwap 对应 flags[0x16]。
func demoScoreColors(teamSwap bool) (p2, p1 [4]float32) {
	if teamSwap {
		return demoHudScoreP1, demoHudScoreP2
	}
	return demoHudScoreP2, demoHudScoreP1
}

// demoScoreText 对应 FUN_0016c0e0 的十进制格式化：无前导零，0 显示 "0"。
func demoScoreText(score uint64) string {
	return strconv.FormatUint(score, 10)
}

// demoRectF 为浮点逻辑矩形（左上角 + 宽高）。
type demoRectF struct {
	X, Y, W, H float32
}

func demoMinF(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func demoMaxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func demoClampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// demoHudAxis 是 FUN_0016a374 对布局数组的共享坐标换算（layout=[x,y,w,h]，单位 s=layout[0xc]）。
type demoHudAxis struct {
	CenterX   float32
	CenterY   float32
	ScoreP1Y  float32 // centerY + 50s（下半场）
	ScoreP2Y  float32 // centerY − 50s（上半场）
	JRGaugeX1 float32 // min(centerX+200s, right−84s)（P1 右侧）
	JRGaugeX2 float32 // max(left+84s, centerX−200s)（P2 左侧）
}

func demoHudAxisLayout(boxL, boxR, boxT, boxB, s float32) demoHudAxis {
	var ax demoHudAxis
	if s <= 0 || boxR <= boxL || boxB <= boxT {
		return ax
	}
	cx := (boxL + boxR) * 0.5
	cy := (boxT + boxB) * 0.5
	ax.CenterX = cx
	ax.CenterY = cy
	ax.ScoreP1Y = cy + 50*s
	ax.ScoreP2Y = cy - 50*s
	ax.JRGaugeX1 = demoMinF(cx+200*s, boxR-84*s)
	ax.JRGaugeX2 = demoMaxF(cx-200*s, boxL+84*s)
	return ax
}

// demoScoreGeom 是 FUN_0016c0e0 的分数排版结果；X,Y 为 glyph 文本左上角（逻辑坐标）。
type demoScoreGeom struct {
	Text     string
	CharStep float32
	CellH    float32
	X, Y     float32
	Flip     bool // true：P2 在 2P 时的右对齐 + 字形水平翻转（原版 param_7）
}

// demoScoreLayout 复刻 FUN_0016c0e0：
//   - 先按字符步进求宽度因子 W = Σ(advance×0.8)（GlyphMeasure×0.8）；
//   - cellH = min(94s, viewW×0.39 / W)；charStep = cellH×0.8；
//   - x = centerX − 文本宽/2；y = scoreY ± 6s − cellH/2（flip=true 取 +6s，false 取 −6s）。
func demoScoreLayout(score uint64, scoreY, centerX, viewW, s float32, flip bool) demoScoreGeom {
	var g demoScoreGeom
	if s <= 0 || viewW <= 0 {
		return g
	}
	g.Text = demoScoreText(score)
	g.Flip = flip
	adv := gameskin.GlyphMeasure(g.Text)
	if adv <= 0 {
		return g
	}
	widthFactor := adv * 0.8
	cellH := (viewW * 0.39) / widthFactor
	if lim := s * 94; cellH > lim {
		cellH = lim
	}
	g.CellH = cellH
	g.CharStep = cellH * 0.8
	textW := g.CharStep * adv
	g.X = centerX - textW*0.5
	sign := float32(-1)
	if flip {
		sign = 1
	}
	g.Y = scoreY + s*6*sign - cellH*0.5
	return g
}

// demoJRGaugeGeom 是新样式 JUST REFLEC GAUGE（FUN_0016e040，param_9&1==0）的完整几何与配色。
type demoJRGaugeGeom struct {
	Frame       demoRectF
	FrameRadius float32
	FrameStroke float32
	FrameBase   [4]float32
	FrameEdge   [4]float32

	Label          string
	LabelX, LabelY float32
	LabelCharStep  float32
	LabelCellH     float32
	LabelColor     [4]float32

	Icon       demoRectF
	IconRadius float32
	IconStroke float32

	PanelBase [4]float32
	PanelEdge [4]float32

	Stock          string
	StockX, StockY float32
	StockCharStep  float32
	StockCellH     float32
	StockColor     [4]float32

	BarBg       demoRectF
	BarBgRadius float32
	BarBgStroke float32
	BarFill     demoRectF
	BarFillR    float32
	BarFillOn   bool
	BarFillCol  [4]float32
}

// demoJRGaugeLayout 复刻 FUN_0016e040 的新样式主分支。
//
// 参数：
//   - centerX,y,s,alpha：调度器传入的 gauge 中心与单位尺度、beat 脉冲 alpha；
//   - jrPercent：ScoreState::jrPercent() = jrPoints×100/50000（0..100）；
//   - stock：ScoreState::jrStock() = jrPoints/10000，0..4 显示数字，>=5 显示 "MAX"；
//   - secondTeam：原版 param_7，false=粉紫队(0.93,0.39,0.69)，true=青蓝队(0.28,0.85,0.96)；
//   - flip：原版 param_8，true 时图标块与填充条左右/上下镜像到 P2 上半场方向。
func demoJRGaugeLayout(centerX, y, s, alpha float32, jrPercent float64, stock int, secondTeam, flip bool) demoJRGaugeGeom {
	var g demoJRGaugeGeom
	if s <= 0 {
		return g
	}
	if stock < 0 {
		stock = 0
	} else if stock > 5 {
		stock = 5
	}
	f19 := alpha*0.35 + 0.65
	sign := float32(1)
	if flip {
		sign = -1
	}

	// 外框：160s×38s，圆角 19s，描边 1.4s。
	g.Frame = demoRectF{X: centerX - 80*s, Y: y - 19*s, W: 160 * s, H: 38 * s}
	g.FrameRadius = demoMinF(19*s, demoMinF(g.Frame.W, g.Frame.H)*0.5)
	g.FrameStroke = s * 1.4
	g.FrameBase = demoHudPanelBase
	g.FrameEdge = [4]float32{demoHudPanelEdgeRGB[0], demoHudPanelEdgeRGB[1], demoHudPanelEdgeRGB[2], f19 * 0.87}

	// 标签 "JUST REFLEC GAUGE"：charStep 7.1s，cellH 11s，水平居中。
	g.Label = "JUST REFLEC GAUGE"
	g.LabelCharStep = s * 7.1
	g.LabelCellH = s * 11
	labelW := gameskin.GlyphMeasure(g.Label) * g.LabelCharStep
	g.LabelX = centerX - labelW*0.5
	g.LabelY = y + s*sign*(-10) - g.LabelCellH*0.5
	g.LabelColor = demoHudLabelColor

	// 图标块 24s×18s：flip=false 在 (x−64s, y−3s)，flip=true 在 (x+40s, y−15s)。
	iconX := centerX - 64*s
	if flip {
		iconX = centerX + 40*s
	}
	iconY := y - 3*s
	if flip {
		iconY = y - 15*s
	}
	g.Icon = demoRectF{X: iconX, Y: iconY, W: 24 * s, H: 18 * s}
	g.IconRadius = demoMinF(3*s, demoMinF(g.Icon.W, g.Icon.H)*0.5)
	g.IconStroke = s
	g.PanelBase = demoHudPanelBase
	g.PanelEdge = demoHudSubEdge

	// 库存文本：0..4 单个数字（charStep 10s / cellH 16s），>=5 为 "MAX"（charStep 6.1s / cellH 11s）。
	if stock >= 5 {
		g.Stock = "MAX"
		g.StockCharStep = s * 6.1
		g.StockCellH = s * 11
	} else {
		g.Stock = strconv.Itoa(stock)
		g.StockCharStep = s * 10
		g.StockCellH = s * 16
	}
	stockW := gameskin.GlyphMeasure(g.Stock) * g.StockCharStep
	g.StockX = centerX + s*sign*(-52) - stockW*0.5
	g.StockY = y + s*sign*6 - g.StockCellH*0.5
	g.StockColor = demoHudLabelColor

	// 进度条底 100s×18s：flip=false 在 (x−36s, y−3s)，flip=true 在 (x−64s, y−15s)。
	bgX := centerX - 36*s
	if flip {
		bgX = centerX - 64*s
	}
	bgY := y - 3*s
	if flip {
		bgY = y - 15*s
	}
	g.BarBg = demoRectF{X: bgX, Y: bgY, W: 100 * s, H: 18 * s}
	g.BarBgRadius = demoMinF(3*s, demoMinF(g.BarBg.W, g.BarBg.H)*0.5)
	g.BarBgStroke = s

	// 进度填充：jrPercent/100 > 0.001 才显示，最大宽 96s；flip=false 左对齐(x−34s)，true 右对齐(x+34s 向左)。
	frac := float32(jrPercent / 100)
	if frac > 0.001 {
		fillW := frac * 96 * s
		fillX := centerX - 34*s
		fillY := y - 1*s
		if flip {
			fillX = centerX + 34*s - fillW
			fillY = y - 13*s
		}
		g.BarFillOn = true
		g.BarFill = demoRectF{X: fillX, Y: fillY, W: fillW, H: 14 * s}
		g.BarFillR = demoMinF(1.5*s, fillW*0.5)
		g.BarFillCol = demoJRTeamColor(secondTeam, alpha)
	}
	return g
}
