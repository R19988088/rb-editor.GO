package render

import "testing"

// TestGradientDirectBypassesEightStopCache 回归 v3.62 经典判定线消失：
// 原实现 gradStopsKey 固定 8 槽，>8 个色标的渐变（经典判定线 59 段 shader 采样）
// 会静默 return；FillLinearGradient 必须对此类渐变走直连绘制。
func TestGradientDirectBypassesEightStopCache(t *testing.T) {
	mk := func(n int) []Stop {
		s := make([]Stop, n)
		for i := range s {
			s[i] = Stop{Pos: float32(i) / float32(n), Color: Color{A: 1}}
		}
		return s
	}
	if gradientDirect(mk(8)) {
		t.Fatalf("8 色标应走缓存")
	}
	if !gradientDirect(mk(9)) {
		t.Fatalf("9 色标应直连绘制")
	}
	if !gradientDirect(mk(59)) {
		t.Fatalf("经典判定线 59 色标必须直连绘制，不能被 8 槽缓存吞掉")
	}
}