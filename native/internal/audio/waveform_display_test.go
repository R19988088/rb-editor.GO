package audio

import (
	"math"
	"testing"
)

// v3.57：编辑器显示用高分辨率波形（0.5ms/桶，采样级 min/max），不得改变 oracle 波形语义。
func TestBuildDisplayWaveformResolutionAndShape(t *testing.T) {
	const sr = 8000
	secs := 4
	ch := make([]float32, sr*secs)
	// 前 1s 静音，之后 440Hz 满幅正弦
	for i := sr; i < len(ch); i++ {
		ch[i] = float32(math.Sin(2 * math.Pi * 440 * float64(i) / sr))
	}
	wf := BuildDisplayWaveform(ch, sr)
	if wf == nil {
		t.Fatal("BuildDisplayWaveform 返回 nil")
	}
	if math.Abs(wf.Duration-float64(secs)) > 1e-6 {
		t.Fatalf("duration=%v want %d", wf.Duration, secs)
	}
	wantBuckets := secs * DisplayBucketsPerSecond
	if len(wf.Data) != wantBuckets*2 {
		t.Fatalf("buckets=%d want %d（应有 0.5ms 分辨率）", len(wf.Data)/2, wantBuckets)
	}
	// 静音段必须为 0
	firstLoud := sr * DisplayBucketsPerSecond / sr // 1s 处桶下标 = 2000
	for i := 0; i < firstLoud-4; i++ {
		if wf.Data[2*i] != 0 || wf.Data[2*i+1] != 0 {
			t.Fatalf("静音段桶 %d 非零: %v %v", i, wf.Data[2*i], wf.Data[2*i+1])
		}
	}
	// 响段：40ms 窗口内应接近满幅，且每桶 min<=max 落在 [-1,1]
	peak := float32(0)
	for i := firstLoud + 80; i < firstLoud+160; i++ {
		mn, mx := wf.Data[2*i], wf.Data[2*i+1]
		if mn > mx {
			t.Fatalf("桶 %d min>max: %v %v", i, mn, mx)
		}
		if mn < -1 || mx > 1 {
			t.Fatalf("桶 %d 越界: %v %v", i, mn, mx)
		}
		if mx > peak {
			peak = mx
		}
		if mx-mn < 1.5 {
			// 440Hz 半周期约 1.1ms，0.5ms 桶内未必跨正负峰；至少保证非零
			if mx == 0 && mn == 0 {
				t.Fatalf("响段桶 %d 为静音", i)
			}
		}
	}
	if peak < 0.99 {
		t.Fatalf("响段峰值=%v want ≥0.99", peak)
	}
	// 对比 oracle 波形（100 桶/秒，2048 下限）：显示波形桶数显著更多
	low := BuildWaveform(ch, sr, 0)
	if len(wf.Data)/2 <= len(low.Data)/2 {
		t.Fatalf("显示波形分辨率未提升: hi=%d low=%d", len(wf.Data)/2, len(low.Data)/2)
	}
}

func TestBuildDisplayWaveformEdgeCases(t *testing.T) {
	if BuildDisplayWaveform(nil, 44100) != nil {
		t.Fatal("空声道应返回 nil")
	}
	if BuildDisplayWaveform([]float32{0.1, 0.2}, 0) != nil {
		t.Fatal("非法采样率应返回 nil")
	}
	// 很短音频：桶数不超过采样数，每桶取真实采样 min/max
	wf := BuildDisplayWaveform([]float32{-0.5, 0.25, 0.75}, 3)
	if wf == nil || len(wf.Data) != 6 {
		t.Fatalf("短音频桶数异常: %+v", wf)
	}
	if wf.Data[0] != -0.5 || wf.Data[1] != -0.5 || wf.Data[2] != 0.25 || wf.Data[3] != 0.25 || wf.Data[4] != 0.75 || wf.Data[5] != 0.75 {
		t.Fatalf("短音频 min/max 异常: %v", wf.Data)
	}
}

// PrepareDecoded 必须同时生成 oracle Waveform 与高分辨率 Display，且二者时长一致。
func TestPrepareDecodedBuildsDisplayWaveform(t *testing.T) {
	const sr = 8000
	ch := make([]float32, sr*3)
	for i := range ch {
		ch[i] = float32(0.7 * math.Sin(2*math.Pi*220*float64(i)/sr))
	}
	dec := &DecodedAudio{SampleRate: sr, Frames: len(ch), Channels: [][]float32{ch}}
	loaded := PrepareDecoded(dec)
	if loaded.Waveform == nil || loaded.Display == nil {
		t.Fatalf("缺少波形: oracle=%v display=%v", loaded.Waveform, loaded.Display)
	}
	if loaded.Display.Duration != loaded.Waveform.Duration {
		t.Fatalf("时长不一致: display=%v oracle=%v", loaded.Display.Duration, loaded.Waveform.Duration)
	}
	if len(loaded.Display.Data) <= len(loaded.Waveform.Data) {
		t.Fatalf("Display 分辨率未超过 oracle: display=%d oracle=%d", len(loaded.Display.Data), len(loaded.Waveform.Data))
	}
	// oracle 仍保持 100 桶/秒（3s → 下限 2048 桶）
	if len(loaded.Waveform.Data)/2 != MinBuckets {
		t.Fatalf("oracle 桶数=%d want %d", len(loaded.Waveform.Data)/2, MinBuckets)
	}
}
