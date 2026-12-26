//go:build !windows && !ios && !js && !wasip1

package audio

// 非 Windows 桌面/Android 默认走 SDL3 音频。
func openPlatformAudioDevice(mix func([]float32, int), onErr func(error)) (outputDevice, deviceFormat, error) {
	return openSDL3AudioDevice(mix, onErr)
}
