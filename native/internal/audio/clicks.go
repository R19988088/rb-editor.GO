package audio

import (
	"math"

	"rbeditor/internal/chart"
)

// 打击音合成常量（与 App.tsx ensureClick 一致）。
const (
	ClickSeconds        = 0.035
	OwnClickFreq        = 1200.0
	SupplementClickFreq = 900.0
	clickDecayShare     = 0.22
)

// ClickBuffer 合成指定类型的打击音（own=1200Hz，supplement=900Hz），
// 长度 floor(sampleRate*0.035)，d[i] = sin(2π f i / sr) * exp(-i/(len*0.22))。
// sampleRate 是输出设备采样率（等价 AudioContext.sampleRate）。
func ClickBuffer(kind chart.SoundKind, sampleRate int) []float32 {
	if sampleRate <= 0 {
		return nil
	}
	n := int(math.Floor(float64(sampleRate) * ClickSeconds))
	if n <= 0 {
		return nil
	}
	freq := OwnClickFreq
	if kind == chart.SoundSupplement {
		freq = SupplementClickFreq
	}
	d := make([]float32, n)
	for i := 0; i < n; i++ {
		v := math.Sin((2*math.Pi*freq*float64(i))/float64(sampleRate)) *
			math.Exp(-float64(i)/(float64(n)*clickDecayShare)) * 1.0
		d[i] = float32(v)
	}
	return d
}
