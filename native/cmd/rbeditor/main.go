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
	// 演奏模式按 8ms 定时器出帧；Windows 默认 15.625ms 定时器粒度会让帧间隔在 15/31ms 间抖动。
	win32.TimeBeginPeriod(1)
	defer win32.TimeEndPeriod(1)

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
	// -play 直接进入独立「游戏窗口」（编辑器「选曲」按钮另起进程用），锁定官方 768×1360 纵向比例；
	// 其余普通启动（双击 exe）先弹出 v3.74 模式选择小窗：演奏模式 → 游戏窗口选曲；编辑模式 → 编辑器窗口。
	editorMode := false
	forcePlay := false
	for _, arg := range os.Args[1:] {
		if arg == "-play" {
			forcePlay = true
			continue
		}
		if arg == "-dialog" {
			editorMode = true
			continue
		}
		if arg != "" && arg[0] != '-' {
			if _, statErr := os.Stat(arg); statErr == nil {
				editorMode = true
			}
		}
	}
	if !editorMode && !forcePlay && benchN == 0 {
		switch runLauncher() {
		case -1:
			return
		case 1:
			editorMode = true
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
	// 启动早期后台预载游戏皮肤图集，避免演奏模式首次用到经典皮肤元素时同步解码造成卡顿。
	app.PreloadGameSkins()
	// 8ms 定时器：推进播放时钟（选曲/演奏/特效动画按 60fps 出帧）、维护提示条与自动保存设置。
	w.SetTimer(1, 8)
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
	// v3.66：默认进入选曲模式（仅游戏窗口；启动器选择「编辑模式」时进入编辑器空白工作区）。
	if !openedFromArg && pendingDialog == "" && benchN == 0 && !editorMode {
		app.EnableStandaloneGameWindow()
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

// runLauncher 显示 v3.74 启动模式选择小窗：0=演奏模式，1=编辑模式，-1=用户直接关闭。
// 窗口失败时返回 0（退回默认演奏模式），不让用户卡在启动阶段。
func runLauncher() int {
	choice := -1 // 用户直接关窗口时保持 -1（退出程序），只有点选按钮/Enter 才写 0/1
	hover := -1
	var lwin *win32.Window
	var lr *render.Renderer
	handlers := win32.Handlers{
		OnPaint: func() {
			if lr == nil {
				return
			}
			if lr.Begin(render.Hex(0x080d1e)) {
				ui.DrawLauncher(lr, hover)
				lr.End()
			}
		},
		OnResize: func(pw, ph int) {
			if lr != nil {
				lr.Resize(pw, ph)
				if lwin != nil {
					lwin.Invalidate()
				}
			}
		},
		OnDpiChanged: func(dpi uint32) {
			if lr != nil && lwin != nil {
				lr.SetDPI(float32(dpi))
				lr.Resize(lwin.ClientSize())
				lwin.Invalidate()
			}
		},
		OnMouseMove: func(x, y float32) {
			if lr == nil {
				return
			}
			w, h := lr.Size()
			n := ui.LauncherHit(x, y, w, h)
			if n != hover {
				hover = n
				if lwin != nil {
					lwin.Invalidate()
				}
			}
		},
		OnMouseLeave: func() {
			if hover != -1 {
				hover = -1
				if lwin != nil {
					lwin.Invalidate()
				}
			}
		},
		OnMouseDown: func(button int, x, y float32, mods uint32) {
			if button != 0 || lr == nil || lwin == nil {
				return
			}
			w, h := lr.Size()
			if n := ui.LauncherHit(x, y, w, h); n >= 0 {
				choice = n
				win32.PostClose(lwin.Handle())
			}
		},
		OnKeyDown: func(vk uint32, mods uint32) bool {
			switch vk {
			case 0x0D: // Enter → 演奏模式
				choice = 0
				if lwin != nil {
					win32.PostClose(lwin.Handle())
				}
				return true
			case 0x1B: // Esc → 关闭启动器
				choice = -1
				if lwin != nil {
					win32.PostClose(lwin.Handle())
				}
				return true
			}
			return false
		},
		OnClose: func() bool { return true },
		OnDestroy: func() {
			if lr != nil {
				lr.Close()
				lr = nil
			}
		},
	}
	w, err := win32.NewWindow(win32.Config{
		Title:          "RBEditor — 选择启动模式",
		Width:          460,
		Height:         355,
		MinWidth:       400,
		MinHeight:      300,
		IconResourceID: 2,
		Handlers:       handlers,
	})
	if err != nil {
		return 0
	}
	lwin = w
	r, err := render.New(w.Handle())
	if err != nil {
		w.Destroy()
		return 0
	}
	lr = r
	cw, ch := w.ClientSize()
	lr.Resize(cw, ch)
	w.Run()
	return choice
}
