// Command sdl3probe 验证 SDL3 统一平台后端在 Windows 上的窗口 / GPU 2D 渲染 / 事件循环：
// 创建 768x1360 游戏窗口，逻辑分辨率 768x1360，绘制模拟音符与 HUD，统计帧时间后自动退出。
// 后续 SDL3 渲染后端接入时复用这里的初始化/事件/性能统计骨架。
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"sort"
	"time"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

func main() {
	runtime.LockOSThread()
	frames := flag.Int("frames", 180, "统计帧数后自动退出（0=一直运行）")
	width := flag.Int("w", 768, "窗口宽")
	height := flag.Int("h", 1360, "窗口高")
	out := flag.String("out", "", "帧统计输出文件")
	flag.Parse()

	_ = sdl.SetHint(sdl.HintRenderVSync, "1")
	if !sdl.Init(sdl.InitVideo | sdl.InitEvents) {
		fmt.Fprintln(os.Stderr, "SDL_Init 失败:", sdl.GetError())
		os.Exit(1)
	}
	defer sdl.Quit()

	var win *sdl.Window
	var r *sdl.Renderer
	if !sdl.CreateWindowAndRenderer("RBEditor SDL3 Probe", int32(*width), int32(*height),
		sdl.WindowResizable|sdl.WindowHighPixelDensity, &win, &r) {
		fmt.Fprintln(os.Stderr, "创建窗口/渲染器失败:", sdl.GetError())
		os.Exit(1)
	}
	defer sdl.DestroyRenderer(r)
	defer sdl.DestroyWindow(win)
	sdl.SetWindowMinimumSize(win, 360, 638)
	_ = sdl.SetRenderVSync(r, 1)
	sdl.SetRenderDrawBlendMode(r, sdl.BlendModeBlend)

	name := sdl.GetRendererName(r)
	var rw, rh, pw, ph int32
	sdl.GetCurrentRenderOutputSize(r, &rw, &rh)
	sdl.GetWindowSizeInPixels(win, &pw, &ph)
	fmt.Printf("renderer=%s output=%dx%d pixels=%dx%d\n", name, rw, rh, pw, ph)

	// 96x96 音符贴图（RGBA32 预乘/混合），用于验证 SDL_Renderer 纹理批次吞吐。
	const tile = 96
	rgba := make([]byte, tile*tile*4)
	for y := 0; y < tile; y++ {
		for x := 0; x < tile; x++ {
			dx, dy := float64(x)-47.5, float64(y)-47.5
			d := dx*dx + dy*dy
			i := (y*tile + x) * 4
			if d < 44*44 {
				a := uint8(255)
				if d > 36*36 {
					a = uint8(255 * (44*44 - d) / (44*44 - 36*36))
				}
				rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = 255, 210, 90, a
			}
		}
	}
	tex := sdl.CreateTexture(r, sdl.PixelFormatRGBA32, sdl.TextureAccessStatic, tile, tile)
	if tex == nil {
		fmt.Fprintln(os.Stderr, "创建纹理失败:", sdl.GetError())
		os.Exit(1)
	}
	defer sdl.DestroyTexture(tex)
	_ = sdl.SetTextureBlendMode(tex, sdl.BlendModeBlend)
	sdl.UpdateTexture(tex, nil, unsafe.Pointer(&rgba[0]), tile*4)

	var frameMs []float64
	running := true
	loopStart := time.Now()
	frameIdx := 0
	for running {
		var ev sdl.Event
		for sdl.PollEvent(&ev) {
			switch ev.Type() {
			case sdl.EventQuit:
				running = false
			case sdl.EventKeyDown:
				if ev.Key().Scancode == sdl.ScancodeEscape {
					running = false
				}
			}
		}
		if !running {
			break
		}
		t0 := time.Now()
		// 逻辑 768x1360 → 实际输出尺寸做等比拉伸（letterbox）。
		sdl.SetRenderScale(r, float32(rw)/768, float32(rh)/1360)
		sdl.SetRenderDrawColor(r, 7, 10, 15, 255)
		sdl.RenderClear(r)
		// 模拟 4 轨下落音符与 HUD 条。
		t := float64(frameIdx) / 60.0
		for i := 0; i < 24; i++ {
			x := float32(96 + (i%4)*160)
			y := float32(i*60) + float32(t*180)
			for y > 1400 {
				y -= 1440
			}
			switch i % 4 {
			case 0:
				sdl.SetRenderDrawColor(r, 255, 64, 96, 220)
			case 1:
				sdl.SetRenderDrawColor(r, 64, 160, 255, 220)
			case 2:
				sdl.SetRenderDrawColor(r, 255, 200, 40, 220)
			default:
				sdl.SetRenderDrawColor(r, 180, 90, 255, 220)
			}
			sdl.RenderFillRect(r, &sdl.FRect{X: x, Y: y, W: 130, H: 28})
		}
		sdl.SetRenderDrawColor(r, 240, 240, 255, 235)
		sdl.RenderFillRect(r, &sdl.FRect{X: 0, Y: 0, W: 768, H: 84})
		sdl.SetRenderDrawColor(r, 40, 220, 160, 90)
		sdl.RenderFillRect(r, &sdl.FRect{X: 0, Y: 1290, W: 768, H: 70})
		// 每帧 600 个贴图（SDL_RenderTexture 走批处理；旋转版可另行用 RenderGeometry 批量提交）。
		for i := 0; i < 600; i++ {
			dst := sdl.FRect{X: float32((i * 37) % 700), Y: float32((i*53)%1300) + float32(t*120), W: 52, H: 52}
			sdl.RenderTexture(r, tex, nil, &dst)
		}
		sdl.RenderPresent(r)
		dt := float64(time.Since(t0).Microseconds()) / 1000
		if frameIdx > 2 { // 跳过首帧着色器/管线创建
			frameMs = append(frameMs, dt)
		}
		frameIdx++
		if *frames > 0 && len(frameMs) >= *frames {
			running = false
		}
		if time.Since(loopStart) > 30*time.Second {
			running = false
		}
	}
	total := time.Since(loopStart)
	if len(frameMs) > 0 {
		sorted := append([]float64(nil), frameMs...)
		sort.Float64s(sorted)
		pick := func(q float64) float64 { return sorted[int(float64(len(sorted)-1)*q)] }
		sum := 0.0
		for _, v := range frameMs {
			sum += v
		}
		line := fmt.Sprintf("frames=%d avgPresent=%.3fms p50=%.3fms p95=%.3fms p99=%.3fms max=%.3fms wallAvg=%.3fms",
			len(frameMs), sum/float64(len(frameMs)), pick(0.5), pick(0.95), pick(0.99), pick(1),
			float64(total.Microseconds())/1000/float64(len(frameMs)))
		fmt.Println(line)
		if *out != "" {
			_ = os.WriteFile(*out, []byte(line+"\n"), 0o644)
		}
	}
}