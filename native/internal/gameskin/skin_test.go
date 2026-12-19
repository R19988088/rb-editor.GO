package gameskin

import "testing"

func nonZeroAlpha(sp *Sprite) int {
	if sp == nil {
		return 0
	}
	n := 0
	for i := 3; i < len(sp.Pix); i += 4 {
		if sp.Pix[i] != 0 {
			n++
		}
	}
	return n
}

func TestLoadClassic(t *testing.T) {
	s, err := LoadClassic()
	if err != nil {
		t.Fatalf("LoadClassic: %v", err)
	}
	if s.parts1 == nil || s.parts1.w != 2048 || s.parts1.h != 2048 {
		t.Fatalf("gm_parts1 尺寸异常: %+v", s.parts1)
	}
	if s.parts2 == nil || s.parts2.w != 2048 || s.parts2.h != 2048 {
		t.Fatalf("gm_parts2 尺寸异常")
	}
	if s.eff == nil || s.eff.w != 1024 || s.eff.h != 512 {
		t.Fatalf("gm_eff 尺寸异常")
	}
	if s.explRed == nil || s.explRed.w != 1024 || s.explRed.h != 512 {
		t.Fatalf("gm_red_classic 尺寸异常")
	}
	if s.explBlue == nil || s.explBlue.w != 1024 || s.explBlue.h != 512 {
		t.Fatalf("gm_blue_classic 尺寸异常")
	}
}

func TestPocketBake(t *testing.T) {
	s, err := LoadClassic()
	if err != nil {
		t.Fatal(err)
	}
	red := s.Pocket(false, 128)
	blue := s.Pocket(true, 128)
	if red.W != 128 || red.H != 128 || len(red.Pix) != 128*128*4 {
		t.Fatalf("pocket 尺寸错误: %+v", red)
	}
	if n := nonZeroAlpha(red); n < 128*128/8 {
		t.Fatalf("pocket_red 非透明像素过少: %d", n)
	}
	if n := nonZeroAlpha(blue); n < 128*128/8 {
		t.Fatalf("pocket_blue 非透明像素过少: %d", n)
	}
	// 红蓝两份只应在队伍色图层上不同，中心区域必须有色差。
	diff := 0
	for i := 0; i < len(red.Pix); i += 4 {
		if red.Pix[i] != blue.Pix[i] || red.Pix[i+1] != blue.Pix[i+1] || red.Pix[i+2] != blue.Pix[i+2] {
			diff++
		}
	}
	if diff < 50 {
		t.Fatalf("pocket 红蓝差异过小: %d", diff)
	}
	if s.Pocket(false, 128) != red {
		t.Fatalf("同参数 pocket 未命中缓存")
	}
}

func TestPuckAndCap(t *testing.T) {
	s, err := LoadClassic()
	if err != nil {
		t.Fatal(err)
	}
	cases := []Element{NormalPuck, TopPuck, GoldPuck, VerticalPuck, VerticalGoldPuck, SlideHeadLeft, SlideHeadStraight, SlideHeadRight}
	for _, el := range cases {
		for _, blue := range []bool{false, true} {
			sp := s.Puck(el, blue, 96)
			if sp == nil || sp.W != 96 {
				t.Fatalf("Puck(%d) 返回空", el)
			}
			if nonZeroAlpha(sp) < 200 {
				t.Fatalf("Puck(%d) 空图", el)
			}
		}
	}
	capSp := s.LongCap(LongCapBracket, false, 0, 96)
	if nonZeroAlpha(capSp) < 200 {
		t.Fatalf("LongCap 空图")
	}
	vcap := s.LongCap(VerticalLongCap, true, 0, 96)
	if nonZeroAlpha(vcap) < 200 {
		t.Fatalf("VerticalLongCap 空图")
	}
}

func TestEffectAndExplosion(t *testing.T) {
	s, err := LoadClassic()
	if err != nil {
		t.Fatal(err)
	}
	for _, el := range []Element{ChordSunburst, JrAttack, JrSparkle, HoldJudgmentRing, SlideHoldRing, SlideSop, LongTailFlare, BackWallBurst} {
		sp := s.Effect(el, false, 0, 96)
		if sp == nil || nonZeroAlpha(sp) < 100 {
			t.Fatalf("Effect(%d) 空图", el)
		}
	}
	f0 := s.Explosion(false, 0, 0, 96)
	f12 := s.Explosion(false, 0, 12, 96)
	if nonZeroAlpha(f0) < 100 || nonZeroAlpha(f12) < 100 {
		t.Fatalf("Explosion 空帧")
	}
	diff := 0
	for i := range f0.Pix {
		if f0.Pix[i] != f12.Pix[i] {
			diff++
		}
	}
	if diff < 100 {
		t.Fatalf("Explosion 不同帧内容相同")
	}
	blue := s.Explosion(true, 0, 0, 96)
	if nonZeroAlpha(blue) < 100 {
		t.Fatalf("蓝色 Explosion 空帧")
	}
}
