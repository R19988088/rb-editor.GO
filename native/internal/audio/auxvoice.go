package audio

import "math"

// auxVoice 是独立于编辑器 BGM / 打击音调度的辅助声道（选曲 BGM 循环、选曲预览等）。
// 数据已按设备采样率预混为单声道；pos 为当前读取帧（设备帧）。
type auxVoice struct {
	samples []float32
	pos     int
	gain    float64
	loop    bool
	active  bool
}

// PlayAuxLoop 在 0 号辅助声道循环播放单声道 PCM（设备采样率）。会替换正在循环的内容。
func (e *Engine) PlayAuxLoop(samples []float32, gain float64) {
	e.setAux(0, samples, gain, true)
}

// StopAuxLoop 停止 0 号辅助声道循环。
func (e *Engine) StopAuxLoop() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.aux[0] = auxVoice{}
	e.mu.Unlock()
}

// PlayAuxOneShot 在 1 号辅助声道播放一次性单声道 PCM（设备采样率）；重复调用会重新开始。
func (e *Engine) PlayAuxOneShot(samples []float32, gain float64) {
	e.setAux(1, samples, gain, false)
}

// StopAuxOneShot 停止 1 号辅助声道。
func (e *Engine) StopAuxOneShot() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.aux[1] = auxVoice{}
	e.mu.Unlock()
}

func (e *Engine) setAux(slot int, samples []float32, gain float64, loop bool) {
	if e == nil || slot < 0 || slot >= len(e.aux) {
		return
	}
	if len(samples) == 0 || gain <= 0 || math.IsNaN(gain) {
		e.mu.Lock()
		e.aux[slot] = auxVoice{}
		e.mu.Unlock()
		return
	}
	if gain > 4 {
		gain = 4
	}
	// 拷贝一份，调用方可以复用缓冲。
	cp := make([]float32, len(samples))
	copy(cp, samples)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.devRate <= 0 {
		return
	}
	e.aux[slot] = auxVoice{samples: cp, gain: gain, loop: loop, active: true}
}

// mixAuxFrameLocked 把辅助声道叠加到当前帧 l/r（在 mixLocked 的主循环里调用）。
func (e *Engine) mixAuxFrameLocked(l, r *float64) {
	for i := range e.aux {
		av := &e.aux[i]
		if !av.active || len(av.samples) == 0 {
			continue
		}
		if av.pos >= len(av.samples) {
			if av.loop {
				av.pos = 0
			} else {
				av.active = false
				continue
			}
		}
		sv := float64(av.samples[av.pos]) * av.gain
		*l += sv
		*r += sv
		av.pos++
	}
}
