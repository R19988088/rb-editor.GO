package ui

import (
	"testing"

	"rbeditor/internal/chart"
)

// v3.54：悠久演奏模式官方街机框体风格切换（gmframe_00..05）测试。

func TestDemoV354FrameStyleNormAndLabel(t *testing.T) {
	cases := []struct {
		in, norm int
		label    string
	}{
		{0, 0, "框体 1/6"},
		{5, 5, "框体 6/6"},
		{6, 0, "框体 1/6"},
		{-1, 5, "框体 6/6"},
		{13, 1, "框体 2/6"},
	}
	for _, tc := range cases {
		if got := demoRFFrameStyleNorm(tc.in); got != tc.norm {
			t.Fatalf("norm(%d)=%d want %d", tc.in, got, tc.norm)
		}
		if got := demoRFFrameStyleLabel(tc.in); got != tc.label {
			t.Fatalf("label(%d)=%q want %q", tc.in, got, tc.label)
		}
	}
	if demoRFFrameStyleCount != 6 {
		t.Fatalf("框体风格数量=%d want 6", demoRFFrameStyleCount)
	}
}

func TestDemoV354FrameStyleLayoutAndClick(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	Lr := demoLayoutAtMode(c, false, true)
	Lc := demoLayoutAtMode(c, false, false)
	if Lr.frameStyleBtn.w() <= 0 || Lr.frameStyleBtn.h() <= 0 {
		t.Fatalf("悠久皮肤框体按钮矩形无效: %+v", Lr.frameStyleBtn)
	}
	if Lr.frameStyleBtn.T < Lr.howtoBtn.B {
		t.Fatalf("框体按钮与玩法说明重叠: frame=%+v howto=%+v", Lr.frameStyleBtn, Lr.howtoBtn)
	}
	if Lr.frameStyleBtn.L != Lr.howtoBtn.L || Lr.frameStyleBtn.R != Lr.howtoBtn.R {
		t.Fatalf("框体按钮应与玩法说明同宽对齐: frame=%+v howto=%+v", Lr.frameStyleBtn, Lr.howtoBtn)
	}
	if Lr.frameStyleBtn.B > Lr.areaBot+0.5 {
		t.Fatalf("框体按钮超出场地: %+v areaBot=%v", Lr.frameStyleBtn, Lr.areaBot)
	}
	if Lc.frameStyleBtn.w() != 0 || Lc.frameStyleBtn.h() != 0 {
		t.Fatalf("经典皮肤不应出现框体按钮: %+v", Lc.frameStyleBtn)
	}
	if Lc.howtoBtn != demoLayoutAt(c, false).howtoBtn {
		t.Fatalf("经典皮肤布局不应因框体按钮发生位移")
	}

	// 点击按钮顺次切换 0→1→…→5→0
	a.editorSkin = demoSkinReflesia
	d := a.buildDemo()
	d.active = true
	d.skin = demoSkinReflesia
	d.geoReflesia = true
	d.phase = demoPlaying
	d.diff = string(chart.Hard)
	a.demo = d
	if a.demoFrameStyle != demoRFFrameStyle {
		t.Fatalf("初始框体风格=%d want %d", a.demoFrameStyle, demoRFFrameStyle)
	}
	x, y := (Lr.frameStyleBtn.L+Lr.frameStyleBtn.R)/2, (Lr.frameStyleBtn.T+Lr.frameStyleBtn.B)/2
	for i := 1; i <= demoRFFrameStyleCount; i++ {
		a.demoMouseDown(x, y)
		if want := (demoRFFrameStyle + i) % demoRFFrameStyleCount; a.demoFrameStyle != want {
			t.Fatalf("第 %d 次点击后风格=%d want %d", i, a.demoFrameStyle, want)
		}
	}
	// 悬停命中
	a.demoMouseMove(x, y)
	if !d.hoverFrameStyle {
		t.Fatalf("悬停框体按钮应置 hoverFrameStyle")
	}
	a.demoMouseLeave()
	if d.hoverFrameStyle {
		t.Fatalf("离开后应清除 hoverFrameStyle")
	}
}
