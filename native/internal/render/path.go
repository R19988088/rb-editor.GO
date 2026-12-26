//go:build windows

package render

import (
	"runtime"
	"unsafe"

	"rbeditor/internal/win32"
)

// d2dPath 是 Direct2D 路径几何的构造器（对应 SVG path：Move/Line/Cubic/Quad/Close）。
type d2dPath struct {
	r      *Renderer
	geo    uintptr
	sink   uintptr
	open   bool
	done   bool
	curX   float32
	curY   float32
	startX float32
	startY float32
}

type bezierSegment struct {
	x1, y1, x2, y2, x3, y3 float32
}

// targetFactory 返回当前渲染目标所属的 ID2D1Factory（AddRef 后的引用，调用方需 Release）。
// 注意：用 D2D1CreateDevice 创建的 ID2D1DeviceContext 只接受由它自己的工厂创建的
// 几何/描边样式；若把独立的 D2D1CreateFactory 工厂所建路径传给 DeviceContext 的
// FillGeometry/DrawGeometry，调用会静默失败并使后续所有绘制指令在当帧失效。
// rt == 0 时回落返回 r.factory（不 AddRef，release=false）。
func (r *Renderer) targetFactory() (fac uintptr, addRef bool) {
	if r.rt != 0 {
		var f uintptr
		// ID2D1Resource::GetFactory 返回 void，通过第 3 槽位输出 AddRef 后的工厂指针。
		win32.ComMethod(r.rt, 3, uintptr(unsafe.Pointer(&f)))
		if f != 0 {
			return f, true
		}
	}
	return r.factory, false
}

// NewPath 创建一条空路径。
func (r *Renderer) NewPath() Path {
	p := &d2dPath{r: r}
	if r.factory == 0 {
		return p
	}
	fac, addRef := r.targetFactory()
	if addRef {
		defer win32.ComRelease(&fac)
	}
	var geo uintptr
	hr := win32.ComMethod(fac, factoryCreatePathGeometry, uintptr(unsafe.Pointer(&geo)))
	if win32.ComFailed(hr) || geo == 0 {
		return p
	}
	var sink uintptr
	hr = win32.ComMethod(geo, pathOpen, uintptr(unsafe.Pointer(&sink)))
	if win32.ComFailed(hr) || sink == 0 {
		win32.ComRelease(&geo)
		return p
	}
	p.geo, p.sink = geo, sink
	return p
}

// MoveTo 开始一条新子路径（若前一条未闭合则先按开放图形结束）。
func (p *d2dPath) MoveTo(x, y float32) {
	if p.sink == 0 || p.done {
		return
	}
	if p.open {
		p.EndOpen()
	}
	win32.ComMethod(p.sink, sinkBeginFigure, packPoint(x, y), 0 /* FILLED */)
	p.open = true
	p.curX, p.curY = x, y
	p.startX, p.startY = x, y
}

// LineTo 追加直线段。
func (p *d2dPath) LineTo(x, y float32) {
	if p.sink == 0 || !p.open || p.done {
		return
	}
	win32.ComMethod(p.sink, sinkAddLine, packPoint(x, y))
	p.curX, p.curY = x, y
}

// CubicTo 追加三次贝塞尔曲线。
func (p *d2dPath) CubicTo(x1, y1, x2, y2, x3, y3 float32) {
	if p.sink == 0 || !p.open || p.done {
		return
	}
	seg := bezierSegment{x1, y1, x2, y2, x3, y3}
	win32.ComMethod(p.sink, sinkAddBezier, uintptr(unsafe.Pointer(&seg)))
	runtime.KeepAlive(&seg)
	p.curX, p.curY = x3, y3
}

// QuadTo 追加二次贝塞尔曲线（升阶为三次贝塞尔）。
func (p *d2dPath) QuadTo(cx, cy, x, y float32) {
	if p.sink == 0 || !p.open || p.done {
		return
	}
	x0, y0 := p.curX, p.curY
	c1x := x0 + 2.0/3.0*(cx-x0)
	c1y := y0 + 2.0/3.0*(cy-y0)
	c2x := x + 2.0/3.0*(cx-x)
	c2y := y + 2.0/3.0*(cy-y)
	p.CubicTo(c1x, c1y, c2x, c2y, x, y)
}

// ClosePath 以直线闭合当前子路径。
func (p *d2dPath) ClosePath() {
	if p.sink == 0 || !p.open || p.done {
		return
	}
	win32.ComMethod(p.sink, sinkEndFigure, 1 /* D2D1_FIGURE_END_CLOSED */)
	p.open = false
	p.curX, p.curY = p.startX, p.startY
}

// EndOpen 以开放图形结束当前子路径。
func (p *d2dPath) EndOpen() {
	if p.sink == 0 || !p.open || p.done {
		return
	}
	win32.ComMethod(p.sink, sinkEndFigure, 0 /* D2D1_FIGURE_END_OPEN */)
	p.open = false
}

func (p *d2dPath) finish() bool {
	if p.done {
		return p.geo != 0
	}
	p.done = true
	if p.sink == 0 {
		return false
	}
	if p.open {
		win32.ComMethod(p.sink, sinkEndFigure, 0)
		p.open = false
	}
	win32.ComMethod(p.sink, sinkClose)
	win32.ComRelease(&p.sink)
	return p.geo != 0
}

func (p *d2dPath) release() {
	win32.ComRelease(&p.geo)
	p.sink = 0
}

// Fill 用纯色填充该路径并释放几何对象。
func (p *d2dPath) Fill(c Color) {
	if p.r == nil || p.r.rt == 0 || !p.finish() {
		return
	}
	brush := p.r.solidBrush(c)
	if brush != 0 {
		win32.ComMethod(p.r.rt, rtFillGeometry, p.geo, brush, 0)
	}
	p.release()
}

// StrokeDashed 用自定义虚线数组描边该路径并释放几何对象。
// dashes 的长度按 SVG/CSS 习惯以 CSS 像素给出（D2D 自定义虚线以线宽为倍数，这里自动换算）。
func (p *d2dPath) StrokeDashed(c Color, width float32, capStyle, join uint32, dashes []float32) {
	if p.r == nil || p.r.rt == 0 || width <= 0 || !p.finish() {
		return
	}
	brush := p.r.solidBrush(c)
	if brush == 0 || len(dashes) < 2 {
		p.release()
		return
	}
	arr := make([]float32, len(dashes))
	for i, d := range dashes {
		arr[i] = d / width
	}
	props := strokeStyleProps{
		StartCap: capStyle, EndCap: capStyle, DashCap: capStyle,
		LineJoin: join, MiterLimit: 4, DashStyle: 5, // D2D1_DASH_STYLE_CUSTOM
	}
	fac, addRef := p.r.targetFactory()
	if addRef {
		defer win32.ComRelease(&fac)
	}
	var style uintptr
	hr := win32.ComMethod(fac, factoryCreateStrokeStyle,
		uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&arr[0])), uintptr(len(arr)), uintptr(unsafe.Pointer(&style)))
	runtime.KeepAlive(arr)
	if win32.ComFailed(hr) || style == 0 {
		p.release()
		return
	}
	win32.ComMethod(p.r.rt, rtDrawGeometry, p.geo, brush, f32(width), style)
	win32.ComRelease(&style)
	p.release()
}

// Stroke 描边该路径并释放几何对象。
func (p *d2dPath) Stroke(c Color, width float32, capStyle, join, dash uint32) {
	if p.r == nil || p.r.rt == 0 || width <= 0 || !p.finish() {
		return
	}
	brush := p.r.solidBrush(c)
	if brush == 0 {
		p.release()
		return
	}
	style := p.r.strokeStyle(capStyle, join, dash, width)
	win32.ComMethod(p.r.rt, rtDrawGeometry, p.geo, brush, f32(width), style)
	p.release()
}
