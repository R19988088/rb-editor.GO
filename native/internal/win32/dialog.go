//go:build windows

package win32

import (
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// 通用文件对话框（comdlg32.dll GetOpenFileNameW / GetSaveFileNameW）。
// 纯 Win32 原生对话框，不依赖任何浏览器内核。

var (
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")
	procCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
)

const (
	ofnReadOnly        = 0x00000001
	ofnOverwritePrompt = 0x00000002
	ofnHideReadOnly    = 0x00000004
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnNoReadOnlyRet   = 0x00008000
	ofnExplorer        = 0x00080000
)

// openFileNameW 对应 Win32 OPENFILENAMEW（x64 自然对齐布局与 SDK 一致）。
type openFileNameW struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LpCustData        uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        unsafe.Pointer
	DwReserved        uint32
	FlagsEx           uint32
}

// utf16z 返回以 NUL 结尾的 UTF-16 切片（允许文本自身带分隔符时由调用方处理）。
func utf16z(s string) []uint16 {
	r := utf16.Encode([]rune(s))
	return append(r, 0)
}

// buildFilter 构造 OPENFILENAMEW 要求的双 NUL 结尾过滤器：
// 显示名\0模式\0显示名\0模式\0\0
func buildFilter(filters [][2]string) []uint16 {
	var out []uint16
	for _, f := range filters {
		out = append(out, utf16.Encode([]rune(f[0]))...)
		out = append(out, 0)
		out = append(out, utf16.Encode([]rune(f[1]))...)
		out = append(out, 0)
	}
	if len(out) == 0 {
		out = append(out, utf16.Encode([]rune("所有文件 (*.*)"))...)
		out = append(out, 0)
		out = append(out, utf16.Encode([]rune("*.*"))...)
		out = append(out, 0)
	}
	out = append(out, 0)
	return out
}

// OpenFileDialog 弹出原生「打开」对话框。filters 为 [显示名, 通配符] 列表。
// 返回选中路径；用户取消返回 ("", false)。
func OpenFileDialog(owner uintptr, title string, filters [][2]string, initialDir string) (string, bool) {
	return fileDialog(false, owner, title, filters, initialDir, "")
}

// SaveFileDialog 弹出原生「另存为」对话框。defName 为默认文件名，defExt 为默认扩展名（不含点）。
// 返回目标路径；用户取消返回 ("", false)。
func SaveFileDialog(owner uintptr, title string, filters [][2]string, defName, defExt, initialDir string) (string, bool) {
	return fileDialog(true, owner, title, filters, initialDir, defName, defExt)
}

func fileDialog(save bool, owner uintptr, title string, filters [][2]string, initialDir string, extra ...string) (string, bool) {
	const maxPath = 4096
	buf := make([]uint16, maxPath)
	if save && len(extra) > 0 && extra[0] != "" {
		for i, u := range utf16.Encode([]rune(extra[0])) {
			if i < maxPath-1 {
				buf[i] = u
			}
		}
	}
	filterBuf := buildFilter(filters)
	titleBuf := utf16z(title)
	var dirBuf []uint16
	if initialDir != "" {
		dirBuf = utf16z(initialDir)
	}
	var defExtBuf []uint16
	if save && len(extra) > 1 && extra[1] != "" {
		defExtBuf = utf16z(extra[1])
	}

	var ofn openFileNameW
	ofn.LStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.HwndOwner = owner
	ofn.LpstrFilter = &filterBuf[0]
	ofn.NFilterIndex = 1
	ofn.LpstrFile = &buf[0]
	ofn.NMaxFile = maxPath
	if len(titleBuf) > 0 {
		ofn.LpstrTitle = &titleBuf[0]
	}
	if len(dirBuf) > 0 {
		ofn.LpstrInitialDir = &dirBuf[0]
	}
	if len(defExtBuf) > 0 {
		ofn.LpstrDefExt = &defExtBuf[0]
	}
	flags := uint32(ofnExplorer | ofnHideReadOnly | ofnNoChangeDir | ofnPathMustExist)
	if save {
		flags |= ofnOverwritePrompt | ofnNoReadOnlyRet
		if len(defExtBuf) > 0 {
			// 自动补扩展名
		}
	} else {
		flags |= ofnFileMustExist
	}
	ofn.Flags = flags

	var r uintptr
	if save {
		r, _, _ = procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	} else {
		r, _, _ = procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	}
	runtime.KeepAlive(buf)
	runtime.KeepAlive(filterBuf)
	runtime.KeepAlive(titleBuf)
	runtime.KeepAlive(dirBuf)
	runtime.KeepAlive(defExtBuf)
	runtime.KeepAlive(&ofn)
	if r == 0 {
		return "", false
	}
	return strings.TrimRight(syscall.UTF16ToString(buf), "\x00"), true
}
