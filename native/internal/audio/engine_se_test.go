package audio

import (
	"math"
	"testing"

	"rbeditor/internal/chart"
)

// TestEnginePlayEffectIndependentQueue：PlayEffect 走独立 seClicks 队列，
// 不受 hitVol/hitSound 影响，混音输出非零，播完后队列清空；暂停时 stopSchedulerLocked 不清 seClicks。
func TestEnginePlayEffectIndependentQueue(t *testing.T) {
	e := newEngineCore(48000)
	e.hitVol = 0
	e.hitSound = chart.SideSound{}
	samples := make([]float32, 480) // 10ms 常量 0.5
	for i := range samples {
		samples[i] = 0.5
	}
	if !e.PlayEffect(samples, 0.8) {
		t.Fatal("PlayEffect 应入队")
	}
	e.mu.Lock()
	e.stopSchedulerLocked() // 模拟暂停/重排程清空打击音队列
	e.mu.Unlock()
	out := make([]float32, 4096*2)
	e.mu.Lock()
	e.mixLocked(out, 4096)
	e.mu.Unlock()
	peak := float32(0)
	for _, v := range out {
		if v > peak {
			peak = v
		}
	}
	// 起始有 8ms(384帧) 延迟，4096 帧内应至少出现一段 0.5*0.8=0.4 的样本。
	if math.Abs(float64(peak)-0.4) > 1e-4 {
		t.Fatalf("音效峰值=%v want 0.4（独立于 hitVol=0）", peak)
	}
	if len(e.seClicks) != 0 {
		t.Fatalf("播完后 seClicks 应清空，剩 %d", len(e.seClicks))
	}
	if e.PlayEffect(nil, 1) || e.PlayEffect(samples, 0) {
		t.Fatal("空样本或 0 增益不应入队")
	}
}
