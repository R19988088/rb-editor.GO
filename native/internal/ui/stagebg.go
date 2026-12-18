package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"

)

// ensureStageBg 生成 stage::before 的模糊背景贴图（ti_bg cover + blur(10px) + saturate(.75)），
// 按物理像素尺寸缓存；返回可绘制到 stage 扩展矩形（inset -20）的位图名称。
func (a *App) ensureStageBg(expW, expH int) string {
	if a.tiBg == nil || expW <= 0 || expH <= 0 {
		return ""
	}
	if a.bgName != "" && a.bgW == expW && a.bgH == expH {
		return a.bgName
	}
	// 以较低分辨率网格计算模糊，绘制时线性放大；在 10% 不透明度下肉眼无差别且避免拖窗口卡顿。
	const gridW = 200
	gridH := int(math.Round(float64(gridW) * float64(expH) / float64(expW)))
	if gridH < 2 {
		gridH = 2
	}
	b := a.tiBg.Bounds()
	iw, ih := b.Dx(), b.Dy()
	// 源图预转 NRGBA
	var src *image.NRGBA
	if n, ok := a.tiBg.(*image.NRGBA); ok && b.Min.X == 0 && b.Min.Y == 0 {
		src = n
	} else {
		src = image.NewNRGBA(image.Rect(0, 0, iw, ih))
		draw.Draw(src, src.Bounds(), a.tiBg, b.Min, draw.Src)
	}
	scale := math.Max(float64(expW)/float64(iw), float64(expH)/float64(ih))
	drawW := float64(iw) * scale
	drawH := float64(ih) * scale
	offX := (float64(expW) - drawW) / 2
	offY := (float64(expH) - drawH) / 2

	buf := make([]float32, gridW*gridH*3)
	for gy := 0; gy < gridH; gy++ {
		sy := (float64(gy)+0.5)/float64(gridH)*float64(expH) - offY
		fy := sy / scale
		iy := int(math.Floor(fy))
		wy := float32(fy - float64(iy))
		y0 := clampInt(iy, 0, ih-1)
		y1 := clampInt(iy+1, 0, ih-1)
		for gx := 0; gx < gridW; gx++ {
			sx := (float64(gx)+0.5)/float64(gridW)*float64(expW) - offX
			fx := sx / scale
			ix := int(math.Floor(fx))
			wx := float32(fx - float64(ix))
			x0 := clampInt(ix, 0, iw-1)
			x1 := clampInt(ix+1, 0, iw-1)
			c00 := src.NRGBAAt(x0, y0)
			c10 := src.NRGBAAt(x1, y0)
			c01 := src.NRGBAAt(x0, y1)
			c11 := src.NRGBAAt(x1, y1)
			mix := func(v00, v10, v01, v11 uint8) float32 {
				top := float32(v00)*(1-wx) + float32(v10)*wx
				bot := float32(v01)*(1-wx) + float32(v11)*wx
				return top*(1-wy) + bot*wy
			}
			i := (gy*gridW + gx) * 3
			buf[i+0] = mix(c00.R, c10.R, c01.R, c11.R)
			buf[i+1] = mix(c00.G, c10.G, c01.G, c11.G)
			buf[i+2] = mix(c00.B, c10.B, c01.B, c11.B)
		}
	}
	// 两次盒式模糊（半径 2 网格像素）近似 blur(10px)
	blurBox(buf, gridW, gridH, 2)
	blurBox(buf, gridW, gridH, 2)

	// saturate(.75) 后输出 RGBA
	rgba := make([]byte, gridW*gridH*4)
	for i := 0; i < gridW*gridH; i++ {
		r := buf[i*3+0]
		g := buf[i*3+1]
		bl := buf[i*3+2]
		luma := 0.2126*r + 0.7152*g + 0.0722*bl
		r = luma + (r-luma)*0.75
		g = luma + (g-luma)*0.75
		bl = luma + (bl-luma)*0.75
		rgba[i*4+0] = clampByte(r)
		rgba[i*4+1] = clampByte(g)
		rgba[i*4+2] = clampByte(bl)
		rgba[i*4+3] = 255
	}
	name := "ui/stagebg"
	a.r.PutImage(name, gridW, gridH, rgba)
	a.bgName = name
	a.bgW = expW
	a.bgH = expH
	return name
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampByte(v float32) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// blurBox 对 RGB 浮点网格做一次可分离盒式模糊（边界 clamp）。
func blurBox(buf []float32, w, h, rad int) {
	if rad <= 0 {
		return
	}
	tmp := make([]float32, len(buf))
	k := float32(2*rad + 1)
	// 水平
	for y := 0; y < h; y++ {
		for c := 0; c < 3; c++ {
			row := y * w * 3
			var sum float32
			for i := -rad; i <= rad; i++ {
				x := clampInt(i, 0, w-1)
				sum += buf[row+x*3+c]
			}
			for x := 0; x < w; x++ {
				tmp[row+x*3+c] = sum / k
				addX := clampInt(x+rad+1, 0, w-1)
				subX := clampInt(x-rad, 0, w-1)
				sum += buf[row+addX*3+c] - buf[row+subX*3+c]
			}
		}
	}
	// 垂直
	for x := 0; x < w; x++ {
		for c := 0; c < 3; c++ {
			var sum float32
			for i := -rad; i <= rad; i++ {
				y := clampInt(i, 0, h-1)
				sum += tmp[(y*w+x)*3+c]
			}
			for y := 0; y < h; y++ {
				buf[(y*w+x)*3+c] = sum / k
				addY := clampInt(y+rad+1, 0, h-1)
				subY := clampInt(y-rad, 0, h-1)
				sum += tmp[(addY*w+x)*3+c] - tmp[(subY*w+x)*3+c]
			}
		}
	}
}

var _ = color.NRGBA{}