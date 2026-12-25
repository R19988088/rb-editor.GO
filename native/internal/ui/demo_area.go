package ui

import (
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// demoJSInt 是 JS Math.round 取整（.5 向 +∞；Go 的 math.Round 是远离零）。
func demoJSInt(v float64) int {
	return int(math.Floor(v + 0.5))
}

// demoAssignAreaMakerLanes 用 rbsim 6 代 AreaMaker 版替换 APK y0.a 随机轨分配：
//   - 输入按 EncodeRbff 导出顺序（cv.num 稳定按 Time 排序）构造 rbsim RuntimeNote 的
//     槽位/时序/链信息，调用 rb.AssignAreaMakerLanes（xorshift128 + 7 区占用）；
//   - 主轨音符把选中的 rbsim lane L（0=最左）写回 cv.laneIdx = 6−L（编辑器主轨中心下标）；
//   - 链成员继承链首（rbsim：ChainLast 成员直接复制链首 FinalSlot）；
//   - TOP 音符只参与预留（Position 0/1/2 → 0/3/6 区），不改 laneIdx；
//   - BigBang/Slide 的落点由各自专用几何决定，这里只让它参与 AreaMaker 状态与 RNG 消耗，不改 laneIdx。
func demoAssignAreaMakerLanes(notes []chart.MNote, cv []demoConvNote, st *State, seed uint32) {
	n := len(notes)
	if n == 0 || len(cv) != n {
		return
	}
	// 导出顺序：EncodeRbff 按 Time 稳定排序后的序号 cv.num
	byNum := make([]int, n)
	posOf := make([]int, n)
	for gi := 0; gi < n; gi++ {
		if cv[gi].num >= 0 && cv[gi].num < n {
			byNum[cv[gi].num] = gi
		}
	}
	for k, gi := range byNum {
		posOf[gi] = k
	}
	an := make([]rb.AreaNote, n)
	for k := 0; k < n; k++ {
		gi := byNum[k]
		note := &notes[gi]
		flyRaw := st.FlyTime
		if note.Fly != nil {
			flyRaw = *note.Fly
		}
		fly := int(math.Max(1, float64(demoJSInt(flyRaw))))
		hit := demoJSInt(note.Time)
		startMs := hit - fly
		startFrames := rb.AreaFramesFromMillis(int64(startMs))
		if startFrames < -150 {
			startFrames = -150
		}
		flyFrames := rb.AreaFramesFromMillis(int64(fly))

		kind := 0
		switch note.Kind {
		case chart.KindLong:
			kind = 1
		case chart.KindSlide, chart.KindBigBang:
			kind = 3
		case chart.KindSwitch:
			kind = 4
		}
		side := 0
		if note.Side == chart.SideBlue {
			side = 1
		}
		top := cv[gi].top
		topPos := 0
		if top {
			topPos = demoClampInt(cv[gi].lane-7, 0, 2)
		}
		chained := cv[gi].inChain || cv[gi].chainPrev >= 0 || cv[gi].chainNext >= 0
		chainRoot := -1
		if cv[gi].chainPrev >= 0 {
			root := cv[gi].chainPrev
			for steps := 0; steps < 64 && root >= 0 && root < n && cv[root].chainPrev >= 0; steps++ {
				root = cv[root].chainPrev
			}
			if root >= 0 && root < n && posOf[root] >= 0 && posOf[root] < n {
				chainRoot = posOf[root]
			}
		}
		chainNext := -1
		if chained && cv[gi].chainNext >= 0 && cv[gi].chainNext < n {
			chainNext = posOf[cv[gi].chainNext]
		}
		loLFrames := 0
		if kind == 1 {
			loLFrames = rb.AreaFramesFromMillis(int64(cv[gi].longMs))
		}
		switchDelta := 0
		if kind == 4 && len(note.SwitchPath) > 0 {
			last := note.SwitchPath[len(note.SwitchPath)-1]
			switchDelta = demoJSInt(last.Time) - hit
		}
		an[k] = rb.AreaNote{
			StartFrames: startFrames, FlyFrames: flyFrames, LoLFrames: loLFrames,
			Kind: kind, Top: top, TopPos: topPos, Lane160: cv[gi].lane,
			Side: side, Chained: chained, ChainRoot: chainRoot, ChainNext: chainNext,
			SwitchLastDeltaMs: switchDelta,
		}
	}
	lanes := rb.AssignAreaMakerLanes(an, seed)
	for k := 0; k < n; k++ {
		gi := byNum[k]
		if cv[gi].top || lanes[k] < 0 {
			continue
		}
		// BigBang/Slide 落点由专用几何（demoBigBangXIn / SlidePath）决定，保留原 laneIdx。
		if notes[gi].Kind == chart.KindBigBang || notes[gi].Kind == chart.KindSlide {
			continue
		}
		cv[gi].laneIdx = 6 - lanes[k]
	}
}