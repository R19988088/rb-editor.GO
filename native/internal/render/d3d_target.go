//go:build windows

package render

// v2.1：把窗口渲染目标从 Direct2D 1.0 ID2D1HwndRenderTarget 迁移到
// Direct3D 11 + DXGI swapchain + Direct2D 1.1 ID2D1DeviceContext。
//
// 目的：只有 ID2D1DeviceContext 提供 SetPrimitiveBlend(D2D1_PRIMITIVE_BLEND_ADD)，
// 才能在 GPU 上做出 libandroid_platform.so 的真实混合语义：
// GL 用 glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA)，shader 的 ribbon / pocket /
// effect / explosion 输出 alpha=0，即 dst.rgb += src.rgb（PS 线性减淡/发光），
// 而不是 source-over 的半透明叠色。
//
// 迁移保持 ID2D1RenderTarget 的前 57 个 vtable 槽位不变，render 包现有的
// CreateBitmap / DrawBitmap / DrawText / 变换等调用原样可用；若 D3D11/DXGI
// 初始化失败则 ensureTarget 自动回落到旧 HwndRenderTarget（旧合成路径仍可运行）。

import (
	"fmt"
	"syscall"
	"unsafe"

	"rbeditor/internal/win32"
)

var (
	d3d11DLL = syscall.NewLazyDLL("d3d11.dll")

	procD3D11CreateDeviceAndSwapChain = d3d11DLL.NewProc("D3D11CreateDeviceAndSwapChain")
	procD2D1CreateDevice              = d2d1DLL.NewProc("D2D1CreateDevice")
)

// IID_IDXGISurface = {cafcb56c-6ac3-4889-bf47-9e23bbd260ec}
var iidIDXGISurface = syscall.GUID{
	Data1: 0xcafcb56c, Data2: 0x6ac3, Data3: 0x4889,
	Data4: [8]byte{0xbf, 0x47, 0x9e, 0x23, 0xbb, 0xd2, 0x60, 0xec},
}

// IID_IDXGIDevice = {54ec77fa-1377-44e6-8c32-88fd5f44c84c}
// （ID3D11Device 不继承 IDXGIDevice，必须 QueryInterface 后再交给 D2D1CreateDevice）
var iidIDXGIDevice = syscall.GUID{
	Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6,
	Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c},
}

const (
	// ID2D1DeviceContext 相对 ID2D1RenderTarget 新增方法的 vtable 起点（57）。
	// 逐项核对 Windows SDK 10.0.26100 um/d2d1_1.h。
	dcCreateBitmapFromDxgiSurface = 62
	dcSetTarget                   = 74
	dcSetPrimitiveBlend           = 78

	d2dPrimitiveBlendSourceOver = 0
	d2dPrimitiveBlendAdd        = 3

	// IDXGISwapChain（IUnknown 0-2，IDXGIObject+Device 3-7）
	swapPresent      = 8
	swapGetBuffer    = 9
	swapResizeBuffer = 13

	// ID2D1Device（IUnknown 0-2，ID2D1Resource 3，CreateDeviceContext=4）
	d2dDeviceCreateContext = 4

	d3d11SdkVersion           = 7
	d3dDriverTypeHardware     = 1
	d3d11CreateDeviceBGRA     = 0x20
	dxgiUsageRenderTarget     = 0x20
	dxgiSwapEffectDiscard     = 0
	// DXGI_SWAP_EFFECT_FLIP_DISCARD：Win10 翻转模型。旧 Blt 模型（DISCARD）下 Present(1)
	// 偶尔会被 DWM 重定向阻塞 40~200ms，翻转模型显著降低这类偶发卡顿。
	dxgiSwapEffectFlipDiscard = 4
	d2dBitmapOptionsTarget    = 1
	d2dBitmapOptionCannotDraw = 2
	dxgiErrorDeviceRemoved    = 0x887A0005
	dxgiErrorDeviceReset      = 0x887A0006
	d2dDpiDefault             = 96.0
	dxgiSwapChainBufferCount  = 2
)

// D2D1_CREATION_PROPERTIES = {threadingMode, debugLevel, options}（12 字节）
type d2dCreationProps struct {
	ThreadingMode uint32
	DebugLevel    uint32
	Options       uint32
}

type dxgiModeDesc struct {
	Width, Height                   uint32
	RefreshNum, RefreshDen          uint32
	Format, ScanlineOrdering, Scale uint32
}

type dxgiSampleDesc struct {
	Count, Quality uint32
}

// dxgiSwapChainDesc 内存布局对应 shared/dxgi.h 的 DXGI_SWAP_CHAIN_DESC（72 字节 x64）。
type dxgiSwapChainDesc struct {
	BufferDesc   dxgiModeDesc   // 0..27
	SampleDesc   dxgiSampleDesc // 28..35
	BufferUsage  uint32         // 36
	BufferCount  uint32         // 40
	_            uint32         // 44 对齐 OutputWindow(8)
	OutputWindow uintptr        // 48
	Windowed     int32          // 56
	SwapEffect   uint32         // 60
	Flags        uint32         // 64
	_            uint32         // 68 尾部对齐
}

// d2dBitmapProps1 内存布局对应 d2d1_1.h 的 D2D1_BITMAP_PROPERTIES1（32 字节 x64）。
type d2dBitmapProps1 struct {
	Format      uint32
	AlphaMode   uint32
	DpiX, DpiY  float32
	Options     uint32
	_           uint32
	ColorCtxPtr uintptr
}

// createDeviceTarget 创建 D3D11 设备 + DXGI swapchain + D2D1.1 DeviceContext，
// 并把 swapchain backbuffer 设为渲染目标。成功后 r.rt 即 ID2D1DeviceContext。
func (r *Renderer) createDeviceTarget(pw, ph int) error {
	if err := procD3D11CreateDeviceAndSwapChain.Find(); err != nil {
		return fmt.Errorf("无法加载 d3d11.dll: %w", err)
	}
	if err := procD2D1CreateDevice.Find(); err != nil {
		return fmt.Errorf("无法加载 D2D1CreateDevice: %w", err)
	}
	desc := dxgiSwapChainDesc{
		BufferDesc: dxgiModeDesc{
			Width:  uint32(pw),
			Height: uint32(ph),
			// RefreshRate 留 0 表示由 DXGI 选用，Format = DXGI_FORMAT_B8G8R8A8_UNORM
			Format: dxgiFormatBGRA8UNorm,
		},
		SampleDesc:   dxgiSampleDesc{Count: 1, Quality: 0},
		BufferUsage:  dxgiUsageRenderTarget,
		BufferCount:  dxgiSwapChainBufferCount,
		OutputWindow: r.hwnd,
		Windowed:     1,
		SwapEffect:   dxgiSwapEffectFlipDiscard,
	}
	var swap, dev, d3dCtx uintptr
	hr, _, _ := procD3D11CreateDeviceAndSwapChain.Call(
		0,                     // pAdapter = nil（默认适配器）
		d3dDriverTypeHardware, // DriverType
		0,                     // Software
		d3d11CreateDeviceBGRA, // Flags: BGRA 支持（D2D 需要）
		0,                     // pFeatureLevels
		0,                     // FeatureLevels
		d3d11SdkVersion,       // SDKVersion
		uintptr(unsafe.Pointer(&desc)),
		uintptr(unsafe.Pointer(&swap)),
		uintptr(unsafe.Pointer(&dev)),
		0, // pFeatureLevel
		uintptr(unsafe.Pointer(&d3dCtx)),
	)
	if win32.ComFailed(hr) || swap == 0 || dev == 0 {
		return fmt.Errorf("D3D11CreateDeviceAndSwapChain 失败: 0x%08X", uint32(hr))
	}
	// 立即上下文这里用不到（D2D 自己会拿到 D3D 设备）；释放本地引用。
	if d3dCtx != 0 {
		win32.ComRelease(&d3dCtx)
	}

	var dxgiDev uintptr
	hr = win32.ComMethod(dev, 0, /* IUnknown::QueryInterface */
		uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dxgiDev)))
	if win32.ComFailed(hr) || dxgiDev == 0 {
		win32.ComRelease(&swap)
		win32.ComRelease(&dev)
		return fmt.Errorf("ID3D11Device->QueryInterface(IDXGIDevice) 失败: 0x%08X", uint32(hr))
	}
	creationProps := d2dCreationProps{} // SINGLE_THREADED / DEBUG_NONE / OPTIONS_NONE
	var d2dDev uintptr
	hr, _, _ = procD2D1CreateDevice.Call(dxgiDev, uintptr(unsafe.Pointer(&creationProps)), uintptr(unsafe.Pointer(&d2dDev)))
	win32.ComRelease(&dxgiDev)
	if win32.ComFailed(hr) || d2dDev == 0 {
		win32.ComRelease(&swap)
		win32.ComRelease(&dev)
		return fmt.Errorf("D2D1CreateDevice 失败: 0x%08X", uint32(hr))
	}
	var ctx uintptr
	hr = win32.ComMethod(d2dDev, d2dDeviceCreateContext, 0, uintptr(unsafe.Pointer(&ctx)))
	if win32.ComFailed(hr) || ctx == 0 {
		win32.ComRelease(&d2dDev)
		win32.ComRelease(&swap)
		win32.ComRelease(&dev)
		return fmt.Errorf("ID2D1Device::CreateDeviceContext 失败: 0x%08X", uint32(hr))
	}

	r.d3dDev = dev
	r.swap = swap
	r.d2dDev = d2dDev
	r.rt = ctx
	r.deviceTarget = true
	if err := r.attachSwapTarget(pw, ph); err != nil {
		r.releaseTarget()
		return err
	}
	// 灰度抗锯齿（2）：对齐 Chromium / 旧 HwndRenderTarget 的设置。
	win32.ComMethod(r.rt, rtSetTextAntialiasMode, 2)
	return nil
}

// attachSwapTarget 从 swapchain 取 backbuffer，创建 ID2D1Bitmap1 target 并绑定。
func (r *Renderer) attachSwapTarget(pw, ph int) error {
	var surface uintptr
	hr := win32.ComMethod(r.swap, swapGetBuffer, 0, uintptr(unsafe.Pointer(&iidIDXGISurface)), uintptr(unsafe.Pointer(&surface)))
	if win32.ComFailed(hr) || surface == 0 {
		return fmt.Errorf("IDXGISwapChain::GetBuffer 失败: 0x%08X", uint32(hr))
	}
	// D2D1_BITMAP_OPTIONS_TARGET | CANNOT_DRAW (3)：目标位图不可再作为绘制源，
	// 且 CreateBitmapFromDxgiSurface 在 D2D1.1 下必须带非 NULL 的 bitmaps 属性。
	props := d2dBitmapProps1{
		Format:    dxgiFormatBGRA8UNorm,
		AlphaMode: d2dAlphaPremultiplied,
		DpiX:      d2dDpiDefault,
		DpiY:      d2dDpiDefault,
		Options:   d2dBitmapOptionsTarget | d2dBitmapOptionCannotDraw,
	}
	var bmp uintptr
	hr = win32.ComMethod(r.rt, dcCreateBitmapFromDxgiSurface,
		surface, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&bmp)))
	win32.ComRelease(&surface)
	if win32.ComFailed(hr) || bmp == 0 {
		return fmt.Errorf("CreateBitmapFromDxgiSurface 失败: 0x%08X", uint32(hr))
	}
	win32.ComMethod(r.rt, dcSetTarget, bmp)
	win32.ComMethod(r.rt, rtSetDpi, f32(r.dpi), f32(r.dpi))
	r.targetBmp = bmp
	r.targetW, r.targetH = pw, ph
	return nil
}

// resizeDeviceTarget 在窗口尺寸变化时重建 swapchain backbuffer 与 target bitmap。
func (r *Renderer) resizeDeviceTarget(pw, ph int) {
	if r.rt == 0 || r.swap == 0 || pw <= 0 || ph <= 0 {
		return
	}
	if r.targetW == pw && r.targetH == ph {
		return
	}
	// ResizeBuffers 之前必须先解除并释放所有指向 backbuffer 的引用。
	win32.ComMethod(r.rt, dcSetTarget, 0)
	win32.ComRelease(&r.targetBmp)
	r.targetW, r.targetH = 0, 0
	hr := win32.ComMethod(r.swap, swapResizeBuffer,
		dxgiSwapChainBufferCount, uintptr(pw), uintptr(ph), dxgiFormatBGRA8UNorm, 0)
	if win32.ComFailed(hr) {
		r.releaseTarget()
		return
	}
	if err := r.attachSwapTarget(pw, ph); err != nil {
		r.releaseTarget()
	}
}

// SetAdditive 切换当前帧的图元混合方式（必须在 Begin/End 之间调用）：
// true = D2D1_PRIMITIVE_BLEND_ADD（目标 += 源，用于 shader alpha=0 的发光元素），
// false = 默认 SOURCE_OVER。旧 HwndRenderTarget 不回退目标没有该能力，调用为空操作。
func (r *Renderer) SetAdditive(on bool) {
	if r.rt == 0 || !r.deviceTarget {
		return
	}
	v := uintptr(d2dPrimitiveBlendSourceOver)
	if on {
		v = d2dPrimitiveBlendAdd
	}
	win32.ComMethod(r.rt, dcSetPrimitiveBlend, v)
}

// SupportsAdditive 报告当前渲染目标是否支持真实加法混合。
func (r *Renderer) SupportsAdditive() bool {
	return r.rt != 0 && r.deviceTarget
}

func swapPresentHr(swap uintptr) uintptr {
	if swap == 0 {
		return 0
	}
	return win32.ComMethod(swap, swapPresent, 1, 0)
}

func isDeviceLostHr(hr uintptr) bool {
	v := uint32(hr)
	return v == dxgiErrorDeviceRemoved || v == dxgiErrorDeviceReset || uint32(hr) == d2dErrRecreateTarget
}
