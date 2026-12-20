package ui

import (
	"math"
	"testing"

	"rbeditor/internal/gameskin"
)

func testNear(t *testing.T, name string, got, want, tol float32) {
	t.Helper()
	if tol == 0 {
		tol = 1e-3
	}
	if float32(math.Abs(float64(got-want))) > tol {
		t.Fatalf("%s: got %v, want %v (tol %v)", name, got, want, tol)
	}
}

func TestDemoHudAxisLayout(t *testing.T) {
	ax := demoHudAxisLayout(40, 600, 100, 700, 1.5)
	testNear(t, "CenterX", ax.CenterX, 320, 0)
	testNear(t, "CenterY", ax.CenterY, 400, 0)
	testNear(t, "ScoreP1Y", ax.ScoreP1Y, 475, 0)
	testNear(t, "ScoreP2Y", ax.ScoreP2Y, 325, 0)
	// JRX1 = min(320+300, 600−126) = 474；JRX2 = max(320−300, 40+126) = 166。
	testNear(t, "JRGaugeX1", ax.JRGaugeX1, 474, 0)
	testNear(t, "JRGaugeX2", ax.JRGaugeX2, 166, 0)
	if z := demoHudAxisLayout(10, 10, 0, 10, 1); z.CenterX != 0 {
		t.Fatalf("退化 box 应返回零值: %+v", z)
	}
}

func TestDemoScoreLayout(t *testing.T) {
	if got := demoScoreText(0); got != "0" {
		t.Fatalf("0 → %q", got)
	}
	if got := demoScoreText(123456789); got != "123456789" {
		t.Fatalf("123456789 → %q", got)
	}
	if got := demoScoreText(18446744073709551615); got != "18446744073709551615" {
		t.Fatalf("uint64 max → %q", got)
	}

	// 单数字：高度触顶 94s。
	g := demoScoreLayout(0, 560, 320, 640, 1, false)
	if g.Text != "0" || g.Flip {
		t.Fatalf("单数字 geom 异常: %+v", g)
	}
	testNear(t, "cellH cap", g.CellH, 94, 1e-4)
	testNear(t, "charStep", g.CharStep, 75.2, 1e-4)
	testNear(t, "x", g.X, 320-75.2*0.7*0.5, 1e-3)
	testNear(t, "y", g.Y, 560-6-47, 1e-3)

	// 5 位数字：宽度触顶 viewW×0.39=249.6，cellH=249.6/(5×0.7×0.8)=89.142857。
	g = demoScoreLayout(12345, 560, 320, 640, 1, false)
	testNear(t, "cellH width-bound", g.CellH, 89.142857, 1e-3)
	testNear(t, "charStep", g.CharStep, 71.314285, 1e-3)
	testNear(t, "x centered", g.X, 320-249.6*0.5, 1e-3)
	testNear(t, "y flip=false", g.Y, 560-6-g.CellH*0.5, 1e-3)

	// P2 2P 翻转：x 不变，y 改为 +6s。
	gf := demoScoreLayout(12345, 560, 320, 640, 1, true)
	if !gf.Flip {
		t.Fatal("flip 丢失")
	}
	testNear(t, "x flip", gf.X, g.X, 1e-3)
	testNear(t, "y flip=true", gf.Y, 560+6-gf.CellH*0.5, 1e-3)

	// 缩放 s=2：高度上限翻倍，宽度上限仍由 viewW 决定。
	gs := demoScoreLayout(12345, 560, 320, 640, 2, false)
	testNear(t, "s=2 still width bound", gs.CellH, 89.142857, 1e-3)
	gs1 := demoScoreLayout(0, 560, 320, 640, 2, false)
	testNear(t, "s=2 single digit height cap", gs1.CellH, 188, 1e-3)
}

func TestDemoScoreColors(t *testing.T) {
	p2, p1 := demoScoreColors(false)
	if p2 != demoHudScoreP2 || p1 != demoHudScoreP1 {
		t.Fatalf("默认队伍色异常: p2=%v p1=%v", p2, p1)
	}
	p2s, p1s := demoScoreColors(true)
	if p2s != demoHudScoreP1 || p1s != demoHudScoreP2 {
		t.Fatalf("flags[0x16] 应交换两队颜色: p2=%v p1=%v", p2s, p1s)
	}
	if p2[3] != 0.58 || p1[3] != 0.58 {
		t.Fatalf("分数 alpha 应恒为 0.58: %v %v", p2[3], p1[3])
	}
}

func TestDemoJRGaugeLayoutP1(t *testing.T) {
	g := demoJRGaugeLayout(500, 300, 2, 0.5, 50, 3, false, false)
	if g.Label != "JUST REFLEC GAUGE" || g.Stock != "3" {
		t.Fatalf("文本异常: %q %q", g.Label, g.Stock)
	}
	// 外框 160s×38s。
	testNear(t, "frame x", g.Frame.X, 340, 0)
	testNear(t, "frame y", g.Frame.Y, 262, 0)
	testNear(t, "frame w", g.Frame.W, 320, 0)
	testNear(t, "frame h", g.Frame.H, 76, 0)
	testNear(t, "frame r", g.FrameRadius, 38, 0)
	testNear(t, "frame stroke", g.FrameStroke, 2.8, 0)
	if g.FrameBase != demoHudPanelBase {
		t.Fatalf("frame base 异常: %v", g.FrameBase)
	}
	testNear(t, "frame edge a", g.FrameEdge[3], 0.825*0.87, 1e-4)

	// 标签：charStep 7.1s, cellH 11s, y=y−10s−5.5s。
	testNear(t, "label charStep", g.LabelCharStep, 14.2, 1e-4)
	testNear(t, "label cellH", g.LabelCellH, 22, 1e-4)
	testNear(t, "label y", g.LabelY, 300-20-11, 1e-4)
	wantLabelX := 500 - gameskin.GlyphMeasure("JUST REFLEC GAUGE")*14.2*0.5
	testNear(t, "label x", g.LabelX, wantLabelX, 1e-3)
	if g.LabelColor != demoHudLabelColor {
		t.Fatalf("label 颜色异常: %v", g.LabelColor)
	}

	// 图标块：x−64s, y−3s, 24s×18s。
	testNear(t, "icon x", g.Icon.X, 372, 0)
	testNear(t, "icon y", g.Icon.Y, 294, 0)
	testNear(t, "icon w", g.Icon.W, 48, 0)
	testNear(t, "icon h", g.Icon.H, 36, 0)
	testNear(t, "icon r", g.IconRadius, 6, 0)
	testNear(t, "icon stroke", g.IconStroke, 2, 0)
	if g.PanelEdge != demoHudSubEdge {
		t.Fatalf("panel edge 异常: %v", g.PanelEdge)
	}

	// 库存数字：charStep 10s, cellH 16s，中心 (x−52s, y+6s)。
	testNear(t, "stock charStep", g.StockCharStep, 20, 1e-4)
	testNear(t, "stock cellH", g.StockCellH, 32, 1e-4)
	testNear(t, "stock x", g.StockX, 500-104-gameskin.GlyphMeasure("3")*20*0.5, 1e-3)
	testNear(t, "stock y", g.StockY, 300+12-16, 1e-4)

	// 进度条底 100s×18s 与 96s 填充。
	testNear(t, "bar bg x", g.BarBg.X, 428, 0)
	testNear(t, "bar bg y", g.BarBg.Y, 294, 0)
	testNear(t, "bar bg w", g.BarBg.W, 200, 0)
	testNear(t, "bar bg h", g.BarBg.H, 36, 0)
	testNear(t, "bar bg r", g.BarBgRadius, 6, 0)
	if !g.BarFillOn {
		t.Fatal("50% 应显示填充")
	}
	testNear(t, "fill x", g.BarFill.X, 432, 0)
	testNear(t, "fill y", g.BarFill.Y, 298, 0)
	testNear(t, "fill w", g.BarFill.W, 96, 0)
	testNear(t, "fill h", g.BarFill.H, 28, 0)
	testNear(t, "fill r", g.BarFillR, 3, 1e-4)
	testNear(t, "fill r", g.BarFillCol[0], 0.93, 1e-4)
	testNear(t, "fill g", g.BarFillCol[1], 0.39, 1e-4)
	testNear(t, "fill b", g.BarFillCol[2], 0.69, 1e-4)
	testNear(t, "fill a", g.BarFillCol[3], 0.825*0.88, 1e-4)
}

func TestDemoJRGaugeLayoutP2Flip(t *testing.T) {
	g := demoJRGaugeLayout(500, 300, 2, 0.5, 100, 9, true, true)
	if g.Stock != "MAX" {
		t.Fatalf("stock>=5 应显示 MAX: %q", g.Stock)
	}
	testNear(t, "stock charStep", g.StockCharStep, 12.2, 1e-4)
	testNear(t, "stock cellH", g.StockCellH, 22, 1e-4)
	wantStockX := 500 + 104 - gameskin.GlyphMeasure("MAX")*12.2*0.5
	testNear(t, "stock x", g.StockX, wantStockX, 1e-3)
	testNear(t, "stock y", g.StockY, 300-12-11, 1e-4)

	// 翻转后图标块 (x+40s, y−15s)，进度条底 (x−64s, y−15s)。
	testNear(t, "icon x", g.Icon.X, 500+80, 0)
	testNear(t, "icon y", g.Icon.Y, 300-30, 0)
	testNear(t, "bar bg x", g.BarBg.X, 500-128, 0)
	testNear(t, "bar bg y", g.BarBg.Y, 300-30, 0)
	// 标签 y = y+10s−5.5s。
	testNear(t, "label y flip", g.LabelY, 300+20-11, 1e-4)

	// 100% 填充：宽 96s=192，右对齐到 x+34s=568 → 起点 376。
	testNear(t, "fill x flip", g.BarFill.X, 500+68-192, 0)
	testNear(t, "fill y flip", g.BarFill.Y, 300-26, 0)
	testNear(t, "fill w", g.BarFill.W, 192, 0)
	testNear(t, "fill a", g.BarFillCol[3], 0.825*0.88, 1e-4)
	testNear(t, "fill r teamB", g.BarFillCol[0], 0.28, 1e-4)
	testNear(t, "fill g teamB", g.BarFillCol[1], 0.85, 1e-4)
	testNear(t, "fill b teamB", g.BarFillCol[2], 0.96, 1e-4)

	// 负数 stock 按 0 处理，填充阈值 0.001。
	g0 := demoJRGaugeLayout(500, 300, 2, 1, 0, -4, false, false)
	if g0.Stock != "0" || g0.BarFillOn {
		t.Fatalf("负 stock/0%% 异常: %+v", g0)
	}
	if gEps := demoJRGaugeLayout(500, 300, 2, 1, 0.05, 0, false, false); gEps.BarFillOn {
		t.Fatal("<=0.001 不应显示填充")
	}
	gSmall := demoJRGaugeLayout(500, 300, 2, 1, 0.2, 0, false, false)
	if !gSmall.BarFillOn {
		t.Fatal(">0.001 应显示填充")
	}
	testNear(t, "small fill w", gSmall.BarFill.W, 0.384, 1e-4)
	testNear(t, "small fill r", gSmall.BarFillR, 0.192, 1e-4)
}
