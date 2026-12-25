package ui

import (
	"math"

	"rbeditor/internal/chart"
)

// v3.68：RBFF v20 BigBang（大音符）命中「振動エフェクト」按悠久官方 animation/swing.rs 重做。
//
// 官方核对（RecollectBeat crates/rbrender/src/animation/swing.rs）：
//   - 命中后并不是整个场景做正弦平移，而是 HUD 的 10 个子元素（分数/连击/血条/达成率等）
//     沿水平方向播放一条 60fps、32 步的预烘焙曲线 BUILTIN_X；
//   - HARD 布局的 reflesia_life_gauge_line 使用单独一条 BUILTIN_BAR_X（与 BUILTIN_X 仅
//     中后段差 0.35~0.95px，末尾 381.75 vs 381.55）；
//   - 只在本地玩家命中 BigBang 时触发；tick<0 或 tick>=32 回到 rest=384（即偏移 0）。
//
// 因此本文件不再提供整屏/场地平移，只提供 HUD 水平位移曲线；场地、判定线、音符与街机框体
// 保持固定，HUD 整体随曲线左右晃动（最远 −40px @ tick4，最大 +36px @ tick11，约 0.53 秒）。
const demoHudSwingFrames = 32

// BUILTIN_X：36 个采样，有效切片从 index 4 开始（tick 0..31）。
var demoHudSwingX = [36]float32{
	384, 384, 384, 384, 384,
	373.65, 363.35, 353.05, 344.0, 354.85,
	365.7, 376.55, 387.4, 398.25, 409.1,
	420.0, 411.65, 402.95, 394.2, 385.45,
	376.7, 368.0, 372.5, 377.6, 382.7,
	387.8, 392.9, 398.0, 393.45, 388.85,
	384.2, 379.6, 375.0, 376.7, 379.1,
	381.55,
}

// BUILTIN_BAR_X：HARD 对向血条 reflesia_life_gauge_line 专用 36 帧曲线。
var demoHudSwingBarX = [36]float32{
	384, 384, 384, 384, 384,
	374.0, 364.0, 354.0, 344.0, 354.85,
	365.7, 376.55, 387.4, 398.25, 409.1,
	420.0, 411.3, 402.65, 394.0, 385.3,
	376.65, 368.0, 373.0, 378.0, 383.0,
	388.0, 393.0, 398.0, 393.35, 388.75,
	384.2, 379.6, 375.0, 377.25, 379.5,
	381.75,
}

// demoHudSwingOffset 返回 BigBang 命中后第 tick 帧的 HUD 水平偏移（逻辑像素，0 为静止）。
// bar=true 时使用 HARD 血条专用曲线；tick<0 或 >=32 返回 0。
func demoHudSwingOffset(tick int, bar bool) float32 {
	if tick < 0 || tick >= demoHudSwingFrames {
		return 0
	}
	xs := &demoHudSwingX
	if bar {
		xs = &demoHudSwingBarX
	}
	return xs[4+tick] - 384.0
}

// demoHudSwingTick 根据演示状态计算当前 BigBang 晃动帧号（60fps，真实 animT 计时，不随倍速缩放）。
// 未触发 / 暂停 / 结束 / 超出 32 帧时返回 -1（静止）。
func demoHudSwingTick(d *demoState) int {
	if d == nil || d.phase != demoPlaying || d.shakeT < 0 {
		return -1
	}
	age := d.animT - d.shakeT
	if age < 0 {
		return -1
	}
	tick := int(math.Floor(age*60.0 + 1e-9))
	if tick < 0 || tick >= demoHudSwingFrames {
		return -1
	}
	return tick
}

// demoHudSwingNow 返回当前帧 HUD 普通元素与 HARD 血条各自的水平偏移（逻辑像素）。
func (a *App) demoHudSwingNow() (dx, dxBar float32) {
	tick := demoHudSwingTick(a.demo)
	return demoHudSwingOffset(tick, false), demoHudSwingOffset(tick, true)
}

// demoLocalSide 返回本地玩家侧（单人默认红侧；谱面只有蓝侧时取蓝侧）。
func demoLocalSide(d *demoState) chart.Side {
	if d != nil && !d.hasRed && d.hasBlue {
		return chart.SideBlue
	}
	return chart.SideRed
}
