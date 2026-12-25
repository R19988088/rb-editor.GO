package ui

import (
	"math"

	"rbeditor/internal/render"
)

// v3.53：悠久（6 代 REFLEC BEAT 悠久のリフレシア）开局 READY 字样动画（"ARE YOU / READY?" 金字）。
//
// 依据 RecollectBeat `rbrender/src/renderer/ready.rs`（内置普通对局 READY 字样，60fps，tick 1..110）：
//   - 全屏黑色压暗：dim = min(tick/10,1) × min((110−tick)/15,1)，alpha = floor(dim×178)/255；
//   - 两行各两段：初始字（ready_text_00 / ready_text_02）从 2.0 倍缩放（下限 1.0996）由左 −60px
//     滑入并淡入（age 0..9），随后结尾字（ready_text_01 / ready_text_03）按 UV 从左向右逐渐揭开
//     （age 10..23，14 帧）；age≥24 合成整行（ready_text_all_00 / ready_text_all_01）；
//   - tick 96..110 整行退场（每帧沿 exit_direction 移动 2px 并淡出，exit=clamp(tick−96,0,15)）；
//   - tick 37..84 / 44..91 两行各有一次加法混合的扫光（同一整行图 reveal=age/14、fade=(48−age)/34）。
//
// 时间窗口：官方 READY 在谱面时钟进入 −150 帧之前播完（谱面停顿期，音乐尚未开始）。本编辑器音频
// 提前量固定 1500ms，因此把 READY 放进「演示开始 → 音乐起播前 150ms（1350ms）」的窗口；窗口不足
// 1833ms 时按同一套 110 帧节奏等比压缩（典型 1350ms ≈ 1.36x），窗口不足 400ms（首音符很晚）则不播。

// demoRFReadyAudioLeadMS 是编辑器固定音频提前量（与 project.go 的 1500ms 一致）；音乐在 now=1500 起播。
const demoRFReadyAudioLeadMS = 1500.0

// demoRFReadyEndMS 是 READY 结束时刻（音乐起播前 150ms，对应官方在谱面离开 −150 帧前播完）。
const demoRFReadyEndMS = demoRFReadyAudioLeadMS - 150.0

// demoRFReadyFrames 是官方 READY 场景总帧数（tick 1..110，60fps ≈ 1.833s）。
const demoRFReadyFrames = 110

// demoRFReadyRow 是 ready.rs 中 ROWS 的一行（尺寸取自官方 ready_text_* 逻辑像素，PNG 已去 +2 边距）。
type demoRFReadyRow struct {
	initialAsset string
	endingAsset  string
	joinedAsset  string
	initial      [2]float64 // 初始字中心（768×1360 逻辑坐标）
	ending       [2]float64
	joined       [2]float64
	initialSize  [2]float64
	endingSize   [2]float64
	joinedSize   [2]float64
	start        int     // 该行入场起始 tick
	shine        int     // 扫光起始 tick
	exitDir      float64 // 退场方向（每帧 2px）
}

// demoRFReadyRows 是官方 ready.rs ROWS 的逐字段复刻（行 0 = "ARE YOU"，行 1 = "READY?"）。
var demoRFReadyRows = [2]demoRFReadyRow{
	{
		initialAsset: "rf/ready_text_00", endingAsset: "rf/ready_text_01", joinedAsset: "rf/ready_text_all_00",
		initial: [2]float64{212, 601}, ending: [2]float64{426, 620}, joined: [2]float64{343, 601},
		initialSize: [2]float64{184, 150}, endingSize: [2]float64{274, 58}, joinedSize: [2]float64{442, 150},
		start: 12, shine: 37, exitDir: -1,
	},
	{
		initialAsset: "rf/ready_text_02", endingAsset: "rf/ready_text_03", joinedAsset: "rf/ready_text_all_01",
		initial: [2]float64{364, 694}, ending: [2]float64{534, 706}, joined: [2]float64{468, 694},
		initialSize: [2]float64{158, 102}, endingSize: [2]float64{226, 64}, joinedSize: [2]float64{360, 102},
		start: 20, shine: 44, exitDir: 1,
	},
}

// demoRFReadyWindow 返回本次演奏 READY 的起止时刻（ms）；ok=false 表示不播（非演奏开始段或窗口太短）。
func demoRFReadyWindow(d *demoState) (startMS, endMS float64, ok bool) {
	if d == nil || !d.active || !d.isReflesia() {
		return 0, 0, false
	}
	if d.phase != demoPlaying && d.phase != demoPaused {
		return 0, 0, false
	}
	startMS = d.startMS
	if startMS < 0 {
		startMS = 0
	}
	endMS = demoRFReadyEndMS
	// 至少留 400ms 窗口才播；窗口充足（≥ 1833ms）时保持官方 1x 节奏并贴齐结束时刻。
	if endMS-startMS < 400 {
		return 0, 0, false
	}
	if full := demoRFReadyFrames * 1000.0 / 60.0; endMS-startMS >= full {
		startMS = endMS - full
	}
	return startMS, endMS, true
}

// demoRFReadyTickAt 把当前时刻映射到官方 READY 帧号 1..110（窗口内线性映射，支持压缩）。
func demoRFReadyTickAt(startMS, endMS, now float64) (int, bool) {
	if endMS <= startMS || now < startMS || now > endMS {
		return 0, false
	}
	tick := 1 + int((now-startMS)/(endMS-startMS)*float64(demoRFReadyFrames-1))
	if tick < 1 {
		tick = 1
	}
	if tick > demoRFReadyFrames {
		tick = demoRFReadyFrames
	}
	return tick, true
}

// demoRFReadyDim 是官方全屏压暗 alpha（0..178/255）。
func demoRFReadyDim(tick int) float32 {
	if tick < 1 || tick > demoRFReadyFrames {
		return 0
	}
	dim := math.Min(float64(tick)/10.0, 1) * math.Min(float64(demoRFReadyFrames-tick)/15.0, 1)
	return float32(math.Floor(dim*178.0)) / 255.0
}

// drawDemoRfReady6 画开局 READY 字样（仅悠久皮肤；压在音符/特效之上、街机框体之下，对齐官方 frame.rs 顺序）。
func (a *App) drawDemoRfReady6(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || c == nil || c.r == nil || !d.isReflesia() || d.skipReady {
		return
	}
	startMS, endMS, ok := demoRFReadyWindow(d)
	if !ok {
		return
	}
	tick, ok := demoRFReadyTickAt(startMS, endMS, d.now)
	if !ok {
		return
	}
	v := L.courtR
	if !v.valid() {
		return
	}
	h := demoRfHud6{ox: float64(v.boxL), oy: float64(v.boxT), s: float64(v.rfUnit())}

	// 1) 全屏压暗（只压对局场 768×1360，不压编辑器外框/顶栏）
	if dim := demoRFReadyDim(tick); dim > 0 {
		c.r.FillRect(rect(h.x(0), h.y(0), float32(demoRFW*h.s), float32(demoRFH*h.s)), rgba(0, 0, 0, dim))
	}

	// cropDraw 按官方 ready.rs Letters::draw：几何与 UV 一起裁剪——左缘固定、宽度按 reveal 展开。
	cropDraw := func(asset string, center [2]float64, size [2]float64, reveal, alpha float32, add bool) {
		if reveal <= 0 || alpha <= 0 || !c.r.HasImage(asset) {
			return
		}
		w := float32(size[0]) * float32(h.s)
		hh := float32(size[1]) * float32(h.s)
		left := h.x(center[0] - size[0]/2)
		top := h.y(center[1] - size[1]/2)
		clipW := w * reveal
		if clipW <= 0 {
			return
		}
		c.r.PushClip(render.Rect{L: left, T: top, R: left + clipW, B: top + hh})
		rc := rect(left, top, w, hh)
		if add {
			c.r.SetAdditive(true)
			c.r.DrawImageOpacity(asset, rc, alpha)
			c.r.SetAdditive(false)
		} else if alpha < 0.999 {
			c.r.DrawImageOpacity(asset, rc, alpha)
		} else {
			c.r.DrawImage(asset, rc)
		}
		c.r.PopClip()
	}

	exit := float32(demoClampInt(tick-96, 0, 15))
	for _, row := range demoRFReadyRows {
		age := tick - row.start
		if age < 0 {
			continue
		}
		if age < 24 {
			enter := math.Min(float64(age)/10.0, 1)
			scale := math.Max(2-enter, 1.0996094)
			initial := [2]float64{row.initial[0] - 60*(1-enter), row.initial[1]}
			cropDraw(row.initialAsset, initial,
				[2]float64{row.initialSize[0] * scale, row.initialSize[1] * scale},
				1, float32(enter), false)
			reveal := float32(demoClamp01(float64(age-10) / 14.0))
			cropDraw(row.endingAsset, row.ending, row.endingSize, reveal, 1, false)
		} else {
			joined := [2]float64{row.joined[0] + row.exitDir*2*float64(exit), row.joined[1]}
			cropDraw(row.joinedAsset, joined, row.joinedSize, 1, 1-exit/15.0, false)
		}
	}
	// 2) 两行扫光（加法混合，同整行图，从左向右揭开再淡出）
	for _, row := range demoRFReadyRows {
		age := tick - row.shine
		if age < 1 || age >= 48 {
			continue
		}
		reveal := float32(math.Min(float64(age)/14.0, 1))
		fade := float32(math.Min(float64(48-age)/34.0, 1))
		cropDraw(row.joinedAsset, row.joined, row.joinedSize, reveal, fade, true)
	}
}
