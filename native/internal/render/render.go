// Package render 是基于 Direct2D 1.0 + DirectWrite 的原生 2D 渲染器（纯 Go，直接调用 COM vtable）。
//
// 坐标系：全部绘制 API 使用 CSS 逻辑像素（DIP），与网页版 styles.css 的 px 数值 1:1 对应。
// 渲染目标按窗口 DPI 创建（dpi = 96 × 缩放），因此 1 DIP = 1 CSS px；物理像素 = DIP × 缩放。
package render

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"unsafe"

	"rbeditor/internal/win32"
)

var (
	d2d1DLL   = syscall.NewLazyDLL("d2d1.dll")
	dwriteDLL = syscall.NewLazyDLL("dwrite.dll")

	procD2D1CreateFactory   = d2d1DLL.NewProc("D2D1CreateFactory")
	procDWriteCreateFactory = dwriteDLL.NewProc("DWriteCreateFactory")
)

// IID_ID2D1Factory = {06152247-6f50-465a-9245-118bfd3b6007}
var iidID2D1Factory = syscall.GUID{
	Data1: 0x06152247, Data2: 0x6f50, Data3: 0x465a,
	Data4: [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07},
}

// IID_IDWriteFactory = {b859ee5a-d838-4b5b-a2e8-1adc7d93db48}
var iidDWriteFactory = syscall.GUID{
	Data1: 0xb859ee5a, Data2: 0xd838, Data3: 0x4b5b,
	Data4: [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48},
}

// IID_IDWriteFactory5 = {958DB99A-BE2A-4F09-AF7D-65189803D1D3}（v3.72：内存字体加载器 / 私有字体集合）
var iidIDWriteFactory5 = syscall.GUID{
	Data1: 0x958db99a, Data2: 0xbe2a, Data3: 0x4f09,
	Data4: [8]byte{0xaf, 0x7d, 0x65, 0x18, 0x98, 0x03, 0xd1, 0xd3},
}

// COM vtable 方法序号（从 Windows SDK 10.0.26100 的 d2d1.h / dwrite.h 逐行核对）。
const (
	// ID2D1RenderTarget（含 IUnknown 0-2 与 ID2D1Resource::GetFactory 3）
	rtCreateBitmap                 = 4
	rtCreateSolidColorBrush        = 8
	rtCreateGradientStopCollection = 9
	rtCreateLinearGradientBrush    = 10
	rtCreateRadialGradientBrush    = 11
	rtDrawLine                     = 15
	rtDrawRectangle                = 16
	rtFillRectangle                = 17
	rtDrawRoundedRectangle         = 18
	rtFillRoundedRectangle         = 19
	rtDrawEllipse                  = 20
	rtFillEllipse                  = 21
	rtDrawGeometry                 = 22
	rtFillGeometry                 = 23
	rtDrawBitmap                   = 26
	rtDrawText                     = 27
	rtDrawTextLayout               = 28
	rtSetTransform                 = 30
	rtSetAntialiasMode             = 32
	rtSetTextAntialiasMode         = 34
	rtPushAxisAlignedClip          = 45
	rtPopAxisAlignedClip           = 46
	rtClear                        = 47
	rtBeginDraw                    = 48
	rtEndDraw                      = 49
	rtSetDpi                       = 51
	// ID2D1HwndRenderTarget
	hwndRtResize = 58

	// ID2D1SolidColorBrush（继承 ID2D1Brush）
	brushSetOpacity = 4
	brushSetColor   = 8

	// ID2D1Factory
	factoryCreatePathGeometry     = 10
	factoryCreateStrokeStyle      = 11
	factoryCreateHwndRenderTarget = 14

	// ID2D1PathGeometry（ID2D1Geometry 共 17 个方法）
	pathOpen = 17

	// ID2D1SimplifiedGeometrySink
	sinkSetFillMode = 3
	sinkBeginFigure = 5
	sinkAddLines    = 6
	sinkAddBeziers  = 7
	sinkEndFigure   = 8
	sinkClose       = 9
	// ID2D1GeometrySink
	sinkAddLine   = 10
	sinkAddBezier = 11

	// IDWriteFactory
	dwCreateTextFormat                = 15
	dwCreateTypography                = 16
	dwCreateTextLayout                = 18
	dwRegisterFontFileLoader          = 13
	dwUnregisterFontFileLoader        = 14
	dwCreateFontCollectionFromFontSet = 37 // IDWriteFactory3
	dwCreateFontSetBuilder5           = 43 // IDWriteFactory5（返回 IDWriteFontSetBuilder1）
	dwCreateInMemoryFontFileLoader    = 44

	// IDWriteInMemoryFontFileLoader（继承 IDWriteFontFileLoader）
	imLoaderCreateFileRef = 4

	// IDWriteFontSetBuilder / IDWriteFontSetBuilder1
	fsbCreateFontSet = 6
	fsb1AddFontFile  = 7

	// IDWriteTextFormat
	tfSetTextAlignment      = 3
	tfSetParagraphAlignment = 4
	tfSetWordWrapping       = 5
	tfSetLineSpacing        = 10

	// IDWriteTextLayout
	tlSetFontCollection = 30
	tlSetFontFamilyName = 31
	tlSetTypography     = 40
	tlGetMetrics        = 60

	// IDWriteTypography
	typoAddFontFeature = 3

	dxgiFormatBGRA8UNorm  = 87
	d2dAlphaPremultiplied = 1
	d2dAlphaIgnore        = 3

	d2dErrRecreateTarget = 0x8899000C
)

var (
	errNoFactory = errors.New("Direct2D 工厂尚未初始化")
)

// Rect 是 CSS 逻辑像素矩形，内存布局与 D2D1_RECT_F 相同。
type Rect struct {
	L, T, R, B float32
}

func (r Rect) W() float32  { return r.R - r.L }
func (r Rect) H() float32  { return r.B - r.T }
func (r Rect) Empty() bool { return r.R <= r.L || r.B <= r.T }

// Point 是 CSS 逻辑像素坐标点。
type Point struct {
	X, Y float32
}

// Color 是直通（非预乘）RGBA 颜色，分量范围 0..1，与 CSS 颜色一致。
type Color struct {
	R, G, B, A float32
}

// Hex 由 0xRRGGBB 生成不透明颜色。
func Hex(v uint32) Color {
	return Color{
		R: float32((v>>16)&0xFF) / 255,
		G: float32((v>>8)&0xFF) / 255,
		B: float32(v&0xFF) / 255,
		A: 1,
	}
}

// RGBA 由 0..255 整数分量生成颜色。
func RGBA(r, g, b, a uint8) Color {
	return Color{float32(r) / 255, float32(g) / 255, float32(b) / 255, float32(a) / 255}
}

// WithAlpha 返回替换透明度后的颜色。
func (c Color) WithAlpha(a float32) Color {
	c.A = a
	return c
}

// Stop 是渐变停靠点。
type Stop struct {
	Pos   float32
	Color Color
}

type d2dGradientStop struct {
	Pos        float32
	R, G, B, A float32
}

type rtProps struct {
	Type       uint32
	Format     uint32
	AlphaMode  uint32
	DpiX, DpiY float32
	Usage      uint32
	MinLevel   uint32
}

type hwndRTProps struct {
	Hwnd           uintptr
	PixelW, PixelH uint32
	PresentOptions uint32
}

type bitmapProps struct {
	Format     uint32
	AlphaMode  uint32
	DpiX, DpiY float32
}

type linearGradProps struct {
	StartX, StartY, EndX, EndY float32
}

type radialGradProps struct {
	CenterX, CenterY, OffsetX, OffsetY, RadiusX, RadiusY float32
}

type strokeStyleProps struct {
	StartCap, EndCap, DashCap, LineJoin uint32
	MiterLimit                          float32
	DashStyle                           uint32
	DashOffset                          float32
}

// 线帽 / 连接 / 虚线样式常量
const (
	CapFlat   = 0
	CapSquare = 1
	CapRound  = 2

	JoinMiter = 0
	JoinBevel = 1
	JoinRound = 2

	DashSolid = 0
	DashDash  = 1
	DashDot   = 2
)

type strokeKey struct {
	cap   uint32
	join  uint32
	dash  uint32
	width float32
}

type customStrokeKey struct {
	on, off float32
}

// 渐变画刷缓存 key：编辑器每帧有几十个位置/色标固定的渐变（工具栏、卡片、按钮），
// 缓存后只需 1 次绘制调用，避免每帧反复 CreateGradientStopCollection + Create*GradientBrush。
type gradStopsKey struct {
	n  int
	st [8]Stop
}

type linearBrushKey struct {
	x1, y1, x2, y2 float32
	stops          gradStopsKey
}

type radialBrushKey struct {
	ox, oy float32 // 已按半径归一化的渐变原点偏移（相对圆心）
	stops  gradStopsKey
}

// quantUnit 把颜色/色标量化到 8 位精度，消除动画浮点噪声造成的缓存失配
// （同一渐变在不同 alpha/entry 插值下仍能命中同一画刷）。
func quantUnit(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return float32(int(v*255+0.5)) / 255
}

func makeGradStopsKey(stops []Stop) (gradStopsKey, bool) {
	if len(stops) == 0 || len(stops) > 8 {
		return gradStopsKey{}, false
	}
	k := gradStopsKey{n: len(stops)}
	for i, s := range stops {
		st := Stop{Pos: s.Pos, Color: Color{R: quantUnit(s.Color.R), G: quantUnit(s.Color.G), B: quantUnit(s.Color.B), A: quantUnit(s.Color.A)}}
		if i > 0 && st.Pos < k.st[i-1].Pos {
			st.Pos = k.st[i-1].Pos
		}
		k.st[i] = st
	}
	return k, true
}

// radialBrushCacheLimit 是径向渐变画刷缓存上限；超过后按 FIFO 少量淘汰，避免整表清空造成卡顿。
const radialBrushCacheLimit = 1536

// linearBrushCacheLimit 是线性渐变画刷缓存上限。
const linearBrushCacheLimit = 1024

// Renderer 持有 Direct2D / DirectWrite 工厂、窗口渲染目标与各类缓存资源。
type Renderer struct {
	hwnd    uintptr
	factory uintptr
	dwrite  uintptr
	rt      uintptr

	// v2.1：D3D11 + DXGI swapchain + D2D1.1 DeviceContext（支持加法混合）。
	d3dDev       uintptr
	swap         uintptr
	d2dDev       uintptr
	targetBmp    uintptr
	targetW      int
	targetH      int
	deviceTarget bool
	disableDev   bool // D3D 初始化失败后本渲染器永久回落旧 Hwnd 目标

	dpi           float32 // 当前窗口 DPI（96 × 缩放）
	width, height float32 // 客户区 CSS 逻辑像素
	pixelW        int
	pixelH        int

	solid   map[Color]uintptr
	strokes map[strokeKey]uintptr

	customStrokes map[customStrokeKey]uintptr
	linearBrushes map[linearBrushKey]uintptr
	radialBrushes map[radialBrushKey]uintptr
	linearOrder   []linearBrushKey
	linearHead    int
	radialOrder   []radialBrushKey
	radialHead    int
	// 调试/基准统计。
	radialCreates int
	radialEvicts  int
	linearCreates int
	linearEvicts  int
	layoutEvicts  int

	formats     map[textFormatKey]uintptr
	layouts     map[textLayoutKey]uintptr
	layoutOrder []textLayoutKey
	bitmaps     map[string]uintptr
	images      map[string]*imageData
	// 资产位图 GPU 预热队列（WarmStep 逐帧把懒创建的资产位图提前上传，避免演奏中首次出现时 Present 卡顿）。
	warmList []string
	warmIdx  int
	warmInit bool

	// v3.72：DirectWrite5 私有字体（内嵌 TTF）集合；dwrite5 表示工厂支持 Factory5 接口。
	dwrite5         bool
	fontLoader      uintptr
	fontFiles       []uintptr
	fontCollections map[string]uintptr

	active bool
}

// New 创建渲染器（工厂在此时初始化；窗口渲染目标在第一次 Begin 时创建）。
func New(hwnd uintptr) (*Renderer, error) {
	if err := procD2D1CreateFactory.Find(); err != nil {
		return nil, fmt.Errorf("无法加载 d2d1.dll: %w", err)
	}
	if err := procDWriteCreateFactory.Find(); err != nil {
		return nil, fmt.Errorf("无法加载 dwrite.dll: %w", err)
	}
	r := &Renderer{
		hwnd:          hwnd,
		dpi:           float32(win32.WindowDPI(hwnd)),
		solid:         make(map[Color]uintptr),
		strokes:       make(map[strokeKey]uintptr),
		customStrokes: make(map[customStrokeKey]uintptr),
		linearBrushes: make(map[linearBrushKey]uintptr),
		radialBrushes: make(map[radialBrushKey]uintptr),
		formats:       make(map[textFormatKey]uintptr),
		layouts:       make(map[textLayoutKey]uintptr),
		bitmaps:       make(map[string]uintptr),
		images:        make(map[string]*imageData),
	}
	var f uintptr
	iid := iidID2D1Factory
	hr, _, _ := procD2D1CreateFactory.Call(
		0, // D2D1_FACTORY_TYPE_SINGLE_THREADED
		uintptr(unsafe.Pointer(&iid)),
		0, // 默认选项
		uintptr(unsafe.Pointer(&f)),
	)
	if win32.ComFailed(hr) || f == 0 {
		return nil, fmt.Errorf("D2D1CreateFactory 失败: 0x%08X", uint32(hr))
	}
	r.factory = f

	var dw uintptr
	iid = iidIDWriteFactory5
	hr, _, _ = procDWriteCreateFactory.Call(
		0, // DWRITE_FACTORY_TYPE_SHARED
		uintptr(unsafe.Pointer(&iid)),
		uintptr(unsafe.Pointer(&dw)),
	)
	if win32.ComFailed(hr) || dw == 0 {
		// 旧系统没有 IDWriteFactory5 时回落基础工厂（界面退回系统字体，不影响其他功能）。
		iid = iidDWriteFactory
		hr, _, _ = procDWriteCreateFactory.Call(
			0, // DWRITE_FACTORY_TYPE_SHARED
			uintptr(unsafe.Pointer(&iid)),
			uintptr(unsafe.Pointer(&dw)),
		)
		if win32.ComFailed(hr) || dw == 0 {
			win32.ComRelease(&r.factory)
			return nil, fmt.Errorf("DWriteCreateFactory 失败: 0x%08X", uint32(hr))
		}
		r.dwrite = dw
		return r, nil
	}
	r.dwrite = dw
	r.dwrite5 = true
	r.loadEmbeddedFonts()
	return r, nil
}

// Close 释放全部渲染资源。
func (r *Renderer) Close() {
	r.releaseTarget()
	for _, l := range r.layouts {
		win32.ComRelease(&l)
	}
	r.layouts = nil
	r.layoutOrder = nil
	for _, f := range r.formats {
		win32.ComRelease(&f)
	}
	r.formats = nil
	r.releaseFonts()
	win32.ComRelease(&r.dwrite)
	win32.ComRelease(&r.factory)
}

func (r *Renderer) releaseTarget() {
	for _, b := range r.solid {
		win32.ComRelease(&b)
	}
	r.solid = make(map[Color]uintptr)
	for _, b := range r.bitmaps {
		win32.ComRelease(&b)
	}
	r.bitmaps = make(map[string]uintptr)
	for k, s := range r.strokes {
		win32.ComRelease(&s)
		delete(r.strokes, k)
	}
	for k, s := range r.customStrokes {
		win32.ComRelease(&s)
		delete(r.customStrokes, k)
	}
	r.releaseGradientBrushes()
	if r.rt != 0 && r.targetBmp != 0 {
		win32.ComMethod(r.rt, dcSetTarget, 0)
	}
	win32.ComRelease(&r.targetBmp)
	win32.ComRelease(&r.rt)
	win32.ComRelease(&r.d2dDev)
	win32.ComRelease(&r.swap)
	win32.ComRelease(&r.d3dDev)
	r.deviceTarget = false
	r.targetW, r.targetH = 0, 0
}

// SetDPI 在窗口 DPI 变化时调用：丢弃旧渲染目标（连同设备相关资源），下一帧按新 DPI 重建。
func (r *Renderer) SetDPI(dpi float32) {
	if dpi <= 0 {
		return
	}
	r.dpi = dpi
	r.releaseTarget()
}

// DPI 返回当前 DPI。
func (r *Renderer) DPI() float32 { return r.dpi }

// Scale 返回 DPI ÷ 96。
func (r *Renderer) Scale() float32 { return r.dpi / 96 }

// Size 返回客户区 CSS 逻辑像素尺寸。
func (r *Renderer) Size() (float32, float32) { return r.width, r.height }

// PixelSize 返回客户区物理像素尺寸。
func (r *Renderer) PixelSize() (int, int) { return r.pixelW, r.pixelH }

// Resize 在窗口客户区尺寸变化时调用（物理像素）；只做带缓冲区的重设尺寸，不重建交换链。
func (r *Renderer) Resize(pixelW, pixelH int) {
	if pixelW < 0 {
		pixelW = 0
	}
	if pixelH < 0 {
		pixelH = 0
	}
	scale := r.dpi / 96
	r.pixelW, r.pixelH = pixelW, pixelH
	r.width = float32(pixelW) / scale
	r.height = float32(pixelH) / scale
	if r.rt != 0 && pixelW > 0 && pixelH > 0 {
		if r.deviceTarget {
			r.resizeDeviceTarget(pixelW, pixelH)
			return
		}
		size := [2]uint32{uint32(pixelW), uint32(pixelH)}
		hr := win32.ComMethod(r.rt, hwndRtResize, uintptr(unsafe.Pointer(&size)))
		if win32.ComFailed(hr) {
			r.releaseTarget()
		}
	}
}

func (r *Renderer) ensureTarget() error {
	if r.rt != 0 {
		return nil
	}
	if r.factory == 0 {
		return errNoFactory
	}
	rc := win32.ClientRect(r.hwnd)
	pw, ph := rc.Width(), rc.Height()
	if pw <= 0 || ph <= 0 {
		return errors.New("客户区为空")
	}
	scale := r.dpi / 96
	if scale <= 0 {
		scale = 1
	}
	r.pixelW, r.pixelH = pw, ph
	r.width = float32(pw) / scale
	r.height = float32(ph) / scale

	if !r.disableDev {
		if err := r.createDeviceTarget(pw, ph); err == nil {
			return nil
		}
		// D3D11 / DXGI 不可用：回落经典 ID2D1HwndRenderTarget（无加法混合）。
		r.disableDev = true
	}

	props := rtProps{
		Type:      0, // DEFAULT
		Format:    dxgiFormatBGRA8UNorm,
		AlphaMode: d2dAlphaIgnore,
		DpiX:      r.dpi,
		DpiY:      r.dpi,
	}
	hp := hwndRTProps{Hwnd: r.hwnd, PixelW: uint32(pw), PixelH: uint32(ph)}
	var rt uintptr
	hr := win32.ComMethod(r.factory, factoryCreateHwndRenderTarget,
		uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&hp)), uintptr(unsafe.Pointer(&rt)))
	if win32.ComFailed(hr) || rt == 0 {
		return fmt.Errorf("CreateHwndRenderTarget 失败: 0x%08X", uint32(hr))
	}
	r.rt = rt
	// 灰度抗锯齿（2）：对齐 Chromium 在 Windows 上的文字渲染，避免 ClearType 彩色亚像素镶边。
	win32.ComMethod(rt, rtSetTextAntialiasMode, 2)
	return nil
}

// Begin 开始一帧：确保渲染目标存在，BeginDraw 并用 canvas 清屏。
func (r *Renderer) Begin(canvas Color) bool {
	if err := r.ensureTarget(); err != nil {
		return false
	}
	win32.ComMethod(r.rt, rtBeginDraw)
	r.active = true
	b := r.solidBrush(canvas)
	win32.ComMethod(r.rt, rtClear, uintptr(unsafe.Pointer(&canvas)))
	_ = b
	return true
}

// End 结束一帧并提交（Present）。若设备丢失会自动重建目标并在下一帧重绘。
func (r *Renderer) End() {
	if r.rt == 0 {
		r.active = false
		return
	}
	r.active = false
	var tag1, tag2 uint32
	hr := win32.ComMethod(r.rt, rtEndDraw, uintptr(unsafe.Pointer(&tag1)), uintptr(unsafe.Pointer(&tag2)))
	if uint32(hr) == d2dErrRecreateTarget {
		r.releaseTarget()
		if r.hwnd != 0 {
			win32.Invalidate(r.hwnd)
		}
		return
	}
	if r.deviceTarget && r.swap != 0 {
		phr := swapPresentHr(r.swap)
		if isDeviceLostHr(phr) || win32.ComFailed(phr) {
			if isDeviceLostHr(phr) {
				r.releaseTarget()
				if r.hwnd != 0 {
					win32.Invalidate(r.hwnd)
				}
			}
		}
	}
}

func f32(v float32) uintptr { return uintptr(math.Float32bits(v)) }

func packPoint(x, y float32) uintptr {
	return uintptr(uint64(math.Float32bits(x)) | uint64(math.Float32bits(y))<<32)
}

// ── 画刷 ──────────────────────────────────────────────────────────────

func (r *Renderer) solidBrush(c Color) uintptr {
	if b, ok := r.solid[c]; ok {
		return b
	}
	var b uintptr
	// CreateSolidColorBrush(color, brushProperties(可选，nil=不透明度 1、单位变换), **brush)
	hr := win32.ComMethod(r.rt, rtCreateSolidColorBrush,
		uintptr(unsafe.Pointer(&c)), 0, uintptr(unsafe.Pointer(&b)))
	if win32.ComFailed(hr) {
		return 0
	}
	r.solid[c] = b
	return b
}

func (r *Renderer) strokeStyle(cap, join, dash uint32, width float32) uintptr {
	key := strokeKey{cap: cap, join: join, dash: dash, width: width}
	if s, ok := r.strokes[key]; ok {
		return s
	}
	props := strokeStyleProps{
		StartCap: cap, EndCap: cap, DashCap: cap,
		LineJoin: join, MiterLimit: 4,
		DashStyle: dash,
	}
	fac, addRef := r.targetFactory()
	if addRef {
		defer win32.ComRelease(&fac)
	}
	var style uintptr
	hr := win32.ComMethod(fac, factoryCreateStrokeStyle,
		uintptr(unsafe.Pointer(&props)), 0, 0, uintptr(unsafe.Pointer(&style)))
	if win32.ComFailed(hr) {
		return 0
	}
	r.strokes[key] = style
	return style
}

// customDashStroke 返回自定义虚线 pattern 的描边样式；dashes 以线宽为倍数。
// 这里固定方头/圆连接，并缓存样式对象避免每帧 CreateStrokeStyle。
func (r *Renderer) customDashStroke(on, off float32) uintptr {
	key := customStrokeKey{on: on, off: off}
	if s, ok := r.customStrokes[key]; ok {
		return s
	}
	fac, addRef := r.targetFactory()
	if addRef {
		defer win32.ComRelease(&fac)
	}
	props := strokeStyleProps{
		StartCap: CapFlat, EndCap: CapFlat, DashCap: CapFlat,
		LineJoin: JoinRound, MiterLimit: 4, DashStyle: 5, // D2D1_DASH_STYLE_CUSTOM
	}
	arr := [2]float32{on, off}
	var style uintptr
	hr := win32.ComMethod(fac, factoryCreateStrokeStyle,
		uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&arr[0])), 2, uintptr(unsafe.Pointer(&style)))
	runtime.KeepAlive(&arr)
	if win32.ComFailed(hr) {
		return 0
	}
	r.customStrokes[key] = style
	return style
}

// DrawDashedVLinePhysical 以 1 物理像素宽绘制竖向虚线；xCenterPx / y0Px / y1Px / onPx / offPx
// 均为物理像素，scale = DPI/96。用一条带自定义虚线样式的 D2D 线替代逐行数百次 FillRect。
func (r *Renderer) DrawDashedVLinePhysical(xCenterPx, y0Px, y1Px float32, col Color, scale, onPx, offPx float32) {
	if r.rt == 0 || y1Px <= y0Px || scale <= 0 || onPx <= 0 || offPx <= 0 {
		return
	}
	b := r.solidBrush(col)
	if b == 0 {
		return
	}
	style := r.customDashStroke(onPx, offPx)
	if style == 0 {
		return
	}
	x := xCenterPx / scale
	y0 := y0Px / scale
	y1 := y1Px / scale
	width := float32(1) / scale
	win32.ComMethod(r.rt, rtDrawLine, packPoint(x, y0), packPoint(x, y1), b, f32(width), style)
}

// ── 基本图元 ──────────────────────────────────────────────────────────

// FillRect 填充矩形。
func (r *Renderer) FillRect(rect Rect, c Color) {
	if r.rt == 0 || rect.Empty() {
		return
	}
	b := r.solidBrush(c)
	if b == 0 {
		return
	}
	d := [4]float32{rect.L, rect.T, rect.R, rect.B}
	win32.ComMethod(r.rt, rtFillRectangle, uintptr(unsafe.Pointer(&d)), b)
}

// FillRoundedRect 填充圆角矩形（半径超过半宽/半高时自动夹取，等价于 CSS 溢出夹取）。
func (r *Renderer) FillRoundedRect(rect Rect, rx, ry float32, c Color) {
	if r.rt == 0 || rect.Empty() {
		return
	}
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
	b := r.solidBrush(c)
	if b == 0 {
		return
	}
	rr := roundedRect{rect: [4]float32{rect.L, rect.T, rect.R, rect.B}, rx: rx, ry: ry}
	win32.ComMethod(r.rt, rtFillRoundedRectangle, uintptr(unsafe.Pointer(&rr)), b)
}

type roundedRect struct {
	rect   [4]float32
	rx, ry float32
}

type ellipse struct {
	cx, cy float32
	rx, ry float32
}

// StrokeRoundedRect 描边圆角矩形。
func (r *Renderer) StrokeRoundedRect(rect Rect, rx, ry float32, c Color, width float32) {
	if r.rt == 0 || rect.Empty() || width <= 0 {
		return
	}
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
	b := r.solidBrush(c)
	if b == 0 {
		return
	}
	rr := roundedRect{rect: [4]float32{rect.L, rect.T, rect.R, rect.B}, rx: rx, ry: ry}
	win32.ComMethod(r.rt, rtDrawRoundedRectangle, uintptr(unsafe.Pointer(&rr)), b, f32(width), 0)
}

// FillEllipse 填充椭圆。
func (r *Renderer) FillEllipse(cx, cy, rx, ry float32, c Color) {
	if r.rt == 0 || rx <= 0 || ry <= 0 {
		return
	}
	b := r.solidBrush(c)
	if b == 0 {
		return
	}
	e := ellipse{cx: cx, cy: cy, rx: rx, ry: ry}
	win32.ComMethod(r.rt, rtFillEllipse, uintptr(unsafe.Pointer(&e)), b)
}

// StrokeEllipse 描边椭圆。
func (r *Renderer) StrokeEllipse(cx, cy, rx, ry float32, c Color, width float32, dash uint32) {
	if r.rt == 0 || rx <= 0 || ry <= 0 || width <= 0 {
		return
	}
	b := r.solidBrush(c)
	if b == 0 {
		return
	}
	style := r.strokeStyle(CapRound, JoinRound, dash, width)
	e := ellipse{cx: cx, cy: cy, rx: rx, ry: ry}
	win32.ComMethod(r.rt, rtDrawEllipse, uintptr(unsafe.Pointer(&e)), b, f32(width), style)
}

// DrawLine 画线段。cap/join 取 Cap*/Join* 常量，dash 取 Dash* 常量。
func (r *Renderer) DrawLine(x1, y1, x2, y2 float32, c Color, width float32, capStyle, dash uint32) {
	r.DrawLineEx(x1, y1, x2, y2, c, width, capStyle, JoinRound, dash)
}

// DrawLineEx 同 DrawLine，可指定连接样式。
func (r *Renderer) DrawLineEx(x1, y1, x2, y2 float32, c Color, width float32, capStyle, join, dash uint32) {
	if r.rt == 0 || width <= 0 {
		return
	}
	b := r.solidBrush(c)
	if b == 0 {
		return
	}
	style := r.strokeStyle(capStyle, join, dash, width)
	win32.ComMethod(r.rt, rtDrawLine, packPoint(x1, y1), packPoint(x2, y2), b, f32(width), style)
}

func (r *Renderer) releaseGradientBrushes() {
	for k, b := range r.linearBrushes {
		win32.ComRelease(&b)
		delete(r.linearBrushes, k)
	}
	for k, b := range r.radialBrushes {
		win32.ComRelease(&b)
		delete(r.radialBrushes, k)
	}
	r.linearOrder = nil
	r.linearHead = 0
	r.radialOrder = nil
	r.radialHead = 0
}

func (r *Renderer) evictLinearBrushes() {
	r.linearEvicts++
	for n := 0; n < 256 && r.linearHead < len(r.linearOrder); n++ {
		k := r.linearOrder[r.linearHead]
		r.linearHead++
		if b, ok := r.linearBrushes[k]; ok {
			win32.ComRelease(&b)
			delete(r.linearBrushes, k)
		}
	}
	if r.linearHead > 2048 && r.linearHead*2 > len(r.linearOrder) {
		r.linearOrder = append([]linearBrushKey(nil), r.linearOrder[r.linearHead:]...)
		r.linearHead = 0
	}
}

func (r *Renderer) evictRadialBrushes() {
	r.radialEvicts++
	for n := 0; n < 256 && r.radialHead < len(r.radialOrder); n++ {
		k := r.radialOrder[r.radialHead]
		r.radialHead++
		if b, ok := r.radialBrushes[k]; ok {
			win32.ComRelease(&b)
			delete(r.radialBrushes, k)
		}
	}
	if r.radialHead > 2048 && r.radialHead*2 > len(r.radialOrder) {
		r.radialOrder = append([]radialBrushKey(nil), r.radialOrder[r.radialHead:]...)
		r.radialHead = 0
	}
}

func (r *Renderer) linearBrush(x1, y1, x2, y2 float32, stops []Stop) uintptr {
	stopsKey, ok := makeGradStopsKey(stops)
	if !ok {
		return 0
	}
	key := linearBrushKey{x1: x1, y1: y1, x2: x2, y2: y2, stops: stopsKey}
	if b, ok := r.linearBrushes[key]; ok {
		return b
	}
	if len(r.linearBrushes) >= linearBrushCacheLimit {
		r.evictLinearBrushes()
	}
	coll := r.createStops(stopsKey.st[:stopsKey.n])
	if coll == 0 {
		return 0
	}
	props := linearGradProps{StartX: x1, StartY: y1, EndX: x2, EndY: y2}
	var brush uintptr
	hr := win32.ComMethod(r.rt, rtCreateLinearGradientBrush,
		uintptr(unsafe.Pointer(&props)), 0, coll, uintptr(unsafe.Pointer(&brush)))
	win32.ComRelease(&coll)
	if win32.ComFailed(hr) || brush == 0 {
		return 0
	}
	if r.linearBrushes == nil {
		r.linearBrushes = make(map[linearBrushKey]uintptr)
	}
	r.linearBrushes[key] = brush
	r.linearOrder = append(r.linearOrder, key)
	r.linearCreates++
	return brush
}

// CacheStats 返回各渲染缓存的当前数量与新建/淘汰计数（基准与诊断用）。
func (r *Renderer) CacheStats() (radial, radialCreates, radialEvicts, linear, linearCreates, linearEvicts, layouts, layoutEvicts int) {
	return len(r.radialBrushes), r.radialCreates, r.radialEvicts,
		len(r.linearBrushes), r.linearCreates, r.linearEvicts,
		len(r.layouts), r.layoutEvicts
}

// radialBrush 返回径向渐变画刷。缓存按单位圆（圆心 0,0、半径 1）的色标建立，
// 实际圆心/半径通过 ID2D1Brush::SetTransform 设置（位置不进缓存 key），
// 这样飞行动画里每帧移动、缩放的光晕可跨帧复用同一画刷，不再每帧新建 COM 对象。
func (r *Renderer) radialBrush(cx, cy, ox, oy, rx, ry float32, stops []Stop) uintptr {
	stopsKey, ok := makeGradStopsKey(stops)
	if !ok || rx <= 0 || ry <= 0 {
		return 0
	}
	dx := float32(math.Round(float64((ox-cx)/rx)*4096)) / 4096
	dy := float32(math.Round(float64((oy-cy)/ry)*4096)) / 4096
	key := radialBrushKey{ox: dx, oy: dy, stops: stopsKey}
	b, ok := r.radialBrushes[key]
	if !ok {
		if len(r.radialBrushes) >= radialBrushCacheLimit {
			r.evictRadialBrushes()
		}
		coll := r.createStops(stopsKey.st[:stopsKey.n])
		if coll == 0 {
			return 0
		}
		props := radialGradProps{CenterX: 0, CenterY: 0, OffsetX: dx, OffsetY: dy, RadiusX: 1, RadiusY: 1}
		hr := win32.ComMethod(r.rt, rtCreateRadialGradientBrush,
			uintptr(unsafe.Pointer(&props)), 0, coll, uintptr(unsafe.Pointer(&b)))
		win32.ComRelease(&coll)
		if win32.ComFailed(hr) || b == 0 {
			return 0
		}
		if r.radialBrushes == nil {
			r.radialBrushes = make(map[radialBrushKey]uintptr)
		}
		r.radialBrushes[key] = b
		r.radialOrder = append(r.radialOrder, key)
		r.radialCreates++
	}
	// ID2D1Brush::SetTransform 是 vtable index 6（IUnknown 0-2 / ID2D1Resource 3 / SetOpacity 4 / GetOpacity 5 / SetTransform 6）。
	m := [6]float32{rx, 0, 0, ry, cx, cy}
	win32.ComMethod(b, 6, uintptr(unsafe.Pointer(&m)))
	return b
}

// gradientDirect 报告该渐变是否绕过固定 8 色标缓存直连绘制（见 FillLinearGradient）。
func gradientDirect(stops []Stop) bool { return len(stops) > 8 }

// FillLinearGradient 用线性渐变填充矩形。
func (r *Renderer) FillLinearGradient(rect Rect, x1, y1, x2, y2 float32, stops ...Stop) {
	if r.rt == 0 || rect.Empty() || len(stops) == 0 {
		return
	}
	// 超过 8 个色标的渐变（如经典判定线 59 段 shader 采样）不进固定 8 槽缓存：
	// 这类渐变每帧颜色随拍脉冲变化，缓存无命中收益，直接建一次性画刷绘制后释放。
	if gradientDirect(stops) {
		coll := r.createStops(stops)
		if coll == 0 {
			return
		}
		props := linearGradProps{StartX: x1, StartY: y1, EndX: x2, EndY: y2}
		var brush uintptr
		hr := win32.ComMethod(r.rt, rtCreateLinearGradientBrush,
			uintptr(unsafe.Pointer(&props)), 0, coll, uintptr(unsafe.Pointer(&brush)))
		win32.ComRelease(&coll)
		if win32.ComFailed(hr) || brush == 0 {
			return
		}
		d := [4]float32{rect.L, rect.T, rect.R, rect.B}
		win32.ComMethod(r.rt, rtFillRectangle, uintptr(unsafe.Pointer(&d)), brush)
		win32.ComRelease(&brush)
		return
	}
	brush := r.linearBrush(x1, y1, x2, y2, stops)
	if brush == 0 {
		return
	}
	d := [4]float32{rect.L, rect.T, rect.R, rect.B}
	win32.ComMethod(r.rt, rtFillRectangle, uintptr(unsafe.Pointer(&d)), brush)
}

// FillRoundedGradient 用线性渐变填充圆角矩形（渐变坐标与 CSS linear-gradient 一致）。
func (r *Renderer) FillRoundedGradient(rect Rect, rx, ry, x1, y1, x2, y2 float32, stops ...Stop) {
	if r.rt == 0 || rect.Empty() || len(stops) == 0 {
		return
	}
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
	brush := r.linearBrush(x1, y1, x2, y2, stops)
	if brush == 0 {
		return
	}
	// 直接使用 D2D 原生圆角矩形填充（渐变画刷可作为普通画刷传入），
	// 避免每帧为每个圆角渐变按钮新建 PathGeometry 并逐点调用 COM sink。
	rr := roundedRect{rect: [4]float32{rect.L, rect.T, rect.R, rect.B}, rx: rx, ry: ry}
	win32.ComMethod(r.rt, rtFillRoundedRectangle, uintptr(unsafe.Pointer(&rr)), brush)
}

// FillRoundedRing 用内描边绘制圆角矩形环（外轮廓与内轮廓之间的区域）。
// 用一条居中描边的 RoundedRectangle 实现，替代双轮廓 PathGeometry（每帧几十次路径构造）。
func (r *Renderer) FillRoundedRing(rect Rect, rx, ry, width float32, col Color) {
	if r.rt == 0 || rect.Empty() || width <= 0 || col.A <= 0 {
		return
	}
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
	if width*2 >= rect.W() || width*2 >= rect.H() {
		r.FillRoundedRect(rect, rx, ry, col)
		return
	}
	b := r.solidBrush(col)
	if b == 0 {
		return
	}
	// 描边中心线内缩 width/2：外沿落在 rect 上，内沿正好是 rect 向内收 width。
	inner := Rect{L: rect.L + width/2, T: rect.T + width/2, R: rect.R - width/2, B: rect.B - width/2}
	irx, iry := rx-width/2, ry-width/2
	if irx < 0 {
		irx = 0
	}
	if iry < 0 {
		iry = 0
	}
	rr := roundedRect{rect: [4]float32{inner.L, inner.T, inner.R, inner.B}, rx: irx, ry: iry}
	win32.ComMethod(r.rt, rtDrawRoundedRectangle, uintptr(unsafe.Pointer(&rr)), b, f32(width), 0)
}

func roundedRectPath(p *Path, rc Rect, rx, ry float32) {
	l, t, rr, b := rc.L, rc.T, rc.R, rc.B
	kx, ky := rx*0.5522847, ry*0.5522847
	p.MoveTo(l+rx, t)
	p.LineTo(rr-rx, t)
	p.CubicTo(rr-rx+kx, t, rr, t+ry-ky, rr, t+ry)
	p.LineTo(rr, b-ry)
	p.CubicTo(rr, b-ry+ky, rr-rx+kx, b, rr-rx, b)
	p.LineTo(l+rx, b)
	p.CubicTo(l+rx-kx, b, l, b-ry+ky, l, b-ry)
	p.LineTo(l, t+ry)
	p.CubicTo(l, t+ry-ky, l+rx-kx, t, l+rx, t)
	p.ClosePath()
}

// FillRadialGradient 用径向渐变填充矩形。
func (r *Renderer) FillRadialGradient(rect Rect, cx, cy, ox, oy, rx, ry float32, stops ...Stop) {
	if r.rt == 0 || rect.Empty() || len(stops) == 0 {
		return
	}
	brush := r.radialBrush(cx, cy, ox, oy, rx, ry, stops)
	if brush == 0 {
		return
	}
	d := [4]float32{rect.L, rect.T, rect.R, rect.B}
	win32.ComMethod(r.rt, rtFillRectangle, uintptr(unsafe.Pointer(&d)), brush)
}

// FillEllipseRadialGradient 用径向渐变填充椭圆（圆形按钮等）。
func (r *Renderer) FillEllipseRadialGradient(cx, cy, rx, ry, ox, oy, gradR float32, stops ...Stop) {
	if r.rt == 0 || rx <= 0 || ry <= 0 || len(stops) == 0 {
		return
	}
	// CSS `radial-gradient(circle at X Y, ...)` 的渐变圆心与色标原点重合；形状裁剪由外接椭圆决定。
	brush := r.radialBrush(ox, oy, ox, oy, gradR, gradR, stops)
	if brush == 0 {
		return
	}
	e := ellipse{cx: cx, cy: cy, rx: rx, ry: ry}
	win32.ComMethod(r.rt, rtFillEllipse, uintptr(unsafe.Pointer(&e)), brush)
}

func ellipsePath(p *Path, cx, cy, rx, ry float32) {
	kx, ky := rx*0.5522847, ry*0.5522847
	p.MoveTo(cx, cy-ry)
	p.CubicTo(cx+kx, cy-ry, cx+rx, cy-ky, cx+rx, cy)
	p.CubicTo(cx+rx, cy+ky, cx+kx, cy+ry, cx, cy+ry)
	p.CubicTo(cx-kx, cy+ry, cx-rx, cy+ky, cx-rx, cy)
	p.CubicTo(cx-rx, cy-ky, cx-kx, cy-ry, cx, cy-ry)
	p.ClosePath()
}

func (r *Renderer) createStops(stops []Stop) uintptr {
	var stopBuf [8]d2dGradientStop
	var arr []d2dGradientStop
	if len(stops) <= len(stopBuf) {
		arr = stopBuf[:len(stops)]
	} else {
		arr = make([]d2dGradientStop, len(stops))
	}
	for i, s := range stops {
		arr[i] = d2dGradientStop{Pos: s.Pos, R: s.Color.R, G: s.Color.G, B: s.Color.B, A: s.Color.A}
	}
	var coll uintptr
	win32.ComMethod(r.rt, rtCreateGradientStopCollection,
		uintptr(unsafe.Pointer(&arr[0])), uintptr(len(arr)), 0 /*PREMULTIPLIED*/, 0 /*CLAMP*/, uintptr(unsafe.Pointer(&coll)))
	return coll
}

// PushClip 压入轴对齐裁剪区。
func (r *Renderer) PushClip(rect Rect) {
	if r.rt == 0 {
		return
	}
	d := [4]float32{rect.L, rect.T, rect.R, rect.B}
	win32.ComMethod(r.rt, rtPushAxisAlignedClip, uintptr(unsafe.Pointer(&d)), 0 /*ALIASED*/)
}

// PopClip 弹出最近一次 PushClip。
func (r *Renderer) PopClip() {
	if r.rt == 0 {
		return
	}
	win32.ComMethod(r.rt, rtPopAxisAlignedClip)
}

// SetTransform 设置 2×3 仿射变换矩阵（identity 为 (1,0,0,1,0,0)）。
func (r *Renderer) SetTransform(m11, m12, m21, m22, dx, dy float32) {
	if r.rt == 0 {
		return
	}
	t := [6]float32{m11, m12, m21, m22, dx, dy}
	win32.ComMethod(r.rt, rtSetTransform, uintptr(unsafe.Pointer(&t)))
}

// ResetTransform 恢复单位变换。
func (r *Renderer) ResetTransform() {
	r.SetTransform(1, 0, 0, 1, 0, 0)
}
