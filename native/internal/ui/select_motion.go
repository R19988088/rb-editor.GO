package ui

import (
	"rbeditor/internal/render"
)

// ── v3.66：选曲/页面过渡动画公共工具 ────────────────────────────────────────

// selectAdvanceAnim 把 *v 以固定步长 step 推向 target，返回是否发生了变化。
func selectAdvanceAnim(v *float32, target, step float32) bool {
	if v == nil {
		return false
	}
	if *v == target {
		return false
	}
	if *v < target {
		*v += step
		if *v > target {
			*v = target
		}
	} else {
		*v -= step
		if *v < target {
			*v = target
		}
	}
	return true
}

// selectEaseOutCubic 0→1 easeOutCubic（过渡动画标准缓动）。
func selectEaseOutCubic(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	u := 1 - t
	return 1 - u*u*u
}

// startScreenFade 在页面切换（编辑器↔选曲↔演示）时启动一次全屏淡入：新页面立即显示，深蓝遮罩在约 0.22s 内淡出。
func (a *App) startScreenFade() {
	if a == nil {
		return
	}
	a.screenFade = 1
}

// tickScreenFade 推进全屏淡入；返回 true 表示仍需重绘。
func (a *App) tickScreenFade() bool {
	if a == nil || a.screenFade <= 0 {
		return false
	}
	a.screenFade -= 1.0 / 14.0
	if a.screenFade <= 0 {
		a.screenFade = 0
	}
	return true
}

// drawScreenFade 把全屏淡入遮罩画在当前页面之上（easeOutQuad 让黑幕先快速退去再柔和收尾）。
func (a *App) drawScreenFade(c *canvas) {
	if a == nil || c == nil || c.r == nil || a.screenFade <= 0 {
		return
	}
	t := a.screenFade
	if t > 1 {
		t = 1
	}
	// 起始遮罩约 86% 不透明，2 次方衰减到 0；不会像纯黑硬切，更像原版深蓝底色的窗口淡入。
	alpha := t * t * 0.86
	c.r.FillRect(render.Rect{L: 0, T: 0, R: c.w, B: c.h}, rgba(3, 11, 21, alpha))
}
