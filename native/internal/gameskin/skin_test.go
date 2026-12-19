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

func TestRibbonBake(t *testing.T) {
	s, err := LoadClassic()
	if err != nil {
		t.Fatal(err)
	}
	// 本体：各类 ribbon 元素都有非空条带，且红蓝队伍色不同。
	for _, el := range []Element{ChainBeam, SlideRibbon, LongHoldBeam, VerticalLongBeam, SwitchLongOn, SwitchLongOff} {
		pink := s.RibbonBody(el, false, 0, 160)
		blue := s.RibbonBody(el, true, 0, 160)
		if pink == nil || blue == nil || pink.W != 160 || pink.H != ribbonBodyH {
			t.Fatalf("RibbonBody(%d) 返回异常", el)
		}
		// 条带两端/中间都应有可见像素（横向渐变跨满宽度）
		if n := nonZeroAlpha(pink); n < 160*ribbonBodyH/4 {
			t.Fatalf("RibbonBody(%d) 非透明像素过少: %d", el, n)
		}
		if el == LongHoldBeam || el == ChainBeam {
			diff := 0
			for i := 0; i < len(pink.Pix); i += 4 {
				if pink.Pix[i] != blue.Pix[i] || pink.Pix[i+1] != blue.Pix[i+1] || pink.Pix[i+2] != blue.Pix[i+2] {
					diff++
				}
			}
			if diff < 200 {
				t.Fatalf("RibbonBody(%d) 红蓝差异过小: %d", el, diff)
			}
		}
	}
	// topLong（variant&1）金色条带应与队伍色不同。
	gold := s.RibbonBody(LongHoldBeam, false, 1, 160)
	pink := s.RibbonBody(LongHoldBeam, false, 0, 160)
	if gold == nil || pink == nil {
		t.Fatalf("长按光带烘焙为空")
	}
	diff := 0
	for i := 0; i < len(gold.Pix); i += 4 {
		if gold.Pix[i] != pink.Pix[i] || gold.Pix[i+2] != pink.Pix[i+2] {
			diff++
		}
	}
	if diff < 200 {
		t.Fatalf("topLong 金色条带与队伍色无差异: %d", diff)
	}
	// 端帽：长按 116×54（按 width=160 时 u=1）且为上半圆（顶部有像素、底部两角透明）。
	dome := s.RibbonDome(LongHoldBeam, false, 0, 160)
	if dome == nil || dome.W != 116 || dome.H != 54 {
		t.Fatalf("RibbonDome 尺寸异常: %+v", dome)
	}
	if n := nonZeroAlpha(dome); n < 116*54/3 {
		t.Fatalf("RibbonDome 非透明像素过少: %d", n)
	}
	alphaAt := func(sp *Sprite, x, y int) byte { return sp.Pix[(y*sp.W+x)*4+3] }
	if alphaAt(dome, dome.W/2, 1) == 0 {
		t.Fatalf("RibbonDome 顶部中央应不透明")
	}
	if alphaAt(dome, 0, 0) != 0 || alphaAt(dome, dome.W-1, 0) != 0 {
		t.Fatalf("RibbonDome 顶部两角应透明（圆拱贴图）")
	}
	if alphaAt(dome, dome.W/2, dome.H/2) < 200 {
		t.Fatalf("RibbonDome 中央应不透明")
	}
	if s.RibbonDome(LongHoldBeam, true, 0, 160) == nil || s.RibbonDome(LongHoldBeam, false, 1, 160) == nil {
		t.Fatalf("RibbonDome 蓝色/金色端帽缺失")
	}
	if s.RibbonDome(ChainBeam, false, 0, 160) != nil || s.RibbonDome(SwitchLongOn, false, 0, 160) != nil {
		t.Fatalf("ChainBeam/SwitchLong 不应有端帽")
	}
	// slideRibbon：仅 variant==1 有端帽（金色）
	if s.RibbonDome(SlideRibbon, false, 0, 160) != nil {
		t.Fatalf("SlideRibbon variant=0 不应有端帽")
	}
	sd := s.RibbonDome(SlideRibbon, false, 1, 160)
	if sd == nil || sd.W != 116 || sd.H != 54 || nonZeroAlpha(sd) < 116*54/3 {
		t.Fatalf("SlideRibbon variant=1 端帽异常: %+v", sd)
	}
	// 宽度缩放：width=80 时端帽约 58×27
	d80 := s.RibbonDome(LongHoldBeam, false, 0, 80)
	if d80 == nil || d80.W != 58 || d80.H != 27 {
		t.Fatalf("RibbonDome(width=80) 尺寸=%v×%v want 58×27", d80.W, d80.H)
	}
	// 缓存命中
	if s.RibbonBody(LongHoldBeam, false, 0, 160) != s.RibbonBody(LongHoldBeam, false, 0, 160) {
		t.Fatalf("RibbonBody 未命中缓存")
	}
}
