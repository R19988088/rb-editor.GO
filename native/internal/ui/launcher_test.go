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

// v3.74：启动弹窗几何与命中回归——两枚按钮在常见客户区尺寸下都必须完整落在窗口内、互不重叠。
func TestLauncherLayout(t *testing.T) {
	for _, sz := range [][2]float32{{424, 291}, {400, 280}, {520, 360}, {768, 520}} {
		w, h := sz[0], sz[1]
		rs := launcherLayout(w, h)
		for i, r := range rs {
			if r.L < 0 || r.T < 0 || r.R > w || r.B > h {
				t.Fatalf("%v 按钮 %d 越界: %+v", sz, i, r)
			}
			if r.R-r.L < 200 || r.B-r.T != launcherBtnH {
				t.Fatalf("%v 按钮 %d 尺寸异常: %+v", sz, i, r)
			}
		}
		if rs[1].T < rs[0].B+launcherBtnGap-0.01 {
			t.Fatalf("%v 两按钮重叠: %+v %+v", sz, rs[0], rs[1])
		}
		cx := (rs[0].L + rs[0].R) / 2
		if got := LauncherHit(cx, (rs[0].T+rs[0].B)/2, w, h); got != 0 {
			t.Fatalf("%v 演奏按钮命中=%d", sz, got)
		}
		if got := LauncherHit(cx, (rs[1].T+rs[1].B)/2, w, h); got != 1 {
			t.Fatalf("%v 编辑按钮命中=%d", sz, got)
		}
		if got := LauncherHit(4, 4, w, h); got != -1 {
			t.Fatalf("%v 空白处不应命中: %d", sz, got)
		}
	}
}

// TestLauncherShot 真实窗口截屏启动弹窗（仅在设置 RBLAUNCHER_SHOT=输出目录 时运行）。
func TestLauncherShot(t *testing.T) {
	out := os.Getenv("RBLAUNCHER_SHOT")
	if out == "" {
		t.Skip("未设置 RBLAUNCHER_SHOT")
	}
	runtime.LockOSThread()
	win32.EnablePerMonitorV2DPIAwareness()
	w, err := win32.NewWindow(win32.Config{Title: "rb-launcher-shot", Width: 460, Height: 355, MinWidth: 400, MinHeight: 300})
	if err != nil {
		t.Fatalf("NewWindow: %v", err)
	}
	r, err := render.New(w.Handle())
	if err != nil {
		w.Destroy()
		t.Fatalf("render.New: %v", err)
	}
	defer func() { r.Close(); w.Destroy() }()
	r.Resize(w.ClientSize())
	for i := 0; i < 3; i++ {
		if r.Begin(render.Hex(0x080d1e)) {
			DrawLauncher(r, 0)
			r.End()
		}
		time.Sleep(100 * time.Millisecond)
	}
	rgba, cw, ch, ok := win32.CaptureClientRGBA(w.Handle())
	if !ok {
		t.Fatalf("capture failed")
	}
	img := image.NewRGBA(image.Rect(0, 0, cw, ch))
	copy(img.Pix, rgba)
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(out, "launcher.png"))
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, img)
	f.Close()
	t.Logf("launcher shot -> %dx%d", cw, ch)
}
