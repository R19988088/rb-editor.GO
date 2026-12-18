package audio

import "math"

// 和 MajdataNet 完全一致：每 10ms 一桶，2048~16384 桶，每桶最多读 4096 个采样。
const (
	BucketsPerSecond = 100
	MinBuckets       = 2048
	MaxBuckets       = 16384
	SamplesPerBucket = 4096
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
