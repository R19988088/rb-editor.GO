//go:build android || ios || js || wasip1

package audio

import "errors"

// 移动端最终由 cgo 的 SDL3 音频后端替换（AAudio / CoreAudio）；当前占位保证包可编译。
func openPlatformAudioDevice(mix func([]float32, int), onErr func(error)) (outputDevice, deviceFormat, error) {
	return nil, deviceFormat{}, errors.New("当前平台的默认音频设备尚未实现")
}
