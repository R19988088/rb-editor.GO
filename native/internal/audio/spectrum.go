package audio

import (
	"math"
	"sort"
)

// Aurora RGBMeter 默认参数，与 web-src/src/spectrum.ts 的 AURORA_DEFAULTS 一致。
const (
	auroraLowCrossover  = 250.0
	auroraHighCrossover = 2000.0
	auroraLowGainDb     = -3.0
	auroraHighGainDb    = 4.5
	auroraFFTSize       = 1024
	auroraHop           = 512
)

// BandAnalysis 是整曲三频段分析结果：每帧一个饱和色 + 一个能量值。
type BandAnalysis struct {
	HopSeconds float64
	Frames     int
	Color      []byte    // 每帧 3 字节
	Energy     []float32 // 每帧能量
	Reference  float64
}

// Downsample 盒式平均降采样；factor <= 1 时原样返回（与 TS 一致）。
func Downsample(samples []float32, factor int) []float32 {
	if factor <= 1 {
		return samples
	}
	length := len(samples) / factor
	out := make([]float32, length)
	ff := float64(factor)
	for i := 0; i < length; i++ {
		sum := 0.0
		from := i * factor
		for k := 0; k < factor; k++ {
			if from+k < len(samples) {
				sum += float64(samples[from+k])
			}
		}
		out[i] = float32(sum / ff)
	}
	return out
}

// AnalyzeWorker 复刻 workers/spectrum.worker.ts：按采样率降采样后做整曲频段分析。
func AnalyzeWorker(samples []float32, sampleRate int) *BandAnalysis {
	factor := int(jsRound(float64(sampleRate) / 12000.0))
	if factor < 1 {
		factor = 1
	}
	mono := Downsample(samples, factor)
	return AnalyzeBands(mono, float64(sampleRate)/float64(factor))
}

// fftPlan 复刻 spectrum.ts 的 makeFft：旋转因子以 float32 存储，位反转表为 uint32。
type fftPlan struct {
	size    int
	reverse []uint32
	cos     []float32
	sin     []float32
}

func newFFTPlan(size int) *fftPlan {
	levels := jsRound(math.Log2(float64(size)))
	p := &fftPlan{
		size:    size,
		reverse: make([]uint32, size),
		cos:     make([]float32, size/2),
		sin:     make([]float32, size/2),
	}
	for i := 0; i < size; i++ {
		value := uint32(i)
		var result uint32
		for bit := 0; bit < int(levels); bit++ {
			result = (result << 1) | (value & 1)
			value >>= 1
		}
		p.reverse[i] = result
	}
	for i := 0; i < size/2; i++ {
		angle := (2 * math.Pi * float64(i)) / float64(size)
		p.cos[i] = float32(math.Cos(angle))
		p.sin[i] = float32(math.Sin(angle))
	}
	return p
}

// transform 原地做基 2 FFT；real/imag 为 float32 数组，每次写回都按 Float32Array 舍入。
func (p *fftPlan) transform(real, imag []float32) {
	size := p.size
	for i := 0; i < size; i++ {
		j := int(p.reverse[i])
		if j > i {
			real[i], real[j] = real[j], real[i]
			imag[i], imag[j] = imag[j], imag[i]
		}
	}
	for span := 2; span <= size; span <<= 1 {
		half := span >> 1
		step := size / span
		for start := 0; start < size; start += span {
			for k := 0; k < half; k++ {
				angle := k * step
				wr := float64(p.cos[angle])
				wi := -float64(p.sin[angle])
				a := start + k
				b := a + half
				rb, ib := float64(real[b]), float64(imag[b])
				xr := rb*wr - ib*wi
				xi := rb*wi + ib*wr
				real[b] = float32(float64(real[a]) - xr)
				imag[b] = float32(float64(imag[a]) - xi)
				real[a] = float32(float64(real[a]) + xr)
				imag[a] = float32(float64(imag[a]) + xi)
			}
		}
	}
}

func hannWindow(size int) []float32 {
	w := make([]float32, size)
	for i := 0; i < size; i++ {
		w[i] = float32(0.5 - 0.5*math.Cos((2*math.Pi*float64(i))/float64(size)))
	}
	return w
}

func percentile95(values []float32) float64 {
	if len(values) == 0 {
		return 1
	}
	sorted := make([]float32, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	idx := int(jsRound(float64(len(sorted)-1) * 0.95))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	v := float64(sorted[idx])
	if v == 0 || math.IsNaN(v) {
		return 1
	}
	return v
}

// AnalyzeBands 整曲逐帧分析：每帧一个饱和色 + 一个能量值，逐行复刻 analyzeBands。
func AnalyzeBands(samples []float32, rate float64) *BandAnalysis {
	const fftSize = auroraFFTSize
	const hop = auroraHop
	frames := 0
	if len(samples) >= fftSize {
		frames = (len(samples)-fftSize)/hop + 1
	}
	result := &BandAnalysis{
		HopSeconds: float64(hop) / rate,
		Frames:     frames,
		Color:      make([]byte, maxInt(0, frames*3)),
		Energy:     make([]float32, maxInt(0, frames)),
		Reference:  1,
	}
	if frames == 0 {
		return result
	}

	plan := newFFTPlan(fftSize)
	real := make([]float32, fftSize)
	imag := make([]float32, fftSize)
	window := hannWindow(fftSize)
	bins := fftSize / 2
	bandOfBin := make([]uint8, bins)
	for bin := 1; bin < bins; bin++ {
		f := (float64(bin) * rate) / float64(fftSize)
		if f < auroraLowCrossover {
			bandOfBin[bin] = 0
		} else if f < auroraHighCrossover {
			bandOfBin[bin] = 1
		} else {
			bandOfBin[bin] = 2
		}
	}
	lowFactor := math.Pow(10, auroraLowGainDb/20) * 1.0
	midFactor := 1.0
	highFactor := math.Pow(10, auroraHighGainDb/20) * 1.0

	for frame := 0; frame < frames; frame++ {
		start := frame * hop
		for i := 0; i < fftSize; i++ {
			real[i] = float32(float64(samples[start+i]) * float64(window[i]))
			imag[i] = 0
		}
		plan.transform(real, imag)

		var lowPower, midPower, highPower float64
		for bin := 1; bin < bins; bin++ {
			rb, ib := float64(real[bin]), float64(imag[bin])
			power := rb*rb + ib*ib
			switch bandOfBin[bin] {
			case 0:
				lowPower += power
			case 1:
				midPower += power
			default:
				highPower += power
			}
		}

		low := math.Sqrt(lowPower)
		mid := math.Sqrt(midPower)
		high := math.Sqrt(highPower)
		result.Energy[frame] = float32(math.Sqrt(low*low + mid*mid + high*high))

		r := low * lowFactor
		g := mid * midFactor
		b := high * highFactor
		total := r + g + b
		if total > 0 {
			r /= total
			g /= total
			b /= total
			peak := math.Max(r, math.Max(g, b))
			if peak > 0 {
				result.Color[frame*3] = floorToByte((r / peak) * 255)
				result.Color[frame*3+1] = floorToByte((g / peak) * 255)
				result.Color[frame*3+2] = floorToByte((b / peak) * 255)
			}
		}
	}

	result.Reference = percentile95(result.Energy)
	return result
}

func floorToByte(v float64) byte {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(math.Floor(v))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
