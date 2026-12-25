//go:build windows

package win32

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

// Handlers 是窗口事件回调集合，全部在 UI 线程被调用。
// 坐标为 CSS 逻辑像素（物理像素 ÷ 当前 DPI 缩放）。
type Handlers struct {
	OnPaint      func()
	OnResize     func(pixelW, pixelH int) // 客户区物理像素
	OnDpiChanged func(dpi uint32)
	OnClose      func() bool // 返回 false 取消关闭
	OnDestroy    func()

	OnMouseMove  func(x, y float32)
	OnMouseLeave func()
	OnMouseDown  func(button int, x, y float32, mods uint32) // button: 0 左 1 右 2 中 3 X1 4 X2
	OnMouseUp    func(button int, x, y float32, mods uint32)
	OnMouseWheel func(delta int, x, y float32, mods uint32) // delta 为原始滚轮格数 × 120（向上为正）
	OnKeyDown    func(vk uint32, mods uint32) bool          // 返回 true 表示已处理
	OnKeyUp      func(vk uint32, mods uint32)
	OnChar       func(r rune)
	OnTimer      func(id uintptr)
	OnSetCursor  func() bool // 返回 true 表示已设置光标

	// OnDropFiles 收到资源管理器拖放的文件路径列表（WM_DROPFILES，UTF-8 字符串）。
	OnDropFiles func(paths []string)

	// OnImeResult 收到输入法上屏文本（中文/日文等，WM_IME_COMPOSITION 的 GCS_RESULTSTR）。
	OnImeResult func(text string)
	// CaretRect 返回当前文本光标在客户区的 CSS 坐标与高度（用于定位输入法组字窗/候选窗）。
	CaretRect func() (x, y, w, h float32, ok bool)
}

// Config 是创建窗口的参数。
type Config struct {
	Title string
	// Width/Height 是窗口外框的逻辑像素尺寸（含标题栏与边框），与旧版桌面外壳保持一致：
	// 1440×900（不超过工作区 92%），居中。
	Width, Height int
	// MinWidth/MinHeight 是最小外框逻辑尺寸（默认 1000×640）。
	MinWidth, MinHeight int
	// AspectW/AspectH（v3.67）：>0 时锁定客户区宽高比（如 48:85 对应官方 768×1360 纵向窗口），
	// 初始尺寸按工作区 92% 内的最大等比客户区自动换算（忽略 Width/Height），拖拽边框由 WM_SIZING 保持比例。
	AspectW, AspectH int
	IconResourceID   uint32
	Handlers         Handlers
}

// Window 封装一个 Win32 顶层窗口。
type Window struct {
	HWND     uintptr
	handlers Handlers
	cfg      Config
	dpi      uint32
	clientW  int // 物理像素
	clientH  int
	closing  bool
	closed   bool
}

var (
	activeWindow *Window
	classReg     bool
	classThread  uintptr
	className    = "RBEditorNative"
	closeNotice  = syscall.NewCallback(wndProc)
)

// NewWindow 创建并显示窗口，随后进入消息循环。它必须在主线程（main goroutine）调用。
func NewWindow(cfg Config) (*Window, error) {
	if cfg.Width <= 0 {
		cfg.Width = 1440
	}
	if cfg.Height <= 0 {
		cfg.Height = 900
	}
	if cfg.MinWidth <= 0 {
		cfg.MinWidth = 1000
	}
	if cfg.MinHeight <= 0 {
		cfg.MinHeight = 640
	}
	if cfg.Title == "" {
		cfg.Title = "RB谱面编辑器"
	}

	hInst := GetModuleHandle()
	w := &Window{cfg: cfg, handlers: cfg.Handlers, dpi: SystemDPI()}
	activeWindow = w

	curThread, _, _ := procGetCurrentThreadID.Call()
	// 窗口类与注册它的线程绑定：测试里每个用例 LockOSThread 到新线程，旧线程退出后类随之失效，
	// 因此除了“是否注册过”还要核对当前线程，换线程时重新注册。
	if !classReg || classThread != curThread {
		var hIcon uintptr
		if cfg.IconResourceID != 0 && procLoadIconW.Find() == nil {
			hIcon, _, _ = procLoadIconW.Call(hInst, uintptr(cfg.IconResourceID))
		}
		var hCursor uintptr
		if procLoadCursorW.Find() == nil {
			hCursor, _, _ = procLoadCursorW.Call(0, IDC_ARROW)
		}
		wc := wndClassExW{
			Style:         CS_HREDRAW | CS_VREDRAW,
			LpfnWndProc:   closeNotice,
			HInstance:     hInst,
			HIcon:         hIcon,
			HCursor:       hCursor,
			HbrBackground: 0, // 全部自绘，避免系统擦背景闪烁
			LpszClassName: UTF16(className),
			HIconSm:       hIcon,
		}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			const errClassAlreadyExists syscall.Errno = 1410
			if e, ok := err.(syscall.Errno); !ok || e != errClassAlreadyExists {
				return nil, fmt.Errorf("RegisterClassExW 失败: %v", err)
			}
		}
		classReg = true
		classThread = curThread
	}

	scale := float64(w.dpi) / 96.0
	wx, wy, ww, wh := WorkArea()

	style := uintptr(WS_OVERLAPPEDWINDOW)
	if w.aspectActive() {
		// 锁定比例时去掉最大化（最大化后的客户区比例会偏离游戏窗口）。
		style &^= WS_MAXIMIZEBOX
	}
	width := int(float64(cfg.Width) * scale)
	height := int(float64(cfg.Height) * scale)
	if w.aspectActive() {
		// 先取工作区 92% 内允许的最大客户区，按目标比例收缩，再换算成外框尺寸。
		fw, fh := windowFrameExtras(style)
		maxCW := ww*94/100 - fw
		maxCH := wh*92/100 - fh
		if maxCW < 120 {
			maxCW = 120
		}
		if maxCH < 120 {
			maxCH = 120
		}
		ratio := float64(cfg.AspectW) / float64(cfg.AspectH)
		cw, ch := float64(maxCW), float64(maxCH)
		if cw/ch > ratio {
			cw = math.Floor(ch * ratio)
		} else {
			ch = math.Floor(cw / ratio)
		}
		width = int(cw) + fw
		height = int(ch) + fh
	} else {
		if maxW := ww * 92 / 100; width > maxW {
			width = maxW
		}
		if maxH := wh * 92 / 100; height > maxH {
			height = maxH
		}
	}
	x := wx + (ww-width)/2
	y := wy + (wh-height)/2

	title := UTF16(cfg.Title)
	cls := UTF16(className)
	hwnd, _, err := procCreateWindowExW.Call(
		WS_EX_APPWINDOW,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(title)),
		style,
		uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW 失败: %v", err)
	}
	w.HWND = hwnd
	// 允许把文件拖进窗口（WM_DROPFILES）
	procDragAcceptFiles.Call(hwnd, 1)
	if d := WindowDPI(hwnd); d >= 48 {
		w.dpi = d
	}
	procShowWindow.Call(hwnd, SW_SHOWNORMAL)
	procUpdateWindow.Call(hwnd)
	return w, nil
}

// Run 进入消息循环，直到窗口销毁（WM_QUIT）。
func (w *Window) Run() int {
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			return -1
		}
		if r == 0 {
			return int(m.WParam)
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// Handle 返回 HWND。
func (w *Window) Handle() uintptr { return w.HWND }

// placeImeCaret 把输入法组字窗移到当前文本光标（CSS → 物理像素）。
func (w *Window) placeImeCaret() {
	if w.handlers.CaretRect == nil {
		return
	}
	x, y, _, h, ok := w.handlers.CaretRect()
	if !ok {
		return
	}
	sc := w.Scale()
	SetImeCaret(w.HWND, int32(x*sc), int32((y+h)*sc))
}

// SetImeCaretNow 供界面在焦点切换时主动刷新一次输入法位置。
func (w *Window) SetImeCaretNow() { w.placeImeCaret() }

// DPI 返回窗口当前 DPI。
func (w *Window) DPI() uint32 { return w.dpi }

// Scale 返回 DPI 缩放系数（96 DPI = 1.0）。
func (w *Window) Scale() float32 { return float32(w.dpi) / 96.0 }

// ClientSize 返回客户区物理像素尺寸。
func (w *Window) ClientSize() (int, int) { return w.clientW, w.clientH }

func (w *Window) aspectActive() bool { return w.cfg.AspectW > 0 && w.cfg.AspectH > 0 }

func (w *Window) windowStyle() uintptr {
	style := uintptr(WS_OVERLAPPEDWINDOW)
	if w.aspectActive() {
		style &^= WS_MAXIMIZEBOX
	}
	return style
}

// windowFrameExtras 返回给定窗口样式下，外框比客户区多出的宽/高（标题栏 + 边框）。
func windowFrameExtras(style uintptr) (int, int) {
	const probe = 100
	rc := Rect{0, 0, probe, probe}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, WS_EX_APPWINDOW)
	return int(rc.Right-rc.Left) - probe, int(rc.Bottom-rc.Top) - probe
}

// Invalidate 请求重绘整个客户区。
func (w *Window) Invalidate() {
	if w.HWND != 0 {
		procInvalidateRect.Call(w.HWND, 0, 0)
	}
}

// SetTitle 修改窗口标题。
func (w *Window) SetTitle(title string) {
	if w.HWND != 0 {
		const wmSetTextW = 0x000C
		procDefWindowProcW.Call(w.HWND, wmSetTextW, 0, uintptr(unsafe.Pointer(UTF16(title))))
	}
}

// Close 请求关闭窗口（走 OnClose 确认流程）。
func (w *Window) Close() {
	if w.HWND != 0 {
		procDefWindowProcW.Call(w.HWND, WM_CLOSE, 0, 0)
	}
}

// Destroy 直接销毁窗口，不再触发 OnClose 确认。
func (w *Window) Destroy() {
	w.closed = true
	if w.HWND != 0 {
		procDestroyWindow.Call(w.HWND)
	}
}

// SetTimer 启动/重置一个窗口定时器（毫秒）。id 由调用方分配。
func (w *Window) SetTimer(id uintptr, ms uint32) {
	procSetTimer.Call(w.HWND, id, uintptr(ms), 0)
}

// KillTimer 停止定时器。
func (w *Window) KillTimer(id uintptr) {
	procKillTimer.Call(w.HWND, id)
}

// SetWindowPos 供 DPI 变化等场景调整窗口位置尺寸。
func (w *Window) SetWindowPos(x, y, cx, cy int, flags uint32) {
	procSetWindowPos.Call(w.HWND, 0, uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), uintptr(flags))
}

// Invalidate 请求重绘窗口客户区。
func Invalidate(hwnd uintptr) {
	if hwnd != 0 {
		procInvalidateRect.Call(hwnd, 0, 0)
	}
}

// ClientRect 返回窗口客户区的物理像素矩形。
func ClientRect(hwnd uintptr) Rect {
	var rc Rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	return rc
}

// WindowRect 返回窗口外框的屏幕物理像素矩形。
func WindowRect(hwnd uintptr) Rect {
	var rc Rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	return rc
}

// ScreenToClientPoint 把屏幕坐标转换为客户区物理像素坐标。
func ScreenToClientPoint(hwnd uintptr, p Point) Point {
	procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&p)))
	return p
}

func currentWindow() *Window { return activeWindow }

// currentMods 返回当前修饰键状态，位定义与鼠标消息 wParam 中的 MK_SHIFT / MK_CONTROL 一致。
func currentMods() uint32 {
	var mods uint32
	if r, _, _ := procGetKeyState.Call(VK_SHIFT); int16(r) < 0 {
		mods |= MK_SHIFT
	}
	if r, _, _ := procGetKeyState.Call(VK_CONTROL); int16(r) < 0 {
		mods |= MK_CONTROL
	}
	return mods
}

func wndProc(hwnd, umsg, wparam, lparam uintptr) uintptr {
	w := activeWindow
	if w == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, umsg, wparam, lparam)
		return r
	}
	// 缓存 DPI 可能与实际窗口 DPI 不一致（窗口被移动到别的显示器 / 系统 DPI 变更），
	// 每条消息用 GetDpiForWindow 校正一次，保证命中测试与渲染使用同一缩放。
	if d := WindowDPI(hwnd); d >= 48 && d != w.dpi {
		w.dpi = d
		if w.handlers.OnDpiChanged != nil {
			w.handlers.OnDpiChanged(d)
		}
	}
	scale := float32(w.dpi) / 96.0
	if scale <= 0 {
		scale = 1
	}
	cssXY := func(lp uintptr) (float32, float32) {
		return float32(loWordSigned(lp)) / scale, float32(hiWordSigned(lp)) / scale
	}

	switch umsg {
	case WM_SIZE:
		if wparam == SIZE_MINIMIZED {
			return 0
		}
		var rc Rect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		pw, ph := rc.Width(), rc.Height()
		changed := pw != w.clientW || ph != w.clientH
		w.clientW, w.clientH = pw, ph
		if changed && w.handlers.OnResize != nil {
			w.handlers.OnResize(pw, ph)
		}
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0

	case WM_GETMINMAXINFO:
		// 先让系统填好默认的最大化位置/最大尺寸等字段，再只覆盖最小尺寸
		r, _, _ := procDefWindowProcW.Call(hwnd, umsg, wparam, lparam)
		mmi := (*minMaxInfo)(addrToPtr(lparam))
		s := float64(w.dpi) / 96.0
		mmi.PtMinTrack.X = int32(float64(w.cfg.MinWidth) * s)
		mmi.PtMinTrack.Y = int32(float64(w.cfg.MinHeight) * s)
		if w.aspectActive() {
			// 最小尺寸按比例联动：宽高都不得小于对应等比值（同时在系统再夹一次最小客户区）。
			style := w.windowStyle()
			fw, fh := windowFrameExtras(style)
			ratio := float64(w.cfg.AspectW) / float64(w.cfg.AspectH)
			minCW, minCH := float64(w.cfg.MinWidth)*s-float64(fw), float64(w.cfg.MinHeight)*s-float64(fh)
			if v := math.Max(minCW, minCH*ratio); v > 0 {
				minCW = v
				minCH = v / ratio
			}
			mmi.PtMinTrack.X = int32(minCW + float64(fw))
			mmi.PtMinTrack.Y = int32(minCH + float64(fh))
		}
		return r

	case WM_SIZING:
		if !w.aspectActive() || lparam == 0 {
			break
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, umsg, wparam, lparam)
		rc := (*Rect)(addrToPtr(lparam))
		ow, oh := float64(rc.Right-rc.Left), float64(rc.Bottom-rc.Top)
		if ow < 1 || oh < 1 {
			return r
		}
		fw, fh := windowFrameExtras(w.windowStyle())
		cw, ch := ow-float64(fw), oh-float64(fh)
		if cw < 80 {
			cw = 80
		}
		if ch < 80 {
			ch = 80
		}
		ratio := float64(w.cfg.AspectW) / float64(w.cfg.AspectH)
		edge := wparam
		horizontal := edge == WMSZ_LEFT || edge == WMSZ_RIGHT || edge == WMSZ_TOPLEFT || edge == WMSZ_TOPRIGHT || edge == WMSZ_BOTTOMLEFT || edge == WMSZ_BOTTOMRIGHT
		if horizontal {
			ch = cw / ratio
		} else {
			cw = ch * ratio
		}
		ow, oh = math.Round(cw+float64(fw)), math.Round(ch+float64(fh))
		switch edge {
		case WMSZ_LEFT:
			rc.Left = rc.Right - int32(ow)
		case WMSZ_RIGHT:
			rc.Right = rc.Left + int32(ow)
		case WMSZ_TOP:
			rc.Top = rc.Bottom - int32(oh)
		case WMSZ_BOTTOM:
			rc.Bottom = rc.Top + int32(oh)
		case WMSZ_TOPLEFT:
			rc.Left, rc.Top = rc.Right-int32(ow), rc.Bottom-int32(oh)
		case WMSZ_TOPRIGHT:
			rc.Right, rc.Top = rc.Left+int32(ow), rc.Bottom-int32(oh)
		case WMSZ_BOTTOMLEFT:
			rc.Left, rc.Bottom = rc.Right-int32(ow), rc.Top+int32(oh)
		case WMSZ_BOTTOMRIGHT:
			rc.Right, rc.Bottom = rc.Left+int32(ow), rc.Top+int32(oh)
		default:
			rc.Right, rc.Bottom = rc.Left+int32(ow), rc.Top+int32(oh)
		}
		return 1

	case WM_DPICHANGED:
		dpi := uint32(hiword(wparam))
		if dpi >= 48 {
			w.dpi = dpi
		}
		if lparam != 0 {
			rc := (*Rect)(addrToPtr(lparam))
			procSetWindowPos.Call(hwnd, 0,
				uintptr(rc.Left), uintptr(rc.Top),
				uintptr(rc.Right-rc.Left), uintptr(rc.Bottom-rc.Top),
				SWP_NOZORDER|SWP_NOACTIVATE)
		}
		if w.handlers.OnDpiChanged != nil {
			w.handlers.OnDpiChanged(w.dpi)
		}
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0

	case WM_ERASEBKGND:
		return 1

	case WM_PAINT:
		var ps paintStruct
		procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if w.handlers.OnPaint != nil {
			w.handlers.OnPaint()
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case WM_CLOSE:
		if w.handlers.OnClose != nil && !w.handlers.OnClose() {
			return 0
		}
		w.closed = true
		procDestroyWindow.Call(hwnd)
		return 0

	case WM_DESTROY:
		if w.handlers.OnDestroy != nil {
			w.handlers.OnDestroy()
		}
		procPostQuitMessage.Call(0)
		return 0

	case WM_MOUSEMOVE:
		x, y := cssXY(lparam)
		if w.handlers.OnMouseMove != nil {
			w.handlers.OnMouseMove(x, y)
		}
		return 0

	case WM_LBUTTONDOWN, WM_RBUTTONDOWN, WM_MBUTTONDOWN, WM_LBUTTONDBLCLK:
		btn := 0
		switch umsg {
		case WM_RBUTTONDOWN:
			btn = 1
		case WM_MBUTTONDOWN:
			btn = 2
		}
		x, y := cssXY(lparam)
		if umsg != WM_LBUTTONDBLCLK {
			procSetCapture.Call(hwnd)
		}
		if w.handlers.OnMouseDown != nil {
			w.handlers.OnMouseDown(btn, x, y, uint32(wparam)&(MK_SHIFT|MK_CONTROL))
		}
		return 0

	case WM_LBUTTONUP, WM_RBUTTONUP, WM_MBUTTONUP:
		btn := 0
		switch umsg {
		case WM_RBUTTONUP:
			btn = 1
		case WM_MBUTTONUP:
			btn = 2
		}
		x, y := cssXY(lparam)
		procReleaseCapture.Call()
		if w.handlers.OnMouseUp != nil {
			w.handlers.OnMouseUp(btn, x, y, uint32(wparam)&(MK_SHIFT|MK_CONTROL))
		}
		return 0

	case WM_MOUSEWHEEL:
		delta := int(hiWordSigned(wparam))
		var pt Point
		pt.X = loWordSigned(lparam)
		pt.Y = hiWordSigned(lparam)
		procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		x := float32(pt.X) / scale
		y := float32(pt.Y) / scale
		if w.handlers.OnMouseWheel != nil {
			w.handlers.OnMouseWheel(delta, x, y, uint32(loword(wparam))&(MK_SHIFT|MK_CONTROL))
		}
		return 0

	case WM_KEYDOWN, WM_SYSKEYDOWN:
		if umsg == WM_SYSKEYDOWN && (wparam == VK_MENU || wparam == 0x7B) {
			// 让 Alt 菜单/ F12 等留在系统默认行为
			break
		}
		if w.handlers.OnKeyDown != nil && w.handlers.OnKeyDown(uint32(wparam), currentMods()) {
			return 0
		}

	case WM_KEYUP, WM_SYSKEYUP:
		if w.handlers.OnKeyUp != nil {
			w.handlers.OnKeyUp(uint32(wparam), currentMods())
		}

	case WM_CHAR:
		if w.handlers.OnChar != nil {
			w.handlers.OnChar(rune(wparam))
		}
		return 0

	case WM_IME_STARTCOMPOSITION:
		// 把组字窗/候选窗定位到自绘文本光标处
		w.placeImeCaret()
		return 0

	case WM_IME_COMPOSITION:
		w.placeImeCaret()
		if lparam&GCS_RESULTSTR != 0 {
			if text := ImeResultString(hwnd); text != "" && w.handlers.OnImeResult != nil {
				w.handlers.OnImeResult(text)
			}
			return 0
		}
		break

	case WM_IME_SETCONTEXT:
		// 保留系统默认的输入法 UI（组字窗 + 候选列表），只自行定位其位置
		return 0

	case WM_DROPFILES:
		hdrop := wparam
		var paths []string
		if hdrop != 0 {
			cnt, _, _ := procDragQueryFileW.Call(hdrop, 0xFFFFFFFF, 0, 0)
			for i := uintptr(0); i < cnt; i++ {
				n, _, _ := procDragQueryFileW.Call(hdrop, i, 0, 0)
				if n == 0 {
					continue
				}
				buf := make([]uint16, n+1)
				procDragQueryFileW.Call(hdrop, i, uintptr(unsafe.Pointer(&buf[0])), n+1)
				paths = append(paths, syscall.UTF16ToString(buf))
			}
			procDragFinish.Call(hdrop)
		}
		if w.handlers.OnDropFiles != nil && len(paths) > 0 {
			w.handlers.OnDropFiles(paths)
		}
		return 0

	case WM_TIMER:
		if w.handlers.OnTimer != nil {
			w.handlers.OnTimer(wparam)
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, umsg, wparam, lparam)
	return r
}

// PostClose 异步投递 WM_CLOSE（基准结束后退出用）。
func PostClose(hwnd uintptr) {
	procPostMessage.Call(hwnd, WM_CLOSE, 0, 0)
}
