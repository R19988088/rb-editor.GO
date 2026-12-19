package ui

import (
	"testing"

	"rbeditor/internal/chart"
)

// TestRightPanelBpmField 右侧栏「谱面 BPM」：显示当前难度时间 0 的 BPM，提交后改 BPM 事件并联动最低/最高 BPM，
// 可撤销/重做；Esc 取消、非法输入还原；失焦提交小数 BPM；多 BPM 谱面只改时间 0 的事件。
func TestRightPanelBpmField(t *testing.T) {
	a := newFixTestApp(t)
	c := newCanvas(a, a.r)
	a.Render()

	rp := a.rpLayout(c)
	if got := a.rpInputs[rpBpmIdx].String(); got != "150" {
		t.Fatalf("initial bpm field=%q want 150", got)
	}
	// Tab 顺序：最后一个可写信息字段（作者读音，4）之后跳过只读 BPM 进入谱面 BPM（7）
	a.MouseDown(rp.boxes[4].L+10, rp.labelYs[4]+4, 0, 0)
	if a.rpFocus != 4 {
		t.Fatalf("artistHira focus=%d want 4", a.rpFocus)
	}
	a.KeyDown(0x09, 0)
	if a.rpFocus != rpBpmIdx {
		t.Fatalf("tab from artistHira focus=%d want %d", a.rpFocus, rpBpmIdx)
	}
	a.KeyDown(0x1B, 0)
	if a.rpFocus != -1 || a.State.BPMEvents[0].Bpm != 150 {
		t.Fatalf("esc after tab: focus=%d events=%+v", a.rpFocus, a.State.BPMEvents)
	}

	bx, by := rp.boxes[rpBpmIdx].L+10, rp.labelYs[rpBpmIdx]+4
	a.MouseDown(bx, by, 0, 0)
	if a.rpFocus != rpBpmIdx {
		t.Fatalf("bpm field focus=%d want %d", a.rpFocus, rpBpmIdx)
	}
	for _, r := range "180" {
		a.Char(r)
	}
	// 提交前不写谱面
	if a.State.BPMEvents[0].Bpm != 150 {
		t.Fatalf("bpm changed before commit: %+v", a.State.BPMEvents)
	}
	a.KeyDown(vkReturn, 0)
	if a.rpFocus != -1 {
		t.Fatalf("focus after enter=%d", a.rpFocus)
	}
	if len(a.State.BPMEvents) != 1 || a.State.BPMEvents[0].Time != 0 || a.State.BPMEvents[0].Bpm != 180 {
		t.Fatalf("bpm events=%+v want [{0 180}]", a.State.BPMEvents)
	}
	if !a.State.Dirty {
		t.Fatalf("dirty should be set")
	}
	// 最低/最高 BPM（只读派生字段）随之更新
	if got := a.rpDesired(5); got != "180" {
		t.Fatalf("min bpm=%q want 180", got)
	}
	if got := a.rpDesired(6); got != "180" {
		t.Fatalf("max bpm=%q want 180", got)
	}
	// 撤销回 150，重做回 180
	if !a.Undo() || a.State.BPMEvents[0].Bpm != 150 {
		t.Fatalf("undo failed: %+v", a.State.BPMEvents)
	}
	if !a.Redo() || a.State.BPMEvents[0].Bpm != 180 {
		t.Fatalf("redo failed: %+v", a.State.BPMEvents)
	}

	// Esc 取消：不写谱面，文本还原
	a.MouseDown(bx, by, 0, 0)
	for _, r := range "999" {
		a.Char(r)
	}
	a.KeyDown(0x1B, 0)
	if a.rpFocus != -1 || a.State.BPMEvents[0].Bpm != 180 || a.rpInputs[rpBpmIdx].String() != "180" {
		t.Fatalf("esc cancel: focus=%d events=%+v text=%q", a.rpFocus, a.State.BPMEvents, a.rpInputs[rpBpmIdx].String())
	}

	// 非法输入（0 / 负数 / 非数字 / 空）还原为当前值，不产生修改
	for _, bad := range []string{"0", "-40", "abc", ""} {
		a.MouseDown(bx, by, 0, 0)
		a.KeyDown(0x08, 0) // 全选状态退格清空
		for _, r := range bad {
			a.Char(r)
		}
		a.KeyDown(vkReturn, 0)
		if a.State.BPMEvents[0].Bpm != 180 || a.rpInputs[rpBpmIdx].String() != "180" {
			t.Fatalf("bad input %q: events=%+v text=%q", bad, a.State.BPMEvents, a.rpInputs[rpBpmIdx].String())
		}
	}

	// 小数 BPM + 失焦提交：点其它字段提交
	a.MouseDown(bx, by, 0, 0)
	for _, r := range "128.5" {
		a.Char(r)
	}
	titleBox := rp.boxes[1]
	a.MouseDown(titleBox.L+10, rp.labelYs[1]+4, 0, 0)
	if a.rpFocus != 1 {
		t.Fatalf("focus after blur-commit=%d want 1", a.rpFocus)
	}
	if len(a.State.BPMEvents) != 1 || a.State.BPMEvents[0].Bpm != 128.5 {
		t.Fatalf("decimal bpm events=%+v want 128.5", a.State.BPMEvents)
	}
	a.KeyDown(0x1B, 0)

	// 多 BPM：只改时间 0 的事件，其余保留
	a.State.BPMEvents = []chart.BpmEvent{{Time: 0, Bpm: 128}, {Time: 4000, Bpm: 200}}
	a.Render()
	if got := a.rpInputs[rpBpmIdx].String(); got != "128" {
		t.Fatalf("multi bpm field=%q want 128", got)
	}
	a.MouseDown(bx, by, 0, 0)
	for _, r := range "140" {
		a.Char(r)
	}
	a.KeyDown(vkReturn, 0)
	if len(a.State.BPMEvents) != 2 || a.State.BPMEvents[0].Time != 0 || a.State.BPMEvents[0].Bpm != 140 ||
		a.State.BPMEvents[1].Time != 4000 || a.State.BPMEvents[1].Bpm != 200 {
		t.Fatalf("multi bpm after edit=%+v", a.State.BPMEvents)
	}
	if got := a.rpDesired(5); got != "140" {
		t.Fatalf("min bpm multi=%q want 140", got)
	}
	if got := a.rpDesired(6); got != "200" {
		t.Fatalf("max bpm multi=%q want 200", got)
	}
}
