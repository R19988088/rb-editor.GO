package rb

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
)

// ResizeCover 封面裁剪/缩放：中心裁成正方形，再缩到指定尺寸（PNG）。
// 解码失败或无图像数据时返回 nil（与上游 resizeCover 的 catch → null 一致）。
func ResizeCover(data []byte, size int) []byte {
	if len(data) == 0 || size <= 0 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	side := w
	if h < side {
		side = h
	}
	sx := (w - side) / 2
	sy := (h - side) / 2
	// 中心正方形转成非预乘 NRGBA（避免带透明通道的封面在重采样时发黑）
	crop := image.NewNRGBA(image.Rect(0, 0, side, side))
	draw.Draw(crop, crop.Bounds(), src, image.Pt(b.Min.X+sx, b.Min.Y+sy), draw.Src)

	scale := float64(side) / float64(size)
	// 缩小比例 > 1 时按比例放宽 Lanczos 核（低通滤波，防止大幅缩小的摩尔纹/锯齿）
	support := 3.0
	if scale > 1 {
		support *= scale
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	type tap struct {
		idx int
		w   float64
	}
	makeTaps := func(pos float64) ([]tap, float64) {
		lo := int(math.Floor(pos - support))
		hi := int(math.Ceil(pos + support))
		taps := make([]tap, 0, hi-lo+1)
		wsum := 0.0
		for p := lo; p <= hi; p++ {
			d := float64(p) - pos
			if scale > 1 {
				d /= scale
			}
			wt := lanczos(d)
			if wt == 0 {
				continue
			}
			taps = append(taps, tap{clampIntRange(p, 0, side-1), wt})
			wsum += wt
		}
		if wsum == 0 {
			taps = []tap{{clampIntRange(int(math.Round(pos)), 0, side-1), 1}}
			wsum = 1
		}
		return taps, wsum
	}
	// 可分离两遍采样：先水平（side 行 × size 列），再垂直（size × size），与二维 Lanczos 核等价
	tmp := make([]float64, side*size*4)
	for sy := 0; sy < side; sy++ {
		for x := 0; x < size; x++ {
			fx := (float64(x)+0.5)*scale - 0.5
			taps, wsum := makeTaps(fx)
			var r, g, bl, a float64
			for _, tp := range taps {
				c := crop.NRGBAAt(tp.idx, sy)
				r += float64(c.R) * tp.w
				g += float64(c.G) * tp.w
				bl += float64(c.B) * tp.w
				a += float64(c.A) * tp.w
			}
			base := (sy*size + x) * 4
			tmp[base] = r / wsum
			tmp[base+1] = g / wsum
			tmp[base+2] = bl / wsum
			tmp[base+3] = a / wsum
		}
	}
	cl := func(v float64) uint8 {
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return uint8(math.Round(v))
	}
	for y := 0; y < size; y++ {
		fy := (float64(y)+0.5)*scale - 0.5
		taps, wsum := makeTaps(fy)
		for x := 0; x < size; x++ {
			var r, g, bl, a float64
			for _, tp := range taps {
				base := (tp.idx*size + x) * 4
				r += tmp[base] * tp.w
				g += tmp[base+1] * tp.w
				bl += tmp[base+2] * tp.w
				a += tmp[base+3] * tp.w
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: cl(r / wsum), G: cl(g / wsum), B: cl(bl / wsum), A: cl(a / wsum)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil
	}
	return buf.Bytes()
}

func lanczos(x float64) float64 {
	if x < 0 {
		x = -x
	}
	if x == 0 {
		return 1
	}
	if x >= 3 {
		return 0
	}
	px := math.Pi * x
	return 3 * math.Sin(px) * math.Sin(px/3) / (px * px)
}

func clampIntRange(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}