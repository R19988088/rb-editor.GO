//go:build !android && !ios && !js && !wasip1

package audio

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// sdlAudioHandle 是 SDL3 音频流句柄：SDL 在音频线程回调要求更多样本时，
// 直接调用引擎混音并写入浮点立体声流。SDL 内部自动处理到设备原生格式/采样率的转换。
type sdlAudioHandle struct {
	stream  *sdl.AudioStream
	cb      sdl.AudioStreamCallback
	stopped atomic.Int32
	mix     func([]float32, int)
	buf     []float32
	once    sync.Once
}

func (h *sdlAudioHandle) start() {}

func (h *sdlAudioHandle) stop() {
	h.once.Do(func() {
		h.stopped.Store(1)
		if h.stream != nil {
			sdl.PauseAudioStreamDevice(h.stream)
			sdl.DestroyAudioStream(h.stream)
			h.stream = nil
		}
	})
}

// openSDL3AudioDevice 使用 SDL3 打开默认播放设备并创建 48kHz 浮点立体声输出流。
// 采用 256 帧设备缓冲（48kHz 下约 5.3ms），在保证不欠载的前提下尽量压低输出延迟。
func openSDL3AudioDevice(mix func([]float32, int), onErr func(error)) (outputDevice, deviceFormat, error) {
	if mix == nil {
		return nil, deviceFormat{}, errors.New("sdl3 audio: mix 回调为空")
	}
	if !sdl.InitSubSystem(sdl.InitAudio) {
		return nil, deviceFormat{}, fmt.Errorf("sdl3 audio: 初始化音频子系统失败: %s", sdl.GetError())
	}
	_ = sdl.SetHint(sdl.HintAudioDeviceSampleFrames, "256")
	_ = sdl.SetHint(sdl.HintAudioDeviceStreamRole, "game")
	const rate = 48000
	spec := sdl.AudioSpec{Format: sdl.AudioF32, Channels: 2, Freq: rate}
	h := &sdlAudioHandle{mix: mix, buf: make([]float32, 4096*2)}
	h.cb = sdl.NewAudioStreamCallback(func(_ unsafe.Pointer, stream *sdl.AudioStream, additionalAmount, _ int32) {
		if h.stopped.Load() != 0 || stream == nil || additionalAmount <= 0 {
			return
		}
		frames := int(additionalAmount) / 8 // float32 × 2ch
		if frames <= 0 {
			return
		}
		need := frames * 2
		if cap(h.buf) < need {
			h.buf = make([]float32, need)
		}
		buf := h.buf[:need]
		clear(buf)
		h.mix(buf, frames)
		sdl.PutAudioStreamData(stream, (*uint8)(unsafe.Pointer(&buf[0])), additionalAmount)
	})
	stream := sdl.OpenAudioDeviceStream(sdl.AudioDeviceDefaultPlayback, &spec, h.cb, nil)
	if stream == nil {
		// 个别后端不支持 256 帧时退回 512 帧（约 10.7ms）再试一次，避免完全无声。
		_ = sdl.SetHint(sdl.HintAudioDeviceSampleFrames, "512")
		stream = sdl.OpenAudioDeviceStream(sdl.AudioDeviceDefaultPlayback, &spec, h.cb, nil)
	}
	if stream == nil {
		return nil, deviceFormat{}, fmt.Errorf("sdl3 audio: 打开默认输出设备失败: %s", sdl.GetError())
	}
	h.stream = stream
	if !sdl.ResumeAudioStreamDevice(stream) {
		sdl.DestroyAudioStream(stream)
		h.stream = nil
		return nil, deviceFormat{}, fmt.Errorf("sdl3 audio: 恢复播放失败: %s", sdl.GetError())
	}
	_ = onErr
	return h, deviceFormat{SampleRate: rate, Channels: 2, Bits: 32, IsFloat: true}, nil
}
