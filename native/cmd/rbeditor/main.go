// Command rbeditor 是 RB 谱面编辑器的原生 Windows 版本入口（纯 Go，无浏览器内核）。
//
// 当前进度：P7 外壳行为 —— 新建 / 导入 .rb / 打开工程 / 保存工程 / 导出 .rb 原生文件全链路，
// 音频后台解码与波形/频谱、未保存确认、设置持久化（%AppData%\RBEditor\settings.json）。
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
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
	benchPlay := os.Getenv("RBE_BENCH_PLAY") != ""
	benchPlayStarted := false
	benchPlayFrame := -1
	profPath := os.Getenv("RBE_CPU_PROFILE")
	if profPath != "" {
		if pf, err := os.Create(profPath); err == nil {
			_ = pprof.StartCPUProfile(pf)
			defer func() {
				pprof.StopCPUProfile()
				_ = pf.Close()
			}()
		}
	}
	var benchTimes []float64

	handlers := win32.Handlers{
		OnPaint: func() {
			if r == nil || app == nil {
				return
			}
			if benchN > 0 && benchPlay && !benchPlayStarted && app.State.HasAudio {
				app.KeyDown(0x20, 0) // 空格播放：测试真实播放+滚动时波形块重建的帧耗时
				benchPlayStarted = true
				benchPlayFrame = len(benchTimes)
			}
			t0 := time.Now()
			if r.Begin(render.Hex(0x070a0f)) {
				app.Render()
				r.End()
			}
			if benchN > 0 {
				benchTimes = append(benchTimes, float64(time.Since(t0).Microseconds())/1000)
				if len(benchTimes) >= benchN {
					raw := append([]float64(nil), benchTimes...)
					sorted := append([]float64(nil), raw...)
					sort.Float64s(sorted)
					pick := func(a []float64, q float64) float64 { return a[int(float64(len(a)-1)*q)] }
					sum := 0.0
					for _, v := range raw {
						sum += v
					}
					mod := fmt.Sprintf("frames=%d avg=%.3fms p50=%.3fms p95=%.3fms max=%.3fms", len(raw), sum/float64(len(raw)), pick(sorted, 0.5), pick(sorted, 0.95), pick(sorted, 1))
					// 排除首帧（首次上传皮肤位图/建默认布局）后的稳态帧，检查滚动/播放中是否还有卡顿尖峰。
					if len(raw) > 1 {
						warm := append([]float64(nil), raw[1:]...)
						sort.Float64s(warm)
						over25 := 0
						slow := ""
						for i, v := range raw {
							if v > 25 {
								over25++
								if i > 0 {
									slow += fmt.Sprintf(" #%d=%.1fms", i, v)
								}
							}
						}
						mod += fmt.Sprintf(" warmP95=%.3fms maxWarm=%.3fms over25ms=%d playFrame=%d warmSlow:%s", pick(warm, 0.95), warm[len(warm)-1], over25, benchPlayFrame, slow)
					}
					if benchOut != "" {
						_ = os.WriteFile(benchOut, []byte(mod), 0644)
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

	// v3.67：窗口模式由启动参数决定——带谱面/工程文件或 -dialog（编辑器验收）用编辑器横向窗口；
	// 否则（默认）进入独立「游戏窗口」：锁定官方 768×1360（48:85）纵向比例，编辑谱面另起新进程。
	editorMode := false
	for _, arg := range os.Args[1:] {
		if arg == "-dialog" {
			editorMode = true
			break
		}
		if arg != "" && arg[0] != '-' {
			if _, statErr := os.Stat(arg); statErr == nil {
				editorMode = true
				break
			}
		}
	}
	diffArg := -1
	for i := 1; i+1 < len(os.Args); i++ {
		if os.Args[i] == "-diff" {
			if n, convErr := strconv.Atoi(os.Args[i+1]); convErr == nil {
				diffArg = n
			}
			break
		}
	}

	winCfg := win32.Config{
		Title:          "RB谱面编辑器",
		Width:          1440,
		Height:         900,
		MinWidth:       1000,
		MinHeight:      640,
		IconResourceID: 2,
		Handlers:       handlers,
	}
	if !editorMode {
		winCfg = win32.Config{
			Title:          "RBEditor — 悠久演奏",
			Width:          768,
			Height:         1360,
			MinWidth:       360,
			MinHeight:      638,
			AspectW:        48,
			AspectH:        85,
			IconResourceID: 2,
			Handlers:       handlers,
		}
	}
	w, err := win32.NewWindow(winCfg)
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
	openedFromArg := false
	for _, arg := range os.Args[1:] {
		if arg == "" || arg[0] == '-' {
			continue
		}
		if _, statErr := os.Stat(arg); statErr == nil {
			openedFromArg = true
			if openErr := app.OpenEditorTarget(arg, diffArg); openErr != nil {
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
	// v3.66：默认进入选曲模式（未通过命令行指定谱面/工程、也无 -dialog 与性能基准时）。
	if !openedFromArg && pendingDialog == "" && benchN == 0 {
		if !editorMode {
			app.EnableStandaloneGameWindow()
		}
		app.OpenSelectHome()
	}
	// v3.67：宿主回调——编辑器「选曲」另起独立游戏窗口；游戏窗口选曲按 Esc 直接关闭窗口。
	app.SetHostCallbacks(
		ui.SpawnGameWindowProcess,
		func() { win32.PostClose(w.HWND) },
	)
	w.Invalidate()

	w.Run()
}
