// Command wavepreview 用于视觉验证“波形/频谱曲线扩展到整个谱面区域”：
// 使用与正式程序相同的 ui.App 渲染路径，仅注入合成的波形包络与频谱色。
// 运行（配合 parity/tools/capture-client.ps1 截图）：
//
//	go run ./parity/p5/wavepreview
package main

import (
	"math"
	"os"
	"runtime"
	"time"

	"rbeditor/internal/chart"
	"rbeditor/internal/render"
	"rbeditor/internal/ui"
	"rbeditor/internal/win32"
)

func main() {
	runtime.LockOSThread()
	win32.EnablePerMonitorV2DPIAwareness()

	var win *win32.Window
	var r *render.Renderer
	var app *ui.App

	handlers := win32.Handlers{
		OnPaint: func() {
			if r == nil || app == nil {
				return
			}
			if r.Begin(render.Hex(0x070a0f)) {
				app.Render()
				r.End()
			}
		},
		OnResize: func(pw, ph int) {
			if r != nil {
				r.Resize(pw, ph)
				if win != nil {
					win.Invalidate()
				}
			}
		},
		OnDpiChanged: func(dpi uint32) {
			if r != nil && win != nil {
				r.SetDPI(float32(dpi))
				r.Resize(win.ClientSize())
				win.Invalidate()
			}
		},
		OnDestroy: func() {
			if r != nil {
				r.Close()
			}
		},
	}

	w, err := win32.NewWindow(win32.Config{Title: "RB波形预览", Width: 1440, Height: 900, MinWidth: 1000, MinHeight: 640, Handlers: handlers})
	if err != nil {
		win32.MessageBox(0, "创建窗口失败", "RB波形预览", win32.MB_OK|win32.MB_ICONERROR)
		os.Exit(1)
	}
	win = w
	r, err = render.New(w.Handle())
	if err != nil {
		os.Exit(1)
	}
	r.Resize(w.ClientSize())
	app = ui.New(r)
	chart.SetZoom(1)

	// 合成 12 秒、每 10ms 一桶的波形包络
	const dur = 12.0
	const buckets = 1200
	data := make([]float64, buckets*2)
	for i := 0; i < buckets; i++ {
		t := float64(i) * 0.01
		beat := 0.30 + 0.70*math.Pow(math.Abs(math.Sin(t*3.4)), 1.6)
		mod := 0.65 + 0.35*math.Sin(t*1.3+0.4)
		env := beat * mod
		if t < 0.25 {
			env *= t / 0.25
		}
		lo := -env * (0.55 + 0.45*math.Abs(math.Sin(t*41.7+0.8)))
		hi := env * (0.55 + 0.45*math.Abs(math.Sin(t*37.1+2.1)))
		data[2*i] = lo
		data[2*i+1] = hi
	}
	app.State.Duration = dur
	app.State.Waveform = &ui.Waveform{Duration: dur, Data: data}
	frames := 120
	cols := make([]int, frames*3)
	for f := 0; f < frames; f++ {
		// 饱和的彩虹频谱色（模拟音频分析输出的高饱和 RGB）
		h := float64(f) / float64(frames) * 3.0
		h -= math.Floor(h)
		i := int(h * 6)
		fr := h*6 - float64(i)
		var r, g, b float64
		switch i {
		case 0:
			r, g, b = 1, fr, 0
		case 1:
			r, g, b = 1-fr, 1, 0
		case 2:
			r, g, b = 0, 1, fr
		case 3:
			r, g, b = 0, 1-fr, 1
		case 4:
			r, g, b = fr, 0, 1
		default:
			r, g, b = 1, 0, 1-fr
		}
		cols[f*3] = int(r * 235)
		cols[f*3+1] = int(g * 235)
		cols[f*3+2] = int(b * 235)
	}
	app.State.Spectrum = &ui.BandAnalysis{Duration: dur, Frames: frames, HopSeconds: 0.1, Color: cols}
	// 固定视口时间，保证截图稳定
	app.State.Now = 0
	w.Invalidate()

	go func() {
		time.Sleep(120 * time.Millisecond)
		w.Invalidate()
	}()
	w.Run()
}