package ui

import (
	"math"
	"testing"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
)

// TestChartOffsetFieldDragAndDoubleClick 右侧栏「谱面 offset」字段：
//   - 值 = 当前难度谱面时间 0 对应的音频毫秒（默认 1500）；
//   - 单击不进入编辑；
//   - 按住左右拖拽调值（1px = 1ms，向右加，不设上下限，取整 ms），整次拖拽一步撤销；
//   - 双击进入文本编辑（全选后输入数字回车提交），Esc 取消还原。
func TestChartOffsetFieldDragAndDoubleClick(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	a.Render()
	rp := a.rpLayout(c)
	if got := a.rpInputs[rpChartOffsetIdx].String(); got != "1500" {
		t.Fatalf("chart offset field=%q want 1500", got)
	}
	box := rp.boxes[rpChartOffsetIdx]
	bx, by := box.L+30, (box.T+box.B)/2

	// 单击（不拖）：不进入编辑、不改值
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	if a.rpFocus != -1 || a.State.Lead != 1500 {
		t.Fatalf("单击不应进入编辑: focus=%d lead=%v", a.rpFocus, a.State.Lead)
	}
	a.offClick = offsetClickInfo{} // 模拟时间过去，下一次按下不算双击

	// 拖拽 +120px → 1500 + 120 = 1620（拖拽中不进入文本编辑）
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx+40, by)
	if a.State.Lead != 1540 {
		t.Fatalf("拖拽 +40px lead=%v want 1540", a.State.Lead)
	}
	a.Render()
	if a.rpInputs[rpChartOffsetIdx].String() != "1540" {
		t.Fatalf("拖拽中字段显示=%q want 1540", a.rpInputs[rpChartOffsetIdx].String())
	}
	a.MouseMove(bx+120, by)
	if a.State.Lead != 1620 {
		t.Fatalf("拖拽 +120px lead=%v want 1620", a.State.Lead)
	}
	if a.rpFocus != -1 {
		t.Fatalf("拖拽不应进入文本编辑: focus=%d", a.rpFocus)
	}
	if !a.State.Dirty {
		t.Fatal("拖拽后应标记 Dirty")
	}
	a.MouseUp(bx+120, by, 0, 0)
	if a.offDrag != nil || a.State.Lead != 1620 {
		t.Fatalf("松手后 offDrag=%v lead=%v want 1620", a.offDrag, a.State.Lead)
	}
	a.Render()
	if a.rpInputs[rpChartOffsetIdx].String() != "1620" {
		t.Fatalf("松手后字段显示=%q want 1620", a.rpInputs[rpChartOffsetIdx].String())
	}
	// 整次拖拽只占一步撤销
	if !a.Undo() || a.State.Lead != 1500 {
		t.Fatalf("撤销后 lead=%v want 1500", a.State.Lead)
	}
	if !a.Redo() || a.State.Lead != 1620 {
		t.Fatalf("重做后 lead=%v want 1620", a.State.Lead)
	}

	// 不设范围限制：向右拖很远 → 1620+100000；向左可调成负数
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx+100000, by)
	if a.State.Lead != 1620+100000 {
		t.Fatalf("向右拖远应保留大偏移: %v want %v", a.State.Lead, 1620+100000)
	}
	a.MouseUp(bx+100000, by, 0, 0)
	a.State.Lead = 1500
	a.applyLead()
	a.offClick = offsetClickInfo{}
	a.Render()
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx-2000, by)
	if a.State.Lead != -500 {
		t.Fatalf("向左拖远应允许负偏移: %v want -500", a.State.Lead)
	}
	a.MouseUp(bx-2000, by, 0, 0)
	if got := a.rpDesired(rpChartOffsetIdx); got != "-500" {
		t.Fatalf("lead=-500 显示=%q want -500", got)
	}

	// 回到 1500
	a.State.Lead = 1500
	a.applyLead()
	a.offClick = offsetClickInfo{}
	a.Render()

	// 双击进入文本编辑（全选后输入 978 回车提交）
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	if a.rpFocus != rpChartOffsetIdx {
		t.Fatalf("双击后 focus=%d want %d", a.rpFocus, rpChartOffsetIdx)
	}
	for _, r := range "978" {
		a.Char(r)
	}
	if a.State.Lead != 1500 {
		t.Fatalf("提交前不应生效: %v", a.State.Lead)
	}
	a.KeyDown(vkReturn, 0)
	if a.rpFocus != -1 || a.State.Lead != 978 {
		t.Fatalf("回车提交 focus=%d lead=%v want 978", a.rpFocus, a.State.Lead)
	}

	// 双击后 Esc 取消：还原为当前值
	a.offClick = offsetClickInfo{}
	a.Render()
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	if a.rpFocus != rpChartOffsetIdx {
		t.Fatalf("双击(2) 后 focus=%d want %d", a.rpFocus, rpChartOffsetIdx)
	}
	for _, r := range "999" {
		a.Char(r)
	}
	a.KeyDown(0x1B, 0)
	if a.rpFocus != -1 || a.State.Lead != 978 || a.rpInputs[rpChartOffsetIdx].String() != "978" {
		t.Fatalf("Esc 取消: focus=%d lead=%v text=%q", a.rpFocus, a.State.Lead, a.rpInputs[rpChartOffsetIdx].String())
	}
}

// TestChartOffsetKeepsAudioFixedMovesChart 谱面 offset 是音频对齐参数：改变它时不移动波形/音频的显示位置，
// 只让谱面（黄色 BPM 起始线、网格、音符）相对音频移动。
func TestChartOffsetKeepsAudioFixedMovesChart(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	a.State.HasAudio = true
	a.State.AudioMS = 60000
	a.refreshDuration()
	a.State.Waveform = &Waveform{Duration: 60, Data: []float64{-1, 1}}
	a.State.Now = 1000
	a.State.Delay = 0
	a.State.Lead = chart.DefaultOffsetMS
	a.applyLead()

	// 默认 1500：时间轴时长 = 60000-1500 = 58500；判定线固定在 hState-62
	if a.State.Duration != 58500 {
		t.Fatalf("默认 duration=%v want 58500", a.State.Duration)
	}
	g0 := a.stageLayout(c)
	if math.Abs(float64(g0.judgeY-(g0.hState-62))) > 0.01 {
		t.Fatalf("judgeY=%v want hState-62=%v", g0.judgeY, g0.hState-62)
	}
	v0 := a.newNoteView(g0)
	y0 := v0.yTime(2000)
	sp0, ok0 := a.visibleWave(g0)

	// 改成 978（Δ=-522）：Now 同步 +522 保持音频位置 Now+Lead 不变（1000+1500=1522+978）；
	// 波形取样不变，黄色 BPM 线/音符相对音频移动。
	a.setChartOffset(978)
	if a.State.Lead != 978 {
		t.Fatalf("lead=%v want 978", a.State.Lead)
	}
	if a.State.Duration != 59022 {
		t.Fatalf("duration 应为 59022: %v", a.State.Duration)
	}
	if math.Abs(a.State.Now-1522) > 1e-6 {
		t.Fatalf("改 offset 后 Now=%v want 1522（保持音频位置不动）", a.State.Now)
	}
	if math.Abs((a.State.Now+a.State.Lead)-(1000+1500)) > 1e-6 {
		t.Fatalf("有效音频位置变了: %v want 2500", a.State.Now+a.State.Lead)
	}
	g1 := a.stageLayout(c)
	v1 := a.newNoteView(g1)
	px := a.pxPerMs()
	y1 := v1.yTime(2000)
	wantDelta := float32(522 * px) // ΔNow=+522 → 谱面元素在屏幕上向下移动
	if math.Abs(float64(y1-y0-wantDelta)) > 1e-3 {
		t.Fatalf("音符应随 offset 相对音频移动 %v: got %v vs %v", wantDelta, y1, y0)
	}
	sp1, ok1 := a.visibleWave(g1)
	if !ok0 || !ok1 {
		t.Fatal("visibleWave 应返回 ok")
	}
	if math.Abs(sp0.bTop-sp1.bTop) > 1e-6 {
		t.Fatalf("波形/音频显示位置不应随 offset 改变: %v vs %v", sp0.bTop, sp1.bTop)
	}
	if math.Abs(sp0.span-sp1.span) > 1e-9 {
		t.Fatalf("波形显示跨度不应改变: %v vs %v", sp0.span, sp1.span)
	}

	// 黄色 BPM 时间 0 线（y = fieldT + judgeY + Now*px）应随 Now 移动
	yellowY := func(now float64) float64 {
		return float64(g1.fieldT + g1.judgeY) + now*px
	}
	if got := yellowY(a.State.Now) - yellowY(1522); math.Abs(got) > 1e-9 {
		t.Fatalf("yellow line sanity %v", got)
	}
	if d := yellowY(a.State.Now) - yellowY(1000); math.Abs(d-522*px) > 1e-3 {
		t.Fatalf("黄色时间 0 线应移动 %v，得到 %v", 522*px, d)
	}
	// 反向拖回 1500（Δ=+522）时 Now 回到 1000，音频仍固定
	a.setChartOffset(1500)
	if math.Abs(a.State.Now-1000) > 1e-6 {
		t.Fatalf("改回 1500 后 Now=%v want 1000", a.State.Now)
	}
}

// TestVisibleRangeCoversField 固定判定线布局下 visibleRange 必须覆盖整个可见场地 body 对应的时间段，
// 底部不会漏画音符（大偏移显示 bug 的回归保护）。
func TestVisibleRangeCoversField(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	v := a.newNoteView(g)
	rng := v.visibleRange()
	topT := v.now + (float64(g.judgeY)-float64(g.bodyT))/v.px
	botT := v.now + (float64(g.judgeY)-float64(g.hState))/v.px
	lo, hi := botT, topT
	if lo > hi {
		lo, hi = hi, lo
	}
	if rng.From > lo+1e-6 || rng.To < hi-1e-6 {
		t.Fatalf("range=[%v,%v] 未覆盖场地可见时间 [%v,%v]", rng.From, rng.To, lo, hi)
	}
	n := chart.MNote{Time: lo, Side: chart.SideRed, Lane: 0}
	if !chart.NoteVisible(&n, rng) {
		t.Fatalf("底部音符 t=%v 被 visibleRange=[%v,%v] 剔除", lo, rng.From, rng.To)
	}
}

// TestDemoAppliesAudioOffset 演示模式进入时同时应用谱面 offset（Lead）与偏移补偿（Delay），
// 有效音频偏移 = Lead + Delay，因此官方皮肤下音符与音乐按同一 offset 对齐。
func TestDemoAppliesAudioOffset(t *testing.T) {
	a := newFixTestApp(t)
	eng := audio.NewEngine()
	defer eng.Close()
	a.State.MusicVol = 0
	a.State.HitVol = 0
	a.AttachEngine(eng)
	frames := 48000 * 20
	dec := &audio.DecodedAudio{
		SampleRate: 48000,
		Frames:     frames,
		Channels:   [][]float32{make([]float32, frames)},
	}
	eng.SetAudio(audio.PrepareDecoded(dec))
	a.State.HasAudio = true
	a.State.AudioMS = 20000
	a.State.Duration = 18500
	a.State.Notes = demoTestNotes()
	a.State.Lead = 978
	a.State.Delay = 50
	a.enterDemo()
	st := eng.State()
	if st.LeadMS != 978 {
		t.Fatalf("演示模式谱面 offset=%v want 978", st.LeadMS)
	}
	if st.DelayMS != 50 {
		t.Fatalf("演示模式偏移补偿=%d want 50", st.DelayMS)
	}
	if st.LeadMS+float64(st.DelayMS) != 1028 {
		t.Fatalf("有效音频偏移=%v want 1028", st.LeadMS+float64(st.DelayMS))
	}
}