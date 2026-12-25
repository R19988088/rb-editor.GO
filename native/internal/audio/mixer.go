package audio

import "math"

// mixInto 由输出设备线程调用：把交错 stereo float32 PCM 写入 out（长度 frames*2）。
func (e *Engine) mixInto(out []float32, frames int) {
	e.mu.Lock()
	ended := e.mixLocked(out, frames)
	fn := e.onPlaying
	e.mu.Unlock()
	if ended && fn != nil {
		fn(false)
	}
}

// mixLocked 实现混音：BGM（含倍速线性重采样）、增益平滑、打击音按帧精确叠加。
// 返回 true 表示 BGM 在本块内自然播完（对应 src.onended）。
func (e *Engine) mixLocked(out []float32, frames int) bool {
	if frames <= 0 {
		return false
	}
	clear(out[:frames*2])
	if e.devRate <= 0 {
		return false
	}
	ended := false

	// 快速路径：既没有 BGM 也没有打击音时只推进帧号与增益平滑
	if !e.bgmActive && !e.evActive && len(e.activeClicks) == 0 && len(e.seClicks) == 0 && !e.aux[0].active && !e.aux[1].active {
		e.advanceSilentGainsLocked(frames)
		e.renderFrame += int64(frames)
		return false
	}

	sr := float64(e.devRate)
	tauFrames := 0.01 * sr
	coef := 1 - math.Exp(-1.0/tauFrames)
	mTarget, hTarget := e.musicVol, e.hitVol

	base := e.renderFrame
	// 把本块内到期（或略迟到）的打击音事件转成活动 click
	if e.evActive {
		chunkEnd := base + int64(frames)
		lateFrames := int64(0.05 * sr)
		for e.evNext < len(e.evOrder) {
			ev := e.evOrder[e.evNext]
			ef := e.eventFrameLocked(ev)
			if ef >= chunkEnd {
				break
			}
			if ef < base-lateFrames {
				e.evNext++
				continue
			}
			start := ef
			if start < base {
				start = base
			}
			if click := e.clickForLocked(ev.Kind); len(click) > 0 {
				e.activeClicks = append(e.activeClicks, activeClick{samples: click, startFrame: start})
			}
			e.evNext++
		}
	}

	// BGM 重采样参数
	var srcCh, srcChR []float32
	var srcFrames int
	var step float64
	if e.bgmActive && e.loaded != nil && e.loaded.Decoded != nil {
		dec := e.loaded.Decoded
		srcFrames = dec.Frames
		srcCh = dec.Channels[0]
		if len(dec.Channels) > 1 {
			srcChR = dec.Channels[1]
		}
		step = float64(dec.SampleRate) / sr * e.bgmRate
		if e.bgmStartSrcPos >= float64(srcFrames) {
			e.bgmEndFrame = e.bgmStartFrame
		} else {
			e.bgmEndFrame = e.bgmStartFrame + int64(math.Ceil((float64(srcFrames)-e.bgmStartSrcPos)/step))
		}
	}

	for i := 0; i < frames; i++ {
		f := base + int64(i)
		e.musicGain += (mTarget - e.musicGain) * coef
		e.hitGain += (hTarget - e.hitGain) * coef

		var l, r float64
		if e.bgmActive {
			if f >= e.bgmStartFrame {
				if f >= e.bgmEndFrame {
					e.bgmActive = false
					e.playing = false
					ended = true
				} else {
					pos := e.bgmStartSrcPos + float64(f-e.bgmStartFrame)*step
					lv := sampleLinear(srcCh, pos)
					rv := lv
					if srcChR != nil {
						rv = sampleLinear(srcChR, pos)
					}
					l += lv * e.musicGain
					r += rv * e.musicGain
				}
			}
		}

		// 打击音（单声道上混到左右声道）
		for ci := 0; ci < len(e.activeClicks); {
			c := &e.activeClicks[ci]
			if f >= c.startFrame {
				idx := f - c.startFrame
				if idx >= int64(len(c.samples)) {
					e.activeClicks = append(e.activeClicks[:ci], e.activeClicks[ci+1:]...)
					continue
				}
				sv := float64(c.samples[idx]) * e.hitGain
				l += sv
				r += sv
			}
			ci++
		}

		// 游戏音效（一次性和弦/判定音）：按各自 startFrame 叠加，独立增益。
		for ci := 0; ci < len(e.seClicks); {
			c := &e.seClicks[ci]
			if f >= c.startFrame {
				idx := f - c.startFrame
				if idx >= int64(len(c.samples)) {
					e.seClicks = append(e.seClicks[:ci], e.seClicks[ci+1:]...)
					continue
				}
				sv := float64(c.samples[idx]) * e.seGain
				l += sv
				r += sv
			}
			ci++
		}

		// 辅助声道（选曲 BGM 循环 / 选曲预览）
		e.mixAuxFrameLocked(&l, &r)

		out[i*2] = float32(l)
		out[i*2+1] = float32(r)
	}

	blockEnd := base + int64(frames)
	if e.bgmActive && blockEnd >= e.bgmEndFrame {
		// 块尾恰好覆盖到 BGM 最后一帧：如实上报 onended
		e.bgmActive = false
		e.playing = false
		ended = true
	}
	if len(e.activeClicks) > 0 {
		alive := e.activeClicks[:0]
		for _, c := range e.activeClicks {
			if c.startFrame+int64(len(c.samples)) > blockEnd {
				alive = append(alive, c)
			}
		}
		e.activeClicks = alive
	}
	if len(e.seClicks) > 0 {
		alive := e.seClicks[:0]
		for _, c := range e.seClicks {
			if c.startFrame+int64(len(c.samples)) > blockEnd {
				alive = append(alive, c)
			}
		}
		e.seClicks = alive
	}
	// BGM 结束帧落在后续块时，下一块继续推进到该帧
	e.renderFrame = blockEnd
	return ended
}

func (e *Engine) advanceSilentGainsLocked(frames int) {
	sr := float64(e.devRate)
	decay := math.Exp(-float64(frames) / (0.01 * sr))
	e.musicGain = e.musicVol + (e.musicGain-e.musicVol)*decay
	e.hitGain = e.hitVol + (e.hitGain-e.hitVol)*decay
}

func sampleLinear(ch []float32, pos float64) float64 {
	if pos < 0 || len(ch) == 0 {
		return 0
	}
	i := int(pos)
	if i >= len(ch) {
		return 0
	}
	if i+1 >= len(ch) {
		return float64(ch[i])
	}
	frac := pos - float64(i)
	a := float64(ch[i])
	return a + (float64(ch[i+1])-a)*frac
}
