package ui

import (
	"testing"

	"rbeditor/internal/chart"
)

// TestChartOffsetFieldDragAndDoubleClick 右侧栏「谱面 offset」字段：
//   - 单击不进入编辑；
//   - 按住左右拖拽调值（1px = 1ms，向右加、向左减，钳到 0..60000），整次拖拽一步撤销；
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

	// 越界钳制：向右拖很远 → 60000；向左拖很远 → 0
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx+100000, by)
	if a.State.Lead != chart.MaxOffsetMS {
		t.Fatalf("向右越界未钳到 %v: %v", chart.MaxOffsetMS, a.State.Lead)
	}
	a.MouseUp(bx+100000, by, 0, 0)
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseMove(bx-100000, by)
	if a.State.Lead != 0 {
		t.Fatalf("向左越界未钳到 0: %v", a.State.Lead)
	}
	a.MouseUp(bx-100000, by, 0, 0)
	if got := a.rpDesired(rpChartOffsetIdx); got != "0" {
		t.Fatalf("offset=0 显示=%q want 0", got)
	}

	// 回到 1500
	a.State.Lead = 1500
	a.offClick = offsetClickInfo{}
	a.Render()

	// 双击进入文本编辑（全选后输入 1777 回车提交）
	a.MouseMove(bx, by)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	a.MouseDown(bx, by, 0, 0)
	a.MouseUp(bx, by, 0, 0)
	if a.rpFocus != rpChartOffsetIdx {
		t.Fatalf("双击后 focus=%d want %d", a.rpFocus, rpChartOffsetIdx)
	}
	for _, r := range "1777" {
		a.Char(r)
	}
	if a.State.Lead != 1500 {
		t.Fatalf("提交前不应生效: %v", a.State.Lead)
	}
	a.KeyDown(vkReturn, 0)
	if a.rpFocus != -1 || a.State.Lead != 1777 {
		t.Fatalf("回车提交 focus=%d lead=%v want 1777", a.rpFocus, a.State.Lead)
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
	if a.rpFocus != -1 || a.State.Lead != 1777 || a.rpInputs[rpChartOffsetIdx].String() != "1777" {
		t.Fatalf("Esc 取消: focus=%d lead=%v text=%q", a.rpFocus, a.State.Lead, a.rpInputs[rpChartOffsetIdx].String())
	}
}
