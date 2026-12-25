package rb

import "testing"

// TestAssignAreaMakerLanesSynthetic 用 rbsim.Build(chart, 1, 0) 对同一组 10 颗音符
// 独立跑出的 FinalSlot−9（TOP 记 -1）作为期望值（数组按命中时间排序，与官方 .ply 一致）：
//
//	[0, 6, 1, TOP, 4, 5, 0, 5, 5, 4]
//
// 覆盖：随机轨冲突错开、TOP Position1 预留 3 区、长按占轨窗口、红蓝两侧共享 RNG 但独立占用、
// 链成员继承链首（即使自身固定轨不同）、固定轨 Select 仍消耗桶洗牌 RNG。
func TestAssignAreaMakerLanesSynthetic(t *testing.T) {
	f := AreaFramesFromMillis
	mk := func(startMs, flyMs int, kind int, top bool, topPos, lane160, side int, chained bool, root, next, swDelta int) AreaNote {
		sf := f(int64(startMs))
		if sf < -150 {
			sf = -150
		}
		return AreaNote{
			StartFrames: sf, FlyFrames: f(int64(flyMs)), LoLFrames: kindLoL(kind, 800),
			Kind: kind, Top: top, TopPos: topPos, Lane160: lane160, Side: side,
			Chained: chained, ChainRoot: root, ChainNext: next, SwitchLastDeltaMs: swDelta,
		}
	}
	notes := []AreaNote{
		mk(2000, 1000, 0, false, 0, -2, 0, false, -1, -1, 0), // 命中 3000 红
		mk(2000, 1000, 0, false, 0, -2, 1, false, -1, -1, 0), // 命中 3000 蓝
		mk(2300, 1000, 0, false, 0, -2, 0, false, -1, -1, 0), // 3300
		mk(2500, 1000, 0, true, 1, 8, 0, false, -1, -1, 0),   // 3500 TOP pos1
		mk(2700, 1000, 0, false, 0, -2, 0, false, -1, -1, 0), // 3700
		mk(5000, 1000, 1, false, 0, -2, 0, false, -1, -1, 0), // 6000 Long 800ms
		mk(5300, 1000, 0, false, 0, -2, 0, false, -1, -1, 0), // 6300
		mk(8000, 1000, 0, false, 0, -2, 0, true, -1, 8, 0),   // 9000 链首
		mk(8200, 1000, 0, false, 0, 1, 0, true, 7, -1, 0),    // 9200 raw pos5→lane160=1，链成员继承链首
		mk(9000, 1000, 0, false, 0, 4, 0, false, -1, -1, 0),  // 10000 raw pos2→lane160=4
	}
	got := AssignAreaMakerLanes(notes, 1)
	want := []int{0, 6, 1, -1, 4, 5, 0, 5, 5, 4}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("lane[%d]=%d want %d (all=%v)", i, got[i], want[i], got)
		}
	}
}

func kindLoL(kind, longMs int) int {
	if kind == 1 {
		return AreaFramesFromMillis(int64(longMs))
	}
	return 0
}

// TestChartToNotesAreaMakerRandom 验证 v20 导入：随机轨用 AreaMaker 结果填入 Lane，
// 固定轨（包括链里明确写出的不同轨道）保持不变以支持无损回写。
func TestChartToNotesAreaMakerRandom(t *testing.T) {
	c := &RbChart{Version: 20, Notes: []RbNote{
		{Number: 0, StartTime: 2000, FlyTime: 1000, HitTime: 3000, Position: -1, Color: 0, Type: 0, Flags: 0x10},
		{Number: 1, StartTime: 2300, FlyTime: 1000, HitTime: 3300, Position: -1, Color: 0, Type: 0, Flags: 0x10},
		{Number: 2, StartTime: 8000, FlyTime: 1000, HitTime: 9000, Position: 2, Color: 0, Type: 0, Flags: 0x18,
			Chain: &RbChain{Last: 0xffff, Next: 3}},
		{Number: 3, StartTime: 8200, FlyTime: 1000, HitTime: 9200, Position: 4, Color: 0, Type: 0, Flags: 0x18,
			Chain: &RbChain{Last: 2, Next: 0xffff}},
	}}
	ms := ChartToNotes(c, 1)
	// 随机轨：按 AreaMaker 选轨（rbsim lane0/1 → 编辑器 raw position 6-lane）
	for _, i := range []int{0, 1} {
		if !ms[i].IsRandom() {
			t.Fatalf("note %d 应保持 Random=true", i)
		}
		if ms[i].Lane < 0 || ms[i].Lane > 6 {
			t.Fatalf("note %d random lane=%v 非法", i, ms[i].Lane)
		}
	}
	// 固定链成员不因 AreaMaker 被吸附改道（编辑器需无损回写原谱 Position）
	if ms[2].Lane != 2 || ms[3].Lane != 4 {
		t.Fatalf("固定链轨被改写: %v %v", ms[2].Lane, ms[3].Lane)
	}
}