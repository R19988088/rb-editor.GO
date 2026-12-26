// Package platform 隔离 UI 层与宿主窗口/系统服务的平台差异。
// Windows 桌面实现委托给 internal/win32；其余平台（SDL3 桌面/Android/iOS）使用
// 可替换的宿主动作回调或安全占位实现，保证 internal/ui 可跨平台编译。
package platform

// 键盘虚拟键码（与既有 Win32 VK 约定保持一致，SDL 事件层负责映射到这套值）。
const (
	VKEscape = 0x1B
	VKReturn = 0x0D
	VKLeft   = 0x25
	VKRight  = 0x27
)

// 鼠标修饰键位掩码。
const (
	ModShift   = 0x0004
	ModControl = 0x0008
)

// 消息框按钮/图标/返回值常量（沿用 Win32 MessageBox 语义）。
const (
	MBOK            = 0x00000000
	MBOKCancel      = 0x00000001
	MBIconError     = 0x00000010
	MBIconWarning   = 0x00000030
	MBSetForeground = 0x00010000
	IDOK            = 1
)

// HostHooks 允许宿主（如 SDL3 入口/移动端）接管文件对话框、剪贴板与屏幕捕获。
type HostHooks struct {
	OpenFileDialog    func(owner uintptr, title string, filters [][2]string, initialDir string) (string, bool)
	SaveFileDialog    func(owner uintptr, title string, filters [][2]string, defName, defExt, initialDir string) (string, bool)
	PickFolderDialog  func(owner uintptr, title, initialDir string) (string, bool)
	CaptureClientRGBA func(hwnd uintptr) (rgba []byte, w, h int, ok bool)
	WindowDPI         func(hwnd uintptr) uint32
	ClipboardText     func() string
	SetClipboardText  func(string) bool
	MessageBox        func(owner uintptr, text, caption string, flags uint32) int
	OpenURL           func(url string) bool
}

// SetHostHooks 覆盖宿主平台动作（传 nil 项表示保持当前实现）。
func SetHostHooks(h HostHooks) {
	if h.OpenFileDialog != nil {
		OpenFileDialog = h.OpenFileDialog
	}
	if h.SaveFileDialog != nil {
		SaveFileDialog = h.SaveFileDialog
	}
	if h.PickFolderDialog != nil {
		PickFolderDialog = h.PickFolderDialog
	}
	if h.CaptureClientRGBA != nil {
		CaptureClientRGBA = h.CaptureClientRGBA
	}
	if h.WindowDPI != nil {
		WindowDPI = h.WindowDPI
	}
	if h.ClipboardText != nil {
		ClipboardText = h.ClipboardText
	}
	if h.SetClipboardText != nil {
		SetClipboardText = h.SetClipboardText
	}
	if h.MessageBox != nil {
		MessageBox = h.MessageBox
	}
	if h.OpenURL != nil {
		OpenURL = h.OpenURL
	}
}

// 平台服务入口；由 platform_<os>.go 的 init 赋值。
var (
	OpenFileDialog    func(owner uintptr, title string, filters [][2]string, initialDir string) (string, bool)
	SaveFileDialog    func(owner uintptr, title string, filters [][2]string, defName, defExt, initialDir string) (string, bool)
	PickFolderDialog  func(owner uintptr, title, initialDir string) (string, bool)
	CaptureClientRGBA func(hwnd uintptr) (rgba []byte, w, h int, ok bool)
	WindowDPI         func(hwnd uintptr) uint32
	ClipboardText     func() string
	SetClipboardText  func(string) bool
	MessageBox        func(owner uintptr, text, caption string, flags uint32) int
	OpenURL           func(url string) bool
)
