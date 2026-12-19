package ui

import (
	"fmt"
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
