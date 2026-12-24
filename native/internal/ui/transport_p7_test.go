package ui

import (
	"math"
	"os"
	"testing"
	"time"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

func TestP7TransportClicks(t *testing.T) {
	// 复用 fix_p5_test 的真实窗口 + 渲染器（不启动消息循环）
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	tg := a.transportGeom(c, g)
	if tg.seekX+tg.seekW > tg.rateX+0.5 || tg.rateIncX+tg.rateBtnW > g.stageX+g.stageW+0.5 {
		t.Fatalf("transport layout overlap/overflow: seekR=%v rateX=%v rateR=%v stageR=%v", tg.seekX+tg.seekW, tg.rateX, tg.rateIncX+tg.rateBtnW, g.stageX+g.stageW)
	}

	// 倍速步进控件 − [数值] ＋：步进 0.1，范围 0.1~1.0
	if a.State.Rate != 1 {
		t.Fatalf("default rate=%v want 1", a.State.Rate)
	}
	decX, decY := tg.rateDecX+tg.rateBtnW/2, tg.rateY+tg.rateBtnH/2
	incX, incY := tg.rateIncX+tg.rateBtnW/2, tg.rateY+tg.rateBtnH/2
	clickAt(a, incX, incY) // 顶格不可再升
	if a.State.Rate != 1 {
		t.Fatalf("rate after + at max=%v want 1", a.State.Rate)
	}
	clickAt(a, decX, decY)
	if math.Abs(a.State.Rate-0.9) > 1e-9 {
		t.Fatalf("rate after - click=%v want 0.9", a.State.Rate)
	}
	clickAt(a, incX, incY)
	if math.Abs(a.State.Rate-1) > 1e-9 {
		t.Fatalf("rate after + click=%v want 1", a.State.Rate)
	}
	for i := 0; i < 20; i++ {
		clickAt(a, decX, decY)
	}
	if math.Abs(a.State.Rate-0.1) > 1e-9 {
		t.Fatalf("rate floored at=%v want 0.1", a.State.Rate)
	}
	clickAt(a, incX, incY)
	if math.Abs(a.State.Rate-0.2) > 1e-9 {
		t.Fatalf("rate after + from min=%v want 0.2", a.State.Rate)
	}
	if got := fmtRate(0.3); got != "0.3" {
		t.Fatalf("fmtRate(0.3)=%q want 0.3", got)
	}
	clickAt(a, tg.rateValX+tg.rateValW/2, tg.rateY+tg.rateBtnH/2) // 数值框只读，不改变速度
	if math.Abs(a.State.Rate-0.2) > 1e-9 {
		t.Fatalf("readonly value box changed rate to %v", a.State.Rate)
	}
	a.setRateTenths(10)

	// 进度条点击中点 → 5000ms；拖动到 3/4 → 7500ms
	a.State.Duration = 10000
	midX := tg.seekX + 8 + (tg.seekW-16)*0.5
	a.MouseDown(midX, tg.seekY+8, 0, 0)
	if math.Abs(a.State.Now-5000) > 1 {
		t.Fatalf("seek midpoint got %v want 5000", a.State.Now)
	}
	q3X := tg.seekX + 8 + (tg.seekW-16)*0.75
	a.MouseMove(q3X, tg.seekY+8)
	if math.Abs(a.State.Now-7500) > 1 {
		t.Fatalf("seek drag got %v want 7500", a.State.Now)
	}
	a.MouseUp(q3X, tg.seekY+8, 0, 0)
	if a.seeking {
		t.Fatalf("seeking should end on mouseup")
	}

	// 偏移补偿输入框（右侧栏）：点击聚焦 → 全选输入“123”→ Enter 提交
	// （右侧栏新增「谱面 BPM」卡片后内容变高，先滚到底部让偏移补偿输入框露出来）
	a.Render()
	c = newCanvas(a, a.r)
	a.rpWheel(-1200, c.w-10, menuBarH+200)
	pane := a.rpLayout(c)
	off := pane.boxes[rpOffsetIdx]
	// 点标签触发聚焦并全选（与 HTML label 行为一致）
	ox, oy := off.L+10, pane.labelYs[rpOffsetIdx]+4
	if a.State.Delay != 70 {
		t.Fatalf("default offset=%v want 70", a.State.Delay)
	}
	a.MouseDown(ox, oy, 0, 0)
	if a.rpFocus != rpOffsetIdx {
		t.Fatalf("offset input should focus, got %d", a.rpFocus)
	}
	a.Char('1')
	a.Char('2')
	a.Char('3')
	a.KeyDown(vkReturn, 0)
	if a.rpFocus != -1 || a.State.Delay != 123 {
		t.Fatalf("offset commit focus=%v delay=%v", a.rpFocus, a.State.Delay)
	}
	// 再次编辑输入负数后 Esc 取消，保留 123
	a.MouseDown(ox, oy, 0, 0)
	a.Char('-')
	a.Char('5')
	a.Char('0')
	a.KeyDown(0x1B, 0)
	if a.State.Delay != 123 {
		t.Fatalf("offset after esc=%v want 123", a.State.Delay)
	}
	// 不限制范围：输入 99999 原样生效 + 点击外部提交
	a.MouseDown(ox, oy, 0, 0)
	for _, r := range "99999" {
		a.Char(r)
	}
	a.MouseUp(ox, oy, 0, 0)
	a.MouseDown(5, 5, 0, 0) // 顶栏菜单区 → 失焦提交
	a.menuOpen = -1
	if a.rpFocus != -1 || a.State.Delay != 99999 {
		t.Fatalf("offset 不应限制范围/focusout focus=%v delay=%v", a.rpFocus, a.State.Delay)
	}
	// 清空后 Enter 提交为 0
	a.MouseDown(ox, oy, 0, 0)
	a.KeyDown(0x08, 0) // 全选状态退格清空
	a.KeyDown(vkReturn, 0)
	if a.State.Delay != 0 {
		t.Fatalf("empty offset should commit 0, got %v", a.State.Delay)
	}
	a.MouseDown(5, 5, 0, 0)
	a.menuOpen = -1

	// 播放按钮：无音频时不进入播放
	clickAt(a, tg.playX+15, tg.playY+15)
	if a.State.Playing {
		t.Fatalf("play without audio should be ignored")
	}
}

func TestP7VolumeSlidersAndHitSound(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	v := a.tbVolumeGeom(c)

	// 音乐音量：点击滑杆中点附近 → 约 50%，再拖到右端附近 → 接近 100%
	midX := v.inX[0] + 8 + (v.inW-16)*0.5
	y := v.inY[0] + 8
	a.MouseDown(midX, y, 0, 0)
	if math.Abs(a.State.MusicVol-0.5) > 0.03 {
		t.Fatalf("music vol midpoint got %v", a.State.MusicVol)
	}
	a.MouseMove(v.inX[0]+8+(v.inW-16)*0.75, y)
	if math.Abs(a.State.MusicVol-0.75) > 0.03 {
		t.Fatalf("music vol drag got %v", a.State.MusicVol)
	}
	a.MouseUp(v.inX[0]+8+(v.inW-16)*0.75, y, 0, 0)
	if a.volDrag != 0 {
		t.Fatalf("volDrag should reset")
	}

	// 打击音音量
	a.MouseDown(v.inX[1]+8+(v.inW-16)*0.25, v.inY[1]+8, 0, 0)
	if math.Abs(a.State.HitVol-0.25) > 0.03 {
		t.Fatalf("hit vol got %v", a.State.HitVol)
	}
	a.MouseUp(v.inX[1]+8+(v.inW-16)*0.25, v.inY[1]+8, 0, 0)

	// 打击音左右互斥切换：初始红开蓝关 → 点蓝：红关蓝开 → 点蓝：全关 → 点红：红开
	g := a.stageLayout(c)
	blueLocal := float32(chart.SideX(chart.SideBlue)) + 480 - 8 - 18 + 9
	redLocal := float32(chart.SideX(chart.SideRed)) + 8 + 12 + 17 + 6 + 9 // 约略
	if side, ok := a.sideMuteAt(blueLocal, 11); !ok || side != chart.SideBlue {
		t.Fatalf("blue mute hit got %v %v (blueLocal=%v)", side, ok, blueLocal)
	}
	clickAt(a, g.fieldL+blueLocal*g.fs, g.fieldT+11)
	if !a.State.HitSound[chart.SideBlue] || a.State.HitSound[chart.SideRed] {
		t.Fatalf("after blue click hit=%v", a.State.HitSound)
	}
	clickAt(a, g.fieldL+blueLocal*g.fs, g.fieldT+11)
	if a.State.HitSound[chart.SideBlue] || a.State.HitSound[chart.SideRed] {
		t.Fatalf("after blue second click hit=%v", a.State.HitSound)
	}
	if side, ok := a.sideMuteAt(redLocal, 11); !ok || side != chart.SideRed {
		// 用实际追踪宽度定位红侧按钮
		redLocal = findRedMuteX(a, c)
		if side, ok = a.sideMuteAt(redLocal, 11); !ok || side != chart.SideRed {
			t.Fatalf("red mute hit got %v %v at %v", side, ok, redLocal)
		}
	}
	clickAt(a, g.fieldL+redLocal*g.fs, g.fieldT+11)
	if !a.State.HitSound[chart.SideRed] || a.State.HitSound[chart.SideBlue] {
		t.Fatalf("after red click hit=%v", a.State.HitSound)
	}

	// 侧轨标题区域不应在编辑区放置音符
	before := len(a.State.Notes)
	clickAt(a, g.fieldL+(float32(chart.SideX(chart.SideRed))+60)*g.fs, g.fieldT+11)
	if len(a.State.Notes) != before {
		t.Fatalf("header click should not add note")
	}
}

// TestP7PlaybackWithEngine 需显式设置 RB_P7_AUDIO_E2E=1（会初始化 WASAPI 并以静音播放）。
func TestP7PlaybackWithEngine(t *testing.T) {
	if os.Getenv("RB_P7_AUDIO_E2E") != "1" {
		t.Skip("RB_P7_AUDIO_E2E not set")
	}
	sample := os.Getenv("RB_P7_SAMPLE")
	if sample == "" {
		t.Skip("RB_P7_SAMPLE not set")
	}
	data, err := os.ReadFile(sample)
	if err != nil {
		t.Skipf("sample missing: %v", err)
	}
	a := New(nil)
	eng := audio.NewEngine()
	defer eng.Close()
	a.State.MusicVol = 0
	a.State.HitVol = 0
	a.pushSettingsToEngine() // engine 尚未挂接：先设置 State 再挂接
	a.AttachEngine(eng)
	if err := a.importRBBytes(data); err != nil {
		t.Fatalf("import: %v", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for !a.State.HasAudio && time.Now().Before(deadline) {
		a.Tick()
		time.Sleep(15 * time.Millisecond)
	}
	if !a.State.HasAudio {
		t.Fatalf("audio not loaded: %q", a.toastText)
	}
	// 播放 300ms：状态为播放中且时钟前进
	a.togglePlay()
	if !a.State.Playing {
		t.Fatalf("togglePlay did not start (deviceErr=%q)", eng.State().DeviceErr)
	}
	time.Sleep(300 * time.Millisecond)
	a.Tick()
	if !a.State.Playing || a.State.Now < 150 {
		t.Fatalf("playing=%v now=%v", a.State.Playing, a.State.Now)
	}
	// 暂停：停在当前位置（不回退到起播点 0）
	a.togglePlay()
	if a.State.Playing {
		t.Fatalf("pause failed")
	}
	paused := a.State.Now
	if paused < 150 || paused > 1200 {
		t.Fatalf("pause should hold at current position, got %v", paused)
	}
	// 再播放：从暂停位置继续，不回退
	a.togglePlay()
	if !a.State.Playing {
		t.Fatalf("resume failed (deviceErr=%q)", eng.State().DeviceErr)
	}
	if math.Abs(a.State.Now-paused) > 60 {
		t.Fatalf("resume should start from paused %v, got %v", paused, a.State.Now)
	}
	time.Sleep(150 * time.Millisecond)
	a.Tick()
	resumed := a.State.Now
	if resumed < paused+60 || resumed > paused+450 {
		t.Fatalf("resume should advance from %v, got %v", paused, resumed)
	}
	a.togglePlay()
	held := a.State.Now
	if held < paused+60 {
		t.Fatalf("second pause should hold at current position ≥%v, got %v", paused+60, held)
	}
	// 从 1000ms 暂停位置起播，暂停后停在播放到的当前位置（≈1000+200ms）
	a.seekTo(1000)
	if a.State.Now != 1000 {
		t.Fatalf("seek now=%v", a.State.Now)
	}
	a.togglePlay()
	time.Sleep(200 * time.Millisecond)
	a.Tick()
	a.togglePlay()
	paused2 := a.State.Now
	if paused2 < 1080 || paused2 > 1500 {
		t.Fatalf("pause after seek should hold around 1000+200ms, got %v", paused2)
	}
	// 0.5x：从暂停位置起播，300ms 时钟前进约 150ms
	a.setRateTenths(5)
	if a.State.Rate != 0.5 {
		t.Fatalf("rate=%v", a.State.Rate)
	}
	a.togglePlay()
	time.Sleep(300 * time.Millisecond)
	a.Tick()
	nowHalf := a.State.Now
	a.togglePlay()
	if nowHalf < paused2+60 || nowHalf > paused2+350 {
		t.Fatalf("0.5x advance got %v (delta %v) want ~%v+150", nowHalf, nowHalf-paused2, paused2)
	}
	// 延迟设置同步到引擎
	a.changeDelay(-120)
	if st := eng.State(); st.DelayMS != -120 {
		t.Fatalf("engine delay=%v", st.DelayMS)
	}
	a.setVolume(1, 0.4)
	a.setVolume(2, 0.6)
	if st := eng.State(); math.Abs(st.MusicVol-0.4) > 1e-9 || math.Abs(st.HitVol-0.6) > 1e-9 {
		t.Fatalf("engine volumes=%v/%v", st.MusicVol, st.HitVol)
	}
}

func findRedMuteX(a *App, c *canvas) float32 {
	ts := c.textStyle(9.5, 400, render.Hex(0x8b9bb2))
	tw := c.trackedWidth("1P · 红", ts, 0.95)
	return float32(chart.SideX(chart.SideRed)) + 8 + 12 + tw + 6 + 9
}
