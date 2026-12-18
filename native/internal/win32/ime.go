//go:build windows

package win32

import (
	"syscall"
	"unsafe"
)

// IME（输入法）支持：自绘输入控件需要把候选窗/组字窗定位到文本光标处，并取回上屏文本。
var (
	imm32 = syscall.NewLazyDLL("imm32.dll")

	procImmGetContext            = imm32.NewProc("ImmGetContext")
	procImmReleaseContext        = imm32.NewProc("ImmReleaseContext")
	procImmSetCompositionWindow  = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow    = imm32.NewProc("ImmSetCandidateWindow")
	procImmGetCompositionStringW = imm32.NewProc("ImmGetCompositionStringW")
)

// 输入法相关常量
const (
	WM_IME_SETCONTEXT      = 0x0281
	WM_IME_NOTIFY          = 0x0282
	WM_IME_STARTCOMPOSITION = 0x010D
	WM_IME_ENDCOMPOSITION  = 0x010E
	WM_IME_COMPOSITION     = 0x010F

	ISC_SHOWUICOMPOSITIONWINDOW = 0x80000000

	CFS_POINT        = 0x0002
	CFS_CANDIDATEPOS = 0x0040

	GCS_RESULTSTR = 0x0800
)

// compositionForm 对应 Win32 COMPOSITIONFORM。
type compositionForm struct {
	Style        uint32
	CurrentPos   Point
	Area         Rect
}

// candidateForm 对应 Win32 CANDIDATEFORM。
type candidateForm struct {
	Index      uint32
	Style      uint32
	CurrentPos Point
	Area       Rect
}

// SetImeCaret 把输入法的组字窗与候选窗移到客户区坐标 (x, y)（物理像素）。
func SetImeCaret(hwnd uintptr, x, y int32) {
	if hwnd == 0 {
		return
	}
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return
	}
	defer procImmReleaseContext.Call(hwnd, himc)
	cf := compositionForm{Style: CFS_POINT, CurrentPos: Point{X: x, Y: y}}
	procImmSetCompositionWindow.Call(himc, uintptr(unsafe.Pointer(&cf)))
	// 候选窗默认索引 0；位置取同一坐标（不改变候选窗样式）
	cand := candidateForm{Index: 0, Style: CFS_CANDIDATEPOS, CurrentPos: Point{X: x, Y: y + 8}}
	procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&cand)))
}

// ImeResultString 取出本次 WM_IME_COMPOSITION 已上屏的文本（GCS_RESULTSTR）。
// 需要在 WM_IME_COMPOSITION 的同一消息处理里调用。
func ImeResultString(hwnd uintptr) string {
	himc, _, _ := procImmGetContext.Call(hwnd)
	if himc == 0 {
		return ""
	}
	defer procImmReleaseContext.Call(hwnd, himc)
	n, _, _ := procImmGetCompositionStringW.Call(himc, GCS_RESULTSTR, 0, 0)
	if int32(n) <= 0 {
		return ""
	}
	buf := make([]uint16, int32(n)/2)
	procImmGetCompositionStringW.Call(himc, GCS_RESULTSTR, uintptr(unsafe.Pointer(&buf[0])), n)
	return syscall.UTF16ToString(buf)
}