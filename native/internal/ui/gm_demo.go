package ui

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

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
	once  sync.Once
	skin  *gameskin.Skin
	err   error
	ready atomic.Bool
}

func (a *App) gmSkin() *gameskin.Skin {
	if a.gmRT == nil {
		a.gmRT = &gmRuntime{}
	}
	a.gmRT.once.Do(func() {
		a.gmRT.skin, a.gmRT.err = gameskin.LoadClassic()
		a.gmRT.ready.Store(true)
	})
	if a.gmRT.err != nil {
		return nil
	}
	return a.gmRT.skin
}

// gmSkinIfReady 非阻塞获取已完成加载的经典皮肤；后台预载尚未完成或失败时返回 nil。
func (a *App) gmSkinIfReady() *gameskin.Skin {
	if a.gmRT == nil || !a.gmRT.ready.Load() || a.gmRT.err != nil {
		return nil
	}
	return a.gmRT.skin
}

// PreloadGameSkins 在启动早期后台预载经典皮肤图集（LoadClassic 解码 5 张图集约 0.3s CPU）。
// 不预载的话会在演奏中首次绘制 JustReflec / 经典皮肤元素时同步加载，造成一次明显卡顿。
// 须在窗口开始渲染前于主线程调用一次（先建好 gmRT，再由后台 goroutine 触发 once）。
func (a *App) PreloadGameSkins() {
	if a.gmRT == nil {
		a.gmRT = &gmRuntime{}
	}
	go func() { _ = a.gmSkin() }()
}

// gmPrebakeItem 描述一张演奏中会首次出现的精灵：name 与运行时 gmDraw/gmDrawSpriteRot 的
// "gmsp/"+key 完全一致，bake 惰性生成 CPU 像素后由 PutImage 上传 GPU。
type gmPrebakeItem struct {
	name string
	bake func(sk *gameskin.Skin) *gameskin.Sprite
}

func prebakeAdd(list *[]gmPrebakeItem, seen map[string]bool, name string, bake func(sk *gameskin.Skin) *gameskin.Sprite) {
	if seen[name] {
		return
	}
	seen[name] = true
	*list = append(*list, gmPrebakeItem{name: name, bake: bake})
}

// collectPrebakeItems 汇总演奏模式中按帧序列/随机尺寸/首次出现才烘焙的精灵：
// 经典皮肤普通命中 24 帧爆炸、音符/长按/滑条/判定环/光带、JustReflec 金盘/光弧/星爆/冲击光环等；
// 按当前窗口与两套场地布局（经典 / 悠久官方）、两套音符尺寸（34 / 36）预先计算全部 bpx 档位，
// 同名档位自动去重。这样演奏中所有 gmsp 精灵在空闲帧就已烘焙并上传 GPU，不再出现首次出现时的卡顿。
func (a *App) collectPrebakeItems(c *canvas, sk *gameskin.Skin) []gmPrebakeItem {
	var list []gmPrebakeItem
	seen := make(map[string]bool, 512)
	addPuck := func(el gameskin.Element, blue bool, bi, px int) {
		bl, p := blue, px
		name := fmt.Sprintf("gmsp/puck/%d/%d/%d", int(el), bi, p)
		prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite { return sk.Puck(el, bl, p) })
	}
	addCap := func(el gameskin.Element, blue bool, bi int, variant uint32, px int) {
		bl, p, va := blue, px, variant
		name := fmt.Sprintf("gmsp/cap/%d/%d/%d/%d", int(el), bi, va, p)
		prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite { return sk.LongCap(el, bl, va, p) })
	}
	addTail := func(blue bool, bi int, variant uint32, px int) {
		bl, p, va := blue, px, variant
		name := fmt.Sprintf("gmsp/tail/%d/%d/%d", bi, va, p)
		prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
			return sk.LongCap(gameskin.LongCapBracket, bl, va, p)
		})
	}
	addEffect := func(name string, el gameskin.Element, blue bool, variant uint32, px int) {
		bl, p, va := blue, px, variant
		prebakeAdd(&list, seen, "gmsp/"+name, func(sk *gameskin.Skin) *gameskin.Sprite { return sk.Effect(el, bl, va, p) })
	}
	addRibbon := func(el gameskin.Element, blue bool, bi int, variant uint32, w float32, withDome bool) {
		px := gmBakePx(c, w)
		if px <= 0 {
			return
		}
		bl, p, va := blue, px, variant
		name := fmt.Sprintf("gmsp/rb/%d/%d/%d/%d", int(el), bi, va, p)
		prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite { return sk.RibbonBody(el, bl, va, p) })
		if withDome {
			dname := fmt.Sprintf("gmsp/rbd/%d/%d/%d/%d", int(el), bi, va, p)
			prebakeAdd(&list, seen, dname, func(sk *gameskin.Skin) *gameskin.Sprite { return sk.RibbonDome(el, bl, va, p) })
		}
	}
	layouts := []demoLayout{
		demoLayoutAtMode(c, false, false),
		demoLayoutAtMode(c, true, false),
		demoLayoutAtMode(c, false, true),
		demoLayoutAtMode(c, true, true),
	}
	for _, L := range layouts {
		for _, side := range []chart.Side{chart.SideRed, chart.SideBlue} {
			blue := side == chart.SideBlue
			bi := b2i(blue)
			v := L.view(side)
			runX := v.runX()
			if runX <= 1 {
				continue
			}
			base := float32(0.058) * runX
			// 经典皮肤普通命中爆炸：每帧一个独立帧贴图（24 帧 × 2 色 × 普通/小音符）。
			for _, diam := range []float32{base * 2.6, base * 1.5} {
				bpx := gmBakePx(c, diam)
				for frame := 0; frame < 24; frame++ {
					fr := frame
					px := bpx
					name := fmt.Sprintf("gmsp/expl/%d/0/%d/%d", bi, fr, px)
					bl := blue
					prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
						return sk.Explosion(bl, 0, fr, px)
					})
				}
			}
			// TOP 目标圆盘（topPocket）。
			if psz := float32(2 * demoPocketRadius * float64(runX)); psz > 0 {
				if bpx := gmBakePx(c, psz); bpx > 0 {
					bl, px := blue, bpx
					name := fmt.Sprintf("gmsp/pocket/%d/%d", bi, px)
					prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite { return sk.Pocket(bl, px) })
				}
			}
			// 起飞出生光球 NoteBorn（固定按 grow 上限 0.85 烘焙一档）。
			if bpx := gmBakePx(c, float32(2*0.85*demoCurve)*runX); bpx > 0 {
				bl, px := blue, bpx
				name := fmt.Sprintf("gmsp/born/%d/%d", bi, px)
				prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite { return sk.NoteBorn(bl, px) })
			}
			// 撞墙星芒 WallSpark variant1（固定按最大半径 0.052 烘焙一档）。
			if bpx := gmBakePx(c, float32(2*0.052)*runX); bpx > 0 {
				bl, px := blue, bpx
				name := fmt.Sprintf("gmsp/fx/%d/%d/1/%d", int(gameskin.WallSpark), bi, px)
				prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
					return sk.Effect(gameskin.WallSpark, bl, 1, px)
				})
			}
			// JustReflec 冲击光环 chordSunburst（经典 JustReflec 命中 base*6.2 / JR 命中 base*3.2）。
			for _, diam := range []float32{base * 6.2, base * 3.2} {
				bpx := gmBakePx(c, diam)
				bl, px := blue, bpx
				name := fmt.Sprintf("gmsp/fx/%d/%d/0/%d", int(gameskin.ChordSunburst), bi, px)
				prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
					return sk.Effect(gameskin.ChordSunburst, bl, 0, px)
				})
			}
			// JustReflec 命中星爆（variant0 大星，base*5.6）。
			if bpx := gmBakePx(c, base*5.6); bpx > 0 {
				bl, px := blue, bpx
				name := fmt.Sprintf("gmsp/fx/jrsparkle/%d/0/%d", bi, px)
				prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
					return sk.Effect(gameskin.JrSparkle, bl, 0, px)
				})
			}
			// JR 金盘 / 光弧 / 拖尾星芒（尺寸取自 f.side 的 36 号音符尺寸）。
			puckSz := L.noteSize(side, 36)
			if puckSz > 0 {
				// JR 子球体按子音符类型使用任意 puck 元素（gmDrawDemoPuck 的键为 jrpuck/<el>/...）：
				// 普通尺寸与横滑金盘放大后的 1.10× 尺寸都预烘焙。
				for _, el := range []gameskin.Element{
					gameskin.NormalPuck, gameskin.TopPuck, gameskin.GoldPuck,
					gameskin.VerticalPuck, gameskin.VerticalGoldPuck,
				} {
					for _, mult := range []float32{1.0, 1.10} {
						bpx := gmBakePx(c, puckSz*mult)
						if bpx <= 0 {
							continue
						}
						bl, px := blue, bpx
						name := fmt.Sprintf("gmsp/jrpuck/%d/%d/%d", int(el), bi, px)
						prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
							return sk.Puck(el, bl, px)
						})
					}
				}
				if bpx := gmBakePx(c, puckSz*demoJrAttackScale); bpx > 0 {
					bl, px := blue, bpx
					name := fmt.Sprintf("gmsp/fx/jrattack/%d/%d", bi, px)
					prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
						return sk.Effect(gameskin.JrAttack, bl, 0, px)
					})
				}
				if bpx := gmBakePx(c, puckSz*demoJrSparkleMax); bpx > 0 {
					for variant := uint32(0); variant < 3; variant++ {
						bl, px, va := blue, bpx, variant
						name := fmt.Sprintf("gmsp/fx/jrsparkle/%d/%d/%d", bi, va, px)
						prebakeAdd(&list, seen, name, func(sk *gameskin.Skin) *gameskin.Sprite {
							return sk.Effect(gameskin.JrSparkle, bl, va, px)
						})
					}
				}
			}
			// 经典演奏使用到的全部音符/长按/slide/判定环/光带精灵（size 34 与 36 两档）。
			for _, baseSize := range []float32{34, 36} {
				sz := L.noteSize(side, baseSize)
				if sz <= 0 {
					continue
				}
				px := gmBakePx(c, sz)
				// 音符头 / slide 头（Puck 元素）。
				for _, el := range []gameskin.Element{
					gameskin.NormalPuck, gameskin.TopPuck, gameskin.GoldPuck, gameskin.VerticalPuck, gameskin.VerticalGoldPuck,
					gameskin.SlideHeadLeft, gameskin.SlideHeadStraight, gameskin.SlideHeadRight,
				} {
					addPuck(el, blue, bi, px)
				}
				// 长按头帽（variant0 普通 / 2 TOP / verticalLongCap 0）与尾帽（variant1 / 3 TOP）。
				addCap(gameskin.LongCapBracket, blue, bi, 0, px)
				addCap(gameskin.LongCapBracket, blue, bi, 2, px)
				addCap(gameskin.VerticalLongCap, blue, bi, 0, px)
				addTail(blue, bi, 1, px)
				addTail(blue, bi, 3, px)
				// slideSop 箭头光环（variant 0 直 / 1 左 / 2 右）。
				for variant := uint32(0); variant < 3; variant++ {
					addEffect(fmt.Sprintf("fx/%d/%d/%d/%d", int(gameskin.SlideSop), bi, variant, px),
						gameskin.SlideSop, blue, variant, px)
				}
				// 同押（sim）chordSunburst：固定按 bake 上限 1.9×sz 烘焙一档。
				if sb := gmBakePx(c, sz*1.9); sb > 0 {
					addEffect(fmt.Sprintf("fx/%d/%d/0/%d", int(gameskin.ChordSunburst), bi, sb),
						gameskin.ChordSunburst, blue, 0, sb)
				}
				// longTailFlare（直径 = sz × 1.6129）。
				if fb := gmBakePx(c, demoLongTailFlareDiam(sz)); fb > 0 {
					addEffect(fmt.Sprintf("fx/%d/%d/0/%d", int(gameskin.LongTailFlare), bi, fb),
						gameskin.LongTailFlare, blue, 0, fb)
				}
				// 长按 / slide 按住环（直径 = sz × 1.8125，variant 0..4）。
				if rb := gmBakePx(c, sz*1.8125); rb > 0 {
					for _, el := range []gameskin.Element{gameskin.HoldJudgmentRing, gameskin.SlideHoldRing} {
						for variant := uint32(0); variant <= 4; variant++ {
							addEffect(fmt.Sprintf("ring/%d/%d/%d/%d", int(el), bi, variant, rb), el, blue, variant, rb)
						}
					}
				}
				// 光带：link 光束（6）、slide 光带（28）、长按光带（7 / 竖向 33）。
				addRibbon(gameskin.ChainBeam, blue, bi, 0, sz*0.24, false)
				addRibbon(gameskin.SlideRibbon, blue, bi, 0, sz*0.55, false)
				addRibbon(gameskin.SlideRibbon, blue, bi, 1, sz*0.55, true)
				for _, el := range []gameskin.Element{gameskin.LongHoldBeam, gameskin.VerticalLongBeam} {
					for _, variant := range []uint32{0, 1} {
						addRibbon(el, blue, bi, variant, sz*1.20, true)
					}
				}
			}
		}
	}
	return list
}

// demoPrebakeStep 在选曲/编辑器空闲帧分批烘焙并上传演奏精灵（每帧限时 budget）。
// 必须在非 demo 帧调用；经典皮肤预载未完成时跳过，完成后自动开始。
func (a *App) demoPrebakeStep(budget time.Duration) {
	if a == nil || a.r == nil {
		return
	}
	// 演奏进行中绝不烘焙新精灵：单个大精灵的 CPU 烘焙会超过帧预算，造成可感知卡顿。
	if a.demo != nil && a.demo.active {
		return
	}
	sk := a.gmSkinIfReady()
	if sk == nil {
		return
	}
	c := newCanvas(a, a.r)
	if !a.prebakeInit || a.prebakeW != c.w || a.prebakeH != c.h {
		a.prebakeInit = true
		a.prebakeW, a.prebakeH = c.w, c.h
		a.prebakeIdx = 0
		a.prebakeItems = a.collectPrebakeItems(c, sk)
	}
	if a.prebakeIdx >= len(a.prebakeItems) {
		return
	}
	deadline := time.Now().Add(budget)
	for a.prebakeIdx < len(a.prebakeItems) {
		it := a.prebakeItems[a.prebakeIdx]
		a.prebakeIdx++
		if !a.r.HasImage(it.name) {
			if sp := it.bake(sk); sp != nil {
				a.r.PutImage(it.name, sp.W, sp.H, sp.Pix)
				a.r.Prewarm(it.name)
			}
		} else {
			a.r.Prewarm(it.name)
		}
		if time.Now().After(deadline) {
			break
		}
	}
}

// gmBakePx 把 CSS 逻辑尺寸换算成物理像素并量化（大尺寸 8px / 中等 4px / 小尺寸 2px），控制精灵缓存与首次烘焙开销。
func gmBakePx(c *canvas, logical float32) int {
	px := int(float64(logical*c.scale) + 0.5)
	step := 2
	if px >= 96 {
		step = 8
	} else if px >= 48 {
		step = 4
	}
	q := (px + step - 1) / step * step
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
	// remaining 随剩余时间连续变化：固定按上限档烘焙一档，按当前 diam 缩放绘制。
	const burstBakeFactor = 1.9
	px := gmBakePx(c, sz*burstBakeFactor)
	blue := o.side == chart.SideBlue
	sp := sk.Effect(gameskin.ChordSunburst, blue, 0, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/%d/%d/0/%d", gameskin.ChordSunburst, b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, diam, diam, opacity, 0)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawNoteBorn 画 wallSpark(12, spriteVariant=0) 的 NoteBorn 光球（a719c）。
// .so：起飞后 220ms 内，在轨迹起点 (traj.x0, yStart) 发一个 gmParts2 光球，
// 半径 = min(0.4·frac+0.45, 0.85)·curve，alpha = (1−frac)·0.42；加法发光。
func (a *App) gmDrawNoteBorn(c *canvas, o *demoObj, cx, cy, diam, opacity float32) bool {
	return a.gmDrawNoteBornSized(c, o, cx, cy, diam, diam, opacity)
}

// gmDrawNoteBornSized 以固定 bakeDiam 烘焙（一档尺寸缓存）后按 dstDiam 绘制，
// 避免 220ms 生长动画每帧新尺寸重复烘焙+上传。
func (a *App) gmDrawNoteBornSized(c *canvas, o *demoObj, cx, cy, bakeDiam, dstDiam, opacity float32) bool {
	if c == nil || c.r == nil || o == nil || bakeDiam <= 0 || dstDiam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	blue := o.side == chart.SideBlue
	px := gmBakePx(c, bakeDiam)
	sp := sk.NoteBorn(blue, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("born/%d/%d", b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, dstDiam, dstDiam, opacity, 0)
	c.r.SetAdditive(false)
	return ok
}

// gmDrawWallSpark 画 wallSpark(12, spriteVariant=1) 撞墙星芒（a7cc4）：
// shader_2 effect() 默认矩形（5 颗白芯星芒的拱形），输出 .rgb → 加法发光。
func (a *App) gmDrawWallSpark(c *canvas, blue bool, cx, cy, diam, opacity, deg float32) bool {
	return a.gmDrawWallSparkSized(c, blue, cx, cy, diam, diam, opacity, deg)
}

// gmDrawWallSparkSized 固定 bakeDiam 烘焙一档，按 dstDiam 绘制（撞墙星芒 130ms 内半径连续收缩）。
func (a *App) gmDrawWallSparkSized(c *canvas, blue bool, cx, cy, bakeDiam, dstDiam, opacity, deg float32) bool {
	if c == nil || c.r == nil || bakeDiam <= 0 || dstDiam <= 0 || opacity <= 0 {
		return false
	}
	sk := a.gmSkin()
	if sk == nil {
		return false
	}
	px := gmBakePx(c, bakeDiam)
	sp := sk.Effect(gameskin.WallSpark, blue, 1, px)
	if sp == nil {
		return false
	}
	key := fmt.Sprintf("fx/%d/%d/1/%d", gameskin.WallSpark, b2i(blue), px)
	c.r.SetAdditive(true)
	ok := a.gmDrawSpriteRot(c, key, sp, cx, cy, dstDiam, dstDiam, opacity, deg)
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
		c.r.DrawImageExact(name, dst)
	} else {
		c.r.DrawImageOpacityExact(name, dst, demoClamp01F(opacity))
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
