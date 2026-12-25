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
	// v3.77：对照官方 HARD 截图，与普通难度共用 cl_gauge_base 三行面板（JR 槽 / CLEAR GAUGE / 判定行 + 达成率），
	// YOU 在左用蓝色、RIVAL 在右用红色；低达成时中行显示 DANGER ZONE 红条。
	localCol, rivalCol := "blue", "red"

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

	// ── JR / CLEAR GAUGE 三行面板（与普通难度同一坐标，修复原先两行底座 + 判定行挤压错位）──
	if d.two {
		a.drawDemoRfGaugeBlock(c, h, rs, 1, rivalCol, true, 354, 360, false)
	}
	danger := rs.Life[0].Danger() || rs.RateTenths[0] < 300
	a.drawDemoRfGaugeBlock(c, h, rs, 0, localCol, false, 947, 968, danger)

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
}
