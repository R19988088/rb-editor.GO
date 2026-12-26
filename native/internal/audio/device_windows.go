//go:build windows

package audio

// openPlatformAudioDevice 在 Windows 上继续使用现有的 WASAPI 共享模式设备。
func openPlatformAudioDevice(mix func([]float32, int), onErr func(error)) (outputDevice, deviceFormat, error) {
	h, err := startWASAPI(mix, onErr)
	if err != nil {
		return nil, deviceFormat{}, err
	}
	return h, h.format, nil
}
