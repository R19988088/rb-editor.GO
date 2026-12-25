package ui

import (
	"strconv"
)

// v3.50：悠久（6 代）HARD 难度官方 HARD/HP HUD，对齐 RecollectBeat gauges/hard.rs：
//
//	versus HP 条：reflesia_life_gauge_line（532×54 居中 (384,615)）；
//	  本地 YOU 填充 reflesia_life_gauge_you（240×18）锚定在靠中心端：cx=384−140=244，占 [cx+120−w, cx+120]；
//	  对手 RIVAL 填充 reflesia_life_gauge_rival：cx=384+140=524，占 [cx−120, cx−120+w]；
//	HP 数字：本地 (244,711)、对手 (524,518)，life_as_{yellow,red}_00..09（74×92，步进 74），
//	  life ≤ 1/3 转红；HP 标签：YOU (384,651) life_you_{red,blue}、RIVAL (384,580) life_rival_{red,blue}；
//	连击：本地数字 (384,783)/标签 (384,815)，对手 (384,300)/标签 (384,269)，
//	  combo_small_as_{yellow,white}（28×36，步进 28）；未断连黄、断连白；标签常显、数字 >0 才显；
//	JustReflec 面板：本地 reflesia_gauge_base_you (384,956) + 槽 y=947；
//	  对手 cl_gauge_base_rival (384,360) + 槽 y=354；5 段 98×16 中心 x=184+100i；
//	HARD 判定行（本地）：标签中心 x=(615,532,449,365,283) y=973，
//	  数字 4 位右起 x=(667,586,502,419,335) y=972 步进 −9，0 值 alpha 0.5；
//	达成率：数字 x=(600,591,583,574) y=972（小数位在最右），AR 字 (563,972)，% (617,972)。
func (a *App) drawDemoRfHardHud6(c *canvas, h demoRfHud6, L demoLayout, rs demoRFStats) {
	d := a.demo
	if d == nil || c == nil || c.r == nil {
		return
	}
	const hudX = 384.0
	localCol := "red"
	if !d.hasRed && d.hasBlue {
		localCol = "blue"
	}
	rivalCol := "blue"
	if localCol == "blue" {
		rivalCol = "red"
	}

	// ── versus HP 条 ──
	// v3.68：HARD 对向血条线是官方独立子元素，使用 BUILTIN_BAR_X 曲线（与 HUD 普通曲线差量叠加）。
	hLine := h
	if dx, dxBar := a.demoHudSwingNow(); dxBar != dx {
		hLine.ox += float64(dxBar-dx) * h.s
	}
	hLine.sprite(c, "rf/reflesia_life_gauge_line", hudX, 615, 1)
	fillLife := func(life demoRFLife, cx float64, rival bool, asset string) {
		if !c.r.HasImage(asset) {
			return
		}
		w := float64(int(float64(life.Fraction())*240.0 + 0.5)) // 官方 round(frac × 240)
		if w <= 0 {
			return
		}
		cl, cr := cx+120-w, cx+120
		if rival {
			cl, cr = cx-120, cx-120+w
		}
		c.r.PushClip(rect(h.x(cl), h.y(615)-float32(20*h.s), h.x(cr), h.y(615)+float32(20*h.s)))
		h.sprite(c, asset, cx, 615, 1)
		c.r.PopClip()
	}
	if d.two {
		fillLife(rs.Life[1], hudX+140, true, "rf/reflesia_life_gauge_rival")
	}
	fillLife(rs.Life[0], hudX-140, false, "rf/reflesia_life_gauge_you")

	// ── JR 面板 ──
	drawJR := func(k int, yPanel, ySlot float64, col string, rival bool) {
		base := "rf/reflesia_gauge_base_you"
		if rival {
			base = "rf/cl_gauge_base_rival"
		}
		h.sprite(c, base, hudX, yPanel, 1)
		asset := "rf/jr_gauge_tubu_red"
		if col == "blue" {
			asset = "rf/jr_gauge_tubu_blue"
		}
		for i := 0; i < 5; i++ {
			segX := hudX - 200.0 + 100.0*float64(i)
			segFrac := demoClamp01(float64(rs.Charge[k]-100*i) / 100.0)
			c.r.FillRect(rect(h.x(segX-49), h.y(ySlot-8), float32(98*h.s), float32(16*h.s)), rgba(30, 26, 38, 0.62))
			if segFrac > 0 {
				h.fillLeft(c, asset, segX-49, 98*segFrac, ySlot, 98, 0.85)
			}
		}
	}
	if d.two {
		drawJR(1, 360, 354, rivalCol, true)
	}
	drawJR(0, 956, 947, localCol, false)

	// ── HP 标签与数字 ──
	youLabel := "rf/life_you_" + localCol
	rivalLabel := "rf/life_rival_" + rivalCol
	h.sprite(c, rivalLabel, hudX, 580, 1)
	h.sprite(c, youLabel, hudX, 651, 1)
	lifeDigits := func(life demoRFLife, cx, cy float64) {
		fam := "yellow"
		if life.Low() {
			fam = "red"
		}
		v := life.Display()
		if v < 0 {
			v = 0
		}
		count := len(strconv.Itoa(v))
		if count < 1 {
			count = 1
		}
		x := cx + 74.0*float64(count-1)/2
		num := v
		for {
			h.sprite(c, "rf/life_as_"+fam+"_"+pad2(num%10), x, cy, 1)
			num /= 10
			x -= 74
			if num == 0 {
				break
			}
		}
	}
	if d.two {
		lifeDigits(rs.Life[1], hudX, 518)
	}
	lifeDigits(rs.Life[0], hudX, 711)

	// ── 连击（标签常显；数字 >0 才显；黄=未断连 / 白=断连）──
	comboRow := func(combo, broken int, digitY, labelY float64) {
		unbroken := broken == 0
		fam := "white"
		if unbroken {
			fam = "yellow"
		}
		h.sprite(c, "rf/combo_small_"+fam, hudX, labelY, 1)
		if combo <= 0 {
			return
		}
		count := len(strconv.Itoa(combo))
		x := hudX + 28.0*float64(count-1)/2
		num := combo
		for {
			h.sprite(c, "rf/combo_small_as_"+fam+"_"+pad2(num%10), x, digitY, 1)
			num /= 10
			x -= 28
			if num == 0 {
				break
			}
		}
	}
	if d.two {
		comboRow(rs.Combo[1], rs.Judges[1][4], 300, 269)
	}
	comboRow(rs.Combo[0], rs.Judges[0][4], 783, 815)

	// ── HARD 判定行（本地）──
	labelNames := [5]string{"just", "great", "good", "keep", "miss"}
	labelX := [5]float64{615, 532, 449, 365, 283}
	rightX := [5]float64{667, 586, 502, 419, 335}
	vals := rs.Judges[0]
	for i := 0; i < 5; i++ {
		alpha := float32(1)
		if vals[i] == 0 {
			alpha = 0.5
		}
		h.sprite(c, "rf/cl_gauge_judge_"+labelNames[i], labelX[i], 973, alpha)
		v := vals[i]
		for dig := 0; dig < 4; dig++ {
			h.sprite(c, "rf/cl_gauge_judge_as_"+pad2(v%10), rightX[i]-9.0*float64(dig), 972, alpha)
			v /= 10
		}
	}
	// 达成率：数字在 AR 字左侧排列（小数位最右：x=600），AR 字 (563,972)，% (617,972)
	rate := rs.RateTenths[0]
	if rate < 0 {
		rate = 0
	} else if rate > 1000 {
		rate = 1000
	}
	for i, ax := range [4]float64{600, 591, 583, 574} {
		if i > 1 && rate == 0 {
			break
		}
		table := "rf/cl_gauge_ar_as_white_"
		if i == 0 {
			table = "rf/cl_gauge_ars_as_white_"
		}
		h.sprite(c, table+pad2(rate%10), ax, 972, 1)
		rate /= 10
	}
	h.sprite(c, "rf/cl_gauge_judge_ar", 563, 972, 1)
	h.sprite(c, "rf/cl_gauge_ar_per_white", 617, 972, 1)
}
