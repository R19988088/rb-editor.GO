package ui

import (
	"math"

	"rbeditor/internal/render"
	"rbeditor/internal/platform"
)

// captureScrimBackdrop 抓取当前窗口客户区并做低分辨率盒式模糊，近似网页 .scrim 的
// backdrop-filter: blur(3px)。弹窗打开时调用一次；窗口在该状态下不再变化，
// 因此不需要每帧重算。
func (a *App) captureScrimBackdrop() {
	if a.hwnd == 0 {
		return
	}
	rgba, w, h, ok := platform.CaptureClientRGBA(a.hwnd)
	if !ok || w < 8 || h < 8 {
		return
	}
	// 抽稀到 CSS 像素宽度（等价一次面积平均），再做半径 1 的盒式模糊 ≈ blur(3px)。
	targetW := int(math.Round(float64(w) * 96 / float64(platform.WindowDPI(a.hwnd))))
	if targetW < 32 {
		targetW = 32
	}
	if targetW > 1600 {
		targetW = 1600
	}
	gw := targetW
	if w < gw {
		gw = w
	}
	gh := int(math.Round(float64(h) * float64(gw) / float64(w)))
	if gh < 2 {
		return
	}
	buf := make([]float32, gw*gh*3)
	var luma float64
	for y := 0; y < gh; y++ {
		sy := y * h / gh
		for x := 0; x < gw; x++ {
			sx := x * w / gw
			si := (sy*w + sx) * 4
			i := (y*gw + x) * 3
			buf[i+0] = float32(rgba[si+0])
			buf[i+1] = float32(rgba[si+1])
			buf[i+2] = float32(rgba[si+2])
			luma += float64(rgba[si+0]) + float64(rgba[si+1]) + float64(rgba[si+2])
		}
	}
	if luma/float64(gw*gh*3) < 3 {
		// PrintWindow 失败时常见全黑帧：直接退回纯遮罩，避免出现黑屏。
		return
	}
	blurBox(buf, gw, gh, 1)
	out := make([]byte, gw*gh*4)
	for i := 0; i < gw*gh; i++ {
		out[i*4+0] = clampByte(buf[i*3+0])
		out[i*4+1] = clampByte(buf[i*3+1])
		out[i*4+2] = clampByte(buf[i*3+2])
		out[i*4+3] = 255
	}
	a.r.PutImage("ui/scrim", gw, gh, out)
	a.scrimImg = "ui/scrim"
}

// drawScrimBackdrop 把模糊后的背景铺满客户区（在遮罩颜色之下）。
func (a *App) drawScrimBackdrop(c *canvas) {
	if a.scrimImg == "" {
		return
	}
	c.r.DrawImage(a.scrimImg, render.Rect{L: 0, T: 0, R: c.w, B: c.h})
}