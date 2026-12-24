package ui

import (
	"math"
	"testing"

	"rbeditor/internal/assets"
	"rbeditor/internal/render"
)

// v3.55：悠久（6 代）官方星空滚动背景 gmbg_00（瓦片无缝滚动 + bg_cover 渐变 + 开场淡入）测试。

func TestDemoV355BackgroundAssets(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
	}{
		{"rf/gmbg_00.png", 386, 616},
		{"rfui/gmbg_bg_cover.png", 386, 366},
	} {
		b, err := assets.Read(tc.name)
		if err != nil || len(b) < 500 || string(b[:4]) != "\x89PNG" {
			t.Fatalf("背景素材未内嵌/非 PNG %s: %v (%d B)", tc.name, err, len(b))
		}
	}
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	if !c.r.HasImage("rf/gmbg_00") || !c.r.HasImage("rfui/gmbg_bg_cover") {
		t.Fatalf("渲染器缺背景素材")
	}
}

func TestDemoV355BackgroundScrollAndRects(t *testing.T) {
	// 官方 dump：tick 0 主瓦片顶边 133，每帧 +1228/240，240 帧循环回原位。
	if math.Abs(demoRFBgScrollY(0)-133) > 1e-6 {
		t.Fatalf("t=0 主瓦片顶边=%v want 133", demoRFBgScrollY(0))
	}
	if d := demoRFBgScrollY(1.0/60.0) - demoRFBgScrollY(0); math.Abs(d-demoRFBgTileH/demoRFBgFrames) > 1e-6 {
		t.Fatalf("每帧滚动=%v want %v", d, demoRFBgTileH/demoRFBgFrames)
	}
	if math.Abs(demoRFBgScrollY(2.0)-(133+demoRFBgTileH/2)) > 1e-6 {
		t.Fatalf("t=2s 顶边=%v want %v", demoRFBgScrollY(2.0), 133+demoRFBgTileH/2)
	}
	// 4 秒（240 帧）一个循环，回到原位
	if math.Abs(demoRFBgScrollY(4.0)-demoRFBgScrollY(0)) > 1e-6 {
		t.Fatalf("t=4s 应循环回原位: %v vs %v", demoRFBgScrollY(4.0), demoRFBgScrollY(0))
	}
	for i := 0; i < 240; i++ {
		t0 := float64(i) / 60.0
		t1 := float64(i+1) / 60.0
		if demoRFBgScrollY(t1) < demoRFBgScrollY(t0) && i != 239 {
			t.Fatalf("帧 %d→%d 滚动倒退: %v → %v", i, i+1, demoRFBgScrollY(t0), demoRFBgScrollY(t1))
		}
	}

	box := render.Rect{L: 100, T: 50, R: 100 + 768, B: 50 + 1360}
	r := demoRFBgTileRects(box, 0)
	// 两片瓦片上下相邻无缝覆盖整块场地：上片 -1095..133，下片 133..1361
	if math.Abs(float64(r[0].T-(50-1095))) > 1e-3 || math.Abs(float64(r[0].B-(50+133))) > 1e-3 {
		t.Fatalf("t=0 上片瓦片=%+v want T=%v B=%v", r[0], 50-1095, 50+133)
	}
	if math.Abs(float64(r[0].B-r[1].T)) > 1e-3 {
		t.Fatalf("两片瓦片未无缝拼接: %+v %+v", r[0], r[1])
	}
	if math.Abs(float64(r[1].B-(50+1361))) > 1e-3 {
		t.Fatalf("下片瓦片底边=%v want %v", r[1].B, 50+1361)
	}
	if r[0].L != box.L || r[0].R != box.R || r[1].L != box.L || r[1].R != box.R {
		t.Fatalf("瓦片横向应铺满场地: %+v %+v", r[0], r[1])
	}
	// 2 秒后整体下移半片（614）
	r2 := demoRFBgTileRects(box, 2.0)
	if math.Abs(float64((r2[1].T-r[1].T)-(demoRFBgTileH/2))) > 1e-2 {
		t.Fatalf("t=2s 瓦片下移=%v want %v", r2[1].T-r[1].T, demoRFBgTileH/2)
	}
	// bg_cover 固定渐变遮罩：y=777.87..1360.17
	cv := demoRFBgCoverRect(box)
	if math.Abs(float64(cv.T-(50+demoRFBgCoverY))) > 1e-2 || math.Abs(float64(cv.B-(50+demoRFBgCoverY+demoRFBgCoverH))) > 1e-2 {
		t.Fatalf("bg_cover 矩形=%+v 期望 y=%v..%v", cv, 50+demoRFBgCoverY, 50+demoRFBgCoverY+demoRFBgCoverH)
	}
	if cv.L != box.L || cv.R != box.R {
		t.Fatalf("bg_cover 应横向铺满场地: %+v", cv)
	}
	// 缩放到任意场地尺寸时比例保持一致
	small := render.Rect{L: 20, T: 10, R: 20 + 384, B: 10 + 680}
	rs := demoRFBgTileRects(small, 0)
	if math.Abs(float64(rs[1].T-small.T-133*0.5)) > 1e-3 {
		t.Fatalf("半尺寸场地主瓦片顶边偏移=%v want 66.5", rs[1].T-small.T)
	}
	cvs := demoRFBgCoverRect(small)
	if math.Abs(float64(cvs.B-small.T-1360.17*0.5)) > 1e-2 {
		t.Fatalf("半尺寸场地 bg_cover 底边=%v want %v", cvs.B-small.T, 1360.17*0.5)
	}
}

func TestDemoV355BackgroundFade(t *testing.T) {
	if got := demoRFBgFade(0); math.Abs(float64(got)-0.01) > 1e-6 {
		t.Fatalf("t=0 淡入=%v want 0.01", got)
	}
	if got := demoRFBgFade(0.5); math.Abs(float64(got)-0.31) > 1e-6 {
		t.Fatalf("t=0.5s(30 帧) 淡入=%v want 0.31", got)
	}
	if got := demoRFBgFade(1.0); math.Abs(float64(got)-0.61) > 1e-6 {
		t.Fatalf("t=1.0s(60 帧) 淡入=%v want 0.61", got)
	}
	if got := demoRFBgFade(1.65); got != 1 {
		t.Fatalf("t=1.65s(99 帧) 淡入=%v want 1", got)
	}
	if got := demoRFBgFade(30); got != 1 {
		t.Fatalf("中段淡入=%v want 1", got)
	}
	if got := demoRFBgFade(-1); got != 0.01 {
		t.Fatalf("负时间兜底=%v want 0.01", got)
	}
}

func TestDemoV355BackgroundRender(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	L := demoLayoutAtMode(c, false, true)
	box := render.Rect{L: L.courtR.boxL, T: L.courtR.boxT, R: L.courtR.boxR, B: L.courtR.boxB}
	if box.R-box.L <= 0 || box.B-box.T <= 0 {
		t.Fatalf("悠久场地 box 无效: %+v", box)
	}
	for _, tm := range []float64{0, 0.5, 1.0, 2.0, 4.0, 12.3} {
		if !a.drawDemoRFAnimatedBackground(c, box, tm) {
			t.Fatalf("t=%v 背景绘制返回 false", tm)
		}
	}
	// 走完整 Render 冒烟：悠久皮肤默认启用官方背景
	a.editorSkin = demoSkinReflesia
	a.State.Notes = demoTestNotes()
	a.Render()
	btn := a.demoButtonRect(c)
	clickAt(a, (btn.L+btn.R)/2, (btn.T+btn.B)/2)
	if a.demo == nil || !a.demo.active {
		t.Fatalf("未进入演示")
	}
	for i := 0; i < 4; i++ {
		a.demo.animT = float64(i) * 1.1
		a.Render()
	}
}
