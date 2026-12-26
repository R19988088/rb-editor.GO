package ui

import (
	"fmt"

	"rbeditor/internal/render"
)

// v3.52：悠久（6 代 REFLEC BEAT 悠久のリフレシア）官方街机框体 UI（gmframe_00..05 的 gmframe 场景）。
//
// 依据 RecollectBeat：`rbrender/src/renderer/scene_instances`（frame_style 选 gmframe_00..05，
// 以 stage_tick 播 `gmframe` 场景，画面原点 (x−15, y)）、`animation/stage_frame.rs`（运行时贴图替换：
// frame_round_03→frame_round_00、frame_dif_b→按难度 b/m/h/wh、player_you/rival 与 orb_* 按红蓝侧）、
// 以及用 dump_scene.exe dump 出的 gmframe_00.anim.json `gmframe` 场景（798×1360、60fps、112 帧循环：
// timer_eff_00..55 每张贴图停 2 帧）。
//
// 框体覆盖在场地/音符/特效/HUD 之上（官方 frame.rs：frame 最后画），把 768×1360 对局场包进
// 798×1360 的街机木框：顶部 174px 的 ROUND / DIFFICULTY 铭牌（中央金色曲名牌）、底部 232px 的
// 双人名牌 + VS 徽章（两侧透明窗口露出场地）、左右 15px 木质立柱。
const (
	demoRFFrameW           = 798.0
	demoRFFrameH           = 1360.0
	demoRFFrameMarginX     = 15.0 // (798 − 768) / 2：框体相对场地左右各宽出 15 逻辑像素
	demoRFFrameTimerFrames = 112  // timer_eff 00..55 × 每张 2 帧
	demoRFFrameStyle       = 5    // v3.77：默认 gmframe_05（深紫框体 + 紫色曲名牌/宝珠，对照官方 6 代演奏画面）
	demoRFFrameStyleCount  = 6    // v3.54：官方 6 种街机框体风格 gmframe_00..05
)

// demoRFFrameStyleNorm 把框体风格编号规整到 0..5（越界回落到官方默认 00）。
func demoRFFrameStyleNorm(s int) int {
	s %= demoRFFrameStyleCount
	if s < 0 {
		s += demoRFFrameStyleCount
	}
	return s
}

// demoRFFrameStyleLabel 是右侧切换按钮文案（如「框体 1/6」）。
func demoRFFrameStyleLabel(s int) string {
	return fmt.Sprintf("框体 %d/%d", demoRFFrameStyleNorm(s)+1, demoRFFrameStyleCount)
}

// cycleDemoFrameStyle 顺次切换悠久街机框体风格（0→1→…→5→0），立即生效不打断播放。
func (a *App) cycleDemoFrameStyle() {
	a.demoFrameStyle = demoRFFrameStyleNorm(a.demoFrameStyle + 1)
	if a.demoSE != nil {
		// 框体切换按钮只在悠久皮肤显示，播 6 代原版 tab 音而不是经典 se_tab。
		a.demoSE.PlayR6("sys_tab_change", 0.30)
	}
}

// gmframe 场景层类别（用于按难度 / 红蓝侧 / 帧号替换贴图名）。
const (
	demoRFFrameFixed = iota
	demoRFFrameTimer
	demoRFFrameDiff
	demoRFFrameOrbYou
	demoRFFrameOrbRival
	demoRFFramePlayerYou
	demoRFFramePlayerRival
)

// demoRFFrameLayer 是 gmframe 场景里的一个图层（官方 768×1360 坐标；贴图名用场景内原名）。
type demoRFFrameLayer struct {
	kind       uint8
	name       string
	x, y, w, h float32
	alpha      float32
	add        bool // blend=8（加法混合）
}

// demoRFFrameLayers 是 gmframe 场景的 10 个可见贴图层（按 dump 顺序，tex=None 的纯色占位层跳过）。
var demoRFFrameLayers = [...]demoRFFrameLayer{
	{demoRFFrameFixed, "frame_down", 0, 1128, 798, 232, 1, false},
	{demoRFFrameTimer, "timer_eff_00", 369.1, 1262.6, 59.8, 59.8, 1, true},
	{demoRFFrameFixed, "vs_text", 367, 1270, 62, 48, 0.298, true},
	{demoRFFrameOrbYou, "orb_red", 344, 1284, 20, 20, 1, false},
	{demoRFFrameOrbRival, "orb_red", 436, 1284, 20, 20, 1, false},
	{demoRFFramePlayerYou, "player_you_red", 20, 1226, 210, 18, 1, false},
	{demoRFFramePlayerRival, "player_rival_red", 569, 1226, 210, 18, 1, false},
	{demoRFFrameFixed, "frame_up", 0, 0, 798, 174, 1, false},
	{demoRFFrameDiff, "frame_dif_b", 661, 21, 106, 40, 1, false},
	{demoRFFrameFixed, "frame_round_00", 28, 21, 110, 40, 1, false}, // 场景原为占位 frame_round_03，官方替换为 00
}

// demoRFFrameDiffLetter 把难度映射到框体难度徽章后缀：Basic b / Medium m / Hard h / 其它 wh。
func demoRFFrameDiffLetter(diff string) string {
	switch diff {
	case "Basic":
		return "b"
	case "Medium":
		return "m"
	case "Hard":
		return "h"
	default:
		return "wh"
	}
}

// demoRFFrameTex 按官方 stage_frame 替换规则返回图层实际贴图名（不含 rfui/gmframeXX_ 前缀）。
func demoRFFrameTex(l demoRFFrameLayer, diff, localCol, rivalCol string, tick int) string {
	switch l.kind {
	case demoRFFrameTimer:
		if tick < 0 {
			tick = -tick
		}
		return fmt.Sprintf("timer_eff_%02d", (tick%demoRFFrameTimerFrames)/2)
	case demoRFFrameDiff:
		return "frame_dif_" + demoRFFrameDiffLetter(diff)
	case demoRFFrameOrbYou, demoRFFramePlayerYou:
		return fmt.Sprintf("%s_%s", l.name[:len(l.name)-4], localCol) // orb_red / player_you_red → *_<col>
	case demoRFFrameOrbRival, demoRFFramePlayerRival:
		return fmt.Sprintf("%s_%s", l.name[:len(l.name)-4], rivalCol)
	default:
		return l.name
	}
}

// demoRFFrameTick 是框体动画帧号（60fps，与 chart 时钟对齐；timer_eff 112 帧循环）。
func demoRFFrameTick(nowMS float64) int {
	return int(nowMS * 60.0 / 1000.0)
}

// demoRFFrameOrigin 返回 798×1360 框体左上角的屏幕像素坐标与单位比例（与 768×1360 场地 center 对齐）。
func demoRFFrameOrigin(v demoCourtView) (ox, oy, unit float64, ok bool) {
	if !v.valid() || !v.reflesia {
		return 0, 0, 0, false
	}
	unit = float64(v.rfUnit())
	ox = float64(v.boxL) - demoRFFrameMarginX*unit
	oy = float64(v.boxT)
	return ox, oy, unit, true
}

// drawDemoRfFrame6 画 6 代官方街机框体 overlay（仅悠久皮肤；经典皮肤不受影响）。
func (a *App) drawDemoRfFrame6(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || c == nil || c.r == nil || !d.active || !d.isReflesia() {
		return
	}
	ox, oy, unit, ok := demoRFFrameOrigin(L.courtR)
	if !ok {
		return
	}
	// v3.77：对照官方截图，YOU 在左用蓝色、RIVAL 在右用红色。
	localCol, rivalCol := "blue", "red"
	tick := demoRFFrameTick(d.now)
	style := demoRFFrameStyleNorm(a.demoFrameStyle)
	// v3.61：头像窗位于 frame_down 之下（官方 characard_s_you/rival 槽在 frame_down 之前绘制）。
	a.drawDemoRfAvatars6(c, ox, oy, unit)
	for _, q := range demoRFFrameLayers {
		asset := fmt.Sprintf("rfui/gmframe%02d_%s", style, demoRFFrameTex(q, d.diff, localCol, rivalCol, tick))
		if !c.r.HasImage(asset) {
			continue
		}
		rc := rect(
			float32(ox+float64(q.x)*unit), float32(oy+float64(q.y)*unit),
			q.w*float32(unit), q.h*float32(unit),
		)
		if q.add {
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity(asset, rc, q.alpha)
			c.r.SetAdditive(false)
		} else if q.alpha < 0.999 {
			c.r.DrawImageOpacity(asset, rc, q.alpha)
		} else {
			c.r.DrawImage(asset, rc)
		}
	}
	a.drawDemoRfFrameTitle6(c, ox, oy, unit)
	a.drawDemoRfNames6(c, ox, oy, unit)
}

// demoRFTitleStyle 是框体顶部金色铭牌内曲名的文本样式（v3.81：使用文渊宋体）。
func demoRFTitleStyle(c *canvas, size float32, titleHex uint32) render.TextStyle {
	st := c.textStyle(size, 700, render.Hex(titleHex))
	st.Family = fontSerif
	st.Align = 1
	st.VAlign = 1
	return st
}

// drawDemoRfFrameTitle6 在框体顶部金色铭牌内绘制曲名（官方由引擎字体绘制，曲名区域约 x=200..598, y=22..66）。
func (a *App) drawDemoRfFrameTitle6(c *canvas, ox, oy, unit float64) {
	d := a.demo
	if d == nil || d.title == "" {
		return
	}
	plaque := render.Rect{
		L: float32(ox + 204*unit), T: float32(oy + 22*unit),
		R: float32(ox + 594*unit), B: float32(oy + 66*unit),
	}
	size := float32(23 * unit)
	titleHex := uint32(0x4a2a0c)
	if demoRFFrameStyleNorm(a.demoFrameStyle) == 5 {
		titleHex = 0xfff1fb // gmframe05 紫色曲名牌上用亮色字
	}
	st := demoRFTitleStyle(c, size, titleHex)
	if w := c.measure(d.title, st); w > plaque.R-plaque.L-8 {
		if w > 0 {
			size *= (plaque.R - plaque.L - 8) / w
			st = demoRFTitleStyle(c, size, titleHex)
		}
	}
	c.r.PushClip(plaque)
	c.text(d.title, plaque, st)
	c.r.PopClip()
}
