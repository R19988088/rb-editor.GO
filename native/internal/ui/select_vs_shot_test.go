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

// TestSelectVSShot 真实窗口截屏悠久 GMVS 准备画面（仅在设置 RBSELECT_VS_SHOT=输出目录 时运行）。
func TestSelectVSShot(t *testing.T) {
	out := os.Getenv("RBSELECT_VS_SHOT")
	if out == "" {
		t.Skip("未设置 RBSELECT_VS_SHOT")
	}
	runtime.LockOSThread()
	win32.EnablePerMonitorV2DPIAwareness()
	w, err := win32.NewWindow(win32.Config{Title: "rbvs", Width: 768, Height: 1360, MinWidth: 400, MinHeight: 400, AspectW: 768, AspectH: 1360})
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
	s.songs = []selectSong{{Path: `demo.rb`, Kind: "rb", Title: "カラフル ミニッツ", Artist: "Qrispy Joybox feat.mao", Bpm: 152, Has: [4]bool{true, true, true, false}, Levels: [4]float64{4, 7, 10, 0}, curDiff: 2}}
	s.order = []int{0}
	s.sel = 0
	s.youName, s.youShop, s.youLevel = "Recaca", "東京・新宿", 42
	s.rivalName, s.rivalShop, s.rivalLevel = "CPU Lv.15", "CPU", 15
	s.youRank, s.rivalRank = 13, 12
	a.selectOpenVS()
	s.vsTimeLeft = 12 // 与参考截图一致显示 12
	for i := 0; i < 20; i++ {
		a.Tick()
	}
	for i := 0; i < 3; i++ {
		if r.Begin(render.Hex(0x070a0f)) {
			a.Render()
			r.End()
		}
		time.Sleep(120 * time.Millisecond)
	}
	rgba, cw, ch, ok := win32.CaptureClientRGBA(a.hwnd)
	if !ok {
		t.Fatalf("capture failed")
	}
	img := image.NewRGBA(image.Rect(0, 0, cw, ch))
	copy(img.Pix, rgba)
	f, err := os.Create(filepath.Join(out, "vs.png"))
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, img)
	f.Close()
	t.Logf("shot 768x1360 -> %dx%d", cw, ch)

	// 附加：关闭 VS 后截选曲界面（核对 v3.69 信息条常驻流派切换条）。
	s.vsOpen = false
	s.vsTimeLeft = 0
	s.genreOpen = false
	for i := 0; i < 3; i++ {
		if r.Begin(render.Hex(0x070a0f)) {
			a.Render()
			r.End()
		}
		time.Sleep(100 * time.Millisecond)
	}
	if rgbaSel, cwSel, chSel, okSel := win32.CaptureClientRGBA(a.hwnd); okSel {
		imgSel := image.NewRGBA(image.Rect(0, 0, cwSel, chSel))
		copy(imgSel.Pix, rgbaSel)
		if fSel, err := os.Create(filepath.Join(out, "select.png")); err == nil {
			png.Encode(fSel, imgSel)
			fSel.Close()
		}
	}

	// 附加：切到「流派顺」排序，核对官方底栏：筛选在左、排序在中、右侧 7 个彩色 jump_bt_genre 跳转键，
	// 信息条恢复原版提示对话（v3.75）。
	s.sortMode = 3
	s.rebuildOrder("")
	for i := 0; i < 5; i++ {
		a.Tick()
		if r.Begin(render.Hex(0x070a0f)) {
			a.Render()
			r.End()
		}
		time.Sleep(120 * time.Millisecond)
	}
	if rgba3, cw3, ch3, ok3 := win32.CaptureClientRGBA(a.hwnd); ok3 {
		img3 := image.NewRGBA(image.Rect(0, 0, cw3, ch3))
		copy(img3.Pix, rgba3)
		if f3, err := os.Create(filepath.Join(out, "genre_sort.png")); err == nil {
			png.Encode(f3, img3)
			f3.Close()
		}
	}

	// 附加：打开 shibori 筛选弹层，核对新几何与流派中文按钮（00..05 _clean + 中文宋体）。
	s.genreOpen = true
	s.genreAnim = 1
	s.hoverFilterKind = selectFilterKindGenre
	s.hoverFilterIdx = 4
	for i := 0; i < 5; i++ {
		a.Tick()
		if r.Begin(render.Hex(0x070a0f)) {
			a.Render()
			r.End()
		}
		time.Sleep(120 * time.Millisecond)
	}
	rgba2, cw2, ch2, ok2 := win32.CaptureClientRGBA(a.hwnd)
	if ok2 {
		img2 := image.NewRGBA(image.Rect(0, 0, cw2, ch2))
		copy(img2.Pix, rgba2)
		f2, _ := os.Create(filepath.Join(out, "filter.png"))
		if f2 != nil {
			png.Encode(f2, img2)
			f2.Close()
		}
	}
}
