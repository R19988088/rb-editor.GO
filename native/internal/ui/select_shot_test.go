package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

// TestSelectScreenShot 真实窗口渲染截屏（仅在设置 RBSELECT_SHOT=输出目录 时运行），用于目视验收原版布局。
func TestSelectScreenShot(t *testing.T) {
	out := os.Getenv("RBSELECT_SHOT")
	if out == "" {
		t.Skip("未设置 RBSELECT_SHOT")
	}
	runtime.LockOSThread()
	win32.EnablePerMonitorV2DPIAwareness()
	w, err := win32.NewWindow(win32.Config{Title: "rbsel", Width: 860, Height: 1460, MinWidth: 400, MinHeight: 400})
	if err != nil {
		t.Fatalf("NewWindow: %v", err)
	}
	r, err := render.New(w.Handle())
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	r.Resize(w.ClientSize())
	t.Cleanup(func() { r.Close(); w.Destroy() })
	a := New(r)
	a.AttachWindow(w.Handle())
	a.openSelectScreen()
	s := a.selectUI
	s.root = `C:\Users\画画的\AppData\Local\Temp\rbsel_demo`
	s.recursive = false
	s.filter = -1
	// 显示扫描中状态一帧
	a.Render()
	a.startSelectScan()
	shot := func(name string) {
		a.Render()
		rgba, w, h, ok := win32.CaptureClientRGBA(a.hwnd)
		if !ok {
			t.Fatalf("capture failed")
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		copy(img.Pix, rgba)
		f, err := os.Create(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, img)
		f.Close()
		t.Logf("shot %s %dx%d", name, w, h)
	}
	deadline := time.Now().Add(15 * time.Second)
	for s.scanning && time.Now().Before(deadline) {
		a.selectTick()
		time.Sleep(10 * time.Millisecond)
	}
	for i := 0; i < 8; i++ {
		a.selectTick()
	}
	t.Logf("songs=%d order=%d scanned=%d failed=%d", len(s.songs), len(s.order), s.scanned, s.failed)
	if len(s.order) == 0 {
		t.Fatalf("扫描结果为空")
	}
	shot("select_grid.png")
	// 展开封面菜单（等动画）
	a.selectOpenCoverMenu()
	for i := 0; i < 12; i++ {
		a.selectTick()
	}
	shot("select_cover_menu.png")
	// 切换排序+筛选（中段）
	s.coverOpen = false
	s.coverAnim = 0
	a.selectCycleSort()
	a.selectCycleSort()
	shot("select_sorted.png")
}