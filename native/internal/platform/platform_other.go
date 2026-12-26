//go:build !windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

var nonWinClipboard string

func init() {
	OpenFileDialog = func(owner uintptr, title string, filters [][2]string, initialDir string) (string, bool) {
		return "", false
	}
	SaveFileDialog = func(owner uintptr, title string, filters [][2]string, defName, defExt, initialDir string) (string, bool) {
		return "", false
	}
	PickFolderDialog = func(owner uintptr, title, initialDir string) (string, bool) {
		return "", false
	}
	CaptureClientRGBA = func(hwnd uintptr) ([]byte, int, int, bool) {
		return nil, 0, 0, false
	}
	WindowDPI = func(hwnd uintptr) uint32 { return 96 }
	ClipboardText = func() string { return nonWinClipboard }
	SetClipboardText = func(s string) bool {
		nonWinClipboard = s
		return true
	}
	MessageBox = func(owner uintptr, text, caption string, flags uint32) int {
		fmt.Fprintf(os.Stderr, "[%s] %s\n", caption, text)
		return IDOK
	}
	OpenURL = func(url string) bool {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", url)
		case "linux":
			cmd = exec.Command("xdg-open", url)
		default:
			return false
		}
		return cmd.Start() == nil
	}
}
