package ui

import (
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
)

// transportGeom 是底部播放条的共享几何（绘制与命中测试共用，保证像素级一致）。
type transportGeom struct {
	playX, playY, playW float32
	barX, barY, barW    float32
	barH                float32
	time1X, time2X      float32
	timeW               float32
	seekX, seekY, seekW float32
	// 倍速步进控件：− [数值] ＋（步进 0.1，范围 0.1~1.0）
	rateX, rateY       float32
	rateDecX, rateValX float32
	rateIncX           float32
	rateBtnW, rateBtnH float32
	rateValW, rateW    float32
	centerY            float32
	contentTop         float32
	left               float32
}

func (a *App) transportGeom(c *canvas, g stageGeom) transportGeom {
	var t transportGeom
	t.contentTop = g.transportY + c.bw + 8
	const contentH float32 = 30
	t.centerY = t.contentTop + contentH/2
	t.left = g.stageX + 18
	avail := g.stageW - 36

	lhMono11 := c.monoLH(11)
	barTxtW := c.measure("#1", c.monoStyle(11, 400, render.Hex(0xa8c4e6)))
	t.barW = barTxtW + 12
	t.barH = lhMono11 + 2
	t.timeW = 62
	const rateBtnW float32 = 22
	const rateGap float32 = 5
	const rateValW float32 = 46
	t.rateBtnW, t.rateBtnH = rateBtnW, 22
	t.rateValW = rateValW
	t.rateW = rateBtnW + rateGap + rateValW + rateGap + rateBtnW
	// 「延迟」已移到右侧栏「偏移补偿」，播放条不再占位，进度条吃满剩余宽度
	fixed := 30 + (8 + t.barW) + t.timeW + t.timeW + t.rateW
	const gaps = 12 * 4
	t.seekW = avail - fixed - gaps - 4
	if t.seekW < 20 {
		t.seekW = 20
	}

	x := t.left
	t.playW = 30
	t.playX, t.playY = x, t.centerY-15
	x += 30 + 12
	t.barX = x + 8
	t.barY = t.centerY - t.barH/2
	x = t.barX + t.barW + 12
	t.time1X = x
	x += t.timeW + 12
	t.seekX = x + 2
	t.seekY = t.centerY - 8
	x = t.seekX + t.seekW + 2 + 12
	t.time2X = x
	x += t.timeW + 12
	t.rateX = x
	t.rateY = t.centerY - t.rateBtnH/2
	t.rateDecX = x
	t.rateValX = x + rateBtnW + rateGap
	t.rateIncX = t.rateValX + rateValW + rateGap
	return t
}

func (a *App) transportRect() (stageGeom, transportGeom, *canvas) {
	c := newCanvas(a, a.r)
	g := a.stageLayout(c)
	return g, a.transportGeom(c, g), c
}

// ── 播放 / 倍速 / 跳转 ──────────────────────────────────────────────────

// pauseAtCurrent 暂停播放并把播放头停在当前位置（编辑器语义：空格播放→暂停→再播都从停下的地方继续）。
// Engine.Pause 沿用上游「暂停回到本次起播点」语义，因此暂停后再 Seek(pos) 把位置钉在暂停时刻。
func (a *App) pauseAtCurrent() {
	if a.engine == nil {
		a.State.Playing = false
		return
	}
	pos := a.engine.NowMS()
	a.engine.Pause()
	a.engine.Seek(pos)
	a.State.Playing = a.engine.State().Playing
	a.State.Now = a.engine.NowMS()
}

// togglePlay 空格 / 底部播放按钮：从界面当前停住的播放头继续。
// 播放前显式把引擎 Seek 到 State.Now，忽略引擎内部可能独立记录的旧进度/起播点。
func (a *App) togglePlay() {
	if a.engine == nil || !a.State.HasAudio {
		// 对应上游 onKey Space 的 `if (bufferRef.current)` 与 play() 的无 buffer 直接返回
		return
	}
	st := a.engine.State()
	if st.Playing {
		a.pauseAtCurrent()
		return
	}
	a.State.Now = a.clampNowMS(a.State.Now)
	a.engine.SetNotes(a.currentNotes())
	a.engine.Seek(a.State.Now)
	a.engine.Play()
	st = a.engine.State()
	a.State.Playing = st.Playing
	if st.Playing {
		a.State.Now = a.engine.NowMS()
	}
}

// 倍速步进常量：0.1~1.0，每次点击 ±0.1（用整数「十分位」计算，避免浮点累计漂移）。
const (
	rateMinTenths = 1
	rateMaxTenths = 10
)

func rateTenths(r float64) int {
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return rateMaxTenths
	}
	t := int(math.Round(r * 10))
	if t < rateMinTenths {
		t = rateMinTenths
	}
	if t > rateMaxTenths {
		t = rateMaxTenths
	}
	return t
}

// setRateTenths 设置播放倍速（钳到 0.1~1.0），并同步到音频引擎。
func (a *App) setRateTenths(t int) {
	if t < rateMinTenths {
		t = rateMinTenths
	}
	if t > rateMaxTenths {
		t = rateMaxTenths
	}
	next := float64(t) / 10
	if a.State.Rate == next {
		return
	}
	a.State.Rate = next
	if a.engine != nil {
		a.engine.SetRate(next)
	}
}

// stepRate 点击 − / ＋：每次改变 0.1，范围 0.1~1.0。
func (a *App) stepRate(delta int) {
	a.setRateTenths(rateTenths(a.State.Rate) + delta)
}

// changeDelay 延迟设置（取整毫秒，不设范围限制；播放中由引擎 160ms 防抖 resync）。
// 偏移补偿也是有效 offset 的一部分：修改时同样保持音频显示/播放位置不动，只移动谱面黄线/音符。
func (a *App) changeDelay(v float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	old := math.Round(a.State.Delay)
	next := math.Round(v)
	a.State.Delay = next
	delta := next - old
	if delta != 0 && a.State.HasAudio {
		a.State.Now = a.clampNowMS(a.State.Now - delta)
	}
	if a.engine != nil {
		a.engine.SetDelay(int(next))
		if delta != 0 && a.State.HasAudio {
			a.engine.Seek(a.State.Now)
			a.State.Playing = a.engine.State().Playing
			a.State.Now = a.engine.NowMS()
		}
	}
}

func (a *App) seekTo(ms float64) {
	lo := a.minNowMS()
	if ms < lo {
		ms = lo
	}
	maxV := math.Max(a.State.Duration, 1)
	if ms > maxV {
		ms = maxV
	}
	if a.engine != nil {
		a.engine.Seek(ms)
		a.State.Playing = a.engine.State().Playing
		a.State.Now = a.engine.NowMS()
	} else {
		a.State.Now = ms
	}
}

func (a *App) seekFromX(t transportGeom, x float32) {
	val := float64((x - (t.seekX + 8)) / (t.seekW - 16))
	if val < 0 {
		val = 0
	}
	if val > 1 {
		val = 1
	}
	lo := a.minNowMS()
	hi := math.Max(a.State.Duration, lo+1)
	a.seekTo(lo + val*(hi-lo))
}

// ── 点击 / 拖动命中 ──────────────────────────────────────────────────────

func (a *App) transportMouseDown(x, y float32, mods uint32) bool {
	g, t, _ := a.transportRect()
	if x < g.stageX || x >= g.stageX+g.stageW || y < g.transportY || y >= g.transportY+g.transportH {
		return false
	}
	if inRect(x, y, t.playX, t.playY, t.playW, 30) {
		a.togglePlay()
		return true
	}
	if inRect(x, y, t.rateDecX, t.rateY, t.rateBtnW, t.rateBtnH) {
		a.stepRate(-1)
		return true
	}
	if inRect(x, y, t.rateIncX, t.rateY, t.rateBtnW, t.rateBtnH) {
		a.stepRate(+1)
		return true
	}
	if inRect(x, y, t.rateX, t.rateY, t.rateW, t.rateBtnH) {
		// 数值框与按钮间的空隙也吞掉，避免穿透到舞台下方；数值框本身只读。
		return true
	}
	if inRect(x, y, t.seekX, t.seekY-2, t.seekW, 20) {
		a.seeking = true
		a.seekFromX(t, x)
		return true
	}
	return false
}

// ── 音量滑杆（工具栏「音量」区）─────────────────────────────────────────

type volSliderGeom struct {
	inX  [2]float32
	inY  [2]float32
	inW  float32
	inH  float32
	inX0 float32 // 第一个滑块左边界
}

func (a *App) tbVolumeGeom(c *canvas) volSliderGeom {
	var v volSliderGeom
	secX := float32(12)
	m := a.tbLayout(c)
	secW := m.w - c.bw - 24
	if m.hasScroll {
		secW -= 8
	}
	bx := secX + c.bw + 10
	bw := secW - 2*c.bw - 20
	d := a.tbDims(c)
	ys := menuBarH + tbTopPad - a.tbScroll
	if d.hasMeter {
		ys += d.hMeter + tbCardGap
	}
	ys += d.h1 + tbCardGap
	ys += d.h2 + tbCardGap
	ys += d.h3 + tbCardGap
	ys += d.h4 + tbCardGap
	ys += d.h5 + tbCardGap
	by := ys + d.padTop + d.titleH + 8
	mx := bx + 34 + 8
	mw := bw - 34 - 34 - 16
	v.inW = mw - 4
	v.inH = 16
	v.inX0 = mx + 2
	for i := 0; i < 2; i++ {
		rowY := by + float32(i)*tbRowStepVol
		v.inX[i] = mx + 2
		v.inY[i] = rowY + 2
	}
	return v
}

func (a *App) setVolume(kind int, val float64) {
	if val < 0 {
		val = 0
	}
	if val > 1 {
		val = 1
	}
	val = math.Round(val*100) / 100
	if kind == 1 {
		a.State.MusicVol = val
	} else {
		a.State.HitVol = val
	}
	if a.engine != nil {
		a.engine.SetVolumes(a.State.MusicVol, a.State.HitVol)
	}
}

func (a *App) applyVolumeDrag(x float32) {
	if a.volDrag == 0 || a.r == nil {
		return
	}
	c := newCanvas(a, a.r)
	v := a.tbVolumeGeom(c)
	idx := a.volDrag - 1
	span := v.inW - 16
	if span <= 0 {
		return
	}
	val := float64((x - (v.inX[idx] + 8)) / span)
	a.setVolume(a.volDrag, val)
}

// toolbarVolumeHit 检查点击是否命中音量滑杆；命中则返回 true 并设置拖动状态。
func (a *App) toolbarVolumeHit(x, y float32) bool {
	if a.r == nil {
		return false
	}
	c := newCanvas(a, a.r)
	v := a.tbVolumeGeom(c)
	for i := 0; i < 2; i++ {
		if inRect(x, y, v.inX[i], v.inY[i]-2, v.inW, 20) {
			a.volDrag = i + 1
			a.applyVolumeDrag(x)
			return true
		}
	}
	return false
}

// ── 打击音开关（侧轨标题上的喇叭按钮）───────────────────────────────────

func (a *App) toggleHitSoundSide(side chart.Side) {
	// 对应 hitSound.ts toggleSideSound：点已开启的一侧 → 全关；点另一侧 → 只开这侧
	if a.State.HitSound[side] {
		a.State.HitSound[chart.SideRed] = false
		a.State.HitSound[chart.SideBlue] = false
	} else {
		a.State.HitSound[chart.SideRed] = side == chart.SideRed
		a.State.HitSound[chart.SideBlue] = side == chart.SideBlue
	}
	if a.engine != nil {
		a.engine.SetHitSound(sideSoundOf(a.State.HitSound))
	}
}
