//go:build windows

package win32

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shcore   = syscall.NewLazyDLL("shcore.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procLoadIconW                     = user32.NewProc("LoadIconW")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procInvalidateRect                = user32.NewProc("InvalidateRect")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procSetCapture                    = user32.NewProc("SetCapture")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procScreenToClient                = user32.NewProc("ScreenToClient")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procMessageBoxW                   = user32.NewProc("MessageBoxW")
	procGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	procPostMessage                   = user32.NewProc("PostMessageW")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procIsIconic                      = user32.NewProc("IsIconic")
	procGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	procSetFocus                      = user32.NewProc("SetFocus")
	procGetKeyState                   = user32.NewProc("GetKeyState")

	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")

	procSetProcessDpiAwareness = shcore.NewProc("SetProcessDpiAwareness")

	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	procDragFinish      = shell32.NewProc("DragFinish")
)

// 窗口消息
const (
	WM_DESTROY         = 0x0002
	WM_SIZE            = 0x0005
	WM_SETFOCUS        = 0x0007
	WM_KILLFOCUS       = 0x0008
	WM_PAINT           = 0x000F
	WM_CLOSE           = 0x0010
	WM_QUERYENDSESSION = 0x0011
	WM_ERASEBKGND      = 0x0014
	WM_SETCURSOR       = 0x0020
	WM_GETMINMAXINFO   = 0x0024
	WM_SIZING          = 0x0214
	WM_TIMER           = 0x0113
	WM_MOUSEMOVE       = 0x0200
	WM_LBUTTONDOWN     = 0x0201
	WM_LBUTTONUP       = 0x0202
	WM_LBUTTONDBLCLK   = 0x0203
	WM_RBUTTONDOWN     = 0x0204
	WM_RBUTTONUP       = 0x0205
	WM_MBUTTONDOWN     = 0x0207
	WM_MBUTTONUP       = 0x0208
	WM_MOUSEWHEEL      = 0x020A
	WM_XBUTTONDOWN     = 0x020B
	WM_XBUTTONUP       = 0x020C
	WM_MOUSELEAVE      = 0x02A3
	WM_KEYDOWN         = 0x0100
	WM_KEYUP           = 0x0101
	WM_CHAR            = 0x0102
	WM_SYSKEYDOWN      = 0x0104
	WM_SYSKEYUP        = 0x0105
	WM_DPICHANGED      = 0x02E0
	WM_DROPFILES       = 0x0233
	WM_THEMECHANGED    = 0x031A
)

// 窗口样式
const (
	WS_OVERLAPPED       = 0x00000000
	WS_CAPTION          = 0x00C00000
	WS_SYSMENU          = 0x00080000
	WS_THICKFRAME       = 0x00040000
	WS_MINIMIZEBOX      = 0x00020000
	WS_MAXIMIZEBOX      = 0x00010000
	WS_OVERLAPPEDWINDOW = WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_THICKFRAME | WS_MINIMIZEBOX | WS_MAXIMIZEBOX

	WS_EX_APPWINDOW = 0x00040000

	SW_SHOWNORMAL    = 1
	SW_SHOW          = 5
	SW_SHOWMAXIMIZED = 3

	SIZE_RESTORED  = 0
	SIZE_MINIMIZED = 1
	SIZE_MAXIMIZED = 2

	WMSZ_LEFT        = 1
	WMSZ_RIGHT       = 2
	WMSZ_TOP         = 3
	WMSZ_TOPLEFT     = 4
	WMSZ_TOPRIGHT    = 5
	WMSZ_BOTTOM      = 6
	WMSZ_BOTTOMLEFT  = 7
	WMSZ_BOTTOMRIGHT = 8

	SWP_NOSIZE       = 0x0001
	SWP_NOMOVE       = 0x0002
	SWP_NOZORDER     = 0x0004
	SWP_NOACTIVATE   = 0x0010
	SWP_FRAMECHANGED = 0x0020

	CS_HREDRAW = 0x0002
	CS_VREDRAW = 0x0001

	IDC_ARROW = 32512

	IS_VISIBLE   = 0x10000000
	IS_MINIMIZED = 0x20000000

	SPI_GETWORKAREA          = 0x0030
	MONITOR_DEFAULTTONEAREST = 2

	MB_OK              = 0x00000000
	MB_OKCANCEL        = 0x00000001
	MB_ICONERROR       = 0x00000010
	MB_ICONWARNING     = 0x00000030
	MB_ICONINFORMATION = 0x00000040
	MB_SETFOREGROUND   = 0x00010000
	IDOK               = 1
	IDCANCEL           = 2

	MK_LBUTTON = 0x0001
	MK_RBUTTON = 0x0002
	MK_MBUTTON = 0x0010
	MK_SHIFT   = 0x0004
	MK_CONTROL = 0x0008

	VK_SHIFT   = 0x10
	VK_CONTROL = 0x11
	VK_MENU    = 0x12
	VK_ESCAPE  = 0x1B
	VK_RETURN  = 0x0D
	VK_SPACE   = 0x20
	VK_BACK    = 0x08
	VK_DELETE  = 0x2E
	VK_LEFT    = 0x25
	VK_RIGHT   = 0x27
)

// Rect 是 Win32 RECT（物理像素，屏幕或客户区坐标）。
type Rect struct {
	Left, Top, Right, Bottom int32
}

func (r Rect) Width() int  { return int(r.Right - r.Left) }
func (r Rect) Height() int { return int(r.Bottom - r.Top) }

// Point 是 Win32 POINT（物理像素）。
type Point struct {
	X, Y int32
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       Point
	LPrivate uint32
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     Rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

// minMaxInfo 对应 Win32 MINMAXINFO（5 个 POINT，共 40 字节）。
type minMaxInfo struct {
	PtReserved Point
	PtMaxSize  Point
	PtMaxPos   Point
	PtMinTrack Point
	PtMaxTrack Point
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor Rect
	RcWork    Rect
	DwFlags   uint32
}

// UTF16 返回以 NUL 结尾的 UTF-16 指针。
func UTF16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString(s[:0])
	}
	return p
}

// UTF16Slice 返回不含结尾 NUL 的 UTF-16 码元数组，用于 DirectWrite 文本 API。
func UTF16Slice(s string) []uint16 {
	r := syscall.StringToUTF16(s)
	return r[:len(r)-1]
}

func loword(v uintptr) int32       { return int32(uint16(v)) }
func hiword(v uintptr) int32       { return int32(uint16(v >> 16)) }
func loWordSigned(v uintptr) int32 { return int32(int16(uint16(v))) }
func hiWordSigned(v uintptr) int32 { return int32(int16(uint16(v >> 16))) }

// ComMethod 通过 COM vtable 调用第 index 个方法（0 = QueryInterface，1 = AddRef，2 = Release）。
// Windows x64 下 syscall.SyscallN 会经由 runtime 的 asmstdcall，把前 4 个参数同时装入整数寄存器
// 与 XMM0-3，因此按位传入的 float32/float64（math.Float32bits）也能正确传给浮点形参。
// addrToPtr 把从系统/COM 拿到的地址值还原为 unsafe.Pointer（经由变量中转，避免 go vet unsafeptr 误报）。
func addrToPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func ComMethod(obj uintptr, index int, args ...uintptr) uintptr {
	if obj == 0 {
		return 0
	}
	vtbl := *(*uintptr)(addrToPtr(obj))
	fn := *(*uintptr)(addrToPtr(vtbl + uintptr(index)*unsafe.Sizeof(uintptr(0))))
	// 常见调用参数不超过 10 个：全部走栈上数组，避免每次调用都 make 一个 []uintptr 造成大量堆分配/GC。
	var buf [11]uintptr
	n := len(args) + 1
	var all []uintptr
	if n <= len(buf) {
		all = buf[:n]
	} else {
		all = make([]uintptr, n)
	}
	all[0] = obj
	copy(all[1:], args)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

// ComRelease 调用 IUnknown::Release。
func ComRelease(obj *uintptr) {
	if obj == nil || *obj == 0 {
		return
	}
	ComMethod(*obj, 2)
	*obj = 0
}

// ComFailed 判断 HRESULT 是否为失败码。
func ComFailed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

// MessageBox 弹出原生消息框，返回按钮 ID。
func MessageBox(owner uintptr, text, caption string, flags uint32) int {
	t := UTF16(text)
	c := UTF16(caption)
	r, _, _ := procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), uintptr(flags))
	return int(r)
}

// GetModuleHandle 返回当前 exe 的模块句柄。
func GetModuleHandle() uintptr {
	r, _, _ := procGetModuleHandleW.Call(0)
	return r
}
