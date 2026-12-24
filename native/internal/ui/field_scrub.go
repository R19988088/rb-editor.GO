package ui

// 编辑器中间进度直接拖拽（v3.56）：
//   - 可抓取区域：场地中间红色判定线/时间胶囊上下 ±12px（贯穿轨道的整条横线），
//     以及左侧小节标尺（x < 52，显示 3/4/5… 小节号的那一列）。
//   - 拖拽只改播放头进度，绝不会触发当前工具（如音符工具）发布/放置音符；
//     竖直拖动超过阈值后暂停并实时 seek（上=前进、下=倒退），按下未拖则什么也不改。
//   - 松开后保持暂停在当前位置；此时按空格 → togglePlay → engine.Play() 从当前位置继续，
//     不再从头开始（原来拖拽被当成放音符、按空格暂停回到本次起播点 0）。

type fieldScrubState struct {
	startY   float32 // 位移基准（设计坐标 y）
	startNow float64 // 基准时刻（ms）
	moving   bool    // 已越过阈值、真正开始拖拽进度
}

const (
	fieldPlayheadGrabHalf = 12 // 判定线/时间胶囊抓取半径（设计像素）
	fieldRulerW           = 52 // 左侧小节标尺宽度（与 drawField ruler 一致）
	fieldScrubThreshold   = 3  // 竖直拖动多少像素后算拖拽进度（防误触）
)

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
			a.engine.Pause()
			a.State.Playing = false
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
