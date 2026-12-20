package ui

import (
	"math"
	"testing"
)

func TestDemoWindowBarLayoutHard(t *testing.T) {
	g := demoWindowBarLayout(320, 1024, 1, true)
	if g.Bg.X != 200 || g.Bg.Y != 951 || g.Bg.W != 240 || g.Bg.H != 14 {
		t.Fatalf("bg = %+v", g.Bg)
	}
	if math.Abs(float64(g.BgRadius-2)) > 1e-6 || g.BgStroke != 1 {
		t.Fatalf("bg radius/stroke = %v/%v", g.BgRadius, g.BgStroke)
	}
	wantWide := float32(2 * (120.0 / 153000.0) * 67000.0)
	if math.Abs(float64(g.Wide.W-wantWide)) > 0.01 || g.Wide.Y != 958 || g.Wide.H != 12 {
		t.Fatalf("wide = %+v want w=%v", g.Wide, wantWide)
	}
	if math.Abs(float64(g.Wide.X-(320-wantWide/2))) > 0.01 || math.Abs(float64(g.WideRadius-1)) > 1e-6 {
		t.Fatalf("wide x/radius = %v/%v", g.Wide.X, g.WideRadius)
	}
	wantJust := float32(2 * (120.0 / 153000.0) * 17000.0)
	if math.Abs(float64(g.Just.W-wantJust)) > 0.01 || g.Just.Y != 958 || g.Just.H != 12 {
		t.Fatalf("just = %+v want w=%v", g.Just, wantJust)
	}
	if math.Abs(float64(g.Just.X-(320-wantJust/2))) > 0.01 {
		t.Fatalf("just x = %v", g.Just.X)
	}
	if math.Abs(float64(g.Mid.X-319.4)) > 0.01 || g.Mid.Y != 951 || math.Abs(float64(g.Mid.W-1.2)) > 0.01 || g.Mid.H != 14 {
		t.Fatalf("mid = %+v", g.Mid)
	}
	// 配色
	if g.BgFill != [4]float32{0.027, 0.082, 0.102, 0.78} ||
		g.WideFill != [4]float32{0.43, 0.19, 0.30, 0.93} ||
		g.JustFill != [4]float32{0.53, 0.41, 0.19, 0.95} {
		t.Fatalf("colors = %v / %v / %v", g.BgFill, g.WideFill, g.JustFill)
	}
}

func TestDemoWindowBarLayoutNormalScale(t *testing.T) {
	g := demoWindowBarLayout(100, 500, 0.5, false)
	if math.Abs(float64(g.Bg.X-40)) > 0.01 || math.Abs(float64(g.Bg.Y-(500-36.5))) > 0.01 ||
		math.Abs(float64(g.Bg.W-120)) > 0.01 || math.Abs(float64(g.Bg.H-7)) > 0.01 {
		t.Fatalf("scaled bg = %+v", g.Bg)
	}
	// 普通窗 102000µs：2*(60/153000)*102000 = 80；JUST 34000 → 26.6667
	if math.Abs(float64(g.Wide.W-80)) > 0.01 || math.Abs(float64(g.Just.W-26.6667)) > 0.01 {
		t.Fatalf("normal wide/just = %v/%v want 80/26.6667", g.Wide.W, g.Just.W)
	}
	// 圆角 cap：wide 半径 min(40, 0.5)=0.5；just 半径 min(13.33, 0.5)=0.5
	if math.Abs(float64(g.WideRadius-0.5)) > 1e-6 || math.Abs(float64(g.JustRadius-0.5)) > 1e-6 {
		t.Fatalf("normal radius = %v/%v", g.WideRadius, g.JustRadius)
	}
}

func TestDemoRivalLayoutAndDiffText(t *testing.T) {
	g := demoRivalLayout(100, 468, 1, 45, 27)
	if g.LabelText != "RIVAL" || g.LabelX != 124 || g.LabelY != 453 {
		t.Fatalf("label = %+v", g)
	}
	if g.LabelCharStep != 5.4 || g.LabelCellH != 10 {
		t.Fatalf("label font = %v/%v", g.LabelCharStep, g.LabelCellH)
	}
	if g.LabelColor != [4]float32{0.75, 0.87, 0.90, 0.83} {
		t.Fatalf("label color = %v", g.LabelColor)
	}
	if g.DiffText != "+18" || g.DiffX != 157 || g.DiffY != 453 {
		t.Fatalf("diff = %q at (%v,%v)", g.DiffText, g.DiffX, g.DiffY)
	}
	if g.DiffColor != [4]float32{0.93, 0.98, 1.0, 0.97} {
		t.Fatalf("diff color = %v", g.DiffColor)
	}
	cases := []struct {
		p1, p2 uint64
		want   string
	}{
		{45, 27, "+18"},
		{27, 45, "-18"},
		{30, 30, "0"},
		{0, 7, "-7"},
		{7, 0, "+7"},
	}
	for _, c := range cases {
		if got := demoRivalDiffText(c.p1, c.p2); got != c.want {
			t.Fatalf("diff(%d,%d)=%q want %q", c.p1, c.p2, got, c.want)
		}
	}
}
