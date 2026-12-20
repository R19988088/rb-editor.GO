package ui

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestChartOffsetFieldDragAndDoubleClick 右侧栏「谱面 offset」字段：
//   - 值 = 音符区域起点（判定线）距舞台底部高度（px），默认 62；
//   - 单击不进入编辑；
//   - 按住左右拖拽调值（1px = 1px，向右加=音符区域上移，钳到 24..420），整次拖拽一步撤销；
//   - 双击进入文本编辑（全选后输入数字回车提交），Esc 取消还原。
func TestChartOffsetFieldDragAndDoubleClick(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	a.Render()
	rp := a.rpLayout(c)
	if got := a.rpInputs[rpChartOffsetIdx].String(); got != "62" {
		t.Fatalf("chart offset field=%q want 62", got)
	}
	box := rp.boxes[rpChartOffsetIdx]
	bx, by := box.L+30, (box.T+box.B)/2

	// 单击（不拖）：不进入编辑、不改值
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	if a.rpFocus != -1 || a.State.NoteOffset != 62 {
		t.Fatalf("单击不应进入编辑: focus=%d noteOffset=%v", a.rpFocus, a.State.NoteOffset)
	}
	a.offClick = offsetClickInfo{} // 模拟时间过去，下一次按下不算双击

	// 拖拽 +120px → 62 + 120 = 182（拖拽中不进入文本编辑）
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx+40, by)
	if a.State.NoteOffset != 102 {
		t.Fatalf("拖拽 +40px noteOffset=%v want 102", a.State.NoteOffset)
	}
	a.Render()
	if a.rpInputs[rpChartOffsetIdx].String() != "102" {
		t.Fatalf("拖拽中字段显示=%q want 102", a.rpInputs[rpChartOffsetIdx].String())
	}
	a.MouseMove(bx+120, by)
	if a.State.NoteOffset != 182 {
		t.Fatalf("拖拽 +120px noteOffset=%v want 182", a.State.NoteOffset)
	}
	if a.rpFocus != -1 {
		t.Fatalf("拖拽不应进入文本编辑: focus=%d", a.rpFocus)
	}
	if !a.State.Dirty {
		t.Fatal("拖拽后应标记 Dirty")
	}
	a.MouseUp(bx+120, by, 0, 0)
	if a.offDrag != nil || a.State.NoteOffset != 182 {
		t.Fatalf("松手后 offDrag=%v noteOffset=%v want 182", a.offDrag, a.State.NoteOffset)
	}
	a.Render()
	if a.rpInputs[rpChartOffsetIdx].String() != "182" {
		t.Fatalf("松手后字段显示=%q want 182", a.rpInputs[rpChartOffsetIdx].String())
	}
	// 整次拖拽只占一步撤销
	if !a.Undo() || a.State.NoteOffset != 62 {
		t.Fatalf("撤销后 noteOffset=%v want 62", a.State.NoteOffset)
	}
	if !a.Redo() || a.State.NoteOffset != 182 {
		t.Fatalf("重做后 noteOffset=%v want 182", a.State.NoteOffset)
	}

	// 越界钳制：向右拖很远 → 420；向左拖很远 → 24
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx+100000, by)
	if a.State.NoteOffset != chart.MaxNoteOffset {
		t.Fatalf("向右越界未钳到 %v: %v", chart.MaxNoteOffset, a.State.NoteOffset)
	}
	a.MouseUp(bx+100000, by, 0, 0)
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx-100000, by)
	if a.State.NoteOffset != chart.MinNoteOffset {
		t.Fatalf("向左越界未钳到 %v: %v", chart.MinNoteOffset, a.State.NoteOffset)
	}
	a.MouseUp(bx-100000, by, 0, 0)
	if got := a.rpDesired(rpChartOffsetIdx); got != "24" {
		t.Fatalf("noteOffset=24 显示=%q want 24", got)
	}

	// 回到 62
	a.State.NoteOffset = 62
	a.offClick = offsetClickInfo{}
	a.Render()

	// 双击进入文本编辑（全选后输入 180 回车提交）
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	if a.rpFocus != rpChartOffsetIdx {
		t.Fatalf("双击后 focus=%d want %d", a.rpFocus, rpChartOffsetIdx)
	}
	for _, r := range "180" {
		a.Char(r)
	}
	if a.State.NoteOffset != 62 {
		t.Fatalf("提交前不应生效: %v", a.State.NoteOffset)
	}
	a.KeyDown(vkReturn, 0)
	if a.rpFocus != -1 || a.State.NoteOffset != 180 {
		t.Fatalf("回车提交 focus=%d noteOffset=%v want 180", a.rpFocus, a.State.NoteOffset)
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
	if a.rpFocus != -1 || a.State.NoteOffset != 180 || a.rpInputs[rpChartOffsetIdx].String() != "180" {
		t.Fatalf("Esc 取消: focus=%d noteOffset=%v text=%q", a.rpFocus, a.State.NoteOffset, a.rpInputs[rpChartOffsetIdx].String())
	}
}

// TestNoteOffsetMovesNotesNotAudio 谱面 offset 只上下移动音符/判定线/网格，不改变音频时长与波形位置。
func TestNoteOffsetMovesNotesNotAudio(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	a.State.AudioMS = 60000
	a.refreshDuration()
	a.State.Waveform = &Waveform{Duration: 60, Data: []float64{-1, 1}}
	a.State.Now = 1000

	// 默认 62：判定线在 hState−62
	a.State.NoteOffset = chart.DefaultNoteOffset
	g0 := a.stageLayout(c)
	if math.Abs(float64(g0.judgeY-(g0.hState-62))) > 0.01 {
		t.Fatalf("默认 judgeY=%v want hState-62=%v", g0.judgeY, g0.hState-62)
	}
	v0 := a.newNoteView(g0)
	y0 := v0.yTime(2000)
	sp0, ok0 := a.visibleWave(g0)

	// 改成 182：判定线上移 120px，音符 y 同步上移 120，音频时长/波形不动
	a.State.NoteOffset = 182
	g1 := a.stageLayout(c)
	if math.Abs(float64((g0.judgeY-g1.judgeY)-120)) > 0.01 {
		t.Fatalf("judgeY 上移=%v want 120", g0.judgeY-g1.judgeY)
	}
	v1 := a.newNoteView(g1)
	y1 := v1.yTime(2000)
	if math.Abs(float64((y0-y1)-120)) > 0.01 {
		t.Fatalf("音符上移=%v want 120", y0-y1)
	}
	if a.State.Duration != 58500 {
		t.Fatalf("音频时长被谱面 offset 改变: %v want 58500", a.State.Duration)
	}
	sp1, ok1 := a.visibleWave(g1)
	if !ok0 || !ok1 || math.Abs(sp0.bTop-sp1.bTop) > 1e-9 || math.Abs(sp0.span-sp1.span) > 1e-9 {
		t.Fatalf("波形不应随谱面 offset 移动: %+v vs %+v", sp0, sp1)
	}
}
