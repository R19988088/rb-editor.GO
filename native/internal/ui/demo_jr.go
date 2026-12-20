package ui

import (
	"fmt"
	"math"

	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
	"rbeditor/internal/render"
)

// JustReflec（金色加分音符）自动演奏表现：v3.11 按 libandroid_platform.so v1.2.0 反推落地。
//
// buildSceneSnapshot（so_decompiled_v120.c 约 71568–72100）里 JustReflec（LiveNote+0x79）
// 会持续发射两类场景元素：
//   - jrAttack(11)：跟着金色音符折返轨迹的拱形光弧，半径 = 音符半径 × 1.875，朝向沿轨迹切线；
//     普通音符发射到轨迹越过判定线 y=1 后再走 79.42/runway（.rodata 0x123ed8=79.42）为止，
//     alpha 由起飞后 160ms 渐入。
//   - jrSparkle(20)：金色星芒拖尾，按 16667µs（60Hz）步进，在最近 444444µs 窗口内每步用
//     SplitMix64 哈希（noteIndex<<32 ^ step）决定偏移 ±音符半径、尺寸 0.42+0.14·rand（≤0.56）、
//     变体 hash%3；alpha=0.8×(1−age/444444)，衰减到音符半径 0→ 命中后 444ms 淡出。
//
// 命中瞬间（launchJrChildren / spawnChildren / launchAutoJr）：玩家左右横滑金色音符把它甩出去，
// 随后生成 “Jr 子球” 沿场地两侧折返墙 lane=±2 加速飞向对方判定线（.so 里子音符 y0 由父音符
// 命中点给出、lane=±2，从己方半场高速冲过网）。演示模式没有谱面预置子音符，因此每次 JustReflec
// 命中都按同一套参数即时合成：横滑（单方向）→ 加速折返攻击球 → 对方判定线金色命中星爆。

const (
	// 场景元素参数（buildSceneSnapshot JR 块）
	demoJrAttackScale    = 1.875 // 半径 = 音符半径 × 1.875
	demoJrTailCourtUnits = 79.42 // jrAttack 越过判定线后的最大飞行量（court 单位，.rodata 0x123ed8）
	demoJrSparkleStepMS  = 16.667
	demoJrSparkleLifeMS  = 444.444
	demoJrSparkleBase    = 0.42 // .rodata 0x123e08
	demoJrSparkleSpan    = 0.14 // .rodata 0x124060
	demoJrSparkleMax     = 0.56 // .rodata 0x1240d8
	demoJrSparkleAlpha   = 0.8  // .rodata 0x124170
	demoJrFadeInMS       = 160.0

	// 横滑 + 攻击球时间线（秒，动画时钟 animT）
	demoJrSlideDur    = 0.20 // 金色音符沿判定线横滑
	demoJrSlideDist   = 0.22 // 横滑距离（court x）
	demoJrBallDelay   = 0.20 // 横滑结束即发射攻击球
	demoJrBallDur     = 0.52 // 攻击球飞到对方判定线（二次加速）
	demoJrImpactDur   = 0.28 // 对方判定线命中星爆
	demoJrBallLaneMag = 2    // .so launchJrChildren: 普通子音符 lane=±2（两次折返撞墙）
)

// demoJrFx 是一次 JustReflec 命中触发的横滑 + 攻击球表现（属于 demoState，随 seek/pause/restart 清理）。
type demoJrFx struct {
	t0      float64 // 命中时的 animT（秒）
	x, y    float64 // 金色音符命中点（court，攻击方视角）
	side    chart.Side
	dir     int // 横滑/折返方向 -1/+1
	targetX float64
	seed    uint32
}

func demoJrHash(seed uint32, step int64) uint64 {
	x := (uint64(step) ^ (uint64(seed) << 32)) + 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// demoJrAttackEndMS 是 jrAttack 光弧持续到的谱面毫秒：越过判定线 79.42/runway 为止
// （对应 .so：hitUs + (t_y(1+79.42/runway)−hitUs)·...，普通音符 yEnd=1）。
func demoJrAttackEndMS(o *demoObj) float64 {
	if o == nil {
		return 0
	}
	tr := &o.head
	if tr.hit <= tr.start || tr.yEnd <= demoYStart {
		return tr.hit
	}
	over := demoJrTailCourtUnits / demoRunway
	tailK := 1 + over/(tr.yEnd-demoYStart)
	return tr.hit + (tailK-1)*(tr.hit-tr.start)
}

// posAtExactK 是展开进度 k 处的位置（不夹端点，允许 k>1 让音符越过判定线继续飞，供 jrAttack 尾段用）。
func (t *demoTraj) posAtExactK(k float64) (x, y float64) {
	if t.hit <= t.start {
		return demoClamp(t.x1, t.c, 1-t.c), t.yEnd
	}
	u := t.u0 + (t.u1-t.u0)*k
	return t.c + t.p*demoFold(u), demoYStart + (t.yEnd-demoYStart)*k
}

// demoJrArcDeg 把屏幕速度方向换成 jrAttack 贴图的旋转角：贴图默认拱顶朝上（−90°），
// 旋转 deg 后拱顶对准运动方向 (dx,dy)。
func demoJrArcDeg(dx, dy float32) float32 {
	if math.Hypot(float64(dx), float64(dy)) < 1e-5 {
		return 0
	}
	return float32(math.Atan2(float64(dy), float64(dx))*180/math.Pi) + 90
}

// demoJrSlideX 返回横滑阶段 court.x：沿命中点向 dir 方向滑出 demoJrSlideDist，ease-out 收敛并夹在墙内。
func demoJrSlideX(f demoJrFx, age float64) float64 {
	u := demoClamp(age/demoJrSlideDur, 0, 1)
	e := 1 - math.Pow(1-u, 2.4)
	return demoClamp(f.x+float64(f.dir)*demoJrSlideDist*e, demoCurve, 1-demoCurve)
}

// demoJrBallPos 返回攻击球位置（攻击方 court 坐标）：
//   - y 从 1（己方判定线）加速冲到 0（对方判定线）：p = u^1.62；
//   - x 复刻 FoldedFlight lane=±2 折返：x0=横滑终点，x1=目标轨，途中左右各撞一次墙；
//   - age < demoJrBallDelay 时尚未发射，ok=false。
func demoJrBallPos(f demoJrFx, age float64) (x, y float64, ok bool, frac float64) {
	if age < demoJrBallDelay {
		return 0, 0, false, 0
	}
	u := (age - demoJrBallDelay) / demoJrBallDur
	if u > 1 {
		u = 1
	}
	if u < 0 {
		u = 0
	}
	p := math.Pow(u, 1.62)
	c := demoCurve
	span := 1 - 2*c
	x0 := demoJrSlideX(f, demoJrSlideDur)
	x1 := demoClamp(f.targetX, c, 1-c)
	u0 := demoClamp((x0-c)/span, 0, 1)
	u1 := demoClamp((x1-c)/span, 0, 1)
	lane := demoJrBallLaneMag * f.dir
	if lane&1 != 0 {
		u1 = 1 - u1
	}
	u1 += float64(lane)
	x = c + span*demoFold(u0+(u1-u0)*p)
	y = 1 - p
	return x, y, true, u
}

// gmDrawJRPuck 画 JustReflec 金色圆盘（goldPuck(10)，按所属侧取红/蓝配色金盘）。
func (a *App) gmDrawJRPuck(c *canvas, blue bool, cx, cy, sz, opacity float32) bool {
	if c == nil || c.r == nil || sz <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	px := gmBakePx(c, sz)
	sp := sk.Puck(gameskin.GoldPuck, blue, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("jrgold/%d/%d", b2i(blue), px)
	return a.gmDraw(c, key, sp, rect(cx-sz/2, cy-sz/2, sz, sz), opacity)
}

// gmDrawJrAttack 画 jrAttack(11) 弧形光束（加法发光）。
func (a *App) gmDrawJrAttack(c *canvas, blue bool, cx, cy, diam, opacity, deg float32) bool {
	if c == nil || c.r == nil || diam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	px := gmBakePx(c, diam)
	sp := sk.Effect(gameskin.JrAttack, blue, 0, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/jrattack/%d/%d", b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, diam, diam, opacity, deg)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawJrSparkle 画 jrSparkle(20) 四角星芒（variant 0 大 / 1 中 / 2 小，加法发光）。
func (a *App) gmDrawJrSparkle(c *canvas, blue bool, variant uint32, cx, cy, diam, opacity, deg float32) bool {
	if c == nil || c.r == nil || diam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	if variant > 2 {
		variant = 2
	}
	px := gmBakePx(c, diam)
	sp := sk.Effect(gameskin.JrSparkle, blue, variant, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/jrsparkle/%d/%d/%d", b2i(blue), variant, px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, diam, diam, opacity, deg)
	c.r.SetAdditive(false)
	return ok
}

// drawDemoJRTrail 画飞行中金色 JustReflec 音符的 jrAttack 光弧与 jrSparkle 60Hz 星芒拖尾；
// 星芒在命中后 444ms 内继续按旧粒子淡出（与 .so 场景元素生命周期一致）。
func (a *App) drawDemoJRTrail(c *canvas, L demoLayout, t float64) {
	d := a.demo
	if d == nil || c.r == nil {
		return
	}
	sk := a.gmSkin()
	if sk == nil {
		return
	}
	for i := range d.notes {
		o := &d.notes[i]
		if !o.jreflec || o.top || o.kind != demoObjNote || o.head.hit <= o.head.start {
			continue
		}
		v := L.view(o.side)
		blue := o.side == chart.SideBlue
		sz := L.noteSize(o.side, o.size)

		// jrAttack(11)：沿折返轨迹切线朝向，起飞 160ms 渐入，飞到判定线外 79.42/runway 截止。
		if t >= o.head.start {
			if endMS := demoJrAttackEndMS(o); t <= endMS {
				k := o.head.kAt(t)
				x, y := o.head.posAtExactK(k)
				sx, sy := v.pt(x, y)
				x2, y2 := o.head.posAtExactK(k + 0.012)
				sx2, sy2 := v.pt(x2, y2)
				deg := demoJrArcDeg(sx2-sx, sy2-sy)
				alpha := demoClamp01F(float32((t - o.head.start) / demoJrFadeInMS))
				if alpha > 0.001 {
					a.gmDrawJrAttack(c, blue, sx, sy, sz*demoJrAttackScale, alpha*0.9, deg)
				}
			}
		}

		// jrSparkle(20)：窗口 [max(start, now−444), min(hit, now)] 内每 16.667ms 发射一颗。
		if t < o.head.start || t > o.head.hit+demoJrSparkleLifeMS {
			continue
		}
		winEnd := math.Min(o.head.hit, t)
		winStart := math.Max(o.head.start, t-demoJrSparkleLifeMS)
		if winEnd <= winStart {
			continue
		}
		step0 := math.Ceil(winStart/demoJrSparkleStepMS - 1e-9)
		for step := step0; step*demoJrSparkleStepMS <= winEnd+1e-9; step++ {
			st := step * demoJrSparkleStepMS
			age := t - st
			if age < 0 || age > demoJrSparkleLifeMS {
				continue
			}
			h := demoJrHash(uint32(i+1), int64(step))
			kk := demoClamp(o.head.kAt(st), 0, 1)
			x, y := o.head.posAtK(kk)
			// 偏移 ±音符半径（.so LiveNote+0xc0 = 0.05625）
			const rad = 0.05625
			rx := (float64(h&0xffff)/65535)*2 - 1
			ry := (float64((h>>16)&0xffff)/65535)*2 - 1
			x += rad * rx
			y += rad * ry
			sx, sy := v.pt(x, y)
			f := demoJrSparkleBase + (float64((h>>32)&0xffff)/65535)*demoJrSparkleSpan
			if f > demoJrSparkleMax {
				f = demoJrSparkleMax
			}
			variant := uint32(h % 3)
			alpha := float32(demoJrSparkleAlpha * (1 - age/demoJrSparkleLifeMS))
			a.gmDrawJrSparkle(c, blue, variant, sx, sy, sz*float32(f), alpha, 0)
		}
	}
}

// drawDemoJRFx 画 JustReflec 命中后的单方向横滑金盘 → 加速折返攻击球 → 对方判定线星爆。
func (a *App) drawDemoJRFx(c *canvas, L demoLayout) {
	d := a.demo
	if d == nil || d.phase != demoPlaying || c.r == nil {
		return
	}
	sk := a.gmSkin()
	if sk == nil {
		return
	}
	t := d.animT
	for i := range d.jrfx {
		f := &d.jrfx[i]
		age := t - f.t0
		if age < 0 || age >= demoJrLife {
			continue
		}
		v := L.view(f.side)
		blue := f.side == chart.SideBlue
		sz := L.noteSize(f.side, 36)
		r, g, b := demoRGB(f.side, true)

		// 阶段 1：金色音符沿判定线横滑（单方向，对应玩家左/右滑）。
		if age <= demoJrSlideDur {
			u := float32(demoClamp(age/demoJrSlideDur, 0, 1))
			xNow := demoJrSlideX(*f, age)
			sx0, sy := v.pt(f.x, 1.0)
			sx, _ := v.pt(xNow, 1.0)
			ease := 1 - (1-u)*(1-u)
			fade := 1 - float32(math.Pow(float64(u), 6))
			dx := sx - sx0

			// 横滑光带（加法发光）
			c.r.SetAdditive(true)
			c.r.DrawLine(sx0, sy, sx, sy, rgba(r, g, b, 0.30*fade), sz*0.72, render.CapRound, render.DashSolid)
			c.r.DrawLine(sx0, sy, sx, sy, rgba(1.0, 0.86, 0.45, 0.75*fade), sz*0.28, render.CapRound, render.DashSolid)
			c.r.DrawLine(sx0, sy, sx, sy, rgba(1.0, 0.98, 0.86, 0.9*fade), sz*0.09, render.CapRound, render.DashSolid)
			c.r.SetAdditive(false)

			// 横滑金盘 + jrAttack 光弧（拱顶指向横滑方向）
			deg := demoJrArcDeg(dx, 0)
			a.gmDrawJrAttack(c, blue, sx, sy, sz*demoJrAttackScale, 0.85*fade, deg)
			puckSz := sz * (1 + 0.10*ease)
			a.gmDrawJRPuck(c, blue, sx, sy, puckSz, fade)

			// 滑行尾迹星芒
			for k := 0; k < 5; k++ {
				hh := demoJrHash(f.seed+uint32(k), int64(age*120))
				back := float32(k+1) * 0.055 * ease
				px := sx - float32(f.dir)*v.runX()*back
				py := sy + (float32((hh&0x7ff)/2047)-0.5)*sz*0.55
				diam := sz * (0.30 + 0.16*float32((hh>>11)&0xff)/255)
				a.gmDrawJrSparkle(c, blue, 2, px, py, diam, 0.62*fade, 0)
			}
		}

		// 阶段 2：攻击球加速飞向对方判定线（二次折返撞墙）。
		if age >= demoJrBallDelay {
			ballEnd := demoJrBallDelay + demoJrBallDur
			if age < ballEnd {
				bx, by, ok, u := demoJrBallPos(*f, age)
				if ok {
					sx, sy := v.pt(bx, by)
					bx2, by2, _, _ := demoJrBallPos(*f, age+0.008)
					sx2, sy2 := v.pt(bx2, by2)
					deg := demoJrArcDeg(sx2-sx, sy2-sy)
					ballSz := sz * (1.08 + 0.34*float32(u))

					// 尾焰：沿前 90ms 轨迹回溯画渐隐光带
					c.r.SetAdditive(true)
					for k := 1; k <= 6; k++ {
						pa := age - float64(k)*0.015
						if pa < demoJrBallDelay {
							break
						}
						tx, ty, ok2, _ := demoJrBallPos(*f, pa)
						if !ok2 {
							continue
						}
						tsx, tsy := v.pt(tx, ty)
						alpha := float32(0.50 - 0.075*float64(k))
						c.r.DrawLine(tsx, tsy, sx, sy, rgba(r, g, b, alpha*0.55), ballSz*0.48, render.CapRound, render.DashSolid)
						c.r.DrawLine(tsx, tsy, sx, sy, rgba(1.0, 0.82, 0.36, alpha), ballSz*0.18, render.CapRound, render.DashSolid)
					}
					ghost := ballSz * 1.55
					c.r.FillEllipseRadialGradient(sx, sy, ghost, ghost, sx, sy, ghost,
						render.Stop{Pos: 0, Color: rgba(1.0, 0.88, 0.52, 0.38)},
						render.Stop{Pos: 0.45, Color: rgba(r, g, b, 0.24)},
						render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
					c.r.SetAdditive(false)

					// 光弧在球后，金盘压在上面
					a.gmDrawJrAttack(c, blue, sx, sy, ballSz*1.75, 0.90, deg)
					a.gmDrawJRPuck(c, blue, sx, sy, ballSz, 1)

					// 球体周围随机星芒（按 30Hz 取哈希，围绕球体散开）
					tick := int64(age * 30)
					for k := 0; k < 3; k++ {
						hh := demoJrHash(f.seed+100+uint32(k)*7, tick)
						ang := float64(hh&0xffff) / 65535 * math.Pi * 2
						rad := float64(ballSz) * (0.55 + 0.55*float64((hh>>16)&0xff)/255)
						px := sx + float32(math.Cos(ang)*rad)
						py := sy + float32(math.Sin(ang)*rad)
						variant := uint32(hh % 3)
						diam := ballSz * (0.26 + 0.18*float32((hh>>24)&0x7f)/127)
						a.gmDrawJrSparkle(c, blue, variant, px, py, diam, 0.72, 0)
					}
				}
			} else {
				// 阶段 3：命中对方判定线的金色星爆（不残留）。
				u := float32(demoClamp((age-ballEnd)/demoJrImpactDur, 0, 1))
				if u >= 1 {
					continue
				}
				sx, sy := v.pt(f.targetX, 0.0)
				fade := (1 - u) * (1 - u)
				base := float32(0.058) * v.runX()

				c.r.SetAdditive(true)
				rad := base * (1.2 + 1.4*u)
				c.r.FillEllipseRadialGradient(sx, sy, rad, rad, sx, sy, rad,
					render.Stop{Pos: 0, Color: rgba(1.0, 0.94, 0.70, 0.55*fade)},
					render.Stop{Pos: 0.5, Color: rgba(r, g, b, 0.28*fade)},
					render.Stop{Pos: 1, Color: rgba(r, g, b, 0)})
				rr := base * (0.6 + 1.9*u)
				c.r.StrokeEllipse(sx, sy, rr, rr, rgba(255, 240, 200, 0.85*fade), 2.4*(1-u)+0.6, render.DashSolid)
				c.r.StrokeEllipse(sx, sy, rr*1.2, rr*1.2, rgba(r, g, b, 0.55*fade), 3.4*(1-u)+0.6, render.DashSolid)
				if sp := sk.Effect(gameskin.ChordSunburst, blue, 0, gmBakePx(c, base*3.2)); sp != nil {
					diam := base * (2.4 + 2.6*u)
					key := fmt.Sprintf("fx/%d/%d/0/%d", gameskin.ChordSunburst, b2i(blue), gmBakePx(c, diam))
					a.gmDraw(c, key, sp, rect(sx-diam/2, sy-diam/2, diam, diam), fade*0.85)
				}
				c.r.SetAdditive(false)
				star := base * (2.2 + 3.4*u)
				a.gmDrawJrSparkle(c, blue, 0, sx, sy, star, fade, float32(u*90))
			}
		}
	}
}

// demoJrLife 是一次 JustReflec 横滑+攻击球表现的完整时长（秒）：球命中对方后的星爆结束即清理。
const demoJrLife = demoJrBallDelay + demoJrBallDur + demoJrImpactDur + 0.02

// demoJrFlickDir 决定一次 JustReflec 命中的横滑方向：向靠近的一侧边缘甩出；正中轨左右交替。
func demoJrFlickDir(x float64, jrCount int) int {
	if x < 0.5 {
		return -1
	}
	if x > 0.5 {
		return 1
	}
	if jrCount&1 == 0 {
		return -1
	}
	return 1
}
