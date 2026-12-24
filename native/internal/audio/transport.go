package audio

import (
	"math"
	"time"

	"rbeditor/internal/chart"
)

// ── 排程（对应 startScheduler / stopScheduler） ─────────────────────────────

func (e *Engine) stopSchedulerLocked() {
	e.evActive = false
	e.evOrder = nil
	e.evNext = 0
	e.activeClicks = nil
}

func (e *Engine) startSchedulerLocked(offsetMs float64, startedFrame int64) {
	e.stopSchedulerLocked()
	enabled := e.hitSoundEnabledLocked()
	order := chart.HitSoundEvents(e.notes, enabled)
	idx := len(order)
	for i, ev := range order {
		if ev.Time >= offsetMs {
			idx = i
			break
		}
	}
	e.evOrder = order
	e.evNext = idx
	e.evOffset = offsetMs
	e.evStartFrame = startedFrame
	e.evActive = true
}

// eventFrameLocked 计算事件在输出帧轴上的绝对帧（对应 when = started + (t-offset)/1000/rate）。
func (e *Engine) eventFrameLocked(ev chart.SoundEvent) int64 {
	whenOff := (ev.Time - e.evOffset) / 1000 / e.rate * float64(e.devRate)
	return e.evStartFrame + int64(jsRound(whenOff))
}

func (e *Engine) clickForLocked(kind chart.SoundKind) []float32 {
	if kind == chart.SoundOwn {
		return e.clickOwn
	}
	return e.clickSupp
}

// ── BGM 起播（对应 play / resync 里的 BufferSource） ──────────────────────

func (e *Engine) startBgmLocked() {
	if e.loaded == nil || e.loaded.Decoded == nil || e.loaded.Decoded.Frames == 0 || e.devRate <= 0 {
		e.bgmActive = false
		return
	}
	dec := e.loaded.Decoded
	durSec := dec.Duration()
	offsetSec := (e.offsetRef + e.leadMs + float64(e.delayMs)) / 1000
	start := e.renderFrame + int64(math.Round(0.02*float64(e.devRate)))
	// 时钟/打击音调度始终从 anchorFrame=start 起算；负的有效偏移（谱面时间对应音频 0 之前）
	// 用静音预卷延迟 BGM 真正开始，而不是把音频直接夹到 0 提前起播（避免整段音频错位）。
	e.anchorFrame = start
	if offsetSec < 0 {
		delayFrames := int64(math.Round((-offsetSec) / e.rate * float64(e.devRate)))
		if delayFrames < 0 {
			delayFrames = 0
		}
		start += delayFrames
		offsetSec = 0
	}
	if offsetSec > durSec {
		offsetSec = durSec
	}
	e.bgmStartFrame = start
	e.bgmStartSrcPos = offsetSec * float64(dec.SampleRate)
	e.bgmRate = e.rate
	e.bgmActive = true
}

// dspPosLocked 对应 dspPos()：offsetRef + (ctx.currentTime - startAt)*1000*rate。
func (e *Engine) dspPosLocked() float64 {
	if e.devRate <= 0 {
		return e.offsetRef
	}
	cur := float64(e.renderFrame) / float64(e.devRate)
	startAt := float64(e.anchorFrame) / float64(e.devRate)
	return e.offsetRef + (cur-startAt)*1000*e.rate
}

// ── 传输控制（对应 play / pause / seek / nudge / resync / stopPlayback） ──

// Play 开始播放（对应 play()）。
func (e *Engine) Play() {
	e.mu.Lock()
	changed, fn := e.playLocked()
	e.mu.Unlock()
	if changed && fn != nil {
		fn(true)
	}
}

func (e *Engine) playLocked() (bool, func(bool)) {
	if e.loaded == nil || e.loaded.Decoded == nil || e.loaded.Decoded.Frames == 0 {
		return false, nil
	}
	if e.playing {
		return false, nil
	}
	e.playStart = e.offsetRef
	e.startBgmLocked()
	if e.hitSound.Red || e.hitSound.Blue {
		e.startSchedulerLocked(e.offsetRef, e.anchorFrame)
	} else {
		e.stopSchedulerLocked()
	}
	now := e.nowFn()
	e.smPerf = now
	e.smPos = e.offsetRef
	e.lastSync = now
	e.playing = true
	e.nowMS = e.offsetRef
	return true, e.onPlaying
}

// Pause 暂停并回到本次播放起点（对应 pause()）。
func (e *Engine) Pause() {
	e.mu.Lock()
	changed, fn := e.pauseLocked()
	e.mu.Unlock()
	if changed && fn != nil {
		fn(false)
	}
}

func (e *Engine) pauseLocked() (bool, func(bool)) {
	e.stopSchedulerLocked()
	e.offsetRef = e.playStart
	e.nowMS = e.playStart
	e.bgmActive = false
	if !e.playing {
		return false, nil
	}
	e.playing = false
	return true, e.onPlaying
}

// StopPlayback 停止播放并把位置归零（对应 stopPlayback，用于打开文件/换难度前）。
func (e *Engine) StopPlayback() {
	e.mu.Lock()
	e.cancelResyncLocked()
	e.stopSchedulerLocked()
	e.bgmActive = false
	e.offsetRef = 0
	e.playStart = 0
	e.nowMS = 0
	e.smPos = 0
	changed := e.playing
	e.playing = false
	fn := e.onPlaying
	e.mu.Unlock()
	if changed && fn != nil {
		fn(false)
	}
}

// Seek 跳到指定毫秒；若之前在播放则从新位置继续播放（对应 seek：pause + setTimeout(play,0)）。
func (e *Engine) Seek(ms float64) {
	e.mu.Lock()
	wasPlaying := e.playing
	if wasPlaying {
		e.stopSchedulerLocked()
		e.offsetRef = e.playStart
		e.bgmActive = false
	}
	e.cancelResyncLocked()
	e.offsetRef = ms
	e.nowMS = ms
	if wasPlaying {
		e.playStart = e.offsetRef
		e.startBgmLocked()
		if e.hitSound.Red || e.hitSound.Blue {
			e.startSchedulerLocked(e.offsetRef, e.anchorFrame)
		} else {
			e.stopSchedulerLocked()
		}
		now := e.nowFn()
		e.smPerf = now
		e.smPos = e.offsetRef
		e.lastSync = now
		e.nowMS = e.offsetRef
		e.playing = true
	} else {
		e.playing = false
	}
	e.mu.Unlock()
}

// minOffsetRefLocked 返回允许的最早谱面时间：有音频时允许滚到音频 0 对应时刻
// （即 -(lead+delay)，前提是总偏移为正），这样 offset 前面的音频也能查看/起播。
func (e *Engine) minOffsetRefLocked() float64 {
	if e.loaded == nil || e.loaded.Decoded == nil || e.loaded.Decoded.Frames == 0 {
		return 0
	}
	if off := e.leadMs + float64(e.delayMs); off > 0 {
		return -off
	}
	return 0
}

// Nudge 方向键微调（对应 nudge(delta)）：改 offsetRef + 平滑时钟，播放中 80ms 防抖 resync。
func (e *Engine) Nudge(delta float64) {
	e.mu.Lock()
	maxV := math.Inf(1)
	if e.duration > 0 {
		maxV = e.duration
	}
	target := math.Max(e.minOffsetRefLocked(), math.Min(maxV, e.nowMS+delta))
	e.offsetRef = target
	e.nowMS = target
	e.smPerf = e.nowFn()
	e.smPos = target
	if e.playing {
		e.playStart = target
		e.scheduleResyncLocked(80 * time.Millisecond)
	}
	e.mu.Unlock()
}

// ScrollTo 滚轮滚动（对应 scrollBy 算完 target 之后的部分）：改 offsetRef + 平滑时钟，播放中 140ms 防抖 resync。
func (e *Engine) ScrollTo(target float64) {
	e.mu.Lock()
	if lo := e.minOffsetRefLocked(); target < lo {
		target = lo
	}
	e.offsetRef = target
	e.nowMS = target
	e.smPerf = e.nowFn()
	e.smPos = target
	if e.playing {
		e.playStart = target
		e.scheduleResyncLocked(140 * time.Millisecond)
	}
	e.mu.Unlock()
}

// Resync 重新对齐音频时钟（对应 resync()），不改变 offsetRef，只在播放中有效。
func (e *Engine) Resync() {
	e.mu.Lock()
	e.resyncLocked()
	e.mu.Unlock()
}

func (e *Engine) resyncLocked() {
	if !e.playing || e.loaded == nil || e.loaded.Decoded == nil {
		return
	}
	e.bgmActive = false
	e.stopSchedulerLocked()
	e.startBgmLocked()
	if e.hitSound.Red || e.hitSound.Blue {
		e.startSchedulerLocked(e.offsetRef, e.anchorFrame)
	}
	now := e.nowFn()
	e.smPerf = now
	e.smPos = e.offsetRef
	e.lastSync = now
}

func (e *Engine) cancelResyncLocked() {
	e.resyncSeq++
	if e.resyncTimer != nil {
		e.resyncTimer.Stop()
		e.resyncTimer = nil
	}
}

func (e *Engine) scheduleResyncLocked(d time.Duration) {
	e.cancelResyncLocked()
	seq := e.resyncSeq
	e.resyncTimer = time.AfterFunc(d, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.closed || seq != e.resyncSeq {
			return
		}
		e.resyncTimer = nil
		if e.playing {
			e.resyncLocked()
		}
	})
}

// NowMS 推进平滑时钟并返回当前播放位置（ms）（对应 rAF tick + pushNow）。
func (e *Engine) NowMS() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.playing {
		return e.nowMS
	}
	now := e.nowFn()
	pos := e.smPos + float64(now-e.smPerf)/1e6*e.rate
	e.smPerf = now
	if float64(now-e.lastSync)/1e6 > 500 {
		e.lastSync = now
		drift := e.dspPosLocked() - pos
		if math.Abs(drift) > 120 {
			pos += drift
		} else {
			pos += drift * 0.25
		}
	}
	e.smPos = pos
	e.nowMS = pos
	return pos
}
