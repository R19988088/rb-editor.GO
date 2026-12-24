package ui

// v3.43：6 代官方 gmexp_effect.ifs「exp_damage」——判定 MISS 时的受伤碎裂特效。
//
// 触发证据（reflecbeat.dll 纯静态反汇编）：
//   - 判定结果处理入口 0x10153a50(playerObj, judgeKind, side, ...)：judgeKind 取 0..4（4=MISS）全走同一入口，
//     不跳过 MISS；内部调 0x10148980(slot, judge, ...) → 0x10165540(side, noteType, judge) 取记录号 → 0x10164c30(slot, recIdx)。
//   - 0x10165540 的记录号映射（record = 0x1036bfd8 表）：
//     side=0：judge 0/1/2 → rec5 exp1_just，3 → rec7 exp_keep，4 → rec8 exp_damage（noteType==3 → rec6 exp1_bigbang，MISS 仍 rec8）
//     side=1：judge 0/1/2 → rec9 exp1_just，3 → rec11 exp_keep，4 → rec12 exp_damage（noteType==3 → rec10 exp1_bigbang，MISS 仍 rec12）
//   - 记录表 rec8/rec12：f1=36（gmexp_effect.ifs）、name=exp_damage、f5=70（最高层优先级）。
//   - gmexp_effect_ifs/afp/afplist.xml：exp_damage 共 16 个 shape（geo id 5,8,11,14,...,50）；shape5/shape8 为 112 字节空 shape，
//     其余 14 个为四边形 + 贴图 exp_damage_00..13（geo 宽 = PNG 宽 − 2：180,100,200,210,220,250×8,220，单位 1/640 屏宽）。
//   - 帧率：afp 头 +0x18=0xf000 → ×1/1024 = 60.0fps（与 v3.42 同一实证链）。
const (
	demoRFExpDamageFrames = 16
	demoRFExpDamageFPS    = 60.0
)

// demoRFExpDamageFrame 是一帧 exp_damage：空 shape 帧 asset==""；其余为贴图名 + geo 原生宽高（1/640 屏宽单位）。
type demoRFExpDamageFrame struct {
	asset string
	w, h  float32
}

// demoRFExpDamageSeq 是 gmexp_effect.ifs exp_damage 的 16 个 shape 顺序：前两帧空 shape，随后 exp_damage_00..13。
var demoRFExpDamageSeq = [demoRFExpDamageFrames]demoRFExpDamageFrame{
	{},
	{},
	{"rf/exp_damage_00", 180, 180},
	{"rf/exp_damage_01", 100, 100},
	{"rf/exp_damage_02", 200, 200},
	{"rf/exp_damage_03", 210, 210},
	{"rf/exp_damage_04", 220, 220},
	{"rf/exp_damage_05", 250, 250},
	{"rf/exp_damage_06", 250, 250},
	{"rf/exp_damage_07", 250, 250},
	{"rf/exp_damage_08", 250, 250},
	{"rf/exp_damage_09", 250, 250},
	{"rf/exp_damage_10", 250, 250},
	{"rf/exp_damage_11", 250, 250},
	{"rf/exp_damage_12", 250, 250},
	{"rf/exp_damage_13", 220, 220},
}

// demoRFExpDamageAsset 返回 MISS 后 age 秒对应的 exp_damage 帧：空 shape 帧返回 ("",0,0,true)，出序列返回 ok=false。
func demoRFExpDamageAsset(age float64) (asset string, wUX, hUX float32, inSeq bool) {
	fi := int(age * demoRFExpDamageFPS)
	if age < 0 || fi < 0 || fi >= demoRFExpDamageFrames {
		return "", 0, 0, false
	}
	fr := demoRFExpDamageSeq[fi]
	return fr.asset, fr.w, fr.h, true
}

// drawDemoRFExpDamageFx 在判定点画 gmexp_effect exp_damage 单帧（加法混合，与 exp1_just/exp1_bigbang 同口径：
// 以判定点为四边形中心、按 geo 原生尺寸等比绘制）。返回 false 表示本帧无贴图或已播完。
func (a *App) drawDemoRFExpDamageFx(c *canvas, L demoLayout, f demoFx, age float64) bool {
	if c == nil || c.r == nil {
		return false
	}
	asset, wUX, hUX, inSeq := demoRFExpDamageAsset(age)
	if !inSeq {
		return false
	}
	if asset == "" {
		return true // 空 shape 帧：序列内，本帧无贴图
	}
	if !c.r.HasImage(asset) {
		return false
	}
	v := L.view(f.side)
	x, y := v.pt(f.x, f.y)
	unit := v.runX() / 640.0
	w, h := wUX*unit, hUX*unit
	c.r.SetAdditive(true)
	c.pushRotate(x, y, demoRotateDeg(v))
	c.r.DrawImageOpacity(asset, rect(-w/2, -h/2, w, h), 1)
	c.resetTransform()
	c.r.SetAdditive(false)
	return true
}
