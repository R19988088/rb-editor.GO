package ui

import (
	"math"
	"testing"
	"time"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
)

// v3.56/v3.58：编辑器中间判定线/标尺拖拽进度（不放置音符），暂停停在当前位置，
// 空格从停留位置继续；中央 AUDIO 列点击即跳转进度。

func judgeScreenXY(a *App, c *canvas, g stageGeom, fineX, offY float32) (float32, float32) {
	return g.fieldL + fineX*g.fs, g.fieldT + (g.judgeY+offY)*g.fs
}

func TestP8FieldPlayheadDragSeeksWithoutNote(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Duration = 30000
	a.State.Tool = ToolNote
	a.State.Now = 5000
	before := len(a.State.Notes)

	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	px := a.pxPerMs()
	laneX := float32(chart.SideX(chart.SideRed)) + 96 // 落在红侧主轨上（原本会放音符）
	sx, sy := judgeScreenXY(a, c, g, laneX, 0)

	// 按下判定线：不放置音符、不立刻改时间
	a.MouseDown(sx, sy, 0, 0)
	if a.fieldScrub == nil {
		t.Fatalf("按下判定线应进入进度抓取状态")
	}
	if len(a.State.Notes) != before {
		t.Fatalf("按下判定线不应发布音符: %d -> %d", before, len(a.State.Notes))
	}
	if math.Abs(a.State.Now-5000) > 0.01 {
		t.Fatalf("未拖动前不应改时间: %v", a.State.Now)
	}

	// 未超过阈值（2 设计像素）不生效
	_, sySmall := judgeScreenXY(a, c, g, laneX, -2)
	a.MouseMove(sx, sySmall)
	if math.Abs(a.State.Now-5000) > 0.01 {
		t.Fatalf("小于阈值的抖动不应改时间: %v", a.State.Now)
	}

	// 向上拖 100 设计像素 = 时间前进 100/px ms
	_, syUp := judgeScreenXY(a, c, g, laneX, -100)
	a.MouseMove(sx, syUp)
	want := 5000 + 100/px
	if math.Abs(a.State.Now-want) > 0.5 {
		t.Fatalf("向上拖 100px 进度=%v want %v", a.State.Now, want)
	}
	if len(a.State.Notes) != before {
		t.Fatalf("拖动进度不应发布音符: %d -> %d", before, len(a.State.Notes))
	}
	if a.State.Playing {
		t.Fatalf("拖拽进度应保持暂停")
	}

	// 继续向下拖 30 设计像素（相对上一次基准 100-30=70）→ 时间 = 5000 + 70/px
	_, syDown := judgeScreenXY(a, c, g, laneX, -70)
	a.MouseMove(sx, syDown)
	want2 := 5000 + 70/px
	if math.Abs(a.State.Now-want2) > 0.5 {
		t.Fatalf("回落 30px 后进度=%v want %v", a.State.Now, want2)
	}

	// 松开：保持当前位置，结束拖拽状态，不生成音符
	a.MouseUp(sx, syDown, 0, 0)
	if a.fieldScrub != nil {
		t.Fatalf("松开后应结束进度拖拽")
	}
	if math.Abs(a.State.Now-want2) > 0.5 {
		t.Fatalf("松开后应保持进度=%v got %v", want2, a.State.Now)
	}
	if len(a.State.Notes) != before {
		t.Fatalf("松开后仍不应发布音符: %d -> %d", before, len(a.State.Notes))
	}
}

func TestP8FieldPlayheadRulerDragAndClamp(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Duration = 30000
	a.State.Tool = ToolNote
	a.State.Now = 1000
	before := len(a.State.Notes)

	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	px := a.pxPerMs()
	// 左侧标尺（x=20 设计像素），按下位置在判定线上方 150 处也应在标尺区抓取
	sx := g.fieldL + 20*g.fs
	sy := g.fieldT + (g.judgeY-150)*g.fs
	a.MouseDown(sx, sy, 0, 0)
	if a.fieldScrub == nil {
		t.Fatalf("按左侧标尺应进入进度抓取")
	}
	a.MouseMove(sx, sy-50*g.fs) // 向上 50 设计像素
	want := 1000 + 50/px
	if math.Abs(a.State.Now-want) > 0.5 {
		t.Fatalf("标尺拖拽进度=%v want %v", a.State.Now, want)
	}
	a.MouseUp(sx, sy-50*g.fs, 0, 0)
	if len(a.State.Notes) != before {
		t.Fatalf("标尺拖拽不应发布音符")
	}

	// 向下拖过 0：钳制到 0
	a.State.Now = 300
	sy2 := g.fieldT + g.judgeY*g.fs
	sx2 := g.fieldL + 400*g.fs
	a.MouseDown(sx2, sy2, 0, 0)
	a.MouseMove(sx2, sy2+500*g.fs)
	if a.State.Now != 0 {
		t.Fatalf("向下拖过 0 应钳制为 0, got %v", a.State.Now)
	}
	a.MouseUp(sx2, sy2+500*g.fs, 0, 0)

	// 向上拖过总时长：钳制到 Duration
	a.State.Now = 100
	a.MouseDown(sx2, sy2, 0, 0)
	a.MouseMove(sx2, sy2-float32(40000*px)*g.fs)
	if math.Abs(a.State.Now-30000) > 0.5 {
		t.Fatalf("向上超过时长应钳制为Duration, got %v", a.State.Now)
	}
	a.MouseUp(sx2, sy2-float32(40000*px)*g.fs, 0, 0)

	// 判定线 ±12px 以外的普通位置仍是正常工具行为（会发布音符）
	_, syAway := judgeScreenXY(a, c, g, 300, 40)
	a.MouseDown(g.fieldL+300*g.fs, syAway, 0, 0)
	a.MouseUp(g.fieldL+300*g.fs, syAway, 0, 0)
	if a.fieldScrub != nil {
		t.Fatalf("判定线以外不应进入进度抓取")
	}
}

func TestP8FieldPlayheadDragThenSpaceResumes(t *testing.T) {
	a := newFixTestApp(t)
	eng := audio.NewEngine()
	defer eng.Close()
	a.State.MusicVol = 0
	a.State.HitVol = 0
	a.AttachEngine(eng)
	dec := &audio.DecodedAudio{
		SampleRate: 48000,
		Frames:     48000 * 20,
		Channels:   [][]float32{make([]float32, 48000*20)},
	}
	eng.SetAudio(audio.PrepareDecoded(dec))
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Duration = 18500
	a.State.Now = 0

	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	px := a.pxPerMs()
	sx, sy := judgeScreenXY(a, c, g, 400, 0)

	// 拖拽判定线到 8000ms：8000*px 设计像素向上
	a.MouseDown(sx, sy, 0, 0)
	a.MouseMove(sx, sy-float32(8000*px)*g.fs)
	if math.Abs(a.State.Now-8000) > 1.5 {
		t.Fatalf("拖拽到 8000ms got %v", a.State.Now)
	}
	a.MouseUp(sx, sy-float32(8000*px)*g.fs, 0, 0)
	if a.State.Playing {
		t.Fatalf("拖拽结束后应处于暂停状态")
	}

	// 按空格：必须从当前位置 8000ms 继续播放，而不是从头 0 开始
	a.KeyDown(' ', 0)
	if !a.State.Playing {
		t.Fatalf("空格未启动播放 (deviceErr=%v)", eng.State().DeviceErr)
	}
	if math.Abs(a.State.Now-8000) > 80 {
		t.Fatalf("空格起播位置=%v want ≈8000（不应从头开始）", a.State.Now)
	}
	if st := eng.State(); math.Abs(st.PlayStart-8000) > 2 {
		t.Fatalf("引擎 PlayStart=%v want 8000", st.PlayStart)
	}
	time.Sleep(120 * time.Millisecond)
	a.Tick()
	if a.State.Now < 8000 || a.State.Now > 8600 {
		t.Fatalf("空格后应自 8000 继续前进, got %v", a.State.Now)
	}
	// 暂停：停在当前位置（不回退到本次起播点 8000）
	a.KeyDown(' ', 0)
	if a.State.Playing {
		t.Fatalf("再次空格应暂停")
	}
	pausedNow := a.State.Now
	if pausedNow < 8030 || pausedNow > 8600 {
		t.Fatalf("暂停应停在当前位置（8020~8600），得到 %v", pausedNow)
	}
	if st := eng.State(); math.Abs(st.OffsetRef-pausedNow) > 2 {
		t.Fatalf("暂停后引擎位置应停在 %v，得到 %v", pausedNow, st.OffsetRef)
	}
	// 再按空格：从暂停停留的位置继续播放，不退回 8000 或开头
	a.KeyDown(' ', 0)
	if !a.State.Playing {
		t.Fatalf("再次空格未恢复播放")
	}
	if math.Abs(a.State.Now-pausedNow) > 80 {
		t.Fatalf("再次空格应从暂停位置 %v 继续，得到 %v", pausedNow, a.State.Now)
	}
	if st := eng.State(); math.Abs(st.PlayStart-pausedNow) > 2 {
		t.Fatalf("再次空格 PlayStart=%v want %v", st.PlayStart, pausedNow)
	}
	time.Sleep(100 * time.Millisecond)
	a.Tick()
	if a.State.Now < pausedNow+30 || a.State.Now > pausedNow+400 {
		t.Fatalf("恢复播放后应自 %v 继续前进，得到 %v", pausedNow, a.State.Now)
	}
	a.KeyDown(' ', 0)
	if a.State.Playing {
		t.Fatalf("再次空格应暂停")
	}
}

// v3.58：中央 AUDIO 时间轴列点击即跳转进度（不放置音符），按住拖动可连续调节。
func TestP9CenterAudioColumnClickSeeks(t *testing.T) {
	a := newFixTestApp(t)
	a.State.Duration = 30000
	a.State.Tool = ToolNote
	a.State.Now = 5000
	before := len(a.State.Notes)

	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	px := a.pxPerMs()
	const colX float32 = 588 // 中央 AUDIO 列中线（546..630）
	toScreen := func(my float32) (float32, float32) {
		return g.fieldL + colX*g.fs, g.fieldT + my*g.fs
	}

	// 点击判定线上方 300px：跳到 +300/px 对应的时间
	myUp := g.judgeY - 300
	sx, sy := toScreen(myUp)
	want := 5000 + 300/px
	a.MouseDown(sx, sy, 0, 0)
	if a.fieldScrub == nil {
		t.Fatalf("点击中央 AUDIO 列应进入进度抓取状态")
	}
	if math.Abs(a.State.Now-want) > 0.5 {
		t.Fatalf("点击中央列上方跳转=%v want %v", a.State.Now, want)
	}
	a.MouseUp(sx, sy, 0, 0)
	if a.fieldScrub != nil {
		t.Fatalf("松开后应结束进度状态")
	}
	if len(a.State.Notes) != before {
		t.Fatalf("点击中央列不应发布音符: %d -> %d", before, len(a.State.Notes))
	}

	// 点击判定线下方 40px（场地底部边界内）：向后倒带（相对当前 Now）
	nowBefore := a.State.Now
	myDown := g.judgeY + 40
	sx, sy = toScreen(myDown)
	a.MouseDown(sx, sy, 0, 0)
	wantDown := nowBefore - 40/px
	if math.Abs(a.State.Now-wantDown) > 0.5 {
		t.Fatalf("点击中央列下方跳转=%v want %v", a.State.Now, wantDown)
	}
	a.MouseUp(sx, sy, 0, 0)

	// 点击判定线下方 30px 后继续向上拖 100 设计像素：连续 seek 到 +70/px，且不发布音符
	clickNow := a.State.Now
	myClick := g.judgeY + 30
	sx, sy = toScreen(myClick)
	a.MouseDown(sx, sy, 0, 0)
	if math.Abs(a.State.Now-(clickNow-30/px)) > 0.5 {
		t.Fatalf("按下跳转=%v want %v", a.State.Now, clickNow-30/px)
	}
	atDown := a.State.Now
	a.MouseMove(sx, sy-100*g.fs)
	if math.Abs(a.State.Now-(atDown+100/px)) > 0.5 {
		t.Fatalf("中央列按下后拖动=%v want %v", a.State.Now, atDown+100/px)
	}
	a.MouseUp(sx, sy-100*g.fs, 0, 0)
	if len(a.State.Notes) != before {
		t.Fatalf("中央列拖动不应发布音符: %d -> %d", before, len(a.State.Notes))
	}

	// 向下超过 0：钳制到 0
	a.State.Now = 100
	if a.engine != nil {
		a.engine.Seek(100)
	}
	sx, sy = toScreen(g.hState - 1)
	a.MouseDown(sx, sy, 0, 0)
	if a.State.Now != 0 {
		t.Fatalf("中央列跳转过 0 应钳制为 0, got %v", a.State.Now)
	}
	a.MouseUp(sx, sy, 0, 0)

	// 中央列左缘/右缘之外不触发跳转（落在音符轨仍走当前工具）
	a.State.Now = 5000
	sx, sy = toScreen(g.judgeY - 150)
	leftX := g.fieldL + (fieldAudioColL-2)*g.fs
	a.MouseDown(leftX, sy, 0, 0)
	if math.Abs(a.State.Now-5000) > 0.01 {
		t.Fatalf("中央列外不应跳转: %v", a.State.Now)
	}
	if a.fieldScrub != nil {
		t.Fatalf("中央列外不应进入进度抓取")
	}
	a.MouseUp(leftX, sy, 0, 0)
}

// v3.58：中央 AUDIO 列点击时若正在播放，跳转后保持播放状态并从新位置继续。
func TestP9CenterAudioColumnClickWhilePlaying(t *testing.T) {
	a := newFixTestApp(t)
	eng := audio.NewEngine()
	defer eng.Close()
	a.State.MusicVol = 0
	a.State.HitVol = 0
	a.AttachEngine(eng)
	dec := &audio.DecodedAudio{
		SampleRate: 48000,
		Frames:     48000 * 20,
		Channels:   [][]float32{make([]float32, 48000*20)},
	}
	eng.SetAudio(audio.PrepareDecoded(dec))
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Duration = 18500
	a.State.Now = 0

	a.KeyDown(' ', 0)
	if !a.State.Playing {
		t.Fatalf("未开始播放")
	}
	time.Sleep(120 * time.Millisecond)
	a.Tick()

	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	px := a.pxPerMs()
	my := g.judgeY - 200
	sx := g.fieldL + 588*g.fs
	sy := g.fieldT + my*g.fs
	nowBefore := eng.NowMS()
	want := nowBefore + 200/px
	a.MouseDown(sx, sy, 0, 0)
	a.MouseUp(sx, sy, 0, 0)
	if !a.State.Playing {
		t.Fatalf("播放中点击中央列应保持播放状态")
	}
	if math.Abs(a.State.Now-want) > 90 {
		t.Fatalf("播放中点击跳转=%v want ≈%v", a.State.Now, want)
	}
	if st := eng.State(); math.Abs(st.PlayStart-want) > 25 {
		t.Fatalf("引擎应从点击时间重新起播: playStart=%v want ≈%v", st.PlayStart, want)
	}
	time.Sleep(100 * time.Millisecond)
	a.Tick()
	if a.State.Now < want || a.State.Now > want+400 {
		t.Fatalf("点击后应继续播放, now=%v want ≥%v", a.State.Now, want)
	}
	a.KeyDown(' ', 0)
}

func TestP8FieldPlayheadDragWhilePlayingPausesAtCurrent(t *testing.T) {
	a := newFixTestApp(t)
	eng := audio.NewEngine()
	defer eng.Close()
	a.State.MusicVol = 0
	a.State.HitVol = 0
	a.AttachEngine(eng)
	dec := &audio.DecodedAudio{
		SampleRate: 48000,
		Frames:     48000 * 20,
		Channels:   [][]float32{make([]float32, 48000*20)},
	}
	eng.SetAudio(audio.PrepareDecoded(dec))
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Duration = 18500
	a.State.Now = 0
	a.State.Tool = ToolNote
	before := len(a.State.Notes)

	// 从 0 开始播放，播放一会儿
	a.KeyDown(' ', 0)
	if !a.State.Playing {
		t.Fatalf("未开始播放")
	}
	time.Sleep(150 * time.Millisecond)
	a.Tick()
	playNow := a.State.Now
	if playNow < 50 {
		t.Fatalf("播放未推进: %v", playNow)
	}

	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	px := a.pxPerMs()
	sx, sy := judgeScreenXY(a, c, g, 400, 0)
	// 向下拖 200 设计像素倒带：应在暂停前的最新播放位置基础上后退，且不从头
	a.MouseDown(sx, sy, 0, 0)
	a.MouseMove(sx, sy+200*g.fs)
	if a.State.Playing {
		t.Fatalf("拖拽进度应暂停播放")
	}
	want := playNow - 200/px
	// 有音频时允许拖到 offset 之前，但不应越过音频 0（minNowMS）。
	if lo := a.minNowMS(); want < lo {
		want = lo
	}
	if math.Abs(a.State.Now-want) > 60 {
		t.Fatalf("播放中倒带位置=%v want ≈%v (playNow=%v)", a.State.Now, want, playNow)
	}
	a.MouseUp(sx, sy+200*g.fs, 0, 0)
	if len(a.State.Notes) != before {
		t.Fatalf("播放中拖拽进度不应发布音符")
	}
	scrubbed := a.State.Now
	// 按空格：从 scrubbed 继续播放
	a.KeyDown(' ', 0)
	if !a.State.Playing || math.Abs(a.State.Now-scrubbed) > 80 {
		t.Fatalf("空格应自拖拽位置 %v 起播, playing=%v now=%v", scrubbed, a.State.Playing, a.State.Now)
	}
	a.KeyDown(' ', 0)
}
