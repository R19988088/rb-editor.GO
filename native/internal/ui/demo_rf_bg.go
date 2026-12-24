package ui

import (
	"math"

	"rbeditor/internal/render"
)

// v3.55：悠久（6 代）官方动态背景 —— 严格按 `gmbg_00.anim.json` 的 `gmbg_00` 场景还原。
//
// 依据 RecollectBeat `rbrender/src/renderer/background_cache.rs`（BackgroundMovie：Role::Background
// → archive `gmbg_00` scene `gmbg_00`；背景层以 stage_tick 播放，整幅动画纹理再乘
// `background_alpha_percent` 淡入）与 `frame.rs`（黑底在动画层下，淡入 100 帧）。
// 用 dump_scene.exe 导出 `gmbg_00.anim.json` `gmbg_00`（240 帧 @60fps）实测：
//   - 3 层 `gmbg_00` 星空瓦片首尾相接，每片逻辑尺寸 768×1228；tick 0 时瓦片顶边 y=133
//     （相邻片 −1095 / −2323 无缝拼接）；
//   - 每帧整体向下滚动 1228/240≈5.1167px（240 帧 = 一个瓦片高度，循环无缝）；
//   - 顶层 `bg_cover`（386×366 RGBA 黑色渐变压暗）固定绘制在逻辑区域 x=0..768、
//     y=777.87..1360.1（768×582.3），盖在星空之上。
// 之前的 v3.29 自绘星云/极光/星点为近似效果，本版换回官方原版瓦片滚动 + bg_cover 渐变。

const (
	demoRFBgTileW     = 768.0  // 瓦片逻辑宽（= 场地宽）
	demoRFBgTileH     = 1228.0 // 瓦片逻辑高（PNG = geo + 2px 边）
	demoRFBgFrames    = 240    // 一轮循环帧数（60fps → 4s 滚动一整片）
	demoRFBgStartY    = 133.0  // tick 0 时可见主瓦片顶边 y
	demoRFBgCoverY    = 777.87 // bg_cover 顶边 y
	demoRFBgCoverH    = 582.3  // bg_cover 高（底边 1360.17）
	demoRFBgFadeTicks = 100    // 开场淡入帧数（background_alpha_percent 1..100）
)

// demoRFBgFade 返回开场背景淡入透明度：官方 stage_tick 0..99 → 1/100..100/100，之后恒为 1。
func demoRFBgFade(t float64) float32 {
	if t < 0 {
		return 0.01
	}
	tick := int(math.Floor(t * 60.0))
	if tick >= demoRFBgFadeTicks-1 {
		return 1
	}
	if tick < 0 {
		tick = 0
	}
	return float32(tick+1) / float32(demoRFBgFadeTicks)
}

// demoRFBgScrollY 返回当前时刻主瓦片顶边（tick 0 的 y=133 再叠加循环滚动量 0..1228）。
func demoRFBgScrollY(t float64) float64 {
	tick := t * 60.0
	if tick < 0 {
		tick = 0
	}
	phase := math.Mod(tick, demoRFBgFrames)
	if phase < 0 {
		phase += demoRFBgFrames
	}
	return demoRFBgStartY + phase*(demoRFBgTileH/demoRFBgFrames)
}

// demoRFBgTileRects 返回覆盖 box 的两片星空瓦片屏幕矩形（上下相邻，无缝拼接）。
func demoRFBgTileRects(box render.Rect, t float64) [2]render.Rect {
	bw := box.R - box.L
	if bw <= 0 {
		return [2]render.Rect{}
	}
	unit := bw / demoRFBgTileW
	y0 := float32(demoRFBgScrollY(t)) * unit
	top := box.T
	rectAt := func(yl float32) render.Rect {
		return render.Rect{L: box.L, T: top + yl, R: box.R, B: top + yl + float32(demoRFBgTileH)*unit}
	}
	return [2]render.Rect{rectAt(y0 - float32(demoRFBgTileH)*unit), rectAt(y0)}
}

// demoRFBgCoverRect 返回底层黑色渐变遮罩 bg_cover 的屏幕矩形（固定，不随瓦片滚动）。
func demoRFBgCoverRect(box render.Rect) render.Rect {
	bw := box.R - box.L
	if bw <= 0 {
		return render.Rect{}
	}
	unit := bw / demoRFBgTileW
	return render.Rect{
		L: box.L,
		T: box.T + float32(demoRFBgCoverY)*unit,
		R: box.R,
		B: box.T + float32(demoRFBgCoverY+demoRFBgCoverH)*unit,
	}
}

// drawDemoRFAnimatedBackground 在 box 内绘制 6 代官方星空滚动背景。
// 调用前场地 box 裁剪已由 drawDemoCourt 压栈；t 为演示动画时钟（秒，暂停冻结）。
func (a *App) drawDemoRFAnimatedBackground(c *canvas, box render.Rect, t float64) bool {
	if c == nil || c.r == nil || !c.r.HasImage("rf/gmbg_00") {
		return false
	}
	bw, bh := box.R-box.L, box.B-box.T
	if bw <= 0 || bh <= 0 {
		return false
	}
	fade := demoRFBgFade(t)
	// 1) 官方在动画层下先垫一整块黑底，再按 alpha 淡入动画背景。
	c.r.FillRect(box, rgba(0, 0, 0, 1))
	tiles := demoRFBgTileRects(box, t)
	for _, r := range tiles {
		if fade < 0.999 {
			c.r.DrawImageOpacity("rf/gmbg_00", r, fade)
		} else {
			c.r.DrawImage("rf/gmbg_00", r)
		}
	}
	// 2) 官方 bg_cover：顶部全透、向下渐黑（底边 255），固定盖在场地底部。
	if c.r.HasImage("rfui/gmbg_bg_cover") {
		cr := demoRFBgCoverRect(box)
		if fade < 0.999 {
			c.r.DrawImageOpacity("rfui/gmbg_bg_cover", cr, fade)
		} else {
			c.r.DrawImage("rfui/gmbg_bg_cover", cr)
		}
	}
	return true
}
