package ui

import "math"

// v3.26：RBFF v20 BigBang（大音符）命中独有视觉特效——画面震动（振動エフェクト）。
//
// 官方口径（REFLEC BEAT 悠久のリフレシア，BigBang Object）：
//   - 「叩くと大きいショット音と共に画面が揺れるエフェクトが起きる」
//   - 「叩くと爆発音とともに画面が揺れてめっちゃ見づらくなる」
//   - 「ド派手なサウンドとビジュアルエフェクト」
//   - 振动特效可在自定义设置里 ON/OFF（部分街机录制视频会主动关闭/后期去掉画面抖动）
//
// 二进制核对（v3.26）：旧 IPA ValangaReflesia / APK official_skin 只有 8 张 BigBang/Switch
// 音符贴图，v1.2.0 libandroid_platform.so 的场景里 BigBang 命中与普通音符共用
// hitExplosion(13) + backWallBurst(19)，没有专属 shader 分支；IPA 旧引擎 libvalanga 也没有
// BigBang 命中 hook。v3.27 用户提供 6 代官方 note 素材包（6代note参考用.7z）后补齐了官方
// 命中贴图：ef_jc_bigbang_{00..02}（大）/ ef_jc_bigbang_s_{00..02}（小）3 帧胶囊描边闪光、
// ef_jc_bigbang_or 橙色径向爆闪（见 demo_rf.go drawDemoBigBangHitFx），与震屏叠加播放。
//
// 实现方式：命中瞬间起在 demoBigBangShakeLife 秒内给「游戏场景」叠加一个快速衰减的平移，
// 范围包括场地、判定线、命中特效与游戏内 HUD；v3.33 起音符本体（drawDemoObjects）不参与抖动，
// 编辑器外框、顶栏、进度条、暂停面板、右侧按钮面板也不移动（不改变布局、点击区域与任何逻辑坐标）。
const (
	demoBigBangShakeLife  = 0.56  // 震屏时长（秒；animT 为真实时间，不随演示倍速缩放）
	demoBigBangShakeHzX   = 27.0  // 横向抖动频率（约每 2 帧反向一次，60fps 下呈密集抖动）
	demoBigBangShakeHzY   = 33.0  // 纵向抖动频率（与横向不同频，避免规则圆周晃）
	demoBigBangShakeScale = 0.022 // 峰值幅度 = min(窗口宽, 窗口高) × 0.022（800px 高约 18px）
	demoBigBangShakeDecay = 1.6   // 包络指数：amp·(1−u)^1.6，起手最猛、后半快速收敛
)

// demoBigBangShakeOffset 返回 BigBang 命中后 age 秒时的画面平移（CSS 像素）。
// age < 0 或 age ≥ 震动时长时返回 (0,0)；起点为 0，随后迅速到达峰值并衰减。
func demoBigBangShakeOffset(age float64, amp float32) (dx, dy float32) {
	if amp <= 0 || age < 0 || age >= demoBigBangShakeLife {
		return 0, 0
	}
	u := age / demoBigBangShakeLife
	env := math.Pow(1-u, demoBigBangShakeDecay)
	dx = float32(float64(amp) * env * math.Sin(2*math.Pi*demoBigBangShakeHzX*age))
	dy = float32(float64(amp) * 0.78 * env * math.Sin(2*math.Pi*demoBigBangShakeHzY*age))
	return dx, dy
}

// demoBigBangShakeAmp 是当前窗口尺寸下的震屏峰值幅度（CSS 像素）。
func demoBigBangShakeAmp(c *canvas) float32 {
	if c == nil {
		return 0
	}
	m := c.w
	if c.h < m {
		m = c.h
	}
	if m <= 0 {
		return 0
	}
	return m * demoBigBangShakeScale
}

// demoBigBangShakeOffsetNow 返回当前演示状态在 animT 时刻的震屏偏移。
// 暂停 / 完成 / 未触发时恒为 (0,0)，保证暂停遮罩和结算卡片稳定。
func (a *App) demoBigBangShakeOffsetNow(c *canvas) (float32, float32) {
	d := a.demo
	if d == nil || d.phase != demoPlaying || d.shakeT < 0 {
		return 0, 0
	}
	return demoBigBangShakeOffset(d.animT-d.shakeT, demoBigBangShakeAmp(c))
}
