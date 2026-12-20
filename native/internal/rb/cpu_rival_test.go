package rb

import (
	"math"
	"testing"
)

func TestCPURivalConstructor(t *testing.T) {
	if got := NewCPURivalAgent(0, 0).Level(); got != 1 {
		t.Fatalf("level clamp low: got %d want 1", got)
	}
	if got := NewCPURivalAgent(11, 0).Level(); got != 10 {
		t.Fatalf("level clamp high: got %d want 10", got)
	}
	cases := []struct {
		level int
		seed  uint64
		want  float64
	}{
		{1, 0, 0.5162483106160232},
		{5, 0, 0.7264993242464093},
		{5, 0x0123456789abcdef, 0.7025168848571564},
		{7, 123456789, 0.7740120497618933},
		{10, 0xffffffffffffffff, 0.903636575216991},
	}
	for _, c := range cases {
		a := NewCPURivalAgent(c.level, c.seed)
		if math.Abs(a.Skill()-c.want) > 1e-15 {
			t.Errorf("level=%d seed=%#x skill=%x want %x", c.level, c.seed,
				math.Float64bits(a.Skill()), math.Float64bits(c.want))
		}
	}
	// 每档范围都要落在表内。
	for level := 1; level <= 10; level++ {
		for _, seed := range []uint64{0, 1, 0xdeadbeefcafebabe} {
			s := NewCPURivalAgent(level, seed).Skill()
			lo, hi := cpuSkillRanges[level-1][0], cpuSkillRanges[level-1][1]
			if s < lo || s > hi {
				t.Fatalf("level=%d seed=%#x skill=%v outside [%v,%v]", level, seed, s, lo, hi)
			}
		}
	}
}

func TestCPURivalNextJudgmentSequence(t *testing.T) {
	cases := []struct {
		level int
		seed  uint64
		want  []CPUJudgment
	}{
		{5, 0, []CPUJudgment{0, 0, 3, 0, 0, 0, 2, 0, 3, 0, 2, 0, 1, 1, 0, 0, 2, 0, 2, 2, 1, 3, 0, 2}},
		{10, 0xffffffffffffffff, []CPUJudgment{2, 0, 0, 0, 1, 2, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	}
	for _, c := range cases {
		a := NewCPURivalAgent(c.level, c.seed)
		for i, want := range c.want {
			if got := a.NextJudgment(); got != want {
				t.Fatalf("level=%d seed=%#x draw#%d: got %d want %d", c.level, c.seed, i, got, want)
			}
		}
	}
}

func TestCPURivalJustReflecAndDirection(t *testing.T) {
	// level 5 seed 0：第 1 次 roll 失败，第 2 次成功且方向位 = 1。
	a := NewCPURivalAgent(5, 0)
	if a.RollJustReflec() {
		t.Fatal("level5 seed0 roll#1 should fail")
	}
	if !a.RollJustReflec() {
		t.Fatal("level5 seed0 roll#2 should succeed")
	}
	if !a.NextBool() {
		t.Fatal("level5 seed0 first direction bool should be true")
	}

	// level 10 seed 0xffffffffffffffff：12 次 roll 中第 4/8/9/11/12 次成功，
	// 成功时紧接一次 NextBool。注意失败时不消耗 nextBool。
	b := NewCPURivalAgent(10, 0xffffffffffffffff)
	wantRoll := []bool{false, false, false, true, false, false, false, true, true, false, true, true}
	wantDir := map[int]bool{3: false, 7: true, 8: false, 10: true, 11: true}
	for i, want := range wantRoll {
		got := b.RollJustReflec()
		if got != want {
			t.Fatalf("level10 roll#%d: got %v want %v", i+1, got, want)
		}
		if got {
			if dir := b.NextBool(); dir != wantDir[i] {
				t.Fatalf("level10 roll#%d direction: got %v want %v", i+1, dir, wantDir[i])
			}
		}
	}
}

func TestCPURivalJRProbability(t *testing.T) {
	want := []float64{0.02, 0.02, 0.02, 0.02, 0.05, 0.1, 0.1, 0.6, 0.6, 0.7}
	for i, w := range want {
		if got := NewCPURivalAgent(i+1, 0).JRProbability(); got != w {
			t.Errorf("level %d JR probability = %v want %v", i+1, got, w)
		}
	}
	// 高等级（level 10）长序列的成功率应明显高于低等级（level 1）。
	low, high := NewCPURivalAgent(1, 42), NewCPURivalAgent(10, 42)
	lc, hc := 0, 0
	for i := 0; i < 5000; i++ {
		if low.RollJustReflec() {
			lc++
		}
		if high.RollJustReflec() {
			hc++
		}
	}
	if lc > 250 || hc < 3200 {
		t.Fatalf("JR success counts out of expected range: low=%d high=%d", lc, hc)
	}
}

func TestTrackPaddleX(t *testing.T) {
	if got := TrackPaddleX(0.1, 0.9, 0); got != 0.1 {
		t.Errorf("t=0: got %v want 0.1", got)
	}
	if got := TrackPaddleX(0.1, 0.9, 1); got != 0.9 {
		t.Errorf("t=1: got %v want 0.9", got)
	}
	if got := TrackPaddleX(0.1, 0.9, 0.5); math.Abs(got-0.5) > 1e-15 {
		t.Errorf("t=0.5: got %v want 0.5", got)
	}
	if got := TrackPaddleX(0.1, 0.9, 2); got != 0.9 {
		t.Errorf("t clamp high: got %v want 0.9", got)
	}
	if got := TrackPaddleX(0.1, 0.9, -1); got != 0.1 {
		t.Errorf("t clamp low: got %v want 0.1", got)
	}
	// t=0.25 → s=0.15625，普通插值 0.1*0.84375 + 0.9*0.15625 = 0.225。
	if got := TrackPaddleX(0.1, 0.9, 0.25); math.Abs(got-0.225) > 1e-15 {
		t.Errorf("t=0.25: got %v want 0.225", got)
	}
	// 同号区间夹在两端之间。
	if got := TrackPaddleX(-0.9, -0.1, 0.25); got > -0.1+1e-15 || got < -0.9-1e-15 {
		t.Errorf("same-sign clamp: got %v", got)
	}
}
