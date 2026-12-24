package audio

import "math"

// 和 MajdataNet 完全一致：每 10ms 一桶，2048~16384 桶，每桶最多读 4096 个采样。
// 该结果参与 oracle 逐字节比对与工程 JSON，不可增改语义。
const (
	BucketsPerSecond = 100
	MinBuckets       = 2048
	MaxBuckets       = 16384
	SamplesPerBucket = 4096
)

// 编辑器显示专用高分辨率波形：默认 0.5ms 一桶（2000 桶/秒），按采样级 min/max 扫描；
// 与 BuildWaveform（oracle/工程数据）完全独立，只供 UI 绘制平滑、精细的包络线。
const (
	DisplayBucketsPerSecond = 2000
	DisplayMaxBuckets       = 1 << 20
)

// Waveform 是波形包络：data 每桶两个数 [min, max]，范围 -1..1。
type Waveform struct {
	Data     []float32
	Duration float64
}

// BuildWaveform 把声道采样压成 [min, max] 桶序列，逐行复刻 web-src/src/waveform.ts。
// buckets > 0 时使用指定桶数，否则按 100 桶/秒计算并夹到 [2048, 16384]。
func BuildWaveform(ch []float32, sampleRate int, buckets int) *Waveform {
	if len(ch) == 0 || sampleRate <= 0 {
		return nil
	}
	duration := float64(len(ch)) / float64(sampleRate)
	if duration <= 0 {
		return nil
	}
	var target int
	if buckets > 0 {
		target = buckets
	} else {
		t := jsRound(duration * BucketsPerSecond)
		if t < MinBuckets {
			t = MinBuckets
		} else if t > MaxBuckets {
			t = MaxBuckets
		}
		target = int(t)
	}
	count := target
	if len(ch) < count {
		count = len(ch)
	}
	if count <= 0 {
		return nil
	}
	data := make([]float32, count*2)
	size := float64(len(ch)) / float64(count)
	stride := int(math.Floor(size / float64(SamplesPerBucket)))
	if stride < 1 {
		stride = 1
	}
	for i := 0; i < count; i++ {
		from := int(math.Floor(float64(i) * size))
		to := int(math.Floor(float64(i+1) * size))
		if to > len(ch) {
			to = len(ch)
		}
		var mn, mx float32
		for s := from; s < to; s += stride {
			v := ch[s]
			if v < mn {
				mn = v
			} else if v > mx {
				mx = v
			}
		}
		data[i*2] = mn
		data[i*2+1] = mx
	}
	return &Waveform{Data: data, Duration: duration}
}

// jsRound 复刻 JavaScript Math.round（正数等价 floor(x+0.5)）。
func jsRound(x float64) float64 {
	return math.Floor(x + 0.5)
}

// BuildDisplayWaveform 生成高分辨率显示波形：默认 2000 桶/秒（0.5ms/桶），
// 每桶对区间内全部采样求真实 min/max（不做 stride 抽样）；超长音频按上限降低桶密度。
func BuildDisplayWaveform(ch []float32, sampleRate int) *Waveform {
	if len(ch) == 0 || sampleRate <= 0 {
		return nil
	}
	duration := float64(len(ch)) / float64(sampleRate)
	if duration <= 0 {
		return nil
	}
	target := int(jsRound(duration * DisplayBucketsPerSecond))
	if target < 1 {
		target = 1
	}
	if target > DisplayMaxBuckets {
		target = DisplayMaxBuckets
	}
	count := target
	if len(ch) < count {
		count = len(ch)
	}
	if count <= 0 {
		return nil
	}
	data := make([]float32, count*2)
	size := float64(len(ch)) / float64(count)
	for i := 0; i < count; i++ {
		from := int(math.Floor(float64(i) * size))
		to := int(math.Floor(float64(i+1) * size))
		if to > len(ch) {
			to = len(ch)
		}
		if to <= from {
			to = from + 1
			if to > len(ch) {
				to = len(ch)
			}
		}
		mn, mx := ch[from], ch[from]
		for _, v := range ch[from:to] {
			if v < mn {
				mn = v
			}
			if v > mx {
				mx = v
			}
		}
		data[i*2] = mn
		data[i*2+1] = mx
	}
	return &Waveform{Data: data, Duration: duration}
}
