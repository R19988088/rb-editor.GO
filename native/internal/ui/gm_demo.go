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
// 普通→normalPuck(8)、上排→topPuck(9)、长按→longCapBracket(15)、slide→slideHead*(24..26)。
func gmObjElement(o *demoObj) gameskin.Element {
	switch o.kind {
	case demoObjLong:
		return gameskin.LongCapBracket
	case demoObjSlide:
		if len(o.nodes) >= 2 {
			dx := o.nodes[1].x - o.nodes[0].x
			if dx < -0.001 {
				return gameskin.SlideHeadLeft
			}
			if dx > 0.001 {
				return gameskin.SlideHeadRight
			}
		}
		return gameskin.SlideHeadStraight
	}
	if o.top {
		return gameskin.TopPuck
	}
	return gameskin.NormalPuck
}

// gmDrawNoteHead 用官方图集烘焙的音符头/长按帽替换旧的 parts/* 贴图。
// 返回 false 表示未就绪（无渲染器或皮肤加载失败），调用方走旧贴图回落。
// 朝向（orientation）暂按 v1.13.0 的固定轴向绘制，buildSceneSnapshot 的朝向参数待 v2.2 对齐。
func (a *App) gmDrawNoteHead(c *canvas, o *demoObj, cx, cy, sz, opacity float32) bool {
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
	var sp *gameskin.Sprite
	kind := "puck"
	if el == gameskin.LongCapBracket {
		sp = sk.LongCap(el, blue, 0, px)
		kind = "cap"
	} else {
		sp = sk.Puck(el, blue, px)
	}
	key := fmt.Sprintf("%s/%d/%d/%d", kind, el, b2i(blue), px)
	return a.gmDraw(c, key, sp, rect(cx-sz/2, cy-sz/2, sz, sz), opacity)
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}
