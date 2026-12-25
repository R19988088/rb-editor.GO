package audio

import (
	"math"
	"testing"
)

func TestAuxLoopAndOneShot(t *testing.T) {
	e := newEngineCore(1000)
	// 循环 3 帧：0.25, -0.5, 0.75；gain=2 → 0.5, -1.0, 1.5
	e.PlayAuxLoop([]float32{0.25, -0.5, 0.75}, 2)
	// 一次性 2 帧：0.1, 0.1（gain=1）
	e.PlayAuxOneShot([]float32{0.1, 0.1}, 1)
	out := make([]float32, 4*2)
	e.mixInto(out, 4)
	wantL := []float32{0.6, -0.9, 1.5, 0.5}
	for i, w := range wantL {
		if math.Abs(float64(out[i*2]-w)) > 1e-5 || math.Abs(float64(out[i*2+1]-w)) > 1e-5 {
			t.Fatalf("帧 %d got L=%v R=%v want %v", i, out[i*2], out[i*2+1], w)
		}
	}
	// 一次性已结束，循环继续回绕：pos=4 → 1 → -0.5*2=-1.0，然后 1.5
	out2 := make([]float32, 2*2)
	e.mixInto(out2, 2)
	if math.Abs(float64(out2[0]+1.0)) > 1e-5 || math.Abs(float64(out2[2]-1.5)) > 1e-5 {
		t.Fatalf("循环回绕错误: %+v", out2)
	}
	// 停止循环后静音
	e.StopAuxLoop()
	out3 := make([]float32, 2*2)
	e.mixInto(out3, 2)
	for i, v := range out3 {
		if v != 0 {
			t.Fatalf("停止后应静音: out[%d]=%v", i, v)
		}
	}
	// 空/负增益应清掉对应声道
	e.PlayAuxLoop([]float32{1}, 1)
	e.PlayAuxLoop(nil, 1)
	out4 := make([]float32, 2)
	e.mixInto(out4, 1)
	if out4[0] != 0 {
		t.Fatalf("空样本应停止循环: %+v", out4)
	}
}
