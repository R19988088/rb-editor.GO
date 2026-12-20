package ui

import (
	"math"
	"strings"
	"testing"

	"rbeditor/internal/gameskin"
)

func TestDemoOfficialGaugeLayout(t *testing.T) {
	g := demoOfficialGaugeLayout(320, 1024, 640, 1)
	if math.Abs(float64(g.frameX-89.5)) > 0.01 || math.Abs(float64(g.frameY-874)) > 0.01 ||
		math.Abs(float64(g.frameW-461)) > 0.01 || math.Abs(float64(g.frameH-34)) > 0.01 {
		t.Fatalf("frame = (%v,%v,%v,%v), want (89.5,874,461,34)", g.frameX, g.frameY, g.frameW, g.frameH)
	}
	if g.radius != 17 || g.stroke != 1.4 {
		t.Fatalf("radius/stroke = %v/%v, want 17/1.4", g.radius, g.stroke)
	}
	if math.Abs(float64(g.labelY-(1024-146))) > 0.01 {
		t.Fatalf("labelY = %v, want 878", g.labelY)
	}
	labW := gameskin.GlyphMeasure("CLEAR GAUGE") * 8
	if math.Abs(float64(g.labelX-(320+(64-230.5)-labW/2))) > 0.01 {
		t.Fatalf("labelX = %v", g.labelX)
	}
	if math.Abs(float64(g.trackX-104.5)) > 0.01 || math.Abs(float64(g.trackY-886)) > 0.01 ||
		math.Abs(float64(g.trackW-357)) > 0.01 || math.Abs(float64(g.trackH-16)) > 0.01 {
		t.Fatalf("track = (%v,%v,%v,%v), want (104.5,886,357,16)", g.trackX, g.trackY, g.trackW, g.trackH)
	}
	// 70% 刻度：center + s*((15−halfW/s) + (2·halfW/s−104)·0.7 − 0.8)
	wantMark := float32(320 + (15 - 230.5) + 357*0.7 - 0.8)
	if math.Abs(float64(g.markX-wantMark)) > 0.01 || math.Abs(float64(g.markY-888)) > 0.01 {
		t.Fatalf("mark = (%v,%v), want (%v,888)", g.markX, g.markY, wantMark)
	}
	if g.markW != 1.6 || g.markH != 14 || math.Abs(float64(g.markRadius-0.8)) > 0.01 {
		t.Fatalf("mark size = (%v,%v,r=%v)", g.markW, g.markH, g.markRadius)
	}
	pctW := gameskin.GlyphMeasure("100.0%") * 10.3
	if math.Abs(float64(g.pctX-(320+230.5-47.5-pctW/2))) > 0.01 || math.Abs(float64(g.pctY-882.5)) > 0.01 {
		t.Fatalf("pct pos = (%v,%v)", g.pctX, g.pctY)
	}
	// 窄屏时 halfW 取 viewportW*0.86/2
	g2 := demoOfficialGaugeLayout(200, 600, 400, 1)
	if math.Abs(float64(g2.frameW-344)) > 0.01 {
		t.Fatalf("narrow frameW = %v, want 344", g2.frameW)
	}
}

// TestDemoGaugeAboveJudgmentLine v3.9：CLEAR GAUGE 应放在红色主判定线上方「两个音符直径」处，
// 且上下激光留白带已裁掉（判定线贴场地上下边缘）。
func TestDemoGaugeAboveJudgmentLine(t *testing.T) {
	c := &canvas{w: 1426.3, h: 868, bw: 1}
	for _, two := range []bool{false, true} {
		L := demoLayoutAt(c, two)
		v := L.courtR
		g := demoOfficialGaugeGeomFor(L)
		if g.frameW <= 0 || g.frameH <= 0 {
			t.Fatalf("two=%v gauge 几何为空", two)
		}
		judgeY := v.lineY(1)
		laser := float32(demoLaserDemo) * float32(v.unit)
		if math.Abs(float64((v.boxB-judgeY)-laser)) > 0.05 {
			t.Fatalf("two=%v 红判定线应距 box 底边 %vu: judge=%v boxB=%v laser=%v", two, demoLaserDemo, judgeY, v.boxB, laser)
		}
		if laser <= 0 {
			t.Fatalf("two=%v 上下留白不应为 0（不是砍掉上下，而是缩窄比例）", two)
		}
		noteDia := L.noteSize(v.side, 36)
		centerGap := judgeY - (g.frameY + g.frameH/2)
		if math.Abs(float64(centerGap-2*noteDia)) > 0.05 {
			t.Fatalf("two=%v 进度条中心距判定线=%v want 2×音符直径=%v (frame=(%v,%v,%v,%v) judge=%v)",
				two, centerGap, 2*noteDia, g.frameX, g.frameY, g.frameW, g.frameH, judgeY)
		}
		if gap := judgeY - (g.frameY + g.frameH); gap <= 0 || gap >= 2*noteDia {
			t.Fatalf("two=%v 进度条底边应在判定线上方: gap=%v", two, gap)
		}
		if g.frameY < v.boxT || g.frameY+g.frameH > judgeY {
			t.Fatalf("two=%v 进度条应整体位于判定线上方场地内: frameY=%v frameB=%v boxT=%v judgeY=%v",
				two, g.frameY, g.frameY+g.frameH, v.boxT, judgeY)
		}
	}
}

// TestDemoGaugeUpperMirror v3.14：2P 顶部 P2 CLEAR GAUGE 应与底部 P1 关于场地中心 180° 对称，
// 外框中心位于蓝判定线下方 2×音符直径（蓝判定线距 box 顶 72u，gauge 往中心方向让开）。
func TestDemoGaugeUpperMirror(t *testing.T) {
	c := &canvas{w: 640, h: 1024, bw: 1}
	L := demoLayoutAt(c, true)
	v := L.courtB
	if !v.valid() || !v.flipped {
		t.Fatalf("courtB 应为翻转视口")
	}
	g := demoOfficialGaugeGeomForSide(L, true)
	if g.frameW <= 0 || g.frameH <= 0 {
		t.Fatalf("顶部 gauge 几何为空")
	}
	judgeY := v.lineY(1)
	noteDia := L.noteSize(v.side, 36)
	centerGap := (g.frameY + g.frameH/2) - judgeY
	if math.Abs(float64(centerGap-2*noteDia)) > 0.05 {
		t.Fatalf("顶部进度条中心距蓝判定线=%v want 2×音符直径=%v (frame=(%v,%v,%v,%v) judge=%v)",
			centerGap, 2*noteDia, g.frameX, g.frameY, g.frameW, g.frameH, judgeY)
	}
	if g.frameY < judgeY || g.frameY+g.frameH > v.boxB {
		t.Fatalf("顶部进度条应整体位于蓝判定线下方场地内: frameY=%v frameB=%v judgeY=%v boxB=%v",
			g.frameY, g.frameY+g.frameH, judgeY, v.boxB)
	}
	// 与底部 P1 gauge 中心关于 box 竖直中点对称。
	gb := demoOfficialGaugeGeomForSide(L, false)
	cy := (v.boxT + v.boxB) * 0.5
	topC := g.frameY + g.frameH/2
	botC := gb.frameY + gb.frameH/2
	if math.Abs(float64((topC+botC)*0.5-cy)) > 0.05 {
		t.Fatalf("上下 gauge 中心不关于场地中心对称: top=%v bot=%v cy=%v", topC, botC, cy)
	}
}

func TestDemoGaugePercent(t *testing.T) {
	if p := demoGaugePercent(0, 0); p != 0 {
		t.Fatalf("0/0 = %v", p)
	}
	if p := demoGaugePercent(1, 2); math.Abs(p-50) > 1e-9 {
		t.Fatalf("1/2 = %v", p)
	}
	if p := demoGaugePercent(10, 4); p != 100 {
		t.Fatalf("clamp = %v", p)
	}
	if s := demoGaugePercentText(50); s != "50.0%" {
		t.Fatalf("text = %q", s)
	}
	if s := demoGaugePercentText(99.99); s != "99.9%" {
		t.Fatalf("floor text = %q", s)
	}
	if s := demoGaugePercentText(100); s != "100.0%" {
		t.Fatalf("100 text = %q", s)
	}
}

func TestBakeDemoGaugeTrack(t *testing.T) {
	pix := bakeDemoGaugeTrack(357, 16, 0.5, 1)
	if len(pix) != 357*16*4 {
		t.Fatalf("len = %d", len(pix))
	}
	alphaAt := func(x, y int) byte { return pix[(y*357+x)*4+3] }
	if alphaAt(0, 0) != 0 {
		t.Fatalf("top-left corner should be transparent, got %d", alphaAt(0, 0))
	}
	if alphaAt(5, 15) == 0 {
		t.Fatalf("bottom-left filled pixel should be visible")
	}
	if alphaAt(300, 10) != 0 {
		t.Fatalf("right half beyond 50%% fill interior should be empty, got %d", alphaAt(300, 10))
	}
	// 填充像素颜色应偏向 paint 青蓝（低 R / 高 G / 高 B）
	i := (15*357 + 5) * 4
	if !(pix[i] < pix[i+2] && pix[i+1] > pix[i]) {
		t.Fatalf("fill color should be cyan-ish, got rgb=(%d,%d,%d)", pix[i], pix[i+1], pix[i+2])
	}
	// 0% 时左侧底部也仅剩 rim（边界像素），内部为空
	zero := bakeDemoGaugeTrack(357, 16, 0, 1)
	if zero[(10*357+5)*4+3] != 0 {
		t.Fatalf("0%% fill interior should be empty")
	}
	// 100% 时右侧底部被填充
	full := bakeDemoGaugeTrack(357, 16, 1, 1)
	if full[(15*357+300)*4+3] == 0 {
		t.Fatalf("100%% fill right side should be filled")
	}
}

func TestDemoGaugePercentTextHasBlankDotQuirk(t *testing.T) {
	// 原版 fallback 字形中 '.' 为空：烘焙 "50.0%" 不应包含第 37 格('.')的任何像素。
	if gameskin.GlyphIndex('.') != 36 {
		t.Fatalf("dot index = %d", gameskin.GlyphIndex('.'))
	}
	if !strings.Contains(demoGaugePercentText(50), ".") {
		t.Fatalf("percent text keeps decimal point for blank-dot rendering")
	}
}
