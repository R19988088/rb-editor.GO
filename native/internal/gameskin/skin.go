// Package gameskin 逐公式移植 ReflecBeatNext v1.2.0 libandroid_platform.so 内嵌的
// GLSL ES 场景着色器（shader_2.glsl）精灵数学：从官方图集（gm_parts1 / gmParts2 /
// gm_eff / gm_red_classic / gm_blue_classic）按 shader 的 rect / axis / teamRect 规则
// 采样烘焙成直通 RGBA 精灵，交给 Direct2D 做 GPU 合成。
//
// 采样公式与 shader_2 的 sprite()/parts()/pocket()/puckSprite()/longCap()/effect()/
// explosion() 一一对应；加法混合层（shader 输出 alpha=0 的 vec4(rgb,0)）沿用 v1.11.0
// pocket 烘焙约定：累积 RGB×alpha 与 over 覆盖率，输出 alpha=max(覆盖率, max(rgb)) 的
// 直通 RGBA（alpha 预乘由 render.PutImage 完成）。
package gameskin

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"math"
	"sync"

	"rbeditor/internal/assets"
)

// Element 对应 shader_2 的 sceneElement 枚举（uint）。
type Element uint32

const (
	TopPocket         Element = 2
	JudgmentLine      Element = 5
	ChainBeam         Element = 6
	LongHoldBeam      Element = 7
	NormalPuck        Element = 8
	TopPuck           Element = 9
	GoldPuck          Element = 10
	JrAttack          Element = 11
	WallSpark         Element = 12
	HitExplosion      Element = 13
	ChordSunburst     Element = 14
	LongCapBracket    Element = 15
	HoldJudgmentRing  Element = 16
	BackWallBurst     Element = 19
	JrSparkle         Element = 20
	VerticalPuck      Element = 21
	VerticalGoldPuck  Element = 22
	VerticalLongCap   Element = 23
	SlideHeadLeft     Element = 24
	SlideHeadStraight Element = 25
	SlideHeadRight    Element = 26
	SlideSop          Element = 27
	SlideRibbon       Element = 28
	BigBangPuck       Element = 29
	SwitchLongOn      Element = 30
	SwitchLongOff     Element = 31
	SwitchLongMarker  Element = 32
	VerticalLongBeam  Element = 33
	SlideHoldRing     Element = 34
	LongTailFlare     Element = 35
)

const (
	partsSize  = 2048.0
	effectSize = 1024.0 // gm_eff / gm_red_classic / gm_blue_classic 宽度；高度 512
)

type tex struct {
	w, h int
	pix  []byte // 直通 RGBA（行优先，左上原点）
}

func loadTex(path string) (*tex, error) {
	data, err := assets.Read(path)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("解码 %s 失败: %w", path, err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pix := make([]byte, w*h*4)
	switch src := img.(type) {
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			copy(pix[y*w*4:(y+1)*w*4], src.Pix[y*src.Stride:y*src.Stride+w*4])
		}
	case *image.RGBA:
		for y := 0; y < h; y++ {
			row := src.Pix[y*src.Stride:]
			dst := pix[y*w*4:]
			for x := 0; x < w; x++ {
				dst[x*4+0] = row[x*4+0]
				dst[x*4+1] = row[x*4+1]
				dst[x*4+2] = row[x*4+2]
				dst[x*4+3] = row[x*4+3]
			}
		}
	default:
		for y := 0; y < h; y++ {
			dst := pix[y*w*4:]
			for x := 0; x < w; x++ {
				c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				dst[x*4+0] = c.R
				dst[x*4+1] = c.G
				dst[x*4+2] = c.B
				dst[x*4+3] = c.A
			}
		}
	}
	return &tex{w: w, h: h, pix: pix}, nil
}

// sample 对应 shader_2 的 sprite()：
//
//	uv = p/size + 0.5；越界返回 0；coord = (rect.xy+0.5)/sheet + clamp(uv)*span；
//	span = (rect.zw-rect.xy-1)/sheetSize；再在 coord 处做双线性采样。
//
// 返回直通（非预乘）RGBA，各分量 0..1。
func (t *tex) sample(rect [4]float64, px, py, sx, sy float64) (r, g, b, a float64) {
	if t == nil || sx == 0 || sy == 0 {
		return
	}
	uvx := px/sx + 0.5
	uvy := py/sy + 0.5
	if uvx < 0 || uvx > 1 || uvy < 0 || uvy > 1 {
		return
	}
	spanx := (rect[2] - rect[0] - 1) / float64(t.w)
	spany := (rect[3] - rect[1] - 1) / float64(t.h)
	cx := (rect[0]+0.5)/float64(t.w) + clamp01(uvx)*spanx
	cy := (rect[1]+0.5)/float64(t.h) + clamp01(uvy)*spany
	fx := cx*float64(t.w) - 0.5
	fy := cy*float64(t.h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	x1, y1 := x0+1, y0+1
	clampI := func(v, lo, hi int) int {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	x0 = clampI(x0, 0, t.w-1)
	x1 = clampI(x1, 0, t.w-1)
	y0 = clampI(y0, 0, t.h-1)
	y1 = clampI(y1, 0, t.h-1)
	at := func(x, y int) (float64, float64, float64, float64) {
		i := (y*t.w + x) * 4
		return float64(t.pix[i]) / 255, float64(t.pix[i+1]) / 255, float64(t.pix[i+2]) / 255, float64(t.pix[i+3]) / 255
	}
	r00, g00, b00, a00 := at(x0, y0)
	r10, g10, b10, a10 := at(x1, y0)
	r01, g01, b01, a01 := at(x0, y1)
	r11, g11, b11, a11 := at(x1, y1)
	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty
	r = r00*w00 + r10*w10 + r01*w01 + r11*w11
	g = g00*w00 + g10*w10 + g01*w01 + g11*w11
	b = b00*w00 + b10*w10 + b01*w01 + b11*w11
	a = a00*w00 + a10*w10 + a01*w01 + a11*w11
	return
}

// Sprite 是一张烘焙好的直通 RGBA 精灵（左上原点）。
type Sprite struct {
	W, H int
	Pix  []byte
}

func newSprite(w, h int) *Sprite {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return &Sprite{W: w, H: h, Pix: make([]byte, w*h*4)}
}

// acc 累积加法混合层：rgb 为预乘前的发射量，cov 为 over 覆盖率。
type acc struct {
	rgb [3]float64
	cov float64
}

func (a *acc) add(r, g, b, al, strength float64) {
	af := al * strength
	if af <= 0 {
		return
	}
	a.rgb[0] += r * af
	a.rgb[1] += g * af
	a.rgb[2] += b * af
	if af > 1 {
		af = 1
	}
	a.cov = 1 - (1-a.cov)*(1-af)
}

// addRGB 对应 shader_2 里输出 vec4(rgb * coreColor.a, 0.0) 的纯加法元素
// （explosion / pocket / ribbon / effect）：只累积 RGB，不接受图集 alpha
// （gm_red_classic / gm_blue_classic / gm_eff 是黑底不透明图，alpha 恒 255）。
// finish 时 alpha 退化为 max(rgb)，黑底像素自然透明，合成到深色场地上等价加法。
func (a *acc) addRGB(r, g, b, strength float64) {
	if strength <= 0 {
		return
	}
	a.rgb[0] += r * strength
	a.rgb[1] += g * strength
	a.rgb[2] += b * strength
}

// finish 写入像素 idx（x,y）：alpha=max(cov, max(rgb))，RGB=累积量/alpha。
func (a *acc) finish(sp *Sprite, x, y int) {
	r := math.Min(1, a.rgb[0])
	g := math.Min(1, a.rgb[1])
	b := math.Min(1, a.rgb[2])
	pm := math.Max(r, math.Max(g, b))
	al := math.Max(a.cov, pm)
	i := (y*sp.W + x) * 4
	if al <= 1e-4 {
		sp.Pix[i], sp.Pix[i+1], sp.Pix[i+2], sp.Pix[i+3] = 0, 0, 0, 0
		return
	}
	if al > 1 {
		al = 1
	}
	sp.Pix[i+0] = uint8(math.Round(r / al * 255))
	sp.Pix[i+1] = uint8(math.Round(g / al * 255))
	sp.Pix[i+2] = uint8(math.Round(b / al * 255))
	sp.Pix[i+3] = uint8(math.Round(al * 255))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func teamRect(blue bool, pink, blueR [4]float64) [4]float64 {
	if blue {
		return blueR
	}
	return pink
}

// Skin 持有一套 classic 皮肤图集与烘焙缓存。
type Skin struct {
	parts1, parts2    *tex
	eff               *tex // reflesia = gm_eff.png
	explRed, explBlue *tex

	mu    sync.Mutex
	cache map[string]*Sprite
}

// LoadClassic 从内嵌素材 gm/ 加载 classic 皮肤 5 张图集（gm_parts1 / gm_parts2 /
// gm_eff / gm_red_classic / gm_blue_classic）。
func LoadClassic() (*Skin, error) {
	load := func(n string) (*tex, error) { return loadTex("gm/" + n) }
	var s Skin
	var err error
	if s.parts1, err = load("gm_parts1.png"); err != nil {
		return nil, err
	}
	if s.parts2, err = load("gm_parts2.png"); err != nil {
		return nil, err
	}
	if s.eff, err = load("gm_eff.png"); err != nil {
		return nil, err
	}
	if s.explRed, err = load("gm_red_classic.png"); err != nil {
		return nil, err
	}
	if s.explBlue, err = load("gm_blue_classic.png"); err != nil {
		return nil, err
	}
	s.cache = make(map[string]*Sprite)
	return &s, nil
}

func (s *Skin) cached(key string, fn func() *Sprite) *Sprite {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sp, ok := s.cache[key]; ok {
		return sp
	}
	sp := fn()
	s.cache[key] = sp
	return sp
}

// ── shader_2 各元素烘焙 ─────────────────────────────────────────────────────

// Pocket 对应 topPocket：ring + 队伍三角 + 队伍横条 + glow*0.8 + sheen（加法混合）。
func (s *Skin) Pocket(blue bool, d int) *Sprite {
	if d < 1 {
		d = 1
	}
	return s.cached(fmt.Sprintf("pocket/%d/%d", b2i(blue), d), func() *Sprite {
		sp := newSprite(d, d)
		unit := float64(d) / 64
		tri := teamRect(blue, [4]float64{412, 636, 556, 772}, [4]float64{560, 636, 704, 772})
		bar := teamRect(blue, [4]float64{412, 788, 460, 820}, [4]float64{464, 788, 512, 820})
		ring := [4]float64{4, 636, 204, 836}
		glow := [4]float64{208, 636, 408, 836}
		sheen := [4]float64{1824, 204, 1948, 328}
		for y := 0; y < d; y++ {
			for x := 0; x < d; x++ {
				px := float64(x) + 0.5 - float64(d)/2
				py := float64(y) + 0.5 - float64(d)/2
				var a acc
				add := func(rect [4]float64, qx, qy, sx, sy, st float64) {
					r, g, b, al := s.parts1.sample(rect, qx, qy, sx, sy)
					a.add(r, g, b, al, st)
				}
				add(ring, px, py, float64(d), float64(d), 1)
				add(tri, px, py-5*unit, 50*unit, 50*unit, 1)
				add(bar, px, py, 62*unit, 18*unit, 1)
				add(glow, px, py, float64(d), float64(d), 0.8)
				add(sheen, px, py, 62*unit, 62*unit, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

func (s *Skin) puckRect(el Element, blue bool) ([4]float64, bool) {
	switch el {
	case NormalPuck:
		return teamRect(blue, [4]float64{396, 184, 588, 376}, [4]float64{592, 184, 784, 376}), true
	case TopPuck:
		return teamRect(blue, [4]float64{789, 185, 979, 375}, [4]float64{789, 381, 979, 571}), true
	case GoldPuck:
		return teamRect(blue, [4]float64{4, 184, 196, 376}, [4]float64{200, 184, 392, 376}), true
	case VerticalPuck:
		return teamRect(blue, [4]float64{1332, 840, 1524, 1032}, [4]float64{1528, 840, 1720, 1032}), true
	case VerticalGoldPuck:
		return teamRect(blue, [4]float64{940, 840, 1132, 1032}, [4]float64{1136, 840, 1328, 1032}), true
	case SlideHeadLeft:
		return teamRect(blue, [4]float64{200, 1504, 392, 1696}, [4]float64{788, 1504, 980, 1696}), true
	case SlideHeadStraight:
		return teamRect(blue, [4]float64{4, 1504, 196, 1696}, [4]float64{592, 1504, 784, 1696}), true
	case SlideHeadRight:
		return teamRect(blue, [4]float64{396, 1504, 588, 1696}, [4]float64{984, 1504, 1176, 1696}), true
	}
	return [4]float64{}, false
}

// Puck 对应 puckSprite() 的 192×192 图集音符（normal/top/gold/vertical/slideHead*）。
func (s *Skin) Puck(el Element, blue bool, d int) *Sprite {
	if d < 1 {
		d = 1
	}
	rect, ok := s.puckRect(el, blue)
	if !ok {
		return nil
	}
	return s.cached(fmt.Sprintf("puck/%d/%d/%d", el, b2i(blue), d), func() *Sprite {
		sp := newSprite(d, d)
		sz := float64(d)
		for y := 0; y < d; y++ {
			for x := 0; x < d; x++ {
				px := float64(x) + 0.5 - float64(d)/2
				py := float64(y) + 0.5 - float64(d)/2
				r, g, b, al := s.parts1.sample(rect, px, py, sz, sz)
				var a acc
				a.add(r, g, b, al, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

// LongCap 对应 longCap()：长按头/尾的帽子（longCapBracket / verticalLongCap）。
func (s *Skin) LongCap(el Element, blue bool, variant uint32, d int) *Sprite {
	if d < 1 {
		d = 1
	}
	return s.cached(fmt.Sprintf("cap/%d/%d/%d/%d", el, b2i(blue), variant, d), func() *Sprite {
		sp := newSprite(d, d)
		u := float64(d) / 62
		var rect [4]float64
		sizeX, sizeY := 62*u, 50*u
		dy := -8 * u
		if el == LongCapBracket && variant&1 != 0 {
			if variant == 1 {
				rect = teamRect(blue, [4]float64{4, 380, 196, 476}, [4]float64{200, 380, 392, 476})
			} else {
				rect = teamRect(blue, [4]float64{396, 380, 588, 476}, [4]float64{592, 380, 784, 476})
			}
			sizeY = 31 * u
			dy = 15.5 * u
		} else if el == VerticalLongCap {
			rect = teamRect(blue, [4]float64{940, 1136, 1132, 1288}, [4]float64{1136, 1136, 1328, 1288})
		} else if variant == 2 {
			rect = teamRect(blue, [4]float64{396, 480, 588, 632}, [4]float64{592, 480, 784, 632})
		} else {
			rect = teamRect(blue, [4]float64{4, 480, 196, 632}, [4]float64{200, 480, 392, 632})
		}
		for y := 0; y < d; y++ {
			for x := 0; x < d; x++ {
				px := float64(x) + 0.5 - float64(d)/2
				py := float64(y) + 0.5 - float64(d)/2
				r, g, b, al := s.parts1.sample(rect, px, py+dy, sizeX, sizeY)
				var a acc
				a.add(r, g, b, al, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

// Effect 对应 effect()：chordSunburst / jrAttack / jrSparkle / holdJudgmentRing /
// slideHoldRing / slideSop / longTailFlare / backWallBurst 及默认（hitExplosion 之外的默认矩形）。
func (s *Skin) Effect(el Element, blue bool, variant uint32, d int) *Sprite {
	if d < 1 {
		d = 1
	}
	return s.cached(fmt.Sprintf("fx/%d/%d/%d/%d", el, b2i(blue), variant, d), func() *Sprite {
		sp := newSprite(d, d)
		df := float64(d)
		var rect [4]float64
		sheet := s.parts1
		sizeX, sizeY := df, df
		rot := false
		offY := 0.0
		switch el {
		case ChordSunburst:
			rect = [4]float64{1376, 4, 1576, 204}
		case JrAttack:
			rect = teamRect(blue, [4]float64{1580, 4, 1820, 236}, [4]float64{1580, 240, 1820, 472})
			rot = true
			sizeY = df * 232.0 / 240.0
		case JrSparkle:
			switch variant {
			case 0:
				rect = teamRect(blue, [4]float64{1824, 4, 1888, 68}, [4]float64{1892, 4, 1956, 68})
			case 1:
				rect = teamRect(blue, [4]float64{1824, 72, 1888, 136}, [4]float64{1892, 72, 1956, 136})
			default:
				rect = teamRect(blue, [4]float64{1824, 140, 1884, 200}, [4]float64{1892, 140, 1952, 200})
			}
		case HoldJudgmentRing:
			switch variant {
			case 0:
				rect = [4]float64{4, 840, 312, 1168}
			case 1:
				rect = [4]float64{316, 840, 624, 1168}
			case 2:
				rect = [4]float64{628, 840, 936, 1168}
			case 3:
				rect = [4]float64{4, 1172, 312, 1500}
			case 4:
				rect = [4]float64{316, 1172, 624, 1500}
			default:
				rect = [4]float64{628, 1172, 936, 1500}
			}
			sizeY = df * 328.0 / 308.0
		case SlideHoldRing:
			switch variant {
			case 0:
				rect = [4]float64{1332, 1036, 1668, 1372}
			case 1:
				rect = [4]float64{1672, 1036, 2008, 1372}
			case 2:
				rect = [4]float64{1332, 1376, 1668, 1712}
			default:
				rect = [4]float64{1672, 1376, 2008, 1712}
			}
		case SlideSop:
			switch variant {
			case 1:
				rect = [4]float64{1136, 644, 1328, 836}
			case 2:
				rect = [4]float64{1332, 644, 1524, 836}
			default:
				rect = [4]float64{940, 644, 1132, 836}
			}
		case LongTailFlare:
			rect = teamRect(blue, [4]float64{636, 4, 836, 180}, [4]float64{840, 4, 1040, 180})
			u := df / 100
			offY = 11 * u
			sizeX, sizeY = 100*u, 88*u
		case BackWallBurst:
			sheet = s.parts2
			rect = teamRect(blue, [4]float64{268, 1182, 394, 1362}, [4]float64{400, 1182, 526, 1362})
			sizeY = df * 180.0 / 126.0
		default:
			rect = teamRect(blue, [4]float64{644, 28, 826, 146}, [4]float64{850, 29, 1029, 147})
			sizeY = df * (rect[3] - rect[1]) / (rect[2] - rect[0])
		}
		for y := 0; y < d; y++ {
			for x := 0; x < d; x++ {
				px := float64(x) + 0.5 - df/2
				py := float64(y) + 0.5 - df/2
				var r, g, b, al float64
				if rot {
					// axis = (-axis.y, axis.x) with axis=(1,0) → (0,1)：
					// local = inAxes(p, (0,1)) = (p.y, -p.x)
					r, g, b, al = sheet.sample(rect, py, -px, sizeX, sizeY)
				} else {
					r, g, b, al = sheet.sample(rect, px, py+offY, sizeX, sizeY)
				}
				var a acc
				a.add(r, g, b, al, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

// NoteBorn 对应 shader_2 wallSpark(12) 的 spriteVariant=0 分支（a719c）：
// gmParts2 的 149×138 光球（红 415,760–564,898 / 蓝 619,760–768,898），
// 绘制尺寸 diameter × diameter·(138/149)，shader 输出 .rgb → 加法发光。
func (s *Skin) NoteBorn(blue bool, d int) *Sprite {
	if d < 1 {
		d = 1
	}
	return s.cached(fmt.Sprintf("born/%d/%d", b2i(blue), d), func() *Sprite {
		sp := newSprite(d, d)
		df := float64(d)
		rect := teamRect(blue, [4]float64{415, 760, 564, 898}, [4]float64{619, 760, 768, 898})
		sizeY := df * 138.0 / 149.0
		for y := 0; y < d; y++ {
			for x := 0; x < d; x++ {
				px := float64(x) + 0.5 - df/2
				py := float64(y) + 0.5 - df/2
				r, g, b, al := s.parts2.sample(rect, px, py, df, sizeY)
				var a acc
				a.add(r, g, b, al, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

// Explosion 对应 explosion()：explosionRed/Blue 的 12×6 帧图（帧步距 85、帧 84）。
// frame = clamp(int(glowStrength*24),0,23)，row = (2-variant)*2 + frame/12。
func (s *Skin) Explosion(blue bool, variant uint32, frame, d int) *Sprite {
	if d < 1 {
		d = 1
	}
	if frame < 0 {
		frame = 0
	}
	if frame > 23 {
		frame = 23
	}
	return s.cached(fmt.Sprintf("expl/%d/%d/%d/%d", b2i(blue), variant, frame, d), func() *Sprite {
		sp := newSprite(d, d)
		row := (2-int(variant))*2 + frame/12
		if row < 0 {
			row = 0
		}
		if row > 5 {
			row = 5
		}
		offx := float64(frame%12) * 85
		offy := float64(row) * 85
		rect := [4]float64{offx, offy, offx + 84, offy + 84}
		sh := s.explRed
		if blue {
			sh = s.explBlue
		}
		sz := float64(d)
		for y := 0; y < d; y++ {
			for x := 0; x < d; x++ {
				px := float64(x) + 0.5 - sz/2
				py := float64(y) + 0.5 - sz/2
				r, g, b, _ := sh.sample(rect, px, py, sz, sz)
				var a acc
				a.addRGB(r, g, b, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

// ribbonRects 对应 shader_2 ribbon() 的素材分支：
//   - chainBeam(6)：gmParts1 队伍色 28×32 条带，无端帽；
//   - slideRibbon(28)：gmParts1 金色 160×36 条带；spriteVariant==1 时在 extents 端追加 116×54 dome；
//   - switchLongOn/Off(30/31)：reflesia(gm_eff) 48×312 条带，无端帽；
//   - longHoldBeam(7) / verticalLongBeam(33)：variant&1=topLong（金色），variant&2=omitHeadDome
//     （仅省略 extents 端端帽）；其余为队伍色 160×36 条带 + 116×54 端帽。
//
// body 为横向宽度规范矩形（采样时 x 跨光带宽度、y 跨长度，由调用方按实际段长拉伸）。
func (s *Skin) ribbonRects(el Element, blue bool, variant uint32) (sheet *tex, body, dome [4]float64, hasBody, hasDome bool) {
	switch el {
	case ChainBeam:
		return s.parts1, teamRect(blue, [4]float64{1312, 168, 1340, 200}, [4]float64{1344, 168, 1372, 200}), dome, true, false
	case SlideRibbon:
		if variant == 1 {
			return s.parts1, [4]float64{1068, 246, 1228, 282}, [4]float64{1068, 184, 1184, 238}, true, true
		}
		return s.parts1, [4]float64{1068, 246, 1228, 282}, dome, true, false
	case SwitchLongOn:
		return s.eff, [4]float64{0, 160, 48, 472}, dome, true, false
	case SwitchLongOff:
		return s.eff, [4]float64{64, 160, 112, 472}, dome, true, false
	case LongHoldBeam, VerticalLongBeam:
		if variant&1 != 0 {
			return s.parts1, [4]float64{452, 134, 612, 170}, [4]float64{4, 124, 120, 178}, true, true
		}
		return s.parts1,
			teamRect(blue, [4]float64{124, 134, 284, 170}, [4]float64{288, 134, 448, 170}),
			teamRect(blue, [4]float64{4, 4, 120, 58}, [4]float64{4, 64, 120, 118}),
			true, true
	}
	return nil, body, dome, false, false
}

// ribbonBodyH 是条带本体烘焙的规范长度像素（绘制时沿段长拉伸，uv 归一化映射与 shader 一致）。
const ribbonBodyH = 32

// RibbonBody 烘焙 shader_2 ribbon() 的条带本体（不含端帽 dome）。
// el ∈ ChainBeam / SlideRibbon / SwitchLongOn/Off / LongHoldBeam / VerticalLongBeam；
// blue/variant 同 shader 的 blue/spriteVariant；widthPx 是光带直径（diameter=2r）对应的物理像素。
// 返回精灵 widthPx×32：横向跨满条带宽度（图集 rect.x 方向），纵向跨满条带长度。
//
// 注意 gmParts1 条带/端帽的透明区保留非 0 RGB（A=0），GL 上传时按预乘 alpha 处理；
// 因此采样值先乘 alpha 再进 addRGB（explosion/gm_eff 黑底图 alpha=255 不受影响）。
func (s *Skin) RibbonBody(el Element, blue bool, variant uint32, widthPx int) *Sprite {
	if widthPx < 1 {
		widthPx = 1
	}
	sheet, body, _, ok, _ := s.ribbonRects(el, blue, variant)
	if !ok || sheet == nil {
		return nil
	}
	vkey := variant
	switch el {
	case SlideRibbon:
		vkey = variant & 1
	case LongHoldBeam, VerticalLongBeam:
		vkey = variant & 3
	default:
		vkey = 0
	}
	return s.cached(fmt.Sprintf("rb/body/%d/%d/%d/%d", el, b2i(blue), vkey, widthPx), func() *Sprite {
		sp := newSprite(widthPx, ribbonBodyH)
		w, h := float64(widthPx), float64(ribbonBodyH)
		for y := 0; y < ribbonBodyH; y++ {
			for x := 0; x < widthPx; x++ {
				px := float64(x) + 0.5 - w/2
				py := float64(y) + 0.5 - h/2
				r, g, b, al := sheet.sample(body, px, py, w, h)
				var a acc
				a.addRGB(r*al, g*al, b*al, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

// RibbonDome 烘焙 ribbon() 的 116×54 端帽 dome（实际尺寸 = width·116/160 × width·54/160）：
//   - LongHoldBeam / VerticalLongBeam：tail/head 两端共用同一 dome 贴图（topLong 金色或队伍色）；
//   - SlideRibbon：仅 spriteVariant==1 有（金色），按 shader 放在 extents 端（slide 段尾）；
//   - ChainBeam / SwitchLong*：无 dome，返回 nil。
//
// 端帽贴图也是 A=0 处保留非 0 RGB，采样时同样先乘 alpha。
func (s *Skin) RibbonDome(el Element, blue bool, variant uint32, widthPx int) *Sprite {
	if widthPx < 1 {
		widthPx = 1
	}
	sheet, _, dome, _, ok := s.ribbonRects(el, blue, variant)
	if !ok || sheet == nil {
		return nil
	}
	vkey := variant
	switch el {
	case SlideRibbon:
		vkey = variant & 1
	case LongHoldBeam, VerticalLongBeam:
		vkey = variant & 3
	default:
		vkey = 0
	}
	u := float64(widthPx) / 160.0
	dw := int(math.Round(116 * u))
	dh := int(math.Round(54 * u))
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	return s.cached(fmt.Sprintf("rb/dome/%d/%d/%d/%d", el, b2i(blue), vkey, widthPx), func() *Sprite {
		sp := newSprite(dw, dh)
		w, h := float64(dw), float64(dh)
		for y := 0; y < dh; y++ {
			for x := 0; x < dw; x++ {
				px := float64(x) + 0.5 - w/2
				py := float64(y) + 0.5 - h/2
				r, g, b, al := sheet.sample(dome, px, py, w, h)
				var a acc
				a.addRGB(r*al, g*al, b*al, 1)
				a.finish(sp, x, y)
			}
		}
		return sp
	})
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}
