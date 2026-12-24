package ui

// v3.60：悠久（6 代）HARD 难度 DANGER 覆层（官方 gmparts danger / danger_eff / danger_font）。
//
// 依据 RecollectBeat crates/rbrender/src/renderer.rs DangerState 与 frame.rs：
//   - 判定：HARD 且本地侧 HP ≤ 30% 为危险（demoRFLife.Danger），显示 callback 20 拍渐入、
//     隐藏 callback 20 拍渐出；danger（DANGER! 滚动字带）alpha = step/20 渐入、1−step/20 渐出，
//     danger_eff（四周红黑渐变边框）在可见期间 effectAlpha 恒为 1（隐藏时与 danger 同步渐出）。
//   - 字带：danger_font（306×54，有效 304×52）两条水平带中心 y=126 / 1176，整幅从 x=780 起
//     每拍左移 5.2343px（60 帧为一周期），同带内每 304px 重复平铺并裁在 768×1360 场地内。
//   - 边框：danger_eff_00..03 四张（770×102 / 70×944 含 1px 外边距）分别贴 768×1360 场地的
//     上(0,0,768,100)、下(0,1260,768,100)、左(0,209,68,942)、右(700,209,68,942)。

const (
	demoRFDangerRampTicks = 20
	demoRFDangerFontW     = 768.0
	demoRFDangerFontH     = 1360.0
	demoRFDangerBandTop   = 126.0
	demoRFDangerBandBot   = 1176.0
	demoRFDangerScrollX0  = 780.0
	demoRFDangerScrollPx  = 5.2343
	demoRFDangerFontStep  = 304.0
	demoRFDangerFontImgW  = 306.0
	demoRFDangerFontImgH  = 54.0
	demoRFDangerSideTop   = 209.0
	demoRFDangerSideH     = 942.0
	demoRFDangerSideW     = 68.0
)

// demoRFDangerState 对齐 RecollectBeat DangerState：show/hide 各 20 拍斜坡，舞台时钟回退时重置。
type demoRFDangerState struct {
	visible  bool
	hiding   bool
	step     int
	lastTick int
	hasTick  bool
}

// advance 每帧推进一次（同一 tick 只推进一次，暂停冻结不重复累计），返回 (dangerAlpha, effectAlpha)。
func (s *demoRFDangerState) advance(tick int, wanted bool) (float32, float32) {
	if s == nil {
		return 0, 0
	}
	if s.hasTick && s.lastTick == tick {
		return s.alpha()
	}
	if s.hasTick && tick < s.lastTick {
		*s = demoRFDangerState{}
	}
	s.lastTick = tick
	s.hasTick = true
	if wanted {
		if !s.visible || s.hiding {
			s.visible = true
			s.hiding = false
			s.step = 0
		} else if s.step < demoRFDangerRampTicks {
			s.step++
		}
	} else if s.visible {
		if !s.hiding {
			s.hiding = true
			s.step = 0
		} else if s.step+1 >= demoRFDangerRampTicks {
			s.visible = false
			s.hiding = false
			s.step = 0
		} else {
			s.step++
		}
	}
	return s.alpha()
}

func (s *demoRFDangerState) alpha() (float32, float32) {
	if s == nil || !s.visible {
		return 0, 0
	}
	ramp := demoClamp01F(float32(s.step) / demoRFDangerRampTicks)
	if s.hiding {
		return 1 - ramp, 1 - ramp
	}
	return ramp, 1
}

// demoRFDangerWanted 是 DANGER 触发条件：仅悠久皮肤 HARD 难度且本地（YOU）HP ≤ 30%。
func demoRFDangerWanted(hard, reflesia bool, life demoRFLife) bool {
	return hard && reflesia && life.Danger()
}

// demoRFDangerFontX 返回 tick 时 DANGER! 字带起点 x（官方 780 → 471.2 / 60 帧）。
func demoRFDangerFontX(tick int) float64 {
	if tick < 0 {
		tick = 0
	}
	return demoRFDangerScrollX0 - demoRFDangerScrollPx*float64(tick)
}

// demoRFDangerBandXs 返回 tick 时一条字带上全部 danger_font 中心点 x（以 304 为步距平铺，
// 覆盖 [−152, 768+152]，与 RecollectBeat danger_bands 完全一致）。
func demoRFDangerBandXs(tick int) []float64 {
	x0 := demoRFDangerFontX(tick)
	var xs []float64
	for x := x0 - demoRFDangerFontStep*3; x < demoRFDangerFontW+demoRFDangerFontStep/2; x += demoRFDangerFontStep {
		xs = append(xs, x)
	}
	return xs
}

// drawDemoRFDanger6 绘制 DANGER 覆层（字带 alpha；边框 effectAlpha）。返回是否实际绘制。
func (a *App) drawDemoRFDanger6(c *canvas, h demoRfHud6, tick int, alpha, effectAlpha float32) bool {
	if c == nil || c.r == nil {
		return false
	}
	drawn := false
	if alpha > 0 && c.r.HasImage("rf/danger_font") {
		c.r.PushClip(rect(h.x(0), h.y(0), h.x(demoRFDangerFontW), h.y(demoRFDangerFontH)))
		xs := demoRFDangerBandXs(tick)
		fw, fh := float64(demoRFDangerFontImgW)*h.s, float64(demoRFDangerFontImgH)*h.s
		for _, band := range [2]float64{demoRFDangerBandTop, demoRFDangerBandBot} {
			cy := h.y(band)
			for _, x := range xs {
				cx := h.x(x)
				c.r.DrawImageOpacity("rf/danger_font", rect(cx-float32(fw/2), cy-float32(fh/2), float32(fw), float32(fh)), alpha)
			}
		}
		c.r.PopClip()
		drawn = true
	}
	if effectAlpha > 0 {
		drawStrip := func(asset string, x, y, w, hh float64) {
			if !c.r.HasImage(asset) {
				return
			}
			c.r.DrawImageOpacity(asset,
				rect(h.x(x), h.y(y), float32(w*h.s), float32(hh*h.s)), effectAlpha)
			drawn = true
		}
		drawStrip("rf/danger_eff_00", 0, 0, demoRFW, 100)
		drawStrip("rf/danger_eff_01", 0, demoRFH-100, demoRFW, 100)
		drawStrip("rf/danger_eff_02", 0, demoRFDangerSideTop, demoRFDangerSideW, demoRFDangerSideH)
		drawStrip("rf/danger_eff_03", demoRFW-demoRFDangerSideW, demoRFDangerSideTop, demoRFDangerSideW, demoRFDangerSideH)
	}
	return drawn
}

// drawDemoRFDangerOverlay 在悠久 HARD HUD 之后推进并绘制 DANGER 覆层。
func (a *App) drawDemoRFDangerOverlay(c *canvas, h demoRfHud6, L demoLayout, rs demoRFStats) {
	d := a.demo
	if d == nil {
		return
	}
	tick := int(d.animT * 60)
	wanted := demoRFDangerWanted(L.hard, d.isReflesia(), rs.Life[0])
	alpha, effectAlpha := d.danger.advance(tick, wanted)
	if alpha <= 0 && effectAlpha <= 0 {
		return
	}
	a.drawDemoRFDanger6(c, h, tick, alpha, effectAlpha)
}
