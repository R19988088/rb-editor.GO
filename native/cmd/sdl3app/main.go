// Command sdl3app 是 SDL3 跨平台渲染后端的验证与过渡入口：
// 用统一的 render.Backend 接口驱动真实 ui.App（选曲/编辑器/演奏）或启动弹窗，
// 支持多帧运行、截图和帧时间统计，用于阶段 1 的视觉/性能回归。
package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"rbeditor/internal/audio"
	"rbeditor/internal/platform"
	"rbeditor/internal/render"
	sdl3r "rbeditor/internal/render/sdl3"
	"rbeditor/internal/ui"
)

const (
	mkShift   = 0x0004
	mkControl = 0x0008
)

const androidFallbackSongDir = "/storage/emulated/0/Android/data/com.rbeditor.sdl/files/rb"

func androidDirReadable(d string) bool {
	st, err := os.Stat(d)
	if err != nil || !st.IsDir() {
		return false
	}
	f, err := os.Open(d)
	if err != nil {
		return false
	}
	_, rerr := f.Readdirnames(1)
	_ = f.Close()
	return rerr == nil || rerr == io.EOF
}

// androidPickSongDir 依次探测可读曲库目录，全部不可读时创建应用外部回退目录。
func androidPickSongDir() string {
	candidates := []string{"/sdcard/rb", "/storage/emulated/0/rb", androidFallbackSongDir}
	for _, d := range candidates {
		if androidDirReadable(d) {
			return d
		}
	}
	if err := os.MkdirAll(androidFallbackSongDir, 0o755); err == nil && androidDirReadable(androidFallbackSongDir) {
		return androidFallbackSongDir
	}
	return ""
}
func main() {
	// Android 由 SDLActivity 的 SDLThread 通过导出函数 SDL_main 启动；Go 运行时主 goroutine 阻塞即可。
	if runtime.GOOS == "android" {
		runtime.LockOSThread()
		select {}
	}
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	runtime.LockOSThread()
	fs := flag.NewFlagSet("sdl3app", flag.ContinueOnError)
	frames := fs.Int("frames", 30, "运行帧数后退出（0=直到关闭窗口）")
	width := fs.Int("w", 560, "窗口宽（像素）")
	height := fs.Int("h", 640, "窗口高")
	hover := fs.Int("hover", -1, "启动弹窗悬停按钮下标（-1 无）")
	shot := fs.String("shot", "", "截图输出 PNG 路径")
	shotAt := fs.Int("shotframe", 0, "第几帧抓取截图（0 起）")
	testCard := fs.Bool("testcard", false, "绘制渲染器自检卡")
	force96 := fs.Bool("force96", false, "强制 96 DPI（用于 1:1 像素视觉回归）")
	noVSync := fs.Bool("novsync", false, "关闭垂直同步（用于测量 CPU 渲染成本）")
	cpuProfile := fs.String("cpuprofile", "", "写入 CPU profile 路径（性能分析）")
	screen := fs.String("screen", "launcher", "launcher | select | editor | testcard")
	playDemo := fs.Bool("playdemo", false, "选曲界面自动按两次 Enter 进入演奏（用于 SDL3 演奏渲染烟测）")
	if err := fs.Parse(argv); err != nil {
		return 2
	}

	_ = sdl.SetHint(sdl.HintRenderVSync, "1")
	if !sdl.Init(sdl.InitVideo | sdl.InitEvents) {
		fmt.Fprintln(os.Stderr, "SDL_Init 失败:", sdl.GetError())
		return 1
	}
	defer sdl.Quit()

	if runtime.GOOS == "android" {
		// 设置持久化目录落到应用私有目录；默认曲库优先 /sdcard/rb（与旧改包曲库一致），
		// 其次应用外部目录 Android/data/<pkg>/files/rb。
		if pref := sdl.GetPrefPath("R19988088", "RBEditor"); pref != "" {
			_ = os.MkdirAll(pref, 0o755)
			_ = os.Setenv("HOME", strings.TrimRight(pref, "/\\"))
		}
		if os.Getenv("RB_SELECT_DIR") == "" {
			if chosen := androidPickSongDir(); chosen != "" {
				_ = os.Setenv("RB_SELECT_DIR", chosen)
			}
		}
	}

	if *testCard {
		*screen = "testcard"
	}
	title := "RBEditor SDL3"
	if *screen == "select" {
		title = "RBEditor — 悠久演奏"
	} else if *screen == "editor" {
		title = "RB谱面编辑器"
	}
	var win *sdl.Window
	var sr *sdl.Renderer
	if !sdl.CreateWindowAndRenderer(title, int32(*width), int32(*height),
		sdl.WindowResizable|sdl.WindowHighPixelDensity, &win, &sr) {
		fmt.Fprintln(os.Stderr, "创建窗口/渲染器失败:", sdl.GetError())
		return 1
	}
	defer sdl.DestroyRenderer(sr)
	defer sdl.DestroyWindow(win)
	if runtime.GOOS == "android" {
		// 用户 2026-12-26：整个应用沉浸式全屏（隐藏状态栏/导航栏，选曲/演奏/结算全屏铺满）。
		// SDL3 Android 后端通过 SDLActivity.setWindowStyle(true) 应用 immersive sticky 系统栏隐藏；
		// MainActivity 同时用 WindowInsetsController 再兜底一次。
		if !sdl.SetWindowFullscreen(win, true) {
			fmt.Fprintln(os.Stderr, "SDL_SetWindowFullscreen 失败:", sdl.GetError())
		}
	}
	if *noVSync {
		_ = sdl.SetRenderVSync(sr, 0)
	} else {
		_ = sdl.SetRenderVSync(sr, 1)
	}
	_ = sdl.SetRenderDrawBlendMode(sr, sdl.BlendModeBlend)

	r := sdl3r.New(win, sr)
	defer r.Close()
	if *force96 {
		r.SetDPI(96)
	}
	lw, lh := r.Size()
	pw, ph := r.PixelSize()
	var ww, wh int32
	sdl.GetWindowSize(win, &ww, &wh)
	fmt.Printf("renderer=%s logical=%.1fx%.1f pixel=%dx%d window=%dx%d dpi=%.1f\n",
		sdl.GetRendererName(sr), lw, lh, pw, ph, ww, wh, r.DPI())

	_ = sdl.StartTextInput(win)
	hooks := platform.HostHooks{
		ClipboardText: func() string { return sdl.GetClipboardText() },
		MessageBox: func(owner uintptr, text, caption string, flags uint32) int {
			var f sdl.MessageBoxFlags
			switch {
			case flags&platform.MBIconError != 0:
				f |= sdl.MessageBoxError
			case flags&platform.MBIconWarning != 0:
				f |= sdl.MessageBoxWarning
			default:
				f |= sdl.MessageBoxInformation
			}
			sdl.ShowSimpleMessageBox(f, caption, text, win)
			return platform.IDOK
		},
	}
	if runtime.GOOS == "android" {
		hooks.PickFolderDialog = func(owner uintptr, title, initialDir string) (string, bool) {
			if d := androidPickSongDir(); d != "" {
				return d, true
			}
			return "", false
		}
	}
	platform.SetHostHooks(hooks)

	screenMode := *screen
	launcherHover := *hover
	var app *ui.App
	running := true
	var eng *audio.Engine
	defer func() {
		if eng != nil {
			eng.Close()
		}
	}()
	enterMode := func(mode string) {
		if app != nil {
			return
		}
		screenMode = mode
		launcherHover = -1
		app = ui.New(r)
		app.LoadSettings()
		eng = audio.NewEngineSDL()
		app.AttachEngine(eng)
		app.SetHostCallbacks(func() error { return nil }, func() { running = false })
		if mode == "select" {
			app.EnableStandaloneGameWindow()
			app.PreloadGameSkins()
			if runtime.GOOS != "android" {
				sdl.SetWindowSize(win, 768, 1360)
				sdl.SetWindowPosition(win, int32(sdl.WindowPosCentered), int32(sdl.WindowPosCentered))
			}
			app.OpenSelectHome()
		}
	}
	if screenMode == "select" || screenMode == "editor" {
		enterMode(screenMode)
	}

	// 使用 SDL 触摸事件统一映射为单指主指针，关闭触摸合成鼠标避免桌面触屏双触发。
	_ = sdl.SetHint(sdl.HintTouchMouseEvents, "0")
	var touchID sdl.FingerID
	touchActive := false
	androidRootChecked := false
	touchCSS := func(e sdl.TouchFingerEvent) (float32, float32) {
		w, h := r.Size()
		return e.X * w, e.Y * h
	}
	// SDL 窗口坐标 → 逻辑 CSS 坐标的比例
	coordScale := func() (float32, float32) {
		var w, h int32
		sdl.GetWindowSize(win, &w, &h)
		sc := r.Scale()
		cw := float32(w) / sc
		ch := float32(h) / sc
		if cw <= 0 || ch <= 0 {
			return 1, 1
		}
		lw, lh := r.Size()
		return lw / cw, lh / ch
	}
	getMods := func(m sdl.Keymod) uint32 {
		var out uint32
		if m&sdl.KeymodShift != 0 {
			out |= mkShift
		}
		if m&sdl.KeymodCtrl != 0 {
			out |= mkControl
		}
		return out
	}

	startRun := time.Now()
	var frameMs []float64
	loops := 0
	var pprofFile *os.File
	if *cpuProfile != "" {
		if f, err := os.Create(*cpuProfile); err == nil {
			pprofFile = f
			_ = pprof.StartCPUProfile(f)
		}
	}
	var lastAndroidRootPoll time.Time
	for running {
		// Android 从系统“所有文件访问权限”页返回后不一定有焦点事件；定期检查一次，权限可用就自动切到 /sdcard/rb。
		if runtime.GOOS == "android" && app != nil && !androidRootChecked && time.Since(lastAndroidRootPoll) > 700*time.Millisecond {
			lastAndroidRootPoll = time.Now()
			if androidDirReadable("/sdcard/rb") {
				androidRootChecked = true
				if os.Getenv("RB_SELECT_DIR") != "/sdcard/rb" {
					if app.SelectFolderPath("/sdcard/rb") {
						_ = os.Setenv("RB_SELECT_DIR", "/sdcard/rb")
					}
				}
			}
		}
		var ev sdl.Event
		for sdl.PollEvent(&ev) {
			switch ev.Type() {
			case sdl.EventQuit:
				running = false
			case sdl.EventWindowPixelSizeChanged, sdl.EventWindowResized:
				var pw2, ph2 int32
				if sdl.GetWindowSizeInPixels(win, &pw2, &ph2) && pw2 > 0 && ph2 > 0 {
					r.Resize(int(pw2), int(ph2))
				}
				if *force96 {
					r.SetDPI(96)
				}
			case sdl.EventMouseMotion:
				e := ev.Motion()
				sx, sy := coordScale()
				if app != nil {
					app.MouseMove(e.X*sx, e.Y*sy)
				} else if screenMode == "launcher" {
					w, h := r.Size()
					launcherHover = ui.LauncherHit(e.X*sx, e.Y*sy, w, h)
				}
			case sdl.EventMouseButtonDown:
				e := ev.Button()
				sx, sy := coordScale()
				if app != nil {
					mods := getMods(sdl.GetModState())
					btn := int(e.Button) - 1
					if btn < 0 {
						btn = 0
					}
					app.MouseDown(e.X*sx, e.Y*sy, btn, mods)
				} else if screenMode == "launcher" && e.Button == uint8(sdl.ButtonLeft) {
					w, h := r.Size()
					if hit := ui.LauncherHit(e.X*sx, e.Y*sy, w, h); hit == 0 {
						enterMode("select")
					} else if hit == 1 {
						enterMode("editor")
					}
				}
			case sdl.EventMouseButtonUp:
				if app != nil {
					e := ev.Button()
					sx, sy := coordScale()
					mods := getMods(sdl.GetModState())
					btn := int(e.Button) - 1
					if btn < 0 {
						btn = 0
					}
					app.MouseUp(e.X*sx, e.Y*sy, btn, mods)
				}
			case sdl.EventMouseWheel:
				if app != nil {
					e := ev.Wheel()
					sx, sy := coordScale()
					delta := int(-e.Y * 120)
					app.Wheel(delta, e.MouseX*sx, e.MouseY*sy, getMods(sdl.GetModState()))
				}
			case sdl.EventKeyDown:
				e := ev.Key()
				if app == nil {
					if e.Scancode == sdl.ScancodeEscape {
						running = false
					}
					continue
				}
				if vk := vkFromScancode(e.Scancode); vk != 0 {
					app.KeyDown(vk, getMods(e.Mod))
				}
			case sdl.EventTextInput:
				if app != nil {
					ti := ev.Text()
					for _, ch := range ti.Text() {
						app.Char(ch)
					}
				}
			case sdl.EventWindowFocusGained:
				// Android 首次启动申请所有文件访问权限后回到前台：自动切到 /sdcard/rb 曲库。
				if runtime.GOOS == "android" && app != nil && !androidRootChecked && androidDirReadable("/sdcard/rb") {
					androidRootChecked = true
					if os.Getenv("RB_SELECT_DIR") != "/sdcard/rb" {
						if app.SelectFolderPath("/sdcard/rb") {
							_ = os.Setenv("RB_SELECT_DIR", "/sdcard/rb")
						}
					}
				}
			case sdl.EventDropFile:
				if app != nil {
					drop := ev.Drop()
					app.DropFiles([]string{drop.Data()})
				}
			case sdl.EventFingerDown:
				e := ev.TFinger()
				x, y := touchCSS(e)
				if touchActive {
					// 第二根及以后手指：仅用于演奏手动判定的多指同时按下（不影响 UI 单指主指针）。
					if app != nil {
						app.TouchDown(int64(e.FingerID)+1, x, y)
					}
					break
				}
				touchID = e.FingerID
				touchActive = true
				if app != nil {
					app.MouseMove(x, y)
					app.MouseDown(x, y, 0, 0)
				} else if screenMode == "launcher" {
					w, h := r.Size()
					launcherHover = ui.LauncherHit(x, y, w, h)
					if hit := ui.LauncherHit(x, y, w, h); hit == 0 {
						enterMode("select")
					} else if hit == 1 {
						enterMode("editor")
					}
				}
			case sdl.EventFingerMotion:
				e := ev.TFinger()
				x, y := touchCSS(e)
				if !touchActive || e.FingerID != touchID {
					if app != nil && touchActive {
						app.TouchMove(int64(e.FingerID)+1, x, y)
					}
					break
				}
				if app != nil {
					app.MouseMove(x, y)
				} else if screenMode == "launcher" {
					w, h := r.Size()
					launcherHover = ui.LauncherHit(x, y, w, h)
				}
			case sdl.EventFingerUp, sdl.EventFingerCanceled:
				e := ev.TFinger()
				x, y := touchCSS(e)
				if !touchActive || e.FingerID != touchID {
					if app != nil {
						app.TouchUp(int64(e.FingerID)+1, x, y)
					}
					break
				}
				touchActive = false
				if app != nil {
					app.MouseUp(x, y, 0, 0)
				}
			}
		}
		if !running {
			break
		}
		if app != nil && *playDemo {
			if loops == 105 || loops == 124 {
				app.KeyDown(0x0D, 0)
			}
		}
		t0 := time.Now()
		if app != nil && app.Tick() {
			// 保持与 Win32 定时器一致的 60fps 重绘
		}
		r.Begin(render.Hex(0x070a0f))
		switch screenMode {
		case "testcard":
			drawTestCard(r)
		case "select", "editor":
			if app != nil {
				app.Render()
			}
		default:
			ui.DrawLauncher(r, launcherHover)
		}
		// 输入法候选窗跟随文本光标（SDL3 IME 需要窗口坐标区域）。
		if app != nil {
			if cx, cy, cw, ch, ok := app.CaretRect(); ok {
				rx, ry := coordScale()
				rect := sdl.Rect{
					X: int32(cx / rx), Y: int32(cy / ry),
					W: int32(max(1, cw/rx)), H: int32(max(1, ch/ry)),
				}
				sdl.SetTextInputArea(win, &rect, 0)
			}
		}
		if *shot != "" && loops == *shotAt {
			if err := r.CapturePNG(*shot); err != nil {
				fmt.Fprintln(os.Stderr, "截图失败:", err)
			} else {
				fmt.Println("截图已保存:", *shot)
			}
		}
		if eng != nil && loops == 0 {
			as := eng.State()
			if as.DeviceErr != nil {
				fmt.Fprintf(os.Stderr, "audio device err: %v\n", as.DeviceErr)
			} else {
				fmt.Printf("audio device=sdl3 rate=%d Hz\n", as.DeviceRate)
			}
		}
		r.End()
		dt := float64(time.Since(t0).Microseconds()) / 1000
		if loops > 2 {
			frameMs = append(frameMs, dt)
		}
		loops++
		if *frames > 0 && loops >= *frames {
			break
		}
	}
	if pprofFile != nil {
		pprof.StopCPUProfile()
		_ = pprofFile.Close()
	}
	if eng != nil {
		fmt.Printf("audio renderedFrames=%d wall=%.2fs (real=%d)\n", eng.RenderedFrames(), time.Since(startRun).Seconds(), int64(time.Since(startRun).Seconds()*48000))
	}
	st := r.Stats()
	fmt.Printf("stats frames=%d flushes=%d verts=%d texSwitch=%d uploads=%d uploadMs=%.1f atlasPages=%d\n", st.Frames, st.Flushes, st.Verts, st.TexSwitches, st.Uploads, st.UploadMs, st.AtlasPages)
	if len(frameMs) > 0 {
		sorted := append([]float64(nil), frameMs...)
		sort.Float64s(sorted)
		pick := func(q float64) float64 { return sorted[int(float64(len(sorted)-1)*q)] }
		sum := 0.0
		for _, v := range frameMs {
			sum += v
		}
		fmt.Printf("frames=%d avg=%.3fms p50=%.3fms p95=%.3fms p99=%.3fms max=%.3fms\n",
			len(frameMs), sum/float64(len(frameMs)), pick(0.5), pick(0.95), pick(0.99), pick(1))
	}
	return 0
}

// vkFromScancode 把 SDL 物理键位映射为 Win32 VK 码（ui.App 输入层沿用 VK 码）。
func vkFromScancode(sc sdl.Scancode) uint32 {
	switch {
	case sc >= sdl.ScancodeA && sc <= sdl.ScancodeZ:
		return uint32('A' + (sc - sdl.ScancodeA))
	case sc >= sdl.Scancode1 && sc <= sdl.Scancode9:
		return uint32('1' + (sc - sdl.Scancode1))
	case sc == sdl.Scancode0:
		return '0'
	}
	switch sc {
	case sdl.ScancodeReturn, sdl.ScancodeKpEnter:
		return 0x0D
	case sdl.ScancodeEscape:
		return 0x1B
	case sdl.ScancodeBackspace:
		return 0x08
	case sdl.ScancodeTab:
		return 0x09
	case sdl.ScancodeSpace:
		return 0x20
	case sdl.ScancodeDelete:
		return 0x2E
	case sdl.ScancodeHome:
		return 0x24
	case sdl.ScancodeEnd:
		return 0x23
	case sdl.ScancodePageUp:
		return 0x21
	case sdl.ScancodePageDown:
		return 0x22
	case sdl.ScancodeLeft:
		return 0x25
	case sdl.ScancodeUp:
		return 0x26
	case sdl.ScancodeRight:
		return 0x27
	case sdl.ScancodeDown:
		return 0x28
	case sdl.ScancodeMinus:
		return 0xBD
	case sdl.ScancodeEquals:
		return 0xBB
	case sdl.ScancodeComma:
		return 0xBC
	case sdl.ScancodePeriod:
		return 0xBE
	case sdl.ScancodeSlash:
		return 0xBF
	case sdl.ScancodeLeftBracket:
		return 0xDB
	case sdl.ScancodeRightBracket:
		return 0xDD
	}
	return 0
}

func drawTestCard(r render.Backend) {
	w, h := r.Size()
	r.FillLinearGradient(render.Rect{L: 0, T: 0, R: w, B: h}, 0, 0, 0, h,
		render.Stop{Pos: 0, Color: render.Hex(0x121c42)},
		render.Stop{Pos: 1, Color: render.Hex(0x080d1e)},
	)
	if h < 740 {
		sc := float32(h) / 1360
		lw := w / sc
		r.PushClip(render.Rect{L: 0, T: 0, R: w, B: h})
		r.SetTransform(sc, 0, 0, sc, 0, 0)
		drawTestCardAt(r, lw, 1360)
		r.ResetTransform()
		r.PopClip()
		return
	}
	drawTestCardAt(r, w, h)
}

func drawTestCardAt(r render.Backend, w, h float32) {
	r.FillRoundedRect(render.Rect{L: 24, T: 24, R: w - 24, B: 300}, 24, 24, render.Hex(0x1a2540))
	r.FillRoundedGradient(render.Rect{L: 24, T: 320, R: w - 24, B: 520}, 22, 22, 24, 320, w-24, 520,
		render.Stop{Pos: 0, Color: render.Hex(0x5a2fb8)},
		render.Stop{Pos: 0.55, Color: render.Hex(0x9b3cdf)},
		render.Stop{Pos: 1, Color: render.Hex(0xd85ad4)},
	)
	r.FillRoundedRing(render.Rect{L: 24, T: 320, R: w - 24, B: 520}, 22, 22, 2, render.Hex(0xffd27a))
	r.FillEllipse(w/2, 620, 100, 70, render.Hex(0x2fa4ff))
	r.StrokeEllipse(w/2, 620, 100, 70, render.Hex(0xffffff), 3, render.DashSolid)
	r.FillEllipseRadialGradient(w/2, 620, 80, 56, w/2, 620, 80,
		render.Stop{Pos: 0, Color: render.Color{R: 1, G: 0.9, B: 0.5, A: 0.9}},
		render.Stop{Pos: 1, Color: render.Color{R: 1, G: 0.5, B: 0.2, A: 0}},
	)
	r.FillRadialGradient(render.Rect{L: 24, T: 720, R: w - 24, B: 920}, w/2, 820, w/2, 820, w/2-24, 100,
		render.Stop{Pos: 0, Color: render.Color{R: 0.7, G: 0.5, B: 1, A: 0.8}},
		render.Stop{Pos: 1, Color: render.Color{R: 0.2, G: 0.2, B: 0.5, A: 0}},
	)
	p := r.NewPath()
	cx := w / 2
	cy := float32(1010)
	for i := 0; i < 10; i++ {
		ang := -1.5707963 + float64(i)*3.14159265/5
		rad := float32(70)
		if i%2 == 1 {
			rad = 28
		}
		x := cx + rad*float32(math.Cos(ang))
		y := cy + rad*float32(math.Sin(ang))
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.ClosePath()
	p.Fill(render.Hex(0xffc451))
	q := r.NewPath()
	q.MoveTo(60, 1120)
	q.CubicTo(220, 1040, 360, 1220, 520, 1120)
	q.QuadTo(620, 1060, w-60, 1140)
	q.Stroke(render.Hex(0x2fa4ff), 3, render.CapRound, render.JoinRound, render.DashSolid)

	r.Text("RBEditor SDL3 渲染后端", render.Rect{L: 40, T: 50, R: w - 40, B: 110}, render.TextStyle{
		Family: render.FontWenYuan, Size: 34, Weight: 700, Color: render.Hex(0xfff2cf), Align: 1, VAlign: 1,
	})
	r.Text("文渊宋体 · 悠久のリフレシア · テスト 123 ABC", render.Rect{L: 40, T: 120, R: w - 40, B: 170}, render.TextStyle{
		Family: render.FontWenYuan, Size: 24, Color: render.Hex(0xffffff), Align: 1, VAlign: 1,
	})
	r.Text("江城圆体 圆角按钮 文字对齐测试", render.Rect{L: 40, T: 180, R: w - 40, B: 230}, render.TextStyle{
		Family: render.FontJiangCheng, Size: 24, Color: render.Hex(0x9fdcff), Align: 1, VAlign: 1,
	})
	r.Text("这是一段自动换行的测试文本：当文字超过给定矩形宽度时会自动折行，中文逐字折行，English words wrap at spaces.", render.Rect{L: 50, T: 330, R: w - 50, B: 505}, render.TextStyle{
		Family: render.FontJiangCheng, Size: 20, Color: render.Hex(0xffffff), Wrap: true, VAlign: 1,
	})
	r.Text("JUST GREAT GOOD MISS", render.Rect{L: 0, T: 1210, R: w, B: 1260}, render.TextStyle{
		Family: render.FontWenYuan, Size: 28, Weight: 700, Color: render.Hex(0xffc451), Align: 1, VAlign: 1,
	})
	r.Text(fmt.Sprintf("%.0f×%.0f · 中英混排 0123456789", w, h), render.Rect{L: 0, T: 1270, R: w, B: 1310}, render.TextStyle{
		Family: render.FontWenYuan, Size: 20, Color: render.Hex(0xcfd8f5), Align: 1, VAlign: 1,
	})
}
