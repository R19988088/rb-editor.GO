package ui

// 编辑器中间进度直接拖拽与点击跳转（v3.56 / v3.58）：
//   - 可抓取区域：场地中间红色判定线/时间胶囊上下 ±12px（贯穿轨道的整条横线），
//     以及左侧小节标尺（x < 52，显示 3/4/5… 小节号的那一列）。
//   - v3.58：中央 AUDIO 时间轴列（x 546..630）整列支持点击跳转进度：
//     点击任意位置立即把播放头跳到该高度对应的谱面时间（暂停/播放状态保持），按住继续拖动则连续调节。
//   - 拖拽只改播放头进度，绝不会触发当前工具（如音符工具）发布/放置音符；
//     竖直拖动超过阈值后暂停并实时 seek（上=前进、下=倒退），按下未拖不改任何东西。
//   - 暂停停在当前位置（不回退到起播点）；按空格从当前停留位置继续播放。

type fieldScrubState struct {
	startY   float32 // 位移基准（设计坐标 y）
	startNow float64 // 基准时刻（ms）
	moving   bool    // 已越过阈值、真正开始拖拽进度
}

const (
	fieldPlayheadGrabHalf = 12  // 判定线/时间胶囊抓取半径（设计像素）
	fieldRulerW           = 52  // 左侧小节标尺宽度（与 drawField ruler 一致）
	fieldScrubThreshold   = 3   // 竖直拖动多少像素后算拖拽进度（防误触）
	fieldAudioColL        = 546 // 中央 AUDIO 时间轴列左缘（与 drawWaveCol 一致）
	fieldAudioColR        = 630 // 中央 AUDIO 时间轴列右缘
	fieldAudioColTop      = 48  // 跳过侧轨头部
)

// fieldCenterSeekAt 判断场地本地坐标是否在中央 AUDIO 时间轴列内（点击/拖动跳转进度）。
func (a *App) fieldCenterSeekAt(g stageGeom, mx, my float32) bool {
	return mx >= fieldAudioColL && mx < fieldAudioColR && my >= fieldAudioColTop && my < g.hState
}

// clickCenterSeek 在中央 AUDIO 列按下：立即把播放头跳到该高度对应的谱面时间
// target = now + (judgeY - my)/px。播放中点击会从新位置继续播放（seekTo 保持引擎播放状态）；
// 同时挂上 fieldScrub 状态，若按住后继续上下拖动则沿用阈值/暂停播放逻辑做连续 seek，且不触发当前工具。
func (a *App) clickCenterSeek(g stageGeom, my float32) {
	now := a.State.Now
	if a.engine != nil && a.State.Playing {
		now = a.engine.NowMS()
		a.State.Now = now
	}
	px := a.pxPerMs()
	if px <= 0 {
		return
	}
	target := now + (float64(g.judgeY)-float64(my))/px
	a.seekTo(target)
	a.fieldScrub = &fieldScrubState{startY: my, startNow: a.State.Now}
}

// fieldScrubAt 判断场地设计坐标 (mx,my) 是否落在可拖拽进度的判定线上或左侧标尺空白区。
//   - 中间判定线/时间胶囊（±12px）：优先于当前工具，整条判定线都可抓取；
//   - 左侧小节标尺（x<52）：避开小节线本身（小节线仍保留点击选中 / Ctrl 拖拽拉小节的功能）。
func (a *App) fieldScrubAt(g stageGeom, mx, my float32) bool {
	if my < 48 || mx < 0 || mx > g.fieldW {
		return false
	}
	if mx < fieldRulerW {
		return a.barLineAt(g, mx, my) == 0
	}
	dy := my - g.judgeY
	return dy >= -fieldPlayheadGrabHalf && dy <= fieldPlayheadGrabHalf
}

// beginFieldScrub 按下判定线/标尺：先记录按下位置与当前播放头，不暂停、不修改进度、不放置音符。
func (a *App) beginFieldScrub(my float32) {
	now := a.State.Now
	if a.engine != nil && a.State.Playing {
		now = a.engine.NowMS()
	}
	a.fieldScrub = &fieldScrubState{startY: my, startNow: now}
}

// dragFieldScrub 拖动中更新进度（向上=时间前进，向下=倒带），不触碰谱面音符。
// 位移越过阈值后才真正进入拖拽（此时暂停播放并同步引擎位置），保证松开后按空格从当前位置起播。
func (a *App) dragFieldScrub(g stageGeom, my float32) {
	s := a.fieldScrub
	if s == nil {
		return
	}
	if !s.moving {
		dy := my - s.startY
		if dy > -fieldScrubThreshold && dy < fieldScrubThreshold {
			return
		}
		if a.engine != nil && a.State.Playing {
			s.startNow = a.engine.NowMS()
			a.pauseAtCurrent()
		} else if a.engine != nil {
			s.startNow = a.State.Now
		}
		s.moving = true
		// 阈值外的那段位移也计入进度（不丢弃首次拖动距离）
	}
	px := a.pxPerMs()
	if px <= 0 {
		return
	}
	target := s.startNow + float64(s.startY-my)/px
	a.seekTo(target)
}

// endFieldScrub 结束拖拽；若曾真正拖动则保持当前位置与暂停状态，按空格即从此处继续播放。
func (a *App) endFieldScrub() {
	a.fieldScrub = nil
}
