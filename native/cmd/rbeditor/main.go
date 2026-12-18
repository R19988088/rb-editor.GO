// Command rbeditor 是 RB 谱面编辑器的原生 Windows 版本入口（纯 Go，无浏览器内核）。
//
// 当前进度：P7 外壳行为 —— 新建 / 导入 .rb / 打开工程 / 保存工程 / 导出 .rb 原生文件全链路，
// 音频后台解码与波形/频谱、未保存确认、设置持久化（%AppData%\RBEditor\settings.json）。
package main

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"time"

	"rbeditor/internal/audio"
	"rbeditor/internal/render"
	"rbeditor/internal/ui"
	"rbeditor/internal/win32"
)

func main() {
	// Win32 窗口消息队列、Direct2D 单线程工厂都绑定创建它的 OS 线程，主 goroutine 必须锁定在线程上。
	runtime.LockOSThread()
	win32.EnablePerMonitorV2DPIAwareness()

	var win *win32.Window
	var r *render.Renderer
	var app *ui.App
	var eng *audio.Engine
	pendingDialog := ""
	pendingDialogTicks := 24
	// 隐藏基准：RBE_BENCH_FRAMES=N + RBE_BENCH_OUT=路径，连续绘制 N 帧后写统计并退出。
	benchN, _ := strconv.Atoi(os.Getenv("RBE_BENCH_FRAMES"))
	benchOut := os.Getenv("RBE_BENCH_OUT")
	var benchTimes []float64

	handlers := win32.Handlers{
		OnPaint: func() {
			if r == nil || app == nil {
				return
			}
			t0 := time.Now()
			if r.Begin(render.Hex(0x070a0f)) {
				app.Render()
				r.End()
			}
			if benchN > 0 {
				benchTimes = append(benchTimes, float64(time.Since(t0).Microseconds())/1000)
				if len(benchTimes) >= benchN {
					sort.Float64s(benchTimes)
					pick := func(q float64) float64 { return benchTimes[int(float64(len(benchTimes)-1)*q)] }
					sum := 0.0
					for _, v := range benchTimes {
						sum += v
					}
					msg := fmt.Sprintf("frames=%d avg=%.3fms p50=%.3fms p95=%.3fms max=%.3fms", len(benchTimes), sum/float64(len(benchTimes)), pick(0.5), pick(0.95), pick(1))
					if benchOut != "" {
						_ = os.WriteFile(benchOut, []byte(msg), 0644)
					}
					benchN = 0
					win32.PostClose(win.Handle())
				}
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
		OnMouseMove: func(x, y float32) {
			if app != nil {
				app.MouseMove(x, y)
				if win != nil {
					win.Invalidate()
				}
			}
		},
		OnMouseLeave: func() {
			if app != nil {
				app.MouseLeave()
				if win != nil {
					win.Invalidate()
				}
			}
		},
		OnMouseDown: func(button int, x, y float32, mods uint32) {
			if app != nil {
				app.MouseDown(x, y, button, mods)
				if win != nil {
					win.Invalidate()
				}
			}
		},
		OnMouseUp: func(button int, x, y float32, mods uint32) {
			if app != nil {
				app.MouseUp(x, y, button, mods)
				if win != nil {
					win.Invalidate()
				}
			}
		},
		OnMouseWheel: func(delta int, x, y float32, mods uint32) {
			if app != nil && app.Wheel(delta, x, y, mods) && win != nil {
				win.Invalidate()
			}
		},
		OnKeyDown: func(vk uint32, mods uint32) bool {
			if app != nil && app.KeyDown(vk, mods) {
				if win != nil {
					win.Invalidate()
				}
				return true
			}
			return false
		},
		OnChar: func(r rune) {
			if app != nil && app.Char(r) && win != nil {
				win.Invalidate()
			}
		},
		OnImeResult: func(text string) {
			if app != nil && app.ImeText(text) && win != nil {
				win.Invalidate()
			}
		},
		CaretRect: func() (float32, float32, float32, float32, bool) {
			if app == nil {
				return 0, 0, 0, 0, false
			}
			return app.CaretRect()
		},
		OnDropFiles: func(paths []string) {
			if app == nil {
				return
			}
			app.DropFiles(paths)
			if win != nil {
				win.Invalidate()
			}
		},
		OnTimer: func(id uintptr) {
			if pendingDialog != "" && app != nil {
				pendingDialogTicks--
				if pendingDialogTicks <= 0 {
					kind := pendingDialog
					pendingDialog = ""
					app.OpenDialog(kind)
				}
			}
			if app != nil && app.Tick() && win != nil {
				win.Invalidate()
			}
			if benchN > 0 && win != nil {
				win.Invalidate()
			}
		},
		OnClose: func() bool {
			if app == nil {
				return true
			}
			return app.ConfirmClose()
		},
		OnDestroy: func() {
			if eng != nil {
				eng.Close()
			}
			if r != nil {
				r.Close()
			}
		},
	}

	w, err := win32.NewWindow(win32.Config{
		Title:          "RB谱面编辑器",
		Width:          1440,
		Height:         900,
		MinWidth:       1000,
		MinHeight:      640,
		IconResourceID: 2,
		Handlers:       handlers,
	})
	if err != nil {
		win32.MessageBox(0, fmt.Sprintf("创建窗口失败：%v", err), "RB谱面编辑器", win32.MB_OK|win32.MB_ICONERROR)
		os.Exit(1)
	}
	win = w

	r, err = render.New(w.Handle())
	if err != nil {
		win32.MessageBox(w.Handle(), fmt.Sprintf("初始化 Direct2D 失败：%v", err), "RB谱面编辑器", win32.MB_OK|win32.MB_ICONERROR)
		w.Destroy()
		os.Exit(1)
	}
	cw, ch := w.ClientSize()
	r.Resize(cw, ch)
	app = ui.New(r)
	app.AttachWindow(w.Handle())
	app.LoadSettings()
	eng = audio.NewEngine()
	app.AttachEngine(eng)
	// 16ms 定时器：推进播放时钟、收取后台音频解码结果、维护提示条与自动保存设置。
	w.SetTimer(1, 16)
	// 支持命令行 / 文件关联：`RBEditor.exe 谱面.rb` 或 `工程.rbproj`
	for _, arg := range os.Args[1:] {
		if arg == "" || arg[0] == '-' {
			continue
		}
		if _, statErr := os.Stat(arg); statErr == nil {
			if openErr := app.OpenPath(arg); openErr != nil {
				app.ShowToast("打开失败："+openErr.Error(), true)
			}
		}
	}
	// 验收/截图用：-dialog song|cover|export，等首帧绘制完成后再打开（保证背景模糊截图有效）
	for i, arg := range os.Args[1:] {
		if arg == "-dialog" && i+2 < len(os.Args) {
			pendingDialog = os.Args[i+2]
			break
		}
	}
	w.Invalidate()

	w.Run()
}
