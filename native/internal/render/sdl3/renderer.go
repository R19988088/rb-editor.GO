// Package sdl3 是 RBEditor 的 SDL3 2D 渲染后端，实现 render.Backend。
//
// 设计要点（面向最低帧延迟）：
//   - 所有顶点由本包统一变换到物理像素后，通过 SDL_RenderGeometry 提交；
//     同一纹理 / 同一混合模式的连续图元合并成一批，避免逐图元切换渲染状态。
//   - 文本使用内嵌 TTF（文渊宋体 / 江城圆体）纯 Go 光栅化为字形图集贴图，
//     不依赖平台 GDI / DirectWrite / CoreText，Windows / Android / iOS 行为一致。
//   - 渐变、圆角矩形、椭圆、路径全部网格化后走同一批处理管线，避免 SDL_RenderTexture
//     逐张旋转或切换纹理带来的刷新开销。
package sdl3

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"sync"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"golang.org/x/image/font/opentype"
	"rbeditor/internal/render"
)

var _ render.Backend = (*Renderer)(nil)

// imageEntry 保存一张命名图片。像素在首次绘制或预热时才上传为 SDL 纹理，
// 避免启动时一次性创建上千张 GPU 纹理造成首帧卡顿。
type imageEntry struct {
	w, h      int
	rgba      []byte // 直通 alpha RGBA
	tex       *sdl.Texture
	atlas     *atlasRegion // 小图打包进统一图集后的位置；与 tex 互斥
	streaming bool
	dirty     bool
}

type clipEntry struct {
	has  bool
	rect sdl.Rect
}

// Renderer 是 SDL3 实现的 2D 渲染器。
type Renderer struct {
	win *sdl.Window
	sr  *sdl.Renderer

	dpi     float32 // 96 = 1 CSS px = 1 物理像素
	pixelW  int
	pixelH  int
	width   float32 // CSS 逻辑宽度
	height  float32 // CSS 逻辑高度
	canvas  render.Color
	batchOK bool

	mat      [6]float32 // m11, m12, m21, m22, dx, dy
	clipSt   []clipEntry
	additive bool

	// 顶点批处理
	verts         []sdl.Vertex
	indices       []int32
	batchTex      *sdl.Texture
	batchSet      bool
	batchAdditive bool

	// 图片
	mu     sync.Mutex
	images map[string]*imageEntry
	warmQ  []string
	warmAt map[string]bool

	// 文本 / 字体
	fontMu   sync.Mutex
	fontData map[string][]byte
	ttf      map[string]*opentype.Font
	faces    map[faceKey]*fontFace
	glyphs   map[glyphKey]glyphInfo

	// 统一图集（图片 + 字形 + 纯色白点共享纹理页）
	atlasPages []*atlasPage
	atlasStage []byte
	whiteReady bool
	whiteT     *sdl.Texture
	whiteU     float32
	whiteV     float32

	// 统计
	statFrames      int
	statFlushes     int
	statVerts       int
	statTexSwitches int
	statUploads     int
	statUploadNs    int64
	linearCreates   int
	radialCreates   int
	layoutCreates   int
	layoutEvicts    int
	linearCacheCnt  int
	radialCacheCnt  int
}

// New 包装已创建的 SDL 窗口与渲染器。窗口/渲染器生命周期由调用方管理，Close 只释放本后端资源。
func New(win *sdl.Window, sr *sdl.Renderer) *Renderer {
	r := &Renderer{
		win:      win,
		sr:       sr,
		dpi:      96,
		images:   make(map[string]*imageEntry),
		warmAt:   make(map[string]bool),
		fontData: make(map[string][]byte),
		ttf:      make(map[string]*opentype.Font),
		faces:    make(map[faceKey]*fontFace),
		glyphs:   make(map[glyphKey]glyphInfo),
		mat:      [6]float32{1, 0, 0, 1, 0, 0},
	}
	if sc := float32(sdl.GetWindowDisplayScale(win)); sc > 0.01 {
		r.dpi = 96 * sc
	}
	var pw, ph int32
	if sdl.GetWindowSizeInPixels(win, &pw, &ph) && pw > 0 && ph > 0 {
		r.Resize(int(pw), int(ph))
	} else {
		var rw, rh int32
		sdl.GetCurrentRenderOutputSize(sr, &rw, &rh)
		if rw > 0 && rh > 0 {
			r.Resize(int(rw), int(rh))
		} else {
			r.width, r.height = 768, 1360
			r.pixelW, r.pixelH = 768, 1360
		}
	}
	return r
}

func (r *Renderer) Close() {
	if r == nil {
		return
	}
	r.flush()
	r.mu.Lock()
	for _, e := range r.images {
		if e.tex != nil {
			sdl.DestroyTexture(e.tex)
			e.tex = nil
		}
	}
	r.images = make(map[string]*imageEntry)
	r.mu.Unlock()
	r.fontMu.Lock()
	for _, p := range r.atlasPages {
		if p.tex != nil {
			sdl.DestroyTexture(p.tex)
			p.tex = nil
		}
	}
	r.atlasPages = nil
	r.whiteReady = false
	r.whiteT = nil
	for _, f := range r.faces {
		if f != nil && f.face != nil {
			_ = f.face.Close()
		}
	}
	r.faces = make(map[faceKey]*fontFace)
	r.glyphs = make(map[glyphKey]glyphInfo)
	r.ttf = make(map[string]*opentype.Font)
	r.fontMu.Unlock()
}

func (r *Renderer) SetDPI(dpi float32) {
	if dpi <= 0 {
		dpi = 96
	}
	r.dpi = dpi
	if r.pixelW > 0 && r.pixelH > 0 {
		sc := r.Scale()
		r.width = float32(r.pixelW) / sc
		r.height = float32(r.pixelH) / sc
	}
}

func (r *Renderer) DPI() float32 { return r.dpi }
func (r *Renderer) Scale() float32 {
	if r.dpi <= 0 {
		return 1
	}
	return r.dpi / 96
}
func (r *Renderer) Size() (float32, float32) { return r.width, r.height }
func (r *Renderer) PixelSize() (int, int)    { return r.pixelW, r.pixelH }

func (r *Renderer) Resize(pixelW, pixelH int) {
	if pixelW <= 0 || pixelH <= 0 {
		return
	}
	r.pixelW, r.pixelH = pixelW, pixelH
	sc := r.Scale()
	r.width = float32(pixelW) / sc
	r.height = float32(pixelH) / sc
}

func (r *Renderer) Begin(canvas render.Color) bool {
	if r == nil || r.sr == nil {
		return false
	}
	r.flush()
	r.statFrames++
	r.canvas = canvas
	r.mat = [6]float32{1, 0, 0, 1, 0, 0}
	r.clipSt = r.clipSt[:0]
	r.additive = false
	r.batchSet = false
	r.batchTex = nil
	_ = sdl.SetRenderClipRect(r.sr, nil)
	_ = sdl.SetRenderDrawBlendMode(r.sr, sdl.BlendModeBlend)
	sdl.SetRenderDrawColor(r.sr, u8(canvas.R), u8(canvas.G), u8(canvas.B), u8(canvas.A))
	sdl.RenderClear(r.sr)
	return true
}

func (r *Renderer) End() {
	if r == nil || r.sr == nil {
		return
	}
	r.flush()
	sdl.RenderPresent(r.sr)
}

func u8(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}

// CapturePNG 在 End() 之前抓取当前渲染目标到 PNG，供跨后端视觉回归对比使用。
func (r *Renderer) CapturePNG(path string) error {
	if r == nil || r.sr == nil {
		return fmt.Errorf("SDL 渲染器未初始化")
	}
	r.flush()
	surf := sdl.RenderReadPixels(r.sr, nil)
	if surf == nil {
		return fmt.Errorf("RenderReadPixels 失败: %s", sdl.GetError())
	}
	defer sdl.DestroySurface(surf)
	if !sdl.SavePNG(surf, path) {
		return fmt.Errorf("SavePNG 失败: %s", sdl.GetError())
	}
	return nil
}

// ── 批处理 ─────────────────────────────────────────────────────────────

func (r *Renderer) useTexture(tex *sdl.Texture) {
	if r.batchSet && r.batchTex == tex && r.batchAdditive == r.additive {
		return
	}
	r.flush()
	r.statTexSwitches++
	r.batchTex = tex
	r.batchSet = true
	r.batchAdditive = r.additive
	// SDL_RenderGeometry 对带纹理的几何体使用纹理自身混合模式（不带纹理时用渲染器
	// draw blend mode）。加色特效必须切换纹理混合模式，否则官方黑底 RGB 特效帧会被
	// 当成不透明黑色贴图覆盖到画面上。
	if tex != nil {
		var mode sdl.BlendMode = sdl.BlendModeBlend
		if r.additive {
			mode = sdl.BlendModeAdd
		}
		_ = sdl.SetTextureBlendMode(tex, mode)
	}
}

func (r *Renderer) flush() {
	if len(r.verts) == 0 || r.sr == nil {
		r.verts = r.verts[:0]
		r.indices = r.indices[:0]
		return
	}
	r.statFlushes++
	r.statVerts += len(r.verts)
	sdl.RenderGeometry(r.sr, r.batchTex, r.verts, r.indices)
	r.verts = r.verts[:0]
	r.indices = r.indices[:0]
}

func (r *Renderer) vertex(x, y float32, c render.Color, u, v float32) sdl.Vertex {
	// 当前变换：D2D 约定 [m11 m12; m21 m22] 列向量布局：
	// x' = x*m11 + y*m21 + dx；y' = x*m12 + y*m22 + dy
	m := &r.mat
	lx := x*m[0] + y*m[2] + m[4]
	ly := x*m[1] + y*m[3] + m[5]
	sc := r.Scale()
	return sdl.Vertex{
		Position: sdl.FPoint{X: lx * sc, Y: ly * sc},
		Color:    sdl.FColor{R: c.R, G: c.G, B: c.B, A: c.A},
		TexCoord: sdl.FPoint{X: u, Y: v},
	}
}

func (r *Renderer) addTri(tex *sdl.Texture, a, b, c sdl.Vertex) {
	r.useTexture(tex)
	base := int32(len(r.verts))
	r.verts = append(r.verts, a, b, c)
	r.indices = append(r.indices, base, base+1, base+2)
}

func (r *Renderer) addQuad(tex *sdl.Texture, a, b, c, d sdl.Vertex) {
	r.useTexture(tex)
	base := int32(len(r.verts))
	r.verts = append(r.verts, a, b, c, d)
	r.indices = append(r.indices, base, base+1, base+2, base, base+2, base+3)
}

// addColoredTri/addColoredQuad 用图集页 0 的纯白像素采样，让纯色几何与字形/小图
// 共享同一张纹理，避免在图片与纯色图形之间来回切换渲染状态。
func (r *Renderer) addColoredTri(a, b, c sdl.Vertex) {
	tex, u, v := r.whiteInfo()
	a.TexCoord = sdl.FPoint{X: u, Y: v}
	b.TexCoord = sdl.FPoint{X: u, Y: v}
	c.TexCoord = sdl.FPoint{X: u, Y: v}
	r.addTri(tex, a, b, c)
}
func (r *Renderer) addColoredQuad(a, b, c, d sdl.Vertex) {
	tex, u, v := r.whiteInfo()
	uv := sdl.FPoint{X: u, Y: v}
	a.TexCoord, b.TexCoord, c.TexCoord, d.TexCoord = uv, uv, uv, uv
	r.addQuad(tex, a, b, c, d)
}

// localQuad 把逻辑坐标矩形拆为两个三角形（纯色，无纹理）。
func (r *Renderer) fillRectRaw(rect render.Rect, c render.Color) {
	if rect.Empty() {
		return
	}
	v0 := r.vertex(rect.L, rect.T, c, 0, 0)
	v1 := r.vertex(rect.R, rect.T, c, 0, 0)
	v2 := r.vertex(rect.R, rect.B, c, 0, 0)
	v3 := r.vertex(rect.L, rect.B, c, 0, 0)
	r.addColoredQuad(v0, v1, v2, v3)
}

// ── 裁剪与变换 ─────────────────────────────────────────────────────────

func (r *Renderer) currentClip() clipEntry {
	if n := len(r.clipSt); n > 0 {
		return r.clipSt[n-1]
	}
	return clipEntry{}
}

func (r *Renderer) applyClipEntry(e clipEntry) {
	r.flush()
	if e.has {
		rc := e.rect
		_ = sdl.SetRenderClipRect(r.sr, &rc)
	} else {
		_ = sdl.SetRenderClipRect(r.sr, nil)
	}
}

func (r *Renderer) PushClip(rect render.Rect) {
	if rect.Empty() {
		r.clipSt = append(r.clipSt, r.currentClip())
		return
	}
	// 变换后的轴对齐包围盒
	cx := [4]float32{rect.L, rect.R, rect.R, rect.L}
	cy := [4]float32{rect.T, rect.T, rect.B, rect.B}
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	sc := r.Scale()
	for i := 0; i < 4; i++ {
		m := &r.mat
		x := (cx[i]*m[0] + cy[i]*m[2] + m[4]) * sc
		y := (cx[i]*m[1] + cy[i]*m[3] + m[5]) * sc
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}
	clip := sdl.Rect{X: int32(math.Floor(float64(minX))), Y: int32(math.Floor(float64(minY))), W: int32(math.Ceil(float64(maxX))) - int32(math.Floor(float64(minX))), H: int32(math.Ceil(float64(maxY))) - int32(math.Floor(float64(minY)))}
	if clip.W < 0 {
		clip.W = 0
	}
	if clip.H < 0 {
		clip.H = 0
	}
	if prev := r.currentClip(); prev.has {
		// 与上层裁剪求交
		x0 := maxI32(clip.X, prev.rect.X)
		y0 := maxI32(clip.Y, prev.rect.Y)
		x1 := minI32(clip.X+clip.W, prev.rect.X+prev.rect.W)
		y1 := minI32(clip.Y+clip.H, prev.rect.Y+prev.rect.H)
		clip = sdl.Rect{X: x0, Y: y0, W: maxI32(0, x1-x0), H: maxI32(0, y1-y0)}
	}
	entry := clipEntry{has: true, rect: clip}
	r.clipSt = append(r.clipSt, entry)
	r.applyClipEntry(entry)
}

func maxI32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}
func minI32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func (r *Renderer) PopClip() {
	if len(r.clipSt) == 0 {
		return
	}
	r.clipSt = r.clipSt[:len(r.clipSt)-1]
	r.applyClipEntry(r.currentClip())
}

func (r *Renderer) SetTransform(m11, m12, m21, m22, dx, dy float32) {
	r.mat = [6]float32{m11, m12, m21, m22, dx, dy}
}

func (r *Renderer) ResetTransform() {
	r.mat = [6]float32{1, 0, 0, 1, 0, 0}
}

func (r *Renderer) SetAdditive(on bool) {
	if r.additive == on {
		return
	}
	r.flush()
	r.additive = on
	if on {
		_ = sdl.SetRenderDrawBlendMode(r.sr, sdl.BlendModeAdd)
	} else {
		_ = sdl.SetRenderDrawBlendMode(r.sr, sdl.BlendModeBlend)
	}
}

func (r *Renderer) SupportsAdditive() bool { return true }

// ── 图元 ───────────────────────────────────────────────────────────────

func clampRadius(rect render.Rect, rx, ry float32) (float32, float32) {
	if rx < 0 {
		rx = 0
	}
	if ry < 0 {
		ry = 0
	}
	if hw := rect.W() / 2; rx > hw {
		rx = hw
	}
	if hh := rect.H() / 2; ry > hh {
		ry = hh
	}
	return rx, ry
}

type pt struct{ x, y float32 }

// roundedPoints 生成顺时针（屏幕 y 向下）圆角矩形边界点。
// 每条边/圆角使用固定 segs 段，保证半径变化时点数一致，便于描边成环。
func roundedPoints(rect render.Rect, rx, ry float32, segs int) []pt {
	if segs < 2 {
		segs = 2
	}
	rx, ry = clampRadius(rect, rx, ry)
	l, t, rr, b := rect.L, rect.T, rect.R, rect.B
	if rx <= 0.001 || ry <= 0.001 {
		return []pt{{l, t}, {rr, t}, {rr, b}, {l, b}}
	}
	out := make([]pt, 0, segs*4+4)
	// 上边（左→右）
	out = append(out, pt{l + rx, t}, pt{rr - rx, t})
	// 右上角 -90° → 0°
	for i := 1; i <= segs; i++ {
		a := -math.Pi/2 + math.Pi/2*float64(i)/float64(segs)
		out = append(out, pt{rr - rx + rx*float32(math.Cos(a)), t + ry + ry*float32(math.Sin(a))})
	}
	// 右边（上→下）
	out = append(out, pt{rr, b - ry})
	// 右下角 0° → 90°
	for i := 1; i <= segs; i++ {
		a := math.Pi / 2 * float64(i) / float64(segs)
		out = append(out, pt{rr - rx + rx*float32(math.Cos(a)), b - ry + ry*float32(math.Sin(a))})
	}
	// 下边（右→左）
	out = append(out, pt{l + rx, b})
	// 左下角 90° → 180°
	for i := 1; i <= segs; i++ {
		a := math.Pi/2 + math.Pi/2*float64(i)/float64(segs)
		out = append(out, pt{l + rx + rx*float32(math.Cos(a)), b - ry + ry*float32(math.Sin(a))})
	}
	// 左边（下→上）
	out = append(out, pt{l, t + ry})
	// 左上角 180° → 270°
	for i := 1; i <= segs; i++ {
		a := math.Pi + math.Pi/2*float64(i)/float64(segs)
		out = append(out, pt{l + rx + rx*float32(math.Cos(a)), t + ry + ry*float32(math.Sin(a))})
	}
	return out
}

func (r *Renderer) FillRect(rect render.Rect, c render.Color) {
	if rect.Empty() {
		return
	}
	r.fillRectRaw(rect, c)
}

func (r *Renderer) FillRoundedRect(rect render.Rect, rx, ry float32, c render.Color) {
	if rect.Empty() {
		return
	}
	rx, ry = clampRadius(rect, rx, ry)
	if rx <= 0.001 || ry <= 0.001 {
		r.fillRectRaw(rect, c)
		return
	}
	pts := roundedPoints(rect, rx, ry, 8)
	cx := (rect.L + rect.R) / 2
	cy := (rect.T + rect.B) / 2
	vc := r.vertex(cx, cy, c, 0, 0)
	for i := 0; i < len(pts); i++ {
		a := r.vertex(pts[i].x, pts[i].y, c, 0, 0)
		b := r.vertex(pts[(i+1)%len(pts)].x, pts[(i+1)%len(pts)].y, c, 0, 0)
		r.addColoredTri(vc, a, b)
	}
}

func (r *Renderer) StrokeRoundedRect(rect render.Rect, rx, ry float32, c render.Color, width float32) {
	if rect.Empty() || width <= 0 {
		return
	}
	rx, ry = clampRadius(rect, rx, ry)
	outer := roundedPoints(rect, rx, ry, 8)
	// 内轮廓：四边内缩 width
	innerRect := render.Rect{L: rect.L + width, T: rect.T + width, R: rect.R - width, B: rect.B - width}
	if innerRect.Empty() {
		r.FillRoundedRect(rect, rx, ry, c)
		return
	}
	irx, iry := rx-width, ry-width
	inner := roundedPoints(innerRect, irx, iry, 8)
	// 两种边界点数可能不同（直边时 4 点），分别按参数采样成等长环。
	n := len(outer)
	if n < 8 {
		n = 8
	}
	for i := 0; i < n; i++ {
		u0 := float32(i) / float32(n)
		u1 := float32(i+1) / float32(n)
		o0 := samplePoly(outer, u0)
		o1 := samplePoly(outer, u1)
		i0 := samplePoly(inner, u0)
		i1 := samplePoly(inner, u1)
		r.addColoredQuad(
			r.vertex(o0.x, o0.y, c, 0, 0),
			r.vertex(o1.x, o1.y, c, 0, 0),
			r.vertex(i1.x, i1.y, c, 0, 0),
			r.vertex(i0.x, i0.y, c, 0, 0),
		)
	}
}

// samplePoly 按周长归一化参数（0..1）在闭合多边形边界上采样一个点，
// 用于把不同点数的外/内轮廓对齐成环带。
func samplePoly(pts []pt, u float32) pt {
	m := len(pts)
	if m == 0 {
		return pt{}
	}
	u = u - float32(math.Floor(float64(u)))
	total := float32(0)
	for i := 0; i < m; i++ {
		a, b := pts[i], pts[(i+1)%m]
		total += float32(math.Hypot(float64(b.x-a.x), float64(b.y-a.y)))
	}
	if total <= 0.001 {
		return pts[0]
	}
	target := u * total
	acc := float32(0)
	for i := 0; i < m; i++ {
		a, b := pts[i], pts[(i+1)%m]
		seg := float32(math.Hypot(float64(b.x-a.x), float64(b.y-a.y)))
		if acc+seg >= target || i == m-1 {
			t := float32(0)
			if seg > 0.0001 {
				t = (target - acc) / seg
			}
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			return pt{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t}
		}
		acc += seg
	}
	return pts[0]
}

func ellipsePoints(cx, cy, rx, ry float32, n int) []pt {
	if n < 12 {
		n = 12
	}
	out := make([]pt, n)
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / float64(n)
		out[i] = pt{cx + rx*float32(math.Cos(a)), cy + ry*float32(math.Sin(a))}
	}
	return out
}

func (r *Renderer) FillEllipse(cx, cy, rx, ry float32, c render.Color) {
	if rx <= 0 || ry <= 0 {
		return
	}
	pts := ellipsePoints(cx, cy, rx, ry, 48)
	vc := r.vertex(cx, cy, c, 0, 0)
	for i := 0; i < len(pts); i++ {
		a := r.vertex(pts[i].x, pts[i].y, c, 0, 0)
		b := r.vertex(pts[(i+1)%len(pts)].x, pts[(i+1)%len(pts)].y, c, 0, 0)
		r.addColoredTri(vc, a, b)
	}
}

func (r *Renderer) StrokeEllipse(cx, cy, rx, ry float32, c render.Color, width float32, dash uint32) {
	if rx <= 0 || ry <= 0 || width <= 0 {
		return
	}
	outer := ellipsePoints(cx, cy, rx+width/2, ry+width/2, 56)
	inner := ellipsePoints(cx, cy, maxF32(rx-width/2, 0), maxF32(ry-width/2, 0), 56)
	for i := 0; i < len(outer); i++ {
		j := (i + 1) % len(outer)
		// 虚线：按段跳过一部分，近似圆环虚线
		if dash != render.DashSolid && i%4 == 2 {
			continue
		}
		r.addColoredQuad(
			r.vertex(outer[i].x, outer[i].y, c, 0, 0),
			r.vertex(outer[j].x, outer[j].y, c, 0, 0),
			r.vertex(inner[j].x, inner[j].y, c, 0, 0),
			r.vertex(inner[i].x, inner[i].y, c, 0, 0),
		)
	}
}

func maxF32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// drawSegment 绘制一条有宽度线段（矩形主体；圆头由调用方追加圆帽）。
func (r *Renderer) drawSegment(x1, y1, x2, y2 float32, c render.Color, width float32) {
	if width <= 0 || (x1 == x2 && y1 == y2) {
		return
	}
	dx, dy := x2-x1, y2-y1
	ln := float32(math.Hypot(float64(dx), float64(dy)))
	if ln <= 0.00001 {
		return
	}
	nx, ny := -dy/ln*width/2, dx/ln*width/2
	r.addColoredQuad(
		r.vertex(x1+nx, y1+ny, c, 0, 0),
		r.vertex(x2+nx, y2+ny, c, 0, 0),
		r.vertex(x2-nx, y2-ny, c, 0, 0),
		r.vertex(x1-nx, y1-ny, c, 0, 0),
	)
}

func (r *Renderer) drawSegmentCaps(x1, y1, x2, y2 float32, c render.Color, width float32, capStyle uint32) {
	r.drawSegment(x1, y1, x2, y2, c, width)
	if capStyle == render.CapRound && width > 1 {
		r.FillEllipse(x1, y1, width/2, width/2, c)
		r.FillEllipse(x2, y2, width/2, width/2, c)
	}
}

// dashPattern 返回 D2D 内置虚线样式的 [on, off, ...] 长度（以线宽为倍数）。
func dashPattern(dash uint32) []float32 {
	switch dash {
	case render.DashDash:
		return []float32{4, 2}
	case render.DashDot:
		return []float32{1, 2}
	default:
		return nil
	}
}

func (r *Renderer) DrawLine(x1, y1, x2, y2 float32, c render.Color, width float32, capStyle, dash uint32) {
	r.DrawLineEx(x1, y1, x2, y2, c, width, capStyle, render.JoinRound, dash)
}

func (r *Renderer) DrawLineEx(x1, y1, x2, y2 float32, c render.Color, width float32, capStyle, join, dash uint32) {
	if width <= 0 {
		return
	}
	pat := dashPattern(dash)
	if pat != nil {
		r.strokeDashedPolyline([]pt{{x1, y1}, {x2, y2}}, c, width, capStyle, scalePattern(pat, width))
		return
	}
	r.drawSegmentCaps(x1, y1, x2, y2, c, width, capStyle)
}

func scalePattern(pat []float32, width float32) []float32 {
	out := make([]float32, len(pat))
	for i, v := range pat {
		out[i] = v * width
	}
	return out
}

func (r *Renderer) DrawDashedVLinePhysical(xCenterPx, y0Px, y1Px float32, col render.Color, scale, onPx, offPx float32) {
	if y1Px <= y0Px || scale <= 0 || onPx <= 0 || offPx <= 0 {
		return
	}
	x := xCenterPx / scale
	y0 := y0Px / scale
	y1 := y1Px / scale
	width := float32(1) / scale
	r.strokeDashedPolyline([]pt{{x, y0}, {x, y1}}, col, width, render.CapFlat, []float32{onPx / scale, offPx / scale})
}

func (r *Renderer) strokeDashedPolyline(pts []pt, c render.Color, width float32, capStyle uint32, dashes []float32) {
	if len(dashes) < 2 {
		return
	}
	// 累加各段，按 dashes 交替绘制。
	di := 0
	remain := dashes[0]
	drawOn := true
	for i := 0; i+1 < len(pts); i++ {
		x1, y1 := pts[i].x, pts[i].y
		x2, y2 := pts[i+1].x, pts[i+1].y
		seg := float32(math.Hypot(float64(x2-x1), float64(y2-y1)))
		if seg <= 0.00001 {
			continue
		}
		pos := float32(0)
		for pos < seg-0.0001 {
			if remain <= 0.0001 {
				drawOn = !drawOn
				di = (di + 1) % len(dashes)
				remain = dashes[di]
				if remain <= 0.0001 {
					remain = 0.001
				}
			}
			step := remain
			if step > seg-pos {
				step = seg - pos
			}
			if drawOn {
				t0 := pos / seg
				t1 := (pos + step) / seg
				ax := x1 + (x2-x1)*t0
				ay := y1 + (y2-y1)*t0
				bx := x1 + (x2-x1)*t1
				by := y1 + (y2-y1)*t1
				r.drawSegmentCaps(ax, ay, bx, by, c, width, capStyle)
			}
			pos += step
			remain -= step
		}
	}
}

// ── 渐变 ───────────────────────────────────────────────────────────────

// evalStops 按 D2D 方式（预乘 alpha 插值）计算渐变颜色。
func evalStops(stops []render.Stop, t float32) render.Color {
	n := len(stops)
	if n == 0 {
		return render.Color{}
	}
	if t <= stops[0].Pos {
		return stops[0].Color
	}
	if t >= stops[n-1].Pos {
		return stops[n-1].Color
	}
	// 找到包含 t 的区间；Pos 假定已升序（调用方通常会这样传）。
	for i := 0; i+1 < n; i++ {
		a, b := stops[i], stops[i+1]
		if t < a.Pos || t > b.Pos {
			continue
		}
		span := b.Pos - a.Pos
		k := float32(0)
		if span > 1e-6 {
			k = (t - a.Pos) / span
		}
		ca := a.Color
		cb := b.Color
		ar := ca.R*ca.A + (cb.R*cb.A-ca.R*ca.A)*k
		ag := ca.G*ca.A + (cb.G*cb.A-ca.G*ca.A)*k
		ab := ca.B*ca.A + (cb.B*cb.A-ca.B*ca.A)*k
		aa := ca.A + (cb.A-ca.A)*k
		if aa <= 1e-5 {
			return render.Color{A: 0}
		}
		return render.Color{R: ar / aa, G: ag / aa, B: ab / aa, A: aa}
	}
	return stops[n-1].Color
}

func (r *Renderer) FillLinearGradient(rect render.Rect, x1, y1, x2, y2 float32, stops ...render.Stop) {
	if rect.Empty() || len(stops) == 0 {
		return
	}
	r.linearCreates++
	dx, dy := x2-x1, y2-y1
	den := dx*dx + dy*dy
	eval := func(x, y float32) render.Color {
		t := float32(0)
		if den > 1e-8 {
			t = ((x-x1)*dx + (y-y1)*dy) / den
		}
		return evalStops(stops, t)
	}
	const grid = 10
	steps := grid
	for j := 0; j < steps; j++ {
		ty0 := float32(j) / float32(steps)
		ty1 := float32(j+1) / float32(steps)
		y0 := rect.T + rect.H()*ty0
		y1 := rect.T + rect.H()*ty1
		for i := 0; i < steps; i++ {
			tx0 := float32(i) / float32(steps)
			tx1 := float32(i+1) / float32(steps)
			x0 := rect.L + rect.W()*tx0
			x1 := rect.L + rect.W()*tx1
			c00 := eval(x0, y0)
			c10 := eval(x1, y0)
			c11 := eval(x1, y1)
			c01 := eval(x0, y1)
			r.addColoredQuad(
				r.vertex(x0, y0, c00, 0, 0),
				r.vertex(x1, y0, c10, 0, 0),
				r.vertex(x1, y1, c11, 0, 0),
				r.vertex(x0, y1, c01, 0, 0),
			)
		}
	}
}

func (r *Renderer) FillRoundedGradient(rect render.Rect, rx, ry, x1, y1, x2, y2 float32, stops ...render.Stop) {
	if rect.Empty() || len(stops) == 0 {
		return
	}
	r.linearCreates++
	rx, ry = clampRadius(rect, rx, ry)
	if rx <= 0.001 || ry <= 0.001 {
		r.FillLinearGradient(rect, x1, y1, x2, y2, stops...)
		return
	}
	dx, dy := x2-x1, y2-y1
	den := dx*dx + dy*dy
	eval := func(x, y float32) render.Color {
		t := float32(0)
		if den > 1e-8 {
			t = ((x-x1)*dx + (y-y1)*dy) / den
		}
		return evalStops(stops, t)
	}
	outer := roundedPoints(rect, rx, ry, 10)
	cx := (rect.L + rect.R) / 2
	cy := (rect.T + rect.B) / 2
	const rings = 5
	verts := func(scale float32, p pt) pt {
		return pt{cx + (p.x-cx)*scale, cy + (p.y-cy)*scale}
	}
	for ring := 0; ring < rings; ring++ {
		s0 := float32(1) - float32(ring)/float32(rings)
		s1 := float32(1) - float32(ring+1)/float32(rings)
		for i := 0; i < len(outer); i++ {
			a := outer[i]
			b := outer[(i+1)%len(outer)]
			a0 := verts(s0, a)
			b0 := verts(s0, b)
			a1 := verts(s1, a)
			b1 := verts(s1, b)
			r.addColoredQuad(
				r.vertex(a0.x, a0.y, eval(a0.x, a0.y), 0, 0),
				r.vertex(b0.x, b0.y, eval(b0.x, b0.y), 0, 0),
				r.vertex(b1.x, b1.y, eval(b1.x, b1.y), 0, 0),
				r.vertex(a1.x, a1.y, eval(a1.x, a1.y), 0, 0),
			)
		}
	}
}

func (r *Renderer) FillRoundedRing(rect render.Rect, rx, ry, width float32, col render.Color) {
	if rect.Empty() || width <= 0 {
		return
	}
	rx, ry = clampRadius(rect, rx, ry)
	outer := roundedPoints(rect, rx, ry, 10)
	innerRect := render.Rect{L: rect.L + width, T: rect.T + width, R: rect.R - width, B: rect.B - width}
	if innerRect.Empty() {
		r.FillRoundedRect(rect, rx, ry, col)
		return
	}
	inner := roundedPoints(innerRect, maxF32(rx-width, 0), maxF32(ry-width, 0), 10)
	n := len(outer)
	for i := 0; i < n; i++ {
		u0 := float32(i) / float32(n)
		u1 := float32(i+1) / float32(n)
		o0 := samplePoly(outer, u0)
		o1 := samplePoly(outer, u1)
		i0 := samplePoly(inner, u0)
		i1 := samplePoly(inner, u1)
		r.addColoredQuad(
			r.vertex(o0.x, o0.y, col, 0, 0),
			r.vertex(o1.x, o1.y, col, 0, 0),
			r.vertex(i1.x, i1.y, col, 0, 0),
			r.vertex(i0.x, i0.y, col, 0, 0),
		)
	}
}

// radialT 近似计算 D2D 椭圆径向渐变参数 t（中心 cx,cy、渐变原点 ox,oy、半径 rx,ry）。
func radialT(x, y, ox, oy, rx, ry float32) float32 {
	if rx <= 0 || ry <= 0 {
		return 1
	}
	dx := (x - ox) / rx
	dy := (y - oy) / ry
	return float32(math.Hypot(float64(dx), float64(dy)))
}

func (r *Renderer) FillRadialGradient(rect render.Rect, cx, cy, ox, oy, rx, ry float32, stops ...render.Stop) {
	if rect.Empty() || len(stops) == 0 || rx <= 0 || ry <= 0 {
		return
	}
	r.radialCreates++
	const grid = 12
	for j := 0; j < grid; j++ {
		ty0 := float32(j) / grid
		ty1 := float32(j+1) / grid
		y0 := rect.T + rect.H()*ty0
		y1 := rect.T + rect.H()*ty1
		for i := 0; i < grid; i++ {
			tx0 := float32(i) / grid
			tx1 := float32(i+1) / grid
			x0 := rect.L + rect.W()*tx0
			x1 := rect.L + rect.W()*tx1
			c00 := evalStops(stops, radialT(x0, y0, ox, oy, rx, ry))
			c10 := evalStops(stops, radialT(x1, y0, ox, oy, rx, ry))
			c11 := evalStops(stops, radialT(x1, y1, ox, oy, rx, ry))
			c01 := evalStops(stops, radialT(x0, y1, ox, oy, rx, ry))
			r.addColoredQuad(
				r.vertex(x0, y0, c00, 0, 0),
				r.vertex(x1, y0, c10, 0, 0),
				r.vertex(x1, y1, c11, 0, 0),
				r.vertex(x0, y1, c01, 0, 0),
			)
		}
	}
}

func (r *Renderer) FillEllipseRadialGradient(cx, cy, rx, ry, ox, oy, gradR float32, stops ...render.Stop) {
	if rx <= 0 || ry <= 0 || len(stops) == 0 || gradR <= 0 {
		return
	}
	r.radialCreates++
	eval := func(x, y float32) render.Color {
		t := float32(math.Hypot(float64(x-ox), float64(y-oy))) / gradR
		return evalStops(stops, t)
	}
	const n = 48
	const rings = 4
	center := pt{cx, cy}
	vc := r.vertex(center.x, center.y, eval(center.x, center.y), 0, 0)
	boundary := ellipsePoints(cx, cy, rx, ry, n)
	ringPt := func(scale float32, p pt) pt {
		return pt{cx + (p.x-cx)*scale, cy + (p.y-cy)*scale}
	}
	// 中心扇区
	for i := 0; i < n; i++ {
		a := ringPt(1.0/rings, boundary[i])
		b := ringPt(1.0/rings, boundary[(i+1)%n])
		r.addColoredTri(vc, r.vertex(a.x, a.y, eval(a.x, a.y), 0, 0), r.vertex(b.x, b.y, eval(b.x, b.y), 0, 0))
	}
	// 外环
	for ring := 1; ring < rings; ring++ {
		s0 := float32(ring) / rings
		s1 := float32(ring+1) / rings
		for i := 0; i < n; i++ {
			a := boundary[i]
			b := boundary[(i+1)%n]
			a0, b0 := ringPt(s0, a), ringPt(s0, b)
			a1, b1 := ringPt(s1, a), ringPt(s1, b)
			r.addColoredQuad(
				r.vertex(a0.x, a0.y, eval(a0.x, a0.y), 0, 0),
				r.vertex(b0.x, b0.y, eval(b0.x, b0.y), 0, 0),
				r.vertex(b1.x, b1.y, eval(b1.x, b1.y), 0, 0),
				r.vertex(a1.x, a1.y, eval(a1.x, a1.y), 0, 0),
			)
		}
	}
}

// Stats 返回本后端累计的批处理 / 纹理切换 / 上传统计，供性能验收使用。
type Stats struct {
	Frames, Flushes, Verts, TexSwitches, Uploads, AtlasPages int
	UploadMs                                                 float64
}

func (r *Renderer) Stats() Stats {
	return Stats{
		Frames: r.statFrames, Flushes: r.statFlushes, Verts: r.statVerts,
		TexSwitches: r.statTexSwitches, Uploads: r.statUploads,
		AtlasPages: len(r.atlasPages), UploadMs: float64(r.statUploadNs) / 1e6,
	}
}

func (r *Renderer) CacheStats() (radial, radialCreates, radialEvicts, linear, linearCreates, linearEvicts, layouts, layoutEvicts int) {
	return r.radialCacheCnt, r.radialCreates, 0, r.linearCacheCnt, r.linearCreates, 0, r.layoutCreates, r.layoutEvicts
}

// ── 图片 ───────────────────────────────────────────────────────────────

func (r *Renderer) AddImage(name string, data []byte) error {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		img, err = png.Decode(bytes.NewReader(data))
		if err != nil {
			return err
		}
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	rgba := make([]byte, w*h*4)
	// 转成直通 alpha RGBA。
	switch src := img.(type) {
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			copy(rgba[y*w*4:(y+1)*w*4], src.Pix[y*src.Stride:y*src.Stride+w*4])
		}
	default:
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
		copy(rgba, dst.Pix)
	}
	r.mu.Lock()
	old := r.images[name]
	if old != nil && old.tex != nil {
		sdl.DestroyTexture(old.tex)
	}
	r.images[name] = &imageEntry{w: w, h: h, rgba: rgba}
	r.mu.Unlock()
	return nil
}

func (r *Renderer) putImageRGBA(name string, w, h int, rgba []byte, streaming bool) {
	if w <= 0 || h <= 0 || len(rgba) < w*h*4 {
		return
	}
	r.mu.Lock()
	e := r.images[name]
	if e == nil {
		e = &imageEntry{}
		r.images[name] = e
	}
	if e.w != w || e.h != h {
		if e.tex != nil {
			sdl.DestroyTexture(e.tex)
			e.tex = nil
		}
		e.rgba = make([]byte, w*h*4)
	}
	e.w, e.h = w, h
	copy(e.rgba, rgba[:w*h*4])
	// 动态流式图（波形、视频帧等）必须保留独立纹理，不可打包进静态图集。
	if e.atlas != nil || (streaming && e.tex == nil) {
		e.atlas = nil
	}
	e.streaming = streaming
	e.dirty = true
	r.mu.Unlock()
}

func (r *Renderer) HasImage(name string) bool {
	r.mu.Lock()
	_, ok := r.images[name]
	r.mu.Unlock()
	return ok
}

func (r *Renderer) PutImage(name string, w, h int, rgba []byte) {
	r.putImageRGBA(name, w, h, rgba, true)
}

// PutImagePremultipliedBGRA 接收调用方预乘 BGRA 像素，转成直通 RGBA 后上传。
func (r *Renderer) PutImagePremultipliedBGRA(name string, w, h int, px []byte) {
	if w <= 0 || h <= 0 || len(px) < w*h*4 {
		return
	}
	buf := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		b := uint32(px[i*4+0])
		g := uint32(px[i*4+1])
		rr := uint32(px[i*4+2])
		a := uint32(px[i*4+3])
		if a == 0 {
			continue
		}
		buf[i*4+0] = uint8(minU32(255, (rr*255+a/2)/a))
		buf[i*4+1] = uint8(minU32(255, (g*255+a/2)/a))
		buf[i*4+2] = uint8(minU32(255, (b*255+a/2)/a))
		buf[i*4+3] = uint8(a)
	}
	r.putImageRGBA(name, w, h, buf, true)
}

func minU32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

func (r *Renderer) ImageSize(name string) (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.images[name]
	if e == nil {
		return 0, 0
	}
	return e.w, e.h
}

func (r *Renderer) ensureImageTex(name string) *imageEntry {
	r.mu.Lock()
	e := r.images[name]
	if e == nil {
		r.mu.Unlock()
		return nil
	}
	if e.atlas != nil || e.tex != nil {
		if e.tex != nil && e.dirty && e.streaming && len(e.rgba) >= e.w*e.h*4 {
			tu := time.Now()
			sdl.UpdateTexture(e.tex, nil, unsafe.Pointer(&e.rgba[0]), int32(e.w*4))
			e.dirty = false
			r.statUploads++
			r.statUploadNs += time.Since(tu).Nanoseconds()
		}
		r.mu.Unlock()
		return e
	}
	w, h := e.w, e.h
	// 静态小图优先打包进统一图集，与字形/纯色几何共享纹理以合并 RenderGeometry 批次。
	if !e.streaming && w > 0 && h > 0 && w <= maxAtlasImgDim && h <= maxAtlasImgDim && len(e.rgba) >= w*h*4 {
		tu := time.Now()
		src := e.rgba
		reg := r.atlasAdd(w, h, func(dst []byte, stride int) {
			for y := 0; y < h; y++ {
				copy(dst[y*stride:y*stride+w*4], src[y*w*4:(y+1)*w*4])
			}
		})
		if reg != nil {
			e.atlas = reg
			e.dirty = false
			r.statUploads++
			r.statUploadNs += time.Since(tu).Nanoseconds()
			r.mu.Unlock()
			return e
		}
	}
	acc := sdl.TextureAccessStatic
	if e.streaming {
		acc = sdl.TextureAccessStreaming
	}
	tex := sdl.CreateTexture(r.sr, sdl.PixelFormatRGBA32, acc, int32(e.w), int32(e.h))
	if tex != nil {
		tu := time.Now()
		_ = sdl.SetTextureBlendMode(tex, sdl.BlendModeBlend)
		_ = sdl.SetTextureScaleMode(tex, sdl.ScaleModeLinear)
		if len(e.rgba) >= e.w*e.h*4 {
			sdl.UpdateTexture(tex, nil, unsafe.Pointer(&e.rgba[0]), int32(e.w*4))
		}
		e.tex = tex
		e.dirty = false
		r.statUploads++
		r.statUploadNs += time.Since(tu).Nanoseconds()
	}
	r.mu.Unlock()
	return e
}

func (r *Renderer) drawImage(name string, dst render.Rect, opacity float32) {
	if dst.Empty() {
		return
	}
	if opacity < 0 {
		opacity = 0
	}
	if opacity > 1 {
		opacity = 1
	}
	if opacity <= 0 {
		return
	}
	e := r.ensureImageTex(name)
	if e == nil {
		return
	}
	var tex *sdl.Texture
	var u0, v0, u1, v1 float32 = 0, 0, 1, 1
	if e.atlas != nil {
		tex = e.atlas.page.tex
		u0, v0, u1, v1 = e.atlas.u0, e.atlas.v0, e.atlas.u1, e.atlas.v1
	} else if e.tex != nil {
		tex = e.tex
	} else {
		return
	}
	c := render.Color{R: 1, G: 1, B: 1, A: opacity}
	a := r.vertex(dst.L, dst.T, c, u0, v0)
	b := r.vertex(dst.R, dst.T, c, u1, v0)
	cc := r.vertex(dst.R, dst.B, c, u1, v1)
	d := r.vertex(dst.L, dst.B, c, u0, v1)
	r.addQuad(tex, a, b, cc, d)
}

func (r *Renderer) DrawImage(name string, dst render.Rect) { r.drawImage(name, dst, 1) }
func (r *Renderer) DrawImageExact(name string, dst render.Rect) {
	r.drawImage(name, dst, 1)
}
func (r *Renderer) DrawImageOpacity(name string, dst render.Rect, opacity float32) {
	r.drawImage(name, dst, opacity)
}
func (r *Renderer) DrawImageOpacityExact(name string, dst render.Rect, opacity float32) {
	r.drawImage(name, dst, opacity)
}

func (r *Renderer) RemoveImage(name string) {
	r.mu.Lock()
	if e := r.images[name]; e != nil {
		if e.tex != nil {
			sdl.DestroyTexture(e.tex)
		}
		delete(r.images, name)
	}
	r.mu.Unlock()
}

func (r *Renderer) Prewarm(name string) {
	r.mu.Lock()
	if _, ok := r.images[name]; ok && !r.warmAt[name] {
		r.warmAt[name] = true
		r.warmQ = append(r.warmQ, name)
	}
	r.mu.Unlock()
}

func (r *Renderer) WarmStep(budget time.Duration) bool {
	start := time.Now()
	for {
		r.mu.Lock()
		if len(r.warmQ) == 0 {
			r.mu.Unlock()
			return false
		}
		name := r.warmQ[0]
		r.warmQ = r.warmQ[1:]
		r.warmAt[name] = false
		r.mu.Unlock()
		if r.HasImage(name) {
			r.ensureImageTex(name)
		}
		if time.Since(start) >= budget {
			r.mu.Lock()
			more := len(r.warmQ) > 0
			r.mu.Unlock()
			return more
		}
	}
}

func (r *Renderer) WarmDone() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.warmQ) == 0
}
