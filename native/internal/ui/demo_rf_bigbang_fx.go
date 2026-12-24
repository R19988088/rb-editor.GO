package ui

// v3.30：6 代 BigBang 命中官方主特效 gmexp_00.ifs 「exp1_bigbang」。
//
// 之前 v3.27 只用 gmobject 的 ef_jc_bigbang_{00..02}（胶囊描边闪光）+ ef_jc_bigbang_or 橙爆；
// 继续解包 gmexp_00.ifs 发现官方 BigBang 命中还有一套 29 帧专属大特效（实机屏摄中
// 判定线上冲天的金色光柱）：
//
//	shape 5     空帧（起爆前）
//	shape10..40 ef_a_00..10  金色星屑喷发（150/200×100u）
//	shape56     eff_line_00  金色竖光柱 100×450u
//	shape59     fullcombo_eff_red 金色火焰柱 64×106u
//	shape62..101 ef_b_00..13 金色星环爆闪 280×280u（14 帧）
//	shape120    ef           320×240u 星芒十字爆
//
// 全部为黑底不透明 RGB（texturelist argb8888rev，alpha=255）→ 只走加法混合。
// 帧率按 libafp 实证 60fps（v3.42：AP2 头 +0x18=0xf000 → ×1/1024 = 60.0f）；29 帧 ≈ 0.483s，落在 demoFxLife 0.567s 内。
const (
	demoRFBigBangExpFrames = 29
	demoRFBigBangExpFPS    = 60.0
)

type demoRFBigBangExpFrame struct {
	asset string
	w, h  float32 // 官方 geo 四边形尺寸（640 宽口径）
}

// demoRFBigBangExpSeq 是 gmexp_00 exp1_bigbang 的 29 帧几何顺序与原生尺寸。
var demoRFBigBangExpSeq = [demoRFBigBangExpFrames]demoRFBigBangExpFrame{
	{}, // 0: shape5 空帧
	{"rf/ef_a_00", 150, 100},
	{"rf/ef_a_01", 150, 100},
	{"rf/ef_a_02", 200, 100},
	{"rf/ef_a_03", 200, 100},
	{"rf/ef_a_04", 200, 100},
	{"rf/ef_a_05", 200, 100},
	{"rf/ef_a_06", 150, 100},
	{"rf/ef_a_07", 150, 100},
	{"rf/ef_a_08", 200, 100},
	{"rf/ef_a_09", 200, 100},
	{"rf/ef_a_10", 200, 100},
	{"rf/eff_line_00", 100, 450},
	{"rf/fullcombo_eff_red", 64, 106},
	{"rf/ef_b_00", 280, 280},
	{"rf/ef_b_01", 280, 280},
	{"rf/ef_b_02", 280, 280},
	{"rf/ef_b_03", 280, 280},
	{"rf/ef_b_04", 280, 280},
	{"rf/ef_b_05", 280, 280},
	{"rf/ef_b_06", 280, 280},
	{"rf/ef_b_07", 280, 280},
	{"rf/ef_b_08", 280, 280},
	{"rf/ef_b_09", 280, 280},
	{"rf/ef_b_10", 280, 280},
	{"rf/ef_b_11", 280, 280},
	{"rf/ef_b_12", 280, 280},
	{"rf/ef_b_13", 280, 280},
	{"rf/ef", 320, 240},
}

// demoRFBigBangExpAsset 返回 age 秒对应的 exp1_bigbang 帧（空帧/播完返回 "",false）。
func demoRFBigBangExpAsset(age float64) (demoRFBigBangExpFrame, bool) {
	if age < 0 {
		return demoRFBigBangExpFrame{}, false
	}
	i := int(age * demoRFBigBangExpFPS)
	if i < 0 || i >= demoRFBigBangExpFrames || demoRFBigBangExpSeq[i].asset == "" {
		return demoRFBigBangExpFrame{}, false
	}
	return demoRFBigBangExpSeq[i], true
}

// drawDemoRFBigBangExpFx 画 gmexp_00 exp1_bigbang 官方 BigBang 主命中特效（加法混合）。
// 返回 false 表示当前帧无贴图/素材缺失。
func (a *App) drawDemoRFBigBangExpFx(c *canvas, L demoLayout, f demoFx, age float64, fo float32) bool {
	if c == nil || c.r == nil || fo <= 0 {
		return false
	}
	fr, ok := demoRFBigBangExpAsset(age)
	if !ok || !c.r.HasImage(fr.asset) {
		return false
	}
	v := L.view(f.side)
	sx, sy := v.pt(f.x, f.y)
	unit := v.runX() / 640.0
	w, h := fr.w*unit, fr.h*unit
	c.r.SetAdditive(true)
	c.pushRotate(sx, sy, demoRotateDeg(v))
	c.r.DrawImageOpacity(fr.asset, rect(-w/2, -h/2, w, h), 0.92*fo)
	c.resetTransform()
	c.r.SetAdditive(false)
	return true
}
