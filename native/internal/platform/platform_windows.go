//go:build windows

package platform

import (
	"syscall"
	"unsafe"

	"rbeditor/internal/win32"
)

var procShellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

func init() {
	OpenFileDialog = func(owner uintptr, title string, filters [][2]string, initialDir string) (string, bool) {
		return win32.OpenFileDialog(owner, title, filters, initialDir)
	}
	SaveFileDialog = func(owner uintptr, title string, filters [][2]string, defName, defExt, initialDir string) (string, bool) {
		return win32.SaveFileDialog(owner, title, filters, defName, defExt, initialDir)
	}
	PickFolderDialog = win32.PickFolderDialog
	CaptureClientRGBA = win32.CaptureClientRGBA
	WindowDPI = win32.WindowDPI
	ClipboardText = win32.ClipboardText
	SetClipboardText = win32.SetClipboardText
	MessageBox = win32.MessageBox
	OpenURL = func(url string) bool {
		verb, _ := syscall.UTF16PtrFromString("open")
		file, _ := syscall.UTF16PtrFromString(url)
		r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, 1)
		return r > 32
	}
}
