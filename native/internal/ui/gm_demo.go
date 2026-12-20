package ui

import (
	"fmt"
	"math"
	"sync"

	"rbeditor/internal/chart"
	"rbeditor/internal/gameskin"
	"rbeditor/internal/render"
)

// ── 游戏模式 classic 皮肤接入（v2.0）────────────────────────────────────────
//
// gameskin 包把 libandroid_platform.so 的 shader_2 精灵数学从官方图集
// （native/internal/assets/gm/）烘焙成直通 RGBA 精灵；这里按屏幕物理像素尺寸
// 取缓存并交给 Direct2D GPU 合成，旧的 parts/* 贴图保留为回落。

type gmRuntime struct {
	once sync.Once
	skin *gameskin.Skin
	err  error
}

func (a *App) gmSkin() *gameskin.Skin {
	if a.gmRT == nil {
		a.gmRT = &gmRuntime{}
	}
	a.gmRT.once.Do(func() {
		a.gmRT.skin, a.gmRT.err = gameskin.LoadClassic()
	})
	if a.gmRT.err != nil {
		return nil
	}
	return a.gmRT.skin
}

// gmBakePx 把 CSS 逻辑尺寸换算成物理像素并量化到 4px，控制精灵缓存数量。
func gmBakePx(c *canvas, logical float32) int {
	px := int(float64(logical*c.scale) + 0.5)
	q := (px + 3) / 4 * 4
	if q < 16 {
		q = 16
	}
	if q > 640 {
		q = 640
	}
	return q
}

// gmDraw 登记/复用烘焙精灵并绘制到 dst（opacity<1 时走 DrawImageOpacity）。
func (a *App) gmDraw(c *canvas, key string, sp *gameskin.Sprite, dst render.Rect, opacity float32) bool {
	if sp == nil || c.r == nil || dst.Empty() {
		return false
	}
	name := "gmsp/" + key
	if !c.r.HasImage(name) {
		c.r.PutImage(name, sp.W, sp.H, sp.Pix)
	}
	if opacity >= 0.999 {
		c.r.DrawImage(name, dst)
	} else {
		c.r.DrawImageOpacity(name, dst, demoClamp01F(opacity))
	}
	return true
}

// gmPutSprite 把烘焙精灵登记到渲染器（同名复用）并返回图片名，未就绪返回 ""。
func (a *App) gmPutSprite(c *canvas, key string, sp *gameskin.Sprite) string {
	if c == nil || c.r == nil || sp == nil {
		return ""
	}
	name := "gmsp/" + key
	if !c.r.HasImage(name) {
		c.r.PutImage(name, sp.W, sp.H, sp.Pix)
	}
	return name
}

// gmDrawRibbon 按 shader_2 ribbon() 画一条从 A(ax,ay)→B(bx,by) 的直段（屏幕 CSS 坐标）。
//   - width 为光带直径 diameter（CSS 逻辑 px）；本体 sprite 宽 width、规范高 32，沿段长拉伸；
//   - 段方向 dir=(dx,dy)/L；shader 局部轴 axis=(dir.y, -dir.x) 对应 canvas 旋转角
//     deg=atan2(-dx, dy)（局部 +y 对齐 A→B，局部 +x 对齐 axis）；
//   - dome（116u×54u，u=width/160）中心在端点外侧 27u：domeA 在 A 外侧（向 -dir，旋转 deg），
//     domeB 在 B 外侧（向 +dir，旋转 deg+180°）；端帽贴图平边贴在端点、圆拱朝外。
//
// 返回 false 表示未就绪/无渲染器/元素不支持，调用方走旧矢量回落。
func (a *App) gmDrawRibbon(c *canvas, el gameskin.Element, blue bool, variant uint32,
	ax, ay, bx, by, width, opacity float32, domeA, domeB bool) bool {
	if c == nil || c.r == nil || opacity <= 0 || width <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	dx, dy := float64(bx-ax), float64(by-ay)
	length := math.Hypot(dx, dy)
	if length < 0.5 {
		return false
	}
	bpx := gmBakePx(c, width)
	body := sk.RibbonBody(el, blue, variant, bpx)
	if body == nil {
		return false
	}
	bkey := fmt.Sprintf("rb/%d/%d/%d/%d", el, b2i(blue), variant, bpx)
	bodyName := a.gmPutSprite(c, bkey, body)
	if bodyName == "" {
		return false
	}
	deg := float32(math.Atan2(-dx, dy) * 180 / math.Pi)
	L := float32(length)
	midX, midY := (ax+bx)/2, (ay+by)/2
	c.pushRotate(midX, midY, deg)
	if opacity >= 0.999 {
		c.r.DrawImage(bodyName, rect(-width/2, -L/2, width, L))
	} else {
		c.r.DrawImageOpacity(bodyName, rect(-width/2, -L/2, width, L), demoClamp01F(opacity))
	}
	c.resetTransform()

	if domeA || domeB {
		if dome := sk.RibbonDome(el, blue, variant, bpx); dome != nil {
			dkey := fmt.Sprintf("rbd/%d/%d/%d/%d", el, b2i(blue), variant, bpx)
			if domeName := a.gmPutSprite(c, dkey, dome); domeName != "" {
				dw, dh := width*116.0/160.0, width*54.0/160.0
				ux, uy := float32(dx/length), float32(dy/length)
				drawDome := func(cx, cy, deg float32) {
					c.pushRotate(cx, cy, deg)
					if opacity >= 0.999 {
						c.r.DrawImage(domeName, rect(-dw/2, -dh/2, dw, dh))
					} else {
						c.r.DrawImageOpacity(domeName, rect(-dw/2, -dh/2, dw, dh), demoClamp01F(opacity))
					}
					c.resetTransform()
				}
				if domeA {
					drawDome(ax-ux*dh/2, ay-uy*dh/2, deg)
				}
				if domeB {
					drawDome(bx+ux*dh/2, by+uy*dh/2, deg+180)
				}
			}
		}
	}
	return true
}

// gmObjElement 按演示音符类型映射到 .so 的 sceneElement：
// 普通→normalPuck(8)、上排→topPuck(9)、长按→longCapBracket(15)、slide→slideHead*(24..26)；
// vertical（a842c csel）→ verticalPuck(21)；JustReflec/金色（o.jreflec 且非 TOP）→ goldPuck(10)。
func gmObjElement(o *demoObj) gameskin.Element {
	switch o.kind {
	case demoObjLong:
		return gameskin.LongCapBracket
	case demoObjSlide:
		if len(o.nodes) >= 2 {
			dx := o.nodes[1].x - o.nodes[0].x
			// .so buildSceneSnapshot 滑条头变体阈值：dx > 1e-9 → 右斜(26)，dx < −1e-9 → 左斜(24)，
			// 其余 → 直落(25)（.rodata 0x23f68=1e-9、0x24090=−1e-9）。
			if dx < -1e-9 {
				return gameskin.SlideHeadLeft
			}
			if dx > 1e-9 {
				return gameskin.SlideHeadRight
			}
		}
		return gameskin.SlideHeadStraight
	}
	if (o.jreflec || o.target) && !o.top {
		// JustReflec / 反射目标金色音符固定用圆形 goldPuck(10)：与编辑器预览的
		// justreflec_* / target_* 贴图一致。编辑器里勾选 VO 后放置的金色音符可能同时带
		// vo=true，若照 .so a842c 选 verticalGoldPuck(22) 会变成心形金盘，和预览不一致。
		return gameskin.GoldPuck
	}
	if o.vert {
		return gameskin.VerticalPuck
	}
	if o.top {
		return gameskin.TopPuck
	}
	return gameskin.NormalPuck
}

// gmDrawSimBurst 画同押（sim）音符的官方 chordSunburst（sceneElement=14）发光环。
// 反推依据：buildSceneSnapshot 在 LiveNote+0x7a==1（sim）时发 element 14，
// 直径系数 d5 = 1.55 + 0.1×剩余命中秒数（.rodata 0x23e48=1.55、0x23f20=0.1；
// 半径 = d5 × 音符半径，故直径 = d5 × 音符直径），贴图 gmParts1 rect(1376,4,1576,204)，
// shader 输出 vec4(rgb*coreColor.a, 0) → 加法发光。
func (a *App) gmDrawSimBurst(c *canvas, o *demoObj, cx, cy, sz, opacity float32) bool {
	if c == nil || c.r == nil || o == nil || sz <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	remaining := 0.0
	if a.demo != nil {
		remaining = (o.hitT - a.demo.now) / 1000.0
	}
	if remaining < 0 {
		remaining = 0
	}
	factor := 1.55 + 0.1*remaining
	diam := sz * float32(factor)
	px := gmBakePx(c, diam)
	blue := o.side == chart.SideBlue
	sp := sk.Effect(gameskin.ChordSunburst, blue, 0, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/%d/%d/0/%d", gameskin.ChordSunburst, b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDraw(c, key, sp, rect(cx-diam/2, cy-diam/2, diam, diam), opacity)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawNoteBorn 画 wallSpark(12, spriteVariant=0) 的 NoteBorn 光球（a719c）。
// .so：起飞后 220ms 内，在轨迹起点 (traj.x0, yStart) 发一个 gmParts2 光球，
// 半径 = min(0.4·frac+0.45, 0.85)·curve，alpha = (1−frac)·0.42；加法发光。
func (a *App) gmDrawNoteBorn(c *canvas, o *demoObj, cx, cy, diam, opacity float32) bool {
	if c == nil || c.r == nil || o == nil || diam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	blue := o.side == chart.SideBlue
	px := gmBakePx(c, diam)
	sp := sk.NoteBorn(blue, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("born/%d/%d", b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDraw(c, key, sp, rect(cx-diam/2, cy-diam/2, diam, diam), opacity)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawWallSpark 画 wallSpark(12, spriteVariant=1) 撞墙星芒（a7cc4）：
// shader_2 effect() 默认矩形（5 颗白芯星芒的拱形），输出 .rgb → 加法发光。
func (a *App) gmDrawWallSpark(c *canvas, blue bool, cx, cy, diam, opacity, deg float32) bool {
	if c == nil || c.r == nil || diam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	px := gmBakePx(c, diam)
	sp := sk.Effect(gameskin.WallSpark, blue, 1, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/%d/%d/1/%d", gameskin.WallSpark, b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, diam, diam, opacity, deg)
	c.r.SetAdditive(false)
	return ok
}

// demoLongTailFlareScale 是 longTailFlare(35) 相对音符直径的缩放：
// .so buildSceneSnapshot 中 a8d40 / a99c0 两处均取 .rodata 0x23d28 = 1.6129（1/0.62）。
const demoLongTailFlareScale = 1.6129

func demoLongTailFlareDiam(sz float32) float32 { return sz * demoLongTailFlareScale }

// gmDrawLongTailFlare 画长尾光 longTailFlare(35)（半径 = 音符半径 × 1.6129，加法发光）：
// slide 尾端 a8d40 与长按按住 a99c0 共用同一元素与缩放。
func (a *App) gmDrawLongTailFlare(c *canvas, o *demoObj, cx, cy, sz, opacity, deg float32) bool {
	if c == nil || c.r == nil || o == nil || sz <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	blue := o.side == chart.SideBlue
	fd := demoLongTailFlareDiam(sz)
	fpx := gmBakePx(c, fd)
	fl := sk.Effect(gameskin.LongTailFlare, blue, 0, fpx)
	if fl == nil {
		return false
	}
	fkey := fmt.Sprintf("fx/%d/%d/0/%d", gameskin.LongTailFlare, b2i(blue), fpx)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, fkey, fl, cx, cy, fd, fd, opacity, deg)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawSlideTail 画 slide 尾端的 longCapBracket(15, variant=1) 彩虹弧帽（a8cd4），
// 以及闪烁时叠在尾端的 longTailFlare(35)（a8d40，直径 ×1.6129，加法发光）。
func (a *App) gmDrawSlideTail(c *canvas, o *demoObj, cx, cy, sz, opacity, deg float32, flicker bool) bool {
	if c == nil || c.r == nil || o == nil || sz <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	blue := o.side == chart.SideBlue
	px := gmBakePx(c, sz)
	br := sk.LongCap(gameskin.LongCapBracket, blue, 1, px)
	if br == nil {
		return false
	}
	key := fmt.Sprintf("cap/%d/%d/1/%d", gameskin.LongCapBracket, b2i(blue), px)
	ok := a.gmDrawSpriteRot(c, key, br, cx, cy, sz, sz, opacity, deg)
	if flicker {
		a.gmDrawLongTailFlare(c, o, cx, cy, sz, opacity, deg)
	}
	return ok
}

// gmDrawSlideSop 画 slide 飞行中的官方 slideSop（sceneElement=27）光环。
// 反推依据：buildSceneSnapshot 在 slideHead（24/25/26）且 LiveNote state != 3 时紧接着
// 音符头发 element 27；位置与半径同音符头（LiveNote+0xc0），angle = side==1 ? π : 0；
// spriteVariant：slideHeadLeft(24)→1、slideHeadRight(26)→2、straight(25)→0。
func (a *App) gmDrawSlideSop(c *canvas, o *demoObj, cx, cy, sz, opacity float32) bool {
	if c == nil || c.r == nil || o == nil || o.kind != demoObjSlide || sz <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	variant := uint32(0)
	switch gmObjElement(o) {
	case gameskin.SlideHeadLeft:
		variant = 1
	case gameskin.SlideHeadRight:
		variant = 2
	}
	blue := o.side == chart.SideBlue
	px := gmBakePx(c, sz)
	sp := sk.Effect(gameskin.SlideSop, blue, variant, px)
	if sp == nil {
		return false
	}
	rot := float32(0)
	if blue {
		rot = 180
	}
	key := fmt.Sprintf("fx/%d/%d/%d/%d", gameskin.SlideSop, b2i(blue), variant, px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, sz, sz, opacity, rot)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawHoldRing 画长按按住环 holdJudgmentRing(16) / slideHoldRing(34)（sceneElement a8aa4）。
// .so：半径 = LiveNote 半径 × 1.8125（直径 = 音符直径 × 1.8125）；变体 [sp+0x2ac] ∈ 0..4；
// 角 = 随机角 [sp+0x2b0] + 基底角（红 0 / 蓝 π），slide 取 −随机角 + 基底角；
// shader_2 effect() 对这两个元素取 .rgb → 加法发光。
func (a *App) gmDrawHoldRing(c *canvas, o *demoObj, cx, cy, sz, opacity float32, slide bool) bool {
	if c == nil || c.r == nil || o == nil || sz <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	el := gameskin.HoldJudgmentRing
	if slide {
		el = gameskin.SlideHoldRing
	}
	blue := o.side == chart.SideBlue
	variant := o.ringVar
	if variant > 4 {
		variant = 4
	}
	diam := sz * 1.8125
	px := gmBakePx(c, diam)
	sp := sk.Effect(el, blue, variant, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("ring/%d/%d/%d/%d", el, b2i(blue), variant, px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, diam, diam, opacity, demoHoldRingDeg(o, blue, slide))
	c.r.SetAdditive(false)
	return ok
}

// demoHoldRingDeg 按住环的屏幕旋转角（屏幕顺时针，度）：
// .so a8aa4：angle = (kind==slide ? −[sp+0x2b0] : [sp+0x2b0]) + [sp+0x280]；
// [sp+0x2b0] 是 [0,2π) 的随机角（a6ae0），[sp+0x280] 是红 0 / 蓝 π 的基底角。
func demoHoldRingDeg(o *demoObj, blue, slide bool) float32 {
	if o == nil {
		return 0
	}
	deg := float64(o.ringAng) * 180 / math.Pi
	if slide {
		deg = -deg
	}
	if blue {
		deg += 180
	}
	deg = math.Mod(deg, 360)
	if deg < 0 {
		deg += 360
	}
	return float32(deg)
}

// gmDrawSpriteRot 在中心 (cx,cy) 以 deg（屏幕顺时针，度）旋转绘制已经烘焙好的官方精灵。
func (a *App) gmDrawSpriteRot(c *canvas, key string, sp *gameskin.Sprite, cx, cy, w, h, opacity, deg float32) bool {
	if sp == nil || c == nil || c.r == nil {
		return false
	}
	name := a.gmPutSprite(c, key, sp)
	if name == "" {
		return false
	}
	var dst render.Rect
	if deg != 0 {
		// pushRotate 把变换设为「先绕原点旋转、再平移到 (cx,cy)」，因此这里必须用
		// 以原点为中心的局部坐标；再传屏幕坐标会被二次平移/旋转（v2.2 越界红球 bug）。
		c.pushRotate(cx, cy, deg)
		defer c.resetTransform()
		dst = rect(-w/2, -h/2, w, h)
	} else {
		dst = rect(cx-w/2, cy-h/2, w, h)
	}
	if opacity >= 0.999 {
		c.r.DrawImage(name, dst)
	} else {
		c.r.DrawImageOpacity(name, dst, demoClamp01F(opacity))
	}
	return true
}

// demoLongCapDeg 反推自 buildSceneSnapshot 长按帽（longCapBracket）朝向：
// 非 vertical 长按的朝向 = 轨迹切线角(at)；加上 .rodata 0x23d88 = −π/2 得到 sprite 局部轴角，
// 即长按帽的「宽边」（local x）始终垂直于长按光带方向；vertical 长按用固定 0（蓝方再加 π）。
// 这里直接在屏幕坐标里取 k 处切线，2P 镜像场由 v.pt 自动翻转，返回值即 canvas 旋转角（度）。
func demoLongCapDeg(L demoLayout, o *demoObj, k float64) float32 {
	if o == nil || o.head.yEnd <= 0 {
		return 0
	}
	const eps = 0.002
	k1 := k
	if k1 < 0 {
		k1 = 0
	} else if k1 > 1 {
		k1 = 1
	}
	k0 := k1 - eps
	if k0 < 0 {
		k0 = 0
	}
	if k1-k0 < 1e-6 {
		k1 = k0 + eps
		if k1 > 1 {
			k1 = 1
		}
	}
	x0, y0 := o.head.posAtK(k0)
	x1, y1 := o.head.posAtK(k1)
	v := L.view(o.side)
	sx0, sy0 := v.pt(x0, y0)
	sx1, sy1 := v.pt(x1, y1)
	dx, dy := float64(sx1-sx0), float64(sy1-sy0)
	if math.Hypot(dx, dy) < 1e-7 {
		return 0
	}
	return float32((math.Atan2(dy, dx) - math.Pi/2) * 180 / math.Pi)
}

// gmDrawNoteHead 用官方图集烘焙的音符头/长按帽替换旧的 parts/* 贴图。
// angleDeg：长按帽的屏幕旋转角（由 demoLongCapDeg 算出，切线 − π/2）；其它音符忽略该参数。
// 朝向已按 .so buildSceneSnapshot 对齐：
//   - normalPuck / topPuck / slideHead*：场景实例 angle = side==1 ? π : 0（蓝方整体旋转 180°）；
//   - 长按头 longCapBracket(15) variant 0/2（带音符+底弧，TOP=2）或 verticalLongCap(23)：
//     angle = 轨迹切线 − π/2（a9924）；长按尾是单独的 longCapBracket variant 1/3 拱形
//     （a9838，见 gmDrawLongTail），两者是 .so 在尾/头两个不同位置发的两层。
func (a *App) gmDrawNoteHead(c *canvas, o *demoObj, cx, cy, sz, opacity, angleDeg float32) bool {
	if c.r == nil {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	blue := o.side == chart.SideBlue
	px := gmBakePx(c, sz)
	el := gmObjElement(o)
	if el == gameskin.LongCapBracket {
		// .so helper a9924（头端）：longCapBracket(15) variant 0/2 或 verticalLongCap(23) variant 0。
		capEl := el
		capVar := uint32(0)
		if o.top {
			capVar = 2
		}
		if o.vert {
			// .so helper a9924：LiveNote+0x7c!=0 → csel w1=23 (verticalLongCap)，variant 0。
			capEl = gameskin.VerticalLongCap
		}
		capSp := sk.LongCap(capEl, blue, capVar, px)
		if capSp == nil {
			return false
		}
		key := fmt.Sprintf("cap/%d/%d/%d/%d", capEl, b2i(blue), capVar, px)
		return a.gmDrawSpriteRot(c, key, capSp, cx, cy, sz, sz, opacity, angleDeg)
	}
	sp := sk.Puck(el, blue, px)
	if sp == nil {
		return false
	}
	// .so：蓝方（side==1）note 实例 angle = π，红方 = 0。
	rot := angleDeg
	if blue {
		rot += 180
	}
	if rot >= 360 {
		rot -= 360
	}
	key := fmt.Sprintf("puck/%d/%d/%d", el, b2i(blue), px)
	return a.gmDrawSpriteRot(c, key, sp, cx, cy, sz, sz, opacity, rot)
}

// gmDrawLongTail 画长按尾端的拱形帽：.so helper a9838 在尾点固定发
// longCapBracket(15) variant 1（TOP=3），无音符、只有拱环；vertical 长按的尾帽
// 也是 longCapBracket(15)（只有头端 a9924 才切到 verticalLongCap(23)）。
// 角度同样取轨迹切线 − π/2，和头端一致，拱口朝向光带内部。
func (a *App) gmDrawLongTail(c *canvas, o *demoObj, cx, cy, sz, opacity, angleDeg float32) bool {
	if c.r == nil {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	blue := o.side == chart.SideBlue
	px := gmBakePx(c, sz)
	br := uint32(1)
	if o.top {
		br = 3
	}
	spr := sk.LongCap(gameskin.LongCapBracket, blue, br, px)
	if spr == nil {
		return false
	}
	key := fmt.Sprintf("tail/%d/%d/%d", b2i(blue), br, px)
	return a.gmDrawSpriteRot(c, key, spr, cx, cy, sz, sz, opacity, angleDeg)
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}
