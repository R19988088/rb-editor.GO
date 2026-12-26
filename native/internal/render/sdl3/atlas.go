package sdl3

import (
	"sort"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// 运行时统一图集：把静态图片、字形和纯色白色像素打包进少量 2048×2048 RGBA 纹理页。
// 同一纹理页上的图元可以在 SDL_RenderGeometry 中连续合批；相比每张图片一张纹理，
// 可把选曲/演奏每帧 100+ 次纹理切换与 flush 压到个位数。
const (
	atlasPageSize  = 4096
	maxAtlasImgDim = 1024 // 超过该尺寸的大图（全屏背景/逐帧动画）保留独立纹理
	// 页 0 左上角 4×4 纯白块，供所有纯色/渐变几何体共享纹理采样。
	atlasWhiteBlock = 4
)

// skySeg 是天空线打包器中的一段：从 x 起宽度 w，当前顶部高度 y。
type skySeg struct {
	x, w, y int
}

type atlasPage struct {
	idx  int
	w, h int
	tex  *sdl.Texture
	sky  []skySeg
}

// atlasRegion 记录一张图片/字形在某个图集页中的纹理与归一化 UV。
type atlasRegion struct {
	page *atlasPage
	u0   float32
	v0   float32
	u1   float32
	v1   float32
	w, h int
}

func newAtlasPage(r *Renderer, idx int) *atlasPage {
	p := &atlasPage{idx: idx, w: atlasPageSize, h: atlasPageSize}
	if r.sr != nil {
		tex := sdl.CreateTexture(r.sr, sdl.PixelFormatRGBA32, sdl.TextureAccessStreaming, int32(p.w), int32(p.h))
		if tex != nil {
			_ = sdl.SetTextureBlendMode(tex, sdl.BlendModeBlend)
			_ = sdl.SetTextureScaleMode(tex, sdl.ScaleModeLinear)
		}
		p.tex = tex
	}
	if idx == 0 {
		// 预留 4×4 纯白区域；图集不常驻 CPU 像素副本（CPU 内存占用与纹理尺寸无关）。
		white := make([]byte, atlasWhiteBlock*atlasWhiteBlock*4)
		for i := range white {
			white[i] = 255
		}
		if p.tex != nil {
			rc := sdl.Rect{X: 0, Y: 0, W: atlasWhiteBlock, H: atlasWhiteBlock}
			sdl.UpdateTexture(p.tex, &rc, unsafe.Pointer(&white[0]), int32(atlasWhiteBlock*4))
		}
		p.sky = []skySeg{{x: 0, w: atlasWhiteBlock, y: atlasWhiteBlock}, {x: atlasWhiteBlock, w: p.w - atlasWhiteBlock, y: 0}}
	} else {
		p.sky = []skySeg{{x: 0, w: p.w, y: 0}}
	}
	return p
}

func (p *atlasPage) alloc(w, h int) (x, y int, ok bool) {
	if w <= 0 || h <= 0 || w > p.w || h > p.h || len(p.sky) == 0 {
		return 0, 0, false
	}
	// 天空线（Skyline）bottom-left：在每一段左边界尝试落位，取顶部最低的位置。
	bestY, bestX := p.h+1, -1
	for i := 0; i < len(p.sky); i++ {
		sx := p.sky[i].x
		if sx+w > p.w {
			break
		}
		top := 0
		right := sx + w
		for j := i; j < len(p.sky) && p.sky[j].x < right; j++ {
			if p.sky[j].y > top {
				top = p.sky[j].y
			}
		}
		if top+h > p.h {
			continue
		}
		if top < bestY {
			bestY, bestX = top, sx
			if top == 0 {
				break
			}
		}
	}
	if bestX < 0 {
		return 0, 0, false
	}
	// 更新天空线：移除被占据的区间，左右被截断的保留，再插入新顶部并合并同高相邻段。
	right := bestX + w
	newTop := bestY + h
	out := make([]skySeg, 0, len(p.sky)+2)
	for _, s := range p.sky {
		sEnd := s.x + s.w
		if sEnd <= bestX || s.x >= right {
			out = append(out, s)
			continue
		}
		if s.x < bestX {
			out = append(out, skySeg{x: s.x, w: bestX - s.x, y: s.y})
		}
		if sEnd > right {
			out = append(out, skySeg{x: right, w: sEnd - right, y: s.y})
		}
	}
	out = append(out, skySeg{x: bestX, w: w, y: newTop})
	sort.Slice(out, func(i, j int) bool { return out[i].x < out[j].x })
	merged := out[:0]
	for _, s := range out {
		if s.w <= 0 {
			continue
		}
		if n := len(merged); n > 0 && merged[n-1].y == s.y && merged[n-1].x+merged[n-1].w == s.x {
			merged[n-1].w += s.w
		} else {
			merged = append(merged, s)
		}
	}
	p.sky = merged
	return bestX, bestY, true
}

// atlasAdd 在统一图集中分配 w×h 区域，并调用 fill(dst, stride) 写入直通 RGBA 像素。
// 返回 nil 表示尺寸超过单页上限或创建纹理失败。
func (r *Renderer) atlasAdd(w, h int, fill func(dst []byte, stride int)) *atlasRegion {
	if w <= 0 || h <= 0 || w > atlasPageSize || h > atlasPageSize {
		return nil
	}
	var page *atlasPage
	var x, y int
	for _, p := range r.atlasPages {
		if px, py, ok := p.alloc(w, h); ok {
			page, x, y = p, px, py
			break
		}
	}
	if page == nil {
		if len(r.atlasPages) == 0 {
			page = newAtlasPage(r, 0)
		} else {
			page = newAtlasPage(r, len(r.atlasPages))
		}
		r.atlasPages = append(r.atlasPages, page)
		px, py, ok := page.alloc(w, h)
		if !ok {
			return nil
		}
		x, y = px, py
	}
	need := w * h * 4
	if cap(r.atlasStage) < need {
		r.atlasStage = make([]byte, need)
	}
	buf := r.atlasStage[:need]
	clear(buf)
	stride := w * 4
	fill(buf, stride)
	if page.tex != nil {
		rc := sdl.Rect{X: int32(x), Y: int32(y), W: int32(w), H: int32(h)}
		sdl.UpdateTexture(page.tex, &rc, unsafe.Pointer(&buf[0]), int32(stride))
	}
	aw, ah := float32(page.w), float32(page.h)
	return &atlasRegion{
		page: page,
		u0:   float32(x) / aw,
		v0:   float32(y) / ah,
		u1:   float32(x+w) / aw,
		v1:   float32(y+h) / ah,
		w:    w,
		h:    h,
	}
}

// whiteInfo 返回页 0 纯白像素的纹理与中心 UV（线性采样下 4×4 块中心始终为白）。
func (r *Renderer) whiteInfo() (*sdl.Texture, float32, float32) {
	if r.whiteReady {
		return r.whiteT, r.whiteU, r.whiteV
	}
	if len(r.atlasPages) == 0 {
		r.atlasPages = append(r.atlasPages, newAtlasPage(r, 0))
	}
	p := r.atlasPages[0]
	r.whiteT = p.tex
	r.whiteU = (atlasWhiteBlock / 2.0) / float32(p.w)
	r.whiteV = (atlasWhiteBlock / 2.0) / float32(p.h)
	r.whiteReady = true
	return r.whiteT, r.whiteU, r.whiteV
}
