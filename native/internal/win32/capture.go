//go:build windows

package win32

import (
	"unsafe"
)

// 客户端截图：用 PrintWindow(PW_RENDERFULLCONTENT) 抓取窗口位图，再裁出客户区。
// 供弹窗遮罩的 backdrop blur 近似使用（Direct2D 窗口用 GDI BitBlt 可能拿到黑帧）。

var (
	procPrintWindow          = user32.NewProc("PrintWindow")
	procGetDC                = user32.NewProc("GetDC")
	procReleaseDC            = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC   = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBmp  = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procDeleteObject         = gdi32.NewProc("DeleteObject")
	procDeleteDC             = gdi32.NewProc("DeleteDC")
	procGetDIBits            = gdi32.NewProc("GetDIBits")
	procClientToScreen       = user32.NewProc("ClientToScreen")
)

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [3]uint32
}

// CaptureClientRGBA 返回客户区像素（RGBA，自上而下）。失败时 ok=false。
func CaptureClientRGBA(hwnd uintptr) (rgba []byte, w, h int, ok bool) {
	if hwnd == 0 {
		return nil, 0, 0, false
	}
	var cr, wr rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	cw, ch := int(cr.R-cr.L), int(cr.B-cr.T)
	ww, wh := int(wr.R-wr.L), int(wr.B-wr.T)
	if cw <= 0 || ch <= 0 || ww <= 0 || wh <= 0 {
		return nil, 0, 0, false
	}
	pt := point{}
	procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	ox, oy := int(pt.X-wr.L), int(pt.Y-wr.T)
	if ox < 0 || oy < 0 || ox+cw > ww || oy+ch > wh {
		ox, oy = 0, 0
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, 0, 0, false
	}
	defer procReleaseDC.Call(0, screenDC)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, 0, 0, false
	}
	defer procDeleteDC.Call(memDC)
	bmp, _, _ := procCreateCompatibleBmp.Call(screenDC, uintptr(ww), uintptr(wh))
	if bmp == 0 {
		return nil, 0, 0, false
	}
	defer procDeleteObject.Call(bmp)
	old, _, _ := procSelectObject.Call(memDC, bmp)
	defer procSelectObject.Call(memDC, old)

	if r, _, _ := procPrintWindow.Call(hwnd, memDC, 2); r == 0 {
		return nil, 0, 0, false
	}

	bi := bitmapInfo{}
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	bi.Header.Width = int32(ww)
	bi.Header.Height = -int32(wh) // 负高度 = 自上而下
	bi.Header.Planes = 1
	bi.Header.BitCount = 32
	bi.Header.Compression = 0 // BI_RGB
	buf := make([]byte, ww*wh*4)
	if r, _, _ := procGetDIBits.Call(memDC, bmp, 0, uintptr(wh),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); r == 0 {
		return nil, 0, 0, false
	}

	out := make([]byte, cw*ch*4)
	for y := 0; y < ch; y++ {
		src := buf[((y+oy)*ww+ox)*4:]
		dst := out[y*cw*4:]
		for x := 0; x < cw; x++ {
			// DIB 为 BGRA；换成 RGBA。PrintWindow 输出一般不透明，alpha 置满。
			dst[x*4+0] = src[x*4+2]
			dst[x*4+1] = src[x*4+1]
			dst[x*4+2] = src[x*4+0]
			dst[x*4+3] = 255
		}
	}
	return out, cw, ch, true
}